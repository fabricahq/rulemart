// Read the overview pages of a library's skills and stacks: the short page, overview.md, that sells a skill or stack to
// someone deciding whether to install it, and the opening of a README.md, which pages show in its place.

package domain

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/fabricahq/trailguide/trailguide/skillcatalog"
)

// Overview is a skill's or stack's overview page, as Skillmart shows it on its Overview tab and in lists. Every file it
// names is a repository path at Commit, which pages turn into addresses with the library's current name.
type Overview struct {
	// Tagline is the page's headline, and Summary a shorter line for lists, or empty, where lists show Tagline.
	Tagline string `json:"tagline"`
	Summary string `json:"summary,omitempty"`
	// Cover is the image lists show for the skill, or empty.
	Cover string `json:"cover,omitempty"`
	// Video is the page's demo video, or nil.
	Video *OverviewVideo `json:"video,omitempty"`
	// Gallery is the page's slides or screenshots, in order.
	Gallery []OverviewImage `json:"gallery,omitempty"`
	// ShowsImages reports whether the page shows an image other than the video's poster: in its gallery or its body.
	ShowsImages bool `json:"showsImages,omitempty"`
	// HTML is the Markdown after the front matter rendered: its pitch, then its sections.
	HTML string `json:"html"`
	// Commit is the commit of the release the page is from, which addresses its video.
	Commit string `json:"commit"`
}

// OverviewVideo is an overview page's video: File, an MP4 or WebM, Poster, the image shown before it plays, Captions,
// a WebVTT file, or empty, and Title, what it shows, or empty.
type OverviewVideo struct {
	File     string `json:"file"`
	Poster   string `json:"poster"`
	Captions string `json:"captions,omitempty"`
	Title    string `json:"title,omitempty"`
}

// OverviewImage is a slide or screenshot of an overview page's gallery: File, Alt, what it shows, and Caption, a line
// under it, or empty.
type OverviewImage struct {
	File    string `json:"file"`
	Alt     string `json:"alt"`
	Caption string `json:"caption,omitempty"`
}

// ListSummary returns the line lists show for the page: its summary, or else its tagline.
func (o *Overview) ListSummary() string {
	if o == nil {
		return ""
	}
	if o.Summary != "" {
		return o.Summary
	}
	return o.Tagline
}

// ListLine returns the line lists and search show for the skill: its overview page's summary or tagline, or else its
// SKILL.md description, which is written for agents choosing a skill.
func (s Skill) ListLine() string { return cmp.Or(s.Overview.ListSummary(), s.Description) }

// overviewReader parses the overview page among files, a skill's with skillcatalog.SkillOverview or a stack's with
// skillcatalog.StackOverview.
type overviewReader func(files map[string][]byte) (skillcatalog.Overview, bool, error)

// readOverview reads the overview page in folder, a skill's or stack's source folder, in release r, with read, and
// returns nil when it has none.
func (a *assembly) readOverview(r ReleaseSnapshot, folder, title string, read overviewReader) (*Overview, error) {
	file := folder + "/overview.md"
	text, err := a.readRepositoryFile(r, file)
	if errors.Is(err, ErrFileMissing) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %v", file, err)
	}
	page, ok, err := read(map[string][]byte{file: text})
	if err != nil || !ok {
		// trailguide library check fails a library whose overview page doesn't parse.
		return nil, fmt.Errorf("%s: %v", file, err)
	}
	overview := &Overview{
		Tagline: page.Tagline, Summary: page.Summary, Cover: page.Cover,
		Commit: r.CommitID,
	}
	if page.Video != nil {
		overview.Video = &OverviewVideo{File: page.Video.File, Poster: page.Video.Poster, Captions: page.Video.Captions, Title: page.Video.Title}
	}
	for _, image := range page.Gallery {
		overview.Gallery = append(overview.Gallery, OverviewImage{File: image.File, Alt: image.Alt, Caption: image.Caption})
	}
	source := MarkdownSource{
		Repository: LibraryPlaceholder, File: file, Title: cmp.Or(readmeTitle(string(page.Body)), title),
		Tag: r.Tag, LatestTag: r.Tag, Layout: RulesLayout, LatestLayout: RulesLayout, Commit: r.CommitID,
	}
	if overview.HTML, err = a.render(string(page.Body), source); err != nil {
		return nil, fmt.Errorf("%s: %v", file, err)
	}
	// The page shows images when it has a gallery or its Markdown draws one, from its media/ folder or the web.
	overview.ShowsImages = len(page.Gallery) > 0 || len(page.Images) > 0 || strings.Contains(overview.HTML, "<img ")
	return overview, nil
}

// readmeOpening returns what a skill's Overview tab shows of its README, text, when it has no overview page: its
// "## Overview" section, without the heading, when it has one, and otherwise everything before its first "##"
// heading, without its title. It's empty when that holds nothing.
func readmeOpening(text string) string {
	lines := strings.Split(text, "\n")
	var section, opening []string
	inSection, beforeFirst, fenced := false, true, false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
		}
		if !fenced && strings.HasPrefix(trimmed, "## ") {
			beforeFirst = false
			inSection = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(trimmed, "## ")), "overview")
			continue
		}
		if !fenced && strings.HasPrefix(trimmed, "# ") {
			if inSection {
				inSection = false
			}
			continue
		}
		switch {
		case inSection:
			section = append(section, line)
		case beforeFirst:
			opening = append(opening, line)
		}
	}
	body := strings.TrimSpace(strings.Join(section, "\n"))
	if body == "" {
		body = strings.TrimSpace(strings.Join(opening, "\n"))
	}
	if body == "" {
		return ""
	}
	// The excerpt keeps the README's reference definitions, wherever they are, so its reference links still resolve,
	// and its links to a heading open the README tab there, since the Overview tab may not have that heading.
	var missing []string
	for _, definition := range referenceDefinitions(lines) {
		if !strings.Contains(body, definition) {
			missing = append(missing, definition)
		}
	}
	if len(missing) > 0 {
		body += "\n\n" + strings.Join(missing, "\n")
	}
	return fragmentLink.ReplaceAllString(body, "${1}?tab=readme#") + "\n"
}

// referenceDefinition matches a Markdown link reference definition, such as [setup]: docs/setup.md.
var referenceDefinition = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:\s*\S`)

// fragmentLink matches the start of a link, inline or in a reference definition, to a heading of the same page.
var fragmentLink = regexp.MustCompile(`(?m)(\]\(\s*|^ {0,3}\[[^\]]+\]:\s*)#`)

// referenceDefinitions returns the link reference definitions among lines, outside code fences.
func referenceDefinitions(lines []string) []string {
	var definitions []string
	fenced := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
		}
		if !fenced && referenceDefinition.MatchString(line) {
			definitions = append(definitions, line)
		}
	}
	return definitions
}
