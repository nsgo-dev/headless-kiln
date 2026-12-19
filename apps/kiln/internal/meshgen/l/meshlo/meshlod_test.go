package meshlo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func mlodWriteTestSphereGLB(t *testing.T, path string) {
	t.Helper()
	// Build a subdivided grid/sphere mesh with 320 triangles (icosahedron subdiv 2).
	phi := (1.0 + math.Sqrt(5.0)) / 2.0
	rawVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	norm := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	verts := make([][3]float64, len(rawVerts))
	for i, v := range rawVerts {
		verts[i] = norm(v)
	}
	tris := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	type edge struct{ a, b int }
	for range 2 {
		cache := make(map[edge]int)
		mid := func(a, b int) int {
			if a > b {
				a, b = b, a
			}
			ek := edge{a, b}
			if id, ok := cache[ek]; ok {
				return id
			}
			v := norm([3]float64{
				0.5 * (verts[a][0] + verts[b][0]),
				0.5 * (verts[a][1] + verts[b][1]),
				0.5 * (verts[a][2] + verts[b][2]),
			})
			id := len(verts)
			verts = append(verts, v)
			cache[ek] = id
			return id
		}
		next := make([][3]int, 0, len(tris)*4)
		for _, tr := range tris {
			a, b, c := tr[0], tr[1], tr[2]
			ab, bc, ca := mid(a, b), mid(b, c), mid(c, a)
			next = append(next,
				[3]int{a, ab, ca},
				[3]int{b, bc, ab},
				[3]int{c, ca, bc},
				[3]int{ab, bc, ca},
			)
		}
		tris = next
	}

	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, len(verts)),
		Normals:   make([]math3d.Vec3, len(verts)),
		UVs:       make([]math3d.Vec2, len(verts)),
		Indices:   make([]uint32, 0, len(tris)*3),
	}
	for i, v := range verts {
		m.Positions[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		m.Normals[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		m.UVs[i] = math3d.Vec2{X: float32(0.5 + math.Atan2(v[2], v[0])/(2*math.Pi)), Y: float32(0.5 - math.Asin(v[1])/math.Pi)}
	}
	for _, tr := range tris {
		m.Indices = append(m.Indices, uint32(tr[0]), uint32(tr[1]), uint32(tr[2]))
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("rock")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rock": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "rock",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.7,
						},
					},
				},
			},
		},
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

func TestMeshLODCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "boulder.glb")
	outDir := filepath.Join(dir, "lods")
	manifestPath := filepath.Join(outDir, "manifest.json")
	mlodWriteTestSphereGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"meshlod", inPath,
		"-out-dir", outDir,
		"-prefix", "rock",
		"-ratios", "1.0,0.5,0.25,0.12",
		"-manifest", manifestPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("meshlod exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlodResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshlod" || doc.OutDir != outDir || doc.Manifest != manifestPath {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.InputTriangles != 320 || doc.LevelCount != 4 || len(doc.Levels) != 4 {
		t.Fatalf("unexpected report counts: %+v", doc.MeshLODReport)
	}
	if !(doc.Levels[0].Triangles >= doc.Levels[1].Triangles &&
		doc.Levels[1].Triangles > doc.Levels[2].Triangles &&
		doc.Levels[2].Triangles > doc.Levels[3].Triangles) {
		t.Fatalf("triangles not monotonically decreasing: %+v", doc.Levels)
	}
	for i, lvl := range doc.Levels {
		if !strings.HasPrefix(lvl.Filename, "rock_LOD") {
			t.Fatalf("unexpected filename at level %d: %q", i, lvl.Filename)
		}
		raw, err := os.ReadFile(filepath.Join(outDir, lvl.Filename))
		if err != nil {
			t.Fatalf("read %s: %v", lvl.Filename, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load %s: %v", lvl.Filename, err)
		}
	}

	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var mf authormeshdecimate.MeshLODReport
	if err := json.Unmarshal(rawManifest, &mf); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if mf.LevelCount != 4 || len(mf.Levels) != 4 || mf.InputTriangles != doc.InputTriangles {
		t.Fatalf("manifest mismatch: %+v", mf)
	}

	// Verify human-readable output mode.
	outDir2 := filepath.Join(dir, "lods_text")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"meshlod", inPath, "-out-dir", outDir2}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "LOD0") || !strings.Contains(stdout.String(), "LOD3") {
		t.Fatalf("unexpected text output:\n%s", stdout.String())
	}
}

func TestMeshLODCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "boulder.glb")
	outDir := filepath.Join(dir, "lods")
	mlodWriteTestSphereGLB(t, inPath)

	usageCases := []struct {
		name string
		args []string
	}{
		{name: "missing args", args: []string{"meshlod", "-out-dir", outDir}},
		{name: "missing out-dir", args: []string{"meshlod", inPath}},
		{name: "empty ratios", args: []string{"meshlod", inPath, "-out-dir", outDir, "-ratios", ""}},
		{name: "ratio out of range", args: []string{"meshlod", inPath, "-out-dir", outDir, "-ratios", "1.5,0.5"}},
		{name: "non-decreasing ratios", args: []string{"meshlod", inPath, "-out-dir", outDir, "-ratios", "0.5,0.8"}},
		{name: "invalid min-tris", args: []string{"meshlod", inPath, "-out-dir", outDir, "-min-tris", "0"}},
	}

	for _, tc := range usageCases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}

	// Nonexistent input with -json should emit a valid JSON failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"meshlod", filepath.Join(dir, "missing.glb"), "-out-dir", outDir, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed (%d), got %d", ExitFailed, code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "meshlod" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
