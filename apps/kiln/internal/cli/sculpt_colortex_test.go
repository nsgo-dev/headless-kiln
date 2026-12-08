package cli

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// twoToneLegYAML is a chunky boned leg whose thigh is red and whose shin and foot are blue, the foot in its own material, so the colours blend across the knee.
const twoToneLegYAML = `version: 1
name: leg
resolution: 32
smoothness: 0.05
skinBlend: 0.08
materials:
  - name: boot
    roughness: 0.4
bones:
  - name: hip
    head: [0, 1.0, 0]
    tail: [0, 0.55, 0]
  - name: knee
    parent: hip
    head: [0, 0.55, 0]
    tail: [0, 0.1, 0]
  - name: ankle
    parent: knee
    head: [0, 0.1, 0]
    tail: [0, 0.0, 0.15]
primitives:
  - shape: capsule
    a: [0, 1.0, 0]
    b: [0, 0.55, 0]
    radius: 0.15
    radiusB: 0.13
    color: '#d03020'
    bone: hip
  - shape: capsule
    a: [0, 0.55, 0]
    b: [0, 0.1, 0]
    radius: 0.13
    radiusB: 0.1
    color: '#2040d0'
    bone: knee
  - shape: ellipsoid
    pos: [0, 0.05, 0.06]
    radii: [0.1, 0.07, 0.16]
    color: '#2040d0'
    material: boot
    bone: ankle
`

// twoToneScene frames leg.glb from the front, close enough for the leg to cover many pixels of a small render.
const twoToneScene = `version: 4
name: Leg
layers:
  - name: stage
    objects:
      - id: view
        "y": 0.55
        posZ: 2
        camera:
          fov: 45
          current: true
      - id: key
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: hero
        model: leg.glb
      - id: goal
        "y": 0.35
        posZ: 0.45
`

