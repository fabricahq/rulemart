package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/cdp/jsonv2"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
	"github.com/chromedp/chromedp/remote"
)

// session is one command's connection to the tab up recorded. The tab, its cookies, and its storage outlive the
// command; the session records what the page reported while the command ran.
type session struct {
	ctx   context.Context
	env   *env
	state *state

	mu       sync.Mutex
	console  []string
	failures []string
}

// connect attaches to the recorded tab. It never cancels the chromedp context: cancelling the first context of an
// allocator closes the browser, which must outlive this command.
func connect(e *env, s *state) (*session, error) {
	if !ownsProcess(s.ChromePID, s.ChromeProfile) {
		return nil, fail("run control-skillmart doctor; then down and up", "Chrome (pid %d) that up started is not running", s.ChromePID)
	}
	sess := &session{env: e, state: s}
	allocCtx, _ := remote.NewAllocator(context.Background(), fmt.Sprintf("http://127.0.0.1:%d", s.ChromePort))
	ctx, _ := chromedp.NewContext(allocCtx, chromedp.WithTargetID(target.ID(s.TargetID)), chromedp.WithListener(sess.listen))
	if _, err := chromedp.Call(ctx, network.Enable, network.EnableParams{}); err != nil {
		return nil, fail("run control-skillmart doctor; then down and up", "attach to Chrome tab %s: %v", s.TargetID, err)
	}
	sess.ctx = ctx
	return sess, nil
}

// listen keeps what the page reports that a user would notice or that signals a broken page: console errors and
// warnings, uncaught exceptions, and failed or erroring requests.
func (b *session) listen(ev any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch ev := ev.(type) {
	case *runtime.EventConsoleAPICalled:
		if ev.Type == runtime.ConsoleAPICalledTypeError || ev.Type == runtime.ConsoleAPICalledTypeWarning {
			var parts []string
			for _, a := range ev.Args {
				parts = append(parts, remoteText(a))
			}
			b.console = append(b.console, fmt.Sprintf("console.%s: %s", ev.Type, strings.Join(parts, " ")))
		}
	case *runtime.EventExceptionThrown:
		text := ev.ExceptionDetails.Text
		if ev.ExceptionDetails.Exception != nil {
			text += " " + ev.ExceptionDetails.Exception.Description
		}
		b.console = append(b.console, "exception: "+text)
	case *network.EventResponseReceived:
		if ev.Response != nil && ev.Response.Status >= 400 {
			b.failures = append(b.failures, fmt.Sprintf("%d %s", ev.Response.Status, ev.Response.URL))
		}
	case *network.EventLoadingFailed:
		if !ev.Canceled {
			b.failures = append(b.failures, fmt.Sprintf("failed (%s) request %s", ev.ErrorText, ev.RequestID))
		}
	}
}

func remoteText(o *runtime.RemoteObject) string {
	if o == nil {
		return ""
	}
	if len(o.Value) > 0 {
		var s string
		if json.Unmarshal(o.Value, &s) == nil {
			return s
		}
		return string(o.Value)
	}
	return o.Description
}

// reported returns and clears what the page reported so far.
func (b *session) reported() (console, failures []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	console, failures = b.console, b.failures
	b.console, b.failures = nil, nil
	return console, failures
}

// eval evaluates expression in the page and decodes its JSON value into out.
func (b *session) eval(expression string, out any) error {
	res, err := chromedp.Call(b.ctx, runtime.Evaluate, runtime.EvaluateParams{Expression: expression, ReturnByValue: ptr(true), AwaitPromise: ptr(true)})
	if err != nil {
		return fmt.Errorf("evaluate in page: %v", err)
	}
	if res.ExceptionDetails != nil {
		text := res.ExceptionDetails.Text
		if res.ExceptionDetails.Exception != nil {
			text += ": " + res.ExceptionDetails.Exception.Description
		}
		return fmt.Errorf("the page threw: %s", text)
	}
	if out == nil || res.Result == nil || len(res.Result.Value) == 0 {
		return nil
	}
	return jsonv2.Unmarshal(res.Result.Value, out)
}

