package blendtests

import (
	"encoding/binary"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// formats is the directory of the .blend readers' packages, whose fixtures the damaged files are made from.
const formats = "../../../formats/"

// ofNode matches the nodes of type idname.
func ofNode(idname string) func(v blend.Value) bool {
	return func(v blend.Value) bool { return v.String("idname") == idname }
}

// TestConvertBlendDamaged converts fixtures with one value changed to one Blender never writes: each is reported, or refused with an error of its own, rather than ending in a panic.
func TestConvertBlendDamaged(t *testing.T) {
	set := func(st, field string, v float64) func(t *testing.T, f *blendtest.File) {
		return func(t *testing.T, f *blendtest.File) { f.First(t, st, nil).Set(t, field, v) }
	}
	setNode := func(idname, field string, v float64) func(t *testing.T, f *blendtest.File) {
		return func(t *testing.T, f *blendtest.File) { f.First(t, "bNode", ofNode(idname)).Set(t, field, v) }
	}
	for _, tc := range []struct {
		name, file string
		damage     func(t *testing.T, f *blendtest.File)
		// want is part of the report or the error, empty for a value that changes nothing.
		want string
	}{
		{"negative face count", "blend/testdata/normals_b42.blend", set("Mesh", "totpoly", math.MinInt32), "counts -2147483648 elements"},
		{"negative edge count", "blend/testdata/normals_b42.blend", set("Mesh", "totedge", -1), "counts -1 elements"},
		{"positions without data", "blend/testdata/deform/visibility_b52.blend", func(t *testing.T, f *blendtest.File) {
			for _, a := range f.All("Attribute") {
				if nb := a.Deref("name"); nb != nil && strings.HasPrefix(string(nb.Data), "position\x00") {
					data := f.ViewAs(a.Deref("data"), "AttributeArray")
					for _, e := range f.All("AttributeArray") {
						if e.Block() == data.Block() {
							e.Point(t, "data", a.Deref("name"))
						}
					}
				}
			}
		}, "vertex positions could not be read"},
		{"edge of no vertex", "blend/testdata/normals_b42.blend", set("vec2i", "x", -1), "edge 0 joins vertices -1"},
		{"mesh slot count", "blend/testdata/deform/time/timemod5_b52.blend", set("Mesh", "totcol", -1), ""},
		{"curve slot count", "blend/testdata/deform/time/timemod5_b52.blend", func(t *testing.T, f *blendtest.File) {
			for _, c := range f.All("Curve") {
				c.Set(t, "totcol", -32768)
			}
		}, ""},
		{"generator coefficient count", "blend/testdata/fmod_b52.blend", set("FMod_Generator", "arraysize", -1), ""},
		{"grease pencil slot count", "blend/testdata/gpencil/gpencil_b52.blend", set("GreasePencil", "material_array_size", -32768), ""},
		{"volume slot count", "blendgeo/testdata/grid/volume_b52.blend", func(t *testing.T, f *blendtest.File) {
			for _, v := range f.All("Volume") {
				v.Set(t, "totcol", -1)
			}
		}, ""},
		{"curve count", "blendgeo/testdata/curve/hairdeform_b52.blend", set("Curves", "geometry.curve_size", -1), "the curves' offsets do not bound"},
		{"layer collection within itself", "blend/testdata/deform/visibility_b52.blend", func(t *testing.T, f *blendtest.File) {
			for _, lc := range f.All("LayerCollection") {
				lc.Point(t, "layer_collections.first", lc.Block())
			}
		}, "lists the collection twice"},
		{"bone within itself", "blend/testdata/deform/bones/bbones_b52.blend", func(t *testing.T, f *blendtest.File) {
			b := f.First(t, "Bone", nil)
			b.Point(t, "childbase.first", b.Block())
		}, "is listed twice"},
		{"action without its layers", "blend/testdata/deform/visibility_b52.blend", func(t *testing.T, f *blendtest.File) {
			for _, a := range f.All("bAction") {
				a.Point(t, "layer_array", nil)
			}
		}, "layers could not be read"},
		{"F-curve limit that is no number", "blend/testdata/fmod_b52.blend", set("FMod_Limits", "rect.xmin", math.NaN()), ""},
		{"infinite Action constraint range", "blendconstraint/testdata/constraints_b52.blend", func(t *testing.T, f *blendtest.File) {
			for _, c := range f.All("bActionConstraint") {
				c.Set(t, "min", math.Inf(1))
			}
		}, ""},
		{"transform channel", "blend/testdata/deform/driver_b52_window.blend", func(t *testing.T, f *blendtest.File) {
			for _, v := range f.All("DriverVar") {
				v.Set(t, "targets[0].transChan", -32768)
			}
		}, "transform channel -32768"},
		{"rotation mode", "blend/testdata/deform/driver_b52_window.blend", func(t *testing.T, f *blendtest.File) {
			for _, v := range f.All("DriverVar") {
				v.Set(t, "targets[0].rotation_mode", 100)
			}
		}, "rotation mode 100"},
		{"Maintain Volume axis", "blendconstraint/testdata/constraints_b52.blend", set("bSameVolumeConstraint", "flag", 127), "free axis 127"},
		{"Track To up axis", "blendconstraint/testdata/constraints_b52.blend", set("bTrackToConstraint", "reserved2", -1), "up axis -1"},
		{"Follow Path forward axis", "blendconstraint/testdata/paths_b52.blend", set("bFollowPathConstraint", "trackflag", -32768), "forward axis -32768"},
		{"clip without tracking objects", "blendconstraint/testdata/tracking_b52.blend", set("MovieClip", "tracking.objects.first", 0), "reads a clip whose camera is not solved"},
		{"Axes to Rotation axis", "blendgeo/testdata/func/func_b52.blend", setNode("FunctionNodeAxesToRotation", "custom2", -32768), "secondary axis -32768"},
		{"Align Rotation to Vector pivot", "blendgeo/testdata/func/func_b52.blend", setNode("FunctionNodeAlignRotationToVector", "custom2", -1), "pivot -1"},
		{"Scale Elements domain", "blendgeo/testdata/mesh/meshop_b52.blend", setNode("GeometryNodeScaleElements", "custom1", 0), "elements of domain 0"},
		{"Mix Shader without inputs", "blendshader/testdata/world_b52.blend", setNode("ShaderNodeMixShader", "inputs.first", 0), "has 0 inputs"},
		{"cloth cache point count", "blendsim/testdata/cloth_b52.blend", set("PTCacheMem", "totpoint", math.MinInt32), "counts -2147483648 points"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := formats + tc.file
			f := blendtest.Open(t, file)
			tc.damage(t, f)
			_, rep, err := sceneimport.ConvertBlend(f.Raw, os.DirFS(path.Dir(file)), ".", sceneimport.BlendOptions{FileName: path.Base(file)})
			if err != nil {
				if strings.Contains(err.Error(), "runtime error") || tc.want == "" || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("error %v, want %q", err, tc.want)
				}
				return
			}
			dropped := rep.Dropped
			if rep.Stage != nil {
				dropped = slices.Concat(dropped, rep.Stage.Dropped)
			}
			for _, d := range dropped {
				if strings.Contains(d.Detail, tc.want) {
					return
				}
			}
			if tc.want == "" {
				return
			}
			t.Errorf("no report has %q: %+v", tc.want, dropped)
		})
	}
}

