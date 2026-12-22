package animconstraints

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Bones of makeConstraintTestDoc by node index.
const (
	tbHips          = 0
	tbChest         = 2
	tbHead          = 3
	tbRightUpperArm = 4
	tbRightLowerArm = 5
	tbRightHand     = 6
	tbLeftFoot      = 9
	tbWeapon        = 10
	tbAimTarget     = 11
)

func bakeConstraints(t *testing.T, doc *gltf.Document, cs ...BoneConstraint) scenecore4.GLBNodeAnimation {
	t.Helper()
	an, _, err := ApplyConstraints(doc, ConstrainOptions{Clip: "action", FPS: 10, Constraints: cs})
	if err != nil {
		t.Fatal(err)
	}
	return an
}

// unconstrained returns the clip's own model-space pose at key k.
func unconstrained(t *testing.T, doc *gltf.Document, k int) []math3d.Transform {
	t.Helper()
	return poseAtKey(doc, bakeConstraints(t, doc, BoneConstraint{Type: ConstraintFloor, Bone: "LeftFoot", FloorOffset: -100}), k)
}

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

// addGround adds a 10 x 10 quad mesh node "Ground" at y = 0.1 to doc.
func addGround(doc *gltf.Document) {
	doc.Meshes = append(doc.Meshes, gltf.Mesh{Name: "GroundMesh", Primitives: []gltf.Primitive{{
		Mode:      gltf.ModeTriangles,
		Positions: []math3d.Vec3{{X: -5, Z: -5}, {X: 5, Z: -5}, {X: 5, Z: 5}, {X: -5, Z: 5}},
		Indices:   []uint32{0, 2, 1, 0, 3, 2},
	}}})
	doc.Nodes = append(doc.Nodes, gltf.Node{
		Name:        "Ground",
		Translation: math3d.Vec3{Y: 0.1},
		Rotation:    math3d.QuatIdentity(),
		Scale:       math3d.Vec3{X: 1, Y: 1, Z: 1},
		Mesh:        len(doc.Meshes) - 1,
		Skin:        -1,
	})
}

func TestConstraintLimitLocationAndScaleClampExactly(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	inf := math.Inf(1)
	an := bakeConstraints(t, doc,
		BoneConstraint{Type: ConstraintLimitLocation, Bone: "Hips", Space: ConstraintSpaceLocal, Min: &[3]float64{-inf, 0.8, -inf}},
		BoneConstraint{Type: ConstraintLimitLocation, Bone: "Weapon", Axes: "x", Max: &[3]float64{0.3, 0, 0}},
		BoneConstraint{Type: ConstraintLimitScale, Bone: "RightHand", Space: ConstraintSpaceLocal, Min: &[3]float64{-inf, -inf, 0.8}, Max: &[3]float64{1.5, inf, inf}},
	)
	for k := range len(an.Times) {
		g := poseAtKey(doc, an, k)
		src := unconstrained(t, doc, k)
		if want := max(0.8, float64(src[tbHips].Pos.Y)); !near(float64(g[tbHips].Pos.Y), want, 1e-6) {
			t.Errorf("frame %d: Hips y = %g, want %g", k, g[tbHips].Pos.Y, want)
		}
		if w := g[tbWeapon].Pos; !near(float64(w.X), 0.3, 1e-6) || !near(float64(w.Y), 0.5, 1e-6) {
			t.Errorf("frame %d: Weapon = %v, want x clamped to 0.3 and y kept", k, w)
		}
	}
	s := poseAtKey(doc, an, 10)[tbRightHand].Scale
	if !s.ApproxEqual(math3d.Vec3{X: 1.5, Y: 1.5, Z: 0.8}, 1e-6) {
		t.Errorf("limit_scale: RightHand scale = %v, want (1.5, 1.5, 0.8)", s)
	}
}

func TestConstraintLimitDistanceModes(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	for _, tc := range []struct {
		mode string
		dist float64
	}{{"inside", 0.5}, {"outside", 3}, {"surface", 0.7}} {
		an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintLimitDistance, Bone: "Weapon", Target: "Chest", Mode: tc.mode, Distance: tc.dist})
		for k := range len(an.Times) {
			g := poseAtKey(doc, an, k)
			if d := float64(g[tbWeapon].Pos.Sub(g[tbChest].Pos).Len()); !near(d, tc.dist, 1e-5) {
				t.Errorf("%s frame %d: distance %g, want %g", tc.mode, k, d, tc.dist)
			}
		}
	}
	// The default radius is the rest distance, so the rest frame is unchanged.
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintLimitDistance, Bone: "Weapon", Target: "Chest"})
	if g := poseAtKey(doc, an, 0); !g[tbWeapon].Pos.ApproxEqual(math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, 1e-6) {
		t.Errorf("default distance moved Weapon at rest: %v", g[tbWeapon].Pos)
	}
}

