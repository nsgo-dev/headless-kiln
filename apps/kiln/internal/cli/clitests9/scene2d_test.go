package clitests9

import (
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

// The 2D example: a coin rolling over a row of grass blocks, a 1 s cutscene, drawn from an eight-pixel atlas.
const (
	hopScene = "../../examples/hop/hop.scene.yaml"
	hopAnim  = "../../examples/hop/hop.cutscene.yaml"
)

// assertGolden2D compares img with testdata/golden/<name> under the tolerant pixel policy; -update rewrites it.
func assertGolden2D(t *testing.T, name string, img *image.RGBA) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)
	if *clitest1.Update {
		if err := gametest.WritePNG(path, img); err != nil {
			t.Fatal(err)
		}
	}
	gametest.AssertGoldenTolerant(t, path, img, clitest1.PixelTolerance)
}

// TestHop2DRender renders the 2D example through NSGo Game's canvas rasterizer at the cutscene's midpoint: the coin has rolled to x=28, and the same pose gives the same pixels twice.
func TestHop2DRender(t *testing.T) {
	dir := t.TempDir()
	var hashes []string
	for i := range 2 {
		out := filepath.Join(dir, "hop.png")
		code, stdout, stderr := clitest1.RunCapture(t, "render", hopScene, "-anim", hopAnim, "-t", "0.5", "-size", "64x36", "-o", out, "-json")
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		if code != clicore.ExitOK || !doc.OK || len(doc.Diagnostics) != 0 {
			t.Fatalf("run %d: exit %d, doc %+v, stderr %s", i, code, doc, stderr)
		}
		if doc.Renderer != clicore.Renderer2D || doc.T != 0.5 || doc.Width != 64 || doc.Height != 36 {
			t.Errorf("doc = %+v, want the 2D renderer at t=0.5, 64x36", doc)
		}
		hashes = append(hashes, doc.PixelSHA256)
		if i == 0 {
			assertGolden2D(t, "hop-2d.png", clitest1.ReadPNG(t, out))
		}
	}
	if hashes[0] != hashes[1] {
		t.Errorf("pixel hashes differ between runs: %v", hashes)
	}

	out := filepath.Join(dir, "clear.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", hopScene, "-size", "32x18", "-transparent", "-o", out); code != clicore.ExitOK {
		t.Fatalf("-transparent: exit %d, stderr %s", code, stderr)
	}
	img := clitest1.ReadPNG(t, out)
	if a := img.RGBAAt(0, 0).A; a != 0 {
		t.Errorf("-transparent: sky pixel alpha %d, want 0", a)
	}
	if a := img.RGBAAt(2, 16).A; a != 255 {
		t.Errorf("-transparent: ground pixel alpha %d, want 255", a)
	}
}

// TestHop2DFrames renders the 2D example's frames with a GIF and a manifest that names the 2D renderer.
func TestHop2DFrames(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := clitest1.RunCapture(t, "frames", hopScene, "-anim", hopAnim, "-fps", "4", "-size", "32x18", "-gif", "-o", dir, "-json")
	var doc cliassemble3.FramesResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || doc.Manifest == nil {
		t.Fatalf("exit %d, stderr %s", code, stderr)
	}
	m := doc.Manifest
	if m.Renderer != clicore.Renderer2D || m.Frames != 4 || len(m.Rendered) != 4 || m.GIF != cliassemble3.GifName || m.ContactSheet != cliassemble3.ContactName {
		t.Fatalf("manifest = %+v", m)
	}
	if m.Rendered[0].PixelSHA256 == m.Rendered[1].PixelSHA256 {
		t.Errorf("frames 1 and 2 have the same pixels; the coin should have moved")
	}
	for _, name := range []string{cliassemble3.GifName, cliassemble3.ContactName, mediacore.ManifestName, mediaexr.FrameName(4)} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}

