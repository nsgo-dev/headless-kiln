package clitests8

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestNormalEditCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "box.glb")
	box := clitest2.MakeMeshDiffBoxMesh([3]float32{-1, -1, -1}, [3]float32{1, 1, 1})
	// COLOR_0.r is 1 on the top half and 0 below, a -vgroup color:r mask.
	vc := make([]math3d.Vec4, len(box.Positions))
	for i, p := range box.Positions {
		if p.Y > 0 {
			vc[i] = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
		} else {
			vc[i] = math3d.Vec4{W: 1}
		}
	}
	clitest3.WriteTestGLB(t, in, "box", box, vc)

	t.Run("radial round-trips and is deterministic", func(t *testing.T) {
		outA, outB := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
		for _, out := range []string{outA, outB} {
			code, stdout, stderr := clitest1.RunCapture(t, "normaledit", in, "-size", "1,2,1", "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			var doc clipose.NormaleditResult
			clitest1.DecodeOne(t, stdout, &doc)
			if !doc.OK || doc.Mode != "radial" || doc.VerticesEdited != len(box.Positions) {
				t.Fatalf("doc %+v", doc)
			}
		}
		a, _ := os.ReadFile(outA)
		b, _ := os.ReadFile(outB)
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatal("output not byte-identical")
		}
		sc, _, err := climesh.LoadMeshInput(outA)
		if err != nil {
			t.Fatal(err)
		}
		m := sc.Built.Drawables[0].Parts[0].Mesh
		for i, p := range m.Positions {
			want := [3]float64{float64(p.X), float64(p.Y) / 4, float64(p.Z)}
			l := math.Sqrt(want[0]*want[0] + want[1]*want[1] + want[2]*want[2])
			n := m.Normals[i]
			if math.Abs(float64(n.X)-want[0]/l) > 1e-5 || math.Abs(float64(n.Y)-want[1]/l) > 1e-5 || math.Abs(float64(n.Z)-want[2]/l) > 1e-5 {
				t.Fatalf("vertex %d normal %v, want %v", i, n, want)
			}
		}
	})

	t.Run("vgroup masks the edit", func(t *testing.T) {
		out := filepath.Join(dir, "masked.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "normaledit", in, "-mode", "directional", "-center", "0,10,0", "-parallel", "-vgroup", "color:r", "-no-polynors", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		var doc clipose.NormaleditResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.VerticesEdited*2 != len(box.Positions) {
			t.Fatalf("doc %+v", doc)
		}
		sc, _, err := climesh.LoadMeshInput(out)
		if err != nil {
			t.Fatal(err)
		}
		m := sc.Built.Drawables[0].Parts[0].Mesh
		for i, p := range m.Positions {
			n := m.Normals[i]
			if p.Y > 0 && math.Abs(float64(n.Y)-1) > 1e-5 {
				t.Fatalf("masked-in vertex %d normal %v, want +Y", i, n)
			}
			if p.Y < 0 && n != box.Normals[i] {
				t.Fatalf("masked-out vertex %d normal %v, want %v", i, n, box.Normals[i])
			}
		}
	})

	// The radial and hemisphere normals of the former kiln transfer -from-radial and -from-hemisphere, centred on the bounding box.
	offBox := filepath.Join(dir, "offbox.glb")
	clitest3.WriteTestGLB(t, offBox, "box", clitest2.MakeMeshDiffBoxMesh([3]float32{1, 1, 1}, [3]float32{3, 3, 3}), nil)
	checkNormals := func(t *testing.T, out string, want func(p [3]float64) [3]float64) {
		t.Helper()
		sc, _, err := climesh.LoadMeshInput(out)
		if err != nil {
			t.Fatal(err)
		}
		m := sc.Built.Drawables[0].Parts[0].Mesh
		for i, p := range m.Positions {
			w := want([3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
			l := math.Sqrt(w[0]*w[0] + w[1]*w[1] + w[2]*w[2])
			n := m.Normals[i]
			if math.Abs(float64(n.X)-w[0]/l) > 1e-5 || math.Abs(float64(n.Y)-w[1]/l) > 1e-5 || math.Abs(float64(n.Z)-w[2]/l) > 1e-5 {
				t.Fatalf("vertex %d at %v: normal %v, want %v", i, p, n, w)
			}
		}
	}

	t.Run("radial from the bounds centre", func(t *testing.T) {
		out := filepath.Join(dir, "bounds-radial.glb")
		if code, _, stderr := clitest1.RunCapture(t, "normaledit", offBox, "-center", "bounds", "-size", "1,1,1", "-o", out); code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		checkNormals(t, out, func(p [3]float64) [3]float64 { return [3]float64{p[0] - 2, p[1] - 2, p[2] - 2} })
	})

	t.Run("hemisphere from the bounds bottom centre", func(t *testing.T) {
		out := filepath.Join(dir, "hemisphere.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "normaledit", offBox, "-mode", "hemisphere", "-up-bias", "0.5", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		var doc clipose.NormaleditResult
		clitest1.DecodeOne(t, stdout, &doc)
		if !doc.OK || doc.Mode != "hemisphere" || doc.VerticesEdited != len(box.Positions) {
			t.Fatalf("doc %+v", doc)
		}
		checkNormals(t, out, func(p [3]float64) [3]float64 { return [3]float64{p[0] - 2, max(p[1]-1, 0) + 0.5, p[2] - 2} })
		// The default -up-bias is 0.35.
		if code, _, stderr := clitest1.RunCapture(t, "normaledit", offBox, "-mode", "hemisphere", "-o", out); code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		checkNormals(t, out, func(p [3]float64) [3]float64 { return [3]float64{p[0] - 2, max(p[1]-1, 0) + 0.35, p[2] - 2} })
	})

	t.Run("text output", func(t *testing.T) {
		out := filepath.Join(dir, "text.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "normaledit", in, "-mix", "add", "-mix-factor", "0.5", "-mix-limit", "10", "-o", out)
		if code != clicore.ExitOK || !strings.Contains(stdout, "radial, mix add") {
			t.Fatalf("exit %d: %s %s", code, stdout, stderr)
		}
	})

	t.Run("errors", func(t *testing.T) {
		out := filepath.Join(dir, "err.glb")
		for _, args := range [][]string{
			{},
			{in, in},
			{in, "-mode", "spiral"},
			{in, "-mix", "divide"},
			{in, "-mix-factor", "1.5"},
			{in, "-mix-limit", "181"},
			{in, "-mode", "directional"},
			{in, "-target", "box", "-center", "0,0,0"},
			{in, "-parallel"},
			{in, "-size", "1,0,1"},
			{in, "-size", "1,1"},
			{in, "-center", "0,1,0", "-offset", "1,0,0"},
			{in, "-mode", "directional", "-center", "0,1,0", "-offset", "1,0,0"},
			{in, "-mode", "directional", "-center", "0,1,0", "-size", "1,1,1"},
			{in, "-invert-vgroup"},
			{in, "-up-bias", "0.5"},
			{in, "-mode", "hemisphere", "-up-bias", "NaN"},
			{in, "-mode", "hemisphere", "-size", "1,1,1"},
			{in, "-mode", "hemisphere", "-offset", "0,1,0"},
			{in, "-mode", "hemisphere", "-parallel"},
			{in, "-target", "box", "-center", "bounds"},
		} {
			if code, _, _ := clitest1.RunCapture(t, append(append([]string{"normaledit"}, args...), "-o", out)...); code != clicore.ExitUsage {
				t.Fatalf("%v: exit %d, want usage", args, code)
			}
		}
		if code, _, _ := clitest1.RunCapture(t, "normaledit", in, "-o", filepath.Join(dir, "x.png")); code != clicore.ExitUsage {
			t.Fatalf("bad -o: exit %d", code)
		}
		for _, args := range [][]string{
			{in, "-mode", "directional", "-target", "Nope"},
			{in, "-vgroup", "joint:Spine"},
			{in, "-vgroup", "bogus"},
		} {
			code, stdout, _ := clitest1.RunCapture(t, append(append([]string{"normaledit"}, args...), "-o", out, "-json")...)
			var doc clipose.NormaleditResult
			clitest1.DecodeOne(t, stdout, &doc)
			if code == clicore.ExitOK || doc.OK || doc.Error == "" {
				t.Fatalf("%v: exit %d, doc %+v", args, code, doc)
			}
		}
	})
}
