// Read what the skill pages show: a library's stacks and skills, and the skills across libraries.

package app

import (
	"context"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
)

// LibrarySkills returns the library owner/name, vetted or listed, matched without regard to case, with the stacks and
// skills its latest release publishes, or ErrNotFound.
func (p Pages) LibrarySkills(ctx context.Context, owner, name string) (views.LibrarySkills, error) {
	return p.Store.LibrarySkills(ctx, p.Vetted, owner, name)
}

// AllSkills returns the skills of the vetted libraries, and with unvetted, of the listed ones too, ordered by library
// and name.
func (p Pages) AllSkills(ctx context.Context, unvetted bool) ([]views.SkillCard, error) {
	return p.Store.AllSkills(ctx, p.Vetted, unvetted)
}