// TestHop2DCheckInspect checks the 2D example cleanly and follows the coin with inspect -track: an actor walk from x=4 to x=52 over 1 s, at 4 fps.
func TestHop2DCheckInspect(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "check", hopScene, "-anim", hopAnim, "-json")
	var cdoc cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &cdoc)
	if code != clicore.ExitOK || len(cdoc.Diagnostics) != 0 {
		t.Fatalf("check: exit %d, diagnostics %+v, stderr %s", code, cdoc.Diagnostics, stderr)
	}
	code, stdout, stderr = clitest1.RunCapture(t, "inspect", hopScene, "-anim", hopAnim, "-fps", "4", "-track", "coin", "-render", "-size", "32x18", "-json")
	var doc cliassemble3.Inspect2DResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK {
		t.Fatalf("inspect: exit %d, stderr %s", code, stderr)
	}
	if doc.Scene.Dimension != "2d" || doc.Scene.Objects != 9 || doc.Scene.Sprites != 9 || doc.Scene.VirtualWidth != 64 || len(doc.Layers) != 2 || doc.Layers[1].Name != "actors" {
		t.Errorf("scene = %+v, layers %+v", doc.Scene, doc.Layers)
	}
	if want := [][2]float64{{4, 12}, {16, 12}, {28, 12}, {40, 12}}; !reflect.DeepEqual(doc.Tracks["coin"], want) {
		t.Errorf("coin track = %v, want %v", doc.Tracks["coin"], want)
	}
	if doc.Render == nil || doc.Render.PixelSHA256 == "" {
		t.Errorf("render = %+v, want a pixel hash", doc.Render)
	}
}

