package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
)

// chainJoint matches the joints of kiln rig's hair and skirt chains, which springs simulate, but not the skirt's helpers.
var chainJoint = regexp.MustCompile(`^(Hair|Skirt)\d+_\d+$`)

// clothedRig rigs autorig's clothed humanoid with hair and skirt chains into dir.
func clothedRig(t *testing.T, dir string) string {
	t.Helper()
	out, _ := rigModel(t, dir, filepath.Join("..", "autorig", "testdata", "clothed.obj"), "-chains", "hair,skirt")
	return out
}

// clipOn runs kiln clip with args on rig, writing it in place, and returns the exit code and report.
func clipOn(t *testing.T, rig string, args ...string) (int, clipResult) {
	t.Helper()
	code, st, _ := runCapture(t, append(append([]string{"clip"}, args...), "-o", rig, "-json", rig)...)
	var r clipResult
	decodeOne(t, st, &r)
	return code, r
}

// loadDoc loads the glTF document at path.
func loadDoc(t *testing.T, path string) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	return doc
}

// keyedNodes returns the names of the nodes the named animation of doc turns.
func keyedNodes(t *testing.T, doc *gltf.Document, name string) []string {
	t.Helper()
	i := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == name })
	if i < 0 {
		t.Fatalf("no animation %q", name)
	}
	var out []string
	for _, ch := range doc.Animations[i].Channels {
		if ch.Path == gltf.PathRotation && ch.TargetNode >= 0 {
			out = append(out, doc.Nodes[ch.TargetNode].Name)
		}
	}
	return out
}

