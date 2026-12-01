# Cart and checkout

The cart, kept in the visitor's browser, lists what they are adding by library, lets them remove items or clear it,
and turns it into one prompt for their agent or the exact commands to run, naming their project when they enter it or
pick it after signing in.

## Sub-features

- `cart-list` `What you're adding` lists each skill with its name and version, grouped by library, with a count.
- `cart-remove` each item's `Remove <name> from cart` takes it out; the list, the count, and the checkout text follow.
- `cart-clear` `Clear cart` empties it and shows `Your cart is empty`.
- `cart-checkout` `Finish checkout` shows the prompt or the commands for exactly what the cart holds, updating as it
  changes.
- `cart-project` `Where it goes` names the project: typed as a GitHub repository, or picked from the visitor's
  projects once signed in.
- `cart-empty` an empty cart says so and points the visitor somewhere to add from.

## How to get to it (user POV)

- Choose the header's cart link, named `Cart, N items`, on any page.
- Choose `Checkout` in a stack's or skill's side panel once it is in the cart.
- Type `/cart` in the address bar.

## Driving it with control-skillmart

Preconditions:

- A healthy instance (see the index's baseline).
- A cart holding the `Verification` stack's two skills and `Build`: run `control-skillmart setup cart-with-skills`.
  It ends on `/cart` with `Cart, 3 items`.

- **Open the cart from the header.** Run `control-skillmart browser open /` then
  `control-skillmart browser click --role link --name "Cart, 3 items"`. The address is `/cart` and the heading reads
  `Checkout`.
- **Read what you're adding.** Run `control-skillmart browser snapshot --within-role region --within-name "What you're adding"`.
  It shows `3 skills from 1 library`, the library `public-library` marked `Vetted by Skillmart`, and three items, each
  with its title, its ID and version (as `build · 2.0.1`), and a `Remove <title> from cart` button. The visitor can
  tell what they are about to install, which version, and from where.
- **Read the checkout.** Run `control-skillmart browser snapshot --within-role complementary --within-name "Finish checkout"`.
  `region "Prompt for your agent"` names each of the three skills under `From fabricahq/public-library:`, then after
  `Run:` gives the setup lines for a project without trailguide, `trailguide project migrate`, and one
  `trailguide add skill` command with a `fabricahq/public-library:skills/<name>` argument per skill, and closes by
  saying when the skills move to newer versions.
- **Switch to commands.** Run `control-skillmart browser click --role button --name Commands --within-role complementary --within-name "Finish checkout"`.
  `Commands [pressed]`; `region "Commands to run"` shows the same setup lines, marked as only needed for a project
  without trailguide, and the same `trailguide add skill` command with its three arguments.
- **Name the project.** Run `control-skillmart browser fill --role textbox --name "GitHub repository (optional, so the prompt names it)" --value acme/app`,
  then `control-skillmart browser click --role button --name Prompt --within-role complementary --within-name "Finish checkout"`.
  The prompt now names `acme/app`.
- **Remove one.** Run `control-skillmart browser click --role button --name "Remove Build from cart"`. The list shows
  `2 skills from 1 library` without `Build`, the cart link reads `Cart, 2 items`, and the checkout text no longer
  names `skills/build`.
- **One skill left.** Optionally remove another, then read the prompt: with one skill it opens `Add this skill to...`.
  Judge whether the rest of the text agrees with that singular, and report what it says.
- **Clear it.** Run `control-skillmart browser click --role button --name "Clear cart" --dry-run` to confirm the target,
  then without `--dry-run`. The heading reads `Your cart is empty`, the cart link `Cart, 0 items`, and
  `control-skillmart browser storage` shows an empty `cart`.
- **Signed-in project picker.** Run `control-skillmart setup cart-with-skills`, then
  `control-skillmart setup signed-in --user test_user`, then `control-skillmart browser open /cart` and
  `control-skillmart browser snapshot --within-role region --within-name "Where it goes"`. In place of `Sign in`, a
  `radiogroup "Your projects"` offers the fake GitHub's projects, `test_user/api-server` checked and
  `test_user/site`, each with the libraries it uses, and a button to use a project that doesn't use trailguide yet.
- **Proof.** Before removing anything, run `control-skillmart browser screenshot --full --label cart` on `/cart`; the
  remove and clear records show each change.

Automated tests: the checkout's exact prompt and commands are golden files in
`internal/contexts/catalog/domain/testdata/checkout-*.txt` (`go test ./internal/contexts/catalog/domain`), for carts
of several items only; the cart
page and checkout endpoint in `internal/platform/web/cart_pages_test.go` and `cart_end_to_end_test.go`; the cart and
checkout scripts in `internal/platform/web/cart.test.mjs` and `cart-checkout.test.mjs` (`make check-js`).

## Gotchas

- The page is rendered by script from `localStorage`; read it after the action settles, and never prove a cart by
  its server HTML, which is a shell.
- `Copy prompt for agent` and `Copy commands` write to the clipboard, which headless Chrome may refuse; prove the text
  from the snapshot.
- The empty cart says `Browse skills and rules and add the ones you want`, with links to skills, techs, and practices.
- A ready skill reads `Installs with the skills it uses` only when it uses other skills; check it against the skill's
  page (`Uses · N`).
- Signing in starts a session in this run's database; each `up` starts with no accounts, so run `signed-in` again
  after every `up`.
