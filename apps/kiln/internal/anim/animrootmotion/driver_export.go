package animrootmotion

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Exported drivers live in the extras of the node each one writes, so a corrective travels with the mesh instance an engine animates and any tool that keeps node extras keeps its drivers.
const (
	DriverExtrasKey     = "kiln_drivers"
	DriverExportVersion = 1
)

// DriverExport is the value of a node's extras.kiln_drivers and the document a -store-json sidecar holds.
type DriverExport struct {
	Version int              `json:"version" schema:"required,const=1"`
	Drivers []ExportedDriver `json:"drivers" schema:"required"`
}

// DriverNodeRef names a node by its index in the file and its name, which a reader falls back to when the index no longer holds that name.
type DriverNodeRef struct {
	Index int    `json:"index" schema:"required,minimum=0"`
	Name  string `json:"name,omitempty"`
}

// ExportedDriver is one driver as an engine evaluates it: drivers run in ascending Order every frame after the animation pose, each seeing the values the ones before it wrote.
type ExportedDriver struct {
	Order int           `json:"order" schema:"required,minimum=0"`
	Node  DriverNodeRef `json:"node" schema:"required"`
	// Channel is the target as kiln driver writes it; Path and Index are the glTF property it sets: weights[Index], or component Index (0..2 for x..z) of translation, scale or, as an Euler angle in RotationMode, rotation.
	Channel      string `json:"channel" schema:"required"`
	Path         string `json:"path" schema:"required,enum=weights|translation|rotation|scale"`
	Index        int    `json:"index" schema:"required,minimum=0"`
	RotationMode string `json:"rotationMode,omitempty" schema:"enum=xyz|xzy|yxz|yzx|zxy|zyx"`
	Type         string `json:"type" schema:"required,enum=scripted|average|sum|min|max"`
	Expression   string `json:"expression,omitempty"`
	// Program is Expression compiled to postfix (see expr.Compile), for engines without an expression parser.
	Program   []any                    `json:"program,omitempty"`
	Variables []ExportedDriverVariable `json:"variables" schema:"required"`
	// Rest is the value the driver gives at the rest pose, omitted when it is undefined there.
	Rest *float64 `json:"rest,omitempty"`
}

// ExportedDriverVariable is one input of an exported driver. single_prop and transform read Node at Path and Index (3 is w); rotation_diff and distance compare the two Nodes.
type ExportedDriverVariable struct {
	Name         string          `json:"name" schema:"required"`
	Type         string          `json:"type" schema:"required,enum=single_prop|transform|rotation_diff|distance"`
	Node         *DriverNodeRef  `json:"node,omitempty"`
	Channel      string          `json:"channel,omitempty"`
	Path         string          `json:"path,omitempty" schema:"enum=weights|translation|rotation|scale"`
	Index        *int            `json:"index,omitempty" schema:"minimum=0"`
	Nodes        []DriverNodeRef `json:"nodes,omitempty" schema:"minItems=2,maxItems=2"`
	Space        string          `json:"space,omitempty" schema:"enum=world|local"`
	RotationMode string          `json:"rotationMode,omitempty" schema:"enum=xyz|xzy|yxz|yzx|zxy|zyx|quaternion|swing_twist_x|swing_twist_y|swing_twist_z"`
	Rest         *float64        `json:"rest,omitempty"`
}

// drvNodeSpec names node i the way drvResolveNode finds it again: by name when that name leads back to i, by index otherwise.
func DrvNodeSpec(doc *gltf.Document, i int) string {
	if name := doc.Nodes[i].Name; name != "" {
		if j, err := DrvResolveNode(doc, name); err == nil && j == i {
			return name
		}
	}
	return strconv.Itoa(i)
}

func drvMorphSpec(doc *gltf.Document, node, i int) string {
	names := doc.Meshes[doc.Nodes[node].Mesh].MorphTargetNames()
	if i < len(names) && names[i] != "" {
		if j, err := DrvResolveMorph(doc, node, names[i]); err == nil && j == i {
			return names[i]
		}
	}
	return strconv.Itoa(i)
}

