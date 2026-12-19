package clitests11

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// ugcRule returns the rule id of rep.
func ugcRule(t *testing.T, rep authorglb.UGCReport, id string) authorglb.UGCRule {
	t.Helper()
	for _, r := range rep.Rules {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no rule %s in %+v", id, rep.Rules)
	return authorglb.UGCRule{}
}

// runUGC runs kiln ugc with args and -json and decodes its result.
func runUGC(t *testing.T, args ...string) (clirestored.UgcResult, string) {
	t.Helper()
	code, st, stderr := clitest1.RunCapture(t, append([]string{"ugc", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("ugc %v: exit %d\n%s\n%s", args, code, st, stderr)
	}
	var r clirestored.UgcResult
	clitest1.DecodeOne(t, st, &r)
	return r, st
}

// TestUGCRoblox turns kiln rig's humanoid into an R15 avatar: its joints renamed and folded into the 15 parts under Root and HumanoidRootNode, the 19 _Att meshes on their parts, written in studs, and the same file each run.
func TestUGCRoblox(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "human.obj"))
	check, _ := runUGC(t, rigged, "-platform", "roblox")
	if check.Passed || ugcRule(t, check.UGCReport, "r15_bones").Status != authorglb.UGCFail || !ugcRule(t, check.UGCReport, "r15_bones").Fixable {
		t.Fatalf("the rig passed as R15: %+v", check.Rules)
	}
	if r := ugcRule(t, check.UGCReport, "triangles_total"); r.Status != authorglb.UGCPass || r.Limit != "10742" {
		t.Errorf("triangles_total %+v", r)
	}

	out := filepath.Join(dir, "avatar.glb")
	fixed, _ := runUGC(t, rigged, "-platform", "roblox", "-fix", "-o", out)
	for from, to := range map[string]string{"Hips": "LowerTorso", "Spine": "UpperTorso", "Neck": "Head"} {
		if fixed.Renamed[from] != to {
			t.Errorf("renamed %v, want %s -> %s", fixed.Renamed, from, to)
		}
	}
	for _, f := range []string{"Head", "Chest", "LeftShoulder", "RightShoulder"} {
		if !slices.Contains(fixed.Folded, f) {
			t.Errorf("folded %v, want %s among them", fixed.Folded, f)
		}
	}
	for _, id := range []string{"r15_bones", "r15_hierarchy", "extra_bones", "attachments", "units", "size", "facing"} {
		if r := ugcRule(t, fixed.UGCReport, id); r.Status != authorglb.UGCPass {
			t.Errorf("after the fix %s is %+v", id, r)
		}
	}
	// Splitting the body into _Geo meshes and caging it are left to the artist.
	if ugcRule(t, fixed.UGCReport, "body_meshes").Status != authorglb.UGCFail || fixed.Passed {
		t.Errorf("body_meshes %+v, passed %v", ugcRule(t, fixed.UGCReport, "body_meshes"), fixed.Passed)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	parent := map[string]string{}
	mesh := map[string]bool{}
	for _, n := range doc.Nodes {
		p := ""
		if n.Parent >= 0 {
			p = doc.Nodes[n.Parent].Name
		}
		parent[n.Name] = p
		mesh[n.Name] = n.Mesh >= 0
	}
	for child, want := range map[string]string{
		"HumanoidRootNode": "Root", "LowerTorso": "HumanoidRootNode", "UpperTorso": "LowerTorso", "Head": "UpperTorso",
		"LeftUpperArm": "UpperTorso", "LeftLowerArm": "LeftUpperArm", "LeftHand": "LeftLowerArm",
		"RightUpperLeg": "LowerTorso", "RightLowerLeg": "RightUpperLeg", "RightFoot": "RightLowerLeg",
		"Hat_Att": "Head", "BodyFront_Att": "UpperTorso", "Root_Att": "LowerTorso", "LeftGrip_Att": "LeftHand", "RightFoot_Att": "RightFoot",
	} {
		if parent[child] != want {
			t.Errorf("%s is under %q, want %s", child, parent[child], want)
		}
	}
	atts := 0
	for name, m := range mesh {
		if m && len(name) > 4 && name[len(name)-4:] == "_Att" {
			atts++
		}
	}
	if atts != 19 {
		t.Errorf("%d _Att meshes, want 19", atts)
	}
	// Studs: the head's pivot, the base of the neck, stands 1/0.28 times higher than kiln rig's Neck.
	src, err := os.ReadFile(rigged)
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := gltf.Load(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	neck, head := clitest3.GltfNodeWorld(t, sdoc, "Neck"), clitest3.GltfNodeWorld(t, doc, "Head")
	if d := math.Abs(float64(head.Y) - float64(neck.Y)/0.28); d > 1e-3 {
		t.Errorf("Head at y %g, want the Neck's %g / 0.28", head.Y, neck.Y)
	}
	hat, top := clitest3.GltfNodeWorld(t, doc, "Hat_Att"), clitest3.GltfNodeWorld(t, doc, "Head")
	if hat.Y <= top.Y {
		t.Errorf("Hat_Att at y %g sits below the head's pivot %g", hat.Y, top.Y)
	}

	// The same input fixes to the same bytes and the same report.
	out2 := filepath.Join(dir, "avatar2.glb")
	runUGC(t, rigged, "-platform", "roblox", "-fix", "-o", out2)
	data2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, data2) {
		t.Error("two fixes of one model wrote different files")
	}
	_, st1 := runUGC(t, out, "-platform", "roblox")
	_, st2 := runUGC(t, out, "-platform", "roblox")
	if st1 != st2 {
		t.Error("two checks of one model reported differently")
	}
	// Fixing the fixed file again changes nothing it reports.
	if refixed, _ := runUGC(t, out, "-platform", "roblox", "-fix", "-o", filepath.Join(dir, "avatar3.glb")); len(refixed.Folded) > 0 || len(refixed.Renamed) > 0 || len(refixed.Applied) > 0 {
		t.Errorf("a second fix applied %v", refixed.Applied)
	}
}

// TestUGCVRChat ranks kiln rig's I-posed humanoid, and the fix turns it into a T-pose and gives its viseme_ shapes the vrc.v_ names VRChat's Auto Detect finds, written as FBX.
func TestUGCVRChat(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "ipose.obj"))
	shaped := filepath.Join(dir, "shaped.glb")
	if code, st, stderr := clitest1.RunCapture(t, "mesh", rigged, "-add-shapes", "visemes", "-o", shaped, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -add-shapes: exit %d\n%s\n%s", code, st, stderr)
	}
	check, _ := runUGC(t, shaped, "-platform", "vrchat")
	if check.VRChat == nil || check.VRChat.PC != authorglb.VRChatExcellent || check.VRChat.Mobile != authorglb.VRChatExcellent {
		t.Errorf("ranks %+v", check.VRChat)
	}
	if r := ugcRule(t, check.UGCReport, "pose"); r.Status != authorglb.UGCWarn || !r.Fixable {
		t.Errorf("an I-pose: %+v", r)
	}
	if r := ugcRule(t, check.UGCReport, "visemes"); r.Status != authorglb.UGCWarn || !r.Fixable || r.Value != "0 of 15" {
		t.Errorf("viseme_ shapes: %+v", r)
	}
	if r := ugcRule(t, check.UGCReport, "humanoid_bones"); r.Status != authorglb.UGCPass {
		t.Errorf("humanoid_bones %+v", r)
	}

	for _, out := range []string{filepath.Join(dir, "avatar.glb"), filepath.Join(dir, "avatar.fbx")} {
		fixed, _ := runUGC(t, shaped, "-platform", "vrchat", "-fix", "-o", out)
		for _, id := range []string{"pose", "visemes", "rank_pc", "rank_mobile"} {
			if r := ugcRule(t, fixed.UGCReport, id); r.Status != authorglb.UGCPass {
				t.Errorf("%s: after the fix %s is %+v", filepath.Base(out), id, r)
			}
		}
		// The written file reads back with the same checks.
		back, _ := runUGC(t, out, "-platform", "vrchat")
		if r := ugcRule(t, back.UGCReport, "visemes"); r.Status != authorglb.UGCPass {
			t.Errorf("%s read back: visemes %+v", filepath.Base(out), r)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "avatar.glb"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range doc.Meshes {
		names = append(names, m.TargetNames()...)
	}
	for _, v := range authorglb.VRChatVisemes {
		if !slices.Contains(names, "vrc.v_"+v) {
			t.Errorf("no vrc.v_%s among %v", v, names)
		}
	}
}

// withCageNodes returns the binary glTF at path with two more nodes drawing its first mesh node's mesh and skin, named inner and outer, as loosely named cages of a layered accessory.
func withCageNodes(t *testing.T, path, inner, outer string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	var doc map[string]any
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	rest := data[20+n:]
	nodes := doc["nodes"].([]any)
	var src map[string]any
	for _, nd := range nodes {
		if m := nd.(map[string]any); m["mesh"] != nil {
			src = m
			break
		}
	}
	scene := doc["scenes"].([]any)[0].(map[string]any)
	roots := scene["nodes"].([]any)
	for _, name := range []string{inner, outer} {
		nodes = append(nodes, map[string]any{"name": name, "mesh": src["mesh"], "skin": src["skin"]})
		roots = append(roots, float64(len(nodes)-1))
	}
	doc["nodes"], scene["nodes"] = nodes, roots
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	out := make([]byte, 20, 20+len(js)+len(rest))
	copy(out, data[:12])
	binary.LittleEndian.PutUint32(out[12:16], uint32(len(js)))
	binary.LittleEndian.PutUint32(out[16:20], 0x4E4F534A)
	out = append(append(out, js...), rest...)
	binary.LittleEndian.PutUint32(out[8:12], uint32(len(out)))
	return out
}

// TestUGCRobloxClothing names a layered accessory's loosely named cages after its render mesh, as Roblox requires, and binds it to the R15 rig.
func TestUGCRobloxClothing(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "human.obj"))
	in := filepath.Join(dir, "shirt.glb")
	if err := os.WriteFile(in, withCageNodes(t, rigged, "inner cage", "Outer_Cage"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{in, "-platform", "roblox", "-kind", "clothing", "-attachment", "BodyFrontAttachment"}
	check, _ := runUGC(t, args...)
	if r := ugcRule(t, check.UGCReport, "cages"); r.Status != authorglb.UGCFail || !r.Fixable {
		t.Errorf("cages %+v", r)
	}
	// The cages count toward no budget and are not render meshes.
	if r := ugcRule(t, check.UGCReport, "single_mesh"); r.Status != authorglb.UGCPass {
		t.Errorf("single_mesh %+v", r)
	}
	out := filepath.Join(dir, "shirt-roblox.glb")
	fixed, _ := runUGC(t, append(args, "-fix", "-o", out)...)
	for _, id := range []string{"cages", "cage_vertices", "r15_bones", "r15_hierarchy", "units"} {
		if r := ugcRule(t, fixed.UGCReport, id); r.Status != authorglb.UGCPass {
			t.Errorf("after the fix %s is %+v", id, r)
		}
	}
	if !fixed.Passed {
		t.Errorf("the fixed shirt fails: %+v", fixed.Rules)
	}
}
