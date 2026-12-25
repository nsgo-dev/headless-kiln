package blendtests

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// attrFixture is what make_attr_fixtures.py records of each mesh: its edges' ends in Blender's world and its attributes.
type attrFixture struct {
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
}

// customVertices returns, per mesh node and custom attribute, the distinct vertices of its primitives as world position and the attribute's values, rounded, with the attribute's component type, normalization and width.
func customVertices(t *testing.T, doc *gltf.Document) map[string]map[string][]string {
	t.Helper()
	r := func(v float32) string { return fmt.Sprintf("%.4f", math.Round(float64(v)*1e4)/1e4+0) }
	out := map[string]map[string][]string{}
	for _, n := range doc.Nodes {
		if n.Mesh < 0 {
			continue
		}
		attrs := map[string][]string{}
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for name, a := range p.Custom {
				head := fmt.Sprintf("%d/%t/%d", a.ComponentType, a.Normalized, a.Components)
				for i, pos := range p.Positions {
					q := n.WorldMatrix.TransformPoint(pos)
					s := head + " " + r(q.X) + "," + r(q.Y) + "," + r(q.Z) + " ="
					for _, v := range a.Data[i*a.Components : (i+1)*a.Components] {
						s += " " + r(v)
					}
					attrs[name] = append(attrs[name], s)
				}
			}
		}
		for name, vs := range attrs {
			slices.Sort(vs)
			attrs[name] = slices.Compact(vs)
		}
		out[n.Name] = attrs
	}
	return out
}

