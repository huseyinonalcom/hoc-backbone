package sha256hex

import (
	"crypto/sha256"
	"encoding/hex"
)

// Of is the hex SHA-256 digest of b.
func Of(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
