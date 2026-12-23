package gn

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Tree is a geometry node tree as the file stores it: its nodes with their sockets and links, and its interface, the group's inputs and outputs.
type Tree struct {
	Name  string
	V     blend.Value
	Nodes []*Node
	// Inputs and Outputs are the interface sockets in order, panels flattened.
	Inputs, Outputs []*IfaceSocket
	// Out is the active Group Output node, nil when the tree has none.
	Out *Node
}

// IfaceSocket is one socket of a tree's interface.
type IfaceSocket struct {
	Identifier, Name, Idname string
	Type                     Type
	// Default is the socket's default value for a data type; ID the data-block an object, collection, image or material socket names.
	Default *Array
	ID      blend.Value
	// Domain is the domain a field output is stored on by the modifier; DefaultInput the implicit field an input takes when nothing is linked to it on a group node (0 for its value).
	Domain       Domain
	DefaultInput int
	// AttributeName is the attribute a modifier input reads by default.
	AttributeName string
	// V is the interface socket as stored, which holds a menu socket's items.
	V blend.Value
}

// Node is one node of a tree.
type Node struct {
	Idname, Name string
	V            blend.Value
	Tree         *Tree
	Inputs       []*Socket
	Outputs      []*Socket
	Muted        bool
	// Group is the tree a group node runs, nil for other nodes or a group node without one.
	Group *Tree
	// Zone is the closure zone of a Closure Input or Closure Output node, nil for other nodes and for a Closure Output node no input node is paired with.
	Zone *Zone
}

// Socket is one input or output socket of a node.
type Socket struct {
	Node                     *Node
	Identifier, Name, Idname string
	Type                     Type
	Input                    bool
	// Available is false for a socket the node's settings hide, which is neither evaluated nor linked.
	Available bool
	// Default is the value an unlinked data input holds, ID the data-block an unlinked ID input names.
	Default *Array
	ID      blend.Value
	// Links are the links into an input, in the order of a multi-input socket's entries.
	Links []*Link
	V     blend.Value
}

// Link is one link between an output and an input.
type Link struct {
	From, To *Socket
	Muted    bool
}

// Stored flags, as files saved from Blender show them.
const (
	nodeMuted       = 1 << 9
	nodeDoOutput    = 1 << 6
	sockUnavailable = 1 << 3
	linkMuted       = 1 << 4
	ifaceInput      = 1 << 0
	ifaceOutput     = 1 << 1
	ifaceItemSocket = 1
	ifaceItemPanel  = 0
)

// maxDepth bounds group nesting, so a group that contains itself through a broken file is not followed forever.
const maxDepth = 64

// ReadTree reads node tree nt with the groups it uses. Trees are read once each, by block, so a group used twice is shared.
func ReadTree(nt blend.Value) (*Tree, error) {
	r := &treeReader{trees: map[*blend.Block]*Tree{}}
	return r.read(nt, 0)
}

type treeReader struct {
	trees map[*blend.Block]*Tree
}

func (r *treeReader) read(nt blend.Value, depth int) (*Tree, error) {
	if t, ok := r.trees[nt.Block()]; ok {
		if t == nil {
			return nil, fmt.Errorf("the node group %s contains itself", nt.IDName())
		}
		return t, nil
	}
	if depth > maxDepth {
		return nil, fmt.Errorf("node groups are nested deeper than %d", maxDepth)
	}
	r.trees[nt.Block()] = nil
	t := &Tree{Name: nt.IDName(), V: nt}
	t.readInterface(nt)
	socks := map[*blend.Block]*Socket{}
	byB := map[*blend.Block]*Node{}
	for _, nv := range nt.List("nodes") {
		n := &Node{Idname: nv.String("idname"), Name: nv.String("name"), V: nv, Tree: t, Muted: nv.Int("flag")&nodeMuted != 0}
		for _, sv := range nv.List("inputs") {
			s := readSocket(sv, n, true)
			n.Inputs = append(n.Inputs, s)
			socks[sv.Block()] = s
		}
		for _, sv := range nv.List("outputs") {
			s := readSocket(sv, n, false)
			n.Outputs = append(n.Outputs, s)
			socks[sv.Block()] = s
		}
		byB[nv.Block()] = n
		t.Nodes = append(t.Nodes, n)
		switch n.Idname {
		case "NodeGroupOutput":
			if t.Out == nil || nv.Int("flag")&nodeDoOutput != 0 {
				t.Out = n
			}
		case "GeometryNodeGroup":
			if g := nv.Get("id"); g.Valid() {
				inner, err := r.read(g, depth+1)
				if err != nil {
					return nil, err
				}
				n.Group = inner
			}
		}
	}
	type indexed struct {
		l *Link
		i int64
	}
	multi := map[*Socket][]indexed{}
	for _, lv := range nt.List("links") {
		from, to := socks[lv.Deref("fromsock")], socks[lv.Deref("tosock")]
		if from == nil || to == nil || byB[lv.Deref("fromnode")] == nil {
			continue
		}
		l := &Link{From: from, To: to, Muted: lv.Int("flag")&linkMuted != 0}
		multi[to] = append(multi[to], indexed{l, lv.Int("multi_input_socket_index")})
	}
	for s, ls := range multi {
		// A multi-input socket lists its links by their index, the last linked first as Blender draws them top to bottom.
		for i := 1; i < len(ls); i++ {
			for j := i; j > 0 && ls[j].i > ls[j-1].i; j-- {
				ls[j], ls[j-1] = ls[j-1], ls[j]
			}
		}
		for _, x := range ls {
			s.Links = append(s.Links, x.l)
		}
	}
	t.readZones()
	r.trees[nt.Block()] = t
	return t, nil
}

