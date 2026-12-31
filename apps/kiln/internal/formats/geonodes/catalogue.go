package geonodes

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

//go:embed nodes.json
var nodesJSON []byte

// nodeType is one node type of Blender 5.2 as testdata/gen/make_catalogue.py lists it through Blender's Python API: its settings with the field of the file each is stored in, and its sockets.
type nodeType struct {
	ID      string           `json:"id"`
	Label   string           `json:"label"`
	Storage string           `json:"storage"`
	Fields  map[string][]any `json:"fields"`
	Props   []setting        `json:"props"`
	In      []socketSpec     `json:"in"`
	Out     []socketSpec     `json:"out"`
	// runs says kiln evaluates the node.
	runs bool
	// implicit names what the inputs read that read more than their own value when nothing is linked to them.
	implicit map[string]gn.Implicit
}

// setting is one setting of a node type.
type setting struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Default any      `json:"default"`
	Field   string   `json:"field"`
	CType   string   `json:"ctype"`
	Count   int      `json:"count"`
	Values  [][2]any `json:"values"`
	Off     float64  `json:"off"`
	On      float64  `json:"on"`
}

// socketSpec is one input or output of a node type. A socket whose type follows a setting is listed once per type, each with When.
type socketSpec struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Multi   bool     `json:"multi"`
	Default any      `json:"default"`
	Menu    [][2]any `json:"menu"`
	// When lists the settings the socket is there with: any of the entries, each all of its settings at one of the values named.
	When []map[string][]any `json:"when"`
	// Never is a socket only another node's setting brings out.
	Never bool `json:"never"`
}

var catalogue = sync.OnceValue(func() map[string]*nodeType {
	var list []*nodeType
	if err := json.Unmarshal(nodesJSON, &list); err != nil {
		panic(fmt.Sprintf("geonodes: nodes.json: %v", err))
	}
	reg := blendgeo.Nodes()
	out := make(map[string]*nodeType, len(list))
	for _, t := range list {
		if def, ok := reg[t.ID]; ok {
			t.runs, t.implicit = true, def.Implicit
		}
		// The evaluator itself runs these.
		switch t.ID {
		case "NodeReroute", "GeometryNodeGroup", "NodeClosureInput", "GeometryNodeRepeatInput", "GeometryNodeSimulationInput", "GeometryNodeForeachGeometryElementInput":
			t.runs = true
		case "NodeGroupInput", "NodeGroupOutput":
			t.runs = false
		}
		out[t.ID] = t
	}
	return out
})

// short is a node type's idname without its prefix, such as SetPosition.
func short(id string) string {
	for _, p := range []string{"GeometryNode", "FunctionNode", "ShaderNode", "Node"} {
		if s, ok := strings.CutPrefix(id, p); ok {
			return s
		}
	}
	return id
}

// plain is name in lower case with nothing but letters and digits, by which node types are found.
func plain(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return -1
	}, name)
}

// typeIndex maps each name a node type goes by, plain, to the type: its label, its idname and its idname without the prefix, in that order.
var typeIndex = sync.OnceValue(func() map[string]*nodeType {
	out := map[string]*nodeType{}
	list := sortedTypes()
	for _, name := range []func(t *nodeType) string{
		func(t *nodeType) string { return t.Label },
		func(t *nodeType) string { return t.ID },
		func(t *nodeType) string { return short(t.ID) },
	} {
		for _, t := range list {
			if k := plain(name(t)); out[k] == nil {
				out[k] = t
			}
		}
	}
	return out
})

func sortedTypes() []*nodeType {
	cat := catalogue()
	list := make([]*nodeType, 0, len(cat))
	for _, t := range cat {
		list = append(list, t)
	}
	slices.SortFunc(list, func(a, b *nodeType) int { return strings.Compare(a.ID, b.ID) })
	return list
}

// findType returns the node type name names, or an error that names the nearest.
func findType(name string) (*nodeType, error) {
	t := typeIndex()[plain(name)]
	switch {
	case t == nil:
		var labels []string
		for _, x := range sortedTypes() {
			if x.runs {
				labels = append(labels, x.Label)
			}
		}
		near := ""
		if n := formspec.Nearest(name, labels); n != "" {
			near = fmt.Sprintf("; did you mean %q?", n)
		}
		return nil, fmt.Errorf("there is no node type %q%s (kiln meshnodes -nodes <word> searches them)", name, near)
	case t.ID == "NodeGroupInput":
		return nil, fmt.Errorf("a graph reads its inputs as input.<name>, without a %s node", t.Label)
	case t.ID == "NodeGroupOutput":
		return nil, fmt.Errorf("a graph names its results under output, without a %s node", t.Label)
	case !t.runs:
		return nil, fmt.Errorf("kiln does not evaluate the node %s", t.Label)
	}
	return t, nil
}

// setting returns the setting called name.
func (t *nodeType) setting(name string) *setting {
	for i := range t.Props {
		if t.Props[i].Name == name {
			return &t.Props[i]
		}
	}
	return nil
}

