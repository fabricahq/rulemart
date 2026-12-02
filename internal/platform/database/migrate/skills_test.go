package migrate

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/fabricahq/skillmart/internal/platform/postgrestest"
)

// Skills stored before skills recorded the folder their source takes gain it from what they already hold: a curated
// skill's ID is source:id, and origin_id joins the folder to id. A fork, whose ID in its source no row holds, keeps the
// whole repository until its library's next ingest.
func TestCuratedSkillsStoredBeforeTheMigrationRecordTheFolderTheirSourceTakes(t *testing.T) {
	ctx := context.Background()
	connString := postgrestest.New(t)
	if _, err := up(ctx, connString, migrationsThrough(t, 20)); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, connString)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var library int64
	if err := conn.QueryRow(ctx, `INSERT INTO libraries (host, host_repository_id, owner, name, description, owner_avatar_url)
		VALUES ('github', '1', 'example', 'rules', '', '') RETURNING id`).Scan(&library); err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		name, skillID, originID string
		curated                 bool
	}{
		{"correct", "pstack:skills/correct", "pstack/skills/correct", true},
		{"deep", "acme:skills/deep", "plugins/acme/tools/skills/deep", true},
		{"root", "dzhng:writing/plain", "writing/plain", true},
		{"alias-name", "other:skills/x", "skills/x", true},
		{"lookalike", "odd:skills/y", "plugins/oddskills/y", true},
		{"verify", "skills/verify", "upstream/skills/verify", false},
	} {
		if _, err := conn.Exec(ctx, `INSERT INTO skills (library_id, name, skill_id, stack, level, title, description,
			skill_type, version, html, markdown, source_path, built_path, curated, origin_source, origin_repository, origin_id,
			origin_ref, origin_reason, uses, rules, history)
			VALUES ($1, $2, $3, '', 'available', $2, '', '', '', '', '', '', '', $4, 'src', 'https://github.com/acme/skills', $5,
			'main', '', '{}', '{}', '[]')`, library, s.name, s.skillID, s.curated, s.originID); err != nil {
			t.Fatalf("store %s before the migration: %v", s.name, err)
		}
	}

	if _, err := Up(ctx, connString); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{"correct": "pstack", "deep": "plugins/acme/tools", "root": "", "alias-name": "", "lookalike": "", "verify": ""}
	rows, err := conn.Query(ctx, `SELECT name, origin_path FROM skills`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) ([2]string, error) {
		var pair [2]string
		return pair, row.Scan(&pair[0], &pair[1])
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("skills = %v, want %d", got, len(want))
	}
	for _, pair := range got {
		if want[pair[0]] != pair[1] {
			t.Errorf("%s's origin_path = %q, want %q", pair[0], pair[1], want[pair[0]])
		}
	}
}
