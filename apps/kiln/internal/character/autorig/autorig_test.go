package autorig

import (
	"bufio"
	"math"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// humanOBJ is a 1.77 m T-pose humanoid facing +Z, sculpted from testdata/human.sculpt.yaml: its elbows are at x = ±0.45, its wrists at ±0.71, its knees at y = 0.52 and its ankles at 0.10.
const humanOBJ = "testdata/human.obj"

// loadOBJ reads the positions and faces of an .obj file, fanning polygons into triangles.
func loadOBJ(t *testing.T, path string) Mesh {
	t.Helper()
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	var m Mesh
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) == 0 {
			continue
		}
		switch fs[0] {
		case "v":
			var p [3]float64
			for a := range 3 {
				if p[a], err = strconv.ParseFloat(fs[1+a], 64); err != nil {
					t.Fatal(err)
				}
			}
			m.Positions = append(m.Positions, p)
		case "f":
			var ids []int32
			for _, x := range fs[1:] {
				n, err := strconv.Atoi(strings.Split(x, "/")[0])
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, int32(n-1))
			}
			for i := 1; i+1 < len(ids); i++ {
				m.Triangles = append(m.Triangles, [3]int32{ids[0], ids[i], ids[i+1]})
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return m
}

func landmarks(r *Result) map[string]Landmark {
	out := map[string]Landmark{}
	for _, l := range r.Landmarks {
		out[l.Name] = l
	}
	return out
}

func boneIndex(t *testing.T, name string) uint16 {
	t.Helper()
	for i, b := range HumanoidBones {
		if b.Name == name {
			return uint16(i)
		}
	}
	t.Fatalf("no bone %s", name)
	return 0
}

// weightOn returns the weight in influence in on bone b.
func weightOn(in Influence, b uint16) float32 {
	var w float32
	for k := range 4 {
		if in.Joints[k] == b {
			w += in.Weights[k]
		}
	}
	return w
}

// TestHumanoidLandmarks fits the T-pose humanoid and checks every landmark against the sculpt it was made from, within a few voxels, and that the left and right landmarks mirror each other.
func TestHumanoidLandmarks(t *testing.T) {
	r, err := Humanoid(loadOBJ(t, humanOBJ), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 0 {
		t.Errorf("warnings on a clean T-pose: %+v", r.Warnings)
	}
	lm := landmarks(r)
	for _, l := range r.Landmarks {
		if l.Source != Detected {
			t.Errorf("%s is %s, want detected", l.Name, l.Source)
		}
	}
	near := func(name string, want [3]float64, tol float64) {
		t.Helper()
		if d := length(sub(lm[name].Pos, want)); d > tol {
			t.Errorf("%s at %.3f, want within %g of %v (off by %.3f)", name, lm[name].Pos, tol, want, d)
		}
	}
	near("elbow.L", [3]float64{0.45, 1.44, 0}, 0.04)
	near("wrist.L", [3]float64{0.71, 1.44, 0}, 0.04)
	near("knee.L", [3]float64{0.10, 0.52, 0}, 0.04)
	near("ankle.L", [3]float64{0.10, 0.10, 0}, 0.04)
	near("headTop", [3]float64{0, 1.77, 0.01}, 0.02)
	near("shoulder.L", [3]float64{0.17, 1.44, 0}, 0.05)
	near("hip.L", [3]float64{0.09, 0.95, 0}, 0.05)
	if y := lm["crotch"].Pos[1]; y < 0.82 || y > 0.92 {
		t.Errorf("crotch at y = %.3f, want 0.82 to 0.92", y)
	}
	if y := lm["neck"].Pos[1]; y < 1.42 || y > 1.56 {
		t.Errorf("neck at y = %.3f, want on the neck, 1.42 to 1.56", y)
	}
	if z := lm["toe.L"].Pos[2]; z < 0.12 {
		t.Errorf("toe.L at z = %.3f, want at the front of the foot", z)
	}
	for _, l := range r.Landmarks {
		if !strings.HasSuffix(l.Name, ".L") {
			continue
		}
		mirror := lm[strings.TrimSuffix(l.Name, ".L")+".R"].Pos
		mirror[0] = -mirror[0]
		tol := 3 * r.VoxelSize
		if l.Name == "handTip.L" {
			// The hand tip is the voxel farthest along the arm, which on a rounded hand can fall either side of its middle.
			tol = 5 * r.VoxelSize
		}
		if d := length(sub(l.Pos, mirror)); d > tol {
			t.Errorf("%s at %.3f and its mirror at %.3f are %.3f apart", l.Name, l.Pos, mirror, d)
		}
	}
	if len(r.Bones) != len(HumanoidBones) || r.Bones[0].Parent != -1 {
		t.Fatalf("bones = %+v", r.Bones)
	}
	for i, b := range r.Bones {
		if b.Name != HumanoidBones[i].Name || b.Head != lm[HumanoidBones[i].Head].Pos || b.Tail != lm[HumanoidBones[i].Tail].Pos {
			t.Errorf("bone %d = %+v, want %s from %s to %s", i, b, HumanoidBones[i].Name, HumanoidBones[i].Head, HumanoidBones[i].Tail)
		}
	}
}

// TestHumanoidWeights checks the weights of the T-pose humanoid: at most four normalised influences per vertex, the forearm's vertices on the forearm bone alone, the torso's on no arm, and no vertex on a limb of the other side, but for a little of the other thigh within 5 cm of the crotch, where the two legs part.
func TestHumanoidWeights(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Influences) != len(m.Positions) || r.FallbackVertices != 0 {
		t.Fatalf("%d influences for %d vertices, %d fallback", len(r.Influences), len(m.Positions), r.FallbackVertices)
	}
	lowerL := boneIndex(t, "LeftLowerArm")
	crotch := landmarks(r)["crotch"].Pos[1]
	forearm, torso := 0, 0
	for v, in := range r.Influences {
		var sum float64
		for k, w := range in.Weights {
			if w < 0 || (w > 0 && w < minWeight/2) || int(in.Joints[k]) >= len(r.Bones) {
				t.Fatalf("vertex %d: influence %+v", v, in)
			}
			sum += float64(w)
		}
		if math.Abs(sum-1) > 1e-6 {
			t.Fatalf("vertex %d: weights sum to %v", v, sum)
		}
		p := m.Positions[v]
		// The middle of the left forearm, between x 0.54 and 0.64.
		if p[0] > 0.54 && p[0] < 0.64 && p[1] > 1.35 {
			forearm++
			if w := weightOn(in, lowerL); w < 0.95 {
				t.Errorf("forearm vertex %v weighs %.3f on LeftLowerArm (%+v)", p, w, in)
			}
		}
		// The belly, well inside the armpits.
		if math.Abs(p[0]) < 0.1 && p[1] > 1.05 && p[1] < 1.3 {
			torso++
			for k, j := range in.Joints {
				if name := r.Bones[j].Name; in.Weights[k] > 0 && (strings.Contains(name, "Arm") || strings.Contains(name, "Hand")) {
					t.Errorf("belly vertex %v weighs %.3f on %s", p, in.Weights[k], name)
				}
			}
		}
		// A limb of one side never pulls on the other side's limbs.
		if math.Abs(p[0]) > 0.3 || p[1] < 0.6 {
			for k, j := range in.Joints {
				name := r.Bones[j].Name
				wrong := (p[0] > 0 && strings.HasPrefix(name, "Right")) || (p[0] < 0 && strings.HasPrefix(name, "Left"))
				limit := float32(0)
				if p[1] > crotch-0.05 && strings.HasSuffix(name, "UpperLeg") {
					limit = 0.15
				}
				if in.Weights[k] > limit && wrong {
					t.Errorf("vertex %v weighs %.3f on %s", p, in.Weights[k], name)
				}
			}
		}
	}
	if forearm < 8 || torso < 20 {
		t.Fatalf("sampled %d forearm and %d belly vertices", forearm, torso)
	}
}

// TestHumanoidDeterministic fits the same mesh twice to identical results.
func TestHumanoidDeterministic(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	a, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("two fits of one mesh differ")
	}
}

