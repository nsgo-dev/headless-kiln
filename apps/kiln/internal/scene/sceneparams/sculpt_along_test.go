package sceneparams

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptRepeatAlongLine checks that copies along a straight two-point curve of a primitive written about the origin, not aligned, are the copies of the same offset written as an end value: the spline through two points runs straight at constant speed, so arc-length spacing is even.
func TestSculptRepeatAlongLine(t *testing.T) {
	const base = `version: 1
resolution: 40
smoothness: 0.02
primitives:
  - shape: capsule
    a: [-0.5, 0, 0]
    b: [0.5, 0, 0]
    radius: 0.08
  - shape: ellipsoid
    pos: POS
    radii: [0.05, 0.08, 0.04]
    rot: [0, 0, 0.3]
    repeat: REPEAT
`
	along := strings.Replace(strings.Replace(base, "POS", "[0, 0, 0]", 1), "REPEAT", "{count: 5, along: [[-0.4, 0.1, 0], [0.4, 0.1, 0]], align: none, scale: 0.6}", 1)
	offset := strings.Replace(strings.Replace(base, "POS", "[-0.4, 0.1, 0]", 1), "REPEAT", "{count: 5, offset: [0.8, 0, 0], scale: 0.6}", 1)
	compareSculpts(t, compileSnapSrc(t, along, 0), compileSnapSrc(t, offset, 0))
	// Aligned to the tangent of a straight curve, every copy keeps its turn.
	tangent := strings.Replace(along, "align: none, ", "", 1)
	compareSculpts(t, compileSnapSrc(t, tangent, 0), compileSnapSrc(t, offset, 0))
}

// TestSculptRepeatAlongTubeByName checks that along naming a tube follows its centre line as its frame places it: the same copies as along the tube's points written out in sculpt space.
func TestSculptRepeatAlongTubeByName(t *testing.T) {
	const src = `version: 1
resolution: 48
smoothness: 0.01
frames:
  - {name: body, pos: [0, 0.2, 0], rot: [0, 0.4, 0]}
primitives:
  - shape: tube
    name: spine
    frame: body
    points:
      - {pos: [0, 0, -0.4], radius: 0.06}
      - {pos: [0, 0.1, 0], radius: 0.06}
      - {pos: [0, 0, 0.4], radius: 0.05}
  - shape: sphere
    pos: [0, 0.07, 0]
    radius: 0.03
    repeat: {count: 6, along: spine, t: [0.1, 0.9]}
`
	f := compileSnapSrc(t, src, 0)
	fr := scenesculpt.SculptRotation([3]float64{0, 0.4, 0})
	pts := [][3]float64{{0, 0, -0.4}, {0, 0.1, 0}, {0, 0, 0.4}}
	var inline strings.Builder
	for k, p := range pts {
		q := scenesculpt.RotateAbout(fr, [3]float64{}, p)
		q[1] += 0.2
		if k > 0 {
			inline.WriteString(", ")
		}
		inline.WriteString(rvec(q))
	}
	want := compileSnapSrc(t, strings.Replace(src, "along: spine", "along: ["+inline.String()+"]", 1), 0)
	compareSculpts(t, f, want)

	// The copies keep their written place about their point on the spine, which lie at evenly spaced arc length.
	curve := scenesculpt.NewAlongCurve(func() [][3]float64 {
		out := make([][3]float64, len(pts))
		for k, p := range pts {
			out[k] = scenesculpt.RotateAbout(fr, [3]float64{}, p)
			out[k][1] += 0.2
		}
		return out
	}(), false)
	for j := range 6 {
		pj, _ := curve.FrameAt(0.1 + 0.8*float64(j)/5)
		if d := scenesculpt.Dist3(f.Prims[1+j].Pos, pj); math.Abs(d-0.07) > 1e-9 {
			t.Errorf("copy %d is %.9f m from its curve point, want the written 0.07", j, d)
		}
	}
}

