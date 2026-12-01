package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The local Postgres that make db starts, and the logins its Makefile names.
const (
	pgContainer      = "skillmart-postgres"
	pgAddr           = "127.0.0.1:55432"
	ownerLogin       = "postgres:postgres"
	webLogin         = "skillmart_web:skillmart-web-local"
	workerLogin      = "skillmart_worker:skillmart-worker-local"
	defaultLibrary   = "https://github.com/fabricahq/public-library"
	defaultChrome    = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	ownersPort       = 8080
	readyLogLine     = `"msg":"serving Skillmart"`
	defaultViewportW = 1280
	defaultViewportH = 900
)

// databaseURL is the connection string of database as login on the local Postgres.
func databaseURL(login, database string) string {
	return fmt.Sprintf("postgres://%s@%s/%s?sslmode=disable", login, pgAddr, database)
}

// freshDatabaseName is the database up creates for run.
func freshDatabaseName(runID string) string {
	return "skillmart_verify_" + strings.ReplaceAll(runID, "-", "_")
}

// checkPort refuses the owner's port and any port something already listens on.
func checkPort(port int) error {
	if port == ownersPort {
		return fail("pass --port with another port, such as 8190", "port %d is where make web and make web-dev serve the developer's own instance; a verification run never uses it", port)
	}
	if port < 1024 || port > 65535 {
		return &usageError{msg: fmt.Sprintf("port %d is out of range", port), hint: "pass --port between 1024 and 65535"}
	}
	if c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond); err == nil {
		c.Close()
		return fail("pass --port with a free port, or run control-skillmart doctor if it is an instance of yours", "something already listens on 127.0.0.1:%d", port)
	}
	return nil
}

// freePort asks the kernel for a free loopback port.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("find a free port: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// upPlan is what up will do, in order, which --dry-run prints.
type upPlan struct {
	RunID     string   `json:"run_id"`
	Port      int      `json:"port"`
	Database  string   `json:"database"`
	Fresh     bool     `json:"fresh_database"`
	Libraries []string `json:"libraries"`
	Steps     []string `json:"steps"`
	Evidence  string   `json:"evidence"`
}

