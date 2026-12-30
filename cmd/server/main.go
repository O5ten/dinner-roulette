// Command server runs the dinner roulette.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	// Embedding the timezone database lets the container run on distroless.
	_ "time/tzdata"

	"github.com/O5ten/dinner-roulette/internal/auth"
	"github.com/O5ten/dinner-roulette/internal/config"
	"github.com/O5ten/dinner-roulette/internal/demo"
	"github.com/O5ten/dinner-roulette/internal/store"
	"github.com/O5ten/dinner-roulette/internal/web"
)

var version = "dev"

func main() {
	var (
		checkConfig = flag.Bool("check-config", false, "load and validate config.yaml, then exit")
		showVersion = flag.Bool("version", false, "print the version and exit")
		demoMode    = flag.Bool("demo", false, "run a throwaway demo: password \"demo\", a year of made-up dinners, banner on every page")
	)
	flag.Parse()
	if *demoMode {
		os.Setenv("DEMO", "true")
	}
	if *showVersion {
		fmt.Println(version)
		return
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(log)

	if *checkConfig {
		path := os.Getenv("CONFIG_PATH")
		if path == "" {
			path = "config.yaml"
		}
		cfg, err := config.Load(path)
		if err != nil {
			log.Error("configuration is not valid", "err", err)
			os.Exit(1)
		}
		log.Info("configuration is valid", "path", path, "title", cfg.Site.Title,
			"weekday", cfg.Day, "time", cfg.Dinner.Time, "timezone", cfg.Site.Timezone)
		return
	}
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	rt, err := config.LoadRuntime()
	if err != nil {
		return err
	}
	cfg, err := config.Load(rt.ConfigPath)
	if err != nil {
		return err
	}
	if dir := dirOf(rt.DBPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	st, err := store.Open(rt.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	empty, err := st.Empty(ctx)
	if err != nil {
		return err
	}
	switch {
	case rt.Demo && empty:
		if err := demo.Seed(ctx, st, time.Now().In(cfg.Location), cfg.Day); err != nil {
			return fmt.Errorf("seed demo: %w", err)
		}
		log.Warn("DEMO MODE — the password is \"demo\"; do not keep anything here", "database", rt.DBPath)
	case rt.Demo:
		log.Warn("DEMO MODE on an existing database; not seeding again", "database", rt.DBPath)
	case empty:
		n, err := demo.SeedThemes(ctx, st)
		if err != nil {
			return err
		}
		log.Info("empty database: seeded the starter themes", "themes", n)
	}

	guard := auth.New(rt.Password, rt.SessionSecret, rt.SessionMaxAge, strings.HasPrefix(rt.BaseURL, "https://"))
	srv, err := web.New(cfg, rt, st, guard, log)
	if err != nil {
		return err
	}
	httpSrv := &http.Server{
		Addr:              rt.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", rt.ListenAddr, "base_url", rt.BaseURL, "version", version)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return httpSrv.Shutdown(shut)
}

func dirOf(p string) string {
	i := strings.LastIndex(p, "/")
	if i <= 0 {
		return ""
	}
	return p[:i]
}