func TestConstraintMaintainVolume(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintMaintainVolume, Bone: "RightHand", Space: ConstraintSpaceLocal})
	for k := range len(an.Times) {
		s := poseAtKey(doc, an, k)[tbRightHand].Scale
		src := unconstrained(t, doc, k)[tbRightHand].Scale
		if v := float64(s.X) * float64(s.Y) * float64(s.Z); !near(v, 1, 1e-5) {
			t.Errorf("frame %d: volume %g, want 1 (scale %v)", k, v, s)
		}
		if !near(float64(s.Y), float64(src.Y), 1e-6) {
			t.Errorf("frame %d: free axis y changed: %g, want %g", k, s.Y, src.Y)
		}
	}
	// single_axis at the last frame: scale (2, 1.5, 0.5), the other axes scaled by sqrt(2/1.5).
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintMaintainVolume, Bone: "RightHand", Mode: "single_axis", Volume: f64Ptr(2)})
	s := poseAtKey(doc, an, 10)[tbRightHand].Scale
	fac := math.Sqrt(2 / 1.5)
	if !near(float64(s.X), 2*fac, 1e-5) || !near(float64(s.Z), 0.5*fac, 1e-5) {
		t.Errorf("single_axis: scale %v, want x %g z %g", s, 2*fac, 0.5*fac)
	}
}

func TestConstraintStretchToReachesTargetPreservingVolume(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	target := [3]float64{-0.3, 0.9, 0.4}
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintStretchTo, Bone: "RightUpperArm", TargetPos: &target, AimAxis: "-x", RestLength: 0.25})
	want := vec3From64(target)
	for k := range len(an.Times) {
		g := poseAtKey(doc, an, k)
		if !g[tbRightLowerArm].Pos.ApproxEqual(want, 1e-4) {
			t.Errorf("frame %d: RightLowerArm at %v, want %v", k, g[tbRightLowerArm].Pos, want)
		}
		s := g[tbRightUpperArm].Scale
		if v := float64(s.X) * float64(s.Y) * float64(s.Z); !near(v, 1, 1e-4) {
			t.Errorf("frame %d: volume %g, want 1", k, v)
		}
	}
	// The default rest length is the rest distance to the target, so a target at rest leaves the bone unscaled.
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintStretchTo, Bone: "RightUpperArm", Target: "RightLowerArm", AimAxis: "-x", Mode: "none"})
	if s := poseAtKey(doc, an, 0)[tbRightUpperArm].Scale; !s.ApproxEqual(math3d.Vec3{X: 1, Y: 1, Z: 1}, 1e-5) {
		t.Errorf("stretch_to at rest scaled the bone: %v", s)
	}
}

func TestConstraintStretchBulgeLimits(t *testing.T) {
	b := &blenderConstraint{bulge: 1, useBulgeMax: true, bulgeMax: 1.5, useBulgeMin: true, bulgeMin: 0.8}
	if got := stretchBulge(b, 3); !near(got, 1.5, 1e-12) {
		t.Errorf("hard bulge max: %g, want 1.5", got)
	}
	if got := stretchBulge(b, 0.25); !near(got, 0.8, 1e-12) {
		t.Errorf("hard bulge min: %g, want 0.8", got)
	}
	b.bulgeSmooth = 1
	if got := stretchBulge(b, 3); got <= 1 || got >= 1.5 {
		t.Errorf("smooth bulge max: %g, want inside (1, 1.5)", got)
	}
}

func TestConstraintLockedTrack(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintLockedTrack, Bone: "Weapon", Target: "AimTarget", AimAxis: "+z", LockAxis: "+y"})
	for k := range len(an.Times) {
		g := poseAtKey(doc, an, k)
		rot := g[tbWeapon].Rot.Norm()
		if up := rot.RotateVec3(math3d.Vec3{Y: 1}); !up.ApproxEqual(math3d.Vec3{Y: 1}, 1e-5) {
			t.Errorf("frame %d: lock axis moved to %v", k, up)
		}
		to := g[tbAimTarget].Pos.Sub(g[tbWeapon].Pos)
		to.Y = 0
		if dot := rot.RotateVec3(math3d.Vec3{Z: 1}).Dot(to.Norm()); dot < 0.9999 {
			t.Errorf("frame %d: aim off the target's bearing, dot %g", k, dot)
		}
	}
}

