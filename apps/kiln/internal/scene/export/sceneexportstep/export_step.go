package sceneexportstep

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// EncodeSTEP serializes every visible drawable in b to an ISO 10303-21 file in the AP214 AUTOMOTIVE_DESIGN schema, Z-up as CAD tools expect. Each scene object is a product, named after it, holding one MANIFOLD_SOLID_BREP per shell in the object's own frame; objects nested in other objects are their components, and several top-level objects are the components of one assembly named opts.Name, each placed by the rotation and translation of its node.
// Triangles that opts.Surfaces places on a cylinder, cone, sphere or torus become faces on that surface, bounded by exact lines, circles and ellipses, where their vertices lie on it and every edge with a neighbouring face is such a curve; the rest are faceted, with adjacent coplanar triangles of one material merged into one planar face, holes included. Each solid and each face of a different material is styled with its sRGB base colour. Skinned parts are written at their rest pose.
// A STEP solid must be closed and manifold, so EncodeSTEP returns a *NotSolidError naming the open, non-manifold or inconsistently wound edges when any object is not; it returns the file bytes and the triangle count otherwise.
func EncodeSTEP(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) ([]byte, int, error) {
	unit := opts.Unit
	if unit == "" {
		unit = "m"
	}
	scale, err := scenecore1.UnitScale(unit)
	if err != nil {
		return nil, 0, err
	}
	world, err := sceneexportsolid.CollectSolids(b, opts.MaterialNames)
	if err != nil {
		return nil, 0, err
	}
	if issues := world.Issues(); len(issues) > 0 {
		return nil, 0, &sceneexportsolid.NotSolidError{Issues: issues}
	}
	root, s, err := stepProducts(b, opts)
	if err != nil {
		return nil, 0, err
	}
	w := &stepWriter{scale: scale, s: s, colours: map[int]string{}}
	w.Header(opts.Name)
	w.ctx = w.context(unit, s)
	ac := w.Add("APPLICATION_CONTEXT('core data for automotive mechanical design processes')")
	w.Add("APPLICATION_PROTOCOL_DEFINITION('international standard','automotive_design',2000,%s)", ac)
	w.pc = w.Add("PRODUCT_CONTEXT('',%s,'mechanical')", ac)
	w.pdc = w.Add("PRODUCT_DEFINITION_CONTEXT('part definition',%s,'design')", ac)
	if _, err := w.product(root); err != nil {
		return nil, 0, err
	}
	w.Add("PRODUCT_RELATED_PRODUCT_CATEGORY('part',$,(%s))", strings.Join(w.products, ","))
	w.Add("MECHANICAL_DESIGN_GEOMETRIC_PRESENTATION_REPRESENTATION('',(%s),%s)", strings.Join(w.styled, ","), w.ctx)
	w.buf.WriteString("ENDSEC;\nEND-ISO-10303-21;\n")
	return w.buf.Bytes(), s.Triangles(), nil
}

// stepProduct is one product of the file: a part whose solids are object obj of the collected solids, or an assembly of children, placed in its parent by the rigid part of its node's world matrix.
type stepProduct struct {
	name     string
	frame    rigidFrame
	obj      int
	children []*stepProduct
}

// rigidFrame is a rotation r and translation t taking a product's frame to the world.
type rigidFrame struct {
	r [3][3]float64
	t [3]float64
}

var identityFrame = rigidFrame{r: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}

// rigidOf is the rotation and translation of m, dropping its scale; a matrix whose axes are sheared or mirrored keeps only its translation, so all of its linear part is written into the geometry.
func rigidOf(m math3d.Mat4) rigidFrame {
	f := identityFrame
	f.t = [3]float64{float64(m.At(0, 3)), float64(m.At(1, 3)), float64(m.At(2, 3))}
	var cols [3][3]float64
	for c := range 3 {
		col := [3]float64{float64(m.At(0, c)), float64(m.At(1, c)), float64(m.At(2, c))}
		l := scenesculpt.Norm3(col)
		if l == 0 {
			return f
		}
		cols[c] = scenesculpt.Scale3(col, 1/l)
	}
	for c := range 3 {
		if math.Abs(scenecore3.Dot3(cols[c], cols[(c+1)%3])) > 1e-5 {
			return f
		}
	}
	if scenecore3.Dot3(scenecore3.Cross3(cols[0], cols[1]), cols[2]) <= 0 {
		return f
	}
	for r := range 3 {
		for c := range 3 {
			f.r[r][c] = cols[c][r]
		}
	}
	return f
}

