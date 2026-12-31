// Package geonodes compiles a node graph written in YAML into the same thing Blender stores one as, so package blendgeo evaluates it as it evaluates the graph of a .blend file, and writes the graphs of .blend files as YAML. The node types, their settings and their sockets come from nodes.json, which testdata/gen makes with Blender's Python API.
package geonodes

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// Options are what a graph is compiled with besides its text.
type Options struct {
	// Set gives inputs of the graph values other than their defaults, in YAML, by name.
	Set map[string]string
	// Materials names the materials of the model the graph runs on, which it can use as its own.
	Materials []string
	// Frame is the frame of the scene, which Scene Time and simulations read.
	Frame int
}

// Object is an object a graph names: its model file, relative to the graph's, "" for a place without geometry.
type Object struct {
	Name, Model string
	Line        int
}

// Graph is a compiled graph.
type Graph struct {
	// Blend is a .blend file of a scene with one mesh object, ObjectName, whose Geometry Nodes modifier runs the graph on its mesh. That mesh is empty, as are those of the objects in Objects, for the caller to fill in.
	Blend   []byte
	Objects []Object
	// Materials names the graph's own materials.
	Materials []string
	// Takes says whether the graph has a geometry input, which a model is the value of.
	Takes bool
	// Warnings names nodes that do nothing for the result and materials the model has its own of.
	Warnings []string
}

// ObjectName is the name of the object a compiled graph's modifier is on.
const ObjectName = "geonodes"

// maxErrors is how many errors are listed at once.
const maxErrors = 8

type compiler struct {
	opts                                    Options
	objects, materials, collections, images map[string]*record
	objectNames, materialNames, imageNames  []string
	collectionNames                         []string
	groups                                  map[string]*tree
	groupDefs                               []pair
	making                                  map[string]bool
	errs                                    []error
	warnings                                []string
	ids                                     int
}

func (c *compiler) fail(err error) {
	if err != nil {
		c.errs = append(c.errs, err)
	}
}

// socket is one input or output of a node being compiled.
type socket struct {
	node      *node
	id, name  string
	idname    string
	typ       gn.Type
	available bool
	multi     bool
	menu      []choice
	rec       *record
	// from are the sockets linked into an input, in order.
	from []*socket
	// implicit is what an input reads by itself.
	implicit gn.Implicit
}

type choice struct {
	name string
	id   float64
}

// node is one node being compiled.
type node struct {
	name    string
	typ     *nodeType
	y       *yaml.Node
	body    []pair
	rec     *record
	storage *record
	vals    map[string]any
	in, out []*socket
	// items are the lists of the node by key, and group the tree a group node runs.
	items map[string][]entry
	group *tree
	ident int
	pair  *node
}

// entry is one item of a list.
type entry struct {
	name   string
	typ    gn.Type
	domain gn.Domain
}

// port is an input or output of a tree.
type port struct {
	name, id  string
	typ       gn.Type
	y         *yaml.Node
	def       *yaml.Node
	implicit  gn.Implicit
	domain    gn.Domain
	attribute string
	menu      []choice
	rec       *record
}

// tree is one node tree being compiled.
type tree struct {
	c       *compiler
	name    string
	inputs  []*port
	outputs []*port
	nodes   []*node
	byName  map[string]*node
	// input reads the tree's inputs and outNode takes its outputs.
	input, outNode *node
	rec            *record
	top            bool
}

// Keys of the parts of a graph.
var (
	treeKeys   = []string{"inputs", "output", "nodes"}
	graphKeys  = append(slices.Clone(treeKeys), "groups", "materials", "objects", "collections", "images")
	inputKeys  = []string{"type", "default", "reads", "attribute", "items"}
	outputKeys = []string{"type", "from", "attribute", "domain", "value"}
)

// inputNode is the name by which nodes read the inputs of their graph.
const inputNode = "input"

// Compile compiles the graph file data.
//
// The graph is refused with every error found, each with its line, up to maxErrors of them.
func Compile(data []byte, opts Options) (*Graph, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("the graph is not valid YAML: %w", err)
	}
	if len(doc.Content) == 0 {
		return nil, errors.New("the graph is empty")
	}
	root := doc.Content[0]
	ps, err := pairs(root, "the graph", graphKeys...)
	if err != nil {
		return nil, err
	}
	c := &compiler{opts: opts, objects: map[string]*record{}, materials: map[string]*record{}, collections: map[string]*record{}, images: map[string]*record{}, groups: map[string]*tree{}, making: map[string]bool{}}
	g := &Graph{}
	c.fail(c.readMaterials(find(ps, "materials"), g))
	c.fail(c.readObjects(find(ps, "objects"), g))
	c.fail(c.readCollections(find(ps, "collections")))
	c.fail(c.readImages(find(ps, "images")))
	if c.groupDefs, err = pairs(find(ps, "groups"), "groups"); err != nil {
		c.fail(err)
	}
	t := c.tree("Geometry Nodes", ps, true)
	if len(c.errs) > 0 {
		return nil, c.failed()
	}
	for _, p := range t.inputs {
		g.Takes = g.Takes || p.typ == gn.TGeometry
	}
	g.Warnings = c.warnings
	if g.Blend, err = encode(c.scene(t)); err != nil {
		return nil, err
	}
	return g, nil
}

// failed joins the errors, the first of them when there are many.
func (c *compiler) failed() error {
	var lines []string
	for _, e := range c.errs {
		if s := e.Error(); !slices.Contains(lines, s) {
			lines = append(lines, s)
		}
	}
	if len(lines) > maxErrors {
		lines = append(lines[:maxErrors], fmt.Sprintf("and %d more", len(lines)-maxErrors))
	}
	return errors.New(strings.Join(lines, "\n"))
}

func (c *compiler) readMaterials(n *yaml.Node, g *Graph) error {
	ps, err := pairs(n, "materials")
	if err != nil {
		return err
	}
	for _, name := range c.opts.Materials {
		if c.materials[name] == nil {
			c.materials[name] = newID("Material", "MA", name).num("r", "float", 0.8).num("g", "float", 0.8).num("b", "float", 0.8).num("a", "float", 1).num("roughness", "float", 0.5)
			c.materialNames = append(c.materialNames, name)
		}
	}
	for _, p := range ps {
		if c.materials[p.name] != nil {
			c.warnings = append(c.warnings, fmt.Sprintf("the model has a material %s of its own, which stands for the graph's", p.name))
			continue
		}
		color, metallic, roughness := []float64{0.8, 0.8, 0.8, 1}, 0.0, 0.5
		if p.val.Kind == yaml.MappingNode {
			ks, err := pairs(p.val, "material "+p.name, "color", "metallic", "roughness")
			if err != nil {
				return err
			}
			for _, k := range ks {
				what := "material " + p.name + " " + k.name
				if k.name == "color" {
					color, err = colorOf(k.val, what)
				} else {
					var v []float64
					if v, err = numbersOf(k.val, 1, 1, what); err == nil {
						if v[0] < 0 || v[0] > 1 {
							return at(k.val, "%s is from 0 to 1", what)
						}
						if k.name == "metallic" {
							metallic = v[0]
						} else {
							roughness = v[0]
						}
					}
				}
				if err != nil {
					return err
				}
			}
		} else if color, err = colorOf(p.val, "material "+p.name); err != nil {
			return err
		}
		c.materials[p.name] = newID("Material", "MA", p.name).num("r", "float", color[0]).num("g", "float", color[1]).num("b", "float", color[2]).num("a", "float", color[3]).num("metallic", "float", metallic).num("roughness", "float", roughness)
		c.materialNames = append(c.materialNames, p.name)
		g.Materials = append(g.Materials, p.name)
	}
	return nil
}

func meshID(name string) *record {
	return newID("Mesh", "ME", name).num("verts_num", "int", 0).num("edges_num", "int", 0).num("faces_num", "int", 0).num("corners_num", "int", 0)
}

// The types of an object, as its type field stores them.
const (
	objectEmpty = 0
	objectMesh  = 1
)

func objectID(name string, typ int) *record {
	return newID("Object", "OB", name).num("type", "short", float64(typ)).num("rotmode", "short", 1)
}