func TestConstraintCopyTransformsMixes(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	g := poseAtKey(doc, bakeConstraints(t, doc, BoneConstraint{Type: ConstraintCopyTransforms, Bone: "Weapon", Target: "RightHand"}), 10)
	if !g[tbWeapon].Pos.ApproxEqual(g[tbRightHand].Pos, 1e-5) || quatAngleDeg(g[tbWeapon].Rot, g[tbRightHand].Rot) > 0.01 || !g[tbWeapon].Scale.ApproxEqual(g[tbRightHand].Scale, 1e-5) {
		t.Errorf("replace: Weapon %+v, want RightHand %+v", g[tbWeapon], g[tbRightHand])
	}
	g = poseAtKey(doc, bakeConstraints(t, doc, BoneConstraint{Type: ConstraintCopyTransforms, Bone: "Weapon", Target: "RightHand", Mix: "before"}), 10)
	want := g[tbRightHand].ToMat4().TransformPoint(math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5})
	if !g[tbWeapon].Pos.ApproxEqual(want, 1e-5) || !g[tbWeapon].Scale.ApproxEqual(g[tbRightHand].Scale, 1e-5) {
		t.Errorf("before: Weapon at %v scale %v, want %v scale %v", g[tbWeapon].Pos, g[tbWeapon].Scale, want, g[tbRightHand].Scale)
	}
}

func TestConstraintChildOfSetInverse(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	rest := math3d.Transform{Pos: math3d.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	h0, h10 := unconstrained(t, doc, 0)[tbRightHand], unconstrained(t, doc, 10)[tbRightHand]

	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintChildOf, Bone: "Weapon", Target: "RightHand", SetInverse: true})
	if g := poseAtKey(doc, an, 0); !g[tbWeapon].ApproxEqual(rest, 1e-5) {
		t.Errorf("inverse frame: Weapon moved to %+v", g[tbWeapon])
	}
	inv, _ := h0.InverseMat4()
	want, _ := decomposeTransform(h10.ToMat4().Mul(inv).Mul(rest.ToMat4()))
	if g := poseAtKey(doc, an, 10); !g[tbWeapon].Pos.ApproxEqual(want.Pos, 1e-4) || quatAngleDeg(g[tbWeapon].Rot, want.Rot) > 0.05 {
		t.Errorf("frame 10: Weapon %+v, want %+v", g[tbWeapon], want)
	}

	// Location only, inverse at frame 0: the weapon moves by the hand's displacement.
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintChildOf, Bone: "Weapon", Target: "RightHand", SetInverse: true, UseRotation: "none", UseScale: "none"})
	g := poseAtKey(doc, an, 10)
	wantPos := rest.Pos.Add(h10.Pos.Sub(h0.Pos))
	if !g[tbWeapon].Pos.ApproxEqual(wantPos, 1e-5) || quatAngleDeg(g[tbWeapon].Rot, math3d.QuatIdentity()) > 0.01 {
		t.Errorf("location only: Weapon %+v, want at %v unrotated", g[tbWeapon], wantPos)
	}

	// Without the inverse the target's whole transform applies on top.
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintChildOf, Bone: "Weapon", Target: "RightHand"})
	if g := poseAtKey(doc, an, 0); !g[tbWeapon].Pos.ApproxEqual(h0.TransformPoint(rest.Pos), 1e-5) {
		t.Errorf("no inverse: Weapon at %v, want %v", g[tbWeapon].Pos, h0.TransformPoint(rest.Pos))
	}
}

