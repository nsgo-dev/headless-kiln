package scene

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// VRMShapeNames are the morph targets the vrm preset set adds, under the names of VRM 1.0's preset expressions they drive.
var VRMShapeNames = []string{
	"blink", "blinkLeft", "blinkRight",
	"happy", "angry", "sad", "relaxed", "surprised",
	"aa", "ih", "ou", "ee", "oh",
	"lookUp", "lookDown", "lookLeft", "lookRight",
}

// FaceFeature is a painted eye or mouth a face preset found, as the box about its centre in metres at rest, seen from the front.
type FaceFeature struct {
	Center    [2]float64 `json:"center"`
	HalfWidth float64    `json:"halfWidth"`
	// HalfHeight is half the painted feature's height; a mouth painted as a line has almost none.
	HalfHeight float64 `json:"halfHeight"`
	// Measured is false for a mouth placed by the eyes' spacing, when no painted mouth stood out of the skin.
	Measured bool `json:"measured"`
}

// PaintedFace is where the vrm preset found the face in the base colour texture: its skin colour, the eyes and the mouth.
type PaintedFace struct {
	// Skin is the face's base colour as sRGB "#rrggbb", lighting baked in.
	Skin      string      `json:"skin"`
	EyeLeft   FaceFeature `json:"eyeLeft"`
	EyeRight  FaceFeature `json:"eyeRight"`
	Mouth     FaceFeature `json:"mouth"`
	PixelSize float64     `json:"pixelSize"`
}

// faceRaster is the head seen from the front, orthographic along -Z: for each pixel the nearest surface's depth and base colour, which is what a generated character's painted face shows.
type faceRaster struct {
	x0, y0, px float64 // world x of column 0's left edge, world y of row 0's top edge, pixel edge
	w, h       int
	head       int // the rows down to the neck, which detect looks in
	depth      []float64
	col        [][3]float64 // sRGB in 0..1
	nrm        [][3]float64 // the nearest triangle's unit normal, facing +Z
}

func (r *faceRaster) at(x, y float64) (int, bool) {
	i := int(math.Floor((x - r.x0) / r.px))
	j := int(math.Floor((r.y0 - y) / r.px))
	if i < 0 || j < 0 || i >= r.w || j >= r.h {
		return 0, false
	}
	return j*r.w + i, true
}

func (r *faceRaster) world(i, j float64) (x, y float64) {
	return r.x0 + (i+0.5)*r.px, r.y0 - (j+0.5)*r.px
}

// headFrame is the vertical span and centre line of the head: the neck joint up to the top of the model above it.
type headFrame struct {
	cx, neck, top float64
}

// skinJointWorld returns the rest world position of the first skin joint named name.
func skinJointWorld(b *scenemodel.Built, name string) (math3d.Vec3, bool) {
	for _, sk := range b.Skins {
		for _, j := range sk.Joints {
			if j != nil && j.Name == name {
				return j.WorldMatrix().TransformPoint(math3d.Vec3{}), true
			}
		}
	}
	return math3d.Vec3{}, false
}

// paintedHead returns the head's frame: from the Head and Neck joints of a humanoid rig when b has them, the top being the highest vertex above the neck within a head's reach of the centre line, or else from the face findFace finds.
func paintedHead(b *scenemodel.Built, world [][][3]float64) (headFrame, error) {
	head, okH := skinJointWorld(b, "Head")
	neck, okN := skinJointWorld(b, "Neck")
	if okH && okN && head.Y > neck.Y {
		f := headFrame{cx: float64(head.X), neck: float64(neck.Y), top: float64(head.Y)}
		reach := 2.5 * (float64(head.Y) - float64(neck.Y))
		for _, part := range world {
			for _, p := range part {
				if p[1] > f.top && math.Abs(p[0]-f.cx) < reach && math.Abs(p[2]-float64(head.Z)) < reach {
					f.top = p[1]
				}
			}
		}
		return f, nil
	}
	ff, err := findFace(b)
	if err != nil {
		return headFrame{}, err
	}
	if ff.fwd < 0 {
		return headFrame{}, errors.New("the face looks toward -Z; the vrm preset needs a character facing +Z, as kiln rig writes it")
	}
	return headFrame{cx: ff.cx, neck: ff.chin - 0.15*ff.h, top: ff.top}, nil
}

// rasterBelow is how far below the neck, as a share of the head's height, rasterHead draws: a chin, and a mouth opened on it, can hang below the joint at the head's base, and the decal reads its depths there; detect looks only above it.
const rasterBelow = 0.2

// rasterHead draws every visible triangle within the head's box, and rasterBelow under it, from the front into a raster about 360 pixels tall over the head, keeping the nearest surface.
func rasterHead(b *scenemodel.Built, hf headFrame, world [][][3]float64, parts []drawablePart) *faceRaster {
	hgt := hf.top - hf.neck
	r := &faceRaster{px: hgt / 360}
	half := 0.75 * hgt
	r.x0, r.y0 = hf.cx-half, hf.top
	r.w, r.h, r.head = int(math.Ceil(2*half/r.px)), int(math.Ceil((1+rasterBelow)*hgt/r.px)), int(math.Ceil(hgt/r.px))
	r.depth = make([]float64, r.w*r.h)
	r.col = make([][3]float64, r.w*r.h)
	r.nrm = make([][3]float64, r.w*r.h)
	for i := range r.depth {
		r.depth[i] = math.Inf(-1)
	}
	for k, dp := range parts {
		p := &dp.d.Parts[dp.pi]
		w := world[k]
		var img image.Image
		if t := p.Material.BaseColorTexture; t != nil && t.Image != nil && len(p.Mesh.UVs) == len(w) {
			img = t.Image
		}
		bc := p.Material.BaseColor
		factor := [3]float64{linearToSRGB(float64(bc.X)), linearToSRGB(float64(bc.Y)), linearToSRGB(float64(bc.Z))}
		sample := func(uv math3d.Vec2) [3]float64 {
			if img == nil {
				return factor
			}
			bd := img.Bounds()
			u, v := float64(uv.X), float64(uv.Y)
			u -= math.Floor(u)
			v -= math.Floor(v)
			x := bd.Min.X + min(int(u*float64(bd.Dx())), bd.Dx()-1)
			y := bd.Min.Y + min(int(v*float64(bd.Dy())), bd.Dy()-1)
			cr, cg, cb, _ := img.At(x, y).RGBA()
			return [3]float64{float64(cr) / 65535 * factor[0], float64(cg) / 65535 * factor[1], float64(cb) / 65535 * factor[2]}
		}
		tri := func(a, bb, c int) {
			pa, pb, pc := w[a], w[bb], w[c]
			if max(pa[1], pb[1], pc[1]) < hf.neck-rasterBelow*hgt || min(pa[1], pb[1], pc[1]) > hf.top {
				return
			}
			ax, ay := (pa[0]-r.x0)/r.px, (r.y0-pa[1])/r.px
			bx, by := (pb[0]-r.x0)/r.px, (r.y0-pb[1])/r.px
			cx, cy := (pc[0]-r.x0)/r.px, (r.y0-pc[1])/r.px
			area := (bx-ax)*(cy-ay) - (cx-ax)*(by-ay)
			if math.Abs(area) < 1e-12 {
				return
			}
			e1, e2 := [3]float64{pb[0] - pa[0], pb[1] - pa[1], pb[2] - pa[2]}, [3]float64{pc[0] - pa[0], pc[1] - pa[1], pc[2] - pa[2]}
			n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
			if n[2] < 0 {
				n = [3]float64{-n[0], -n[1], -n[2]}
			}
			if l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); l > 0 {
				n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
			}
			i0, i1 := max(0, int(math.Floor(min(ax, bx, cx)))), min(r.w-1, int(math.Ceil(max(ax, bx, cx))))
			j0, j1 := max(0, int(math.Floor(min(ay, by, cy)))), min(r.h-1, int(math.Ceil(max(ay, by, cy))))
			for j := j0; j <= j1; j++ {
				for i := i0; i <= i1; i++ {
					x, y := float64(i)+0.5, float64(j)+0.5
					l1 := ((bx-x)*(cy-y) - (cx-x)*(by-y)) / area
					l2 := ((cx-x)*(ay-y) - (ax-x)*(cy-y)) / area
					l3 := 1 - l1 - l2
					if l1 < 0 || l2 < 0 || l3 < 0 {
						continue
					}
					z := l1*pa[2] + l2*pb[2] + l3*pc[2]
					at := j*r.w + i
					if z <= r.depth[at] {
						continue
					}
					r.depth[at] = z
					r.nrm[at] = n
					if img == nil {
						r.col[at] = factor
						continue
					}
					ua, ub, uc := p.Mesh.UVs[a], p.Mesh.UVs[bb], p.Mesh.UVs[c]
					uv := math3d.Vec2{X: float32(l1)*ua.X + float32(l2)*ub.X + float32(l3)*uc.X, Y: float32(l1)*ua.Y + float32(l2)*ub.Y + float32(l3)*uc.Y}
					r.col[at] = sample(uv)
				}
			}
		}
		idx := p.Mesh.Indices
		if len(idx) >= 3 {
			for t := 0; t+2 < len(idx); t += 3 {
				if int(max(idx[t], idx[t+1], idx[t+2])) < len(w) {
					tri(int(idx[t]), int(idx[t+1]), int(idx[t+2]))
				}
			}
		} else {
			for t := 0; t+2 < len(w); t += 3 {
				tri(t, t+1, t+2)
			}
		}
	}
	return r
}

