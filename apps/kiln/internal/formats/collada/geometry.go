package collada

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// source is a <source>'s array as its accessor reads it.
type source struct {
	id                    string
	vals                  []float64
	names                 []string
	stride, count, offset int
}

func (s *source) at(i int) []float64 {
	if s == nil || s.vals == nil || i < 0 || i >= s.count {
		return nil
	}
	o := s.offset + i*s.stride
	return s.vals[o : o+s.stride]
}

// readSource reads source element e, nil (warned) when its accessor does not fit its array.
func (r *reader) readSource(e *elem, label string) *source {
	if e == nil {
		return nil
	}
	s := &source{id: e.attr("id")}
	acc := e.path("technique_common", "accessor")
	s.stride = acc.intAttr("stride", 1)
	s.offset = acc.intAttr("offset", 0)
	n := 0
	switch {
	case e.child("float_array") != nil:
		s.vals = e.child("float_array").floats()
		if s.vals == nil {
			r.warn("source", label, fmt.Sprintf("source %s holds a number that is not one; left out", s.id))
			return nil
		}
		n = len(s.vals)
	case e.child("int_array") != nil:
		s.vals = e.child("int_array").floats()
		n = len(s.vals)
	case e.child("Name_array") != nil || e.child("IDREF_array") != nil:
		a := e.child("Name_array")
		if a == nil {
			a = e.child("IDREF_array")
		}
		s.names = fieldsOf(a.text)
		n = len(s.names)
	default:
		r.warn("source", label, fmt.Sprintf("source %s holds no array the reader reads; left out", s.id))
		return nil
	}
	s.count = acc.intAttr("count", 0)
	if acc == nil {
		s.count = n
	}
	if s.stride < 1 || s.offset < 0 || s.count < 0 || s.count > 0 && s.offset+(s.count-1)*s.stride+s.stride > n {
		r.warn("source", label, fmt.Sprintf("source %s: an accessor of %d elements of %d from %d does not fit its %d values; left out", s.id, s.count, s.stride, s.offset, n))
		return nil
	}
	return s
}

func fieldsOf(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' || s[i] == '\n' || s[i] == '\t' || s[i] == '\r' {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	return out
}

type input struct {
	semantic string
	src      *source
	offset   int
	set      int
}

