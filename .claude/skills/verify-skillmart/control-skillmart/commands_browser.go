package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/cdp/jsonv2"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

// browserCommands are the subcommands of browser: one user action or one read each.
var browserCommands map[string]command

// The commands refer to their own help, so the map is filled in init rather than in its declaration.
func init() {
	browserCommands = map[string]command{
		"open":       {summary: "go to a path on the instance, as typing it in the address bar (records evidence)", example: "control-skillmart browser open /skills", run: browserOpen},
		"click":      {summary: "click the element --role and --name name, with the mouse (records evidence)", example: `control-skillmart browser click --role button --name "Add 2 skills to cart"`, run: browserClick},
		"fill":       {summary: "replace a field's text, as a user types it (records evidence)", example: `control-skillmart browser fill --role searchbox --name "Search rules" --value verification`, run: browserFill},
		"press":      {summary: "press a key on the focused element (records evidence)", example: "control-skillmart browser press --key Enter", run: browserPress},
		"back":       {summary: "go back one page in history (records evidence)", example: "control-skillmart browser back", run: browserBack},
		"snapshot":   {summary: "read the page's accessibility tree: what a user can tell apart (saved as evidence)", example: `control-skillmart browser snapshot --within-role main --within-name ""`, run: browserSnapshot},
		"screenshot": {summary: "capture the viewport or the whole page as PNG (saved as evidence)", example: "control-skillmart browser screenshot --full --label cart", run: browserScreenshot},
		"find":       {summary: "list every element a role and name match, without acting", example: "control-skillmart browser find --role link --name skills --contains", run: browserFind},
		"wait":       {summary: "wait until an element appears or goes, or the address changes", example: `control-skillmart browser wait --role heading --name Checkout`, run: browserWait},
		"storage":    {summary: "read a localStorage entry of the page's origin, such as the cart", example: "control-skillmart browser storage --key skillmart-cart", run: browserStorage},
		"eval":       {summary: "escape hatch: evaluate JavaScript in the page; never a user path, never proof on its own", example: "control-skillmart browser eval 'document.title'", run: browserEval},
		"cdp":        {summary: "escape hatch: send a raw Chrome DevTools Protocol command to the tab, for traces and profiles", example: `control-skillmart browser cdp Performance.getMetrics '{}'`, run: browserCDP},
	}
}

func runBrowser(e *env, args []string) (any, error) {
	return dispatch("browser", browserCommands, e, args)
}

// dispatch runs the subcommand of group that args name.
func dispatch(group string, subs map[string]command, e *env, args []string) (any, error) {
	if len(args) == 0 || isHelp(args[0]) {
		var b strings.Builder
		fmt.Fprintf(&b, "control-skillmart %s <action>:\n\n", group)
		for _, n := range sortedKeys(subs) {
			fmt.Fprintf(&b, "  %-11s %s\n", n, subs[n].summary)
		}
		fmt.Fprintf(&b, "\nRun control-skillmart %s <action> --help for its flags and an example.\n", group)
		return nil, &helpRequest{text: b.String()}
	}
	sub, ok := subs[args[0]]
	if !ok {
		return nil, &usageError{msg: fmt.Sprintf("unknown %s action %q", group, args[0]), hint: fmt.Sprintf("run control-skillmart %s --help; actions: %s", group, strings.Join(sortedKeys(subs), ", "))}
	}
	return sub.run(e, args[1:])
}

func sortedKeys(m map[string]command) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func sortedStrings(s []string) []string { sort.Strings(s); return s }

// queryFlags adds the flags that name an element to fs and returns a function reading them once parsed.
func queryFlags(fs *flag.FlagSet) func(required bool) (*query, error) {
	role := fs.String("role", "", "the element's ARIA role, such as link, button, heading, tab, textbox, region")
	name := fs.String("name", "", "the element's accessible name, as browser snapshot shows it")
	contains := fs.Bool("contains", false, "match names containing --name, ignoring case")
	nth := fs.Int("nth", 0, "pick the Nth match, from 1, when several match")
	withinRole := fs.String("within-role", "", "search only inside the first element of this role, such as main, region, dialog")
	withinName := fs.String("within-name", "", "the container's accessible name")
	return func(required bool) (*query, error) {
		if *role == "" {
			if required {
				return nil, &usageError{msg: "--role is required", hint: "name the element by --role and --name, as browser snapshot shows them"}
			}
			return nil, nil
		}
		q := &query{Role: *role, Name: *name, Contains: *contains, Nth: *nth}
		if *withinRole != "" {
			q.Within = &query{Role: *withinRole, Name: *withinName, Contains: true}
		}
		return q, nil
	}
}

