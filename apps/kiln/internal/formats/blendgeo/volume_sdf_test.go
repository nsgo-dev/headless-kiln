package blendgeo

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// TestVolumeSDF holds Mesh to SDF Grid, Points to SDF Grid, Points to Volume and SDF Grid Boolean to the grids Blender 5.2 makes for testdata/gen/volume/make_volume_sdf_fixtures.py: the same voxels are active, with values within 1e-5, and the values sampled at points match.
func TestVolumeSDF(t *testing.T) {
	const name = "grid/volsdf_b52"
	raw, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var want geomGolden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside(name), FileName: "volsdf_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	objects := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		objects[o.Name] = o
	}
	names := make([]string, 0, len(want.Objects))
	for n := range want.Objects {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, on := range names {
		t.Run(on, func(t *testing.T) {
			o, w := objects[on], want.Objects[on]
			if o == nil || o.Mesh == nil {
				t.Fatalf("the file has no mesh object %s", on)
			}
			g, err := gn.EvalModifierGeometry(env, o, o.Mesh, o.Modifiers[0])
			if err != nil {
				t.Fatal(err)
			}
			if w.Pointcloud == nil {
				s := g.Mesh.Attrs().Get("s")
				if s == nil {
					t.Fatal("no sampled values")
				}
				compare(t, "s", s.Data, w.Mesh.Attributes["s"].Data, 1e-5)
				return
			}
			compareSDFVoxels(t, g.Points, w.Pointcloud.Attributes)
		})
	}
}

// compareSDFVoxels compares the voxels Grid to Points lists of a grid, by their index, with Blender's.
func compareSDFVoxels(t *testing.T, p *gn.PointCloud, w map[string]attrTruth) {
	t.Helper()
	floats := func(name string) []float64 {
		raw, err := base64.StdEncoding.DecodeString(w[name].Data)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]float64, len(raw)/4)
		for i := range out {
			bits := binary.LittleEndian.Uint32(raw[i*4:])
			if w[name].Type == "INT" {
				out[i] = float64(int32(bits))
			} else {
				out[i] = float64(math.Float32frombits(bits))
			}
		}
		return out
	}
	wx, wy, wz, wv := floats("x"), floats("y"), floats("z"), floats("value")
	blender := map[[3]int32]float64{}
	for i := range wv {
		blender[[3]int32{int32(wx[i]), int32(wy[i]), int32(wz[i])}] = wv[i]
	}
	if p == nil || p.Size(gn.Point) == 0 {
		if len(blender) > 0 {
			t.Fatalf("no voxels, Blender %d", len(blender))
		}
		return
	}
	attr := func(name string) *gn.Array {
		a := p.Attrs().Get(name)
		if a == nil {
			t.Fatalf("no %s attribute", name)
		}
		return a.Data
	}
	bg, vs := floats("background")[0], math.Abs(floats("transform")[0])
	if got := float64(attr("background").Float(0)); math.Abs(got-bg) > 1e-6 {
		t.Errorf("background %v, Blender %v", got, bg)
	}
	if got := math.Abs(float64(attr("transform").F[0])); math.Abs(got-vs) > 1e-6 {
		t.Errorf("voxel size %v, Blender %v", got, vs)
	}
	compareVoxels(t, p, blender, nil)
}

