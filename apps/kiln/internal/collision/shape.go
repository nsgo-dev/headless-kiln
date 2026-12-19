// Package collision fits game collision proxies to triangle meshes: one convex hull, an oriented box, a capsule, or an approximate convex decomposition into several hulls, and measures how well colliders cover a mesh. Results depend only on the input, so the same mesh gives the same colliders on one GOARCH.
package collision

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
)

// Kind is the shape of a collider, named as NSGo Game's collider3d and glTF loaders name it.
type Kind string

const (
	Box     Kind = "box"
	Sphere  Kind = "sphere"
	Capsule Kind = "capsule"
	Convex  Kind = "convex"
	// Trimesh is a static triangle mesh, which may be concave; Contains does not answer for it, and Measure voxelizes it instead.
	Trimesh Kind = "trimesh"
)

// Shape is one collider in world space.
type Shape struct {
	Kind Kind
	// Center and Axes place a box or capsule: Axes is a right-handed orthonormal frame, and a capsule's segment runs along Axes[1].
	Center cadcore.Vec3
	Axes   [3]cadcore.Vec3
	// Half is a box's half extents along Axes.
	Half cadcore.Vec3
	// Radius and HalfHeight are a sphere or capsule's radius and the half length of a capsule's inner segment.
	Radius, HalfHeight float64
	// Verts and Tris are a convex hull's or triangle mesh's corners and its triangles, wound counterclockwise seen from outside.
	Verts []cadcore.Vec3
	Tris  [][3]int

	normals []cadcore.Vec3
	offsets []float64
}

// convexShape wraps h as a Convex shape.
func convexShape(h hull) Shape {
	s := Shape{Kind: Convex, Verts: h.verts, Tris: h.tris}
	s.normals, s.offsets = h.planes()
	return s
}

// HullShape returns the Convex shape around pts, as NSGo Game builds a convex collider from a mesh's points, keeping at most MaxHullVertices corners.
func HullShape(pts []cadcore.Vec3) (Shape, error) {
	h, err := makeHull(pts)
	if err != nil {
		return Shape{}, ErrNoVolume
	}
	if h, err = capHull(h, MaxHullVertices); err != nil {
		return Shape{}, err
	}
	return convexShape(h), nil
}

// Volume returns the volume s encloses.
func (s Shape) Volume() float64 {
	switch s.Kind {
	case Box:
		return 8 * s.Half.X * s.Half.Y * s.Half.Z
	case Sphere, Capsule:
		r := s.Radius
		return math.Pi*r*r*2*s.HalfHeight + 4.0/3*math.Pi*r*r*r
	}
	return meshVolume(s.Verts, s.Tris)
}

// Contains reports whether p is inside s or on its surface.
func (s Shape) Contains(p cadcore.Vec3) bool {
	switch s.Kind {
	case Box:
		d := p.Sub(s.Center)
		return math.Abs(d.Dot(s.Axes[0])) <= s.Half.X && math.Abs(d.Dot(s.Axes[1])) <= s.Half.Y && math.Abs(d.Dot(s.Axes[2])) <= s.Half.Z
	case Sphere:
		return p.Sub(s.Center).LenSq() <= s.Radius*s.Radius
	case Capsule:
		d := p.Sub(s.Center)
		t := math.Max(-s.HalfHeight, math.Min(s.HalfHeight, d.Dot(s.Axes[1])))
		return d.Sub(s.Axes[1].Scale(t)).LenSq() <= s.Radius*s.Radius
	case Trimesh:
		return false
	}
	if s.normals == nil && len(s.Tris) > 0 {
		s.normals, s.offsets = hull{verts: s.Verts, tris: s.Tris}.planes()
	}
	for f, n := range s.normals {
		if n.Dot(p) > s.offsets[f] {
			return false
		}
	}
	return len(s.normals) > 0
}

// Bounds returns the world-space bounding box of s.
func (s Shape) Bounds() cadcore.BBox {
	bb := cadcore.EmptyBBox()
	verts, _ := s.Mesh()
	for _, v := range verts {
		bb.Expand(v)
	}
	return bb
}

// capsuleSegments and capsuleRings set the tessellation of a capsule's mesh: its rings have corners on both of its local horizontal axes, so the mesh's bounds are exactly the capsule's.
const (
	capsuleSegments = 16
	capsuleRings    = 4
)

// LocalMesh returns the triangles of s in its own frame (centred at Center, axes along Axes), as a glTF collider node holds them: a box's eight corners, a capsule along its local Y axis, or a hull's corners less Center.
func (s Shape) LocalMesh() ([]cadcore.Vec3, [][3]int) {
	switch s.Kind {
	case Box:
		h := s.Half
		var v []cadcore.Vec3
		for i := range 8 {
			v = append(v, cadcore.Vec3{X: sgn(i&1) * h.X, Y: sgn(i&2) * h.Y, Z: sgn(i&4) * h.Z})
		}
		// Corner i has +X when bit 0 is set, +Y for bit 1 and +Z for bit 2.
		return v, [][3]int{
			{0, 4, 6}, {0, 6, 2}, // -X
			{1, 3, 7}, {1, 7, 5}, // +X
			{0, 1, 5}, {0, 5, 4}, // -Y
			{2, 6, 7}, {2, 7, 3}, // +Y
			{0, 2, 3}, {0, 3, 1}, // -Z
			{4, 5, 7}, {4, 7, 6}, // +Z
		}
	case Sphere, Capsule:
		return capsuleMesh(s.Radius, s.HalfHeight)
	}
	v := make([]cadcore.Vec3, len(s.Verts))
	for i, p := range s.Verts {
		v[i] = p.Sub(s.Center)
	}
	return v, s.Tris
}