func (c *compiler) readObjects(n *yaml.Node, g *Graph) error {
	ps, err := pairs(n, "objects")
	if err != nil {
		return err
	}
	for _, p := range ps {
		if p.name == ObjectName {
			return at(p.key, "an object cannot be called %s, the name of the graph's own", ObjectName)
		}
		o := Object{Name: p.name, Line: p.key.Line}
		loc, rot, scale := []float64{0, 0, 0}, []float64{0, 0, 0}, []float64{1, 1, 1}
		if p.val.Kind == yaml.MappingNode {
			ks, err := pairs(p.val, "object "+p.name, "model", "location", "rotation", "scale")
			if err != nil {
				return err
			}
			for _, k := range ks {
				what := "object " + p.name + " " + k.name
				switch k.name {
				case "model":
					o.Model, err = textOf(k.val, what)
				case "location":
					loc, err = numbersOf(k.val, 3, 3, what)
				case "rotation":
					rot, err = vectorOf(k.val, what)
				case "scale":
					scale, err = vectorOf(k.val, what)
				}
				if err != nil {
					return err
				}
			}
			if len(loc) != 3 {
				return at(p.val, "object %s location is [x, y, z]", p.name)
			}
		} else if o.Model, err = textOf(p.val, "object "+p.name+" (a model file)"); err != nil {
			return err
		}
		typ := objectEmpty
		if o.Model != "" {
			typ = objectMesh
		}
		r := objectID(p.name, typ).num("loc", "float", loc...).num("rot", "float", rot...).num("scale", "float", scale...)
		if typ == objectMesh {
			r.set("data", "Mesh", pointTo{meshID(p.name)})
		}
		c.objects[p.name] = r
		c.objectNames = append(c.objectNames, p.name)
		g.Objects = append(g.Objects, o)
	}
	return nil
}

// vectorOf returns three numbers, one of them standing for all, or degrees as {deg: ...}.
func vectorOf(n *yaml.Node, what string) ([]float64, error) {
	k := 1.0
	if m := deref(n); m != nil && m.Kind == yaml.MappingNode {
		ps, err := pairs(m, what, "deg")
		if err != nil {
			return nil, err
		}
		if len(ps) != 1 {
			return nil, at(m, "%s is [x, y, z] or {deg: [x, y, z]}", what)
		}
		n, k = ps[0].val, math.Pi/180
	}
	v, err := numbersOf(n, 3, 3, what)
	if err != nil {
		return nil, err
	}
	if len(v) == 1 {
		v = []float64{v[0], v[0], v[0]}
	}
	for i := range v {
		v[i] *= k
	}
	return v, nil
}

func (c *compiler) readCollections(n *yaml.Node) error {
	ps, err := pairs(n, "collections")
	if err != nil {
		return err
	}
	for _, p := range ps {
		c.collections[p.name] = newID("Collection", "GR", p.name)
		c.collectionNames = append(c.collectionNames, p.name)
	}
	holds := map[string][]string{}
	for _, p := range ps {
		what, members, offset := "collection "+p.name, p.val, []float64{0, 0, 0}
		if p.val.Kind == yaml.MappingNode {
			ks, err := pairs(p.val, what, "objects", "offset")
			if err != nil {
				return err
			}
			members = find(ks, "objects")
			if y := find(ks, "offset"); y != nil {
				if offset, err = vectorOf(y, what+" offset"); err != nil {
					return err
				}
			}
		}
		if members == nil || members.Kind != yaml.SequenceNode {
			return at(p.val, "%s is a list of names from objects and collections, or {objects: [...], offset: [x, y, z]}", what)
		}
		var obs, inner []*record
		for _, x := range members.Content {
			if o := c.objects[x.Value]; o != nil {
				obs = append(obs, item("CollectionObject").set("ob", "Object", pointTo{o}))
			} else if in := c.collections[x.Value]; in != nil {
				inner = append(inner, item("CollectionChild").set("collection", "Collection", pointTo{in}))
				holds[p.name] = append(holds[p.name], x.Value)
			} else {
				return at(x, "%s: there is no object or collection %q; %s", what, x.Value, known("objects", c.objectNames, x.Value))
			}
		}
		c.collections[p.name].set("gobject", "", listOf{obs}).set("children", "", listOf{inner}).num("flag", "short", 0).num("instance_offset", "float", offset...)
	}
	for _, p := range ps {
		if within(holds, p.name, p.name, map[string]bool{}) {
			return at(p.key, "the collection %s contains itself", p.name)
		}
	}
	return nil
}

// within reports whether collection name is one of those that collection in holds, at any depth.
func within(holds map[string][]string, in, name string, seen map[string]bool) bool {
	for _, x := range holds[in] {
		if x == name {
			return true
		}
		if !seen[x] {
			seen[x] = true
			if within(holds, x, name, seen) {
				return true
			}
		}
	}
	return false
}

func (c *compiler) readImages(n *yaml.Node) error {
	ps, err := pairs(n, "images")
	if err != nil {
		return err
	}
	for _, p := range ps {
		space, file := "sRGB", ""
		if p.val.Kind == yaml.MappingNode {
			ks, err := pairs(p.val, "image "+p.name, "file", "data")
			if err != nil {
				return err
			}
			for _, k := range ks {
				if k.name == "file" {
					file, err = textOf(k.val, "image "+p.name+" file")
				} else {
					var data bool
					if data, err = boolOf(k.val, "image "+p.name+" data"); data {
						space = "Non-Color"
					}
				}
				if err != nil {
					return err
				}
			}
			if file == "" {
				return at(p.val, "image %s needs file: <path>", p.name)
			}
		} else if file, err = textOf(p.val, "image "+p.name+" (a file)"); err != nil {
			return err
		}
		if !filepath.IsAbs(file) {
			file = "//" + filepath.ToSlash(file)
		}
		if len(file) > 1023 {
			return at(p.val, "image %s: the path is longer than 1023 bytes", p.name)
		}
		// Source 1 is a file.
		c.images[p.name] = newID("Image", "IM", p.name).str("filepath", file, 1024).num("source", "short", 1).set("colorspace_settings", "", inside{(&record{typ: "ColorManagedColorspaceSettings"}).str("name", space, 64)})
		c.imageNames = append(c.imageNames, p.name)
	}
	return nil
}

// known says which names there are of a kind, and the nearest to name.
func known(kind string, names []string, name string) string {
	if len(names) == 0 {
		return "the graph lists no " + kind
	}
	if near := formspec.Nearest(name, names); near != "" {
		return fmt.Sprintf("did you mean %q?", near)
	}
	return "the " + kind + " are " + strings.Join(names, ", ")
}

// group returns the group called name, compiled once.
func (c *compiler) group(n *yaml.Node, name string) (*tree, error) {
	if t := c.groups[name]; t != nil {
		return t, nil
	}
	if c.making[name] {
		return nil, at(n, "the group %s contains itself", name)
	}
	var names []string
	for _, p := range c.groupDefs {
		names = append(names, p.name)
		if p.name != name {
			continue
		}
		ps, err := pairs(p.val, "group "+name, treeKeys...)
		if err != nil {
			return nil, err
		}
		c.making[name] = true
		t := c.tree(name, ps, false)
		c.making[name] = false
		c.groups[name] = t
		return t, nil
	}
	return nil, at(n, "there is no group %q; %s", name, known("groups", names, name))
}

func (c *compiler) nextID() int {
	c.ids++
	return c.ids
}

// tree compiles one tree from its parts, reporting what is wrong to c.
func (c *compiler) tree(name string, ps []pair, top bool) *tree {
	t := &tree{c: c, name: name, byName: map[string]*node{}, rec: newID("bNodeTree", "NT", name), top: top}
	c.fail(t.readInputs(find(ps, "inputs"), top))
	t.input = &node{name: inputNode, typ: &nodeType{ID: "NodeGroupInput", Label: "Group Input"}}
	for _, p := range t.inputs {
		t.input.out = append(t.input.out, &socket{node: t.input, id: p.id, name: p.name, idname: kinds[kindOf(p.typ)].socket, typ: p.typ, available: true, menu: p.menu})
	}
	defs, err := pairs(find(ps, "nodes"), "nodes")
	c.fail(err)
	for _, d := range defs {
		c.fail(t.addNode(d))
	}
	for _, n := range t.nodes {
		c.fail(t.addZoneInput(n))
	}
	if len(c.errs) > 0 {
		// Without all nodes every link would be reported too.
		return t
	}
	for _, n := range t.nodes {
		t.readInputsOf(n)
	}
	t.readOutputs(find(ps, "output"))
	if len(c.errs) > 0 {
		return t
	}
	c.fail(t.checkCycles())
	t.unused()
	t.emit()
	return t
}

