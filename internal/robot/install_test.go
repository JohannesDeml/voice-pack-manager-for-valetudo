package robot

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/valetudo"
)

func setup(t *testing.T, robot http.Handler, set Settings) (*Installer, library.Ref) {
	t.Helper()
	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../voicepack/testdata/dummy.pkg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Import(bytes.NewReader(data), library.ImportOptions{Kind: library.Official, Language: "de"}); err != nil {
		t.Fatal(err)
	}
	remix, err := lib.Remix(library.Ref{Kind: library.Official, Slug: "de"}, "Mine")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(robot)
	t.Cleanup(srv.Close)
	if set.Address == "" {
		set.Address = srv.URL
	}
	store := &Store{Path: filepath.Join(t.TempDir(), "settings.json")}
	if _, err := store.Save(set); err != nil {
		t.Fatal(err)
	}
	in := &Installer{
		Library: lib, Settings: store, LANPort: -1,
		Poll: 20 * time.Millisecond, WaitForFetch: 500 * time.Millisecond, Timeout: 10 * time.Second,
		Settle: 100 * time.Millisecond,
	}
	return in, remix.Ref
}

// wait waits for the job to end and returns it.
func wait(t *testing.T, in *Installer) *Job {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if j := in.Current(); j != nil && !j.Active() {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("install did not finish: %+v", in.Current())
	return nil
}

func TestInstall(t *testing.T) {
	fake := &valetudo.Fake{Step: 10 * time.Millisecond}
	in, ref := setup(t, fake.Handler(), Settings{})

	j, err := in.Start(ref)
	if err != nil {
		t.Fatal(err)
	}
	if j.PackName != "Mine" || !j.Active() {
		t.Fatalf("started %+v", j)
	}
	if _, err := in.Start(ref); !errors.Is(err, ErrBusy) {
		t.Fatalf("second start: %v", err)
	}
	j = wait(t, in)
	if j.Phase != Done || j.Robot != "Roborock S5 (pretend)" || j.Size == 0 {
		t.Fatalf("job %+v", j)
	}
	installs := fake.Installs()
	if len(installs) != 1 || installs[0].Err != "" || installs[0].Sounds != 5 || installs[0].Language != "de" || len(installs[0].Hash) != 32 {
		t.Fatalf("installs %+v", installs)
	}
	if in.Busy() {
		t.Fatal("still busy")
	}
	// The pack is no longer served afterwards.
	if res, err := http.Get(j.URL); err == nil {
		res.Body.Close()
		t.Fatalf("pack still served: %s", res.Status)
	}
}

func TestInstallWithLogin(t *testing.T) {
	fake := &valetudo.Fake{Step: time.Millisecond, Username: "u", Password: "p"}
	in, ref := setup(t, fake.Handler(), Settings{})
	if _, err := in.Start(ref); err != nil {
		t.Fatal(err)
	}
	j := wait(t, in)
	if j.Phase != Failed || !strings.Contains(j.Hint, "username") {
		t.Fatalf("without login: %+v", j)
	}

	set, _ := in.Settings.Load()
	set.Username, set.Password = "u", "p"
	in.Settings.Save(set)
	if _, err := in.Start(ref); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, in); j.Phase != Done {
		t.Fatalf("with login: %+v", j)
	}
}

func TestInstallFailures(t *testing.T) {
	t.Run("no voice packs", func(t *testing.T) {
		in, ref := setup(t, (&valetudo.Fake{NoVoicePacks: true}).Handler(), Settings{})
		in.Start(ref)
		if j := wait(t, in); j.Phase != Failed || !strings.Contains(j.Error, "can't install voice packs") {
			t.Fatalf("%+v", j)
		}
	})
	t.Run("robot never fetches", func(t *testing.T) {
		// A robot that accepts the request but never downloads the pack.
		fake := &valetudo.Fake{}
		h := fake.Handler()
		robot := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, valetudo.VoicePackCapability) {
				w.Write([]byte("OK"))
				return
			}
			h.ServeHTTP(w, r)
		})
		in, ref := setup(t, robot, Settings{})
		in.Start(ref)
		j := wait(t, in)
		if j.Phase != Failed || !strings.Contains(j.Hint, "firewall") {
			t.Fatalf("%+v", j)
		}
		// Valetudo's log comes along, to tell why.
		if len(j.ValetudoLog) != 2 || !strings.Contains(j.ValetudoLog[1], "Voice pack requested") {
			t.Fatalf("Valetudo's log: %q", j.ValetudoLog)
		}
	})
	t.Run("unreachable", func(t *testing.T) {
		in, ref := setup(t, http.NotFoundHandler(), Settings{Address: "http://127.0.0.1:1"})
		in.Start(ref)
		if j := wait(t, in); j.Phase != Failed || !strings.Contains(j.Hint, "address") {
			t.Fatalf("%+v", j)
		}
	})
	t.Run("not configured", func(t *testing.T) {
		in, ref := setup(t, http.NotFoundHandler(), Settings{})
		in.Settings.Save(Settings{})
		if _, err := in.Start(ref); err == nil {
			t.Fatal("started without an address")
		}
	})
}

