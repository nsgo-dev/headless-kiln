package renderlookdev

import (
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

const (
	// occlusionReach is how far, in units of the model's diagonal, a surface keeps the room's light from another.
	occlusionReach = 0.3
	// occlusionDepth is the share of its light a wholly enclosed surface loses: the room's, while the lamps keep casting shadows of their own.
	occlusionDepth = 0.72
	// occlusionFloor is how much of the room's light the floor keeps from a surface close above it, short of all because the paper reflects.
	occlusionFloor = 0.5
)

// occluded is what one pixel sees: how much of the room its surface lies open to, how far off it is and which way it faces. A pixel that shows no surface has no distance.
type occluded struct {
	open, dist float32
	n          math3d.Vec3
}

// Occlude darkens the surfaces dst (*image.RGBA or *image.RGBA64, premultiplied, without its background) shows where the model or the floor under it closes them off from the room: in creases, under overhangs and where parts meet. A rasterizer lights those places as if they lay open. Surfaces that glow keep their light. o is as for ApplyStudioFloor.
func (g *GroundShadow) Occlude(dst image.Image, cam *scene3d.Camera, o StudioFloorOptions) {
	px, ok := pixelsOf(dst)
	if !ok || g == nil || cam == nil {
		return
	}
	invVP, ok := cam.ViewProj().Inverse()
	if !ok {
		return
	}
	region := o.Region
	if region.Empty() {
		region = image.Rect(0, 0, o.FullW, o.FullH)
	}
	w, h := px.w, px.h
	seen := make([]occluded, w*h)
	rays := occlusionRays()
	spreadRows(h, func(y int) {
		fy := 1 - (float32(region.Min.Y+y)+0.5)/float32(o.FullH)*2
		for x := range w {
			if px.alpha(x, y) == 0 {
				continue
			}
			orig, dir, ok := unprojectPixelRay(invVP, (float32(region.Min.X+x)+0.5)/float32(o.FullW)*2-1, fy)
			if !ok {
				continue
			}
			seen[y*w+x] = g.look(orig.Sub(g.origin).Scale(g.scale), dir, &rays[(x%groundTile)+groundTile*(y%groundTile)])
		}
	})
	// Average each surface over the pixels that share out its rays, but not across its edges.
	at := func(i, n int) int { return min(max(i, 0), n-1) }
	weights := [5]float32{1, 2, 2, 2, 1}
	spreadRows(h, func(y int) {
		for x := range w {
			if px.alpha(x, y) == 0 {
				continue
			}
			s := &seen[y*w+x]
			var sum, total float32
			for j := range 5 {
				for i := range 5 {
					q := &seen[at(y+j-2, h)*w+at(x+i-2, w)]
					if q.dist == 0 || s.dist != 0 && (q.n.Dot(s.n) < 0.8 || max(q.dist-s.dist, s.dist-q.dist) > 0.02*s.dist) {
						continue
					}
					k := weights[i] * weights[j]
					sum += q.open * k
					total += k
				}
			}
			if total > 0 {
				px.scale(x, y, float64(1-occlusionDepth*(1-sum/total)))
			}
		}
	})
}

// look follows a camera ray to the first solid surface and measures how open that is to the room along rays, which are spread around +Y.
func (g *GroundShadow) look(orig, dir math3d.Vec3, rays *[groundTile * groundTile]math3d.Vec3) occluded {
	t, id := g.bvh.first(orig, dir)
	if id < 0 {
		return occluded{}
	}
	tri := &g.bvh.tris[id]
	p := orig.Add(dir.Scale(t))
	toCamera := func(n math3d.Vec3) math3d.Vec3 {
		if dot(n, dir) > 0 {
			return n.Scale(-1)
		}
		return n
	}
	face := toCamera(norm(tri.e1.Cross(tri.e2)))
	n := face
	if tri.smooth {
		u, v := tri.barycentric(p)
		a, b, c, w := &tri.n[0], &tri.n[1], &tri.n[2], 1-u-v
		s := math3d.Vec3{X: products(a.X, w, b.X, u, c.X, v), Y: products(a.Y, w, b.Y, u, c.Y, v), Z: products(a.Z, w, b.Z, u, c.Z, v)}
		if dot(s, s) > 1e-6 {
			n = norm(s)
			switch along := products(n.X, face.X, n.Y, face.Y, n.Z, face.Z); {
			case along > 0.5:
			case along < -0.5:
				n = n.Scale(-1)
			default:
				// Bending skin folds slivers of itself across its surface. They are shaded as the surface around them, and lie in the same light.
				n = toCamera(n)
				face = n
			}
		}
	}
	out := occluded{open: 1, dist: t, n: n}
	if tri.glow {
		return out
	}
	out.open = g.open(p, n, face, rays)
	return out
}

// norm is v.Norm by products.
func norm(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(dot(v, v))))
	if l == 0 {
		return math3d.Vec3{}
	}
	return v.Scale(1 / l)
}

