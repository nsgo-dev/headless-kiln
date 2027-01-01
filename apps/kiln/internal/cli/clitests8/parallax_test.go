package clitests8

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/parallax"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/assetcheck"
)

// parallaxCardsScene puts thin cards facing the camera at z 0, -10 and -30. With -distance 25 the camera sits at z 10 (the bounds' centre is z -15), so the cards are 10, 20 and 40 away. bar crosses the right edge of the frame at the near depth; counter, far left and out of view, keeps the bounds centred.
const parallaxCardsScene = `version: 4
name: Cards
layers:
  - name: main
    objects:
      - id: sun
        "y": 3
        rotX: -0.5
        light: {kind: directional}
      - id: near
        x: -3
        scaleX: 2
        scaleY: 2
        scaleZ: 0.01
        mesh: box
      - id: bar
        x: 21
        "y": -1.5
        scaleX: 40
        scaleY: 0.5
        scaleZ: 0.01
        mesh: box
      - id: mid
        posZ: -10
        scaleX: 3
        scaleY: 3
        scaleZ: 0.01
        mesh: box
      - id: far
        x: 4
        posZ: -30
        scaleX: 6
        scaleY: 6
        scaleZ: 0.01
        mesh: box
      - id: counter
        x: -40
        posZ: -30
        scaleX: 2
        scaleY: 2
        scaleZ: 0.01
        mesh: box
`

func runParallax(t *testing.T, args ...string) (clicore.ParallaxResult, parallax.Manifest) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"parallax", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("parallax %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var doc clicore.ParallaxResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("decode result: %v\n%s", err, stdout)
	}
	raw, err := os.ReadFile(doc.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var m parallax.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return doc, m
}

