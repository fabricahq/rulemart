-- +goose Up
-- A skill's origin_path is the folder of its origin's repository that the library's source takes, or empty for the
-- whole repository. trailguide overrides a curated source only with a project source of the same repository and
-- folder, so whether a vetted library curates from a library depends on it.
ALTER TABLE skills ADD COLUMN origin_path text NOT NULL DEFAULT '';

-- A curated skill's ID is its source, a colon, and its ID in that source, and origin_id joins the source's folder to
-- that ID, so the folder is what origin_id holds before it. A fork's row doesn't record its ID in the source, so it
-- keeps the default until the next ingest of its library writes it. A row the previous release writes during the
-- rollout keeps '' or a stale folder, which the cart's and library page's queries count as the whole repository, so
-- it stays cautious until its library's next ingest; make ingest URL=<the library> refreshes it sooner.
UPDATE skills
SET origin_path = left(origin_id, length(origin_id) - length(substr(skill_id, strpos(skill_id, ':') + 1)) - 1)
WHERE curated
  AND length(origin_id) > length(substr(skill_id, strpos(skill_id, ':') + 1)) + 1
  AND right(origin_id, length(substr(skill_id, strpos(skill_id, ':') + 1)) + 1) = '/' || substr(skill_id, strpos(skill_id, ':') + 1);

-- +goose Down
-- Up-only migration; no rollback defined.
