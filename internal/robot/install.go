package robot

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/valetudo"
)

// DefaultLANPort is the port the pack is served on for the robot, if free.
// A fixed port keeps firewall rules that name it working.
const DefaultLANPort = 8738

// Phase is the step an install is at.
type Phase string

const (
	Preparing   Phase = "preparing"   // building the pack file
	Connecting  Phase = "connecting"  // asking the robot to install it
	Waiting     Phase = "waiting"     // until the robot fetches the file
	Downloading Phase = "downloading" // the robot downloads the pack
	Installing  Phase = "installing"  // the robot installs it
	Done        Phase = "done"
	Failed      Phase = "failed"
)

// Job is one install, as shown to the user.
type Job struct {
	ID       string      `json:"id"`
	Pack     library.Ref `json:"pack"`
	PackName string      `json:"packName"`
	Robot    string      `json:"robot"`
	Phase    Phase       `json:"phase"`
	// Progress of the current phase from 0 to 1; -1 if unknown.
	Progress float64 `json:"progress"`
	// FailedIn is the phase a failed job stopped in.
	FailedIn Phase `json:"failedIn,omitempty"`
	// Error and Hint explain a failure: what happened and what to try.
	Error string `json:"error,omitempty"`
	Hint  string `json:"hint,omitempty"`
	// ValetudoLog is the end of Valetudo's own log after a failure, which
	// may say why the robot didn't take the pack.
	ValetudoLog []string `json:"valetudoLog,omitempty"`
	// URL is where the robot downloads the pack from.
	URL      string    `json:"url,omitempty"`
	Size     int64     `json:"size"`
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished,omitzero"`
}

// Active reports whether the job is still running.
func (j *Job) Active() bool { return j.Phase != Done && j.Phase != Failed }

// ErrBusy is returned when an install is already running.
var ErrBusy = errors.New("another voice pack is being installed; wait until it is done")

// Installer installs packs, one at a time.
type Installer struct {
	Library  *library.Library
	Settings *Store
	Log      *slog.Logger
	// LANPort is the port to serve packs on (DefaultLANPort if 0, any free
	// port if -1); if it is taken, any free port is used.
	LANPort int
	// Poll is how often the robot is asked for its progress (default 1 s).
	Poll time.Duration
	// WaitForFetch is how long the robot may take to start downloading the
	// pack before the install counts as failed (default 60 s).
	WaitForFetch time.Duration
	// Timeout limits a whole install (default 10 minutes).
	Timeout time.Duration
	// Settle is how long after the request a status left over from before
	// is ignored (default 5 s).
	Settle time.Duration

	mu  sync.Mutex
	job *Job
}

// Current returns a copy of the current or last job, or nil.
func (in *Installer) Current() *Job {
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.job == nil {
		return nil
	}
	j := *in.job
	return &j
}

// Busy reports whether an install is running.
func (in *Installer) Busy() bool {
	j := in.Current()
	return j != nil && j.Active()
}

func (in *Installer) update(change func(j *Job)) {
	in.mu.Lock()
	defer in.mu.Unlock()
	change(in.job)
}

// Start begins installing a pack on the robot in the settings. It returns at
// once; Current reports the progress.
func (in *Installer) Start(ref library.Ref) (*Job, error) {
	p, err := in.Library.Get(ref)
	if err != nil {
		return nil, err
	}
	set, err := in.Settings.Load()
	if err != nil {
		return nil, err
	}
	if !set.Configured() {
		return nil, errors.New("set up the robot's address first")
	}
	client, err := set.Client()
	if err != nil {
		return nil, err
	}

	in.mu.Lock()
	if in.job != nil && in.job.Active() {
		in.mu.Unlock()
		return nil, ErrBusy
	}
	in.job = &Job{
		ID: randomHex(8), Pack: ref, PackName: p.Name, Robot: client.Base.Host,
		Phase: Preparing, Progress: -1, Started: time.Now(),
	}
	j := *in.job
	in.mu.Unlock()

	go in.run(p, client)
	return &j, nil
}

// valetudoLog fetches the end of Valetudo's log, and writes it to ours.
func (in *Installer) valetudoLog(client *valetudo.Client) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	lines, err := client.LogTail(ctx, 30)
	if in.Log != nil {
		if err != nil {
			in.Log.Warn("could not read Valetudo's log", "err", err)
		}
		for _, l := range lines {
			in.Log.Info("valetudo log", "line", l)
		}
	}
	return lines
}

// failure is an error with a hint for the user.
type failure struct{ msg, hint string }

func (f failure) Error() string { return f.msg }

