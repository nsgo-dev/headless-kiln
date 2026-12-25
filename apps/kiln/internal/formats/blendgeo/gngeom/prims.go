package gngeom

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The mesh primitives, each built in the vertex, edge, face and corner order Blender 5.2 builds it, as its output shows, with the UV map and selections their outputs give.

// meshBuilder collects a primitive's vertices, edges and faces, and per face corner the UV it maps to.
type meshBuilder struct {
	pos   []gn.Vec3
	edges [][2]int32
	faces [][]int32
	uvs   []gn.Vec3
}

func (b *meshBuilder) vert(p gn.Vec3) int32 {
	b.pos = append(b.pos, p)
	return int32(len(b.pos) - 1)
}

func (b *meshBuilder) edge(a, c int32) { b.edges = append(b.edges, [2]int32{a, c}) }

// face adds a face of corners vs, mapped to uvs, one per corner, or none.
func (b *meshBuilder) face(vs []int32, uvs ...gn.Vec3) int {
	b.faces = append(b.faces, vs)
	b.uvs = append(b.uvs, uvs...)
	return len(b.faces) - 1
}

// edgesFromFaces adds the edges of the faces in the order they first appear, each corner's edge running from the corner before it; sorted keeps each edge's lower vertex first, else the edge runs as the face first meets it.
func (b *meshBuilder) edgesFromFaces(sorted bool) {
	seen := map[[2]int32]bool{}
	for _, f := range b.faces {
		for i, v := range f {
			p := f[(i+len(f)-1)%len(f)]
			k := [2]int32{min(p, v), max(p, v)}
			if seen[k] {
				continue
			}
			seen[k] = true
			if sorted {
				b.edge(k[0], k[1])
			} else {
				b.edge(p, v)
			}
		}
	}
}

// mesh returns the mesh component, with sharp faces when sharp says so and one empty material slot.
func (b *meshBuilder) mesh(sharp bool) *gn.Mesh {
	// A primitive has one empty material slot.
	m := &gn.Mesh{Edges: b.edges, FaceOffsets: []int32{0}, Src: &blend.Mesh{Materials: []*blend.Material{nil}}}
	if m.Edges == nil {
		m.Edges = [][2]int32{}
	}
	for _, f := range b.faces {
		m.CornerVerts = append(m.CornerVerts, f...)
		m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	}
	pos := gn.NewArray(gn.TVector, len(b.pos))
	for i, p := range b.pos {
		pos.SetVec(i, p)
	}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	if sharp {
		s := gn.NewArray(gn.TBool, len(b.faces))
		for i := range s.B {
			s.B[i] = true
		}
		m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: s})
	}
	return m
}

// uvArray returns the corners' UVs.
func (b *meshBuilder) uvArray() *gn.Array {
	out := gn.NewArray(gn.TVector, len(b.uvs))
	for i, uv := range b.uvs {
		out.SetVec(i, uv)
	}
	return out
}

// output sets a primitive's outputs: Mesh, its UV Map as the field of an anonymous corner attribute, and each named face selection likewise.
func output(x *gn.Exec, m *gn.Mesh, uvs *gn.Array, sels map[string][]bool) {
	if uvs != nil {
		name := gn.NewAnonymous("UV Map")
		m.Set(&gn.Attribute{Name: name, Domain: gn.Corner, DataType: gn.DFloat2, Data: uvs})
		x.SetField("UV Map", gn.FromInput(gn.TVector, gn.NamedInput{Name: name, Type: gn.TVector}))
	}
	for key, sel := range sels {
		name := gn.NewAnonymous(key)
		data := gn.NewArray(gn.TBool, len(sel))
		copy(data.B, sel)
		m.Set(&gn.Attribute{Name: name, Domain: gn.Face, DataType: gn.DBool, Data: data})
		x.SetField(key, gn.FromInput(gn.TBool, gn.NamedInput{Name: name, Type: gn.TBool}))
	}
	x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: m}))
}

func ints(x *gn.Exec, keys ...string) ([]int, error) {
	out := make([]int, len(keys))
	for i, k := range keys {
		a, err := x.Single(k, gn.TInt)
		if err != nil {
			return nil, err
		}
		out[i] = int(a.I[0])
	}
	return out, nil
}

