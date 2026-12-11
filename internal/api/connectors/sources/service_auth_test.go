package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"playbook-dispatcher/internal/common/constants"
	"playbook-dispatcher/internal/common/kessel"
	"playbook-dispatcher/internal/common/utils"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

func testContext() context.Context {
	ctx := utils.SetLog(context.Background(), zap.NewNop().Sugar())
	return context.WithValue(ctx, constants.HeaderIdentity, "host-identity") //nolint:staticcheck
}

func TestSourcesRequestKeepsIdentityWithoutServiceAuth(t *testing.T) {
	var calls atomic.Int32
	var gotAuth, gotIdentity string
	doer := utils.NewMockHttpRequestDoerWithCallback(func(r *http.Request) (int, string, error) {
		calls.Add(1)
		gotAuth = r.Header.Get("Authorization")
		gotIdentity = r.Header.Get("x-rh-identity")
		return http.StatusOK, `{"data":[]}`, nil
	})

	cfg := viper.New()
	cfg.Set("sources.scheme", "http")
	cfg.Set("sources.host", "sources.example")
	cfg.Set("sources.port", 8000)

	client := NewSourcesClientWithHttpRequestDoer(cfg, doer).(*sourcesClientImpl)
	_, _, _ = client.getSourceIdBySatelliteId(testContext(), "sat-1")

	if calls.Load() != 1 {
		t.Fatalf("sources calls = %d", calls.Load())
	}
	if gotIdentity != "host-identity" {
		t.Fatalf("identity header = %q", gotIdentity)
	}
	if gotAuth != "" {
		t.Fatalf("authorization header = %q", gotAuth)
	}
}

func TestSourcesRequestAddsBearerWhenServiceAuthRequired(t *testing.T) {
	kessel.ResetSharedTokenCredsForTesting()
	t.Cleanup(kessel.ResetSharedTokenCredsForTesting)

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"issued-token","token_type":"Bearer","expires_in":3600}`))
	}))
	t.Cleanup(tokenServer.Close)

	var calls atomic.Int32
	var gotAuth, gotIdentity string
	doer := utils.NewMockHttpRequestDoerWithCallback(func(r *http.Request) (int, string, error) {
		calls.Add(1)
		gotAuth = r.Header.Get("Authorization")
		gotIdentity = r.Header.Get("x-rh-identity")
		return http.StatusOK, `{"data":[]}`, nil
	})

	cfg := serviceAuthConfig(tokenServer.URL)
	client := NewSourcesClientWithHttpRequestDoer(cfg, doer).(*sourcesClientImpl)
	_, _, _ = client.getSourceIdBySatelliteId(testContext(), "sat-1")

	if calls.Load() != 1 {
		t.Fatalf("sources calls = %d", calls.Load())
	}
	if gotIdentity != "host-identity" {
		t.Fatalf("identity header = %q", gotIdentity)
	}
	if gotAuth != "Bearer issued-token" {
		t.Fatalf("authorization header = %q", gotAuth)
	}
}

func TestSourcesRequestStopsWhenTokenFails(t *testing.T) {
	kessel.ResetSharedTokenCredsForTesting()
	t.Cleanup(kessel.ResetSharedTokenCredsForTesting)

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(tokenServer.Close)

	var calls atomic.Int32
	doer := utils.NewMockHttpRequestDoerWithCallback(func(r *http.Request) (int, string, error) {
		calls.Add(1)
		return http.StatusOK, `{"data":[]}`, nil
	})

	cfg := serviceAuthConfig(tokenServer.URL)
	client := NewSourcesClientWithHttpRequestDoer(cfg, doer).(*sourcesClientImpl)
	_, _, err := client.getSourceIdBySatelliteId(testContext(), "sat-1")
	if err == nil {
		t.Fatal("expected a token error")
	}
	if calls.Load() != 0 {
		t.Fatalf("sources calls = %d", calls.Load())
	}
}

func serviceAuthConfig(tokenServerURL string) *viper.Viper {
	cfg := viper.New()
	cfg.Set("sources.scheme", "http")
	cfg.Set("sources.host", "sources.example")
	cfg.Set("sources.port", 8000)
	cfg.Set("sources.requires.service.auth", true)
	cfg.Set("kessel.auth.client.id", "playbook-dispatcher")
	cfg.Set("kessel.auth.client.secret", "secret")
	cfg.Set("kessel.auth.oidc.issuer", tokenServerURL+"/protocol/openid-connect/token")
	return cfg
}
