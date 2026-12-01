package web

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// minOutline is how many sections a rule needs before its page shows a table of contents.
const minOutline = 3

// outlineEntry is a section in a rule's table of contents: its heading's id and text, and whether it's nested under
// the section before it.
type outlineEntry struct {
	id, text string
	nested   bool
}

// ruleOutline splits a rule's rendered body into its lead, its first paragraph, which states the rule, and the rest,
// and returns the intro too: what comes before the rest's first section.
// When the rest has sections, the paragraphs before the first gain an Overview heading, and outline lists the
// sections, with the level under the top one nested, or nothing when there are fewer than minOutline.
func ruleOutline(body string) (lead, intro, rest string, outline []outlineEntry) {
	nodes, err := html.ParseFragment(strings.NewReader(body), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil || len(nodes) == 0 {
		return "", "", body, nil
	}
	var elements []*html.Node
	for _, n := range nodes {
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) == "" {
			continue
		}
		elements = append(elements, n)
	}
	if len(elements) > 0 && elements[0].DataAtom == atom.P {
		lead, elements = render(elements[0]), elements[1:]
	}

	top := 0
	for _, n := range elements {
		if l := headingLevel(n); l > 0 && (top == 0 || l < top) {
			top = l
		}
	}
	var b, introB strings.Builder
	sections := 0
	inIntro := true
	for i, n := range elements {
		level := headingLevel(n)
		if level > 0 {
			inIntro = false
		}
		if inIntro {
			introB.WriteString(render(n))
		}
		if i == 0 && top > 0 && level == 0 {
			b.WriteString("<h" + string(rune('0'+top)) + ` id="overview">Overview</h` + string(rune('0'+top)) + ">")
			outline = append(outline, outlineEntry{id: "overview", text: "Overview"})
		}
		if id := attr(n, "id"); id != "" && (level == top || level == top+1) && top > 0 {
			text := strings.TrimSpace(textOf(n))
			if level == top {
				sections++
			} else {
				text = strings.TrimPrefix(text, "Application: ")
			}
			outline = append(outline, outlineEntry{id: id, text: text, nested: level > top})
		}
		b.WriteString(render(n))
	}
	if sections < minOutline {
		outline = nil
	}
	return lead, introB.String(), b.String(), outline
}

// headingLevel is an h2 to h4's level, or 0 for anything else.
func headingLevel(n *html.Node) int {
	switch n.DataAtom {
	case atom.H2:
		return 2
	case atom.H3:
		return 3
	case atom.H4:
		return 4
	}
	return 0
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func textOf(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return b.String()
}

func render(n *html.Node) string {
	var b bytes.Buffer
	if err := html.Render(&b, n); err != nil {
		return ""
	}
	return b.String()
}
