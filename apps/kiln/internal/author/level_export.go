package author

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// LevelEngines lists the engines kiln export -level writes a level for, in the order help text gives them.
var LevelEngines = []string{"unity", "unreal", "godot", "nsgo", "usd"}

// DefaultLevelInstanceThreshold is how many placements of one prototype the Unreal level takes before it draws them from one Hierarchical Instanced Static Mesh component.
const DefaultLevelInstanceThreshold = 8

// LevelOptions configures ExportLevel.
type LevelOptions struct {
	// Name is the level's name, which its files are named after.
	Name string
	// Engines are the engines to write the level for, from LevelEngines.
	Engines []string
	// InstanceThreshold: Unreal draws a prototype placed more than this many times from one HISM component.
	InstanceThreshold int
	// USDLayers names the parts of the USD level written to sublayers of their own, from LevelUSDLayers.
	USDLayers []string
}

// LevelReport is what ExportLevel wrote.
type LevelReport struct {
	Prototypes []LevelPrototypeReport `json:"prototypes"`
	// Instances counts the placements of every prototype.
	Instances int `json:"instances"`
	// Nodes counts the level's nodes: placements, groups, lights and the objects carrying colliders.
	Nodes   int                 `json:"nodes"`
	Engines []LevelEngineReport `json:"engines"`
	// Notes name what no engine's level carries.
	Notes []string `json:"notes,omitempty"`
}

// LevelPrototypeReport is one prototype of a level.
type LevelPrototypeReport struct {
	Name      string `json:"name"`
	File      string `json:"file"`
	Source    string `json:"source"`
	Instances int    `json:"instances"`
	Triangles int    `json:"triangles"`
}

// LevelEngineReport is one engine's level: its files and what it leaves out.
type LevelEngineReport struct {
	Engine string   `json:"engine"`
	Files  []string `json:"files"`
	Notes  []string `json:"notes,omitempty"`
}

// levelNode is one node of a level: a placement of a prototype, a group, a light or an object carrying a collider, in its parent's frame in Kiln's axes (right-handed, Y up, metres).
type levelNode struct {
	name   string
	parent int
	proto  int
	// pos, rot (x, y, z, w) and scale are the local transform, and exact is whether it is the node's own, unaltered by the transforms of nodes the level leaves out between it and its parent.
	pos   [3]float64
	rot   [4]float64
	scale [3]float64
	exact bool
	// local and world are column-major matrices of the node in its parent's frame and in the level's.
	local, world [16]float64
	doc          *sceneformat.ObjectDoc
	light        *sceneformat.LightDoc
	// collider and body are the object's collider3d and body3d components with their defaults filled in, nil when it has none.
	collider, body map[string]any
	layer          string
	children       []int
}

type level struct {
	name   string
	protos []scene.Prototype
	files  []string
	nodes  []levelNode
	roots  []int
	notes  []string
}

// ExportLevel writes sc as an engine level for each of opts.Engines: every prototype once as a .glb and, per engine, a scene or a placement file and editor script placing them with their groups, lights and colliders, or for USD a stage referencing a layer of each prototype. It returns the files, named relative to the level's directory, in the order they are written.
func ExportLevel(sc *scene.Scene, opts LevelOptions) ([]DestructExportFile, LevelReport, error) {
	var rep LevelReport
	lv, err := buildLevel(sc, opts.Name)
	if err != nil {
		return nil, rep, err
	}
	var files []DestructExportFile
	for i, p := range lv.protos {
		files = append(files, DestructExportFile{Name: lv.files[i], Data: p.GLB})
		rep.Prototypes = append(rep.Prototypes, LevelPrototypeReport{Name: p.Name, File: lv.files[i], Source: p.Source, Instances: len(p.Nodes), Triangles: p.Triangles})
		rep.Instances += len(p.Nodes)
	}
	rep.Nodes = len(lv.nodes)
	rep.Notes = lv.notes
	for _, engine := range opts.Engines {
		var (
			out   []DestructExportFile
			notes []string
			err   error
		)
		switch engine {
		case "godot":
			out, notes, err = lv.godot()
		case "unity":
			out, notes, err = lv.unity()
		case "unreal":
			out, notes, err = lv.unreal(opts.InstanceThreshold)
		case "nsgo":
			out, notes, err = lv.nsgo()
		case "usd":
			out, notes, err = lv.usd(opts.USDLayers)
		default:
			return nil, rep, fmt.Errorf("level export: unknown engine %q: want %s", engine, strings.Join(LevelEngines, ", "))
		}
		if err != nil {
			return nil, rep, err
		}
		er := LevelEngineReport{Engine: engine, Files: []string{}, Notes: notes}
		for _, f := range out {
			er.Files = append(er.Files, f.Name)
		}
		files = append(files, out...)
		rep.Engines = append(rep.Engines, er)
	}
	return files, rep, nil
}

