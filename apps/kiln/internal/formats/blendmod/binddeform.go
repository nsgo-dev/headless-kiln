package blendmod

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The flags of the Mesh Deform, Surface Deform and Laplacian Deform modifiers.
const (
	meshDeformInvert   = 1
	meshDeformDynamic  = 2
	surfaceBound       = 1
	surfaceInvert      = 2
	surfaceSparse      = 4
	laplacianDefBound  = 1
	laplacianDefInvert = 2
	surfaceModeTri     = 0
	surfaceModePolygon = 1
	surfaceModeCentred = 2
)

// MeshDeform is the Mesh Deform modifier with its bind data, as Blender's evaluated meshes show it: the harmonic coordinates of Joshi et al. (2007) over the cage, solved on a grid when binding. A static bind stores, for each vertex, weights over the cage's vertices and the cage's vertices as they were; each vertex moves by the weighted mean of how far the cage's vertices have moved since, turned and scaled from the cage's space into the object's by the two objects' current transforms, so moving the cage object alone moves nothing. A dynamic bind stores the grid instead, a cube of cells over the cage's space with weights at each cell's centre (those outside the cage the weights of a point on its surface), and which vertices lay inside the cage; each of those is placed in the cage's space by the objects' current transforms and takes the weights there, trilinear between the eight centres around it, its cell found by dropping the fraction toward zero (so just below the first centre the weights extend past it) and the centres past the grid's edge taken at the edge, divided by their sum. A vertex whose weights sum to zero or less, or that lay outside the cage, stays put. The vertex group weight blends each vertex between where it was and where it goes. An unbound modifier leaves the mesh as it is, as Blender does; a mesh or cage whose vertex count, the cage's after its own modifiers, has changed since binding is an error, and so is a cage with modifiers or shape keys that are not evaluated for it.
func MeshDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	cage := md.Objects["object"]
	bound := v.Float32s("bindcagecos")
	cm, made := md.ReadMesh(cage)
	if cm == nil || bound == nil {
		return m, nil
	}
	flag := v.Int("flag")
	switch {
	case !made && (hasModifiers(cage) || len(cm.ShapeKeys) > 0):
		return nil, errors.New("a cage with modifiers or shape keys of its own is not evaluated")
	case int(v.Int("totvert")) != len(m.Positions):
		return nil, errors.New("a mesh whose vertex count changed since it was bound is not evaluated")
	case int(v.Int("totcagevert")) != len(cm.Positions) || len(bound) < 3*len(cm.Positions):
		return nil, errors.New("a cage whose vertex count changed since it was bound is not evaluated")
	}
	// The bound cage positions are in the space the bind matrix takes the cage's to.
	var bindMat blend.Mat4
	copy(bindMat[:], v.Floats("bindmat"))
	unbind, ok := bindMat.Inverse()
	if !ok {
		return nil, errors.New("the bind matrix is singular")
	}
	moves := make([][3]float64, len(cm.Positions))
	for c, p := range cm.Positions {
		rest := unbind.Point([3]float64{float64(bound[3*c]), float64(bound[3*c+1]), float64(bound[3*c+2])})
		moves[c] = sub(f64(p), rest)
	}
	toCage, toObject := localTo(o, cage)
	weights := groupWeights(o, m, v.String("defgrp_name"), flag&meshDeformInvert != 0)
	if flag&meshDeformDynamic != 0 {
		grid, err := newDynamicGrid(v, len(m.Positions))
		if err != nil {
			return nil, err
		}
		return moved(m, func(i int, p [3]float64) [3]float64 {
			d, ok := grid.move(i, toCage.Point(p), moves)
			if !ok {
				return p
			}
			return add(p, scale3(toObject.Vector(d), weightAt(weights, i)))
		}), nil
	}
	influences := v.Elems("bindinfluences")
	offsets := v.Int32s("bindoffsets")
	if len(offsets) < len(m.Positions)+1 {
		return nil, errors.New("the bind data is incomplete")
	}
	disp := make([][3]float64, len(m.Positions))
	for i := range disp {
		var sum float64
		var d [3]float64
		for k := offsets[i]; k < offsets[i+1] && int(k) < len(influences); k++ {
			c, w := int(influences[k].Int("vertex")), influences[k].Float("weight")
			if c < 0 || c >= len(moves) {
				continue
			}
			sum += w
			d = add(d, scale3(moves[c], w))
		}
		if sum != 0 {
			disp[i] = scale3(toObject.Vector(d), weightAt(weights, i)/sum)
		}
	}
	return moved(m, func(i int, p [3]float64) [3]float64 { return add(p, disp[i]) }), nil
}

