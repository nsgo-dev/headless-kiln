package physprop

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// Extension is the glTF extension physprop writes. Colliders name their node's mesh as geometry, so KHR_implicit_shapes is not needed. The extension follows the KHR_physics_rigid_bodies draft (https://github.com/KhronosGroup/glTF/pull/2424) and is listed in extensionsUsed only, so loaders without it still open the model.
const Extension = "KHR_physics_rigid_bodies"

// JointExtrasKey marks the attachment and pontoon nodes physprop adds, in their extras.
const JointExtrasKey = "kiln_physprop"

type khrMotion struct {
	Mass               float64    `json:"mass"`
	CenterOfMass       [3]float64 `json:"centerOfMass"`
	InertiaDiagonal    [3]float64 `json:"inertiaDiagonal"`
	InertiaOrientation [4]float64 `json:"inertiaOrientation"`
}

type khrGeometry struct {
	Node       int  `json:"node"`
	ConvexHull bool `json:"convexHull,omitempty"`
}

type khrCollider struct {
	Geometry        khrGeometry `json:"geometry"`
	PhysicsMaterial *int        `json:"physicsMaterial,omitempty"`
}

type khrNodeJoint struct {
	ConnectedNode   int  `json:"connectedNode"`
	Joint           int  `json:"joint"`
	EnableCollision bool `json:"enableCollision"`
}

type khrNode struct {
	Motion   *khrMotion    `json:"motion,omitempty"`
	Collider *khrCollider  `json:"collider,omitempty"`
	Joint    *khrNodeJoint `json:"joint,omitempty"`
}

