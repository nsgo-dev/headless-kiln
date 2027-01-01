package meshfo

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// formula runs kiln meshformula on a football goal and returns its document and output.
func formula(t *testing.T, stdin string, args ...string) (meshformulaResult, string) {
	t.Helper()
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "football", "-o", in}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatal(stderr.String())
	}
	stdout.Reset()
	code := Run(append([]string{"meshformula", in, "-o", out, "-json"}, args...), strings.NewReader(stdin), &stdout, &stderr)
	var doc meshformulaResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s%s", err, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(out); (err == nil) != (code == ExitOK) || doc.OK != (code == ExitOK) {
		t.Fatalf("exit %d, ok %v, output %v", code, doc.OK, err)
	}
	return doc, doc.Error
}

func TestMeshformulaCommand(t *testing.T) {
	was, msg := formula(t, "", "y = y")
	if msg != "" || was.Changed() {
		t.Fatalf("y = y: %q, %+v", msg, was.Formulas)
	}
	size := was.BoundsMax[1] - was.BoundsMin[1]
	doc, msg := formula(t, "# twice as tall\nlet up = 2\ny = y*up\n", "-f", "-")
	if msg != "" || !doc.Changed() || math.Abs(doc.BoundsMax[1]-doc.BoundsMin[1]-2*size) > 1e-3*size {
		t.Errorf("-f -: %q, bounds %v to %v of a model %v tall", msg, doc.BoundsMin, doc.BoundsMax, size)
	}
	if doc, msg = formula(t, "", "let up = 2; y = y*up;\nx = x*up"); msg != "" || len(doc.Formulas) < 2 || math.Abs(doc.BoundsMax[1]-doc.BoundsMin[1]-2*size) > 1e-3*size || math.Abs(doc.BoundsMax[0]-2*was.BoundsMax[0]) > 1e-3*size {
		t.Errorf("several in one: %q, %+v, bounds %v to %v", msg, doc.Formulas, doc.BoundsMin, doc.BoundsMax)
	}
	if doc, msg = formula(t, "", "delete = h > 0.5"); msg != "" || doc.TrianglesOut == 0 || doc.TrianglesOut >= was.TrianglesOut {
		t.Errorf("delete: %q, %d of %d triangles left", msg, doc.TrianglesOut, was.TrianglesOut)
	}
	if doc, msg = formula(t, "", "x = x + 1", "-part", "football_post"); msg != "" || doc.Parts == 0 || doc.Parts >= was.Parts {
		t.Errorf("-part: %q, %d of %d parts", msg, doc.Parts, was.Parts)
	}
}

func TestMeshformulaErrors(t *testing.T) {
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"y = y + heigth"}, []string{"column 9", "heigth", "names: x, y, z", "slope"}},
		{[]string{"y = y +"}, []string{"column"}},
		{[]string{"q = 1"}, []string{"\"q\"", "delete", "_MASK"}},
		{[]string{"y"}, []string{"="}},
		{[]string{"y = dist"}, []string{"-to"}},
		{[]string{"weight:Head = h"}, []string{"no skin", "rig"}},
		{[]string{"y = y + 1", "-part", "nothing"}, []string{"nothing", "football_post"}},
		{[]string{"y = y + 1", "-on", "edge"}, []string{"vertex", "corner", "face"}},
		{[]string{"y = y + 1", "-where", "slop < 3"}, []string{"column 1", "slop", "slope"}},
		{nil, []string{"at least one formula"}},
	} {
		doc, msg := formula(t, "", c.args...)
		if doc.OK {
			t.Errorf("%q worked", c.args)
		}
		for _, w := range c.want {
			if !strings.Contains(msg, w) {
				t.Errorf("%q: the error lacks %q: %s", c.args, w, msg)
			}
		}
	}
}
