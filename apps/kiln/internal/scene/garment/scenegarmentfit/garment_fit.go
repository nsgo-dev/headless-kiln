package scenegarmentfit

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// OutfitMeasures says which of the outfit's measures the concept gave and their values, heights in world metres.
type OutfitMeasures struct {
	Measured []string           `json:"measured"`
	Values   map[string]float64 `json:"values"`
}

// conceptLab is the concept view's pixel at world point p in Oklab, false off the image or its foreground.
func (cv *ConceptView) labAt(p [3]float64) ([3]float64, bool) {
	u, v, _ := cv.Fr.Pixel(p, 1)
	x, y := int(math.Floor(u)), int(math.Floor(v))
	if x < 0 || y < 0 || x >= cv.W || y >= cv.H || !cv.Fg.Bits[y*cv.W+x] {
		return [3]float64{}, false
	}
	b := cv.Img.Bounds()
	r, g, bb, _ := cv.Img.At(b.Min.X+x, b.Min.Y+y).RGBA()
	return scenecore3.LinearToOklab([3]float64{scenecore1.SrgbToLinear(float64(r) / 65535), scenecore1.SrgbToLinear(float64(g) / 65535), scenecore1.SrgbToLinear(float64(bb) / 65535)}), true
}

// skinAt reports whether the view shows the concept's skin at world point p.
func (cv *ConceptView) skinAt(p [3]float64) bool {
	u, v, _ := cv.Fr.Pixel(p, 1)
	x, y := int(math.Floor(u)), int(math.Floor(v))
	return x >= 0 && y >= 0 && x < cv.W && y < cv.H && cv.Skin.Bits[y*cv.W+x]
}

// srgbAt is the view's pixel at p as sRGB in 0..1.
func (cv *ConceptView) srgbAt(p [3]float64) ([3]float64, bool) {
	u, v, _ := cv.Fr.Pixel(p, 1)
	x, y := int(math.Floor(u)), int(math.Floor(v))
	if x < 0 || y < 0 || x >= cv.W || y >= cv.H || !cv.Fg.Bits[y*cv.W+x] {
		return [3]float64{}, false
	}
	b := cv.Img.Bounds()
	r, g, bb, _ := cv.Img.At(b.Min.X+x, b.Min.Y+y).RGBA()
	return [3]float64{float64(r) / 65535, float64(g) / 65535, float64(bb) / 65535}, true
}

// Colour classes of the concept's clothing, in Oklab: a cyan trim, a white or pale cloth, and a shell's peach.
func IsCyan(c [3]float64) bool {
	ch := math.Hypot(c[1], c[2])
	return ch > 0.045 && c[1] < 0 && c[2] < 0.01
}

func isDeepCyan(c [3]float64) bool {
	return math.Hypot(c[1], c[2]) > 0.055 && c[1] < 0 && c[2] < 0
}

func IsPale(c [3]float64) bool { return c[0] > 0.86 && math.Hypot(c[1], c[2]) < 0.045 }

func isPeach(c [3]float64) bool {
	return c[1] > 0.04 && c[2] > 0.02 && c[0] > 0.7 && math.Hypot(c[1], c[2]) > 0.07
}

// litColour is the lighter half's median of the view's sRGB colours at points ps that pass keep: the cloth's colour where the concept's painted shading leaves it lit.
func litColour(cv *ConceptView, ps [][3]float64, keep func([3]float64) bool) ([3]float64, bool) {
	type c struct {
		rgb [3]float64
		l   float64
	}
	var cs []c
	for _, p := range ps {
		lab, ok := cv.labAt(p)
		if !ok || (keep != nil && !keep(lab)) {
			continue
		}
		rgb, _ := cv.srgbAt(p)
		cs = append(cs, c{rgb, lab[0]})
	}
	if len(cs) < 6 {
		return [3]float64{}, false
	}
	slices.SortFunc(cs, func(a, b c) int {
		if a.l < b.l {
			return -1
		}
		if a.l > b.l {
			return 1
		}
		return 0
	})
	hi := cs[len(cs)/2:]
	var out [3]float64
	for k := range 3 {
		v := make([]float64, len(hi))
		for i := range hi {
			v[i] = hi[i].rgb[k]
		}
		slices.Sort(v)
		out[k] = v[len(v)/2]
	}
	return out, true
}

