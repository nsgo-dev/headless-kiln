package scenemeshops

import (
	"context"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// addFacet adds a flat side with cells cells each way between four corners, in order round it, that faces away from from.
func addFacet(m *render3d.Mesh, p [4]math3d.Vec3, cells int, from math3d.Vec3) {
	n := p[1].Sub(p[0]).Cross(p[2].Sub(p[0])).Norm()
	if n.Dot(p[0].Add(p[2]).Scale(0.5).Sub(from)) < 0 {
		p[1], p[3], n = p[3], p[1], n.Scale(-1)
	}
	base := uint32(len(m.Positions))
	for i := range cells + 1 {
		for j := range cells + 1 {
			u, v := float32(i)/float32(cells), float32(j)/float32(cells)
			m.Positions = append(m.Positions, p[0].Scale((1-u)*(1-v)).Add(p[1].Scale(u*(1-v))).Add(p[2].Scale(u*v)).Add(p[3].Scale((1-u)*v)))
			m.Normals = append(m.Normals, n)
		}
	}
	for i := range uint32(cells) {
		for j := range uint32(cells) {
			a, b := base+i*uint32(cells+1)+j, base+(i+1)*uint32(cells+1)+j
			m.Indices = append(m.Indices, a, b, b+1, a, b+1, a+1)
		}
	}
}

// addBlock adds a box between lo and hi whose sides have cells cells each way.
func addBlock(m *render3d.Mesh, lo, hi math3d.Vec3, cells int) {
	l, h := [3]float32{lo.X, lo.Y, lo.Z}, [3]float32{hi.X, hi.Y, hi.Z}
	for a := range 3 {
		for _, side := range [2][3]float32{l, h} {
			var p [4]math3d.Vec3
			for k, c := range [4][2]bool{{false, false}, {true, false}, {true, true}, {false, true}} {
				at := l
				at[a] = side[a]
				for i, up := range c {
					if b := (a + 1 + i) % 3; up {
						at[b] = h[b]
					}
				}
				p[k] = math3d.Vec3{X: at[0], Y: at[1], Z: at[2]}
			}
			addFacet(m, p, cells, lo.Add(hi).Scale(0.5))
		}
	}
}

// addArch adds a bar of steps steps bent over half a circle around the X axis, from radius in to out and from x0 to x1 along it.
func addArch(m *render3d.Mesh, x0, x1, in, out float32, steps int) {
	ring := func(k int) [4]math3d.Vec3 {
		a := math.Pi * float64(k) / float64(steps)
		c, s := float32(math.Cos(a)), float32(math.Sin(a))
		return [4]math3d.Vec3{{X: x0, Y: in * s, Z: in * c}, {X: x1, Y: in * s, Z: in * c}, {X: x1, Y: out * s, Z: out * c}, {X: x0, Y: out * s, Z: out * c}}
	}
	for k := range steps {
		p, q := ring(k), ring(k+1)
		middle := p[0].Add(p[2]).Add(q[0]).Add(q[2]).Scale(0.25)
		for i := range 4 {
			j := (i + 1) % 4
			addFacet(m, [4]math3d.Vec3{p[i], p[j], q[j], q[i]}, 1, middle)
		}
		if k == 0 {
			addFacet(m, p, 1, middle)
		}
		if k == steps-1 {
			addFacet(m, q, 1, middle)
		}
	}
}

// makeTrunk builds a trunk: a block under a round lid, three iron bands over the lid, four upright plates on the front and four on the back of the block and a row of rivets on its front.
func makeTrunk() *scenemodel.Built {
	var wood, iron render3d.Mesh
	addBlock(&wood, math3d.Vec3{X: -0.8, Y: -0.6, Z: -0.5}, math3d.Vec3{X: 0.8, Y: 0, Z: 0.5}, 12)
	addArch(&wood, -0.8, 0.8, 0.02, 0.5, 24)
	for _, x := range []float32{-0.5, 0, 0.5} {
		addArch(&iron, x-0.05, x+0.05, 0.5, 0.54, 24)
	}
	for _, x := range []float32{-0.8, -0.3, 0.2, 0.7} {
		for _, z := range []float32{0.5, -0.52} {
			addBlock(&iron, math3d.Vec3{X: x, Y: -0.6, Z: z}, math3d.Vec3{X: x + 0.1, Y: 0, Z: z + 0.02}, 5)
		}
	}
	for i := range 12 {
		addTurned(&iron, math3d.Vec3{X: -0.6 + 0.1*float32(i), Y: -0.3, Z: 0.5}, 10, [2]float64{0.012, 0}, [2]float64{0.012, 0.012}, [2]float64{0.006, 0.02})
	}
	b := makeLODGenBuiltMesh("trunk", wood)
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, scenemodel.Part{MeshID: 2, MaterialID: 2, Mesh: iron, Material: scenemodel.Material{Name: "iron"}})
	return b
}

// TestLODChainKeepsArches holds the bands over a round lid to staying arches over it at every level, where a plain box around one would stand as an upright slab and a few triangles left of one would be splinters.
func TestLODChainKeepsArches(t *testing.T) {
	b := makeTrunk()
	chain := valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.3, 0.15, 0.05, 0.02}})
	for _, lv := range chain.Levels[1:] {
		rep := lv.Report
		if rep.Triangles > rep.TargetTriangles {
			t.Errorf("LOD%d has %d triangles of the %d asked", rep.Level, rep.Triangles, rep.TargetTriangles)
		}
		if rep.MaxError > 0.05*chain.BoundingDiagonal {
			t.Errorf("LOD%d lies %.1f%% of the model's size from it", rep.Level, 100*rep.MaxError/chain.BoundingDiagonal)
		}
		s, shells := levelShells(lv.Parts[b.Drawables[0]][1].Mesh)
		bands := 0
		for _, sh := range shells {
			top, tall := math.Inf(-1), 0.0
			for _, i := range sh {
				lo, hi := math.Inf(1), math.Inf(-1)
				for _, v := range s.Tris[i] {
					lo, hi = min(lo, s.Pos[v][1]), max(hi, s.Pos[v][1])
				}
				top, tall = max(top, hi), max(tall, hi-lo)
			}
			if top < 0.3 {
				continue
			}
			bands++
			if tall > 0.48 {
				t.Errorf("LOD%d has a band with a side %.2f tall, as an upright slab has", rep.Level, tall)
			}
		}
		if bands != 3 {
			t.Errorf("LOD%d has %d bands, want 3", rep.Level, bands)
		}
	}
}

// TestLODChainBlocks holds models of blocks to levels of plain boxes however deep they go.
func TestLODChainBlocks(t *testing.T) {
	var m render3d.Mesh
	const boards = 6
	for i := range boards {
		y := 0.2 * float32(i)
		addBlock(&m, math3d.Vec3{X: -0.5, Y: y, Z: -0.5}, math3d.Vec3{X: 0.5, Y: y + 0.19, Z: 0.5}, 8)
	}
	chain, err := BuildLODChain(context.Background(), makeLODGenBuiltMesh("blocks", m), scenelod.LODGenOptions{Ratios: []float64{1, 0.3, 0.1, 0.02}})
	if err != nil {
		t.Fatal(err)
	}
	last := chain.Levels[len(chain.Levels)-1]
	if last.Report.Triangles > last.Report.TargetTriangles || last.Report.MaxError > 1e-3 {
		t.Errorf("%d triangles of the %d asked lie %.4f off", last.Report.Triangles, last.Report.TargetTriangles, last.Report.MaxError)
	}
}
