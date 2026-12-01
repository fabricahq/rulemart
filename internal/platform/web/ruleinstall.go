package web

import (
	"cmp"
	"strings"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
)

// ruleInstall returns the prompt and commands that add the rule r shows, alone and staying in sync with its library,
// to a project Skillmart knows nothing of, as a checkout of a cart holding just the rule writes them, naming the skills
// the library requires as the cart does.
func ruleInstall(r ruleView) (prompt, commands string) {
	group := domain.CheckoutGroup{ID: r.group.id, Name: cmp.Or(r.group.name, r.group.id)}
	checkout := domain.NewCheckout(domain.CheckoutTarget{Mode: domain.ProjectUnknown}, []domain.CheckoutLibrary{{
		Owner: r.library.owner, Name: r.library.name, Vetted: r.library.vetted,
		Rules:    []domain.CheckoutRule{{ID: r.id, Group: group, Version: r.version}},
		Required: r.library.requiredSkills, SkillsKnown: r.library.skillsKnown, CuratedByVetted: r.library.curatedByVetted,
	}})
	return checkout.Prompt(), checkoutCommands(checkout)
}

// skillsInstall returns the prompt and commands that install the skills ids of lib, with the skills they use, into a
// project Skillmart knows nothing of, as a checkout of a cart holding just those skills writes them; both are empty for
// an unvetted library, whose skills checkout leaves out.
func skillsInstall(lib libraryView, ids []string) (prompt, commands string) {
	checkout := domain.NewCheckout(domain.CheckoutTarget{Mode: domain.ProjectUnknown}, []domain.CheckoutLibrary{{
		Owner: lib.owner, Name: lib.name, Vetted: lib.vetted, Skills: ids,
		Required: lib.requiredSkills, SkillsKnown: lib.skillsKnown, CuratedByVetted: lib.curatedByVetted,
	}})
	return checkout.Prompt(), checkoutCommands(checkout)
}

// checkoutCommands returns the commands of checkout's steps, one after another.
func checkoutCommands(checkout domain.Checkout) string {
	var steps []string
	for _, step := range checkout.Commands() {
		steps = append(steps, step.Commands)
	}
	return strings.Join(steps, "\n\n")
}
