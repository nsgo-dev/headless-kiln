package blendfunc

import "math"

// The Radial Tiling node, ported from Cycles' svm/radial_tiling_shared.h, which geometry nodes compile too: there pi and tau are double constants, so the angle arithmetic that touches them runs in float64 and rounds once, as here.

// RadialTilingResult holds the node's outputs.
type RadialTilingResult struct {
	SegmentCoordinates Vec3 // x across the segment, y along its angle bisector, z zero
	SegmentID          float32
	SegmentWidth       float32
	SegmentRotation    float32
}

const (
	radPi  = math.Pi
	radTau = 2 * math.Pi
)

func radSqr(x float32) float32 { return float32(x * x) }

// radMix is geometry nodes' interpolate: a*(1-t) + b*t.
func radMix(a, b, t float32) float32 { return float32(a*(1-t)) + float32(b*t) }

// radBelow reports whether y is negative as 0 or 1.
func radBelow(y float32) float64 {
	if y < 0 {
		return 1
	}
	return 0
}

func radB(c bool) float32 {
	if c {
		return 1
	}
	return 0
}

// radAngles are the angles every branch shares: the coordinate's angle from the x axis in [0, tau), half a segment, a whole segment, the segment index and the angle inside the segment.
type radAngles struct {
	xAc, sdAab, sdAnsd, segmentID, sdAc float32
}

func radSegment(sides float32, coord Vec2) radAngles {
	var a radAngles
	a.xAc = float32(float64(atan2f(coord.Y, coord.X)) + radBelow(coord.Y)*radTau)
	a.sdAab = float32(radPi / float64(sides))
	a.sdAnsd = float32(2 * a.sdAab)
	a.segmentID = floorf(a.xAc / a.sdAnsd)
	a.sdAc = a.xAc - float32(a.segmentID*a.sdAnsd)
	return a
}

// rotation is the x axis' angle to the segment's bisector at angle bisector inside the segment.
func (a radAngles) rotation(bisector float32) float32 {
	return float32(a.segmentID*a.sdAnsd) + bisector
}

// radSigned negates the parameter on the segment's first half.
func radSigned(v, sdAc, bisector float32) float32 {
	if sdAc < bisector {
		return -v
	}
	return v
}

// radStraightNormalizer is the r-gon parameter's normalizer on a straight part next to a bevel.
func radStraightNormalizer(l, bevelStartAab, splineStart, roundness, bevelStart float32) float32 {
	return float32(l*tanf(bevelStartAab)) + float32(splineStart*(float32(0.5*l)+0.5)) + float32(roundness*bevelStart)
}

// radBevelNormalizer is the normalizer measured along the coordinate on a rounded part.
func radBevelNormalizer(lCoord, bevelStartAab, splineStart, roundness, bevelStart float32) float32 {
	return float32(lCoord*sinf(bevelStartAab)) + float32(splineStart*(float32(float32(0.5*lCoord)*cosf(bevelStartAab))+0.5)) + float32(roundness*bevelStart)
}

// radBevelParameter is the r-gon parameter on a rounded part, before its sign.
func radBevelParameter(lCoord, bevelStartAab, splineStart, coordAbevel float32) float32 {
	r := float32(lCoord * sinf(bevelStartAab))
	lc := float32(lCoord * cosf(bevelStartAab))
	if coordAbevel < splineStart {
		return r + float32(lc*coordAbevel) + float32(float32(float32(0.5*(1-lc))*radSqr(coordAbevel))/splineStart)
	}
	return r + float32(splineStart*(float32(0.5*lc)-0.5)) + coordAbevel
}

func radMaxUnit(bevelStartAab, splineStart, roundness, bevelStart float32) float32 {
	return tanf(bevelStartAab) + splineStart + float32(roundness*bevelStart)
}

