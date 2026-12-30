package clitests13

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo-game/pkg/vn"
	"github.com/nsgo-dev/nsgo/core"
)

// portraitBust is a rigged head and shoulders facing +Z whose face moves by kiln morph's facial pack names: lids close over the eyes, the mouth widens, narrows and opens, and the brows rise and fall.
const portraitBust = `version: 1
name: bust
resolution: 128
smoothness: 0.02
skinBlend: 0.04
color: '#e8c4a8'
roughness: 0.6
bones:
  - {name: Hips, head: [0, 0, 0], tail: [0, 0.2, 0]}
  - {name: Spine, parent: Hips, head: [0, 0.2, 0], tail: [0, 0.38, 0]}
  - {name: Neck, parent: Spine, head: [0, 0.38, 0], tail: [0, 0.46, 0]}
  - {name: Head, parent: Neck, head: [0, 0.46, 0], tail: [0, 0.7, 0]}
primitives:
  - {name: torso, shape: capsule, a: [0, 0.05, 0], b: [0, 0.3, 0], radius: 0.13, radiusB: 0.15, bone: Spine}
  - {name: neck, shape: capsule, a: [0, 0.34, 0], b: [0, 0.48, 0], radius: 0.045, bone: Neck}
  - {name: head, shape: ellipsoid, pos: [0, 0.57, 0], radii: [0.1, 0.12, 0.1], bone: Head}
  - {name: eyeL, shape: sphere, pos: [0.038, 0.59, 0.085], radius: 0.018, color: '#202028', k: 0.003, bone: Head}
  - {name: eyeR, shape: sphere, pos: [-0.038, 0.59, 0.085], radius: 0.018, color: '#202028', k: 0.003, bone: Head}
  - {name: lidL, shape: ellipsoid, pos: [0.038, 0.608, 0.088], radii: [0.022, 0.007, 0.018], k: 0.003, bone: Head}
  - {name: lidR, shape: ellipsoid, pos: [-0.038, 0.608, 0.088], radii: [0.022, 0.007, 0.018], k: 0.003, bone: Head}
  - {name: browL, shape: ellipsoid, pos: [0.04, 0.628, 0.09], radii: [0.024, 0.007, 0.01], color: '#3a2418', k: 0.003, bone: Head}
  - {name: browR, shape: ellipsoid, pos: [-0.04, 0.628, 0.09], radii: [0.024, 0.007, 0.01], color: '#3a2418', k: 0.003, bone: Head}
  - {name: mouth, shape: ellipsoid, pos: [0, 0.515, 0.092], radii: [0.03, 0.008, 0.012], color: '#902838', k: 0.003, bone: Head}
shapes:
  - name: blink_l
    primitives:
      lidL: {radii: [0.024, 0.022, 0.02], move: [0, -0.016, 0.002]}
  - name: blink_r
    primitives:
      lidR: {radii: [0.024, 0.022, 0.02], move: [0, -0.016, 0.002]}
  - name: smile
    primitives:
      mouth: {radii: [0.044, 0.012, 0.013], move: [0, 0.004, 0]}
  - name: frown
    primitives:
      mouth: {radii: [0.024, 0.006, 0.012], move: [0, -0.008, 0]}
  - name: brow_up
    primitives:
      browL: {move: [0, 0.016, 0]}
      browR: {move: [0, 0.016, 0]}
  - name: brow_down
    primitives:
      browL: {move: [-0.004, -0.012, 0.004], rot: [0, 0, 0.35]}
      browR: {move: [0.004, -0.012, 0.004], rot: [0, 0, -0.35]}
  - name: jaw_open
    primitives:
      mouth: {radii: [0.03, 0.022, 0.014], move: [0, -0.006, 0]}
  - name: mouth_o
    primitives:
      mouth: {radii: [0.018, 0.018, 0.014]}
`

// portraitModel sculpts portraitBust into dir and returns the .glb.
func portraitModel(t *testing.T, dir string) string {
	t.Helper()
	src := clitest1.WriteTestFile(t, filepath.Join(dir, "bust.sculpt.yaml"), portraitBust)
	glb := filepath.Join(dir, "bust.glb")
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s", code, stderr)
	}
	return glb
}

