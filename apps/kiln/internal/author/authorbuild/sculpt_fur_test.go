package authorbuild

import (
	"context"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// plush is a white ball with a tail, an eye in a group of its own, a painted nose and a collar, FUR standing for its fur keys.
const plush = `version: 1
name: plush
resolution: 48
triangles: 3000
color: '#ffffff'
FUR
materials:
- {name: eye, color: '#101010', roughness: .1}
- {name: nose, color: '#301010', roughness: .6}
- {name: wool, color: '#c02020', WOOL}
groups:
- {name: hard, surface: separate}
bones:
- {name: body, head: [0,.2,0], tail: [0,.5,0]}
- {name: tail, parent: body, head: [0,.3,-.25], tail: [0,.3,-.5]}
primitives:
- {shape: sphere, pos: [0,.3,0], radius: .3, bone: body}
- {shape: capsule, a: [0,.3,-.25], b: [0,.3,-.5], radius: .08, bone: tail, k: .05}
- {op: paint, shape: sphere, pos: [0,.3,.3], radius: .06, material: nose, colorBlend: 0}
- {shape: sphere, pos: [.12,.42,.23], radius: .05, material: eye, group: hard, bone: body}
- {shape: torus, pos: [0,.1,0], radius: .25, tubeRadius: .02, material: wool, group: hard, bone: body}
`

func buildPlush(t *testing.T, fur, wool, format string) (*SculptBuild, *SculptReport) {
	t.Helper()
	var rep SculptReport
	o := DefaultSculptOptions()
	o.Format = format
	b, err := BuildSculpt(context.Background(), "plush.sculpt.yaml", []byte(strings.NewReplacer("FUR", fur, "WOOL", wool).Replace(plush)), o, &rep)
	if err != nil {
		t.Fatal(err)
	}
	return b, &rep
}

// TestSculptFur checks the fur key: one line grows one skinned part over the fused body and not over its eye, nose or collar, a material's own fur covers a separate group, and the build without the key is as it was.
func TestSculptFur(t *testing.T) {
	bare, rep := buildPlush(t, "", "roughness: .8", "glb")
	if len(rep.Fur) != 0 {
		t.Fatalf("a sculpt without the key grew %+v", rep.Fur)
	}
	was := len(bare.Scene.Built.Drawables[0].Parts)

	b, rep := buildPlush(t, "fur: .03", "roughness: .8", "glb")
	d := b.Scene.Built.Drawables[0]
	if len(rep.Fur) != 1 || len(d.Parts) != was+1 || !slices.Equal(rep.Fur[0].Materials, []string{"default"}) {
		t.Fatalf("%d parts, was %d: %+v %v", len(d.Parts), was, rep.Fur, rep.Diagnostics)
	}
	p := &d.Parts[was]
	shells := furcoat.Shells(p)
	if shells != rep.Fur[0].Shells || p.Skin == nil || rep.Triangles != 3000 && rep.Triangles > 3100 {
		t.Fatalf("a coat of %d shells, skin %t, over %d triangles: %+v", shells, p.Skin != nil, rep.Triangles, rep.Fur[0])
	}
	n := len(p.Mesh.Positions) / shells
	tail := false
	for v := range n {
		q := p.Mesh.Positions[(shells-1)*n+v]
		root := p.Mesh.Positions[v]
		stands := q.Sub(root).Len()
		if d := q.Sub(vec(.12, .42, .23)).Len(); d < .05 && stands > .003 {
			t.Fatalf("fur reaches %.3f m into the eye", .05-d)
		}
		if d := root.Sub(vec(0, .3, .3)).Len(); d < .05 && stands > .006 {
			t.Fatalf("fur of %.3f m stands on the nose", stands)
		}
		tail = tail || q.Z < -.5 && p.Skin.Weights[v].X > .5 && p.Skin.Joints[v][0] == 1
	}
	if !tail {
		t.Error("no fur moves with the tail")
	}

	// The collar asks for its own, longer and redder; a mapping changes the coat, and false keeps the body bare.
	_, rep = buildPlush(t, "fur: {length: .02, clump: .8}", "fur: {colors: ['#ff0000']}", "glb")
	if len(rep.Fur) != 1 || !slices.Equal(rep.Fur[0].Materials, []string{"default", "wool"}) {
		t.Errorf("fur on the body and the collar: %+v", rep.Fur)
	}
	_, rep = buildPlush(t, "fur: false", "fur: {length: .01, clump: 0}", "glb")
	if len(rep.Fur) != 1 || !slices.Equal(rep.Fur[0].Materials, []string{"wool"}) {
		t.Errorf("fur on the collar alone: %+v", rep.Fur)
	}
	_, rep = buildPlush(t, "fur: true", "fur: {clump: 1}", "glb")
	if len(rep.Fur) != 2 || rep.Fur[0].Length < .02 || rep.Fur[0].Length > .04 {
		t.Errorf("two coats of the usual length: %+v", rep.Fur)
	}

	_, rep = buildPlush(t, "fur: .03", "roughness: .8", "fbx")
	if len(rep.Fur) != 0 || !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeSculptFurDropped }) {
		t.Errorf("an .fbx says nothing of the fur it leaves out: %+v", rep.Diagnostics)
	}
}

