package sceneface

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/toon/scenetoonface"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// A painted eye, brow or mouth has no lids, brow or lips to move, so the vrm preset draws them on a decal mesh lying just in front of the face, blended over it from one texture drawn at about the size a close-up of the face shows it, its lines tapered strokes whose edges the texture smooths. Its pieces draw in this order, each over the ones before:
//
//   - per eye an iris patch, a copy of the painted eye whose middle the look shapes slide and surprised shrinks, its rim held where it is painted;
//   - per eye a brow patch, a copy of the face above the eye whose middle the emotions raise, lower and tilt;
//   - a mouth cover in the colour of the skin around it, hiding what is painted of the mouth;
//   - per eye a lower and an upper lid in the colour of the skin beside the eye, folded away at rest, which close over the whole painted eye, its lashes too;
//   - per eye a lash line along the upper lid's moving edge, folded away at rest;
//   - a mouth opening, dark with a tongue, folded away at rest;
//   - the mouth's line, a small smile at rest that the mouth shapes bend and open.
//
// The patches are drawn from the face itself, so at rest the face looks as painted except for its mouth.

const (
	lidCols, lidRows     = 32, 12
	strokeCols           = 24
	irisCols, irisRows   = 24, 16
	browCols, browRows   = 24, 12
	coverCols, coverRows = 16, 6
	mouthCols, mouthRows = 16, 8
	// lidReach is how far past the eye's corners, in its half widths, a lid may reach, so it covers lashes painted out past the white; each lid reaches only as far as its eye's lashes do (eyeFrame).
	lidReach = 1.25
	// decalTexelsPerHead is how many texels the decal texture gives the head's height: about the pixels a 1200-pixel close-up of the face shows it at. The iris patches, the eyes as a close-up shows them at rest, take decalEyeTexelsPerHead, and the face they copy is drawn at that density too, so the two reads between the face's texture and the screen blur no more of the eyes than the face's texture holds.
	decalTexelsPerHead    = 1440
	decalEyeTexelsPerHead = 2880
	decalPad              = 2
	// smileLift is how far the mouth's corners stand above its middle at rest, in its half widths.
	smileLift = 0.22
)

// lidState is how far an eye's lids have closed: the upper lid close of the way from the painted eye's top to the line the lids meet on, the lower lid lower times that from its bottom, the line lying at a fraction at of the way up the eye, bowed up at its middle by arc half heights of the eye (down when negative) and tilted down toward the nose by tilt half heights. At rest, close 0, both lie folded on their fixed edges past the painted eye.
type lidState struct{ close, lower, at, arc, tilt float64 }

// mouthState is how far the mouth is open: its upper and lower edges up and down from its line by up and down of the mouth's half width at the middle, its width scaled by width and its corners lifted by lift half widths.
type mouthState struct{ up, down, width, lift float64 }

// restMouth is the mouth at rest: closed in a small smile.
var restMouth = mouthState{width: 1, lift: smileLift}

// decalState places every decal vertex.
type decalState struct {
	lids  [2]lidState
	mouth mouthState // the zero value is restMouth
	// look slides eye k's iris by look[k] of its half width across and half height up; iris grows both irises by its share (shrinks when negative).
	look [2][2]float64
	iris float64
	// brows raises eye k's brow at its inner and outer ends by brows[k] of the eye's half height.
	brows [2][2]float64
}

// both gives both eyes the same pair.
func both(v [2]float64) [2][2]float64 { return [2][2]float64{v, v} }

func (st decalState) mouthOr() mouthState {
	if st.mouth == (mouthState{}) {
		return restMouth
	}
	return st.mouth
}

// eyeFrame is an eye's painted outline smoothed: quadratics across it fitted to its painted top and bottom, raised and lowered to hold every painted column.
type eyeFrame struct {
	e          feature
	inner      float64 // +1 when the eye's inner corner is toward +X, as the character's right eye's is
	top, bot   [3]float64
	u0, u1     float64 // the columns the fits are measured over; past them they keep their ends' height
	dTop, dBot float64
	h          float64 // the eye's painted height
	// lidU0 and lidU1 are the lids' ends across the eye, past its corners as far as its lashes are painted.
	lidU0, lidU1 float64
}

// lidU is the lids' column at share t of the way across them.
func (ef *eyeFrame) lidU(t float64) float64 { return ef.lidU0 + t*(ef.lidU1-ef.lidU0) }

// lidFade is how much of a lid is drawn at u: all of it over the painted eye, fading out toward its ends.
func (ef *eyeFrame) lidFade(u float64) float64 {
	end := ef.lidU1
	if u < 0 {
		end, u = -ef.lidU0, -u
	}
	return 1 - sceneproctex.Smoothstep(1+0.25*(end-1), end, u)
}

func (ef *eyeFrame) quad(q [3]float64, u float64) float64 {
	u = min(max(u, ef.u0), ef.u1)
	return q[0] + q[1]*u + q[2]*u*u
}

// top0 and bot0 are the painted eye's top and bottom at u, in half widths across it.
func (ef *eyeFrame) top0(u float64) float64 { return ef.quad(ef.top, u) + ef.dTop }

func (ef *eyeFrame) bot0(u float64) float64 { return ef.quad(ef.bot, u) - ef.dBot }

// hi and lo are the lids' fixed edges, a little beyond the painted eye so a closed lid covers its lashes and rim.
func (ef *eyeFrame) hi(u float64) float64 { return ef.top0(u) + lidMarginUp*ef.e.Hh }

func (ef *eyeFrame) lo(u float64) float64 { return ef.bot0(u) - lidMarginDown*ef.e.Hh }

// lidMarginUp and lidMarginDown are how far past the painted eye, in its half heights, the upper and lower lids reach; the outer half of each fades into the face.
const lidMarginUp, lidMarginDown = 0.4, 0.3

// line is where the lids of ls meet at u.
func (ef *eyeFrame) Line(u float64, ls lidState) float64 {
	mid := (ef.quad(ef.top, u) + ef.quad(ef.bot, u)) / 2
	y := mid + (ls.at-0.5)*ef.h + ls.arc*ef.h/2*(1-u*u) - ls.tilt*ef.h/2*u*ef.inner
	gap := 0.05 * ef.h
	return min(max(y, ef.lo(u)+gap), ef.hi(u)-gap)
}

// lidEdge is the moving edge of eye's upper (or lower) lid at u in state ls.
func (ef *eyeFrame) lidEdge(u float64, ls lidState, upper bool) float64 {
	if ls.close == 0 {
		if upper {
			return ef.hi(u)
		}
		return ef.lo(u)
	}
	if upper {
		return ef.top0(u) + ls.close*(ef.Line(u, ls)-ef.top0(u))
	}
	return ef.bot0(u) + ls.close*ls.lower*(ef.Line(u, ls)-ef.bot0(u))
}

// fitQuad fits y = a + b u + c u² to the points by least squares, falling back to a line and a constant when they do not fix one.
func fitQuad(us, ys []float64) [3]float64 {
	var s [5]float64
	var t [3]float64
	for i, u := range us {
		p := 1.0
		for k := range 5 {
			s[k] += p
			if k < 3 {
				t[k] += p * ys[i]
			}
			p *= u
		}
	}
	det3 := func(m [3][3]float64) float64 {
		return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
	}
	m := [3][3]float64{{s[0], s[1], s[2]}, {s[1], s[2], s[3]}, {s[2], s[3], s[4]}}
	if d := det3(m); len(us) >= 3 && math.Abs(d) > 1e-12*max(1, s[0]*s[0]*s[0]) {
		var out [3]float64
		for k := range 3 {
			mk := m
			for r := range 3 {
				mk[r][k] = t[r]
			}
			out[k] = det3(mk) / d
		}
		return out
	}
	if d := s[0]*s[2] - s[1]*s[1]; len(us) >= 2 && math.Abs(d) > 1e-12 {
		return [3]float64{(t[0]*s[2] - t[1]*s[1]) / d, (s[0]*t[1] - s[1]*t[0]) / d, 0}
	}
	if s[0] > 0 {
		return [3]float64{t[0] / s[0], 0, 0}
	}
	return [3]float64{}
}

