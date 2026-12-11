package scene

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// SculptAOMap reports the ambient-occlusion map BakeSculptPBR baked from a sculpt's field.
type SculptAOMap struct {
	// Size is the texture's width and height in texels.
	Size int `json:"size"`
	// Coverage is the fraction of the texture's texels whose centres a triangle covers, before chart dilation.
	Coverage float64 `json:"coverage"`
	// Radius is the SDF marching radius in metres of sculpt space.
	Radius float64 `json:"radius"`
	// Strength is the glTF occlusionTexture strength in [0, 1].
	Strength float64 `json:"strength"`
	// MeanAO is the mean ambient occlusion across covered texels in [0, 1].
	MeanAO float64 `json:"meanAO"`
	// MinAO is the minimum ambient occlusion across covered texels in [0, 1].
	MinAO float64 `json:"minAO"`
	// PackedInORM is true when AO is stored in the R channel of the shared ORM texture rather than a standalone image.
	PackedInORM bool `json:"packedInORM,omitempty"`
}

// SculptORMMap reports the packed ORM (R=AO, G=Roughness, B=Metallic) map BakeSculptPBR baked from a sculpt's field.
type SculptORMMap struct {
	// Size is the texture's width and height in texels.
	Size int `json:"size"`
	// Coverage is the fraction of the texture's texels whose centres a triangle covers, before chart dilation.
	Coverage float64 `json:"coverage"`
	// MeanRoughness is the mean baked roughness across covered texels in [0, 1].
	MeanRoughness float64 `json:"meanRoughness"`
	// MeanMetallic is the mean baked metallic across covered texels in [0, 1].
	MeanMetallic float64 `json:"meanMetallic"`
	// MeanCurvature is the mean signed SDF curvature across covered texels in [-1, 1] (positive convex, negative concave).
	MeanCurvature float64 `json:"meanCurvature"`
	// HasAO is true when the R channel carries baked ambient occlusion (shared with OcclusionTexture).
	HasAO bool `json:"hasAO"`
}

// SculptPBRBakeOptions controls which PBR maps BakeSculptPBR bakes onto the sculpt's shared UV atlas.
type SculptPBRBakeOptions struct {
	// Size is the atlas width and height in texels (must be positive).
	Size int
	// BakeAO bakes deterministic SDF ambient occlusion into OcclusionTexture (or into ORM's R channel when BakeORM is also true).
	BakeAO bool
	// BakeORM bakes per-texel MetallicRoughnessTexture (G=roughness, B=metallic, R=AO if BakeAO else 1) with optional curvature roughness modulation.
	BakeORM bool
	// ModulateBaseColor bakes BaseColorTexture per texel with aoDarken crevice modulation applied in linear space before sRGB encoding.
	ModulateBaseColor bool
	// AORadius overrides the field's AO marching radius in metres when positive.
	AORadius float64
	// AOStrength overrides the field's glTF OcclusionStrength when SetAOStrength is true.
	AOStrength    float64
	SetAOStrength bool
}

// SculptPBRBakeResult holds the reports for whichever maps BakeSculptPBR baked.
type SculptPBRBakeResult struct {
	AO           *SculptAOMap
	ORM          *SculptORMMap
	ColorTexture *SculptColorTexture
}

// HasAOSettings reports whether the sculpt document explicitly configured AO baking parameters (aoRadius, aoStrength, or any material's aoDarken).
func (f *SculptField) HasAOSettings() bool { return f.hasAOSettings }

// HasORMSettings reports whether the sculpt document explicitly configured ORM curvature modulation (curvatureRoughness).
func (f *SculptField) HasORMSettings() bool { return f.hasORMSettings }

// HasAODarken reports whether any material used by painting primitives sets a positive aoDarken factor.
func (f *SculptField) HasAODarken() bool {
	for _, m := range f.usedMaterials() {
		if f.materials[m].aoDarken > 0 {
			return true
		}
	}
	return false
}

// AORadius returns the SDF ambient-occlusion marching radius in metres: the authored aoRadius when set, else max(8% of the sculpt span, 4 voxels).
func (f *SculptField) AORadius() float64 {
	if f.aoRadius > 0 {
		return f.aoRadius
	}
	return max(0.08*f.span, 4*f.voxel)
}

// AOStrength returns the glTF occlusionTexture strength in [0, 1] (default 1).
func (f *SculptField) AOStrength() float64 {
	return f.aoStrength
}

