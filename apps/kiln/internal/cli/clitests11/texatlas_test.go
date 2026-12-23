package clitests11

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

func TestTexAtlasDirectoryAndFormats(t *testing.T) {
	inDir := t.TempDir()
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "sword.png"), 64, 64, 10, 8, 24, 40, color.NRGBA{R: 200, G: 210, B: 230, A: 255})
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "shield.png"), 64, 64, 8, 8, 36, 36, color.NRGBA{R: 160, G: 120, B: 60, A: 255})
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "potion.png"), 48, 48, 6, 4, 20, 32, color.NRGBA{R: 220, G: 30, B: 60, A: 255})

	for _, tc := range []struct {
		format  string
		wantExt string
	}{
		{"json", ".json"},
		{"phaser", ".json"},
		{"godot", ".tres"},
		{"unity", ".json"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			outDir := t.TempDir()
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run([]string{
				"texatlas",
				"-out-dir", outDir,
				"-name", "hud",
				"-atlas-format", tc.format,
				"-json",
				inDir,
			}, strings.NewReader(""), &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("kiln texatlas -atlas-format %s exited %d: stderr=%s stdout=%s", tc.format, code, stderr.String(), stdout.String())
			}

			var doc clitintmask.TexatlasResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "texatlas" || doc.Count != 3 || doc.Format != tc.format {
				t.Fatalf("unexpected JSON result: %+v", doc)
			}
			wantImg := filepath.Join(outDir, "hud.png")
			wantMeta := filepath.Join(outDir, "hud"+tc.wantExt)
			if doc.Image != wantImg || doc.MetaFile != wantMeta {
				t.Fatalf("got image=%q meta=%q, want %q and %q", doc.Image, doc.MetaFile, wantImg, wantMeta)
			}
			if _, err := os.Stat(wantImg); err != nil {
				t.Fatalf("missing output PNG %s: %v", wantImg, err)
			}
			if _, err := os.Stat(wantMeta); err != nil {
				t.Fatalf("missing output metadata %s: %v", wantMeta, err)
			}
		})
	}
}

func TestTexAtlasMultiplePositionalPNGsAndTightMode(t *testing.T) {
	inDir := t.TempDir()
	p1 := filepath.Join(inDir, "spark_01.png")
	p2 := filepath.Join(inDir, "spark_02.png")
	clitest3.WriteTestSpritePNG(t, p1, 30, 30, 0, 0, 30, 30, color.NRGBA{R: 255, G: 200, B: 40, A: 255})
	clitest3.WriteTestSpritePNG(t, p2, 30, 30, 0, 0, 30, 30, color.NRGBA{R: 255, G: 120, B: 20, A: 255})

	outDir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"texatlas",
		"-out-dir", outDir,
		"-pow2=false",
		"-trim=false",
		"-pad", "2",
		"-extrude", "1",
		p1, p2,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln texatlas exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "packed 2 sprites into") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "atlas.png")); err != nil {
		t.Fatalf("missing atlas.png: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "atlas.json")); err != nil {
		t.Fatalf("missing atlas.json: %v", err)
	}
}

func TestTexAtlasErrorsAndJSONFailureEnvelope(t *testing.T) {
	inDir := t.TempDir()
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "big1.png"), 48, 48, 0, 0, 48, 48, color.NRGBA{R: 255, A: 255})
	clitest3.WriteTestSpritePNG(t, filepath.Join(inDir, "big2.png"), 48, 48, 0, 0, 48, 48, color.NRGBA{G: 255, A: 255})

	// Overflow with -json must emit a single valid JSON document with ok=false.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"texatlas",
		"-out-dir", t.TempDir(),
		"-max-size", "64",
		"-json",
		inDir,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed on overflow, got %d", code)
	}
	var failDoc clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected valid failure JSON on stdout, got %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "texatlas" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}

	// Missing -out-dir -> ExitUsage
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"texatlas", inDir}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage when -out-dir is missing, got %d", code)
	}

	// Invalid -format -> ExitUsage
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"texatlas", "-out-dir", t.TempDir(), "-atlas-format", "bogus", inDir}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for invalid -format, got %d", code)
	}
}

