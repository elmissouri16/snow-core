package session

import "testing"

// Stored tool arguments must come back byte-identical on resume.
func TestEncodeMessageKeepsRawCharacters(t *testing.T) {
	got, err := encodeMessage(map[string]string{"note": "<a & b>"})
	if err != nil || string(got) != `{"note":"<a & b>"}` {
		t.Fatalf("%q %v", got, err)
	}
}
