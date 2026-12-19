package authormeshdecimate

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/meshopt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

const (
	// lodGroupSize is how many neighbouring clusters simplify together, as in meshoptimizer's clusterlod demo; halving a group of 8 gives about 4 new clusters.
	lodGroupSize = 8
	// lodStuckRatio is the share of a group's triangles above which simplification counts as stuck and the group's clusters stay roots.
	lodStuckRatio = 0.85
	// lodRootError is the parent error of a root cluster, which no threshold reaches.
	lodRootError = math.MaxFloat32
)

// lodCluster is one node of the cluster DAG: a meshlet over clusterLOD.positions.
type lodCluster struct {
	verts []uint32 // global vertex indices
	tris  []uint8  // meshlet-local corners
	level int
	// err is the error of the group simplification that made the cluster (0 at level 0); parentErr that of the group that consumed it.
	err, parentErr       float64
	sphere, parentSphere [4]float64
	group, parentGroup   int
}

// clusterLOD is a Nanite-style cluster hierarchy of one primitive, built on its position-welded geometry: neighbouring clusters are grouped, each group is simplified to half its triangles with its border locked, and the result is split into new clusters, level after level, until one cluster is left or no group simplifies further.
type clusterLOD struct {
	positions [][3]float32
	source    []uint32
	clusters  []lodCluster
	groups    int
}

func lodCanon(p [3]float32) [3]float32 {
	for k := range 3 {
		if p[k] == 0 {
			p[k] = 0 // folds -0 into +0, as the decimator writes it
		}
	}
	return p
}

func buildClusterLOD(indices []uint32, positions [][3]float32, opts MeshletOptions) (*clusterLOD, error) {
	b := &clusterLOD{}
	ids := make(map[[3]float32]uint32, len(positions))
	remap := make([]uint32, len(positions))
	for i, p := range positions {
		p = lodCanon(p)
		id, ok := ids[p]
		if !ok {
			id = uint32(len(b.positions))
			ids[p] = id
			b.positions = append(b.positions, p)
			b.source = append(b.source, uint32(i))
		}
		remap[i] = id
	}
	welded := make([]uint32, len(indices))
	for i, v := range indices {
		welded[i] = remap[v]
	}
	ms, err := meshopt.BuildMeshlets(welded, b.positions, opts.MaxVertices, opts.MaxTriangles, float32(opts.ConeWeight))
	if err != nil {
		return nil, err
	}
	pending := b.addMeshlets(ms, nil, 0, 0, [4]float64{}, -1)

	for level := 1; len(pending) > 1; level++ {
		var next []int
		for _, g := range b.groupClusters(pending) {
			next = append(next, b.simplifyGroup(g, level, opts)...)
		}
		if len(next) == 0 {
			break
		}
		pending = next
	}
	for i := range b.clusters {
		if c := &b.clusters[i]; c.parentGroup < 0 {
			c.parentErr, c.parentSphere = lodRootError, c.sphere
		}
	}
	return b, nil
}

// addMeshlets appends ms as clusters; global maps its vertex indices to b.positions (nil for identity). A level-0 cluster's sphere is its own bounds.
func (b *clusterLOD) addMeshlets(ms meshopt.Meshlets, global []uint32, level int, err float64, sphere [4]float64, group int) []int {
	var out []int
	for _, m := range ms.Meshlets {
		c := lodCluster{level: level, err: err, sphere: sphere, group: group, parentGroup: -1}
		for _, v := range ms.Vertices[m.VertexOffset : m.VertexOffset+m.VertexCount] {
			if global != nil {
				v = global[v]
			}
			c.verts = append(c.verts, v)
		}
		c.tris = append([]uint8(nil), ms.Triangles[m.TriangleOffset:m.TriangleOffset+3*m.TriangleCount]...)
		if level == 0 {
			bd := meshopt.ComputeClusterBounds(c.indices(), b.positions)
			c.sphere = [4]float64{float64(bd.Center[0]), float64(bd.Center[1]), float64(bd.Center[2]), float64(bd.Radius)}
		}
		out = append(out, len(b.clusters))
		b.clusters = append(b.clusters, c)
	}
	return out
}

