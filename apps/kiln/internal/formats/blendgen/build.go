package blendgen

import (
	"math"
	"math/rand/v2"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Build modifier flags.
const (
	buildRandom  = 1
	buildReverse = 2
)

// Build is Blender's Build modifier at the scene's frame: of the mesh's faces, in their order, it keeps as many as the fraction of its length the frame is past its start, rounded down (counted back from all of them when reversed), with the edges between their vertices; while that is none, it keeps as many of the edges, and a mesh without faces or edges as many of its vertices. The vertices kept are numbered in the order the kept faces or edges first use them.
//
// Randomize picks the elements in an order kiln draws from the seed rather than Blender's, so a randomized build keeps as many elements as Blender's but not the same ones.
func Build(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	length := max(v.Float("length"), 1)
	fac := min(max((frame(md)-v.Float("start"))/length, 0), 1)
	if flag&buildReverse != 0 {
		fac = 1 - fac
	}
	order := func(n int) []int {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		if flag&buildRandom != 0 {
			r := rand.New(rand.NewPCG(uint64(v.Int("seed")), 0x6275696c64))
			r.Shuffle(n, func(i, j int) { out[i], out[j] = out[j], out[i] })
		}
		return out
	}
	count := func(n int) int { return int(math.Floor(fac * float64(n))) }

	d := blend.Derived{}
	index := make([]int32, len(m.Positions))
	for i := range index {
		index[i] = -1
	}
	use := func(src int32) int32 {
		if index[src] < 0 {
			index[src] = int32(len(d.Verts))
			d.Verts = append(d.Verts, src)
		}
		return index[src]
	}
	edges := m.Edges
	if nf := m.Faces(); nf > 0 && count(nf) > 0 {
		faces := order(nf)[:count(nf)]
		d.FaceOffsets = []int32{0}
		for _, f := range faces {
			a, b := m.Face(f)
			for c := a; c < b; c++ {
				d.CornerVerts = append(d.CornerVerts, use(m.CornerVerts[c]))
				d.CornerSource = append(d.CornerSource, int32(c))
			}
			d.FaceOffsets = append(d.FaceOffsets, int32(len(d.CornerVerts)))
			d.FaceSource = append(d.FaceSource, int32(f))
		}
		if edges != nil {
			d.Edges = [][2]int32{}
			for e, ev := range edges {
				if index[ev[0]] >= 0 && index[ev[1]] >= 0 {
					d.Edges = append(d.Edges, [2]int32{index[ev[0]], index[ev[1]]})
					d.EdgeSource = append(d.EdgeSource, int32(e))
				}
			}
		}
		return m.Derive(d), nil
	}
	if ne := len(edges); ne > 0 {
		d.Edges = [][2]int32{}
		for _, e := range order(ne)[:count(ne)] {
			a := use(edges[e][0])
			d.Edges = append(d.Edges, [2]int32{a, use(edges[e][1])})
			d.EdgeSource = append(d.EdgeSource, int32(e))
		}
		return m.Derive(d), nil
	}
	if m.Faces() > 0 {
		// Faces but no stored edges: no face is built yet.
		return m.Derive(d), nil
	}
	for _, i := range order(len(m.Positions))[:count(len(m.Positions))] {
		use(int32(i))
	}
	return m.Derive(d), nil
}
