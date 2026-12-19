package sceneassembly

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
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

// buildPartBVHs builds per-base-name sub-BVHs that share full's triangle, material, and extra slices
// so multi-part bakes with MatchByName avoid cross-part ray bleeding without duplicating geometry.
func buildPartBVHs(full *BakeBVH) map[string]*BakeBVH {
	if full == nil || len(full.Tris) == 0 || len(full.triGroups) != len(full.Tris) {
		return nil
	}
	grouped := make(map[string][]int)
	for ti, grp := range full.triGroups {
		if grp == "" {
			continue
		}
		grouped[grp] = append(grouped[grp], ti)
	}
	out := make(map[string]*BakeBVH, len(grouped))
	for grp, indices := range grouped {
		if len(indices) == 0 {
			continue
		}
		sub := &BakeBVH{
			Tris:       full.Tris,
			mats:       full.mats,
			extras:     full.extras,
			TriIndices: indices,
			MinB:       [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			MaxB:       [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
		for _, ti := range indices {
			tr := &full.Tris[ti]
			for k := range 3 {
				if tr.MinB[k] < sub.MinB[k] {
					sub.MinB[k] = tr.MinB[k]
				}
				if tr.MaxB[k] > sub.MaxB[k] {
					sub.MaxB[k] = tr.MaxB[k]
				}
			}
		}
		ext := scenecore3.Sub3(sub.MaxB, sub.MinB)
		sub.Diag = math.Sqrt(scenecore3.Dot3(ext, ext))
		sub.Nodes = make([]scenecore1.BakeBVHNode, 0, len(indices)*2)
		sub.BuildNode(0, len(sub.TriIndices))
		out[grp] = sub
	}
	return out
}

// traceHitAOAndBent traces deterministic cosine-weighted hemisphere rays against bvh from hitPos
// along normal nh, returning both the scalar ambient occlusion in [0, 1] and the normalized
// average unoccluded world-space direction (bent normal, falling back to nh when fully occluded).
func traceHitAOAndBent(bvh *BakeBVH, hitPos, nh, geomN [3]float64, aoDist, eps float64, samples, x, y, sub int) (float64, [3]float64) {
	if samples <= 0 {
		return 1.0, nh
	}
	orig := [3]float64{
		hitPos[0] + eps*geomN[0],
		hitPos[1] + eps*geomN[1],
		hitPos[2] + eps*geomN[2],
	}
	uAxis, vAxis := scenesculpt.OrthoBasis(nh)
	rotAngle := hashTexelAngle(x, y, sub)
	invN := 1.0 / float64(samples)

	occluded := 0
	var bentSum [3]float64
	for i := range samples {
		u1 := (float64(i) + 0.5) * invN
		u2 := radicalInverseBase2(uint32(i))
		r := math.Sqrt(u1)
		phi := 2.0*math.Pi*u2 + rotAngle
		lx := r * math.Cos(phi)
		ly := r * math.Sin(phi)
		lz := math.Sqrt(max(0.0, 1.0-u1))
		dir := [3]float64{
			lx*uAxis[0] + ly*vAxis[0] + lz*nh[0],
			lx*uAxis[1] + ly*vAxis[1] + lz*nh[1],
			lx*uAxis[2] + ly*vAxis[2] + lz*nh[2],
		}
		if scenecore3.Dot3(dir, geomN) <= 1e-4 {
			dir = scenesculpt.Unit3([3]float64{dir[0] + 0.1*geomN[0], dir[1] + 0.1*geomN[1], dir[2] + 0.1*geomN[2]})
		}
		if bvh.AnyHit(orig, dir, eps, aoDist) {
			occluded++
		} else {
			bentSum[0] += dir[0]
			bentSum[1] += dir[1]
			bentSum[2] += dir[2]
		}
	}
	ao := scenesculpt.ClampF64(1.0-float64(occluded)*invN, 0, 1)
	if scenecore3.Dot3(bentSum, bentSum) > 1e-12 {
		return ao, scenesculpt.Unit3(bentSum)
	}
	return ao, nh
}

// traceHitThickness traces deterministic cosine-weighted rays into the inverted-normal hemisphere
// against bvh to estimate local mesh thickness in [0, 1] (0 = paper thin, 1 = >= maxDist).
func traceHitThickness(bvh *BakeBVH, hitPos, nh, geomN [3]float64, maxDist, eps float64, samples, x, y, sub int) float64 {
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
	uAxis, vAxis := scenesculpt.OrthoBasis(invN)
	rotAngle := hashTexelAngle(x, y, sub^0x517cc1b7)
	invSamples := 1.0 / float64(samples)

	sum := 0.0
	for i := range samples {
		u1 := (float64(i) + 0.5) * invSamples
		u2 := radicalInverseBase2(uint32(i))
		r := math.Sqrt(u1)
		phi := 2.0*math.Pi*u2 + rotAngle
		lx := r * math.Cos(phi)
		ly := r * math.Sin(phi)
		lz := math.Sqrt(max(0.0, 1.0-u1))
		dir := [3]float64{
			lx*uAxis[0] + ly*vAxis[0] + lz*invN[0],
			lx*uAxis[1] + ly*vAxis[1] + lz*invN[1],
			lx*uAxis[2] + ly*vAxis[2] + lz*invN[2],
		}
		if scenecore3.Dot3(dir, invGeom) <= 1e-4 {
			dir = scenesculpt.Unit3([3]float64{dir[0] + 0.1*invGeom[0], dir[1] + 0.1*invGeom[1], dir[2] + 0.1*invGeom[2]})
		}
		if hit, ok := bvh.intersectRay(orig, dir, eps, maxDist, false, dir); ok {
			sum += scenesculpt.ClampF64(hit.T/maxDist, 0, 1)
		} else {
			sum += 1.0
		}
	}
	return scenesculpt.ClampF64(sum*invSamples, 0, 1)
}

// traceHitCavity computes a distinct micro-concavity / short-range crevice mask in [0, 1]
// (1 = open or convex surface, 0 = deep tight crevice) using short-range hemisphere rays
// modulated by local concave dihedral curvature.
func traceHitCavity(bvh *BakeBVH, hitPos, nh, geomN [3]float64, curv, cavityDist, eps float64, samples, x, y, sub int) float64 {
	localAO := 1.0
	if samples > 0 && cavityDist > eps {
		orig := [3]float64{
			hitPos[0] + eps*geomN[0],
			hitPos[1] + eps*geomN[1],
			hitPos[2] + eps*geomN[2],
		}
		uAxis, vAxis := scenesculpt.OrthoBasis(nh)
		rotAngle := hashTexelAngle(x, y, sub^0x3c6ef372)
		invN := 1.0 / float64(samples)

		occluded := 0
		for i := range samples {
			u1 := (float64(i) + 0.5) * invN
			u2 := radicalInverseBase2(uint32(i))
			r := math.Sqrt(u1)
			phi := 2.0*math.Pi*u2 + rotAngle
			lx := r * math.Cos(phi)
			ly := r * math.Sin(phi)
			lz := math.Sqrt(max(0.0, 1.0-u1))
			dir := [3]float64{
				lx*uAxis[0] + ly*vAxis[0] + lz*nh[0],
				lx*uAxis[1] + ly*vAxis[1] + lz*nh[1],
				lx*uAxis[2] + ly*vAxis[2] + lz*nh[2],
			}
			if scenecore3.Dot3(dir, geomN) <= 1e-4 {
				dir = scenesculpt.Unit3([3]float64{dir[0] + 0.1*geomN[0], dir[1] + 0.1*geomN[1], dir[2] + 0.1*geomN[2]})
			}
			if bvh.AnyHit(orig, dir, eps, cavityDist) {
				occluded++
			}
		}
		localAO = scenesculpt.ClampF64(1.0-float64(occluded)*invN, 0, 1)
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

// dilateAtlasNearestN grows covered texels by passes texels using nearest-neighbor copying
// (no averaging across neighbors), preserving exact flat colors for material-id masks.
func dilateAtlasNearestN(size int, lin []float32, owner []int32, passes int) []bool {
	cov := make([]bool, size*size)
	for o, own := range owner {
		cov[o] = own != scenesculpt.AtlasUncovered
	}
	// Deterministic neighbor search order: 4-connected cardinals first, then diagonals.
	dirs := [8][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}}
	type fill struct {
		o       int
		r, g, b float32
	}
	var fills []fill
	for range passes {
		fills = fills[:0]
		for y := range size {
			for x := range size {
				o := y*size + x
				if cov[o] {
					continue
				}
				for _, d := range dirs {
					nx, ny := x+d[0], y+d[1]
					if nx < 0 || nx >= size || ny < 0 || ny >= size {
						continue
					}
					no := ny*size + nx
					if cov[no] {
						fills = append(fills, fill{o, lin[3*no], lin[3*no+1], lin[3*no+2]})
						break
					}
				}
			}
		}
		if len(fills) == 0 {
			break
		}
		for _, f := range fills {
			lin[3*f.o], lin[3*f.o+1], lin[3*f.o+2] = f.r, f.g, f.b
			cov[f.o] = true
		}
	}
	return cov
}

func encodeU16(v float64) uint16 {
	return uint16(math.Round(scenesculpt.ClampF64(v, 0, 1) * 65535.0))
}

func setNRGBA64(img *image.NRGBA64, o int, r, g, b, a uint16) {
	p := img.Pix[8*o : 8*o+8 : 8*o+8]
	p[0], p[1] = uint8(r>>8), uint8(r)
	p[2], p[3] = uint8(g>>8), uint8(g)
	p[4], p[5] = uint8(b>>8), uint8(b)
	p[6], p[7] = uint8(a>>8), uint8(a)
}

// finishNormalAtlasPair dilates lin (unit vectors in [-1, 1]) by passes texels and encodes
// an 8-bit NRGBA image plus, when want16 is true, a 16-bit NRGBA64 image.
func FinishNormalAtlasPair(size int, lin []float32, owner []int32, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	cov := scenesculpt.DilateAtlasN(size, lin, owner, passes)
	img8 := image.NewNRGBA(image.Rect(0, 0, size, size))
	var img16 *image.NRGBA64
	if want16 {
		img16 = image.NewNRGBA64(image.Rect(0, 0, size, size))
	}
	enc8 := func(v float32) uint8 { return uint8(math.Round(scenesculpt.ClampF64(float64(v)*0.5+0.5, 0, 1) * 255)) }
	for o := range cov {
		p := img8.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			p[0], p[1], p[2] = enc8(lin[3*o]), enc8(lin[3*o+1]), enc8(lin[3*o+2])
			if want16 {
				setNRGBA64(img16, o,
					encodeU16(float64(lin[3*o])*0.5+0.5),
					encodeU16(float64(lin[3*o+1])*0.5+0.5),
					encodeU16(float64(lin[3*o+2])*0.5+0.5),
					65535,
				)
			}
		} else {
			p[0], p[1], p[2] = 128, 128, 255
			if want16 {
				setNRGBA64(img16, o, 32768, 32768, 65535, 65535)
			}
		}
		p[3] = 255
	}
	return img8, img16
}

// finishLinearAtlasPair dilates linear [0, 1] texels by passes and encodes 8-bit NRGBA
// plus, when want16 is true, 16-bit NRGBA64.
func FinishLinearAtlasPair(size int, lin []float32, owner []int32, fallback [3]float64, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	var mean [3]float64
	covered := 0
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		covered++
		mean[0] += float64(lin[3*o])
		mean[1] += float64(lin[3*o+1])
		mean[2] += float64(lin[3*o+2])
	}
	if covered > 0 {
		for k := range mean {
			mean[k] /= float64(covered)
		}
	} else {
		mean = fallback
	}
	cov := scenesculpt.DilateAtlasN(size, lin, owner, passes)
	img8 := image.NewNRGBA(image.Rect(0, 0, size, size))
	var img16 *image.NRGBA64
	if want16 {
		img16 = image.NewNRGBA64(image.Rect(0, 0, size, size))
	}
	enc8 := func(v float64) uint8 { return uint8(math.Round(scenesculpt.ClampF64(v, 0, 1) * 255)) }
	mr8, mg8, mb8 := enc8(mean[0]), enc8(mean[1]), enc8(mean[2])
	mr16, mg16, mb16 := encodeU16(mean[0]), encodeU16(mean[1]), encodeU16(mean[2])
	for o := range cov {
		p := img8.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			r, g, b := float64(lin[3*o]), float64(lin[3*o+1]), float64(lin[3*o+2])
			p[0], p[1], p[2] = enc8(r), enc8(g), enc8(b)
			if want16 {
				setNRGBA64(img16, o, encodeU16(r), encodeU16(g), encodeU16(b), 65535)
			}
		} else {
			p[0], p[1], p[2] = mr8, mg8, mb8
			if want16 {
				setNRGBA64(img16, o, mr16, mg16, mb16, 65535)
			}
		}
		p[3] = 255
	}
	return img8, img16
}

// finishSRGBAtlasPair dilates linear RGB texels by passes and encodes sRGB 8-bit NRGBA
// plus, when want16 is true, sRGB 16-bit NRGBA64.
func FinishSRGBAtlasPair(size int, lin []float32, owner []int32, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	var mean [3]float64
	covered := 0
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		covered++
		mean[0] += float64(lin[3*o])
		mean[1] += float64(lin[3*o+1])
		mean[2] += float64(lin[3*o+2])
	}
	if covered > 0 {
		for k := range mean {
			mean[k] /= float64(covered)
		}
	} else {
		mean = [3]float64{1, 1, 1}
	}
	cov := scenesculpt.DilateAtlasN(size, lin, owner, passes)
	img8 := image.NewNRGBA(image.Rect(0, 0, size, size))
	var img16 *image.NRGBA64
	if want16 {
		img16 = image.NewNRGBA64(image.Rect(0, 0, size, size))
	}
	mr8, mg8, mb8 := scenesculpt.LinearToSRGBByte(mean[0]), scenesculpt.LinearToSRGBByte(mean[1]), scenesculpt.LinearToSRGBByte(mean[2])
	mr16, mg16, mb16 := encodeU16(scenecore1.InternalLinearToSRGB(scenesculpt.ClampF64(mean[0], 0, 1))), encodeU16(scenecore1.InternalLinearToSRGB(scenesculpt.ClampF64(mean[1], 0, 1))), encodeU16(scenecore1.InternalLinearToSRGB(scenesculpt.ClampF64(mean[2], 0, 1)))
	for o := range cov {
		p := img8.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			r, g, b := float64(lin[3*o]), float64(lin[3*o+1]), float64(lin[3*o+2])
			p[0], p[1], p[2] = scenesculpt.LinearToSRGBByte(r), scenesculpt.LinearToSRGBByte(g), scenesculpt.LinearToSRGBByte(b)
			if want16 {
				setNRGBA64(img16, o,
					encodeU16(scenecore1.InternalLinearToSRGB(scenesculpt.ClampF64(r, 0, 1))),
					encodeU16(scenecore1.InternalLinearToSRGB(scenesculpt.ClampF64(g, 0, 1))),
					encodeU16(scenecore1.InternalLinearToSRGB(scenesculpt.ClampF64(b, 0, 1))),
					65535,
				)
			}
		} else {
			p[0], p[1], p[2] = mr8, mg8, mb8
			if want16 {
				setNRGBA64(img16, o, mr16, mg16, mb16, 65535)
			}
		}
		p[3] = 255
	}
	return img8, img16
}

