package hairgen

import (
	"math"
	"slices"
)

// StyleName is the hairstyle template Build lays out: a wavy bob parted to one side, its fringe swept across the forehead from the parting, two locks either side framing the cheeks in front of the ears, outer and back locks waving down to the shoulders with their tips flaring out and curling, all over a scalp cover, with an ahoge. The views only fit it: the head's size, the hair's width and length and the parting's side.
const StyleName = "wavy-bob-sidepart"

// styler lays the template's locks over the head template.
type styler struct {
	h            *Hair
	scalp        *cylMap
	thick, headM float64
	top          float64 // the scalp's top
	ear, chin    float64 // the eyes' height, where the head's sides give way to the hanging locks, and the chin's
	end          float64 // how low the outer and back locks hang
	low          [cylTurns]float64
}

// headR is the head template's distance from the axis at th and y; below the template, the lowest distance it has at th, as if the skull ran on down.
func (st *styler) headR(th, y float64) float64 {
	c := st.scalp
	for yy := y; yy < st.top+c.dy; yy += c.dy {
		if v, ok := c.at(th, yy); ok && v > 0 {
			return v
		}
	}
	// Over the crown, where the angle misses the template's few top rows, the nearest row under it.
	for yy := y; yy > y-0.2*st.headM; yy -= c.dy {
		if v, ok := c.at(th, yy); ok && v > 0 {
			return v
		}
	}
	return 0.01
}

// env is where the outer locks lie at th and y: a hair's thickness over the skull above the ears, and below them out to the width the views' hair reaches at its ends, narrow at the cheeks and flaring toward the shoulders.
func (st *styler) env(th, y float64) float64 {
	// Fuller over the crown than at the ears, as a bob sits.
	over := st.headR(th, max(y, st.ear)) + st.thick*lerp(1.8, 2.4, smoothstep(st.ear, st.top, y))
	if y >= st.ear {
		return over
	}
	i := int(math.Floor(th/(2*math.Pi)*cylTurns+cylTurns)) % cylTurns
	f := smoothstep(st.ear, st.end, y)
	// Narrow down past the jaw, then out.
	return lerp(over, st.low[i], f*f) - 0.15*st.thick*math.Sin(math.Pi*f)
}

// lockSpec is one lock of the template: from root angle th0 and height y0 down to th1 and y1, w wide at most, waving wave either side over periods, its tip curling out by curl and lying lift over the locks under it.
type lockSpec struct {
	kind              Kind
	th0, th1, y0, y1  float64
	w, wave, periods  float64
	curl, lift, phase float64
}

// lock sweeps one lock: a rounded lens down its guide curve, sunk under the scalp cover at its root, tapering to a point that flicks out.
func (st *styler) lock(l lockSpec) Clump {
	const n = 36
	pts := make([]V3, n+1)
	ths := make([]float64, n+1)
	for k := range pts {
		t := float64(k) / n
		y := lerp(l.y0, l.y1, t)
		r0 := st.env(lerp(l.th0, l.th1, t), y)
		// The wave runs across the lock, growing down it, so it hangs straight from the crown and loosens toward the shoulders.
		sway := l.wave * math.Sin(2*math.Pi*l.periods*t+l.phase) * smoothstep(0.2, 0.6, t)
		th := lerp(l.th0, l.th1, smoothstep(0, 1, t)) + sway/max(r0, 0.03)
		r := st.env(th, y) + l.lift + l.curl*math.Pow(t, 3)
		r -= (1 - smoothstep(0, 0.12, t)) * (l.lift + 0.6*st.thick)
		pts[k], ths[k] = st.h.shell.point(th, y, r), th
	}
	rings := make([]ring, n+1)
	for k := range pts {
		t := float64(k) / n
		var tan V3
		switch {
		case k == 0:
			tan = sub(pts[1], pts[0])
		case k == n:
			tan = sub(pts[n], pts[n-1])
		default:
			tan = sub(pts[k+1], pts[k-1])
		}
		tan = norm(tan)
		radial := norm(V3{math.Sin(ths[k]), 0, math.Cos(ths[k])})
		side := norm(cross(radial, tan))
		out := norm(cross(tan, side))
		w := l.w * (0.5 + 0.5*smoothstep(0, 0.25, t)) * (1 - 0.85*smoothstep(0.7, 1, t))
		// Round across a strand's width, but a wide lock only as thick as hair lies.
		rings[k] = ring{p: pts[k], side: side, out: out, w: w, bulge: min(0.3*w, 0.35*st.thick), inner: min(0.15*w, 0.2*st.thick), v0: 0}
	}
	return sweepRibbon(l.kind, rings)
}

