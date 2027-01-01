package animconstraints

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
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

	// A mitten whose wrist is a ball with most of its vertices: the grip still goes through the middle of the hand.
	var pts []math3d.Vec3
	for i := range 200 {
		s, c := math.Sincos(float64(i) * 2.4)
		y := 1 - 2*float64(i)/199
		r := math.Sqrt(1 - y*y)
		pts = append(pts, wrist.Add(math3d.Vec3{X: float32(0.03 * r * c), Y: float32(0.03 * y), Z: float32(0.03 * r * s)}))
	}
	palmAt, half := wrist.Add(math3d.Vec3{X: 0.01, Y: -0.09, Z: 0.005}), math3d.Vec3{X: 0.015, Y: 0.09, Z: 0.04}
	for i := range 5 {
		for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			pts = append(pts, palmAt.Add(math3d.Vec3{X: c[0] * half.X, Y: half.Y * (float32(i)/2 - 1), Z: c[1] * half.Z}))
		}
	}
	joints, weights := make([][4]uint16, len(pts)), make([]math3d.Vec4, len(pts))
	for i := range weights {
		weights[i].X = 1
	}
	inverse, _ := bare.Nodes[hand].WorldMatrix.Inverse()
	bare.Meshes = []gltf.Mesh{{Name: "mitten", Primitives: []gltf.Primitive{{Positions: pts, Joints0: joints, Weights0: weights}}}}
	bare.Skins = []gltf.Skin{{Joints: []int{hand}, InverseBindMatrices: []math3d.Mat4{inverse}}}
	bare.Nodes = append(bare.Nodes, gltf.Node{Name: "mitten", Parent: -1, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3One(), Skin: 0, Camera: -1, Light: -1})
	if err := bare.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	if got, _, ok, err = animbvh.PlaceHeldProp(bare, hand, 1, tris, socket); err != nil || !ok {
		t.Fatalf("a mitten: ok %t: %v", ok, err)
	}
	if d := placed(got, math3d.Vec3{Y: 0.05}).Sub(palmAt); math.Hypot(float64(d.X), float64(d.Y)) > 0.3*2*float64(half.X) {
		t.Errorf("the grip passes %v m from the middle of the mitten, 0.03 m thick", d)
	}

	// Finger joints in a hand modelled as one lump do not make it a palm with fingers: the grip goes through it just the same.
	lump := vrmRig(t)
	pts = pts[:0]
	for i := range 300 {
		s, c := math.Sincos(float64(i) * 2.4)
		y := 1 - 2*float64(i)/299
		r := math.Sqrt(1 - y*y)
		pts = append(pts, palmAt.Add(math3d.Vec3{X: float32(0.045 * r * c), Y: float32(0.09 * y), Z: float32(0.05 * r * s)}))
	}
	joints, weights = make([][4]uint16, len(pts)), make([]math3d.Vec4, len(pts))
	for i := range weights {
		joints[i][0], weights[i].X = uint16(hand), 1
	}
	var skin gltf.Skin
	for i := range lump.Nodes {
		inv, _ := lump.Nodes[i].WorldMatrix.Inverse()
		skin.Joints, skin.InverseBindMatrices = append(skin.Joints, i), append(skin.InverseBindMatrices, inv)
	}
	lump.Skins = []gltf.Skin{skin}
	lump.Meshes = append(lump.Meshes, gltf.Mesh{Name: "lump", Primitives: []gltf.Primitive{{Positions: pts, Joints0: joints, Weights0: weights}}})
	lump.Nodes = append(lump.Nodes, gltf.Node{Name: "lump", Parent: -1, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3One(), Mesh: len(lump.Meshes) - 1, Skin: 0, Camera: -1, Light: -1})
	if err := lump.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	if got, palm, ok, err = animbvh.PlaceHeldProp(lump, hand, 1, tris, socket); err != nil || !ok || palm {
		t.Fatalf("a lump of a hand: palm %t ok %t: %v", palm, ok, err)
	}
	if d := placed(got, math3d.Vec3{Y: 0.05}).Sub(palmAt); math.Hypot(float64(d.X), float64(d.Y)) > 0.015 {
		t.Errorf("the grip passes %v m from the middle of the lump, 0.09 m thick", d)
	}

	if _, _, ok, err := animbvh.PlaceHeldProp(&gltf.Document{Nodes: []gltf.Node{{Name: "RightHand", Parent: -1, WorldMatrix: math3d.Mat4Identity()}}}, 0, 1, tris, socket); ok || err != nil {
		t.Errorf("a hand with no arm: ok %t, %v", ok, err)
	}
}

