// Package collada reads Collada 1.4 and 1.5 documents (.dae) far enough to import the models DCC tools and asset stores export: the visual scene's node hierarchy and transforms, polygon geometry of any primitive with shared inputs and offsets, common-profile effects mapped to metallic-roughness materials, images by path, skin and morph controllers, and node and morph weight animations sampled at their keys, all in the document's own unit and up axis. It reports what it leaves out as warnings. Write writes such a scene back as a Collada 1.4.1 document Read reads to the same scene. It imports only the standard library.
package collada

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Warning is one feature of a document the reader left out or approximated.
type Warning struct {
	// Kind names the feature, such as morph, camera_light, interpolation or texture_slot.
	Kind string `json:"kind"`
	// Target names the element it was found on.
	Target string `json:"target,omitempty"`
	// Detail says what was done instead.
	Detail string `json:"detail,omitempty"`
}

// Scene is a document's visual scene with its geometry, materials, skins and clips.
type Scene struct {
	// Version is the document's Collada version, such as 1.4.1.
	Version string
	// Tool is the authoring tool its asset names.
	Tool string
	// Meter is metres per unit, from asset/unit.
	Meter float64
	// UpAxis is X, Y or Z, from asset/up_axis.
	UpAxis    string
	Roots     []*Node
	Materials []*Material
	Clips     []*Clip
	Warnings  []Warning
	// Polygons counts the polygons of every geometry instanced.
	Polygons int
}

// Node is a node of the visual scene.
type Node struct {
	Name, ID, SID string
	// Joint reports a node of type JOINT.
	Joint bool
	// Matrix is the node's local transform, its transform elements composed in document order.
	Matrix    polymesh.Mat4
	Instances []*Instance
	Children  []*Node

	xforms []xform
}

// Instance is a geometry a node draws, directly or through a skin controller.
type Instance struct {
	Mesh *Mesh
	// Materials gives, per group of Mesh, the index of its bound material in Scene.Materials, -1 when the instance binds none.
	Materials []int
	// UVSets gives, per group of Mesh, the UV set each texcoord semantic of its material reads (Texture.UVSet), by set number; a semantic it does not name reads Mesh.UVs.
	UVSets []map[string]int
	// Skin, when set, deforms the mesh; the mesh's points are then in the skin's bind shape, bind_shape_matrix applied.
	Skin *Skin
	// Morph, when set, names the targets of Mesh.Targets and their weights.
	Morph *Morph
}

// Mesh is a geometry's surface welded into vertices.
type Mesh struct {
	Name string
	// Positions, and per vertex Normals, UVs (v up, as Collada writes them) and Colors, nil when the geometry has none.
	Positions [][3]float64
	Normals   [][3]float64
	UVs       [][2]float64
	Colors    [][4]float64
	// UVSet is the number of the UV set UVs holds, the lowest of the geometry's, and MoreUVs are the others in the order of their numbers. A group without one of them has its lowest there.
	UVSet   int
	MoreUVs []UVSet
	// Points is, per vertex, the index of its position in the geometry's POSITION source, which a skin's weights index.
	Points []int
	Groups []Group
	// Targets are the morph targets of an instance's Morph, nil for a geometry drawn as it is.
	Targets []Target
}

// UVSet is one set of texture coordinates per vertex, v up, and its number.
type UVSet struct {
	Set int
	UVs [][2]float64
}

// Group is the triangles of one primitive element's material symbol.
type Group struct {
	Symbol  string
	Indices []uint32
	// Faces holds the corner count of each polygon Indices was split from, in order: a polygon of n corners is the next n-2 triangles.
	Faces []uint32
}

// Skin is a skin controller bound to a skeleton.
type Skin struct {
	Name   string
	Joints []*Node
	// InverseBind is each joint's inverse bind matrix.
	InverseBind []polymesh.Mat4
	// Weights holds, per position of the geometry, its joint influences; a negative joint is the bind shape itself.
	Weights [][]Influence
}

// Influence is one joint's weight on a vertex.
type Influence struct {
	Joint  int
	Weight float64
}

// Clip is an animation clip: the local matrix of each node it moves, and the weights of each morph it keys, at each of its times, in seconds.
type Clip struct {
	Name     string
	Times    []float64
	Channels []Channel
	Weights  []WeightChannel
}

// WeightChannel is one morph's weights, every target's, at its clip's times.
type WeightChannel struct {
	Morph  *Morph
	Values [][]float64
}

// Channel is one node's local matrices at its clip's times.
type Channel struct {
	Node     *Node
	Matrices []polymesh.Mat4
}

type xform struct {
	kind string
	sid  string
	v    []float64
}

type reader struct {
	root   *elem
	ids    map[string]*elem
	dir    string
	sc     *Scene
	warned map[string]bool
	meshes map[string]*Mesh
	mats   map[string]int
	nodes  []*Node
	inst   int
	// pending binds skins once every node exists.
	pending []func()
	// morphs holds each morph controller read, and morphWeights the controller of each MORPH_WEIGHT source, by id.
	morphs       map[*elem]*morphState
	morphWeights map[string]*elem
}