// finishEmissiveAtlasPair encodes linear emission with peak normalization and configurable dilation.
func FinishEmissiveAtlasPair(size int, lin []float32, owner []int32, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64, float32) {
	var peak float32
	for o, own := range owner {
		if own == scenesculpt.AtlasUncovered {
			continue
		}
		peak = max(peak, lin[3*o], lin[3*o+1], lin[3*o+2])
	}
	factor := float32(1)
	if peak > 1 {
		factor = peak
		inv := 1 / peak
		for i := range lin {
			lin[i] *= inv
		}
	}
	img8, img16 := FinishSRGBAtlasPair(size, lin, owner, passes, want16)
	if peak <= 0 {
		return img8, img16, 0
	}
	return img8, img16, factor
}

// finishIDAtlasPair dilates material-ID colors with nearest-neighbor copying (never blending IDs)
// and encodes 8-bit NRGBA plus, when want16 is true, 16-bit NRGBA64.
func finishIDAtlasPair(size int, lin []float32, owner []int32, passes int, want16 bool) (*image.NRGBA, *image.NRGBA64) {
	cov := dilateAtlasNearestN(size, lin, owner, passes)
	img8 := image.NewNRGBA(image.Rect(0, 0, size, size))
	var img16 *image.NRGBA64
	if want16 {
		img16 = image.NewNRGBA64(image.Rect(0, 0, size, size))
	}
	enc8 := func(v float64) uint8 { return uint8(math.Round(scenesculpt.ClampF64(v, 0, 1) * 255)) }
	for o := range cov {
		p := img8.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			r, g, b := float64(lin[3*o]), float64(lin[3*o+1]), float64(lin[3*o+2])
			p[0], p[1], p[2] = enc8(r), enc8(g), enc8(b)
			if want16 {
				setNRGBA64(img16, o, encodeU16(r), encodeU16(g), encodeU16(b), 65535)
			}
		} else {
			p[0], p[1], p[2] = 0, 0, 0
			if want16 {
				setNRGBA64(img16, o, 0, 0, 0, 65535)
			}
		}
		p[3] = 255
	}
	return img8, img16
}