// radOut computes (length along the bisector, r-gon parameter, max unit parameter, x axis to bisector angle) for sides >= 2 and roundness in [0, 1].
func radOut(normalize bool, sides, roundness float32, coord Vec2) [4]float32 {
	lCoord := sqrtf(radSqr(coord.X) + radSqr(coord.Y))
	var out [4]float32
	a := radSegment(sides, coord)
	if fractf(sides) == 0 {
		out = radRegular(normalize, sides, roundness, a, lCoord)
	} else if roundness == 0 {
		out = radIrregularStraight(normalize, sides, a, lCoord)
	} else {
		out = radIrregularCircular(normalize, sides, roundness, coord, a, lCoord)
	}
	if coord.X == 0 && coord.Y == 0 {
		out[1] = 0
	}
	if normalize {
		out[1] = float32(0.5*out[1]) + 0.5
	} else {
		out[0] -= 1
	}
	return out
}

func radRegular(normalize bool, sides, roundness float32, a radAngles, lCoord float32) [4]float32 {
	if roundness == 0 {
		l := float32(lCoord * cosf(a.sdAab-a.sdAc))
		r := radSigned(l*tanf(fabsf(a.sdAab-a.sdAc)), a.sdAc, a.sdAab)
		if normalize && sides != 2 {
			r /= l * tanf(a.sdAab)
		}
		var maxUnit float32
		if sides != 2 {
			maxUnit = tanf(a.sdAab)
		}
		return [4]float32{l, r, maxUnit, a.rotation(a.sdAab)}
	}
	if roundness == 1 {
		r := radSigned(fabsf(a.sdAab-a.sdAc), a.sdAc, a.sdAab)
		if normalize {
			r /= a.sdAab
		}
		return [4]float32{lCoord, r, a.sdAab, a.rotation(a.sdAab)}
	}
	bevelStart := a.sdAab - atanf((1-roundness)*tanf(a.sdAab))
	bevelStartAab := a.sdAab - bevelStart
	splineStart := float32((1 - roundness) * bevelStart)
	maxUnit := radMaxUnit(bevelStartAab, splineStart, roundness, bevelStart)
	if a.sdAc >= a.sdAnsd-bevelStart || a.sdAc < bevelStart {
		l, r := radRounded(normalize, roundness, a, lCoord, bevelStart, bevelStartAab, splineStart)
		return [4]float32{l, r, maxUnit, a.rotation(a.sdAab)}
	}
	l := float32(lCoord * cosf(a.sdAab-a.sdAc))
	r := radSigned(l*tanf(fabsf(a.sdAab-a.sdAc)), a.sdAc, a.sdAab)
	if normalize {
		r /= radStraightNormalizer(l, bevelStartAab, splineStart, roundness, bevelStart)
	}
	return [4]float32{l, r, maxUnit, a.rotation(a.sdAab)}
}

// radRounded is the regular rounded part of a segment: the bevel next to a segment divider.
func radRounded(normalize bool, roundness float32, a radAngles, lCoord, bevelStart, bevelStartAab, splineStart float32) (float32, float32) {
	nearest := a.sdAc - float32(radB(a.sdAc > a.sdAab)*a.sdAnsd)
	lCircleCenter := (1 - roundness) / cosf(a.sdAab)
	cn := float32(cosf(nearest) * lCircleCenter)
	ratio := cn + sqrtf(radSqr(cn)+radSqr(roundness)-radSqr(lCircleCenter))
	l := lCoord / ratio
	coordAbevel := bevelStart - fabsf(nearest)
	r := radSigned(radBevelParameter(lCoord, bevelStartAab, splineStart, coordAbevel), a.sdAc, a.sdAab)
	if normalize {
		r /= radMix(radStraightNormalizer(l, bevelStartAab, splineStart, roundness, bevelStart),
			radBevelNormalizer(lCoord, bevelStartAab, splineStart, roundness, bevelStart), coordAbevel/bevelStart)
	}
	return l, r
}

// radLast is the angle from the last (partial) segment's bisector to the x axis.
func radLast(sides float32, a radAngles) (lastAab, lastSegment float32) {
	lastAab = float32(radPi - float64(float32(floorf(sides)*a.sdAab)))
	return lastAab, float32(2 * lastAab)
}

