package clitests13

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/cues"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/commands/cmdcu"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestCuesPreset writes the action pack under a game's asset root, which NSGo Game's cues.Parse reads, with its particle and sound files and a contact sheet, and writes the same bytes again.
func TestCuesPreset(t *testing.T) {
	dir := t.TempDir()
	out, preview := filepath.Join(dir, "game", "fx", "action.cues.yaml"), filepath.Join(dir, "sheet.png")
	code, stdout, stderr := clitest1.RunCapture(t, "cues", "-preset", "action", "-o", out, "-root", filepath.Join(dir, "game"), "-preview", preview, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc cmdcu.CuesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || doc.Command != "cues" || doc.Output != out || doc.Preview != preview || len(doc.Cues) != 6 || len(doc.Files) != 18 || doc.MaxShake != 12 {
		t.Fatalf("unexpected document: %s", stdout)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	set, err := cues.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	// Paths are relative to -root, so they name fx/ under it.
	if p := set.Cues[0].Particles.File; p != "fx/particles/cue.hit.particles.yaml" {
		t.Errorf("cue.hit particles.file %q", p)
	}
	for _, c := range set.Cues {
		if _, err := os.Stat(filepath.Join(dir, "game", filepath.FromSlash(c.Sound.File))); err != nil {
			t.Errorf("%s: %v", c.Tag, err)
		}
	}
	f, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := png.Decode(f); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = clitest1.RunCapture(t, "cues", "-preset", "action", "-o", out, "-root", filepath.Join(dir, "game"))
	if again, _ := os.ReadFile(out); code != clicore.ExitOK || string(again) != string(data) {
		t.Errorf("a second run (%d) wrote other bytes", code)
	}
	for _, want := range []string{"cues: preset action: 6 cues", "cue.hit: particles fx/particles/cue.hit.particles.yaml (sparks), sound fx/sounds/cue.hit.wav (hit), shake 2 over 120ms", "flash #ffffff 80ms at 2 a second: pass, animation hurt", "cue file -> " + out} {
		if !strings.Contains(stdout, want) {
			t.Errorf("text report lacks %q:\n%s", want, stdout)
		}
	}
}

// TestCuesManifestFailures reports a missing source and a strobing flash as errors and writes nothing, and a tag the game fires with no cue as a warning.
func TestCuesManifestFailures(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "game.cuekit.yaml")
	body := "version: 1\nevents: [cue.hit, cue.parry]\ncues:\n  - tag: cue.hit\n    particles: {file: fx/missing.json}\n    flash: {preset: hit-flash, rate: 8}\n"
	if err := os.WriteFile(manifest, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "cues", manifest, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc cmdcu.CuesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	var got []string
	for _, d := range doc.Diagnostics {
		got = append(got, d.Severity+" "+d.Code)
		if d.File != manifest {
			t.Errorf("%s names file %q", d.Code, d.File)
		}
	}
	slices.Sort(got)
	if want := []string{diag.Error + " " + diag.CodeCueFlashHazard, diag.Error + " " + diag.CodeCueMissingSource, diag.Warning + " " + diag.CodeCueUnmappedTag}; !slices.Equal(got, want) {
		t.Errorf("diagnostics %q, want %q", got, want)
	}
	if doc.OK || doc.Output != "" {
		t.Errorf("document %s", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "game.cues.yaml")); !os.IsNotExist(err) {
		t.Errorf("a failing run wrote the cue file: %v", err)
	}
}

// TestCuesUsage refuses calls that cannot write a cue file the game resolves.
func TestCuesUsage(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "a.cuekit.yaml")
	if err := os.WriteFile(manifest, []byte("version: 1\npreset: action\nparticles: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"cues"},
		{"cues", "-preset", "rpg"},
		{"cues", manifest},
		{"cues", manifest, "-preset", "action"},
		{"cues", "-preset", "action", "-o", filepath.Join(dir, "out", "a.cues.yaml"), "-root", filepath.Join(dir, "elsewhere")},
		{"cues", "-preset", "action", "-o", filepath.Join(dir, "a.json")},
		{"cues", "-preset", "action", "-max-shake", "0"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d\n%s", args, code, clicore.ExitUsage, stderr)
		}
	}
}
