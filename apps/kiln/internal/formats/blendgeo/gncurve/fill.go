package gncurve

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The modes and fill rules of Fill Curve, as its menus number them.
const (
	fillTriangles = 0
	fillNgons     = 1
	fillEvenOdd   = 0
	fillNonZero   = 1
)

// fillCurve fills the curves of each Group ID in the XY plane: a mesh of all their evaluated points, flattened, an open curve closed, and the points where curves cross, with faces up over each area the curves enclose by the fill rule, Even-Odd filling where a point lies inside an odd number of curves and Non-Zero where the curves wind round it on balance (blendcurve.FillLoops). Triangles are the constrained Delaunay triangulation of the outlines; N-gons each area's outline, an area with holes its triangles merged across their shortest edges first, as far as faces that pass no point twice allow, which splits it as Blender does. The faces' order and first corners are kiln's own; Blender orders them as its triangulator finds them.
func fillCurve(x *gn.Exec) error {
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	rule, err := x.Single("Fill Rule", gn.TMenu)
	if err != nil {
		return err
	}
	group, err := x.Field("Group ID", gn.TInt)
	if err != nil {
		return err
	}
	g, err := x.Geometry("Curve")
	if err != nil {
		return err
	}
	out := g.Copy()
	out.Curves = nil
	c := g.Curves
	if c == nil || c.Size(gn.Curve) == 0 {
		x.Set("Mesh", gn.GeometryValue(out))
		return nil
	}
	ids, err := gn.NewContext(c, gn.Curve).EvalFull(group)
	if err != nil {
		return err
	}
	e := evaluate(c)
	pts := make([][2]float64, len(e.pos))
	for i, p := range e.pos {
		pts[i] = [2]float64{float64(float32(p[0])), float64(float32(p[1]))}
	}
	var order []int32
	byID := map[int32][]int{}
	for k := range c.Size(gn.Curve) {
		if int(e.offsets[k+1]-e.offsets[k]) < 3 {
			continue
		}
		id := ids.Int(k)
		if _, ok := byID[id]; !ok {
			order = append(order, id)
		}
		byID[id] = append(byID[id], k)
	}
	slices.Sort(order)
	var faces [][]int
	var more []v3
	extra := 0
	for _, id := range order {
		var loops [][]int
		for _, k := range byID[id] {
			loop := make([]int, 0, e.offsets[k+1]-e.offsets[k])
			for i := e.offsets[k]; i < e.offsets[k+1]; i++ {
				loop = append(loop, int(i))
			}
			loops = append(loops, loop)
		}
		fs, cross, err := blendcurve.FillLoops(pts, loops, int(rule.I[0]) == fillNonZero, int(mode.I[0]) == fillNgons)
		if err != nil {
			return fmt.Errorf("its curves of group %d could not be filled: %w", id, err)
		}
		// The points where curves cross follow the evaluated points, after those of the groups before.
		base := len(pts) + extra
		for _, f := range fs {
			for i, v := range f {
				if v >= len(pts) {
					f[i] = base + v - len(pts)
				}
			}
		}
		for _, c := range cross {
			a, b := e.pos[c.A], e.pos[c.B]
			more = append(more, v3{a[0] + (b[0]-a[0])*c.T, a[1] + (b[1]-a[1])*c.T, a[2] + (b[2]-a[2])*c.T})
		}
		extra += len(cross)
		faces = append(faces, fs...)
	}
	out.Mesh = facesMesh(append(slices.Clone(e.pos), more...), faces)
	x.Set("Mesh", gn.GeometryValue(out))
	return nil
}

// facesMesh returns a mesh of points pos flattened to Z zero and faces, its edges in the order the faces first meet them and every face sharp.
func facesMesh(pos []v3, faces [][]int) *gn.Mesh {
	m := &gn.Mesh{FaceOffsets: []int32{0}}
	flat := make([]v3, len(pos))
	for i, p := range pos {
		flat[i] = v3{p[0], p[1], 0}
	}
	seen := map[[2]int32]bool{}
	for _, f := range faces {
		for i, a := range f {
			b := f[(i+1)%len(f)]
			m.CornerVerts = append(m.CornerVerts, int32(a))
			key := [2]int32{int32(min(a, b)), int32(max(a, b))}
			if !seen[key] {
				seen[key] = true
				m.Edges = append(m.Edges, [2]int32{int32(a), int32(b)})
			}
		}
		m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(flat)})
	sharp := gn.NewArray(gn.TBool, len(faces))
	for i := range faces {
		sharp.SetBool(i, true)
	}
	m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sharp})
	_ = m.EnsureCornerEdges()
	return m
}
