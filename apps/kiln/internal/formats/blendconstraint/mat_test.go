package blendconstraint

import (
	"math"
	"testing"
)

// TestEulerRoundTrip turns Euler angles of every order into a matrix and back and checks the angles found make the same matrix, gimbal lock included.
func TestEulerRoundTrip(t *testing.T) {
	angles := []vec3{{0.3, -0.7, 1.2}, {-2.5, 0.4, 3.0}, {0.1, math.Pi / 2, -0.4}, {1.0, -math.Pi / 2, 0.2}, {0, 0, 0}}
	for order := 1; order <= 6; order++ {
		for _, e := range angles {
			m := eulerMat(e, order)
			back := eulerMat(matEuler(m, order), order)
			for i := range m {
				if math.Abs(m[i]-back[i]) > 1e-9 {
					t.Fatalf("order %d, angles %v: matrix %v comes back as %v", order, e, m, back)
				}
			}
		}
	}
}

// TestInterpolatePolar checks that blending a sheared matrix halfway with the identity keeps it free of reflection and that the ends come back exactly.
func TestInterpolatePolar(t *testing.T) {
	a := identity()
	b := compose(vec3{1, 2, 3}, eulerMat(vec3{0.4, -0.2, 0.9}, 1), vec3{1.5, 0.5, 2})
	b[4] += 0.3
	for _, c := range []struct {
		t    float64
		want [16]float64
	}{{0, a}, {1, b}} {
		got := interpolate(a, b, c.t)
		for i := range got {
			if math.Abs(got[i]-c.want[i]) > 1e-9 {
				t.Fatalf("t=%g: %v, want %v", c.t, got, c.want)
			}
		}
	}
	if d := to3(interpolate(a, b, 0.5)).det(); d <= 0 {
		t.Errorf("the halfway matrix has determinant %g", d)
	}
}