func TestConstraintTransformationMapsAndExtrapolates(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	mapping := func(extrapolate bool) BoneConstraint {
		return BoneConstraint{
			Type: ConstraintTransformation, Bone: "Weapon", Target: "AimTarget",
			FromAxes: "xxx", FromMin: &[3]float64{0, 0, 0}, FromMax: &[3]float64{1, 1, 1},
			ToMin: &[3]float64{0.5, 0.5, 0.5}, ToMax: &[3]float64{0.5, 1.5, 0.5},
			Extrapolate: extrapolate,
		}
	}
	// AimTarget x runs 0 -> 2 over the clip, so it is 1 at frame 5 and 2 at frame 10.
	for _, tc := range []struct {
		extrapolate bool
		k           int
		y           float64
	}{{false, 0, 0.5}, {false, 5, 1.5}, {false, 10, 1.5}, {true, 10, 2.5}} {
		g := poseAtKey(doc, bakeConstraints(t, doc, mapping(tc.extrapolate)), tc.k)
		if want := (math3d.Vec3{X: 0.5, Y: float32(tc.y), Z: 0.5}); !g[tbWeapon].Pos.ApproxEqual(want, 1e-5) {
			t.Errorf("extrapolate=%v frame %d: Weapon at %v, want %v", tc.extrapolate, tc.k, g[tbWeapon].Pos, want)
		}
	}
	rot := BoneConstraint{
		Type: ConstraintTransformation, Bone: "Weapon", Target: "AimTarget", MapTo: "rotation",
		FromMax: &[3]float64{2, 0, 0}, ToMax: &[3]float64{0, 90, 0}, FromAxes: "xxx",
	}
	if g := poseAtKey(doc, bakeConstraints(t, doc, rot), 5); quatAngleDeg(g[tbWeapon].Rot, animcore.RotY(45*math.Pi/180)) > 0.05 {
		t.Errorf("rotation map: Weapon rot off by %g deg", quatAngleDeg(g[tbWeapon].Rot, animcore.RotY(45*math.Pi/180)))
	}
}

func TestConstraintFollowPath(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	path := [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {2, 1, 1}}
	for _, tc := range []struct {
		offset float64
		want   math3d.Vec3
	}{{0, math3d.Vec3{}}, {1, math3d.Vec3{X: 2, Y: 1, Z: 1}}} {
		an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintFollowPath, Bone: "Weapon", Path: path, PathOffset: tc.offset})
		if g := poseAtKey(doc, an, 4); !g[tbWeapon].Pos.ApproxEqual(tc.want, 1e-5) {
			t.Errorf("offset %g: Weapon at %v, want %v", tc.offset, g[tbWeapon].Pos, tc.want)
		}
	}
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintFollowPath, Bone: "Weapon", Path: path, AnimatePath: true, FollowCurve: true, AimAxis: "+x"})
	g0, g10 := poseAtKey(doc, an, 0), poseAtKey(doc, an, 10)
	if !g0[tbWeapon].Pos.ApproxEqual(math3d.Vec3{}, 1e-5) || !g10[tbWeapon].Pos.ApproxEqual(math3d.Vec3{X: 2, Y: 1, Z: 1}, 1e-5) {
		t.Errorf("animatePath: ends at %v and %v", g0[tbWeapon].Pos, g10[tbWeapon].Pos)
	}
	if fwd := g0[tbWeapon].Rot.RotateVec3(math3d.Vec3{X: 1}); fwd.Dot(math3d.Vec3{X: 1}) < 0.999 {
		t.Errorf("followCurve: forward axis %v, want along +x", fwd)
	}
	// By length: halfway along a straight two-point path is its midpoint.
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintFollowPath, Bone: "Weapon", Path: [][3]float64{{0, 0, 0}, {2, 0, 0}}, PathOffset: 0.5})
	if g := poseAtKey(doc, an, 0); !g[tbWeapon].Pos.ApproxEqual(math3d.Vec3{X: 1}, 1e-3) {
		t.Errorf("half length: Weapon at %v, want (1, 0, 0)", g[tbWeapon].Pos)
	}
	// Path nodes follow their animated positions.
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintFollowPath, Bone: "Weapon", PathNodes: []string{"Head", "AimTarget"}, PathOffset: 1})
	for _, k := range []int{0, 10} {
		if g := poseAtKey(doc, an, k); !g[tbWeapon].Pos.ApproxEqual(g[tbAimTarget].Pos, 1e-5) {
			t.Errorf("pathNodes frame %d: Weapon at %v, want AimTarget %v", k, g[tbWeapon].Pos, g[tbAimTarget].Pos)
		}
	}
}

func TestConstraintClampToStaysOnCurve(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	path := [][3]float64{{0, 0, 0}, {1, 0.5, 0}, {2, 0, 0}, {3, 0.5, 0}}
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintClampTo, Bone: "AimTarget", Path: path})
	table := newPathTable(path, false)
	for k := range len(an.Times) {
		p := vec3Of(poseAtKey(doc, an, k)[tbAimTarget].Pos)
		best := math.Inf(1)
		for i := range 4001 {
			q, _ := table.At(float64(i) / 4000)
			best = min(best, animbvh.Vec3Len(animbvh.SubVec3(p, q)))
		}
		if best > 2e-3 {
			t.Errorf("frame %d: AimTarget at %v is %g off the curve", k, p, best)
		}
	}
	// AimTarget's x is 0 at frame 0 and 2 at frame 10: 0 and 2/3 of the curve's x extent.
	if p := poseAtKey(doc, an, 0)[tbAimTarget].Pos; !p.ApproxEqual(math3d.Vec3{}, 1e-5) {
		t.Errorf("frame 0: AimTarget at %v, want the curve's start", p)
	}
}