// TestScene2DDiagnostics breaks the 2D example in three places and expects each finding on its line: an atlas the project lacks, a frame the atlas lacks, and a cutscene target the scene lacks; the objects that fail are left out and the rest still builds.
func TestScene2DDiagnostics(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"tiles.png", "tiles.json"} {
		data, err := os.ReadFile(filepath.Join("../../examples/hop", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sceneData, err := os.ReadFile(hopScene)
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(sceneData), "{id: block-3, x: 24, \"y\": 28, sprite: {atlas: tiles,", "{id: block-3, x: 24, \"y\": 28, sprite: {atlas: tile,", 1)
	s = strings.Replace(s, "frame: coin}", "frame: coins}", 1)
	animData, err := os.ReadFile(hopAnim)
	if err != nil {
		t.Fatal(err)
	}
	sc, an := filepath.Join(dir, "hop.scene.yaml"), filepath.Join(dir, "hop.cutscene.yaml")
	if err := os.WriteFile(sc, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(an, []byte(strings.Replace(string(animData), "target: coin", "target: block-9", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := clitest1.RunCapture(t, "check", sc, "-anim", an, "-json")
	var doc cliassemble3.CheckResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitFailed {
		t.Fatalf("exit %d, want %d", code, clicore.ExitFailed)
	}
	type want struct {
		code, file, field string
		line              int
	}
	var got []want
	for _, d := range doc.Diagnostics {
		if d.Severity == diag.Error {
			got = append(got, want{d.Code, filepath.Base(d.File), d.Field, d.Line})
		}
		switch {
		case strings.HasSuffix(d.Field, "sprite.atlas"):
			if !strings.HasPrefix(d.Message, `atlas "tile" not found`) || !strings.Contains(d.Fix, "add tile.json") {
				t.Errorf("atlas diagnostic message %q, fix %q; want the resolver's not-found message and a fix naming tile.json", d.Message, d.Fix)
			}
		case strings.HasSuffix(d.Field, "sprite.frame"):
			if !strings.Contains(d.Message, `"coins"`) || d.Fix != "name a frame the atlas JSON lists under frames" {
				t.Errorf("frame diagnostic message %q, fix %q; want the missing frame named and the frame fix", d.Message, d.Fix)
			}
		}
	}
	exp := []want{
		{diag.CodeAnimNodeMissing, "hop.cutscene.yaml", "tracks[0].target", 9},
		{diag.CodeMissingAsset, "hop.scene.yaml", "layers[0].objects[3].sprite.atlas", 14},
		{diag.CodeBuildFailed, "hop.scene.yaml", "layers[1].objects[0].sprite.frame", 26},
	}
	if !reflect.DeepEqual(got, exp) {
		t.Errorf("errors = %+v\nwant %+v", got, exp)
	}
}

// TestScene2DRejectsOtherFlags checks that a 3D-only flag, and a 3D-only command, refuse a 2D scene with a usage error rather than rendering something else.
func TestScene2DRejectsOtherFlags(t *testing.T) {
	for _, args := range [][]string{
		{"render", hopScene, "-msaa", "4"},
		{"frames", hopScene, "-anim", hopAnim, "-shading", "clay"},
		{"sprite", hopScene},
		{"views", hopScene},
	} {
		code, _, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, "2D scene") {
			t.Errorf("%v: exit %d, stderr %q; want a usage error about the 2D scene", args, code, stderr)
		}
	}
}

// TestSpritePixelArt bakes the character template as pixel art: every pixel is fully opaque or fully transparent, and the opaque ones use only the 6-colour median-cut palette the result reports and the outline colour. A hard alpha threshold turns the software GPU's cross-architecture rounding into whole pixels, so the pixel-art golden lives in package media, on an input drawn with integers.
func TestSpritePixelArt(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "char")
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", charDir); code != clicore.ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	out := filepath.Join(dir, "pixel.png")
	code, stdout, stderr := clitest1.RunCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "2", "-dirs", "1", "-size", "32x32",
		"-pixel-art", "-palette", "6", "-outline", "#101018", "-o", out, "-json")
	var doc clidraw.SpriteResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || len(doc.Palette) != 6 {
		t.Fatalf("exit %d, palette %v, stderr %s", code, doc.Palette, stderr)
	}
	allowed := map[string]bool{"#101018": true}
	for _, c := range doc.Palette {
		allowed[c] = true
	}
	img := clitest1.ReadPNG(t, out)
	outline := 0
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+4]
		switch p[3] {
		case 0:
		case 255:
			c := mediacore.HexColor(img.RGBAAt(i/4%img.Rect.Dx(), i/4/img.Rect.Dx()))
			if !allowed[c] {
				t.Fatalf("pixel %d is %s, outside the palette %v", i/4, c, doc.Palette)
			}
			if c == "#101018" {
				outline++
			}
		default:
			t.Fatalf("pixel %d has alpha %d; pixel art has none between 0 and 255", i/4, p[3])
		}
	}
	if outline == 0 {
		t.Error("no outline pixels")
	}

	// A fixed palette maps every opaque pixel to its colours, dithered.
	hex := filepath.Join(dir, "pal.hex")
	if err := os.WriteFile(hex, []byte("1a1c2c\n5d275d\nb13e53\nef7d57\nffcd75\n38b764\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = clitest1.RunCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-dirs", "1", "-size", "24x24", "-pixel-art", "-filter", "nearest", "-palette", hex, "-dither", "-o", out, "-json")
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || len(doc.Palette) != 6 || doc.Palette[0] != "#1a1c2c" {
		t.Fatalf("fixed palette: exit %d, palette %v, stderr %s", code, doc.Palette, stderr)
	}
	fixed := map[string]bool{}
	for _, c := range doc.Palette {
		fixed[c] = true
	}
	img = clitest1.ReadPNG(t, out)
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if c := img.RGBAAt(x, y); c.A == 255 && !fixed[mediacore.HexColor(c)] {
				t.Fatalf("pixel (%d, %d) is %s, outside the fixed palette", x, y, mediacore.HexColor(c))
			}
		}
	}

	for _, args := range [][]string{
		{"-palette", "8"},
		{"-pixel-art", "-dither"},
		{"-pixel-art", "-ss", "2"},
		{"-pixel-art", "-filter", "bicubic"},
		{"-pixel-art", "-palette", "1"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"sprite", filepath.Join(charDir, "character.scene.yaml")}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// TestSpriteTrimTexturePacker bakes trimmed, power-of-two packed frames with a TexturePacker atlas, loads that atlas with NSGo Game's sprite.LoadAtlas, which finds one animation per direction, and draws one of its frames in a 2D scene through kiln render.
func TestSpriteTrimTexturePacker(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "char")
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", charDir); code != clicore.ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	out := filepath.Join(dir, "walker.png")
	code, stdout, stderr := clitest1.RunCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "4", "-loop", "-dirs", "4", "-size", "24x24",
		"-trim", "-pow2", "-atlas-format", "texturepacker", "-o", out, "-json")
	var doc clidraw.SpriteResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || doc.AtlasFormat != "texturepacker" {
		t.Fatalf("exit %d, doc %+v, stderr %s", code, doc, stderr)
	}
	if doc.Width != spritesheet.NextPow2(doc.Width) || doc.Height != spritesheet.NextPow2(doc.Height) || doc.Width*doc.Height >= 96*96 {
		t.Errorf("sheet %dx%d, want powers of two smaller than the 96x96 grid", doc.Width, doc.Height)
	}
	data, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	png, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	a, err := sprite.LoadAtlas(core.ImageSource{Data: png}, data)
	if err != nil {
		t.Fatalf("sprite.LoadAtlas: %v", err)
	}
	if a.PageWidth != doc.Width || len(a.Frames) != 16 || len(a.Animations) != 4 || len(a.Animations["E"].Frames) != 4 {
		t.Fatalf("atlas: page %d, %d frames, animations %v", a.PageWidth, len(a.Frames), a.Animations)
	}
	f := a.Frames["S_0001"]
	if f.Width != 24 || f.Height != 24 || f.W >= 24 || f.OffsetX <= 0 || f.PivotY <= 12 {
		t.Errorf("S_0001 = %+v, want a trimmed frame of a 24x24 cell with its pivot below the middle", f)
	}

	scenePath := filepath.Join(dir, "walker.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 3\nvirtualWidth: 32\nvirtualHeight: 18\nlayers:\n  - name: actors\n    objects:\n      - {id: hero, x: 4, \"y\": 0, sprite: {atlas: walker, frame: S_0001}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	png2 := filepath.Join(dir, "walker-2d.png")
	if code, _, stderr := clitest1.RunCapture(t, "render", scenePath, "-size", "32x18", "-transparent", "-o", png2); code != clicore.ExitOK {
		t.Fatalf("render the 2D scene: exit %d, stderr %s", code, stderr)
	}
	opaque := 0
	img := clitest1.ReadPNG(t, png2)
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] > 0 {
			opaque++
		}
	}
	if opaque == 0 {
		t.Error("the 2D scene drew none of the sprite")
	}
}

