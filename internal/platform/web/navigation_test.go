package web_test

import (
	"errors"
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
	// Each level's meaning is behind an info toggle beside its name, outside its checkbox's label.
	for _, level := range []string{"Required", "Recommended"} {
		if !strings.Contains(page, `</label><details class="group/info relative flex-none"><summary`) || !strings.Contains(page, `aria-label="What `+level+` means"`) {
			t.Errorf("the %s level's meaning isn't behind an info toggle", level)
		}
	}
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
	browsing := newBrowsingCatalog()
	browsing.noneUnvetted = true
	groups := newSite(t, browsing)

	for path, h := range map[string]http.Handler{"/libraries": handler, "/skills": handler, "/stacks": handler, "/browse/techs": groups, "/g/techs/go": groups} {
		resp := get(t, h, path)
		if resp.Code != http.StatusOK {
			t.Errorf("%s answered %d", path, resp.Code)
		}
		if text := visibleText(t, resp.Body.String()); strings.Contains(text, "Include unvetted libraries") {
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

// A library the address names that the list doesn't hold, such as an unvetted one once unvetted libraries are off,
// stays as a ticked box, so the empty list explains itself and the visitor can untick it.
func TestSkillsPageKeepsALibraryTheListDoesntHoldTicked(t *testing.T) {
	page := get(t, newSite(t, skillsAcrossLibraries()), "/skills?libs=stranger%2Frules").Body.String()

	assertShows(t, page, "S stranger/ rules 0", "No skill passes these filters.")
	if !strings.Contains(page, `value="stranger/rules" checked`) {
		t.Error("the library the address names isn't a ticked box")
	}
}

// When Skillmart can't tell whether any listed library is unvetted, lists still answer and keep offering them.
func TestListsOfferUnvettedLibrariesWhenTheCheckFails(t *testing.T) {
	c := skillsAcrossLibraries()
	c.unvettedErr = errors.New("database unavailable")

	resp := get(t, newSite(t, c), "/skills")

	if resp.Code != http.StatusOK || !strings.Contains(visibleText(t, resp.Body.String()), "Include unvetted libraries") {
		t.Errorf("/skills answered %d without the opt-in when the check failed", resp.Code)
	}
}

// Skills come by level, Required, Recommended, Available, then Dependency, and by title within each.
func TestSkillsPageOrdersByLevelThenTitle(t *testing.T) {
	c := skillsAcrossLibraries()
	lib := views.LibraryRef{Owner: "other", Name: "go-rules"}
	c.allSkills = append(c.allSkills,
		views.SkillCard{Library: lib, Vetted: true, Skill: domain.Skill{Name: "zeta", ID: "skills/zeta", Level: domain.LevelRecommended, Title: "Zeta"}},
		views.SkillCard{Library: lib, Vetted: true, Skill: domain.Skill{Name: "alpha", ID: "skills/alpha", Level: domain.LevelAvailable, Title: "Alpha"}})

	text := visibleText(t, get(t, newSite(t, c), "/skills").Body.String())

	if zeta, alpha := strings.Index(text, "Zeta zeta Recommended"), strings.Index(text, "Alpha alpha"); zeta < 0 || alpha < 0 || zeta > alpha {
		t.Errorf("a recommended skill should come before an available one whatever their titles: %s", text)
	}
}

// A rule's comparison of two versions keeps the rule's side panel, as its tabs do.
func TestRuleComparisonKeepsItsSidePanel(t *testing.T) {
	page := get(t, newSite(t, newCatalog()), errorsRule+"?from=1.0.0&tab=versions&to=2.0.0").Body.String()

	if !strings.Contains(page, "<aside") || !strings.Contains(visibleText(t, page), "Add to cart") {
		t.Error("the comparison has no side panel with its install box")
	}
}

// A curated skill's "From source" badge says what it means: on hover in the list across libraries, and on hover or
// focus, and to screen readers, on the skill's page.
func TestACuratedSkillsBadgeExplainsItself(t *testing.T) {
	handler := newSite(t, skillsAcrossLibraries())
	want := "This skill comes from upstream. example/rules doesn't keep its own copy; projects install it straight from upstream's repository."

	if page := get(t, handler, "/skills").Body.String(); !strings.Contains(page, `title="This skill comes from upstream. example/rules doesn&#39;t keep`) {
		t.Error("the list's From upstream badge has no tooltip")
	}
	curated := get(t, handler, library+"/skills/acme-correct").Body.String()
	if !strings.Contains(curated, `<a class="text-inherit decoration-border underline-offset-3 hover:text-ink hover:decoration-border-strong" href="/example/rules">example/rules</a><span aria-hidden="true"> doesn&#39;t keep`) {
		t.Error("the skill page's From upstream note doesn't lead to the library")
	}
	if text := visibleText(t, curated); !strings.Contains(text, "From upstream : "+want) {
		t.Errorf("the skill page's From upstream badge doesn't explain itself: %s", text)
	}
}

// A forked skill's badge reads "Forked from" its source on the skill's page, and Fork in lists, and each says in a line,
// at once on hover or focus and to screen readers, that the library created its own copy; the page's leads to the
// original, and leaves why to its Forked from panel.
func TestAForkedSkillsBadgeExplainsItself(t *testing.T) {
	handler := newSite(t, skillsAcrossLibraries())
	want := "example/rules created its own copy of this skill from upstream."

	page := get(t, handler, library+"/skills/verify").Body.String()
	if text := visibleText(t, page); !strings.Contains(text, "Forked from upstream : "+want) {
		t.Errorf("the skill page's fork badge doesn't explain itself: %s", text)
	}
	if !strings.Contains(page, `group-hover/fork:block`) || !slices.Contains(links(t, page, "See the original →"), "https://github.com/acme/skills/tree/0123456789abcdef0123456789abcdef01234567/skills/verify") {
		t.Error("the skill page's fork note doesn't open on hover or lead to the original")
	}
	if text := visibleText(t, get(t, handler, "/skills").Body.String()); !strings.Contains(text, "Fork : "+want) {
		t.Errorf("the list's fork badge doesn't explain itself: %s", text)
	}
	if !strings.Contains(page, `<a class="text-inherit decoration-border underline-offset-3 hover:text-ink hover:decoration-border-strong" href="/example/rules">example/rules</a><span aria-hidden="true"> created its own copy`) {
		t.Error("the skill page's fork note doesn't lead to the library")
	}
	if strings.Count(visibleText(t, page), "Work in any agent harness.") != 1 {
		t.Error("the skill page should give the fork's reason once, in its Forked from panel, not in the badge's note")
	}
}

// A skill's SKILL.md tab leads with its frontmatter, as the file does, in the same collapsible Metadata box as a rule's,
// with the fields under metadata as fields of their own.
func TestSkillFileTabShowsItsFrontmatterAsMetadata(t *testing.T) {
	c := skillsCatalog()
	page := c.skills["example/rules"]
	for i, s := range page.Skills {
		if s.Name == "verify" {
			page.Skills[i].Markdown = "---\nname: verify\ndescription: Verify the app.\nmetadata:\n  trailguide-skill-type: review\n  trailguide-rules-used: |\n    techs/go/return-errors\n---\n\n# Verify\n\nProve it works.\n"
			page.Skills[i].MarkdownHTML = "<h1>Verify</h1>\n<p>Prove it works.</p>\n"
		}
	}
	c.skills["example/rules"] = page

	body := get(t, newSite(t, c), library+"/skills/verify?tab=skill").Body.String()

	assertShows(t, body, "Metadata name verify description Verify the app. trailguide-skill-type review trailguide-rules-used techs/go/return-errors Verify Prove it works.")
	if !strings.Contains(body, `open data-metadata>`) {
		t.Error("the SKILL.md tab's frontmatter isn't in the collapsible Metadata box")
	}
}
