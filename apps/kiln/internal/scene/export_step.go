package scene

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// EncodeSTEP serializes every visible drawable in b to an ISO 10303-21 file in the AP214 AUTOMOTIVE_DESIGN schema: one product per scene object, named after it, holding one faceted MANIFOLD_SOLID_BREP per shell, Z-up as CAD tools expect. Adjacent coplanar triangles of one material become one planar ADVANCED_FACE, holes included, and vertices left in the middle of a straight edge are dropped; each solid and each face of a different material is styled with its sRGB base colour. Skinned parts are written at their rest pose.
// A STEP solid must be closed and manifold, so EncodeSTEP returns a *NotSolidError naming the open, non-manifold or inconsistently wound edges when any object is not; it returns the file bytes and the triangle count otherwise.
func EncodeSTEP(b *scenemodel.Built, opts SolidOptions) ([]byte, int, error) {
	unit := opts.Unit
	if unit == "" {
		unit = "m"
	}
	scale, err := unitScale(unit)
	if err != nil {
		return nil, 0, err
	}
	s, err := collectSolids(b, opts.MaterialNames)
	if err != nil {
		return nil, 0, err
	}
	if issues := s.issues(); len(issues) > 0 {
		return nil, 0, &NotSolidError{Issues: issues}
	}
	w := &stepWriter{scale: scale}
	w.header(opts.Name)
	ctx := w.context(unit, s)
	ac := w.add("APPLICATION_CONTEXT('core data for automotive mechanical design processes')")
	w.add("APPLICATION_PROTOCOL_DEFINITION('international standard','automotive_design',2000,%s)", ac)
	pc := w.add("PRODUCT_CONTEXT('',%s,'mechanical')", ac)
	pdc := w.add("PRODUCT_DEFINITION_CONTEXT('part definition',%s,'design')", ac)
	colours := map[int]string{}
	colour := func(mi int) string {
		if id, ok := colours[mi]; ok {
			return id
		}
		c := s.materials[mi].rgba
		rgb := w.add("COLOUR_RGB(%s,%s,%s,%s)", stepString(s.materials[mi].name), stepReal(float64(c[0])/255), stepReal(float64(c[1])/255), stepReal(float64(c[2])/255))
		fill := w.add("FILL_AREA_STYLE_COLOUR('',%s)", rgb)
		area := w.add("FILL_AREA_STYLE('',(%s))", fill)
		sfa := w.add("SURFACE_STYLE_FILL_AREA(%s)", area)
		side := w.add("SURFACE_SIDE_STYLE('',(%s))", sfa)
		usage := w.add("SURFACE_STYLE_USAGE(.BOTH.,%s)", side)
		psa := w.add("PRESENTATION_STYLE_ASSIGNMENT((%s))", usage)
		colours[mi] = psa
		return psa
	}
	var products, styled []string
	for _, o := range s.objects {
		items := []string{w.axis([3]float64{}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0})}
		shells, err := w.solids(o)
		if err != nil {
			return nil, 0, err
		}
		for _, sh := range shells {
			brep := w.add("MANIFOLD_SOLID_BREP(%s,%s)", stepString(o.name), sh.shell)
			items = append(items, brep)
			styled = append(styled, w.add("STYLED_ITEM('color',(%s),%s)", colour(sh.material), brep))
			for _, f := range sh.faces {
				if f.material != sh.material {
					styled = append(styled, w.add("STYLED_ITEM('color',(%s),%s)", colour(f.material), f.id))
				}
			}
		}
		name := stepString(o.name)
		p := w.add("PRODUCT(%s,%s,'',(%s))", name, name, pc)
		products = append(products, p)
		pdf := w.add("PRODUCT_DEFINITION_FORMATION('','',%s)", p)
		pd := w.add("PRODUCT_DEFINITION('design','',%s,%s)", pdf, pdc)
		pds := w.add("PRODUCT_DEFINITION_SHAPE('','',%s)", pd)
		rep := w.add("ADVANCED_BREP_SHAPE_REPRESENTATION(%s,(%s),%s)", name, strings.Join(items, ","), ctx)
		w.add("SHAPE_DEFINITION_REPRESENTATION(%s,%s)", pds, rep)
	}
	w.add("PRODUCT_RELATED_PRODUCT_CATEGORY('part',$,(%s))", strings.Join(products, ","))
	w.add("MECHANICAL_DESIGN_GEOMETRIC_PRESENTATION_REPRESENTATION('',(%s),%s)", strings.Join(styled, ","), ctx)
	w.buf.WriteString("ENDSEC;\nEND-ISO-10303-21;\n")
	return w.buf.Bytes(), s.triangles(), nil
}

