package autorig

import (
	"math"
	"testing"
)

// archerOBJ is clothedOBJ's body without its clothes, sculpted from testdata/archer.sculpt.yaml, holding in its left hand a bow fused to it, whose limbs run from the grip at (0.375, 0.80) up to (0.45, 1.20) and down to (0.45, 0.42), and in its right a staff of its own at x = -0.375 from y = 0.40 to 1.25, close beside the wrist.
const archerOBJ = "testdata/archer.obj"

// skirtHandOBJ is archerOBJ's body with its hands drawn in to a flared skirt fused to its waist, sculpted from testdata/skirthand.sculpt.yaml, its left hand, at the wrist (0.28, 0.88, 0.02), resting on a band 3 to 6 cm off the skirt that wraps from front to back between y = 0.73 and 0.87 and meets the body only at the hand, as a generated model fuses a hand to the garment it touches.
const skirtHandOBJ = "testdata/skirthand.obj"

// mannequinOBJ is the 1.77 m fashion mannequin of kiln gen mesh mannequin -pose neutral -stand=false, facing +Z and built of separate shells that overlap: the torso, the neck, the head, each arm from shoulder to hand, each leg from hip to ankle, each knee ball and each foot's two parts. Its hands hang beside its thighs, the wrists at (±0.265, 0.85, 0.02), its elbows at (±0.255, 1.12), its knees at y = 0.48 and its ankles at 0.08.
const mannequinOBJ = "testdata/mannequin.obj"

func TestHeldPropsBindRigidly(t *testing.T) {
	m := loadOBJ(t, archerOBJ)
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Props) != 2 || r.Bones[r.Props[0].Bone].Name != "LeftHand" || r.Bones[r.Props[1].Bone].Name != "RightHand" {
		t.Fatalf("props = %+v, want one in each hand", r.Props)
	}
	left, right := boneIndex(t, "LeftHand"), boneIndex(t, "RightHand")
	var bow, staff int
	for v, p := range m.Positions {
		in := r.Influences[v]
		var want uint16
		switch {
		case p[0] > 0.4 && (p[1] > 1 || p[1] < 0.6):
			want = left
			bow++
		case p[0] < -0.35 && p[0] > -0.4 && (p[1] > 1.05 || p[1] < 0.6):
			want = right
			staff++
		default:
			continue
		}
		if in.Joints[0] != want || in.Weights[0] != 1 {
			t.Fatalf("held vertex %v has influence %+v, want all on %s", p, in, r.Bones[want].Name)
		}
	}
	if bow < 50 || staff < 50 {
		t.Fatalf("found %d bow and %d staff vertices away from the hands", bow, staff)
	}
	for _, p := range r.Props {
		if p.Vertices < 100 {
			t.Errorf("%s holds %d vertices", r.Bones[p.Bone].Name, p.Vertices)
		}
	}
	// The arms end at the hands rather than running out along what they hold.
	lm := landmarks(r)
	for name, want := range map[string][3]float64{
		"elbow.L": {0.25, 1.07, 0}, "wrist.L": {0.34, 0.88, 0.02}, "handTip.L": {0.38, 0.76, 0.03},
		"elbow.R": {-0.25, 1.07, 0}, "wrist.R": {-0.34, 0.88, 0.02}, "handTip.R": {-0.38, 0.76, 0.03},
	} {
		if d := length(sub(lm[name].Pos, want)); d > 0.1 {
			t.Errorf("%s at %v, %.3f m from %v", name, lm[name].Pos, d, want)
		}
	}
}

func TestNoHeldProps(t *testing.T) {
	// Hands that hang beside a skirt, rest within its layers or hold nothing hold no prop.
	for _, path := range []string{humanOBJ, clothedOBJ, layeredOBJ, "testdata/ipose.obj"} {
		r, err := Humanoid(loadOBJ(t, path), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Props) > 0 {
			t.Errorf("%s: props = %+v", path, r.Props)
		}
	}
}

