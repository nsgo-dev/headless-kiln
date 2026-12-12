package scene

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// Flat cel colours, distances in Oklab. The base colour the texture step projected is already delit, so the flattening only removes what lighting and noise the generator painted in on top of a part's own colours.
//
// Cloth takes a palette of its own colours (flatPalette, over colours binned by flatBin, at most flatPaletteMax of them); a texel within flatSnapNear of its nearest palette colour takes it, one past flatSnapFar keeps its own and one between blends, so a collar stripe or a skirt's wave band keeps its colour while the painted shading around it goes flat. Skin, the face and hair take one colour each (flatMode, refined within flatModeReach), softly by flatSoft. The space around the charts grows flatGutter texels from their new colours.
const (
	flatPaletteMax = 32
	flatBin        = 0.004
	flatSnapNear   = 0.06
	flatSnapFar    = 0.17
	flatGutter     = 3
	flatModeReach  = 0.08
)

// flatSoft is, for the parts that take one colour, how near to it, in Oklab, a texel takes it fully and how far it keeps its own: the face and hair keep what is not skin or hair, blush, painted eyes, a hairpin or the gloss on a strand, while the rest of the skin also loses the shading painted onto it.
var flatSoft = [toonPartCount][2]float32{toonSkin: {0.06, 0.16}, toonFace: {0.03, 0.08}, toonHair: {0.06, 0.16}}

// flatMerge is how near, in flatKey space, two palette colours of each part may lie before they merge; the parts at 0 take one colour (flatSoft).
var flatMerge = [toonPartCount]float64{toonCloth: 0.06}

// flatPoint is an Oklab colour and the number of texels it stands for.
type flatPoint struct {
	lab [3]float64
	w   float64
}

func flatDist(a, b [3]float64) float64 { d := sub3(a, b); return math.Sqrt(dot3(d, d)) }

// flattenToonTextures returns, for each base colour image the triangles of tris draw from, a copy whose texels each triangle covers have moved by strength, 0 to 1, to the flat cel colours of the triangle's part (flattenToonImage), and the flat colours of each part as #rrggbb.
func flattenToonTextures(srcs []toonSrc, tris []toonTri, strength float32) (map[*image.NRGBA]*image.NRGBA, [toonPartCount][]string) {
	out := map[*image.NRGBA]*image.NRGBA{}
	var colors [toonPartCount][]string
	if strength <= 0 {
		return out, colors
	}
	var imgs []*image.NRGBA
	for _, s := range srcs {
		if s.tex != nil && !slices.Contains(imgs, s.tex) {
			imgs = append(imgs, s.tex)
		}
	}
	for _, img := range imgs {
		flat, pal := flattenToonImage(img, srcs, tris, strength)
		out[img] = flat
		for k := range toonPartCount {
			for _, c := range pal[k] {
				if !slices.Contains(colors[k], c) {
					colors[k] = append(colors[k], c)
				}
			}
		}
	}
	return out, colors
}

