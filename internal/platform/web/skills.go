// The skill pages: the skills across libraries, a library's Skills tab, a stack's page, and a skill's page, with the
// command that installs a skill and the cart control that adds it.

package web

import (
	"cmp"
	"github.com/a-h/templ"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
)

const (
	// skillsHref lists the skills across libraries, and stacksHref their stacks.
	skillsHref = "/skills"
	stacksHref = "/stacks"
	// stacksTab is a library's Stacks tab, its page's first tab when it publishes stacks, and skillsTab its Skills tab,
	// its page's first when it publishes skills but no stacks.
	stacksTab libraryTab = "stacks"
	skillsTab libraryTab = "skills"
	// skillPattern and stackPattern are the routes of a skill's and a stack's page. A group's ID starts with techs or
	// practices, so neither takes a library group's or a rule's page.
	skillPattern = "GET /{owner}/{repo}/skills/{skill}"
	stackPattern = "GET /{owner}/{repo}/stacks/{stack}"
	// skillDocs explains skills and how trailguide installs them.
	skillDocs = trailGuideURL + "/concepts/skill/"
)

// skillHref is the path of the page of the skill named name in the library whose page is library.
func skillHref(library, name string) string { return library + "/skills/" + url.PathEscape(name) }

// stackHref is the path of the page of the stack named name in the library whose page is library.
func stackHref(library, name string) string { return library + "/stacks/" + url.PathEscape(name) }

// skillView is a skill as its page, and its row in a list, shows it.
type skillView struct {
	library                     libraryView
	name, id, title, href       string
	description, level, version string
	// stack is the skill's stack, or nil for a standalone or curated skill.
	stack *stackRef
	// fork is the skill a forked skill came from, and upstream where a curated skill is; nil otherwise.
	fork, upstream *originView
	// html is the README rendered, markdown the SKILL.md projects install, and markdownHTML its body rendered.
	html, markdown, markdownHTML string
	// overview is the skill's overview page, or nil, and openingHTML what its Overview tab shows of its README when it
	// has none.
	overview    *overviewView
	openingHTML string
	// overviewSummary is the overview page's summary, or empty.
	overviewSummary string
	// sourceURL and builtURL are the skill's folders on GitHub at the latest release; empty for a curated skill.
	sourceURL, builtURL string
	// commands install the skill, with the skills it uses, and cartKey is its key in the cart.
	commands, cartKey string
	// prompt is what a visitor gives their agent to install the skill.
	prompt       string
	uses, usedBy []skillLink
	rules        []skillRuleLink
	history      []skillVersionView
}

// readURL is where a visitor reads the skill on GitHub: its source folder, or the upstream skill a curated skill is.
func (s skillView) readURL() string {
	if s.sourceURL == "" && s.upstream != nil {
		return s.upstream.url
	}
	return s.sourceURL
}

// listLine is what lists say of the skill: its overview page's summary or tagline, or else its description.
func (s skillView) listLine() string {
	if s.overview != nil {
		return cmp.Or(s.overviewSummary, s.overview.tagline)
	}
	return s.description
}

// isCurated reports whether the library curates the skill from another repository.
func (s skillView) isCurated() bool { return s.upstream != nil }

// summary is the skill's description for search results, cut to maxSummary.
func (s skillView) summary() string {
	text := s.description
	if text == "" {
		text = s.title + ", a skill in " + s.library.fullName() + " on Skillmart."
	}
	if len(text) > maxSummary {
		text = strings.TrimSpace(text[:maxSummary-1]) + "…"
	}
	return text
}

// stackRef is a skill's stack: its title, its page, and its Skills tab.
type stackRef struct{ name, title, href, skillsHref string }

// originView is a skill in another repository: the source the library names it by, its folder in the repository, its repository on
// GitHub, the commit or ref the library takes it at, shortened when it's a commit, where to see it, and for a fork,
// why the library changed it.
type originView struct {
	source, folder, repository, ref, url, reason string
	// commit is whether ref names a commit, which doesn't move, rather than a branch or tag.
	commit bool
}

// skillLink is another skill a skill page names: one it uses, or one that uses it. href is its page on Skillmart, and
// curated marks one the library curates from another repository.
type skillLink struct {
	title, name, href string
	curated           bool
}