// TestSculptFurErrors checks that a wrong fur key is refused where it stands.
func TestSculptFurErrors(t *testing.T) {
	for fur, field := range map[string]string{
		"fur: -1":                        "fur.length",
		"fur: {clump: 2}":                "fur.clump",
		"fur: {comb: [0,0,9]}":           "fur.comb",
		"fur: {colors: [red]}":           "fur.colors[0]",
		"fur: {comb: [[[0,0,0]]]}":       "fur.comb[0]",
		"fur: {triangles: 3}":            "fur.triangles",
		"fur: {lenght: .1}":              "fur.lenght",
		"fur: {colors: ['#fff','#000']}": "fur.colors[0]",
	} {
		_, rep := buildPlush(t, fur, "roughness: .8", "glb")
		if !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.Severity == diag.Error && d.Field == field }) {
			t.Errorf("%s: %+v, want an error at %s", fur, rep.Diagnostics, field)
		}
	}
}

// otterish is an animal whose body is named fur but is as glossy as lacquer, with a cream belly, a painted nose, an eye, arms and a shirt in groups of their own.
const otterish = `version: 1
name: animal
resolution: 64
triangles: 9000
materials:
- {name: fur, color: '#6e4830', roughness: .3, clearcoat: .2 FUR}
- {name: cream, color: '#f3e2c4', roughness: .42, clearcoat: .3}
- {name: nose, color: '#201010', roughness: .2}
- {name: eye, color: '#101010', roughness: .1}
- {name: white, color: '#ffffff', roughness: .8}
- {name: KIND, color: '#c02020', roughness: .9}
groups:
- {name: hard, surface: separate}
- {name: arm, surface: separate}
- {name: shirt, surface: separate}
primitives:
- {shape: ellipsoid, pos: [0,.4,0], radii: [.2,.4,.2]}
- {shape: sphere, pos: [0,.9,0], radius: .22, k: .05, material: fur}
- {shape: ellipsoid, pos: [0,.4,.05], radii: [.15,.3,.18], material: cream, k: .02}
- {shape: ellipsoid, pos: [0,.4,-.05], radii: [.21,.39,.18], material: fur, k: .02}
- {op: paint, shape: sphere, pos: [0,.88,.22], radius: .05, material: nose, colorBlend: 0}
- {shape: sphere, pos: [.08,.97,.19], radius: .03, material: eye, group: hard}
- {shape: capsule, a: [.2,.6,0], b: [.45,.4,0], radius: .05, material: fur, group: arm}
- {shape: sphere, pos: [.47,.38,0], radius: .06, material: white, group: arm}
- {shape: torus, pos: [0,.6,0], radius: .24, tubeRadius: .03, material: white, group: shirt}
`

