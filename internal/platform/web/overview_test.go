package web_test

import (
	"strings"
	"testing"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
)

// buildOverview is an overview page for the build skill, with a video and a gallery.
var buildOverview = &domain.Overview{
	Tagline: "Ship one slice at a time.", Summary: "Ship slices.", Cover: "skills/src/skills/build/media/poster.png",
	Video: &domain.OverviewVideo{File: "skills/src/skills/build/media/demo.mp4", Poster: "skills/src/skills/build/media/poster.png",
		Captions: "skills/src/skills/build/media/demo.vtt", Title: "A walkthrough"},
	Gallery:     []domain.OverviewImage{{File: "skills/src/skills/build/media/slide.png", Alt: "The slide", Caption: "Why it exists."}},
	ShowsImages: true, HTML: "<p>Ship each slice.</p>\n<h2>How it works</h2>\n<p>It plans.</p>\n", Commit: "abc123",
}

// withOverview returns skillsCatalog with buildOverview on the build skill, and opening as verify's README opening.
func withOverview(opening string) catalog {
	c := skillsCatalog()
	skills := c.skills["example/rules"]
	for i, s := range skills.Skills {
		switch s.Name {
		case "build":
			skills.Skills[i].Overview = buildOverview
		case "verify":
			skills.Skills[i].OpeningHTML = opening
		}
	}
	c.skills["example/rules"] = skills
	return c
}

// A skill's Overview tab shows its overview page: the tagline, the pitch, the video served from the media host at
// the release's commit, the gallery, and the page's sections; its README moves to a README tab.
func TestASkillsOverviewTabShowsItsOverviewPage(t *testing.T) {
	handler := newSite(t, withOverview(""))

	page := get(t, handler, library+"/skills/build").Body.String()
	assertShows(t, page, "Overview README SKILL.md Versions", "Ship one slice at a time. Ship each slice.", "A walkthrough", "Why it exists.", "How it works")
	for _, want := range []string{
		`src="https://cdn.jsdelivr.net/gh/example/rules@abc123/skills/src/skills/build/media/demo.mp4" type="video/mp4"`,
		`poster="https://raw.githubusercontent.com/example/rules/abc123/skills/src/skills/build/media/poster.png"`,
		`src="https://cdn.jsdelivr.net/gh/example/rules@abc123/skills/src/skills/build/media/demo.vtt"`,
		`preload="none"`, `alt="The slide"`, `href="/example/rules/skills/build?tab=readme"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the Overview tab lacks %s", want)
		}
	}
	if strings.Contains(page, "Ships one slice at a time.") {
		t.Errorf("the Overview tab should leave the README to its own tab")
	}
	readme := get(t, handler, library+"/skills/build?tab=readme").Body.String()
	if !strings.Contains(readme, "Ships one slice at a time.") || strings.Contains(readme, "Ship each slice.") {
		t.Errorf("the README tab should show the README alone")
	}
}

// A skill without an overview page shows its README's opening on its Overview tab, with a link to the whole README.
func TestASkillWithoutAnOverviewPageShowsItsReadmesOpening(t *testing.T) {
	handler := newSite(t, withOverview("<p>The opening.</p>\n"))

	page := get(t, handler, library+"/skills/verify").Body.String()
	assertShows(t, page, "The opening. Read the full README")
	if strings.Contains(page, "Prove it works.") {
		t.Errorf("the Overview tab should show the README's opening, not all of it")
	}
}

// A stack with an overview page opens on it, before its README and skills.
func TestAStacksPageOpensOnItsOverviewPage(t *testing.T) {
	c := skillsCatalog()
	skills := c.skills["example/rules"]
	skills.Stacks[0].HTML = "<p>Skills that prove the work.</p>\n"
	skills.Stacks[0].Overview = &domain.Overview{Tagline: "Prove it works.", HTML: "<p>Prove the work.</p>\n", Commit: "abc123"}
	c.skills["example/rules"] = skills
	handler := newSite(t, c)

	page := get(t, handler, library+"/stacks/verification").Body.String()
	assertShows(t, page, "Overview README Skills 1", "Prove it works. Prove the work.")
	if !strings.Contains(page, `href="/example/rules/stacks/verification?tab=readme"`) {
		t.Errorf("the README tab should be at ?tab=readme when the stack has an overview page")
	}
	if readme := get(t, handler, library+"/stacks/verification?tab=readme").Body.String(); !strings.Contains(readme, "Skills that prove the work.") {
		t.Errorf("?tab=readme should open on the README")
	}
}

// The skills list shows skills with a demo video first, with their posters, says each skill's summary, and filters
// by what a skill's overview page shows.
func TestSkillsListShowsVideosFirstAndFiltersByShowcase(t *testing.T) {
	c := withOverview("")
	for _, s := range c.skills["example/rules"].Skills {
		c.allSkills = append(c.allSkills, views.SkillCard{Library: views.LibraryRef{Owner: "example", Name: "rules"}, Vetted: true, Skill: s})
	}
	handler := newSite(t, c)

	page := get(t, handler, "/skills").Body.String()
	assertShows(t, page, "With a demo video · 1 Build build Recommended Ship slices.", "More skills · 2", "Showcase Overview page", "and how it works. 1 Images", "other images. 1 Demo video", "walks through them. 1")
	if !strings.Contains(page, `src="https://raw.githubusercontent.com/example/rules/abc123/skills/src/skills/build/media/poster.png"`) {
		t.Errorf("the video's row should show its poster")
	}
	filtered := get(t, handler, "/skills?show=video").Body.String()
	assertShows(t, filtered, "1 skill of 3")
	if strings.Contains(filtered, `href="/example/rules/skills/verify"`) {
		t.Errorf("the Demo video filter should leave out skills without one")
	}
}

// Pages let videos load only from the media host.
func TestPagesAllowVideosFromTheMediaHost(t *testing.T) {
	policy := get(t, newSite(t, skillsCatalog()), library+"/skills/build").Header().Get("Content-Security-Policy")
	if !strings.Contains(policy, "media-src https://cdn.jsdelivr.net;") {
		t.Errorf("policy = %q, want media-src for the media host", policy)
	}
}

// A search result for a skill with an overview page shows the page's summary, as the home page's card does, and
// finds the skill by it.
func TestSearchShowsASkillsOverviewSummary(t *testing.T) {
	c := withOverview("")
	for _, s := range c.skills["example/rules"].Skills {
		c.allSkills = append(c.allSkills, views.SkillCard{Library: views.LibraryRef{Owner: "example", Name: "rules"}, Vetted: true, Skill: s})
	}
	handler := newSite(t, c)

	page := get(t, handler, "/search?q=slices").Body.String()
	if !strings.Contains(page, `href="/example/rules/skills/build"`) || !strings.Contains(page, "Ship slices.") {
		t.Errorf("search should find build by its summary and show it")
	}
}
