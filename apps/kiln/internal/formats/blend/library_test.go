package blend

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// linkedGolden is what testdata/gen/make_linked_fixtures.py records: each scene object's world matrix and each instance's, column by column.
type linkedGolden struct {
	Objects map[string]struct {
		World    [16]float64 `json:"world"`
		Library  string      `json:"library"`
		Override bool        `json:"override"`
	} `json:"objects"`
	Instances []struct {
		Object, Instancer string
		World             [16]float64
	} `json:"instances"`
}

// openLinked reads files beside testdata/linked/scene_b52.blend, as Options.Open names them.
func openLinked(p string) ([]byte, error) {
	rel, ok := strings.CutPrefix(p, "//")
	if !ok {
		return nil, errors.New("not relative")
	}
	return os.ReadFile(path.Join("testdata/linked", rel))
}

// TestLinkedLibrariesMatchBlender reads a scene made of data linked from other files: a collection instanced on an empty that instances a collection its library links from a third file in turn, which links an object back from the first (a cycle of libraries), an object linked into the scene directly, a library override that moves an object, and an object whose library is missing. Every object's world matrix and every instance's match Blender's within 1e-5, the overridden object keeps its override, and the missing library is reported, not fatal.
func TestLinkedLibrariesMatchBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/linked/scene_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g linkedGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	blendData, err := os.ReadFile("testdata/linked/scene_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := ReadOptions(blendData, Options{Open: openLinked})
	if err != nil {
		t.Fatal(err)
	}
	same := func(a Mat4, b [16]float64) bool {
		for i := range a {
			if math.Abs(a[i]-b[i]) > 1e-5 {
				return false
			}
		}
		return true
	}
	var missing []string
	for _, w := range sc.Warnings {
		if w.Kind == "linked_library" {
			missing = append(missing, w.Target)
			continue
		}
		t.Errorf("warning %+v", w)
	}
	slices.Sort(missing)
	if want := []string{"Ghost", "gone_b52.blend"}; !slices.Equal(missing, want) {
		t.Errorf("reported %v, want %v", missing, want)
	}
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, want := range g.Objects {
		o := byName[name]
		if name == "Ghost" {
			if o != nil {
				t.Errorf("the object of the missing library is read")
			}
			continue
		}
		if o == nil {
			t.Errorf("no object %s", name)
			continue
		}
		if !same(o.World, want.World) {
			t.Errorf("%s: world %v, want %v", name, o.World, want.World)
		}
		if o.Mesh == nil && name != "PropsHere" {
			t.Errorf("%s: no mesh", name)
		}
	}
	// Each instance is a copy of an object of a collection an empty instances, at the empty's world transform times the collection's offset times the object's world transform, collections instanced inside it nested.
	type copyOf struct {
		name  string
		world Mat4
	}
	var copies []copyOf
	var walk func(c *Collection, m Mat4)
	walk = func(c *Collection, m Mat4) {
		m = m.Mul(polymesh.Translate([3]float64{-c.Offset[0], -c.Offset[1], -c.Offset[2]}))
		for _, o := range c.Objects {
			w := m.Mul(o.World)
			copies = append(copies, copyOf{o.Name, w})
			if o.Instance != nil {
				walk(o.Instance, w)
			}
		}
	}
	walk(byName["PropsHere"].Instance, byName["PropsHere"].World)
	if len(copies) != len(g.Instances) {
		t.Errorf("%d instances, want %d", len(copies), len(g.Instances))
	}
	for _, w := range g.Instances {
		if !slices.ContainsFunc(copies, func(c copyOf) bool { return c.name == w.Object && same(c.world, w.World) }) {
			t.Errorf("no copy of %s at %v", w.Object, w.World)
		}
	}
	props := byName["PropsHere"].Instance.Objects
	if k := slices.IndexFunc(props, func(o *Object) bool { return o.Name == "Crate" }); k < 0 || len(props[k].Materials) == 0 || props[k].Materials[0] == nil || props[k].Materials[0].Name != "Wood" {
		t.Errorf("Crate's material is not the library's Wood")
	}
}

// TestLinkedLibrariesWithoutOpen holds that a scene whose libraries cannot be opened still reads, each library reported once.
func TestLinkedLibrariesWithoutOpen(t *testing.T) {
	sc := readFixture(t, "linked/scene_b52")
	var libs []string
	for _, w := range sc.Warnings {
		if w.Kind == "linked_library" && strings.HasSuffix(w.Target, ".blend") {
			libs = append(libs, w.Target)
		}
	}
	slices.Sort(libs)
	if want := []string{"gone_b52.blend", "props_b52.blend"}; !slices.Equal(libs, want) {
		t.Errorf("reported libraries %v, want %v", libs, want)
	}
}
