package sceneuvabf

import (
	"math"
	"math/cmplx"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// makeJitteredPlaneMesh is a flat cols x rows grid in the XY plane with its interior vertices jittered, so its triangles are not all alike.
func makeJitteredPlaneMesh(cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			x, y := float64(c)*0.3, float64(r)*0.2
			if r > 0 && r < rows && c > 0 && c < cols {
				x += 0.07 * math.Sin(float64(3*c+5*r))
				y += 0.05 * math.Cos(float64(7*c+2*r))
			}
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(y)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		}
	}
	stride := uint32(cols + 1)
	for r := range rows {
		for c := range cols {
			i0 := uint32(r)*stride + uint32(c)
			m.Indices = append(m.Indices, i0, i0+1, i0+stride+1, i0, i0+stride+1, i0+stride)
		}
	}
	return m
}

func TestABFFlatPlaneIsSimilarity(t *testing.T) {
	m := makeJitteredPlaneMesh(6, 4)
	uv, charts, fallbacks := UnwrapProjectCharts(m, math3d.Mat4Identity(), sceneuvproject.DefaultSmartAngleLimit, sceneuvlscm.UVSeamAuto, true)
	if fallbacks != 0 {
		t.Fatalf("ABF fell back to LSCM on %d chart(s) of a flat plane", fallbacks)
	}
	for _, c := range charts {
		if c != 0 {
			t.Fatalf("flat plane split into several charts: %v", charts)
		}
	}
	// UV = a z + b (or a conj(z) + b) for every corner, z being its XY position.
	z := make([]complex128, len(uv))
	w := make([]complex128, len(uv))
	for c := range uv {
		p := m.Positions[m.Indices[c]]
		z[c] = complex(float64(p.X), float64(p.Y))
		w[c] = complex(uv[c][0], uv[c][1])
	}
	fits := func(conj bool) float64 {
		zz := func(i int) complex128 {
			if conj {
				return cmplx.Conj(z[i])
			}
			return z[i]
		}
		far := 0
		for i := range z {
			if cmplx.Abs(zz(i)-zz(0)) > cmplx.Abs(zz(far)-zz(0)) {
				far = i
			}
		}
		a := (w[far] - w[0]) / (zz(far) - zz(0))
		worst := 0.0
		for i := range z {
			worst = max(worst, cmplx.Abs(w[i]-(w[0]+a*(zz(i)-zz(0))))/cmplx.Abs(a))
		}
		return worst
	}
	if e := min(fits(false), fits(true)); e > 1e-6 {
		t.Errorf("ABF plane is %.3g m from a similarity of the plane", e)
	}
}