// inverse is the matrix taking the world into the frame, exactly the identity for the identity frame.
func (f rigidFrame) Inverse() math3d.Mat4 {
	if f == identityFrame {
		return math3d.Mat4Identity()
	}
	var m math3d.Mat4
	for r := range 3 {
		t := 0.0
		for c := range 3 {
			m[c*4+r] = float32(f.r[c][r])
			t -= f.r[c][r] * f.t[c]
		}
		m[12+r] = float32(t)
	}
	m[15] = 1
	return m
}

// in expresses frame g in frame f, exactly the identity when they differ only by rounding.
func (f rigidFrame) in(g rigidFrame) rigidFrame {
	if f.Near(g) {
		return identityFrame
	}
	var out rigidFrame
	d := scenecore3.Sub3(g.t, f.t)
	for r := range 3 {
		for c := range 3 {
			for k := range 3 {
				out.r[r][c] += f.r[k][r] * g.r[k][c]
			}
		}
		for k := range 3 {
			out.t[r] += f.r[k][r] * d[k]
		}
	}
	return out
}

// near reports whether f and g differ by less than float32 rounding: 1e-6 in rotation and 1e-6 m in translation.
func (f rigidFrame) Near(g rigidFrame) bool {
	for r := range 3 {
		for c := range 3 {
			if math.Abs(f.r[r][c]-g.r[r][c]) > 1e-6 {
				return false
			}
		}
		if math.Abs(f.t[r]-g.t[r]) > 1e-6 {
			return false
		}
	}
	return true
}

// stepProducts arranges the visible objects of b into products and collects each part's solids in its own frame. An object is a node of b.Objects or a drawable's node named after the drawable's object; a drawable belongs to the nearest object at or above its node, or else to an object of its own named as collectSolids names it. An object holding both triangles and other objects becomes an assembly whose first component, of the same name, holds the triangles. One top-level product is the root; several are the components of a root named opts.Name.
func stepProducts(b *scenemodel.Built, opts sceneexportsolid.SolidOptions) (*stepProduct, *sceneexportsolid.Solids, error) {
	objName := map[*scene3d.Node]string{}
	for name, n := range b.Objects {
		if cur, ok := objName[n]; n != nil && (!ok || name < cur) {
			objName[n] = name
		}
	}
	// A drawable's own node named after its object is an object too, as for the second copy of a part whose name b.Objects already gives the first.
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil && d.Object != "" && d.Node.Name == d.Object {
			if _, ok := objName[d.Node]; !ok {
				objName[d.Node] = d.Object
			}
		}
	}
	owner := func(n *scene3d.Node) *scene3d.Node {
		for ; n != nil; n = n.Parent() {
			if _, ok := objName[n]; ok {
				return n
			}
		}
		return nil
	}
	var roots []*stepProduct
	byKey := map[any]*stepProduct{}
	var get func(n *scene3d.Node) *stepProduct
	get = func(n *scene3d.Node) *stepProduct {
		if p, ok := byKey[n]; ok {
			return p
		}
		p := &stepProduct{name: objName[n], frame: rigidOf(n.WorldMatrix()), obj: -1}
		byKey[n] = p
		if parent := owner(n.Parent()); parent != nil {
			pp := get(parent)
			pp.children = append(pp.children, p)
		} else {
			roots = append(roots, p)
		}
		return p
	}
	s, err := sceneexportsolid.CollectSolidsBy(b, opts.MaterialNames, opts.Surfaces, func(d *scenemodel.Drawable, n int) (any, string, math3d.Mat4) {
		if on := owner(d.Node); on != nil {
			p := get(on)
			return on, p.name, p.frame.Inverse()
		}
		id := sceneexportsolid.DrawableID(d, n)
		if byKey[id] == nil {
			p := &stepProduct{name: id, frame: identityFrame, obj: -1}
			byKey[id] = p
			roots = append(roots, p)
		}
		return id, id, math3d.Mat4Identity()
	})
	if err != nil {
		return nil, nil, err
	}
	for i, o := range s.Objects {
		byKey[o.Key].obj = i
	}
	var prune func(ps []*stepProduct) []*stepProduct
	prune = func(ps []*stepProduct) []*stepProduct {
		var out []*stepProduct
		for _, p := range ps {
			p.children = prune(p.children)
			if p.obj < 0 && len(p.children) == 0 {
				continue
			}
			if p.obj >= 0 && len(p.children) > 0 {
				part := &stepProduct{name: p.name, frame: p.frame, obj: p.obj}
				p.obj = -1
				p.children = append([]*stepProduct{part}, p.children...)
			}
			out = append(out, p)
		}
		return out
	}
	roots = prune(roots)
	if len(roots) == 1 {
		return roots[0], s, nil
	}
	name := opts.Name
	if name == "" {
		name = "kiln"
	}
	return &stepProduct{name: name, frame: identityFrame, obj: -1, children: roots}, s, nil
}

