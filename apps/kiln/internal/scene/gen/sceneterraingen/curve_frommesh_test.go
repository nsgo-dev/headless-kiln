package sceneterraingen

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenecurvefrommesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
)

// gridWorldMesh is an n x n quad grid of unit cells on the XZ plane, two triangles per cell.
func gridWorldMesh(n int) sceneworldmesh.WorldMesh {
	wm := sceneworldmesh.WorldMesh{Object: "grid"}
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			wm.Verts = append(wm.Verts, [3]float64{float64(x), 0, float64(z)})
		}
	}
	id := func(x, z int) int32 { return int32(z*(n+1) + x) }
	for z := range n {
		for x := range n {
			a, b, c, d := id(x, z), id(x+1, z), id(x+1, z+1), id(x, z+1)
			wm.Tris = append(wm.Tris, [3]int32{a, c, b}, [3]int32{a, d, c})
		}
	}
	return wm
}

func meshCurvePathsOf(wm sceneworldmesh.WorldMesh, mode string, angle float64) []scenescatter.MeshCurvePath {
	chains, _ := scenescatter.ChainMeshEdges(len(wm.Verts), scenecurvefrommesh.SelectMeshCurveEdges(wm, mode, angle))
	var out []scenescatter.MeshCurvePath
	for _, c := range chains {
		p := scenescatter.MeshCurvePath{Object: wm.Object, Closed: c.Closed}
		for _, v := range c.Verts {
			p.Points = append(p.Points, wm.Verts[v])
		}
		out = append(out, p)
	}
	return out
}

func TestMeshCurveGridBoundaryIsOneClosedLoop(t *testing.T) {
	paths := meshCurvePathsOf(gridWorldMesh(3), scenescatter.MeshCurveEdgesBoundary, 0)
	if len(paths) != 1 || !paths[0].Closed {
		t.Fatalf("grid boundary = %d paths (closed %v), want one closed loop", len(paths), len(paths) > 0 && paths[0].Closed)
	}
	if got := len(paths[0].Points); got != 12 {
		t.Fatalf("boundary loop has %d points, want 12", got)
	}
	// Consecutive points, including the closing pair, are one grid cell apart.
	pts := paths[0].Points
	for i := range pts {
		if d := scenecore1.CVecDist(pts[i], pts[(i+1)%len(pts)]); math.Abs(d-1) > 1e-9 {
			t.Fatalf("points %d-%d are %v apart, want 1", i, (i+1)%len(pts), d)
		}
	}
}

func TestMeshCurveSharpCubeEdges(t *testing.T) {
	wm := sceneworldmesh.WorldMesh{Object: "cube"}
	for i := range 8 {
		wm.Verts = append(wm.Verts, [3]float64{float64(i & 1), float64(i >> 1 & 1), float64(i >> 2 & 1)})
	}
	quads := [][4]int32{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}}
	for _, q := range quads {
		wm.Tris = append(wm.Tris, [3]int32{q[0], q[1], q[2]}, [3]int32{q[0], q[2], q[3]})
	}
	if paths := meshCurvePathsOf(wm, scenescatter.MeshCurveEdgesBoundary, 0); len(paths) != 0 {
		t.Fatalf("closed cube has %d boundary paths, want 0", len(paths))
	}
	edges := scenecurvefrommesh.SelectMeshCurveEdges(wm, scenescatter.MeshCurveEdgesSharp, 90)
	if len(edges) != 12 {
		t.Fatalf("sharp cube edges = %d, want the 12 creases without face diagonals", len(edges))
	}
	chains, junctions := scenescatter.ChainMeshEdges(len(wm.Verts), edges)
	if len(chains) != 12 || junctions != 8 {
		t.Fatalf("cube creases = %d chains, %d junctions, want 12 and 8", len(chains), junctions)
	}
	if got := scenecurvefrommesh.SelectMeshCurveEdges(wm, scenescatter.MeshCurveEdgesSharp, 91); len(got) != 0 {
		t.Fatalf("no cube edge is sharper than 91 degrees, got %d", len(got))
	}
}

func TestMeshCurveVRunsAlongEachPath(t *testing.T) {
	paths := meshCurvePathsOf(gridWorldMesh(2), scenescatter.MeshCurveEdgesBoundary, 0)
	// A second, open path checks each object restarts V at zero.
	paths = append(paths, scenescatter.MeshCurvePath{Object: "bar", Points: [][3]float64{{0, 1, 0}, {1, 1, 0}, {3, 1, 0}}})
	spec := scenescatter.CurveMeshSpec{Name: "rim", Spline: scenescatter.CurveSplinePolyline, ProfileSegments: 6, UVScale: f64ptr(2)}
	sc, stats, err := BuildCurvesFromMeshPaths(spec, paths)
	if err != nil {
		t.Fatal(err)
	}
	if len(sc.Built.Drawables) != 2 || sc.Built.Meshes != 2 {
		t.Fatalf("drawables = %d, meshes = %d, want 2", len(sc.Built.Drawables), sc.Built.Meshes)
	}
	wantLen := []float64{8, 3}
	if math.Abs(stats.ArcLength-11) > 1e-6 {
		t.Fatalf("total arc length = %v, want 11", stats.ArcLength)
	}
	for di, d := range sc.Built.Drawables {
		if d.Object != []string{"rim_path0", "rim_path1"}[di] {
			t.Fatalf("drawable %d object = %q", di, d.Object)
		}
		var vs []float64
		for _, uv := range d.Parts[0].Mesh.UVs {
			vs = append(vs, float64(uv.Y))
		}
		slices.Sort(vs)
		vs = slices.CompactFunc(vs, func(a, b float64) bool { return math.Abs(a-b) < 1e-5 })
		// Polyline paths ring once per point, so V steps by uv-scale times each edge length and ends at the path's full length.
		if vs[0] != 0 || math.Abs(vs[len(vs)-1]-2*wantLen[di]) > 1e-4 {
			t.Fatalf("path %d V spans [%v, %v], want [0, %v]", di, vs[0], vs[len(vs)-1], 2*wantLen[di])
		}
		for i := 1; i < len(vs); i++ {
			if step := vs[i] - vs[i-1]; step > 2*2+1e-4 {
				t.Fatalf("path %d V jumps by %v between rings", di, step)
			}
		}
	}
}

func TestMeshCurvePathsDeterministic(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{Name: "rim", Spline: scenescatter.CurveSplinePolyline}
	var first []float32
	for range 3 {
		paths := meshCurvePathsOf(gridWorldMesh(4), scenescatter.MeshCurveEdgesBoundary, 0)
		sc, _, err := BuildCurvesFromMeshPaths(spec, paths)
		if err != nil {
			t.Fatal(err)
		}
		var flat []float32
		for _, p := range sc.Built.Drawables[0].Parts[0].Mesh.Positions {
			flat = append(flat, p.X, p.Y, p.Z)
		}
		if first == nil {
			first = flat
		} else if !slices.Equal(first, flat) {
			t.Fatal("mesh curve positions differ between runs")
		}
	}
}
