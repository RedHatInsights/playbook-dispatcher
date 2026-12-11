// Package kessel provides Kessel inventory client integration for workspace-based authorization.
//
// Coded in collaboration with AI
package kessel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"playbook-dispatcher/internal/common/config"
	"strings"
	"sync"
	"time"

	"github.com/project-kessel/kessel-sdk-go/kessel/auth"
	kesselv2 "github.com/project-kessel/kessel-sdk-go/kessel/inventory/v1beta2"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

// ClientManager holds all Kessel-related clients (replaces separate global variables)
type ClientManager struct {
	client                kesselv2.KesselInventoryServiceClient
	conn                  *grpc.ClientConn
	tokenCreds            *auth.OAuth2ClientCredentials
	rbacClient            RbacClient
	kesselClientWithCache *KesselClientWithCache
}

var globalManager *ClientManager

// Initialize creates and configures the Kessel inventory client
// This should be called during application startup
func Initialize(ctx context.Context, cfg *viper.Viper, log *zap.SugaredLogger) error {
	kesselEnabled := cfg.GetBool("kessel.enabled")
	if !kesselEnabled {
		log.Infow("Kessel client disabled",
			"kessel_enabled", kesselEnabled)
		return nil
	}

	kesselURL := cfg.GetString("kessel.url")
	if kesselURL == "" {
		return fmt.Errorf("kessel.url is required when kessel.enabled=true")
	}

	log.Infow("Initializing Kessel client",
		"kessel_enabled", kesselEnabled,
		"kessel_url", kesselURL,
		"kessel_auth_enabled", cfg.GetBool("kessel.auth.enabled"),
		"kessel_insecure", cfg.GetBool("kessel.insecure"),
		"kessel_auth_mode", cfg.GetString("kessel.auth.mode"),
		"kessel_principal_domain", cfg.GetString("kessel.principal.domain"),
		"kessel_auth_oidc_issuer", cfg.GetString("kessel.auth.oidc.issuer"))

	builder := kesselv2.NewClientBuilder(kesselURL)

	var tokenCreds *auth.OAuth2ClientCredentials

	// One credentials object, shared with Sources and the RBAC permission client.
	// The gRPC channel uses it only when kessel.auth.enabled is set. An insecure
	// channel cannot carry the bearer; the HTTP callers still can.
	needsServiceToken := cfg.GetBool("kessel.auth.enabled") || cfg.GetBool("rbac.requires.service.auth") || cfg.GetBool("sources.requires.service.auth")
	if needsServiceToken {
		creds, err := SharedTokenCreds(ctx, cfg, log)
		if err != nil {
			return err
		}
		tokenCreds = creds
		log.Info("Kessel OAuth2 credentials initialized")
	}

	var channelCreds credentials.TransportCredentials
	if caPath := cfg.GetString("kessel.ca"); caPath != "" && !cfg.GetBool("kessel.insecure") {
		loaded, err := kesselTransportCredentials(caPath)
		if err != nil {
			return err
		}
		channelCreds = loaded
	}

	// an insecure channel runs unauthenticated, because kessel-sdk-go cannot
	// send OAuth2 per-RPC credentials over plaintext and the plaintext stage
	// endpoint does not support auth. Auth is applied to the channel only
	// over TLS. tokenCreds is still used by the HTTP client below whenever
	// that caller needs a bearer.
	if cfg.GetBool("kessel.insecure") {
		builder.Insecure()
		log.Info("Kessel gRPC channel: insecure, unauthenticated")
	} else if cfg.GetBool("kessel.auth.enabled") {
		builder.OAuth2ClientAuthenticated(tokenCreds, channelCreds)
		log.Info("Kessel gRPC channel: TLS, OAuth2 authenticated")
	} else {
		builder.Unauthenticated(channelCreds)
		log.Info("Kessel gRPC channel: TLS, unauthenticated")
	}

	client, conn, err := builder.Build()
	if err != nil {
		return fmt.Errorf("failed to create Kessel client: %w", err)
	}

	// Create Kessel client with caching
	kesselClientWithCache := NewKesselClientWithCache(client)

	// Create RBAC client for workspace lookups
	// Build RBAC URL properly, handling cases where host might already contain a port
	host := cfg.GetString("rbac.host")
	port := cfg.GetInt("rbac.port")
	scheme := cfg.GetString("rbac.scheme")

	var rbacURL string
	if strings.Contains(host, ":") {
		// Host already contains a port, don't append another one
		rbacURL = fmt.Sprintf("%s://%s", scheme, host)
	} else {
		// Host doesn't contain a port, append it
		rbacURL = fmt.Sprintf("%s://%s:%d", scheme, host, port)
	}

	rbacTimeout := time.Duration(cfg.GetInt64("rbac.timeout")) * time.Second

	// Build RBAC client configuration
	rbacClientConfig := RbacClientConfig{
		TokenTimeout:       time.Duration(cfg.GetInt64("kessel.token.timeout")) * time.Second,
		TokenMaxRetries:    cfg.GetInt("kessel.token.max_retries"),
		TokenMaxRetriesSet: cfg.IsSet("kessel.token.max_retries"),
		RequireServiceAuth: cfg.GetBool("rbac.requires.service.auth"),
		CACertPath:         cfg.GetString("rbac.ca"),
	}

	// Avoid nil pointer wrapped in interface gotcha:
	// When no bearer is needed, tokenCreds is nil.
	// Passing it directly to NewRbacClient creates a non-nil TokenClient interface
	// (type descriptor exists but value is nil), which passes != nil checks but panics
	// when methods are called. Instead, pass an explicit nil interface.
	// The workspace lookup already sends a bearer when Kessel auth is enabled.
	// Cross-cluster RBAC needs that same bearer even when the gRPC channel does not.
	var tokenClientInterface TokenClient
	if tokenCreds != nil && (cfg.GetBool("kessel.auth.enabled") || cfg.GetBool("rbac.requires.service.auth")) {
		tokenClientInterface = tokenCreds
	}
	rbacClient := NewRbacClient(rbacURL, tokenClientInterface, rbacTimeout, rbacClientConfig, log)

	// Store all clients in manager
	globalManager = &ClientManager{
		client:                client,
		conn:                  conn,
		tokenCreds:            tokenCreds,
		rbacClient:            rbacClient,
		kesselClientWithCache: kesselClientWithCache,
	}

	log.Info("Kessel client initialized successfully")
	return nil
}

