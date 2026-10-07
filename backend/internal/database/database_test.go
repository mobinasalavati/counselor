package database_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/database"
	"konkoor/internal/testdb"
)

func TestMigrate_AppliesBaselineAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	dbURL := testdb.NewEmpty(t)

	if err := database.Migrate(ctx, dbURL); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	if err := database.Migrate(ctx, dbURL); err != nil {
		t.Fatalf("second migrate must be a no-op: %v", err)
	}

	pool, err := database.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	assertCount(t, pool, "SELECT count(*) FROM pg_extension WHERE extname = 'btree_gist'", 1)
	assertCount(t, pool, "SELECT count(*) FROM goose_db_version WHERE version_id = 1", 1)
}

func TestMigrate_ConcurrentCallsApplyOnce(t *testing.T) {
	ctx := context.Background()
	dbURL := testdb.NewEmpty(t)

	const workers = 4
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = database.Migrate(ctx, dbURL)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("concurrent migrate #%d: %v", i, err)
		}
	}

	pool, err := database.NewPool(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	assertCount(t, pool, "SELECT count(*) FROM goose_db_version WHERE version_id = 1", 1)
}

func TestNewPool_FailsOnUnreachableDatabase(t *testing.T) {
	_, err := database.NewPool(context.Background(), "postgres://nobody:x@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	if err == nil {
		t.Fatal("expected error")
	}
}

func assertCount(t *testing.T, pool *pgxpool.Pool, query string, want int) {
	t.Helper()
	var got int
	if err := pool.QueryRow(context.Background(), query).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if got != want {
		t.Errorf("%s = %d, want %d", query, got, want)
	}
}
