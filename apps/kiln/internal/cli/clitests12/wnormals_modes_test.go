package clitests12

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestWNormalsTakesOverMeshnormal holds wnormals, normaledit and meshflip to the normals meshnormal gave a corner tetrahedron with legs of 1, 2 and 3 metres.
func TestWNormalsTakesOverMeshnormal(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tetra.obj")
	if err := os.WriteFile(in, []byte("v 0 0 0\nv 1 0 0\nv 0 2 0\nv 0 0 3\nf 1 3 2\nf 1 2 4\nf 1 4 3\nf 2 3 4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origin, x, y, z := math3d.Vec3{}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 2}, math3d.Vec3{Z: 3}
	left, down, back, slope := [3]float64{-1, 0, 0}, [3]float64{0, -1, 0}, [3]float64{0, 0, -1}, [3]float64{0.8571, 0.4286, 0.2857}
	type normals map[math3d.Vec3][][3]float64
	const weighted = "wnormals -mode area-angle -coplanar-angle 0 -threshold 0 "
	for _, tc := range []struct {
		old, now string
		want     normals
	}{
		{"-mode flat", "wnormals -mode flat", normals{origin: {left, down, back}, x: {down, back, slope}, y: {left, back, slope}, z: {left, down, slope}}},
		{"-mode smooth", "wnormals -mode smooth", normals{origin: {{-0.5774, -0.5774, -0.5774}}, x: {{0.7916, -0.4115, -0.4517}}, y: {{-0.1674, 0.927, -0.3356}}, z: {{-0.1103, -0.1983, 0.9739}}}},
		{"-mode weighted", weighted + "-keep-sharp=false -weight 57", normals{origin: {{-0.9646, -0.2411, -0.1072}}, x: {{0.9264, 0.2897, 0.2404}}, y: {{0.3252, 0.8171, 0.4761}}, z: {{0.4173, 0.695, 0.5855}}}},
		{"-mode weighted -weight-power 1", weighted + "-keep-sharp=false -weight 38", normals{origin: {{-0.8571, -0.4286, -0.2857}}, x: {{0.9952, 0.0626, 0.0747}}, y: {{0.1218, 0.93, 0.3467}}, z: {{0.254, 0.59, 0.7664}}}},
		{"-mode autosmooth -angle 95", weighted + "-sharp-angle 95 -weight 57", normals{origin: {{-0.9646, -0.2411, -0.1072}}, x: {{0, -0.9304, -0.3665}, slope}, y: {{-0.9986, 0, -0.0523}, slope}, z: {{-0.9908, -0.1355, 0}, slope}}},
		{"-mode radial", "normaledit -center bounds", normals{origin: {{-0.2673, -0.5345, -0.8018}}, x: {{0.2673, -0.5345, -0.8018}}, y: {{-0.2673, 0.5345, -0.8018}}, z: {{-0.2673, -0.5345, 0.8018}}}},
		{"-mode smooth -flip", "wnormals; meshflip -mode flip; wnormals -mode smooth", normals{origin: {{0.5774, 0.5774, 0.5774}}, x: {{-0.7916, 0.4115, 0.4517}}, y: {{0.1674, -0.927, 0.3356}}, z: {{0.1103, 0.1983, -0.9739}}}},
	} {
		t.Run(tc.old, func(t *testing.T) {
			model := in
			for i, step := range strings.Split(tc.now, "; ") {
				args := strings.Fields(step)
				out := filepath.Join(dir, "step"+string(rune('0'+i))+".glb")
				if code, stdout, stderr := clitest1.RunCapture(t, append([]string{args[0], model, "-o", out}, args[1:]...)...); code != clicore.ExitOK {
					t.Fatalf("%s: exit %d\n%s\n%s", step, code, stdout, stderr)
				}
				model = out
			}
			sc, _, err := climesh.LoadMeshInput(model)
			if err != nil {
				t.Fatal(err)
			}
			m := sc.Built.Drawables[0].Parts[0].Mesh
			seen := map[[2]int]bool{}
			if len(m.Indices) != 12 {
				t.Fatalf("%d indices, want the 4 triangles", len(m.Indices))
			}
			for _, vi := range m.Indices {
				p, n := m.Positions[vi], m.Normals[vi]
				match := -1
				for k, w := range tc.want[p] {
					if math.Abs(float64(n.X)-w[0]) < 4e-3 && math.Abs(float64(n.Y)-w[1]) < 4e-3 && math.Abs(float64(n.Z)-w[2]) < 4e-3 {
						match = k
					}
				}
				if match < 0 {
					t.Errorf("the normal at %v is %v, meshnormal %s gave %v", p, n, tc.old, tc.want[p])
				}
				seen[[2]int{int(p.X + p.Y + p.Z), match}] = true
			}
			want := 0
			for _, ns := range tc.want {
				want += len(ns)
			}
			if !t.Failed() && len(seen) != want {
				t.Errorf("%d different normals, meshnormal %s gave %d", len(seen), tc.old, want)
			}
		})
	}
	for _, flags := range []string{"-mode flat -weight 50", "-mode smooth -sharp-angle 60", "-mode smooth -keep-sharp"} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"wnormals", in}, strings.Fields(flags)...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, "drop -") {
			t.Errorf("wnormals %s: exit %d\n%s", flags, code, stderr)
		}
	}
}
