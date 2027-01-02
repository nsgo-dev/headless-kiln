package clitests9

import (
	"encoding/binary"
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// rigCheckIssues runs kiln rigcheck on path and returns its report and the codes of its errors.
func rigCheckIssues(t *testing.T, path string) (animbvh.RigCheckReport, []string) {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, "rigcheck", path, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rigcheck %s: exit %d\n%s", path, code, stderr)
	}
	var rep animbvh.RigCheckReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, is := range rep.Issues {
		if is.Severity == animbvh.RigCheckError {
			codes = append(codes, is.Code)
		}
	}
	return rep, codes
}

// TestRigGeneratedMannequins rigs the generated figures of separate parts as they come: no solid part of them bends.
func TestRigGeneratedMannequins(t *testing.T) {
	for _, style := range []string{"fashion", "artist", "crashtest", "cyber"} {
		dir := t.TempDir()
		model, rigged := filepath.Join(dir, style+".glb"), filepath.Join(dir, "rigged.glb")
		for _, args := range [][]string{{"gen", "mesh", "mannequin", "-style", style, "-stand=false", "-o", model}, {"rig", model, "-o", rigged}} {
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("%v: exit %d: %s", args, code, stderr)
			}
		}
		if check, codes := rigCheckIssues(t, rigged); len(codes) > 0 || !check.Jointed {
			t.Errorf("%s: errors %v, jointed %v", style, codes, check.Jointed)
		}
	}
}

