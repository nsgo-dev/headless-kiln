package clitests15

import (
	"bytes"
	"image"
	"image/draw"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// TestSpriteModelClip bakes a model's own clips with sprite -clip: every frame of a clip per direction, each posed differently, several clips in one atlas under their names, and a warning in place of silence when no flag plays them.
func TestSpriteModelClip(t *testing.T) {
	wrongCallInputs(t)
	bake := func(args ...string) clidraw.SpriteResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, slices.Concat([]string{"sprite"}, args, []string{"-dirs", "1", "-fps", "4", "-size", "24x24", "-json"})...)
		var doc clidraw.SpriteResult
		clitest1.DecodeOne(t, stdout, &doc)
		if code != clicore.ExitOK || !doc.OK {
			t.Fatalf("sprite %v: exit %d, %+v, %s", args, code, doc, stderr)
		}
		return doc
	}
	cells := func(doc clidraw.SpriteResult) [][]byte {
		t.Helper()
		sheet := clitest1.ReadPNG(t, doc.File)
		var pix [][]byte
		for i := range doc.Frames {
			cell := image.NewRGBA(image.Rect(0, 0, doc.CellWidth, doc.CellHeight))
			cols := sheet.Rect.Dx() / doc.CellWidth
			draw.Draw(cell, cell.Rect, sheet, image.Pt(i%cols*doc.CellWidth, i/cols*doc.CellHeight), draw.Src)
			pix = append(pix, cell.Pix)
		}
		return pix
	}

	doc := bake("walk.glb", "-clip", "walk", "-o", "out-walk.png")
	if !slices.Equal(doc.Clips, []string{"walk"}) || doc.FramesPerDir != 4 || doc.Frames != 4 || len(doc.Diagnostics) != 0 {
		t.Fatalf("-clip walk: %+v; want the 4 frames of 1 s at 4 frames per second", doc)
	}
	if c := cells(doc); bytes.Equal(c[0], c[1]) {
		t.Error("-clip walk: the clip did not pose the model")
	}

	doc = bake("two.glb", "-clip", "first", "-clip", "second", "-loop=second", "-o", "out-two.png")
	atlas, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(doc.Clips, []string{"first", "second"}) || !strings.Contains(string(atlas), `"first_`) || !strings.Contains(string(atlas), `"second_`) {
		t.Errorf("two clips: %+v, atlas %s", doc, atlas)
	}

	doc = bake("two.glb", "-o", "out-rest.png")
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeSpriteClipUnplayed || doc.Diagnostics[0].Severity != diag.Warning ||
		!strings.Contains(doc.Diagnostics[0].Message, "first, second") || !strings.Contains(doc.Diagnostics[0].Fix, "-clip first") {
		t.Errorf("no -clip: %+v; want a warning that names the clips", doc.Diagnostics)
	}
	if doc = bake("cube.glb", "-o", "out-cube.png"); len(doc.Diagnostics) != 0 {
		t.Errorf("a model without clips: %+v", doc.Diagnostics)
	}
}

// TestSpriteClipRefused gives sprite -clip where it plays nothing.
func TestSpriteClipRefused(t *testing.T) {
	wrongCallInputs(t)
	refused(t, [][2]string{
		{"sprite walk.glb -clip walk -anim a.cutscene.yaml -o out.png", "give one of them"},
		{"sprite a.scene.yaml -clip walk -o out.png", "is a scene"},
		{"sprite walk.glb -clip walk -clip walk -o out.png", "its frames would be named"},
		{"sprite cube.glb -clip walk -o out.png", "the model has no clips"},
		{"sprite walk.glb -clip walk -loop=run -o out.png", "no -anim or -clip clip is named"},
	})
}
