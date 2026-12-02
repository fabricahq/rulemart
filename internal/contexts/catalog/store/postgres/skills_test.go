package postgres_test

import (
	"context"
	"slices"
	"testing"

	"github.com/fabricahq/skillmart/internal/contexts/catalog/domain"
)

// withSkills returns lib with a stack of one forked skill, a standalone skill that uses a curated one, and the curated
// skill.
func withSkills(lib domain.Library) domain.Library {
	upstream := domain.SkillOrigin{Source: "upstream", Repository: "https://github.com/acme/skills.git", Folder: "skills/verify", Ref: "abc", Reason: "Any harness."}
	lib.Stacks = []domain.Stack{{Name: "verification", Title: "Verification", Summary: "Prove it.", HTML: "<p>Prove it.</p>",
		Overview: &domain.Overview{Tagline: "Prove it works.", HTML: "<p>Prove the work.</p>", Commit: "abc"}}}
	lib.Skills = []domain.Skill{
		{Name: "acme-correct", ID: "upstream:skills/correct", Level: domain.LevelRecommended, Title: "acme-correct",
			Upstream: &domain.SkillOrigin{Source: "upstream", Repository: "https://github.com/acme/skills.git", Folder: "skills/correct", Ref: "abc"}},
		{Name: "build", ID: "skills/build", Level: domain.LevelRecommended, Title: "Build", Description: "Build it.", Type: "playbook",
			Version: "2.0.1", Uses: []string{"upstream:skills/correct"}, Rules: []string{"techs/go/return-errors"},
			History:     []domain.SkillVersion{{Version: "2.0.1", Release: 1, Change: "new", Summaries: []string{"Add the skill."}}},
			OpeningHTML: "<p>Build.</p>",
			Overview: &domain.Overview{Tagline: "Ship slices.", Summary: "Slices.", Cover: "skills/src/skills/build/media/p.png",
				Video:   &domain.OverviewVideo{File: "skills/src/skills/build/media/v.mp4", Poster: "skills/src/skills/build/media/p.png"},
				Gallery: []domain.OverviewImage{{File: "skills/src/skills/build/media/g.png", Alt: "G"}}, ShowsImages: true,
				HTML: "<p>Ship each slice.</p>", Commit: "abc"}},
		{Name: "verify", ID: "skills/verify", Stack: "verification", Level: domain.LevelAvailable, Title: "Verify", Version: "1.0.0", Fork: &upstream},
	}
	return lib
}

// A library's stacks and skills read back as they were written, and a skill a later ingestion drops is gone.
func TestLibrarySkillsReadBackWhatReplaceLibraryWrote(t *testing.T) {
	s, _ := newStore(t)
	lib := withSkills(goRules(1, current("techs/go/return-errors", added(1))))
	replace(t, s, lib)

	page, err := s.LibrarySkills(context.Background(), vetted, "example", "rules")
	if err != nil {
		t.Fatal(err)
	}
	if page.Library.Skills != 3 || len(page.Stacks) != 1 || page.Stacks[0].Title != "Verification" {
		t.Fatalf("page = %+v", page)
	}
	var names []string
	for _, sk := range page.Skills {
		names = append(names, sk.Name)
	}
	if !slices.Equal(names, []string{"acme-correct", "build", "verify"}) {
		t.Fatalf("skills = %v", names)
	}
	correct, build, verify := page.Skills[0], page.Skills[1], page.Skills[2]
	if !correct.IsCurated() || correct.Upstream.Folder != "skills/correct" {
		t.Errorf("acme-correct = %+v", correct)
	}
	if !slices.Equal(build.Uses, lib.Skills[1].Uses) || !slices.Equal(build.Rules, lib.Skills[1].Rules) || len(build.History) != 1 ||
		build.History[0].Summaries[0] != "Add the skill." {
		t.Errorf("build = %+v", build)
	}
	if verify.Fork == nil || verify.Fork.Reason != "Any harness." || verify.Stack != "verification" || verify.Overview != nil {
		t.Errorf("verify = %+v", verify)
	}
	if o := build.Overview; o == nil || o.Tagline != "Ship slices." || o.Video == nil || o.Video.File != "skills/src/skills/build/media/v.mp4" ||
		len(o.Gallery) != 1 || !o.ShowsImages || o.HTML != "<p>Ship each slice.</p>" || o.Commit != "abc" || build.OpeningHTML != "<p>Build.</p>" {
		t.Errorf("build's overview = %+v, opening %q", build.Overview, build.OpeningHTML)
	}
	if o := page.Stacks[0].Overview; o == nil || o.Tagline != "Prove it works." {
		t.Errorf("the stack's overview = %+v", o)
	}
	if page.RuleTitles["techs/go/return-errors"] == "" {
		t.Errorf("rule titles = %v, want the title of the rule build applies", page.RuleTitles)
	}

	all, err := s.AllSkills(context.Background(), vetted, false)
	if err != nil || len(all) != 3 || all[2].StackTitle != "Verification" || all[2].Skill.Fork == nil || all[2].Skill.Fork.Reason != "Any harness." {
		t.Fatalf("AllSkills = %+v, %v", all, err)
	}
	// Lists read a page's summary and video, never its body.
	if o := all[1].Skill.Overview; o == nil || o.Summary != "Slices." || o.Video == nil || o.HTML != "" {
		t.Errorf("AllSkills' build overview = %+v, want its summary and video without its body", o)
	}

	lib.Skills, lib.Stacks = lib.Skills[1:2], nil
	replace(t, s, lib)
	page, err = s.LibrarySkills(context.Background(), vetted, "example", "rules")
	if err != nil || len(page.Skills) != 1 || len(page.Stacks) != 0 {
		t.Fatalf("after dropping skills: %+v, %v", page, err)
	}
}

