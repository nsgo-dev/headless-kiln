package sceneuvminimize

import (
	"runtime"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestUVProjectSlim(t *testing.T) {
	pack := sceneuvpack.UVPackOptions{Size: 1024, Margin: 4}
	for name, tc := range map[string]struct {
		mesh    render3d.Mesh
		stretch float64
	}{
		"box":          {makeTestBoxMesh(1, 2, 3), 1.0001},
		"hemisphere":   {makeTestHemisphereMesh(1, 16, 32), 1.1},
		"sphere":       {makeTestSphereMesh(1, 24, 32), 1.1},
		"bumpy sphere": {makeTestBumpySphereMesh(1, 24, 32), 1.1},
		"torus":        {makeTestTorusMesh(1, 0.3, 32, 16), 1.1},
	} {
		run := func(procs int, seams scenecore.UVSeamMode) (sceneuvproject.UVProjectReport, *render3d.Mesh, float64) {
			defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(procs))
			b := makeBuiltSingle("m", tc.mesh)
			rep, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectSlim, Seams: seams, PackOpts: pack})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			over, err := sceneuvpack.OverlappingUVs(b, "", pack, 0)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if seams == "auto" && len(over) > 0 {
				t.Errorf("%s: triangles overlap: %v", name, over)
			}
			d, ok := MeasureBuiltUVDistortion(b, "")
			if !ok {
				t.Fatalf("%s: no distortion", name)
			}
			return rep, &b.Drawables[0].Parts[0].Mesh, d.L2Stretch
		}
		rep, m, l2 := run(1, "auto")
		t.Logf("%s: %d charts, stretch %.4f", name, rep.Charts, l2)
		if l2 > tc.stretch || rep.SlimFallbacks != 0 {
			t.Errorf("%s: stretch %v, want at most %v; %d fallbacks", name, l2, tc.stretch, rep.SlimFallbacks)
		}
		if n := turned(*m); n != 0 {
			t.Errorf("%s: %d triangles are turned over", name, n)
		}
		assertUVsInUnitSquare(t, *m)
		if _, again, _ := run(8, "auto"); !slices.Equal(again.UVs, m.UVs) || !slices.Equal(again.Indices, m.Indices) {
			t.Errorf("%s: other UVs on eight processors than on one", name)
		}
		// Seams of the caller's own choosing are not added to, but still leave nothing turned over.
		if rep, m, _ := run(1, "symmetry"); turned(*m) != 0 || rep.SlimFallbacks != 0 {
			t.Errorf("%s along the symmetry seams: %d triangles turned over, %d fallbacks", name, turned(*m), rep.SlimFallbacks)
		}
	}
}

func TestUVProjectSlimRejectsMaxStretch(t *testing.T) {
	for _, limit := range []float64{1, 0.5, -1} {
		if _, err := sceneuvabf.ProjectBuiltUVs(makeBuiltSingle("m", makeTestBoxMesh(1, 1, 1)), "", sceneuvproject.UVProjectOptions{Mode: sceneuvproject.UVProjectSlim, MaxStretch: limit}); err == nil {
			t.Errorf("max stretch %v: want an error", limit)
		}
	}
}
