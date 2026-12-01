package domain

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/fabricahq/trailguide/trailguide"
)

// Skillmart's own provenance file, as Code Rules 0.2.0 wrote it before Code Rules was renamed trailguide, names one source
// from GitHub, its release and groups, and every rule it holds at version 1.0.0.
func TestParseProvenanceReadsAFileCodeRulesWrote(t *testing.T) {
	data, err := os.ReadFile("testdata/skillmart-provenance.json")
	if err != nil {
		t.Fatal(err)
	}
	sources, err := ParseProvenance(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 {
		t.Fatalf("got %d sources", len(sources))
	}
	s := sources[0]
	if s.Name != "fabrica" || s.Library != "fabricahq/public-rules" || s.Release != 1 || !slices.Contains(s.Groups, "techs/go") {
		t.Errorf("the source is %+v", s)
	}
	want := PinnedRule{Path: "practices/code-design/express-operations-as-meaningful-steps", Version: trailguide.FirstRuleVersion}
	if len(s.Rules) < 10 || !slices.Contains(s.Rules, want) {
		t.Errorf("the source's rules are %+v", s.Rules)
	}
}

// A fork's rule, a local rule, and a rule whose ID or version trailguide wouldn't write hold no library's version, so
// update counts leave them out; a source elsewhere than GitHub keeps no library.
func TestParseProvenanceKeepsOnlyRulesAtALibrarysPublishedVersion(t *testing.T) {
	sources, err := ParseProvenance([]byte(`{
		"sources": [
			{"name": "fabrica", "repository": "https://github.com/fabricahq/public-rules", "release": 3, "groups": ["techs/go"]},
			{"name": "elsewhere", "repository": "https://gitlab.com/acme/rules.git", "groups": []},
			{"name": "fabrica", "repository": "https://github.com/someone/else.git"}
		],
		"rules": [
			{"id": "fabrica:techs/go/return-errors", "origin": {"source": "fabrica", "version": "1.2.0"}},
			{"id": "local:techs/go/return-errors", "origin": {"source": "local", "version": null}},
			{"id": "fabrica:techs/go/forked", "origin": {"source": "fabrica", "version": null}},
			{"id": "fabrica:techs/go/odd", "origin": {"source": "fabrica", "version": "v1"}},
			{"id": "fabrica:../escape", "origin": {"source": "fabrica", "version": "1.0.0"}},
			{"id": "elsewhere:practices/testing/x", "origin": {"source": "elsewhere", "version": "2.0.0"}}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 {
		t.Fatalf("got %+v, want the two sources once each", sources)
	}
	elsewhere, fabrica := sources[0], sources[1]
	if fabrica.Library != "fabricahq/public-rules" || len(fabrica.Rules) != 1 || fabrica.Rules[0].Path != "techs/go/return-errors" {
		t.Errorf("fabrica is %+v", fabrica)
	}
	if elsewhere.Library != "" || len(elsewhere.Rules) != 1 {
		t.Errorf("elsewhere is %+v", elsewhere)
	}
}

func TestParseProvenanceRefusesAFileThatIsntOne(t *testing.T) {
	for name, data := range map[string]string{
		"not JSON":   "{",
		"no sources": `{"sources": [], "rules": []}`,
		"too large":  `{"sources": [{"name": "a"}], "pad": "` + strings.Repeat("x", MaxProvenanceBytes) + `"}`,
		"a list":     `[]`,
	} {
		if sources, err := ParseProvenance([]byte(data)); err == nil {
			t.Errorf("%s: parsed %+v", name, sources)
		}
	}
}

// A project's libraries are named once, though two projects or two sources name one, in the order first named.
func TestLibraryNamesNamesEachImportedLibraryOnce(t *testing.T) {
	s := Snapshot{Projects: []Project{
		{Sources: []Source{{Library: "fabricahq/public-rules"}, {Library: ""}}},
		{Sources: []Source{{Library: "acme/rules"}, {Library: "FabricaHQ/Public-Rules"}}},
	}}
	if got := s.LibraryNames(); !slices.Equal(got, []string{"fabricahq/public-rules", "acme/rules"}) {
		t.Errorf("got %v", got)
	}
}

func TestInstallationSettingsAreTheVisitorsOrTheOrganizations(t *testing.T) {
	if got := (Installation{ID: 5, Account: "Mona"}).SettingsURL("mona"); got != "https://github.com/settings/installations/5" {
		t.Errorf("the visitor's own: %s", got)
	}
	if got := (Installation{ID: 6, Account: "octo-org"}).SettingsURL("mona"); got != "https://github.com/organizations/octo-org/settings/installations/6" {
		t.Errorf("an organization's: %s", got)
	}
}

// A source name is copied into the commands a visitor runs, and any repository's contributor can write one, so a name
// trailguide's configuration wouldn't take, such as one holding a newline or shell syntax, or local, which it reserves,
// is left out with its rules.
func TestParseProvenanceLeavesOutASourceWhoseNameTrailGuideWouldNotTake(t *testing.T) {
	sources, err := ParseProvenance([]byte(`{
		"sources": [
			{"name": "fabrica\nprintf injected\n#", "repository": "https://github.com/fabricahq/public-rules"},
			{"name": "$(touch pwned)", "repository": "https://github.com/acme/rules"},
			{"name": "Acme", "repository": "https://github.com/acme/rules"},
			{"name": "2fa", "repository": "https://github.com/acme/rules"},
			{"name": "local", "repository": "https://github.com/acme/rules"},
			{"name": "a b", "repository": "https://github.com/acme/rules"},
			{"name": "team-2", "repository": "https://github.com/acme/rules"}
		],
		"rules": [
			{"id": "fabrica\nprintf injected\n#:techs/go/x", "origin": {"source": "fabrica\nprintf injected\n#", "version": "1.0.0"}},
			{"id": "team-2:techs/go/x", "origin": {"source": "team-2", "version": "1.0.0"}}
		]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0].Name != "team-2" || len(sources[0].Rules) != 1 {
		t.Errorf("got %+v, want team-2 alone, with its rule", sources)
	}
}

// trailguide takes a source's address as written, so a project may name a GitHub library by its SSH address, and
// Skillmart still knows which library that is; an address on another host names none.
func TestGitHubLibraryReadsHTTPSAndSSHAddresses(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/fabricahq/public-library":      "fabricahq/public-library",
		"https://github.com/fabricahq/public-library.git":  "fabricahq/public-library",
		"git@github.com:fabricahq/public-library.git":      "fabricahq/public-library",
		"ssh://git@github.com/fabricahq/public-library":    "fabricahq/public-library",
		"ssh://git@GitHub.com:22/fabricahq/public-library": "fabricahq/public-library",
		"git@gitlab.com:fabricahq/public-library.git":      "",
		"https://github.com/fabricahq":                     "",
		"git@github.com:fabricahq/a/b":                     "",
	} {
		if got := gitHubLibrary(address); got != want {
			t.Errorf("gitHubLibrary(%q) = %q, want %q", address, got, want)
		}
	}
}
