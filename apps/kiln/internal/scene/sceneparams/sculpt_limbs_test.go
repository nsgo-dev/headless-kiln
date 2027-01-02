package sceneparams

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// limbSrc is a body with one side's leg, a mirrored tube along two bones, and a mirrored foot on the second.
const limbSrc = `version: 1
name: crab
resolution: 64
smoothness: 0.02
mirror: x
bones:
  - {name: body, head: [0, 0.4, 0], tail: [0, 0.6, 0]}
  - {name: thigh.L, parent: body, head: [0.15, 0.45, 0], tail: [0.4, 0.5, 0], mirror: true}
  - {name: shin.L, parent: thigh.L, head: [0.4, 0.5, 0], tail: [0.5, 0.05, 0], mirror: true}
primitives:
  - {shape: ellipsoid, pos: [0, 0.45, 0], radii: [0.2, 0.12, 0.2], bone: body}
  - {name: leg, shape: tube, points: [{pos: [0.12, 0.45, 0], radius: 0.04}, {pos: [0.4, 0.5, 0], radius: 0.04}, {pos: [0.5, 0.05, 0], radius: 0.04}], bones: [{t: 0, bone: body}, [0.35, thigh.L], [0.8, shin.L]]}
  - {name: foot, shape: sphere, pos: [0.5, 0.05, 0.03], radius: 0.05, bone: shin.L}
`

func compileLimbs(t *testing.T, src string) (*scenesculpt.SculptDoc, *sceneclothedit2.SculptField, error) {
	t.Helper()
	doc, ds := ParseSculpt("crab.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	return doc, f, err
}

// TestSculptMirroredLimb checks that a mirrored tube with bones and bones with mirror: true build a creature from one side: the other side's bones are the reflections of the first's, under each other, and the reflected surface has the same weights on them as the surface it reflects.
func TestSculptMirroredLimb(t *testing.T) {
	doc, f, err := compileLimbs(t, limbSrc)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.Bones); n != 5 || f.Bones[3].Name != "thigh.R" || f.Bones[3].Parent != 0 || f.Bones[4].Name != "shin.R" || f.Bones[4].Parent != 3 || f.Bones[4].Head != [3]float64{-0.4, 0.5, 0} {
		t.Fatalf("bones = %+v", f.Bones)
	}
	if ds := sceneclothedit2.SculptNoteDiagnostics("crab.sculpt.yaml", []byte(limbSrc), f); len(ds) > 0 {
		t.Errorf("warnings %+v", ds)
	}
	sc, skin := skinSculpt(t, doc, math3d.Mat4Identity())
	for _, b := range skin.Bones {
		if b.InfluencedVertices == 0 {
			t.Errorf("bone %s weights nothing", b.Name)
		}
	}
	p := &sc.Built.Drawables[0].Parts[0]
	at := map[math3d.Vec3]int{}
	for v, pos := range p.Mesh.Positions {
		at[pos] = v
	}
	other := []uint16{0, 3, 4, 1, 2}
	pairs := 0
	for v, pos := range p.Mesh.Positions {
		if pos.X <= 0.01 {
			continue
		}
		w, ok := at[math3d.Vec3{X: -pos.X, Y: pos.Y, Z: pos.Z}]
		if !ok {
			continue
		}
		pairs++
		for b := range uint16(5) {
			if l, r := boneWeight(p, v, b), boneWeight(p, w, other[b]); math.Abs(float64(l-r)) > 1e-3 {
				t.Fatalf("at %v bone %d weighs %v, its reflection %v", pos, b, l, r)
			}
		}
	}
	if pairs < 100 {
		t.Errorf("only %d vertices have a reflection", pairs)
	}
}

