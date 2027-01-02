package sculptkeep

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
)

const figure = `version: 1
name: figure
resolution: 32
seed: 4
params: {girth: .2, gloss: .4}
color: '#808080'
aoDarken: .3
materials:
- {name: skin, color: '#c08060', roughness: 'gloss'}
- {name: cloth, color: '#204080', surface: bark}
groups:
- {name: hat, surface: separate, resolution: 24}
primitives:
- {name: body, shape: sphere, pos: [0, 0, 0], radius: 'girth', material: skin}
- {name: arm, shape: capsule, a: [0, 0, 0], b: [.4, 0, 0], radius: .05, k: .03, color: '#ff0000'}
- {name: top, shape: box, pos: [0, .3, 0], size: [.2, .1, .2], group: hat, material: cloth}
- {name: cheek, op: paint, shape: sphere, pos: [.1, .1, .15], radius: .05, color: '#ff8080'}
`

func shape(t *testing.T, src string) string {
	t.Helper()
	doc, ds := sceneparams.ParseSculptVars("figure.sculpt.yaml", []byte(src), scenecore3.Vars{})
	if len(ds) > 0 {
		t.Fatalf("%v", ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	name, ok := Shape(doc, f)
	if !ok {
		t.Fatal("the document has a field that cannot be read")
	}
	return name
}

// TestShapeNamesTheSurfacesAlone checks that an edit of what the figure looks like leaves the name of its surfaces, and that every edit of where they are changes it.
func TestShapeNamesTheSurfacesAlone(t *testing.T) {
	was := shape(t, figure)
	for _, c := range []struct {
		name, from, to string
		same           bool
	}{
		{"the document's colour", "color: '#808080'", "color: '#102030'", true},
		{"a material's colour", "#c08060", "#c08061", true},
		{"a param of a material", "gloss: .4", "gloss: .7", true},
		{"a material's surface", "surface: bark", "surface: moss", true},
		{"aoDarken", "aoDarken: .3", "aoDarken: .9", true},
		{"a primitive's material", "girth', material: skin", "girth', material: cloth", true},
		{"a primitive's colour", "#ff0000", "#00ff00", true},
		{"a paint's place", "pos: [.1, .1, .15]", "pos: [.1, .05, .17]", true},
		{"one more paint", "- {name: cheek", "- {name: nose, op: paint, shape: sphere, pos: [0, .1, .2], radius: .03, color: '#ff0000'}\n- {name: cheek", true},
		{"a radius", "radius: .05, k", "radius: .051, k", false},
		{"a param of a radius", "girth: .2", "girth: .21", false},
		{"a place", "pos: [0, .3, 0]", "pos: [0, .31, 0]", false},
		{"a blend", "k: .03", "k: .04", false},
		{"the seed", "seed: 4", "seed: 5", false},
		{"the resolution", "resolution: 32", "resolution: 33", false},
		{"a group's resolution", "resolution: 24", "resolution: 25", false},
		{"a sharp edge", "size: [.2, .1, .2]", "size: [.2, .1, .2], sharp: true", false},
		{"a cut", "- {name: top", "- {name: cut, op: subtract, shape: sphere, pos: [0, 0, .2], radius: .05}\n- {name: top", false},
	} {
		src := strings.Replace(figure, c.from, c.to, 1)
		if src == figure {
			t.Fatalf("%s: nothing to edit", c.name)
		}
		if got := shape(t, src); (got == was) != c.same {
			t.Errorf("%s: the same surfaces %v, want %v", c.name, got == was, c.same)
		}
	}
	if shape(t, figure) != was {
		t.Error("one file has two names")
	}
	doc, ds := sceneparams.ParseSculptVars("figure.sculpt.yaml", []byte(figure+"- {name: wing, shape: wing, pos: [.1, 0, 0], length: .5}\n"), scenecore3.Vars{})
	if len(ds) > 0 {
		t.Fatalf("%v", ds)
	}
	if f, err := sceneclothedit2.CompileSculpt(doc, 0); err != nil {
		t.Fatal(err)
	} else if _, ok := Shape(doc, f); ok {
		t.Error("surfaces with feathers may be kept")
	}
}
