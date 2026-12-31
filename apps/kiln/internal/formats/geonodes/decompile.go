package geonodes

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Helpers that build the YAML a graph is written as.

func mapping() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }
func flow() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
}
func list(items ...*yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle, Content: items}
}
func word(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }
func boolNode(v bool) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v)}
}
func intNode(v int64) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(v, 10)}
}
func put(m *yaml.Node, key string, v *yaml.Node) { m.Content = append(m.Content, word(key), v) }

// floatNode writes v with as many digits as tell it from its neighbours.
func floatNode(v float32) *yaml.Node {
	switch {
	case math.IsNaN(float64(v)):
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: ".nan"}
	case math.IsInf(float64(v), 1):
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: ".inf"}
	case math.IsInf(float64(v), -1):
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: "-.inf"}
	case v == 0 && math.Signbit(float64(v)):
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: "-0.0"}
	case v == float32(math.Trunc(float64(v))) && math.Abs(float64(v)) < 1e7:
		return intNode(int64(v))
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: strconv.FormatFloat(float64(v), 'g', -1, 32)}
}

func floats(v []float32) *yaml.Node {
	l := list()
	for _, x := range v {
		l.Content = append(l.Content, floatNode(x))
	}
	return l
}

// writer writes the graph of a .blend file as YAML.
type writer struct {
	groups      *yaml.Node
	groupNames  map[*gn.Tree]string
	taken       map[string]bool
	data        map[gn.Type]*yaml.Node
	dataNames   map[*blend.Block]string
	notes       []string
	nodes       map[*gn.Tree]*names
	collections []blend.Value
}

// names are the names a tree's inputs, outputs and nodes are written by.
type names struct {
	node   map[*gn.Node]string
	in     map[string]string
	out    map[string]string
	labels map[*gn.Socket]string
	// itemed are the nodes whose items labels has.
	itemed map[*gn.Node]bool
}

func (w *writer) note(format string, args ...any) {
	if s := fmt.Sprintf(format, args...); !slices.Contains(w.notes, s) {
		w.notes = append(w.notes, s)
	}
}

