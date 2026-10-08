package txn_test

import (
	"context"
	"errors"
	"testing"

	"konkoor/internal/store"
	"konkoor/internal/testdb"
	"konkoor/internal/txn"
)

func TestRun_CommitsOnNilAndRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	create := func(q *store.Queries, email string) error {
		_, err := q.CreateCounselor(ctx, store.CreateCounselorParams{Email: email, PasswordHash: "h", Name: "n"})
		return err
	}
	count := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM counselors`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	boom := errors.New("boom")
	err := txn.Run(ctx, pool, func(q *store.Queries) error {
		if err := create(q, "rolled@example.test"); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) || count() != 0 {
		t.Fatalf("rollback: err=%v count=%d", err, count())
	}

	if err := txn.Run(ctx, pool, func(q *store.Queries) error { return create(q, "kept@example.test") }); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatalf("commit: count=%d", count())
	}
}
