// Package sandbox confines model-requested shell commands with macOS Seatbelt.
//
// A confined command can write only to the project, its repository metadata,
// temporary folders, and a private build cache. It cannot read known
// credentials, change what Git or Snow would later execute, reach the network
// beyond this computer, or ask other programs to act for it.
package sandbox

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"
)

const executable = "/usr/bin/sandbox-exec"

// ErrUnsupported reports an operating system without a sandbox implementation.
var ErrUnsupported = errors.New("the command sandbox is only available on macOS")

// secretPaths are home-relative credential stores that confined commands
// cannot read.
var secretPaths = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube", ".netrc", ".npmrc", ".pypirc",
	".git-credentials", ".docker/config.json", ".config/gcloud", ".config/gh",
	".config/git/credentials", ".cargo/credentials.toml", ".cargo/credentials",
	".codex/auth.json", ".claude/.credentials.json",
	"Library/Keychains", "Library/Cookies", "Library/Safari",
	"Library/Application Support/Google/Chrome",
	"Library/Application Support/Firefox",
}

// Options describe one project's sandbox.
type Options struct {
	// Root is the project folder.
	Root string
	// SnowHome holds Snow's own settings, which must stay outside Root.
	SnowHome string
	// Protected lists further files and folders that stay unreadable.
	Protected []string
}

// Sandbox confines commands for one project. It is safe for concurrent use.
type Sandbox struct {
	profile string
	temp    string
	cache   string
}

// New builds the sandbox and proves that it starts. Callers must treat any
// error as "commands would run unconfined".
func New(ctx context.Context, opts Options) (*Sandbox, error) {
	if runtime.GOOS != "darwin" {
		return nil, ErrUnsupported
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	userCache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	root, home, snowHome := canonical(opts.Root), canonical(home), canonical(opts.SnowHome)
	if within(home, root) {
		return nil, fmt.Errorf("the project folder %s contains your home folder", root)
	}
	if opts.SnowHome != "" && (within(snowHome, root) || within(root, snowHome)) {
		return nil, fmt.Errorf("the project folder %s overlaps Snow's settings", root)
	}
	// Confined builds get their own cache: a forged entry in the shared one
	// would later run outside the sandbox.
	cache := filepath.Join(canonical(userCache), "snow", "sandbox")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp("/private/tmp", "snow-sandbox-")
	if err != nil {
		return nil, err
	}
	protected := slices.Clone(opts.Protected)
	for _, path := range secretPaths {
		protected = append(protected, filepath.Join(home, path))
	}
	s := &Sandbox{temp: temp, cache: cache}
	// macOS mktemp ignores TMPDIR and always uses this folder.
	systemTemp, err := exec.CommandContext(ctx, "/usr/bin/getconf", "DARWIN_USER_TEMP_DIR").Output()
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	s.profile, err = profile(root, temp, cache, canonical(strings.TrimSpace(string(systemTemp))), findRepository(root), protected)
	if err == nil {
		err = s.probe(ctx)
	}
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// probe also checks that rules cover every spelling of a name that the volume
// treats as the same entry: the fourth letter is a Kelvin sign.
func (s *Sandbox) probe(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", `mkdir "$TMPDIR/HOOKS" 2>/dev/null; [ ! -e "$TMPDIR/hooks" ]`)
	s.Confine(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sandbox self-check failed: %w %.200s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Confine rewrites an unstarted "sh -c" command to run inside the sandbox.
func (s *Sandbox) Confine(cmd *exec.Cmd) {
	cmd.Args = append([]string{executable, "-p", s.profile, "/bin/sh"}, cmd.Args[1:]...)
	cmd.Path, cmd.Err = executable, nil
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(slices.Clone(cmd.Env), "TMPDIR="+s.temp,
		"GOCACHE="+filepath.Join(s.cache, "go-build"),
		"CLANG_MODULE_CACHE_PATH="+filepath.Join(s.cache, "clang"))
}

// Close removes the private temporary folder.
func (s *Sandbox) Close() error {
	if s == nil {
		return nil
	}
	return os.RemoveAll(s.temp)
}

// within reports whether path is dir or lies below it, comparing folders
// rather than names because the spelling may differ.
func within(path, dir string) bool {
	target, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for ; ; path = filepath.Dir(path) {
		if info, err := os.Stat(path); err == nil && os.SameFile(info, target) {
			return true
		}
		if path == filepath.Dir(path) {
			return false
		}
	}
}

// canonical resolves symlinks in the existing part of path, because Seatbelt
// sees resolved paths.
func canonical(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil || path == filepath.Dir(path) {
		return cmp.Or(resolved, path)
	}
	return filepath.Join(canonical(filepath.Dir(path)), filepath.Base(path))
}

func printable(path string) bool {
	return filepath.IsAbs(path) && !strings.ContainsFunc(path, unicode.IsControl)
}
