package blendshader

import (
	"fmt"
	"slices"
)

// The flattened graph compiles into a program: one step per node reachable from the material output's Surface, in dependency order, each reading and writing registers. Steps whose inputs do not vary over the surface run once at compile time, so constant parts of a graph fold into values; the rest run once per texel.

// srcKind says where an operand's value comes from.
type srcKind uint8

const (
	srcConst srcKind = iota
	srcReg
	// The point's world shading normal, render UV map, generated coordinate, world position and render UV map tangent: what an unlinked input with one of Cycles' LINK_* flags reads.
	srcNormal
	srcUV
	srcGenerated
	srcPosition
)

// operand reads one data input: a register converted from its output's type to the input's, a constant, or a property of the point.
type operand struct {
	kind     srcKind
	reg      int32
	from, to sockType
	k        vec
}

// cop reads one shader input: a closure register, or nothing (-1).
type cop struct {
	reg int32
	// emit is set for a value linked into a shader input, which Cycles turns into an emission of that colour.
	emit bool
	val  operand
}

type step struct {
	node  *node
	vary  bool
	reads []int32
	run   func(e *ectx)
}

type program struct {
	steps []step
	// vals and clos are the registers' values after the constant steps ran; vary marks the value registers a varying step writes.
	vals []vec
	clos []closure
	vary []bool
	// cvary marks the closure registers a varying step writes.
	cvary []bool
	// surface and volume are the closure registers of the output's Surface and Volume, -1 for none; displace is the value register of the displacement the output's Displacement reads, -1 for none.
	surface, volume, displace int32
	// occlusion is the value register of the occlusion, -1 for none, and shaded the number of images the program sampled before it.
	occlusion int32
	shaded    int
	// bump is set when the displacement is turned into a bump of the shading normal, which the step bumpStep runs, before every step that shades the surface.
	bump     *bumpEval
	bumpStep int
	needs    needs
	// uvNames are the UV maps the program reads by slot, the render map ("") first; colorNames the colour attributes, "" for the render one. needUV and needColor mark the slots a node reads for itself rather than through an Attribute node, whose attrs say which slot pair each reads; tangentMaps marks the UV maps tangents are needed for.
	uvNames     []string
	colorNames  []string
	needUV      map[int]bool
	needColor   map[int]bool
	attrs       []attrSlots
	tangentMaps map[int]bool
	// images are the images the program samples.
	images []*texture
	// normals and coatNormals are what feeds the normal inputs of the BSDFs and of their coats, for perturbed.
	normals, coatNormals []operand
	// matIndex is the material's pass index, which the Object Info node reads.
	matIndex float32
}

// attrSlots are the colour and UV slots an Attribute node reads its name from.
type attrSlots struct {
	name    string
	col, uv int
}

// needs is what the program reads of the surface beyond the render UV map: the mesh's geometry or other attributes, tangents, images.
type needs struct {
	mesh    bool
	tangent bool
	// normalMap is set for a Normal Map node, which reads the mesh's normals and tangents for the normal it gives but not for a map passed through as it is (Shader.NeedsMesh).
	normalMap bool
	images    bool
	// pointiness, islands and rays mark the mesh attributes and ray tracing the geometry nodes need.
	pointiness, islands, rays bool
}

// perturbed reports whether any of the normals ns, of the program once folded, is other than zero, which stands for the point's own.
func (p *program) perturbed(ns []operand) bool {
	return slices.ContainsFunc(ns, func(o operand) bool { return p.vary[o.reg] || !isZero(p.vals[o.reg]) })
}

// ectx is one evaluation's registers and the point they are evaluated at.
type ectx struct {
	vals []vec
	clos []closure
	p    *point
	// scratch holds the register sets bump nodes evaluate their height at shifted points with, by bump.
	scratch map[*bumpEval][]vec
}

func (e *ectx) v(o operand) vec {
	var v vec
	switch o.kind {
	case srcConst:
		return o.k
	case srcReg:
		v = e.vals[o.reg]
	case srcNormal:
		v = e.p.N
	case srcUV:
		if len(e.p.uv) > 0 {
			v = e.p.uv[0]
		}
	case srcGenerated:
		v = e.p.gen
	case srcPosition:
		v = e.p.P
	}
	return convert(v, o.from, o.to)
}

func (e *ectx) f(o operand) float32 { return e.v(o).X }

func (e *ectx) c(o cop) closure {
	if o.emit {
		var c closure
		c.emit = e.v(o.val)
		return c
	}
	if o.reg < 0 {
		return closure{}
	}
	return e.clos[o.reg]
}

