// Read what a library's latest release publishes of its skills: its stacks, each skill it builds from skills/src/,
// and each skill it curates from another repository, with where each came from, what each uses, and its version
// history.

package domain

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/fabricahq/trailguide/trailguide"
	"github.com/fabricahq/trailguide/trailguide/skillcatalog"
)

// Skill levels, as a library gives them to the skills it publishes.
const (
	LevelRequired    = "required"
	LevelRecommended = "recommended"
	LevelAvailable   = "available"
	LevelDependency  = "dependency"
)

// MaxSkills bounds how many skills, its own and curated, ingestion reads of one library. trailguide's own libraries
// publish tens.
const MaxSkills = 500

// maxSkillSourceFiles bounds the files ingestion lists in skills/src/: every file a library holds, which trailguide
// bounds to 10,000.
const maxSkillSourceFiles = 10_000

// Stack is a set of a library's skills meant to be used together, whose README.md is its page.
type Stack struct {
	// Name is the stack's folder, such as verification, in skills/src/stacks/.
	Name string
	// Title is the README's first heading, or Name when it has none.
	Title string
	// Summary is the line lists show for the stack: its overview page's summary or tagline, or else its README's
	// first paragraph as plain text.
	Summary string
	// HTML is the README rendered, without the heading Title repeats; empty when the stack has no README.
	HTML string
	// Overview is the stack's overview page, or nil.
	Overview *Overview
}

// Skill is one skill a library publishes at its latest release: one it builds from skills/src/, or one it curates
// from another repository, which projects install from there.
type Skill struct {
	// Name is what projects install the skill as: an own skill's folder, or a curated skill's alias, or else the last
	// part of its ID. It's the skill's address on Skillmart.
	Name string
	// ID is the skill's ID in the library: skills/<name> for its own, or source:id for a curated one, such as
	// pstack:skills/correct.
	ID string
	// Stack is the name of the stack the skill belongs to, or empty for a standalone or curated skill.
	Stack string
	// Level is required, recommended, available, or dependency, which installs only with the skills that use it.
	Level string
	// Title is the README's first heading, or the SKILL.md's display name, or Name.
	Title string
	// Description is the SKILL.md's description, which tells agents when to use the skill; empty for a curated
	// skill, whose SKILL.md is in another repository.
	Description string
	// Type is the SKILL.md's trailguide-skill-type, playbook or review, or empty.
	Type string
	// Version is the skill's version at the latest release; empty for a curated skill.
	Version string
	// HTML is the skill's README.md rendered, without the heading Title repeats; empty when it has none.
	HTML string
	// Overview is the skill's overview page, or nil.
	Overview *Overview
	// OpeningHTML is what its Overview tab shows of its README when it has no overview page: its Overview section,
	// or else its opening, rendered; empty when it has no README, or nothing before its first section.
	OpeningHTML string
	// Markdown is the SKILL.md projects install, as skills/dist/ holds it; empty for a curated skill.
	Markdown string
	// MarkdownHTML is Markdown's body rendered, without its frontmatter; empty for a curated skill.
	MarkdownHTML string
	// SourcePath and BuiltPath are the repository paths of the skill's folders in skills/src/ and skills/dist/;
	// empty for a curated skill.
	SourcePath, BuiltPath string
	// Fork is where a forked skill came from; nil for a skill the library wrote.
	Fork *SkillOrigin
	// Upstream is where a curated skill is; nil for the library's own.
	Upstream *SkillOrigin
	// Uses lists the IDs of the skills the SKILL.md says it uses, in the library's terms, in its order: the library's
	// own, skills/<name>, or curated, source:id. Projects install them with it.
	Uses []string
	// Rules lists the IDs of the rules the SKILL.md says it applies, in its order.
	Rules []string
	// History is each version the library's releases published, newest first; empty for a curated skill.
	History []SkillVersion
}

// IsCurated reports whether the library curates the skill from another repository instead of building it.
func (s Skill) IsCurated() bool { return s.Upstream != nil }

// SkillOrigin is a skill in another repository: Source, the name the library's configuration gives the repository,
// Repository, its URL as written, Path, the folder of the repository the source takes, such as pstack, or empty for
// the whole repository, Folder, the skill's folder in the repository, such as pstack/skills/correct, which a source
// that takes the repository's pstack folder calls skills/correct, Ref, the commit or ref the library takes it at, and
// for a fork, Reason, why the library changed it, when its configuration says. Source and Folder don't make the
// skill's ID in the library when the source takes one folder of the repository.
type SkillOrigin struct {
	Source, Repository, Path, Folder, Ref, Reason string
}