// compareVoxels checks that the voxels Grid to Points lists of a grid, by their index, are those of Blender's, with values within 1e-5, or, at the voxels in known, within the distance given there.
func compareVoxels(t *testing.T, p *gn.PointCloud, blender, known map[[3]int32]float64) {
	t.Helper()
	kiln := map[[3]int32]float64{}
	if p != nil && p.Size(gn.Point) > 0 {
		attr := func(name string) *gn.Array {
			a := p.Attrs().Get(name)
			if a == nil {
				t.Fatalf("no %s attribute", name)
			}
			return a.Data
		}
		x, y, z, v := attr("x"), attr("y"), attr("z"), attr("value")
		for i := range p.Size(gn.Point) {
			kiln[[3]int32{x.Int(i), y.Int(i), z.Int(i)}] = float64(v.Float(i))
		}
	}
	extra, missing, wrong, worst := 0, 0, 0, 0.0
	for c, got := range kiln {
		want, ok := blender[c]
		if !ok {
			if extra++; extra <= 3 {
				t.Errorf("voxel %v holds %v, but Blender's is not active", c, got)
			}
			continue
		}
		d := math.Abs(got - want)
		if limit, ok := known[c]; ok {
			if t.Logf("voxel %v, known to differ, is off by %.2g", c, d); !(d <= limit) {
				t.Errorf("voxel %v = %v, Blender %v, more than %v apart", c, got, want, limit)
			}
			continue
		}
		worst = max(worst, d)
		if !(d <= 1e-5) {
			if wrong++; wrong <= 3 {
				t.Errorf("voxel %v = %v, Blender %v", c, got, want)
			}
		}
	}
	for c, want := range blender {
		if _, ok := kiln[c]; !ok {
			if missing++; missing <= 3 {
				t.Errorf("voxel %v is not active, Blender %v", c, want)
			}
		}
	}
	t.Logf("%d voxels, Blender %d: %d only kiln's, %d only Blender's, %d values off, the worst by %.2g", len(kiln), len(blender), extra, missing, wrong, worst)
}

// TestVolumeMeshSDF holds Mesh to SDF Grid, alone at each band width and through each SDF Grid filter, to the grids Blender 5.2 makes for testdata/gen/volume/make_volume_meshsdf_fixtures.py: the same voxels are active, with values within 1e-5 but for one, which Blender measures to a triangle nearer by 0.0002 voxels that kiln's growth of the band does not find.
func TestVolumeMeshSDF(t *testing.T) {
	const name = "grid/volmeshsdf_b52"
	known := map[string]map[[3]int32]float64{"Wall5": {{10, 2, 1}: 5e-5}}
	raw, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var golden map[string]struct{ Coords, Values []byte }
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside(name), FileName: "volmeshsdf_b52.blend"})
	if err != nil {
		t.Fatal(err)
	}
	tested := 0
	for _, o := range sc.Objects {
		w, ok := golden[o.Name]
		if !ok {
			continue
		}
		tested++
		t.Run(o.Name, func(t *testing.T) {
			g, err := gn.EvalModifierGeometry(env, o, o.Mesh, o.Modifiers[0])
			if err != nil {
				t.Fatal(err)
			}
			blender := map[[3]int32]float64{}
			for i := range len(w.Values) / 4 {
				var c [3]int32
				for a := range 3 {
					c[a] = int32(int16(binary.LittleEndian.Uint16(w.Coords[i*6+a*2:])))
				}
				blender[c] = float64(math.Float32frombits(binary.LittleEndian.Uint32(w.Values[i*4:])))
			}
			compareVoxels(t, g.Points, blender, known[o.Name])
		})
	}
	if tested != len(golden) {
		t.Errorf("the file has %d of the %d objects", tested, len(golden))
	}
}

// TestVolumeSDFFilters holds SDF Grid Offset, Mean, Median, Laplacian, Mean Curvature and Fillet to the grids Blender 5.2 makes for testdata/gen/volume/make_volume_sdffilter_fixtures.py, voxel by voxel, and checks the errors kiln reports for the two cases that end in one: a grid that is not a level set, which Blender's SDF Grid nodes stop on too, and grid math wired into a geometry node's field input, which reads no grid.
func TestVolumeSDFFilters(t *testing.T) {
	const name = "grid/volsdffilter_b52"
	errs := map[string]string{
		"ErrorNotLevelSet": "not an SDF grid",
		"ErrorGridAsField": "is a float grid, not a field",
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
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside(name), FileName: "volsdffilter_b52.blend"})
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
