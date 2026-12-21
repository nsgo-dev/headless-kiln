package sceneassembly

import (
	"errors"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentfit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// HandPerHead is the shortest hand, wrist to fingertip, of the head's height above the neck joint: about 0.8 of the face's height in the anime style the template draws; ChibiHandPerHead is the compact share for anime-chibi's larger cranium.
const (
	HandPerHead      = 0.35
	ChibiHandPerHead = 0.17
)

// BodyFitReport is how the template body's visible skin matches the concept's: in each view, below the head joint, the skin the model shows against the skin the concept shows, at the concept's own resolution once registered on the model's whole silhouette.
type BodyFitReport struct {
	IoUFront float64 `json:"iouFront"`
	IoUBack  float64 `json:"iouBack"`
	// Start is the two views' IoU with the template's proportions and the rig's hands, before any measuring.
	StartFront float64 `json:"startFront"`
	StartBack  float64 `json:"startBack"`
	// Measured counts the rings the concept's skin sized, of Rings that could be.
	Measured int `json:"measured"`
	Rings    int `json:"rings"`
	// Silhouette is how the whole model's and the concept's silhouettes overlap in each view once registered.
	Silhouette [2]float64 `json:"silhouette"`
	// Params are the search's widths of the arms, legs and neck and the hands' size, as shares of what the concept measured, the hands' turn in radians and the wrists' bend toward the body in radians.
	Params []float64 `json:"params"`
	// Evals counts the search's evaluations.
	Evals int `json:"evals"`
}

// bodyRaster is a view's z-buffer of labels at a factor of the concept's resolution.
type BodyRaster struct {
	w, h  int
	f     float64
	fr    scenecore3.ViewFrame
	depth []float64
	label []uint8
}

func NewBodyRaster(fr scenecore3.ViewFrame, w, h int, f float64) *BodyRaster {
	r := &BodyRaster{w: w, h: h, f: f, fr: fr, depth: make([]float64, w*h), label: make([]uint8, w*h)}
	for i := range r.depth {
		r.depth[i] = math.Inf(-1)
	}
	return r
}

func (r *BodyRaster) Clone() *BodyRaster {
	c := *r
	c.depth, c.label = slices.Clone(r.depth), slices.Clone(r.label)
	return &c
}

// tri draws a world triangle with label l where it is nearer the camera than what is drawn.
func (r *BodyRaster) tri(a, b, c [3]float64, l uint8) {
	ax, ay, az := r.fr.Pixel(a, r.f)
	bx, by, bz := r.fr.Pixel(b, r.f)
	cx, cy, cz := r.fr.Pixel(c, r.f)
	area := (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
	if math.Abs(area) < 1e-12 {
		return
	}
	x0, x1 := max(int(math.Floor(min(ax, bx, cx))), 0), min(int(math.Ceil(max(ax, bx, cx))), r.w-1)
	y0, y1 := max(int(math.Floor(min(ay, by, cy))), 0), min(int(math.Ceil(max(ay, by, cy))), r.h-1)
	for y := y0; y <= y1; y++ {
		py := float64(y) + 0.5
		for x := x0; x <= x1; x++ {
			px := float64(x) + 0.5
			w0 := ((bx-px)*(cy-py) - (by-py)*(cx-px)) / area
			w1 := ((cx-px)*(ay-py) - (cy-py)*(ax-px)) / area
			w2 := 1 - w0 - w1
			if w0 < 0 || w1 < 0 || w2 < 0 {
				continue
			}
			z := w0*az + w1*bz + w2*cz
			i := y*r.w + x
			if z > r.depth[i] {
				r.depth[i], r.label[i] = z, l
			}
		}
	}
}

// skin is the raster's skin below world height top, as a mask.
func (r *BodyRaster) Skin(top float64) mediacore.Mask {
	m := mediacore.NewMask(r.w, r.h)
	for y := range r.h {
		if _, wy := r.fr.World(0, float64(y)+0.5, r.f); wy > top {
			continue
		}
		for x := range r.w {
			l := r.label[y*r.w+x]
			m.Bits[y*r.w+x] = l == scenecore3.RasterBody || l == scenecore3.RasterSkin
		}
	}
	return m
}

// any is everything the raster drew, as a mask.
func (r *BodyRaster) any() mediacore.Mask {
	m := mediacore.NewMask(r.w, r.h)
	for i, l := range r.label {
		m.Bits[i] = l != scenecore3.RasterNone
	}
	return m
}

// drawParts draws the model's parts in r: the clothing and hair as cover and its face as skin; its skin parts, which the body replaces, it leaves out, or, with rest, draws as cover, being what the body did not replace: a skin colour the generated texture spilt onto the clothing or the hair.
func (r *BodyRaster) DrawParts(parts []MvPart, rest bool) {
	for _, mp := range parts {
		l := scenecore3.RasterCover
		switch mp.Kind {
		case "skin":
			if !rest {
				continue
			}
		case "face":
			l = scenecore3.RasterSkin
		}
		ForTris(mp, func(a, b, c int) { r.tri(mp.World[a], mp.World[b], mp.World[c], l) })
	}
}

// drawBody draws the body's quads, less those covered marks, as body.
func (r *BodyRaster) DrawBody(body *basebody.Body, covered []bool) {
	for qi, q := range body.Quads {
		if covered != nil && covered[qi] {
			continue
		}
		r.tri(body.Pos[q[0]], body.Pos[q[1]], body.Pos[q[2]], scenecore3.RasterBody)
		r.tri(body.Pos[q[0]], body.Pos[q[2]], body.Pos[q[3]], scenecore3.RasterBody)
	}
}

// downsample is m at factor f: a pixel is set when most of its f×f block is.
func Downsample(m mediacore.Mask, f int) mediacore.Mask {
	if f == 1 {
		return m
	}
	w, h := m.W/f, m.H/f
	out := mediacore.NewMask(w, h)
	for y := range h {
		for x := range w {
			n := 0
			for dy := range f {
				for dx := range f {
					if m.Bits[(y*f+dy)*m.W+x*f+dx] {
						n++
					}
				}
			}
			out.Bits[y*w+x] = 2*n > f*f
		}
	}
	return out
}

// below clears m above world height top in frame fr at factor f.
func Below(m mediacore.Mask, fr scenecore3.ViewFrame, f, top float64) mediacore.Mask {
	out := mediacore.Mask{W: m.W, H: m.H, Bits: slices.Clone(m.Bits)}
	for y := range m.H {
		if _, wy := fr.World(0, float64(y)+0.5, f); wy > top {
			for x := range m.W {
				out.Bits[y*m.W+x] = false
			}
		}
	}
	return out
}

// registerView finds the frame that lays the concept's foreground fg, w×h, over the model's whole silhouette: from the two's bounding boxes, then refined by coordinate steps on their IoU at a quarter of the resolution.
func RegisterConceptView(fg mediacore.Mask, parts []MvPart, back bool) (scenecore3.ViewFrame, float64, error) {
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, mp := range parts {
		for _, p := range mp.World {
			for k := range 3 {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
	}
	top, bottom, n := fg.H, -1, 0
	sx := 0.0
	for y := range fg.H {
		for x := range fg.W {
			if fg.Bits[y*fg.W+x] {
				top, bottom = min(top, y), max(bottom, y)
				sx += float64(x) + 0.5
				n++
			}
		}
	}
	if n == 0 || bottom <= top {
		return scenecore3.ViewFrame{}, 0, errors.New("template body: the concept view has no foreground")
	}
	fr := scenecore3.ViewFrame{Back: back}
	fr.S = (hi[1] - lo[1]) / float64(bottom-top+1)
	fr.TY = hi[1] + fr.S*float64(top)
	// The horizontal centres of mass line up.
	mx := 0.0
	cnt := 0
	for _, mp := range parts {
		for _, p := range mp.World {
			mx += p[0]
			cnt++
		}
	}
	mx /= float64(max(cnt, 1))
	cu := sx / float64(n)
	if back {
		fr.TX = mx + cu*fr.S
	} else {
		fr.TX = mx - cu*fr.S
	}
	const f = 4
	ref := Downsample(fg, f)
	score := func(fr scenecore3.ViewFrame) float64 {
		r := NewBodyRaster(fr, ref.W, ref.H, f)
		r.DrawParts(parts, true)
		return mediacore.CompareMasks(r.any(), ref, 1).IoU
	}
	best := score(fr)
	steps := []float64{0.02 * fr.S, 0.01, 0.01}
	for range 6 {
		for k := range 3 {
			for _, dir := range []float64{1, -1} {
				for {
					c := fr
					switch k {
					case 0:
						c.S += dir * steps[0]
						// Keep the top of the head where it was as the scale changes.
						c.TY = fr.TY + dir*steps[0]*float64(top)
					case 1:
						c.TX += dir * steps[1]
					case 2:
						c.TY += dir * steps[2]
					}
					s := score(c)
					if s <= best {
						break
					}
					fr, best = c, s
				}
			}
		}
		for k := range steps {
			steps[k] /= 2
		}
	}
	return fr, best, nil
}

// keepCrossed clears every 8-connected part of m that no segment crosses as fr lays them on the image.
func KeepCrossed(m mediacore.Mask, fr scenecore3.ViewFrame, segs [][2][3]float64) {
	label := make([]int32, len(m.Bits))
	next := int32(0)
	var stack []int
	for start, b := range m.Bits {
		if !b || label[start] != 0 {
			continue
		}
		next++
		label[start] = next
		stack = append(stack[:0], start)
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			x, y := i%m.W, i/m.W
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx >= 0 && ny >= 0 && nx < m.W && ny < m.H {
						if j := ny*m.W + nx; m.Bits[j] && label[j] == 0 {
							label[j] = next
							stack = append(stack, j)
						}
					}
				}
			}
		}
	}
	keep := map[int32]bool{}
	for _, sg := range segs {
		u0, v0, _ := fr.Pixel(sg[0], 1)
		u1, v1, _ := fr.Pixel(sg[1], 1)
		n := int(math.Ceil(math.Hypot(u1-u0, v1-v0))) + 1
		for k := 0; k <= n; k++ {
			t := float64(k) / float64(n)
			x, y := int(u0+(u1-u0)*t), int(v0+(v1-v0)*t)
			if x >= 0 && y >= 0 && x < m.W && y < m.H {
				if l := label[y*m.W+x]; l != 0 {
					keep[l] = true
				}
			}
		}
	}
	for i, l := range label {
		if l != 0 && !keep[l] {
			m.Bits[i] = false
		}
	}
}

// ringMeasure is what the concept's skin says of one ring: its half width across the view and its centre's move, in world units, from either view that sees it.
type RingMeasure struct {
	Ok     bool `json:"-" yaml:"-" xml:"-"`
	Half   float64
	Offset [3]float64
	// across is the world direction across the tube the view measured along.
	Across [3]float64 `json:"-" yaml:"-" xml:"-"`
}

// measuredTubes are the tubes whose rings the concept's skin sizes: the neck and the limbs; the torso hides under the clothing, the fingers are too thin to read, and the palm is sized with the hand.
func MeasuredTube(name string) bool {
	return name == basebody.TubeNeck || name == "armL" || name == "armR" || name == "legL" || name == "legR"
}

// measureRing reads station s of a tube, whose neighbours give its direction, in the concept's skin m: across the tube from its centre as the view sees it, the run of skin through the centre, if the centre lies on skin and the run is within half to twice the template's width.
func MeasureRing(s, prev, next basebody.Station, m mediacore.Mask, fr scenecore3.ViewFrame) (half float64, offset, across [3]float64, ok bool) {
	u, v, _ := fr.Pixel(s.C, 1)
	pu, pv, _ := fr.Pixel(prev.C, 1)
	nu, nv, _ := fr.Pixel(next.C, 1)
	du, dv := nu-pu, nv-pv
	l := math.Hypot(du, dv)
	if l < 1e-9 {
		return 0, offset, across, false
	}
	du, dv = du/l, dv/l
	// Across the tube in the image.
	au, av := -dv, du
	at := func(t float64) bool {
		x, y := int(math.Floor(u+au*t)), int(math.Floor(v+av*t))
		return x >= 0 && y >= 0 && x < m.W && y < m.H && m.Bits[y*m.W+x]
	}
	// Start on skin within a few pixels of the centre.
	start, found := 0.0, false
	for _, t := range []float64{0, 1, -1, 2, -2, 3, -3, 4, -4} {
		if at(t) {
			start, found = t, true
			break
		}
	}
	if !found {
		return 0, offset, across, false
	}
	want := s.A / fr.S
	limit := 3 * want
	hi, lo := start, start
	for hi-start < limit && at(hi+0.5) {
		hi += 0.5
	}
	for start-lo < limit && at(lo-0.5) {
		lo -= 0.5
	}
	width := hi - lo + 1
	if width < 0.8*want || width > 2.6*want || hi-start >= limit || start-lo >= limit {
		return 0, offset, across, false
	}
	mid := (hi + lo) / 2
	wx, wy := fr.World(u+au*mid, v+av*mid, 1)
	cx, cy := fr.World(u, v, 1)
	ex, ey := fr.World(u+au, v+av, 1)
	return width / 2 * fr.S, [3]float64{wx - cx, wy - cy, 0}, scenesculpt.Unit3([3]float64{ex - cx, ey - cy, 0}), true
}

// bodySkinIoU is each view's visible skin IoU of the finished model, its body less covered quads, what is left of its parts and the outfit's triangles, at the concept's full resolution, and each view's overlay of the two: grey where both show skin, red where only the model does and blue where only the concept does.
func BodySkinIoU(views []*scenegarmentfit.ConceptView, parts []MvPart, body *basebody.Body, covered []bool, top float64, outfit [][3][3]float64) ([2]float64, [2]image.Image) {
	var out [2]float64
	var over [2]image.Image
	for vi, cv := range views {
		r := NewBodyRaster(cv.Fr, cv.W, cv.H, 1)
		r.DrawParts(parts, true)
		for _, t := range outfit {
			r.tri(t[0], t[1], t[2], scenecore3.RasterCover)
		}
		r.DrawBody(body, covered)
		model, ref := r.Skin(top), Below(cv.Skin, cv.Fr, 1, top)
		c := mediacore.CompareMasks(model, ref, 8)
		out[vi] = scenecore3.Round4Topo(c.IoU)
		over[vi] = mediacore.DrawSilhouetteOverlay(cv.Img, cv.Img.Bounds(), model, ref, c)
	}
	return out, over
}
