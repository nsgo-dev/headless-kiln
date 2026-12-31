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
	t, id := g.bvh.nearest(orig, dir, math.MaxFloat32)
	if id < 0 {
		return occluded{}
	}
	tri := &g.bvh.tris[id]
	p := orig.Add(dir.Scale(t))
	toCamera := func(n math3d.Vec3) math3d.Vec3 {
		if n.Dot(dir) > 0 {
			return n.Scale(-1)
		}
		return n
	}
	face := toCamera(tri.e1.Cross(tri.e2).Norm())
	n := face
	if tri.smooth {
		u, v := tri.barycentric(p)
		if s := tri.n[0].Scale(1 - u - v).Add(tri.n[1].Scale(u)).Add(tri.n[2].Scale(v)); s.LenSq() > 1e-6 {
			n = s.Norm()
			switch along := n.Dot(face); {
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
	side := math3d.Vec3{X: 1}
	if max(n.X, -n.X) > 0.7 {
		side = math3d.Vec3{Z: 1}
	}
	tu := side.Cross(n).Norm()
	tv := n.Cross(tu)
	from := p.Add(n.Scale(2e-3))
	var lost, count float32
	for i := range rays {
		r := rays[i]
		d := tu.Scale(r.X).Add(n.Scale(r.Y)).Add(tv.Scale(r.Z))
		if d.Dot(face) < 0.02 {
			// A coarse mesh with smooth normals sends some rays through its own faces.
			continue
		}
		count++
		reach, cost := float32(occlusionReach), float32(1)
		if d.Y < 0 && from.Y > 0 {
			if down := -from.Y / d.Y; down < reach {
				reach, cost = down, occlusionFloor
			}
		}
		if hit, id := g.bvh.nearest(from, d, reach); id >= 0 {
			reach, cost = hit, 1
		}
		lost += cost * (1 - reach/occlusionReach)
	}
	if count > 0 {
		out.open = 1 - lost/count
	}
	return out
}

// occlusionRays returns, for each pixel of a tile, its share of the directions above a level surface, spread by the cosine it receives light with.
func occlusionRays() *[groundTile * groundTile][groundTile * groundTile]math3d.Vec3 {
	_, room := groundRays(math3d.Vec3{Y: 1})
	return room
}

// nearest returns how far along dir from orig the first solid surface within limit lies, and its index in tris, -1 for none.
func (b *scBVH) nearest(orig, dir math3d.Vec3, limit float32) (float32, int32) {
	inv := safeInvDir(dir)
	best := int32(-1)
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		n := &b.nodes[stack[sp]]
		if !rayHitsAABB(orig, inv, n.min, n.max, limit) {
			continue
		}
		if n.count > 0 {
			for i := n.start; i < n.start+n.count; i++ {
				if b.tris[i].pass > 0.5 {
					continue
				}
				if t := rayTriDistance(orig, dir, &b.tris[i]); t > 0 && t < limit {
					limit, best = t, i
				}
			}
			continue
		}
		if sp+2 <= len(stack) {
			stack[sp], stack[sp+1] = n.left, n.right
			sp += 2
		}
	}
	return limit, best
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
