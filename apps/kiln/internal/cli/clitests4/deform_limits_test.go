package clitests4

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestDeformLimits checks -limits and -limit-axis on cast, wave, displace and meshinflate: -limits 0,1 writes the same file as no -limits, and -limits 0.5,1 along y leaves the lower half of a 2 m beam where it was while the upper half moves.
func TestDeformLimits(t *testing.T) {
	dir := t.TempDir()
	beam := filepath.Join(dir, "beam.glb")
	clitest2.WriteTransformedTestGLB(t, beam, "beam", clitest1.MakeCLIDeformBeam(0.5, 2.0, 16), math3d.TransformIdentity())
	before := deformPositions(t, beam)

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"cast", []string{"-factor", "1"}},
		{"wave", []string{"-mode", "linear", "-dir", "y", "-axis", "x", "-wavelength", "0.7"}},
		{"displace", nil},
		{"meshinflate", []string{"-amount", "0.1"}},
	} {
		run := func(out string, extra ...string) {
			t.Helper()
			args := append(append([]string{tc.name, beam}, tc.args...), extra...)
			if code, _, stderr := clitest1.RunCapture(t, append(args, "-o", out)...); code != clicore.ExitOK {
				t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
			}
		}
		whole := filepath.Join(dir, tc.name+"-whole.glb")
		full := filepath.Join(dir, tc.name+"-full.glb")
		upper := filepath.Join(dir, tc.name+"-upper.glb")
		run(whole)
		run(full, "-limits", "0,1", "-limit-axis", "y")
		run(upper, "-limits", "0.5,1")

		a, err := os.ReadFile(whole)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s -limits 0,1 wrote a different file than no -limits", tc.name)
		}

		// Recomputed normals may split vertices, so compare positions rather than indices.
		near := func(p math3d.Vec3) bool {
			for _, q := range before {
				if float64(q.Sub(p).Len()) < 1e-5 {
					return true
				}
			}
			return false
		}
		moved := 0
		for _, p := range deformPositions(t, upper) {
			switch {
			case p.Y < 0.99 && !near(p):
				t.Fatalf("%s -limits 0.5,1 moved a vertex below the span to %v", tc.name, p)
			case p.Y > 1.01 && !near(p):
				moved++
			}
		}
		if moved == 0 {
			t.Errorf("%s -limits 0.5,1 moved no vertex in the upper half", tc.name)
		}

		// A bad span or axis is a usage error.
		for _, bad := range [][]string{{"-limits", "0.8,0.2"}, {"-limits", "0.5"}, {"-limit-axis", "w"}} {
			args := append(append([]string{tc.name, beam}, bad...), "-o", filepath.Join(dir, "bad.glb"))
			if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
				t.Errorf("%v: exit %d, want usage", args, code)
			}
		}
	}
}

