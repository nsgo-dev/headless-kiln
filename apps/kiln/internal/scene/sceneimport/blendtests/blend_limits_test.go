package blendtests

import (
	"math"
	"os"
	"path"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// TestConvertBlendLimits converts fixtures with one setting changed to a number that makes more geometry than the memory holds, or runs for longer than anyone waits: each is reported by the node or modifier it belongs to, and the rest is converted.
func TestConvertBlendLimits(t *testing.T) {
	type change = func(t *testing.T, f *blendtest.File)
	all := func(st, field string, v float64) change {
		return func(t *testing.T, f *blendtest.File) {
			es := f.All(st)
			if len(es) == 0 {
				t.Fatalf("the file has no %s", st)
			}
			for _, e := range es {
				e.Set(t, field, v)
			}
		}
	}
	input := func(idname, id string, v float64) change {
		return func(t *testing.T, f *blendtest.File) {
			for _, e := range f.Inputs(t, idname, id) {
				field := "value"
				if e.Type() == "bNodeSocketValueVector" {
					field = "value[0]"
				}
				e.Set(t, field, v)
			}
		}
	}
	const elements, grown = "kiln makes at most 2097152", "kiln makes at most 4194304"
	for _, tc := range []struct {
		name, file string
		change     change
		// want is part of the report, empty for a setting that only takes long.
		want string
	}{
		{"Grid", "blendgeo/testdata/mesh/tri_b52.blend", input("GeometryNodeMeshGrid", "Vertices X", 1000003), "it makes 3000009 points, and " + elements},
		{"Mesh Line", "blendgeo/testdata/mesh/tri_b52.blend", input("GeometryNodeMeshLine", "Count", math.MaxInt32), "it makes 2147483647 points, and " + elements},
		{"Cube", "blendgeo/testdata/mesh/boolean_b52.blend", input("GeometryNodeMeshCube", "Vertices X", 1000003), "it makes 4000012 points, and " + elements},
		{"Cone", "blendgeo/testdata/geom/rep_b52.blend", input("GeometryNodeMeshCone", "Side Segments", 1000003), elements},
		{"UV Sphere", "blendgeo/testdata/grid/volsdf_b52.blend", input("GeometryNodeMeshUVSphere", "Rings", 1000003), elements},
		{"Points", "blendgeo/testdata/grid/volsdf_b52.blend", input("GeometryNodePoints", "Count", math.MaxInt32), "it makes 2147483647 points, and " + elements},
		{"Curve Circle", "blendgeo/testdata/curve/curve_b52.blend", input("GeometryNodeCurvePrimitiveCircle", "Resolution", math.MaxInt32), elements},
		{"Spiral", "blendgeo/testdata/curve/curve_b52.blend", input("GeometryNodeCurveSpiral", "Resolution", math.MaxInt32), elements},
		{"Star", "blendgeo/testdata/curve/curve_b52.blend", input("GeometryNodeCurveStar", "Points", math.MaxInt32), elements},
		{"Set Spline Resolution", "blendgeo/testdata/curve/edit_b52.blend", input("GeometryNodeSetSplineResolution", "Resolution", math.MaxInt32), elements},
		{"Resample Curve", "blendgeo/testdata/curve/edit_b52.blend", input("GeometryNodeResampleCurve", "Count", math.MaxInt32), elements},
		{"Subdivide Curve", "blendgeo/testdata/curve/edit_b52.blend", input("GeometryNodeSubdivideCurve", "Cuts", math.MaxInt32), elements},
		{"Fillet Curve", "blendgeo/testdata/curve/fillet_b52.blend", input("GeometryNodeFilletCurve", "Count", math.MaxInt32), elements},
		{"Curve to Points", "blendgeo/testdata/curve/frame_b52.blend", input("GeometryNodeCurveToPoints", "Count", math.MaxInt32), elements},
		{"Curve to Mesh", "blendgeo/testdata/curve/hairmod_b52.blend", input("GeometryNodeCurvePrimitiveCircle", "Resolution", 1000003), elements},
		{"Repeat", "blendgeo/testdata/geom/rep_b52.blend", input("GeometryNodeRepeatInput", "Iterations", math.MaxInt32), "it runs 2147483647 iterations"},
		{"Mesh Bevel", "blendgeo/testdata/mesh/bevel_b52.blend", input("GeometryNodeMeshBevel", "Segments", 1000003), "it has 1000003 segments, and kiln bevels with at most 5000"},
		{"Bevel", "blendgen/testdata/bevel_b52.blend", func(t *testing.T, f *blendtest.File) {
			// The cube bevelled along every edge in eight segments.
			f.First(t, "BevelModifierData", func(v blend.Value) bool { return v.Int("res") == 8 }).Set(t, "res", 5000)
		}, "bevel: 5000 segments: it makes"},
		{"Subdivision Surface", "blendgen/testdata/subsurf_b52.blend", all("SubsurfModifierData", "levels", 10), "subdivision surface: 10 levels"},
		{"Ocean", "blendgen/testdata/gen_b52.blend", func(t *testing.T, f *blendtest.File) {
			f.First(t, "OceanModifierData", func(v blend.Value) bool { return v.Int("geometry_mode") == 0 && v.Int("repeat_y") == 1 }).Set(t, "repeat_x", 32767)
		}, elements},
		{"curve resolution", "blend/testdata/curves_b52.blend", func(t *testing.T, f *blendtest.File) {
			all("Curve", "bevresol", 32767)(t, f)
			all("Nurb", "resolu", 100)(t, f)
		}, grown},
		{"Dilate & Erode Grid, dilating", "blendgeo/testdata/grid/voldist_b52.blend", input("GeometryNodeGridDilateAndErode", "Steps", 1000003), "1000003 steps grow the grid to more than"},
		{"Dilate & Erode Grid, eroding", "blendgeo/testdata/grid/volfilter_b52.blend", input("GeometryNodeGridDilateAndErode", "Steps", math.MinInt32), ""},
		{"Grid Mean", "blendgeo/testdata/grid/volfilter_b52.blend", input("GeometryNodeGridMean", "Iterations", math.MaxInt32), "it runs 2147483647 iterations"},
		{"Grid Median", "blendgeo/testdata/grid/volfilter_b52.blend", input("GeometryNodeGridMedian", "Width", 1000003), "its width 1000003 reads more than"},
		{"Distribute Points in Grid", "blendgeo/testdata/grid/voldist_b52.blend", input("GeometryNodeDistributePointsInGrid", "Spacing", 1e-30), "the lattice's spacing is too fine"},
		{"Volume Displace", "blendgen/testdata/volume_b52.blend", all("VolumeDisplaceModifierData", "texture_sample_radius", 1e6), "the texture sample radius 1e+06 grows the grid"},
		{"fluid cache end", "blendsim/testdata/fluid_b52.blend", all("FluidDomainSettings", "cache_frame_end", math.MaxInt32), "no file for this and the 99999 frames before it"},
		{"cached frame", "blendhair/testdata/instances_b52.blend", func(t *testing.T, f *blendtest.File) {
			f.First(t, "PTCacheMem", nil).Set(t, "frame", math.MinInt32)
		}, "it holds a frame -2147483648, outside its own range"},
		{"scene end", "blend/testdata/deform/time/timemod_b52.blend", all("Scene", "r.efra", math.MaxInt32), "the scene's end is frame 2147483647"},
		{"100,000 frames of changing meshes", "blend/testdata/deform/time/timemod_b52.blend", all("Scene", "r.efra", 100000), "over the scene's 100000 frames, more than the 65536 kiln keeps a mesh for"},
		{"6,000 frames of a wave", "blend/testdata/deform/time/timemod_b52.blend", all("Scene", "r.efra", 6000), "over the scene's 6000 frames, which take more than the 33554432 offsets and weights"},
		{"simulation from the first frame", "blendgeo/testdata/sim/simpass_b52.blend", all("Scene", "r.sfra", -blend.MaxFrame), "a simulation without a bake steps 1048574 frames to frame 0, and kiln steps at most 100000"},
		{"key at a frame no scene has", "blend/testdata/fcurve_b52.blend", func(t *testing.T, f *blendtest.File) {
			es := f.All("BezTriple")
			es[len(es)-1].Set(t, "vec[3]", 1e30)
		}, "to 1e+30, and a Blender scene from frame -1048574 to 1048574"},
		{"manual frame range", "blend/testdata/fcurve_b52.blend", func(t *testing.T, f *blendtest.File) {
			a := f.All("bAction")[0]
			a.Set(t, "flag", 1<<12)
			a.Set(t, "frame_start", -1e30)
			a.Set(t, "frame_end", 1e30)
		}, "goes from frame -1e+30 to 1e+30"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := formats + tc.file
			f := blendtest.Open(t, file)
			tc.change(t, f)
			_, rep, err := sceneimport.ConvertBlend(f.Raw, os.DirFS(path.Dir(file)), ".", sceneimport.BlendOptions{FileName: path.Base(file)})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range rep.Dropped {
				if strings.Contains(d.Detail, tc.want) {
					return
				}
			}
			if tc.want != "" {
				t.Errorf("no report has %q: %+v", tc.want, rep.Dropped)
			}
		})
	}
}