// skillRuleLink is a rule a skill applies: its ID, its title, empty when the library has no such current rule, and
// its page, empty then too.
type skillRuleLink struct{ id, title, href string }

// skillVersionView is one version of a skill, newest first, with the release that published it.
type skillVersionView struct {
	version, change, tag, tagHref string
	summaries                     []string
}

// stackView is a stack's page and its card: the stack, its README, its skills, and the skills outside it that they use.
type stackView struct {
	library           libraryView
	name, title, href string
	summary, html     string
	// overview is the stack's overview page, or nil.
	overview *overviewView
	skills   []skillView
	// uses are the skills outside the stack that install with its skills, each once: the ones its skills use, and the
	// ones those use in turn. The library's own come first, then the ones it curates, then IDs it publishes no skill
	// for, each in the order the skills name them.
	uses                []skillLink
	cartKeys            []string
	sourceURL, commands string
	// prompt is what a visitor gives their agent to install the stack's skills.
	prompt string
}

// librarySkillsView is a library's Skills tab: its stacks, its own skills outside them, and the skills it curates.
type librarySkillsView struct {
	library    libraryView
	stacks     []stackView
	standalone []skillView
	curated    []skillView
}

// newLibrarySkillsView describes the skills page shows of lib.
func newLibrarySkillsView(lib libraryView, page views.LibrarySkills) librarySkillsView {
	v := librarySkillsView{library: lib}
	for _, st := range page.Stacks {
		v.stacks = append(v.stacks, newStackView(lib, page, st))
	}
	for _, s := range page.Standalone() {
		v.standalone = append(v.standalone, newSkillView(lib, page, s))
	}
	for _, s := range page.Curated() {
		v.curated = append(v.curated, newSkillView(lib, page, s))
	}
	return v
}

// newStackView describes the stack st of the library page shows.
func newStackView(lib libraryView, page views.LibrarySkills, st domain.Stack) stackView {
	v := stackView{
		library: lib, name: st.Name, title: st.Title, href: stackHref(lib.href, st.Name), summary: st.Summary, html: domain.LinksForLibrary(st.HTML, lib.fullName()),
		sourceURL: domain.TreeURL(lib.fullName(), lib.latestTag) + "/skills/src/stacks/" + domain.EscapePath(st.Name),
		overview:  newOverviewView(lib.fullName(), st.Overview),
	}
	if st.Overview != nil {
		v.summary = st.Overview.ListSummary()
	}
	var ids []string
	members := page.StackSkills(st.Name)
	for _, s := range members {
		skill := newSkillView(lib, page, s)
		v.skills = append(v.skills, skill)
		v.cartKeys = append(v.cartKeys, skill.cartKey)
		ids = append(ids, s.ID)
	}
	v.uses = stackUses(lib, page, members)
	v.prompt, v.commands = skillsInstall(lib, ids)
	return v
}

// stackUses returns the skills outside members that install with them: the ones they use, and the ones those use in
// turn, each once, ordered as stackView.uses says.
func stackUses(lib libraryView, page views.LibrarySkills, members []domain.Skill) []skillLink {
	seen := map[string]bool{}
	for _, s := range members {
		seen[s.ID] = true
	}
	var uses []skillLink
	var visit func(ids []string)
	visit = func(ids []string) {
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			uses = append(uses, newSkillLink(lib, page, id))
			if s, ok := page.SkillByID(id); ok {
				visit(s.Uses)
			}
		}
	}
	for _, s := range members {
		visit(s.Uses)
	}
	rank := func(l skillLink) int {
		switch {
		case l.href == "":
			return 2
		case l.curated:
			return 1
		}
		return 0
	}
	slices.SortStableFunc(uses, func(a, b skillLink) int { return cmp.Compare(rank(a), rank(b)) })
	return uses
}

