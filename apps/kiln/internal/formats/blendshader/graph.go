package blendshader

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// A material's node tree is read into a flat graph: every group instance's nodes inlined, and every link followed through reroutes, muted nodes, group nodes and group inputs and outputs, so each input names the node output that feeds it or keeps its own value.

// node is one shader node of the flattened graph.
type node struct {
	idname string
	// label names the node in reports, with the groups it is inside.
	label string
	v     blend.Value
	in    []*input
	out   []*output
	// muted, group and the tree fields hold what flattening needs: a muted node passes its inputs through, a group node runs inner, whose Group Input nodes read the group node's inputs.
	muted bool
	inner *treeInst
	outer *node
	// konst is the value of a synthetic constant node; conv is set for a synthetic node that converts its one input to its output's type at a group boundary.
	konst vec
	conv  bool
}

type input struct {
	id, name string
	typ      sockType
	// def is the socket's own value, used when nothing feeds it.
	def   vec
	avail bool
	// link is the output feeding the input once read, src the output it resolves to through reroutes, groups and muted nodes (nil for none).
	link *output
	src  *output
}

type output struct {
	node     *node
	id, name string
	typ      sockType
	def      vec
	avail    bool
}

// treeInst is one instance of a node tree: the top-level material tree or a group's tree under one group node.
type treeInst struct {
	nodes []*node
	// groupOut is the active Group Output node of a group's tree.
	groupOut *node
}

type graph struct {
	nodes  []*node
	output *node
	warn   func(kind, format string, args ...any)
	depth  int
	// socket overrides the default values of the material's own nodes' sockets (Options.Socket).
	socket func(path string, v *[3]float32)
	// clip is the alpha clip before the material's Principled BSDF, nil for none.
	clip *alphaClip
	// occlusion is the input the material's occlusion comes from (findOcclusion), nil for none, and occlusionStrength its strength.
	occlusion         *input
	occlusionStrength float32
}

// maxGroupDepth bounds group nesting, so a group that contains itself through a broken file is not followed forever.
const maxGroupDepth = 32

func (g *graph) readTree(nt blend.Value, outer *node, path string) *treeInst {
	t := &treeInst{}
	byB := map[*blend.Block]*node{}
	socks := map[*blend.Block]any{}
	for _, nv := range nt.List("nodes") {
		n := &node{idname: nv.String("idname"), v: nv, outer: outer}
		n.label = path + nv.String("name")
		// NODE_MUTED
		n.muted = nv.Int("flag")&(1<<9) != 0
		for _, s := range nv.List("inputs") {
			in := &input{id: s.String("identifier"), name: s.String("name"), typ: sockType(s.Int("type")), avail: s.Int("flag")&(1<<3) == 0}
			in.def = g.override(outer, nv, "inputs", len(n.in), socketDefault(s))
			n.in = append(n.in, in)
			socks[s.Block()] = in
		}
		for _, s := range nv.List("outputs") {
			o := &output{node: n, id: s.String("identifier"), name: s.String("name"), typ: sockType(s.Int("type")), avail: s.Int("flag")&(1<<3) == 0}
			o.def = g.override(outer, nv, "outputs", len(n.out), socketDefault(s))
			n.out = append(n.out, o)
			socks[s.Block()] = o
		}
		byB[nv.Block()] = n
		t.nodes = append(t.nodes, n)
		g.nodes = append(g.nodes, n)
		switch n.idname {
		case "NodeGroupOutput":
			// NODE_DO_OUTPUT marks the group's active output.
			if t.groupOut == nil || nv.Int("flag")&(1<<6) != 0 {
				t.groupOut = n
			}
		case "ShaderNodeGroup":
			gt := nv.Get("id")
			switch {
			case !gt.Valid():
				g.warn("shader_node", "the group node %s has no node tree; the inputs it feeds keep their own values", n.label)
			case g.depth >= maxGroupDepth:
				g.warn("shader_node", "the group node %s is nested deeper than %d groups; the inputs it feeds keep their own values", n.label, maxGroupDepth)
			default:
				g.depth++
				n.inner = g.readTree(gt, n, n.label+" > ")
				g.depth--
			}
		}
	}
	for _, lv := range nt.List("links") {
		from := byB[lv.Deref("fromnode")]
		fs, _ := socks[lv.Deref("fromsock")].(*output)
		ts, _ := socks[lv.Deref("tosock")].(*input)
		// NODE_LINK_MUTED passes nothing.
		if from == nil || fs == nil || ts == nil || lv.Int("flag")&(1<<4) != 0 {
			continue
		}
		ts.link = fs
	}
	return t
}

