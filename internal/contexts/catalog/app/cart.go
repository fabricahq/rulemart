// Check carts out: resolve what a browser's cart names against the catalog, and write the texts that import it into
// a project.

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/store"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
)

// ErrCartTooLarge reports a cart of more than domain.MaxCartItems keys, which no page writes.
var ErrCartTooLarge = errors.New("the cart holds more items than it may")

// Carts checks carts out, as the web function does, writing nothing: a cart lives in the visitor's browser, which
// sends it. Only items of a library Vetted holds, or of one a listing names that the visitor confirmed, are imported.
type Carts struct {
	Store  store.Carts
	Vetted []domain.LibraryKey
	// Groups is trailguide's canonical group list, which names groups in the cart and the texts.
	Groups domain.CanonicalGroups
}

// Cart is a browser's cart: its keys, in the order it holds them, and what the visitor chose for its items.
type Cart struct {
	Keys []string
	// Forks are the keys of the rules the visitor forks rather than keep in sync.
	Forks map[string]bool
	// RestOfGroups and Confirmed name libraries, as owner/name, matched without regard to case: RestOfGroups those
	// whose rules' groups the visitor adds the rest of, importing them whole, and Confirmed those the visitor confirmed
	// adding from though Skillmart doesn't vet them.
	RestOfGroups, Confirmed map[string]bool
}

// Checkout resolves cart against the catalog, and returns each item's state with the texts that import every ready
// item into target. It fails with ErrCartTooLarge when cart holds more than domain.MaxCartItems keys. A key the cart
// repeats counts once, as do keys that spell one item in different cases, and one that names no item is listed as
// unknown.
func (c Carts) Checkout(ctx context.Context, cart Cart, target domain.CheckoutTarget) (views.Checkout, error) {
	if len(cart.Keys) > domain.MaxCartItems {
		return views.Checkout{}, fmt.Errorf("check out cart keys=%d: %w", len(cart.Keys), ErrCartTooLarge)
	}
	items, keys, unknown := parseCart(cart.Keys)
	libraries, err := c.Store.CartLibraries(ctx, c.Vetted, items)
	if err != nil {
		return views.Checkout{}, err
	}
	checkout := views.Checkout{Unknown: unknown}
	var imports []domain.CheckoutLibrary
	for _, named := range groupByLibrary(items, keys) {
		lib := findCartLibrary(libraries, named.items[0].FullName())
		resolved := c.resolve(named.items, named.keys, lib, cart)
		checkout.Libraries = append(checkout.Libraries, resolved)
		imports = append(imports, importsOf(resolved, lib))
	}
	texts := domain.NewCheckout(target, imports)
	checkout.Commands, checkout.Prompt = texts.Commands(), texts.Prompt()
	leftOut := texts.LeftOut()
	for i, lib := range checkout.Libraries {
		checkout.Libraries[i].LeftOut = leftOut[strings.ToLower(lib.Library.FullName())]
	}
	if pin, ok := texts.PinExample(); ok {
		checkout.PinExample = &pin
	}
	return checkout, nil
}

// parseCart returns the items keys name, each once, in order, with the key that named each, and the keys that name
// none, each once.
func parseCart(keys []string) (items []domain.CartItem, named, unknown []string) {
	seen := map[string]bool{}
	for _, key := range keys {
		if seen[key] {
			continue
		}
		seen[key] = true
		item, err := domain.ParseCartKey(key)
		if err != nil {
			unknown = append(unknown, key)
			continue
		}
		items, named = append(items, item), append(named, key)
	}
	return items, named, unknown
}

// cartLibraryItems are a cart's items from one library, with their keys, in the cart's order.
type cartLibraryItems struct {
	items []domain.CartItem
	keys  []string
}

// groupByLibrary returns items, each named by the key at the same index, by library, matched without regard to case,
// in the order the cart first names each.
func groupByLibrary(items []domain.CartItem, keys []string) []cartLibraryItems {
	var libraries []cartLibraryItems
	at := map[string]int{}
	for i, item := range items {
		name := strings.ToLower(item.FullName())
		j, ok := at[name]
		if !ok {
			j, at[name] = len(libraries), len(libraries)
			libraries = append(libraries, cartLibraryItems{})
		}
		libraries[j].items = append(libraries[j].items, item)
		libraries[j].keys = append(libraries[j].keys, keys[i])
	}
	return libraries
}

// findCartLibrary returns the library of libraries named fullName, without regard to case, or nil.
func findCartLibrary(libraries []views.CartLibrary, fullName string) *views.CartLibrary {
	i := slices.IndexFunc(libraries, func(l views.CartLibrary) bool { return strings.EqualFold(l.Library.FullName(), fullName) })
	if i < 0 {
		return nil
	}
	return &libraries[i]
}

