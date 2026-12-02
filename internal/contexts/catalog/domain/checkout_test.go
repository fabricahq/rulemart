package domain

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// update rewrites the golden files from what checkout writes now: go test ./internal/contexts/catalog/domain -update.
var update = flag.Bool("update", false, "rewrite the golden files")

// assertGolden compares got with testdata/name, or writes it there with -update.
func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	file := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s (run with -update to write it): %v", file, err)
	}
	if got != string(want) {
		t.Errorf("%s differs; run with -update and review the diff.\ngot:\n%s", file, got)
	}
}

// assertCheckout compares the checkout's commands and prompt with the golden files named for it.
func assertCheckout(t *testing.T, name string, checkout Checkout) {
	t.Helper()
	assertGolden(t, "checkout-"+name+".commands.txt", stepsText(checkout.Commands()))
	assertGolden(t, "checkout-"+name+".prompt.txt", checkout.Prompt())
}

// stepsText returns steps as one text, as a golden file keeps them: each step's heading, when it has one, on a line of
// its own in brackets, then its commands, with a blank line between steps.
func stepsText(steps []CommandStep) string {
	var texts []string
	for _, step := range steps {
		text := step.Commands
		if step.Heading != "" {
			text = "[" + step.Heading + "]\n" + text
		}
		texts = append(texts, text)
	}
	return strings.Join(texts, "\n\n")
}

var (
	goGroup      = CheckoutGroup{ID: "techs/go", Name: "Go"}
	testingGroup = CheckoutGroup{ID: "practices/testing", Name: "Testing"}
)

// checkoutRule returns a rule of group at version 1.0.0, named by its slug.
func checkoutRule(group CheckoutGroup, slug string) CheckoutRule {
	return CheckoutRule{ID: group.ID + "/" + slug, Group: group, Version: "1.0.0"}
}

// Two vetted libraries of one owner, whose aliases would collide, and an unvetted one, for a project Skillmart knows
// nothing of: a whole group with a fork of one of its rules, which needs a reason, single rules, one of them in the
// whole group and so left out, and the unvetted library pinned to the commit Skillmart saw and named for review.
func TestCheckoutForAProjectSkillmartDoesNotKnow(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectUnknown, Repository: "acme/api"}, []CheckoutLibrary{
		{
			Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1,
			Groups: []CheckoutGroup{goGroup},
			Rules:  []CheckoutRule{checkoutRule(testingGroup, "keep-tests-independent"), checkoutRule(goGroup, "return-errors")},
			Forks:  []CheckoutRule{checkoutRule(goGroup, "errors-include-useful-diagnostic-data")},
		},
		{
			Owner: "fabricahq", Name: "code-rules-test-library", Vetted: true, Release: 6,
			Rules: []CheckoutRule{checkoutRule(goGroup, "close-bodies")},
		},
		{
			Owner: "Stranger-HQ", Name: "Rules", Release: 3, Commit: strings.Repeat("3", 40), SkillsKnown: true,
			Rules: []CheckoutRule{checkoutRule(goGroup, "use-go")},
		},
	})

	assertCheckout(t, "unknown-project", checkout)
}

// An unvetted library's rule is never forked, even when the visitor chose to: a fork copies from the release a tag
// names, which its publisher could move after review, so it stays a rule synced from the source pinned to the
// reviewed commit, and the texts never copy it.
func TestCheckoutSyncsAnUnvettedLibrarysForkFromTheReviewedCommit(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{{
		Owner: "stranger", Name: "rules", Release: 3, Commit: strings.Repeat("3", 40), SkillsKnown: true,
		Groups: []CheckoutGroup{testingGroup},
		Forks:  []CheckoutRule{checkoutRule(goGroup, "use-go"), checkoutRule(testingGroup, "name-tests")},
	}})

	commands, prompt := stepsText(checkout.Commands()), checkout.Prompt()

	if strings.Contains(commands, "add rule") || strings.Contains(prompt, "forked") {
		t.Errorf("the texts fork an unvetted library's rule:\n%s\n\n%s", commands, prompt)
	}
	want := "trailguide project add source stranger-rules \\\n  --repository https://github.com/stranger/rules.git \\\n" +
		"  --ref " + strings.Repeat("3", 40) + " \\\n  --rules 'practices/testing/*' \\\n  --rules techs/go/use-go\n\ntrailguide project sync"
	if !strings.Contains(commands, want) {
		t.Errorf("got\n%s\nwant the rule synced from the reviewed commit, and the one its group brings left out:\n%s", commands, want)
	}
}

