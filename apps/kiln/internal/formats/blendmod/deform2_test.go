package blendmod

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestDeform2MatchesBlender runs every object's modifiers of the second deform fixture (testdata/gen/make_deform2_fixtures.py), but for the armature's, and compares each vertex with where Blender 5.2 moves it, within 1e-4 of the mesh's bounding-box diagonal; the objects with settings kiln reports must fail with an error naming them.
func TestDeform2MatchesBlender(t *testing.T) {
	sc, golden := loadDeformFixture(t, "deform2_b52")
	reported := map[string]string{
		"WaveTexture":        "texture",
		"ShrinkTargetNormal": "target normal projection",
	}
	seen := 0
	for _, o := range sc.Objects {
		if o.Mesh == nil || o.Type != "mesh" {
			continue
		}
		seen++
		if slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool { return md.Kind == "armature" }) {
			// The importer skins these; sceneimport's TestConvertBlendArmatureOptionsMatchBlender holds them to Blender.
			continue
		}
		t.Run(o.Name, func(t *testing.T) {
			m, err := evaluate(o)
			if msg, ok := reported[o.Name]; ok {
				if err == nil || !strings.Contains(err.Error(), msg) {
					t.Fatalf("got error %v, want one naming %q", err, msg)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, golden.Deformed[o.Name])
		})
	}
	if seen != len(golden.Deformed) {
		t.Errorf("the fixture has %d mesh objects, its golden %d", seen, len(golden.Deformed))
	}
	byName := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, w := range golden.Keyed {
		obName, keyName, _ := strings.Cut(name, "/")
		m, err := evaluate(byName[obName])
		if err != nil {
			t.Fatal(err)
		}
		k := slices.IndexFunc(m.ShapeKeys, func(k blend.ShapeKey) bool { return k.Name == keyName })
		if k < 0 {
			t.Fatalf("%s: no shape key", name)
		}
		checkPositions(t, name, m.ShapeKeys[k].Positions, w)
	}
}

// loadDeformFixture reads testdata/deform/<name>.blend and the positions Blender gives its meshes.
func loadDeformFixture(t *testing.T, name string) (*blend.Scene, deformGolden) {
	t.Helper()
	data, err := os.ReadFile("../blend/testdata/deform/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../blend/testdata/deform/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var golden deformGolden
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Deformed) == 0 {
		t.Fatalf("%s.json has no deformed meshes", name)
	}
	return sc, golden
}
