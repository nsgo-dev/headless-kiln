package sceneclothproxy

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

const clothConstraintInternal = clothConstraintBending + 1

// buildClothInternalSprings ties particles across the inside of the cloth mesh, the manual's Internal Springs: from every particle a ray goes inward against its vertex normal, tilted by a deterministic per-particle angle up to MaxDiversion, and the first surface it meets gives the spring's other end, the corner of the hit triangle nearest the hit. A spring longer than a positive MaxLength, one joining a pair already tied and a duplicate are dropped. The springs come back sorted by their ends, so the solve order is deterministic.
func buildClothInternalSprings(m *scenecore1.ClothMeshData, existing []clothConstraint, opts *scenevertex.ClothInternalNorm) []clothConstraint {
	p := m.Particles
	n := len(p)
	if n == 0 || len(m.ParticleTris) == 0 {
		return nil
	}
	// Area-weighted vertex normals, flipped when the triangles wind inward (a negative enclosed volume about the centroid).
	normals := make([][3]float64, n)
	var c [3]float64
	for _, q := range p {
		c = scenecore1.Add3(c, q)
	}
	c = [3]float64{c[0] / float64(n), c[1] / float64(n), c[2] / float64(n)}
	tris := make([][3][3]float64, len(m.ParticleTris))
	vol6 := 0.0
	lo, hi := p[0], p[0]
	for i, t := range m.ParticleTris {
		a, b, d := p[t[0]], p[t[1]], p[t[2]]
		tris[i] = [3][3]float64{a, b, d}
		cr := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(d, a))
		for _, v := range t {
			normals[v] = scenecore1.Add3(normals[v], cr)
		}
		vol6 += scenecore3.Dot3(scenecore3.Sub3(a, c), scenecore3.Cross3(scenecore3.Sub3(b, c), scenecore3.Sub3(d, c)))
	}
	for _, q := range p {
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], q[k]), max(hi[k], q[k])
		}
	}
	inward := -1.0
	if vol6 < 0 {
		inward = 1
	}
	diag := math.Sqrt(scenecore3.Dot3(scenecore3.Sub3(hi, lo), scenecore3.Sub3(hi, lo)))
	if diag == 0 {
		return nil
	}
	// Hits closer than this belong to the triangles around the ray's own particle.
	tmin := 1e-6 * diag
	bvh := scenecore8.NewSurfaceBVH(tris)

	type pair struct{ a, b int }
	tied := make(map[pair]bool, len(existing)+n)
	for _, e := range existing {
		tied[pair{min(e.a, e.b), max(e.a, e.b)}] = true
	}
	cosMax := math.Cos(opts.MaxDiversion * math.Pi / 180)
	var out []clothConstraint
	for i := range n {
		l := math.Sqrt(scenecore3.Dot3(normals[i], normals[i]))
		if l < 1e-18 {
			continue
		}
		axis := [3]float64{normals[i][0] * inward / l, normals[i][1] * inward / l, normals[i][2] * inward / l}
		dir := clothConeDir(axis, cosMax, scenevertex.ClothHash01(uint64(i), 1), scenevertex.ClothHash01(uint64(i), 2))
		ti, t, ok := bvh.ClosestHit(p[i], dir, tmin, math.Inf(1), -1)
		if !ok {
			continue
		}
		hit := [3]float64{p[i][0] + dir[0]*t, p[i][1] + dir[1]*t, p[i][2] + dir[2]*t}
		j, best := -1, math.Inf(1)
		for _, v := range m.ParticleTris[ti] {
			dv := scenecore3.Sub3(p[v], hit)
			if d2 := scenecore3.Dot3(dv, dv); d2 < best {
				j, best = v, d2
			}
		}
		if j == i {
			continue
		}
		key := pair{min(i, j), max(i, j)}
		if tied[key] {
			continue
		}
		dv := scenecore3.Sub3(p[j], p[i])
		length := math.Sqrt(scenecore3.Dot3(dv, dv))
		if length <= 1e-12 || (opts.MaxLength > 0 && length > opts.MaxLength) {
			continue
		}
		tied[key] = true
		out = append(out, clothConstraint{a: key.a, b: key.b, restLength: length, kind: clothConstraintInternal})
	}
	slices.SortFunc(out, func(x, y clothConstraint) int {
		if x.a != y.a {
			return x.a - y.a
		}
		return x.b - y.b
	})
	return out
}

// clothConeDir returns a unit direction within the cone of cosine half-angle cosMax about the unit axis, picked uniformly over the cone's solid angle by u and v in [0, 1).
func clothConeDir(axis [3]float64, cosMax, u, v float64) [3]float64 {
	cosT := 1 - u*(1-cosMax)
	sinT := math.Sqrt(max(0, 1-cosT*cosT))
	phi := 2 * math.Pi * v
	// Any unit vector not parallel to axis seeds the orthonormal frame.
	seed := [3]float64{1, 0, 0}
	if math.Abs(axis[0]) > 0.9 {
		seed = [3]float64{0, 1, 0}
	}
	e1 := scenecore3.Cross3(axis, seed)
	l := math.Sqrt(scenecore3.Dot3(e1, e1))
	e1 = [3]float64{e1[0] / l, e1[1] / l, e1[2] / l}
	e2 := scenecore3.Cross3(axis, e1)
	s, c := math.Sincos(phi)
	var d [3]float64
	for k := range 3 {
		d[k] = axis[k]*cosT + (e1[k]*c+e2[k]*s)*sinT
	}
	return d
}
