package reporting

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"konkoor/internal/domain"
	"konkoor/internal/numeric"
)

func fp(v float64) *float64 { return &v }
func ip(v int) *int         { return &v }
func sp(v string) *string   { return &v }

func TestCleanInput(t *testing.T) {
	longOK := strings.Repeat(string(rune(0x0627)), 2000)
	tooLong := strings.Repeat(string(rune(0x0627)), 2001)
	many := make([]EntryInput, 101)
	for i := range many {
		many[i] = EntryInput{TaskID: int64(i + 1), Minutes: ip(0), Amount: fp(1)}
	}
	cases := []struct {
		name string
		in   UpsertInput
		want map[string]string
	}{
		{"note 2000 runes ok", UpsertInput{Note: &longOK}, map[string]string{}},
		{"note 2001 runes", UpsertInput{Note: &tooLong}, map[string]string{"note": "too_long"}},
		{"note NUL", UpsertInput{Note: sp("a\x00b")}, map[string]string{"note": "invalid"}},
		{"note invalid utf8", UpsertInput{Note: sp("a\xffb")}, map[string]string{"note": "invalid"}},
		{"note blank", UpsertInput{Note: sp("   ")}, map[string]string{}},
		{"nil note nil entries", UpsertInput{}, map[string]string{}},
		{"empty entries", UpsertInput{Entries: []EntryInput{}}, map[string]string{}},
		{"too many entries", UpsertInput{Entries: many}, map[string]string{"entries": "too_many"}},
		{"task_id zero", UpsertInput{Entries: []EntryInput{{TaskID: 0, Minutes: ip(0), Amount: fp(1)}}}, map[string]string{"entries[0].task_id": "required"}},
		{"task_id negative", UpsertInput{Entries: []EntryInput{{TaskID: -3, Minutes: ip(0), Amount: fp(1)}}}, map[string]string{"entries[0].task_id": "required"}},
		{"duplicate task_id", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(1)}, {TaskID: 1, Minutes: ip(0), Amount: fp(2)}}},
			map[string]string{"entries[1].task_id": "duplicate"}},
		{"amount NaN", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(math.NaN())}}}, map[string]string{"entries[0].amount": "invalid_number"}},
		{"amount Inf", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(math.Inf(1))}}}, map[string]string{"entries[0].amount": "invalid_number"}},
		{"amount negative", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(-1)}}}, map[string]string{"entries[0].amount": "invalid_number"}},
		{"amount 3 decimals", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(1.005)}}}, map[string]string{"entries[0].amount": "invalid_number"}},
		{"amount too large", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(1e9)}}}, map[string]string{"entries[0].amount": "invalid_number"}},
		{"amount zero", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(0)}}}, map[string]string{}},
		{"amount half", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(0.5)}}}, map[string]string{}},
		{"count negative", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Correct: ip(-1), Wrong: ip(0), Blank: ip(0)}}}, map[string]string{"entries[0].correct": "invalid_count"}},
		{"count too large", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Correct: ip(1_000_001), Wrong: ip(0), Blank: ip(0)}}}, map[string]string{"entries[0].correct": "invalid_count"}},
		{"count at max", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Correct: ip(1_000_000), Wrong: ip(0), Blank: ip(0)}}}, map[string]string{}},
		{"blank missing", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Correct: ip(1), Wrong: ip(2)}}}, map[string]string{"entries[0].blank": "required"}},
		{"mixed shape", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(1), Correct: ip(1), Wrong: ip(1), Blank: ip(1)}}}, map[string]string{"entries[0]": "mixed_shape"}},
		{"mixed shape single count", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0), Amount: fp(1), Wrong: ip(1)}}}, map[string]string{"entries[0]": "mixed_shape"}},
		{"empty entry", UpsertInput{Entries: []EntryInput{{TaskID: 1, Minutes: ip(0)}}}, map[string]string{"entries[0]": "empty_entry"}},
		{"minutes absent", UpsertInput{Entries: []EntryInput{{TaskID: 1, Amount: fp(1)}}}, map[string]string{"entries[0].minutes": "required"}},
		{"minutes negative", UpsertInput{Entries: []EntryInput{{TaskID: 1, Amount: fp(1), Minutes: ip(-1)}}}, map[string]string{"entries[0].minutes": "invalid_minutes"}},
		{"minutes too large", UpsertInput{Entries: []EntryInput{{TaskID: 1, Amount: fp(1), Minutes: ip(1441)}}}, map[string]string{"entries[0].minutes": "invalid_minutes"}},
		{"minutes absent on an empty entry reports both", UpsertInput{Entries: []EntryInput{{TaskID: 1}}},
			map[string]string{"entries[0].minutes": "required", "entries[0]": "empty_entry"}},
		{"day total over 1440", UpsertInput{Entries: []EntryInput{{TaskID: 1, Amount: fp(1), Minutes: ip(800)}, {TaskID: 2, Amount: fp(1), Minutes: ip(700)}}},
			map[string]string{"entries": "too_many_minutes"}},
		{"problems in different entries all reported", UpsertInput{Entries: []EntryInput{
			{TaskID: 0, Minutes: ip(0), Amount: fp(1)},
			{TaskID: 2, Minutes: ip(0), Amount: fp(-1)},
			{TaskID: 3, Minutes: ip(0)},
			{TaskID: 4, Minutes: ip(0), Correct: ip(-1), Wrong: ip(1)},
		}}, map[string]string{
			"entries[0].task_id": "required",
			"entries[1].amount":  "invalid_number",
			"entries[2]":         "empty_entry",
			"entries[3].correct": "invalid_count",
			"entries[3].blank":   "required",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fe := domain.FieldErrors{}
			cleanInput(c.in, fe)
			if !reflect.DeepEqual(map[string]string(fe), c.want) {
				t.Fatalf("field errors = %v, want %v", fe, c.want)
			}
		})
	}
}