// newSkillView describes the skill s of the library page shows.
func newSkillView(lib libraryView, page views.LibrarySkills, s domain.Skill) skillView {
	v := skillView{
		library: lib, name: s.Name, id: s.ID, title: s.Title, href: skillHref(lib.href, s.Name),
		description: s.Description, level: s.Level, version: s.Version, html: domain.LinksForLibrary(s.HTML, lib.fullName()), markdown: s.Markdown,
		markdownHTML: domain.LinksForLibrary(s.MarkdownHTML, lib.fullName()),
		cartKey:      domain.SkillCartKey(lib.fullName(), s.Name),
		overview:     newOverviewView(lib.fullName(), s.Overview), openingHTML: domain.LinksForLibrary(s.OpeningHTML, lib.fullName()),
		overviewSummary: summaryOf(s.Overview),
	}
	v.prompt, v.commands = skillsInstall(lib, []string{s.ID})
	if s.Stack != "" {
		title := s.Stack
		if st, ok := page.Stack(s.Stack); ok {
			title = st.Title
		}
		v.stack = &stackRef{name: s.Stack, title: title, href: stackHref(lib.href, s.Stack)}
		v.stack.skillsHref = v.stack.href
		if st, ok := page.Stack(s.Stack); ok && (st.HTML != "" || st.Overview != nil) {
			v.stack.skillsHref = stackSkillsHref(v.stack.href, true)
		}
	}
	if s.SourcePath != "" {
		tree := domain.TreeURL(lib.fullName(), lib.latestTag) + "/"
		v.sourceURL, v.builtURL = tree+domain.EscapePath(s.SourcePath), tree+domain.EscapePath(s.BuiltPath)
	}
	if s.Fork != nil {
		v.fork = newOriginView(*s.Fork)
	}
	if s.Upstream != nil {
		v.upstream = newOriginView(*s.Upstream)
	}
	for _, id := range s.Uses {
		v.uses = append(v.uses, newSkillLink(lib, page, id))
	}
	for _, user := range page.UsedBy(s.ID) {
		v.usedBy = append(v.usedBy, newSkillLink(lib, page, user.ID))
	}
	for _, id := range s.Rules {
		link := skillRuleLink{id: id}
		if title, ok := page.RuleTitles[id]; ok {
			link.title, link.href = title, ruleHref(lib.href, id)
		}
		v.rules = append(v.rules, link)
	}
	for _, h := range s.History {
		tag := domain.ReleaseTag(h.Release)
		v.history = append(v.history, skillVersionView{
			version: h.Version, change: h.Change, tag: tag, tagHref: releaseHref(lib, h.Release), summaries: h.Summaries,
		})
	}
	return v
}

// newSkillLink describes the skill with ID id, which a skill of the library page shows uses or is used by: the
// library's own or curated skill when it publishes one with that ID, or else the ID alone.
func newSkillLink(lib libraryView, page views.LibrarySkills, id string) skillLink {
	s, ok := page.SkillByID(id)
	if !ok {
		return skillLink{title: id, name: id}
	}
	return skillLink{title: cmp.Or(s.Title, s.Name), name: s.Name, href: skillHref(lib.href, s.Name), curated: s.IsCurated()}
}

// newOriginView describes the skill in another repository that o names.
func newOriginView(o domain.SkillOrigin) *originView {
	v := &originView{source: o.Source, folder: o.Folder, repository: o.Repository, ref: shortRef(o.Ref), commit: isCommit(o.Ref), reason: o.Reason}
	if repo, ok := gitHubRepository(o.Repository); ok {
		ref := cmp.Or(o.Ref, "HEAD")
		v.url = domain.RepositoryURL(repo) + "/tree/" + domain.EscapePath(ref) + "/" + domain.EscapePath(o.Folder)
	}
	return v
}

// repositoryName returns the origin's repository as owner/name on GitHub, or as written.
func (o originView) repositoryName() string {
	if repo, ok := gitHubRepository(o.repository); ok {
		return repo
	}
	return o.repository
}

// gitHubRepository returns the owner/name of a repository URL on GitHub, such as https://github.com/cursor/plugins.git,
// or by SSH, such as git@github.com:cursor/plugins.git, or false for one elsewhere.
func gitHubRepository(repository string) (string, bool) {
	var rest string
	ok := false
	for _, prefix := range []string{"https://github.com/", "git@github.com:", "ssh://git@github.com/"} {
		if rest, ok = strings.CutPrefix(repository, prefix); ok {
			break
		}
	}
	if !ok {
		return "", false
	}
	rest = strings.TrimSuffix(strings.TrimSuffix(rest, "/"), ".git")
	if owner, name, ok := strings.Cut(rest, "/"); ok && owner != "" && name != "" && !strings.Contains(name, "/") {
		return rest, true
	}
	return "", false
}