// readInputs reads the inputs of the tree, each {type, default, reads, items} or a type alone.
func (t *tree) readInputs(n *yaml.Node, top bool) error {
	ps, err := pairs(n, "inputs")
	if err != nil {
		return err
	}
	for _, p := range ps {
		what := "input " + p.name
		pt := &port{name: p.name, id: fmt.Sprintf("Socket_%d", t.c.nextID()), y: p.val}
		typ := p.val
		if p.val.Kind == yaml.MappingNode {
			ks, err := pairs(p.val, what, inputKeys...)
			if err != nil {
				return err
			}
			typ, pt.def = find(ks, "type"), find(ks, "default")
			if r := find(ks, "reads"); r != nil {
				names := []string{}
				for _, x := range implicitNames {
					names = append(names, x.name)
					if x.name == r.Value {
						pt.implicit = x.imp
					}
				}
				if pt.implicit == 0 {
					return at(r, "%s reads one of %s when it has no value", what, strings.Join(names, ", "))
				}
			}
			if a := find(ks, "attribute"); a != nil {
				if !top {
					return at(a, "%s: only an input of the graph itself reads an attribute; a group is given one with a Named Attribute node", what)
				}
				pt.attribute = a.Value
			}
			if items := find(ks, "items"); items != nil {
				if items.Kind != yaml.SequenceNode {
					return at(items, "%s items is a list of the menu's choices", what)
				}
				for i, x := range items.Content {
					pt.menu = append(pt.menu, choice{x.Value, float64(i)})
				}
			}
		}
		if pt.typ, err = typeNamed(typ, what); err != nil {
			return err
		}
		t.inputs = append(t.inputs, pt)
	}
	if !top {
		return nil
	}
	for _, name := range slices.Sorted(maps.Keys(t.c.opts.Set)) {
		text := t.c.opts.Set[name]
		i := slices.IndexFunc(t.inputs, func(p *port) bool { return p.name == name })
		var names []string
		for _, p := range t.inputs {
			names = append(names, p.name)
		}
		if i < 0 {
			return fmt.Errorf("-set %s: %s", name, strings.Replace(known("inputs", names, name), "the graph lists no inputs", "the graph has no inputs", 1))
		}
		p := t.inputs[i]
		var v yaml.Node
		if p.typ == gn.TString || p.typ == gn.TMenu {
			v = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: text}}}
		} else if err := yaml.Unmarshal([]byte(text), &v); err != nil || len(v.Content) == 0 {
			return fmt.Errorf("-set %s: %q is not a value", name, text)
		}
		p.def = v.Content[0]
		clearLines(p.def)
		p.implicit, p.attribute = 0, ""
	}
	return nil
}

// clearLines makes errors about n name no line, for a value from the command line.
func clearLines(n *yaml.Node) {
	n.Line = 0
	for _, c := range n.Content {
		clearLines(c)
	}
}

// typeNamed returns the socket type n names.
func typeNamed(n *yaml.Node, what string) (gn.Type, error) {
	n = deref(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return gn.TNone, at(n, "%s needs a type: %s", what, strings.Join(kindNames(), ", "))
	}
	for _, k := range kinds {
		if k.name == n.Value {
			return k.typ, nil
		}
	}
	names := kindNames()
	return gn.TNone, at(n, "%s has the unknown type %q; %s", what, n.Value, formspec.ValueFix("type", n.Value, names, "the types are "+strings.Join(names, ", ")))
}

// store sets a field of the node or of its storage by the path the catalogue gives.
func (n *node) store(path string, c cell) error {
	if rest, ok := strings.CutPrefix(path, "storage."); ok {
		return n.storage.at(rest, c)
	}
	return n.rec.at(path, c)
}

func (n *node) fails(y *yaml.Node, format string, args ...any) error {
	return at(y, "node %s: %s", n.name, fmt.Sprintf(format, args...))
}

// addNode makes the node of one entry of nodes: its settings and sockets.
func (t *tree) addNode(d pair) error {
	n := &node{name: d.name, y: d.val, vals: map[string]any{}, items: map[string][]entry{}, ident: t.c.nextID()}
	if d.name == inputNode {
		return at(d.key, "a node cannot be called %s, by which nodes read the graph's inputs", inputNode)
	}
	if strings.Contains(d.name, ".") {
		return at(d.key, "node %s: a node's name has no dot, which separates it from its output", d.name)
	}
	var err error
	if d.val.Kind == yaml.ScalarNode && d.val.Tag == "!!str" {
		n.body = []pair{{"type", d.val, d.val}}
	} else if n.body, err = pairs(d.val, "node "+d.name); err != nil {
		return err
	}
	tn := find(n.body, "type")
	if tn == nil {
		return at(d.key, "node %s needs a type, such as type: Set Position", d.name)
	}
	if n.typ, err = findType(tn.Value); err != nil {
		return n.fails(tn, "%v", err)
	}
	t.nodes = append(t.nodes, n)
	t.byName[n.name] = n
	n.rec = item("bNode").str("name", n.name, 64).str("idname", n.typ.ID, 64).num("identifier", "int", float64(n.ident)).num("custom1", "short", 0).num("custom2", "short", 0)
	if n.typ.Storage != "" {
		n.storage = &record{typ: n.typ.Storage}
		n.rec.set("storage", "void", pointTo{n.storage})
	}
	fields := make([]string, 0, len(n.typ.Fields))
	for f := range n.typ.Fields {
		fields = append(fields, f)
	}
	slices.Sort(fields)
	for _, f := range fields {
		def := n.typ.Fields[f]
		c := cell{ctype: fmt.Sprint(def[0]), val: def[1]}
		switch v := def[1].(type) {
		case string:
			c.size = 64
		case []any:
			c.val = numbers(v)
		}
		if err := n.store(f, c); err != nil {
			return err
		}
	}
	keys := []string{"type", "in", "muted"}
	lists := itemLists[n.typ.ID]
	for _, l := range lists {
		keys = append(keys, l.key)
	}
	if _, ok := zoneOf[n.typ.ID]; ok {
		keys = append(keys, "zone")
	}
	if k := named[n.typ.ID]; k != "" {
		keys = append(keys, k)
	}
	switch n.typ.ID {
	case "GeometryNodeGroup":
		keys = append(keys, "group")
	case "NodeReroute":
		keys = append(keys, "socket")
	case "ShaderNodeValToRGB":
		keys = append(keys, "ramp")
	case "ShaderNodeFloatCurve", "ShaderNodeVectorCurve", "ShaderNodeRGBCurve":
		keys = append(keys, "curves")
	}
	for _, s := range n.typ.Props {
		keys = append(keys, s.Name)
	}
	for _, p := range n.body {
		if !slices.Contains(keys, p.name) {
			return n.fails(p.key, "%s has no setting %q; %s", n.typ.Label, p.name, n.keyFix(p.name, keys))
		}
	}
	for i := range n.typ.Props {
		if err := n.setting(&n.typ.Props[i], find(n.body, n.typ.Props[i].Name)); err != nil {
			return err
		}
	}
	if m := find(n.body, "muted"); m != nil {
		on, err := boolOf(m, "node "+n.name+" muted")
		if err != nil {
			return err
		}
		if on {
			n.rec.num("flag", "int", 1<<9)
		}
	}
	if err := n.lists(lists); err != nil {
		return err
	}
	if err := t.special(n); err != nil {
		return err
	}
	if n.group == nil && n.typ.ID != "NodeReroute" {
		n.in, n.out = n.sockets(n.typ.In), n.sockets(n.typ.Out)
	}
	for _, l := range lists {
		n.itemSockets(l, n.items[l.key])
	}
	return nil
}

