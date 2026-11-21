package database_test

import (
	"context"
	"database/sql"
	"io/fs"
	"slices"
	"sort"
	"testing"

	"github.com/pressly/goose/v3"

	dbassets "konkoor/db"
	"konkoor/internal/database"
	"konkoor/internal/testdb"
)

var wantTables = []string{
	"ai_generations",
	"counselor_sessions",
	"counselors",
	"daily_reports",
	"plan_analyses",
	"plan_subject_analyses",
	"student_sessions",
	"students",
	"study_plans",
	"subjects",
	"task_progress",
	"tasks",
}

var wantFunctions = []string{
	"enforce_plan_subject_analysis_same_student",
	"enforce_progress_matches_task_type",
	"guard_task_type_after_progress",
	"set_updated_at",
}

func publicTables(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(),
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_type = 'BASE TABLE' AND table_name <> 'goose_db_version'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	return names
}

func ourFunctions(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(),
		`SELECT p.proname FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public'
		   AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')`) // skip btree_gist's own functions
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	return names
}

func TestMigrate_CreatesExactlyTheSpecTables(t *testing.T) {
	ctx := context.Background()
	dbURL := testdb.NewEmpty(t)
	if err := database.Migrate(ctx, dbURL); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if got := publicTables(t, db); !slices.Equal(got, wantTables) {
		t.Fatalf("tables = %v, want %v", got, wantTables)
	}
	if got := ourFunctions(t, db); !slices.Equal(got, wantFunctions) {
		t.Fatalf("functions = %v, want %v", got, wantFunctions)
	}
}

func TestMigrations_DownThenUpRoundTrip(t *testing.T) {
	ctx := context.Background()
	dbURL := testdb.NewEmpty(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	migrations, err := fs.Sub(dbassets.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTables) {
		t.Fatalf("after up tables = %v", got)
	}

	// roll back everything after the Phase 1 baseline (version 1)
	if _, err := provider.DownTo(ctx, 1); err != nil {
		t.Fatalf("down to 1: %v", err)
	}
	if got := publicTables(t, db); len(got) != 0 {
		t.Fatalf("tables left after down = %v", got)
	}
	if got := ourFunctions(t, db); len(got) != 0 {
		t.Fatalf("functions left after down = %v", got)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTables) {
		t.Fatalf("after second up tables = %v", got)
	}
}
