package clitests9

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestRetargetmapInspectCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero.glb")
	mapPath := filepath.Join(dir, "retargetmap.json")
	clitest2.WriteTestRigGLB(t, inPath, animcore.RigConventionMixamo, 1.0, 1.0, []string{"Cape_01"})

	code, stdout, stderr := clitest1.RunCapture(t, "retargetmap", "-inspect", inPath, "-pair-map", mapPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("retargetmap -inspect: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var res climesh.RetargetmapResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || res.Mode != "inspect" || res.RigBoneMap == nil {
		t.Fatalf("unexpected inspect result: %+v", res)
	}
	if res.DetectedConvention != animcore.RigConventionMixamo {
		t.Errorf("detectedConvention = %q, want mixamo", res.DetectedConvention)
	}
	if res.MappedCount != 22 || res.Confidence != 1.0 {
		t.Errorf("mappedCount=%d confidence=%v, want 22 and 1.0", res.MappedCount, res.Confidence)
	}
	if len(res.UnmappedBones) != 1 || res.UnmappedBones[0] != "Cape_01" {
		t.Errorf("unmappedBones = %v, want [Cape_01]", res.UnmappedBones)
	}

	raw, err := os.ReadFile(mapPath)
	if err != nil {
		t.Fatalf("read map file: %v", err)
	}
	var saved animcore.RigBoneMap
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("decode map file: %v", err)
	}
	if saved.Bones["hips"] != "mixamorig:Hips" {
		t.Errorf("saved hips = %q, want mixamorig:Hips", saved.Bones["hips"])
	}
}

