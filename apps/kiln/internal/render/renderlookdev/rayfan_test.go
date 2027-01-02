package renderlookdev

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// lightAlong is the share of light along d that reaches o.
func lightAlong(b *scBVH, o, d math3d.Vec3) float32 {
	f := rayFan{from: o}
	f.add(d, math.MaxFloat32)
	b.through(&f)
	return f.light[0]
}

// A fan finds to the last bit what its rays find when each is followed by itself, through boxes and triangles tested one at a time.
func TestRayFanFindsWhatItsRaysFind(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 1))
	point := func(size float32) math3d.Vec3 {
		return math3d.Vec3{X: (r.Float32() - .5) * size, Y: (r.Float32() - .5) * size, Z: (r.Float32() - .5) * size}
	}
	var tris []scTri
	for i := range 1500 {
		p := point(1)
		q, s := p.Add(point(.15)), p.Add(point(.15))
		if i%3 == 0 {
			// Triangles that lie in a level plane and share it with others.
			p.Y = float32(i%7) / 7
			q.Y, s.Y = p.Y, p.Y
		}
		tri := scTri{v0: p, e1: q.Sub(p), e2: s.Sub(p)}
		tri.min = math3d.Vec3{X: min(p.X, q.X, s.X), Y: min(p.Y, q.Y, s.Y), Z: min(p.Z, q.Z, s.Z)}
		tri.max = math3d.Vec3{X: max(p.X, q.X, s.X), Y: max(p.Y, q.Y, s.Y), Z: max(p.Z, q.Z, s.Z)}
		tri.cx, tri.cy, tri.cz = (tri.min.X+tri.max.X)/2, (tri.min.Y+tri.max.Y)/2, (tri.min.Z+tri.max.Z)/2
		if i%4 == 0 {
			tri.pass = r.Float32()
		}
		tris = append(tris, tri)
	}
	b := buildSCBVH(tris)
	hits, blocked := 0, 0
	for i := range 4000 {
		from := point(1.2)
		if i%5 == 0 {
			from.Y = float32(i%7) / 7
		}
		near, far := rayFan{from: from}, rayFan{from: from}
		for k := range 1 + i%16 {
			d := point(1).Norm()
			switch {
			case k == 3:
				d = math3d.Vec3{Y: 1}
			case k == 5:
				d.Y = 0
			}
			limit := float32(math.MaxFloat32)
			if k%2 == 1 {
				limit = .3
			}
			near.add(d, limit)
			far.add(d, math.MaxFloat32)
		}
		b.nearest(&near)
		b.through(&far)
		for k := range near.n {
			limit := float32(math.MaxFloat32)
			if k%2 == 1 {
				limit = .3
			}
			at, id := nearestAlone(b, from, near.dir[k], limit)
			if math.Float32bits(at) != math.Float32bits(near.limit[k]) || id != near.hit[k] {
				t.Fatalf("fan %d ray %d met %d at %v, alone %d at %v", i, k, near.hit[k], near.limit[k], id, at)
			}
			light := throughAlone(b, from, far.dir[k])
			if math.Float32bits(light) != math.Float32bits(far.light[k]) {
				t.Fatalf("fan %d ray %d keeps %v of its light, alone %v", i, k, far.light[k], light)
			}
			if id >= 0 {
				hits++
			}
			if light == 0 {
				blocked++
			}
		}
	}
	if hits < 5000 || blocked < 5000 {
		t.Errorf("only %d rays met a triangle and %d lost all light", hits, blocked)
	}
}

