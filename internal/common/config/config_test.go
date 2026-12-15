package config

import (
	"testing"

	clowder "github.com/redhatinsights/app-common-go/pkg/api/v1"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func setRbacEndpoint(ep clowder.DependencyEndpointV2) func() {
	old := clowder.DependencyEndpointsV2
	clowder.DependencyEndpointsV2 = map[string]map[string]clowder.DependencyEndpointV2{"rbac": {"service": ep}}
	return func() { clowder.DependencyEndpointsV2 = old }
}

func TestResolveRbacEndpoint_Gateway(t *testing.T) {
	ca := "/tmp/ca.pem"
	defer setRbacEndpoint(clowder.DependencyEndpointV2{Uri: "https://ewgw.example.com:443", Authenticated: true, CaCertificate: &ca})()

	options := viper.New()
	resolveRbacEndpoint(options)

	assert.Equal(t, "https", options.GetString("rbac.scheme"))
	assert.Equal(t, "ewgw.example.com", options.GetString("rbac.host"))
	assert.Equal(t, 443, options.GetInt("rbac.port"))
	assert.True(t, options.GetBool("rbac.authenticated"))
	assert.Equal(t, ca, options.GetString("rbac.ca.certificate"))
}

func TestResolveRbacEndpoint_InCluster(t *testing.T) {
	defer setRbacEndpoint(clowder.DependencyEndpointV2{Uri: "http://rbac-service.rbac.svc:8000"})()

	options := viper.New()
	resolveRbacEndpoint(options)

	assert.Equal(t, "http", options.GetString("rbac.scheme"))
	assert.Equal(t, "rbac-service.rbac.svc", options.GetString("rbac.host"))
	assert.Equal(t, 8000, options.GetInt("rbac.port"))
	assert.False(t, options.GetBool("rbac.authenticated"))
	assert.Empty(t, options.GetString("rbac.ca.certificate"))
}

func TestResolveRbacEndpoint_DefaultPort(t *testing.T) {
	defer setRbacEndpoint(clowder.DependencyEndpointV2{Uri: "https://ewgw.example.com", Authenticated: true})()

	options := viper.New()
	resolveRbacEndpoint(options)

	assert.Equal(t, 443, options.GetInt("rbac.port"))
}

func TestResolveRbacEndpoint_Missing(t *testing.T) {
	defer setRbacEndpoint(clowder.DependencyEndpointV2{})()

	assert.Panics(t, func() { resolveRbacEndpoint(viper.New()) })
}

func TestResolveRbacEndpoint_AuthenticatedRequiresHTTPS(t *testing.T) {
	defer setRbacEndpoint(clowder.DependencyEndpointV2{Uri: "http://ewgw.example.com:80", Authenticated: true})()

	assert.Panics(t, func() { resolveRbacEndpoint(viper.New()) })
}
