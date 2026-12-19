package scenecamsolve

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

// lookAt is a camera at pos looking at target with +Y up.
func lookAt(pos, target vec3, f float64, pp vec2) Camera {
	fwd := unit(sub(target, pos))
	right := unit(cross(fwd, vec3{0, 1, 0}))
	return Camera{Focal: f, Principal: pp, Right: right, Up: cross(right, fwd), Forward: fwd, Position: pos}
}

// box is the corners of the box [0, 1] x [0, 0.8] x [0, 0.6], which has a corner at the origin and its edges on the axes.
var boxSize = vec3{1, 0.8, 0.6}

// boxEdges is, for each axis, the box's four edges along it, from their negative end to their positive one.
func boxEdges() [3][][2]vec3 {
	var out [3][][2]vec3
	for a := range 3 {
		b, c := (a+1)%3, (a+2)%3
		for _, i := range [4][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
			var p vec3
			p[b], p[c] = i[0]*boxSize[b], i[1]*boxSize[c]
			q := p
			q[a] = boxSize[a]
			out[a] = append(out[a], [2]vec3{p, q})
		}
	}
	return out
}

// jitter moves a pixel by up to amp pixels on each axis.
func jitter(r *rand.Rand, p vec2, amp float64) vec2 {
	if r == nil {
		return p
	}
	return vec2{p[0] + (2*r.Float64()-1)*amp, p[1] + (2*r.Float64()-1)*amp}
}

func vanishingInput(cam Camera, w, h int, axes []int, r *rand.Rand) VanishingInput {
	in := VanishingInput{Width: w, Height: h}
	edges := boxEdges()
	for _, a := range axes {
		for _, e := range edges[a] {
			p, _ := cam.Project(e[0])
			q, _ := cam.Project(e[1])
			p, q = jitter(r, p, 1), jitter(r, q, 1)
			in.Lines[a] = append(in.Lines[a], Segment{p[0], p[1], q[0], q[1]})
		}
	}
	o, _ := cam.Project(vec3{})
	o = jitter(r, o, 1)
	x, _ := cam.Project(vec3{boxSize[0], 0, 0})
	x = jitter(r, x, 1)
	in.Origin = &o
	in.Scale = &ScaleRef{Axis: 0, From: o, To: x, Length: boxSize[0]}
	return in
}

// checkCamera holds got to want within the given relative focal error, rotation in degrees and position error relative to the camera's distance from the origin.
func checkCamera(t *testing.T, got, want Camera, focalTol, rotTol, posTol float64) {
	t.Helper()
	if e := math.Abs(got.Focal-want.Focal) / want.Focal; e > focalTol {
		t.Errorf("focal %.3f, want %.3f (%.3f%% off)", got.Focal, want.Focal, e*100)
	}
	if a := RotationAngle(got, want); a > rotTol {
		t.Errorf("rotation %.4f° off", a)
	}
	if e := norm(sub(got.Position, want.Position)) / norm(want.Position); e > posTol {
		t.Errorf("position %v, want %v (%.3f%% of the distance off)", got.Position, want.Position, e*100)
	}
}

// noiseErrors sums trials' errors to hold their mean.
type noiseErrors struct {
	n                  int
	focal, rot, posErr float64
}

func (e *noiseErrors) add(got, want Camera) {
	e.n++
	e.focal += math.Abs(got.Focal-want.Focal) / want.Focal
	e.rot += RotationAngle(got, want)
	e.posErr += norm(sub(got.Position, want.Position)) / norm(want.Position)
}

// check holds the mean errors to 1% of the focal length, 0.5 degrees and 1% of the distance.
func (e *noiseErrors) check(t *testing.T) {
	t.Helper()
	n := float64(e.n)
	if e.focal/n > 0.01 || e.rot/n > 0.5 || e.posErr/n > 0.01 {
		t.Errorf("mean errors over %d trials: focal %.3f%%, rotation %.3f°, position %.3f%%", e.n, e.focal/n*100, e.rot/n, e.posErr/n*100)
	}
}

