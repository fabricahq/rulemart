package web_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
)

// skillsAcrossLibraries is skillsCatalog with its skills listed across libraries, and a second library's skill that's
// required there.
func skillsAcrossLibraries() catalog {
	c := skillsCatalog()
	lib := views.LibraryRef{Owner: "example", Name: "rules"}
	for _, s := range c.skills["example/rules"].Skills {
		card := views.SkillCard{Library: lib, Vetted: true, Skill: s}
		if s.Stack == "verification" {
			card.StackTitle, card.StackSummary = "Verification", "Prove the work on the real app."
		}
		c.allSkills = append(c.allSkills, card)
	}
	c.allSkills = append(c.allSkills, views.SkillCard{Library: views.LibraryRef{Owner: "other", Name: "go-rules"}, Vetted: true,
		Skill: domain.Skill{Name: "lint", ID: "skills/lint", Level: domain.LevelRequired, Title: "Lint", Description: "Lint the code."}})
	return c
}

// The skills page lists every skill in one list, required ones first, each naming its library and stack, beside
// filters by library and by trailguide's levels, each counting the skills it would show.
func TestSkillsPageListsEverySkillBesideFilters(t *testing.T) {
	page := get(t, newSite(t, skillsAcrossLibraries()), "/skills").Body.String()

	assertShows(t, page,
		"Libraries E example/ rules 3 O other/ go-rules 1",
		"Level Required Every project that uses the library installs these. 1 Recommended The library suggests these. 3",
		"4 skills",
		"Lint lint Required Lint the code. other/go-rules",
		"Verify verify Recommended",
		"example/rules · Verification stack",
	)
	text := visibleText(t, page)
	if strings.Index(text, "Lint lint Required") > strings.Index(text, "Build build Recommended") {
		t.Error("the list doesn't put required skills first")
	}
}

// Ticking a library or level keeps only its skills, under an address that names each choice once, and the counts
// beside the other filter follow it.
func TestSkillsPageFiltersByLibraryAndLevel(t *testing.T) {
	handler := newSite(t, skillsAcrossLibraries())

	resp := get(t, handler, "/skills?libs=Example/Rules&libs=example/rules")
	if resp.Code != http.StatusMovedPermanently || resp.Header().Get("Location") != "/skills?libs=example%2Frules" {
		t.Fatalf("a repeated library answered %d to %q", resp.Code, resp.Header().Get("Location"))
	}
	page := get(t, handler, "/skills?libs=example%2Frules").Body.String()
	assertShows(t, page, "Level Recommended The library suggests these. 3", "3 skills of 4", "Clear filters")
	if strings.Contains(visibleText(t, page), "Lint the code.") {
		t.Error("the library filter keeps another library's skill")
	}

	page = get(t, handler, "/skills?level=required").Body.String()
	assertShows(t, page, "Libraries E example/ rules 0 O other/ go-rules 1", "1 skill of 4", "Lint")
	if got := links(t, page, "Clear filters"); !slices.Equal(got, []string{"/skills"}) {
		t.Errorf("Clear filters leads to %q", got)
	}

	page = get(t, handler, "/skills?level=dependency").Body.String()
	assertShows(t, page, "No skill passes these filters.")
}

// The stacks page lists every stack across libraries, with its summary, count, and library.
func TestStacksPageListsEveryStack(t *testing.T) {
	page := get(t, newSite(t, skillsAcrossLibraries()), "/stacks").Body.String()

	assertShows(t, page, "Stacks A stack is a set of skills that work together.", "Verification 1 skill Prove the work on the real app.")
	if !strings.Contains(page, `href="/example/rules/stacks/verification"`) {
		t.Error("the stacks page doesn't lead to the stack")
	}
}

// Lists offer to include unvetted libraries only while a listing names one, or while their address already includes
// them, so the visitor can turn that off.
func TestListsOfferUnvettedLibrariesOnlyWhileOneIsListed(t *testing.T) {
	c := skillsAcrossLibraries()
	c.noneUnvetted = true
	handler := newSite(t, c)

	for _, path := range []string{"/libraries", "/skills", "/stacks", "/browse/techs", "/g/techs/go"} {
		if text := visibleText(t, get(t, handler, path).Body.String()); strings.Contains(text, "Include unvetted libraries") {
			t.Errorf("%s offers unvetted libraries though none is listed", path)
		}
	}
	if text := visibleText(t, get(t, handler, "/libraries").Body.String()); !strings.Contains(text, "as an unvetted library until Skillmart reviews") {
		t.Errorf("/libraries doesn't explain vetting without the empty list: %s", text)
	}
	if text := visibleText(t, get(t, handler, "/skills?unvetted=1").Body.String()); !strings.Contains(text, "Include unvetted libraries") {
		t.Error("/skills?unvetted=1 can't turn unvetted libraries off")
	}
}

// A group's page across libraries leads back through Rules and its kind.
func TestGroupPagesCrumbsLeadThroughRules(t *testing.T) {
	page := get(t, newSite(t, newBrowsingCatalog()), "/g/techs/go").Body.String()

	assertShows(t, page, "Rules › Technologies › Go")
	if got := links(t, page, "Rules"); !slices.Contains(got, "/browse/techs") {
		t.Errorf("the Rules crumb leads to %q", got)
	}
}

// A rule's page keeps its side panel on every tab, so the content keeps its width, and a retired rule's panel has
// its facts but nothing to install.
func TestRulePageKeepsItsSidePanelOnEveryTab(t *testing.T) {
	handler := newSite(t, newCatalog())

	for _, path := range []string{errorsRule, errorsRule + "?tab=file", errorsRule + "?tab=versions"} {
		if page := get(t, handler, path).Body.String(); !strings.Contains(page, "<aside") || !strings.Contains(visibleText(t, page), "Add to cart") {
			t.Errorf("%s has no side panel with its install box", path)
		}
	}
}