// buildLevel splits sc into prototypes and the tree of nodes placing them: the scene's objects, array copies and the nodes of other geometry, in document order, each in the frame of the nearest one above it. The nodes of a model inside an object, and hidden subtrees, are left out.
func buildLevel(sc *scene.Scene, name string) (*level, error) {
	protos, err := scene.ScenePrototypes(sc)
	if err != nil {
		return nil, fmt.Errorf("level export: %w", err)
	}
	lv := &level{name: name, protos: protos}
	protoOf := map[*scene3d.Node]int{}
	for i, p := range protos {
		lv.files = append(lv.files, p.Name+".glb")
		for _, n := range p.Nodes {
			protoOf[n] = i
		}
		for _, sk := range p.Report.Skipped {
			what := strings.ReplaceAll(sk.Kind, "_", " ")
			if sk.Detail != "" {
				what += " (" + sk.Detail + ")"
			}
			if sk.Target != "" {
				what = sk.Target + " " + what
			}
			lv.notes = append(lv.notes, fmt.Sprintf("%s.glb drops %s", p.Name, what))
		}
	}
	b := sc.Built
	objectOf := map[*scene3d.Node]string{}
	for _, id := range slices.Sorted(maps.Keys(b.Objects)) {
		if n := b.Objects[id]; n != nil {
			if _, ok := objectOf[n]; !ok {
				objectOf[n] = id
			}
		}
	}
	docByID := map[string]*sceneformat.ObjectDoc{}
	var cameras []string
	if sc.Doc != nil {
		var walk func(objs []sceneformat.ObjectDoc)
		walk = func(objs []sceneformat.ObjectDoc) {
			for i := range objs {
				o := &objs[i]
				docByID[o.ID] = o
				if o.Camera != nil {
					cameras = append(cameras, o.ID)
				}
				walk(o.Children)
			}
		}
		for li := range sc.Doc.Layers {
			walk(sc.Doc.Layers[li].Objects)
		}
	}
	lightOf := map[*scene3d.Node]*sceneformat.LightDoc{}
	for _, l := range b.Lights {
		if l == nil || l.Node == nil {
			continue
		}
		if l.ModelNode != "" {
			lv.notes = append(lv.notes, fmt.Sprintf("%s: the light on model node %s is not carried; declare it as a scene light", l.Object, l.ModelNode))
			continue
		}
		lightOf[l.Node] = &l.Doc
	}
	if sc.Doc != nil && sc.Doc.Environment != nil {
		lv.notes = append(lv.notes, "the scene's environment (sky, ambient light, fog, tone mapping) is not carried")
	}
	if len(cameras) > 0 {
		lv.notes = append(lv.notes, "cameras are not carried; their objects stay as empty nodes: "+strings.Join(cameras, ", "))
	}
	reg := sceneformat.PhysicsComponentRegistry()
	used := map[string]bool{}
	var visit func(n *scene3d.Node, parent int, above [16]float64, hops int, layer string) error
	visit = func(n *scene3d.Node, parent int, above [16]float64, hops int, layer string) error {
		if !n.Visible {
			return nil
		}
		t := transformTRS(n.Local)
		local := mat4Mul(above, mat4FromTRS(t.pos, t.rot, t.scale))
		pi, isProto := protoOf[n]
		obj, isObject := objectOf[n]
		if !isProto && !isObject {
			for _, c := range n.Children() {
				if err := visit(c, parent, local, hops+1, layer); err != nil {
					return err
				}
			}
			return nil
		}
		ln := levelNode{parent: parent, proto: -1, layer: layer, local: local, exact: hops == 0}
		if isProto {
			ln.proto = pi
		}
		if ln.exact {
			ln.pos, ln.rot, ln.scale = t.pos, t.rot, t.scale
		} else {
			ln.pos, ln.rot, ln.scale = mat4DecomposeTRS(local)
		}
		base := obj
		if base == "" {
			base = n.Name
		}
		ln.name = uniqueLevelName(levelName(base), used)
		if isObject {
			ln.doc = docByID[obj]
			if d := ln.doc; d != nil && (d.Tint != "" || d.Modulate != "" || d.SelfModulate != "") {
				lv.notes = append(lv.notes, fmt.Sprintf("%s: its tint and modulate colours are not carried; the prototypes keep their own materials", obj))
			}
		}
		ln.light = lightOf[n]
		if ln.doc != nil {
			for comp, dst := range map[string]*map[string]any{sceneformat.Collider3DComponentName: &ln.collider, sceneformat.Body3DComponentName: &ln.body} {
				raw, ok := ln.doc.Components[comp]
				if !ok {
					continue
				}
				m, _ := raw.(map[string]any)
				resolved, err := reg.Resolve(comp, m)
				if err != nil {
					return fmt.Errorf("level export: %s %s: %w", obj, comp, err)
				}
				*dst = resolved
			}
		}
		ln.world = local
		if parent >= 0 {
			ln.world = mat4Mul(lv.nodes[parent].world, local)
		}
		idx := len(lv.nodes)
		lv.nodes = append(lv.nodes, ln)
		if parent >= 0 {
			lv.nodes[parent].children = append(lv.nodes[parent].children, idx)
		} else {
			lv.roots = append(lv.roots, idx)
		}
		for _, c := range n.Children() {
			if err := visit(c, idx, mat4Identity(), 0, layer); err != nil {
				return err
			}
		}
		return nil
	}
	if sc.Doc != nil {
		for _, l := range sc.Doc.Layers {
			root := b.Layers[l.Name]
			if root == nil || !root.Visible {
				continue
			}
			t := transformTRS(root.Local)
			hops := 0
			if root.Local != math3d.TransformIdentity() {
				hops = 1
			}
			for _, c := range root.Children() {
				if err := visit(c, -1, mat4FromTRS(t.pos, t.rot, t.scale), hops, l.Name); err != nil {
					return nil, err
				}
			}
		}
	}
	return lv, nil
}

