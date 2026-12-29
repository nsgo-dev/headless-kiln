package authormeshislands

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestMeshBooleanKeepsChartsWhole drills a box whose faces each hold two charts, one per triangle, meeting along the diagonal: every triangle of the result has to be textured by the chart it was cut from, with all three corners, though the two lie in one plane and share the diagonal.
func TestMeshBooleanKeepsChartsWhole(t *testing.T) {
	base := makeTestBoxScene(t, "base", "paint", 2, 2, 2, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
	// Corners of their own for every triangle, the second of each face mapped at another scale far from the first.
	type chart struct {
		p  [3]math3d.Vec3
		uv [3]math3d.Vec2
	}
	var charts []chart
	for pi := range base.Built.Drawables[0].Parts {
		m := &base.Built.Drawables[0].Parts[pi].Mesh
		old := *m
		m.Positions, m.Normals, m.UVs, m.Tangents, m.Indices = nil, nil, nil, nil, nil
		for i := 0; i+2 < len(old.Indices); i += 3 {
			var c chart
			for k, v := range old.Indices[i : i+3] {
				p, n := old.Positions[v], old.Normals[v]
				var x, y float32
				switch {
				case math.Abs(float64(n.X)) > 0.5:
					x, y = p.Y, p.Z
				case math.Abs(float64(n.Y)) > 0.5:
					x, y = p.Z, p.X
				default:
					x, y = p.X, p.Y
				}
				at := float32(len(charts))
				c.p[k], c.uv[k] = p, math3d.Vec2{X: 10*at + x*(1+at/4), Y: y}
				m.Positions, m.Normals, m.UVs = append(m.Positions, p), append(m.Normals, n), append(m.UVs, c.uv[k])
				m.Indices = append(m.Indices, uint32(len(m.Indices)))
			}
			charts = append(charts, c)
		}
	}
	if len(charts) != 12 {
		t.Fatalf("the box has %d triangles, want 12", len(charts))
	}

	cutter := makeTestBoxScene(t, "cutter", "steel", 0.5, 3, 0.5, math3d.Vec4{X: 0.4, Y: 0.4, Z: 0.4, W: 1})
	res, rep, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{Op: MeshBooleanDifference, Offset: [3]float64{0.2, 0, 0.1}, AutoUV: true, RecalcNormals: true, RepairInputs: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Watertight {
		t.Error("the drilled box is not watertight")
	}
	seen := map[int]float64{}
	for pi, p := range res.Built.Drawables[0].Parts {
		if res.MaterialNames[p.MaterialID] != "paint" {
			continue
		}
		m := p.Mesh
		for i := 0; i+2 < len(m.Indices); i += 3 {
			a, b, c := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			// The charts lie ten apart in U and are at most six wide about their middle, so the nearest is the corner's.
			first := int(math.Round(float64(m.UVs[a].X) / 10))
			for _, v := range []uint32{a, b, c} {
				if got := int(math.Round(float64(m.UVs[v].X) / 10)); got != first {
					t.Fatalf("part %d triangle %d takes UVs from the charts %d and %d", pi, i/3, first, got)
				}
			}
			ch := charts[first]
			n := ch.p[1].Sub(ch.p[0]).Cross(ch.p[2].Sub(ch.p[0]))
			centre := m.Positions[a].Add(m.Positions[b]).Add(m.Positions[c]).Scale(1.0 / 3)
			for k := range 3 {
				e := ch.p[(k+1)%3].Sub(ch.p[k])
				if e.Cross(centre.Sub(ch.p[k])).Dot(n) < -1e-4 {
					t.Fatalf("part %d triangle %d at %v is textured by the chart %d, which lies beside it", pi, i/3, centre, first)
				}
			}
			seen[first] += float64(m.Positions[b].Sub(m.Positions[a]).Cross(m.Positions[c].Sub(m.Positions[a])).Len()) / 2
		}
	}
	var area float64
	for i := range charts {
		area += seen[i]
	}
	// Six faces of 4 m2 less the two mouths of the hole.
	if len(seen) != 12 || math.Abs(area-(24-2*0.25)) > 1e-3 {
		t.Errorf("%d charts of %.4f m2 are left, want 12 of %.4f", len(seen), area, 24-2*0.25)
	}
}
