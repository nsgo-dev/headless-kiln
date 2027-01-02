// Package kilncli runs the kiln command line inside another Go program, so an app that already links Kiln can offer every kiln command to its users and agents without shipping the separate kiln executable, which would link Kiln a second time.
//
// Run is the library entry: it returns the exit code the kiln executable would, never exits the process, and makes no process-wide choices for its host. Main and Dispatch own the process, so they also make the one choice the kiln executable makes for itself: the garbage collection target. The hardware GPU backend stays with the program that links this package, because a library must not choose its host's renderer: cmd/kiln imports _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu", NSGo apps link a backend already, and without one -device auto renders on the CPU and -device gpu fails.
//
// An app becomes kiln by calling Dispatch on the first line of main and putting the directory Link returns on the PATH of the processes it starts, so `kiln` in an agent's shell runs the app's own copy of Kiln. Dispatch is also what lets `kiln mcp` work through Run, because the MCP server runs each tool call by starting the current executable as kiln.
package kilncli

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/beside"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/skills"
)

// gcPercent is the garbage collection target kiln runs with when GOGC is unset. Rendering allocates many short-lived buffers on a small live heap, so the default of 100 collects far more often than it needs to: on an idle 12-core machine 800 rendered frames 25-30% faster than 100 in every render mode, and 400 sits between them to keep the peak heap lower. It changes no pixel.
const gcPercent = 400

// Run runs kiln with args, the arguments after the program name, such as {"check", "hero.scene.yaml"}, and returns its exit code: 0 on success or help, 1 when a command fails, 2 when it is called wrongly. A nil stdin reads as empty, for hosts that give the commands no input. `kiln mcp` runs each tool call by starting the current executable as kiln, so a host that serves mcp through Run must also call Dispatch on the first line of main, or each call starts the host itself.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if stdin == nil {
		stdin = strings.NewReader("")
	}
	return cliassetgraph.Run(args, stdin, stdout, stderr)
}

// Main runs the process as kiln with os.Args and exits with its code; it never returns. It is the whole of cmd/kiln's main, so a program that calls it behaves as the kiln executable does.
func Main() {
	if _, set := os.LookupEnv("GOGC"); !set {
		debug.SetGCPercent(gcPercent)
	}
	beside.OwnProcess = true
	os.Exit(Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// Dispatch runs Main when the process was started as kiln, through the entry Link made or any other file named kiln, and returns otherwise. Call it on the first line of main, before the program parses flags or opens a window.
func Dispatch() {
	if invokedAsKiln(os.Args, os.Executable, runtime.GOOS) {
		Main()
	}
}

// invokedAsKiln reports whether the process was started under the name kiln: the base name of argv[0], which is what a shell or a symlink passes, or on Windows also of the executable, since a hard link is a file of its own and a caller may pass any argv[0] there.
func invokedAsKiln(argv []string, executable func() (string, error), goos string) bool {
	if len(argv) > 0 && isKilnName(argv[0], goos) {
		return true
	}
	if goos != "windows" {
		return false
	}
	self, err := executable()
	return err == nil && isKilnName(self, goos)
}

// isKilnName reports whether path names kiln: exactly kiln on Linux, kiln in any case on macOS, whose file system ignores case by default, so a shell finds the entry under any casing and passes that casing on, and on Windows kiln or kiln.exe in any case.
func isKilnName(path, goos string) bool {
	switch goos {
	case "windows":
		// Windows takes either separator, whatever GOOS the test runs on.
		base := path[strings.LastIndexAny(path, `/\`)+1:]
		return strings.EqualFold(base, "kiln") || strings.EqualFold(base, "kiln.exe")
	case "darwin":
		return strings.EqualFold(filepath.Base(path), "kiln")
	}
	return filepath.Base(path) == "kiln"
}

// Skill returns the agent skill that teaches the Kiln workflow, SKILL.md at its root, the same file kiln skill prints. To install it as a directory named kiln in an agent's skills directory, run kiln skill -install through Run, which replaces an earlier copy as a whole; a program copying it itself must do the same, since os.CopyFS refuses to overwrite the files an earlier version left there.
func Skill() fs.FS {
	return skills.Kiln()
}
