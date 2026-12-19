package clitests6

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestMaskExtractCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "head.glb")
	sphere := clitest2.MakeCLILODSphereMesh(16, 24, 1)
	// COLOR_0.g is 1 on the crown, the mask a helmet is extracted from.
	vc := make([]math3d.Vec4, len(sphere.Positions))
	for i, p := range sphere.Positions {
		vc[i] = math3d.Vec4{X: 1, Z: 1, W: 1}
		if p.Y > 0.4 {
			vc[i].Y = 1
		}
	}
	clitest3.WriteTestGLB(t, in, "head", sphere, vc)

	t.Run("colour mask gives a deterministic closed shell", func(t *testing.T) {
		outA, outB := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
		for _, out := range []string{outA, outB} {
			code, stdout, stderr := clitest1.RunCapture(t, "maskextract", in, "-mask", "color:g", "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			var doc climatops.MaskextractResult
			clitest1.DecodeOne(t, stdout, &doc)
			if !doc.OK || doc.TrianglesExtracted == 0 || doc.TrianglesExtracted >= doc.TrianglesBefore || doc.RimQuads != doc.BorderEdges || doc.BorderEdges == 0 {
				t.Fatalf("doc %+v", doc)
			}
		}
		a, _ := os.ReadFile(outA)
		b, _ := os.ReadFile(outB)
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatal("output not byte-identical")
		}
		code, stdout, stderr := clitest1.RunCapture(t, "manifold", outA, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("manifold exit %d: %s", code, stderr)
		}
		var rep struct {
			Watertight        bool    `json:"watertight"`
			Manifold          bool    `json:"manifold"`
			InconsistentEdges int     `json:"inconsistentEdges"`
			SignedVolume      float64 `json:"signedVolume"`
		}
		clitest1.DecodeOne(t, stdout, &rep)
		if !rep.Watertight || !rep.Manifold || rep.InconsistentEdges != 0 || rep.SignedVolume <= 0 {
			t.Fatalf("extracted shell not closed: %s", stdout)
		}
	})

	t.Run("region mask and open surface", func(t *testing.T) {
		out := filepath.Join(dir, "box.obj")
		code, stdout, stderr := clitest1.RunCapture(t, "maskextract", in, "-mask", "box:-2,0.4,-2..2,2,2", "-thickness", "0", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		var doc climatops.MaskextractResult
		clitest1.DecodeOne(t, stdout, &doc)
		if doc.RimQuads != 0 || doc.BorderEdges != 24 || doc.TrianglesAfter != doc.TrianglesExtracted {
			t.Fatalf("doc %+v", doc)
		}
	})

	t.Run("errors", func(t *testing.T) {
		out := filepath.Join(dir, "err.glb")
		for _, args := range [][]string{
			{in},
			{in, in, "-mask", "color:g"},
			{in, "-mask", "bogus:x"},
			{in, "-mask", "color:q"},
			{in, "-mask", "sphere:0,0,0"},
			{in, "-mask", "color:g", "-threshold", "2"},
			{in, "-mask", "color:g", "-smooth", "-1"},
			{in, "-mask", "color:g", "-thickness", "-1"},
			{in, "-mask", "color:g", "-offset", "3"},
		} {
			if code, _, _ := clitest1.RunCapture(t, append(append([]string{"maskextract"}, args...), "-o", out)...); code != clicore.ExitUsage {
				t.Fatalf("%v: exit %d, want usage", args, code)
			}
		}
		for _, args := range [][]string{
			{in, "-mask", "joint:Spine"},
			{in, "-mask", "sphere:0,-5,0,0.1"},
		} {
			code, stdout, _ := clitest1.RunCapture(t, append(append([]string{"maskextract"}, args...), "-o", out, "-json")...)
			var doc climatops.MaskextractResult
			clitest1.DecodeOne(t, stdout, &doc)
			if code == clicore.ExitOK || doc.OK || doc.Error == "" {
				t.Fatalf("%v: exit %d doc %+v, want a failure", args, code, doc)
			}
		}
	})
}