// blendPBR returns the colorBlend-weighted roughness, metallic, aoDarken and curvatureRoughness from primitive weights w.
func (f *SculptField) blendPBR(w []float64) (rough, metal, aoDarken, curvRough float64) {
	for i, wi := range w {
		if wi == 0 {
			continue
		}
		s := &f.materials[f.prims[i].mat]
		rough += wi * float64(s.mat.Roughness)
		metal += wi * float64(s.mat.Metallic)
		aoDarken += wi * s.aoDarken
		curvRough += wi * s.curvRough
	}
	return rough, metal, aoDarken, curvRough
}

// BakeSculptPBR bakes deterministic SDF Ambient Occlusion (AO), Curvature-modulated Roughness/Metallic (ORM), and optionally AO-darkened BaseColor over the shared UV atlas of sc's parts.
// When both BakeAO and BakeORM are true, AO is packed into the R channel of the shared ORM texture (R=AO, G=Roughness, B=Metallic) and both OcclusionTexture and MetallicRoughnessTexture reference that single *scenemodel.Texture so glTF export embeds one PNG.
func BakeSculptPBR(sc *Scene, f *SculptField, toWorld math3d.Mat4, opts SculptPBRBakeOptions) (SculptPBRBakeResult, error) {
	return BakeSculptPBRCtx(context.Background(), sc, f, toWorld, opts)
}