// TestSculptRepeatAlongClosedSpokes checks spokes around a closed loop: with align tangent each copy of a radial capsule stays radial and level, the copies are spaced by 1/count so none lands on the first, and every second copy takes the alternate's scale and colour.
func TestSculptRepeatAlongClosedSpokes(t *testing.T) {
	const src = `version: 1
resolution: 48
smoothness: 0.01
color: '#808080'
primitives:
  - shape: torus
    pos: [0, 0, 0]
    radius: 0.4
    tubeRadius: 0.03
  - shape: capsule
    a: [-0.15, 0, 0]
    b: [0.18, 0, 0]
    radius: 0.012
    repeat:
      count: 8
      along: [[0.2, 0, 0], [0.141421356, 0, -0.141421356], [0, 0, -0.2], [-0.141421356, 0, -0.141421356], [-0.2, 0, 0], [-0.141421356, 0, 0.141421356], [0, 0, 0.2], [0.141421356, 0, 0.141421356]]
      closed: true
      alternate: {scale: 1.5, color: '#ff0000'}
`
	f := compileSnapSrc(t, src, 0)
	for j := range 8 {
		cp := &f.Prims[1+j]
		d := scenecore3.Sub3(cp.B, cp.A)
		mid := scenesculpt.Scale3([3]float64{cp.A[0] + cp.B[0], 0, cp.A[2] + cp.B[2]}, 0.5)
		if math.Abs(d[1]) > 1e-9 || math.Abs(mid[1]) > 1e-9 {
			t.Errorf("spoke %d leaves the plane: a %v b %v", j, cp.A, cp.B)
		}
		// Radial: the spoke's direction is parallel to its midpoint's direction from the hub, as the first one is.
		if c := scenecore3.Cross3(scenesculpt.Unit3(d), scenesculpt.Unit3(mid)); scenesculpt.Norm3(c) > 0.02 {
			t.Errorf("spoke %d is not radial: direction %v at %v", j, d, mid)
		}
		wantR := 0.012
		if j%2 == 1 {
			wantR *= 1.5
			if cp.Color.Y != 0 || cp.Color.X != 1 {
				t.Errorf("spoke %d colour %v, want the alternate's red", j, cp.Color)
			}
		}
		if math.Abs(cp.R1-wantR) > 1e-12 {
			t.Errorf("spoke %d radius %v, want %v", j, cp.R1, wantR)
		}
	}
	if scenesculpt.Dist3(f.Prims[8].A, f.Prims[1].A) < 0.05 {
		t.Errorf("the last spoke lands on the first: %v and %v", f.Prims[8].A, f.Prims[1].A)
	}
}

// TestSculptRepeatKeys checks the keyed forms: copy j takes the keys interpolated linearly at its t, held beyond the first and last key.
func TestSculptRepeatKeys(t *testing.T) {
	const src = `version: 1
resolution: 32
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.1
    repeat:
      count: 5
      offset: [[0, [0, 0, 0]], [0.5, [0.4, 0, 0]], [1, [0.4, 0.4, 0]]]
      scale: [[0.25, 1], [0.5, 2], [0.75, 1]]
      color: [[0, '#000000'], [1, '#ffffff']]
`
	f := compileSnapSrc(t, src, 0)
	wantPos := [][3]float64{{0, 0, 0}, {0.2, 0, 0}, {0.4, 0, 0}, {0.4, 0.2, 0}, {0.4, 0.4, 0}}
	wantR := []float64{0.1, 0.1, 0.2, 0.1, 0.1}
	for j := range 5 {
		cp := &f.Prims[j]
		if scenesculpt.Dist3(cp.Pos, wantPos[j]) > 1e-12 || math.Abs(cp.R1-wantR[j]) > 1e-12 {
			t.Errorf("copy %d at %v radius %v, want %v radius %v", j, cp.Pos, cp.R1, wantPos[j], wantR[j])
		}
		if want := float32(j) / 4; math.Abs(float64(cp.Color.X-want)) > 1e-6 {
			t.Errorf("copy %d colour %v, want %v grey in linear space", j, cp.Color.X, want)
		}
	}
}

// TestSculptRepeatAlternateStagger checks a staggered row: every second copy, from copy 1, moves by the alternate's offset on top of its own.
func TestSculptRepeatAlternateStagger(t *testing.T) {
	const src = `version: 1
resolution: 32
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.05
    repeat: {count: 6, offset: [0.5, 0, 0], alternate: {offset: [0, 0.05, 0]}}
`
	f := compileSnapSrc(t, src, 0)
	for j := range 6 {
		want := [3]float64{0.1 * float64(j), 0, 0}
		if j%2 == 1 {
			want[1] = 0.05
		}
		if scenesculpt.Dist3(f.Prims[j].Pos, want) > 1e-12 {
			t.Errorf("copy %d at %v, want %v", j, f.Prims[j].Pos, want)
		}
	}
	// every: 3 changes the third, sixth, ... copy; first moves the start.
	f = compileSnapSrc(t, strings.Replace(src, "alternate: {", "alternate: {every: 3, ", 1), 0)
	for j := range 6 {
		if moved := f.Prims[j].Pos[1] != 0; moved != (j == 2 || j == 5) {
			t.Errorf("every 3: copy %d moved %v", j, moved)
		}
	}
	f = compileSnapSrc(t, strings.Replace(src, "alternate: {", "alternate: {every: 3, first: 0, ", 1), 0)
	for j := range 6 {
		if moved := f.Prims[j].Pos[1] != 0; moved != (j == 0 || j == 3) {
			t.Errorf("every 3 first 0: copy %d moved %v", j, moved)
		}
	}
}

