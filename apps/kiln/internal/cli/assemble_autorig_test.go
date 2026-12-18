package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/autorig"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestAssembleAutoRig assembles autorig's test dog with autoRig, a collar that takes its skin with transferSkinFrom and a tag attached to its Head joint: the output has one skin of the quadruped's 26 joints, kiln check finds nothing wrong with it, and kiln check and kiln render read the assembly file the same way.
func TestAssembleAutoRig(t *testing.T) {
	dir := t.TempDir()
	dog, err := filepath.Abs(filepath.Join("..", "autorig", "testdata", "dog.obj"))
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "collar.sculpt.yaml"), "version: 1\nname: collar\nresolution: 32\ncolor: '#b03a2e'\nprimitives:\n  - {shape: torus, pos: [0, 0.56, 0.31], radius: 0.075, tubeRadius: 0.015, rot: [0.9, 0, 0]}\n")
	writeTestFile(t, filepath.Join(dir, "tag.sculpt.yaml"), "version: 1\nname: tag\nresolution: 24\ncolor: '#e0c040'\nprimitives:\n  - {shape: sphere, radius: 0.02}\n")
	asm := writeTestFile(t, filepath.Join(dir, "dog.assembly.yaml"), "version: 1\nname: dog\nparts:\n  - id: body\n    model: "+filepath.ToSlash(dog)+"\n    autoRig: {template: quadruped}\n  - {id: collar, sculpt: collar.sculpt.yaml, transferSkinFrom: body}\n  - {id: tag, sculpt: tag.sculpt.yaml, attachTo: Head, pos: [0, 0.1, 0]}\n")
	out := filepath.Join(dir, "dog.glb")
	code, st, stderr := runCapture(t, "assemble", asm, "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("assemble: exit %d\n%s\n%s", code, st, stderr)
	}
	var res assembleResult
	if err := json.Unmarshal([]byte(st), &res); err != nil {
		t.Fatal(err)
	}
	if diag.HasErrors(res.Diagnostics) || len(res.Diagnostics) != 0 {
		t.Errorf("diagnostics = %+v", res.Diagnostics)
	}
	if res.Skins != 1 || res.Joints != len(autorig.QuadrupedBones) || len(res.Parts) != 3 || !res.Parts[0].Skinned || !res.Parts[1].Skinned {
		t.Fatalf("skins %d, joints %d, parts %+v", res.Skins, res.Joints, res.Parts)
	}
	if ds := checkInScene(t, out); diag.HasErrors(ds) {
		t.Errorf("check of the output: %+v", ds)
	}
	_, st, _ = runCapture(t, "check", asm, "-json")
	var r result
	decodeOne(t, st, &r)
	if diag.HasErrors(r.Diagnostics) {
		t.Errorf("check of the assembly: %+v", r.Diagnostics)
	}
	if code, _, stderr := runCapture(t, "render", asm, "-shading", "weights", "-size", "64x36", "-no-cache", "-o", filepath.Join(dir, "weights.png")); code != ExitOK {
		t.Fatalf("render -shading weights: exit %d, stderr %s", code, stderr)
	}
}

// TestAssembleAutoRigErrors holds the autoRig keys to what kiln rig takes, and refuses autoRig on a part that also takes another's skin or joint.
func TestAssembleAutoRigErrors(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "box.sculpt.yaml"), "version: 1\nname: box\nresolution: 16\nprimitives:\n  - {shape: box, size: [0.2, 0.2, 0.2]}\n")
	for _, tt := range []struct{ rig, want string }{
		{"{template: biped}", "autoRig.template must be humanoid, quadruped, bird, serpent, hexapod, spider"},
		{"{up: +y, front: +y}", "autoRig.up, front"},
		{"{voxels: 8}", "autoRig.voxels must be 48 to 256"},
		{"{orient: joint}", "autoRig.orient must be world or bone"},
		{"{template: quadruped, landmarks: {crotch: [0, 1, 0]}}", "autoRig.landmarks.crotch is not a quadruped landmark"},
		{"{}\n    attachTo: a", "cannot also take transferSkinFrom or attachTo"},
	} {
		asm := writeTestFile(t, filepath.Join(dir, "x.assembly.yaml"), "version: 1\nparts:\n  - {id: a, sculpt: box.sculpt.yaml}\n  - id: b\n    sculpt: box.sculpt.yaml\n    autoRig: "+tt.rig+"\n")
		_, st, _ := runCapture(t, "assemble", asm, "-o", filepath.Join(dir, "x.glb"), "-json")
		var r result
		decodeOne(t, st, &r)
		found := false
		for _, d := range r.Diagnostics {
			found = found || strings.Contains(d.Message, tt.want)
		}
		if !found {
			t.Errorf("autoRig %s: diagnostics %+v, want %q", tt.rig, r.Diagnostics, tt.want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "x.glb")); err == nil {
		t.Error("an invalid assembly wrote its output")
	}
}