// BakeSculptPBRCtx is BakeSculptPBR that stops promptly when ctx is cancelled.
func BakeSculptPBRCtx(ctx context.Context, sc *Scene, f *SculptField, toWorld math3d.Mat4, opts SculptPBRBakeOptions) (SculptPBRBakeResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SculptPBRBakeResult{}, err
	}
	var res SculptPBRBakeResult
	if !opts.BakeAO && !opts.BakeORM && !opts.ModulateBaseColor {
		return res, nil
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) == 0 {
		return res, errors.New("sculpt PBR bake: expected one drawable with parts")
	}
	size := opts.Size
	if size < 1 {
		return res, fmt.Errorf("sculpt PBR bake: size %d is not positive", size)
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return res, errors.New("sculpt PBR bake: the mesh transform is not invertible")
	}
	d := sc.Built.Drawables[0]
	meshes := make([]render3d.Mesh, len(d.Parts))
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.Mesh.UVs) != n || len(p.Mesh.Normals) != n || n == 0 {
			return res, fmt.Errorf("sculpt PBR bake: part %d has %d UVs and %d normals for %d vertices", i, len(p.Mesh.UVs), len(p.Mesh.Normals), n)
		}
		meshes[i] = p.Mesh
	}
	if f.HasShells() && sc.sculptShellTags == nil {
		return res, errors.New("sculpt PBR bake: a sculpt with separate shells must be painted by PaintSculpt first")
	}

	aoRadius := f.AORadius()
	if opts.AORadius > 0 {
		aoRadius = opts.AORadius
	}
	aoStrength := f.AOStrength()
	if opts.SetAOStrength {
		aoStrength = clampF64(opts.AOStrength, 0, 1)
	}

	needAO := opts.BakeAO || opts.ModulateBaseColor
	needBlend := opts.BakeORM || opts.ModulateBaseColor

	owner, tris := rasterizeAtlas(size, meshes)
	b := newNormalBaker(f.withNormalLayers(), toWorld, inv)
	cage, err := b.cageCtx(ctx, meshes, sc.sculptShellTags)
	if err != nil {
		return res, err
	}
	finest := f.withNormalLayers().finestDetail()
	tags := sc.sculptShellTags

	var colorKeeps sync.Map
	colorKeepAt := func(key [4]int64) *sculptKeep {
		if k, ok := colorKeeps.Load(key); ok {
			return k.(*sculptKeep)
		}
		sf := f.surfaceField(int32(key[3]))
		brickSide := sculptBrick * sf.voxel
		reach := (sculptBrickReach*math.Sqrt(3) + 0.01) * sf.voxel
		var c [3]float64
		for a := range 3 {
			c[a] = sf.minB[a] + (float64(key[a])+0.5)*brickSide
		}
		k := &sculptKeep{}
		sf.colorBound(c[0], c[1], c[2], reach, k)
		actual, _ := colorKeeps.LoadOrStore(key, k)
		return actual.(*sculptKeep)
	}

	var aoBuf, ormBuf, baseBuf []float32
	if opts.BakeORM {
		ormBuf = make([]float32, size*size*3)
	} else if opts.BakeAO {
		aoBuf = make([]float32, size*size*3)
	}
	if opts.ModulateBaseColor {
		baseBuf = make([]float32, size*size*3)
	}
	var curvBuf []float32
	if opts.BakeORM {
		curvBuf = make([]float32, size*size)
	}

	if err := parallelCtx(ctx, size, func(y int) {
		var s sampler
		var w []float64
		if needBlend {
			w = make([]float64, len(f.prims))
		}
		var lastColorKey [4]int64
		var cKeep *sculptKeep

		for x := range size {
			if (x&63) == 0 && ctx.Err() != nil {
				return
			}
			o := y*size + x
			bw, t, ok := atlasTexelBary(size, meshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			tag := int32(0)
			if tags != nil {
				tag = tags[t.mesh][t.idx[0]]
			}
			s.on(b, tag)
			m := &meshes[t.mesh]
			var pos, nrm [3]float64
			for k := range 3 {
				vi := t.idx[k]
				p, n := m.Positions[vi], m.Normals[vi]
				pos[0] += bw[k] * float64(p.X)
				pos[1] += bw[k] * float64(p.Y)
				pos[2] += bw[k] * float64(p.Z)
				nrm[0] += bw[k] * float64(n.X)
				nrm[1] += bw[k] * float64(n.Y)
				nrm[2] += bw[k] * float64(n.Z)
			}
			sp := b.point(pos)
			hit, _ := b.search(&s, sp, unit3(b.normalToSculpt(nrm)), cage)

			ao := 1.0
			if needAO {
				sn := unit3(s.grad(hit))
				ao = evalSculptAO(&s, hit, sn, aoRadius)
			}

			var rough, metal, aoDark, curvRough float64
			if needBlend {
				sf := f.surfaceField(tag)
				brickSide := sculptBrick * sf.voxel
				cKey := [4]int64{
					int64(math.Floor((sp[0] - sf.minB[0]) / brickSide)),
					int64(math.Floor((sp[1] - sf.minB[1]) / brickSide)),
					int64(math.Floor((sp[2] - sf.minB[2]) / brickSide)),
					int64(tag),
				}
				if cKeep == nil || cKey != lastColorKey {
					cKeep, lastColorKey = colorKeepAt(cKey), cKey
				}
				sf.blendOf(cKeep, sp[0], sp[1], sp[2], 0, w, nil, blendColour)
				rough, metal, aoDark, curvRough = f.blendPBR(w)
			}

			if opts.BakeORM {
				curv := evalSculptCurvature(&s, hit, finest)
				curvBuf[o] = float32(curv)
				rOut := clampF64(rough-curvRough*curv, 0, 1)
				mOut := clampF64(metal, 0, 1)
				aoChan := 1.0
				if opts.BakeAO {
					aoChan = ao
				}
				ormBuf[3*o], ormBuf[3*o+1], ormBuf[3*o+2] = float32(aoChan), float32(rOut), float32(mOut)
			} else if opts.BakeAO {
				ao32 := float32(ao)
				aoBuf[3*o], aoBuf[3*o+1], aoBuf[3*o+2] = ao32, ao32, ao32
			}

			if opts.ModulateBaseColor {
				c := f.blendColorAt(w, sp[0], sp[1], sp[2])
				factor := clampF64(1.0-aoDark*(1.0-ao), 0, 1)
				baseBuf[3*o] = float32(c[0] * factor)
				baseBuf[3*o+1] = float32(c[1] * factor)
				baseBuf[3*o+2] = float32(c[2] * factor)
			}
		}
	}); err != nil {
		return res, err
	}

	// Compute deterministic statistics over covered texels before dilation alters buffer contents.
	covered := 0
	var sumAO, minAO, sumRough, sumMetal, sumCurv float64
	minAO = 1.0
	for o, own := range owner {
		if own == atlasUncovered {
			continue
		}
		covered++
		if opts.BakeORM {
			if opts.BakeAO {
				v := float64(ormBuf[3*o])
				sumAO += v
				if v < minAO {
					minAO = v
				}
			}
			sumRough += float64(ormBuf[3*o+1])
			sumMetal += float64(ormBuf[3*o+2])
			sumCurv += float64(curvBuf[o])
		} else if opts.BakeAO {
			v := float64(aoBuf[3*o])
			sumAO += v
			if v < minAO {
				minAO = v
			}
		}
	}
	coverage := math.Round(float64(covered)/float64(size*size)*1e4) / 1e4
	if covered == 0 {
		minAO = 1.0
	}

	if opts.BakeORM {
		ormImg := finishLinearAtlas(size, ormBuf, owner, [3]float64{1, 0.55, 0})
		ormTex := &scenemodel.Texture{
			Name:    d.Object + "_orm",
			Image:   ormImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			p.Material.MetallicRoughnessTexture = ormTex
			p.Material.Roughness = 1
			p.Material.Metallic = 1
			if opts.BakeAO {
				p.Material.OcclusionTexture = ormTex
				p.Material.OcclusionStrength = float32(aoStrength)
			}
		}
		meanRough, meanMetal, meanCurv := 0.0, 0.0, 0.0
		if covered > 0 {
			meanRough = sumRough / float64(covered)
			meanMetal = sumMetal / float64(covered)
			meanCurv = sumCurv / float64(covered)
		}
		res.ORM = &SculptORMMap{
			Size:          size,
			Coverage:      coverage,
			MeanRoughness: math.Round(meanRough*1e4) / 1e4,
			MeanMetallic:  math.Round(meanMetal*1e4) / 1e4,
			MeanCurvature: math.Round(meanCurv*1e4) / 1e4,
			HasAO:         opts.BakeAO,
		}
		if opts.BakeAO {
			meanAO := 1.0
			if covered > 0 {
				meanAO = sumAO / float64(covered)
			}
			res.AO = &SculptAOMap{
				Size:        size,
				Coverage:    coverage,
				Radius:      math.Round(aoRadius*1e6) / 1e6,
				Strength:    math.Round(aoStrength*1e4) / 1e4,
				MeanAO:      math.Round(meanAO*1e4) / 1e4,
				MinAO:       math.Round(minAO*1e4) / 1e4,
				PackedInORM: true,
			}
		}
	} else if opts.BakeAO {
		aoImg := finishLinearAtlas(size, aoBuf, owner, [3]float64{1, 1, 1})
		aoTex := &scenemodel.Texture{
			Name:    d.Object + "_ao",
			Image:   aoImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for i := range d.Parts {
			d.Parts[i].Material.OcclusionTexture = aoTex
			d.Parts[i].Material.OcclusionStrength = float32(aoStrength)
		}
		meanAO := 1.0
		if covered > 0 {
			meanAO = sumAO / float64(covered)
		}
		res.AO = &SculptAOMap{
			Size:     size,
			Coverage: coverage,
			Radius:   math.Round(aoRadius*1e6) / 1e6,
			Strength: math.Round(aoStrength*1e4) / 1e4,
			MeanAO:   math.Round(meanAO*1e4) / 1e4,
			MinAO:    math.Round(minAO*1e4) / 1e4,
		}
	}

	if opts.ModulateBaseColor {
		baseImg, baseCov := finishAtlas(size, baseBuf, owner)
		baseTex := &scenemodel.Texture{
			Name:    d.Object + "_baseColor",
			Image:   baseImg,
			Sampler: render3d.SamplerLinearClamp(),
			Mipmaps: true,
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			p.Material.BaseColorTexture = baseTex
			p.Material.BaseColor = withAlpha(math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, p.Material.BaseColor)
			p.VertexColors = nil
			p.Mesh.Colors = nil
		}
		res.ColorTexture = &SculptColorTexture{
			Size:     size,
			Coverage: math.Round(float64(baseCov)/float64(size*size)*1e4) / 1e4,
			Sampling: "field",
		}
	}

	return res, nil
}

// sculptAOSteps are the normalized marching fractions (k/5)^1.5 for k=1..5, sampling densely near crevices while reaching out to the full AO radius.
var sculptAOSteps = [5]float64{
	0.08944271909999159, // (1/5)^1.5
	0.25298221281347033, // (2/5)^1.5
	0.46475800154489004, // (3/5)^1.5
	0.7155417527999327,  // (4/5)^1.5
	1.0,                 // (5/5)^1.5
}

const (
	sculptAOWeightSum = 1.0 + 0.5 + 0.25 + 0.125 + 0.0625 // 1.9375
	sculptAOTilt      = 0.7071067811865476                // sin(45 deg) = cos(45 deg)
	sculptAOCosSum    = 1.0 + 4.0*sculptAOTilt
)

// evalSculptAO evaluates deterministic multi-ray, multi-step SDF ambient occlusion at surface point hit with unit outward normal n over radius metres.
// Comparing the sampled SDF against h*cos(theta) gives exact 0 occlusion on flat planes and convex surfaces, and darkens concave crevices and detail folds.
func evalSculptAO(s *sampler, hit, n [3]float64, radius float64) float64 {
	u, v := orthoBasis(n)
	dirs := [5][3]float64{
		n,
		{sculptAOTilt*u[0] + sculptAOTilt*n[0], sculptAOTilt*u[1] + sculptAOTilt*n[1], sculptAOTilt*u[2] + sculptAOTilt*n[2]},
		{-sculptAOTilt*u[0] + sculptAOTilt*n[0], -sculptAOTilt*u[1] + sculptAOTilt*n[1], -sculptAOTilt*u[2] + sculptAOTilt*n[2]},
		{sculptAOTilt*v[0] + sculptAOTilt*n[0], sculptAOTilt*v[1] + sculptAOTilt*n[1], sculptAOTilt*v[2] + sculptAOTilt*n[2]},
		{-sculptAOTilt*v[0] + sculptAOTilt*n[0], -sculptAOTilt*v[1] + sculptAOTilt*n[1], -sculptAOTilt*v[2] + sculptAOTilt*n[2]},
	}
	cosWeights := [5]float64{1.0, sculptAOTilt, sculptAOTilt, sculptAOTilt, sculptAOTilt}
	minH := 2 * s.s.eps
	occTotal := 0.0
	for r := range dirs {
		dir := dirs[r]
		cw := cosWeights[r]
		rayOcc := 0.0
		stepW := 1.0
		for _, t := range sculptAOSteps {
			h := max(radius*t, minH)
			expected := h * cw
			q := [3]float64{hit[0] + h*dir[0], hit[1] + h*dir[1], hit[2] + h*dir[2]}
			d := s.sdf(q)
			if d < expected {
				delta := (expected - d) / expected
				if delta > 1 {
					delta = 1
				}
				rayOcc += stepW * delta
			}
			stepW *= 0.5
		}
		occTotal += cw * (rayOcc / sculptAOWeightSum)
	}
	return clampF64(1.0-occTotal/sculptAOCosSum, 0, 1)
}

// orthoBasis builds a deterministic orthonormal tangent basis (u, v) perpendicular to unit normal n (Duff et al. 2017).
func orthoBasis(n [3]float64) (u, v [3]float64) {
	sign := 1.0
	if n[2] < 0 {
		sign = -1.0
	}
	a := -1.0 / (sign + n[2])
	b := n[0] * n[1] * a
	u = [3]float64{1.0 + sign*n[0]*n[0]*a, sign * b, -sign * n[0]}
	v = [3]float64{b, sign + n[1]*n[1]*a, -n[1]}
	return u, v
}

// evalSculptCurvature evaluates dimensionless signed mean curvature of the SDF at hit in [-1, 1] via the 6-point Laplacian (positive on convex ridges, 0 on flat planes, negative in concave crevices). When fine detail layers exist, it averages macro voxel-scale and fine detail-scale curvature.
func evalSculptCurvature(s *sampler, hit [3]float64, finestDetail float64) float64 {
	f0 := s.sdf(hit)
	lapAt := func(h float64) float64 {
		sum := s.sdf([3]float64{hit[0] + h, hit[1], hit[2]}) +
			s.sdf([3]float64{hit[0] - h, hit[1], hit[2]}) +
			s.sdf([3]float64{hit[0], hit[1] + h, hit[2]}) +
			s.sdf([3]float64{hit[0], hit[1] - h, hit[2]}) +
			s.sdf([3]float64{hit[0], hit[1], hit[2] + h}) +
			s.sdf([3]float64{hit[0], hit[1], hit[2] - h}) - 6*f0
		return clampF64(0.5*sum/h, -1, 1)
	}
	hMed := max(2*s.s.eps, s.s.f.voxel)
	c := lapAt(hMed)
	if finestDetail > 0 && finestDetail < hMed*0.75 {
		hFine := max(2*s.s.eps, finestDetail*0.5)
		c = 0.5 * (c + lapAt(hFine))
	}
	return clampF64(c, -1, 1)
}

// finishLinearAtlas turns the linear [0, 1] values lin (3 channels per texel) of the texels owner marks covered into an opaque 8-bit linear image, dilating charts by colorTextureDilation texels and filling remaining uncovered texels with the covered mean (or fallback when no texel is covered).
func finishLinearAtlas(size int, lin []float32, owner []int32, fallback [3]float64) *image.NRGBA {
	var mean [3]float64
	covered := 0
	for o, own := range owner {
		if own == atlasUncovered {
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
	cov := dilateAtlas(size, lin, owner)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	enc := func(v float64) uint8 { return uint8(math.Round(clampF64(v, 0, 1) * 255)) }
	mr, mg, mb := enc(mean[0]), enc(mean[1]), enc(mean[2])
	for o := range cov {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			p[0], p[1], p[2] = enc(float64(lin[3*o])), enc(float64(lin[3*o+1])), enc(float64(lin[3*o+2]))
		} else {
			p[0], p[1], p[2] = mr, mg, mb
		}
		p[3] = 255
	}
	return img
}