type stepWriter struct {
	buf   bytes.Buffer
	next  int
	scale float64
	s     *sceneexportsolid.Solids
	// ctx, pc and pdc are the geometric, product and product definition contexts every product shares.
	ctx, pc, pdc string
	colours      map[int]string
	products     []string
	styled       []string
}

func (w *stepWriter) Add(format string, args ...any) string {
	w.next++
	id := "#" + strconv.Itoa(w.next)
	fmt.Fprintf(&w.buf, "%s=", id)
	fmt.Fprintf(&w.buf, format, args...)
	w.buf.WriteString(";\n")
	return id
}

func (w *stepWriter) Header(name string) {
	if name == "" {
		name = "kiln"
	}
	// The time stamp is fixed so the output is deterministic.
	fmt.Fprintf(&w.buf, "ISO-10303-21;\nHEADER;\nFILE_DESCRIPTION(('kiln B-rep'),'2;1');\nFILE_NAME(%s,'1970-01-01T00:00:00',(''),(''),'kiln','kiln','');\nFILE_SCHEMA(('AUTOMOTIVE_DESIGN { 1 0 10303 214 1 1 1 1 }'));\nENDSEC;\nDATA;\n", stepString(name))
}

// context writes the geometric context with its length, angle and solid angle units and an uncertainty a millionth of the largest object's size in the file unit.
func (w *stepWriter) context(unit string, s *sceneexportsolid.Solids) string {
	var length string
	switch unit {
	case "m":
		length = w.Add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT($,.METRE.))")
	case "mm":
		length = w.Add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT(.MILLI.,.METRE.))")
	case "cm":
		length = w.Add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT(.CENTI.,.METRE.))")
	case "in":
		mm := w.Add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT(.MILLI.,.METRE.))")
		measure := w.Add("LENGTH_MEASURE_WITH_UNIT(LENGTH_MEASURE(25.4),%s)", mm)
		dims := w.Add("DIMENSIONAL_EXPONENTS(1.,0.,0.,0.,0.,0.,0.)")
		length = w.Add("(CONVERSION_BASED_UNIT('INCH',%s)LENGTH_UNIT()NAMED_UNIT(%s))", measure, dims)
	}
	angle := w.Add("(NAMED_UNIT(*)PLANE_ANGLE_UNIT()SI_UNIT($,.RADIAN.))")
	solid := w.Add("(NAMED_UNIT(*)SI_UNIT($,.STERADIAN.)SOLID_ANGLE_UNIT())")
	size := 0.0
	for _, o := range s.Objects {
		size = max(size, objectSize(o))
	}
	unc := w.Add("UNCERTAINTY_MEASURE_WITH_UNIT(LENGTH_MEASURE(%s),%s,'distance_accuracy_value','confusion accuracy')", stepReal(niceTolerance(size*1e-6*w.scale)), length)
	return w.Add("(GEOMETRIC_REPRESENTATION_CONTEXT(3)GLOBAL_UNCERTAINTY_ASSIGNED_CONTEXT((%s))GLOBAL_UNIT_ASSIGNED_CONTEXT((%s,%s,%s))REPRESENTATION_CONTEXT('',''))", unc, length, angle, solid)
}

// niceTolerance rounds v up to a power of ten, at least 1e-7.
func niceTolerance(v float64) float64 {
	if v <= 1e-7 {
		return 1e-7
	}
	return math.Pow(10, math.Ceil(math.Log10(v)))
}

