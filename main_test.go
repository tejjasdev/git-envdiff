package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// captureStdout redirects os.Stdout for the duration of fn and returns
// whatever was written to it.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = orig

	var buf bytes.Buffer
	io.Copy(&buf, r)
	return buf.String()
}

func TestRun_Version(t *testing.T) {
	out := captureStdout(t, func() {
		if code := run([]string{"--version"}); code != 0 {
			t.Errorf("got exit %d, want 0", code)
		}
	})
	if !strings.Contains(out, "git-envdiff") {
		t.Fatalf("expected version output to mention git-envdiff, got: %q", out)
	}
}

func TestRun_Help(t *testing.T) {
	out := captureStdout(t, func() {
		if code := run([]string{"--help"}); code != 0 {
			t.Errorf("got exit %d, want 0", code)
		}
	})
	if !strings.Contains(out, "Usage:") {
		t.Fatalf("expected help text, got: %q", out)
	}
}

func TestRun_UnknownCommandReturnsNonZero(t *testing.T) {
	// Discard stderr/stdout noise; we only care about the exit code here.
	origErr := os.Stderr
	_, w, _ := os.Pipe()
	os.Stderr = w
	defer func() { os.Stderr = origErr; w.Close() }()

	captureStdout(t, func() {
		if code := run([]string{"this-is-not-a-command"}); code == 0 {
			t.Error("expected a non-zero exit code for an unknown command")
		}
	})
}

func TestRun_HookWithNoEventIsANoOp(t *testing.T) {
	if code := run([]string{"hook"}); code != 0 {
		t.Fatalf("got %d, want 0", code)
	}
}

func TestRun_HookWithUnknownEventIsANoOp(t *testing.T) {
	if code := run([]string{"hook", "not-a-real-event"}); code != 0 {
		t.Fatalf("got %d, want 0", code)
	}
}

func TestRun_NoArgsInEmptyRepoIsANoOp(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.email", "t@example.com")
	git("config", "user.name", "T")

	old, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(old)

	out := captureStdout(t, func() {
		if code := run(nil); code != 0 {
			t.Errorf("got %d, want 0", code)
		}
	})
	if !strings.Contains(out, "Nothing to check") {
		t.Fatalf("expected the no-.env/.env.example message, got: %q", out)
	}
}

func TestHasFlag(t *testing.T) {
	if !hasFlag([]string{"install", "--repo"}, "--repo") {
		t.Fatal("expected --repo to be found")
	}
	if hasFlag([]string{"install"}, "--repo") {
		t.Fatal("did not expect --repo to be found")
	}
}

// captureStderr redirects os.Stderr for the duration of fn and returns
// whatever was written to it.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	orig := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	fn()
	w.Close()
	os.Stderr = orig

	var buf bytes.Buffer
	io.Copy(&buf, r)
	return buf.String()
}

func TestGuard_PanicBecomesZeroAndWarns(t *testing.T) {
	var code int
	errOut := captureStderr(t, func() {
		code = guard(func() int { panic("boom") })
	})
	if code != 0 {
		t.Errorf("got exit %d, want 0 after a panic", code)
	}
	if !strings.Contains(errOut, "internal error (ignored): boom") {
		t.Errorf("expected panic warning on stderr, got: %q", errOut)
	}
}

func TestGuard_PassesThroughExitCode(t *testing.T) {
	if code := guard(func() int { return 1 }); code != 1 {
		t.Errorf("got %d, want 1 (deliberate non-zero must survive)", code)
	}
	if code := guard(func() int { return 0 }); code != 0 {
		t.Errorf("got %d, want 0", code)
	}
}

// ---- subcommand argument validation ---------------------------------------

func TestRun_SubcommandHelpPrintsUsageAndExitsZero(t *testing.T) {
	for _, cmd := range []string{"install", "uninstall", "update", "status", "on", "off"} {
		for _, flag := range []string{"--help", "-h"} {
			out := captureStdout(t, func() {
				if code := run([]string{cmd, flag}); code != 0 {
					t.Errorf("%s %s: got exit %d, want 0", cmd, flag, code)
				}
			})
			if !strings.Contains(out, "Usage:") {
				t.Errorf("%s %s: expected usage text, got: %q", cmd, flag, out)
			}
		}
	}
}

func TestRun_HelpWinsOverUnknownArgument(t *testing.T) {
	out := captureStdout(t, func() {
		if code := run([]string{"install", "--bogus", "--help"}); code != 0 {
			t.Errorf("got exit %d, want 0 (help wins)", code)
		}
	})
	if !strings.Contains(out, "Usage:") {
		t.Fatalf("expected usage text, got: %q", out)
	}
}

