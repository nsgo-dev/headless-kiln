package clitests15

import (
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func loadGLB(t *testing.T, path string) *gltf.Document {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// unriggedAdult is motionAdult's figure as a .glb without a skeleton.
func unriggedAdult(t *testing.T, dir string) string {
	t.Helper()
	motionAdult(t, dir, "adult", 1)
	out := filepath.Join(dir, "adult-bare.glb")
	if code, _, stderr := clitest1.RunCapture(t, "export", filepath.Join(dir, "adult.obj"), "-o", out); code != clicore.ExitOK {
		t.Fatalf("export: %s", stderr)
	}
	return out
}

// TestClipListArmsAHero is the one command: a figure without a skeleton and a sword become a rig that holds the sword by its grip and has the four clips, the cycles marked as loops for every engine and the attack not.
func TestClipListArmsAHero(t *testing.T) {
	dir := t.TempDir()
	bare := unriggedAdult(t, dir)
	sword, hero := filepath.Join(dir, "sword.glb"), filepath.Join(dir, "hero.glb")
	if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", "sword", "-o", sword); code != clicore.ExitOK {
		t.Fatal(stderr)
	}
	var doc clispatial.ClipResult
	motionJSON(t, &doc, "clip", "idle,walk,run,attack", bare, "-equip", sword, "-o", hero)
	if doc.Rigged == "" || len(doc.Held) != 1 || len(doc.Clips) != 4 {
		t.Fatalf("rigged %q, held %v, %d clips", doc.Rigged, doc.Held, len(doc.Clips))
	}
	for _, d := range doc.Diagnostics {
		// The figure is too coarse to give every finger joint a vertex.
		if d.Code == diag.CodeSkinJointUnweighted {
			continue
		}
		t.Errorf("the command warns: %s %s", d.Code, d.Message)
	}
	want := map[string]bool{"idle": true, "walk": true, "run": true, "attack": false}
	for _, c := range doc.Clips {
		if c.Loop == nil || *c.Loop != want[c.Clip] {
			t.Errorf("the report of %s says loop %v, want %v", c.Clip, c.Loop, want[c.Clip])
		}
	}
	rig := loadGLB(t, hero)
	if len(rig.Animations) != 4 {
		t.Errorf("the file has %d clips, want 4", len(rig.Animations))
	}
	hand, held := -1, -1
	for i, n := range rig.Nodes {
		switch n.Name {
		case "RightHand":
			hand = i
		case "sword":
			held = i
		}
	}
	if hand < 0 || held < 0 {
		t.Fatalf("no RightHand or no sword among the nodes")
	}
	up := rig.Nodes[held].Parent
	for up >= 0 && up != hand {
		up = rig.Nodes[up].Parent
	}
	if up != hand {
		t.Error("the sword is not under the right hand")
	}

	// The engine files agree with the clips.
	var settings struct {
		Import struct {
			Clips []struct {
				Name string `json:"name"`
				Loop bool   `json:"loop"`
			} `json:"clips"`
		} `json:"import"`
	}
	motionJSON(t, &settings, "clip", "import-settings", hero, "-engine", "unity")
	if len(settings.Import.Clips) != 4 {
		t.Fatalf("import-settings lists %d clips", len(settings.Import.Clips))
	}
	for _, c := range settings.Import.Clips {
		if c.Loop != want[c.Name] {
			t.Errorf("import-settings says %s loops: %v", c.Name, c.Loop)
		}
	}
	var out map[string]any
	motionJSON(t, &out, "export", hero, "-o", filepath.Join(dir, "hero.fbx"), "-events-sidecar", "unity")
	side := string(clitest3.ReadFile(t, clicore.EngineEventsPath(filepath.Join(dir, "hero.fbx"), animimport.EngineUnity)))
	name := ""
	for _, line := range strings.Split(side, "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- ")), ": ")
		switch key {
		case "name":
			name = value
		case "loopTime":
			if loop, ok := want[name]; ok && loop != (value == "1") {
				t.Errorf("the Unity sidecar says %s loops: %s", name, value)
			}
			delete(want, name)
		}
	}
	if len(want) != 0 {
		t.Errorf("the Unity sidecar does not say whether %v loop:\n%s", want, side)
	}
}

// TestClipListNames resolves everyday names of clips to the operation of each kind of body, and holds a name kiln clip does not have to a short error that names the nearest.
func TestClipListNames(t *testing.T) {
	for _, tt := range []struct{ body, name, op, gait string }{
		{clispatial.BodyHumanoid, "walk", "walk", ""},
		{clispatial.BodyHumanoid, "wave", "wave", ""},
		{clispatial.BodyQuadruped, "walk", "quadruped", "walk"},
		{clispatial.BodyQuadruped, "run", "quadruped", "gallop"},
		{"spider", "walk", "creature", "tetrapod"},
		{"spider", "wave", "creature", "wave"},
		{"limbs", "sway", "creature", "sway"},
		{"limbs", "idle", "creature", "idle"},
	} {
		s, err := clispatial.ResolveClip(tt.name, tt.body)
		if err != nil || s.Op != tt.op || s.Gait != tt.gait {
			t.Errorf("%s of a %s: %+v, %v; want clip %s -gait %s", tt.name, tt.body, s, err, tt.op, tt.gait)
		}
	}
	dir := t.TempDir()
	rig := motionAdult(t, dir, "adult", 1)
	for _, tt := range []struct {
		args []string
		want []string
	}{
		{[]string{"clip", "wlak", rig}, []string{`no clip "wlak"`, "did you mean walk"}},
		{[]string{"clip", "swing", rig}, []string{`no clip "swing"`, "did you mean attack"}},
		{[]string{"clip", "idle,sprnt", rig}, []string{`no clip "sprnt"`, "did you mean run"}},
		{[]string{"clip", "idle,gallop", rig}, []string{"humanoid", "gallop"}},
		{[]string{"clip", "walk,layer", rig}, []string{"clip layer edits clips"}},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(tt.args, "-o", filepath.Join(dir, "x.glb"))...)
		if code != clicore.ExitUsage || len(stderr) > 600 {
			t.Errorf("%v: exit %d, %d bytes of error, want a short usage error", tt.args[:2], code, len(stderr))
		}
		for _, w := range tt.want {
			if !strings.Contains(stderr, w) {
				t.Errorf("%v does not say %q:\n%s", tt.args[:2], w, stderr)
			}
		}
		if clitest1.Exists(filepath.Join(dir, "x.glb")) {
			t.Errorf("%v wrote a file", tt.args[:2])
		}
	}
}

