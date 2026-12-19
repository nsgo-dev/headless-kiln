package scene

import (
	"errors"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/basebody"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
)

// handPerHead is the shortest hand, wrist to fingertip, of the head's height above the neck joint: about 0.8 of the face's height in the anime style the template draws.
const handPerHead = 0.35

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

// The raster's labels: nothing, what hides the skin, the template body, and the model's own skin.
const (
	rasterNone uint8 = iota
	rasterCover
	rasterBody
	rasterSkin
)

// viewFrame maps a view of the concept to the model's world: pixel (u, v) of the image is world X = TX ± S·u, Y = TY - S·v, + for the front view and - for the back, which sees the character's left on the image's left.
type viewFrame struct {
	S, TX, TY float64
	Back      bool
}

// pixel is where world point p lands in the view, in pixels of the image at factor f (f image pixels to one).
func (fr viewFrame) pixel(p [3]float64, f float64) (u, v, depth float64) {
	u = (p[0] - fr.TX) / fr.S
	depth = p[2]
	if fr.Back {
		u, depth = -u, -p[2]
	}
	return u / f, (fr.TY - p[1]) / fr.S / f, depth
}

// world is the world X and Y of image pixel (u, v) at factor f.
func (fr viewFrame) world(u, v, f float64) (x, y float64) {
	x = u * f * fr.S
	if fr.Back {
		x = -x
	}
	return fr.TX + x, fr.TY - v*f*fr.S
}

// bodyRaster is a view's z-buffer of labels at a factor of the concept's resolution.
type bodyRaster struct {
	w, h  int
	f     float64
	fr    viewFrame
	depth []float64
	label []uint8
}

func newBodyRaster(fr viewFrame, w, h int, f float64) *bodyRaster {
	r := &bodyRaster{w: w, h: h, f: f, fr: fr, depth: make([]float64, w*h), label: make([]uint8, w*h)}
	for i := range r.depth {
		r.depth[i] = math.Inf(-1)
	}
	return r
}

func (r *bodyRaster) clone() *bodyRaster {
	c := *r
	c.depth, c.label = slices.Clone(r.depth), slices.Clone(r.label)
	return &c
}