// eyeFrame smooths eye k's measured contour.
func (f *paintedFace) eyeFrame(k int) eyeFrame {
	e := f.Eyes[k]
	ef := eyeFrame{e: e, inner: 1, u0: -1, u1: 1}
	if k == 1 {
		ef.inner = -1
	}
	var us, ts, bs []float64
	dark := 0.6 * luma(f.skinColor)
	for c, ct := range f.contour[k] {
		if math.IsInf(ct[2], -1) {
			continue
		}
		u := -1 + 2*float64(c)/contourCols
		// Lashes are often painted, or modelled, out past the lit skin's edge: the top runs on up through dark pixels a few apart.
		top, x := ct[0], e.Cx+u*e.Hw
		for y, gap := top+f.R.Px, 0; y <= ct[0]+0.8*e.Hh && gap <= 3; y += f.R.Px {
			at, ok := f.R.At(x, y)
			if ok && !math.IsInf(f.R.Depth[at], -1) && lashLike(f.R.col[at], dark) {
				top, gap = y, 0
			} else {
				gap++
			}
		}
		us = append(us, u)
		ts, bs = append(ts, top), append(bs, ct[1])
	}
	if len(us) == 0 {
		us, ts, bs = []float64{0}, []float64{e.Cy + e.Hh}, []float64{e.Cy - e.Hh}
	}
	ef.u0, ef.u1 = slices.Min(us), slices.Max(us)
	ef.top, ef.bot = fitQuad(us, ts), fitQuad(us, bs)
	for i, u := range us {
		ef.dTop = max(ef.dTop, ts[i]-ef.quad(ef.top, u))
		ef.dBot = max(ef.dBot, ef.quad(ef.bot, u)-bs[i])
		ef.h = max(ef.h, ts[i]-bs[i])
	}
	if ef.h < 2*f.R.Px {
		ef.h = 2 * e.Hh
	}
	// The lids reach past each corner over the lashes painted there and a few pixels more, not over the hair or ear beyond.
	step := f.R.Px / e.Hw
	for _, side := range []float64{-1, 1} {
		last := 1.0
		for u := 1.0; u <= lidReach && u-last <= 3*step; u += step {
			x := e.Cx + side*u*e.Hw
			for y := ef.lo(side * u); y <= ef.hi(side*u); y += f.R.Px {
				if at, ok := f.R.At(x, y); ok && !math.IsInf(f.R.Depth[at], -1) && lashLike(f.R.col[at], dark) {
					last = u
					break
				}
			}
		}
		reach := min(max(last+4*step, 1.06), lidReach)
		if side < 0 {
			ef.lidU0 = -reach
		} else {
			ef.lidU1 = reach
		}
	}
	return ef
}

// bump is 1 at 0 falling smoothly to 0 at ±1 and beyond.
func bump(x float64) float64 {
	if q := 1 - x*x; q > 0 {
		return q * q
	}
	return 0
}

// irisWarp is where the look shapes and surprised move a point of eye ef's patch at u across the eye and s up it from its painted bottom (0) to top (1): the middle, the iris, slides and scales as a whole, the rim of the eye and the lashes along its top stay put, and the white between gives.
func irisWarp(ef *eyeFrame, st decalState, k int, u, s, x, y float64) (float64, float64) {
	w := (1 - sceneproctex.Smoothstep(0.5, 1, math.Abs(u))) * sceneproctex.Smoothstep(0, 0.3, s) * (1 - sceneproctex.Smoothstep(0.72, 0.95, s))
	if w == 0 {
		return x, y
	}
	b0, t0 := ef.bot0(u), ef.top0(u)
	yc := (b0 + t0) / 2
	dx := st.look[k][0]*ef.e.Hw + st.iris*(x-ef.e.Cx)
	dy := st.look[k][1]*(t0-b0)/2 + st.iris*(y-yc)
	return x + w*dx, y + w*dy
}

// browBand is the brow patch's span up the face above eye e, and the height its brow is moved about.
func browBand(e feature) (lo, hi, mid float64) {
	return e.Cy + 0.95*e.Hh, e.Cy + 2.75*e.Hh, e.Cy + 1.75*e.Hh
}

// decalPiece is one grid of the decal: cols by rows quads, drawn from texture block, its vertex (c, r) at pos in state st, rows running down the face unless up.
type decalPiece struct {
	cols, rows int
	block      int
	up         bool
	overEye    bool // lies on eyeZ rather than surfZ
	pos        func(st decalState, c, r int) [2]float64
	normal     func(c, r int) math3d.Vec3
}

// decalBlock is a block of the decal texture, w by h texels: texel (i, j) holds px((i+0.5)/w, (j+0.5)/h), sRGB and alpha. x and y place it in the atlas.
type decalBlock struct {
	w, h int
	px   func(pu, pv float64) ([3]float64, float64)
	// on is the point of the face, seen from the front, that texel (pu, pv) lies over once the decal shows it, whose roughness and metalness it takes so it shades as that point does.
	on   func(pu, pv float64) (x, y float64)
	x, y int
}

// decal is the face decal of f: its pieces and texture blocks.
type decal struct {
	f      *paintedFace
	frames [2]eyeFrame
	pieces []decalPiece
	blocks []decalBlock
	fine   *FaceRaster // the face about the eyes, brows and mouth at the decal texture's resolution
	own    []bool      // the pixels of f.r on the face itself: its own material, or paint level with it, not hair in front of it
	lidOwn []bool      // the pixels of f.r the lids may cover (lidSurface)
	// lidStates are, per eye, the closed lids of every expression the decal draws, which the lids' texture is masked for.
	lidStates [2][]lidState
	surfZ     []float64 // the face's depth over f.r, smoothed, holes and hair filled
	eyeZ      []float64 // surfZ risen over the eyes' modelled lashes and rims, which the lids lie on
	// cover is the mouth cover's box, and coverMargin how far its edge fades.
	cover       [4]float64 // x0, y0, x1, y1
	coverMargin float64
	restPos     [][3]float64
}

func (d *decal) vertexCount() int {
	n := 0
	for _, p := range d.pieces {
		n += (p.cols + 1) * (p.rows + 1)
	}
	return n
}

