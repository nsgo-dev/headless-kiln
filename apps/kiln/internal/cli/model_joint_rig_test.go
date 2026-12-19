package cli

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
)

// writeRigGLB exports the envelope-skinned scene of TestSkinnedAndPBRGLBExportCLI to dir/rig.glb: a glTF skin whose joints are the nodes j_root, j_mid and j_tip, chained 0.5 m apart up from y = 0.1.
func writeRigGLB(t *testing.T, dir string) string {
	t.Helper()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	glb := filepath.Join(dir, "rig.glb")
	if code, stdout, stderr := runCapture(t, "export", writeSkinnedPBRScene(t, src), "-o", glb, "-json"); code != ExitOK {
		t.Fatalf("export rig: exit %d\n%s\n%s", code, stdout, stderr)
	}
	return glb
}

// heroScene places rig.glb as the object hero at x = 1, with a goal for its arm.
const heroScene = `version: 4
name: Hero
layers:
  - name: stage
    objects:
      - id: view
        "y": 1
        posZ: 4
        camera:
          fov: 45
          current: true
      - id: key
        "y": 5
        rotX: -0.7
        light:
          kind: directional
      - id: hero
        x: 1
        model: rig.glb
      - id: goal
        x: 1.6
        "y": 0.7
`

// heroCutscene bends hero's skeleton toward goal with an ik track on its glTF joints, easing in over the first half second, and wiggles the tip joint with an animation clip.
const heroCutscene = `version: 2
kind: timeline
scene: hero.scene.yaml
length: 1s
tracks:
  - id: arm
    kind: ik
    upper: hero/j_root
    lower: hero/j_mid
    end: hero/j_tip
    clips:
      - {start: 0s, duration: 1s, easeIn: 500ms, target: goal, pole: [1, 0.6, 1]}
  - id: wiggle
    kind: animation
    target: hero/j_tip
    clips:
      - {start: 0s, duration: 1s, animation: wiggle.animation.yaml}
`

