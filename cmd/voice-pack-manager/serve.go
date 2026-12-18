package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	voicepackmanager "github.com/johannesdeml/voice-pack-manager-for-valetudo"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/api"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/catalog"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/platform"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/robot"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/version"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/web"
)

// defaultPort is tried first, so the URL stays the same between runs (and
// the Vite dev server knows where to send API calls). If it is taken by
// something else, any free port is used.
const defaultPort = 8737

// startGrace is how long the app waits for a first browser tab before it
// quits: opening a browser can take a while.
const startGrace = 5 * time.Minute

func serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	dataDir := fs.String("data", "", "library folder (default: ~/"+platform.DataDirName+")")
	configDir := fs.String("config", "", "settings folder (default: the system's config folder)")
	port := fs.Int("port", defaultPort, "port on localhost; 0 picks a free one")
	noBrowser := fs.Bool("no-browser", false, "don't open the browser")
	idleExit := fs.Duration("idle-exit", time.Minute, "quit this long after the last browser tab closed; 0 never (default 0 with -no-browser)")
	logFile := fs.String("log-file", "", "write the log to this file instead of the terminal")
	catalogURL := fs.String("catalog-url", catalog.DefaultURL, "catalog of official packs; empty turns downloads off")
	verbose := fs.Bool("v", false, "log every request")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *noBrowser && !flagSet(fs, "idle-exit") {
		*idleExit = 0
	}

	var logOut io.Writer = os.Stderr
	if *logFile == "" && !hasConsole {
		// Started without a terminal (Windows GUI build): log to a file.
		if d, err := platform.DefaultConfigDir(); err == nil {
			*logFile = filepath.Join(d, "log.txt")
		}
	}
	if *logFile != "" {
		os.MkdirAll(filepath.Dir(*logFile), 0o755)
		f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		logOut = f
	}
	level := slog.LevelInfo
	if *verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(logOut, &slog.HandlerOptions{Level: level}))

	if *dataDir == "" {
		d, err := platform.DefaultDataDir()
		if err != nil {
			return err
		}
		*dataDir = d
		// The default used to be Documents/Voice Pack Manager.
		switch old, err := platform.MoveOldDataDir(d); {
		case err != nil:
			log.Warn("could not move the library to its new place; using the old one", "from", old, "to", d, "err", err)
			*dataDir = old
		case old != "":
			log.Info("moved the library to its new place", "from", old, "to", d)
		}
	}
	if abs, err := filepath.Abs(*dataDir); err == nil {
		*dataDir = abs
	}
	if *configDir == "" {
		d, err := platform.DefaultConfigDir()
		if err != nil {
			return err
		}
		*configDir = d
	}

	ui, built := web.Assets()
	if !built {
		log.Warn("the UI is not built into this binary; use the Vite dev server or run `just build`")
		ui = nil
	}

	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil && *port == defaultPort && !flagSet(fs, "port") {
		// Is it the app itself, started before with the same library?
		// Then show that one instead of starting a second.
		if url, ok := runningInstance(*port, *dataDir); ok {
			log.Info("the app is already running; opening it", "url", url)
			if !*noBrowser {
				return platform.OpenBrowser(url)
			}
			fmt.Fprintf(os.Stderr, "Voice Pack Manager is already running at %s\n", url)
			return nil
		}
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return err
	}

	lib, err := library.Open(*dataDir)
	if err != nil {
		ln.Close()
		return fmt.Errorf("opening library: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	presence := api.NewPresence()
	installer := &robot.Installer{
		Library:  lib,
		Settings: &robot.Store{Path: filepath.Join(*configDir, "robot.json")},
		Log:      log,
	}
	srv := &api.Server{
		Library: lib, UI: ui, Version: version.Version, Licenses: voicepackmanager.Licenses(), Log: log, OpenFolder: platform.OpenFolder,
		Robot: installer, Presence: presence, Quit: stop,
	}
	if *catalogURL != "" {
		srv.Catalog = &catalog.Client{URL: *catalogURL, CacheDir: filepath.Join(lib.Root(), ".cache")}
	}

	// localhost, not 127.0.0.1: the API only answers requests for localhost
	// host names, and browsers treat localhost as a secure context (needed
	// for the microphone).
	url := fmt.Sprintf("http://localhost:%d/", ln.Addr().(*net.TCPAddr).Port)

	server := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	// Serve returns as soon as Shutdown starts; wait for it to finish, so
	// answers being sent (like the one to "quit") still get out.
	shutDown := make(chan struct{})
	go func() {
		defer close(shutDown)
		<-ctx.Done()
		log.Info("quitting")
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	if *idleExit > 0 {
		go quitWhenIdle(ctx, stop, presence, installer, *idleExit, log)
	}

	log.Info("Voice Pack Manager is running", "url", url, "library", lib.Root(), "version", version.Version)
	if hasConsole && *logFile == "" {
		fmt.Fprintf(os.Stderr, "\n  Open %s in your browser. Press Ctrl+C to quit.\n\n", url)
	}
	if !*noBrowser && built {
		if err := platform.OpenBrowser(url); err != nil {
			log.Warn("could not open the browser", "err", err)
		}
	}
	if err := server.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutDown
	return nil
}

// quitWhenIdle quits once no browser tab has had the app open for idle (or
// for startGrace if none ever did), unless an install is running.
func quitWhenIdle(ctx context.Context, quit func(), p *api.Presence, in *robot.Installer, idle time.Duration, log *slog.Logger) {
	tick := time.NewTicker(min(idle/4, 5*time.Second))
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		limit := idle
		if !p.Seen() {
			limit = max(idle, startGrace)
		}
		if p.Idle() >= limit && !in.Busy() {
			log.Info("no browser tab has the app open; quitting", "idle", p.Idle().Round(time.Second))
			quit()
			return
		}
	}
}

// runningInstance reports whether the app runs on port with the same
// library, and its URL.
func runningInstance(port int, dataDir string) (string, bool) {
	url := fmt.Sprintf("http://localhost:%d/", port)
	client := &http.Client{Timeout: 2 * time.Second}
	res, err := client.Get(url + "api/info")
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	var info api.InfoJSON
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&info); err != nil {
		return "", false
	}
	return url, info.App == api.AppID && sameDir(info.DataDir, dataDir)
}

func sameDir(a, b string) bool {
	if a == b {
		return true
	}
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

func flagSet(fs *flag.FlagSet, name string) bool {
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}