func TestConstraintPivot(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	off := [3]float64{0, -0.2, 0}
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintPivot, Bone: "Head", PivotOffset: &off})
	src := unconstrained(t, doc, 10)[tbHead]
	pivot := src.Pos.Add(vec3From64(off))
	want := pivot.Add(src.Rot.Norm().RotateVec3(src.Pos.Sub(pivot)))
	g := poseAtKey(doc, an, 10)
	if !g[tbHead].Pos.ApproxEqual(want, 1e-5) {
		t.Errorf("pivot: Head at %v, want %v", g[tbHead].Pos, want)
	}
	if d := g[tbHead].Pos.Sub(pivot).Len(); !near(float64(d), 0.2, 1e-5) {
		t.Errorf("pivot: Head is %g from the pivot, want 0.2", d)
	}
	// The head's X rotation is positive, so a negative-X range leaves it alone.
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintPivot, Bone: "Head", PivotOffset: &off, RotationRange: "-x"})
	if g := poseAtKey(doc, an, 10); !g[tbHead].Pos.ApproxEqual(src.Pos, 1e-6) {
		t.Errorf("rotationRange -x moved Head to %v", g[tbHead].Pos)
	}
}

func TestConstraintShrinkwrapDistance(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	addGround(doc)
	an := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintShrinkwrap, Bone: "Weapon", Target: "Ground", Distance: 0.05, AimAxis: "+x"})
	g := poseAtKey(doc, an, 0)
	if want := (math3d.Vec3{X: 0.5, Y: 0.15, Z: 0.5}); !g[tbWeapon].Pos.ApproxEqual(want, 1e-5) {
		t.Errorf("nearest_surface: Weapon at %v, want %v", g[tbWeapon].Pos, want)
	}
	if ax := g[tbWeapon].Rot.RotateVec3(math3d.Vec3{X: 1}); !ax.ApproxEqual(math3d.Vec3{Y: 1}, 1e-5) {
		t.Errorf("aimAxis +x not aligned to the normal: %v", ax)
	}
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintShrinkwrap, Bone: "Head", Target: "Ground", Mode: "project", Distance: 0.02})
	for k := range len(an.Times) {
		if y := poseAtKey(doc, an, k)[tbHead].Pos.Y; !near(float64(y), 0.12, 1e-5) {
			t.Errorf("project frame %d: Head y = %g, want 0.12", k, y)
		}
	}
	an = bakeConstraints(t, doc, BoneConstraint{Type: ConstraintShrinkwrap, Bone: "Weapon", Target: "Ground", Mode: "nearest_vertex"})
	if p := poseAtKey(doc, an, 0)[tbWeapon].Pos; !p.ApproxEqual(math3d.Vec3{X: 5, Y: 0.1, Z: 5}, 1e-5) {
		t.Errorf("nearest_vertex: Weapon at %v, want (5, 0.1, 5)", p)
	}
	if _, _, err := ApplyConstraints(doc, ConstrainOptions{Clip: "action", FPS: 10, Constraints: []BoneConstraint{{Type: ConstraintShrinkwrap, Bone: "Weapon", Target: "Head"}}}); err == nil {
		t.Error("shrinkwrap onto a node without a mesh: want an error")
	}
}

