package clitests6

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

// imstRig is autorig's template humanoid with a walk that travels and loops and a death that does neither.
func imstRig(t *testing.T) (dir, rig string) {
	t.Helper()
	dir = t.TempDir()
	rig, _ = clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"))
	for _, op := range []string{"walk", "death"} {
		if code, r := clitest3.ClipOn(t, rig, op, "-springs", "off"); code != clicore.ExitOK {
			t.Fatalf("clip %s: exit %d %s", op, code, r.Error)
		}
	}
	return dir, rig
}

// imstUnityClip is the clipAnimations entry of clip in a Unity fragment.
func imstUnityClip(t *testing.T, text, clip string) string {
	t.Helper()
	i := strings.Index(text, "      name: "+clip+"\n")
	if i < 0 {
		t.Fatalf("no clip %s in:\n%s", clip, text)
	}
	rest := text[i:]
	if j := strings.Index(rest, "    - serializedVersion"); j > 0 {
		rest = rest[:j]
	}
	return rest
}

type imstUnrealSeq struct {
	Name               string `json:"name"`
	Loop               *bool  `json:"loop"`
	EnableRootMotion   *bool  `json:"enable_root_motion"`
	RootMotionRootLock string `json:"root_motion_root_lock"`
	ForceRootLock      *bool  `json:"force_root_lock"`
	Interpolation      string `json:"interpolation"`
}

