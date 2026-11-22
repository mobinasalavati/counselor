package ai_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/ai"
	"konkoor/internal/ai/aitest"
	"konkoor/internal/store"
	"konkoor/internal/testdb"
)

type genRow struct {
	PlanID           *int64
	Purpose, Model   string
	PromptTokens     *int
	CompletionTokens *int
	Status           string
	Error            *string
}

func genRows(t *testing.T, pool *pgxpool.Pool) []genRow {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT plan_id, purpose, model, prompt_tokens, completion_tokens, status, error
		   FROM ai_generations ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []genRow
	for rows.Next() {
		var r genRow
		if err := rows.Scan(&r.PlanID, &r.Purpose, &r.Model, &r.PromptTokens, &r.CompletionTokens, &r.Status, &r.Error); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// draftPlan inserts the smallest valid ownership chain and returns a draft plan id.
func draftPlan(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	ctx := context.Background()
	var counselor, student, plan int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO counselors (email, password_hash, name) VALUES ('c@example.test', 'hash', 'Counselor') RETURNING id`).
		Scan(&counselor); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
		 VALUES ($1, 'Student', 'math', '12', 'token-1', 'pinhash') RETURNING id`, counselor).Scan(&student); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO study_plans (student_id, start_date, end_date, status)
		 VALUES ($1, '2026-01-01', '2026-01-14', 'draft') RETURNING id`, student).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	return plan
}

type genEnv struct {
	pool *pgxpool.Pool
	plan int64
	logs *bytes.Buffer
}

func newGenEnv(t *testing.T) genEnv {
	t.Helper()
	pool := testdb.New(t)
	return genEnv{pool: pool, plan: draftPlan(t, pool), logs: &bytes.Buffer{}}
}

func (e genEnv) generator(p ai.Provider, timeout time.Duration) *ai.Generator {
	logger := slog.New(slog.NewTextHandler(e.logs, nil))
	return ai.NewGenerator(p, store.New(e.pool), "test-model", timeout, logger)
}

func intPtr(n int) *int { return &n }

func TestGenerate_OKInsertsOneRow(t *testing.T) {
	e := newGenEnv(t)
	fake := &aitest.Fake{Reply: func(ai.Request) (ai.Response, error) {
		return ai.Response{Content: "reply", PromptTokens: intPtr(12), CompletionTokens: intPtr(34)}, nil
	}}
	resp, err := e.generator(fake, time.Second).Generate(context.Background(), e.plan, testRequest(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "reply" {
		t.Errorf("Content = %q", resp.Content)
	}
	rows := genRows(t, e.pool)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want 1", rows)
	}
	r := rows[0]
	if r.Status != "ok" || r.Error != nil || r.Purpose != "analysis_notes" || r.Model != "test-model" ||
		r.PlanID == nil || *r.PlanID != e.plan ||
		r.PromptTokens == nil || *r.PromptTokens != 12 || r.CompletionTokens == nil || *r.CompletionTokens != 34 {
		t.Errorf("row = %+v", r)
	}
}

func TestGenerate_NoPlanIsNullPlanID(t *testing.T) {
	e := newGenEnv(t)
	fake := &aitest.Fake{Reply: aitest.Text("x")}
	if _, err := e.generator(fake, time.Second).Generate(context.Background(), 0, testRequest(), nil); err != nil {
		t.Fatal(err)
	}
	rows := genRows(t, e.pool)
	if len(rows) != 1 || rows[0].PlanID != nil || rows[0].PromptTokens != nil {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestGenerate_UnavailableIsRecordedFailed(t *testing.T) {
	e := newGenEnv(t)
	fake := &aitest.Fake{Reply: func(ai.Request) (ai.Response, error) { return ai.Response{}, ai.ErrUnavailable }}
	_, err := e.generator(fake, time.Second).Generate(context.Background(), e.plan, testRequest(), nil)
	if !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	rows := genRows(t, e.pool)
	if len(rows) != 1 || rows[0].Status != "failed" || rows[0].Error == nil || *rows[0].Error != "unavailable" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestGenerate_TimeoutIsRecordedAsTimeout(t *testing.T) {
	e := newGenEnv(t)
	p := providerFunc(func(ctx context.Context, _ ai.Request) (ai.Response, error) {
		<-ctx.Done()
		return ai.Response{}, ctx.Err()
	})
	start := time.Now()
	_, err := e.generator(p, 150*time.Millisecond).Generate(context.Background(), e.plan, testRequest(), nil)
	if !errors.Is(err, ai.ErrTimeout) {
		t.Fatalf("err = %v, want ErrTimeout", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("Generate took %v", time.Since(start))
	}
	rows := genRows(t, e.pool)
	if len(rows) != 1 || rows[0].Status != "timeout" || rows[0].Error == nil || *rows[0].Error != "timeout" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestGenerate_TimeoutBoundsTheClientRetry(t *testing.T) {
	// One Generate is bounded by the timeout including the client's single retry: a provider
	// that answers 503 forever must still return ErrTimeout/ErrUnavailable inside the budget.
	e := newGenEnv(t)
	srv := aitest.NewServer(t, status(503, "busy"))
	client := ai.NewClient(ai.ClientConfig{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"})
	start := time.Now()
	_, err := e.generator(client, 300*time.Millisecond).Generate(context.Background(), e.plan, testRequest(), nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	if time.Since(start) > 1500*time.Millisecond {
		t.Errorf("Generate took %v, want it bounded by the 300 ms timeout", time.Since(start))
	}
	if rows := genRows(t, e.pool); len(rows) != 1 || rows[0].Status == "ok" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestGenerate_InvalidOutputFromValidate(t *testing.T) {
	e := newGenEnv(t)
	fake := &aitest.Fake{Reply: func(ai.Request) (ai.Response, error) {
		return ai.Response{Content: "not what we wanted", PromptTokens: intPtr(3), CompletionTokens: intPtr(4)}, nil
	}}
	validate := func(string) error { return errors.New("bad shape") }
	_, err := e.generator(fake, time.Second).Generate(context.Background(), e.plan, testRequest(), validate)
	if !errors.Is(err, ai.ErrInvalidOutput) {
		t.Fatalf("err = %v, want ErrInvalidOutput", err)
	}
	if strings.Contains(err.Error(), "bad shape") || strings.Contains(err.Error(), "not what we wanted") {
		t.Errorf("error leaks validator or reply text: %q", err)
	}
	rows := genRows(t, e.pool)
	if len(rows) != 1 || rows[0].Status != "failed" || rows[0].Error == nil || *rows[0].Error != "invalid_output" {
		t.Fatalf("rows = %+v", rows)
	}
	// The call was billed even though the answer was unusable, so the tokens are kept.
	if rows[0].PromptTokens == nil || *rows[0].PromptTokens != 3 || rows[0].CompletionTokens == nil || *rows[0].CompletionTokens != 4 {
		t.Errorf("tokens = %v / %v", rows[0].PromptTokens, rows[0].CompletionTokens)
	}
}

func TestGenerate_CancelledRequestStillRecordsARow(t *testing.T) {
	e := newGenEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	p := providerFunc(func(ctx context.Context, _ ai.Request) (ai.Response, error) {
		cancel()
		<-ctx.Done()
		return ai.Response{}, ctx.Err()
	})
	_, err := e.generator(p, 5*time.Second).Generate(ctx, e.plan, testRequest(), nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	rows := genRows(t, e.pool)
	if len(rows) != 1 || rows[0].Status != "failed" || rows[0].Error == nil || *rows[0].Error != "canceled" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestGenerate_RowSurvivesPlanDeletion(t *testing.T) {
	e := newGenEnv(t)
	fake := &aitest.Fake{Reply: aitest.Text("x")}
	if _, err := e.generator(fake, time.Second).Generate(context.Background(), e.plan, testRequest(), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM study_plans WHERE id = $1`, e.plan); err != nil {
		t.Fatal(err)
	}
	rows := genRows(t, e.pool)
	if len(rows) != 1 || rows[0].PlanID != nil || rows[0].Status != "ok" {
		t.Fatalf("rows = %+v, want the row kept with a NULL plan_id", rows)
	}
}