func TestHandOnGarmentHoldsNothing(t *testing.T) {
	// The band runs on well past the hand, as what a hand holds does, but lies on the skirt all along. The left arm is set, since the fit would follow the band beside the torso as the arm.
	arm := map[string][3]float64{"shoulder.L": {0.12, 1.27, 0}, "elbow.L": {0.25, 1.07, 0}, "wrist.L": {0.28, 0.88, 0.02}, "handTip.L": {0.31, 0.76, 0.03}}
	r, err := Humanoid(loadOBJ(t, skirtHandOBJ), Options{Landmarks: arm})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Props) > 0 {
		t.Fatalf("props = %+v, want none", r.Props)
	}
}

func TestShellsBesideTheHandAreBody(t *testing.T) {
	// Each leg's shell lies within the reach of the hand hanging beside it, and meets the torso's only near there, as a staff of its own meets the hand: the legs, knee balls and feet were held by the hands, and the fit run again without them put the knees and ankles at the crotch.
	m := loadOBJ(t, mannequinOBJ)
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Props) > 0 {
		t.Fatalf("props = %+v, want none", r.Props)
	}
	if r.FallbackVertices > 0 {
		t.Errorf("%d vertices reached by no bone", r.FallbackVertices)
	}
	lm := landmarks(r)
	for name, want := range map[string][3]float64{
		"elbow.L": {0.255, 1.12, 0}, "wrist.L": {0.265, 0.85, 0.02}, "knee.L": {0.1, 0.48, 0}, "ankle.L": {0.1, 0.08, 0},
		"elbow.R": {-0.255, 1.12, 0}, "wrist.R": {-0.265, 0.85, 0.02}, "knee.R": {-0.1, 0.48, 0}, "ankle.R": {-0.1, 0.08, 0},
	} {
		if d := length(sub(lm[name].Pos, want)); d > 0.05 || lm[name].Source != Detected {
			t.Errorf("%s at %v (%s), %.3f m from %v", name, lm[name].Pos, lm[name].Source, d, want)
		}
	}
	// The hands end at y = 0.744: nothing below them is the hands'.
	left, right := boneIndex(t, "LeftHand"), boneIndex(t, "RightHand")
	for v, p := range m.Positions {
		if p[1] >= 0.7 {
			continue
		}
		for k, j := range r.Influences[v].Joints {
			if r.Influences[v].Weights[k] > 0 && (j == left || j == right) {
				t.Fatalf("vertex %v below the hands has influence %+v", p, r.Influences[v])
			}
		}
	}
}

// A bag worn on one hip adds to one side of the torso's layers it hangs over; the spine stays on the body's centre line rather than following it over by a centimetre or two (#3080).
func TestSideBagKeepsTheCentreLine(t *testing.T) {
	bare, err := Humanoid(loadOBJ(t, humanOBJ), Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := loadOBJ(t, humanOBJ)
	lo, hi := [3]float64{0.10, 0.88, -0.02}, [3]float64{0.24, 1.05, 0.14}
	base := int32(len(m.Positions))
	for i := range 8 {
		m.Positions = append(m.Positions, [3]float64{[2]float64{lo[0], hi[0]}[i&1], [2]float64{lo[1], hi[1]}[i>>1&1], [2]float64{lo[2], hi[2]}[i>>2&1]})
	}
	for _, f := range [][4]int32{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		m.Triangles = append(m.Triangles, [3]int32{base + f[0], base + f[1], base + f[2]}, [3]int32{base + f[0], base + f[2], base + f[3]})
	}
	bag, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, b := landmarks(bare), landmarks(bag)
	for _, name := range []string{"hips", "spine", "chest", "neck"} {
		if d := b[name].Pos[0] - a[name].Pos[0]; math.Abs(d) > 0.25*bag.VoxelSize {
			t.Errorf("%s at x = %.4f with the bag, %.4f without, want the same centre line", name, b[name].Pos[0], a[name].Pos[0])
		}
	}
}