// The tree over many triangles, which several goroutines build, lists its nodes and triangles in the order a walk down it meets them, as the one a single goroutine builds does, and holds every triangle once.
func TestSCBVHIsBuiltInOrder(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 9))
	keys := make([]scKey, 5*scSplit)
	for i := range keys {
		p := math3d.Vec3{X: r.Float32(), Y: r.Float32() * r.Float32(), Z: float32(i%11) / 11}
		keys[i] = scKey{min: p, max: p.Add(math3d.Vec3{X: .01, Y: .01, Z: .01}), mid: p, id: int32(i)}
	}
	nodes := growSCNodes(nil, keys, 0)
	seen := make([]bool, len(keys))
	node, tri := int32(0), int32(0)
	var walk func(n int32, lo, hi math3d.Vec3)
	walk = func(n int32, lo, hi math3d.Vec3) {
		nd := nodes[n]
		if n != node {
			t.Fatalf("node %d is met as number %d", n, node)
		}
		node++
		if nd.min.X < lo.X || nd.min.Y < lo.Y || nd.min.Z < lo.Z || nd.max.X > hi.X || nd.max.Y > hi.Y || nd.max.Z > hi.Z {
			t.Fatalf("node %d reaches out of the one above it", n)
		}
		if nd.count == 0 {
			walk(nd.left, nd.min, nd.max)
			walk(nd.right, nd.min, nd.max)
			return
		}
		if nd.start != tri {
			t.Fatalf("the leaf at node %d starts at triangle %d, want %d", n, nd.start, tri)
		}
		tri += nd.count
		for _, k := range keys[nd.start:tri] {
			if k.min.X < nd.min.X || k.min.Y < nd.min.Y || k.min.Z < nd.min.Z || k.max.X > nd.max.X || k.max.Y > nd.max.Y || k.max.Z > nd.max.Z {
				t.Fatalf("triangle %d reaches out of its leaf", k.id)
			}
			seen[k.id] = true
		}
	}
	walk(0, nodes[0].min, nodes[0].max)
	if int(node) != len(nodes) || int(tri) != len(keys) || slices.Contains(seen, false) {
		t.Errorf("the tree reaches %d of %d nodes and %d of %d triangles", node, len(nodes), tri, len(keys))
	}
}

// nearestAlone is scBVH.nearest for one ray.
func nearestAlone(b *scBVH, orig, dir math3d.Vec3, limit float32) (float32, int32) {
	inv := safeInvDir(dir)
	best := int32(-1)
	stack := []int32{0}
	for len(stack) > 0 {
		n := &b.nodes[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if !rayHitsAABB(orig, inv, n.min, n.max, limit) {
			continue
		}
		for i := n.start; i < n.start+n.count; i++ {
			if b.tris[i].pass > 0.5 {
				continue
			}
			if t := rayTriDistance(orig, dir, &b.tris[i]); t > 0 && t < limit {
				limit, best = t, i
			}
		}
		if n.count == 0 {
			stack = append(stack, n.left, n.right)
		}
	}
	return limit, best
}

// throughAlone is scBVH.through for one ray.
func throughAlone(b *scBVH, orig, dir math3d.Vec3) float32 {
	inv := safeInvDir(dir)
	light := float32(1)
	stack := []int32{0}
	for len(stack) > 0 {
		n := &b.nodes[stack[len(stack)-1]]
		stack = stack[:len(stack)-1]
		if !rayHitsAABB(orig, inv, n.min, n.max, math.MaxFloat32) {
			continue
		}
		for i := n.start; i < n.start+n.count; i++ {
			if t := &b.tris[i]; rayTriDistance(orig, dir, t) > 0 {
				if light *= t.pass; light < 0.01 {
					return 0
				}
			}
		}
		if n.count == 0 {
			stack = append(stack, n.left, n.right)
		}
	}
	return light
}

// rayTriDistance is the t > 0 at which the ray orig + t*dir meets tri, or 0 where it does not.
func rayTriDistance(orig, dir math3d.Vec3, tri *scTri) float32 {
	pvec := dir.Cross(tri.e2)
	det := dot(tri.e1, pvec)
	if math.Abs(float64(det)) < 1e-14 {
		return 0
	}
	invDet := 1 / det
	tvec := orig.Sub(tri.v0)
	u := dot(tvec, pvec) * invDet
	if u < 0 || u > 1 {
		return 0
	}
	qvec := tvec.Cross(tri.e1)
	v := float32(dot(dir, qvec) * invDet)
	if v < 0 || u+v > 1 {
		return 0
	}
	return max(dot(tri.e2, qvec)*invDet, 0)
}
