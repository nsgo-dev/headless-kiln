package review

import (
	"math"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// sideSize is how many pixels the bounding sphere of a model takes in one side, which is what a viewer sees of a prop on a screen.
const sideSize = 320

// side is the model seen from one direction without perspective, size pixels wide and high: at each pixel the nearest face, or -1, and how far along the direction it lies.
type side struct {
	dir, right, up math3d.Vec3
	center         math3d.Vec3
	size           int
	perPixel       float64
	face           []int32
	depth          []float32
}

// straightDown is the side of sideDirs that looks at a model from the top.
const straightDown = 16

// sideDirs are the directions a model is looked at from: level and from above all round, straight down and up at the underside, which matters least.
func sideDirs() []math3d.Vec3 {
	var out []math3d.Vec3
	for i := range 8 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 4)
		out = append(out, math3d.Vec3{X: float32(sin), Y: 0.12, Z: float32(cos)}.Norm())
		sin, cos = math.Sincos((float64(i) + 0.5) * math.Pi / 4)
		out = append(out, math3d.Vec3{X: float32(sin), Y: 0.8, Z: float32(cos)}.Norm())
	}
	return append(out, math3d.Vec3{Y: 1, Z: 0.001}.Norm(), math3d.Vec3{X: 0.7, Y: -0.7, Z: 0.7}.Norm())
}

// look draws s from every one of sideDirs, size pixels wide and framed as bounds, which two models share when they are compared. Faces turned away are drawn too, since what is behind an open surface is still something to see.
func (s *surface) look(bounds math3d.AABB, size int) []side {
	dirs := sideDirs()
	out := make([]side, len(dirs))
	var wg sync.WaitGroup
	for i, dir := range dirs {
		wg.Go(func() { out[i] = s.lookFrom(dir, bounds, size) })
	}
	wg.Wait()
	return out
}

func (s *surface) lookFrom(dir math3d.Vec3, bounds math3d.AABB, size int) side {
	right := math3d.Vec3{Y: 1}.Cross(dir).Norm()
	v := side{dir: dir, right: right, up: dir.Cross(right), center: bounds.Center(), size: size, perPixel: float64(bounds.Size().Len()) * 1.02 / float64(size)}
	v.face = make([]int32, size*size)
	v.depth = make([]float32, size*size)
	for i := range v.face {
		v.face[i] = -1
	}
	at := make([][3]float64, len(s.pos))
	for i, p := range s.pos {
		x, y, z := v.project(p)
		at[i] = [3]float64{x, y, z}
	}
	for fi := range s.faces {
		f := &s.faces[fi]
		a, b, c := at[f.v[0]], at[f.v[1]], at[f.v[2]]
		area := (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
		if area == 0 {
			continue
		}
		x0, x1 := max(0, int(math.Ceil(min(a[0], b[0], c[0])-0.5))), min(size-1, int(math.Floor(max(a[0], b[0], c[0])-0.5)))
		y0, y1 := max(0, int(math.Ceil(min(a[1], b[1], c[1])-0.5))), min(size-1, int(math.Floor(max(a[1], b[1], c[1])-0.5)))
		for y := y0; y <= y1; y++ {
			py := float64(y) + 0.5
			for x := x0; x <= x1; x++ {
				px := float64(x) + 0.5
				wa := ((b[0]-px)*(c[1]-py) - (b[1]-py)*(c[0]-px)) / area
				wb := ((c[0]-px)*(a[1]-py) - (c[1]-py)*(a[0]-px)) / area
				wc := 1 - wa - wb
				if wa < 0 || wb < 0 || wc < 0 {
					continue
				}
				z := float32(wa*a[2] + wb*b[2] + wc*c[2])
				if i := y*size + x; v.face[i] < 0 || z > v.depth[i] {
					v.face[i], v.depth[i] = int32(fi), z
				}
			}
		}
	}
	return v
}

// project is where p falls in the side, in pixels, and how near it is to the viewer.
func (v *side) project(p math3d.Vec3) (x, y, z float64) {
	p = p.Sub(v.center)
	return float64(p.Dot(v.right))/v.perPixel + float64(v.size)/2, float64(v.size)/2 - float64(p.Dot(v.up))/v.perPixel, float64(p.Dot(v.dir))
}

// at is the point of the surface that pixel x, y shows.
func (v *side) at(x, y int) math3d.Vec3 {
	right, up := (float64(x)+0.5-float64(v.size)/2)*v.perPixel, (float64(v.size)/2-float64(y)-0.5)*v.perPixel
	return v.center.Add(v.right.Scale(float32(right))).Add(v.up.Scale(float32(up))).Add(v.dir.Scale(v.depth[y*v.size+x]))
}

// shows reports whether p, a point on the surface, is in view: nothing nearer covers its pixel or one beside it.
func (v *side) shows(p math3d.Vec3) bool {
	x, y, z := v.project(p)
	xi, yi := int(x), int(y)
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			i := (yi+dy)*v.size + xi + dx
			if xi+dx < 0 || xi+dx >= v.size || yi+dy < 0 || yi+dy >= v.size {
				return true
			}
			if v.face[i] < 0 || float64(v.depth[i]) <= z+v.perPixel*1.5 {
				return true
			}
		}
	}
	return false
}

// overlap is the share of the pixels that a or b covers which both do, a pixel's difference along an edge left out, since a thin part is little else but edge.
func overlap(a, b *side) float64 {
	near := func(v *side, i int) bool {
		x, y := i%v.size, i/v.size
		for dy := max(0, y-1); dy <= min(v.size-1, y+1); dy++ {
			for dx := max(0, x-1); dx <= min(v.size-1, x+1); dx++ {
				if v.face[dy*v.size+dx] >= 0 {
					return true
				}
			}
		}
		return false
	}
	off, either := 0, 0
	for i := range a.face {
		p, q := a.face[i] >= 0, b.face[i] >= 0
		if p || q {
			either++
		}
		if p && !q && !near(b, i) || q && !p && !near(a, i) {
			off++
		}
	}
	if either == 0 {
		return 1
	}
	return 1 - float64(off)/float64(either)
}
