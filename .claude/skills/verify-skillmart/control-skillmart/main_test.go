package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
)

// runJSON runs the command args in an empty verification directory and decodes its JSON output.
func runJSON(t *testing.T, args ...string) (int, map[string]any) {
	t.Helper()
	t.Setenv("SKILLMART_VERIFY_DIR", t.TempDir())
	var out bytes.Buffer
	code := run(args, &out, &out)
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output of %v is not one JSON object: %v\n%s", args, err, out.String())
	}
	return code, got
}

func TestUnknownCommandIsAUsageErrorNamingTheCommands(t *testing.T) {
	code, got := runJSON(t, "launch")

	if code != 2 || got["ok"] != false || !strings.Contains(got["hint"].(string), "doctor") {
		t.Fatalf("code %d, output %v; want exit 2 with a hint listing the commands", code, got)
	}
}

func TestEveryCommandAndActionPrintsHelpWithAnExample(t *testing.T) {
	paths := [][]string{{"--help"}, {"up", "--help"}, {"doctor", "--help"}, {"down", "--help"}, {"logs", "--help"}, {"evidence", "--help"}, {"setup", "--help"}, {"browser", "--help"}}
	for name := range browserCommands {
		paths = append(paths, []string{"browser", name, "--help"})
	}
	for name := range sequences {
		paths = append(paths, []string{"setup", name, "--help"})
	}
	for _, args := range paths {
		var out bytes.Buffer
		if code := run(args, &out, &out); code != 0 {
			t.Errorf("%v exited %d", args, code)
		}
		if !strings.Contains(out.String(), "control-skillmart") || (len(args) > 1 && !strings.Contains(out.String(), "xample")) {
			t.Errorf("%v help has no example:\n%s", args, out.String())
		}
	}
}

func TestCommandsThatNeedAnInstanceSayToRunUpWhenNoneIsRecorded(t *testing.T) {
	for _, args := range [][]string{{"doctor"}, {"down"}, {"logs"}, {"browser", "open", "/skills"}, {"setup", "fresh-visitor"}} {
		code, got := runJSON(t, args...)
		if code != 1 || got["hint"] != "run control-skillmart up first" {
			t.Errorf("%v: code %d, output %v; want exit 1 telling the agent to run up", args, code, got)
		}
	}
}

func TestUpRejectsAnUnknownDatabaseMode(t *testing.T) {
	code, got := runJSON(t, "up", "--db", "copy", "--dry-run")

	if code != 2 || !strings.Contains(got["error"].(string), "neither fresh nor existing") {
		t.Fatalf("code %d, output %v; want a usage error about --db", code, got)
	}
}

func TestUpRejectsFromWithSeveralLibraries(t *testing.T) {
	code, got := runJSON(t, "up", "--from", "/tmp/lib.git", "--library", "https://github.com/a/b", "--library", "https://github.com/c/d", "--dry-run")

	if code != 2 || !strings.Contains(got["error"].(string), "exactly one --library") {
		t.Fatalf("code %d, output %v; want a usage error about --from", code, got)
	}
}

func TestUpRefusesTheDevelopersOwnPort(t *testing.T) {
	code, got := runJSON(t, "up", "--port", "8080", "--dry-run")

	if code != 1 || !strings.Contains(got["error"].(string), "developer's own instance") {
		t.Fatalf("code %d, output %v; want a refusal of port 8080", code, got)
	}
}

func TestUpDryRunPlansAFreshDatabaseWithoutStartingAnything(t *testing.T) {
	port, err := freePort()
	if err != nil {
		t.Skip(err)
	}
	code, got := runJSON(t, "up", "--port", itoa(port), "--from", "/tmp/lib.git", "--dry-run")

	plan := got["result"].(map[string]any)["plan"].(map[string]any)
	steps := strings.Join(toStrings(plan["steps"]), "\n")
	if code != 0 || plan["fresh_database"] != true || !strings.Contains(steps, "from /tmp/lib.git") {
		t.Fatalf("code %d, plan %v; want a fresh database ingested from --from", code, plan)
	}
}

func TestBrowserUnknownActionListsTheActions(t *testing.T) {
	code, got := runJSON(t, "browser", "tap")

	if code != 2 || !strings.Contains(got["hint"].(string), "click") {
		t.Fatalf("code %d, output %v; want a usage error listing actions", code, got)
	}
}

func TestBrowserClickNeedsARole(t *testing.T) {
	code, got := runJSON(t, "browser", "click", "--name", "Skills")

	if code != 2 || got["error"] != "--role is required" {
		t.Fatalf("code %d, output %v; want --role required", code, got)
	}
}

func TestBrowserWaitNeedsSomethingToWaitFor(t *testing.T) {
	code, got := runJSON(t, "browser", "wait", "--timeout", "1s")

	if code != 2 || !strings.Contains(got["error"].(string), "--url-contains") {
		t.Fatalf("code %d, output %v; want a usage error", code, got)
	}
}

