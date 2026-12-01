# A library's stacks and skills

A library's page opens on its Stacks tab when it has stacks, and its Skills tab lists each stack with its skills,
then the library's standalone skills and the skills it curates, beside tabs for its rules and releases.

## Sub-features

- `library-stacks` the Stacks tab is the default for a library with stacks and links each stack.
- `library-skills` the Skills tab lists stacks with their skills, then standalone and curated skills.
- `library-tabs` the tab bar shows each tab's count and marks the current one.
- `library-open` a stack or skill on either tab opens its page.

## How to get to it (user POV)

- Choose `Libraries` in the header, then a library.
- Choose a library's name in the `/skills` catalog, or a library breadcrumb on a stack or skill page.
- Type `/fabricahq/public-library` or `/fabricahq/public-library?tab=skills` in the address bar.

## Driving it with control-rulemart

Preconditions:

- A healthy instance (see the index's baseline), signed out: run `control-rulemart setup fresh-visitor`.

- **Reach the library from the catalog.** Run `control-rulemart browser open /skills`, then
  `control-rulemart browser click --role link --name "public-library fabricahq/public-library"`. The address is
  `/fabricahq/public-library` and the heading reads `public-library Vetted by Rulemart`.
- **Stacks tab by default.** Run `control-rulemart browser snapshot --within-role main`. The tab bar is a
  `navigation` with `Stacks , 1`, `Skills , 14`, `Rules , 149`, and `Releases , 16` (counts follow the library),
  and below it `Stacks are collections of skills.` and a `Verification` stack card named for its title, its skill
  count, and its summary, as `Verification 2 skills Give your agent...`; the card counts the skills but doesn't name
  them.
  The side panel says how to install a stack. The visitor can tell which tab they are on from the screenshot's
  underlined tab.
- **Skills tab.** Run `control-rulemart browser click --role link --name "Skills ," --contains --within-role main`.
  The address gains `?tab=skills`; the snapshot shows `region "Verification"` with `View stack` and the stack's two
  skills, `region "STANDALONE SKILLS · 4"`, and the curated skills. Each skill row's link is its title alone, as
  `link "Build"`; its ID, level badge (with what the level means, such as `Recommended` and
  `: The public-library library recommends installing this skill...`), fork badge, and description sit beside it.
- **Open a skill.** Run `control-rulemart browser click --role link --name Build --within-role main`. The address is
  `/fabricahq/public-library/skills/build` and the heading reads `Build`.
- **Back to the library.** Run `control-rulemart browser back`. The Skills tab is current again.
- **Open a stack.** Run `control-rulemart browser click --role link --name "View stack"`. The address is
  `/fabricahq/public-library/stacks/verification`.
- **Proof.** On the Skills tab, run `control-rulemart browser screenshot --full --label library-skills`, which shows
  the tab bar with Skills current and the lists below it.

Automated tests: `TestALibraryWithStacksOpensOnThemWithSkillsAndRulesTabs` in
`internal/platform/web/skills_test.go`.

## Gotchas

- The tab links' accessible names include their counts as `Skills , 14`, with a space before the comma; match with
  `--name "Skills ," --contains`. That spacing is what a screen reader announces, so report it if it reads badly.
- The library link in the catalog's region is named `public-library fabricahq/public-library`; the breadcrumb on
  stack and skill pages is named `public-library` and matches the side panel's `Library` link too, so add `--nth 1`.
- A library without stacks opens on another tab; this recipe needs one with a stack.
