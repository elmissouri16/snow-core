package sandbox

import (
	"fmt"
	"strings"
)

// In Seatbelt the last matching rule wins.
const baseRules = `(version 1)
(allow default)
(deny file-write*)
(allow file-write* (subpath "/private/tmp") (subpath "/private/var/tmp") (subpath "/dev/fd")
  (literal "/dev/null") (literal "/dev/zero") (literal "/dev/ptmx") (literal "/dev/dtracehelper"))
(deny network-outbound)
(allow network-outbound (remote ip "localhost:*"))
(deny appleevent-send lsopen user-preference-write mach-priv-task-port)
(deny signal)
(allow signal (target same-sandbox))
(deny mach-lookup)
(allow mach-lookup
  (global-name "com.apple.system.opendirectoryd.libinfo")
  (global-name "com.apple.system.opendirectoryd.membership")
  (global-name "com.apple.system.notification_center")
  (global-name "com.apple.system.logger")
  (global-name "com.apple.logd")
  (global-name "com.apple.diagnosticd")
  (global-name "com.apple.trustd")
  (global-name "com.apple.trustd.agent")
  (global-name "com.apple.cfprefsd.daemon")
  (global-name "com.apple.cfprefsd.agent")
  (global-name "com.apple.SystemConfiguration.configd")
  (global-name "com.apple.bsd.dirhelper")
  (global-name "com.apple.FSEvents")
  (global-name "com.apple.PowerManagement.control"))
`

// Terminals other than ones the command opened could type into Snow itself.
const terminalRules = `(deny file-read-data file-write* file-ioctl (regex #"^/dev/tty(s[0-9]+)?$"))
(allow pseudo-tty)
(allow file-read-data file-write* file-ioctl
  (require-all (regex #"^/dev/ttys[0-9]+$") (extension "com.apple.sandbox.pty")))
`

// gitControlFiles decide what Git executes or where it looks for it.
var gitControlFiles = []string{"hooks", "config", "commondir", "modules", "worktrees"}

func profile(root, temp, cache, systemTemp string, repo repository, protected []string) (string, error) {
	var b strings.Builder
	b.WriteString(baseRules)
	rule := func(action, operations, filter string) {
		fmt.Fprintf(&b, "(%s %s %s)\n", action, operations, filter)
	}
	paths := append([]string{root, temp, cache, systemTemp}, protected...)
	for _, path := range []string{repo.dir, repo.worktree} {
		if path != "" {
			paths = append(paths, path)
		}
	}
	for _, path := range paths {
		if !printable(path) {
			return "", fmt.Errorf("unsupported path %q", path)
		}
	}
	for _, path := range []string{root, temp, cache, repo.dir} {
		if path != "" {
			rule("allow", "file-write*", subpath(path))
		}
	}
	rule("allow", "file-write*", below(systemTemp, "tmp\\.[A-Za-z0-9]+(/|$)"))
	rule("deny", "file-write*", literal(temp+"/hooks")) // for Sandbox.probe
	rule("allow", "network-outbound", subpath(root))
	rule("allow", "network-outbound", subpath(temp))

	// Snow's project settings can start programs, and a replaced .git could
	// carry its own hooks.
	rule("deny", "file-write*", subpath(root+"/.snow"))
	protectGit := func(dir string) {
		rule("deny", "file-write*", below(dir, "("+strings.Join(gitControlFiles, "|")+")([./]|$)"))
	}
	rule("deny", "file-write*", literal(root+"/.git"))
	protectGit(root + "/.git")
	if repo.dir != "" {
		rule("deny", "file-write*", literal(repo.dir))
		protectGit(repo.dir)
	}
	if repo.worktree != "" {
		rule("allow", "file-write*", subpath(repo.worktree))
		rule("deny", "file-write*", literal(repo.worktree))
		protectGit(repo.worktree)
	}
	for _, path := range protected {
		rule("deny", "file-read-data file-write*", subpath(canonical(path)))
	}
	b.WriteString(terminalRules)
	return b.String(), nil
}

func quote(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

func subpath(path string) string { return "(subpath " + quote(path) + ")" }
func literal(path string) string { return "(literal " + quote(path) + ")" }

// below matches dir, a slash, and pattern.
func below(dir, pattern string) string {
	return fmt.Sprintf(`(regex (string-append "^" (regex-quote %s) "/" %s))`, quote(dir), quote(pattern))
}