type compiler struct {
	g      *graph
	p      *program
	reg    map[*output]int32
	creg   map[*output]int32
	done   map[*node]bool
	busy   map[*node]bool
	warned map[string]bool
	warn   func(kind, format string, args ...any)
	// wrote is the step that writes each value register, for the bump node's height evaluation.
	wrote    map[int32]int
	opts     Options
	textures map[*node]*texture
	// users holds, for each node the material output reaches, the names and identifiers of its outputs that a reached node reads.
	users map[*node]map[string]bool
	// moves is set when the displacement, compiled before the surface, moves the mesh's vertices.
	moves bool
	// nodeVaries holds, for each node compiled by its kind, whether what it gives varies over the surface.
	nodeVaries map[*node]bool
	// unmapped and loaded are compileFor's.
	unmapped map[*node]bool
	loaded   []*texture
}

// nc is the compile context of one node: its inputs as operands, its outputs as registers, and the step it adds.
type nc struct {
	c     *compiler
	n     *node
	reads []int32
	vary  bool
}

// compileFor says which of the output's inputs compile evaluates: the Displacement when a material is displaced, and as a bump of the normal when it bumps.
type compileFor struct {
	displace, bump bool
	// moves is set when the material's displacement method moves the vertices, which a displacement then does.
	moves bool
	// unmapped are Mapping nodes that pass their vector on as it is (Shader.tiled), and loaded images an earlier compile read.
	unmapped map[*node]bool
	loaded   []*texture
}

func compile(g *graph, opts Options, warn func(kind, format string, args ...any), cf compileFor) *compiler {
	c := &compiler{g: g, p: &program{surface: -1, volume: -1, displace: -1, occlusion: -1, bumpStep: -1, uvNames: []string{""}, needUV: map[int]bool{}, needColor: map[int]bool{}, tangentMaps: map[int]bool{}}, reg: map[*output]int32{}, creg: map[*output]int32{}, wrote: map[int32]int{}, done: map[*node]bool{}, busy: map[*node]bool{}, warned: map[string]bool{}, warn: warn, opts: opts, textures: map[*node]*texture{}, nodeVaries: map[*node]bool{}, unmapped: cf.unmapped, loaded: cf.loaded}
	c.findUsers(cf.displace)
	if g.output != nil {
		x := &nc{c: c, n: g.output}
		if cf.displace {
			if in := g.output.socket("Displacement"); in != nil && in.src != nil && in.src.typ.data() {
				o := x.in(in)
				o.to = sockVector
				r := x.outReg(-1)
				x.run(func(e *ectx) { e.vals[r] = e.v(o) })
				c.p.vary[r], c.wrote[r] = x.vary, len(c.p.steps)-1
				c.p.displace = r
				c.moves = cf.moves
				if cf.bump {
					c.bumpFromDisplacement()
				}
			}
		}
		c.p.surface = x.shaderInput("Surface")
		c.p.volume = x.shaderInput("Volume")
	}
	c.p.shaded = len(c.p.images)
	if g.occlusion != nil {
		c.p.occlusion = c.occlusion(g.occlusion)
	}
	c.fold()
	return c
}

// shaderInput compiles the output's shader input of the name and returns its closure register, -1 for none.
func (x *nc) shaderInput(name string) int32 {
	in := x.n.socket(name)
	if in == nil {
		return -1
	}
	o := x.closure(in)
	if !o.emit {
		return o.reg
	}
	// A value linked straight into the output becomes an emission, as for any shader input.
	r := x.cout()
	val := o.val
	x.run(func(e *ectx) { e.clos[r] = closure{emit: e.v(val)} })
	x.c.p.cvary[r] = x.vary
	return r
}

// fold runs the steps that do not vary once, so their registers hold their constant values, and drops them from the program.
func (c *compiler) fold() {
	p := c.p
	e := &ectx{vals: p.vals, clos: p.clos, p: &point{}, scratch: map[*bumpEval][]vec{}}
	var kept []step
	for i, s := range p.steps {
		if i == p.bumpStep {
			p.bumpStep = len(kept)
		}
		if s.vary {
			kept = append(kept, s)
			continue
		}
		s.run(e)
	}
	p.steps = kept
}

func (c *compiler) once(kind, key, format string, args ...any) {
	if c.warned[key] {
		return
	}
	c.warned[key] = true
	c.warn(kind, format, args...)
}

// cyclesDrops are the node kinds Cycles does not compile, with why: their links are dropped and what they feed keeps its own value.
var cyclesDrops = map[string]string{
	"ShaderNodeSqueeze": "Cycles leaves the legacy Squeeze node out",
}