// TestHumanoidOverrides moves the left elbow, which moves only it, and raises the crotch, which refits the hips above it.
func TestHumanoidOverrides(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	base, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	elbow := [3]float64{0.42, 1.40, 0.02}
	r, err := Humanoid(m, Options{Landmarks: map[string][3]float64{"elbow.L": elbow, "crotch": {0, 0.95, 0}}})
	if err != nil {
		t.Fatal(err)
	}
	lm, was := landmarks(r), landmarks(base)
	if lm["elbow.L"].Pos != elbow || lm["elbow.L"].Source != Override {
		t.Errorf("elbow.L = %+v, want the override", lm["elbow.L"])
	}
	if b := r.Bones[boneIndex(t, "LeftUpperArm")]; b.Tail != elbow {
		t.Errorf("LeftUpperArm ends at %v, want the elbow %v", b.Tail, elbow)
	}
	if b := r.Bones[boneIndex(t, "LeftLowerArm")]; b.Head != elbow {
		t.Errorf("LeftLowerArm starts at %v, want the elbow %v", b.Head, elbow)
	}
	if lm["elbow.R"] != was["elbow.R"] || lm["wrist.L"] != was["wrist.L"] {
		t.Errorf("the elbow override moved other joints: elbow.R %v, wrist.L %v", lm["elbow.R"], lm["wrist.L"])
	}
	if lm["crotch"].Source != Override || lm["hip.L"].Pos[1] < was["hip.L"].Pos[1]+0.05 || lm["hips"].Pos[1] < was["hips"].Pos[1]+0.03 {
		t.Errorf("raising the crotch to 0.95 left hip.L at %.3f (was %.3f) and hips at %.3f (was %.3f)", lm["hip.L"].Pos[1], was["hip.L"].Pos[1], lm["hips"].Pos[1], was["hips"].Pos[1])
	}
}

