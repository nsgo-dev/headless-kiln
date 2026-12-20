package cursorset

import (
	"math"

	ip "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
)

// shape is a built-in cursor: its drawing at frame i of frames, its hotspot in units of the cursor's edge, and the NSGo cursor shown when its image cannot load.
type shape struct {
	name     string
	draw     func(i, frames int) ip.Shape
	hot      [2]float64
	fallback string
	animated bool
}

// The symmetric shapes centre above the middle, leaving the 3d style room for its base and shadow below.
const cx, cy = 0.5, 0.44

func still(body ip.SDF, marks ...ip.SDF) func(int, int) ip.Shape {
	return func(int, int) ip.Shape { return ip.Shape{Body: body, Marks: marks} }
}

// arrowPoly is the classic pointer, its tip at x, y and k units tall.
func arrowPoly(x, y, k float64) ip.SDF {
	pts := [][2]float64{{0, 0}, {0, 0.68}, {0.16, 0.54}, {0.26, 0.77}, {0.36, 0.73}, {0.26, 0.50}, {0.46, 0.50}}
	for i := range pts {
		pts[i] = [2]float64{x + pts[i][0]*k/0.77, y + pts[i][1]*k/0.77}
	}
	return ip.Poly(pts...)
}

// doubleArrow is a two-headed arrow centred on cx, cy, 2*l units long, turned a radians from horizontal.
func doubleArrow(l, a float64) ip.SDF {
	const head, hw, sw = 0.17, 0.15, 0.05
	local := [][2]float64{
		{-l, 0}, {-l + head, -hw}, {-l + head, -sw}, {l - head, -sw}, {l - head, -hw},
		{l, 0}, {l - head, hw}, {l - head, sw}, {-l + head, sw}, {-l + head, hw},
	}
	c, s := math.Cos(a), math.Sin(a)
	pts := make([][2]float64, len(local))
	for i, p := range local {
		pts[i] = [2]float64{cx + p[0]*c - p[1]*s, cy + p[0]*s + p[1]*c}
	}
	return ip.Poly(pts...)
}

// sword is a blade from its tip at tx, ty down and to the right, with a guard, a grip and a pommel.
func sword(tx, ty float64) (ip.SDF, ip.SDF) {
	dx, dy := math.Sqrt2/2, math.Sqrt2/2
	at := func(t, v float64) [2]float64 { return [2]float64{tx + t*dx - v*dy, ty + t*dy + v*dx} }
	blade := ip.Poly(at(0, 0), at(0.1, -0.055), at(0.52, -0.055), at(0.52, 0.055), at(0.1, 0.055))
	g0, g1 := at(0.53, -0.15), at(0.53, 0.15)
	guard := ip.Seg(g0[0], g0[1], g1[0], g1[1], 0.04)
	h0, h1 := at(0.53, 0), at(0.7, 0)
	grip := ip.Seg(h0[0], h0[1], h1[0], h1[1], 0.035)
	p := at(0.75, 0)
	f0, f1 := at(0.12, 0), at(0.48, 0)
	return ip.Union(blade, guard, grip, ip.Circle(p[0], p[1], 0.055)), ip.Seg(f0[0], f0[1], f1[0], f1[1], 0.012)
}

// spinner is the busy ring with frames dots around it, the one at frame i and the one behind it lit.
func spinner(i, frames int) ip.Shape {
	const r, dot = 0.27, 0.055
	sh := ip.Shape{Body: ip.Ring(cx, cy, r, 0.09)}
	n := max(frames, 8)
	for j := range n {
		a := 2*math.Pi*float64(j)/float64(n) - math.Pi/2
		d := ip.Circle(cx+r*math.Cos(a), cy+r*math.Sin(a), dot)
		lead := i * n / max(frames, 1)
		if j == lead || j == (lead+n-1)%n {
			sh.Marks = append(sh.Marks, d)
		} else {
			sh.Dim = append(sh.Dim, d)
		}
	}
	return sh
}