// GetClient returns the initialized Kessel inventory service client
// Returns nil if Kessel is not enabled or not initialized
func GetClient() kesselv2.KesselInventoryServiceClient {
	if globalManager == nil {
		return nil
	}
	return globalManager.client
}

// GetTokenCreds returns the OAuth2 credentials for authentication
// Returns nil if authentication is not enabled
func GetTokenCreds() *auth.OAuth2ClientCredentials {
	if globalManager == nil {
		return nil
	}
	return globalManager.tokenCreds
}

// GetRbacClient returns the RBAC client for workspace lookups
// Returns nil if Kessel is not enabled or not initialized
func GetRbacClient() RbacClient {
	if globalManager == nil {
		return nil
	}
	return globalManager.rbacClient
}

// GetKesselClientWithCache returns the Kessel client with caching
// Returns nil if Kessel is not enabled or not initialized
func GetKesselClientWithCache() *KesselClientWithCache {
	if globalManager == nil {
		return nil
	}
	return globalManager.kesselClientWithCache
}

// IsEnabled returns true if the Kessel client is initialized and ready to use
func IsEnabled() bool {
	return globalManager != nil && globalManager.client != nil
}

var (
	sharedTokenMu sync.Mutex
	sharedToken   *auth.OAuth2ClientCredentials
)

// ResetSharedTokenCredsForTesting drops the cached service token.
func ResetSharedTokenCredsForTesting() {
	sharedTokenMu.Lock()
	sharedToken = nil
	sharedTokenMu.Unlock()
}

// SharedTokenCreds returns the process-wide client-credentials token source.
// Kessel gRPC, the RBAC clients, and Sources all use this object.
func SharedTokenCreds(ctx context.Context, cfg *viper.Viper, log *zap.SugaredLogger) (*auth.OAuth2ClientCredentials, error) {
	sharedTokenMu.Lock()
	if sharedToken != nil {
		creds := sharedToken
		sharedTokenMu.Unlock()
		return creds, nil
	}
	sharedTokenMu.Unlock()

	if log == nil {
		log = zap.NewNop().Sugar()
	}

	clientID := cfg.GetString("kessel.auth.client.id")
	clientSecret := cfg.GetString("kessel.auth.client.secret")
	oidcIssuer := cfg.GetString("kessel.auth.oidc.issuer")
	if clientID == "" || clientSecret == "" || oidcIssuer == "" {
		return nil, fmt.Errorf("kessel authentication requires client.id, client.secret, and oidc.issuer")
	}

	tokenEndpoint, err := resolveTokenEndpoint(ctx, oidcIssuer, log)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve OIDC token endpoint: %w", err)
	}

	creds := auth.NewOAuth2ClientCredentials(clientID, clientSecret, tokenEndpoint)

	sharedTokenMu.Lock()
	defer sharedTokenMu.Unlock()
	if sharedToken != nil {
		return sharedToken, nil
	}
	sharedToken = &creds
	return sharedToken, nil
}

