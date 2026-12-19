package clitests12

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

// writeCurvedRoadOBJ writes a two-lane road of quads curving around the Y axis, as triangles, to dir.
func writeCurvedRoadOBJ(t *testing.T, dir string, cols int) string {
	t.Helper()
	var b strings.Builder
	for r := range 3 {
		radius := 2 + 0.4*float64(r)
		for c := 0; c <= cols; c++ {
			a := 0.15 * float64(c)
			fmt.Fprintf(&b, "v %g %g %g\n", radius*math.Cos(a), 0.2*a, radius*math.Sin(a))
		}
	}
	stride := cols + 1
	for r := range 2 {
		for c := range cols {
			b0 := r*stride + c + 1
			b1, t0 := b0+1, b0+stride
			fmt.Fprintf(&b, "f %d %d %d\nf %d %d %d\n", b0, t0+1, b1, b0, t0, t0+1)
		}
	}
	path := filepath.Join(dir, "road.obj")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUVFollowQuadsCLI(t *testing.T) {
	dir := t.TempDir()
	road := writeCurvedRoadOBJ(t, dir, 6)
	for _, mode := range []string{"even", "length", "length-average"} {
		out := filepath.Join(dir, "road-"+mode+".glb")
		code, stdout, stderr := clitest1.RunCapture(t, "uv", road, "-project", "follow-quads", "-edge-length-mode", mode, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("%s: exit %d, stderr=%s", mode, code, stderr)
		}
		var doc cliuv.UvResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.Project != "follow-quads" || doc.EdgeLengthMode != mode || doc.Quads != 12 || doc.Charts != 1 || !doc.Packed || doc.Bytes == 0 {
			t.Errorf("%s: unexpected doc %+v", mode, doc)
		}
		if doc.DistortionAfter == nil {
			t.Errorf("%s: no distortion after", mode)
		}
	}
}

func TestUVABFAndMinimizeStretchCLI(t *testing.T) {
	spin := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()
	abfOut := filepath.Join(dir, "crate-abf.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "uv", spin, "-object", "crate", "-project", "abf", "-o", abfOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("abf: exit %d, stderr=%s", code, stderr)
	}
	var doc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Project != "abf" || doc.Seams != "auto" || !doc.Packed || doc.Charts < 1 || doc.DistortionAfter == nil {
		t.Errorf("unexpected abf doc: %+v", doc)
	}
	if st := doc.Objects["crate"]; !st.HasUV || st.OutOfBoundsTriangles != 0 {
		t.Errorf("unexpected abf crate stats: %+v", st)
	}

	road := writeCurvedRoadOBJ(t, dir, 6)
	smart := filepath.Join(dir, "road-smart.glb")
	if code, _, stderr := clitest1.RunCapture(t, "uv", road, "-project", "box", "-o", smart); code != clicore.ExitOK {
		t.Fatalf("box: exit %d, stderr=%s", code, stderr)
	}
	relaxed := filepath.Join(dir, "road-relaxed.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "uv", smart, "-minimize-stretch", "-iterations", "40", "-pack", "-o", relaxed, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("minimize-stretch: exit %d, stderr=%s", code, stderr)
	}
	var ms cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &ms)
	if ms.MinimizeStretch == nil || ms.MinimizeStretch.After > ms.MinimizeStretch.Before || ms.MinimizeStretch.Iterations != 40 {
		t.Fatalf("unexpected minimize-stretch report: %+v", ms.MinimizeStretch)
	}
	if ms.DistortionBefore == nil || ms.DistortionAfter == nil || ms.DistortionAfter.L2Stretch > ms.DistortionBefore.L2Stretch {
		t.Errorf("distortion before %+v, after %+v", ms.DistortionBefore, ms.DistortionAfter)
	}
	if !ms.Packed {
		t.Error("-minimize-stretch -pack did not pack")
	}

	code, stdout, _ = clitest1.RunCapture(t, "uv", smart, "-minimize-stretch", "-o", filepath.Join(dir, "x.glb"))
	if code != clicore.ExitOK || !strings.Contains(stdout, "minimize-stretch: l2-stretch") || !strings.Contains(stdout, "distortion: angle-dist") {
		t.Errorf("text output: exit %d, %q", code, stdout)
	}
}

func TestUVBlenderUnwrapUsageErrors(t *testing.T) {
	spin := filepath.Join("testdata", "spin.scene.yaml")
	for _, args := range [][]string{
		{"-project", "follow-quads", "-edge-length-mode", "bogus"},
		{"-project", "lscm", "-edge-length-mode", "even"},
		{"-minimize-stretch", "-iterations", "0"},
		{"-minimize-stretch", "-blend", "1.5"},
		{"-iterations", "5"},
		{"-pin-boundary"},
		{"-project", "abff"},
	} {
		code, _, _ := clitest1.RunCapture(t, append([]string{"uv", spin}, args...)...)
		if code != clicore.ExitUsage {
			t.Errorf("uv %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