func writeParallaxScene(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cards.scene.yaml")
	if err := os.WriteFile(p, []byte(parallaxCardsScene), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParallaxSceneBandsFactorsAndExports(t *testing.T) {
	scenePath := writeParallaxScene(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "a")
	doc, m := runParallax(t, "-size", "64x32", "-distance", "25", "-bands", "15,30", "-plane", "10", "-device", "cpu", "-o", out, scenePath)
	if doc.Device != "cpu" || len(m.Layers) != 3 {
		t.Fatalf("device %q, %d layers", doc.Device, len(m.Layers))
	}

	// Band assignment: each card lands in the band of its depth.
	wantObjects := [][]string{{"bar", "near"}, {"mid"}, {"counter", "far"}}
	wantDepth := []float64{10, 20, 40}
	prevFactor, prevHaze := math.Inf(1), -1.0
	for i, l := range m.Layers {
		if !slices.Equal(l.Objects, wantObjects[i]) {
			t.Errorf("layer %d objects = %v, want %v", i, l.Objects, wantObjects[i])
		}
		// The cards' front faces sit 0.005 nearer than their centres.
		if math.Abs(l.MeanDepth-(wantDepth[i]-0.005)) > 0.01 {
			t.Errorf("layer %d mean depth = %v, want about %v", i, l.MeanDepth, wantDepth[i])
		}
		if want := parallax.Round6(10 / l.MeanDepth); math.Abs(l.ScrollFactor-want) > 2e-6 {
			t.Errorf("layer %d scroll factor = %v, want planeDepth/meanDepth = %v", i, l.ScrollFactor, want)
		}
		if l.ScrollFactor >= prevFactor {
			t.Errorf("layer %d scroll factor %v does not fall with depth", i, l.ScrollFactor)
		}
		if l.Haze <= prevHaze {
			t.Errorf("layer %d haze %v does not rise with depth", i, l.Haze)
		}
		prevFactor, prevHaze = l.ScrollFactor, l.Haze
	}
	if math.Abs(m.Layers[1].ScrollFactor-0.5) > 1e-3 || math.Abs(m.Layers[2].ScrollFactor-0.25) > 1e-3 {
		t.Errorf("scroll factors = %v, %v; want 0.5 and 0.25", m.Layers[1].ScrollFactor, m.Layers[2].ScrollFactor)
	}

	layers := make([]*image.NRGBA, 3)
	for i := range layers {
		layers[i], _ = clitest1.DecodeBillboardPNG(t, filepath.Join(out, m.Layers[i].File))
		if b := layers[i].Bounds(); b.Dx() != 64 || b.Dy() != 32 {
			t.Fatalf("layer %d is %v", i, b)
		}
	}
	// Alpha is 0 where the band has no geometry: the near layer is empty where the mid card is drawn, and every layer's top row is empty.
	midOnly := 0
	for i := 0; i < len(layers[1].Pix); i += 4 {
		if layers[1].Pix[i+3] == 255 && layers[0].Pix[i+3] == 0 {
			midOnly++
		}
	}
	if midOnly == 0 {
		t.Error("the mid card shows nowhere the near layer is transparent")
	}
	for k, l := range layers {
		for x := range 64 {
			if a := l.NRGBAAt(x, 0).A; a != 0 {
				t.Fatalf("layer %d top row x=%d alpha %d, want 0", k, x, a)
			}
		}
	}

	// The near layer wraps: the bar leaves the frame on the right and comes back at the left.
	near := layers[0]
	edge := 0
	for y := range 32 {
		l, r := near.NRGBAAt(0, y), near.NRGBAAt(63, y)
		if r.A > 0 {
			edge++
		}
		for _, d := range []int{int(l.R) - int(r.R), int(l.G) - int(r.G), int(l.B) - int(r.B), int(l.A) - int(r.A)} {
			if d < -24 || d > 24 {
				t.Errorf("near layer row %d: left edge %v, right edge %v", y, l, r)
			}
		}
	}
	if edge == 0 {
		t.Fatal("the bar does not reach the right edge; the wrap test checks nothing")
	}
	if s := m.Layers[0].SeamError; s == nil || *s > 0.02 {
		t.Errorf("near layer seam error = %v", s)
	}

	// Without wrapping the same edge is a hard seam.
	_, unwrapped := runParallax(t, "-size", "64x32", "-distance", "25", "-bands", "15,30", "-plane", "10", "-tile", "none", "-preview-steps", "0", "-o", filepath.Join(dir, "none"), scenePath)
	if unwrapped.Layers[0].SeamError != nil || unwrapped.Overlap != 0 {
		t.Errorf("-tile none reports a seam: %+v", unwrapped.Layers[0])
	}
	img, _ := clitest1.DecodeBillboardPNG(t, filepath.Join(dir, "none", "layer-0.png"))
	if e := parallax.SeamError(toRGBA(img)); e < 0.02 {
		t.Errorf("unwrapped near layer seam error = %v, want a visible seam", e)
	}

	// Godot reads the same scroll factors back.
	scn, err := os.ReadFile(filepath.Join(out, m.Godot))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`(?m)^\[node name="Layer(\d+)" type="Parallax2D" parent="\."\]\nscroll_scale = Vector2\(([0-9.]+), ([0-9.]+)\)\nrepeat_size = Vector2\((\d+), 0\)$`)
	found := re.FindAllStringSubmatch(string(scn), -1)
	if len(found) != 3 {
		t.Fatalf("found %d Parallax2D layers in\n%s", len(found), scn)
	}
	for j, f := range found {
		idx, _ := strconv.Atoi(f[1])
		if idx != 2-j {
			t.Errorf("Parallax2D %d is Layer%d; want farthest first", j, idx)
		}
		sx, _ := strconv.ParseFloat(f[2], 64)
		sy, _ := strconv.ParseFloat(f[3], 64)
		if math.Abs(sx-m.Layers[idx].ScrollFactor) > 1e-6 || sx != sy || f[4] != "64" {
			t.Errorf("Layer%d scroll_scale (%v, %v) repeat %s, want %v and 64", idx, sx, sy, f[4], m.Layers[idx].ScrollFactor)
		}
	}
	var unity parallax.UnitySetup
	raw, err := os.ReadFile(filepath.Join(out, m.Unity))
	if err != nil || json.Unmarshal(raw, &unity) != nil || len(unity.Layers) != 3 || unity.Layers[0].Sprite != "layer-2.png" {
		t.Errorf("unity setup %s: %v", raw, err)
	}
	if script, err := os.ReadFile(filepath.Join(out, "KilnParallax.cs")); err != nil {
		t.Error(err)
	} else {
		clitest4.CheckUnityEditorGuard(t, "KilnParallax.cs", script)
	}
	preview, _ := clitest1.DecodeBillboardPNG(t, filepath.Join(out, m.Preview))
	if b := preview.Bounds(); b.Dx() != 64 || b.Dy() != 4*32+3*2 {
		t.Errorf("preview is %v", b)
	}

	// Same inputs, same bytes.
	out2 := filepath.Join(dir, "b")
	runParallax(t, "-size", "64x32", "-distance", "25", "-bands", "15,30", "-plane", "10", "-device", "cpu", "-o", out2, scenePath)
	for _, f := range []string{"parallax.json", "layer-0.png", "layer-1.png", "layer-2.png", "preview.png", "parallax-unity.json"} {
		a, _ := os.ReadFile(filepath.Join(out, f))
		b, _ := os.ReadFile(filepath.Join(out2, f))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", f)
		}
	}
}

