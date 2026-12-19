package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math2d"
	"github.com/nsgo-dev/game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/spritesheet"
)

// bakeAtlas runs kiln sprite with args, writing to name.png in dir, and returns its result with the sheet and atlas bytes.
func bakeAtlas(t *testing.T, dir, name string, args ...string) (spriteResult, []byte, []byte) {
	t.Helper()
	out := filepath.Join(dir, name+".png")
	code, stdout, stderr := runCapture(t, append(append([]string{"sprite"}, args...), "-device", "cpu", "-o", out, "-json")...)
	var doc spriteResult
	decodeOne(t, stdout, &doc)
	if code != ExitOK {
		t.Fatalf("%s: exit %d, doc %+v, stderr %s", name, code, doc, stderr)
	}
	png, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	return doc, png, data
}

// loadAtlas loads a TexturePacker atlas with NSGo Game's sprite.LoadAtlas.
func loadAtlas(t *testing.T, png, data []byte) *sprite.Atlas {
	t.Helper()
	a, err := sprite.LoadAtlas(core.ImageSource{Data: png}, data)
	if err != nil {
		t.Fatalf("sprite.LoadAtlas: %v", err)
	}
	return a
}

func newCharacter(t *testing.T) (dir, scenePath, charDir string) {
	t.Helper()
	dir = t.TempDir()
	charDir = filepath.Join(dir, "char")
	if code, _, stderr := runCapture(t, "init", "-template", "character", charDir); code != ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	return dir, filepath.Join(charDir, "character.scene.yaml"), charDir
}

