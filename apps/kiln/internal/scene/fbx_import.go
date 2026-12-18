package scene

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// FBXReport describes what ReadFBX read from an FBX file and what it left out or approximated.
type FBXReport struct {
	// Version is the file's FBX version, such as 7400.
	Version int `json:"version"`
	// Creator is the application the file names as its creator.
	Creator string `json:"creator,omitempty"`
	// Up is the file's up axis, such as +y or +z, turned to +Y.
	Up string `json:"up"`
	// UnitScale is metres per file unit, which positions were scaled by.
	UnitScale float64 `json:"unitScale"`
	// LeftHanded reports a file whose axes were mirrored into glTF's right-handed frame, its polygons rewound.
	LeftHanded   bool     `json:"leftHanded,omitempty"`
	Models       int      `json:"models"`
	Meshes       int      `json:"meshes"`
	Triangles    int      `json:"triangles"`
	Materials    int      `json:"materials"`
	Textures     int      `json:"textures"`
	Skins        int      `json:"skins"`
	Joints       int      `json:"joints"`
	MorphTargets int      `json:"morphTargets"`
	Clips        []string `json:"clips,omitempty"`
	// Dropped lists what the file holds that the conversion left out or approximated, in the order found.
	Dropped []FBXDrop `json:"dropped,omitempty"`
}

// FBXDrop is one feature of an FBX file the conversion left out or approximated.
type FBXDrop struct {
	// Kind names the feature, such as inbetween_shape, skin_influences, texture_format or animation_layer.
	Kind string `json:"kind"`
	// Target names the object it was found on.
	Target string `json:"target,omitempty"`
	// Detail says what was done instead.
	Detail string `json:"detail,omitempty"`
}

// ConvertFBX converts a binary FBX file to a GLB, as ReadFBX reads it; fsys and dir locate the texture files it names, as for ReadFBX.
func ConvertFBX(data []byte, fsys fs.FS, dir string) ([]byte, FBXReport, error) {
	b, anims, rep, err := ReadFBX(data, fsys, dir)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the FBX as GLB: %w", err)
	}
	return glb, rep, nil
}

// ReadFBX reads a binary FBX 7.x file (7.4 and 7.5 among them) into a built scene and its clips, in glTF's frame: Y up, metres, right-handed. Texture files the file names by path are read from fsys, relative to dir (the FBX's own directory in fsys, "." for its root), else by their base name in dir; fsys may be nil when every texture is embedded. ASCII FBX files are refused.
//
// Models become nodes with their transforms, pre and post rotation, rotation order and pivots folded into translation, rotation and scale; geometry is triangulated, with normals, two UV sets and vertex colours of any mapping, one part per material; Lambert and Phong materials are approximated as PBR (see fbxMaterial). Skins become glTF skins with each vertex's four strongest influences, blend shapes morph targets, and each animation stack a clip sampled at its keys. What is left out or approximated is listed in the report.
func ReadFBX(data []byte, fsys fs.FS, dir string) (*scenemodel.Built, []scenemodel.GLBAnimation, FBXReport, error) {
	var rep FBXReport
	roots, version, err := decodeFBXBinary(data)
	rep.Version = int(version)
	if err != nil {
		return nil, nil, rep, err
	}
	g, err := newFBXGraph(roots, &rep)
	if err != nil {
		return nil, nil, rep, err
	}
	g.fsys, g.dir = fsys, dir
	if g.fsys != nil && (g.dir == "" || !fs.ValidPath(g.dir)) {
		g.dir = "."
	}
	g.axes = g.readAxes()
	b := g.buildNodes()
	if err := g.buildMeshes(b); err != nil {
		return nil, nil, rep, err
	}
	if rep.Triangles == 0 {
		return nil, nil, rep, errors.New("scene: the FBX file holds no mesh with polygons")
	}
	anims := g.buildAnimations()
	for _, a := range anims {
		rep.Clips = append(rep.Clips, a.Name)
	}
	return b, anims, rep, nil
}

