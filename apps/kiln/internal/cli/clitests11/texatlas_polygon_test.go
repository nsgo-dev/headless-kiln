package clitests11

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// writePolygonFixture writes diagonal blades and rings, which leave most of their rectangles empty.
func writePolygonFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, size int, inside func(x, y float64) bool) {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		for y := range size {
			for x := range size {
				if inside(float64(x)+0.5, float64(y)+0.5) {
					img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 4), G: uint8(y * 3), B: 120, A: 255})
				}
			}
		}
		if err := mediaexr.WritePNG(filepath.Join(dir, name+".png"), img); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 4 {
		size := 60 + 6*i
		flip := i%2 == 1
		write(fmt.Sprintf("blade_%d", i), size, func(x, y float64) bool {
			if flip {
				x = float64(size) - x
			}
			return math.Abs(x-y) <= 6 && x+y > 6 && x+y < 2*float64(size)-6
		})
	}
	for i, r := range []float64{18, 24} {
		size := int(2*r) + 2
		write(fmt.Sprintf("ring_%d", i), size, func(x, y float64) bool {
			d := math.Hypot(x-float64(size)/2, y-float64(size)/2)
			return d <= r && d >= r*0.6
		})
	}
	return dir
}

func TestTexAtlasPolygonEndToEnd(t *testing.T) {
	in := writePolygonFixture(t)
	out, doc := runTexAtlas(t, in, "-atlas-format", "phaser", "-polygon", "-pow2=false")
	if doc.Packing != mediasprite.SpritePackingPolygon || doc.PolygonArea != doc.Width*doc.Height || doc.PolygonArea >= doc.RectArea || doc.Count != 6 {
		t.Fatalf("packing %q: %dx%d, polygon %d px, rectangles %d px, %d sprites", doc.Packing, doc.Width, doc.Height, doc.PolygonArea, doc.RectArea, doc.Count)
	}
	t.Logf("polygon %d px against rectangles %d px", doc.PolygonArea, doc.RectArea)
	pngBytes, err := os.ReadFile(filepath.Join(out, "hud.png"))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := os.ReadFile(filepath.Join(out, "hud.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"vertices"`, `"verticesUV"`, `"triangles"`} {
		if !bytes.Contains(meta, []byte(key)) {
			t.Fatalf("phaser metadata has no %s:\n%s", key, meta)
		}
	}
	atlas := clitest3.LoadAtlas(t, pngBytes, meta)
	if len(atlas.Frames) != 6 || atlas.PageWidth != doc.Width {
		t.Fatalf("sprite.LoadAtlas read %d frames on a %d-wide page", len(atlas.Frames), atlas.PageWidth)
	}
	for _, e := range doc.Sprites {
		f := atlas.Frames[e.Name]
		if int(f.X) != e.Frame.X || int(f.Y) != e.Frame.Y || int(f.Width) != e.SourceSize.W {
			t.Fatalf("%s: loader frame %+v, texatlas %+v", e.Name, f, e)
		}
		// sprite.LoadAtlas reads the mesh, so NSGo Game draws only its triangles and never the neighbours packed into the frame's rectangle.
		if f.Mesh == nil || len(f.Mesh.Triangles) == 0 || len(f.Mesh.Vertices) != len(f.Mesh.UV) {
			t.Fatalf("%s: sprite.LoadAtlas read no mesh: %+v", e.Name, f.Mesh)
		}
	}

	// The same inputs write the same bytes.
	again, _ := runTexAtlas(t, in, "-atlas-format", "phaser", "-polygon", "-pow2=false")
	for _, f := range []string{"hud.png", "hud.json"} {
		if texatlasFileHash(t, filepath.Join(out, f)) != texatlasFileHash(t, filepath.Join(again, f)) {
			t.Fatalf("%s differs between runs", f)
		}
	}

	for format, want := range map[string]string{"cocos2d": "<key>verticesUV</key>", "unity": `"triangles"`, "json": `"packing": "polygon"`} {
		out, _ := runTexAtlas(t, in, "-atlas-format", format, "-polygon", "-rotate="+fmt.Sprint(format != "unity"), "-pow2=false")
		ext := ".json"
		if format == "cocos2d" {
			ext = ".plist"
		}
		data, err := os.ReadFile(filepath.Join(out, "hud"+ext))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Fatalf("%s metadata lacks %s", format, want)
		}
	}

	code, stdout, _ := runTexAtlasText(t, in, "-atlas-format", "json", "-polygon", "-pow2=false")
	if code != clicore.ExitOK || !strings.Contains(stdout, "polygon packing:") {
		t.Fatalf("text report (exit %d):\n%s", code, stdout)
	}
	for _, args := range [][]string{
		{"-atlas-format", "godot", "-polygon"},
		{"-atlas-format", "starling", "-polygon"},
		{"-polygon", "-polygon-verts", "3"},
		{"-polygon", "-threshold", "1"},
		{"-polygon", "-dilate", "-1px"},
	} {
		if code, _, _ := runTexAtlasText(t, in, args...); code != clicore.ExitUsage {
			t.Fatalf("%v exited %d, want a usage error", args, code)
		}
	}
}

func runTexAtlasText(t *testing.T, in string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	full := append([]string{"texatlas", "-out-dir", t.TempDir(), "-name", "hud"}, args...)
	code := cliassetgraph.Run(append(full, in), strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}
