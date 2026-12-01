package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/storage"
	"github.com/chromedp/chromedp"
)

// setupStep is one step of a setup sequence: an action, and the state it must leave, which run checks.
type setupStep struct {
	Name string `json:"step"`
	// Expect is the observable state the step must leave, which a failure names.
	Expect string `json:"expect"`
	run    func(b *session) error
}

// sequence is a named setup sequence and the end state it leaves.
type sequence struct {
	summary  string
	endState string
	steps    func(arg string) []setupStep
	// argFlag names the sequence's one flag, such as "user", or is empty.
	argFlag, argDefault, argHelp string
}

var sequences = map[string]sequence{
	"fresh-visitor": {
		summary:  "a signed-out visitor with no cookies and an empty cart, on the home page",
		endState: "on /, the header offers Sign in and its cart link reads \"Cart, 0 items\"",
		steps: func(string) []setupStep {
			return []setupStep{
				{Name: "clear cookies and site storage", Expect: "the browser holds no session and no cart", run: func(b *session) error {
					if _, err := chromedp.Call(b.ctx, network.ClearBrowserCookies, cdp.Empty{}); err != nil {
						return err
					}
					_, err := chromedp.Call(b.ctx, storage.ClearDataForOrigin, storage.ClearDataForOriginParams{Origin: b.state.BaseURL, StorageTypes: "all"})
					return err
				}},
				openStep("/"),
				expectStep("link", "Sign in", "the header offers Sign in"),
				expectStep("link", "Cart, 0 items", "the header's cart link reads \"Cart, 0 items\""),
			}
		},
	},
	"empty-cart": {
		summary:  "the cart emptied, keeping any sign-in, on the cart page",
		endState: "on /cart, the heading reads \"Your cart is empty\" and the cart link reads \"Cart, 0 items\"",
		steps: func(string) []setupStep {
			return []setupStep{
				openStep("/"),
				{Name: "remove the cart from site storage", Expect: "localStorage has no skillmart-cart", run: func(b *session) error {
					return b.eval(`localStorage.removeItem("skillmart-cart")`, nil)
				}},
				openStep("/cart"),
				expectStep("heading", "Your cart is empty", "the cart page says the cart is empty"),
				expectStep("link", "Cart, 0 items", "the header's cart link reads \"Cart, 0 items\""),
			}
		},
	},
	"cart-with-skills": {
		summary:  "the Verification stack and the Build skill of fabricahq/public-library added through their pages' buttons, from an empty cart",
		endState: "on /cart, the header's cart link reads \"Cart, 3 items\" and What you're adding lists the three skills",
		steps: func(string) []setupStep {
			return []setupStep{
				openStep("/"),
				{Name: "empty the cart", Expect: "localStorage has no skillmart-cart", run: func(b *session) error {
					return b.eval(`localStorage.removeItem("skillmart-cart")`, nil)
				}},
				openStep("/fabricahq/public-library/stacks/verification"),
				clickStep("button", "Add 2 skills to cart"),
				expectStep("link", "Cart, 2 items", "the header's cart link reads \"Cart, 2 items\""),
				openStep("/fabricahq/public-library/skills/build"),
				clickStep("button", "Add to cart"),
				expectStep("link", "Cart, 3 items", "the header's cart link reads \"Cart, 3 items\""),
				openStep("/cart"),
				expectStep("heading", "What you're adding", "the cart page lists what the cart holds"),
			}
		},
	},
	"signed-in": {
		summary:  "signed in as a dev test user through the dev sign-in page, keeping the cart",
		endState: "on /me, the header no longer offers Sign in",
		argFlag:  "user", argDefault: "test_user", argHelp: "the test user: test_user or test_user_2",
		steps: func(user string) []setupStep {
			return []setupStep{
				openStep("/signin"),
				{Name: "choose Sign in as " + user, Expect: "the dashboard opens", run: func(b *session) error {
					n, err := b.resolve(query{Role: "button", Name: "Sign in as " + user})
					if err != nil {
						return err
					}
					if err := b.click(n); err != nil {
						return err
					}
					b.settle(10 * time.Second)
					if !strings.Contains(b.location(), "/me") {
						return fmt.Errorf("landed on %s, not /me", b.location())
					}
					return nil
				}},
				expectGoneStep("link", "Sign in", "the header no longer offers Sign in"),
			}
		},
	},
}

func openStep(path string) setupStep {
	return setupStep{Name: "open " + path, Expect: "the page loads", run: func(b *session) error {
		to, err := absolute(b.state.BaseURL, path)
		if err != nil {
			return err
		}
		return b.navigate(to)
	}}
}

