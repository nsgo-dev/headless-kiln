package sceneface

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestAddFaceBonesRegions fits brow, cheek and lip joints with the jaw and eyes to the test head with eyeballs and a lip seam: the brows sit over the eyes and the cheeks below and outside them, placed from the eyeballs; the lips either side of the seam and at its corners, the lower lip under Jaw; every joint takes weight, each Left joint takes the mirror image of its Right joint's weights, no eyeball vertex goes to them, every vertex's weights sum to one, raising a brow moves only its own side above the eyes, and a second fit is the same.
func TestAddFaceBonesRegions(t *testing.T) {
	fx := faceFixture{eyes: true, slit: true}
	kinds := []string{FaceBoneJaw, FaceBoneEyes, FaceBoneBrows, FaceBoneCheeks, FaceBoneLips}
	b := riggedFaceFixture(t, fx)
	rep, err := AddFaceBones(b, FaceBonesOptions{Kinds: kinds})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Skipped) != 0 || len(rep.Brows) != 4 || len(rep.Cheeks) != 2 || len(rep.Lips) != 4 {
		t.Fatalf("report %+v", rep)
	}
	eyeY := fixEyes[0][1]
	for _, r := range append(append(slices.Clone(rep.Brows), rep.Cheeks...), rep.Lips...) {
		if r.Vertices == 0 {
			t.Errorf("%s weighs no vertex", r.Joint)
		}
		_, j := jointNamed(t, b, r.Joint)
		parent := "Head"
		if r.Joint == "LowerLip" {
			parent = "Jaw"
		}
		if j.Parent() == nil || j.Parent().Name != parent {
			t.Errorf("%s hangs from %v, want %s", r.Joint, j.Parent(), parent)
		}
		p := r.Pivot
		left := p[0] > 0
		switch r.Joint {
		case "RightInnerBrow", "RightOuterBrow", "LeftInnerBrow", "LeftOuterBrow":
			if r.From != PlacedEyes || p[1] < eyeY+fixEyeR || p[1] > eyeY+0.05 || left != (r.Joint[0] == 'L') {
				t.Errorf("%s at %v (%s), want over the %s eye", r.Joint, p, r.From, r.Joint[:4])
			}
		case "RightCheek", "LeftCheek":
			if r.From != PlacedEyes || p[1] > eyeY-fixEyeR || p[1] < fixMouthY || left != (r.Joint[0] == 'L') {
				t.Errorf("%s at %v (%s), want between the eye and the mouth on its side", r.Joint, p, r.From)
			}
		case "UpperLip":
			if r.From != MouthSeam || p[1] <= fixMouthY || math.Abs(p[0]) > 1e-6 {
				t.Errorf("UpperLip at %v (%s), want above the seam", p, r.From)
			}
		case "LowerLip":
			if p[1] >= fixMouthY || math.Abs(p[0]) > 1e-6 {
				t.Errorf("LowerLip at %v, want below the seam", p)
			}
		case "RightLipCorner", "LeftLipCorner":
			if math.Abs(p[1]-fixMouthY) > 0.004 || math.Abs(math.Abs(p[0])-fixSlitHal) > 0.006 || left != (r.Joint[0] == 'L') {
				t.Errorf("%s at %v, want at the seam's end", r.Joint, p)
			}
		}
	}

	vs := skinnedVerts(b)
	idx := map[string]int{}
	for _, name := range []string{"LeftInnerBrow", "RightInnerBrow", "LeftOuterBrow", "RightOuterBrow", "LeftCheek", "RightCheek", "LeftLipCorner", "RightLipCorner", "UpperLip", "LowerLip", "LeftEye", "RightEye"} {
		idx[name], _ = jointNamed(t, b, name)
	}
	type key [3]int64
	at := map[key]skinnedVert{}
	k := func(p [3]float64) key {
		return key{int64(math.Round(p[0] * 1e5)), int64(math.Round(p[1] * 1e5)), int64(math.Round(p[2] * 1e5))}
	}
	for _, sv := range vs {
		w := [4]float32{sv.weights.X, sv.weights.Y, sv.weights.Z, sv.weights.W}
		if s := w[0] + w[1] + w[2] + w[3]; math.Abs(float64(s)-1) > 1e-5 {
			t.Fatalf("weights %v sum to %g", sv.weights, s)
		}
		for s, c := range fixEyes {
			onHead := math.Abs(scenesculpt.Dist3(sv.rest, fixHead)-fixHeadR) < 1e-4
			if !onHead && scenesculpt.Dist3(sv.rest, c) < 1.05*fixEyeR && weightOf(sv, idx[[2]string{"RightEye", "LeftEye"}[s]]) != 1 {
				t.Fatalf("eyeball vertex %v weighs %v on %v", sv.rest, sv.weights, sv.joints)
			}
		}
		at[k(sv.rest)] = sv
	}
	mirrored := 0
	for _, sv := range vs {
		if sv.rest[0] < 0.005 {
			continue
		}
		o, ok := at[k([3]float64{-sv.rest[0], sv.rest[1], sv.rest[2]})]
		if !ok {
			continue
		}
		mirrored++
		for _, pair := range [][2]string{{"LeftInnerBrow", "RightInnerBrow"}, {"LeftOuterBrow", "RightOuterBrow"}, {"LeftCheek", "RightCheek"}, {"LeftLipCorner", "RightLipCorner"}, {"UpperLip", "UpperLip"}, {"LowerLip", "LowerLip"}} {
			if l, r := weightOf(sv, idx[pair[0]]), weightOf(o, idx[pair[1]]); math.Abs(l-r) > 1e-4 {
				t.Fatalf("%s weighs %g at %v, %s %g at its mirror", pair[0], l, sv.rest, pair[1], r)
			}
		}
	}
	if mirrored < 1000 {
		t.Fatalf("only %d vertices have a mirror image", mirrored)
	}

	// Raising the left inner brow 5 mm moves skin above the eyes on the left alone.
	_, brow := jointNamed(t, b, "LeftInnerBrow")
	brow.SetPosition(brow.Local.Pos.Add(math3d.Vec3{Y: 0.005}))
	moved := 0
	for _, sv := range skinnedVerts(b) {
		d := scenesculpt.Dist3(sv.rest, sv.posed)
		if d < 1e-6 {
			continue
		}
		if sv.rest[0] < 0 || sv.rest[1] < eyeY || sv.rest[2] < 0 {
			t.Fatalf("raising the left inner brow moves %v by %g", sv.rest, d)
		}
		moved++
	}
	if moved < 10 {
		t.Errorf("raising the left inner brow moves %d vertices", moved)
	}

	again, err := AddFaceBones(riggedFaceFixture(t, fx), FaceBonesOptions{Kinds: kinds})
	if err != nil || !reflect.DeepEqual(rep, again) {
		t.Errorf("a second fit differs: %+v, %v", again, err)
	}
}

