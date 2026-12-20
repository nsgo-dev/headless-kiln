package dismember

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// innerRing is where a cap's inner ring lies between its centre (0) and its rim (1), innerRise how much of the dome's height it rises, and foldSlack how far past perpendicular to the cap a triangle may turn before the cap counts as folded.
const (
	innerRing = 0.55
	innerRise = 0.7
	foldSlack = 0.17
)

// buildCap closes the loop rim, whose order winds counter-clockwise seen from outside the cap, with a dome: the rim, an inner ring and a centre raised dome times the loop's mean radius along the cap's outward normal. Its UVs map the loop's disc onto [0, 1] square, centred, so a flesh-and-bone texture draws the bone at the middle. The rim keeps the influences of the surface it closes, so the cap stays on the seam as the skeleton moves, and the inner vertices blend them. It returns the mesh, its skin, the outward normal and area, whether a triangle faces inward (folded) and false when the loop encloses no area.
func buildCap(rim []math3d.Vec3, skin []infl, dome float64) (render3d.Mesh, *scenemodel.PartSkin, math3d.Vec3, float32, bool, bool) {
	n := len(rim)
	var c math3d.Vec3
	for _, p := range rim {
		c = c.Add(p)
	}
	c = c.Scale(1 / float32(n))
	var area math3d.Vec3
	for i := range n {
		area = area.Add(rim[i].Sub(c).Cross(rim[(i+1)%n].Sub(c)))
	}
	a := area.Len() / 2
	var meanR, maxR float32
	for _, p := range rim {
		r := p.Sub(c).Len()
		meanR += r
		maxR = max(maxR, r)
	}
	meanR /= float32(n)
	if a <= 1e-12 || maxR <= 0 || math.IsNaN(float64(a)) {
		return render3d.Mesh{}, nil, math3d.Vec3{}, 0, false, false
	}
	nrm := area.Scale(1 / (2 * a))
	h := float32(dome) * meanR
	top := c.Add(nrm.Scale(h))

	m := render3d.Mesh{}
	ps := &scenemodel.PartSkin{}
	all := blendInfl(skin)
	for i := range n {
		m.Positions = append(m.Positions, rim[i])
		ps.Joints = append(ps.Joints, skin[i].j)
		ps.Weights = append(ps.Weights, skin[i].w)
	}
	for i := range n {
		// The inner ring lies flat in the cap's plane, so a rim that zigzags along the limb does not fold the dome.
		d := rim[i].Sub(c)
		d = d.Sub(nrm.Scale(d.Dot(nrm)))
		q := c.Add(d.Scale(innerRing)).Add(nrm.Scale(h * innerRise))
		m.Positions = append(m.Positions, q)
		in := blendInfl([]infl{skin[i], all})
		ps.Joints = append(ps.Joints, in.j)
		ps.Weights = append(ps.Weights, in.w)
	}
	m.Positions = append(m.Positions, top)
	ps.Joints = append(ps.Joints, all.j)
	ps.Weights = append(ps.Weights, all.w)
	ci := uint32(2 * n)
	for i := range n {
		j := (i + 1) % n
		r0, r1 := uint32(i), uint32(j)
		q0, q1 := uint32(n+i), uint32(n+j)
		m.Indices = append(m.Indices, r0, r1, q1, r0, q1, q0, q0, q1, ci)
	}

	// Smooth normals, area weighted, and a planar UV disc.
	m.Normals = make([]math3d.Vec3, len(m.Positions))
	folded := false
	for t := 0; t+2 < len(m.Indices); t += 3 {
		i0, i1, i2 := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		fn := m.Positions[i1].Sub(m.Positions[i0]).Cross(m.Positions[i2].Sub(m.Positions[i0]))
		// A triangle turned more than about 100 degrees from the cap's normal faces into the limb.
		if fn.Dot(nrm) < -foldSlack*fn.Len() {
			folded = true
		}
		for _, v := range [3]uint32{i0, i1, i2} {
			m.Normals[v] = m.Normals[v].Add(fn)
		}
	}
	for v := range m.Normals {
		if m.Normals[v].LenSq() > 0 {
			m.Normals[v] = m.Normals[v].Norm()
		} else {
			m.Normals[v] = nrm
		}
	}
	tan, bit := planeBasis(nrm)
	if folded {
		// A loop that is not star-shaped around its centre folds the dome; clipping ears off its outline in the cap's plane closes it flat instead.
		if idx, ok := earClip(rim, c, tan, bit); ok {
			m = render3d.Mesh{Positions: slices.Clone(rim), Indices: idx, Normals: make([]math3d.Vec3, n)}
			for v := range m.Normals {
				m.Normals[v] = nrm
			}
			ps = &scenemodel.PartSkin{Joints: ps.Joints[:n:n], Weights: ps.Weights[:n:n]}
			folded = false
		}
	}
	m.UVs = make([]math3d.Vec2, len(m.Positions))
	for v, p := range m.Positions {
		d := p.Sub(c)
		m.UVs[v] = math3d.Vec2{X: 0.5 + 0.5*d.Dot(tan)/maxR, Y: 0.5 - 0.5*d.Dot(bit)/maxR}
	}
	return m, ps, nrm, a, folded, true
}