// shortRef returns a commit ID shortened to 12 characters, as trailguide prints it, or another ref as it is.
func shortRef(ref string) string {
	if isCommit(ref) {
		return ref[:12]
	}
	return ref
}

// isCommit reports whether ref names a commit, by its full hash, rather than a branch or tag that can move.
func isCommit(ref string) bool { return len(ref) == 40 && strings.Trim(ref, "0123456789abcdef") == "" }

// skillCardView is a skill in the list across libraries.
type skillCardView struct {
	title, name, href, description, level string
	curatedFrom                           string
	// fork is where a forked skill came from, or nil.
	fork *originView
	// library is the skill's library as owner/repo, and libraryHref its page.
	library, libraryHref string
	// stack is the title of the stack the skill is in, if any.
	stack string
	// unvetted marks a skill of a library Skillmart hasn't vetted, whose link search engines aren't asked to follow.
	unvetted bool
	// video marks a skill with a demo video, and poster is where the video's poster is served.
	video  bool
	poster string
}

func boolOrder(b bool) int {
	if b {
		return 1
	}
	return 0
}

// skills lists the skills of the vetted libraries, and of listed ones too when the address asks, filtered by library
// and level.
func (s *server) skills(w http.ResponseWriter, r *http.Request) {
	choices := domain.ParseListChoices(domain.LibraryListPage, r.URL.Query())
	filters := parseSkillFilters(r.URL.Query(), choices.Unvetted)
	if own := filters.href(); !spelledAs(r, own) {
		redirect(w, r, own)
		return
	}
	cards, err := s.catalog.AllSkills(r.Context(), choices.Unvetted)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, skillsPage(s.pageChrome(skillsHref), newSkillsListView(cards, filters)))
}

// stacks lists the stacks of the vetted libraries, and of listed ones too when the address asks.
func (s *server) stacks(w http.ResponseWriter, r *http.Request) {
	choices, ok := s.listChoices(w, r, domain.LibraryListPage, stacksHref)
	if !ok {
		return
	}
	cards, err := s.catalog.AllSkills(r.Context(), choices.Unvetted)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, stacksPage(s.pageChrome(stacksHref), allStacks(cards), choices.Unvetted))
}

// librarySkills shows a library's Skills tab, and reports false when it publishes no skills, so its page shows its
// groups instead.
func (s *server) librarySkills(w http.ResponseWriter, r *http.Request, owner, name string, tab libraryTab) bool {
	page, err := s.catalog.LibrarySkills(r.Context(), owner, name)
	if !s.found(w, r, page.Library, "", err) {
		return true
	}
	if tab == "" {
		switch {
		case len(page.Stacks) > 0:
			tab = stacksTab
		case len(page.Skills) > 0:
			tab = skillsTab
		default:
			return false
		}
	}
	view := newLibraryView(page.Library)
	s.render(w, r, http.StatusOK, librarySkillsPage(s.pageChrome(view.href), newLibrarySkillsView(view, page), tab))
	return true
}

// skill shows a skill's page: its README, or its SKILL.md or versions when the tab parameter names them.
func (s *server) skill(w http.ResponseWriter, r *http.Request) {
	page, ok := s.skillsOf(w, r)
	if !ok {
		return
	}
	found, ok := page.Skill(r.PathValue("skill"))
	if !ok {
		s.notFound(w, r)
		return
	}
	lib := newLibraryView(page.Library)
	if found.Name != r.PathValue("skill") {
		redirect(w, r, withQuery(skillHref(lib.href, found.Name), r))
		return
	}
	v := newSkillView(lib, page, found)
	tab := skillTab(r.URL.Query().Get("tab"))
	if tab != skillFileTab && tab != skillVersionsTab && (tab != skillReadmeTab || v.html == "") {
		tab = skillOverviewTab
	}
	s.render(w, r, http.StatusOK, skillPage(s.pageChrome(lib.href), v, tab))
}

