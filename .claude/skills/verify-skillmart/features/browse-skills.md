# Browse skills

A visitor finds skills from the home page's Skills section or the `/skills` catalog: one list of every vetted
library's skills beside filters by library and by level (Required, Recommended, Available, Dependency). Stacks have
their own list at `/stacks`.

## Sub-features

- `browse-home` the home page features stacks, then standalone skills, with a link to the full catalog.
- `browse-catalog` `/skills` lists every skill, by level (Required, Recommended, Available, Dependency) then title, each row naming its library and stack, with a count.
- `browse-filter` ticking a library or level keeps only its skills; each checkbox counts what it would show, and
  `Clear filters` drops them.
- `browse-stacks` `/stacks` lists every stack as a card with its count, summary, and library.
- `browse-unvetted` the `Include unvetted libraries` checkbox shows only while a listing names an unvetted library,
  and adds those libraries' skills.
- `browse-open` a stack or skill in any list opens its page.

## How to get to it (user POV)

- Choose `Skills` or `Stacks` in the header's navigation on any page.
- Choose `Browse all skills →` in the home page's Skills section.
- Choose a stack or skill card on the home page.
- Type `/skills` or `/stacks` in the address bar.

## Driving it with control-skillmart

Preconditions:

- A healthy instance whose library publishes skills and a stack (see the index's baseline).
- A signed-out visitor on `/`: run `control-skillmart setup fresh-visitor`.

- **Home section.** Read the home page. Run `control-skillmart browser snapshot --within-role main`. It shows
  `heading "Skills" [level=2]`, `link "Browse all skills →"`, a `heading "Stacks"` with a `Verification` stack card
  that gives its skill count (`2 skills`) and summary, and a `heading "Standalone skills"` with skill cards such as
  `Build`.
- **Open the catalog from the header.** Run
  `control-skillmart browser click --role link --name Skills --within-role navigation --within-name Skillmart`. The
  address is `/skills` and the snapshot shows `heading "Skills" [level=1]`, a `form "Filters"` with a `Libraries`
  group (`public-library` and its count) and a `Level` group whose options each say what the level means, and the
  results, `N skills`, one row per skill naming its library and, for a stack's skill, `Verification stack`.
- **Filter.** Run `control-skillmart browser click --role checkbox --name Recommended --contains`. The address gains
  `?level=recommended`, the count reads `N skills of M`, every row shows a `Recommended` badge, and `Clear filters`
  appears. Click it; the address is `/skills` again.
- **Stacks.** Run `control-skillmart browser click --role link --name Stacks --within-role navigation --within-name Skillmart`.
  The address is `/stacks` and the snapshot shows `heading "Stacks" [level=1]` and a card per stack, such as
  `Verification 2 skills`.
- **Open a stack.** Run `control-skillmart browser click --role link --name "Verification 2 skills" --contains`. The
  address is `/fabricahq/public-library/stacks/verification` and the heading reads `Verification`.
- **Proof.** On `/skills`, run `control-skillmart browser screenshot --full --label catalog`. The screenshot shows the
  filters beside the list.

Automated tests: `TestSkillsPageListsEverySkillBesideFilters`, `TestSkillsPageFiltersByLibraryAndLevel`,
`TestStacksPageListsEveryStack`, and `TestListsOfferUnvettedLibrariesOnlyWhileOneIsListed` in
`internal/platform/web/navigation_test.go`; `TestHomeFeaturesStacksThenStandaloneSkillsThenRules` in
`internal/platform/web/skills_test.go` covers the home section.

## Gotchas

- A catalog with no ingested skills renders a valid page with no skills; `up` refuses that instance, so a passing
  doctor means skills exist.
- Card links' accessible names are the whole card: in the catalog, title, ID, badges, description, and library
  (`Build build Recommended ...`). Use `--contains` with the start of the name, such as `--name "Build build"
  --contains`.
- With no unvetted library listed, the `Include unvetted libraries` checkbox is absent by design; prove it only with a
  listed library (see CONTRIBUTING.md on `/me/add`).
- The filters submit as soon as a box changes (filters.js); without scripts they show `Apply filters`.