func ptr[T any](v T) *T { return &v }

// location returns the page's URL.
func (b *session) location() string {
	var u string
	_ = b.eval("location.href", &u)
	return u
}

// tree reads the page's accessibility tree.
func (b *session) tree() (*axTree, error) {
	res, err := chromedp.Call(b.ctx, accessibility.GetFullAXTree, accessibility.GetFullAXTreeParams{})
	if err != nil {
		return nil, fmt.Errorf("read the accessibility tree: %v", err)
	}
	nodes := make([]*axNode, 0, len(res.Nodes))
	var root *axNode
	for _, n := range res.Nodes {
		a := &axNode{ID: string(n.NodeID), Role: axString(n.Role), Name: axString(n.Name), Value: axString(n.Value), Ignored: n.Ignored, Backend: int64(n.BackendDOMNodeID)}
		for _, c := range n.ChildIDs {
			a.Children = append(a.Children, string(c))
		}
		a.States = axStates(n.Properties)
		if n.ParentID == "" && root == nil {
			root = a
			continue
		}
		nodes = append(nodes, a)
	}
	if root == nil {
		return nil, fmt.Errorf("the accessibility tree has no root")
	}
	return newAXTree(append([]*axNode{root}, nodes...)), nil
}

func axString(v *accessibility.Value) string {
	if v == nil || len(v.Value) == 0 {
		return ""
	}
	var s string
	if jsonv2.Unmarshal(v.Value, &s) == nil {
		return s
	}
	return strings.Trim(string(v.Value), `"`)
}

// shownStates are the properties a snapshot line shows, in this order: what a user can tell or do differs with them.
var shownStates = []accessibility.PropertyName{"level", "checked", "pressed", "selected", "expanded", "disabled", "required", "invalid", "modal"}

func axStates(props []*accessibility.Property) []string {
	got := map[accessibility.PropertyName]string{}
	for _, p := range props {
		got[p.Name] = axString(p.Value)
	}
	var out []string
	for _, name := range shownStates {
		v, ok := got[name]
		switch {
		case !ok, v == "false", v == "":
		case v == "true":
			out = append(out, string(name))
		default:
			out = append(out, fmt.Sprintf("%s=%s", name, v))
		}
	}
	return out
}

// settle waits until the page has finished loading and its address has stayed the same for a moment, as a user
// waits for a page to stop changing before reading it.
func (b *session) settle(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	last, stable := "", 0
	for time.Now().Before(deadline) {
		time.Sleep(150 * time.Millisecond)
		var st struct{ Ready, Href string }
		if b.eval(`({Ready: document.readyState, Href: location.href})`, &st) != nil {
			stable = 0
			continue
		}
		if st.Ready == "complete" && st.Href == last {
			stable++
			if stable >= 2 {
				return
			}
		} else {
			stable = 0
		}
		last = st.Href
	}
}

// resolve finds the element q names and returns its node.
func (b *session) resolve(q query) (*axNode, error) {
	t, err := b.tree()
	if err != nil {
		return nil, err
	}
	n, err := t.find(q)
	if err != nil {
		return nil, err
	}
	if n.Backend == 0 {
		return nil, fail("target an element with a DOM node, such as its link or button", "%s has no DOM node to act on", line(n))
	}
	return n, nil
}