func floats(x *gn.Exec, keys ...string) ([]float64, error) {
	out := make([]float64, len(keys))
	for i, k := range keys {
		a, err := x.Single(k, gn.TFloat)
		if err != nil {
			return nil, err
		}
		out[i] = float64(a.F[0])
	}
	return out, nil
}

func vec(x, y, z float64) gn.Vec3 { return gn.Vec3{X: float32(x), Y: float32(y), Z: float32(z)} }

// line returns count points from start, each step further on, joined in a row.
func line(count int, start, step [3]float64) *meshBuilder {
	b := &meshBuilder{}
	for i := range max(0, count) {
		f := float64(i)
		b.vert(vec(start[0]+step[0]*f, start[1]+step[1]*f, start[2]+step[2]*f))
		if i > 0 {
			b.edge(int32(i-1), int32(i))
		}
	}
	return b
}

// meshLine makes Count points from Start Location, each Offset on from the last; or in end points mode between Start Location and the Offset input's end location, Count of them or as many as fit Resolution apart.
func meshLine(x *gn.Exec) error {
	start, err := x.Single("Start Location", gn.TVector)
	if err != nil {
		return err
	}
	off, err := x.Single("Offset", gn.TVector)
	if err != nil {
		return err
	}
	s, o := start.Vec(0), off.Vec(0)
	s3 := [3]float64{float64(s.X), float64(s.Y), float64(s.Z)}
	o3 := [3]float64{float64(o.X), float64(o.Y), float64(o.Z)}
	n, err := ints(x, "Count")
	if err != nil {
		return err
	}
	count := n[0]
	step := o3
	st := x.Storage()
	if st.Int("mode") == 0 {
		// End points: Offset is the end location.
		d := [3]float64{o3[0] - s3[0], o3[1] - s3[1], o3[2] - s3[2]}
		if st.Int("count_mode") == 1 {
			res, err := floats(x, "Resolution")
			if err != nil {
				return err
			}
			l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
			r := max(res[0], 0.0001)
			if err := blend.CheckSize("points", int(min(l/r, math.MaxInt32))+1); err != nil {
				return err
			}
			count = int(l/r) + 1
			for k := range d {
				if l > 0 {
					d[k] = d[k] / l * r
				}
			}
			step = d
		} else {
			step = [3]float64{}
			if count > 1 {
				for k := range d {
					step[k] = d[k] / float64(count-1)
				}
			}
		}
	}
	if err := blend.CheckSize("points", count); err != nil {
		return err
	}
	x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: line(count, s3, step).mesh(false)}))
	return nil
}

// grid returns a grid of nx by ny points, sx by sy across, centred, with a quad between each four, the points ordered column by column and the faces mapped to the unit square.
func grid(sx, sy float64, nx, ny int) *meshBuilder {
	b := &meshBuilder{}
	at := func(n int, size float64, i int) float64 {
		if n < 2 {
			return 0
		}
		return -size/2 + size*float64(i)/float64(n-1)
	}
	for i := range nx {
		for j := range ny {
			b.vert(vec(at(nx, sx, i), at(ny, sy, j), 0))
		}
	}
	v := func(i, j int) int32 { return int32(i*ny + j) }
	for i := range nx {
		for j := range ny - 1 {
			b.edge(v(i, j), v(i, j+1))
		}
	}
	for j := range ny {
		for i := range nx - 1 {
			b.edge(v(i, j), v(i+1, j))
		}
	}
	uv := func(i, j int) gn.Vec3 { return vec(float64(i)/float64(nx-1), float64(j)/float64(ny-1), 0) }
	for i := range nx - 1 {
		for j := range ny - 1 {
			b.face([]int32{v(i, j), v(i+1, j), v(i+1, j+1), v(i, j+1)}, uv(i, j), uv(i+1, j), uv(i+1, j+1), uv(i, j+1))
		}
	}
	return b
}