// zoneOutputs maps the input node of each kind of zone to its output node.
var zoneOutputs = map[string]string{"NodeClosureInput": "NodeClosureOutput", "GeometryNodeRepeatInput": "GeometryNodeRepeatOutput", "GeometryNodeSimulationInput": "GeometryNodeSimulationOutput", "GeometryNodeForeachGeometryElementInput": "GeometryNodeForeachGeometryElementOutput"}

// readZones pairs each Closure Input, Repeat Input, Simulation Input and For Each Geometry Element Input node with the output node of its kind its storage names by identifier and finds the nodes inside each zone.
func (t *Tree) readZones() {
	byID := map[int64]*Node{}
	var ins []*Node
	for _, n := range t.Nodes {
		switch n.Idname {
		case "NodeClosureOutput", "GeometryNodeRepeatOutput", "GeometryNodeSimulationOutput", "GeometryNodeForeachGeometryElementOutput":
			byID[n.V.Int("identifier")] = n
		case "NodeClosureInput", "GeometryNodeRepeatInput", "GeometryNodeSimulationInput", "GeometryNodeForeachGeometryElementInput":
			ins = append(ins, n)
		}
	}
	if len(ins) == 0 {
		return
	}
	// next lists the nodes each node's outputs are linked to.
	next := map[*Node][]*Node{}
	for _, n := range t.Nodes {
		for _, s := range n.Inputs {
			for _, l := range s.Links {
				next[l.From.Node] = append(next[l.From.Node], n)
			}
		}
	}
	for _, in := range ins {
		out := byID[in.V.Get("storage").Int("output_node_id")]
		if out == nil || out.Zone != nil || out.Idname != zoneOutputs[in.Idname] {
			continue
		}
		z := &Zone{In: in, Out: out, inside: map[*Node]bool{}}
		for _, s := range ItemSockets(in.Outputs) {
			z.Inputs = append(z.Inputs, ZoneItem{Name: s.Name, Type: s.Type})
		}
		for _, s := range ItemSockets(out.Inputs) {
			z.Outputs = append(z.Outputs, ZoneItem{Name: s.Name, Type: s.Type})
		}
		todo := []*Node{in}
		for len(todo) > 0 {
			n := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, m := range next[n] {
				if m != out && m != in && !z.inside[m] {
					z.inside[m] = true
					todo = append(todo, m)
				}
			}
		}
		in.Zone, out.Zone = z, z
	}
}

// ItemSockets returns the item sockets of a node with a variable list of them, such as a bundle's or a closure's, without the empty sockets that add one, such as the For Each Geometry Element Output node's one per panel.
func ItemSockets(ss []*Socket) []*Socket {
	out := make([]*Socket, 0, len(ss))
	for _, s := range ss {
		if !strings.HasPrefix(s.Identifier, "__extend__") {
			out = append(out, s)
		}
	}
	return out
}

func readSocket(sv blend.Value, n *Node, input bool) *Socket {
	s := &Socket{Node: n, Identifier: sv.String("identifier"), Name: sv.String("name"), Idname: sv.String("idname"), Input: input, V: sv}
	s.Available = sv.Int("flag")&sockUnavailable == 0
	s.Type = socketType(Type(sv.Int("type")), s.Idname)
	s.Default, s.ID = readDefault(sv.Get("default_value"), s.Type)
	return s
}

// socketType returns the type of a socket stored as type t with idname, the idname deciding when they disagree or the type is unknown.
func socketType(t Type, idname string) Type {
	if it := typeOfIdname(idname); it != TNone {
		return it
	}
	if _, ok := typeNames[t]; ok {
		return t
	}
	return TNone
}

