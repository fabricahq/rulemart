// Tests how a rule's rendered body splits into its tabs' parts, with and without an Overview section of its own.
package web

import (
	"reflect"
	"testing"
)

func TestRuleOutlineSplitsTheBodyForItsTabs(t *testing.T) {
	const sections3 = `<h3 id="implementation">Implementation</h3><p>Steps.</p>` +
		`<h3 id="rationale">Rationale</h3><p>Why.</p><h3 id="validation">Validation</h3><p>Check.</p>`
	overview := outlineEntry{id: "overview", text: "Overview", overview: true}
	implementation := outlineEntry{id: "implementation", text: "Implementation"}
	rationale := outlineEntry{id: "rationale", text: "Rationale"}
	validation := outlineEntry{id: "validation", text: "Validation"}
	tests := []struct {
		name string
		body string
		want ruleParts
	}{
		{
			name: "an Overview section and three others",
			body: `<h3 id="overview">Overview</h3><p>Do it.</p><p>When it applies.</p>` + sections3,
			want: ruleParts{
				heading: `<h3 id="overview">Overview</h3>`, lead: "<p>Do it.</p>", intro: "<p>When it applies.</p>", rest: sections3,
				outline: []outlineEntry{overview, implementation, rationale, validation},
			},
		},
		{
			name: "an Overview section and two others",
			body: `<h3 id="overview">Overview</h3><p>Do it.</p><h3 id="rationale">Rationale</h3><p>Why.</p>` +
				`<h3 id="validation">Validation</h3><p>Check.</p>`,
			want: ruleParts{
				heading: `<h3 id="overview">Overview</h3>`, lead: "<p>Do it.</p>",
				rest: `<h3 id="rationale">Rationale</h3><p>Why.</p><h3 id="validation">Validation</h3><p>Check.</p>`,
			},
		},
		{
			name: "an Overview section with no paragraph",
			body: `<h3 id="overview">Overview</h3><ul><li>Do it.</li></ul>` + sections3,
			want: ruleParts{
				heading: `<h3 id="overview">Overview</h3>`, intro: "<ul><li>Do it.</li></ul>", rest: sections3,
				outline: []outlineEntry{overview, implementation, rationale, validation},
			},
		},
		{
			name: "an Overview section that is the whole body",
			body: `<h3 id="overview">Overview</h3><p>Do it.</p>`,
			want: ruleParts{heading: `<h3 id="overview">Overview</h3>`, lead: "<p>Do it.</p>"},
		},
		{
			name: "an Overview section at a higher level than the rest ends at the next heading",
			body: `<h2 id="overview">Overview</h2><p>Do it.</p>` + sections3,
			want: ruleParts{
				heading: `<h2 id="overview">Overview</h2>`, lead: "<p>Do it.</p>", rest: sections3,
			},
		},
		{
			name: "no Overview section",
			body: `<p>Do it.</p><p>When it applies.</p>` + sections3,
			want: ruleParts{
				lead: "<p>Do it.</p>", intro: "<p>When it applies.</p>",
				rest:    `<h3 id="overview">Overview</h3><p>When it applies.</p>` + sections3,
				outline: []outlineEntry{overview, implementation, rationale, validation},
			},
		},
		{
			name: "an Overview heading after the lead counts as a section",
			body: `<p>Do it.</p><h3 id="overview">Overview</h3><p>More.</p><h3 id="implementation">Implementation</h3>` +
				`<p>Steps.</p><h3 id="validation">Validation</h3><p>Check.</p>`,
			want: ruleParts{
				lead: "<p>Do it.</p>",
				rest: `<h3 id="overview">Overview</h3><p>More.</p><h3 id="implementation">Implementation</h3>` +
					`<p>Steps.</p><h3 id="validation">Validation</h3><p>Check.</p>`,
				outline: []outlineEntry{{id: "overview", text: "Overview"}, implementation, validation},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ruleOutline(tt.body); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %#v\nwant %#v", got, tt.want)
			}
		})
	}
}
