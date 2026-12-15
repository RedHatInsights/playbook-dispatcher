package rbac

import (
	"net/http"
	"net/http/httptest"
	"playbook-dispatcher/internal/common/config"
	"playbook-dispatcher/internal/common/constants"
	"playbook-dispatcher/internal/common/kessel"
	"playbook-dispatcher/internal/common/utils/test"

	"context"

	"github.com/onsi/ginkgo"
	"github.com/onsi/gomega"
	"github.com/project-kessel/kessel-sdk-go/kessel/auth"
)

const emptyAccess = `{"meta": {"count": 0}, "links": {"next": null}, "data": []}`

var _ = ginkgo.Describe("RBAC bearer auth", func() {
	var (
		tokenServer  *httptest.Server
		tokenFetches int
		restore      func()
	)

	ginkgo.BeforeEach(func() {
		tokenFetches = 0
		tokenServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tokenFetches++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token": "test-token", "token_type": "Bearer", "expires_in": 3600}`))
		}))

		creds := auth.NewOAuth2ClientCredentials("id", "secret", tokenServer.URL, auth.WithMaxRetries(0))
		restore = kessel.SetCredentialsForTesting(&creds)
	})

	ginkgo.AfterEach(func() {
		restore()
		tokenServer.Close()
	})

	ctxWithIdentity := func() context.Context {
		return context.WithValue(test.TestContext(), constants.HeaderIdentity, "identity-header")
	}

	ginkgo.It("adds the bearer and keeps x-rh-identity when authenticated", func() {
		cfg := config.Get()
		cfg.Set("rbac.authenticated", true)
		doer := test.MockHttpClient(200, emptyAccess)

		_, err := NewRbacClientWithHttpRequestDoer(cfg, &doer).GetPermissions(ctxWithIdentity())

		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		gomega.Expect(doer.Request.Header.Get("Authorization")).To(gomega.Equal("Bearer test-token"))
		gomega.Expect(doer.Request.Header.Get(constants.HeaderIdentity)).To(gomega.Equal("identity-header"))
	})

	ginkgo.It("reuses the cached token across calls", func() {
		cfg := config.Get()
		cfg.Set("rbac.authenticated", true)

		for i := 0; i < 3; i++ {
			doer := test.MockHttpClient(200, emptyAccess)
			_, err := NewRbacClientWithHttpRequestDoer(cfg, &doer).GetPermissions(ctxWithIdentity())
			gomega.Expect(err).ToNot(gomega.HaveOccurred())
		}

		gomega.Expect(tokenFetches).To(gomega.Equal(1))
	})

	ginkgo.It("sends no bearer and fetches no token when not authenticated", func() {
		cfg := config.Get()
		doer := test.MockHttpClient(200, emptyAccess)

		_, err := NewRbacClientWithHttpRequestDoer(cfg, &doer).GetPermissions(ctxWithIdentity())

		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		gomega.Expect(doer.Request.Header.Get("Authorization")).To(gomega.BeEmpty())
		gomega.Expect(doer.Request.Header.Get(constants.HeaderIdentity)).To(gomega.Equal("identity-header"))
		gomega.Expect(tokenFetches).To(gomega.Equal(0))
	})

	ginkgo.It("fails closed when the token cannot be fetched", func() {
		tokenServer.Close()
		cfg := config.Get()
		cfg.Set("rbac.authenticated", true)
		doer := test.MockHttpClient(200, emptyAccess)

		_, err := NewRbacClientWithHttpRequestDoer(cfg, &doer).GetPermissions(ctxWithIdentity())

		gomega.Expect(err).To(gomega.HaveOccurred())
		gomega.Expect(doer.Request).To(gomega.BeNil())
	})

	ginkgo.It("fails closed when no credentials are configured", func() {
		restore()
		restore = kessel.SetCredentialsForTesting(nil)
		cfg := config.Get()
		cfg.Set("rbac.authenticated", true)
		doer := test.MockHttpClient(200, emptyAccess)

		_, err := NewRbacClientWithHttpRequestDoer(cfg, &doer).GetPermissions(ctxWithIdentity())

		gomega.Expect(err).To(gomega.HaveOccurred())
		gomega.Expect(doer.Request).To(gomega.BeNil())
	})
})
