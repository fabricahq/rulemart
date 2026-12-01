package main

import (
	"errors"
	"strings"
	"testing"
)

// stackPage is a small accessibility tree shaped like Skillmart's stack page: a header with the cart link, and a main
// region with two links of the same name and an install region.
func stackPage() *axTree {
	return newAXTree([]*axNode{
		{ID: "1", Role: "RootWebArea", Name: "Verification stack · Skillmart", Children: []string{"2", "5"}},
		{ID: "2", Role: "banner", Children: []string{"3", "4"}},
		{ID: "3", Role: "link", Name: "Cart, 0 items", Backend: 30},
		{ID: "4", Role: "link", Name: "Sign in", Backend: 40},
		{ID: "5", Role: "main", Children: []string{"6", "7", "8", "9", "13"}},
		{ID: "6", Role: "link", Name: "public-library", Backend: 60},
		{ID: "7", Role: "heading", Name: "Verification", States: []string{"level=1"}, Children: []string{"71"}},
		{ID: "71", Role: "StaticText", Name: "Verification"},
		{ID: "8", Role: "generic", Children: []string{"81"}},
		{ID: "81", Role: "link", Name: "Create verification skill create-verification-skill Recommended", Backend: 81, Children: []string{"82", "83"}},
		{ID: "82", Role: "StaticText", Name: "Create verification skill"},
		{ID: "83", Role: "StaticText", Name: "  Recommended  "},
		{ID: "9", Role: "region", Name: "INSTALL THE STACK", Children: []string{"10", "11", "12"}},
		{ID: "10", Role: "button", Name: "Add 2 skills to cart", Backend: 100},
		{ID: "11", Role: "listitem", States: []string{"level=1"}, Children: []string{"111"}},
		{ID: "111", Role: "link", Name: "public-library", Backend: 111},
		{ID: "12", Role: "button", Name: "Agent prompt", States: []string{"pressed"}, Backend: 120},
		{ID: "13", Role: "button", Name: "Hidden", Ignored: true, Backend: 130},
	})
}

func TestFormatShowsMeaningfulNodesIndentedAndSkipsStructureAndRepeatedText(t *testing.T) {
	got := stackPage().format("1")

	want := strings.Join([]string{
		`- RootWebArea "Verification stack · Skillmart"`,
		`  - banner`,
		`    - link "Cart, 0 items"`,
		`    - link "Sign in"`,
		`  - main`,
		`    - link "public-library"`,
		`    - heading "Verification" [level=1]`,
		`    - link "Create verification skill create-verification-skill Recommended"`,
		`    - region "INSTALL THE STACK"`,
		`      - button "Add 2 skills to cart"`,
		`      - listitem`,
		`        - link "public-library"`,
		`      - button "Agent prompt" [pressed]`,
		``,
	}, "\n")
	if got != want {
		t.Errorf("format:\n%s\nwant:\n%s", got, want)
	}
}

func TestFindReturnsTheOneElementWithTheExactRoleAndName(t *testing.T) {
	n, err := stackPage().find(query{Role: "button", Name: "Add 2 skills to cart"})

	if err != nil || n.Backend != 100 {
		t.Fatalf("got %v, %v; want the Add button", n, err)
	}
}

func TestFindNamesTextByTheRoleTheSnapshotShows(t *testing.T) {
	tree := newAXTree([]*axNode{
		{ID: "1", Role: "RootWebArea", Children: []string{"2"}},
		{ID: "2", Role: "main", Children: []string{"3"}},
		{ID: "3", Role: "StaticText", Name: "Recommended", Backend: 30},
	})

	for _, role := range []string{"text", "StaticText"} {
		n, err := tree.find(query{Role: role, Name: "Recommended"})
		if err != nil || n.Backend != 30 {
			t.Errorf("role %q: got %v, %v; want the Recommended text", role, n, err)
		}
	}
}

func TestFindMatchesNamesIgnoringSurroundingSpaceAndRoleCase(t *testing.T) {
	n, err := stackPage().find(query{Role: "Button", Name: "  Add 2 skills   to cart "})

	if err != nil || n.Backend != 100 {
		t.Fatalf("got %v, %v; want the Add button", n, err)
	}
}

func TestFindWithContainsMatchesPartOfTheNameIgnoringCase(t *testing.T) {
	n, err := stackPage().find(query{Role: "link", Name: "cart,", Contains: true})

	if err != nil || n.Backend != 30 {
		t.Fatalf("got %v, %v; want the cart link", n, err)
	}
}

