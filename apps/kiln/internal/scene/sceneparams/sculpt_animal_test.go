package sceneparams

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

func animalDoc(t *testing.T, yaml string) *scenesculpt.SculptDoc {
	t.Helper()
	doc, ds := ParseSculpt("a.sculpt.yaml", []byte("version: 1\n"+yaml))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	return doc
}

// TestSculptAnimal lays out a whole animal from one line, to the height it is given.
func TestSculptAnimal(t *testing.T) {
	top := func(height string) float64 {
		f := compileSculptYAML(t, "version: 1\nanimal: {kind: cat"+height+"}\n")
		if f.Joints["pelvis"][2] >= f.Joints["chest"][2] || f.Joints["tailTip"][2] >= f.Joints["tailBase"][2] || f.Joints["elbow.L"][1] <= 0 {
			t.Errorf("the joints stand out of order: %v", f.Joints)
		}
		i := slices.IndexFunc(f.Prims, func(p scenesculpt.CompiledPrim) bool { return p.Group < 0 })
		_, hi := scenesculpt.PrimBounds(&f.Prims[i])
		if f.Names[f.Srcs[i]] != "trunk" {
			t.Errorf("%s folds first, not the trunk", f.Names[f.Srcs[i]])
		}
		return hi[1]
	}
	small, large := top(""), top(", height: 1")
	if small < .24 || small > .27 || math.Abs(large-4*small) > 1e-3 {
		t.Errorf("the back of a cat of .25 stands at %.3f and of one of 1 at %.3f", small, large)
	}
	doc := animalDoc(t, "animal: {kind: cat}\n")
	if doc.Written() != 0 || doc.Fur == nil || doc.Color == "" || doc.Mirror != "x" {
		t.Errorf("the animal has no coat of its own: %+v", doc)
	}
}

// TestSculptAnimalParts keeps what the file writes: its own primitives in their places, those that stand for a part, and the coat.
func TestSculptAnimalParts(t *testing.T) {
	names := func(doc *scenesculpt.SculptDoc) (out []string) {
		for _, p := range doc.Primitives {
			out = append(out, p.Name)
		}
		return out
	}
	src := `color: "#ffffff"
fur: false
animal: {kind: cat, without: [breast, spine]}
primitives:
- {name: bell, shape: sphere, pos: [.01, .2, .1], radius: .01}
- {name: tail, shape: capsule, a: [0, .2, -.12], b: [0, .2, -.2], radius: .01}
`
	doc := animalDoc(t, src)
	if got := strings.Join(names(doc), " "); got != "bell tail trunk neck shoulder haunch hip fore hind" || doc.Written() != 2 {
		t.Errorf("the sculpt is made of %s", got)
	}
	if doc.Color != "#ffffff" || !doc.Fur.Bare {
		t.Errorf("the animal changed the colour %s or the fur of the file", doc.Color)
	}
	if m := doc.Primitives[0].Mirror; m == nil || *m {
		t.Error("the bell is mirrored without a word of it")
	}
	if ps, err := scenesculpt.ResolveSculptParams(doc, []byte("version: 1\n"+src), "primitives[0].radius"); err != nil || len(ps) != 1 {
		t.Errorf("the bell cannot be fitted: %v %v", ps, err)
	}
}

func TestSculptAnimalErrors(t *testing.T) {
	for _, c := range []struct{ yaml, want string }{
		{"animal: {kind: gryphon}", "gryphon"},
		{"animal: {height: .3}", "needs its kind"},
		{"animal: {kind: cat, height: -1}", "between"},
		{"animal: {kind: cat, without: [wings]}", "wings"},
		{"animal: {kind: cat}\nmirror: y", "mirrored across x"},
	} {
		if err := compileSculptErr(t, "version: 1\n"+c.yaml+"\n"); !strings.Contains(err, c.want) {
			t.Errorf("%q: %s", c.yaml, err)
		}
	}
}
