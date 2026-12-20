package process

import (
	"context"
	"fmt"
	"regexp"
	"time"
)

const (
	waitEndedExited      = "exited"
	waitEndedMatched     = "matched"
	waitEndedTimeout     = "timeout"
	waitEndedUserMessage = "user_message"

	maxWaitPatternBytes = 4096
)

// await blocks until the process exits, req.Pattern matches, the wait expires,
// or req.Interrupt closes, and reports which came first.
func (p *runtimeProcess) await(ctx context.Context, req LogsRequest, wait time.Duration) (string, error) {
	var pattern *regexp.Regexp
	if req.Pattern != "" {
		if len(req.Pattern) > maxWaitPatternBytes {
			return "", fmt.Errorf("process logs: pattern exceeds %d bytes", maxWaitPatternBytes)
		}
		var err error
		if pattern, err = regexp.Compile(req.Pattern); err != nil {
			return "", fmt.Errorf("process logs: pattern: %w", err)
		}
	}
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	for {
		exited := p.state().Status != "running" // before reading, so no final output is missed
		read, err := p.output.read(req.Cursor, p.output.max, true)
		if err != nil {
			return "", err
		}
		var changed <-chan struct{}
		if pattern != nil {
			if pattern.Match(read.data) {
				return waitEndedMatched, nil
			}
			changed = read.notify
		}
		if exited {
			return waitEndedExited, nil
		}
		select {
		case <-p.done:
		case <-ctx.Done():
			return "", ctx.Err()
		case <-req.Interrupt:
			return waitEndedUserMessage, nil
		case <-deadline.C:
			return waitEndedTimeout, nil
		case <-changed:
			// Match a busy process's output in batches, not per write.
			select {
			case <-p.done:
			case <-ctx.Done():
			case <-time.After(readinessPollInterval):
			}
		}
	}
}