// Commands that import an unvetted library come in two steps, so no one pastes the import with the review: first the
// commands that fetch each unvetted library for review, which end by saying to stop if a rule is unsafe, and only then
// the commands that import, which fetch nothing for review. Commands that import only vetted libraries are one step.
func TestCheckoutCommandsReviewAnUnvettedLibraryInAStepBeforeTheImport(t *testing.T) {
	vetted := CheckoutLibrary{Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1, Groups: []CheckoutGroup{goGroup}}
	unvetted := func(owner string) CheckoutLibrary {
		return CheckoutLibrary{Owner: owner, Name: "rules", Release: 3, Commit: strings.Repeat("3", 40), SkillsKnown: true, Rules: []CheckoutRule{checkoutRule(goGroup, "use-go")}}
	}

	steps := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{vetted, unvetted("stranger"), unvetted("other")}).Commands()

	if len(steps) != 2 || steps[0].Heading != "Fetch and review" || steps[1].Heading != "After you've reviewed, import" {
		t.Fatalf("got the steps\n%s\nwant Fetch and review, then the import", stepsText(steps))
	}
	review, imports := steps[0].Commands, steps[1].Commands
	for _, library := range []string{"stranger", "other"} {
		fetch := "git -C \"$d\" fetch -q --depth 1 https://github.com/" + library + "/rules.git " + strings.Repeat("3", 40)
		if !strings.Contains(review, "\n"+`d="$(mktemp -d)" && git -C "$d" init -q && `+fetch) {
			t.Errorf("the review doesn't fetch %s/rules as a command of its own:\n%s", library, review)
		}
	}
	if !strings.HasSuffix(review, "stop: don't run the next step.") || strings.Contains(review, "trailguide") {
		t.Errorf("the review should only fetch, and end by saying to stop on an unsafe rule:\n%s", review)
	}
	if !strings.Contains(review, "the _group.yaml of each\n# of their groups") {
		t.Errorf("the review should read each picked rule's group metadata too, since agents read it:\n%s", review)
	}
	if strings.Contains(imports, "mktemp") || !strings.Contains(imports, "add source stranger") || !strings.Contains(imports, "add rule 'fabricahq/public-rules:") {
		t.Errorf("the import should add every library and fetch nothing for review:\n%s", imports)
	}

	if steps := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{vetted}).Commands(); len(steps) != 1 || steps[0].Heading != "" {
		t.Errorf("got the steps\n%s\nwant one without a heading for vetted libraries alone", stepsText(steps))
	}
}

// A new project, with no repository named: also adding the other rules of a rule's group imports the group whole, so a
// fork of one of its rules needs a reason, and a group that isn't canonical is named by its ID.
func TestCheckoutForANewProjectAddsTheRestOfTheGroups(t *testing.T) {
	golang := CheckoutGroup{ID: "techs/golang", Name: "techs/golang"}
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectNew}, []CheckoutLibrary{{
		Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1, RestOfGroups: true,
		Groups: []CheckoutGroup{golang},
		Rules:  []CheckoutRule{checkoutRule(testingGroup, "keep-tests-independent"), checkoutRule(testingGroup, "name-tests")},
		Forks:  []CheckoutRule{checkoutRule(testingGroup, "cover-boundary-cases"), checkoutRule(goGroup, "return-errors")},
	}})

	assertCheckout(t, "new-project", checkout)
}

