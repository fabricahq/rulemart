package main

import (
	"fmt"
	"sort"
	"strings"
)

// axNode is one node of the page's accessibility tree, as Chrome computes it: what a screen reader announces, which
// is also what a user can tell apart on the page.
type axNode struct {
	ID       string
	Role     string
	Name     string
	Value    string
	Ignored  bool
	Children []string
	// States are the node's announced states that change what a user can do or tell, such as "pressed",
	// "disabled", "current=page", or "level=2", in a stable order.
	States []string
	// Backend is the DOM node's backend ID, which acting on the node needs; 0 when it has none.
	Backend int64
}

// axTree is the page's accessibility tree, with its root first.
type axTree struct {
	root  string
	nodes map[string]*axNode
}

// newAXTree indexes nodes, whose first node is the root.
func newAXTree(nodes []*axNode) *axTree {
	t := &axTree{nodes: make(map[string]*axNode, len(nodes))}
	for i, n := range nodes {
		if i == 0 {
			t.root = n.ID
		}
		t.nodes[n.ID] = n
	}
	return t
}

// structural roles carry no meaning of their own for a user; the snapshot shows their children in their place.
var structural = map[string]bool{"generic": true, "none": true, "presentation": true, "InlineTextBox": true, "LineBreak": true, "": true}

// visible reports whether n shows in a snapshot line of its own.
func visible(n *axNode) bool {
	if n.Ignored || structural[n.Role] {
		return false
	}
	if n.Role == "StaticText" {
		return strings.TrimSpace(n.Name) != ""
	}
	return true
}

// shownRole is the role a snapshot line shows for n, and so the role an agent names it by: Chrome's StaticText reads
// as text.
func shownRole(n *axNode) string {
	if n.Role == "StaticText" {
		return "text"
	}
	return n.Role
}

// line is n as one snapshot line: its role, its name in quotes, its value, and its states.
func line(n *axNode) string {
	s := shownRole(n)
	if name := clean(n.Name); name != "" {
		s += fmt.Sprintf(" %q", name)
	}
	if v := clean(n.Value); v != "" && n.Role != "StaticText" {
		s += fmt.Sprintf(" value=%q", v)
	}
	var states []string
	for _, st := range n.States {
		// Chrome gives list items and tree items a level too; only a heading's level tells a user something.
		if strings.HasPrefix(st, "level=") && n.Role != "heading" {
			continue
		}
		states = append(states, st)
	}
	if len(states) > 0 {
		s += " [" + strings.Join(states, ", ") + "]"
	}
	return s
}

// clean collapses runs of whitespace, as a user reads them.
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// format renders the subtree under id as indented lines, one per visible node, skipping structural nodes but not
// their children, and a text node whose words its nearest shown ancestor's name already holds.
func (t *axTree) format(id string) string {
	var b strings.Builder
	var walk func(id, parentName string, depth int)
	walk = func(id, parentName string, depth int) {
		n, ok := t.nodes[id]
		if !ok {
			return
		}
		next, name := depth, parentName
		if visible(n) && !(n.Role == "StaticText" && parentName != "" && strings.Contains(parentName, clean(n.Name))) {
			fmt.Fprintf(&b, "%s- %s\n", strings.Repeat("  ", depth), line(n))
			next = depth + 1
			if n.Role != "StaticText" {
				name = clean(n.Name)
			}
		}
		for _, c := range n.Children {
			walk(c, name, next)
		}
	}
	walk(id, "", 0)
	return b.String()
}

// query is how an agent names an element: by role and accessible name, as a user would point at it.
type query struct {
	Role string
	Name string
	// Contains matches names that contain Name, ignoring case, instead of names equal to it after collapsing space.
	Contains bool
	// Nth picks the Nth match, from 1, when several match; 0 means exactly one must match.
	Nth int
	// Within limits the search to the subtree of the first element matching it, such as a region or a dialog.
	Within *query
}

