package clitests8

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestNavMeshCLIOBJAndOutputs(t *testing.T) {
	dir := t.TempDir()
	objPath := filepath.Join(dir, "level.obj")
	// 4x2 floor at y=0 (2 quads, area 8 m^2) + vertical wall at z=0 + tiny 0.1x0.1 island at x=10.
	obj := strings.Join([]string{
		"o level",
		// Floor quad 1: [0,2]x[0,2] at y=0, CCW from +Y
		"v 0 0 0",
		"v 0 0 2",
		"v 2 0 2",
		"v 2 0 0",
		// Floor quad 2: [2,4]x[0,2] at y=0
		"v 4 0 2",
		"v 4 0 0",
		// Vertical wall at z=0, y=0..3
		"v 0 3 0",
		"v 4 3 0",
		// Tiny island at x=10..10.1, z=0..0.1 (area 0.01 < 0.5 -> pruned)
		"v 10 0 0",
		"v 10 0 0.1",
		"v 10.1 0 0.1",
		"v 10.1 0 0",
		// Faces
		"f 1 2 3",
		"f 1 3 4",
		"f 4 3 5",
		"f 4 5 6",
		"f 1 6 8",
		"f 1 8 7",
		"f 9 10 11",
		"f 9 11 12",
		"",
	}, "\n")
	if err := os.WriteFile(objPath, []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}

	outJSON := filepath.Join(dir, "nav.json")
	outGLB := filepath.Join(dir, "nav.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"navmesh", objPath, "-o", outJSON, "-debug-mesh", outGLB, "-max-slope", "45", "-agent-height", "1.8", "-min-area", "0.5", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("Run exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.NavmeshResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "navmesh" {
		t.Fatalf("unexpected envelope: %+v", doc.JSONResult)
	}
	if doc.Regions != 1 {
		t.Fatalf("Regions = %d, want 1", doc.Regions)
	}
	if math.Abs(doc.TotalArea-8.0) > 1e-3 {
		t.Fatalf("TotalArea = %.4f, want 8.0", doc.TotalArea)
	}
	if doc.Stats.PrunedIslands != 1 {
		t.Fatalf("PrunedIslands = %d, want 1", doc.Stats.PrunedIslands)
	}

	// Verify exported nav.json parses back into NavMeshData and supports A* FindPath.
	rawNav, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read nav.json: %v", err)
	}
	var nm scenescatter.NavMeshData
	if err := json.Unmarshal(rawNav, &nm); err != nil {
		t.Fatalf("unmarshal nav.json: %v", err)
	}
	if len(nm.Polys) == 0 || len(nm.Vertices) == 0 {
		t.Fatalf("empty navmesh in nav.json: %+v", nm)
	}
	path := nm.FindPath([3]float64{0.2, 0, 1.0}, [3]float64{3.8, 0, 1.0})
	if !path.Found {
		t.Fatalf("expected FindPath across level floor, got Found=false")
	}

	// Verify exported visual nav.glb exists and loads cleanly.
	glbInfo, err := os.Stat(outGLB)
	if err != nil || glbInfo.Size() == 0 {
		t.Fatalf("nav.glb missing or empty: err=%v", err)
	}
	sc, ds, _, err := clispatial.LoadModelFile(outGLB, clicore.ModelVars{})
	if err != nil || len(sceneclothedit3.WorldMeshes(sc)) == 0 {
		t.Fatalf("loadModelFile nav.glb failed: err=%v diags=%v", err, ds)
	}
}

