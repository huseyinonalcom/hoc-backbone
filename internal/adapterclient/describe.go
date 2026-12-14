package adapterclient

import "encoding/json"

// DecodeDescribe parses --describe output (§6.4).
func DecodeDescribe(b []byte) (*Describe, error) {
	var d Describe
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	return &d, nil
}
