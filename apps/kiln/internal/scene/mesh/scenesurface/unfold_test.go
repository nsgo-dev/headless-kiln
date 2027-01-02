package scenesurface

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// rounded is a block a metre wide whose upright corners are rounded by a quarter of a metre, with rings of the given half width and height from its foot to its top.
func rounded(steps int, rings ...[2]float64) render3d.Mesh {
	const middle = 0.25
	var m render3d.Mesh
	for _, r := range rings {
		for i := range 4 * (steps + 1) {
			corner := i / (steps + 1)
			a := math.Pi / 2 * (float64(corner) + float64(i%(steps+1))/float64(steps))
			mid := math.Pi/4 + math.Pi/2*float64(corner)
			x := middle*math.Copysign(1, math.Cos(mid)) + (r[0]-middle)*math.Cos(a)
			z := middle*math.Copysign(1, math.Sin(mid)) + (r[0]-middle)*math.Sin(a)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(r[1]), Z: float32(z)})
		}
	}
	n := uint32(4 * (steps + 1))
	for j := range uint32(len(rings) - 1) {
		for i := range n {
			a, b := j*n+i, j*n+(i+1)%n
			m.Indices = append(m.Indices, a, a+n, b+n, a, b+n, b)
		}
	}
	top := uint32(len(rings)-1) * n
	for i := uint32(1); i+1 < n; i++ {
		m.Indices = append(m.Indices, 0, i, i+1, top, top+i+1, top+i)
	}
	return m
}

// TestBrushedRunsRoundCorner checks that the strokes of a brush go on from wall to wall round the rounded corners of a plate, level all the way, and break off once where the ring closes.
func TestBrushedRunsRoundCorner(t *testing.T) {
	const repeat = 0.4
	pos, l := lain(rounded(8, [2]float64{0.5, 0}, [2]float64{0.5, 0.1}), turned(math3d.Vec3{Y: 1}, 0.3), Brushed, "", repeat)
	checkGrain(t, "plate", pos, l, 0, vec{0, 1, 0}, repeat)
	at := map[vec][][2]float64{}
	for c, p := range pos {
		n := unit(cross(sub(pos[c/3*3+1], pos[c/3*3]), sub(pos[c/3*3+2], pos[c/3*3])))
		if math.Abs(n[1]) > 0.5 {
			continue
		}
		same := func(q [2]float64) bool { return math.Hypot(q[0]-l.uv[c][0], q[1]-l.uv[c][1]) < 1e-4 }
		if !slices.ContainsFunc(at[p], same) {
			at[p] = append(at[p], l.uv[c])
		}
	}
	breaks := 0
	for _, uvs := range at {
		breaks += len(uvs) - 1
	}
	if breaks != 2 {
		t.Errorf("%d corners of the wall lie at two places of the tile, want the 2 of one edge", breaks)
	}
}

// TestPlateSideIsNoBevel checks that the side of a plate and its rounded corners keep the colour of its faces though they are narrow beside the whole piece, and that the chamfers along them wear.
func TestPlateSideIsNoBevel(t *testing.T) {
	p := scenemodel.Part{Mesh: rounded(8, [2]float64{0.49, 0}, [2]float64{0.5, 0.01}, [2]float64{0.5, 0.11}, [2]float64{0.49, 0.12}, [2]float64{0.45, 0.12}, [2]float64{0.45, 1})}
	edge := splitEdges(&p, math3d.Mat4Identity())
	for i := 0; i < len(p.Mesh.Indices); i += 3 {
		v := p.Mesh.Indices[i : i+3]
		a, b, c := p.Mesh.Positions[v[0]], p.Mesh.Positions[v[1]], p.Mesh.Positions[v[2]]
		n := b.Sub(a).Cross(c.Sub(a)).Norm()
		up := math.Abs(float64(n.Y))
		for _, k := range v {
			if chamfer := up > 0.5 && up < 0.9; chamfer != (edge[k] > 0.5) || !chamfer && edge[k] > 0.05 {
				t.Fatalf("a face with the normal %.2f at the height %.2f wears by %.2f", n, a.Y, edge[k])
			}
		}
	}
}
