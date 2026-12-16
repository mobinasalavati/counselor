package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/accountability"
	"konkoor/internal/analytics"
	"konkoor/internal/auth"
	"konkoor/internal/httpapi"
	"konkoor/internal/motivation"
	"konkoor/internal/plans"
	"konkoor/internal/ratelimit"
	"konkoor/internal/reporting"
	"konkoor/internal/students"
	"konkoor/internal/studystats"
	"konkoor/internal/testdb"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

// onDay runs fn with the clock at 12:30 Tehran on the given ISO date and then puts the clock back. A
// report can only be written for today and, until the cutoff, yesterday, so a test that files a report
// for an earlier day does it from that day instead of widening the rule.
func (c *fakeClock) onDay(t *testing.T, date string, fn func()) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, date+"T09:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	saved := c.Now()
	c.set(at)
	defer c.set(saved)
	fn()
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// authEnv is a router over a real migrated database with a controllable rate-limit clock.
type authEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	svc    *auth.Service
	clock  *fakeClock
	logs   *bytes.Buffer
	router http.Handler
}

func newAuthEnv(t *testing.T) *authEnv { return newAuthEnvWith(t, nil) }

// newAuthEnvWith lets a test adjust the router dependencies (trusted proxies, limiter sizes).
func newAuthEnvWith(t *testing.T, tweak func(d *httpapi.Deps, clock *fakeClock)) *authEnv {
	t.Helper()
	pool := testdb.New(t)
	svc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}
	clock := newFakeClock()
	tehran, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	logger, logs := newLogger()
	deps := httpapi.Deps{
		Motivation:     motivation.New(pool, motivation.Options{Location: tehran, CutoffHour: 10, Now: clock.Now}),
		Accountability: accountability.New(pool, accountability.Options{Location: tehran, Now: clock.Now}),
		Logger:         logger,
		DB:             pool,
		Auth:           svc,
		Students:       students.New(pool, svc),
		Plans:          plans.New(pool, plans.Options{Location: tehran, Now: clock.Now}),
		Reporting:      reporting.New(pool, reporting.Options{Location: tehran, CutoffHour: 10, Now: clock.Now}),
		Analytics:      analytics.New(pool, analytics.Options{Location: tehran, Now: clock.Now}),
		Stats:          studystats.New(pool, studystats.Options{Location: tehran, Now: clock.Now}),
		CookieSecure:   true,
		Limits:         httpapi.NewLimits(ratelimit.WithClock(clock.Now)),
	}
	if tweak != nil {
		tweak(&deps, clock)
	}
	return &authEnv{t: t, pool: pool, svc: svc, clock: clock, logs: logs, router: httpapi.NewRouter(deps)}
}

type reqOpt func(*http.Request)

func fromIP(ip string) reqOpt {
	return func(r *http.Request) { r.RemoteAddr = net.JoinHostPort(ip, "4000") }
}
func withHeader(k, v string) reqOpt {
	return func(r *http.Request) { r.Header.Set(k, v) }
}
func withCookie(name, value string) reqOpt {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: name, Value: value}) }
}
func noOrigin() reqOpt { return func(r *http.Request) { r.Header.Del("Origin") } }

// call sends a JSON request from 198.51.100.7 with a same-host Origin unless an option overrides that.
// The router is built without ALLOWED_ORIGINS, so the same-host rule of OriginCheck is what admits it
// (httptest's default Host is example.com).
func (e *authEnv) call(method, target string, body any, opts ...reqOpt) *httptest.ResponseRecorder {
	e.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, rdr)
	req.RemoteAddr = "198.51.100.7:4000"
	req.Header.Set("Origin", "http://example.com")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, o := range opts {
		o(req)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func cookieFrom(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

type errEnvelope struct {
	Error struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

const testPassword = "correct horse battery"

func (e *authEnv) seedCounselor(email string) auth.Counselor {
	e.t.Helper()
	c, err := e.svc.CreateCounselor(context.Background(), email, "Counselor", testPassword)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// loginCounselor logs in over HTTP and returns the cs_session cookie value.
func (e *authEnv) loginCounselor(email string) string {
	e.t.Helper()
	rec := e.call(http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": testPassword})
	c := cookieFrom(rec, httpapi.CounselorCookie)
	if rec.Code != http.StatusOK || c == nil {
		e.t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	return c.Value
}

func (e *authEnv) seedStudent(counselorID int64, accessToken, pin string) int64 {
	e.t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.MinCost)
	if err != nil {
		e.t.Fatal(err)
	}
	var id int64
	err = e.pool.QueryRow(context.Background(),
		`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
		 VALUES ($1, 'Student', 'math', '12', $2, $3) RETURNING id`,
		counselorID, accessToken, string(hash)).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}