func TestRetargetmapRenameRoundTripCLI(t *testing.T) {
	dir := t.TempDir()
	mixamoPath := filepath.Join(dir, "mixamo.glb")
	unrealPath := filepath.Join(dir, "unreal.glb")
	unityPath := filepath.Join(dir, "unity.glb")
	clitest2.WriteTestRigGLB(t, mixamoPath, animcore.RigConventionMixamo, 1.0, 1.0, []string{"Weapon_R"})

	// Mixamo -> Unreal
	code, stdout, stderr := clitest1.RunCapture(t, "retargetmap", mixamoPath, "-to", "unreal", "-o", unrealPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rename to unreal: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var r1 climesh.RetargetmapResult
	clitest1.DecodeOne(t, stdout, &r1)
	if !r1.OK || r1.Rename == nil || r1.Rename.TargetConvention != animcore.RigConventionUnreal || r1.Rename.RenamedCount != 22 {
		t.Fatalf("unexpected unreal rename result: %+v", r1)
	}

	// Unreal -> Unity
	code, stdout, stderr = clitest1.RunCapture(t, "retargetmap", unrealPath, "-to", "unity", "-o", unityPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rename to unity: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var r2 climesh.RetargetmapResult
	clitest1.DecodeOne(t, stdout, &r2)
	if !r2.OK || r2.Rename == nil || r2.Rename.SourceConvention != animcore.RigConventionUnreal || r2.Rename.TargetConvention != animcore.RigConventionUnity {
		t.Fatalf("unexpected unity rename result: %+v", r2)
	}

	// Verify final Unity GLB still loads cleanly with intact mesh, skin and unmapped bone.
	raw, err := os.ReadFile(unityPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load unity glb: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 23 {
		t.Fatalf("mesh/skin damaged: meshes=%d skins=%d joints=%d", len(doc.Meshes), len(doc.Skins), len(doc.Skins[0].Joints))
	}
	bm, err := animcore.DetectRigBoneMap(doc)
	if err != nil {
		t.Fatal(err)
	}
	if bm.DetectedConvention != animcore.RigConventionUnity || bm.Bones["hips"] != "Hips" {
		t.Errorf("final rig = %+v", bm)
	}
	if len(bm.UnmappedBones) != 1 || bm.UnmappedBones[0] != "Weapon_R" {
		t.Errorf("unmapped extra bone lost: %v", bm.UnmappedBones)
	}
}

func TestRetargetmapPairMapCLI(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "mixamo.glb")
	dstPath := filepath.Join(dir, "unreal.glb")
	pairPath := filepath.Join(dir, "pair_map.json")
	clitest2.WriteTestRigGLB(t, srcPath, animcore.RigConventionMixamo, 1.0, 1.0, nil)
	clitest2.WriteTestRigGLB(t, dstPath, animcore.RigConventionUnreal, 1.2, 1.5, nil)

	code, stdout, stderr := clitest1.RunCapture(t, "retargetmap", srcPath, "-target", dstPath, "-pair-map", pairPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("retargetmap -target: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var res climesh.RetargetmapResult
	clitest1.DecodeOne(t, stdout, &res)
	if !res.OK || res.Mode != "pair" || res.PairMap == nil {
		t.Fatalf("unexpected pair result: %+v", res)
	}
	if res.PairMap.MatchedCount != 22 {
		t.Errorf("matchedCount = %d, want 22", res.PairMap.MatchedCount)
	}
	if res.PairMap.BoneMap["mixamorig:Hips"] != "pelvis" {
		t.Errorf("hips pair = %q, want pelvis", res.PairMap.BoneMap["mixamorig:Hips"])
	}
	if math.Abs(res.PairMap.ScaleRatios.LegLengthRatio-1.5) > 0.01 {
		t.Errorf("legLengthRatio = %.4f, want 1.5", res.PairMap.ScaleRatios.LegLengthRatio)
	}
	if math.Abs(res.PairMap.ScaleRatios.HipsHeightRatio-1.2) > 0.01 {
		t.Errorf("hipsHeightRatio = %.4f, want 1.2", res.PairMap.ScaleRatios.HipsHeightRatio)
	}

	raw, err := os.ReadFile(pairPath)
	if err != nil {
		t.Fatalf("read pair map: %v", err)
	}
	var saved animcore.RigPairMap
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("decode pair map: %v", err)
	}
	if saved.MatchedCount != 22 || saved.BoneMap["mixamorig:LeftFoot"] != "foot_l" {
		t.Errorf("saved pair map = %+v", saved)
	}
}

func TestRetargetmapUsageErrors(t *testing.T) {
	if code, _, _ := clitest1.RunCapture(t, "retargetmap"); code != clicore.ExitUsage {
		t.Errorf("no args: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunCapture(t, "retargetmap", "a.glb", "-to", "invalid"); code != clicore.ExitUsage {
		t.Errorf("bad -to: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunCapture(t, "retargetmap", "a.glb", "-to", "unreal", "-target", "b.glb"); code != clicore.ExitUsage {
		t.Errorf("-to + -target: exit %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunCapture(t, "retargetmap", "a.glb", "-o", "out.glb"); code != clicore.ExitUsage {
		t.Errorf("-o without -to: exit %d, want %d", code, clicore.ExitUsage)
	}
}

// TestRetargetmapVRM1ThumbsToUnity renames a rig with VRM 1.0's thumb names in UpperCamel case to Unity's: VRM 1.0's ThumbMetacarpal, ThumbProximal and ThumbDistal are Unity's ThumbProximal, ThumbIntermediate and ThumbDistal.
func TestRetargetmapVRM1ThumbsToUnity(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "vrm1.glb")
	clitest2.WriteTestRigGLB(t, in, animcore.RigConventionUnity, 1, 1, []string{"LeftThumbMetacarpal", "LeftThumbProximal", "LeftThumbDistal", "RightThumbMetacarpal", "RightThumbProximal", "RightThumbDistal"})
	code, stdout, stderr := clitest1.RunCapture(t, "retargetmap", in, "-to", "unity", "-o", filepath.Join(dir, "unity.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rename to unity: exit %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	var r climesh.RetargetmapResult
	clitest1.DecodeOne(t, stdout, &r)
	if r.Rename == nil {
		t.Fatalf("no rename in %+v", r)
	}
	got := map[string]string{}
	for _, rn := range r.Rename.Renames {
		got[rn.From] = rn.To
	}
	for _, side := range []string{"Left", "Right"} {
		for from, to := range map[string]string{"ThumbMetacarpal": "ThumbProximal", "ThumbProximal": "ThumbIntermediate"} {
			if got[side+from] != side+to {
				t.Errorf("%s%s renamed to %q, want %s%s", side, from, got[side+from], side, to)
			}
		}
		if bm := r.Rename.BoneMap; bm.Bones["thumb_distal_"+strings.ToLower(side[:1])] != side+"ThumbDistal" {
			t.Errorf("%s thumb's distal bone is %q", side, bm.Bones["thumb_distal_"+strings.ToLower(side[:1])])
		}
	}
	if len(r.Rename.BoneMap.UnmappedBones) != 0 {
		t.Errorf("unmapped bones %v", r.Rename.BoneMap.UnmappedBones)
	}
}