// TestSculptMirroredLimbNames checks the other ways a mirrored tube finds its reflection's bones, declared namesakes and mirrorBones, and that each way to miss them is an error with a fix on the line at fault.
func TestSculptMirroredLimbNames(t *testing.T) {
	declared := strings.NewReplacer(", mirror: true}\n  - {name: shin.L", "}\n  - {name: thigh.R, parent: body, head: [-0.15, 0.45, 0], tail: [-0.4, 0.5, 0]}\n  - {name: shin.R, parent: thigh.R, head: [-0.4, 0.5, 0], tail: [-0.5, 0.05, 0]}\n  - {name: shin.L", "0.05, 0], mirror: true}", "0.05, 0]}").Replace(limbSrc)
	_, f, err := compileLimbs(t, declared)
	if err != nil {
		t.Fatal(err)
	}
	// The foot is a single bone's, which keeps following it on both sides, as it did before mirrored tubes took bones, but not silently.
	ds := sceneclothedit2.SculptNoteDiagnostics("crab.sculpt.yaml", []byte(declared), f)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptMirrorBone || ds[0].Field != "primitives[2].bone" || !strings.Contains(ds[0].Fix, "mirrorBone: shin.R") {
		t.Errorf("a foot without mirrorBone warns %+v", ds)
	}

	named := strings.NewReplacer("thigh.R", "b1", "shin.R", "b2", "[0.8, shin.L]]", "[0.8, shin.L]], mirrorBones: [body, b1, b2]", "bone: shin.L", "bone: shin.L, mirrorBone: b2").Replace(declared)
	if _, _, err := compileLimbs(t, named); err != nil {
		t.Errorf("mirrorBones: %v", err)
	}
	for _, c := range []struct{ name, src, field string }{
		{"no namesake", strings.Replace(named, ", mirrorBones: [body, b1, b2]", "", 1), "primitives[1].bones[1]"},
		{"too few", strings.Replace(named, "[body, b1, b2]", "[body, b1]", 1), "primitives[1].mirrorBones"},
		{"unknown", strings.Replace(named, "[body, b1, b2]", "[body, b1, b9]", 1), "primitives[1].mirrorBones[2]"},
		{"no side", strings.NewReplacer("thigh.L", "thigh", ", mirror: true", "").Replace(limbSrc), "primitives[1].bones[1]"},
		{"bone without a side", strings.NewReplacer("thigh.L", "thigh").Replace(limbSrc), "bones[1].mirror"},
		{"both declared and mirrored", strings.Replace(limbSrc, "primitives:\n", "  - {name: shin.R, head: [0, 0, 0], tail: [0, 1, 0]}\nprimitives:\n", 1), "bones[2].mirror"},
		{"no plane", strings.Replace(limbSrc, "mirror: x\n", "", 1), "bones[1].mirror"},
		{"not mirrored", strings.Replace(named, "shape: tube", "shape: tube, mirror: false", 1), "primitives[1].mirrorBones"},
		{"not a tube", strings.Replace(named, "mirrorBone: b2", "mirrorBones: [b2]", 1), "primitives[2].mirrorBones"},
	} {
		_, _, err := compileLimbs(t, c.src)
		if err == nil {
			t.Errorf("%s: compiled", c.name)
			continue
		}
		if d := scenesculpt.SculptDiagnostic("crab.sculpt.yaml", []byte(c.src), err); d.Field != c.field || d.Line == 0 {
			t.Errorf("%s: %s on line %d: %s, want it on %s", c.name, d.Field, d.Line, d.Message, c.field)
		}
	}
}

// TestSculptBoneChain checks that one entry of bones with along writes the bones of a tube, that they lie where ones written by hand do and bind the same surface, with their reflections, and that each way to get one wrong is an error on its line.
func TestSculptBoneChain(t *testing.T) {
	const bound, chain = ", bones: [{t: 0, bone: body}, [0.35, thigh.L], [0.8, shin.L]]", "  - {name: leg.L, parent: body, along: leg, count: 3, mirror: true}\n"
	cut := strings.Index(limbSrc, "  - {name: thigh.L")
	src := limbSrc[:cut] + chain + limbSrc[strings.Index(limbSrc, "primitives:"):]
	src = strings.NewReplacer(bound, "", "bone: shin.L", "bone: leg3.L").Replace(src)
	_, f, err := compileLimbs(t, src)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, b := range f.Bones {
		names = append(names, b.Name)
	}
	if got := strings.Join(names, " "); got != "body leg1.L leg2.L leg3.L leg1.R leg2.R leg3.R" {
		t.Fatalf("bones %s", got)
	}
	if b := f.Bones; b[1].Parent != 0 || b[2].Parent != 1 || b[3].Parent != 2 || b[6].Parent != 5 || b[1].Tail != b[2].Head || b[1].Head != [3]float64{0.12, 0.45, 0} || scenesculpt.Dist3(b[3].Tail, [3]float64{0.5, 0.05, 0}) > 1e-9 {
		t.Errorf("bones %+v", b)
	}
	byHand := strings.Replace(src, chain, "", 1)
	rows := ""
	for k, b := range f.Bones[1:4] {
		rows += fmt.Sprintf("  - {name: %s, parent: %s, head: [%v, %v, %v], tail: [%v, %v, %v], mirror: true}\n", b.Name, names[k], b.Head[0], b.Head[1], b.Head[2], b.Tail[0], b.Tail[1], b.Tail[2])
	}
	byHand = strings.NewReplacer("primitives:\n", rows+"primitives:\n", "radius: 0.04}]}", "radius: 0.04}], bones: [[0.16666666666666666, leg1.L], [0.5, leg2.L], [0.8333333333333334, leg3.L]]}").Replace(byHand)
	skin := func(src string) []math3d.Vec4 {
		doc, _, err := compileLimbs(t, src)
		if err != nil {
			t.Fatal(err)
		}
		sc, _ := skinSculpt(t, doc, math3d.Mat4Identity())
		return sc.Built.Drawables[0].Parts[0].Skin.Weights
	}
	if a, b := skin(src), skin(byHand); !slices.Equal(a, b) {
		t.Errorf("the chain weights %d vertices otherwise than the same bones written by hand, %d", len(a), len(b))
	}
	for _, c := range []struct{ old, new, field string }{
		{"along: leg", "along: arm", "bones[1].along"},
		{"along: leg", "along: foot", "bones[1].along"},
		{"count: 3", "count: 0", "bones[1].count"},
		{"count: 3", "count: 128", "bones"},
		{", along: leg", "", "bones[1].count"},
		{"count: 3", "count: 3, head: [0, 1, 0]", "bones[1].along"},
		{chain, chain + strings.Replace(chain, "name: leg.L", "name: again.L", 1), "bones[2].along"},
		{", mirror: true}\nprimitives", "}\nprimitives", "bones[1].along"},
	} {
		if !strings.Contains(src, c.old) {
			t.Fatalf("no %q", c.old)
		}
		_, _, err := compileLimbs(t, strings.Replace(src, c.old, c.new, 1))
		if err == nil {
			t.Errorf("%s: compiled", c.new)
		} else if d := scenesculpt.SculptDiagnostic("crab.sculpt.yaml", []byte(src), err); d.Field != c.field {
			t.Errorf("%s: %s: %s, want it on %s", c.new, d.Field, d.Message, c.field)
		}
	}
}