// Checkout reads the skills of the libraries a cart names.
func TestCartLibrariesHoldTheLibrarysSkills(t *testing.T) {
	s, _ := newStore(t)
	replace(t, s, withSkills(goRules(1, current("techs/go/return-errors", added(1)))))

	libs, err := s.CartLibraries(context.Background(), vetted, []domain.CartItem{{Owner: "example", Name: "rules", Kind: domain.CartSkill, Path: "build"}})
	if err != nil || len(libs) != 1 {
		t.Fatalf("CartLibraries = %+v, %v", libs, err)
	}
	var ids []string
	for _, sk := range libs[0].Skills {
		ids = append(ids, sk.ID)
	}
	if !slices.Equal(ids, []string{"upstream:skills/correct", "skills/build", "skills/verify"}) || libs[0].Skills[1].Version != "2.0.1" {
		t.Errorf("skills = %+v", libs[0].Skills)
	}
}

// A library's page and the cart say whether Skillmart reads the skills of its latest release, which it does in library
// schema version 3's layout, and which skills it requires, which install with anything taken from it.
func TestLibrariesSayWhichSkillsTheyRequireOnceSkillmartReadsThem(t *testing.T) {
	s, _ := newStore(t)
	lib := withSkills(goRules(2, current("techs/go/return-errors", added(1))))
	lib.Skills[1].Level = domain.LevelRequired
	replace(t, s, lib)

	page, err := s.LibrarySkills(context.Background(), vetted, "example", "rules")
	if err != nil || page.Library.SkillsKnown {
		t.Fatalf("a library in another layout says Skillmart reads its skills: %+v, %v", page.Library, err)
	}

	lib.Releases[1].Layout = domain.RulesLayout
	replace(t, s, lib)
	page, err = s.LibrarySkills(context.Background(), vetted, "example", "rules")
	if err != nil || !page.Library.SkillsKnown || !slices.Equal(page.Library.RequiredSkills, []string{"skills/build"}) {
		t.Errorf("library = %+v, %v; want its skills read, requiring skills/build", page.Library, err)
	}
	libs, err := s.CartLibraries(context.Background(), vetted, []domain.CartItem{{Owner: "example", Name: "rules", Kind: domain.CartSkill, Path: "build"}})
	if err != nil || len(libs) != 1 || !libs[0].SkillsKnown {
		t.Errorf("CartLibraries = %+v, %v; want the library's skills read", libs, err)
	}
}

// A library and the cart say whether a library Skillmart vets curates skills from it, matching the curated skill's
// origin to the library's repository whatever form of its address the curator wrote.
func TestLibrariesSayWhetherAVettedLibraryCuratesFromThem(t *testing.T) {
	s, _ := newStore(t)
	replace(t, s, withSkills(goRules(1, current("techs/go/return-errors", added(1)))))
	acme := goRules(1, current("techs/go/return-errors", added(1)))
	acme.Repository.ID, acme.Repository.Owner, acme.Repository.Name = "8", "Acme", "skills"
	replace(t, s, acme)

	acmeKey := domain.LibraryKey{Host: domain.GitHub, RepositoryID: "8"}
	for _, tc := range []struct {
		vetted []domain.LibraryKey
		want   bool
	}{{append([]domain.LibraryKey{acmeKey}, vetted...), true}, {[]domain.LibraryKey{acmeKey}, false}} {
		libs, err := s.CartLibraries(context.Background(), tc.vetted, []domain.CartItem{{Owner: "Acme", Name: "skills", Kind: domain.CartRule, Path: "techs/go/return-errors"}})
		if err != nil || len(libs) != 1 || libs[0].CuratedByVetted != tc.want {
			t.Errorf("with vetted %v, CartLibraries = %+v, %v, want CuratedByVetted %v", tc.vetted, libs, err, tc.want)
		}
		page, err := s.LibrarySkills(context.Background(), tc.vetted, "Acme", "skills")
		if err != nil || page.Library.CuratedByVetted != tc.want {
			t.Errorf("with vetted %v, the library = %+v, %v, want CuratedByVetted %v", tc.vetted, page.Library, err, tc.want)
		}
	}
	libs, err := s.CartLibraries(context.Background(), append([]domain.LibraryKey{acmeKey}, vetted...), []domain.CartItem{{Owner: "example", Name: "rules", Kind: domain.CartSkill, Path: "build"}})
	if err != nil || len(libs) != 1 || libs[0].CuratedByVetted {
		t.Errorf("CartLibraries = %+v, %v, want example/rules not curated from", libs, err)
	}
}