// dynamicGrid is a dynamic Mesh Deform bind: a cube of size³ cells from min, each width wide, x running fastest, each cell's centre holding weights over the cage's vertices; and which vertices lay inside the cage.
type dynamicGrid struct {
	size    int
	min     [3]float64
	width   float64
	cells   [][]meshDeformInfluence
	unbound []bool
}

type meshDeformInfluence struct {
	vertex int
	weight float64
}

func newDynamicGrid(v blend.Value, verts int) (*dynamicGrid, error) {
	g := &dynamicGrid{size: int(v.Int("dyngridsize")), width: v.Float("dyncellwidth")}
	copy(g.min[:], v.Floats("dyncellmin"))
	cells, influences, bound := v.Elems("dyngrid"), v.Elems("dyninfluences"), v.Int32s("dynverts")
	if g.size <= 0 || g.width <= 0 || len(cells) < g.size*g.size*g.size || len(bound) < verts {
		return nil, errors.New("the dynamic bind data is incomplete")
	}
	g.cells = make([][]meshDeformInfluence, len(cells))
	for c, cell := range cells {
		off, n := int(cell.Int("offset")), int(cell.Int("influences_num", "totinfluence"))
		if off < 0 || n < 0 || off+n > len(influences) {
			return nil, errors.New("the dynamic bind data is incomplete")
		}
		for _, in := range influences[off : off+n] {
			g.cells[c] = append(g.cells[c], meshDeformInfluence{int(in.Int("vertex")), in.Float("weight")})
		}
	}
	g.unbound = make([]bool, verts)
	for i := range verts {
		g.unbound[i] = bound[i] == 0
	}
	return g, nil
}

// move returns how far vertex i, at q in the cage's space, moves in that space when the cage's vertices have moved by moves; false when it stays put.
func (g *dynamicGrid) move(i int, q [3]float64, moves [][3]float64) ([3]float64, bool) {
	if g.unbound[i] {
		return [3]float64{}, false
	}
	var base [3]int
	var frac [3]float64
	for k := range 3 {
		x := (q[k]-g.min[k])/g.width - 0.5
		base[k] = int(x) // toward zero, as Blender drops the fraction
		frac[k] = x - float64(base[k])
	}
	clampIndex := func(x int) int { return min(max(x, 0), g.size-1) }
	var d [3]float64
	total := 0.0
	for corner := range 8 {
		f := 1.0
		var idx [3]int
		for k := range 3 {
			if corner>>k&1 == 1 {
				f *= frac[k]
				idx[k] = clampIndex(base[k] + 1)
			} else {
				f *= 1 - frac[k]
				idx[k] = clampIndex(base[k])
			}
		}
		for _, in := range g.cells[idx[0]+g.size*(idx[1]+g.size*idx[2])] {
			if in.vertex < 0 || in.vertex >= len(moves) {
				continue
			}
			total += f * in.weight
			d = add(d, scale3(moves[in.vertex], f*in.weight))
		}
	}
	if !(total > 0) {
		return [3]float64{}, false
	}
	return scale3(d, 1/total), true
}

