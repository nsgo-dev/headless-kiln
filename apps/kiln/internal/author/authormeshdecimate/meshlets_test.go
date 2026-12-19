package authormeshdecimate

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mletSphere is a UV sphere with shared vertices and single poles, closed and manifold.
func mletSphere(rings, segs int) ([]uint32, [][3]float32) {
	pos := [][3]float32{{0, 1, 0}}
	for r := 1; r < rings; r++ {
		th := math.Pi * float64(r) / float64(rings)
		for s := range segs {
			ph := 2 * math.Pi * float64(s) / float64(segs)
			pos = append(pos, [3]float32{float32(math.Sin(th) * math.Cos(ph)), float32(math.Cos(th)), float32(math.Sin(th) * math.Sin(ph))})
		}
	}
	pos = append(pos, [3]float32{0, -1, 0})
	south := uint32(len(pos) - 1)
	ring := func(r, s int) uint32 { return uint32(1 + (r-1)*segs + (s % segs)) }
	var idx []uint32
	for s := range segs {
		idx = append(idx, 0, ring(1, s+1), ring(1, s))
		idx = append(idx, south, ring(rings-1, s), ring(rings-1, s+1))
	}
	for r := 1; r < rings-1; r++ {
		for s := range segs {
			a, b, c, d := ring(r, s), ring(r, s+1), ring(r+1, s), ring(r+1, s+1)
			idx = append(idx, a, b, c, b, d, c)
		}
	}
	return idx, pos
}

// mletGrid is a gently waved n x n grid, open along its border.
func mletGrid(n int) ([]uint32, [][3]float32) {
	var pos [][3]float32
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			y := 0.3 * math.Sin(float64(x)*0.4) * math.Cos(float64(z)*0.3)
			pos = append(pos, [3]float32{float32(x) / float32(n), float32(y) / float32(n) * 4, float32(z) / float32(n)})
		}
	}
	var idx []uint32
	w := uint32(n + 1)
	for z := range uint32(n) {
		for x := range uint32(n) {
			a, b, c, d := z*w+x, z*w+x+1, (z+1)*w+x, (z+1)*w+x+1
			idx = append(idx, a, c, b, b, c, d)
		}
	}
	return idx, pos
}

