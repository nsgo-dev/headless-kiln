package sceneimport

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestConvertBlendGeometryNodesMaterials converts blendgeo's selection fixture, whose Geometry Nodes modifiers set and replace the meshes' materials, and checks each mesh draws with the materials the modifier leaves it, as Blender 5.2 evaluates them: an empty slot draws with kiln's default material, and an index past the slots with the last.
func TestConvertBlendGeometryNodesMaterials(t *testing.T) {
	glb, _ := convertFixture(t, "../../blendgeo/testdata/geom/sel_b52")
	_, parts := loadGLBParts(t, glb)
	for node, want := range map[string][]string{
		"SetMaterial":      {"A", "B", "C", "default"},
		"SetMaterialEmpty": {"A"},
		"SetMaterialAll":   {"B"},
		"ReplaceMaterial":  {"B", "C"},
		"DeleteFace":       {"A", "B"},
	} {
		var got []string
		for _, p := range parts[node] {
			got = append(got, p.material)
		}
		slices.Sort(got)
		if got = slices.Compact(got); !slices.Equal(got, want) {
			t.Errorf("%s draws with materials %q, want %q", node, got, want)
		}
	}
}

// TestConvertBlendGeometryNodesInstances converts blendgeo's instancing fixture and compares it with Blender 5.2's glTF export of it, which writes each instance as a child node of its object: the instances kiln writes as child nodes of the object place the same triangles at the same world positions, and Scatter's grid places its five cones.
func TestConvertBlendGeometryNodesInstances(t *testing.T) {
	glb, _ := convertFixture(t, "../../blendgeo/testdata/geom/inst_b52")
	gotDoc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantData, err := os.ReadFile(blendTestdata + "../../blendgeo/testdata/geom/inst_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	wantDoc, err := gltf.Load(wantData, nil)
	if err != nil {
		t.Fatal(err)
	}
	// surface is the triangle count and the distinct world positions, rounded, of the triangles the node named name and its descendants draw, leaving out its children whose indices skip lists.
	surface := func(doc *gltf.Document, name string, skip ...int) (int, []string) {
		tris := 0
		var ps []string
		var walk func(i int)
		walk = func(i int) {
			n := doc.Nodes[i]
			if n.Mesh >= 0 {
				for _, p := range doc.Meshes[n.Mesh].Primitives {
					tris += len(p.Indices) / 3
					for _, i := range p.Indices {
						q := n.WorldMatrix.TransformPoint(p.Positions[i])
						ps = append(ps, strings.ReplaceAll(fmt.Sprintf("%.3f,%.3f,%.3f", q.X, q.Y, q.Z), "-0.000", "0.000"))
					}
				}
			}
			for k, c := range n.Children {
				if n.Name != name || !slices.Contains(skip, k) {
					walk(c)
				}
			}
		}
		for i, n := range doc.Nodes {
			if n.Name == name {
				walk(i)
			}
		}
		slices.Sort(ps)
		return tris, slices.Compact(ps)
	}
	for _, name := range []string{"Scatter", "ScatterRealized", "PickInstance", "InstanceTransforms", "GeometryToInstance", "RealizeDepth", "CollectionOriginalSeparate", "CollectionRelative", "CollectionRealized", "ObjectInfoRelative", "ObjectInfoRelativeInstance"} {
		var skip []int
		if name == "InstanceTransforms" {
			// Blender's exporter writes instances 1 and 3, which the global scales shear, at the nearest translation, rotation and scale; kiln draws their meshes sheared, which blendgeo's TestInstances holds to Blender's transforms.
			skip = []int{1, 3}
		}
		gt, gp := surface(gotDoc, name, skip...)
		wt, wp := surface(wantDoc, name, skip...)
		if gt == 0 || gt != wt || !slices.Equal(gp, wp) {
			t.Errorf("%s draws %d triangles at %d places, Blender %d at %d", name, gt, len(gp), wt, len(wp))
		}
	}
	for _, nd := range gotDoc.Nodes {
		if (nd.Name == "InstanceTransforms.instance.1" || nd.Name == "InstanceTransforms.instance.3") && !nd.LocalMatrix.ApproxEqual(math3d.Mat4Identity(), 1e-6) {
			t.Errorf("the sheared instance %s keeps a node transform", nd.Name)
		}
	}
	n := 0
	for _, nd := range gotDoc.Nodes {
		if strings.HasPrefix(nd.Name, "Scatter.instance.") {
			n++
		}
	}
	if n != 5 {
		t.Errorf("Scatter places %d instances, want 5", n)
	}
}
