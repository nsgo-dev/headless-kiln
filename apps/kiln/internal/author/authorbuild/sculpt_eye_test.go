package authorbuild

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const eyedSculpt = `version: 1
resolution: 40
triangles: 3000
mirror: x
color: '#c04020'
bones: [{name: Hips, head: [0, 0, 0], tail: [0, 0.2, 0]}, {name: Head, parent: Hips, head: [0, 0.2, 0], tail: [0, 0.45, 0]}]
primitives:
  - {name: body, shape: capsule, bone: Hips, mirror: false, k: 0, a: [0, -0.1, 0], b: [0, 0.1, 0], radius: 0.1}
  - {name: head, shape: ellipsoid, bone: Head, mirror: false, k: 0, pos: [0, 0.3, 0], radii: [0.16, 0.17, 0.14]}
  - {name: eyes, shape: eye, %s pos: [0.06, 0.32, 0.13], radius: 0.045}
`

func buildEyed(t *testing.T, keys string) (*SculptBuild, *SculptReport) {
	t.Helper()
	var rep SculptReport
	b, err := BuildSculpt(context.Background(), "eyed.sculpt.yaml", fmt.Appendf(nil, eyedSculpt, keys), DefaultSculptOptions(), &rep)
	if err != nil {
		t.Fatal(err)
	}
	if b == nil {
		t.Fatalf("%s: %v", keys, rep.Diagnostics)
	}
	for _, d := range rep.Diagnostics {
		t.Errorf("%s: %s %s", keys, d.Code, d.Message)
	}
	return b, &rep
}

// TestOneLineMakesBothEyes builds a head with each style of eye, as a lens and painted: a surface and a glossy material of its own for a lens, the same on both sides, moving with the head alone, and a texture with the highlights in it.
func TestOneLineMakesBothEyes(t *testing.T) {
	for _, style := range []string{"cartoon", "anime", "natural", "slit", "button"} {
		for _, op := range []string{"", "op: paint, "} {
			keys := op + "style: " + style + ","
			b, rep := buildEyed(t, keys)
			if rep.ColorTexture == nil {
				t.Fatalf("%s: no colour texture", keys)
			}
			if n := len(rep.Shells); (op == "") != (n == 1) {
				t.Errorf("%s: %d surfaces beside the head's", keys, n)
			}
			parts := b.Scene.Built.Drawables[0].Parts
			img := parts[0].Material.BaseColorTexture.Image
			whites := 0
			for y := range img.Bounds().Dy() {
				for x := range img.Bounds().Dx() {
					if r, g, b, _ := img.At(x, y).RGBA(); min(r, g, b) > 0xf800 {
						whites++
					}
				}
			}
			if whites < 40 {
				t.Errorf("%s: %d white texels, want the highlights of both eyes", keys, whites)
			}
			if op != "" {
				continue
			}
			left, right := 0, 0
			for pi := range parts {
				if parts[pi].Material.Roughness > .2 {
					continue
				}
				for v, p := range parts[pi].Mesh.Positions {
					if p.X > 0 {
						left++
					} else {
						right++
					}
					if w := parts[pi].Skin.Weights[v]; w.X < .999 {
						t.Fatalf("%s: a vertex of the eye follows two bones: %v", keys, w)
					}
				}
			}
			if left < 100 || math.Abs(float64(left-right)) > .05*float64(left) {
				t.Errorf("%s: %d vertices on the left eye and %d on the right", keys, left, right)
			}
		}
	}
}