func (c *lodCluster) indices() []uint32 {
	out := make([]uint32, len(c.tris))
	for i, l := range c.tris {
		out[i] = c.verts[l]
	}
	return out
}

// groupClusters partitions pending into groups of up to lodGroupSize clusters, growing each from the first unassigned cluster through the neighbour sharing the most vertices with the group; a lone cluster joins the neighbouring group it shares most with.
func (b *clusterLOD) groupClusters(pending []int) [][]int {
	owners := map[uint32][]int{}
	for pi, ci := range pending {
		for _, v := range b.clusters[ci].verts {
			owners[v] = append(owners[v], pi)
		}
	}
	shared := make([]map[int]int, len(pending))
	for pi, ci := range pending {
		shared[pi] = map[int]int{}
		for _, v := range b.clusters[ci].verts {
			for _, o := range owners[v] {
				if o != pi {
					shared[pi][o]++
				}
			}
		}
	}
	assigned := make([]int, len(pending))
	for i := range assigned {
		assigned[i] = -1
	}
	var groups [][]int
	for s := range pending {
		if assigned[s] >= 0 {
			continue
		}
		gi := len(groups)
		g := []int{s}
		assigned[s] = gi
		w := map[int]int{}
		for o, n := range shared[s] {
			w[o] += n
		}
		for len(g) < lodGroupSize {
			best, bestW := -1, 0
			for o, n := range w {
				if assigned[o] < 0 && (n > bestW || (n == bestW && o < best)) {
					best, bestW = o, n
				}
			}
			if best < 0 {
				break
			}
			g = append(g, best)
			assigned[best] = gi
			for o, n := range shared[best] {
				w[o] += n
			}
		}
		groups = append(groups, g)
	}
	for gi, g := range groups {
		if len(g) != 1 {
			continue
		}
		best, bestW := -1, 0
		for o, n := range shared[g[0]] {
			og := assigned[o]
			if og != gi && len(groups[og]) > 0 && len(groups[og]) < 2*lodGroupSize && (n > bestW || (n == bestW && og < best)) {
				best, bestW = og, n
			}
		}
		if best >= 0 {
			groups[best] = append(groups[best], g[0])
			assigned[g[0]] = best
			groups[gi] = nil
		}
	}
	var out [][]int
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		ids := make([]int, len(g))
		for i, pi := range g {
			ids[i] = pending[pi]
		}
		out = append(out, ids)
	}
	return out
}

type lodEdge struct {
	A, B uint32 `json:"-" yaml:"-" xml:"-"`
}

func lodMakeEdge(a, b uint32) lodEdge {
	if a > b {
		a, b = b, a
	}
	return lodEdge{a, b}
}

// lodOpenEdges returns the edges used by exactly one triangle of the global triangle list indices.
func lodOpenEdges(indices []uint32) map[lodEdge]bool {
	count := map[lodEdge]int{}
	for t := 0; t+2 < len(indices); t += 3 {
		for k := range 3 {
			a, c := indices[t+k], indices[t+(k+1)%3]
			if a != c {
				count[lodMakeEdge(a, c)]++
			}
		}
	}
	open := map[lodEdge]bool{}
	for e, n := range count {
		if n == 1 {
			open[e] = true
		}
	}
	return open
}

