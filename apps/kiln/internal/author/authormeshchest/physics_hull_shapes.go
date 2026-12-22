package authormeshchest

import (
	"math"
)

// --- Axis selection, cylinder, oriented box and UV sphere colliders ---

// phullFixedAxis returns the world axis an -axis value of x, y or z fixes, or false for auto.
func phullFixedAxis(axis string) (phullVec3, bool) {
	switch axis {
	case "x":
		return phullVec3{1, 0, 0}, true
	case "y":
		return phullVec3{0, 1, 0}, true
	case "z":
		return phullVec3{0, 0, 1}, true
	default:
		return phullVec3{}, false
	}
}

type phullCylinderParams struct {
	center     phullVec3
	axis       phullVec3
	radius     float64
	halfHeight float64
	volume     float64
}

// phullFitCylinderAlongAxis fits the tightest capped cylinder along axis that encloses pts.
func phullFitCylinderAlongAxis(pts []phullVec3, axis phullVec3) phullCylinderParams {
	axis = phullCanonicalAxis(axis)
	u, w, cu, cw, r, pt, _ := phullAxisCircle(pts, axis)
	tLo, tHi := math.Inf(1), math.Inf(-1)
	for _, t := range pt {
		tLo = min(tLo, t)
		tHi = max(tHi, t)
	}
	halfHeight := 0.5 * (tHi - tLo)
	center := u.Scale(cu).Add(w.Scale(cw)).Add(axis.Scale(0.5 * (tLo + tHi)))
	return phullCylinderParams{
		center:     center,
		axis:       axis,
		radius:     r,
		halfHeight: halfHeight,
		volume:     math.Pi * r * r * 2 * halfHeight,
	}
}

// phullFitCylinder fits a cylinder along each of Y, Z, X and the principal axis and keeps the one of least volume.
func phullFitCylinder(pts []phullVec3) phullCylinderParams {
	candidates := []phullVec3{{0, 1, 0}, {0, 0, 1}, {1, 0, 0}}
	if pcaAxis, ok := phullPrincipalAxis(pts); ok {
		candidates = append(candidates, pcaAxis)
	}
	var best phullCylinderParams
	bestVol := math.Inf(1)
	for _, ax := range candidates {
		c := phullFitCylinderAlongAxis(pts, ax)
		if c.volume < bestVol-1e-9 {
			bestVol = c.volume
			best = c
		}
	}
	return best
}

func phullBuildCylinderEntry(verts []phullVec3, margin float64, axis string, segments int) PhysicsHullEntry {
	var cyl phullCylinderParams
	if ax, ok := phullFixedAxis(axis); ok {
		cyl = phullFitCylinderAlongAxis(verts, ax)
	} else {
		cyl = phullFitCylinder(verts)
	}
	radius := max(1e-5, cyl.radius+margin)
	halfHeight := max(1e-5, cyl.halfHeight+margin)
	if segments <= 0 {
		segments = DefaultPhysicsHullSegments
	}
	cv, ct := phullMakeCylinderMesh(cyl.center, cyl.axis, radius, halfHeight, segments)
	bb := phullPointsBBox(cv)
	return PhysicsHullEntry{
		Type:       string(PhysicsHullModeCylinder),
		Center:     cyl.center.toArr6(),
		Extents:    bb.extents().toArr6(),
		Axis:       cyl.axis.toArr6(),
		Radius:     phullRound6(radius),
		HalfHeight: phullRound6(halfHeight),
		Height:     phullRound6(2 * halfHeight),
		Volume:     phullRound6(math.Pi * radius * radius * 2 * halfHeight),
		Vertices:   len(cv),
		Triangles:  len(ct),
		Bounds:     phullToBounds(bb),
		verts:      cv,
		tris:       ct,
	}
}

// phullMakeCylinderMesh builds a closed cylinder of segs sides: a top and a bottom ring and one centre vertex per cap. The rings circumscribe the circle of radius, so the prism encloses the cylinder it stands for.
func phullMakeCylinderMesh(center, axis phullVec3, radius, halfHeight float64, segs int) ([]phullVec3, [][3]int) {
	u, w := phullOrthonormalBasis(axis)
	radius /= math.Cos(math.Pi / float64(segs))
	verts := make([]phullVec3, 0, 2*segs+2)
	tris := make([][3]int, 0, 4*segs)
	for _, h := range []float64{halfHeight, -halfHeight} {
		for s := range segs {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			verts = append(verts, center.Add(axis.Scale(h)).Add(u.Scale(radius*math.Cos(theta))).Add(w.Scale(radius*math.Sin(theta))))
		}
	}
	top := len(verts)
	verts = append(verts, center.Add(axis.Scale(halfHeight)))
	bot := len(verts)
	verts = append(verts, center.Sub(axis.Scale(halfHeight)))
	for s := range segs {
		sn := (s + 1) % segs
		tris = append(tris,
			[3]int{s, segs + s, segs + sn},
			[3]int{s, segs + sn, sn},
			[3]int{top, s, sn},
			[3]int{bot, segs + sn, segs + s},
		)
	}
	return phullEnsureOutwardWinding(verts, tris)
}

