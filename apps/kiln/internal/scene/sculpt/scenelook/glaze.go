package scenelook

import "math"

var (
	// stoneware is the clay a glaze leaves bare at the foot, and slip the pale one that shows through where it is thin.
	stoneware = RGB{0.46, 0.31, 0.19}
	slip      = RGB{0.60, 0.64, 0.66}
)

// The bare foot of a glazed pot is this share of its height, up to mostFoot metres.
const (
	footShare = 0.022
	mostFoot  = 0.012
)

// drawGlaze is a coloured glass that melted over clay and ran: the material's colour where it lies as thick as usual, darker where it pooled low down, in creases and in the runs, paler where it drew back from the rim and other edges, and none on the foot, which potters wipe so that the pot does not stick to the kiln.
func drawGlaze(s *Sample, in *Point, q [3]float64, l *Look) {
	rise, high := math.Inf(1), 0.5
	if tall := in.Top - in.Foot; tall > 0 {
		rise = max(0, in.P[1]-in.Foot)
		high = min(1, rise/tall)
	}
	// On a wall the glaze runs straight down, on a level face it lies in pools.
	wall := 1 - in.Side[1]*in.Side[1]
	sway := 0.08 * noise(scaled(q, 0.6), l.Seed+401)
	down := [3]float64{q[0] + sway, q[1] * 0.035, q[2] - sway}
	broad := l.fbm(in, down, 3.2, 2, 402) * wall
	thin := l.fbm(in, down, 11, 3, 404) * wall
	pool := l.fbm(in, q, 1.1, 3, 408)
	edge := step(0.12, 0.85, in.Curv)
	// A run is a narrow ridge between broad quiet stretches, so its two sides are not alike. It starts below the rim: where the glaze drew back it is too thin to run, and breaks in one even line.
	run := (broad + 0.30*thin*step(-0.35, 0.45, broad)) * (1 - 0.8*edge)
	crease := step(0.1, 0.8, max(-in.Curv, 1.3*(1-in.Open)-0.5))
	thick := 1.08 + 0.15*run + 0.10*pool + 0.42*(0.45-high) - 0.60*edge + 0.40*crease

	bare, bead := 0.0, 0.0
	if foot := min(footShare*(in.Top-in.Foot), mostFoot); foot > 0 {
		// A wiped line wavers slowly, and only the broad runs creep below it: the thin ones would fray it by a texel or two.
		line := foot * max(0.4, 1+0.4*noise(scaled(q, 0.8), l.Seed+412)-0.4*max(0, broad))
		w := max(0.15*foot, in.Texel)
		bare = step(line+w, line-w, rise)
		bead = step(line+2.2*foot, line+0.3*foot, rise) * (1 - bare)
		thick += 0.40 * bead
	}
	thick = max(0.06, thick)

	// It lies as smooth as glass. Even ripples half a degree steep, the least a normal map of 8 bits can hold, would fray the straight edges of what it reflects and break its highlights up into sparks.
	s.Height += l.Scale * ((1-bare)*(0.008+0.005*bead) + bare*0.004*l.fbm(in, q, 14, 3, 420))
	s.Shade = 0.25 * crease
	if s.heightOnly {
		return
	}
	clay, body := stoneware, slip
	if l.Clay != (RGB{}) {
		clay, body = l.Clay, l.Clay.toward(slip, 0.35)
	}
	// Light crosses the glass twice, so its colour deepens with the power of the thickness.
	col := s.Color
	for k := range col {
		col[k] = body[k] * math.Pow(max(col[k], 1e-3)/body[k], thick)
	}
	// Iron in the clay bleeds through in a few dark specks.
	if l.see(in, 0.05) > 0 {
		c := cells(scaled(q, 5.5), l.Seed+424)
		if size := 5*unit01(c.id) - 4.2; size > 0 {
			col = col.toward(col.mul(RGB{0.42, 0.30, 0.22}), 0.75*l.see(in, 0.05)*step(0.05+0.09*size, 0.02, c.centre))
		}
	}
	grit := l.fbm(in, q, 9, 4, 428)
	s.Color = col.toward(clay.times(1+0.5*grit), bare)
	s.Rough = lerp(s.Rough+0.10*edge*s.Rough/0.2+0.03*pool, 0.88, bare)
	s.Metal *= 1 - bare
}