func radIrregularStraight(normalize bool, sides float32, a radAngles, lCoord float32) [4]float32 {
	lastAab, lastSegment := radLast(sides, a)
	if float64(a.xAc) < radTau-float64(lastSegment) {
		l := float32(lCoord * cosf(a.sdAab-a.sdAc))
		r := radSigned(l*tanf(fabsf(a.sdAab-a.sdAc)), a.sdAc, a.sdAab)
		if normalize {
			r /= l * tanf(a.sdAab)
		}
		return [4]float32{l, r, tanf(a.sdAab), a.rotation(a.sdAab)}
	}
	ratio := cosf(a.sdAab) / cosf(lastAab)
	lLast := float32(lCoord * cosf(lastAab-a.sdAc))
	l := float32(ratio * lLast)
	r := radSigned(ratio*lLast*tanf(fabsf(lastAab-a.sdAc)), a.sdAc, lastAab)
	if normalize {
		r /= ratio * lLast * tanf(lastAab)
	}
	return [4]float32{l, r, tanf(lastAab), a.rotation(lastAab)}
}

func radIrregularCircular(normalize bool, sides, roundness float32, coord Vec2, a radAngles, lCoord float32) [4]float32 {
	bevelStart := a.sdAab - atanf((1-roundness)*tanf(a.sdAab))
	lastAab, lastSegment := radLast(sides, a)
	innerLastBevelStart := lastAab - atanf((1-roundness)*tanf(lastAab))
	lLastCircleRadius := roundness * tanf(lastAab) / tanf(0.5*(a.sdAab+lastAab))
	cosInner := cosf(lastAab - innerLastBevelStart)
	center := Vec2{
		cosf(innerLastBevelStart)/cosInner - float32(lLastCircleRadius*cosf(lastAab)),
		float32(lLastCircleRadius*sinf(lastAab)) - sinf(innerLastBevelStart)/cosInner,
	}
	outer := Vec2{center.X + float32(lLastCircleRadius*cosf(a.sdAab)), center.Y + float32(lLastCircleRadius*sinf(a.sdAab))}
	xAouter := atanf(outer.Y / outer.X)
	outerAab := a.sdAab - xAouter
	xAc, tauMinusLast := float64(a.xAc), radTau-float64(lastSegment)
	bevelStartAab := a.sdAab - bevelStart
	splineStart := float32((1 - roundness) * bevelStart)
	if a.xAc >= xAouter && xAc < tauMinusLast-float64(xAouter) {
		maxUnit := radMaxUnit(bevelStartAab, splineStart, roundness, bevelStart)
		if (a.sdAc >= bevelStart && a.sdAc < a.sdAnsd-bevelStart) || xAc >= tauMinusLast-float64(bevelStart) || a.xAc < bevelStart {
			l := float32(lCoord * cosf(a.sdAab-a.sdAc))
			r := radSigned(l*tanf(fabsf(a.sdAab-a.sdAc)), a.sdAc, a.sdAab)
			if normalize {
				if xAc >= tauMinusLast-float64(a.sdAab) || a.xAc < a.sdAab {
					eff := 1 - tanf(a.sdAab-xAouter)/tanf(a.sdAab)
					r /= radStraightNormalizer(l, outerAab, float32((1-eff)*xAouter), eff, xAouter)
				} else {
					r /= radStraightNormalizer(l, bevelStartAab, splineStart, roundness, bevelStart)
				}
			}
			return [4]float32{l, r, maxUnit, a.rotation(a.sdAab)}
		}
		l, r := radRounded(normalize, roundness, a, lCoord, bevelStart, bevelStartAab, splineStart)
		return [4]float32{l, r, maxUnit, a.rotation(a.sdAab)}
	}
	innerAlast := lastAab - innerLastBevelStart
	ratio := cosf(a.sdAab) / cosf(lastAab)
	innerSpline := float32((1 - roundness) * innerLastBevelStart)
	innerMaxUnit := tanf(innerAlast) + float32(ratio*(float32(innerSpline*((0.5/ratio)+0.5))+float32(roundness*innerLastBevelStart)))
	if xAc >= tauMinusLast+float64(innerLastBevelStart) && xAc < radTau-float64(innerLastBevelStart) {
		lLast := float32(lCoord * cosf(lastAab-a.sdAc))
		l := float32(ratio * lLast)
		r := radSigned(ratio*lLast*tanf(fabsf(lastAab-a.sdAc)), a.sdAc, lastAab)
		if normalize {
			r /= ratio * radStraightNormalizer(lLast, innerAlast, innerSpline, roundness, innerLastBevelStart)
		}
		return [4]float32{l, r, innerMaxUnit, a.rotation(lastAab)}
	}
	// Irregular rounded part, mirrored around the last angle bisector.
	nearest := atan2f(coord.Y, coord.X)
	if xAc >= tauMinusLast-float64(xAouter) && xAc < radTau-float64(lastAab) {
		nearest += lastSegment
		nearest *= -1
	}
	sc := float32(sinf(nearest)*center.Y) + float32(cosf(nearest)*center.X)
	lCoordRlLast := sc + sqrtf(radSqr(sc)+radSqr(lLastCircleRadius)-radSqr(center.X)-radSqr(center.Y))
	lLast := lCoord / lCoordRlLast
	l := float32(ratio * lLast)
	if nearest < 0 {
		coordAbevel := innerLastBevelStart - fabsf(nearest)
		r := float32(float32(ratio*lCoord) * sinf(innerAlast))
		lc := float32(lCoord * cosf(innerAlast))
		if coordAbevel < innerSpline {
			r += float32(ratio * (float32(lc*coordAbevel) + float32(float32(float32(0.5*(1-lc))*radSqr(coordAbevel))/innerSpline)))
		} else {
			r += float32(ratio * (float32(innerSpline*(float32(0.5*lc)-0.5)) + coordAbevel))
		}
		r = radSigned(r, a.sdAc, lastAab)
		if normalize {
			r /= ratio * radMix(radStraightNormalizer(lLast, innerAlast, innerSpline, roundness, innerLastBevelStart),
				radBevelNormalizer(lCoord, innerAlast, innerSpline, roundness, innerLastBevelStart), coordAbevel/innerLastBevelStart)
		}
		return [4]float32{l, r, innerMaxUnit, a.rotation(lastAab)}
	}
	eff := 1 - tanf(a.sdAab-xAouter)/tanf(a.sdAab)
	outerSpline := float32((1 - eff) * xAouter)
	coordAbevel := xAouter - fabsf(nearest)
	r := radSigned(radBevelParameter(lCoord, outerAab, outerSpline, coordAbevel), a.sdAc, a.sdAab)
	if normalize {
		r /= radMix(radStraightNormalizer(l, outerAab, outerSpline, eff, xAouter),
			radBevelNormalizer(lCoord, outerAab, outerSpline, eff, xAouter), coordAbevel/xAouter)
	}
	return [4]float32{l, r, radMaxUnit(bevelStartAab, splineStart, roundness, bevelStart), a.rotation(a.sdAab)}
}

// RadialTiling evaluates the Radial Tiling node at vector, which it reads in the XY plane; normalize maps the segment coordinates' x to [0, 1].
func RadialTiling(vector Vec3, sides, roundness float32, normalize bool) RadialTilingResult {
	sides = fmaxf(sides, 2)
	roundness = clampf(roundness, 0, 1)
	coord := Vec2{vector.X, vector.Y}
	out := radOut(normalize, sides, roundness, coord)
	id := float32(math.Floor(float64(sides) * (float64(atan2f(coord.Y, coord.X))/radTau + radBelow(coord.Y))))
	return RadialTilingResult{
		SegmentCoordinates: Vec3{out[1], out[0], 0},
		SegmentID:          id,
		SegmentWidth:       out[2],
		SegmentRotation:    out[3],
	}
}