// phullBuildOBBEntry fits a box along the principal axes of verts: the eigenvectors of their covariance, ordered from the largest spread, made right-handed.
func phullBuildOBBEntry(verts []phullVec3, margin float64) PhysicsHullEntry {
	axes := phullPrincipalAxes(phullDedupePoints(verts))
	lo := phullVec3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := phullVec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range verts {
		for k := range 3 {
			p := v.Dot(axes[k])
			lo.setAxis(k, min(lo.Axis(k), p))
			hi.setAxis(k, max(hi.Axis(k), p))
		}
	}
	var center, half phullVec3
	for k := range 3 {
		center = center.Add(axes[k].Scale(0.5 * (lo.Axis(k) + hi.Axis(k))))
		half.setAxis(k, max(1e-5, 0.5*(hi.Axis(k)-lo.Axis(k))+margin))
	}
	local := phullBBox{min: half.Scale(-1), max: half, valid: true}
	lv, lt := phullMakeBoxMesh(local)
	bv := make([]phullVec3, len(lv))
	for i, p := range lv {
		bv[i] = center.Add(axes[0].Scale(p.x)).Add(axes[1].Scale(p.y)).Add(axes[2].Scale(p.z))
	}
	bv, bt := phullEnsureOutwardWinding(bv, lt)
	bb := phullPointsBBox(bv)
	q := phullAxesToQuat(axes)
	return PhysicsHullEntry{
		Type:      string(PhysicsHullModeOBB),
		Center:    center.toArr6(),
		Extents:   half.Scale(2).toArr6(),
		Rotation:  []float64{phullRound6(q[0]), phullRound6(q[1]), phullRound6(q[2]), phullRound6(q[3])},
		Volume:    phullRound6(8 * half.x * half.y * half.z),
		Vertices:  len(bv),
		Triangles: len(bt),
		Bounds:    phullToBounds(bb),
		verts:     bv,
		tris:      bt,
	}
}

// phullPrincipalAxes returns a deterministic right-handed orthonormal basis of eigenvectors of the covariance of pts, from the largest eigenvalue to the smallest, each with its first non-zero component positive.
func phullPrincipalAxes(pts []phullVec3) [3]phullVec3 {
	identity := [3]phullVec3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	if len(pts) == 0 {
		return identity
	}
	var mean phullVec3
	for _, p := range pts {
		mean = mean.Add(p)
	}
	mean = mean.Scale(1.0 / float64(len(pts)))
	var a [3][3]float64
	for _, p := range pts {
		d := p.Sub(mean)
		a[0][0] += d.x * d.x
		a[0][1] += d.x * d.y
		a[0][2] += d.x * d.z
		a[1][1] += d.y * d.y
		a[1][2] += d.y * d.z
		a[2][2] += d.z * d.z
	}
	inv := 1.0 / float64(len(pts))
	for i := range 3 {
		for j := i; j < 3; j++ {
			a[i][j] *= inv
		}
	}
	a[1][0], a[2][0], a[2][1] = a[0][1], a[0][2], a[1][2]

	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 50 {
		p, q := 0, 1
		maxOff := math.Abs(a[0][1])
		if x := math.Abs(a[0][2]); x > maxOff {
			p, q, maxOff = 0, 2, x
		}
		if x := math.Abs(a[1][2]); x > maxOff {
			p, q, maxOff = 1, 2, x
		}
		if maxOff < 1e-15 {
			break
		}
		app, aqq, apq := a[p][p], a[q][q], a[p][q]
		tau := (aqq - app) / (2.0 * apq)
		var t float64
		if tau >= 0 {
			t = 1.0 / (tau + math.Sqrt(1.0+tau*tau))
		} else {
			t = -1.0 / (-tau + math.Sqrt(1.0+tau*tau))
		}
		c := 1.0 / math.Sqrt(1.0+t*t)
		s := t * c
		a[p][p] = app - t*apq
		a[q][q] = aqq + t*apq
		a[p][q], a[q][p] = 0, 0
		r := 3 - p - q
		arp, arq := a[r][p], a[r][q]
		a[r][p] = c*arp - s*arq
		a[p][r] = a[r][p]
		a[r][q] = s*arp + c*arq
		a[q][r] = a[r][q]
		for i := range 3 {
			vip, viq := v[i][p], v[i][q]
			v[i][p] = c*vip - s*viq
			v[i][q] = s*vip + c*viq
		}
	}

	type eig struct {
		val float64
		vec phullVec3
	}
	eigs := [3]eig{
		{a[0][0], phullVec3{v[0][0], v[1][0], v[2][0]}.Normalize()},
		{a[1][1], phullVec3{v[0][1], v[1][1], v[2][1]}.Normalize()},
		{a[2][2], phullVec3{v[0][2], v[1][2], v[2][2]}.Normalize()},
	}
	for i := range 3 {
		for j := i + 1; j < 3; j++ {
			if eigs[j].val > eigs[i].val {
				eigs[i], eigs[j] = eigs[j], eigs[i]
			}
		}
	}
	e0 := phullCanonSign(eigs[0].vec)
	e1 := phullCanonSign(eigs[1].vec.Sub(e0.Scale(eigs[1].vec.Dot(e0))).Normalize())
	e2 := e0.Cross(e1).Normalize()
	if e0.LenSq() == 0 || e1.LenSq() == 0 || e2.LenSq() == 0 {
		return identity
	}
	return [3]phullVec3{e0, e1, e2}
}