// TestConvertBlendLongClip converts a mesh under a Build modifier over 5,000 frames, which gets a node for each: the clip shows the node of a frame from that frame until just before the next with at most four keys, also past the 512 seconds from which a float32 does not tell a time from a thousandth of a frame before it, and the import stays below 500 MB.
func TestConvertBlendLongClip(t *testing.T) {
	file := formats + "blend/testdata/deform/time/timemod2_b52.blend"
	f := blendtest.Open(t, file)
	const start, frames = 8000, 5000
	for _, e := range f.All("Scene") {
		e.Set(t, "r.sfra", start)
		e.Set(t, "r.efra", start+frames-1)
	}
	for _, e := range f.All("BuildModifierData") {
		e.Set(t, "start", start)
		e.Set(t, "length", frames)
	}
	// The other meshes keep their vertices and would get a morph target for each frame.
	for _, name := range []string{"WaveModifierData", "DisplaceModifierData", "HookModifierData", "MeshCacheModifierData", "OceanModifierData"} {
		for _, e := range f.All(name) {
			e.Set(t, "modifier.mode", 0)
		}
	}
	// The memory the runtime has mapped only grows, so its growth bounds what the conversion held at once.
	mapped := func() uint64 {
		s := []metrics.Sample{{Name: "/memory/classes/total:bytes"}}
		metrics.Read(s)
		return s[0].Value.Uint64()
	}
	before := mapped()
	glb, rep, err := sceneimport.ConvertBlend(f.Raw, os.DirFS(path.Dir(file)), ".", sceneimport.BlendOptions{FileName: path.Base(file)})
	if err != nil {
		t.Fatal(err)
	}
	if grown := mapped() - before; grown > 500<<20 {
		t.Errorf("the conversion took %d MB", grown>>20)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "simulation" })
	if i < 0 {
		t.Fatalf("no simulation clip: %v, %+v", rep.Clips, rep.Dropped)
	}
	seen := 0
	for _, ch := range doc.Animations[i].Channels {
		name, ok := strings.CutPrefix(doc.Nodes[ch.TargetNode].Name, "Built ")
		n, err := strconv.Atoi(name)
		if !ok || err != nil {
			continue
		}
		seen++
		if ch.Path != gltf.PathScale || len(ch.Times) > 4 {
			t.Fatalf("Built %d: channel %v of %d keys", n, ch.Path, len(ch.Times))
		}
	}
	if seen != frames {
		t.Fatalf("%d of %d nodes have a channel", seen, frames)
	}
	at := func(frame float64) float32 { return float32(frame / 24) }
	for _, n := range []int{start, start + 1, start + 2499, 12287, 12288, 12289, start + frames - 2, start + frames - 1} {
		times := []float32{at(float64(n))}
		if n < start+frames-1 {
			times = append(times, min(at(float64(n+1)-1e-3), math.Nextafter32(at(float64(n+1)), 0)))
		}
		for _, x := range times {
			var shown []string
			for _, s := range doc.Animations[i].Sample(x) {
				if s.Path == gltf.PathScale && s.Scale.Len() > 1e-3 {
					shown = append(shown, doc.Nodes[s.Node].Name)
				}
			}
			if len(shown) != 1 || shown[0] != "Built "+strconv.Itoa(n) {
				t.Errorf("frame %d at %g s shows %v", n, x, shown)
			}
		}
	}
}
