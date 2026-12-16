package scene

import (
	"math"
	"math/cmplx"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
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

func signedCornerArea(uv [][2]float64, t int) float64 {
	return uvSignedArea(uv[3*t], uv[3*t+1], uv[3*t+2])
}

func TestABFFlatPlaneIsSimilarity(t *testing.T) {
	m := makeJitteredPlaneMesh(6, 4)
	uv, charts, fallbacks := unwrapProjectCharts(m, math3d.Mat4Identity(), DefaultSmartAngleLimit, UVSeamAuto, true)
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

func TestABFLowerAngleDistortionThanLSCM(t *testing.T) {
	for _, tc := range []struct {
		name string
		mesh func() render3d.Mesh
		// developable charts flatten without distortion either way, so ABF may only tie LSCM there
		developable bool
	}{
		{"hemisphere", func() render3d.Mesh { return makeTestHemisphereMesh(1, 10, 20) }, false},
		{"cylinder", func() render3d.Mesh { return makeTestCylinderMesh(0.5, 2, 24) }, true},
		{"bumpy", func() render3d.Mesh { return makeTestBumpySphereMesh(1, 10, 16) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dist := map[UVProjectMode]float64{}
			for _, mode := range []UVProjectMode{UVProjectLSCM, UVProjectABF} {
				b := makeBuiltSingle("m", tc.mesh())
				rep, err := ProjectBuiltUVs(b, "", UVProjectOptions{Mode: mode, PackOpts: UVPackOptions{Size: 1024, Margin: 4}})
				if err != nil {
					t.Fatalf("%s: %v", mode, err)
				}
				if mode == UVProjectABF && rep.ABFFallbacks != 0 {
					t.Errorf("abf fell back to LSCM on %d of %d charts", rep.ABFFallbacks, rep.Charts)
				}
				mesh := b.Drawables[0].Parts[0].Mesh
				assertUVsInUnitSquare(t, mesh)
				dist[mode] = ComputeMeshUVStretch(mesh, math3d.Mat4Identity()).AngleDistortion
			}
			abf, lscm := dist[UVProjectABF], dist[UVProjectLSCM]
			if tc.developable {
				if abf > lscm+1e-5 {
					t.Errorf("abf angle distortion %.6f, want at most lscm %.6f", abf, lscm)
				}
			} else if abf >= lscm {
				t.Errorf("abf angle distortion %.6f, want below lscm %.6f", abf, lscm)
			}
			t.Logf("angle distortion abf %.6f, lscm %.6f", abf, lscm)
		})
	}
}

func TestABFChartsHaveNoFlippedTriangles(t *testing.T) {
	for name, m := range map[string]render3d.Mesh{
		"hemisphere": makeTestHemisphereMesh(1, 10, 20),
		"bumpy":      makeTestBumpySphereMesh(1, 10, 16),
		"torus":      makeTestTorusMesh(1, 0.35, 16, 10),
	} {
		uv, _, fallbacks := unwrapProjectCharts(m, math3d.Mat4Identity(), DefaultSmartAngleLimit, UVSeamAuto, true)
		if fallbacks != 0 {
			t.Errorf("%s: %d chart(s) fell back to LSCM", name, fallbacks)
		}
		for tri := range len(uv) / 3 {
			if a := signedCornerArea(uv, tri); a <= 0 {
				t.Errorf("%s: triangle %d has UV area %g", name, tri, a)
				break
			}
		}
	}
}

func TestABFDeterministic(t *testing.T) {
	run := func() render3d.Mesh {
		b := makeBuiltSingle("m", makeTestBumpySphereMesh(1, 10, 16))
		if _, err := ProjectBuiltUVs(b, "", UVProjectOptions{Mode: UVProjectABF, PackOpts: UVPackOptions{Size: 512, Margin: 2}}); err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts[0].Mesh
	}
	a, b := run(), run()
	if len(a.UVs) != len(b.UVs) {
		t.Fatalf("UV counts differ: %d vs %d", len(a.UVs), len(b.UVs))
	}
	for i := range a.UVs {
		if a.UVs[i] != b.UVs[i] {
			t.Fatalf("UV %d differs: %v vs %v", i, a.UVs[i], b.UVs[i])
		}
	}
}
