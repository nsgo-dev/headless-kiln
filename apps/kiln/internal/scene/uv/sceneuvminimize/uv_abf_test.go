package sceneuvminimize

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstretch"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// signedCornerArea is negative for a triangle that reads unmirrored, as V points down.
func signedCornerArea(uv [][2]float64, t int) float64 {
	return uvSignedArea(uv[3*t], uv[3*t+1], uv[3*t+2])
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
			dist := map[sceneuvproject.UVProjectMode]float64{}
			for _, mode := range []sceneuvproject.UVProjectMode{sceneuvproject.UVProjectLSCM, sceneuvproject.UVProjectABF} {
				b := makeBuiltSingle("m", tc.mesh())
				rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: mode, PackOpts: sceneuvpack.UVPackOptions{Size: 1024, Margin: 4}})
				if err != nil {
					t.Fatalf("%s: %v", mode, err)
				}
				if mode == sceneuvproject.UVProjectABF && rep.ABFFallbacks != 0 {
					t.Errorf("abf fell back to LSCM on %d of %d charts", rep.ABFFallbacks, rep.Charts)
				}
				mesh := b.Drawables[0].Parts[0].Mesh
				assertUVsInUnitSquare(t, mesh)
				dist[mode] = sceneuvstretch.ComputeMeshUVStretch(mesh, math3d.Mat4Identity()).AngleDistortion
			}
			abf, lscm := dist[sceneuvproject.UVProjectABF], dist[sceneuvproject.UVProjectLSCM]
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
		uv, _, fallbacks := sceneuvabf.UnwrapProjectCharts(m, math3d.Mat4Identity(), sceneuvproject.DefaultSmartAngleLimit, sceneuvlscm.UVSeamAuto, true)
		if fallbacks != 0 {
			t.Errorf("%s: %d chart(s) fell back to LSCM", name, fallbacks)
		}
		for tri := range len(uv) / 3 {
			if a := signedCornerArea(uv, tri); a >= 0 {
				t.Errorf("%s: triangle %d has UV area %g", name, tri, a)
				break
			}
		}
	}
}

func TestABFDeterministic(t *testing.T) {
	run := func() render3d.Mesh {
		b := makeBuiltSingle("m", makeTestBumpySphereMesh(1, 10, 16))
		if _, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectABF, PackOpts: sceneuvpack.UVPackOptions{Size: 512, Margin: 2}}); err != nil {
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
