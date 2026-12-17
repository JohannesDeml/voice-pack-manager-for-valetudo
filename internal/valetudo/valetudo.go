// Package valetudo talks to the REST API of a robot running Valetudo: who
// the robot is, and installing voice packs through its
// VoicePackManagementCapability.
package valetudo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// VoicePackCapability is the capability that installs voice packs.
const VoicePackCapability = "VoicePackManagementCapability"

// LocateCapability makes the robot say where it is, which is a quick way to
// hear its voice.
const LocateCapability = "LocateCapability"

// OperationType is what the robot is doing with voice packs.
type OperationType string

const (
	Idle        OperationType = "idle"
	Downloading OperationType = "downloading"
	Installing  OperationType = "installing"
	Failed      OperationType = "error"
)

// VoicePackStatus is the state of the VoicePackManagementCapability.
type VoicePackStatus struct {
	CurrentLanguage string `json:"currentLanguage"`
	Operation       struct {
		Type OperationType `json:"type"`
		// Progress is in percent, when the robot reports it.
		Progress *float64 `json:"progress,omitempty"`
	} `json:"operationStatus"`
}

// RobotInfo describes the robot.
type RobotInfo struct {
	Manufacturer string `json:"manufacturer"`
	ModelName    string `json:"modelName"`
}

// Name is "Roborock S5", or what of it is known.
func (r RobotInfo) Name() string {
	n := strings.TrimSpace(r.Manufacturer + " " + r.ModelName)
	if n == "" {
		return "Robot"
	}
	return n
}

// Client is a client for one robot.
type Client struct {
	// Base is the robot's address, like http://192.168.1.50.
	Base               *url.URL
	Username, Password string
	HTTP               *http.Client
}

// ErrUnauthorized is returned when Valetudo asks for a login.
var ErrUnauthorized = errors.New("valetudo: wrong or missing username and password")

// ParseAddress turns what a user types ("192.168.1.50", "valetudo.local",
// "http://robot/#/settings") into the robot's base URL.
func ParseAddress(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("enter the robot's address")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, fmt.Errorf("%q is not a robot address; enter something like 192.168.1.50", strings.TrimSpace(s))
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host}, nil
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base.JoinPath(path).String(), rd)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" || c.Password != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	res, err := c.http().Do(req)
	if err != nil {
		return &ConnectError{Err: err}
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return ErrUnauthorized
	case res.StatusCode == http.StatusNotFound:
		return fmt.Errorf("valetudo: %s not found; is this a robot running Valetudo?", path)
	case res.StatusCode >= 300:
		msg := strings.TrimSpace(string(data))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return fmt.Errorf("valetudo: %s %s: %s %s", method, path, res.Status, msg)
	}
	if raw, ok := out.(*[]byte); ok {
		*raw = data
		return nil
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("valetudo: unexpected answer to %s; is this a robot running Valetudo?", path)
		}
	}
	return nil
}

// ConnectError means the robot could not be reached at all.
type ConnectError struct{ Err error }

func (e *ConnectError) Error() string { return "valetudo: can't reach the robot: " + e.Err.Error() }
func (e *ConnectError) Unwrap() error { return e.Err }

// Robot returns the robot's manufacturer and model.
func (c *Client) Robot(ctx context.Context) (RobotInfo, error) {
	var r RobotInfo
	err := c.do(ctx, http.MethodGet, "/api/v2/robot", nil, &r)
	return r, err
}

// Version returns Valetudo's release, like "2024.02.0".
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct {
		Release string `json:"release"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v2/valetudo/version", nil, &v)
	return v.Release, err
}

// Capabilities lists what the robot can do, like "LocateCapability".
func (c *Client) Capabilities(ctx context.Context) ([]string, error) {
	var caps []string
	err := c.do(ctx, http.MethodGet, "/api/v2/robot/capabilities", nil, &caps)
	return caps, err
}

// HasCapability reports whether caps contains name.
func HasCapability(caps []string, name string) bool { return slices.Contains(caps, name) }

// VoicePackStatus returns what the robot is doing with voice packs.
func (c *Client) VoicePackStatus(ctx context.Context) (VoicePackStatus, error) {
	var s VoicePackStatus
	err := c.do(ctx, http.MethodGet, "/api/v2/robot/capabilities/"+VoicePackCapability, nil, &s)
	if err == nil && s.Operation.Type == "" {
		s.Operation.Type = Idle
	}
	return s, err
}

// InstallVoicePack tells the robot to download a voice pack from url and
// install it. hash is the pack's MD5 checksum in hex.
func (c *Client) InstallVoicePack(ctx context.Context, packURL, language, hash string) error {
	return c.do(ctx, http.MethodPut, "/api/v2/robot/capabilities/"+VoicePackCapability, map[string]string{
		"action":   "download",
		"url":      packURL,
		"language": language,
		"hash":     hash,
	}, nil)
}

// LogTail returns the last lines of Valetudo's own log (what its web UI
// shows under Log), at most n.
func (c *Client) LogTail(ctx context.Context, n int) ([]string, error) {
	var data []byte
	if err := c.do(ctx, http.MethodGet, "/api/v2/valetudo/log/content", nil, &data); err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, nil
}

// Locate makes the robot say where it is.
func (c *Client) Locate(ctx context.Context) error {
	return c.do(ctx, http.MethodPut, "/api/v2/robot/capabilities/"+LocateCapability, map[string]string{"action": "locate"}, nil)
}

// LocalIP returns this computer's address on the network that reaches the
// robot: the address the robot can download files from.
func (c *Client) LocalIP(ctx context.Context) (net.IP, error) {
	host, port := c.Base.Hostname(), c.Base.Port()
	if port == "" {
		port = "80"
		if c.Base.Scheme == "https" {
			port = "443"
		}
	}
	var d net.Dialer
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, &ConnectError{Err: err}
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.TCPAddr).IP, nil
}
