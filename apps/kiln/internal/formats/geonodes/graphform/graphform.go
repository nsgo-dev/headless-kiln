// Package graphform describes the node graph files package geonodes compiles. It is apart from geonodes so that kiln spec and kiln schema can describe the format without the evaluator.
package graphform

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"

// Types are the names of the socket types, Reads what an input may read when nothing is given to it, and Domains the attribute domains, as package geonodes reads them.
var (
	Types   = []string{"geometry", "float", "int", "bool", "vector", "color", "rotation", "string", "menu", "object", "collection", "material", "image", "int_vector", "matrix", "bundle", "closure", "font", "sound"}
	Reads   = []string{"index", "id_or_index", "normal", "position", "instance_transform", "handle_left", "handle_right"}
	Domains = []string{"point", "edge", "face", "corner", "curve", "instance", "layer"}
)

// Format describes the graph file kiln meshnodes runs, for kiln spec geonodes.
func Format() (*formspec.Format, error) {
	s := formspec.Str
	input := &formspec.Object{Name: "Input", Doc: "Or its type alone.", Fields: []formspec.Field{
		formspec.Key("type", formspec.Enum(Types...)).Req(),
		formspec.Key("default", formspec.Any()),
		formspec.Key("items", formspec.List(s())).Note("a menu's choices"),
		formspec.Key("reads", formspec.Enum(Reads...)).Note("what it is without a value"),
		formspec.Key("attribute", s()).Note("mesh attribute it reads instead of a value"),
	}}
	output := &formspec.Object{Name: "Output", Fields: []formspec.Field{
		formspec.Key("from", s()).Note("node.Output"),
		formspec.Key("type", formspec.Enum(Types...)).Note("default: that of from"),
		formspec.Key("attribute", s()).Note("stores the value on the mesh by this name"),
		formspec.Key("domain", formspec.Enum(Domains...)).Def("point").Note("of attribute"),
		formspec.Key("value", formspec.Any()).Note("without from"),
	}}
	inputs := func() *formspec.Type {
		return formspec.Map(formspec.AnyOf(formspec.Enum(Types...), formspec.Ref(input)))
	}
	outputs := func() *formspec.Type {
		return formspec.AnyOf(s(), formspec.Map(formspec.AnyOf(s(), formspec.Ref(output))))
	}
	nodes := func() *formspec.Type {
		return formspec.Map(formspec.AnyOf(s(), formspec.Map(formspec.Any()))).Labeled("{name:Node}")
	}
	group := &formspec.Object{Name: "Group", Fields: []formspec.Field{
		formspec.Key("inputs", inputs()), formspec.Key("output", outputs()).Req(), formspec.Key("nodes", nodes()),
	}}
	color := func() *formspec.Type {
		return formspec.AnyOf(s(), formspec.List(formspec.Num())).Labeled("color")
	}
	place := func() *formspec.Type {
		return formspec.AnyOf(formspec.Num(), formspec.Vec(formspec.Num(), 3), formspec.Map(formspec.Any())).Labeled("vector")
	}
	material := &formspec.Object{Name: "Material", Doc: "Or its color alone.", Fields: []formspec.Field{
		formspec.Key("color", color()), formspec.Key("metallic", formspec.Num()).Def("0"), formspec.Key("roughness", formspec.Num()).Def("0.5"),
	}}
	object := &formspec.Object{Name: "Object", Doc: "Or its model alone.", Fields: []formspec.Field{
		formspec.Key("model", s()).Note("model file relative to the graph; none is an empty"),
		formspec.Key("location", formspec.Vec(formspec.Num(), 3)), formspec.Key("rotation", place()).In("rad"), formspec.Key("scale", place()),
	}}
	image := &formspec.Object{Name: "Image", Doc: "Or its file alone.", Fields: []formspec.Field{
		formspec.Key("file", s()).Req(), formspec.Key("data", formspec.Bool()).Note("numbers rather than colours"),
	}}
	collection := &formspec.Object{Name: "Collection", Doc: "Or its members alone.", Fields: []formspec.Field{
		formspec.Key("objects", formspec.List(s())).Req().Note("names from objects and collections"),
		formspec.Key("offset", place()).Note("point it is placed by"),
	}}
	root := &formspec.Object{Name: "Graph", Fields: []formspec.Field{
		formspec.Key("inputs", inputs()).Note("read by nodes as input.<name>, set with -set; a geometry input is the model"),
		formspec.Key("output", outputs()).Req().Note("node.Output of the geometry, or several by name"),
		formspec.Key("nodes", nodes()),
		formspec.Key("groups", formspec.Map(formspec.Ref(group))).Note("graphs a node of type Group runs, with group: <name>"),
		formspec.Key("materials", formspec.Map(formspec.AnyOf(color(), formspec.Ref(material)))),
		formspec.Key("objects", formspec.Map(formspec.AnyOf(s(), formspec.Ref(object)))),
		formspec.Key("collections", formspec.Map(formspec.AnyOf(formspec.List(s()), formspec.Ref(collection)))),
		formspec.Key("images", formspec.Map(formspec.AnyOf(s(), formspec.Ref(image)))),
	}}
	return &formspec.Format{
		Name:  "geonodes",
		Title: "kiln geonodes: *.geonodes.yaml node graphs that make and edit meshes as Blender's Geometry Nodes do; run with kiln meshnodes <file> [model] -o out.glb, get one out of a .blend with kiln meshnodes -from scene.blend",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. Metres and radians, +Z up as in Blender: a model is turned on its way in and out.",
			"Node: {type, in, muted, <setting>: <value>}, or its type alone. Types are Blender's names (Set Position); kiln meshnodes -nodes <word> finds them, -nodes \"<type>\" lists its settings and sockets.",
			"in: {<Input>: value or link}, or a list in the inputs' order. A link is node.Output, or node for its first output; a list links several into Join Geometry.",
			"Values: numbers and expressions such as pi/4, [x, y, z] or one number for all three, {deg: 30}, '#rrggbb', true, names from materials, objects, collections and images. {value: text} is never a link.",
			"The model: UV map " + `"UVMap", colours "Color", a joint's weights under its name, custom attributes under theirs; its materials by name. Attributes named _LIKE_THIS are written to the glTF.`,
			"Zones (Repeat, Simulation, For Each Geometry Element, Closure): items on the output node, zone: <output node> on the input node. Capture Attribute and other nodes that grow sockets: items: {name: type}.",
		},
		Root:    root,
		Example: example,
	}, nil
}

const example = `inputs:
  stones: {type: int, default: 12}
  radius: {type: float, default: 2}
materials:
  rock: {color: '#8d8a80', roughness: 0.9}
nodes:
  ring: {type: Mesh Circle, in: {Vertices: input.stones, Radius: input.radius}}
  block: {type: Cube, in: {Size: [0.5, 0.35, 1.1]}}
  painted: {type: Set Material, in: {Geometry: block, Material: rock}}
  lean: {type: Random Value, data_type: FLOAT_VECTOR, in: {Min: {deg: [-8, -8, 0]}, Max: {deg: [8, 8, 360]}}}
  size: {type: Random Value, in: {Min: 0.7, Max: 1.2, Seed: 1}}
  place: {type: Instance on Points, in: {Points: ring, Instance: painted, Rotation: lean, Scale: size}}
output: place
`