// SkillVersion is one version of a skill, as the library release that published it records it.
type SkillVersion struct {
	Version   string
	Release   int
	Change    string
	Summaries []string
}

// skillFrontmatter is what pages show of a SKILL.md's frontmatter.
type skillFrontmatter struct {
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	Metadata    map[string]string `yaml:"metadata"`
}

// readSkills returns the stacks and skills the latest release publishes, which keeps its skills in skills/src/ and
// skills/dist/ when it's in RulesLayout; a release in another layout publishes none Skillmart shows.
func (a *assembly) readSkills() ([]Stack, []Skill, error) {
	latest := a.latest()
	if a.layout(latest) != RulesLayout {
		return nil, nil, nil
	}
	manifestFile := RulesLayout.ManifestFile()
	text, err := a.readContent(latest, trailguide.LibraryFile)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %s: %v", latest.Tag, manifestFile, err)
	}
	library, err := RulesLayout.ParseManifest(text, a.repo.FullName()+"/"+manifestFile)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %v", latest.Tag, err)
	}
	forks, err := skillcatalog.Forks(text)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %s: %v", latest.Tag, manifestFile, err)
	}
	paths, err := latest.Files.List(skillcatalog.SourceFolder+"/", maxSkillSourceFiles)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: list %s/: %v", latest.Tag, skillcatalog.SourceFolder, err)
	}
	if len(paths) > maxSkillSourceFiles {
		return nil, nil, fmt.Errorf("%s: %s/ holds more than %d files, which ingestion won't list", latest.Tag, skillcatalog.SourceFolder, maxSkillSourceFiles)
	}
	stacks, err := a.readStacks(latest, paths)
	if err != nil {
		return nil, nil, err
	}
	var skills []Skill
	for _, name := range ownSkillNames(paths) {
		if len(skills) == MaxSkills {
			return nil, nil, fmt.Errorf("%s: the library publishes more than %d skills, which ingestion won't read", latest.Tag, MaxSkills)
		}
		s, err := a.readOwnSkill(latest, paths, name, library.Skills, forks)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %v", latest.Tag, err)
		}
		skills = append(skills, s)
	}
	for _, id := range curatedIDs(library.Skills, skills) {
		if len(skills) == MaxSkills {
			return nil, nil, fmt.Errorf("%s: the library publishes more than %d skills, which ingestion won't read", latest.Tag, MaxSkills)
		}
		skills = append(skills, curatedSkill(id, library))
	}
	if err := uniqueSkillNames(skills); err != nil {
		return nil, nil, fmt.Errorf("%s: %v", latest.Tag, err)
	}
	// trailguide installs a required skill from skills/dist/ whether or not skills/src/ holds it, and checkout decides
	// what to review by the skills Skillmart records, so a required skill Skillmart couldn't record fails the release.
	for _, id := range library.Skills.Required {
		if !slices.ContainsFunc(skills, func(s Skill) bool { return s.ID == id }) {
			return nil, nil, fmt.Errorf("%s: %s requires the skill %s, which %s/ doesn't hold", latest.Tag, manifestFile, id, skillcatalog.SourceFolder)
		}
	}
	slices.SortFunc(skills, func(x, y Skill) int { return strings.Compare(x.Name, y.Name) })
	return stacks, skills, nil
}

