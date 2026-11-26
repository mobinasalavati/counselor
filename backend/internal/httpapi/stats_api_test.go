package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const studentStatsPath = "/api/v1/s/me/stats"

type statsBody struct {
	Scale        string   `json:"scale"`
	From         string   `json:"from"`
	To           string   `json:"to"`
	Today        string   `json:"today"`
	PlanDays     int      `json:"plan_days"`
	RecordedDays int      `json:"recorded_days"`
	TotalMinutes *int     `json:"total_minutes"`
	Questions    int64    `json:"questions"`
	ScorePct     *float64 `json:"score_pct"`
	Days         []struct {
		Date    string `json:"date"`
		Status  string `json:"status"`
		Minutes *int   `json:"minutes"`
	} `json:"days"`
	Subjects []any `json:"subjects"`
	Amounts  []any `json:"amounts"`
	Entries  []any `json:"entries"`
}

func counselorStatsPath(studentID string) string { return "/api/v1/students/" + studentID + "/stats" }

func TestStats_HTTP_Student(t *testing.T) {
	w := newStudentWorld(t)
	if rec := w.s.put(reportDay, w.bothEntries(2.5, 8, 2, 1)); rec.Code != http.StatusOK {
		t.Fatalf("put report = %d %s", rec.Code, rec.Body.String())
	}

	rec := w.s.do(http.MethodGet, studentStatsPath, nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("stats = %d %s (Cache-Control %q)", rec.Code, rec.Body.String(), rec.Header().Get("Cache-Control"))
	}
	s := decodeJSON[statsBody](t, rec)
	// 2026-10-08 is a Thursday: the week is Sat 2026-10-03..Fri 2026-10-09.
	if s.Scale != "week" || s.From != "2026-10-03" || s.To != "2026-10-09" || s.Today != reportDay || len(s.Days) != 7 {
		t.Fatalf("stats = %s", rec.Body.String())
	}
	if s.Days[5].Status != "recorded" || s.Days[5].Minutes == nil || *s.Days[5].Minutes != 75 ||
		s.Days[0].Status != "missing" || s.Days[6].Status != "future" {
		t.Errorf("days = %+v", s.Days)
	}
	if s.PlanDays != 6 || s.RecordedDays != 1 || s.TotalMinutes == nil || *s.TotalMinutes != 75 || s.Questions != 11 {
		t.Errorf("totals = %s", rec.Body.String())
	}
	if s.Subjects == nil || s.Amounts == nil || s.Entries == nil || len(s.Entries) != 0 {
		t.Errorf("lists must be arrays (entries empty outside the day scale): %s", rec.Body.String())
	}
	for _, banned := range []string{`"student_id"`, `"plan_id"`} {
		if strings.Contains(rec.Body.String(), banned) {
			t.Errorf("stats leak %s: %s", banned, rec.Body.String())
		}
	}

	day := decodeJSON[statsBody](t, w.s.do(http.MethodGet, studentStatsPath+"?scale=day&date="+reportDay, nil))
	if day.Scale != "day" || len(day.Days) != 1 || len(day.Entries) != 2 {
		t.Errorf("day stats = %+v", day)
	}

	bad := w.s.do(http.MethodGet, studentStatsPath+"?scale=year", nil)
	if bad.Code != http.StatusBadRequest || fieldsOf(t, bad)["scale"] != "invalid_scale" {
		t.Errorf("scale=year = %d %s", bad.Code, bad.Body.String())
	}
	future := w.s.do(http.MethodGet, studentStatsPath+"?date=2026-10-09", nil)
	if future.Code != http.StatusBadRequest || fieldsOf(t, future)["date"] != "in_the_future" {
		t.Errorf("future date = %d %s", future.Code, future.Body.String())
	}
}

func TestStats_HTTP_Counselor(t *testing.T) {
	w := newStudentWorld(t)
	if rec := w.s.put(reportDay, w.bothEntries(2.5, 8, 2, 1)); rec.Code != http.StatusOK {
		t.Fatalf("put report = %d %s", rec.Code, rec.Body.String())
	}
	rec := w.cn.do(http.MethodGet, counselorStatsPath(itoa(w.s.id))+"?scale=month&date=2026-10-08", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("stats = %d %s", rec.Code, rec.Body.String())
	}
	s := decodeJSON[statsBody](t, rec)
	// 2026-10-08 is 1405/07/16: Mehr 1405 is 2026-09-23..2026-10-22.
	if s.Scale != "month" || s.From != "2026-09-23" || s.To != "2026-10-22" || len(s.Days) != 30 || s.RecordedDays != 1 {
		t.Errorf("stats = %s", rec.Body.String())
	}

	bad := w.cn.do(http.MethodGet, counselorStatsPath(itoa(w.s.id))+"?date=2026-02-30", nil)
	if bad.Code != http.StatusBadRequest || fieldsOf(t, bad)["date"] != "invalid_date" {
		t.Errorf("bad date = %d %s", bad.Code, bad.Body.String())
	}
}

func TestStats_HTTP_ForeignStudentIs404(t *testing.T) {
	w := newStudentWorld(t)
	other := w.e.newCounselor("b@example.test")
	foreign := other.createStudent("Other")
	for name, id := range map[string]string{
		"another counselor's student": fmt.Sprint(foreign.Student.ID),
		"missing":                     "999999",
		"non-numeric":                 "abc",
	} {
		rec := w.cn.do(http.MethodGet, counselorStatsPath(id), nil)
		if rec.Code != http.StatusNotFound || errorCode(t, rec) != "not_found" {
			t.Errorf("%s: %d %s, want 404 not_found", name, rec.Code, rec.Body.String())
		}
	}
	// The owner still reads them.
	if rec := other.do(http.MethodGet, counselorStatsPath(fmt.Sprint(foreign.Student.ID)), nil); rec.Code != http.StatusOK {
		t.Errorf("owner: %d %s", rec.Code, rec.Body.String())
	}
}