func runUp(e *env, args []string) (any, error) {
	fs := newFlags("up")
	port := fs.Int("port", 8190, "port the web server serves at on 127.0.0.1; never 8080, the developer's own instance")
	db := fs.String("db", "fresh", "fresh: create, migrate, and ingest a database of this run's own, which down drops; existing: serve the database --database names, which down leaves alone")
	database := fs.String("database", "skillmart", "with --db existing, the local database to serve")
	var libraries multiFlag
	fs.Var(&libraries, "library", "with --db fresh, a library's GitHub URL to ingest; repeat for several (default "+defaultLibrary+")")
	from := fs.String("from", "", "with --db fresh and one --library, fetch its release tags from this Git URL or directory instead of GitHub, as make ingest FROM= does")
	chrome := fs.String("chrome", envOr("CHROME", defaultChrome), "Chrome's executable")
	headed := fs.Bool("headed", false, "show Chrome's window instead of running it headless")
	scale := fs.Float64("scale", 1, "device scale factor of screenshots, such as 2 for sharp images")
	dryRun := fs.Bool("dry-run", false, "print what up would do and change nothing")
	if _, err := parseFlags(fs, args, commands["up"].summary, commands["up"].example); err != nil {
		return nil, err
	}
	if *db != "fresh" && *db != "existing" {
		return nil, &usageError{msg: fmt.Sprintf("--db %q is neither fresh nor existing", *db), hint: "pass --db fresh or --db existing"}
	}
	if len(libraries) == 0 {
		libraries = multiFlag{defaultLibrary}
	}
	if *from != "" && len(libraries) != 1 {
		return nil, &usageError{msg: "--from needs exactly one --library", hint: "pass the library whose releases --from holds, such as --library " + defaultLibrary}
	}
	if s, err := e.loadState(); err == nil {
		return nil, fail("run control-skillmart doctor to check it, or control-skillmart down to stop it first", "instance %s is already up at %s", s.RunID, s.BaseURL)
	}
	if err := checkPort(*port); err != nil {
		return nil, err
	}
	runID := newRunID(time.Now())
	plan := upPlan{RunID: runID, Port: *port, Fresh: *db == "fresh", Evidence: filepath.Join(e.evidenceRoot(), runID)}
	if plan.Fresh {
		plan.Database = freshDatabaseName(runID)
		plan.Libraries = libraries
		plan.Steps = append(plan.Steps, "create database "+plan.Database+" in container "+pgContainer, "migrate it with cmd/migrate-database")
		for _, l := range libraries {
			if *from != "" {
				l += " from " + *from
			}
			plan.Steps = append(plan.Steps, "ingest "+l+" with cmd/ingest")
		}
	} else {
		plan.Database = *database
		plan.Steps = append(plan.Steps, "serve the existing database "+plan.Database+" (sign-in writes sessions to it)")
	}
	plan.Steps = append(plan.Steps,
		"build cmd/web with -tags skillmartdev into "+e.runDir(),
		fmt.Sprintf("start it at http://127.0.0.1:%d and wait until /skills lists skills", *port),
		"start Chrome with a profile of its own and a debugging port",
	)
	if *dryRun {
		return map[string]any{"dry_run": true, "plan": plan}, nil
	}

	if err := os.MkdirAll(plan.Evidence, 0o755); err != nil {
		return nil, fmt.Errorf("create evidence directory: %v", err)
	}
	if err := os.MkdirAll(e.runDir(), 0o755); err != nil {
		return nil, fmt.Errorf("create run directory: %v", err)
	}
	s := &state{RunID: runID, Port: *port, BaseURL: fmt.Sprintf("http://127.0.0.1:%d", *port), Database: plan.Database, Evidence: plan.Evidence}
	// Record as soon as anything exists, so down can clean up a failed up.
	failUp := func(err error) (any, error) {
		_ = e.saveState(s)
		return nil, &hintError{msg: err.Error(), hint: "read the log it names, then run control-skillmart down to remove what up started"}
	}
	if err := e.saveState(s); err != nil {
		return nil, err
	}
	if plan.Fresh {
		if err := prepareDatabase(e, s, libraries, *from); err != nil {
			return failUp(err)
		}
	}
	if err := startWeb(e, s); err != nil {
		return failUp(err)
	}
	if err := startChrome(e, s, *chrome, *headed, *scale); err != nil {
		return failUp(err)
	}
	s.Started = time.Now().Format(time.RFC3339)
	if err := e.saveState(s); err != nil {
		return nil, err
	}
	return map[string]any{"run_id": s.RunID, "base_url": s.BaseURL, "database": s.Database, "fresh_database": s.DatabaseCreated, "revision": s.Revision, "web_log": s.WebLog, "evidence": s.Evidence, "next": "control-skillmart doctor, then a setup sequence"}, nil
}

// prepareDatabase creates s's database, migrates it, and ingests libraries into it, as make migrate and make ingest
// do, logging each step to the run directory.
func prepareDatabase(e *env, s *state, libraries []string, from string) error {
	logPath := filepath.Join(e.runDir(), "database.log")
	log, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("create %s: %v", logPath, err)
	}
	defer log.Close()
	step := func(what string, cmd *exec.Cmd) error {
		fmt.Fprintf(log, "== %s\n", what)
		cmd.Stdout, cmd.Stderr = log, log
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %v (log: %s)", what, err, logPath)
		}
		return nil
	}
	if err := step("check Postgres", exec.Command("docker", "exec", pgContainer, "pg_isready", "-U", "postgres")); err != nil {
		return fmt.Errorf("%v; start it with make db", err)
	}
	if err := step("create database "+s.Database, exec.Command("docker", "exec", pgContainer, "createdb", "-U", "postgres", s.Database)); err != nil {
		return err
	}
	// Only now is the database this run's to drop: down drops it, and a failed createdb may mean another run's exists.
	s.DatabaseCreated = true
	if err := e.saveState(s); err != nil {
		return err
	}
	migrate := exec.Command("go", "run", "./cmd/migrate-database")
	migrate.Dir, migrate.Env = e.repo, append(os.Environ(), "DATABASE_URL="+databaseURL(ownerLogin, s.Database), "DATABASE_URL_PARAMETER=")
	if err := step("migrate "+s.Database, migrate); err != nil {
		return err
	}
	for _, library := range libraries {
		ingestArgs := []string{"run", "./cmd/ingest"}
		if from != "" {
			ingestArgs = append(ingestArgs, "-from", from)
		}
		ingest := exec.Command("go", append(ingestArgs, library)...)
		ingest.Dir, ingest.Env = e.repo, append(os.Environ(), "DATABASE_URL="+databaseURL(workerLogin, s.Database), "DATABASE_URL_PARAMETER=")
		if err := step("ingest "+library, ingest); err != nil {
			return err
		}
	}
	return nil
}

