package scenemesh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// repairPart is one part of an object being repaired, with the offset of its vertices in the object's welded input.
type repairPart struct {
	d     *scenemodel.Drawable
	pi    int
	world math3d.Mat4
	inv   math3d.Mat4
	base  int
	tri0  int // first of its triangles in the object's input
	ntris int
}

// repairMeshes runs meshrepair over the visible parts of every object in world space, so a solid split across parts and nodes is welded and closed as one, and writes the result back into each part: welded vertices move onto one position, dropped triangles go, flipped ones change winding (with normals turned for vertices only they use), and every filled hole adds triangles with their own flat-shaded vertices to a part beside it. Parts left without triangles are removed. checkMeshModifiers has already refused skinned parts.
func RepairMeshes(b *scenemodel.Built, mm *MeshMutator) (meshrepair.Report, error) {
	var total meshrepair.Report
	var order []string
	groups := map[string][]*scenemodel.Drawable{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		id := d.Object
		if id == "" {
			id = d.Node.Name
		}
		if _, ok := groups[id]; !ok {
			order = append(order, id)
		}
		groups[id] = append(groups[id], d)
	}
	emptied := map[*scenemodel.Drawable][]int{}
	for _, id := range order {
		var parts []repairPart
		var verts [][3]float64
		var tris [][3]int32
		bmin, bmax := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, d := range groups[id] {
			wm := d.Node.WorldMatrix()
			inv, ok := wm.Inverse()
			if !ok {
				continue
			}
			flip := scenecore1.Mat3Det(wm) < 0
			for pi := range d.Parts {
				m := d.Parts[pi].Mesh
				if len(m.Positions) < 3 {
					continue
				}
				rp := repairPart{d: d, pi: pi, world: wm, inv: inv, base: len(verts), tri0: len(tris)}
				for _, p := range m.Positions {
					w := wm.TransformPoint(p)
					v := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
					for k := range 3 {
						bmin[k], bmax[k] = min(bmin[k], v[k]), max(bmax[k], v[k])
					}
					verts = append(verts, v)
				}
				scenecore2.ForEachTriangle(m, func(i0, i1, i2 int) {
					if flip {
						i1, i2 = i2, i1
					}
					tris = append(tris, [3]int32{int32(rp.base + i0), int32(rp.base + i1), int32(rp.base + i2)})
				})
				rp.ntris = len(tris) - rp.tri0
				parts = append(parts, rp)
			}
		}
		if len(tris) == 0 {
			continue
		}
		diagLen := math.Sqrt((bmax[0]-bmin[0])*(bmax[0]-bmin[0]) + (bmax[1]-bmin[1])*(bmax[1]-bmin[1]) + (bmax[2]-bmin[2])*(bmax[2]-bmin[2]))
		res := meshrepair.Repair(verts, tris, meshrepair.Tolerance(diagLen))
		addReport(&total, res.Report)
		if !res.Changed() {
			continue
		}
		for pi := range parts {
			rp := &parts[pi]
			m, vc := rebuildRepairedPart(rp, parts, res, verts, tris)
			if len(m.Indices) == 0 {
				emptied[rp.d] = append(emptied[rp.d], rp.pi)
				continue
			}
			if err := mm.Set(rp.d, rp.pi, m, vc, nil, "-repair"); err != nil {
				return total, err
			}
		}
	}
	for d, pis := range emptied {
		slices.Sort(pis)
		for i := len(pis) - 1; i >= 0; i-- {
			d.Parts = slices.Delete(d.Parts, pis[i], pis[i]+1)
		}
	}
	return total, nil
}

func addReport(t *meshrepair.Report, r meshrepair.Report) {
	t.WeldedVertices += r.WeldedVertices
	t.DegenerateTriangles += r.DegenerateTriangles
	t.DuplicateTriangles += r.DuplicateTriangles
	t.FlippedTriangles += r.FlippedTriangles
	t.HolesFilled += r.HolesFilled
	t.FillTriangles += r.FillTriangles
	t.BoundaryEdges += r.BoundaryEdges
	t.NonManifoldEdges += r.NonManifoldEdges
}