// geometry returns the mesh of geometry id, built the first time.
func (r *reader) geometry(id, label string) *Mesh {
	if m, ok := r.meshes[id]; ok {
		return m
	}
	r.meshes[id] = nil
	g := r.ids[id]
	if g == nil || g.name != "geometry" {
		r.warn("geometry", label, fmt.Sprintf("instances %s, which is not a geometry; left out", id))
		return nil
	}
	name := g.attr("name")
	if name == "" {
		name = id
	}
	mesh := g.child("mesh")
	if mesh == nil {
		r.warn("geometry", name, "the geometry is not a polygon mesh (convex_mesh, spline or brep); left out")
		return nil
	}
	sources := map[string]*source{}
	src := func(u string) *source {
		id := urlID(u)
		if s, ok := sources[id]; ok {
			return s
		}
		e := r.ids[id]
		var s *source
		if e != nil && e.name == "source" {
			s = r.readSource(e, name)
		}
		sources[id] = s
		return s
	}
	var vertInputs []input
	vid := ""
	if v := mesh.child("vertices"); v != nil {
		vid = v.attr("id")
		for _, in := range v.all("input") {
			vertInputs = append(vertInputs, input{semantic: in.attr("semantic"), src: src(in.attr("source"))})
		}
	}
	var positions *source
	for _, in := range vertInputs {
		if in.semantic == "POSITION" {
			positions = in.src
		}
	}
	if positions == nil || positions.stride < 3 {
		r.warn("geometry", name, "the geometry has no POSITION source of three numbers; left out")
		return nil
	}
	b := &meshBuilder{m: &Mesh{Name: name}, groups: map[string]int{}}
	for _, p := range mesh.kids {
		switch p.name {
		case "triangles", "polylist", "polygons", "trifans", "tristrips":
		case "lines", "linestrips":
			r.warn("geometry", name, "<"+p.name+"> are not surfaces; left out")
			continue
		default:
			continue
		}
		var ins []input
		stride := 0
		for _, in := range p.all("input") {
			it := input{semantic: in.attr("semantic"), offset: in.intAttr("offset", 0), set: in.intAttr("set", 0)}
			if it.semantic != "VERTEX" {
				it.src = src(in.attr("source"))
			} else if urlID(in.attr("source")) != vid {
				r.warn("geometry", name, "a VERTEX input names another vertices element; the geometry's own is used")
			}
			if it.offset < 0 || it.offset > 64 {
				r.warn("geometry", name, fmt.Sprintf("<%s> input offset %d; the primitive is left out", p.name, it.offset))
				ins = nil
				break
			}
			stride = max(stride, it.offset+1)
			ins = append(ins, it)
		}
		if len(ins) == 0 {
			continue
		}
		pick := func(sem string) *input {
			var best *input
			for i := range ins {
				if ins[i].semantic == sem && ins[i].src != nil && (best == nil || ins[i].set < best.set) {
					best = &ins[i]
				}
			}
			return best
		}
		var vertex *input
		for i := range ins {
			if ins[i].semantic == "VERTEX" {
				vertex = &ins[i]
			}
		}
		if vertex == nil {
			r.warn("geometry", name, "<"+p.name+"> has no VERTEX input; left out")
			continue
		}
		c := corners{pos: positions, posOff: vertex.offset}
		for _, vi := range vertInputs {
			switch vi.semantic {
			case "NORMAL":
				c.nrm, c.nrmOff = vi.src, vertex.offset
			case "TEXCOORD":
				if c.uv == nil {
					c.uv, c.uvOff = vi.src, vertex.offset
				}
			case "COLOR":
				c.col, c.colOff = vi.src, vertex.offset
			}
		}
		if in := pick("NORMAL"); in != nil {
			c.nrm, c.nrmOff = in.src, in.offset
		}
		if in := pick("TEXCOORD"); in != nil {
			c.uv, c.uvOff, c.uvSet = in.src, in.offset, in.set
			for _, it := range ins {
				if it.semantic == "TEXCOORD" && it.src != nil && it.set != in.set && !slices.ContainsFunc(c.more, func(o input) bool { return o.set == it.set }) {
					c.more = append(c.more, it)
				}
			}
		}
		if in := pick("COLOR"); in != nil {
			c.col, c.colOff = in.src, in.offset
		}
		if err := b.primitive(r, p, stride, c); err != nil {
			r.warn("geometry", name, fmt.Sprintf("<%s>: %v; left out", p.name, err))
		}
	}
	m := b.finish()
	if m == nil {
		r.warn("geometry", name, "the geometry has no polygons; left out")
		return nil
	}
	r.sc.Polygons += b.polygons
	r.meshes[id] = m
	return m
}

// corners says where a primitive's corners find their attributes: each source and the offset of its index in a corner.
type corners struct {
	pos, nrm, uv, col             *source
	posOff, nrmOff, uvOff, colOff int
	// uvSet is the number of the UV set uv is, the lowest, and more are the inputs of the others.
	uvSet int
	more  []input
}

// uvRef is where a vertex finds its texture coordinates in UV set set.
type uvRef struct {
	set, i int
	src    string
}

type vkey struct {
	pos        int
	nrm, uv    int
	col        int
	nSrc, uSrc string
	cSrc       string
	// more names the UV sets after the first in meshBuilder.more.
	more string
}

type meshBuilder struct {
	m        *Mesh
	w        polymesh.Welder[vkey]
	srcs     map[string]*source
	pos      *source
	groups   map[string]int
	polygons int
	// more holds what vkey.more names, and sets the numbers of the UV sets the primitives have.
	more map[string][]uvRef
	sets map[int]bool
}