// shown reports whether a socket is there with the settings vals.
func (s *socketSpec) shown(vals map[string]any) bool {
	if len(s.When) == 0 {
		return true
	}
	return slices.ContainsFunc(s.When, func(all map[string][]any) bool {
		for name, values := range all {
			if !slices.Contains(values, vals[name]) {
				return false
			}
		}
		return true
	})
}

// names returns the values an enum setting takes, or those a flags setting takes any of.
func (s *setting) names() []string {
	out := make([]string, 0, len(s.Values))
	for _, v := range s.Values {
		out = append(out, fmt.Sprint(v[0]))
	}
	return out
}

// numbers returns a JSON number or list of them as floats.
func numbers(v any) []float64 {
	switch v := v.(type) {
	case float64:
		return []float64{v}
	case bool:
		if v {
			return []float64{1}
		}
		return []float64{0}
	case []any:
		var out []float64
		for _, x := range v {
			out = append(out, numbers(x)...)
		}
		return out
	case []float64:
		return v
	}
	return nil
}

// kinds are the socket types of a graph with the name each has in a file and the struct its value is stored in.
var kinds = []struct {
	typ  gn.Type
	name string
	// socket is the socket's idname, store the struct of its value.
	socket, store string
	doc           string
}{
	{gn.TGeometry, "geometry", "NodeSocketGeometry", "", "a mesh, curves, points and instances"},
	{gn.TFloat, "float", "NodeSocketFloat", "bNodeSocketValueFloat", "a number"},
	{gn.TInt, "int", "NodeSocketInt", "bNodeSocketValueInt", "a whole number"},
	{gn.TBool, "bool", "NodeSocketBool", "bNodeSocketValueBoolean", "true or false"},
	{gn.TVector, "vector", "NodeSocketVector", "bNodeSocketValueVector", "[x, y, z], or one number for all three"},
	{gn.TColor, "color", "NodeSocketColor", "bNodeSocketValueRGBA", "#rrggbb as seen, or linear [r, g, b] or [r, g, b, a]"},
	{gn.TRotation, "rotation", "NodeSocketRotation", "bNodeSocketValueRotation", "[x, y, z] in radians, or {deg: [x, y, z]}"},
	{gn.TString, "string", "NodeSocketString", "bNodeSocketValueString", "text"},
	{gn.TMenu, "menu", "NodeSocketMenu", "bNodeSocketValueMenu", "one of the socket's choices"},
	{gn.TObject, "object", "NodeSocketObject", "bNodeSocketValueObject", "a name from objects"},
	{gn.TCollection, "collection", "NodeSocketCollection", "bNodeSocketValueCollection", "a name from collections"},
	{gn.TMaterial, "material", "NodeSocketMaterial", "bNodeSocketValueMaterial", "a name from materials, or a material of the model"},
	{gn.TImage, "image", "NodeSocketImage", "bNodeSocketValueImage", "a name from images"},
	{gn.TIntVector, "int_vector", "NodeSocketIntVector", "bNodeSocketValueIntVector", "[x, y, z] in whole numbers"},
	{gn.TMatrix, "matrix", "NodeSocketMatrix", "", "a transform, only from another node"},
	{gn.TBundle, "bundle", "NodeSocketBundle", "", "values under one link"},
	{gn.TClosure, "closure", "NodeSocketClosure", "", "nodes to run elsewhere"},
	{gn.TFont, "font", "NodeSocketFont", "", "only unset, for Go Regular"},
	{gn.TSound, "sound", "NodeSocketSound", "", "only unset"},
}

func kindNames() []string {
	var out []string
	for _, k := range kinds {
		out = append(out, k.name)
	}
	return out
}

// typeOf returns the type of a socket idname such as NodeSocketFloatFactor.
func typeOf(idname string) gn.Type {
	best, t := 0, gn.TNone
	for _, k := range kinds {
		if strings.HasPrefix(idname, k.socket) && len(k.socket) > best {
			best, t = len(k.socket), k.typ
		}
	}
	return t
}

func kindOf(t gn.Type) int {
	for i := range kinds {
		if kinds[i].typ == t {
			return i
		}
	}
	return -1
}

func kindName(t gn.Type) string {
	if i := kindOf(t); i >= 0 {
		return kinds[i].name
	}
	return t.String()
}

// itemList is a list of sockets a node has as many of as its graph gives it.
type itemList struct {
	// key is the list's key in a graph, for whose sockets the function of an index give the identifiers, nil for none.
	key     string
	in, out func(i int) string
	// field is the struct the list is stored in, with a row of element structs items and their count items_num; stored are the settings the evaluator reads from each element besides its identifier.
	field  string
	elem   string
	domain string
	// typed is the setting that gives every item's type, which then are listed by name alone.
	typed string
	// first is the item a node has when its graph lists none.
	first *item0
	doc   string
}

type item0 struct {
	name string
	typ  gn.Type
}

func numbered(prefix string) func(int) string {
	return func(i int) string { return fmt.Sprintf("%s_%d", prefix, i) }
}

// suffixed is how Blender numbers the sockets of a list that grew from one socket: Value, Value_1, Value_2.
func suffixed(name string) func(int) string {
	return func(i int) string {
		if i == 0 {
			return name
		}
		return fmt.Sprintf("%s_%d", name, i)
	}
}