// simplifyGroup halves the merged triangles of group g with its border locked and splits the result into clusters of the given level, returning their indices; it returns none, leaving g's clusters as roots, when simplification is stuck or would move the border.
func (b *clusterLOD) simplifyGroup(g []int, level int, opts MeshletOptions) []int {
	var merged []uint32
	for _, ci := range g {
		merged = append(merged, b.clusters[ci].indices()...)
	}
	local := map[uint32]uint32{}
	var global []uint32
	mesh := render3d.Mesh{Indices: make([]uint32, len(merged))}
	for i, v := range merged {
		l, ok := local[v]
		if !ok {
			l = uint32(len(global))
			local[v] = l
			global = append(global, v)
			p := b.positions[v]
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: p[0], Y: p[1], Z: p[2]})
		}
		mesh.Indices[i] = l
	}
	before := len(merged) / 3
	inPos := append([]math3d.Vec3(nil), mesh.Positions...)
	_, _, _, after, _, _ := mdcmDecimateMesh(&mesh, nil, nil, before/2, MeshDecimateOptions{PreserveBorders: true}, nil)
	if after == 0 || float64(after) > float64(before)*lodStuckRatio {
		return nil
	}

	// Map the result back onto the group's vertices by exact position; positions the decimator made are new vertices.
	byPos := make(map[[3]float32]uint32, len(global))
	for _, v := range global {
		byPos[b.positions[v]] = v
	}
	outGlobal := make([]uint32, len(mesh.Positions))
	outPos := make([][3]float32, len(mesh.Positions))
	var added [][3]float32
	for i, p := range mesh.Positions {
		q := lodCanon([3]float32{p.X, p.Y, p.Z})
		outPos[i] = q
		if v, ok := byPos[q]; ok {
			outGlobal[i] = v
			continue
		}
		outGlobal[i] = uint32(len(b.positions) + len(added))
		added = append(added, q)
	}
	simplified := make([]uint32, len(mesh.Indices))
	for i, l := range mesh.Indices {
		simplified[i] = outGlobal[l]
	}
	// The border must survive vertex for vertex, or neighbouring groups would crack apart.
	wantOpen, gotOpen := lodOpenEdges(merged), lodOpenEdges(simplified)
	if len(wantOpen) != len(gotOpen) {
		return nil
	}
	for e := range wantOpen {
		if !gotOpen[e] {
			return nil
		}
	}

	ms, err := meshopt.BuildMeshlets(mesh.Indices, outPos, opts.MaxVertices, opts.MaxTriangles, float32(opts.ConeWeight))
	if err != nil {
		return nil
	}
	b.positions = append(b.positions, added...)
	gid := b.groups
	b.groups++
	groupErr := 0.0
	spheres := make([][4]float64, 0, len(g))
	for _, ci := range g {
		groupErr = math.Max(groupErr, b.clusters[ci].err)
		spheres = append(spheres, b.clusters[ci].sphere)
	}
	groupErr += lodDeviation(inPos, outPos, mesh.Indices)
	sphere := lodMergeSpheres(spheres)
	for _, ci := range g {
		c := &b.clusters[ci]
		c.parentErr, c.parentSphere, c.parentGroup = groupErr, sphere, gid
	}
	return b.addMeshlets(ms, outGlobal, level, groupErr, sphere, gid)
}

// lodMergeSpheres returns a sphere enclosing every sphere of ss, so a parent's bounds never shrink below its children's and projected errors stay monotonic.
func lodMergeSpheres(ss [][4]float64) [4]float64 {
	s := ss[0]
	for _, o := range ss[1:] {
		dx, dy, dz := o[0]-s[0], o[1]-s[1], o[2]-s[2]
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		switch {
		case d+o[3] <= s[3]:
		case d+s[3] <= o[3]:
			s = o
		default:
			r := (d + s[3] + o[3]) / 2
			t := (r - s[3]) / d
			s = [4]float64{s[0] + dx*t, s[1] + dy*t, s[2] + dz*t, r * (1 + 1e-12)}
		}
	}
	return s
}

type lodDAG struct {
	Positions      []float32 `json:"positions"`
	SourceVertices []uint32  `json:"sourceVertices"`
	meshletArrays
	Level           []int     `json:"level"`
	Error           []float32 `json:"error"`
	ParentError     []float32 `json:"parentError"`
	LODBounds       []float32 `json:"lodBounds"`
	ParentLODBounds []float32 `json:"parentLodBounds"`
	Group           []int     `json:"group"`
	ParentGroup     []int     `json:"parentGroup"`
}

