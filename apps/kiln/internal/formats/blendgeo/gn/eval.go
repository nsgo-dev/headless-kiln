package gn

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The evaluator runs a tree from its Group Output node back, evaluating each node once when one of its outputs is first needed, so nodes no output depends on are never run. A group node runs its tree in a frame of its own, whose Group Input nodes read the group node's inputs in the frame around it; links carry values across group boundaries and reroutes, convert them to the type of the socket they end at, and a muted node passes on the input its internal link would.

// NodeFunc evaluates one node: it reads the inputs it needs through x and sets its outputs.
type NodeFunc func(x *Exec) error

// Def is how a node type is evaluated: Exec, and the inputs that read a field input when nothing is linked to them, such as a texture's Vector, which reads the position.
type Def struct {
	Exec     NodeFunc
	Implicit map[string]Implicit
}

// Registry maps a node idname to its Def.
type Registry map[string]Def

// Implicit is the field an unlinked input reads instead of its own value, numbered as a group interface socket stores it (default_input).
type Implicit int

// The implicit inputs, as files saved from Blender 5.2 number them.
const (
	ImplicitValue             Implicit = 0
	ImplicitIndex             Implicit = 1
	ImplicitIDOrIndex         Implicit = 2
	ImplicitNormal            Implicit = 3
	ImplicitPosition          Implicit = 4
	ImplicitInstanceTransform Implicit = 5
	ImplicitLeftHandle        Implicit = 6
	ImplicitRightHandle       Implicit = 7
)

// ImplicitFields gives the field each implicit input reads; a node package adds the ones it implements, such as the handles of curves.
var ImplicitFields = map[Implicit]func() *Field{
	ImplicitIndex:     func() *Field { return FromInput(TInt, IndexInput{}) },
	ImplicitIDOrIndex: func() *Field { return FromInput(TInt, IDInput{}) },
	ImplicitPosition:  func() *Field { return FromInput(TVector, NamedInput{Name: "position", Type: TVector}) },
	ImplicitNormal:    func() *Field { return FromInput(TVector, NormalInput{}) },
	ImplicitInstanceTransform: func() *Field {
		return FromInput(TMatrix, NamedInput{Name: "instance_transform", Type: TMatrix})
	},
}

// Env is what a tree is evaluated for: the node types it can run, the object the modifier is on and the scene time.
type Env struct {
	Nodes  Registry
	Object *blend.Object
	// Scene is the scene the modifier is evaluated in, which reads the data-blocks nodes name, such as materials; nil outside one.
	Scene *blend.Scene
	// Evaluate returns another object's mesh with its modifiers; nil, or a nil result, leaves the object's own mesh.
	Evaluate func(o *blend.Object) *blend.Mesh
	// Geometry returns all of another object's geometry with its modifiers, as blend.Modifier.Geometry does; nil, or a nil result, leaves the object's own (blend.Object.Geometry).
	Geometry func(o *blend.Object) *blend.Mesh
	// Frame is the scene frame, Time the scene time in seconds.
	Frame, Time float64
	// Open reads a file a node names by its path, // standing for the .blend's directory, as blend.Modifier.Open does; nil when files cannot be read.
	Open func(path string) ([]byte, error)
	// Warn reports what a node reads as Blender does but without its data, such as an image file that cannot be read, which samples as zero, as blend.Modifier.Warn does; nil reports nothing.
	Warn func(detail string)
	// Differs reports values a node may give other than Blender's.
	Differs func(detail string)
	// sim holds the simulation zones' states and the modifier's bakes across the frames a modifier is evaluated at.
	sim *simRun
	// cache holds what nodes load once per evaluation of a modifier, such as decoded images.
	cache map[any]any
}

// Cached returns the value stored under key for this evaluation of the modifier, making it with load the first time.
func (e *Env) Cached(key any, load func() any) any {
	if v, ok := e.cache[key]; ok {
		return v
	}
	if e.cache == nil {
		e.cache = map[any]any{}
	}
	v := load()
	e.cache[key] = v
	return v
}

// UnsupportedError is returned for a node kiln does not evaluate.
type UnsupportedError struct {
	Node *Node
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("the node %s is not evaluated", e.Node.Label())
}

// IsUnsupported reports whether err is or wraps an UnsupportedError.
func IsUnsupported(err error) bool {
	var u *UnsupportedError
	return errors.As(err, &u)
}

