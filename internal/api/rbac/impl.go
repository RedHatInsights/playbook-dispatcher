package rbac

import (
	"context"
	"fmt"
	"net/http"
	"playbook-dispatcher/internal/common/constants"
	"playbook-dispatcher/internal/common/kessel"
	"playbook-dispatcher/internal/common/utils"
	"regexp"
	"time"

	"github.com/project-kessel/kessel-sdk-go/kessel/auth"
	"github.com/spf13/viper"
)

const (
	applicationID  = "playbook-dispatcher"
	wildcard       = "*"
	operationEqual = "equal"
	basePath       = "/api/rbac/v1/"
)

var permissionRegex = regexp.MustCompile(`^([[:ascii:]]+?):([[:ascii:]]+?):([[:ascii:]]+?)$`)

func NewRbacClientWithHttpRequestDoer(cfg *viper.Viper, doer HttpRequestDoer) RbacClient {
	// The token POST uses the RBAC timeout. The SDK otherwise uses http.DefaultClient.
	tokenClient := &http.Client{Timeout: time.Duration(cfg.GetInt64("rbac.timeout")) * time.Second}

	client := &ClientWithResponses{
		ClientInterface: &Client{
			Server: fmt.Sprintf("%s://%s:%d%s", cfg.GetString("rbac.scheme"), cfg.GetString("rbac.host"), cfg.GetInt("rbac.port"), basePath),
			Client: utils.NewMeasuredHttpRequestDoer(doer, "rbac", "getPermissions"),
			RequestEditors: []RequestEditorFn{func(ctx context.Context, req *http.Request) error {
				utils.PropagateRequestIDs(ctx, req)

				if identity, ok := ctx.Value(constants.HeaderIdentity).(string); ok {
					req.Header.Set(constants.HeaderIdentity, identity)
				}

				if cfg.GetBool("rbac.requires.service.auth") {
					creds, err := kessel.SharedTokenCreds(ctx, cfg, utils.GetLogFromContextIfAvailable(ctx))
					if err != nil {
						return fmt.Errorf("rbac: %w", err)
					}
					if err := auth.OAuth2AuthRequest(creds, auth.OAuth2AuthRequestOptions{HttpClient: tokenClient}).ConfigureRequest(ctx, req); err != nil {
						return fmt.Errorf("rbac: %w", err)
					}
				}

				return nil
			}},
		},
	}

	return &clientImpl{
		client: client,
	}
}

func NewRbacClient(cfg *viper.Viper) RbacClient {
	doer, err := utils.NewHTTPClient(time.Duration(cfg.GetInt64("rbac.timeout")*int64(time.Second)), cfg.GetString("rbac.ca"))
	if err != nil {
		panic(fmt.Sprintf("RBAC CA certificate %q could not be loaded: %v", cfg.GetString("rbac.ca"), err))
	}

	return NewRbacClientWithHttpRequestDoer(cfg, doer)
}

type clientImpl struct {
	client ClientWithResponsesInterface
}

func matches(expected, actual string) bool {
	return actual == expected || actual == wildcard
}

/*
playbook-dispatcher:run:read
playbook-dispatcher:run:write
*/
func (this *clientImpl) GetPermissions(ctx context.Context) ([]Access, error) {
	res, err := this.client.GetPrincipalAccessWithResponse(ctx, &GetPrincipalAccessParams{
		Application: applicationID,
	})

	if err != nil {
		return nil, err
	}

	if res.JSON200 == nil {
		return nil, fmt.Errorf(`unexpected status code "%d" or content type "%s"`, res.HTTPResponse.StatusCode, res.HTTPResponse.Header.Get("content-type"))
	}

	if res.JSON200.Links.Next != nil {
		// should never happen but just in case
		return nil, fmt.Errorf(`RBAC page overflow, count: %d`, res.JSON200.Meta.Count)
	}

	return res.JSON200.Data, nil
}