// objectSize is the diagonal of o's bounds in metres.
func objectSize(o sceneexportsolid.SolidObject) float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range o.Pos {
		for c, v := range [3]float32{p.X, p.Y, p.Z} {
			lo[c] = math.Min(lo[c], float64(v))
			hi[c] = math.Max(hi[c], float64(v))
		}
	}
	d := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	return math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
}

func (w *stepWriter) Point(p [3]float64) string {
	return w.Add("CARTESIAN_POINT('',(%s,%s,%s))", stepReal(p[0]), stepReal(p[1]), stepReal(p[2]))
}

func (w *stepWriter) direction(d [3]float64) string {
	return w.Add("DIRECTION('',(%s,%s,%s))", stepReal(d[0]), stepReal(d[1]), stepReal(d[2]))
}

func (w *stepWriter) axis(origin, z, x [3]float64) string {
	return w.Add("AXIS2_PLACEMENT_3D('',%s,%s,%s)", w.Point(origin), w.direction(z), w.direction(x))
}

// stepShell is one written CLOSED_SHELL, the material most of its area has, and its faces.

// colour returns the presentation style of material mi, writing it the first time.
func (w *stepWriter) Colour(mi int) string {
	if id, ok := w.colours[mi]; ok {
		return id
	}
	m := w.s.Materials[mi]
	c := m.Rgba
	rgb := w.Add("COLOUR_RGB(%s,%s,%s,%s)", stepString(m.Name), stepReal(float64(c[0])/255), stepReal(float64(c[1])/255), stepReal(float64(c[2])/255))
	fill := w.Add("FILL_AREA_STYLE_COLOUR('',%s)", rgb)
	area := w.Add("FILL_AREA_STYLE('',(%s))", fill)
	sfa := w.Add("SURFACE_STYLE_FILL_AREA(%s)", area)
	side := w.Add("SURFACE_SIDE_STYLE('',(%s))", sfa)
	usage := w.Add("SURFACE_STYLE_USAGE(.BOTH.,%s)", side)
	psa := w.Add("PRESENTATION_STYLE_ASSIGNMENT((%s))", usage)
	w.colours[mi] = psa
	return psa
}

// stepProductRef is what a parent needs of a written product: its definition, its shape representation and the origin placement in that representation.
type stepProductRef struct {
	pd, rep, origin string
}

// product writes p after its components, with a NEXT_ASSEMBLY_USAGE_OCCURRENCE placing each component in it.
func (w *stepWriter) product(p *stepProduct) (stepProductRef, error) {
	kids := make([]stepProductRef, len(p.children))
	for i, c := range p.children {
		r, err := w.product(c)
		if err != nil {
			return stepProductRef{}, err
		}
		kids[i] = r
	}
	origin := w.axis([3]float64{}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0})
	items := []string{origin}
	name := stepString(p.name)
	if p.obj >= 0 {
		o := w.s.Objects[p.obj]
		shells, err := w.solids(o)
		if err != nil {
			return stepProductRef{}, err
		}
		for _, sh := range shells {
			brep := w.Add("MANIFOLD_SOLID_BREP(%s,%s)", name, sh.shell)
			items = append(items, brep)
			w.styled = append(w.styled, w.Add("STYLED_ITEM('color',(%s),%s)", w.Colour(sh.material), brep))
			for _, f := range sh.faces {
				if f.material != sh.material {
					w.styled = append(w.styled, w.Add("STYLED_ITEM('color',(%s),%s)", w.Colour(f.material), f.id))
				}
			}
		}
	}
	places := make([]string, len(p.children))
	for i, c := range p.children {
		rel := p.frame.in(c.frame)
		// The translation comes from float32 node matrices, so it is written as zUp writes vertices.
		at := scenecore1.ZUp(math3d.Vec3{X: float32(rel.t[0]), Y: float32(rel.t[1]), Z: float32(rel.t[2])}, w.scale)
		places[i] = w.axis(at, zUpDir([3]float64{rel.r[0][1], rel.r[1][1], rel.r[2][1]}), zUpDir([3]float64{rel.r[0][0], rel.r[1][0], rel.r[2][0]}))
		items = append(items, places[i])
	}
	prod := w.Add("PRODUCT(%s,%s,'',(%s))", name, name, w.pc)
	w.products = append(w.products, prod)
	pdf := w.Add("PRODUCT_DEFINITION_FORMATION('','',%s)", prod)
	pd := w.Add("PRODUCT_DEFINITION('design','',%s,%s)", pdf, w.pdc)
	pds := w.Add("PRODUCT_DEFINITION_SHAPE('','',%s)", pd)
	kind := "ADVANCED_BREP_SHAPE_REPRESENTATION"
	if p.obj < 0 {
		kind = "SHAPE_REPRESENTATION"
	}
	rep := w.Add("%s(%s,(%s),%s)", kind, name, strings.Join(items, ","), w.ctx)
	w.Add("SHAPE_DEFINITION_REPRESENTATION(%s,%s)", pds, rep)
	for i, c := range p.children {
		cn := stepString(c.name)
		nauo := w.Add("NEXT_ASSEMBLY_USAGE_OCCURRENCE(%s,%s,'',%s,%s,$)", stepString(strconv.Itoa(i+1)), cn, pd, kids[i].pd)
		npds := w.Add("PRODUCT_DEFINITION_SHAPE(%s,'',%s)", cn, nauo)
		idt := w.Add("ITEM_DEFINED_TRANSFORMATION('','',%s,%s)", kids[i].origin, places[i])
		rr := w.Add("(REPRESENTATION_RELATIONSHIP('','',%s,%s)REPRESENTATION_RELATIONSHIP_WITH_TRANSFORMATION(%s)SHAPE_REPRESENTATION_RELATIONSHIP())", kids[i].rep, rep, idt)
		w.Add("CONTEXT_DEPENDENT_SHAPE_REPRESENTATION(%s,%s)", rr, npds)
	}
	return stepProductRef{pd: pd, rep: rep, origin: origin}, nil
}