// TestHeldSocket turns a prop without a socket_grip in the hand by its shape: a blade modelled facing sideways goes in edge first, an axe with its bit leading, and a staff, a shield and anything held by its middle keep their own axes.
func TestHeldSocket(t *testing.T) {
	box := func(lo, hi [3]float64) [][3][3]float64 {
		p := func(i int) [3]float64 {
			v := lo
			for a := range 3 {
				if i>>a&1 == 1 {
					v[a] = hi[a]
				}
			}
			return v
		}
		var tris [][3][3]float64
		for _, q := range [][4]int{{0, 1, 3, 2}, {4, 6, 7, 5}, {0, 4, 5, 1}, {2, 3, 7, 6}, {0, 2, 6, 4}, {1, 5, 7, 3}} {
			tris = append(tris, [3][3]float64{p(q[0]), p(q[1]), p(q[2])}, [3][3]float64{p(q[0]), p(q[2]), p(q[3])})
		}
		return tris
	}
	blade := box([3]float64{-0.03, -0.12, -0.005}, [3]float64{0.03, 0.9, 0.005})
	handle := box([3]float64{-0.015, -0.1, -0.015}, [3]float64{0.015, 0.7, 0.015})
	for _, c := range []struct {
		name string
		tris [][3][3]float64
		// edge is the prop's own axis that comes to lead, along +Z or -Z when either edge may.
		edge   math3d.Vec3
		either bool
	}{
		{"blade across X", blade, math3d.Vec3{X: 1}, true},
		{"blade along Z", box([3]float64{-0.005, -0.12, -0.03}, [3]float64{0.005, 0.9, 0.03}), math3d.Vec3{Z: 1}, true},
		{"axe with its bit at -X", slices.Concat(handle, box([3]float64{-0.2, 0.5, -0.01}, [3]float64{0.02, 0.7, 0.01})), math3d.Vec3{X: -1}, false},
		{"axe with its bit at +X", slices.Concat(handle, box([3]float64{-0.02, 0.5, -0.01}, [3]float64{0.2, 0.7, 0.01})), math3d.Vec3{X: 1}, false},
		{"staff", box([3]float64{-0.02, -0.1, -0.02}, [3]float64{0.02, 1.4, 0.02}), math3d.Vec3{Z: 1}, false},
		{"shield", box([3]float64{-0.3, -0.4, -0.02}, [3]float64{0.3, 0.4, 0.02}), math3d.Vec3{Z: 1}, false},
	} {
		m := animbvh.HeldSocket(c.tris)
		z := m.TransformPoint(math3d.Vec3{Z: 1}).Sub(m.TransformPoint(math3d.Vec3{}))
		d := float64(z.Dot(c.edge))
		if c.either {
			d = math.Abs(d)
		}
		if d < 0.999 {
			t.Errorf("%s: %v leads, want %v", c.name, z, c.edge)
		}
		if y := m.TransformPoint(math3d.Vec3{Y: 1}); math.Abs(float64(y.Y)-1) > 1e-6 {
			t.Errorf("%s: the grip leans to %v", c.name, y)
		}
	}
}

// hold hangs a flat blade from doc's hand joint named hand, reaching from back metres behind the hand to front metres ahead of it, under an armature scaled by scale.
func hold(t *testing.T, doc *gltf.Document, hand string, back, front, scale float32) {
	t.Helper()
	h := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == hand })
	var pts []math3d.Vec3
	for n := range 20 {
		z := -back + (front+back)*float32(n)/19
		pts = append(pts, math3d.Vec3{X: 0.003, Y: -0.02, Z: z}, math3d.Vec3{X: -0.003, Y: 0.02, Z: z})
	}
	doc.Meshes = append(doc.Meshes, gltf.Mesh{Name: "blade", Primitives: []gltf.Primitive{{Positions: pts}}})
	doc.Nodes = append(doc.Nodes, gltf.Node{Name: "blade", Parent: h, Translation: math3d.Vec3{Y: -0.08 / scale}, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1 / scale, Y: 1 / scale, Z: 1 / scale}, Mesh: len(doc.Meshes) - 1, Skin: -1, Camera: -1, Light: -1})
	doc.Nodes[h].Children = append(doc.Nodes[h].Children, len(doc.Nodes)-1)
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
}

