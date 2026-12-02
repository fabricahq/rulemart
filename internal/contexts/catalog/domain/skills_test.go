package domain

import (
	"slices"
	"strings"
	"testing"
)

// schemaThreeManifest is a library schema 3 library.yaml: one forked skill from a source, and a curated skill from it
// that the library recommends under an alias.
const schemaThreeManifest = `schemaVersion: 3
name: example
license:
  spdxExpression: MIT
  file: LICENSE.md
  notices: []
sources:
  upstream:
    repository: https://github.com/acme/skills.git
    ref: 0123456789abcdef0123456789abcdef01234567
skills:
  recommended:
    - skills/build
    - upstream:skills/correct
  aliases:
    upstream:skills/correct: acme-correct
  forks:
    skills/verify:
      from: upstream:skills/verify
      basedOn: "0123456789abcdef0123456789abcdef01234567"
      reason: Work in any agent harness.
`

// skillFile returns a SKILL.md for name, described as description, with metadata lines.
func skillFile(name, description, metadata string) string {
	return "---\nname: " + name + "\ndescription: " + description + "\nmetadata:\n" + metadata + "---\n\n# " + name + "\n"
}

// schemaThreeRelease returns release 1 of a schema 3 library with a standalone skill that uses the curated one and a
// rule, and a stack of one forked skill.
func schemaThreeRelease(t *testing.T) ReleaseSnapshot {
	t.Helper()
	return schemaThreeReleaseWith(t, func(files) {})
}

// schemaThreeReleaseWith returns schemaThreeRelease with change made to its files.
func schemaThreeReleaseWith(t *testing.T, change func(files)) ReleaseSnapshot {
	t.Helper()
	f := schemaThreeFiles()
	change(f)
	return snapshot(t, 1, `schemaVersion: 1
release: 1
rules: {techs/go/return-errors: 1.0.0}
changes: {techs/go/return-errors: {change: new, summaries: [Add the rule.]}}
libraryFiles: [library.yaml]
skills:
  versions: {skills/build: 1.0.0, skills/verify: 1.0.0}
  changes:
    skills/build: {change: new, summaries: [Add the skill.]}
    skills/verify: {change: new, summaries: [Fork the skill.]}
`, f)
}

// schemaThreeFiles returns the files of schemaThreeRelease.
func schemaThreeFiles() files {
	return files{
		".trailguide/library.yaml":        schemaThreeManifest,
		"LICENSE.md":                      "MIT License\n",
		"rules/techs/go/_group.yaml":      group("Go"),
		"rules/techs/go/return-errors.md": rule("Return errors", "Return errors instead of panicking."),
		"skills/src/skills/build/SKILL.md": skillFile("build", "Build one slice of work.",
			"  trailguide-skill-type: playbook\n  trailguide-skills-used: |\n    upstream:skills/correct\n  trailguide-rules-used: |\n    techs/go/return-errors\n"),
		"skills/src/skills/build/README.md":                     "# Build\n\nShips one slice at a time.\n",
		"skills/src/stacks/verification/README.md":              "# Verification\n\nProve the work on the real app.\n",
		"skills/src/stacks/verification/skills/verify/SKILL.md": skillFile("verify", "Verify the app.", "  trailguide-skill-type: review\n"),
		"skills/dist/build/SKILL.md": skillFile("build", "Build one slice of work.",
			"  trailguide-skill-type: playbook\n  trailguide-skills-used: |\n    upstream:skills/correct\n  trailguide-rules-used: |\n    techs/go/return-errors\n"),
		"skills/dist/verify/SKILL.md": skillFile("verify", "Verify the app.", "  trailguide-skill-type: review\n"),
	}
}

// A schema 3 library's skills are its own, standalone or in a stack, with their versions, what they use, and the fork
// they came from, and the skills it curates from other repositories.
func TestAssembleReadsASchemaThreeLibrarysSkillsAndStacks(t *testing.T) {
	lib, err := Assemble(repo, []ReleaseSnapshot{schemaThreeRelease(t)}, limits, markup{})
	if err != nil {
		t.Fatal(err)
	}

	if len(lib.Stacks) != 1 || lib.Stacks[0].Name != "verification" || lib.Stacks[0].Title != "Verification" ||
		lib.Stacks[0].Summary != "Prove the work on the real app." {
		t.Fatalf("stacks = %+v, want the verification stack with its README's title and summary", lib.Stacks)
	}
	var names []string
	for _, s := range lib.Skills {
		names = append(names, s.Name)
	}
	if want := []string{"acme-correct", "build", "verify"}; !slices.Equal(names, want) {
		t.Fatalf("skills = %v, want %v", names, want)
	}
	correct, build, verify := lib.Skills[0], lib.Skills[1], lib.Skills[2]
	if build.ID != "skills/build" || build.Stack != "" || build.Level != LevelRecommended || build.Type != "playbook" ||
		build.Version != "1.0.0" || build.Title != "Build" || !slices.Equal(build.Uses, []string{"upstream:skills/correct"}) ||
		!slices.Equal(build.Rules, []string{"techs/go/return-errors"}) || build.Fork != nil {
		t.Errorf("build = %+v", build)
	}
	if verify.Stack != "verification" || verify.Type != "review" || verify.Fork == nil ||
		verify.Fork.Repository != "https://github.com/acme/skills.git" || verify.Fork.Folder != "skills/verify" ||
		verify.Fork.Reason != "Work in any agent harness." {
		t.Errorf("verify = %+v, want a fork of acme/skills in the verification stack", verify)
	}
	if !correct.IsCurated() || correct.ID != "upstream:skills/correct" || correct.Level != LevelRecommended ||
		correct.Upstream == nil || correct.Upstream.Repository != "https://github.com/acme/skills.git" ||
		correct.Upstream.Folder != "skills/correct" {
		t.Errorf("acme-correct = %+v, want the curated skill from acme/skills", correct)
	}
	if len(build.History) != 1 || build.History[0].Version != "1.0.0" || build.History[0].Release != 1 {
		t.Errorf("build's history = %+v, want 1.0.0 in release 1", build.History)
	}
}