// override returns def as Options.Socket sets the default value of socket i of the list (inputs or outputs) of node nv, a node of the material's own tree (outer nil), addressed by its RNA path as an F-curve is: nodes["<name>"].inputs[<i>].default_value.
func (g *graph) override(outer *node, nv blend.Value, list string, i int, def vec) vec {
	if g.socket == nil || outer != nil {
		return def
	}
	v := [3]float32{def.X, def.Y, def.Z}
	g.socket(fmt.Sprintf("%s.%s[%d].default_value", nodeRNA(nv), list, i), &v)
	return vec{X: v[0], Y: v[1], Z: v[2]}
}

// nodeRNA is the RNA path of node nv in its tree, nodes["<name>"], as an F-curve addresses it.
func nodeRNA(nv blend.Value) string {
	return `nodes["` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(nv.String("name")) + `"]`
}

// prop returns vals, the components of the property of x's node at rel, its RNA path below the node such as color_ramp.elements[1].position, as Options.Property sets them for a node of the material's own tree.
func (x *nc) prop(rel string, vals ...float32) []float32 {
	if f := x.c.opts.Property; f != nil && x.n.outer == nil && x.n.v.Valid() {
		f(nodeRNA(x.n.v)+"."+rel, vals)
	}
	return vals
}

// propBool returns the boolean property of x's node at rel, whose saved value is v, as Options.Property sets it.
func (x *nc) propBool(rel string, v bool) bool {
	f := float32(0)
	if v {
		f = 1
	}
	return x.prop(rel, f)[0] != 0
}

// socketDefault reads a socket's default_value: a float, int or boolean into X, a vector or colour into X, Y, Z.
func socketDefault(s blend.Value) vec {
	dv := s.Get("default_value")
	if !dv.Valid() {
		return vec{}
	}
	f := dv.Floats("value")
	var v vec
	if len(f) > 0 {
		v.X = float32(f[0])
	}
	if len(f) > 2 {
		v.Y, v.Z = float32(f[1]), float32(f[2])
	}
	return v
}

// materialOutput returns the material output Cycles renders with: the active one for all engines or Cycles, else the first such.
func materialOutput(t *treeInst) *node { return shaderOutput(t, "ShaderNodeOutputMaterial") }

// shaderOutput returns the output node of kind idname Cycles renders the tree with: the active one among those not for EEVEE alone, else the first of them.
func shaderOutput(t *treeInst, idname string) *node {
	var first, active *node
	for _, n := range t.nodes {
		// custom1 is the output's target: 0 all, 1 EEVEE, 2 Cycles.
		if n.idname != idname || n.v.Int("custom1") == 1 {
			continue
		}
		if first == nil {
			first = n
		}
		if n.v.Int("flag")&(1<<6) != 0 && active == nil {
			active = n
		}
	}
	if active != nil {
		return active
	}
	return first
}

// resolve fills each input's src: the output that feeds it once reroutes, muted nodes and groups are seen through.
func (g *graph) resolve() {
	for _, n := range g.nodes {
		for _, in := range n.in {
			if in.link != nil && in.avail {
				in.src = g.follow(in.link, 0)
			}
		}
	}
}