// TestNamedFur checks the fur a material's name grows: short fur on the animal and its markings, whose gloss goes, not on its nose, its eye or its shirt, and none where the file says so, a person wears it or the model is low-poly.
func TestNamedFur(t *testing.T) {
	build := func(fur, kind, format string, edit ...string) (*SculptBuild, *SculptReport) {
		t.Helper()
		var rep SculptReport
		o := DefaultSculptOptions()
		o.Format = format
		src := strings.NewReplacer(append(edit, " FUR", fur, "KIND", kind)...).Replace(otterish)
		b, err := BuildSculpt(context.Background(), "animal.sculpt.yaml", []byte(src), o, &rep)
		if err != nil {
			t.Fatal(err)
		}
		if b == nil {
			t.Fatalf("%+v", rep.Diagnostics)
		}
		return b, &rep
	}
	b, rep := build("", "red", "glb")
	if len(rep.Fur) != 1 || !rep.Fur[0].Named || !slices.Equal(rep.Fur[0].Materials, []string{"fur", "cream", "white"}) || rep.Fur[0].Triangles > rep.Triangles {
		t.Fatalf("fur %+v on %d triangles, %v", rep.Fur, rep.Triangles, rep.Diagnostics)
	}
	d := b.Scene.Built.Drawables[0]
	coat := &d.Parts[len(d.Parts)-1]
	n := len(coat.Mesh.Positions) / furcoat.Shells(coat)
	arm := false
	for v := range n {
		root := coat.Mesh.Positions[v]
		stands := coat.Mesh.Positions[len(coat.Mesh.Positions)-n+v].Sub(root).Len()
		// The corners of so coarse a coat stand well off the arm, whose radius is 5 cm, for the sides between them to clear it.
		arm = arm || root.Sub(vec(.35, .48, 0)).Len() < .09 && stands > .01
		if root.Sub(vec(0, .88, .22)).Len() < .03 && stands > .006 {
			t.Fatalf("fur of %.3f m stands on the painted nose", stands)
		}
		// The arm starts inside the shirt on one side.
		if at := root.Sub(vec(0, .6, 0)); at.X < 0 && at.Y > -.02 && at.Y < .02 && at.Len() > .255 && at.Len() < .28 {
			t.Fatalf("fur on the shirt at %v", root)
		}
	}
	if !arm {
		t.Error("no fur on the arm")
	}
	for _, s := range b.Field.Materials {
		if (s.Name == "fur" || s.Name == "cream") && (s.Mat.Roughness < dryRoughness || s.Mat.Clearcoat > 0) {
			t.Errorf("%s keeps its gloss under the fur: %g, %g", s.Name, s.Mat.Roughness, s.Mat.Clearcoat)
		}
	}

	if _, rep = build("", "skin", "glb"); len(rep.Fur) != 1 || !slices.Equal(rep.Fur[0].Materials, []string{"fur"}) {
		t.Errorf("fur a person wears: %+v", rep.Fur)
	}
	for what, r := range map[string]*SculptReport{
		"fur: none on the material": second(build(", fur: none", "red", "glb")),
		"fur: none on the document": second(build("", "red", "glb", "name: animal", "name: animal\nfur: none")),
		"a low-poly sculpt":         second(build("", "red", "glb", "triangles: 9000", "triangles: 2000")),
		"an .fbx":                   second(build("", "red", "fbx")),
	} {
		if len(r.Fur) != 0 || slices.ContainsFunc(r.Diagnostics, func(d diag.Diagnostic) bool { return d.Code == diag.CodeSculptFurDropped }) {
			t.Errorf("%s: fur %+v, %v", what, r.Fur, r.Diagnostics)
		}
	}
	// A key on the document is the document's fur, on the glossy body too.
	if _, rep = build("", "red", "glb", "name: animal", "name: animal\nfur: .03"); len(rep.Fur) != 1 || rep.Fur[0].Named || rep.Fur[0].Length != .03 || !slices.Contains(rep.Fur[0].Materials, "fur") {
		t.Errorf("the document's fur: %+v", rep.Fur)
	}
}

// TestPaintedFace checks that the fur of a face leaves a thin painted mouth clear, and that a wide marking of the same colour on it, or a line as thin far from the face, wears it.
func TestPaintedFace(t *testing.T) {
	var rep SculptReport
	o := DefaultSculptOptions()
	o.Format = "glb"
	src := strings.NewReplacer(" FUR", "", "KIND", "red").Replace(otterish) + `- {op: paint, shape: capsule, a: [-.05,.8,.2], b: [.05,.8,.2], radius: .006, color: '#201010', colorBlend: 0}
- {op: paint, shape: capsule, a: [-.05,.3,.22], b: [.05,.3,.22], radius: .006, color: '#201010', colorBlend: 0}
- {op: paint, shape: sphere, pos: [-.15,1.03,.08], radius: .05, color: '#201010', colorBlend: 0}
`
	b, err := BuildSculpt(context.Background(), "animal.sculpt.yaml", []byte(src), o, &rep)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || len(rep.Fur) != 1 || rep.Fur[0].MapWidth == 0 {
		t.Fatalf("%+v %v", rep.Fur, rep.Diagnostics)
	}
	d := b.Scene.Built.Drawables[0]
	p := &d.Parts[len(d.Parts)-1]
	n := len(p.Mesh.Positions) / furcoat.Shells(p)
	var mouth, belly, mark float32
	for v := range n {
		root := p.Mesh.Positions[v]
		stands := p.Mesh.Positions[len(p.Mesh.Positions)-n+v].Sub(root).Len()
		switch {
		case root.X > -.045 && root.X < .045 && root.Y > .796 && root.Y < .804 && root.Z > .1:
			mouth = max(mouth, stands)
		case root.X > -.1 && root.X < .1 && root.Y > .2 && root.Y < .4 && root.Z > .1:
			belly = max(belly, stands)
		case root.Sub(vec(-.15, 1.03, .08)).Len() < .04:
			mark = max(mark, stands)
		}
	}
	long := float32(rep.Fur[0].Length)
	if mouth == 0 || mouth > .15*long || belly < .4*long || mark < .3*long {
		t.Errorf("fur of %.3f m is %.4f m long on the mouth, %.4f on a line over the belly and %.4f on a patch of the head", long, mouth, belly, mark)
	}
}