func TestNavMeshCLISceneYAML(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "room.scene.yaml")
	yaml := strings.Join([]string{
		"version: 4",
		"name: room",
		"layers:",
		"  - name: main",
		"    objects:",
		"      - id: floor",
		"        mesh: box",
		"        \"y\": -0.1",
		"        scaleX: 4",
		"        scaleY: 0.2",
		"        scaleZ: 4",
		"      - id: low_beam",
		"        mesh: box",
		"        x: 1",
		"        \"y\": 1.0",
		"        scaleX: 2",
		"        scaleY: 0.2",
		"        scaleZ: 4",
		"",
	}, "\n")
	if err := os.WriteFile(scenePath, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"navmesh", scenePath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("Run scene.yaml exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.NavmeshResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout: %v", err)
	}
	if !doc.OK || doc.Polys == 0 || doc.Regions == 0 {
		t.Fatalf("unexpected navmesh result for scene.yaml: %+v", doc)
	}
	// The beam covers half the 4x4 floor: that half is cut out, the other half and the beam's top stay walkable.
	if math.Abs(doc.TotalArea-16) > 1e-3 {
		t.Fatalf("TotalArea = %.4f, want 16: 8 m² of floor beside low_beam and 8 m² on top of it", doc.TotalArea)
	}
}

func TestNavMeshCLIUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"navmesh"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("missing arg exit=%d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"navmesh", "a.glb", "-max-slope", "95"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("invalid slope exit=%d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"navmesh", "a.glb", "-debug-mesh", "out.obj"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("invalid -debug-mesh ext exit=%d, want %d", code, clicore.ExitUsage)
	}
	for _, args := range [][]string{
		{"navmesh", "a.glb", "-debug-color", "#ff0000"},
		{"navmesh", "a.glb", "-debug-lift", "0.1"},
		{"navmesh", "a.glb", "-debug-mesh", "nav.glb", "-debug-color", "red"},
		{"navmesh", "a.glb", "-debug-mesh", "nav.glb", "-debug-lift", "-1"},
		{"navmesh", "a.glb", "-min-y", "2", "-max-y", "1"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("%v exit=%d, want %d (stderr=%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

// TestNavMeshCLIHeightBandAndOverlayStyle keeps the upper floor of a two-storey level with -min-y and draws the -debug-mesh overlay in one red material named by -debug-material, lifted by -debug-lift.
func TestNavMeshCLIHeightBandAndOverlayStyle(t *testing.T) {
	dir := t.TempDir()
	objPath := filepath.Join(dir, "storeys.obj")
	obj := strings.Join([]string{
		"o storeys",
		"v 0 0 0", "v 0 0 4", "v 4 0 4", "v 4 0 0",
		"v 10 3 0", "v 10 3 4", "v 14 3 4", "v 14 3 0",
		"f 1 2 3", "f 1 3 4", "f 5 6 7", "f 5 7 8",
		"",
	}, "\n")
	if err := os.WriteFile(objPath, []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}
	outGLB := filepath.Join(dir, "upper.glb")
	var stdout, stderr bytes.Buffer
	args := []string{"navmesh", objPath, "-min-y", "1", "-debug-mesh", outGLB, "-debug-color", "#ff0000", "-debug-material", "walk", "-debug-lift", "0.1", "-json"}
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("Run exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.NavmeshResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout json: %v\n%s", err, stdout.String())
	}
	if doc.Regions != 1 || doc.Stats.HeightExcluded != 2 || math.Abs(doc.TotalArea-16) > 1e-3 {
		t.Fatalf("-min-y 1: %d regions, %d height-excluded, %.3f m2; want 1, 2 and 16", doc.Regions, doc.Stats.HeightExcluded, doc.TotalArea)
	}
	raw, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatal(err)
	}
	gdoc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load %s: %v", outGLB, err)
	}
	if len(gdoc.Materials) != 1 || gdoc.Materials[0].Name != "walk" || gdoc.Materials[0].BaseColorFactor.X < 0.99 || gdoc.Materials[0].BaseColorFactor.Y > 0.01 {
		t.Fatalf("overlay materials: %+v", gdoc.Materials)
	}
	sc, _, _, err := clispatial.LoadModelFile(outGLB, clicore.ModelVars{})
	if err != nil {
		t.Fatalf("load %s: %v", outGLB, err)
	}
	for _, m := range sceneclothedit3.WorldMeshes(sc) {
		for _, v := range m.Verts {
			if math.Abs(v[1]-3.1) > 1e-4 {
				t.Fatalf("overlay vertex at y=%v, want 3.1", v[1])
			}
		}
	}
}
