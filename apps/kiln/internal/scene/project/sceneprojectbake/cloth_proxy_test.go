package sceneprojectbake

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// capeSheet is a cape: a flat 1 m by 1.2 m grid of cols by rows vertices in the z=0 plane, its top edge at y=1.5.
func capeSheet(cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	for r := range rows {
		for c := range cols {
			m.Positions = append(m.Positions, math3d.Vec3{X: -0.5 + float32(c)/float32(cols-1), Y: 1.5 - 1.2*float32(r)/float32(rows-1)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		}
	}
	for r := range rows - 1 {
		for c := range cols - 1 {
			a := uint32(r*cols + c)
			m.Indices = append(m.Indices, a, a+uint32(cols), a+1, a+1, a+uint32(cols), a+uint32(cols)+1)
		}
	}
	return m
}

// TestClothProxyCape remeshes a dense rigid cape pinned by a shoulder box into an even proxy, and checks that the outline's corners stay, the proxy lies on the sheet, the top edge is pinned, every cape vertex binds onto the proxy and a rigid motion of the proxy carries the cape exactly.
func TestClothProxyCape(t *testing.T) {
	build := func() (*scenemodel.Built, *sceneclothproxy.ClothProxy) {
		root := scene3d.NewNode("root")
		node := scene3d.NewNode("Cape")
		node.SetPosition(math3d.Vec3{Z: 0.2})
		_ = root.AddChild(node)
		body := scene3d.NewNode("Body")
		_ = root.AddChild(body)
		b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{
			{Object: "body", Node: body, Parts: []scenemodel.Part{{Mesh: testBox([3]float32{-0.6, 1.45, 0}, [3]float32{0.6, 1.7, 0.4}, [2]float32{}, 0.1), MeshID: 1, MaterialID: 1}}},
			{Object: "cape", Node: node, Parts: []scenemodel.Part{{Mesh: capeSheet(41, 49), Material: scenemodel.Material{Name: "CapeCloth"}}}},
		}, Meshes: 2, Materials: 2}
		// The cape is named by its material, and the model's other mesh, a shoulder box, backs it.
		cp, err := sceneclothproxy.AddClothProxy(b, sceneclothproxy.ClothProxySpec{Garment: "CapeCloth", EdgeLength: 0.1, Mask: sceneclothproxy.ClothMaskSpec{MaxDist: 0.2, PinBelow: 0.01, BackstopOffset: 0.01}, BodySelf: true, BindWarn: 0.001})
		if err != nil {
			t.Fatal(err)
		}
		return b, cp
	}
	b, cp := build()
	if cp.Name != "CapeCloth"+sceneclothproxy.ClothProxySuffix || cp.Skinned || len(b.Drawables) != 3 || b.Drawables[2].Node.Name != cp.Name || b.Drawables[2].Parts[0].MeshID != 2 || b.Meshes != 3 {
		t.Fatalf("proxy %q skinned %v in %d drawables", cp.Name, cp.Skinned, len(b.Drawables))
	}
	// An even mesh of 0.1 m edges over 1.2 m² has about 2A/(√3 L²) = 139 interior vertices, more along the outline.
	if cp.Vertices < 120 || cp.Vertices > 220 {
		t.Errorf("proxy has %d vertices, want about 160", cp.Vertices)
	}
	if math.Abs(cp.MeanEdge-0.1) > 0.015 || cp.EdgeCV > 0.2 {
		t.Errorf("edges mean %.4f CV %.3f (min %.4f max %.4f), want near 0.1 and even", cp.MeanEdge, cp.EdgeCV, cp.MinEdge, cp.MaxEdge)
	}
	for _, c := range [][2]float64{{-0.5, 1.5}, {0.5, 1.5}, {-0.5, 0.3}, {0.5, 0.3}} {
		found := false
		for _, p := range cp.Pos {
			if math.Abs(p[0]-c[0]) < 1e-6 && math.Abs(p[1]-c[1]) < 1e-6 {
				found = true
			}
		}
		if !found {
			t.Errorf("corner %v of the cape is gone from the proxy", c)
		}
	}
	for v, p := range cp.Pos {
		if math.Abs(p[2]-0.2) > 1e-6 || p[0] < -0.5-1e-6 || p[0] > 0.5+1e-6 || p[1] < 0.3-1e-6 || p[1] > 1.5+1e-6 {
			t.Fatalf("proxy vertex %d at %v is off the sheet", v, p)
		}
	}
	t.Logf("proxy %d vertices %d triangles, edges mean %.4f CV %.3f min %.4f max %.4f, pinned %d", cp.Vertices, cp.Triangles, cp.MeanEdge, cp.EdgeCV, cp.MinEdge, cp.MaxEdge, cp.Mask.Pinned)
	mp := cp.Mask.Parts[0]
	for v, p := range cp.Pos {
		if p[1] > 1.5-1e-6 && mp.MaxDist[v] != 0 {
			t.Errorf("top edge vertex %d has MaxDistance %v, want pinned", v, mp.MaxDist[v])
		}
		if p[1] < 0.31 && mp.MaxDist[v] < 0.15 {
			t.Errorf("hem vertex %d has MaxDistance %v, want near the 0.2 cap", v, mp.MaxDist[v])
		}
	}
	if cp.RenderVertices != 41*49 || cp.Outside != 0 || cp.MaxBindDist > 1e-6 {
		t.Errorf("%d render vertices, %d outside, max bind distance %v; want all 2009 on the flat proxy", cp.RenderVertices, cp.Outside, cp.MaxBindDist)
	}

	// A rigid motion of the proxy moves the cape by the same motion.
	rot := math3d.RotateY(0.7).Mul(math3d.RotateX(-0.3))
	move := func(p [3]float64) [3]float64 {
		q := rot.TransformPoint(scenecore1.V32(p))
		return [3]float64{float64(q.X) + 0.3, float64(q.Y) - 0.1, float64(q.Z) + 2}
	}
	moved := make([][3]float64, len(cp.Pos))
	for v, p := range cp.Pos {
		moved[v] = move(p)
	}
	got, err := cp.Reconstruct(moved)
	if err != nil {
		t.Fatal(err)
	}
	worst := 0.0
	for v, lp := range b.Drawables[1].Parts[0].Mesh.Positions {
		want := move([3]float64{float64(lp.X), float64(lp.Y), float64(lp.Z) + 0.2})
		worst = max(worst, scenesculpt.Norm3(scenecore3.Sub3(got[0][v], want)))
	}
	if worst > 1e-5 {
		t.Errorf("rigid round trip error %v m, want under 1e-5", worst)
	}

	_, again := build()
	if again.Vertices != cp.Vertices || again.MeanEdge != cp.MeanEdge || again.Pos[len(again.Pos)-1] != cp.Pos[len(cp.Pos)-1] {
		t.Error("two proxies of one cape differ")
	}
}
