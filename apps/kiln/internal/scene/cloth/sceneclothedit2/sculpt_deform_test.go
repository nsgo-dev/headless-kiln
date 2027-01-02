package sceneclothedit2

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

func buildDeformTestSculpt(t *testing.T, yamlSrc string) (*SculptField, [3]float64, [3]float64) {
	t.Helper()
	doc, ds := sceneparams.ParseSculpt("deform.sculpt.yaml", []byte(yamlSrc))
	if len(ds) > 0 {
		t.Fatalf("ParseSculpt failed: %v", ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatalf("CompileSculpt failed: %v", err)
	}
	mesh, bounds, err := f.Polygonize()
	if err != nil {
		t.Fatalf("Polygonize failed: %v", err)
	}
	if len(mesh.Positions) == 0 || len(mesh.Indices) == 0 {
		t.Fatalf("Polygonize returned empty mesh")
	}
	return f, [3]float64{float64(bounds.Min.X), float64(bounds.Min.Y), float64(bounds.Min.Z)},
		[3]float64{float64(bounds.Max.X), float64(bounds.Max.Y), float64(bounds.Max.Z)}
}

func TestSculptDeformTwist(t *testing.T) {
	src := `version: 1
resolution: 32
deform:
  - {type: twist, axis: y, angleDeg: 180}
primitives:
  - {shape: box, pos: [0, 0, 0], size: [0.5, 1.4, 0.2], round: 0.03}
`
	f, lo, hi := buildDeformTestSculpt(t, src)
	// Twisting a 0.5x0.2 rectangular bar by 180 deg expands its Z extent beyond 0.22.
	if hi[2]-lo[2] < 0.35 {
		t.Errorf("expected twisted bar Z span >= 0.35, got %.4f", hi[2]-lo[2])
	}
	// Verify SDF gradient magnitude stays <= 1.05 near the surface (Lipschitz-safe).
	const eps = 1e-4
	d0 := f.SDF(0.15, 0.2, 0.05)
	gx := (f.SDF(0.15+eps, 0.2, 0.05) - d0) / eps
	gy := (f.SDF(0.15, 0.2+eps, 0.05) - d0) / eps
	gz := (f.SDF(0.15, 0.2, 0.05+eps) - d0) / eps
	if g := math.Sqrt(gx*gx + gy*gy + gz*gz); g > 1.05 {
		t.Errorf("expected Lipschitz-safe |grad SDF| <= 1.05, got %.4f", g)
	}
}

func TestSculptDeformBend(t *testing.T) {
	src := `version: 1
resolution: 32
deform:
  - {type: bend, axis: y, dir: x, angleDeg: 120}
primitives:
  - {shape: box, pos: [0, 0, 0], size: [0.24, 1.6, 0.24], round: 0.03}
`
	f, lo, hi := buildDeformTestSculpt(t, src)
	// Bending toward +X shifts Max.X well past the undeformed half-width 0.15.
	if hi[0] < 0.35 {
		t.Errorf("expected bent bar Max.X >= 0.35, got %.4f (bounds X=[%.4f, %.4f])", hi[0], lo[0], hi[0])
	}
	// A 120-degree bend shortens the overall Y span well below the undeformed 1.66 height.
	if hi[1]-lo[1] >= 1.60 {
		t.Errorf("expected bent bar height to shorten below 1.60, got %.4f", hi[1]-lo[1])
	}
	// Top end of the undeformed bar at (0, 0.75, 0) has curved away toward +X.
	if d := f.SDF(0, 0.75, 0); d <= 0 {
		t.Errorf("expected (0, 0.75, 0) outside bent bar, got d=%.4f", d)
	}
}

func TestSculptDeformTaper(t *testing.T) {
	src := `version: 1
resolution: 36
deform:
  - {type: taper, axis: y, factor: 0.4}
primitives:
  - {shape: box, pos: [0, 0, 0], size: [0.6, 1.2, 0.6], round: 0.04}
`
	f, _, _ := buildDeformTestSculpt(t, src)
	// Near bottom (y = -0.5), x = 0.25 should still be inside (d < 0).
	if d := f.SDF(0.25, -0.5, 0); d >= 0 {
		t.Errorf("expected bottom (0.25, -0.5, 0) inside tapered box, got d=%.4f", d)
	}
	// Near top (y = +0.5), half-width narrows to ~0.3 * 0.45 = 0.135, so x = 0.25 must be outside (d > 0).
	if d := f.SDF(0.25, 0.5, 0); d <= 0 {
		t.Errorf("expected top (0.25, 0.5, 0) outside tapered box, got d=%.4f", d)
	}
}

func TestSculptDeformWave(t *testing.T) {
	src := `version: 1
resolution: 36
deform:
  - {type: wave, axis: y, dir: x, amplitude: 0.12, frequency: 1.25}
primitives:
  - {shape: capsule, a: [0, -0.6, 0], b: [0, 0.6, 0], radius: 0.12}
`
	_, lo, hi := buildDeformTestSculpt(t, src)
	// Undeformed capsule has X in [-0.12, 0.12]; wave amplitude 0.12 extends X span to ~0.48.
	if hi[0]-lo[0] < 0.36 {
		t.Errorf("expected wavy capsule X span >= 0.36, got %.4f", hi[0]-lo[0])
	}
}

func TestSculptDeformGroup(t *testing.T) {
	src := `version: 1
resolution: 32
groups:
  - name: spire
    op: union
    k: 0.04
    deform:
      - {type: taper, axis: y, factor: 0.4}
      - {type: bend, axis: y, dir: x, angleDeg: 45}
primitives:
  - {name: base, shape: box, pos: [0, -0.4, 0], size: [0.6, 0.3, 0.6], round: 0.03}
  - {name: horn, group: spire, shape: capsule, a: [0, -0.25, 0], b: [0, 0.75, 0], radius: 0.15}
`
	f, _, hi := buildDeformTestSculpt(t, src)
	// Base at y = -0.4 stays centered at X = 0.
	if d := f.SDF(-0.2, -0.4, 0); d >= 0 {
		t.Errorf("expected undeformed base (-0.2, -0.4, 0) inside, got d=%.4f", d)
	}
	// Group spire bends toward +X.
	if hi[0] < 0.25 {
		t.Errorf("expected bent spire group to extend +X, got Max.X=%.4f", hi[0])
	}
}

// A billow hangs the skin between two ribs and leaves it on them, in the frame of its group.
func TestSculptDeformBillow(t *testing.T) {
	src := `version: 1
resolution: 96
frames:
  - {name: fan, pos: [0, 1, 0], rot: [1.5707963, 0, 0]}
groups:
  - {name: skin, frame: fan, deform: [{type: billow, pos: [0, 0, 0], ribs: [[[1, 0]], [[0.3, 0.2], [0.7, 0.7]], [[0, 1]]], amplitude: 0.12}]}
primitives:
  - {name: sheet, group: skin, shape: box, pos: [0.5, 0.4, 0], size: [1, 1.2, 0.04]}
`
	f, lo, hi := buildDeformTestSculpt(t, src)
	// The frame's y runs along the sculpt's z and its z down, so the skin sags below y = 1.
	for _, c := range []struct {
		name string
		u, v float64
		sag  float64
	}{
		{"where the ribs meet", 0.02, 0.01, 0},
		{"on the first rib", 0.8, 0.001, 0},
		{"on the middle rib", 0.7, 0.7, 0},
		{"where the middle rib bends", 0.3, 0.2, 0},
		{"between two ribs, near the edge", 0.91, 0.38, 0.118},
		{"between the other two ribs", 0.38, 0.91, 0.118},
	} {
		best, at := math.Inf(1), 0.0
		for y := 0.8; y < 1.2; y += 0.001 {
			if d := f.SDF(c.u, y, c.v); d < best {
				best, at = d, y
			}
		}
		if best > 0 || math.Abs(1-at-c.sag) > 0.012 {
			t.Errorf("%s: the sheet's middle lies %.3f below the ribs (distance %.3f), want %.3f", c.name, 1-at, best, c.sag)
		}
	}
	if lo[1] > 1-0.12 || hi[1] > 1.03 {
		t.Errorf("the sheet spans y %.3f to %.3f, want it to hang 0.12 below and nothing above", lo[1], hi[1])
	}
	deform := f.Groups[0].Deform
	for _, p := range [][3]float64{{0.9, 1, 0.3}, {0.2, 1.01, 0.8}, {-0.3, 1, 0.1}, {1.4, 0.99, 0.5}} {
		q := deform.Fwd(p)
		x, y, z := deform.Inv(q[0], q[1], q[2])
		if math.Hypot(x-p[0], math.Hypot(y-p[1], z-p[2])) > 1e-9 {
			t.Errorf("the inverse takes %v to %v, want %v", q, [3]float64{x, y, z}, p)
		}
	}
}

// A billow on a mirrored sculpt hangs on both sides alike.
func TestSculptDeformBillowMirrored(t *testing.T) {
	src := `version: 1
mirror: x
resolution: 96
frames:
  - {name: wing, pos: [0.2, 0, 0], rot: [0, 0.4, 0]}
groups:
  - {name: skin, frame: wing, deform: [{type: billow, pos: [0, 0, 0], ribs: [[[1, 0]], [[0, 1]]], amplitude: 0.15}]}
primitives:
  - {name: sheet, group: skin, shape: box, pos: [0.5, 0.5, 0], size: [1, 1, 0.04]}
`
	f, lo, hi := buildDeformTestSculpt(t, src)
	if math.Abs(lo[0]+hi[0]) > 0.01 {
		t.Errorf("the sculpt spans x %.3f to %.3f, want both sides alike", lo[0], hi[0])
	}
	for z := -0.6; z < 0.4; z += 0.01 {
		for _, x := range []float64{0.5, 0.8} {
			if a, b := f.SDF(x, 0.6, z), f.SDF(-x, 0.6, z); math.Abs(a-b) > 1e-6 {
				t.Fatalf("at x %.1f, z %.2f the distance is %.4f on one side and %.4f on the other", x, z, a, b)
			}
		}
	}
}

func TestSculptDeformChained(t *testing.T) {
	src := `version: 1
resolution: 32
deform:
  - {type: taper, axis: y, factor: 0.6}
  - {type: twist, axis: y, angleDeg: 90}
  - {type: wave, axis: y, dir: z, amplitude: 0.06, frequency: 1.0}
primitives:
  - {shape: box, pos: [0, 0, 0], size: [0.4, 1.2, 0.25], round: 0.04}
`
	buildDeformTestSculpt(t, src)
}

func TestSculptDeformValidation(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"unknownType", "version: 1\ndeform:\n  - {type: squash, axis: y}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
		{"bothAngles", "version: 1\ndeform:\n  - {type: twist, angle: 1, angleDeg: 90}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
		{"negativeTaper", "version: 1\ndeform:\n  - {type: taper, factor: -0.5}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
		{"zeroWaveFreq", "version: 1\ndeform:\n  - {type: wave, amplitude: 0.1, frequency: 0}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
		{"sameBendDir", "version: 1\ndeform:\n  - {type: bend, axis: x, dir: x, angleDeg: 45}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
		{"billowWithoutRibs", "version: 1\ndeform:\n  - {type: billow, amplitude: 0.1}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
		{"billowRibsBothWays", "version: 1\ndeform:\n  - {type: billow, amplitude: 0.1, ribs: [[[1, 0]], [[0, 1]], [[1, 0.5]]]}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
		{"ribsOnWave", "version: 1\ndeform:\n  - {type: wave, amplitude: 0.1, frequency: 1, ribs: [[[1, 0]], [[0, 1]]]}\nprimitives:\n  - {shape: sphere, radius: 0.5}\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, ds := sceneparams.ParseSculpt("bad.sculpt.yaml", []byte(tc.src))
			if len(ds) > 0 {
				return
			}
			if _, err := CompileSculpt(doc, 0); err == nil {
				t.Errorf("expected CompileSculpt error for %s", tc.name)
			}
		})
	}
}