// newDecal lays out f's decal.
func (f *paintedFace) newDecal() *decal {
	d := &decal{f: f}
	for k := range d.frames {
		d.frames[k] = f.eyeFrame(k)
	}
	m := f.Mouth
	tp := f.Hgt / decalTexelsPerHead
	// The mouth cover holds what is painted about the mouth and the smile drawn over it.
	cx0, cx1 := m.Cx-1.05*m.Hw, m.Cx+1.05*m.Hw
	cy0, cy1 := m.Cy-0.15*m.Hw, m.Cy+(smileLift+0.15)*m.Hw
	if mm := f.mouthMarks; mm.i1 >= mm.i0 {
		b := f.R.feature(mm)
		cx0, cx1, cy0, cy1 = min(cx0, b.Cx-b.Hw), max(cx1, b.Cx+b.Hw), min(cy0, b.Cy-b.Hh), max(cy1, b.Cy+b.Hh)
	}
	d.coverMargin = max(3*f.R.Px, 0.3*m.Hw)
	d.cover = [4]float64{cx0 - d.coverMargin, cy0 - d.coverMargin, cx1 + d.coverMargin, cy1 + d.coverMargin}

	// The fine raster spans the eyes, the brows and the mouth cover.
	fx0, fx1, fy0, fy1 := d.cover[0], d.cover[2], d.cover[1], d.cover[3]
	for k, e := range f.Eyes {
		ef := &d.frames[k]
		_, bhi, _ := browBand(e)
		fx0, fx1 = min(fx0, e.Cx-lidReach*1.3*e.Hw), max(fx1, e.Cx+lidReach*1.3*e.Hw)
		fy0 = min(fy0, ef.lo(0)-e.Hh)
		fy1 = max(fy1, bhi+e.Hh)
	}
	etp := f.Hgt / decalEyeTexelsPerHead
	d.fine = NewFaceRaster(fx0, fy1, etp, int(math.Ceil((fx1-fx0)/etp)), int(math.Ceil((fy1-fy0)/etp)))
	d.fine.Draw(f.mesh, fy0-f.Hgt*0.05, fy1+f.Hgt*0.05, true)
	d.own = f.ownSurface(d.frames)
	d.lidOwn = f.lidSurface(d.own, d.frames)
	for _, st := range decalStates() {
		for k, ls := range st.lids {
			if ls.close == 1 {
				d.lidStates[k] = append(d.lidStates[k], ls)
			}
		}
	}
	d.surfZ, d.eyeZ = f.smoothedDepth(d.own, d.frames)

	addBlock := func(b decalBlock) int {
		d.blocks = append(d.blocks, b)
		return len(d.blocks) - 1
	}
	texels := func(metres float64) int { return max(8, int(math.Ceil(metres/tp))) }
	eyeTexels := func(metres float64) int { return max(8, int(math.Ceil(metres/etp))) }

	// Iris patches.
	for k, e := range f.Eyes {
		ef := &d.frames[k]
		at := func(u, s float64) (float64, float64) {
			b0, t0 := ef.bot0(u), ef.top0(u)
			return e.Cx + u*e.Hw, b0 + s*(t0-b0)
		}
		ylo, yhi := math.Inf(1), math.Inf(-1)
		for c := range irisCols + 1 {
			u := -1 + 2*float64(c)/irisCols
			ylo, yhi = min(ylo, ef.bot0(u)), max(yhi, ef.top0(u))
		}
		// The patch's edge fades into the eye painted under it, which it copies, so it leaves no seam.
		fu, fs := patchFeather*f.R.Px/(2*e.Hw), patchFeather*f.R.Px/max(yhi-ylo, f.R.Px)
		blk := addBlock(decalBlock{w: eyeTexels(2 * e.Hw), h: eyeTexels(yhi - ylo), px: func(pu, pv float64) ([3]float64, float64) {
			x, y := at(-1+2*pu, 1-pv)
			return d.fine.colorAt(x, y), d.ownAlpha(x, y) * edgeFade(pu, pv, fu, fs)
		}, on: func(pu, pv float64) (float64, float64) { return at(-1+2*pu, 1-pv) }})
		d.pieces = append(d.pieces, decalPiece{cols: irisCols, rows: irisRows, block: blk,
			pos: func(st decalState, c, r int) [2]float64 {
				u, s := -1+2*float64(c)/irisCols, 1-float64(r)/irisRows
				x, y := at(u, s)
				x, y = irisWarp(ef, st, k, u, s, x, y)
				return [2]float64{x, y}
			},
			normal: func(c, r int) math3d.Vec3 {
				x, y := at(-1+2*float64(c)/irisCols, 1-float64(r)/irisRows)
				return f.FaceNormal(x, y, 2*f.R.Px)
			}})
	}
	// Brow patches.
	for k, e := range f.Eyes {
		ef := &d.frames[k]
		blo, bhi, bmid := browBand(e)
		at := func(u, v float64) (float64, float64) { return e.Cx + 1.5*u*e.Hw, bhi - v*(bhi-blo) }
		fu, fv := patchFeather*f.R.Px/(3*e.Hw), patchFeather*f.R.Px/(bhi-blo)
		blk := addBlock(decalBlock{w: texels(3 * e.Hw), h: texels(bhi - blo), px: func(pu, pv float64) ([3]float64, float64) {
			x, y := at(-1+2*pu, pv)
			return d.fine.colorAt(x, y), d.ownAlpha(x, y) * edgeFade(pu, pv, fu, fv)
		}, on: func(pu, pv float64) (float64, float64) { return at(-1+2*pu, pv) }})
		d.pieces = append(d.pieces, decalPiece{cols: browCols, rows: browRows, block: blk,
			pos: func(st decalState, c, r int) [2]float64 {
				u := -1 + 2*float64(c)/browCols
				x, y := at(u, float64(r)/browRows)
				fi := min(max((1+u*ef.inner)/2, 0), 1)
				lift := (st.brows[k][0]*fi + st.brows[k][1]*(1-fi)) * e.Hh
				w := (1 - sceneproctex.Smoothstep(0.65, 1, math.Abs(u))) * bump((y-bmid)/(0.75*e.Hh))
				return [2]float64{x, y + w*lift}
			},
			normal: func(c, r int) math3d.Vec3 {
				x, y := at(-1+2*float64(c)/browCols, float64(r)/browRows)
				return f.FaceNormal(x, y, 2*f.R.Px)
			}})
	}
	// The mouth cover.
	{
		x0, y0, x1, y1 := d.cover[0], d.cover[1], d.cover[2], d.cover[3]
		above, below := f.skinBeside(x0, x1, y1, 1, 0.5*m.Hw), f.skinBeside(x0, x1, y0, -1, 0.5*m.Hw)
		fx, fy := d.coverMargin/(x1-x0), d.coverMargin/(y1-y0)
		blk := addBlock(decalBlock{w: texels(x1 - x0), h: texels(y1 - y0), px: func(pu, pv float64) ([3]float64, float64) {
			a, b := sampleRow(above, pu), sampleRow(below, pu)
			t := 1 - pv
			a3 := [3]float64{b[0] + t*(a[0]-b[0]), b[1] + t*(a[1]-b[1]), b[2] + t*(a[2]-b[2])}
			return a3, edgeFade(pu, pv, fx, fy)
		}, on: func(pu, pv float64) (float64, float64) { return x0 + pu*(x1-x0), y1 - pv*(y1-y0) }})
		at := func(c, r int) (float64, float64) {
			return x0 + float64(c)/coverCols*(x1-x0), y1 - float64(r)/coverRows*(y1-y0)
		}
		d.pieces = append(d.pieces, decalPiece{cols: coverCols, rows: coverRows, block: blk,
			pos: func(_ decalState, c, r int) [2]float64 {
				x, y := at(c, r)
				return [2]float64{x, y}
			},
			normal: func(c, r int) math3d.Vec3 {
				x, y := at(c, r)
				return f.FaceNormal(x, y, 2*f.R.Px)
			}})
	}
	// Lids, lower before upper so the upper lid's edge lies over the lower's where they meet.
	blink := lidState{close: 1, lower: 1, at: 0.32, arc: -0.3}
	// The closed lids shade from the skin above the eye to the skin below it, so they meet the face at their fixed edges and each other on the line they close on.
	var above, below [2][][3]float64
	for k := range f.Eyes {
		above[k], below[k] = f.lidSkin(&d.frames[k], 1), f.lidSkin(&d.frames[k], -1)
	}
	for _, upper := range []bool{false, true} {
		for k, e := range f.Eyes {
			ef := &d.frames[k]
			margin := 0.5 * lidMarginDown * e.Hh
			if upper {
				margin = 0.35 * lidMarginUp * e.Hh
			}
			// closed is where texel (pu, pv) lies once blink closes the lid.
			closed := func(pu, pv float64) (float64, float64) {
				u := ef.lidU(pu)
				from := ef.lo(u)
				if upper {
					from = ef.hi(u)
				}
				return e.Cx + u*e.Hw, from + pv*(ef.lidEdge(u, blink, upper)-from)
			}
			// The lids hold one colour across each column and the raster's mask, so half the decal's density across and a third down holds both.
			blk := addBlock(decalBlock{w: texels((ef.lidU1 - ef.lidU0) * e.Hw / 2), h: texels((ef.hi(0) - ef.lo(0)) / 3), px: func(pu, pv float64) ([3]float64, float64) {
				u := ef.lidU(pu)
				from := ef.lo(u)
				if upper {
					from = ef.hi(u)
				}
				// The band past the painted eye fades into the face.
				span := math.Abs(from - ef.Line(u, blink))
				fade := min(max(margin/max(span, 1e-9), 0.05), 0.5)
				a := sceneproctex.Smoothstep(0, fade, pv) * ef.lidFade(u)
				// Hair in front of the eye or painted beside it stays in front of the lid wherever any expression takes this texel.
				for _, ls := range d.lidStates[k] {
					a = min(a, d.lidAlpha(e.Cx+u*e.Hw, from+pv*(ef.lidEdge(u, ls, upper)-from)))
				}
				_, y := closed(pu, pv)
				t := min(max((y-ef.lo(u))/(ef.hi(u)-ef.lo(u)), 0), 1)
				return mix3(sampleRow(below[k], pu), sampleRow(above[k], pu), t), a
			}, on: closed})
			d.pieces = append(d.pieces, decalPiece{cols: lidCols, rows: lidRows, block: blk, up: !upper, overEye: true,
				pos: func(st decalState, c, r int) [2]float64 {
					u := ef.lidU(float64(c) / lidCols)
					from := ef.lo(u)
					if upper {
						from = ef.hi(u)
					}
					edge := ef.lidEdge(u, st.lids[k], upper)
					return [2]float64{e.Cx + u*e.Hw, from + float64(r)/lidRows*(edge-from)}
				},
				// A closed lid turns as its colour shades, from the skin above the eye to the skin below it, so it is lit as the face at its edges.
				normal: func(c, r int) math3d.Vec3 {
					pu := float64(c) / lidCols
					u := ef.lidU(pu)
					x, y := closed(pu, float64(r)/lidRows)
					t := float32(min(max((y-ef.lo(u))/(ef.hi(u)-ef.lo(u)), 0), 1))
					up, down := f.FaceNormal(x, ef.hi(u)+0.2*e.Hh, 0.25*e.Hh), f.FaceNormal(x, ef.lo(u)-0.2*e.Hh, 0.25*e.Hh)
					return down.Scale(1 - t).Add(up.Scale(t)).Norm()
				}})
		}
	}
	// Lash lines along the upper lids' edges.
	for k, e := range f.Eyes {
		ef := &d.frames[k]
		lash := f.lashColor(e)
		blk := addBlock(decalBlock{w: 32, h: 16, px: func(pu, pv float64) ([3]float64, float64) {
			u := -1 + 2*pu
			a := strokeAlpha(pv)
			for _, ls := range d.lidStates[k] {
				a = min(a, d.lidAlpha(e.Cx+u*e.Hw, ef.lidEdge(u, ls, true)))
			}
			return lash, a
		}, on: func(pu, _ float64) (float64, float64) {
			u := -1 + 2*pu
			return e.Cx + u*e.Hw, ef.lidEdge(u, blink, true)
		}})
		width := 0.14 * e.Hh
		d.pieces = append(d.pieces, decalPiece{cols: strokeCols, rows: 1, block: blk, overEye: true,
			pos: func(st decalState, c, r int) [2]float64 {
				u := -1 + 2*float64(c)/strokeCols
				ls := st.lids[k]
				outer := (1 - u*ef.inner) / 2
				w := width * min(1, 2.5*ls.close) * math.Sqrt(max(0, 1-u*u)) * (0.7 + 0.5*outer)
				return [2]float64{e.Cx + u*e.Hw, ef.lidEdge(u, ls, true) + (0.5-float64(r))*w}
			},
			normal: func(c, _ int) math3d.Vec3 {
				u := -1 + 2*float64(c)/strokeCols
				return f.FaceNormal(e.Cx+u*e.Hw, ef.hi(u)+0.2*e.Hh, 0.25*e.Hh)
			}})
	}
	// The mouth opening.
	{
		inside, deep, tongue, lip := [3]float64{0.42, 0.14, 0.17}, [3]float64{0.24, 0.06, 0.09}, [3]float64{0.86, 0.47, 0.5}, [3]float64{0.36, 0.12, 0.14}
		blk := addBlock(decalBlock{w: 128, h: 128, px: func(pu, pv float64) ([3]float64, float64) {
			s, t := -1+2*pu, -1+2*pv
			c := mix3(inside, deep, sceneproctex.Smoothstep(-0.6, 0.8, t))
			if dt := math.Hypot(s/0.62, (t+0.95)/0.6); dt < 1.05 {
				c = mix3(c, tongue, 1-sceneproctex.Smoothstep(0.95, 1.05, dt))
			}
			c = mix3(c, lip, sceneproctex.Smoothstep(0.78, 0.92, math.Abs(t)))
			return c, 1
		}, on: func(pu, _ float64) (float64, float64) { return m.Cx + (-1+2*pu)*m.Hw, m.Cy }})
		d.pieces = append(d.pieces, decalPiece{cols: mouthCols, rows: mouthRows, block: blk, up: true,
			pos: func(st decalState, c, r int) [2]float64 {
				ms := st.mouthOr()
				s, t := -1+2*float64(c)/mouthCols, -1+2*float64(r)/mouthRows
				open := ms.down
				if t > 0 {
					open = ms.up
				}
				return [2]float64{m.Cx + s*m.Hw*ms.width, m.Cy + ms.lift*m.Hw*s*s + t*open*m.Hw*math.Sqrt(max(0, 1-s*s))}
			},
			normal: func(c, r int) math3d.Vec3 {
				s, t := -1+2*float64(c)/mouthCols, -1+2*float64(r)/mouthRows
				return f.FaceNormal(m.Cx+s*m.Hw, m.Cy+t*0.4*m.Hw, 0.15*m.Hw)
			}})
	}
	// The mouth's line along the opening's upper edge.
	{
		line := mix3(f.lashColor(f.Eyes[0]), [3]float64{0.66, 0.33, 0.33}, 0.45)
		blk := addBlock(decalBlock{w: 4, h: 16, px: func(_, pv float64) ([3]float64, float64) { return line, strokeAlpha(pv) }, on: func(pu, _ float64) (float64, float64) { return m.Cx + (-1+2*pu)*m.Hw, m.Cy }})
		width := 0.08 * m.Hw
		d.pieces = append(d.pieces, decalPiece{cols: strokeCols, rows: 1, block: blk,
			pos: func(st decalState, c, r int) [2]float64 {
				ms := st.mouthOr()
				s := -1 + 2*float64(c)/strokeCols
				q := math.Sqrt(max(0, 1-s*s))
				w := width * math.Pow(max(0, 1-s*s), 0.35) * min(ms.width, 1.2)
				return [2]float64{m.Cx + s*m.Hw*ms.width, m.Cy + ms.lift*m.Hw*s*s + ms.up*m.Hw*q + (0.5-float64(r))*w}
			},
			normal: func(c, _ int) math3d.Vec3 {
				s := -1 + 2*float64(c)/strokeCols
				return f.FaceNormal(m.Cx+s*m.Hw, m.Cy, 0.15*m.Hw)
			}})
	}
	return d
}

