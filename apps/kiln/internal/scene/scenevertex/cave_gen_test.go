package scenevertex

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestMarchingCubesSphereWatertight(t *testing.T) {
	// Every non-trivial mask 1..254 must produce at least one triangle.
	for mask := 1; mask < 255; mask++ {
		if len(mcTriTable[mask]) == 0 {
			t.Fatalf("mcTriTable[%d] is empty", mask)
		}
	}
	if len(mcTriTable[0]) != 0 || len(mcTriTable[255]) != 0 {
		t.Fatalf("expected empty mcTriTable for 0 and 255")
	}

	// Sphere SDF: negative inside radius R=2.0, positive outside.
	const R = 2.0
	evalSphere := func(x, y, z float64) float64 {
		return math.Sqrt(x*x+y*y+z*z) - R
	}
	minB := [3]float64{-2.8, -2.8, -2.8}
	maxB := [3]float64{2.8, 2.8, 2.8}
	pos, idx, _, err := extractMarchingCubes(minB, maxB, 0.35, evalSphere)
	if err != nil {
		t.Fatalf("extractMarchingCubes: %v", err)
	}
	if len(pos) == 0 || len(idx) == 0 {
		t.Fatalf("expected non-empty sphere mesh")
	}

	// Verify 2-manifold watertightness: every undirected edge shared by exactly 2 triangles,
	// with opposite directed half-edges.
	type edge struct{ a, b uint32 }
	directed := make(map[edge]int, len(idx))
	undirected := make(map[edge]int, len(idx)/2)
	inwardCount := 0
	triCount := len(idx) / 3

	for i := 0; i+2 < len(idx); i += 3 {
		i0, i1, i2 := idx[i], idx[i+1], idx[i+2]
		for _, e := range [3]edge{{i0, i1}, {i1, i2}, {i2, i0}} {
			directed[e]++
			u := e
			if u.a > u.b {
				u.a, u.b = u.b, u.a
			}
			undirected[u]++
		}
		p0, p1, p2 := pos[i0], pos[i1], pos[i2]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		n := scenecore3.Cross3(e1, e2)
		cx := float64(p0.X+p1.X+p2.X) / 3.0
		cy := float64(p0.Y+p1.Y+p2.Y) / 3.0
		cz := float64(p0.Z+p1.Z+p2.Z) / 3.0
		// Inward normal points toward origin (-centroid).
		if scenecore3.Dot3(n, [3]float64{-cx, -cy, -cz}) > 0 {
			inwardCount++
		}
	}

	boundaryEdges := 0
	nonManifoldEdges := 0
	for _, c := range undirected {
		if c == 1 {
			boundaryEdges++
		} else if c != 2 {
			nonManifoldEdges++
		}
	}
	if boundaryEdges != 0 || nonManifoldEdges != 0 {
		t.Fatalf("sphere mesh not watertight: boundary=%d nonManifold=%d (tris=%d)", boundaryEdges, nonManifoldEdges, triCount)
	}
	for e, c := range directed {
		if c != 1 || directed[edge{e.b, e.a}] != 1 {
			t.Fatalf("inconsistent edge orientation on %v (fwd=%d rev=%d)", e, c, directed[edge{e.b, e.a}])
		}
	}
	if inwardCount != triCount {
		t.Fatalf("expected all %d sphere triangles to face inward, got %d", triCount, inwardCount)
	}
}

