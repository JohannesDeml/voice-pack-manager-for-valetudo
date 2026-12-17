package valetudo

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/voicepack"
)

// Fake is a pretend robot running Valetudo, for tests and for trying the app
// without a robot. It downloads voice packs like a robot would, checks them
// and pretends to install them.
type Fake struct {
	Manufacturer, Model string
	// Username and Password, if set, are required (Valetudo's basic auth).
	Username, Password string
	// NoVoicePacks leaves out the VoicePackManagementCapability.
	NoVoicePacks bool
	// Step is how long each pretend progress step takes (default 300 ms).
	Step time.Duration
	// StatusDelay is how long after an install request the status still
	// shows the previous state, as on real robots.
	StatusDelay time.Duration
	// StayAt100 leaves the status at "installing 100 %" after an install
	// instead of going back to idle, as some robots may.
	StayAt100 bool
	Log       *slog.Logger

	mu        sync.Mutex
	status    VoicePackStatus
	installed []FakeInstall
	located   int
}

// FakeInstall is a pack the fake robot installed, or failed to.
type FakeInstall struct {
	URL, Language, Hash string
	Sounds              int
	Err                 string
}

// Installs returns the packs the robot was asked to install so far.
func (f *Fake) Installs() []FakeInstall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]FakeInstall(nil), f.installed...)
}

// Located returns how often the robot was asked to say where it is.
func (f *Fake) Located() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.located
}

func (f *Fake) logf(format string, args ...any) {
	if f.Log != nil {
		f.Log.Info(fmt.Sprintf(format, args...))
	}
}

// Handler serves the parts of Valetudo's API the app uses.
func (f *Fake) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v2/robot", func(w http.ResponseWriter, r *http.Request) {
		fakeJSON(w, RobotInfo{Manufacturer: or(f.Manufacturer, "Roborock"), ModelName: or(f.Model, "S5 (pretend)")})
	})
	mux.HandleFunc("GET /api/v2/valetudo/log/content", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("[2026-12-17T12:00:00.000Z] [INFO] Fake robot started\n[2026-12-17T12:00:01.000Z] [INFO] Voice pack requested\n"))
	})
	mux.HandleFunc("GET /api/v2/valetudo/version", func(w http.ResponseWriter, r *http.Request) {
		fakeJSON(w, map[string]string{"release": "2099.01.0-fake", "commit": "fake"})
	})
	mux.HandleFunc("GET /api/v2/robot/capabilities", func(w http.ResponseWriter, r *http.Request) {
		caps := []string{"BasicControlCapability", LocateCapability}
		if !f.NoVoicePacks {
			caps = append(caps, VoicePackCapability)
		}
		fakeJSON(w, caps)
	})
	mux.HandleFunc("PUT /api/v2/robot/capabilities/"+LocateCapability, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.located++
		f.mu.Unlock()
		f.logf("fake robot: \"I'm over here!\"")
		w.Write([]byte("OK"))
	})
	if !f.NoVoicePacks {
		mux.HandleFunc("GET /api/v2/robot/capabilities/"+VoicePackCapability, func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			s := f.status
			f.mu.Unlock()
			if s.Operation.Type == "" {
				s.Operation.Type = Idle
			}
			if s.CurrentLanguage == "" {
				s.CurrentLanguage = "EN"
			}
			fakeJSON(w, s)
		})
		mux.HandleFunc("PUT /api/v2/robot/capabilities/"+VoicePackCapability, f.install)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.Username != "" || f.Password != "" {
			u, p, ok := r.BasicAuth()
			if !ok || u != f.Username || p != f.Password {
				w.Header().Set("WWW-Authenticate", `Basic realm="Valetudo"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (f *Fake) install(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action, URL, Language, Hash string
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Action != "download" || body.URL == "" {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if op := f.status.Operation; op.Type == Downloading || op.Type == Installing && (op.Progress == nil || *op.Progress < 100) {
		http.Error(w, "busy", http.StatusInternalServerError)
		return
	}
	f.logf("fake robot: downloading voice pack from %s", body.URL)
	go func() {
		if f.StatusDelay > 0 {
			time.Sleep(f.StatusDelay)
		}
		f.mu.Lock()
		f.setStatus(Downloading, 0)
		f.mu.Unlock()
		f.run(body.URL, body.Language, body.Hash)
	}()
	w.Write([]byte("OK"))
}

// SetStatus sets what the robot reports, like a failed earlier install.
func (f *Fake) SetStatus(t OperationType, progress float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setStatus(t, progress)
}

// setStatus must be called with f.mu held.
func (f *Fake) setStatus(t OperationType, progress float64) {
	f.status.Operation.Type = t
	f.status.Operation.Progress = nil
	if t == Downloading || t == Installing {
		f.status.Operation.Progress = &progress
	}
}

func (f *Fake) run(url, language, hash string) {
	step := f.Step
	if step == 0 {
		step = 300 * time.Millisecond
	}
	result := FakeInstall{URL: url, Language: language, Hash: hash}
	fail := func(format string, args ...any) {
		result.Err = fmt.Sprintf(format, args...)
		f.logf("fake robot: install failed: %s", result.Err)
		f.mu.Lock()
		f.setStatus(Failed, 0)
		f.installed = append(f.installed, result)
		f.mu.Unlock()
	}

	res, err := (&http.Client{Timeout: time.Minute}).Get(url)
	if err != nil {
		fail("download: %v", err)
		return
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 300<<20))
	res.Body.Close()
	if err != nil || res.StatusCode != http.StatusOK {
		fail("download: %v %s", err, res.Status)
		return
	}
	sum := md5.Sum(data)
	if hash != "" && !strings.EqualFold(hash, hex.EncodeToString(sum[:])) {
		fail("checksum mismatch")
		return
	}
	for p := 25.0; p <= 100; p += 25 {
		time.Sleep(step)
		f.mu.Lock()
		f.setStatus(Downloading, p)
		f.mu.Unlock()
	}
	pack, err := voicepack.Read(bytes.NewReader(data))
	if err != nil {
		fail("not a voice pack: %v", err)
		return
	}
	result.Sounds = len(pack.Files)
	for p := 0.0; p <= 100; p += 50 {
		f.mu.Lock()
		f.setStatus(Installing, p)
		f.mu.Unlock()
		time.Sleep(step)
	}
	f.mu.Lock()
	if f.StayAt100 {
		f.setStatus(Installing, 100)
	} else {
		f.setStatus(Idle, 0)
	}
	f.status.CurrentLanguage = strings.ToUpper(or(language, "VA"))
	f.installed = append(f.installed, result)
	f.mu.Unlock()
	f.logf("fake robot: installed a voice pack with %d sounds", result.Sounds)
}

func fakeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