// open is how open to the room the surface at p is that faces n and lies in a triangle facing face.
func (g *GroundShadow) open(p, n, face math3d.Vec3, rays *[groundTile * groundTile]math3d.Vec3) float32 {
	side := math3d.Vec3{X: 1}
	if max(n.X, -n.X) > 0.7 {
		side = math3d.Vec3{Z: 1}
	}
	tu := norm(side.Cross(n))
	tv := n.Cross(tu)
	fan := rayFan{from: p.Add(n.Scale(2e-3))}
	from := fan.from
	var costs [groundTile * groundTile]float32
	for i := range rays {
		r := rays[i]
		d := math3d.Vec3{X: products(n.X, r.Y, tu.X, r.X, tv.X, r.Z), Y: products(n.Y, r.Y, tu.Y, r.X, tv.Y, r.Z), Z: products(n.Z, r.Y, tu.Z, r.X, tv.Z, r.Z)}
		if products(d.X, face.X, d.Y, face.Y, d.Z, face.Z) < 0.02 {
			// A coarse mesh with smooth normals sends some rays through its own faces.
			continue
		}
		reach, cost := float32(occlusionReach), float32(1)
		if d.Y < 0 && from.Y > 0 {
			if down := -from.Y / d.Y; down < reach {
				reach, cost = down, occlusionFloor
			}
		}
		costs[fan.n] = cost
		fan.add(d, reach)
	}
	g.bvh.nearest(&fan)
	var lost, count float32
	for i := range fan.n {
		cost := costs[i]
		if fan.hit[i] >= 0 {
			cost = 1
		}
		count++
		lost += cost * (1 - fan.limit[i]/occlusionReach)
	}
	if count > 0 {
		return 1 - lost/count
	}
	return 1
}

// occlusionRays returns, for each pixel of a tile, its share of the directions above a level surface, spread by the cosine it receives light with.
func occlusionRays() *[groundTile * groundTile][groundTile * groundTile]math3d.Vec3 {
	_, room := groundRays(math3d.Vec3{Y: 1})
	return room
}

// solid is whether t, which has holes, has none at p, a point on it: a card of leaves or of hair is there where a leaf or a strand is, and nowhere else.
func (t *scTri) solid(p math3d.Vec3) bool {
	u, v := t.barycentric(p)
	return t.cut.at(1-u-v, u) >= t.cut.cutoff
}

// barycentric returns the weights of the second and third corner of t at p, a point on it.
func (t *scTri) barycentric(p math3d.Vec3) (u, v float32) {
	q := p.Sub(t.v0)
	a, b, c := t.e1.Dot(t.e1), t.e1.Dot(t.e2), t.e2.Dot(t.e2)
	d, e := q.Dot(t.e1), q.Dot(t.e2)
	den := a*c - b*b
	if den == 0 {
		return 0, 0
	}
	return min(max((c*d-b*e)/den, 0), 1), min(max((a*e-b*d)/den, 0), 1)
}

// pixels gives 8 and 16 bit premultiplied images one face.
type pixels struct {
	im8  *image.RGBA
	im16 *image.RGBA64
	w, h int
}

func pixelsOf(img image.Image) (pixels, bool) {
	p := pixels{}
	p.im8, _ = img.(*image.RGBA)
	p.im16, _ = img.(*image.RGBA64)
	if p.im8 == nil && p.im16 == nil {
		return p, false
	}
	p.w, p.h = img.Bounds().Dx(), img.Bounds().Dy()
	return p, true
}

func (p *pixels) alpha(x, y int) uint8 {
	if p.im8 != nil {
		return p.im8.Pix[y*p.im8.Stride+4*x+3]
	}
	return p.im16.Pix[y*p.im16.Stride+8*x+6]
}

// scale multiplies the light of a pixel by f.
func (p *pixels) scale(x, y int, f float64) {
	if p.im8 != nil {
		c := p.im8.Pix[y*p.im8.Stride+4*x:][:4]
		a := float64(c[3])
		for k := range 3 {
			c[k] = ClampByte(linearToSRGB(srgbToLinear(float64(c[k])/a)*f) * a)
		}
		return
	}
	c := p.im16.Pix[y*p.im16.Stride+8*x:][:8]
	a := float64(uint16(c[6])<<8 | uint16(c[7]))
	for k := range 3 {
		v := clampUint16(linearToSRGB(srgbToLinear(float64(uint16(c[2*k])<<8|uint16(c[2*k+1]))/a)*f) * a)
		c[2*k], c[2*k+1] = uint8(v>>8), uint8(v)
	}
}