func luma(c [3]float64) float64 { return 0.299*c[0] + 0.587*c[1] + 0.114*c[2] }

// chroma is a colour's hue and saturation without its brightness, which baked lighting changes across a face.
func chroma(c [3]float64) [2]float64 {
	s := c[0] + c[1] + c[2]
	if s <= 1e-6 {
		return [2]float64{1.0 / 3, 1.0 / 3}
	}
	return [2]float64{c[0] / s, c[1] / s}
}

// paintedFeatures is what detect found in a raster.
type paintedFeatures struct {
	skin        [3]float64
	bright      []bool
	face        []bool // the pixels the shapes may move: the face's skin and the features painted on it, grown by a few pixels
	surface     []bool // the face's skin and its features alone, not grown onto the hair beside them
	eyes        [2]featureBox
	seen        [2]featureBox // the eyes as found, before either took the other's mirrored corners
	mouth       featureBox
	mouthPlaced bool
}

// featureBox is a feature's box in raster pixels.
type featureBox struct{ i0, j0, i1, j1 int }

func (b featureBox) center() (float64, float64) {
	return float64(b.i0+b.i1+1) / 2, float64(b.j0+b.j1+1) / 2
}

// components labels the 8-connected components of set, returning each one's pixels.
func components(w, h int, set []bool) [][]int {
	seen := make([]bool, len(set))
	var out [][]int
	stack := []int{}
	for s := range set {
		if !set[s] || seen[s] {
			continue
		}
		seen[s] = true
		stack = append(stack[:0], s)
		var comp []int
		for len(stack) > 0 {
			p := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, p)
			pi, pj := p%w, p/w
			for dj := -1; dj <= 1; dj++ {
				for di := -1; di <= 1; di++ {
					i, j := pi+di, pj+dj
					if i < 0 || j < 0 || i >= w || j >= h {
						continue
					}
					q := j*w + i
					if set[q] && !seen[q] {
						seen[q] = true
						stack = append(stack, q)
					}
				}
			}
		}
		out = append(out, comp)
	}
	return out
}

// dilate grows set by r pixels (a square of side 2r+1).
func dilate(w, h int, set []bool, r int) []bool {
	tmp := make([]bool, len(set))
	for j := range h {
		for i := range w {
			for d := -r; d <= r && !tmp[j*w+i]; d++ {
				if x := i + d; x >= 0 && x < w && set[j*w+x] {
					tmp[j*w+i] = true
				}
			}
		}
	}
	out := make([]bool, len(set))
	for j := range h {
		for i := range w {
			for d := -r; d <= r && !out[j*w+i]; d++ {
				if y := j + d; y >= 0 && y < h && tmp[y*w+i] {
					out[j*w+i] = true
				}
			}
		}
	}
	return out
}

func boxOf(w int, comp []int) featureBox {
	b := featureBox{i0: math.MaxInt, j0: math.MaxInt, i1: -1, j1: -1}
	for _, p := range comp {
		i, j := p%w, p/w
		b.i0, b.j0, b.i1, b.j1 = min(b.i0, i), min(b.j0, j), max(b.i1, i), max(b.j1, j)
	}
	return b
}

