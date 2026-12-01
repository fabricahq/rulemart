---
name: verify-skillmart
description: Drive the Skillmart web app in a real browser the way a visitor does - browse skills and stacks, open skill and stack pages, add them to the cart, and check out - and capture screenshots and accessibility snapshots as proof. Use when a change to Skillmart's pages, templates, cart script, or catalog needs proof that it works for a user, or when asked to verify, smoke-test, or end-to-end test Skillmart.
---

# Verify Skillmart

Skillmart is a Go web app (`cmd/web`, templ pages, a small amount of browser JavaScript) that serves a catalog of
trailguide libraries from Postgres. A visitor's surface is the web UI. The worker, ingestion, and migrations have no UI
of their own; they matter here only as the steps that put a catalog in the database.

`control-skillmart` is your hands and eyes. It starts a verification instance that is isolated from the developer's own:
a database of the run's own, the web server built with the `skillmartdev` tag (dev sign-in, a fake GitHub) on its own
port, and a headless Chrome with its own profile. Every later command attaches to that same Chrome tab, so cookies,
the cart in `localStorage`, and the page carry across commands. Each command prints one JSON object.

Put it on your `PATH` from the repository root:

```sh
export PATH="$PWD/.claude/skills/verify-skillmart/scripts:$PATH"
control-skillmart --help
```

The wrapper builds the tool from `control-skillmart/` the first time and whenever its source changes. Run its tests with
`cd .claude/skills/verify-skillmart/control-skillmart && go test -race ./...`. It is its own Go module, so the
app's `make check` doesn't build it.

The feature map in [features/README.md](features/README.md) lists what to verify and how. Read it, then the feature
file for the journey you are proving.

## Launch

Prerequisites: Docker with the `skillmart-postgres` container that `make db` starts (Postgres on `127.0.0.1:55432`, with
the `skillmart_web` and `skillmart_worker` logins), Go, and Google Chrome (set `CHROME` if it isn't at the macOS default
path).

```sh
control-skillmart up --from /path/to/public-library   # fresh database, ingested from that repository's release tags
control-skillmart up                                   # fresh database, ingested from GitHub's fabricahq/public-library
```

`up` creates `skillmart_verify_<run-id>`, migrates it with `cmd/migrate-database`, ingests the library with
`cmd/ingest` as `skillmart_worker`, builds `cmd/web` with `-tags skillmartdev`, starts it at `http://127.0.0.1:8190`
(`--port` to change; it refuses `8080`, the developer's `make web` port, and any port already in use), and starts Chrome.
It returns only when the instance is usable: the server logged `serving Skillmart` and `/skills` lists at least one
skill. A server that answers but reads a catalog with no skills isn't usable for these journeys, and `up` says so.
`--from` takes a Git URL or directory of the library, as `make ingest FROM=` does; use it when the releases with skills
aren't on GitHub yet. `--db existing --database skillmart` serves an existing database instead; sign-in then writes
sessions to it, so prefer a fresh one. `--dry-run` prints the plan. `--headed` shows the window; `--scale 2` gives
sharper screenshots.

Teardown is `control-skillmart down` (see Cleanup).

## Doctor

```sh
control-skillmart doctor
```

Read-only. Run it first whenever anything looks off. It checks that the web process up started still runs, that it
owns the port, that `/skills` lists skills, that the build matches the checkout (a commit or uncommitted edit since
`up` fails this: run `down`, then `up`, to drive the code as it is now), that Chrome runs, and that the tab answers. It
also reports the tab's address, the header's cart link (`Cart, N items`), and whether the visitor is signed in. It
exits non-zero with `healthy: false` and the failing checks when the instance isn't worth driving.

One instance per verification directory. A second `up` refuses while one is recorded, so two agents never drive one
browser. To run two side by side, give each its own `SKILLMART_VERIFY_DIR` and `--port`.

## Setup

Setup sequences bring the app to a journey's starting state. They are preconditions, not the behavior under test:
run them as written and judge only the end state they report. Each stops at the first step whose expected state
doesn't appear and names that step.

| Sequence | End state |
| --- | --- |
| `control-skillmart setup fresh-visitor` | Signed out, no cookies, empty cart, on `/`; the header offers `Sign in` and its cart link reads `Cart, 0 items`. |
| `control-skillmart setup empty-cart` | The cart emptied, any sign-in kept, on `/cart`, whose heading reads `Your cart is empty`. |
| `control-skillmart setup cart-with-skills` | From an empty cart, the `Verification` stack and the `Build` skill of `fabricahq/public-library` added with their pages' buttons; on `/cart`, the cart link reads `Cart, 3 items`. Use it for journeys that start from a filled cart, not to prove adding. |
| `control-skillmart setup signed-in --user test_user` | Signed in through the dev sign-in page as `test_user` (or `test_user_2`), on `/me`; the header no longer offers `Sign in`. The cart is kept. |

## Drive

Drive the feature under test one command at a time, and choose each next command from what the last one showed: read
the page, act, wait for what a user would see, read again. Don't replay a feature file blind.

Read:

- `control-skillmart browser snapshot [--within-role main] [--within-role region --within-name "INSTALL"]` prints the
  accessibility tree: each line is a role, its accessible name in quotes, and states such as `[pressed]` or
  `[level=1]`. This is what a user can tell apart, and the roles and names it shows are the ones to act on,
  including `text` lines, such as a badge a user clicks or focuses to read its note.
- `control-skillmart browser find --role link --name Cart --contains` lists matching elements without acting.
- `control-skillmart browser storage --key skillmart-cart` reads the cart the browser keeps, to check a side effect.
- `control-skillmart logs --grep '"route":"/cart"'` shows the server's access log and errors.

Act (each records evidence on its own):

- `control-skillmart browser open /skills` goes to a path on this instance; other origins are refused.
- `control-skillmart browser click --role button --name "Add to cart"` clicks with the mouse at the element's center.
- `control-skillmart browser fill --role textbox --name "GitHub repository (optional, so the prompt names it)" --value acme/app`
- `control-skillmart browser press --key Enter` and `control-skillmart browser back`.
- Narrow a target with `--within-role region --within-name "What you're adding"`, match part of a name with
  `--contains`, or pick one of several with `--nth 2`. `--dry-run` on click, fill, and press reports the element it
  would act on without acting; use it before anything destructive, such as `Clear cart` or `Delete account`.

Wait: `control-skillmart browser wait --role link --name "Cart, 2 items"` (or `--gone`, or `--url-contains /cart`).
Actions already wait for the page to settle; wait for what changes after it, such as a toast or a count.

Handles that are stable in this app: the header's `navigation "Skillmart"` (links `Skills`, `Techs`, `Practices`,
`Libraries`, `FAQ`, `Cart, N items`, `Sign in`), each page's `main`, the side panel's `region "INSTALL"` or
`region "INSTALL THE STACK"`, the cart's `region "What you're adding"`, `region "Where it goes"`, and
`complementary "Finish checkout"`, and toasts as `status`. A failure prints the closest candidates; use their exact
names.