// maxInstances bounds the nodes instance_node may copy in, so a document instancing itself cannot grow without end.
const maxInstances = 1 << 16

// Read reads a Collada document; dir is its directory in the file system its image paths resolve in ("." for the root).
func Read(data []byte, dir string) (*Scene, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	if root.name != "COLLADA" {
		return nil, fmt.Errorf("collada: the root element is <%s>, not <COLLADA>", root.name)
	}
	r := &reader{root: root, ids: map[string]*elem{}, dir: dir, warned: map[string]bool{}, meshes: map[string]*Mesh{}, mats: map[string]int{}, morphs: map[*elem]*morphState{}, morphWeights: map[string]*elem{}}
	r.sc = &Scene{Version: root.attr("version"), Meter: 1, UpAxis: "Y"}
	var index func(e *elem)
	index = func(e *elem) {
		if id := e.attr("id"); id != "" {
			if _, dup := r.ids[id]; !dup {
				r.ids[id] = e
			}
		}
		for _, k := range e.kids {
			index(k)
		}
	}
	index(root)
	asset := root.child("asset")
	if u := asset.child("unit"); u != nil {
		if m := u.attr("meter"); m != "" {
			var v float64
			if _, err := fmt.Sscan(m, &v); err == nil && v > 0 && v < 1e9 {
				r.sc.Meter = v
			} else {
				r.warn("unit", "asset", fmt.Sprintf("unit meter %q is not a positive number; read as metres", m))
			}
		}
	}
	switch up := strings.ToUpper(strings.TrimSpace(asset.child("up_axis").str())); up {
	case "", "Y_UP":
	case "Z_UP":
		r.sc.UpAxis = "Z"
	case "X_UP":
		r.sc.UpAxis = "X"
	default:
		r.warn("up_axis", "asset", fmt.Sprintf("up_axis %q read as Y_UP", up))
	}
	r.sc.Tool = asset.path("contributor", "authoring_tool").str()
	vs := r.ids[urlID(root.path("scene", "instance_visual_scene").attr("url"))]
	if vs == nil {
		// A document without a scene element draws its first visual scene, as importers do.
		vs = root.path("library_visual_scenes", "visual_scene")
	}
	if vs == nil {
		return nil, fmt.Errorf("collada: the document has no visual scene")
	}
	for _, n := range vs.all("node") {
		if node := r.node(n, 0); node != nil {
			r.sc.Roots = append(r.sc.Roots, node)
		}
	}
	// Instances bind skins after every node exists, as skeletons may come later in the document.
	for _, p := range r.pending {
		p()
	}
	r.animations()
	if r.sc.Polygons == 0 {
		return r.sc, fmt.Errorf("collada: the visual scene draws no polygons")
	}
	return r.sc, nil
}

func (r *reader) warn(kind, target, detail string) {
	key := kind + "\x00" + target + "\x00" + detail
	if r.warned[key] {
		return
	}
	r.warned[key] = true
	r.sc.Warnings = append(r.sc.Warnings, Warning{Kind: kind, Target: target, Detail: detail})
}

// node reads node element e and what it instances.
func (r *reader) node(e *elem, depth int) *Node {
	r.inst++
	if depth > maxDepth || r.inst > maxInstances {
		r.warn("hierarchy", e.attr("id"), "the node hierarchy is too deep or instances too many nodes; the rest is left out")
		return nil
	}
	n := &Node{Name: e.attr("name"), ID: e.attr("id"), SID: e.attr("sid"), Joint: e.attr("type") == "JOINT"}
	if n.Name == "" {
		n.Name = n.ID
	}
	if n.Name == "" {
		n.Name = fmt.Sprintf("node_%d", len(r.nodes)+1)
	}
	r.nodes = append(r.nodes, n)
	label := n.Name
	for _, k := range e.kids {
		switch k.name {
		case "matrix", "translate", "rotate", "scale", "lookat", "skew":
			v := k.floats()
			want := map[string]int{"matrix": 16, "translate": 3, "rotate": 4, "scale": 3, "lookat": 9, "skew": 7}[k.name]
			if len(v) != want {
				r.warn("transform", label, fmt.Sprintf("<%s> holds %d numbers, not %d; left out", k.name, len(v), want))
				continue
			}
			if k.name == "skew" {
				r.warn("transform", label, "<skew> is left out")
				continue
			}
			n.xforms = append(n.xforms, xform{kind: k.name, sid: k.attr("sid"), v: v})
		case "node":
			if c := r.node(k, depth+1); c != nil {
				n.Children = append(n.Children, c)
			}
		case "instance_node":
			if src := r.ids[urlID(k.attr("url"))]; src != nil && src.name == "node" {
				if c := r.node(src, depth+1); c != nil {
					n.Children = append(n.Children, c)
				}
			} else {
				r.warn("instance_node", label, fmt.Sprintf("instance_node %s names no node; left out", k.attr("url")))
			}
		case "instance_geometry":
			if in := r.geometryInstance(k, label); in != nil {
				n.Instances = append(n.Instances, in)
			}
		case "instance_controller":
			r.controllerInstance(n, k, label)
		case "instance_camera", "instance_light":
			r.warn("camera_light", label, "kept as a node without its "+strings.TrimPrefix(k.name, "instance_"))
		}
	}
	n.Matrix = composeXforms(n.xforms)
	if !n.Matrix.Finite() {
		r.warn("transform", label, "the transform is not finite; read as the identity")
		n.Matrix = polymesh.Identity()
	}
	return n
}

