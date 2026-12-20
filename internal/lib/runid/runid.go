package runid

import (
	"crypto/rand"
	"encoding/hex"
)

// New returns a unique run id: 32 hex characters from crypto/rand.
func New() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