// gridPoints is the points of a grid over the world rectangle x0..x1, y0..y1 at z 0, step apart.
func gridPoints(x0, x1, y0, y1, step float64) [][3]float64 {
	var out [][3]float64
	for y := y0; y <= y1; y += step {
		for x := x0; x <= x1; x += step {
			out = append(out, [3]float64{x, y, 0})
		}
	}
	return out
}

// runDown walks the view's column at world X x down from y0 to y1 in steps of step, and returns where the first run of at least minLen in which class holds starts and ends, allowing gaps up to gap.
func runDown(cv *ConceptView, x, y0, y1, step, minLen, gap float64, class func([3]float64) bool) (float64, float64, bool) {
	start, last := math.NaN(), math.NaN()
	for y := y0; y >= y1; y -= step {
		c, ok := cv.labAt([3]float64{x, y, 0})
		if ok && class(c) {
			if math.IsNaN(start) || last-y > gap {
				if !math.IsNaN(start) && start-last >= minLen {
					return start, last, true
				}
				start = y
			}
			last = y
		}
	}
	if !math.IsNaN(start) && start-last >= minLen {
		return start, last, true
	}
	return 0, 0, false
}

// measureOutfit reads the outfit's measures off the concept's front and back views into m, over the template's defaults, and says which it read: the sash's band, the skirt's tiers' hems and widths, the sleeves' cuffs, the collar's flap and point, the boots' cuffs and widths, and the cloth's colours.
func MeasureOutfit(views []*ConceptView, sk *basebody.Skeleton, m *garment.Measures) OutfitMeasures {
	rep := OutfitMeasures{Values: map[string]float64{}}
	if len(views) < 2 {
		return rep
	}
	front, back := views[0], views[1]
	px := front.Fr.S
	note := func(name string, v float64) {
		rep.Measured = append(rep.Measured, name)
		rep.Values[name] = scenecore3.Round4Topo(v)
	}
	rep.Values["frontS"], rep.Values["frontTX"], rep.Values["frontTY"] = front.Fr.S, front.Fr.TX, front.Fr.TY
	hips, chest, spine := sk.Pos("Hips"), sk.Pos("Chest"), sk.Pos("Spine")
	upper := sk.Pos("UpperChest")
	cx := hips[0]
	// The sash: the first cyan band down the front either side of the middle, below the chest.
	{
		var tops, bottoms []float64
		for _, dx := range []float64{-0.045, -0.03, 0.03, 0.045} {
			if t, b, ok := runDown(front, cx+dx, chest[1], hips[1]-0.05, px, 0.02, 2*px, IsCyan); ok {
				// The sash ends where its colour gives way to the lighter sheer skirt.
				ref, _ := front.labAt([3]float64{cx + dx, (t + b) / 2, 0})
				end := b
				for y := (t + b) / 2; y >= b; y -= px {
					c, ok := front.labAt([3]float64{cx + dx, y, 0})
					if !ok || math.Abs(c[0]-ref[0]) > 0.07 {
						end = y
						break
					}
				}
				tops, bottoms = append(tops, t), append(bottoms, end)
			}
		}
		if len(tops) >= 2 {
			slices.Sort(tops)
			slices.Sort(bottoms)
			m.BlouseHem, m.SashBottom = tops[len(tops)/2], bottoms[len(bottoms)/2]
			note("blouseHem", m.BlouseHem)
			note("sashBottom", m.SashBottom)
		}
	}
	// The skirt: what is neither skin nor background below the sash and above the knees.
	knee := (sk.Pos("LeftLowerLeg")[1] + sk.Pos("RightLowerLeg")[1]) / 2
	type extent struct{ lo, hi float64 }
	rowExtent := func(cv *ConceptView, y float64) (extent, bool) {
		e := extent{math.Inf(1), math.Inf(-1)}
		for x := cx - 0.45; x <= cx+0.45; x += px {
			p := [3]float64{x, y, 0}
			if _, ok := cv.labAt(p); ok && !cv.skinAt(p) {
				e.lo, e.hi = math.Min(e.lo, x), math.Max(e.hi, x)
			}
		}
		return e, e.hi > e.lo
	}
	{
		lowest, widest := math.Inf(1), 0.0
		for y := m.SashBottom - 0.02; y > knee; y -= px {
			e, ok := rowExtent(front, y)
			if !ok || e.hi-cx < 0.12 || cx-e.lo < 0.12 {
				continue
			}
			lowest = y
			widest = math.Max(widest, centreRun(front, cx, y, px))
		}
		// Between the legs, the petticoat's hem: where the cloth down the middle first gives way, the shade between the thighs below it not counting.
		mid := math.Inf(1)
		for y := m.SashBottom - 0.02; y > knee; y -= px {
			p := [3]float64{cx, y, 0}
			if _, ok := front.labAt(p); !ok || front.skinAt(p) {
				break
			}
			mid = y
		}
		if !math.IsInf(lowest, 0) && !math.IsInf(mid, 0) && len(m.Tiers) == 4 {
			over, ruffle, waves, petti := &m.Tiers[0], &m.Tiers[1], &m.Tiers[2], &m.Tiers[3]
			over.HemSide = lowest
			over.HalfX = widest
			over.HalfZ = 0.85 * widest
			petti.HemFront, petti.HemSide, petti.HemBack = mid, mid+0.01, mid
			// Over the thighs the petticoat's hem rides up: where the skin first shows down each thigh's column, in front and behind.
			legX := (math.Abs(sk.Pos("LeftUpperLeg")[0]-cx) + math.Abs(sk.Pos("RightUpperLeg")[0]-cx)) / 2
			thighHem := func(v *ConceptView) (float64, bool) {
				var thigh []float64
				for _, x := range []float64{cx - legX, cx + legX} {
					for y := m.SashBottom - 0.02; y > knee; y -= v.Fr.S {
						if v.skinAt([3]float64{x, y, 0}) {
							thigh = append(thigh, y)
							break
						}
					}
				}
				if len(thigh) < 2 {
					return 0, false
				}
				return (thigh[0] + thigh[1]) / 2, true
			}
			if t, ok := thighHem(front); ok && t > mid {
				petti.HemFront = t
				note("petticoatFrontHem", t)
			}
			if back != nil {
				if t, ok := thighHem(back); ok && t > mid {
					petti.HemBack = t
					note("petticoatBackHem", t)
				}
			}
			note("overskirtSideHem", lowest)
			note("overskirtHalfX", widest)
			note("petticoatHem", mid)
			// The wave tier: the lowest run of deep cyan down a column beside the middle, its white waves its gaps.
			var wb, wt []float64
			for _, dx := range []float64{-0.09, -0.06, 0.06, 0.09} {
				var top, bot float64
				found := false
				y := m.SashBottom - 0.03
				for {
					t, b, ok := runDown(front, cx+dx, y, mid, px, 0.03, 22*px, isDeepCyan)
					if !ok {
						break
					}
					top, bot, found = t, b, true
					y = b - px
				}
				if found {
					wt, wb = append(wt, top), append(wb, bot)
				}
			}
			if len(wb) >= 2 {
				slices.Sort(wb)
				slices.Sort(wt)
				hem, top := wb[len(wb)/2], wt[len(wt)/2]
				waves.HemFront, waves.HemSide, waves.HemBack = hem, hem, hem
				ruffle.HemFront, ruffle.HemSide, ruffle.HemBack = top, top, top
				note("wavesHem", hem)
				note("ruffleHem", top)
				// The bow's tails end over the wave tier, above its hem.
				m.BowTail = scenesculpt.Lerp(hem, top, 0.5)
				// The tiers' widths at their hems: the cloth across the row, inside the sheer.
				w := 0.0
				for _, sgn := range []float64{1, -1} {
					gap, d, last := 0.0, 0.0, 0.0
					// Any cyan, with gaps for the waves' white and the sheer's paler tint over the tier's sides.
					for ; d < 0.4 && gap < 0.03; d += px {
						if c, ok := front.labAt([3]float64{cx + sgn*d, hem + 0.02, 0}); ok && IsCyan(c) {
							last, gap = d, 0
						} else {
							gap += px
						}
					}
					w += last / 2
				}
				if w > 0.08 {
					waves.HalfX, waves.HalfZ = math.Min(w, 0.9*over.HalfX), 0.85*math.Min(w, 0.9*over.HalfX)
				}
				waves.Waves = math.Min(0.9*(top-hem), waves.Waves)
				// Each tier flares out from under the one above it: the top flounce narrower than the wave tier, the petticoat's frill as wide as it.
				ruffle.HalfX, ruffle.HalfZ = 0.86*waves.HalfX, 0.86*waves.HalfZ
				petti.HalfX, petti.HalfZ = waves.HalfX, waves.HalfZ
				over.HalfX, over.HalfZ = 1.1*waves.HalfX, 1.05*waves.HalfZ
				note("wavesHalfX", waves.HalfX)
			}
			// The sheer layer is short: swept up in front, at its sides and back a little below the wave tier, never hanging in long flaps.
			over.HemFront = scenesculpt.Lerp(ruffle.HemFront, m.SashBottom, 0.15)
			over.HemSide = waves.HemSide - 0.03
			over.HemBack = waves.HemBack - 0.02
		}
	}
	// The sleeves: down each arm from the shoulder in the front view, the cloth before the skin; the cuff the cyan run that ends it.
	{
		var ends, cuffs, puffs []float64
		for _, s := range []string{"Left", "Right"} {
			sh, el := sk.Pos(s+"UpperArm"), sk.Pos(s+"LowerArm")
			L := scenecore4.Vec3Len(scenecore3.Sub3(el, sh))
			dir := scenesculpt.Unit3(scenecore3.Sub3(el, sh))
			across := scenesculpt.Unit3([3]float64{-dir[1], dir[0], 0})
			end, cuffLen := -1.0, 0.0
			for t := 0.1 * L; t < 1.2*L; t += px {
				p := scenecore1.Add3(sh, scenesculpt.Scale3(dir, t))
				if front.skinAt(p) {
					end = t
					break
				}
				c, ok := front.labAt(p)
				if ok && IsCyan(c) {
					cuffLen += px
				}
			}
			if end < 0 {
				continue
			}
			// The puff's widest half: the cloth across the arm between the shoulder and the cuff.
			puff := 0.0
			for t := 0.15 * L; t < end-cuffLen; t += 2 * px {
				c := scenecore1.Add3(sh, scenesculpt.Scale3(dir, t))
				// The side away from the body alone: the other meets the blouse.
				out := across
				if scenecore3.Dot3(out, [3]float64{c[0] - cx, 0, 0}) < 0 {
					out = scenesculpt.Scale3(out, -1)
				}
				d := 0.0
				for ; d < 0.12; d += px {
					p := scenecore1.Add3(c, scenesculpt.Scale3(out, d))
					if _, ok := front.labAt(p); !ok || front.skinAt(p) {
						break
					}
				}
				// The bone runs near the sleeve's inner side in the view, so the puff round it is about half again the arm's radius short of the reach.
				puff = math.Max(puff, 0.6*d)
			}
			// The sleeve's measure is its cuff's middle, which the cuff spans 0.35 of its length above and 0.65 below: its lower edge meets the skin, a little past for the edge's slant across the arm.
			ends = append(ends, (end-0.65*cuffLen+0.006)/L)
			cuffs = append(cuffs, cuffLen)
			puffs = append(puffs, puff)
		}
		if len(ends) == 2 {
			m.Sleeve = (ends[0] + ends[1]) / 2
			m.Cuff = math.Max((cuffs[0]+cuffs[1])/2, 0.02)
			m.Puff = (puffs[0] + puffs[1]) / 2
			note("sleeve", m.Sleeve)
			note("cuff", m.Cuff)
			note("puff", m.Puff)
		}
	}
	// The collar: its back flap's hem and half width, and where the lapels meet on the front, at the brooch.
	{
		// The first long run of deep cyan down the back's middle, its stripes bridged.
		if t, b, ok := runDown(back, cx, upper[1]+0.08, spine[1], px, 0.04, 8*px, isDeepCyan); ok {
			m.CollarBack = b
			note("collarBack", b)
			y := scenesculpt.Lerp(t, b, 0.5)
			hw := 0.0
			for _, sgn := range []float64{1, -1} {
				d := 0.0
				for ; d < 0.2; d += px {
					c, ok := back.labAt([3]float64{cx + sgn*d, y, 0})
					if !ok || !(IsCyan(c) || IsPale(c)) {
						break
					}
				}
				hw += d / 2
			}
			if hw > 0.04 {
				m.CollarFlap = hw
				note("collarFlap", hw)
			}
		}
		var ys []float64
		for y := upper[1] + 0.05; y > chest[1]-0.05; y -= px {
			for x := cx - 0.04; x <= cx+0.04; x += px {
				if c, ok := front.labAt([3]float64{x, y, 0}); ok && isPeach(c) && !front.skinAt([3]float64{x, y, 0}) {
					ys = append(ys, y)
				}
			}
		}
		if len(ys) > 20 {
			slices.Sort(ys)
			m.CollarV = ys[len(ys)/2]
			note("collarV", m.CollarV)
			if c, ok := litColour(front, gridPoints(cx-0.02, cx+0.02, ys[0], ys[len(ys)-1], px), isPeach); ok {
				m.Shell = c
			}
		}
	}
	// The boots: up each shin from the ankle, the cloth before the skin, and its cyan cuff; the shafts' widths below.
	{
		var tops, cuffLos []float64
		var halves [][2]float64
		for _, s := range []string{"Left", "Right"} {
			an, kn := sk.Pos(s+"Foot"), sk.Pos(s+"LowerLeg")
			top := -1.0
			for y := an[1] + 0.05; y < kn[1]; y += px {
				x := scenesculpt.Lerp(an[0], kn[0], (y-an[1])/(kn[1]-an[1]))
				if front.skinAt([3]float64{x, y, 0}) {
					top = y
					break
				}
			}
			if top < 0 {
				continue
			}
			x := scenesculpt.Lerp(an[0], kn[0], (top-an[1])/(kn[1]-an[1]))
			lo := top
			for y := top - px; y > an[1]; y -= px {
				c, ok := front.labAt([3]float64{x, y, 0})
				if ok && IsCyan(c) {
					lo = y
				} else if top-y > 0.02 {
					break
				}
			}
			tops, cuffLos = append(tops, top), append(cuffLos, lo)
			for y := an[1] + 0.03; y < lo-0.01; y += 0.02 {
				xc := scenesculpt.Lerp(an[0], kn[0], (y-an[1])/(kn[1]-an[1]))
				w := 0.0
				for _, sgn := range []float64{1, -1} {
					d := 0.0
					for ; d < 0.1; d += px / 2 {
						if _, ok := front.labAt([3]float64{xc + sgn*d, y, 0}); !ok {
							break
						}
					}
					w += d / 2
				}
				halves = append(halves, [2]float64{y, w})
			}
		}
		if len(tops) == 2 {
			// Where the leg shows is the cuff's front edge, its back rim higher; the cyan stops short of the cuff's white trim.
			m.BootTop = (tops[0]+tops[1])/2 + 0.015
			m.BootCuff = (cuffLos[0]+cuffLos[1])/2 - 0.012
			note("bootTop", m.BootTop)
			note("bootCuff", m.BootCuff)
			slices.SortFunc(halves, func(a, b [2]float64) int {
				switch {
				case a[0] < b[0]:
					return -1
				case a[0] > b[0]:
					return 1
				}
				return 0
			})
			m.BootHalf = halves
		}
	}
	// The colours, where the concept leaves each cloth lit.
	if c, ok := litColour(back, gridPoints(cx-0.05, cx+0.05, m.CollarBack+0.01, m.CollarBack+0.06, px), IsCyan); ok {
		m.Trim = c
	}
	if c, ok := litColour(front, gridPoints(cx-0.06, cx+0.06, m.SashBottom+0.005, m.BlouseHem-0.005, px), IsCyan); ok {
		m.SashColor = c
	}
	if c, ok := litColour(front, gridPoints(cx-0.1, cx+0.1, chest[1]-0.04, chest[1]+0.02, px), IsPale); ok {
		m.White = c
	}
	if len(m.Tiers) == 4 {
		w := &m.Tiers[2]
		if c, ok := litColour(front, gridPoints(cx-0.12, cx+0.12, w.HemFront+0.004, w.HemFront+0.04, px), IsCyan); ok {
			w.Color = c
		}
	}
	return rep
}

// centreRun is how far out from the middle, x, the cloth across the view's row at y reaches on its narrower side, gaps of background or skin under 4 pixels bridged: a hand or a bracelet beyond a wider gap is not the skirt.
func centreRun(cv *ConceptView, x, y, px float64) float64 {
	w := math.Inf(1)
	for _, sgn := range []float64{1, -1} {
		last, gap := 0.0, 0.0
		for d := 0.0; d < 0.45 && gap < 4*px; d += px {
			p := [3]float64{x + sgn*d, y, 0}
			if _, ok := cv.labAt(p); ok && !cv.skinAt(p) {
				last, gap = d, 0
			} else if d > 0.02 {
				gap += px
			}
		}
		w = math.Min(w, last)
	}
	return w
}