// box is an axis-aligned box mesh from lo to hi.
func box(lo, hi [3]float64) Mesh {
	var m Mesh
	for c := range 8 {
		p := lo
		if c&1 != 0 {
			p[0] = hi[0]
		}
		if c&2 != 0 {
			p[1] = hi[1]
		}
		if c&4 != 0 {
			p[2] = hi[2]
		}
		m.Positions = append(m.Positions, p)
	}
	for _, f := range [][4]int32{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		m.Triangles = append(m.Triangles, [3]int32{f[0], f[1], f[2]}, [3]int32{f[0], f[2], f[3]})
	}
	return m
}

// TestHumanoidNoLimbs fits a plain column: with no arms it fails naming the landmarks to set, and with them set it fits, estimating the crotch and armpits.
func TestHumanoidNoLimbs(t *testing.T) {
	m := box([3]float64{-0.2, 0, -0.1}, [3]float64{0.2, 1.8, 0.1})
	_, err := Humanoid(m, Options{})
	if err == nil || !strings.Contains(err.Error(), "shoulder.L") || !strings.Contains(err.Error(), "handTip.L") {
		t.Fatalf("err = %v, want one naming the left arm's landmarks", err)
	}
	arms := map[string][3]float64{}
	for s, x := range [2]float64{1, -1} {
		suffix := sideName(s)
		arms["shoulder"+suffix] = [3]float64{0.15 * x, 1.45, 0}
		arms["elbow"+suffix] = [3]float64{0.17 * x, 1.2, 0}
		arms["wrist"+suffix] = [3]float64{0.18 * x, 0.95, 0}
		arms["handTip"+suffix] = [3]float64{0.19 * x, 0.8, 0}
	}
	r, err := Humanoid(m, Options{Landmarks: arms})
	if err != nil {
		t.Fatal(err)
	}
	estimated := map[string]bool{}
	for _, w := range r.Warnings {
		for _, n := range w.Landmarks {
			estimated[n] = w.Kind == Estimated
		}
	}
	for _, n := range []string{"crotch", "armpit.L", "armpit.R"} {
		if !estimated[n] {
			t.Errorf("no estimated warning for %s in %+v", n, r.Warnings)
		}
	}
}

