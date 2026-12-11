package kessel

import (
	"context"
	"testing"
	"time"

	"github.com/project-kessel/kessel-sdk-go/kessel/auth"
	kesselv2 "github.com/project-kessel/kessel-sdk-go/kessel/inventory/v1beta2"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

func TestInitialize_Disabled(t *testing.T) {
	cfg := viper.New()
	cfg.Set("kessel.enabled", false)
	log := zap.NewNop().Sugar()

	err := Initialize(context.Background(), cfg, log)

	assert.NoError(t, err)
	assert.Nil(t, globalManager)
	assert.False(t, IsEnabled())
}

func TestInitialize_MissingURL(t *testing.T) {
	cfg := viper.New()
	cfg.Set("kessel.enabled", true)
	cfg.Set("kessel.url", "")
	log := zap.NewNop().Sugar()

	err := Initialize(context.Background(), cfg, log)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "kessel.url is required")
}

func TestInitialize_MissingAuthCredentials(t *testing.T) {
	cfg := viper.New()
	cfg.Set("kessel.enabled", true)
	cfg.Set("kessel.url", "localhost:9091")
	cfg.Set("kessel.auth.enabled", true)
	cfg.Set("kessel.auth.client.id", "")
	log := zap.NewNop().Sugar()

	err := Initialize(context.Background(), cfg, log)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "client.id")
}

func TestGetClient_NotInitialized(t *testing.T) {
	globalManager = nil

	client := GetClient()

	assert.Nil(t, client)
}

func TestGetTokenCreds_NotInitialized(t *testing.T) {
	globalManager = nil

	tokenCreds := GetTokenCreds()

	assert.Nil(t, tokenCreds)
}

func TestGetRbacClient_NotInitialized(t *testing.T) {
	globalManager = nil

	rbacClient := GetRbacClient()

	assert.Nil(t, rbacClient)
}

func TestIsEnabled_NotInitialized(t *testing.T) {
	globalManager = nil

	enabled := IsEnabled()

	assert.False(t, enabled)
}

func TestSetClientForTesting(t *testing.T) {
	// Save original state
	originalManager := globalManager
	defer func() { globalManager = originalManager }()

	// Create mock client — the mock implements KesselInventoryServiceClient
	mockClient := &mockKesselInventoryServiceMinimal{}
	mockRbac := &mockRbacClient{}

	// Use test helper
	cleanup := SetClientForTesting(mockClient, nil, mockRbac)

	// Verify clients are set
	assert.Equal(t, kesselv2.KesselInventoryServiceClient(mockClient), GetClient())
	assert.Nil(t, GetTokenCreds())
	assert.Equal(t, RbacClient(mockRbac), GetRbacClient())
	assert.True(t, IsEnabled())

	// Call cleanup
	cleanup()

	// Verify original state restored
	assert.Equal(t, originalManager, globalManager)
}

func TestGetAuthMode_KesselDisabled(t *testing.T) {
	cfg := viper.New()
	cfg.Set("kessel.enabled", false)
	cfg.Set("kessel.auth.mode", "kessel-only")

	mode := GetAuthMode(cfg)

	assert.Equal(t, "rbac-only", mode)
}

func TestGetAuthMode_ValidModes(t *testing.T) {
	tests := []struct {
		name     string
		mode     string
		expected string
	}{
		{
			name:     "rbac-only mode",
			mode:     "rbac-only",
			expected: "rbac-only",
		},
		{
			name:     "both-rbac-enforces mode",
			mode:     "both-rbac-enforces",
			expected: "both-rbac-enforces",
		},
		{
			name:     "both-kessel-enforces mode",
			mode:     "both-kessel-enforces",
			expected: "both-kessel-enforces",
		},
		{
			name:     "kessel-only mode",
			mode:     "kessel-only",
			expected: "kessel-only",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := viper.New()
			cfg.Set("kessel.enabled", true)
			cfg.Set("kessel.auth.mode", tt.mode)

			mode := GetAuthMode(cfg)

			assert.Equal(t, tt.expected, mode)
		})
	}
}

func TestGetAuthMode_InvalidMode_ReturnDefault(t *testing.T) {
	cfg := viper.New()
	cfg.Set("kessel.enabled", true)
	cfg.Set("kessel.auth.mode", "invalid-mode")

	mode := GetAuthMode(cfg)

	assert.Equal(t, "rbac-only", mode)
}

func TestClose_NotInitialized(t *testing.T) {
	globalManager = nil

	err := Close()

	assert.NoError(t, err)
}

