package sceneassembly

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec/formspectest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptSpecEnums holds every enumeration of the sculpt description to the switch statement that reads the value, so a shape, op or mode added to the compiler without the description fails here.
func TestSculptSpecEnums(t *testing.T) {
	f, err := SculptFormat()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		file, fn, tag string
		want          []string
	}{
		{"../../cloth/sceneclothedit2/sculpt.go", "CompileSculptCtx", "sh", scenemarina.InternalSculptPrimitive.VariantNames()},
		{"../../cloth/sceneclothedit2/sculpt.go", "CompileSculptCtx", "sh", scenemarina.SculptShapes},
		{"../../sculpt/scenesculpt/sculpt_detail.go", "compileRegion", "sh", scenemarina.SculptRegions},
		{"../../sculpt/scenesculpt/sculpt_detail.go", "CompileDetail", "strings.ToLower(strings.TrimSpace(d.Type))", scenemarina.SculptDetailTypes},
		{"../../marina/scenemarina/sculpt_deform.go", "ValidateSculptDeforms", "typ", scenemarina.SculptDeformTypes},
		{"../../sculpt/scenesculpt/sculpt_detail.go", "CompileDetail", "strings.ToLower(strings.TrimSpace(d.Layer))", scenemarina.SculptLayers},
		{"../../sculpt/scenesculpt/sculpt_along.go", "compileRepeat", "ease", scenemarina.SculptEases},
		{"../../sculpt/scenesculpt/sculpt_along.go", "compileRepeat", "strings.ToLower(strings.TrimSpace(r.Align))", scenemarina.SculptAligns},
		{"../../sculpt/scenesculpt/sculpt_tube_profile.go", "tubeSection", "strings.ToLower(strings.TrimSpace(s))", scenemarina.SculptSections},
		{"../../sculpt/scenesculpt/sculpt_snap.go", "CompileSnap", "rs.Mode", scenemarina.SculptSnapModes},
		{"../../sculpt/scenesculpt/sculpt_shell.go", "CompileGroupSurface", "strings.ToLower(strings.TrimSpace(g.Surface))", scenemarina.InternalSculptSurfaces},
		{"../../sculpt/scenesculpt/sculpt_shell.go", "CompileGroupSurface", "strings.ToLower(strings.TrimSpace(g.Shells))", scenemarina.SculptShells},
		{"../../sculpt/scenesculpt/sculpt_skin.go", "CompileSculptBones", "strings.ToLower(strings.TrimSpace(b.Orient))", scenemarina.SculptOrients},
	} {
		got, err := formspectest.SwitchCases(e.file, e.fn, e.tag)
		if err != nil {
			t.Fatal(err)
		}
		lower := make([]string, len(e.want))
		for i, w := range e.want {
			lower[i] = strings.ToLower(w)
		}
		if want := formspectest.Sorted(lower); !slices.Equal(got, want) {
			t.Errorf("%s switch %s accepts %v, but the description names %v", e.fn, e.tag, got, want)
		}
	}
	if keys := scenesculpt.SculptCoatKeys; !slices.Equal(formspectest.Sorted(keys), formspectest.Sorted(scenemarina.SculptCoatObj.Keys())) {
		t.Errorf("SculptCoat decodes %v, but the description names %v", keys, scenemarina.SculptCoatObj.Keys())
	}
	for _, c := range []struct {
		name string
		keys []string
		obj  *formspec.Object
	}{
		{"SculptGradient", scenesculpt.SculptGradientKeys, scenemarina.SculptGradientObj}, {"SculptEdge", scenesculpt.SculptEdgeKeys, scenemarina.SculptEdgeObj},
		{"SculptLobes", scenesculpt.SculptLobesKeys, scenemarina.SculptLobesObj}, {"SculptRibs", scenesculpt.SculptRibsKeys, scenemarina.SculptRibsObj},
		{"SculptJoints", scenesculpt.SculptJointsKeys, scenemarina.SculptJointsObj}, {"SculptOrnament", scenesculpt.SculptOrnamentKeys, scenemarina.SculptOrnamentObj},
	} {
		if !slices.Equal(formspectest.Sorted(c.keys), formspectest.Sorted(c.obj.Keys())) {
			t.Errorf("%s decodes %v, but the description names %v", c.name, c.keys, c.obj.Keys())
		}
	}
	snapKeys, err := formspectest.SwitchCases("../../sculpt/scenesculpt/sculpt_snap.go", "UnmarshalYAML", "key.Value")
	if err != nil {
		t.Fatal(err)
	}
	if want := formspectest.Sorted(scenemarina.SculptSnapObj.Keys()); !slices.Equal(snapKeys, want) {
		t.Errorf("SculptSnap decodes %v, but the description names %v", snapKeys, want)
	}
	shapes := scenemarina.InternalSculptPrimitive.VariantNames()
	if !slices.Equal(shapes, scenemarina.SculptShapes) {
		t.Errorf("shape variants %v, enumeration %v", shapes, scenemarina.SculptShapes)
	}
	af, err := AssemblyFormat()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []*formspec.Format{f, af} {
		if errs := formspectest.CheckFormat(f); len(errs) > 0 {
			t.Error(strings.Join(errs, "\n"))
		}
	}
}

// TestSculptSpecRefusesUnknownKeys checks that the strict decode the description is reflected from refuses a key it does not list, so the schema's closed objects match the parser.
func TestSculptSpecRefusesUnknownKeys(t *testing.T) {
	if _, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte("version: 1\nprimitives:\n  - {shape: sphere, radius: 1, radiuss: 2}\n")); len(ds) == 0 {
		t.Fatal("ParseSculpt accepts an unknown primitive key")
	}
	if _, ds := ParseAssembly("t.assembly.yaml", []byte("version: 1\nparts:\n  - {id: a, cad: a.cad.yaml, poss: [0, 0, 0]}\n")); len(ds) == 0 {
		t.Fatal("ParseAssembly accepts an unknown part key")
	}
}