// stepWriter numbers entities in the order they are written, so the same scene always gives the same file.
type stepWriter struct {
	buf   bytes.Buffer
	next  int
	scale float64
}

func (w *stepWriter) add(format string, args ...any) string {
	w.next++
	id := "#" + strconv.Itoa(w.next)
	fmt.Fprintf(&w.buf, "%s=", id)
	fmt.Fprintf(&w.buf, format, args...)
	w.buf.WriteString(";\n")
	return id
}

func (w *stepWriter) header(name string) {
	if name == "" {
		name = "kiln"
	}
	// The time stamp is fixed so the output is deterministic.
	fmt.Fprintf(&w.buf, "ISO-10303-21;\nHEADER;\nFILE_DESCRIPTION(('kiln faceted B-rep'),'2;1');\nFILE_NAME(%s,'1970-01-01T00:00:00',(''),(''),'kiln','kiln','');\nFILE_SCHEMA(('AUTOMOTIVE_DESIGN { 1 0 10303 214 1 1 1 1 }'));\nENDSEC;\nDATA;\n", stepString(name))
}

// context writes the geometric context with its length, angle and solid angle units and an uncertainty a millionth of the largest object's size in the file unit.
func (w *stepWriter) context(unit string, s *solids) string {
	var length string
	switch unit {
	case "m":
		length = w.add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT($,.METRE.))")
	case "mm":
		length = w.add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT(.MILLI.,.METRE.))")
	case "cm":
		length = w.add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT(.CENTI.,.METRE.))")
	case "in":
		mm := w.add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT(.MILLI.,.METRE.))")
		measure := w.add("LENGTH_MEASURE_WITH_UNIT(LENGTH_MEASURE(25.4),%s)", mm)
		dims := w.add("DIMENSIONAL_EXPONENTS(1.,0.,0.,0.,0.,0.,0.)")
		length = w.add("(CONVERSION_BASED_UNIT('INCH',%s)LENGTH_UNIT()NAMED_UNIT(%s))", measure, dims)
	}
	angle := w.add("(NAMED_UNIT(*)PLANE_ANGLE_UNIT()SI_UNIT($,.RADIAN.))")
	solid := w.add("(NAMED_UNIT(*)SI_UNIT($,.STERADIAN.)SOLID_ANGLE_UNIT())")
	size := 0.0
	for _, o := range s.objects {
		size = max(size, objectSize(o))
	}
	unc := w.add("UNCERTAINTY_MEASURE_WITH_UNIT(LENGTH_MEASURE(%s),%s,'distance_accuracy_value','confusion accuracy')", stepReal(niceTolerance(size*1e-6*w.scale)), length)
	return w.add("(GEOMETRIC_REPRESENTATION_CONTEXT(3)GLOBAL_UNCERTAINTY_ASSIGNED_CONTEXT((%s))GLOBAL_UNIT_ASSIGNED_CONTEXT((%s,%s,%s))REPRESENTATION_CONTEXT('',''))", unc, length, angle, solid)
}

// niceTolerance rounds v up to a power of ten, at least 1e-7.
func niceTolerance(v float64) float64 {
	if v <= 1e-7 {
		return 1e-7
	}
	return math.Pow(10, math.Ceil(math.Log10(v)))
}

// objectSize is the diagonal of o's bounds in metres.
func objectSize(o solidObject) float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range o.pos {
		for c, v := range [3]float32{p.X, p.Y, p.Z} {
			lo[c] = math.Min(lo[c], float64(v))
			hi[c] = math.Max(hi[c], float64(v))
		}
	}
	d := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	return math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
}

func (w *stepWriter) point(p [3]float64) string {
	return w.add("CARTESIAN_POINT('',(%s,%s,%s))", stepReal(p[0]), stepReal(p[1]), stepReal(p[2]))
}

func (w *stepWriter) direction(d [3]float64) string {
	return w.add("DIRECTION('',(%s,%s,%s))", stepReal(d[0]), stepReal(d[1]), stepReal(d[2]))
}