func TestClose_Initialized(t *testing.T) {
	// Set up a mock manager
	globalManager = &ClientManager{
		client:     &mockKesselInventoryServiceMinimal{},
		tokenCreds: nil,
		rbacClient: &mockRbacClient{},
	}

	err := Close()

	assert.NoError(t, err)
	assert.Nil(t, globalManager)
}

// mockRbacClient for testing
type mockRbacClient struct{}

func (m *mockRbacClient) GetDefaultWorkspaceID(ctx context.Context, orgID string) (string, error) {
	return "mock-workspace-id", nil
}

func (m *mockRbacClient) GetDefaultWorkspaceIDWithCache(ctx context.Context, orgID string) (string, error) {
	return "mock-workspace-id", nil
}

// mockKesselInventoryServiceMinimal implements the minimum interface for client_test.go
type mockKesselInventoryServiceMinimal struct{}

func (m *mockKesselInventoryServiceMinimal) Check(ctx context.Context, in *kesselv2.CheckRequest, opts ...grpc.CallOption) (*kesselv2.CheckResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) CheckSelf(ctx context.Context, in *kesselv2.CheckSelfRequest, opts ...grpc.CallOption) (*kesselv2.CheckSelfResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) CheckForUpdate(ctx context.Context, in *kesselv2.CheckForUpdateRequest, opts ...grpc.CallOption) (*kesselv2.CheckForUpdateResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) CheckForUpdateBulk(ctx context.Context, in *kesselv2.CheckForUpdateBulkRequest, opts ...grpc.CallOption) (*kesselv2.CheckForUpdateBulkResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) CheckBulk(ctx context.Context, in *kesselv2.CheckBulkRequest, opts ...grpc.CallOption) (*kesselv2.CheckBulkResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) CheckSelfBulk(ctx context.Context, in *kesselv2.CheckSelfBulkRequest, opts ...grpc.CallOption) (*kesselv2.CheckSelfBulkResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) ReportResource(ctx context.Context, in *kesselv2.ReportResourceRequest, opts ...grpc.CallOption) (*kesselv2.ReportResourceResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) DeleteResource(ctx context.Context, in *kesselv2.DeleteResourceRequest, opts ...grpc.CallOption) (*kesselv2.DeleteResourceResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) StreamedListObjects(ctx context.Context, in *kesselv2.StreamedListObjectsRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[kesselv2.StreamedListObjectsResponse], error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) StreamedListSubjects(ctx context.Context, in *kesselv2.StreamedListSubjectsRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[kesselv2.StreamedListSubjectsResponse], error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) AddResourceRelationships(ctx context.Context, in *kesselv2.AddResourceRelationshipsRequest, opts ...grpc.CallOption) (*kesselv2.AddResourceRelationshipsResponse, error) {
	return nil, nil
}
func (m *mockKesselInventoryServiceMinimal) RemoveResourceRelationships(ctx context.Context, in *kesselv2.RemoveResourceRelationshipsRequest, opts ...grpc.CallOption) (*kesselv2.RemoveResourceRelationshipsResponse, error) {
	return nil, nil
}

// Verify mockKesselInventoryServiceMinimal implements the interface
var _ kesselv2.KesselInventoryServiceClient = (*mockKesselInventoryServiceMinimal)(nil)
var _ auth.OAuth2ClientCredentials // ensure import is used

func TestInitialize_RbacURLConstruction_HostWithoutPort(t *testing.T) {
	cfg := viper.New()
	cfg.Set("kessel.enabled", true)
	cfg.Set("kessel.url", "localhost:9091")
	cfg.Set("kessel.insecure", true)
	cfg.Set("kessel.auth.enabled", false)
	cfg.Set("rbac.scheme", "http")
	cfg.Set("rbac.host", "localhost")
	cfg.Set("rbac.port", 8080)

	log := zap.NewNop().Sugar()

	err := Initialize(context.Background(), cfg, log)
	assert.NoError(t, err)

	// Verify the rbacClient was created with correct URL (scheme://host:port)
	// We can't directly inspect the URL, but we can verify the client was created
	assert.NotNil(t, globalManager)
	assert.NotNil(t, globalManager.rbacClient)

	err = Close()
	assert.NoError(t, err)
}

