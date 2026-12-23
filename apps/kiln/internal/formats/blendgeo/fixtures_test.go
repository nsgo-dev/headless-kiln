package blendgeo

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// golden is what testdata/gen records of a fixture: per object, the element counts of its evaluated mesh and each output attribute.
type golden struct {
	Version string `json:"version"`
	Objects map[string]struct {
		Counts     [4]int `json:"counts"`
		Attributes map[string]struct {
			Domain string `json:"domain"`
			Type   string `json:"type"`
			Data   string `json:"data"`
		} `json:"attributes"`
	} `json:"objects"`
}

// floatTol is the tolerance float outputs are held to, relative to max(1, |value|): float32 arithmetic done in a different order than Blender's, such as a mean summed in another order, differs from it by a few ulps.
const floatTol = 1e-5

// openBeside returns what reads a file the fixture .blend testdata/<name>.blend names beside itself, such as a disk bake or a file an import node reads; name may be in a subdirectory of testdata.
func openBeside(name string) func(path string) ([]byte, error) {
	dir := filepath.Dir(filepath.Join("testdata", filepath.FromSlash(name)))
	return func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(path, "//"))))
	}
}

// checkFixture evaluates the Geometry Nodes modifier of every object of testdata/<name>.blend, name perhaps in a subdirectory, and compares each output attribute with the values Blender evaluated, in testdata/<name>.json. skip lists objects whose cases are known not to match, by name prefix, with why.
func checkFixture(t *testing.T, name string, tol func(object, attr string) float64) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".blend"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var want golden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: openBeside(name), FileName: filepath.Base(name) + ".blend"})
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
		w := want.Objects[on]
		t.Run(on, func(t *testing.T) {
			o := objects[on]
			if o == nil || o.Mesh == nil {
				t.Fatalf("the file has no mesh object %s", on)
			}
			m := o.Mesh
			var g *gn.Geometry
			for _, md := range o.Modifiers {
				if md.Kind != "nodes" {
					continue
				}
				g, err = gn.EvalModifierGeometry(env, o, m, md)
				if err != nil {
					t.Fatal(err)
				}
				m = g.Mesh.ToBlend()
			}
			if g == nil || g.Mesh == nil {
				t.Fatal("no mesh")
			}
			got := [4]int{g.Mesh.Size(gn.Point), g.Mesh.Size(gn.Edge), g.Mesh.Size(gn.Face), g.Mesh.Size(gn.Corner)}
			if got != w.Counts {
				t.Errorf("counts %v, Blender %v", got, w.Counts)
			}
			attrs := make([]string, 0, len(w.Attributes))
			for n := range w.Attributes {
				attrs = append(attrs, n)
			}
			slices.Sort(attrs)
			for _, an := range attrs {
				wa := w.Attributes[an]
				a := g.Mesh.Get(an)
				if a == nil {
					t.Errorf("%s: missing", an)
					continue
				}
				if !strings.EqualFold(a.Domain.String(), wa.Domain) {
					t.Errorf("%s: domain %s, Blender %s", an, a.Domain, wa.Domain)
					continue
				}
				dt, _ := gn.DataTypeByName(wa.Type)
				if a.DataType != dt {
					t.Errorf("%s: type %s, Blender %s", an, a.DataType.Name(), wa.Type)
					continue
				}
				tl := floatTol
				if tol != nil {
					tl = tol(on, an)
				}
				compare(t, an, a.Data, wa.Data, tl)
			}
		})
	}
}

// compare compares array a with Blender's values, base64 little-endian float32, int32 or uint8 as the type holds them.
func compare(t *testing.T, name string, a *gn.Array, b64 string, tol float64) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	bad := 0
	report := func(i int, got, want any) {
		if bad < 3 {
			t.Errorf("%s[%d] = %v, Blender %v", name, i, got, want)
		}
		bad++
	}
	switch {
	case a.F != nil || a.Type == gn.TFloat || a.Type == gn.TVector || a.Type == gn.TColor || a.Type == gn.TRotation || a.Type == gn.TMatrix:
		if len(raw)/4 != len(a.F) {
			t.Errorf("%s: %d numbers, Blender %d", name, len(a.F), len(raw)/4)
			return
		}
		for i, got := range a.F {
			want := float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:])))
			if !closeTo(float64(got), want, tol) {
				report(i, got, want)
			}
		}
	case a.Type == gn.TBool:
		if len(raw) != len(a.B) {
			t.Errorf("%s: %d values, Blender %d", name, len(a.B), len(raw))
			return
		}
		for i, got := range a.B {
			if got != (raw[i] != 0) {
				report(i, got, raw[i] != 0)
			}
		}
	default:
		// Integer vectors hold three numbers per value, Blender's 2D integer attributes two.
		comps := a.Type.Comps()
		n := a.Len()
		if len(raw)/4 != n*comps && len(raw)/4 != n*2 {
			t.Errorf("%s: %d values, Blender %d numbers", name, n, len(raw)/4)
			return
		}
		wc := len(raw) / 4 / max(1, n)
		// A tolerance of 1 or more lets integers differ by that many.
		allow := int64(0)
		if tol >= 1 {
			allow = int64(min(tol, math.MaxInt32))
		}
		for i := range n {
			for k := range wc {
				want := int32(binary.LittleEndian.Uint32(raw[(i*wc+k)*4:]))
				if got := a.I[i*comps+k]; int64(got) < int64(want)-allow || int64(got) > int64(want)+allow {
					report(i, got, want)
				}
			}
		}
	}
	if bad > 4 {
		t.Errorf("%s: %d values differ in all", name, bad)
	}
}

func closeTo(got, want, tol float64) bool {
	if math.IsNaN(want) {
		return math.IsNaN(got)
	}
	if math.IsInf(want, 0) {
		return got == want
	}
	return math.Abs(got-want) <= tol*math.Max(1, math.Abs(want))
}

func TestCore(t *testing.T) { checkFixture(t, "func/core_b52", nil) }

// TestFunctionNodes holds every function node and every shader node geometry nodes evaluate, in each of their modes, to Blender.
func TestFunctionNodes(t *testing.T) { checkFixture(t, "func/func_b52", nil) }

// TestBundleNodes holds the Enable Output node, closures, the bundle nodes and the lists Get Nested Bundle Paths makes to Blender.
func TestBundleNodes(t *testing.T) { checkFixture(t, "func/bundle_b52", nil) }
