package geonodes_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/geonodes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/geonodes/graphform"
)

// fixtures are the .blend files of package blendgeo whose graphs are written as YAML, compiled again and evaluated: between them they use every node type in every mode the package evaluates.
var fixtures = []string{
	"func/core_b52", "func/func_b52", "func/bundle_b52", "func/field_b52", "strings/string_b52", "lists/list_b52", "context/geomset_b52", "context/tool_b52",
	"geom/geom_b52", "geom/sel_b52", "geom/inst_b52", "geom/instset_b52", "geom/rep_b52", "geom/foreach_b52", "geom/transfer_b52",
	"mesh/prim_b52", "mesh/topo_b52", "mesh/meshop_b52", "mesh/sample_b52", "mesh/tri_b52", "mesh/distribute_b52", "mesh/sort_b52", "mesh/normal_b52", "mesh/extrude_b52", "mesh/subdiv_b52", "mesh/dual_b52", "mesh/merge_b52", "mesh/boolean_b52", "mesh/hull_b52", "mesh/bevel_b52", "mesh/uvunwrap_b52", "mesh/tangent_b52",
	"curve/curve_b52", "curve/spline_b52", "curve/edit_b52", "curve/fillet_b52", "curve/topology_b52", "curve/interp_b52", "curve/text_b52", "curve/objinfo_b52", "curve/frame_b52", "curve/hairmod_b52", "curve/hairdeform_b52", "curve/passthrough_b52", "curve/grease_b52",
	"grid/volume_b52", "grid/volops_b52", "sim/sim_b52", "import/import_b52", "import/import_mesh_b52",
}

// elsewhere are the graphs that read more of their .blend file than nodes: the scene's frame rate, the object they are on, a rig it follows, or the frames baked into the file or beside it. For the same reason context/scene_b52, whose one graph reads the camera, is not among the fixtures.
var elsewhere = []string{"geom/geom_b52/SceneTime", "curve/objinfo_b52/self", "curve/objinfo_b52/self_instance", "curve/hairdeform_b52/HairPosed", "sim/sim_b52/Packed", "sim/sim_b52/Disk", "sim/sim_b52/NestedPacked", "sim/sim_b52/BakeNode", "sim/sim_b52/BakeStill"}

// TestGraphsOfBlendFiles holds a graph written by hand to the same graph in a .blend file: each graph of the fixtures, written as YAML and compiled, gives the geometry the .blend's gives, number for number.
func TestGraphsOfBlendFiles(t *testing.T) {
	env := &gn.Env{Nodes: blendgeo.Nodes()}
	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join("..", "blendgeo", "testdata", filepath.FromSlash(name))
			data, err := os.ReadFile(dir + ".blend")
			if err != nil {
				t.Fatal(err)
			}
			open := func(path string) ([]byte, error) {
				return os.ReadFile(filepath.Join(filepath.Dir(dir), filepath.FromSlash(strings.TrimPrefix(path, "//"))))
			}
			opts := blend.Options{Open: open, FileName: filepath.Base(dir) + ".blend"}
			sc, err := blend.ReadOptions(data, opts)
			if err != nil {
				t.Fatal(err)
			}
			graphs := 0
			for _, o := range sc.Objects {
				m := o.Mesh
				if o.Curves != nil {
					m = &blend.Mesh{Name: o.Curves.Name, Materials: o.Curves.Materials, Curves: o.Curves}
				}
				if m == nil || len(o.Modifiers) != 1 || o.Modifiers[0].Kind != "nodes" {
					continue
				}
				md := o.Modifiers[0]
				if slices.Contains(elsewhere, name+"/"+o.Name) {
					continue
				}
				want, err := gn.EvalModifierGeometry(env, o, m, md)
				if err != nil {
					continue
				}
				graphs++
				t.Run(o.Name, func(t *testing.T) {
					y, notes, err := geonodes.Decompile(md)
					if err != nil {
						t.Fatal(err)
					}
					var mats []string
					for _, mt := range m.Materials {
						if mt != nil {
							mats = append(mats, mt.Name)
						}
					}
					g, err := geonodes.Compile(y, geonodes.Options{Frame: int(sc.Frame), Materials: mats})
					if err != nil {
						t.Fatalf("%v\n%s", err, y)
					}
					made, err := blend.ReadOptions(g.Blend, opts)
					if err != nil {
						t.Fatalf("%v\n%s", err, y)
					}
					var graph *blend.Object
					for _, b := range made.Value.File().BlocksByCode("OB\x00\x00") {
						v := made.Value.File().View(b)
						c := made.Object(v)
						if c.Name == geonodes.ObjectName {
							graph = c
							continue
						}
						if from := objectOf(sc, c.Name); from != nil {
							*c = *from
						}
					}
					if graph == nil || len(graph.Modifiers) != 1 {
						t.Fatalf("no modifier in the compiled file\n%s", y)
					}
					// The graph's materials are those of its own file, so the mesh has them from there.
					given := *m
					given.Materials = slices.Clone(m.Materials)
					for i, mt := range given.Materials {
						if k := slices.IndexFunc(graph.Mesh.Materials, func(x *blend.Material) bool { return mt != nil && x != nil && x.Name == mt.Name }); k >= 0 {
							given.Materials[i] = graph.Mesh.Materials[k]
						}
					}
					got, err := gn.EvalModifierGeometry(env, o, &given, graph.Modifiers[0])
					if err != nil {
						t.Fatalf("%v\n%s", err, y)
					}
					if d := difference(got, want, ""); d != "" {
						t.Errorf("%s\nnotes %q\n%s", d, notes, y)
					}
				})
			}
			if graphs == 0 {
				t.Error("no graph evaluated")
			}
		})
	}
}