// detect finds the face on r: the skin is the colour of most of the warm, bright pixels on the head's centre line below its middle, its extent the connected skin through that line; the eyes are the pair of dark or saturated marks on the skin, level and either side of the centre line, with the most area; the mouth the widest mark below them on the centre line.
func (r *faceRaster) detect() (*paintedFeatures, error) {
	n := r.w * r.h
	// Skin candidates near the centre line, between the neck and two thirds up the head.
	var cands [][3]float64
	ci := r.w / 2
	for j := r.head / 3; j < r.head*9/10; j++ {
		for i := ci - r.w/8; i <= ci+r.w/8; i++ {
			at := j*r.w + i
			if math.IsInf(r.depth[at], -1) {
				continue
			}
			c := r.col[at]
			if c[0] > c[1] && c[1] > c[2]*0.92 && c[0]-c[2] > 0.06 && luma(c) > 0.3 {
				cands = append(cands, c)
			}
		}
	}
	if len(cands) < 20 {
		return nil, errors.New("no skin-coloured surface on the front of the head; the vrm preset reads a face painted into the base colour texture")
	}
	var skin [3]float64
	for a := range 3 {
		vals := make([]float64, len(cands))
		for k, c := range cands {
			vals[k] = c[a]
		}
		slices.Sort(vals)
		skin[a] = vals[len(vals)/2]
	}
	sc, sl := chroma(skin), luma(skin)
	isSkin := make([]bool, n)
	for at := range n {
		if math.IsInf(r.depth[at], -1) {
			continue
		}
		c := r.col[at]
		k := chroma(c)
		l := luma(c)
		isSkin[at] = math.Hypot(k[0]-sc[0], k[1]-sc[1]) < 0.035 && l > 0.55*sl && l < 1.6*sl
	}
	// The face is the skin component with the most pixels on the centre line, above the neck.
	headSkin := slices.Clone(isSkin)
	clear(headSkin[r.head*r.w:])
	var face []int
	best := 0
	for _, comp := range components(r.w, r.h, headSkin) {
		onLine := 0
		for _, p := range comp {
			if i := p % r.w; i >= ci-2 && i <= ci+2 {
				onLine++
			}
		}
		if onLine > best {
			best, face = onLine, comp
		}
	}
	if len(face) == 0 {
		return nil, errors.New("no skin on the head's centre line")
	}
	inFace := make([]bool, n)
	lo, hi := make([]int, r.h), make([]int, r.h)
	for j := range r.h {
		lo[j], hi[j] = r.w, -1
	}
	top, bottom := r.h, -1
	for _, p := range face {
		inFace[p] = true
		i, j := p%r.w, p/r.w
		lo[j], hi[j] = min(lo[j], i), max(hi[j], i)
		top, bottom = min(top, j), max(bottom, j)
	}
	// Marks: pixels across the face's rows, not skin, dark against the skin or far more saturated.
	satOf := func(c [3]float64) float64 {
		mx := max(c[0], c[1], c[2])
		if mx <= 0 {
			return 0
		}
		return (mx - min(c[0], c[1], c[2])) / mx
	}
	ss := satOf(skin)
	mark := make([]bool, n)
	for j := top; j <= bottom; j++ {
		for i := lo[j] + 1; i < hi[j]; i++ {
			at := j*r.w + i
			if isSkin[at] || math.IsInf(r.depth[at], -1) {
				continue
			}
			c := r.col[at]
			if luma(c) < 0.62*sl || satOf(c) > ss+0.25 {
				mark[at] = true
			}
		}
	}
	marks := components(r.w, r.h, dilate(r.w, r.h, mark, 1))
	type cand struct {
		b    featureBox
		area int
	}
	var cs []cand
	minArea := max(6, (bottom-top)*(bottom-top)/4000)
	for _, comp := range marks {
		b := boxOf(r.w, comp)
		if len(comp) < minArea || b.j0 <= top+1 {
			// Too small to be an eye, or running into the hair line, as bangs over the forehead do.
			continue
		}
		cs = append(cs, cand{b, len(comp)})
	}
	// An eye's lashes and iris are often apart, the eye white between them: join marks of about the same width stacked over each other, closer than a third of their width. A brow above is narrower or further.
	for merged := true; merged; {
		merged = false
		for a := 0; a < len(cs) && !merged; a++ {
			for c := a + 1; c < len(cs) && !merged; c++ {
				ba, bc := cs[a].b, cs[c].b
				overlap := min(ba.i1, bc.i1) - max(ba.i0, bc.i0)
				narrow, wide := min(ba.i1-ba.i0, bc.i1-bc.i0), max(ba.i1-ba.i0, bc.i1-bc.i0)
				gap := max(ba.j0, bc.j0) - min(ba.j1, bc.j1)
				if overlap < narrow/2 || 2*narrow < wide || 3*gap > wide {
					continue
				}
				cs[a] = cand{featureBox{min(ba.i0, bc.i0), min(ba.j0, bc.j0), max(ba.i1, bc.i1), max(ba.j1, bc.j1)}, cs[a].area + cs[c].area}
				cs = slices.Delete(cs, c, c+1)
				merged = true
			}
		}
	}
	pf := &paintedFeatures{skin: skin}
	bestScore := -1.0
	for a := range cs {
		for c := range cs {
			ea, eb := cs[a], cs[c]
			ax, ay := ea.b.center()
			bx, by := eb.b.center()
			if !(ax < float64(ci) && bx > float64(ci)) {
				continue
			}
			ha, hb := float64(ea.b.j1-ea.b.j0+1), float64(eb.b.j1-eb.b.j0+1)
			if math.Abs(ay-by) > 0.4*max(ha, hb) {
				continue
			}
			ratio := float64(max(ea.area, eb.area)) / float64(min(ea.area, eb.area))
			if ratio > 3 {
				continue
			}
			// Level, balanced about the centre line, and in the upper part of the face.
			mid := (ax + bx) / 2
			if math.Abs(mid-float64(ci)) > 0.25*(bx-ax) || (ay+by)/2 > float64(top)+0.8*float64(bottom-top) {
				continue
			}
			score := float64(min(ea.area, eb.area)) / ratio
			if score > bestScore {
				bestScore = score
				pf.eyes = [2]featureBox{ea.b, eb.b}
			}
		}
	}
	if bestScore < 0 {
		return nil, errors.New("found no pair of painted eyes on the face")
	}
	// The eye white in a lid's shadow has the skin's hue; the eye runs to the lit skin around it.
	bright := make([]bool, n)
	for at := range n {
		bright[at] = isSkin[at] && luma(r.col[at]) > 0.8*sl
	}
	pf.bright = bright
	// The dark marks are the lashes and the iris's dark rim; the eye is everything off the skin joined to them below, within an eye's usual proportions.
	for k, e := range pf.eyes {
		pf.eyes[k] = r.growEye(e, mark, bright)
	}
	pf.seen = pf.eyes
	// A face is drawn symmetric; whichever side a corner was lost on, to hair or shading, the other eye's mirror restores it. The inner corners, which nothing hides, set the midline.
	{
		e0, e1 := pf.eyes[0], pf.eyes[1]
		m2 := e0.i1 + e1.i0
		pf.eyes[0] = featureBox{min(e0.i0, m2-e1.i1), min(e0.j0, e1.j0), e0.i1, max(e0.j1, e1.j1)}
		pf.eyes[1] = featureBox{e1.i0, min(e0.j0, e1.j0), max(e1.i1, m2-e0.i0), max(e0.j1, e1.j1)}
	}
	// eyes[0] is the character's right eye (-X), eyes[1] its left.
	rx, ry := pf.eyes[0].center()
	lx, ly := pf.eyes[1].center()
	spacing := lx - rx
	eyeBottom := max(pf.eyes[0].j1, pf.eyes[1].j1)
	midX, eyeY := (rx+lx)/2, (ry+ly)/2
	// The mouth: below the eyes by at least a quarter of their spacing, near the centre line, the widest mark that is wider than tall. A generated face often draws it as a faint line, so a mark is any pixel darker or redder than the skin a few pixels above and below it.
	mouthMark := make([]bool, n)
	j0 := eyeBottom + int(0.25*spacing)
	j1 := min(bottom-1, eyeBottom+int(1.2*spacing))
	const reach = 6
	for j := j0; j <= j1; j++ {
		for i := int(midX - 0.4*spacing); i <= int(midX+0.4*spacing); i++ {
			if i < 0 || i >= r.w {
				continue
			}
			at := j*r.w + i
			if math.IsInf(r.depth[at], -1) || !(i > lo[j] && i < hi[j]) {
				continue
			}
			var around [3]float64
			cnt := 0.0
			for d := 2; d <= reach; d++ {
				for _, y := range [2]int{j - d, j + d} {
					if y < 0 || y >= r.h || math.IsInf(r.depth[y*r.w+i], -1) {
						continue
					}
					c := r.col[y*r.w+i]
					for a := range 3 {
						around[a] += c[a]
					}
					cnt++
				}
			}
			if cnt == 0 {
				continue
			}
			for a := range 3 {
				around[a] /= cnt
			}
			c := r.col[at]
			red := (c[0] - c[1]) - (around[0] - around[1])
			if luma(around)-luma(c) > 0.03 || red > 0.04 {
				mouthMark[at] = true
			}
		}
	}
	bestW := 0
	// A faint line breaks into dashes; join those along the row.
	joined := slices.Clone(mouthMark)
	gap := max(2, int(0.1*spacing))
	for j := j0; j <= j1; j++ {
		last := -1
		for i := range r.w {
			if !mouthMark[j*r.w+i] {
				continue
			}
			if last >= 0 && i-last <= gap {
				for x := last + 1; x < i; x++ {
					joined[j*r.w+x] = true
				}
			}
			last = i
		}
	}
	for _, comp := range components(r.w, r.h, joined) {
		b := boxOf(r.w, comp)
		wd, ht := b.i1-b.i0+1, b.j1-b.j0+1
		cx, _ := b.center()
		if wd < int(0.1*spacing) || wd < 3*ht || math.Abs(cx-midX) > 0.15*spacing {
			continue
		}
		if wd > bestW {
			bestW, pf.mouth = wd, b
		}
	}
	if bestW > 0 && bestW < int(0.3*spacing) {
		// The ends of a faint line fade into the skin; a mouth is at least about a third of the eyes' spacing wide.
		half := int(0.15 * spacing)
		c := (pf.mouth.i0 + pf.mouth.i1) / 2
		pf.mouth.i0, pf.mouth.i1 = c-half, c+half
	}
	if bestW == 0 {
		// Anime proportions: the mouth sits about half the eyes' spacing below them, a third of it wide.
		pf.mouthPlaced = true
		my := eyeY + 0.55*spacing
		pf.mouth = featureBox{i0: int(midX - 0.17*spacing), i1: int(midX + 0.17*spacing), j0: int(my), j1: int(my) + 1}
	}
	region := make([]bool, n)
	for _, p := range face {
		region[p] = true
	}
	for at := range n {
		if mark[at] || mouthMark[at] {
			region[at] = true
		}
	}
	pf.face = dilate(r.w, r.h, region, 3)
	// Below the neck only the decal's depths read the raster; the skin there is the chin's surface.
	for at := r.head * r.w; at < n; at++ {
		region[at] = isSkin[at]
	}
	pf.surface = region
	return pf, nil
}