// TestRigSolidPieces rigs a mannequin of 30 separate solids: each follows one bone alone but the torso, which three of the spine's bones share, and rigcheck passes it. Blended as a body of one piece, as every figure once was, it fails.
func TestRigSolidPieces(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join("..", "character", "autorig", "testdata", "mannequin.obj")
	rigged := filepath.Join(dir, "rigged.glb")
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"rig", model, "-o", rigged}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("rig %v: exit %d\n%s%s", args, code, stdout, stderr)
		}
		return stdout
	}
	var rep sceneautorig.AutoRigReport
	if err := json.Unmarshal([]byte(run("-json")), &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.Jointed || len(rep.Pieces) != 30 {
		t.Fatalf("jointed %v with %d pieces, want 30", rep.Jointed, len(rep.Pieces))
	}
	var kneeBall int
	for _, p := range rep.Pieces {
		if len(p.Bones) != 1 && !slices.Equal(p.Bones, []string{"Hips", "Spine", "Chest"}) {
			t.Errorf("piece %d follows %v", p.Piece, p.Bones)
		}
		if p.Min[1] > 0.42 && p.Max[1] < 0.55 && p.Min[0] > 0 {
			kneeBall = p.Piece
		}
	}
	check, codes := rigCheckIssues(t, rigged)
	if len(codes) > 0 || !check.Jointed || check.PieceCount != 30 {
		t.Errorf("rigcheck: errors %v, jointed %v, %d pieces", codes, check.Jointed, check.PieceCount)
	}
	for _, p := range check.Pieces {
		if len(p.Bones) == 1 && p.Stretch > 0 {
			t.Errorf("piece %d follows %s alone and yet stretches by %.2f", p.Piece, slices.Collect(maps.Keys(p.Bones))[0], p.Stretch)
		}
	}

	if _, stdout, _ := clitest1.RunCapture(t, "rigcheck", rigged); !strings.Contains(stdout, "bend: 30 separate solid pieces, 29 rigid on one bone, 1 bending: ") {
		t.Errorf("rigcheck does not tell the torso that bends from the pieces that do not:\n%s", stdout)
	}

	if kneeBall == 0 {
		t.Fatal("no left knee ball")
	}
	out := run("-bind", itoa(kneeBall)+"=LeftUpperLeg")
	if !strings.Contains(out, "30 separate pieces") {
		t.Errorf("no line about the pieces in\n%s", out)
	}
	check, codes = rigCheckIssues(t, rigged)
	if got := check.Pieces[kneeBall-1].Bones; len(codes) > 0 || got["LeftUpperLeg"] != 1 {
		t.Errorf("the bound knee ball follows %v, errors %v", got, codes)
	}

	run("-rigid", "off")
	if check, codes = rigCheckIssues(t, rigged); !slices.Contains(codes, "solid_piece_bends") || check.MaxStretch < 0.5 {
		t.Errorf("blended weights: errors %v, stretch %.2f", codes, check.MaxStretch)
	}
	if code, _, _ := clitest1.RunCapture(t, "rigcheck", rigged, "-strict"); code != clicore.ExitFailed {
		t.Errorf("rigcheck -strict on them: exit %d", code)
	}

	for _, args := range [][]string{{"-rigid", "maybe"}, {"-bind", "3"}, {"-bind", "3=Tentacle"}, {"-bind", "3=Head", "-bind", "3=Neck"}} {
		if code, _, stderr := clitest1.RunCapture(t, append([]string{"rig", model, "-o", rigged}, args...)...); code != clicore.ExitUsage {
			t.Errorf("rig %v: exit %d: %s", args, code, stderr)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "rig", model, "-o", rigged, "-bind", "nosuchpart=Head"); code != clicore.ExitFailed || !strings.Contains(stderr, "nosuchpart") {
		t.Errorf("binding a part the model has not: exit %d: %s", code, stderr)
	}
}

// TestRigMechPieces rigs the mech, whose upper arms are tubes that end in the balls of elbows bent forward by a right angle: the tubes follow the upper arms alone, and rigcheck finds no solid piece that bends.
func TestRigMechPieces(t *testing.T) {
	dir := t.TempDir()
	model, rigged := filepath.Join(dir, "mech.glb"), filepath.Join(dir, "rigged.glb")
	for _, args := range [][]string{{"gen", "mesh", "robot", "-style", "mech", "-o", model}, {"rig", model, "-o", rigged}} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s", strings.Join(args, " "), code, stderr)
		}
	}
	check, codes := rigCheckIssues(t, rigged)
	if len(codes) > 0 || !check.Jointed {
		t.Errorf("rigcheck: errors %v, jointed %v", codes, check.Jointed)
	}
	for _, p := range check.Pieces {
		if len(p.Bones) > 1 {
			t.Errorf("piece %d at %.2f follows %v", p.Piece, p.Center, p.Bones)
		}
	}
	if _, stdout, _ := clitest1.RunCapture(t, "rigcheck", rigged); !strings.Contains(stdout, "all rigid on one bone") {
		t.Errorf("rigcheck does not say every piece is rigid:\n%s", stdout)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// closeLegs is a sculpt of two legs 8 mm apart under a pelvis, each on its own bone, with a skin blend five times as wide as the gap and one mirrored box that cuts both soles flat.
const closeLegs = `version: 1
name: legs
resolution: 56
mirror: x
skinBlend: 0.04
bones:
  - {name: Hips, head: [0, 0.36, 0], tail: [0, 0.46, 0]}
  - {name: LeftUpperLeg, parent: Hips, head: [0.054, 0.34, 0], tail: [0.054, 0.19, 0]}
  - {name: LeftLowerLeg, parent: LeftUpperLeg, head: [0.054, 0.19, 0], tail: [0.054, 0.0, 0]}
  - {name: RightUpperLeg, parent: Hips, head: [-0.054, 0.34, 0], tail: [-0.054, 0.19, 0]}
  - {name: RightLowerLeg, parent: RightUpperLeg, head: [-0.054, 0.19, 0], tail: [-0.054, 0.0, 0]}
primitives:
  - {shape: ellipsoid, bone: Hips, mirror: false, pos: [0, 0.39, 0], radii: [0.112, 0.08, 0.09]}
  - {shape: capsule, bone: LeftUpperLeg, mirror: false, a: [0.054, 0.33, 0], b: [0.054, 0.19, 0], radius: 0.05, k: 0.002}
  - {shape: capsule, bone: LeftLowerLeg, mirror: false, a: [0.054, 0.19, 0], b: [0.054, 0.03, 0], radius: 0.05, k: 0.002}
  - {shape: capsule, bone: RightUpperLeg, mirror: false, a: [-0.054, 0.33, 0], b: [-0.054, 0.19, 0], radius: 0.05, k: 0.002}
  - {shape: capsule, bone: RightLowerLeg, mirror: false, a: [-0.054, 0.19, 0], b: [-0.054, 0.03, 0], radius: 0.05, k: 0.002}
  - {shape: box, op: subtract, bone: LeftLowerLeg, mirrorBone: RightLowerLeg, pos: [0.05, -0.1, 0], size: [0.5, 0.2, 0.6]}
`

// TestSculptLegsStayApart sculpts closeLegs: no vertex below the crotch follows the other leg, and rigcheck passes it. With the right sole on the left leg's bone, as the wide cut once gave it, it fails.
func TestSculptLegsStayApart(t *testing.T) {
	dir := t.TempDir()
	src := clitest1.WriteTestFile(t, filepath.Join(dir, "legs.sculpt.yaml"), closeLegs)
	model := filepath.Join(dir, "legs.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", model, "-color-texture", "off", "-normal-map", "off", "-orm-map", "off", "-ao-map", "off"); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d\n%s%s", code, stdout, stderr)
	}
	if _, codes := rigCheckIssues(t, model); len(codes) > 0 {
		t.Errorf("rigcheck: errors %v", codes)
	}
	data, err := os.ReadFile(model)
	if err != nil {
		t.Fatal(err)
	}
	soles, low := 0, 0
	eachSkinVertex(t, data, func(pos [3]float32, joints []byte, weights [4]float32) {
		// The skin's joints keep the sculpt's bone order: 1 and 2 are the left leg, 3 and 4 the right one.
		if pos[1] > 0.25 {
			return
		}
		low++
		for k := range 4 {
			if j := joints[k]; weights[k] > 0.05 && j > 0 && (j < 3) != (pos[0] > 0) {
				t.Fatalf("the vertex at %.3f follows joint %d by %.2f", pos, j, weights[k])
			}
		}
		if pos[1] < 0.004 && pos[0] < 0 {
			for k := range 4 {
				if joints[k] == 4 {
					joints[k] = 2
				}
			}
			soles++
		}
	})
	if low < 100 || soles < 5 {
		t.Fatalf("%d leg vertices, %d on the right sole", low, soles)
	}
	crossed := filepath.Join(dir, "crossed.glb")
	if err := os.WriteFile(crossed, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, codes := rigCheckIssues(t, crossed); !slices.Contains(codes, "crossed_limb_weight") {
		t.Errorf("a sole on the other leg: errors %v", codes)
	}
}

// eachSkinVertex calls f with every skinned vertex of a .glb whose joints are bytes, which f may change.
func eachSkinVertex(t *testing.T, data []byte, f func(pos [3]float32, joints []byte, weights [4]float32)) {
	t.Helper()
	n := int(binary.LittleEndian.Uint32(data[12:]))
	var doc struct {
		Accessors   []struct{ BufferView, ByteOffset, ComponentType, Count int }
		BufferViews []struct{ ByteOffset, ByteStride int }
		Meshes      []struct {
			Primitives []struct{ Attributes map[string]int }
		}
	}
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	bin := data[28+n:]
	at := func(acc, v, size int) []byte {
		a := doc.Accessors[acc]
		bv := doc.BufferViews[a.BufferView]
		stride := bv.ByteStride
		if stride == 0 {
			stride = size
		}
		return bin[bv.ByteOffset+a.ByteOffset+v*stride:]
	}
	float := func(b []byte, k int) float32 {
		return math.Float32frombits(binary.LittleEndian.Uint32(b[4*k:]))
	}
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			ja, wa := p.Attributes["JOINTS_0"], p.Attributes["WEIGHTS_0"]
			if doc.Accessors[ja].ComponentType != 5121 {
				t.Fatalf("joints of component type %d", doc.Accessors[ja].ComponentType)
			}
			for v := range doc.Accessors[ja].Count {
				q, w := at(p.Attributes["POSITION"], v, 12), at(wa, v, map[int]int{5121: 4, 5123: 8, 5126: 16}[doc.Accessors[wa].ComponentType])
				var ws [4]float32
				for k := range 4 {
					switch doc.Accessors[wa].ComponentType {
					case 5121:
						ws[k] = float32(w[k]) / 255
					case 5123:
						ws[k] = float32(binary.LittleEndian.Uint16(w[2*k:])) / 65535
					default:
						ws[k] = float(w, k)
					}
				}
				f([3]float32{float(q, 0), float(q, 1), float(q, 2)}, at(ja, v, 4)[:4], ws)
			}
		}
	}
}