// clickStep clicks the element role and name name.
func clickStep(role, name string) setupStep {
	return setupStep{Name: fmt.Sprintf("click %s %q", role, name), Expect: "the page takes the click", run: func(b *session) error {
		n, err := b.resolve(query{Role: role, Name: name})
		if err != nil {
			return err
		}
		if err := b.click(n); err != nil {
			return err
		}
		b.settle(10 * time.Second)
		return nil
	}}
}

// expectStep checks that the element role and name name appears within five seconds.
func expectStep(role, name, expect string) setupStep {
	return setupStep{Name: fmt.Sprintf("see %s %q", role, name), Expect: expect, run: func(b *session) error {
		return b.expect(query{Role: role, Name: name, Nth: 1}, false)
	}}
}

func expectGoneStep(role, name, expect string) setupStep {
	return setupStep{Name: fmt.Sprintf("see no %s %q", role, name), Expect: expect, run: func(b *session) error {
		return b.expect(query{Role: role, Name: name, Nth: 1}, true)
	}}
}

func (b *session) expect(q query, gone bool) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		done, _, err := b.waitDone(&q, gone, "")
		if done {
			return nil
		}
		if time.Now().After(deadline) {
			if err != nil {
				return err
			}
			return fmt.Errorf("%s is still on the page", q)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// stepResult is how one step of a sequence went.
type stepResult struct {
	Step   string `json:"step"`
	Expect string `json:"expect"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// runSteps runs steps in order and stops at the first that fails, returning every step it ran and the index of the
// failing one, or -1.
func runSteps(steps []setupStep, run func(setupStep) error) ([]stepResult, int) {
	var results []stepResult
	for i, st := range steps {
		r := stepResult{Step: st.Name, Expect: st.Expect, OK: true}
		if err := run(st); err != nil {
			r.OK, r.Error = false, err.Error()
			return append(results, r), i
		}
		results = append(results, r)
	}
	return results, -1
}

func runSetup(e *env, args []string) (any, error) {
	if len(args) == 0 || isHelp(args[0]) {
		var b strings.Builder
		b.WriteString("control-skillmart setup <sequence>: bring the app to a journey's starting state. Each sequence stops at the first step\nwhose expected state doesn't appear and reports that step.\n\nSequences:\n")
		for _, n := range []string{"fresh-visitor", "empty-cart", "cart-with-skills", "signed-in"} {
			fmt.Fprintf(&b, "  %-14s %s\n                 ends: %s\n", n, sequences[n].summary, sequences[n].endState)
		}
		b.WriteString("\nExample:\n  control-skillmart setup fresh-visitor\n  control-skillmart setup signed-in --user test_user_2\n")
		return nil, &helpRequest{text: b.String()}
	}
	name := args[0]
	seq, ok := sequences[name]
	if !ok {
		return nil, &usageError{msg: fmt.Sprintf("unknown setup sequence %q", name), hint: "run control-skillmart setup --help; sequences: fresh-visitor, empty-cart, cart-with-skills, signed-in"}
	}
	fs := newFlags("setup " + name)
	var arg *string
	if seq.argFlag != "" {
		arg = fs.String(seq.argFlag, seq.argDefault, seq.argHelp)
	}
	dryRun := fs.Bool("dry-run", false, "list the steps and change nothing")
	if _, err := parseFlags(fs, args[1:], seq.summary, "control-skillmart setup "+name); err != nil {
		return nil, err
	}
	value := ""
	if arg != nil {
		value = *arg
	}
	steps := seq.steps(value)
	if *dryRun {
		planned := make([]stepResult, len(steps))
		for i, st := range steps {
			planned[i] = stepResult{Step: st.Name, Expect: st.Expect}
		}
		return map[string]any{"dry_run": true, "sequence": name, "steps": planned, "end_state": seq.endState}, nil
	}
	b, err := sessionFor(e)
	if err != nil {
		return nil, err
	}
	results, failed := runSteps(steps, func(st setupStep) error { return st.run(b) })
	a, recErr := b.record(artifact{Action: "setup", Target: name})
	out := map[string]any{"sequence": name, "steps": results, "evidence": a}
	if failed >= 0 {
		return out, &hintError{msg: fmt.Sprintf("setup %s stopped at step %d (%s): %s", name, failed+1, steps[failed].Name, results[failed].Error), hint: "read the evidence it recorded and run control-skillmart doctor; report the step if the app is at fault"}
	}
	out["end_state"] = seq.endState
	return out, recErr
}
