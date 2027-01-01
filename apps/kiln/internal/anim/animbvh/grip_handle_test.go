package animbvh

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// propBox adds a box from lo to hi to tris, its long faces cut so slices meet edges.
func propBox(tris [][3][3]float64, lo, hi [3]float64) [][3][3]float64 {
	for axis := range 3 {
		u, v := (axis+1)%3, (axis+2)%3
		for _, side := range []float64{lo[axis], hi[axis]} {
			var p [4][3]float64
			for i, c := range [4][2]float64{{lo[u], lo[v]}, {hi[u], lo[v]}, {hi[u], hi[v]}, {lo[u], hi[v]}} {
				p[i][axis], p[i][u], p[i][v] = side, c[0], c[1]
			}
			tris = append(tris, [3][3]float64{p[0], p[1], p[2]}, [3][3]float64{p[0], p[2], p[3]})
		}
	}
	return tris
}

// testSword is a sword a metre long standing on its pommel at y = 0: a grip from 0.04 to 0.2, a guard and a blade.
func testSword() [][3][3]float64 {
	t := propBox(nil, [3]float64{-0.025, 0, -0.025}, [3]float64{0.025, 0.04, 0.025})
	t = propBox(t, [3]float64{-0.015, 0.04, -0.013}, [3]float64{0.015, 0.2, 0.013})
	t = propBox(t, [3]float64{-0.1, 0.2, -0.02}, [3]float64{0.1, 0.23, 0.02})
	return propBox(t, [3]float64{-0.03, 0.23, -0.004}, [3]float64{0.03, 1, 0.004})
}

func turned(tris [][3][3]float64, m math3d.Mat4) [][3][3]float64 {
	out := make([][3][3]float64, len(tris))
	for i, t := range tris {
		for k, p := range t {
			q := m.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
			out[i][k] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
		}
	}
	return out
}

// TestHandleSocket finds the handle of props that stand, lie and hang upside down, each held where a hand goes with its +Y toward what it swings.
func TestHandleSocket(t *testing.T) {
	sword := testSword()
	axe := propBox(propBox(nil, [3]float64{-0.015, 0, -0.015}, [3]float64{0.015, 0.8, 0.015}), [3]float64{-0.02, 0.62, -0.012}, [3]float64{0.18, 0.78, 0.012})
	pole := propBox(nil, [3]float64{-0.015, -1, -0.015}, [3]float64{0.015, 1, 0.015})
	for _, tt := range []struct {
		name string
		tris [][3][3]float64
		// lo and hi are the stretch the hand must hold, and up the way the blade lies from there.
		lo, hi, up [3]float64
	}{
		{"sword on its pommel", sword, [3]float64{-0.01, 0.06, -0.01}, [3]float64{0.01, 0.2, 0.01}, [3]float64{0, 1, 0}},
		{"sword point down", turned(sword, math3d.RotateZ(math.Pi)), [3]float64{-0.01, -0.2, -0.01}, [3]float64{0.01, -0.06, 0.01}, [3]float64{0, -1, 0}},
		{"sword along X", turned(sword, math3d.RotateZ(-math.Pi/2)), [3]float64{0.06, -0.01, -0.01}, [3]float64{0.2, 0.01, 0.01}, [3]float64{1, 0, 0}},
		{"sword along Z", turned(sword, math3d.RotateX(math.Pi/2)), [3]float64{-0.01, -0.01, 0.06}, [3]float64{0.01, 0.01, 0.2}, [3]float64{0, 0, 1}},
		{"axe on its butt", axe, [3]float64{-0.01, 0.05, -0.01}, [3]float64{0.01, 0.35, 0.01}, [3]float64{0, 1, 0}},
		{"pole", pole, [3]float64{-0.01, -0.4, -0.01}, [3]float64{0.01, 0.1, 0.01}, [3]float64{0, 1, 0}},
	} {
		m, ok := HandleSocket(tt.tris)
		if !ok {
			t.Errorf("%s: no handle found", tt.name)
			continue
		}
		at := VecOf(m.TransformPoint(math3d.Vec3{}))
		up := VecOf(m.TransformPoint(math3d.Vec3{Y: 1})).Sub(at)
		for k := range 3 {
			if at[k] < tt.lo[k] || at[k] > tt.hi[k] {
				t.Errorf("%s: held at %.3f, want between %v and %v", tt.name, at, tt.lo, tt.hi)
				break
			}
		}
		if up.Dot(tt.up) < 0.99 {
			t.Errorf("%s: the hand's +Y goes %.2f, want %v", tt.name, up, tt.up)
		}
	}
	centred := turned(sword, math3d.Translate(math3d.Vec3{Y: -0.12}))
	if m, ok := HandleSocket(centred); !ok || VecOf(m.TransformPoint(math3d.Vec3{})).Len() > 1e-6 {
		t.Errorf("a sword whose origin lies in its grip is held at %v, want its origin", VecOf(m.TransformPoint(math3d.Vec3{})))
	}
}

// TestHandleSocketRefuses finds no handle on a shield, and none on a gun, whose slim barrel is not one.
func TestHandleSocketRefuses(t *testing.T) {
	shield := propBox(nil, [3]float64{-0.3, -0.35, -0.03}, [3]float64{0.3, 0.35, 0.03})
	gun := propBox(nil, [3]float64{0.1, 0.1, -0.012}, [3]float64{0.55, 0.124, 0.012})
	gun = propBox(gun, [3]float64{-0.3, 0, -0.025}, [3]float64{0.1, 0.13, 0.025})
	gun = propBox(gun, [3]float64{-0.12, -0.12, -0.015}, [3]float64{-0.07, 0, 0.015})
	for name, tris := range map[string][][3][3]float64{"shield": shield, "gun": gun} {
		if m, ok := HandleSocket(tris); ok {
			t.Errorf("the %s has a handle at %v", name, VecOf(m.TransformPoint(math3d.Vec3{})))
		}
	}
}
