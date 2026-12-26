package clitests8

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// writeHullTestCorner writes an L of two boxes and a post a metre away from it.
func writeHullTestCorner(t *testing.T) string {
	t.Helper()
	var sb strings.Builder
	n := 0
	for _, b := range [][2][3]float64{{{0, 0, 0}, {2, 1, 0.5}}, {{0, 0, 0.5}, {0.5, 1, 2}}, {{3, 0, 0}, {3.5, 2, 0.5}}} {
		for i := range 8 {
			fmt.Fprintf(&sb, "v %g %g %g\n", b[i&1][0], b[i>>1&1][1], b[i>>2][2])
		}
		for _, q := range [][4]int{{1, 3, 4, 2}, {5, 6, 8, 7}, {1, 2, 6, 5}, {3, 7, 8, 4}, {1, 5, 7, 3}, {2, 4, 8, 6}} {
			fmt.Fprintf(&sb, "f %d %d %d %d\n", q[0]+n, q[1]+n, q[2]+n, q[3]+n)
		}
		n += 8
	}
	path := filepath.Join(t.TempDir(), "corner.obj")
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestHullTakesOverProxy holds hull's modes for concave meshes to the colliders proxy gave: their count, volumes and vertices.
func TestHullTakesOverProxy(t *testing.T) {
	in := writeHullTestCorner(t)
	dir := filepath.Dir(in)
	for _, tc := range []struct {
		old, now, names string
		volumes         []float64
		vertices        []int
	}{
		{"-resolution 33", "-mode decompose -resolution 33", "UCX UCX UCX", []float64{0.88447, 0.871212, 0.5}, []int{11, 8, 8}},
		{"-max-hulls 2 -resolution 24 -prefix COL", "-mode decompose -max-hulls 2 -resolution 24 -prefix COL", "COL COL", []float64{2.875, 0.5}, []int{10, 8}},
		{"-resolution 33 -max-hull-verts 6 -concavity 0", "-mode decompose -resolution 33 -max-hull-verts 6 -concavity 0", "UCX UCX UCX", []float64{0.630051, 0.622475, 0.333333}, []int{6, 6, 6}},
		{"-mode boxes -resolution 33", "-mode oriented-boxes -resolution 33", "UBX UBX UBX", []float64{1.04545, 0.738636, 0.5}, []int{8, 8, 8}},
		{"-mode capsules -max-hulls 6 -resolution 33", "-mode capsules -max-hulls 6 -resolution 33", "UCP UCP UCP UCP UCP", []float64{1.06995, 0.972715, 0.970518, 0.80527, 0.727277}, []int{130, 130, 130, 130, 130}},
	} {
		t.Run(tc.old, func(t *testing.T) {
			out := filepath.Join(dir, "colliders.glb")
			args := append([]string{"hull", in, "-name", "corner", "-o", out, "-json"}, strings.Fields(tc.now)...)
			code, stdout, stderr := clitest1.RunCapture(t, args...)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
			}
			var rep authormeshchest.PhysicsHullReport
			if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
				t.Fatal(err)
			}
			prefixes := strings.Fields(tc.names)
			if len(rep.Hulls) != len(prefixes) || math.Abs(rep.SingleHullVolume-6.875) > 1e-4 {
				t.Fatalf("%d colliders for a single hull of %g, proxy %s gave %d for 6.875:\n%s", len(rep.Hulls), rep.SingleHullVolume, tc.old, len(prefixes), stdout)
			}
			for i, h := range rep.Hulls {
				name := fmt.Sprintf("%s_corner_%02d", prefixes[i], i)
				if h.Name != name || math.Abs(h.Volume-tc.volumes[i]) > 1e-4 || h.Vertices != tc.vertices[i] {
					t.Errorf("collider %d is %s, %g m³ and %d vertices, proxy %s gave %s, %g and %d", i, h.Name, h.Volume, h.Vertices, tc.old, name, tc.volumes[i], tc.vertices[i])
				}
			}
			sc, _, err := climesh.LoadMeshInput(out)
			if err != nil {
				t.Fatal(err)
			}
			if len(sc.Built.Drawables) != len(prefixes) {
				t.Errorf("the GLB draws %d nodes, want the %d colliders", len(sc.Built.Drawables), len(prefixes))
			}
		})
	}
}

// TestHullDecomposeParameters checks what oriented boxes and capsules report for an engine, that -margin moves every side out, and that -per-part bounds each part's colliders on its own.
func TestHullDecomposeParameters(t *testing.T) {
	in := writeHullTestCorner(t)
	run := func(flags string) authormeshchest.PhysicsHullReport {
		t.Helper()
		args := append([]string{"hull", in, "-o", filepath.Join(filepath.Dir(in), "c.glb"), "-json"}, strings.Fields(flags)...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("hull %s: exit %d\n%s\n%s", flags, code, stdout, stderr)
		}
		var rep authormeshchest.PhysicsHullReport
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatal(err)
		}
		return rep
	}
	if h := run("-mode oriented-boxes -resolution 33").Hulls[2]; h.Type != "obb" || h.Center != [3]float64{3.25, 1, 0.25} || len(h.Rotation) != 4 || math.Abs(h.Extents[0]*h.Extents[1]*h.Extents[2]-0.5) > 1e-4 {
		t.Errorf("unexpected oriented box %+v", h)
	}
	if h := run("-mode capsules -max-hulls 6 -resolution 33").Hulls[0]; h.Axis != [3]float64{1, 0, 0} || math.Abs(h.Radius-0.369624) > 1e-4 || math.Abs(h.HalfHeight-1) > 1e-4 || math.Abs(h.Height-2.739248) > 1e-4 {
		t.Errorf("unexpected capsule %+v", h)
	}
	for _, mode := range []string{"decompose", "oriented-boxes", "capsules"} {
		tight, grown := run("-resolution 33 -mode "+mode), run("-resolution 33 -margin 0.1 -mode "+mode)
		for k := range 3 {
			if lo, hi := tight.ColliderBounds.Min[k]-grown.ColliderBounds.Min[k], grown.ColliderBounds.Max[k]-tight.ColliderBounds.Max[k]; math.Abs(lo-0.1) > 0.01 || math.Abs(hi-0.1) > 0.01 {
				t.Errorf("-mode %s -margin 0.1 moved axis %d out by %g and %g", mode, k, lo, hi)
			}
		}
	}
	if rep := run("-mode decompose -resolution 33 -max-hulls 1 -per-part"); len(rep.Hulls) != 2 || math.Abs(rep.SingleHullVolume-3.375) > 1e-4 {
		t.Errorf("-per-part gave %d hulls of %g m³, want one for the L and one for the post, 3.375 m³ together", len(rep.Hulls), rep.SingleHullVolume)
	}
	for _, flags := range []string{"-max-hulls 4", "-mode boxes -concavity 0.1", "-mode capsules -max-hull-verts 8", "-mode decompose -max-hulls 0", "-mode decompose -max-hull-verts 2", "-mode decompose -concavity 1.5", "-mode decompose -resolution 4", "-mode boxes -resolution 100"} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"hull", in}, strings.Fields(flags)...)...); code != clicore.ExitUsage {
			t.Errorf("hull %s: exit %d, want %d\n%s", flags, code, clicore.ExitUsage, stderr)
		}
	}
}