func kesselTransportCredentials(caPath string) (credentials.TransportCredentials, error) {
	pemBytes, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("read kessel CA certificate: %w", err)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return nil, fmt.Errorf("parse kessel CA certificate %s", caPath)
	}

	return credentials.NewTLS(&tls.Config{
		RootCAs:    pool,
		MinVersion: tls.VersionTLS12,
	}), nil
}

const (
	// oidcDiscoveryTimeout is the deadline for each OIDC discovery attempt.
	oidcDiscoveryTimeout = 30 * time.Second
	// oidcDiscoveryRetries is the number of retry attempts for transient discovery failures.
	oidcDiscoveryRetries = 3
	// keycloakTokenSuffix is the standard Keycloak token endpoint path suffix.
	keycloakTokenSuffix = "/protocol/openid-connect/token"
)

// resolveTokenEndpoint determines the OIDC token endpoint from the configured URL.
// If the URL is already a token endpoint (contains the Keycloak token path suffix),
// it is used directly. Otherwise, OIDC discovery is performed with timeout and retry.
func resolveTokenEndpoint(ctx context.Context, configuredURL string, log *zap.SugaredLogger) (string, error) {
	// If the configured URL is already a token endpoint, use it directly.
	// This handles the legacy default where kessel.auth.oidc.issuer is set to
	// the full token endpoint URL rather than the issuer URL.
	if strings.Contains(configuredURL, keycloakTokenSuffix) {
		log.Infow("Using configured URL directly as token endpoint (detected Keycloak token path)",
			"token_endpoint", configuredURL)
		return configuredURL, nil
	}

	// Perform OIDC discovery with timeout and retry for transient failures.
	var lastErr error
	for attempt := 0; attempt <= oidcDiscoveryRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			log.Infow("Retrying OIDC discovery",
				"attempt", attempt+1,
				"backoff", backoff)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return "", fmt.Errorf("context canceled during OIDC discovery retry: %w", ctx.Err())
			}
		}

		discoveryCtx, cancel := context.WithTimeout(ctx, oidcDiscoveryTimeout)
		discovery, err := auth.FetchOIDCDiscovery(discoveryCtx, configuredURL, auth.FetchOIDCDiscoveryOptions{})
		cancel()

		if err == nil {
			log.Infow("OIDC discovery successful",
				"token_endpoint", discovery.TokenEndpoint)
			return discovery.TokenEndpoint, nil
		}

		lastErr = err
		log.Warnw("OIDC discovery attempt failed",
			"attempt", attempt+1,
			"error", err)
	}

	return "", fmt.Errorf("OIDC discovery failed after %d attempts: %w", oidcDiscoveryRetries+1, lastErr)
}

// Close cleans up the Kessel client resources
// This should be called during application shutdown
func Close() error {
	if globalManager == nil {
		return nil
	}

	var closeErr error
	if globalManager.conn != nil {
		closeErr = globalManager.conn.Close()
	}

	globalManager = nil

	return closeErr
}

// GetAuthMode returns the current Kessel authorization mode from configuration
// This is a convenience wrapper for configuration access
func GetAuthMode(cfg *viper.Viper) string {
	if !cfg.GetBool("kessel.enabled") {
		return config.KesselModeRBACOnly
	}

	mode := cfg.GetString("kessel.auth.mode")
	switch mode {
	case config.KesselModeRBACOnly,
		config.KesselModeBothRBACEnforces,
		config.KesselModeBothKesselEnforces,
		config.KesselModeKesselOnly:
		return mode
	default:
		return config.KesselModeRBACOnly
	}
}

// SetClientForTesting allows tests to inject mock clients
// Returns a cleanup function that restores the original manager
func SetClientForTesting(client kesselv2.KesselInventoryServiceClient, tokenCreds *auth.OAuth2ClientCredentials, rbacClient RbacClient) func() {
	oldManager := globalManager
	globalManager = &ClientManager{
		client:                client,
		tokenCreds:            tokenCreds,
		rbacClient:            rbacClient,
		kesselClientWithCache: NewKesselClientWithCache(client),
	}
	return func() {
		globalManager = oldManager
	}
}