func TestCleanInput_ValidValues(t *testing.T) {
	in := UpsertInput{
		Note: sp("  " + string(rune(0x062E)) + string(rune(0x0648)) + string(rune(0x0628)) + "  "),
		Entries: []EntryInput{
			{TaskID: 1, Minutes: ip(0), Amount: fp(2.5)},
			{TaskID: 2, Minutes: ip(0), Correct: ip(5), Wrong: ip(3), Blank: ip(2)},
		},
	}
	fe := domain.FieldErrors{}
	got := cleanInput(in, fe)
	if len(fe) != 0 {
		t.Fatalf("unexpected errors: %v", fe)
	}
	wantNote := string(rune(0x062E)) + string(rune(0x0648)) + string(rune(0x0628))
	if !got.note.Valid || got.note.String != wantNote {
		t.Fatalf("note = %+v, want trimmed %q", got.note, wantNote)
	}
	if len(got.entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(got.entries))
	}
	e0, e1 := got.entries[0], got.entries[1]
	if e0.taskID != 1 || !e0.hasAmount || e0.hasCounts || numeric.ToFloat(e0.amount) != 2.5 {
		t.Fatalf("entry 0 = %+v", e0)
	}
	txt, err := e0.amount.Value()
	if err != nil || txt != "2.50" {
		// pgtype.Numeric.Value renders the decimal text; the scale must be two digits.
		t.Fatalf("amount text = %v (%v), want 2.50", txt, err)
	}
	if e1.taskID != 2 || e1.hasAmount || !e1.hasCounts || e1.correct != 5 || e1.wrong != 3 || e1.blank != 2 {
		t.Fatalf("entry 1 = %+v", e1)
	}
}

func TestCleanInput_BlankNoteIsNull(t *testing.T) {
	for _, n := range []*string{nil, sp("   ")} {
		fe := domain.FieldErrors{}
		got := cleanInput(UpsertInput{Note: n}, fe)
		if len(fe) != 0 || got.note.Valid {
			t.Fatalf("note %v -> %+v, errors %v; want NULL and no errors", n, got.note, fe)
		}
	}
}

func TestNew_PanicsOnBadOptions(t *testing.T) {
	tehranLoc := tehran(t)
	for name, o := range map[string]Options{
		"nil location":    {CutoffHour: 10},
		"negative cutoff": {Location: tehranLoc, CutoffHour: -1},
		"cutoff 24":       {Location: tehranLoc, CutoffHour: 24},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("New did not panic")
				}
			}()
			New(nil, o)
		})
	}
}

func TestNew_DefaultsClock(t *testing.T) {
	s := New(nil, Options{Location: tehran(t), CutoffHour: 10})
	if s.now == nil {
		t.Fatal("now must default to time.Now")
	}
	if got := s.today(); got.Location() != time.UTC {
		t.Fatalf("today() location = %v", got.Location())
	}
}

func TestEntryInputWireNames(t *testing.T) {
	names := func(v any) []string {
		rt := reflect.TypeOf(v)
		var out []string
		for i := 0; i < rt.NumField(); i++ {
			out = append(out, rt.Field(i).Tag.Get("json"))
		}
		return out
	}
	if got, want := names(EntryInput{}), []string{"task_id", "amount", "correct", "wrong", "blank", "minutes"}; !reflect.DeepEqual(got, want) {
		t.Errorf("EntryInput json names = %v, want %v", got, want)
	}
	if got, want := names(UpsertInput{}), []string{"report_revision,omitempty", "note", "entries"}; !reflect.DeepEqual(got, want) {
		t.Errorf("UpsertInput json names = %v, want %v", got, want)
	}
}

func TestCleanInput_MinutesValidValues(t *testing.T) {
	for name, entries := range map[string][]EntryInput{
		"zero":           {{TaskID: 1, Amount: fp(1), Minutes: ip(0)}},
		"1440":           {{TaskID: 1, Amount: fp(1), Minutes: ip(1440)}},
		"720 plus 720":   {{TaskID: 1, Amount: fp(1), Minutes: ip(720)}, {TaskID: 2, Amount: fp(1), Minutes: ip(720)}},
		"test task 1440": {{TaskID: 1, Correct: ip(1), Wrong: ip(0), Blank: ip(0), Minutes: ip(1440)}},
	} {
		t.Run(name, func(t *testing.T) {
			fe := domain.FieldErrors{}
			got := cleanInput(UpsertInput{Entries: entries}, fe)
			if len(fe) != 0 {
				t.Fatalf("unexpected errors: %v", fe)
			}
			for i, e := range entries {
				if int(got.entries[i].minutes) != *e.Minutes {
					t.Fatalf("entry %d minutes = %d, want %d", i, got.entries[i].minutes, *e.Minutes)
				}
			}
		})
	}
}
