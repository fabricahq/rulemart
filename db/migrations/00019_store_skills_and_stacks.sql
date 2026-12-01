-- +goose Up
-- Library schema version 3 keeps a library's rules in rules/ at the repository root, and its skills beside them:
-- their sources in skills/src/, standalone or in stacks, and the skills it builds from them in skills/dist/. Pages
-- show each library's skills and stacks as its latest release publishes them, before its rules.
--
-- Nothing here changes a row the release that's still running reads or writes: it doesn't know the new tables, and it
-- never writes the new layout, which only a release of this one ingests.

-- 'rules' is library schema version 3's layout: groups in rules/ and shared assets in rules/assets/ at the root.
ALTER TABLE library_releases DROP CONSTRAINT library_releases_layout_check;
ALTER TABLE library_releases ADD CONSTRAINT library_releases_layout_check
    CHECK (layout IN ('', '.trailguide', '.code-rules', 'rules'));

-- A stack: skills of a library meant to be used together, whose README.md, rendered, is its page.
CREATE TABLE stacks (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    library_id bigint NOT NULL REFERENCES libraries ON DELETE CASCADE,
    -- Its folder in skills/src/stacks/.
    name       text NOT NULL CHECK (name <> ''),
    title      text NOT NULL CHECK (title <> ''),
    -- The README's first paragraph as plain text, and the README rendered; empty when it has none.
    summary    text NOT NULL,
    html       text NOT NULL,
    UNIQUE (library_id, name)
);

-- A skill a library's latest release publishes: one it builds, or one it curates from another repository.
CREATE TABLE skills (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    library_id    bigint NOT NULL REFERENCES libraries ON DELETE CASCADE,
    -- What projects install it as, and its address on Skillmart.
    name          text NOT NULL CHECK (name <> ''),
    -- Its ID in the library: skills/<name>, or source:id for a curated skill.
    skill_id      text NOT NULL CHECK (skill_id <> ''),
    -- The stack it belongs to, or empty.
    stack         text NOT NULL,
    level         text NOT NULL CHECK (level IN ('required', 'recommended', 'available', 'dependency')),
    title         text NOT NULL CHECK (title <> ''),
    description   text NOT NULL,
    skill_type    text NOT NULL,
    -- Its version at the latest release; empty for a curated skill.
    version       text NOT NULL,
    -- Its README.md rendered, and its built SKILL.md; empty when it has none, and for a curated skill.
    html          text NOT NULL,
    markdown      text NOT NULL,
    source_path   text NOT NULL,
    built_path    text NOT NULL,
    -- Whether the library curates it; its origin is then where it is, and otherwise, when origin_source isn't
    -- empty, the skill it forked.
    curated       boolean NOT NULL,
    origin_source text NOT NULL,
    origin_repository text NOT NULL,
    origin_id     text NOT NULL,
    origin_ref    text NOT NULL,
    origin_reason text NOT NULL,
    -- The IDs of the skills it uses and the rules it applies, in its SKILL.md's order.
    uses          text[] NOT NULL,
    rules         text[] NOT NULL,
    -- Each version its library's releases published, newest first: [{version, release, change, summaries}].
    history       jsonb NOT NULL,
    UNIQUE (library_id, name),
    CHECK (NOT curated OR origin_source <> '')
);

-- Pages read skills as they read rules, and ingestion replaces them as it does a library's other rows.
GRANT SELECT ON stacks, skills TO skillmart_catalog_reader;
GRANT SELECT, INSERT, UPDATE, DELETE ON stacks, skills TO skillmart_catalog_writer;

-- +goose Down
-- Up-only migration; no rollback defined.