// rebuildRepairedPart returns part rp's mesh and vertex colours after the repair res of its object, whose input was verts and tris.
func rebuildRepairedPart(rp *repairPart, parts []repairPart, res meshrepair.Result, verts [][3]float64, tris [][3]int32) (render3d.Mesh, []math3d.Vec4) {
	p := &rp.d.Parts[rp.pi]
	m := scenecore2.CloneMesh(p.Mesh)
	m.LinearColors = append([]math3d.Vec4(nil), p.Mesh.LinearColors...)
	vc := append([]math3d.Vec4(nil), p.VertexColors...)
	n := len(m.Positions)
	flip := scenecore1.Mat3Det(rp.world) < 0
	owner := func(g int32) *repairPart {
		for i := range parts {
			if int(g) >= parts[i].base && (i+1 == len(parts) || int(g) < parts[i+1].base) {
				return &parts[i]
			}
		}
		return nil
	}

	// Move welded vertices onto their weld's first vertex, copying its local position when it shares this part's transform so the two stay bit-identical.
	first := make([]int32, len(res.Verts))
	for i := range first {
		first[i] = -1
	}
	for g, w := range res.Map {
		if first[w] < 0 {
			first[w] = int32(g)
		}
	}
	local := func(w int32) math3d.Vec3 {
		if w < int32(len(first)) && first[w] >= 0 {
			if o := owner(first[w]); o != nil && o.world == rp.world {
				return o.d.Parts[o.pi].Mesh.Positions[int(first[w])-o.base]
			}
		}
		v := res.Verts[w]
		return rp.inv.TransformPoint(math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
	}
	for i := range n {
		g := rp.base + i
		if w := res.Map[g]; res.Verts[w] != verts[g] {
			m.Positions[i] = local(w)
		}
	}

	// Keep this part's surviving triangles in the repaired winding, and add the fill triangles that border it.
	keptUse, flippedUse := make([]int, n), make([]int, n)
	var idx []uint32
	var picked []int
	var fills []meshrepair.Tri
	for _, t := range res.Tris {
		src := int(t.Src)
		if src < rp.tri0 || src >= rp.tri0+rp.ntris {
			continue
		}
		if t.Fill {
			fills = append(fills, t)
			continue
		}
		in := tris[src]
		c := [3]int{int(in[0]) - rp.base, int(in[1]) - rp.base, int(in[2]) - rp.base}
		turned := !sameRepairWinding(t.V, in, res.Map)
		if turned {
			c[1], c[2] = c[2], c[1]
		}
		if flip {
			c[1], c[2] = c[2], c[1]
		}
		for _, v := range c {
			if turned {
				flippedUse[v]++
			} else {
				keptUse[v]++
			}
		}
		idx = append(idx, uint32(c[0]), uint32(c[1]), uint32(c[2]))
		picked = append(picked, src-rp.tri0)
	}
	m.Faces = meshfaces.Pick(m.Faces, rp.ntris, picked)
	if len(m.Normals) == n {
		for i := range n {
			if flippedUse[i] > 0 && keptUse[i] == 0 {
				m.Normals[i] = m.Normals[i].Neg()
			}
		}
	}

	// A fill vertex copies the attributes of this part's vertex at the same weld, or else of the first corner of the triangle beside the hole.
	donorOf := map[int32]int{}
	for i := range n {
		if _, ok := donorOf[res.Map[rp.base+i]]; !ok {
			donorOf[res.Map[rp.base+i]] = i
		}
	}
	for _, f := range fills {
		t := f.V
		var c [3]int
		var pos [3]math3d.Vec3
		for k, w := range t {
			pos[k] = local(w)
		}
		if flip {
			pos[1], pos[2] = pos[2], pos[1]
			t[1], t[2] = t[2], t[1]
		}
		nrm := pos[1].Sub(pos[0]).Cross(pos[2].Sub(pos[0])).Norm()
		for k, w := range t {
			donor, ok := donorOf[w]
			if !ok {
				donor = int(tris[f.Src][0]) - rp.base
			}
			c[k] = appendRepairVertex(&m, &vc, donor, pos[k], nrm)
		}
		idx = append(idx, uint32(c[0]), uint32(c[1]), uint32(c[2]))
	}
	m.Faces = meshfaces.Append(m.Faces, len(picked), nil, len(fills))
	m.Indices = idx
	return m, vc
}

// sameRepairWinding reports whether the repaired triangle w runs the same way round as input triangle in.
func sameRepairWinding(w, in [3]int32, mapping []int32) bool {
	a, b := mapping[in[0]], mapping[in[1]]
	for k := range 3 {
		if w[k] == a {
			return w[(k+1)%3] == b
		}
	}
	return true
}

// appendRepairVertex appends a vertex at pos with normal nrm to m, copying every other attribute (and the part's vertex colour) from vertex donor, and returns its index.
func appendRepairVertex(m *render3d.Mesh, vc *[]math3d.Vec4, donor int, pos, nrm math3d.Vec3) int {
	n := len(m.Positions)
	m.Positions = append(m.Positions, pos)
	if len(m.Normals) == n {
		m.Normals = append(m.Normals, nrm)
	}
	if len(m.UVs) == n {
		m.UVs = append(m.UVs, m.UVs[donor])
	}
	if len(m.UV2s) == n {
		m.UV2s = append(m.UV2s, m.UV2s[donor])
	}
	if len(m.Tangents) == n {
		m.Tangents = append(m.Tangents, m.Tangents[donor])
	}
	if len(m.Colors) == n {
		m.Colors = append(m.Colors, m.Colors[donor])
	}
	if len(m.LinearColors) == n {
		m.LinearColors = append(m.LinearColors, m.LinearColors[donor])
	}
	if len(*vc) == n {
		*vc = append(*vc, (*vc)[donor])
	}
	return n
}
