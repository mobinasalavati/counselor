package students_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/students"
	"konkoor/internal/testdb"
)

var ctx = context.Background()

func ptr[T any](v T) *T { return &v }

func day(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	auth *auth.Service
	svc  *students.Service
}

// newEnv returns services on a fresh migrated database; MinCost keeps bcrypt fast.
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	a, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, pool: pool, auth: a, svc: students.New(pool, a)}
}

func (e *env) counselor(email string) int64 {
	e.t.Helper()
	c, err := e.auth.CreateCounselor(ctx, email, "Counselor", "correct horse battery")
	if err != nil {
		e.t.Fatal(err)
	}
	return c.ID
}

func (e *env) student(counselorID int64, name string) students.Created {
	e.t.Helper()
	c, err := e.svc.Create(ctx, counselorID, students.CreateInput{Name: name, Track: "math", Grade: "12"})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}
