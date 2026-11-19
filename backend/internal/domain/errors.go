// Package domain is the shared vocabulary of the student/subject and plan/task services: not-found,
// per-field validation errors and named 409 conflicts, plus strict input-cleaning helpers.
// HTTP concerns (status codes, the error envelope) live in package httpapi.
package domain

import "errors"

// ErrNotFound means the resource does not exist or belongs to another counselor (spec §3-3: both are a 404).
var ErrNotFound = errors.New("domain: not found")

// ErrStudentArchived is returned when a new subject or plan is requested for an archived student.
var ErrStudentArchived = Conflict("student_archived", "دانش‌آموز بایگانی شده است")

// FieldErrors collects per-field validation codes (e.g. "name": "required").
// It is a map type, so it must be created with FieldErrors{} or NewFieldErrors(): Add on a nil
// FieldErrors panics.
type FieldErrors map[string]string

// NewFieldErrors returns an empty, ready-to-use FieldErrors.
func NewFieldErrors() FieldErrors { return FieldErrors{} }

// Add records code for field unless the field already has one (the first problem wins).
func (f FieldErrors) Add(field, code string) {
	if _, taken := f[field]; !taken {
		f[field] = code
	}
}

// Err returns nil when no field failed, otherwise a *ValidationError.
func (f FieldErrors) Err() error {
	if len(f) == 0 {
		return nil
	}
	return &ValidationError{Fields: f}
}

// ValidationError answers HTTP 400 validation_failed with details.fields.
type ValidationError struct{ Fields map[string]string }

// Error never includes the offending values.
func (e *ValidationError) Error() string { return "domain: validation failed" }

// ConflictError answers HTTP 409 with a stable machine-readable code (spec §3-3: state conflicts).
type ConflictError struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *ConflictError) Error() string { return "domain: conflict: " + e.Code }

// Is makes errors.Is(err, sentinel) work for copies produced by With.
func (e *ConflictError) Is(target error) bool {
	t, ok := target.(*ConflictError)
	return ok && t.Code == e.Code
}

// Conflict builds a sentinel conflict. Keep sentinels in package-level vars.
func Conflict(code, message string) *ConflictError {
	return &ConflictError{Code: code, Message: message}
}

// With returns a copy carrying details (for example the batch index that caused it).
func (e *ConflictError) With(details map[string]any) *ConflictError {
	c := *e
	c.Details = details
	return &c
}
