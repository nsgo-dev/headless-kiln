package mediaexr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrNoFFmpeg is returned by EncodeMP4 when ffmpeg is not on PATH.
var ErrNoFFmpeg = errors.New("ffmpeg not found on PATH")

// FFmpegArgs returns the arguments, after the program name, of the ffmpeg run that encodes the frames dir/frame-%06d.png, numbered from first without a gap, into an H.264 MP4 at out playing fps frames per second. The video is yuv420p, which most players need, so odd sizes are padded by one pixel to even ones.
func FFmpegArgs(dir string, first, fps int, out string) []string {
	// A % in the directory would read as part of the image2 pattern.
	pattern := filepath.Join(strings.ReplaceAll(dir, "%", "%%"), frameNamePattern)
	// The output is a bare positional argument, so a relative path starting with '-' would read as an option.
	if strings.HasPrefix(out, "-") {
		out = "." + string(filepath.Separator) + out
	}
	return []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-framerate", strconv.Itoa(fps),
		"-start_number", strconv.Itoa(first),
		"-i", pattern,
		"-vf", "pad=ceil(iw/2)*2:ceil(ih/2)*2",
		"-c:v", "libx264",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		out,
	}
}

// FFmpegCommand is the ffmpeg command line FFmpegArgs describes, quoted for a POSIX shell, so a user can run it themselves.
func FFmpegCommand(dir string, first, fps int, out string) string {
	args := append([]string{"ffmpeg"}, FFmpegArgs(dir, first, fps, out)...)
	for i, a := range args {
		args[i] = shellQuote(a)
	}
	return strings.Join(args, " ")
}

// EncodeMP4 runs ffmpeg to encode the frames in dir, numbered from first without a gap, into out at fps frames per second, finding ffmpeg with lookPath (exec.LookPath outside tests). It always returns the command line FFmpegCommand gives, so a caller can report it. When lookPath fails the error wraps ErrNoFFmpeg and nothing runs; when ffmpeg fails the error carries its stderr and a partial out is removed.
func EncodeMP4(ctx context.Context, lookPath func(string) (string, error), dir string, first, fps int, out string) (cmdline string, err error) {
	cmdline = FFmpegCommand(dir, first, fps, out)
	if fps <= 0 {
		return cmdline, fmt.Errorf("media: mp4 fps %d must be positive", fps)
	}
	bin, err := lookPath("ffmpeg")
	if err != nil {
		return cmdline, fmt.Errorf("media: %w (%v); install ffmpeg and run: %s", ErrNoFFmpeg, err, cmdline)
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, FFmpegArgs(dir, first, fps, out)...)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(out)
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return cmdline, fmt.Errorf("media: ffmpeg: %w: %s", err, msg)
		}
		return cmdline, fmt.Errorf("media: ffmpeg: %w", err)
	}
	return cmdline, nil
}

// shellQuote quotes s for a POSIX shell, leaving words made only of safe characters bare.
func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_@%+=:,./-", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
