package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	gatewayclientset "sigs.k8s.io/gateway-api/pkg/client/clientset/versioned"

	"github.com/avanier/autocomplete-controller/internal/config"
	"github.com/avanier/autocomplete-controller/internal/controller"
	"github.com/avanier/autocomplete-controller/internal/httpapi"
	"github.com/avanier/autocomplete-controller/internal/index"
	"github.com/avanier/autocomplete-controller/internal/logging"
)

// Set at link time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := newRootCommand().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "autocomplete-controller",
		Short:        "Watch Kubernetes hostnames and serve browser OpenSearch autocomplete",
		Version:      version,
		SilenceUsage: true,
		RunE:         run,
	}
	config.BindFlags(cmd.Flags())
	config.InitViper()
	return cmd
}

func run(cmd *cobra.Command, _ []string) error {
	cfg := config.Load()
	logger := logging.Setup(cfg.LogLevel, cfg.LogFormat)

	restConfig, err := buildRESTConfig(cfg.KubeConfig)
	if err != nil {
		return fmt.Errorf("kubernetes config: %w", err)
	}

	kubeClient, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return fmt.Errorf("kubernetes client: %w", err)
	}

	gatewayClient, err := gatewayclientset.NewForConfig(restConfig)
	if err != nil {
		return fmt.Errorf("gateway-api client: %w", err)
	}

	idx := index.New()
	ctrl := controller.New(cfg, idx, kubeClient, gatewayClient, logger)

	api := httpapi.New(idx, httpapi.Options{
		PublicBaseURL:         cfg.PublicBaseURL,
		OpenSearchShortName:   cfg.OpenSearchShortName,
		OpenSearchDescription: cfg.OpenSearchDescription,
		SuggestLimit:          cfg.SuggestLimit,
		Ready:                 ctrl.Ready,
	}, logger)

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 2)

	go func() {
		logger.Info().Msg("starting kubernetes informers")
		if err := ctrl.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			errCh <- fmt.Errorf("controller: %w", err)
			return
		}
		errCh <- nil
	}()

	srv := &http.Server{
		Addr:              cfg.ListenAddress,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info().Str("addr", cfg.ListenAddress).Msg("starting HTTP server")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http server: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		logger.Info().Msg("shutting down")
	case err := <-errCh:
		if err != nil {
			stop()
			return err
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("HTTP shutdown")
	}
	return nil
}

func buildRESTConfig(kubeconfig string) (*rest.Config, error) {
	if kubeconfig != "" {
		return clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	if cfg, err := rest.InClusterConfig(); err == nil {
		return cfg, nil
	}
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	configOverrides := &clientcmd.ConfigOverrides{}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides).ClientConfig()
}