// TestAddFaceBonesRegionsByProportion places the brows and cheeks of a head with no eyeballs by a head's usual proportions and skips the lips of one with no mouth line, keeping the joints of a rig that has them.
func TestAddFaceBonesRegionsByProportion(t *testing.T) {
	b := riggedFaceFixture(t, faceFixture{})
	rep, err := AddFaceBones(b, FaceBonesOptions{Kinds: []string{FaceBoneBrows, FaceBoneCheeks, FaceBoneLips}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Brows) != 4 || len(rep.Cheeks) != 2 || len(rep.Lips) != 0 || len(rep.Skipped) != 1 || rep.Skipped[0].Kind != FaceBoneLips {
		t.Fatalf("report %+v", rep)
	}
	for _, r := range append(slices.Clone(rep.Brows), rep.Cheeks...) {
		if r.From != PlacedProportion || r.Vertices == 0 {
			t.Errorf("%s placed by %s, weighing %d vertices", r.Joint, r.From, r.Vertices)
		}
	}
	n := len(scenelod.HumanoidSkin(b).Joints)
	again, err := AddFaceBones(b, FaceBonesOptions{Kinds: []string{FaceBoneBrows}})
	if err != nil || len(again.Brows) != 0 || len(again.Skipped) != 1 || len(scenelod.HumanoidSkin(b).Joints) != n {
		t.Errorf("brows on a rig with brows: %+v, %v", again, err)
	}
}
