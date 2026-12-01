// What the skill pages read: a library's stacks and skills, and the skills across libraries.

package views

import (
	"slices"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
)

// LibrarySkills is a library with the stacks and skills its latest release publishes, each in name order, and the
// titles of its current rules by ID, which skill pages name the rules a skill applies by.
type LibrarySkills struct {
	Library    Library
	Stacks     []domain.Stack
	Skills     []domain.Skill
	RuleTitles map[string]string
}

// Skill returns the skill named name, matched without regard to case, or false.
func (l LibrarySkills) Skill(name string) (domain.Skill, bool) {
	for _, s := range l.Skills {
		if equalFold(s.Name, name) {
			return s, true
		}
	}
	return domain.Skill{}, false
}

// SkillByID returns the skill whose ID in the library is id, or false.
func (l LibrarySkills) SkillByID(id string) (domain.Skill, bool) {
	for _, s := range l.Skills {
		if s.ID == id {
			return s, true
		}
	}
	return domain.Skill{}, false
}

// Stack returns the stack named name, matched without regard to case, or false.
func (l LibrarySkills) Stack(name string) (domain.Stack, bool) {
	for _, s := range l.Stacks {
		if equalFold(s.Name, name) {
			return s, true
		}
	}
	return domain.Stack{}, false
}

// StackSkills returns the skills of the stack named name, in name order.
func (l LibrarySkills) StackSkills(name string) []domain.Skill {
	return slices.DeleteFunc(slices.Clone(l.Skills), func(s domain.Skill) bool { return s.Stack != name })
}

// Standalone returns the library's own skills that belong to no stack, in name order.
func (l LibrarySkills) Standalone() []domain.Skill {
	return slices.DeleteFunc(slices.Clone(l.Skills), func(s domain.Skill) bool { return s.Stack != "" || s.IsCurated() })
}

// Curated returns the skills the library curates from other repositories, the ones it offers first, then those that
// install only with the skills that use them, each in name order.
func (l LibrarySkills) Curated() []domain.Skill {
	curated := slices.DeleteFunc(slices.Clone(l.Skills), func(s domain.Skill) bool { return !s.IsCurated() })
	slices.SortStableFunc(curated, func(x, y domain.Skill) int {
		return boolOrder(x.Level == domain.LevelDependency) - boolOrder(y.Level == domain.LevelDependency)
	})
	return curated
}

// UsedBy returns the library's skills that use the skill with ID id, in name order.
func (l LibrarySkills) UsedBy(id string) []domain.Skill {
	return slices.DeleteFunc(slices.Clone(l.Skills), func(s domain.Skill) bool { return !slices.Contains(s.Uses, id) })
}

// SkillCard is a skill in a list of skills across libraries: the skill, without its README or SKILL.md, its library,
// and the title and summary of its stack, empty when it has none.
type SkillCard struct {
	Library                  LibraryRef
	Vetted                   bool
	StackTitle, StackSummary string
	Skill                    domain.Skill
}

func boolOrder(b bool) int {
	if b {
		return 1
	}
	return 0
}

// equalFold reports whether a and b are equal without regard to ASCII case, as pages match names.
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}