// strokeAlpha is a stroke's coverage across its width: solid in the middle, its edges smoothed over about a texel at the size it is drawn.
func strokeAlpha(v float64) float64 {
	return sceneproctex.Smoothstep(0, 0.3, v) * sceneproctex.Smoothstep(0, 0.3, 1-v)
}

// patchFeather is how many of the face raster's pixels the iris and brow patches fade over at their edges.
const patchFeather = 3

// edgeFade is a block's coverage at (pu, pv), fading to nothing over the outer fu of its width and fv of its height.
func edgeFade(pu, pv, fu, fv float64) float64 {
	return sceneproctex.Smoothstep(0, 1, min(min(pu, 1-pu)/fu, min(pv, 1-pv)/fv, 1))
}

func mix3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1]), a[2] + t*(b[2]-a[2])}
}

// sampleRow returns the colour at p, 0 to 1 along row, blended between its two nearest entries.
func sampleRow(row [][3]float64, p float64) [3]float64 {
	if len(row) == 1 {
		return row[0]
	}
	x := min(max(p, 0), 1) * float64(len(row)-1)
	i := min(int(x), len(row)-2)
	return mix3(row[i], row[i+1], x-float64(i))
}

// ownAlpha is how much of the face itself, not hair in front of it, is at (x, y), blended between the raster's pixels.
func (d *decal) ownAlpha(x, y float64) float64 { return maskAlpha(d.f.R, d.own, x, y) }

// lidAlpha is how much of what the lids may cover is at (x, y), blended between the raster's pixels.
func (d *decal) lidAlpha(x, y float64) float64 { return maskAlpha(d.f.R, d.lidOwn, x, y) }

// maskAlpha is the share of mask's pixels of r at (x, y), blended between the four pixel centres about it.
func maskAlpha(r *FaceRaster, mask []bool, x, y float64) float64 {
	fx, fy := (x-r.X0)/r.Px-0.5, (r.Y0-y)/r.Px-0.5
	i0, j0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(i0), fy-float64(j0)
	a := 0.0
	for dj := range 2 {
		for di := range 2 {
			i, j := i0+di, j0+dj
			if i < 0 || j < 0 || i >= r.W || j >= r.H || !mask[j*r.W+i] {
				continue
			}
			a += (1 - math.Abs(float64(di)-tx)) * (1 - math.Abs(float64(dj)-ty))
		}
	}
	return a
}

