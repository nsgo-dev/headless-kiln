package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitAndCADPipeline(t *testing.T) {
	dir := t.TempDir()

	// 1. kiln init -template cad
	code, stdout, stderr := runApp(t, nil, "init", dir, "-template", "cad", "-json")
	if code != ExitOK {
		t.Fatalf("kiln init -template cad failed (%d): %s\n%s", code, stdout, stderr)
	}
	var initDoc initResult
	decodeOne(t, stdout, &initDoc)
	if !initDoc.OK || initDoc.CAD == "" {
		t.Fatalf("init result missing cad path: %+v", initDoc)
	}
	if _, err := os.Stat(initDoc.CAD); err != nil {
		t.Fatalf("starter cad file missing: %v", err)
	}

	// 2. kiln cad -> .glb with -unwrap-uv, -preview, -json
	glbPath := filepath.Join(dir, "part.glb")
	prevPath := filepath.Join(dir, "preview.png")
	code, stdout, stderr = runApp(t, nil, "cad", initDoc.CAD, "-o", glbPath, "-unwrap-uv", "-preview", prevPath, "-size", "64x64", "-json")
	if code != ExitOK {
		t.Fatalf("kiln cad failed (%d): %s\n%s", code, stdout, stderr)
	}
	var cadDoc cadResult
	decodeOne(t, stdout, &cadDoc)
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
	code, stdout, stderr = runApp(t, nil, "cad", initDoc.CAD, "-o", glbPath2, "-unwrap-uv", "-json")
	if code != ExitOK {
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
		code, stdout, stderr = runApp(t, nil, "cad", initDoc.CAD, "-o", outPath, "-json")
		if code != ExitOK {
			t.Fatalf("kiln cad %s failed (%d): %s\n%s", ext, code, stdout, stderr)
		}
		var r cadResult
		decodeOne(t, stdout, &r)
		if !r.OK || r.Bytes == 0 {
			t.Fatalf("kiln cad %s empty output: %+v", ext, r)
		}
	}

	// 5. Integration: kiln import -> kiln check -> kiln inspect -topology -> kiln render -> kiln views
	scenePath := filepath.Join(dir, "imported.scene.yaml")
	code, stdout, stderr = runApp(t, nil, "import", glbPath, "-o", scenePath, "-json")
	if code != ExitOK {
		t.Fatalf("kiln import failed (%d): %s\n%s", code, stdout, stderr)
	}

	code, stdout, stderr = runApp(t, nil, "check", scenePath, "-json")
	if code != ExitOK {
		t.Fatalf("kiln check failed (%d): %s\n%s", code, stdout, stderr)
	}

	code, stdout, stderr = runApp(t, nil, "inspect", scenePath, "-topology", "-json")
	if code != ExitOK {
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
	code, stdout, stderr = runApp(t, nil, "render", scenePath, "-o", renderPNG, "-size", "64x36", "-json")
	if code != ExitOK {
		t.Fatalf("kiln render failed (%d): %s\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(renderPNG); err != nil {
		t.Fatalf("render png missing: %v", err)
	}

	viewsPNG := filepath.Join(dir, "views.png")
	code, stdout, stderr = runApp(t, nil, "views", scenePath, "-o", viewsPNG, "-size", "64x36", "-json")
	if code != ExitOK {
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
	code, _, stderr := runApp(t, nil, "cad", scPath)
	if code != ExitUsage || !strings.Contains(stderr, "*.cad.yaml") {
		t.Fatalf("expected usage error for non-cad file, got code=%d stderr=%q", code, stderr)
	}

	// Scene commands reject *.cad.yaml clearly.
	cadPath := filepath.Join(dir, "part.cad.yaml")
	if err := os.WriteFile(cadPath, []byte("version: 1\nparts:\n  - primitive: box\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = runApp(t, nil, "check", cadPath)
	if code != ExitUsage || !strings.Contains(stderr, "kiln cad") {
		t.Fatalf("expected usage error pointing to kiln cad, got code=%d stderr=%q", code, stderr)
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
	code, stdout, stderr := runApp(t, nil, "cad", inPath, "-o", glbPath, "-json")
	if code != ExitOK {
		t.Fatalf("kiln cad all failed (%d): %s\n%s", code, stdout, stderr)
	}
	var res cadResult
	decodeOne(t, stdout, &res)
	if !res.OK || !res.Watertight || len(res.Parts) != 12 {
		t.Fatalf("unexpected result: ok=%v watertight=%v parts=%d", res.OK, res.Watertight, len(res.Parts))
	}
	for name, topo := range res.Topology {
		if !topo.Watertight || topo.BoundaryEdges != 0 || topo.NonManifoldEdges != 0 || topo.InvertedWinding {
			t.Fatalf("part %q failed AnalyzeTopology: %+v", name, topo)
		}
	}
}
