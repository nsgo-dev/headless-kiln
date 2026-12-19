package meshn

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mnvmWriteTestLevelGLB(t *testing.T, path string) {
	t.Helper()
	// Unit cube [0,1]^3: 12 triangles total, top face has 2 walkable triangles (area 1.0).
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 1, Z: 1},
		{X: 0, Y: 1, Z: 1},
	}
	indices := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("block")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"block": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "block",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material:   scenemodel.Material{Name: "stone"},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshNavMeshCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "level.glb")
	outPath := filepath.Join(dir, "level-nav.glb")
	mnvmWriteTestLevelGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshnavmesh", inPath,
		"-max-slope", "45",
		"-agent-height", "1.8",
		"-min-area", "0.25",
		"-y-offset", "0.05",
		"-color", "#22ccff",
		"-material", "nav_overlay",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshnavmesh exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mnvmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshnavmesh" || doc.Output != outPath ||
		doc.InputTriangles != 12 || doc.WalkableTriangles != 2 ||
		doc.RejectedSlope != 10 || doc.RegionCount != 1 ||
		math.Abs(doc.WalkableArea-1.0) > 1e-6 ||
		math.Abs(doc.LargestRegionArea-1.0) > 1e-6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 1 || g.Materials[0].Name != "nav_overlay" {
		t.Fatalf("unexpected output materials: %+v", g.Materials)
	}

	// Text output mode.
	stdout.Reset()
	stderr.Reset()
	outText := filepath.Join(dir, "level-nav-text.glb")
	if code := Run([]string{"meshnavmesh", inPath, "-o", outText}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshnavmesh text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outText) || !strings.Contains(stdout.String(), "walkable 2/12 tris") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestMeshNavMeshCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "level.glb")
	outPath := filepath.Join(dir, "nav.glb")
	mnvmWriteTestLevelGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing-input", []string{"meshnavmesh", "-o", outPath}, ExitUsage},
		{"missing-output", []string{"meshnavmesh", inPath}, ExitUsage},
		{"slope-too-high", []string{"meshnavmesh", inPath, "-max-slope", "90", "-o", outPath}, ExitUsage},
		{"slope-negative", []string{"meshnavmesh", inPath, "-max-slope", "-5", "-o", outPath}, ExitUsage},
		{"negative-agent-height", []string{"meshnavmesh", inPath, "-agent-height", "-1", "-o", outPath}, ExitUsage},
		{"negative-min-area", []string{"meshnavmesh", inPath, "-min-area", "-0.5", "-o", outPath}, ExitUsage},
		{"min-y-gt-max-y", []string{"meshnavmesh", inPath, "-min-y", "5", "-max-y", "1", "-o", outPath}, ExitUsage},
		{"missing-file", []string{"meshnavmesh", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("got exit %d, want %d (stderr=%s)", code, tc.want, stderr.String())
			}
		})
	}
}