// lidSurface marks the pixels of f.r the lids of frames may cover: the whole painted eye; above and below it, of the face's own pixels (own), the skin and the lashes; past its inner corner, between the lids' fixed edges, all of them; past the columns its contour finds at its outer corner, and past that corner, only the lashes and dark paint, so the lids leave the hair the face's material carries beside the eye, the ear and the shaded skin before it as they are.
func (f *paintedFace) lidSurface(own []bool, frames [2]eyeFrame) []bool {
	r := f.R
	out := make([]bool, len(own))
	sc, sl := chroma(f.skinColor), luma(f.skinColor)
	for at := range out {
		if !own[at] {
			continue
		}
		x, y := r.World(float64(at%r.W), float64(at/r.W))
		c := r.col[at]
		k := chroma(c)
		skin := math.Hypot(k[0]-sc[0], k[1]-sc[1]) < 0.04 && luma(c) > 0.5*sl
		lash := lashLike(c, 0.75*sl)
		for i := range frames {
			ef := &frames[i]
			u := (x - ef.e.Cx) / ef.e.Hw
			switch {
			case math.Abs(u) > 1 && math.Abs(u) <= lidReach && u*ef.inner > 0 && y <= ef.hi(u) && y >= ef.lo(u):
				// Past the inner corner lie the eye's white and the skin toward the nose, no hair or ear.
				out[at] = true
			case math.Abs(u) > 1 || (u < ef.u0 || u > ef.u1) && u*ef.inner < 0:
				out[at] = out[at] || lash || math.Abs(u) <= 1 && luma(c) < 0.5*sl
			case y <= ef.top0(u) && y >= ef.bot0(u):
				out[at] = true
			case y <= ef.hi(u) && y >= ef.top0(u) && luma(c) < 0.5*sl:
				// Dark paint just over the eye is its lashes whatever their hue, such as lashes shaded blue.
				out[at] = true
			default:
				out[at] = out[at] || skin || lash
			}
		}
	}
	// A few pixels the lids would leave, closed in by pixels they cover, are flecks of paint, such as a lash's soft edge, not hair in front of the eye: left, they show through a closed lid as dots.
	hole := make([]bool, len(out))
	for at := range hole {
		hole[at] = !out[at]
	}
	fleck := lidFleck * lidFleck * f.reach * f.reach
	for _, comp := range components(r.W, r.H, hole) {
		if len(comp) > fleck || touchesEdge(r, comp) {
			continue
		}
		for _, at := range comp {
			out[at] = true
		}
	}
	return out
}

// lidFleck is how many reaches across, at most, a fleck lidSurface fills is.
const lidFleck = 2

// touchesEdge reports whether any pixel of comp lies on r's border, so it may go on past it.
func touchesEdge(r *FaceRaster, comp []int) bool {
	for _, at := range comp {
		if i, j := at%r.W, at/r.W; i == 0 || j == 0 || i == r.W-1 || j == r.H-1 {
			return true
		}
	}
	return false
}

// ownSurface marks the pixels of f.r on the face itself: those of the part drawn between the eyes, of the face's other pixels those level with that part about them, such as brows a toon split gave the hair's material, the lash-coloured pixels about the eyes of frames, lashes modelled standing out of the face, which a toon split may give the hair's material too, and the other pixels about the eyes level with the face, a sculpt's iris and highlights; hair standing in front of the face is left out. Without a part between the eyes it is the face's surface.
func (f *paintedFace) ownSurface(frames [2]eyeFrame) []bool {
	r := f.R
	own := make([]bool, len(r.Depth))
	fp := int32(-1)
	if at, ok := r.At(f.centerX, (f.Eyes[0].Cy+f.Eyes[1].Cy)/2); ok {
		fp = r.Part[at]
	}
	for at := range own {
		switch {
		case math.IsInf(r.Depth[at], -1):
		case fp < 0:
			own[at] = f.Surface[at]
		case r.Part[at] == fp:
			own[at] = true
		case lashLike(r.col[at], 0.75*luma(f.skinColor)) && inEyeBand(frames, r, at):
			own[at] = true
		case inEyeBand(frames, r, at) && r.Depth[at]-f.faceDepth(r.World(float64(at%r.W), float64(at/r.W))) < f.tol:
			// A sculpt gives each painted material a part of its own, an iris and its highlights among them: they lie on the face about the eye, wider than the reach the face's part is looked for in.
			own[at] = true
		case f.Surface[at]:
			i, j := at%r.W, at/r.W
			sum, n := 0.0, 0
			for dj := -f.reach; dj <= f.reach; dj++ {
				for di := -f.reach; di <= f.reach; di++ {
					ii, jj := i+di, j+dj
					if ii >= 0 && jj >= 0 && ii < r.W && jj < r.H && r.Part[jj*r.W+ii] == fp {
						sum, n = sum+r.Depth[jj*r.W+ii], n+1
					}
				}
			}
			own[at] = n > 0 && r.Depth[at]-sum/float64(n) < f.tol
		}
	}
	return own
}

// skinBeside returns, at 32 columns from x0 to x1, the colour of the lit skin beyond the edge y, up it (dir 1) or down it (dir -1), within band: the median by brightness of the lit skin pixels there, smoothed across; the face's skin colour where there are none.
func (f *paintedFace) skinBeside(x0, x1, y, dir, band float64) [][3]float64 {
	const n = 32
	out := make([][3]float64, n)
	for c := range out {
		x := x0 + (x1-x0)*float64(c)/(n-1)
		var cols [][3]float64
		for d := 0.0; d <= band; d += f.R.Px {
			if at, ok := f.R.At(x, y+dir*d); ok && f.bright[at] {
				cols = append(cols, f.R.col[at])
			}
		}
		if len(cols) == 0 {
			out[c] = f.skinColor
			continue
		}
		out[c] = medianByLuma(cols)
	}
	blurRow(out)
	return out
}

// medianByLuma is the median of cols by brightness.
func medianByLuma(cols [][3]float64) [3]float64 {
	slices.SortFunc(cols, func(a, b [3]float64) int { return CmpFloat(luma(a), luma(b)) })
	return cols[len(cols)/2]
}

// blurRow smooths row in place by three passes of a [1 2 1] filter.
func blurRow(row [][3]float64) {
	n := len(row)
	for range 3 {
		prev := slices.Clone(row)
		for c := range row {
			l, r := prev[max(0, c-1)], prev[min(n-1, c+1)]
			for a := range 3 {
				row[c][a] = (l[a] + 2*prev[c][a] + r[a]) / 4
			}
		}
	}
}

// lidSkin returns, across a lid over the eye of ef, the colour of the lit skin beside the eye: an eye's height above it (dir 1) or below it (dir -1). Each column takes the median of its own and its neighbours' skin, smoothed across, so a strand of hair or a fleck of paint over one column does not streak the lid.
func (f *paintedFace) lidSkin(ef *eyeFrame, dir float64) [][3]float64 {
	e := ef.e
	const n = 25
	cols := make([][3]float64, n)
	for c := range cols {
		u := ef.lidU(float64(c) / (n - 1))
		edge := ef.top0(u)
		if dir < 0 {
			edge = ef.bot0(u)
		}
		row := f.skinBeside(e.Cx+u*e.Hw, e.Cx+u*e.Hw, edge+dir*0.1*e.Hh, dir, 1.1*e.Hh)
		cols[c] = row[0]
	}
	out := make([][3]float64, n)
	for c := range out {
		out[c] = medianByLuma(slices.Clone(cols[max(0, c-2):min(n, c+3)]))
	}
	blurRow(out)
	return out
}

// lashLike reports whether c could be an eye's lashes or line: darker than dark and no bluer than it is red, unlike the shaded blue or grey of hair painted beside the eye.
func lashLike(c [3]float64, dark float64) bool {
	return luma(c) < dark && c[0] >= c[2]
}

// inEyeBand reports whether pixel at of r lies about one of the eyes of frames, between its lids' fixed edges and within a lid's reach of its middle.
func inEyeBand(frames [2]eyeFrame, r *FaceRaster, at int) bool {
	x, y := r.World(float64(at%r.W), float64(at/r.W))
	for k := range frames {
		ef := &frames[k]
		u := (x - ef.e.Cx) / ef.e.Hw
		if math.Abs(u) <= lidReach && y <= ef.hi(u) && y >= ef.lo(u) {
			return true
		}
	}
	return false
}

