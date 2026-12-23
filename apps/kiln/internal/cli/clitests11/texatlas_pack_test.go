package clitests11

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// writeTexAtlasFixture writes a fixed set of sprites with gradients, trims and mixed aspect ratios that exercises trim, extrude and packing order.
func writeTexAtlasFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for i, s := range []struct {
		name                     string
		w, h, l, top, innerW, iH int
	}{
		{"bar_h", 72, 20, 2, 3, 64, 12},
		{"bar_v", 20, 72, 4, 2, 10, 66},
		{"coin", 24, 24, 0, 0, 24, 24},
		{"gem", 30, 26, 5, 4, 18, 17},
		{"plank", 90, 14, 1, 1, 86, 10},
		{"pole", 12, 80, 2, 3, 6, 70},
	} {
		img := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
		for y := s.top; y < s.top+s.iH; y++ {
			for x := s.l; x < s.l+s.innerW; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 5), B: uint8(40 * i), A: uint8(155 + (x+y)%100)})
			}
		}
		if err := mediaexr.WritePNG(filepath.Join(dir, s.name+".png"), img); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func texatlasFileHash(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// TestTexAtlasDefaultOutputsUnchanged holds the files and report texatlas writes without -rotate, -multipack, -alias or -scales to the bytes it wrote before those flags existed.
func TestTexAtlasDefaultOutputsUnchanged(t *testing.T) {
	in := writeTexAtlasFixture(t)
	// Hashes of the PNG, the metadata file and the -json report (output directory replaced) recorded before -rotate, -multipack, -alias and -scales existed.
	want := map[string]string{
		"json":   "e65cbb695ed1f108 e90d939327dcd521 46db84cddd4afc4d",
		"phaser": "e65cbb695ed1f108 6abc1c34f20faf66 f2201a7298e3669a",
		"godot":  "e65cbb695ed1f108 3779b951823250f5 5f528158defb5079",
		"unity":  "e65cbb695ed1f108 049d34534cdcaaf8 b002a78738044312",
		"tight":  "7b7a0c2341a88bfe a05b9887d519696f e26d22e52eb25b2f",
	}
	for _, tc := range []struct {
		key  string
		args []string
		ext  string
	}{
		{"json", []string{"-atlas-format", "json"}, ".json"},
		{"phaser", []string{"-atlas-format", "phaser"}, ".json"},
		{"godot", []string{"-atlas-format", "godot"}, ".tres"},
		{"unity", []string{"-atlas-format", "unity"}, ".json"},
		{"tight", []string{"-pow2=false", "-trim=false", "-pad", "0", "-extrude", "3"}, ".json"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			out := t.TempDir()
			var stdout, stderr bytes.Buffer
			args := append([]string{"texatlas", "-out-dir", out, "-name", "hud", "-json"}, tc.args...)
			if code := cliassetgraph.Run(append(args, in), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
			}
			// The report is JSON, so on Windows the output directory appears with its backslashes escaped and joined to file names by an escaped backslash; the recorded hashes use the slash form.
			escaped, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			report := strings.ReplaceAll(stdout.String(), strings.Trim(string(escaped), `"`), "OUT")
			report = strings.ReplaceAll(report, `OUT\\`, "OUT/")
			sum := sha256.Sum256([]byte(report))
			got := texatlasFileHash(t, filepath.Join(out, "hud.png")) + " " + texatlasFileHash(t, filepath.Join(out, "hud"+tc.ext)) + " " + hex.EncodeToString(sum[:8])
			if w := want[tc.key]; got != w {
				t.Errorf("%s outputs = %q, want %q", tc.key, got, w)
			}
		})
	}
}

func runTexAtlas(t *testing.T, in string, args ...string) (string, clitintmask.TexatlasResult) {
	t.Helper()
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	full := append([]string{"texatlas", "-out-dir", out, "-name", "hud", "-json"}, args...)
	if code := cliassetgraph.Run(append(full, in), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("texatlas %v exited %d: %s %s", args, code, stderr.String(), stdout.String())
	}
	var doc clitintmask.TexatlasResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	return out, doc
}

func TestTexAtlasMultipackWritesPagesPerFormat(t *testing.T) {
	// Two 48x48 sprites cannot share a 64x64 page.
	in := t.TempDir()
	clitest3.WriteTestSpritePNG(t, filepath.Join(in, "a.png"), 48, 48, 0, 0, 48, 48, color.NRGBA{R: 255, A: 255})
	clitest3.WriteTestSpritePNG(t, filepath.Join(in, "b_1.png"), 48, 48, 0, 0, 48, 48, color.NRGBA{G: 255, A: 255})
	for _, tc := range []struct {
		format string
		files  []string
	}{
		{"json", []string{"hud-0.json", "hud-0.png", "hud-1.json", "hud-1.png"}},
		{"starling", []string{"hud-0.png", "hud-0.xml", "hud-1.png", "hud-1.xml"}},
		{"libgdx", []string{"hud-0.png", "hud-1.png", "hud.atlas"}},
		{"godot", []string{"hud-0.png", "hud-1.png", "hud.tres"}},
	} {
		t.Run(tc.format, func(t *testing.T) {
			out, doc := runTexAtlas(t, in, "-atlas-format", tc.format, "-multipack", "-max-size", "64", "-pad", "0", "-extrude", "0")
			var names []string
			entries, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if !slices.Equal(names, tc.files) {
				t.Fatalf("wrote %v, want %v", names, tc.files)
			}
			total := 0
			for _, p := range doc.Pages {
				total += p.Count
			}
			if len(doc.Pages) != 2 || total != 2 || doc.Count != 2 {
				t.Fatalf("pages %d holding %d sprites, count %d", len(doc.Pages), total, doc.Count)
			}
			if tc.format == "json" {
				for _, p := range doc.Pages {
					data, err := os.ReadFile(p.MetaFile)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := mediasprite.SpriteFrameRects(data, p.Width, p.Height); err != nil {
						t.Fatalf("page %d is not readable: %v", p.Page, err)
					}
				}
			}
			if tc.format == "libgdx" {
				data, err := os.ReadFile(filepath.Join(out, "hud.atlas"))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(string(data), "hud-0.png\n") || !strings.Contains(string(data), "\n\nhud-1.png\n") {
					t.Fatalf("atlas does not list both pages:\n%s", data)
				}
			}
		})
	}
}