func imstUnreal(t *testing.T, path string) map[string]imstUnrealSeq {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Sequences []imstUnrealSeq `json:"sequences"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]imstUnrealSeq{}
	for _, s := range doc.Sequences {
		out[s.Name] = s
	}
	return out
}

func TestClipImportSettingsCLI(t *testing.T) {
	dir, rig := imstRig(t)
	r := clitest4.ImstRun(t, rig, "-engine", "unity,unreal,godot,nsgo")
	stem := strings.TrimSuffix(rig, ".glb") + ".import"
	ik := strings.TrimSuffix(rig, ".glb") + ".ikrig.unreal"
	want := []string{stem + ".unity.yaml", stem + ".unreal.json", stem + ".unreal.py", rig + ".import", rig + importsettings.Suffix}
	if wantAll := []string{want[0], want[1], want[2], ik + ".json", ik + ".py", want[3], want[4]}; strings.Join(r.Sidecars, ",") != strings.Join(wantAll, ",") {
		t.Fatalf("sidecars %v, want %v", r.Sidecars, wantAll)
	}
	want = append(want, ik+".json", ik+".py")
	if len(r.Import.Clips) != 2 || !r.Import.Clips[0].Loop || r.Import.Clips[1].Loop {
		t.Fatalf("clips %+v, want walk looping and death not", r.Import.Clips)
	}
	if rm := r.Import.Clips[0].RootMotion; rm == nil || !rm.MovesXZ || rm.MovesY || rm.Turns {
		t.Fatalf("walk root motion %+v, want travel on the ground only", rm)
	}
	if r.Import.HumanBones != len(autorig.HumanoidBones) || r.Import.RootBone != "" {
		t.Fatalf("human bones %d root %q, want %d and no ground root", r.Import.HumanBones, r.Import.RootBone, len(autorig.HumanoidBones))
	}

	raw, err := os.ReadFile(want[0])
	if err != nil {
		t.Fatal(err)
	}
	unity := string(raw)
	walk, death := imstUnityClip(t, unity, "walk"), imstUnityClip(t, unity, "death")
	for _, line := range []string{"loopTime: 1", "loopBlend: 1", "loopBlendOrientation: 1", "loopBlendPositionY: 1", "loopBlendPositionXZ: 0", "keepOriginalOrientation: 1", "keepOriginalPositionY: 1", "keepOriginalPositionXZ: 1", "cycleOffset: 0", "lastFrame: 30"} {
		if !strings.Contains(walk, "      "+line+"\n") {
			t.Errorf("walk lacks %q (loops, its travel left to root motion, its height and heading baked):\n%s", line, walk)
		}
	}
	for _, line := range []string{"loopTime: 0", "loopBlend: 0", "loopBlendPositionY: 0", "loopBlendPositionXZ: 0"} {
		if !strings.Contains(death, "      "+line+"\n") {
			t.Errorf("death lacks %q (no loop, its fall left to root motion):\n%s", line, death)
		}
	}
	// autorig names its bones as Unity's HumanBodyBones, so each maps to the human bone of its own name.
	for _, b := range autorig.HumanoidBones {
		if !strings.Contains(unity, fmt.Sprintf("    - boneName: %s\n      humanName: %s\n", b.Name, b.Name)) {
			t.Errorf("humanDescription does not map %s to itself", b.Name)
		}
	}
	for _, line := range []string{"  animationType: 3\n", "  avatarSetup: 1\n", "    globalScale: 1\n    useFileScale: 1\n", "    - name: clothed-rigged(Clone)\n      parentName: \n"} {
		if !strings.Contains(unity, line) {
			t.Errorf("unity fragment lacks %q", line)
		}
	}
	if !regexp.MustCompile(`(?m)^    - name: Hips\n      parentName: \S+\n      position: \{x: -?0(\.0\d*)?, y: 0\.\d+`).MatchString(unity) {
		t.Errorf("the skeleton has no Hips near the centre above the ground:\n%s", unity[strings.Index(unity, "    skeleton:"):])
	}

	seqs := imstUnreal(t, want[1])
	if w, d := seqs["walk"], seqs["death"]; w.Loop == nil || !*w.Loop || d.Loop == nil || *d.Loop || *w.EnableRootMotion || *w.ForceRootLock || w.Interpolation != "LINEAR" || w.RootMotionRootLock != "ANIM_FIRST_FRAME" {
		t.Fatalf("unreal sequences %+v, want walk looping, death not, and root motion off with the hips as root", seqs)
	}
	if py, _ := os.ReadFile(want[2]); !bytes.Contains(py, []byte("set_editor_property(name, convert(entry[name]))")) {
		t.Errorf("the unreal script does not set the sequences' properties")
	}

	imstIKRig(t, r, ik)

	godot, err := os.ReadFile(want[3])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(godot), "\"walk\": {\n\"settings/loop_mode\": 1\n}") || !strings.Contains(string(godot), "\"death\": {\n\"settings/loop_mode\": 0\n}") || strings.Contains(string(godot), "import_script") {
		t.Fatalf("godot .import:\n%s", godot)
	}

	f, err := importsettings.Parse(clitest1.MustRead(t, want[4]))
	if err != nil {
		t.Fatal(err)
	}
	if f.Model == nil || len(f.Model.Clips) != 2 || f.Model.Clips[0].From != "walk" || !*f.Model.Clips[0].Loop || f.Model.Clips[1].From != "death" || *f.Model.Clips[1].Loop {
		t.Fatalf("nsgo clips %+v, want walk looping and death not", f.Model)
	}

	// A second run leaves every file as it was, the Godot .import merged into rather than replaced.
	before := map[string][]byte{}
	for _, p := range want {
		before[p] = clitest1.MustRead(t, p)
	}
	clitest4.ImstRun(t, rig, "-engine", "unity,unreal,godot,nsgo")
	for _, p := range want {
		if !bytes.Equal(before[p], clitest1.MustRead(t, p)) {
			t.Errorf("%s changed on a second run", p)
		}
	}
	// A copy of the model analyses the same.
	cp := filepath.Join(dir, "copy", filepath.Base(rig))
	if err := os.MkdirAll(filepath.Dir(cp), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cp, clitest1.MustRead(t, rig), 0o644); err != nil {
		t.Fatal(err)
	}
	clitest4.ImstRun(t, cp, "-engine", "unity,unreal,godot")
	for _, p := range append(want[:4:4], want[5:]...) {
		q := filepath.Join(filepath.Dir(cp), filepath.Base(p))
		if !bytes.Equal(before[p], clitest1.MustRead(t, q)) {
			t.Errorf("%s differs from the first model's", q)
		}
	}
}

// imstIKRig checks the IK Rig sidecar written for autorig's humanoid: the mannequin's limb chains on autorig's bones, goals on hands and feet, the hips as retarget root, and the script that reads it.
func imstIKRig(t *testing.T, r clispatial.ClipResult, ik string) {
	t.Helper()
	var doc struct {
		Profile      string                                    `json:"profile"`
		RetargetRoot string                                    `json:"retarget_root"`
		TargetIKRig  string                                    `json:"target_ik_rig"`
		Chains       []struct{ Name, Start, End, Goal string } `json:"chains"`
		Goals        []struct{ Name, Bone string }             `json:"goals"`
		RestPose     struct{ Pose string }                     `json:"rest_pose"`
	}
	if err := json.Unmarshal(clitest1.MustRead(t, ik+".json"), &doc); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range doc.Chains {
		got[c.Name] = c.Start + ">" + c.End + ">" + c.Goal
	}
	for name, want := range map[string]string{"Spine": "Spine>Chest>", "Neck": "Neck>Neck>", "Head": "Head>Head>", "LeftArm": "LeftUpperArm>LeftHand>LeftHandGoal", "RightArm": "RightUpperArm>RightHand>RightHandGoal", "LeftLeg": "LeftUpperLeg>LeftFoot>LeftFootGoal", "RightLeg": "RightUpperLeg>RightFoot>RightFootGoal", "LeftClavicle": "LeftShoulder>LeftShoulder>"} {
		if got[name] != want {
			t.Errorf("chain %s %q, want %q", name, got[name], want)
		}
	}
	if len(doc.Chains) != 9 || len(doc.Goals) != 4 || doc.Profile != "humanoid" || doc.RetargetRoot != "Hips" || doc.TargetIKRig != animimport.UnrealMannequinIKRig {
		t.Errorf("IK Rig sidecar %+v: want nine chains without fingers, four goals and the hips as root, onto the mannequin", doc)
	}
	if rep := r.Import.IKRig; rep == nil || rep.Profile != "humanoid" || rep.Chains != 9 || rep.Goals != 4 || rep.RestPose != doc.RestPose.Pose || (rep.RestPose != "a-pose" && rep.RestPose != "t-pose") {
		t.Errorf("report %+v, rest pose %q", rep, doc.RestPose.Pose)
	}
	if !bytes.Equal(clitest1.MustRead(t, ik+".py"), animimport.UnrealIKRigScript()) {
		t.Error("the IK Rig script is not the one animimport embeds")
	}
}

// -ikrig-target names the IK Rig the retargeter maps onto.
func TestClipImportSettingsIKRigTarget(t *testing.T) {
	_, rig := imstRig(t)
	clitest4.ImstRun(t, rig, "-engine", "unreal", "-ikrig-target", "/Game/Rigs/IK_Other")
	if raw := clitest1.MustRead(t, strings.TrimSuffix(rig, ".glb")+".ikrig.unreal.json"); !bytes.Contains(raw, []byte(`"target_ik_rig": "/Game/Rigs/IK_Other"`)) {
		t.Fatalf("sidecar does not target the given IK Rig:\n%s", raw)
	}
	r := clitest4.ImstRun(t, rig, "-engine", "unity")
	if r.Import.IKRig != nil || len(r.Sidecars) != 1 {
		t.Errorf("unity alone wrote %v and reported IK Rig %+v", r.Sidecars, r.Import.IKRig)
	}
}

func TestClipImportSettingsGroundRoot(t *testing.T) {
	dir, rig := imstRig(t)
	x := filepath.Join(dir, "x.glb")
	if code, _, stderr := clitest1.RunCapture(t, "rootmotion", rig, "-mode", "extract", "-clip", "walk", "-o", x); code != clicore.ExitOK {
		t.Fatalf("rootmotion extract: exit %d\n%s", code, stderr)
	}
	r := clitest4.ImstRun(t, x, "-engine", "unreal,godot,unity")
	if r.Import.RootBone != "Root" || !r.Import.Clips[0].Loop || !r.Import.Clips[0].RootMotion.OnRootBone || r.Import.Clips[1].RootMotion.OnRootBone {
		t.Fatalf("report %+v, want walk still looping with its travel on Root, death's on the hips", r.Import)
	}
	seqs := imstUnreal(t, filepath.Join(dir, "x.import.unreal.json"))
	if !*seqs["walk"].EnableRootMotion || *seqs["death"].EnableRootMotion {
		t.Fatalf("unreal %+v, want root motion extracted from the walk only", seqs)
	}
	if ik := clitest1.MustRead(t, filepath.Join(dir, "x.ikrig.unreal.json")); !bytes.Contains(ik, []byte("{\n      \"name\": \"Root\",\n      \"start\": \"Root\",\n      \"end\": \"Root\"\n    }")) {
		t.Errorf("the IK Rig has no Root chain for the ground root:\n%s", ik)
	}
	gd := clitest1.MustRead(t, filepath.Join(dir, "x.import.gd"))
	if !bytes.Contains(gd, []byte(`const ROOT_BONE := "Root"`)) || !bytes.Contains(gd, []byte("root_motion_track")) {
		t.Fatalf("godot script:\n%s", gd)
	}
	if imp := clitest1.MustRead(t, x+".import"); !bytes.Contains(imp, []byte("import_script/path=\"res://x.import.gd\"\n")) {
		t.Fatalf("godot .import does not run the script:\n%s", imp)
	}
	if unity := clitest1.MustRead(t, filepath.Join(dir, "x.import.unity.yaml")); !bytes.Contains(unity, []byte("  animationType: 3\n")) {
		t.Errorf("the extracted rig is no longer a humanoid")
	}
}

func TestClipImportSettingsUsage(t *testing.T) {
	dir := t.TempDir()
	rig := filepath.Join(dir, "a.glb")
	for _, args := range [][]string{
		{"-engine", "maya"},
		{"-engine", ""},
		{"-engine", "unity", "-o", filepath.Join(dir, "x.yaml")},
		{"-engine", "unity", "-fps", "24"},
		{"-engine", "unity,godot", "-ikrig-target", "/Game/IK_X"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"clip", "import-settings", rig}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want a usage error\n%s", args, code, stderr)
		}
	}
}

func TestExportImportSidecar(t *testing.T) {
	dir := clitest4.EngxRig(t)
	sc := filepath.Join(dir, "skinned.scene.yaml")
	for _, ext := range []string{".glb", ".fbx"} {
		out := filepath.Join(dir, "out", "hero"+ext)
		engines := "unity,godot,nsgo"
		if ext == ".fbx" {
			engines = "unity,unreal"
		}
		code, stdout, stderr := clitest1.RunCapture(t, "export", sc, "-o", out, "-import-sidecar", engines, "-json")
		var r clibakemaps.ExportResult
		clitest1.DecodeOne(t, stdout, &r)
		if code != clicore.ExitOK || r.Import == nil {
			t.Fatalf("export %s -import-sidecar: exit %d %s\n%s", ext, code, r.Error, stderr)
		}
		if len(r.Import.Clips) != 1 || r.Import.Clips[0].Name != "idle" || !r.Import.Clips[0].Loop {
			t.Fatalf("%s clips %+v, want the idle looping", ext, r.Import.Clips)
		}
		unity := string(clitest1.MustRead(t, filepath.Join(dir, "out", "hero.import.unity.yaml")))
		if !strings.Contains(unity, "Kiln import settings for hero"+ext) || !strings.Contains(imstUnityClip(t, unity, "idle"), "      loopTime: 1\n") || !strings.Contains(unity, "functionName: footstep_l") {
			t.Errorf("%s unity fragment lacks the idle's loop or events:\n%s", ext, unity)
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "export", sc, "-o", filepath.Join(dir, "hero.fbx"), "-import-sidecar", "nsgo"); code != clicore.ExitUsage {
		t.Errorf("-import-sidecar nsgo on .fbx: exit %d, want a usage error", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "export", sc, "-o", filepath.Join(dir, "hero.obj"), "-import-sidecar", "unity"); code != clicore.ExitUsage {
		t.Errorf("-import-sidecar on .obj: exit %d, want a usage error", code)
	}
}
