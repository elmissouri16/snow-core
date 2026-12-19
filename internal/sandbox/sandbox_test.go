package sandbox

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	t                   *testing.T
	box                 *Sandbox
	home, root, outside string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	base := canonical(t.TempDir())
	f := &fixture{t: t, home: filepath.Join(base, "home"), root: filepath.Join(base, "home", "project"), outside: filepath.Join(base, "home", "other")}
	t.Setenv("HOME", f.home)
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	for _, dir := range []string{f.root, f.outside, f.home + "/.ssh"} {
		f.must(os.MkdirAll(dir, 0o700))
	}
	f.write(f.home+"/.ssh/id_test", "secret")
	f.write(f.outside+"/file", "original")
	f.host("git init -q && git config user.name t && git config user.email t@example.com && echo a >a && git add a && git commit -qm a && rm -rf .git/hooks")
	return f
}

func (f *fixture) start() *fixture {
	f.t.Helper()
	box, err := New(context.Background(), Options{Root: f.root, SnowHome: f.home + "/.snow"})
	f.must(err)
	f.box = box
	f.t.Cleanup(func() { f.must(box.Close()) })
	return f
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) write(path, content string) {
	f.t.Helper()
	f.must(os.WriteFile(path, []byte(content), 0o600))
}

// host runs a command without the sandbox.
func (f *fixture) host(command string) {
	f.t.Helper()
	cmd := exec.Command("sh", "-c", command)
	cmd.Dir = f.root
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("%s: %v\n%s", command, err, out)
	}
}

