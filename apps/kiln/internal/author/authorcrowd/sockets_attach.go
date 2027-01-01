package authorcrowd

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SocketAttachment is a model to hang from a node of another.
type SocketAttachment struct {
	// Name is the name its node takes, with a number after it when that is taken; GLB is the model.
	Name string
	GLB  []byte
	// Target names the bone, socket or other node it hangs from.
	Target string
	// KeepFingers leaves the fingers of a hand it goes into as the clips have them.
	KeepFingers bool
}

// Where AttachModels puts a model.
const (
	// AttachPalm is in the palm of a hand with finger joints, where kiln grip puts a prop.
	AttachPalm = "palm"
	// AttachHand is through the middle of a hand without finger joints.
	AttachHand = "hand"
	// AttachSocket is at a socket's own transform.
	AttachSocket = "socket"
	// AttachNode is at the origin and axes of any other bone or node.
	AttachNode = "node"
)

// SocketAttachReport is what AttachModels did with one model.
type SocketAttachReport struct {
	// Node is the name of the node that holds the model, NodeIndex its index and Parent the node it hangs from, empty for the scene.
	Node      string `json:"node"`
	NodeIndex int    `json:"nodeIndex"`
	Target    string `json:"target"`
	Parent    string `json:"parent,omitempty"`
	// Place is one of AttachPalm, AttachHand, AttachSocket and AttachNode, and Grip whether the model's socket_grip node went there rather than its origin.
	Place       string     `json:"place"`
	Grip        bool       `json:"grip"`
	Translation [3]float64 `json:"translation"`
	Rotation    [4]float64 `json:"rotation"`
	Scale       [3]float64 `json:"scale"`
	Triangles   int        `json:"triangles"`
	Materials   int        `json:"materials"`
	Textures    int        `json:"textures"`
	// Skins is how many skins of its own the model brought, and Clips the names its animation clips have now.
	Skins int      `json:"skins,omitempty"`
	Clips []string `json:"clips,omitempty"`
	// Handle is whether a hand holds it by the handle found from its shape, having no socket_grip node.
	Handle bool `json:"handle,omitempty"`
	// Closed are the clips in which the fingers of the hand it hangs from now close round it.
	Closed []string `json:"closed,omitempty"`
	// Prefix is what the model's node names begin with now, when one of them was taken.
	Prefix string `json:"prefix,omitempty"`
	// Dropped are the glTF extensions of the model that were left out.
	Dropped []string `json:"dropped,omitempty"`
	// SocketClips are the clips that move the target socket itself, which the model does not follow.
	SocketClips []string `json:"socketClips,omitempty"`
}

// ParseSocketAttachment splits "model.glb:node" into the model's path and the node's name, either of which may hold colons of its own.
func ParseSocketAttachment(raw string) (model, target string, err error) {
	i := strings.Index(strings.ToLower(raw), ".glb:")
	if i <= 0 {
		return "", "", fmt.Errorf("want model.glb:node, a .glb file and the bone or socket to hang it from, got %q", raw)
	}
	model, target = raw[:i+len(".glb")], strings.TrimSpace(raw[i+len(".glb:"):])
	if target == "" {
		return "", "", fmt.Errorf("%q names no bone or socket after the file", raw)
	}
	return model, target, nil
}