// phullCanonSign flips v so that its first non-zero component is positive.
func phullCanonSign(v phullVec3) phullVec3 {
	for k := range 3 {
		if c := v.Axis(k); math.Abs(c) > 1e-12 {
			if c < 0 {
				return v.Scale(-1)
			}
			return v
		}
	}
	return v
}

// phullAxesToQuat converts the right-handed orthonormal basis whose columns are axes into a unit xyzw quaternion with w >= 0.
func phullAxesToQuat(axes [3]phullVec3) [4]float64 {
	m00, m01, m02 := axes[0].x, axes[1].x, axes[2].x
	m10, m11, m12 := axes[0].y, axes[1].y, axes[2].y
	m20, m21, m22 := axes[0].z, axes[1].z, axes[2].z
	var x, y, z, w float64
	switch trace := m00 + m11 + m22; {
	case trace > 0:
		s := 2.0 * math.Sqrt(trace+1.0)
		w, x, y, z = 0.25*s, (m21-m12)/s, (m02-m20)/s, (m10-m01)/s
	case m00 > m11 && m00 > m22:
		s := 2.0 * math.Sqrt(1.0+m00-m11-m22)
		w, x, y, z = (m21-m12)/s, 0.25*s, (m01+m10)/s, (m02+m20)/s
	case m11 > m22:
		s := 2.0 * math.Sqrt(1.0+m11-m00-m22)
		w, x, y, z = (m02-m20)/s, (m01+m10)/s, 0.25*s, (m12+m21)/s
	default:
		s := 2.0 * math.Sqrt(1.0+m22-m00-m11)
		w, x, y, z = (m10-m01)/s, (m02+m20)/s, (m12+m21)/s, 0.25*s
	}
	l := math.Sqrt(x*x + y*y + z*z + w*w)
	if l <= 1e-12 {
		return [4]float64{0, 0, 0, 1}
	}
	x, y, z, w = x/l, y/l, z/l, w/l
	if w < 0 {
		x, y, z, w = -x, -y, -z, -w
	}
	return [4]float64{x, y, z, w}
}

// phullMakeUVSphere builds a closed UV sphere of segs segments around and max(2, segs/2) rings from pole to pole.
func phullMakeUVSphere(center phullVec3, radius float64, segs int) ([]phullVec3, [][3]int) {
	rings := max(2, segs/2)
	verts := []phullVec3{center.Add(phullVec3{0, radius, 0})}
	for r := 1; r < rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		y, rad := radius*math.Cos(phi), radius*math.Sin(phi)
		for s := range segs {
			theta := 2.0 * math.Pi * float64(s) / float64(segs)
			verts = append(verts, center.Add(phullVec3{rad * math.Cos(theta), y, rad * math.Sin(theta)}))
		}
	}
	bot := len(verts)
	verts = append(verts, center.Add(phullVec3{0, -radius, 0}))
	ring := func(r, s int) int { return 1 + (r-1)*segs + s%segs }
	var tris [][3]int
	for s := range segs {
		tris = append(tris, [3]int{0, ring(1, s+1), ring(1, s)})
	}
	for r := 1; r+1 < rings; r++ {
		for s := range segs {
			tris = append(tris,
				[3]int{ring(r, s), ring(r, s+1), ring(r+1, s+1)},
				[3]int{ring(r, s), ring(r+1, s+1), ring(r+1, s)},
			)
		}
	}
	for s := range segs {
		tris = append(tris, [3]int{bot, ring(rings-1, s), ring(rings-1, s+1)})
	}
	return phullEnsureOutwardWinding(verts, tris)
}

// phullEstimateMeshVolume returns the enclosed volume of tris, or the volume of bb when the mesh is open or flat and encloses next to nothing.
func phullEstimateMeshVolume(tris []phullTri, bb phullBBox) float64 {
	sum := 0.0
	for _, t := range tris {
		sum += t.v[0].Dot(t.v[1].Cross(t.v[2]))
	}
	if vol := math.Abs(sum) / 6.0; vol > 1e-12 {
		return vol
	}
	return bb.volume()
}
