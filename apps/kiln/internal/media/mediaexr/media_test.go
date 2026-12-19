package mediaexr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeFFmpegEnv makes the test binary act as ffmpeg: "ok" writes its arguments, one per line, to the last argument; "fail" writes a partial output, prints to stderr and exits 1.
const fakeFFmpegEnv = "KILN_MEDIA_FAKE_FFMPEG"

func TestMain(m *testing.M) {
	switch os.Getenv(fakeFFmpegEnv) {
	case "ok":
		args := os.Args[1:]
		if err := os.WriteFile(args[len(args)-1], []byte(strings.Join(args, "\n")), 0o644); err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		os.Exit(0)
	case "fail":
		args := os.Args[1:]
		os.WriteFile(args[len(args)-1], []byte("partial"), 0o644)
		os.Stderr.WriteString("Unknown encoder 'libx264'\n")
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func TestEncodeMP4NoFFmpeg(t *testing.T) {
	lookPath := func(string) (string, error) {
		return "", errors.New(`exec: "ffmpeg": executable file not found in $PATH`)
	}
	dir := filepath.Join("out", "pelican")
	out := filepath.Join(dir, "anim.mp4")
	cmdline, err := EncodeMP4(context.Background(), lookPath, dir, 1, 12, out)
	if !errors.Is(err, ErrNoFFmpeg) {
		t.Fatalf("err = %v, want ErrNoFFmpeg", err)
	}
	pattern := filepath.Join(dir, "frame-%06d.png")
	want := "ffmpeg -hide_banner -loglevel error -y -framerate 12 -start_number 1 -i " + shellQuote(pattern) + " -vf 'pad=ceil(iw/2)*2:ceil(ih/2)*2' -c:v libx264 -pix_fmt yuv420p -movflags +faststart " + shellQuote(out)
	if cmdline != want {
		t.Fatalf("command line\n got %s\nwant %s", cmdline, want)
	}
	if !strings.Contains(err.Error(), cmdline) {
		t.Errorf("error does not carry the command line: %v", err)
	}
}

func TestEncodeMP4RunsFFmpeg(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lookPath := func(name string) (string, error) {
		if name != "ffmpeg" {
			t.Errorf("looked up %q", name)
		}
		return self, nil
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "anim.mp4")

	t.Setenv(fakeFFmpegEnv, "ok")
	cmdline, err := EncodeMP4(context.Background(), lookPath, dir, 7, 24, out)
	if err != nil {
		t.Fatalf("EncodeMP4: %v", err)
	}
	if cmdline != FFmpegCommand(dir, 7, 24, out) {
		t.Errorf("command line %q", cmdline)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Join(FFmpegArgs(dir, 7, 24, out), "\n"); string(got) != want {
		t.Fatalf("ffmpeg ran with\n%s\nwant\n%s", got, want)
	}

	t.Setenv(fakeFFmpegEnv, "fail")
	_, err = EncodeMP4(context.Background(), lookPath, dir, 1, 24, out)
	if err == nil || !strings.Contains(err.Error(), "Unknown encoder 'libx264'") {
		t.Fatalf("failing ffmpeg: err = %v, want its stderr", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Errorf("partial output left behind: %v", statErr)
	}

	if _, err := EncodeMP4(context.Background(), lookPath, dir, 1, 0, out); err == nil {
		t.Error("fps 0: no error")
	}
}

func TestFFmpegArgsEscapesPercent(t *testing.T) {
	args := FFmpegArgs(filepath.Join("out", "100%"), 1, 12, "x.mp4")
	if got, want := args[slices.Index(args, "-i")+1], filepath.Join("out", "100%%", "frame-%06d.png"); got != want {
		t.Fatalf("pattern %q, want %q", got, want)
	}
}

func TestFFmpegArgsDashOutput(t *testing.T) {
	out := filepath.Join("-dash", "anim.mp4")
	args := FFmpegArgs(filepath.Join("-dash", "frames"), 1, 12, out)
	if got, want := args[len(args)-1], "."+string(filepath.Separator)+out; got != want {
		t.Fatalf("output %q, want %q", got, want)
	}
	if got, want := args[slices.Index(args, "-i")+1], filepath.Join("-dash", "frames", "frame-%06d.png"); got != want {
		t.Fatalf("pattern %q, want %q", got, want)
	}
	if cmd := FFmpegCommand("-dash", 1, 12, out); !strings.HasSuffix(cmd, " ./-dash/anim.mp4") && filepath.Separator == '/' {
		t.Errorf("command line %s", cmd)
	}
}

func TestShellQuote(t *testing.T) {
	for in, want := range map[string]string{
		"out/pelican/anim.mp4": "out/pelican/anim.mp4",
		"frame-%06d.png":       "frame-%06d.png",
		"+faststart":           "+faststart",
		"":                     "''",
		"my dir/a.mp4":         "'my dir/a.mp4'",
		"it's":                 `'it'\''s'`,
		"pad=ceil(iw/2)*2":     "'pad=ceil(iw/2)*2'",
		`C:\out\a.mp4`:         `'C:\out\a.mp4'`,
	} {
		if got := shellQuote(in); got != want {
			t.Errorf("shellQuote(%q) = %s, want %s", in, got, want)
		}
	}
}
