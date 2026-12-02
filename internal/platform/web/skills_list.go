package web

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
)

// levelParam is the skills list's address parameter for the levels it keeps, comma-separated, and showParam for what
// a kept skill's overview page must show.
const (
	levelParam = "level"
	showParam  = "show"
)

// What the Showcase filter can ask a skill's overview page to show, in the order it lists them: a page at all, images,
// and a demo video.
const (
	showPage   = "page"
	showImages = "images"
	showVideo  = "video"
)

var showcases = []string{showPage, showImages, showVideo}

// skillLevels are the levels a library gives its skills, in the order the Level filter lists them: trailguide's
// required, recommended, and available, then the skills its own skills use, which install with them.
var skillLevels = []string{domain.LevelRequired, domain.LevelRecommended, domain.LevelAvailable, domain.LevelDependency}

// skillFilters are the skills list's choices: the libraries and levels it keeps, none meaning all, and whether it
// includes unvetted libraries.
type skillFilters struct {
	libraries, levels, show []string
	unvetted                bool
}

// parseSkillFilters reads the skills list's choices from an address's query, which may name each library and level in
// its own parameter, as the form sends them, or several in one, comma-separated, as the list's own address does.
// Libraries are read as the rule lists read them, by domain.LibraryFilters; a level trailguide doesn't have is
// dropped.
func parseSkillFilters(query url.Values, unvetted bool) skillFilters {
	f := skillFilters{unvetted: unvetted, libraries: domain.LibraryFilters(query[domain.LibrariesParam])}
	chosen := splitValues(query[levelParam])
	for _, level := range skillLevels {
		if slices.Contains(chosen, level) {
			f.levels = append(f.levels, level)
		}
	}
	shown := splitValues(query[showParam])
	for _, show := range showcases {
		if slices.Contains(shown, show) {
			f.show = append(f.show, show)
		}
	}
	return f
}

// splitValues returns values with each comma-separated value split into its parts, leaving out empty ones.
func splitValues(values []string) []string {
	var parts []string
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				parts = append(parts, part)
			}
		}
	}
	return parts
}

// href is the skills list's own address with these choices.
func (f skillFilters) href() string {
	values := url.Values{}
	if len(f.libraries) > 0 {
		values.Set(domain.LibrariesParam, strings.Join(f.libraries, ","))
	}
	if len(f.levels) > 0 {
		values.Set(levelParam, strings.Join(f.levels, ","))
	}
	if len(f.show) > 0 {
		values.Set(showParam, strings.Join(f.show, ","))
	}
	if f.unvetted {
		values.Set(domain.UnvettedParam, "1")
	}
	return addressOf(skillsHref, values, nil)
}

// keeps reports whether the choices keep a skill of library, owner/name in lowercase, at level, whose overview page
// shows what shows says.
func (f skillFilters) keeps(library, level string, shows func(string) bool) bool {
	return (len(f.libraries) == 0 || slices.Contains(f.libraries, library)) &&
		(len(f.levels) == 0 || slices.Contains(f.levels, level)) && f.keepsShowing(shows)
}

// keepsShowing reports whether a skill whose overview page shows what shows says has everything the Showcase filter
// asks for.
func (f skillFilters) keepsShowing(shows func(string) bool) bool {
	for _, show := range f.show {
		if !shows(show) {
			return false
		}
	}
	return true
}

// overviewShows reports whether o, a skill's overview page or nil, shows what show names.
func overviewShows(o *domain.Overview, show string) bool {
	switch {
	case o == nil:
		return false
	case show == showImages:
		return o.ShowsImages
	case show == showVideo:
		return o.Video != nil
	}
	return true
}

// skillsListView is the list of skills across libraries: the filters beside it, with how many skills each choice
// holds, and the skills that pass them.
type skillsListView struct {
	filters   skillFilters
	libraries []skillLibraryFilter
	levels    []skillLevelFilter
	showcases []skillShowFilter
	// videos are the skills that pass the filters and have a demo video, which the list shows first, skills the rest
	// that pass them, and total counts every skill before them.
	videos, skills []skillCardView
	total          int
}

// skillShowFilter is a checkbox of the skills list's Showcase filter.
type skillShowFilter struct {
	show    string
	count   int
	checked bool
}

// skillLibraryFilter is a library's checkbox in the skills list's sidebar.
type skillLibraryFilter struct {
	libraryRefView
	vetted  bool
	value   string
	count   int
	checked bool
}

// skillLevelFilter is a level's checkbox in the skills list's sidebar.
type skillLevelFilter struct {
	level   string
	count   int
	checked bool
}