// hasName reports whether names holds fullName, as Cart's maps of libraries do, without regard to case.
func hasName(names map[string]bool, fullName string) bool {
	for name, on := range names {
		if on && strings.EqualFold(name, fullName) {
			return true
		}
	}
	return false
}

// resolve returns one library's items, each named by the key at the same index, as the catalog has them in lib, or
// as gone when lib is nil, with the visitor's choices in cart, and the offer to import the rest of their rules' groups.
// Keys that name one item, spelling it in different cases, resolve to it once: the first names it, and its choice
// stands, so the cart's page, which shows that key's row and choice, matches the texts.
func (c Carts) resolve(items []domain.CartItem, keys []string, lib *views.CartLibrary, cart Cart) views.ResolvedLibrary {
	resolved := views.ResolvedLibrary{Library: views.LibraryRef{Owner: items[0].Owner, Name: items[0].Name}, Gone: lib == nil}
	if lib != nil {
		resolved.Library, resolved.Vetted, resolved.LatestRelease = lib.Library, lib.Vetted, lib.LatestRelease
		resolved.Confirmed = !lib.Vetted && hasName(cart.Confirmed, lib.Library.FullName())
		resolved.RestOfGroupsAdded = hasName(cart.RestOfGroups, lib.Library.FullName())
	}
	seen := map[string]bool{}
	for i, item := range items {
		it := c.resolveItem(item, keys[i], lib, resolved.Confirmed, cart.Forks[keys[i]])
		if id := itemIdentity(it); !seen[id] {
			seen[id] = true
			resolved.Items = append(resolved.Items, it)
		}
	}
	markRulesInGroups(resolved.Items)
	resolved.RestOfGroups, resolved.RestOfGroupsRules = restOfGroups(resolved, lib)
	return resolved
}

// resolveItem returns item, named by key, of the library lib, resolved: gone, missing, retired, unvetted unless
// confirmed, or ready, in that order of precedence, so an item that confirming wouldn't include says why it's left out
// instead. fork is the visitor's choice for a rule, which an unvetted library's rule doesn't take: it stays in sync with
// the reviewed commit, as domain.NewCheckout says.
func (c Carts) resolveItem(item domain.CartItem, key string, lib *views.CartLibrary, confirmed, fork bool) views.ResolvedItem {
	it := views.ResolvedItem{Key: key, Item: item, State: views.CartItemReady, Group: c.group(item.Group())}
	if lib == nil {
		it.State = views.CartItemGone
		return it
	}
	switch item.Kind {
	case domain.CartGroup:
		for _, r := range lib.Rules {
			if strings.EqualFold(r.Group, item.Path) && r.RetiredIn == 0 {
				it.Item.Path, it.Group = r.Group, c.group(r.Group)
				it.Rules = append(it.Rules, r)
			}
		}
		if len(it.Rules) == 0 {
			it.State = views.CartItemMissing
		}
	case domain.CartRule:
		r, ok := findCartRule(lib.Rules, item.Path)
		if !ok {
			it.State = views.CartItemMissing
			break
		}
		it.Item.Path, it.Group, it.Title, it.Version, it.RetiredIn, it.Fork = r.Path, c.group(r.Group), r.Title, r.Version, r.RetiredIn, fork && lib.Vetted
		if r.RetiredIn > 0 {
			it.State = views.CartItemRetired
		}
	case domain.CartSkill:
		it.Group = views.ResolvedGroup{}
		sk, ok := findCartSkill(lib.Skills, item.Path)
		if !ok {
			it.State = views.CartItemMissing
			break
		}
		it.Item.Path, it.Title, it.SkillID, it.SkillVersion, it.UsesSkills = sk.Name, sk.Title, sk.ID, sk.Version, sk.UsesSkills
	}
	// The review of an unvetted library reads only its rules, so its skills wait until
	// Skillmart vets it, confirmed or not.
	if it.State == views.CartItemReady && !lib.Vetted && (!confirmed || item.Kind == domain.CartSkill) {
		it.State = views.CartItemUnvetted
	}
	return it
}

// itemIdentity returns what names it within its library: its kind and its path, which resolution respells as the
// catalog does when the library has the item, or in lowercase when it's missing or gone, since keys match either
// without regard to case.
func itemIdentity(it views.ResolvedItem) string {
	path := it.Item.Path
	if it.State == views.CartItemMissing || it.State == views.CartItemGone {
		path = strings.ToLower(path)
	}
	return string(it.Item.Kind) + " " + path
}

// markRulesInGroups marks each ready rule of items whose group items hold whole, ready, as InGroup.
func markRulesInGroups(items []views.ResolvedItem) {
	whole := map[string]bool{}
	for _, it := range items {
		if it.State == views.CartItemReady && it.Item.Kind == domain.CartGroup {
			whole[strings.ToLower(it.Item.Path)] = true
		}
	}
	for i, it := range items {
		items[i].InGroup = it.State == views.CartItemReady && it.Item.Kind == domain.CartRule && whole[strings.ToLower(it.Group.Path)]
	}
}

