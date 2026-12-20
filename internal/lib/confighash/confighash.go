package confighash

import "github.com/huseyinonalcom/hoc-backbone/internal/lib/sha256hex"

// Hash is the config hash of a canonical lowered configuration.
func Hash(canonical []byte) string {
	return "sha256:" + sha256hex.Of(canonical)
}