// AttachModels hangs models from nodes of a GLB: their nodes, meshes, materials, textures, skins and clips are added after its own, which stay as they are, so its skins, clips, morph targets, LODs, extras and extensions do not change, but for the finger joints of a hand that takes hold of a model, which close round it in every clip. A model goes under the bone it names, or beside the socket it names, since NSGo Game draws nothing below a socket.
func AttachModels(glb []byte, models []SocketAttachment) ([]byte, []SocketAttachReport, error) {
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil {
		return nil, nil, err
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, nil, err
	}
	// Every target is looked up in the model as it came, so a node of an attached model never takes the place of one.
	targets := make([]int, len(models))
	for i, m := range models {
		if targets[i], err = g.attachTarget(m.Target); err != nil {
			return nil, nil, fmt.Errorf("attach %s: %w", m.Name, err)
		}
	}
	var reps []SocketAttachReport
	for i, m := range models {
		rep, err := g.attachModel(doc, targets[i], m)
		if err != nil {
			return nil, nil, fmt.Errorf("attach %s: %w", m.Name, err)
		}
		reps = append(reps, rep)
	}
	out, err := g.Encode()
	if err != nil {
		return nil, nil, err
	}
	durs := make([]float64, len(doc.Animations))
	for i := range durs {
		durs[i] = float64(doc.Animations[i].Duration)
	}
	if err := g.closeHands(out, models, reps, durs); err != nil {
		return nil, nil, err
	}
	if slices.ContainsFunc(reps, func(r SocketAttachReport) bool { return len(r.Closed) > 0 }) {
		if out, err = g.Encode(); err != nil {
			return nil, nil, err
		}
	}
	return out, reps, nil
}

// maxAttachNames is how many names attachTarget offers for one it does not find.
const maxAttachNames = 12

// attachTarget returns the node called name, or an error with the names it may have meant: the bone of that humanoid role, the nearest spelling, those that hold a word of it, and else the sockets and bones there are.
func (g *GlbSocketDoc) attachTarget(name string) (int, error) {
	if i := g.findNodeByName(name); i >= 0 {
		return i, nil
	}
	var all, sockets, bones []string
	for i, n := range g.Nodes {
		if n.Name == "" {
			continue
		}
		all = append(all, n.Name)
		switch {
		case g.SkinJoints[i]:
			bones = append(bones, n.Name)
		case g.IsSocketNode(i):
			sockets = append(sockets, n.Name)
		}
	}
	var likely []string
	offer := func(s string) {
		if s != "" && !slices.Contains(likely, s) {
			likely = append(likely, s)
		}
	}
	role := authormeshislands.ClassifyHumanoidBone(name)
	for _, b := range bones {
		if role != "" && authormeshislands.ClassifyHumanoidBone(b) == role {
			offer(b)
		}
	}
	offer(formspec.Nearest(name, all))
	want := strings.ToLower(name)
	for _, n := range all {
		if s := strings.ToLower(n); strings.Contains(s, want) || len(s) > 2 && strings.Contains(want, s) {
			offer(n)
		}
	}
	quoted := func(names []string) string {
		more := ""
		if n := len(names) - maxAttachNames; n > 0 {
			names, more = names[:maxAttachNames], fmt.Sprintf(" and %d more", n)
		}
		return `"` + strings.Join(names, `", "`) + `"` + more
	}
	switch {
	case len(likely) > 0:
		return -1, fmt.Errorf("the model has no node %q; did you mean %s?", name, quoted(likely))
	case len(sockets)+len(bones) > 0:
		return -1, fmt.Errorf("the model has no node %q; its sockets and bones are %s", name, quoted(append(sockets, bones...)))
	case len(all) > 0:
		return -1, fmt.Errorf("the model has no node %q; its nodes are %s", name, quoted(all))
	}
	return -1, fmt.Errorf("the model has no node %q, nor any other with a name", name)
}

