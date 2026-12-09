package cli

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/previewipc"
)

// previewCommand hands an asset to the kiln-preview desktop window: kiln itself opens no window, so it asks a running kiln-preview over the per-user endpoint of previewipc, or launches one.
var previewCommand = &command{
	name:    "preview",
	args:    "<path>",
	summary: "Show a model or scene in the kiln-preview desktop window, reusing the running window or launching kiln-preview",
	define:  definePreview,
}

// previewBinary is the name of the desktop viewer kiln preview launches, without the .exe Windows adds.
const previewBinary = "kiln-preview"

// previewLogName is the file in the endpoint directory that a launched kiln-preview writes its stderr to.
const previewLogName = "kiln-preview.log"

const (
	// previewSendTimeout bounds the wait for a running window to answer.
	previewSendTimeout = 3 * time.Second
	// previewLaunchWait is how long kiln watches a launched kiln-preview: one that fails to load the asset exits within it, and its log becomes the error.
	previewLaunchWait = 1500 * time.Millisecond
	// previewLogTail is how much of the log a failure quotes.
	previewLogTail = 2048
)

// Values of previewResult.Mode.
const (
	previewReused   = "reused"
	previewLaunched = "launched"
)

type previewResult struct {
	result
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

func definePreview(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		anim      string
		newWindow bool
		asJSON    bool
		device    string
	)
	fs.StringVar(&anim, "anim", "", "timeline cutscene `file` (*.cutscene.yaml) that animates the asset in the window")
	fs.BoolVar(&newWindow, "new-window", false, "launch another kiln-preview window instead of reusing the running one")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	addDeviceFlag(fs, &device, render.DeviceAuto)
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("preview takes one model or scene file, got %d arguments", len(args))
		}
		device, err := parseDeviceFlag(device)
		if err != nil {
			return err
		}
		deviceSet := false
		fs.Visit(func(f *flag.Flag) { deviceSet = deviceSet || f.Name == "device" })
		path, err := previewInput(args[0])
		if err != nil {
			return err
		}
		if anim != "" {
			if anim, err = previewInput(anim); err != nil {
				return err
			}
		}
		doc := previewResult{result: result{Version: jsonVersion, Command: "preview"}, Path: path, Anim: anim}
		dir, err := a.previewEndpointDir()
		if err != nil {
			return err
		}
		if !newWindow {
			resp, err := previewipc.Send(dir, previewipc.Request{Action: previewipc.ActionOpen, Path: path, Anim: anim}, previewSendTimeout)
			if err == nil {
				doc.Mode, doc.PID = previewReused, resp.PID
				if !asJSON {
					fmt.Fprintf(a.stdout, "opened %s in the running kiln-preview (pid %d)\n", path, resp.PID)
				}
				if deviceSet {
					fmt.Fprintf(a.stderr, "kiln preview: the running kiln-preview keeps the device it was launched with; pass -new-window to open a window with -device %s\n", device)
				}
				return a.finish(asJSON, &doc, &doc.result)
			}
			if !errors.Is(err, previewipc.ErrNoInstance) {
				fmt.Fprintf(a.stderr, "kiln preview: %v; launching a new window\n", err)
			}
		}
		bin, err := a.findPreviewBinary()
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.Binary = bin
		pid, logPath, err := launchPreview(bin, dir, path, anim, device, newWindow)
		doc.Log, doc.Device = logPath, device
		if err != nil {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		doc.Mode, doc.PID = previewLaunched, pid
		if !asJSON {
			fmt.Fprintf(a.stdout, "launched %s (pid %d) for %s\n", bin, pid, path)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// previewInput returns the absolute path of a file kiln preview hands over, which must exist: the window resolves nothing against kiln's working directory.
func previewInput(p string) (string, error) {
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

// previewEndpointDir returns where the endpoint lives: the test's directory, else previewipc.DefaultDir.
func (a *app) previewEndpointDir() (string, error) {
	if a.previewDir != "" {
		return a.previewDir, nil
	}
	return previewipc.DefaultDir()
}

// findPreviewBinary looks for kiln-preview next to the running kiln first, which is where an install puts both, then on PATH.
func (a *app) findPreviewBinary() (string, error) {
	name := previewBinary
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable := a.executable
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
	lookPath := a.lookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if p, err := lookPath(previewBinary); err == nil {
		return p, nil
	}
	where := "on PATH"
	if sibling != "" {
		where = "at " + sibling + " or on PATH"
	}
	return "", fmt.Errorf("%s is not installed: found no %s %s. Install it next to kiln with `go install ./cmd/kiln-preview` from apps/preview of the kiln repository, or render headless images with kiln views", previewBinary, name, where)
}

// launchPreview starts bin detached from kiln's terminal on path, with its stderr in a log file in the endpoint directory, and returns its process ID and the log's path. A kiln-preview that exits within previewLaunchWait with a failure is reported with the end of its log.
func launchPreview(bin, dir, path, anim, device string, newWindow bool) (int, string, error) {
	if err := previewipc.PrepareDir(dir); err != nil {
		return 0, "", err
	}
	logPath := filepath.Join(dir, previewLogName)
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
	cmd.SysProcAttr = detachedProcAttr()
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
		msg := fmt.Sprintf("%s exited: %v", previewBinary, err)
		if tail := readTail(logPath, previewLogTail); tail != "" {
			msg += ": " + tail
		}
		return pid, logPath, errors.New(msg)
	case <-time.After(previewLaunchWait):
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
