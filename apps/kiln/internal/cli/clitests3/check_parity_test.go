package clitests3

import (
	"image"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// detachedTubeSculpt has a tube standing off the body, which kiln sculpt reports as a sculpt-fragment.
const detachedTubeSculpt = `version: 1
name: o
resolution: 48
primitives:
  - name: body
    shape: sphere
    pos: [0, 0, 0]
    radius: 0.4
  - name: whisker
    shape: tube
    points:
      - {pos: [0.55, 0, 0], radius: 0.05}
      - {pos: [0.9, 0.1, 0], radius: 0.05}
`

// intersectingBracketCAD has a rib sunk into the upright, which kiln cad -critique reports as intersecting parts.
const intersectingBracketCAD = `version: 1
units: mm
params: {w: 60, t: 5, h: 40}
materials: {alu: {color: '#b0b8c0', metallic: 0.8, roughness: 0.35}}
parts:
  - name: base
    material: alu
    primitive: box
    size: [w, t, 30]
  - name: upright
    material: alu
    primitive: box
    size: [w, h, t]
    on: base
    align: {target: base, z: min}
  - name: rib
    material: alu
    primitive: extrude2d
    profile: [[0,0],[20,0],[0,20]]
    height: t
    on: base
`

// TestCheckModelReportsBuildFindings checks that kiln check on a sculpt or CAD file reports every finding its build command does, with kiln cad's critique always on.
func TestCheckModelReportsBuildFindings(t *testing.T) {
	dir := t.TempDir()
	for _, tmpl := range []string{"sculpt", "cad"} {
		if code, _, stderr := clitest1.RunCapture(t, "init", "-template", tmpl, filepath.Join(dir, tmpl)); code != clicore.ExitOK {
			t.Fatalf("init %s: %s", tmpl, stderr)
		}
	}
	cases := []struct {
		file  string
		build []string
		want  string // a code check must report, or ""
	}{
		{filepath.Join(dir, "sculpt", "creature.sculpt.yaml"), []string{"sculpt"}, ""},
		{clitest1.WriteTestFile(t, filepath.Join(dir, "tube.sculpt.yaml"), detachedTubeSculpt), []string{"sculpt"}, diag.CodeSculptFragment},
		{filepath.Join(dir, "cad", "part.cad.yaml"), []string{"cad", "-critique"}, ""},
		{clitest1.WriteTestFile(t, filepath.Join(dir, "bracket.cad.yaml"), intersectingBracketCAD), []string{"cad", "-critique"}, diag.CodeCADGeometry},
	}
	for _, tc := range cases {
		t.Run(filepath.Base(tc.file), func(t *testing.T) {
			args := append(append([]string{}, tc.build...), "-json", "-o", filepath.Join(t.TempDir(), "out.glb"), tc.file)
			_, stdout, stderr := clitest1.RunCapture(t, args...)
			var built clicore.JSONResult
			clitest1.DecodeOne(t, stdout, &built)
			_, stdout, _ = clitest1.RunCapture(t, "check", tc.file, "-json")
			var checked clicore.JSONResult
			clitest1.DecodeOne(t, stdout, &checked)
			// The messages' measurements can differ: check reads the surface before kiln sculpt's smoothing and triangles budget. So can the severity: kiln check only notes the parts seated in one another that kiln cad -critique warns of.
			key := func(d diag.Diagnostic) string {
				return strings.Join([]string{d.Code, d.Field, d.Object, strconv.Itoa(d.Line)}, "|")
			}
			have := map[string]bool{}
			for _, d := range checked.Diagnostics {
				have[key(d)] = true
			}
			for _, d := range built.Diagnostics {
				if !have[key(d)] {
					t.Errorf("check misses %s's %+v\ncheck: %+v\n%s", tc.build[0], d, checked.Diagnostics, stderr)
				}
			}
			if tc.want != "" && !clitest2.HasDiagCode(checked.Diagnostics, tc.want) {
				t.Errorf("check diagnostics = %+v, want %s", checked.Diagnostics, tc.want)
			}
		})
	}
}

// TestCheckCADReportsIntersectingParts checks that kiln check names the parts of a CAD file that intersect without -critique.
func TestCheckCADReportsIntersectingParts(t *testing.T) {
	path := clitest1.WriteTestFile(t, filepath.Join(t.TempDir(), "bracket.cad.yaml"), intersectingBracketCAD)
	_, stdout, stderr := clitest1.RunCapture(t, "check", path, "-full")
	if !strings.Contains(stdout+stderr, `parts "upright" and "rib" intersect`) {
		t.Fatalf("check output:\n%s%s\nwant the upright and rib intersection", stdout, stderr)
	}
}

// TestModelFileDiagnosticsNameTheModel checks that a broken model file's diagnostics name the model, not the scene kiln wraps it in, and that a glTF missing a file it references names that file.
func TestModelFileDiagnosticsNameTheModel(t *testing.T) {
	dir := t.TempDir()
	junk := clitest1.WriteTestFile(t, filepath.Join(dir, "junk.glb"), "hello\n")
	_, stdout, _ := clitest1.RunCapture(t, "check", junk, "-json")
	var doc clicore.JSONResult
	clitest1.DecodeOne(t, stdout, &doc)
	if len(doc.Diagnostics) == 0 {
		t.Fatal("check junk.glb reported nothing")
	}
	for _, d := range doc.Diagnostics {
		if d.File != junk || d.Code == diag.CodeObjectSkipped || d.Line != 0 {
			t.Errorf("diagnostic %+v, want it on %s with no wrapper line and no object-skipped", d, junk)
		}
	}

	gltf := clitest1.WriteTestFile(t, filepath.Join(dir, "tri.gltf"), `{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0}],
"meshes":[{"primitives":[{"attributes":{"POSITION":0}}]}],
"accessors":[{"bufferView":0,"componentType":5126,"count":3,"type":"VEC3","min":[0,0,0],"max":[1,1,0]}],
"bufferViews":[{"buffer":0,"byteLength":36}],"buffers":[{"uri":"tri.bin","byteLength":36}]}`)
	_, stdout, _ = clitest1.RunCapture(t, "check", gltf, "-json")
	doc = clicore.JSONResult{}
	clitest1.DecodeOne(t, stdout, &doc)
	var found bool
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeMissingAsset {
			found = true
			if !strings.Contains(d.Message, `references "tri.bin"`) || d.File != gltf {
				t.Errorf("missing-asset = %+v, want it on %s naming tri.bin", d, gltf)
			}
		}
	}
	if !found {
		t.Errorf("diagnostics = %+v, want missing-asset", doc.Diagnostics)
	}
}

