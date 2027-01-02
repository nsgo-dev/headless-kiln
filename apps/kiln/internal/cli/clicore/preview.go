package clicore

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/beside"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/previewipc"
)

// previewBinary is the name of the desktop viewer kiln preview launches, without the .exe Windows adds.
const PreviewBinary = "kiln-preview"

// previewLogName is the file in the endpoint directory that a launched kiln-preview writes its stderr to.
const PreviewLogName = "kiln-preview.log"

const (
	// previewSendTimeout bounds the wait for a running window to answer.
	PreviewSendTimeout = 3 * time.Second
	// previewLaunchWait is how long kiln watches a launched kiln-preview: one that fails to load the asset exits within it, and its log becomes the error.
	PreviewLaunchWait = 1500 * time.Millisecond
	// previewLogTail is how much of the log a failure quotes.
	previewLogTail = 2048
)

// Values of previewResult.Mode.
const (
	PreviewReused   = "reused"
	PreviewLaunched = "launched"
)

type PreviewResult struct {
	JSONResult
	Path string `json:"path"`
	Anim string `json:"anim,omitempty"`
	// Mode says how the asset reached a window: reused, sent to a running kiln-preview, or launched, by starting one.
	Mode string `json:"mode,omitempty"`
	// PID is the process ID of the kiln-preview showing the asset.
	PID int `json:"pid,omitempty"`
	// Binary is the kiln-preview that was launched.
	Binary string `json:"binary,omitempty"`
	// Log is the file the launched kiln-preview writes its errors to.
	Log string `json:"log,omitempty"`
	// Device is the -device the launched kiln-preview renders with; a reused window keeps the device it was launched with.
	Device string `json:"device,omitempty"`
}

// previewInput returns the absolute path of a file kiln preview hands over, which must exist: the window resolves nothing against kiln's working directory.
func PreviewInput(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("%s is a directory, not a model or scene file", p)
	}
	return abs, nil
}

// launchPreview starts bin detached from kiln's terminal on path, with its stderr in a log file in the endpoint directory, and returns its process ID and the log's path. A kiln-preview that exits within previewLaunchWait with a failure is reported with the end of its log.
func LaunchPreview(bin, dir, path, anim, device string, newWindow bool) (int, string, error) {
	if err := previewipc.PrepareDir(dir); err != nil {
		return 0, "", err
	}
	logPath := filepath.Join(dir, PreviewLogName)
	logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, "", err
	}
	defer logFile.Close()
	var args []string
	if anim != "" {
		args = append(args, "-anim", anim)
	}
	args = append(args, "-device", device)
	if newWindow {
		args = append(args, "-new-window")
	}
	args = append(args, "--", path)
	cmd := exec.Command(bin, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	// The window must use the endpoint kiln looked at, whatever chose it.
	cmd.Env = append(os.Environ(), previewipc.DirEnv+"="+dir)
	cmd.SysProcAttr = beside.Detached()
	if err := cmd.Start(); err != nil {
		return 0, logPath, fmt.Errorf("starting %s: %w", bin, err)
	}
	pid := cmd.Process.Pid
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		if err == nil {
			// It handed the asset to a window that came up meanwhile, and exited.
			return pid, logPath, nil
		}
		msg := fmt.Sprintf("%s exited: %v", PreviewBinary, err)
		if tail := readTail(logPath, previewLogTail); tail != "" {
			msg += ": " + tail
		}
		return pid, logPath, errors.New(msg)
	case <-time.After(PreviewLaunchWait):
		return pid, logPath, nil
	}
}

// readTail returns at most the last n bytes of the file at path, trimmed, with its lines joined by "; ".
func readTail(path string, n int64) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if int64(len(data)) > n {
		data = data[int64(len(data))-n:]
	}
	text := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	return strings.ReplaceAll(text, "\n", "; ")
}
