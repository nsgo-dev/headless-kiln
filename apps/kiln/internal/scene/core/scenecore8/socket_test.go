package scenecore8

import (
	"encoding/json"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// socketNode adds a node with extras to parent, turned and moved so that every transform counts.
func socketNode(t *testing.T, parent *scene3d.Node, name, extras string, scale math3d.Vec3) *scene3d.Node {
	t.Helper()
	n := scene3d.NewNode(name)
	n.SetPosition(math3d.Vec3{X: 1, Y: 2, Z: -0.5})
	n.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{X: 0.6, Y: 0.8}, 0.7))
	n.SetScale(scale)
	if extras != "" {
		n.SetAttachment(scenemodel.ExtrasAttachmentKey, json.RawMessage(extras))
	}
	if err := parent.AddChild(n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAttachPart(t *testing.T) {
	one, uneven := math3d.Vec3One(), math3d.Vec3{X: 1, Y: 2, Z: 0.5}
	partLocal := math3d.TRS(math3d.Vec3{X: 0.1, Y: 0.2, Z: 0.3}, math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.4), math3d.Vec3{X: 1, Y: 3, Z: 1})
	const full = `{"socket":{"offset":[0.5,0,1],"rotation":[0,0.6,0,0.8],"scale":[2,1,1]}}`
	fullMat := math3d.TRS(math3d.Vec3{X: 0.5, Z: 1}, math3d.Quat{Y: 0.6, W: 0.8}, math3d.Vec3{X: 2, Y: 1, Z: 1})
	for _, c := range []struct {
		name string
		// build adds the target below hand, a child of root beside the node bone, and returns it with the world transform a part's own is relative to and the node the part, or its mount, should hang from.
		build func(root, hand, bone *scene3d.Node) (target *scene3d.Node, at math3d.Mat4, parent *scene3d.Node)
	}{
		{"no socket", func(_, hand, _ *scene3d.Node) (*scene3d.Node, math3d.Mat4, *scene3d.Node) {
			n := socketNode(t, hand, "grip", "", uneven)
			return n, n.WorldMatrix(), n
		}},
		{"by name", func(_, hand, _ *scene3d.Node) (*scene3d.Node, math3d.Mat4, *scene3d.Node) {
			n := socketNode(t, hand, "socket_grip", "", one)
			return n, n.WorldMatrix(), hand
		}},
		{"uneven scale", func(_, hand, _ *scene3d.Node) (*scene3d.Node, math3d.Mat4, *scene3d.Node) {
			n := socketNode(t, hand, "grip-socket", "", uneven)
			return n, n.WorldMatrix(), hand
		}},
		{"by extras", func(_, hand, _ *scene3d.Node) (*scene3d.Node, math3d.Mat4, *scene3d.Node) {
			n := socketNode(t, hand, "grip", full, uneven)
			return n, n.WorldMatrix().Mul(fullMat), hand
		}},
		{"below a socket", func(_, hand, _ *scene3d.Node) (*scene3d.Node, math3d.Mat4, *scene3d.Node) {
			// A socket's own offset places what attaches to it, not its children.
			n := socketNode(t, socketNode(t, hand, "socket_grip", full, one), "hook", "", one)
			return n, n.WorldMatrix(), hand
		}},
		{"bound to a bone", func(root, _, bone *scene3d.Node) (*scene3d.Node, math3d.Mat4, *scene3d.Node) {
			n := socketNode(t, root, "socket_grip", `{"socket":{"bone":"bone","offset":[0.5,0,1]}}`, one)
			return n, bone.WorldMatrix().Mul(n.Local.ToMat4()).Mul(math3d.TRS(math3d.Vec3{X: 0.5, Z: 1}, math3d.QuatIdentity(), one)), bone
		}},
		{"extras say no", func(_, hand, _ *scene3d.Node) (*scene3d.Node, math3d.Mat4, *scene3d.Node) {
			n := socketNode(t, hand, "socket_grip", `{"socket":false}`, one)
			return n, n.WorldMatrix(), hand
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := scene3d.NewNode("main")
			hand, bone := socketNode(t, root, "hand", "", one), socketNode(t, root, "bone", "", one)
			target, at, parent := c.build(root, hand, bone)
			part := scene3d.NewNode("part")
			part.SetPosition(math3d.Vec3{X: 0.1, Y: 0.2, Z: 0.3})
			part.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.4))
			part.SetScale(math3d.Vec3{X: 1, Y: 3, Z: 1})
			if err := AttachPart(target, part); err != nil {
				t.Fatal(err)
			}
			if got, want := part.WorldMatrix(), at.Mul(partLocal); !got.ApproxEqual(want, 1e-5) {
				t.Errorf("part at\n%v, want\n%v", got, want)
			}
			up := part.Parent()
			for up.Name == "part_mount" {
				up = up.Parent()
			}
			if up != parent {
				t.Errorf("part hangs from %q, want %q", up.Name, parent.Name)
			}
		})
	}
}

func TestPartNodeName(t *testing.T) {
	for name, want := range map[string]string{
		"lamp": "lamp", "socket": "socket", "socket_": "socket_", "WeaponSocket": "WeaponSocket",
		"socket_lamp": "socket-lamp", "SOCKET_Lamp.001": "SOCKET-Lamp.001", "lamp-socket": "lamp_socket", "lamp-Socket.002": "lamp_Socket.002", "socket_lamp-socket": "socket-lamp_socket",
	} {
		if got := PartNodeName(name); got != want {
			t.Errorf("PartNodeName(%q) = %q, want %q", name, got, want)
		}
	}
}
