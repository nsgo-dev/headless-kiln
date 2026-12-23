package clitests8

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestPoseSaveApplyMirrorRenameAndBonesCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rigPath := filepath.Join(dir, "rig.glb")

	// 1. kiln pose bones (text + json).
	code, stdout, stderr := clitest1.RunCapture(t, "pose", "bones", rigPath)
	if code != clicore.ExitOK {
		t.Fatalf("pose bones failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, "Skeleton (") || !strings.Contains(stdout, "Symmetry:") {
		t.Errorf("unexpected pose bones output:\n%s", stdout)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "pose", "bones", rigPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pose bones -json failed (%d): %s", code, stderr)
	}
	var bonesRes clipose.PoseResult
	if err := json.Unmarshal([]byte(stdout), &bonesRes); err != nil {
		t.Fatalf("unmarshal bones json: %v\n%s", err, stdout)
	}
	if !bonesRes.OK || bonesRes.Skeleton == nil || bonesRes.Skeleton.Total == 0 {
		t.Fatalf("unexpected bones json: %+v", bonesRes)
	}

	// 2. kiln pose save (from walk clip at -t 0.25).
	posePath := filepath.Join(dir, "walk_mid.pose.yaml")
	code, stdout, stderr = clitest1.RunCapture(t, "pose", "save", rigPath, "-clip", "walk", "-t", "0.25", "-o", posePath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pose save failed (%d): %s", code, stderr)
	}
	var saveRes clipose.PoseResult
	if err := json.Unmarshal([]byte(stdout), &saveRes); err != nil {
		t.Fatalf("unmarshal save json: %v\n%s", err, stdout)
	}
	if !saveRes.OK || saveRes.Bones == 0 || saveRes.Pose == nil || saveRes.Pose.Clip != "walk" {
		t.Fatalf("unexpected save result: %+v", saveRes)
	}
	if _, err := os.Stat(posePath); err != nil {
		t.Fatalf("pose yaml not written: %v", err)
	}

	// 3. kiln pose apply with -blend 0.5, -mirror, -as-clip.
	clippedPath := filepath.Join(dir, "mirrored_clip.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "pose", "apply", rigPath,
		"-pose", posePath,
		"-blend", "0.5",
		"-mirror",
		"-as-clip", "walk_mid_mirror",
		"-o", clippedPath,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("pose apply -as-clip failed (%d): %s", code, stderr)
	}
	var applyClipRes clipose.PoseResult
	if err := json.Unmarshal([]byte(stdout), &applyClipRes); err != nil {
		t.Fatalf("unmarshal apply clip json: %v\n%s", err, stdout)
	}
	if !applyClipRes.OK || applyClipRes.Apply == nil || !applyClipRes.Apply.Mirrored || applyClipRes.Apply.Clip != "walk_mid_mirror" {
		t.Fatalf("unexpected apply clip result: %+v", applyClipRes)
	}
	raw, err := os.ReadFile(clippedPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("reload clipped glb: %v", err)
	}
	if !slices.ContainsFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "walk_mid_mirror" }) {
		t.Fatalf("expected walk_mid_mirror clip in output glb")
	}

	// 4. kiln pose apply with -mask and -bake-rest.
	bakedPath := filepath.Join(dir, "baked.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "pose", "apply", rigPath,
		"-pose", posePath,
		"-mask", "upper_body",
		"-bake-rest",
		"-o", bakedPath,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("pose apply -bake-rest failed (%d): %s", code, stderr)
	}
	var bakeRes clipose.PoseResult
	if err := json.Unmarshal([]byte(stdout), &bakeRes); err != nil {
		t.Fatalf("unmarshal bake json: %v\n%s", err, stdout)
	}
	if !bakeRes.OK || bakeRes.Apply == nil || bakeRes.Apply.Mode != "bake-rest" || len(bakeRes.Apply.AppliedBones) == 0 {
		t.Fatalf("unexpected bake result: %+v", bakeRes)
	}

	// 5. kiln animrename -node-map renames bones exactly, swaps pairs and refuses duplicate joint names.
	renamedPath := filepath.Join(dir, "renamed.glb")
	firstBone, secondBone := bonesRes.Skeleton.Bones[0].Name, bonesRes.Skeleton.Bones[1].Name
	code, stdout, stderr = clitest1.RunCapture(t, "animrename", rigPath,
		"-node-map", firstBone+"=mixamorig:Hips",
		"-o", renamedPath,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animrename -node-map failed (%d): %s", code, stderr)
	}
	var renameRes struct {
		OK          bool `json:"ok"`
		NodeRenames []struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"nodeRenames"`
	}
	if err := json.Unmarshal([]byte(stdout), &renameRes); err != nil {
		t.Fatalf("unmarshal rename json: %v\n%s", err, stdout)
	}
	if !renameRes.OK || len(renameRes.NodeRenames) != 1 || renameRes.NodeRenames[0].From != firstBone || renameRes.NodeRenames[0].To != "mixamorig:Hips" {
		t.Fatalf("unexpected rename result: %+v", renameRes)
	}

	swappedPath := filepath.Join(dir, "swapped.glb")
	code, _, stderr = clitest1.RunCapture(t, "animrename", rigPath, "-node-map", firstBone+"="+secondBone+","+secondBone+"="+firstBone, "-o", swappedPath)
	if code != clicore.ExitOK {
		t.Fatalf("animrename -node-map swap failed (%d): %s", code, stderr)
	}
	_, stdout, _ = clitest1.RunCapture(t, "pose", "bones", swappedPath, "-json")
	var swapped clipose.PoseResult
	if err := json.Unmarshal([]byte(stdout), &swapped); err != nil {
		t.Fatalf("unmarshal swapped bones json: %v\n%s", err, stdout)
	}
	if swapped.Skeleton == nil || swapped.Skeleton.Bones[0].Name != secondBone || swapped.Skeleton.Bones[1].Name != firstBone {
		t.Fatalf("swap did not exchange %q and %q: %+v", firstBone, secondBone, swapped.Skeleton)
	}

	code, _, _ = clitest1.RunCapture(t, "animrename", rigPath, "-node-map", firstBone+"="+secondBone, "-o", filepath.Join(dir, "dup.glb"))
	if code != clicore.ExitFailed {
		t.Fatalf("animrename -node-map onto another joint's name: exit %d, want %d", code, clicore.ExitFailed)
	}
}

func TestPoseCLIUsageErrors(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rigPath := filepath.Join(dir, "rig.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing op", []string{"pose"}},
		{"unknown op", []string{"pose", "bogus", rigPath}},
		{"wrong flag for bones", []string{"pose", "bones", "-mirror", rigPath}},
		{"apply missing pose", []string{"pose", "apply", rigPath}},
		{"apply mutually exclusive", []string{"pose", "apply", rigPath, "-pose", "x.yaml", "-as-clip", "a", "-bake-rest"}},
		{"rename removed", []string{"pose", "rename", rigPath}},
		{"save t and frame", []string{"pose", "save", rigPath, "-clip", "walk", "-t", "0.1", "-frame", "2"}},
		{"bake invalid ratio", []string{"pose", rigPath, "-ratio", "1.5"}},
		{"bake negative time", []string{"pose", rigPath, "-t", "-0.1"}},
		{"bake frame 0", []string{"pose", rigPath, "-frame", "0"}},
		{"bake bad output ext", []string{"pose", rigPath, "-o", filepath.Join(dir, "out.obj")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Errorf("args %v: exit code = %d, want %d", tc.args, code, clicore.ExitUsage)
			}
		})
	}
}

func TestPoseCLIBake(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rigPath := filepath.Join(dir, "rig.glb")

	// 1. Direct shorthand: kiln pose <input.glb> -time 0.25 -ground -center-xz -o <out.glb> -json
	outTime := filepath.Join(dir, "walk_t025.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "pose", rigPath, "-clip", "walk", "-t", "0.25", "-ground", "-center-xz", "-o", outTime, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("pose bake -t failed (%d): %s", code, stderr)
	}
	var resTime clipose.PoseResult
	if err := json.Unmarshal([]byte(stdout), &resTime); err != nil {
		t.Fatalf("unmarshal bake json: %v\n%s", err, stdout)
	}
	if !resTime.OK || resTime.Op != clipose.PoseOpBake || resTime.Bake == nil {
		t.Fatalf("unexpected bake json: %+v", resTime)
	}
	if resTime.Bake.Clip != "walk" || resTime.Bake.VerticesBaked == 0 || resTime.Bake.TrianglesBaked == 0 || resTime.Bake.SkinnedPrimitives == 0 {
		t.Fatalf("unexpected bake report: %+v", resTime.Bake)
	}
	if resTime.Bake.Bounds.Min[1] < -1e-4 || resTime.Bake.Bounds.Min[1] > 1e-4 {
		t.Errorf("expected grounded minY ~= 0, got %v", resTime.Bake.Bounds.Min[1])
	}
	raw, err := os.ReadFile(outTime)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked output: %v", err)
	}
	if len(doc.Skins) != 0 || len(doc.Animations) != 0 {
		t.Errorf("expected static GLB with 0 skins and 0 animations, got %d skins, %d anims", len(doc.Skins), len(doc.Animations))
	}

	// 2. Explicit subcommand with -ratio 0.5 and text output.
	outRatio := filepath.Join(dir, "walk_r05.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "pose", "bake", rigPath, "-ratio", "0.5", "-o", outRatio)
	if code != clicore.ExitOK {
		t.Fatalf("pose bake -ratio failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, outRatio) || !strings.Contains(stdout, "verts") {
		t.Errorf("unexpected text output: %q", stdout)
	}
	if _, err := os.Stat(outRatio); err != nil {
		t.Fatalf("ratio output not written: %v", err)
	}
}