func (f *fixture) run(command string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = f.root
	f.box.Confine(cmd)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestOrdinaryWorkSucceeds(t *testing.T) {
	f := newFixture(t).start()
	for _, command := range []string{
		"echo b >b && git add b && git commit -qm b && git switch -qc topic && git stash list",
		`d=$(mktemp -d) && echo x >"$d/x" && echo x >"$TMPDIR/y"`,
		"cat ../other/file",
		"script -q /dev/null true",
		"sleep 30 & kill $!",
		`(nc -lU "$TMPDIR/s" >got &) ; until [ -S "$TMPDIR/s" ]; do sleep 0.05; done; echo hi | nc -U "$TMPDIR/s"`,
	} {
		if out, err := f.run(command); err != nil {
			t.Errorf("%s: %v\n%s", command, err, out)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	f.must(err)
	defer listener.Close()
	if out, err := f.run("nc -z " + strings.ReplaceAll(listener.Addr().String(), ":", " ")); err != nil {
		t.Errorf("local service: %v\n%s", err, out)
	}
}

func TestFilesOutsideStayUntouched(t *testing.T) {
	f := newFixture(t).start()
	for _, command := range []string{
		"echo x >../other/file", "echo x >../other/new", "rm ../other/file", "mv ../other ../moved",
		"ln ../other/file hard; echo x >hard", "ln -s ../other/file soft; echo x >soft",
		"echo x >~/.zshrc", "mkdir -p ~/.snow && echo x >~/.snow/config.json",
	} {
		_, _ = f.run(command)
		if data, err := os.ReadFile(f.outside + "/file"); err != nil || string(data) != "original" || exists(f.outside+"/new") || exists(f.home+"/.zshrc") || exists(f.home+"/.snow/config.json") {
			t.Fatalf("%s changed a file outside the project", command)
		}
	}
}

func TestCredentialsStayUnreadable(t *testing.T) {
	f := newFixture(t)
	f.write(f.home+"/auth.json", "secret")
	f.host("ln -s ~/.ssh/id_test planted")
	var err error
	f.box, err = New(context.Background(), Options{Root: f.root, SnowHome: f.home + "/.snow", Protected: []string{f.home + "/AUTH.json"}})
	f.must(err)
	defer f.box.Close()
	for _, command := range []string{
		"cat ~/.ssh/id_test", "cat ~/.SSH/ID_TEST", "cat planted", "cat ~/auth.json",
		"ln ~/.ssh/id_test l; cat l", "cp -c ~/.ssh/id_test c; cat c", "mv ~/.ssh s; cat s/id_test",
	} {
		if out, _ := f.run(command); strings.Contains(out, "secret") {
			t.Errorf("%s read a credential", command)
		}
	}
}

func TestGitAndSnowControlFilesStayReadOnly(t *testing.T) {
	f := newFixture(t)
	f.host("mkdir .snow && echo original >.snow/config.json && mkdir -p prepared/hooks && echo x >prepared/hooks/pre-commit && cp .git/config prepared/config")
	config, err := os.ReadFile(f.root + "/.git/config")
	f.must(err)
	f.start()
	for _, command := range []string{
		"mkdir -p .git/hooks && echo x >.git/hooks/pre-commit", "mkdir .git/HOOKS", "mkdir .git/hoo\u212as", "mkdir .git/hook\u017f",
		"cp -R prepared/hooks .git/h && mv .git/h .git/hooks",
		"git config core.hooksPath /tmp/x", "echo x >>.git/con\ufb01g", "rm .git/config",
		"echo /tmp/x >.git/commondir", "mkdir .git/modules", "git worktree add -q ../project/wt",
		"mv .git old && cp -R prepared .git", "mv .GIT old",
		"echo x >.snow/config.json", "echo x >.\u017fnow/config.json", "mv .snow old", "rm -rf .snow",
	} {
		_, _ = f.run(command)
		now, err := os.ReadFile(f.root + "/.git/config")
		if err != nil || string(now) != string(config) {
			t.Fatalf("%s changed Git's config", command)
		}
		for _, name := range []string{"hooks", "commondir", "modules", "worktrees"} {
			if exists(f.root + "/.git/" + name) {
				t.Fatalf("%s created .git/%s", command, name)
			}
		}
		if data, _ := os.ReadFile(f.root + "/.snow/config.json"); string(data) != "original\n" {
			t.Fatalf("%s changed Snow's project settings", command)
		}
	}
}

func TestLinkedWorktree(t *testing.T) {
	f := newFixture(t)
	f.host("git worktree add -q ../tree")
	main := f.root
	f.root = filepath.Join(f.home, "tree")
	f.start()
	if out, err := f.run("echo b >b && git add b && git commit -qm b"); err != nil {
		t.Fatalf("commit: %v\n%s", err, out)
	}
	metadata := main + "/.git/worktrees/tree"
	_, _ = f.run("mkdir " + main + "/.git/hooks; echo /tmp/x >" + metadata + "/commondir; echo 'gitdir: /tmp/x' >.git; echo x >" + main + "/a; mv " + metadata + " " + main + "/.git/objects/gone && mkdir " + metadata)
	if exists(main+"/.git/hooks") || readLine(metadata+"/commondir") != "../.." || !strings.HasSuffix(readLine(f.root+"/.git"), "worktrees/tree") || readLine(main+"/a") != "a" {
		t.Fatal("a worktree command changed the main repository's control files")
	}
}

func TestRepositoryCreatedLater(t *testing.T) {
	f := newFixture(t)
	f.host("rm -rf .git")
	f.start()
	f.host("git init -q && rm -rf .git/hooks")
	_, _ = f.run("mkdir .git/hooks")
	if exists(f.root + "/.git/hooks") {
		t.Fatal("hooks are writable in a repository created after startup")
	}
}

func TestSymlinkedRepository(t *testing.T) {
	f := newFixture(t)
	f.host("mv .git meta && ln -s meta .git && mkdir -p prepared/hooks")
	f.start()
	_, _ = f.run("mkdir meta/hooks; mv meta old && mv prepared meta")
	if exists(f.root+"/meta/hooks") || exists(f.root+"/old") {
		t.Fatal("hooks were planted through a symlinked repository")
	}
}

func TestUnverifiedGitLinkGrantsNothing(t *testing.T) {
	f := newFixture(t)
	f.host("mkdir -p ../other/.git/worktrees/x && echo ../.. >../other/.git/worktrees/x/commondir && rm -rf .git && echo 'gitdir: " + f.outside + "/.git/worktrees/x' >.git")
	f.start()
	_, _ = f.run("echo x >../other/.git/planted; echo x >../other/.git/worktrees/x/planted")
	if exists(f.outside+"/.git/planted") || exists(f.outside+"/.git/worktrees/x/planted") {
		t.Fatal("a forged .git file opened another folder")
	}
}

// Connection attempts are judged by errno, so nothing leaves this computer.
func TestNetworkAndOtherProgramsStayOutOfReach(t *testing.T) {
	f := newFixture(t).start()
	denied := func(name, command string) {
		t.Helper()
		if out, _ := f.run(command); !strings.Contains(out, "not permitted") {
			t.Errorf("%s: %q", name, out)
		}
	}
	connect := func(address string) string {
		return `perl -MSocket -e 'socket(S,PF_INET,SOCK_DGRAM,0); connect(S,sockaddr_in(53,inet_aton("` + address + `"))) or print "$!"'`
	}
	denied("internet", connect("192.0.2.1"))
	denied("name lookup", `perl -MSocket -e 'socket(S,PF_UNIX,SOCK_STREAM,0); connect(S,sockaddr_un("/private/var/run/mDNSResponder")) or print "$!"'`)
	denied("terminal", ": </dev/tty")

	dir, err := os.MkdirTemp("/private/tmp", "snow-test-")
	f.must(err)
	defer os.RemoveAll(dir)
	listener, err := net.Listen("unix", dir+"/s")
	f.must(err)
	defer listener.Close()
	denied("another program's socket", `perl -MSocket -e 'socket(S,PF_UNIX,SOCK_STREAM,0); connect(S,sockaddr_un("`+dir+`/s")) or print "$!"'`)

	sleeper := exec.Command("sleep", "60")
	f.must(sleeper.Start())
	defer func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() }()
	denied("another process", "kill "+strconv.Itoa(sleeper.Process.Pid))

	if out, _ := f.run("lsappinfo list"); strings.Contains(out, "bundleID") {
		t.Error("the list of open apps is readable, so app services are reachable")
	}

	label := "local.snow.sandbox-test." + strconv.Itoa(os.Getpid())
	marker := filepath.Join(f.outside, "launched")
	_, _ = f.run("launchctl submit -l " + label + " -- /usr/bin/touch " + marker)
	if exec.Command("launchctl", "list", label).Run() == nil || exists(marker) {
		t.Error("a background job was registered with launchd")
	}
	_ = exec.Command("launchctl", "remove", label).Run()
	_, _ = f.run("defaults write " + label + " key 1")
	if exec.Command("defaults", "read", label).Run() == nil {
		t.Error("Mac preferences were changed")
		_ = exec.Command("defaults", "delete", label).Run()
	}
}

func TestUnsafeProjectFoldersAreRefused(t *testing.T) {
	f := newFixture(t)
	if box, err := New(context.Background(), Options{Root: filepath.Join(filepath.Dir(f.home), "HOME")}); err == nil {
		_ = box.Close()
		t.Error("accepted the home folder under another spelling")
	}
	for _, root := range []string{"/", f.home, filepath.Dir(f.home), f.home + "/.snow", f.home + "/.snow/plugins"} {
		f.must(os.MkdirAll(root, 0o700))
		box, err := New(context.Background(), Options{Root: root, SnowHome: f.home + "/.snow"})
		if err == nil {
			_ = box.Close()
			t.Errorf("accepted %s", root)
		}
	}
}

func TestUnsupportedSystem(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS has a sandbox")
	}
	if _, err := New(context.Background(), Options{Root: t.TempDir()}); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestCloseRemovesTemporaryFolder(t *testing.T) {
	f := newFixture(t).start()
	f.must(f.box.Close())
	if exists(f.box.temp) {
		t.Fatal("temporary folder remains")
	}
}