// keyFix says what to write for the unknown key name of n.
func (n *node) keyFix(name string, keys []string) string {
	for _, s := range n.typ.In {
		if plain(s.Name) == plain(name) || s.ID == name {
			return fmt.Sprintf("%s is an input, which goes under in: {%s: ...}", s.Name, s.Name)
		}
	}
	return formspec.UnknownKeyFix(name, keys, "")
}

// setting stores the value y gives setting s, its default when y is nil.
func (n *node) setting(s *setting, y *yaml.Node) error {
	c := cell{ctype: s.CType}
	val := s.Default
	switch s.Type {
	case "enum":
		if y != nil {
			val = y.Value
		}
		i := slices.IndexFunc(s.Values, func(v [2]any) bool { return v[0] == val })
		if i < 0 {
			names := s.names()
			return n.fails(y, "%s is not %q; %s", s.Name, val, formspec.ValueFix(s.Name, fmt.Sprint(val), names, "it is one of "+strings.Join(names, ", ")))
		}
		c.val = s.Values[i][1]
		if _, ok := c.val.(string); ok {
			c.size = 64
		}
	case "flags":
		if y != nil {
			items := []*yaml.Node{y}
			if y.Kind == yaml.SequenceNode {
				items = y.Content
			}
			picked := make([]any, 0, len(items))
			for _, x := range items {
				picked = append(picked, x.Value)
			}
			val = picked
		}
		bits, names := 0.0, s.names()
		picked, _ := val.([]any)
		for _, v := range s.Values {
			if slices.Contains(picked, v[0]) {
				bit, _ := v[1].(float64)
				bits += bit
			}
		}
		for _, p := range picked {
			if name := fmt.Sprint(p); !slices.Contains(names, name) {
				return n.fails(y, "%s is not %q; %s", s.Name, name, formspec.ValueFix(s.Name, name, names, "it is any of ["+strings.Join(names, ", ")+"]"))
			}
		}
		c.val = bits
	case "boolean":
		on, _ := val.(bool)
		if y != nil {
			var err error
			if on, err = boolOf(y, "node "+n.name+" "+s.Name); err != nil {
				return err
			}
		}
		val, c.val = on, s.Off
		if on {
			c.val = s.On
		}
	case "string":
		text := fmt.Sprint(val)
		if y != nil {
			var err error
			if text, err = textOf(y, "node "+n.name+" "+s.Name); err != nil {
				return err
			}
		}
		if len(text) > 1023 {
			return n.fails(y, "%s is longer than 1023 bytes", s.Name)
		}
		val, c.val, c.size = text, text, 1024
	default:
		v := numbers(val)
		if y != nil {
			want := max(1, len(v))
			if s.Count > 0 && n.typ.ID == "FunctionNodeInputVector" {
				want = 3
			}
			var err error
			if s.Type == "float" && want >= 3 && s.Name != "vector" && (want == 4 || strings.Contains(s.Name, "color")) {
				v, err = colorOf(y, "node "+n.name+" "+s.Name)
			} else if want == 3 && s.Type == "float" {
				v, err = vectorOf(y, "node "+n.name+" "+s.Name)
			} else {
				v, err = numbersOf(y, want, want, "node "+n.name+" "+s.Name)
			}
			if err != nil {
				return err
			}
			if len(v) == 1 && want > 1 {
				v = slices.Repeat(v, want)
			}
			for _, x := range v {
				if s.Type == "int" && !whole(x) {
					return n.fails(y, "%s takes whole numbers", s.Name)
				}
			}
		}
		if s.Count > 0 {
			for len(v) < s.Count {
				v = append(v, 0)
			}
			c.val = v
		} else {
			c.val = v[0]
		}
		val = v
	}
	n.vals[s.Name] = val
	return n.store(s.Field, c)
}

// sockets makes the sockets of specs: those there with the node's settings, and the others hidden.
func (n *node) sockets(specs []socketSpec) []*socket {
	var out []*socket
	shown := map[string]bool{}
	for i := range specs {
		if specs[i].shown(n.vals) {
			shown[specs[i].ID] = true
		}
	}
	done := map[string]bool{}
	for i := range specs {
		s := &specs[i]
		on := s.shown(n.vals)
		if done[s.ID] || shown[s.ID] && !on {
			continue
		}
		done[s.ID] = true
		sk := &socket{node: n, id: s.ID, name: s.Name, idname: s.Type, typ: typeOf(s.Type), available: on, multi: s.Multi, implicit: n.typ.implicit[s.ID]}
		for _, m := range s.Menu {
			id, _ := m[1].(float64)
			sk.menu = append(sk.menu, choice{fmt.Sprint(m[0]), id})
		}
		def := s.Default
		if name, ok := def.(string); ok && sk.typ == gn.TMenu {
			def = nil
			for _, m := range sk.menu {
				if m.name == name {
					def = m.id
				}
			}
		}
		sk.store(def)
		out = append(out, sk)
	}
	return out
}

// store gives the socket the value def, nil for zero: numbers, a string, or the record of a data-block.
func (s *socket) store(def any) {
	s.rec = item("bNodeSocket").str("identifier", s.id, 64).str("name", s.name, 64).str("idname", s.idname, 64).num("type", "short", float64(s.typ))
	flag := 0.0
	if !s.available {
		flag = 1 << 3
	}
	s.rec.num("flag", "short", flag)
	if v := valueRecord(s.typ, def); v != nil {
		s.rec.set("default_value", "void", pointTo{v})
	}
}

// valueRecord is the struct a value of type t is stored in, nil for a type without one.
func valueRecord(t gn.Type, def any) *record {
	i := kindOf(t)
	if i < 0 || kinds[i].store == "" {
		return nil
	}
	r := &record{typ: kinds[i].store}
	v := numbers(def)
	pad := func(n int, last float64) []float64 {
		out := make([]float64, n)
		if n == 4 {
			out[3] = last
		}
		copy(out, v)
		return out
	}
	switch t {
	case gn.TFloat:
		r.num("value", "float", pad(1, 0)[0])
	case gn.TInt, gn.TMenu:
		r.num("value", "int", pad(1, 0)[0])
	case gn.TBool:
		r.num("value", "char", pad(1, 0)[0])
	case gn.TVector:
		r.num("value", "float", pad(max(3, len(v)), 0)[:3]...)
	case gn.TColor:
		r.num("value", "float", pad(4, 1)...)
	case gn.TRotation:
		r.num("value_euler", "float", pad(3, 0)...)
	case gn.TIntVector:
		r.num("value", "int", pad(3, 0)...)
	case gn.TString:
		s, _ := def.(string)
		r.str("value", s, 1024)
	default:
		id, _ := def.(*record)
		r.set("value", map[gn.Type]string{gn.TObject: "Object", gn.TCollection: "Collection", gn.TMaterial: "Material", gn.TImage: "Image"}[t], pointTo{id})
	}
	return r
}