// startWeb builds the web server with the dev sign-in and starts it in a process group of its own, then waits until
// it is usable: it logged that it serves, and /skills lists at least one skill.
func startWeb(e *env, s *state) error {
	s.Revision = revision(e.repo)
	s.WebBinary = filepath.Join(e.runDir(), "skillmart-web")
	build := exec.Command("go", "build", "-tags", "skillmartdev", "-o", s.WebBinary, "./cmd/web")
	build.Dir = e.repo
	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build cmd/web: %v\n%s", err, out)
	}
	s.WebLog = filepath.Join(e.runDir(), "web.log")
	log, err := os.Create(s.WebLog)
	if err != nil {
		return fmt.Errorf("create %s: %v", s.WebLog, err)
	}
	defer log.Close()
	cmd := exec.Command(s.WebBinary)
	cmd.Dir = e.repo
	cmd.Env = append(os.Environ(), fmt.Sprintf("ADDR=127.0.0.1:%d", s.Port), "DATABASE_URL="+databaseURL(webLogin, s.Database),
		"DATABASE_URL_PARAMETER=", "SKILLMART_BASE_URL=", "GITHUB_CLIENT_ID=", "GITHUB_CLIENT_SECRET=", "QUEUE_URL=", "CLOUDFLARE_WEB_ANALYTICS_TOKEN=")
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start the web server: %v", err)
	}
	s.WebPID = cmd.Process.Pid
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	if err := e.saveState(s); err != nil {
		return err
	}
	deadline := time.Now().Add(60 * time.Second)
	why := "it never logged that it serves"
	for time.Now().Before(deadline) {
		select {
		case err := <-exited:
			return fmt.Errorf("the web server exited before it was ready (%v); last log lines:\n%s", err, tail(s.WebLog, 15))
		case <-time.After(500 * time.Millisecond):
		}
		if !fileContains(s.WebLog, readyLogLine) {
			continue
		}
		ok, detail := usable(s.BaseURL)
		if ok {
			return nil
		}
		why = detail
	}
	return fmt.Errorf("the web server wasn't usable within 60s: %s (log: %s)", why, s.WebLog)
}

// usable reports whether the server at base serves /skills with at least one skill, so a journey has something to
// browse: a server that answers but reads an empty catalog isn't worth driving.
func usable(base string) (bool, string) {
	client := http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(base + "/skills")
	if err != nil {
		return false, fmt.Sprintf("GET /skills: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Sprintf("GET /skills answered %d", resp.StatusCode)
	}
	n := strings.Count(string(body), "/skills/")
	if n == 0 {
		return false, "GET /skills lists no skills: the database has no ingested library with skills"
	}
	return true, fmt.Sprintf("GET /skills answered 200 with %d skill links", n)
}

// startChrome starts Chrome with a profile of the run's own and a debugging port, and records the tab to drive.
func startChrome(e *env, s *state, chrome string, headed bool, scale float64) error {
	if _, err := os.Stat(chrome); err != nil {
		return fmt.Errorf("find Chrome at %s: %v; pass --chrome or set CHROME", chrome, err)
	}
	port, err := freePort()
	if err != nil {
		return err
	}
	s.ChromePort = port
	s.ChromeProfile = filepath.Join(e.runDir(), "chrome-profile")
	chromeArgs := []string{
		fmt.Sprintf("--remote-debugging-port=%d", port), "--remote-debugging-address=127.0.0.1",
		"--user-data-dir=" + s.ChromeProfile, "--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-sync", "--disable-extensions", "--password-store=basic", "--use-mock-keychain",
		fmt.Sprintf("--window-size=%d,%d", defaultViewportW, defaultViewportH), fmt.Sprintf("--force-device-scale-factor=%g", scale),
	}
	if !headed {
		chromeArgs = append(chromeArgs, "--headless=new", "--hide-scrollbars")
	}
	chromeArgs = append(chromeArgs, "about:blank")
	log, err := os.Create(filepath.Join(e.runDir(), "chrome.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(chrome, chromeArgs...)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start Chrome: %v", err)
	}
	s.ChromePID = cmd.Process.Pid
	go func() { _ = cmd.Wait() }()
	if err := e.saveState(s); err != nil {
		return err
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)
		id, err := pageTarget(port)
		if err == nil {
			s.TargetID = id
			return nil
		}
	}
	return fmt.Errorf("Chrome's debugging port %d didn't list a page within 30s; see %s", port, filepath.Join(e.runDir(), "chrome.log"))
}