// readDefault reads a socket's stored default value of type t: data into an Array, a data-block into a Value.
func readDefault(dv blend.Value, t Type) (*Array, blend.Value) {
	if t.IsID() {
		if dv.Valid() {
			return nil, dv.Get("value")
		}
		return nil, blend.Value{}
	}
	if !t.Data() {
		return nil, blend.Value{}
	}
	if !dv.Valid() {
		return Zero(t), blend.Value{}
	}
	f := dv.Floats("value")
	at := func(i int) float32 {
		if i < len(f) {
			return float32(f[i])
		}
		return 0
	}
	switch t {
	case TFloat:
		return FloatValue(at(0)), blend.Value{}
	case TInt:
		return IntValue(int32(dv.Int("value"))), blend.Value{}
	case TBool:
		return BoolValue(dv.Int("value") != 0), blend.Value{}
	case TMenu:
		return MenuValue(int32(dv.Int("value"))), blend.Value{}
	case TVector:
		return VecValue(Vec3{X: at(0), Y: at(1), Z: at(2)}), blend.Value{}
	case TColor:
		return ColorValue(Col{R: at(0), G: at(1), B: at(2), A: at(3)}), blend.Value{}
	case TIntVector:
		return IVecValue(IVec3{int32(at(0)), int32(at(1)), int32(at(2))}), blend.Value{}
	case TRotation:
		e := dv.Floats("value_euler")
		if len(e) < 3 {
			return Zero(t), blend.Value{}
		}
		return QuatValue(EulerToQuat(Vec3{X: float32(e[0]), Y: float32(e[1]), Z: float32(e[2])})), blend.Value{}
	case TString:
		return StringValue(dv.String("value")), blend.Value{}
	}
	return Zero(t), blend.Value{}
}

// readInterface reads the tree's interface sockets, panels flattened in order.
func (t *Tree) readInterface(nt blend.Value) {
	root := nt.Sub("tree_interface").Sub("root_panel")
	var walk func(p blend.Value, depth int)
	walk = func(p blend.Value, depth int) {
		if depth > maxDepth {
			return
		}
		for _, it := range p.Array("items_array", "items_num") {
			switch it.Int("item_type") {
			case ifaceItemPanel:
				walk(it.As("bNodeTreeInterfacePanel"), depth+1)
				continue
			case ifaceItemSocket:
			default:
				continue
			}
			s := it.As("bNodeTreeInterfaceSocket")
			is := &IfaceSocket{Identifier: s.CString("identifier"), Name: s.CString("name"), Idname: s.CString("socket_type"), V: s}
			is.Type = typeOfIdname(is.Idname)
			is.Default, is.ID = readDefault(s.Get("socket_data"), is.Type)
			is.Domain = Domain(s.Int("attribute_domain"))
			is.DefaultInput = int(s.Int("default_input"))
			is.AttributeName = s.CString("default_attribute_name")
			flag := s.Int("flag")
			if flag&ifaceInput != 0 {
				t.Inputs = append(t.Inputs, is)
			}
			if flag&ifaceOutput != 0 {
				t.Outputs = append(t.Outputs, is)
			}
		}
	}
	walk(root, 0)
}

// In returns the node's input with the identifier, or failing that the first with the name, nil for none; an available socket is preferred, as nodes keep sockets of the same name for each data type they take.
func (n *Node) In(key string) *Socket { return find(n.Inputs, key) }

// Out is In for outputs.
func (n *Node) Out(key string) *Socket { return find(n.Outputs, key) }

func find(ss []*Socket, key string) *Socket {
	for _, s := range ss {
		if s.Identifier == key {
			return s
		}
	}
	var found *Socket
	for _, s := range ss {
		if s.Name == key {
			if s.Available {
				return s
			}
			if found == nil {
				found = s
			}
		}
	}
	return found
}

// Label names the node in reports.
func (n *Node) Label() string {
	return fmt.Sprintf("%s (%s) in %s", n.Name, strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(n.Idname, "GeometryNode"), "FunctionNode"), "ShaderNode"), n.Tree.Name)
}

// EulerToQuat returns the rotation of XYZ Euler angles e, in radians.
func EulerToQuat(e Vec3) Quat {
	ti, tj, th := float64(e.X)*0.5, float64(e.Y)*0.5, float64(e.Z)*0.5
	ci, cj, ch := math.Cos(ti), math.Cos(tj), math.Cos(th)
	si, sj, sh := math.Sin(ti), math.Sin(tj), math.Sin(th)
	cc, cs, sc, ss := ci*ch, ci*sh, si*ch, si*sh
	return Quat{float32(cj*cc + sj*ss), float32(cj*sc - sj*cs), float32(cj*ss + sj*cc), float32(cj*cs - sj*sc)}
}
