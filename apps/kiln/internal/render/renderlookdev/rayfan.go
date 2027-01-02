package renderlookdev

import (
	"math"
	"math/bits"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// rayFan is rays that leave one point together. Each meets the boxes and triangles of a scBVH in the order it would meet them alone, so a fan finds what its rays find one by one, but a box or triangle is fetched, and set against the point, once for all of them.
type rayFan struct {
	from math3d.Vec3
	n    int
	dir  [groundTile * groundTile]math3d.Vec3
	inv  [groundTile * groundTile]math3d.Vec3
	// limit is how far each ray still looks: what nearest finds lies nearer.
	limit [groundTile * groundTile]float32
	// hit is the index in tris of what nearest found at limit, -1 for nothing.
	hit [groundTile * groundTile]int32
	// light is the share of its light through leaves each ray.
	light [groundTile * groundTile]float32
	// flat marks the rays that run parallel to an axis.
	flat uint16
}

// add sends another ray along dir, which looks no farther than limit.
func (f *rayFan) add(dir math3d.Vec3, limit float32) {
	i := f.n
	f.n++
	inv := safeInvDir(dir)
	f.dir[i], f.inv[i], f.limit[i], f.hit[i], f.light[i] = dir, inv, limit, -1, 1
	if math.IsInf(float64(inv.X), 0) || math.IsInf(float64(inv.Y), 0) || math.IsInf(float64(inv.Z), 0) {
		f.flat |= 1 << i
	}
}

// enter returns which of the rays live meet the box of nd for some t in [0, limit), as rayHitsAABB has it.
func (f *rayFan) enter(nd *scBVHNode, live uint16) uint16 {
	var in uint16
	lo, hi := nd.min.Sub(f.from), nd.max.Sub(f.from)
	for m := live &^ f.flat; m != 0; m &= m - 1 {
		i := bits.TrailingZeros16(m) & (len(f.inv) - 1)
		inv := &f.inv[i]
		x0, x1 := lo.X*inv.X, hi.X*inv.X
		y0, y1 := lo.Y*inv.Y, hi.Y*inv.Y
		z0, z1 := lo.Z*inv.Z, hi.Z*inv.Z
		near := max(min(x0, x1), min(y0, y1), min(z0, z1))
		far := min(max(x0, x1), max(y0, y1), max(z0, z1))
		if far >= max(0, near) && near < f.limit[i] {
			in |= 1 << i
		}
	}
	for m := live & f.flat; m != 0; m &= m - 1 {
		i := bits.TrailingZeros16(m) & (len(f.inv) - 1)
		if rayHitsAABB(f.from, f.inv[i], nd.min, nd.max, f.limit[i]) {
			in |= 1 << i
		}
	}
	return in
}

// follow calls leaf with each triangle whose box some rays meet, and those rays. leaf returns the rays that are done.
func (b *scBVH) follow(f *rayFan, leaf func(i int32, rays uint16) uint16) {
	var stack [64]struct {
		node int32
		rays uint16
	}
	live := uint16(1<<f.n - 1)
	stack[0].rays = live
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp].node]
		in := f.enter(n, stack[sp].rays&live)
		if in == 0 {
			continue
		}
		if n.count > 0 {
			for i := n.start; i < n.start+n.count && in != 0; i++ {
				done := leaf(i, in)
				in &^= done
				live &^= done
			}
			continue
		}
		if sp+2 <= len(stack) {
			stack[sp].node, stack[sp].rays = n.left, in
			stack[sp+1].node, stack[sp+1].rays = n.right, in
			sp += 2
		}
	}
}

// scFace is what a ray needs of a triangle, apart from what only the one it hits is asked for.
type scFace struct {
	v0, e1, e2 math3d.Vec3
	pass       float32
	// cut is whether it has holes, which the triangle itself tells.
	cut bool
}

// meet calls hit with each of the rays that meets t and the distance there, which is over 0.
func (f *rayFan) meet(t *scFace, rays uint16, hit func(i int, at float32)) {
	tvec := f.from.Sub(t.v0)
	qvec := tvec.Cross(t.e1)
	along := dot(t.e2, qvec)
	for m := rays; m != 0; m &= m - 1 {
		i := bits.TrailingZeros16(m) & (len(f.dir) - 1)
		dir := f.dir[i]
		pvec := dir.Cross(t.e2)
		det := dot(t.e1, pvec)
		if math.Abs(float64(det)) < 1e-14 {
			continue
		}
		invDet := 1 / det
		u := dot(tvec, pvec) * invDet
		if u < 0 || u > 1 {
			continue
		}
		v := float32(dot(dir, qvec) * invDet)
		if v < 0 || u+v > 1 {
			continue
		}
		if at := max(along*invDet, 0); at > 0 {
			hit(i, at)
		}
	}
}

// products adds up a*b, c*d and e*f. Where a processor adds a product without rounding it first, a*b is the one it rounds: left to itself the compiler picks one by the code around, and a pixel could change with that.
func products(a, b, c, d, e, f float32) float32 {
	return float32(a*b) + c*d + e*f
}

// dot is a.Dot(b) by products.
func dot(a, b math3d.Vec3) float32 { return products(a.Y, b.Y, a.X, b.X, a.Z, b.Z) }

// nearest finds the first solid surface within limit along each ray, which limit and hit then tell of.
func (b *scBVH) nearest(f *rayFan) {
	b.follow(f, func(i int32, rays uint16) uint16 {
		if t := &b.faces[i]; t.cut || !(t.pass > 0.5) {
			f.meet(t, rays, func(r int, at float32) {
				if at < f.limit[r] && (!t.cut || b.tris[i].solid(f.from.Add(f.dir[r].Scale(at)))) {
					f.limit[r], f.hit[r] = at, i
				}
			})
		}
		return 0
	})
}

// first returns how far along dir from orig the first solid surface lies, and its index in tris, -1 for none.
func (b *scBVH) first(orig, dir math3d.Vec3) (float32, int32) {
	f := rayFan{from: orig}
	f.add(dir, math.MaxFloat32)
	b.nearest(&f)
	return f.limit[0], f.hit[0]
}

// through finds the share of light that reaches where the rays start past everything each of them crosses, which light then holds.
func (b *scBVH) through(f *rayFan) {
	b.follow(f, func(i int32, rays uint16) uint16 {
		var dark uint16
		t := &b.faces[i]
		f.meet(t, rays, func(r int, _ float32) {
			if f.light[r] *= t.pass; f.light[r] < 0.01 {
				f.light[r] = 0
				dark |= 1 << r
			}
		})
		return dark
	})
}