func DrvNodeRef(doc *gltf.Document, i int) DriverNodeRef {
	return DriverNodeRef{Index: i, Name: doc.Nodes[i].Name}
}

// resolve finds the node ref names in doc: its index while that index still holds the name, else the name.
func (r DriverNodeRef) Resolve(doc *gltf.Document) (int, error) {
	if r.Index >= 0 && r.Index < len(doc.Nodes) && doc.Nodes[r.Index].Name == r.Name {
		return r.Index, nil
	}
	if r.Name == "" {
		return -1, fmt.Errorf("node %d not found", r.Index)
	}
	return DrvResolveNode(doc, r.Name)
}

// drvChannelSpec writes ch of node back as a channel name, with a morph target named as drvMorphSpec names it.
func DrvChannelSpec(doc *gltf.Document, node int, ch DrvChannel, morph int, src string) string {
	if ch.Kind == 'm' {
		return "morph:" + drvMorphSpec(doc, node, morph)
	}
	return src
}

func DrvChannelIndex(ch DrvChannel, morph int) int {
	if ch.Kind == 'm' {
		return morph
	}
	return ch.Axis
}

// canonical rewrites the resolved driver with node and morph specs that resolve to the same indices in doc, so exporting what was read back writes the same file.
func (r *DrvResolved) canonical(doc *gltf.Document) Driver {
	d := r.Src
	d.Target.Node = DrvNodeSpec(doc, r.Node)
	d.Target.Channel = DrvChannelSpec(doc, r.Node, r.Ch, r.Morph, d.Target.Channel)
	if r.Ch.Kind == 'r' {
		d.Target.RotationMode = r.Order
	}
	d.Variables = slices.Clone(d.Variables)
	for i, v := range r.vars {
		dv := &d.Variables[i]
		if dv.Node != "" {
			dv.Node = DrvNodeSpec(doc, v.nodes[0])
			dv.Channel = DrvChannelSpec(doc, v.nodes[0], v.ch, v.morph, dv.Channel)
		} else {
			dv.Nodes = []string{DrvNodeSpec(doc, v.nodes[0]), DrvNodeSpec(doc, v.nodes[1])}
		}
		if dv.RotationMode != "" {
			dv.RotationMode = eulerOrderOrMode(dv.RotationMode)
		}
	}
	return d
}

func eulerOrderOrMode(mode string) string {
	if mode == "auto" {
		return "xyz"
	}
	return mode
}

// ReadDrivers returns the drivers stored in glb's node extras, in their evaluation order; a node's own index names the target, so drivers follow their node when a tool renumbers the nodes.
func ReadDrivers(glb []byte) ([]Driver, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("load glb: %w", err)
	}
	return drvReadStored(doc)
}

type drvStored struct {
	order, node int
	d           Driver
}

func drvReadStored(doc *gltf.Document) ([]Driver, error) {
	var all []drvStored
	for ni, n := range doc.Nodes {
		ex, ok, err := drvNodeExtras(n.Extras)
		if err != nil || !ok {
			if err != nil {
				return nil, fmt.Errorf("node %q: %w", animcore.AprpNodeDisplayName(doc, ni), err)
			}
			continue
		}
		for k, e := range ex.Drivers {
			d, err := e.Driver(doc, ni)
			if err != nil {
				return nil, fmt.Errorf("node %q: extras.%s.drivers[%d]: %w", animcore.AprpNodeDisplayName(doc, ni), DriverExtrasKey, k, err)
			}
			all = append(all, drvStored{order: e.Order, node: ni, d: d})
		}
	}
	slices.SortStableFunc(all, func(a, b drvStored) int {
		if a.order != b.order {
			return a.order - b.order
		}
		return a.node - b.node
	})
	out := make([]Driver, len(all))
	for i, s := range all {
		out[i] = s.d
	}
	return out, nil
}

