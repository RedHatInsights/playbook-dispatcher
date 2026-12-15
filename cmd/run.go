package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"playbook-dispatcher/internal/api"
	"playbook-dispatcher/internal/common/config"
	"playbook-dispatcher/internal/common/kessel"
	"playbook-dispatcher/internal/common/unleash"
	"playbook-dispatcher/internal/common/utils"
	responseConsumer "playbook-dispatcher/internal/response-consumer"
	"playbook-dispatcher/internal/validator"
	"sync"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/labstack/echo/v4"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const shutdownTimeout = 20 * time.Second

type startModuleFn = func(
	ctx context.Context,
	cfg *viper.Viper,
	errors chan<- error,
	ready, live *utils.ProbeHandler,
	wg *sync.WaitGroup,
)

func run(cmd *cobra.Command, args []string) error {
	modules, err := cmd.Flags().GetStringSlice("module")
	utils.DieOnError(err)

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	errors := make(chan error, 1)

	log := utils.GetLoggerOrDie()
	defer utils.CloseLogger()
	cfg := config.Get()

	// Log Kessel configuration at startup
	if cfg.GetBool("kessel.enabled") {
		log.Infow("Kessel authorization enabled",
			"mode", cfg.GetString("kessel.auth.mode"),
			"mode_source", "environment variable (may be overridden by Unleash per-request)",
			"url", cfg.GetString("kessel.url"),
			"auth_enabled", cfg.GetBool("kessel.auth.enabled"),
			"insecure", cfg.GetBool("kessel.insecure"))
	} else {
		log.Info("Kessel authorization disabled, using RBAC only")
	}

	// Log Unleash configuration at startup
	if cfg.GetBool("unleash.enabled") {
		log.Infow("Unleash feature flags enabled",
			"url", cfg.GetString("unleash.url"),
			"app_name", cfg.GetString("unleash.app.name"),
			"environment", cfg.GetString("unleash.environment"))
		// Note: Do NOT log unleash.api.token (sensitive)
	} else {
		log.Info("Unleash feature flags disabled")
	}

	// Initialize Unleash client (non-fatal if it fails)
	if err := unleash.Initialize(cfg, log); err != nil {
		// Log warning but continue - application will fall back to environment variables
		log.Warnw("Failed to initialize Unleash client, will use environment variables for feature flags",
			"error", err)
	}
	// Ensure Unleash client is closed on shutdown
	defer unleash.Close()

	// Initialize Kessel client (non-fatal if it fails)
	// only two endpoints rely on kessel, so not implementing a panic here
	if err := kessel.Initialize(context.Background(), cfg, log); err != nil {
		// Log warning but continue - application will use RBAC-only mode
		log.Warnw("Failed to initialize Kessel client, will use RBAC-only authorization mode",
			"error", err)
	}
	// an authenticated RBAC endpoint must never be called without a token, so this is fatal
	if cfg.GetBool("rbac.authenticated") && kessel.Credentials() == nil {
		if err := kessel.InitCredentials(context.Background(), cfg, log); err != nil {
			return fmt.Errorf("rbac endpoint is authenticated: %w", err)
		}
	}
	defer func() {
		if err := kessel.Close(); err != nil {
			log.Warnw("Failed to close Kessel client", "error", err)
		}
	}()

	metricsServer := echo.New()
	metricsServer.HideBanner = true
	metricsServer.Debug = false

	readinessProbeHandler := &utils.ProbeHandler{}
	livenessProbeHandler := &utils.ProbeHandler{}

	metricsServer.GET("/ready", readinessProbeHandler.Check)
	metricsServer.GET("/live", livenessProbeHandler.Check)
	metricsServer.GET(cfg.GetString("metrics.path"), echo.WrapHandler(promhttp.Handler()))

	wg := sync.WaitGroup{}

	ctx, stop := context.WithCancel(utils.SetLog(context.Background(), log))
	defer shutdown(metricsServer, log, &wg)
	defer stop()

	for _, module := range modules {
		log.Infof("Starting module %s", module)

		var startModule startModuleFn

		switch module {
		case moduleApi:
			startModule = api.Start
		case moduleResponseConsumer:
			startModule = responseConsumer.Start
		case moduleValidator:
			startModule = validator.Start
		default:
			return fmt.Errorf("Unknown module %s", module)
		}

		startModule(ctx, cfg, errors, readinessProbeHandler, livenessProbeHandler, &wg)
	}

	log.Infof("Listening on service port %d", cfg.GetInt("metrics.port"))
	go func() {
		errors <- metricsServer.Start(fmt.Sprintf("0.0.0.0:%d", cfg.GetInt("metrics.port")))
	}()

	log.Infow("Playbook dispatcher started", "version", cfg.GetString("build.commit"))

	// stop on signal or error, whatever comes first
	select {
	case signal := <-signals:
		log.Infow("Shutting down", "signal", signal)
		return nil
	case error := <-errors:
		log.Errorw("Shutting down", "error", error)
		return error
	}
}

func shutdown(server *echo.Echo, log *zap.SugaredLogger, wg *sync.WaitGroup) {
	defer func() {
		if err := log.Sync(); err != nil {
			log.Error(err)
		}
	}()

	defer log.Info("Shutdown complete")

	if err := utils.WgWaitFor(wg, shutdownTimeout); err != nil {
		log.Warn(err)
	}

	ctx, cancel := context.WithTimeout(utils.SetLog(context.Background(), log), shutdownTimeout)
	defer cancel()

	utils.StopServer(ctx, server)
}
