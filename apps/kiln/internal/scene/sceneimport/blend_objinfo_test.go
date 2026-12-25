package sceneimport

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

// attributeTruth is one attribute as testdata/gen/gnlib.py records it, its values base64 little-endian float32, int32 or uint8.
type attributeTruth struct {
	Domain, Type, Data string
}

// geometryTruth is a geometry set as gnlib.py records it.
type geometryTruth struct {
	Mesh *struct {
		Counts     [4]int
		Attributes map[string]attributeTruth
		Materials  []*string
	}
	Pointcloud *struct{ Attributes map[string]attributeTruth }
	Curves     *struct {
		CurveOffsets string `json:"curve_offsets"`
		Attributes   map[string]attributeTruth
	}
	Volume    *struct{}
	Instances *struct {
		Attributes map[string]attributeTruth
		References []struct {
			Object   string
			Geometry *geometryTruth
		}
	}
}

// TestObjectInfoGeometry holds what the Geometry Nodes modifiers of objinfo_b52.blend read of other objects through Object Info and Collection Info, and what the curve nodes after it make of that, to Blender: curve objects of each spline type and setting, text, surface, Curves, point cloud and mesh objects, with and without modifiers of their own, As Instance and Relative. A volume object is reported by name.
func TestObjectInfoGeometry(t *testing.T) {
	const dir = "../../formats/blendgeo/testdata/curve"
	data, err := os.ReadFile(dir + "/objinfo_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "/objinfo_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct{ Objects map[string]*geometryTruth }
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS(dir), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range bi.sc.Objects {
		w := want.Objects[o.Name]
		if w == nil {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			if w.Volume != nil {
				if !slices.ContainsFunc(rep.Dropped, func(d Drop) bool {
					return d.Target == o.Name && strings.Contains(d.Detail, `reads the volume object "volume"`)
				}) {
					t.Error("the volume object it reads is not reported")
				}
				return
			}
			compareToTruth(t, bi.modified(o), w)
		})
	}
	if seen != len(want.Objects) || seen == 0 {
		t.Errorf("%d of the %d objects read", seen, len(want.Objects))
	}
}

func compareToTruth(t *testing.T, m *blend.Mesh, w *geometryTruth) {
	t.Helper()
	g := gn.FromBlendGeometry(m)
	if w.Mesh != nil && w.Mesh.Counts != [4]int{} {
		var got [4]int
		if g.Mesh != nil {
			got = [4]int{g.Mesh.Size(gn.Point), g.Mesh.Size(gn.Edge), g.Mesh.Size(gn.Face), g.Mesh.Size(gn.Corner)}
		}
		if got != w.Mesh.Counts {
			t.Errorf("mesh of %v, Blender %v", got, w.Mesh.Counts)
		} else {
			if strings.Contains(t.Name(), "/P_text") {
				comparePlaces(t, g.Mesh.Positions(), w.Mesh.Attributes["position"])
			} else {
				compareTruth(t, "mesh", g.Mesh.Attrs(), map[string]attributeTruth{"position": w.Mesh.Attributes["position"]}, false)
			}
			var got, names []string
			for _, mt := range m.Materials {
				if mt == nil {
					got = append(got, "")
				} else {
					got = append(got, mt.Name)
				}
			}
			for _, n := range w.Mesh.Materials {
				if n == nil {
					names = append(names, "")
				} else {
					names = append(names, *n)
				}
			}
			if !slices.Equal(got, names) {
				t.Errorf("mesh materials %q, Blender %q", got, names)
			}
		}
	} else if len(m.Positions) > 0 {
		t.Errorf("a mesh of %d vertices, Blender none", len(m.Positions))
	}
	if (g.Curves != nil) != (w.Curves != nil) {
		t.Errorf("curves %v, Blender %v", g.Curves != nil, w.Curves != nil)
	} else if g.Curves != nil {
		offsets := &gn.Attributes{}
		offsets.Set(&gn.Attribute{Name: "offsets", Domain: gn.Point, DataType: gn.DInt, Data: &gn.Array{Type: gn.TInt, I: g.Curves.CurveOffsets}})
		compareTruth(t, "curves", offsets, map[string]attributeTruth{"offsets": {"POINT", "INT", w.Curves.CurveOffsets}}, true)
		compareTruth(t, "curves", g.Curves.Attrs(), w.Curves.Attributes, true)
	}
	if (g.Points != nil) != (w.Pointcloud != nil) {
		t.Errorf("points %v, Blender %v", g.Points != nil, w.Pointcloud != nil)
	} else if g.Points != nil {
		compareTruth(t, "points", g.Points.Attrs(), w.Pointcloud.Attributes, true)
	}
	if (g.Instances != nil) != (w.Instances != nil) {
		t.Errorf("instances %v, Blender %v", g.Instances != nil, w.Instances != nil)
	} else if g.Instances != nil {
		at := w.Instances.Attributes["instance_transform"]
		at.Domain = "INSTANCE"
		compareTruth(t, "instances", g.Instances.Attrs(), map[string]attributeTruth{"instance_transform": at}, true)
		for i, r := range w.Instances.References {
			mi := m.Instances[i]
			if r.Object != "" && (mi.Object == nil || mi.Object.Name != r.Object) {
				t.Errorf("instance %d does not place object %s", i, r.Object)
			}
			if r.Geometry != nil {
				compareToTruth(t, mi.Mesh, r.Geometry)
			}
		}
	}
}