// A known project that imports one library already under its own name: add rule names the library by its repository,
// which trailguide finds that source by, a fork of a rule the source imports with its group gives a reason, a library
// with only a fork copies from its address too, and the guidance is built.
func TestCheckoutForAKnownProjectAddsToItsSources(t *testing.T) {
	target := CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Directory: ".trailguide", Sources: map[string]string{
		"fabricahq/public-rules": "team", "other/lib": "fabrica",
	}}
	checkout := NewCheckout(target, []CheckoutLibrary{
		{
			Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1,
			Groups: []CheckoutGroup{testingGroup},
			Rules:  []CheckoutRule{checkoutRule(goGroup, "return-errors")},
			Forks:  []CheckoutRule{checkoutRule(testingGroup, "keep-tests-independent")},
		},
		{
			Owner: "fabricahq", Name: "code-rules-test-library", Vetted: true, Release: 6,
			Forks: []CheckoutRule{checkoutRule(goGroup, "close-bodies")},
		},
	})

	assertCheckout(t, "known-project", checkout)
}

// A known project that still keeps its files in .code-rules/, from before Code Rules was renamed trailguide, which
// trailguide still reads, is told to point agents at the rules generated there.
func TestCheckoutForAKnownProjectNamesTheDirectoryItKeepsItsFilesIn(t *testing.T) {
	target := CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Directory: ".code-rules", Sources: map[string]string{
		"fabricahq/public-rules": "team",
	}}
	checkout := NewCheckout(target, []CheckoutLibrary{
		{Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1, Groups: []CheckoutGroup{testingGroup}},
	})

	for name, text := range map[string]string{"commands": stepsText(checkout.Commands()), "prompt": checkout.Prompt()} {
		if !strings.Contains(text, "tells agents to read .code-rules/RULES.md") || strings.Contains(text, ".trailguide") {
			t.Errorf("the %s name another directory than .code-rules:\n%s", name, text)
		}
	}
}

// Forks alone, from a library the project doesn't import, copy from its address and need no sync: the build after
// them makes the guidance, which agents then read.
func TestCheckoutOfForksAloneBuildsWithoutSyncing(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{{
		Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1,
		Forks: []CheckoutRule{checkoutRule(goGroup, "return-errors")},
	}})

	got := stepsText(checkout.Commands())

	want := "trailguide project fork rule https://github.com/fabricahq/public-rules.git:techs/go/return-errors@1.0.0\n\ntrailguide project build\n\n" +
		"# Then make sure AGENTS.md tells agents to read .trailguide/RULES.md, or .code-rules/RULES.md " +
		"if the project keeps its files in .code-rules/"
	if !strings.HasSuffix(got, want) || strings.Contains(got, "project sync") {
		t.Errorf("got\n%s\nwant it to end with\n%s\nand never sync", got, want)
	}
}

// trailguide 0.11.0 refuses a configuration of schema version 2 for every project command but sync, so a project that
// may have one, whether Skillmart knows nothing of it or knows it and only forks, moves it before the first project
// command that reads it, apart from setting up; a new project's init writes version 3.
func TestCheckoutMovesAProjectThatMayUseTrailGuideToTheCurrentConfigurationFirst(t *testing.T) {
	selects := CheckoutLibrary{Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1, Groups: []CheckoutGroup{goGroup}}
	forksOnly := CheckoutLibrary{Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1,
		Forks: []CheckoutRule{checkoutRule(goGroup, "return-errors")}}
	known := CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Sources: map[string]string{"fabricahq/public-rules": "team"}}
	for _, tc := range []struct {
		name         string
		target       CheckoutTarget
		library      CheckoutLibrary
		wantsMigrate bool
	}{
		{"an unknown project", CheckoutTarget{Mode: ProjectUnknown}, selects, true},
		{"a known project that only forks", known, forksOnly, true},
		{"a new project", CheckoutTarget{Mode: ProjectNew}, selects, false},
	} {
		checkout := NewCheckout(tc.target, []CheckoutLibrary{tc.library})
		for name, text := range map[string]string{"commands": stepsText(checkout.Commands()), "prompt": checkout.Prompt()} {
			migrate := strings.Index(text, "\ntrailguide project migrate\n")
			first := len(text)
			for _, m := range regexp.MustCompile(`trailguide (add|project [a-z]+)`).FindAllStringIndex(text, -1) {
				if command := text[m[0]:m[1]]; command != "trailguide project init" && command != "trailguide project migrate" {
					first = min(first, m[0])
				}
			}
			if tc.wantsMigrate && (migrate < 0 || migrate > first) || !tc.wantsMigrate && migrate >= 0 {
				t.Errorf("%s: want the migrate %v, before any project command but init, in the %s:\n%s",
					tc.name, tc.wantsMigrate, name, text)
			}
		}
	}
}