// paintedFace is the frame the vrm preset's shapes work in: the raster to gate them to the face's front surface, and the features in metres.
type paintedFace struct {
	r         *faceRaster
	face      []bool
	surface   []bool    // the face's own pixels, which decal depths are read from
	soft      []float64 // gate weight per pixel
	bright    []bool    // lit skin
	skinColor [3]float64
	restDepth float64 // the face's depth between the eyes
	lift      float64 // how far the decal stands off the face
	reach     int     // a few millimetres in pixels, the step faceDepth looks beside the face in
	tol       float64
	eyes      [2]feature // [0] the character's right eye, at -X; [1] its left
	// contour is each eye's painted top and bottom, in metres, at each of a lid's columns, and the frontmost depth of the eye's pixels between them, the modelled lashes or the eye's rim; top and bottom meet where no eye is painted, under hair at its corner.
	contour      [2][lidCols + 1][3]float64
	mouth        feature
	report       PaintedFace
	mouthPlaced  bool
	centerX, top float64
}

// feature is an eye or the mouth in metres: centre and half extents.
type feature struct{ cx, cy, hw, hh float64 }

func (r *faceRaster) feature(b featureBox) feature {
	x0, y0 := r.world(float64(b.i0)-0.5, float64(b.j0)-0.5)
	x1, y1 := r.world(float64(b.i1)+0.5, float64(b.j1)+0.5)
	return feature{cx: (x0 + x1) / 2, cy: (y0 + y1) / 2, hw: (x1 - x0) / 2, hh: (y0 - y1) / 2}
}

// findPaintedFace finds the face painted on the head of b, a character standing along +Y and facing +Z.
func findPaintedFace(b *scenemodel.Built) (*paintedFace, error) {
	parts := visibleDrawableParts(b)
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	world := make([][][3]float64, len(parts))
	for k, dp := range parts {
		p := &dp.d.Parts[dp.pi]
		m := restVertexMatrices(dp.d, p, jms)
		w := make([][3]float64, len(p.Mesh.Positions))
		for v, pos := range p.Mesh.Positions {
			q := m(v).TransformPoint(pos)
			w[v] = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
		}
		world[k] = w
	}
	hf, err := paintedHead(b, world)
	if err != nil {
		return nil, err
	}
	r := rasterHead(b, hf, world, parts)
	pf, err := r.detect()
	if err != nil {
		return nil, err
	}
	hgt := hf.top - hf.neck
	f := &paintedFace{r: r, face: pf.face, surface: pf.surface, bright: pf.bright, skinColor: pf.skin, tol: max(3*r.px, 0.004*hgt), lift: max(2*r.px, 0.004*hgt), reach: max(2, int(0.012*hgt/r.px)), mouthPlaced: pf.mouthPlaced, centerX: hf.cx, top: hf.top}
	f.soft = softMask(r.w, r.h, pf.face, 8)
	f.eyes[0], f.eyes[1] = r.feature(pf.eyes[0]), r.feature(pf.eyes[1])
	for k := range f.eyes {
		f.contour[k] = f.eyeContour(f.eyes[k], r.feature(pf.seen[k]))
	}
	if at, ok := r.at(hf.cx, (f.eyes[0].cy+f.eyes[1].cy)/2); ok && !math.IsInf(r.depth[at], -1) {
		f.restDepth = r.depth[at]
	}
	f.mouth = r.feature(pf.mouth)
	if f.mouth.hh < r.px {
		f.mouth.hh = r.px
	}
	rd := func(x float64) float64 { return math.Round(x*1e5) / 1e5 }
	ff := func(e feature, measured bool) FaceFeature {
		return FaceFeature{Center: [2]float64{rd(e.cx), rd(e.cy)}, HalfWidth: rd(e.hw), HalfHeight: rd(e.hh), Measured: measured}
	}
	f.report = PaintedFace{
		Skin:      fmt.Sprintf("#%02x%02x%02x", int(pf.skin[0]*255+0.5), int(pf.skin[1]*255+0.5), int(pf.skin[2]*255+0.5)),
		EyeRight:  ff(f.eyes[0], true),
		EyeLeft:   ff(f.eyes[1], true),
		Mouth:     ff(f.mouth, !pf.mouthPlaced),
		PixelSize: rd(r.px),
	}
	return f, nil
}

// gate weighs how much the face's movements move a vertex at p: fully on the face's front surface, fading out toward the hair, the neck and whatever else borders the face, and for points behind the surface, so no triangle joins a moved vertex to a still one.
func (f *paintedFace) gate(p [3]float64) float64 {
	at, ok := f.r.at(p[0], p[1])
	if !ok || f.soft[at] == 0 {
		return 0
	}
	return f.soft[at] * (1 - smoothstep(f.tol, 3*f.tol, f.r.depth[at]-p[2]))
}

// softMask returns, for each pixel of set, smoothstep over the first reach pixels of its chamfer distance from the pixels outside set.
func softMask(w, h int, set []bool, reach float64) []float64 {
	d := make([]float64, len(set))
	for at := range d {
		if set[at] {
			d[at] = math.Inf(1)
		}
	}
	relax := func(at, i, j int) {
		if i < 0 || j < 0 || i >= w || j >= h {
			d[at] = 0
			return
		}
		q := j*w + i
		di := float64((at%w-i)*(at%w-i) + (at/w-j)*(at/w-j))
		d[at] = min(d[at], d[q]+math.Sqrt(di))
	}
	for j := range h {
		for i := range w {
			at := j*w + i
			if d[at] == 0 {
				continue
			}
			relax(at, i-1, j)
			relax(at, i, j-1)
			relax(at, i-1, j-1)
			relax(at, i+1, j-1)
		}
	}
	for j := h - 1; j >= 0; j-- {
		for i := w - 1; i >= 0; i-- {
			at := j*w + i
			if d[at] == 0 {
				continue
			}
			relax(at, i+1, j)
			relax(at, i, j+1)
			relax(at, i+1, j+1)
			relax(at, i-1, j+1)
		}
	}
	for at := range d {
		d[at] = smoothstep(0, reach, d[at])
	}
	return d
}

// faceOp is one movement in the face's plane: the offset (x, y) in metres of a point at (x, y).
type faceOp func(x, y float64) (dx, dy float64)

// shape returns the displacement field of ops, weighted by gate.
func (f *paintedFace) shape(ops ...faceOp) func(p [3]float64) [3]float64 {
	return func(p [3]float64) [3]float64 {
		if len(ops) == 0 {
			return [3]float64{}
		}
		g := f.gate(p)
		if g == 0 {
			return [3]float64{}
		}
		var dx, dy float64
		for _, op := range ops {
			a, b := op(p[0], p[1])
			dx += a
			dy += b
		}
		return [3]float64{g * dx, g * dy, 0}
	}
}