// sessionFor loads the recorded instance and attaches to its tab.
func sessionFor(e *env) (*session, error) {
	s, err := e.loadState()
	if err != nil {
		return nil, err
	}
	return connect(e, s)
}

func browserOpen(e *env, args []string) (any, error) {
	fs := newFlags("browser open")
	pos, err := parseFlags(fs, args, browserCommands["open"].summary, browserCommands["open"].example)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, &usageError{msg: "browser open takes one path", hint: "pass a path such as /skills"}
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	to, err := absolute(b.state.BaseURL, pos[0])
	if err != nil {
		return nil, err
	}
	before := b.location()
	if err := b.navigate(to); err != nil {
		return nil, err
	}
	return b.record(artifact{Action: "open", Target: pos[0], URLBefore: before})
}

// navigate loads to and waits for it to settle.
func (b *session) navigate(to string) error {
	res, err := chromedp.Call(b.ctx, page.Navigate, page.NavigateParams{URL: to})
	if err != nil {
		return fmt.Errorf("open %s: %v", to, err)
	}
	if res.ErrorText != "" {
		return fail("run control-skillmart doctor", "open %s: %s", to, res.ErrorText)
	}
	b.settle(15 * time.Second)
	return nil
}

// act is the shape of click, fill, and press: find the target, then act unless --dry-run, then record.
func act(e *env, name string, args []string, extra func(fs *flag.FlagSet) func() (string, error), do func(b *session, n *axNode, arg string) error) (any, error) {
	fs := newFlags("browser " + name)
	readQuery := queryFlags(fs)
	var readExtra func() (string, error)
	if extra != nil {
		readExtra = extra(fs)
	}
	dryRun := fs.Bool("dry-run", false, "find the target and report it, without acting")
	if _, err := parseFlags(fs, args, browserCommands[name].summary, browserCommands[name].example); err != nil {
		return nil, err
	}
	q, err := readQuery(name != "press")
	if err != nil {
		return nil, err
	}
	arg := ""
	if readExtra != nil {
		if arg, err = readExtra(); err != nil {
			return nil, err
		}
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	var n *axNode
	target := arg
	if q != nil {
		if n, err = b.resolve(*q); err != nil {
			return nil, err
		}
		target = q.String()
	}
	if *dryRun {
		matched := ""
		if n != nil {
			matched = line(n)
		}
		return map[string]any{"dry_run": true, "would": name, "target": target, "matched": matched, "url": b.location()}, nil
	}
	before := b.location()
	if err := do(b, n, arg); err != nil {
		return nil, err
	}
	b.settle(10 * time.Second)
	a := artifact{Action: name, Target: target, URLBefore: before}
	if n != nil {
		a.Matched = line(n)
	}
	return b.record(a)
}

func browserClick(e *env, args []string) (any, error) {
	return act(e, "click", args, nil, func(b *session, n *axNode, _ string) error { return b.click(n) })
}

func browserFill(e *env, args []string) (any, error) {
	return act(e, "fill", args, func(fs *flag.FlagSet) func() (string, error) {
		value := fs.String("value", "", "the text to type")
		return func() (string, error) { return *value, nil }
	}, func(b *session, n *axNode, value string) error { return b.fill(n, value) })
}

func browserPress(e *env, args []string) (any, error) {
	return act(e, "press", args, func(fs *flag.FlagSet) func() (string, error) {
		key := fs.String("key", "", "the key: one character, or Enter, Escape, Tab, Backspace, Space, ArrowDown, ArrowUp, ArrowLeft, ArrowRight, Home, End")
		return func() (string, error) {
			if *key == "" {
				return "", &usageError{msg: "--key is required", hint: "pass --key Enter, or one character"}
			}
			_, err := keyText(*key)
			return *key, err
		}
	}, func(b *session, n *axNode, key string) error {
		if n != nil {
			if err := b.focus(n); err != nil {
				return err
			}
		}
		k, _ := keyText(key)
		return chromedp.Do(b.ctx, chromedp.KeyEvent(k))
	})
}

func (b *session) focus(n *axNode) error {
	_, err := b.evalOn(n, `function() { this.focus(); }`)
	return err
}

func browserBack(e *env, args []string) (any, error) {
	fs := newFlags("browser back")
	if _, err := parseFlags(fs, args, browserCommands["back"].summary, browserCommands["back"].example); err != nil {
		return nil, err
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	before := b.location()
	if err := b.eval("history.back()", nil); err != nil {
		return nil, err
	}
	b.settle(10 * time.Second)
	return b.record(artifact{Action: "back", URLBefore: before})
}

func browserSnapshot(e *env, args []string) (any, error) {
	fs := newFlags("browser snapshot")
	withinRole := fs.String("within-role", "", "show only the first element of this role and what it contains, such as main, region, dialog, navigation")
	withinName := fs.String("within-name", "", "that element's accessible name, or part of it")
	label := fs.String("label", "", "a word or two for the evidence file's name")
	maxLines := fs.Int("max-lines", 300, "how many lines to print; the evidence file has them all")
	if _, err := parseFlags(fs, args, browserCommands["snapshot"].summary, browserCommands["snapshot"].example); err != nil {
		return nil, err
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	t, err := b.tree()
	if err != nil {
		return nil, err
	}
	root := t.root
	if *withinRole != "" {
		n, err := t.find(query{Role: *withinRole, Name: *withinName, Contains: true, Nth: 1})
		if err != nil {
			return nil, err
		}
		root = n.ID
	}
	text := t.format(root)
	b.state.Seq++
	path := filepath.Join(b.state.Evidence, fmt.Sprintf("%03d-snapshot-%s.aria.txt", b.state.Seq, slug(cmpOr(*label, *withinRole, "page"))))
	header := fmt.Sprintf("# snapshot\n# url: %s\n\n", b.location())
	if err := os.WriteFile(path, []byte(header+text), 0o644); err != nil {
		return nil, fmt.Errorf("write snapshot: %v", err)
	}
	if err := e.saveState(b.state); err != nil {
		return nil, err
	}
	all := strings.Split(strings.TrimRight(text, "\n"), "\n")
	shown, truncated := all, false
	if len(all) > *maxLines {
		shown, truncated = all[:*maxLines], true
	}
	out := map[string]any{"url": b.location(), "snapshot": shown, "lines": len(all), "truncated": truncated, "file": path}
	if console, failures := b.reported(); len(console)+len(failures) > 0 {
		out["console"], out["failed_requests"] = console, failures
	}
	return out, nil
}

func cmpOr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func browserScreenshot(e *env, args []string) (any, error) {
	fs := newFlags("browser screenshot")
	full := fs.Bool("full", false, "capture the whole page, not just the viewport")
	label := fs.String("label", "", "a word or two for the file's name")
	if _, err := parseFlags(fs, args, browserCommands["screenshot"].summary, browserCommands["screenshot"].example); err != nil {
		return nil, err
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	png, err := b.screenshot(*full)
	if err != nil {
		return nil, err
	}
	b.state.Seq++
	path := filepath.Join(b.state.Evidence, fmt.Sprintf("%03d-screenshot-%s.png", b.state.Seq, slug(cmpOr(*label, "page"))))
	if err := os.WriteFile(path, png, 0o644); err != nil {
		return nil, fmt.Errorf("write screenshot: %v", err)
	}
	return map[string]any{"url": b.location(), "file": path, "full_page": *full}, e.saveState(b.state)
}

func browserFind(e *env, args []string) (any, error) {
	fs := newFlags("browser find")
	readQuery := queryFlags(fs)
	if _, err := parseFlags(fs, args, browserCommands["find"].summary, browserCommands["find"].example); err != nil {
		return nil, err
	}
	q, err := readQuery(true)
	if err != nil {
		return nil, err
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	t, err := b.tree()
	if err != nil {
		return nil, err
	}
	root, err := t.scope(*q)
	if err != nil {
		return nil, err
	}
	found := t.all(root, *q)
	out := map[string]any{"url": b.location(), "query": q.String(), "count": len(found), "matches": lines(found)}
	if len(found) == 0 {
		out["closest"] = t.closest(root, *q, 8)
	}
	return out, nil
}

func browserWait(e *env, args []string) (any, error) {
	fs := newFlags("browser wait")
	readQuery := queryFlags(fs)
	gone := fs.Bool("gone", false, "wait until the element is gone instead")
	urlContains := fs.String("url-contains", "", "wait until the address contains this text")
	timeout := fs.Duration("timeout", 10*time.Second, "how long to wait")
	if _, err := parseFlags(fs, args, browserCommands["wait"].summary, browserCommands["wait"].example); err != nil {
		return nil, err
	}
	q, err := readQuery(false)
	if err != nil {
		return nil, err
	}
	if q == nil && *urlContains == "" {
		return nil, &usageError{msg: "browser wait needs --role and --name, or --url-contains", hint: "run control-skillmart browser wait --help"}
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	deadline := start.Add(*timeout)
	var lastErr error
	for {
		done, matched, err := b.waitDone(q, *gone, *urlContains)
		if done {
			return map[string]any{"url": b.location(), "matched": matched, "waited_ms": time.Since(start).Milliseconds()}, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if lastErr != nil {
		if h, ok := lastErr.(*hintError); ok {
			h.msg = fmt.Sprintf("after %s: %s", *timeout, h.msg)
			return nil, h
		}
	}
	return nil, fail("read the page with browser snapshot to see what it shows instead", "after %s the page at %s still doesn't match", *timeout, b.location())
}

// waitDone reports whether the condition browser wait waits on holds now.
func (b *session) waitDone(q *query, gone bool, urlContains string) (bool, string, error) {
	if urlContains != "" && !strings.Contains(b.location(), urlContains) {
		return false, "", nil
	}
	if q == nil {
		return true, b.location(), nil
	}
	t, err := b.tree()
	if err != nil {
		return false, "", err
	}
	q2 := *q
	if q2.Nth == 0 {
		q2.Nth = 1
	}
	n, err := t.find(q2)
	if gone {
		return err != nil, "", nil
	}
	if err != nil {
		return false, "", err
	}
	return true, line(n), nil
}

func browserStorage(e *env, args []string) (any, error) {
	fs := newFlags("browser storage")
	key := fs.String("key", "skillmart-cart", "the localStorage key to read")
	if _, err := parseFlags(fs, args, browserCommands["storage"].summary, browserCommands["storage"].example); err != nil {
		return nil, err
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	var raw *string
	if err := b.eval(fmt.Sprintf("localStorage.getItem(%q)", *key), &raw); err != nil {
		return nil, err
	}
	out := map[string]any{"url": b.location(), "key": *key, "present": raw != nil}
	if raw != nil {
		var v any
		if jsonv2.Unmarshal([]byte(*raw), &v) == nil {
			out["value"] = v
		} else {
			out["value"] = *raw
		}
	}
	return out, nil
}

func browserEval(e *env, args []string) (any, error) {
	fs := newFlags("browser eval")
	pos, err := parseFlags(fs, args, browserCommands["eval"].summary, browserCommands["eval"].example)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, &usageError{msg: "browser eval takes one expression", hint: "quote the JavaScript as one argument"}
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	var v any
	if err := b.eval(pos[0], &v); err != nil {
		return nil, err
	}
	return map[string]any{"value": v}, nil
}

func browserCDP(e *env, args []string) (any, error) {
	fs := newFlags("browser cdp")
	pos, err := parseFlags(fs, args, browserCommands["cdp"].summary, browserCommands["cdp"].example)
	if err != nil {
		return nil, err
	}
	if len(pos) < 1 || len(pos) > 2 {
		return nil, &usageError{msg: "browser cdp takes a method and optional JSON params", hint: `pass a method such as Performance.getMetrics and params such as '{}'`}
	}
	params := jsonv2.Value("{}")
	if len(pos) == 2 {
		params = jsonv2.Value(pos[1])
		var probe map[string]any
		if err := jsonv2.Unmarshal(params, &probe); err != nil {
			return nil, &usageError{msg: fmt.Sprintf("params are not a JSON object: %v", err), hint: `pass params such as '{"categories":["devtools.timeline"]}'`}
		}
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	res, err := chromedp.Call(b.ctx, cdp.Command[jsonv2.Value, jsonv2.Value]{Method: pos[0]}, params)
	if err != nil {
		return nil, fail("check the method and params against the Chrome DevTools Protocol", "%s: %v", pos[0], err)
	}
	var v any
	_ = jsonv2.Unmarshal(res, &v)
	return map[string]any{"method": pos[0], "result": v}, nil
}

// evalOn calls function on n's DOM node.
func (b *session) evalOn(n *axNode, function string) (*runtime.CallFunctionOnResult, error) {
	obj, err := chromedp.Call(b.ctx, dom.ResolveNode, dom.ResolveNodeParams{BackendNodeID: cdp.BackendNodeID(n.Backend)})
	if err != nil || obj.Object == nil {
		return nil, fmt.Errorf("resolve %s: %v", line(n), err)
	}
	res, err := chromedp.Call(b.ctx, runtime.CallFunctionOn, runtime.CallFunctionOnParams{FunctionDeclaration: function, ObjectID: obj.Object.ObjectID})
	if err != nil {
		return nil, fmt.Errorf("call on %s: %v", line(n), err)
	}
	return &res, nil
}
