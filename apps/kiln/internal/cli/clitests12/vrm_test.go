package clitests12

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/vrmtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// loadSprings reads the file at path with NSGo Game's glTF loader and builds its VRMC_springBone springs, as a game would.
func loadSprings(t *testing.T, path string) *anim3d.SpringBones {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	sb, err := anim3d.SpringBonesFromGLTF(doc)
	if err != nil {
		t.Fatalf("spring bones of %s: %v", path, err)
	}
	return sb
}

// TestRigSpringBones rigs the clothed figure with chains: the output carries one VRMC_springBone spring per chain, which NSGo Game loads, its hair kept out of the head and chest and its skirt out of the legs, and no joint that swings starts inside a collider; kiln mesh keeps the springs when it rewrites the model, as a LOD chain too.
func TestRigSpringBones(t *testing.T) {
	dir := t.TempDir()
	out, rr := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"), "-chains", "hair,skirt")
	if len(rr.SpringBones) == 0 {
		t.Fatal("the rig report has no springBones")
	}
	doc := clitest3.GlbDocJSON(t, out)
	if used, _ := doc["extensionsUsed"].([]any); !slices.Contains(used, any("VRMC_springBone")) {
		t.Errorf("extensionsUsed %v lacks VRMC_springBone", used)
	}
	loadSprings(t, out)
	data, _ := os.ReadFile(out)
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := gdoc.SpringBone()
	if err != nil || sb == nil || len(sb.Springs) != len(rr.Chains) {
		t.Fatalf("springs %+v (%v) for %d chains", sb, err, len(rr.Chains))
	}
	groups := map[string]bool{}
	for _, g := range sb.ColliderGroups {
		groups[g.Name] = len(g.Colliders) > 0
	}
	if !groups["Hair"] || !groups["Skirt"] {
		t.Errorf("collider groups %+v, want Hair and Skirt", sb.ColliderGroups)
	}
	for _, s := range sb.Springs {
		if len(s.Joints) != 3 || len(s.ColliderGroups) == 0 || !(s.Joints[0].Stiffness > 0) || !(s.Joints[1].HitRadius > 0) {
			t.Errorf("spring %+v", s)
		}
	}

	// The joints below each root start outside every collider of their spring, by their hit radius.
	for _, s := range sb.Springs {
		for _, j := range s.Joints[1:] {
			p := clitest3.GltfNodeWorld(t, gdoc, gdoc.Nodes[j.Node].Name)
			for _, gi := range s.ColliderGroups {
				for _, ci := range sb.ColliderGroups[gi].Colliders {
					c := sb.Colliders[ci]
					m := gdoc.Nodes[c.Node].WorldMatrix
					a := m.TransformPoint(c.Shape.Offset)
					b := a
					if c.Shape.Kind == gltf.VRMCColliderCapsule {
						b = m.TransformPoint(c.Shape.Tail)
					}
					ab := b.Sub(a)
					tt := float32(0)
					if l := ab.Dot(ab); l > 0 {
						tt = min(max(p.Sub(a).Dot(ab)/l, 0), 1)
					}
					if d := p.Sub(a.Add(ab.Scale(tt))).Len(); d < c.Shape.Radius+j.HitRadius-1e-4 {
						t.Errorf("%s starts %.4f m from %s's collider of radius %.4f", gdoc.Nodes[j.Node].Name, d, gdoc.Nodes[c.Node].Name, c.Shape.Radius)
					}
				}
			}
		}
	}

	moved := filepath.Join(dir, "moved.glb")
	code, st, stderr := clitest1.RunCapture(t, "mesh", out, "-center", "-o", moved, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mesh: exit %d\n%s\n%s", code, st, stderr)
	}
	if loadSprings(t, moved) == nil || clitest3.GlbDocJSON(t, moved)["extensions"] == nil {
		t.Error("kiln mesh drops the springs")
	}
	lods := filepath.Join(dir, "lods.glb")
	if code, st, stderr := clitest1.RunCapture(t, "mesh", out, "-lods", "1,0.5", "-o", lods, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -lods: exit %d\n%s\n%s", code, st, stderr)
	}
	if loadSprings(t, lods) == nil || clitest3.GlbDocJSON(t, lods)["extensions"] == nil {
		t.Error("kiln mesh -lods drops the springs")
	}
}

