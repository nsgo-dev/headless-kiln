package autorig

import (
	"bufio"
	"math"
	"os"
	"reflect"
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

// TestHumanoidWeights checks the weights of the T-pose humanoid: at most four normalised influences per vertex, the forearm's vertices on the forearm bone alone, the torso's on no arm, and no vertex on a limb of the other side.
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
				if in.Weights[k] > 0 && wrong {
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
	r, err := Humanoid(m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Open || r.FallbackVertices != len(hat.Positions) {
		t.Errorf("open = %v, fallback = %d; want an open surface and the hat's %d vertices", r.Open, r.FallbackVertices, len(hat.Positions))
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
		{"landmark", m, Options{Landmarks: map[string][3]float64{"elbow": {}}}, `unknown landmark "elbow"`},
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