// ownSkillName matches a skill's name as the Agent Skills standard allows it, and so its folder: lowercase letters and
// digits, in words joined by single hyphens, at most 64 characters. Its ID, skills/<name>, goes into the commands
// checkout writes, so nothing else may.
var ownSkillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ownSkillNames returns, sorted, the name of each skill whose SKILL.md is in skills/src/, standalone or in a stack,
// given paths, the files under skills/src/.
func ownSkillNames(paths []string) []string {
	names := map[string]bool{}
	for _, file := range paths {
		rest := strings.TrimPrefix(file, skillcatalog.SourceFolder+"/")
		parts := strings.Split(rest, "/")
		switch {
		case len(parts) == 3 && parts[0] == "skills" && parts[2] == "SKILL.md":
			names[parts[1]] = true
		case len(parts) == 5 && parts[0] == "stacks" && parts[2] == "skills" && parts[4] == "SKILL.md":
			names[parts[3]] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}

// readStacks returns the library's stacks, in name order: each folder in skills/src/stacks/, with its README.md.
func (a *assembly) readStacks(r ReleaseSnapshot, paths []string) ([]Stack, error) {
	prefix := skillcatalog.SourceFolder + "/stacks/"
	names := map[string]bool{}
	for _, file := range paths {
		if name, _, ok := strings.Cut(strings.TrimPrefix(file, prefix), "/"); ok && strings.HasPrefix(file, prefix) {
			names[name] = true
		}
	}
	var stacks []Stack
	for _, name := range slices.Sorted(maps.Keys(names)) {
		readme := prefix + name + "/README.md"
		stack := Stack{Name: name, Title: name}
		text, err := a.readRepositoryFile(r, readme)
		if errors.Is(err, ErrFileMissing) {
			if stack.Overview, err = a.readStackOverview(r, name, stack.Title); err != nil {
				return nil, fmt.Errorf("%s: %v", r.Tag, err)
			}
			stack.Summary = cmp.Or(stack.Overview.ListSummary(), stack.Summary)
			stacks = append(stacks, stack)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %v", r.Tag, readme, err)
		}
		if stack.Title, stack.Summary, stack.HTML, err = a.renderReadme(r, readme, string(text), name); err != nil {
			return nil, fmt.Errorf("%s: %s: %v", r.Tag, readme, err)
		}
		if stack.Overview, err = a.readStackOverview(r, name, stack.Title); err != nil {
			return nil, fmt.Errorf("%s: %v", r.Tag, err)
		}
		stack.Summary = cmp.Or(stack.Overview.ListSummary(), stack.Summary)
		stacks = append(stacks, stack)
	}
	return stacks, nil
}

// readStackOverview reads the overview page of the stack named name, titled title, in release r, or nil when it has
// none.
func (a *assembly) readStackOverview(r ReleaseSnapshot, name, title string) (*Overview, error) {
	return a.readOverview(r, skillcatalog.StackSourcePath(name), title, func(files map[string][]byte) (skillcatalog.Overview, bool, error) {
		return skillcatalog.StackOverview(files, name)
	})
}

// readOwnSkill reads the skill named name that the library builds: its SKILL.md as skills/dist/ holds it, its
// README.md in skills/src/, its level, where a fork came from, and its version history.
func (a *assembly) readOwnSkill(r ReleaseSnapshot, paths []string, name string, levels trailguide.SkillLevels, forks map[string]skillcatalog.Fork) (Skill, error) {
	if !ownSkillName.MatchString(name) || len(name) > 64 {
		return Skill{}, fmt.Errorf("%s/: the skill's folder name %q isn't a skill name: lowercase letters, digits, and single hyphens, at most 64 characters", skillcatalog.SourceFolder, name)
	}
	source, _ := skillcatalog.SkillSourcePath(paths, name)
	id := "skills/" + name
	s := Skill{
		Name: name, ID: id, Stack: source.Stack, Level: levels.Level(id), Title: name,
		SourcePath: source.Path, BuiltPath: skillcatalog.SkillBuiltPath(name),
	}
	skillFile := s.BuiltPath + "/SKILL.md"
	text, err := a.readRepositoryFile(r, skillFile)
	if errors.Is(err, ErrFileMissing) {
		// trailguide library check fails a library whose dist is stale, so this is a release it didn't check.
		return Skill{}, fmt.Errorf("%s is missing, though %s has the skill; run trailguide library build and release again", skillFile, s.SourcePath)
	}
	if err != nil {
		return Skill{}, fmt.Errorf("%s: %v", skillFile, err)
	}
	s.Markdown = string(text)
	front, body, err := parseSkillFrontmatter(s.Markdown, skillFile)
	if err != nil {
		return Skill{}, err
	}
	s.Description = strings.TrimSpace(front.Description)
	s.Type = strings.TrimSpace(front.Metadata["trailguide-skill-type"])
	s.Uses = lines(front.Metadata["trailguide-skills-used"])
	s.Rules = lines(front.Metadata["trailguide-rules-used"])
	if display := strings.TrimSpace(front.Metadata["display-name"]); display != "" {
		s.Title = display
	}
	if _, _, s.MarkdownHTML, err = a.renderReadme(r, skillFile, body, s.Title); err != nil {
		return Skill{}, fmt.Errorf("%s: %v", skillFile, err)
	}
	readme := s.SourcePath + "/README.md"
	if body, err := a.readRepositoryFile(r, readme); err == nil {
		title, _, html, err := a.renderReadme(r, readme, string(body), s.Title)
		if err != nil {
			return Skill{}, fmt.Errorf("%s: %v", readme, err)
		}
		s.Title, s.HTML = title, html
		if opening := readmeOpening(string(body)); opening != "" {
			if _, _, s.OpeningHTML, err = a.renderReadme(r, readme, opening, s.Title); err != nil {
				return Skill{}, fmt.Errorf("%s: %v", readme, err)
			}
			linked := readmeTabLinks(s.OpeningHTML)
			if err := a.budget.spend(int64(len(linked) - len(s.OpeningHTML))); err != nil {
				return Skill{}, fmt.Errorf("%s: %v", readme, err)
			}
			s.OpeningHTML = linked
		}
	} else if !errors.Is(err, ErrFileMissing) {
		return Skill{}, fmt.Errorf("%s: %v", readme, err)
	}
	if s.Overview, err = a.readOverview(r, s.SourcePath, s.Title, func(files map[string][]byte) (skillcatalog.Overview, bool, error) {
		return skillcatalog.SkillOverview(files, skillcatalog.Source{Path: s.SourcePath, Stack: s.Stack})
	}); err != nil {
		return Skill{}, err
	}
	if fork, ok := forks[name]; ok {
		s.Fork = &SkillOrigin{
			Source: fork.Source, Repository: fork.Repository, Path: fork.Path, Folder: path.Join(fork.Path, fork.ID), Ref: fork.BasedOn,
			Reason: fork.Reason,
		}
	}
	s.History = a.skillHistory(id)
	if len(s.History) > 0 {
		s.Version = s.History[0].Version
	}
	return s, nil
}

// curatedIDs returns, sorted, the IDs of the skills the library curates: those its levels name, and those its own
// skills use, which a library installs with them whether or not a level names them.
func curatedIDs(levels trailguide.SkillLevels, own []Skill) []string {
	ids := map[string]bool{}
	for _, id := range levels.Curated() {
		ids[id] = true
	}
	for _, s := range own {
		for _, id := range s.Uses {
			if strings.Contains(id, ":") {
				ids[id] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(ids))
}

// curatedSkill returns the skill with ID id, source:id, that library curates from one of its sources.
func curatedSkill(id string, library *trailguide.Library) Skill {
	source, upstreamID, _ := strings.Cut(id, ":")
	name := library.Skills.Aliases[id]
	if name == "" {
		name = path.Base(upstreamID)
	}
	origin := library.Curated[source]
	level := library.Skills.Level(id)
	if level == LevelAvailable {
		// A curated skill no level names reaches projects only with the skills that use it.
		level = LevelDependency
	}
	return Skill{
		Name: name, ID: id, Level: level, Title: name,
		Upstream: &SkillOrigin{
			Source: source, Repository: origin.Repository, Path: origin.Path, Folder: path.Join(origin.Path, upstreamID), Ref: origin.Ref,
		},
	}
}

// uniqueSkillNames fails when two skills install under one name, which trailguide library check refuses.
func uniqueSkillNames(skills []Skill) error {
	seen := map[string]string{}
	for _, s := range skills {
		if other, taken := seen[s.Name]; taken {
			return fmt.Errorf("the skills %s and %s both install as %s; give one an alias", other, s.ID, s.Name)
		}
		seen[s.Name] = s.ID
	}
	return nil
}

// skillHistory returns each version of the skill with ID id that the releases published, newest first.
func (a *assembly) skillHistory(id string) []SkillVersion {
	var history []SkillVersion
	for _, r := range a.releases {
		skills := r.Record.Skills
		if skills == nil {
			continue
		}
		change, changed := skills.Changes[id]
		version, current := skills.Versions[id]
		if !changed || !current {
			continue
		}
		history = append(history, SkillVersion{
			Version: version.String(), Release: r.Number, Change: string(change.Change), Summaries: change.Summaries,
		})
	}
	slices.Reverse(history)
	return history
}

// readRepositoryFile reads the file at repository path file in release r, spending its size from the budget.
func (a *assembly) readRepositoryFile(r ReleaseSnapshot, file string) ([]byte, error) {
	opened, err := a.openFile(r, file)
	if err != nil {
		return nil, err
	}
	if err := a.budget.spend(opened.Size()); err != nil {
		return nil, err
	}
	return opened.Read()
}

// renderReadme renders a skill's or stack's README.md, or a SKILL.md's body, the file at repository path file in
// release r, and returns its first heading as its title, or fallback when it has none, its first paragraph as plain
// text, and its HTML without that heading. Its links and images lead to GitHub at r.
func (a *assembly) renderReadme(r ReleaseSnapshot, file, text, fallback string) (title, summary, html string, err error) {
	title, summary = readmeTitle(text), readmeSummary(text)
	if title == "" {
		title = fallback
	}
	source := MarkdownSource{
		Repository: LibraryPlaceholder, File: file, Title: title,
		Tag: r.Tag, LatestTag: r.Tag, Layout: RulesLayout, LatestLayout: RulesLayout,
	}
	html, err = a.render(text, source)
	return title, summary, html, err
}

// parseSkillFrontmatter returns what pages show of the frontmatter of text, a SKILL.md at file, and its Markdown body.
func parseSkillFrontmatter(text, file string) (skillFrontmatter, string, error) {
	document, err := trailguide.SplitDocument(text, file)
	if err != nil {
		return skillFrontmatter{}, "", err
	}
	var front skillFrontmatter
	if err := yaml.Unmarshal([]byte(document.Frontmatter), &front); err != nil {
		return skillFrontmatter{}, "", fmt.Errorf("%s: the frontmatter isn't YAML that names the skill: %v", file, err)
	}
	return front, document.Body, nil
}

// FrontmatterField is one field of a SKILL.md's frontmatter, as it's written: its key and its value as text.
type FrontmatterField struct{ Key, Value string }

// SkillFrontmatterFields returns the fields of text's frontmatter, a SKILL.md, in the order it writes them, with the
// fields under metadata listed as fields of their own, or none when text has no frontmatter Skillmart can read. A
// value that isn't text, such as a list, is shown as the YAML it's written in.
func SkillFrontmatterFields(text string) []FrontmatterField {
	document, err := trailguide.SplitDocument(text, "SKILL.md")
	if err != nil {
		return nil
	}
	var root yaml.Node
	if yaml.Unmarshal([]byte(document.Frontmatter), &root) != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	var fields []FrontmatterField
	var add func(m *yaml.Node, nested bool)
	add = func(m *yaml.Node, nested bool) {
		for i := 0; i+1 < len(m.Content); i += 2 {
			key, value := m.Content[i], m.Content[i+1]
			if !nested && key.Value == "metadata" && value.Kind == yaml.MappingNode {
				add(value, true)
				continue
			}
			text := value.Value
			if value.Kind != yaml.ScalarNode {
				out, err := yaml.Marshal(value)
				if err != nil {
					continue
				}
				text = string(out)
			}
			fields = append(fields, FrontmatterField{Key: key.Value, Value: strings.TrimSpace(text)})
		}
	}
	add(root.Content[0], false)
	return fields
}

// lines returns the non-blank lines of text, trimmed, such as a SKILL.md metadata field that lists one ID a line.
func lines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// readmeTitle returns the text of a README's first level-one heading, or empty when it opens with none.
func readmeTitle(text string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "<!--") {
			continue
		}
		if heading, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(heading)
		}
		return ""
	}
	return ""
}

// readmeSummary returns a README's first paragraph after its heading, joined into one line, without Markdown's
// emphasis and code marks; empty when it has none.
func readmeSummary(text string) string {
	var paragraph []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#") || strings.HasPrefix(line, "<!--") || strings.HasPrefix(line, "!["):
			if len(paragraph) > 0 {
				return plainText(strings.Join(paragraph, " "))
			}
		case line == "":
			if len(paragraph) > 0 {
				return plainText(strings.Join(paragraph, " "))
			}
		default:
			paragraph = append(paragraph, line)
		}
	}
	return plainText(strings.Join(paragraph, " "))
}

// plainText removes Markdown's code, emphasis, and link marks from a line, keeping a link's text.
func plainText(line string) string {
	var out strings.Builder
	for i := 0; i < len(line); i++ {
		switch c := line[i]; c {
		case '`', '*':
		case '[':
		case ']':
			if i+1 < len(line) && line[i+1] == '(' {
				if end := strings.IndexByte(line[i:], ')'); end > 0 {
					i += end
				}
			}
		default:
			out.WriteByte(c)
		}
	}
	return out.String()
}

// SkillCartKey returns the cart's key for the skill named name in the library fullName, as owner/name:
// skill::owner/name::name.
func SkillCartKey(fullName, name string) string {
	return skillKeyPrefix + fullName + "::" + name
}
