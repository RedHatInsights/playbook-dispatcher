package kessel

import (
	"context"
	"fmt"

	"github.com/project-kessel/kessel-sdk-go/kessel/auth"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// sharedCreds is the single OAuth2 credentials object (and token cache) used by
// the Kessel gRPC client and the RBAC HTTP clients. Set once at startup.
var sharedCreds *auth.OAuth2ClientCredentials

// InitCredentials builds the shared OAuth2 credentials from the kessel.auth.* settings.
func InitCredentials(ctx context.Context, cfg *viper.Viper, log *zap.SugaredLogger) error {
	clientID := cfg.GetString("kessel.auth.client.id")
	clientSecret := cfg.GetString("kessel.auth.client.secret")
	oidcIssuer := cfg.GetString("kessel.auth.oidc.issuer")

	if clientID == "" || clientSecret == "" || oidcIssuer == "" {
		return fmt.Errorf("kessel authentication requires client.id, client.secret, and oidc.issuer")
	}

	// The config value may be either an issuer URL or a direct token endpoint URL.
	tokenEndpoint, err := resolveTokenEndpoint(ctx, oidcIssuer, log)
	if err != nil {
		return fmt.Errorf("failed to resolve OIDC token endpoint: %w", err)
	}

	creds := auth.NewOAuth2ClientCredentials(clientID, clientSecret, tokenEndpoint)
	sharedCreds = &creds
	log.Info("Kessel OAuth2 credentials initialized")
	return nil
}

// Credentials returns the shared credentials, or nil when InitCredentials has not succeeded.
func Credentials() *auth.OAuth2ClientCredentials {
	return sharedCreds
}

// SetCredentialsForTesting swaps the shared credentials and returns a restore function.
func SetCredentialsForTesting(creds *auth.OAuth2ClientCredentials) func() {
	old := sharedCreds
	sharedCreds = creds
	return func() { sharedCreds = old }
}