func second[A, B any](_ A, b B) B { return b }

// TestGroupFur checks fur on a group: a mane longer than the body's fur in the body's own colour, the coat of a separate group, and false for a bare one.
func TestGroupFur(t *testing.T) {
	build := func(doc, mane string) *SculptReport {
		t.Helper()
		var rep SculptReport
		o := DefaultSculptOptions()
		o.Format = "glb"
		src := strings.NewReplacer("FUR", doc, "MANE", mane).Replace(`version: 1
name: lion
resolution: 48
triangles: 4000
color: '#c89050'
FUR
groups:
- {name: mane, fur: MANE}
primitives:
- {shape: ellipsoid, pos: [0,.4,0], radii: [.2,.2,.4]}
- {shape: sphere, pos: [0,.6,.4], radius: .2, group: mane}
`)
		if _, err := BuildSculpt(context.Background(), "lion.sculpt.yaml", []byte(src), o, &rep); err != nil {
			t.Fatal(err)
		}
		return &rep
	}
	if rep := build("fur: .02", "{length: .12}"); len(rep.Fur) != 1 || rep.Fur[0].Length != .12 || !slices.Equal(rep.Fur[0].Groups, []string{"mane"}) || rep.Fur[0].MeanLength > .08 {
		t.Errorf("a mane on a furry body: %+v %v", rep.Fur, rep.Diagnostics)
	}
	alone, both := build("", ".05"), build("fur: .05", ".05")
	if len(alone.Fur) != 1 || len(both.Fur) != 1 || alone.Fur[0].Area > .7*both.Fur[0].Area {
		t.Errorf("a mane on a bare body: %+v, on a furry one %+v", alone.Fur, both.Fur)
	}
	if rep := build("fur: .05", "none"); len(rep.Fur) != 1 || rep.Fur[0].Area > .8*both.Fur[0].Area {
		t.Errorf("a bare group on a furry body: %+v", rep.Fur)
	}
	if rep := build("", "{clump: 3}"); !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.Field == "groups[0].fur.clump" }) {
		t.Errorf("a wrong key on a group: %+v", rep.Diagnostics)
	}
}

func vec(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }

// TestHandFur checks that the name of a material grows no fur on a hand, whose fingers it would bury, and a key on it does.
func TestHandFur(t *testing.T) {
	fingers := func(key string) bool {
		t.Helper()
		var rep SculptReport
		o := DefaultSculptOptions()
		o.Format = "glb"
		b, err := BuildSculpt(context.Background(), "ape.sculpt.yaml", []byte(`version: 1
name: ape
resolution: 48
triangles: 8000
materials:
- {name: fur, color: '#6e4830'`+key+`}
primitives:
- {shape: sphere, material: fur, pos: [0,.5,0], radius: .2}
- {shape: capsule, material: fur, a: [.1,.5,0], b: [.5,.5,0], radius: .05}
- {shape: hand, material: fur, a: [.49,.5,0], b: [.7,.5,0]}
`), o, &rep)
		if err != nil {
			t.Fatal(err)
		}
		if b == nil || len(rep.Fur) != 1 {
			t.Fatalf("fur %+v, %v", rep.Fur, rep.Diagnostics)
		}
		parts := b.Scene.Built.Drawables[0].Parts
		coat := &parts[len(parts)-1]
		roots := coat.Mesh.Positions[:len(coat.Mesh.Positions)/furcoat.Shells(coat)]
		return slices.ContainsFunc(roots, func(p math3d.Vec3) bool { return p.X > .64 })
	}
	if fingers("") {
		t.Error("the fur's name grows it on the fingers")
	}
	if !fingers(", fur: .01") {
		t.Error("the fur's key grows none on the fingers")
	}
}

