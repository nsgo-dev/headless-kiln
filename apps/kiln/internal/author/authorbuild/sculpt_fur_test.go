package authorbuild

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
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

func vec(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