func TestBlenderConstraintsInfluenceZeroIsNoOp(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	addGround(doc)
	zero := f64Ptr(0)
	off := [3]float64{0, -0.2, 0}
	inf := math.Inf(1)
	base := bakeConstraints(t, doc, BoneConstraint{Type: ConstraintFloor, Bone: "LeftFoot", FloorOffset: -100})
	for _, c := range []BoneConstraint{
		{Type: ConstraintCopyTransforms, Bone: "Weapon", Target: "RightHand"},
		{Type: ConstraintLimitLocation, Bone: "Hips", Min: &[3]float64{-inf, 2, -inf}},
		{Type: ConstraintLimitScale, Bone: "RightHand", Max: &[3]float64{0.5, 0.5, 0.5}},
		{Type: ConstraintLimitDistance, Bone: "Weapon", Target: "Chest", Distance: 0.1},
		{Type: ConstraintMaintainVolume, Bone: "RightHand"},
		{Type: ConstraintLockedTrack, Bone: "Weapon", Target: "AimTarget"},
		{Type: ConstraintStretchTo, Bone: "RightUpperArm", Target: "AimTarget"},
		{Type: ConstraintChildOf, Bone: "Weapon", Target: "RightHand", SetInverse: true, InverseFrame: 5},
		{Type: ConstraintTransformation, Bone: "Weapon", Target: "AimTarget", ToMax: &[3]float64{1, 1, 1}, FromMax: &[3]float64{1, 1, 1}},
		{Type: ConstraintFollowPath, Bone: "Weapon", Path: [][3]float64{{0, 0, 0}, {1, 0, 0}}, AnimatePath: true, FollowCurve: true},
		{Type: ConstraintClampTo, Bone: "AimTarget", Path: [][3]float64{{0, 0, 0}, {1, 0, 0}}},
		{Type: ConstraintPivot, Bone: "Head", PivotOffset: &off},
		{Type: ConstraintShrinkwrap, Bone: "Weapon", Target: "Ground"},
	} {
		c.Influence = zero
		if got := bakeConstraints(t, doc, c); !reflect.DeepEqual(got.Channels, base.Channels) {
			t.Errorf("%s with influence 0 changed the clip", c.Type)
		}
	}
}

