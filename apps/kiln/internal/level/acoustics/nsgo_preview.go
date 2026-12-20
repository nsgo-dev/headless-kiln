package acoustics

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// ZonesPreviewFile names the top-down picture of the sound zones kiln acoustics -engine nsgo writes for stem.
func ZonesPreviewFile(stem string) string { return stem + ".soundzones.png" }

// classColors colour a zone by the room class (mediabuses.RoomClasses) of the reverb bus it sends to.
var classColors = map[string]color.NRGBA{
	"small":  {54, 197, 180, 255},
	"medium": {242, 169, 59, 255},
	"large":  {155, 108, 240, 255},
}

var (
	previewBack    = color.NRGBA{16, 20, 24, 255}
	previewFloor   = color.NRGBA{44, 49, 56, 255}
	previewWall    = color.NRGBA{200, 204, 210, 255}
	previewNoSend  = color.NRGBA{120, 126, 134, 255}
	previewOutdoor = color.NRGBA{150, 156, 164, 255}
	previewMargin  = color.NRGBA{255, 255, 255, 255}
)

// ZonesPreview draws zs over lv from above, X to the right and Z down, size pixels along the longer side: the floors in dark grey and the walls in light grey, each room's zone filled in its reverb bus's class colour (teal small, amber medium, violet large, grey without a send) more opaquely the higher its send, outlined in it, the doorway margins two zones share hatched in white, and the outdoors zone dashed.
func ZonesPreview(lv *Level, zs *SoundZones, size int) *image.NRGBA {
	var outdoor *SoundZone
	for i := range zs.Zones {
		if zs.Zones[i].ID == OutdoorsZoneID {
			outdoor = &zs.Zones[i]
		}
	}
	var bounds scenecore4.Box
	switch {
	case outdoor != nil:
		bounds = outdoor.Box()
	case lv.Mesh != nil && len(lv.Mesh.Positions) > 0:
		bounds = scenecore4.Box{Min: lv.Mesh.Positions[0], Max: lv.Mesh.Positions[0]}
		for _, p := range lv.Mesh.Positions {
			bounds = union(bounds, scenecore4.Box{Min: p, Max: p})
		}
	default:
		bounds = scenecore4.Box{Max: [3]float64{1, 1, 1}}
	}
	w, h := bounds.Max[0]-bounds.Min[0], bounds.Max[2]-bounds.Min[2]
	scale := float64(size) / math.Max(math.Max(w, h), 1e-6)
	pad := 8.0
	img := image.NewNRGBA(image.Rect(0, 0, int(math.Ceil(w*scale+2*pad)), int(math.Ceil(h*scale+2*pad))))
	fill(img, img.Bounds(), previewBack, 1)
	px := func(x, z float64) (float64, float64) {
		return pad + (x-bounds.Min[0])*scale, pad + (z-bounds.Min[2])*scale
	}
	rect := func(b scenecore4.Box) image.Rectangle {
		x0, y0 := px(b.Min[0], b.Min[2])
		x1, y1 := px(b.Max[0], b.Max[2])
		return image.Rect(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)))
	}

	if m := lv.Mesh; m != nil {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			a, b, c := m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]
			if n, area := normalArea([3][3]float64{a, b, c}); area > 0 && math.Abs(n[1]) > 0.5 {
				ax, ay := px(a[0], a[2])
				bx, by := px(b[0], b[2])
				cx, cy := px(c[0], c[2])
				triangle(img, [3][2]float64{{ax, ay}, {bx, by}, {cx, cy}}, previewFloor)
			}
		}
	}

	busClass := map[string]string{}
	for _, b := range zs.Reverbs {
		busClass[b.Name] = b.Class
	}
	for i := range zs.Zones {
		z := &zs.Zones[i]
		if z.ID == OutdoorsZoneID {
			continue
		}
		c, ok := classColors[busClass[z.SendBus]]
		if !ok {
			c = previewNoSend
		}
		r := rect(z.Box())
		fill(img, r, c, 0.12+0.5*z.ReverbSend)
		frame(img, r, c, 2, 0)
	}
	for _, m := range zs.Margins {
		r := rect(m)
		hatch(img, r, previewMargin, 6, 0.55)
		frame(img, r, previewMargin, 1, 0)
	}

	if m := lv.Mesh; m != nil {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			v := [3][3]float64{m.Positions[m.Indices[t]], m.Positions[m.Indices[t+1]], m.Positions[m.Indices[t+2]]}
			if n, area := normalArea(v); area > 0 && math.Abs(n[1]) <= 0.5 {
				for e := range 3 {
					x0, y0 := px(v[e][0], v[e][2])
					x1, y1 := px(v[(e+1)%3][0], v[(e+1)%3][2])
					line(img, x0, y0, x1, y1, previewWall)
				}
			}
		}
	}
	if outdoor != nil {
		frame(img, rect(outdoor.Box()), previewOutdoor, 1, 8)
	}
	return img
}