// A source that takes one folder of its repository names its skills from that folder, so the origins Skillmart links
// to on GitHub are the skills' folders in the repository, and each origin keeps the folder the source takes.
func TestAssembleFindsSkillsInASourcesFolder(t *testing.T) {
	release := schemaThreeReleaseWith(t, func(f files) {
		f[".trailguide/library.yaml"] = strings.Replace(schemaThreeManifest,
			"    ref: 0123456789abcdef0123456789abcdef01234567\n",
			"    ref: 0123456789abcdef0123456789abcdef01234567\n    path: plugins/acme\n", 1)
	})
	lib, err := Assemble(repo, []ReleaseSnapshot{release}, limits, markup{})
	if err != nil {
		t.Fatal(err)
	}

	correct, verify := lib.Skills[0], lib.Skills[2]
	if correct.ID != "upstream:skills/correct" || correct.Upstream == nil ||
		correct.Upstream.Folder != "plugins/acme/skills/correct" || correct.Upstream.Path != "plugins/acme" {
		t.Errorf("acme-correct = %+v, want upstream:skills/correct from plugins/acme/skills/correct", correct)
	}
	if verify.Fork == nil || verify.Fork.Folder != "plugins/acme/skills/verify" || verify.Fork.Path != "plugins/acme" {
		t.Errorf("verify's fork = %+v, want plugins/acme/skills/verify", verify.Fork)
	}
}

func TestSkillCartKey(t *testing.T) {
	key := SkillCartKey("acme/lib", "build")
	item, err := ParseCartKey(key)
	if err != nil || item.Kind != CartSkill || item.FullName() != "acme/lib" || item.Path != "build" || item.Key() != key {
		t.Errorf("ParseCartKey(%q) = %+v, %v", key, item, err)
	}
	for _, bad := range []string{"skill::acme/lib::", "skill::acme/lib::../x", "skill::acme/lib::a/b"} {
		if _, err := ParseCartKey(bad); err == nil || !strings.Contains(err.Error(), "not a cart item") {
			t.Errorf("ParseCartKey(%q) = %v, want ErrNotCartItem", bad, err)
		}
	}
}

// A skill's folder name becomes its ID in the commands checkout writes, so a name the Agent Skills standard refuses
// fails ingestion, as does a skill whose built SKILL.md is missing, which trailguide library check refuses, and a
// required skill with no source.
func TestAssembleRefusesASkillItCantInstall(t *testing.T) {
	for name, change := range map[string]func(files){
		"a name with a space": func(f files) {
			f["skills/src/skills/build it/SKILL.md"] = skillFile("build it", "Build.", "")
			f["skills/dist/build it/SKILL.md"] = skillFile("build it", "Build.", "")
		},
		"a name with a shell quote": func(f files) {
			f["skills/src/skills/x'y/SKILL.md"] = skillFile("x'y", "Build.", "")
			f["skills/dist/x'y/SKILL.md"] = skillFile("x'y", "Build.", "")
		},
		"no built SKILL.md": func(f files) { delete(f, "skills/dist/verify/SKILL.md") },
		// trailguide would install it from skills/dist/, though Skillmart records no skill for checkout to review.
		"a required skill built without its source": func(f files) {
			f[".trailguide/library.yaml"] = strings.Replace(schemaThreeManifest, "skills:\n", "skills:\n  required:\n    - skills/hidden\n", 1)
			f["skills/dist/hidden/SKILL.md"] = skillFile("hidden", "Hidden.", "")
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Assemble(repo, []ReleaseSnapshot{schemaThreeReleaseWith(t, change)}, limits, markup{}); err == nil {
				t.Fatal("assembled the library")
			}
		})
	}
}