func (w *stepWriter) axis(origin, z, x [3]float64) string {
	return w.add("AXIS2_PLACEMENT_3D('',%s,%s,%s)", w.point(origin), w.direction(z), w.direction(x))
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
func (w *stepWriter) solids(o solidObject) ([]stepShell, error) {
	faces, err := planarFaces(o)
	if err != nil {
		return nil, err
	}
	pos := make([][3]float64, len(o.pos))
	for i, p := range o.pos {
		pos[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	shells, shellOf := weldShells(pos, o.tris)
	// A vertex's point also locates the line of every edge that starts at it.
	type vertexRec struct{ point, vertex string }
	vertex := map[int32]vertexRec{}
	vertexID := func(v int32) vertexRec {
		if r, ok := vertex[v]; ok {
			return r
		}
		pt := w.point(zUp(o.pos[v], w.scale))
		r := vertexRec{point: pt, vertex: w.add("VERTEX_POINT('',%s)", pt)}
		vertex[v] = r
		return r
	}
	type edgeRec struct {
		id   string
		from int32
	}
	edges := map[topoEdge]edgeRec{}
	out := make([]stepShell, len(shells))
	area := make([]map[int]float64, len(shells))
	for i := range out {
		area[i] = map[int]float64{}
	}
	for _, f := range faces {
		var bounds []string
		for li, loop := range f.loops {
			oes := make([]string, len(loop))
			for k, a := range loop {
				b := loop[(k+1)%len(loop)]
				key := makeTopoEdge(int(a), int(b))
				e, ok := edges[key]
				if !ok {
					pa, pb := zUp(o.pos[a], w.scale), zUp(o.pos[b], w.scale)
					d := [3]float64{pb[0] - pa[0], pb[1] - pa[1], pb[2] - pa[2]}
					l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
					va, vb := vertexID(a), vertexID(b)
					dir := w.direction([3]float64{d[0] / l, d[1] / l, d[2] / l})
					vec := w.add("VECTOR('',%s,%s)", dir, stepReal(l))
					line := w.add("LINE('',%s,%s)", va.point, vec)
					e = edgeRec{id: w.add("EDGE_CURVE('',%s,%s,%s,.T.)", va.vertex, vb.vertex, line), from: a}
					edges[key] = e
				}
				sense := ".T."
				if e.from != a {
					sense = ".F."
				}
				oes[k] = w.add("ORIENTED_EDGE('',*,*,%s,%s)", e.id, sense)
			}
			loopID := w.add("EDGE_LOOP('',(%s))", strings.Join(oes, ","))
			kind := "FACE_BOUND"
			if li == 0 {
				kind = "FACE_OUTER_BOUND"
			}
			bounds = append(bounds, w.add("%s('',%s,.T.)", kind, loopID))
		}
		n := zUpDir(f.normal)
		origin := zUp(o.pos[f.loops[0][0]], w.scale)
		e0 := zUp(o.pos[f.loops[0][1]], w.scale)
		ref := [3]float64{e0[0] - origin[0], e0[1] - origin[1], e0[2] - origin[2]}
		// The reference direction is the first edge made exactly perpendicular to the normal.
		dot := ref[0]*n[0] + ref[1]*n[1] + ref[2]*n[2]
		ref = [3]float64{ref[0] - dot*n[0], ref[1] - dot*n[1], ref[2] - dot*n[2]}
		rl := math.Sqrt(ref[0]*ref[0] + ref[1]*ref[1] + ref[2]*ref[2])
		ref = [3]float64{ref[0] / rl, ref[1] / rl, ref[2] / rl}
		plane := w.add("PLANE('',%s)", w.axis(origin, n, ref))
		id := w.add("ADVANCED_FACE('',(%s),%s,.T.)", strings.Join(bounds, ","), plane)
		sh := shellOf[f.tris[0]]
		out[sh].faces = append(out[sh].faces, stepFace{id: id, material: f.material})
		area[sh][f.material] += f.area
	}
	for i := range out {
		ids := make([]string, len(out[i].faces))
		for k, f := range out[i].faces {
			ids[k] = f.id
		}
		out[i].shell = w.add("CLOSED_SHELL('',(%s))", strings.Join(ids, ","))
		best := -1.0
		for _, f := range out[i].faces {
			if a := area[i][f.material]; a > best {
				best, out[i].material = a, f.material
			}
		}
	}
	return out, nil
}

// zUpDir maps a direction of kiln's Y-up world to the Z-up frame zUp writes.
func zUpDir(d [3]float64) [3]float64 {
	return [3]float64{d[0], -d[2], d[1]}
}

// planarFace is one face of a solid: triangles of one material in one plane joined across their shared edges, bounded by an outer loop running counter-clockwise about the outward normal and any number of hole loops running clockwise.
type planarFace struct {
	tris     []int
	loops    [][]int32
	normal   [3]float64
	area     float64
	material int
}

// planarFaces groups o's triangles into planar faces. A face grows from its largest triangle over neighbours of the same material whose vertices all lie within a millionth of the object's size of the seed's plane and whose normals agree; a zero-area triangle joins the first face whose plane holds it, whatever its material. A group whose boundary touches itself at a vertex, or does not have exactly one outer loop, is split back into its triangles. Vertices that end up in the middle of a straight edge between two faces are then dropped.
func planarFaces(o solidObject) ([]planarFace, error) {
	pos := make([][3]float64, len(o.pos))
	for i, p := range o.pos {
		pos[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	tol := objectSize(o) * 1e-6
	n := len(o.tris)
	normal := make([][3]float64, n)
	area := make([]float64, n)
	for i, t := range o.tris {
		c := cross3(sub3(pos[t[1]], pos[t[0]]), sub3(pos[t[2]], pos[t[0]]))
		l := math.Sqrt(dot3(c, c))
		area[i] = l / 2
		if l > 0 {
			normal[i] = [3]float64{c[0] / l, c[1] / l, c[2] / l}
		}
	}
	// adj[3*t+k] is the triangle across edge k of t, from vertex k to k+1; the mesh is closed and manifold, so there is exactly one.
	adj := make([]int, 3*n)
	half := make(map[[2]int32]int, 3*n)
	for i, t := range o.tris {
		for k := range 3 {
			half[[2]int32{t[k], t[(k+1)%3]}] = i
		}
	}
	for i, t := range o.tris {
		for k := range 3 {
			adj[3*i+k] = half[[2]int32{t[(k+1)%3], t[k]}]
		}
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case area[a] > area[b]:
			return -1
		case area[a] < area[b]:
			return 1
		}
		return 0
	})
	region := make([]int, n)
	for i := range region {
		region[i] = -1
	}
	var faces []planarFace
	for _, seed := range order {
		if region[seed] >= 0 {
			continue
		}
		if area[seed] == 0 {
			t := o.tris[seed]
			p := o.pos[t[0]]
			return nil, fmt.Errorf("scene: step: object %q has a zero-area triangle at (%g, %g, %g) that no planar face holds", o.name, p.X, p.Y, p.Z)
		}
		rid := len(faces)
		nrm := normal[seed]
		d := dot3(nrm, pos[o.tris[seed][0]])
		onPlane := func(t int) bool {
			if area[t] > 0 && (o.mat[t] != o.mat[seed] || dot3(normal[t], nrm) < 1-1e-6) {
				return false
			}
			for _, v := range o.tris[t] {
				if math.Abs(dot3(nrm, pos[v])-d) > tol {
					return false
				}
			}
			return true
		}
		group := []int{seed}
		region[seed] = rid
		for q := 0; q < len(group); q++ {
			t := group[q]
			for k := range 3 {
				if u := adj[3*t+k]; region[u] < 0 && onPlane(u) {
					region[u] = rid
					group = append(group, u)
				}
			}
		}
		slices.Sort(group)
		if f, ok := faceLoops(o, pos, adj, region, group); ok {
			faces = append(faces, f)
			continue
		}
		// Split the group back into its triangles, each its own face; a zero-area one is left for another face to take.
		kept := group[:0]
		for _, t := range group {
			if area[t] == 0 {
				region[t] = -1
				continue
			}
			kept = append(kept, t)
		}
		for i, t := range kept {
			region[t] = len(faces) + i
		}
		for _, t := range kept {
			f, _ := faceLoops(o, pos, adj, region, []int{t})
			faces = append(faces, f)
		}
	}
	dropCollinear(pos, faces, tol*0.1)
	return faces, nil
}

// faceLoops traces the boundary of the triangles group, which region marks as one face, into an outer loop followed by hole loops; it reports false when the boundary touches itself at a vertex or does not make exactly one outer loop.
func faceLoops(o solidObject, pos [][3]float64, adj, region []int, group []int) (planarFace, bool) {
	f := planarFace{tris: group, material: o.mat[group[0]]}
	rid := region[group[0]]
	var nsum [3]float64
	next := map[int32]int32{}
	var starts []int32
	for _, t := range group {
		tr := o.tris[t]
		nsum = add3(nsum, cross3(sub3(pos[tr[1]], pos[tr[0]]), sub3(pos[tr[2]], pos[tr[0]])))
		for k := range 3 {
			if region[adj[3*t+k]] == rid {
				continue
			}
			a := tr[k]
			if _, dup := next[a]; dup {
				return f, false
			}
			next[a] = tr[(k+1)%3]
			starts = append(starts, a)
		}
	}
	l := math.Sqrt(dot3(nsum, nsum))
	f.area = l / 2
	f.normal = [3]float64{nsum[0] / l, nsum[1] / l, nsum[2] / l}
	used := map[int32]bool{}
	var outer []int32
	var holes [][]int32
	for _, s := range starts {
		if used[s] {
			continue
		}
		var loop []int32
		v := s
		for !used[v] {
			used[v] = true
			loop = append(loop, v)
			nv, ok := next[v]
			if !ok {
				return f, false
			}
			v = nv
		}
		if v != s || len(loop) < 3 {
			return f, false
		}
		// Newell's area about the face normal: positive for the outer loop, negative for a hole.
		var a [3]float64
		for k, v := range loop {
			a = add3(a, cross3(pos[v], pos[loop[(k+1)%len(loop)]]))
		}
		if dot3(a, f.normal) > 0 {
			if outer != nil {
				return f, false
			}
			outer = loop
		} else {
			holes = append(holes, loop)
		}
	}
	if outer == nil {
		return f, false
	}
	f.loops = append([][]int32{outer}, holes...)
	return f, true
}

// dropCollinear removes from every loop each vertex that joins exactly two edges in the whole solid, both on one straight line within tol, unless that leaves a loop with fewer than three vertices or duplicates an edge; such a vertex sits in the middle of a straight edge between two faces.
func dropCollinear(pos [][3]float64, faces []planarFace, tol float64) {
	type loopRef struct{ face, loop int }
	nbr := map[int32]map[int32]bool{}
	refs := map[int32][]loopRef{}
	link := func(a, b int32) {
		if nbr[a] == nil {
			nbr[a] = map[int32]bool{}
		}
		nbr[a][b] = true
	}
	for fi, f := range faces {
		for li, loop := range f.loops {
			for k, a := range loop {
				b := loop[(k+1)%len(loop)]
				link(a, b)
				link(b, a)
				refs[a] = append(refs[a], loopRef{fi, li})
			}
		}
	}
	verts := make([]int32, 0, len(nbr))
	for v := range nbr {
		verts = append(verts, v)
	}
	slices.Sort(verts)
	for changed := true; changed; {
		changed = false
		for _, v := range verts {
			if len(nbr[v]) != 2 {
				continue
			}
			var ab []int32
			for u := range nbr[v] {
				ab = append(ab, u)
			}
			a, b := ab[0], ab[1]
			if nbr[a][b] {
				continue
			}
			ba := sub3(pos[b], pos[a])
			lab := math.Sqrt(dot3(ba, ba))
			if lab == 0 || dot3(sub3(pos[a], pos[v]), sub3(pos[b], pos[v])) >= 0 {
				continue
			}
			c := cross3(ba, sub3(pos[v], pos[a]))
			if math.Sqrt(dot3(c, c))/lab > tol {
				continue
			}
			short := false
			for _, r := range refs[v] {
				short = short || len(faces[r.face].loops[r.loop]) <= 3
			}
			if short {
				continue
			}
			for _, r := range refs[v] {
				loop := faces[r.face].loops[r.loop]
				i := slices.Index(loop, v)
				faces[r.face].loops[r.loop] = slices.Delete(loop, i, i+1)
			}
			delete(nbr[a], v)
			delete(nbr[b], v)
			link(a, b)
			link(b, a)
			nbr[v] = nil
			changed = true
		}
	}
}

func add3(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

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
