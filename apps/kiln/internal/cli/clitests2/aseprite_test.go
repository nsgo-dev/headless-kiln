package clitests2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/aseprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

const asepriteFixture = "../formats/aseprite/testdata/rgba.aseprite"

// TestAsepriteImport imports the specification-built fixture and reads the atlas back as its consumers do: NSGo Game's sprite.LoadAtlas finds the ping-pong tag with the frames' durations, the 9-slice's insets and the slice pivot as a point; texspritelight -atlas and spritephysics -atlas take its frames; a second run writes the same bytes.
func TestAsepriteImport(t *testing.T) {
	dir := t.TempDir()
	atlasPath := filepath.Join(dir, "out", "hero.json")
	code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", atlasPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.AsepriteImportResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	sheetPath := filepath.Join(dir, "out", "hero.png")
	if doc.Sheet != sheetPath || doc.Frames != 2 || doc.Mode != "rgba" || !reflect.DeepEqual(doc.Layers, []string{"bg", "top"}) || !reflect.DeepEqual(doc.Tags, []string{"walk"}) || !reflect.DeepEqual(doc.Slices, []string{"hit"}) {
		t.Fatalf("result %+v", doc)
	}
	data, err := os.ReadFile(atlasPath)
	if err != nil {
		t.Fatal(err)
	}
	png, err := os.ReadFile(sheetPath)
	if err != nil {
		t.Fatal(err)
	}
	at := clitest3.LoadAtlas(t, png, data)
	an, ok := at.Animations["walk"]
	if !ok || an.Loop || len(an.Frames) < 2 {
		t.Fatalf("walk animation %+v", an)
	}
	if an.Frames[0].Duration != 100*time.Millisecond || an.Frames[1].Duration != 150*time.Millisecond {
		t.Errorf("durations %v, %v", an.Frames[0].Duration, an.Frames[1].Duration)
	}
	if in, ok := at.Slices["hit"]; !ok || in.Left != 1 || in.Top != 1 || in.Right != 1 || in.Bottom != 1 {
		t.Errorf("9-slice insets %+v", at.Slices)
	}
	if p := at.Frames["rgba_0001"].Points["hit"]; p.X != 2 || p.Y != 3 {
		t.Errorf("slice pivot point %+v", at.Frames["rgba_0001"].Points)
	}
	if rects, err := mediasprite.SpriteFrameRects(data, at.PageWidth, at.PageHeight); err != nil || len(rects) != 2 {
		t.Errorf("SpriteFrameRects %v (%v)", rects, err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "texspritelight", "-in", sheetPath, "-atlas", atlasPath, "-out-dir", filepath.Join(dir, "lit")); code != clicore.ExitOK {
		t.Fatalf("texspritelight -atlas: exit %d: %s %s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "spritephysics", "-in", sheetPath, "-atlas", atlasPath, "-o", filepath.Join(dir, "shapes.json")); code != clicore.ExitOK {
		t.Fatalf("spritephysics -atlas: exit %d: %s %s", code, stdout, stderr)
	}

	again := filepath.Join(dir, "again", "hero.json")
	if code, _, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", again); code != clicore.ExitOK {
		t.Fatalf("second run: exit %d: %s", code, stderr)
	}
	data2, _ := os.ReadFile(again)
	png2, _ := os.ReadFile(filepath.Join(dir, "again", "hero.png"))
	if !bytes.Equal(data, data2) || !bytes.Equal(png, png2) {
		t.Fatal("a second run wrote different bytes")
	}
}

// TestAsepriteExport writes imported atlases, in both formats and with split layers, back as .aseprite files that draw what the original drew, and a kiln sprite-style atlas of whole cells as one.
func TestAsepriteExport(t *testing.T) {
	dir := t.TempDir()
	orig, err := os.ReadFile(asepriteFixture)
	if err != nil {
		t.Fatal(err)
	}
	src, err := aseprite.Decode(orig)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"texturepacker", "kiln"} {
		atlasPath := filepath.Join(dir, format, "hero.json")
		if code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", atlasPath, "-atlas-format", format, "-pot"); code != clicore.ExitOK {
			t.Fatalf("%s import: exit %d: %s %s", format, code, stdout, stderr)
		}
		code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "export", atlasPath, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s export: exit %d: %s %s", format, code, stdout, stderr)
		}
		var doc clidraw.AsepriteExportResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, format, "hero.aseprite")
		if doc.Output != out || doc.Frames != 2 || doc.Width != 4 || doc.Height != 3 || !reflect.DeepEqual(doc.Tags, []string{"walk"}) || !reflect.DeepEqual(doc.Slices, []string{"hit"}) {
			t.Fatalf("%s result %+v", format, doc)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		back, err := aseprite.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		for i := range src.Frames {
			want, _ := src.Render(i, nil)
			got, err := back.Render(i, nil)
			if err != nil || !bytes.Equal(got.Pix, want.Pix) || back.Frames[i].Duration != src.Frames[i].Duration {
				t.Errorf("%s frame %d: %v %v (%d ms), want %v (%d ms)", format, i, err, got.Pix, back.Frames[i].Duration, want.Pix, src.Frames[i].Duration)
			}
		}
		if back.Tags[0].Dir != aseprite.PingPong || back.Tags[0].Repeat != 2 {
			t.Errorf("%s tag %+v", format, back.Tags[0])
		}
	}

	split := filepath.Join(dir, "split", "hero.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "import", asepriteFixture, "-o", split, "-split-layers", "-layers", "all", "-trim=false"); code != clicore.ExitOK {
		t.Fatalf("split import: exit %d: %s %s", code, stdout, stderr)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "aseprite", "export", split, "-o", filepath.Join(dir, "split.aseprite")); code != clicore.ExitOK {
		t.Fatalf("split export: exit %d: %s %s", code, stdout, stderr)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "split.aseprite"))
	if back, err := aseprite.Decode(data); err != nil || len(back.Frames) != 6 || len(back.Tags) != 3 || back.Tags[2].Name != "walk_hidden" {
		t.Fatalf("split file: %v %+v", err, back)
	}
}

func TestAsepriteErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.aseprite")
	if err := os.WriteFile(bad, []byte("not an aseprite file at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	usage := [][]string{
		{"aseprite"},
		{"aseprite", "open", asepriteFixture},
		{"aseprite", "import"},
		{"aseprite", "export", "a.json", "-layers", "all"},
		{"aseprite", "import", asepriteFixture, "-atlas-format", "godot"},
		{"aseprite", "import", asepriteFixture, "-pivot", "2,1"},
		{"aseprite", "import", asepriteFixture, "-o", asepriteFixture},
	}
	for _, args := range usage {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d: %s", args, code, clicore.ExitUsage, stderr)
		}
	}
	failed := [][]string{
		{"aseprite", "import", bad, "-o", filepath.Join(dir, "bad.json")},
		{"aseprite", "import", asepriteFixture, "-o", filepath.Join(dir, "x.json"), "-layers", "nope"},
		{"aseprite", "export", filepath.Join(dir, "missing.json")},
	}
	for _, args := range failed {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitFailed {
			t.Errorf("%v: exit %d, want %d: %s", args, code, clicore.ExitFailed, stderr)
		}
	}
}