// comparePlaces compares the vertices of a filled text's mesh with Blender's in any order: Blender lists the characters' fills last first, kiln first first.
func comparePlaces(t *testing.T, got *gn.Array, want attributeTruth) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(want.Data)
	if err != nil {
		t.Fatal(err)
	}
	used := make([]bool, got.Len())
	for i := 0; i < len(raw); i += 12 {
		var p [3]float64
		for k := range p {
			p[k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i+4*k:])))
		}
		at := slices.IndexFunc(used, func(u bool) bool { return !u })
		for at >= 0 && at < len(used) {
			v := got.Vec(at)
			if !used[at] && math.Hypot(math.Hypot(float64(v.X)-p[0], float64(v.Y)-p[1]), float64(v.Z)-p[2]) <= 1e-4*math.Max(1, math.Hypot(math.Hypot(p[0], p[1]), p[2])) {
				break
			}
			at++
		}
		if at < 0 || at == len(used) {
			t.Errorf("no vertex at %v, where Blender has one", p)
			continue
		}
		used[at] = true
	}
}

// compareTruth compares attrs with the attributes want holds, within 1e-4 of max(1, |value|), and when all is set reports those want lacks.
func compareTruth(t *testing.T, at string, attrs *gn.Attributes, want map[string]attributeTruth, all bool) {
	t.Helper()
	for name, w := range want {
		a := attrs.Get(name)
		if a == nil {
			t.Errorf("%s: no attribute %s", at, name)
			continue
		}
		if !strings.EqualFold(a.Domain.String(), w.Domain) || !strings.EqualFold(a.DataType.Name(), typeName(w.Type)) {
			t.Errorf("%s: %s is %s on %s, Blender %s on %s", at, name, a.DataType.Name(), a.Domain, w.Type, w.Domain)
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(w.Data)
		if err != nil {
			t.Fatal(err)
		}
		var got, blender []float64
		switch {
		case a.Data.B != nil:
			for i, b := range a.Data.B {
				got = append(got, 0)
				if b {
					got[i] = 1
				}
			}
			for _, b := range raw {
				blender = append(blender, float64(b))
			}
		case a.Data.I != nil:
			for _, v := range a.Data.I {
				got = append(got, float64(v))
			}
			for i := 0; i < len(raw); i += 4 {
				blender = append(blender, float64(int32(binary.LittleEndian.Uint32(raw[i:]))))
			}
		default:
			for _, v := range a.Data.F {
				got = append(got, float64(v))
			}
			for i := 0; i < len(raw); i += 4 {
				blender = append(blender, float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i:]))))
			}
		}
		if !slices.EqualFunc(got, blender, func(a, b float64) bool { return math.Abs(a-b) <= 1e-4*math.Max(1, math.Abs(b)) }) {
			t.Errorf("%s: %s %v, Blender %v", at, name, got, blender)
		}
	}
	for _, a := range attrs.List {
		if _, ok := want[a.Name]; all && !ok {
			t.Errorf("%s: Blender has no attribute %s", at, a.Name)
		}
	}
}

func typeName(recorded string) string {
	dt, _ := gn.DataTypeByName(recorded)
	return dt.Name()
}
