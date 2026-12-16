package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/api"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/catalog"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/platform"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/robot"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/web"
)

// defaultPort is tried first, so the URL stays the same between runs (and
// the Vite dev server knows where to send API calls). If it is taken, any
// free port is used.
const defaultPort = 8737

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dataDir := fs.String("data", "", "library folder (default: Documents/"+platform.AppName+")")
	port := fs.Int("port", defaultPort, "port on localhost; 0 picks a free one")
	noBrowser := fs.Bool("no-browser", false, "don't open the browser")
	verbose := fs.Bool("v", false, "log every request")
	configDir := fs.String("config", "", "settings folder (default: the system's config folder)")
	catalogURL := fs.String("catalog-url", catalog.DefaultURL, "catalog of official packs; empty turns downloads off")
	if err := fs.Parse(args); err != nil {
		return err
	}

	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	if *dataDir == "" {
		d, err := platform.DefaultDataDir()
		if err != nil {
			return err
		}
		*dataDir = d
	}
	lib, err := library.Open(*dataDir)
	if err != nil {
		return fmt.Errorf("opening library: %w", err)
	}

	ui, built := web.Assets()
	if !built {
		log.Warn("the UI is not built into this binary; use the Vite dev server or run `just build`")
		ui = nil
	}
	srv := &api.Server{Library: lib, UI: ui, Version: version, Log: log, OpenFolder: platform.OpenFolder}
	if *configDir == "" {
		d, err := platform.DefaultConfigDir()
		if err != nil {
			return err
		}
		*configDir = d
	}
	srv.Robot = &robot.Installer{
		Library:  lib,
		Settings: &robot.Store{Path: filepath.Join(*configDir, "robot.json")},
		Log:      log,
	}
	if *catalogURL != "" {
		srv.Catalog = &catalog.Client{URL: *catalogURL, CacheDir: filepath.Join(lib.Root(), ".cache")}
	}

	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil && *port == defaultPort && !flagSet(fs, "port") {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return err
	}
	// localhost, not 127.0.0.1: the API only answers requests for localhost
	// host names, and browsers treat localhost as a secure context (needed
	// for the microphone).
	url := fmt.Sprintf("http://localhost:%d/", ln.Addr().(*net.TCPAddr).Port)

	server := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()

	log.Info("Voice Pack Manager is running", "url", url, "library", lib.Root())
	fmt.Fprintf(os.Stderr, "\n  Open %s in your browser. Press Ctrl+C to quit.\n\n", url)
	if !*noBrowser && built {
		if err := platform.OpenBrowser(url); err != nil {
			log.Warn("could not open the browser", "err", err)
		}
	}
	if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func flagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
