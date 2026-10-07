package store_test

import (
	"context"
	"testing"

	"konkoor/internal/store"
	"konkoor/internal/testdb"
)

func TestQueries_Ping(t *testing.T) {
	pool := testdb.New(t)
	got, err := store.New(pool).Ping(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Errorf("Ping = %d, want 1", got)
	}
}