func TestParallaxDepthSplitCutsSpanningGeometry(t *testing.T) {
	// A floor strip running from 5 to 45 metres away spans every band; clip planes cut it. The lamp raises the camera above the floor.
	scene := `version: 4
name: Floor
layers:
  - name: main
    objects:
      - id: sun
        "y": 3
        rotX: -0.9
        light: {kind: directional}
      - id: floor
        "y": -1
        posZ: -10
        scaleX: 30
        scaleY: 0.1
        scaleZ: 40
        mesh: box
      - id: lamp
        "y": 4
        posZ: -10
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
        mesh: box
`
	p := filepath.Join(t.TempDir(), "floor.scene.yaml")
	if err := os.WriteFile(p, []byte(scene), 0o644); err != nil {
		t.Fatal(err)
	}
	_, m := runParallax(t, "-size", "64x32", "-distance", "25", "-split", "depth", "-layers", "3", "-spacing", "linear", "-tile", "none", "-preview-steps", "0", "-o", filepath.Join(t.TempDir(), "o"), p)
	if len(m.Layers) != 3 {
		t.Fatalf("%d layers", len(m.Layers))
	}
	for i, l := range m.Layers {
		if l.Coverage == 0 {
			t.Errorf("layer %d is empty; the floor spans every band", i)
		}
		if l.MeanDepth < l.Near || l.MeanDepth > l.Far {
			t.Errorf("layer %d mean depth %v outside its band %v-%v", i, l.MeanDepth, l.Near, l.Far)
		}
		if len(l.Objects) != 0 {
			t.Errorf("depth split lists objects %v", l.Objects)
		}
	}
}

// TestParallaxSplitDefaultsAndWarnings draws a scene of one deep object, which -split object puts whole into one layer, and the same object as a model file.
func TestParallaxSplitDefaultsAndWarnings(t *testing.T) {
	dir := t.TempDir()
	scene := filepath.Join(dir, "block.scene.yaml")
	if err := os.WriteFile(scene, []byte(`version: 4
name: Block
layers:
  - name: main
    objects:
      - id: sun
        "y": 3
        rotX: -0.9
        light: {kind: directional}
      - id: block
        scaleZ: 3
        rotY: 0.5
        mesh: box
`), 0o644); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(dir, "block.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", "-o", model, scene); code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s%s", code, stdout, stderr)
	}
	run := func(args ...string) (clicore.ParallaxResult, parallax.Manifest) {
		return runParallax(t, append([]string{"-size", "64x32", "-tile", "none", "-preview-steps", "0", "-o", filepath.Join(t.TempDir(), "o")}, args...)...)
	}

	doc, m := run(scene)
	if m.Split != clicore.ParallaxSplitObject {
		t.Errorf("a scene is split by %q", m.Split)
	}
	if !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeParallaxLayerEmpty && d.Severity == diag.Warning && strings.Contains(d.Message, "3 of 4") && strings.Contains(d.Fix, "-split depth")
	}) {
		t.Errorf("no warning of the three empty layers: %+v", doc.Diagnostics)
	}

	doc, m = run(model)
	if m.Split != clicore.ParallaxSplitDepth {
		t.Errorf("a model file is split by %q", m.Split)
	}
	if slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Severity != diag.Info }) {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}
	for i, l := range m.Layers {
		if l.Coverage == 0 || l.MeanDepth < l.Near || l.MeanDepth > l.Far || i > 0 && l.ScrollFactor >= m.Layers[i-1].ScrollFactor {
			t.Errorf("layer %d: %+v", i, l)
		}
	}
	if _, m = run("-split", "object", model); m.Split != clicore.ParallaxSplitObject {
		t.Errorf("-split object of a model file splits by %q", m.Split)
	}
}

