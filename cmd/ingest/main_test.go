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