// lists reads the item lists of the node.
func (n *node) lists(ls []itemList) error {
	for _, l := range ls {
		y := deref(find(n.body, l.key))
		what := "node " + n.name + " " + l.key
		if y == nil {
			if l.first != nil {
				n.items[l.key] = []entry{{l.first.name, l.first.typ, gn.Point}}
			} else if l.typed != "" {
				for _, s := range n.typ.In {
					if strings.HasPrefix(s.ID, "Item_") && s.shown(n.vals) {
						n.items[l.key] = append(n.items[l.key], entry{name: s.Name, typ: typeOf(s.Type)})
					}
				}
			}
			continue
		}
		if l.typed != "" {
			t := gn.TNone
			for _, s := range n.typ.In {
				if strings.HasPrefix(s.ID, "Item_") && s.shown(n.vals) {
					t = typeOf(s.Type)
				}
			}
			if v, ok := number(y); ok && n.typ.ID == "GeometryNodeIndexSwitch" {
				if !whole(v) || v < 1 || v > 1024 {
					return n.fails(y, "%s is how many choices there are, from 1 to 1024", l.key)
				}
				for i := range int(v) {
					n.items[l.key] = append(n.items[l.key], entry{name: fmt.Sprint(i), typ: t})
				}
				continue
			}
			if y.Kind != yaml.SequenceNode || n.typ.ID == "GeometryNodeIndexSwitch" {
				if n.typ.ID == "GeometryNodeIndexSwitch" {
					return n.fails(y, "%s is how many choices there are", l.key)
				}
				return n.fails(y, "%s is a list of names, such as [Round, Square]", l.key)
			}
			for _, x := range y.Content {
				n.items[l.key] = append(n.items[l.key], entry{name: x.Value, typ: t})
			}
			continue
		}
		ps, err := pairs(y, what)
		if err != nil {
			return err
		}
		list := []entry{}
		for _, p := range ps {
			e := entry{name: p.name}
			ty := p.val
			if p.val.Kind == yaml.MappingNode {
				keys := []string{"type"}
				if l.domain != "" {
					keys = append(keys, "domain")
				}
				ks, err := pairs(p.val, what+" "+p.name, keys...)
				if err != nil {
					return err
				}
				ty = find(ks, "type")
				if d := find(ks, "domain"); d != nil {
					if e.domain, err = domainOf(d, what+" "+p.name); err != nil {
						return err
					}
				}
			}
			if e.typ, err = typeNamed(ty, what+" "+p.name); err != nil {
				return err
			}
			list = append(list, e)
		}
		n.items[l.key] = list
	}
	return nil
}

func domainOf(n *yaml.Node, what string) (gn.Domain, error) {
	var names []string
	for _, d := range domains {
		names = append(names, d.String())
		if n.Value == d.String() {
			return d, nil
		}
	}
	return 0, at(n, "%s domain is not %q; it is one of %s", what, n.Value, strings.Join(names, ", "))
}

// itemSockets gives n the sockets of its list l, in place of those the catalogue shows for its first items, and stores what the evaluator reads of them.
func (n *node) itemSockets(l itemList, items []entry) {
	drop := func(ss []*socket, id func(int) string) []*socket {
		if id == nil {
			return ss
		}
		prefix := strings.TrimSuffix(id(1), "_1") + "_"
		return slices.DeleteFunc(ss, func(s *socket) bool { return strings.HasPrefix(s.id, prefix) })
	}
	n.in, n.out = drop(n.in, l.in), drop(n.out, l.out)
	var stored []*record
	for i, e := range items {
		sk := func(id func(int) string, typ gn.Type) *socket {
			s := &socket{node: n, id: id(i), name: e.name, idname: kinds[kindOf(typ)].socket, typ: typ, available: true}
			s.store(nil)
			return s
		}
		if l.in != nil {
			n.in = append(n.in, sk(l.in, e.typ))
		}
		if l.out != nil {
			typ := e.typ
			if n.typ.ID == "GeometryNodeMenuSwitch" {
				typ = gn.TBool
			}
			n.out = append(n.out, sk(l.out, typ))
		}
		if l.elem != "" {
			stored = append(stored, (&record{typ: l.elem}).num("identifier", "int", float64(i)).num(l.domain, "short", float64(e.domain)))
		}
	}
	if n.typ.ID == "GeometryNodeMenuSwitch" {
		for _, s := range n.in {
			if s.id != "Menu" {
				continue
			}
			s.menu = nil
			for i, e := range items {
				s.menu = append(s.menu, choice{e.name, float64(i)})
			}
			s.store(0.0)
		}
	}
	if l.elem != "" {
		path := strings.TrimPrefix(strings.TrimPrefix(l.field, "storage"), ".")
		if path != "" {
			path += "."
		}
		// The catalogue counts the items of a new node.
		n.storage.at(path+"items_num", cell{ctype: "int", val: float64(len(items))})
		n.storage.at(path+"items", cell{ctype: l.elem, val: rowOf{stored}})
	}
}

// special reads the keys only some node types have.
func (t *tree) special(n *node) error {
	key := named[n.typ.ID]
	y := find(n.body, key)
	what := "node " + n.name + " " + key
	switch n.typ.ID {
	case "FunctionNodeInputString":
		s := ""
		if y != nil {
			var err error
			if s, err = textOf(y, what); err != nil {
				return err
			}
		}
		n.storage.set("string", "char", text{s})
	case "GeometryNodeInputMaterial", "GeometryNodeInputObject", "GeometryNodeInputCollection", "GeometryNodeInputImage":
		if y == nil {
			return n.fails(n.y, "%s needs %s: <name>", n.typ.Label, key)
		}
		id, err := t.c.data(y, typeOf(n.typ.Out[0].Type), what)
		if err != nil {
			return err
		}
		n.rec.set("id", "ID", pointTo{id})
	case "GeometryNodeGroup":
		g := find(n.body, "group")
		if g == nil {
			return n.fails(n.y, "a Group node needs group: <name from groups>")
		}
		var err error
		if n.group, err = t.c.group(g, g.Value); err != nil {
			return err
		}
		n.rec.set("id", "ID", pointTo{n.group.rec})
		for _, p := range n.group.inputs {
			s := &socket{node: n, id: p.id, name: p.name, idname: kinds[kindOf(p.typ)].socket, typ: p.typ, available: true, menu: p.menu, implicit: p.implicit}
			def, _ := t.c.portValue(p)
			s.store(def)
			n.in = append(n.in, s)
		}
		for _, p := range n.group.outputs {
			s := &socket{node: n, id: p.id, name: p.name, idname: kinds[kindOf(p.typ)].socket, typ: p.typ, available: true}
			s.store(nil)
			n.out = append(n.out, s)
		}
	case "NodeReroute":
		typ, err := typeNamed(find(n.body, "socket"), "node "+n.name+" socket")
		if err != nil {
			return err
		}
		for i, name := range []string{"Input", "Output"} {
			s := &socket{node: n, id: name, name: name, idname: kinds[kindOf(typ)].socket, typ: typ, available: true}
			s.store(nil)
			if i == 0 {
				n.in = []*socket{s}
			} else {
				n.out = []*socket{s}
			}
		}
	case "ShaderNodeValToRGB":
		return n.ramp(find(n.body, "ramp"))
	case "ShaderNodeFloatCurve", "ShaderNodeVectorCurve", "ShaderNodeRGBCurve":
		return n.curves(find(n.body, "curves"))
	}
	return nil
}

// data returns the data-block y names of type typ.
func (c *compiler) data(y *yaml.Node, typ gn.Type, what string) (*record, error) {
	if isNull(y) {
		return nil, nil
	}
	var in map[string]*record
	var names []string
	kind := kindName(typ) + "s"
	switch typ {
	case gn.TObject:
		in, names = c.objects, c.objectNames
	case gn.TCollection:
		in, names = c.collections, c.collectionNames
	case gn.TMaterial:
		in, names = c.materials, c.materialNames
	case gn.TImage:
		in, names = c.images, c.imageNames
	default:
		return nil, at(y, "%s: a graph file has no %s; leave it out", what, kind)
	}
	if r := in[y.Value]; r != nil && y.Kind == yaml.ScalarNode {
		return r, nil
	}
	return nil, at(y, "%s: there is no %s %q; %s", what, kindName(typ), y.Value, known(kind, names, y.Value))
}

// addZoneInput gives the input node of a zone the items its output node lists.
func (t *tree) addZoneInput(n *node) error {
	z, ok := zoneOf[n.typ.ID]
	if !ok {
		return nil
	}
	y := find(n.body, "zone")
	outLabel := catalogue()[z.out].Label
	if y == nil {
		return n.fails(n.y, "needs zone: <name of its %s node>", outLabel)
	}
	o := t.byName[y.Value]
	if o == nil || o.typ.ID != z.out {
		return n.fails(y, "zone names its %s node, and %q is not one", outLabel, y.Value)
	}
	if o.pair != nil {
		return n.fails(y, "%s already goes with %s", o.name, o.pair.name)
	}
	o.pair, n.pair = n, o
	n.storage.num("output_node_id", "int", float64(o.ident))
	for i, e := range o.items[z.key] {
		for k := range 2 {
			s := &socket{node: n, id: fmt.Sprintf("%s_%d", z.prefix, i), name: e.name, idname: kinds[kindOf(e.typ)].socket, typ: e.typ, available: true}
			s.store(nil)
			if k == 0 && z.in {
				n.in = append(n.in, s)
			} else if k == 1 {
				n.out = append(n.out, s)
			}
		}
	}
	return nil
}

