package app_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/app"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
	"github.com/fabricahq/skillmart/internal/contexts/catalog/views"
	"github.com/fabricahq/trailguide/trailguide"
)

// cartStore answers CartLibraries with libraries, the catalog as checkout reads it, whichever items it's asked for,
// and counts the reads.
type cartStore struct {
	libraries []views.CartLibrary
	reads     int
}

func (s *cartStore) CartLibraries(_ context.Context, _ []domain.LibraryKey, _ []domain.CartItem) ([]views.CartLibrary, error) {
	s.reads++
	return s.libraries, nil
}

// cartRule returns a current rule at path, titled by its last part, at version 1.2.0.
func cartRule(path string) views.CartRule {
	parts := strings.Split(path, "/")
	return views.CartRule{Path: path, Group: parts[0] + "/" + parts[1], Title: parts[len(parts)-1], Version: trailguide.RuleVersion{Major: 1, Minor: 2}}
}

// newCarts returns Carts over a catalog of acme/rules, vetted, with three Go rules, one retired, and two testing
// rules, and stranger/rules, listed but not vetted, with one Go rule and one retired Rust rule.
func newCarts(t *testing.T) (app.Carts, *cartStore) {
	t.Helper()
	retired := cartRule("techs/go/old-errors")
	retired.RetiredIn = 2
	retiredRust := cartRule("techs/rust/old-rust")
	retiredRust.RetiredIn = 1
	s := &cartStore{libraries: []views.CartLibrary{
		{
			Library: views.LibraryRef{Owner: "acme", Name: "rules", OwnerAvatarURL: "https://avatars.githubusercontent.com/u/1"},
			Vetted:  true, LatestRelease: 3, LatestCommit: strings.Repeat("a", 40),
			Rules: []views.CartRule{
				cartRule("practices/testing/name-tests"), cartRule("practices/testing/keep-tests-independent"),
				cartRule("techs/go/close-bodies"), retired, cartRule("techs/go/return-errors"),
			},
		},
		{
			Library: views.LibraryRef{Owner: "stranger", Name: "rules"}, LatestRelease: 1, LatestCommit: strings.Repeat("b", 40), SkillsKnown: true,
			Rules: []views.CartRule{cartRule("techs/go/use-go"), retiredRust},
		},
	}}
	groups, err := domain.NewCanonicalGroups([]trailguide.CanonicalGroup{{ID: "techs/go", Name: "Go"}, {ID: "practices/testing", Name: "Testing"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return app.Carts{Store: s, Groups: groups}, s
}

// states returns each item of checkout as its key and state.
func states(checkout views.Checkout) []string {
	var got []string
	for _, lib := range checkout.Libraries {
		for _, it := range lib.Items {
			got = append(got, it.Key+" "+string(it.State))
		}
	}
	return got
}

// commandsOf returns checkout's commands, every step's, as one text.
func commandsOf(checkout views.Checkout) string {
	var texts []string
	for _, step := range checkout.Commands {
		texts = append(texts, step.Commands)
	}
	return strings.Join(texts, "\n\n")
}

// Checkout resolves every key, in the cart's order by library, to its state: a current rule or a group with current
// rules is ready, a retired rule retired, what the library doesn't have missing, an item of a library Skillmart has
// no page for gone, and an unvetted library's items unvetted until the visitor confirms them. A key that names
// nothing is unknown, and a repeated key counts once.
func TestCheckoutResolvesEachItemsState(t *testing.T) {
	carts, _ := newCarts(t)
	cart := app.Cart{Keys: []string{
		"acme/rules::techs/go/return-errors",
		"stranger/rules::techs/go/use-go",
		"group::acme/rules::practices/testing",
		"acme/rules::techs/go/old-errors",
		"acme/rules::techs/go/never-was",
		"group::acme/rules::techs/rust",
		"gone/rules::techs/go/x",
		"not a key",
		"acme/rules::techs/go/return-errors",
	}}

	checkout, err := carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"acme/rules::techs/go/return-errors ready",
		"group::acme/rules::practices/testing ready",
		"acme/rules::techs/go/old-errors retired",
		"acme/rules::techs/go/never-was missing",
		"group::acme/rules::techs/rust missing",
		"stranger/rules::techs/go/use-go unvetted",
		"gone/rules::techs/go/x gone",
	}
	if got := states(checkout); !slices.Equal(got, want) {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
	if !slices.Equal(checkout.Unknown, []string{"not a key"}) {
		t.Errorf("got unknown %q, want the one key that names nothing", checkout.Unknown)
	}
	if lib := checkout.Libraries[2]; !lib.Gone || lib.Library.FullName() != "gone/rules" {
		t.Errorf("got %+v, want gone/rules gone", lib)
	}
	if pin := checkout.PinExample; pin == nil || *pin != (domain.ReleasePin{Library: "acme/rules", Release: 3, Commit: strings.Repeat("a", 40)}) {
		t.Errorf("got the pin example %+v, want acme/rules at its latest release", pin)
	}
	group := checkout.Libraries[0].Items[1]
	if group.Group.Canonical == nil || group.Group.Canonical.Name != "Testing" || len(group.Rules) != 2 {
		t.Errorf("got %+v, want the Testing group with its two rules", group)
	}
	// Only the ready items are imported, and the unvetted library is named nowhere until it's confirmed.
	for _, want := range []string{"'acme/rules:practices/testing/*'", "acme/rules:techs/go/return-errors"} {
		if !strings.Contains(commandsOf(checkout), want) {
			t.Errorf("the commands lack %q:\n%s", want, commandsOf(checkout))
		}
	}
	for _, unwanted := range []string{"old-errors", "never-was", "rust", "stranger", "gone/rules"} {
		if strings.Contains(commandsOf(checkout), unwanted) || strings.Contains(checkout.Prompt, unwanted) {
			t.Errorf("the texts name %q, which checkout leaves out", unwanted)
		}
	}
}

// An unvetted library the visitor confirmed, in any case, is imported, named for review, and pinned to the commit
// Skillmart saw.
func TestCheckoutImportsAConfirmedUnvettedLibraryForReview(t *testing.T) {
	carts, _ := newCarts(t)
	cart := app.Cart{Keys: []string{"stranger/rules::techs/go/use-go"}, Confirmed: map[string]bool{"Stranger/Rules": true}}

	checkout, err := carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

	if err != nil {
		t.Fatal(err)
	}
	if got := states(checkout); !slices.Equal(got, []string{"stranger/rules::techs/go/use-go ready"}) || !checkout.Libraries[0].Confirmed {
		t.Errorf("got %q, confirmed %t, want the rule ready and its library confirmed", got, checkout.Libraries[0].Confirmed)
	}
	if !strings.Contains(commandsOf(checkout), "--ref "+strings.Repeat("b", 40)) || !strings.Contains(checkout.Prompt, "Skillmart hasn't vetted stranger/rules") {
		t.Errorf("the texts neither pin nor name the unvetted library:\n%s", checkout.Prompt)
	}
	if checkout.PinExample != nil {
		t.Errorf("got the pin example %+v for a library pinned to its commit already", checkout.PinExample)
	}
}

// A confirmed unvetted library's rule the visitor chose to fork stays in sync with the reviewed commit instead, since
// a fork would copy the release a tag names: the item isn't a fork, and the commands add it pinned, copying nothing.
func TestCheckoutTreatsAForkFromAnUnvettedLibraryAsSync(t *testing.T) {
	carts, _ := newCarts(t)
	cart := app.Cart{
		Keys:      []string{"stranger/rules::techs/go/use-go"},
		Forks:     map[string]bool{"stranger/rules::techs/go/use-go": true},
		Confirmed: map[string]bool{"stranger/rules": true},
	}

	checkout, err := carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

	if err != nil {
		t.Fatal(err)
	}
	if it := checkout.Libraries[0].Items[0]; it.Fork || it.State != views.CartItemReady {
		t.Errorf("got %+v, want the rule ready and not forked", it)
	}
	if strings.Contains(commandsOf(checkout), "fork rule") ||
		!strings.Contains(commandsOf(checkout), "--ref "+strings.Repeat("b", 40)+" \\\n  --rules techs/go/use-go") {
		t.Errorf("the commands should add the rule pinned to the reviewed commit, and fork nothing:\n%s", commandsOf(checkout))
	}
}

// A forked rule is copied at its version, and the offer to add the rest of a picked rule's group counts the group's
// current rules the cart doesn't hold: not the retired one, the picked one, or the forked one. Taking the offer
// imports the group whole, so the fork in it gives a reason, and the count goes to 0.
func TestCheckoutForksAndOffersTheRestOfTheGroup(t *testing.T) {
	carts, _ := newCarts(t)
	cart := app.Cart{
		Keys:  []string{"acme/rules::techs/go/return-errors", "acme/rules::techs/go/close-bodies"},
		Forks: map[string]bool{"acme/rules::techs/go/close-bodies": true},
	}

	checkout, err := carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

	if err != nil {
		t.Fatal(err)
	}
	lib := checkout.Libraries[0]
	if len(lib.RestOfGroups) != 1 || lib.RestOfGroups[0].Path != "techs/go" || lib.RestOfGroupsRules != 0 || lib.RestOfGroupsAdded {
		t.Errorf("got the offer %+v, %d more, added %t, want the Go group with none more", lib.RestOfGroups, lib.RestOfGroupsRules, lib.RestOfGroupsAdded)
	}
	if !lib.Items[1].Fork || !strings.Contains(commandsOf(checkout), "fork rule https://github.com/acme/rules.git:techs/go/close-bodies@1.2.0") {
		t.Errorf("the fork isn't copied at its version:\n%s", commandsOf(checkout))
	}

	cart.Keys = cart.Keys[:1]
	checkout, err = carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})
	if err != nil {
		t.Fatal(err)
	}
	if lib := checkout.Libraries[0]; lib.RestOfGroupsRules != 1 {
		t.Errorf("got %d more, want close-bodies, the group's one other current rule", lib.RestOfGroupsRules)
	}

	cart.Keys, cart.RestOfGroups = []string{"acme/rules::techs/go/return-errors", "acme/rules::techs/go/close-bodies"}, map[string]bool{"acme/rules": true}
	checkout, err = carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})
	if err != nil {
		t.Fatal(err)
	}
	if lib := checkout.Libraries[0]; !lib.RestOfGroupsAdded || lib.RestOfGroupsRules != 0 || len(lib.RestOfGroups) != 1 {
		t.Errorf("got added %t, %d more, groups %+v, want the offer taken", lib.RestOfGroupsAdded, lib.RestOfGroupsRules, lib.RestOfGroups)
	}
	if !strings.Contains(commandsOf(checkout), "'acme/rules:techs/go/*'") || !strings.Contains(commandsOf(checkout), "--reason") {
		t.Errorf("the group isn't imported whole, with the fork's reason:\n%s", commandsOf(checkout))
	}
}

