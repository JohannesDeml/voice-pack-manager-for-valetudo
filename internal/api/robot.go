package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/library"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/robot"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/valetudo"
)

// robotSettingsJSON is the robot settings as the UI sees them: the password
// itself is never sent back.
type robotSettingsJSON struct {
	Address     string `json:"address"`
	Username    string `json:"username"`
	HasPassword bool   `json:"hasPassword"`
}

// robotSettingsInput is what the UI sends. A missing password keeps the
// saved one, as long as the address stays the same: the password is never
// sent to another address than the one it was entered for.
type robotSettingsInput struct {
	Address  string  `json:"address"`
	Username string  `json:"username"`
	Password *string `json:"password"`
}

func (in robotSettingsInput) apply(saved robot.Settings) robot.Settings {
	out := robot.Settings{Address: in.Address, Username: in.Username}
	switch {
	case in.Password != nil:
		out.Password = *in.Password
	case sameAddress(in.Address, saved.Address):
		out.Password = saved.Password
	}
	return out
}

func sameAddress(a, b string) bool {
	ua, err1 := valetudo.ParseAddress(a)
	ub, err2 := valetudo.ParseAddress(b)
	return err1 == nil && err2 == nil && ua.String() == ub.String()
}

func toRobotSettingsJSON(s robot.Settings) robotSettingsJSON {
	return robotSettingsJSON{Address: s.Address, Username: s.Username, HasPassword: s.Password != ""}
}

func (s *Server) robotEnabled(w http.ResponseWriter) bool {
	if s.Robot == nil {
		writeError(w, http.StatusNotImplemented, "installing on a robot is turned off")
		return false
	}
	return true
}

func (s *Server) getRobot(w http.ResponseWriter, r *http.Request) {
	if !s.robotEnabled(w) {
		return
	}
	set, err := s.Robot.Settings.Load()
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toRobotSettingsJSON(set))
}

func (s *Server) putRobot(w http.ResponseWriter, r *http.Request) {
	if !s.robotEnabled(w) {
		return
	}
	var body robotSettingsInput
	if err := readJSON(w, r, &body); err != nil {
		s.fail(w, err)
		return
	}
	saved, err := s.Robot.Settings.Load()
	if err != nil {
		s.fail(w, err)
		return
	}
	set, err := s.Robot.Settings.Save(body.apply(saved))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toRobotSettingsJSON(set))
}

type robotStatusJSON struct {
	Name            string                 `json:"name"`
	Address         string                 `json:"address"`
	ValetudoVersion string                 `json:"valetudoVersion"`
	VoicePacks      bool                   `json:"voicePacks"`
	CanLocate       bool                   `json:"canLocate"`
	CurrentLanguage string                 `json:"currentLanguage,omitempty"`
	Operation       valetudo.OperationType `json:"operation,omitempty"`
}

// checkRobot connects to the robot and says what it is. The body may hold
// settings to try before saving them; without one the saved ones are used.
func (s *Server) checkRobot(w http.ResponseWriter, r *http.Request) {
	if !s.robotEnabled(w) {
		return
	}
	saved, err := s.Robot.Settings.Load()
	if err != nil {
		s.fail(w, err)
		return
	}
	set := saved
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		s.fail(w, err)
		return
	}
	if len(bytes.TrimSpace(raw)) > 0 {
		var body robotSettingsInput
		if err := json.Unmarshal(raw, &body); err != nil {
			writeError(w, http.StatusBadRequest, "request body: "+err.Error())
			return
		}
		set = body.apply(saved)
	}
	client, err := set.Client()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	info, err := client.Robot(ctx)
	if err != nil {
		robotError(w, err)
		return
	}
	out := robotStatusJSON{Name: info.Name(), Address: client.Base.String()}
	out.ValetudoVersion, _ = client.Version(ctx)
	caps, err := client.Capabilities(ctx)
	if err != nil {
		robotError(w, err)
		return
	}
	out.VoicePacks = valetudo.HasCapability(caps, valetudo.VoicePackCapability)
	out.CanLocate = valetudo.HasCapability(caps, valetudo.LocateCapability)
	if out.VoicePacks {
		if st, err := client.VoicePackStatus(ctx); err == nil {
			out.CurrentLanguage, out.Operation = st.CurrentLanguage, st.Operation.Type
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// robotError answers with an error talking to the robot and a hint.
func robotError(w http.ResponseWriter, err error) {
	var ce *valetudo.ConnectError
	switch {
	case errors.Is(err, valetudo.ErrUnauthorized):
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error": "Valetudo asks for a login.",
			"hint":  "Enter the username and password you set in Valetudo.",
		})
	case errors.As(err, &ce):
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error": "Can't reach the robot at this address.",
			"hint":  "Check the address, and that the robot is switched on and in the same network as this computer.",
		})
	default:
		writeError(w, http.StatusBadGateway, err.Error())
	}
}

// locateRobot makes the robot say where it is, to hear its voice.
func (s *Server) locateRobot(w http.ResponseWriter, r *http.Request) {
	if !s.robotEnabled(w) {
		return
	}
	set, err := s.Robot.Settings.Load()
	if err != nil {
		s.fail(w, err)
		return
	}
	client, err := set.Client()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := client.Locate(r.Context()); err != nil {
		robotError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// installPack starts installing a pack on the robot; GET /api/install
// reports the progress.
func (s *Server) installPack(w http.ResponseWriter, r *http.Request) {
	if !s.robotEnabled(w) {
		return
	}
	job, err := s.Robot.Start(ref(r))
	switch {
	case err == nil:
		writeJSON(w, http.StatusAccepted, job)
	case errors.Is(err, library.ErrNotFound):
		s.fail(w, err)
	case errors.Is(err, robot.ErrBusy):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) installStatus(w http.ResponseWriter, r *http.Request) {
	if !s.robotEnabled(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]*robot.Job{"job": s.Robot.Current()})
}