// earClip triangulates the loop rim projected onto the plane through c spanned by tan and bit, in which it winds counter-clockwise, by clipping ears; ok is false when the projected outline crosses itself and no ear is left.
func earClip(rim []math3d.Vec3, c, tan, bit math3d.Vec3) ([]uint32, bool) {
	n := len(rim)
	pts := make([][2]float64, n)
	for i, p := range rim {
		d := p.Sub(c)
		pts[i] = [2]float64{float64(d.Dot(tan)), float64(d.Dot(bit))}
	}
	cross := func(a, b, c [2]float64) float64 {
		return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
	}
	inside := func(p, a, b, c [2]float64) bool {
		return cross(a, b, p) >= 0 && cross(b, c, p) >= 0 && cross(c, a, p) >= 0
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	var out []uint32
	for len(idx) > 3 {
		clipped := false
		for k := range idx {
			i0, i1, i2 := idx[(k+len(idx)-1)%len(idx)], idx[k], idx[(k+1)%len(idx)]
			a, b, cc := pts[i0], pts[i1], pts[i2]
			if cross(a, b, cc) <= 0 {
				continue
			}
			ear := true
			for _, j := range idx {
				if j != i0 && j != i1 && j != i2 && pts[j] != a && pts[j] != b && pts[j] != cc && inside(pts[j], a, b, cc) {
					ear = false
					break
				}
			}
			if !ear {
				continue
			}
			out = append(out, uint32(i0), uint32(i1), uint32(i2))
			idx = slices.Delete(idx, k, k+1)
			clipped = true
			break
		}
		if !clipped {
			return nil, false
		}
	}
	if cross(pts[idx[0]], pts[idx[1]], pts[idx[2]]) <= 0 {
		return nil, false
	}
	out = append(out, uint32(idx[0]), uint32(idx[1]), uint32(idx[2]))
	return out, true
}

// planeBasis returns two unit axes spanning the plane normal to n, the first along the world axis least aligned with n.
func planeBasis(n math3d.Vec3) (math3d.Vec3, math3d.Vec3) {
	axis := math3d.Vec3{X: 1}
	ax, ay, az := abs32(n.X), abs32(n.Y), abs32(n.Z)
	if ay < ax && ay <= az {
		axis = math3d.Vec3{Y: 1}
	} else if az < ax && az < ay {
		axis = math3d.Vec3{Z: 1}
	}
	t := axis.Sub(n.Scale(axis.Dot(n))).Norm()
	return t, n.Cross(t)
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// blendInfl averages the influences of vs, keeping the four largest joints and normalising them, ties broken by joint index.
func blendInfl(vs []infl) infl {
	sum := map[uint16]float32{}
	for _, v := range vs {
		ws := [4]float32{v.w.X, v.w.Y, v.w.Z, v.w.W}
		total := ws[0] + ws[1] + ws[2] + ws[3]
		if total <= 0 {
			continue
		}
		for i, w := range ws {
			if w > 0 {
				sum[v.j[i]] += w / total
			}
		}
	}
	type jw struct {
		j uint16
		w float32
	}
	list := make([]jw, 0, len(sum))
	for j, w := range sum {
		list = append(list, jw{j, w})
	}
	slices.SortFunc(list, func(a, b jw) int {
		if a.w != b.w {
			return cmp.Compare(b.w, a.w)
		}
		return cmp.Compare(a.j, b.j)
	})
	if len(list) > 4 {
		list = list[:4]
	}
	var out infl
	var total float32
	for _, e := range list {
		total += e.w
	}
	if total <= 0 {
		out.w = math3d.Vec4{X: 1}
		return out
	}
	ws := [4]float32{}
	for i, e := range list {
		out.j[i] = e.j
		ws[i] = e.w / total
	}
	out.w = math3d.Vec4{X: ws[0], Y: ws[1], Z: ws[2], W: ws[3]}
	return out
}

// appendCap merges a cap's mesh into d's one cap part, adding the part on the first cap.
func appendCap(d *scenemodel.Drawable, m render3d.Mesh, skin *scenemodel.PartSkin, mat scenemodel.Material, matID uint32, mm *scenemesh.MeshMutator) {
	if len(d.Parts) == 0 {
		d.Parts = append(d.Parts, scenemodel.Part{MeshID: mm.Next, Material: mat, MaterialID: matID, Skin: &scenemodel.PartSkin{}})
		mm.Next++
	}
	p := &d.Parts[0]
	base := uint32(len(p.Mesh.Positions))
	p.Mesh.Positions = append(p.Mesh.Positions, m.Positions...)
	p.Mesh.Normals = append(p.Mesh.Normals, m.Normals...)
	p.Mesh.UVs = append(p.Mesh.UVs, m.UVs...)
	for _, i := range m.Indices {
		p.Mesh.Indices = append(p.Mesh.Indices, base+i)
	}
	p.Skin.Joints = append(p.Skin.Joints, skin.Joints...)
	p.Skin.Weights = append(p.Skin.Weights, skin.Weights...)
}