func TestCheckoutWithNothingToImportWritesNothing(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{{Owner: "a", Name: "b", Vetted: true}})

	if len(checkout.sources) != 0 || checkout.Commands() != nil || checkout.Prompt() != "" {
		t.Errorf("got %d sources, commands %q, prompt %q, want none", len(checkout.sources), checkout.Commands(), checkout.Prompt())
	}
}

// Each library gets an alias trailguide accepts, its owner's name without a trailing hq and its repository's name,
// whatever else the cart holds, distinct from every other source and from the known project's own; a name trailguide
// can't take starts with library-, and a name taken gets a number.
func TestCheckoutNamesEachSourceDistinctly(t *testing.T) {
	library := func(owner, name string) CheckoutLibrary {
		return CheckoutLibrary{Owner: owner, Name: name, Vetted: true, Release: 1, Groups: []CheckoutGroup{goGroup}}
	}
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectKnown, Sources: map[string]string{"x/y": "taken"}}, []CheckoutLibrary{
		library("fabricahq", "public-rules"),
		library("FabricaHQ", "Code.Rules"),
		library("Acme-Corp", "rules"),
		library("2fa", "rules"),
		library("local", "rules"),
		library("hq", ".trailguide"),
		library("taken", "rules"),
		library("x", "y"),
		library("solo", "a"),
	})
	var names []string
	for _, source := range checkout.sources {
		names = append(names, source.FullName()+" "+source.Alias)
	}
	want := []string{
		"fabricahq/public-rules fabrica-public-rules", "FabricaHQ/Code.Rules fabrica-code-rules", "Acme-Corp/rules acme-corp-rules",
		"2fa/rules library-2fa-rules", "local/rules local-rules", "hq/.trailguide trailguide", "taken/rules taken-rules",
		"x/y taken", "solo/a solo-a",
	}
	if !slices.Equal(names, want) {
		t.Errorf("got sources\n%q\nwant\n%q", names, want)
	}
}

// A known project's source that imports no library on GitHub, such as one that takes only a folder of a repository,
// keeps its name too, so the commands give a new source a number instead.
func TestCheckoutGivesNoNewSourceTheNameOfAProjectsOtherSource(t *testing.T) {
	library := CheckoutLibrary{Owner: "acme", Name: "rules", Release: 3, Commit: strings.Repeat("3", 40), SkillsKnown: true,
		Rules: []CheckoutRule{checkoutRule(goGroup, "return-errors")}}
	target := CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Sources: map[string]string{}, Names: []string{"acme-rules"}}

	commands := stepsText(NewCheckout(target, []CheckoutLibrary{library}).Commands())

	if !strings.Contains(commands, "acme-rules-2") || strings.Contains(commands, "add source acme-rules ") {
		t.Errorf("got commands\n%s\nwant acme/rules added as a new source acme-rules-2", commands)
	}
}