// TestHumanoidOpenAndLoose fits the humanoid with a hole in the top of its head and a hat floating above it: the inside still fills, the landmarks hold, and the hat's vertices, which no bone passes through, go to the head.
func TestHumanoidOpenAndLoose(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	var kept [][3]int32
	for _, tr := range m.Triangles {
		if m.Positions[tr[0]][1] < 1.74 || m.Positions[tr[1]][1] < 1.74 || m.Positions[tr[2]][1] < 1.74 {
			kept = append(kept, tr)
		}
	}
	if len(kept) == len(m.Triangles) {
		t.Fatal("cut no hole")
	}
	m.Triangles = kept
	hat := box([3]float64{-0.1, 1.85, -0.1}, [3]float64{0.1, 1.95, 0.1})
	at := int32(len(m.Positions))
	m.Positions = append(m.Positions, hat.Positions...)
	for _, tr := range hat.Triangles {
		m.Triangles = append(m.Triangles, [3]int32{tr[0] + at, tr[1] + at, tr[2] + at})
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Looking for a body in the hat alone, at as many voxels along its height, took many gigabytes.
	if runtime.ReadMemStats(&after); after.TotalAlloc-before.TotalAlloc > 2<<30 {
		t.Errorf("the fit allocated %d MB", (after.TotalAlloc-before.TotalAlloc)>>20)
	}
	if !r.Open || r.FallbackVertices != 0 {
		t.Errorf("open = %v, fallback = %d; want an open surface and the hat's vertices taken from the head", r.Open, r.FallbackVertices)
	}
	lm := landmarks(r)
	if y := lm["crotch"].Pos[1]; y < 0.82 || y > 0.92 {
		t.Errorf("crotch at y = %.3f, want 0.82 to 0.92", y)
	}
	head := boneIndex(t, "Head")
	for v := int(at); v < len(m.Positions); v++ {
		if w := weightOn(r.Influences[v], head); w < 0.9 {
			t.Errorf("hat vertex %v weighs %.3f on Head", m.Positions[v], w)
		}
	}
}

func TestHumanoidErrors(t *testing.T) {
	m := loadOBJ(t, humanOBJ)
	for _, tt := range []struct {
		name string
		m    Mesh
		o    Options
		want string
	}{
		{"empty", Mesh{}, Options{}, "no triangles"},
		{"landmark", m, Options{Landmarks: map[string][3]float64{"elbow": {}}}, `unknown humanoid landmark "elbow"`},
		{"resolution", m, Options{Resolution: 20}, "resolution 20"},
		{"index", Mesh{Positions: [][3]float64{{}}, Triangles: [][3]int32{{0, 0, 1}}}, Options{}, "names vertex 1"},
	} {
		if _, err := Humanoid(tt.m, tt.o); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: err = %v, want %q", tt.name, err, tt.want)
		}
	}
}