// smoothedDepth returns the depths the decal lies on, per pixel of f.r: the face's own surface where the raster shows it (own), the surface beside a point elsewhere, as faceDepth finds it, smoothed over a few pixels so the decal does not follow every facet; and the same risen over the eyes of frames.
func (f *paintedFace) smoothedDepth(own []bool, frames [2]eyeFrame) (surf, eye []float64) {
	r := f.R
	out := make([]float64, r.W*r.H)
	i0, j0, i1, j1 := r.W, r.H, -1, -1
	for at, in := range f.face {
		if in {
			i, j := at%r.W, at/r.W
			i0, j0, i1, j1 = min(i0, i), min(j0, j), max(i1, i), max(j1, j)
		}
	}
	for at := range out {
		i, j := at%r.W, at/r.W
		switch {
		case own[at]:
			out[at] = r.Depth[at]
		case i >= i0-8 && i <= i1+8 && j >= j0-8 && j <= j1+8:
			x, y := r.World(float64(i), float64(j))
			out[at] = f.faceDepth(x, y)
		default:
			out[at] = f.RestDepth
		}
	}
	// Over the eyes, where a generated face often models its lashes and the rim of the eye standing out of it, the decal rises over the frontmost surface about each point, so no ridge pokes through a closed lid: over the plane fitted to the surface about it, by as much as anything there stands out of that plane, so a curved face's slope does not lift it too.
	envelope := slices.Clone(out)
	for k, e := range f.Eyes {
		ef := &frames[k]
		for j := range r.H {
			for i := range r.W {
				x, y := r.World(float64(i), float64(j))
				u := (x - e.Cx) / e.Hw
				if math.Abs(u) > lidReach+0.1 || y > ef.hi(u)+0.2*e.Hh || y < ef.lo(u)-0.2*e.Hh {
					continue
				}
				at := j*r.W + i
				if plane, ok := ownPlane(r, own, i, j, 2*f.reach); ok {
					envelope[at] = max(envelope[at], plane.At(0, 0)+plane.rise)
				}
			}
		}
	}
	return blurDepth(r, out), blurDepth(r, envelope)
}

// depthPlane is a plane z = z0 + a·di + b·dj over raster offsets from a pixel, and rise how far the surface it was fitted to stands in front of it at most.
type depthPlane struct{ z0, a, b, rise float64 }

func (p depthPlane) At(di, dj float64) float64 { return p.z0 + p.a*di + p.b*dj }

// ownPlane fits a plane by least squares to the depths of the own pixels of r within reach of (i, j); it is not ok where too few are, or they lie on a line.
func ownPlane(r *FaceRaster, own []bool, i, j, reach int) (depthPlane, bool) {
	var n, sx, sy, sz, sxx, sxy, syy, sxz, syz float64
	for dj := -reach; dj <= reach; dj++ {
		for di := -reach; di <= reach; di++ {
			ii, jj := i+di, j+dj
			if ii < 0 || jj < 0 || ii >= r.W || jj >= r.H || !own[jj*r.W+ii] {
				continue
			}
			x, y, z := float64(di), float64(dj), r.Depth[jj*r.W+ii]
			n, sx, sy, sz = n+1, sx+x, sy+y, sz+z
			sxx, sxy, syy, sxz, syz = sxx+x*x, sxy+x*y, syy+y*y, sxz+x*z, syz+y*z
		}
	}
	if n < 6 {
		return depthPlane{}, false
	}
	// Normal equations about the window's mean.
	mx, my, mz := sx/n, sy/n, sz/n
	cxx, cxy, cyy := sxx/n-mx*mx, sxy/n-mx*my, syy/n-my*my
	cxz, cyz := sxz/n-mx*mz, syz/n-my*mz
	det := cxx*cyy - cxy*cxy
	if det < 1e-9 {
		return depthPlane{}, false
	}
	a, b := (cxz*cyy-cyz*cxy)/det, (cyz*cxx-cxz*cxy)/det
	p := depthPlane{z0: mz - a*mx - b*my, a: a, b: b}
	for dj := -reach; dj <= reach; dj++ {
		for di := -reach; di <= reach; di++ {
			ii, jj := i+di, j+dj
			if ii < 0 || jj < 0 || ii >= r.W || jj >= r.H || !own[jj*r.W+ii] {
				continue
			}
			p.rise = max(p.rise, r.Depth[jj*r.W+ii]-p.At(float64(di), float64(dj)))
		}
	}
	return p, true
}

// blurDepth smooths depths over f.r's grid by two passes of a 3x3 box.
func blurDepth(r *FaceRaster, in []float64) []float64 {
	out := slices.Clone(in)
	for range 2 {
		prev := slices.Clone(out)
		for j := range r.H {
			for i := range r.W {
				sum, n := 0.0, 0
				for dj := -1; dj <= 1; dj++ {
					for di := -1; di <= 1; di++ {
						x, y := i+di, j+dj
						if x >= 0 && y >= 0 && x < r.W && y < r.H {
							sum, n = sum+prev[y*r.W+x], n+1
						}
					}
				}
				out[j*r.W+i] = sum / float64(n)
			}
		}
	}
	return out
}

// surfaceZ is the depth zs holds at (x, y), blended between pixels.
func (d *decal) surfaceZ(zs []float64, x, y float64) float64 {
	r := d.f.R
	fx, fy := (x-r.X0)/r.Px-0.5, (r.Y0-y)/r.Px-0.5
	i0, j0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(i0), fy-float64(j0)
	z := 0.0
	for dj := range 2 {
		for di := range 2 {
			i, j := min(max(i0+di, 0), r.W-1), min(max(j0+dj, 0), r.H-1)
			z += (1 - math.Abs(float64(di)-tx)) * (1 - math.Abs(float64(dj)-ty)) * zs[j*r.W+i]
		}
	}
	return z
}

// world places the decal's vertices of st in the world, f.lift in front of the face where each lies.
func (d *decal) World(st decalState) [][3]float64 {
	out := make([][3]float64, 0, d.vertexCount())
	for _, p := range d.pieces {
		for r := range p.rows + 1 {
			for c := range p.cols + 1 {
				xy := p.pos(st, c, r)
				zs := d.surfZ
				if p.overEye {
					zs = d.eyeZ
				}
				out = append(out, [3]float64{xy[0], xy[1], d.surfaceZ(zs, xy[0], xy[1]) + d.f.lift})
			}
		}
	}
	return out
}

// triangles returns the decal's triangles, facing +Z, piece by piece in drawing order.
func (d *decal) Triangles() []uint32 {
	var idx []uint32
	base := 0
	for _, p := range d.pieces {
		for r := range p.rows {
			for c := range p.cols {
				a := uint32(base + r*(p.cols+1) + c)
				b, dd, e := a+1, a+uint32(p.cols+1), a+uint32(p.cols+2)
				if p.up {
					idx = append(idx, a, b, dd, b, e, dd)
				} else {
					idx = append(idx, a, dd, b, b, dd, e)
				}
			}
		}
		base += (p.cols + 1) * (p.rows + 1)
	}
	return idx
}

func (d *decal) normals() []math3d.Vec3 {
	out := make([]math3d.Vec3, 0, d.vertexCount())
	for _, p := range d.pieces {
		for r := range p.rows + 1 {
			for c := range p.cols + 1 {
				out = append(out, p.normal(c, r))
			}
		}
	}
	return out
}

