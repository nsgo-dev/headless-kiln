package authormeshdecimate

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mlodWriteTestGLB(t *testing.T, path string, mesh render3d.Mesh) {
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
						Mesh:       mesh,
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

func mlodMakeSubdividedSphere(subdiv int) render3d.Mesh {
	phi := (1.0 + math.Sqrt(5.0)) / 2.0
	rawVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	verts := make([][3]float64, len(rawVerts))
	for i, v := range rawVerts {
		n, _ := mlodNormalize3(v)
		verts[i] = n
	}
	tris := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	for range subdiv {
		midCache := make(map[mlodEdgeKey]int)
		getMid := func(a, b int) int {
			ek := mlodMakeEdgeKey(a, b)
			if id, ok := midCache[ek]; ok {
				return id
			}
			m := [3]float64{
				0.5 * (verts[a][0] + verts[b][0]),
				0.5 * (verts[a][1] + verts[b][1]),
				0.5 * (verts[a][2] + verts[b][2]),
			}
			n, _ := mlodNormalize3(m)
			id := len(verts)
			verts = append(verts, n)
			midCache[ek] = id
			return id
		}
		next := make([][3]int, 0, len(tris)*4)
		for _, tri := range tris {
			a, b, c := tri[0], tri[1], tri[2]
			ab := getMid(a, b)
			bc := getMid(b, c)
			ca := getMid(c, a)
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
		u := 0.5 + math.Atan2(v[2], v[0])/(2*math.Pi)
		vv := 0.5 - math.Asin(math.Max(-1, math.Min(1, v[1])))/math.Pi
		m.UVs[i] = math3d.Vec2{X: float32(u), Y: float32(vv)}
	}
	for _, tri := range tris {
		m.Indices = append(m.Indices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	return m
}

func mlodMakeSubdividedGrid(n int) render3d.Mesh {
	// Creates an (n+1)x(n+1) open terrain-like grid in XZ with gentle height hills.
	cols := n + 1
	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, 0, cols*cols),
		Normals:   make([]math3d.Vec3, 0, cols*cols),
		UVs:       make([]math3d.Vec2, 0, cols*cols),
		Indices:   make([]uint32, 0, n*n*6),
	}
	for iz := 0; iz <= n; iz++ {
		for ix := 0; ix <= n; ix++ {
			u := float64(ix) / float64(n)
			v := float64(iz) / float64(n)
			x := (u - 0.5) * 4.0
			z := (v - 0.5) * 4.0
			// Zero elevation on borders, gentle dome inside.
			y := 0.35 * math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for iz := 0; iz < n; iz++ {
		for ix := 0; ix < n; ix++ {
			i0 := uint32(iz*cols + ix)
			i1 := uint32(iz*cols + ix + 1)
			i2 := uint32((iz+1)*cols + ix)
			i3 := uint32((iz+1)*cols + ix + 1)
			m.Indices = append(m.Indices, i0, i2, i1, i1, i2, i3)
		}
	}
	mlodRecomputeNormalsOnMesh(&m)
	return m
}

func TestMeshLODSphereChain(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rock.glb")
	outDir := filepath.Join(dir, "lods")
	manifestPath := filepath.Join(outDir, "rock_lods.json")

	mlodWriteTestGLB(t, inPath, mlodMakeSubdividedSphere(3)) // 1280 tris

	opts := DefaultMeshLODOptions()
	opts.ManifestPath = manifestPath

	rep, err := BuildMeshLODs(inPath, outDir, opts)
	if err != nil {
		t.Fatalf("BuildMeshLODs: %v", err)
	}

	if rep.InputTriangles != 1280 {
		t.Fatalf("expected 1280 input triangles, got %d", rep.InputTriangles)
	}
	if rep.LevelCount != 4 || len(rep.Levels) != 4 {
		t.Fatalf("expected 4 LOD levels, got %d (%d)", rep.LevelCount, len(rep.Levels))
	}
	if !rep.PreserveBorders {
		t.Fatalf("expected PreserveBorders=true")
	}

	for i, lvl := range rep.Levels {
		wantName := "LOD" + string(rune('0'+i))
		if lvl.Level != i || lvl.Name != wantName {
			t.Fatalf("level %d: got level=%d name=%q", i, lvl.Level, lvl.Name)
		}
		wantFile := "rock_" + wantName + ".glb"
		if lvl.Filename != wantFile {
			t.Fatalf("level %d: expected filename %q, got %q", i, wantFile, lvl.Filename)
		}
		if lvl.FileBytes <= 0 || lvl.Triangles < opts.MinTris || lvl.Vertices == 0 {
			t.Fatalf("level %d: invalid stats %+v", i, lvl)
		}

		// Verify every output GLB loads back cleanly via gltf.Load.
		glbBytes, err := os.ReadFile(filepath.Join(outDir, lvl.Filename))
		if err != nil {
			t.Fatalf("read %s: %v", lvl.Filename, err)
		}
		if len(glbBytes) != lvl.FileBytes {
			t.Fatalf("level %d: fileBytes mismatch %d vs %d", i, len(glbBytes), lvl.FileBytes)
		}
		doc, err := gltf.Load(glbBytes, nil)
		if err != nil || doc == nil || len(doc.Meshes) == 0 {
			t.Fatalf("gltf.Load %s failed: err=%v doc=%v", lvl.Filename, err, doc)
		}
	}

	// Triangle counts: LOD0 >= LOD1 > LOD2 > LOD3.
	if !(rep.Levels[0].Triangles >= rep.Levels[1].Triangles &&
		rep.Levels[1].Triangles > rep.Levels[2].Triangles &&
		rep.Levels[2].Triangles > rep.Levels[3].Triangles) {
		t.Fatalf("triangle counts not monotonically decreasing: %d, %d, %d, %d",
			rep.Levels[0].Triangles, rep.Levels[1].Triangles, rep.Levels[2].Triangles, rep.Levels[3].Triangles)
	}

	// ScreenHeight strictly decreases monotonically, starting at 1.0.
	if rep.Levels[0].ScreenHeight != 1.0 {
		t.Fatalf("expected LOD0 ScreenHeight=1.0, got %v", rep.Levels[0].ScreenHeight)
	}
	for i := 1; i < len(rep.Levels); i++ {
		if !(rep.Levels[i].ScreenHeight < rep.Levels[i-1].ScreenHeight) {
			t.Fatalf("ScreenHeight not decreasing at level %d: %v >= %v",
				i, rep.Levels[i].ScreenHeight, rep.Levels[i-1].ScreenHeight)
		}
	}

	// Verify manifest JSON matches MeshLODReport.
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var decoded MeshLODReport
	if err := json.Unmarshal(rawManifest, &decoded); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if decoded.InputTriangles != rep.InputTriangles || decoded.LevelCount != rep.LevelCount || len(decoded.Levels) != len(rep.Levels) {
		t.Fatalf("manifest mismatch:\ngot:  %+v\nwant: %+v", decoded, rep)
	}
	for i := range rep.Levels {
		if decoded.Levels[i] != rep.Levels[i] {
			t.Fatalf("manifest level %d mismatch:\ngot:  %+v\nwant: %+v", i, decoded.Levels[i], rep.Levels[i])
		}
	}
}

func TestMeshLODPreserveBorders(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tile.glb")
	outDir := filepath.Join(dir, "lods")

	const gridN = 10
	grid := mlodMakeSubdividedGrid(gridN) // 200 tris, 121 verts, 40 border verts
	mlodWriteTestGLB(t, inPath, grid)

	// Collect expected outer border vertex positions.
	var borderPositions []math3d.Vec3
	for _, p := range grid.Positions {
		if math.Abs(float64(p.X)-(-2.0)) < 1e-4 || math.Abs(float64(p.X)-2.0) < 1e-4 ||
			math.Abs(float64(p.Z)-(-2.0)) < 1e-4 || math.Abs(float64(p.Z)-2.0) < 1e-4 {
			borderPositions = append(borderPositions, p)
		}
	}
	if len(borderPositions) != 4*gridN {
		t.Fatalf("expected %d border vertices, got %d", 4*gridN, len(borderPositions))
	}

	opts := DefaultMeshLODOptions()
	opts.Ratios = []float64{1.0, 0.5, 0.35}
	opts.PreserveBorders = true

	rep, err := BuildMeshLODs(inPath, outDir, opts)
	if err != nil {
		t.Fatalf("BuildMeshLODs: %v", err)
	}
	if !(rep.Levels[0].Triangles > rep.Levels[1].Triangles && rep.Levels[1].Triangles > rep.Levels[2].Triangles) {
		t.Fatalf("expected interior decimation on grid: %d -> %d -> %d",
			rep.Levels[0].Triangles, rep.Levels[1].Triangles, rep.Levels[2].Triangles)
	}

	// Verify every outer border vertex is preserved at its exact coordinates in every LOD.
	for _, lvl := range rep.Levels {
		glbBytes, err := os.ReadFile(filepath.Join(outDir, lvl.Filename))
		if err != nil {
			t.Fatalf("read %s: %v", lvl.Filename, err)
		}
		doc, err := gltf.Load(glbBytes, nil)
		if err != nil || len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
			t.Fatalf("gltf.Load %s failed: %v", lvl.Filename, err)
		}
		outPos := doc.Meshes[0].Primitives[0].Positions
		for _, bp := range borderPositions {
			found := false
			for _, op := range outPos {
				dx := float64(op.X - bp.X)
				dy := float64(op.Y - bp.Y)
				dz := float64(op.Z - bp.Z)
				if dx*dx+dy*dy+dz*dz < 1e-8 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("%s missing border vertex %+v", lvl.Filename, bp)
			}
		}
	}
}

func TestMeshLODDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	mlodWriteTestGLB(t, inPath, mlodMakeSubdividedSphere(2))

	outA := filepath.Join(dir, "runA")
	outB := filepath.Join(dir, "runB")
	optsA := DefaultMeshLODOptions()
	optsA.ManifestPath = filepath.Join(outA, "manifest.json")
	optsB := DefaultMeshLODOptions()
	optsB.ManifestPath = filepath.Join(outB, "manifest.json")

	repA, err := BuildMeshLODs(inPath, outA, optsA)
	if err != nil {
		t.Fatalf("runA: %v", err)
	}
	repB, err := BuildMeshLODs(inPath, outB, optsB)
	if err != nil {
		t.Fatalf("runB: %v", err)
	}

	if repA.LevelCount != repB.LevelCount {
		t.Fatalf("level count mismatch: %d vs %d", repA.LevelCount, repB.LevelCount)
	}
	for i := range repA.Levels {
		if repA.Levels[i] != repB.Levels[i] {
			t.Fatalf("level %d mismatch:\nA: %+v\nB: %+v", i, repA.Levels[i], repB.Levels[i])
		}
		bA, err := os.ReadFile(filepath.Join(outA, repA.Levels[i].Filename))
		if err != nil {
			t.Fatalf("read A: %v", err)
		}
		bB, err := os.ReadFile(filepath.Join(outB, repB.Levels[i].Filename))
		if err != nil {
			t.Fatalf("read B: %v", err)
		}
		if !bytes.Equal(bA, bB) {
			t.Fatalf("LOD%d GLB output is not deterministic", i)
		}
	}
}

func TestMeshLODInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outDir := filepath.Join(dir, "out")
	mlodWriteTestGLB(t, inPath, mlodMakeSubdividedSphere(1))

	cases := []struct {
		name   string
		in     string
		outDir string
		modify func(*MeshLODOptions)
	}{
		{
			name:   "empty input path",
			in:     "",
			outDir: outDir,
			modify: func(o *MeshLODOptions) {},
		},
		{
			name:   "empty outDir",
			in:     inPath,
			outDir: "",
			modify: func(o *MeshLODOptions) {},
		},
		{
			name:   "empty ratios",
			in:     inPath,
			outDir: outDir,
			modify: func(o *MeshLODOptions) { o.Ratios = nil },
		},
		{
			name:   "ratio zero",
			in:     inPath,
			outDir: outDir,
			modify: func(o *MeshLODOptions) { o.Ratios = []float64{1.0, 0} },
		},
		{
			name:   "ratio negative",
			in:     inPath,
			outDir: outDir,
			modify: func(o *MeshLODOptions) { o.Ratios = []float64{1.0, -0.2} },
		},
		{
			name:   "ratio greater than one",
			in:     inPath,
			outDir: outDir,
			modify: func(o *MeshLODOptions) { o.Ratios = []float64{1.2, 0.5} },
		},
		{
			name:   "ratio NaN",
			in:     inPath,
			outDir: outDir,
			modify: func(o *MeshLODOptions) { o.Ratios = []float64{1.0, math.NaN()} },
		},
		{
			name:   "non-decreasing ratios",
			in:     inPath,
			outDir: outDir,
			modify: func(o *MeshLODOptions) { o.Ratios = []float64{1.0, 0.25, 0.5} },
		},
		{
			name:   "min-tris zero",
			in:     inPath,
			outDir: outDir,
			modify: func(o *MeshLODOptions) { o.MinTris = 0 },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshLODOptions()
			tc.modify(&opts)
			if _, err := BuildMeshLODs(tc.in, tc.outDir, opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