// The Commands tab's footnote names the latest release of the first vetted library a project would follow, one it
// imports groups or rules from, and holds it at that release's commit, since trailguide's update moves a release ref;
// an unvetted library is pinned already, and a library only forked from isn't followed.
func TestCheckoutPinExampleIsTheFirstVettedLibraryItImportsFrom(t *testing.T) {
	forked := CheckoutLibrary{Owner: "fabricahq", Name: "forked", Vetted: true, Release: 2, Forks: []CheckoutRule{checkoutRule(goGroup, "a")}}
	unvetted := CheckoutLibrary{Owner: "stranger", Name: "rules", Release: 3, SkillsKnown: true, Rules: []CheckoutRule{checkoutRule(goGroup, "b")}}
	followed := CheckoutLibrary{Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 6, Commit: strings.Repeat("6", 40),
		Groups: []CheckoutGroup{testingGroup}}

	pin, ok := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{forked, unvetted, followed}).PinExample()

	want := ReleasePin{Library: "fabricahq/public-rules", Release: 6, Commit: strings.Repeat("6", 40)}
	if !ok || pin != want || pin.Option() != "ref: "+strings.Repeat("6", 40) {
		t.Errorf("got %+v, %t, option %q, want fabricahq/public-rules at release 6", pin, ok, pin.Option())
	}
	if pin, ok := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{forked, unvetted}).PinExample(); ok {
		t.Errorf("got %+v, want none without a vetted library it imports from", pin)
	}
}

// A known project's source name reaches the commands as the visitor's GitHub account reported it, so a name trailguide
// wouldn't take, such as one holding a newline or shell syntax, is never written: the commands name the library by its
// repository, which trailguide finds the source by.
func TestCheckoutNeverWritesASourceNameTrailGuideWouldNotTake(t *testing.T) {
	for _, name := range []string{"fabrica\nprintf injected\n#", "$(touch pwned)", "a;b", "Fabrica", "local", ""} {
		target := CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Sources: map[string]string{"fabricahq/public-rules": name}}
		checkout := NewCheckout(target, []CheckoutLibrary{{
			Owner: "fabricahq", Name: "public-rules", Vetted: true, Release: 1,
			Groups: []CheckoutGroup{goGroup}, Forks: []CheckoutRule{checkoutRule(goGroup, "return-errors")},
		}})

		commands := stepsText(checkout.Commands())
		for _, text := range []string{commands, checkout.Prompt()} {
			if len(name) > len("local") && strings.Contains(text, name) {
				t.Errorf("%q: the texts hold it:\n%s", name, text)
			}
		}
		if !strings.Contains(commands, "trailguide add rule 'fabricahq/public-rules:techs/go/*'\n") {
			t.Errorf("%q: got commands\n%s\nwant the library named by its repository", name, commands)
		}
	}
}

// A new project's cart of skills alone installs each with trailguide add skill, and asks for a trailguide that has it.
func TestCheckoutInstallsSkillsAlone(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectNew, Repository: "acme/api"}, []CheckoutLibrary{
		{Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 15, Skills: []string{"skills/build", "skills/verify"}},
	})

	assertCheckout(t, "skills-only", checkout)
}

// Skills install before rules, and an unvetted library's skills are left out, since trailguide add skill can't pin a
// reviewed commit.
func TestCheckoutInstallsSkillsBeforeRulesAndOnlyFromVettedLibraries(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{
		{
			Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 15,
			Groups: []CheckoutGroup{goGroup}, Skills: []string{"skills/build"},
		},
		{Owner: "stranger", Name: "skills", Release: 2, Commit: strings.Repeat("2", 40), SkillsKnown: true, Skills: []string{"skills/sneaky"}},
	})

	assertCheckout(t, "skills-and-rules", checkout)
	if strings.Contains(checkout.Prompt(), "sneaky") {
		t.Errorf("the prompt installs an unvetted library's skill:\n%s", checkout.Prompt())
	}
}