// drvNodeExtras decodes extras.kiln_drivers from a node's extras, reporting whether the key is present.
func drvNodeExtras(raw json.RawMessage) (DriverExport, bool, error) {
	var ex DriverExport
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || t[0] != '{' {
		return ex, false, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(t, &obj); err != nil {
		return ex, false, fmt.Errorf("extras: %w", err)
	}
	v, ok := obj[DriverExtrasKey]
	if !ok {
		return ex, false, nil
	}
	dec := json.NewDecoder(bytes.NewReader(v))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ex); err != nil {
		return ex, false, fmt.Errorf("extras.%s: %w", DriverExtrasKey, err)
	}
	if ex.Version != DriverExportVersion {
		return ex, false, fmt.Errorf("extras.%s: version %d is not %d", DriverExtrasKey, ex.Version, DriverExportVersion)
	}
	return ex, true, nil
}

// driver turns an exported entry stored on node host back into the Driver it came from.
func (e ExportedDriver) Driver(doc *gltf.Document, host int) (Driver, error) {
	d := Driver{
		Target:     DriverTarget{Node: DrvNodeSpec(doc, host), Channel: e.Channel, RotationMode: e.RotationMode},
		Type:       e.Type,
		Expression: e.Expression,
	}
	for _, v := range e.Variables {
		dv := DriverVariable{Name: v.Name, Type: v.Type, Channel: v.Channel, Space: v.Space, RotationMode: v.RotationMode}
		if v.Node != nil {
			i, err := v.Node.Resolve(doc)
			if err != nil {
				return d, fmt.Errorf("variable %q: %w", v.Name, err)
			}
			dv.Node = DrvNodeSpec(doc, i)
		}
		for _, r := range v.Nodes {
			i, err := r.Resolve(doc)
			if err != nil {
				return d, fmt.Errorf("variable %q: %w", v.Name, err)
			}
			dv.Nodes = append(dv.Nodes, DrvNodeSpec(doc, i))
		}
		d.Variables = append(d.Variables, dv)
	}
	if err := d.InternalNormalize(); err != nil {
		return d, err
	}
	return d, nil
}

// ExportDrivers stores drivers in glb's node extras, beside the drivers already stored there: a new driver replaces a stored one writing the same property, and the rest keep their order ahead of the new ones. The BIN chunk is kept as it is.
func ExportDrivers(glb []byte, drivers []Driver) ([]byte, DriverExport, error) {
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, DriverExport{}, fmt.Errorf("load glb: %w", err)
	}
	stored, err := drvReadStored(doc)
	if err != nil {
		return nil, DriverExport{}, err
	}
	type key struct {
		node int
		path gltf.TargetPath
		idx  int
	}
	keyOf := func(r DrvResolved) key { return key{r.Node, DrvPath(r.Ch), DrvChannelIndex(r.Ch, r.Morph)} }
	var fresh []DrvResolved
	for i, d := range drivers {
		r, err := DrvResolve(doc, d)
		if err != nil {
			return nil, DriverExport{}, fmt.Errorf("drivers[%d]: %w", i, err)
		}
		fresh = append(fresh, r)
	}
	var all []DrvResolved
	for i, d := range stored {
		r, err := DrvResolve(doc, d)
		if err != nil {
			return nil, DriverExport{}, fmt.Errorf("stored drivers[%d]: %w", i, err)
		}
		if !slices.ContainsFunc(fresh, func(f DrvResolved) bool { return keyOf(f) == keyOf(r) }) {
			all = append(all, r)
		}
	}
	all = append(all, fresh...)

	exp := DriverExport{Version: DriverExportVersion}
	pose := NewDrvPose(doc)
	pose.Reset()
	for i := range all {
		r := &all[i]
		d := r.canonical(doc)
		e := ExportedDriver{
			Order: i, Node: DrvNodeRef(doc, r.Node), Channel: d.Target.Channel,
			Path: string(DrvPath(r.Ch)), Index: DrvChannelIndex(r.Ch, r.Morph), Type: d.Type,
		}
		if r.Ch.Kind == 'r' {
			e.RotationMode = r.Order
		}
		names := make([]string, len(d.Variables))
		for k, v := range r.vars {
			dv := d.Variables[k]
			names[k] = dv.Name
			ev := ExportedDriverVariable{Name: dv.Name, Type: dv.Type, Space: dv.Space, RotationMode: dv.RotationMode}
			if dv.Node != "" {
				ref := DrvNodeRef(doc, v.nodes[0])
				idx := DrvChannelIndex(v.ch, v.morph)
				ev.Node, ev.Channel, ev.Path, ev.Index = &ref, dv.Channel, string(DrvPath(v.ch)), &idx
			} else {
				ev.Nodes = []DriverNodeRef{DrvNodeRef(doc, v.nodes[0]), DrvNodeRef(doc, v.nodes[1])}
			}
			if x, err := pose.Variable(v); err == nil {
				x = animcore.R6(x)
				ev.Rest = &x
			}
			e.Variables = append(e.Variables, ev)
		}
		if d.Type == DriverScripted {
			e.Expression = d.Expression
			if e.Program, err = expr.Compile(d.Expression, names, driverFuncs); err != nil {
				return nil, DriverExport{}, fmt.Errorf("drivers[%d]: expression %q: %w", i, d.Expression, err)
			}
		}
		if v, err := pose.Evaluate(r); err == nil {
			pose.Write(r, v)
			v = animcore.R6(v)
			e.Rest = &v
		}
		exp.Drivers = append(exp.Drivers, e)
	}

	byNode := map[int][]ExportedDriver{}
	for _, e := range exp.Drivers {
		byNode[e.Node.Index] = append(byNode[e.Node.Index], e)
	}
	out, err := drvSetNodeExtras(glb, len(doc.Nodes), byNode)
	if err != nil {
		return nil, DriverExport{}, err
	}
	return out, exp, nil
}