func TestBrowserPressRejectsAnUnknownKeyName(t *testing.T) {
	code, got := runJSON(t, "browser", "press", "--key", "Return")

	if code != 2 || !strings.Contains(got["hint"].(string), "Enter") {
		t.Fatalf("code %d, output %v; want the key names in the hint", code, got)
	}
}

func TestBadFlagIsAUsageErrorPointingAtHelp(t *testing.T) {
	code, got := runJSON(t, "browser", "snapshot", "--depth", "3")

	if code != 2 || got["hint"] != "run control-skillmart browser snapshot --help" {
		t.Fatalf("code %d, output %v; want a usage error pointing at help", code, got)
	}
}

func TestSetupUnknownSequenceNamesTheSequences(t *testing.T) {
	code, got := runJSON(t, "setup", "signed-out")

	if code != 2 || !strings.Contains(got["hint"].(string), "fresh-visitor") {
		t.Fatalf("code %d, output %v; want the sequences listed", code, got)
	}
}

func TestSetupDryRunListsStepsAndEndStateWithoutAnInstance(t *testing.T) {
	code, got := runJSON(t, "setup", "signed-in", "--user", "test_user_2", "--dry-run")

	result := got["result"].(map[string]any)
	steps, _ := json.Marshal(result["steps"])
	if code != 0 || !strings.Contains(string(steps), "Sign in as test_user_2") || result["end_state"] == "" {
		t.Fatalf("code %d, output %v; want the planned steps for test_user_2", code, got)
	}
}

func TestParseFlagsAcceptsFlagsAfterPositionalArguments(t *testing.T) {
	fs := newFlags("browser open")
	full := fs.Bool("full", false, "")

	pos, err := parseFlags(fs, []string{"/skills", "--full", "extra"}, "", "")

	if err != nil || !*full || strings.Join(pos, ",") != "/skills,extra" {
		t.Fatalf("got %v, %v, full=%v", pos, err, *full)
	}
}

func TestAbsoluteResolvesPathsAndRefusesOtherOrigins(t *testing.T) {
	base := "http://127.0.0.1:8190"
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"/skills", base + "/skills", true},
		{"/fabricahq/public-library?tab=skills", base + "/fabricahq/public-library?tab=skills", true},
		{base + "/cart", base + "/cart", true},
		{"http://127.0.0.1:8080/cart", "", false},
		{"https://skillmart.fabricahq.com/", "", false},
		{"javascript:alert(1)", "", false},
	}
	for _, tc := range cases {
		got, err := absolute(base, tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("absolute(%q) = %q, %v; want %q, ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestRunStepsStopsAtTheFirstFailingStepAndReportsIt(t *testing.T) {
	var ran []string
	steps := []setupStep{{Name: "open /"}, {Name: "see Sign in"}, {Name: "see cart"}}

	results, failed := runSteps(steps, func(st setupStep) error {
		ran = append(ran, st.Name)
		if st.Name == "see Sign in" {
			return errors.New("not on the page")
		}
		return nil
	})

	if failed != 1 || len(results) != 2 || results[1].OK || results[1].Error != "not on the page" || len(ran) != 2 {
		t.Fatalf("failed %d, results %+v, ran %v; want a stop at step 2", failed, results, ran)
	}
}

func TestRunStepsReportsNoFailureWhenEveryStepPasses(t *testing.T) {
	results, failed := runSteps([]setupStep{{Name: "a"}, {Name: "b"}}, func(setupStep) error { return nil })

	if failed != -1 || len(results) != 2 {
		t.Fatalf("failed %d, results %+v", failed, results)
	}
}

func TestEverySequenceStepSaysWhatStateItExpects(t *testing.T) {
	for name, seq := range sequences {
		for _, st := range seq.steps(seq.argDefault) {
			if st.Name == "" || st.Expect == "" || st.run == nil {
				t.Errorf("sequence %s has a step without a name, an expected state, or an action: %+v", name, st)
			}
		}
	}
}

func TestSlugKeepsFileNamesShortAndSafe(t *testing.T) {
	if got := slug(`click role=button name="Add 2 skills to cart" within role=region`); got != "click-role-button-name-add-2-skills-to-c" {
		t.Errorf("slug = %q", got)
	}
	if got := slug("///"); got != "" {
		t.Errorf("slug of punctuation = %q; want empty", got)
	}
}

func TestRunIDsSortInTimeOrderAndNameAValidDatabase(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 5, 7, 0, time.UTC)
	id, other := newRunID(at), newRunID(at)

	if !regexp.MustCompile(`^20261201-090507-[0-9a-f]{4}$`).MatchString(id) {
		t.Fatalf("id %q doesn't start with its time", id)
	}
	if !regexp.MustCompile(`^skillmart_verify_20261201_090507_[0-9a-f]{4}$`).MatchString(freshDatabaseName(id)) {
		t.Fatalf("database %q isn't a valid name", freshDatabaseName(id))
	}
	if id == other && newRunID(at) == id {
		t.Errorf("three runs started in the same second share the id %q", id)
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func toStrings(v any) []string {
	var out []string
	for _, s := range v.([]any) {
		out = append(out, s.(string))
	}
	return out
}
