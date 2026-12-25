package blendtests

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

// colourSet is one colour attribute of colorsets_b52.json, as Blender's Python gives it, linear: per vertex, at its world position, for a point attribute, or per face, by its normal, for a corner one.
type colourSet struct {
	Point []struct {
		Co    [3]float32
		Color [4]float32
	}
	Face []struct {
		Normal [3]float32
		Color  [4]float32
	}
}

// TestConvertBlendColourSets converts colorsets_b52.blend (generator testdata/gen/make_colorsets_fixtures.py, Blender 5.2) and holds each cube's COLOR_n sets to the attributes Blender gives, within 1e-4, in the order Blender's exporter writes them: the attribute a material reads, else the render one of a mesh without materials, as COLOR_0, and the others after it; where the material reads none, COLOR_0 is white, Blender's placeholder, so the material draws as it does without colours. Blender 5.2's exporter writes every set but the last white, so the values are held to the attributes rather than to its GLB.
func TestConvertBlendColourSets(t *testing.T) {
	const dir = "../testdata/"
	data, err := os.ReadFile(dir + "colorsets_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "colorsets_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]colourSet
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		t.Errorf("reported %s %s: %s", d.Kind, d.Target, d.Detail)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Each cube's sets in COLOR_n order, "" for the white placeholder.
	order := map[string][]string{
		"Unread": {"", "Mask", "Grime"},
		"Read":   {"Paint", "Wear"},
		"Bare":   {"Dust", "Tint"},
		// Its cube uses vertices numbered past the corner count, so a corner colour looked up by vertex reads past its end.
		"Loose": {"", "Chalk", "Moss"},
	}
	white := colourSet{Face: make([]struct {
		Normal [3]float32
		Color  [4]float32
	}, 6)}
	for i, n := range [][3]float32{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
		white.Face[i].Normal, white.Face[i].Color = n, [4]float32{1, 1, 1, 1}
	}
	for name, sets := range order {
		p, world := colourPrimitive(t, doc, name)
		if len(p.Colors) != len(sets) {
			t.Errorf("%s: %d colour sets, want %d", name, len(p.Colors), len(sets))
			continue
		}
		for i, attr := range sets {
			ws := white
			if attr != "" {
				ws = want[name][attr]
			}
			if bad := colourMismatch(p, world, p.Colors[i], ws); bad != "" {
				t.Errorf("%s: COLOR_%d (%q) %s", name, i, attr, bad)
			}
		}
	}
}

// TestConvertBlendColoursMirrorBisect converts blendmod's mirrorbisect_b52.blend, whose meshes have two corner colour attributes and vertices numbered past their corner count, and wants both sets on each.
func TestConvertBlendColoursMirrorBisect(t *testing.T) {
	const dir = "../../../formats/blendmod/testdata/"
	data, err := os.ReadFile(dir + "mirrorbisect_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneimport.ConvertBlend(data, os.DirFS(dir), ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) == 0 {
		t.Fatal("no mesh")
	}
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			if len(p.Colors) < 2 {
				t.Errorf("%s: %d colour sets, want 2 at least", m.Name, len(p.Colors))
			}
		}
	}
}

// colourPrimitive returns the one primitive of the mesh node named name and the node's world matrix.
func colourPrimitive(t *testing.T, doc *gltf.Document, name string) (gltf.Primitive, math3d.Mat4) {
	t.Helper()
	for _, n := range doc.Nodes {
		if n.Name != name || n.Mesh < 0 {
			continue
		}
		prims := doc.Meshes[n.Mesh].Primitives
		if len(prims) != 1 {
			t.Fatalf("%s: %d primitives", name, len(prims))
		}
		return prims[0], n.WorldMatrix
	}
	t.Fatalf("no mesh node %s", name)
	return gltf.Primitive{}, math3d.Mat4{}
}

// colourMismatch describes the first vertex of p whose colour in set is not want's, matched by world position for a point attribute and by the normal of each triangle it is a corner of for a corner one, or returns "".
func colourMismatch(p gltf.Primitive, world math3d.Mat4, set []math3d.Vec4, want colourSet) string {
	near := func(c math3d.Vec4, w [4]float32) bool {
		return max(math.Abs(float64(c.X-w[0])), math.Abs(float64(c.Y-w[1])), math.Abs(float64(c.Z-w[2])), math.Abs(float64(c.W-w[3]))) <= 1e-4
	}
	if want.Point != nil {
		for v, pos := range p.Positions {
			wp := world.TransformPoint(pos)
			found := false
			for _, pt := range want.Point {
				if wp.Sub(yUp(pt.Co)).Len() < 1e-4 {
					found = true
					if !near(set[v], pt.Color) {
						return "vertex at " + vecString(wp) + " is " + vec4String(set[v]) + ", Blender's " + vec4String(math3d.Vec4{X: pt.Color[0], Y: pt.Color[1], Z: pt.Color[2], W: pt.Color[3]})
					}
				}
			}
			if !found {
				return "has a vertex at " + vecString(wp) + " that Blender's mesh lacks"
			}
		}
		return ""
	}
	for i := 0; i+2 < len(p.Indices); i += 3 {
		a, b, c := p.Indices[i], p.Indices[i+1], p.Indices[i+2]
		pa, pb, pc := world.TransformPoint(p.Positions[a]), world.TransformPoint(p.Positions[b]), world.TransformPoint(p.Positions[c])
		nrm := pb.Sub(pa).Cross(pc.Sub(pa))
		found := false
		for _, f := range want.Face {
			if nrm.Dot(yUp(f.Normal)) < 0.99*nrm.Len() {
				continue
			}
			found = true
			for _, v := range []uint32{a, b, c} {
				if !near(set[v], f.Color) {
					return "corner of the face facing " + vecString(nrm) + " is " + vec4String(set[v]) + ", Blender's " + vec4String(math3d.Vec4{X: f.Color[0], Y: f.Color[1], Z: f.Color[2], W: f.Color[3]})
				}
			}
		}
		if !found {
			return "has a triangle facing " + vecString(nrm) + " that Blender's mesh lacks"
		}
	}
	return ""
}

// yUp turns a Blender position or direction, Z up, into glTF's Y-up frame.
func yUp(v [3]float32) math3d.Vec3 { return math3d.Vec3{X: v[0], Y: v[2], Z: -v[1]} }

func vecString(v math3d.Vec3) string {
	b, _ := json.Marshal([3]float32{v.X, v.Y, v.Z})
	return string(b)
}

func vec4String(v math3d.Vec4) string {
	b, _ := json.Marshal([4]float32{v.X, v.Y, v.Z, v.W})
	return string(b)
}