func TestParseBlenderConstraintRulesAndYAML(t *testing.T) {
	doc := makeConstraintTestDoc(t)
	addGround(doc)
	rules := []string{
		"copy_transforms:Weapon:RightHand:0.5:before:local",
		"limit_location:Hips:,,0.8,,,:1:local",
		"limit_scale:RightHand:0.5,1.5,,,,:1",
		"limit_distance:Weapon:Chest:0.5:outside:0.9",
		"limit_distance:Weapon:0,1,0",
		"maintain_volume:RightHand:uniform:x:2:1",
		"locked_track:Weapon:AimTarget:+z:+y:1",
		"stretch_to:RightUpperArm:AimTarget:0.25:x:1.5:1",
		"child_of:Weapon:RightHand:1:3:xz:none:xyz",
		"transformation:Weapon:AimTarget:location:0,1,0,1,0,1:rotation:0,90,0,0,0,0:1:add:extrapolate",
		"follow_path:Weapon:0,0,0;1,0,0;1,1,0:0.25:+x:1",
		"follow_path:Weapon:Head,AimTarget:animate",
		"clamp_to:AimTarget:0,0,0;3,0,0:x:1",
		"pivot:Head",
		"pivot:Head:Chest:0,-0.2,0:+x:0.5",
		"shrinkwrap:Weapon:Ground:project:0.02:1",
	}
	var stack []BoneConstraint
	for _, r := range rules {
		c, err := ParseConstraintRule(r)
		if err != nil {
			t.Errorf("ParseConstraintRule(%q): %v", r, err)
			continue
		}
		stack = append(stack, c)
	}
	if _, _, err := ApplyConstraints(doc, ConstrainOptions{Clip: "action", FPS: 10, Constraints: stack}); err != nil {
		t.Errorf("parsed rules do not resolve: %v", err)
	}
	if c, _ := ParseConstraintRule("limit_location:Hips:,,0.8,,,"); !math.IsInf(c.Min[0], -1) || c.Min[1] != 0.8 || !math.IsInf(c.Max[1], 1) {
		t.Errorf("open bounds parsed as min %v max %v", *c.Min, *c.Max)
	}
	for _, bad := range []string{
		"copy_transforms:Weapon",
		"limit_location:Hips:1,2,3",
		"child_of:Weapon:RightHand:1:frame",
		"transformation:Weapon:AimTarget:location:0,1,,,0,1:rotation:0,90,0,0,0,0",
		"follow_path:Weapon:Head",
		"pivot:Head::1,2",
	} {
		if _, err := ParseConstraintRule(bad); err == nil {
			t.Errorf("ParseConstraintRule(%q): want an error", bad)
		}
	}

	yamlStack := `
constraints:
  - type: limit_location
    bone: Hips
    min: [-.inf, 0.8, -.inf]
  - type: follow_path
    bone: Weapon
    path: [[0, 0, 0], [1, 0, 0], [1, 1, 0]]
    offset: 0.5
    followCurve: true
    aimAxis: +x
  - type: pivot
    bone: Head
    offset: [0, -0.2, 0]
    rotationRange: +x
  - type: child_of
    bone: Weapon
    target: RightHand
    setInverse: true
    inverseFrame: 2
    useScale: none
  - type: stretch_to
    bone: RightUpperArm
    target: AimTarget
    mode: none
    bulgeMax: 1.2
    bulgeSmooth: 0.5
  - type: transformation
    bone: Weapon
    target: AimTarget
    mapFrom: rotation
    mapTo: scale
    fromMax: [90, 0, 0]
    toMax: [2, 1, 1]
    mix: multiply
  - type: shrinkwrap
    bone: LeftFoot
    target: Ground
    mode: project
    projectAxis: -y
    projectBoth: true
    projectLimit: 2
  - type: maintain_volume
    bone: RightHand
    mode: strict
    freeAxis: z
    volume: 1
  - type: limit_distance
    bone: Weapon
    target: Chest
    mode: surface
    distance: 0.6
  - type: copy_transforms
    bone: Weapon
    target: RightHand
    mix: after
  - type: locked_track
    bone: Head
    targetPos: [0, 1.6, 2]
    lockAxis: +y
    aimAxis: +z
  - type: clamp_to
    bone: AimTarget
    pathNodes: [Head, Weapon]
    mainAxis: auto
    closed: true
`
	list, err := ParseConstraintYAML([]byte(yamlStack))
	if err != nil {
		t.Fatal(err)
	}
	if list[1].PathOffset != 0.5 || list[2].PivotOffset == nil || (*list[2].PivotOffset)[1] != -0.2 || !math.IsInf(list[0].Min[0], -1) {
		t.Fatalf("unexpected YAML decode: %+v %+v %+v", list[0], list[1], list[2])
	}
	if _, _, err := ApplyConstraints(doc, ConstrainOptions{Clip: "action", FPS: 10, Constraints: list}); err != nil {
		t.Errorf("YAML stack does not resolve: %v", err)
	}

	// Invalid specifications fail at resolve time.
	for _, c := range []BoneConstraint{
		{Type: ConstraintCopyTransforms, Bone: "Weapon", Target: "RightHand", Mix: "add"},
		{Type: ConstraintLimitLocation, Bone: "Hips"},
		{Type: ConstraintLimitScale, Bone: "Hips", Min: &[3]float64{2, 0, 0}, Max: &[3]float64{1, 1, 1}},
		{Type: ConstraintLimitDistance, Bone: "Weapon", Target: "Chest", Mode: "near"},
		{Type: ConstraintMaintainVolume, Bone: "RightHand", FreeAxis: "w"},
		{Type: ConstraintLockedTrack, Bone: "Weapon", Target: "AimTarget", AimAxis: "+y", LockAxis: "-y"},
		{Type: ConstraintStretchTo, Bone: "RightUpperArm", Target: "AimTarget", AimAxis: "+y", Mode: "y"},
		{Type: ConstraintChildOf, Bone: "Weapon", TargetPos: &[3]float64{1, 1, 1}},
		{Type: ConstraintTransformation, Bone: "Weapon", Target: "AimTarget", MapTo: "scale", Mix: "add"},
		{Type: ConstraintFollowPath, Bone: "Weapon"},
		{Type: ConstraintClampTo, Bone: "Weapon", Path: [][3]float64{{0, 0, 0}, {1, 0, 0}}, MainAxis: "w"},
		{Type: ConstraintPivot, Bone: "Head", RotationRange: "sometimes"},
		{Type: ConstraintShrinkwrap, Bone: "Weapon", Target: "Ground", Mode: "inside"},
	} {
		if _, _, err := ApplyConstraints(doc, ConstrainOptions{Clip: "action", FPS: 10, Constraints: []BoneConstraint{c}}); err == nil {
			t.Errorf("%s %+v: want a resolve error", c.Type, c)
		}
	}
}

// blenderPose is one key of an object in testdata/blender/constraints_golden.json.
type blenderPose struct {
	Loc   [3]float64
	Quat  [4]float64 // w, x, y, z
	Scale [3]float64
}

func (p blenderPose) transform() math3d.Transform {
	return math3d.Transform{Pos: vec3From64(p.Loc), Rot: math3d.Quat{W: float32(p.Quat[0]), X: float32(p.Quat[1]), Y: float32(p.Quat[2]), Z: float32(p.Quat[3])}.Norm(), Scale: vec3From64(p.Scale)}
}