// gnomeSculpt is a stout figure whose clothes and gear are separate groups, each a closed solid.
const gnomeSculpt = `version: 1
name: gnome
resolution: 96
triangles: 9000
mirror: x
groups:
- {name: skin, surface: separate, resolution: 72}
- {name: cap, surface: separate, resolution: 64}
- {name: beard, surface: separate, resolution: 64}
- {name: belt, surface: separate, resolution: 96}
- {name: bag, surface: separate, resolution: 64}
- {name: hands, surface: separate, resolution: 96}
- {name: trousers, surface: separate, resolution: 72}
- {name: boots, surface: separate, resolution: 96}
primitives:
- {name: tunic, shape: capsule, mirror: false, a: [0,.27,0], b: [0,.46,0], radius: .125, radiusB: .085}
- {name: hem, shape: box, op: subtract, mirror: false, pos: [0,.09,0], size: [.6,.2,.6]}
- {name: sleeve, shape: tube, points: [{pos: [.06,.47,0], radius: .045}, {pos: [.17,.4,0], radius: .042}, {pos: [.218,.29,0], radius: .036}], k: .02}
- {name: head, shape: ellipsoid, group: skin, mirror: false, pos: [0,.67,0], radii: [.13,.14,.12]}
- {name: dome, shape: ellipsoid, group: cap, mirror: false, pos: [0,.86,0], radii: [.27,.14,.27]}
- {name: beard, shape: ellipsoid, group: beard, mirror: false, pos: [0,.58,.08], radii: [.09,.1,.05]}
- {name: belt, shape: torus, group: belt, mirror: false, pos: [0,.32,0], radius: .115, tubeRadius: .02}
- {name: pouch, shape: box, group: bag, mirror: false, pos: [.1,.27,.11], size: [.09,.09,.05]}
- {name: hand, shape: ellipsoid, group: hands, pos: [.24,.24,0], radii: [.038,.052,.042]}
- {name: thigh, shape: capsule, group: trousers, a: [.055,.26,0], b: [.057,.11,0], radius: .042}
- {name: bootLeg, shape: capsule, group: boots, a: [.062,.13,-.01], b: [.062,.05,-.01], radius: .052}
- {name: foot, shape: ellipsoid, group: boots, pos: [.07,.04,.05], radii: [.055,.04,.1], k: .02}
- {name: sole, shape: box, group: boots, op: subtract, mirror: false, pos: [0,-.1,0], size: [.6,.2,.6]}
`

// TestRigShells sculpts a figure of separate groups and rigs it with no landmark or binding: the .glb keeps the groups' names, every part follows what it is, and rigcheck finds none that leaves the body or crumples, before and after a walk. With its hands on the hips instead, it finds them.
func TestRigShells(t *testing.T) {
	dir := t.TempDir()
	src, model, rigged := filepath.Join(dir, "gnome.sculpt.yaml"), filepath.Join(dir, "gnome.glb"), filepath.Join(dir, "rigged.glb")
	if err := os.WriteFile(src, []byte(gnomeSculpt), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
		}
		return stdout
	}
	run("sculpt", src, "-o", model)
	data, err := os.ReadFile(model)
	if err != nil {
		t.Fatal(err)
	}
	names := sceneautorig.ReadPartNames(data)
	if names == nil {
		t.Fatal("the sculpt keeps no names")
	}
	for _, want := range []string{"cap/dome", "belt", "hands/hand", "boots/bootLeg/foot"} {
		n := 0
		for _, s := range names.Solids {
			if s.Name == want || want == "boots/bootLeg/foot" && s.Name == "boots/foot/bootLeg" {
				n++
			}
		}
		if two := strings.HasPrefix(want, "hands") || strings.HasPrefix(want, "boots"); n != 1 && !two || two && n != 2 {
			t.Errorf("%d solids are named %s: %+v", n, want, names.Solids)
		}
	}
	var rep sceneautorig.AutoRigReport
	if err := json.Unmarshal([]byte(run("rig", model, "-o", rigged, "-json")), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Jointed {
		t.Error("taken for a jointed figure")
	}
	for _, l := range rep.Landmarks {
		if l.Source == autorig.Estimated {
			t.Errorf("landmark %s is a guess", l.Name)
		}
	}
	hands := []string{}
	for _, p := range rep.Pieces {
		side := "Left"
		if p.Min[0]+p.Max[0] < 0 {
			side = "Right"
		}
		if p.Name == "hands" {
			hands = append(hands, itoa(p.Piece))
		}
		want := map[string]string{"cap": "Head", "beard": "Head", "skin": "Head", "bag": "Hips", "hands": side + "Hand", "boots": side + "Foot"}[p.Name]
		if want != "" && !slices.Equal(p.Bones, []string{want}) {
			t.Errorf("the %s follow %v, want %s", p.Name, p.Bones, want)
		}
	}
	if _, codes := rigCheckIssues(t, rigged); len(codes) > 0 {
		t.Errorf("rigcheck: errors %v", codes)
	}
	run("clip", "walk", rigged, "-o", rigged)
	if _, codes := rigCheckIssues(t, rigged); len(codes) > 0 {
		t.Errorf("rigcheck after the walk: errors %v", codes)
	}
	if len(hands) != 2 {
		t.Fatalf("hands %v, want two", hands)
	}
	run("rig", model, "-o", rigged, "-bind", hands[0]+"=Hips", "-bind", hands[1]+"=Hips")
	if _, codes := rigCheckIssues(t, rigged); !slices.Contains(codes, "piece_leaves_body") {
		t.Errorf("hands bound to the hips: errors %v", codes)
	}
}

