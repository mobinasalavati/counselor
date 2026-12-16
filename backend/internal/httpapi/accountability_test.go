package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestNightlyPolicyRoutesAreOwnedAndGateCannotHideRecovery(t *testing.T) {
	w := newStudentWorld(t)
	path := fmt.Sprintf("/api/v1/students/%d/reporting-policy", w.s.id)
	r := w.cn.do(http.MethodPut, path, map[string]any{"enabled": true, "deadline_minutes": 1380})
	if r.Code != 200 {
		t.Fatalf("set policy: %d %s", r.Code, r.Body.String())
	}
	status := w.s.do(http.MethodGet, "/api/v1/s/me/reporting-status", nil)
	if status.Code != 200 {
		t.Fatalf("status: %d %s", status.Code, status.Body.String())
	}
	w.e.pool.Exec(context.Background(), `UPDATE report_obligations SET due_at=report_date::timestamp AT TIME ZONE 'Asia/Tehran' WHERE student_id=$1`, w.s.id)
	// A future-day obligation is not overdue yet; move its day to today for an overdue fixture.
	w.e.pool.Exec(context.Background(), `DELETE FROM report_obligations WHERE student_id=$1`, w.s.id)
	var id int64
	if err := w.e.pool.QueryRow(context.Background(), `INSERT INTO report_obligations(student_id,plan_id,report_date,due_at) VALUES($1,$2,'2026-10-08','2026-10-08T00:01:00+03:30') RETURNING id`, w.s.id, w.plan).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if r := w.s.do(http.MethodGet, studentPlanPath, nil); r.Code != 409 {
		t.Fatalf("guard: %d %s", r.Code, r.Body.String())
	}
	if r := w.s.do(http.MethodGet, fmt.Sprintf("/api/v1/s/me/report-obligations/%d", id), nil); r.Code != 200 {
		t.Fatalf("recovery: %d %s", r.Code, r.Body.String())
	}
	r = w.s.do(http.MethodPut, fmt.Sprintf("/api/v1/s/me/report-obligations/%d", id), nil, rawJSON(`{}`))
	if r.Code != 400 {
		t.Fatalf("empty recovery: %d %s", r.Code, r.Body.String())
	}
}
