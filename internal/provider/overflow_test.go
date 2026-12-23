package provider

import "testing"

func TestContextOverflowMessage(t *testing.T) {
	for message, want := range map[string]bool{
		"This model's maximum context length is 128000 tokens":                   true,
		"Your input exceeds the context window of this model":                    true,
		"The input token count (9) exceeds the maximum number of tokens":         true,
		"the request exceeds the available context size, try increasing it":      true,
		"invalid params, context window exceeds limit (2013)":                    true,
		"Invalid request: exceeded model token limit: 8192":                      true,
		"input length and `max_tokens` exceed context limit: 1 + 2 > 3":          true,
		"Please reduce the length of the messages or completion.":                true,
		"rate limit reached: too many tokens per minute, maximum context length": false,
		"invalid API key": false,
	} {
		if got := ContextOverflowMessage(message); got != want {
			t.Errorf("%q = %v, want %v", message, got, want)
		}
	}
}