// widenEye raises the upper lid of e by k of its height, the eye's paint stretching with it.
func widenEye(e feature, k float64) faceOp {
	return func(x, y float64) (float64, float64) {
		wx := 1 - smoothstep(1, 1.4, math.Abs((x-e.cx)/e.hw))
		bot, top := e.cy-e.hh, e.cy+e.hh
		switch {
		case wx == 0 || y < bot:
			return 0, 0
		case y <= top:
			return 0, wx * k * (y - bot)
		default:
			return 0, wx * k * 2 * e.hh * (1 - smoothstep(0, 1.6*e.hh, y-top))
		}
	}
}

// lookEye moves the inside of e, the iris, by (dx, dy) half extents, the rim of the eye staying put.
func lookEye(e feature, dx, dy float64) faceOp {
	return func(x, y float64) (float64, float64) {
		u, v := (x-e.cx)/e.hw, (y-e.cy)/e.hh
		q := 1 - (u*u + v*v)
		if q <= 0 {
			return 0, 0
		}
		w := q * q
		return w * dx * e.hw, w * dy * e.hh
	}
}

// brow moves the brow above e up by inner and outer half heights of the eye, at its end toward the nose and away from it; right says e is the character's right eye, whose inner end is toward +X.
func brow(e feature, inner, outer float64, right bool) faceOp {
	return func(x, y float64) (float64, float64) {
		u := (x - e.cx) / e.hw
		wx := 1 - smoothstep(1.1, 1.6, math.Abs(u))
		c := e.cy + 2.1*e.hh
		q := (y - c) / (1.5 * e.hh)
		if wx == 0 || q*q >= 1 {
			return 0, 0
		}
		wy := (1 - q*q) * (1 - q*q)
		s := u
		if !right {
			s = -u
		}
		fi := math.Min(math.Max((1+s)/2, 0), 1)
		return 0, wx * wy * (inner*fi + outer*(1-fi)) * e.hh
	}
}

// mouthCorners lifts the corners of mouth m by lift of its half width (lowers them when negative), the cheeks beside them following.
func mouthCorners(m feature, lift float64) faceOp {
	return func(x, y float64) (float64, float64) {
		u := (x - m.cx) / m.hw
		if math.Abs(u) >= 1.8 {
			return 0, 0
		}
		wy := 1 - smoothstep(0, 2*m.hh+0.8*m.hw, math.Abs(y-m.cy))
		fade := 1 - smoothstep(1.2, 1.8, math.Abs(u))
		return 0, lift * m.hw * smoothstep(0.2, 1, math.Abs(u)) * wy * fade
	}
}

// A painted eye or mouth has no lids or lips to move, so the vrm preset adds a decal mesh in front of the face, folded away to nothing at rest: per eye an upper lid of the skin above the eye, ending in a line of the lashes' colour, and a lower lid of the skin below it, which close over the eye; and a mouth opening, dark with a tongue, that the visemes open.

const (
	lidCols, lidRows     = 20, 6
	mouthCols, mouthRows = 14, 6
)

// lidRowT is how far down each row of a lid lies from its fixed edge to its moving edge; the last two rows, close together, draw the lash line.
var lidRowT = [lidRows + 1]float64{0, 0.2, 0.4, 0.6, 0.78, 0.9, 1}

// lidState is how far an eye's lids have closed: close of the way to the line they meet on, at a fraction at of the way up the eye, bowed up at its middle by arc half heights of the eye (down when negative), each measured down the lid's own column.
type lidState struct{ close, at, arc float64 }

// mouthState is how far the mouth decal is open: its upper and lower edges up and down from the painted line by up and down of the mouth's half width at the middle, its width scaled by width and its corners lifted by lift half widths.
type mouthState struct{ up, down, width, lift float64 }

// decalState places every decal vertex.
type decalState struct {
	lids  [2]lidState
	mouth mouthState
}

// eyeContour measures eye e's painted top and bottom down each column of a lid: the highest and lowest pixels off the lit skin, the lashes, white and iris, within seen, the part of the eye found unhidden, where lit skin closes them above and below. A column outside it or not closed, where hair hides the eye's corner and e takes the corner from the other eye's mirror, takes the height of the nearest column inside with no extent, so a lid there neither shows nor closes over the hair.
func (f *paintedFace) eyeContour(e, seen feature) [lidCols + 1][3]float64 {
	var out [lidCols + 1][3]float64
	found := make([]bool, lidCols+1)
	for c := range out {
		x := e.cx + (-1+2*float64(c)/lidCols)*e.hw
		if math.Abs(x-seen.cx) > seen.hw {
			continue
		}
		top, bottom, front, n := math.Inf(-1), math.Inf(1), math.Inf(-1), 0
		for y := e.cy - e.hh; y <= e.cy+e.hh; y += f.r.px {
			at, ok := f.r.at(x, y)
			if !ok || f.bright[at] || math.IsInf(f.r.depth[at], -1) {
				continue
			}
			top, bottom, front, n = max(top, y), min(bottom, y), max(front, f.r.depth[at]), n+1
		}
		// The lit skin of the lids closes an eye's column above and below; hair over a corner, and the shadow beside it, runs on past them.
		lit := func(from, dir float64) bool {
			for d := f.r.px; d <= 0.4*e.hh; d += f.r.px {
				if at, ok := f.r.at(x, from+dir*d); ok && f.bright[at] {
					return true
				}
			}
			return false
		}
		if n >= 3 && lit(top, 1) && lit(bottom, -1) {
			out[c], found[c] = [3]float64{top + f.r.px/2, bottom - f.r.px/2, front}, true
		}
	}
	for c := range out {
		if found[c] {
			continue
		}
		best := -1
		for d := 1; d <= lidCols && best < 0; d++ {
			for _, n := range []int{c - d, c + d} {
				if n >= 0 && n <= lidCols && found[n] && best < 0 {
					best = n
				}
			}
		}
		mid := e.cy
		if best >= 0 {
			mid = (out[best][0] + out[best][1]) / 2
		}
		out[c] = [3]float64{mid, mid, math.Inf(-1)}
	}
	// Smooth the contour along the lid so a stray lash or a pixel of shading does not notch it.
	for range 2 {
		prev := out
		for c := range out {
			l, r := prev[max(0, c-1)], prev[min(lidCols, c+1)]
			for a := range 2 {
				out[c][a] = (l[a] + 2*prev[c][a] + r[a]) / 4
			}
			out[c][2] = prev[c][2]
		}
	}
	return out
}

// eyeTop and eyeBottom are eye k's upper and lower contour at a lid's column c.
func (f *paintedFace) eyeTop(k, c int) float64    { return f.contour[k][c][0] }
func (f *paintedFace) eyeBottom(k, c int) float64 { return f.contour[k][c][1] }