// composeXforms multiplies a node's transform elements in document order, as Collada composes them.
func composeXforms(xs []xform) polymesh.Mat4 {
	m := polymesh.Identity()
	for _, x := range xs {
		m = m.Mul(xformMatrix(x))
	}
	return m
}

func xformMatrix(x xform) polymesh.Mat4 {
	v := x.v
	switch x.kind {
	case "matrix":
		return polymesh.FromRows([16]float64(v))
	case "translate":
		return polymesh.Translate([3]float64(v))
	case "scale":
		return polymesh.Scale([3]float64(v))
	case "rotate":
		return polymesh.Rotate([3]float64(v[:3]), v[3])
	case "lookat":
		// The camera at eye looking at interest with up: its -Z points at interest.
		eye, at, up := [3]float64(v[0:3]), [3]float64(v[3:6]), [3]float64(v[6:9])
		f := norm(sub(at, eye))
		s := norm(cross(f, up))
		u := cross(s, f)
		return polymesh.Mat4{s[0], s[1], s[2], 0, u[0], u[1], u[2], 0, -f[0], -f[1], -f[2], 0, eye[0], eye[1], eye[2], 1}
	}
	return polymesh.Identity()
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func norm(a [3]float64) [3]float64 {
	l := a[0]*a[0] + a[1]*a[1] + a[2]*a[2]
	if l == 0 {
		return a
	}
	l = 1 / math.Sqrt(l)
	return [3]float64{a[0] * l, a[1] * l, a[2] * l}
}

// bindMaterials returns the material bound to each group of m by the instance's bind_material, the instance_material whose symbol is the group's, and the UV sets its bind_vertex_input elements give the material's texcoord semantics.
func (r *reader) bindMaterials(inst *elem, m *Mesh, label string) ([]int, []map[string]int) {
	bound := map[string]string{}
	uvs := map[string]map[string]int{}
	for _, im := range inst.path("bind_material", "technique_common").all("instance_material") {
		bound[im.attr("symbol")] = urlID(im.attr("target"))
		sets := map[string]int{}
		for _, in := range im.all("bind_vertex_input") {
			if in.attr("input_semantic") == "TEXCOORD" {
				sets[in.attr("semantic")] = in.intAttr("input_set", 0)
			}
		}
		uvs[im.attr("symbol")] = sets
	}
	out := make([]int, len(m.Groups))
	sets := make([]map[string]int, len(m.Groups))
	for i, g := range m.Groups {
		out[i] = -1
		target, ok := bound[g.Symbol]
		if !ok {
			// Some exporters bind by the material's own id instead of a symbol.
			if _, isMat := r.ids[g.Symbol]; isMat && r.ids[g.Symbol].name == "material" {
				target, ok = g.Symbol, true
			}
		}
		if !ok {
			if g.Symbol != "" {
				r.warn("material", label, fmt.Sprintf("material symbol %s is not bound; drawn without a material", g.Symbol))
			}
			continue
		}
		out[i] = r.material(target, label)
		sets[i] = uvs[g.Symbol]
	}
	return out, sets
}

func (r *reader) geometryInstance(k *elem, label string) *Instance {
	m := r.geometry(urlID(k.attr("url")), label)
	if m == nil {
		return nil
	}
	in := &Instance{Mesh: m}
	in.Materials, in.UVSets = r.bindMaterials(k, m, label)
	return in
}

// resolveImage turns an image's init_from URI into a path in the file system relative to its root: file URLs and percent escapes are decoded, and a path relative to the document is joined to its directory.
func (r *reader) resolveImage(uri string) string {
	s := strings.TrimSpace(uri)
	if u, err := url.PathUnescape(s); err == nil {
		s = u
	}
	s = strings.TrimPrefix(s, "file://")
	s = strings.ReplaceAll(s, "\\", "/")
	if len(s) > 2 && s[0] == '/' && s[2] == ':' {
		s = s[1:]
	}
	if path.IsAbs(s) || len(s) > 1 && s[1] == ':' {
		return s
	}
	return path.Clean(path.Join(r.dir, s))
}