func TestGenerate_FailedInsertIsLoggedAndDoesNotChangeTheResult(t *testing.T) {
	e := newGenEnv(t)
	fake := &aitest.Fake{Reply: aitest.Text("reply")}
	// A plan id that violates the foreign key makes the insert fail.
	resp, err := e.generator(fake, time.Second).Generate(context.Background(), 987654321, testRequest(), nil)
	if err != nil || resp.Content != "reply" {
		t.Fatalf("resp = %+v, err = %v", resp, err)
	}
	if rows := genRows(t, e.pool); len(rows) != 0 {
		t.Fatalf("rows = %+v", rows)
	}
	if !strings.Contains(e.logs.String(), "analysis_notes") {
		t.Errorf("the failed insert must be logged with the purpose: %q", e.logs.String())
	}
}

func TestGenerate_NeverLogsPromptsOrReplies(t *testing.T) {
	e := newGenEnv(t)
	req := testRequest()
	req.System = "SYSTEM-SECRET"
	req.User = "USER-SECRET"
	fake := &aitest.Fake{Reply: aitest.Text("REPLY-SECRET")}
	// Fail the insert so that the generator logs something.
	if _, err := e.generator(fake, time.Second).Generate(context.Background(), 987654321, req, nil); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"SYSTEM-SECRET", "USER-SECRET", "REPLY-SECRET"} {
		if strings.Contains(e.logs.String(), secret) {
			t.Errorf("log contains %s: %q", secret, e.logs.String())
		}
	}
}

func TestGenerate_PassesTheRequestThrough(t *testing.T) {
	e := newGenEnv(t)
	fake := &aitest.Fake{Reply: aitest.Text("x")}
	req := testRequest()
	if _, err := e.generator(fake, time.Second).Generate(context.Background(), e.plan, req, nil); err != nil {
		t.Fatal(err)
	}
	got := fake.Requests()
	if len(got) != 1 || got[0].User != req.User || got[0].Purpose != req.Purpose {
		t.Fatalf("requests = %+v", got)
	}
}

type providerFunc func(ctx context.Context, req ai.Request) (ai.Response, error)

func (f providerFunc) Complete(ctx context.Context, req ai.Request) (ai.Response, error) {
	return f(ctx, req)
}
