package web

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// minOutline is how many sections a rule needs before its page shows a table of contents.
const minOutline = 3

// outlineEntry is a section in a rule's table of contents: its heading's id and text, whether it's nested under the
// section before it, and whether it's an Overview, which the Overview tab doesn't link to, since it shows the overview.
type outlineEntry struct {
	id, text string
	nested   bool
	overview bool
}

// ruleParts is a rule's rendered body split for its tabs.
type ruleParts struct {
	// heading is the rule's own Overview heading, or empty when the body doesn't open with one.
	heading string
	// lead is the paragraph that states the rule: the Overview section's first paragraph, or else the body's first.
	lead string
	// intro is what follows the lead before the first section: the rest of the Overview section, or else the
	// paragraphs before the body's first heading.
	intro string
	// rest is what the Full rule tab shows after the lead. With an Overview section, it's what follows that section,
	// and the tab shows heading and intro itself. Without one, it holds the intro under a generated Overview heading.
	rest string
	// outline lists the sections, with the level under the top one nested, or is nil when there are fewer than
	// minOutline sections besides the Overview.
	outline []outlineEntry
}

// ruleOutline splits a rule's rendered body into its parts.
func ruleOutline(body string) ruleParts {
	nodes, err := html.ParseFragment(strings.NewReader(body), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil || len(nodes) == 0 {
		return ruleParts{rest: body}
	}
	var elements []*html.Node
	for _, n := range nodes {
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) == "" {
			continue
		}
		elements = append(elements, n)
	}
	var parts ruleParts
	overview := len(elements) > 0 && isOverview(elements[0])
	sectionEnd := 0
	if overview {
		parts.heading = render(elements[0])
		parts.lead, parts.intro, sectionEnd = overviewSection(elements)
	} else if len(elements) > 0 && elements[0].DataAtom == atom.P {
		parts.lead, elements = render(elements[0]), elements[1:]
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
			parts.outline = append(parts.outline, outlineEntry{id: "overview", text: "Overview", overview: true})
		}
		leading := overview && i == 0
		if id := attr(n, "id"); id != "" && (level == top || level == top+1) && top > 0 {
			text := strings.TrimSpace(textOf(n))
			if level == top {
				if !leading {
					sections++
				}
			} else {
				text = strings.TrimPrefix(text, "Application: ")
			}
			parts.outline = append(parts.outline, outlineEntry{id: id, text: text, nested: level > top, overview: isOverview(n)})
		}
		if i >= sectionEnd {
			b.WriteString(render(n))
		}
	}
	if sections < minOutline {
		parts.outline = nil
	}
	if !overview {
		parts.intro = introB.String()
	}
	parts.rest = b.String()
	return parts
}

// isOverview reports whether n is an Overview section's heading.
func isOverview(n *html.Node) bool {
	return headingLevel(n) > 0 && strings.EqualFold(strings.TrimSpace(textOf(n)), "Overview")
}

// overviewSection returns the first paragraph of the Overview section that elements open with, the rest of the
// section, and the index in elements where the section ends: at the next heading of any level, since an overview
// holds no subsections, or at the end.
func overviewSection(elements []*html.Node) (lead, intro string, end int) {
	end = len(elements)
	for i := 1; i < len(elements); i++ {
		if headingLevel(elements[i]) > 0 {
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