// findCartRule returns the rule of rules at path, matched without regard to case, preferring the rule spelled exactly
// so, as pages find a rule.
func findCartRule(rules []views.CartRule, path string) (views.CartRule, bool) {
	var found *views.CartRule
	for i, r := range rules {
		if r.Path == path {
			return r, true
		}
		if found == nil && strings.EqualFold(r.Path, path) {
			found = &rules[i]
		}
	}
	if found == nil {
		return views.CartRule{}, false
	}
	return *found, true
}

// findCartSkill returns the skill of skills named name, matched without regard to case, preferring the skill spelled
// exactly so.
func findCartSkill(skills []views.CartSkill, name string) (views.CartSkill, bool) {
	found := -1
	for i, sk := range skills {
		if sk.Name == name {
			return sk, true
		}
		if found < 0 && strings.EqualFold(sk.Name, name) {
			found = i
		}
	}
	if found < 0 {
		return views.CartSkill{}, false
	}
	return skills[found], true
}

// group returns the group path as checkout names it, with its place on the canonical group list, if any.
func (c Carts) group(path string) views.ResolvedGroup {
	return views.ResolvedGroup{Path: path, Canonical: canonicalGroup(c.Groups, path)}
}

// restOfGroups returns the groups of the library's ready rules that stay in sync, other than groups the cart holds
// whole, in the cart's order, and how many of their current rules in lib the cart doesn't hold, or 0 when the visitor
// imports them already.
func restOfGroups(resolved views.ResolvedLibrary, lib *views.CartLibrary) ([]views.ResolvedGroup, int) {
	whole, held := map[string]bool{}, map[string]bool{}
	for _, it := range resolved.Items {
		if it.State != views.CartItemReady {
			continue
		}
		switch it.Item.Kind {
		case domain.CartGroup:
			whole[strings.ToLower(it.Item.Path)] = true
		case domain.CartRule:
			held[strings.ToLower(it.Item.Path)] = true
		}
	}
	var groups []views.ResolvedGroup
	for _, it := range resolved.Items {
		path := strings.ToLower(it.Group.Path)
		if it.State == views.CartItemReady && it.Item.Kind == domain.CartRule && !it.Fork && !whole[path] &&
			!slices.ContainsFunc(groups, func(g views.ResolvedGroup) bool { return strings.EqualFold(g.Path, path) }) {
			groups = append(groups, it.Group)
		}
	}
	if resolved.RestOfGroupsAdded || lib == nil {
		return groups, 0
	}
	others := 0
	for _, r := range lib.Rules {
		inGroup := slices.ContainsFunc(groups, func(g views.ResolvedGroup) bool { return strings.EqualFold(g.Path, r.Group) })
		if inGroup && r.RetiredIn == 0 && !held[strings.ToLower(r.Path)] {
			others++
		}
	}
	return groups, others
}

// importsOf returns what checkout imports of resolved, the library lib as the cart holds it: its ready items, with the
// visitor's choices.
func importsOf(resolved views.ResolvedLibrary, lib *views.CartLibrary) domain.CheckoutLibrary {
	imports := domain.CheckoutLibrary{
		Owner: resolved.Library.Owner, Name: resolved.Library.Name, Vetted: resolved.Vetted, Release: resolved.LatestRelease,
		RestOfGroups: resolved.RestOfGroupsAdded,
	}
	if lib != nil {
		imports.Commit, imports.SkillsKnown, imports.CuratedByVetted = lib.LatestCommit, lib.SkillsKnown, lib.CuratedByVetted
		for _, sk := range lib.Skills {
			if sk.Required {
				imports.Required = append(imports.Required, sk.ID)
			}
		}
	}
	for _, it := range resolved.Items {
		if it.State != views.CartItemReady {
			continue
		}
		if it.Item.Kind == domain.CartSkill {
			imports.Skills = append(imports.Skills, it.SkillID)
			continue
		}
		group := domain.CheckoutGroup{ID: it.Group.Path, Name: it.Group.Path}
		if it.Group.Canonical != nil {
			group.Name = it.Group.Canonical.Name
		}
		switch {
		case it.Item.Kind == domain.CartGroup:
			imports.Groups = append(imports.Groups, group)
		case it.Fork:
			imports.Forks = append(imports.Forks, domain.CheckoutRule{ID: it.Item.Path, Group: group, Version: it.Version.String()})
		default:
			imports.Rules = append(imports.Rules, domain.CheckoutRule{ID: it.Item.Path, Group: group, Version: it.Version.String()})
		}
	}
	return imports
}
