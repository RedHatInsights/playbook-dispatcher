package config

import (
	"crypto/x509"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/viper"

	clowder "github.com/redhatinsights/app-common-go/pkg/api/v1"
)

const (
	// Kessel authorization modes (matching Unleash feature flag variants)
	KesselModeRBACOnly           = "rbac-only"
	KesselModeBothRBACEnforces   = "both-rbac-enforces"
	KesselModeBothKesselEnforces = "both-kessel-enforces"
	KesselModeKesselOnly         = "kessel-only"
)

var rdsCaPath *string

func init() {
	if !clowder.IsClowderEnabled() || clowder.LoadedConfig.Database.RdsCa == nil {
		return
	}

	if rdsCaPathValue, err := clowder.LoadedConfig.RdsCa(); err != nil {
		panic(err)
	} else {
		rdsCaPath = &rdsCaPathValue
	}
}

func Get() *viper.Viper {
	options := viper.New()

	options.SetDefault("build.commit", "unknown")

	options.SetDefault("log.level", "debug")
	options.SetDefault("demo.mode", false)

	options.SetDefault("http.max.body.size", "512KB")

	options.SetDefault("default.run.timeout", 3600)

	options.SetDefault("db.max.idle.connections", 10)
	options.SetDefault("db.max.open.connections", 20)
	options.SetDefault("migrations.dir", "./migrations")

	options.SetDefault("kafka.timeout", 10000)
	options.SetDefault("kafka.group.id", "playbook-dispatcher")
	options.SetDefault("kafka.auto.offset.reset", "latest")
	options.SetDefault("kafka.auto.commit.interval.ms", 5000)
	options.SetDefault("kafka.request.required.acks", -1) // -1 == "all"
	options.SetDefault("kafka.max.poll.interval.ms", 300000)
	options.SetDefault("kafka.message.send.max.retries", 15)
	options.SetDefault("kafka.retry.backoff.ms", 100)
	options.SetDefault("kafka.consumer.max.consecutive.read.errors", 10)
	options.SetDefault("kafka.consumer.read.error.backoff.seconds", 2)

	options.SetDefault("schema.message.response", "./schema/playbookRunResponse.message.yaml")
	options.SetDefault("schema.satmessage.response", "./schema/playbookSatRunResponse.message.yaml")
	options.SetDefault("schema.runner.event", "./schema/ansibleRunnerJobEvent.yaml")
	options.SetDefault("schema.rhcsat.event", "./schema/rhcsatJobEvent.yaml")
	options.SetDefault("schema.api.private", "./schema/private.openapi.yaml")

	options.SetDefault("storage.timeout", 10)
	options.SetDefault("storage.retries", 3)
	options.SetDefault("storage.max.concurrency", 5)
	options.SetDefault("artifact.max.size", 1024*1024)
	options.SetDefault("artifact.max.decompressed.size", 1024*1024)
	options.SetDefault("artifact.truncate.stdout.field.after.lines", 500)
	options.SetDefault("artifact.max.stdout.field.size", 1024)
	options.SetDefault("artifact.max.kafka.message.size", 1024*1024)

	options.SetDefault("satellite.response.full", true)

	options.SetDefault("cloud.connector.impl", "mock")
	options.SetDefault("cloud.connector.host", "cloud-connector")
	options.SetDefault("cloud.connector.port", "8080")
	options.SetDefault("cloud.connector.scheme", "http")
	options.SetDefault("cloud.connector.timeout", 10)
	options.SetDefault("cloud.connector.client.id", "playbook-dispatcher")
	options.SetDefault("cloud.connector.psk", "")
	options.SetDefault("cloud.connector.rps", 100)
	options.SetDefault("cloud.connector.req.bucket", 60)

	options.SetDefault("return.url", "https://cloud.redhat.com/api/ingress/v1/upload")
	options.SetDefault("web.console.url.default", "https://console.redhat.com")
	options.SetDefault("response.interval", "600")

	options.SetDefault("rbac.impl", "mock")
	options.SetDefault("rbac.host", "rbac")
	options.SetDefault("rbac.port", "8080")
	options.SetDefault("rbac.scheme", "http")
	options.SetDefault("rbac.timeout", 10)

	options.SetDefault("inventory.connector.impl", "mock")
	options.SetDefault("inventory.connector.host", "localhost")
	options.SetDefault("inventory.connector.port", "4000")
	options.SetDefault("inventory.connector.scheme", "http")
	options.SetDefault("inventory.connector.ordered.by", "display_name")
	options.SetDefault("inventory.connector.ordered.how", "ASC")
	options.SetDefault("inventory.connector.limit", 100)
	options.SetDefault("inventory.connector.offset", 0)
	options.SetDefault("inventory.connector.timeout", 10)

	options.SetDefault("sources.impl", "mock")
	options.SetDefault("sources.host", "sources")
	options.SetDefault("sources.port", "8080")
	options.SetDefault("sources.scheme", "http")
	options.SetDefault("sources.timeout", 10)

	options.SetDefault("tenant.translator.impl", "dynamic-mock")
	options.SetDefault("tenant.translator.host", "localhost")
	options.SetDefault("tenant.translator.scheme", "http")
	options.SetDefault("tenant.translator.port", "8892")
	options.SetDefault("tenant.translator.timeout", 10)

	options.SetDefault("db.sslmode", "disable")

	options.SetDefault("blocklist.org.ids", "")

	// Kessel authorization configuration
	// Feature flag: master switch for Kessel authorization
	options.SetDefault("kessel.enabled", false)
	// Feature flag: authorization mode matching Unleash variants
	// Valid values: rbac-only, both-rbac-enforces, both-kessel-enforces, kessel-only
	options.SetDefault("kessel.auth.mode", "rbac-only")

	// Kessel client configuration
	options.SetDefault("kessel.url", "localhost:9091")
	options.SetDefault("kessel.auth.enabled", false)
	options.SetDefault("kessel.auth.client.id", "")
	options.SetDefault("kessel.auth.client.secret", "")
	options.SetDefault("kessel.auth.oidc.issuer", "https://sso.redhat.com/auth/realms/redhat-external/protocol/openid-connect/token")
	options.SetDefault("kessel.insecure", true)

	// Unleash feature flag configuration (defaults for non-Clowder environments)
	options.SetDefault("unleash.enabled", false)
	options.SetDefault("unleash.url", "")
	options.SetDefault("unleash.api.token", "")
	options.SetDefault("unleash.app.name", "playbook-dispatcher")
	options.SetDefault("unleash.environment", "development")

	options.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	options.AutomaticEnv()

	if clowder.IsClowderEnabled() {

		cfg := clowder.LoadedConfig
		broker := cfg.Kafka.Brokers[0]

		options.SetDefault("web.port", cfg.PublicPort)
		options.SetDefault("metrics.port", cfg.MetricsPort)
		options.SetDefault("metrics.path", cfg.MetricsPath)

		options.SetDefault("kafka.bootstrap.servers", strings.Join(clowder.KafkaServers, ","))
		options.SetDefault("topic.updates", clowder.KafkaTopics["platform.playbook-dispatcher.runner-updates"].Name)
		options.SetDefault("topic.validation.request", clowder.KafkaTopics["platform.upload.announce"].Name)
		options.SetDefault("topic.validation.response", clowder.KafkaTopics["platform.upload.validation"].Name)

		if broker.Authtype != nil {
			options.Set("kafka.sasl.username", *broker.Sasl.Username)
			options.Set("kafka.sasl.password", *broker.Sasl.Password)
			options.Set("kafka.sasl.mechanism", *broker.Sasl.SaslMechanism)
			options.Set("kafka.sasl.protocol", *broker.Sasl.SecurityProtocol)
		}
		if broker.Cacert != nil {
			caPath, err := cfg.KafkaCa(broker)
			if err != nil {
				panic("Kafka CA failed to write")
			}
			options.Set("kafka.capath", caPath)
		}

		options.SetDefault("log.cw.accessKeyId", cfg.Logging.Cloudwatch.AccessKeyId)
		options.SetDefault("log.cw.secretAccessKey", cfg.Logging.Cloudwatch.SecretAccessKey)
		options.SetDefault("log.cw.region", cfg.Logging.Cloudwatch.Region)
		options.SetDefault("log.cw.group", cfg.Logging.Cloudwatch.LogGroup)
		options.SetDefault("log.cw.flushInterval", "500ms")

		options.SetDefault("db.host", cfg.Database.Hostname)
		options.SetDefault("db.port", cfg.Database.Port)
		options.SetDefault("db.name", cfg.Database.Name)
		options.SetDefault("db.username", cfg.Database.Username)
		options.SetDefault("db.password", cfg.Database.Password)

		if rdsCaPath != nil {
			options.SetDefault("db.ca", *rdsCaPath)
		}

		// Unleash (Feature Flags) configuration from Clowder
		// Clowder provides this in stage/production environments
		if cfg.FeatureFlags != nil {
			unleashURL := ""
			if cfg.FeatureFlags.Hostname != "" && cfg.FeatureFlags.Port != 0 && cfg.FeatureFlags.Scheme != "" {
				unleashURL = fmt.Sprintf("%s://%s:%d/api",
					cfg.FeatureFlags.Scheme,
					cfg.FeatureFlags.Hostname,
					cfg.FeatureFlags.Port)
			}

			if unleashURL != "" {
				options.SetDefault("unleash.url", unleashURL)
				options.SetDefault("unleash.enabled", true)
			}

			if cfg.FeatureFlags.ClientAccessToken != nil {
				options.SetDefault("unleash.api.token", *cfg.FeatureFlags.ClientAccessToken)
			}
		}

		// The v1 kessel-inventory-api lookup (RHCLOUD-40314) was removed.
		// v2 is the cross-cluster signal.

		// RBAC. The v2 URI supplies scheme, host, and port. The client appends /api/rbac/v1/.
		// A mock RBAC impl keeps its configured URL.
		if options.GetString("rbac.impl") == "impl" {
			rbacURL := fmt.Sprintf("%s://%s:%s", options.GetString("rbac.scheme"), options.GetString("rbac.host"), options.GetString("rbac.port"))
			if endpoint, found := clowder.GetV2DependencyEndpoint("rbac", "service"); found && endpoint.Uri != "" {
				parsed, err := url.Parse(endpoint.Uri)
				if err != nil {
					panic(fmt.Sprintf("Clowder v2 rbac/service endpoint %q could not be parsed: %v", endpoint.Uri, err))
				}
				host := parsed.Hostname()
				sanitizedEndpoint := endpoint.Uri
				if host != "" {
					sanitizedEndpoint = fmt.Sprintf("%s://%s", parsed.Scheme, parsed.Host)
				}
				if (parsed.Scheme != "http" && parsed.Scheme != "https") || host == "" {
					panic(fmt.Sprintf("Clowder v2 rbac/service endpoint %q is not an absolute http(s) URL", sanitizedEndpoint))
				}
				portText := parsed.Port()
				if portText == "" {
					if parsed.Scheme == "https" {
						portText = "443"
					} else {
						portText = "80"
					}
				}
				portNumber, err := strconv.Atoi(portText)
				if err != nil || portNumber < 1 || portNumber > 65535 {
					if err != nil {
						panic(fmt.Sprintf("Clowder v2 rbac/service endpoint %q has port %q: %v", sanitizedEndpoint, portText, err))
					}
					panic(fmt.Sprintf("Clowder v2 rbac/service endpoint %q has port %q", sanitizedEndpoint, portText))
				}
				inCluster := strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".svc.cluster.local")
				requiresServiceAuth := endpoint.Authenticated && !inCluster
				if requiresServiceAuth && parsed.Scheme != "https" {
					panic(fmt.Sprintf("Clowder v2 rbac/service endpoint %q requires service auth but is not https", sanitizedEndpoint))
				}
				options.Set("rbac.scheme", parsed.Scheme)
				options.Set("rbac.host", host)
				options.Set("rbac.port", portNumber)
				options.Set("rbac.requires.service.auth", requiresServiceAuth)
				if endpoint.CaCertificate != nil {
					options.Set("rbac.ca", *endpoint.CaCertificate)
				}
				fmt.Printf("Using Clowder v2 rbac/service endpoint %s (requiresServiceAuth=%t)\n", sanitizedEndpoint, requiresServiceAuth)
			} else {
				fmt.Printf("WARNING: Clowder did not provide a v2 rbac/service endpoint; RBAC calls stay on the in-cluster URL %s\n", rbacURL)
			}
		}

		// Sources. The v2 URI supplies scheme, host, and port. The client appends /api/sources/v3.1/.
		// A mock Sources impl keeps its configured URL.
		if options.GetString("sources.impl") == "impl" {
			sourcesURL := fmt.Sprintf("%s://%s:%s", options.GetString("sources.scheme"), options.GetString("sources.host"), options.GetString("sources.port"))
			if endpoint, found := clowder.GetV2DependencyEndpoint("sources-api", "svc"); found && endpoint.Uri != "" {
				parsed, err := url.Parse(endpoint.Uri)
				if err != nil {
					panic(fmt.Sprintf("Clowder v2 sources-api/svc endpoint %q could not be parsed: %v", endpoint.Uri, err))
				}
				host := parsed.Hostname()
				sanitizedEndpoint := endpoint.Uri
				if host != "" {
					sanitizedEndpoint = fmt.Sprintf("%s://%s", parsed.Scheme, parsed.Host)
				}
				if (parsed.Scheme != "http" && parsed.Scheme != "https") || host == "" {
					panic(fmt.Sprintf("Clowder v2 sources-api/svc endpoint %q is not an absolute http(s) URL", sanitizedEndpoint))
				}
				portText := parsed.Port()
				if portText == "" {
					if parsed.Scheme == "https" {
						portText = "443"
					} else {
						portText = "80"
					}
				}
				portNumber, err := strconv.Atoi(portText)
				if err != nil || portNumber < 1 || portNumber > 65535 {
					if err != nil {
						panic(fmt.Sprintf("Clowder v2 sources-api/svc endpoint %q has port %q: %v", sanitizedEndpoint, portText, err))
					}
					panic(fmt.Sprintf("Clowder v2 sources-api/svc endpoint %q has port %q", sanitizedEndpoint, portText))
				}
				inCluster := strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".svc.cluster.local")
				requiresServiceAuth := endpoint.Authenticated && !inCluster
				if requiresServiceAuth && parsed.Scheme != "https" {
					panic(fmt.Sprintf("Clowder v2 sources-api/svc endpoint %q requires service auth but is not https", sanitizedEndpoint))
				}
				options.Set("sources.scheme", parsed.Scheme)
				options.Set("sources.host", host)
				options.Set("sources.port", portNumber)
				options.Set("sources.requires.service.auth", requiresServiceAuth)
				if endpoint.CaCertificate != nil {
					options.Set("sources.ca", *endpoint.CaCertificate)
				}
				fmt.Printf("Using Clowder v2 sources-api/svc endpoint %s (requiresServiceAuth=%t)\n", sanitizedEndpoint, requiresServiceAuth)
			} else {
				fmt.Printf("WARNING: Clowder did not provide a v2 sources-api/svc endpoint; Sources calls stay on the in-cluster URL %s\n", sourcesURL)
			}
		}

		// Kessel. An in-cluster v2 URI is the HTTP port, so the gRPC target
		// stays on kessel.url unless service auth is required.
		if options.GetBool("kessel.enabled") {
			kesselURL := options.GetString("kessel.url")
			if endpoint, found := clowder.GetV2DependencyEndpoint("kessel-inventory", "api"); found && endpoint.Uri != "" {
				parsed, err := url.Parse(endpoint.Uri)
				if err != nil {
					panic(fmt.Sprintf("Clowder v2 kessel-inventory/api endpoint %q could not be parsed: %v", endpoint.Uri, err))
				}
				host := parsed.Hostname()
				sanitizedEndpoint := endpoint.Uri
				if host != "" {
					sanitizedEndpoint = fmt.Sprintf("%s://%s", parsed.Scheme, parsed.Host)
				}
				if (parsed.Scheme != "http" && parsed.Scheme != "https") || host == "" {
					panic(fmt.Sprintf("Clowder v2 kessel-inventory/api endpoint %q is not an absolute http(s) URL", sanitizedEndpoint))
				}
				if portText := parsed.Port(); portText != "" {
					portNumber, err := strconv.Atoi(portText)
					if err != nil || portNumber < 1 || portNumber > 65535 {
						if err != nil {
							panic(fmt.Sprintf("Clowder v2 kessel-inventory/api endpoint %q has port %q: %v", sanitizedEndpoint, portText, err))
						}
						panic(fmt.Sprintf("Clowder v2 kessel-inventory/api endpoint %q has port %q", sanitizedEndpoint, portText))
					}
				}
				inCluster := strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".svc.cluster.local")
				requiresServiceAuth := endpoint.Authenticated && !inCluster
				if requiresServiceAuth && parsed.Scheme != "https" {
					panic(fmt.Sprintf("Clowder v2 kessel-inventory/api endpoint %q requires service auth but is not https", sanitizedEndpoint))
				}
				if requiresServiceAuth {
					target := parsed.Host
					if parsed.Port() == "" {
						target = host + ":443"
					}
					options.Set("kessel.url", target)
					options.Set("kessel.insecure", false)
					options.Set("kessel.auth.enabled", true)
					if endpoint.CaCertificate != nil {
						options.Set("kessel.ca", *endpoint.CaCertificate)
					}
					fmt.Printf("Using Clowder v2 kessel-inventory/api endpoint %s (requiresServiceAuth=true, grpcTarget=%s)\n", sanitizedEndpoint, target)
				} else {
					options.Set("kessel.insecure", true)
					fmt.Printf("Using Clowder v2 kessel-inventory/api endpoint %s (requiresServiceAuth=false, grpcTarget=%s)\n", sanitizedEndpoint, kesselURL)
				}
			} else {
				fmt.Printf("WARNING: Clowder did not provide a v2 kessel-inventory/api endpoint; Kessel gRPC stays on %s\n", kesselURL)
			}
		}
	} else {
		options.SetDefault("web.port", 8000)
		options.SetDefault("metrics.port", 9001)
		options.SetDefault("metrics.path", "/metrics")

		options.SetDefault("kafka.bootstrap.servers", "kafka:29092")
		options.SetDefault("topic.updates", "platform.playbook-dispatcher.runner-updates")
		options.SetDefault("topic.validation.request", "platform.upload.announce")
		options.SetDefault("topic.validation.response", "platform.upload.validation")

		options.SetDefault("db.host", "localhost")
		options.SetDefault("db.port", 5432)
		options.SetDefault("db.name", "insights")
		options.SetDefault("db.username", "insights")
		options.SetDefault("db.password", "insights")
	}

	// A bad CA fails here, in the same load as a bad v2 URI. The HTTP and gRPC
	// clients still build their TLS config from the path.
	for _, ca := range []struct {
		name string
		path string
	}{
		{"RBAC", options.GetString("rbac.ca")},
		{"Sources", options.GetString("sources.ca")},
		{"Kessel", options.GetString("kessel.ca")},
	} {
		if ca.path == "" {
			continue
		}
		pemBytes, err := os.ReadFile(ca.path)
		if err != nil {
			panic(fmt.Sprintf("%s CA certificate %q could not be loaded: %v", ca.name, ca.path, err))
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pemBytes) {
			panic(fmt.Sprintf("%s CA certificate %q could not be loaded: parse CA certificate %s", ca.name, ca.path, ca.path))
		}
	}

	return options
}
