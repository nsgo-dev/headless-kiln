package gn

import (
	"fmt"
	"strings"
)

// For Each Geometry Element zones. A For Each Geometry Element Output node runs its zone once for each selected element of its domain on each component of the geometry its input node is given, in the order of the components and then of the elements, each run in a frame of its own whose input node gives the element's index, the element as a geometry of its own and the input items' values for it. The main items become attributes of the input geometry on the domain, zero for the elements left out, and the generated geometries are joined, each with the items below it stored on it as attributes of their domains and the input geometry's attributes on the element given to all its points or instances where it lacks them.

// JoinGeometry joins geometry sets as Join Geometry does; the package that evaluates Join Geometry sets it.
var JoinGeometry func(gs ...*Geometry) *Geometry

// eachStep is one run of a For Each Geometry Element zone: the element's index on the domain of component comp, the input items' values for it by identifier, and the element as a geometry, made when it is asked for.
type eachStep struct {
	index   int
	comp    Component
	domain  Domain
	items   map[string]Value
	element *Geometry
}

// foreachOutput runs the zone of the node's input node over each selected element and sets the main geometry, the joined generated geometries and the fields that read the items stored on them.
func foreachOutput(x *Exec) error {
	z := x.Node.Zone
	if z == nil {
		return nil
	}
	f := x.f
	in := &Exec{Node: z.In, Env: x.Env, f: f, outs: map[*Socket]Value{}}
	g, err := in.Geometry("Geometry")
	if err != nil {
		return err
	}
	sel, err := in.Field("Selection", TBool)
	if err != nil {
		return err
	}
	st := x.Node.V.Get("storage")
	d := Domain(st.Int("domain"))
	genDomain := map[string]Domain{}
	for _, it := range st.Sub("generation_items").Elems("items") {
		genDomain[fmt.Sprintf("Generation_%d", it.Int("identifier"))] = Domain(it.Int("domain"))
	}
	var inputs []*Socket
	for _, s := range ItemSockets(z.In.Inputs) {
		if s.Identifier != "Geometry" && s.Identifier != "Selection" {
			inputs = append(inputs, s)
		}
	}
	var mains, gens []*Socket
	for _, s := range ItemSockets(x.Node.Inputs) {
		switch {
		case strings.HasPrefix(s.Identifier, "Main_"):
			mains = append(mains, s)
		case strings.HasPrefix(s.Identifier, "Generation_"):
			gens = append(gens, s)
		}
	}
	mainNames := make([]string, len(mains))
	for k, s := range mains {
		mainNames[k] = NewAnonymous(s.Name)
	}
	genNames := map[string]string{}
	for _, s := range gens {
		if s.Type != TGeometry {
			genNames[s.Identifier] = NewAnonymous(s.Name)
		}
	}
	generated := map[string][]*Geometry{}
	total := 0
	main := g.Copy()
	for _, comp := range g.Components() {
		if !hasDomain(comp, d) {
			continue
		}
		n := comp.Size(d)
		ctx := NewContext(comp, d)
		s, err := ctx.EvalFull(sel)
		if err != nil {
			return err
		}
		vals := make([]*Array, len(inputs))
		for k, sock := range inputs {
			v, err := f.input(sock)
			if err != nil {
				return err
			}
			if v.Field == nil {
				continue
			}
			if vals[k], err = ctx.EvalFull(v.Field); err != nil {
				return err
			}
		}
		mainVals := make([]*Array, len(mains))
		for k, sock := range mains {
			mainVals[k] = NewArray(sock.Type, n)
		}
		for i := range n {
			if !s.Bool(i) {
				continue
			}
			step := newFrame(f.env, f.tree, f, nil)
			step.zone = z
			step.each = &eachStep{index: i, comp: comp, domain: d, items: map[string]Value{}}
			for k, sock := range inputs {
				if vals[k] == nil {
					if step.each.items[sock.Identifier], err = f.input(sock); err != nil {
						return err
					}
					continue
				}
				one := NewArray(vals[k].Type, 1)
				one.Copy(0, vals[k], i)
				step.each.items[sock.Identifier] = FieldValue(Single(one))
			}
			for k, sock := range mains {
				v, err := step.input(sock)
				if err != nil {
					return err
				}
				if v.Field == nil {
					continue
				}
				a, err := NewContext(nil, d).Eval(v.Field)
				if err != nil {
					return err
				}
				mainVals[k].Copy(i, a, 0)
			}
			var cur string
			for _, sock := range gens {
				v, err := step.input(sock)
				if err != nil {
					return err
				}
				if sock.Type == TGeometry {
					cur = sock.Identifier
					geo := v.Geometry
					if geo == nil {
						geo = &Geometry{}
					}
					if total, err = checkGenerated(total, geo); err != nil {
						return err
					}
					if geo, err = propagate(geo, comp, d, i); err != nil {
						return err
					}
					generated[cur] = append(generated[cur], geo)
					continue
				}
				list := generated[cur]
				if cur == "" || v.Field == nil || len(list) == 0 {
					continue
				}
				if list[len(list)-1], err = storeOn(list[len(list)-1], genNames[sock.Identifier], genDomain[sock.Identifier], v.Field); err != nil {
					return err
				}
			}
		}
		if len(mains) > 0 {
			c := CopyComponent(comp)
			for k, sock := range mains {
				c.Attrs().Set(&Attribute{Name: mainNames[k], Domain: d, DataType: DataTypeOf(sock.Type), Data: mainVals[k]})
			}
			main = main.Replace(c)
		}
	}
	x.Set("Geometry", GeometryValue(main))
	for k, sock := range mains {
		x.SetField(sock.Identifier, FromInput(sock.Type, NamedInput{Name: mainNames[k], Type: sock.Type}))
	}
	for _, sock := range gens {
		if sock.Type != TGeometry {
			x.SetField(sock.Identifier, FromInput(sock.Type, NamedInput{Name: genNames[sock.Identifier], Type: sock.Type}))
			continue
		}
		joined := &Geometry{}
		if gs := generated[sock.Identifier]; len(gs) > 0 && JoinGeometry != nil {
			joined = JoinGeometry(gs...)
		}
		x.Set(sock.Identifier, GeometryValue(joined))
	}
	return nil
}

