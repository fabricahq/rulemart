package main

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// env is where a command finds the repository and the verification directory.
type env struct {
	// repo is the Skillmart checkout's root, where up builds the web server from.
	repo string
	// dir is the verification directory: SKILLMART_VERIFY_DIR, or .verify-skillmart in the repository. It holds run/,
	// scratch state that down removes, and evidence/, which nothing here ever removes.
	dir string
}

// newEnv finds the repository from the working directory, or SKILLMART_REPO.
func newEnv() (*env, error) {
	repo := os.Getenv("SKILLMART_REPO")
	if repo == "" {
		out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
		if err != nil {
			return nil, fail("run control-skillmart from inside the Skillmart checkout, or set SKILLMART_REPO to its root", "find the Skillmart checkout: %v", err)
		}
		repo = strings.TrimSpace(string(out))
	}
	if _, err := os.Stat(filepath.Join(repo, "cmd", "web", "main.go")); err != nil {
		return nil, fail("set SKILLMART_REPO to the Skillmart checkout's root", "%s is not a Skillmart checkout: no cmd/web/main.go", repo)
	}
	dir := os.Getenv("SKILLMART_VERIFY_DIR")
	if dir == "" {
		dir = filepath.Join(repo, ".verify-skillmart")
	}
	return &env{repo: repo, dir: dir}, nil
}

func (e *env) runDir() string       { return filepath.Join(e.dir, "run") }
func (e *env) statePath() string    { return filepath.Join(e.runDir(), "state.json") }
func (e *env) evidenceRoot() string { return filepath.Join(e.dir, "evidence") }

// state records what up started, so later commands reach the same instance and down stops exactly it.
type state struct {
	RunID string `json:"run_id"`
	// Started is when up finished, in RFC 3339.
	Started string `json:"started"`
	// Revision is the commit the web server was built from, with "-dirty" when the checkout had changes.
	Revision string `json:"revision"`
	Port     int    `json:"port"`
	BaseURL  string `json:"base_url"`
	WebPID   int    `json:"web_pid"`
	// WebBinary is the path of the built server, which doctor and down match against the process's command line so
	// they never signal a process up didn't start.
	WebBinary string `json:"web_binary"`
	WebLog    string `json:"web_log"`
	// Database is the database the server reads. DatabaseCreated is true when up created it, so down drops it; false
	// when up was told to use an existing one, which down leaves alone.
	Database        string `json:"database"`
	DatabaseCreated bool   `json:"database_created"`
	ChromePID       int    `json:"chrome_pid"`
	ChromePort      int    `json:"chrome_port"`
	ChromeProfile   string `json:"chrome_profile"`
	// TargetID is the Chrome tab every browser command drives.
	TargetID string `json:"target_id"`
	// Evidence is this run's evidence directory; Seq numbers the artifacts in it, in the order commands made them.
	Evidence string `json:"evidence"`
	Seq      int    `json:"seq"`
}

// errNotUp is returned when no instance is recorded.
var errNotUp = &hintError{msg: "no verification instance is up", hint: "run control-skillmart up first"}

// loadState reads the recorded instance.
func (e *env) loadState() (*state, error) {
	data, err := os.ReadFile(e.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNotUp
	}
	if err != nil {
		return nil, fmt.Errorf("read state %s: %v", e.statePath(), err)
	}
	var s state
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fail("run control-skillmart down, then up", "parse state %s: %v", e.statePath(), err)
	}
	return &s, nil
}

// saveState writes s atomically.
func (e *env) saveState(s *state) error {
	if err := os.MkdirAll(e.runDir(), 0o755); err != nil {
		return fmt.Errorf("create %s: %v", e.runDir(), err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := e.statePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write state: %v", err)
	}
	return os.Rename(tmp, e.statePath())
}

// newRunID names a run by when it started, so evidence directories sort in time order, then by a random suffix, so two
// runs started in the same second, such as from two checkouts, never share a database.
func newRunID(now time.Time) string {
	return now.Format("20060102-150405") + "-" + hex.EncodeToString(binary.BigEndian.AppendUint16(nil, uint16(rand.Uint32())))
}
