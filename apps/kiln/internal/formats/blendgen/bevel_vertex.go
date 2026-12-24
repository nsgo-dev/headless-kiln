package blendgen

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// bevelVertices is Blender 5.2's Bevel modifier affecting vertices, as observed through its Python API: each chosen vertex is cut off through a new vertex on each of its edges, by one face in one segment and otherwise by a profile in each of its faces, from one new vertex to the next with its corner at the vertex, and the patch bevel_vmesh.go's fallback rule fills between them (for a power of two segments), all vertices or those of a bevel weight or of a vertex group weighing at least half, each as wide as its weight times the width. Offset and Absolute put each new vertex at the width along its edge and Percent at that share of the edge's length; Width and Depth measure from the direction u of the sum of the vertex's unit edges, Depth putting the new vertex at the width over the cosine of its edge's angle to u and Width at the width over twice its sine.
func bevelVertices(o *blend.Object, m *blend.Mesh, md blend.Modifier, opts BevelOptions) (*Bevelled, error) {
	v := md.Value
	switch {
	case opts.MarkSeam || opts.MarkSharp || opts.HardenNormals:
		return nil, errors.New("bevel: Mark Seam, Mark Sharp and Harden Normals on a vertex bevel are not evaluated")
	}
	amount := make([]float64, len(m.Positions))
	switch lim := v.Int("lim_flags"); lim {
	case 0:
		for i := range amount {
			amount[i] = 1
		}
	case bevelLimitWeight:
		for i := range amount {
			if i < len(m.VertexBevelWeight) {
				amount[i] = float64(m.VertexBevelWeight[i])
			}
		}
	case bevelLimitGroup:
		// Unlike an edge's, a vertex's group weight also scales its width.
		ws := groupWeights(o, m, v.String("defgrp_name"), v.Int("flags")&bevelInvertGroup != 0)
		for i := range amount {
			switch {
			case ws == nil:
				amount[i] = 1
			case ws[i] >= 0.5:
				amount[i] = ws[i]
			}
		}
	default:
		return nil, fmt.Errorf("bevel: the limit method %d on a vertex bevel is not evaluated", lim)
	}
	others := make([][]int32, len(m.Positions))
	for _, e := range meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges) {
		others[e[0]], others[e[1]] = append(others[e[0]], e[1]), append(others[e[1]], e[0])
	}
	kind := v.Int("val_flags")
	opts.Edges, opts.Widths, opts.Sides = nil, nil, nil
	opts.VertexSlides = map[[2]int32]float64{}
	for x, a := range amount {
		if a <= 0 || len(others[x]) == 0 {
			continue
		}
		w := opts.Width * a
		p := f64(m.Positions[x])
		var u vec3
		for _, y := range others[x] {
			u = add3(u, norm3(sub3(f64(m.Positions[y]), p)))
		}
		if len3(u) < 1e-9 {
			return nil, fmt.Errorf("bevel: the edges of vertex %d cancel out, which is not evaluated", x)
		}
		u = norm3(u)
		for _, y := range others[x] {
			e := sub3(f64(m.Positions[y]), p)
			l := len3(e)
			cos := dot3(u, e) / l
			d := w
			switch kind {
			case bevelPercent:
				d = w / 100 * l
			case bevelWidth:
				d = w / (2 * math.Sqrt(max(0, 1-cos*cos)))
			case bevelDepth:
				d = w / cos
			}
			if d <= 0 || math.IsInf(d, 0) || math.IsNaN(d) {
				return nil, fmt.Errorf("bevel: the width of vertex %d along its edge to %d is not positive", x, y)
			}
			opts.VertexSlides[[2]int32{int32(x), y}] = d
		}
	}
	return BevelMesh(m, opts)
}

// vertexSlides makes the new vertices of a bevelled vertex v along both edges of each of its corners cs.
func (b *beveller) vertexSlides(v int32, cs []int32) error {
	for _, c := range cs {
		for _, to := range [2]int32{b.vert(b.prev[c]), b.vert(b.next[c])} {
			d, ok := b.opts.VertexSlides[[2]int32{v, to}]
			if !ok {
				return fmt.Errorf("bevel: vertex %d has no width along its edge to %d", v, to)
			}
			if _, err := b.slideTo(v, to, scale3(norm3(sub3(b.pos[to], b.pos[v])), d)); err != nil {
				return err
			}
		}
	}
	return nil
}

// vertexPatch closes the corner of a bevelled vertex v, whose corners are cs, with one face through its new vertices, wound against the faces about it. Its attributes come from the last face along the vertex's first edge, as do the corner values of its corners on that face's edges; each other corner takes those of the face that leaves the vertex by its edge, at its point, as Blender's do where the faces either side of the edge agree.
func (b *beveller) vertexPatch(v int32, cs []int32, emit func([]int32, int32, int, []vec3, []int32)) error {
	if b.vmesh[v] != nil {
		b.emitPatch(v, emit)
		return nil
	}
	order, err := b.around(v, cs)
	if err != nil {
		return err
	}
	src := b.firstFace(v)
	// Walking the corners about the vertex, each adds the new vertex on the edge its face leaves the vertex by.
	ring, from := make([]int32, len(order)), make([]int32, len(order))
	for i, c := range order {
		n := b.vert(b.next[c])
		ring[i], from[i] = b.slide[[2]int32{v, n}], b.face[c]
		for _, d := range b.corners[edgeKey(v, n)] {
			if b.face[d] == src {
				from[i] = src
			}
		}
	}
	emit(ring, src, BevelVertexFace, nil, from)
	return nil
}