func TestTexAtlasScalesKeepRectsConsistent(t *testing.T) {
	in := writeTexAtlasFixture(t)
	out, doc := runTexAtlas(t, in, "-atlas-format", "phaser", "-scales", "1,0.5")
	for _, f := range []string{"hud.png", "hud.json", "hud@0.5x.png", "hud@0.5x.json"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Fatal(err)
		}
	}
	if len(doc.Pages) != 2 || doc.Pages[0].Scale != 1 || doc.Pages[1].Scale != 0.5 {
		t.Fatalf("pages %+v", doc.Pages)
	}
	full := map[string]mediasprite.SpriteAtlasEntry{}
	for _, e := range doc.Pages[0].Sprites {
		full[e.Name] = e
	}
	near := func(got int, want float64) bool { return math.Abs(float64(got)-want) <= 1 }
	for _, e := range doc.Pages[1].Sprites {
		f := full[e.Name]
		if e.SourceSize.W != int(math.Round(float64(f.SourceSize.W)*0.5)) || e.SourceSize.H != int(math.Round(float64(f.SourceSize.H)*0.5)) {
			t.Fatalf("%s source %v at 0.5x, want half of %v", e.Name, e.SourceSize, f.SourceSize)
		}
		ss, fs := e.SpriteSourceSize, f.SpriteSourceSize
		if !near(ss.X, float64(fs.X)*0.5) || !near(ss.Y, float64(fs.Y)*0.5) || !near(ss.X+ss.W, float64(fs.X+fs.W)*0.5) || !near(ss.Y+ss.H, float64(fs.Y+fs.H)*0.5) {
			t.Fatalf("%s trim %v at 0.5x, want about half of %v", e.Name, ss, fs)
		}
		if e.Frame.W != ss.W || e.Frame.H != ss.H || ss.X+ss.W > e.SourceSize.W || ss.Y+ss.H > e.SourceSize.H {
			t.Fatalf("%s frame %v outside its trim %v in %v", e.Name, e.Frame, ss, e.SourceSize)
		}
	}
	meta, err := os.ReadFile(filepath.Join(out, "hud@0.5x.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), `"scale": "0.5"`) {
		t.Fatalf("phaser meta does not record the scale:\n%s", meta)
	}
}

func TestTexAtlasRotateAndAliasThroughReaders(t *testing.T) {
	in := writeTexAtlasFixture(t)
	src, err := os.ReadFile(filepath.Join(in, "bar_h.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in, "bar_h_copy.png"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	out, doc := runTexAtlas(t, in, "-atlas-format", "phaser", "-rotate", "-alias", "-pow2=false")
	if doc.Rotated == 0 || doc.Aliases != 1 || doc.Count != 7 {
		t.Fatalf("rotated %d aliases %d count %d", doc.Rotated, doc.Aliases, doc.Count)
	}
	sheet, meta := filepath.Join(out, "hud.png"), filepath.Join(out, "hud.json")

	data, err := os.ReadFile(meta)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := mediasprite.SpriteAtlasFrames(data, doc.Width, doc.Height)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 6 || !slices.ContainsFunc(frames, func(f mediasprite.SpriteAtlasFrame) bool { return f.Rotated }) {
		t.Fatalf("read %d frames, rotated among them: %+v", len(frames), frames)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "texspritelight", "-in", sheet, "-atlas", meta, "-out-dir", filepath.Join(out, "lit")); code == clicore.ExitOK || !strings.Contains(stdout+stderr, "rotated") {
		t.Fatalf("texspritelight lit a rotated sheet: %d %s %s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "spritephysics", "-in", sheet, "-atlas", meta, "-o", filepath.Join(out, "phys.json")); code != clicore.ExitUsage || !strings.Contains(stdout+stderr, "rotated") {
		t.Fatalf("spritephysics traced a rotated sheet: %d %s %s", code, stdout, stderr)
	}

	for _, format := range []string{"godot", "unity"} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"texatlas", "-out-dir", t.TempDir(), "-atlas-format", format, "-rotate", in}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("-rotate with %s exited %d", format, code)
		}
	}
}
