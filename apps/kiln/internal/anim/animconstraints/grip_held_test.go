package animconstraints

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// placed returns where p of a prop placed at g goes.
func placed(g animbvh.GripPlacement, p math3d.Vec3) math3d.Vec3 {
	v := func(a [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
	}
	q := math3d.Quat{X: float32(g.Rotation[0]), Y: float32(g.Rotation[1]), Z: float32(g.Rotation[2]), W: float32(g.Rotation[3])}
	return math3d.TRS(v(g.Translation), q, v(g.Scale)).TransformPoint(p)
}

// TestPlaceHeldProp puts a prop in the palm of a hand with fingers, exactly where PlaceGripProp does, and through a hand without them along the way the character faces, whatever the scale of the prop's socket_grip node.
func TestPlaceHeldProp(t *testing.T) {
	doc := vrmRig(t)
	hand := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "RightHand" })
	tris := cylinderTris(0.015, 0.14, 16)
	socket := math3d.TRS(math3d.Vec3{Y: 0.05}, math3d.QuatIdentity(), math3d.Vec3One())
	_, want, err := animbvh.PlaceGripProp(doc, 1, tris, socket, animbvh.DefaultGripSkin)
	if err != nil {
		t.Fatal(err)
	}
	for _, scale := range []float32{1, 0.01} {
		scaled := math3d.TRS(math3d.Vec3{Y: 0.05}, math3d.QuatIdentity(), math3d.Vec3{X: scale, Y: scale, Z: scale})
		got, palm, ok, err := animbvh.PlaceHeldProp(doc, hand, 1, tris, scaled)
		if err != nil || !ok || !palm {
			t.Fatalf("palm %t ok %t: %v", palm, ok, err)
		}
		for k := range 3 {
			if math.Abs(got.Translation[k]-want.Translation[k]) > 2e-6 || math.Abs(got.Scale[k]-1) > 2e-6 {
				t.Errorf("grip scaled %g: placed at %+v, want %+v", scale, got, want)
				break
			}
		}
	}

	// The same rig without fingers: the forearm hangs down, so the hand points down and the prop's +Y forward.
	bare := &gltf.Document{Nodes: slices.Clone(doc.Nodes[:hand+1])}
	for i := range bare.Nodes {
		bare.Nodes[i].Children = slices.DeleteFunc(slices.Clone(bare.Nodes[i].Children), func(c int) bool { return c > hand })
	}
	if err := bare.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	got, palm, ok, err := animbvh.PlaceHeldProp(bare, hand, 1, tris, socket)
	if err != nil || !ok || palm {
		t.Fatalf("palm %t ok %t: %v", palm, ok, err)
	}
	wrist := bare.Nodes[hand].WorldMatrix.TransformPoint(math3d.Vec3{})
	if d := placed(got, math3d.Vec3{Y: 0.05}).Sub(wrist).Len(); d > 1e-5 {
		t.Errorf("the grip is %g m from the hand", d)
	}
	if up := placed(got, math3d.Vec3{Y: 1.05}).Sub(wrist); up.Z < 0.999 {
		t.Errorf("the prop's +Y points to %v, want forward", up)
	}
	if out := placed(got, math3d.Vec3{Y: 0.05, Z: 1}).Sub(wrist); out.Y > -0.99 {
		t.Errorf("the prop's +Z points to %v, want down the hand", out)
	}

	if _, _, ok, err := animbvh.PlaceHeldProp(&gltf.Document{Nodes: []gltf.Node{{Name: "RightHand", Parent: -1, WorldMatrix: math3d.Mat4Identity()}}}, 0, 1, tris, socket); ok || err != nil {
		t.Errorf("a hand with no arm: ok %t, %v", ok, err)
	}
}
