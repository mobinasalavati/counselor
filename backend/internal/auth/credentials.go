package auth

import (
	"fmt"
	"log/slog"
)

// StudentCredentials is everything students.access_token and students.pin_hash need at creation,
// plus the plaintext PIN that is shown to the counselor exactly once.
//
// Never log or serialize a StudentCredentials: Pin and AccessToken are secrets. As a safety net,
// fmt (%v, %+v, %s, %#v) and slog print a redacted form instead of the fields.
type StudentCredentials struct {
	AccessToken string
	Pin         string
	PinHash     string
}

const redacted = "StudentCredentials{[redacted]}"

// String redacts every field (fmt %v, %+v and %s).
func (StudentCredentials) String() string { return redacted }

// GoString redacts every field (fmt %#v).
func (StudentCredentials) GoString() string { return redacted }

// LogValue implements slog.LogValuer so structured logs never carry the secrets.
func (StudentCredentials) LogValue() slog.Value { return slog.StringValue("[redacted]") }

// NewStudentCredentials generates a student's access token (always via NewAccessToken: the verify-pin
// rate limiter depends on the 43-character shape), a uniform random 4-digit PIN and the PIN's bcrypt hash.
func (s *Service) NewStudentCredentials() (StudentCredentials, error) {
	token, err := NewAccessToken()
	if err != nil {
		return StudentCredentials{}, err
	}
	pin, err := generatePin()
	if err != nil {
		return StudentCredentials{}, err
	}
	hash, err := hashSecret(pin, s.cost)
	if err != nil {
		return StudentCredentials{}, fmt.Errorf("hash pin: %w", err)
	}
	return StudentCredentials{AccessToken: token, Pin: pin, PinHash: hash}, nil
}
