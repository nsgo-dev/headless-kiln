package gen

import (
	"context"
	"os/exec"
	"syscall"
)

// shellCommand runs line through cmd. The command line is set verbatim: Go would quote line by the C runtime's rules, which cmd does not undo, so a quoted path would reach the program with backslash-escaped quotes. /S makes cmd strip only the outer pair of quotes and run what is inside as typed.
func shellCommand(ctx context.Context, line string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /S /C "` + line + `"`}
	return cmd
}