func TestSolveVanishingTwoAxes(t *testing.T) {
	const w, h = 960, 720
	want := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 600, vec2{w / 2, h / 2})
	for _, axes := range [][]int{{0, 2}, {0, 1}, {1, 2}} {
		sol, err := SolveVanishing(vanishingInput(want, w, h, axes, nil))
		if err != nil {
			t.Fatalf("axes %v: %v", axes, err)
		}
		checkCamera(t, sol.Camera, want, 1e-6, 1e-4, 1e-6)
		if !sol.Scaled || sol.PrincipalSolved || sol.Max > 1e-6 {
			t.Errorf("axes %v: scaled %v, principal solved %v, max residual %v", axes, sol.Scaled, sol.PrincipalSolved, sol.Max)
		}
	}
}

func TestSolveVanishingThreeAxesSolvesPrincipalPoint(t *testing.T) {
	const w, h = 960, 720
	want := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 600, vec2{503, 341})
	sol, err := SolveVanishing(vanishingInput(want, w, h, []int{0, 1, 2}, nil))
	if err != nil {
		t.Fatal(err)
	}
	checkCamera(t, sol.Camera, want, 1e-6, 1e-4, 1e-6)
	if !sol.PrincipalSolved || math.Hypot(sol.Camera.Principal[0]-503, sol.Camera.Principal[1]-341) > 1e-6 {
		t.Errorf("principal point %v, solved %v", sol.Camera.Principal, sol.PrincipalSolved)
	}
}

func TestSolveVanishingWithoutScalePlacesOriginAtTenUnits(t *testing.T) {
	const w, h = 960, 720
	want := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 600, vec2{w / 2, h / 2})
	in := vanishingInput(want, w, h, []int{0, 2}, nil)
	in.Scale = nil
	sol, err := SolveVanishing(in)
	if err != nil {
		t.Fatal(err)
	}
	if sol.Scaled || math.Abs(norm(sol.Camera.Position)-UnscaledDistance) > 1e-9 {
		t.Errorf("scaled %v, distance %v", sol.Scaled, norm(sol.Camera.Position))
	}
	// The direction to the camera is still right.
	if d := dot(unit(sol.Camera.Position), unit(want.Position)); d < 1-1e-9 {
		t.Errorf("direction off by %v", math.Acos(d))
	}
}

func TestSolveVanishingNoise(t *testing.T) {
	const w, h = 1920, 1440
	want := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 1200, vec2{w / 2, h / 2})
	r := rand.New(rand.NewPCG(1, 2))
	var errs noiseErrors
	for trial := range 20 {
		sol, err := SolveVanishing(vanishingInput(want, w, h, []int{0, 2}, r))
		if err != nil {
			t.Fatalf("trial %d: %v", trial, err)
		}
		checkCamera(t, sol.Camera, want, 0.03, 1, 0.03)
		errs.add(sol.Camera, want)
		if sol.RMS > 2 {
			t.Errorf("trial %d: rms %v", trial, sol.RMS)
		}
	}
	errs.check(t)
}

func TestSolveVanishingDegenerate(t *testing.T) {
	const w, h = 640, 480
	for _, c := range []struct {
		name string
		in   VanishingInput
		want string
	}{
		{"parallel", VanishingInput{Width: w, Height: h, Lines: [3][]Segment{
			{{100, 100, 500, 100}, {100, 300, 500, 300}},
			nil,
			{{100, 400, 200, 100}, {300, 400, 260, 100}},
		}}, "parallel"},
		{"one axis", VanishingInput{Width: w, Height: h, Lines: [3][]Segment{{{100, 100, 500, 120}, {100, 300, 500, 280}}}}, "two perpendicular axes"},
		{"one line", VanishingInput{Width: w, Height: h, Lines: [3][]Segment{{{100, 100, 500, 120}}, nil, {{100, 400, 200, 100}, {300, 400, 260, 100}}}}, "at least two"},
		{"same side", VanishingInput{Width: w, Height: h, Lines: [3][]Segment{
			{{100, 100, 500, 140}, {100, 300, 500, 260}},
			nil,
			{{100, 110, 500, 150}, {100, 290, 500, 250}},
		}}, "same side"},
	} {
		if _, err := SolveVanishing(c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error saying %q", c.name, err, c.want)
		}
	}
}