type trs struct {
	pos   [3]float64
	rot   [4]float64
	scale [3]float64
}

// transformTRS is t in float64, each value the shortest decimal of its float32 so that 0.1 stays 0.1.
func transformTRS(t math3d.Transform) trs {
	f := func(v float32) float64 {
		d, _ := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
		return d
	}
	return trs{
		pos:   [3]float64{f(t.Pos.X), f(t.Pos.Y), f(t.Pos.Z)},
		rot:   [4]float64{f(t.Rot.X), f(t.Rot.Y), f(t.Rot.Z), f(t.Rot.W)},
		scale: [3]float64{f(t.Scale.X), f(t.Scale.Y), f(t.Scale.Z)},
	}
}

// levelName is s with every character but ASCII letters, digits, '_' and '-' replaced by '_', which every engine takes in node, actor and object names.
func levelName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "node"
	}
	return string(b)
}

func uniqueLevelName(base string, used map[string]bool) string {
	name := base
	for i := 2; used[strings.ToLower(name)]; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	used[strings.ToLower(name)] = true
	return name
}

// num cleans v for writing: 12 significant digits, so the noise of float64 arithmetic does not reach the file, and no negative zero.
func num(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
	if math.Abs(r) < 1e-12 {
		return 0
	}
	return r
}

func nums3(v [3]float64) [3]float64 { return [3]float64{num(v[0]), num(v[1]), num(v[2])} }
func nums4(v [4]float64) [4]float64 { return [4]float64{num(v[0]), num(v[1]), num(v[2]), num(v[3])} }

// fnum formats v as num cleans it.
func fnum(v float64) string { return strconv.FormatFloat(num(v), 'g', -1, 64) }

// mapPoint maps a position into the engine's axes and units, unrounded.
func (e ragdollEngine) mapPoint(v [3]float64) [3]float64 {
	m := e.mirror(cadcore.Vec3{X: v[0], Y: v[1], Z: v[2]}).Scale(e.scale)
	return [3]float64{m.X, m.Y, m.Z}
}

// mapQuat maps a rotation into the engine's axes, unrounded: the axis turns as a pseudovector, so the angle keeps its sign.
func (e ragdollEngine) mapQuat(q [4]float64) [4]float64 {
	m := e.mirror(cadcore.Vec3{X: q[0], Y: q[1], Z: q[2]}).Scale(e.det)
	return [4]float64{m.X, m.Y, m.Z, q[3]}
}