// fuzzSeeds are small fixtures of the readers FuzzConvertBlend reaches most of.
var fuzzSeeds = []string{"blend/testdata/fmod_b52.blend", "blend/testdata/deform/visibility_b52.blend", "blendconstraint/testdata/constraints_b52.blend", "blendsim/testdata/cloth_b52.blend", "blendgeo/testdata/mesh/meshop_b52.blend", "blendshader/testdata/world_b52.blend"}

// FuzzConvertBlend writes four bytes anywhere in the blocks of a small fixture and converts it: whatever they are, kiln converts it or refuses it with an error, and it does not come to the recovery at the file's boundary, which is for what the readers do not know of.
func FuzzConvertBlend(f *testing.F) {
	for i := range fuzzSeeds {
		f.Add(uint8(i), uint32(1000), uint32(math.MaxUint32))
	}
	files := map[string][]byte{}
	for _, s := range fuzzSeeds {
		files[s] = blendtest.Open(f, filepath.FromSlash(formats+s)).Raw
	}
	f.Fuzz(func(t *testing.T, seed uint8, at, value uint32) {
		s := fuzzSeeds[int(seed)%len(fuzzSeeds)]
		data := append([]byte(nil), files[s]...)
		i := int(at) % (len(data) - 4) &^ 3
		data[i], data[i+1], data[i+2], data[i+3] = byte(value), byte(value>>8), byte(value>>16), byte(value>>24)
		start := time.Now()
		_, _, err := sceneimport.ConvertBlend(data, os.DirFS(path.Dir(formats+s)), ".", sceneimport.BlendOptions{FileName: path.Base(s)})
		if err != nil && strings.Contains(err.Error(), "is damaged or holds something kiln does not support") {
			t.Fatalf("%s with %#x at %d: %v", s, value, i, err)
		}
		if d := time.Since(start); d > time.Minute {
			t.Fatalf("%s with %#x at %d takes %v", s, value, i, d)
		}
	})
}

// TestConvertBlendDamagedBake converts a simulation whose disk cache names a vertex the mesh does not have, and one whose blob is shorter than the arrays the cache's description puts in it: the modifier is reported with what is wrong with the bake.
func TestConvertBlendDamagedBake(t *testing.T) {
	const dir = formats + "blendgeo/testdata/sim"
	corner := regexp.MustCompile(`"name":"\.corner_vert"[^}]*"data":\{"name":"([^"]+)","start":(\d+)`)
	for _, tc := range []struct {
		name   string
		damage func(blob []byte, start int) []byte
		want   string
	}{
		{"corner", func(blob []byte, start int) []byte {
			binary.LittleEndian.PutUint32(blob[start:], 1<<30)
			return blob
		}, "a corner's vertex: the index 1073741824 is not one of"},
		{"short blob", func(blob []byte, start int) []byte { return blob[:start+4] }, "is shorter than its data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{}
			if err := fs.WalkDir(os.DirFS(dir), "blendcache_sim_b52", func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				data, err := os.ReadFile(filepath.Join(dir, p))
				files[p] = &fstest.MapFile{Data: data}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			n := 0
			for p, f := range files {
				if path.Ext(p) != ".json" {
					continue
				}
				for _, m := range corner.FindAllSubmatch(f.Data, -1) {
					start, _ := strconv.Atoi(string(m[2]))
					blob := files[path.Join(path.Dir(p), "../blobs", string(m[1]))]
					if start+4 <= len(blob.Data) {
						blob.Data = tc.damage(blob.Data, start)
						n++
					}
				}
			}
			if n == 0 {
				t.Fatal("no mesh in the cache")
			}
			data, err := os.ReadFile(filepath.Join(dir, "sim_b52.blend"))
			if err != nil {
				t.Fatal(err)
			}
			_, rep, err := sceneimport.ConvertBlend(data, files, ".", sceneimport.BlendOptions{FileName: "sim_b52.blend"})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range rep.Dropped {
				if strings.Contains(d.Detail, tc.want) {
					return
				}
			}
			t.Errorf("no report has %q: %+v", tc.want, rep.Dropped)
		})
	}
}
