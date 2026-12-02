-- +goose Up
-- A skill or stack can have an overview page, overview.md: a tagline, a summary for lists, a pitch, slides or
-- screenshots, and a demo video, which its page shows on its Overview tab. A skill without one shows its README's
-- Overview section, or its opening, there instead. Rows the running release writes keep the defaults, no page and no
-- opening, until the next ingest reads them; pages then show the README as before.
--
-- overview is {tagline, summary, cover, video: {file, poster, captions, title}, gallery: [{file, alt, caption}],
-- showsImages, html, commit}, with repository paths at commit, or null.
ALTER TABLE stacks ADD COLUMN overview jsonb NOT NULL DEFAULT 'null';
ALTER TABLE skills ADD COLUMN overview jsonb NOT NULL DEFAULT 'null';
ALTER TABLE skills ADD COLUMN opening_html text NOT NULL DEFAULT '';

-- +goose Down
-- Up-only migration; no rollback defined.