func TestParseAddressAndSettings(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.50":                     "http://192.168.1.50",
		" valetudo.local ":                 "http://valetudo.local",
		"http://192.168.1.50:8080/#/robot": "http://192.168.1.50:8080",
		"https://robot.example/":           "https://robot.example",
	} {
		u, err := valetudo.ParseAddress(in)
		if err != nil || u.String() != want {
			t.Errorf("ParseAddress(%q) = %v, %v; want %s", in, u, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://x", "http://", "http://user:pw@host"} {
		if _, err := valetudo.ParseAddress(bad); err == nil {
			t.Errorf("ParseAddress(%q) accepted", bad)
		}
	}

	store := &Store{Path: filepath.Join(t.TempDir(), "sub", "settings.json")}
	if s, err := store.Load(); err != nil || s.Configured() {
		t.Fatalf("empty store: %+v %v", s, err)
	}
	if _, err := store.Save(Settings{Address: "10.0.0.2/", Password: "secret"}); err != nil {
		t.Fatal(err)
	}
	s, err := store.Load()
	if err != nil || s.Address != "http://10.0.0.2" || s.Password != "secret" {
		t.Fatalf("loaded %+v %v", s, err)
	}
	if info, err := os.Stat(store.Path); err == nil && info.Mode().Perm()&0o077 != 0 {
		t.Errorf("settings file is readable by others: %v", info.Mode())
	}
}

func TestInstallAfterFailureWithLateStatus(t *testing.T) {
	// The robot still reports the failure of an earlier install for a while
	// after the request.
	fake := &valetudo.Fake{Step: 5 * time.Millisecond, StatusDelay: 300 * time.Millisecond}
	fake.SetStatus(valetudo.Failed, 0)
	in, ref := setup(t, fake.Handler(), Settings{})
	in.Settle = 2 * time.Second
	if _, err := in.Start(ref); err != nil {
		t.Fatal(err)
	}
	if j := wait(t, in); j.Phase != Done {
		t.Fatalf("%+v", j)
	}
}

func TestInstallOnRobotStuckAt100(t *testing.T) {
	fake := &valetudo.Fake{Step: 5 * time.Millisecond, StayAt100: true}
	in, ref := setup(t, fake.Handler(), Settings{})
	for i := 0; i < 2; i++ {
		if _, err := in.Start(ref); err != nil {
			t.Fatal(err)
		}
		if j := wait(t, in); j.Phase != Done {
			t.Fatalf("install %d: %+v", i+1, j)
		}
	}
	if n := len(fake.Installs()); n != 2 {
		t.Fatalf("%d installs", n)
	}
}

// Packs in a language the robot has built in go as custom packs ("va"):
// asked for "en", a Roborock didn't download the pack at all.
func TestInstallBuiltInLanguageAsCustom(t *testing.T) {
	fake := &valetudo.Fake{Step: time.Millisecond}
	in, _ := setup(t, fake.Handler(), Settings{})
	data, err := os.ReadFile("../voicepack/testdata/dummy.pkg")
	if err != nil {
		t.Fatal(err)
	}
	en, err := in.Library.Import(bytes.NewReader(data), library.ImportOptions{Kind: library.Official, Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	in.Start(en.Ref)
	if j := wait(t, in); j.Phase != Done {
		t.Fatalf("%+v", j)
	}
	if got := fake.Installs(); len(got) != 1 || got[0].Language != "va" {
		t.Fatalf("installs %+v", got)
	}
}