// flattenToonImage flattens img, the base colour of the triangles of tris that draw from it, as the flat constants describe, and returns the flat colours of each part as #rrggbb. Every loop runs in a fixed order or writes only its own texels, so the result depends only on the inputs.
func flattenToonImage(img *image.NRGBA, srcs []toonSrc, tris []toonTri, strength float32) (*image.NRGBA, [toonPartCount][]string) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	n := w * h
	owner := make([]int8, n)
	for i := range owner {
		owner[i] = -1
	}
	for t := range tris {
		tr := &tris[t]
		s := &srcs[tr.src]
		uvs := s.d.Parts[s.pi].Mesh.UVs
		if s.tex != img || len(uvs) <= int(max(tr.v[0], tr.v[1], tr.v[2])) {
			continue
		}
		rasterUVTriangle([3]math3d.Vec2{uvs[tr.v[0]], uvs[tr.v[1]], uvs[tr.v[2]]}, w, h, func(x, y int, _ [3]float32) {
			o := y*w + x
			if owner[o] >= 0 {
				return
			}
			owner[o] = int8(tr.part)
		})
	}
	base := make([]float32, 3*n)
	parallelChunks(n, func(lo, hi int) {
		for o := lo; o < hi; o++ {
			if owner[o] < 0 {
				continue
			}
			p := img.Pix[(o/w)*img.Stride+(o%w)*4:]
			for c := range 3 {
				base[3*o+c] = srgbByteToLinear(p[c])
			}
		}
	})
	labOf := func(lin []float32, o int) [3]float64 {
		return linearToOklab([3]float64{float64(lin[3*o]), float64(lin[3*o+1]), float64(lin[3*o+2])})
	}
	segmented := func(k int8) bool { return flatMerge[k] > 0 }
	// The colour each texel takes, in Oklab, and how much of its own it keeps, 0 to 1.
	flat := make([][3]float64, n)
	keep := make([]float32, n)
	var hex [toonPartCount][]string
	addHex := func(k int, c [3]float64) {
		l := oklabToLinear(c)
		hex[k] = append(hex[k], fmt.Sprintf("#%02x%02x%02x", linearToSRGBByte(l[0]), linearToSRGBByte(l[1]), linearToSRGBByte(l[2])))
	}

	// Skin, face and hair: one colour, softly.
	for k := range int8(toonPartCount) {
		if segmented(k) {
			continue
		}
		var pts []flatPoint
		for o, ok := range owner {
			if ok == k {
				pts = append(pts, flatPoint{lab: labOf(base, o), w: 1})
			}
		}
		if len(pts) == 0 {
			continue
		}
		skin := flatMode(pts)
		addHex(int(k), skin)
		parallelChunks(n, func(lo, hi int) {
			for o := lo; o < hi; o++ {
				if owner[o] == k {
					flat[o] = skin
					keep[o] = smoothstep32(flatSoft[k][0], flatSoft[k][1], float32(flatDist(labOf(base, o), skin)))
				}
			}
		})
	}

	// Cloth: a palette, which each texel's colour, smoothed by an edge-keeping filter so noise does not speckle, snaps to.
	mask := make([]bool, n)
	for o, k := range owner {
		mask[o] = k >= 0 && segmented(k)
	}
	slab := make([][3]float64, n)
	parallelChunks(n, func(lo, hi int) {
		for o := lo; o < hi; o++ {
			if mask[o] {
				slab[o] = flatKey(labOf(base, o))
			}
		}
	})
	slab = flatDenoise(slab, mask, owner, w, h)
	var palettes [toonPartCount][][3]float64
	for k := range int8(toonPartCount) {
		if !segmented(k) {
			continue
		}
		bins := map[[3]int32]*flatPoint{}
		for o, ok := range owner {
			if ok != k {
				continue
			}
			c := slab[o]
			key := [3]int32{int32(math.Round(c[0] / flatBin)), int32(math.Round(c[1] / flatBin)), int32(math.Round(c[2] / flatBin))}
			b := bins[key]
			if b == nil {
				b = &flatPoint{}
				bins[key] = b
			}
			b.lab = add3(b.lab, c)
			b.w++
		}
		if len(bins) == 0 {
			continue
		}
		keys := make([][3]int32, 0, len(bins))
		for key := range bins {
			keys = append(keys, key)
		}
		slices.SortFunc(keys, func(a, b [3]int32) int {
			return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1]), cmp.Compare(a[2], b[2]))
		})
		pts := make([]flatPoint, len(keys))
		for i, key := range keys {
			// The square root of the count, so a small colour of its own, a trim or a wave drawn in thin lines, draws a palette colour as surely as the cloth around it draws several.
			b := bins[key]
			pts[i] = flatPoint{lab: scale3(b.lab, 1/b.w), w: math.Sqrt(b.w)}
		}
		palettes[k] = flatPalette(pts, flatMerge[k])
		for _, c := range palettes[k] {
			addHex(int(k), flatUnkey(c))
		}
	}
	// Each texel within flatSnapNear of its nearest palette colour takes it, one past flatSnapFar keeps its own and one between blends: noise and painted shading around a cloth's colour go flat, while what no palette colour stands for, the soft edge between two colours or a wave drawn too thin to win one, stays as painted rather than snapping to a wrong colour or a hard step.
	parallelChunks(n, func(lo, hi int) {
		for o := lo; o < hi; o++ {
			if !mask[o] {
				continue
			}
			pal := palettes[owner[o]]
			i := nearestLab(pal, slab[o])
			flat[o] = flatUnkey(pal[i])
			keep[o] = smoothstep32(flatSnapNear, flatSnapFar, float32(flatDist(pal[i], slab[o])))
		}
	})
	dst := image.NewNRGBA(img.Rect)
	copy(dst.Pix, img.Pix)
	set := make([]bool, n)
	parallelChunks(n, func(lo, hi int) {
		for o := lo; o < hi; o++ {
			if owner[o] < 0 {
				continue
			}
			set[o] = true
			to := oklabToLinear(flat[o])
			t := float64(strength) * (1 - float64(keep[o]))
			p := dst.Pix[(o/w)*dst.Stride+(o%w)*4:]
			for c := range 3 {
				from := float64(base[3*o+c])
				p[c] = linearToSRGBByte(from + (to[c]-from)*t)
			}
		}
	})
	// Grow the charts into the space around them, so filtering at their edges reads their own flat colours.
	for range flatGutter {
		grown := slices.Clone(set)
		next := slices.Clone(dst.Pix)
		parallelChunks(h, func(lo, hi int) {
			for y := lo; y < hi; y++ {
				for x := range w {
					if set[y*w+x] {
						continue
					}
					for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
						nx, ny := x+d[0], y+d[1]
						if nx >= 0 && nx < w && ny >= 0 && ny < h && set[ny*w+nx] {
							copy(next[y*dst.Stride+x*4:y*dst.Stride+x*4+3], dst.Pix[ny*dst.Stride+nx*4:ny*dst.Stride+nx*4+3])
							grown[y*w+x] = true
							break
						}
					}
				}
			}
		})
		set, dst.Pix = grown, next
	}
	return dst, hex
}