// decalXY returns the decal's vertices in the face's plane in state st.
func (f *paintedFace) decalXY(st decalState) [][2]float64 {
	var out [][2]float64
	for k, e := range f.eyes {
		ls := st.lids[k]
		for _, upper := range []bool{true, false} {
			for r := range lidRows + 1 {
				t := lidRowT[r]
				for c := range lidCols + 1 {
					u := -1 + 2*float64(c)/lidCols
					x := e.cx + u*e.hw
					top, bottom := f.eyeTop(k, c), f.eyeBottom(k, c)
					h := top - bottom
					line := bottom + ls.at*h + ls.arc*h/2*(1-u*u)
					from := top
					if !upper {
						from = bottom
					}
					edge := from + ls.close*(line-from)
					out = append(out, [2]float64{x, from + t*(edge-from)})
				}
			}
		}
	}
	m, ms := f.mouth, st.mouth
	width := ms.width
	if width == 0 {
		width = 1
	}
	for r := range mouthRows + 1 {
		t := -1 + 2*float64(r)/mouthRows
		for c := range mouthCols + 1 {
			s := -1 + 2*float64(c)/mouthCols
			open := ms.down
			if t > 0 {
				open = ms.up
			}
			y := m.cy + ms.lift*m.hw*s*s + t*open*m.hw*math.Sqrt(max(0, 1-s*s))
			out = append(out, [2]float64{m.cx + s*m.hw*width, y})
		}
	}
	return out
}

// decalTriangles returns the decal's triangles, facing +Z.
func decalTriangles() []uint32 {
	var idx []uint32
	grid := func(base, cols, rows int, flip bool) {
		for r := range rows {
			for c := range cols {
				a := uint32(base + r*(cols+1) + c)
				b, d, e := a+1, a+uint32(cols+1), a+uint32(cols+2)
				if flip {
					idx = append(idx, a, b, d, b, e, d)
				} else {
					idx = append(idx, a, d, b, b, d, e)
				}
			}
		}
	}
	lid := (lidCols + 1) * (lidRows + 1)
	for k := range 2 {
		// An upper lid's rows run down the face, a lower lid's and the mouth's up it.
		grid(2*k*lid, lidCols, lidRows, false)
		grid((2*k+1)*lid, lidCols, lidRows, true)
	}
	grid(4*lid, mouthCols, mouthRows, true)
	return idx
}

// faceDepth is the depth of the face's own surface at (x, y): the mean depth of the face's pixels in the smallest square about it that holds any, up to depthReach reaches across, so a point in a hole of the raster or beside the face, under hair at an eye's corner, takes the surface's depth next to it; restDepth, between the eyes, when there are none. The face's mask grown onto the hair beside it, or the nearest depth about the point on a cheek turning away, would lift the decal off the face.
func (f *paintedFace) faceDepth(x, y float64) float64 {
	at, ok := f.r.at(x, y)
	if !ok {
		return f.restDepth
	}
	ci, cj := at%f.r.w, at/f.r.w
	for rad := 0; rad <= depthReach*f.reach; rad++ {
		sum, n := 0.0, 0
		for dj := -rad; dj <= rad; dj++ {
			for di := -rad; di <= rad; di++ {
				i, j := ci+di, cj+dj
				if i < 0 || j < 0 || i >= f.r.w || j >= f.r.h {
					continue
				}
				if q := j*f.r.w + i; f.surface[q] && !math.IsInf(f.r.depth[q], -1) {
					sum, n = sum+f.r.depth[q], n+1
				}
			}
		}
		if n > 0 {
			return sum / float64(n)
		}
	}
	return f.restDepth
}

// depthReach is how many reaches faceDepth looks for the face's surface beside a point off it.
const depthReach = 4

// faceNormal is the mean normal of the face's surface within rad metres of (x, y), +Z where none of the face is.
func (f *paintedFace) faceNormal(x, y, rad float64) math3d.Vec3 {
	var sum [3]float64
	reach := int(math.Ceil(rad / f.r.px))
	if at, ok := f.r.at(x, y); ok {
		ci, cj := at%f.r.w, at/f.r.w
		for dj := -reach; dj <= reach; dj++ {
			for di := -reach; di <= reach; di++ {
				i, j := ci+di, cj+dj
				if i < 0 || j < 0 || i >= f.r.w || j >= f.r.h || di*di+dj*dj > reach*reach {
					continue
				}
				if q := j*f.r.w + i; f.face[q] {
					for a := range 3 {
						sum[a] += f.r.nrm[q][a]
					}
				}
			}
		}
	}
	n := math3d.Vec3{X: float32(sum[0]), Y: float32(sum[1]), Z: float32(sum[2])}
	if n.Len() < 1e-9 {
		return math3d.Vec3{Z: 1}
	}
	return n.Norm()
}

// decalNormals returns each decal vertex's normal: a lid's that of the skin just beyond the eye's edge it hangs from, down its whole column, so a closed lid takes the light as the face around the eye does, not as the painted eye's own hollow or modelled lashes; the mouth's that of the face it covers when open.
func (f *paintedFace) decalNormals() []math3d.Vec3 {
	var out []math3d.Vec3
	for k, e := range f.eyes {
		rad := 0.25 * e.hh
		for _, upper := range []bool{true, false} {
			col := make([]math3d.Vec3, lidCols+1)
			for c := range col {
				u := -1 + 2*float64(c)/lidCols
				y := f.eyeTop(k, c) + 1.4*rad
				if !upper {
					y = f.eyeBottom(k, c) - 1.4*rad
				}
				col[c] = f.faceNormal(e.cx+u*e.hw, y, rad)
			}
			for range lidRows + 1 {
				out = append(out, col...)
			}
		}
	}
	lid := (lidCols + 1) * (lidRows + 1)
	open := f.decalXY(decalState{mouth: mouthState{0.3, 0.5, 1, 0}})
	for _, p := range open[4*lid:] {
		out = append(out, f.faceNormal(p[0], p[1], 0.15*f.mouth.hw))
	}
	return out
}

