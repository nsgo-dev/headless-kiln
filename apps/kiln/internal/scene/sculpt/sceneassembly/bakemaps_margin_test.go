package sceneassembly

import (
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestUnwrapForBakeSizesChartsByDetail lays out two panels of one size: they get the same texels when their textures are as fine, and the one with the finer texture gets more when they are not.
func TestUnwrapForBakeSizesChartsByDetail(t *testing.T) {
	model := func(sizes [2]int) *scenemodel.Built {
		root, node := scene3d.NewNode("main"), scene3d.NewNode("panels")
		_ = root.AddChild(node)
		d := &scenemodel.Drawable{Node: node, Object: "panels"}
		for i, size := range sizes {
			x := float32(3 * i)
			d.Parts = append(d.Parts, scenemodel.Part{MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{{X: x}, {X: x + 1}, {X: x + 1, Y: 1}, {X: x, Y: 1}},
				Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
				UVs:       []math3d.Vec2{{Y: 1}, {X: 1, Y: 1}, {X: 1}, {}},
				Indices:   []uint32{0, 1, 2, 0, 2, 3},
			}, Material: scenemodel.Material{BaseColorTexture: &scenemodel.Texture{Name: "t.png", Image: image.NewNRGBA(image.Rect(0, 0, size, size))}}})
		}
		return &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"panels": node}, Drawables: []*scenemodel.Drawable{d}, Meshes: 2, Materials: 2}
	}
	side := func(m *render3d.Mesh) float64 {
		return math.Hypot(float64(m.UVs[1].X-m.UVs[0].X), float64(m.UVs[1].Y-m.UVs[0].Y))
	}
	for _, c := range []struct {
		sizes    [2]int
		min, max float64
	}{{[2]int{256, 256}, 0.99, 1.01}, {[2]int{256, 64}, 1.5, 4}} {
		b := model(c.sizes)
		at, err := UnwrapForBake(b, model(c.sizes), 256, 4)
		if err != nil || at != 256 {
			t.Fatalf("unwrap for textures of %v: atlas of %d, %v", c.sizes, at, err)
		}
		parts := b.Drawables[0].Parts
		if r := side(&parts[0].Mesh) / side(&parts[1].Mesh); r < c.min || r > c.max {
			t.Errorf("textures of %v: the first panel has %.2f times the texels of the second along a side, want %g to %g", c.sizes, r, c.min, c.max)
		}
	}
}

// TestBakeKeepsPartsThatLieCloseApart bakes a green panel that lies just under a red one, as a neck does under a scarf, onto itself: the rays for the lower one start below the upper one.
func TestBakeKeepsPartsThatLieCloseApart(t *testing.T) {
	model := func() *scenemodel.Built {
		root, node := scene3d.NewNode("main"), scene3d.NewNode("panels")
		_ = root.AddChild(node)
		d := &scenemodel.Drawable{Node: node, Object: "panels"}
		for i, c := range []math3d.Vec4{{Y: 1, W: 1}, {X: 1, W: 1}} {
			z, u := 0.01*float32(i), 0.05+0.5*float32(i)
			d.Parts = append(d.Parts, scenemodel.Part{MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{{Z: z}, {X: 1, Z: z}, {X: 1, Y: 1, Z: z}, {Y: 1, Z: z}},
				Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
				UVs:       []math3d.Vec2{{X: u, Y: 0.4}, {X: u + 0.4, Y: 0.4}, {X: u + 0.4}, {X: u}},
				Indices:   []uint32{0, 1, 2, 0, 2, 3},
			}, Material: scenemodel.Material{BaseColor: c, Roughness: 1}})
		}
		return &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"panels": node}, Drawables: []*scenemodel.Drawable{d}, Meshes: 2, Materials: 2}
	}
	res, err := BakeMaps(model(), model(), BakeMapsOptions{Size: 64, Maps: BakeMapSet{BaseColor: true}})
	if err != nil {
		t.Fatal(err)
	}
	img := res.Images["basecolor"]
	if img == nil {
		t.Fatalf("no base colour among %v", res.Maps)
	}
	if low, up := img.NRGBAAt(16, 12), img.NRGBAAt(48, 12); low.G < 200 || low.R > 50 || up.R < 200 || up.G > 50 {
		t.Errorf("the lower panel is %v and the upper one %v, want green and red", low, up)
	}
}

func TestParseBakeMarginType(t *testing.T) {
	for in, want := range map[string]BakeMarginType{"": BakeMarginExtend, "extend": BakeMarginExtend, " Adjacent ": BakeMarginAdjacent} {
		got, err := ParseBakeMarginType(in)
		if err != nil || got != want {
			t.Fatalf("ParseBakeMarginType(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ParseBakeMarginType("dilate"); err == nil {
		t.Fatal("expected an error for an unknown margin type")
	}
}