func TestFindRefusesSeveralMatchesAndListsThem(t *testing.T) {
	_, err := stackPage().find(query{Role: "link", Name: "public-library"})

	var h *hintError
	if !errors.As(err, &h) || len(h.candidates) != 2 || !strings.Contains(h.hint, "--nth") {
		t.Fatalf("got %v; want a hint error listing both links and suggesting --nth", err)
	}
}

func TestFindPicksTheNthMatch(t *testing.T) {
	n, err := stackPage().find(query{Role: "link", Name: "public-library", Nth: 2})

	if err != nil || n.Backend != 111 {
		t.Fatalf("got %v, %v; want the second link", n, err)
	}
}

func TestFindRefusesAnNthPastTheMatches(t *testing.T) {
	_, err := stackPage().find(query{Role: "link", Name: "public-library", Nth: 3})

	if err == nil || !strings.Contains(err.Error(), "no match 3") {
		t.Fatalf("got %v; want an error saying there is no third match", err)
	}
}

func TestFindWithinSearchesOnlyTheContainer(t *testing.T) {
	n, err := stackPage().find(query{Role: "link", Name: "public-library", Within: &query{Role: "region", Name: "install", Contains: true}})

	if err != nil || n.Backend != 111 {
		t.Fatalf("got %v, %v; want the link inside the install region", n, err)
	}
}

func TestFindReportsAMissingContainer(t *testing.T) {
	_, err := stackPage().find(query{Role: "button", Name: "Add 2 skills to cart", Within: &query{Role: "dialog", Name: "Cart", Contains: true}})

	if err == nil || !strings.Contains(err.Error(), "find the container") {
		t.Fatalf("got %v; want an error about the container", err)
	}
}

func TestFindSkipsIgnoredNodes(t *testing.T) {
	_, err := stackPage().find(query{Role: "button", Name: "Hidden"})

	if err == nil {
		t.Fatal("found an ignored node; want none")
	}
}

func TestFindWithNoMatchSuggestsTheClosestNamesAndOtherRoles(t *testing.T) {
	_, err := stackPage().find(query{Role: "button", Name: "Add to cart"})

	var h *hintError
	if !errors.As(err, &h) {
		t.Fatalf("got %v; want a hint error", err)
	}
	if len(h.candidates) == 0 || h.candidates[0] != `button "Add 2 skills to cart"` {
		t.Errorf("candidates %q; want the Add 2 skills button first", h.candidates)
	}
}

func TestFindWithNoMatchNamesTheSameNameUnderAnotherRole(t *testing.T) {
	_, err := stackPage().find(query{Role: "button", Name: "Sign in"})

	var h *hintError
	if !errors.As(err, &h) || len(h.candidates) == 0 || h.candidates[0] != `link "Sign in"` {
		t.Fatalf("got %v; want the Sign in link suggested first", err)
	}
}

func TestFindOnAnEmptyPageReportsNoMatchWithoutCandidates(t *testing.T) {
	tree := newAXTree([]*axNode{{ID: "1", Role: "RootWebArea"}})

	_, err := tree.find(query{Role: "link", Name: "Skills"})

	var h *hintError
	if !errors.As(err, &h) || len(h.candidates) != 0 {
		t.Fatalf("got %v; want a no-match error without candidates", err)
	}
}

func TestLineQuotesNamesShowsValuesAndHidesListItemLevels(t *testing.T) {
	cases := map[string]struct {
		node axNode
		want string
	}{
		"text":        {axNode{Role: "StaticText", Name: "Hello\n  world"}, `text "Hello world"`},
		"textbox":     {axNode{Role: "textbox", Name: "GitHub repository", Value: "acme/app"}, `textbox "GitHub repository" value="acme/app"`},
		"heading":     {axNode{Role: "heading", Name: "Checkout", States: []string{"level=1"}}, `heading "Checkout" [level=1]`},
		"listitem":    {axNode{Role: "listitem", States: []string{"level=1"}}, `listitem`},
		"unnamed":     {axNode{Role: "main"}, `main`},
		"two states":  {axNode{Role: "button", Name: "Commands", States: []string{"pressed", "disabled"}}, `button "Commands" [pressed, disabled]`},
		"name quotes": {axNode{Role: "link", Name: `say "hi"`}, `link "say \"hi\""`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := line(&tc.node); got != tc.want {
				t.Errorf("line = %s; want %s", got, tc.want)
			}
		})
	}
}

func TestDistanceRanksContainingNamesCloseAndCountsEdits(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"add to cart", "add to cart", 0},
		{"add 2 skills to cart", "add", 17},
		{"checkout", "checkuot", 2},
		{"", "abc", 3},
		{"abc", "", 3},
	}
	for _, tc := range cases {
		if got := distance(tc.a, tc.b); got != tc.want {
			t.Errorf("distance(%q, %q) = %d; want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