// newSkillsListView describes cards, in the catalog's order of libraries, as the list across libraries with filters:
// each library's and level's count is of the skills the other filter keeps, so a count says what ticking it shows.
// The skills come by level, as the Level filter lists them, then by title.
func newSkillsListView(cards []views.SkillCard, filters skillFilters) skillsListView {
	v := skillsListView{filters: filters, total: len(cards)}
	levelCounts, showCounts := map[string]int{}, map[string]int{}
	for _, c := range cards {
		shows := func(show string) bool { return overviewShows(c.Skill.Overview, show) }
		value := strings.ToLower(c.Library.Owner + "/" + c.Library.Name)
		i := slices.IndexFunc(v.libraries, func(l skillLibraryFilter) bool { return l.value == value })
		if i < 0 {
			i = len(v.libraries)
			v.libraries = append(v.libraries, skillLibraryFilter{
				libraryRefView: newLibraryRefView(c.Library), vetted: c.Vetted,
				value: value, checked: slices.Contains(filters.libraries, value),
			})
		}
		level := cmp.Or(c.Skill.Level, domain.LevelAvailable)
		inLibrary := len(filters.libraries) == 0 || slices.Contains(filters.libraries, value)
		atLevel := len(filters.levels) == 0 || slices.Contains(filters.levels, level)
		if atLevel && filters.keepsShowing(shows) {
			v.libraries[i].count++
		}
		if inLibrary && filters.keepsShowing(shows) {
			levelCounts[level]++
		}
		// A showcase counts the skills the other filters keep that show it too.
		for _, show := range showcases {
			if inLibrary && atLevel && shows(show) && filters.keepsShowing(func(other string) bool { return other == show || shows(other) }) {
				showCounts[show]++
			}
		}
		if filters.keeps(value, level, shows) {
			card := newSkillCard(c, level)
			if card.video {
				v.videos = append(v.videos, card)
			} else {
				v.skills = append(v.skills, card)
			}
		}
	}
	// A library the address names that the list doesn't hold, such as an unvetted one after unvetted libraries are
	// turned off, stays as a ticked box, so the visitor sees why the list is empty and can untick it.
	for _, value := range filters.libraries {
		if !slices.ContainsFunc(v.libraries, func(l skillLibraryFilter) bool { return l.value == value }) {
			owner, name, _ := strings.Cut(value, "/")
			v.libraries = append(v.libraries, skillLibraryFilter{
				libraryRefView: libraryRefView{href: libraryHref(owner, name), owner: owner, name: name},
				value:          value, checked: true,
			})
		}
	}
	for _, level := range skillLevels {
		if levelCounts[level] > 0 || slices.Contains(filters.levels, level) {
			v.levels = append(v.levels, skillLevelFilter{level: level, count: levelCounts[level], checked: slices.Contains(filters.levels, level)})
		}
	}
	for _, show := range showcases {
		v.showcases = append(v.showcases, skillShowFilter{show: show, count: showCounts[show], checked: slices.Contains(filters.show, show)})
	}
	byLevel := func(x, y skillCardView) int {
		return cmp.Or(cmp.Compare(slices.Index(skillLevels, x.level), slices.Index(skillLevels, y.level)),
			cmp.Compare(strings.ToLower(x.title), strings.ToLower(y.title)))
	}
	slices.SortStableFunc(v.videos, byLevel)
	slices.SortStableFunc(v.skills, byLevel)
	return v
}

// newSkillCard describes c's skill, at level, as a row in the list across libraries.
func newSkillCard(c views.SkillCard, level string) skillCardView {
	href := libraryHref(c.Library.Owner, c.Library.Name)
	s := c.Skill
	fullName := c.Library.Owner + "/" + c.Library.Name
	card := skillCardView{
		title: s.Title, name: s.Name, href: skillHref(href, s.Name), description: cmp.Or(s.Overview.ListSummary(), s.Description), level: level,
		library: fullName, libraryHref: href, unvetted: !c.Vetted,
	}
	if s.Overview != nil && s.Overview.Video != nil {
		card.video, card.poster = true, domain.CommitRawURL(fullName, s.Overview.Commit, s.Overview.Video.Poster)
	}
	if s.Stack != "" {
		card.stack = cmp.Or(c.StackTitle, s.Stack)
	}
	if s.Fork != nil {
		card.fork = newOriginView(*s.Fork)
	}
	if s.Upstream != nil {
		card.curatedFrom = s.Upstream.Source
	}
	return card
}

// filtered reports whether a library, level, or showcase filter is on.
func (v skillsListView) filtered() bool {
	return len(v.filters.libraries)+len(v.filters.levels)+len(v.filters.show) > 0
}

// shown counts the skills that pass the filters.
func (v skillsListView) shown() int { return len(v.videos) + len(v.skills) }

// chosen counts the filters that are on, which the sidebar's disclosure counts on a phone.
func (v skillsListView) chosen() int {
	n := len(v.filters.libraries) + len(v.filters.levels) + len(v.filters.show)
	if v.filters.unvetted {
		n++
	}
	return n
}

// clearHref is the list without its library, level, and showcase filters, keeping unvetted libraries when it includes
// them.
func (v skillsListView) clearHref() string { return skillFilters{unvetted: v.filters.unvetted}.href() }

// levelHint says what a level means, under its checkbox.
func levelHint(level string) string {
	switch level {
	case domain.LevelRequired:
		return "Every project that uses the library installs these."
	case domain.LevelRecommended:
		return "The library suggests these."
	case domain.LevelDependency:
		return "Install with the skills that use them."
	}
	return "Projects install these when they choose them."
}

// showcaseName is a showcase's name in the Showcase filter.
func showcaseName(show string) string {
	switch show {
	case showImages:
		return "Images"
	case showVideo:
		return "Demo video"
	}
	return "Overview page"
}

// showcaseHint says what a showcase keeps, behind its info toggle.
func showcaseHint(show string) string {
	switch show {
	case showImages:
		return "Skills whose overview page shows slides, screenshots, or other images."
	case showVideo:
		return "Skills with a demo video that walks through them."
	}
	return "Skills with an overview page: what the skill does, why it exists, and how it works."
}
