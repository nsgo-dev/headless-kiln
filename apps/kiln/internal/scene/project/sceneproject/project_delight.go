package sceneproject

import (
	"context"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// ProjectDelightReport is the lighting ProjectBake found baked into the model's own texture and divided out of it: log-luminance modelled per colour region as a constant plus a light from Light (world space, unit), whose swing between the surface facing it and facing away is Directional, plus Occlusion times the ambient occlusion's shortfall from 1. Explained is the share of the log-luminance variance within regions the model accounts for.
type ProjectDelightReport struct {
	Light       [3]float64 `json:"light"`
	Directional float64    `json:"directional"`
	Occlusion   float64    `json:"occlusion"`
	Explained   float64    `json:"explained"`
	Regions     int        `json:"regions"`
}

// Delighting settings: the ambient occlusion's reach as a share of the model's diagonal and its rays per vertex, the colour clusters per part group before merging, the most a texel may be brightened or darkened, the texels the fit reads at most, and how near two clusters' chromaticities must be to merge into one region.
const (
	DelightAOReach      = 0.08
	delightAORays       = 48
	delightRegions      = 8
	delightMaxGain      = 4.0
	delightMaxFitTex    = 400000
	delightMergeChroma  = 0.04
	delightLightnessKey = 0.25
)

// projectVertexAO is every part vertex's ambient occlusion over the parts' own surface: the share of delightAORays cosine-weighted rays from the vertex, along its normal, that leave without meeting surface within reach.
func ProjectVertexAO(ctx context.Context, parts []ProjectPart, bvh *sceneassembly.BakeBVH, reach, eps float64) ([][]float32, error) {
	out := make([][]float32, len(parts))
	for pi, pp := range parts {
		ao := make([]float32, len(pp.Pos))
		if err := scenesculpt.ParallelChunksCtx(ctx, len(pp.Pos), func(lo, hi int) {
			for v := lo; v < hi; v++ {
				n := pp.Nrm[v]
				ao[v] = float32(sceneassembly.TraceHitAO(bvh, pp.Pos[v], n, n, reach, eps, delightAORays, v, pi, 0))
			}
		}); err != nil {
			return nil, err
		}
		out[pi] = ao
	}
	return out, nil
}

// delightTexel is what delighting reads at one surface texel: its unit world normal, ambient occlusion and colour region.
type DelightTexel struct {
	N      [3]float32 `json:"-" yaml:"-" xml:"-"`
	Ao     float32
	Region int32 `json:"-" yaml:"-" xml:"-"`
}

// delightBase divides the lighting a generator baked into base (linear RGB per texel) out of it, at strength 0..1, where tex[o].region >= 0. It fits log luminance per texel as a constant per region plus β · normal plus γ (occlusion - 1), the fixed-effects least squares that leaves each region its own albedo, reweighted twice to discount texels the model does not explain (painted detail such as eyes and trims); then it multiplies each texel by exp(m - β · n - γ (occlusion - 1)) to the power strength, m the median of β · n over the fitted texels, within a factor of delightMaxGain either way, which brings every texel to the brightness of its region at the median facing, unoccluded, darkening baked highlights as it lifts shadows, and keeps its hue. A channel pushed past 1 scales the texel's colour back to keep the hue. Sums run in a fixed order, so the result depends only on the inputs.
func DelightBase(base []float32, tex []DelightTexel, strength float64) ProjectDelightReport {
	var rep ProjectDelightReport
	var idx []int
	for o, t := range tex {
		if t.Region >= 0 {
			idx = append(idx, o)
		}
	}
	if len(idx) == 0 || strength <= 0 {
		return rep
	}
	stride := max(1, len(idx)/delightMaxFitTex)
	nReg := int32(0)
	for _, o := range idx {
		nReg = max(nReg, tex[o].Region+1)
	}
	type sample struct {
		x      [4]float64
		y      float64
		region int32
	}
	var ss []sample
	for i := 0; i < len(idx); i += stride {
		o := idx[i]
		lum := 0.2126*float64(base[3*o]) + 0.7152*float64(base[3*o+1]) + 0.0722*float64(base[3*o+2])
		if lum < 0.004 {
			continue
		}
		t := tex[o]
		ss = append(ss, sample{x: [4]float64{float64(t.N[0]), float64(t.N[1]), float64(t.N[2]), float64(t.Ao) - 1}, y: math.Log(lum), region: t.Region})
	}
	if len(ss) < 64 {
		return rep
	}
	wt := make([]float64, len(ss))
	for i := range wt {
		wt[i] = 1
	}
	var beta [4]float64
	var explained float64
	for pass := range 3 {
		// Weighted region means of the features and the log luminance.
		mx := make([][4]float64, nReg)
		my := make([]float64, nReg)
		mw := make([]float64, nReg)
		for i, s := range ss {
			r := s.region
			for k := range 4 {
				mx[r][k] += wt[i] * s.x[k]
			}
			my[r] += wt[i] * s.y
			mw[r] += wt[i]
		}
		for r := range nReg {
			if mw[r] > 0 {
				for k := range 4 {
					mx[r][k] /= mw[r]
				}
				my[r] /= mw[r]
			}
		}
		var a [4][4]float64
		var bv [4]float64
		for i, s := range ss {
			var xc [4]float64
			for k := range 4 {
				xc[k] = s.x[k] - mx[s.region][k]
			}
			yc := s.y - my[s.region]
			for j := range 4 {
				for k := range 4 {
					a[j][k] += wt[i] * xc[j] * xc[k]
				}
				bv[j] += wt[i] * xc[j] * yc
			}
		}
		beta = solve4(a, bv)
		// Residuals give the next weights (Huber at 0.15 in log luminance) and the share explained.
		var ssRes, ssTot float64
		for i, s := range ss {
			yc := s.y - my[s.region]
			pred := 0.0
			for k := range 4 {
				pred += beta[k] * (s.x[k] - mx[s.region][k])
			}
			res := yc - pred
			ssRes += wt[i] * res * res
			ssTot += wt[i] * yc * yc
			if pass < 2 {
				wt[i] = 1 / max(1, math.Abs(res)/0.15)
			}
		}
		if ssTot > 0 {
			explained = 1 - ssRes/ssTot
		}
	}
	gamma := max(beta[3], 0)
	dir := [3]float64{beta[0], beta[1], beta[2]}
	swing := scenesculpt.Norm3(dir)
	facing := make([]float64, len(ss))
	for i, s := range ss {
		facing[i] = beta[0]*s.x[0] + beta[1]*s.x[1] + beta[2]*s.x[2]
	}
	slices.Sort(facing)
	mid := facing[len(facing)/2]
	rep.Directional = scenecore3.Round4Topo(2 * swing)
	rep.Occlusion = scenecore3.Round4Topo(gamma)
	rep.Explained = scenecore3.Round4Topo(max(explained, 0))
	rep.Regions = int(nReg)
	if swing > 0 {
		u := scenesculpt.Unit3(dir)
		rep.Light = [3]float64{scenecore3.Round4Topo(u[0]), scenecore3.Round4Topo(u[1]), scenecore3.Round4Topo(u[2])}
	}
	scenesculpt.ParallelChunks(len(idx), func(lo, hi int) {
		for _, o := range idx[lo:hi] {
			t := tex[o]
			logS := beta[0]*float64(t.N[0]) + beta[1]*float64(t.N[1]) + beta[2]*float64(t.N[2]) + gamma*(float64(t.Ao)-1)
			g := min(max(math.Exp(strength*(mid-logS)), 1/delightMaxGain), delightMaxGain)
			c := [3]float64{float64(base[3*o]) * g, float64(base[3*o+1]) * g, float64(base[3*o+2]) * g}
			if m := max(c[0], c[1], c[2]); m > 1 {
				c = scenesculpt.Scale3(c, 1/m)
			}
			base[3*o], base[3*o+1], base[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
		}
	})
	return rep
}

// solve4 solves a x = b by Gaussian elimination with partial pivoting, after adding a small ridge to a's diagonal so a feature that never varies (a model without occlusion) gets a zero coefficient.
func solve4(a [4][4]float64, b [4]float64) [4]float64 {
	tr := 0.0
	for k := range 4 {
		tr += a[k][k]
	}
	for k := range 4 {
		a[k][k] += 1e-9*tr + 1e-12
	}
	for c := range 4 {
		p := c
		for r := c + 1; r < 4; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		a[c], a[p] = a[p], a[c]
		b[c], b[p] = b[p], b[c]
		for r := c + 1; r < 4; r++ {
			f := a[r][c] / a[c][c]
			for k := c; k < 4; k++ {
				a[r][k] -= f * a[c][k]
			}
			b[r] -= f * b[c]
		}
	}
	var x [4]float64
	for c := 3; c >= 0; c-- {
		s := b[c]
		for k := c + 1; k < 4; k++ {
			s -= a[c][k] * x[k]
		}
		x[c] = s / a[c][c]
	}
	return x
}

// delightRegionsOf groups the surface texels' colours (base, linear RGB) into regions within each part group (group[o], 0 when the model has no parts; -1 off the surface) and returns each texel's region, -1 off the surface. Regions must not follow the shading, or the per-region constants of delightBase's fit absorb the lighting it fits: so kmeansLab clusters, into delightRegions, each colour's chromaticity (Oklab a and b over L, which scaling a linear colour leaves alone) with its log lightness weighted by delightLightnessKey, and clusters whose chromaticities lie within delightMergeChroma and whose lightness differs by less than delightMaxGain in luminance merge into one region, which joins the bands shading splits one material into while keeping black apart from white. At most 65536 texels per group, at a fixed stride, choose the centres.
func DelightRegionsOf(base []float32, group []int8) []int32 {
	out := make([]int32, len(group))
	key := func(o int) [3]float64 {
		c := scenecore3.LinearToOklab([3]float64{float64(base[3*o]), float64(base[3*o+1]), float64(base[3*o+2])})
		l := max(c[0], 0.05)
		return [3]float64{c[1] / l, c[2] / l, delightLightnessKey * math.Log(l)}
	}
	byGroup := map[int8][]int{}
	var groups []int8
	for o, g := range group {
		out[o] = -1
		if g < 0 {
			continue
		}
		if _, ok := byGroup[g]; !ok {
			groups = append(groups, g)
		}
		byGroup[g] = append(byGroup[g], o)
	}
	maxDL := delightLightnessKey * math.Log(delightMaxGain) / 3 // Oklab L is the cube root of a luminance ratio
	next := int32(0)
	for _, g := range groups {
		texels := byGroup[g]
		stride := max(1, len(texels)/65536)
		var samples [][3]float64
		for i := 0; i < len(texels); i += stride {
			samples = append(samples, key(texels[i]))
		}
		centres := kmeansLab(samples, delightRegions)
		// Merge near clusters, single linkage over the centres in order.
		root := make([]int, len(centres))
		for i := range root {
			root[i] = i
		}
		find := func(i int) int {
			for root[i] != i {
				i = root[i]
			}
			return i
		}
		for i := range centres {
			for j := i + 1; j < len(centres); j++ {
				a, b := centres[i], centres[j]
				if math.Hypot(a[0]-b[0], a[1]-b[1]) < delightMergeChroma && math.Abs(a[2]-b[2]) < maxDL {
					if ri, rj := find(i), find(j); ri != rj {
						root[max(ri, rj)] = min(ri, rj)
					}
				}
			}
		}
		region := make([]int32, len(centres))
		ids := map[int]int32{}
		for i := range centres {
			r := find(i)
			id, ok := ids[r]
			if !ok {
				id = next
				ids[r] = id
				next++
			}
			region[i] = id
		}
		scenesculpt.ParallelChunks(len(texels), func(lo, hi int) {
			for _, o := range texels[lo:hi] {
				out[o] = region[scenecore5.NearestLab(centres, key(o))]
			}
		})
	}
	return out
}

// repairHairSkin recolours, in base (linear RGB per texel), what a generator painted across the hair line: skin-group texels whose colour is hair-like, or has the hair's hue at any lightness (hairHue) so its shaded tones leave no stain, take the skin's seed colour and hair texels whose colour is skin-like take the hair's, blended in by how much nearer the wrong seed is, so the boundary stays soft. keep marks texels to leave, such as around the eyes, whose irises may be the hair's colour. It returns the number of texels changed.
func RepairHairSkin(base []float32, group []int8, keep []bool, cls partClassifier) int {
	hair, skin := scenecore3.OklabToLinear(cls.hair), scenecore3.OklabToLinear(cls.skin)
	changed := 0
	for o, g := range group {
		if (g != GroupSkin && g != GroupHair) || keep[o] {
			continue
		}
		c := [3]float64{float64(base[3*o]), float64(base[3*o+1]), float64(base[3*o+2])}
		lab := scenecore3.LinearToOklab(c)
		dh, ds := partDist(lab, cls.hair), partDist(lab, cls.skin)
		var to [3]float64
		var t float64
		switch {
		case g == GroupSkin && cls.HairLike(lab):
			to, t = skin, (ds-dh)/max(ds, 1e-6)
		case g == GroupSkin && cls.HairHue(lab):
			// The hair's shaded or lit tones, outside hairLike's lightness window, would stay as stains.
			to, t = skin, 1
		case g == GroupHair && cls.SkinLike(lab):
			to, t = hair, (dh-ds)/max(dh, 1e-6)
		default:
			continue
		}
		t = sceneproctex.Smoothstep(0, 0.35, t)
		if t <= 0 {
			continue
		}
		c = scenecore1.Add3(c, scenesculpt.Scale3(scenecore3.Sub3(to, c), t))
		base[3*o], base[3*o+1], base[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
		changed++
	}
	return changed
}

// atlasCharts is each texel's UV chart, numbered across meshes, or -1 off the surface: the triangles of a mesh linked through shared vertices, as an unwrap that splits vertices along its seams leaves them.
func AtlasCharts(uvMeshes []MeshIndices, tris []scenesculpt.AtlasTri, owner []int32) []int32 {
	base := make([]int32, len(uvMeshes)+1)
	roots := make([][]int32, len(uvMeshes))
	for mi, m := range uvMeshes {
		parent := make([]int32, m.Verts)
		for i := range parent {
			parent[i] = int32(i)
		}
		var find func(int32) int32
		find = func(x int32) int32 {
			for parent[x] != x {
				parent[x] = parent[parent[x]]
				x = parent[x]
			}
			return x
		}
		for t := range m.Tris {
			vi := CornerIdx(m.Idx, t)
			a := find(int32(vi[0]))
			for k := 1; k < 3; k++ {
				if b := find(int32(vi[k])); b != a {
					parent[b] = a
				}
			}
		}
		roots[mi] = make([]int32, m.Verts)
		for v := range roots[mi] {
			roots[mi][v] = find(int32(v))
		}
		base[mi+1] = base[mi] + int32(m.Verts)
	}
	out := make([]int32, len(owner))
	for o, own := range owner {
		out[o] = -1
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		var t scenesculpt.AtlasTri
		if own < 0 {
			t = tris[-own-2]
		} else {
			t = tris[own]
		}
		out[o] = base[t.Mesh] + roots[t.Mesh][t.Idx[0]]
	}
	return out
}

// meshIndices is a mesh's vertex count and triangle list, all atlasCharts reads of it.
type MeshIndices struct {
	Verts, Tris int `json:"-" yaml:"-" xml:"-"`
	Idx         []uint32
}

// matchFillMin is how many texels a region needs seen by the views before matchFill moves its colour all the way; fewer move it in proportion.
const matchFillMin = 512

// matchFill moves each colour region of the fill (fill, linear RGB per texel) towards the views' palette, so where the fill takes over from the views their colours meet rather than patch: per region (regions[o], -1 off the surface), the mean Oklab colour of the views (view) over the texels they paint with at least four times the fill's weight (wsum[o] >= 4 prior) minus the fill's mean there shifts every fill texel of the region, scaled down for a region with fewer than matchFillMin such texels. It returns the number of regions it moved. Sums run in a fixed order, so the result depends only on the inputs.
func MatchFill(fill, view, wsum []float32, regions []int32, prior float64) int {
	nReg := int32(0)
	for _, r := range regions {
		nReg = max(nReg, r+1)
	}
	type acc struct {
		v, f [3]float64
		n    int
	}
	accs := make([]acc, nReg)
	lab := func(lin []float32, o int) [3]float64 {
		return scenecore3.LinearToOklab([3]float64{float64(lin[3*o]), float64(lin[3*o+1]), float64(lin[3*o+2])})
	}
	for o, r := range regions {
		if r < 0 || float64(wsum[o]) < 4*prior {
			continue
		}
		a := &accs[r]
		a.v = scenecore1.Add3(a.v, lab(view, o))
		a.f = scenecore1.Add3(a.f, lab(fill, o))
		a.n++
	}
	shift := make([][3]float64, nReg)
	moved := 0
	for r, a := range accs {
		if a.n == 0 {
			continue
		}
		d := scenesculpt.Scale3(scenecore3.Sub3(a.v, a.f), 1/float64(a.n))
		shift[r] = scenesculpt.Scale3(d, min(1, float64(a.n)/matchFillMin))
		moved++
	}
	scenesculpt.ParallelChunks(len(regions), func(lo, hi int) {
		for o := lo; o < hi; o++ {
			r := regions[o]
			if r < 0 || shift[r] == ([3]float64{}) {
				continue
			}
			c := scenecore3.OklabToLinear(scenecore1.Add3(lab(fill, o), shift[r]))
			fill[3*o], fill[3*o+1], fill[3*o+2] = float32(max(c[0], 0)), float32(max(c[1], 0)), float32(max(c[2], 0))
		}
	})
	return moved
}