// TestVRM exports the clothed figure, rigged with chains and given ARKit and viseme shapes, as a VRM 1.0 avatar: every required human bone maps to the joint named for it, the preset expressions bind the shapes they fall back to, the springs and MToon materials are there, the arms stand level in a T-pose with the mesh following and few triangles torn, -pose rest warns that it keeps them off it, and NSGo Game loads the file and its springs.
func TestVRM(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "clothed.obj"), "-chains", "hair,skirt")
	shaped := filepath.Join(dir, "shaped.glb")
	if code, st, stderr := clitest1.RunCapture(t, "mesh", rigged, "-add-shapes", "arkit,visemes", "-o", shaped, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -add-shapes: exit %d\n%s\n%s", code, st, stderr)
	}
	out := filepath.Join(dir, "girl.vrm")
	code, st, stderr := clitest1.RunCapture(t, "vrm", shaped, "-author", "Kiln tests", "-name", "Girl", "-o", out, "-json")
	var vr clitexpack.VrmResult
	clitest1.DecodeOne(t, st, &vr)
	// The coarse fixture's armpits stretch a few of its large triangles past scene.TearStretch, which vrm reports; a torn sleeve stretches many more.
	if code != clicore.ExitOK || len(vr.Diagnostics) > 1 || (len(vr.Diagnostics) == 1 && vr.Diagnostics[0].Code != diag.CodeVRMPoseTorn) || vr.Torn > 25 {
		t.Fatalf("vrm: exit %d, %d triangles torn, diagnostics %+v\n%s", code, vr.Torn, vr.Diagnostics, stderr)
	}
	if !(vr.Turned > 20) {
		t.Errorf("turned the arms %.1f degrees, want the A-pose raised", vr.Turned)
	}
	if got := vr.Expressions["blink"]; !slices.Equal(got, []string{"eyeBlinkLeft", "eyeBlinkRight"}) {
		t.Errorf("blink binds %v", got)
	}
	if got := vr.Expressions["aa"]; !slices.Equal(got, []string{"viseme_aa"}) {
		t.Errorf("aa binds %v", got)
	}
	doc := clitest3.GlbDocJSON(t, out)
	exts := doc["extensions"].(map[string]any)
	vrm := exts["VRMC_vrm"].(map[string]any)
	if vrm["specVersion"] != "1.0" {
		t.Errorf("specVersion %v", vrm["specVersion"])
	}
	meta := vrm["meta"].(map[string]any)
	if meta["name"] != "Girl" || meta["licenseUrl"] != "https://vrm.dev/licenses/1.0/" || len(meta["authors"].([]any)) != 1 {
		t.Errorf("meta %+v", meta)
	}
	bones := vrm["humanoid"].(map[string]any)["humanBones"].(map[string]any)
	nodes := doc["nodes"].([]any)
	for _, b := range []string{"hips", "spine", "chest", "neck", "head", "leftUpperArm", "leftLowerArm", "leftHand", "rightUpperArm", "rightLowerArm", "rightHand", "leftUpperLeg", "leftLowerLeg", "leftFoot", "rightUpperLeg", "rightLowerLeg", "rightFoot"} {
		ref, ok := bones[b].(map[string]any)
		if !ok {
			t.Errorf("no human bone %s", b)
			continue
		}
		name := nodes[int(ref["node"].(float64))].(map[string]any)["name"].(string)
		if !strings.EqualFold(name, b) {
			t.Errorf("%s maps to node %s", b, name)
		}
	}
	preset := vrm["expressions"].(map[string]any)["preset"].(map[string]any)
	for _, e := range []string{"blink", "blinkLeft", "blinkRight", "happy", "angry", "sad", "surprised", "aa", "ih", "ou", "ee", "oh", "lookLeft"} {
		if _, ok := preset[e]; !ok {
			t.Errorf("no preset expression %s", e)
		}
	}
	// The VRM carries the rig's springs, the ones kiln clip bakes, not a setup of its own.
	rigSB := clitest3.GlbDocJSON(t, rigged)["extensions"].(map[string]any)["VRMC_springBone"].(map[string]any)
	sbs := exts["VRMC_springBone"].(map[string]any)["springs"].([]any)
	if len(sbs) != 13 || len(sbs) != len(rigSB["springs"].([]any)) {
		t.Errorf("%d springs, want 13 as the rig has", len(sbs))
	}
	for i, s := range sbs {
		if i >= len(rigSB["springs"].([]any)) {
			break
		}
		got, want := s.(map[string]any)["joints"].([]any)[0].(map[string]any), rigSB["springs"].([]any)[i].(map[string]any)["joints"].([]any)[0].(map[string]any)
		if got["stiffness"] != want["stiffness"] || got["hitRadius"] != want["hitRadius"] {
			t.Errorf("spring %d's root %v, the rig's %v", i, got, want)
		}
	}
	for i, m := range doc["materials"].([]any) {
		mt, ok := m.(map[string]any)["extensions"].(map[string]any)["VRMC_materials_mtoon"].(map[string]any)
		if !ok || mt["specVersion"] != "1.0" || mt["outlineWidthMode"] != "worldCoordinates" {
			t.Errorf("material %d mtoon %+v", i, mt)
		}
	}
	used := doc["extensionsUsed"].([]any)
	for _, e := range []string{"VRMC_vrm", "VRMC_springBone", "VRMC_materials_mtoon"} {
		if !slices.Contains(used, any(e)) {
			t.Errorf("extensionsUsed %v lacks %s", used, e)
		}
	}

	// T-pose: each upper and lower arm runs out along its side's X axis.
	data, _ := os.ReadFile(out)
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the VRM: %v", err)
	}
	for _, side := range []struct {
		name string
		x    float32
	}{{"Left", 1}, {"Right", -1}} {
		for _, seg := range [][2]string{{"UpperArm", "LowerArm"}, {"LowerArm", "Hand"}} {
			d := clitest3.GltfNodeWorld(t, gdoc, side.name+seg[1]).Sub(clitest3.GltfNodeWorld(t, gdoc, side.name+seg[0])).Norm()
			if d.X*side.x < 0.999 {
				t.Errorf("%s%s points %+v, want along %gX", side.name, seg[0], d, side.x)
			}
		}
	}
	if _, err := anim3d.SpringBonesFromGLTF(gdoc); err != nil {
		t.Error(err)
	}
	// The mesh follows the arms out: the T-posed model is wider than the A-posed one by most of an arm.
	asGLB := filepath.Join(dir, "girl-vrm.glb")
	if err := os.WriteFile(asGLB, data, 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := scenemesh.RestWorldBounds(clitest2.LoadRestScene(t, rigged).Built)
	after, _ := scenemesh.RestWorldBounds(clitest2.LoadRestScene(t, asGLB).Built)
	if w0, w1 := before.Size().X, after.Size().X; !(w1 > w0*1.3) || math.Abs(float64(after.Size().Y-before.Size().Y)) > 0.05 {
		t.Errorf("width %.3f -> %.3f, height %.3f -> %.3f: the mesh does not follow the arms", w0, w1, before.Size().Y, after.Size().Y)
	}

	// Keeping the A-pose warns that the rest pose is not the T-pose VRM requires.
	code, st, stderr = clitest1.RunCapture(t, "vrm", shaped, "-author", "Kiln tests", "-pose", "rest", "-o", filepath.Join(dir, "a.vrm"), "-json")
	var rest clitexpack.VrmResult
	clitest1.DecodeOne(t, st, &rest)
	if code != clicore.ExitOK || len(rest.Diagnostics) != 1 || rest.Diagnostics[0].Code != diag.CodeVRMNotTPose || rest.Turned != 0 {
		t.Errorf("vrm -pose rest: exit %d, turned %.1f, diagnostics %+v\n%s", code, rest.Turned, rest.Diagnostics, stderr)
	}

	code, _, _ = clitest1.RunCapture(t, "vrm", shaped, "-o", filepath.Join(dir, "anon.vrm"))
	if code != clicore.ExitUsage {
		t.Errorf("vrm without -author: exit %d, want a usage error", code)
	}
}