// sculptIn runs kiln sculpt on body, written to dir/name.sculpt.yaml, with flags, and returns the result and the bytes written to out.
func sculptIn(t *testing.T, dir, name, body, out string, flags ...string) (sculptResult, []byte) {
	t.Helper()
	in := filepath.Join(dir, name+".sculpt.yaml")
	writeFile(t, in, body)
	code, st, stderr := runCapture(t, append([]string{"sculpt", in, "-o", out, "-json"}, flags...)...)
	if code != ExitOK {
		t.Fatalf("kiln sculpt %v: exit %d, stdout=%s stderr=%s", flags, code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return sr, data
}

// toneCounts renders a frame of the scene in dir with a transparent background and counts the drawn pixels, the clearly red and clearly blue ones, and the red and blue ones in the top and bottom thirds of the drawn rows.
type toneCounts struct {
	drawn, red, blue      int
	topRed, topBlue       int
	bottomRed, bottomBlue int
	minY, maxY            int
}

func renderTones(t *testing.T, scenePath string, args ...string) toneCounts {
	t.Helper()
	out := filepath.Join(filepath.Dir(scenePath), "frame.png")
	code, st, stderr := runCapture(t, append([]string{"render", scenePath, "-size", "96x96", "-transparent", "-o", out}, args...)...)
	if code != ExitOK {
		t.Fatalf("render %v: exit %d\n%s\n%s", args, code, st, stderr)
	}
	img := decodePNGFile(t, out)
	tc := toneCounts{minY: -1}
	tone := func(x, y int) (drawn, red, blue bool) {
		o := img.PixOffset(x, y)
		r, g, b, a := int(img.Pix[o]), int(img.Pix[o+1]), int(img.Pix[o+2]), int(img.Pix[o+3])
		if a < 200 {
			return false, false, false
		}
		return true, r > b+40 && r > g+20, b > r+40 && b > g+20
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if d, _, _ := tone(x, y); d {
				if tc.minY < 0 {
					tc.minY = y
				}
				tc.maxY = y
			}
		}
	}
	third := (tc.maxY - tc.minY + 1) / 3
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			d, r, bl := tone(x, y)
			if !d {
				continue
			}
			tc.drawn++
			tc.red += btoi(r)
			tc.blue += btoi(bl)
			if y < tc.minY+third {
				tc.topRed += btoi(r)
				tc.topBlue += btoi(bl)
			}
			if y > tc.maxY-third {
				tc.bottomRed += btoi(r)
				tc.bottomBlue += btoi(bl)
			}
		}
	}
	return tc
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestSculptColorTextureCLI checks -color-texture on a red-and-blue boned leg: auto bakes the colours into one shared base-colour texture (every primitive has TEXCOORD_0, no COLOR_0, and its material samples the texture with a white base colour), -json reports the texture, two runs write the same bytes, and kiln render draws the thigh red and the shin blue at rest and keeps both colours while an ik track bends the leg, where -color-texture off draws it white and warns with sculpt-skin-colors.
func TestSculptColorTextureCLI(t *testing.T) {
	dir := t.TempDir()
	autoDir, offDir := filepath.Join(dir, "auto"), filepath.Join(dir, "off")
	for _, d := range []string{autoDir, offDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sr, glb := sculptIn(t, autoDir, "leg", twoToneLegYAML, filepath.Join(autoDir, "leg.glb"))
	for _, d := range sr.Diagnostics {
		if d.Severity != diag.Info {
			t.Errorf("unexpected %s", d.String())
		}
	}
	if sr.ColorTexture == nil || sr.ColorTexture.Size != 512 || sr.ColorTexture.Coverage <= 0.05 || sr.ColorTexture.Coverage >= 1 {
		t.Fatalf("colorTexture = %+v, want auto to bake 512 texels with real coverage", sr.ColorTexture)
	}
	if sr.VertexColors || len(sr.Materials) != 2 || len(sr.Bones) != 3 || sr.UVCharts == 0 {
		t.Errorf("vertexColors %v, materials %+v, %d bones, %d UV charts; want the colours baked, two materials, three bones and unwrapped charts", sr.VertexColors, sr.Materials, len(sr.Bones), sr.UVCharts)
	}
	gdoc, err := gltf.LoadFS(os.DirFS(autoDir), "leg.glb")
	if err != nil {
		t.Fatal(err)
	}
	prims, texture := 0, -1
	for _, m := range gdoc.Meshes {
		for _, p := range m.Primitives {
			prims++
			if p.Colors0 != nil || len(p.TexCoords0) != len(p.Positions) || len(p.Joints0) != len(p.Positions) {
				t.Errorf("primitive %d: %d COLOR_0, %d TEXCOORD_0, %d JOINTS_0 for %d vertices; want no colours and UVs and joints on every vertex", prims, len(p.Colors0), len(p.TexCoords0), len(p.Joints0), len(p.Positions))
			}
			mat := gdoc.Materials[p.Material]
			if mat.BaseColorTexture == nil {
				t.Fatalf("primitive %d's material %q has no baseColorTexture", prims, mat.Name)
			}
			if texture >= 0 && mat.BaseColorTexture.TextureIndex != texture {
				t.Errorf("primitive %d samples texture %d, want the shared texture %d", prims, mat.BaseColorTexture.TextureIndex, texture)
			}
			texture = mat.BaseColorTexture.TextureIndex
			if f := mat.BaseColorFactor; f != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
				t.Errorf("material %q base colour factor %v, want white", mat.Name, f)
			}
		}
	}
	if prims != 2 || len(gdoc.Images) != 1 {
		t.Errorf("%d primitives and %d images, want one primitive per material and one shared image", prims, len(gdoc.Images))
	}
	if _, again := sculptIn(t, autoDir, "leg", twoToneLegYAML, filepath.Join(autoDir, "leg2.glb")); !bytes.Equal(glb, again) {
		t.Error("the baked sculpt differs between runs")
	}

	off, _ := sculptIn(t, offDir, "leg", twoToneLegYAML, filepath.Join(offDir, "leg.glb"), "-color-texture", "off")
	warned := false
	for _, d := range off.Diagnostics {
		if d.Code == diag.CodeSculptSkinColors {
			warned = d.Severity == diag.Warning && d.Stage == diag.StageExport && d.Object == "leg" && strings.Contains(d.Fix, "-color-texture")
		}
	}
	if !warned || off.ColorTexture != nil || !off.VertexColors {
		t.Errorf("off: diagnostics %+v, colorTexture %+v, vertexColors %v; want a sculpt-skin-colors warning and the vertex colours kept", off.Diagnostics, off.ColorTexture, off.VertexColors)
	}

	// At rest the thigh, the top of the drawn leg, is red and the shin below it blue; baked, both survive the ik pose too.
	cut := filepath.Join(autoDir, "kick.cutscene.yaml")
	for _, d := range []string{autoDir, offDir} {
		writeFile(t, filepath.Join(d, "leg.scene.yaml"), twoToneScene)
	}
	writeFile(t, cut, legCutscene)
	rest := renderTones(t, filepath.Join(autoDir, "leg.scene.yaml"))
	if rest.drawn < 300 || rest.topRed < rest.drawn/12 || rest.topRed < 4*rest.topBlue || rest.bottomBlue < rest.drawn/12 || rest.bottomBlue < 4*rest.bottomRed {
		t.Errorf("rest render tones %+v: want a red top third and a blue bottom third", rest)
	}
	posed := renderTones(t, filepath.Join(autoDir, "leg.scene.yaml"), "-anim", cut, "-fps", "12", "-frame", "12")
	if posed.red < posed.drawn/8 || posed.blue < posed.drawn/8 {
		t.Errorf("posed render tones %+v: want both colours while the ik track bends the leg", posed)
	}
	white := renderTones(t, filepath.Join(offDir, "leg.scene.yaml"))
	if white.drawn < 300 || white.red+white.blue > white.drawn/20 {
		t.Errorf("-color-texture off render tones %+v: want the white base colour NSGo Game draws a skinned part in", white)
	}
}

