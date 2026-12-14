package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func TestPoseSaveApplyMirrorRenameAndBonesCLI(t *testing.T) {
	dir := clipRig(t)
	clipRun(t, dir, "walk")
	rigPath := filepath.Join(dir, "rig.glb")

	// 1. kiln pose bones (text + json).
	code, stdout, stderr := runCapture(t, "pose", "bones", rigPath)
	if code != ExitOK {
		t.Fatalf("pose bones failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, "Skeleton (") || !strings.Contains(stdout, "Symmetry:") {
		t.Errorf("unexpected pose bones output:\n%s", stdout)
	}

	code, stdout, stderr = runCapture(t, "pose", "bones", rigPath, "-json")
	if code != ExitOK {
		t.Fatalf("pose bones -json failed (%d): %s", code, stderr)
	}
	var bonesRes poseResult
	if err := json.Unmarshal([]byte(stdout), &bonesRes); err != nil {
		t.Fatalf("unmarshal bones json: %v\n%s", err, stdout)
	}
	if !bonesRes.OK || bonesRes.Skeleton == nil || bonesRes.Skeleton.Total == 0 {
		t.Fatalf("unexpected bones json: %+v", bonesRes)
	}

	// 2. kiln pose save (from walk clip at -t 0.25).
	posePath := filepath.Join(dir, "walk_mid.pose.yaml")
	code, stdout, stderr = runCapture(t, "pose", "save", rigPath, "-clip", "walk", "-t", "0.25", "-o", posePath, "-json")
	if code != ExitOK {
		t.Fatalf("pose save failed (%d): %s", code, stderr)
	}
	var saveRes poseResult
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
	code, stdout, stderr = runCapture(t, "pose", "apply", rigPath,
		"-pose", posePath,
		"-blend", "0.5",
		"-mirror",
		"-as-clip", "walk_mid_mirror",
		"-o", clippedPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose apply -as-clip failed (%d): %s", code, stderr)
	}
	var applyClipRes poseResult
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
	code, stdout, stderr = runCapture(t, "pose", "apply", rigPath,
		"-pose", posePath,
		"-mask", "upper_body",
		"-bake-rest",
		"-o", bakedPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose apply -bake-rest failed (%d): %s", code, stderr)
	}
	var bakeRes poseResult
	if err := json.Unmarshal([]byte(stdout), &bakeRes); err != nil {
		t.Fatalf("unmarshal bake json: %v\n%s", err, stdout)
	}
	if !bakeRes.OK || bakeRes.Apply == nil || bakeRes.Apply.Mode != "bake-rest" || len(bakeRes.Apply.AppliedBones) == 0 {
		t.Fatalf("unexpected bake result: %+v", bakeRes)
	}

	// 5. kiln pose rename with -map and -preset.
	renamedPath := filepath.Join(dir, "renamed.glb")
	firstBone := bonesRes.Skeleton.Bones[0].Name
	code, stdout, stderr = runCapture(t, "pose", "rename", rigPath,
		"-map", firstBone+"=mixamorig:Hips",
		"-o", renamedPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose rename -map failed (%d): %s", code, stderr)
	}
	var renameRes poseResult
	if err := json.Unmarshal([]byte(stdout), &renameRes); err != nil {
		t.Fatalf("unmarshal rename json: %v\n%s", err, stdout)
	}
	if !renameRes.OK || renameRes.Rename == nil || len(renameRes.Rename.Renamed) != 1 || renameRes.Rename.Renamed[0].To != "mixamorig:Hips" {
		t.Fatalf("unexpected rename result: %+v", renameRes)
	}

	vrmNamedPath := filepath.Join(dir, "vrm_named.glb")
	code, stdout, stderr = runCapture(t, "pose", "rename", renamedPath,
		"-preset", "mixamo-to-vrm",
		"-o", vrmNamedPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose rename -preset failed (%d): %s", code, stderr)
	}
	var presetRes poseResult
	if err := json.Unmarshal([]byte(stdout), &presetRes); err != nil {
		t.Fatalf("unmarshal preset json: %v\n%s", err, stdout)
	}
	if !presetRes.OK || presetRes.Rename == nil || len(presetRes.Rename.Renamed) != 1 || presetRes.Rename.Renamed[0].To != "Hips" {
		t.Fatalf("unexpected preset rename result: %+v", presetRes)
	}
}

func TestPoseCLIUsageErrors(t *testing.T) {
	dir := clipRig(t)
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
		{"rename missing map and preset", []string{"pose", "rename", rigPath}},
		{"save t and frame", []string{"pose", "save", rigPath, "-clip", "walk", "-t", "0.1", "-frame", "2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := runCapture(t, tc.args...)
			if code != ExitUsage {
				t.Errorf("args %v: exit code = %d, want %d", tc.args, code, ExitUsage)
			}
		})
	}
}