// TestClipSprings bakes the clothed humanoid's hair and skirt chains into its walk and jump. The walk's report says it simulated the setup kiln rig wrote, played the cycle over until its springs repeat and left no seam; the chains swing and are keyed, and the output keeps the setup, a VRMC_springBone that NSGo Game loads, with capsules on the thighs. The jump settles the chains before it rather than cycling it, and -spring-loop turns either guess round. -springs off keys no chain, clip springs bakes them into that clip later, finding it a cycle, and -springs live keys only the skirt's helper joints, which follow the thighs, leaving the chains' swing to the engine. A rig without chains is left as it was, and clip springs refuses it.
func TestClipSprings(t *testing.T) {
	dir := t.TempDir()
	rig := clothedRig(t, dir)

	code, r := clipOn(t, rig, "walk")
	if code != ExitOK {
		t.Fatalf("clip walk: exit %d %s", code, r.Error)
	}
	s := r.Springs
	if s == nil || s.Chains != 13 || s.Colliders < 6 || !s.Loop || s.Warmup <= 0 || s.Seam > 0.5 || s.Swing < 0.5 || s.Swing > 45 {
		t.Fatalf("walk springs = %+v", s)
	}
	doc := loadDoc(t, rig)
	sb, err := doc.SpringBone()
	if err != nil || sb == nil || len(sb.Springs) != 13 || len(sb.ColliderGroups) != 2 {
		t.Fatalf("VRMC_springBone = %+v, %v", sb, err)
	}
	if !slices.Contains(doc.ExtensionsUsed, gltf.ExtVRMCSpringBone) {
		t.Errorf("extensionsUsed %v lacks %s", doc.ExtensionsUsed, gltf.ExtVRMCSpringBone)
	}
	thigh := false
	for _, c := range sb.Colliders {
		thigh = thigh || doc.Nodes[c.Node].Name == "LeftUpperLeg" && c.Shape.Kind == gltf.VRMCColliderCapsule && c.Shape.Radius > 0.02
	}
	if !thigh {
		t.Errorf("no capsule on the left thigh in %+v", sb.Colliders)
	}
	for _, sp := range sb.Springs {
		if len(sp.Joints) != 3 || len(sp.ColliderGroups) != 1 || sp.Joints[0].Stiffness <= 0 || sp.Joints[0].DragForce <= 0 {
			t.Errorf("spring %+v", sp)
		}
	}
	if sim, err := anim3d.SpringBonesFromGLTF(doc); err != nil || len(sim.Chains) != 13 {
		t.Fatalf("NSGo Game reads the setup as %v, %v", sim, err)
	}
	keyed := keyedNodes(t, doc, "walk")
	for _, j := range []string{"Skirt0_0", "Skirt4_1", "Hair2_0", "Hair2_1"} {
		if !slices.Contains(keyed, j) {
			t.Errorf("walk keys no turn of %s (keys %v)", j, keyed)
		}
	}
	// The cycle loops: every chain joint's last key is its first.
	wi := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "walk" })
	for _, ch := range doc.Animations[wi].Channels {
		name := doc.Nodes[ch.TargetNode].Name
		if ch.Path != gltf.PathRotation || !strings.HasPrefix(name, "Skirt") && !strings.HasPrefix(name, "Hair") {
			continue
		}
		v, n := ch.Values, len(ch.Values)
		d := math.Abs(float64(v[0]*v[n-4] + v[1]*v[n-3] + v[2]*v[n-2] + v[3]*v[n-1]))
		if d < 1-1e-6 {
			t.Errorf("%s ends %.3g degrees from where it starts", name, 2*math.Acos(math.Min(1, d))*180/math.Pi)
		}
	}

	code, r = clipOn(t, rig, "jump")
	if s := r.Springs; code != ExitOK || s == nil || s.Loop || s.Warmup != 1.5 || s.Swing < 0.5 {
		t.Fatalf("clip jump: exit %d, springs %+v %s", code, r.Springs, r.Error)
	}

	// -spring-loop overrides the guess: a jump simulated as a cycle, a walk settled from its first pose.
	code, r = clipOn(t, rig, "jump", "-spring-loop", "yes", "-name", "hop")
	if s := r.Springs; code != ExitOK || s == nil || !s.Loop || s.Warmup == 1.5 {
		t.Errorf("clip jump -spring-loop yes: exit %d, springs %+v", code, s)
	}
	code, r = clipOn(t, rig, "walk", "-spring-loop", "no", "-name", "stroll")
	if s := r.Springs; code != ExitOK || s == nil || s.Loop || s.Warmup != 1.5 || s.Seam != 0 {
		t.Errorf("clip walk -spring-loop no: exit %d, springs %+v", code, s)
	}
	if code, _, _ := runCapture(t, "clip", "walk", "-spring-loop", "maybe", "-o", rig, rig); code != ExitUsage {
		t.Errorf("-spring-loop maybe: exit %d, want usage", code)
	}

	code, r = clipOn(t, rig, "walk", "-springs", "off", "-name", "stiff")
	if code != ExitOK || r.Springs != nil {
		t.Fatalf("clip walk -springs off: exit %d, springs %+v", code, r.Springs)
	}
	for _, j := range keyedNodes(t, loadDoc(t, rig), "stiff") {
		if strings.HasPrefix(j, "Skirt") || strings.HasPrefix(j, "Hair") {
			t.Errorf("-springs off keys %s", j)
		}
	}
	code, r = clipOn(t, rig, "springs", "-clip", "stiff")
	if code != ExitOK || r.Springs == nil || !r.Springs.Loop || r.Edit == nil || r.Edit.Op != "springs" {
		t.Fatalf("clip springs: exit %d, report %+v %+v %s", code, r.Springs, r.Edit, r.Error)
	}
	if !slices.Contains(keyedNodes(t, loadDoc(t, rig), "stiff"), "Hair2_1") {
		t.Error("clip springs keys no hair")
	}
	code, r = clipOn(t, rig, "walk", "-springs", "live", "-name", "live")
	if code != ExitOK || r.Springs == nil {
		t.Fatalf("clip walk -springs live: exit %d %+v", code, r)
	}
	live := keyedNodes(t, loadDoc(t, rig), "live")
	if !slices.Contains(live, "Skirt0_root") || slices.ContainsFunc(live, func(j string) bool { return strings.HasPrefix(j, "Hair") || chainJoint.MatchString(j) }) {
		t.Errorf("-springs live keys %v, want the skirt helpers alone of the chains", live)
	}

	plain, _ := rigModel(t, dir, rigHuman)
	code, r = clipOn(t, plain, "walk")
	if code != ExitOK || r.Springs != nil || loadDoc(t, plain).Extensions[gltf.ExtVRMCSpringBone] != nil {
		t.Errorf("clip walk without chains: exit %d, springs %+v", code, r.Springs)
	}
	code, r = clipOn(t, plain, "springs", "-clip", "walk")
	if code == ExitOK || !strings.Contains(r.Error, "-chains") {
		t.Errorf("clip springs without chains: exit %d, error %q", code, r.Error)
	}
	if code, _, _ := runCapture(t, "clip", "springs", "-clip", "walk", "-springs", "off", plain); code != ExitUsage {
		t.Errorf("clip springs -springs off: exit %d, want usage", code)
	}
}

