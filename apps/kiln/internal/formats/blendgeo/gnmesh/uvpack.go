package gnmesh

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// uvPackIslands moves the UV islands of the selected faces into the box from Bottom Left to Top Right, as PackUVIslands does. An island is the faces joined by edges whose two ends have the same UV on both sides. Faces that are not selected keep their UVs.
func uvPackIslands(x *gn.Exec) error {
	uv, err := x.Field("UV", gn.TVector)
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	margin, err := x.Single("Margin", gn.TFloat)
	if err != nil {
		return err
	}
	rotate, err := x.Single("Rotate", gn.TBool)
	if err != nil {
		return err
	}
	bl, err := x.Single("Bottom Left", gn.TVector)
	if err != nil {
		return err
	}
	tr, err := x.Single("Top Right", gn.TVector)
	if err != nil {
		return err
	}
	opts := PackOptions{Margin: float64(margin.Float(0)), Rotate: rotate.Bool(0), Min: vec2(bl.Vec(0)), Max: vec2(tr.Vec(0))}
	x.SetField("UV", gn.FromInput(gn.TVector, meshInput{t: gn.TVector, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		uvs, err := c.On(gn.Corner).Eval(uv)
		if err != nil {
			return nil, err
		}
		on, err := c.On(gn.Face).Eval(sel)
		if err != nil {
			return nil, err
		}
		a := packMeshUVs(t, uvs, on, opts)
		if c.Domain == gn.Corner {
			return a, nil
		}
		return t.m.Adapt(a, gn.Corner, c.Domain)
	}}))
	return nil
}

func vec2(v gn.Vec3) [2]float64 { return [2]float64{float64(v.X), float64(v.Y)} }

// PackOptions configures PackUVIslands: the margin as Blender's Pack UV Islands node takes it, whether islands may turn, and the box's bottom-left and top-right corners.
type PackOptions struct {
	Margin   float64
	Rotate   bool
	Min, Max [2]float64
}

// PackUVIslands moves islands, each a list of faces given by their corners' UVs in order, into the box of opts, scaled alike as large as they fit without overlapping, and returns their UVs in the same layout. It is the packing of Blender 5.2's Pack UV Islands node as far as observed through its Python API: each island keeps a margin around its bounding box of Margin/10 times the sum of the square roots of the islands' UV areas, before scaling, and the layout fills the box by its tighter side.
//
// Blender's own placement is not reproduced: islands are placed largest first, each at the corner of an island already placed that keeps the packed bounds smallest relative to the box (of equal ones the nearest the box's corner), and Rotate only lets an island turn by 90 degrees. Bounding boxes are packed whatever the node's Method. A layout without ties, such as islands of distinct sizes, can land where Blender puts it.
func PackUVIslands(islands [][][][2]float64, opts PackOptions) [][][][2]float64 {
	boxes := make([]*packIsland, len(islands))
	for i, faces := range islands {
		is := &packIsland{lo: [2]float64{math.Inf(1), math.Inf(1)}}
		hi := [2]float64{math.Inf(-1), math.Inf(-1)}
		for _, f := range faces {
			var area float64
			for k, p := range f {
				q := f[(k+1)%len(f)]
				area += p[0]*q[1] - q[0]*p[1]
				for d := range 2 {
					is.lo[d], hi[d] = min(is.lo[d], p[d]), max(hi[d], p[d])
				}
			}
			is.area += math.Abs(area) / 2
		}
		if is.lo[0] > hi[0] {
			is.lo = [2]float64{}
		} else {
			is.size = [2]float64{hi[0] - is.lo[0], hi[1] - is.lo[1]}
		}
		boxes[i] = is
	}
	scale, pad := packLayout(boxes, opts)
	out := make([][][][2]float64, len(islands))
	for i, faces := range islands {
		is := boxes[i]
		out[i] = make([][][2]float64, len(faces))
		for j, f := range faces {
			out[i][j] = make([][2]float64, len(f))
			for k, p := range f {
				l := [2]float64{p[0] - is.lo[0], p[1] - is.lo[1]}
				if is.turned {
					l = [2]float64{is.size[1] - l[1], l[0]}
				}
				out[i][j][k] = [2]float64{opts.Min[0] + (is.at[0]+pad+l[0])*scale, opts.Min[1] + (is.at[1]+pad+l[1])*scale}
			}
		}
	}
	return out
}

// packIsland is an island's UV bounding box and area, and where packing puts it.
type packIsland struct {
	lo, size [2]float64
	area     float64
	// at is the corner of the island's box in the packed layout, margin included, and turned whether it lies turned by 90 degrees.
	at     [2]float64
	turned bool
}