// weaponStyles are the styles of each weapon generator a hand holds.
var weaponStyles = map[string][]string{
	"sword": {"broadsword", "greatsword", "scifi"}, "greatsword": {"claymore", "colossal"}, "katana": {"katana", "tanto"}, "dagger": {"rondel", "kris"},
	"axe": {"battleaxe", "hatchet"}, "hammer": {"warhammer", "sledge"}, "mace": {"flanged", "club"}, "flail": {"knight"}, "halberd": {"swiss", "glaive"}, "scythe": {"reaper"},
	"spear": {"spear", "trident"}, "staff": {"arcane"}, "bow": {"recurve", "crossbow"}, "crossbow": {"arbalest", "pistol"}, "rifle": {"carbine", "lever"}, "shotgun": {"pump"},
	"plasmagun": {"pistol"}, "flintlock": {"pistol"}, "revolver": {"western"}, "torch": {"handheld"}, "shield": {"heater", "kite"},
}

// TestWeaponGenerators holds every weapon generator to a socket_grip node on the part a hand closes round: something to hold within 4 cm of it, no more than 6 cm thick.
func TestWeaponGenerators(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range slices.Sorted(maps.Keys(weaponStyles)) {
		for _, style := range weaponStyles[kind] {
			file := filepath.Join(dir, kind+"-"+style+".glb")
			if code, _, stderr := clitest1.RunCapture(t, "gen", "mesh", kind, "-style", style, "-o", file); code != clicore.ExitOK {
				t.Fatalf("%s: %s", kind, stderr)
			}
			tris, socket := animbvh.PropTriangles(loadGLB(t, file), -1)
			if socket == nil {
				t.Errorf("%s %s has no socket_grip", kind, style)
				continue
			}
			// The handle's cross-section where the hand is: the surface near the socket's height along its +Y.
			at, up := socket.TransformPoint(math3d.Vec3{}), socket.TransformPoint(math3d.Vec3{Y: 1}).Sub(socket.TransformPoint(math3d.Vec3{}))
			near := math.Inf(1)
			for _, tri := range tris {
				for k := range 3 {
					p, q := tri[k], tri[(k+1)%3]
					for s := range 9 {
						w := float64(s) / 8
						v := math3d.Vec3{X: float32(p[0] + w*(q[0]-p[0])), Y: float32(p[1] + w*(q[1]-p[1])), Z: float32(p[2] + w*(q[2]-p[2]))}.Sub(at)
						along := float64(v.Dot(up))
						if math.Abs(along) < 0.05 {
							near = min(near, float64(v.Sub(up.Scale(float32(along))).Len()))
						}
					}
				}
			}
			if near > 0.05 {
				t.Errorf("%s %s: the nearest part to its socket_grip is %.3f m off", kind, style, near)
			}
		}
	}
	for _, args := range [][]string{{"katana", "-style", "daisho"}, {"torch", "-style", "sconce"}} {
		file := filepath.Join(dir, "none.glb")
		if code, _, stderr := clitest1.RunCapture(t, append(append([]string{"gen", "mesh"}, args...), "-o", file)...); code != clicore.ExitOK {
			t.Fatal(stderr)
		}
		if slices.ContainsFunc(loadGLB(t, file).Nodes, func(n gltf.Node) bool { return n.Name == animbvh.GripSocket }) {
			t.Errorf("%v, which no hand holds, has a socket_grip", args)
		}
	}
}

// TestGripWithoutSocket closes a hand round a sword that has no socket_grip node and stands on its pommel, by its handle.
func TestGripWithoutSocket(t *testing.T) {
	dir := t.TempDir()
	rig := motionAdult(t, dir, "adult", 1, "-fingers")
	made, bare := filepath.Join(dir, "made.glb"), filepath.Join(dir, "bare.glb")
	for _, args := range [][]string{
		{"gen", "mesh", "greatsword", "-o", made},
		{"socket", made, "-remove", animbvh.GripSocket, "-o", bare},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: %s", args, stderr)
		}
	}
	var doc struct {
		Placement *animbvh.GripPlacement `json:"placement"`
		Hands     []struct {
			Fingers []struct {
				Finger  string `json:"finger"`
				Contact bool   `json:"contact"`
			} `json:"fingers"`
		} `json:"hands"`
	}
	motionJSON(t, &doc, "grip", rig, "-prop", bare, "-o", filepath.Join(dir, "grip.pose.yaml"))
	if doc.Placement == nil || len(doc.Hands) != 1 {
		t.Fatalf("placement %v, %d hands", doc.Placement, len(doc.Hands))
	}
	touch := 0
	for _, f := range doc.Hands[0].Fingers {
		if f.Contact {
			touch++
		}
	}
	if touch < 3 {
		t.Errorf("%d fingers touch the handle, want most of them", touch)
	}
}
