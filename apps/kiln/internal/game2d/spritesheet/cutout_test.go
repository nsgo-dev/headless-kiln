package spritesheet

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// armRig is an arm joint 1 m up with a hand joint 1 m further along its +Y, as a cutout subject of bones root, arm and hand.
func armRig(t *testing.T) (*cutoutSubject, *scene3d.Node) {
	t.Helper()
	arm, hand := scene3d.NewNode("arm"), scene3d.NewNode("hand")
	arm.SetPosition(math3d.Vec3{Y: 1})
	hand.SetPosition(math3d.Vec3{Y: 1})
	if err := arm.AddChild(hand); err != nil {
		t.Fatal(err)
	}
	return &cutoutSubject{joints: []*scene3d.Node{arm, hand}, parent: []int{-1, 0, 1}, names: []string{"root", "arm", "hand"}}, arm
}

// compose returns the world poses the bind pose plus the offsets in loc give, as a runtime composes them.
func compose(parent []int, loc []pose2D) []pose2D {
	w := make([]pose2D, len(loc))
	for bi := 1; bi < len(loc); bi++ {
		pp := w[parent[bi]]
		x, y := rotate2D(loc[bi].X, loc[bi].Y, pp.Rot)
		w[bi] = pose2D{X: pp.X + x, Y: pp.Y + y, Rot: pp.Rot + loc[bi].Rot}
	}
	return w
}

// TestCutoutProjectsRotationAboutViewAxis checks that a joint turned about the view axis turns its 2D bone by the same angle, counter-clockwise as the picture shows it, and that composing the local poses puts the child at its projected joint, from the side and the front; a turn about the vertical axis, out of the side view's plane, leaves the bone's angle alone and only foreshortens it.
func TestCutoutProjectsRotationAboutViewAxis(t *testing.T) {
	const ppm = 100
	for _, tc := range []struct {
		view      string
		axis      math3d.Vec3
		wantSign  float64
		rightOf   func(p math3d.Vec3) float64
		inPlane   bool
		angleDegs []float64
	}{
		// From the side the camera looks along +X, so a right-handed turn about +X is clockwise on the picture.
		{CutoutSide, math3d.Vec3{X: 1}, -1, func(p math3d.Vec3) float64 { return float64(p.Z) }, true, []float64{-120, -30, 0, 15, 45, 90, 170}},
		// From the front it looks along -Z, so a turn about +Z is counter-clockwise.
		{CutoutFront, math3d.Vec3{Z: 1}, 1, func(p math3d.Vec3) float64 { return float64(p.X) }, true, []float64{-90, -10, 30, 135}},
		{CutoutSide, math3d.Vec3{Y: 1}, 0, func(p math3d.Vec3) float64 { return float64(p.Z) }, false, []float64{30, 60}},
	} {
		sub, arm := armRig(t)
		p := newPoser(sub, viewBasis(tc.view), 0, 0, ppm)
		bones := p.setup()
		if bones[1].WorldRotation != 90 || bones[1].Length != ppm || bones[2].X != ppm {
			t.Fatalf("%s setup: %+v; want the arm pointing up (90 degrees), %d px long, with the hand at its tip", tc.view, bones, ppm)
		}
		for _, deg := range tc.angleDegs {
			arm.SetRotation(math3d.QuatFromAxisAngle(tc.axis, float32(deg*math.Pi/180)))
			loc := p.local(p.world())
			got := wrapDeg(loc[1].Rot - p.bind[1].Rot)
			if want := tc.wantSign * deg; math.Abs(wrapDeg(got-want)) > 1e-3 {
				t.Errorf("%s, %v degrees about %v: arm turns %v degrees, want %v", tc.view, deg, tc.axis, got, want)
			}
			w := compose(sub.parent, loc)
			hand := hand3D(arm)
			if wx, wy := tc.rightOf(hand)*ppm, float64(hand.Y)*ppm; math.Hypot(w[2].X-wx, w[2].Y-wy) > 1e-3 {
				t.Errorf("%s, %v degrees about %v: hand at (%v, %v), want its projection (%v, %v)", tc.view, deg, tc.axis, w[2].X, w[2].Y, wx, wy)
			}
			if tc.inPlane {
				// In the picture's plane, the bone still points from its joint at its child.
				dir := math.Atan2(w[2].Y-w[1].Y, w[2].X-w[1].X) * 180 / math.Pi
				if math.Abs(wrapDeg(dir-w[1].Rot)) > 1e-3 {
					t.Errorf("%s, %v degrees: arm points at %v degrees, its hand lies at %v", tc.view, deg, w[1].Rot, dir)
				}
			}
		}
	}
}

func hand3D(arm *scene3d.Node) math3d.Vec3 {
	return arm.Children()[0].WorldMatrix().TransformPoint(math3d.Vec3{})
}

// TestTwistDegWraps checks the twist of a turn past half a revolution wraps into (-180, 180].
func TestTwistDegWraps(t *testing.T) {
	for _, deg := range []float64{0, 179, 180, 181, 270, -90, 359} {
		q := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(deg*math.Pi/180))
		if got, want := twistDeg(q, math3d.Vec3{X: 1}), wrapDeg(deg); math.Abs(wrapDeg(got-want)) > 1e-3 || got <= -180 || got > 180 {
			t.Errorf("twist of %v degrees = %v, want %v", deg, got, want)
		}
	}
}

func TestCutoutSpineAtlasText(t *testing.T) {
	rig := &CutoutRig{Image: "rig.png", Width: 64, Height: 32, Parts: []CutoutPart{{Name: "head", Region: [4]int{1, 2, 3, 4}}, {Name: "arm", Region: [4]int{5, 6, 7, 8}}}}
	want := "rig.png\nsize:64,32\nfilter:Linear,Linear\nhead\nbounds:1,2,3,4\narm\nbounds:5,6,7,8\n"
	if got := string(rig.SpineAtlas()); got != want {
		t.Fatalf("SpineAtlas() = %q, want %q", got, want)
	}
}