// fbxGraph is a parsed FBX document: its objects by id, the connections between them and the property templates of each object type.
type fbxGraph struct {
	objects map[int64]*fbxNode
	order   []int64
	// children maps an object to what is connected to it, parents an object to what it is connected to, each in the order of the Connections record.
	children  map[int64][]fbxEdge
	parents   map[int64][]fbxEdge
	templates map[string]*fbxNode
	settings  *fbxNode
	rep       *FBXReport
	fsys      fs.FS
	dir       string
	axes      fbxAxes

	models map[int64]*fbxModel
	// channels maps a BlendShapeChannel to the drawables and the target index it drives.
	channels map[int64][]fbxChannelUse
	// morphed lists, per drawable with morph targets, the BlendShapeChannel of each target and its default weight.
	morphed  []fbxMorphed
	textures map[int64]*scenemodel.Texture
	nextID   uint32
	dropped  map[string]bool
}

type fbxEdge struct {
	id   int64
	prop string
}

type fbxChannelUse struct {
	d      *scenemodel.Drawable
	target int
}

type fbxMorphed struct {
	d        *scenemodel.Drawable
	channels []int64
	defaults []float32
}

func newFBXGraph(roots []*fbxNode, rep *FBXReport) (*fbxGraph, error) {
	g := &fbxGraph{
		objects:   map[int64]*fbxNode{},
		children:  map[int64][]fbxEdge{},
		parents:   map[int64][]fbxEdge{},
		templates: map[string]*fbxNode{},
		models:    map[int64]*fbxModel{},
		channels:  map[int64][]fbxChannelUse{},
		rep:       rep,
		dropped:   map[string]bool{},
	}
	var objects, conns *fbxNode
	for _, r := range roots {
		switch r.name {
		case "Objects":
			objects = r
		case "Connections":
			conns = r
		case "GlobalSettings":
			g.settings = r.first("Properties70")
		case "FBXHeaderExtension":
			if c := r.first("Creator"); c != nil {
				rep.Creator = fbxString(c.prop(0))
			}
		case "Creator":
			if rep.Creator == "" {
				rep.Creator = fbxString(r.prop(0))
			}
		case "Definitions":
			for _, ot := range r.all("ObjectType") {
				if pt := ot.first("PropertyTemplate"); pt != nil {
					if p := pt.first("Properties70"); p != nil {
						g.templates[fbxString(ot.prop(0))] = p
					}
				}
			}
		}
	}
	if objects == nil {
		return nil, errors.New("scene: the FBX file has no Objects record")
	}
	for _, o := range objects.children {
		id, ok := fbxID(o.prop(0))
		if !ok {
			continue
		}
		if _, dup := g.objects[id]; dup {
			return nil, fmt.Errorf("scene: FBX object id %d is used twice", id)
		}
		g.objects[id] = o
		g.order = append(g.order, id)
	}
	if conns != nil {
		for _, c := range conns.all("C") {
			kind := fbxString(c.prop(0))
			child, ok1 := fbxID(c.prop(1))
			parent, ok2 := fbxID(c.prop(2))
			if !ok1 || !ok2 {
				continue
			}
			e := fbxEdge{}
			if kind == "OP" {
				e.prop = fbxString(c.prop(3))
			}
			g.children[parent] = append(g.children[parent], fbxEdge{id: child, prop: e.prop})
			g.parents[child] = append(g.parents[child], fbxEdge{id: parent, prop: e.prop})
		}
	}
	return g, nil
}

// drop records a feature left out or approximated, once per kind, target and detail.
func (g *fbxGraph) drop(kind, target, detail string) {
	key := kind + "\x00" + target + "\x00" + detail
	if g.dropped[key] {
		return
	}
	g.dropped[key] = true
	g.rep.Dropped = append(g.rep.Dropped, FBXDrop{Kind: kind, Target: target, Detail: detail})
}

func (g *fbxGraph) id() uint32 {
	g.nextID++
	return g.nextID
}

// linked returns the objects of record kind (and, when class is set, that class) connected to id as children, in connection order.
func (g *fbxGraph) linked(id int64, kind, class string) []int64 {
	var out []int64
	for _, e := range g.children[id] {
		if o := g.objects[e.id]; o != nil && o.name == kind && (class == "" || fbxString(o.prop(2)) == class) {
			out = append(out, e.id)
		}
	}
	return out
}