func TestRun_UnknownSubcommandArgumentFails(t *testing.T) {
	for _, args := range [][]string{
		{"install", "--repoo"},
		{"uninstall", "--bogus"},
		{"update", "--chek"},
		{"status", "extra"},
		{"on", "--x"},
		{"off", "--help-me"},
		{"install", "--repo", "extra"},
	} {
		var code int
		errOut := captureStderr(t, func() {
			captureStdout(t, func() {
				code = run(args)
			})
		})
		if code == 0 {
			t.Errorf("%v: expected non-zero exit, got 0", args)
		}
		if !strings.Contains(errOut, "unknown argument") {
			t.Errorf("%v: expected 'unknown argument' on stderr, got: %q", args, errOut)
		}
	}
}

func TestRun_HookStillAcceptsArbitraryArgs(t *testing.T) {
	// Git passes arbitrary arguments to "hook"; validation must not apply.
	if code := run([]string{"hook", "post-checkout", "--whatever", "abc123", "1"}); code != 0 {
		t.Fatalf("got %d, want 0", code)
	}
}

func TestRun_RejectedArgsHaveNoSideEffects(t *testing.T) {
	// Fully isolated environment: on unpatched code these calls would
	// perform real installs, so HOME and the global git config are temp.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), ".gitconfig"))

	dir := t.TempDir()
	git := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.email", "t@example.com")
	git("config", "user.name", "T")

	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })

	for _, args := range [][]string{{"install", "--help"}, {"install", "--repoo"}, {"off", "--help"}} {
		captureStdout(t, func() {
			captureStderr(t, func() {
				run(args)
			})
		})
	}

	// --get-regexp exits 1 when there is no match, which is the success case here
	cmd := exec.Command("git", "config", "--global", "--get-regexp", `^hook\.git-envdiff`)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil && len(strings.TrimSpace(string(out))) > 0 {
		t.Fatalf("global hook config was written despite rejected args: %s", out)
	}
	entries, err := os.ReadDir(filepath.Join(dir, ".git", "hooks"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sample") {
			t.Fatalf("hook file %s was created despite rejected args", e.Name())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".git", "git-envdiff-disabled")); !os.IsNotExist(err) {
		t.Fatal("git-envdiff-disabled was created despite rejected args")
	}

	// sanity: a valid invocation still installs
	captureStdout(t, func() {
		if code := run([]string{"install", "--repo"}); code != 0 {
			t.Fatalf("install --repo: got exit %d, want 0", code)
		}
	})
	if _, err := os.Stat(filepath.Join(dir, ".git", "hooks", "pre-commit")); err != nil {
		t.Fatalf("install --repo did not create the pre-commit hook: %v", err)
	}
}

func TestCheckArgs(t *testing.T) {
	ok := func(cmd string, args ...string) {
		t.Helper()
		help, err := checkArgs(cmd, args)
		if help || err != nil {
			t.Errorf("checkArgs(%q, %v) = help=%v err=%v, want ok", cmd, args, help, err)
		}
	}
	wantHelp := func(cmd string, args ...string) {
		t.Helper()
		help, err := checkArgs(cmd, args)
		if !help || err != nil {
			t.Errorf("checkArgs(%q, %v) = help=%v err=%v, want help", cmd, args, help, err)
		}
	}
	wantErr := func(wantSub string, cmd string, args ...string) {
		t.Helper()
		help, err := checkArgs(cmd, args)
		if help || err == nil || !strings.Contains(err.Error(), wantSub) {
			t.Errorf("checkArgs(%q, %v) = help=%v err=%v, want error mentioning %q", cmd, args, help, err, wantSub)
		}
	}

	ok("install")
	ok("install", "--repo")
	ok("uninstall", "--repo")
	ok("update", "--check")
	ok("status")
	ok("on")
	ok("off")

	wantHelp("install", "--help")
	wantHelp("install", "-h")
	wantHelp("update", "--help")
	wantHelp("off", "--help")
	wantHelp("status", "--help")
	wantHelp("install", "--bogus", "--help") // help wins

	wantErr("--repoo", "install", "--repoo")
	wantErr("--chek", "update", "--chek")
	wantErr("--x", "status", "--x")
	wantErr("extra", "on", "extra")
	wantErr("--help-me", "off", "--help-me") // not --help, just an unknown flag
	wantErr("extra", "install", "--repo", "extra")
}