var geometryItem = &item0{"Geometry", gn.TGeometry}

// itemLists are the lists of the node types that have any. The items of a zone are listed on its output node, and its input node has the same.
var itemLists = map[string][]itemList{
	"GeometryNodeCaptureAttribute": {{key: "items", in: suffixed("Value"), out: suffixed("Attribute"), doc: "the values captured"}},
	"GeometryNodeRepeatOutput":     {{key: "items", in: numbered("Item"), out: numbered("Item"), first: geometryItem, doc: "what each round hands to the next"}},
	"GeometryNodeSimulationOutput": {{key: "items", in: numbered("Item"), out: numbered("Item"), field: "storage", elem: "NodeSimulationItem", domain: "attribute_domain", first: geometryItem, doc: "what each frame hands to the next"}},
	"GeometryNodeForeachGeometryElementOutput": {
		{key: "input_items", doc: "values each element is run with, read on the zone's input node"},
		{key: "main_items", in: numbered("Main"), out: numbered("Main"), doc: "a value of each element, stored on it"},
		{key: "generation_items", in: numbered("Generation"), out: numbered("Generation"), field: "storage.generation_items", elem: "NodeForeachGeometryElementGenerationItem", domain: "domain", first: geometryItem, doc: "the geometry each element makes, joined, and values on it"},
	},
	"GeometryNodeBake": {{key: "items", in: numbered("Item"), out: numbered("Item"), first: geometryItem, doc: "what is baked, which a graph file passes on as it is"}},
	"NodeClosureOutput": {
		{key: "input_items", doc: "what the closure takes, read on the zone's input node"},
		{key: "output_items", in: numbered("Item"), doc: "what the closure gives"},
	},
	"NodeEvaluateClosure": {
		{key: "input_items", in: numbered("Item"), doc: "what the closure is given, by name"},
		{key: "output_items", out: numbered("Item"), doc: "what is read from it, by name"},
	},
	"NodeCombineBundle":         {{key: "items", in: numbered("Item"), doc: "the values bundled"}},
	"NodeSeparateBundle":        {{key: "items", out: numbered("Item"), doc: "the values read, by name"}},
	"FunctionNodeFormatString":  {{key: "items", in: numbered("Item"), doc: "the values the format names"}},
	"GeometryNodeClosureToList": {{key: "items", out: numbered("List"), doc: "the closure's outputs, by name"}},
	"GeometryNodeFieldToList":   {{key: "items", in: numbered("Field"), out: numbered("List"), doc: "the fields listed"}},
	"GeometryNodeFieldToGrid":   {{key: "items", in: numbered("Field"), out: numbered("Grid"), doc: "the fields sampled"}},
	"GeometryNodeMenuSwitch":    {{key: "items", in: numbered("Item"), out: numbered("Item"), typed: "data_type", doc: "the choices"}},
	"GeometryNodeIndexSwitch":   {{key: "items", in: numbered("Item"), typed: "data_type", doc: "the choices, named by index"}},
}

// zoneOf names, for the input node type of a zone, the output node type it goes with and which of the lists there give its outputs, with the prefix of their identifiers; in says that they are inputs too.
var zoneOf = map[string]struct {
	out, key, prefix string
	in               bool
}{
	"GeometryNodeRepeatInput":                 {"GeometryNodeRepeatOutput", "items", "Item", true},
	"GeometryNodeSimulationInput":             {"GeometryNodeSimulationOutput", "items", "Item", true},
	"GeometryNodeForeachGeometryElementInput": {"GeometryNodeForeachGeometryElementOutput", "input_items", "Input", true},
	"NodeClosureInput":                        {"NodeClosureOutput", "input_items", "Item", false},
}

// named is the key that gives a node its material, object, collection or image, or its value: settings Blender keeps in the node's data-block or its output.
var named = map[string]string{
	"GeometryNodeInputMaterial": "material", "GeometryNodeInputObject": "object", "GeometryNodeInputCollection": "collection", "GeometryNodeInputImage": "image",
	"FunctionNodeInputString": "string", "FunctionNodeInputMenu": "value", "ShaderNodeValue": "value", "ShaderNodeRGB": "color",
}

// implicitNames are what a group input may read when nothing is given to it.
var implicitNames = []struct {
	name string
	imp  gn.Implicit
}{{"index", gn.ImplicitIndex}, {"id_or_index", gn.ImplicitIDOrIndex}, {"normal", gn.ImplicitNormal}, {"position", gn.ImplicitPosition}, {"instance_transform", gn.ImplicitInstanceTransform}, {"handle_left", gn.ImplicitLeftHandle}, {"handle_right", gn.ImplicitRightHandle}}

func implicitName(i gn.Implicit) string {
	for _, n := range implicitNames {
		if n.imp == i {
			return n.name
		}
	}
	return ""
}

// domains are the attribute domains by name.
var domains = []gn.Domain{gn.Point, gn.Edge, gn.Face, gn.Corner, gn.Curve, gn.Instance, gn.Layer}

func whole(v float64) bool { return v == math.Trunc(v) && v >= math.MinInt32 && v <= math.MaxInt32 }
