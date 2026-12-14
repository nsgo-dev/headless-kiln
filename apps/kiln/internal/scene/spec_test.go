package scene

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec/formspectest"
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
		{"sculpt.go", "CompileSculptCtx", "sh", sculptPrimitive.VariantNames()},
		{"sculpt.go", "CompileSculptCtx", "sh", sculptShapes},
		{"sculpt_detail.go", "compileRegion", "sh", sculptRegions},
		{"sculpt_detail.go", "compileDetail", "strings.ToLower(strings.TrimSpace(d.Type))", sculptDetailTypes},
		{"sculpt_deform.go", "validateSculptDeforms", "typ", sculptDeformTypes},
		{"sculpt_detail.go", "compileDetail", "strings.ToLower(strings.TrimSpace(d.Layer))", sculptLayers},
		{"sculpt_along.go", "compileRepeat", "ease", sculptEases},
		{"sculpt_along.go", "compileRepeat", "strings.ToLower(strings.TrimSpace(r.Align))", sculptAligns},
		{"sculpt_tube_profile.go", "tubeSection", "strings.ToLower(strings.TrimSpace(s))", sculptSections},
		{"sculpt_snap.go", "compileSnap", "rs.mode", sculptSnapModes},
		{"sculpt_shell.go", "compileGroupSurface", "strings.ToLower(strings.TrimSpace(g.Surface))", sculptSurfaces},
		{"sculpt_shell.go", "compileGroupSurface", "strings.ToLower(strings.TrimSpace(g.Shells))", sculptShells},
		{"sculpt_skin.go", "compileSculptBones", "strings.ToLower(strings.TrimSpace(b.Orient))", sculptOrients},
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
	snapKeys, err := formspectest.SwitchCases("sculpt_snap.go", "UnmarshalYAML", "key.Value")
	if err != nil {
		t.Fatal(err)
	}
	if want := formspectest.Sorted(sculptSnapObj.Keys()); !slices.Equal(snapKeys, want) {
		t.Errorf("SculptSnap decodes %v, but the description names %v", snapKeys, want)
	}
	shapes := sculptPrimitive.VariantNames()
	if !slices.Equal(shapes, sculptShapes) {
		t.Errorf("shape variants %v, enumeration %v", shapes, sculptShapes)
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
	if _, ds := ParseSculpt("t.sculpt.yaml", []byte("version: 1\nprimitives:\n  - {shape: sphere, radius: 1, radiuss: 2}\n")); len(ds) == 0 {
		t.Fatal("ParseSculpt accepts an unknown primitive key")
	}
	if _, ds := ParseAssembly("t.assembly.yaml", []byte("version: 1\nparts:\n  - {id: a, cad: a.cad.yaml, poss: [0, 0, 0]}\n")); len(ds) == 0 {
		t.Fatal("ParseAssembly accepts an unknown part key")
	}
}