const unlitSceneYAML = `version: 4
name: Unlit
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3
        camera:
          fov: 40
          current: true
      - id: box
        csg:
          shape: box
          size: [1, 1, 1]
`

// darkSceneYAML has a light of zero intensity and a wall filling the view, so the render is black although it draws.
const darkSceneYAML = `version: 4
name: Dark
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3
        camera:
          fov: 40
          current: true
      - id: sun
        light:
          kind: directional
          intensity: 0
      - id: wall
        csg:
          shape: box
          size: [20, 20, 1]
`

// TestRenderWarnsUnlitScenes checks that a lit render of a scene with no lights warns no-lights, as kiln check does, unless -studio lights it or the shading ignores lights, and that a render that drew something but came out black warns blank-render.
func TestRenderWarnsUnlitScenes(t *testing.T) {
	dir := t.TempDir()
	unlit := clitest1.WriteTestFile(t, filepath.Join(dir, "unlit.scene.yaml"), unlitSceneYAML)
	dark := clitest1.WriteTestFile(t, filepath.Join(dir, "dark.scene.yaml"), darkSceneYAML)
	cases := []struct {
		args []string
		want map[string]bool
	}{
		{[]string{"render", unlit}, map[string]bool{diag.CodeNoLights: true}},
		{[]string{"render", unlit, "-studio"}, map[string]bool{}},
		{[]string{"render", unlit, "-shading", "normal"}, map[string]bool{}},
		{[]string{"views", unlit}, map[string]bool{diag.CodeNoLights: true}},
		{[]string{"turntable", unlit, "-frames", "2"}, map[string]bool{diag.CodeNoLights: true}},
		{[]string{"render", dark}, map[string]bool{diag.CodeBlankRender: true}},
	}
	for i, tc := range cases {
		out := filepath.Join(dir, "out", strings.Repeat("x", i+1))
		if tc.args[0] == "render" || tc.args[0] == "views" {
			out += ".png"
		}
		args := append(append([]string{}, tc.args...), "-size", "64x36", "-json", "-o", out)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s%s", tc.args, code, stdout, stderr)
		}
		var doc clicore.JSONResult
		clitest1.DecodeOne(t, stdout, &doc)
		got := map[string]bool{}
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeNoLights || d.Code == diag.CodeBlankRender {
				got[d.Code] = true
			}
		}
		if len(got) != len(tc.want) {
			t.Errorf("%v: diagnostics = %+v, want %v", tc.args[1:], doc.Diagnostics, tc.want)
			continue
		}
		for c := range tc.want {
			if !got[c] {
				t.Errorf("%v: diagnostics = %+v, want %v", tc.args[1:], doc.Diagnostics, tc.want)
			}
		}
	}
}

// TestBlankImage checks the image-level test behind blank-render: nearly black, one colour, transparent pixels left out, and an ordinary image passing.
func TestBlankImage(t *testing.T) {
	fill := func(c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 20, 10))
		for y := range 10 {
			for x := range 20 {
				img.SetRGBA(x, y, c)
			}
		}
		return img
	}
	black := fill(color.RGBA{3, 4, 5, 255})
	if why, ok := clicore.BlankImage(black); !ok || why != "nearly black" {
		t.Errorf("black: %q %v", why, ok)
	}
	grey := fill(color.RGBA{120, 120, 120, 255})
	grey.SetRGBA(0, 0, color.RGBA{121, 119, 120, 255})
	if why, ok := clicore.BlankImage(grey); !ok || !strings.HasPrefix(why, "a single colour") {
		t.Errorf("grey: %q %v", why, ok)
	}
	clear := fill(color.RGBA{})
	if _, ok := clicore.BlankImage(clear); ok {
		t.Error("fully transparent image counted as blank")
	}
	shape := fill(color.RGBA{})
	for x := range 10 {
		shape.SetRGBA(x, 5, color.RGBA{200, 50, 20, 255})
	}
	shape.SetRGBA(15, 5, color.RGBA{20, 50, 200, 255})
	if why, ok := clicore.BlankImage(shape); ok {
		t.Errorf("drawn shape counted as blank: %q", why)
	}
}