// pageTarget returns the ID of Chrome's first page tab, from its debugging port's target list.
func pageTarget(port int) (string, error) {
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", port))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var targets []struct{ ID, Type, URL string }
	if err := json.NewDecoder(resp.Body).Decode(&targets); err != nil {
		return "", fmt.Errorf("decode Chrome's target list: %v", err)
	}
	for _, t := range targets {
		if t.Type == "page" {
			return t.ID, nil
		}
	}
	return "", errors.New("Chrome lists no page")
}

// check is one doctor finding.
type check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

func runDoctor(e *env, args []string) (any, error) {
	fs := newFlags("doctor")
	if _, err := parseFlags(fs, args, commands["doctor"].summary, commands["doctor"].example); err != nil {
		return nil, err
	}
	s, err := e.loadState()
	if err != nil {
		return nil, err
	}
	var checks []check
	add := func(name string, ok bool, detail string) { checks = append(checks, check{name, ok, detail}) }

	webAlive := ownsProcess(s.WebPID, s.WebBinary)
	add("web process", webAlive, fmt.Sprintf("pid %d running %s", s.WebPID, s.WebBinary))
	listener := listenerPID(s.Port)
	add("port owned", webAlive && listener == s.WebPID, fmt.Sprintf("127.0.0.1:%d is listened on by pid %d; up started pid %d", s.Port, listener, s.WebPID))
	ok, detail := usable(s.BaseURL)
	add("usable", ok, detail)
	current := revision(e.repo)
	add("build current", current == s.Revision, fmt.Sprintf("built from %s; the checkout is at %s (when they differ, run down, then up, to drive the code as it is now)", s.Revision, current))
	chromeAlive := ownsProcess(s.ChromePID, s.ChromeProfile)
	add("chrome process", chromeAlive, fmt.Sprintf("pid %d with profile %s", s.ChromePID, s.ChromeProfile))
	result := map[string]any{"run_id": s.RunID, "base_url": s.BaseURL, "database": s.Database, "evidence": s.Evidence}
	if chromeAlive {
		page, err := readPageFacts(s)
		add("browser tab", err == nil, describeErr(err, "tab "+s.TargetID+" answers"))
		if err == nil {
			result["page"] = page
		}
	}
	healthy := true
	for _, c := range checks {
		healthy = healthy && c.OK
	}
	result["healthy"], result["checks"] = healthy, checks
	if !healthy {
		return result, &hintError{msg: "the instance is not healthy: see the checks that are not ok", hint: "run control-skillmart down, then control-skillmart up"}
	}
	return result, nil
}

func describeErr(err error, ok string) string {
	if err != nil {
		return err.Error()
	}
	return ok
}

// downPlan is what down will do, which --dry-run prints.
type downPlan struct {
	Steps    []string `json:"steps"`
	Evidence string   `json:"evidence_kept"`
}

func runDown(e *env, args []string) (any, error) {
	fs := newFlags("down")
	dryRun := fs.Bool("dry-run", false, "print what down would stop and remove, and change nothing")
	if _, err := parseFlags(fs, args, commands["down"].summary, commands["down"].example); err != nil {
		return nil, err
	}
	s, err := e.loadState()
	if err != nil {
		return nil, err
	}
	var plan downPlan
	plan.Evidence = s.Evidence
	if s.WebLog != "" {
		plan.Steps = append(plan.Steps, "copy "+s.WebLog+" into the evidence directory")
	}
	if s.WebPID > 0 {
		plan.Steps = append(plan.Steps, fmt.Sprintf("stop web server pid %d if it still runs %s", s.WebPID, s.WebBinary))
	}
	if s.ChromePID > 0 {
		plan.Steps = append(plan.Steps, fmt.Sprintf("stop Chrome pid %d if it still uses profile %s", s.ChromePID, s.ChromeProfile))
	}
	if s.DatabaseCreated {
		plan.Steps = append(plan.Steps, "drop database "+s.Database)
	}
	plan.Steps = append(plan.Steps, "remove "+e.runDir())
	if *dryRun {
		return map[string]any{"dry_run": true, "plan": plan}, nil
	}
	var problems []string
	if s.WebLog != "" && s.Evidence != "" {
		if err := copyFile(s.WebLog, filepath.Join(s.Evidence, "web.log")); err != nil && !errors.Is(err, os.ErrNotExist) {
			problems = append(problems, err.Error())
		}
	}
	if err := stopProcess(s.WebPID, s.WebBinary); err != nil {
		problems = append(problems, err.Error())
	}
	if err := stopProcess(s.ChromePID, s.ChromeProfile); err != nil {
		problems = append(problems, err.Error())
	}
	if s.DatabaseCreated {
		if out, err := exec.Command("docker", "exec", pgContainer, "dropdb", "-U", "postgres", "--if-exists", "--force", s.Database).CombinedOutput(); err != nil {
			problems = append(problems, fmt.Sprintf("drop database %s: %v %s", s.Database, err, out))
		}
	}
	if len(problems) > 0 {
		return map[string]any{"plan": plan}, &hintError{msg: "down left something behind: " + strings.Join(problems, "; "), hint: "fix the cause, then run control-skillmart down again; the state file is kept so it can"}
	}
	if err := os.RemoveAll(e.runDir()); err != nil {
		return nil, fmt.Errorf("remove %s: %v", e.runDir(), err)
	}
	files, _ := os.ReadDir(s.Evidence)
	return map[string]any{"stopped": plan.Steps, "evidence": s.Evidence, "evidence_files": len(files)}, nil
}