func TestInitialize_RbacURLConstruction_HostWithPort(t *testing.T) {
	cfg := viper.New()
	cfg.Set("kessel.enabled", true)
	cfg.Set("kessel.url", "localhost:9091")
	cfg.Set("kessel.insecure", true)
	cfg.Set("kessel.auth.enabled", false)
	cfg.Set("rbac.scheme", "http")
	cfg.Set("rbac.host", "localhost:8080")
	cfg.Set("rbac.port", 9999) // This should be ignored since host already contains port

	log := zap.NewNop().Sugar()

	err := Initialize(context.Background(), cfg, log)
	assert.NoError(t, err)

	// Verify the rbacClient was created (URL should be http://localhost:8080, not http://localhost:8080:9999)
	assert.NotNil(t, globalManager)
	assert.NotNil(t, globalManager.rbacClient)

	err = Close()
	assert.NoError(t, err)
}

func TestInitialize_ChannelModes(t *testing.T) {
	ResetSharedTokenCredsForTesting()
	t.Cleanup(ResetSharedTokenCredsForTesting)

	// Token endpoint URL (not a bare issuer) so no OIDC discovery is attempted.
	tokenEndpoint := "https://sso.redhat.com/auth/realms/redhat-external/protocol/openid-connect/token"

	tests := []struct {
		name        string
		insecure    bool
		authEnabled bool
	}{
		// Stage combination: insecure channel, auth enabled for the RBAC client.
		// The gRPC channel itself is unauthenticated (insights-remediations pattern).
		{"insecure channel with auth enabled", true, true},
		// Production combination after KESSEL_INSECURE is flipped to false.
		{"TLS channel with auth enabled", false, true},
		{"TLS channel without auth", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := viper.New()
			cfg.Set("kessel.enabled", true)
			cfg.Set("kessel.url", "localhost:9091")
			cfg.Set("kessel.insecure", tt.insecure)
			cfg.Set("kessel.auth.enabled", tt.authEnabled)
			cfg.Set("kessel.auth.client.id", "test-client")
			cfg.Set("kessel.auth.client.secret", "test-secret")
			cfg.Set("kessel.auth.oidc.issuer", tokenEndpoint)
			cfg.Set("rbac.scheme", "http")
			cfg.Set("rbac.host", "localhost")
			cfg.Set("rbac.port", 8080)

			log := zap.NewNop().Sugar()

			err := Initialize(context.Background(), cfg, log)
			assert.NoError(t, err)
			assert.NotNil(t, globalManager)

			// tokenCreds must exist whenever auth is enabled (RBAC client needs it),
			// regardless of channel mode.
			if tt.authEnabled {
				assert.NotNil(t, globalManager.tokenCreds)
			} else {
				assert.Nil(t, globalManager.tokenCreds)
			}

			err = Close()
			assert.NoError(t, err)
		})
	}
}

func TestSharedTokenCredsIsReused(t *testing.T) {
	ResetSharedTokenCredsForTesting()
	t.Cleanup(ResetSharedTokenCredsForTesting)

	cfg := viper.New()
	cfg.Set("kessel.auth.client.id", "playbook-dispatcher")
	cfg.Set("kessel.auth.client.secret", "secret")
	cfg.Set("kessel.auth.oidc.issuer", "https://sso.example/protocol/openid-connect/token")

	first, err := SharedTokenCreds(context.Background(), cfg, zap.NewNop().Sugar())
	assert.NoError(t, err)
	second, err := SharedTokenCreds(context.Background(), cfg, nil)
	assert.NoError(t, err)
	assert.Same(t, first, second)
}

func TestResolveTokenEndpoint_DirectTokenURL(t *testing.T) {
	log := zap.NewNop().Sugar()

	// Keycloak token endpoint URL should be used directly without discovery
	tokenURL := "https://sso.redhat.com/auth/realms/redhat-external/protocol/openid-connect/token"
	result, err := resolveTokenEndpoint(context.Background(), tokenURL, log)

	assert.NoError(t, err)
	assert.Equal(t, tokenURL, result, "Token endpoint URL should be returned directly")
}

func TestResolveTokenEndpoint_DiscoveryFailure(t *testing.T) {
	log := zap.NewNop().Sugar()

	// Non-token URL triggers discovery, which will fail against a non-existent server.
	// Use a short timeout to avoid waiting through all retry attempts.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_, err := resolveTokenEndpoint(ctx, "https://localhost:0/invalid-issuer", log)

	assert.Error(t, err)
	// May fail with discovery error or context deadline — both are valid
	assert.True(t, err != nil, "Should return an error when discovery fails")
}

func TestResolveTokenEndpoint_ContextCanceled(t *testing.T) {
	log := zap.NewNop().Sugar()

	// Already-canceled context should fail fast
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := resolveTokenEndpoint(ctx, "https://sso.example.com/auth/realms/test", log)

	assert.Error(t, err)
}