func meshGrid(x *gn.Exec) error {
	size, err := floats(x, "Size X", "Size Y")
	if err != nil {
		return err
	}
	n, err := ints(x, "Vertices X", "Vertices Y")
	if err != nil {
		return err
	}
	if n[0] < 1 || n[1] < 1 {
		x.Set("Mesh", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	if err := blend.CheckSize("points", n[0], n[1]); err != nil {
		return err
	}
	b := grid(size[0], size[1], n[0], n[1])
	output(x, b.mesh(true), b.uvArray(), nil)
	return nil
}

// ring returns n points around a circle of radius r at height z, from +X counterclockwise.
func ring(b *meshBuilder, n int, r, z float64) []int32 {
	out := make([]int32, n)
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		out[i] = b.vert(vec(r*math.Cos(a), r*math.Sin(a), z))
	}
	return out
}

// meshCircle makes a circle of Vertices points, unfilled, one n-gon or a fan of triangles around a centre point.
func meshCircle(x *gn.Exec) error {
	n, err := ints(x, "Vertices")
	if err != nil {
		return err
	}
	r, err := floats(x, "Radius")
	if err != nil {
		return err
	}
	if n[0] < 3 {
		x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: (&meshBuilder{}).mesh(false)}))
		return nil
	}
	if err := blend.CheckSize("points", n[0]); err != nil {
		return err
	}
	b := &meshBuilder{}
	rv := ring(b, n[0], r[0], 0)
	for i := range rv {
		b.edge(rv[i], rv[(i+1)%len(rv)])
	}
	fill := x.Storage().Int("fill_type")
	switch fill {
	case 1:
		b.face(rv)
	case 2:
		c := b.vert(gn.Vec3{})
		for i := range rv {
			b.edge(c, rv[i])
		}
		for i := range rv {
			b.face([]int32{rv[i], rv[(i+1)%len(rv)], c})
		}
	}
	x.Set("Mesh", gn.GeometryValue(&gn.Geometry{Mesh: b.mesh(fill != 0)}))
	return nil
}

