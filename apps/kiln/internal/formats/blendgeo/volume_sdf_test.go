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

// TestVolumeSDF holds Mesh to SDF Grid, Points to SDF Grid, Points to Volume and SDF Grid Boolean to the grids Blender 5.2 makes for testdata/gen/volume/make_volume_sdf_fixtures.py, voxel by voxel: every active voxel of Blender's is active in kiln's grid with its value within 1e-4, and the values sampled at points match. In the outermost voxel of a mesh's SDF band, Blender measures some voxels to a triangle other than the nearest and leaves others out, by a rule of OpenVDB's not reproduced here. So there, and only there, Blender's distance may differ from kiln's exact one by up to a voxel, and kiln's grid may hold more voxels.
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
				compare(t, "s", s.Data, w.Mesh.Attributes["s"].Data, 1e-4)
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
	// Grids of distances in voxels, as Points to SDF Grid makes, have a background of 1 voxel.
	unit := vs
	if bg == 1 {
		unit = 1
	}
	x, y, z, v := attr("x"), attr("y"), attr("z"), attr("value")
	kiln := map[[3]int32]float64{}
	extra, bad := 0, 0
	for i := range p.Size(gn.Point) {
		c := [3]int32{x.Int(i), y.Int(i), z.Int(i)}
		got := float64(v.Float(i))
		kiln[c] = got
		wv, ok := blender[c]
		switch {
		case !ok:
			extra++
			if bg == 0 || math.Abs(got) < bg-unit {
				if bad++; bad <= 3 {
					t.Errorf("voxel %v holds %v, which Blender leaves out, more than a voxel inside the band", c, got)
				}
			}
		case math.Abs(got-wv) > 1e-4 && (math.Abs(got) < bg-unit || math.Abs(got-wv) > unit):
			if bad++; bad <= 3 {
				t.Errorf("voxel %v = %v, Blender %v", c, got, wv)
			}
		}
	}
	missing := 0
	for c := range blender {
		if _, ok := kiln[c]; !ok {
			if missing++; missing <= 3 {
				t.Errorf("voxel %v is not active, Blender %v", c, blender[c])
			}
		}
	}
	t.Logf("%d voxels, Blender %d; %d only kiln's", len(kiln), len(blender), extra)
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