// TestConvertBlendAttributesMatchBlenderGLTF converts the attribute fixture and compares it with Blender 5.2's glTF export of it with the Attributes option on: the meshes' vertices, and every underscore attribute Blender writes, of every type on the point, face and corner domains, with the same name, component type and values at each vertex. kiln adds the face sets and sculpt mask, and reports the edge, string and 2D integer attributes and the vertex creases it leaves out. The marks and seams it returns are the fixture's, at the edges' world positions in glTF's frame.
func TestConvertBlendAttributesMatchBlenderGLTF(t *testing.T) {
	glb, rep := convertFixture(t, "attrs/attrs_b52")
	gotDoc, got := loadGLBParts(t, glb)
	wantData, err := os.ReadFile(blendTestdata + "attrs/attrs_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	wantDoc, want := loadGLBParts(t, wantData)
	compareGLBParts(t, got, want)

	gotAttrs, wantAttrs := customVertices(t, gotDoc), customVertices(t, wantDoc)
	for node, wa := range wantAttrs {
		ga := gotAttrs[node]
		for name, wv := range wa {
			if gv := ga[name]; !slices.Equal(gv, wv) {
				t.Errorf("%s %s:\n%v\nwant\n%v", node, name, gv, wv)
			}
		}
		for name := range ga {
			if _, ok := wa[name]; !ok && name != "_FACE_SETS" && name != "_SCULPT_MASK" {
				t.Errorf("%s: attribute %s, which Blender does not write", node, name)
			}
		}
	}
	if n := len(wantAttrs["Attrs"]); n != 30 {
		t.Errorf("Blender's export has %d attributes, want 30: %v", n, slices.Sorted(maps.Keys(wantAttrs["Attrs"])))
	}
	// The face sets 1, 2, 2 and 3 are bits 0, 1 and 2, and the sculpt mask goes on as it is.
	sets := map[string]bool{}
	for _, v := range gotAttrs["Attrs"]["_FACE_SETS"] {
		sets[v[strings.Index(v, "=")+2:]] = true
	}
	if len(sets) != 3 || !sets["1.0000"] || !sets["2.0000"] || !sets["4.0000"] {
		t.Errorf("_FACE_SETS values %v, want 1, 2 and 4", sets)
	}
	if n := len(gotAttrs["Attrs"]["_SCULPT_MASK"]); n != 9 {
		t.Errorf("_SCULPT_MASK on %d distinct vertices, want 9", n)
	}

	var dropped []string
	for _, d := range rep.Dropped {
		dropped = append(dropped, d.Kind+" "+d.Target+": "+d.Detail)
	}
	wantDrops := []string{"edge_marks Marks: vertex creases and bevel weights are left out"}
	for _, ty := range []string{"float", "int", "int8", "boolean", "float2", "float_vector", "float_color", "byte_color", "quaternion", "float4x4", "int32_2d", "int16_2d", "string"} {
		wantDrops = append(wantDrops, fmt.Sprintf("attribute Attrs: the edge attribute _%s_edge is left out", ty))
	}
	for _, d := range []string{"point", "face", "corner"} {
		wantDrops = append(wantDrops, "attribute Attrs: the string attribute _string_"+d, "attribute Attrs: the int32_2d attribute _int32_2d_"+d, "attribute Attrs: the int16_2d attribute _int16_2d_"+d)
	}
	for _, w := range wantDrops {
		if !slices.ContainsFunc(dropped, func(d string) bool { return strings.HasPrefix(d, w) }) {
			t.Errorf("no report %q in\n%s", w, strings.Join(dropped, "\n"))
		}
	}
	if len(dropped) != len(wantDrops) {
		t.Errorf("%d reports, want %d:\n%s", len(dropped), len(wantDrops), strings.Join(dropped, "\n"))
	}

	data, err := os.ReadFile(blendTestdata + "attrs/attrs_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx attrFixture
	if err := json.Unmarshal(data, &fx); err != nil {
		t.Fatal(err)
	}
	yUp := func(p [3]float64) [3]float64 { return [3]float64{p[0], p[2], -p[1]} }
	var wantMarks []edgemarks.Edge
	var wantSeams []string
	seamKey := func(a, b [3]float64) string {
		r := func(p [3]float64) string { return fmt.Sprintf("%.4f,%.4f,%.4f", p[0]+0, p[1]+0, p[2]+0) }
		x, y := r(a), r(b)
		if x > y {
			x, y = y, x
		}
		return x + " " + y
	}
	for _, name := range []string{"Marks", "Creased", "Attrs"} {
		o := fx.Objects[name]
		vals := func(attr string) []float64 {
			var out []float64
			if a, ok := o.Attributes[attr]; ok {
				if err := json.Unmarshal(a.Values, &out); err != nil {
					t.Fatal(err)
				}
			}
			return out
		}
		crease, bevel := vals("crease_edge"), vals("bevel_weight_edge")
		for e, we := range o.WorldEdges {
			var mk edgemarks.Mark
			if crease != nil {
				mk.Crease = crease[e]
			}
			if bevel != nil {
				mk.BevelWeight = bevel[e]
			}
			mk.Sharp = o.Sharp[e] != 0
			wantMarks = append(wantMarks, edgemarks.Edge{A: yUp(we[0]), B: yUp(we[1]), Mark: mk})
			if o.Seams[e] != 0 {
				wantSeams = append(wantSeams, seamKey(yUp(we[0]), yUp(we[1])))
			}
		}
	}
	wantCanon, gotCanon := edgemarks.Canonical(wantMarks), edgemarks.Canonical(rep.EdgeMarks)
	if len(gotCanon) != len(wantCanon) || len(wantCanon) != 10 {
		t.Fatalf("%d marked edges, want %d (10)", len(gotCanon), len(wantCanon))
	}
	for i, w := range wantCanon {
		g := gotCanon[i]
		for k := range 3 {
			if math.Abs(g.A[k]-w.A[k]) > 1e-5 || math.Abs(g.B[k]-w.B[k]) > 1e-5 {
				t.Errorf("mark %d at %v-%v, want %v-%v", i, g.A, g.B, w.A, w.B)
				break
			}
		}
		if math.Abs(g.Crease-w.Crease) > 1e-6 || math.Abs(g.BevelWeight-w.BevelWeight) > 1e-6 || g.Sharp != w.Sharp {
			t.Errorf("mark %d %+v, want %+v", i, g.Mark, w.Mark)
		}
	}
	var gotSeams []string
	for _, s := range rep.Seams {
		gotSeams = append(gotSeams, seamKey(s[0], s[1]))
	}
	slices.Sort(gotSeams)
	slices.Sort(wantSeams)
	if !slices.Equal(gotSeams, wantSeams) || len(wantSeams) != 2 {
		t.Errorf("seams %v, want %v", gotSeams, wantSeams)
	}
}

// TestConvertBlendNonFinite converts nonfinite_b52.blend (generator testdata/gen/make_nonfinite_fixtures.py), whose Geometry Nodes modifiers make infinite and not-a-number values, and holds what it writes to what Blender evaluates: a valid GLB without the point and the curve that have no finite position, 0 for every other such value, as Blender's exporter writes one in an attribute a mesh stores, and each reported with its object and attribute.
func TestConvertBlendNonFinite(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "nonfinite_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "nonfinite_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	// A value that is not finite is null.
	var rec map[string]map[string][][]*float32
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatal(err)
	}
	ref, err := os.ReadFile(dir + "nonfinite_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range gltfvalidate.Validate(glb, "nonfinite.glb", gltfvalidate.Options{}).Issues.Messages {
		if m.Severity == gltfvalidate.SeverityError {
			t.Errorf("%s %s: %s", m.Code, m.Pointer, m.Message)
		}
	}
	var drops []string
	for _, d := range rep.Dropped {
		drops = append(drops, d.Target+": "+d.Detail)
	}
	for _, want := range []string{
		"Points: 1 of 5 points are left out", "Points: 1 values of the attribute radius", "Points: 2 values of the attribute heat", "Points: 1 values of the attribute tint",
		"Curves: 1 of 3 curves are left out", "Curves: 1 values of the attribute heat",
		"Mesh: 2 values of the attribute _heat", "Mesh: 1 values of the attribute UVMap", "Mesh: 1 values of the attribute Paint", "Stored: 2 values of the attribute _heat",
	} {
		if !slices.ContainsFunc(drops, func(d string) bool { return strings.HasPrefix(d, want) }) {
			t.Errorf("no report %q in\n%s", want, strings.Join(drops, "\n"))
		}
	}
	if len(drops) != 10 {
		t.Errorf("%d reports, want 10:\n%s", len(drops), strings.Join(drops, "\n"))
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	prims := map[string]gltf.Primitive{}
	for _, n := range doc.Nodes {
		if n.Mesh >= 0 {
			prims[n.Name] = doc.Meshes[n.Mesh].Primitives[0]
		}
	}
	// value returns component k of element i of an attribute as the GLB holds it.
	value := func(object, attr string, i, k int) float32 {
		if v := rec[object][attr][i][k]; v != nil {
			return *v
		}
		return 0
	}
	near := func(what string, got, want float32) {
		t.Helper()
		if math.Abs(float64(got-want)) > 1e-5 {
			t.Errorf("%s is %v, want %v", what, got, want)
		}
	}
	for object, keep := range map[string][]int{"Points": {0, 2, 3, 4}, "Curves": {0, 1, 2, 6, 7, 8}, "Mesh": {0, 1, 2, 3}} {
		p := prims[object]
		if len(p.Positions) != len(keep) {
			t.Errorf("%s has %d vertices, want %d", object, len(p.Positions), len(keep))
			continue
		}
		for v, pos := range p.Positions {
			// The mesh's vertices are matched by place, since the importer may order them anew.
			i := keep[v]
			at := func(i int) [3]float32 {
				return [3]float32{value(object, "position", i, 0), value(object, "position", i, 1), value(object, "position", i, 2)}
			}
			if object == "Mesh" {
				i = slices.IndexFunc(keep, func(i int) bool { return pos.Sub(yUp(at(i))).Len() < 1e-5 })
			}
			if i < 0 || pos.Sub(yUp(at(i))).Len() > 1e-5 {
				t.Errorf("%s vertex %d is at %v", object, v, pos)
				continue
			}
			what := fmt.Sprintf("%s vertex %d ", object, i)
			for attr, name := range map[string]string{"radius": "_RADIUS", "heat": "_HEAT", "_heat": "_HEAT"} {
				if rec[object][attr] != nil {
					near(what+name, p.Custom[name].Data[v], value(object, attr, i, 0))
				}
			}
			if name := map[string]string{"Points": "tint", "Mesh": "Paint"}[object]; name != "" {
				c := p.Colors[0][v]
				for k, got := range []float32{c.X, c.Y, c.Z, c.W} {
					near(what+name, got, value(object, name, i, k))
				}
			}
			if object == "Mesh" {
				near(what+"u", p.TexCoords[0][v].X, value(object, "UVMap", i, 0))
				near(what+"v", p.TexCoords[0][v].Y, 1-value(object, "UVMap", i, 1))
			}
		}
	}
	if got, want := prims["Curves"].Indices, []uint32{0, 1, 1, 2, 3, 4, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("the curves join points %v, want %v", got, want)
	}
	refDoc, err := gltf.Load(ref, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := prims["Stored"].Custom["_HEAT"].Data, refDoc.Meshes[0].Primitives[0].Custom["_HEAT"].Data; !slices.Equal(got, want) {
		t.Errorf("Stored _HEAT %v, Blender's exporter writes %v", got, want)
	}
}
