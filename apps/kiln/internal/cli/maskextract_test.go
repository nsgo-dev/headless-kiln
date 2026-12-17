package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
)

func TestMaskExtractCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "head.glb")
	sphere := makeCLILODSphereMesh(16, 24, 1)
	// COLOR_0.g is 1 on the crown, the mask a helmet is extracted from.
	vc := make([]math3d.Vec4, len(sphere.Positions))
	for i, p := range sphere.Positions {
		vc[i] = math3d.Vec4{X: 1, Z: 1, W: 1}
		if p.Y > 0.4 {
			vc[i].Y = 1
		}
	}
	writeTestGLB(t, in, "head", sphere, vc)

	t.Run("colour mask gives a deterministic closed shell", func(t *testing.T) {
		outA, outB := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
		for _, out := range []string{outA, outB} {
			code, stdout, stderr := runCapture(t, "maskextract", in, "-mask", "color:g", "-o", out, "-json")
			if code != ExitOK {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			var doc maskextractResult
			decodeOne(t, stdout, &doc)
			if !doc.OK || doc.TrianglesExtracted == 0 || doc.TrianglesExtracted >= doc.TrianglesBefore || doc.RimQuads != doc.BorderEdges || doc.BorderEdges == 0 {
				t.Fatalf("doc %+v", doc)
			}
		}
		a, _ := os.ReadFile(outA)
		b, _ := os.ReadFile(outB)
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatal("output not byte-identical")
		}
		code, stdout, stderr := runCapture(t, "manifold", outA, "-json")
		if code != ExitOK {
			t.Fatalf("manifold exit %d: %s", code, stderr)
		}
		var rep struct {
			Watertight        bool    `json:"watertight"`
			Manifold          bool    `json:"manifold"`
			InconsistentEdges int     `json:"inconsistentEdges"`
			SignedVolume      float64 `json:"signedVolume"`
		}
		decodeOne(t, stdout, &rep)
		if !rep.Watertight || !rep.Manifold || rep.InconsistentEdges != 0 || rep.SignedVolume <= 0 {
			t.Fatalf("extracted shell not closed: %s", stdout)
		}
	})

	t.Run("region mask and open surface", func(t *testing.T) {
		out := filepath.Join(dir, "box.obj")
		code, stdout, stderr := runCapture(t, "maskextract", in, "-mask", "box:-2,0.4,-2..2,2,2", "-thickness", "0", "-o", out, "-json")
		if code != ExitOK {
			t.Fatalf("exit %d: %s", code, stderr)
		}
		var doc maskextractResult
		decodeOne(t, stdout, &doc)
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
			if code, _, _ := runCapture(t, append(append([]string{"maskextract"}, args...), "-o", out)...); code != ExitUsage {
				t.Fatalf("%v: exit %d, want usage", args, code)
			}
		}
		for _, args := range [][]string{
			{in, "-mask", "joint:Spine"},
			{in, "-mask", "sphere:0,-5,0,0.1"},
		} {
			code, stdout, _ := runCapture(t, append(append([]string{"maskextract"}, args...), "-o", out, "-json")...)
			var doc maskextractResult
			decodeOne(t, stdout, &doc)
			if code == ExitOK || doc.OK || doc.Error == "" {
				t.Fatalf("%v: exit %d doc %+v, want a failure", args, code, doc)
			}
		}
	})
}
