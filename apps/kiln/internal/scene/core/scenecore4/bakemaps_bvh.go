package scenecore4

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
)

type BakeTex texsample.Sampler

func (t *BakeTex) SampleBilinear(u, v float64, srgb bool) [4]float64 {
	return (*texsample.Sampler)(t).Sample(u, v, srgb)
}

// sample reads t at c, blending the three projections of a triplanar coordinate by their weights.
func (t *BakeTex) Sample(c *scenecore1.BakeCoord, srgb bool) [4]float64 {
	if !c.Triplanar {
		return t.SampleBilinear(c.Uv[0], c.Uv[1], srgb)
	}
	var out [4]float64
	for k := range 3 {
		if c.W[k] == 0 {
			continue
		}
		s := t.SampleBilinear(c.Uvs[k][0], c.Uvs[k][1], srgb)
		for ch := range 4 {
			out[ch] += c.W[k] * s[ch]
		}
	}
	return out
}

// closestPointOnTri returns the closest point on triangle (a, b, c) to p and its barycentric (u, v) where q = (1-u-v)*a + u*b + v*c.
func ClosestPointOnTri(p, a, b, c [3]float64) (q [3]float64, u, v float64) {
	ab := scenecore3.Sub3(b, a)
	ac := scenecore3.Sub3(c, a)
	ap := scenecore3.Sub3(p, a)
	d1 := scenecore3.Dot3(ab, ap)
	d2 := scenecore3.Dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, 0, 0
	}
	bp := scenecore3.Sub3(p, b)
	d3 := scenecore3.Dot3(ab, bp)
	d4 := scenecore3.Dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, 1, 0
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		w := d1 / (d1 - d3)
		return [3]float64{a[0] + w*ab[0], a[1] + w*ab[1], a[2] + w*ab[2]}, w, 0
	}
	cp := scenecore3.Sub3(p, c)
	d5 := scenecore3.Dot3(ab, cp)
	d6 := scenecore3.Dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, 0, 1
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}, 0, w
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		bc := scenecore3.Sub3(c, b)
		return [3]float64{b[0] + w*bc[0], b[1] + w*bc[1], b[2] + w*bc[2]}, 1 - w, w
	}
	denom := 1.0 / (va + vb + vc)
	u = vb * denom
	v = vc * denom
	q = [3]float64{
		a[0] + u*ab[0] + v*ac[0],
		a[1] + u*ab[1] + v*ac[1],
		a[2] + u*ab[2] + v*ac[2],
	}
	return q, u, v
}