// ringSculptYAML is 48 small spheres on a ring in four rows, each a different colour from its neighbours, whose smooth surface unwraps into a few hundred charts, more than a 64-texel texture holds with room between them.
func ringSculptYAML() string {
	var b strings.Builder
	b.WriteString("version: 1\nname: ring\nresolution: 48\nsmoothness: 0.08\nprimitives:\n")
	colors := []string{"#ff0000", "#00ff00", "#0000ff", "#ffff00"}
	for i := range 12 {
		a := float64(i) * math.Pi / 6
		for row := range 4 {
			fmt.Fprintf(&b, "  - shape: sphere\n    pos: [%.3f, %.3f, %.3f]\n    radius: 0.14\n    color: '%s'\n", 0.4*math.Cos(a), 0.25*float64(row), 0.4*math.Sin(a), colors[(i+row)%4])
		}
	}
	return b.String()
}

// TestSculptColorTextureUnchanged checks that auto leaves the sculpts it does not bake byte-identical to -color-texture off: an unboned sculpt with two colours and a boned sculpt with one; that an explicit size bakes an unboned sculpt's colours at that size; that an explicit size on a one-colour sculpt unwraps its UVs and reports, as info, that it baked nothing; and that a size too small for a sculpt's charts is refused with sculpt-color-texture-size.
func TestSculptColorTextureUnchanged(t *testing.T) {
	dir := t.TempDir()
	unboned := twoToneLegYAML[:strings.Index(twoToneLegYAML, "bones:\n")] + twoToneLegYAML[strings.Index(twoToneLegYAML, "primitives:\n"):]
	unboned = strings.ReplaceAll(unboned, "    bone: hip\n", "")
	unboned = strings.ReplaceAll(unboned, "    bone: knee\n", "")
	unboned = strings.ReplaceAll(unboned, "    bone: ankle\n", "")
	oneColor := strings.ReplaceAll(twoToneLegYAML, "'#2040d0'", "'#d03020'")
	for _, c := range []struct{ name, body string }{{"unboned", unboned}, {"onecolor", oneColor}} {
		a, ab := sculptIn(t, dir, c.name, c.body, filepath.Join(dir, c.name+"-auto.glb"))
		o, ob := sculptIn(t, dir, c.name, c.body, filepath.Join(dir, c.name+"-off.glb"), "-color-texture", "off")
		if !bytes.Equal(ab, ob) || a.ColorTexture != nil || o.ColorTexture != nil {
			t.Errorf("%s: auto and off differ (colorTexture %+v, %+v)", c.name, a.ColorTexture, o.ColorTexture)
		}
		for _, d := range append(a.Diagnostics, o.Diagnostics...) {
			if d.Code == diag.CodeSculptSkinColors {
				t.Errorf("%s: unexpected %s", c.name, d.String())
			}
		}
	}

	sized, _ := sculptIn(t, dir, "unboned", unboned, filepath.Join(dir, "unboned-64.glb"), "-color-texture", "64")
	if sized.ColorTexture == nil || sized.ColorTexture.Size != 64 || sized.VertexColors {
		t.Errorf("explicit -color-texture 64: colorTexture %+v, vertexColors %v", sized.ColorTexture, sized.VertexColors)
	}
	gdoc, err := gltf.LoadFS(os.DirFS(dir), "unboned-64.glb")
	if err != nil {
		t.Fatal(err)
	}
	img, err := gdoc.DecodeImage(gdoc.Textures[gdoc.Materials[gdoc.Meshes[0].Primitives[0].Material].BaseColorTexture.TextureIndex].ImageIndex())
	if err != nil || img.Bounds() != image.Rect(0, 0, 64, 64) {
		t.Errorf("baked image bounds %v (error %v), want 64x64", img.Bounds(), err)
	}

	// An explicit size on a one-colour sculpt bakes nothing, says so, and still unwraps the UVs it promises.
	one, _ := sculptIn(t, dir, "onecolor", oneColor, filepath.Join(dir, "onecolor-256.glb"), "-color-texture", "256")
	skipped := false
	for _, d := range one.Diagnostics {
		skipped = skipped || (d.Code == diag.CodeSculptColorTextureSkipped && d.Severity == diag.Info && d.Object == "leg")
	}
	if !skipped || one.ColorTexture != nil || one.UVCharts == 0 || !one.OK {
		t.Errorf("one colour, -color-texture 256: ok %v, diagnostics %+v, colorTexture %+v, %d UV charts; want an info sculpt-color-texture-skipped, no texture and unwrapped UVs", one.OK, one.Diagnostics, one.ColorTexture, one.UVCharts)
	}

	// A texture too small for the sculpt's charts with room between them is refused, and auto grows past 512 rather than refusing.
	ring := filepath.Join(dir, "ring.sculpt.yaml")
	writeFile(t, ring, ringSculptYAML())
	ringOut := filepath.Join(dir, "ring-64.glb")
	code, st, stderr := runCapture(t, "sculpt", ring, "-o", ringOut, "-color-texture", "64", "-json")
	var small sculptResult
	decodeOne(t, st, &small)
	refused := false
	for _, d := range small.Diagnostics {
		refused = refused || (d.Code == diag.CodeSculptColorTextureSize && d.Severity == diag.Error && strings.Contains(d.Fix, "-color-texture"))
	}
	if code != ExitFailed || !refused || small.OK {
		t.Errorf("-color-texture 64 on a many-chart sculpt: exit %d, diagnostics %+v, stderr %s; want a sculpt-color-texture-size error", code, small.Diagnostics, stderr)
	}
	if _, err := os.Stat(ringOut); !os.IsNotExist(err) {
		t.Errorf("the refused sculpt wrote %s (stat error %v)", ringOut, err)
	}

	in := filepath.Join(dir, "unboned.sculpt.yaml")
	for _, args := range [][]string{{"-color-texture", "100"}, {"-color-texture", "4096"}, {"-color-texture", "big"}, {"-color-texture", "256", "-o", filepath.Join(dir, "x.obj")}} {
		if code, _, _ := runCapture(t, append([]string{"sculpt", in}, args...)...); code != ExitUsage {
			t.Errorf("sculpt %v: exit %d, want a usage error", args, code)
		}
	}
}