// runPortrait runs kiln portrait with args and -json and returns its report.
func runPortrait(t *testing.T, args ...string) clipose.PortraitResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"portrait", "-json"}, args...)...)
	var r clipose.PortraitResult
	clitest1.DecodeOne(t, stdout, &r)
	if code != clicore.ExitOK {
		t.Fatalf("portrait %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

// atlasPortraits rebuilds every untrimmed portrait from the atlas and its sidecar, by frame name.
func atlasPortraits(t *testing.T, r clipose.PortraitResult) map[string]*image.RGBA {
	t.Helper()
	sheet := clitest2.DecodePNGFile(t, r.Atlas)
	data, err := os.ReadFile(r.Sidecar)
	if err != nil {
		t.Fatal(err)
	}
	frames, err := mediasprite.SpriteAtlasFrames(data, sheet.Rect.Dx(), sheet.Rect.Dy())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*image.RGBA{}
	for _, f := range frames {
		if f.Rotated {
			t.Fatalf("frame %s is rotated; vn draws frames upright", f.Name)
		}
		if f.SourceW != r.Size || f.SourceH != r.Size {
			t.Fatalf("frame %s is %dx%d untrimmed, want %dx%d", f.Name, f.SourceW, f.SourceH, r.Size, r.Size)
		}
		img := image.NewRGBA(image.Rect(0, 0, f.SourceW, f.SourceH))
		for y := range f.Rect.Dy() {
			src := sheet.Pix[sheet.PixOffset(f.Rect.Min.X, f.Rect.Min.Y+y):]
			copy(img.Pix[img.PixOffset(f.OffsetX, f.OffsetY+y):], src[:f.Rect.Dx()*4])
		}
		out[f.Name] = img
	}
	return out
}

// faceDiff counts the pixels inside face where a and b differ by more than 24 in some channel.
func faceDiff(a, b *image.RGBA, face [4]int) int {
	n := 0
	for y := face[1]; y < face[3]; y++ {
		for x := face[0]; x < face[2]; x++ {
			i := a.PixOffset(x, y)
			for c := range 4 {
				d := int(a.Pix[i+c]) - int(b.Pix[i+c])
				if d > 24 || d < -24 {
					n++
					break
				}
			}
		}
	}
	return n
}

// TestPortraitCLI draws the default expressions of a rigged bust end to end: one camera for all of them, each differing from neutral in the face, the atlas frames matching the sidecar and the report, and a cast NSGo Game's vn loads whose every frame the atlas has.
func TestPortraitCLI(t *testing.T) {
	dir := t.TempDir()
	glb := portraitModel(t, dir)
	out := filepath.Join(dir, "portraits")
	sheet := filepath.Join(dir, "sheet.png")
	r := runPortrait(t, glb, "-size", "128", "-o", out, "-preview", sheet, "-id", "aiko", "-name", "Aiko", "-color", "#e06c75", "-slot", "left", "-outline", "1")

	if r.Device != "cpu" || len(r.Characters) != 1 || r.Frames != 6 {
		t.Fatalf("device %q, %d characters, %d frames; want cpu, 1, 6", r.Device, len(r.Characters), r.Frames)
	}
	ch := r.Characters[0]
	if ch.HeadJoint != "Head" || ch.Face[2] <= ch.Face[0] || ch.Face[3] <= ch.Face[1] {
		t.Fatalf("head joint %q, face %v", ch.HeadJoint, ch.Face)
	}
	var names []string
	for _, e := range ch.Expressions {
		names = append(names, e.Name)
		if e.Head != ch.Expressions[0].Head {
			t.Errorf("%s projects the head to %v, neutral to %v; every expression must share the camera", e.Name, e.Head, ch.Expressions[0].Head)
		}
		if e.Frame != "aiko/"+e.Name {
			t.Errorf("%s frame %q", e.Name, e.Frame)
		}
		if want := map[bool]string{true: "", false: "facial"}[e.Name == "neutral"]; e.Family != want {
			t.Errorf("%s family %q, want %q", e.Name, e.Family, want)
		}
	}
	if !slices.Equal(names, []string{"neutral", "smile", "angry", "sad", "surprised", "blink"}) {
		t.Fatalf("expressions %v", names)
	}
	if x, y := ch.Expressions[0].Head[0], ch.Expressions[0].Head[1]; x < 0 || x > 128 || y < 0 || y > 128 {
		t.Fatalf("head projects outside the portrait: %v", ch.Expressions[0].Head)
	}

	// The atlas holds exactly the reported portraits, each the frame the sidecar names.
	imgs := atlasPortraits(t, r)
	if len(imgs) != len(ch.Expressions) {
		t.Fatalf("atlas has %d frames, report %d", len(imgs), len(ch.Expressions))
	}
	// The report's hashes are of the portraits as rendered, whose half-transparent edges a PNG rounds, so they are only told apart here.
	hashes := map[string]string{}
	for _, e := range ch.Expressions {
		if _, ok := imgs[e.Frame]; !ok {
			t.Fatalf("atlas lacks %s", e.Frame)
		}
		if other, ok := hashes[e.PixelHash]; ok || len(e.PixelHash) != 64 {
			t.Errorf("%s: hash %q, also that of %q", e.Frame, e.PixelHash, other)
		}
		hashes[e.PixelHash] = e.Frame
	}
	neutral := imgs["aiko/neutral"]
	for _, e := range ch.Expressions[1:] {
		if n := faceDiff(neutral, imgs[e.Frame], ch.Face); n < 4 {
			t.Errorf("%s differs from neutral in %d face pixels", e.Name, n)
		}
	}
	// Below the face, where no shape reaches, every expression matches neutral.
	below := [4]int{0, ch.Face[3] + 6, 128, 128}
	for _, e := range ch.Expressions[1:] {
		if n := faceDiff(neutral, imgs[e.Frame], below); n > 0 {
			t.Errorf("%s differs from neutral in %d pixels below the face", e.Name, n)
		}
	}

	// The cast parses with vn's loader and names frames the atlas has.
	castData, err := os.ReadFile(r.Cast)
	if err != nil {
		t.Fatal(err)
	}
	cast, err := vn.ParseCast(castData)
	if err != nil {
		t.Fatal(err)
	}
	atlasPNG, _ := os.ReadFile(r.Atlas)
	sidecar, _ := os.ReadFile(r.Sidecar)
	atlas, err := sprite.LoadAtlas(core.ImageSource{Data: atlasPNG}, sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if err := cast.CheckFrames(atlas); err != nil {
		t.Fatal(err)
	}
	c, ok := cast.Character("aiko")
	if !ok || c.Name != "Aiko" || c.Color != "#e06c75" || c.Slot != "left" || len(c.Expressions) != 6 || c.EffectiveExpression() != "neutral" {
		t.Fatalf("cast character %+v", c)
	}
	for _, e := range c.Expressions {
		f := atlas.Frames[e.Frame]
		if f.Width != 128 || f.Height != 128 {
			t.Errorf("%s: atlas frame is %vx%v untrimmed", e.Frame, f.Width, f.Height)
		}
	}

	prev := clitest2.DecodePNGFile(t, sheet)
	if prev.Rect.Dx() < 6*128 || prev.Rect.Dy() != 128 {
		t.Errorf("preview is %v, want a row of six 128px portraits", prev.Rect)
	}

	// The same inputs give the same bytes.
	again := runPortrait(t, glb, "-size", "128", "-o", filepath.Join(dir, "again"), "-id", "aiko", "-name", "Aiko", "-color", "#e06c75", "-slot", "left", "-outline", "1")
	if again.PixelHash != r.PixelHash {
		t.Fatalf("atlas hash %s, then %s", r.PixelHash, again.PixelHash)
	}
	for _, f := range []string{"portraits.png", "portraits.json", "cast.yaml"} {
		a, _ := os.ReadFile(filepath.Join(out, f))
		b, _ := os.ReadFile(filepath.Join(again.OutDir, f))
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", f)
		}
	}
}

// TestPortraitManifest puts two characters, one with its own expressions and a head turn, in one atlas and cast; the turn does not move the camera.
func TestPortraitManifest(t *testing.T) {
	dir := t.TempDir()
	portraitModel(t, dir)
	manifest := clitest1.WriteTestFile(t, filepath.Join(dir, "cast.portrait.yaml"), `version: 1
slots:
  - {name: left, x: 0.25}
  - {name: right, x: 0.75}
expressions:
  - {name: neutral}
  - {name: blink}
characters:
  - {id: aiko, name: Aiko, color: "#e06c75", slot: left, model: bust.glb}
  - id: ren
    slot: right
    model: bust.glb
    default: grin
    expressions:
      - {name: neutral}
      - {name: grin, preset: smile, weights: {brow_up: 0.5}, head: {yaw: 15, pitch: 5}}
      - {name: shout, weights: {jaw_open: 1, brow_down: 1}}
`)
	r := runPortrait(t, manifest, "-size", "64", "-framing", "head", "-o", filepath.Join(dir, "cast"))
	if r.Frames != 5 || len(r.Characters) != 2 {
		t.Fatalf("%d frames of %d characters, want 5 of 2", r.Frames, len(r.Characters))
	}
	ren := r.Characters[1]
	for _, e := range ren.Expressions {
		if e.Head != ren.Expressions[0].Head {
			t.Errorf("ren %s projects the head to %v, neutral to %v", e.Name, e.Head, ren.Expressions[0].Head)
		}
	}
	if g := ren.Expressions[1]; g.Family != "facial" || g.Weights["smile"] != 1 || g.Weights["brow_up"] != 0.5 {
		t.Errorf("grin bound %s %v", g.Family, g.Weights)
	}
	if r.Characters[0].Camera != ren.Camera {
		t.Errorf("one model framed two ways: %+v and %+v", r.Characters[0].Camera, ren.Camera)
	}
	imgs := atlasPortraits(t, r)
	for _, f := range []string{"aiko/neutral", "aiko/blink", "ren/neutral", "ren/grin", "ren/shout"} {
		if _, ok := imgs[f]; !ok {
			t.Errorf("atlas lacks %s", f)
		}
	}
	if faceDiff(imgs["ren/neutral"], imgs["ren/grin"], ren.Face) == 0 {
		t.Error("the turned grin matches neutral")
	}
	data, err := os.ReadFile(r.Cast)
	if err != nil {
		t.Fatal(err)
	}
	cast, err := vn.ParseCast(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(cast.Characters) != 2 || len(cast.Slots) != 2 || cast.Characters[1].DefaultExpression != "grin" {
		t.Fatalf("cast %+v", cast)
	}
	if c, _ := cast.Character("ren"); c.DisplayName() != "ren" {
		t.Errorf("ren's name plate %q", c.DisplayName())
	}
}

// TestPortraitGolden holds a neutral and a blinking head, side by side, to a tolerant golden.
func TestPortraitGolden(t *testing.T) {
	dir := t.TempDir()
	glb := portraitModel(t, dir)
	r := runPortrait(t, glb, "-size", "32", "-framing", "head", "-expressions", "neutral,blink", "-bg-color", "#203040", "-o", filepath.Join(dir, "p"))
	imgs := atlasPortraits(t, r)
	strip := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for i, f := range []string{"bust/neutral", "bust/blink"} {
		img := imgs[f]
		for y := range 32 {
			copy(strip.Pix[strip.PixOffset(32*i, y):], img.Pix[img.PixOffset(0, y):img.PixOffset(32, y)])
		}
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "portrait-blink.png"), strip, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.01})
}

// TestPortraitToon cel-shades the portraits, which still change with the expression.
func TestPortraitToon(t *testing.T) {
	dir := t.TempDir()
	glb := portraitModel(t, dir)
	r := runPortrait(t, glb, "-size", "96", "-toon", "-expressions", "neutral,surprised", "-o", filepath.Join(dir, "p"))
	if !r.Toon {
		t.Fatal("toon not reported")
	}
	imgs := atlasPortraits(t, r)
	if n := faceDiff(imgs["bust/neutral"], imgs["bust/surprised"], r.Characters[0].Face); n < 4 {
		t.Errorf("toon surprised differs from neutral in %d face pixels", n)
	}
}

// TestPortraitUsage refuses what cannot make a cast.
func TestPortraitUsage(t *testing.T) {
	dir := t.TempDir()
	glb := portraitModel(t, dir)
	manifest := clitest1.WriteTestFile(t, filepath.Join(dir, "m.portrait.yaml"), "version: 1\ncharacters:\n  - {id: a, model: bust.glb}\n")
	unrigged := filepath.Join(dir, "ball.glb")
	src := clitest1.WriteTestFile(t, filepath.Join(dir, "ball.sculpt.yaml"), "version: 1\nname: ball\nresolution: 24\nprimitives:\n  - {shape: sphere, pos: [0, 0.5, 0], radius: 0.3}\n")
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", unrigged); code != clicore.ExitOK {
		t.Fatalf("sculpt: %s", stderr)
	}
	badWeights := clitest1.WriteTestFile(t, filepath.Join(dir, "w.portrait.yaml"), "version: 1\nexpressions:\n  - {name: odd, weights: {mouthSmileLeft: 1}}\n")
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{glb, "-expressions", "smile,grimace"}, clicore.ExitUsage, `"grimace" is no preset`},
		{[]string{glb, "-framing", "waist"}, clicore.ExitUsage, "-framing must be"},
		{[]string{glb, "-slot", "middle"}, clicore.ExitUsage, `unknown slot "middle"`},
		{[]string{glb, "-color", "notacolour"}, clicore.ExitUsage, "color"},
		{[]string{glb, "-default", "wink"}, clicore.ExitUsage, `-default "wink"`},
		{[]string{glb, "-expressions", badWeights}, clicore.ExitUsage, `no morph target "mouthSmileLeft"`},
		{[]string{manifest, "-id", "x"}, clicore.ExitUsage, "-id cannot be used"},
		{[]string{unrigged}, clicore.ExitFailed, `no "Head" joint`},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"portrait", "-o", filepath.Join(dir, "out")}, tc.args...)...)
		if code != tc.code || !strings.Contains(stderr, tc.want) {
			t.Errorf("portrait %v: exit %d %q, want %d containing %q", tc.args, code, stderr, tc.code, tc.want)
		}
	}
}
