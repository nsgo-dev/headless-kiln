package clitests2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestInitAndCADPipeline(t *testing.T) {
	dir := t.TempDir()

	// 1. kiln init -template cad
	code, stdout, stderr := clitest1.RunApp(t, nil, "init", dir, "-template", "cad", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln init -template cad failed (%d): %s\n%s", code, stdout, stderr)
	}
	var initDoc clirestored.InitResult
	clitest1.DecodeOne(t, stdout, &initDoc)
	if !initDoc.OK || initDoc.CAD == "" {
		t.Fatalf("init result missing cad path: %+v", initDoc)
	}
	if _, err := os.Stat(initDoc.CAD); err != nil {
		t.Fatalf("starter cad file missing: %v", err)
	}

	// 2. kiln cad -> .glb with -unwrap-uv, -preview, -json
	glbPath := filepath.Join(dir, "part.glb")
	prevPath := filepath.Join(dir, "preview.png")
	code, stdout, stderr = clitest1.RunApp(t, nil, "cad", initDoc.CAD, "-o", glbPath, "-unwrap-uv", "-preview", prevPath, "-size", "64x64", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln cad failed (%d): %s\n%s", code, stdout, stderr)
	}
	var cadDoc clicore.CadResult
	clitest1.DecodeOne(t, stdout, &cadDoc)
	if !cadDoc.OK || !cadDoc.Watertight || cadDoc.Triangles == 0 || len(cadDoc.Parts) < 4 {
		t.Fatalf("unexpected cadResult: %+v", cadDoc)
	}
	if cadDoc.UVCharts == 0 {
		t.Fatalf("expected UV charts with -unwrap-uv, got 0")
	}
	for name, topo := range cadDoc.Topology {
		if !topo.Watertight || topo.BoundaryEdges != 0 || topo.NonManifoldEdges != 0 {
			t.Fatalf("part %q failed kiln AnalyzeTopology: %+v", name, topo)
		}
	}
	if _, err := os.Stat(prevPath); err != nil {
		t.Fatalf("preview png missing: %v", err)
	}

	// 3. Determinism: running kiln cad twice produces byte-identical .glb.
	glbBytes1, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatal(err)
	}
	glbPath2 := filepath.Join(dir, "part2.glb")
	code, stdout, stderr = clitest1.RunApp(t, nil, "cad", initDoc.CAD, "-o", glbPath2, "-unwrap-uv", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("second kiln cad failed (%d): %s\n%s", code, stdout, stderr)
	}
	glbBytes2, err := os.ReadFile(glbPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(glbBytes1, glbBytes2) {
		t.Fatalf("kiln cad .glb output is not deterministic (%d vs %d bytes)", len(glbBytes1), len(glbBytes2))
	}

	// 4. Export .obj and .stl as well.
	for _, ext := range []string{".obj", ".stl"} {
		outPath := filepath.Join(dir, "part"+ext)
		code, stdout, stderr = clitest1.RunApp(t, nil, "cad", initDoc.CAD, "-o", outPath, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln cad %s failed (%d): %s\n%s", ext, code, stdout, stderr)
		}
		var r clicore.CadResult
		clitest1.DecodeOne(t, stdout, &r)
		if !r.OK || r.Bytes == 0 {
			t.Fatalf("kiln cad %s empty output: %+v", ext, r)
		}
	}

	// 5. Integration: kiln import -> kiln check -> kiln inspect -topology -> kiln render -> kiln views
	scenePath := filepath.Join(dir, "imported.scene.yaml")
	code, stdout, stderr = clitest1.RunApp(t, nil, "import", glbPath, "-o", scenePath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln import failed (%d): %s\n%s", code, stdout, stderr)
	}

	code, stdout, stderr = clitest1.RunApp(t, nil, "check", scenePath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln check failed (%d): %s\n%s", code, stdout, stderr)
	}

	code, stdout, stderr = clitest1.RunApp(t, nil, "inspect", scenePath, "-topology", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln inspect -topology failed (%d): %s\n%s", code, stdout, stderr)
	}
	var insp struct {
		OK       bool `json:"ok"`
		Topology map[string]struct {
			Watertight       bool `json:"watertight"`
			BoundaryEdges    int  `json:"boundaryEdges"`
			NonManifoldEdges int  `json:"nonManifoldEdges"`
		} `json:"topology"`
	}
	if err := json.Unmarshal([]byte(stdout), &insp); err != nil {
		t.Fatalf("decode inspect json: %v\n%s", err, stdout)
	}
	if !insp.OK || len(insp.Topology) == 0 {
		t.Fatalf("inspect topology missing: %s", stdout)
	}
	for id, topo := range insp.Topology {
		if id == "ground" {
			continue
		}
		if !topo.Watertight || topo.BoundaryEdges != 0 || topo.NonManifoldEdges != 0 {
			t.Fatalf("imported glb object %q not watertight in kiln inspect: %+v", id, topo)
		}
	}

	renderPNG := filepath.Join(dir, "render.png")
	code, stdout, stderr = clitest1.RunApp(t, nil, "render", scenePath, "-o", renderPNG, "-size", "64x36", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln render failed (%d): %s\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(renderPNG); err != nil {
		t.Fatalf("render png missing: %v", err)
	}

	viewsPNG := filepath.Join(dir, "views.png")
	code, stdout, stderr = clitest1.RunApp(t, nil, "views", scenePath, "-o", viewsPNG, "-size", "64x36", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln views failed (%d): %s\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(viewsPNG); err != nil {
		t.Fatalf("views png missing: %v", err)
	}
}

func TestCADFileRejection(t *testing.T) {
	dir := t.TempDir()

	// kiln cad rejects non-cad file clearly.
	scPath := filepath.Join(dir, "a.scene.yaml")
	if err := os.WriteFile(scPath, []byte("version: 4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := clitest1.RunApp(t, nil, "cad", scPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "*.cad.yaml") {
		t.Fatalf("expected usage error for non-cad file, got code=%d stderr=%q", code, stderr)
	}

}

func TestCADAllPrimitivesCLI(t *testing.T) {
	dir := t.TempDir()
	src := `version: 1
name: kitchen_sink
units: cm
params:
  r: 4
materials:
  metal:
    color: '#9aa4ae'
    roughness: 0.3
    metallic: 0.85
parts:
  - name: p_box
    material: metal
    primitive: box
    size: [10, 4, 10]
  - name: p_cyl
    primitive: cylinder
    radius: r
    height: 8
    segments: 24
    move: [15, 0, 0]
  - name: p_cone
    primitive: cone
    radiusBottom: r
    radiusTop: 1
    height: 8
    segments: 24
    move: [30, 0, 0]
  - name: p_sphere
    primitive: sphere
    radius: r
    segments: 20
    rings: 10
    move: [45, 0, 0]
  - name: p_torus
    primitive: torus
    majorRadius: r
    minorRadius: 1.2
    majorSegments: 20
    minorSegments: 12
    move: [60, 0, 0]
  - name: p_pipe
    primitive: pipe
    outerRadius: r
    innerRadius: 2
    height: 8
    segments: 24
    move: [75, 0, 0]
  - name: p_ext
    primitive: extrude2d
    profile: [[-5, -5], [5, -5], [5, 5], [-5, 5]]
    holes:
      - [[-2, -2], [2, -2], [2, 2], [-2, 2]]
    height: 4
    move: [90, 0, 0]
  - name: p_rev
    primitive: revolve
    profile: [[0, 0], [3, 0], [2, 5], [0, 6]]
    segments: 20
    move: [105, 0, 0]
  - name: p_loft
    primitive: loft
    sections:
      - [[-3, 0, -3], [3, 0, -3], [3, 0, 3], [-3, 0, 3]]
      - [[-1.5, 6, -1.5], [1.5, 6, -1.5], [1.5, 6, 1.5], [-1.5, 6, 1.5]]
    move: [120, 0, 0]
  - name: p_sweep
    primitive: sweep
    profile: [[-1, -1], [1, -1], [1, 1], [-1, 1]]
    path: [[0, 0, 0], [0, 4, 0], [3, 8, 2]]
    endScale: 0.7
    twistDeg: 45
    move: [135, 0, 0]
  - name: p_gear
    primitive: gear
    teeth: 12
    module: 0.6
    thickness: 2
    boreRadius: 1.2
    move: [150, 0, 0]
  - name: p_thread
    primitive: thread
    radius: 2
    pitch: 0.8
    turns: 3
    segments: 16
    move: [165, 0, 0]
`
	inPath := filepath.Join(dir, "all.cad.yaml")
	if err := os.WriteFile(inPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	glbPath := filepath.Join(dir, "all.glb")
	code, stdout, stderr := clitest1.RunApp(t, nil, "cad", inPath, "-o", glbPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln cad all failed (%d): %s\n%s", code, stdout, stderr)
	}
	var res clicore.CadResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || !res.Watertight || len(res.Parts) != 12 {
		t.Fatalf("unexpected result: ok=%v watertight=%v parts=%d", res.OK, res.Watertight, len(res.Parts))
	}
	for name, topo := range res.Topology {
		if !topo.Watertight || topo.BoundaryEdges != 0 || topo.NonManifoldEdges != 0 || topo.InvertedWinding {
			t.Fatalf("part %q failed AnalyzeTopology: %+v", name, topo)
		}
	}
}

func TestCADHardSurfaceOperatorsEndToEnd(t *testing.T) {
	dir := t.TempDir()
	src := `version: 1
name: bolted_enclosure
joints: false
units: mm
params:
  w: 80
  h: 40
  d: 60
  wall: 4
materials:
  chassis:
    color: "#3b4252"
    roughness: 0.42
    metallic: 0.75
  trim:
    color: "#e09f3e"
    roughness: 0.3
    metallic: 0.6
parts:
  - name: flange
    primitive: box
    size: [w + 20, 6, d + 20]
    material: chassis
    ops:
      - op: bevel
        edges: vertical
        width: 5
        segments: 3
      - op: subtract
        parts:
          - primitive: cylinder
            radius: 2.5
            height: 12
            segments: 16
            pattern:
              kind: radial
              count: 8
              radius: 36
  - name: body
    primitive: box
    size: [w, h, d]
    material: chassis
    ops:
      - op: bevel
        edges: vertical
        width: 4
        segments: 2
      - op: shell
        thickness: wall
        openTop: true
    on:
      target: flange
      face: top
  - name: lid
    primitive: box
    size: [w - 2, 8, d - 2]
    material: trim
    ops:
      - op: bevel
        edges: vertical
        width: 3
        segments: 2
      - op: inset
        faces: top
        amount: 6
        depth: 2
        material: chassis
    on:
      target: body
      face: top
  - name: knob
    primitive: cylinder
    radius: 10
    height: 12
    segments: 12
    material: trim
    ops:
      - op: subsurf
        levels: 2
        crease: true
    on:
      target: lid
      face: top
`
	inPath := filepath.Join(dir, "enclosure.cad.yaml")
	if err := os.WriteFile(inPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	glbPath := filepath.Join(dir, "enclosure.glb")
	prevPath := filepath.Join(dir, "enclosure.png")
	code, stdout, stderr := clitest1.RunApp(t, nil, "cad", inPath, "-o", glbPath, "-preview", prevPath, "-size", "64x64", "-critique", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln cad enclosure failed (%d): %s\n%s", code, stdout, stderr)
	}
	var res clicore.CadResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || !res.Watertight || len(res.Parts) != 4 {
		t.Fatalf("unexpected enclosure result: ok=%v watertight=%v parts=%d", res.OK, res.Watertight, len(res.Parts))
	}
	if res.Parts[0].Genus != 8 {
		t.Fatalf("flange genus = %d, want 8", res.Parts[0].Genus)
	}
	if res.Craftsmanship == nil || res.Craftsmanship.IntersectingPairs != 0 || res.Craftsmanship.ContactPairs < 3 {
		t.Fatalf("unexpected craftsmanship report: %+v", res.Craftsmanship)
	}
	if len(res.Diagnostics) != 0 {
		t.Fatalf("expected 0 critique diagnostics on clean enclosure, got %+v", res.Diagnostics)
	}
	if _, err := os.Stat(prevPath); err != nil {
		t.Fatalf("preview png missing: %v", err)
	}

	// Byte-identical determinism check.
	b1, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatal(err)
	}
	glbPath2 := filepath.Join(dir, "enclosure2.glb")
	code, stdout, stderr = clitest1.RunApp(t, nil, "cad", inPath, "-o", glbPath2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("second kiln cad failed (%d): %s\n%s", code, stdout, stderr)
	}
	b2, err := os.ReadFile(glbPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("hard-surface CAD .glb is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// Verify imported .glb passes kiln inspect -topology with zero non-manifold/boundary edges.
	scenePath := filepath.Join(dir, "enclosure.scene.yaml")
	code, stdout, stderr = clitest1.RunApp(t, nil, "import", glbPath, "-o", scenePath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln import failed (%d): %s\n%s", code, stdout, stderr)
	}
	code, stdout, stderr = clitest1.RunApp(t, nil, "inspect", scenePath, "-topology", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln inspect -topology failed (%d): %s\n%s", code, stdout, stderr)
	}
	var insp struct {
		OK       bool `json:"ok"`
		Topology map[string]struct {
			Watertight       bool `json:"watertight"`
			BoundaryEdges    int  `json:"boundaryEdges"`
			NonManifoldEdges int  `json:"nonManifoldEdges"`
		} `json:"topology"`
	}
	if err := json.Unmarshal([]byte(stdout), &insp); err != nil {
		t.Fatalf("decode inspect json: %v\n%s", err, stdout)
	}
	for id, topo := range insp.Topology {
		if id == "ground" {
			continue
		}
		if !topo.Watertight || topo.BoundaryEdges != 0 || topo.NonManifoldEdges != 0 {
			t.Fatalf("imported part %q failed kiln inspect -topology: %+v", id, topo)
		}
	}
}

func TestCADCritiqueAndDegenerateBoolean(t *testing.T) {
	dir := t.TempDir()

	// 1. Critique detects INTERSECTING, NEAR_GAP, and thin wall.
	flawed := `version: 1
name: flawed_asm
units: mm
parts:
  - name: a
    primitive: box
    size: [20, 20, 20]
  - name: b_overlap
    primitive: box
    size: [20, 20, 20]
    move: [10, 0, 0]
  - name: c_neargap
    primitive: box
    size: [10, 0.3, 10]
    on:
      target: a
      face: top
      offset: 1.0
`
	flawedPath := filepath.Join(dir, "flawed.cad.yaml")
	if err := os.WriteFile(flawedPath, []byte(flawed), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunApp(t, nil, "cad", flawedPath, "-o", filepath.Join(dir, "flawed.glb"), "-critique", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln cad -critique should succeed with warnings, got %d: %s\n%s", code, stdout, stderr)
	}
	var res clicore.CadResult
	clitest1.DecodeOne(t, stdout, &res)
	if res.Craftsmanship == nil || res.Craftsmanship.IntersectingPairs < 1 || res.Craftsmanship.NearGapPairs < 1 {
		t.Fatalf("expected intersecting & near-gap pairs, got %+v", res.Craftsmanship)
	}
	if len(res.Diagnostics) < 3 {
		t.Fatalf("expected >= 3 critique warnings (overlap, near-gap, thin wall), got %+v", res.Diagnostics)
	}

	// 2. Degenerate boolean emits line-accurate error diagnostic instead of broken geometry.
	degen := `version: 1
name: degen_bool
units: mm
parts:
  - name: target
    primitive: box
    size: [10, 10, 10]
    ops:
      - op: subtract
        parts:
          - primitive: box
            size: [50, 50, 50]
`
	degenPath := filepath.Join(dir, "degen.cad.yaml")
	if err := os.WriteFile(degenPath, []byte(degen), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ = clitest1.RunApp(t, nil, "cad", degenPath, "-o", filepath.Join(dir, "degen.glb"), "-json")
	if code == clicore.ExitOK {
		t.Fatalf("expected non-zero exit on degenerate boolean, got 0: %s", stdout)
	}
	var degenRes clicore.CadResult
	clitest1.DecodeOne(t, stdout, &degenRes)
	if len(degenRes.Diagnostics) == 0 || degenRes.Diagnostics[0].Line == 0 || !strings.Contains(degenRes.Diagnostics[0].Message, "subtract") {
		t.Fatalf("expected line-accurate subtract diagnostic, got %+v", degenRes.Diagnostics)
	}
}

// The top-level watertight flag, each part's flag and the welded topology must agree, and a part that only breaks once exported must fail.
func TestCADWatertightAgreesWithExportedTopology(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, src string
		ok        bool
	}{
		{"bevel_after_subtract", `version: 1
parts:
  - name: block
    primitive: box
    size: [2, 1, 2]
    ops:
      - op: subtract
        part: {primitive: cylinder, radius: 0.4, height: 2, segments: 16}
      - {op: bevel, edges: top_rim, width: 0.1}
`, true},
		// A 4 micrometre sheet: closed in millimetres, but its faces merge once welded at 0.01 mm in the exported mesh.
		{"too_thin", `version: 1
units: mm
parts:
  - name: sheet
    primitive: box
    size: [10, 0.004, 10]
`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name+".cad.yaml")
			if err := os.WriteFile(path, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, _ := clitest1.RunApp(t, nil, "cad", path, "-o", filepath.Join(dir, tc.name+".glb"), "-json")
			var res clicore.CadResult
			clitest1.DecodeOne(t, stdout, &res)
			if res.OK != tc.ok || (code == clicore.ExitOK) != tc.ok || res.Watertight != tc.ok {
				t.Fatalf("ok=%v exit=%d watertight=%v, want ok=%v: %+v", res.OK, code, res.Watertight, tc.ok, res.Diagnostics)
			}
			for _, p := range res.Parts {
				topo := res.Topology[p.Name]
				if p.Watertight != topo.Watertight || topo.Watertight != (topo.BoundaryEdges == 0 && topo.NonManifoldEdges == 0) {
					t.Fatalf("part %q: watertight %v but topology %+v", p.Name, p.Watertight, topo)
				}
				if p.Watertight && !res.Watertight || !p.Watertight && res.Watertight {
					t.Fatalf("part %q watertight %v contradicts top-level %v", p.Name, p.Watertight, res.Watertight)
				}
			}
			if !tc.ok && (len(res.Diagnostics) == 0 || res.Diagnostics[0].Object == "" || res.Diagnostics[0].Line == 0) {
				t.Fatalf("want a diagnostic naming the part, got %+v", res.Diagnostics)
			}
		})
	}
}

// A millimetre part's report keeps its precision in metres, and its critique speaks millimetres.
func TestCADMillimetreReportPrecision(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cup.cad.yaml")
	clitest2.WriteFile(t, path, `version: 1
name: cup
units: mm
parts:
  - name: cup
    primitive: box
    size: [12, 10, 8]
  - name: lid
    primitive: box
    size: [10, 0.3, 10]
    move: [0, 20, 0]
`)
	code, stdout, stderr := clitest1.RunApp(t, nil, "cad", path, "-o", filepath.Join(dir, "cup.glb"), "-critique", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("cad: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res clicore.CadResult
	clitest1.DecodeOne(t, stdout, &res)
	near := func(got, want float64) bool { return math.Abs(got-want) <= want*1e-4 }
	if !near(res.Volume, 990e-9) || !near(res.Parts[0].Volume, 960e-9) || !near(res.Topology["cup"].Volume, 960e-9) {
		t.Fatalf("volume %v, part %v, topology %v, want 990e-9, 960e-9", res.Volume, res.Parts[0].Volume, res.Topology["cup"].Volume)
	}
	if res.SurfaceArea == 0 || res.SurfaceArea != clispatial.Sig6(res.SurfaceArea) || res.Topology["cup"].SurfaceArea != clispatial.Sig6(res.Topology["cup"].SurfaceArea) {
		t.Fatalf("surface area %v, topology %v: want 6 significant digits", res.SurfaceArea, res.Topology["cup"].SurfaceArea)
	}
	w := res.Craftsmanship.Parts[1].WallThickness
	if w.P05 == 0 || w.P05 != clispatial.Sig6(w.P05) || w.Min != clispatial.Sig6(w.Min) || w.Median != clispatial.Sig6(w.Median) {
		t.Fatalf("wall thickness %+v: want every statistic to 6 significant digits", w)
	}
	var thin string
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, "thin wall") {
			thin = d.Message
		}
	}
	if !strings.Contains(thin, "min=0.3 mm") || !strings.Contains(thin, "threshold=0.5 mm") {
		t.Fatalf("thin wall diagnostic %q, want millimetres", thin)
	}
}