// squireSculpt is a body in one solid with a belt, a fauld round the hips, a tasset before each thigh and a tabard tail in front and behind.
const squireSculpt = `version: 1
name: squire
resolution: 80
triangles: 12000
mirror: x
groups:
- {name: plate, surface: separate, shells: member, resolution: 64}
- {name: cloth, surface: separate, shells: member, resolution: 80}
primitives:
- {name: head, shape: sphere, pos: [0,1.4,0], radius: .12}
- {name: neck, shape: capsule, a: [0,1.3,-.01], b: [0,.8,0], radius: .06}
- {name: chest, shape: ellipsoid, pos: [0,1.06,0], radii: [.165,.135,.11]}
- {name: belly, shape: ellipsoid, pos: [0,.9,0], radii: [.14,.12,.105]}
- {name: arm, shape: tube, points: [{pos: [.175,1.115,0], radius: .055}, {pos: [.33,.95,0], radius: .046}, {pos: [.48,.8,0], radius: .038}]}
- {name: hand, shape: ellipsoid, pos: [.51,.765,0], radii: [.045,.05,.03], rot: [0,0,.8]}
- {name: leg, shape: tube, points: [{pos: [.08,.79,0], radius: .08}, {pos: [.095,.46,.005], radius: .058}, {pos: [.1,.1,-.008], radius: .048}]}
- {name: foot, shape: ellipsoid, pos: [.105,.05,.04], radii: [.055,.05,.11]}
- {name: fauld, group: plate, shape: panel, thickness: .02, wrap: [[.16,.925],[.19,.79]], aspect: .82, outline: [[-.65,0],[.65,0],[.65,.14],[-.65,.14]]}
- {name: tasset, group: plate, shape: panel, thickness: .02, rot: [0,.95,0], wrap: [[.214,.785],[.236,.6]], outline: [[-.075,0],[.075,0],[.07,.13],[0,.18],[-.07,.13]]}
- {name: tail, group: cloth, shape: panel, mirror: false, thickness: .016, aspect: .82, wrap: [[.17,.9],[.215,.78],[.235,.55]], outline: [[-.085,0],[.085,0],[.1,.3],[-.1,.3]]}
- {name: back, group: cloth, shape: panel, mirror: false, thickness: .016, aspect: .82, rot: [0,3.1416,0], wrap: [[.17,.9],[.215,.78],[.235,.55]], outline: [[-.085,0],[.085,0],[.1,.3],[-.1,.3]]}
- {name: belt, group: cloth, shape: panel, thickness: .022, aspect: .82, wrap: [[.172,.95],[.172,.9]], outline: [[-.6,0],[.6,0],[.6,.045],[-.6,.045]]}
`

// guardCAD is a body of mail in one skin under plates that stand in groups by the limb they cover.
const guardCAD = `version: 1
name: guard
units: m
materials: {steel: {color: '#b4bcc6', metallic: 1, roughness: .3}, mail: {color: '#3d4249', roughness: .6}}
parts:
- name: body
  material: mail
  primitive: revolve
  scale: [1, 1, .74]
  profile: [[0, .78], [.1, .78], {smooth: [[.14, .85], [.12, .96], [.15, 1.12], [.12, 1.2], [.07, 1.25], [.07, 1.32]]}, [0, 1.32]]
  ops:
  - {op: union, parts: [{name: sleeve, primitive: cylinder, radius: .047, from: [.14, 1.19, 0], to: [.485, .79, 0], pattern: {kind: mirror}}, {name: hose, primitive: cone, radiusBottom: .05, radiusTop: .08, from: [.131, .05, 0], to: [.095, .86, 0], pattern: {kind: mirror}}]}
  - {op: remesh, resolution: 60}
- {name: head, material: steel, parts: [{name: helmet, primitive: sphere, radius: .13, move: [0, 1.43, 0]}]}
- {name: torso, material: steel, parts: [{name: cuirass, primitive: pipe, outerRadius: .175, innerRadius: .165, height: .28, scale: [1, 1, .8], move: [0, 1.06, 0]}]}
- name: arm
  material: steel
  move: [.14, 1.19, 0]
  rotDeg: [0, 0, 40.8]
  pattern: {kind: mirror}
  parts:
  - {name: rerebrace, primitive: pipe, outerRadius: .062, innerRadius: .054, height: .14, move: [0, -.13, 0]}
  - {name: vambrace, primitive: pipe, outerRadius: .058, innerRadius: .05, height: .15, move: [0, -.38, 0]}
  - {name: gauntlet, primitive: box, size: [.05, .1, .09], move: [0, -.55, 0]}
- name: leg
  material: steel
  move: [.1, 0, 0]
  pattern: {kind: mirror}
  parts:
  - {name: cuisse, primitive: pipe, outerRadius: .092, innerRadius: .084, height: .2, move: [.005, .62, 0]}
  - {name: greave, primitive: pipe, outerRadius: .075, innerRadius: .067, height: .24, move: [.02, .26, 0]}
  - {name: sabaton, primitive: box, size: [.1, .07, .24], move: [.03, .035, .04]}
`

