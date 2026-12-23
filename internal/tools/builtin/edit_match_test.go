package builtin

import (
	"strings"
	"testing"
)

func TestRelaxedEditMatching(t *testing.T) {
	for _, tc := range []struct{ name, content, old, replacement, want string }{
		{"trailing space", "a  \nb\nc\n", "a\nb", "A\nB", "A\nB\nc\n"},
		{"crlf file", "a\r\nb\r\nc\r\n", "a\nb\n", "A\nB\n", "A\r\nB\r\nc\r\n"},
		{"copied numbers", "a\nb\n", "2\tb", "2\tB", "a\nB\n"},
	} {
		old, replacement, ok := relaxedMatch(tc.content, tc.old, tc.replacement)
		if got := strings.Replace(tc.content, old, replacement, 1); !ok || got != tc.want {
			t.Errorf("%s: ok=%v got %q want %q", tc.name, ok, got, tc.want)
		}
	}
	// Indentation is meaningful and two candidates are ambiguous: neither applies.
	if _, _, ok := relaxedMatch("    a\n", "\ta", "b"); ok {
		t.Error("matched across different indentation")
	}
	if _, _, ok := relaxedMatch("a \nx\na  \n", "a\n", "b\n"); ok {
		t.Error("matched one of two candidates")
	}
	if hint := editHint("func f() {\n    return 1\n}\n", "\treturn 1"); !strings.Contains(hint, "2\t    return 1") {
		t.Errorf("hint = %q", hint)
	}
}