// TestClipSpringsStill bakes the springs into a clip that holds the clothed humanoid at rest: the setup's colliders clear every chain at rest and nothing pulls the chains away from it, so none of them turns.
func TestClipSpringsStill(t *testing.T) {
	dir := t.TempDir()
	doc := loadDoc(t, clothedRig(t, dir))
	hips := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "Hips" })
	q := doc.Nodes[hips].Rotation
	var vals []float32
	for range 31 {
		vals = append(vals, q.X, q.Y, q.Z, q.W)
	}
	an := scenecore4.GLBNodeAnimation{Name: "still", Channels: []scenecore2.GLBNodeChannel{{Node: hips, Path: "rotation", Values: vals}}}
	for k := range 31 {
		an.Times = append(an.Times, float32(k)/30)
	}
	_, rep, err := animbvh.BakeSprings(doc, an, animbvh.SpringOptions{Loop: true})
	if err != nil || rep == nil {
		t.Fatalf("bake: %v %+v", err, rep)
	}
	if rep.Swing > 0.1 || rep.Seam > 0.1 {
		t.Errorf("a still clip swings the chains: %+v", rep)
	}
}

// TestClipSpringsSkirtClearsLegs runs the clothed humanoid with its springs baked and without: by kiln check -anim-contacts the stiff skirt passes through the thighs and the baked one, lifted by the thighs and held off them by their capsules, does not.
func TestClipSpringsSkirtClearsLegs(t *testing.T) {
	dir := t.TempDir()
	rig := clothedRig(t, dir)
	for _, args := range [][]string{{"run"}, {"run", "-springs", "off", "-name", "stiff"}} {
		if code, r := clipOn(t, rig, args...); code != ExitOK {
			t.Fatalf("clip %v: exit %d %s", args, code, r.Error)
		}
	}
	writeTestFile(t, filepath.Join(dir, "girl.scene.yaml"), fmt.Sprintf("version: 4\nname: Girl\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 1\n        posZ: 4\n        camera:\n          current: true\n      - id: girl\n        model: %q\n", filepath.Base(rig)))
	frames := map[string]int{}
	for _, clip := range []string{"run", "stiff"} {
		cut := writeTestFile(t, filepath.Join(dir, clip+".cutscene.yaml"), fmt.Sprintf("version: 2\nkind: timeline\nscene: girl.scene.yaml\nlength: 500ms\ntracks:\n  - id: a\n    kind: animation\n    target: girl\n    clips:\n      - {start: 0s, duration: 500ms, gltfClip: %s}\n", clip))
		_, st, _ := runCapture(t, "check", filepath.Join(dir, "girl.scene.yaml"), "-anim", cut, "-anim-contacts", "-fps", "12", "-json")
		var checked checkResult
		decodeOne(t, st, &checked)
		for _, d := range checked.Diagnostics {
			if d.Code == diag.CodeSkinSelfIntersect && strings.Contains(d.Message, "Skirt") && strings.Contains(d.Message, "UpperLeg") {
				var n, of int
				if _, err := fmt.Sscanf(d.Message[strings.Index(d.Message, " in ")+4:], "%d of %d", &n, &of); err == nil {
					frames[clip] += n
				}
			}
		}
	}
	if frames["run"] != 0 || frames["stiff"] == 0 {
		t.Errorf("the baked skirt crosses the thighs in %d frames, the stiff one in %d; want none and some", frames["run"], frames["stiff"])
	}
}