// ownsProcess reports whether pid is alive and its command line contains marker, the binary or profile up gave it, so
// a recycled pid is never mistaken for one up started.
func ownsProcess(pid int, marker string) bool {
	if pid <= 0 || marker == "" {
		return false
	}
	out, err := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.Contains(string(out), marker)
}

// stopProcess stops pid's process group with SIGTERM, then SIGKILL after five seconds, but only when the process is
// still one up started.
func stopProcess(pid int, marker string) error {
	if !ownsProcess(pid, marker) {
		return nil
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	for range 50 {
		time.Sleep(100 * time.Millisecond)
		if !ownsProcess(pid, marker) {
			return nil
		}
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	time.Sleep(200 * time.Millisecond)
	if ownsProcess(pid, marker) {
		return fmt.Errorf("pid %d still runs after SIGKILL", pid)
	}
	return nil
}

// listenerPID returns the pid listening on the loopback port, or 0.
func listenerPID(port int) int {
	out, err := exec.Command("lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-t").Output()
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0]))
	return pid
}

// revision names the code the checkout holds: its commit, plus "-dirty-" and a hash of its uncommitted changes to
// tracked files, so two builds of the same uncommitted code share a revision and any further edit changes it.
func revision(repo string) string {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return "unknown"
	}
	rev := strings.TrimSpace(string(out))
	diff, _ := exec.Command("git", "-C", repo, "diff", "HEAD").Output()
	if len(diff) > 0 {
		sum := sha256.Sum256(diff)
		rev += "-dirty-" + hex.EncodeToString(sum[:4])
	}
	return rev
}

func runLogs(e *env, args []string) (any, error) {
	fs := newFlags("logs")
	n := fs.Int("tail", 30, "how many of the last matching lines to show")
	grep := fs.String("grep", "", "show only lines containing this text, such as a path or \"level\":\"ERROR\"")
	if _, err := parseFlags(fs, args, commands["logs"].summary, commands["logs"].example); err != nil {
		return nil, err
	}
	s, err := e.loadState()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(s.WebLog)
	if err != nil {
		return nil, fmt.Errorf("open web log: %v", err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if *grep == "" || strings.Contains(sc.Text(), *grep) {
			lines = append(lines, sc.Text())
		}
	}
	if len(lines) > *n {
		lines = lines[len(lines)-*n:]
	}
	return map[string]any{"log": s.WebLog, "lines": lines}, nil
}

func runEvidence(e *env, args []string) (any, error) {
	fs := newFlags("evidence")
	if _, err := parseFlags(fs, args, commands["evidence"].summary, commands["evidence"].example); err != nil {
		return nil, err
	}
	dir := ""
	if s, err := e.loadState(); err == nil {
		dir = s.Evidence
	} else if entries, err := os.ReadDir(e.evidenceRoot()); err == nil && len(entries) > 0 {
		dir = filepath.Join(e.evidenceRoot(), entries[len(entries)-1].Name())
	}
	if dir == "" {
		return nil, fail("run control-skillmart up, then drive a journey", "no evidence recorded under %s", e.evidenceRoot())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %v", dir, err)
	}
	files := make([]string, 0, len(entries))
	for _, en := range entries {
		files = append(files, en.Name())
	}
	return map[string]any{"evidence": dir, "files": files}, nil
}

// multiFlag is a flag that may repeat.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func fileContains(path, text string) bool {
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), text)
}

func tail(path string, n int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func copyFile(from, to string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o644)
}

// withTimeout bounds ctx by d.
func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, d)
}