func TestBuildCaveAllStyles(t *testing.T) {
	for _, style := range CaveStyles() {
		t.Run(style, func(t *testing.T) {
			stalactites := 8
			branches := 1
			spec := CaveSpec{
				Style:       style,
				Length:      16,
				Width:       5,
				Height:      4,
				VoxelSize:   0.45,
				Stalactites: &stalactites,
				Branches:    &branches,
				Seed:        7,
			}
			sc, meta, err := BuildCave(spec)
			if err != nil {
				t.Fatalf("BuildCave(%s): %v", style, err)
			}
			if meta.Style != style {
				t.Fatalf("style = %q, want %q", meta.Style, style)
			}
			if meta.Vertices == 0 || meta.Triangles == 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", style, meta.Vertices, meta.Triangles)
			}
			if !meta.HasUVs || !meta.HasNormals || !meta.HasTangents {
				t.Fatalf("missing mesh attributes for %s: uv=%v nrm=%v tan=%v", style, meta.HasUVs, meta.HasNormals, meta.HasTangents)
			}

			// Verify finite vertices, normals, UVs, and tangents on every part.
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part mesh %q: verts=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
					}
					for i, p := range m.Positions {
						if !isFiniteVec3(p.X, p.Y, p.Z) {
							t.Fatalf("non-finite position at %d: %+v", i, p)
						}
					}
					for i, n := range m.Normals {
						if !isFiniteVec3(n.X, n.Y, n.Z) {
							t.Fatalf("non-finite normal at %d: %+v", i, n)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if l < 0.9 || l > 1.1 {
							t.Fatalf("non-unit normal at %d: len=%v", i, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %d: %+v", i, uv)
						}
					}
				}
			}

			// Export valid GLB.
			glb, rep, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			if len(glb) < 64 || string(glb[:4]) != "glTF" {
				t.Fatalf("invalid GLB output for %s: len=%d", style, len(glb))
			}
			if rep.Meshes == 0 {
				t.Fatalf("expected meshes > 0 in GLB report")
			}

			// Verify entrance and exit portals.
			if math.Abs(meta.Entrance.Position[2]-0) > 1e-4 {
				t.Fatalf("entrance Z = %v, want 0", meta.Entrance.Position[2])
			}
			if math.Abs(meta.Exit.Position[2]-spec.Length) > 1e-4 {
				t.Fatalf("exit Z = %v, want %v", meta.Exit.Position[2], spec.Length)
			}
			if meta.Entrance.Normal[2] <= 0.5 || meta.Exit.Normal[2] <= 0.5 {
				t.Fatalf("expected portal normals roughly along +Z: entrance=%v exit=%v", meta.Entrance.Normal, meta.Exit.Normal)
			}

			// Verify waypoints and sockets.
			mainWaypoints := 0
			branchWaypoints := 0
			for _, wp := range meta.Waypoints {
				if wp.Branch == 0 {
					mainWaypoints++
				} else {
					branchWaypoints++
				}
				if wp.ClearanceHeight < meta.MinWalkableHeight-0.5 {
					t.Fatalf("waypoint %d clearanceHeight=%v < minWalkableHeight=%v", wp.Index, wp.ClearanceHeight, meta.MinWalkableHeight)
				}
			}
			if mainWaypoints < 8 {
				t.Fatalf("expected at least 8 main spine waypoints, got %d", mainWaypoints)
			}
			if branchWaypoints == 0 {
				t.Fatalf("expected branch waypoints when branches=1")
			}
			if len(meta.Sockets) < 2 {
				t.Fatalf("expected torch and prop sockets, got %d", len(meta.Sockets))
			}
			hasTorch, hasProp := false, false
			for _, sock := range meta.Sockets {
				if sock.Kind == "torch" {
					hasTorch = true
				}
				if sock.Kind == "prop" {
					hasProp = true
				}
			}
			if !hasTorch || !hasProp {
				t.Fatalf("expected both torch and prop sockets for %s: sockets=%+v", style, meta.Sockets)
			}

			// Verify walkable clearance along the entire main spine in the SDF.
			norm, err := resolveCaveSpec(spec)
			if err != nil {
				t.Fatalf("resolveCaveSpec: %v", err)
			}
			cf := buildCaveField(norm)
			for _, wp := range meta.Waypoints {
				if wp.Branch != 0 {
					continue
				}
				for _, h := range []float64{0.3, 1.0, meta.MinWalkableHeight - 0.15} {
					v := cf.Eval(wp.Position[0], wp.Position[1]+h, wp.Position[2])
					if v >= 0 {
						t.Fatalf("walkable corridor blocked at waypoint %d (y+%.2f): sdf=%v", wp.Index, h, v)
					}
				}
			}

			// Verify inward-facing normals on the main cave rock shell.
			rockPart := sc.Built.Drawables[0].Parts[0].Mesh
			inward, checked := 0, 0
			for i := 0; i+2 < len(rockPart.Indices); i += 3 {
				p0 := rockPart.Positions[rockPart.Indices[i]]
				p1 := rockPart.Positions[rockPart.Indices[i+1]]
				p2 := rockPart.Positions[rockPart.Indices[i+2]]
				cx := float64(p0.X+p1.X+p2.X) / 3.0
				cy := float64(p0.Y+p1.Y+p2.Y) / 3.0
				cz := float64(p0.Z+p1.Z+p2.Z) / 3.0
				e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
				e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
				fn := scenecore3.Cross3(e1, e2)
				if scenecore3.Dot3(fn, fn) <= 1e-12 {
					continue
				}
				g := cf.Grad(cx, cy, cz, 0.08)
				if scenecore3.Dot3(g, g) < 0.5 {
					continue
				}
				checked++
				// Inward normal should align with -grad(sdf).
				if scenecore3.Dot3(fn, [3]float64{-g[0], -g[1], -g[2]}) > 0 {
					inward++
				}
			}
			if checked == 0 || float64(inward)/float64(checked) < 0.95 {
				t.Fatalf("expected >=95%% inward normals for %s, got %d/%d", style, inward, checked)
			}

			// Style-specific material checks.
			switch style {
			case CaveStyleMineshaft:
				if !hasMaterial(meta.Materials, "timber") {
					t.Fatalf("mineshaft missing timber material: %v", meta.Materials)
				}
			case CaveStyleLavaTube:
				if !hasMaterial(meta.Materials, "lava") {
					t.Fatalf("lava-tube missing lava material: %v", meta.Materials)
				}
				foundEmissive := false
				for _, part := range sc.Built.Drawables[0].Parts {
					if part.Material.Name == "lava" && part.Material.Emissive.X > 1.0 {
						foundEmissive = true
					}
				}
				if !foundEmissive {
					t.Fatalf("lava-tube lava material is not emissive")
				}
			}
		})
	}
}

