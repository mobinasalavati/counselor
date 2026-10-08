package auth_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestPurgeExpiredSessions_DeletesOnlyExpiredRowsFromBothTables(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	sid := insertStudent(t, pool, cid, "tok-1", "1234")
	if _, _, err := svc.LoginCounselor(ctx, "a@example.test", "correct horse battery"); err != nil { // live
		t.Fatal(err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil { // live
		t.Fatal(err)
	}
	pool.Exec(ctx, `INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	                VALUES (decode('aa01','hex'), $1, now() - interval '1 hour')`, cid)
	pool.Exec(ctx, `INSERT INTO student_sessions (token_hash, student_id, expires_at)
	                VALUES (decode('bb01','hex'), $1, now() - interval '1 hour')`, sid)

	n, err := svc.PurgeExpiredSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("purged = %d, want 2", n)
	}
	if c, s := count(t, pool, `SELECT count(*) FROM counselor_sessions`), count(t, pool, `SELECT count(*) FROM student_sessions`); c != 1 || s != 1 {
		t.Errorf("live sessions left: counselor=%d student=%d, want 1 and 1", c, s)
	}
}

func TestRunPurgeLoop_NonPositiveIntervalReturnsImmediately(t *testing.T) {
	svc, _ := newService(t)
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		svc.RunPurgeLoop(c, slog.New(slog.NewTextHandler(io.Discard, nil)), 0)
		close(done)
	}()
	select {
	case <-done:
	case <-c.Done():
		t.Fatal("RunPurgeLoop did not return for a non-positive interval")
	}
}

func TestRunPurgeLoop_PurgesExpiredRowsBeforeCancellation(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	pool.Exec(ctx, `INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	                VALUES (decode('aa01','hex'), $1, now() - interval '1 hour')`, cid)

	c, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		svc.RunPurgeLoop(c, slog.New(slog.NewTextHandler(io.Discard, nil)), 10*time.Millisecond)
		close(done)
	}()

	deadline := time.Now().Add(10 * time.Second)
	for count(t, pool, `SELECT count(*) FROM counselor_sessions`) != 0 {
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatal("expired session was not purged")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Rows inserted later are purged by the ticker, not only by the initial run.
	pool.Exec(ctx, `INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	                VALUES (decode('aa02','hex'), $1, now() - interval '1 hour')`, cid)
	for count(t, pool, `SELECT count(*) FROM counselor_sessions`) != 0 {
		if time.Now().After(deadline) {
			cancel()
			<-done
			t.Fatal("expired session was not purged by the ticker")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunPurgeLoop did not stop after cancellation")
	}
}