// A rule whose whole group the cart holds too is in that group, so checkout imports it with the group, and only a
// fork of it on its own; a rule of another group isn't, nor is one whose group the cart holds but can't import.
func TestCheckoutMarksARuleItsWholeGroupBrings(t *testing.T) {
	carts, _ := newCarts(t)
	cart := app.Cart{
		Keys: []string{
			"acme/rules::techs/go/return-errors", "group::acme/rules::techs/go", "acme/rules::techs/go/close-bodies",
			"acme/rules::practices/testing/name-tests", "stranger/rules::techs/go/use-go", "group::stranger/rules::techs/go",
		},
		Forks: map[string]bool{"acme/rules::techs/go/close-bodies": true},
	}

	checkout, err := carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

	if err != nil {
		t.Fatal(err)
	}
	var inGroup []string
	for _, lib := range checkout.Libraries {
		for _, it := range lib.Items {
			if it.InGroup {
				inGroup = append(inGroup, it.Key)
			}
		}
	}
	if want := []string{"acme/rules::techs/go/return-errors", "acme/rules::techs/go/close-bodies"}; !slices.Equal(inGroup, want) {
		t.Errorf("got %q in their groups, want %q", inGroup, want)
	}
	if strings.Contains(commandsOf(checkout), "acme/rules:techs/go/return-errors") ||
		!strings.Contains(commandsOf(checkout), "fork rule https://github.com/acme/rules.git:techs/go/close-bodies") {
		t.Errorf("the group should bring return-errors, and close-bodies stay a fork:\n%s", commandsOf(checkout))
	}
}

