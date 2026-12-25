package blendshader

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// bakeFixture bakes the material of each object of a fixture as the importer does, and returns the results and the reports by object.
func bakeFixture(t *testing.T, file string, opts Options) (map[string]*Result, map[string][]string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	results, reports := map[string]*Result{}, map[string][]string{}
	for _, o := range sc.Objects {
		if o.Mesh == nil {
			continue
		}
		opts := opts
		opts.Image = decodePacked
		opts.Warn = func(kind, detail string) { reports[o.Name] = append(reports[o.Name], kind+": "+detail) }
		sh := Compile(o.Materials[0], opts)
		var surf *Surface
		if sh.NeedsMesh() {
			surf = &Surface{Name: o.Name, Mesh: o.Mesh, Normals: o.Mesh.CornerNormals(sc.Version), World: o.World, Slots: 1, Tangents: testTangents, Object: o, Rays: testRays}
		}
		results[o.Name] = sh.Bake(surf)
	}
	return results, reports
}

// TestBakeReports bakes the materials of testdata/reports_b52.blend (testdata/gen/make_reports_fixtures.py): shaders mixed or added without normals of their own lose nothing and carry no coat, a mix that does lose its normals says so, and a material coloured by its object's height is reported with the object and the share of its maps where faces of different heights share texels, whether they lie over each other or in other repeats of the UV square, and not where faces keep apart, meet at edges or agree.
func TestBakeReports(t *testing.T) {
	results, reports := bakeFixture(t, "testdata/reports_b52.blend", Options{})
	want := map[string]string{
		"bent":          "shader_node: the perturbed normals cannot be put in tangent space",
		"grime_stacked": "uv_overlap: faces of grime_stacked lie over each other in its render UV map",
		"grime_tiled":   "uv_overlap: faces of grime_tiled lie over each other in its render UV map",
	}
	for _, name := range []string{"leaf", "rust", "screen", "bent", "grime_stacked", "grime_apart", "grime_mirrored", "grime_tiled"} {
		r := results[name]
		if r == nil {
			t.Errorf("%s: no such object", name)
			continue
		}
		if w := want[name]; w == "" && len(reports[name]) != 0 || w != "" && (len(reports[name]) != 1 || !strings.HasPrefix(reports[name][0], w)) {
			t.Errorf("%s: reported %q, want %q", name, reports[name], w)
		}
		if r.Coat != 0 || r.CoatMap != nil || r.CoatNormalMap != nil {
			t.Errorf("%s: coat %v with maps %v and %v, want none", name, r.Coat, r.CoatMap, r.CoatNormalMap)
		}
	}
	// Every face but one of those over each other shows another's height over nearly the whole square.
	if rs := reports["grime_stacked"]; len(rs) == 1 && !slices.ContainsFunc([]string{"9", "100%"}, func(s string) bool { return strings.Contains(rs[0], "over "+s) }) {
		t.Errorf("grime_stacked: %s", rs[0])
	}
	// The leaf keeps its own IOR where it is, whatever the transparent texels around it have.
	if r := results["leaf"]; r != nil && (r.IOR < 1.399 || r.IOR > 1.401) {
		t.Errorf("leaf: IOR %v, want 1.4", r.IOR)
	}
}

// TestBakeReportsNoTexels moves the UVs of an object whose material is baked off the UV square, and onto one point of it: no texel of its maps shows a face, so its factors stand for them, which is reported once with the object.
func TestBakeReportsNoTexels(t *testing.T) {
	data, err := os.ReadFile("testdata/reports_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	for name, move := range map[string]func(uv [2]float32) [2]float32{
		"outside":  func(uv [2]float32) [2]float32 { return [2]float32{uv[0] + 2, uv[1]} },
		"one spot": func([2]float32) [2]float32 { return [2]float32{0.3, 0.3} },
	} {
		sc, err := blend.Read(data)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(sc.Objects, func(o *blend.Object) bool { return o.Name == "grime_apart" })
		if i < 0 {
			t.Fatal("no object grime_apart")
		}
		o := sc.Objects[i]
		for _, l := range o.Mesh.UVs {
			for k, uv := range l.Data {
				l.Data[k] = move(uv)
			}
		}
		var reports []string
		sh := Compile(o.Materials[0], Options{Image: decodePacked, Warn: func(kind, detail string) { reports = append(reports, kind+": "+detail) }})
		r := sh.Bake(&Surface{Name: o.Name, Mesh: o.Mesh, Normals: o.Mesh.CornerNormals(sc.Version), World: o.World, Slots: 1, Tangents: testTangents, Object: o, Rays: testRays})
		if len(reports) != 1 || !strings.HasPrefix(reports[0], "shader_node: no face of grime_apart covers a texel") {
			t.Errorf("%s: reported %q, want that no face covers a texel", name, reports)
		}
		if r.BaseColorMap != nil {
			t.Errorf("%s: a base colour map without a texel of the surface", name)
		}
	}
}
