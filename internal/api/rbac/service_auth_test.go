package rbac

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
)

func TestRbacRequestKeepsIdentityWithoutServiceAuth(t *testing.T) {
	kessel.ResetSharedTokenCredsForTesting()
	t.Cleanup(kessel.ResetSharedTokenCredsForTesting)

	var calls atomic.Int32
	var gotAuth, gotIdentity string
	doer := utils.NewMockHttpRequestDoerWithCallback(func(r *http.Request) (int, string, error) {
		calls.Add(1)
		gotAuth = r.Header.Get("Authorization")
		gotIdentity = r.Header.Get("x-rh-identity")
		return http.StatusOK, `{"data":[]}`, nil
	})

	cfg := viper.New()
	cfg.Set("rbac.scheme", "http")
	cfg.Set("rbac.host", "rbac.example")
	cfg.Set("rbac.port", 8000)

	client := NewRbacClientWithHttpRequestDoer(cfg, doer)
	ctx := context.WithValue(context.Background(), constants.HeaderIdentity, "host-identity") //nolint:staticcheck
	_, _ = client.GetPermissions(ctx)

	if calls.Load() != 1 {
		t.Fatalf("rbac calls = %d", calls.Load())
	}
	if gotIdentity != "host-identity" {
		t.Fatalf("identity header = %q", gotIdentity)
	}
	if gotAuth != "" {
		t.Fatalf("authorization header = %q", gotAuth)
	}
}

func TestRbacRequestAddsBearerWhenServiceAuthRequired(t *testing.T) {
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

	cfg := viper.New()
	cfg.Set("rbac.scheme", "http")
	cfg.Set("rbac.host", "rbac.example")
	cfg.Set("rbac.port", 8000)
	cfg.Set("rbac.requires.service.auth", true)
	cfg.Set("kessel.auth.client.id", "playbook-dispatcher")
	cfg.Set("kessel.auth.client.secret", "secret")
	cfg.Set("kessel.auth.oidc.issuer", tokenServer.URL+"/protocol/openid-connect/token")

	client := NewRbacClientWithHttpRequestDoer(cfg, doer)
	ctx := context.WithValue(context.Background(), constants.HeaderIdentity, "host-identity") //nolint:staticcheck
	_, _ = client.GetPermissions(ctx)

	if calls.Load() != 1 {
		t.Fatalf("rbac calls = %d", calls.Load())
	}
	if gotIdentity != "host-identity" {
		t.Fatalf("identity header = %q", gotIdentity)
	}
	if gotAuth != "Bearer issued-token" {
		t.Fatalf("authorization header = %q", gotAuth)
	}
}

func TestRbacRequestStopsWhenTokenFails(t *testing.T) {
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

	cfg := viper.New()
	cfg.Set("rbac.scheme", "http")
	cfg.Set("rbac.host", "rbac.example")
	cfg.Set("rbac.port", 8000)
	cfg.Set("rbac.requires.service.auth", true)
	cfg.Set("kessel.auth.client.id", "playbook-dispatcher")
	cfg.Set("kessel.auth.client.secret", "secret")
	cfg.Set("kessel.auth.oidc.issuer", tokenServer.URL+"/protocol/openid-connect/token")

	client := NewRbacClientWithHttpRequestDoer(cfg, doer)
	_, err := client.GetPermissions(context.Background())
	if err == nil {
		t.Fatal("expected a token error")
	}
	if calls.Load() != 0 {
		t.Fatalf("rbac calls = %d", calls.Load())
	}
}