// TestEDT checks the distance transform against brute force on a small blob.
func TestEDT(t *testing.T) {
	g := &grid{nx: 9, ny: 7, nz: 8, h: 1}
	set := make([]bool, g.nx*g.ny*g.nz)
	for v := range set {
		i, j, k := g.coords(v)
		set[v] = i > 0 && j > 0 && k > 0 && i < g.nx-1 && j < g.ny-1 && k < g.nz-1 && (i+2*j+3*k)%7 != 0
	}
	d := g.distanceTransform(set)
	for v, on := range set {
		want := 0.0
		if on {
			want = math.Inf(1)
			for u, o := range set {
				if !o {
					want = math.Min(want, length(sub(g.center(v), g.center(u))))
				}
			}
		}
		if math.Abs(d[v]-want) > 1e-9 {
			i, j, k := g.coords(v)
			t.Fatalf("voxel (%d,%d,%d): %v, want %v", i, j, k, d[v], want)
		}
	}
}

// TestHumanoidIPose fits a humanoid whose arms hang at its sides, joined to the torso down to the armpit: the shoulder is found above the armpit, at the top of the arm, and the elbow and wrist on the hanging arm, every landmark detected.
func TestHumanoidIPose(t *testing.T) {
	r, err := Humanoid(loadOBJ(t, "testdata/ipose.obj"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 0 {
		t.Errorf("warnings on a clean I-pose: %+v", r.Warnings)
	}
	lm := landmarks(r)
	for _, l := range r.Landmarks {
		if l.Source != Detected {
			t.Errorf("%s is %s, want detected", l.Name, l.Source)
		}
	}
	// From testdata/ipose.sculpt.yaml: the upper arm runs from (0.15, 1.46) to the elbow at (0.24, 1.18), the forearm to the wrist at (0.27, 0.93).
	for _, w := range []struct {
		name string
		want [3]float64
		tol  float64
	}{
		{"shoulder.L", [3]float64{0.17, 1.44, 0}, 0.05},
		{"elbow.L", [3]float64{0.24, 1.18, 0}, 0.05},
		{"wrist.L", [3]float64{0.27, 0.93, 0.02}, 0.05},
		{"handTip.L", [3]float64{0.28, 0.77, 0.02}, 0.03},
		{"knee.L", [3]float64{0.10, 0.52, 0}, 0.04},
	} {
		if d := length(sub(lm[w.name].Pos, w.want)); d > w.tol {
			t.Errorf("%s at %.3f, want within %g of %v (off by %.3f)", w.name, lm[w.name].Pos, w.tol, w.want, d)
		}
		mirror := lm[strings.TrimSuffix(w.name, ".L")+".R"].Pos
		mirror[0] = -mirror[0]
		if d := length(sub(lm[w.name].Pos, mirror)); d > 3*r.VoxelSize {
			t.Errorf("%s and its mirror are %.3f apart", w.name, d)
		}
	}
	// The hanging forearm, beside the waist, belongs to the arm, not the torso or the leg.
	m := loadOBJ(t, "testdata/ipose.obj")
	upper, lower, hand := boneIndex(t, "LeftUpperArm"), boneIndex(t, "LeftLowerArm"), boneIndex(t, "LeftHand")
	n := 0
	for v, p := range m.Positions {
		if p[0] > 0.22 && p[1] > 0.97 && p[1] < 1.06 {
			n++
			if w := weightOn(r.Influences[v], lower); w < 0.8 || w+weightOn(r.Influences[v], upper)+weightOn(r.Influences[v], hand) < 0.95 {
				t.Errorf("forearm vertex %v weighs %.3f on LeftLowerArm (%+v)", p, w, r.Influences[v])
			}
		}
	}
	if n < 5 {
		t.Fatalf("sampled %d forearm vertices", n)
	}
}

// dogOBJ is a 0.75 m quadruped facing +Z, sculpted from testdata/dog.sculpt.yaml.
const dogOBJ = "testdata/dog.obj"

func quadBoneIndex(t *testing.T, name string) uint16 {
	t.Helper()
	for i, b := range QuadrupedBones {
		if b.Name == name {
			return uint16(i)
		}
	}
	t.Fatalf("no bone %s", name)
	return 0
}

// TestQuadrupedLandmarks fits the dog and checks its landmarks against the sculpt it was made from, that every one is detected, that the left and right legs mirror each other, and that the bones run between them.
func TestQuadrupedLandmarks(t *testing.T) {
	r, err := Quadruped(loadOBJ(t, dogOBJ), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Warnings) != 0 {
		t.Errorf("warnings on a clean quadruped: %+v", r.Warnings)
	}
	lm := landmarks(r)
	for _, l := range r.Landmarks {
		if l.Source != Detected {
			t.Errorf("%s is %s, want detected", l.Name, l.Source)
		}
	}
	// From testdata/dog.sculpt.yaml.
	for _, w := range []struct {
		name string
		want [3]float64
		tol  float64
	}{
		{"pelvis", [3]float64{0, 0.45, -0.17}, 0.04},
		{"neck", [3]float64{0, 0.52, 0.24}, 0.05},
		{"head", [3]float64{0, 0.70, 0.42}, 0.06},
		{"nose", [3]float64{0, 0.69, 0.65}, 0.02},
		{"tailTip", [3]float64{0, 0.60, -0.57}, 0.03},
		{"elbow.L", [3]float64{0.085, 0.22, 0.24}, 0.03},
		{"wrist.L", [3]float64{0.085, 0.08, 0.23}, 0.04},
		{"frontToe.L", [3]float64{0.085, 0.025, 0.31}, 0.03},
		{"hip.L", [3]float64{0.09, 0.42, -0.20}, 0.05},
		{"knee.L", [3]float64{0.095, 0.26, -0.14}, 0.03},
		{"hock.L", [3]float64{0.095, 0.12, -0.24}, 0.03},
		{"hindToe.L", [3]float64{0.095, 0.025, -0.135}, 0.03},
	} {
		if d := length(sub(lm[w.name].Pos, w.want)); d > w.tol {
			t.Errorf("%s at %.3f, want within %g of %v (off by %.3f)", w.name, lm[w.name].Pos, w.tol, w.want, d)
		}
	}
	for _, l := range r.Landmarks {
		if !strings.HasSuffix(l.Name, ".L") {
			continue
		}
		mirror := lm[strings.TrimSuffix(l.Name, ".L")+".R"].Pos
		mirror[0] = -mirror[0]
		if d := length(sub(l.Pos, mirror)); d > 3*r.VoxelSize {
			t.Errorf("%s at %.3f and its mirror at %.3f are %.3f apart", l.Name, l.Pos, mirror, d)
		}
	}
	if len(r.Bones) != len(QuadrupedBones) || r.Bones[0].Parent != -1 {
		t.Fatalf("bones = %+v", r.Bones)
	}
	for i, b := range r.Bones {
		if b.Name != QuadrupedBones[i].Name || b.Head != lm[QuadrupedBones[i].Head].Pos || b.Tail != lm[QuadrupedBones[i].Tail].Pos {
			t.Errorf("bone %d = %+v, want %s from %s to %s", i, b, QuadrupedBones[i].Name, QuadrupedBones[i].Head, QuadrupedBones[i].Tail)
		}
	}
}

// TestQuadrupedWeights checks the dog's weights: normalised, the middle of each shin on that leg's lower leg bone, the tail's end on the last tail bone, and no leg's vertex on another leg's bones.
func TestQuadrupedWeights(t *testing.T) {
	m := loadOBJ(t, dogOBJ)
	r, err := Quadruped(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Influences) != len(m.Positions) || r.FallbackVertices != 0 {
		t.Fatalf("%d influences for %d vertices, %d fallback", len(r.Influences), len(m.Positions), r.FallbackVertices)
	}
	foreL, hindL, tail3 := quadBoneIndex(t, "FrontLeftLowerLeg"), quadBoneIndex(t, "HindLeftLowerLeg"), quadBoneIndex(t, "Tail3")
	var fore, hind, tail int
	for v, in := range r.Influences {
		var sum float64
		for _, w := range in.Weights {
			sum += float64(w)
		}
		if math.Abs(sum-1) > 1e-6 {
			t.Fatalf("vertex %d: weights sum to %v", v, sum)
		}
		p := m.Positions[v]
		switch {
		case p[0] > 0 && p[1] > 0.15 && p[1] < 0.19 && p[2] > 0.15:
			fore++
			// The knee folds by 100 degrees a few edges above, so its bend spreads this far down.
			if w := weightOn(in, foreL); w < 0.5 {
				t.Errorf("front shin vertex %v weighs %.3f on FrontLeftLowerLeg (%+v)", p, w, in)
			}
		case p[0] > 0 && p[1] > 0.17 && p[1] < 0.21 && p[2] < -0.15 && p[2] > -0.24:
			hind++
			// The hock bends over a stretch of skin that reaches these vertices.
			if w := weightOn(in, hindL); w < 0.8 {
				t.Errorf("hind shin vertex %v weighs %.3f on HindLeftLowerLeg (%+v)", p, w, in)
			}
		case p[2] < -0.5:
			tail++
			if w := weightOn(in, tail3); w < 0.9 {
				t.Errorf("tail vertex %v weighs %.3f on Tail3 (%+v)", p, w, in)
			}
		}
		// Below the belly a leg does not pull on another leg.
		if p[1] < 0.3 {
			for k, j := range in.Joints {
				name := r.Bones[j].Name
				front, left := p[2] > 0, p[0] > 0
				wrong := strings.HasPrefix(name, "Front") && !front || strings.HasPrefix(name, "Hind") && front ||
					strings.Contains(name, "Left") && !left || strings.Contains(name, "Right") && left
				if in.Weights[k] > 0.02 && wrong {
					t.Errorf("vertex %v weighs %.3f on %s", p, in.Weights[k], name)
				}
			}
		}
	}
	if fore < 4 || hind < 4 || tail < 4 {
		t.Fatalf("sampled %d front shin, %d hind shin and %d tail vertices", fore, hind, tail)
	}
}

// TestQuadrupedFlank holds the skin between a thigh and the belly to a band it bends over without an edge: where the two share it, the thigh's share changes by less than a fifth within a hundredth of the height.
func TestQuadrupedFlank(t *testing.T) {
	m := loadOBJ(t, dogOBJ)
	r, err := Quadruped(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	thigh := boneNamed(t, r, "HindLeftUpperLeg")
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, p := range m.Positions {
		lo, hi = math.Min(lo, p[1]), math.Max(hi, p[1])
	}
	steepest := 0.0
	for _, tri := range m.Triangles {
		for k := range 3 {
			a, b := tri[k], tri[(k+1)%3]
			d := length(sub(m.Positions[a], m.Positions[b])) / (hi - lo)
			if step := math.Abs(float64(weightOn(r.Influences[a], thigh)-weightOn(r.Influences[b], thigh))) / math.Max(d, .01); step > steepest {
				steepest = step
			}
		}
	}
	t.Logf("the thigh's share changes by up to %.1f over the height", steepest)
	if steepest > 18 {
		t.Errorf("the thigh's share changes by %.1f over the height, want at most 18", steepest)
	}
}

// TestQuadrupedTrunk leaves the skin along the middle of a quadruped's breast and groin, which lies between two legs that step against each other, to its spine: the bones of the legs hold less than half of it, where each took a half before.
func TestQuadrupedTrunk(t *testing.T) {
	m := loadOBJ(t, dogOBJ)
	r, err := Quadruped(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	most, n := 0.0, 0
	for _, tri := range m.Triangles {
		for k := range 3 {
			a, b := tri[k], tri[(k+1)%3]
			if m.Positions[a][0]*m.Positions[b][0] > 0 {
				continue
			}
			n++
			legs := 0.0
			for i, j := range r.Influences[a].Joints {
				if name := r.Bones[j].Name; strings.HasPrefix(name, "Front") || strings.HasPrefix(name, "Hind") {
					legs += float64(r.Influences[a].Weights[i])
				}
			}
			most = math.Max(most, legs)
		}
	}
	t.Logf("the legs hold up to %.2f of the skin at %d edges over the middle", most, n)
	if n == 0 || most > .45 {
		t.Errorf("the legs hold %.2f of the skin at one of %d edges over the middle, want less than half", most, n)
	}
}

// TestQuadrupedErrors fits the quadruped template to the humanoid, which stands on two feet, and fails naming the landmarks of a leg it cannot find; an unknown template or landmark fails too.
func TestQuadrupedErrors(t *testing.T) {
	_, err := Quadruped(loadOBJ(t, humanOBJ), Options{})
	if err == nil || !strings.Contains(err.Error(), "leg standing on the ground; set the landmarks") {
		t.Fatalf("err = %v, want one naming a leg's landmarks", err)
	}
	if _, err := Fit("biped", Mesh{}, Options{}); err == nil || !strings.Contains(err.Error(), `unknown template "biped"`) {
		t.Errorf("err = %v, want unknown template", err)
	}
	if _, err := Quadruped(loadOBJ(t, dogOBJ), Options{Landmarks: map[string][3]float64{"crotch": {}}}); err == nil || !strings.Contains(err.Error(), `unknown quadruped landmark "crotch"`) {
		t.Errorf("err = %v, want unknown quadruped landmark", err)
	}
}

// TestQuadrupedPairWarning warns when one hip was fitted higher or nearer the spine than the other, and not when they mirror to a voxel or were placed by hand.
func TestQuadrupedPairWarning(t *testing.T) {
	check := func(l, r [3]float64, over map[string][3]float64) []Warning {
		q := &quadFitter{fitter: &fitter{g: &grid{h: 0.01}, j1: 99, over: over, lm: map[string]Landmark{}}, found: [4]bool{true, true, true, true}}
		q.set("shoulder.L", [3]float64{0.2, 0.6, 0.3}, Detected)
		q.set("shoulder.R", [3]float64{-0.2, 0.6, 0.3}, Detected)
		q.set("hip.L", l, Detected)
		q.set("hip.R", r, Detected)
		q.checkPairs()
		return q.warnings
	}
	if w := check([3]float64{0.2, 0.66, -0.3}, [3]float64{-0.21, 0.67, -0.3}, nil); len(w) != 0 {
		t.Errorf("mirrored hips: %+v", w)
	}
	off := [3]float64{0.09, 0.67, -0.34}
	if w := check(off, [3]float64{-0.22, 0.67, -0.32}, nil); len(w) != 1 || w[0].Kind != Estimated || !slices.Equal(w[0].Landmarks, []string{"hip.L", "hip.R"}) {
		t.Errorf("one hip 13 cm nearer the spine: %+v, want one warning naming the hips", w)
	}
	if w := check(off, [3]float64{-0.22, 0.67, -0.32}, map[string][3]float64{"hip.L": off}); len(w) != 0 {
		t.Errorf("a hip placed by hand: %+v", w)
	}
}

// TestQuadrupedTailAgainstLeg hangs a bushy tail, thicker than the hock, against the dog's left hind leg: the leg is still followed past it up to the belly, so its hip stays where the dog's is.
func TestQuadrupedTailAgainstLeg(t *testing.T) {
	var c creature
	c.add(loadOBJ(t, dogOBJ))
	c.add(sweep([][3]float64{{0, 0.44, -0.33}, {0.07, 0.10, -0.33}}, func(s float64) float64 { return 0.02 + 0.03*s }))
	r, err := Quadruped(c.m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if hip, want := landmarks(r)["hip.L"].Pos, [3]float64{0.09, 0.42, -0.20}; length(sub(hip, want)) > 0.05 {
		t.Errorf("hip.L at %.3f, want within 5 cm of %v", hip, want)
	}
}
