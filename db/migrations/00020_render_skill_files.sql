-- +goose Up
-- A skill's page shows its SKILL.md rendered, beside its source. Rows the running release writes keep the default,
-- empty, until the next ingest renders them; pages then show the source alone.
ALTER TABLE skills ADD COLUMN markdown_html text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE skills DROP COLUMN markdown_html;
