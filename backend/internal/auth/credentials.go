package auth

import "fmt"

// StudentCredentials is everything students.access_token and students.pin_hash need at creation,
// plus the plaintext PIN that is shown to the counselor exactly once.
type StudentCredentials struct {
	AccessToken string
	Pin         string
	PinHash     string
}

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