func (b *meshBuilder) primitive(r *reader, p *elem, stride int, c corners) error {
	var polys [][]int // corner lists, each a polygon's corners as offsets into idx
	var idx []int
	kind := p.name
	addP := func(e *elem) ([]int, error) {
		v, ok := e.ints()
		if !ok {
			return nil, fmt.Errorf("a <p> index is not an integer")
		}
		if len(v)%stride != 0 {
			return nil, fmt.Errorf("<p> holds %d indices, not a multiple of the %d inputs' offsets", len(v), stride)
		}
		base := len(idx) / stride
		idx = append(idx, v...)
		out := make([]int, len(v)/stride)
		for i := range out {
			out[i] = base + i
		}
		return out, nil
	}
	switch kind {
	case "triangles":
		cs, err := addP(p.child("p"))
		if err != nil {
			return err
		}
		for i := 0; i+2 < len(cs); i += 3 {
			polys = append(polys, cs[i:i+3])
		}
	case "polylist":
		cs, err := addP(p.child("p"))
		if err != nil {
			return err
		}
		vc, ok := p.child("vcount").ints()
		if !ok {
			return fmt.Errorf("a <vcount> is not an integer")
		}
		at := 0
		for _, n := range vc {
			if n < 0 || at+n > len(cs) {
				return fmt.Errorf("<vcount> names more corners than <p> holds")
			}
			polys = append(polys, cs[at:at+n])
			at += n
		}
	case "polygons":
		for _, k := range p.kids {
			switch k.name {
			case "p":
				cs, err := addP(k)
				if err != nil {
					return err
				}
				polys = append(polys, cs)
			case "ph":
				r.warn("geometry", b.m.Name, "polygon holes (<ph>) are left out; their outer polygons are kept")
				cs, err := addP(k.child("p"))
				if err != nil {
					return err
				}
				polys = append(polys, cs)
			}
		}
	case "trifans", "tristrips":
		for _, k := range p.all("p") {
			cs, err := addP(k)
			if err != nil {
				return err
			}
			for i := 2; i < len(cs); i++ {
				switch {
				case kind == "trifans":
					polys = append(polys, []int{cs[0], cs[i-1], cs[i]})
				case i%2 == 0:
					polys = append(polys, []int{cs[i-2], cs[i-1], cs[i]})
				default:
					polys = append(polys, []int{cs[i-1], cs[i-2], cs[i]})
				}
			}
		}
	}
	at := func(corner, off int) int { return idx[corner*stride+off] }
	sym := p.attr("material")
	gi, ok := b.groups[sym]
	if !ok {
		gi = len(b.m.Groups)
		b.groups[sym] = gi
		b.m.Groups = append(b.m.Groups, Group{Symbol: sym})
	}
	if b.srcs == nil {
		b.srcs = map[string]*source{}
		b.more = map[string][]uvRef{}
		b.sets = map[int]bool{}
	}
	b.pos = c.pos
	if c.uv != nil {
		b.sets[c.uvSet] = true
	}
	for _, in := range c.more {
		b.sets[in.set] = true
	}
	var tris, faces []uint32
	ref := func(s *source, i int) (int, string) {
		if s == nil {
			return -1, ""
		}
		if s.at(i) == nil {
			return -2, ""
		}
		id := s.id
		if id == "" {
			id = strconv.Itoa(len(b.srcs))
		}
		b.srcs[id] = s
		return i, id
	}
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		pts := make([][3]float64, len(poly))
		verts := make([]uint32, len(poly))
		for k, cn := range poly {
			pi := at(cn, c.posOff)
			pv := c.pos.at(pi)
			if pv == nil {
				return fmt.Errorf("a corner names position %d of %d", pi, c.pos.count)
			}
			pts[k] = [3]float64{pv[0], pv[1], pv[2]}
			key := vkey{pos: pi}
			key.nrm, key.nSrc = ref(c.nrm, at(cn, c.nrmOff))
			key.uv, key.uSrc = ref(c.uv, at(cn, c.uvOff))
			key.col, key.cSrc = ref(c.col, at(cn, c.colOff))
			past := false
			if len(c.more) > 0 {
				refs := make([]uvRef, len(c.more))
				for j, in := range c.more {
					refs[j].set = in.set
					refs[j].i, refs[j].src = ref(in.src, at(cn, in.offset))
					past = past || refs[j].i == -2
				}
				key.more = fmt.Sprint(refs)
				b.more[key.more] = refs
			}
			if past || key.nrm == -2 || key.uv == -2 || key.col == -2 {
				return fmt.Errorf("a corner names a normal, texture coordinate or colour past its source")
			}
			verts[k] = b.w.Vertex(key)
		}
		faces = append(faces, uint32(len(poly)))
		for _, t := range polymesh.Triangulate(pts) {
			tris = append(tris, verts[t[0]], verts[t[1]], verts[t[2]])
		}
	}
	// A primitive that fails part way adds none of its triangles.
	b.m.Groups[gi].Indices = append(b.m.Groups[gi].Indices, tris...)
	b.m.Groups[gi].Faces = append(b.m.Groups[gi].Faces, faces...)
	b.polygons += len(polys)
	return nil
}