// owners returns the objects of record kind (and class) id is connected to, in connection order.
func (g *fbxGraph) owners(id int64, kind, class string) []int64 {
	var out []int64
	for _, e := range g.parents[id] {
		if o := g.objects[e.id]; o != nil && o.name == kind && (class == "" || fbxString(o.prop(2)) == class) {
			out = append(out, e.id)
		}
	}
	return out
}

// prop70 returns the values of property name of obj, else of its object type's template, nil when neither has it.
func (g *fbxGraph) prop70(obj *fbxNode, name string) []any {
	if obj != nil {
		if v := fbxP70(obj.first("Properties70"), name); v != nil {
			return v
		}
		return fbxP70(g.templates[obj.name], name)
	}
	return nil
}

func fbxP70(p *fbxNode, name string) []any {
	if p == nil {
		return nil
	}
	for _, c := range p.children {
		if len(c.props) >= 4 && fbxString(c.props[0]) == name {
			return c.props[4:]
		}
	}
	return nil
}

func (g *fbxGraph) num(obj *fbxNode, name string, def float64) float64 {
	if v := g.prop70(obj, name); len(v) > 0 {
		if f, ok := fbxFloat(v[0]); ok {
			return f
		}
	}
	return def
}

func (g *fbxGraph) vec(obj *fbxNode, name string, def [3]float64) [3]float64 {
	v := g.prop70(obj, name)
	if len(v) < 3 {
		return def
	}
	var out [3]float64
	for i := range 3 {
		f, ok := fbxFloat(v[i])
		if !ok {
			return def
		}
		out[i] = f
	}
	return out
}

func (g *fbxGraph) has(obj *fbxNode, name string) bool {
	return obj != nil && fbxP70(obj.first("Properties70"), name) != nil
}

func (g *fbxGraph) settingNum(name string, def float64) float64 {
	if v := fbxP70(g.settings, name); len(v) > 0 {
		if f, ok := fbxFloat(v[0]); ok {
			return f
		}
	}
	return def
}

// first returns n's first child record named name.
func (n *fbxNode) first(name string) *fbxNode {
	if n == nil {
		return nil
	}
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

// all returns n's child records named name.
func (n *fbxNode) all(name string) []*fbxNode {
	if n == nil {
		return nil
	}
	var out []*fbxNode
	for _, c := range n.children {
		if c.name == name {
			out = append(out, c)
		}
	}
	return out
}

// prop returns n's i-th property, nil when it has fewer.
func (n *fbxNode) prop(i int) any {
	if n == nil || i >= len(n.props) {
		return nil
	}
	return n.props[i]
}

// array returns the first property of n's child record name as float64s, nil when it is missing or not numeric.
func (n *fbxNode) array(name string) []float64 {
	return fbxFloats(n.first(name).prop(0))
}

// fbxObjectName returns the name of an object record: its "name\x00\x01Class" property up to the separator.
func fbxObjectName(o *fbxNode) string {
	s := fbxString(o.prop(1))
	if i := strings.IndexByte(s, 0); i >= 0 {
		return s[:i]
	}
	if _, after, ok := strings.Cut(s, "::"); ok {
		return after
	}
	return s
}

func fbxString(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case []byte:
		return string(s)
	}
	return ""
}

func fbxID(v any) (int64, bool) {
	switch i := v.(type) {
	case int64:
		return i, true
	case int32:
		return int64(i), true
	}
	return 0, false
}

