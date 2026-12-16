package database_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	dbassets "konkoor/db"
	"konkoor/internal/database"
	"konkoor/internal/testdb"
)

// wantTablesThrough11 is the schema after migration 00011, before the nightly-reporting
// (00012) and report-motivation (00013) migrations.
var wantTablesThrough11 = []string{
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

var wantTables = []string{
	"ai_generations",
	"counselor_sessions",
	"counselors",
	"daily_reports",
	"motivation_badges",
	"motivation_config",
	"motivation_enrollments",
	"motivation_goals",
	"motivation_points",
	"motivation_weeks",
	"plan_analyses",
	"plan_explanations",
	"plan_subject_analyses",
	"report_drafts",
	"report_obligations",
	"report_reviews",
	"student_reporting_policies",
	"student_sessions",
	"students",
	"study_plans",
	"subjects",
	"task_progress",
	"tasks",
}

var wantFunctions = []string{
	"detach_plan_report_drafts",
	"enforce_plan_subject_analysis_same_student",
	"enforce_progress_matches_task_type",
	"guard_task_type_after_progress",
	"set_updated_at",
	"settle_obligation_report_draft",
}

var wantFunctionsThrough11 = []string{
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

// the operator's monthly cost query (Phase 9) filters ai_generations by created_at.
func aiCreatedAtIndexDef(t *testing.T, db *sql.DB) (string, bool) {
	t.Helper()
	var def string
	err := db.QueryRowContext(context.Background(),
		`SELECT indexdef FROM pg_indexes WHERE schemaname = 'public' AND indexname = 'ai_generations_created_at_idx'`).Scan(&def)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return def, true
}

func TestMigrations_AIGenerationsCreatedAtIndex(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("pgx", testdb.NewEmpty(t))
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
	def, found := aiCreatedAtIndexDef(t, db)
	if !found || !strings.Contains(def, "(created_at)") {
		t.Fatalf("after up: index present = %v, def = %q", found, def)
	}

	// Migration 00010 alone: rolling back to 9 drops the index and keeps the table.
	if _, err := provider.DownTo(ctx, 9); err != nil {
		t.Fatalf("down to 9: %v", err)
	}
	if _, found := aiCreatedAtIndexDef(t, db); found {
		t.Fatal("index still present after down to 9")
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTablesThrough11) {
		t.Fatalf("tables after down to 9 = %v", got)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if _, found := aiCreatedAtIndexDef(t, db); !found {
		t.Fatal("index missing after the second up")
	}
}

// Migration 00011 adds the nullable task_progress.minutes column (legacy rows stay NULL).
func progressMinutesNullable(t *testing.T, db *sql.DB) (string, bool) {
	t.Helper()
	var nullable string
	err := db.QueryRowContext(context.Background(),
		`SELECT is_nullable FROM information_schema.columns
		 WHERE table_schema = 'public' AND table_name = 'task_progress' AND column_name = 'minutes'`).Scan(&nullable)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return nullable, true
}

func TestMigration00011_MinutesColumn(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("pgx", testdb.NewEmpty(t))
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
	if nullable, found := progressMinutesNullable(t, db); !found || nullable != "YES" {
		t.Fatalf("after up: column present = %v, is_nullable = %q", found, nullable)
	}

	if _, err := provider.DownTo(ctx, 10); err != nil {
		t.Fatalf("down to 10: %v", err)
	}
	if _, found := progressMinutesNullable(t, db); found {
		t.Fatal("minutes column still present after down to 10")
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTablesThrough11) {
		t.Fatalf("tables after down to 10 = %v", got)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if _, found := progressMinutesNullable(t, db); !found {
		t.Fatal("minutes column missing after the second up")
	}
}

// Migrations 00012 and 00013 add the reporting and motivation tables plus two trigger
// functions; rolling back to 11 must restore exactly the earlier schema.
func TestMigrations_00012And00013_DownToElevenRoundTrip(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("pgx", testdb.NewEmpty(t))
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
	if got := ourFunctions(t, db); !slices.Equal(got, wantFunctions) {
		t.Fatalf("functions after up = %v, want %v", got, wantFunctions)
	}

	if _, err := provider.DownTo(ctx, 11); err != nil {
		t.Fatalf("down to 11: %v", err)
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTablesThrough11) {
		t.Fatalf("tables after down to 11 = %v, want %v", got, wantTablesThrough11)
	}
	if got := ourFunctions(t, db); !slices.Equal(got, wantFunctionsThrough11) {
		t.Fatalf("functions after down to 11 = %v, want %v", got, wantFunctionsThrough11)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if got := publicTables(t, db); !slices.Equal(got, wantTables) {
		t.Fatalf("tables after second up = %v", got)
	}
}