// lidSkin returns, for each column of a lid over eye k, the colour of the lit skin beside the eye there: the median by brightness of the lit skin pixels in a band an eye's height deep above it (dir 1) or below it (dir -1), smoothed along the lid; fallback where there is none.
func (f *paintedFace) lidSkin(k int, dir float64, fallback [3]float64) [][3]float64 {
	e := f.eyes[k]
	out := make([][3]float64, lidCols+1)
	for c := range out {
		u := -1 + 2*float64(c)/lidCols
		x := e.cx + u*e.hw
		edge := f.eyeTop(k, c)
		if dir < 0 {
			edge = f.eyeBottom(k, c)
		}
		var cols [][3]float64
		for d := 0.1 * e.hh; d <= 1.2*e.hh; d += f.r.px {
			if at, ok := f.r.at(x, edge+dir*d); ok && f.bright[at] {
				cols = append(cols, f.r.col[at])
			}
		}
		if len(cols) == 0 {
			out[c] = fallback
			continue
		}
		slices.SortFunc(cols, func(a, b [3]float64) int { return cmpFloat(luma(a), luma(b)) })
		out[c] = cols[len(cols)/2]
	}
	for range 2 {
		prev := slices.Clone(out)
		for c := range out {
			l, r := prev[max(0, c-1)], prev[min(len(prev)-1, c+1)]
			for a := range 3 {
				out[c][a] = (l[a] + 2*prev[c][a] + r[a]) / 4
			}
		}
	}
	return out
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// lashColor is the darkest colour along the top of eye e, the painted upper lashes.
func (f *paintedFace) lashColor(e feature) [3]float64 {
	best, bl := [3]float64{0.1, 0.07, 0.08}, math.Inf(1)
	for u := -0.6; u <= 0.6; u += 0.05 {
		for v := 0.4; v <= 1.0; v += 0.05 {
			at, ok := f.r.at(e.cx+u*e.hw, e.cy+v*e.hh)
			if !ok || math.IsInf(f.r.depth[at], -1) {
				continue
			}
			if l := luma(f.r.col[at]); l < bl {
				best, bl = f.r.col[at], l
			}
		}
	}
	return best
}

// decalColors returns the sRGB colour of each decal vertex: lids in the skin beside the eye, their moving edge in the lashes' colour, and the mouth dark inside with a tongue toward its lower lip.
func (f *paintedFace) decalColors() [][3]float64 {
	var out [][3]float64
	for k, e := range f.eyes {
		lash := f.lashColor(e)
		for _, upper := range []bool{true, false} {
			dir := 1.0
			if !upper {
				dir = -1
			}
			skins := f.lidSkin(k, dir, f.skinColor)
			for r := range lidRows + 1 {
				for c := range lidCols + 1 {
					skin := skins[c]
					col := skin
					if r >= lidRows-1 {
						// The lash line; the lower lid's edge only darkens it.
						mix := 1.0
						if !upper {
							mix = 0.5
						}
						for a := range 3 {
							col[a] = skin[a] + mix*(lash[a]-skin[a])
						}
					}
					out = append(out, col)
				}
			}
		}
	}
	inside, tongue, lip := [3]float64{0.32, 0.11, 0.14}, [3]float64{0.80, 0.42, 0.46}, [3]float64{0.22, 0.07, 0.09}
	for r := range mouthRows + 1 {
		t := -1 + 2*float64(r)/mouthRows
		for c := range mouthCols + 1 {
			col := inside
			if t < -0.3 {
				col = tongue
			}
			if r == 0 || r == mouthRows || c == 0 || c == mouthCols {
				col = lip
			}
			out = append(out, col)
		}
	}
	return out
}

// decalTexture lays the decal's vertex colours out as a texture, one texel per vertex in a block per lid and one for the mouth, each ringed by a copy of its edge texels, and returns it with each vertex's UV at its texel's centre. Linear filtering then blends the texels across a triangle as vertex colours would, and the decal draws from a base colour texture, which every renderer of the material reads, VRM's MToon included; MToon ignores vertex colours.
func decalTexture(cols [][3]float64) (*image.NRGBA, []math3d.Vec2) {
	blocks := [][2]int{{lidCols + 1, lidRows + 1}, {lidCols + 1, lidRows + 1}, {lidCols + 1, lidRows + 1}, {lidCols + 1, lidRows + 1}, {mouthCols + 1, mouthRows + 1}}
	w, h := 0, 0
	for _, b := range blocks {
		w, h = max(w, b[0]+2), h+b[1]+2
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	uvs := make([]math3d.Vec2, 0, len(cols))
	v, y0 := 0, 0
	for _, b := range blocks {
		for r := -1; r <= b[1]; r++ {
			for c := -1; c <= b[0]; c++ {
				col := cols[v+min(max(r, 0), b[1]-1)*b[0]+min(max(c, 0), b[0]-1)]
				img.SetNRGBA(c+1, y0+r+1, color.NRGBA{R: unit8(col[0]), G: unit8(col[1]), B: unit8(col[2]), A: 255})
			}
		}
		for r := range b[1] {
			for c := range b[0] {
				uvs = append(uvs, math3d.Vec2{X: float32(float64(c+1)+0.5) / float32(w), Y: float32(float64(y0+r+1)+0.5) / float32(h)})
			}
		}
		v += b[0] * b[1]
		y0 += b[1] + 2
	}
	return img, uvs
}

func unit8(x float64) uint8 { return uint8(math.Round(255 * min(1, max(0, x)))) }

// decalWorld places the decal's vertices of st in the world, each lift in front of the face's surface where it lies. A lid spans the eye between the skin above and below it, as a closed lid does, rising over the eye's frontmost pixels, modelled lashes or a rim standing out of the face, within a third of the eye's height of its fixed edge so they do not poke through it.
func (f *paintedFace) decalWorld(st decalState) [][3]float64 {
	xy := f.decalXY(st)
	out := make([][3]float64, len(xy))
	i := 0
	for k, e := range f.eyes {
		for _, upper := range []bool{true, false} {
			for range lidRows + 1 {
				for c := range lidCols + 1 {
					p := xy[i]
					x := e.cx + (-1+2*float64(c)/lidCols)*e.hw
					top, bottom, front := f.eyeTop(k, c), f.eyeBottom(k, c), f.contour[k][c][2]
					zt, zb := f.faceDepth(x, top+2*f.r.px), f.faceDepth(x, bottom-2*f.r.px)
					z, s := zt, 0.0
					if h := top - bottom; h > f.r.px {
						a := min(1, max(0, (p[1]-bottom)/h))
						z = zb + a*(zt-zb)
						s = 1 - a
						if !upper {
							s = a
						}
					}
					if front > z {
						z += (front - z) * smoothstep(0, 0.35, s)
					}
					out[i] = [3]float64{p[0], p[1], z + f.lift}
					i++
				}
			}
		}
	}
	for ; i < len(xy); i++ {
		out[i] = [3]float64{xy[i][0], xy[i][1], f.faceDepth(xy[i][0], xy[i][1]) + f.lift}
	}
	return out
}

// faceDecalsName names the decal mesh's node and material.
const faceDecalsName = "FaceDecals"

// addDecals adds the decal mesh, folded away at rest, to b as a drawable of its own, skinned whole to the Head joint when the face is skinned, and returns its part.
func (f *paintedFace) addDecals(b *scenemodel.Built) (*scenemodel.Part, error) {
	var body *scenemodel.Drawable
	head := -1
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if body == nil {
			body = d
		}
		if d.Skin != nil {
			for ji, j := range d.Skin.Joints {
				if j != nil && j.Name == "Head" {
					body, head = d, ji
					break
				}
			}
		}
		if head >= 0 {
			break
		}
	}
	if body == nil {
		return nil, errors.New("the model has no visible mesh")
	}
	name := faceDecalsName
	taken := map[string]bool{}
	for _, d := range b.Drawables {
		if d != nil && d.Node != nil {
			taken[d.Node.Name] = true
		}
	}
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s%d", faceDecalsName, i)
	}
	parent := body.Node.Parent()
	if parent == nil {
		parent = body.Node
	}
	node := scene3d.NewNode(name)
	if err := parent.AddChild(node); err != nil {
		return nil, err
	}
	toBind := node.WorldMatrix()
	var skin *scenemodel.PartSkin
	if head >= 0 {
		toBind = body.Skin.Joints[head].WorldMatrix()
		if head < len(body.Skin.InverseBind) {
			toBind = toBind.Mul(body.Skin.InverseBind[head])
		}
	}
	inv, ok := toBind.Inverse()
	if !ok {
		return nil, errors.New("the head's rest transform is singular")
	}
	rest := f.decalWorld(decalState{})
	mesh := render3d.Mesh{Indices: decalTriangles()}
	normals := f.decalNormals()
	for v, p := range rest {
		mesh.Positions = append(mesh.Positions, inv.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}))
		n, _ := normalToWorld(inv, normals[v])
		mesh.Normals = append(mesh.Normals, n)
	}
	if head >= 0 {
		skin = &scenemodel.PartSkin{Joints: make([][4]uint16, len(rest)), Weights: make([]math3d.Vec4, len(rest))}
		for v := range rest {
			skin.Joints[v] = [4]uint16{uint16(head)}
			skin.Weights[v] = math3d.Vec4{X: 1}
		}
	}
	var meshID, matID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			meshID, matID = max(meshID, p.MeshID), max(matID, p.MaterialID)
			for _, l := range p.LODs {
				meshID = max(meshID, l.MeshID)
			}
		}
	}
	img, uvs := decalTexture(f.decalColors())
	mesh.UVs = uvs
	tex := &scenemodel.Texture{Name: name + "_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp()}
	part := scenemodel.Part{
		Mesh: mesh, MeshID: meshID + 1, MaterialID: matID + 1, Skin: skin,
		Material: scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: tex, Roughness: 1, DoubleSided: true},
	}
	d := &scenemodel.Drawable{Node: node, Object: body.Object, Parts: []scenemodel.Part{part}}
	if head >= 0 {
		d.Skin = body.Skin
	}
	b.Drawables = append(b.Drawables, d)
	b.Meshes++
	b.Materials++
	return &d.Parts[0], nil
}

