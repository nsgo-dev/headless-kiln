package rendercore

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestGlassInternalReflection(t *testing.T) {
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	var points []math3d.Vec3
	for _, tri := range box.Triangles() {
		for _, v := range tri {
			points = append(points, GlassVec(v).Add(math3d.Vec3{Z: -4}))
		}
	}
	if NewGlassShell(points[3:], nil, nil) != nil {
		t.Fatal("open mesh accepted as a solid")
	}
	s := NewGlassShell(points, nil, nil)
	if s == nil {
		t.Fatal("triangle soup rejected")
	}
	// Reflect off +Z above the critical angle, then leave through +X.
	p, d, path, ok := s.Trace(math3d.Vec3{Z: -3.2}, math3d.Vec3{X: .8, Z: .6}, 1.5)
	if !ok || math.Abs(float64(path)-1.25) > 1e-5 || math.Abs(float64(p.Z)+3.55) > 1e-5 || math.Abs(float64(d.Z)+.9) > 1e-5 || d.X <= 0 {
		t.Fatalf("point %v direction %v path %g", p, d, path)
	}
	_, d, _, ok = s.Trace(math3d.Vec3{Z: -4, X: .05, Y: .15}, math3d.Vec3{X: 1, Y: 1, Z: 1}, 1.5)
	if !ok || d.LenSq() != 0 {
		t.Fatalf("bounce limit leaked %v", d)
	}
	_, d, _, ok = s.Trace(math3d.Vec3{Z: -4}, math3d.Vec3{X: 1, Y: 1, Z: 1}, 1.5)
	if !ok || d.LenSq() != 0 {
		t.Fatalf("trapped ray leaked: %v", d)
	}
}
