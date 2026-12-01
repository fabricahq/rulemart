# Skillmart verification map

This directory is the maintained source for verifying what a visitor can do with Skillmart's skills: find them, read
them, and install them through the cart. Read this index before driving the app, then use the matching feature file
as the recipe. Rules, groups, search, listings, and the dashboard aren't mapped yet; add a file when you verify one.
Search appears only as an entry point to the stack and skill pages.

## Baseline preconditions

- Start an instance with `control-skillmart up`, from a library whose releases publish skills and at least one stack.
  `fabricahq/public-library` does from `release/16`; when GitHub doesn't have that release yet, pass the local
  repository that does, as `control-skillmart up --from /path/to/public-library`. `up` refuses to call an instance
  ready while `/skills` lists no skills.
- Run `control-skillmart doctor` and require `healthy: true`: the server up started owns the port, the build matches the
  checkout, and the tab answers.
- Never drive an instance this run didn't start, and never the developer's own at `http://127.0.0.1:8080`.
- Reach each recipe's starting state with its named setup sequence, usually `control-skillmart setup fresh-visitor`.

## Driving conventions

- Start every recipe from its setup sequence's end state; carry state from an earlier recipe only where the recipe
  says so.
- Name elements by role and accessible name, as `control-skillmart browser snapshot` prints them, and narrow with
  `--within-role` and `--within-name` before reaching for `--nth`.
- Treat every command as literal: keep quoted names and flags unchanged. When a name doesn't match, the error lists
  the closest candidates; read them and the snapshot before changing the command, since a changed name can be the
  regression.
- Drive the steps under test one at a time. Check each step's observable state before the next, and when it doesn't
  match, stop and report what you saw instead of running the rest.
- Use `--dry-run` before clicking anything that discards a visitor's state, such as `Clear cart`.
- The cart lives in the browser's `localStorage`, so it survives navigation and `down`'s removal of the profile ends
  it. Each `up` has a fresh database and a new session key, so sign in again after every `up`.

## Proof and skip reporting

- Capture the user action and the resulting state, not only the final screen: act through `control-skillmart`, which
  numbers a screenshot, an accessibility snapshot, and a JSON record for every action.
- UI proof is a screenshot with Skillmart's header visible plus the snapshot of the same state.
- A cart mutation's proof includes a second view of the stored value: the header's `Cart, N items` link and
  `control-skillmart browser storage --key skillmart-cart`, then the cart page itself.
- Judge each step by what the visitor should be able to tell and the end state, never by comparing output verbatim.
  Exact output that scripts rely on, such as the checkout's commands, is checked by the tests each feature file names;
  report output a script would notice that no test checks. Report copy that reaches the right end state but would
  mislead or confuse the visitor.
- Record the feature ID and the entry point used with every report; the evidence records name the page and element.
- Report an unreachable path with the attempted command and the unmet precondition.
- Do not report a skipped entry point as verified through a different path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior. It then uses exactly
four H2 sections in this order.

1. `Sub-features` lists short IDs with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with control-skillmart` starts with `Preconditions:`, naming the setup sequence that reaches each one,
   and uses labeled bullets that pair each user action with an exact command, the observable end state, and what the
   visitor should be able to tell from it.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

Keep implementation details out of the map. Name only user paths, stable handles, required state, commands, and
observable proof.

## Features

- [Browse skills](./browse-skills.md) covers the home page's skills section and the `/skills` catalog.
- [A library's stacks and skills](./library-skills.md) covers a library page's Stacks and Skills tabs.
- [Stack page](./stack-page.md) covers reading a stack and adding all its skills to the cart.
- [Skill page](./skill-page.md) covers reading a skill, its tabs, and adding it to the cart.
- [Cart and checkout](./cart.md) covers viewing the cart, removing and clearing items, and the checkout prompt and
  commands.