// TestRigCADPlates rigs a figure of a CAD file whose plates are parts of a group a limb: the .glb keeps the parts' own names, so each plate turns with its one bone while the mail bends, also after kiln texture gave the model its surfaces.
func TestRigCADPlates(t *testing.T) {
	dir := t.TempDir()
	src, model, textured := filepath.Join(dir, "guard.cad.yaml"), filepath.Join(dir, "guard.glb"), filepath.Join(dir, "textured.glb")
	if err := os.WriteFile(src, []byte(guardCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
		}
		return stdout
	}
	run("cad", src, "-o", model)
	run("texture", "-auto", model, "-size", "128", "-o", textured)
	for _, in := range []string{model, textured} {
		t.Run(filepath.Base(in), func(t *testing.T) {
			rigged := filepath.Join(dir, "rigged-"+filepath.Base(in))
			var rep sceneautorig.AutoRigReport
			if err := json.Unmarshal([]byte(run("rig", in, "-o", rigged, "-json")), &rep); err != nil {
				t.Fatal(err)
			}
			if rep.Jointed {
				t.Error("taken for a jointed figure")
			}
			bones := map[string]string{"head": "Head", "cuirass": "Chest", "rerebrace": "UpperArm", "vambrace": "LowerArm", "gauntlet": "Hand", "cuisse": "UpperLeg", "greave": "LowerLeg", "sabaton": "Foot"}
			found := 0
			for _, p := range rep.Pieces {
				name, _, two := strings.Cut(p.Name, "_")
				want := bones[name]
				if two {
					side := "Left"
					if p.Min[0]+p.Max[0] < 0 {
						side = "Right"
					}
					want = side + want
				}
				switch {
				case name == "body" && len(p.Bones) == 1:
					t.Errorf("the mail is stiff on %v", p.Bones)
				case bones[name] != "":
					found++
					if !slices.Equal(p.Bones, []string{want}) {
						t.Errorf("%s follows %v, want %s", p.Name, p.Bones, want)
					}
				}
			}
			if found != 14 {
				t.Errorf("%d plates are known by name: %+v", found, rep.Pieces)
			}
			if _, codes := rigCheckIssues(t, rigged); len(codes) > 0 {
				t.Errorf("rigcheck: errors %v", codes)
			}
		})
	}
}

// TestRigCADPlatesBuckle puts a buckle before the top of each thigh and so many studs on the arms that the .glb keeps no name for the smallest solids: the buckle, known by its group alone, is not taken for the leg, and the mail still bends at the hip and the knee.
func TestRigCADPlatesBuckle(t *testing.T) {
	dir := t.TempDir()
	buckled := strings.Replace(guardCAD, "  - {name: greave,", "  - {name: buckle, primitive: box, size: [.012, .012, .012], move: [.02, .86, .13]}\n  - {name: greave,", 1)
	buckled = strings.Replace(buckled, "  parts:\n  - {name: rerebrace,", "  parts:\n  - {name: stud, primitive: box, size: [.014, .014, .014], move: [0, -.08, .062], pattern: [{kind: linear, count: 7, step: [0, -.018, 0]}, {kind: radial, count: 30}]}\n  - {name: rerebrace,", 1)
	src, model, rigged := filepath.Join(dir, "guard.cad.yaml"), filepath.Join(dir, "guard.glb"), filepath.Join(dir, "rigged.glb")
	if err := os.WriteFile(src, []byte(buckled), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"cad", src, "-o", model}, {"rig", model, "-o", rigged}} {
		if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", args[0], code, stdout, stderr)
		}
	}
	doc, err := gltf.LoadFS(os.DirFS(dir), "rigged.glb")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		bone     string
		from, to float32
	}{{"LeftLowerLeg", 0.12, 0.36}, {"LeftUpperLeg", 0.54, 0.74}} {
		n, sum := 0, float32(0)
		for _, m := range doc.Meshes {
			for _, p := range m.Primitives {
				if doc.Materials[p.Material].Name != "mail" {
					continue
				}
				for v, at := range p.Positions {
					if at.X < 0.04 || at.X > 0.2 || at.Y < c.from || at.Y > c.to {
						continue
					}
					n++
					w := p.Weights0[v]
					for k, j := range p.Joints0[v] {
						if doc.Nodes[doc.Skins[0].Joints[j]].Name == c.bone {
							sum += [4]float32{w.X, w.Y, w.Z, w.W}[k]
						}
					}
				}
			}
		}
		if n == 0 || sum < 0.8*float32(n) {
			t.Errorf("the mail from %.2f to %.2f follows %s by %.2f at %d vertices", c.from, c.to, c.bone, sum/float32(max(n, 1)), n)
		}
	}
	if _, codes := rigCheckIssues(t, rigged); len(codes) > 0 {
		t.Errorf("rigcheck: errors %v", codes)
	}
}

