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
// A rule that opens with an Overview section, as the rule template asks, returns that section's heading too, with
// the section's first paragraph as its lead, the rest of the section as its intro, and what follows the section as
// the rest; heading is empty for any other rule.
// When the rest has sections, the paragraphs before the first gain an Overview heading, and outline lists the
// sections, with the level under the top one nested, or nothing when there are fewer than minOutline. An Overview
// section isn't counted among them, since it leads every rule that has one.
func ruleOutline(body string) (heading, lead, intro, rest string, outline []outlineEntry) {
	nodes, err := html.ParseFragment(strings.NewReader(body), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil || len(nodes) == 0 {
		return "", "", "", body, nil
	}
	var elements []*html.Node
	for _, n := range nodes {
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) == "" {
			continue
		}
		elements = append(elements, n)
	}
	overview := len(elements) > 0 && isOverview(elements[0])
	sectionEnd := 0
	if overview {
		heading = render(elements[0])
		lead, intro, sectionEnd = overviewSection(elements)
	} else if len(elements) > 0 && elements[0].DataAtom == atom.P {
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
				if !isOverview(n) {
					sections++
				}
			} else {
				text = strings.TrimPrefix(text, "Application: ")
			}
			outline = append(outline, outlineEntry{id: id, text: text, nested: level > top})
		}
		if i >= sectionEnd {
			b.WriteString(render(n))
		}
	}
	if sections < minOutline {
		outline = nil
	}
	if !overview {
		intro = introB.String()
	}
	return heading, lead, intro, b.String(), outline
}

// isOverview reports whether n is an Overview section's heading.
func isOverview(n *html.Node) bool {
	return headingLevel(n) > 0 && strings.EqualFold(strings.TrimSpace(textOf(n)), "Overview")
}

// overviewSection returns the first paragraph of the Overview section that elements open with, the rest of the
// section, up to the next heading at its level or above, and the index in elements where that heading, or the end, is.
func overviewSection(elements []*html.Node) (lead, intro string, end int) {
	level := headingLevel(elements[0])
	end = len(elements)
	for i := 1; i < len(elements); i++ {
		if l := headingLevel(elements[i]); l > 0 && l <= level {
			end = i
			break
		}
	}
	section := elements[1:end]
	if len(section) > 0 && section[0].DataAtom == atom.P {
		lead, section = render(section[0]), section[1:]
	}
	var b strings.Builder
	for _, n := range section {
		b.WriteString(render(n))
	}
	return lead, b.String(), end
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
