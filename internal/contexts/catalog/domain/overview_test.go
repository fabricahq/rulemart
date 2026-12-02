package domain

import (
	"regexp"
	"strings"
	"testing"
)

// A skill's and a stack's overview pages come with every file they name, as repository paths at the release's commit,
// and the page's Markdown rendered. A stack's lists show its overview page's line instead of its README's.
func TestAssembleReadsOverviewPages(t *testing.T) {
	release := schemaThreeReleaseWith(t, func(f files) {
		f["skills/src/skills/build/overview.md"] = "---\ntagline: Ship one slice at a time.\nsummary: Ship slices.\nvideo:\n  file: media/demo.mp4\n  poster: media/poster.png\n  captions: media/demo.vtt\n  title: A walkthrough\ngallery:\n  - file: media/slide.png\n    alt: The slide\n    caption: Why it exists.\n---\n\nShip each slice.\n\n## How it works\n\nIt plans.\n"
		f["skills/src/stacks/verification/overview.md"] = "---\ntagline: Prove it works.\n---\n\nProve the work.\n\n![The proof](media/proof.png)\n"
	})
	lib, err := Assemble(repo, []ReleaseSnapshot{release}, limits, markup{})
	if err != nil {
		t.Fatal(err)
	}
	build := lib.Skills[1]
	o := build.Overview
	if o == nil || o.Tagline != "Ship one slice at a time." || o.ListSummary() != "Ship slices." || o.Commit != release.CommitID ||
		o.Cover != "skills/src/skills/build/media/poster.png" || !o.ShowsImages {
		t.Fatalf("build's overview = %+v", o)
	}
	if o.Video == nil || *o.Video != (OverviewVideo{File: "skills/src/skills/build/media/demo.mp4", Poster: "skills/src/skills/build/media/poster.png", Captions: "skills/src/skills/build/media/demo.vtt", Title: "A walkthrough"}) {
		t.Errorf("video = %+v", o.Video)
	}
	if len(o.Gallery) != 1 || o.Gallery[0] != (OverviewImage{File: "skills/src/skills/build/media/slide.png", Alt: "The slide", Caption: "Why it exists."}) {
		t.Errorf("gallery = %+v", o.Gallery)
	}
	if !strings.Contains(o.HTML, "Ship each slice.") || !strings.Contains(o.HTML, "How it works") {
		t.Errorf("html = %q", o.HTML)
	}
	stack := lib.Stacks[0].Overview
	if stack == nil || stack.ListSummary() != "Prove it works." || !stack.ShowsImages || stack.Video != nil {
		t.Errorf("stack's overview = %+v", stack)
	}
	if lib.Stacks[0].Summary != "Prove it works." {
		t.Errorf("a stack with an overview page should list its tagline, but its summary is %q", lib.Stacks[0].Summary)
	}
	if lib.Skills[2].Overview != nil {
		t.Errorf("verify has no overview page, but got %+v", lib.Skills[2].Overview)
	}
}

// A release whose overview page doesn't parse fails, as trailguide library check does.
func TestAssembleRefusesAnInvalidOverviewPage(t *testing.T) {
	release := schemaThreeReleaseWith(t, func(f files) {
		f["skills/src/skills/build/overview.md"] = "---\nsummary: No tagline.\n---\n\nPitch.\n"
	})
	if _, err := Assemble(repo, []ReleaseSnapshot{release}, limits, markup{}); err == nil || !strings.Contains(err.Error(), "skills/src/skills/build/overview.md") {
		t.Fatalf("err = %v, want one naming the overview page", err)
	}
}

func TestReadmeOpening(t *testing.T) {
	for _, test := range []struct{ name, readme, want string }{
		{"its Overview section", "# Build\n\nIntro.\n\n## Overview\n\nWhat it does.\n\n### Detail\n\nMore.\n\n## Usage\n\nRun it.\n", "What it does.\n\n### Detail\n\nMore.\n"},
		{"its opening", "# Build\n\nIntro line.\n\nSecond paragraph.\n\n## Usage\n\nRun it.\n", "Intro line.\n\nSecond paragraph.\n"},
		{"a heading inside code", "# Build\n\n```sh\n## not a heading\n```\n\n## Usage\n", "```sh\n## not a heading\n```\n"},
		{"nothing before its sections", "# Build\n\n## Usage\n\nRun it.\n", ""},
		{"reference definitions after it", "# Build\n\nSee [setup][guide] and [Usage](#usage).\n\n## Usage\n\nRun it.\n\n[guide]: docs/setup.md\n[top]: #build\n", "See [setup][guide] and [Usage](#usage).\n\n[guide]: docs/setup.md\n[top]: #build\n"},
	} {
		if got := readmeOpening(test.readme); got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}

// An overview page's own images load at the release's commit, as its gallery and video do, so moving the tag can't
// change them; a link out of the page's folder still follows the release.
func TestOverviewImagesLoadAtTheCommit(t *testing.T) {
	page := MarkdownSource{Repository: "example/rules", File: "skills/src/stacks/fk/overview.md", Tag: "release/5", LatestTag: "release/5", Layout: RulesLayout, LatestLayout: RulesLayout, Commit: "abc123"}
	if got, want := page.ImageURL("media/proof.png"), "https://raw.githubusercontent.com/example/rules/abc123/skills/src/stacks/fk/media/proof.png"; got != want {
		t.Errorf("ImageURL = %q, want %q", got, want)
	}
}

// imageMarkup renders as markup does, but draws each Markdown image as an <img> tag, as the real renderer does.
type imageMarkup struct{ markup }

func (imageMarkup) Markdown(body string, _ MarkdownSource, allowance int64) (string, int64, error) {
	return within("<p>"+regexp.MustCompile(`!\[[^\]]*\]\(([^)\s]+)\)`).ReplaceAllString(body, `<img src="$1">`)+"</p>\n", allowance)
}

// A page whose only image is on the web shows images, so the Images filter keeps it.
func TestAssembleCountsAWebImageAsShowingImages(t *testing.T) {
	release := schemaThreeReleaseWith(t, func(f files) {
		f["skills/src/skills/build/overview.md"] = "---\ntagline: Ship it.\n---\n\nShip.\n\n![The plan](https://example.com/plan.png)\n"
	})
	lib, err := Assemble(repo, []ReleaseSnapshot{release}, limits, imageMarkup{})
	if err != nil {
		t.Fatal(err)
	}
	if o := lib.Skills[1].Overview; o == nil || !o.ShowsImages {
		t.Errorf("build's overview = %+v, want one that shows images", o)
	}
}

// An excerpt's links to a heading open the README tab, and code that shows such a link stays as written.
func TestReadmeTabLinks(t *testing.T) {
	html := `<p>See <a href="#usage">Usage</a> and <code>[Usage](#usage)</code>.</p>`
	want := `<p>See <a href="?tab=readme#usage">Usage</a> and <code>[Usage](#usage)</code>.</p>`
	if got := readmeTabLinks(html); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