// stackTab names a tab of a stack's page.
type stackTab string

const (
	// stackOverviewTab is a stack's overview page, its page's first tab when it has one; stackReadmeTab its README,
	// its first tab when it has a README and no overview page; and stackSkillsTab its skills, its first tab when it
	// has neither.
	stackOverviewTab stackTab = "overview"
	stackReadmeTab   stackTab = "readme"
	stackSkillsTab   stackTab = "skills"
)

// stack shows a stack's page: its README, or its skills when the tab parameter names them or it has no README.
func (s *server) stack(w http.ResponseWriter, r *http.Request) {
	page, ok := s.skillsOf(w, r)
	if !ok {
		return
	}
	found, ok := page.Stack(r.PathValue("stack"))
	if !ok {
		s.notFound(w, r)
		return
	}
	lib := newLibraryView(page.Library)
	if found.Name != r.PathValue("stack") {
		redirect(w, r, withQuery(stackHref(lib.href, found.Name), r))
		return
	}
	v := newStackView(lib, page, found)
	s.render(w, r, http.StatusOK, stackPage(s.pageChrome(lib.href), v, v.tab(r.URL.Query().Get("tab"))))
}

// skillsOf reads the skills of the library a skill's or stack's page is in, redirecting to the page at the library's
// spelling, or answering that it's missing, and reports false when it answered.
func (s *server) skillsOf(w http.ResponseWriter, r *http.Request) (views.LibrarySkills, bool) {
	page, err := s.catalog.LibrarySkills(r.Context(), r.PathValue("owner"), r.PathValue("repo"))
	if err != nil {
		s.found(w, r, page.Library, "", err)
		return views.LibrarySkills{}, false
	}
	if page.Library.Owner != r.PathValue("owner") || page.Library.Name != r.PathValue("repo") {
		rest := strings.TrimPrefix(r.URL.EscapedPath(), "/"+url.PathEscape(r.PathValue("owner"))+"/"+url.PathEscape(r.PathValue("repo")))
		redirect(w, r, withQuery(libraryHref(page.Library.Owner, page.Library.Name)+rest, r))
		return views.LibrarySkills{}, false
	}
	return page, true
}

// skillTab names a tab of a skill's page.
type skillTab string

const (
	// skillOverviewTab is a skill's page itself: its overview page, or else the opening of its README.
	skillOverviewTab skillTab = ""
	skillReadmeTab   skillTab = "readme"
	skillFileTab     skillTab = "skill"
	skillVersionsTab skillTab = "versions"
)

// skillTabs returns the tabs of an own skill's page, with the one current names on: Overview, README when it has one,
// SKILL.md, and Versions.
func skillTabs(v skillView, current skillTab) []tab {
	tabs := []tab{{name: "Overview", href: v.href, count: -1, on: current == skillOverviewTab}}
	if v.html != "" {
		tabs = append(tabs, tab{name: "README", href: v.href + "?tab=readme", count: -1, on: current == skillReadmeTab})
	}
	return append(tabs,
		tab{name: "SKILL.md", href: v.href + "?tab=skill", count: -1, on: current == skillFileTab},
		tab{name: "Versions", href: v.href + "?tab=versions", count: len(v.history), on: current == skillVersionsTab},
	)
}

// curatedSource returns the source a curated skill is in, or empty.
func curatedSource(s skillView) string {
	if s.upstream == nil {
		return ""
	}
	return s.upstream.source
}

// pathBase returns the last part of a slash-separated ID or folder.
func pathBase(id string) string { return id[strings.LastIndex(id, "/")+1:] }

// maxFeaturedSkills is how many skills the home page features.
const maxFeaturedSkills = 8

// featuredSkill is a skill the home page features: its title, description, library, stack, and page.
type featuredSkill struct {
	title, description, href, library, stack string
	// owner and avatar are the library's owner and the owner's avatar, which the card's footer shows.
	owner, avatar string
	// unvetted marks a skill of a library Skillmart hasn't vetted, which search shows when the visitor asks.
	unvetted bool
}

// maxFeaturedStacks is how many stacks the home page features.
const maxFeaturedStacks = 6

