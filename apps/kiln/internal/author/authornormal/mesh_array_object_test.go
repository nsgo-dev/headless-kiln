package authornormal

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

type arrayMat4 [4][4]float64

func (a arrayMat4) Mul(b arrayMat4) arrayMat4 {
	var out arrayMat4
	for i := range 4 {
		for j := range 4 {
			for k := range 4 {
				out[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return out
}

func (a arrayMat4) Apply(p [3]float64) [3]float64 {
	var out [3]float64
	for i := range 3 {
		out[i] = a[i][0]*p[0] + a[i][1]*p[1] + a[i][2]*p[2] + a[i][3]
	}
	return out
}

func arrayAxisRotMat(axis int, deg float64) arrayMat4 {
	c, s := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
	m := arrayMat4{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	i, j := (axis+1)%3, (axis+2)%3
	m[i][i], m[i][j], m[j][i], m[j][j] = c, -s, s, c
	return m
}

// arrayStepMat builds T * Rz * Ry * Rx * S independently of the quaternion code under test.
func arrayStepMat(t, rotDeg [3]float64, s float64) arrayMat4 {
	tm := arrayMat4{{1, 0, 0, t[0]}, {0, 1, 0, t[1]}, {0, 0, 1, t[2]}, {0, 0, 0, 1}}
	sm := arrayMat4{{s, 0, 0, 0}, {0, s, 0, 0}, {0, 0, s, 0}, {0, 0, 0, 1}}
	r := arrayAxisRotMat(2, rotDeg[2]).Mul(arrayAxisRotMat(1, rotDeg[1])).Mul(arrayAxisRotMat(0, rotDeg[0]))
	return tm.Mul(r).Mul(sm)
}

func normalizedArrayOpts(t *testing.T, opts MeshArrayOptions) MeshArrayOptions {
	t.Helper()
	if err := opts.Normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return opts
}

func TestArrayObjectOffsetCopyIsStepPower(t *testing.T) {
	offset := [3]float64{1, 0.25, -0.5}
	rot := [3]float64{10, 30, -5}
	const scale = 0.9
	opts := normalizedArrayOpts(t, MeshArrayOptions{
		Mode: ArrayModeLinear, Count: 10, OffsetMode: ArrayOffsetObject,
		Offset: offset, HasOffset: true, RotStep: rot,
		ScaleStep: [3]float64{scale, scale, scale}, HasScaleStep: true,
	})
	trs := computeArrayTransforms(opts, [3]float64{1, 1, 1})
	if len(trs) != 10 {
		t.Fatalf("got %d copies, want 10", len(trs))
	}
	step := arrayStepMat(offset, rot, scale)
	want := arrayMat4{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	probes := [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0.3, -0.7, 0.2}}
	for k, tr := range trs {
		for _, p := range probes {
			got := tr.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			w := want.Apply(p)
			if math.Abs(float64(got.X)-w[0]) > 1e-4 || math.Abs(float64(got.Y)-w[1]) > 1e-4 || math.Abs(float64(got.Z)-w[2]) > 1e-4 {
				t.Fatalf("copy %d maps %v to %v, want step^%d = %v", k, p, got, k, w)
			}
		}
		want = want.Mul(step)
	}
}

func TestArrayObjectOffsetPureRotationLiesOnCircle(t *testing.T) {
	const thetaDeg = 30.0
	opts := normalizedArrayOpts(t, MeshArrayOptions{
		Mode: ArrayModeLinear, Count: 13, OffsetMode: ArrayOffsetObject,
		Offset: [3]float64{1, 0, 0}, HasOffset: true, RotStep: [3]float64{0, thetaDeg, 0},
	})
	trs := computeArrayTransforms(opts, [3]float64{1, 1, 1})
	// The step x -> R x + t fixes the centre c = (I - R)^-1 t; in the XZ plane R_y(θ) maps (x, z) to (x cosθ + z sinθ, -x sinθ + z cosθ).
	th := thetaDeg * math.Pi / 180
	c, s := math.Cos(th), math.Sin(th)
	a, b, cc, d := 1-c, -s, s, 1-c
	det := a*d - b*cc
	cx, cz := d*1/det, -cc*1/det
	radius := 1 / (2 * math.Sin(th/2))
	for k, tr := range trs {
		if math.Abs(float64(tr.Pos.Y)) > 1e-6 {
			t.Fatalf("copy %d left the XZ plane: %v", k, tr.Pos)
		}
		r := math.Hypot(float64(tr.Pos.X)-cx, float64(tr.Pos.Z)-cz)
		if math.Abs(r-radius) > 1e-4 {
			t.Fatalf("copy %d at %v is %.6f from centre (%.4f, %.4f), want radius %.6f", k, tr.Pos, r, cx, cz, radius)
		}
	}
	first, last := trs[0].Pos, trs[12].Pos
	if math.Abs(float64(first.X-last.X)) > 1e-4 || math.Abs(float64(first.Z-last.Z)) > 1e-4 {
		t.Fatalf("12 steps of 30 degrees should close the circle: first %v, last %v", first, last)
	}
}

func TestArrayJitterDeterministicAndBounded(t *testing.T) {
	base := MeshArrayOptions{
		Mode: ArrayModeLinear, Count: 40, Offset: [3]float64{2, 0, 0}, HasOffset: true,
		RotStep: [3]float64{0, 15, 0}, Jitter: 0.1, RotJitter: [3]float64{10, 20, 30}, ScaleJitter: 0.25, Seed: 7,
	}
	opts := normalizedArrayOpts(t, base)
	got1 := computeArrayTransforms(opts, [3]float64{1, 1, 1})
	got2 := computeArrayTransforms(opts, [3]float64{1, 1, 1})
	plain := computeArrayLayoutTransforms(opts, [3]float64{1, 1, 1})
	other := base
	other.Seed = 8
	got3 := computeArrayTransforms(normalizedArrayOpts(t, other), [3]float64{1, 1, 1})

	differs := false
	for i := range got1 {
		if got1[i] != got2[i] {
			t.Fatalf("copy %d not deterministic: %+v vs %+v", i, got1[i], got2[i])
		}
		if got1[i] != got3[i] {
			differs = true
		}
		dp := got1[i].Pos.Sub(plain[i].Pos)
		for _, v := range []float32{dp.X, dp.Y, dp.Z} {
			if math.Abs(float64(v)) > 0.1+1e-6 {
				t.Fatalf("copy %d position jitter %v exceeds 0.1", i, dp)
			}
		}
		sc := got1[i].Scale
		if sc.X != sc.Y || sc.Y != sc.Z || sc.X < 0.75-1e-6 || sc.X > 1.25+1e-6 {
			t.Fatalf("copy %d scale %v not uniform in [0.75, 1.25]", i, sc)
		}
	}
	if !differs {
		t.Fatal("seed 7 and seed 8 produced identical jitter")
	}

	// With one axis jittered at a time, each copy's extra rotation is about that axis and within its amplitude.
	for axis, amp := range [3]float64{10, 20, 30} {
		o := base
		o.RotJitter = [3]float64{}
		o.RotJitter[axis] = amp
		opts := normalizedArrayOpts(t, o)
		got := computeArrayTransforms(opts, [3]float64{1, 1, 1})
		maxDeg := 0.0
		for i := range got {
			d := plain[i].Rot.Inverse().Mul(got[i].Rot).Norm()
			if d.W < 0 {
				d = math3d.Quat{X: -d.X, Y: -d.Y, Z: -d.Z, W: -d.W}
			}
			v := [3]float64{float64(d.X), float64(d.Y), float64(d.Z)}
			for j := range 3 {
				if j != axis && math.Abs(v[j]) > 1e-5 {
					t.Fatalf("axis %d copy %d: jitter rotation %+v leaves axis %d", axis, i, d, axis)
				}
			}
			ang := 2 * math.Atan2(math.Abs(v[axis]), float64(d.W)) * 180 / math.Pi
			if ang > amp+1e-3 {
				t.Fatalf("axis %d copy %d: jitter %.4f deg exceeds %.1f", axis, i, ang, amp)
			}
			maxDeg = math.Max(maxDeg, ang)
		}
		if maxDeg < amp/2 {
			t.Fatalf("axis %d: largest jitter %.3f deg of 40 copies is implausibly small for amplitude %.1f", axis, maxDeg, amp)
		}
	}
}

func TestArrayDefaultsKeepLayoutTransforms(t *testing.T) {
	align := true
	cases := map[string]MeshArrayOptions{
		"linear": {Mode: ArrayModeLinear, Count: 5, RotStep: [3]float64{0, 20, 0}, ScaleStep: [3]float64{1.1, 0.9, 1}, HasScaleStep: true},
		"radial": {Mode: ArrayModeRadial, Count: 6, Radius: 2, Align: &align},
		"grid":   {Mode: ArrayModeGrid, Grid: [3]int{3, 1, 2}, Jitter: 0.2, Seed: 3},
		"spiral": {Mode: ArrayModeSpiral, Count: 7, Radius: 1},
	}
	for name, o := range cases {
		opts := normalizedArrayOpts(t, o)
		got := computeArrayTransforms(opts, [3]float64{1, 2, 3})
		want := computeArrayLayoutTransforms(opts, [3]float64{1, 2, 3})
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s copy %d: %+v, want unchanged %+v", name, i, got[i], want[i])
			}
		}
	}

	// Rotation jitter draws from its own stream, so grid -jitter positions stay as before.
	grid := cases["grid"]
	grid.RotJitter = [3]float64{0, 45, 0}
	opts := normalizedArrayOpts(t, grid)
	got := computeArrayTransforms(opts, [3]float64{1, 2, 3})
	want := computeArrayLayoutTransforms(opts, [3]float64{1, 2, 3})
	for i := range want {
		if got[i].Pos != want[i].Pos {
			t.Fatalf("grid copy %d moved from %v to %v when rotation jitter was added", i, want[i].Pos, got[i].Pos)
		}
	}
}

func TestArrayObjectOffsetAndJitterValidation(t *testing.T) {
	bad := map[string]MeshArrayOptions{
		"object radial":       {Mode: ArrayModeRadial, OffsetMode: ArrayOffsetObject},
		"object shear":        {Mode: ArrayModeLinear, OffsetMode: ArrayOffsetObject, RotStep: [3]float64{0, 10, 0}, ScaleStep: [3]float64{1, 2, 1}, HasScaleStep: true},
		"unknown offset mode": {Mode: ArrayModeLinear, OffsetMode: "curl"},
		"negative rot jitter": {Mode: ArrayModeLinear, RotJitter: [3]float64{0, -1, 0}},
		"scale jitter 1":      {Mode: ArrayModeLinear, ScaleJitter: 1},
	}
	for name, o := range bad {
		if err := o.Normalize(); err == nil {
			t.Errorf("%s: expected a validation error", name)
		}
	}
	ok := MeshArrayOptions{Mode: ArrayModeLinear, OffsetMode: ArrayOffsetObject, ScaleStep: [3]float64{1, 2, 1}, HasScaleStep: true}
	if err := ok.Normalize(); err != nil {
		t.Errorf("object offset with a non-uniform scale step and no rotation step: %v", err)
	}
}
