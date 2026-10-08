package auth_test

import "testing"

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