// Decompile writes the node group of Geometry Nodes modifier md, with the inputs the modifier sets as their defaults, as a graph file. notes say what the file needs or leaves out.
func Decompile(md blend.Modifier) (data []byte, notes []string, err error) {
	group := md.Value.Get("node_group")
	if !group.Valid() {
		return nil, nil, fmt.Errorf("the modifier %s has no node group", md.Name)
	}
	t, err := gn.ReadTree(group)
	if err != nil {
		return nil, nil, err
	}
	if t.Out == nil {
		return nil, nil, gn.ErrNoGeometry
	}
	w := &writer{groups: mapping(), groupNames: map[*gn.Tree]string{}, taken: map[string]bool{}, dataNames: map[*blend.Block]string{}, nodes: map[*gn.Tree]*names{}, data: map[gn.Type]*yaml.Node{gn.TObject: mapping(), gn.TMaterial: mapping(), gn.TImage: mapping(), gn.TCollection: mapping()}}
	root := mapping()
	if err := w.tree(root, t, &md); err != nil {
		return nil, nil, err
	}
	// The objects of a collection are written after the collections that hold them are known.
	for len(w.collections) > 0 {
		c := w.collections[0]
		w.collections = w.collections[1:]
		l := list()
		for _, co := range c.List("gobject") {
			if ob := co.Get("ob"); ob.Valid() {
				l.Content = append(l.Content, word(w.id(gn.TObject, ob)))
			}
		}
		for _, cc := range c.List("children") {
			if in := cc.Get("collection"); in.Valid() {
				l.Content = append(l.Content, word(w.id(gn.TCollection, in)))
			}
		}
		if off := c.Floats("instance_offset", "dupli_ofs"); len(off) == 3 && (off[0] != 0 || off[1] != 0 || off[2] != 0) {
			members := l
			l = flow()
			put(l, "objects", members)
			put(l, "offset", floats([]float32{float32(off[0]), float32(off[1]), float32(off[2])}))
		}
		put(w.data[gn.TCollection], w.dataNames[c.Block()], l)
	}
	if len(w.groups.Content) > 0 {
		put(root, "groups", w.groups)
	}
	for _, d := range []struct {
		key string
		typ gn.Type
	}{{"materials", gn.TMaterial}, {"objects", gn.TObject}, {"collections", gn.TCollection}, {"images", gn.TImage}} {
		if m := w.data[d.typ]; len(m.Content) > 0 {
			put(root, d.key, m)
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), w.notes, nil
}

// unique returns name, numbered when it is taken.
func unique(taken map[string]bool, name string) string {
	out := name
	for i := 2; taken[out]; i++ {
		out = fmt.Sprintf("%s_%d", name, i)
	}
	taken[out] = true
	return out
}

// upstream lists the nodes the output of t depends on, each after those it reads.
func upstream(t *gn.Tree) []*gn.Node {
	var out []*gn.Node
	seen := map[*gn.Node]bool{t.Out: true}
	var walk func(n *gn.Node)
	walk = func(n *gn.Node) {
		if n.Zone != nil && n == n.Zone.Out && !seen[n.Zone.In] {
			seen[n.Zone.In] = true
			walk(n.Zone.In)
		}
		for _, s := range n.Inputs {
			for _, l := range s.Links {
				if m := l.From.Node; linked(l) && !seen[m] {
					seen[m] = true
					walk(m)
				}
			}
		}
		if n.Idname != "NodeGroupInput" && n != t.Out {
			out = append(out, n)
		}
		if n.Zone != nil && n == n.Zone.In && !seen[n.Zone.Out] {
			seen[n.Zone.Out] = true
			walk(n.Zone.Out)
		}
	}
	walk(t.Out)
	return out
}

// linked reports whether l carries a value: one between types that do not convert is there to see in Blender, and its input reads its own value.
func linked(l *gn.Link) bool {
	return !l.Muted && l.From.Available && l.To.Available && gn.CanConvert(l.From.Type, l.To.Type)
}

// dropped notes a link that is left out because its types do not convert.
func (w *writer) dropped(l *gn.Link) {
	if !l.Muted && l.From.Available && l.To.Available && !linked(l) {
		w.note("the link from %s to %s of %s is left out: a %s does not turn into a %s, and Blender ignores it too", l.From.Node.Name, l.To.Name, l.To.Node.Name, kindName(l.From.Type), kindName(l.To.Type))
	}
}

func (w *writer) namesOf(t *gn.Tree) *names {
	if n := w.nodes[t]; n != nil {
		return n
	}
	n := &names{node: map[*gn.Node]string{}, in: map[string]string{}, out: map[string]string{}, labels: map[*gn.Socket]string{}, itemed: map[*gn.Node]bool{}}
	w.nodes[t] = n
	for _, side := range []struct {
		to map[string]string
		ss []*gn.IfaceSocket
	}{{n.in, t.Inputs}, {n.out, t.Outputs}} {
		taken := map[string]bool{}
		for _, s := range side.ss {
			side.to[s.Identifier] = unique(taken, s.Name)
		}
	}
	taken := map[string]bool{inputNode: true}
	for _, x := range upstream(t) {
		name := strings.TrimSpace(strings.ReplaceAll(x.Name, ".", "_"))
		if name == "" {
			name = "node"
		}
		n.node[x] = unique(taken, name)
	}
	return n
}

// tree writes tree t into m; md, when set, is the modifier that runs it.
func (w *writer) tree(m *yaml.Node, t *gn.Tree, md *blend.Modifier) error {
	ns := w.namesOf(t)
	nodes := mapping()
	for _, n := range upstream(t) {
		y, err := w.node(t, ns, n)
		if err != nil {
			return err
		}
		put(nodes, ns.node[n], y)
	}
	if len(t.Inputs) > 0 {
		ins := mapping()
		for _, is := range t.Inputs {
			y, err := w.input(t, is, md)
			if err != nil {
				return err
			}
			put(ins, ns.in[is.Identifier], y)
		}
		put(m, "inputs", ins)
	}
	out := mapping()
	for _, is := range t.Outputs {
		s := t.Out.In(is.Identifier)
		y := flow()
		link := ""
		if s != nil {
			for _, l := range s.Links {
				w.dropped(l)
				if linked(l) {
					link = w.ref(ns, l.From)
				}
			}
		}
		if link != "" {
			put(y, "from", word(link))
		}
		i := kindOf(is.Type)
		if i < 0 {
			return fmt.Errorf("the output %s of %s is a %s, which a graph file has no type for", is.Name, t.Name, is.Type)
		}
		put(y, "type", word(kinds[i].name))
		if link == "" && s != nil && s.Default != nil {
			if v := w.value(ns, is.Type, s.Default, blend.Value{}, nil); v != nil {
				put(y, "value", v)
			}
		}
		if is.Domain != gn.Point {
			put(y, "domain", word(is.Domain.String()))
		}
		if md != nil {
			if name := gn.OutputAttribute(*md, is); name != "" {
				put(y, "attribute", word(name))
			}
		}
		if len(y.Content) == 4 && link != "" && is.Type == gn.TGeometry {
			y = word(link)
		}
		put(out, ns.out[is.Identifier], y)
	}
	put(m, "output", out)
	put(m, "nodes", nodes)
	return nil
}

// input writes one input of t.
func (w *writer) input(t *gn.Tree, is *gn.IfaceSocket, md *blend.Modifier) (*yaml.Node, error) {
	i := kindOf(is.Type)
	if i < 0 {
		return nil, fmt.Errorf("the input %s of %s is a %s, which a graph file has no type for", is.Name, t.Name, is.Type)
	}
	def, id := is.Default, is.ID
	attribute, reads := "", implicitName(gn.Implicit(is.DefaultInput))
	angles := is.V.Get("socket_data").Floats("value_euler")
	if md != nil {
		v, nums, name, ok := gn.ModifierInput(*md, is)
		if ok {
			attribute, reads = name, ""
			if v.Field != nil && v.Field.IsSingle() {
				def = v.Field.Value()
			}
			if is.Type.IsID() {
				id = v.ID
			}
			angles = nums
		}
	}
	y := flow()
	put(y, "type", word(kinds[i].name))
	if is.Type == gn.TRotation {
		if v := euler(angles); v != nil {
			put(y, "default", v)
		}
	} else if v := w.value(nil, is.Type, def, id, nil); v != nil && !isZero(def) {
		put(y, "default", v)
	}
	if reads != "" {
		put(y, "reads", word(reads))
	}
	if attribute != "" {
		put(y, "attribute", word(attribute))
	}
	if len(y.Content) == 2 {
		return y.Content[1], nil
	}
	return y, nil
}

// isZero reports whether a holds the value a type has without one.
func isZero(a *gn.Array) bool {
	if a == nil {
		return false
	}
	switch a.Type {
	case gn.TColor:
		return a.Color(0) == gn.Col{A: 1}
	case gn.TRotation:
		return a.Quat(0) == gn.Quat{1}
	case gn.TString:
		return a.Str(0) == ""
	case gn.TBool:
		return !a.Bool(0)
	}
	for _, v := range a.F {
		if v != 0 || math.Signbit(float64(v)) {
			return false
		}
	}
	for _, v := range a.I {
		if v != 0 {
			return false
		}
	}
	return true
}

// ref names output s as a link does.
func (w *writer) ref(ns *names, s *gn.Socket) string {
	if s.Node.Idname == "NodeGroupInput" {
		return inputNode + "." + ns.in[s.Identifier]
	}
	return ns.node[s.Node] + "." + w.label(s)
}

// label is the name of socket s among those of its node: its own when no other there has it, else its identifier.
func (w *writer) label(s *gn.Socket) string {
	n := s.Node
	ss := n.Outputs
	if s.Input {
		ss = n.Inputs
	}
	if n.Group != nil {
		g := w.namesOf(n.Group)
		if s.Input {
			return g.in[s.Identifier]
		}
		return g.out[s.Identifier]
	}
	ns := w.namesOf(n.Tree)
	if !ns.itemed[n] {
		ns.itemed[n] = true
		w.itemNames(ns, n)
	}
	name := func(x *gn.Socket) string {
		if l, ok := ns.labels[x]; ok {
			return l
		}
		return x.Name
	}
	for _, x := range ss {
		if x != s && x.Available && name(x) == name(s) {
			return w.newID(s)
		}
	}
	return name(s)
}

// listed is one list of items of a node: its spec with one socket of each of its items.
type listed struct {
	spec itemList
	ss   []*gn.Socket
}

// itemsOf returns the item lists of n with the sockets that show them: the node's own, and for a zone's output node, or a node of a zone's input, those on the input node.
func itemsOf(n *gn.Node) []listed {
	var out []listed
	pick := func(ss []*gn.Socket, id func(int) string) []*gn.Socket {
		first, prefix := id(0), strings.TrimSuffix(id(1), "_1")+"_"
		var hits []*gn.Socket
		for _, s := range gn.ItemSockets(ss) {
			if s.Identifier == first || strings.HasPrefix(s.Identifier, prefix) {
				hits = append(hits, s)
			}
		}
		return hits
	}
	for _, l := range itemLists[n.Idname] {
		switch {
		case l.in != nil:
			out = append(out, listed{l, pick(n.Inputs, l.in)})
		case l.out != nil:
			out = append(out, listed{l, pick(n.Outputs, l.out)})
		case n.Zone != nil:
			out = append(out, listed{l, pick(n.Zone.In.Outputs, numbered(zoneOf[n.Zone.In.Idname].prefix))})
		default:
			out = append(out, listed{l, nil})
		}
	}
	return out
}

// side is a node's inputs or outputs that show a list of items, with how the graph file numbers them.
type side struct {
	ss []*gn.Socket
	id func(int) string
}

// sides returns where the items of list l of node src show: on src, and on the input node of the zone it ends.
func (l listed) sides(src *gn.Node) []side {
	var out []side
	if l.spec.in != nil {
		out = append(out, side{src.Inputs, l.spec.in})
	}
	if l.spec.out != nil {
		out = append(out, side{src.Outputs, l.spec.out})
	}
	if src.Zone != nil && src == src.Zone.Out {
		if z := zoneOf[src.Zone.In.Idname]; z.key == l.spec.key {
			id := numbered(z.prefix)
			out = append(out, side{src.Zone.In.Outputs, id})
			if z.in {
				out = append(out, side{src.Zone.In.Inputs, id})
			}
		}
	}
	return out
}

// lister returns the node that lists the items of n: the output node of the zone n begins, else n.
func lister(n *gn.Node) *gn.Node {
	if _, ok := zoneOf[n.Idname]; ok && n.Zone != nil {
		return n.Zone.Out
	}
	return n
}

// itemNames labels the item sockets of n by names no two items of one list share.
func (w *writer) itemNames(ns *names, n *gn.Node) {
	src := lister(n)
	for _, l := range itemsOf(src) {
		taken := map[string]bool{}
		for _, s := range l.ss {
			name := unique(taken, s.Name)
			for _, sd := range l.sides(src) {
				for _, x := range sd.ss {
					if x.Node == n && itemKey(x.Identifier) != "" && itemKey(x.Identifier) == itemKey(s.Identifier) {
						ns.labels[x] = name
					}
				}
			}
		}
	}
}

// itemKey is the identifier of an item's socket without the word that tells its input from its output.
func itemKey(id string) string {
	id = strings.Replace(id, "Attribute", "Value", 1)
	switch {
	case id == "Value":
		return "Value_0"
	case strings.HasPrefix(id, "Value_0"):
		// Value_001 is another socket of a node without items.
		return ""
	}
	for _, p := range []string{"Item_", "Main_", "Generation_", "Input_", "Field_", "List_", "Grid_", "Value_"} {
		if n, ok := strings.CutPrefix(id, p); ok {
			switch p {
			case "List_", "Grid_":
				p = "Field_"
			}
			return p + n
		}
	}
	return ""
}

// newID is the identifier socket s has in the graph file, where the items of a list are numbered from 0.
func (w *writer) newID(s *gn.Socket) string {
	src := lister(s.Node)
	for _, l := range itemsOf(src) {
		for _, sd := range l.sides(src) {
			if !slices.Contains(sd.ss, s) {
				continue
			}
			for i, x := range l.ss {
				if itemKey(x.Identifier) != "" && itemKey(x.Identifier) == itemKey(s.Identifier) {
					return sd.id(i)
				}
			}
		}
	}
	return s.Identifier
}

// id returns the name data-block v of type t is listed by, listing it.
func (w *writer) id(t gn.Type, v blend.Value) string {
	if n, ok := w.dataNames[v.Block()]; ok {
		return n
	}
	name := unique(w.taken, v.IDName())
	w.dataNames[v.Block()] = name
	m := w.data[t]
	switch t {
	case gn.TMaterial:
		y := flow()
		put(y, "color", floats([]float32{float32(v.Float("r")), float32(v.Float("g")), float32(v.Float("b")), float32(v.Float("a"))}))
		put(y, "metallic", floatNode(float32(v.Float("metallic"))))
		put(y, "roughness", floatNode(float32(v.Float("roughness"))))
		put(m, name, y)
		if v.Get("nodetree").Valid() {
			w.note("the material %s keeps only the colour, metallic and roughness of its viewport display", v.IDName())
		}
	case gn.TObject:
		y := flow()
		if v.Int("type") == objectMesh {
			put(y, "model", word(name+".glb"))
			w.note("the object %s is read from %s.glb, to be exported beside the graph file", v.IDName(), name)
		} else if v.Int("type") != objectEmpty {
			w.note("the object %s is neither a mesh nor an empty, and only its place is kept", v.IDName())
		}
		for _, k := range []struct {
			key, field string
			def        float32
		}{{"location", "loc", 0}, {"rotation", "rot", 0}, {"scale", "scale", 1}} {
			f := v.Floats(k.field, "size")
			if len(f) < 3 || float32(f[0]) == k.def && float32(f[1]) == k.def && float32(f[2]) == k.def {
				continue
			}
			put(y, k.key, floats([]float32{float32(f[0]), float32(f[1]), float32(f[2])}))
		}
		if len(y.Content) == 0 {
			put(y, "location", floats([]float32{0, 0, 0}))
		}
		if len(y.Content) == 2 && y.Content[0].Value == "model" {
			y = y.Content[1]
		}
		put(m, name, y)
	case gn.TImage:
		file := strings.TrimPrefix(v.String("filepath", "name"), "//")
		if file == "" {
			file = name
		}
		if len(v.List("packedfiles")) > 0 {
			file = path.Base(strings.ReplaceAll(file, `\`, "/"))
			w.note("the image %s is packed in the .blend file and is to be saved as %s beside the graph file", v.IDName(), file)
		}
		y := word(file)
		if cs := v.Sub("colorspace_settings").String("name"); cs != "" && cs != "sRGB" {
			y = flow()
			put(y, "file", word(file))
			put(y, "data", boolNode(true))
		}
		put(m, name, y)
	case gn.TCollection:
		w.collections = append(w.collections, v)
	}
	return name
}

// value writes a value of type t: a's, or the data-block id; nil for none.
func (w *writer) value(ns *names, t gn.Type, a *gn.Array, id blend.Value, menu [][2]any) *yaml.Node {
	switch t {
	case gn.TObject, gn.TCollection, gn.TMaterial, gn.TImage:
		if !id.Valid() {
			return nil
		}
		return word(w.id(t, id))
	}
	if a == nil {
		return nil
	}
	switch t {
	case gn.TFloat:
		return floatNode(a.Float(0))
	case gn.TInt:
		return intNode(int64(a.Int(0)))
	case gn.TBool:
		return boolNode(a.Bool(0))
	case gn.TVector:
		v := a.Vec(0)
		return floats([]float32{v.X, v.Y, v.Z})
	case gn.TColor:
		c := a.Color(0)
		return floats([]float32{c.R, c.G, c.B, c.A})
	case gn.TIntVector:
		v := a.IVec(0)
		return list(intNode(int64(v[0])), intNode(int64(v[1])), intNode(int64(v[2])))
	case gn.TMenu:
		for _, m := range menu {
			if v, ok := m[1].(float64); ok && int32(v) == a.Int(0) {
				return word(fmt.Sprint(m[0]))
			}
		}
		return intNode(int64(a.Int(0)))
	case gn.TString:
		s := a.Str(0)
		if name, _, dot := strings.Cut(s, "."); dot && ns != nil {
			for _, n := range ns.node {
				if n == name || name == inputNode {
					m := flow()
					put(m, "value", word(s))
					return m
				}
			}
		}
		return word(s)
	}
	return nil
}

// euler writes the Euler angles e, nil for none.
func euler(e []float64) *yaml.Node {
	if len(e) < 3 || e[0] == 0 && e[1] == 0 && e[2] == 0 {
		return nil
	}
	return floats([]float32{float32(e[0]), float32(e[1]), float32(e[2])})
}

// field reads the field of node n at a path of the catalogue.
func field(n *gn.Node, p string) (blend.Value, string) {
	v := n.V
	if rest, ok := strings.CutPrefix(p, "storage."); ok {
		v, p = v.Get("storage"), rest
	}
	for {
		head, rest, ok := strings.Cut(p, ".")
		if !ok {
			return v, p
		}
		v, p = v.Sub(head), rest
	}
}

// same reports whether the stored numbers a are those of b in a file's precision.
func same(a, b []float64) bool {
	return slices.EqualFunc(a, b, func(x, y float64) bool {
		return float32(x) == float32(y) && math.Signbit(x) == math.Signbit(y)
	})
}

// node writes node n.
func (w *writer) node(t *gn.Tree, ns *names, n *gn.Node) (*yaml.Node, error) {
	typ := catalogue()[n.Idname]
	if typ == nil || !typ.runs {
		return nil, fmt.Errorf("kiln does not evaluate the node %s", n.Label())
	}
	y := flow()
	put(y, "type", word(typ.Label))
	vals := map[string]any{}
	for i := range typ.Props {
		s := &typ.Props[i]
		v, name := field(n, s.Field)
		vals[s.Name] = s.Default
		if !v.Has(name) {
			continue
		}
		switch s.Type {
		case "enum":
			for _, x := range s.Values {
				num, isNum := x[1].(float64)
				if isNum && int64(num) == v.Int(name) || !isNum && fmt.Sprint(x[1]) == v.String(name) {
					vals[s.Name] = x[0]
				}
			}
			if vals[s.Name] != s.Default {
				put(y, s.Name, word(fmt.Sprint(vals[s.Name])))
			}
		case "flags":
			bits, l, picked := v.Int(name), list(), []any{}
			for _, x := range s.Values {
				if bit, _ := x[1].(float64); bits&int64(bit) != 0 {
					l.Content = append(l.Content, word(fmt.Sprint(x[0])))
					picked = append(picked, x[0])
				}
			}
			if def, _ := s.Default.([]any); !slices.Equal(picked, def) {
				put(y, s.Name, l)
			}
		case "boolean":
			on := v.Int(name) == int64(s.On)
			vals[s.Name] = on
			if def, _ := s.Default.(bool); on != def {
				put(y, s.Name, boolNode(on))
			}
		case "string":
			if text := v.String(name); text != fmt.Sprint(s.Default) {
				put(y, s.Name, word(text))
			}
		default:
			f, def := v.Floats(name), numbers(s.Default)
			f = f[:min(len(f), max(1, len(def)))]
			if same(f, def) {
				continue
			}
			l := list()
			for _, x := range f {
				if s.Type == "int" {
					l.Content = append(l.Content, intNode(int64(x)))
				} else {
					l.Content = append(l.Content, floatNode(float32(x)))
				}
			}
			if s.Count == 0 {
				l = l.Content[0]
			}
			put(y, s.Name, l)
		}
	}
	if err := w.extras(ns, n, y); err != nil {
		return nil, err
	}
	if n.Muted {
		put(y, "muted", boolNode(true))
	}
	in := flow()
	for _, s := range n.Inputs {
		if !s.Available || strings.HasPrefix(s.Identifier, "__extend__") {
			continue
		}
		var links []*yaml.Node
		for _, l := range s.Links {
			w.dropped(l)
			if linked(l) {
				links = append(links, word(w.ref(ns, l.From)))
			}
		}
		var v *yaml.Node
		spec := typ.spec(s, vals)
		multi := spec != nil && spec.Multi
		switch {
		case multi && len(links) > 0:
			v = list(links...)
		case len(links) > 0:
			v = links[len(links)-1]
		case typ.implicit[s.Identifier] != 0 || w.reads(n, s):
		case s.Type == gn.TRotation:
			v = euler(s.V.Get("default_value").Floats("value_euler"))
			if v == nil && n.Group != nil {
				v = intNode(0)
			}
		default:
			var menu [][2]any
			def := any(nil)
			if spec != nil {
				menu, def = spec.Menu, spec.Default
			}
			if n.Idname == "GeometryNodeMenuSwitch" && s.Identifier == "Menu" {
				menu, def = nil, 0.0
				for i, x := range itemsOf(n)[0].ss {
					old, _ := strconv.Atoi(strings.TrimPrefix(x.Identifier, "Item_"))
					menu = append(menu, [2]any{x.Name, float64(old)})
					if i == 0 {
						def = float64(old)
					}
				}
			}
			if !w.isDefault(s, def, menu) || n.Group != nil {
				v = w.value(ns, s.Type, s.Default, s.ID, menu)
			}
		}
		if v != nil {
			put(in, w.label(s), v)
		}
	}
	if len(in.Content) > 0 {
		put(y, "in", in)
	}
	return y, nil
}

// reads reports whether input s of group node n reads a field by itself.
func (w *writer) reads(n *gn.Node, s *gn.Socket) bool {
	if n.Group == nil {
		return false
	}
	return slices.ContainsFunc(n.Group.Inputs, func(is *gn.IfaceSocket) bool {
		return is.Identifier == s.Identifier && is.DefaultInput != 0
	})
}

// spec returns the entry of the catalogue for input s with the settings vals.
func (t *nodeType) spec(s *gn.Socket, vals map[string]any) *socketSpec {
	for i := range t.In {
		if t.In[i].ID == s.Identifier && t.In[i].shown(vals) {
			return &t.In[i]
		}
	}
	return nil
}

// isDefault reports whether input s holds the value def a new node has.
func (w *writer) isDefault(s *gn.Socket, def any, menu [][2]any) bool {
	if s.Type.IsID() {
		return !s.ID.Valid()
	}
	if s.Default == nil {
		return true
	}
	if text, ok := def.(string); ok {
		if s.Type == gn.TString {
			return s.Default.Str(0) == text
		}
		for _, m := range menu {
			if m[0] == text {
				def = m[1]
			}
		}
	}
	if s.Type == gn.TString {
		return s.Default.Str(0) == ""
	}
	var have []float64
	a := s.Default
	switch s.Type {
	case gn.TBool:
		if a.Bool(0) {
			have = []float64{1}
		} else {
			have = []float64{0}
		}
	case gn.TInt, gn.TMenu:
		have = []float64{float64(a.Int(0))}
	case gn.TIntVector:
		v := a.IVec(0)
		have = []float64{float64(v[0]), float64(v[1]), float64(v[2])}
	default:
		for _, x := range a.F {
			have = append(have, float64(x))
		}
	}
	want := numbers(def)
	if s.Type == gn.TColor && def == nil {
		want = []float64{0, 0, 0, 1}
	}
	for len(want) < len(have) {
		want = append(want, 0)
	}
	return same(have, want[:len(have)])
}

// extras writes the keys only some node types have.
func (w *writer) extras(ns *names, n *gn.Node, y *yaml.Node) error {
	if key := named[n.Idname]; key != "" {
		switch n.Idname {
		case "FunctionNodeInputString":
			put(y, key, word(n.V.Get("storage").CString("string")))
		case "FunctionNodeInputMenu":
			put(y, key, intNode(n.V.Get("storage").Int("value")))
		case "ShaderNodeValue", "ShaderNodeRGB":
			if len(n.Outputs) > 0 {
				put(y, key, w.value(ns, n.Outputs[0].Type, n.Outputs[0].Default, blend.Value{}, nil))
			}
		default:
			id := n.V.Get("id")
			if !id.Valid() {
				put(y, key, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"})
				break
			}
			put(y, key, word(w.id(typeOf(catalogue()[n.Idname].Out[0].Type), id)))
		}
	}
	switch n.Idname {
	case "GeometryNodeGroup":
		if n.Group == nil {
			return fmt.Errorf("the group node %s runs no group", n.Name)
		}
		name, ok := w.groupNames[n.Group]
		if !ok {
			taken := map[string]bool{}
			for _, x := range w.groupNames {
				taken[x] = true
			}
			name = unique(taken, n.Group.Name)
			w.groupNames[n.Group] = name
			g := mapping()
			if n.Group.Out == nil {
				return errors.New("the node group " + n.Group.Name + " has no output node")
			}
			if err := w.tree(g, n.Group, nil); err != nil {
				return err
			}
			put(w.groups, name, g)
		}
		put(y, "group", word(name))
	case "NodeReroute":
		if len(n.Outputs) == 0 || kindOf(n.Outputs[0].Type) < 0 {
			return fmt.Errorf("the reroute %s has no type", n.Name)
		}
		put(y, "socket", word(kindName(n.Outputs[0].Type)))
	case "ShaderNodeValToRGB":
		put(y, "ramp", rampOf(n.V.Get("storage")))
	case "ShaderNodeFloatCurve", "ShaderNodeVectorCurve", "ShaderNodeRGBCurve":
		put(y, "curves", curvesOf(n.V.Get("storage"), n.Idname))
	}
	if _, ok := zoneOf[n.Idname]; ok {
		if n.Zone == nil {
			return fmt.Errorf("the node %s has no zone", n.Label())
		}
		put(y, "zone", word(ns.node[n.Zone.Out]))
	}
	for _, l := range itemsOf(n) {
		if l.spec.typed != "" {
			if n.Idname == "GeometryNodeIndexSwitch" {
				put(y, l.spec.key, intNode(int64(len(l.ss))))
				continue
			}
			items := list()
			for _, s := range l.ss {
				items.Content = append(items.Content, word(w.label(s)))
			}
			put(y, l.spec.key, items)
			continue
		}
		stored := map[int64]gn.Domain{}
		if l.spec.domain != "" {
			v, _ := field(n, l.spec.field+".items")
			for _, it := range v.Elems("items") {
				stored[it.Int("identifier")] = gn.Domain(it.Int(l.spec.domain))
			}
		}
		w.itemNames(ns, n)
		m := flow()
		for _, s := range l.ss {
			if kindOf(s.Type) < 0 {
				return fmt.Errorf("the item %s of %s is a %s, which a graph file has no type for", s.Name, n.Label(), s.Type)
			}
			name := ns.labels[s]
			if name == "" {
				name = w.label(s)
			}
			it := word(kindName(s.Type))
			num := s.Identifier[strings.LastIndexByte(s.Identifier, '_')+1:]
			if i, err := strconv.ParseInt(num, 10, 64); err == nil && stored[i] != gn.Point && s.Type != gn.TGeometry {
				it = flow()
				put(it, "type", word(kindName(s.Type)))
				put(it, "domain", word(stored[i].String()))
			}
			put(m, name, it)
		}
		put(y, l.spec.key, m)
	}
	return nil
}