// drvSetNodeExtras rewrites extras.kiln_drivers of every node in the GLB's JSON chunk: nodes in byNode get theirs, the others lose the key, and a node's other extras stay as they are.
func drvSetNodeExtras(glb []byte, nodeCount int, byNode map[int][]ExportedDriver) ([]byte, error) {
	values := make(map[int]any, len(byNode))
	for i, list := range byNode {
		values[i] = DriverExport{Version: DriverExportVersion, Drivers: list}
	}
	return SetNodeExtrasKey(glb, nodeCount, DriverExtrasKey, values)
}

// setNodeExtrasKey rewrites extras.<key> of every node in the GLB's JSON chunk: nodes in byNode get their value, the others lose the key, and a node's other extras stay as they are. The BIN chunk is kept as it is.
func SetNodeExtrasKey(glb []byte, nodeCount int, key string, byNode map[int]any) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &root); err != nil {
		return nil, err
	}
	var nodes []map[string]json.RawMessage
	if err := json.Unmarshal(root["nodes"], &nodes); err != nil {
		return nil, fmt.Errorf("nodes: %w", err)
	}
	if len(nodes) != nodeCount {
		return nil, fmt.Errorf("the JSON chunk has %d nodes, the document %d", len(nodes), nodeCount)
	}
	for i, n := range nodes {
		raw, has := n["extras"]
		obj := map[string]json.RawMessage{}
		if t := bytes.TrimSpace(raw); has && len(t) > 0 && !bytes.Equal(t, []byte("null")) {
			if t[0] != '{' {
				if _, want := byNode[i]; want {
					return nil, fmt.Errorf("node %d has extras that are not a JSON object, so extras.%s cannot be stored beside them", i, key)
				}
				continue
			}
			if err := json.Unmarshal(t, &obj); err != nil {
				return nil, fmt.Errorf("node %d extras: %w", i, err)
			}
		}
		_, had := obj[key]
		value, want := byNode[i]
		if !had && !want {
			continue
		}
		delete(obj, key)
		if want {
			v, err := json.Marshal(value)
			if err != nil {
				return nil, err
			}
			obj[key] = v
		}
		if len(obj) == 0 {
			delete(n, "extras")
			continue
		}
		v, err := json.Marshal(obj)
		if err != nil {
			return nil, err
		}
		n["extras"] = v
	}
	raw, err := json.Marshal(nodes)
	if err != nil {
		return nil, err
	}
	root["nodes"] = raw
	jb, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}
	return packGLBBytes(jb, bin), nil
}
