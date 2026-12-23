package builtin

import (
	"slices"
	"time"

	"github.com/elmissouri16/snow-core/internal/config"
	"github.com/elmissouri16/snow-core/internal/tools"
)

// Options configure the builtin tool set.
type Options struct {
	// MaxOutputBytes caps tool output (read, bash, grep, glob, webfetch). 0 means default.
	MaxOutputBytes int
	// SearchMaxMatches caps grep matches. 0 means the grep default.
	SearchMaxMatches int
	// GlobMaxResults caps glob paths. 0 means the glob default.
	GlobMaxResults int
	// BashTimeout caps bash execution. 0 means default.
	BashTimeout         time.Duration
	ShellProtectedPaths []string
	Sandbox             ShellSandbox
	SearchPolicy        config.EffectiveSearchPolicy
	// Roots are the allowed path roots for file tools. If empty, file tools
	// are created without a guard and use host roots at call time.
	Roots []string
	// CWD anchors relative paths for a pinned root set.
	CWD string
	// Guard reuses a host-owned pinned root set. When set it takes precedence
	// over Roots/CWD and must outlive all registered tools.
	Guard *PathGuard
	// NoUserInput omits ask_user and request_user_input for hosts that cannot
	// show structured questions.
	NoUserInput bool
	// Editor connects the file and shell tools to a code editor.
	Editor Editor
	// ReadPageBytes bounds one read or search result, so it ends on a whole line
	// instead of being cut in the middle later; zero leaves only MaxOutputBytes.
	ReadPageBytes int
}

// RegisterBuiltins registers the default file, search, shell, and deferred web tools into reg.
func RegisterBuiltins(reg tools.Registry, opts Options) error {
	guard := opts.Guard
	if guard == nil && len(opts.Roots) > 0 {
		cwd := opts.CWD
		if cwd == "" {
			cwd = opts.Roots[0]
		}
		guard = NewPathGuard(opts.Roots, cwd)
	}

	read := NewRead(guard)
	write := NewWrite(guard)
	edit := NewEdit(guard)
	bash := NewBash()
	bash.ProtectedPaths = slices.Clone(opts.ShellProtectedPaths)
	bash.Sandbox = opts.Sandbox
	read.Editor, write.Editor, edit.Editor, bash.Editor = opts.Editor, opts.Editor, opts.Editor, opts.Editor
	grep := NewGrep(guard)
	grep.Policy = opts.SearchPolicy
	glob := NewGlob(guard)
	glob.Policy = opts.SearchPolicy
	webfetch := NewWebFetch()
	askUser := NewAskUser()
	requestUserInput := NewRequestUserInput()
	updatePlan := NewUpdatePlan()

	if opts.MaxOutputBytes > 0 {
		read.MaxOutputBytes = opts.MaxOutputBytes
		bash.MaxOutputBytes = opts.MaxOutputBytes
		grep.MaxOutputBytes = opts.MaxOutputBytes
		glob.MaxOutputBytes = opts.MaxOutputBytes
		webfetch.MaxOutputBytes = opts.MaxOutputBytes
	}
	read.PageBytes = opts.ReadPageBytes
	if opts.ReadPageBytes > 0 {
		// Leave room for the closing note.
		limit := max(512, opts.ReadPageBytes-256)
		grep.MaxOutputBytes = min(grep.MaxOutputBytes, limit)
		glob.PageBytes = limit
	}
	if opts.SearchMaxMatches > 0 {
		grep.MaxMatches = opts.SearchMaxMatches
	}
	if opts.GlobMaxResults > 0 {
		glob.MaxResults = opts.GlobMaxResults
	}
	if opts.BashTimeout > 0 {
		bash.Timeout = opts.BashTimeout
	}

	builtins := []tools.Tool{read, write, edit, bash, grep, glob}
	if !opts.NoUserInput {
		builtins = append(builtins, askUser, requestUserInput)
	}
	for _, t := range append(builtins, updatePlan, webfetch) {
		if err := reg.Register(t); err != nil {
			return err
		}
	}
	return nil
}
