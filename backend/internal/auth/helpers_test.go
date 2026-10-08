package auth_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/testdb"
)

var ctx = context.Background()

// newService returns a service on a fresh migrated database; MinCost keeps bcrypt fast in tests.
func newService(t *testing.T) (*auth.Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	svc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	return svc, pool
}

func seedCounselor(t *testing.T, svc *auth.Service, email string) auth.Counselor {
	t.Helper()
	c, err := svc.CreateCounselor(ctx, email, "Counselor", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func insertStudent(t *testing.T, pool *pgxpool.Pool, counselorID int64, accessToken, pin string) int64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = pool.QueryRow(ctx,
		`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
		 VALUES ($1, 'Student', 'math', '12', $2, $3) RETURNING id`,
		counselorID, accessToken, string(hash)).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}
