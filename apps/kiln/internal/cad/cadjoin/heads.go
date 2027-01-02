package cadjoin

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// stud is the look of the heads in a row along an edge, of which there are many.
const stud Kind = "stud"

// headMesh is one head of kind k and radius r on the origin, facing +Z and turned by turn, with a foot of depth sink under the surface. Salt makes a nail or a peg its own.
func headMesh(k Kind, r, sink, turn float64, salt int) *cadcore.PolyMesh {
	b := &builder{m: cadcore.NewPolyMesh()}
	switch k {
	case Nail:
		// A forged head: a low cone of a few uneven facets.
		const n = 6
		foot, rim := make([]int, n), make([]int, n)
		for i := range n {
			a, s := turn+2*math.Pi*float64(i)/n, r*(1-.12*unit("nail", salt, i))
			foot[i], rim[i] = b.at(s*math.Cos(a), s*math.Sin(a), -sink), b.at(s*math.Cos(a), s*math.Sin(a), .14*r)
		}
		b.wall(foot, rim, false)
		tip := b.at(.12*r*(unit("tip", salt, 0)-.5), .12*r*(unit("tip", salt, 1)-.5), .45*r)
		for i := range n {
			b.face(false, rim[i], rim[(i+1)%n], tip)
		}
		b.lid(foot, true)
	case Rivet:
		const n = 10
		foot, low, high := b.ring(n, r, -sink, turn), b.ring(n, .84*r, .42*r, turn), b.ring(n, .4*r, .66*r, turn)
		b.wall(foot, low, true)
		b.wall(low, high, true)
		b.m.AddFace(high, "top", true)
		b.lid(foot, true)
	case stud:
		const n = 8
		foot, low := b.ring(n, r, -sink, turn), b.ring(n, .82*r, .45*r, turn)
		b.wall(foot, low, true)
		tip := b.at(0, 0, .75*r)
		for i := range n {
			b.face(true, low[i], low[(i+1)%n], tip)
		}
		b.lid(foot, true)
	case Peg:
		// A plug that stands out by a hair, whose broken edge shows the joint round it.
		const n = 10
		foot, rim, top := make([]int, n), make([]int, n), make([]int, n)
		for i := range n {
			a, s := turn+2*math.Pi*float64(i)/n, r*(1-.03*unit("peg", salt, i))
			c, d := math.Cos(a), math.Sin(a)
			foot[i], rim[i], top[i] = b.at(s*c, s*d, -sink), b.at(s*c, s*d, .12*r), b.at(.92*s*c, .92*s*d, .2*r)
		}
		b.wall(foot, rim, false)
		b.wall(rim, top, false)
		b.lid(top, false)
		b.lid(foot, true)
	case Bolt:
		const n = 12
		foot, rim := b.ring(n, r, -sink, turn), b.ring(n, r, .14*r, turn)
		hex, neck := b.ring(6, .6*r, .14*r, turn), b.ring(6, .6*r, .5*r, turn)
		top := b.ring(6, .5*r, .6*r, turn)
		b.wall(foot, rim, true)
		for i := range 6 {
			k := (i + 1) % 6
			b.face(false, rim[2*i], rim[2*i+1], hex[i])
			b.face(false, rim[2*i+1], rim[(2*i+2)%n], hex[k])
			b.face(false, rim[2*i+1], hex[k], hex[i])
		}
		b.wall(hex, neck, false)
		b.wall(neck, top, false)
		b.lid(top, false)
		b.lid(foot, true)
	default:
		b.slotted(r, sink, turn)
	}
	return b.m
}

type builder struct{ m *cadcore.PolyMesh }

func (b *builder) at(x, y, z float64) int { return b.m.AddVert(cadcore.Vec3{X: x, Y: y, Z: z}) }

func (b *builder) face(smooth bool, v ...int) { b.m.AddFace(v, "", smooth) }

func (b *builder) ring(n int, r, z, turn float64) []int {
	out := make([]int, n)
	for i := range n {
		s, c := math.Sincos(turn + 2*math.Pi*float64(i)/float64(n))
		out[i] = b.at(r*c, r*s, z)
	}
	return out
}

func (b *builder) wall(low, high []int, smooth bool) {
	for i := range low {
		k := (i + 1) % len(low)
		b.face(smooth, low[i], low[k], high[k], high[i])
	}
}

func (b *builder) lid(ring []int, down bool) {
	v := make([]int, len(ring))
	for i := range ring {
		v[i] = ring[i]
		if down {
			v[i] = ring[len(ring)-1-i]
		}
	}
	b.face(false, v...)
}

// slotted is the head of a screw, a low disc with a slot across it.
func (b *builder) slotted(r, sink, turn float64) {
	const half, side = .13, 5 // the slot's half width and the steps round each half of the disc
	top, floor := .34*r, .1*r
	s, c := math.Sincos(turn)
	put := func(x, y, z float64) int { return b.at(x*c-y*s, x*s+y*c, z) }
	edge := math.Asin(half)
	var foot, low, high [2][]int
	for h := range 2 {
		for i := range side + 1 {
			a := edge + (math.Pi-2*edge)*float64(i)/side + math.Pi*float64(h)
			x, y := r*math.Cos(a), r*math.Sin(a)
			foot[h] = append(foot[h], put(x, y, -sink))
			high[h] = append(high[h], put(.94*x, .94*y, top))
			if i == 0 || i == side {
				low[h] = append(low[h], put(.97*x, .97*y, floor))
			}
		}
		for i := range side {
			switch i {
			case 0:
				b.face(true, foot[h][0], foot[h][1], high[h][1], high[h][0], low[h][0])
			case side - 1:
				b.face(true, foot[h][i], foot[h][side], low[h][1], high[h][side], high[h][i])
			default:
				b.face(true, foot[h][i], foot[h][i+1], high[h][i+1], high[h][i])
			}
		}
		b.face(false, high[h]...)
		b.face(false, high[h][side], low[h][1], low[h][0], high[h][0])
	}
	for h := range 2 {
		o := 1 - h
		b.face(false, foot[h][side], foot[o][0], low[o][0], low[h][1])
	}
	b.face(false, low[0][0], low[0][1], low[1][0], low[1][1])
	b.lid(append(append([]int{}, foot[0]...), foot[1]...), true)
}

// stand moves m, made on the origin facing +Z, to p facing n.
func stand(m *cadcore.PolyMesh, p, n cadcore.Vec3) *cadcore.PolyMesh {
	u, v := across(n)
	for i, q := range m.Verts {
		m.Verts[i] = p.Add(u.Scale(q.X)).Add(v.Scale(q.Y)).Add(n.Scale(q.Z))
	}
	return m
}

// across gives two directions across n, which make a right-handed frame with it, the first as level as it gets.
func across(n cadcore.Vec3) (u, v cadcore.Vec3) {
	u = cadcore.Vec3{Y: 1}.Cross(n)
	if math.Abs(n.Y) > .9 {
		u = cadcore.Vec3{X: 1}.Sub(n.Scale(n.X))
	}
	u = u.Norm()
	return u, n.Cross(u)
}