// meshCube makes a box of Size with Vertices X, Y and Z points along its sides, centred: a grid when one count is 1, a line when two are, a point when all are.
func meshCube(x *gn.Exec) error {
	sz, err := x.Single("Size", gn.TVector)
	if err != nil {
		return err
	}
	n, err := ints(x, "Vertices X", "Vertices Y", "Vertices Z")
	if err != nil {
		return err
	}
	s := sz.Vec(0)
	size := [3]float64{float64(s.X), float64(s.Y), float64(s.Z)}
	if n[0] < 1 || n[1] < 1 || n[2] < 1 {
		x.Set("Mesh", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	// Only the points on the box's sides are made.
	all, inside := 1.0, 1.0
	for _, c := range n {
		all *= float64(c)
		inside *= float64(max(c-2, 0))
	}
	if err := blend.CheckSize("points", int(min(all-inside, math.MaxInt32))); err != nil {
		return err
	}
	ones := 0
	for _, c := range n {
		if c == 1 {
			ones++
		}
	}
	switch ones {
	case 3:
		b := line(1, [3]float64{}, [3]float64{})
		output(x, b.mesh(false), gn.NewArray(gn.TVector, 0), nil)
		return nil
	case 2:
		for k, c := range n {
			if c > 1 {
				var start, step [3]float64
				start[k] = -size[k] / 2
				step[k] = size[k] / float64(c-1)
				output(x, line(c, start, step).mesh(false), gn.NewArray(gn.TVector, 0), nil)
			}
		}
		return nil
	case 1:
		var b *meshBuilder
		switch {
		case n[2] == 1:
			b = grid(size[0], size[1], n[0], n[1])
		case n[1] == 1:
			b = grid(size[0], size[2], n[0], n[2])
			for i, p := range b.pos {
				b.pos[i] = gn.Vec3{X: p.X, Z: p.Y}
			}
		default:
			b = grid(size[2], size[1], n[2], n[1])
			for i, p := range b.pos {
				b.pos[i] = gn.Vec3{Y: p.Y, Z: -p.X}
			}
		}
		output(x, b.mesh(true), b.uvArray(), nil)
		return nil
	}
	b := box(size, n[0], n[1], n[2])
	output(x, b.mesh(true), b.uvArray(), nil)
	return nil
}

// box builds a cube with nx, ny and nz points along its sides, each at least 2: the bottom grid, the rings of points around its sides from bottom to top, and the top grid, each grid and ring ordered row by row; then the faces of the bottom, front, top, back, left and right sides, mapped to a cross of six squares.
func box(size [3]float64, nx, ny, nz int) *meshBuilder {
	b := &meshBuilder{}
	at := func(k, i, n int) float64 { return -size[k]/2 + size[k]*float64(i)/float64(n-1) }
	idx := map[[3]int]int32{}
	for z := range nz {
		for y := range ny {
			for x := 0; x < nx; x++ {
				if z > 0 && z < nz-1 && x > 0 && x < nx-1 && y > 0 && y < ny-1 {
					// The points inside are left out.
					x = nx - 2
					continue
				}
				idx[[3]int{x, y, z}] = b.vert(vec(at(0, x, nx), at(1, y, ny), at(2, z, nz)))
			}
		}
	}
	v := func(x, y, z int) int32 { return idx[[3]int{x, y, z}] }
	fx, fy, fz := func(i int) float64 { return float64(i) / float64(nx-1) }, func(i int) float64 { return float64(i) / float64(ny-1) }, func(i int) float64 { return float64(i) / float64(nz-1) }
	X, Y, Z := nx-1, ny-1, nz-1
	for y := range Y {
		for x := range X {
			uv := func(x, y int) gn.Vec3 { return vec(0.25+0.25*fx(x), 0.375-0.25*fy(y), 0) }
			b.face([]int32{v(x, y, 0), v(x, y+1, 0), v(x+1, y+1, 0), v(x+1, y, 0)}, uv(x, y), uv(x, y+1), uv(x+1, y+1), uv(x+1, y))
		}
	}
	for z := range Z {
		for x := range X {
			uv := func(x, z int) gn.Vec3 { return vec(0.25+0.25*fx(x), 0.375+0.25*fz(z), 0) }
			b.face([]int32{v(x, 0, z), v(x+1, 0, z), v(x+1, 0, z+1), v(x, 0, z+1)}, uv(x, z), uv(x+1, z), uv(x+1, z+1), uv(x, z+1))
		}
	}
	for y := range Y {
		for x := range X {
			uv := func(x, y int) gn.Vec3 { return vec(0.25+0.25*fx(x), 0.625+0.25*fy(y), 0) }
			b.face([]int32{v(x, y, Z), v(x+1, y, Z), v(x+1, y+1, Z), v(x, y+1, Z)}, uv(x, y), uv(x+1, y), uv(x+1, y+1), uv(x, y+1))
		}
	}
	for z := range Z {
		for x := range X {
			uv := func(x, z int) gn.Vec3 { return vec(1-0.25*fx(x), 0.375+0.25*fz(z), 0) }
			b.face([]int32{v(x, Y, z), v(x, Y, z+1), v(x+1, Y, z+1), v(x+1, Y, z)}, uv(x, z), uv(x, z+1), uv(x+1, z+1), uv(x+1, z))
		}
	}
	for z := range Z {
		for y := range Y {
			uv := func(y, z int) gn.Vec3 { return vec(0.25-0.25*fy(y), 0.375+0.25*fz(z), 0) }
			b.face([]int32{v(0, y, z), v(0, y, z+1), v(0, y+1, z+1), v(0, y+1, z)}, uv(y, z), uv(y, z+1), uv(y+1, z+1), uv(y+1, z))
		}
	}
	for z := range Z {
		for y := range Y {
			uv := func(y, z int) gn.Vec3 { return vec(0.5+0.25*fy(y), 0.375+0.25*fz(z), 0) }
			b.face([]int32{v(X, y, z), v(X, y+1, z), v(X, y+1, z+1), v(X, y, z+1)}, uv(y, z), uv(y+1, z), uv(y+1, z+1), uv(y, z+1))
		}
	}
	b.edgesFromFaces(true)
	return b
}

// boundBox gives the corners of the box around every point of the geometry, its instances' included, those of point clouds and curves grown by their radii with Use Radius on, and that box as a cube mesh with a uv_map attribute; nothing for geometry without points.
func boundBox(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	useRadius, err := x.Single("Use Radius", gn.TBool)
	if err != nil {
		return err
	}
	lo, hi, any := bounds(x.Env, g, useRadius.B[0], gn.Identity)
	if !any {
		x.SetField("Min", gn.Single(gn.VecValue(gn.Vec3{})))
		x.SetField("Max", gn.Single(gn.VecValue(gn.Vec3{})))
		x.Set("Bounding Box", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	size := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	b := box(size, 2, 2, 2)
	for i, p := range b.pos {
		b.pos[i] = vec(float64(p.X)+(lo[0]+hi[0])/2, float64(p.Y)+(lo[1]+hi[1])/2, float64(p.Z)+(lo[2]+hi[2])/2)
		for k, c := range []*float32{&b.pos[i].X, &b.pos[i].Y, &b.pos[i].Z} {
			// The corners are the bounds themselves, not the centre plus half the size.
			if *c < float32((lo[k]+hi[k])/2) {
				*c = float32(lo[k])
			} else {
				*c = float32(hi[k])
			}
		}
	}
	m := b.mesh(true)
	// Unlike the primitives, the box has no material slots.
	m.Src = nil
	m.Set(&gn.Attribute{Name: "uv_map", Domain: gn.Corner, DataType: gn.DFloat2, Data: b.uvArray()})
	x.SetField("Min", gn.Single(gn.VecValue(vec(lo[0], lo[1], lo[2]))))
	x.SetField("Max", gn.Single(gn.VecValue(vec(hi[0], hi[1], hi[2]))))
	x.Set("Bounding Box", gn.GeometryValue(&gn.Geometry{Mesh: m}))
	return nil
}

func meshOrNil(g *gn.Geometry) gn.Component {
	if g.Mesh == nil {
		return nil
	}
	return g.Mesh
}

func pointsOrNil(g *gn.Geometry) gn.Component {
	if g.Points == nil {
		return nil
	}
	return g.Points
}

func curvesOrNil(g *gn.Geometry) gn.Component {
	if g.Curves == nil {
		return nil
	}
	return g.Curves
}

// bounds returns the corners of the box around every point of g moved by m, its instances' included, those of point clouds and curves grown by their radii when useRadius is set; false for geometry without points.
func bounds(env *gn.Env, g *gn.Geometry, useRadius bool, m gn.Mat4) (lo, hi [3]float64, any bool) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	grow := func(p gn.Vec3, r float64) {
		for k, c := range [3]float64{float64(p.X), float64(p.Y), float64(p.Z)} {
			lo[k] = min(lo[k], c-r)
			hi[k] = max(hi[k], c+r)
		}
		any = true
	}
	for _, c := range []gn.Component{meshOrNil(g), pointsOrNil(g), curvesOrNil(g)} {
		if c == nil {
			continue
		}
		pos := c.Attrs().Get("position")
		if pos == nil {
			continue
		}
		var radius *gn.Array
		if _, ok := c.(*gn.Mesh); !ok && useRadius {
			if a := c.Attrs().Get("radius"); a != nil {
				radius = gn.ConvertArray(a.Data, gn.TFloat)
			}
		}
		for i := range pos.Data.Len() {
			r := 0.0
			if radius != nil {
				r = float64(radius.Float(i))
			}
			grow(m.Point(pos.Data.Vec(i)), r)
		}
	}
	if in := g.Instances; in != nil {
		for i, ref := range in.Refs {
			l, h, ok := bounds(env, referenceGeometry(env, in.References[ref]), useRadius, m.Mul(in.Transform(i)))
			if ok {
				grow(gn.Vec3{X: float32(l[0]), Y: float32(l[1]), Z: float32(l[2])}, 0)
				grow(gn.Vec3{X: float32(h[0]), Y: float32(h[1]), Z: float32(h[2])}, 0)
			}
		}
	}
	return lo, hi, any
}