<<<<<<< HEAD
// TestRigCADPlatesLap gives the guard thin arms, a couter bulkier than the plates it laps, and a tasset that hangs by a strap from the fauld. Each plate round the arm turns with the bone it lies along, not with the couter it touches, the plates of the hand with the hand, and the strap stays on the fauld when the thigh swings the tasset.
func TestRigCADPlatesLap(t *testing.T) {
	dir := t.TempDir()
	lapped := guardCAD
	for _, c := range [][2]string{
		{"radius: .047, from: [.14, 1.19, 0]", "radius: .035, from: [.14, 1.19, 0]"},
		{"outerRadius: .062, innerRadius: .054, height: .14, move: [0, -.13, 0]}", "outerRadius: .0605, innerRadius: .054, height: .16, move: [0, -.14, 0]}\n  - {name: couter, primitive: pipe, outerRadius: .068, innerRadius: .061, height: .18, move: [0, -.29, 0]}"},
		{"  - {name: gauntlet, primitive: box, size: [.05, .1, .09], move: [0, -.55, 0]}", "  - name: gauntlet\n    parts: [{name: palm, primitive: box, size: [.05, .1, .09], move: [0, -.55, 0]}, {name: thumb, primitive: box, size: [.02, .06, .02], move: [0, -.53, .06]}]"},
		{"  - {name: greave,", "  - name: tasset\n    parts: [{name: lame, primitive: box, size: [.1, .16, .01], move: [-.03, .76, .15]}, {name: strap, primitive: box, size: [.02, .12, .006], move: [-.03, .83, .135]}]\n  - {name: greave,"},
	} {
		if !strings.Contains(lapped, c[0]) {
			t.Fatalf("the guard has no %q", c[0])
		}
		lapped = strings.Replace(lapped, c[0], c[1], 1)
	}
	lapped += "- {name: fauld, material: steel, primitive: pipe, outerRadius: .165, innerRadius: .155, height: .14, scale: [1, 1, .8], move: [0, .9, 0]}\n"
	src, model, rigged := filepath.Join(dir, "guard.cad.yaml"), filepath.Join(dir, "guard.glb"), filepath.Join(dir, "rigged.glb")
	if err := os.WriteFile(src, []byte(lapped), 0o644); err != nil {
		t.Fatal(err)
	}
	var out string
	for _, args := range [][]string{{"cad", src, "-o", model}, {"rig", model, "-o", rigged, "-json"}} {
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", args[0], code, stdout, stderr)
		}
		out = stdout
	}
	var rep sceneautorig.AutoRigReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	// The left side's pieces by a place only they hold.
	for _, c := range []struct {
		what, bone string
		at         [3]float64
	}{
		{"rerebrace", "LeftUpperArm", [3]float64{0.231, 1.084, 0}}, {"vambrace", "LeftLowerArm", [3]float64{0.388, 0.902, 0}}, {"thumb", "LeftHand", [3]float64{0.486, 0.789, 0.06}},
		{"lame of the tasset", "LeftUpperLeg", [3]float64{0.07, 0.76, 0.15}}, {"fauld", "Chest", [3]float64{0, 0.9, 0}}, {"strap", "Chest", [3]float64{0.07, 0.83, 0.135}},
	} {
		found := false
		for _, p := range rep.Pieces {
			off := 0.0
			for a := range 3 {
				off = max(off, math.Abs((p.Min[a]+p.Max[a])/2-c.at[a]))
			}
			if off < 0.004 {
				found = true
				if !slices.Equal(p.Bones, []string{c.bone}) {
					t.Errorf("the %s follows %v, want %s", c.what, p.Bones, c.bone)
				}
			}
		}
		if !found {
			t.Errorf("no piece where the %s is: %+v", c.what, rep.Pieces)
		}
	}
	if _, codes := rigCheckIssues(t, rigged); len(codes) > 0 {
		t.Errorf("rigcheck: errors %v", codes)
	}
}

||||||| 5934a3d3fc
=======
// TestRigCADPlatesLap gives the guard thin arms, a couter bulkier than the plates it laps, and a tasset that hangs by a strap from the fauld. Each plate round the arm turns with the bone it lies along, not with the couter it touches, the plates of the hand with the hand, and the strap stays on the fauld when the thigh swings the tasset.
func TestRigCADPlatesLap(t *testing.T) {
	dir := t.TempDir()
	lapped := guardCAD
	for _, c := range [][2]string{
		{"radius: .047, from: [.14, 1.19, 0]", "radius: .035, from: [.14, 1.19, 0]"},
		{"outerRadius: .062, innerRadius: .054, height: .14, move: [0, -.13, 0]}", "outerRadius: .0605, innerRadius: .054, height: .16, move: [0, -.14, 0]}\n  - {name: couter, primitive: pipe, outerRadius: .068, innerRadius: .061, height: .18, move: [0, -.29, 0]}"},
		{"  - {name: gauntlet, primitive: box, size: [.05, .1, .09], move: [0, -.55, 0]}", "  - name: gauntlet\n    parts: [{name: palm, primitive: box, size: [.05, .1, .09], move: [0, -.55, 0]}, {name: thumb, primitive: box, size: [.02, .06, .02], move: [0, -.53, .06]}]"},
		{"  - {name: greave,", "  - name: tasset\n    parts: [{name: lame, primitive: box, size: [.1, .16, .01], move: [-.03, .76, .15]}, {name: strap, primitive: box, size: [.02, .12, .006], move: [-.03, .83, .13]}]\n  - {name: greave,"},
	} {
		if !strings.Contains(lapped, c[0]) {
			t.Fatalf("the guard has no %q", c[0])
		}
		lapped = strings.Replace(lapped, c[0], c[1], 1)
	}
	lapped += "- {name: fauld, material: steel, primitive: pipe, outerRadius: .165, innerRadius: .155, height: .14, scale: [1, 1, .8], move: [0, .9, 0]}\n"
	src, model, rigged := filepath.Join(dir, "guard.cad.yaml"), filepath.Join(dir, "guard.glb"), filepath.Join(dir, "rigged.glb")
	if err := os.WriteFile(src, []byte(lapped), 0o644); err != nil {
		t.Fatal(err)
	}
	var out string
	for _, args := range [][]string{{"cad", src, "-o", model}, {"rig", model, "-o", rigged, "-json"}} {
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", args[0], code, stdout, stderr)
		}
		out = stdout
	}
	var rep sceneautorig.AutoRigReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(err)
	}
	// The left side's pieces by a place only they hold.
	for _, c := range []struct {
		what, bone string
		at         [3]float64
	}{
		{"rerebrace", "LeftUpperArm", [3]float64{0.231, 1.084, 0}}, {"vambrace", "LeftLowerArm", [3]float64{0.388, 0.902, 0}}, {"thumb", "LeftHand", [3]float64{0.486, 0.789, 0.06}},
		{"lame of the tasset", "LeftUpperLeg", [3]float64{0.07, 0.76, 0.15}}, {"fauld", "Chest", [3]float64{0, 0.9, 0}}, {"strap", "Chest", [3]float64{0.07, 0.83, 0.13}},
	} {
		found := false
		for _, p := range rep.Pieces {
			off := 0.0
			for a := range 3 {
				off = max(off, math.Abs((p.Min[a]+p.Max[a])/2-c.at[a]))
			}
			if off < 0.004 {
				found = true
				if !slices.Equal(p.Bones, []string{c.bone}) {
					t.Errorf("the %s follows %v, want %s", c.what, p.Bones, c.bone)
				}
			}
		}
		if !found {
			t.Errorf("no piece where the %s is: %+v", c.what, rep.Pieces)
		}
	}
}

