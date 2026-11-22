package ai_test

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"konkoor/internal/ai"
)

func TestCopyMessageRequest(t *testing.T) {
	mc := ai.MessageContext{
		StartJalali: "۱۴۰۵/۰۱/۰۱", EndJalali: "۱۴۰۵/۰۱/۰۷", Days: 7,
		Tasks: []ai.MessageTask{
			{SubjectName: "زیست", Title: "فصل اول گردش مواد", TaskType: "test", Unit: "question", Target: 100},
		},
	}
	req := ai.CopyMessageRequest(mc)
	if req.MaxTokens != 300 || req.Purpose != ai.PurposeCopyMessage {
		t.Fatalf("MaxTokens=%d Purpose=%s", req.MaxTokens, req.Purpose)
	}
	assertStrictSchema(t, req.Schema)
	for _, w := range []string{"۱۴۰۵/۰۱/۰۱", "۱۴۰۵/۰۱/۰۷", "فصل اول گردش مواد"} {
		if !strings.Contains(req.User, w) {
			t.Errorf("user message lacks %q:\n%s", w, req.User)
		}
	}
	if strings.Contains(req.User, "student_notes") {
		t.Error("the copy message must not carry notes")
	}
	if _, ok := jsonPart(t, req.User)["name"]; ok {
		t.Error("top-level name key present")
	}
	for _, w := range []string{"intro", "closing", "دانش‌آموز"} {
		if !strings.Contains(req.System, w) {
			t.Errorf("system prompt lacks %q", w)
		}
	}
}

func TestParseMessageParts(t *testing.T) {
	got, err := ai.ParseMessageParts(`{"intro":" این هفته هم می‌توانی! ","closing":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if got.Intro != "این هفته هم می‌توانی!" || got.Closing != "" {
		t.Errorf("got %+v", got)
	}
}

func TestParseMessageCleansAndCuts(t *testing.T) {
	long := strings.Repeat("ک", 500)
	got, err := ai.ParseMessageParts(`{"intro":"` + long + `","closing":"موفق باش\u202e"}`)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got.Intro); n != 400 {
		t.Errorf("intro runes = %d", n)
	}
	if got.Closing != "موفق باش" {
		t.Errorf("closing = %q", got.Closing)
	}
}

// The intro and closing sit above and below the Go-built task list: a model must not be able to forge a
// task line (a newline and a bullet) in them.
func TestParseMessagePartsFlattensLineStructure(t *testing.T) {
	got, err := ai.ParseMessageParts(`{"intro":"آماده باش!\n\n• ریاضی — تست فصل\t\tبزن\r\nموفق","closing":"•  تا\nبعد "}`)
	if err != nil {
		t.Fatal(err)
	}
	if got.Intro != "آماده باش! ریاضی — تست فصل بزن موفق" {
		t.Errorf("intro = %q", got.Intro)
	}
	if got.Closing != "تا بعد" {
		t.Errorf("closing = %q", got.Closing)
	}
	for _, s := range []string{got.Intro, got.Closing} {
		if strings.ContainsAny(s, "\n\r\t•") || strings.Contains(s, "  ") {
			t.Errorf("%q keeps line structure or repeated spaces", s)
		}
	}
}

func TestParseMessagePartsInvalid(t *testing.T) {
	cases := map[string]string{
		"empty intro":           `{"intro":"  ","closing":"x"}`,
		"missing intro":         `{"closing":"x"}`,
		"extra key":             `{"intro":"x","closing":"y","z":1}`,
		"not json":              `سلام`,
		"trailing data":         `{"intro":"x","closing":"y"} {}`,
		"persian digit intro":   `{"intro":"این هفته ۹۹۹ تست بزن","closing":"x"}`,
		"ascii digit intro":     `{"intro":"do 999 tests","closing":"x"}`,
		"arabic digit intro":    `{"intro":"این هفته ٩٩٩ تست","closing":"x"}`,
		"persian digit closing": `{"intro":"x","closing":"۱۲ روز"}`,
		"ascii digit closing":   `{"intro":"x","closing":"in 12 days"}`,
		"only a bullet intro":   `{"intro":" • \n ","closing":"x"}`,
	}
	for name, c := range cases {
		if _, err := ai.ParseMessageParts(c); !errors.Is(err, ai.ErrInvalidOutput) {
			t.Errorf("%s: err = %v, want ErrInvalidOutput", name, err)
		}
	}
}