// packMeshUVs returns uvs with the islands of the faces sel selects packed by PackUVIslands.
func packMeshUVs(t *topo, uvs, sel *gn.Array, opts PackOptions) *gn.Array {
	m := t.m
	on := make([]bool, m.Faces())
	for f := range on {
		on[f] = sel.Bool(f)
	}
	next := func(c int32) int32 {
		f := t.cornerFace[c]
		if c+1 == m.FaceOffsets[f+1] {
			return m.FaceOffsets[f]
		}
		return c + 1
	}
	same := func(a, b int32) bool { return uvs.Vec(int(a)) == uvs.Vec(int(b)) }
	root := make([]int32, m.Faces())
	for f := range root {
		root[f] = int32(f)
	}
	find := func(f int32) int32 {
		for root[f] != f {
			root[f] = root[root[f]]
			f = root[f]
		}
		return f
	}
	for _, cs := range t.edgeCorners {
		for i, c1 := range cs {
			for _, c2 := range cs[i+1:] {
				f1, f2 := t.cornerFace[c1], t.cornerFace[c2]
				if !on[f1] || !on[f2] {
					continue
				}
				n1, n2 := next(c1), next(c2)
				opposite := m.CornerVerts[c1] == m.CornerVerts[n2]
				if opposite && same(c1, n2) && same(n1, c2) || !opposite && same(c1, c2) && same(n1, n2) {
					a, b := find(f1), find(f2)
					root[max(a, b)] = min(a, b)
				}
			}
		}
	}
	var islands [][][][2]float64
	var members [][]int
	ids := map[int32]int{}
	for f := range m.Faces() {
		if !on[f] {
			continue
		}
		r := find(int32(f))
		id, ok := ids[r]
		if !ok {
			id = len(islands)
			ids[r] = id
			islands = append(islands, nil)
			members = append(members, nil)
		}
		face := make([][2]float64, 0, m.FaceOffsets[f+1]-m.FaceOffsets[f])
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			face = append(face, vec2(uvs.Vec(int(c))))
		}
		islands[id] = append(islands[id], face)
		members[id] = append(members[id], f)
	}
	packed := PackUVIslands(islands, opts)
	out := gn.NewArray(gn.TVector, len(m.CornerVerts))
	for c := range m.CornerVerts {
		out.SetVec(c, uvs.Vec(c))
	}
	for id, fs := range members {
		for j, f := range fs {
			for k, p := range packed[id][j] {
				out.SetVec(int(m.FaceOffsets[f])+k, gn.Vec3{X: float32(p[0]), Y: float32(p[1])})
			}
		}
	}
	return out
}

// packLayout places islands, setting each one's at and turned, and returns the scale that fits the layout in the box and the margin around each island before scaling.
func packLayout(islands []*packIsland, opts PackOptions) (scale, pad float64) {
	if len(islands) == 0 {
		return 1, 0
	}
	for _, is := range islands {
		pad += math.Sqrt(is.area)
	}
	pad *= opts.Margin / 10
	box := [2]float64{opts.Max[0] - opts.Min[0], opts.Max[1] - opts.Min[1]}
	order := make([]*packIsland, len(islands))
	copy(order, islands)
	slices.SortStableFunc(order, func(a, b *packIsland) int { return cmp.Compare(b.size[0]*b.size[1], a.size[0]*a.size[1]) })
	type rect struct{ at, size [2]float64 }
	var placed []rect
	var bounds [2]float64
	// fit is how far a layout reaching bounds b overfills the box: the inverse of the scale that would fit it.
	fit := func(b [2]float64) float64 {
		f := 0.0
		for k := range 2 {
			if box[k] > 0 {
				f = max(f, b[k]/box[k])
			}
		}
		return f
	}
	overlaps := func(r rect) bool {
		const eps = 1e-9
		for _, p := range placed {
			if r.at[0] < p.at[0]+p.size[0]-eps && p.at[0] < r.at[0]+r.size[0]-eps && r.at[1] < p.at[1]+p.size[1]-eps && p.at[1] < r.at[1]+r.size[1]-eps {
				return true
			}
		}
		return false
	}
	for _, is := range order {
		sizes := [][2]float64{{is.size[0] + 2*pad, is.size[1] + 2*pad}}
		if opts.Rotate {
			sizes = append(sizes, [2]float64{is.size[1] + 2*pad, is.size[0] + 2*pad})
		}
		spots := [][2]float64{{0, 0}}
		for _, p := range placed {
			spots = append(spots, [2]float64{p.at[0], p.at[1] + p.size[1]}, [2]float64{p.at[0] + p.size[0], p.at[1]})
		}
		best, bestFit, bestTurned := rect{}, math.Inf(1), false
		for turn, size := range sizes {
			for _, at := range spots {
				r := rect{at: at, size: size}
				if overlaps(r) {
					continue
				}
				f := fit([2]float64{max(bounds[0], at[0]+size[0]), max(bounds[1], at[1]+size[1])})
				// Ties go to the spot nearest the corner by the sum of its coordinates, then the one further left, then to the island unturned, which is how Blender settles the layouts observed.
				d, bd := at[0]+at[1], best.at[0]+best.at[1]
				if f < bestFit-1e-12 || f <= bestFit+1e-12 && (d < bd-1e-12 || d <= bd+1e-12 && at[0] < best.at[0]-1e-12) {
					best, bestFit, bestTurned = r, f, turn == 1
				}
			}
		}
		placed = append(placed, best)
		is.at, is.turned = best.at, bestTurned
		bounds = [2]float64{max(bounds[0], best.at[0]+best.size[0]), max(bounds[1], best.at[1]+best.size[1])}
	}
	if f := fit(bounds); f > 0 {
		return 1 / f, pad
	}
	return 1, pad
}
