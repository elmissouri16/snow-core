package snowsdk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "snow-sdk-test-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("SNOW_HOME", home)
	_ = os.Setenv("SNOW_SESSIONS_DIR", filepath.Join(home, "sessions"))
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
