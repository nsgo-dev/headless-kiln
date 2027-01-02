package cadwarp

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// Slabs are the corners of meshes in up to n slices across their longest side, each with those its cuts make and lapping the next a little, for a hull round each to follow a bend.
func Slabs(meshes []*cadcore.PolyMesh, n int) []*cadcore.PolyMesh {
	box := cadcore.EmptyBBox()
	for _, m := range meshes {
		box.ExpandBox(m.Bounds())
	}
	size, a := box.Size(), 1
	for k := range 3 {
		if size.Axis(k) > size.Axis(a) {
			a = k
		}
	}
	var out []*cadcore.PolyMesh
	step := size.Axis(a) / float64(n)
	for i := range n {
		lo := box.Min.Axis(a) + step*(float64(i)-.02)
		hi := lo + 1.04*step
		slab := cadcore.NewPolyMesh()
		flat := cadcore.EmptyBBox()
		add := func(p cadcore.Vec3) {
			slab.Verts = append(slab.Verts, p)
			flat.Expand(p)
		}
		for _, m := range meshes {
			for _, v := range m.Verts {
				if h := v.Axis(a); h >= lo && h <= hi {
					add(v)
				}
			}
			for _, f := range m.Faces {
				for k, v := range f.Verts {
					// Every edge belongs to two faces and is cut once.
					w := f.Verts[(k+1)%len(f.Verts)]
					if v > w {
						continue
					}
					p, q := m.Verts[v], m.Verts[w]
					for _, h := range [2]float64{lo, hi} {
						if x, y := p.Axis(a)-h, q.Axis(a)-h; x*y < 0 {
							add(p.Lerp(q, x/(x-y)))
						}
					}
				}
			}
		}
		if s := flat.Size(); len(slab.Verts) > 3 && math.Min(s.X, math.Min(s.Y, s.Z)) > 1e-6*step {
			out = append(out, slab)
		}
	}
	return out
}
