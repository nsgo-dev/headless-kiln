package sceneassembly

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeDrawableName returns the canonical name of a drawable for mesh-name matching.
func bakeDrawableName(d *scenemodel.Drawable) string {
	if d == nil {
		return ""
	}
	if d.Object != "" {
		return d.Object
	}
	if d.Node != nil {
		return d.Node.Name
	}
	return ""
}

// bakePartBaseName strips common high/low-poly naming suffixes (_low, _high, _lp, _hp,
// -low, -high, -lp, -hp, case-insensitive) and returns the lowercase base name.
func bakePartBaseName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	if s == "" {
		return ""
	}
	for _, suf := range []string{"_high", "_low", "_hp", "_lp", "-high", "-low", "-hp", "-lp"} {
		if base, ok := strings.CutSuffix(s, suf); ok && base != "" {
			return base
		}
	}
	return s
}

// buildPartBVHs builds per-base-name sub-BVHs that share full's triangles and materials, so multi-part bakes with MatchByName avoid cross-part ray bleeding without duplicating geometry.
func buildPartBVHs(full *BakeBVH) map[string]*BakeBVH {
	grouped := make(map[string][]int)
	for _, r := range full.runs {
		for ti := r.from; ti < r.to; ti++ {
			grouped[r.name] = append(grouped[r.name], ti)
		}
	}
	out := make(map[string]*BakeBVH, len(grouped))
	for name, indices := range grouped {
		sub := &BakeBVH{
			Tris:       full.Tris,
			mats:       full.mats,
			extras:     full.extras,
			colors:     full.colors,
			second:     full.second,
			curv:       full.curv,
			TriIndices: indices,
			MinB:       [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			MaxB:       [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
		for _, ti := range indices {
			tr := &full.Tris[ti]
			for k := range 3 {
				sub.MinB[k] = min(sub.MinB[k], tr.V0[k], tr.V1[k], tr.V2[k])
				sub.MaxB[k] = max(sub.MaxB[k], tr.V0[k], tr.V1[k], tr.V2[k])
			}
		}
		ext := scenecore3.Sub3(sub.MaxB, sub.MinB)
		sub.Diag = math.Sqrt(scenecore3.Dot3(ext, ext))
		out[name] = sub
	}
	return out
}

// traceHitAOAndBent traces deterministic cosine-weighted hemisphere rays from hitPos along normal nh, answered by tr against bvh, returning both the scalar ambient occlusion in [0, 1] and the normalized average unoccluded world-space direction (bent normal, falling back to nh when fully occluded).
func traceHitAOAndBent(tr *bakeTracer, bvh *BakeBVH, hitPos, nh, geomN [3]float64, aoDist, eps float64, samples, x, y, sub int) (float64, [3]float64) {
	if samples <= 0 {
		return 1.0, nh
	}
	orig := [3]float64{
		hitPos[0] + eps*geomN[0],
		hitPos[1] + eps*geomN[1],
		hitPos[2] + eps*geomN[2],
	}
	g := tr.gather(bvh, orig, nh, geomN, hashTexelAngle(x, y, sub), eps, aoDist, samples)
	var bentSum [3]float64
	for i := range samples {
		if !g.occluded(i) {
			dir := g.dir(i)
			bentSum[0] += dir[0]
			bentSum[1] += dir[1]
			bentSum[2] += dir[2]
		}
	}
	ao := g.openness()
	if scenecore3.Dot3(bentSum, bentSum) > 1e-12 {
		return ao, scenesculpt.Unit3(bentSum)
	}
	return ao, nh
}

// traceHitThickness traces deterministic cosine-weighted rays into the inverted-normal hemisphere, answered by tr against bvh, to estimate local mesh thickness in [0, 1] (0 = paper thin, 1 = >= maxDist).
func traceHitThickness(tr *bakeTracer, bvh *BakeBVH, hitPos, nh, geomN [3]float64, maxDist, eps float64, samples, x, y, sub int) float64 {
	if samples <= 0 || maxDist <= 0 {
		return 1.0
	}
	invN := scenesculpt.Scale3(nh, -1)
	invGeom := scenesculpt.Scale3(geomN, -1)
	orig := [3]float64{
		hitPos[0] + eps*invGeom[0],
		hitPos[1] + eps*invGeom[1],
		hitPos[2] + eps*invGeom[2],
	}
	rays := tr.rays(samples)
	fillHemisphereRays(rays, orig, invN, invGeom, hashTexelAngle(x, y, sub^0x517cc1b7), eps, maxDist)
	for i := range rays {
		rays[i].ref = rays[i].dir
	}
	tr.trace(bvh, rays)
	invSamples := 1.0 / float64(samples)

	sum := 0.0
	for i := range rays {
		if rays[i].ok {
			sum += scenesculpt.ClampF64(rays[i].hit.T/maxDist, 0, 1)
		} else {
			sum += 1.0
		}
	}
	return scenesculpt.ClampF64(sum*invSamples, 0, 1)
}

// traceHitCavity computes a distinct micro-concavity / short-range crevice mask in [0, 1] (1 = open or convex surface, 0 = deep tight crevice) using short-range hemisphere rays, answered by tr against bvh, modulated by local concave dihedral curvature.
func traceHitCavity(tr *bakeTracer, bvh *BakeBVH, hitPos, nh, geomN [3]float64, curv, cavityDist, eps float64, samples, x, y, sub int) float64 {
	localAO := 1.0
	if samples > 0 && cavityDist > eps {
		orig := [3]float64{
			hitPos[0] + eps*geomN[0],
			hitPos[1] + eps*geomN[1],
			hitPos[2] + eps*geomN[2],
		}
		localAO = tr.gather(bvh, orig, nh, geomN, hashTexelAngle(x, y, sub^0x3c6ef372), eps, cavityDist, samples).openness()
	}
	// Emphasize concave dihedral folds (curv < 0) without darkening convex ridges or flat planes.
	concave := scenesculpt.ClampF64(1.0+min(curv, 0)*0.5, 0, 1)
	return scenesculpt.ClampF64(localAO*concave, 0, 1)
}

// BakeIDMode chooses what one flat colour of the material-id map stands for on the high-poly input.
type BakeIDMode string

const (
	// BakeIDMaterial colours each high-poly material, so parts sharing one material share its colour.
	BakeIDMaterial BakeIDMode = "material"
	// BakeIDPart colours each visible high-poly object.
	BakeIDPart BakeIDMode = "part"
	// BakeIDIsland colours each UV island of the high-poly mesh, or each connected piece of a part without UVs.
	BakeIDIsland BakeIDMode = "island"
)

// ParseBakeIDMode validates an -id-mode value; empty selects BakeIDMaterial.
func ParseBakeIDMode(spec string) (BakeIDMode, error) {
	switch m := BakeIDMode(strings.ToLower(strings.TrimSpace(spec))); m {
	case "":
		return BakeIDMaterial, nil
	case BakeIDMaterial, BakeIDPart, BakeIDIsland:
		return m, nil
	default:
		return "", fmt.Errorf("unknown id mode %q (valid: material, part, island)", spec)
	}
}

// meshIslands labels each triangle of m (in index order) with the root of its island: triangles join across an edge whose ends are welded, a vertex welding to another that shares its position and, when uvs is set, its UV, so a UV seam splits islands while a split normal does not.
func MeshIslands(m *render3d.Mesh, uvs bool) []int {
	n := len(m.Positions)
	var tris [][3]int
	if len(m.Indices) >= 3 {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			tris = append(tris, [3]int{int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])})
		}
	} else {
		for t := 0; t+2 < n; t += 3 {
			tris = append(tris, [3]int{t, t + 1, t + 2})
		}
	}
	parent := make([]int, len(tris))
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		// The lower index becomes the root, so labels do not depend on union order.
		if rb < ra {
			ra, rb = rb, ra
		}
		parent[rb] = ra
	}
	type weldKey struct{ x, y, z, u, v uint32 }
	weld := make(map[weldKey]int, n)
	welded := make([]int, n)
	for i, p := range m.Positions {
		k := weldKey{x: math.Float32bits(p.X), y: math.Float32bits(p.Y), z: math.Float32bits(p.Z)}
		if uvs {
			k.u, k.v = math.Float32bits(m.UVs[i].X), math.Float32bits(m.UVs[i].Y)
		}
		w, ok := weld[k]
		if !ok {
			w = len(weld)
			weld[k] = w
		}
		welded[i] = w
	}
	edges := make(map[[2]int]int, len(tris)*3/2)
	for ti, tr := range tris {
		if tr[0] >= n || tr[1] >= n || tr[2] >= n {
			continue
		}
		for e := range 3 {
			a, b := welded[tr[e]], welded[tr[(e+1)%3]]
			if b < a {
				a, b = b, a
			}
			if first, ok := edges[[2]int{a, b}]; ok {
				union(first, ti)
			} else {
				edges[[2]int{a, b}] = ti
			}
		}
	}
	for i := range parent {
		parent[i] = find(i)
	}
	return parent
}