// output returns the output the text ref names: node.Output, or node alone for its first; found is false when ref names no node.
func (t *tree) output(y *yaml.Node, ref string) (s *socket, found bool, err error) {
	name, out, cut := strings.Cut(ref, ".")
	name, out = strings.TrimSpace(name), strings.TrimSpace(out)
	n := t.byName[name]
	if name == inputNode {
		n = t.input
	}
	if n == nil {
		return nil, false, nil
	}
	var names []string
	var hits []*socket
	for _, s := range n.out {
		if !s.available {
			continue
		}
		label := s.name
		if s.id == out {
			return s, true, nil
		}
		for _, o := range n.out {
			if o != s && o.available && o.name == s.name {
				label = s.id
			}
		}
		names = append(names, label)
		if s.name == out {
			hits = append(hits, s)
		}
	}
	switch {
	case len(names) == 0 && n == t.input:
		return nil, true, at(y, "%q: the graph has no inputs", ref)
	case len(names) == 0:
		return nil, true, at(y, "%q: the node %s has no outputs", ref, name)
	case !cut && n != t.input:
		for _, s := range n.out {
			if s.available {
				return s, true, nil
			}
		}
	case len(hits) == 1:
		return hits[0], true, nil
	case len(hits) > 1:
		var ids []string
		for _, h := range hits {
			ids = append(ids, name+"."+h.id)
		}
		return nil, true, at(y, "%q: %s has several outputs of that name; write %s", ref, name, strings.Join(ids, " or "))
	}
	what := "node " + name
	if n == t.input {
		what = "the graph"
	}
	fix := "its outputs are " + strings.Join(names, ", ")
	if n == t.input {
		fix = "its inputs are " + strings.Join(names, ", ")
	}
	if near := formspec.Nearest(out, names); near != "" {
		fix = fmt.Sprintf("did you mean %q?", name+"."+near)
	}
	word := "output"
	if n == t.input {
		word = "input"
	}
	return nil, true, at(y, "%q: %s has no %s %q; %s", ref, what, word, out, fix)
}

// link links the output ref names into input s.
func (t *tree) link(s *socket, y *yaml.Node, what string) error {
	from, found, err := t.output(y, y.Value)
	if err != nil {
		return err
	}
	if !found {
		name, _, _ := strings.Cut(y.Value, ".")
		names := []string{inputNode}
		for _, n := range t.nodes {
			names = append(names, n.name)
		}
		fix := "a link is node.Output"
		if near := formspec.Nearest(name, names); near != "" {
			fix = fmt.Sprintf("did you mean %q?", near)
		}
		return at(y, "%s: there is no node %q; %s", what, name, fix)
	}
	if !gn.CanConvert(from.typ, s.typ) {
		return at(y, "%s takes a %s, and %s is a %s", what, kindName(s.typ), y.Value, kindName(from.typ))
	}
	s.from = append(s.from, from)
	return nil
}

// readInputsOf reads what in: gives the inputs of n.
func (t *tree) readInputsOf(n *node) {
	y := deref(find(n.body, "in"))
	if y == nil {
		return
	}
	var there []*socket
	var names []string
	for _, s := range n.in {
		if !s.available {
			continue
		}
		there = append(there, s)
		label := s.name
		for _, o := range n.in {
			if o != s && o.available && o.name == s.name {
				label = s.id
			}
		}
		names = append(names, label)
	}
	if y.Kind != yaml.MappingNode {
		// One value, or one per input in their order.
		vals := []*yaml.Node{y}
		if y.Kind == yaml.SequenceNode {
			vals = y.Content
		}
		if len(vals) > len(there) {
			t.c.fail(n.fails(y, "in lists %d values, and %s has %d inputs: %s", len(vals), n.typ.Label, len(there), strings.Join(names, ", ")))
			return
		}
		for i, v := range vals {
			t.c.fail(t.give(there[i], deref(v), n.name+"."+names[i]))
		}
		return
	}
	ps, err := pairs(y, "node "+n.name+" in")
	if err != nil {
		t.c.fail(err)
		return
	}
	for _, p := range ps {
		var hits []*socket
		for i, s := range there {
			if s.id == p.name || names[i] == p.name {
				hits = []*socket{s}
				break
			}
			if s.name == p.name {
				hits = append(hits, s)
			}
		}
		switch len(hits) {
		case 1:
			t.c.fail(t.give(hits[0], p.val, n.name+"."+p.name))
		case 0:
			fix := "it has " + strings.Join(names, ", ")
			if len(names) == 0 {
				fix = "it has none"
			} else if near := formspec.Nearest(p.name, names); near != "" {
				fix = fmt.Sprintf("did you mean %q?", near)
			}
			for _, s := range n.in {
				if s.name == p.name || s.id == p.name {
					fix = fmt.Sprintf("that one is there only with other settings; now %s", fix)
					break
				}
			}
			t.c.fail(n.fails(p.key, "%s has no input %q; %s", n.typ.Label, p.name, fix))
		default:
			var ids []string
			for _, h := range hits {
				ids = append(ids, h.id)
			}
			t.c.fail(n.fails(p.key, "%s has several inputs called %s; name them %s, or give in: as a list in their order", n.typ.Label, p.name, strings.Join(ids, ", ")))
		}
	}
}

// give links or sets input s to y.
func (t *tree) give(s *socket, y *yaml.Node, what string) error {
	if isNull(y) {
		return nil
	}
	if s.multi && y.Kind == yaml.SequenceNode {
		for _, x := range y.Content {
			if err := t.link(s, deref(x), what); err != nil {
				return err
			}
		}
		return nil
	}
	if y.Kind == yaml.MappingNode && len(y.Content) == 2 && y.Content[0].Value == "link" {
		return t.link(s, deref(y.Content[1]), what)
	}
	if isText(y) {
		linked := true
		switch s.typ {
		case gn.TString, gn.TMenu, gn.TObject, gn.TCollection, gn.TMaterial, gn.TImage:
			// These read a plain text as their value, unless it names an output.
			_, found, err := t.output(y, y.Value)
			linked = found && err == nil && (strings.Contains(y.Value, ".") || s.typ != gn.TString && s.typ != gn.TMenu && t.c.names(s.typ)[y.Value] == nil)
			if found && err != nil && strings.Contains(y.Value, ".") && s.typ != gn.TString {
				return err
			}
		case gn.TColor:
			linked = !strings.HasPrefix(y.Value, "#")
		}
		if _, found, _ := t.output(y, y.Value); linked && !found {
			// A number may be written as an expression, such as pi/4.
			if _, ok := number(y); ok {
				linked = false
			}
		}
		if linked {
			return t.link(s, y, what)
		}
	}
	v, err := t.c.value(s.typ, s.menu, y, what)
	if err != nil {
		return err
	}
	if s.implicit != 0 {
		// The input reads a field by itself and takes a value only from a node, so the value gets one.
		from := t.constant(s.typ, numbers(v))
		if from == nil {
			return at(y, "%s reads the %s by itself and takes only a link such as node.Output", what, strings.ReplaceAll(implicitName(s.implicit), "_", " "))
		}
		s.from = append(s.from, from)
		return nil
	}
	s.store(v)
	return nil
}

// constants are the node type and the field that hold a value of a type.
var constants = map[gn.Type]struct{ id, field, ctype string }{
	gn.TVector: {"FunctionNodeInputVector", "storage.vector", "float"}, gn.TInt: {"FunctionNodeInputInt", "storage.integer", "int"}, gn.TRotation: {"FunctionNodeInputRotation", "storage.rotation_euler", "float"}, gn.TFloat: {"ShaderNodeValue", "", ""},
}

