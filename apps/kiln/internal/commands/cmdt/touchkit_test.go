package cmdt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
)

func runTouchkit(t *testing.T, want int, args ...string) (TouchkitResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"touchkit"}, args...), nil, &stdout, &stderr)
	if code != want {
		t.Fatalf("touchkit %v: exit %d, want %d\nstdout=%s\nstderr=%s", args, code, want, stdout.String(), stderr.String())
	}
	var doc TouchkitResult
	if want != ExitUsage && strings.Contains(strings.Join(args, " "), "-json") {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("json: %v\n%s", err, stdout.String())
		}
	}
	return doc, stdout.String() + stderr.String()
}

// TestTouchkitCLI writes a preset's layout, atlases and preview, then reads the layout back as an input, which writes the same layout and atlas bytes.
func TestTouchkitCLI(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "ui")
	doc, _ := runTouchkit(t, ExitOK, "-preset", "platformer", "-scale", "1,2", "-mirrored", "-out-dir", out, "-json")
	if !doc.OK || doc.Preset != "platformer" || len(doc.Atlases) != 2 || len(doc.Diagnostics) != 0 || doc.Placement == nil || len(doc.Placement.Controls) != 4 {
		t.Fatalf("doc %+v", doc)
	}
	data, err := os.ReadFile(doc.Layout)
	if err != nil {
		t.Fatal(err)
	}
	l, err := input.ParseTouchLayout(data)
	if err != nil || !l.Mirrored || l.Atlas != "platformer@2x.json" || doc.Layout != filepath.Join(out, "platformer.touch.yaml") {
		t.Fatalf("layout %s: %+v %v", doc.Layout, l, err)
	}
	for _, f := range []string{doc.Preview, doc.Atlases[0].Image, doc.Atlases[0].JSON, filepath.Join(out, "platformer@2x.png"), filepath.Join(out, "platformer@2x.json")} {
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
	}

	again := filepath.Join(dir, "again")
	doc2, _ := runTouchkit(t, ExitOK, doc.Layout, "-scale", "1,2", "-out-dir", again, "-json")
	if doc2.Layout != filepath.Join(again, "platformer.touch.yaml") {
		t.Fatalf("layout %s", doc2.Layout)
	}
	for _, f := range []string{"platformer.touch.yaml", "platformer@2x.json"} {
		a, _ := os.ReadFile(filepath.Join(out, f))
		b, _ := os.ReadFile(filepath.Join(again, f))
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs when written from the layout file", f)
		}
	}

	_, text := runTouchkit(t, ExitOK, "-controls", "stick:move,button:fire=fire,pause", "-name", "shooter", "-scale", "1", "-out-dir", out)
	if !strings.Contains(text, `stick "move"`) || !strings.Contains(text, "shooter.touch.yaml") {
		t.Errorf("summary:\n%s", text)
	}
}

// TestTouchkitDiagnostics reports a hand-written layout's under-size and overlapping buttons, exiting 1 for the error, with lines in the layout it writes, and a broken layout as a parse diagnostic.
func TestTouchkitDiagnostics(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "pad.touch.yaml")
	layout := "version: 1\nreference: {width: 844, height: 390}\ncontrols:\n  - id: a\n    kind: button\n    anchor: bottomRight\n    offset: {x: 20, y: 20}\n    size: {width: 40, height: 40}\n    action: a\n  - id: b\n    kind: button\n    anchor: bottomRight\n    offset: {x: 30, y: 20}\n    size: {width: 80, height: 80}\n    action: b\n"
	if err := os.WriteFile(src, []byte(layout), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := runTouchkit(t, ExitFailed, src, "-safe", "0", "-scale", "1", "-out-dir", filepath.Join(dir, "out"), "-json")
	got := map[string]string{}
	for _, d := range doc.Diagnostics {
		got[d.Code] = d.Severity
		if d.Line == 0 || !strings.HasSuffix(d.File, "pad.touch.yaml") {
			t.Errorf("unlocated %+v", d)
		}
	}
	if got[diag.CodeTouchkitSmallTarget] != diag.Error || got[diag.CodeTouchkitOverlap] != diag.Warning || doc.OK {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}

	bad := filepath.Join(dir, "bad.touch.yaml")
	if err := os.WriteFile(bad, []byte("version: 2\nreference: {width: 844, height: 390}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ = runTouchkit(t, ExitFailed, bad, "-out-dir", filepath.Join(dir, "bad"), "-json")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeParse || doc.Diagnostics[0].Line != 1 {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}
}

func TestTouchkitUsage(t *testing.T) {
	for _, args := range [][]string{
		{"-preset", "racing"},
		{"-preset", "action", "-controls", "stick"},
		{"-controls", "button"},
		{"-controls", "stick,stick,button:a"},
		{"-scale", "5"},
		{"-safe", "1,2"},
		{"-reference", "844"},
		{"-style", "neon"},
		{"-idle-alpha", "2"},
		{"layout.touch.yaml", "-preset", "action"},
	} {
		runTouchkit(t, ExitUsage, append(args, "-out-dir", t.TempDir())...)
	}
}