func objectOf(sc *blend.Scene, name string) *blend.Object {
	f := sc.Value.File()
	for _, b := range f.BlocksByCode("OB\x00\x00") {
		if v := f.View(b); v.IDName() == name {
			return sc.Object(v)
		}
	}
	return nil
}

// difference says how geometry got differs from want, "" when it does not.
func difference(got, want *gn.Geometry, at string) string {
	if got == nil || want == nil {
		if (got == nil) != (want == nil) {
			return at + "one is no geometry"
		}
		return ""
	}
	if got.Name != want.Name {
		return fmt.Sprintf("%sname %q, not %q", at, got.Name, want.Name)
	}
	gc, wc := got.Components(), want.Components()
	if len(gc) != len(wc) {
		return fmt.Sprintf("%s%d components, not %d", at, len(gc), len(wc))
	}
	for i, c := range gc {
		w := wc[i]
		if fmt.Sprintf("%T", c) != fmt.Sprintf("%T", w) {
			return fmt.Sprintf("%sa %T, not a %T", at, c, w)
		}
		for d := gn.Point; d <= gn.Instance; d++ {
			if c.Size(d) != w.Size(d) {
				return fmt.Sprintf("%s%T has %d %s, not %d", at, c, c.Size(d), d, w.Size(d))
			}
		}
		if d := attributes(c.Attrs(), w.Attrs(), at); d != "" {
			return d
		}
		switch c := c.(type) {
		case *gn.Mesh:
			w := w.(*gn.Mesh)
			if !slices.Equal(c.Edges, w.Edges) || !slices.Equal(c.FaceOffsets, w.FaceOffsets) || !slices.Equal(c.CornerVerts, w.CornerVerts) {
				return at + "another topology"
			}
			if g, w := materials(c), materials(w); g != w {
				return fmt.Sprintf("%smaterials %s, not %s", at, g, w)
			}
		case *gn.Curves:
			if !slices.Equal(c.CurveOffsets, w.(*gn.Curves).CurveOffsets) {
				return at + "other curves"
			}
		case *gn.Instances:
			w := w.(*gn.Instances)
			if !slices.Equal(c.Refs, w.Refs) || len(c.References) != len(w.References) {
				return at + "other references"
			}
			for k, r := range c.References {
				wr := w.References[k]
				if (r.Object == nil) != (wr.Object == nil) || r.Object != nil && r.Object.Name != wr.Object.Name {
					return fmt.Sprintf("%sreference %d is another object", at, k)
				}
				if r.Collection.Valid() != wr.Collection.Valid() || r.Collection.Valid() && r.Collection.IDName() != wr.Collection.IDName() {
					return fmt.Sprintf("%sreference %d is another collection", at, k)
				}
				if d := difference(r.Geometry, wr.Geometry, fmt.Sprintf("%sreference %d: ", at, k)); d != "" {
					return d
				}
			}
		}
	}
	return ""
}

func materials(m *gn.Mesh) string {
	if m.Src == nil {
		return "[]"
	}
	names := make([]string, len(m.Src.Materials))
	for i, mt := range m.Src.Materials {
		if mt != nil {
			names[i] = mt.Name
		}
	}
	return fmt.Sprint(names)
}

