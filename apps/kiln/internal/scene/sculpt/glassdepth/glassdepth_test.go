package glassdepth

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/glassvolume"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// block adds the faces of a box to m, turned inside out for a hollow.
func block(m *render3d.Mesh, lo, hi [3]float32, hollow bool) {
	for axis := range 3 {
		for side := range 2 {
			u, v := (axis+1)%3, (axis+2)%3
			n := uint32(len(m.Positions))
			var normal [3]float32
			normal[axis] = float32(2*side - 1)
			if hollow {
				normal[axis] = -normal[axis]
			}
			for _, c := range [4][2]int{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				p := [3]float32{}
				p[axis], p[u], p[v] = [2]float32{lo[axis], hi[axis]}[side], [2]float32{lo[u], hi[u]}[c[0]], [2]float32{lo[v], hi[v]}[c[1]]
				m.Positions = append(m.Positions, math3d.Vec3{X: p[0], Y: p[1], Z: p[2]})
				m.Normals = append(m.Normals, math3d.Vec3{X: normal[0], Y: normal[1], Z: normal[2]})
			}
			if (side == 1) != hollow {
				m.Indices = append(m.Indices, n, n+1, n+2, n, n+2, n+3)
			} else {
				m.Indices = append(m.Indices, n, n+2, n+1, n, n+3, n+2)
			}
		}
	}
}

// TestApply measures a bottle: a hollow box whose sides are 0.1 thick and whose floor is 0.5. From outside a side shows both, 0.2 or a little more, and the floor its whole width or what is below it.
func TestApply(t *testing.T) {
	var m render3d.Mesh
	block(&m, [3]float32{0, 0, 0}, [3]float32{2, 4, 2}, false)
	block(&m, [3]float32{0.1, 0.5, 0.1}, [3]float32{1.9, 3.9, 1.9}, true)
	green := scenemodel.Material{Name: "glass", BaseColor: math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.3, W: 1}}
	glassvolume.Fill(&green, 1, 0, 0)
	glassvolume.Fit(&green, 0.3)
	was := glassvolume.Tint(&green)
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("a"), Parts: []scenemodel.Part{
		{Mesh: m, Material: green, MaterialID: 1}, {Mesh: m, Material: scenemodel.Material{Name: "steel"}, MaterialID: 2},
	}}}}
	Apply(b)
	p := b.Drawables[0].Parts[0]
	if len(p.Mesh.UV2s) != len(m.Positions) || p.Material.LobeUVs == nil || p.Material.LobeUVs.Thickness.UVSet != 1 || len(b.Drawables[0].Parts[1].Mesh.UV2s) != 0 {
		t.Fatalf("glass has %d second coordinates and its map is read at %+v", len(p.Mesh.UV2s), p.Material.LobeUVs)
	}
	thick := func(v int) float64 {
		u := float64(p.Mesh.UV2s[v].X)
		return u * u * u * float64(p.Material.Volume.ThicknessFactor)
	}
	for v, n := range m.Normals[:24] {
		got := thick(v)
		switch {
		case n.Y > 0:
			// Straight down lie the lid and the floor, 0.6 together; the ways that lean leave through a side instead.
			if !(got > 0.45 && got < 1.3) {
				t.Errorf("the top is %g thick, want about 0.6", got)
			}
		case n.Y == 0 && m.Positions[v].Y > 1:
			if !(got > 0.19 && got < 0.45) {
				t.Errorf("a side is %g thick at %v, want 0.2 or a little more", got, m.Positions[v])
			}
		}
	}
	if now := glassvolume.Tint(&p.Material); math.Abs(float64(now.X-was.X)) > 0.02 || math.Abs(float64(now.Y-was.Y)) > 0.02 {
		t.Errorf("the glass has the colour %v, was %v", now, was)
	}
	// A gem of the same shape is deeper in colour.
	gem := green
	gem.Name, gem.IOR = "ruby", 1.8
	g := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("g"), Parts: []scenemodel.Part{{Mesh: m, Material: gem, MaterialID: 1}}}}}
	Apply(g)
	if a, b := g.Drawables[0].Parts[0].Mesh.UV2s[0].X, p.Mesh.UV2s[0].X; !(a > 1.1*b) {
		t.Errorf("a gem has %g on the ramp where glass has %g", a, b)
	}
	n := len(b.Drawables[0].Parts[0].Mesh.UV2s)
	Apply(b)
	if len(b.Drawables[0].Parts[0].Mesh.UV2s) != n || b.Drawables[0].Parts[0].Material.Volume != p.Material.Volume {
		t.Error("measuring the glass again changed it")
	}
}
