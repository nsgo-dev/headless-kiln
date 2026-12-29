package cliassemble2

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
)

// previewEndpointDir returns where the endpoint lives: the test's directory, else previewipc.DefaultDir.
func (a *App) PreviewEndpointDir() (string, error) {
	if a.PreviewDir != "" {
		return a.PreviewDir, nil
	}
	return previewipc.DefaultDir()
}

// findPreviewBinary looks for kiln-preview next to the running kiln first, which is where an install puts both, then on PATH.
func (a *App) FindPreviewBinary() (string, error) {
	name := clicore.PreviewBinary
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := a.Executable
	if executable == nil {
		executable = os.Executable
	}
	var sibling string
	if self, err := executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(self); err == nil {
			self = resolved
		}
		sibling = filepath.Join(filepath.Dir(self), name)
		if info, err := os.Stat(sibling); err == nil && info.Mode().IsRegular() {
			return sibling, nil
		}
	}
	lookPath := a.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if p, err := lookPath(clicore.PreviewBinary); err == nil {
		return p, nil
	}
	where := "on PATH"
	if sibling != "" {
		where = "at " + sibling + " or on PATH"
	}
	return "", fmt.Errorf("%s is not installed: found no %s %s. Download the kiln-preview archive from https://github.com/nsgo-dev/headless-kiln/releases and put the program next to kiln, build it with `go install ./cmd/kiln-preview` from apps/preview of the kiln repository, or render headless images with kiln views", clicore.PreviewBinary, name, where)
}