>>>>>>> fix/rig-plate-bones
// pageSculpt is a body in a coat to the knee with a cord round its hem.
const pageSculpt = `version: 1
name: page
resolution: 80
triangles: 12000
mirror: x
groups:
- {name: coat, surface: separate, resolution: 80}
- {name: trim, surface: separate, shells: member, resolution: 80}
frames:
- {name: arm, pos: [.13,1.13,-.005], rot: [0,0,-.85]}
primitives:
- {name: head, shape: ellipsoid, pos: [0,1.44,0], radii: [.125,.135,.135]}
- {name: neck, shape: capsule, a: [0,1.3,-.01], b: [0,1.17,-.01], radius: .042}
- {name: spine, shape: capsule, a: [0,.84,0], b: [0,1.12,0], radius: .06, radiusB: .04}
- {name: collarbone, shape: capsule, a: [0,1.12,0], b: [.13,1.13,0], radius: .035}
- {name: armInside, frame: arm, shape: capsule, a: [0,0,0], b: [.48,0,0], radius: .032, radiusB: .028}
- {name: palm, frame: arm, shape: ellipsoid, pos: [.5,0,.004], radii: [.06,.026,.046]}
- {name: hips, shape: ellipsoid, pos: [0,.82,0], radii: [.1,.085,.08], k: .03}
- {name: leg, shape: tube, points: [{pos: [.07,.8,0], radius: .082}, {pos: [.085,.47,.005], radius: .052}, {pos: [.09,.1,-.01], radius: .046}]}
- {name: foot, shape: ellipsoid, pos: [.095,.055,.045], radii: [.056,.055,.11], k: .03}
- {name: coatChest, group: coat, shape: ellipsoid, pos: [0,1.07,0], radii: [.145,.14,.11]}
- {name: coatWaist, group: coat, shape: ellipsoid, pos: [0,.93,0], radii: [.125,.13,.105], k: .05}
- {name: coatSkirt, group: coat, shape: capsule, a: [0,.84,0], b: [0,.4,0], radius: .168, radiusB: .215, k: .05}
- {name: hollow, group: coat, op: subtract, k: 0, shape: capsule, a: [0,.76,0], b: [0,.4,0], radius: .15, radiusB: .19}
- {name: hemCut, group: coat, op: subtract, k: .004, shape: box, pos: [0,.2,0], size: [.8,.5,.8]}
- {name: shoulder, group: coat, shape: sphere, pos: [.125,1.13,-.005], radius: .062, k: .04}
- {name: sleeve, group: coat, frame: arm, shape: capsule, a: [.02,0,0], b: [.42,0,0], radius: .058, radiusB: .052, k: .02}
- {name: hem, group: trim, mirror: false, shape: torus, pos: [0,.45,0], radius: .206, tubeRadius: .012}
`

// TestRigSkirtPlates rigs a figure whose tabard swings on chains: the belt and the fauld that go round the hips and touch it do not swing with it, and each tasset swings on a chain of its own side.
func TestRigSkirtPlates(t *testing.T) {
	rep, rigged := sculptAndRig(t, squireSculpt)
	rings, tassets := 0, map[string]bool{}
	for _, p := range rep.Pieces {
		switch {
		case p.Max[0] < 0 || p.Min[0] > 0:
			if len(p.Bones) != 1 || !strings.HasPrefix(p.Bones[0], "Skirt") || strings.HasPrefix(p.Bones[0], "Skirt0") {
				t.Errorf("the tasset at %v..%v follows %v, want a chain at its side", p.Min, p.Max, p.Bones)
			}
			tassets[strings.Join(p.Bones, " ")] = true
			continue
		case p.Name == "plate" || p.Name == "cloth" && p.Min[1] > 0.85:
			rings++
			if len(p.Bones) == 1 && p.Bones[0] != "Hips" {
				t.Errorf("the %s at %v..%v follows %v as one, want the hips or what goes round them", p.Name, p.Min, p.Max, p.Bones)
			}
		}
	}
	if rings != 2 || len(tassets) != 2 {
		t.Errorf("%d rings and tassets on %v, want two of each", rings, tassets)
	}
	if _, codes := rigCheckIssues(t, rigged); len(codes) > 0 {
		t.Errorf("rigcheck: errors %v", codes)
	}
}

// TestRigHemTrim rigs a coat that swings on chains with a cord round its hem: the cord swings with the coat and does not hang from the hips as a hoop.
func TestRigHemTrim(t *testing.T) {
	rep, rigged := sculptAndRig(t, pageSculpt)
	found := false
	for _, p := range rep.Pieces {
		if p.Name == "trim" {
			found = true
			if len(p.Bones) > 0 {
				t.Errorf("the cord follows %v as one, want the coat's weights", p.Bones)
			}
		}
	}
	if !found {
		t.Errorf("no cord among %+v", rep.Pieces)
	}
	if _, codes := rigCheckIssues(t, rigged); len(codes) > 0 {
		t.Errorf("rigcheck: errors %v", codes)
	}
}

// sculptAndRig sculpts the source and rigs it with no landmark or binding, and returns the report and the rigged file.
func sculptAndRig(t *testing.T, source string) (sceneautorig.AutoRigReport, string) {
	t.Helper()
	dir := t.TempDir()
	src, model, rigged := filepath.Join(dir, "figure.sculpt.yaml"), filepath.Join(dir, "figure.glb"), filepath.Join(dir, "rigged.glb")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", model); code != clicore.ExitOK {
		t.Fatalf("sculpt: exit %d, %s", code, stderr)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "rig", model, "-o", rigged, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("rig: exit %d, %s", code, stderr)
	}
	var rep sceneautorig.AutoRigReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatal(err)
	}
	return rep, rigged
}