func fbxFloat(v any) (float64, bool) {
	var f float64
	switch x := v.(type) {
	case float64:
		f = x
	case float32:
		f = float64(x)
	case int32:
		f = float64(x)
	case int64:
		f = float64(x)
	case int16:
		f = float64(x)
	case bool:
		if x {
			f = 1
		}
	default:
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// fbxFloats returns a numeric array property as float64s, nil for anything else.
func fbxFloats(v any) []float64 {
	switch a := v.(type) {
	case []float64:
		return a
	case []float32:
		out := make([]float64, len(a))
		for i, x := range a {
			out[i] = float64(x)
		}
		return out
	case []int32:
		out := make([]float64, len(a))
		for i, x := range a {
			out[i] = float64(x)
		}
		return out
	case []int64:
		out := make([]float64, len(a))
		for i, x := range a {
			out[i] = float64(x)
		}
		return out
	}
	return nil
}

// fbxInts returns an integer array property as ints, nil for anything else.
func fbxInts(v any) []int {
	switch a := v.(type) {
	case []int32:
		out := make([]int, len(a))
		for i, x := range a {
			out[i] = int(x)
		}
		return out
	case []int64:
		out := make([]int, len(a))
		for i, x := range a {
			out[i] = int(x)
		}
		return out
	}
	return nil
}

// fbxAxes turns the file's frame into glTF's: c maps a file direction to a glTF one (rows: right, up, front), s is metres per file unit, flip whether c mirrors.
type fbxAxes struct {
	c    [9]float64
	s    float64
	flip bool
}

// readAxes reads GlobalSettings' axes and unit. FBX names each axis by index and sign: up becomes +Y, front (the side facing the viewer) +Z and coord (right) +X; UnitScaleFactor is centimetres per unit.
func (g *fbxGraph) readAxes() fbxAxes {
	axis := func(name string, def int) (int, float64) {
		a := int(g.settingNum(name, float64(def)))
		s := g.settingNum(name+"Sign", 1)
		if s < 0 {
			return a, -1
		}
		return a, 1
	}
	up, upSign := axis("UpAxis", 1)
	front, frontSign := axis("FrontAxis", 2)
	coord, coordSign := axis("CoordAxis", 0)
	if up < 0 || up > 2 || front < 0 || front > 2 || coord < 0 || coord > 2 || up == front || up == coord || front == coord {
		g.drop("axes", "GlobalSettings", fmt.Sprintf("UpAxis %d, FrontAxis %d and CoordAxis %d do not name three axes; read as Y up", up, front, coord))
		up, front, coord, upSign, frontSign, coordSign = 1, 2, 0, 1, 1, 1
	}
	var a fbxAxes
	a.c[0*3+coord] = coordSign
	a.c[1*3+up] = upSign
	a.c[2*3+front] = frontSign
	a.flip = d3Det(a.c) < 0
	g.rep.LeftHanded = a.flip
	g.rep.Up = [2]string{"-", "+"}[int(upSign+1)/2] + string("xyz"[up])
	unit := g.settingNum("UnitScaleFactor", 1)
	if unit <= 0 {
		g.drop("unit", "GlobalSettings", fmt.Sprintf("UnitScaleFactor %v is not positive; read as centimetres", unit))
		unit = 1
	}
	a.s = unit / 100
	g.rep.UnitScale = a.s
	return a
}

// pos turns a file position into glTF metres.
func (a fbxAxes) pos(v [3]float64) math3d.Vec3 {
	r := d3Mul(a.c, v)
	return math3d.Vec3{X: float32(r[0] * a.s), Y: float32(r[1] * a.s), Z: float32(r[2] * a.s)}
}

// dir turns a file direction into glTF's frame, without scaling.
func (a fbxAxes) dir(v [3]float64) math3d.Vec3 {
	r := d3Mul(a.c, v)
	return math3d.Vec3{X: float32(r[0]), Y: float32(r[1]), Z: float32(r[2])}
}

// rot turns a file rotation into glTF's frame: c·R·cᵀ.
func (a fbxAxes) rot(q dquat) math3d.Quat {
	m := d3MulM(d3MulM(a.c, q.mat()), d3T(a.c))
	r := quatFromMat3d(m)
	return math3d.Quat{X: float32(r.x), Y: float32(r.y), Z: float32(r.z), W: float32(r.w)}
}

// scale turns per-axis file scales into glTF's axes, which c permutes.
func (a fbxAxes) scale(s [3]float64) math3d.Vec3 {
	var out [3]float64
	for i := range 3 {
		for k := range 3 {
			if a.c[i*3+k] != 0 {
				out[i] = s[k]
			}
		}
	}
	return math3d.Vec3{X: float32(out[0]), Y: float32(out[1]), Z: float32(out[2])}
}

// matrix turns a column-major FBX matrix into glTF's frame: K·M·K⁻¹ with K the scaled axis change.
func (a fbxAxes) matrix(m []float64) math3d.Mat4 {
	var lin [9]float64
	for r := range 3 {
		for c := range 3 {
			lin[r*3+c] = m[c*4+r]
		}
	}
	lin = d3MulM(d3MulM(a.c, lin), d3T(a.c))
	t := d3Mul(a.c, [3]float64{m[12], m[13], m[14]})
	var out math3d.Mat4
	for r := range 3 {
		for c := range 3 {
			out[c*4+r] = float32(lin[r*3+c])
		}
		out[12+r] = float32(t[r] * a.s)
	}
	out[15] = 1
	return out
}

// fbxModel is one Model record and the node made for it.
type fbxModel struct {
	id     int64
	obj    *fbxNode
	name   string
	class  string
	parent int64
	node   *scene3d.Node
	xf     fbxXform
}

// fbxXform is a Model's transform properties in the file's frame: Lcl Translation, Rotation (Euler degrees in order) and Scaling, pre and post rotation, rotation and scaling offsets and pivots, and the geometric transform that moves only its geometry.
type fbxXform struct {
	t, r, s                [3]float64
	pre, post              [3]float64
	roff, rpiv, soff, spiv [3]float64
	order                  int
	geoT, geoR, geoS       [3]float64
}

// pivoted reports whether the offsets or pivots move the translation when rotation or scale change.
func (x fbxXform) pivoted() bool {
	return x.rpiv != [3]float64{} || x.spiv != [3]float64{} || x.roff != [3]float64{} || x.soff != [3]float64{}
}

// local folds FBX's transform chain T·Roff·Rp·Rpre·R·Rpost⁻¹·Rp⁻¹·Soff·Sp·S·Sp⁻¹ into translation, rotation and scale with t, r and s in place of the static Lcl values: the pivots and offsets only add to the translation, t + Roff + Rp + Q·(Soff + Sp − Rp − S·Sp) with Q = Rpre·R·Rpost⁻¹.
func (x fbxXform) local(t, r, s [3]float64) ([3]float64, dquat, [3]float64) {
	q := eulerXYZ(x.pre).mul(eulerOrder(r, x.order)).mul(eulerXYZ(x.post).conj())
	var inner [3]float64
	for i := range 3 {
		inner[i] = x.soff[i] + x.spiv[i] - x.rpiv[i] - s[i]*x.spiv[i]
	}
	inner = q.rotate(inner)
	var pos [3]float64
	for i := range 3 {
		pos[i] = t[i] + x.roff[i] + x.rpiv[i] + inner[i]
	}
	return pos, q, s
}

// geometric returns the geometric transform's matrix (row-major linear part and translation), nil when it is the identity.
func (x fbxXform) geometric() *fbxAffine {
	if x.geoT == ([3]float64{}) && x.geoR == ([3]float64{}) && x.geoS == ([3]float64{1, 1, 1}) {
		return nil
	}
	lin := eulerXYZ(x.geoR).mat()
	for r := range 3 {
		for c := range 3 {
			lin[r*3+c] *= x.geoS[c]
		}
	}
	return &fbxAffine{lin: lin, t: x.geoT}
}

type fbxAffine struct {
	lin [9]float64
	t   [3]float64
}

func (a *fbxAffine) point(p [3]float64) [3]float64 {
	if a == nil {
		return p
	}
	r := d3Mul(a.lin, p)
	return [3]float64{r[0] + a.t[0], r[1] + a.t[1], r[2] + a.t[2]}
}

func (a *fbxAffine) vector(v [3]float64) [3]float64 {
	if a == nil {
		return v
	}
	return d3Mul(a.lin, v)
}

// normal transforms a normal by the inverse transpose, normalised.
func (a *fbxAffine) normal(n [3]float64) [3]float64 {
	if a == nil {
		return n
	}
	inv, ok := d3Inv(a.lin)
	if !ok {
		return n
	}
	r := d3Mul(d3T(inv), n)
	l := math.Sqrt(r[0]*r[0] + r[1]*r[1] + r[2]*r[2])
	if l == 0 {
		return n
	}
	return [3]float64{r[0] / l, r[1] / l, r[2] / l}
}

func (a *fbxAffine) det() float64 {
	if a == nil {
		return 1
	}
	return d3Det(a.lin)
}

// buildNodes makes a node for every Model under the layer node "main", parent before child as the connections nest them, and returns the built scene holding them.
func (g *fbxGraph) buildNodes() *scenemodel.Built {
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{}
	var order []*fbxModel
	for _, id := range g.order {
		o := g.objects[id]
		if o.name != "Model" {
			continue
		}
		m := &fbxModel{id: id, obj: o, name: fbxObjectName(o), class: fbxString(o.prop(2))}
		if m.name == "" {
			m.name = fmt.Sprintf("model_%d", len(order)+1)
		}
		m.xf = g.xform(m)
		if ps := g.owners(id, "Model", ""); len(ps) > 0 {
			m.parent = ps[0]
		}
		m.node = scene3d.NewNode(m.name)
		pos, q, s := m.xf.local(m.xf.t, m.xf.r, m.xf.s)
		m.node.SetLocal(math3d.Transform{Pos: g.axes.pos(pos), Rot: g.axes.rot(q), Scale: g.axes.scale(s)})
		g.models[id] = m
		order = append(order, m)
		switch m.class {
		case "Camera", "Light", "CameraSwitcher":
			g.drop(strings.ToLower(m.class), m.name, "kept as a node without its "+strings.ToLower(m.class))
		}
	}
	g.rep.Models = len(order)
	for _, m := range order {
		parent := root
		if p := g.models[m.parent]; p != nil && p != m && !p.node.IsDescendantOf(m.node) {
			parent = p.node
		}
		if err := parent.AddChild(m.node); err != nil {
			g.drop("hierarchy", m.name, err.Error())
			_ = root.AddChild(m.node)
		}
		if parent == root {
			if _, dup := b.Objects[m.name]; !dup {
				b.Objects[m.name] = m.node
			}
		}
	}
	return b
}

// xform reads a Model's transform properties, recording inherit types and rotation orders it cannot carry.
func (g *fbxGraph) xform(m *fbxModel) fbxXform {
	o := m.obj
	x := fbxXform{
		t:     g.vec(o, "Lcl Translation", [3]float64{}),
		r:     g.vec(o, "Lcl Rotation", [3]float64{}),
		s:     g.vec(o, "Lcl Scaling", [3]float64{1, 1, 1}),
		roff:  g.vec(o, "RotationOffset", [3]float64{}),
		rpiv:  g.vec(o, "RotationPivot", [3]float64{}),
		soff:  g.vec(o, "ScalingOffset", [3]float64{}),
		spiv:  g.vec(o, "ScalingPivot", [3]float64{}),
		geoT:  g.vec(o, "GeometricTranslation", [3]float64{}),
		geoR:  g.vec(o, "GeometricRotation", [3]float64{}),
		geoS:  g.vec(o, "GeometricScaling", [3]float64{1, 1, 1}),
		order: int(g.num(o, "RotationOrder", 0)),
	}
	// As Blender's importer does, pre and post rotation and the rotation order take effect only on a model whose RotationActive is set, as Maya and Mixamo write it on joints.
	if g.num(o, "RotationActive", 0) != 0 {
		x.pre = g.vec(o, "PreRotation", [3]float64{})
		x.post = g.vec(o, "PostRotation", [3]float64{})
	} else {
		x.order = 0
	}
	if x.order < 0 || x.order > 5 {
		g.drop("rotation_order", m.name, fmt.Sprintf("RotationOrder %d (spheric) read as XYZ", x.order))
		x.order = 0
	}
	if it := int(g.num(o, "InheritType", 1)); it != 1 {
		g.drop("inherit_type", m.name, fmt.Sprintf("InheritType %d read as 1 (RSrs), which differs only under a non-uniformly scaled parent", it))
	}
	return x
}

// FBXModelFS returns fsys with the FBX file name converted to a GLB served beside it under the returned name (name with .glb appended), so the scene loader reads it as any .glb; for any other file it returns fsys and name unchanged.
func FBXModelFS(fsys fs.FS, name string) (fs.FS, string, *FBXReport, error) {
	if !strings.EqualFold(path.Ext(name), ".fbx") {
		return fsys, name, nil, nil
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, "", nil, err
	}
	glb, rep, err := ConvertFBX(data, fsys, path.Dir(name))
	if err != nil {
		return nil, "", &rep, fmt.Errorf("%s: %w", name, err)
	}
	out := name + ".glb"
	return ReplaceFS(fsys, map[string][]byte{out: glb}), out, &rep, nil
}