// attachModel hangs m from node target of g, whose document as loaded is doc.
func (g *GlbSocketDoc) attachModel(doc *gltf.Document, target int, m SocketAttachment) (SocketAttachReport, error) {
	rep := SocketAttachReport{Target: g.Nodes[target].Name}
	src, err := DecodeGLBSocketDoc(m.GLB)
	if err != nil {
		return rep, err
	}
	prop, err := modelfile.Load(m.GLB, nil)
	if err != nil {
		return rep, err
	}
	tris, grip := animbvh.PropTriangles(prop, -1)
	if len(tris) == 0 {
		return rep, errors.New("it holds no triangles")
	}
	rep.Triangles, rep.Grip = len(tris), grip != nil
	rep.Materials, rep.Textures, rep.Skins = len(prop.Materials), len(prop.Textures), len(prop.Skins)

	parent, world, err := g.attachPlace(doc, target, tris, grip, &rep)
	if err != nil {
		return rep, err
	}
	local := world
	if parent >= 0 {
		rep.Parent = g.Nodes[parent].Name
		inv, ok := authormeshislands.Mat4Inverse(g.worldMatrix(parent))
		if !ok {
			return rep, fmt.Errorf("the node %q it would hang from is scaled to nothing", rep.Parent)
		}
		local = authormeshislands.Mat4Mul(inv, world)
	}
	t, r, s := authormeshislands.Mat4DecomposeTRS(local)
	for k, v := range authormeshislands.Mat4FromTRS(t, r, s) {
		if math.Abs(v-local[k]) > 1e-3*max(1, math.Abs(s[0]), math.Abs(s[1]), math.Abs(s[2])) {
			return rep, fmt.Errorf("the node %q it would hang from is scaled unevenly at an angle, which would shear it", rep.Parent)
		}
	}
	rep.Translation, rep.Rotation, rep.Scale = authormeshislands.RoundVec3(t), authormeshislands.RoundQuat(r), [3]float64{roundScale(s[0]), roundScale(s[1]), roundScale(s[2])}

	// The mount's name and the model's node names must not be ones g has: clips, poses and sockets find nodes by name.
	names := map[string]bool{}
	for _, n := range g.Nodes {
		names[n.Name] = true
	}
	clash := func(prefix string) bool {
		for _, n := range src.Nodes {
			if n.Name != "" && names[prefixNodeName(prefix, n.Name)] {
				return true
			}
		}
		return false
	}
	label := freeName(attachNodeName(m.Name), func(s string) bool { return names[s] || clash("") && clash(s) })
	if clash("") {
		rep.Prefix = label
		for i, n := range src.Nodes {
			if n.Name == "" {
				continue
			}
			if err := src.setNodeName(i, prefixNodeName(rep.Prefix, n.Name)); err != nil {
				return rep, err
			}
		}
	}
	// A file's root often has the file's name.
	rep.Node = label
	if src.hasNode(label) {
		rep.Node = freeName(label+"_mount", func(s string) bool { return names[s] || src.hasNode(s) })
	}
	if src.Doc["nodes"], err = json.Marshal(src.RawNodes); err != nil {
		return rep, err
	}
	first, dropped, err := g.appendModel(src.Doc, src.Bin, label)
	if err != nil {
		return rep, err
	}
	rep.Dropped = dropped
	for j := range src.SkinJoints {
		g.SkinJoints[first+j] = true
	}
	if rep.Clips, err = g.lastClips(len(prop.Animations)); err != nil {
		return rep, err
	}

	children := make([]int, len(src.sceneNodes))
	for i, c := range src.sceneNodes {
		children[i] = first + c
	}
	mount := map[string]any{"name": rep.Node, "children": children}
	if rep.Translation != [3]float64{} {
		mount["translation"] = rep.Translation
	}
	if !authormeshislands.QuatIsIdentity(rep.Rotation) {
		mount["rotation"] = authormeshislands.QuatNormalize(rep.Rotation)
	}
	if rep.Scale != [3]float64{1, 1, 1} {
		mount["scale"] = rep.Scale
	}
	raw, err := json.Marshal(mount)
	if err != nil {
		return rep, err
	}
	rep.NodeIndex = len(g.RawNodes)
	g.RawNodes = append(g.RawNodes, raw)
	if err := g.viewNodes(rep.NodeIndex); err != nil {
		return rep, err
	}
	if err := g.attachChild(rep.NodeIndex, parent); err != nil {
		return rep, err
	}
	g.rebuildParents()
	return rep, nil
}