func attributes(got, want *gn.Attributes, at string) string {
	if len(got.List) != len(want.List) {
		return fmt.Sprintf("%sattributes %s, not %s", at, attributeNames(got), attributeNames(want))
	}
	for i, a := range got.List {
		w := want.List[i]
		if !strings.HasPrefix(w.Name, ".") {
			if w = want.Get(a.Name); w == nil {
				return fmt.Sprintf("%sattributes %s, not %s", at, attributeNames(got), attributeNames(want))
			}
		}
		if a.Domain != w.Domain || a.DataType != w.DataType || !slices.EqualFunc(a.Data.F, w.Data.F, func(x, y float32) bool { return math.Float32bits(x) == math.Float32bits(y) }) || !slices.Equal(a.Data.I, w.Data.I) || !slices.Equal(a.Data.B, w.Data.B) || !slices.Equal(a.Data.S, w.Data.S) {
			return fmt.Sprintf("%sattribute %s is %s %s %s, not %s %s %s", at, a.Name, a.Domain, a.DataType.Name(), head(a.Data), w.Domain, w.DataType.Name(), head(w.Data))
		}
	}
	return ""
}

func attributeNames(as *gn.Attributes) string {
	var out []string
	for _, a := range as.List {
		out = append(out, a.Name)
	}
	return strings.Join(out, " ")
}

func head(a *gn.Array) string {
	s := fmt.Sprint(a.F, a.I, a.B, a.S)
	return s[:min(len(s), 160)]
}

// TestExample compiles the example of kiln spec geonodes, whose every key the format describes.
func TestExample(t *testing.T) {
	f, err := graphform.Format()
	if err != nil {
		t.Fatal(err)
	}
	g, err := geonodes.Compile([]byte(f.Example), geonodes.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if g.Takes || len(g.Warnings) > 0 || !slices.Equal(g.Materials, []string{"rock"}) {
		t.Errorf("%+v", g)
	}
}

// Errors name the line, the key that is wrong and what there is instead, several at once.
func TestErrors(t *testing.T) {
	for _, c := range []struct {
		graph string
		want  []string
	}{
		{"nodes: {a: {type: Set Positon}}\noutput: a\n", []string{"line 1", "Set Positon", `did you mean "Set Position"`}},
		{"nodes:\n  a: {type: Cube, in: {Sise: 1}}\noutput: a\n", []string{"line 2", "node a", "Sise", `"Size"`}},
		{"nodes:\n  a: {type: Math, operation: PLUS, in: [1, 2]}\noutput: a\n", []string{"line 2", "PLUS", "ADD"}},
		{"nodes:\n  a: {type: Cube, in: {Size: b.Value}}\noutput: a\n", []string{"line 2", "a.Size", `no node "b"`}},
		{"nodes:\n  a: {type: Cube}\n  b: {type: Math, in: [a.Mesh, 1]}\noutput: a\n", []string{"line 3", "float", "geometry"}},
		{"nodes:\n  a: Cube\noutputs: a\n", []string{"line 3", "outputs", "output"}},
		{"nodes:\n  a: {type: Set Material, in: {Geometry: b, Material: gold}}\n  b: Cube\nmaterials: {god: '#ffffff'}\noutput: a\n", []string{"line 2", "gold", `did you mean "god"`}},
		{"nodes:\n  a: {type: Set Position, in: {Geometry: b}}\n  b: {type: Set Position, in: {Geometry: a}}\noutput: a\n", []string{"a", "b"}},
		{"nodes: {a: Cube}\n", []string{"output"}},
		{"nodes:\n  a: {type: Cube, in: {Sise: 1}}\n  b: {type: Cone, in: {Depht: 1}}\noutput: a\n", []string{"line 2", "line 3"}},
		{"nodes:\n  a: {type: Set Handle Type, mode: [LEFT, UP]}\noutput: a\n", []string{"line 2", "UP", "RIGHT"}},
		{"nodes:\n  a: {type: Collection Info, in: {Collection: b}}\ncollections: {b: [c], c: {objects: [b], offset: 1}}\noutput: a\n", []string{"line 3", "contains itself"}},
	} {
		_, err := geonodes.Compile([]byte(c.graph), geonodes.Options{})
		if err == nil {
			t.Errorf("accepted:\n%s", c.graph)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%q does not say %q", err, w)
			}
		}
	}
}

// Every node type the evaluator runs can be written in a graph file.
func TestCatalogue(t *testing.T) {
	all, _ := geonodes.Nodes("")
	for id := range blendgeo.Nodes() {
		if _, ok := geonodes.Nodes(id); !ok && id != "NodeGroupInput" && id != "NodeGroupOutput" {
			t.Errorf("the catalogue lacks %s", id)
		}
	}
	if !strings.Contains(all, "Set Position") {
		t.Errorf("no Set Position in %s", all)
	}
}