// blenderGoldenDoc builds the scene of a golden case: root nodes Owner and Target keyed at t = 0 and 1 with the case's poses, and, for shrinkwrap, a quad named Ground at the case's height.
func blenderGoldenDoc(owner, target []blenderPose, ground *float64) *gltf.Document {
	doc := &gltf.Document{}
	anim := gltf.Animation{Name: "action", Duration: 1}
	for _, poses := range [][]blenderPose{owner, target} {
		if poses == nil {
			continue
		}
		n := len(doc.Nodes)
		doc.Nodes = append(doc.Nodes, gltf.Node{Name: [2]string{"Owner", "Target"}[n], Translation: poses[0].transform().Pos, Rotation: poses[0].transform().Rot, Scale: poses[0].transform().Scale, Mesh: -1, Skin: -1})
		var pos, rot, scl []float32
		for _, p := range poses {
			t := p.transform()
			pos = append(pos, t.Pos.X, t.Pos.Y, t.Pos.Z)
			rot = append(rot, t.Rot.X, t.Rot.Y, t.Rot.Z, t.Rot.W)
			scl = append(scl, t.Scale.X, t.Scale.Y, t.Scale.Z)
		}
		times := []float32{0, 1}
		anim.Channels = append(anim.Channels,
			gltf.AnimationChannel{TargetNode: n, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: pos, Stride: 3},
			gltf.AnimationChannel{TargetNode: n, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: rot, Stride: 4},
			gltf.AnimationChannel{TargetNode: n, Path: gltf.PathScale, Interpolation: gltf.InterpolationLinear, Times: times, Values: scl, Stride: 3})
	}
	joints := make([]int, len(doc.Nodes))
	for i := range joints {
		joints[i] = i
	}
	doc.Skins = []gltf.Skin{{Name: "Rig", Joints: joints}}
	doc.Animations = []gltf.Animation{anim}
	if ground != nil {
		addGround(doc)
		doc.Nodes[len(doc.Nodes)-1].Translation.Y = float32(*ground)
	}
	return doc
}

// TestBlenderConstraintsMatchBlender runs every case of testdata/blender/constraints_golden.json, Blender's results for the same constraints on keyed empties written by constraints_golden.py, and compares the owner's model-space transform at both keys.
func TestBlenderConstraintsMatchBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/blender/constraints_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name                  string
		Constraint            BoneConstraint
		Owner, Target, Result []blenderPose
		Ground                *float64
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	var worstPos, worstRot, worstScale float64
	for _, c := range cases {
		doc := blenderGoldenDoc(c.Owner, c.Target, c.Ground)
		c.Constraint.Bone = "Owner"
		an, _, err := ApplyConstraints(doc, ConstrainOptions{Clip: "action", FPS: 1, Constraints: []BoneConstraint{c.Constraint}})
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		// A path's points go by length through a table of pathSamplesPerSegment samples per segment, good to about a millimetre, as TestConstraintClampToStaysOnCurve allows.
		posTol := 1e-4
		if c.Constraint.Type == ConstraintClampTo || c.Constraint.Type == ConstraintFollowPath {
			posTol = 2e-3
		}
		for k, want := range c.Result {
			got, w := poseAtKey(doc, an, k)[0], want.transform()
			dp, dr, ds := float64(got.Pos.Sub(w.Pos).Len()), rotationOffDeg(got.Rot, w.Rot), float64(got.Scale.Sub(w.Scale).Len())
			if posTol == 1e-4 {
				worstPos = max(worstPos, dp)
			}
			worstRot, worstScale = max(worstRot, dr), max(worstScale, ds)
			if dp > posTol || dr > 0.01 || ds > 1e-4 {
				t.Errorf("%s key %d: owner %+v, Blender gives %+v (off by %.3g m, %.3g deg, %.3g in scale)", c.Name, k, got, w, dp, dr, ds)
			}
		}
	}
	t.Logf("%d cases, max error %.3g m (paths aside), %.3g deg, %.3g in scale", len(cases), worstPos, worstRot, worstScale)
}

// rotationOffDeg is the angle in degrees between rotations a and b, computed in float64 from the vector part of a⁻¹b so that nearly equal float32 quaternions do not lose it to an arccosine near 1.
func rotationOffDeg(a, b math3d.Quat) float64 {
	d := a.Norm().Inverse().Mul(b.Norm())
	v := math.Sqrt(float64(d.X)*float64(d.X) + float64(d.Y)*float64(d.Y) + float64(d.Z)*float64(d.Z))
	return 2 * math.Atan2(v, math.Abs(float64(d.W))) * 180 / math.Pi
}