// materialIDColor returns a deterministic, high-contrast flat RGB color in [0, 1]
// for a high-poly material, part or island index using golden-angle hue stepping.
func MaterialIDColor(id int) [3]float64 {
	if id < 0 {
		id = 0
	}
	const goldenConjugate = 0.6180339887498949
	h := math.Mod(float64(id)*goldenConjugate, 1.0)
	s, v := 0.85, 0.95
	switch (id / 8) % 3 {
	case 1:
		s, v = 0.65, 0.95
	case 2:
		s, v = 0.90, 0.70
	}
	return bakeHSVToRGB(h, s, v)
}

func bakeHSVToRGB(h, s, v float64) [3]float64 {
	h6 := math.Mod(h, 1.0) * 6.0
	if h6 < 0 {
		h6 += 6.0
	}
	sector := int(math.Floor(h6))
	f := h6 - float64(sector)
	p := v * (1.0 - s)
	q := v * (1.0 - s*f)
	t := v * (1.0 - s*(1.0-f))
	switch sector % 6 {
	case 0:
		return [3]float64{v, t, p}
	case 1:
		return [3]float64{q, v, p}
	case 2:
		return [3]float64{p, v, t}
	case 3:
		return [3]float64{p, q, v}
	case 4:
		return [3]float64{t, p, v}
	default:
		return [3]float64{v, p, q}
	}
}
