package httpapi

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"konkoor/internal/plans"
	"konkoor/internal/reporting"
	"konkoor/internal/students"
)

// jsonTags returns the sorted JSON names of the struct's fields. A field without a json name (or
// with "-") fails the test: its wire name would silently depend on the Go field name.
func jsonTags(t *testing.T, v any) []string {
	t.Helper()
	typ := reflect.TypeOf(v)
	var tags []string
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			t.Fatalf("%s.%s has no json name", typ, f.Name)
		}
		tags = append(tags, name)
	}
	sort.Strings(tags)
	return tags
}

// The PATCH handlers decode into wire structs that mirror the service inputs (so an explicit null on a
// required field can be rejected) and copy them field by field. A field added to the service input but
// not to the wire struct would be unreachable over HTTP; the JSON name sets must stay equal.
func TestPatchWireStructsMirrorTheServiceInputs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		wire, svc any
	}{
		{"student", patchStudentRequest{}, students.UpdateInput{}},
		{"subject", patchSubjectRequest{}, students.SubjectUpdate{}},
		{"plan", patchPlanRequest{}, plans.UpdateInput{}},
	} {
		wire, svc := jsonTags(t, tc.wire), jsonTags(t, tc.svc)
		if !reflect.DeepEqual(wire, svc) {
			t.Errorf("%s: wire json fields %v differ from service input fields %v; update the wire struct and its mapping", tc.name, wire, svc)
		}
	}
}

// PUT /s/me/reports/:date decodes straight into the service inputs (there is no null-sensitive field
// to guard), so these tags are the API. A rename in the service must fail here, not change the wire.
func TestReportingWireStructsAreDecodedDirectly(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    any
		want []string
	}{
		{"UpsertInput", reporting.UpsertInput{}, []string{"entries", "note"}},
		{"EntryInput", reporting.EntryInput{}, []string{"amount", "blank", "correct", "task_id", "wrong"}},
	} {
		if got := jsonTags(t, tc.v); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s json fields = %v, want %v", tc.name, got, tc.want)
		}
	}
}
