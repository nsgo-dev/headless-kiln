package holepaint

import (
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sample is a colour of a map beside the rim of a hole and where the cap has that point of the rim, in texels of the map.
type sample struct {
	x, y   float64
	weight float64
	c      [4]float64
}

// samples reads the map from beside edges, just inside the faces there. place gives the UVs of the cap at the corners of the hole.
func (a *atlas) samples(from *scenemodel.Texture, edges []Edge, place []math3d.Vec2) []sample {
	c := a.canvas[from]
	w, h := float64(c.read.Width), float64(c.read.Height)
	var out []sample
	for _, e := range edges {
		if !reads(e.Part, from) {
			continue
		}
		u, v, in := e.UVs[0], e.UVs[1], e.UVs[2]
		// A texel and a half into the face is clear of the filter's reach over its edge.
		mx, my := 0.5*float64(u.X+v.X), 0.5*float64(u.Y+v.Y)
		depth := math.Hypot((float64(in.X)-mx)*w, (float64(in.Y)-my)*h)
		t := min(1.5/max(depth, 1e-9), 1.0/3)
		p, q := place[e.I], place[e.J]
		span := math.Hypot(float64(q.X-p.X)*w, float64(q.Y-p.Y)*h)
		n := min(max(int(math.Ceil(span)), 1), 32)
		for i := range n {
			f := (float64(i) + 0.5) / float64(n)
			su := float64(u.X) + f*float64(v.X-u.X)
			sv := float64(u.Y) + f*float64(v.Y-u.Y)
			out = append(out, sample{
				x:      (float64(p.X) + f*float64(q.X-p.X)) * w,
				y:      (float64(p.Y) + f*float64(q.Y-p.Y)) * h,
				weight: max(span, 1e-3) / float64(n),
				c:      c.read.Sample(su+t*(float64(in.X)-su), sv+t*(float64(in.Y)-sv), false),
			})
		}
	}
	return out
}

func reads(part *scenemodel.Part, t *scenemodel.Texture) bool {
	return slices.ContainsFunc(sceneuvsets.Textures(&part.Material), func(m sceneuvsets.NamedTexture) bool { return *m.Field == t })
}

// blend is the colour at x, y of a surface that has the colours of s where they are: the nearer ones count for more.
func blend(s []sample, x, y float64) [4]float64 {
	var sum [4]float64
	total := 0.0
	for i := range s {
		d2 := (s[i].x-x)*(s[i].x-x) + (s[i].y-y)*(s[i].y-y) + 0.05
		w := s[i].weight / (d2 * math.Sqrt(d2))
		total += w
		for k := range 4 {
			sum[k] += w * s[i].c[k]
		}
	}
	for k := range 4 {
		sum[k] /= total
	}
	return sum
}

func mean(s []sample) [4]float64 {
	var sum [4]float64
	total := 0.0
	for i := range s {
		total += s[i].weight
		for k := range 4 {
			sum[k] += s[i].weight * s[i].c[k]
		}
	}
	for k := range 4 {
		sum[k] /= total
	}
	return sum
}

func (c *canvas) set(x, y int, v [4]float64) {
	if c.img == nil {
		c.img = &image.NRGBA{Pix: slices.Clone(c.read.Pixels), Stride: 4 * c.read.Width, Rect: image.Rect(0, 0, c.read.Width, c.read.Height)}
	}
	o := c.img.PixOffset(x, y)
	for k := range 4 {
		c.img.Pix[o+k] = uint8(math.Round(255 * min(max(v[k], 0), 1)))
	}
}

// eachMap calls fn with each texture of part once.
func (a *atlas) eachMap(part *scenemodel.Part, fn func(t *scenemodel.Texture, c *canvas)) {
	var done []*scenemodel.Texture
	for _, m := range sceneuvsets.Textures(&part.Material) {
		if t := *m.Field; !slices.Contains(done, t) {
			done = append(done, t)
			fn(t, a.canvas[t])
		}
	}
}

// background is the colour the unread texels of the map share, if most of those out of reach of any face do.
func (a *atlas) background(c *canvas) ([3]uint8, bool) {
	if c.looked {
		return c.back, c.hasBack
	}
	c.looked = true
	far := a.grow(a.used, 3*gap)
	count := map[[3]uint8]int{}
	all := 0
	for y := 0; y < a.h; y += 2 {
		for x := 0; x < a.w; x += 2 {
			if far[y*a.w+x] {
				continue
			}
			o := 4 * ((y*c.read.Height/a.h)*c.read.Width + x*c.read.Width/a.w)
			count[[3]uint8(c.read.Pixels[o:o+3])]++
			all++
		}
	}
	for v, n := range count {
		if 2*n > all && all >= 16 {
			c.back, c.hasBack = v, true
		}
	}
	return c.back, c.hasBack
}

// repaint fills the hole tris outline in the chart of part with the colours around it, in the maps that hold nothing but their background there. A map that still has the picture of the missing faces keeps it.
func (a *atlas) repaint(part *scenemodel.Part, edges []Edge, uvs []math3d.Vec2, tris [][3]int) {
	a.eachMap(part, func(t *scenemodel.Texture, c *canvas) {
		back, ok := a.background(c)
		if !ok {
			return
		}
		is := func(x, y int) bool {
			o := 4 * (y*c.read.Width + x)
			for k := range 3 {
				if d := int(c.read.Pixels[o+k]) - int(back[k]); d < -2 || d > 2 {
					return false
				}
			}
			return true
		}
		w, h := c.read.Width, c.read.Height
		inside := map[[2]int]bool{}
		empty := 0
		for _, tri := range tris {
			fillTriangle(w, h, [3]math3d.Vec2{uvs[tri[0]], uvs[tri[1]], uvs[tri[2]]}, 1, func(x, y int) {
				if !inside[[2]int{x, y}] {
					inside[[2]int{x, y}] = true
					if is(x, y) {
						empty++
					}
				}
			})
		}
		s := a.samples(t, edges, uvs)
		if len(s) == 0 || 10*empty < 2*len(inside) {
			return
		}
		m := mean(s)
		if math.Abs(m[0]*255-float64(back[0]))+math.Abs(m[1]*255-float64(back[1]))+math.Abs(m[2]*255-float64(back[2])) < 9 {
			return
		}
		for at := range inside {
			// The texels the faces around the hole read keep their picture.
			if gx, gy := at[0]*a.w/w, at[1]*a.h/h; a.used[gy*a.w+gx] && !is(at[0], at[1]) {
				continue
			}
			c.set(at[0], at[1], blend(s, float64(at[0])+0.5, float64(at[1])+0.5))
		}
	})
	for _, tri := range tris {
		a.fill([3]math3d.Vec2{uvs[tri[0]], uvs[tri[1]], uvs[tri[2]]}, 0.75, func(o int) { a.used[o], a.near[o] = true, true })
	}
}

// patch paints a blend of the colours around the hole into free texels and returns the UVs of its corners there and of its middle. at are the corners on the plane of the cap.
func (a *atlas) patch(part *scenemodel.Part, edges []Edge, at [][2]float64) ([]math3d.Vec2, bool) {
	lo, hi := at[0], at[0]
	for _, p := range at {
		for i := range 2 {
			lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
		}
	}
	size := [2]float64{hi[0] - lo[0], hi[1] - lo[1]}
	span := max(size[0], size[1])
	if !(span > 0) {
		return nil, false
	}
	// The patch keeps the scale of the texels around the hole, up to what its blend needs.
	var length, texels float64
	for _, e := range edges {
		length += math.Hypot(at[e.J][0]-at[e.I][0], at[e.J][1]-at[e.I][1])
		texels += math.Hypot(float64(e.UVs[1].X-e.UVs[0].X)*float64(a.w), float64(e.UVs[1].Y-e.UVs[0].Y)*float64(a.h))
	}
	side := float64(patchMin)
	if length > 0 {
		side = min(max(texels/length*span, patchMin), patchMax)
	}
	for ; ; side /= 2 {
		if side < patchMin {
			return nil, false
		}
		scale := side / span
		w, h := int(math.Ceil(size[0]*scale))+2*gap, int(math.Ceil(size[1]*scale))+2*gap
		corner, ok := a.place(w, h)
		if !ok {
			continue
		}
		uvs := make([]math3d.Vec2, len(at)+1)
		put := func(p [2]float64) math3d.Vec2 {
			return math3d.Vec2{
				X: float32((float64(corner.X+gap) + (p[0]-lo[0])*scale) / float64(a.w)),
				Y: float32((float64(corner.Y+gap) + (hi[1]-p[1])*scale) / float64(a.h)), // V points down in the image
			}
		}
		var middle [2]float64
		for i, p := range at {
			uvs[i] = put(p)
			middle[0] += p[0] / float64(len(at))
			middle[1] += p[1] / float64(len(at))
		}
		uvs[len(at)] = put(middle)
		a.eachMap(part, func(t *scenemodel.Texture, c *canvas) {
			s := a.samples(t, edges, uvs)
			if len(s) == 0 {
				return
			}
			fx, fy := float64(c.read.Width)/float64(a.w), float64(c.read.Height)/float64(a.h)
			for y := int(float64(corner.Y) * fy); y < min(int(math.Ceil(float64(corner.Y+h)*fy)), c.read.Height); y++ {
				for x := int(float64(corner.X) * fx); x < min(int(math.Ceil(float64(corner.X+w)*fx)), c.read.Width); x++ {
					c.set(x, y, blend(s, float64(x)+0.5, float64(y)+0.5))
				}
			}
		})
		return uvs, true
	}
}

// place finds w by h texels no face or patch comes near and takes them.
func (a *atlas) place(w, h int) (image.Point, bool) {
	if a.full {
		return image.Point{}, false
	}
	for range 2 {
		if a.shelf.X+w > a.sheet.Max.X {
			a.shelf = image.Pt(a.sheet.Min.X, a.shelf.Y+a.shelfH)
			a.shelfH = 0
		}
		if a.shelf.X+w <= a.sheet.Max.X && a.shelf.Y+h <= a.sheet.Max.Y {
			at := a.shelf
			a.shelf.X += w
			a.shelfH = max(a.shelfH, h)
			for y := at.Y; y < at.Y+h; y++ {
				for x := at.X; x < at.X+w; x++ {
					a.near[y*a.w+x], a.used[y*a.w+x] = true, true
				}
			}
			return at, true
		}
		a.sheet = a.largestFree()
		a.shelf, a.shelfH = a.sheet.Min, 0
		if a.sheet.Dx() < patchMin+2*gap {
			a.full = true
			return image.Point{}, false
		}
	}
	return image.Point{}, false
}

// largestFree is the largest square of texels no face or patch comes near.
func (a *atlas) largestFree() image.Rectangle {
	row, last := make([]int, a.w+1), make([]int, a.w+1)
	best, at := 0, image.Point{}
	for y := range a.h {
		for x := range a.w {
			row[x+1] = 0
			if !a.near[y*a.w+x] {
				row[x+1] = 1 + min(row[x], last[x], last[x+1])
				if row[x+1] > best {
					best, at = row[x+1], image.Pt(x+1, y+1)
				}
			}
		}
		row, last = last, row
	}
	return image.Rectangle{Min: at.Sub(image.Pt(best, best)), Max: at}
}

// follow lays a repeating texture on the cap as it lies on the faces around the hole: turned, scaled and placed to fit the edges of part that share a chart best.
func follow(part *scenemodel.Part, edges []Edge, at [][2]float64) []math3d.Vec2 {
	var own []Edge
	for _, e := range edges {
		if e.Part == part {
			own = append(own, e)
		}
	}
	// Edges follow each other around the hole, so a chart is a run of them.
	next := func(i int) bool {
		a, b := own[i], own[(i+1)%len(own)]
		return a.J == b.I && math.Abs(float64(a.UVs[1].X-b.UVs[0].X)) < 1e-4 && math.Abs(float64(a.UVs[1].Y-b.UVs[0].Y)) < 1e-4
	}
	var run []Edge
	for s := range own {
		if s > 0 && next(s-1) {
			continue
		}
		n := 1
		for n < len(own) && next((s+n-1)%len(own)) {
			n++
		}
		if n > len(run) {
			run = nil
			for i := range n {
				run = append(run, own[(s+i)%len(own)])
			}
		}
	}
	uvs := make([]math3d.Vec2, len(at)+1)
	if len(run) == 0 {
		return uvs
	}
	type pair struct{ x, y, u, v float64 }
	var ps []pair
	add := func(c int, uv math3d.Vec2) {
		ps = append(ps, pair{at[c][0], at[c][1], float64(uv.X), float64(uv.Y)})
	}
	add(run[0].I, run[0].UVs[0])
	for _, e := range run {
		add(e.J, e.UVs[1])
	}
	var c pair
	for _, q := range ps {
		n := float64(len(ps))
		c.x, c.y, c.u, c.v = c.x+q.x/n, c.y+q.y/n, c.u+q.u/n, c.v+q.v/n
	}
	// The similarity that fits best, straight and mirrored: uv - c = (a, b) times xy - c as complex numbers.
	bestErr := math.Inf(1)
	var a, b, turn float64
	for _, m := range []float64{1, -1} {
		var re, im, sq float64
		for _, q := range ps {
			x, y, u, v := q.x-c.x, m*(q.y-c.y), q.u-c.u, q.v-c.v
			re, im, sq = re+u*x+v*y, im+v*x-u*y, sq+x*x+y*y
		}
		if sq == 0 {
			continue
		}
		re, im = re/sq, im/sq
		err := 0.0
		for _, q := range ps {
			x, y := q.x-c.x, m*(q.y-c.y)
			err += math.Pow(re*x-im*y-(q.u-c.u), 2) + math.Pow(im*x+re*y-(q.v-c.v), 2)
		}
		if err < bestErr {
			bestErr, a, b, turn = err, re, im, m
		}
	}
	var middle [2]float64
	put := func(q [2]float64) math3d.Vec2 {
		x, y := q[0]-c.x, turn*(q[1]-c.y)
		return math3d.Vec2{X: float32(c.u + a*x - b*y), Y: float32(c.v + b*x + a*y)}
	}
	for i, q := range at {
		uvs[i] = put(q)
		middle[0] += q[0] / float64(len(at))
		middle[1] += q[1] / float64(len(at))
	}
	uvs[len(at)] = put(middle)
	return uvs
}

// flat gives the whole cap one point of the texture, the middle of the largest of part's faces beside the hole.
func flat(part *scenemodel.Part, edges []Edge, n int) []math3d.Vec2 {
	var at math3d.Vec2
	largest := -1.0
	for _, e := range edges {
		if s := math.Abs(area(e.UVs[0], e.UVs[1], e.UVs[2])); e.Part == part && s > largest {
			largest = s
			at = math3d.Vec2{X: (e.UVs[0].X + e.UVs[1].X + e.UVs[2].X) / 3, Y: (e.UVs[0].Y + e.UVs[1].Y + e.UVs[2].Y) / 3}
		}
	}
	uvs := make([]math3d.Vec2, n+1)
	for i := range uvs {
		uvs[i] = at
	}
	return uvs
}