// click scrolls n into view and clicks its center with the mouse, as a user does, so an element covered by another
// gets the click the user's would.
func (b *session) click(n *axNode) error {
	id := cdp.BackendNodeID(n.Backend)
	if _, err := chromedp.Call(b.ctx, dom.ScrollIntoViewIfNeeded, dom.ScrollIntoViewIfNeededParams{BackendNodeID: id}); err != nil {
		return fmt.Errorf("scroll %s into view: %v", line(n), err)
	}
	quads, err := chromedp.Call(b.ctx, dom.GetContentQuads, dom.GetContentQuadsParams{BackendNodeID: id})
	if err != nil || len(quads.Quads) == 0 || len(quads.Quads[0]) < 8 {
		return fail("the element may be hidden; read the page with browser snapshot", "find where %s is on screen: %v", line(n), err)
	}
	q := quads.Quads[0]
	x, y := (q[0]+q[2]+q[4]+q[6])/4, (q[1]+q[3]+q[5]+q[7])/4
	for _, ev := range []input.DispatchMouseEventParams{
		{Type: input.DispatchMouseEventTypeMouseMoved, X: x, Y: y},
		{Type: input.DispatchMouseEventTypeMousePressed, X: x, Y: y, Button: input.MouseButtonLeft, Buttons: 1, ClickCount: 1},
		{Type: input.DispatchMouseEventTypeMouseReleased, X: x, Y: y, Button: input.MouseButtonLeft, ClickCount: 1},
	} {
		if _, err := chromedp.Call(b.ctx, input.DispatchMouseEvent, ev); err != nil {
			return fmt.Errorf("click %s: %v", line(n), err)
		}
	}
	return nil
}

// fill focuses n, clears it, and types value, as a user replaces a field's text.
func (b *session) fill(n *axNode, value string) error {
	id := cdp.BackendNodeID(n.Backend)
	if _, err := chromedp.Call(b.ctx, dom.Focus, dom.FocusParams{BackendNodeID: id}); err != nil {
		return fmt.Errorf("focus %s: %v", line(n), err)
	}
	obj, err := chromedp.Call(b.ctx, dom.ResolveNode, dom.ResolveNodeParams{BackendNodeID: id})
	if err != nil || obj.Object == nil {
		return fmt.Errorf("resolve %s: %v", line(n), err)
	}
	clear := `function() { if ('value' in this) { this.value = ''; this.dispatchEvent(new Event('input', {bubbles: true})); } }`
	if _, err := chromedp.Call(b.ctx, runtime.CallFunctionOn, runtime.CallFunctionOnParams{FunctionDeclaration: clear, ObjectID: obj.Object.ObjectID}); err != nil {
		return fmt.Errorf("clear %s: %v", line(n), err)
	}
	if value == "" {
		return nil
	}
	if _, err := chromedp.Call(b.ctx, input.InsertText, input.InsertTextParams{Text: value}); err != nil {
		return fmt.Errorf("type into %s: %v", line(n), err)
	}
	return nil
}

// namedKeys maps the key names an agent writes to what kb sends.
var namedKeys = map[string]string{"Enter": kb.Enter, "Escape": kb.Escape, "Tab": kb.Tab, "Backspace": kb.Backspace, "ArrowDown": kb.ArrowDown, "ArrowUp": kb.ArrowUp, "ArrowLeft": kb.ArrowLeft, "ArrowRight": kb.ArrowRight, "Space": " ", "Home": kb.Home, "End": kb.End}

// keyText returns what to send for key: a named key, or a single character.
func keyText(key string) (string, error) {
	if k, ok := namedKeys[key]; ok {
		return k, nil
	}
	if len([]rune(key)) == 1 {
		return key, nil
	}
	names := make([]string, 0, len(namedKeys))
	for n := range namedKeys {
		names = append(names, n)
	}
	return "", &usageError{msg: fmt.Sprintf("unknown key %q", key), hint: "pass one character, or one of: " + strings.Join(sortedStrings(names), ", ")}
}

// screenshot captures the viewport, or the whole page, as PNG.
func (b *session) screenshot(full bool) ([]byte, error) {
	if full {
		buf, err := chromedp.Run(b.ctx, chromedp.FullScreenshot(100))
		if err != nil {
			return nil, fmt.Errorf("capture the full page: %v", err)
		}
		return buf, nil
	}
	res, err := chromedp.Call(b.ctx, page.CaptureScreenshot, page.CaptureScreenshotParams{Format: page.CaptureScreenshotFormatPng})
	if err != nil {
		return nil, fmt.Errorf("capture the viewport: %v", err)
	}
	return res.Data, nil
}