// crispEyeYAML is a head with a beak and two eyes joined by smooth unions, the colour edges crisp through colorBlend: the document's 0, and the beak's own 3 mm.
const crispEyeYAML = `version: 1
name: head
resolution: 64
smoothness: 0.04
colorBlend: 0
mirror: x
color: '#f2efe6'
primitives:
  - shape: sphere
    pos: [0, 0.3, 0]
    radius: 0.2
  - shape: tube
    color: '#e8a020'
    colorBlend: 0.003
    points:
      - pos: [0, 0.3, 0.15]
        radius: 0.05
      - pos: [0, 0.27, 0.32]
        radius: 0.01
  - shape: sphere
    pos: [0.08, 0.37, 0.15]
    radius: 0.04
    color: '#101010'
`

// TestSculptColorBlendCLI checks kiln sculpt on a sculpt with colorBlend: -json reports the colour texture's field sampling, two runs write the same .glb bytes, and the same file without colorBlend gives the same mesh, since colorBlend changes no geometry.
func TestSculptColorBlendCLI(t *testing.T) {
	dir := t.TempDir()
	a, ab := sculptIn(t, dir, "head", crispEyeYAML, filepath.Join(dir, "a.glb"), "-color-texture", "256", "-target-tris", "1500")
	_, bb := sculptIn(t, dir, "head", crispEyeYAML, filepath.Join(dir, "b.glb"), "-color-texture", "256", "-target-tris", "1500")
	if a.ColorTexture == nil || a.ColorTexture.Sampling != "field" || a.ColorTexture.Size != 256 || a.VertexColors {
		t.Errorf("colorTexture %+v, vertexColors %v; want a 256-texel texture sampled from the field", a.ColorTexture, a.VertexColors)
	}
	if !bytes.Equal(ab, bb) {
		t.Error("two runs of the same sculpt wrote different .glb bytes")
	}
	smooth := strings.ReplaceAll(strings.ReplaceAll(crispEyeYAML, "colorBlend: 0\n", ""), "    colorBlend: 0.003\n", "")
	c, _ := sculptIn(t, dir, "smooth", smooth, filepath.Join(dir, "c.glb"), "-color-texture", "256", "-target-tris", "1500")
	if c.Triangles != a.Triangles || c.Vertices != a.Vertices || c.SampledTriangles != a.SampledTriangles {
		t.Errorf("without colorBlend: %d triangles, %d vertices, %d sampled; with: %d, %d, %d; want the same mesh", c.Triangles, c.Vertices, c.SampledTriangles, a.Triangles, a.Vertices, a.SampledTriangles)
	}
}
