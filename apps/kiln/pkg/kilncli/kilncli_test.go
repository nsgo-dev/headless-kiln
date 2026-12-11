package kilncli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMain lets the test binary stand in for a program that embeds kiln: started through the entry Link makes, it runs as kiln.
func TestMain(m *testing.M) {
	Dispatch()
	os.Exit(m.Run())
}

const hopScene = "../../examples/hop/hop.scene.yaml"

func TestRun(t *testing.T) {
	skill, err := fs.ReadFile(Skill(), "SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		code int
		out  string // substring expected on stdout or stderr
	}{
		{"help", []string{"help"}, 0, "usage: kiln"},
		{"command help", []string{"check", "-h"}, 0, "kiln check"},
		{"check", []string{"check", hopScene}, 0, ""},
		{"skill", []string{"skill"}, 0, string(skill)},
		{"unknown", []string{"no-such-command"}, 2, "unknown command"},
		{"no arguments", nil, 2, "usage: kiln"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.code {
				t.Fatalf("Run(%q) = %d, want %d\nstdout: %s\nstderr: %s", tc.args, code, tc.code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stdout.String()+stderr.String(), tc.out) {
				t.Fatalf("Run(%q) output lacks %q\nstdout: %s\nstderr: %s", tc.args, tc.out, stdout.String(), stderr.String())
			}
		})
	}
}

func TestInvokedAsKiln(t *testing.T) {
	exe := func(path string) func() (string, error) {
		return func() (string, error) { return path, nil }
	}
	noExe := func() (string, error) { return "", errors.New("no executable") }
	cases := []struct {
		argv0, exe, goos string
		want             bool
	}{
		{"kiln", "/Applications/Scenra.app/Contents/MacOS/Scenra", "darwin", true},
		{"/home/a/.local/share/scenra/bin/kiln", "/opt/scenra/scenra", "linux", true},
		{"/opt/scenra/scenra", "/opt/scenra/scenra", "linux", false},
		{"Kiln", "", "darwin", true},
		{"/Users/a/bin/KILN", "", "darwin", true},
		{"Kiln", "", "linux", false},
		{"kiln.exe", "", "linux", false},
		{"kilns", "", "linux", false},
		{"", "", "linux", false},
		{`C:\Users\a\AppData\Local\Scenra\bin\KILN.EXE`, "", "windows", true},
		{"kiln", "", "windows", true},
		{"C:/tools/Kiln", "", "windows", true},
		{"scenra", `C:\Users\a\AppData\Local\Scenra\bin\kiln.exe`, "windows", true},
		{"scenra", `C:\Program Files\Scenra\Scenra.exe`, "windows", false},
		{`C:\Program Files\Scenra\Scenra.exe`, "", "windows", false},
	}
	for _, tc := range cases {
		executable := noExe
		if tc.exe != "" {
			executable = exe(tc.exe)
		}
		if got := invokedAsKiln([]string{tc.argv0, "check"}, executable, tc.goos); got != tc.want {
			t.Errorf("invokedAsKiln(%q, executable %q, %s) = %v, want %v", tc.argv0, tc.exe, tc.goos, got, tc.want)
		}
	}
	if invokedAsKiln(nil, noExe, "windows") {
		t.Error("invokedAsKiln with no argv = true")
	}
}

