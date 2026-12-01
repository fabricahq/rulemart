package main

import (
	"context"
	"strings"
	"testing"
)

// An invalid repository URL is reported as such before the command looks for a database, so the error names the
// mistake the operator made rather than a missing setting.
func TestRunRejectsAnInvalidRepositoryURLBeforeConnecting(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DATABASE_URL_PARAMETER", "")

	_, err := run(context.Background(), "https://gitlab.com/example/rules", "")

	if err == nil || !strings.Contains(err.Error(), "expected https://github.com/<owner>/<repository>") {
		t.Fatalf("got error %v, want one about the repository URL", err)
	}
}

// Without GITHUB_TOKEN or its parameter, lookups go without a token: the token is a nil interface, not a nil secret,
// which would panic on the first lookup.
func TestGitHubTokenIsNoneWithoutTheVariables(t *testing.T) {
	token, err := gitHubToken(context.Background(), func(string) string { return "" })

	if err != nil || token != nil {
		t.Fatalf("got token %#v, error %v, want none", token, err)
	}
}

// With GITHUB_TOKEN, lookups carry its value.
func TestGitHubTokenReadsTheVariable(t *testing.T) {
	env := map[string]string{"GITHUB_TOKEN": "github_pat_x"}

	token, err := gitHubToken(context.Background(), func(name string) string { return env[name] })
	if err != nil || token == nil {
		t.Fatalf("got token %#v, error %v, want one", token, err)
	}
	if value, err := token.Value(context.Background()); err != nil || value != "github_pat_x" {
		t.Fatalf("got value %q, error %v, want github_pat_x", value, err)
	}
}

// -from records where the worker fetches the library, so it ingests only into a database on this machine, and never
// a URL with credentials, which the catalog and the logs would keep.
func TestFromIsOnlyForALocalPreview(t *testing.T) {
	local := map[string]string{"DATABASE_URL": "postgres://u:p@127.0.0.1:55432/skillmart"}
	for name, tc := range map[string]struct {
		from string
		env  map[string]string
		ok   bool
	}{
		"no -from":             {"", map[string]string{"DATABASE_URL_PARAMETER": "/skillmart/db"}, true},
		"a local database":     {"/tmp/library", local, true},
		"localhost":            {"/tmp/library", map[string]string{"DATABASE_URL": "postgres://localhost/skillmart"}, true},
		"a remote database":    {"/tmp/library", map[string]string{"DATABASE_URL": "postgres://u:p@db.example.com/skillmart"}, false},
		"a database parameter": {"/tmp/library", map[string]string{"DATABASE_URL_PARAMETER": "/skillmart/db"}, false},
		"credentials":          {"https://user:token@github.com/acme/rules.git", local, false},
		"a token in the query": {"https://github.com/acme/rules.git?access_token=x", local, false},
		"not a URL":            {"https://user:p%zz@github.com/acme/rules.git", local, false},
		"a Unix socket":        {"/tmp/library", map[string]string{"DATABASE_URL": "postgres:///skillmart?host=/var/run/postgresql"}, true},
		"a remote host= under a local authority": {"/tmp/library",
			map[string]string{"DATABASE_URL": "postgres://u:p@localhost/skillmart?host=db.example.com"}, false},
		"a remote fallback": {"/tmp/library", map[string]string{"DATABASE_URL": "postgres://u:p@127.0.0.1,db.example.com/skillmart"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkFrom(tc.from, func(name string) string { return tc.env[name] })
			if (err == nil) != tc.ok {
				t.Errorf("checkFrom = %v, want ok %v", err, tc.ok)
			}
		})
	}
}
