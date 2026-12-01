package web

import (
	"cmp"
	"strings"

	"github.com/fabricahq/rulemart/internal/contexts/catalog/domain"
)

// ruleInstall returns the prompt and commands that add the rule r shows, alone and staying in sync with its library,
// to a project Rulemart knows nothing of, as a checkout of a cart holding just the rule writes them.
func ruleInstall(r ruleView) (prompt, commands string) {
	group := domain.CheckoutGroup{ID: r.group.id, Name: cmp.Or(r.group.name, r.group.id)}
	checkout := domain.NewCheckout(domain.CheckoutTarget{Mode: domain.ProjectUnknown}, []domain.CheckoutLibrary{{
		Owner: r.library.owner, Name: r.library.name, Vetted: r.library.vetted,
		Rules: []domain.CheckoutRule{{ID: r.id, Group: group, Version: r.version}},
	}})
	var steps []string
	for _, step := range checkout.Commands() {
		steps = append(steps, step.Commands)
	}
	return checkout.Prompt(), strings.Join(steps, "\n\n")
}
