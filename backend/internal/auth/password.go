package auth

import "golang.org/x/crypto/bcrypt"

const (
	MinPasswordBytes = 10
	MaxPasswordBytes = 72 // bcrypt truncates at 72 bytes when comparing; secretMatches therefore rejects longer secrets
)

func hashSecret(secret string, cost int) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(secret), cost)
	return string(b), err
}

// secretMatches reports whether secret matches the bcrypt hash; any error is a mismatch.
// bcrypt only reads the first 72 bytes, so a longer secret would otherwise match its own
// 72-byte prefix; it is rejected explicitly. The comparison still runs so rejection takes
// as long as any other mismatch.
func secretMatches(hash, secret string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(secret))
	return err == nil && len(secret) <= MaxPasswordBytes
}