// frame is one evaluation of a tree: the top-level tree with the modifier's inputs, or a group's tree under one group node, or a closure's zone.
type frame struct {
	env    *Env
	tree   *Tree
	parent *frame
	// group is the group node of the parent frame this frame runs, nil for the top-level tree, whose inputs are given.
	group  *Node
	inputs map[string]Value
	done   map[*Node]map[*Socket]Value
	busy   map[*Node]bool
	groups map[*Node]*frame
	// zone is set for a call of a closure, whose parent is the frame that made the closure; call is the Evaluate Closure node that calls it in frame caller, whose inputs the zone's Closure Input node gives.
	zone   *Zone
	call   *Node
	caller *frame
	// args are the inputs of a call of the frame's closure by a node other than Evaluate Closure, by name.
	args map[string]Value
	// repeat is set for an iteration of a repeat zone, whose parent is the frame that runs the zone.
	repeat *repeatStep
	// sim is set for a run of a simulation zone, whose parent is the frame that runs the zone.
	sim *simStep
	// each is set for a run of a For Each Geometry Element zone, whose parent is the frame that runs the zone.
	each  *eachStep
	depth int
}

func newFrame(env *Env, t *Tree, parent *frame, group *Node) *frame {
	f := &frame{env: env, tree: t, parent: parent, group: group, done: map[*Node]map[*Socket]Value{}, busy: map[*Node]bool{}, groups: map[*Node]*frame{}}
	if parent != nil {
		f.depth = parent.depth + 1
	}
	return f
}

// Evaluate runs tree t with the given inputs, by interface identifier, and returns the values of its outputs by identifier; an input not given takes its interface default.
func Evaluate(env *Env, t *Tree, inputs map[string]Value) (map[string]Value, error) {
	f := newFrame(env, t, nil, nil)
	f.inputs = inputs
	out := map[string]Value{}
	for _, is := range t.Outputs {
		v, err := f.groupOutput(is)
		if err != nil {
			return nil, err
		}
		out[is.Identifier] = v
	}
	return out, nil
}

// groupOutput evaluates the tree's output is: what is linked to its Group Output node's socket, or the interface default.
func (f *frame) groupOutput(is *IfaceSocket) (Value, error) {
	if f.tree.Out != nil {
		if s := f.tree.Out.In(is.Identifier); s != nil {
			return f.input(s)
		}
	}
	return ifaceDefault(is), nil
}

func ifaceDefault(is *IfaceSocket) Value {
	switch {
	case is.Default != nil:
		return FieldValue(Single(is.Default))
	case is.Type.IsID():
		return Value{Type: is.Type, ID: is.ID}
	}
	return ZeroValue(is.Type)
}

// input returns the value input socket s receives: through its first active link, converted to its type; else the field its implicit input reads, or its own value.
func (f *frame) input(s *Socket) (Value, error) {
	if s.Available {
		for _, l := range s.Links {
			if l.Muted || !l.From.Available {
				continue
			}
			v, err := f.output(l.From)
			if err != nil {
				return Value{}, err
			}
			if c, ok := v.Convert(s.Type); ok {
				return c, nil
			}
			break
		}
	}
	return f.unlinked(s), nil
}

