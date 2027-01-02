package beside

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// roleEnv makes the test binary a process that starts another beside it, or that other one, and dirEnv is where they leave their marks.
const (
	roleEnv = "KILN_BESIDE_ROLE"
	dirEnv  = "KILN_BESIDE_DIR"
)

func TestMain(m *testing.M) {
	dir := os.Getenv(dirEnv)
	switch role := os.Getenv(roleEnv); role {
	case "ends", "hangs":
		OwnProcess = true
		if err := Start(nil, roleEnv+"=beside"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if role == "hangs" {
			mark(dir, "started", "")
			time.Sleep(time.Minute)
			os.Exit(1)
		}
		Release()
		time.Sleep(200 * time.Millisecond)
		mark(dir, "ended", "")
	case "beside":
		asked := Await()
		_, err := os.Stat(filepath.Join(dir, "ended"))
		mark(dir, "beside", fmt.Sprintf("asked %v, after the end %v", asked, err == nil))
	default:
		os.Exit(m.Run())
	}
	os.Exit(0)
}

func mark(dir, name, text string) {
	tmp := filepath.Join(dir, name+".tmp")
	if os.WriteFile(tmp, []byte(text), 0o644) != nil || os.Rename(tmp, filepath.Join(dir, name)) != nil {
		os.Exit(1)
	}
}

// marked waits for what a process leaves under name.
func marked(t *testing.T, dir, name string) string {
	t.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if raw, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return string(raw)
		}
	}
	t.Fatalf("no process left %s", name)
	return ""
}

// TestStart checks that a process started beside another goes to work once that has ended, and not when that was killed.
func TestStart(t *testing.T) {
	if err := Start(nil); err == nil {
		t.Fatal("a program that only calls kiln started itself")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	first := func(role string) (*exec.Cmd, string) {
		dir := t.TempDir()
		cmd := exec.Command(self)
		cmd.Env = append(os.Environ(), roleEnv+"="+role, dirEnv+"="+dir)
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		return cmd, dir
	}
	cmd, dir := first("ends")
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if got, want := marked(t, dir, "beside"), "asked true, after the end true"; got != want {
		t.Errorf("beside a process that ended: %s, want %s", got, want)
	}
	cmd, dir = first("hangs")
	marked(t, dir, "started")
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if got, want := marked(t, dir, "beside"), "asked false, after the end false"; got != want {
		t.Errorf("beside a process that was killed: %s, want %s", got, want)
	}
}