// flatPalette is the flat colours of a part whose colours are pts: weighted k-means into flatPaletteMax colours, started from the extremes so a small but distinct colour such as a trim or a hairpin keeps one, then the nearest two merged, weighted, while any lie within merge, which folds the steps k-means cuts a gradient into back together.
func flatPalette(pts []flatPoint, merge float64) [][3]float64 {
	cs := flatKMeans(pts, flatPaletteMax)
	for len(cs) > 1 {
		bi, bj, bd := 0, 1, math.Inf(1)
		for i := range cs {
			for j := i + 1; j < len(cs); j++ {
				if d := flatDist(cs[i].lab, cs[j].lab); d < bd {
					bi, bj, bd = i, j, d
				}
			}
		}
		if bd >= merge {
			break
		}
		a, b := cs[bi], cs[bj]
		cs[bi] = flatPoint{lab: scale3(add3(scale3(a.lab, a.w), scale3(b.lab, b.w)), 1/(a.w+b.w)), w: a.w + b.w}
		cs = slices.Delete(cs, bj, bj+1)
	}
	out := make([][3]float64, len(cs))
	for i, c := range cs {
		out[i] = c.lab
	}
	return out
}

// flatKMeans clusters pts, weighted, into at most k: started from the heaviest point and then each the farthest from the centres so far, and refined by 16 Lloyd passes. Every loop runs in a fixed order, so the clusters depend only on the inputs.
func flatKMeans(pts []flatPoint, k int) []flatPoint {
	first := 0
	for i, p := range pts {
		if p.w > pts[first].w {
			first = i
		}
	}
	centres := [][3]float64{pts[first].lab}
	minD := make([]float64, len(pts))
	for i, p := range pts {
		minD[i] = flatDist(p.lab, centres[0])
	}
	for len(centres) < min(k, len(pts)) {
		bi := 0
		for i, d := range minD {
			if d > minD[bi] {
				bi = i
			}
		}
		if minD[bi] == 0 {
			break
		}
		centres = append(centres, pts[bi].lab)
		for i, p := range pts {
			minD[i] = min(minD[i], flatDist(p.lab, pts[bi].lab))
		}
	}
	ws := make([]float64, len(centres))
	for range 16 {
		sums := make([][3]float64, len(centres))
		clear(ws)
		for _, p := range pts {
			c := nearestLab(centres, p.lab)
			sums[c] = add3(sums[c], scale3(p.lab, p.w))
			ws[c] += p.w
		}
		for i := range centres {
			if ws[i] > 0 {
				centres[i] = scale3(sums[i], 1/ws[i])
			}
		}
	}
	var out []flatPoint
	for i, c := range centres {
		if ws[i] > 0 {
			out = append(out, flatPoint{lab: c, w: ws[i]})
		}
	}
	return out
}