// A library's required skills install with anything a project takes from it, so the prompt names them; a known
// project that imports the library has them already.
func TestCheckoutNamesTheSkillsALibraryRequires(t *testing.T) {
	library := CheckoutLibrary{Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 1, Skills: []string{"skills/build"},
		Required: []string{"skills/build", "skills/ship"}}

	prompt := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{library}).Prompt()

	if !strings.Contains(prompt, "- The skills the library requires, which install with anything taken from it: skills/ship\n") {
		t.Errorf("the prompt doesn't name the required skill:\n%s", prompt)
	}
	known := NewCheckout(CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Sources: map[string]string{"fabricahq/public-library": "fabrica"}}, []CheckoutLibrary{library})
	if strings.Contains(known.Prompt(), "requires") {
		t.Errorf("a known project's source names its required skills again:\n%s", known.Prompt())
	}
}

// A checkout leaves out an unvetted library whose review can't cover all that syncing it installs: one that requires
// skills, which install with its rules along with the skills they use, from wherever they live; one whose skills
// Skillmart can't read, as in a library schema before version 3; and one the known project imports already, at a
// commit the visitor may not have reviewed. Each text says so, and where to read it, and imports the rest.
func TestCheckoutLeavesOutUnvettedLibrariesItCantReviewWhole(t *testing.T) {
	vetted := CheckoutLibrary{Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 1, Groups: []CheckoutGroup{goGroup}}
	unvetted := func(name string) CheckoutLibrary {
		return CheckoutLibrary{Owner: "stranger", Name: name, Release: 3, Commit: strings.Repeat("3", 40), SkillsKnown: true,
			Rules: []CheckoutRule{checkoutRule(goGroup, "use-go")}}
	}
	requires, unread, imported, curated := unvetted("requires"), unvetted("unread"), unvetted("imported"), unvetted("curated")
	requires.Required = []string{"skills/setup"}
	unread.SkillsKnown = false
	curated.CuratedByVetted = true
	target := CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Sources: map[string]string{"stranger/imported": "stranger"}}

	checkout := NewCheckout(target, []CheckoutLibrary{vetted, requires, unread, imported, curated})

	prompt, commands := checkout.Prompt(), stepsText(checkout.Commands())
	for _, name := range []string{"requires", "unread", "imported", "curated"} {
		for text, want := range map[string]string{prompt: "Skillmart left out stranger/" + name, commands: "# Left out: stranger/" + name} {
			if !strings.Contains(text, want) || !strings.Contains(text, "https://github.com/stranger/"+name) {
				t.Errorf("a text doesn't say it left out stranger/%s, with where to read it:\n%s", name, text)
			}
		}
	}
	for _, leak := range []string{"skills/setup", "stranger/requires.git", "stranger/unread.git", "stranger/curated.git", "--ref", "mktemp", "sources.stranger"} {
		if strings.Contains(prompt+commands, leak) {
			t.Errorf("the texts import a library they leave out (%q):\n%s\n\n%s", leak, prompt, commands)
		}
	}
	if !strings.Contains(commands, "add rule 'fabricahq/public-library:") {
		t.Errorf("the commands leave out the vetted library too:\n%s", commands)
	}
	if left := checkout.LeftOut(); len(left) != 4 || !strings.HasPrefix(left["stranger/imported"], "acme/api imports it already") ||
		!strings.HasPrefix(left["stranger/curated"], "a library Skillmart vets curates skills from it") {
		t.Errorf("LeftOut = %q, want the four libraries with why", left)
	}
	if only := NewCheckout(target, []CheckoutLibrary{unread}); only.Prompt() != "" || only.Commands() != nil || len(only.LeftOut()) != 1 {
		t.Errorf("a checkout that leaves out every library has texts:\n%s", only.Prompt())
	}
}