func TestClusterLODHierarchy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		build  func() ([]uint32, [][3]float32)
		closed bool
	}{
		{"sphere", func() ([]uint32, [][3]float32) { return mletSphere(48, 64) }, true},
		{"grid", func() ([]uint32, [][3]float32) { return mletGrid(60) }, false},
	} {
		idx, pos := tc.build()
		opts := DefaultMeshletOptions()
		b, err := buildClusterLOD(idx, pos, opts)
		if err != nil {
			t.Fatal(err)
		}
		levelTris := map[int]int{}
		maxLevel := 0
		for _, c := range b.clusters {
			levelTris[c.level] += len(c.tris) / 3
			maxLevel = max(maxLevel, c.level)
			if len(c.verts) > opts.MaxVertices || len(c.tris)/3 > opts.MaxTriangles {
				t.Fatalf("%s: cluster exceeds limits: %d vertices, %d triangles", tc.name, len(c.verts), len(c.tris)/3)
			}
		}
		if levelTris[0] != len(idx)/3 {
			t.Fatalf("%s: level 0 has %d triangles, want %d", tc.name, levelTris[0], len(idx)/3)
		}
		if maxLevel < 3 {
			t.Fatalf("%s: only %d levels above the input", tc.name, maxLevel)
		}

		// Group by group: parents halve their children's triangles, share their border exactly, and carry a larger error.
		children := map[int][]int{}
		parents := map[int][]int{}
		for i, c := range b.clusters {
			if c.parentGroup >= 0 {
				children[c.parentGroup] = append(children[c.parentGroup], i)
			}
			if c.group >= 0 {
				parents[c.group] = append(parents[c.group], i)
			}
		}
		if len(children) != b.groups || len(parents) != b.groups {
			t.Fatalf("%s: %d groups, %d with children, %d with parents", tc.name, b.groups, len(children), len(parents))
		}
		for g := range b.groups {
			var in, out []uint32
			childErr := 0.0
			for _, ci := range children[g] {
				in = append(in, b.clusters[ci].indices()...)
				childErr = math.Max(childErr, b.clusters[ci].err)
			}
			for _, ci := range parents[g] {
				out = append(out, b.clusters[ci].indices()...)
			}
			if r := float64(len(out)) / float64(len(in)); r > lodStuckRatio || r < 0.3 {
				t.Fatalf("%s: group %d keeps %.2f of its triangles", tc.name, g, r)
			}
			if !reflect.DeepEqual(lodOpenEdges(in), lodOpenEdges(out)) {
				t.Fatalf("%s: group %d border changed between levels", tc.name, g)
			}
			ge := b.clusters[parents[g][0]].err
			ps := b.clusters[parents[g][0]].sphere
			for _, ci := range parents[g] {
				if b.clusters[ci].err != ge || b.clusters[ci].sphere != ps {
					t.Fatalf("%s: group %d clusters disagree on error or sphere", tc.name, g)
				}
			}
			for _, ci := range children[g] {
				c := b.clusters[ci]
				if c.parentErr != ge || c.parentSphere != ps {
					t.Fatalf("%s: group %d child does not record its parents' error and sphere", tc.name, g)
				}
				if c.parentErr < c.err {
					t.Fatalf("%s: error %g above parent error %g", tc.name, c.err, c.parentErr)
				}
				dx, dy, dz := ps[0]-c.sphere[0], ps[1]-c.sphere[1], ps[2]-c.sphere[2]
				if math.Sqrt(dx*dx+dy*dy+dz*dz)+c.sphere[3] > ps[3]*(1+1e-9) {
					t.Fatalf("%s: group %d sphere does not enclose a child's", tc.name, g)
				}
			}
			if ge < childErr {
				t.Fatalf("%s: group %d error %g below its children's %g", tc.name, g, ge, childErr)
			}
		}
		for l := 1; l <= maxLevel; l++ {
			consumed := 0
			for _, c := range b.clusters {
				if c.level == l-1 && c.parentGroup >= 0 {
					consumed += len(c.tris) / 3
				}
			}
			if r := float64(levelTris[l]) / float64(consumed); r > 0.65 {
				t.Fatalf("%s: level %d has %d triangles from %d, ratio %.2f", tc.name, l, levelTris[l], consumed, r)
			}
		}

		// Any threshold selects a watertight cut: the same open border as the input, and no edge used more than twice.
		wantOpen := lodOpenEdges(lodWeld(b, idx, pos))
		var errs []float64
		for _, c := range b.clusters {
			errs = append(errs, c.err)
		}
		errs = append(errs, 0, lodRootError/2)
		prevTris := -1
		for _, th := range lodSortedUnique(errs) {
			var cut []uint32
			for _, c := range b.clusters {
				if c.err <= th && th < c.parentErr {
					cut = append(cut, c.indices()...)
				}
			}
			if len(cut) == 0 {
				t.Fatalf("%s: threshold %g selects nothing", tc.name, th)
			}
			if !reflect.DeepEqual(lodOpenEdges(cut), wantOpen) {
				t.Fatalf("%s: threshold %g cut is not watertight", tc.name, th)
			}
			uses := map[lodEdge]int{}
			for i := 0; i < len(cut); i += 3 {
				for k := range 3 {
					uses[lodMakeEdge(cut[i+k], cut[i+(k+1)%3])]++
				}
			}
			for e, n := range uses {
				if n > 2 {
					t.Fatalf("%s: threshold %g cut uses edge %v %d times", tc.name, th, e, n)
				}
			}
			if prevTris >= 0 && len(cut) > prevTris {
				t.Fatalf("%s: raising the threshold to %g grew the cut", tc.name, th)
			}
			prevTris = len(cut)
		}
		if tc.closed && len(wantOpen) != 0 {
			t.Fatalf("%s: closed mesh has %d open edges", tc.name, len(wantOpen))
		}

		again, _ := buildClusterLOD(idx, pos, opts)
		if !reflect.DeepEqual(b, again) {
			t.Fatalf("%s: two builds differ", tc.name)
		}
	}
}

