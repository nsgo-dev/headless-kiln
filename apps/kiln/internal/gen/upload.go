package gen

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// UploadEnv names the command template that publishes a local image and prints its URL, for Hunyuan's multi-view images, which take only URLs. Kiln has no host of its own: the user chooses where unreleased art goes, or passes URLs.
const UploadEnv = "KILN_GEN_UPLOAD_CMD"

// Uploader runs the upload command template: {file} becomes the quoted path, and the last line the command prints that starts with http is the URL.
type Uploader struct {
	Template string
	// Run runs a shell command line and returns its stdout; nil runs it through sh -c, or cmd /C on Windows.
	Run func(ctx context.Context, line string) ([]byte, error)
}

// Upload publishes file and returns its URL.
func (u *Uploader) Upload(ctx context.Context, file string) (string, error) {
	if !strings.Contains(u.Template, "{file}") {
		return "", fmt.Errorf("%s must contain {file}, where the image's path goes", UploadEnv)
	}
	line := strings.ReplaceAll(u.Template, "{file}", shellQuote(file))
	run := u.Run
	if run == nil {
		run = runShell
	}
	out, err := run(ctx, line)
	if err != nil {
		return "", fmt.Errorf("%s for %s: %w", UploadEnv, file, err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
			return l, nil
		}
	}
	return "", fmt.Errorf("%s for %s printed no http(s) URL", UploadEnv, file)
}

func runShell(ctx context.Context, line string) ([]byte, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", line)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", line)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && stderr.Len() > 0 {
		return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, err
}

// shellQuote quotes a path for the platform's shell.
func shellQuote(s string) string {
	if runtime.GOOS == "windows" {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