// TestDeformKeepGrounded checks -keep-grounded on bend, cast, wave, displace and meshinflate: each of these runs moves the lowest vertex of a beam standing on y=0 off the floor, and -keep-grounded puts it back and reports how far it moved the result.
func TestDeformKeepGrounded(t *testing.T) {
	dir := t.TempDir()
	beam := filepath.Join(dir, "beam.glb")
	clitest2.WriteTransformedTestGLB(t, beam, "beam", clitest1.MakeCLIDeformBeam(0.5, 2.0, 16), math3d.TransformIdentity())

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"bend", []string{"-mode", "shear", "-axis", "x", "-shear-axis", "y", "-factor", "1"}},
		{"cast", []string{"-factor", "1"}},
		{"wave", []string{"-mode", "linear", "-dir", "x", "-wavelength", "0.7"}},
		{"displace", []string{"-direction", "y", "-strength", "0.3"}},
		{"meshinflate", []string{"-amount", "0.1"}},
	} {
		minY := func(path string) float64 {
			lo := math.Inf(1)
			for _, p := range deformPositions(t, path) {
				lo = math.Min(lo, float64(p.Y))
			}
			return lo
		}
		loose := filepath.Join(dir, tc.name+"-loose.glb")
		grounded := filepath.Join(dir, tc.name+"-grounded.glb")
		args := append([]string{tc.name, beam}, tc.args...)
		if code, _, stderr := clitest1.RunCapture(t, append(args, "-o", loose)...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr)
		}
		if lo := minY(loose); math.Abs(lo) < 1e-3 {
			t.Fatalf("%s without -keep-grounded left the lowest vertex at %v, want it off the floor", tc.name, lo)
		}
		code, stdout, stderr := clitest1.RunCapture(t, append(args, "-keep-grounded", "-json", "-o", grounded)...)
		if code != clicore.ExitOK {
			t.Fatalf("%v -keep-grounded: exit %d, stderr=%s", args, code, stderr)
		}
		var doc struct {
			GroundOffsetY float64 `json:"groundOffsetY"`
		}
		clitest1.DecodeOne(t, stdout, &doc)
		if lo := minY(grounded); math.Abs(lo) > 1e-5 {
			t.Errorf("%s -keep-grounded left the lowest vertex at %v, want 0", tc.name, lo)
		}
		if want := -minY(loose); math.Abs(doc.GroundOffsetY-want) > 1e-5 {
			t.Errorf("%s -keep-grounded reported groundOffsetY %v, want %v", tc.name, doc.GroundOffsetY, want)
		}
	}
}

// TestMeshinflateFormatsAndScenes checks that kiln meshinflate reads a scene file as well as a model and writes other mesh formats than GLB.
func TestMeshinflateFormatsAndScenes(t *testing.T) {
	dir := t.TempDir()
	beam := filepath.Join(dir, "beam.glb")
	clitest2.WriteTransformedTestGLB(t, beam, "beam", clitest1.MakeCLIDeformBeam(0.5, 2.0, 16), math3d.TransformIdentity())

	obj := filepath.Join(dir, "beam-fat.obj")
	code, stdout, stderr := clitest1.RunCapture(t, "meshinflate", beam, "-amount", "0.05", "-o", obj, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("meshinflate -o .obj: exit %d, stderr=%s", code, stderr)
	}
	var doc clipose.MeshinflateResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.Output != obj || doc.VerticesProcessed == 0 {
		t.Fatalf("unexpected meshinflate result: %+v", doc)
	}
	data, err := os.ReadFile(obj)
	if err != nil || !bytes.Contains(data, []byte("\nv ")) {
		t.Fatalf("meshinflate wrote no OBJ vertices to %s: %v", obj, err)
	}

	scene := clitest1.WriteTestFile(t, filepath.Join(dir, "beam.yaml"), "version: 4\nname: beam\nlayers:\n  - name: main\n    objects:\n      - id: beam\n        model: beam.glb\n")
	out := filepath.Join(dir, "scene-fat.glb")
	if code, _, stderr := clitest1.RunCapture(t, "meshinflate", scene, "-amount", "0.05", "-o", out); code != clicore.ExitOK {
		t.Fatalf("meshinflate scene: exit %d, stderr=%s", code, stderr)
	}
	if n := len(deformPositions(t, out)); n == 0 {
		t.Fatalf("meshinflate of a scene wrote no vertices")
	}

	if code, _, _ := clitest1.RunCapture(t, "meshinflate", beam, "-o", filepath.Join(dir, "beam.txt")); code != clicore.ExitUsage {
		t.Errorf("meshinflate -o .txt: exit %d, want usage", code)
	}
}

// deformPositions returns the vertex positions of every part of a model, in order.
func deformPositions(t *testing.T, path string) []math3d.Vec3 {
	t.Helper()
	var out []math3d.Vec3
	for _, d := range clitest3.SdefLoadParts(t, path) {
		for _, p := range d.Parts {
			out = append(out, p.Mesh.Positions...)
		}
	}
	return out
}
