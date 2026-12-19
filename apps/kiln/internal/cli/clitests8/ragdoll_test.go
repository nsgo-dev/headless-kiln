package clitests8

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestRagdollHumanoid rigs the humanoid fixture and bakes it falling onto the floor with a ragdoll fitted on the fly and with the same ragdoll read from kiln collision -ragdoll's file: both give the same bytes, the fall lands on the floor and the joints hold.
func TestRagdollHumanoid(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, clitest2.RigHuman)
	rigFile := filepath.Join(dir, "human.ragdoll.yaml")
	if code, stdout, stderr := clitest1.RunCapture(t, "collision", rigged, "-ragdoll", "-o", rigFile); code != clicore.ExitOK {
		t.Fatalf("collision -ragdoll: exit %d\n%s\n%s", code, stdout, stderr)
	}

	bake := func(name string, extra ...string) (clicore.RagdollResult, []byte) {
		t.Helper()
		out := filepath.Join(dir, name)
		args := append([]string{"ragdoll", rigged, "-ground", "0", "-duration", "1", "-seed", "2", "-impulse", "Chest:0,0,-20", "-o", out, "-json"}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		var res clicore.RagdollResult
		clitest1.DecodeOne(t, stdout, &res)
		if code != clicore.ExitOK {
			t.Fatalf("ragdoll %v: exit %d\n%s\n%s", extra, code, stdout, stderr)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return res, data
	}
	fitted, a := bake("fitted.glb")
	again, b := bake("again.glb")
	fromFile, c := bake("file.glb", "-rig", rigFile)
	if !bytes.Equal(a, b) {
		t.Error("two bakes wrote different files")
	}
	if !bytes.Equal(a, c) {
		t.Error("the fitted ragdoll and the same ragdoll read from -rig baked different files")
	}
	if again.Bake == nil || fromFile.Rig != rigFile || fitted.Rig != "" {
		t.Fatalf("reports %+v / %+v", again, fromFile)
	}
	rep := fitted.Bake
	if rep.Clip != "ragdoll" || rep.Keys != 31 || rep.Bodies < 10 || rep.Joints != rep.Bodies-1 {
		t.Fatalf("report %+v", rep)
	}
	if rep.LowestPoint < -0.03 {
		t.Errorf("a body sank to %g, below the floor at 0", rep.LowestPoint)
	}
	if rep.RootEnd[1] > rep.RootStart[1]-0.2 || rep.RootEnd[2] > rep.RootStart[2] {
		t.Errorf("root went from %v to %v, want it knocked back (-Z) and down", rep.RootStart, rep.RootEnd)
	}
	if rep.MaxJointGap > 0.02 || rep.MaxLimitExcessDeg > 3 {
		t.Errorf("joints %g m apart and %g degrees past their limits", rep.MaxJointGap, rep.MaxLimitExcessDeg)
	}
	doc, err := gltf.Load(a, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(doc.Animations, func(an gltf.Animation) bool { return an.Name == "ragdoll" }) || len(doc.Skins) == 0 {
		t.Errorf("output has clips %d and skins %d, want the ragdoll clip on the skinned model", len(doc.Animations), len(doc.Skins))
	}

	// The output already has a ragdoll clip; a second bake into it must be renamed.
	code, stdout, _ := clitest1.RunCapture(t, "ragdoll", filepath.Join(dir, "fitted.glb"), "-o", filepath.Join(dir, "twice.glb"), "-duration", "0.1", "-json")
	var res clicore.RagdollResult
	clitest1.DecodeOne(t, stdout, &res)
	if code != clicore.ExitFailed || !strings.Contains(res.Error, `already has a clip "ragdoll"`) {
		t.Errorf("bake into an existing clip name: exit %d, %q", code, res.Error)
	}
	code, stdout, _ = clitest1.RunCapture(t, "ragdoll", rigged, "-rig", rigFile, "-impulse", "Tail:1,0,0", "-o", filepath.Join(dir, "x.glb"), "-json")
	clitest1.DecodeOne(t, stdout, &res)
	if code != clicore.ExitFailed || !strings.Contains(res.Error, `impulse bone "Tail"`) {
		t.Errorf("impulse on a missing bone: exit %d, %q", code, res.Error)
	}
}

func TestRagdollUsage(t *testing.T) {
	dir := t.TempDir()
	badRig := filepath.Join(dir, "bad.ragdoll.yaml")
	if err := os.WriteFile(badRig, []byte("version: 1\nbodies: []\nextra: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	glb := filepath.Join(dir, "m.glb")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{}, "one rigged .glb"},
		{[]string{"m.obj"}, "must be a .glb"},
		{[]string{glb, "-duration", "0"}, "-duration"},
		{[]string{glb, "-fps", "0"}, "-fps"},
		{[]string{glb, "-substeps", "0"}, "-substeps"},
		{[]string{glb, "-motor", "2"}, "-motor"},
		{[]string{glb, "-from-time", "0.5"}, "-from-time needs -from-clip"},
		{[]string{glb, "-blend-in", "0.2"}, "-blend-in needs -from-clip"},
		{[]string{glb, "-from-clip", "run", "-blend-in", "5"}, "longer than -duration"},
		{[]string{glb, "-impulse", "Head"}, "bone:x,y,z"},
		{[]string{glb, "-impulse", "Head:1,2"}, "x,y,z"},
		{[]string{glb, "-ground", "low"}, "-ground"},
		{[]string{glb, "-o", "x.gltf"}, "-o must end in .glb"},
		{[]string{glb, "-clip-name", " "}, "-clip-name"},
		{[]string{glb, "-rig", badRig}, "field extra not found"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"ragdoll"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("ragdoll %v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
}