func writeHero(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeRigGLB(t, dir)
	files := map[string]string{
		"hero.scene.yaml":       heroScene,
		"pose.cutscene.yaml":    heroCutscene,
		"wiggle.animation.yaml": "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: rotZ\n    keys: [{time: 0, value: 0}, {time: 1, value: 0.3}]\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func codesOf(ds []diag.Diagnostic) map[string]int {
	out := map[string]int{}
	for _, d := range ds {
		out[d.Code]++
	}
	return out
}

func TestModelJointIKCheck(t *testing.T) {
	dir := writeHero(t)
	code, stdout, stderr := runCapture(t, "check", filepath.Join(dir, "hero.scene.yaml"), "-anim", filepath.Join(dir, "pose.cutscene.yaml"), "-json")
	var doc checkResult
	decodeOne(t, stdout, &doc)
	if code != ExitOK {
		t.Fatalf("check: exit %d, stderr %s, diagnostics %+v", code, stderr, doc.Diagnostics)
	}
	for _, d := range doc.Diagnostics {
		if d.Severity != diag.Info {
			t.Errorf("unexpected %s", d.String())
		}
	}
}

func TestModelJointIKInspect(t *testing.T) {
	dir := writeHero(t)
	scenePath, cut := filepath.Join(dir, "hero.scene.yaml"), filepath.Join(dir, "pose.cutscene.yaml")
	inspectAt := func(frame string) inspectResult {
		t.Helper()
		code, stdout, stderr := runCapture(t, "inspect", scenePath, "-anim", cut, "-frame", frame, "-track", "hero/j_tip", "-nodes", "-json")
		if code != ExitOK {
			t.Fatalf("inspect -frame %s: exit %d\n%s\n%s", frame, code, stdout, stderr)
		}
		var doc inspectResult
		decodeOne(t, stdout, &doc)
		return doc
	}
	first, last := inspectAt("1"), inspectAt("12")

	// The tip starts at its rest place, 1 m above hero's root joint, and ends at the goal once the ik clip has eased in.
	pts := first.Tracks["hero/j_tip"]
	if len(pts) != 12 {
		t.Fatalf("track hero/j_tip has %d frames, want 12: %+v", len(pts), first.Tracks)
	}
	goal := scenecore2.Vec{1.6, 0.7, 0}
	dist := func(a, b scenecore2.Vec) float64 {
		return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
	}
	if d := dist(pts[0], scenecore2.Vec{1, 1.1, 0}); d > 1e-3 {
		t.Errorf("frame 1 tip at %v, want its rest place [1 1.1 0]", pts[0])
	}
	if d := dist(pts[11], goal); d > 1e-3 {
		t.Errorf("frame 12 tip at %v, %.4g m from the goal %v", pts[11], d, goal)
	}
	if len(first.Animation.IK) != 1 || first.Animation.IK[0].Frames == 0 || first.Animation.IK[0].MaxError > 1e-3 {
		t.Errorf("ik stats = %+v, want one solved clip", first.Animation.IK)
	}

	// The skinned body follows its joints, so hero's bounds move between the frames.
	aabb := func(doc inspectResult) scenecore4.Box {
		for _, n := range doc.Nodes {
			if n.ID == "hero" && n.SubtreeAABB != nil {
				return *n.SubtreeAABB
			}
		}
		t.Fatalf("no bounds for hero in %+v", doc.Nodes)
		return scenecore4.Box{}
	}
	b1, b12 := aabb(first), aabb(last)
	if b1 == b12 {
		t.Errorf("hero's bounds %v do not change while its skeleton bends", b1)
	}
	if b12.Max[0] <= b1.Max[0]+0.2 {
		t.Errorf("hero's bounds reach x %.4g at frame 12 and %.4g at frame 1; the arm bends toward the goal at x 1.6", b12.Max[0], b1.Max[0])
	}
	if *first.Scene.WorldBounds == *last.Scene.WorldBounds {
		t.Errorf("scene bounds %v do not follow the pose", *first.Scene.WorldBounds)
	}
}

func TestModelJointTypo(t *testing.T) {
	dir := writeHero(t)
	typo := strings.Replace(heroCutscene, "end: hero/j_tip", "end: hero/j_tpi", 1)
	if err := os.WriteFile(filepath.Join(dir, "typo.cutscene.yaml"), []byte(typo), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runCapture(t, "check", filepath.Join(dir, "hero.scene.yaml"), "-anim", filepath.Join(dir, "typo.cutscene.yaml"), "-json")
	if code != ExitFailed {
		t.Fatalf("check of a typo: exit %d, want %d", code, ExitFailed)
	}
	var doc checkResult
	decodeOne(t, stdout, &doc)
	found := false
	for _, d := range doc.Diagnostics {
		if d.Code != diag.CodeAnimNodeMissing {
			continue
		}
		found = true
		if d.Object != "hero/j_tpi" || d.Field != "tracks[0].end" || !strings.Contains(d.Message, `no glTF node named "j_tpi"`) {
			t.Errorf("anim-node-missing = %+v", d)
		}
		if !strings.Contains(d.Fix, `the nearest node is "hero/j_tip"`) || !strings.Contains(d.Fix, "hero/j_root, hero/j_mid, hero/j_tip") {
			t.Errorf("anim-node-missing fix %q does not list the joints", d.Fix)
		}
	}
	if !found {
		t.Errorf("no anim-node-missing in %+v", doc.Diagnostics)
	}
}

func TestModelJointExportAnim(t *testing.T) {
	dir := writeHero(t)
	out := filepath.Join(dir, "posed.glb")
	if code, stdout, stderr := runCapture(t, "export", filepath.Join(dir, "hero.scene.yaml"), "-anim", filepath.Join(dir, "pose.cutscene.yaml"), "-fps", "10", "-o", out, "-json"); code != ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	doc, err := gltf.LoadFS(os.DirFS(dir), "posed.glb")
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 {
		t.Fatalf("animations = %d, want 1", len(doc.Animations))
	}
	rotated := map[string]bool{}
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path == gltf.PathRotation && ch.TargetNode >= 0 {
			rotated[doc.Nodes[ch.TargetNode].Name] = true
		}
	}
	for _, j := range []string{"j_root", "j_mid", "j_tip"} {
		if !rotated[j] {
			t.Errorf("no rotation channel on joint %s; rotated nodes %v", j, rotated)
		}
	}
}

func TestInspectSkins(t *testing.T) {
	dir := writeHero(t)
	code, stdout, stderr := runCapture(t, "inspect", filepath.Join(dir, "hero.scene.yaml"), "-skins", "-json")
	if code != ExitOK {
		t.Fatalf("inspect -skins: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc inspectResult
	decodeOne(t, stdout, &doc)
	if n := codesOf(doc.Diagnostics)[diag.CodeSkinWeightsInvalid]; n != 0 {
		t.Errorf("%d skin-weights-invalid on a clean rig: %+v", n, doc.Diagnostics)
	}
	if len(doc.Skins) != 1 {
		t.Fatalf("skins = %+v, want hero's one", doc.Skins)
	}
	sk := doc.Skins[0]
	if sk.Object != "hero" || sk.WorldSpace || sk.Parts == 0 || sk.Vertices == 0 || sk.MaxInfluences < 1 || sk.MaxInfluences > 4 || sk.Weights != (scenecore3.SkinWeightLog{}) {
		t.Errorf("skin = %+v", sk)
	}
	wantIDs := []string{"hero/j_root", "hero/j_mid", "hero/j_tip"}
	share := 0.0
	for i, j := range sk.Joints {
		if i >= len(wantIDs) || j.ID != wantIDs[i] || j.Name != strings.TrimPrefix(wantIDs[i], "hero/") || j.Parent != i-1 {
			t.Errorf("joint %d = %+v", i, j)
		}
		// Joint i rests at x 1 (hero's place), y 0.1 + 0.5 i.
		if want := (scenecore2.Vec{1, 0.1 + 0.5*float64(i), 0}); math.Abs(j.RestPos[0]-want[0]) > 1e-3 || math.Abs(j.RestPos[1]-want[1]) > 1e-3 || math.Abs(j.RestPos[2]) > 1e-3 {
			t.Errorf("joint %s rests at %v, want %v", j.ID, j.RestPos, want)
		}
		share += j.WeightShare
	}
	if len(sk.Joints) != 3 || math.Abs(share-1) > 1e-3 {
		t.Errorf("joints %d with weight shares summing to %v, want 3 summing to 1", len(sk.Joints), share)
	}

	// The text form lists one line per skin and one per joint.
	_, text, _ := runCapture(t, "inspect", filepath.Join(dir, "hero.scene.yaml"), "-skins")
	if !strings.Contains(text, "skin hero ") || !strings.Contains(text, "  joint 2 hero/j_tip: parent 1, rest [1, 1.1, 0]") {
		t.Errorf("inspect -skins text:\n%s", text)
	}
}

// halveWeights rewrites the WEIGHTS_0 floats of the first primitive of a GLB in place, halving each, so no vertex's weights sum to 1.
func halveWeights(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jsonLen := int(binary.LittleEndian.Uint32(data[12:]))
	var doc struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			BufferView int `json:"bufferView"`
			ByteOffset int `json:"byteOffset"`
			Count      int `json:"count"`
		} `json:"accessors"`
		BufferViews []struct {
			ByteOffset int `json:"byteOffset"`
		} `json:"bufferViews"`
	}
	if err := json.Unmarshal(data[20:20+jsonLen], &doc); err != nil {
		t.Fatal(err)
	}
	acc := doc.Accessors[doc.Meshes[0].Primitives[0].Attributes["WEIGHTS_0"]]
	bin := data[20+jsonLen+8:]
	start := doc.BufferViews[acc.BufferView].ByteOffset + acc.ByteOffset
	for i := range acc.Count * 4 {
		at := start + 4*i
		f := math.Float32frombits(binary.LittleEndian.Uint32(bin[at:]))
		binary.LittleEndian.PutUint32(bin[at:], math.Float32bits(f/2))
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkinWeightsInvalid(t *testing.T) {
	dir := writeHero(t)
	halveWeights(t, filepath.Join(dir, "rig.glb"))
	code, stdout, _ := runCapture(t, "check", filepath.Join(dir, "hero.scene.yaml"), "-json")
	if code != ExitFailed {
		t.Fatalf("check of unnormalised weights: exit %d, want %d\n%s", code, ExitFailed, stdout)
	}
	var doc checkResult
	decodeOne(t, stdout, &doc)
	found := false
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeSkinWeightsInvalid {
			found = true
			if d.Object != "hero" || d.Severity != diag.Error || d.Field == "" || !strings.Contains(d.Message, "not summing to 1") || !strings.Contains(d.Message, "vertex 0") {
				t.Errorf("skin-weights-invalid = %+v", d)
			}
		}
	}
	if !found {
		t.Errorf("no skin-weights-invalid in %+v", doc.Diagnostics)
	}
}

// TestEnvelopeSkinBoundsNotDoubled holds the bounds of an envelope-skinned object away from the origin to its rest vertices, which are world positions already: measuring them through the object's node again would move them up by the object's height.
func TestEnvelopeSkinBoundsNotDoubled(t *testing.T) {
	dir := t.TempDir()
	code, stdout, stderr := runCapture(t, "inspect", writeSkinnedPBRScene(t, dir), "-nodes", "-json")
	if code != ExitOK {
		t.Fatalf("inspect: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc inspectResult
	decodeOne(t, stdout, &doc)
	for _, n := range doc.Nodes {
		if n.ID != "body" {
			continue
		}
		// body sits at y 0.6 with a 2 m capsule, so it spans y -0.4 to 1.6; doubled it would span 0.2 to 2.2.
		if n.AABB == nil || math.Abs(n.AABB.Min[1]+0.4) > 1e-3 || math.Abs(n.AABB.Max[1]-1.6) > 1e-3 {
			t.Errorf("body bounds = %+v, want y from -0.4 to 1.6", n.AABB)
		}
		return
	}
	t.Fatalf("no body node in %+v", doc.Nodes)
}

// TestModelJointSpring checks that spring tracks on glTF joints pass check whether the tip's parent is the root or a joint further down, which NSGo Game's player walks through by node path.
func TestModelJointSpring(t *testing.T) {
	dir := writeHero(t)
	spring := func(root, tip string) string {
		return "version: 2\nkind: timeline\nscene: hero.scene.yaml\nlength: 1s\ntracks:\n  - id: tail\n    kind: spring\n    root: " + root + "\n    tip: " + tip + "\n    spring: {stiffness: 1.5, drag: 0.4, gravity: [0, -1, 0]}\n    clips:\n      - {start: 0s, duration: 1s}\n"
	}
	for _, tc := range []struct{ name, root, tip string }{
		{"direct parent", "hero/j_mid", "hero/j_tip"},
		{"through a joint", "hero/j_root", "hero/j_tip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, "spring.cutscene.yaml")
			if err := os.WriteFile(path, []byte(spring(tc.root, tc.tip)), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, _ := runCapture(t, "check", filepath.Join(dir, "hero.scene.yaml"), "-anim", path, "-json")
			var doc checkResult
			decodeOne(t, stdout, &doc)
			var errs []diag.Diagnostic
			for _, d := range doc.Diagnostics {
				if d.Severity == diag.Error {
					errs = append(errs, d)
				}
			}
			if code != ExitOK || len(errs) > 0 {
				t.Fatalf("exit %d, errors %+v", code, errs)
			}
		})
	}
}

// TestModelJointRender renders the first and last frame of the ik pose: the skinned body follows the joints kiln poses, so the pixels differ.
func TestModelJointRender(t *testing.T) {
	dir := writeHero(t)
	var imgs [][]byte
	for _, frame := range []string{"1", "12"} {
		out := filepath.Join(dir, "frame"+frame+".png")
		if code, stdout, stderr := runCapture(t, "render", filepath.Join(dir, "hero.scene.yaml"), "-anim", filepath.Join(dir, "pose.cutscene.yaml"), "-frame", frame, "-size", "64x36", "-o", out, "-json"); code != ExitOK {
			t.Fatalf("render -frame %s: exit %d\n%s\n%s", frame, code, stdout, stderr)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		imgs = append(imgs, data)
	}
	if string(imgs[0]) == string(imgs[1]) {
		t.Error("frames 1 and 12 render the same pixels; the posed joints do not move the skinned body")
	}
}

// TestModelJointClipFields holds model joints named only in a clip's or a spring's own fields, which NSGo Game's player resolves through the same node lookup as track targets: a parent clip's parent, aim and copy clip targets and spring colliders pass check, and a prop parented or copied to a joint lands on it.
func TestModelJointClipFields(t *testing.T) {
	dir := writeHero(t)
	propScene := strings.Replace(heroScene, "name: Hero\n", "name: Prop\n", 1) + "      - id: sword\n        x: -1\n        mesh: box\n        scaleX: 0.1\n        scaleY: 0.1\n        scaleZ: 0.1\n      - id: t_root\n        x: -1\n        \"y\": 0.1\n        children:\n          - id: t_tip\n            \"y\": 0.5\n"
	if err := os.WriteFile(filepath.Join(dir, "prop.scene.yaml"), []byte(propScene), 0o644); err != nil {
		t.Fatal(err)
	}
	head := "version: 2\nkind: timeline\nscene: prop.scene.yaml\nlength: 1s\ntracks:\n"
	tip := scenecore2.Vec{1, 1.1, 0} // j_tip's rest place with hero at x 1
	for _, tc := range []struct {
		name, tracks, field string
		onTip               bool // sword's world position is the joint's
	}{
		{"parent", "  - {id: grab, kind: parent, target: sword, clips: [{start: 0s, duration: 1s, parent: hero/j_tip, keepWorld: false}]}\n", "tracks[0].clips[0].parent", true},
		{"aim", "  - {id: look, kind: aim, target: sword, clips: [{start: 0s, duration: 1s, target: hero/j_tip}]}\n", "tracks[0].clips[0].target", false},
		{"copy", "  - {id: follow, kind: copy, target: sword, clips: [{start: 0s, duration: 1s, target: hero/j_tip, location: xyz}]}\n", "tracks[0].clips[0].target", true},
		{"collider", "  - {id: tail, kind: spring, root: t_root, tip: t_tip, spring: {stiffness: 0.5, colliders: [{object: hero/j_tip, radius: 0.2}]}, clips: [{start: 0s, duration: 1s}]}\n", "tracks[0].spring.colliders[0].object", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cut := filepath.Join(dir, tc.name+".cutscene.yaml")
			if err := os.WriteFile(cut, []byte(head+tc.tracks), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr := runCapture(t, "check", filepath.Join(dir, "prop.scene.yaml"), "-anim", cut, "-json")
			var doc checkResult
			decodeOne(t, stdout, &doc)
			if code != ExitOK {
				t.Fatalf("check: exit %d, stderr %s, diagnostics %+v", code, stderr, doc.Diagnostics)
			}
			for _, d := range doc.Diagnostics {
				if d.Severity != diag.Info {
					t.Errorf("%s: unexpected %s", tc.field, d.String())
				}
			}
			if !tc.onTip {
				return
			}
			code, stdout, stderr = runCapture(t, "inspect", filepath.Join(dir, "prop.scene.yaml"), "-anim", cut, "-frame", "1", "-track", "sword", "-json")
			if code != ExitOK {
				t.Fatalf("inspect: exit %d\n%s\n%s", code, stdout, stderr)
			}
			var ins inspectResult
			decodeOne(t, stdout, &ins)
			pts := ins.Tracks["sword"]
			if len(pts) == 0 {
				t.Fatalf("no track for sword in %+v", ins.Tracks)
			}
			for i, p := range pts {
				if math.Abs(p[0]-tip[0]) > 1e-3 || math.Abs(p[1]-tip[1]) > 1e-3 || math.Abs(p[2]-tip[2]) > 1e-3 {
					t.Errorf("frame %d sword at %v, want on the joint at %v", i+1, p, tip)
					break
				}
			}
		})
	}

	// A misspelt joint in a collider is anim-node-missing on that field, with the model's joints in the fix.
	cut := filepath.Join(dir, "typo.cutscene.yaml")
	if err := os.WriteFile(cut, []byte(head+"  - {id: tail, kind: spring, root: t_root, tip: t_tip, spring: {colliders: [{object: hero/j_typo, radius: 0.2}]}, clips: [{start: 0s, duration: 1s}]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runCapture(t, "check", filepath.Join(dir, "prop.scene.yaml"), "-anim", cut, "-json")
	var doc checkResult
	decodeOne(t, stdout, &doc)
	if code != ExitFailed {
		t.Fatalf("check of a collider typo: exit %d, want %d: %+v", code, ExitFailed, doc.Diagnostics)
	}
	var errs []diag.Diagnostic
	for _, d := range doc.Diagnostics {
		if d.Severity == diag.Error {
			errs = append(errs, d)
		}
	}
	if len(errs) != 1 || errs[0].Code != diag.CodeAnimNodeMissing || errs[0].Field != "tracks[0].spring.colliders[0].object" || !strings.Contains(errs[0].Fix, "hero/j_root, hero/j_mid, hero/j_tip") {
		t.Errorf("errors = %+v, want one anim-node-missing on the collider listing the joints", errs)
	}
}

// TestModelJointMisspeltModel holds the fix for a node path whose model object is misspelt to the node path meant, in the cutscene and in -track, not the model object's own id, which would retarget the track from the joint to the whole model.
func TestModelJointMisspeltModel(t *testing.T) {
	dir := writeHero(t)
	for _, id := range []string{"hreo/j_tip", "Hero/j_tip"} {
		typo := strings.Replace(heroCutscene, "end: hero/j_tip", "end: "+id, 1)
		cut := filepath.Join(dir, "typo.cutscene.yaml")
		if err := os.WriteFile(cut, []byte(typo), 0o644); err != nil {
			t.Fatal(err)
		}
		code, stdout, _ := runCapture(t, "check", filepath.Join(dir, "hero.scene.yaml"), "-anim", cut, "-json")
		var doc checkResult
		decodeOne(t, stdout, &doc)
		if code != ExitFailed {
			t.Fatalf("check of %s: exit %d, want %d", id, code, ExitFailed)
		}
		found := false
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeAnimNodeMissing && d.Object == id {
				found = true
				if !strings.Contains(d.Fix, `the nearest node path is "hero/j_tip"`) {
					t.Errorf("%s: fix %q does not name hero/j_tip", id, d.Fix)
				}
			}
		}
		if !found {
			t.Errorf("%s: no anim-node-missing in %+v", id, doc.Diagnostics)
		}
	}
	_, stdout, _ := runCapture(t, "inspect", filepath.Join(dir, "hero.scene.yaml"), "-anim", filepath.Join(dir, "pose.cutscene.yaml"), "-track", "hreo/j_mid", "-json")
	var ins inspectResult
	decodeOne(t, stdout, &ins)
	found := false
	for _, d := range ins.Diagnostics {
		if d.Code == diag.CodeAnimNodeMissing {
			found = true
			if !strings.Contains(d.Fix, `the nearest node path is "hero/j_mid"`) {
				t.Errorf("-track fix %q does not name hero/j_mid", d.Fix)
			}
		}
	}
	if !found {
		t.Errorf("no anim-node-missing for -track hreo/j_mid in %+v", ins.Diagnostics)
	}
}

// TestModelJointWrongModelPrefix holds the fix for a node path whose object prefix is no near misspelling of a model object to the model that has a node of that name, not the nearest scene object id.
func TestModelJointWrongModelPrefix(t *testing.T) {
	dir := writeHero(t)
	typo := strings.Replace(heroCutscene, "end: hero/j_tip", "end: outfit/j_tip", 1)
	cut := filepath.Join(dir, "typo.cutscene.yaml")
	if err := os.WriteFile(cut, []byte(typo), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stdout, _ := runCapture(t, "check", filepath.Join(dir, "hero.scene.yaml"), "-anim", cut, "-json")
	var doc checkResult
	decodeOne(t, stdout, &doc)
	found := false
	for _, d := range doc.Diagnostics {
		if d.Code == diag.CodeAnimNodeMissing && d.Object == "outfit/j_tip" {
			found = true
			if !strings.Contains(d.Fix, `"hero/j_tip"`) {
				t.Errorf("fix %q does not name hero/j_tip", d.Fix)
			}
		}
	}
	if !found {
		t.Errorf("no anim-node-missing in %+v", doc.Diagnostics)
	}
}

// writeInfluenceSetsGLTF writes dir/sets.gltf: one triangle skinned to a chain of joints j0, j1, ... (each the child of the one before), every vertex weighted w0 to joints j0 in JOINTS_0/WEIGHTS_0 and w1 to joints j1 in JOINTS_1/WEIGHTS_1.
func writeInfluenceSetsGLTF(t *testing.T, dir string, joints int, j0 [4]uint16, w0 [4]float32, j1 [4]uint16, w1 [4]float32) {
	t.Helper()
	var bin []byte
	f32 := func(fs ...float32) {
		for _, f := range fs {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(f))
		}
	}
	u16 := func(us ...uint16) {
		for _, u := range us {
			bin = binary.LittleEndian.AppendUint16(bin, u)
		}
	}
	var views, accessors []map[string]any
	add := func(count, ctype int, typ string, write func()) {
		offset := len(bin)
		write()
		views = append(views, map[string]any{"buffer": 0, "byteOffset": offset, "byteLength": len(bin) - offset})
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": ctype, "count": count, "type": typ}
		if len(accessors) == 0 {
			acc["min"], acc["max"] = []float32{0, 0, 0}, []float32{1, 1, 0}
		}
		accessors = append(accessors, acc)
	}
	add(3, 5126, "VEC3", func() { f32(0, 0, 0, 1, 0, 0, 0, 1, 0) })
	for _, set := range []struct {
		j [4]uint16
		w [4]float32
	}{{j0, w0}, {j1, w1}} {
		add(3, 5123, "VEC4", func() {
			for range 3 {
				u16(set.j[:]...)
			}
		})
		add(3, 5126, "VEC4", func() {
			for range 3 {
				f32(set.w[:]...)
			}
		})
	}
	add(joints, 5126, "MAT4", func() {
		for range joints {
			f32(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)
		}
	})
	nodes := []any{map[string]any{"name": "skinned", "mesh": 0, "skin": 0}}
	var skinJoints []int
	for i := range joints {
		n := map[string]any{"name": fmt.Sprintf("j%d", i), "translation": []float32{0, float32(min(i, 1)), 0}}
		if i+1 < joints {
			n["children"] = []int{i + 2}
		}
		nodes = append(nodes, n)
		skinJoints = append(skinJoints, i+1)
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0, 1}}},
		"nodes":       nodes,
		"skins":       []any{map[string]any{"joints": skinJoints, "inverseBindMatrices": 5}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "JOINTS_0": 1, "WEIGHTS_0": 2, "JOINTS_1": 3, "WEIGHTS_1": 4}}}}},
		"accessors":   accessors,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin), "uri": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin)}},
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sets.gltf"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSkinInfluenceSets holds a valid glTF skin with a second influence set to what NSGo Game draws: it merges every set and keeps each vertex's four largest influences. Two influences split over two sets lose nothing, so neither skin-influences-dropped nor skin-joint-unweighted is reported; five lose the smallest, reported as skin-influences-dropped with the dropped share and the joint weighted only there.
func TestSkinInfluenceSets(t *testing.T) {
	sc := "version: 4\nname: Sets\nlayers:\n  - name: l\n    objects:\n      - id: cam\n        posZ: 4\n        camera:\n          fov: 45\n          current: true\n      - id: sun\n        \"y\": 5\n        rotX: -0.7\n        light:\n          kind: directional\n      - id: m\n        model: sets.gltf\n"
	for _, tt := range []struct {
		name         string
		joints       int
		j0, j1       [4]uint16
		w0, w1       [4]float32
		dropped      int
		message      []string
		droppedJoint int
	}{
		{name: "two", joints: 2, j0: [4]uint16{0}, w0: [4]float32{0.5}, j1: [4]uint16{1}, w1: [4]float32{0.5}, droppedJoint: -1},
		{name: "five", joints: 5, j0: [4]uint16{0, 1, 2, 3}, w0: [4]float32{0.25, 0.25, 0.25, 0.125}, j1: [4]uint16{4}, w1: [4]float32{0.125}, dropped: 3, message: []string{"3 vertices", "12.5%", "m/j4 carries only dropped weight"}, droppedJoint: 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeInfluenceSetsGLTF(t, dir, tt.joints, tt.j0, tt.w0, tt.j1, tt.w1)
			scenePath := filepath.Join(dir, "s.scene.yaml")
			if err := os.WriteFile(scenePath, []byte(sc), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, _ := runCapture(t, "check", scenePath, "-json")
			var doc checkResult
			decodeOne(t, stdout, &doc)
			if code != ExitOK {
				t.Fatalf("check: exit %d, diagnostics %+v", code, doc.Diagnostics)
			}
			codes := codesOf(doc.Diagnostics)
			if codes[diag.CodeSkinWeightsInvalid] != 0 || codes[diag.CodeSkinJointUnweighted] != 0 || codes[diag.CodeSkinInfluencesDropped] != min(tt.dropped, 1) {
				t.Errorf("codes = %v, want %d skin-influences-dropped and no skin-weights-invalid or skin-joint-unweighted", codes, min(tt.dropped, 1))
			}
			for _, d := range doc.Diagnostics {
				if d.Code != diag.CodeSkinInfluencesDropped {
					continue
				}
				if d.Severity != diag.Warning || d.Object != "m" {
					t.Errorf("skin-influences-dropped = %+v", d)
				}
				for _, m := range tt.message {
					if !strings.Contains(d.Message, m) {
						t.Errorf("skin-influences-dropped message %q lacks %q", d.Message, m)
					}
				}
			}
			code, stdout, stderr := runCapture(t, "inspect", scenePath, "-skins", "-json")
			if code != ExitOK {
				t.Fatalf("inspect -skins: exit %d\n%s\n%s", code, stdout, stderr)
			}
			var ins inspectResult
			decodeOne(t, stdout, &ins)
			if len(ins.Skins) != 1 || len(ins.Skins[0].Joints) != tt.joints {
				t.Fatalf("skins = %+v, want one with %d joints", ins.Skins, tt.joints)
			}
			sk := ins.Skins[0]
			want := scenecore3.SkinWeightLog{Dropped: tt.dropped}
			if tt.dropped > 0 {
				want.MaxDroppedShare = 0.125
			}
			if sk.Weights != want {
				t.Errorf("weights = %+v, want %+v", sk.Weights, want)
			}
			for i, j := range sk.Joints {
				wantDropped := 0
				if i == tt.droppedJoint {
					wantDropped = tt.dropped
				}
				if j.DroppedVertices != wantDropped || (i != tt.droppedJoint) != (j.Vertices == 3) {
					t.Errorf("joint %d = %+v, want %d dropped vertices and weighting all 3 vertices unless dropped", i, j, wantDropped)
				}
			}
		})
	}
}