// buildStyle lays the template's locks, outside the fringe, which buildFace sweeps, and the scalp cover, fitted to the head template and the views: partSide is the parting's side, hairline the height the template is painted hair above on the forehead.
func (h *Hair) buildStyle(sp Spec, scalp *cylMap, headM, thick, partSide, hairline float64) {
	s := h.shell
	st := &styler{h: h, scalp: scalp, thick: thick, headM: headM, chin: sp.Chin}
	st.top = scalp.y0
	for j := scalp.ny - 1; j >= 0; j-- {
		hit := false
		for i := range scalp.nt {
			if scalp.present[j*scalp.nt+i] {
				hit = true
				break
			}
		}
		if hit {
			st.top = scalp.y(j)
			break
		}
	}
	_, chinPx := sp.Frame.Pixel(0, sp.Chin)
	st.ear = sp.eyeY(h.front.top, chinPx-h.front.top)
	// The locks hang as low as the views' hair does round the sides and back, on the median.
	var ends []float64
	for i := range cylTurns {
		th := scalp.angle(i)
		if math.Cos(th) < 0.2 {
			ends = append(ends, s.bottomAt(th))
		}
	}
	st.end = median(ends)
	// The width the views' hair reaches toward its ends, kept between the head's and a little past it.
	yLow := lerp(st.end, st.ear, 0.2)
	for i := range cylTurns {
		th := scalp.angle(i)
		over := st.headR(th, st.ear) + 1.8*thick
		st.low[i] = min(max(s.rhoAt(th, yLow)+0.5*thick, over), over+0.5*headM)
	}
	h.style = st
	ps := partSide
	deg := math.Pi / 180
	// th measured toward the parting's side.
	at := func(d float64) float64 { return math.Mod(ps*d*deg+4*math.Pi, 2*math.Pi) }
	crown := st.top - 0.03*headM
	var specs []lockSpec
	// Back and outer locks, from the crown to the shoulders, round the back.
	for k, d := range []float64{100, 125, 150, 175, -160, -135, -110} {
		w := []float64{0.42, 0.46, 0.5, 0.5, 0.48, 0.46, 0.42}[k]
		specs = append(specs, lockSpec{
			kind: KindBack, th0: at(d), th1: at(d + 6*math.Copysign(1, d)), y0: crown, y1: st.end - 0.02*headM*float64(k%3),
			w: w * headM, wave: 0.05 * headM, periods: 1.25, curl: 0.12 * headM, lift: 0.004 * float64(k%2), phase: float64(k) * 1.3,
		})
	}
	// Two locks either side framing the cheeks in front of the ears, the outer one longer.
	for _, sd := range []float64{1, -1} {
		for j, d := range []float64{74, 90} {
			y1 := lerp(st.end, sp.Chin, 0.55) - 0.04*headM*float64(j)
			specs = append(specs, lockSpec{
				kind: KindSide, th0: at(sd * (d - 14)), th1: at(sd * d), y0: crown - 0.06*headM, y1: y1,
				w: (0.2 + 0.05*float64(j)) * headM, wave: 0.035 * headM, periods: 1, curl: 0.08 * headM, lift: 0.01 + 0.004*float64(1-j), phase: 0.7 + sd,
			})
		}
	}
	for _, l := range specs {
		if sp.wants(l.kind) {
			h.Clumps = append(h.Clumps, st.lock(l))
		}
	}
	h.Cap, h.capBottom = st.cover(hairline)
}

// cover builds the scalp cover under every lock: the skull a little out, from the crown down to the painted hairline over the forehead, the ears at the sides and the nape behind, in the hair's lit colour so a gap between locks shows hair.
func (st *styler) cover(hairline float64) (Mesh, []float64) {
	var m Mesh
	s := st.h.shell
	front := hairline - capMargin
	if hairline == 0 {
		front = st.ear + 0.25*st.headM
	}
	const rows = 40
	start := make([]int, capCols)
	bottoms := make([]float64, capCols)
	for i := range capCols {
		th := (float64(i) + 0.5) / capCols * 2 * math.Pi
		c := math.Cos(th)
		yb := lerp(front, st.ear, smoothstep(0.55, 0.2, c))
		yb = lerp(yb, st.chin+0.05*st.headM, smoothstep(0, -0.6, c))
		bottoms[i] = yb
		start[i] = len(m.Pos)
		arc := 0.0
		var prev V3
		for r := 0; r <= rows; r++ {
			y := lerp(st.top, yb, float64(r)/rows)
			p := s.point(th, y, st.headR(th, y)+0.5*st.thick)
			if r > 0 {
				arc += length(sub(p, prev))
			}
			prev = p
			m.vertex(p, [2]float64{0.25, arc / vScale})
		}
	}
	top := m.vertex(V3{s.ax, st.top + 0.5*st.thick, s.az}, [2]float64{0.25, 0})
	for i := range capCols {
		a, b := start[i], start[(i+1)%capCols]
		m.Tris = append(m.Tris, [3]int{top, b, a})
		for r := range rows {
			m.Tris = append(m.Tris, [3]int{a + r, b + r, a + r + 1}, [3]int{a + r + 1, b + r, b + r + 1})
		}
	}
	m.smoothNormals(func(v int) V3 { return V3{0, 1, 0} })
	return m, bottoms
}

// median is the middle of vs, zero for none.
func median(vs []float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	vs = slices.Clone(vs)
	slices.Sort(vs)
	return vs[len(vs)/2]
}
