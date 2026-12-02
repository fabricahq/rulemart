-- name: ListStacks :many
SELECT name, title, summary, html, overview FROM stacks WHERE library_id = @library_id ORDER BY name;

-- name: ListSkills :many
SELECT * FROM skills WHERE library_id = @library_id ORDER BY name;

-- ListAllSkills returns the skills of the libraries vetted holds, and with include_unvetted, of the ones a listing
-- names too, without their README or SKILL.md, each with its library and its stack's title, ordered by library and
-- name.
-- name: ListAllSkills :many
SELECT s.name, s.skill_id, s.stack, s.level, s.title, s.description, s.skill_type, s.version, s.curated,
       s.origin_source, s.origin_repository, s.origin_path, s.origin_id, s.origin_ref, s.origin_reason, s.uses, s.rules,
       -- Lists show a page's summary, cover, and video, never its body.
       (CASE WHEN jsonb_typeof(s.overview) = 'object' THEN s.overview - 'html' ELSE s.overview END)::jsonb AS overview,
       l.owner, l.name AS library_name, l.owner_avatar_url,
       (l.host || ':' || l.host_repository_id = ANY (@vetted::text[]))::boolean AS vetted,
       coalesce(st.title, '')::text AS stack_title, coalesce(st.summary, '')::text AS stack_summary
FROM skills s
JOIN libraries l ON l.id = s.library_id
LEFT JOIN stacks st ON st.library_id = s.library_id AND st.name = s.stack
WHERE l.host || ':' || l.host_repository_id = ANY (@vetted::text[])
   OR (@include_unvetted::boolean
       AND EXISTS (SELECT 1 FROM listings x WHERE x.host = l.host AND x.host_repository_id = l.host_repository_id))
ORDER BY lower(l.owner), lower(l.name), s.name;