// TestLinkRunsKiln starts the test binary through the entry Link made, by its path and from PATH, and checks that it runs as kiln.
func TestLinkRunsKiln(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "bin")
	got, err := Link(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("Link(%q) = %q", dir, got)
	}
	entry := filepath.Join(dir, entryName)

	out, err := exec.Command(entry, "help").Output()
	if err != nil || !strings.HasPrefix(string(out), "usage: kiln") {
		t.Fatalf("%s help: %v\n%s", entry, err, out)
	}
	cmd := exec.Command(entry, "check", hopScene)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s check: %v\n%s", entry, err, out)
	}
	cmd = exec.Command(entry, "no-such-command")
	if err := cmd.Run(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 2 {
		t.Fatalf("%s no-such-command: %v, want exit 2", entry, err)
	}

	t.Setenv("PATH", got+string(os.PathListSeparator)+os.Getenv("PATH"))
	found, err := exec.LookPath("kiln")
	if err != nil {
		t.Fatal(err)
	}
	if !isExecutable(found, entry) {
		t.Fatalf("kiln on PATH is %s, want %s", found, entry)
	}
	before, err := os.Lstat(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Link(dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.Lstat(entry)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) || !os.SameFile(before, after) {
		t.Error("Link replaced an entry that already ran the executable")
	}
}

// TestLinkFollowsTheExecutable links one executable, then another, as after an app is updated or moved, and checks the entry follows.
func TestLinkFollowsTheExecutable(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bin")
	first, second := fakeExecutable(t, root, "first"), fakeExecutable(t, root, "second")
	for _, target := range []string{first, second, first} {
		if _, err := link(dir, target); err != nil {
			t.Fatal(err)
		}
		requireEntry(t, filepath.Join(dir, entryName), target)
	}
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	if _, err := link(dir, second); err != nil {
		t.Fatal(err)
	}
	requireEntry(t, filepath.Join(dir, entryName), second)
	requireOnlyEntry(t, dir)
}

// TestLinkWhileRunning replaces the entry while a kiln started from it is still running, which Windows forbids for the running file itself.
func TestLinkWhileRunning(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bin")
	if _, err := Link(dir); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dir, entryName)
	// kiln mcp serves until its stdin closes.
	cmd := exec.Command(entry, "mcp")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stdin.Close()
		cmd.Wait()
	})
	other := fakeExecutable(t, root, "updated")
	if _, err := link(dir, other); err != nil {
		t.Fatalf("relink while kiln runs: %v", err)
	}
	requireEntry(t, entry, other)
	stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the running kiln: %v", err)
	}
	if _, err := link(dir, other); err != nil {
		t.Fatal(err)
	}
	requireOnlyEntry(t, dir)
}

func TestLinkRefusesTheExecutable(t *testing.T) {
	dir := t.TempDir()
	target := fakeExecutable(t, dir, strings.TrimSuffix(entryName, ".exe"))
	if _, err := link(dir, target); err == nil {
		t.Fatal("link replaced the executable with a link to itself")
	}
	if info, err := os.Lstat(target); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the executable is gone: %v", err)
	}
}

// TestLinkRefusesTheExecutableThroughASymlink gives link the executable's directory under another name, as /tmp names /private/tmp on macOS.
func TestLinkRefusesTheExecutableThroughASymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need a privilege on Windows")
	}
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	target := fakeExecutable(t, real, entryName)
	if _, err := link(alias, target); err == nil {
		t.Fatal("link replaced the executable with a link to itself")
	}
	if info, err := os.Lstat(target); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the executable is gone: %v", err)
	}
}

// TestMCPCallsRunAsKiln checks that kiln mcp, started through the entry, runs each tool call as kiln: the call starts the executable again, which here is the test binary, not a kiln executable.
func TestMCPCallsRunAsKiln(t *testing.T) {
	dir, err := Link(filepath.Join(t.TempDir(), "bin"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	transport := &mcp.CommandTransport{Command: exec.Command(filepath.Join(dir, entryName), "mcp")}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v0"}, nil).Connect(ctx, transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	hop, err := filepath.Abs(filepath.Dir(hopScene))
	if err != nil {
		t.Fatal(err)
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "check", Arguments: map[string]any{"path": filepath.Base(hopScene), "dir": hop}})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	var doc struct {
		Command string `json:"command"`
		OK      bool   `json:"ok"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil || res.IsError || doc.Command != "check" || !doc.OK {
		t.Fatalf("check through kiln mcp failed (%v):\n%s", err, text)
	}
}

// fakeExecutable writes a file named name (name.exe on Windows) in dir and returns its path.
func fakeExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(name), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// requireEntry fails unless entry runs target: a symlink to it, or on Windows the same file or a copy of it.
func requireEntry(t *testing.T, entry, target string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		if dest, err := os.Readlink(entry); err != nil || dest != target {
			t.Fatalf("%s points at %q (%v), want %s", entry, dest, err, target)
		}
		return
	}
	got, err := os.ReadFile(entry)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s holds %q, want %s's %q", entry, got, target, want)
	}
}

// requireOnlyEntry fails when dir holds anything but the entry, such as a temporary file or an old entry left behind.
func requireOnlyEntry(t *testing.T, dir string) {
	t.Helper()
	names, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0].Name() != entryName {
		var got []string
		for _, n := range names {
			got = append(got, n.Name())
		}
		t.Fatalf("%s holds %q, want only %s", dir, got, entryName)
	}
}