func (b *meshBuilder) finish() *Mesh {
	if len(b.w.Keys) == 0 {
		return nil
	}
	m := b.m
	var groups []Group
	for _, g := range m.Groups {
		if len(g.Indices) > 0 {
			groups = append(groups, g)
		}
	}
	m.Groups = groups
	anyN, anyUV, anyC := false, false, false
	for _, k := range b.w.Keys {
		anyN = anyN || k.nrm >= 0
		anyUV = anyUV || k.uv >= 0
		anyC = anyC || k.col >= 0
	}
	n := len(b.w.Keys)
	m.Positions = make([][3]float64, n)
	m.Points = make([]int, n)
	if anyN {
		m.Normals = make([][3]float64, n)
	}
	if anyUV {
		m.UVs = make([][2]float64, n)
	}
	if anyC {
		m.Colors = make([][4]float64, n)
	}
	for i, k := range b.w.Keys {
		p := b.pos.at(k.pos)
		m.Positions[i] = [3]float64{p[0], p[1], p[2]}
		m.Points[i] = k.pos
		if anyN && k.nrm >= 0 {
			if v := b.srcs[k.nSrc].at(k.nrm); len(v) >= 3 {
				m.Normals[i] = [3]float64{v[0], v[1], v[2]}
			}
		}
		if anyUV && k.uv >= 0 {
			if v := b.srcs[k.uSrc].at(k.uv); len(v) >= 2 {
				m.UVs[i] = [2]float64{v[0], v[1]}
			}
		}
		if anyC {
			c := [4]float64{1, 1, 1, 1}
			if k.col >= 0 {
				v := b.srcs[k.cSrc].at(k.col)
				for j := 0; j < len(v) && j < 4; j++ {
					c[j] = v[j]
				}
			}
			m.Colors[i] = c
		}
	}
	if anyUV {
		b.moreUVs()
	}
	for i := range m.Normals {
		v := m.Normals[i]
		if l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]); l > 0 {
			m.Normals[i] = [3]float64{v[0] / l, v[1] / l, v[2] / l}
		}
	}
	return m
}

// moreUVs gives b's mesh its UV sets after the first. A vertex of a primitive without one of them has its first there.
func (b *meshBuilder) moreUVs() {
	sets := slices.Sorted(maps.Keys(b.sets))
	b.m.UVSet = sets[0]
	for _, set := range sets[1:] {
		uvs := slices.Clone(b.m.UVs)
		for i, k := range b.w.Keys {
			for _, r := range b.more[k.more] {
				if r.set != set {
					continue
				}
				if v := b.srcs[r.src].at(r.i); len(v) >= 2 {
					uvs[i] = [2]float64{v[0], v[1]}
				}
			}
		}
		b.m.MoreUVs = append(b.m.MoreUVs, UVSet{Set: set, UVs: uvs})
	}
}
