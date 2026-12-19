package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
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
		{"rescale missing scale", []string{"pose", "rescale", rigPath}},
		{"rescale negative scale", []string{"pose", "rescale", rigPath, "-scale", "-2"}},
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

// TestPoseRescaleKeepsWalkCLI rescales the template rig's walk to centimetres and checks pose bake, which evaluates the skin, lands every vertex at exactly 100 times where it was.
func TestPoseRescaleKeepsWalkCLI(t *testing.T) {
	dir := clipRig(t)
	clipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	scaled := filepath.Join(dir, "rig.cm.glb")
	code, stdout, stderr := runCapture(t, "pose", "rescale", rig, "-scale", "100", "-o", scaled, "-json")
	if code != ExitOK {
		t.Fatalf("pose rescale: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res poseResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.Rescale == nil || res.Rescale.Skins != 1 || res.Rescale.TranslationChannels == 0 {
		t.Fatalf("unexpected rescale result %v: %s", err, stdout)
	}
	for _, at := range []float64{0, 0.37, 0.81} {
		a, b := poseBakeWorld(t, dir, rig, at), poseBakeWorld(t, dir, scaled, at)
		if len(a) == 0 || len(a) != len(b) {
			t.Fatalf("t=%g: %d vs %d baked coordinates", at, len(a), len(b))
		}
		worst := 0.0
		for i := range a {
			worst = math.Max(worst, math.Abs(float64(a[i])*100-float64(b[i])))
		}
		if worst > 1e-4*100 {
			t.Errorf("t=%g: rescaled walk off by %g cm", at, worst)
		}
	}
}

// TestPoseBakeRestKeepsWalkCLI bakes a walk frame into the template rig's rest pose and checks the walk clip survives and drives the same joints.
func TestPoseBakeRestKeepsWalkCLI(t *testing.T) {
	dir := clipRig(t)
	clipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	posePath := filepath.Join(dir, "mid.pose.yaml")
	if code, _, stderr := runCapture(t, "pose", "save", rig, "-clip", "walk", "-t", "0.3", "-o", posePath); code != ExitOK {
		t.Fatalf("pose save: exit %d\n%s", code, stderr)
	}
	baked := filepath.Join(dir, "rig.rest.glb")
	code, stdout, stderr := runCapture(t, "pose", "apply", rig, "-pose", posePath, "-bake-rest", "-o", baked, "-json")
	if code != ExitOK {
		t.Fatalf("pose apply -bake-rest: exit %d\n%s", code, stderr)
	}
	var res poseResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.Apply == nil || !slices.Contains(res.Apply.KeptClips, "walk") || res.Apply.DroppedChannels != 0 {
		t.Fatalf("unexpected bake-rest result %v: %s", err, stdout)
	}
	joints := func(path string, at float64) map[string]scenelod.BonePose {
		code, stdout, stderr := runCapture(t, "pose", "save", path, "-clip", "walk", "-t", fmt.Sprint(at), "-o", filepath.Join(dir, "probe.pose.yaml"), "-json")
		if code != ExitOK {
			t.Fatalf("pose save %s: exit %d\n%s", path, code, stderr)
		}
		var r poseResult
		if err := json.Unmarshal([]byte(stdout), &r); err != nil || r.Pose == nil {
			t.Fatalf("pose save result %v: %s", err, stdout)
		}
		return r.Pose.Bones
	}
	for _, at := range []float64{0, 0.5, 0.9} {
		a, b := joints(rig, at), joints(baked, at)
		for name, pa := range a {
			pb, ok := b[name]
			if !ok {
				t.Errorf("t=%g: bone %s missing after bake-rest", at, name)
				continue
			}
			if pa.Quaternion != nil && pb.Quaternion != nil {
				same, flipped := 0.0, 0.0
				for k := range 4 {
					same = math.Max(same, math.Abs(pa.Quaternion[k]-pb.Quaternion[k]))
					flipped = math.Max(flipped, math.Abs(pa.Quaternion[k]+pb.Quaternion[k]))
				}
				if math.Min(same, flipped) > 1e-4 {
					t.Errorf("t=%g: bone %s rotation %v, want %v", at, name, *pb.Quaternion, *pa.Quaternion)
				}
			}
			if pa.Translation != nil && pb.Translation != nil {
				for k := range 3 {
					if math.Abs(pa.Translation[k]-pb.Translation[k]) > 1e-4 {
						t.Errorf("t=%g: bone %s translation %v, want %v", at, name, *pb.Translation, *pa.Translation)
						break
					}
				}
			}
		}
	}
	// At the baked frame the new rest mesh is the posed mesh, so skinning gives the same surface.
	a, b := poseBakeWorld(t, dir, rig, 0.3), poseBakeWorld(t, dir, baked, 0.3)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("%d vs %d baked coordinates", len(a), len(b))
	}
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-4 {
			t.Fatalf("coordinate %d: %g after bake-rest, want %g", i, b[i], a[i])
		}
	}
}

// poseBakeWorld bakes clip walk of in at time at with pose bake and returns every world-space vertex coordinate.
func poseBakeWorld(t *testing.T, dir, in string, at float64) []float32 {
	t.Helper()
	out := filepath.Join(dir, fmt.Sprintf("%s.%g.static.glb", filepath.Base(in), at))
	if code, _, stderr := runCapture(t, "pose", "bake", in, "-clip", "walk", "-time", fmt.Sprint(at), "-recalc-tangents=false", "-o", out); code != ExitOK {
		t.Fatalf("pose bake %s: exit %d\n%s", in, code, stderr)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	var pos []float32
	for _, n := range doc.Nodes {
		if n.Mesh < 0 {
			continue
		}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for _, v := range p.Positions {
				w := n.WorldMatrix.TransformPoint(v)
				pos = append(pos, w.X, w.Y, w.Z)
			}
		}
	}
	return pos
}