func (q query) String() string {
	s := fmt.Sprintf("role=%s name=%q", q.Role, q.Name)
	if q.Contains {
		s += " (contains)"
	}
	if q.Within != nil {
		s += " within " + q.Within.String()
	}
	return s
}

// matches reports whether n is an element q names.
func (q query) matches(n *axNode) bool {
	if n.Ignored || !(strings.EqualFold(shownRole(n), q.Role) || strings.EqualFold(n.Role, q.Role)) {
		return false
	}
	if q.Contains {
		return strings.Contains(strings.ToLower(clean(n.Name)), strings.ToLower(clean(q.Name)))
	}
	return clean(n.Name) == clean(q.Name)
}

// all returns every node under id that q matches, in document order.
func (t *axTree) all(id string, q query) []*axNode {
	var out []*axNode
	var walk func(id string)
	walk = func(id string) {
		n, ok := t.nodes[id]
		if !ok {
			return
		}
		if q.matches(n) {
			out = append(out, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(id)
	return out
}

// scope returns the root of the subtree q searches: the first match of q.Within, or the whole page.
func (t *axTree) scope(q query) (string, error) {
	if q.Within == nil {
		return t.root, nil
	}
	within, err := t.find(*q.Within)
	if err != nil {
		return "", fmt.Errorf("find the container: %w", err)
	}
	return within.ID, nil
}

// find returns the one node q names. When none or several match, the error says which elements the agent might have
// meant: the closest names of the same role, and the roles of elements with that name.
func (t *axTree) find(q query) (*axNode, error) {
	root, err := t.scope(q)
	if err != nil {
		return nil, err
	}
	found := t.all(root, q)
	switch {
	case q.Nth > 0 && q.Nth <= len(found):
		return found[q.Nth-1], nil
	case q.Nth > 0:
		return nil, &hintError{msg: fmt.Sprintf("%s matched %d elements, so there is no match %d", q, len(found), q.Nth), hint: "lower --nth, or read the page with browser snapshot", candidates: lines(found)}
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		return nil, &hintError{msg: fmt.Sprintf("%s matched %d elements", q, len(found)), hint: "pass --nth N to pick one, or --within-role and --within-name to search one region", candidates: lines(found)}
	}
	return nil, &hintError{msg: fmt.Sprintf("nothing on the page matches %s", q), hint: "pick one of the candidates, pass --contains for a partial name, or read the page with browser snapshot", candidates: t.closest(root, q, 8)}
}

// lines returns each node's snapshot line.
func lines(nodes []*axNode) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = line(n)
	}
	return out
}

// closest returns at most limit lines of elements q may have meant: elements whose name is q's under another role
// first, then elements of q's role ranked by how close their names are.
func (t *axTree) closest(root string, q query, limit int) []string {
	type scored struct {
		line  string
		score int
	}
	var same, other []scored
	seen := map[string]bool{}
	var walk func(id string)
	walk = func(id string) {
		n, ok := t.nodes[id]
		if !ok {
			return
		}
		if visible(n) && n.Role != "StaticText" && !seen[line(n)] {
			name := strings.ToLower(clean(n.Name))
			want := strings.ToLower(clean(q.Name))
			switch {
			case strings.EqualFold(n.Role, q.Role) && name != "":
				seen[line(n)] = true
				same = append(same, scored{line(n), distance(name, want)})
			case name == want && name != "":
				seen[line(n)] = true
				other = append(other, scored{line(n), 0})
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	sort.SliceStable(same, func(i, j int) bool { return same[i].score < same[j].score })
	var out []string
	for _, s := range append(other, same...) {
		if len(out) == limit {
			break
		}
		out = append(out, s.line)
	}
	return out
}

// distance is the edit distance between a and b, counting a containing b as close.
func distance(a, b string) int {
	if b != "" && strings.Contains(a, b) {
		return len(a) - len(b)
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