// TestClipSpringsFollowThighs swings the clothed humanoid's left thigh forward and then back, with the springs left live so only the thigh-following is keyed. The skirt's helpers turn, not its chains: forward, the chains in front of the left thigh lift forward, more than those in front of the right one, and those behind hardly move; back, the chains behind the left thigh lift backward and those in front hardly move. Neighbouring chains turn within about ten degrees of each other, so the cloth between them does not shear.
func TestClipSpringsFollowThighs(t *testing.T) {
	doc := loadDoc(t, clothedRig(t, t.TempDir()))
	node := func(name string) int {
		i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
		if i < 0 {
			t.Fatalf("no node %s", name)
		}
		return i
	}
	// global returns node n's rest rotation and position in the model.
	global := func(n int) (math3d.Quat, math3d.Vec3) {
		q, p := math3d.QuatIdentity(), math3d.Vec3{}
		for ; n >= 0; n = doc.Nodes[n].Parent {
			nd := doc.Nodes[n]
			p = nd.Translation.Add(nd.Rotation.RotateVec3(p.Mul(nd.Scale)))
			q = nd.Rotation.Mul(q)
		}
		return q, p
	}
	thigh := node("LeftUpperLeg")
	parentRot, _ := global(doc.Nodes[thigh].Parent)
	thighRot, _ := global(thigh)
	_, hips := global(node("Hips"))
	for _, forward := range []bool{true, false} {
		// A thigh turned 40 degrees about the model's X axis, its knee forward or back.
		angle := float32(0.7)
		if forward {
			angle = -angle
		}
		local := parentRot.Inverse().Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, angle)).Mul(thighRot).Norm()
		an := scenecore4.GLBNodeAnimation{Name: "swing", Channels: []scenecore2.GLBNodeChannel{{Node: thigh, Path: "rotation"}}}
		for k := range 4 {
			an.Times = append(an.Times, float32(k)/10)
			an.Channels[0].Values = append(an.Channels[0].Values, local.X, local.Y, local.Z, local.W)
		}
		out, rep, err := animbvh.BakeSprings(doc, an, animbvh.SpringOptions{Live: true})
		if err != nil || rep == nil {
			t.Fatalf("bake: %v", err)
		}
		// lift is how far each chain's turn carries a point hanging a metre below its helper toward +Z.
		lift := map[int]float64{}
		for n := range 8 {
			h := node(fmt.Sprintf("Skirt%d_root", n))
			turn := math3d.QuatIdentity()
			for _, ch := range out.Channels {
				switch {
				case ch.Node == h && ch.Path == "rotation":
					v := ch.Values[len(ch.Values)-4:]
					pr, _ := global(doc.Nodes[h].Parent)
					turn = pr.Mul(math3d.Quat{X: v[0], Y: v[1], Z: v[2], W: v[3]}).Mul(doc.Nodes[h].Rotation.Inverse()).Mul(pr.Inverse()).Norm()
				case doc.Nodes[ch.Node].Name == fmt.Sprintf("Skirt%d_0", n) && ch.Path == "rotation":
					t.Errorf("live keys the spring joint Skirt%d_0", n)
				}
			}
			lift[n] = float64(turn.RotateVec3(math3d.Vec3{Y: -1}).Z)
		}
		for n := range 8 {
			_, tip := global(node(fmt.Sprintf("Skirt%d_2", n)))
			front, left, right := tip.Z > hips.Z+0.02, tip.X > hips.X+0.02, tip.X < hips.X-0.02
			back := tip.Z < hips.Z-0.02
			switch {
			case forward && front && left && lift[n] < 0.15:
				t.Errorf("forward: Skirt%d in front of the left thigh lifts %.3f, want forward", n, lift[n])
			case forward && back && (lift[n] > 0.1 || lift[n] < -1e-3):
				t.Errorf("forward: Skirt%d behind the hips lifts %.3f, want at most a little forward", n, lift[n])
			case !forward && back && left && lift[n] > -0.15:
				t.Errorf("back: Skirt%d behind the left thigh lifts %.3f, want backward", n, lift[n])
			case !forward && front && (lift[n] < -0.1 || lift[n] > 1e-3):
				t.Errorf("back: Skirt%d in front of the hips lifts %.3f, want at most a little backward", n, lift[n])
			}
			if forward && front && right && lift[n] >= lift[0] {
				t.Errorf("forward: Skirt%d in front of the right thigh lifts %.3f, not less than Skirt0's %.3f", n, lift[n], lift[0])
			}
			if d := math.Abs(lift[n] - lift[(n+1)%8]); d > 0.2 {
				t.Errorf("forward %v: Skirt%d and Skirt%d lift %.3f and %.3f", forward, n, (n+1)%8, lift[n], lift[(n+1)%8])
			}
		}
	}
}