// Keys that spell one rule or group in different cases resolve to it once, as pages find it without regard to case:
// one item, named by the first key, whose choice stands, and one command, never a second copy of the same import.
func TestCheckoutResolvesKeysThatDifferOnlyInCaseToOneItem(t *testing.T) {
	carts, _ := newCarts(t)
	for _, c := range []struct {
		name  string
		forks map[string]bool
		want  string
	}{
		{"both forked", map[string]bool{"acme/rules::techs/go/close-bodies": true, "ACME/Rules::techs/go/Close-Bodies": true}, "fork rule https://github.com/acme/rules.git:techs/go/close-bodies"},
		{"the first synced", map[string]bool{"ACME/Rules::techs/go/Close-Bodies": true}, "acme/rules:techs/go/close-bodies"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cart := app.Cart{
				Keys: []string{
					"acme/rules::techs/go/close-bodies", "group::acme/rules::practices/testing",
					"ACME/Rules::techs/go/Close-Bodies", "group::Acme/rules::Practices/Testing",
				},
				Forks: c.forks,
			}

			checkout, err := carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

			if err != nil {
				t.Fatal(err)
			}
			want := []string{"acme/rules::techs/go/close-bodies ready", "group::acme/rules::practices/testing ready"}
			if got := states(checkout); !slices.Equal(got, want) {
				t.Errorf("got\n%q\nwant\n%q", got, want)
			}
			if strings.Count(commandsOf(checkout), "close-bodies") != 1 || !strings.Contains(commandsOf(checkout), c.want) ||
				strings.Count(commandsOf(checkout), "'acme/rules:practices/testing/*'") != 1 {
				t.Errorf("want close-bodies once, as %q, and the group once:\n%s", c.want, commandsOf(checkout))
			}
		})
	}
}