// TestSculptErrorsTogether checks that a file with many mistakes reports each of them, in line order, that a mistake another one causes is left out, and that a script's hundred copies of one mistake stay few.
func TestSculptErrorsTogether(t *testing.T) {
	src := `version: 1
mirror: x
smoothness: 0.02
roughness: 3
materials:
  - {name: stone, surface: cracked-ston}
  - {name: hide, color: brown, coats: [mos]}
bones:
  - {name: body, head: [0, 0, 0], tail: [0, 0, 0]}
  - {name: leg, parent: hips, head: [0.2, 0, 0], tail: [0.4, 0, 0], mirror: true}
groups:
  - {name: g, op: merge}
primitives:
  - {shape: sphere, radius: 0.3, material: ston}
  - {name: horn, shape: tube, points: [{pos: [0, 0, 0], radius: 0.02}]}
  - {shape: sphere, radius: -1, group: g}
  - {shape: sphere, radius: 0.05, pos: [0, 2, 0], snap: {dir: [0, 0, 1]}}
  - {shape: sphere, radius: 0.1, bone: bdy}
  - {shape: cube, op: subtract}
`
	doc, _, err := compileLimbs(t, src)
	if err == nil {
		t.Fatal("compiled")
	}
	ds := sceneclothedit2.SculptErrorDiagnostics(t.Context(), "crab.sculpt.yaml", []byte(src), doc, 0, err)
	want := []string{"roughness", "materials[0].surface", "materials[1].color", "materials[1].coats[0].name", "bones[0].tail", "bones[1].parent", "bones[1].mirror", "groups[0].op", "primitives[0].material", "primitives[1].points", "primitives[2].radius", "primitives[4].bone", "primitives[5].shape"}
	var got []string
	for _, d := range ds {
		got = append(got, d.Field)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("errors on\n%v, want\n%v", got, want)
	}

	many := "version: 1\nprimitives:\n" + strings.Repeat("  - {shape: sphere}\n", 100)
	doc, _, err = compileLimbs(t, many)
	if ds := sceneclothedit2.SculptErrorDiagnostics(t.Context(), "crab.sculpt.yaml", []byte(many), doc, 0, err); len(ds) != scenesculpt.SculptMaxErrors || !strings.Contains(ds[len(ds)-1].Message, "more errors follow") {
		t.Errorf("100 bad primitives give %d errors, the last %q", len(ds), ds[len(ds)-1].Message)
	}
	paints := "version: 1\nprimitives:\n  - {shape: sphere, radius: 1}\n" + strings.Repeat("  - {shape: sphere, op: paint, radius: 1, color: '#ff0000', k: 0.1}\n", 100)
	_, f, err := compileLimbs(t, paints)
	if err != nil {
		t.Fatal(err)
	}
	if ds := sceneclothedit2.SculptNoteDiagnostics("crab.sculpt.yaml", []byte(paints), f); len(ds) != 1 || !strings.Contains(ds[0].Message, "99 more primitives") {
		t.Errorf("100 paints with k warn %+v", ds)
	}
}
