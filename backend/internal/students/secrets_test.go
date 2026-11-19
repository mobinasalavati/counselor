package students_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"konkoor/internal/students"
)

func TestCreate_ReturnsTheSameStudentGetReports(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	got, err := e.svc.Create(ctx, cid, students.CreateInput{Name: "Sara", Track: "math", Grade: "12", TargetRank: ptr(500), ExamDate: ptr("2027-06-20")})
	if err != nil {
		t.Fatal(err)
	}
	d, err := e.svc.Get(ctx, cid, got.Student.ID)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(got.Student)
	b, _ := json.Marshal(d.Student)
	if string(a) != string(b) {
		t.Fatalf("Create student = %s, Get student = %s", a, b)
	}
}

func TestCreatedAndDetail_NeverPrintTheirSecrets(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	c := e.student(cid, "Sara")
	d, err := e.svc.Get(ctx, cid, c.Student.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.Pin == "" || c.AccessToken == "" || d.AccessToken == "" {
		t.Fatal("fixtures must carry secrets")
	}

	var text, js bytes.Buffer
	tl, jl := slog.New(slog.NewTextHandler(&text, nil)), slog.New(slog.NewJSONHandler(&js, nil))
	tl.Info("x", "created", c, "detail", d)
	jl.Info("x", "created", c, "detail", d)

	outputs := map[string]string{
		"slog text": text.String(), "slog json": js.String(),
		"created %v": fmt.Sprintf("%v", c), "created %+v": fmt.Sprintf("%+v", c), "created %#v": fmt.Sprintf("%#v", c), "created %s": fmt.Sprintf("%s", c),
		"detail %v": fmt.Sprintf("%v", d), "detail %+v": fmt.Sprintf("%+v", d), "detail %#v": fmt.Sprintf("%#v", d), "detail %s": fmt.Sprintf("%s", d),
		"created ptr %v": fmt.Sprintf("%v", &c), "detail ptr %+v": fmt.Sprintf("%+v", &d),
	}
	for name, out := range outputs {
		if strings.Contains(out, c.AccessToken) {
			t.Errorf("%s leaks the access token: %s", name, out)
		}
		if strings.Contains(out, `"`+c.Pin+`"`) || strings.Contains(out, "Pin:"+c.Pin) || strings.Contains(out, "pin="+c.Pin) {
			t.Errorf("%s leaks the PIN: %s", name, out)
		}
	}
}

func TestCreatedAndDetail_JSONStillCarriesTheirFields(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	c := e.student(cid, "Sara")
	d, err := e.svc.Get(ctx, cid, c.Student.ID)
	if err != nil {
		t.Fatal(err)
	}

	var cm map[string]any
	b, _ := json.Marshal(c)
	if err := json.Unmarshal(b, &cm); err != nil {
		t.Fatal(err)
	}
	if cm["pin"] != c.Pin || cm["access_token"] != c.AccessToken || cm["access_path"] != c.AccessPath || cm["student"] == nil {
		t.Errorf("Created JSON = %s", b)
	}
	var dm map[string]any
	b, _ = json.Marshal(d)
	if err := json.Unmarshal(b, &dm); err != nil {
		t.Fatal(err)
	}
	if dm["access_token"] != d.AccessToken || dm["access_path"] != d.AccessPath || dm["name"] != "Sara" || dm["subjects"] == nil {
		t.Errorf("Detail JSON = %s", b)
	}
}

func TestReads_NeverExposeThePinOrInternalColumns(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	c := e.student(cid, "Sara")

	d, err := e.svc.Get(ctx, cid, c.Student.ID)
	if err != nil {
		t.Fatal(err)
	}
	list, err := e.svc.List(ctx, cid, false)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	var hash string
	if err := e.pool.QueryRow(ctx, `SELECT pin_hash FROM students WHERE id = $1`, c.Student.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}

	detailJSON, _ := json.Marshal(d)
	listJSON, _ := json.Marshal(list)
	for name, b := range map[string][]byte{"detail": detailJSON, "list": listJSON} {
		var raw any
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatal(err)
		}
		for _, banned := range []string{"pin", "pin_hash", "updated_at"} {
			if hasKey(raw, banned) {
				t.Errorf("%s JSON must not contain key %q: %s", name, banned, b)
			}
		}
		if strings.Contains(string(b), hash) {
			t.Errorf("%s JSON contains the PIN hash", name)
		}
		if strings.Contains(string(b), `"`+c.Pin+`"`) {
			t.Errorf("%s JSON contains the PIN created earlier: %s", name, b)
		}
	}
}

func hasKey(v any, key string) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if k == key || hasKey(child, key) {
				return true
			}
		}
	case []any:
		for _, child := range x {
			if hasKey(child, key) {
				return true
			}
		}
	}
	return false
}
