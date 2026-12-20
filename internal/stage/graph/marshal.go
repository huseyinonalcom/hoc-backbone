package graph

import "github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"

// marshalFile is the canonical JSON of v plus the single trailing LF
// that artifact files carry.
func marshalFile(v any) ([]byte, error) {
	b, err := canon.Marshal(v)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