// TestParallaxWarnsOfAFasterFartherLayer puts a deep object, whose front is nearer than all else, in a band behind a small one.
func TestParallaxWarnsOfAFasterFartherLayer(t *testing.T) {
	scene := filepath.Join(t.TempDir(), "deep.scene.yaml")
	if err := os.WriteFile(scene, []byte(`version: 4
name: Deep
layers:
  - name: main
    objects:
      - id: sun
        "y": 3
        rotX: -0.9
        light: {kind: directional}
      - id: deep
        x: -2
        posZ: -10
        scaleZ: 20
        mesh: box
      - id: small
        x: 2
        posZ: -4
        mesh: box
`), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, m := runParallax(t, "-size", "64x32", "-distance", "20", "-bands", "15", "-tile", "none", "-preview-steps", "0", "-o", filepath.Join(t.TempDir(), "o"), scene)
	if len(m.Layers) != 2 || m.Layers[1].ScrollFactor <= m.Layers[0].ScrollFactor {
		t.Fatalf("layers %+v do not show the case", m.Layers)
	}
	if !slices.ContainsFunc(doc.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Code == diag.CodeParallaxLayerFaster && strings.Contains(d.Message, "layer-1.png")
	}) {
		t.Errorf("no warning: %+v", doc.Diagnostics)
	}
}

func TestParallaxImageSlices(t *testing.T) {
	dir := t.TempDir()
	w, h := 96, 32
	back := image.NewRGBA(image.Rect(0, 0, w, h))
	depth := image.NewGray(image.Rect(0, 0, w/2, h/2))
	for y := range h {
		for x := range w {
			back.Set(x, y, color.RGBA{uint8(x * 2), uint8(255 - x*2), 90, 255})
		}
	}
	// White (near) for the bottom rows' left third, gray in the middle third, black (far) elsewhere; half resolution, so it is resampled.
	for y := range h / 2 {
		for x := range w / 2 {
			g := uint8(0)
			switch {
			case y >= h/4 && x < w/6:
				g = 255
			case y >= h/4 && x < w/3:
				g = 128
			}
			depth.SetGray(x, y, color.Gray{Y: g})
		}
	}
	bp, dp := filepath.Join(dir, "back.png"), filepath.Join(dir, "depth.png")
	if err := mediaexr.WritePNG(bp, back); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(dp, depth); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "o")
	_, m := runParallax(t, "-image", bp, "-depth", dp, "-near", "10", "-far", "40", "-layers", "3", "-spacing", "linear", "-bleed", "2", "-overlap", "0.25", "-o", out)
	if m.Mode != "image" || m.Width != 72 || m.Height != 32 || len(m.Layers) != 3 {
		t.Fatalf("manifest %+v", m)
	}
	// The gray band is 10 + 0.498*30 = 24.9 away, the middle band [20, 30); the near band is 10, the far 40.
	for i, want := range []float64{10, 10 + (1-128.0/255)*30, 40} {
		if math.Abs(m.Layers[i].MeanDepth-want) > 1e-3 {
			t.Errorf("layer %d mean depth = %v, want %v", i, m.Layers[i].MeanDepth, want)
		}
	}
	// The gameplay plane defaults to the nearest pixel, 10 away.
	if m.PlaneDepth != 10 || m.Layers[0].ScrollFactor != 1 || m.Layers[2].ScrollFactor != 0.25 {
		t.Errorf("plane %v, scroll factors %v and %v; want 10, 1 and 0.25", m.PlaneDepth, m.Layers[0].ScrollFactor, m.Layers[2].ScrollFactor)
	}
	near, _ := clitest1.DecodeBillboardPNG(t, filepath.Join(out, "layer-0.png"))
	far, _ := clitest1.DecodeBillboardPNG(t, filepath.Join(out, "layer-2.png"))
	if a := near.NRGBAAt(40, 2).A; a != 0 {
		t.Errorf("near layer alpha %d over the far region", a)
	}
	for i := 3; i < len(far.Pix); i += 4 {
		if far.Pix[i] != 255 {
			t.Fatalf("far layer is not opaque everywhere: alpha %d at pixel %d", far.Pix[i], i/4)
		}
	}
	if s := m.Layers[2].SeamError; s == nil || *s > 0.03 {
		t.Errorf("far layer seam error = %v", s)
	}
}