// A project Skillmart doesn't know may take an unvetted library already, at a commit nobody reviewed, so the texts say
// to leave it out then, rather than add its rules to that source.
func TestCheckoutTellsAnUnknownProjectNotToAddToAnUnvettedSourceItHas(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{{
		Owner: "stranger", Name: "rules", Release: 3, Commit: strings.Repeat("3", 40), SkillsKnown: true,
		Rules: []CheckoutRule{checkoutRule(goGroup, "use-go")},
	}})

	if commands := stepsText(checkout.Commands()); !strings.Contains(commands, "# If the project takes stranger/rules already, don't run this or add to that source:") {
		t.Errorf("the commands don't say to leave the library out:\n%s", commands)
	}
	if prompt := checkout.Prompt(); !strings.Contains(prompt, "leave out a library Skillmart hasn't vetted if the project takes it already") {
		t.Errorf("the prompt doesn't say to leave the library out:\n%s", prompt)
	}
}

// No skill ID that a shell, YAML, or the prompt would misread reaches the texts: a library's own skill IDs are checked
// at ingest, but a curated one names another repository's skill, so checkout leaves out any ID it couldn't name as it
// is, and still quotes each word it writes.
func TestCheckoutLeavesOutSkillIDsItCantNameSafely(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectKnown, Repository: "acme/api", Sources: map[string]string{"fabricahq/public-library": "fabrica"}}, []CheckoutLibrary{{
		Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 1,
		Skills:   []string{"skills/x';rm -rf ~;'", "pstack:skills/a b", "pstack:skills/#c", "pstack:skills/d: e", "pstack:skills/correct", "src:.claude/skills/review", "src:../skills/up"},
		Required: []string{"upstream:skills/x y"},
	}})

	text := checkout.Prompt() + stepsText(checkout.Commands())
	for _, bad := range []string{"rm -rf", "a b", "#c", "d: e", "x y", "../"} {
		if strings.Contains(text, bad) {
			t.Errorf("the texts name the skill ID with %q:\n%s", bad, text)
		}
	}
	for _, good := range []string{"fabricahq/public-library:pstack:skills/correct", "fabricahq/public-library:src:.claude/skills/review"} {
		if !strings.Contains(text, good) {
			t.Errorf("the texts leave out a curated skill they can name, %s:\n%s", good, text)
		}
	}
	fresh := NewCheckout(CheckoutTarget{Mode: ProjectNew}, []CheckoutLibrary{{
		Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 1, Groups: []CheckoutGroup{goGroup},
		Required: []string{"skills/setup", "upstream:skills/x y"},
	}})
	if prompt := fresh.Prompt(); !strings.Contains(prompt, "install with anything taken from it: skills/setup\n") || strings.Contains(prompt, "x y") {
		t.Errorf("a new source's required skills aren't filtered:\n%s", prompt)
	}
	if got := shellWord("a'b c"); got != `'a'"'"'b c'` {
		t.Errorf("shellWord quotes a'b c as %s", got)
	}
}

// A checkout of one skill names it in the singular throughout.
func TestCheckoutOfOneSkillSpeaksOfIt(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectNew}, []CheckoutLibrary{{
		Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 1, Skills: []string{"skills/build"},
	}})
	prompt := checkout.Prompt()
	for _, want := range []string{"then add this skill.", "# Add your skill\n", "The skill moves to newer versions"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, prompt)
		}
	}
	for _, plural := range []string{"these skills", "your skills", "skills move"} {
		if strings.Contains(prompt, plural) {
			t.Errorf("the prompt says %q:\n%s", plural, prompt)
		}
	}
}

// A project that may take the library already needs no other command: add skill finds the source the project has for
// the library's repository, or adds one.
func TestCheckoutOfOneSkillForAnUnknownProjectNamesItsLibraryByRepository(t *testing.T) {
	checkout := NewCheckout(CheckoutTarget{Mode: ProjectUnknown}, []CheckoutLibrary{{
		Owner: "fabricahq", Name: "public-library", Vetted: true, Release: 1, Skills: []string{"skills/build"},
	}})

	commands := stepsText(checkout.Commands())
	if !strings.HasSuffix(commands, "\n# Add your skill\ntrailguide add skill fabricahq/public-library:skills/build") ||
		strings.Contains(commands, "config.yaml instead") {
		t.Errorf("the commands don't add the one skill by its library's repository:\n%s", commands)
	}
}