func lodWeld(b *clusterLOD, idx []uint32, pos [][3]float32) []uint32 {
	ids := map[[3]float32]uint32{}
	for i, p := range b.positions[:len(b.source)] {
		ids[p] = uint32(i)
	}
	out := make([]uint32, len(idx))
	for i, v := range idx {
		out[i] = ids[lodCanon(pos[v])]
	}
	return out
}

func lodSortedUnique(v []float64) []float64 {
	m := map[float64]bool{}
	var out []float64
	for _, x := range v {
		if !m[x] {
			m[x] = true
			out = append(out, x)
		}
	}
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func mletWriteGLB(t *testing.T, path string, idx []uint32, pos [][3]float32) {
	t.Helper()
	m := render3d.Mesh{Indices: idx}
	for _, p := range pos {
		m.Positions = append(m.Positions, math3d.Vec3{X: p[0], Y: p[1], Z: p[2]})
	}
	if err := m.GenerateNormals(true, 0); err != nil {
		t.Fatal(err)
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("ball")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ball": node},
		Drawables: []*scenemodel.Drawable{{
			Node: node, Object: "ball",
			Parts: []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5}}},
		}},
		Meshes: 1, Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildMeshletsGLBSidecar(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "ball.glb")
	idx, pos := mletSphere(24, 32)
	mletWriteGLB(t, in, idx, pos)
	opts := DefaultMeshletOptions()
	opts.LOD = true
	colors := filepath.Join(dir, "ball.colors.glb")
	rep, err := BuildMeshletsGLB(in, "", colors, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Output != filepath.Join(dir, "ball.meshlets.json") || rep.Primitives != 1 || rep.Triangles != len(idx)/3 || rep.Meshlets == 0 ||
		rep.TriangleFill <= 0.5 || rep.ConeCutoff >= 0.75 || rep.LOD == nil || len(rep.LOD.LevelTriangles) < 3 {
		t.Fatalf("unexpected report %+v lod %+v", rep, rep.LOD)
	}
	data, err := os.ReadFile(rep.Output)
	if err != nil {
		t.Fatal(err)
	}
	var side meshletSidecar
	if err := json.Unmarshal(data, &side); err != nil {
		t.Fatal(err)
	}
	if side.Format != "kiln-meshlets" || len(side.Primitives) != 1 {
		t.Fatalf("unexpected sidecar header %+v", side)
	}
	p := side.Primitives[0]
	doc, err := gltf.LoadFS(os.DirFS(dir), "ball.glb")
	if err != nil {
		t.Fatal(err)
	}
	prim := doc.Meshes[p.Mesh].Primitives[p.Primitive]
	// The sidecar's triangles, through its vertex indices, are exactly the primitive's.
	want := map[[3]uint32]int{}
	for i := 0; i < len(prim.Indices); i += 3 {
		want[[3]uint32{prim.Indices[i], prim.Indices[i+1], prim.Indices[i+2]}]++
	}
	n := len(p.Meshlets) / 4
	if len(p.Bounds) != n*MeshletBoundsStride {
		t.Fatalf("%d bounds floats for %d meshlets", len(p.Bounds), n)
	}
	for i := range n {
		vo, to, tc := p.Meshlets[4*i], p.Meshlets[4*i+1], p.Meshlets[4*i+3]
		for k := range tc {
			var tri [3]uint32
			for c := range uint32(3) {
				tri[c] = p.Vertices[vo+uint32(p.Triangles[to+3*k+c])]
			}
			want[tri]--
		}
	}
	for tri, c := range want {
		if c != 0 {
			t.Fatalf("triangle %v covered %d times too few", tri, c)
		}
	}
	if p.LOD == nil || len(p.LOD.Level) != len(p.LOD.Meshlets)/4 || len(p.LOD.SourceVertices) == 0 {
		t.Fatal("sidecar lacks the LOD DAG")
	}
	if _, err := os.Stat(colors); err != nil {
		t.Fatal(err)
	}
	cdoc, err := gltf.LoadFS(os.DirFS(dir), "ball.colors.glb")
	if err != nil {
		t.Fatal(err)
	}
	if cp := cdoc.Meshes[0].Primitives[0]; len(cp.Colors0) != len(cp.Positions) || len(cp.Indices) != len(idx) {
		t.Fatalf("colours GLB has %d colours, %d positions, %d indices", len(cp.Colors0), len(cp.Positions), len(cp.Indices))
	}
}
