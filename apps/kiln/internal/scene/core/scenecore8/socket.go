package scenecore8

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// nodeSocket returns the socket n is, its Offset, Rotation and Scale the ones its extras.socket adds to n's transform. A node that extras.socket false keeps from being a socket still counts when its name is a socket's, since most of Kiln's outputs do not carry node extras.
func nodeSocket(n *scene3d.Node) (gltf.NodeSocket, bool) {
	if extras, ok := scene3d.AttachmentAs[json.RawMessage](n, scenemodel.ExtrasAttachmentKey); ok {
		if s, ok, err := gltf.ParseNodeSocket(gltf.Node{Name: n.Name, Extras: extras}); ok && err == nil {
			return s, true
		}
	}
	s, ok, err := gltf.ParseNodeSocket(gltf.Node{Name: n.Name})
	return s, ok && err == nil
}

// aboveSockets returns the nearest node at or above n with no socket at or above it, and the transforms that lead from it down to n.
func aboveSockets(n *scene3d.Node) (*scene3d.Node, []math3d.Transform) {
	parent := n
	var down, at []math3d.Transform
	for cur := n; cur != nil && cur.Parent() != nil; cur = cur.Parent() {
		down = append(down, cur.Local)
		if _, ok := nodeSocket(cur); ok {
			parent, at = cur.Parent(), at[:0]
			for i := len(down) - 1; i >= 0; i-- {
				at = append(at, down[i])
			}
		}
	}
	return parent, at
}

// socketBone returns the node called name that a socket n outside it is bound to by extras.socket.bone, the nearest in the tree, or nil when there is none or n already hangs from it.
func socketBone(n *scene3d.Node, name string) *scene3d.Node {
	if name == "" {
		return nil
	}
	for up := n; up != nil; up = up.Parent() {
		if up.Name == name {
			return nil
		}
	}
	var bone *scene3d.Node
	for up := n.Parent(); up != nil && bone == nil; up = up.Parent() {
		up.Walk(func(cur *scene3d.Node) bool {
			if bone == nil && cur.Name == name {
				bone = cur
			}
			return bone == nil
		})
	}
	return bone
}

// PartPlace returns the node a part for target hangs from. NSGo Game draws nothing at or below a socket node, so a part for one hangs beside it instead, from the node or bone the socket follows: down are then the transforms that lead from parent to target, and offset the one target's extras.socket adds. A part for any other node hangs from it, with no transforms between.
func PartPlace(target *scene3d.Node) (parent *scene3d.Node, down []math3d.Transform, offset math3d.Transform) {
	parent, down = aboveSockets(target)
	offset = math3d.TransformIdentity()
	if s, ok := nodeSocket(target); ok && parent != target {
		if bone := socketBone(target, s.BoneName); bone != nil {
			parent, down = aboveSockets(bone)
			down = append(down, target.Local)
		}
		offset = math3d.Transform{Pos: s.Offset, Rot: s.Rotation, Scale: s.Scale}
	}
	return parent, down, offset
}

// AttachPart adds part, whose transform is relative to target, to the tree of target, at the place PartPlace gives.
func AttachPart(target, part *scene3d.Node) error {
	parent, down, offset := PartPlace(target)
	local := math3d.TransformIdentity()
	for _, next := range append(down, offset, part.Local) {
		switch {
		case next == math3d.TransformIdentity():
		case local == math3d.TransformIdentity():
			local = next
		case next.Rot == math3d.QuatIdentity() || local.Scale.X == local.Scale.Y && local.Scale.X == local.Scale.Z:
			local = local.Mul(next)
		default:
			// A turn inside an uneven scale shears, which one node's transform cannot hold.
			mount := scene3d.NewNode(part.Name + "_mount")
			mount.SetLocal(local)
			if err := parent.AddChild(mount); err != nil {
				return err
			}
			parent, local = mount, next
		}
	}
	part.SetLocal(local)
	return parent.AddChild(part)
}

var (
	socketPrefix = regexp.MustCompile(`(?i)^(\s*socket)_`)
	socketSuffix = regexp.MustCompile(`(?i)-(socket(\.[0-9]+)?\s*)$`)
)

// PartNodeName is name for the node that holds a part's meshes: a name NSGo Game would take for a socket's, so that it drew none of them, has the separator that makes it one swapped, socket_lamp becoming socket-lamp and lamp-socket lamp_socket.
func PartNodeName(name string) string {
	if (gltf.Node{Name: name}).IsSocket() {
		name = socketPrefix.ReplaceAllString(name, "${1}-")
	}
	if (gltf.Node{Name: name}).IsSocket() {
		name = socketSuffix.ReplaceAllString(name, "_${1}")
	}
	return name
}

// checkSocketParent refuses to hang node bone of doc from node parent when that puts a mesh bone holds at or below a socket, where NSGo Game draws nothing.
func checkSocketParent(doc *gltf.Document, parents []int, bone, parent int) error {
	socket := -1
	for cur := parent; cur >= 0; cur = parents[cur] {
		if doc.IsSocketNode(cur) {
			socket = cur
		}
	}
	if socket < 0 {
		return nil
	}
	holdsMesh := false
	var walk func(n int)
	walk = func(n int) {
		holdsMesh = holdsMesh || doc.Nodes[n].Mesh >= 0
		for _, c := range doc.Nodes[n].Children {
			walk(c)
		}
	}
	walk(bone)
	if !holdsMesh {
		return nil
	}
	instead := "reparent it to a bone"
	if p := parents[socket]; p >= 0 {
		instead = fmt.Sprintf("reparent it to %q, which the socket follows", doc.Nodes[p].Name)
	}
	return fmt.Errorf("NSGo Game draws nothing below a socket, and %q holds a mesh that would hang below the socket %q; %s", doc.Nodes[bone].Name, doc.Nodes[socket].Name, instead)
}
