package quakemap

import "math"

// paraxialAxes is Quake's baseaxis table (qbsp's TextureAxisFromPlane, which TrenchBroom's ParaxialUVCoordSystem copies): for each of floor, ceiling, west, east, south and north walls, the normal it best matches and the texture's S and T axes.
var paraxialAxes = [6][3]Vec3{
	{{0, 0, 1}, {1, 0, 0}, {0, -1, 0}},
	{{0, 0, -1}, {1, 0, 0}, {0, -1, 0}},
	{{1, 0, 0}, {0, 1, 0}, {0, 0, -1}},
	{{-1, 0, 0}, {0, 1, 0}, {0, 0, -1}},
	{{0, 1, 0}, {1, 0, 0}, {0, 0, -1}},
	{{0, -1, 0}, {1, 0, 0}, {0, 0, -1}},
}

// ParaxialAxes returns the unrotated texture axes Quake projects a face with normal n along: those of the first table entry whose normal n is closest to.
func ParaxialAxes(n Vec3) (s, t Vec3) {
	best, bi := 0.0, 0
	for i, a := range paraxialAxes {
		if d := n.Dot(a[0]); d > best {
			best, bi = d, i
		}
	}
	return paraxialAxes[bi][1], paraxialAxes[bi][2]
}

// TexelAxes returns the face's texture projection as two affine rows: a point p lands at texel (S·p + s, T·p + t), before dividing by the texture's size. A Valve 220 face scales its stored axes; a classic face takes the paraxial axes of its plane, turned by Rotation degrees as qbsp turns them, then scaled. A zero scale counts as 1.
func (f *Face) TexelAxes() (S Vec3, s float64, T Vec3, t float64) {
	sx, sy := f.Scale[0], f.Scale[1]
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	if f.Valve {
		return f.UAxis.Scale(1 / sx), f.Offset[0], f.VAxis.Scale(1 / sy), f.Offset[1]
	}
	p, _ := f.Plane()
	u, v := ParaxialAxes(p.Normal)
	var sinv, cosv float64
	switch f.Rotation {
	case 0:
		cosv = 1
	case 90:
		sinv = 1
	case 180:
		cosv = -1
	case 270:
		sinv = -1
	default:
		r := f.Rotation * math.Pi / 180
		sinv, cosv = math.Sin(r), math.Cos(r)
	}
	// qbsp rotates within the two axes the S and T vectors use.
	sv, tv := firstNonZero(u), firstNonZero(v)
	axes := [2]Vec3{u, v}
	for i := range axes {
		ns := cosv*axes[i][sv] - sinv*axes[i][tv]
		nt := sinv*axes[i][sv] + cosv*axes[i][tv]
		axes[i][sv], axes[i][tv] = ns, nt
	}
	return axes[0].Scale(1 / sx), f.Offset[0], axes[1].Scale(1 / sy), f.Offset[1]
}

func firstNonZero(v Vec3) int {
	for i, c := range v {
		if c != 0 {
			return i
		}
	}
	return 0
}

// Texel returns the texel coordinates the face's projection gives p; divided by the texture's width and height they are the UV TrenchBroom draws, V running down the image.
func (f *Face) Texel(p Vec3) (float64, float64) {
	S, s, T, t := f.TexelAxes()
	return S.Dot(p) + s, T.Dot(p) + t
}