// flatMode is the most common of the colours pts, a skin's own colour: the heaviest bin of flatBin colours, then moved three times to the mean of the colours within flatModeReach of it.
func flatMode(pts []flatPoint) [3]float64 {
	bins := map[[3]int32]float64{}
	for _, p := range pts {
		bins[[3]int32{int32(math.Round(p.lab[0] / flatBin)), int32(math.Round(p.lab[1] / flatBin)), int32(math.Round(p.lab[2] / flatBin))}] += p.w
	}
	var best [3]int32
	bw := -1.0
	for key, wt := range bins {
		if wt > bw || (wt == bw && cmp.Or(cmp.Compare(key[0], best[0]), cmp.Compare(key[1], best[1]), cmp.Compare(key[2], best[2])) < 0) {
			best, bw = key, wt
		}
	}
	m := [3]float64{float64(best[0]) * flatBin, float64(best[1]) * flatBin, float64(best[2]) * flatBin}
	for range 3 {
		var s [3]float64
		var sw float64
		for _, p := range pts {
			if flatDist(p.lab, m) < flatModeReach {
				s = add3(s, scale3(p.lab, p.w))
				sw += p.w
			}
		}
		if sw > 0 {
			m = scale3(s, 1/sw)
		}
	}
	return m
}

// flatChroma is how much more a difference in Oklab a and b counts than one in lightness when cloth and hair colours cluster: lightness varies with the light the generator painted in, while hue and chroma tell a teal trim from the pale cloth beside it, which would otherwise merge into one grey-blue.
const flatChroma = 2.5

// flatKey is the Oklab colour c with its a and b scaled by flatChroma, the space cloth and hair colours cluster in, and flatUnkey its inverse.
func flatKey(c [3]float64) [3]float64 { return [3]float64{c[0], c[1] * flatChroma, c[2] * flatChroma} }
func flatUnkey(c [3]float64) [3]float64 {
	return [3]float64{c[0], c[1] / flatChroma, c[2] / flatChroma}
}

// Denoising: flatDenoisePasses passes of a bilateral filter over each texel and its eight neighbours of the same part, weighted by exp(-d²/2σ²) of their distance d in flatKey space, σ flatDenoiseRange. Its reach of one texel a pass keeps a stripe or a wave two texels wide, which a wider filter would wash into the colour around it.
const (
	flatDenoisePasses = 5
	flatDenoiseRange  = 0.04
)

// flatDenoise filters the colours c of the texels mask marks as the denoising constants describe, each texel reading only the previous pass, so the result depends only on the inputs.
func flatDenoise(c [][3]float64, mask []bool, owner []int8, w, h int) [][3]float64 {
	inv := 1 / (2 * flatDenoiseRange * flatDenoiseRange)
	for range flatDenoisePasses {
		next := slices.Clone(c)
		parallelChunks(h, func(lo, hi int) {
			for y := lo; y < hi; y++ {
				for x := range w {
					o := y*w + x
					if !mask[o] {
						continue
					}
					var s [3]float64
					ws := 0.0
					for dy := -1; dy <= 1; dy++ {
						for dx := -1; dx <= 1; dx++ {
							nx, ny := x+dx, y+dy
							no := ny*w + nx
							if nx < 0 || nx >= w || ny < 0 || ny >= h || !mask[no] || owner[no] != owner[o] {
								continue
							}
							d := sub3(c[no], c[o])
							wt := math.Exp(-dot3(d, d) * inv)
							s = add3(s, scale3(c[no], wt))
							ws += wt
						}
					}
					next[o] = scale3(s, 1/ws)
				}
			}
		})
		c = next
	}
	return c
}