func (in *Installer) run(p *library.Pack, client *valetudo.Client) {
	timeout := or(in.Timeout, 10*time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := in.install(ctx, p, client)
	var vlog []string
	if err != nil && !errors.Is(err, valetudo.ErrUnauthorized) {
		vlog = in.valetudoLog(client)
	}
	in.update(func(j *Job) {
		j.ValetudoLog = vlog
		j.Finished = time.Now()
		if err == nil {
			j.Phase, j.Progress = Done, 1
			return
		}
		j.FailedIn, j.Phase, j.Error = j.Phase, Failed, err.Error()
		var f failure
		if errors.As(err, &f) {
			j.Hint = f.hint
		} else {
			j.Hint = hintFor(err)
		}
		if errors.Is(err, context.DeadlineExceeded) {
			j.Error = "The robot did not finish installing the pack in time."
			j.Hint = "Check in Valetudo whether the robot is still busy, then try again."
		}
	})
	if in.Log != nil {
		if err != nil {
			in.Log.Warn("install failed", "pack", p.Ref, "err", err)
		} else {
			in.Log.Info("install done", "pack", p.Ref)
		}
	}
}

func (in *Installer) install(ctx context.Context, p *library.Pack, client *valetudo.Client) error {
	// Build the pack file.
	var buf bytes.Buffer
	if err := in.Library.Export(p.Ref, &buf); err != nil {
		return fmt.Errorf("building the pack: %w", err)
	}
	data := buf.Bytes()
	sum := md5.Sum(data)
	hash := hex.EncodeToString(sum[:])
	in.update(func(j *Job) { j.Phase, j.Size = Connecting, int64(len(data)) })

	// Check the robot.
	info, err := client.Robot(ctx)
	if err != nil {
		return err
	}
	in.update(func(j *Job) { j.Robot = info.Name() })
	caps, err := client.Capabilities(ctx)
	if err != nil {
		return err
	}
	if !valetudo.HasCapability(caps, valetudo.VoicePackCapability) {
		return failure{"This robot can't install voice packs through Valetudo.",
			"Valetudo offers voice packs only for some robots (for example most Roborock models)."}
	}
	status, err := client.VoicePackStatus(ctx)
	if err != nil {
		return err
	}
	// Some robots stay at "installing 100 %" after an install; that isn't
	// busy.
	if busy(status) {
		return failure{"The robot is busy installing another voice pack.", "Wait a minute and try again."}
	}

	// Serve the pack where the robot can reach this computer.
	ip, err := client.LocalIP(ctx)
	if err != nil {
		return err
	}
	srv, err := in.serve(ip, data)
	if err != nil {
		return failure{"Can't share the pack in your network: " + err.Error(), ""}
	}
	defer srv.close()
	in.update(func(j *Job) { j.URL = srv.url })

	lang := language(in.Library, p)
	in.logInfo("asking the robot to install", "pack", p.Ref, "url", srv.url, "language", lang,
		"md5", hash, "bytes", len(data), "status", status.Operation.Type)
	if err := client.InstallVoicePack(ctx, srv.url, lang, hash); err != nil {
		return err
	}
	in.logInfo("Valetudo accepted the install request")
	in.update(func(j *Job) { j.Phase = Waiting })
	put := time.Now()
	before := status.Operation
	// For a few seconds after the request the robot may still report the
	// state of the last install (like "error" after a failed one), until it
	// got to this one.
	settle := or(in.Settle, 5*time.Second)

	// Follow the progress until the robot is idle again after having
	// fetched the pack.
	poll := or(in.Poll, time.Second)
	waitForFetch := or(in.WaitForFetch, 60*time.Second)
	started := time.Now()
	sawWork, idleCount, fullCount := false, 0, 0
	lastSeen := ""
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
		status, err := client.VoicePackStatus(ctx)
		if err != nil {
			var ce *valetudo.ConnectError
			if errors.As(err, &ce) {
				// The robot may be busy or restarting its voice service;
				// keep asking until the timeout.
				continue
			}
			return err
		}
		served, fetched := srv.progress()
		op := status.Operation
		if seen := fmt.Sprintf("%s %v", op.Type, progressText(op.Progress)); seen != lastSeen {
			lastSeen = seen
			in.logInfo("robot status", "operation", op.Type, "progress", progressText(op.Progress),
				"language", status.CurrentLanguage,
				"served", served, "seconds", int(time.Since(put).Seconds()))
		}
		if served == 0 && time.Since(put) < settle && (op.Type == before.Type || op.Type == valetudo.Failed) {
			continue
		}
		switch op.Type {
		case valetudo.Failed:
			if !fetched && served == 0 {
				return failure{"The robot could not download the pack from this computer (" + srv.url + ").",
					"Allow incoming connections for Voice Pack Manager in your firewall, and check that this computer and the robot are in the same network."}
			}
			return failure{"The robot could not install the pack.",
				"Try again. If it keeps failing, check the robot's logs in Valetudo."}
		case valetudo.Downloading, valetudo.Installing:
			sawWork, idleCount = true, 0
			phase := Downloading
			if op.Type == valetudo.Installing {
				phase = Installing
			}
			progress := -1.0
			if op.Progress != nil {
				progress = min(max(*op.Progress/100, 0), 1)
			} else if phase == Downloading && len(data) > 0 {
				progress = min(float64(served)/float64(len(data)), 1)
			}
			in.update(func(j *Job) { j.Phase, j.Progress = phase, progress })
			// Some robots may stay at "installing 100 %" instead of going
			// back to idle.
			if phase == Installing && progress >= 1 && fetched {
				if fullCount++; fullCount >= 5 {
					return nil
				}
			} else {
				fullCount = 0
			}
		default: // idle
			switch {
			case sawWork || fetched:
				idleCount++
				if fetched && !sawWork {
					in.update(func(j *Job) { j.Phase, j.Progress = Installing, -1 })
				}
				// Some robots report idle for a moment between steps.
				if idleCount >= 3 {
					return nil
				}
			case served > 0:
				in.update(func(j *Job) {
					j.Phase, j.Progress = Downloading, min(float64(served)/float64(len(data)), 1)
				})
			case time.Since(started) > waitForFetch:
				return failure{"The robot did not download the pack from this computer (" + srv.url + ").",
					"Allow incoming connections for Voice Pack Manager in your firewall, and check that this computer and the robot are in the same network (not a guest network)."}
			}
		}
	}
}