Escape hatches, never proof on their own: `control-skillmart browser eval '<js>'` and
`control-skillmart browser cdp <Domain.method> '<json params>'` for traces and profiles, such as
`control-skillmart browser cdp Performance.getMetrics '{}'`.

## Evidence

Every action writes three files to `.verify-skillmart/evidence/<run-id>/`, numbered in run order: `NNN-<action>.png`
(the viewport after the action), `NNN-<action>.aria.txt` (the accessibility tree after it), and `NNN-<action>.json`
(the action, its target and the element it matched, the address before and after, the page title, and any console
errors, uncaught exceptions, and failed requests while it ran). `browser snapshot` and `browser screenshot --full
--label <name>` add files in the same directory. `control-skillmart evidence` lists them. `down` adds the server's
`web.log`.

Proof standards:

- Exercise the real user path: clicks on the controls a user clicks, from pages a user reaches. Setup sequences and
  `eval` don't count as proof of the feature.
- Capture the action and the resulting state, not only the final screen: the numbered records do this when you act
  through `control-skillmart`.
- Verify side effects alongside what's visible: after adding to the cart, the header count and `browser storage`
  both changed; after checkout, the prompt and commands name what the cart holds.
- No mocks beyond what the `skillmartdev` build already isolates (the fake GitHub behind dev sign-in).
- Judge each step by what a user should be able to tell and the observable end state, never by comparing output
  verbatim. Exact text that scripts rely on, such as the checkout's commands and prompt, is checked by the golden
  files in `internal/contexts/catalog/domain/testdata` (`go test ./internal/contexts/catalog/domain`); each feature
  file names its tests. When output a script would notice has no test, report it.
- Read what the user saw as that user would, from the screenshots and snapshots alone, not from what you know of
  the code: is anything missing, repeated, contradictory, or in the app's internal terms, and is it clear what to do
  next? The right end state behind confusing copy is a finding, reported with the evidence.
- Report a step that fails with the command, what you expected, what the evidence shows, and the artifact paths.

## Cleanup

```sh
control-skillmart down --dry-run   # what it will stop and remove
control-skillmart down
```

`down` copies the server log into the evidence directory, stops the web server and Chrome by the process IDs `up`
recorded (and only while those processes still run the binary and profile `up` gave them; it never kills by name),
drops the database `up` created (never one passed with `--db existing`), and removes `.verify-skillmart/run/`. It
never touches `.verify-skillmart/evidence/`: proof survives teardown. If `up` fails halfway, run `down` to remove what it
started. After `down`, `control-skillmart evidence` still lists the last run's files.

## Helpers

- `scripts/control-skillmart` (executable): builds and runs the tool; every command above runs through it.
- `control-skillmart/`: the tool's Go source and tests (`go test -race ./...` inside it).
- `features/`: the verification map, one file per feature.
