# Skill page

A skill's page tells a visitor what the skill does, when to use it, which skills it uses and which rules it applies,
shows its SKILL.md and its versions on tabs, and adds it to the cart or gives the prompt and command that install it
now.

## Sub-features

- `skill-overview` the Overview tab shows the summary, when to use it, what it applies, `Uses · N`, and
  `Rules it applies · N`.
- `skill-source` the `SKILL.md` tab renders the skill's file, with a `Rendered` and `Source` toggle and a GitHub link.
- `skill-level` a required, recommended, or dependency skill's level badge under its title says what the level
  means when hovered or focused, with `Learn more →` to the FAQ.
- `skill-versions` the `Versions` tab lists each version with its kind (Major, Minor, Patch, or New for the first),
  its release, and its notes, newest first.
- `skill-add` `Add to cart` adds the skill; the panel then shows `In cart`, `Checkout`, and `Remove from cart`.
- `skill-install-now` the panel's `Agent prompt` and `Commands` toggle, the commands' note `Copies N commands to run
  in your project.`, and a note when it installs skills it uses.
- `skill-unvetted` a skill of a library Skillmart hasn't vetted has no `Add to cart`: its panel says `Skillmart hasn't
  reviewed this library's skills` and links `Read the source` on GitHub.

## How to get to it (user POV)

- Choose a skill card on the home page, the `/skills` catalog, a library's Skills tab, or a stack page.
- Search for it from the header or the home page, such as `build`, and choose its card under `Skills · N` or
  `Skills and stacks · N` on `/search`.
- Choose a skill's name in the cart.
- Type `/fabricahq/public-library/skills/build` in the address bar.

## Driving it with control-skillmart

Preconditions:

- A healthy instance (see the index's baseline).
- A signed-out visitor with an empty cart: run `control-skillmart setup fresh-visitor`.

- **Reach the skill.** Run `control-skillmart browser click --role link --name Skills --within-role navigation --within-name Skillmart`,
  then `control-skillmart browser click --role link --name "Build build" --contains`. The address is
  `/fabricahq/public-library/skills/build`.
- **Overview.** Run `control-skillmart browser snapshot --within-role main`. It shows `heading "Build" [level=1]`, a
  tab `navigation` with `Overview`, `SKILL.md`, and `Versions, N`, `heading "When to use it"`,
  `region "Uses · 8"`, `region "Rules it applies · 5"`, and `region "INSTALL"` with `button "Add to cart"` and the
  note `Installs 8 skills it uses too.` The visitor can tell what installing brings along.
- **Level.** Run `control-skillmart browser click --role text --name Recommended --within-role main`, which clicks the
  badge under the title as a user does to read it. A note opens below it saying `fabricahq/public-library` (a link to the library) recommends installing the
  skill, and `control-skillmart browser find --role link --name "Learn more →"` finds its link. The visitor can tell
  what `Recommended` means without leaving the page; screen readers get the same sentence after the badge.
- **From search.** Run `control-skillmart browser open "/search?q=build"`, then
  `control-skillmart browser click --role link --name "Build Build one" --contains --within-role region --within-name Results`.
  The address is `/fabricahq/public-library/skills/build`. Return to the Overview with
  `control-skillmart browser open /fabricahq/public-library/skills/build` before the next step.
- **SKILL.md tab.** Run `control-skillmart browser click --role link --name SKILL.md --within-role main`. The address
  gains `?tab=skill`, `group "Show"` has `Rendered [pressed]`, and the skill's text follows.
- **Versions tab.** Run `control-skillmart browser click --role link --name "Versions," --contains --within-role main`.
  The address gains `?tab=versions`; the newest version is first, marked `Latest`, with its release link and notes.
- **Add it.** Run `control-skillmart browser click --role link --name Overview --within-role main`, then
  `control-skillmart browser click --role button --name "Add to cart"`. The panel shows `In cart`, `Checkout`, and
  `Remove from cart`; a toast confirms; the header badge counts it.
- **Confirm the side effect.** Run `control-skillmart browser storage --key skillmart-cart`. The stored `cart` holds
  `skill::fabricahq/public-library::build`.
- **Proof.** Run `control-skillmart browser click --role link --name Checkout --within-role region --within-name INSTALL`.
  `region "What you're adding"` lists `Build` with its version, matching the Versions tab's latest.

Automated tests: `TestASkillsPageShowsHowToInstallItAndWhatItUses`, `TestAForksPageLinksToItsUpstream`, and
`TestASkillsPageRedirectsToItsSpellingAndAnswersUnknownSkills` in `internal/platform/web/skills_test.go`; skills in
search in `TestSearchShowsOnlyTheKindsItsShowFilterNames` in `internal/platform/web/search_test.go`.

## Gotchas

- A skill that uses no other skills has no `Uses` region; pick `Build` to see one.
- The `Versions` link's name ends with its count, as `Versions, 3`; match with `--contains`.
- The `SKILL.md` tab can be long; snapshot `--within-role main --max-lines` to keep the output readable and read the
  evidence file for the rest.