// TestClipSpringsOutdated clips a rig whose spring setup lacks the version kiln rig -chains marks it with, as every setup written before the version was kept does: the clip still bakes it, but warns that the rig's chains and springs are an older kiln's and reports it outdated, and kiln vrm warns too; the setup kiln rig writes now draws neither.
func TestClipSpringsOutdated(t *testing.T) {
	dir := t.TempDir()
	rig := clothedRig(t, dir)
	code, r := clipOn(t, rig, "idle")
	if code != ExitOK || r.Springs == nil || r.Springs.Outdated || len(r.Diagnostics) != 0 {
		t.Fatalf("clip idle on a fresh rig: exit %d, springs %+v, diagnostics %+v", code, r.Springs, r.Diagnostics)
	}
	data, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	sb := glbDocJSON(t, rig)["extensions"].(map[string]any)["VRMC_springBone"].(map[string]any)
	if sb["extras"].(map[string]any)["kilnSprings"] != float64(animbvh.SpringSetupVersion) {
		t.Fatalf("setup extras %v, want kilnSprings %d", sb["extras"], animbvh.SpringSetupVersion)
	}
	delete(sb, "extras")
	raw, err := json.Marshal(sb)
	if err != nil {
		t.Fatal(err)
	}
	if data, err = scenecore4.SetGLBExtension(data, gltf.ExtVRMCSpringBone, raw); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rig, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, r = clipOn(t, rig, "idle")
	if code != ExitOK || r.Springs == nil || !r.Springs.Outdated || len(r.Diagnostics) != 1 || !strings.Contains(r.Diagnostics[0].Fix, "kiln rig -chains") {
		t.Fatalf("clip idle on an old rig: exit %d, springs %+v, diagnostics %+v", code, r.Springs, r.Diagnostics)
	}
	code, st, _ := runCapture(t, "vrm", rig, "-o", filepath.Join(dir, "old.vrm"), "-author", "kiln", "-json")
	var vr struct {
		Diagnostics []diag.Diagnostic `json:"diagnostics"`
	}
	decodeOne(t, st, &vr)
	if code != ExitOK || !slices.ContainsFunc(vr.Diagnostics, func(d diag.Diagnostic) bool { return strings.Contains(d.Message, "older kiln rig") }) {
		t.Errorf("vrm on an old rig: exit %d, diagnostics %+v", code, vr.Diagnostics)
	}
}

