package blendgeo

import (
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// TestVolumeMath holds grids wired into function nodes to what Blender 5.2 evaluates for testdata/gen/volume/make_volume_math_fixtures.py: Math, Map Range, Vector Math, Compare, Integer Math and Float to Integer of level sets, density, vector and integer grids, with constants, fields and other grids, read back voxel by voxel and sampled at inactive voxels. Two objects end in errors kiln reports: an SDF filter of grid math, which is no level set, and grids of different transforms.
func TestVolumeMath(t *testing.T) {
	const name = "grid/volmath_b52"
	errs := map[string]string{
		"ErrorMathNotLevelSet":     "not an SDF grid",
		"ErrorDifferentTransforms": "have different transforms",
	}
	skip := map[string]string{}
	for on := range errs {
		skip[on] = "ends in an error, checked below"
	}
	checkGeometryFixture(t, name, skip)
	data, err := os.ReadFile("testdata/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside(name), FileName: "volmath_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range sc.Objects {
		want, ok := errs[o.Name]
		if !ok {
			continue
		}
		delete(errs, o.Name)
		_, err := gn.EvalModifierGeometry(env, o, o.Mesh, o.Modifiers[0])
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want one saying %q", o.Name, err, want)
		}
	}
	for on := range errs {
		t.Errorf("the file has no object %s", on)
	}
}
