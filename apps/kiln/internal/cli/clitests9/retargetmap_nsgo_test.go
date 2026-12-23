package clitests9

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// writeNSGoBoneMap runs kiln retargetmap -map-out on model and returns the bone map NSGo Game's decoder reads from the file it wrote.
func writeNSGoBoneMap(t *testing.T, model, out string, args ...string) (climesh.RetargetmapResult, anim3d.BoneMap) {
	t.Helper()
	code, st, stderr := clitest1.RunCapture(t, append(append([]string{"retargetmap"}, args...), model, "-map-out", out, "-json")...)
	if code != clicore.ExitOK {
		t.Fatalf("retargetmap -map-out %s: exit %d\n%s\n%s", out, code, st, stderr)
	}
	var res climesh.RetargetmapResult
	clitest1.DecodeOne(t, st, &res)
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	m, err := anim3d.DecodeBoneMap(data)
	if err != nil {
		t.Fatalf("NSGo Game cannot read %s: %v\n%s", out, err, data)
	}
	if res.BoneMapFile != out {
		t.Errorf("boneMapFile = %q, want %q", res.BoneMapFile, out)
	}
	return res, m
}

// TestRetargetmapBoneMapCutscene writes NSGo Game bone maps for the knight and for a sculpt humanoid named, proportioned and posed differently, then plays the knight's Walk on the human through a cutscene clip whose gltfSource, sourceBoneMap and boneMap name them, in NSGo Game's own timeline player: at each seeked time every mapped human bone points the way the knight's bone points.
func TestRetargetmapBoneMapCutscene(t *testing.T) {
	dir := t.TempDir()
	knightData, err := os.ReadFile(clitest2.RetargetKnight)
	if err != nil {
		t.Fatal(err)
	}
	knight := filepath.Join(dir, "knight.gltf")
	if err := os.WriteFile(knight, knightData, 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "human.sculpt.yaml")
	if err := os.WriteFile(src, []byte(tposeHuman), 0o644); err != nil {
		t.Fatal(err)
	}
	human := filepath.Join(dir, "human.glb")
	if code, st, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", human, "-json"); code != clicore.ExitOK {
		t.Fatalf("sculpt human: exit %d\n%s\n%s", code, st, stderr)
	}

	kres, km := writeNSGoBoneMap(t, knight, filepath.Join(dir, "knight.bonemap.yaml"))
	hres, hm := writeNSGoBoneMap(t, human, filepath.Join(dir, "human.bonemap.yaml"))
	for _, c := range []struct {
		m       anim3d.BoneMap
		res     climesh.RetargetmapResult
		role    string
		bone    string
		missing []string
	}{
		{km, kres, "LeftLowerArm", "LeftLowerArm", []string{"Neck", "LeftHand", "RightHand", "LeftFoot", "RightFoot"}},
		{hm, hres, "LeftLowerArm", "lowerarm_l", []string{"LeftHand", "RightHand", "LeftFoot", "RightFoot"}},
	} {
		if c.m.Profile != anim3d.ProfileHumanoid || c.m.Bones[c.role] != c.bone {
			t.Errorf("%s: profile %q, %s = %q; want humanoid and %q", c.res.Input, c.m.Profile, c.role, c.m.Bones[c.role], c.bone)
		}
		if !slices.Equal(c.res.BoneMapMissing, c.missing) {
			t.Errorf("%s: boneMapMissingRoles = %v, want %v", c.res.Input, c.res.BoneMapMissing, c.missing)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "walk.scene.yaml"), []byte("version: 4\nname: Walk\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 1\n        posZ: 4\n        camera:\n          fov: 40\n          current: true\n      - id: hero\n        model: human.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cs, err := cutscene.Parse([]byte("version: 2\nkind: timeline\nscene: walk.scene.yaml\nlength: 800ms\ntracks:\n  - id: walk\n    kind: animation\n    target: hero\n    clips:\n      - {start: 0s, duration: 800ms, gltfClip: Walk, gltfSource: knight.gltf, sourceBoneMap: knight.bonemap.yaml, boneMap: human.bonemap.yaml}\n"))
	if err != nil {
		t.Fatal(err)
	}
	sc, ds, err := sceneclothedit1.Load(filepath.Join(dir, "walk.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load scene: %v %v", err, ds)
	}
	player, err := cutscene.NewTimelinePlayer(cs, cutscene.TimelineTarget{Scene3D: &cutscene.Scene3DTarget{Built: sc.Built, Doc: sc.Doc}, FS: os.DirFS(dir)})
	if err != nil {
		t.Fatalf("NSGo Game timeline player: %v", err)
	}
	mdl := sc.Built.Models["hero"]
	hn := map[string]int{}
	for i, n := range mdl.Doc.Nodes {
		hn[n.Name] = i
	}
	hpos := func(name string) math3d.Vec3 { return mdl.Nodes[hn[name]].WorldMatrix().TransformPoint(math3d.Vec3{}) }

	kdoc, err := gltf.LoadFS(os.DirFS(dir), "knight.gltf")
	if err != nil {
		t.Fatal(err)
	}
	kn := map[string]int{}
	for i, n := range kdoc.Nodes {
		kn[n.Name] = i
	}
	walk, err := anim3d.NewPlayer(kdoc)
	if err != nil {
		t.Fatal(err)
	}
	walk.SetLoop(false)
	if err := walk.PlayByName("Walk"); err != nil {
		t.Fatal(err)
	}
	kpos := func(name string) math3d.Vec3 { return walk.WorldTransform(kn[name]).TransformPoint(math3d.Vec3{}) }

	moved := false
	for _, at := range []time.Duration{0, 200 * time.Millisecond, 400 * time.Millisecond, 600 * time.Millisecond} {
		player.Seek(at)
		walk.Seek(at)
		for _, p := range retargetPairs {
			ds := kpos(p.srcNext).Sub(kpos(p.src)).Norm()
			dt := hpos(p.dstNext).Sub(hpos(p.dst)).Norm()
			if ang := math.Acos(math.Min(1, float64(ds.Dot(dt)))); ang > 2e-3 {
				t.Errorf("t=%v: %s points %v, the knight's %s %v (%.4f rad apart)", at, p.dst, dt, p.src, ds, ang)
			}
		}
		if hpos("lowerarm_l").Y < 1.3 {
			moved = true
		}
	}
	if !moved {
		t.Errorf("the human's T-pose arms never came down to the knight's")
	}
}

// TestRetargetmapBoneMapRename holds that -map-out with -to names the renamed model's bones, that the shoulders and toes become chains, and that a map file that is not YAML is refused.
func TestRetargetmapBoneMapRename(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "mixamo.glb")
	clitest2.WriteTestRigGLB(t, in, animcore.RigConventionMixamo, 1, 1, nil)
	res, m := writeNSGoBoneMap(t, in, filepath.Join(dir, "unreal.bonemap.yaml"), "-to", "unreal", "-o", filepath.Join(dir, "unreal.glb"))
	if len(res.BoneMapMissing) != 0 {
		t.Errorf("boneMapMissingRoles = %v, want none", res.BoneMapMissing)
	}
	for role, bone := range map[string]string{"Hips": "pelvis", "Spine": "spine_01", "Chest": "spine_03", "LeftLowerArm": "lowerarm_l", "RightFoot": "foot_r"} {
		if m.Bones[role] != bone {
			t.Errorf("%s = %q, want %q", role, m.Bones[role], bone)
		}
	}
	for chain, bone := range map[string]string{"LeftShoulder": "clavicle_l", "RightToes": "ball_r"} {
		if !slices.Equal(m.Chains[chain], []string{bone}) {
			t.Errorf("chain %s = %v, want [%s]", chain, m.Chains[chain], bone)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "retargetmap", in, "-map-out", filepath.Join(dir, "hero.json")); code != clicore.ExitUsage {
		t.Errorf("-map-out hero.json: exit %d, want usage\n%s", code, stderr)
	}
}