// texture packs the blocks into one texture, rows of blocks tallest first, each ringed by decalPad texels repeating its edge, and returns it, a metallic-roughness texture laid out alike, roughness in green and metalness in blue, and each vertex's UV.
func (d *decal) Texture() (*image.NRGBA, *image.NRGBA, []math3d.Vec2) {
	order := make([]int, len(d.blocks))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return d.blocks[b].h - d.blocks[a].h })
	width := 256
	for _, b := range d.blocks {
		for width < b.w+2*decalPad {
			width *= 2
		}
	}
	x, y, rowH := 0, 0, 0
	for _, i := range order {
		b := &d.blocks[i]
		bw, bh := b.w+2*decalPad, b.h+2*decalPad
		if x+bw > width {
			x, y, rowH = 0, y+rowH, 0
		}
		b.x, b.y = x, y
		x += bw
		rowH = max(rowH, bh)
	}
	height := 1
	for height < y+rowH {
		height *= 2
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	mr := image.NewNRGBA(image.Rect(0, 0, width, height))
	// Where the face holds no surface, a texel takes the roughness and metalness between the eyes.
	fallback, ok := d.f.R.metalRoughAt(d.f.centerX, (d.f.Eyes[0].Cy+d.f.Eyes[1].Cy)/2)
	if !ok {
		fallback = [2]float64{1, 0}
	}
	for _, b := range d.blocks {
		for j := -decalPad; j < b.h+decalPad; j++ {
			for i := -decalPad; i < b.w+decalPad; i++ {
				ci, cj := min(max(i, 0), b.w-1), min(max(j, 0), b.h-1)
				pu, pv := (float64(ci)+0.5)/float64(b.w), (float64(cj)+0.5)/float64(b.h)
				c, a := b.px(pu, pv)
				img.SetNRGBA(b.x+decalPad+i, b.y+decalPad+j, color.NRGBA{R: scenecore1.Unit8(c[0]), G: scenecore1.Unit8(c[1]), B: scenecore1.Unit8(c[2]), A: scenecore1.Unit8(a)})
				rm, ok := d.fine.metalRoughAt(b.on(pu, pv))
				if !ok {
					rm = fallback
				}
				mr.SetNRGBA(b.x+decalPad+i, b.y+decalPad+j, color.NRGBA{R: 255, G: scenecore1.Unit8(rm[0]), B: scenecore1.Unit8(rm[1]), A: 255})
			}
		}
	}
	uvs := make([]math3d.Vec2, 0, d.vertexCount())
	for _, p := range d.pieces {
		b := d.blocks[p.block]
		for r := range p.rows + 1 {
			for c := range p.cols + 1 {
				u := (float64(b.x+decalPad) + float64(c)/float64(p.cols)*float64(b.w)) / float64(width)
				v := (float64(b.y+decalPad) + float64(r)/float64(p.rows)*float64(b.h)) / float64(height)
				uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
			}
		}
	}
	return img, mr, uvs
}

// isFaceDecalsName reports whether name is one addDecals gives a decal mesh's node: faceDecalsName, with a number when another node had it.
func isFaceDecalsName(name string) bool {
	n, ok := strings.CutPrefix(name, scenecore1.FaceDecalsName)
	if !ok {
		return false
	}
	_, err := strconv.Atoi(n)
	return n == "" || err == nil && n[0] != '+' && n[0] != '-'
}