// writeParallaxBackdrop writes a w x h backdrop of vertical stripes, a different colour every column, and a depth image whose bottom half's left third is white (near), middle third gray and the rest black (far), and returns their paths.
func writeParallaxBackdrop(t *testing.T, dir string, w, h int) (string, string) {
	t.Helper()
	back := image.NewRGBA(image.Rect(0, 0, w, h))
	depth := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			back.Set(x, y, color.RGBA{uint8(x * 3), uint8(255 - x*3), uint8(40 + y*4), 255})
			g := uint8(0)
			switch {
			case y >= h/2 && x < w/3:
				g = 255
			case y >= h/2 && x < 2*w/3:
				g = 128
			}
			depth.SetGray(x, y, color.Gray{Y: g})
		}
	}
	bp, dp := filepath.Join(dir, "back.png"), filepath.Join(dir, "depth.png")
	if err := mediaexr.WritePNG(bp, back); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(dp, depth); err != nil {
		t.Fatal(err)
	}
	return bp, dp
}

// buildParallaxNSGo checks out's files with NSGo Game's asset checker and parses and builds its parallax.scene.yaml with NSGo Game's project resolver, as the game would.
func buildParallaxNSGo(t *testing.T, out string, layers int) (*sceneformat.SceneDoc, *sceneformat.BuiltScene) {
	t.Helper()
	rep, err := assetcheck.Check(os.DirFS(out))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || rep.Scenes != 1 || rep.Atlases != layers {
		t.Fatalf("game check: %d scenes, %d atlases, problems %+v", rep.Scenes, rep.Atlases, rep.Problems)
	}
	data, err := os.ReadFile(filepath.Join(out, parallax.NSGoSceneFile))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: parallax.NSGoSceneFile})
	if err != nil {
		t.Fatal(err)
	}
	built, err := sceneformat.Build(doc, project.NewResolver(os.DirFS(out)).ForScene(parallax.NSGoSceneFile))
	if err != nil {
		t.Fatal(err)
	}
	return doc, built
}

// renderParallaxLayer renders only the built scene's layer k, transparent, with the camera at x.
func renderParallaxLayer(built *sceneformat.BuiltScene, k int, x float32, w, h int) *image.RGBA {
	for i, l := range built.Layers {
		l.Visible = i == k
	}
	built.Camera.X = x
	img, _ := rendercore.Frame2D(built, rendercore.Options2D{W: w, H: h, Transparent: true})
	return img
}

// shiftDiff is the largest channel difference between got and want moved left by shift columns, wrapping.
func shiftDiff(got, want *image.RGBA, shift int) int {
	w, h := want.Rect.Dx(), want.Rect.Dy()
	worst := 0
	for y := range h {
		for x := range w {
			g := got.Pix[y*got.Stride+x*4:]
			sx := ((x+shift)%w + w) % w
			e := want.Pix[y*want.Stride+sx*4:]
			for c := range 4 {
				worst = max(worst, int(math.Abs(float64(int(g[c])-int(e[c])))))
			}
		}
	}
	return worst
}

