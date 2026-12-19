package sceneassembly

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// bakeBevel rounds the hard edges of the surface a bake samples, as Cycles' Bevel shader node does: it averages the face normals found within a radius of each point, so the normal map bends toward the neighbouring face near every edge without a high-poly bevel.
type bakeBevel struct {
	radius float64
	// cosSharp is the cosine of the sharp angle: a face whose normal lies closer than that to the shaded face's counts as the shaded face itself, so only edges sharper than the angle round.
	cosSharp float64
	// disk holds the fixed sample pattern: per sample, the axis (0 the face normal, 1 and 2 its tangents) and the unit-disk offset.
	disk []bakeBevelSample
	// pick is the share of disk cast along each axis, about Cycles' split of half along the normal and a quarter along each tangent.
	pick [3]float64
}

type bakeBevelSample struct {
	axis   int
	du, dv float64
}

// newBakeBevel lays out samples rays (8..256) over three Fibonacci disks, the same for every texel so the bake stays deterministic and free of per-texel noise. Each tangent disk holds its points in opposite pairs and the second is the first mirrored across the normal, so a straight edge bevels alike on both sides and along either tangent.
func newBakeBevel(radius float64, samples int, sharpDeg float64) *bakeBevel {
	if radius <= 0 || samples <= 0 {
		return nil
	}
	// A coplanar neighbour whose normal differs only by rounding still counts as the shaded face, so flat faces keep their normal exactly.
	bv := &bakeBevel{radius: radius, cosSharp: min(math.Cos(sharpDeg*math.Pi/180), 1-1e-9)}
	pairs := max(samples/8, 1)
	n0 := max(samples-4*pairs, 1)
	total := float64(n0 + 4*pairs)
	bv.pick = [3]float64{float64(n0) / total, 2 * float64(pairs) / total, 2 * float64(pairs) / total}
	golden := math.Pi * (3 - math.Sqrt(5))
	for j := range n0 {
		r := math.Sqrt((float64(j) + 0.5) / float64(n0))
		phi := float64(j) * golden
		bv.disk = append(bv.disk, bakeBevelSample{axis: 0, du: r * math.Cos(phi), dv: r * math.Sin(phi)})
	}
	for j := range pairs {
		r := math.Sqrt((float64(j) + 0.5) / float64(pairs))
		// The offset keeps every point off the disk's axes, where a chord would graze the shaded face's plane.
		phi := float64(j)*golden + 0.3
		du, dv := r*math.Cos(phi), r*math.Sin(phi)
		bv.disk = append(bv.disk,
			bakeBevelSample{axis: 1, du: du, dv: dv}, bakeBevelSample{axis: 1, du: -du, dv: -dv},
			bakeBevelSample{axis: 2, du: dv, dv: du}, bakeBevelSample{axis: 2, du: -dv, dv: -du})
	}
	return bv
}

// normal returns the bevelled geometric normal at p on a face with unit normal ng, and false when no edge lies within the radius, so the caller keeps its normal bit for bit.
// Each sample casts a chord through the sphere of the radius along one local axis, from a point on the disk across it, and every face the chord crosses within the radius adds its normal, weighted by Cycles' cubic falloff and a power-heuristic weight over the three axes.
func (bv *bakeBevel) Normal(b *BakeBVH, p, ng [3]float64) ([3]float64, bool) {
	t, s := scenesculpt.OrthoBasis(ng)
	axes := [3][3]float64{ng, t, s}
	r2 := bv.radius * bv.radius
	var sum [3]float64
	bent := false
	for _, smp := range bv.disk {
		a := axes[smp.axis]
		u, v := axes[(smp.axis+1)%3], axes[(smp.axis+2)%3]
		du, dv := smp.du*bv.radius, smp.dv*bv.radius
		h := math.Sqrt(max(r2-du*du-dv*dv, 0))
		var orig [3]float64
		for k := range 3 {
			orig[k] = p[k] + du*u[k] + dv*v[k] + h*a[k]
		}
		dir := scenesculpt.Scale3(a, -1)
		b.eachHit(orig, dir, 0, 2*h, func(ti int, tHit float64) {
			tri := &b.Tris[ti]
			var d2 float64
			for k := range 3 {
				dk := orig[k] + tHit*dir[k] - p[k]
				d2 += dk * dk
			}
			if d2 > r2 {
				return
			}
			n := tri.Fn
			if scenecore3.Dot3(n, ng) >= bv.cosSharp {
				n = ng
			}
			var pdf [3]float64
			var pdfSq float64
			for k := range 3 {
				pdf[k] = bv.pick[k] * math.Abs(scenecore3.Dot3(axes[k], tri.Fn))
				pdfSq += pdf[k] * pdf[k]
			}
			if pdfSq <= 0 {
				return
			}
			fall := 1 - math.Sqrt(d2)/bv.radius
			w := pdf[smp.axis] / pdfSq * fall * fall * fall
			if n != ng {
				bent = true
			}
			sum[0] += w * n[0]
			sum[1] += w * n[1]
			sum[2] += w * n[2]
		})
	}
	if !bent || scenecore3.Dot3(sum, sum) < 1e-24 {
		return ng, false
	}
	return scenesculpt.Unit3(sum), true
}

// rotateBetween turns v by the rotation that carries unit vector from onto unit vector to (Rodrigues), so a bevel bends a shading normal by as much as it bends the face normal.
func rotateBetween(from, to, v [3]float64) [3]float64 {
	axis := scenecore3.Cross3(from, to)
	sinA := math.Sqrt(scenecore3.Dot3(axis, axis))
	cosA := scenecore3.Dot3(from, to)
	if sinA < 1e-12 {
		if cosA > 0 {
			return v
		}
		return to
	}
	axis = scenesculpt.Scale3(axis, 1/sinA)
	kv := scenecore3.Cross3(axis, v)
	kkv := scenecore3.Dot3(axis, v) * (1 - cosA)
	return scenesculpt.Unit3([3]float64{
		v[0]*cosA + kv[0]*sinA + axis[0]*kkv,
		v[1]*cosA + kv[1]*sinA + axis[1]*kkv,
		v[2]*cosA + kv[2]*sinA + axis[2]*kkv,
	})
}