// shapes are the built-in cursors in the order kiln cursor writes them.
var shapes = []shape{
	{name: "arrow", draw: still(arrowPoly(0.14, 0.05, 0.74)), hot: [2]float64{0.14, 0.05}, fallback: "CursorDefault"},
	{name: "pointer", draw: still(
		ip.Union(
			ip.Seg(0.36, 0.13, 0.36, 0.5, 0.075),
			ip.Box(0.48, 0.6, 0.2, 0.15, 0.08),
			ip.Seg(0.5, 0.42, 0.5, 0.5, 0.065),
			ip.Seg(0.62, 0.45, 0.62, 0.52, 0.06),
			ip.Seg(0.72, 0.5, 0.72, 0.56, 0.055),
			ip.Seg(0.22, 0.5, 0.31, 0.62, 0.06),
		),
		ip.Seg(0.435, 0.44, 0.435, 0.56, 0.011),
		ip.Seg(0.56, 0.47, 0.56, 0.57, 0.011),
		ip.Seg(0.67, 0.51, 0.67, 0.58, 0.011),
	), hot: [2]float64{0.36, 0.06}, fallback: "CursorPointer"},
	{name: "grab", draw: still(ip.Union(
		ip.Box(0.5, 0.58, 0.2, 0.16, 0.09),
		ip.Seg(0.36, 0.5, 0.35, 0.2, 0.055),
		ip.Seg(0.46, 0.5, 0.46, 0.14, 0.055),
		ip.Seg(0.56, 0.5, 0.57, 0.16, 0.055),
		ip.Seg(0.65, 0.52, 0.67, 0.24, 0.05),
		ip.Seg(0.32, 0.6, 0.18, 0.44, 0.055),
	)), hot: [2]float64{0.5, 0.5}, fallback: "CursorGrab"},
	{name: "grabbing", draw: still(
		ip.Union(
			ip.Box(0.5, 0.57, 0.21, 0.15, 0.09),
			ip.Circle(0.37, 0.42, 0.065), ip.Circle(0.47, 0.4, 0.065), ip.Circle(0.57, 0.41, 0.065), ip.Circle(0.66, 0.44, 0.06),
		),
		ip.Seg(0.42, 0.4, 0.42, 0.5, 0.011),
		ip.Seg(0.52, 0.4, 0.52, 0.5, 0.011),
		ip.Seg(0.615, 0.42, 0.615, 0.52, 0.011),
		ip.Seg(0.32, 0.58, 0.46, 0.55, 0.014),
	), hot: [2]float64{0.5, 0.5}, fallback: "CursorGrabbing"},
	{name: "crosshair", draw: still(ip.Union(
		ip.Seg(cx, cy-0.32, cx, cy-0.11, 0.04),
		ip.Seg(cx, cy+0.11, cx, cy+0.32, 0.04),
		ip.Seg(cx-0.32, cy, cx-0.11, cy, 0.04),
		ip.Seg(cx+0.11, cy, cx+0.32, cy, 0.04),
		ip.Ring(cx, cy, 0.22, 0.03),
		ip.Circle(cx, cy, 0.04),
	)), hot: [2]float64{cx, cy}, fallback: "CursorCrosshair"},
	{name: "attack", draw: func(int, int) ip.Shape {
		body, fuller := sword(0.1, 0.06)
		return ip.Shape{Body: body, Marks: []ip.SDF{fuller}}
	}, hot: [2]float64{0.1, 0.06}, fallback: "CursorCrosshair"},
	{name: "interact", draw: still(
		ip.Union(arrowPoly(0.14, 0.05, 0.66), ip.Circle(0.64, 0.6, 0.17)),
		ip.Seg(0.64, 0.51, 0.64, 0.6, 0.03),
		ip.Circle(0.64, 0.67, 0.032),
	), hot: [2]float64{0.14, 0.05}, fallback: "CursorPointer"},
	{name: "text", draw: still(ip.Union(
		ip.Seg(cx, 0.12, cx, 0.72, 0.035),
		ip.Seg(cx-0.12, 0.1, cx+0.12, 0.1, 0.03),
		ip.Seg(cx-0.12, 0.74, cx+0.12, 0.74, 0.03),
	)), hot: [2]float64{cx, 0.42}, fallback: "CursorText"},
	{name: "busy", draw: spinner, hot: [2]float64{cx, cy}, fallback: "CursorWait", animated: true},
	{name: "forbidden", draw: still(ip.Union(
		ip.Ring(cx, cy, 0.28, 0.055),
		ip.Seg(cx-0.2, cy-0.2, cx+0.2, cy+0.2, 0.05),
	)), hot: [2]float64{cx, cy}, fallback: "CursorNotAllowed"},
	{name: "resize-ew", draw: still(doubleArrow(0.38, 0)), hot: [2]float64{cx, cy}, fallback: "CursorColResize"},
	{name: "resize-ns", draw: still(doubleArrow(0.36, math.Pi/2)), hot: [2]float64{cx, cy}, fallback: "CursorRowResize"},
	{name: "resize-nwse", draw: still(doubleArrow(0.36, math.Pi/4)), hot: [2]float64{cx, cy}, fallback: "CursorNwseResize"},
	{name: "resize-nesw", draw: still(doubleArrow(0.36, -math.Pi/4)), hot: [2]float64{cx, cy}, fallback: "CursorNeswResize"},
	{name: "move", draw: still(ip.Union(doubleArrow(0.36, 0), doubleArrow(0.36, math.Pi/2))), hot: [2]float64{cx, cy}, fallback: "CursorMove"},
}