// stepShell is one written CLOSED_SHELL, the material most of its area has, and its faces.
type stepShell struct {
	shell    string
	material int
	faces    []stepFace
}

type stepFace struct {
	id       string
	material int
}

// solids writes the faces of every shell of o, which issues has checked is closed and manifold, and returns their closed shells in shell order.
func (w *stepWriter) solids(o sceneexportsolid.SolidObject) ([]stepShell, error) {
	b, err := newBrep(o, w.scale)
	if err != nil {
		return nil, err
	}
	shells, shellOf := scenetopology.WeldShells(b.p, o.Tris)
	vertex := map[int32]string{}
	point := map[int32]string{}
	pointID := func(v int32) string {
		if id, ok := point[v]; ok {
			return id
		}
		point[v] = w.Point(b.p[v])
		return point[v]
	}
	vertexID := func(v int32) string {
		if id, ok := vertex[v]; ok {
			return id
		}
		vertex[v] = w.Add("VERTEX_POINT('',%s)", pointID(v))
		return vertex[v]
	}
	edgeIDs := make([]string, len(b.edges))
	edgeID := func(i int) string {
		if edgeIDs[i] != "" {
			return edgeIDs[i]
		}
		e := b.edges[i]
		va, vb := vertexID(e.from), vertexID(e.to)
		var curve string
		if c := e.curve; c.line {
			pa, pb := b.p[e.from], b.p[e.to]
			d := scenecore3.Sub3(pb, pa)
			l := scenesculpt.Norm3(d)
			vec := w.Add("VECTOR('',%s,%s)", w.direction(scenesculpt.Scale3(d, 1/l)), stepReal(l))
			curve = w.Add("LINE('',%s,%s)", pointID(e.from), vec)
		} else if c.r1 == c.r2 {
			curve = w.Add("CIRCLE('',%s,%s)", w.axis(c.c, c.n, c.x), stepReal(c.r1))
		} else {
			curve = w.Add("ELLIPSE('',%s,%s,%s)", w.axis(c.c, c.n, c.x), stepReal(c.r1), stepReal(c.r2))
		}
		edgeIDs[i] = w.Add("EDGE_CURVE('',%s,%s,%s,.T.)", va, vb, curve)
		return edgeIDs[i]
	}
	out := make([]stepShell, len(shells))
	area := make([]map[int]float64, len(shells))
	for i := range out {
		area[i] = map[int]float64{}
	}
	for _, f := range b.faces {
		var bounds []string
		for li, loop := range f.loops {
			start := 0
			for k, a := range loop {
				if b.seg[[2]int32{a, loop[(k+1)%len(loop)]}].first {
					start = k
					break
				}
			}
			var oes []string
			for i := range loop {
				k := (start + i) % len(loop)
				u := b.seg[[2]int32{loop[k], loop[(k+1)%len(loop)]}]
				if !u.first {
					continue
				}
				sense := ".F."
				if u.forward {
					sense = ".T."
				}
				oes = append(oes, w.Add("ORIENTED_EDGE('',*,*,%s,%s)", edgeID(u.edge), sense))
			}
			loopID := w.Add("EDGE_LOOP('',(%s))", strings.Join(oes, ","))
			kind := "FACE_BOUND"
			if li == 0 {
				kind = "FACE_OUTER_BOUND"
			}
			bounds = append(bounds, w.Add("%s('',%s,.T.)", kind, loopID))
		}
		surface := w.Surface(f, b)
		sense := ".T."
		if !f.sense {
			sense = ".F."
		}
		id := w.Add("ADVANCED_FACE('',(%s),%s,%s)", strings.Join(bounds, ","), surface, sense)
		sh := shellOf[f.tris[0]]
		out[sh].faces = append(out[sh].faces, stepFace{id: id, material: f.material})
		area[sh][f.material] += f.area
	}
	for i := range out {
		ids := make([]string, len(out[i].faces))
		for k, f := range out[i].faces {
			ids[k] = f.id
		}
		out[i].shell = w.Add("CLOSED_SHELL('',(%s))", strings.Join(ids, ","))
		best := -1.0
		for _, f := range out[i].faces {
			if a := area[i][f.material]; a > best {
				best, out[i].material = a, f.material
			}
		}
	}
	return out, nil
}