// foreachInput is the value output s of the zone's input node gives in a run: the element's index, the element or the input item of s's identifier, zero outside a run.
func (f *frame) foreachInput(s *Socket) (Value, error) {
	e := f.each
	if e == nil || f.zone == nil || s.Node != f.zone.In {
		return ZeroValue(s.Type), nil
	}
	switch s.Identifier {
	case "Index":
		return FieldValue(Single(IntValue(int32(e.index)))), nil
	case "Element":
		if e.element == nil {
			el, err := element(e.comp, e.domain, e.index)
			if err != nil {
				return Value{}, err
			}
			e.element = el
		}
		return GeometryValue(e.element), nil
	}
	if v, ok := e.items[s.Identifier]; ok {
		if c, ok := v.Convert(s.Type); ok {
			return c, nil
		}
	}
	return ZeroValue(s.Type), nil
}

// hasDomain reports whether component c has domain d.
func hasDomain(c Component, d Domain) bool {
	for _, x := range Domains(c) {
		if x == d {
			return true
		}
	}
	return false
}

// element is element i of domain d of component c as a geometry of its own: a mesh of the vertex, the edge and its two vertices or the face with its vertices, edges and corners in the face's order; a point cloud of the point; a curve of the point or of the curve's points; or the instance. Each attribute keeps the element's values on the domains the element has; one on a domain it lacks is interpolated to its vertices, or a face attribute to its edge, but a built-in attribute of another domain is left out.
func element(c Component, d Domain, i int) (*Geometry, error) {
	// src holds, for each domain the element has, the indices of its elements in c.
	src := map[Domain][]int32{}
	var out Component
	switch c := c.(type) {
	case *Mesh:
		m := &Mesh{FaceOffsets: []int32{0}}
		switch d {
		case Point:
			src[Point] = []int32{int32(i)}
		case Edge:
			e := c.Edges[i]
			src[Point], src[Edge] = []int32{e[0], e[1]}, []int32{int32(i)}
			m.Edges = [][2]int32{{0, 1}}
		case Face:
			a, b := c.FaceOffsets[i], c.FaceOffsets[i+1]
			edges := MeshCornerEdges(c)
			n := b - a
			for k := range n {
				src[Point] = append(src[Point], c.CornerVerts[a+k])
				src[Edge] = append(src[Edge], edges[a+k])
				src[Corner] = append(src[Corner], a+k)
				m.Edges = append(m.Edges, [2]int32{k, (k + 1) % n})
				m.CornerVerts = append(m.CornerVerts, k)
			}
			src[Face] = []int32{int32(i)}
			m.FaceOffsets = []int32{0, n}
		default:
			return &Geometry{}, nil
		}
		out = m
	case *PointCloud:
		src[Point] = []int32{int32(i)}
		out = &PointCloud{}
	case *Curves:
		cv := &Curves{}
		switch d {
		case Point:
			k := 0
			for k+1 < len(c.CurveOffsets)-1 && int(c.CurveOffsets[k+1]) <= i {
				k++
			}
			src[Point], src[Curve] = []int32{int32(i)}, []int32{int32(k)}
			cv.CurveOffsets = []int32{0, 1}
		case Curve:
			for p := c.CurveOffsets[i]; p < c.CurveOffsets[i+1]; p++ {
				src[Point] = append(src[Point], p)
			}
			src[Curve] = []int32{int32(i)}
			cv.CurveOffsets = []int32{0, int32(len(src[Point]))}
		}
		cv.Materials = c.Materials
		out = cv
	case *Instances:
		src[Instance] = []int32{int32(i)}
		out = &Instances{References: []*Reference{c.References[c.Refs[i]]}, Refs: []int32{0}}
	default:
		return &Geometry{}, nil
	}
	for _, a := range c.Attrs().List {
		if idx, ok := src[a.Domain]; ok {
			out.Attrs().Set(&Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: gather(a.Data, idx)})
			continue
		}
		// A domain the element lacks moves to the one below it that it has: corners to vertices, faces to the edge.
		to := Point
		if a.Domain == Face && src[Edge] != nil {
			to = Edge
		}
		if b, ok := Builtin(c, a.Name); ok && b.Domain != to {
			continue
		}
		v, err := c.Adapt(a.Data, a.Domain, to)
		if err != nil {
			return nil, err
		}
		out.Attrs().Set(&Attribute{Name: a.Name, Domain: to, DataType: a.DataType, Data: gather(v, src[to])})
	}
	return (&Geometry{}).Replace(out), nil
}

