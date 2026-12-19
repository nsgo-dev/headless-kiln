package meshlo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mlckCLIMakeSphere(subdiv int, shiftX float32) render3d.Mesh {
	phi := (1.0 + math.Sqrt(5.0)) / 2.0
	raw := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	norm := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	verts := make([][3]float64, len(raw))
	for i, v := range raw {
		verts[i] = norm(v)
	}
	tris := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	type edge struct{ a, b int }
	for range subdiv {
		cache := make(map[edge]int)
		mid := func(a, b int) int {
			if a > b {
				a, b = b, a
			}
			k := edge{a, b}
			if id, ok := cache[k]; ok {
				return id
			}
			m := norm([3]float64{
				0.5 * (verts[a][0] + verts[b][0]),
				0.5 * (verts[a][1] + verts[b][1]),
				0.5 * (verts[a][2] + verts[b][2]),
			})
			id := len(verts)
			verts = append(verts, m)
			cache[k] = id
			return id
		}
		next := make([][3]int, 0, len(tris)*4)
		for _, tri := range tris {
			a, b, c := tri[0], tri[1], tri[2]
			ab, bc, ca := mid(a, b), mid(b, c), mid(c, a)
			next = append(next, [3]int{a, ab, ca}, [3]int{b, bc, ab}, [3]int{c, ca, bc}, [3]int{ab, bc, ca})
		}
		tris = next
	}

	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, len(verts)),
		Normals:   make([]math3d.Vec3, len(verts)),
		Indices:   make([]uint32, 0, len(tris)*3),
	}
	for i, v := range verts {
		m.Positions[i] = math3d.Vec3{X: float32(v[0]) + shiftX, Y: float32(v[1]), Z: float32(v[2])}
		m.Normals[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
	}
	for _, tri := range tris {
		m.Indices = append(m.Indices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	return m
}

func mlckCLIWriteGLB(t *testing.T, path string, m render3d.Mesh) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("obj")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"obj": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "obj",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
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

func TestMeshLODCheckCLI(t *testing.T) {
	dir := t.TempDir()
	lod0 := filepath.Join(dir, "lod0.glb")
	lod1 := filepath.Join(dir, "lod1.glb")
	lod2 := filepath.Join(dir, "lod2.glb")
	badShift := filepath.Join(dir, "bad_shift.glb")

	mlckCLIWriteGLB(t, lod0, mlckCLIMakeSphere(3, 0))
	mlckCLIWriteGLB(t, lod1, mlckCLIMakeSphere(2, 0))
	mlckCLIWriteGLB(t, lod2, mlckCLIMakeSphere(1, 0))
	mlckCLIWriteGLB(t, badShift, mlckCLIMakeSphere(1, 2.0))

	// 1. Passing JSON run.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshlodcheck",
		"-max-error-pct", "5.0",
		"-max-bounds-drift", "0.05",
		"-require-same-materials",
		"-samples", "256",
		"-json",
		lod0, lod1, lod2,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlodcheck json exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mlckResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshlodcheck" || !doc.Pass || doc.LevelCount != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// 2. Passing plain text run.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshlodcheck", lod0, lod1, lod2}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlodcheck plain exit=%d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "PASS") || !strings.Contains(stdout.String(), "LOD2") {
		t.Fatalf("unexpected plain output:\n%s", stdout.String())
	}

	// 3. Failing gate prints JSON report and exits non-zero.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshlodcheck",
		"-max-error-pct", "2.0",
		"-max-bounds-drift", "0.05",
		"-json",
		lod0, badShift,
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed, got %d (stdout=%s stderr=%s)", code, stdout.String(), stderr.String())
	}
	var failDoc mlckResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Pass || len(failDoc.Violations) < 2 {
		t.Fatalf("expected failing report with >=2 violations, got: %+v", failDoc)
	}

	// 4. Usage error cases.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshlodcheck", lod0}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for <2 args, got %d", code)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshlodcheck", "-samples", "4", lod0, lod1}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for invalid -samples, got %d", code)
	}
}
