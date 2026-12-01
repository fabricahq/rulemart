package web_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/fabricahq/rulemart/internal/contexts/catalog/domain"
	"github.com/fabricahq/rulemart/internal/contexts/catalog/views"
)

// skillsCatalog returns newCatalog with skills in example/rules: a stack of one forked skill, a standalone skill that
// uses a curated one and a rule, and the curated skill.
func skillsCatalog() catalog {
	c := newCatalog()
	verify := domain.Skill{
		Name: "verify", ID: "skills/verify", Stack: "verification", Level: domain.LevelRecommended, Title: "Verify",
		Description: "Verify the app.", Type: "review", Version: "1.0.0", HTML: "<p>Prove it works.</p>\n",
		Fork: &domain.SkillOrigin{Source: "upstream", Repository: "https://github.com/acme/skills.git", ID: "skills/verify",
			Ref: "0123456789abcdef0123456789abcdef01234567", Reason: "Work in any agent harness."},
	}
	build := domain.Skill{
		Name: "build", ID: "skills/build", Level: domain.LevelRecommended, Title: "Build", Description: "Build one slice of work.",
		Type: "playbook", Version: "2.0.1", HTML: "<p>Ships one slice at a time.</p>\n",
		Uses: []string{"upstream:skills/correct"}, Rules: []string{"techs/go/return-errors"},
	}
	correct := domain.Skill{
		Name: "acme-correct", ID: "upstream:skills/correct", Level: domain.LevelRecommended,
		Upstream: &domain.SkillOrigin{Source: "upstream", Repository: "https://github.com/acme/skills.git", ID: "skills/correct",
			Ref: "0123456789abcdef0123456789abcdef01234567"},
	}
	lib := exampleRules
	lib.Skills = 3
	page := c.pages["example/rules"]
	page.Library = lib
	c.pages["example/rules"] = page
	c.skills = map[string]views.LibrarySkills{"example/rules": {
		Library:    lib,
		Stacks:     []domain.Stack{{Name: "verification", Title: "Verification", Summary: "Prove the work on the real app."}},
		Skills:     []domain.Skill{correct, build, verify},
		RuleTitles: map[string]string{"techs/go/return-errors": "Return errors with context"},
	}}
	return c
}

// A library with skills opens on them: its stack, then its standalone skills, then the ones it curates, with Groups
// one tab over.
func TestALibraryWithSkillsOpensOnThem(t *testing.T) {
	page := get(t, newSite(t, skillsCatalog()), library).Body.String()

	for _, want := range []string{"Verification", "/example/rules/stacks/verification", "/example/rules/skills/build",
		"acme-correct", "Fork of upstream", "?tab=groups"} {
		if !strings.Contains(page, want) {
			t.Errorf("the library's page lacks %q", want)
		}
	}
	if groups := get(t, newSite(t, skillsCatalog()), library+"?tab=groups").Body.String(); !strings.Contains(groups, "techs/go") &&
		!strings.Contains(groups, "Go rules.") {
		t.Errorf("the Groups tab lacks the library's groups")
	}
}

// A skill's page shows its README, the command that installs it, the cart's key, what it uses, and the rules it
// applies, linked to their pages.
func TestASkillsPageShowsHowToInstallItAndWhatItUses(t *testing.T) {
	resp := get(t, newSite(t, skillsCatalog()), library+"/skills/build")
	if resp.Code != http.StatusOK {
		t.Fatalf("answered %d", resp.Code)
	}
	page := resp.Body.String()
	for _, want := range []string{
		"Ships one slice at a time.",
		"trailguide add skill example/rules:skills/build",
		"skill::example/rules::build",
		"/example/rules/skills/acme-correct",
		"/example/rules/techs/go/return-errors",
		"Return errors with context",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the skill's page lacks %q", want)
		}
	}
}

// A fork's page says where it came from and why, and links to the upstream skill on GitHub at the commit it's based on.
func TestAForksPageLinksToItsUpstream(t *testing.T) {
	page := get(t, newSite(t, skillsCatalog()), library+"/skills/verify").Body.String()
	for _, want := range []string{"Work in any agent harness.", "https://github.com/acme/skills/tree/0123456789abcdef0123456789abcdef01234567/skills/verify"} {
		if !strings.Contains(page, want) {
			t.Errorf("the fork's page lacks %q", want)
		}
	}
}

// A skill's page answers its name in any case by redirecting to its spelling, and a name the library lacks is not found.
func TestASkillsPageRedirectsToItsSpellingAndAnswersUnknownSkills(t *testing.T) {
	handler := newSite(t, skillsCatalog())
	if resp := get(t, handler, library+"/skills/BUILD"); resp.Code/100 != 3 || resp.Header().Get("Location") != library+"/skills/build" {
		t.Errorf("/skills/BUILD answered %d to %q", resp.Code, resp.Header().Get("Location"))
	}
	if resp := get(t, handler, library+"/skills/missing"); resp.Code != http.StatusNotFound {
		t.Errorf("/skills/missing answered %d", resp.Code)
	}
}

// A stack's page lists its skills, and installs them all at once.
func TestAStacksPageInstallsItsSkills(t *testing.T) {
	page := get(t, newSite(t, skillsCatalog()), library+"/stacks/verification").Body.String()
	for _, want := range []string{"Prove the work on the real app.", "/example/rules/skills/verify", "trailguide add skill example/rules:skills/verify"} {
		if !strings.Contains(page, want) {
			t.Errorf("the stack's page lacks %q", want)
		}
	}
}