func (in *Installer) logInfo(msg string, args ...any) {
	if in.Log != nil {
		in.Log.Info(msg, args...)
	}
}

func progressText(p *float64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", *p)
}

// builtInLanguages are the voices robots come with. Asked to install a pack
// with one of these languages, a robot may switch to its built-in voice
// instead of downloading the pack (seen with English on a Roborock: it never
// fetched the pack), so such packs are sent as custom ones.
var builtInLanguages = map[string]bool{"en": true, "prc": true, "tw": true, "zh": true}

// language returns the language code to send with a pack: the pack's own or
// that of the pack it was made from, or "va", which Valetudo's docs suggest
// for custom packs, for none or a built-in one.
func language(lib *library.Library, p *library.Pack) string {
	lang := p.Language
	if lang == "" && p.Base != nil {
		if b, err := lib.Get(*p.Base); err == nil {
			lang = b.Language
		}
	}
	if lang == "" || builtInLanguages[lang] {
		return "va"
	}
	return lang
}

// hintFor suggests what to do about an error talking to the robot.
func hintFor(err error) string {
	var ce *valetudo.ConnectError
	switch {
	case errors.Is(err, valetudo.ErrUnauthorized):
		return "Valetudo asks for a login. Enter its username and password in the robot settings."
	case errors.As(err, &ce):
		return "Check the address, and that the robot is switched on and in the same network as this computer."
	}
	return ""
}

// packServer serves one pack file in the local network, at a URL with a
// random part, until it is closed.
type packServer struct {
	url     string
	srv     *http.Server
	served  atomic.Int64
	fetched atomic.Bool
}

func (in *Installer) serve(ip net.IP, data []byte) (*packServer, error) {
	port := in.LANPort
	switch port {
	case 0:
		port = DefaultLANPort
	case -1:
		port = 0
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		ln, err = net.Listen("tcp", net.JoinHostPort(ip.String(), "0"))
	}
	if err != nil {
		return nil, err
	}
	ps := &packServer{}
	path := "/voice-pack/" + randomHex(16) + ".pkg"
	ps.url = "http://" + ln.Addr().String() + path
	modTime := time.Now()
	ps.srv = &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if in.Log != nil {
				in.Log.Info("robot request", "method", r.Method, "path", r.URL.Path, "from", r.RemoteAddr)
			}
			if r.URL.Path != path || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			// Count per request: a robot may retry or ask for ranges.
			var n atomic.Int64
			cw := &countingWriter{ResponseWriter: w, n: &n, max: &ps.served}
			http.ServeContent(cw, r, "voice-pack.pkg", modTime, bytes.NewReader(data))
			if r.Method == http.MethodGet && n.Load() >= int64(len(data)) {
				ps.fetched.Store(true)
			}
		}),
	}
	go ps.srv.Serve(ln)
	return ps, nil
}

// progress returns the bytes sent so far and whether the whole file was.
func (ps *packServer) progress() (int64, bool) { return ps.served.Load(), ps.fetched.Load() }

func (ps *packServer) close() {
	// Give a download that is still running a moment to finish.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ps.srv.Shutdown(ctx)
}

// countingWriter counts the bytes of one response in n, and keeps the
// largest count of all responses in max.
type countingWriter struct {
	http.ResponseWriter
	n, max *atomic.Int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	total := w.n.Add(int64(n))
	for {
		m := w.max.Load()
		if total <= m || w.max.CompareAndSwap(m, total) {
			break
		}
	}
	return n, err
}

// busy reports whether the robot is installing a pack right now.
func busy(s valetudo.VoicePackStatus) bool {
	op := s.Operation
	switch op.Type {
	case valetudo.Downloading:
		return true
	case valetudo.Installing:
		return op.Progress == nil || *op.Progress < 100
	}
	return false
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func or[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}
