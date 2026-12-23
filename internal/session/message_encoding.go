package session

import (
	"bytes"
	"encoding/json"
)

// encodeMessage serializes a message without HTML escaping. Tool arguments are
// raw JSON, and rewriting "<" as "\u003c" would change the history a resumed
// session sends, costing tokens and the provider's prompt cache.
func encodeMessage(message any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(message); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}