// addDecals adds decal d, its lids, lash lines and mouth opening folded away at rest, to b as a drawable of its own, skinned whole to the Head joint when the face is skinned, blended over the face in the face's own toon look when it has one, and returns its part.
func (f *paintedFace) addDecals(b *scenemodel.Built, d *decal) (*scenemodel.Part, error) {
	var body *scenemodel.Drawable
	head := -1
	for _, dr := range b.Drawables {
		if dr == nil || dr.Node == nil || !scenecore4.NodeChainVisible(dr.Node) {
			continue
		}
		if body == nil {
			body = dr
		}
		if dr.Skin != nil {
			for ji, j := range dr.Skin.Joints {
				if j != nil && j.Name == "Head" {
					body, head = dr, ji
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
	name := scenecore1.FaceDecalsName
	taken := map[string]bool{}
	for _, dr := range b.Drawables {
		if dr != nil && dr.Node != nil {
			taken[dr.Node.Name] = true
		}
	}
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s%d", scenecore1.FaceDecalsName, i)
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
	rest := d.World(decalState{})
	mesh := render3d.Mesh{Indices: d.Triangles()}
	for v, n := range d.normals() {
		p := rest[v]
		mesh.Positions = append(mesh.Positions, inv.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}))
		nl, _ := scenecore3.NormalToWorld(inv, n)
		mesh.Normals = append(mesh.Normals, nl)
	}
	if head >= 0 {
		skin = &scenemodel.PartSkin{Joints: make([][4]uint16, len(rest)), Weights: make([]math3d.Vec4, len(rest))}
		for v := range rest {
			skin.Joints[v] = [4]uint16{uint16(head)}
			skin.Weights[v] = math3d.Vec4{X: 1}
		}
	}
	var meshID, matID uint32
	for _, dr := range b.Drawables {
		if dr == nil {
			continue
		}
		for _, p := range dr.Parts {
			meshID, matID = max(meshID, p.MeshID), max(matID, p.MaterialID)
			for _, l := range p.LODs {
				meshID = max(meshID, l.MeshID)
			}
		}
	}
	img, mr, uvs := d.Texture()
	fm, hasFace := f.faceMaterial()
	// Over a face shaded from a face shadow map the decal takes a map of its own, read from the face's beneath it, in the left half of textures twice as wide (widenForFaceShadow), so a copied patch falls into shadow with the face around it.
	var shadow *image.Gray
	if fs := fm.Toon.FaceShadow; hasFace && fm.Shading == scenemodel.MaterialToon && fs.Map != nil && fs.Map.Image != nil {
		wide, moved := scenefbx.WidenForFaceShadow([]*image.NRGBA{img, mr}, uvs)
		img, mr, uvs = wide[0], wide[1], moved
		shadow = scenetoonface.FaceShadowFromFace(img.Bounds().Dx(), img.Bounds().Dy(), mesh.Indices, uvs, rest, f.faceShadowSurfaces(fs.Map), scenefbx.ToGray(fs.Map.Image))
	}
	mesh.UVs = uvs
	f.report.DecalTexture = fmt.Sprintf("%dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	tex := &scenemodel.Texture{Name: name + "_baseColor", Image: img, Sampler: render3d.SamplerLinearClamp()}
	// The decal takes the roughness and metalness of the face under each texel too: lit as a plain dielectric over a face that is a little metallic, as a generated model's often is, a copied patch shows lighter than the face around it.
	mrTex := &scenemodel.Texture{Name: name + "_metallicRoughness", Image: mr, Sampler: render3d.SamplerLinearClamp()}
	mat := scenemodel.Material{Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: tex, MetallicRoughnessTexture: mrTex, Roughness: 1, Metallic: 1, DoubleSided: true, AlphaMode: render3d.AlphaBlend}
	// The decal shades as the face it lies on, so a patch of the face copied onto it matches the face around it.
	if hasFace && fm.Shading == scenemodel.MaterialToon {
		l := scenefbx.ToonLookOfMaterial(fm)
		l.Part, l.Outline, l.OutlineMask = "face", nil, nil
		if shadow != nil {
			mat.OcclusionTexture = &scenemodel.Texture{Name: name + "_faceShadow", Image: shadow, Sampler: render3d.SamplerLinearClamp()}
		} else {
			l.FaceShadow = nil
		}
		l.Apply(&mat)
	}
	part := scenemodel.Part{Mesh: mesh, MeshID: meshID + 1, MaterialID: matID + 1, Skin: skin, Material: mat}
	dd := &scenemodel.Drawable{Node: node, Object: body.Object, Parts: []scenemodel.Part{part}}
	if head >= 0 {
		dd.Skin = body.Skin
	}
	b.Drawables = append(b.Drawables, dd)
	b.Meshes++
	b.Materials++
	return &dd.Parts[0], nil
}

// faceShadowSurfaces are the parts of the face that draw with the face shadow map m, at rest.
func (f *paintedFace) faceShadowSurfaces(m *scenemodel.Texture) []scenefbx.FaceShadowSurface {
	var out []scenefbx.FaceShadowSurface
	for k, dp := range f.mesh.Parts {
		p := &dp.D.Parts[dp.Pi]
		if p.Material.Toon.FaceShadow.Map != m || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
			continue
		}
		out = append(out, scenefbx.FaceShadowSurface{World: f.mesh.World[k], Uvs: p.Mesh.UVs, Idx: p.Mesh.Indices})
	}
	return out
}

// faceMaterial is the material of the surface between the eyes.
func (f *paintedFace) faceMaterial() (scenemodel.Material, bool) {
	at, ok := f.R.At(f.centerX, (f.Eyes[0].Cy+f.Eyes[1].Cy)/2)
	if !ok || f.R.Part[at] < 0 {
		return scenemodel.Material{}, false
	}
	dp := f.mesh.Parts[f.R.Part[at]]
	return dp.D.Parts[dp.Pi].Material, true
}

// vrmExpressions are the decal states of the vrm preset's shapes.
func vrmExpressions() map[string]decalState {
	lids := func(l lidState) [2]lidState { return [2]lidState{l, l} }
	blink := lidState{close: 1, lower: 1, at: 0.32, arc: -0.3}
	return map[string]decalState{
		"blink":      {lids: lids(blink)},
		"blinkLeft":  {lids: [2]lidState{1: blink}},
		"blinkRight": {lids: [2]lidState{0: blink}},
		"happy":      {lids: lids(lidState{close: 1, lower: 1, at: 0.42, arc: 0.65}), mouth: mouthState{0.06, 0.5, 1, 0.45}, brows: both([2]float64{0.15, 0.15})},
		"angry":      {lids: lids(lidState{close: 0.3, lower: 0.25, at: 0.45, tilt: 0.8}), mouth: mouthState{0.02, 0.08, 0.8, -0.3}, brows: both([2]float64{-0.45, 0.15})},
		"sad":        {lids: lids(lidState{close: 0.25, at: 0.45, tilt: -0.7}), mouth: mouthState{0.02, 0.06, 0.8, -0.35}, brows: both([2]float64{0.45, -0.15})},
		"relaxed":    {lids: lids(lidState{close: 0.45, lower: 0.2, at: 0.35, arc: -0.2}), mouth: mouthState{0, 0, 1.05, 0.38}},
		"surprised":  {iris: -0.15, brows: both([2]float64{0.5, 0.5}), mouth: mouthState{0.3, 0.4, 0.5, 0}},
		"aa":         {mouth: mouthState{0.35, 0.65, 1, 0}},
		"ih":         {mouth: mouthState{0.12, 0.22, 1.1, 0}},
		"ou":         {mouth: mouthState{0.22, 0.32, 0.55, 0}},
		"ee":         {mouth: mouthState{0.15, 0.3, 1.15, 0.05}},
		"oh":         {mouth: mouthState{0.3, 0.5, 0.75, 0}},
		"lookUp":     {look: both([2]float64{0, 0.22})},
		"lookDown":   {look: both([2]float64{0, -0.22})},
		"lookLeft":   {look: both([2]float64{0.25, 0})},
		"lookRight":  {look: both([2]float64{-0.25, 0})},
	}
}

// arkitDecal is the decal state of ARKit shape name on a painted face, and the side of the mouth it moves: 1 the character's left, -1 its right, 0 both. ok is false for the shapes the decal does not draw, which move only the face.
func arkitDecal(name string) (st decalState, side float64, ok bool) {
	base, k := name, -1
	switch {
	case strings.HasSuffix(name, "Left"):
		base, k, side = strings.TrimSuffix(name, "Left"), 1, 1
	case strings.HasSuffix(name, "Right"):
		base, k, side = strings.TrimSuffix(name, "Right"), 0, -1
	}
	// inner is the way across eye k toward the nose: +X for the character's right eye.
	inner := 1.0
	if k == 1 {
		inner = -1
	}
	eye := func(set func(k int)) (decalState, float64, bool) {
		if k < 0 {
			return st, 0, false
		}
		set(k)
		return st, 0, true
	}
	mouth := func(ms mouthState) (decalState, float64, bool) {
		st.mouth = ms
		return st, side, true
	}
	switch base {
	case "eyeBlink":
		return eye(func(k int) { st.lids[k] = lidState{close: 1, lower: 1, at: 0.32, arc: -0.3} })
	case "eyeSquint":
		return eye(func(k int) { st.lids[k] = lidState{close: 0.35, lower: 0.6, at: 0.4, arc: 0.2} })
	case "cheekSquint":
		return eye(func(k int) { st.lids[k] = lidState{close: 0.2, lower: 1, at: 0.3, arc: 0.2} })
	case "eyeLookUp":
		return eye(func(k int) { st.look[k] = [2]float64{0, 0.22} })
	case "eyeLookDown":
		return eye(func(k int) { st.look[k] = [2]float64{0, -0.22} })
	case "eyeLookIn":
		return eye(func(k int) { st.look[k] = [2]float64{0.25 * inner, 0} })
	case "eyeLookOut":
		return eye(func(k int) { st.look[k] = [2]float64{-0.25 * inner, 0} })
	case "browDown":
		return eye(func(k int) { st.brows[k] = [2]float64{-0.45, -0.25} })
	case "browOuterUp":
		return eye(func(k int) { st.brows[k] = [2]float64{0, 0.5} })
	case "browInnerUp":
		st.brows = both([2]float64{0.5, 0})
		return st, 0, true
	case "jawOpen":
		return mouth(mouthState{0.3, 0.6, 0.95, 0})
	case "mouthFunnel":
		return mouth(mouthState{0.18, 0.28, 0.6, 0})
	case "mouthPucker":
		return mouth(mouthState{0.02, 0.04, 0.55, 0})
	case "mouthSmile":
		return mouth(mouthState{0, 0, 1.08, 0.6})
	case "mouthFrown":
		return mouth(mouthState{0, 0, 0.92, -0.3})
	case "mouthDimple":
		return mouth(mouthState{0, 0, 1.05, 0.4})
	case "mouthStretch":
		return mouth(mouthState{0.02, 0.05, 1.2, 0.1})
	case "mouthPress":
		return mouth(mouthState{0, 0, 0.95, 0.1})
	case "mouthLowerDown":
		return mouth(mouthState{0, 0.3, 1, smileLift})
	case "mouthUpperUp":
		return mouth(mouthState{0.18, 0, 1, smileLift})
	}
	return st, 0, false
}

// decalStates are the states of every shape the decal draws.
func decalStates() []decalState {
	var out []decalState
	for _, st := range vrmExpressions() {
		out = append(out, st)
	}
	for _, name := range scenecore1.ARKitShapeNames {
		if st, _, ok := arkitDecal(name); ok {
			out = append(out, st)
		}
	}
	return out
}

// rest is where the decal's vertices lie at rest.
func (d *decal) rest() [][3]float64 {
	if d.restPos == nil {
		d.restPos = d.World(decalState{})
	}
	return d.restPos
}

// delta is the displacement of the decal's vertices from rest to st, the mouth's only on side of it (see arkitDecal).
func (d *decal) delta(st decalState, side float64) [][3]float64 {
	rest, moved := d.rest(), d.World(st)
	m := d.f.Mouth
	out := make([][3]float64, len(rest))
	for v := range rest {
		out[v] = scenecore3.Sub3(moved[v], rest[v])
		if side != 0 {
			out[v] = scenesculpt.Scale3(out[v], sceneproctex.Smoothstep(-1, 1, side*(rest[v][0]-m.Cx)/m.Hw))
		}
	}
	return out
}

// arkitDelta is the decal's displacement for ARKit shape name, zero for the shapes it does not draw.
func (d *decal) arkitDelta(name string) [][3]float64 {
	st, side, ok := arkitDecal(name)
	if !ok {
		return make([][3]float64, len(d.rest()))
	}
	return d.delta(st, side)
}

// faceShapeDelta is shape s as it moves the decal too: the decal follows the face's displacement where it lies, plus its own, so the ARKit and viseme shapes close the painted eyes and open the painted mouth as the vrm preset does.
func (d *decal) faceShapeDelta(part *scenemodel.Part, s ShapeDelta, own [][3]float64) ShapeDelta {
	rest := d.rest()
	exact := make([][3]float64, len(rest))
	for v, p := range rest {
		exact[v] = scenecore1.Add3(s.Delta(p), own[v])
	}
	s.Exact = map[*scenemodel.Part][][3]float64{part: exact}
	return s
}

// vrmShapes returns the vrm preset's shapes on decal d, added to the model as part, under VRMShapeNames: they move the decal alone, never the face.
func (d *decal) vrmShapes(part *scenemodel.Part) []ShapeDelta {
	exprs := vrmExpressions()
	still := func([3]float64) [3]float64 { return [3]float64{} }
	out := make([]ShapeDelta, len(VRMShapeNames))
	for i, name := range VRMShapeNames {
		out[i] = ShapeDelta{Name: name, Delta: still, Exact: map[*scenemodel.Part][][3]float64{part: d.delta(exprs[name], 0)}}
	}
	return out
}