func TestBuildCaveDeterminismAndSeedVariance(t *testing.T) {
	branches := 1
	stalactites := 10
	specA := CaveSpec{
		Style:       CaveStyleTunnel,
		Length:      14,
		Width:       5,
		Height:      4,
		VoxelSize:   0.5,
		Stalactites: &stalactites,
		Branches:    &branches,
		Seed:        42,
	}
	sc1, meta1, err := BuildCave(specA)
	if err != nil {
		t.Fatalf("BuildCave 1: %v", err)
	}
	sc2, meta2, err := BuildCave(specA)
	if err != nil {
		t.Fatalf("BuildCave 2: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCave is not deterministic: GLB bytes differ")
	}
	if meta1.Triangles != meta2.Triangles || meta1.Vertices != meta2.Vertices || len(meta1.Waypoints) != len(meta2.Waypoints) {
		t.Fatalf("BuildCave metadata differs between identical runs")
	}

	specB := specA
	specB.Seed = 99
	sc3, _, err := BuildCave(specB)
	if err != nil {
		t.Fatalf("BuildCave seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(sc3.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 3: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Fatalf("expected different seeds to produce distinct caves")
	}
}

func TestBuildCaveBranchesAndCavernScale(t *testing.T) {
	b0 := 0
	b2 := 2
	s0 := 0
	_, meta0, err := BuildCave(CaveSpec{
		Style:       CaveStyleTunnel,
		Length:      14,
		Width:       4.5,
		Height:      3.8,
		VoxelSize:   0.5,
		Branches:    &b0,
		Stalactites: &s0,
		Seed:        5,
	})
	if err != nil {
		t.Fatalf("tunnel b=0: %v", err)
	}
	_, meta2, err := BuildCave(CaveSpec{
		Style:       CaveStyleTunnel,
		Length:      14,
		Width:       4.5,
		Height:      3.8,
		VoxelSize:   0.5,
		Branches:    &b2,
		Stalactites: &s0,
		Seed:        5,
	})
	if err != nil {
		t.Fatalf("tunnel b=2: %v", err)
	}
	if meta2.Triangles <= meta0.Triangles {
		t.Fatalf("expected 2 branches to produce more triangles than 0 branches (%d <= %d)", meta2.Triangles, meta0.Triangles)
	}

	_, metaCav, err := BuildCave(CaveSpec{
		Style:       CaveStyleCavern,
		Length:      14,
		Width:       4.5,
		Height:      3.8,
		VoxelSize:   0.5,
		Branches:    &b0,
		Stalactites: &s0,
		Seed:        5,
	})
	if err != nil {
		t.Fatalf("cavern: %v", err)
	}
	spanTunnel := meta0.Bounds.Max[0] - meta0.Bounds.Min[0]
	spanCavern := metaCav.Bounds.Max[0] - metaCav.Bounds.Min[0]
	if spanCavern <= spanTunnel {
		t.Fatalf("expected cavern X span (%.2f) > tunnel X span (%.2f)", spanCavern, spanTunnel)
	}
}

func TestBuildCaveValidationErrors(t *testing.T) {
	negF := -0.1
	bigF := 5.0
	negI := -1
	bigI := 500
	cases := []struct {
		name string
		spec CaveSpec
	}{
		{"unknown style", CaveSpec{Style: "underwater"}},
		{"short length", CaveSpec{Length: 1.0}},
		{"huge length", CaveSpec{Length: 500.0}},
		{"narrow width", CaveSpec{Width: 0.5}},
		{"low height", CaveSpec{Height: 1.0}},
		{"tiny voxel", CaveSpec{VoxelSize: 0.01}},
		{"huge voxel", CaveSpec{VoxelSize: 5.0}},
		{"negative roughness", CaveSpec{Roughness: &negF}},
		{"excessive roughness", CaveSpec{Roughness: &bigF}},
		{"negative stalactites", CaveSpec{Stalactites: &negI}},
		{"excessive stalactites", CaveSpec{Stalactites: &bigI}},
		{"negative branches", CaveSpec{Branches: &negI}},
		{"excessive branches", CaveSpec{Branches: &bigI}},
		{"voxel budget exceeded", CaveSpec{Length: 180, Width: 35, Height: 25, VoxelSize: 0.1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCave(tc.spec); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func isFiniteVec3(x, y, z float32) bool {
	for _, v := range [3]float64{float64(x), float64(y), float64(z)} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func hasMaterial(mats []string, want string) bool {
	for _, m := range mats {
		if m == want {
			return true
		}
	}
	return false
}