// TestScene2DTilemapFailuresAreLocated checks that a tile the tileset lacks is reported at its row in the scene, from the layer's bare FieldError, and that a YAML tileset that does not parse is reported at its own line in the tileset file.
func TestScene2DTilemapFailuresAreLocated(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"tiles.png", "tiles.json"} {
		data, err := os.ReadFile(filepath.Join("../../examples/hop", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sc := filepath.Join(dir, "map.scene.yaml")
	scene := "version: 3\nname: Map\nvirtualWidth: 16\nvirtualHeight: 8\nlayers:\n  - name: map\n    space: world\n    tilemap:\n      tileWidth: 8\n      tileHeight: 8\n      width: 2\n      height: 1\n      tilesetFile: t.tileset.yaml\n      tileLayers:\n        - name: floor\n          rows: [\"0 7\"]\n"
	if err := os.WriteFile(sc, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	ts := filepath.Join(dir, "t.tileset.yaml")
	for _, tt := range []struct {
		name, tileset, file, field string
		line                       int
	}{
		{"missing tile", "version: 1\ntileWidth: 8\ntileHeight: 8\natlas: tiles\nframes: [block, coin]\n", "map.scene.yaml", "layers[0].tilemap.tileLayers[0].rows[0]", 16},
		{"tileset parse", "version: 1\ntileWidth: 0\n", "t.tileset.yaml", "tileWidth", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(ts, []byte(tt.tileset), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, _ := clitest1.RunCapture(t, "check", sc, "-json")
			if code != clicore.ExitFailed {
				t.Fatalf("exit %d, want %d", code, clicore.ExitFailed)
			}
			var doc cliassemble3.CheckResult
			clitest1.DecodeOne(t, stdout, &doc)
			var found bool
			for _, d := range doc.Diagnostics {
				if d.Severity != diag.Error {
					continue
				}
				found = true
				if filepath.Base(d.File) != tt.file || d.Field != tt.field || d.Line != tt.line {
					t.Errorf("error at %s:%d field %q, want %s:%d field %q: %s", filepath.Base(d.File), d.Line, d.Field, tt.file, tt.line, tt.field, d.Message)
				}
			}
			if !found {
				t.Fatal("no error diagnostic")
			}
		})
	}
}
