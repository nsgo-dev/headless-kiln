package gn

// The field inputs the core provides: the index of the element, its ID, and a named attribute, the position among them.

// IndexInput is each element's index in its domain.
type IndexInput struct{}

func (IndexInput) Eval(c *Context) (*Array, error) {
	out := NewArray(TInt, c.N)
	for i := range out.I {
		out.I[i] = int32(i)
	}
	return out, nil
}

// IDInput is each element's stable ID: the id point or instance attribute when the geometry has one, else the index.
type IDInput struct{}

func (IDInput) Eval(c *Context) (*Array, error) {
	if c.Comp != nil && (c.Domain == Point || c.Domain == Instance) {
		if a := c.Comp.Attrs().Get("id"); a != nil && a.Domain == c.Domain && a.Data.Type == TInt {
			return a.Data, nil
		}
	}
	return IndexInput{}.Eval(c)
}

// NamedInput reads the attribute Name as Type, interpolated to the context's domain; where the geometry has no such attribute every element reads the type's zero value.
type NamedInput struct {
	Name string
	Type Type
}

func (n NamedInput) Eval(c *Context) (*Array, error) {
	if c.Comp == nil {
		return Zero(n.Type), nil
	}
	a, ok, err := Read(c.Comp, n.Name, c.Domain)
	if err != nil {
		return nil, err
	}
	if !ok {
		return Zero(n.Type), nil
	}
	return ConvertArray(a, n.Type), nil
}

// ConvertArray returns a converted to type to element by element, the type's zero value when the types do not convert.
func ConvertArray(a *Array, to Type) *Array {
	if a.Type == to {
		return a
	}
	fn, ok := conversion(a.Type, to)
	if !ok {
		return Zero(to)
	}
	n := a.Len()
	c := &Call{in: []*Array{a}, out: []*Array{NewArray(to, n)}}
	for i := range n {
		fn(c, i)
	}
	return c.out[0]
}

// NormalInput is each element's unit normal on a mesh: a face's by Newell's method, a vertex's from its faces weighted by their angles at it, a corner's as Blender shades it (by flat faces, sharp edges and custom normals), and an edge's the mean of its vertices' normalized. Elements of other components read (0, 0, 1).
type NormalInput struct{}

// CurveNormals returns the normal at each point of curves c; package gncurve, which evaluates curves, sets it.
var CurveNormals func(c *Curves) *Array

// CurvePositions returns the positions of the evaluated points of curves c, as Blender draws them; package gncurve, which evaluates curves, sets it.
var CurvePositions func(c *Curves) *Array

// MoveHandles returns curves c with the Bezier handles they hold moved as their points moved from where was has them; package gncurve sets it.
var MoveHandles func(c, was *Curves) *Curves

func (NormalInput) Eval(c *Context) (*Array, error) {
	if cv, ok := c.Comp.(*Curves); ok && CurveNormals != nil {
		return cv.Adapt(CurveNormals(cv), Point, c.Domain)
	}
	m, ok := c.Comp.(*Mesh)
	if !ok {
		return VecValue(Vec3{Z: 1}), nil
	}
	bm := m.ToBlend()
	var ns [][3]float32
	switch c.Domain {
	case Face:
		ns = bm.FaceNormals()
	case Point:
		ns = bm.VertexNormals()
	case Corner:
		ns = bm.CornerNormals(blendVersion)
	case Edge:
		vn := bm.VertexNormals()
		ns = make([][3]float32, len(m.Edges))
		for i, e := range m.Edges {
			a, b := vn[e[0]], vn[e[1]]
			ns[i] = normalize3([3]float32{a[0] + b[0], a[1] + b[1], a[2] + b[2]})
		}
	default:
		return VecValue(Vec3{Z: 1}), nil
	}
	out := NewArray(TVector, len(ns))
	for i, n := range ns {
		out.SetVec(i, Vec3{X: n[0], Y: n[1], Z: n[2]})
	}
	return out, nil
}

// blendVersion is the Blender version whose shading rules the corner normals follow: those since 4.1, which geometry nodes evaluate under.
const blendVersion = 500

func normalize3(v [3]float32) [3]float32 {
	l := sqrt32(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l == 0 {
		return v
	}
	return [3]float32{v[0] / l, v[1] / l, v[2] / l}
}
