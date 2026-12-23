package cmdsp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// writeGreenScreen writes n frames of a square on a green screen that bobs with a period of 6 frames, as frame-<i>.png in a new directory, adding a one-pixel spill fringe when fringe is set.
func writeGreenScreen(t *testing.T, n int, fringe bool) string {
	t.Helper()
	dir := t.TempDir()
	bob := []int{0, 1, 2, 3, 2, 1}
	for i := range n {
		img := image.NewNRGBA(image.Rect(0, 0, 32, 24))
		for p := 0; p < len(img.Pix); p += 4 {
			copy(img.Pix[p:], []uint8{0, 255, 0, 255})
		}
		top := 6 + bob[i%6]
		w := 8 + i%6
		if fringe {
			for y := top - 1; y < 21; y++ {
				for x := 11; x < 13+w; x++ {
					img.SetNRGBA(x, y, color.NRGBA{40, 220, 40, 255})
				}
			}
		}
		for y := top; y < 20; y++ {
			for x := 12; x < 12+w; x++ {
				img.SetNRGBA(x, y, color.NRGBA{220, 80, 40, 255})
			}
		}
		if err := mediaexr.WritePNG(filepath.Join(dir, fmt.Sprintf("frame-%d.png", i)), img); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runSpriteframes(t *testing.T, want int, args ...string) spriteframesResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	if code := Run(append([]string{"spriteframes", "-json"}, args...), bytes.NewReader(nil), &out, &errBuf); code != want {
		t.Fatalf("spriteframes %v exited %d, want %d: %s %s", args, code, want, errBuf.String(), out.String())
	}
	var doc spriteframesResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	return doc
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code)
	}
	return out
}

func TestSpriteframesEndToEnd(t *testing.T) {
	src := writeGreenScreen(t, 14, false)
	out := t.TempDir()
	gif, ase := filepath.Join(out, "preview.gif"), filepath.Join(out, "walk.aseprite")
	doc := runSpriteframes(t, ExitOK, src, "-o", out, "-name", "walk", "-max-loop", "8", "-fps", "10", "-height", "12", "-gif", gif, "-aseprite", ase)
	if !doc.OK || doc.Command != "spriteframes" || len(doc.Diagnostics) != 0 {
		t.Fatalf("doc %+v", doc.Result)
	}
	if doc.FramesIn != 14 || doc.FramesOut != 6 || doc.Loop.Start != 0 || doc.Loop.End != 6 || doc.Key.Color != "#00ff00" || doc.Size[1] != 12 || doc.DurationMs != 600 {
		t.Fatalf("report %+v", doc.Report)
	}
	if len(doc.Frames) != 6 || doc.Frames[0].Name != "walk_000" || doc.Frames[5].DurationMs != 100 || doc.Atlas == nil || !doc.Atlas.Timed {
		t.Fatalf("frames %+v atlas %+v", doc.Frames, doc.Atlas)
	}
	for _, p := range []string{doc.Atlas.Image, doc.Atlas.MetaFile, gif, ase} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(ase)
	f, err := aseprite.Decode(data)
	if err != nil || len(f.Frames) != 6 || f.Tags[0].Name != "walk" {
		t.Fatalf("aseprite %v %+v", err, f)
	}
	// The same inputs and flags write the same bytes.
	again := t.TempDir()
	runSpriteframes(t, ExitOK, src, "-o", again, "-name", "walk", "-max-loop", "8", "-fps", "10", "-height", "12")
	for _, name := range []string{"walk.png", "walk.json"} {
		a, _ := os.ReadFile(filepath.Join(out, name))
		b, _ := os.ReadFile(filepath.Join(again, name))
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", name)
		}
	}
}

func TestSpriteframesWarnings(t *testing.T) {
	src := writeGreenScreen(t, 10, true)
	doc := runSpriteframes(t, ExitOK, src, "-o", t.TempDir(), "-despill", "0", "-loop", "0:10", "-anchor", "none")
	got := codes(doc.Diagnostics)
	for _, c := range []string{diag.CodeSpriteframesKeyResidue, diag.CodeSpriteframesLoopSeam} {
		if !slices.Contains(got, c) {
			t.Errorf("missing %s in %v", c, got)
		}
	}
	for _, d := range doc.Diagnostics {
		if d.Severity != diag.Warning || d.File == "" || len(d.Frames) == 0 || d.Fix == "" {
			t.Errorf("diagnostic %+v", d)
		}
	}
	var text bytes.Buffer
	if code := Run([]string{"spriteframes", src, "-o", t.TempDir(), "-despill", "0", "-loop", "none", "-report", "junit"}, bytes.NewReader(nil), &text, &bytes.Buffer{}); code != ExitOK || !strings.Contains(text.String(), "spriteframes-key-residue") {
		t.Fatalf("junit exit %d:\n%s", code, text.String())
	}
}

func TestSpriteframesUsage(t *testing.T) {
	src := writeGreenScreen(t, 4, false)
	for _, args := range [][]string{
		{src},
		{src, "-o", "x", "-key", "teal"},
		{src, "-o", "x", "-loop", "3"},
		{src, "-o", "x", "-anchor", "left"},
		{src, "-o", "x", "-height", "8", "-scale", "2"},
		{src, "-o", "x", "-atlas-format", "gif"},
		{src, "-o", "x", "-gif", "a.png"},
		{src, "-o", "x", "-name", "a/b"},
	} {
		var out bytes.Buffer
		if code := Run(append([]string{"spriteframes"}, args...), bytes.NewReader(nil), &out, &out); code != ExitUsage {
			t.Errorf("%v exited %d: %s", args, code, out.String())
		}
	}
}
