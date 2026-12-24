package provider

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestThrottleErrorStopsOnUsedUpQuota(t *testing.T) {
	body := `{"type":"error","error":{"type":"GoUsageLimitError","message":"usage limit reached (5-hour, resets in 26m)."},"meta`
	for _, wait := range []time.Duration{0, 26 * time.Minute} {
		err := ThrottleError("opencode-go", 429, body, body, wait)
		if _, limited := errors.AsType[UsageLimitedError](err); !limited || !strings.HasSuffix(err.Error(), "resets in 26m).") {
			t.Fatalf("wait %v: %T %v", wait, err, err)
		}
		if _, retry := RetryAdviceFor(err); retry {
			t.Fatal("used-up quota was retryable")
		}
	}
	for name, err := range map[string]error{
		"short wait":     ThrottleError("p", 429, body, body, 3*time.Second),
		"plain throttle": ThrottleError("p", 429, "slow down", "slow down", 0),
	} {
		if _, retry := RetryAdviceFor(err); !retry {
			t.Fatalf("%s was not retryable: %v", name, err)
		}
	}
}
