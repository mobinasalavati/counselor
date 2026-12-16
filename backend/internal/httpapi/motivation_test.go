package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
)

func TestMotivationRoutesOwnershipAndRecoveryDraftAccess(t *testing.T) {
	w := newStudentWorld(t)
	draft := fmt.Sprintf("/api/v1/s/me/report-drafts/%d/2026-10-08", w.plan)
	body := map[string]any{"revision": 0, "base_report_revision": 0, "task_revision": "fixture", "data": map[string]any{"values": map[string]string{"note": "پیش‌نویس"}}}
	if r := w.s.do(http.MethodPut, draft, body); r.Code != 200 {
		t.Fatalf("draft route %d %s", r.Code, r.Body.String())
	}
	if r := w.s.do(http.MethodGet, "/api/v1/s/me/motivation", nil); r.Code != 200 {
		t.Fatalf("motivation %d %s", r.Code, r.Body.String())
	}
	other := w.e.newStudent(w.cn.id, "two")
	if r := other.do(http.MethodGet, draft, nil); r.Code != 404 {
		t.Fatalf("draft leaked %d %s", r.Code, r.Body.String())
	}
	if r := w.cn.do(http.MethodGet, draft, nil); r.Code != 401 {
		t.Fatalf("counselor read private draft %d", r.Code)
	}
	report := w.s.put("2026-10-08", w.bothEntries(2, 1, 1, 0))
	if report.Code != 200 {
		t.Fatalf("report %d %s", report.Code, report.Body.String())
	}
	if r := w.s.do(http.MethodGet, draft, nil); r.Code != 200 || decodeJSON[map[string]any](t, r)["report"] == nil {
		t.Fatalf("draft conflict must expose own current receipt: %d %s", r.Code, r.Body.String())
	}
	review := fmt.Sprintf("/api/v1/plans/%d/reports/2026-10-08/review", w.plan)
	if r := w.cn.do(http.MethodPut, review, map[string]any{"report_revision": 1, "reaction": "encourage", "message": "ادامه بده"}); r.Code != 200 {
		t.Fatalf("review %d %s", r.Code, r.Body.String())
	}
	if r := w.s.do(http.MethodGet, fmt.Sprintf("/api/v1/s/me/plans/%d/reports/2026-10-08/review", w.plan), nil); r.Code != 200 {
		t.Fatalf("student feedback %d %s", r.Code, r.Body.String())
	}
	listed := w.s.do(http.MethodGet, studentReportsPath, nil)
	view := decodeJSON[struct {
		Reports []struct {
			Feedback any `json:"feedback"`
		} `json:"reports"`
	}](t, listed)
	if listed.Code != 200 || len(view.Reports) != 1 || view.Reports[0].Feedback == nil {
		t.Fatalf("batch feedback missing %d %s", listed.Code, listed.Body.String())
	}
	stranger := w.e.newCounselor("foreign@example.test")
	if r := stranger.do(http.MethodGet, review, nil); r.Code != 404 {
		t.Fatalf("review ownership %d %s", r.Code, r.Body.String())
	}
}