// unbaked are the node kinds a material's maps cannot hold, with why; each such node is reported by its name.
var unbaked = map[string]struct{ kind, why string }{
	"ShaderNodeCameraData": {"Camera Data", "it reads the view, which glTF's maps cannot follow"},
	"ShaderNodeRaycast":    {"Raycast", "it traces rays through the scene, which glTF's maps cannot follow"},
	"ShaderNodeScript":     {"Script", "kiln runs no Open Shading Language scripts"},
}

// node compiles n, once, by its idname.
func (c *compiler) node(n *node) {
	if c.done[n] {
		return
	}
	if c.busy[n] {
		c.once("shader_node", "cycle:"+n.label, "the node %s feeds itself through a loop; the inputs it feeds keep their own values", n)
		return
	}
	c.busy[n] = true
	defer func() { c.busy[n] = false; c.done[n] = true }()
	x := &nc{c: c, n: n}
	switch {
	case n.idname == "constant":
		o := n.out[0]
		r := x.outReg(0)
		k := o.def
		x.run(func(e *ectx) { e.vals[r] = k })
		return
	case n.conv:
		in := x.in(n.in[0])
		in.to = n.out[0].typ
		r := x.outReg(0)
		x.run(func(e *ectx) { e.vals[r] = e.v(in) })
		return
	}
	if f := nodeKinds[n.idname]; f != nil {
		f(x)
		c.nodeVaries[n] = x.vary
		return
	}
	if why, ok := cyclesDrops[n.idname]; ok {
		c.once("shader_node", "kind:"+n.idname, "%s; the inputs it feeds keep their own values, as in Cycles", why)
		return
	}
	if u, ok := unbaked[n.idname]; ok {
		c.once("shader_node", "node:"+n.label, "the %s node %s is not evaluated: %s; the inputs it feeds keep their own values", u.kind, n.label, u.why)
		return
	}
	c.once("shader_node", "kind:"+n.idname, "the %s node is not evaluated; the inputs it feeds keep their own values", trimKind(n.idname))
}

// findUsers walks the nodes the output reaches through its Surface and Volume, and its Displacement when displace is set, as Cycles keeps only those, and records which of their outputs are read.
func (c *compiler) findUsers(displace bool) {
	c.users = map[*node]map[string]bool{}
	seen := map[*node]bool{}
	var walk func(n *node)
	walk = func(n *node) {
		if n == nil || seen[n] {
			return
		}
		seen[n] = true
		for _, in := range n.in {
			if in.src == nil || !in.avail || (n == c.g.output && in.name != "Surface" && in.name != "Volume" && (in.name != "Displacement" || !displace)) {
				continue
			}
			o := in.src
			u := c.users[o.node]
			if u == nil {
				u = map[string]bool{}
				c.users[o.node] = u
			}
			u[o.name], u[o.id] = true, true
			walk(o.node)
		}
	}
	walk(c.g.output)
}

// used returns the names and identifiers of n's outputs that a node the material output reaches reads.
func (c *compiler) used(n *node) map[string]bool { return c.users[n] }

// in returns the operand of input in, compiling what feeds it.
func (x *nc) in(in *input) operand {
	if in == nil {
		return operand{}
	}
	o := in.src
	if o == nil || !o.typ.data() {
		return operand{kind: srcConst, k: in.def, from: in.typ, to: in.typ}
	}
	x.c.node(o.node)
	r, ok := x.c.reg[o]
	if !ok {
		// As Cycles drops the links of nodes it cannot compile, the input keeps its own value; a node kiln does not know at all was reported once already.
		if _, known := nodeKinds[o.node.idname]; known {
			x.c.once("shader_node", "out:"+o.node.label+o.id, "the %s output of %s is not evaluated; the inputs it feeds keep their own values", o.name, o.node)
		}
		return operand{kind: srcConst, k: in.def, from: in.typ, to: in.typ}
	}
	x.reads = append(x.reads, r)
	if x.c.p.vary[r] {
		x.vary = true
	}
	return operand{kind: srcReg, reg: r, from: o.typ, to: in.typ}
}

// varies reports whether operand o varies over the surface.
func (c *compiler) varies(o operand) bool {
	switch o.kind {
	case srcConst:
		return false
	case srcReg:
		return c.p.vary[o.reg]
	}
	return true
}

// get returns the operand of the input with the identifier or name; a missing input reads as zero of type float.
func (x *nc) get(names ...string) operand {
	in := x.n.socket(names...)
	if in == nil {
		return operand{kind: srcConst, from: sockFloat, to: sockFloat}
	}
	return x.in(in)
}

// input returns the node's input i, or nil, as one nothing feeds, when a damaged file's node has fewer, which it reports.
func (x *nc) input(i int) *input {
	if i < len(x.n.in) {
		return x.n.in[i]
	}
	x.c.once("shader_node", "inputs:"+x.n.label, "%s has %d inputs, fewer than its kind; the others are read as 0", x.n, len(x.n.in))
	return nil
}