// expression is one of the vrm preset's shapes: movements of the face and the state of the decal.
type expression struct {
	ops   []faceOp
	decal decalState
}

// vrmShapes adds the decal to b and returns the vrm preset's shapes on f, under VRMShapeNames.
func (f *paintedFace) vrmShapes(b *scenemodel.Built) ([]ShapeDelta, error) {
	decal, err := f.addDecals(b)
	if err != nil {
		return nil, err
	}
	er, el, m := f.eyes[0], f.eyes[1], f.mouth
	both := func(op func(e feature) faceOp) []faceOp { return []faceOp{op(er), op(el)} }
	brows := func(inner, outer float64) []faceOp {
		return []faceOp{brow(er, inner, outer, true), brow(el, inner, outer, false)}
	}
	lids := func(l lidState) [2]lidState { return [2]lidState{l, l} }
	blink := lidState{1, 0.3, -0.25}
	cat := func(lists ...[]faceOp) []faceOp { return slices.Concat(lists...) }
	exprs := map[string]expression{
		"blink":      {decal: decalState{lids: lids(blink)}},
		"blinkLeft":  {decal: decalState{lids: [2]lidState{1: blink}}},
		"blinkRight": {decal: decalState{lids: [2]lidState{0: blink}}},
		"happy": {ops: cat(brows(0.2, 0.2), []faceOp{mouthCorners(m, 0.25)}),
			decal: decalState{lids: lids(lidState{1, 0.4, 0.5}), mouth: mouthState{0.08, 0.55, 1.05, 0.3}}},
		"angry": {ops: cat(brows(-0.45, 0.1), []faceOp{mouthCorners(m, -0.2)}),
			decal: decalState{lids: lids(lidState{0.35, 0.3, 0}), mouth: mouthState{0.05, 0.14, 0.85, -0.25}}},
		"sad": {ops: cat(brows(0.45, -0.1), []faceOp{mouthCorners(m, -0.25)}),
			decal: decalState{lids: lids(lidState{0.3, 0.3, -0.2}), mouth: mouthState{0.04, 0.1, 0.85, -0.3}}},
		"relaxed": {ops: []faceOp{mouthCorners(m, 0.15)},
			decal: decalState{lids: lids(lidState{0.55, 0.3, -0.15})}},
		"surprised": {ops: cat(both(func(e feature) faceOp { return widenEye(e, 0.08) }), brows(0.5, 0.5)),
			decal: decalState{mouth: mouthState{0.35, 0.45, 0.6, 0}}},
		"aa":        {decal: decalState{mouth: mouthState{0.35, 0.65, 1.0, 0}}},
		"ih":        {decal: decalState{mouth: mouthState{0.12, 0.22, 1.1, 0}}},
		"ou":        {decal: decalState{mouth: mouthState{0.22, 0.32, 0.55, 0}}},
		"ee":        {decal: decalState{mouth: mouthState{0.15, 0.3, 1.15, 0}}},
		"oh":        {decal: decalState{mouth: mouthState{0.3, 0.5, 0.75, 0}}},
		"lookUp":    {ops: both(func(e feature) faceOp { return lookEye(e, 0, 0.22) })},
		"lookDown":  {ops: both(func(e feature) faceOp { return lookEye(e, 0, -0.22) })},
		"lookLeft":  {ops: both(func(e feature) faceOp { return lookEye(e, 0.28, 0) })},
		"lookRight": {ops: both(func(e feature) faceOp { return lookEye(e, -0.28, 0) })},
	}
	rest := f.decalWorld(decalState{})
	out := make([]ShapeDelta, len(VRMShapeNames))
	for i, name := range VRMShapeNames {
		ex := exprs[name]
		moved := f.decalWorld(ex.decal)
		d := make([][3]float64, len(rest))
		for v := range rest {
			d[v] = sub3(moved[v], rest[v])
		}
		out[i] = ShapeDelta{Name: name, Delta: f.shape(ex.ops...), Exact: map[*scenemodel.Part][][3]float64{decal: d}}
	}
	return out, nil
}

// landmarks reports f as FaceLandmarks: the heights of the eyes, the brows above them and the mouth, and the eyes' half span as the face's half width.
func (f *paintedFace) landmarks() *FaceLandmarks {
	rd := func(x float64) float64 { return math.Round(x*1e4) / 1e4 }
	eyes := (f.eyes[0].cy + f.eyes[1].cy) / 2
	hh := max(f.eyes[0].hh, f.eyes[1].hh)
	depth := 0.0
	if at, ok := f.r.at(f.centerX, eyes); ok && !math.IsInf(f.r.depth[at], -1) {
		depth = f.r.depth[at]
	}
	measured := []string{"eyes"}
	if !f.mouthPlaced {
		measured = append(measured, "mouth")
	}
	return &FaceLandmarks{
		Front:     "+z",
		Center:    [3]float64{rd(f.centerX), rd(eyes), rd(depth)},
		Top:       rd(f.top),
		Brows:     rd(eyes + 2.1*hh),
		Eyes:      rd(eyes),
		Mouth:     rd(f.mouth.cy),
		HalfWidth: rd((f.eyes[1].cx + f.eyes[1].hw - f.eyes[0].cx + f.eyes[0].hw) / 2),
		Measured:  measured,
	}
}

// growEye returns the box of the eye whose dark marks, the upper lashes and the iris's rim, lie in b: each column across the middle of the marks runs down from the marks' top through whatever is off the skin, the eye white and the iris, to the skin of the lower lid, and the eye ends at the median run's end. Columns rather than a flood keep out the hair an eye's corner may touch.
func (r *faceRaster) growEye(b featureBox, mark, skin []bool) featureBox {
	wd := b.i1 - b.i0 + 1
	var ends []int
	for i := b.i0 + wd/5; i <= b.i1-wd/5; i++ {
		j := b.j0
		for j <= b.j1 && !mark[j*r.w+i] {
			j++
		}
		if j > b.j1 {
			continue
		}
		limit := min(r.h-1, b.j0+wd)
		for j < limit {
			q := (j+1)*r.w + i
			if skin[q] || math.IsInf(r.depth[q], -1) {
				break
			}
			j++
		}
		ends = append(ends, j)
	}
	out := b
	if len(ends) > 0 {
		slices.Sort(ends)
		out.j1 = max(out.j1, ends[len(ends)/2])
	}
	// Likewise each row across the middle of the eye runs out from its centre through what is off the skin to the skin at the corners, at most a third of the marks' width beyond them.
	ci := (out.i0 + out.i1) / 2
	var lefts, rights []int
	ht := out.j1 - out.j0 + 1
	for j := out.j0 + ht/4; j <= out.j1-ht/4; j++ {
		run := func(step, limit int) int {
			i := ci
			for i != limit {
				q := j*r.w + i + step
				if skin[q] || math.IsInf(r.depth[q], -1) {
					break
				}
				i += step
			}
			return i
		}
		lefts = append(lefts, run(-1, max(1, b.i0-wd/3)))
		rights = append(rights, run(1, min(r.w-2, b.i1+wd/3)))
	}
	if len(lefts) > 0 {
		slices.Sort(lefts)
		slices.Sort(rights)
		// The quartile nearest the centre, since hair or a shadowed cheek beside a corner carries some rows' runs on.
		out.i0 = min(out.i0, lefts[len(lefts)*3/4])
		out.i1 = max(out.i1, rights[len(rights)/4])
	}
	return out
}
