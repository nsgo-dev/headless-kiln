package uikit

import "math"

// look is one drawn box: a body with optional drop shadow, focus ring, outline, 3D lip, shaded face, bevel, metal rim, inner shadow and glow, accent bar, corner studs and corner brackets. Every effect is a function of the distance to the nearest edge and fades out, exactly, within the 9-slice border, so the centre is one flat colour and a stretched sprite matches the box drawn at the larger size.
type look struct {
	pad        [4]float64 // transparent margin around the body: left, top, right, bottom
	radius     [4]float64 // corner radii: top left, top right, bottom right, bottom left
	chamfer    [4]float64 // corner cuts, in the same order
	openBottom bool       // the body runs on past the bottom edge, as a tab joins its panel

	shadow     rgba // drop shadow under the body
	shadowY    float64
	shadowSoft float64

	ring     rgba // focus ring outside the body
	ringW    float64
	ringGap  float64
	ringOnly bool // draw only the ring

	outline  float64
	outlineC rgba

	lip  float64 // depth of the darker underside below the face
	lipC rgba

	face   rgba
	gloss  float64 // how far the top of the face is lightened, fading over glossD
	glossD float64
	shade  float64 // how far the bottom of the face is darkened, fading over shadeD
	shadeD float64

	bevel   float64 // width of the lit and shadowed band inside the outline
	bevelHi rgba
	bevelLo rgba
	invert  bool // sunken: light from below

	rim   float64 // metal band inside the outline, lit by its normal
	rimC  rgba
	line  float64 // dark line inside the rim
	lineC rgba

	inset  float64 // inner shadow depth, heavier along the top
	insetC rgba
	glow   float64 // inner glow width
	glowC  rgba

	bar  float64 // accent bar along the top of the face
	barC rgba

	studR  float64 // corner stud radius
	studAt float64 // stud centre's distance in from the face's corner along both edges
	studC  rgba

	bracket  float64 // reach of the corner brackets from the top-left and bottom-right corners
	bracketW float64
	bracketC rgba
}

func uniform(v float64) [4]float64 { return [4]float64{v, v, v, v} }

// body is the box's outline shape in a w x h unit sprite.
func (l *look) body(w, h float64) shape {
	s := shape{x0: l.pad[0], y0: l.pad[1], x1: w - l.pad[2], y1: h - l.pad[3], radius: l.radius, chamfer: l.chamfer}
	if l.openBottom {
		// Far enough below that the bottom corners never reach the sprite.
		s.y1 = h + 1024
	}
	return s
}

// edge is the depth of the frame (outline, rim and line) inside the face.
func (l *look) edge() float64 { return l.outline + l.rim + l.line }

// draw shades the pixel centred at (x, y) of a w x h unit box, px units wide.
func (l *look) draw(w, h, x, y, px float64) premul {
	var p premul
	body := l.body(w, h)
	db := body.sd(x, y)
	if l.shadow.a > 0 {
		ds := body.offset(0, l.shadowY).sd(x, y)
		soft := max(l.shadowSoft, px)
		p.over(l.shadow, 1-smoothstep(-soft, soft, ds))
	}
	if l.ringW > 0 {
		p.over(l.ring, band(db, -l.ringGap-l.ringW, -l.ringGap, px))
	}
	if l.ringOnly {
		return p
	}
	if l.outline > 0 {
		p.over(l.outlineC, cov(db, px))
	}
	if l.lip > 0 {
		p.over(l.lipC, cov(db+l.outline, px))
	}
	face := body
	if !l.openBottom {
		face.y1 -= l.lip
	}
	df := face.sd(x, y)
	edge := l.edge()
	inner := cov(df+edge, px)

	col := l.face
	if l.gloss > 0 {
		col = col.lighten(l.gloss * fall(y-face.y0-edge, l.glossD))
	}
	if l.shade > 0 && !l.openBottom {
		col = col.darken(l.shade * fall(face.y1-edge-y, l.shadeD))
	}
	if l.outline > 0 || l.rim > 0 || l.line > 0 {
		p.over(col, inner)
	} else {
		p.over(col, cov(df, px))
	}

	var nx, ny float64
	if l.bevel > 0 || l.rim > 0 || l.inset > 0 {
		nx, ny = face.normal(x, y)
	}
	lit := nx*lightDir[0] + ny*lightDir[1]
	if l.invert {
		lit = -lit
	}
	if l.rim > 0 {
		rc := l.rimC.lighten(0.45 * max(lit, 0)).darken(0.35 * max(-lit, 0))
		p.over(rc, band(df, l.outline, l.outline+l.rim, px))
	}
	if l.line > 0 {
		p.over(l.lineC, band(df, l.outline+l.rim, edge, px))
	}
	if l.bevel > 0 {
		bc := band(df, edge, edge+l.bevel, px)
		if lit > 0 {
			p.over(l.bevelHi, bc*lit)
		} else {
			p.over(l.bevelLo, -bc*lit)
		}
	}
	depth := -(df + edge)
	if l.inset > 0 {
		p.over(l.insetC, inner*fall(depth, l.inset)*(0.45+0.55*max(-ny, 0)))
	}
	if l.glow > 0 {
		p.over(l.glowC, inner*fall(depth, l.glow))
	}
	if l.bar > 0 {
		p.over(l.barC, inner*cov(y-(face.y0+edge+l.bar), px))
	}
	if l.studR > 0 {
		for i, c := range [4][2]float64{{face.x0, face.y0}, {face.x1, face.y0}, {face.x1, face.y1}, {face.x0, face.y1}} {
			if l.openBottom && i >= 2 {
				break
			}
			sx, sy := c[0]+l.studAt, c[1]+l.studAt
			if i == 1 || i == 2 {
				sx = c[0] - l.studAt
			}
			if i >= 2 {
				sy = c[1] - l.studAt
			}
			d := math.Hypot(x-sx, y-sy)
			p.over(l.studC.darken(0.7), cov(d-l.studR-0.5, px))
			hl := clamp01(1 - math.Hypot(x-sx+l.studR*0.35, y-sy+l.studR*0.35)/l.studR)
			p.over(l.studC.lighten(0.6*hl).darken(0.3*clamp01((y-sy)/l.studR)), cov(d-l.studR, px))
		}
	}
	if l.bracket > 0 {
		bc := band(db, 0, l.bracketW, px)
		tl := cov((x-body.x0)+(y-body.y0)-l.bracket, px)
		br := 0.0
		if !l.openBottom {
			br = cov((body.x1-x)+(body.y1-y)-l.bracket, px)
		}
		p.over(l.bracketC, bc*max(tl, br))
	}
	return p
}