// mapScale maps a scale into the engine's axes: the axes it scales along change places, and a mirrored axis still scales by the same factor.
func (e ragdollEngine) mapScale(s [3]float64) [3]float64 {
	m := e.mirror(cadcore.Vec3{X: s[0], Y: s[1], Z: s[2]})
	sign := e.mirror(cadcore.Vec3{X: 1, Y: 1, Z: 1})
	return [3]float64{m.X * sign.X, m.Y * sign.Y, m.Z * sign.Z}
}

// worldTRS is node i's world transform as translation, rotation and scale, and whether those hold it: a non-uniform scale under a turned parent shears, which a TRS cannot.
func (lv *level) worldTRS(i int) (trs, bool) {
	w := lv.nodes[i].world
	t, r, s := mat4DecomposeTRS(w)
	back := mat4FromTRS(t, r, s)
	for k := range 16 {
		if math.Abs(back[k]-w[k]) > 1e-9*(1+math.Abs(w[k])) {
			return trs{t, r, s}, false
		}
	}
	return trs{t, r, s}, true
}

// localTRSHolds reports whether node i's local transform is a TRS: always for a node's own transform, and for one composed with the transforms of nodes left out unless it shears.
func (lv *level) localTRSHolds(i int) bool {
	n := lv.nodes[i]
	if n.exact {
		return true
	}
	back := mat4FromTRS(n.pos, n.rot, n.scale)
	for k := range 16 {
		if math.Abs(back[k]-n.local[k]) > 1e-9*(1+math.Abs(n.local[k])) {
			return false
		}
	}
	return true
}

// lightColor is the light's sRGB colour, white when it names none or one that does not parse.
func lightColor(l *sceneformat.LightDoc) [3]float64 {
	if l.Color == "" {
		return [3]float64{1, 1, 1}
	}
	c, err := core.ParseColor(l.Color)
	if err != nil {
		return [3]float64{1, 1, 1}
	}
	r, g, b, _ := c.Components()
	return [3]float64{num(float64(r)), num(float64(g)), num(float64(b))}
}

func lightIntensity(l *sceneformat.LightDoc) float64 {
	if l.Intensity == nil {
		return 1
	}
	return num(float64(*l.Intensity))
}

func lightOuterCone(l *sceneformat.LightDoc) float64 {
	if l.OuterCone == nil {
		return 45
	}
	return num(float64(*l.OuterCone))
}

// lightNotes are what every engine's level leaves out of a light: its colour temperature and projector.
func lightNotes(name string, l *sceneformat.LightDoc) []string {
	var notes []string
	if l.Temperature != nil {
		notes = append(notes, fmt.Sprintf("%s: the light's colour temperature is not carried", name))
	}
	if l.Projector != "" {
		notes = append(notes, fmt.Sprintf("%s: the light's projector texture is not carried", name))
	}
	return notes
}

// colliderShape is a collider3d's shape, "compound" when it lists shapes.
func colliderShape(c map[string]any) string {
	if entries, _ := c["shapes"].([]map[string]any); len(entries) > 0 {
		return "compound"
	}
	s, _ := c["shape"].(string)
	return s
}

func colliderFloat(c map[string]any, key string) float64 {
	v, _ := c[key].(float64)
	return num(v)
}

// colliderOffset is a collider3d's centre offset and rotation in its object's frame.
func colliderOffset(c map[string]any) ([3]float64, [4]float64) {
	off := [3]float64{colliderFloat(c, "offsetX"), colliderFloat(c, "offsetY"), colliderFloat(c, "offsetZ")}
	q := math3d.QuatFromEulerXYZ(float32(colliderFloat(c, "rotX")), float32(colliderFloat(c, "rotY")), float32(colliderFloat(c, "rotZ")))
	return off, transformTRS(math3d.Transform{Rot: q}).rot
}

// bodyKind is the motion of an object's body: its body3d kind, "trigger" when collider3d is a trigger, and static without a body3d.
func bodyKind(n levelNode) string {
	if trig, _ := n.collider["isTrigger"].(bool); trig {
		return "trigger"
	}
	if n.body == nil {
		return "static"
	}
	k, _ := n.body["kind"].(string)
	return k
}

// primitiveCollider reports whether a collider3d shape is one every engine's level builds: a box, sphere, capsule or cylinder.
func primitiveCollider(shape string) bool {
	return shape == "box" || shape == "sphere" || shape == "capsule" || shape == "cylinder"
}

// encodeLevelJSON is v as indented JSON with a trailing newline.
func encodeLevelJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
