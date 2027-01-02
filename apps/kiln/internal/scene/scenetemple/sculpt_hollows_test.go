package scenetemple

import (
	"context"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// hollowSrc is a floor with a tile lying on it, each a surface of its own, in red with a green coat.
const hollowSrc = `version: 1
resolution: 48
aoRadius: 0.08
color: '#ff0000'
coats: [{color: '#00ff00', where: cavity, amount: 0.5}]
groups:
  - {name: tile, surface: separate}
primitives:
  - {shape: box, pos: [0, -0.1, 0], size: [1, 0.2, 1], round: 0.01}
  - {shape: box, pos: [0, 0.055, 0], size: [0.4, 0.1, 0.4], round: 0.01, group: tile}
`

// greenOnTop is the share of green in the colour map on the floor's top between the given distances from the tile, and the occlusion there.
func greenOnTop(t *testing.T, src string, from, to float64) (green, open float64) {
	t.Helper()
	f := compilePBRSculpt(t, src)
	sc, xf := prepSculptForBake(t, f, 256)
	if _, err := BakeSculptPBRCtx(context.Background(), sc, f, xf, scenesculpt.SculptPBRBakeOptions{Size: 256, BakeAO: true, BakeORM: true, ModulateBaseColor: true}); err != nil {
		t.Fatal(err)
	}
	// Fine enough to meet a strip of 2 cm on the largest triangle.
	const grid = 151
	n := 0.0
	for i := range sc.Built.Drawables[0].Parts {
		p := &sc.Built.Drawables[0].Parts[i]
		colour, orm := p.Material.BaseColorTexture.Image, p.Material.OcclusionTexture.Image
		at := func(img image.Image, u, v float64) (r, g float64) {
			b := img.Bounds()
			c, d, _, _ := img.At(min(b.Dx()-1, int(u*float64(b.Dx()))), min(b.Dy()-1, int(v*float64(b.Dy())))).RGBA()
			return float64(c) / 65535, float64(d) / 65535
		}
		m := &p.Mesh
		for k := 0; k+2 < len(m.Indices); k += 3 {
			a, b, c := m.Indices[k], m.Indices[k+1], m.Indices[k+2]
			for i := 1; i < grid; i++ {
				for j := 1; i+j < grid; j++ {
					w := [3]float32{float32(i) / grid, float32(j) / grid, float32(grid-i-j) / grid}
					x := w[0]*m.Positions[a].X + w[1]*m.Positions[b].X + w[2]*m.Positions[c].X
					y := w[0]*m.Positions[a].Y + w[1]*m.Positions[b].Y + w[2]*m.Positions[c].Y
					z := w[0]*m.Positions[a].Z + w[1]*m.Positions[b].Z + w[2]*m.Positions[c].Z
					d := float64(max(x, -x, z, -z)) - 0.2
					if y > 0.02 || y < -0.02 || d < from || d > to {
						continue
					}
					u := w[0]*m.UVs[a].X + w[1]*m.UVs[b].X + w[2]*m.UVs[c].X
					v := w[0]*m.UVs[a].Y + w[1]*m.UVs[b].Y + w[2]*m.UVs[c].Y
					r, g := at(colour, float64(u), float64(v))
					o, _ := at(orm, float64(u), float64(v))
					green, open, n = green+g/max(r+g, 1e-6), open+o, n+1
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no samples on the floor")
	}
	return green / n, open / n
}

// TestCoatSeesOtherSurfaces checks that a cavity coat settles where a shell lies on the main solid, that the occlusion is dark there too, and that reach says how wide the strip is.
func TestCoatSeesOtherSurfaces(t *testing.T) {
	foot, footOpen := greenOnTop(t, hollowSrc, 0.016, 0.03)
	away, awayOpen := greenOnTop(t, hollowSrc, 0.13, 0.25)
	if foot < 0.6 || away > 0.2 {
		t.Errorf("the coat covers %.2f of the floor at the foot of the tile and %.2f away from it", foot, away)
	}
	if footOpen > awayOpen-0.2 {
		t.Errorf("the floor is open by %.2f at the foot of the tile and by %.2f away from it", footOpen, awayOpen)
	}
	mid, _ := greenOnTop(t, hollowSrc, 0.04, 0.06)
	narrow, _ := greenOnTop(t, strings.Replace(hollowSrc, "amount: 0.5", "amount: 0.5, reach: 0.03", 1), 0.04, 0.06)
	wide, _ := greenOnTop(t, strings.Replace(hollowSrc, "amount: 0.5", "amount: 0.5, reach: 0.3", 1), 0.04, 0.06)
	if !(narrow < mid-0.1 && mid < wide-0.2) {
		t.Errorf("5 cm from the tile a coat with a reach of 3 cm covers %.2f, the usual 8 cm %.2f and 30 cm %.2f", narrow, mid, wide)
	}
}

// TestPatinaOnSculpt checks that a coat that grows by water starts where a shell lies on the main solid, and that one with from stains the floor with the run-off of the tile's material alone.
func TestPatinaOnSculpt(t *testing.T) {
	bronze := strings.NewReplacer("'#ff0000'", "'#8a5a2a'\nmetallic: 1", "{color: '#00ff00', where: cavity, amount: 0.5}", "{where: patina, amount: 0.4}").Replace(hollowSrc)
	foot, _ := greenOnTop(t, bronze, 0.005, 0.02)
	away, _ := greenOnTop(t, bronze, 0.13, 0.25)
	if foot < 0.5 || away > foot-0.08 {
		t.Errorf("the share of green is %.3f at the foot of the tile and %.3f away from it", foot, away)
	}
	stone := strings.NewReplacer("color: '#ff0000'\n", "", "coats: [{color: '#00ff00', where: cavity, amount: 0.5}]", `materials:
  - {name: stone, color: '#b0a090', coats: [{where: patina, from: old-bronze}]}
  - {name: old-bronze, color: '#8a5a2a', metallic: 1, coats: [{where: patina}]}`, "round: 0.01}", "round: 0.01, material: stone}", "group: tile}", "group: tile, material: old-bronze}").Replace(hollowSrc)
	foot, _ = greenOnTop(t, stone, 0.003, 0.012)
	away, _ = greenOnTop(t, stone, 0.2, 0.29)
	if foot < away+0.03 {
		t.Errorf("the stone's share of green is %.3f at the foot of the bronze and %.3f away from it", foot, away)
	}
}

// TestShaderSees checks that only the materials that hold a share of a texel say how far to look round from it, and a paint that names only a colour none.
func TestShaderSees(t *testing.T) {
	f := compilePBRSculpt(t, `version: 1
resolution: 32
materials:
  - {name: straw, color: '#c0a050', coats: [{color: '#604020', where: cavity, amount: 0.5, reach: 0.01}, {color: '#806040', where: edge, amount: 0.2, reach: 0.05}]}
  - {name: stone, color: '#808080', coats: [{color: '#304020', where: cavity, amount: 0.5, reach: 0.05}]}
  - {name: fur, color: '#604020'}
primitives:
  - {shape: sphere, pos: [-0.3, 0, 0], radius: 0.2, material: straw}
  - {shape: sphere, pos: [0, 0, 0], radius: 0.2, material: stone}
  - {shape: sphere, pos: [0.3, 0, 0], radius: 0.2, material: fur}
  - {shape: sphere, op: paint, pos: [0, 0, 0.2], radius: 0.05, color: '#ff0000'}
`)
	mesh := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, UVs: []math3d.Vec2{{}, {X: 1}, {Y: 1}}, Indices: []uint32{0, 1, 2}}
	sh := f.NewSurfaceShader([]render3d.Mesh{mesh}, math3d.Mat4Identity(), 64)
	if got := sh.Reaches(); !slices.Equal(got, []float64{0.01, 0.05}) {
		t.Fatalf("the coats look %v far", got)
	}
	for _, c := range []struct {
		ground []float64
		want   []bool
	}{
		{[]float64{0.5, 0, 0.5, 0}, []bool{true, true}},
		{[]float64{0, 0.1, 0.9, 0}, []bool{false, true}},
		{[]float64{0, 0, 1, 0}, []bool{false, false}},
		{[]float64{0, 0, 0, 1}, []bool{false, false}},
	} {
		need := []bool{true, true}
		if sh.Sees(c.ground, need); !slices.Equal(need, c.want) {
			t.Errorf("shares %v need the reaches %v, want %v", c.ground, need, c.want)
		}
	}
}