// gather is a's elements at idx, in turn.
func gather(a *Array, idx []int32) *Array {
	out := NewArray(a.Type, len(idx))
	for k, i := range idx {
		out.Copy(k, a, int(i))
	}
	return out
}

// propagate returns geo with the attributes of component c on element i of domain d given to every point of each mesh, point cloud and curves of geo and every instance of its instances that lacks them, but the built-in attributes of either.
func propagate(geo *Geometry, c Component, d Domain, i int) (*Geometry, error) {
	if len(c.Attrs().List) == 0 {
		return geo, nil
	}
	out := geo
	for _, gc := range geo.Components() {
		to := Point
		switch gc.(type) {
		case *Mesh, *PointCloud, *Curves:
		case *Instances:
			to = Instance
		default:
			continue
		}
		n := gc.Size(to)
		var cc Component
		for _, a := range c.Attrs().List {
			if gc.Attrs().Get(a.Name) != nil {
				continue
			}
			if _, ok := Builtin(gc, a.Name); ok {
				continue
			}
			if _, ok := Builtin(c, a.Name); ok {
				continue
			}
			v, err := c.Adapt(a.Data, a.Domain, d)
			if err != nil {
				return nil, err
			}
			if cc == nil {
				cc = CopyComponent(gc)
			}
			cc.Attrs().Set(&Attribute{Name: a.Name, Domain: to, DataType: a.DataType, Data: gather(v, []int32{int32(i)}).Expand(n)})
		}
		if cc != nil {
			out = out.Replace(cc)
		}
	}
	return out, nil
}

// storeOn returns geo with field fl, evaluated on domain d of each of its components that has it and of those of the geometry its instances place, stored as attribute name.
func storeOn(geo *Geometry, name string, d Domain, fl *Field) (*Geometry, error) {
	return ModifyAll(geo, func(g *Geometry) (*Geometry, error) {
		out := g
		for _, gc := range g.Components() {
			if !hasDomain(gc, d) {
				continue
			}
			a, err := NewContext(gc, d).EvalFull(fl)
			if err != nil {
				return nil, err
			}
			cc := CopyComponent(gc)
			cc.Attrs().Set(&Attribute{Name: name, Domain: d, DataType: DataTypeOf(fl.Type), Data: a})
			out = out.Replace(cc)
		}
		return out, nil
	})
}
