<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="brand/logos/skillmart-horizontal-white.svg">
    <source media="(prefers-color-scheme: light)" srcset="brand/logos/skillmart-horizontal-dark.svg">
    <img alt="Skillmart" src="brand/logos/skillmart-horizontal-dark.svg" width="240">
  </picture>
</h1>

<h3 align="center">Browse and install agent skills and rules.</h3>

<p align="center">
  Find the skills and engineering rules other teams wrote for their coding agents, see who publishes them, and add
  them to your project with one prompt, so your agent follows proven practices from the first line it writes.
</p>

<p align="center">
  <a href="https://github.com/fabricahq/skillmart/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/fabricahq/skillmart/actions/workflows/ci.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

<p align="center">
  <a href="https://skillmart.fabricahq.com">Skillmart</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#list-your-library">List your library</a> ·
  <a href="https://trailguide.fabricahq.com">trailguide docs</a>
</p>

## Why Skillmart?

Coding agents write code fast, but not the way your team would: they skip the error handling you expect, test the
wrong things, and repeat mistakes you have already corrected in review. [trailguide](https://trailguide.fabricahq.com)
fixes that by giving your agent your team's rules before it writes code. But writing a good set of rules from scratch,
for every technology you use, is slow work that other teams have already done.

Skillmart is the catalog of those skills and rules. Teams publish them as trailguide libraries on GitHub, and Skillmart
shows each library's skills, grouped into stacks, and its rules, who publishes it, and how each changed over time. A
skill's page shows what it does, which skills and rules it uses, where a fork came from, and the commands that
install it, such as `trailguide add skill <owner>/<library>:skills/<name>`, which needs trailguide 0.11.1 or later.

| Without Skillmart | With Skillmart |
| --- | --- |
| Write every rule yourself | Pick rules other teams proved |
| Agent skills bundle many practices in one file | Each rule is one practice, so you adopt exactly what fits |
| Skills change under you, with nothing to show what changed | Each skill and rule is versioned, and updates show what changed |
| Skills help only when the agent picks one for a task | Rules apply to every change, so code comes out right the first time and review checks the same standard |

## Quick start

You need a Git repository and a coding agent that can run commands in it, such as Claude Code or Codex, or a
terminal to run them yourself. The prompt installs [trailguide](https://trailguide.fabricahq.com/start-here/install/)
0.11.1 or later if the project doesn't use it yet.

1. Open [skillmart.fabricahq.com](https://skillmart.fabricahq.com) and search for what your project uses, or browse
   **Skills**, **Techs**, and **Practices**.
2. Open a skill or rule to read it, its versions, and what changed between them. Its library's page shows the
   library's stacks, skills, rules, and releases.
3. Add what you want to your cart, which needs no account: a skill, a whole stack of skills, a single rule, or a
   rule's whole group. Ticking groups on a library's Rules tab adds several at once.
4. Open the cart. Choose for each rule whether it stays in sync with its library or is forked into your project,
   and enter your project's GitHub repository if you like, so the prompt names it. Signed in, pick one of your
   projects instead, each listed with the libraries it uses.
5. Copy the prompt into your coding agent, in your project's repository, or copy the commands and run them yourself.
   They set up trailguide if the project needs it, install skills with `trailguide add skill` and rules with
   `trailguide add rule`, which add each library as a source the first time, and fork rules with
   `trailguide project fork rule`. The prompt also points your agent instructions, such as `AGENTS.md`, at the rules.

Checkout pins nothing by default: the rules you keep in sync move to newer versions only when your project runs
`trailguide project update`, which previews each change first. To hold a library at one release instead, the Commands
tab's footnote says how to set its source's `ref: release/<number>` in `.trailguide/config.yaml`.

Your project now has `.trailguide/RULES.md`, the index your agent reads before it works, listing
the rules you picked. [trailguide's guide](https://trailguide.fabricahq.com) covers what comes next: adding your own
rules, overriding a library's, and updating to newer versions.

## List your library

A library's maintainers can list it on Skillmart: anyone with write access to its public repository on GitHub.

1. Release your library with trailguide, which tags each release, as
   [trailguide's guide to libraries](https://trailguide.fabricahq.com/concepts/libraries/) explains.
2. Choose **List your library** on Skillmart's home page and sign in with GitHub. Pick the library from the
   repositories you and your organizations own, or enter the GitHub URL of one you have write access to.
3. Skillmart reads the library's release tags, usually within seconds, while a checklist shows its progress, then
   shows its pages under **Unvetted libraries**, with a warning. Skillmart checks for new releases every hour from then
   on.
4. To show the library in lists, groups, and search by default,
   [ask Fabrica to vet it](https://github.com/fabricahq/skillmart/issues/new?template=ask-to-vet-a-library.yml).

## How it works

Skillmart builds every page from the libraries' release tags on GitHub. Every hour, it checks each library for a new
release and reads what changed, so each rule's version history matches what trailguide installs.

Fabrica vets the libraries Skillmart shows by default. Vetting is a reviewed change to
[catalog/vetted.yaml](catalog/vetted.yaml), so its history shows when each library was vetted, and why. A listed
library that isn't vetted appears under Unvetted libraries, and in lists, groups, and search only for a visitor who
chooses **Include unvetted libraries**, tagged Unvetted. Every page of it warns that it hasn't been vetted, search
engines are asked not to index it, and adding its rules to the cart takes a second confirmation. Checkout then has
your agent review its rules and wait for your approval before adding them, pinned to the commit it reviewed.

## Learn more

- [trailguide documentation](https://trailguide.fabricahq.com): rules, groups, libraries, and the `trailguide`
  command.
- [_internal/decisions.md](_internal/decisions.md): the decisions that shape Skillmart.

## Contributing

Issues and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to run Skillmart locally, test
it, and release it.

## License

[MIT](LICENSE).
