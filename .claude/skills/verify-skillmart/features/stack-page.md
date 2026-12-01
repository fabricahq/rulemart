# Stack page

A stack's page shows its README and the skills in it, and its side panel adds all of them to the cart in one click,
or gives the prompt and commands that install them now.

## Sub-features

- `stack-read` the page shows the stack's name, README, and each skill in it with its summary.
- `stack-add` `Add N skills to cart` adds every skill in the stack; the panel then shows `In cart`, `Checkout`, and
  `Remove these skills from cart`, the header count grows by N, and a toast confirms.
- `stack-remove` `Remove these skills from cart` takes them out again.
- `stack-install-now` the panel's `Agent prompt` and `Commands` toggle shows the install text without the cart, one
  line cut to fit, with `Copy` for all of it.

## How to get to it (user POV)

- Choose a stack card on the home page, in the `/skills` catalog, or on a library's Stacks tab.
- Search for it from the header or the home page, such as `verification`, and choose its card under
  `Skills and stacks · N` on `/search`.
- Choose `View stack` on a library's Skills tab, or the stack breadcrumb on one of its skills' pages.
- Type `/fabricahq/public-library/stacks/verification` in the address bar.

## Driving it with control-skillmart

Preconditions:

- A healthy instance (see the index's baseline).
- A signed-out visitor with an empty cart: run `control-skillmart setup fresh-visitor`.

- **Reach the stack.** Run `control-skillmart browser click --role link --name Skills --within-role navigation --within-name Skillmart`,
  then `control-skillmart browser click --role link --name "STACK Verification 2 skills ›"`. The address is
  `/fabricahq/public-library/stacks/verification`.
- **Read it.** Run `control-skillmart browser snapshot --within-role main`. It shows `heading "Verification" [level=1]`,
  `heading "README"`, `heading "Skills in this stack · 2"` with `Create verification skill` and
  `Maintain verification skill` (each row's link is the title alone, followed by its ID, level badge, fork badge, and
  summary), and `region "INSTALL THE STACK"` with `button "Add 2 skills to cart"`. The visitor can tell what the stack
  is for and that the button adds both skills.
- **Add the stack.** Run `control-skillmart browser click --role button --name "Add 2 skills to cart"`. In the
  record's screenshot, the panel shows `In cart` with `Checkout`, a toast reads `Added 2 skills to cart`, and the
  header's cart badge reads 2.
- **Confirm the side effect.** Run `control-skillmart browser find --role link --name "Cart," --contains` and
  `control-skillmart browser storage --key skillmart-cart`. The link reads `Cart, 2 items`, and the stored `cart` holds
  `skill::fabricahq/public-library::create-verification-skill` and
  `skill::fabricahq/public-library::maintain-verification-skill`.
- **See it in the cart.** Run `control-skillmart browser click --role link --name Checkout --within-role region --within-name "INSTALL THE STACK"`.
  The address is `/cart` and `region "What you're adding"` lists both skills, `2 skills from 1 library`.
- **Remove it.** Run `control-skillmart browser back`, then
  `control-skillmart browser click --role button --name "Remove these skills from cart"`. The panel shows
  `Add 2 skills to cart` again and the cart link reads `Cart, 0 items`.
- **Install now.** Run `control-skillmart browser click --role button --name Commands --within-role region --within-name "INSTALL THE STACK"`.
  The button reads `[pressed]`; the box shows the `trailguide add skill` line, cut to fit, with `Copy` and a note that says how many
  commands Copy copies, such as `Copies 4 commands to run in your project.` (installing trailguide, project init,
  project migrate, and add skill with both skills). The visitor can read only the first; judge whether that is
  enough to act on, and report it if not.
- **From search.** Run `control-skillmart browser open "/search?q=verification"`, then
  `control-skillmart browser click --role link --name "Verification 2 skills" --contains --within-role region --within-name Results`.
  The address is `/fabricahq/public-library/stacks/verification`. The card shows a `2 skills` count and its library,
  so the visitor can tell it is a stack, not a skill.
- **Proof.** The numbered records of the add, the find, and the cart page show the action and the result from three
  views.

Automated tests: `TestAStacksPageInstallsItsSkills` in `internal/platform/web/skills_test.go`; the cart's keys and
checkout text in `internal/contexts/catalog/domain` (`go test ./internal/contexts/catalog/domain`, golden files
`testdata/checkout-skills-only.*`); the cart script in `internal/platform/web/cart.test.mjs`.

## Gotchas

- `Copy` writes to the clipboard, which headless Chrome may refuse; prove the install text from the snapshot, not
  from a copy.
- The toast disappears after a few seconds; it is in the add's own screenshot, so don't wait before reading it.
- The cart has no stack entry: adding a stack adds its skills one by one, so the cart shows skills, not the stack.
- The header count is the cart's item count across pages; start from `fresh-visitor` so earlier runs' items don't
  shift it.
