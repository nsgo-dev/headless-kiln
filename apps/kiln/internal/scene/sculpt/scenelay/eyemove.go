package scenelay

import "math"

// lookReach is how far a full look moves the iris, in half-heights, and lookRim where between the eye's middle and its outline the drawing stays put.
const (
	lookReach = .3
	lookRim   = .9
)

// foldReach is how much of the face over and under a painted eye stretches as it closes, short of the brow, and foldSide how far past its corners, in half-heights.
const (
	foldReach = .3
	foldSide  = .35
	// foldCorner is where the line of a shut eye ends, as a share of the way to the corners.
	foldCorner = .9
)

// outline is how far over the middle the eye's outline is at x, or under it, in half-heights: 0 past the corners.
func (a *EyeArt) outline(x float64, over bool) float64 {
	sign := 1.0
	if !over {
		sign = -1
	}
	if a.gauge(x, 0) >= 1 {
		return 0
	}
	lo, hi := 0.0, 1.5
	for range 24 {
		if m := (lo + hi) / 2; a.gauge(x, sign*m) < 1 {
			lo = m
		} else {
			hi = m
		}
	}
	return lo
}

// fold is where (x, y) of a painted eye's drawing, in the eye's own axes, goes as the eye closes: the lid line or the lashes come down as the line of a closed eye, the rest of the drawing folds up under them, and the skin over and under it stretches after.
func (a *EyeArt) fold(x, y float64) float64 {
	c := min(max(x/a.Aspect, -1), 1)
	at := c * a.Aspect
	// Near a corner the whole column folds, a lash that reaches past it too, or both would hang on the shut line's end.
	col := min(max(at, -foldCorner*a.Aspect), foldCorner*a.Aspect)
	top, bottom := a.outline(col, true), -a.outline(col, false)
	// The dark band that becomes the line, from inner to outer.
	inner, outer := top-max(a.Top, .12)*top, top+.02
	if a.Lash > 0 {
		inner, outer = top-.02, top+.17*a.Lash+.05
	}
	under := bottom - .04
	line := shutLine(c)
	half := .3 * max(outer-inner, .12)
	flat := line - half - .02
	// Each row is a height of the open eye and where it lies shut.
	rows := [...][2]float64{{under - foldReach, under - foldReach}, {under, flat}, {inner, line - half}, {outer, line + half}, {outer + foldReach, outer + foldReach}}
	to := y
	for i := 1; i < len(rows); i++ {
		if lo, hi := rows[i-1], rows[i]; y >= lo[0] && y < hi[0] {
			to = lo[1] + (y-lo[0])/(hi[0]-lo[0])*(hi[1]-lo[1])
			break
		}
	}
	return y + (to-y)*(1-smooth((math.Abs(x)-a.Aspect)/foldSide))
}

// look is where (x, y) of the drawing goes as the iris moves by (dx, dy): all of it in the middle, and less the nearer it is to the outline.
func (a *EyeArt) look(x, y, dx, dy float64) (float64, float64) {
	r := a.gauge(x, y) / lookRim
	if r >= 1 {
		return x, y
	}
	k := (1 - r*r) * (1 - r*r)
	return x + k*dx, y + k*dy
}

// onFace is where p of the face under a painted eye lies in the eye's own axes, and how much of the eye's motion it takes: none where it is another surface in front of or behind the face.
func (e *Eye) onFace(p Vec) (x, y, share float64) {
	s, t, w := e.local(p)
	if max(math.Abs(s), math.Abs(t)) > 4*e.half {
		return 0, 0, 0
	}
	x, y = e.art.turn(e.place(s, t))
	return x, y, 1 - smooth((math.Abs(w-e.height(s, t))/e.half-.35)/.3)
}

// slide is p moved along the face from (x, y) to (x2, y2) of the eye's own axes, as high over it as it was.
func (e *Eye) slide(p Vec, x, y, x2, y2, share float64) Vec {
	if x == x2 && y == y2 || share <= 0 {
		return p
	}
	s, t := e.unplace(e.art.turnBack(x, y))
	s2, t2 := e.unplace(e.art.turnBack(x2, y2))
	return add(p, mul(sub(e.world(s2, t2, e.height(s2, t2)), e.world(s, t, e.height(s, t))), share))
}

// Fold is where p of the face goes when the eye painted there closes.
func (e *Eye) Fold(p Vec) Vec {
	x, y, share := e.onFace(p)
	if share <= 0 {
		return p
	}
	return e.slide(p, x, y, x, e.art.fold(x, y), share)
}

// The longest edges of a face under a painted eye, in half-heights: along its outline, short enough for the lids to stay lines as they close, and in the rest of the drawing.
const (
	foldOutline = .13
	foldEdge    = .35
)

// FoldEdge is how long the face's edges may be at p, in metres, for the eye painted there to fold up as it closes; ok is whether p is where the face folds.
func (e *Eye) FoldEdge(p Vec) (edge float64, ok bool) {
	x, y, share := e.onFace(p)
	a := e.art
	// As high as the face stretches over the eye and under it.
	over, under := 1.1+.17*a.Lash+foldReach, 1.1+foldReach
	if share <= 0 || math.Abs(x) > a.Aspect+foldSide || y > over || y < -under {
		return 0, false
	}
	if g := a.gauge(x, y); math.Abs(g-1) < .16 || a.Lash > 0 && y > 0 && g >= 1 && g < 1.25 {
		return foldOutline * e.half, true
	}
	return foldEdge * e.half, true
}

// Look is where p of the eye, and the normal n there, go as its iris moves by dx to the viewer's right and dy up, each from -1 to 1 for as far as an eye turns; mirrored is whether p is on the eye's reflection.
func (e *Eye) Look(p, n Vec, dx, dy float64, mirrored bool) (q, m Vec) {
	if mirrored && e.flip {
		dx = -dx
	}
	s, c := math.Sincos(e.art.Tilt)
	dx, dy = e.out*dx*lookReach, dy*lookReach
	dx, dy = dx*c+dy*s, dy*c-dx*s
	if e.Painted() {
		x, y, share := e.onFace(p)
		if share <= 0 {
			return p, n
		}
		x2, y2 := e.art.look(x, y, dx, dy)
		return e.slide(p, x, y, x2, y2, share), n
	}
	x, y, r, z := e.spot(p)
	if z < 0 || r >= lookRim {
		return p, n
	}
	x, y = e.art.look(x, y, dx, dy)
	r = min(e.art.gauge(x, y), 1)
	u, v := e.unplace(e.art.turnBack(x, y))
	q = e.world(u, v, e.base(u, v, r)+e.bulge*math.Sqrt(1-r*r)*e.half)
	return q, e.normal(q, true)
}
