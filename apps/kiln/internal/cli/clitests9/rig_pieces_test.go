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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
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
