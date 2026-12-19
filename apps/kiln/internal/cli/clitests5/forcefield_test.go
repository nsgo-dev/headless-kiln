package clitests5

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

func TestForceFieldCLIWindAndBodiesFile(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	clitest2.WriteFile(t, scenePath, clitest3.RigidDropScene)
	plain := filepath.Join(dir, "plain.glb")
	none := clitest4.RunRigidbody(t, scenePath, "-frames", "24", "-o", plain)
	if none.Fields != nil {
		t.Fatalf("no -field should report no fields, got %+v", none.Fields)
	}
	flagOut := filepath.Join(dir, "flag.glb")
	doc := clitest4.RunRigidbody(t, scenePath, "-frames", "24", "-o", flagOut, "-field", "wind:direction=1,0,0,strength=6")
	if len(doc.Fields) != 1 || doc.Fields[0].Type != "wind" || doc.Fields[0].Direction != [3]float64{1, 0, 0} {
		t.Fatalf("reported fields: %+v", doc.Fields)
	}
	var crate, still [3]float64
	for _, b := range doc.Bodies {
		if b.Name == "crate" {
			crate = b.End
		}
	}
	for _, b := range none.Bodies {
		if b.Name == "crate" {
			still = b.End
		}
	}
	if crate[0]-still[0] < 0.5 {
		t.Fatalf("wind along +x should carry the crate downwind: %v without, %v with", still, crate)
	}
	// The same field written in a bodies file bakes the same file.
	bodies := clitest3.WriteRigidBodies(t, dir, "bodies: []\nfields:\n  - type: wind\n    direction: [1, 0, 0]\n    strength: 6\n")
	fileOut := filepath.Join(dir, "file.glb")
	clitest4.RunRigidbody(t, scenePath, "-frames", "24", "-o", fileOut, "-bodies", bodies)
	a, err := os.ReadFile(flagOut)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(fileOut)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("a -field and the same field in -bodies bake different files")
	}
}

func TestForceFieldCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "drop.scene.yaml")
	clitest2.WriteFile(t, scenePath, clitest3.RigidDropScene)
	soft := filepath.Join(dir, "jelly.glb")
	clitest3.WriteSoftBodyTestCube(t, soft)
	agent := clitest3.WriteTestOBJ(t, dir, "fish.obj", clitest3.InternalTestCrateOBJ)
	out := filepath.Join(dir, "o.glb")
	for _, field := range []string{"gravity:strength=1", "wind", "wind:strength=1,colour=2", "drag:strength=1", "wind:direction=1,0,strength=1"} {
		if code, _, _ := clitest1.RunCapture(t, "rigidbody", scenePath, "-o", out, "-field", field); code != clicore.ExitUsage {
			t.Errorf("rigidbody -field %q: want exit %d, got %d", field, clicore.ExitUsage, code)
		}
		if code, _, msg := clitest3.RunSoftBody(t, soft, "-o", out, "-field", field); code != clicore.ExitUsage {
			t.Errorf("softbody -field %q: exit %d, want usage error: %s", field, code, msg)
		}
		clitest1.RunBoids(t, clicore.ExitUsage, "-agent", agent, "-o", out, "-field", field)
	}
	bad := clitest3.WriteRigidBodies(t, dir, "fields:\n  - type: wind\n")
	if code, _, _ := clitest1.RunCapture(t, "rigidbody", scenePath, "-o", out, "-bodies", bad); code != clicore.ExitUsage {
		t.Errorf("rigidbody -bodies with a bad field: want exit %d, got %d", clicore.ExitUsage, code)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a usage error must not write %s", out)
	}
}

func TestForceFieldCLISoftBodyAndBoids(t *testing.T) {
	dir := t.TempDir()
	soft := filepath.Join(dir, "jelly.glb")
	clitest3.WriteSoftBodyTestCube(t, soft)
	code, sb, msg := clitest3.RunSoftBody(t, soft, "-o", filepath.Join(dir, "s.glb"), "-frames", "12", "-json", "-field", "turbulence:strength=8,seed=2")
	if code != clicore.ExitOK || len(sb.Fields) != 1 || sb.Fields[0].Size != 1 {
		t.Fatalf("softbody -field: exit %d, fields %+v: %s", code, sb.Fields, msg)
	}
	agent := clitest3.WriteTestOBJ(t, dir, "fish.obj", clitest3.InternalTestCrateOBJ)
	doc, _ := clitest1.RunBoids(t, clicore.ExitOK, "-agent", agent, "-o", filepath.Join(dir, "b.glb"), "-count", "4", "-frames", "12", "-json", "-field", "vortex:strength=3", "-field", "drag:linear=0.2")
	if len(doc.Fields) != 2 || doc.Fields[1].Type != "drag" {
		t.Fatalf("boids fields: %+v", doc.Fields)
	}
	report, err := os.ReadFile(filepath.Join(dir, "b.boids.json"))
	if err != nil || !bytes.Contains(report, []byte(`"vortex"`)) {
		t.Fatalf("the boids report should record the fields: %v %s", err, report)
	}
}
