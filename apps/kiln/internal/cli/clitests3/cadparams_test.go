package clitests3

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// boltCAD is a bolt whose length is a param that a computed param follows.
const boltCAD = `version: 1
units: mm
params:
  len: 20
  half: len / 2
parts:
  - name: shank
    primitive: cylinder
    radius: 2
    height: len
    pos: [0, half, 0]
`

func writeBolt(t *testing.T) (dir, path string) {
	t.Helper()
	dir = t.TempDir()
	path = filepath.Join(dir, "bolt.cad.yaml")
	if err := os.WriteFile(path, []byte(boltCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func TestCADParamChangesBounds(t *testing.T) {
	dir, path := writeBolt(t)
	height := func(args ...string) float64 {
		t.Helper()
		code, out, stderr := clitest1.RunCapture(t, append([]string{"cad", path, "-json", "-o", filepath.Join(dir, "bolt.glb")}, args...)...)
		var doc clicore.CadResult
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("exit %d, %v: %s %s", code, err, out, stderr)
		}
		if code != 0 || doc.Bounds == nil {
			t.Fatalf("exit %d: %s", code, out)
		}
		if math.Abs(doc.Bounds.Min[1]) > 1e-6 {
			t.Fatalf("min y %v, want 0: half did not follow len", doc.Bounds.Min[1])
		}
		return doc.Bounds.Max[1] - doc.Bounds.Min[1]
	}
	if h := height(); math.Abs(h-0.020) > 1e-6 {
		t.Fatalf("default height %v m, want 0.020", h)
	}
	if h := height("-param", "len=40"); math.Abs(h-0.040) > 1e-6 {
		t.Fatalf("-param len=40 height %v m, want 0.040", h)
	}

	// inspect, check and draw build the same overridden model.
	code, out, _ := clitest1.RunCapture(t, "inspect", path, "-json", "-param", "len=40")
	var ins cliassemble3.InspectResult
	if err := json.Unmarshal([]byte(out), &ins); err != nil || code != 0 || ins.Scene.WorldBounds == nil {
		t.Fatalf("inspect exit %d, %v: %s", code, err, out)
	}
	if h := ins.Scene.WorldBounds.Max[1] - ins.Scene.WorldBounds.Min[1]; math.Abs(h-0.040) > 1e-4 {
		t.Fatalf("inspect -param len=40 height %v m, want 0.040", h)
	}
	if code, out, _ := clitest1.RunCapture(t, "check", path, "-json", "-param", "len=40"); code != 0 {
		t.Fatalf("check exit %d: %s", code, out)
	}
	code, out, _ = clitest1.RunCapture(t, "draw", path, "-json", "-o", filepath.Join(dir, "bolt.svg"), "-param", "len=40")
	var dr struct {
		Dimensions []string `json:"dimensions"`
	}
	if err := json.Unmarshal([]byte(out), &dr); err != nil || code != 0 || !slices.Contains(dr.Dimensions, "40") {
		t.Fatalf("draw exit %d, %v: dimensions %v, want 40", code, err, dr.Dimensions)
	}
}

func TestCADParamRender(t *testing.T) {
	dir, path := writeBolt(t)
	for _, cmd := range [][]string{
		{"render", path, "-size", "32x18", "-o", filepath.Join(dir, "bolt.png")},
		{"views", path, "-size", "32x18", "-views", "front", "-o", filepath.Join(dir, "views.png")},
		{"check", path, "-max-tris", "100000"},
	} {
		code, out, stderr := clitest1.RunCapture(t, append(cmd, "-json", "-param", "len=40")...)
		if code != 0 {
			t.Errorf("%s -param len=40: exit %d: %s %s", cmd[0], code, out, stderr)
		}
		code, out, _ = clitest1.RunCapture(t, append(cmd, "-json", "-param", "lenght=40")...)
		if code == 0 || !strings.Contains(out, `unknown CAD parameter \"lenght\"`) {
			t.Errorf("%s -param lenght=40: exit %d, want the unknown param reported: %s", cmd[0], code, out)
		}
	}
}

func TestCADParamErrors(t *testing.T) {
	_, path := writeBolt(t)
	code, out, _ := clitest1.RunCapture(t, "cad", path, "-json", "-param", "lenght=40")
	var doc clicore.JSONResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if code == 0 || len(doc.Diagnostics) != 1 {
		t.Fatalf("exit %d: %s", code, out)
	}
	d := doc.Diagnostics[0]
	if d.Code != diag.CodeSchema || d.File != path || !strings.Contains(d.Message, `"lenght"`) || !strings.Contains(d.Fix, "len, half") {
		t.Fatalf("diagnostic %+v", d)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"cad", path, "-param", "len"}, "want name=value"},
		{[]string{"cad", path, "-param", "len=long"}, "finite number"},
		{[]string{"cad", path, "-param", "len=1", "-param", "len=2"}, "set twice"},
		{[]string{"inspect", "../../examples/pelican/pelican.scene.yaml", "-param", "len=1"}, "is not one"},
		{[]string{"render", "../../examples/pelican/pelican.scene.yaml", "-param", "len=1"}, "is not one"},
		{[]string{"turntable", "../../examples/pelican/pelican.scene.yaml", "-param", "len=1"}, "is not one"},
	} {
		code, _, stderr := clitest1.RunCapture(t, tc.args...)
		if code != 2 || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
}

func TestAssemblyPartParams(t *testing.T) {
	dir, _ := writeBolt(t)
	asmPath := filepath.Join(dir, "bolts.assembly.yaml")
	write := func(src string) {
		t.Helper()
		if err := os.WriteFile(asmPath, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`version: 1
parts:
  - id: short
    cad: bolt.cad.yaml
  - id: long
    cad: bolt.cad.yaml
    pos: [0.01, 0, 0]
    params: { len: 40 }
`)
	sc, ds, _, err := clispatial.LoadModelFile(asmPath, clicore.ModelVars{})
	if err != nil || sc == nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	for id, want := range map[string]float64{"short": 0.020, "long": 0.040} {
		b, ok, err := scenecore8.TargetBounds(sc.Built, id)
		if err != nil || !ok {
			t.Fatalf("%s bounds: %v", id, err)
		}
		if h := float64(b.Max.Y - b.Min.Y); math.Abs(h-want) > 1e-4 {
			t.Errorf("%s height %v m, want %v", id, h, want)
		}
	}
	if code, out, _ := clitest1.RunCapture(t, "assemble", asmPath, "-json", "-o", filepath.Join(dir, "bolts.glb")); code != 0 {
		t.Fatalf("assemble exit %d: %s", code, out)
	}
	if _, kds, err := kiln.LoadAsset(asmPath, kiln.AssetOptions{}); err != nil || len(kds) > 0 && kds[0].Severity == "error" {
		t.Fatalf("LoadAsset: %v %v", err, kds)
	}

	write(`version: 1
parts:
  - id: long
    cad: bolt.cad.yaml
    params:
      lenght: 40
`)
	code, out, _ := clitest1.RunCapture(t, "assemble", asmPath, "-json", "-o", filepath.Join(dir, "bolts.glb"))
	var doc clicore.JSONResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if code == 0 || len(doc.Diagnostics) != 1 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if d := doc.Diagnostics[0]; d.File != asmPath || d.Field != "parts[0].params.lenght" || d.Line != 6 {
		t.Fatalf("diagnostic %+v, want parts[0].params.lenght on line 6 of the assembly", d)
	}

	write(`version: 1
parts:
  - id: box
    model: box.glb
    params: { len: 40 }
`)
	if code, out, _ := clitest1.RunCapture(t, "assemble", asmPath, "-json"); code == 0 || !strings.Contains(out, "params is only supported on cad and sculpt parts") {
		t.Fatalf("exit %d: %s", code, out)
	}
}