// astronautSculpt is a barrel of a suit in one solid with its arms and legs, with a helmet, boots, a pack and a panel on its chest.
const astronautSculpt = `version: 1
name: astronaut
resolution: 112
triangles: 14000
mirror: x
groups:
- {name: suit, surface: separate, resolution: 112}
- {name: boots, surface: separate, resolution: 80}
- {name: helmet, surface: separate, resolution: 72}
- {name: pack, surface: separate, shells: member, resolution: 72}
- {name: panel, surface: separate, shells: member, resolution: 80}
frames:
- {name: arm, pos: [.195,.825,-.01], rot: [0,0,-.85]}
primitives:
- {name: chest, group: suit, shape: ellipsoid, mirror: false, pos: [0,.745,0], radii: [.232,.2,.19]}
- {name: belly, group: suit, shape: ellipsoid, mirror: false, pos: [0,.54,.005], radii: [.248,.2,.212], k: .06}
- {name: leg, group: suit, shape: tube, k: .02, points: [{pos: [.125,.44,0], radius: .112}, {pos: [.132,.28,0], radius: .1}, {pos: [.137,.12,-.005], radius: .092}]}
- {name: sleeve, group: suit, shape: tube, frame: arm, k: .03, points: [{pos: [0,0,0], radius: .096}, {pos: [.1,0,0], radius: .092}, {pos: [.2,0,0], radius: .08}, {pos: [.33,0,0], radius: .076}]}
- {name: palm, group: suit, frame: arm, shape: ellipsoid, k: .006, pos: [.405,0,0], radii: [.1,.05,.08]}
- {name: shaft, group: boots, shape: capsule, a: [.137,.15,-.008], b: [.137,.09,-.005], radius: .108}
- {name: foot, group: boots, shape: ellipsoid, pos: [.142,.03,.055], radii: [.118,.112,.18], k: .03}
- {name: sole, group: boots, shape: box, op: subtract, k: .004, mirror: false, pos: [0,-.1,0], size: [.8,.2,.8]}
- {name: top, group: boots, shape: box, op: subtract, k: .004, mirror: false, pos: [0,.3,0], size: [.8,.2,.8]}
- {name: shell, group: helmet, shape: sphere, mirror: false, pos: [0,1.2,0], radius: .28}
- {name: pack, group: pack, shape: box, mirror: false, pos: [0,.7,-.265], size: [.3,.36,.2], round: .05}
- {name: tank, group: pack, shape: capsule, k: 0, a: [.205,.64,-.275], b: [.205,.82,-.275], radius: .046}
- {name: port, group: pack, shape: capsule, k: 0, a: [.13,.88,-.25], b: [.135,.925,-.25], radius: .034}
- {name: box, group: panel, shape: box, mirror: false, pos: [0,.7,.2], size: [.2,.13,.05], round: .018}
- {name: button, group: panel, shape: sphere, k: 0, pos: [.05,.67,.235], radius: .018}
`

// TestRigBarrelSuit rigs a stout astronaut with no flags: its shoulders are up where the arms go in, the panel and its buttons turn with one bone of the trunk, the pack with its tanks with the chest, and a raised arm does not pull at the suit's waist.
func TestRigBarrelSuit(t *testing.T) {
	dir := t.TempDir()
	src, model, rigged := clitest1.WriteTestFile(t, filepath.Join(dir, "astronaut.sculpt.yaml"), astronautSculpt), filepath.Join(dir, "astronaut.glb"), filepath.Join(dir, "rigged.glb")
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
		}
		return stdout
	}
	run("sculpt", src, "-o", model)
	var rep sceneautorig.AutoRigReport
	if err := json.Unmarshal([]byte(run("rig", model, "-o", rigged, "-json")), &rep); err != nil {
		t.Fatal(err)
	}
	for _, l := range rep.Landmarks {
		if strings.HasPrefix(l.Name, "shoulder") && (l.Pos[1] < 0.79 || math.Abs(l.Pos[0]) < 0.12) {
			t.Errorf("%s is at %.3f, want it near 0.2, 0.82", l.Name, l.Pos)
		}
	}
	panel := ""
	for _, p := range rep.Pieces {
		switch p.Name {
		case "pack":
			if !slices.Equal(p.Bones, []string{"Chest"}) {
				t.Errorf("a part of the pack follows %v", p.Bones)
			}
		case "panel":
			if len(p.Bones) != 1 || p.Bones[0] != "Spine" && p.Bones[0] != "Chest" || panel != "" && panel != p.Bones[0] {
				t.Errorf("a part of the panel follows %v, another %s", p.Bones, panel)
				continue
			}
			panel = p.Bones[0]
		}
	}
	check, codes := rigCheckIssues(t, rigged)
	if len(codes) > 0 {
		t.Errorf("rigcheck: errors %v: %+v", codes, check.Issues)
	}
	data, err := os.ReadFile(rigged)
	if err != nil {
		t.Fatal(err)
	}
	arms := map[byte]bool{}
	for k, name := range skinJoints(t, data) {
		if strings.Contains(name, "Arm") || strings.Contains(name, "Shoulder") {
			arms[byte(k)] = true
		}
	}
	waist := 0
	eachSkinVertex(t, data, func(pos [3]float32, joints []byte, weights [4]float32) {
		if pos[1] < 0.5 || pos[1] > 0.58 || math.Abs(float64(pos[0])) > 0.25 {
			return
		}
		waist++
		for k, j := range joints {
			if arms[j] && weights[k] > 0.05 {
				t.Fatalf("the waist at %.3f follows an arm by %.2f", pos, weights[k])
			}
		}
	})
	if len(arms) != 6 || waist < 50 {
		t.Errorf("%d arm bones and %d vertices of the waist", len(arms), waist)
	}
}

// skinJoints names the joints of a .glb's first skin.
func skinJoints(t *testing.T, data []byte) []string {
	t.Helper()
	var doc struct {
		Nodes []struct{ Name string }
		Skins []struct{ Joints []int }
	}
	if err := json.Unmarshal(data[20:20+int(binary.LittleEndian.Uint32(data[12:]))], &doc); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range doc.Skins[0].Joints {
		out = append(out, doc.Nodes[n].Name)
	}
	return out
}
