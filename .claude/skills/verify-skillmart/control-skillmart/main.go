// Command control-skillmart is an agent's hands and eyes on a local Skillmart: it starts a verification instance (a
// fresh database, the web server built with the skillmartdev tag, and a headless Chrome), drives the browser one user
// action per command, and records evidence of every action. Each command prints one JSON object on stdout.
//
// Run control-skillmart --help, or control-skillmart <command> --help, for the commands and an example of each.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// command is one subcommand: what it does, an example, and how to run it.
type command struct {
	summary string
	example string
	run     func(env *env, args []string) (any, error)
}

// commands is every top-level command. browser and setup have subcommands of their own.
var commands map[string]command

// The commands refer to their own help, so the map is filled in init rather than in its declaration.
func init() {
	commands = map[string]command{
		"up":       {summary: "start a verification instance: database, web server, headless Chrome", example: "control-skillmart up --port 8190", run: runUp},
		"doctor":   {summary: "read-only check that the recorded instance is worth driving", example: "control-skillmart doctor", run: runDoctor},
		"down":     {summary: "stop what up started and remove scratch state; evidence stays", example: "control-skillmart down", run: runDown},
		"setup":    {summary: "bring the app to a journey's starting state (run setup --help for the sequences)", example: "control-skillmart setup fresh-visitor", run: runSetup},
		"browser":  {summary: "read and act on the page (run browser --help for the actions)", example: "control-skillmart browser click --role link --name Skills", run: runBrowser},
		"logs":     {summary: "the web server's log lines, including its access log", example: "control-skillmart logs --tail 20 --grep /cart", run: runLogs},
		"evidence": {summary: "where this run's evidence is and what it holds", example: "control-skillmart evidence", run: runEvidence},
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run runs the command args name and writes its JSON result to stdout. It returns the process's exit code: 0 on
// success, 1 when the command failed, 2 when it was called wrong.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || isHelp(args[0]) {
		fmt.Fprint(stdout, topHelp())
		return 0
	}
	name := args[0]
	cmd, ok := commands[name]
	if !ok {
		return report(stdout, name, nil, &usageError{msg: fmt.Sprintf("unknown command %q", name), hint: "run control-skillmart --help; commands: " + strings.Join(commandNames(), ", ")})
	}
	// A command parses its flags before it touches env, so help works anywhere.
	var e *env
	if !wantsHelp(args[1:]) {
		var err error
		if e, err = newEnv(); err != nil {
			return report(stdout, name, nil, err)
		}
	}
	result, err := cmd.run(e, args[1:])
	var help *helpRequest
	if errors.As(err, &help) {
		fmt.Fprint(stdout, help.text)
		return 0
	}
	return report(stdout, name, result, err)
}

// helpRequest is returned by a command asked for --help: its text is printed as is, not as JSON.
type helpRequest struct{ text string }

func (h *helpRequest) Error() string { return "help requested" }

// wantsHelp reports whether args ask for help anywhere, as -h, --help, or help before any flag value could be meant.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--help" || a == "-h" {
			return true
		}
	}
	return len(args) > 0 && args[0] == "help"
}

// usageError is a command called wrong: exit code 2.
type usageError struct{ msg, hint string }

func (e *usageError) Error() string { return e.msg }

// hintError is a failure with what to do instead, and optionally the candidates the agent may have meant.
type hintError struct {
	msg        string
	hint       string
	candidates []string
}

func (e *hintError) Error() string { return e.msg }

// fail returns a hintError.
func fail(hint string, format string, args ...any) error {
	return &hintError{msg: fmt.Sprintf(format, args...), hint: hint}
}

// report writes the JSON result of command name and returns the exit code.
func report(w io.Writer, name string, result any, err error) int {
	out := map[string]any{"ok": err == nil, "command": name}
	code := 0
	if err != nil {
		out["error"] = err.Error()
		code = 1
		var u *usageError
		var h *hintError
		switch {
		case errors.As(err, &u):
			out["hint"] = u.hint
			code = 2
		case errors.As(err, &h):
			out["hint"] = h.hint
			if len(h.candidates) > 0 {
				out["candidates"] = h.candidates
			}
		}
	}
	if result != nil {
		out["result"] = result
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
	return code
}

func isHelp(arg string) bool { return arg == "--help" || arg == "-h" || arg == "help" }

func commandNames() []string {
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func topHelp() string {
	var b strings.Builder
	b.WriteString("control-skillmart drives a local Skillmart the way a user does and records evidence.\n\nCommands:\n")
	for _, n := range []string{"up", "doctor", "setup", "browser", "logs", "evidence", "down"} {
		fmt.Fprintf(&b, "  %-9s %s\n", n, commands[n].summary)
	}
	b.WriteString("\nEvery command prints one JSON object. Run control-skillmart <command> --help for its flags and an example.\n")
	return b.String()
}