// tri draws a world triangle with label l where it is nearer the camera than what is drawn.
func (r *bodyRaster) tri(a, b, c [3]float64, l uint8) {
	ax, ay, az := r.fr.pixel(a, r.f)
	bx, by, bz := r.fr.pixel(b, r.f)
	cx, cy, cz := r.fr.pixel(c, r.f)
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
func (r *bodyRaster) skin(top float64) mediacore.Mask {
	m := mediacore.NewMask(r.w, r.h)
	for y := range r.h {
		if _, wy := r.fr.world(0, float64(y)+0.5, r.f); wy > top {
			continue
		}
		for x := range r.w {
			l := r.label[y*r.w+x]
			m.Bits[y*r.w+x] = l == rasterBody || l == rasterSkin
		}
	}
	return m
}

// any is everything the raster drew, as a mask.
func (r *bodyRaster) any() mediacore.Mask {
	m := mediacore.NewMask(r.w, r.h)
	for i, l := range r.label {
		m.Bits[i] = l != rasterNone
	}
	return m
}

// drawParts draws the model's parts in r: the clothing and hair as cover and its face as skin; its skin parts, which the body replaces, it leaves out, or, with rest, draws as cover, being what the body did not replace: a skin colour the generated texture spilt onto the clothing or the hair.
func (r *bodyRaster) drawParts(parts []mvPart, rest bool) {
	for _, mp := range parts {
		l := rasterCover
		switch mp.kind {
		case "skin":
			if !rest {
				continue
			}
		case "face":
			l = rasterSkin
		}
		forTris(mp, func(a, b, c int) { r.tri(mp.world[a], mp.world[b], mp.world[c], l) })
	}
}

// drawBody draws the body's quads, less those covered marks, as body.
func (r *bodyRaster) drawBody(body *basebody.Body, covered []bool) {
	for qi, q := range body.Quads {
		if covered != nil && covered[qi] {
			continue
		}
		r.tri(body.Pos[q[0]], body.Pos[q[1]], body.Pos[q[2]], rasterBody)
		r.tri(body.Pos[q[0]], body.Pos[q[2]], body.Pos[q[3]], rasterBody)
	}
}

// conceptView is one concept view prepared for the fit: its frame on the model, its foreground and its skin at full resolution.
type conceptView struct {
	img      image.Image
	w, h     int
	fr       viewFrame
	fg, skin mediacore.Mask
}

// downsample is m at factor f: a pixel is set when most of its f×f block is.
func downsample(m mediacore.Mask, f int) mediacore.Mask {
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
func below(m mediacore.Mask, fr viewFrame, f, top float64) mediacore.Mask {
	out := mediacore.Mask{W: m.W, H: m.H, Bits: slices.Clone(m.Bits)}
	for y := range m.H {
		if _, wy := fr.world(0, float64(y)+0.5, f); wy > top {
			for x := range m.W {
				out.Bits[y*m.W+x] = false
			}
		}
	}
	return out
}

// registerView finds the frame that lays the concept's foreground fg, w×h, over the model's whole silhouette: from the two's bounding boxes, then refined by coordinate steps on their IoU at a quarter of the resolution.
func registerConceptView(fg mediacore.Mask, parts []mvPart, back bool) (viewFrame, float64, error) {
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, mp := range parts {
		for _, p := range mp.world {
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
		return viewFrame{}, 0, errors.New("template body: the concept view has no foreground")
	}
	fr := viewFrame{Back: back}
	fr.S = (hi[1] - lo[1]) / float64(bottom-top+1)
	fr.TY = hi[1] + fr.S*float64(top)
	// The horizontal centres of mass line up.
	mx := 0.0
	cnt := 0
	for _, mp := range parts {
		for _, p := range mp.world {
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
	ref := downsample(fg, f)
	score := func(fr viewFrame) float64 {
		r := newBodyRaster(fr, ref.W, ref.H, f)
		r.drawParts(parts, true)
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

// conceptSkin is the concept's skin in fg: the pixels whose colour matches the skin's, read round the forearms' and the knees' places as fr lays them on the image, by hue and chroma (partClassifier.matches), in the connected parts the skeleton's bones, segs, cross; a brooch, a pearl or a button in a skin-like colour lies off them.
func conceptSkin(img image.Image, fg mediacore.Mask, fr viewFrame, at [][3]float64, segs [][2][3]float64) (mediacore.Mask, [3]float64, error) {
	b := img.Bounds()
	lab := func(x, y int) [3]float64 {
		r, g, bb, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
		return linearToOklab([3]float64{srgbToLinear(float64(r) / 65535), srgbToLinear(float64(g) / 65535), srgbToLinear(float64(bb) / 65535)})
	}
	var cs [][3]float64
	for _, p := range at {
		u, v, _ := fr.pixel(p, 1)
		for dy := -3; dy <= 3; dy++ {
			for dx := -3; dx <= 3; dx++ {
				x, y := int(u)+dx, int(v)+dy
				if x >= 0 && y >= 0 && x < fg.W && y < fg.H && fg.Bits[y*fg.W+x] {
					cs = append(cs, lab(x, y))
				}
			}
		}
	}
	if len(cs) < 20 {
		return mediacore.Mask{}, [3]float64{}, errors.New("template body: the concept shows no skin where the rig's forearms and knees lie")
	}
	var seed [3]float64
	for k := range 3 {
		ch := make([]float64, len(cs))
		for i, c := range cs {
			ch[i] = c[k]
		}
		slices.Sort(ch)
		seed[k] = ch[len(ch)/2]
	}
	pc := partClassifier{skin: seed}
	m := mediacore.NewMask(fg.W, fg.H)
	for y := range fg.H {
		for x := range fg.W {
			i := y*fg.W + x
			m.Bits[i] = fg.Bits[i] && pc.matches(lab(x, y), seed)
		}
	}
	keepCrossed(m, fr, segs)
	return m, seed, nil
}

// keepCrossed clears every 8-connected part of m that no segment crosses as fr lays them on the image.
func keepCrossed(m mediacore.Mask, fr viewFrame, segs [][2][3]float64) {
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
		u0, v0, _ := fr.pixel(sg[0], 1)
		u1, v1, _ := fr.pixel(sg[1], 1)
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
type ringMeasure struct {
	ok     bool
	half   float64
	offset [3]float64
	// across is the world direction across the tube the view measured along.
	across [3]float64
}

// measuredTubes are the tubes whose rings the concept's skin sizes: the neck and the limbs; the torso hides under the clothing, the fingers are too thin to read, and the palm is sized with the hand.
func measuredTube(name string) bool {
	return name == basebody.TubeNeck || name == "armL" || name == "armR" || name == "legL" || name == "legR"
}

// measureRing reads station s of a tube, whose neighbours give its direction, in the concept's skin m: across the tube from its centre as the view sees it, the run of skin through the centre, if the centre lies on skin and the run is within half to twice the template's width.
func measureRing(s, prev, next basebody.Station, m mediacore.Mask, fr viewFrame) (half float64, offset, across [3]float64, ok bool) {
	u, v, _ := fr.pixel(s.C, 1)
	pu, pv, _ := fr.pixel(prev.C, 1)
	nu, nv, _ := fr.pixel(next.C, 1)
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
	wx, wy := fr.world(u+au*mid, v+av*mid, 1)
	cx, cy := fr.world(u, v, 1)
	ex, ey := fr.world(u+au, v+av, 1)
	return width / 2 * fr.S, [3]float64{wx - cx, wy - cy, 0}, unit3([3]float64{ex - cx, ey - cy, 0}), true
}

// fitBodyToConcept sizes the body's visible skin from the concept's views: it registers each view on the model's silhouette, reads the concept's skin, measures the hands' length and every visible ring of the neck and limbs across the view, and then searches the arms', legs' and neck's widths and the hands' size and turn for the views' best skin IoU. It returns the skeleton and tubes to build, and the views it read.
func fitBodyToConcept(lm map[string]basebody.V3, parts []mvPart, o TemplateBodyOptions) (*basebody.Skeleton, []basebody.Tube, *BodyFitReport, []*conceptView, error) {
	rep := &BodyFitReport{}
	sk, err := basebody.NewSkeleton(lm)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	var views []*conceptView
	for vi, img := range []image.Image{o.Front, o.Back} {
		b := img.Bounds()
		fg, _ := mediacore.ReferenceMask(img, b, nil)
		mediacore.DropSmallParts(fg, 0.01)
		fr, iou, err := registerConceptView(fg, parts, vi == 1)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rep.Silhouette[vi] = round4Topo(iou)
		at := [][3]float64{}
		for _, s := range []string{"L", "R"} {
			e, w := lm["elbow."+s], lm["wrist."+s]
			at = append(at, add3(e, scale3(sub3(w, e), 0.6)), lm["knee."+s])
		}
		var segs [][2][3]float64
		for _, s := range []string{"L", "R"} {
			chain := []string{"shoulder." + s, "elbow." + s, "wrist." + s, "handTip." + s}
			for _, leg := range [][]string{chain, {"hip." + s, "knee." + s, "ankle." + s}} {
				for k := 0; k+1 < len(leg); k++ {
					segs = append(segs, [2][3]float64{lm[leg[k]], lm[leg[k+1]]})
				}
			}
		}
		segs = append(segs, [2][3]float64{lm["neck"], lm["head"]})
		skin, _, err := conceptSkin(img, fg, fr, at, segs)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		views = append(views, &conceptView{img: img, w: b.Dx(), h: b.Dy(), fr: fr, fg: fg, skin: skin})
	}
	top := lm["head"][1]
	// The hands' length: from the wrist along the forearm's line to the end of the skin, in either view, and no shorter than handPerHead of the head's height, as long as the face is high: a hanging hand's fingers curl off the forearm's line, and the skin read along it stops short.
	least := handPerHead * (lm["headTop"][1] - lm["neck"][1])
	for k, s := range []string{"L", "R"} {
		w, e := lm["wrist."+s], lm["elbow."+s]
		dir := unit3(sub3(w, e))
		var best float64
		for _, cv := range views {
			step := 0.5 * cv.fr.S
			t := 0.0
			for t < 0.25 {
				p := add3(w, scale3(dir, t+step))
				u, v, _ := cv.fr.pixel(p, 1)
				x, y := int(u), int(v)
				if x < 0 || y < 0 || x >= cv.w || y >= cv.h || !cv.skin.Bits[y*cv.w+x] {
					break
				}
				t += step
			}
			best = max(best, t)
		}
		_ = k
		lm["handTip."+s] = add3(w, scale3(dir, max(best, least)))
	}
	// The rings' measures, by tube and station, on the skeleton the hands' length gives.
	sk, err = basebody.NewSkeleton(lm)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	base := basebody.Layout(sk)
	meas := make([][]ringMeasure, len(base))
	for ti, t := range base {
		meas[ti] = make([]ringMeasure, len(t.Stations))
		if !measuredTube(t.Name) {
			continue
		}
		for si := range t.Stations {
			s := t.Stations[si]
			if s.Bone == "UpperChest" || s.Bone == "LeftShoulder" || s.Bone == "RightShoulder" || si == 0 || si == len(t.Stations)-1 || (len(s.Bone) > 4 && s.Bone[len(s.Bone)-4:] == "Hand") {
				continue
			}
			rep.Rings++
			var halves []float64
			var off, across [3]float64
			for _, cv := range views {
				if s.C[1] > top {
					continue
				}
				h, d, a, ok := measureRing(s, t.Stations[si-1], t.Stations[si+1], cv.skin, cv.fr)
				if ok {
					halves = append(halves, h)
					off = add3(off, d)
					// The two views measure along mirrored directions across the same line.
					if dot3(a, across) < 0 {
						a = scale3(a, -1)
					}
					across = add3(across, a)
				}
			}
			if len(halves) == 0 {
				continue
			}
			sum := 0.0
			for _, h := range halves {
				sum += h
			}
			meas[ti][si] = ringMeasure{ok: true, half: sum / float64(len(halves)), offset: scale3(off, 1/float64(len(halves))), across: unit3(across)}
			rep.Measured++
		}
		// A ring between two measured ones that could not be read takes their mean, so one fold of cloth across a limb leaves no dent.
		for si := 1; si+1 < len(meas[ti]); si++ {
			a, b := meas[ti][si-1], meas[ti][si+1]
			if !meas[ti][si].ok && a.ok && b.ok {
				meas[ti][si] = ringMeasure{ok: true, half: (a.half + b.half) / 2, offset: scale3(add3(a.offset, b.offset), 0.5), across: unit3(add3(a.across, b.across))}
			}
		}
	}
	// The search's resolution: half the concept's.
	const f = 2
	type prepared struct {
		ref   mediacore.Mask
		cover *bodyRaster
	}
	var prep []prepared
	for _, cv := range views {
		ref := below(downsample(cv.skin, f), cv.fr, f, top)
		r := newBodyRaster(cv.fr, cv.w/f, cv.h/f, f)
		r.drawParts(parts, false)
		prep = append(prep, prepared{ref: ref, cover: r})
	}
	build := func(x []float64) (*basebody.Skeleton, []basebody.Tube, error) {
		l2 := map[string]basebody.V3{}
		for k, v := range lm {
			l2[k] = v
		}
		for k, s := range []string{"L", "R"} {
			w := l2["wrist."+s]
			d := scale3(sub3(l2["handTip."+s], w), x[3])
			// The wrist bends the hand toward the body by x[5], about the axis out of the front.
			a := x[5] * [2]float64{-1, 1}[k]
			d = [3]float64{d[0]*math.Cos(a) - d[1]*math.Sin(a), d[0]*math.Sin(a) + d[1]*math.Cos(a), d[2]}
			l2["handTip."+s] = add3(w, d)
		}
		sk, err := basebody.NewSkeletonWith(l2, basebody.SkeletonOptions{HandTurn: x[4]})
		if err != nil {
			return nil, nil, err
		}
		tubes := basebody.Layout(sk)
		for ti := range tubes {
			t := &tubes[ti]
			if len(t.Stations) != len(meas[ti]) {
				return nil, nil, errors.New("template body: the layout changed under the fit")
			}
			w := 1.0
			switch t.Name {
			case "armL", "armR":
				w = x[0]
			case "legL", "legR":
				w = x[1]
			case basebody.TubeNeck:
				w = x[2]
			}
			for si := range t.Stations {
				s := &t.Stations[si]
				m := meas[ti][si]
				if !m.ok {
					continue
				}
				// The section's half extent across the view, an ellipse's, is the measured half width, its depth kept in proportion.
				ratio := s.B / s.A
				pu, pv := dot3(s.U, m.across), dot3(s.V, m.across)
				s.A = m.half * w / math.Max(math.Sqrt(pu*pu+ratio*ratio*pv*pv), 0.3)
				s.B = s.A * ratio
				s.C = add3(s.C, m.offset)
			}
		}
		for ti := range tubes {
			t := &tubes[ti]
			if t.Name != "armL" && t.Name != "armR" {
				continue
			}
			// A forearm tapers from its middle to the wrist, whatever a bracelet or a cuff made of the concept's width there; the wrist's ring carries on from the forearm's last one.
			for i := 1; i < len(t.Stations); i++ {
				a, b := &t.Stations[i-1], &t.Stations[i]
				if b.Bone == a.Bone && strings.HasSuffix(b.Bone, "LowerArm") && b.T >= 0.5 {
					b.A, b.B = math.Min(b.A, a.A), math.Min(b.B, a.B)
				}
				if b.Bone != a.Bone && strings.HasSuffix(a.Bone, "LowerArm") {
					b.A, b.B = 0.94*a.A, 0.94*a.B
					// The palm narrows from the wrist without a ledge.
					if i+1 < len(t.Stations) {
						n := &t.Stations[i+1]
						n.A, n.B = math.Max(n.A, 0.9*b.A), math.Max(n.B, 0.75*b.B)
					}
					break
				}
			}
		}
		return sk, tubes, nil
	}
	score := func(x []float64) (float64, [2]float64) {
		_, tubes, err := build(x)
		if err != nil {
			return math.Inf(1), [2]float64{}
		}
		body, err := basebody.Build(tubes)
		if err != nil {
			return math.Inf(1), [2]float64{}
		}
		var ious [2]float64
		for vi, p := range prep {
			r := p.cover.clone()
			r.drawBody(body, nil)
			ious[vi] = mediacore.CompareMasks(r.skin(top), p.ref, 1).IoU
		}
		return 2 - ious[0] - ious[1], ious
	}
	start := []float64{1, 1, 1, 1, basebody.HandTurn, 0}
	_, s0 := score(start)
	rep.StartFront, rep.StartBack = round4Topo(s0[0]), round4Topo(s0[1])
	x := start
	if o.Fit != nil {
		lo := []float64{0.8, 0.8, 0.8, 0.9, 0, -0.3}
		hi := []float64{1.2, 1.2, 1.3, 1.15, 1.4, 0.8}
		step := []float64{0.08, 0.08, 0.1, 0.05, 0.3, 0.15}
		x = o.Fit(func(v []float64) float64 {
			rep.Evals++
			c, _ := score(v)
			return c
		}, start, lo, hi, step)
	}
	rep.Params = make([]float64, len(x))
	for k, v := range x {
		rep.Params[k] = round4Topo(v)
	}
	sk, tubes, err := build(x)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return sk, tubes, rep, views, nil
}

// bodySkinIoU is each view's visible skin IoU of the finished model, its body less covered quads, what is left of its parts and the outfit's triangles, at the concept's full resolution, and each view's overlay of the two: grey where both show skin, red where only the model does and blue where only the concept does.
func bodySkinIoU(views []*conceptView, parts []mvPart, body *basebody.Body, covered []bool, top float64, outfit [][3][3]float64) ([2]float64, [2]image.Image) {
	var out [2]float64
	var over [2]image.Image
	for vi, cv := range views {
		r := newBodyRaster(cv.fr, cv.w, cv.h, 1)
		r.drawParts(parts, true)
		for _, t := range outfit {
			r.tri(t[0], t[1], t[2], rasterCover)
		}
		r.drawBody(body, covered)
		model, ref := r.skin(top), below(cv.skin, cv.fr, 1, top)
		c := mediacore.CompareMasks(model, ref, 8)
		out[vi] = round4Topo(c.IoU)
		over[vi] = mediacore.DrawSilhouetteOverlay(cv.img, cv.img.Bounds(), model, ref, c)
	}
	return out, over
}
