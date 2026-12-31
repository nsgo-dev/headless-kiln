package clitests15

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// movedOBJ writes the .obj at path with each vertex put through move.
func movedOBJ(t *testing.T, dir, name, path string, move func(x, y, z float64) (float64, float64, float64)) string {
	t.Helper()
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	var b strings.Builder
	sc := bufio.NewScanner(fh)
	for sc.Scan() {
		var x, y, z float64
		if n, _ := fmt.Sscanf(sc.Text(), "v %g %g %g", &x, &y, &z); n == 3 {
			x, y, z = move(x, y, z)
			fmt.Fprintf(&b, "v %g %g %g\n", x, y, z)
			continue
		}
		if f := strings.Fields(sc.Text()); len(f) > 0 && f[0] == "f" {
			// The normals no longer fit, so the faces name positions alone.
			b.WriteString("f")
			for _, c := range f[1:] {
				at, _, _ := strings.Cut(c, "/")
				b.WriteString(" " + at)
			}
			b.WriteString("\n")
		}
	}
	return clitest1.WriteTestFile(t, filepath.Join(dir, name), b.String())
}

// TestRigFrame gives kiln rig a person in centimetres and one lying along Z, as a Z-up file read Y-up does: neither is rigged, and the command each error prints rigs it.
func TestRigFrame(t *testing.T) {
	dir := t.TempDir()
	big := movedOBJ(t, dir, "big.obj", clitest2.RigHuman, func(x, y, z float64) (float64, float64, float64) { return 100 * x, 100 * y, 100 * z })
	lying := movedOBJ(t, dir, "lying.obj", clitest2.RigHuman, func(x, y, z float64) (float64, float64, float64) { return x, -z, y })
	for path, want := range map[string]string{big: "-units cm-to-m", lying: "-up +z -front -y"} {
		out := filepath.Join(dir, "out.glb")
		code, st, _ := clitest1.RunCapture(t, "rig", path, "-o", out, "-json")
		var rr clitintmask.RigResult
		clitest1.DecodeOne(t, st, &rr)
		if code == clicore.ExitOK || !clitest2.HasDiagCode(rr.Diagnostics, diag.CodeRigFitFailed) || !strings.Contains(rr.Diagnostics[len(rr.Diagnostics)-1].Fix, want) {
			t.Errorf("rig %s: exit %d, diagnostics %+v, want a fix with %s", filepath.Base(path), code, rr.Diagnostics, want)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("rig %s wrote %s", filepath.Base(path), out)
		}
	}
	metres := filepath.Join(dir, "big-m.glb")
	if code, st, stderr := clitest1.RunCapture(t, "pivot", big, "-units", "cm-to-m", "-o", metres); code != clicore.ExitOK {
		t.Fatalf("pivot: exit %d\n%s\n%s", code, st, stderr)
	}
	clitest4.RigModel(t, dir, metres)
	if _, rr := clitest4.RigModel(t, dir, lying, "-up", "+z", "-front", "-y"); !rr.Turned || len(rr.Diagnostics) != 0 {
		t.Errorf("the lying figure stood up: turned %v, diagnostics %+v", rr.Turned, rr.Diagnostics)
	}
}

// TestRigSpringsCarried binds a mesh to a rig's skeleton with skinbind and bakes a pose into the rig's rest with pose apply: both keep the springs of its skirt, each naming the joint it named before.
func TestRigSpringsCarried(t *testing.T) {
	dir := t.TempDir()
	clothed := filepath.Join("..", "character", "autorig", "testdata", "clothed.obj")
	rig, rr := clitest4.RigModel(t, dir, clothed)
	if len(rr.Chains) == 0 {
		t.Fatal("the clothed figure's skirt got no chains")
	}
	joints := func(path string) []string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		sb, err := doc.SpringBone()
		if err != nil || sb == nil {
			t.Fatalf("%s has no springs: %v", filepath.Base(path), err)
		}
		var out []string
		for _, s := range sb.Springs {
			for _, j := range s.Joints {
				out = append(out, s.Name+":"+doc.Nodes[j.Node].Name)
			}
		}
		return out
	}
	want := strings.Join(joints(rig), " ")
	bound := filepath.Join(dir, "bound.glb")
	if code, st, stderr := clitest1.RunCapture(t, "skinbind", clothed, "-rig", rig, "-o", bound); code != clicore.ExitOK {
		t.Fatalf("skinbind: exit %d\n%s\n%s", code, st, stderr)
	}
	pose := clitest1.WriteTestFile(t, filepath.Join(dir, "arms.pose.yaml"), "version: 1\nname: arms\nbones:\n  LeftUpperArm: {rotation: [0, 0, -25]}\n")
	baked := filepath.Join(dir, "baked.glb")
	if code, st, stderr := clitest1.RunCapture(t, "pose", "apply", "-pose", pose, "-bake-rest", rig, "-o", baked); code != clicore.ExitOK {
		t.Fatalf("pose apply: exit %d\n%s\n%s", code, st, stderr)
	}
	for _, path := range []string{bound, baked} {
		if got := strings.Join(joints(path), " "); got != want {
			t.Errorf("%s swings %s, want %s", filepath.Base(path), got, want)
		}
	}
}

// TestRigAutoSkirt rigs the clothed figure, whose skirt covers its thighs: it gets the chains -chains skirt gives it, and none with -chains none.
func TestRigAutoSkirt(t *testing.T) {
	dir := t.TempDir()
	clothed := filepath.Join("..", "character", "autorig", "testdata", "clothed.obj")
	_, auto := clitest4.RigModel(t, dir, clothed)
	_, asked := clitest4.RigModel(t, dir, clothed, "-chains", "skirt")
	_, none := clitest4.RigModel(t, dir, clothed, "-chains", "none")
	if len(auto.Chains) != 8 || len(auto.Bones) != len(asked.Bones) || len(asked.Chains) != 8 {
		t.Errorf("%d chains and %d bones by itself, %d and %d with -chains skirt", len(auto.Chains), len(auto.Bones), len(asked.Chains), len(asked.Bones))
	}
	if len(none.Chains) != 0 || none.SpringBones != nil {
		t.Errorf("-chains none: chains %+v", none.Chains)
	}
}