// A library Skillmart vets that curates skills from one folder of a library's repository doesn't count as curating
// from the library: trailguide overrides a curated source only with a project source of the same repository and
// folder, and a checkout's source for the library takes the whole repository.
func TestLibrariesAreNotCuratedFromWhenAVettedLibraryCuratesFromAFolderOfTheirRepository(t *testing.T) {
	s, _ := newStore(t)
	lib := withSkills(goRules(1, current("techs/go/return-errors", added(1))))
	lib.Skills[0].Upstream.Path, lib.Skills[0].Upstream.Folder = "plugins/acme", "plugins/acme/skills/correct"
	replace(t, s, lib)
	acme := goRules(1, current("techs/go/return-errors", added(1)))
	acme.Repository.ID, acme.Repository.Owner, acme.Repository.Name = "8", "Acme", "skills"
	replace(t, s, acme)

	acmeKey := domain.LibraryKey{Host: domain.GitHub, RepositoryID: "8"}
	both := append([]domain.LibraryKey{acmeKey}, vetted...)
	libs, err := s.CartLibraries(context.Background(), both, []domain.CartItem{{Owner: "Acme", Name: "skills", Kind: domain.CartRule, Path: "techs/go/return-errors"}})
	if err != nil || len(libs) != 1 || libs[0].CuratedByVetted {
		t.Errorf("CartLibraries = %+v, %v, want acme/skills not curated from", libs, err)
	}
	page, err := s.LibrarySkills(context.Background(), both, "Acme", "skills")
	if err != nil || page.Library.CuratedByVetted {
		t.Errorf("the library = %+v, %v, want it not curated from", page.Library, err)
	}
	curator, err := s.LibrarySkills(context.Background(), vetted, "example", "rules")
	if err != nil {
		t.Fatal(err)
	}
	if correct := curator.Skills[0]; correct.Upstream == nil || correct.Upstream.Path != "plugins/acme" {
		t.Errorf("acme-correct = %+v, want it curated from the plugins/acme folder", correct)
	}
	all, err := s.AllSkills(context.Background(), vetted, false)
	if err != nil || len(all) != 3 || all[0].Skill.Upstream == nil || all[0].Skill.Upstream.Path != "plugins/acme" {
		t.Errorf("AllSkills = %+v, %v, want acme-correct curated from the plugins/acme folder", all, err)
	}
}

// A curated skill whose folder doesn't sit in the folder its row records, as a release that predates origin_path leaves
// a row when it moves the source to the whole repository, still counts as curated from the whole repository.
func TestLibrariesAreCuratedFromWhenACuratedSkillsFolderIsOutsideItsRecordedSourceFolder(t *testing.T) {
	s, _ := newStore(t)
	lib := withSkills(goRules(1, current("techs/go/return-errors", added(1))))
	lib.Skills[0].Upstream.Path = "plugins/acme"
	replace(t, s, lib)
	acme := goRules(1, current("techs/go/return-errors", added(1)))
	acme.Repository.ID, acme.Repository.Owner, acme.Repository.Name = "8", "Acme", "skills"
	replace(t, s, acme)

	both := append([]domain.LibraryKey{{Host: domain.GitHub, RepositoryID: "8"}}, vetted...)
	libs, err := s.CartLibraries(context.Background(), both, []domain.CartItem{{Owner: "Acme", Name: "skills", Kind: domain.CartRule, Path: "techs/go/return-errors"}})
	if err != nil || len(libs) != 1 || !libs[0].CuratedByVetted {
		t.Errorf("CartLibraries = %+v, %v, want acme/skills curated from", libs, err)
	}
	page, err := s.LibrarySkills(context.Background(), both, "Acme", "skills")
	if err != nil || !page.Library.CuratedByVetted {
		t.Errorf("the library = %+v, %v, want it curated from", page.Library, err)
	}
}
