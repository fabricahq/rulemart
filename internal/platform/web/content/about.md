---
title: About Skillmart
heading: About Skillmart
description: Why Skillmart exists, what trailguide is, and how Skillmart helps you pick the rules your project follows.
eyebrow: About
---

Today, agents write almost all the code, but agents need guidance to write it well.

Most teams give that guidance through **skills**: a skill for writing good Go, a skill for designing a database schema, a skill
for writing tests. Skills work, but they're not an ideal delivery vehicle for guidance.

The root problem is that skills are coarse-grained. They tend to pack many insights and practices into a single artifact. As a result,
skills are easy to share but awkward to fully understand. When authors update skills, the skill may now be in a state where its users want
some of its guidance, but not all of it. Finally, skills are technically versioned, but rarely do those versions convey breaking changes explicitly.

## Introducing Rules

The fix is to make guidance granular by capturing one insight as one **rule**. 

### Rules are small

A rule describes a single best practice: what to do, when it applies, and what evidence shows it was followed. An agent
reads only the rules that apply to the work in front of it.

### Rules are versioned

Each rule carries its own version. An update says whether it changes the guidance, so work that followed the old
version may no longer comply, or only improves it.

### Rules are shareable

Rules are published in **libraries**, plain Git repositories, from which a project imports exactly the rules it wants,
inside an organization or with everyone.

## Introducing trailguide

We wrote [trailguide]({{.TrailGuideURL}}), an MIT-licensed open source tool by [Fabrica](https://fabricahq.com) to implement
this concept of rules. trailguide is a package manager for your agent rules.

## Introducing Skillmart

Skillmart is a way to visually browse the rules available from many trailguide libraries so you can pick and choose exactly the rules you want,
add them to your project, and get clean, versioned updates as their authors make changes (or you can fork the rules to maintain
them yourself).

Skillmart is free and open source [on GitHub]({{.RepositoryURL}}). Anyone is free to publish their own trailguide library on Skillmart so that 
we can all benefit from your insights about how best to guide agents. Note that all new libraries are [manually vetted]({{.VettingHref}}) to
ensure that Skillmart users are embedding safe guidance in their projects.

We hope you find Skillmart useful, we welcome thoughtful contributions, and we especially welcome [your feedback]({{.FeedbackHref}}) on how to make it more useful.
