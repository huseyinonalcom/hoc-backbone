package canonfile

import "github.com/huseyinonalcom/hoc-backbone/internal/lib/canon"

// Marshal renders v as canonical JSON followed by a newline, the form
// of every JSON artifact file.
func Marshal(v any) ([]byte, error) {
	b, err := canon.Marshal(v)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
