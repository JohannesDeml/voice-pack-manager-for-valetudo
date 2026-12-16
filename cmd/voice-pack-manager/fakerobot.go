package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/valetudo"
)

// fakeRobot runs a pretend robot with Valetudo's API, to try installing
// packs without a robot: enter its address in the app.
func fakeRobot(args []string) error {
	fs := flag.NewFlagSet("fake-robot", flag.ContinueOnError)
	port := fs.Int("port", 8090, "port to listen on")
	user := fs.String("user", "", "require this username (Valetudo's login)")
	pass := fs.String("password", "", "require this password")
	noVoice := fs.Bool("no-voice-packs", false, "pretend the robot can't install voice packs")
	step := fs.Duration("step", 700*time.Millisecond, "time per pretend progress step")
	if err := fs.Parse(args); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	fake := &valetudo.Fake{Username: *user, Password: *pass, NoVoicePacks: *noVoice, Step: *step, Log: log}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(*port))
	fmt.Fprintf(os.Stderr, "\n  Pretend robot running. Robot address for the app: http://%s\n\n", addr)
	srv := &http.Server{Addr: addr, Handler: fake.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}
