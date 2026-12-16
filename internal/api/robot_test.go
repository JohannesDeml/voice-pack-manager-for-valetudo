package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/robot"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/valetudo"
)

func TestRobotSettingsCheckAndInstall(t *testing.T) {
	fake := &valetudo.Fake{Step: time.Millisecond, Username: "admin", Password: "pw"}
	robotSrv := httptest.NewServer(fake.Handler())
	defer robotSrv.Close()

	lib, err := library.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Import(bytes.NewReader(dummy(t)), library.ImportOptions{Kind: library.Official, Language: "de"}); err != nil {
		t.Fatal(err)
	}
	inst := &robot.Installer{
		Library: lib, Settings: &robot.Store{Path: filepath.Join(t.TempDir(), "robot.json")},
		LANPort: -1, Poll: 10 * time.Millisecond,
	}
	h := (&Server{Library: lib, Robot: inst}).Handler()

	if got := decode[robotSettingsJSON](t, do(t, h, "GET", "/api/robot", nil)); got.Address != "" {
		t.Fatalf("initial settings %+v", got)
	}
	if rec := do(t, h, "POST", "/api/packs/official/de/install", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("install without robot: %d", rec.Code)
	}

	// Trying settings before saving them: wrong login, then right.
	addr := strings.TrimPrefix(robotSrv.URL, "http://")
	rec := do(t, h, "POST", "/api/robot/check", []byte(`{"address":"`+addr+`"}`))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "login") {
		t.Fatalf("check without login: %d %s", rec.Code, rec.Body)
	}
	rec = do(t, h, "POST", "/api/robot/check", []byte(`{"address":"`+addr+`","username":"admin","password":"pw"}`))
	status := decode[robotStatusJSON](t, rec)
	if rec.Code != http.StatusOK || !status.VoicePacks || !status.CanLocate || status.Name == "" {
		t.Fatalf("check: %d %+v", rec.Code, status)
	}

	rec = do(t, h, "PUT", "/api/robot", []byte(`{"address":"`+addr+`","username":"admin","password":"pw"}`))
	saved := decode[robotSettingsJSON](t, rec)
	if saved.Address != robotSrv.URL || !saved.HasPassword || strings.Contains(rec.Body.String(), "pw\"") {
		t.Fatalf("saved %+v (%s)", saved, rec.Body)
	}
	// Saving again without a password keeps it.
	do(t, h, "PUT", "/api/robot", []byte(`{"address":"`+addr+`","username":"admin"}`))
	if rec := do(t, h, "POST", "/api/robot/check", nil); rec.Code != http.StatusOK {
		t.Fatalf("check with saved settings: %d %s", rec.Code, rec.Body)
	}
	// The saved password is not sent to another address.
	if rec := do(t, h, "POST", "/api/robot/check", []byte(`{"address":"127.0.0.1:1","username":"admin"}`)); rec.Code != http.StatusBadGateway {
		t.Fatalf("check other address: %d", rec.Code)
	}
	if got := (robotSettingsInput{Address: "10.0.0.9", Username: "admin"}).apply(robot.Settings{Address: robotSrv.URL, Password: "pw"}); got.Password != "" {
		t.Fatalf("password reused for another address: %+v", got)
	}
	if rec := do(t, h, "POST", "/api/robot/locate", nil); rec.Code != http.StatusNoContent || fake.Located() != 1 {
		t.Fatalf("locate: %d", rec.Code)
	}

	rec = do(t, h, "POST", "/api/packs/official/de/install", nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("install: %d %s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(10 * time.Second)
	var job *robot.Job
	for time.Now().Before(deadline) {
		job = decode[map[string]*robot.Job](t, do(t, h, "GET", "/api/install", nil))["job"]
		if job != nil && !job.Active() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job == nil || job.Phase != robot.Done || len(fake.Installs()) != 1 {
		t.Fatalf("job %+v, installs %+v", job, fake.Installs())
	}
	if rec := do(t, h, "POST", "/api/packs/remix/nope/install", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown pack: %d", rec.Code)
	}
}