// multiInput returns the values a multi-input socket receives, one per active link, in order.
func (f *frame) multiInput(s *Socket) ([]Value, error) {
	var out []Value
	if !s.Available {
		return nil, nil
	}
	for _, l := range s.Links {
		if l.Muted || !l.From.Available {
			continue
		}
		v, err := f.output(l.From)
		if err != nil {
			return nil, err
		}
		if c, ok := v.Convert(s.Type); ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// unlinked is the value of input s when nothing is linked to it.
func (f *frame) unlinked(s *Socket) Value {
	n := s.Node
	if def, ok := f.env.Nodes[n.Idname]; ok {
		if imp, ok := def.Implicit[s.Identifier]; ok {
			if mk := ImplicitFields[imp]; mk != nil {
				return FieldValue(mk())
			}
		}
	}
	if n.Group != nil {
		for _, is := range n.Group.Inputs {
			if is.Identifier == s.Identifier && is.DefaultInput != 0 {
				if mk := ImplicitFields[Implicit(is.DefaultInput)]; mk != nil {
					return FieldValue(mk())
				}
			}
		}
	}
	switch {
	case s.Default != nil:
		return FieldValue(Single(s.Default))
	case s.Type.IsID():
		return Value{Type: s.Type, ID: s.ID}
	}
	return ZeroValue(s.Type)
}

// output returns the value of output socket s, running its node if it has not run.
func (f *frame) output(s *Socket) (Value, error) {
	if f.depth > maxDepth*4 {
		return Value{}, fmt.Errorf("node groups are nested deeper than %d", maxDepth)
	}
	n := s.Node
	if f.zone != nil && n != f.zone.In && !f.zone.inside[n] {
		return f.parent.output(s)
	}
	switch {
	case n.Idname == "NodeClosureInput":
		return f.closureInput(s)
	case n.Idname == "GeometryNodeRepeatInput":
		return f.repeatInput(s)
	case n.Idname == "GeometryNodeSimulationInput":
		return f.simulationInput(s)
	case n.Idname == "GeometryNodeForeachGeometryElementInput":
		return f.foreachInput(s)
	case n.Idname == "NodeReroute":
		if len(n.Inputs) == 0 {
			return ZeroValue(s.Type), nil
		}
		return f.input(n.Inputs[0])
	case n.Muted:
		in := mutedInput(n, s)
		if in == nil {
			return ZeroValue(s.Type), nil
		}
		v, err := f.input(in)
		if err != nil {
			return Value{}, err
		}
		if c, ok := v.Convert(s.Type); ok {
			return c, nil
		}
		return ZeroValue(s.Type), nil
	case n.Idname == "NodeGroupInput":
		return f.groupInput(s)
	case n.Idname == "GeometryNodeGroup":
		return f.groupNodeOutput(n, s)
	}
	outs, err := f.run(n)
	if err != nil {
		return Value{}, err
	}
	if v, ok := outs[s]; ok {
		return v, nil
	}
	return ZeroValue(s.Type), nil
}

// groupInput is the value of the tree's input with s's identifier: the modifier's for the top-level tree, else the group node's input in the frame around.
func (f *frame) groupInput(s *Socket) (Value, error) {
	if f.group == nil {
		if v, ok := f.inputs[s.Identifier]; ok {
			return v, nil
		}
		for _, is := range f.tree.Inputs {
			if is.Identifier == s.Identifier {
				return ifaceDefault(is), nil
			}
		}
		return ZeroValue(s.Type), nil
	}
	in := f.group.In(s.Identifier)
	if in == nil {
		return ZeroValue(s.Type), nil
	}
	v, err := f.parent.input(in)
	if err != nil {
		return Value{}, err
	}
	if c, ok := v.Convert(s.Type); ok {
		return c, nil
	}
	return ZeroValue(s.Type), nil
}

// groupNodeOutput evaluates output s of group node n: the matching input of the group's Group Output node in the group's frame.
func (f *frame) groupNodeOutput(n *Node, s *Socket) (Value, error) {
	if n.Group == nil {
		return ZeroValue(s.Type), nil
	}
	g := f.groups[n]
	if g == nil {
		g = newFrame(f.env, n.Group, f, n)
		f.groups[n] = g
	}
	for _, is := range n.Group.Outputs {
		if is.Identifier == s.Identifier {
			v, err := g.groupOutput(is)
			if err != nil {
				return Value{}, err
			}
			if c, ok := v.Convert(s.Type); ok {
				return c, nil
			}
			return ZeroValue(s.Type), nil
		}
	}
	return ZeroValue(s.Type), nil
}

// run runs node n once, returning its outputs.
func (f *frame) run(n *Node) (map[*Socket]Value, error) {
	if outs, ok := f.done[n]; ok {
		return outs, nil
	}
	if f.busy[n] {
		return nil, fmt.Errorf("the node %s is part of a cycle", n.Label())
	}
	def, ok := f.env.Nodes[n.Idname]
	if !ok || def.Exec == nil {
		return nil, &UnsupportedError{Node: n}
	}
	f.busy[n] = true
	x := &Exec{Node: n, Env: f.env, f: f, outs: map[*Socket]Value{}}
	err := def.Exec(x)
	delete(f.busy, n)
	if err != nil {
		var u *UnsupportedError
		if errors.As(err, &u) {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", n.Label(), err)
	}
	if x.grids != nil {
		if err := x.gridOutputs(); err != nil {
			return nil, fmt.Errorf("%s: %w", n.Label(), err)
		}
	} else if x.lists {
		if err := x.listOutputs(); err != nil {
			return nil, fmt.Errorf("%s: %w", n.Label(), err)
		}
	}
	f.done[n] = x.outs
	return x.outs, nil
}

// mutedInput returns the input a muted node passes to output o, as its internal link picks it: of the available inputs, the first of o's type, else the first whose type converts to it.
func mutedInput(n *Node, o *Socket) *Socket {
	for _, in := range n.Inputs {
		if in.Available && in.Type == o.Type {
			return in
		}
	}
	for _, in := range n.Inputs {
		if in.Available && CanConvert(in.Type, o.Type) {
			return in
		}
	}
	return nil
}

// Exec is one run of a node: its inputs are read through it, evaluated as they are asked for, and its outputs set on it.
type Exec struct {
	Node *Node
	Env  *Env
	f    *frame
	outs map[*Socket]Value
	// lists is set once a list is read as a field, making the node's field outputs lists of the longest one's length.
	lists bool
	listN int
	// grids are the grids read as fields, which make the node's field outputs grids.
	grids []gridRead
}

// In returns the value of the input with the identifier or name key, as its socket's type; a missing socket is an error.
func (x *Exec) In(key string) (Value, error) {
	s := x.Node.In(key)
	if s == nil {
		return Value{}, fmt.Errorf("it has no input %s", key)
	}
	return x.f.input(s)
}

// Ins returns the values of multi-input socket key, one per link.
func (x *Exec) Ins(key string) ([]Value, error) {
	s := x.Node.In(key)
	if s == nil {
		return nil, fmt.Errorf("it has no input %s", key)
	}
	return x.f.multiInput(s)
}

// Field returns input key as a field of type t.
func (x *Exec) Field(key string, t Type) (*Field, error) {
	v, err := x.In(key)
	if err != nil {
		return nil, err
	}
	if v.List != nil {
		v = FieldValue(x.listField(v.List))
	}
	if v.Field == nil && (v.Grid != nil || v.Type.Data()) {
		// A grid socket, which may hold no grid, is read voxel by voxel.
		f, err := x.gridField(key, v)
		if err != nil {
			return nil, err
		}
		v = FieldValue(f)
	}
	if v.Field == nil {
		return nil, fmt.Errorf("the input %s is a %s, not a %s", key, v.Type, t)
	}
	f, ok := Convert(v.Field, t)
	if !ok {
		return nil, fmt.Errorf("the input %s is a %s, which does not convert to a %s", key, v.Type, t)
	}
	return f, nil
}

// Fields returns inputs keys as fields of type t each.
func (x *Exec) Fields(t Type, keys ...string) ([]*Field, error) {
	out := make([]*Field, len(keys))
	for i, k := range keys {
		f, err := x.Field(k, t)
		if err != nil {
			return nil, err
		}
		out[i] = f
	}
	return out, nil
}

// Single returns input key as a single value of type t; a field that varies is an error, as Blender shows such a link as invalid.
func (x *Exec) Single(key string, t Type) (*Array, error) {
	f, err := x.Field(key, t)
	if err != nil {
		return nil, err
	}
	if !f.IsSingle() {
		return nil, fmt.Errorf("the input %s takes a single value but is given a field", key)
	}
	return f.single, nil
}

// Geometry returns input key's geometry set, an empty one when nothing is linked.
func (x *Exec) Geometry(key string) (*Geometry, error) {
	v, err := x.In(key)
	if err != nil {
		return nil, err
	}
	if v.Geometry == nil {
		return &Geometry{}, nil
	}
	return v.Geometry, nil
}

// Set sets output key, by identifier or name, to v converted to the socket's type.
func (x *Exec) Set(key string, v Value) {
	s := x.Node.Out(key)
	if s == nil {
		return
	}
	if c, ok := v.Convert(s.Type); ok {
		x.outs[s] = c
	}
}

// SetField sets output key to field f.
func (x *Exec) SetField(key string, f *Field) { x.Set(key, FieldValue(f)) }

// Linked reports whether input key has an active link.
func (x *Exec) Linked(key string) bool {
	s := x.Node.In(key)
	if s == nil || !s.Available {
		return false
	}
	for _, l := range s.Links {
		if !l.Muted && l.From.Available {
			return true
		}
	}
	return false
}

// Prop reads the node's own setting name, an integer field of the node such as custom1.
func (x *Exec) Prop(name string) int64 { return x.Node.V.Int(name) }

// Storage is the node's storage struct, which holds the settings of most nodes.
func (x *Exec) Storage() blend.Value { return x.Node.V.Get("storage") }