// TestParallaxNSGoScene builds the NSGo Game scene kiln parallax writes with NSGo Game, checks its layers' order, factors and repeat, and renders it with NSGo Game's canvas rasterizer: at the camera's rest each layer shows its PNG as it is, and panning the camera moves each layer by its scroll factor times the pan, the near one most, the repeating far one still covering the whole view.
func TestParallaxNSGoScene(t *testing.T) {
	dir := t.TempDir()
	bp, dp := writeParallaxBackdrop(t, dir, 80, 32)
	out := filepath.Join(dir, "o")
	doc, m := runParallax(t, "-image", bp, "-depth", dp, "-near", "10", "-far", "40", "-layers", "3", "-spacing", "linear", "-overlap", "0.2", "-preview-steps", "0", "-o", out)
	if m.Width != 64 || m.Height != 32 || len(m.Layers) != 3 || m.NSGo != parallax.NSGoSceneFile {
		t.Fatalf("manifest %dx%d, %d layers, nsgo %q", m.Width, m.Height, len(m.Layers), m.NSGo)
	}
	for _, f := range []string{parallax.NSGoSceneFile, "layer-0.nsgo.json", "layer-1.nsgo.json", "layer-2.nsgo.json"} {
		if !slices.Contains(doc.Files, filepath.Join(out, f)) {
			t.Errorf("files %v miss %s", doc.Files, f)
		}
	}
	sd, built := buildParallaxNSGo(t, out, 3)
	if sd.VirtualWidth != 64 || sd.VirtualHeight != 32 || sd.Camera == nil || len(sd.Layers) != 3 || len(built.Layers) != 3 {
		t.Fatalf("scene %vx%v, camera %v, %d layers", sd.VirtualWidth, sd.VirtualHeight, sd.Camera, len(sd.Layers))
	}
	// Farthest first, each scrolling at its factor on both axes and repeating every layer width.
	for j, bl := range built.Layers {
		ml := m.Layers[2-j]
		f := float32(ml.ScrollFactor)
		if bl.Name != "layer-"+strconv.Itoa(2-j) || sd.Layers[j].Order != j || bl.ParallaxX != f || bl.ParallaxY != f || !bl.RepeatX || bl.RepeatWidth != 64 || bl.RepeatY || len(sd.Layers[j].Objects) != 1 {
			t.Errorf("layer %d: %+v, want layer-%d at order %d with factor %v repeating every 64 as one sprite", j, sd.Layers[j], 2-j, j, f)
		}
	}
	if !(m.Layers[0].ScrollFactor > m.Layers[1].ScrollFactor && m.Layers[1].ScrollFactor > m.Layers[2].ScrollFactor) {
		t.Fatalf("scroll factors %v, %v, %v do not fall with depth", m.Layers[0].ScrollFactor, m.Layers[1].ScrollFactor, m.Layers[2].ScrollFactor)
	}

	pngs := make([]*image.RGBA, 3)
	for i := range pngs {
		img, _ := clitest1.DecodeBillboardPNG(t, filepath.Join(out, m.Layers[i].File))
		pngs[i] = toRGBA(img)
	}
	const pan = 24
	shifts := make([]int, 3)
	for j := range built.Layers {
		i := 2 - j
		if d := shiftDiff(renderParallaxLayer(built, j, 0, 64, 32), pngs[i], 0); d > 2 {
			t.Errorf("layer-%d at rest differs from its PNG by %d", i, d)
		}
		moved := renderParallaxLayer(built, j, pan, 64, 32)
		best, bestDiff := 0, math.MaxInt
		for s := range 64 {
			if d := shiftDiff(moved, pngs[i], s); d < bestDiff {
				best, bestDiff = s, d
			}
		}
		want := m.Layers[i].ScrollFactor * pan
		if math.Abs(float64(best)-want) > 1 {
			t.Errorf("layer-%d moved %d pixels for a pan of %d, want its factor %v times that, %.3g", i, best, pan, m.Layers[i].ScrollFactor, want)
		}
		shifts[i] = best
		if i == 2 {
			// The far layer is opaque everywhere; NSGo Game's repeat must leave no column of the view empty.
			for p := 3; p < len(moved.Pix); p += 4 {
				if moved.Pix[p] != 255 {
					t.Fatalf("far layer alpha %d at pixel %d after the pan, want the repeat to cover the view", moved.Pix[p], p/4)
				}
			}
		}
	}
	if !(shifts[0] > shifts[1] && shifts[1] > shifts[2]) {
		t.Errorf("pan moved the layers %v pixels, nearest first; want the near layer to move most", shifts)
	}

	// -tile none writes the same scene without repeat, each layer one sprite.
	out2 := filepath.Join(dir, "none")
	runParallax(t, "-image", bp, "-depth", dp, "-near", "10", "-far", "40", "-layers", "3", "-spacing", "linear", "-tile", "none", "-preview-steps", "0", "-o", out2)
	sd2, built2 := buildParallaxNSGo(t, out2, 3)
	for j, l := range sd2.Layers {
		if l.RepeatX || l.RepeatWidth != 0 || len(l.Objects) != 1 {
			t.Errorf("-tile none layer %d repeats (%v, %v) or has %d objects", j, l.RepeatX, l.RepeatWidth, len(l.Objects))
		}
	}
	img, _ := clitest1.DecodeBillboardPNG(t, filepath.Join(out2, "layer-2.png"))
	if d := shiftDiff(renderParallaxLayer(built2, 0, 0, 80, 32), toRGBA(img), 0); d > 2 {
		t.Errorf("-tile none far layer at rest differs from its PNG by %d", d)
	}
}

func toRGBA(img *image.NRGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
		for x := img.Rect.Min.X; x < img.Rect.Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out
}