// featuredStack is a stack as the home page features it: its title, summary, library, page, and its skills' titles.
type featuredStack struct {
	title, summary, href, library string
	// owner and avatar are the library's owner and the owner's avatar, which the card's footer shows.
	owner, avatar string
	skills        []string
	// unvetted marks a stack of a library Skillmart hasn't vetted, which search shows when the visitor asks.
	unvetted bool
}

// featuredStacks returns the stacks of cards' skills, in the cards' order, at most maxFeaturedStacks, and the own skills
// in no stack, which the home page lists after them.
func featuredStacks(cards []views.SkillCard) ([]featuredStack, []featuredSkill) {
	stacks := allStacks(cards)
	var standalone []views.SkillCard
	for _, c := range cards {
		if !c.Skill.IsCurated() && c.Skill.Stack == "" {
			standalone = append(standalone, c)
		}
	}
	return stacks[:min(len(stacks), maxFeaturedStacks)], featuredSkills(standalone)
}

// allStacks returns the stacks of cards' skills, in the cards' order, each marked unvetted when its library is.
func allStacks(cards []views.SkillCard) []featuredStack {
	var stacks []featuredStack
	at := map[string]int{}
	for _, c := range cards {
		if c.Skill.IsCurated() || c.Skill.Stack == "" {
			continue
		}
		lib := libraryHref(c.Library.Owner, c.Library.Name)
		key := lib + "/" + c.Skill.Stack
		i, ok := at[key]
		if !ok {
			i, at[key] = len(stacks), len(stacks)
			stacks = append(stacks, featuredStack{
				title: cmp.Or(c.StackTitle, c.Skill.Stack), summary: c.StackSummary, library: c.Library.Name,
				href: stackHref(lib, c.Skill.Stack), owner: c.Library.Owner, avatar: c.Library.OwnerAvatarURL,
				unvetted: !c.Vetted,
			})
		}
		stacks[i].skills = append(stacks[i].skills, c.Skill.Title)
	}
	return stacks
}

// featuredSkills returns the skills the home page features, from cards: the libraries' own skills, the ones they
// require or recommend first, at most maxFeaturedSkills.
func featuredSkills(cards []views.SkillCard) []featuredSkill {
	own := slices.DeleteFunc(slices.Clone(cards), func(c views.SkillCard) bool { return c.Skill.IsCurated() })
	slices.SortStableFunc(own, func(x, y views.SkillCard) int {
		return boolOrder(x.Skill.Level == domain.LevelAvailable) - boolOrder(y.Skill.Level == domain.LevelAvailable)
	})
	var featured []featuredSkill
	for _, c := range own[:min(len(own), maxFeaturedSkills)] {
		featured = append(featured, featuredSkill{
			title: c.Skill.Title, description: cmp.Or(c.Skill.Overview.ListSummary(), c.Skill.Description), library: c.Library.Name, stack: c.StackTitle,
			href: skillHref(libraryHref(c.Library.Owner, c.Library.Name), c.Skill.Name), owner: c.Library.Owner,
			avatar: c.Library.OwnerAvatarURL,
		})
	}
	return featured
}

// skillLevelsFAQ is the id of the FAQ question that explains a skill's level, which a level's note leads to.
const skillLevelsFAQ = "skill-levels"

// levelName is a level's badge text.
func levelName(level string) string {
	switch level {
	case domain.LevelRequired:
		return "Required"
	case domain.LevelRecommended:
		return "Recommended"
	case domain.LevelDependency:
		return "Dependency"
	}
	return "Available"
}

// curatedTitle says what a curated skill's "From source" badge means: library, as owner/repo, installs the skill from
// source's repository instead of keeping a copy of its own.
// forkTitle says, as briefly as it can, that library created its own copy of a skill from o's source. The skill's page
// says more, in its Forked from panel.
func forkTitle(o originView, library string) string { return library + forkAfter(o.source) }

// ariaHiddenIf hides an element from screen readers when hidden, which says what it shows elsewhere.
func ariaHiddenIf(hidden bool) templ.Attributes {
	if hidden {
		return templ.Attributes{"aria-hidden": "true"}
	}
	return nil
}