// Mesh returns the triangles of s in world space.
func (s Shape) Mesh() ([]cadcore.Vec3, [][3]int) {
	if s.Kind == Convex || s.Kind == Trimesh {
		return s.Verts, s.Tris
	}
	v, t := s.LocalMesh()
	out := make([]cadcore.Vec3, len(v))
	for i, p := range v {
		out[i] = s.Center.Add(s.Axes[0].Scale(p.X)).Add(s.Axes[1].Scale(p.Y)).Add(s.Axes[2].Scale(p.Z))
	}
	return out, t
}

func sgn(bit int) float64 {
	if bit != 0 {
		return 1
	}
	return -1
}

// capsuleMesh tessellates a capsule along Y with radius r and inner half length hh: a pole, capsuleRings rings per hemisphere (sharing the equator when hh is 0) and the other pole.
func capsuleMesh(r, hh float64) ([]cadcore.Vec3, [][3]int) {
	type ring struct{ y, rad float64 }
	var rings []ring
	for i := 1; i <= capsuleRings; i++ {
		th := float64(i) * math.Pi / 2 / capsuleRings
		rings = append(rings, ring{-hh - r*math.Cos(th), r * math.Sin(th)})
	}
	first := 0
	if hh == 0 {
		first = 1
	}
	for i := first; i < capsuleRings; i++ {
		ph := float64(i) * math.Pi / 2 / capsuleRings
		rings = append(rings, ring{hh + r*math.Sin(ph), r * math.Cos(ph)})
	}
	v := []cadcore.Vec3{{Y: -hh - r}}
	for _, rg := range rings {
		for s := range capsuleSegments {
			a := 2 * math.Pi * float64(s) / capsuleSegments
			v = append(v, cadcore.Vec3{X: rg.rad * math.Cos(a), Y: rg.y, Z: -rg.rad * math.Sin(a)})
		}
	}
	v = append(v, cadcore.Vec3{Y: hh + r})
	top := len(v) - 1
	at := func(ri, s int) int { return 1 + ri*capsuleSegments + s%capsuleSegments }
	var t [][3]int
	for s := range capsuleSegments {
		t = append(t, [3]int{0, at(0, s+1), at(0, s)})
	}
	for ri := 0; ri+1 < len(rings); ri++ {
		for s := range capsuleSegments {
			t = append(t, [3]int{at(ri, s), at(ri, s+1), at(ri+1, s+1)}, [3]int{at(ri, s), at(ri+1, s+1), at(ri+1, s)})
		}
	}
	last := len(rings) - 1
	for s := range capsuleSegments {
		t = append(t, [3]int{top, at(last, s), at(last, s+1)})
	}
	return v, t
}

// frameQuat returns the rotation, as x, y, z, w, that turns the standard axes onto axes.
func frameQuat(axes [3]cadcore.Vec3) [4]float64 {
	m00, m01, m02 := axes[0].X, axes[1].X, axes[2].X
	m10, m11, m12 := axes[0].Y, axes[1].Y, axes[2].Y
	m20, m21, m22 := axes[0].Z, axes[1].Z, axes[2].Z
	var q [4]float64
	switch tr := m00 + m11 + m22; {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		q = [4]float64{(m21 - m12) / s, (m02 - m20) / s, (m10 - m01) / s, s / 4}
	case m00 > m11 && m00 > m22:
		s := math.Sqrt(1+m00-m11-m22) * 2
		q = [4]float64{s / 4, (m01 + m10) / s, (m02 + m20) / s, (m21 - m12) / s}
	case m11 > m22:
		s := math.Sqrt(1+m11-m00-m22) * 2
		q = [4]float64{(m01 + m10) / s, s / 4, (m12 + m21) / s, (m02 - m20) / s}
	default:
		s := math.Sqrt(1+m22-m00-m11) * 2
		q = [4]float64{(m02 + m20) / s, (m12 + m21) / s, s / 4, (m10 - m01) / s}
	}
	if q[3] < 0 {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	return [4]float64{q[0] / l, q[1] / l, q[2] / l, q[3] / l}
}

// Rotation returns the rotation of a box or capsule's frame as a quaternion x, y, z, w.
func (s Shape) Rotation() [4]float64 {
	if s.Kind == Convex || s.Kind == Trimesh {
		return [4]float64{0, 0, 0, 1}
	}
	return frameQuat(s.Axes)
}

// Edges returns the edges of s's mesh in world space, leaving out those between coplanar triangles, for drawing s as a wireframe.
func (s Shape) Edges() [][2]cadcore.Vec3 {
	v, tris := s.Mesh()
	normals := make([]cadcore.Vec3, len(tris))
	for i, t := range tris {
		normals[i] = v[t[1]].Sub(v[t[0]]).Cross(v[t[2]].Sub(v[t[0]])).Norm()
	}
	type edge struct{ a, b int }
	faces := map[edge][]int{}
	var order []edge
	for ti, t := range tris {
		for e := range 3 {
			a, b := t[e], t[(e+1)%3]
			if a > b {
				a, b = b, a
			}
			k := edge{a, b}
			if _, ok := faces[k]; !ok {
				order = append(order, k)
			}
			faces[k] = append(faces[k], ti)
		}
	}
	var out [][2]cadcore.Vec3
	for _, k := range order {
		f := faces[k]
		if len(f) == 2 && normals[f[0]].Dot(normals[f[1]]) > 1-1e-9 {
			continue
		}
		out = append(out, [2]cadcore.Vec3{v[k.a], v[k.b]})
	}
	return out
}