// follow returns the output o resolves to, nil when it leads nowhere and the input keeps its own value. A group boundary whose socket type differs from the value's converts it there, through a synthetic node.
func (g *graph) follow(o *output, depth int) *output {
	if o == nil || depth > 256 {
		return nil
	}
	n := o.node
	switch {
	case n.idname == "NodeReroute":
		if len(n.in) == 0 {
			return nil
		}
		return g.follow(n.in[0].link, depth+1)
	case n.idname == "NodeFrame":
		return nil
	case n.muted:
		in := mutedInput(n, o)
		if in == nil {
			if o.typ.data() {
				return g.constant(vec{}, o.typ, n.label)
			}
			return nil
		}
		if in.link == nil {
			if !o.typ.data() {
				return nil
			}
			return g.constant(convert(in.def, in.typ, o.typ), o.typ, n.label)
		}
		return g.boundary(g.follow(in.link, depth+1), in.typ, n.label)
	case n.idname == "ShaderNodeGroup":
		if n.inner == nil || n.inner.groupOut == nil {
			if o.typ.data() {
				return g.constant(vec{}, o.typ, n.label)
			}
			return nil
		}
		in := findInput(n.inner.groupOut, o.id)
		if in == nil {
			return nil
		}
		if in.link == nil {
			if !o.typ.data() {
				return nil
			}
			return g.constant(convert(in.def, in.typ, o.typ), o.typ, n.label)
		}
		return g.boundary(g.follow(in.link, depth+1), o.typ, n.label)
	case n.idname == "NodeGroupInput":
		gn := n.outer
		if gn == nil {
			return nil
		}
		in := findInput(gn, o.id)
		if in == nil {
			return nil
		}
		if in.link == nil || !in.avail {
			if !o.typ.data() {
				return nil
			}
			return g.constant(convert(in.def, in.typ, o.typ), o.typ, gn.label)
		}
		return g.boundary(g.follow(in.link, depth+1), in.typ, gn.label)
	}
	return o
}

// boundary converts the value of o to type at a group or muted node boundary, as Blender's group sockets do, returning o itself when no conversion is needed.
func (g *graph) boundary(o *output, typ sockType, label string) *output {
	if o == nil || o.typ == typ || !o.typ.data() || !typ.data() {
		return o
	}
	n := &node{idname: "convert", label: label, conv: true}
	n.in = []*input{{typ: o.typ, avail: true, link: o, src: o}}
	out := &output{node: n, typ: typ, avail: true}
	n.out = []*output{out}
	g.nodes = append(g.nodes, n)
	return out
}

func (g *graph) constant(v vec, typ sockType, label string) *output {
	n := &node{idname: "constant", label: label, konst: v}
	out := &output{node: n, typ: typ, avail: true, def: v}
	n.out = []*output{out}
	g.nodes = append(g.nodes, n)
	return out
}

func findInput(n *node, id string) *input {
	for _, in := range n.in {
		if in.id == id {
			return in
		}
	}
	return nil
}

// mutedInput returns the input a muted node passes to output o, as Blender's internal links pick it: of the available inputs, one of the output's own type first, then any value Cycles can convert, a linked one before an unlinked one of the same rank.
func mutedInput(n *node, o *output) *input {
	var best *input
	bestRank := 0
	for _, in := range n.in {
		if !in.avail {
			continue
		}
		rank := 0
		switch {
		case in.typ == o.typ:
			rank = 4
		case in.typ.data() && o.typ.data():
			rank = 2
		}
		if rank == 0 {
			continue
		}
		if in.link != nil {
			rank++
		}
		if rank > bestRank {
			best, bestRank = in, rank
		}
	}
	return best
}

// socket returns the input of n with the identifier or name, preferring an available one.
func (n *node) socket(names ...string) *input {
	for _, want := range names {
		var found *input
		for _, in := range n.in {
			if in.id == want || (found == nil && in.name == want) {
				if in.avail {
					return in
				}
				if found == nil {
					found = in
				}
			}
		}
		if found != nil {
			return found
		}
	}
	return nil
}

// outIndex returns the index of n's output with the identifier or name, -1 for none.
func (n *node) outIndex(names ...string) int {
	for _, want := range names {
		for i, o := range n.out {
			if o.id == want || o.name == want {
				return i
			}
		}
	}
	return -1
}

func (n *node) String() string {
	return fmt.Sprintf("%s (%s)", n.label, strings.TrimPrefix(n.idname, "ShaderNode"))
}
