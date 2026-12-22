package blend

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

// attrGolden is what testdata/gen/make_attr_fixtures.py records: each mesh's edges, and each attribute's domain, type and values as Blender's Python API reads them.
type attrGolden struct {
	Objects map[string]struct {
		Edges      [][2]int32      `json:"edges"`
		WorldEdges [][2][3]float64 `json:"world_edges"`
		Attributes map[string]struct {
			Domain string          `json:"domain"`
			Type   string          `json:"type"`
			Values json.RawMessage `json:"values"`
		} `json:"attributes"`
		Seams []float64 `json:"seams"`
		Sharp []float64 `json:"sharp"`
	} `json:"objects"`
	Subdivided map[string]struct {
		Lo, Hi   [3]float64
		Vertices int
	} `json:"subdivided"`
}

func readAttrGolden(t *testing.T) attrGolden {
	t.Helper()
	data, err := os.ReadFile("testdata/attrs/attrs_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g attrGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

// blenderTypes maps Blender's Python names of attribute types to Attribute.Type.
var blenderTypes = map[string]string{"BOOLEAN": "bool", "INT8": "int8", "INT16_2D": "int16_2d", "INT": "int32", "INT32_2D": "int32_2d", "FLOAT": "float", "FLOAT2": "float2", "FLOAT_VECTOR": "float3", "FLOAT4X4": "float4x4", "BYTE_COLOR": "byte_color", "FLOAT_COLOR": "float_color", "QUATERNION": "quaternion", "STRING": "string"}

// TestAttributesMatchBlender reads the attribute fixture and holds every mesh's generic attributes, of every type on every domain, to the values Blender's Python API reads (byte colours within 1e-6 of its linear conversion), and its edge and vertex creases, bevel weights, sharp edges and seams to Blender's.
func TestAttributesMatchBlender(t *testing.T) {
	g := readAttrGolden(t)
	sc := readFixture(t, "attrs/attrs_b52")
	for _, w := range sc.Warnings {
		t.Errorf("warning: %+v", w)
	}
	byName := map[string]*Object{}
	for _, o := range sc.Objects {
		byName[o.Name] = o
	}
	for name, want := range g.Objects {
		o := byName[name]
		if o == nil || o.Mesh == nil {
			t.Fatalf("no mesh for %s", name)
		}
		m := o.Mesh
		if !slices.Equal(m.Edges, want.Edges) {
			t.Errorf("%s: edges %v, want %v", name, m.Edges, want.Edges)
		}
		got := map[string]Attribute{}
		for _, a := range m.Attributes {
			got[a.Name] = a
		}
		for an, wa := range want.Attributes {
			a, ok := got[an]
			if !ok {
				t.Errorf("%s: no attribute %s", name, an)
				continue
			}
			delete(got, an)
			if a.Domain != strings.ToLower(wa.Domain) || a.Type != blenderTypes[wa.Type] {
				t.Errorf("%s.%s: %s %s, want %s %s", name, an, a.Domain, a.Type, wa.Domain, wa.Type)
			}
			if wa.Type == "STRING" {
				if a.Values != nil {
					t.Errorf("%s.%s: a string attribute holds values", name, an)
				}
				continue
			}
			var vals []float64
			if err := json.Unmarshal(wa.Values, &vals); err != nil {
				t.Fatal(err)
			}
			if len(a.Values) != len(vals) {
				t.Errorf("%s.%s: %d values, want %d", name, an, len(a.Values), len(vals))
				continue
			}
			for i, v := range vals {
				if math.Abs(float64(a.Values[i])-v) > 1e-6*max(1, math.Abs(v)) {
					t.Errorf("%s.%s[%d] = %v, want %v", name, an, i, a.Values[i], v)
					break
				}
			}
		}
		for an := range got {
			t.Errorf("%s: attribute %s that Blender does not list", name, an)
		}
		t.Logf("%s: %d attributes", name, len(want.Attributes))
		floats := func(xs []float32) []float64 {
			out := make([]float64, len(xs))
			for i, x := range xs {
				out[i] = float64(x)
			}
			return out
		}
		marks := []struct {
			what string
			got  []float32
		}{{"crease_edge", m.EdgeCrease}, {"bevel_weight_edge", m.EdgeBevelWeight}, {"crease_vert", m.VertexCrease}, {"bevel_weight_vert", m.VertexBevelWeight}}
		for _, mk := range marks {
			wa, ok := want.Attributes[mk.what]
			if !ok {
				if mk.got != nil {
					t.Errorf("%s: %s %v, Blender has none", name, mk.what, mk.got)
				}
				continue
			}
			var vals []float64
			if err := json.Unmarshal(wa.Values, &vals); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(floats(mk.got), vals) {
				t.Errorf("%s: %s %v, want %v", name, mk.what, mk.got, vals)
			}
		}
		bools := func(xs []bool, n int) []float64 {
			out := make([]float64, n)
			for i := range out {
				if i < len(xs) && xs[i] {
					out[i] = 1
				}
			}
			return out
		}
		if got := bools(m.Seams, len(m.Edges)); !slices.Equal(got, want.Seams) {
			t.Errorf("%s: seams %v, want %v", name, got, want.Seams)
		}
		if got := bools(m.SharpEdges, len(m.Edges)); !slices.Equal(got, want.Sharp) {
			t.Errorf("%s: sharp edges %v, want %v", name, got, want.Sharp)
		}
	}
}