// forkAfter is what follows the library's name in forkTitle.
func forkAfter(source string) string {
	return " created its own copy of this skill from " + source + "."
}

func curatedTitle(source, library string) string {
	return curatedBefore(source) + library + curatedAfter(source)
}

// curatedBefore and curatedAfter are what come before and after the library's name in curatedTitle.
func curatedBefore(source string) string { return "This skill comes from " + source + ". " }

func curatedAfter(source string) string {
	return " doesn't keep its own copy; projects install it straight from " + source + "'s repository."
}

// levelStyle is a level's badge style: solid for required, tinted for recommended, outlined otherwise.
func levelStyle(level string) string {
	switch level {
	case domain.LevelRequired:
		return "rounded-full bg-ink px-2 text-[11px] leading-[18px] font-semibold text-paper"
	case domain.LevelRecommended:
		return "rounded-full bg-ok-surface px-2 text-[11px] leading-[18px] font-semibold text-ok"
	}
	return "rounded-full border border-border px-2 text-[11px] leading-[16px] text-muted"
}

// levelTitle says what a level means, naming the library that sets it.
func levelTitle(level, library string) string {
	before, after := levelSentence(level)
	if before == "" && after == "" {
		return "Available: install it when you want it."
	}
	return before + library + after
}

// levelSentence returns what levelTitle says before and after the library's full name, owner/repo, so a note can
// link the name, or empty strings for an available skill.
func levelSentence(level string) (before, after string) {
	switch level {
	case domain.LevelRequired:
		return "", " requires this skill: every project that adds its skills and rules installs it."
	case domain.LevelRecommended:
		return "", " recommends installing this skill when you add its skills and rules."
	case domain.LevelDependency:
		return "Installs with the skills in ", " that use it."
	}
	return "", ""
}

// hasReadme reports whether the stack has a README, and so a README tab.
func (v stackView) hasReadme() bool { return v.html != "" }

// hasPage reports whether the stack has an overview page or a README, a tab its page opens on before its skills.
func (v stackView) hasPage() bool { return v.overview != nil || v.hasReadme() }

// tab returns the tab of the stack's page that the tab parameter asks for, when the stack has it, or else its first
// tab: its overview page, its README, or its skills.
func (v stackView) tab(param string) stackTab {
	switch {
	case param == string(stackSkillsTab) || !v.hasPage():
		return stackSkillsTab
	case param == string(stackReadmeTab) && v.hasReadme(), v.overview == nil:
		return stackReadmeTab
	}
	return stackOverviewTab
}

// readmeHref is the stack's README tab: its page itself when it has no overview page.
func (v stackView) readmeHref() string {
	if v.overview == nil {
		return v.href
	}
	return v.href + "?tab=" + string(stackReadmeTab)
}

// skillsHref is the stack's Skills tab: its page itself when it has no overview page or README.
func (v stackView) skillsHref() string { return stackSkillsHref(v.href, v.hasPage()) }

// stackSkillsHref is the Skills tab of the stack whose page is href: the page itself when it has no README.
func stackSkillsHref(href string, hasReadme bool) string {
	if !hasReadme {
		return href
	}
	return href + "?tab=" + string(stackSkillsTab)
}

// stackTabs returns the tabs of a stack's page, with the one current names on: its README, when it has one, and its
// skills.
func stackTabs(v stackView, current stackTab) []tab {
	var tabs []tab
	if v.overview != nil {
		tabs = append(tabs, tab{name: "Overview", href: v.href, count: -1, on: current == stackOverviewTab})
	}
	if v.hasReadme() {
		tabs = append(tabs, tab{name: "README", href: v.readmeHref(), count: -1, on: current == stackReadmeTab})
	}
	return append(tabs, tab{name: "Skills", href: v.skillsHref(), count: len(v.skills), on: current == stackSkillsTab})
}

// levelBefore and levelAfter are what a level's note says before and after the library's linked name.
func levelBefore(level string) string { before, _ := levelSentence(level); return before }

func levelAfter(level string) string { _, after := levelSentence(level); return after }

// summaryOf returns o's summary, or empty when o is nil or has none.
func summaryOf(o *domain.Overview) string {
	if o == nil {
		return ""
	}
	return o.Summary
}
