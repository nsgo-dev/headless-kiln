package navmesh2d

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind"
	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/image/vector"
)

// Shape is a polygon of the level drawn under the mesh, in world units.
type Shape struct {
	Points [][2]float64
	Fill   color.NRGBA
}

// previewSide is the longer side, in pixels, Preview scales the level towards.
const previewSide = 1024

// islandPalette fills the polygons of each island in turn; area colours whole polygons of a navigation area.
var (
	islandPalette = []color.NRGBA{{60, 170, 200, 150}, {190, 110, 220, 150}, {120, 200, 110, 150}, {240, 190, 60, 150}, {230, 80, 80, 150}}
	areaColours   = map[pathfind.NavArea]color.NRGBA{pathfind.NavAreaDoor: {245, 140, 40, 200}}
)

// Preview draws the level's shapes, which span bounds (min x, min y, max x, max y in world units, y down), scaled so its longer side is about 1024 pixels, with nav's polygons over them filled by island (and by area for the areas that have a colour of their own) and edged in white, and path in red from a green start to a dark red goal.
func Preview(bounds [4]float64, shapes []Shape, nav *pathfind.NavMesh, path []core.Point) *image.RGBA {
	const pad = 8.0
	w, h := bounds[2]-bounds[0], bounds[3]-bounds[1]
	k := min(max(previewSide/max(w, h, 1), 0.25), 8)
	out := image.NewRGBA(image.Rect(0, 0, int(math.Ceil(w*k+2*pad)), int(math.Ceil(h*k+2*pad))))
	draw.Draw(out, out.Bounds(), image.NewUniform(color.NRGBA{250, 250, 250, 255}), image.Point{}, draw.Src)
	to := func(x, y float64) (float32, float32) {
		return float32((x-bounds[0])*k + pad), float32((y-bounds[1])*k + pad)
	}
	z := vector.NewRasterizer(out.Rect.Dx(), out.Rect.Dy())
	fill := func(pts [][2]float64, c color.NRGBA) {
		if len(pts) < 3 {
			return
		}
		z.Reset(out.Rect.Dx(), out.Rect.Dy())
		z.MoveTo(to(pts[0][0], pts[0][1]))
		for _, p := range pts[1:] {
			z.LineTo(to(p[0], p[1]))
		}
		z.ClosePath()
		z.Draw(out, out.Bounds(), image.NewUniform(c), image.Point{})
	}
	stroke := func(segs [][4]float64, width float64, c color.NRGBA) {
		z.Reset(out.Rect.Dx(), out.Rect.Dy())
		for _, s := range segs {
			ax, ay := to(s[0], s[1])
			bx, by := to(s[2], s[3])
			dx, dy := float64(bx-ax), float64(by-ay)
			l := math.Hypot(dx, dy)
			if l == 0 {
				continue
			}
			nx, ny := float32(-dy/l*width/2), float32(dx/l*width/2)
			z.MoveTo(ax+nx, ay+ny)
			z.LineTo(bx+nx, by+ny)
			z.LineTo(bx-nx, by-ny)
			z.LineTo(ax-nx, ay-ny)
			z.ClosePath()
		}
		z.Draw(out, out.Bounds(), image.NewUniform(c), image.Point{})
	}
	dot := func(p core.Point, r float64, c color.NRGBA) {
		var pts [][2]float64
		for i := range 16 {
			a := float64(i) / 16 * 2 * math.Pi
			pts = append(pts, [2]float64{float64(p.X) + math.Cos(a)*r/k, float64(p.Y) + math.Sin(a)*r/k})
		}
		fill(pts, c)
	}
	for _, s := range shapes {
		fill(s.Points, s.Fill)
	}
	var edges [][4]float64
	for n, isl := range Islands(nav) {
		for _, i := range isl {
			c, ok := areaColours[nav.PolygonArea(i)]
			if !ok {
				c = islandPalette[n%len(islandPalette)]
			}
			poly := nav.Polygon(i)
			pts := make([][2]float64, len(poly))
			for j, v := range poly {
				pts[j] = [2]float64{float64(v.X), float64(v.Y)}
				w := poly[(j+1)%len(poly)]
				edges = append(edges, [4]float64{float64(v.X), float64(v.Y), float64(w.X), float64(w.Y)})
			}
			fill(pts, c)
		}
	}
	stroke(edges, 1, color.NRGBA{255, 255, 255, 230})
	if len(path) > 1 {
		var segs [][4]float64
		for i := 1; i < len(path); i++ {
			segs = append(segs, [4]float64{float64(path[i-1].X), float64(path[i-1].Y), float64(path[i].X), float64(path[i].Y)})
		}
		stroke(segs, 3, color.NRGBA{220, 30, 30, 255})
		dot(path[0], 6, color.NRGBA{30, 160, 60, 255})
		dot(path[len(path)-1], 6, color.NRGBA{140, 10, 10, 255})
	}
	return out
}