// TestSculptRepeatAlongErrors checks that each mistake in the new repeat keys is an error on its line.
func TestSculptRepeatAlongErrors(t *testing.T) {
	const base = `version: 1
resolution: 24
primitives:
  - shape: tube
    name: rail
    points:
      - {pos: [0, 0, 0], radius: 0.05}
      - {pos: [0.5, 0, 0], radius: 0.05}
  - shape: sphere
    name: ball
    pos: [0, 0.1, 0]
    radius: 0.03
    repeat:
      count: 4
      along: rail
`
	compileSnapSrc(t, base, 0)
	for _, tc := range []struct {
		name, src, lineHas, msgHas string
	}{
		{"unknown tube", strings.Replace(base, "along: rail", "along: rial", 1), "along: rial", `no primitive is named "rial"`},
		{"not a tube", strings.Replace(base, "along: rail", "along: ball", 1), "along: ball", "is a sphere, not a tube"},
		{"one point", strings.Replace(base, "along: rail", "along: [[0, 0, 0]]", 1), "along: [[0, 0, 0]]", "a curve needs 2 to 256 points"},
		{"closed by name", strings.Replace(base, "along: rail", "along: rail\n      closed: true", 1), "closed: true", "closed or open by its own closed"},
		{"pivot", strings.Replace(base, "along: rail", "along: rail\n      pivot: [0, 0, 0]", 1), "pivot:", "takes no pivot"},
		{"t without along", strings.Replace(base, "along: rail", "offset: [0, 1, 0]\n      t: [0, 1]", 1), "t: [0, 1]", "needs along"},
		{"t out of range", strings.Replace(base, "along: rail", "along: rail\n      t: [0, 1.5]", 1), "t: [0, 1.5]", "must be between 0 and 1"},
		{"empty t", strings.Replace(base, "along: rail", "along: rail\n      t: [0.5, 0.5]", 1), "t: [0.5, 0.5]", "is empty"},
		{"bad align", strings.Replace(base, "along: rail", "along: rail\n      align: normal", 1), "align: normal", `unknown align "normal"`},
		{"along type", strings.Replace(base, "along: rail", "along: 3", 1), "along: 3", "along must be a tube's name or a list"},
		{"keys out of order", strings.Replace(base, "along: rail", "scale: [[0.5, 1], [0.2, 2]]", 1), "scale:", "does not come after"},
		{"key scale", strings.Replace(base, "along: rail", "scale: [[0, 1], [1, 0]]", 1), "scale:", "a copy's scale must be positive"},
		{"offset shape", strings.Replace(base, "along: rail", "offset: [1, 2]", 1), "offset: [1, 2]", "must be [x, y, z] or a list"},
		{"color key", strings.Replace(base, "along: rail", "color: [[0, red]]", 1), "color:", "must be an sRGB"},
		{"every 1", strings.Replace(base, "along: rail", "along: rail\n      alternate: {every: 1}", 1), "alternate:", "every n-th copy, n from 2"},
		{"first", strings.Replace(base, "along: rail", "along: rail\n      alternate: {first: 4}", 1), "alternate:", "must be a copy's index"},
		{"alternate key", strings.Replace(base, "along: rail", "along: rail\n      alternate: {evry: 2}", 1), "alternate:", `unknown key "evry"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line, msg, _ := snapErr(t, tc.src)
			if want := paintLineOf(t, tc.src, tc.lineHas); line != want {
				t.Errorf("line %d, want %d (%s)", line, want, msg)
			}
			if !strings.Contains(msg, tc.msgHas) {
				t.Errorf("message %q lacks %q", msg, tc.msgHas)
			}
		})
	}
}