// attachPlace returns the node a model hangs from and the model-space matrix of the model's origin at rest. The model keeps the size it has in its file whatever scale the skeleton has, except for a scale the socket itself gives.
func (g *GlbSocketDoc) attachPlace(doc *gltf.Document, target int, tris [][3][3]float64, grip *math3d.Mat4, rep *SocketAttachReport) (parent int, world [16]float64, err error) {
	socket := animbvh.HeldSocket(tris)
	if grip != nil {
		socket = *grip
	}
	parent, down, offset := partPlace(doc, target)
	if parent == target {
		if side := g.handSide(target); side >= 0 {
			place, palm, ok, err := animbvh.PlaceHeldProp(doc, target, side, tris, socket)
			if err != nil {
				return 0, world, err
			}
			if ok {
				if grip == nil {
					_, rep.Handle = animbvh.HandleSocket(tris)
				}
				rep.Place = AttachHand
				if palm {
					rep.Place = AttachPalm
				}
				return target, authormeshislands.Mat4FromTRS(place.Translation, place.Rotation, place.Scale), nil
			}
		}
		rep.Place = AttachNode
		if grip == nil {
			socket = math3d.Mat4Identity()
		}
		return target, authormeshislands.Mat4Mul(rigidMat4(g.worldMatrix(target)), gripFrame(socket)), nil
	}

	rep.Place = AttachSocket
	rep.SocketClips = g.clipsMoving(target)
	at := authormeshislands.Mat4Identity()
	if parent >= 0 {
		at = g.worldMatrix(parent)
	}
	for _, next := range append(down, offset) {
		at = authormeshislands.Mat4Mul(at, transformMat4(next))
	}
	_, _, scale := g.localTRS(target)
	for k, by := range [3]float32{offset.Scale.X, offset.Scale.Y, offset.Scale.Z} {
		scale[k] *= float64(by)
	}
	world = authormeshislands.Mat4Mul(rigidMat4(at), authormeshislands.Mat4FromTRS([3]float64{}, [4]float64{0, 0, 0, 1}, scale))
	return parent, authormeshislands.Mat4Mul(world, gripFrame(socket)), nil
}

// partPlace is scenecore8.PartPlace for node target of doc: the index of the node a part for it hangs from, -1 for the scene, and the transforms from there to target.
func partPlace(doc *gltf.Document, target int) (parent int, down []math3d.Transform, offset math3d.Transform) {
	root := scene3d.NewNode("")
	nodes := make([]*scene3d.Node, len(doc.Nodes))
	index := map[*scene3d.Node]int{root: -1}
	for i, n := range doc.Nodes {
		nodes[i] = scene3d.NewNode(n.Name)
		nodes[i].SetLocal(math3d.Transform{Pos: n.Translation, Rot: n.Rotation, Scale: n.Scale})
		if n.Extras != nil {
			nodes[i].SetAttachment(scenemodel.ExtrasAttachmentKey, n.Extras)
		}
		index[nodes[i]] = i
	}
	for i, n := range doc.Nodes {
		up := root
		if n.Parent >= 0 {
			up = nodes[n.Parent]
		}
		// gltf.Load refuses a node below itself, the one thing AddChild fails for.
		_ = up.AddChild(nodes[i])
	}
	from, down, offset := scenecore8.PartPlace(nodes[target])
	return index[from], down, offset
}

// transformMat4 is the matrix of t.
func transformMat4(t math3d.Transform) [16]float64 {
	return authormeshislands.Mat4FromTRS(
		[3]float64{float64(t.Pos.X), float64(t.Pos.Y), float64(t.Pos.Z)},
		[4]float64{float64(t.Rot.X), float64(t.Rot.Y), float64(t.Rot.Z), float64(t.Rot.W)},
		[3]float64{float64(t.Scale.X), float64(t.Scale.Y), float64(t.Scale.Z)})
}