// artifact is one piece of evidence a command recorded.
type artifact struct {
	Action     string   `json:"action"`
	Target     string   `json:"target,omitempty"`
	Matched    string   `json:"matched,omitempty"`
	URLBefore  string   `json:"url_before,omitempty"`
	URLAfter   string   `json:"url_after"`
	Title      string   `json:"title"`
	Console    []string `json:"console,omitempty"`
	Failures   []string `json:"failed_requests,omitempty"`
	Screenshot string   `json:"screenshot"`
	Snapshot   string   `json:"snapshot"`
	Record     string   `json:"record"`
	Time       string   `json:"time"`
}

var slugUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

// slug is text made safe and short for a file name.
func slug(text string) string {
	s := strings.Trim(slugUnsafe.ReplaceAllString(strings.ToLower(text), "-"), "-")
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	return s
}

// record captures the state an action left: a screenshot, the accessibility snapshot, and a JSON record of the action,
// numbered in the order of the run, in the run's evidence directory.
func (b *session) record(a artifact) (artifact, error) {
	b.state.Seq++
	base := filepath.Join(b.state.Evidence, fmt.Sprintf("%03d-%s", b.state.Seq, slug(a.Action+" "+a.Target)))
	a.URLAfter, a.Time = b.location(), time.Now().Format(time.RFC3339)
	_ = b.eval("document.title", &a.Title)
	a.Console, a.Failures = b.reported()
	if png, err := b.screenshot(false); err == nil {
		a.Screenshot = base + ".png"
		if err := os.WriteFile(a.Screenshot, png, 0o644); err != nil {
			return a, fmt.Errorf("write screenshot: %v", err)
		}
	}
	if t, err := b.tree(); err == nil {
		a.Snapshot = base + ".aria.txt"
		header := fmt.Sprintf("# %s\n# url: %s\n# title: %s\n\n", a.Action+" "+a.Target, a.URLAfter, a.Title)
		if err := os.WriteFile(a.Snapshot, []byte(header+t.format(t.root)), 0o644); err != nil {
			return a, fmt.Errorf("write snapshot: %v", err)
		}
	}
	a.Record = base + ".json"
	data, _ := json.MarshalIndent(a, "", "  ")
	if err := os.WriteFile(a.Record, data, 0o644); err != nil {
		return a, fmt.Errorf("write record: %v", err)
	}
	return a, b.env.saveState(b.state)
}

// absolute resolves a path such as /skills against the instance's base URL, and refuses other origins.
func absolute(base, target string) (string, error) {
	b, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	u, err := b.Parse(target)
	if err != nil {
		return "", &usageError{msg: fmt.Sprintf("%q is not a URL or path", target), hint: "pass a path such as /skills"}
	}
	if u.Host != b.Host || (u.Scheme != "http" && u.Scheme != "https") {
		return "", &usageError{msg: fmt.Sprintf("%s is not on this instance (%s)", u, base), hint: "pass a path such as /skills; verification drives only the instance up started"}
	}
	return u.String(), nil
}

// pageFacts are what doctor reports about the tab: where it is and what a user would see in the header.
type pageFacts struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Cart     string `json:"cart_link,omitempty"`
	SignedIn string `json:"signed_in,omitempty"`
}

func readPageFacts(s *state) (*pageFacts, error) {
	b, err := connect(nil, s)
	if err != nil {
		return nil, err
	}
	f := &pageFacts{URL: b.location()}
	_ = b.eval("document.title", &f.Title)
	if strings.HasPrefix(f.URL, s.BaseURL) {
		if t, err := b.tree(); err == nil {
			if links := t.all(t.root, query{Role: "link", Name: "Cart", Contains: true}); len(links) > 0 {
				f.Cart = clean(links[0].Name)
			}
			if len(t.all(t.root, query{Role: "link", Name: "Sign in"})) > 0 {
				f.SignedIn = "no"
			} else {
				f.SignedIn = "yes"
			}
		}
	}
	return f, nil
}