// ZonesPNG encodes ZonesPreview as a PNG.
func ZonesPNG(lv *Level, zs *SoundZones, size int) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, ZonesPreview(lv, zs, size)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// blend mixes c over the pixel at x, y by alpha.
func blend(img *image.NRGBA, x, y int, c color.NRGBA, alpha float64) {
	if !(image.Point{x, y}.In(img.Bounds())) {
		return
	}
	alpha = clamp(alpha, 0, 1)
	o := img.NRGBAAt(x, y)
	mix := func(a, b uint8) uint8 { return uint8(math.Round(float64(a)*(1-alpha) + float64(b)*alpha)) }
	img.SetNRGBA(x, y, color.NRGBA{mix(o.R, c.R), mix(o.G, c.G), mix(o.B, c.B), 255})
}

func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA, alpha float64) {
	r = r.Canon().Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			blend(img, x, y, c, alpha)
		}
	}
}

// frame outlines r pen pixels wide, in dashes dash pixels long when dash > 0.
func frame(img *image.NRGBA, r image.Rectangle, c color.NRGBA, pen, dash int) {
	r = r.Canon()
	on := func(i int) bool { return dash <= 0 || (i/dash)%2 == 0 }
	for d := range pen {
		for x := r.Min.X; x < r.Max.X; x++ {
			if on(x) {
				blend(img, x, r.Min.Y+d, c, 1)
				blend(img, x, r.Max.Y-1-d, c, 1)
			}
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			if on(y) {
				blend(img, r.Min.X+d, y, c, 1)
				blend(img, r.Max.X-1-d, y, c, 1)
			}
		}
	}
}

// hatch draws diagonal stripes every step pixels over r.
func hatch(img *image.NRGBA, r image.Rectangle, c color.NRGBA, step int, alpha float64) {
	r = r.Canon()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if (x+y)%step == 0 {
				blend(img, x, y, c, alpha)
			}
		}
	}
}

// line draws a one pixel line from x0, y0 to x1, y1.
func line(img *image.NRGBA, x0, y0, x1, y1 float64, c color.NRGBA) {
	n := int(math.Ceil(math.Max(math.Abs(x1-x0), math.Abs(y1-y0)))) + 1
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		blend(img, int(math.Floor(x0+(x1-x0)*t)), int(math.Floor(y0+(y1-y0)*t)), c, 1)
	}
}

// triangle fills the pixels whose centres lie in t.
func triangle(img *image.NRGBA, t [3][2]float64, c color.NRGBA) {
	lo := [2]float64{math.Min(t[0][0], math.Min(t[1][0], t[2][0])), math.Min(t[0][1], math.Min(t[1][1], t[2][1]))}
	hi := [2]float64{math.Max(t[0][0], math.Max(t[1][0], t[2][0])), math.Max(t[0][1], math.Max(t[1][1], t[2][1]))}
	edge := func(a, b [2]float64, x, y float64) float64 { return (b[0]-a[0])*(y-a[1]) - (b[1]-a[1])*(x-a[0]) }
	area := edge(t[0], t[1], t[2][0], t[2][1])
	if area == 0 {
		return
	}
	for y := int(math.Floor(lo[1])); y <= int(math.Ceil(hi[1])); y++ {
		for x := int(math.Floor(lo[0])); x <= int(math.Ceil(hi[0])); x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			w0, w1, w2 := edge(t[1], t[2], fx, fy)/area, edge(t[2], t[0], fx, fy)/area, edge(t[0], t[1], fx, fy)/area
			if w0 >= 0 && w1 >= 0 && w2 >= 0 {
				blend(img, x, y, c, 1)
			}
		}
	}
}
