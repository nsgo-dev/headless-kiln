// Package beside starts kiln processes that outlive the one that starts them.
package beside

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
)

// OwnProcess is set where this process is kiln, as pkg/kilncli's Main runs it, rather than a program that calls it: only then does starting the executable again start kiln.
var OwnProcess bool

// line is open as long as this process lives.
var line *os.File

const word = "go on\n"

// Start starts kiln again with args and env added to its environment, for work that this run need not wait for. It writes nothing anybody sees and goes on when this process ends, which is when its standard input does: that is empty unless this process came as far as Release, so that an interrupted one leaves nothing at work.
func Start(args []string, env ...string) error {
	if !OwnProcess {
		return errors.New("this process is not kiln")
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := command(self, args, env)
	cmd.SysProcAttr = Detached()
	// Windows deletes no directory in which a process runs.
	cmd.Dir = os.TempDir()
	in, out, err := os.Pipe()
	if err != nil {
		return err
	}
	defer in.Close()
	cmd.Stdin = in
	if err := cmd.Start(); err != nil {
		out.Close()
		return err
	}
	line = out
	return cmd.Process.Release()
}

// RunNow runs kiln as Start does, from a process that was itself started so, and waits for it. It may go to its work at once.
func RunNow(args []string, env ...string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := command(self, args, env)
	cmd.Stdin = strings.NewReader(word)
	return cmd.Run()
}

func command(self string, args, env []string) *exec.Cmd {
	cmd := exec.Command(self, args...)
	// A program that embeds kiln runs as kiln only under its name.
	cmd.Args[0] = "kiln"
	cmd.Env = append(os.Environ(), env...)
	return cmd
}

// Release has what Start started, if anything, go on to its work once this process has ended.
func Release() {
	if line != nil {
		_, _ = line.WriteString(word)
	}
}

// Await waits, in a process that Start started, for the one that did to end, and reports whether that came as far as Release.
func Await() bool {
	said, _ := io.ReadAll(os.Stdin)
	return string(said) == word
}