// surface writes the surface face f lies on.
func (w *stepWriter) Surface(f brepFace, b *brep) string {
	s := f.surf
	if s.planar {
		origin := b.p[f.loops[0][0]]
		n := s.a
		e0 := b.p[f.loops[0][1]]
		ref := scenecore3.Sub3(e0, origin)
		// The reference direction is the first edge made exactly perpendicular to the normal.
		ref = scenesculpt.Unit3(scenecore3.Sub3(ref, scenesculpt.Scale3(n, scenecore3.Dot3(ref, n))))
		return w.Add("PLANE('',%s)", w.axis(origin, n, ref))
	}
	ax := w.axis(s.o, s.a, s.ref)
	switch s.kind {
	case SurfaceCylinder:
		return w.Add("CYLINDRICAL_SURFACE('',%s,%s)", ax, stepReal(s.r))
	case SurfaceCone:
		return w.Add("CONICAL_SURFACE('',%s,%s,%s)", ax, stepReal(s.r), stepReal(math.Atan(s.slope)))
	case SurfaceSphere:
		return w.Add("SPHERICAL_SURFACE('',%s,%s)", ax, stepReal(s.r))
	}
	return w.Add("TOROIDAL_SURFACE('',%s,%s,%s)", ax, stepReal(s.r), stepReal(s.minor))
}

// zUpDir maps a direction of kiln's Y-up world to the Z-up frame zUp writes.
func zUpDir(d [3]float64) [3]float64 {
	return [3]float64{d[0], -d[2], d[1]}
}

// stepReal writes v as a STEP real, which always has a decimal point: 80., 0.5, 1.E-07.
func stepReal(v float64) string {
	if v == 0 {
		return "0."
	}
	s := strconv.FormatFloat(v, 'G', 15, 64)
	mant, exp, hasExp := strings.Cut(s, "E")
	if strings.Contains(mant, ".") {
		mant = strings.TrimRight(mant, "0")
	} else {
		mant += "."
	}
	if hasExp {
		return mant + "E" + exp
	}
	return mant
}

// stepString quotes s as a STEP string: apostrophes and backslashes doubled, and characters outside printable ASCII written as \X2\ UTF-16 code units \X0\.
func stepString(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	var wide []uint16
	flush := func() {
		if len(wide) == 0 {
			return
		}
		b.WriteString(`\X2\`)
		for _, u := range wide {
			fmt.Fprintf(&b, "%04X", u)
		}
		b.WriteString(`\X0\`)
		wide = wide[:0]
	}
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			wide = utf16.AppendRune(wide, r)
			continue
		}
		flush()
		switch r {
		case '\'':
			b.WriteString("''")
		case '\\':
			b.WriteString(`\\`)
		default:
			b.WriteRune(r)
		}
	}
	flush()
	b.WriteByte('\'')
	return b.String()
}
