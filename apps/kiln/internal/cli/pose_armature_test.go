package cli

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPoseArmatureEditCLI(t *testing.T) {
	dir := clipRig(t)
	rigPath := filepath.Join(dir, "rig.glb")

	// Inspect initial skeleton to get real bone names from the rig.
	code, stdout, stderr := runCapture(t, "pose", "bones", rigPath, "-json")
	if code != ExitOK {
		t.Fatalf("pose bones failed (%d): %s", code, stderr)
	}
	var bonesRes poseResult
	if err := json.Unmarshal([]byte(stdout), &bonesRes); err != nil {
		t.Fatalf("unmarshal bones: %v", err)
	}
	initialCount := bonesRes.Skeleton.Total
	if initialCount < 3 {
		t.Fatalf("expected at least 3 bones in test rig, got %d", initialCount)
	}

	// Pick a left-side bone (or first non-root bone) for add-bone + symmetrize + reparent + delete-bone.
	rootBone := bonesRes.Skeleton.Roots[0]
	var parentBone string
	for _, b := range bonesRes.Skeleton.Bones {
		if strings.Contains(b.Name, "Hand") || strings.Contains(b.Name, "Arm") {
			parentBone = b.Name
			break
		}
	}
	if parentBone == "" {
		parentBone = bonesRes.Skeleton.Bones[len(bonesRes.Skeleton.Bones)-1].Name
	}

	// 1. add-bone (add unilateral socket Weapon.L under parentBone).
	addedPath := filepath.Join(dir, "added.glb")
	code, stdout, stderr = runCapture(t, "pose", "add-bone", rigPath,
		"-name", "Weapon.L",
		"-parent", parentBone,
		"-pos", "0.1,0.05,0",
		"-rot", "0,45,0",
		"-o", addedPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose add-bone failed (%d): %s", code, stderr)
	}
	var addRes poseResult
	if err := json.Unmarshal([]byte(stdout), &addRes); err != nil {
		t.Fatalf("unmarshal add-bone: %v\n%s", err, stdout)
	}
	if !addRes.OK || addRes.AddBone == nil || addRes.AddBone.Name != "Weapon.L" || addRes.AddBone.TotalBones != initialCount+1 {
		t.Fatalf("unexpected add-bone result: %+v", addRes)
	}

	// 2. symmetrize (mirrors Weapon.L -> creates Weapon.R, or aligns existing L/R pairs).
	symPath := filepath.Join(dir, "sym.glb")
	code, stdout, stderr = runCapture(t, "pose", "symmetrize", addedPath,
		"-dir", "+to-",
		"-o", symPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose symmetrize failed (%d): %s", code, stderr)
	}
	var symRes poseResult
	if err := json.Unmarshal([]byte(stdout), &symRes); err != nil {
		t.Fatalf("unmarshal symmetrize: %v\n%s", err, stdout)
	}
	if !symRes.OK || symRes.Symmetrize == nil || symRes.Symmetrize.Dir != "+to-" {
		t.Fatalf("unexpected symmetrize result: %+v", symRes)
	}

	// 3. reparent (move Weapon.L directly under rootBone).
	reparentPath := filepath.Join(dir, "reparented.glb")
	code, stdout, stderr = runCapture(t, "pose", "reparent", addedPath,
		"-bone", "Weapon.L",
		"-parent", rootBone,
		"-o", reparentPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose reparent failed (%d): %s", code, stderr)
	}
	var repRes poseResult
	if err := json.Unmarshal([]byte(stdout), &repRes); err != nil {
		t.Fatalf("unmarshal reparent: %v\n%s", err, stdout)
	}
	if !repRes.OK || repRes.Reparent == nil || repRes.Reparent.NewParent != rootBone {
		t.Fatalf("unexpected reparent result: %+v", repRes)
	}

	// 4. delete-bone (remove Weapon.L back to initialCount).
	deletedPath := filepath.Join(dir, "deleted.glb")
	code, stdout, stderr = runCapture(t, "pose", "delete-bone", reparentPath,
		"-name", "Weapon.L",
		"-o", deletedPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose delete-bone failed (%d): %s", code, stderr)
	}
	var delRes poseResult
	if err := json.Unmarshal([]byte(stdout), &delRes); err != nil {
		t.Fatalf("unmarshal delete-bone: %v\n%s", err, stdout)
	}
	if !delRes.OK || delRes.DeleteBone == nil || delRes.DeleteBone.Deleted != "Weapon.L" || delRes.DeleteBone.TotalBones != initialCount {
		t.Fatalf("unexpected delete-bone result: %+v", delRes)
	}

	// 5. align-roll (with -axis +z).
	alignedPath := filepath.Join(dir, "aligned.glb")
	code, stdout, stderr = runCapture(t, "pose", "align-roll", deletedPath,
		"-axis", "+z",
		"-o", alignedPath,
		"-json",
	)
	if code != ExitOK {
		t.Fatalf("pose align-roll failed (%d): %s", code, stderr)
	}
	var alignRes poseResult
	if err := json.Unmarshal([]byte(stdout), &alignRes); err != nil {
		t.Fatalf("unmarshal align-roll: %v\n%s", err, stdout)
	}
	if !alignRes.OK || alignRes.AlignRoll == nil || alignRes.AlignRoll.Axis != "+z" || !slices.Contains(alignRes.AlignRoll.AlignedBones, rootBone) {
		t.Fatalf("unexpected align-roll result: %+v", alignRes)
	}
}

func TestPoseArmatureEditCLIUsageErrors(t *testing.T) {
	dir := clipRig(t)
	rigPath := filepath.Join(dir, "rig.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"add-bone missing name", []string{"pose", "add-bone", rigPath}},
		{"add-bone bad pos", []string{"pose", "add-bone", rigPath, "-name", "Sock", "-pos", "1,2"}},
		{"add-bone bad rot", []string{"pose", "add-bone", rigPath, "-name", "Sock", "-rot", "a,b,c"}},
		{"delete-bone missing name", []string{"pose", "delete-bone", rigPath}},
		{"reparent missing bone", []string{"pose", "reparent", rigPath, "-parent", "Hips"}},
		{"reparent missing parent", []string{"pose", "reparent", rigPath, "-bone", "Spine"}},
		{"symmetrize bad dir", []string{"pose", "symmetrize", rigPath, "-dir", "left"}},
		{"align-roll bad axis", []string{"pose", "align-roll", rigPath, "-axis", "+x"}},
		{"wrong flag for align-roll", []string{"pose", "align-roll", rigPath, "-dir", "+to-"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := runCapture(t, tc.args...)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %v, got %d", ExitUsage, tc.args, code)
			}
		})
	}
}