// TestTexAtlasNSGoLoadsInNSGoGame packs a trimmed sprite, an alias of it trimmed elsewhere and an untrimmed one with -format nsgo, loads the JSON with NSGo Game's sprite.LoadAtlas and checks every frame's rectangle, trim offset, untrimmed size and centre pivot, and that the rectangle holds the sprite's pixels in the packed image.
func TestTexAtlasNSGoLoadsInNSGoGame(t *testing.T) {
	in := t.TempDir()
	red := color.NRGBA{R: 220, G: 30, B: 60, A: 255}
	clitest3.WriteTestSpritePNG(t, filepath.Join(in, "sword.png"), 40, 48, 10, 8, 12, 30, red)
	clitest3.WriteTestSpritePNG(t, filepath.Join(in, "sword_low.png"), 40, 48, 4, 16, 12, 30, red)
	clitest3.WriteTestSpritePNG(t, filepath.Join(in, "coin.png"), 16, 16, 0, 0, 16, 16, color.NRGBA{R: 240, G: 200, B: 40, A: 255})

	out, doc := runTexAtlas(t, in, "-atlas-format", "nsgo", "-alias")
	if doc.Format != "nsgo" || doc.MetaFile != filepath.Join(out, "hud.json") || doc.Aliases != 1 {
		t.Fatalf("report format %q meta %q aliases %d", doc.Format, doc.MetaFile, doc.Aliases)
	}
	sheetPNG, err := os.ReadFile(doc.Image)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(doc.MetaFile)
	if err != nil {
		t.Fatal(err)
	}
	a := clitest3.LoadAtlas(t, sheetPNG, data)
	if len(a.Frames) != 3 || a.PageWidth != doc.Width || a.PageHeight != doc.Height {
		t.Fatalf("%d frames, page %dx%d; want 3, %dx%d", len(a.Frames), a.PageWidth, a.PageHeight, doc.Width, doc.Height)
	}
	sheet := clitest3.ReadTestNRGBA(t, doc.Image)
	for _, e := range doc.Sprites {
		f, ok := a.Frames[e.Name]
		if !ok {
			t.Fatalf("sprite.LoadAtlas has no frame %q", e.Name)
		}
		if f.X != float32(e.Frame.X) || f.Y != float32(e.Frame.Y) || f.W != float32(e.Frame.W) || f.H != float32(e.Frame.H) {
			t.Errorf("%s: rect %v, want %+v", e.Name, f.Rect(), e.Frame)
		}
		if f.OffsetX != float32(e.SpriteSourceSize.X) || f.OffsetY != float32(e.SpriteSourceSize.Y) || f.Width != float32(e.SourceSize.W) || f.Height != float32(e.SourceSize.H) {
			t.Errorf("%s: offset %v size %v, want %+v in %+v", e.Name, f.Offset(), f.Size(), e.SpriteSourceSize, e.SourceSize)
		}
		if f.PivotX != f.Width/2 || f.PivotY != f.Height/2 {
			t.Errorf("%s: pivot %g,%g, want the centre of %gx%g", e.Name, f.PivotX, f.PivotY, f.Width, f.Height)
		}
		src := clitest3.ReadTestNRGBA(t, filepath.Join(in, e.Name+".png"))
		for y := 0; y < int(f.H); y++ {
			for x := 0; x < int(f.W); x++ {
				got := sheet.NRGBAAt(int(f.X)+x, int(f.Y)+y)
				want := src.NRGBAAt(int(f.OffsetX)+x, int(f.OffsetY)+y)
				if got != want {
					t.Fatalf("%s: sheet pixel %d,%d is %v, source %v", e.Name, x, y, got, want)
				}
			}
		}
	}
	if s, c := a.Frames["sword"], a.Frames["coin"]; s.W != 12 || s.H != 30 || s.Width != 40 || s.OffsetX != 10 || c.Width != 16 || c.OffsetX != 0 {
		t.Errorf("sword %+v coin %+v: want sword trimmed to 12x30 at 10,8 of 40x48 and coin untrimmed", s, c)
	}
	if s, l := a.Frames["sword"], a.Frames["sword_low"]; s.Rect() != l.Rect() || l.OffsetX != 4 || l.OffsetY != 16 {
		t.Errorf("alias sword_low %+v does not share sword's rectangle %v with its own offset", l, s.Rect())
	}

	// A half-scale variant measures its frames in the 1x points, as sprite.LoadAtlas divides by meta.scale.
	_, scaled := runTexAtlas(t, in, "-atlas-format", "nsgo", "-scales", "1,0.5")
	for _, p := range scaled.Pages {
		pngData, err := os.ReadFile(p.Image)
		if err != nil {
			t.Fatal(err)
		}
		meta, err := os.ReadFile(p.MetaFile)
		if err != nil {
			t.Fatal(err)
		}
		if c := clitest3.LoadAtlas(t, pngData, meta).Frames["coin"]; c.Width != 16 || c.Height != 16 {
			t.Errorf("scale %g: coin is %gx%g points, want 16x16", p.Scale, c.Width, c.Height)
		}
	}

	// -multipack writes each page as an atlas of its own, which sprite.LoadAtlas loads.
	_, paged := runTexAtlas(t, in, "-atlas-format", "nsgo", "-multipack", "-max-size", "32")
	names := map[string]bool{}
	for _, p := range paged.Pages {
		pngData, err := os.ReadFile(p.Image)
		if err != nil {
			t.Fatal(err)
		}
		meta, err := os.ReadFile(p.MetaFile)
		if err != nil {
			t.Fatal(err)
		}
		for name := range clitest3.LoadAtlas(t, pngData, meta).Frames {
			names[name] = true
		}
	}
	if len(paged.Pages) < 2 || len(names) != 3 {
		t.Errorf("multipack: %d pages holding %d frames, want at least 2 pages and all 3", len(paged.Pages), len(names))
	}

	for _, flag := range []string{"-rotate", "-polygon"} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"texatlas", "-out-dir", t.TempDir(), "-atlas-format", "nsgo", flag, in}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), flag+":") || !strings.Contains(stderr.String(), `"nsgo"`) {
			t.Errorf("-format nsgo %s: exit %d, stderr %q; want a usage error naming the format", flag, code, stderr.String())
		}
	}
}