// TestImportVRMAvatar imports the VRM 1.0 and 0.x fixture avatars with kiln import, which converts each to a .glb beside it, reports its expressions, springs and colliders and warns of the material binds it leaves out, and exports the converted model with kiln vrm, which writes the same expressions, the custom one included, springs and colliders back; kiln convert writes the same .glb.
func TestImportVRMAvatar(t *testing.T) {
	for _, fx := range []struct {
		name, version string
		data          []byte
	}{{"avatar1", "1.0", vrmtest.VRM1()}, {"avatar0", "0.x", vrmtest.VRM0()}} {
		t.Run(fx.version, func(t *testing.T) {
			dir := t.TempDir()
			in := filepath.Join(dir, fx.name+".vrm")
			if err := os.WriteFile(in, fx.data, 0o644); err != nil {
				t.Fatal(err)
			}
			code, st, stderr := clitest1.RunCapture(t, "import", in, "-json")
			var ir clibakemaps.ImportResult
			clitest1.DecodeOne(t, st, &ir)
			if code != clicore.ExitOK || ir.VRM == nil || ir.Converted != in+".glb" {
				t.Fatalf("import: exit %d %+v\n%s", code, ir, stderr)
			}
			if ir.VRM.Version != fx.version || len(ir.VRM.Expressions) != len(vrmtest.Expressions) || ir.VRM.Springs != len(vrmtest.Chains) || ir.VRM.Colliders != len(vrmtest.Colliders) {
				t.Errorf("vrm report %+v", ir.VRM)
			}
			dropped := false
			for _, d := range ir.Diagnostics {
				dropped = dropped || (d.Code == diag.CodeExportAttributeDropped && strings.Contains(d.Message, "Wink_Smile"))
			}
			if !dropped {
				t.Errorf("no warning of Wink_Smile's material binds in %+v", ir.Diagnostics)
			}
			if _, err := os.Stat(ir.Scene); err != nil {
				t.Errorf("scene: %v", err)
			}

			conv := filepath.Join(dir, "converted.glb")
			if code, st, stderr := clitest1.RunCapture(t, "convert", in, "-o", conv, "-json"); code != clicore.ExitOK {
				t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
			}
			a, _ := os.ReadFile(conv)
			b, _ := os.ReadFile(ir.Converted)
			if !bytes.Equal(a, b) {
				t.Error("kiln convert and kiln import convert the .vrm differently")
			}

			out := filepath.Join(dir, "back.vrm")
			code, st, stderr = clitest1.RunCapture(t, "vrm", ir.Converted, "-author", "Kiln tests", "-o", out, "-json")
			var vr clitexpack.VrmResult
			clitest1.DecodeOne(t, st, &vr)
			if code != clicore.ExitOK {
				t.Fatalf("vrm: exit %d %+v\n%s", code, vr.Diagnostics, stderr)
			}
			if vr.Springs != len(vrmtest.Chains) || vr.Colliders != len(vrmtest.Colliders) {
				t.Errorf("vrm wrote %d springs and %d colliders", vr.Springs, vr.Colliders)
			}
			for _, e := range vrmtest.Expressions {
				if !slices.Equal(vr.Expressions[e.Name], []string{e.Name}) {
					t.Errorf("%s binds %v", e.Name, vr.Expressions[e.Name])
				}
			}
			custom := clitest3.GlbDocJSON(t, out)["extensions"].(map[string]any)["VRMC_vrm"].(map[string]any)["expressions"].(map[string]any)["custom"].(map[string]any)
			if w, ok := custom["Wink_Smile"].(map[string]any); !ok || w["isBinary"] != true {
				t.Errorf("custom expressions %v", custom)
			}
		})
	}
}