// armedRig is vrmRig with a flat blade reaching from back metres behind the right hand to front metres ahead of it, the whole figure under an armature scaled by scale and seen at the same size, as an FBX in centimetres imports.
func armedRig(t *testing.T, back, front, scale float32) *gltf.Document {
	t.Helper()
	doc := vrmRig(t)
	named := func(name string) int {
		return slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
	}
	hips := named("Hips")
	for i := range doc.Nodes {
		doc.Nodes[i].Translation = doc.Nodes[i].Translation.Scale(1 / scale)
	}
	hold(t, doc, "RightHand", back, front, scale)
	doc.Nodes = append(doc.Nodes, gltf.Node{Name: "Armature", Parent: -1, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3{X: scale, Y: scale, Z: scale}, Mesh: -1, Skin: -1, Camera: -1, Light: -1})
	armature := len(doc.Nodes) - 1
	doc.Nodes[armature].Children = []int{hips}
	doc.Nodes[hips].Parent = armature
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestAttackScaledArmature strikes with the same sword under armatures of three scales: each finds it, takes it for the same kind of weapon and swings it at the size it is seen.
func TestAttackScaledArmature(t *testing.T) {
	var want animcore.StrikeReport
	for _, scale := range []float32{1, 0.01, 100} {
		_, rep, err := animbvh.Gait(armedRig(t, 0.1, 0.75, scale), animcore.GaitOptions{Kind: animcore.GaitAttack, FPS: 30})
		if err != nil {
			t.Fatal(err)
		}
		s := *rep.Strike
		if s.Held != "blade" || s.Weapon != animbvh.WeaponOneHand {
			t.Fatalf("armature scaled %g: holds %q as %s, want the blade in one hand", scale, s.Held, s.Weapon)
		}
		if scale == 1 {
			want = s
			continue
		}
		if math.Abs(s.Reach-want.Reach) > 1e-3 || math.Abs(s.TipSpeed-want.TipSpeed) > 0.05 || math.Abs(s.Elbow-want.Elbow) > 0.1 {
			t.Errorf("armature scaled %g: %+v, want %+v", scale, s, want)
		}
	}
}

// TestAttackEdgeOfThrust thrusts with a flat spear in a combo's first strike: a point going in has no edge to lead with, so none is reported off its cut.
func TestAttackEdgeOfThrust(t *testing.T) {
	_, rep, err := animbvh.Gait(armedRig(t, 0.7, 1.1, 1), animcore.GaitOptions{Kind: animcore.GaitAttack, FPS: 30, Style: "combo"})
	if err != nil {
		t.Fatal(err)
	}
	if s := rep.Strike; s.Weapon != animbvh.WeaponSpear || s.EdgeOff != 0 {
		t.Errorf("strike %+v, want a spear whose thrust reports no edge", s)
	}
}

// handPieces gives doc's hands meshes of their own, bound wholly to their joints, as kiln rig binds a mannequin's or a robot's: a palm as long as a person's from the wrist to the finger tips and, apart from it, a strip of fingers.
func handPieces(t *testing.T, doc *gltf.Document) {
	t.Helper()
	var skin gltf.Skin
	joints := len(doc.Nodes)
	for i := range joints {
		inv, ok := doc.Nodes[i].WorldMatrix.Inverse()
		if !ok {
			t.Fatalf("joint %s is singular", doc.Nodes[i].Name)
		}
		skin.Joints, skin.InverseBindMatrices = append(skin.Joints, i), append(skin.InverseBindMatrices, inv)
	}
	doc.Skins = append(doc.Skins, skin)
	for hand := range joints {
		name := doc.Nodes[hand].Name
		if name != "LeftHand" && name != "RightHand" {
			continue
		}
		at := doc.Nodes[hand].WorldMatrix.TransformPoint(math3d.Vec3{})
		piece := func(from, to float32) gltf.Primitive {
			var pr gltf.Primitive
			for n := range 9 {
				y := -from - (to-from)*float32(n)/8
				for _, c := range [][2]float32{{-0.015, -0.04}, {0.015, -0.04}, {0.015, 0.04}, {-0.015, 0.04}} {
					pr.Positions = append(pr.Positions, at.Add(math3d.Vec3{X: c[0], Y: y, Z: c[1]}))
					pr.Joints0 = append(pr.Joints0, [4]uint16{uint16(hand)})
					pr.Weights0 = append(pr.Weights0, math3d.Vec4{X: 1})
				}
			}
			return pr
		}
		doc.Meshes = append(doc.Meshes, gltf.Mesh{Name: name + "Mesh", Primitives: []gltf.Primitive{piece(0.005, 0.19), piece(0.1, 0.19)}})
		doc.Nodes = append(doc.Nodes, gltf.Node{Name: name + "Mesh", Parent: -1, Rotation: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Mesh: len(doc.Meshes) - 1, Skin: len(doc.Skins) - 1, Camera: -1, Light: -1})
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
}

// TestAttackHandIsNoWeapon attacks with a figure whose hands are pieces of their own: empty-handed it swings the blade a game attaches later, not its fingers, and with a weapon in one hand that hand strikes with it, a dagger shorter than the reach of the hand's own fingers included.
func TestAttackHandIsNoWeapon(t *testing.T) {
	attack := func(doc *gltf.Document) animcore.GaitReport {
		t.Helper()
		_, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animcore.GaitAttack, FPS: 30})
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	bare := attack(vrmRig(t))
	doc := vrmRig(t)
	handPieces(t, doc)
	if rep := attack(doc); rep.Strike.Held != "" || rep.Strike.Weapon != bare.Strike.Weapon || rep.Duration != bare.Duration || rep.Side != "right" {
		t.Errorf("empty-handed: %s holds %q as %s for %g s, want the %s blow of bare joints, %g s", rep.Side, rep.Strike.Held, rep.Strike.Weapon, rep.Duration, bare.Strike.Weapon, bare.Duration)
	}
	for _, c := range []struct {
		hand, side, weapon string
		back, front        float32
	}{
		{"LeftHand", "left", animbvh.WeaponOneHand, 0.1, 0.75},
		{"LeftHand", "left", animbvh.WeaponDagger, 0.05, 0.17},
		{"RightHand", "right", animbvh.WeaponDagger, 0.05, 0.17},
	} {
		doc := vrmRig(t)
		handPieces(t, doc)
		hold(t, doc, c.hand, c.back, c.front, 1)
		if rep := attack(doc); rep.Strike.Held != "blade" || rep.Strike.Weapon != c.weapon || rep.Side != c.side {
			t.Errorf("a blade from %g to %g m in the %s: the %s hand strikes with %q as %s, want it as %s", -c.back, c.front, c.hand, rep.Side, rep.Strike.Held, rep.Strike.Weapon, c.weapon)
		}
	}
}

// TestClipJoints generates every clip, and every style of attack with every kind of weapon, and holds each to what a body does: no elbow and no knee bends backwards, and no joint turns farther from one frame to the next than a fast one does.
func TestClipJoints(t *testing.T) {
	type clip struct {
		name string
		doc  *gltf.Document
		o    animcore.GaitOptions
	}
	var clips []clip
	kinds := []string{animcore.GaitWalk, animcore.GaitRun, animcore.GaitIdle, animcore.GaitIdleAlt, animcore.GaitJump, animcore.GaitHit, animcore.GaitCast, animbvh.GaitStagger, animbvh.GaitKnockdown, animbvh.GaitGetup, animbvh.GaitStun,
		animbvh.GaitCrouch, animbvh.GaitDodge, animbvh.GaitBlock, animbvh.GaitStrafeL, animbvh.GaitStrafeR, animbvh.GaitDeath, animbvh.GaitInteract, animbvh.GaitClimb,
		animbvh.GaitSit, animbvh.GaitWave, animbvh.GaitCheer, animbvh.GaitTalk, animbvh.GaitSleep, animbvh.GaitPatrolLook, animbvh.GaitGuardSalute, animbvh.GaitPickupGround}
	for _, list := range [][]string{animbvh.MoveKinds, animbvh.HeldKinds} {
		kinds = append(kinds, list...)
	}
	for _, kind := range kinds {
		clips = append(clips, clip{name: kind, doc: vrmRig(t), o: animcore.GaitOptions{Kind: kind}})
	}
	for _, w := range []struct {
		kind        string
		back, front float32
	}{{animbvh.WeaponUnarmed, 0, 0}, {animbvh.WeaponDagger, 0.05, 0.17}, {animbvh.WeaponOneHand, 0.1, 0.75}, {animbvh.WeaponTwoHand, 0.3, 1.1}, {animbvh.WeaponSpear, 0.7, 1.1}} {
		doc := vrmRig(t)
		if w.front > 0 {
			hold(t, doc, "RightHand", w.back, w.front, 1)
		}
		clips = append(clips, clip{name: w.kind + " guard", doc: doc, o: animcore.GaitOptions{Kind: animbvh.GaitGuard, Weapon: w.kind}})
		for _, style := range animbvh.StrikeStyles {
			clips = append(clips, clip{name: w.kind + " " + style, doc: doc, o: animcore.GaitOptions{Kind: animcore.GaitAttack, Weapon: w.kind, Style: style}})
		}
	}
	const degree = 180 / math.Pi
	for _, c := range clips {
		c.o.FPS = 30
		an, _, err := animbvh.Gait(c.doc, c.o)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		rig, err := anim3d.NewRigAllSkins(c.doc)
		if err != nil {
			t.Fatal(err)
		}
		rp := animclipedit.NewRigPose(rig)
		frames, err := animbvh.ClipFrames(rp, an)
		if err != nil {
			t.Fatal(err)
		}
		// off is how far the bend of a limb is from its own side, ahead for an elbow and back for a knee on a limb that hangs.
		off := func(gl []math3d.Transform, trunk, upper, mid, end string, ahead float32) (off, flex float64) {
			b := boneOf(t, rp, trunk)
			inv := gl[b].Rot.Mul(rp.RestG[b].Rot.Inverse()).Inverse()
			at := func(name string) math3d.Vec3 { return inv.RotateVec3(gl[boneOf(t, rp, name)].Pos) }
			d, f := at(mid).Sub(at(upper)).Norm(), at(end).Sub(at(mid)).Norm()
			flex = math.Acos(min(1, max(-1, float64(d.Dot(f))))) * degree
			bend := f.Sub(d.Scale(f.Dot(d))).Norm()
			own := animcore.QuatFromTo(math3d.Vec3{Y: -1}, d).RotateVec3(math3d.Vec3{Z: ahead})
			return math.Acos(min(1, max(-1, float64(bend.Dot(own))))) * degree, flex
		}
		worst, fast, bone, when := 0.0, 0.0, "", 0
		for f, local := range frames {
			gl := rp.Globals(local)
			for _, side := range []string{"Left", "Right"} {
				if a, flex := off(gl, "UpperChest", side+"UpperArm", side+"LowerArm", side+"Hand", 1); flex > 25 {
					if worst = max(worst, a); a > 100 {
						t.Errorf("%s, frame %d: the %s elbow, bent %.0f degrees, is %.0f off its own side", c.name, f, side, flex, a)
					}
				}
				if a, flex := off(gl, "Hips", side+"UpperLeg", side+"LowerLeg", side+"Foot", -1); flex > 25 && a > 100 {
					t.Errorf("%s, frame %d: the %s knee, bent %.0f degrees, is %.0f off its own side", c.name, f, side, flex, a)
				}
			}
			if f == 0 {
				continue
			}
			for _, name := range []string{"Hips", "Spine", "Chest", "Head", "LeftUpperArm", "LeftLowerArm", "LeftHand", "RightUpperArm", "RightLowerArm", "RightHand", "LeftUpperLeg", "LeftLowerLeg", "LeftFoot", "RightUpperLeg", "RightLowerLeg", "RightFoot"} {
				b := boneOf(t, rp, name)
				if a := float64(frames[f-1][b].Rot.AngleTo(local[b].Rot)) * degree; a > fast {
					fast, bone, when = a, name, f
				}
			}
		}
		t.Logf("%s: elbows within %.0f degrees of their side, %s fastest, %.0f degrees at frame %d", c.name, worst, bone, fast, when)
		if fast > 100 {
			t.Errorf("%s: %s turns %.0f degrees in one frame, %d", c.name, bone, fast, when)
		}
	}
}