// constant adds a node that gives the value v of type typ and returns its output, nil for a type without one.
func (t *tree) constant(typ gn.Type, v []float64) *socket {
	k, ok := constants[typ]
	if !ok {
		return nil
	}
	n := &node{typ: catalogue()[k.id], ident: t.c.nextID()}
	n.name = fmt.Sprintf("constant %d", n.ident)
	n.rec = item("bNode").str("name", n.name, 64).str("idname", n.typ.ID, 64).num("identifier", "int", float64(n.ident))
	if n.typ.Storage != "" {
		n.storage = &record{typ: n.typ.Storage}
		n.rec.set("storage", "void", pointTo{n.storage})
	}
	n.out = n.sockets(n.typ.Out)
	if k.field == "" {
		n.out[0].store(v)
	} else {
		c := cell{ctype: k.ctype, val: v[0]}
		if typ == gn.TVector {
			c.val = append(slices.Clone(v), 0)
		} else if typ == gn.TRotation {
			c.val = v
		}
		if n.store(k.field, c) != nil {
			return nil
		}
	}
	t.nodes = append(t.nodes, n)
	return n.out[0]
}

func (c *compiler) names(t gn.Type) map[string]*record {
	switch t {
	case gn.TObject:
		return c.objects
	case gn.TCollection:
		return c.collections
	case gn.TMaterial:
		return c.materials
	case gn.TImage:
		return c.images
	}
	return nil
}

// value reads a value of type typ from y.
func (c *compiler) value(typ gn.Type, menu []choice, y *yaml.Node, what string) (any, error) {
	k := 1.0
	if y.Kind == yaml.MappingNode {
		ps, err := pairs(y, what)
		if err != nil {
			return nil, err
		}
		if len(ps) != 1 || ps[0].name != "value" && ps[0].name != "deg" {
			return nil, at(y, "%s is a value, a link such as node.Output, {value: ...}, {link: ...} or {deg: ...}", what)
		}
		y = ps[0].val
		if ps[0].name == "deg" {
			if typ != gn.TFloat && typ != gn.TVector && typ != gn.TRotation {
				return nil, at(y, "%s is a %s, not an angle", what, kindName(typ))
			}
			k = math.Pi / 180
		}
	}
	scaled := func(v []float64, err error) (any, error) {
		for i := range v {
			v[i] *= k
		}
		return v, err
	}
	switch typ {
	case gn.TFloat:
		return scaled(numbersOf(y, 1, 1, what))
	case gn.TVector, gn.TRotation:
		v, err := numbersOf(y, 2, 3, what)
		if len(v) == 1 {
			v = []float64{v[0], v[0], v[0]}
		}
		return scaled(v, err)
	case gn.TInt, gn.TIntVector:
		n := 1
		if typ == gn.TIntVector {
			n = 3
		}
		v, err := numbersOf(y, n, n, what)
		for _, x := range v {
			if !whole(x) {
				return nil, at(y, "%s takes a whole number, not %s", what, y.Value)
			}
		}
		if n == 3 && len(v) == 1 {
			v = []float64{v[0], v[0], v[0]}
		}
		return v, err
	case gn.TBool:
		return boolOf(y, what)
	case gn.TColor:
		return colorOf(y, what)
	case gn.TString:
		s, err := textOf(y, what)
		if len(s) > 1023 {
			return nil, at(y, "%s is longer than 1023 bytes", what)
		}
		return s, err
	case gn.TMenu:
		var names []string
		for _, m := range menu {
			if m.name == y.Value || y.Tag == "!!int" && fmt.Sprint(m.id) == y.Value {
				return m.id, nil
			}
			names = append(names, m.name)
		}
		if v, ok := number(y); ok && menu == nil && whole(v) {
			return v, nil
		}
		if menu == nil {
			return nil, at(y, "%s: the choices of this menu are not known here; give the input items: [...]", what)
		}
		return nil, at(y, "%s is not %q; it is one of %s", what, y.Value, strings.Join(names, ", "))
	case gn.TObject, gn.TCollection, gn.TMaterial, gn.TImage:
		return c.data(y, typ, what)
	}
	return nil, at(y, "%s takes a %s, which only a link such as node.Output can give", what, kindName(typ))
}

// portValue returns the default of input p.
func (c *compiler) portValue(p *port) (any, error) {
	if isNull(p.def) {
		return nil, nil
	}
	return c.value(p.typ, p.menu, p.def, "input "+p.name)
}

// readOutputs reads output: one link for the geometry, or a mapping of named outputs.
func (t *tree) readOutputs(y *yaml.Node) {
	c := t.c
	if isNull(y) {
		c.fail(at(y, "%s needs output: <node.Output>, the geometry it makes", t.what()))
		return
	}
	t.addOutputs(y)
	if len(c.errs) == 0 && t.top && !slices.ContainsFunc(t.outputs, func(p *port) bool { return p.typ == gn.TGeometry }) {
		c.fail(at(y, "the graph has no geometry output"))
	}
}

func (t *tree) what() string {
	if t.top {
		return "the graph"
	}
	return "group " + t.name
}

// addOutputs makes the outputs y lists.
func (t *tree) addOutputs(y *yaml.Node) {
	c := t.c
	out := &node{name: "Group Output", typ: &nodeType{ID: "NodeGroupOutput"}}
	add := func(p *port, from *yaml.Node) error {
		what := "output " + p.name
		s := &socket{node: out, name: p.name, available: true, typ: p.typ}
		if from != nil {
			if p.typ == gn.TNone {
				src, found, err := t.output(from, from.Value)
				if err != nil {
					return err
				}
				if found {
					s.typ = src.typ
				} else {
					s.typ = gn.TGeometry
				}
			}
			if err := t.link(s, from, what); err != nil {
				return err
			}
		}
		if s.typ == gn.TNone {
			return at(y, "%s needs from: <node.Output>, or a type", what)
		}
		p.typ, p.id = s.typ, fmt.Sprintf("Socket_%d", c.nextID())
		s.id, s.idname = p.id, kinds[kindOf(p.typ)].socket
		var def any
		if p.def != nil {
			var err error
			if def, err = c.value(p.typ, nil, p.def, what); err != nil {
				return err
			}
		}
		s.store(def)
		out.in = append(out.in, s)
		t.outputs = append(t.outputs, p)
		return nil
	}
	if y.Kind == yaml.ScalarNode {
		c.fail(add(&port{name: "Geometry", typ: gn.TNone}, y))
	} else {
		ps, err := pairs(y, "output")
		c.fail(err)
		for _, p := range ps {
			pt := &port{name: p.name, typ: gn.TNone, y: p.val}
			from := p.val
			if p.val.Kind == yaml.MappingNode {
				what := "output " + p.name
				ks, err := pairs(p.val, what, outputKeys...)
				if err != nil {
					c.fail(err)
					continue
				}
				from, pt.def = find(ks, "from"), find(ks, "value")
				if ty := find(ks, "type"); ty != nil {
					if pt.typ, err = typeNamed(ty, what); err != nil {
						c.fail(err)
						continue
					}
				}
				if a := find(ks, "attribute"); a != nil {
					pt.attribute = a.Value
				}
				if d := find(ks, "domain"); d != nil {
					if pt.domain, err = domainOf(d, what); err != nil {
						c.fail(err)
						continue
					}
				}
			}
			c.fail(add(pt, from))
		}
	}
	t.outNode = out
}

// all returns the nodes of the tree with its input and output nodes.
func (t *tree) all() []*node {
	return append([]*node{t.input}, append(slices.Clone(t.nodes), t.outNode)...)
}

// checkCycles reports links that go round in a circle, which nothing can evaluate.
func (t *tree) checkCycles() error {
	state := map[*node]int{}
	var walk func(n *node, path []string) error
	walk = func(n *node, path []string) error {
		path = append(path, n.name)
		switch state[n] {
		case 1:
			i := slices.Index(path, n.name)
			return at(n.y, "the links go round in a circle: %s", strings.Join(reversed(path[i:]), " -> "))
		case 2:
			return nil
		}
		state[n] = 1
		for _, s := range n.in {
			for _, f := range s.from {
				if err := walk(f.node, path); err != nil {
					return err
				}
			}
		}
		state[n] = 2
		return nil
	}
	for _, n := range t.all() {
		if err := walk(n, nil); err != nil {
			return err
		}
	}
	return nil
}