// TestEyesBlink checks that blink: true makes the morph target that closes the lenses, that it moves nothing else, and that the lens then lies under the face but for its lid line.
func TestEyesBlink(t *testing.T) {
	b, rep := buildEyed(t, "eye: {blink: true},")
	if b.Morphs == nil || len(b.Morphs.Names) != 1 || b.Morphs.Names[0] != "blink" {
		t.Fatalf("morphs %+v, want blink", b.Morphs)
	}
	if rep.Shapes[0].Vertices == 0 {
		t.Error("the blink moves nothing")
	}
	over, under := 0, 0
	for pi, p := range b.Scene.Built.Drawables[0].Parts {
		for v, d := range b.Morphs.Targets[pi][0].Positions {
			if d == (math3d.Vec3{}) {
				continue
			}
			if p.Material.Roughness > .2 {
				t.Fatalf("the blink moves the head at %v", p.Mesh.Positions[v])
			}
			q := p.Mesh.Positions[v].Add(d)
			h := math.Sqrt(math.Pow(float64(q.X)/.16, 2)+math.Pow(float64(q.Y-.3)/.17, 2)+math.Pow(float64(q.Z)/.14, 2)) - 1
			switch {
			case h > 0:
				over++
				if q.Y > .33 {
					t.Errorf("the lid stops at %v, over the middle of the eye", q)
				}
			default:
				under++
			}
		}
	}
	if over == 0 || under < over {
		t.Errorf("shut, %d vertices lie over the face and %d under it", over, under)
	}
	if b, _ := buildEyed(t, ""); b.Morphs != nil {
		t.Error("an eye without blink has a morph target")
	}
}

// TestEyeMistakes checks that what an eye cannot be is refused at the key with a way out.
func TestEyeMistakes(t *testing.T) {
	for keys, want := range map[string]string{
		"style: manga,":                  "style",
		"rot: [0, 0.2, 0],":              "rot",
		"snap: {gap: 0.01},":             "snap",
		"op: subtract,":                  "op",
		"op: paint, eye: {blink: true},": "blink",
		"eye: {bulge: 9},":               "bulge",
		"eye: {white: milk},":            "white",
		"eye: {look: [2, 0]},":           "look",
	} {
		var rep SculptReport
		b, err := BuildSculpt(context.Background(), "eyed.sculpt.yaml", fmt.Appendf(nil, eyedSculpt, keys), DefaultSculptOptions(), &rep)
		if err != nil {
			t.Fatal(err)
		}
		if b != nil || len(rep.Diagnostics) == 0 {
			t.Errorf("%s is accepted", keys)
			continue
		}
		if d := rep.Diagnostics[0]; !strings.Contains(d.Field, want) || d.Line != 10 || d.Fix == "" {
			t.Errorf("%s: %s at %s line %d (fix %q), want it on %s, line 10, with a fix", keys, d.Message, d.Field, d.Line, d.Fix, want)
		}
	}
	src := bytes.Replace(fmt.Appendf(nil, eyedSculpt, ""), []byte("shape: capsule,"), []byte("shape: capsule, style: cartoon,"), 1)
	var rep SculptReport
	if b, err := BuildSculpt(context.Background(), "eyed.sculpt.yaml", src, DefaultSculptOptions(), &rep); err != nil || b != nil || !strings.HasSuffix(rep.Diagnostics[0].Field, "style") {
		t.Errorf("a capsule takes a style: %v %v", err, rep.Diagnostics)
	}
}

// TestDraftDrawsPaintedEyes checks that a draft, whose colours are too coarse for the drawing, shows a painted eye on a flat lens of its own.
func TestDraftDrawsPaintedEyes(t *testing.T) {
	doc, ds := sceneparams.ParseSculpt("eyed.sculpt.yaml", fmt.Appendf(nil, strings.Replace(eyedSculpt, "primitives:", "groups: [{name: face, frame: skull}]\nframes: [{name: skull, pos: [0, 0, 0]}]\nprimitives:", 1), "op: paint, group: face,"))
	if doc == nil {
		t.Fatal(ds)
	}
	if d := sceneeyes.Complete(doc); d.Primitives[2].Op != "paint" || len(d.Groups) != 1 {
		t.Errorf("built, the painted eye is %q in groups %v", d.Primitives[2].Op, d.Groups)
	}
	for _, draft := range []bool{false, true} {
		doc.Draft = draft
		if _, err := sceneclothedit2.CompileSculptCtx(context.Background(), doc, 0); err != nil {
			t.Errorf("draft %v: %v", draft, err)
		}
	}
	doc.Draft = true
	if d := sceneeyes.Complete(doc); d.Primitives[2].Op != "" || d.Primitives[2].Group != "eyes" || d.Primitives[2].Frame != "skull" || doc.Primitives[2].Op != "paint" {
		t.Errorf("in a draft the painted eye is %q in group %q and frame %q", d.Primitives[2].Op, d.Primitives[2].Group, d.Primitives[2].Frame)
	}
}