func (b *clusterLOD) sidecar() *lodDAG {
	var ms meshopt.Meshlets
	d := &lodDAG{SourceVertices: b.source}
	for _, p := range b.positions {
		d.Positions = append(d.Positions, p[0], p[1], p[2])
	}
	for _, c := range b.clusters {
		ms.Meshlets = append(ms.Meshlets, meshopt.Meshlet{
			VertexOffset: uint32(len(ms.Vertices)), TriangleOffset: uint32(len(ms.Triangles)),
			VertexCount: uint32(len(c.verts)), TriangleCount: uint32(len(c.tris) / 3),
		})
		ms.Vertices = append(ms.Vertices, c.verts...)
		ms.Triangles = append(ms.Triangles, c.tris...)
		d.Level = append(d.Level, c.level)
		// Errors and spheres round up alike, so a child's parent error still equals its parents' error after rounding and cuts stay watertight.
		d.Error = append(d.Error, lodUpFloat32(c.err))
		d.ParentError = append(d.ParentError, lodUpFloat32(c.parentErr))
		d.LODBounds = append(d.LODBounds, float32(c.sphere[0]), float32(c.sphere[1]), float32(c.sphere[2]), lodUpFloat32(c.sphere[3]))
		d.ParentLODBounds = append(d.ParentLODBounds, float32(c.parentSphere[0]), float32(c.parentSphere[1]), float32(c.parentSphere[2]), lodUpFloat32(c.parentSphere[3]))
		d.Group = append(d.Group, c.group)
		d.ParentGroup = append(d.ParentGroup, c.parentGroup)
	}
	d.meshletArrays, _ = newMeshletArrays(ms, b.positions)
	return d
}

// lodUpFloat32 rounds v up to float32 so stored errors and radii never understate the float64 ones.
func lodUpFloat32(v float64) float32 {
	f := float32(v)
	if float64(f) < v && !math.IsInf(float64(f), 0) {
		f = math.Nextafter32(f, float32(math.Inf(1)))
	}
	return f
}

func (b *clusterLOD) summarize(s *MeshletLODSummary) *MeshletLODSummary {
	if s == nil {
		s = &MeshletLODSummary{}
	}
	s.Clusters += len(b.clusters)
	s.Groups += b.groups
	for _, c := range b.clusters {
		for len(s.LevelTriangles) <= c.level {
			s.LevelTriangles = append(s.LevelTriangles, 0)
		}
		s.LevelTriangles[c.level] += len(c.tris) / 3
		if c.parentGroup < 0 {
			s.Roots++
		}
		s.MaxError = math.Max(s.MaxError, c.err)
	}
	return s
}

// lodDeviation is how far the simplified triangles idx over out stray from the group's input: the largest distance from an input vertex to the nearest simplified triangle. Added to the children's error it bounds the distance to the original surface at the vertices, as meshoptimizer's clusterlod accumulates its simplifier's error.
func lodDeviation(in []math3d.Vec3, out [][3]float32, idx []uint32) float64 {
	type tri struct {
		p      [3][3]float64
		c      [3]float64
		radius float64
	}
	tris := make([]tri, 0, len(idx)/3)
	for t := 0; t+2 < len(idx); t += 3 {
		var tr tri
		for k := range 3 {
			q := out[idx[t+k]]
			tr.p[k] = [3]float64{float64(q[0]), float64(q[1]), float64(q[2])}
			for d := range 3 {
				tr.c[d] += tr.p[k][d] / 3
			}
		}
		for k := range 3 {
			dx, dy, dz := tr.p[k][0]-tr.c[0], tr.p[k][1]-tr.c[1], tr.p[k][2]-tr.c[2]
			tr.radius = math.Max(tr.radius, math.Sqrt(dx*dx+dy*dy+dz*dz))
		}
		tris = append(tris, tr)
	}
	worst := 0.0
	for _, v := range in {
		p := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
		best := math.Inf(1)
		for i := range tris {
			tr := &tris[i]
			dx, dy, dz := p[0]-tr.c[0], p[1]-tr.c[1], p[2]-tr.c[2]
			if lb := math.Sqrt(dx*dx+dy*dy+dz*dz) - tr.radius; lb > 0 && lb*lb >= best {
				continue
			}
			best = math.Min(best, mlckPointTriDistSq(p, tr.p[0], tr.p[1], tr.p[2]))
		}
		worst = math.Max(worst, best)
	}
	return math.Sqrt(worst)
}