func reversed(s []string) []string {
	s = slices.Clone(s)
	slices.Reverse(s)
	return s
}

// unused warns of nodes nothing that is put out depends on.
func (t *tree) unused() {
	used := map[*node]bool{}
	var walk func(n *node)
	walk = func(n *node) {
		if n == nil || used[n] {
			return
		}
		used[n] = true
		for _, s := range n.in {
			for _, f := range s.from {
				walk(f.node)
			}
		}
		walk(n.pair)
	}
	walk(t.outNode)
	for _, n := range t.nodes {
		if !used[n] {
			t.c.warnings = append(t.c.warnings, fmt.Sprintf("the node %s of %s is not linked to its output and does nothing", n.name, t.what()))
		}
	}
}

// emit writes the tree's record.
func (t *tree) emit() {
	c := t.c
	for _, n := range t.all() {
		if n.rec == nil {
			n.rec = item("bNode").str("name", n.typ.Label, 64).str("idname", n.typ.ID, 64)
			if n == t.outNode {
				// The active output node.
				n.rec.num("flag", "int", 1<<6)
			}
		}
		for _, s := range n.out {
			if s.rec == nil {
				s.store(nil)
			}
		}
	}
	// A menu that only passes a choice on takes the choices of the socket it is linked to.
	for _, n := range t.all() {
		for _, s := range n.in {
			for _, f := range s.from {
				if f.typ != gn.TMenu || s.menu == nil {
					continue
				}
				if f.node.typ.ID == "FunctionNodeInputMenu" {
					f.menu = s.menu
				}
				if f.node != t.input {
					continue
				}
				for _, p := range t.inputs {
					if p.id == f.id && p.menu == nil {
						p.menu = s.menu
					}
				}
			}
		}
	}
	var nodes, links []*record
	for _, n := range t.all() {
		list := func(ss []*socket) listOf {
			var recs []*record
			for _, s := range ss {
				recs = append(recs, s.rec)
			}
			return listOf{recs}
		}
		n.rec.set("inputs", "", list(n.in)).set("outputs", "", list(n.out))
		if n.typ.ID == "ShaderNodeValue" || n.typ.ID == "ShaderNodeRGB" {
			key := named[n.typ.ID]
			if y := find(n.body, key); y != nil {
				v, err := c.value(n.out[0].typ, nil, y, "node "+n.name+" "+key)
				c.fail(err)
				n.out[0].rec.at("default_value", cell{ctype: "void", val: pointTo{valueRecord(n.out[0].typ, v)}})
			}
		}
		if n.typ.ID == "FunctionNodeInputMenu" {
			if y := find(n.body, "value"); y != nil {
				v, err := c.value(gn.TMenu, n.out[0].menu, y, "node "+n.name+" value")
				c.fail(err)
				if id, ok := v.(float64); ok {
					n.storage.num("value", "int", id)
				}
			}
		}
		nodes = append(nodes, n.rec)
		for _, s := range n.in {
			for i, f := range s.from {
				links = append(links, item("bNodeLink").set("fromnode", "bNode", pointTo{f.node.rec}).set("tonode", "bNode", pointTo{n.rec}).set("fromsock", "bNodeSocket", pointTo{f.rec}).set("tosock", "bNodeSocket", pointTo{s.rec}).num("flag", "int", 0).num("multi_input_socket_index", "int", float64(len(s.from)-1-i)))
			}
		}
	}
	var ports []*record
	for _, out := range []bool{true, false} {
		list, flag := t.inputs, 1.0
		if out {
			list, flag = t.outputs, 2
		}
		for _, p := range list {
			var def any
			if !out {
				var err error
				def, err = c.portValue(p)
				c.fail(err)
			}
			head := (&record{typ: "bNodeTreeInterfaceItem"}).num("item_type", "int", 1)
			r := (&record{typ: "bNodeTreeInterfaceSocket"}).set("item", "bNodeTreeInterfaceItem", inside{head})
			r.set("identifier", "char", text{p.id}).set("name", "char", text{p.name}).set("socket_type", "char", text{kinds[kindOf(p.typ)].socket})
			r.num("flag", "int", flag).num("attribute_domain", "short", float64(p.domain)).num("default_input", "short", float64(p.implicit))
			if v := valueRecord(p.typ, def); v != nil {
				r.set("socket_data", "void", pointTo{v})
			}
			ports = append(ports, r)
		}
	}
	panel := (&record{typ: "bNodeTreeInterfacePanel"}).set("items_array", "bNodeTreeInterfaceItem", pointersTo{ports}).num("items_num", "int", float64(len(ports)))
	t.rec.set("nodes", "", listOf{nodes}).set("links", "", listOf{links}).set("tree_interface", "", inside{(&record{typ: "bNodeTreeInterface"}).set("root_panel", "", inside{panel})})
}

// scene returns the ID records of the file: the object the tree runs on, and the scene that shows it.
func (c *compiler) scene(t *tree) []*record {
	var props []*record
	for _, p := range slices.Concat(t.inputs, t.outputs) {
		if p.attribute == "" {
			continue
		}
		// Type 10 is a boolean and 0 a string.
		use := (&record{typ: "IDPropertyData"}).set("pointer", "void", pointTo{}).set("group", "", listOf{}).num("val", "int", 1).num("val2", "int", 0)
		props = append(props, item("IDProperty").num("type", "char", 10).num("subtype", "char", 0).str("name", p.id+"_use_attribute", 64).set("data", "", inside{use}).num("len", "int", 0))
		data := (&record{typ: "IDPropertyData"}).set("pointer", "void", text{p.attribute}).set("group", "", listOf{}).num("val", "int", 0).num("val2", "int", 0)
		props = append(props, item("IDProperty").num("type", "char", 0).num("subtype", "char", 0).str("name", p.id+"_attribute_name", 64).set("data", "", inside{data}).num("len", "int", float64(len(p.attribute)+1)))
	}
	// Type 6 is a group.
	all := item("IDProperty").num("type", "char", 6).str("name", "settings", 64).set("data", "", inside{(&record{typ: "IDPropertyData"}).set("group", "", listOf{props})}).num("len", "int", float64(len(props)))
	head := item("ModifierData").num("type", "int", 57).num("mode", "int", 3).str("name", "GeometryNodes", 64)
	mod := (&record{typ: "NodesModifierData"}).set("modifier", "", inside{head}).set("node_group", "bNodeTree", pointTo{t.rec}).set("settings", "", inside{(&record{typ: "NodesModifierSettings"}).set("properties", "IDProperty", pointTo{all})})
	mats := make([]*record, 0, len(c.materialNames))
	for _, name := range c.materialNames {
		mats = append(mats, c.materials[name])
	}
	mesh := meshID(ObjectName).set("mat", "Material", pointersTo{mats}).num("totcol", "short", float64(len(mats)))
	ob := objectID(ObjectName, objectMesh).num("loc", "float", 0, 0, 0).num("rot", "float", 0, 0, 0).num("scale", "float", 1, 1, 1).set("data", "Mesh", pointTo{mesh}).set("modifiers", "", listOf{[]*record{mod}})
	col := newID("Collection", "GR", "Scene Collection").set("gobject", "", listOf{[]*record{item("CollectionObject").set("ob", "Object", pointTo{ob})}}).set("children", "", listOf{}).num("flag", "short", 0)
	r := (&record{typ: "RenderData"}).num("frs_sec", "short", 24).num("frs_sec_base", "float", 1).num("sfra", "int", 1).num("efra", "int", 250).num("cfra", "int", float64(c.opts.Frame)).num("subframe", "float", 0).num("xsch", "int", 1920).num("ysch", "int", 1080).num("xasp", "float", 1).num("yasp", "float", 1)
	sc := newID("Scene", "SC", "Scene").set("r", "", inside{r}).set("master_collection", "Collection", pointTo{col})
	glob := (&record{typ: "FileGlobal", code: "GLOB"}).set("curscene", "Scene", pointTo{sc})
	roots := []*record{glob, sc}
	for _, name := range c.objectNames {
		roots = append(roots, c.objects[name])
	}
	return roots
}