// handSide returns 0 when node idx is a left hand's bone, 1 when it is a right hand's, and -1 otherwise.
func (g *GlbSocketDoc) handSide(idx int) int {
	if len(g.SkinJoints) > 0 && !g.SkinJoints[idx] {
		return -1
	}
	return slices.Index([]string{"LeftHand", "RightHand"}, authormeshislands.ClassifyHumanoidBone(g.Nodes[idx].Name))
}

// clipsMoving returns the names of the clips with a channel on node idx.
func (g *GlbSocketDoc) clipsMoving(idx int) []string {
	var clips []struct {
		Name     string `json:"name"`
		Channels []struct {
			Target struct {
				Node *int `json:"node"`
			} `json:"target"`
		} `json:"channels"`
	}
	if json.Unmarshal(g.Doc["animations"], &clips) != nil {
		return nil
	}
	var out []string
	for i, c := range clips {
		for _, ch := range c.Channels {
			if ch.Target.Node != nil && *ch.Target.Node == idx {
				name := c.Name
				if name == "" {
					name = fmt.Sprintf("#%d", i)
				}
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// lastClips returns the names of the document's last n clips.
func (g *GlbSocketDoc) lastClips(n int) ([]string, error) {
	if n == 0 {
		return nil, nil
	}
	var clips []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(g.Doc["animations"], &clips); err != nil {
		return nil, err
	}
	var out []string
	for i := len(clips) - n; i < len(clips); i++ {
		name := clips[i].Name
		if name == "" {
			name = fmt.Sprintf("#%d", i)
		}
		out = append(out, name)
	}
	return out, nil
}

func (g *GlbSocketDoc) hasNode(name string) bool {
	return slices.ContainsFunc(g.Nodes, func(n authormeshislands.GlbNodeView) bool { return n.Name == name })
}

func (g *GlbSocketDoc) setNodeName(idx int, name string) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(g.RawNodes[idx], &m); err != nil {
		return err
	}
	raw, err := json.Marshal(name)
	if err != nil {
		return err
	}
	m["name"] = raw
	if g.RawNodes[idx], err = json.Marshal(m); err != nil {
		return err
	}
	g.Nodes[idx].Name = name
	return nil
}

// prefixNodeName puts prefix before name, after the socket_ of a socket's name: what a name ends in, such as _LOD1, -colonly or -socket, has a meaning too.
func prefixNodeName(prefix, name string) string {
	switch {
	case prefix == "":
		return name
	case authormeshislands.IsSocketPrefix(name):
		at := strings.Index(name, "_") + 1
		return name[:at] + prefix + "_" + name[at:]
	}
	return prefix + "_" + name
}

// attachNodeName is name for the node that holds a model.
func attachNodeName(name string) string {
	if name = strings.TrimSpace(name); name == "" {
		return "attachment"
	}
	return scenecore8.PartNodeName(name)
}

// gripFrame returns the matrix that takes a model to the frame of its socket_grip node, without the node's scale.
func gripFrame(socket math3d.Mat4) [16]float64 {
	var m [16]float64
	for k, v := range socket {
		m[k] = float64(v)
	}
	inv, _ := authormeshislands.Mat4Inverse(rigidMat4(m))
	return inv
}

// rigidMat4 is the position and turn of m without its scale.
func rigidMat4(m [16]float64) [16]float64 {
	t, r, _ := authormeshislands.Mat4DecomposeTRS(m)
	return authormeshislands.Mat4FromTRS(t, r, [3]float64{1, 1, 1})
}

// roundScale rounds a scale to seven significant digits, which keeps the 0.01 of a skeleton in centimetres and the 100 that undoes it exact.
func roundScale(v float64) float64 {
	if v == 0 {
		return 0
	}
	unit := math.Pow(10, 7-math.Ceil(math.Log10(math.Abs(v))))
	return math.Round(v*unit) / unit
}