// linked reports whether the named input is fed by a value.
func (x *nc) linked(names ...string) bool {
	in := x.n.socket(names...)
	return in != nil && in.src != nil && in.src.typ.data()
}

// point returns the operand of the named input, or, when nothing feeds it, the point property Cycles' unlinked socket reads.
func (x *nc) point(kind srcKind, names ...string) operand {
	if x.linked(names...) {
		return x.get(names...)
	}
	x.varies()
	if kind != srcUV {
		x.c.p.needs.mesh = true
	} else {
		x.c.p.needUV[0] = true
	}
	return operand{kind: kind, from: sockVector, to: sockVector}
}

// bsdfNormal returns the operand of a BSDF's normal input: what feeds it, or for an unlinked one zero, which a closure takes as the point's own shading normal when its lobes are resolved, so the BSDF neither varies nor reads the mesh for it.
func (x *nc) bsdfNormal(names ...string) operand { return x.lobeNormal(&x.c.p.normals, names...) }

// coatNormal is bsdfNormal for the normal input of a BSDF's coat.
func (x *nc) coatNormal(names ...string) operand { return x.lobeNormal(&x.c.p.coatNormals, names...) }

func (x *nc) lobeNormal(fed *[]operand, names ...string) operand {
	if !x.linked(names...) {
		return operand{kind: srcConst, from: sockVector, to: sockVector}
	}
	o := x.get(names...)
	if o.kind == srcReg {
		*fed = append(*fed, o)
	}
	return o
}

// closure returns the closure operand of shader input in.
func (x *nc) closure(in *input) cop {
	if in == nil || in.src == nil {
		return cop{reg: -1}
	}
	o := in.src
	if o.typ.data() {
		// Cycles feeds a value linked into a shader input to an emission of that colour.
		op := x.in(in)
		op.to = sockColor
		return cop{emit: true, val: op}
	}
	x.c.node(o.node)
	r, ok := x.c.creg[o]
	if !ok {
		return cop{reg: -1}
	}
	if x.c.p.cvary[r] {
		x.vary = true
	}
	return cop{reg: r}
}

func (x *nc) shader(names ...string) cop { return x.closure(x.n.socket(names...)) }

// varies marks the node's step as reading the point.
func (x *nc) varies() { x.vary = true }

// outReg allocates the value register of output i.
func (x *nc) outReg(i int) int32 {
	r := int32(len(x.c.p.vals))
	x.c.p.vals = append(x.c.p.vals, vec{})
	x.c.p.vary = append(x.c.p.vary, false)
	if i >= 0 && i < len(x.n.out) {
		x.c.reg[x.n.out[i]] = r
	}
	return r
}

// out allocates the register of the output with the identifier or name.
func (x *nc) out(names ...string) int32 { return x.outReg(x.n.outIndex(names...)) }

// cout allocates the closure register of the node's shader output.
func (x *nc) cout() int32 {
	r := int32(len(x.c.p.clos))
	x.c.p.clos = append(x.c.p.clos, closure{})
	x.c.p.cvary = append(x.c.p.cvary, false)
	for _, o := range x.n.out {
		if o.typ == sockShader {
			x.c.creg[o] = r
			break
		}
	}
	return r
}

// run adds the node's step: every register allocated since the node began compiling is written by it.
func (x *nc) run(f func(e *ectx)) {
	p := x.c.p
	for o, r := range x.c.reg {
		if o.node == x.n {
			p.vary[r] = x.vary
			x.c.wrote[r] = len(p.steps)
		}
	}
	for o, r := range x.c.creg {
		if o.node == x.n {
			p.cvary[r] = x.vary
		}
	}
	p.steps = append(p.steps, step{node: x.n, vary: x.vary, reads: x.reads, run: f})
}

// approx reports, once per node kind and reason, a node kiln evaluates differently from Cycles.
func (x *nc) approx(key, format string, args ...any) {
	x.c.once("shader_node", "approx:"+x.n.idname+key, "%s: "+format, append([]any{trimKind(x.n.idname)}, args...)...)
}

func trimKind(idname string) string {
	for _, p := range []string{"ShaderNode", "Node"} {
		if len(idname) > len(p) && idname[:len(p)] == p {
			return idname[len(p):]
		}
	}
	return idname
}

// nodeKinds compiles each node kind the evaluator reads, by idname.
var nodeKinds = map[string]func(x *nc){}

func register(f func(x *nc), idnames ...string) {
	for _, id := range idnames {
		if nodeKinds[id] != nil {
			panic(fmt.Sprintf("blendshader: %s registered twice", id))
		}
		nodeKinds[id] = f
	}
}