func pointsInput(cam Camera, w, h int, r *rand.Rand, extra bool) PointsInput {
	in := PointsInput{Width: w, Height: h}
	put := func(p vec3) {
		q, _ := cam.Project(p)
		in.Pixels = append(in.Pixels, jitter(r, q, 1))
		in.Points = append(in.Points, p)
	}
	for i := range 8 {
		put(vec3{float64(i&1) * boxSize[0], float64(i>>1&1) * boxSize[1], float64(i>>2&1) * boxSize[2]})
	}
	if extra {
		for _, e := range boxEdges() {
			for _, s := range e {
				put(scale(add3(s[0], s[1]), 0.5))
			}
		}
	}
	return in
}

func add3(a, b vec3) vec3 { return add(a, b) }

func TestSolvePoints(t *testing.T) {
	const w, h = 960, 720
	want := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 600, vec2{w / 2, h / 2})
	sol, err := SolvePoints(pointsInput(want, w, h, nil, false))
	if err != nil {
		t.Fatal(err)
	}
	checkCamera(t, sol.Camera, want, 1e-6, 1e-4, 1e-6)
	if sol.Method != "points" || sol.Max > 1e-6 || len(sol.Residuals) != 8 {
		t.Errorf("method %s, max %v, %d residuals", sol.Method, sol.Max, len(sol.Residuals))
	}
}

func TestSolvePointsNoise(t *testing.T) {
	const w, h = 960, 720
	want := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 600, vec2{w / 2, h / 2})
	r := rand.New(rand.NewPCG(3, 4))
	var errs noiseErrors
	for trial := range 20 {
		sol, err := SolvePoints(pointsInput(want, w, h, r, true))
		if err != nil {
			t.Fatalf("trial %d: %v", trial, err)
		}
		checkCamera(t, sol.Camera, want, 0.03, 1, 0.03)
		errs.add(sol.Camera, want)
		if sol.RMS > 1.2 {
			t.Errorf("trial %d: rms %v", trial, sol.RMS)
		}
	}
	errs.check(t)
}

func TestSolvePointsDegenerate(t *testing.T) {
	const w, h = 960, 720
	cam := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 600, vec2{w / 2, h / 2})
	flat := PointsInput{Width: w, Height: h}
	for i := range 9 {
		p := vec3{float64(i%3) * 0.5, 0, float64(i/3) * 0.3}
		q, _ := cam.Project(p)
		flat.Pixels, flat.Points = append(flat.Pixels, q), append(flat.Points, p)
	}
	if _, err := SolvePoints(flat); err == nil || !strings.Contains(err.Error(), "one plane") {
		t.Errorf("coplanar: %v", err)
	}
	few := pointsInput(cam, w, h, nil, false)
	few.Pixels, few.Points = few.Pixels[:5], few.Points[:5]
	if _, err := SolvePoints(few); err == nil || !strings.Contains(err.Error(), "at least 6") {
		t.Errorf("five points: %v", err)
	}
}

func TestEulerRoundTrip(t *testing.T) {
	cam := lookAt(vec3{1.7, 1.4, 2.1}, vec3{0.5, 0.35, 0.3}, 600, vec2{480, 360})
	r, u, f := EulerAxes(cam.Euler())
	for i, p := range [][2]vec3{{r, cam.Right}, {u, cam.Up}, {f, cam.Forward}} {
		if norm(sub(p[0], p[1])) > 1e-12 {
			t.Errorf("axis %d: %v, want %v", i, p[0], p[1])
		}
	}
	q := cam.Quat()
	if l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]); math.Abs(l-1) > 1e-12 {
		t.Errorf("quaternion %v not unit", q)
	}
}
