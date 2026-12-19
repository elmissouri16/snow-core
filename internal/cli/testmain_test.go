package cli

import (
	"os"
	"testing"
)

// TestMain keeps conversations that tests start out of the real history.
func TestMain(m *testing.M) {
	// Fixtures that rerun this binary choose their own folder.
	if os.Getenv("SNOW_SESSIONS_DIR") != "" {
		os.Exit(m.Run())
	}
	sessions, err := os.MkdirTemp("", "snow-cli-test-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("SNOW_SESSIONS_DIR", sessions)
	code := m.Run()
	_ = os.RemoveAll(sessions)
	os.Exit(code)
}
