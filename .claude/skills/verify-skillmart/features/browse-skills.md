# Browse skills

A visitor finds skills from the home page's Skills section or the `/skills` catalog, which groups each vetted
library's skills into its stacks, its standalone skills, and the skills it curates from other libraries, and can
include unvetted libraries in the list.

## Sub-features

- `browse-home` the home page features stacks, then standalone skills, with a link to the full catalog.
- `browse-catalog` `/skills` lists each library with its stacks, standalone skills, and curated skills, with counts.
- `browse-unvetted` the `Include unvetted libraries` checkbox adds listed but unvetted libraries to the catalog.
- `browse-open` a stack or skill in either list opens its page.

## How to get to it (user POV)

- Choose `Skills` in the header's navigation on any page.
- Choose `Browse all skills →` in the home page's Skills section.
- Choose a stack or skill card on the home page.
- Type `/skills` in the address bar.

## Driving it with control-skillmart

Preconditions:

- A healthy instance whose library publishes skills and a stack (see the index's baseline).
- A signed-out visitor on `/`: run `control-skillmart setup fresh-visitor`.

- **Home section.** Read the home page. Run `control-skillmart browser snapshot --within-role main`. It shows
  `heading "Skills" [level=2]`, `link "Browse all skills →"`, a `heading "Stacks"` with a `Verification` stack card
  that gives its skill count (`2 skills`) and summary, and a `heading "Standalone skills"` with skill cards such as
  `Build`. The visitor can tell what a stack is from `Stacks are collections of skills.` and which library each card
  comes from, from the library name in its footer.
- **Open the catalog from the header.** Run
  `control-skillmart browser click --role link --name Skills --within-role navigation --within-name Skillmart`. The
  address is `/skills` and the snapshot shows `heading "Skills for your coding agent" [level=1]` and a
  `region "public-library"` with `14 skills`.
- **Read the catalog's groups.** Run `control-skillmart browser snapshot --within-role region --within-name public-library`.
  It shows a `link "STACK Verification 2 skills ›"` followed by its two skills, `heading "STANDALONE SKILLS · 4"`, and
  `heading "CURATED FROM OTHER LIBRARIES · 8"`. The counts add up to the library's total, and the visitor can tell a
  curated skill installs from another repository.
- **Include unvetted libraries.** Run `control-skillmart browser click --role checkbox --name "Include unvetted libraries"`.
  The address gains `?unvetted=1`, the checkbox reads `[checked]`, and the list still shows the vetted library.
- **Open a stack.** Run `control-skillmart browser click --role link --name "STACK Verification 2 skills ›"`. The
  address is `/fabricahq/public-library/stacks/verification` and the heading reads `Verification`.
- **Home entry.** Run `control-skillmart browser open /` and
  `control-skillmart browser click --role link --name "Browse all skills →"`. The address is `/skills`.
- **Proof.** On `/skills`, run `control-skillmart browser screenshot --full --label catalog`. The screenshot shows the
  header, the catalog heading, and the library's stacks and skills.

Automated tests: `TestHomeFeaturesStacksThenStandaloneSkillsThenRules` in
`internal/platform/web/skills_test.go` covers the home section. No test requests the `/skills` catalog, so its
groups, counts, and unvetted opt-in are proven only by this recipe; report that gap with any catalog finding.

## Gotchas

- A catalog with no ingested skills renders a valid page with no skills; `up` refuses that instance, so a passing
  doctor means skills exist.
- Card links' accessible names are the whole card, and what that holds differs by page: in the catalog, title, ID,
  badges, and description (`Build build Recommended ...`); on the home page, title, description, and library
  (`Build Build one planned ...`). Use `--contains` with the start of the name, such as `--name "Build build"
  --contains`, rather than the full text, and read the snapshot when a page's cards changed.
- In the catalog, `Verification` alone matches the stack card and its skills; name the stack card by its
  `STACK Verification` text or narrow with `--within-role region`. On the home page the stack card is the only
  `Verification` link, since it counts its skills without naming them.
- With only vetted libraries in the catalog, the unvetted checkbox changes nothing visible but the address and its
  checked state; prove the unvetted list itself only with a listed library (see CONTRIBUTING.md on `/me/add`).
