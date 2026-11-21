package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"

	"konkoor/internal/httpapi"
)

// studentClient sends requests with one student's session cookie.
type studentClient struct {
	e      *authEnv
	id     int64
	cookie string
}

// newStudent seeds a student of the counselor and logs in through the real verify-pin route (the
// per-client limit allows a handful of logins per test).
func (e *authEnv) newStudent(counselorID int64, label string) *studentClient {
	e.t.Helper()
	id := e.seedStudent(counselorID, tok(label), "1234")
	rec := e.call(http.MethodPost, verifyURL(tok(label)), pinBody("1234"))
	c := cookieFrom(rec, httpapi.StudentCookie)
	if rec.Code != http.StatusNoContent || c == nil {
		e.t.Fatalf("student login failed: %d %s", rec.Code, rec.Body.String())
	}
	return &studentClient{e: e, id: id, cookie: c.Value}
}

func (s *studentClient) do(method, target string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	s.e.t.Helper()
	return s.e.call(method, target, body, append([]reqOpt{withCookie(httpapi.StudentCookie, s.cookie)}, opts...)...)
}

// insertTaskID seeds a task of the given type directly and returns its id.
func (e *authEnv) insertTaskID(planID, studentID, subjectID int64, taskType string) int64 {
	e.t.Helper()
	unit := "page"
	if taskType == "test" {
		unit = "question"
	}
	var id int64
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit)
		 VALUES ($1, $2, $3, 'Work', $4::text, 100, $5) RETURNING id`,
		planID, studentID, subjectID, taskType, unit).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *authEnv) insertStudyTask(planID, studentID, subjectID int64) int64 {
	e.t.Helper()
	return e.insertTaskID(planID, studentID, subjectID, "study")
}

func (e *authEnv) insertSubject(studentID int64, name string) int64 {
	e.t.Helper()
	var id int64
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, $2, 'medium') RETURNING id`,
		studentID, name).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

// activePlanFor gives the student an active plan 2026-10-01..2026-10-31 with one study and one test task.
func (e *authEnv) activePlanFor(studentID int64) (planID, studyTaskID, testTaskID int64) {
	e.t.Helper()
	subj := e.insertSubject(studentID, "Math")
	planID = e.insertPlan(studentID, "active", "2026-10-01", "2026-10-31")
	studyTaskID = e.insertStudyTask(planID, studentID, subj)
	testTaskID = e.insertTaskID(planID, studentID, subj, "test")
	return planID, studyTaskID, testTaskID
}

// countReports counts the student's daily reports, to prove a refused request wrote nothing.
func (e *authEnv) countReports(studentID int64) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM daily_reports WHERE student_id = $1`, studentID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}