// TestSpringSetupExplicitColliders gives the hair chains the colliders and face locks parts.hair measured: they replace the ones fitted to the skin and kiln rig's face locks, and a still clip touches none of them.
func TestSpringSetupExplicitColliders(t *testing.T) {
	doc := loadDoc(t, clothedRig(t, t.TempDir()))
	head := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "Head" })
	if head < 0 {
		t.Fatal("no Head")
	}
	setup, err := animbvh.SpringSetup(doc, nil, animbvh.SpringSetupOptions{
		HairColliders: []animbvh.ExplicitCollider{{Bone: "Head", A: [3]float64{0, 1.5, 0}, B: [3]float64{0, 1.5, 0}, Radius: 0.05}},
		FaceLocks:     []string{"Hair2"},
	})
	if err != nil || setup == nil {
		t.Fatalf("setup: %v", err)
	}
	var sb struct {
		Colliders []struct {
			Node  int `json:"node"`
			Shape struct {
				Sphere  *struct{ Radius float32 } `json:"sphere"`
				Capsule *struct{ Radius float32 } `json:"capsule"`
			} `json:"shape"`
		} `json:"colliders"`
		ColliderGroups []struct {
			Name      string `json:"name"`
			Colliders []int  `json:"colliders"`
		} `json:"colliderGroups"`
		Springs []struct {
			Name   string `json:"name"`
			Joints []struct {
				Stiffness float32 `json:"stiffness"`
			} `json:"joints"`
		} `json:"springs"`
	}
	if err := json.Unmarshal(setup, &sb); err != nil {
		t.Fatal(err)
	}
	for _, g := range sb.ColliderGroups {
		if g.Name != "Hair" {
			continue
		}
		if len(g.Colliders) != 1 {
			t.Fatalf("hair colliders = %v, want only the one given", g.Colliders)
		}
		c := sb.Colliders[g.Colliders[0]]
		if c.Node != head || c.Shape.Sphere == nil || math.Abs(float64(c.Shape.Sphere.Radius)-0.05) > 1e-6 {
			t.Errorf("hair collider = %+v, want the given sphere on the head", c)
		}
	}
	stiff := map[string]float32{}
	for _, s := range sb.Springs {
		stiff[s.Name] = s.Joints[0].Stiffness
	}
	if !(stiff["Hair2"] > stiff["Hair3"]) || stiff["Hair3"] != stiff["Hair6"] {
		t.Errorf("root stiffness = %v, want Hair2 alone locked stiffer", stiff)
	}
}

// TestClipSpringsCountHits counts the keys a hair chain's vertices spend inside its colliders: kiln rig's own head sphere, as wide as the head skin's median reach, takes in the hair's roots at every key of a still clip, and a collider far off the body none.
func TestClipSpringsCountHits(t *testing.T) {
	rig := clothedRig(t, t.TempDir())
	data, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	far := []animbvh.ExplicitCollider{{Bone: "Head", A: [3]float64{0, 10, 0}, B: [3]float64{0, 10, 0}, Radius: 0.01}}
	for _, tc := range []struct {
		colliders []animbvh.ExplicitCollider
		hits      int
	}{{nil, 31}, {far, 0}} {
		withSetup := data
		if tc.colliders != nil {
			doc, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatal(err)
			}
			setup, err := animbvh.SpringSetup(doc, nil, animbvh.SpringSetupOptions{HairColliders: tc.colliders})
			if err != nil {
				t.Fatal(err)
			}
			if withSetup, err = scenecore4.SetGLBExtension(data, gltf.ExtVRMCSpringBone, setup); err != nil {
				t.Fatal(err)
			}
		}
		doc, err := gltf.Load(withSetup, nil)
		if err != nil {
			t.Fatal(err)
		}
		hips := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "Hips" })
		q := doc.Nodes[hips].Rotation
		an := scenecore4.GLBNodeAnimation{Name: "still", Channels: []scenecore2.GLBNodeChannel{{Node: hips, Path: "rotation"}}}
		for k := range 31 {
			an.Times = append(an.Times, float32(k)/30)
			an.Channels[0].Values = append(an.Channels[0].Values, q.X, q.Y, q.Z, q.W)
		}
		_, rep, err := animbvh.BakeSprings(doc, an, animbvh.SpringOptions{Loop: true})
		if err != nil || rep == nil {
			t.Fatalf("bake: %v %+v", err, rep)
		}
		if rep.HairHits != tc.hits {
			t.Errorf("colliders %+v: %d hair hits, want %d", tc.colliders, rep.HairHits, tc.hits)
		}
	}
}