type khrLimit struct {
	LinearAxes  []int    `json:"linearAxes,omitempty"`
	AngularAxes []int    `json:"angularAxes,omitempty"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
}

type khrDrive struct {
	Type           string   `json:"type"`
	Mode           string   `json:"mode"`
	Axis           int      `json:"axis"`
	MaxForce       *float64 `json:"maxForce,omitempty"`
	PositionTarget *float64 `json:"positionTarget,omitempty"`
	VelocityTarget *float64 `json:"velocityTarget,omitempty"`
	Stiffness      float64  `json:"stiffness,omitempty"`
	Damping        float64  `json:"damping,omitempty"`
}

type khrJoint struct {
	Limits []khrLimit `json:"limits"`
	Drives []khrDrive `json:"drives,omitempty"`
}

type khrMaterial struct {
	StaticFriction     float64 `json:"staticFriction"`
	DynamicFriction    float64 `json:"dynamicFriction"`
	Restitution        float64 `json:"restitution"`
	FrictionCombine    string  `json:"frictionCombine"`
	RestitutionCombine string  `json:"restitutionCombine"`
}

type khrRoot struct {
	PhysicsMaterials []khrMaterial `json:"physicsMaterials,omitempty"`
	PhysicsJoints    []khrJoint    `json:"physicsJoints,omitempty"`
}

func fp(v float64) *float64 { return &v }

var zero = fp(0)

// khrCombine maps Kiln's surface combine modes onto the extension's names.
var khrCombine = map[string]string{authorglb.SurfaceCombineAverage: "average", authorglb.SurfaceCombineMin: "minimum", authorglb.SurfaceCombineMax: "maximum", authorglb.SurfaceCombineMultiply: "multiply"}

// jointDescription builds j's limits and drives in the joint frame, whose X axis is j.Axis: a hinge turns and a slider moves along X only.
func jointDescription(j Joint) khrJoint {
	all := []int{0, 1, 2}
	var d khrJoint
	switch j.Type {
	case Hinge:
		d.Limits = []khrLimit{{LinearAxes: all, Min: zero, Max: zero}, {AngularAxes: []int{1, 2}, Min: zero, Max: zero}}
		if j.Limits != nil {
			d.Limits = append(d.Limits, khrLimit{AngularAxes: []int{0}, Min: fp(r9(j.Limits[0] * math.Pi / 180)), Max: fp(r9(j.Limits[1] * math.Pi / 180))})
		}
	case Slider:
		d.Limits = []khrLimit{{LinearAxes: []int{1, 2}, Min: zero, Max: zero}, {AngularAxes: all, Min: zero, Max: zero}}
		if j.Limits != nil {
			d.Limits = append(d.Limits, khrLimit{LinearAxes: []int{0}, Min: fp(j.Limits[0]), Max: fp(j.Limits[1])})
		}
	default:
		d.Limits = []khrLimit{{LinearAxes: all, Min: zero, Max: zero}, {AngularAxes: all, Min: zero, Max: zero}}
	}
	kind, unit := "linear", 1.0
	if j.Type == Hinge {
		kind, unit = "angular", math.Pi/180
	}
	if m := j.Motor; m != nil {
		damping := m.Damping
		if damping == 0 {
			damping = m.MaxForce
		}
		d.Drives = append(d.Drives, khrDrive{Type: kind, Mode: "force", Axis: 0, MaxForce: fp(m.MaxForce), VelocityTarget: fp(r9(m.Velocity * unit)), Damping: damping})
	}
	if s := j.Spring; s != nil {
		d.Drives = append(d.Drives, khrDrive{Type: kind, Mode: "force", Axis: 0, PositionTarget: fp(r9(s.Target * unit)), Stiffness: s.Stiffness, Damping: s.Damping})
	}
	return d
}

// splitGLB returns the JSON document and the BIN chunk of a binary glTF.
func splitGLB(glb []byte) (map[string]json.RawMessage, []byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, errors.New("truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, nil, errors.New("malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, nil, err
	}
	return doc, bin, nil
}

func packGLB(doc map[string]json.RawMessage, bin []byte) ([]byte, error) {
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	total := 12 + 8 + len(js)
	padded := bin
	if bin != nil {
		padded = append(slices.Clone(bin), make([]byte, (4-len(bin)%4)%4)...)
		total += 8 + len(padded)
	}
	var b bytes.Buffer
	w := func(v uint32) { _ = binary.Write(&b, binary.LittleEndian, v) }
	w(0x46546C67)
	w(2)
	w(uint32(total))
	w(uint32(len(js)))
	w(0x4E4F534A)
	b.Write(js)
	if bin != nil {
		w(uint32(len(padded)))
		w(0x004E4942)
		b.Write(padded)
	}
	return b.Bytes(), nil
}

// localTRS writes m, a node's local transform, as translation, rotation and scale when it is a rotation and translation only, and as a matrix otherwise.
func localTRS(node map[string]json.RawMessage, m world) error {
	r, s := m.rotation()
	set := func(k string, v any) error {
		raw, err := json.Marshal(v)
		node[k] = raw
		return err
	}
	if math.Abs(s[0]-1) < 1e-6 && math.Abs(s[1]-1) < 1e-6 && math.Abs(s[2]-1) < 1e-6 {
		t := m.translation()
		if err := set("translation", [3]float64{r9(t.X), r9(t.Y), r9(t.Z)}); err != nil {
			return err
		}
		return set("rotation", r9q(matQuat(r)))
	}
	var out [16]float64
	for i, v := range m {
		out[i] = r9(v)
	}
	return set("matrix", out)
}

// mulWorld returns a*b of affine column-major matrices.
func mulWorld(a, b world) world {
	var c world
	for col := range 4 {
		for row := range 4 {
			var s float64
			for k := range 4 {
				s += a[k*4+row] * b[col*4+k]
			}
			c[col*4+row] = s
		}
	}
	return c
}

func frameWorld(pivot, axis [3]float64) world {
	r := jointFrame(cadcore.Vec3{X: axis[0], Y: axis[1], Z: axis[2]})
	return world{r[0][0], r[1][0], r[2][0], 0, r[0][1], r[1][1], r[2][1], 0, r[0][2], r[1][2], r[2][2], 0, pivot[0], pivot[1], pivot[2], 1}
}

// writeKHR returns glb with an's bodies, colliders and joints as KHR_physics_rigid_bodies. Each joint adds two nodes at its pivot with their X axis along its axis: <joint>_frame under the node it holds the body to (or the body's parent, for the world), which carries the joint, and <joint>_attach under the body, its connected node, so a positive limit angle turns the body right-handedly about the axis. It patches the GLB's JSON, which keeps everything else in the file as it is: scenemodel.ExportGLB writes the extension with ExportOptions.Physics, but for the physics components of a built scene, re-exporting the whole model through scenemodel (https://github.com/nsgo-dev/nsgo-game/issues/4911).
func writeKHR(glb []byte, an *Analysis) ([]byte, error) {
	doc, bin, err := splitGLB(glb)
	if err != nil {
		return nil, err
	}
	var used []string
	if raw, ok := doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return nil, fmt.Errorf("extensionsUsed: %w", err)
		}
	}
	if slices.Contains(used, Extension) {
		return nil, fmt.Errorf("the model already has %s; run physprop on the model without it", Extension)
	}
	var nodes []map[string]json.RawMessage
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		return nil, fmt.Errorf("nodes: %w", err)
	}
	ext := make([]khrNode, len(nodes))
	root := khrRoot{}
	surfaces := map[string]authorglb.SurfaceType{}
	for _, s := range authorglb.BuiltinSurfaceTypes() {
		surfaces[s.Name] = s
	}
	matIndex := map[string]int{}
	material := func(surface string) *int {
		s, ok := surfaces[surface]
		if !ok {
			return nil
		}
		if i, ok := matIndex[surface]; ok {
			return &i
		}
		matIndex[surface] = len(root.PhysicsMaterials)
		root.PhysicsMaterials = append(root.PhysicsMaterials, khrMaterial{StaticFriction: s.StaticFriction, DynamicFriction: s.Friction, Restitution: s.Restitution, FrictionCombine: khrCombine[s.FrictionCombine], RestitutionCombine: khrCombine[s.BounceCombine]})
		i := matIndex[surface]
		return &i
	}
	for _, b := range an.Bodies {
		ext[b.Index].Motion = &khrMotion{Mass: b.Mass, CenterOfMass: b.CenterOfMass, InertiaDiagonal: b.InertiaDiagonal, InertiaOrientation: b.InertiaOrientation}
		mat := material(b.surface)
		if len(b.colliders) > 0 {
			for _, c := range b.colliders {
				info, _, _ := gltf.ParseNodeCollider(an.doc.Nodes[c])
				ext[c].Collider = &khrCollider{Geometry: khrGeometry{Node: c, ConvexHull: info.Kind != gltf.ColliderTriMesh}, PhysicsMaterial: mat}
			}
			continue
		}
		for _, d := range b.draws {
			ext[d].Collider = &khrCollider{Geometry: khrGeometry{Node: d, ConvexHull: true}, PhysicsMaterial: mat}
		}
	}
	for _, s := range an.Statics {
		ext[s.Index].Collider = &khrCollider{Geometry: khrGeometry{Node: s.Index}}
	}

	var scenes []map[string]json.RawMessage
	if raw, ok := doc["scenes"]; ok {
		if err := json.Unmarshal(raw, &scenes); err != nil {
			return nil, fmt.Errorf("scenes: %w", err)
		}
	}
	addChild := func(parent, child int) error {
		var ch []int
		if raw, ok := nodes[parent]["children"]; ok {
			if err := json.Unmarshal(raw, &ch); err != nil {
				return fmt.Errorf("node %d children: %w", parent, err)
			}
		}
		raw, err := json.Marshal(append(ch, child))
		nodes[parent]["children"] = raw
		return err
	}
	// addRoot puts a new top-level node into every scene that shows the top ancestor of node near.
	addRoot := func(near, child int) error {
		top := near
		for an.doc.Nodes[top].Parent >= 0 {
			top = an.doc.Nodes[top].Parent
		}
		for _, sc := range scenes {
			var roots []int
			if raw, ok := sc["nodes"]; ok {
				if err := json.Unmarshal(raw, &roots); err != nil {
					return fmt.Errorf("scene nodes: %w", err)
				}
			}
			if slices.Contains(roots, top) {
				raw, err := json.Marshal(append(roots, child))
				if err != nil {
					return err
				}
				sc["nodes"] = raw
			}
		}
		return nil
	}
	newNode := func(name, role string, local world) (int, error) {
		n := map[string]json.RawMessage{}
		nm, _ := json.Marshal(name)
		n["name"] = nm
		ex, _ := json.Marshal(map[string]string{JointExtrasKey: role})
		n["extras"] = ex
		if err := localTRS(n, local); err != nil {
			return 0, err
		}
		nodes = append(nodes, n)
		ext = append(ext, khrNode{})
		return len(nodes) - 1, nil
	}
	for k, j := range an.Joints {
		f := frameWorld(j.Pivot, j.Axis)
		parent := j.to
		if parent < 0 {
			parent = an.doc.Nodes[j.node].Parent
		}
		frameLocal := f
		if parent >= 0 {
			inv, ok := nodeWorld(an.doc.Nodes[parent]).inverse()
			if !ok {
				return nil, fmt.Errorf("joint %s: node %s has a degenerate transform", j.Name, an.doc.Nodes[parent].Name)
			}
			frameLocal = mulWorld(inv, f)
		}
		inv, ok := nodeWorld(an.doc.Nodes[j.node]).inverse()
		if !ok {
			return nil, fmt.Errorf("joint %s: node %s has a degenerate transform", j.Name, j.Node)
		}
		attach, err := newNode(j.Name+"_attach", "attach", mulWorld(inv, f))
		if err != nil {
			return nil, err
		}
		if err := addChild(j.node, attach); err != nil {
			return nil, err
		}
		frame, err := newNode(j.Name+"_frame", "frame", frameLocal)
		if err != nil {
			return nil, err
		}
		if parent >= 0 {
			err = addChild(parent, frame)
		} else {
			err = addRoot(j.node, frame)
		}
		if err != nil {
			return nil, err
		}
		ext[frame].Joint = &khrNodeJoint{ConnectedNode: attach, Joint: k}
		root.PhysicsJoints = append(root.PhysicsJoints, jointDescription(j))
	}
	// Each pontoon is an empty node under its body at its position, its radius in its extras: a world-aligned point the engine's buoyancy samples.
	for _, b := range an.Bodies {
		if b.Buoyancy == nil {
			continue
		}
		inv, ok := nodeWorld(an.doc.Nodes[b.Index]).inverse()
		if !ok {
			return nil, fmt.Errorf("body %s has a degenerate transform", b.Node)
		}
		for _, p := range b.Buoyancy.Pontoons {
			at := world{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, p.Position[0], p.Position[1], p.Position[2], 1}
			k, err := newNode(p.Name, "pontoon", mulWorld(inv, at))
			if err != nil {
				return nil, err
			}
			if nodes[k]["extras"], err = json.Marshal(map[string]any{JointExtrasKey: "pontoon", "radius": p.Radius, "forceShare": p.ForceShare}); err != nil {
				return nil, err
			}
			if err := addChild(b.Index, k); err != nil {
				return nil, err
			}
		}
	}

	for i, e := range ext {
		if e == (khrNode{}) {
			continue
		}
		exts := map[string]json.RawMessage{}
		if raw, ok := nodes[i]["extensions"]; ok {
			if err := json.Unmarshal(raw, &exts); err != nil {
				return nil, fmt.Errorf("node %d extensions: %w", i, err)
			}
		}
		raw, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		exts[Extension] = raw
		if nodes[i]["extensions"], err = json.Marshal(exts); err != nil {
			return nil, err
		}
	}
	rootExts := map[string]json.RawMessage{}
	if raw, ok := doc["extensions"]; ok {
		if err := json.Unmarshal(raw, &rootExts); err != nil {
			return nil, fmt.Errorf("extensions: %w", err)
		}
	}
	for key, v := range map[string]any{"nodes": nodes, "extensionsUsed": append(used, Extension)} {
		if doc[key], err = json.Marshal(v); err != nil {
			return nil, err
		}
	}
	if len(root.PhysicsMaterials) > 0 || len(root.PhysicsJoints) > 0 {
		if rootExts[Extension], err = json.Marshal(root); err != nil {
			return nil, err
		}
		if doc["extensions"], err = json.Marshal(rootExts); err != nil {
			return nil, err
		}
	}
	if scenes != nil {
		if doc["scenes"], err = json.Marshal(scenes); err != nil {
			return nil, err
		}
	}
	return packGLB(doc, bin)
}