// TestFootFur checks that the coat of a leg grows shorter down its foot, so that the toes show.
func TestFootFur(t *testing.T) {
	var rep SculptReport
	o := DefaultSculptOptions()
	o.Format = "glb"
	b, err := BuildSculpt(context.Background(), "hound.sculpt.yaml", []byte(`version: 1
name: hound
resolution: 64
triangles: 12000
color: '#8a6a48'
fur: {length: .03, clump: 0}
primitives:
- {shape: capsule, a: [0,.5,-.2], b: [0,.5,.2], radius: .1}
- {shape: leg, a: [.05,.44,.15], b: [.05,0,.15]}
`), o, &rep)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || len(rep.Fur) != 1 {
		t.Fatalf("fur %+v, %v", rep.Fur, rep.Diagnostics)
	}
	parts := b.Scene.Built.Drawables[0].Parts
	coat := &parts[len(parts)-1]
	p := coat.Mesh.Positions
	n := len(p) / furcoat.Shells(coat)
	// long is the mean height of the outermost shell over the skin between two heights.
	long := func(lo, hi float32) float64 {
		sum, count := 0.0, 0
		for i, q := range p[:n] {
			if q.Y >= lo && q.Y < hi {
				out := p[len(p)-n+i]
				sum += math.Sqrt(float64((out.X-q.X)*(out.X-q.X) + (out.Y-q.Y)*(out.Y-q.Y) + (out.Z-q.Z)*(out.Z-q.Z)))
				count++
			}
		}
		if count == 0 {
			t.Fatalf("no fur from %g to %g", lo, hi)
		}
		return sum / float64(count)
	}
	if toes, shin := long(.005, .025), long(.15, .3); toes > .35*shin || toes <= 0 {
		t.Errorf("the fur stands %.4f off the toes and %.4f off the shin", toes, shin)
	}
}

// The coats of a leg and of its foot, which are two surfaces, do not stand over one another where they meet, and the fur gets shorter down to the toes.
func TestFurOnLimb(t *testing.T) {
	l := scenesculpt.Limb{Line: [4][3]float64{{0, .5, 0}, {0, .15, 0}, {0, .04, .04}, {0, .02, .1}}, Size: 1, Seam: [3]float64{0, .12, .01}, Down: [3]float64{0, -1, 0}}
	const length = .03
	last := length + 1e-9
	for _, y := range []float64{.5, .4, .3, .2, .15} {
		got, _ := furOnLimb(&l, [3]float64{.03, y, 0}, length, false)
		if got > last || got < wristFur-1e-9 {
			t.Errorf("fur of %.4f at the height %g, after %.4f", got, y, last)
		}
		last = got
	}
	if got, _ := furOnLimb(&l, [3]float64{.03, .02, .1}, length, true); math.Abs(got-toeFur) > 1e-9 {
		t.Errorf("fur of %.4f on the toes, want %g", got, toeFur)
	}
	if got, _ := furOnLimb(&l, [3]float64{.5, .15, 0}, length, false); got != length {
		t.Errorf("fur of %.4f away from the leg, want %g", got, length)
	}
	if got, _ := furOnLimb(&l, [3]float64{.03, .15, 0}, .01, false); got != .01 {
		t.Errorf("fur of %.4f where it is short by itself, want .01", got)
	}
	for _, c := range []struct {
		y      float64
		onFoot bool
		bare   bool
	}{{.12, false, false}, {.12, true, false}, {.10, false, true}, {.10, true, false}, {.14, true, true}, {.14, false, false}, {.115, false, false}, {.125, true, false}} {
		if got, _ := furOnLimb(&l, [3]float64{.03, c.y, 0}, length, c.onFoot); (got < 0) != c.bare {
			t.Errorf("fur of %.4f at the height %g, on the foot %v", got, c.y, c.onFoot)
		}
	}
	met, over := furOnLimb(&l, [3]float64{.03, .125, 0}, length, false)
	deep, tucked := furOnLimb(&l, [3]float64{.03, .11, 0}, length, false)
	if over || !tucked || deep > .6*met {
		t.Errorf("the leg's fur of %.4f does not run out under its foot's, from %.4f", deep, met)
	}
}