// SurfaceDeform is the Surface Deform modifier with its bind data, as Blender's evaluated meshes show it. Binding stores, for each vertex, a set of places on the target's faces, each a weighted sum of a face's vertices (all of a polygon's, three of them, or two and the polygon's centre), its distance along the face's normal and its influence. A vertex goes to the influence-weighted mean of those places on the target as it is now, each off its face along the face's Newell normal by its distance, taken into the object's space by the transform the objects had when it was bound, so moving the target object alone moves nothing; each step is rounded to float32 in the order Blender takes it, which a vertex bound far from the target shows. The strength and the vertex group weight blend each vertex between where it was and where it goes, and a vertex a sparse bind left out stays put. An unbound modifier leaves the mesh as it is, as Blender does; a target whose vertex or face count, after its own modifiers, has changed since binding is an error, and so is one with modifiers or shape keys that are not evaluated for it.
func SurfaceDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	target := md.Objects["target"]
	flags := v.Int("flags")
	verts := v.Elems("verts")
	tm, made := md.ReadMesh(target)
	if tm == nil || flags&surfaceBound == 0 || verts == nil {
		return m, nil
	}
	switch {
	case !made && (hasModifiers(target) || len(tm.ShapeKeys) > 0):
		return nil, errors.New("a target with modifiers or shape keys of its own is not evaluated")
	case int(v.Int("target_verts_num")) != len(tm.Positions) || int(v.Int("numpoly")) != tm.Faces():
		return nil, errors.New("a target whose vertex or face count changed since it was bound is not evaluated")
	case int(v.Int("num_mesh_verts")) != len(m.Positions):
		return nil, errors.New("a mesh whose vertex count changed since it was bound is not evaluated")
	}
	// Blender works the places out in float32 one rounded operation at a time, and a vertex bound far from the target sits on weights in the hundreds over faces a fraction of a unit across and on a normal scaled by the distance, so kiln rounds as Blender does or it ends up a part in a thousand of the mesh away from it (observed against Blender 5.2's evaluated meshes): every product and sum below is held to float32, the explicit conversions keeping Go from fusing a multiply and an add.
	var toObject [4][4]float32
	for i, x := range v.Floats("mat") {
		if i < 16 {
			toObject[i/4][i%4] = float32(x)
		}
	}
	tp := make([][3]float32, len(tm.Positions))
	for i, p := range tm.Positions {
		for r := range 3 {
			s := float32(toObject[0][r] * p[0])
			s += float32(toObject[1][r] * p[1])
			s += float32(toObject[2][r] * p[2])
			tp[i][r] = s + toObject[3][r]
		}
	}
	goal := make([][3]float64, len(m.Positions))
	bound := make([]bool, len(m.Positions))
	for _, sv := range verts {
		i := int(sv.Int("vertex_idx"))
		if i < 0 || i >= len(goal) {
			continue
		}
		var acc [3]float32
		var total float32
		for _, b := range sv.Elems("binds") {
			p, ok := surfacePlace(b, tp)
			if !ok {
				continue
			}
			inf := float32(b.Float("influence"))
			acc = madd32(acc, p, inf)
			total += inf
		}
		if total != 0 {
			goal[i], bound[i] = f64(scale32(acc, 1/total)), true
		}
	}
	strength := v.Float("strength")
	weights := groupWeights(o, m, v.String("defgrp_name"), flags&surfaceInvert != 0)
	return moved(m, func(i int, p [3]float64) [3]float64 {
		if !bound[i] {
			return p
		}
		return lerp3(p, goal[i], strength*weightAt(weights, i))
	}), nil
}

// surfacePlace is where one bind record puts its vertex on the target's vertices tp, false for a record naming vertices the target lacks: the weighted sum of its face's vertices, or of two of them and the polygon's centre, off the face along its Newell normal by its distance, each step rounded to float32 in the order Blender takes it.
func surfacePlace(b blend.Value, tp [][3]float32) ([3]float32, bool) {
	inds := b.Int32s("vert_inds")
	ws := b.Float32s("vert_weights")
	pts := make([][3]float32, len(inds))
	var sum [3]float32
	for k, ix := range inds {
		if ix < 0 || int(ix) >= len(tp) {
			return [3]float32{}, false
		}
		pts[k] = tp[ix]
		for j := range 3 {
			sum[j] += pts[k][j]
		}
	}
	if len(pts) < 3 {
		return [3]float32{}, false
	}
	centre := scale32(sum, 1/float32(len(pts)))
	// Newell's normal over the vertices themselves, each edge from the one before, the last vertex before the first.
	var normal [3]float32
	prev := pts[len(pts)-1]
	for _, q := range pts {
		normal[0] += float32((prev[1] - q[1]) * (prev[2] + q[2]))
		normal[1] += float32((prev[2] - q[2]) * (prev[0] + q[0]))
		normal[2] += float32((prev[0] - q[0]) * (prev[1] + q[1]))
		prev = q
	}
	l := float32(math.Sqrt(float64(float32(normal[0]*normal[0]) + float32(normal[1]*normal[1]) + float32(normal[2]*normal[2]))))
	if l > 0 {
		normal = scale32(normal, 1/l)
	}
	var p [3]float32
	switch b.Int("mode") {
	case surfaceModePolygon:
		if len(ws) < len(pts) {
			return [3]float32{}, false
		}
		for k := range pts {
			p = madd32(p, pts[k], ws[k])
		}
	case surfaceModeTri, surfaceModeCentred:
		if len(ws) < 3 {
			return [3]float32{}, false
		}
		third := pts[2]
		if b.Int("mode") == surfaceModeCentred {
			third = centre
		}
		p = madd32(madd32(scale32(pts[0], ws[0]), pts[1], ws[1]), third, ws[2])
	default:
		return [3]float32{}, false
	}
	return madd32(p, normal, float32(b.Float("normal_dist"))), true
}

// scale32 is a scaled by k, each product rounded to float32.
func scale32(a [3]float32, k float32) [3]float32 {
	return [3]float32{float32(a[0] * k), float32(a[1] * k), float32(a[2] * k)}
}

// madd32 is acc plus a scaled by k, the product rounded to float32 before it is added, as an unfused multiply and add round it.
func madd32(acc, a [3]float32, k float32) [3]float32 {
	return [3]float32{acc[0] + float32(a[0]*k), acc[1] + float32(a[1]*k), acc[2] + float32(a[2]*k)}
}