// An unvetted library's item that checkout couldn't import even once confirmed says why, whether the visitor confirmed
// the library or not: a retired rule is retired, and what the library doesn't have, or has no current rules of, is
// missing, rather than unvetted, which would promise that confirming includes it.
func TestCheckoutSaysWhyAnUnvettedLibrarysItemIsLeftOutBeforeAskingToConfirm(t *testing.T) {
	carts, _ := newCarts(t)
	keys := []string{
		"stranger/rules::techs/rust/old-rust", "group::stranger/rules::techs/rust", "stranger/rules::techs/go/never-was",
		"stranger/rules::techs/go/use-go",
	}
	for _, c := range []struct {
		name      string
		confirmed map[string]bool
		ready     string
	}{
		{"unconfirmed", nil, "unvetted"},
		{"confirmed", map[string]bool{"stranger/rules": true}, "ready"},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkout, err := carts.Checkout(context.Background(), app.Cart{Keys: keys, Confirmed: c.confirmed}, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

			if err != nil {
				t.Fatal(err)
			}
			want := []string{
				"stranger/rules::techs/rust/old-rust retired", "group::stranger/rules::techs/rust missing",
				"stranger/rules::techs/go/never-was missing", "stranger/rules::techs/go/use-go " + c.ready,
			}
			if got := states(checkout); !slices.Equal(got, want) {
				t.Errorf("got\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// A cart holds at most domain.MaxCartItems keys: one more is refused without reading the catalog.
func TestCheckoutRefusesACartOfMoreThanTheMostItems(t *testing.T) {
	carts, s := newCarts(t)
	keys := make([]string, domain.MaxCartItems)
	for i := range keys {
		keys[i] = "acme/rules::techs/go/r" + strconv.Itoa(i)
	}

	if _, err := carts.Checkout(context.Background(), app.Cart{Keys: keys}, domain.CheckoutTarget{Mode: domain.ProjectUnknown}); err != nil {
		t.Fatalf("a full cart: %v", err)
	}
	_, err := carts.Checkout(context.Background(), app.Cart{Keys: append(keys, "acme/rules::techs/go/one-more")}, domain.CheckoutTarget{Mode: domain.ProjectUnknown})

	if !errors.Is(err, app.ErrCartTooLarge) || s.reads != 1 {
		t.Errorf("got %v after %d reads, want app.ErrCartTooLarge without reading", err, s.reads)
	}
}

// A cart's skills resolve by name, without regard to case, and install by their IDs; a skill the library doesn't have
// is missing, and an unvetted library's skill waits until Skillmart vets it, even once the visitor confirms the library.
func TestCheckoutResolvesSkills(t *testing.T) {
	carts, s := newCarts(t)
	s.libraries[0].Skills = []views.CartSkill{{Name: "build", ID: "skills/build", Title: "Build", Version: "2.0.1"}}
	s.libraries[1].Skills = []views.CartSkill{{Name: "sneaky", ID: "skills/sneaky", Title: "Sneaky"}}
	cart := app.Cart{
		Keys:      []string{"skill::acme/rules::Build", "skill::acme/rules::gone", "skill::stranger/rules::sneaky"},
		Confirmed: map[string]bool{"stranger/rules": true},
	}

	checkout, err := carts.Checkout(context.Background(), cart, domain.CheckoutTarget{Mode: domain.ProjectNew})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"skill::acme/rules::Build ready", "skill::acme/rules::gone missing", "skill::stranger/rules::sneaky unvetted"}
	if got := states(checkout); !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
	build := checkout.Libraries[0].Items[0]
	if build.Item.Path != "build" || build.SkillID != "skills/build" || build.Title != "Build" || build.SkillVersion != "2.0.1" {
		t.Errorf("build = %+v", build)
	}
	commands := commandsOf(checkout)
	if !strings.Contains(commands, "trailguide add skill acme/rules:skills/build") || strings.Contains(commands, "sneaky") {
		t.Errorf("commands install the wrong skills:\n%s", commands)
	}
}