// TestSpriteAtlasFormats loads the default atlas of a static, an animated and a trimmed pixel-art sheet with sprite.LoadAtlas, checks that both formats record the device that rendered them, and that the kiln format, Kiln's own schema, lists the same frames and is refused by sprite.LoadAtlas.
func TestSpriteAtlasFormats(t *testing.T) {
	dir, sc, charDir := newCharacter(t)
	for _, tc := range []struct {
		name   string
		args   []string
		frames int
		anims  int
	}{
		{"static", []string{sc, "-dirs", "4", "-size", "16x16"}, 4, 0},
		{"walk", []string{sc, "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "2", "-dirs", "2", "-size", "16x16"}, 4, 2},
		{"pixel", []string{sc, "-dirs", "2", "-size", "16x16", "-pixel-art", "-trim", "-pot"}, 2, 0},
	} {
		doc, png, data := bakeAtlas(t, dir, tc.name, tc.args...)
		if doc.AtlasFormat != spritesheet.FormatTexturePacker {
			t.Errorf("%s: default format %q", tc.name, doc.AtlasFormat)
		}
		a := loadAtlas(t, png, data)
		if len(a.Frames) != tc.frames || len(a.Animations) != tc.anims || a.PageWidth != doc.Width {
			t.Errorf("%s: %d frames, %d animations, page %d; want %d, %d, %d", tc.name, len(a.Frames), len(a.Animations), a.PageWidth, tc.frames, tc.anims, doc.Width)
		}

		var meta struct {
			Meta spritesheet.Renderer `json:"meta"`
		}
		if err := json.Unmarshal(data, &meta); err != nil || meta.Meta.Device != rendercore.DeviceCPU || meta.Meta.DeviceBackend == "" || meta.Meta.GOARCH != runtime.GOARCH {
			t.Errorf("%s: meta renderer %+v, %v; want the cpu on %s", tc.name, meta.Meta, err, runtime.GOARCH)
		}

		_, kpng, kdata := bakeAtlas(t, dir, tc.name+"-kiln", append(tc.args, "-atlas-format", "kiln")...)
		var k spriteAtlas
		if err := json.Unmarshal(kdata, &k); err != nil || len(k.Frames) != tc.frames {
			t.Fatalf("%s kiln: %v, %d frames", tc.name, err, len(k.Frames))
		}
		if k.Device != rendercore.DeviceCPU || k.GOARCH != runtime.GOARCH {
			t.Errorf("%s kiln: renderer %+v", tc.name, k.Renderer)
		}
		for _, f := range k.Frames {
			if g, ok := a.Frames[f.Name]; !ok || int(g.X) != f.X || int(g.W) != f.W || math.Abs(float64(g.PivotY)-f.PivotY*16) > 1e-3 {
				t.Errorf("%s: kiln frame %+v, texturepacker %+v", tc.name, f, g)
			}
		}
		if _, err := sprite.LoadAtlas(core.ImageSource{Data: kpng}, kdata); err == nil {
			t.Errorf("%s: sprite.LoadAtlas read the kiln format", tc.name)
		}
	}
}

// TestSpriteClips bakes idle and walk into one atlas: sprite.LoadAtlas finds an animation per clip and direction named <clip>_<dir>, walk looping and idle playing once, each frame for 1/fps.
func TestSpriteClips(t *testing.T) {
	dir, sc, charDir := newCharacter(t)
	doc, png, data := bakeAtlas(t, dir, "clips", sc, "-anim", "idle="+filepath.Join(charDir, "idle.cutscene.yaml"), "-anim", "walk="+filepath.Join(charDir, "walk.cutscene.yaml"), "-loop=walk", "-fps", "4", "-dirs", "4", "-size", "16x16")
	a := loadAtlas(t, png, data)
	if doc.Frames != 32 || len(a.Frames) != 32 || len(a.Animations) != 8 {
		t.Fatalf("%d frames, animations %d", len(a.Frames), len(a.Animations))
	}
	for _, d := range []string{"S", "W", "N", "E"} {
		idle, walk := a.Animations["idle_"+d], a.Animations["walk_"+d]
		if len(idle.Frames) != 4 || idle.Loop || len(walk.Frames) != 4 || !walk.Loop {
			t.Errorf("%s: idle %d frames loop %v, walk %d frames loop %v", d, len(idle.Frames), idle.Loop, len(walk.Frames), walk.Loop)
		}
		if walk.Frames[1].Frame.Name != "walk_"+d+"_0002" || walk.Frames[1].Duration.Milliseconds() != 250 {
			t.Errorf("walk_%s frame 2 is %s for %v", d, walk.Frames[1].Frame.Name, walk.Frames[1].Duration)
		}
	}

	for _, args := range [][]string{
		{"-anim", "a.cutscene.yaml", "-anim", "b.cutscene.yaml"},
		{"-anim", "walk=" + filepath.Join(charDir, "walk.cutscene.yaml"), "-loop=idle"},
		{"-anim", "bad_name=" + filepath.Join(charDir, "walk.cutscene.yaml")},
	} {
		if code, _, stderr := runCapture(t, append([]string{"sprite", sc}, args...)...); code != ExitUsage {
			t.Errorf("%v: exit %d, stderr %s", args, code, stderr)
		}
	}
}

// TestSpriteSubjects packs object ids of one scene and whole scene files into atlases named by subject, under one shared scale with -ppm shared, and checks them through sprite.LoadAtlas.
func TestSpriteSubjects(t *testing.T) {
	dir, sc, _ := newCharacter(t)
	doc, png, data := bakeAtlas(t, dir, "props", sc, "-subjects", "head,chest,pelvis", "-dirs", "1", "-size", "16x16", "-ppm", "shared")
	a := loadAtlas(t, png, data)
	if doc.Frames != 3 || doc.Width != 32 || doc.Height != 32 {
		t.Fatalf("doc %+v", doc)
	}
	for _, id := range []string{"head", "chest", "pelvis"} {
		if f, ok := a.Frames[id]; !ok || f.Width != 16 || f.PivotY <= 8 {
			t.Errorf("frame %s = %+v", id, f)
		}
	}
	_, _, kdata := bakeAtlas(t, dir, "props-kiln", sc, "-subjects", "head,chest,pelvis", "-dirs", "1", "-size", "16x16", "-ppm", "shared", "-atlas-format", "kiln")
	var k spriteAtlas
	if err := json.Unmarshal(kdata, &k); err != nil {
		t.Fatal(err)
	}
	if k.Fit == nil || k.Fit.PixelsPerMetre <= 0 || len(k.Subjects) != 3 || k.Subjects[0].PixelsPerMetre != k.Fit.PixelsPerMetre {
		t.Errorf("shared scale: fit %+v, subjects %+v", k.Fit, k.Subjects)
	}

	other := filepath.Join(dir, "char", "other.scene.yaml")
	src, err := os.ReadFile(sc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, src, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, png, data = bakeAtlas(t, dir, "scenes", "-subjects", sc+","+other, "-dirs", "2", "-size", "16x16")
	a = loadAtlas(t, png, data)
	if doc.Frames != 4 || len(a.Frames) != 4 {
		t.Fatalf("scene subjects: %d frames", len(a.Frames))
	}
	for _, n := range []string{"character_front", "character_back", "other_front", "other_back"} {
		if _, ok := a.Frames[n]; !ok {
			t.Errorf("no frame %s among %v", n, a.Frames)
		}
	}

	for _, args := range [][]string{
		{"-subjects", "head,nope"},
		{"-subjects", "head", "-target", "chest"},
		{"-subjects", "head", "-ppm", "100000"},
	} {
		if code, _, stderr := runCapture(t, append([]string{"sprite", sc, "-size", "16x16"}, args...)...); code != ExitUsage {
			t.Errorf("%v: exit %d, stderr %s", args, code, stderr)
		}
	}
}

// TestSpritePointsMirror bakes the walking character with -points, -hitboxes and -mirror: sprite.LoadAtlas gives every frame its named points, as the kiln atlas lists them, and the hitbox as a shape; each mirrored frame reuses the pixels and pivot of the one it mirrors with FlipX, so a sprite of it draws the subject's ground anchor at its position and the pivot mirrored in the frame, and the sheet holds only the rendered directions.
func TestSpritePointsMirror(t *testing.T) {
	dir, sc, charDir := newCharacter(t)
	args := []string{sc, "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "2", "-loop", "-dirs", "8", "-size", "24x24", "-points", "head,arm_r", "-hitboxes", "head", "-mirror"}
	doc, png, data := bakeAtlas(t, dir, "mirror", args...)
	a := loadAtlas(t, png, data)
	_, _, kdata := bakeAtlas(t, dir, "mirror-kiln", append(args, "-atlas-format", "kiln")...)
	var k spriteAtlas
	if err := json.Unmarshal(kdata, &k); err != nil {
		t.Fatal(err)
	}
	// S, SW, W, NW and N are rendered; NE, E and SE mirror NW, W and SW.
	if doc.Frames != 16 || len(a.Frames) != 16 || len(a.Animations) != 8 || doc.Width*doc.Height != 10*24*24 {
		t.Fatalf("%d frames, %d animations, sheet %dx%d", len(a.Frames), len(a.Animations), doc.Width, doc.Height)
	}
	var raw struct {
		Frames map[string]struct {
			FlipX bool `json:"flipX"`
		} `json:"frames"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for _, f := range k.Frames {
		g := a.Frames[f.Name]
		for _, id := range []string{"head", "arm_r"} {
			p, ok := g.Point(id)
			want, wok := f.Points[id]
			if !ok || !wok || math.Abs(float64(p.X)-want[0]) > 1e-3 || math.Abs(float64(p.Y)-want[1]) > 1e-3 {
				t.Errorf("%s point %s: loaded %v %v, kiln %v %v", f.Name, id, p, ok, want, wok)
			}
		}
		b := f.Boxes["head"]
		if len(g.Shapes) != 1 || math.Abs(float64(g.Shapes[0][2].X)-(b[0]+b[2])) > 1e-3 {
			t.Errorf("%s shapes %v, head box %v", f.Name, g.Shapes, b)
		}
		if raw.Frames[f.Name].FlipX != f.FlipX {
			t.Errorf("%s: flipX %v in texturepacker, %v in kiln", f.Name, raw.Frames[f.Name].FlipX, f.FlipX)
		}
		if !f.FlipX {
			continue
		}
		src := a.Frames[f.Source]
		if !strings.Contains("NE E SE", f.Direction) || !g.FlipX || g.X != src.X || g.Y != src.Y || g.PivotX != src.PivotX || g.PivotY != src.PivotY {
			t.Errorf("mirrored %s: %+v, source %s %+v", f.Name, g, f.Source, src)
		}
		// Drawn mirrored, the stored anchor lands on the sprite's position and the stored right edge on the drawn frame's left, so the drawn pivot is the source's mirrored.
		tf := sprite.NewSprite(g).Transform()
		anchor := tf.TransformPoint(math2d.Vec2{X: src.PivotX, Y: src.PivotY})
		left := tf.TransformPoint(math2d.Vec2{X: g.Width, Y: src.PivotY})
		if math.Abs(float64(anchor.X)) > 1e-3 || math.Abs(float64(anchor.Y)) > 1e-3 || math.Abs(float64(-left.X-(g.Width-src.PivotX))) > 1e-3 {
			t.Errorf("mirrored %s draws its anchor at %v and its left edge at %v, source pivot (%v, %v) of %v", f.Name, anchor, left, src.PivotX, src.PivotY, g.Width)
		}
	}
	if code, _, stderr := runCapture(t, "sprite", sc, "-dirs", "4", "-start-angle", "10", "-mirror"); code != ExitUsage || !strings.Contains(stderr, "-mirror") {
		t.Errorf("-mirror off the front: exit %d, stderr %s", code, stderr)
	}
}

// TestSpriteMirroredPivotLoads encodes a TexturePacker atlas whose mirrored frame carries its source's off-centre pivot, as -mirror writes it, and loads it with sprite.LoadAtlas: a sprite of the mirrored frame draws the anchor at its position and the pivot mirrored in the frame, once.
func TestSpriteMirroredPivotLoads(t *testing.T) {
	a := &spritesheet.Atlas{Width: 16, Height: 8, CellWidth: 16, CellHeight: 8, Frames: []spritesheet.Frame{
		{Name: "W", W: 16, H: 8, PivotX: 0.25, PivotY: 1},
		{Name: "E", W: 16, H: 8, PivotX: 0.25, PivotY: 1, FlipX: true, Source: "W"},
	}}
	data, err := spritesheet.Encode(a, spritesheet.FormatTexturePacker)
	if err != nil {
		t.Fatal(err)
	}
	var sheet bytes.Buffer
	if err := png.Encode(&sheet, image.NewNRGBA(image.Rect(0, 0, 16, 8))); err != nil {
		t.Fatal(err)
	}
	e := loadAtlas(t, sheet.Bytes(), data).Frames["E"]
	if !e.FlipX || e.PivotX != 4 || e.PivotY != 8 {
		t.Fatalf("E = %+v, want FlipX with the source's pivot (4, 8)", e)
	}
	tf := sprite.NewSprite(e).Transform()
	if anchor := tf.TransformPoint(math2d.Vec2{X: 4, Y: 8}); anchor != (math2d.Vec2{}) {
		t.Errorf("stored anchor draws at %v, want the sprite's position", anchor)
	}
	// The stored right edge draws at the frame's left, 16 - 4 = 12 points left of the anchor.
	if left := tf.TransformPoint(math2d.Vec2{X: 16, Y: 8}); left != (math2d.Vec2{X: -12}) {
		t.Errorf("stored right edge draws at %v, want (-12, 0)", left)
	}
}

// TestSpriteMirrorMatchesRender checks the static character, symmetric left to right, mirrored: each mirrored frame's source, flipped, covers nearly the same pixels as that direction rendered.
func TestSpriteMirrorMatchesRender(t *testing.T) {
	dir, sc, _ := newCharacter(t)
	base := []string{sc, "-dirs", "8", "-size", "32x32", "-atlas-format", "kiln"}
	_, _, full := bakeAtlas(t, dir, "full", base...)
	_, _, half := bakeAtlas(t, dir, "half", append(base, "-mirror")...)
	var fa, ha spriteAtlas
	if json.Unmarshal(full, &fa) != nil || json.Unmarshal(half, &ha) != nil {
		t.Fatal("atlas JSON")
	}
	fimg, himg := readPNG(t, filepath.Join(dir, "full.png")), readPNG(t, filepath.Join(dir, "half.png"))
	byName := map[string]spritesheet.Frame{}
	for _, f := range fa.Frames {
		byName[f.Name] = f
	}
	mirrored := 0
	for _, h := range ha.Frames {
		if !h.FlipX {
			continue
		}
		mirrored++
		r := byName[h.Name]
		if math.Abs(1-h.PivotX-r.PivotX) > 1.0/32 {
			t.Errorf("%s pivot %v mirrored, rendered %v", h.Name, h.PivotX, r.PivotX)
		}
		diff, opaque := 0, 0
		for y := range 32 {
			for x := range 32 {
				m := himg.RGBAAt(h.X+31-x, h.Y+y).A > 0
				o := fimg.RGBAAt(r.X+x, r.Y+y).A > 0
				if o {
					opaque++
				}
				if m != o {
					diff++
				}
			}
		}
		if opaque == 0 || diff*20 > opaque {
			t.Errorf("%s: flipped source differs from the render in %d of %d opaque pixels", h.Name, diff, opaque)
		}
	}
	if mirrored != 3 {
		t.Errorf("%d mirrored frames, want 3", mirrored)
	}
}

// TestSpriteSidecarWithoutPixelArt checks that a sheet that is not pixel art still gets an import sidecar with its grid and pivots, without a filter, counting only rendered cells when mirrored.
func TestSpriteSidecarWithoutPixelArt(t *testing.T) {
	dir, sc, _ := newCharacter(t)
	doc, _, _ := bakeAtlas(t, dir, "plain", sc, "-dirs", "8", "-size", "16x16", "-mirror")
	if doc.ImportSidecar == "" {
		t.Fatal("no import sidecar")
	}
	f := readSidecar(t, doc.ImportSidecar)
	if f.Image == nil || f.Image.Filter != "" || f.Image.Slice == nil || f.Image.Slice.Count != 5 || f.Image.Pivot == nil || f.Image.Pivot.Default == nil {
		t.Fatalf("sidecar image %+v", f.Image)
	}
}
