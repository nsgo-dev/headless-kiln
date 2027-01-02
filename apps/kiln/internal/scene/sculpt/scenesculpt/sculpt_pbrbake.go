package scenesculpt

import (
	"image"
	"math"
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
	// ColorSize, when larger than Size, is the width and height of the base colour map, whose edges need more texels than what the other maps show.
	ColorSize int
	// BakeAO bakes deterministic SDF ambient occlusion into OcclusionTexture (or into ORM's R channel when BakeORM is also true).
	BakeAO bool
	// BakeORM bakes per-texel MetallicRoughnessTexture (G=roughness, B=metallic, R=AO if BakeAO else 1) with optional curvature roughness modulation.
	BakeORM bool
	// ModulateBaseColor bakes BaseColorTexture per texel with aoDarken crevice modulation applied in linear space before sRGB encoding. Without a material that sets aoDarken it is the texture BakeSculptColors bakes.
	ModulateBaseColor bool
	// BakeNormals also bakes NormalTexture, the map BakeSculptNormals bakes on its own.
	BakeNormals bool
	// AORadius overrides the field's AO marching radius in metres when positive.
	AORadius float64
	// AOStrength overrides the field's glTF OcclusionStrength when SetAOStrength is true.
	AOStrength    float64
	SetAOStrength bool
	// Kept, when not nil, holds what an earlier bake measured on the same surfaces, which Surfaces names, so that an edit of their colours measures nothing again. A bake on a GPU leaves it alone.
	Kept     SculptKept
	Surfaces string
	// Looks holds the same way what the coats saw of the whole sculpt (scenelook.Around), apart from Kept, since a store may keep only the last thing it is given.
	Looks SculptKept
}

// SculptKept holds what one build of a sculpt leaves to the next, under a name of all it depends on.
type SculptKept interface {
	// Kept returns what Keep stored as name, or false.
	Kept(name string) ([]byte, bool)
	Keep(name string, data []byte)
}

// SculptPBRBakeResult holds the reports for whichever maps BakeSculptPBR baked.
type SculptPBRBakeResult struct {
	AO           *SculptAOMap
	ORM          *SculptORMMap
	ColorTexture *SculptColorTexture
	Normal       *SculptNormalMap
	// Texel is the side in sculpt units of a texel of the maps.
	Texel float64
	// Texels counts who baked the covered texels, nil for a field without a GPU.
	Texels *SculptBakeTexels
}

// SculptBakeTexels counts the covered texels of a bake by the device that measured the surface at them.
type SculptBakeTexels struct {
	// GPU is the texels whose surface point, normal, occlusion and curvature the GPU found; CPU is those it left to the CPU.
	GPU int `json:"gpu"`
	CPU int `json:"cpu"`
}

// sculptAOSteps are the normalized marching fractions (k/5)^1.5 for k=1..5, sampling densely near crevices while reaching out to the full AO radius.
var SculptAOSteps = [5]float64{
	0.08944271909999159, // (1/5)^1.5
	0.25298221281347033, // (2/5)^1.5
	0.46475800154489004, // (3/5)^1.5
	0.7155417527999327,  // (4/5)^1.5
	1.0,                 // (5/5)^1.5
}

const (
	SculptAOWeightSum = 1.0 + 0.5 + 0.25 + 0.125 + 0.0625 // 1.9375
	SculptAOTilt      = 0.7071067811865476                // sin(45 deg) = cos(45 deg)
	SculptAOCosSum    = 1.0 + 4.0*SculptAOTilt
)

// orthoBasis builds a deterministic orthonormal tangent basis (u, v) perpendicular to unit normal n (Duff et al. 2017).
func OrthoBasis(n [3]float64) (u, v [3]float64) {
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

// finishLinearAtlas turns the linear [0, 1] values lin (3 channels per texel) of the texels owner marks covered into an opaque 8-bit linear image, dilating charts by colorTextureDilation texels and filling remaining uncovered texels with the covered mean (or fallback when no texel is covered).
func FinishLinearAtlas(size int, lin []float32, owner []int32, fallback [3]float64) *image.NRGBA {
	var mean [3]float64
	covered := 0
	for o, own := range owner {
		if own == AtlasUncovered {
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
	cov := DilateAtlas(size, lin, owner)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	enc := func(v float64) uint8 { return uint8(math.Round(ClampF64(v, 0, 1) * 255)) }
	mr, mg, mb := enc(mean[0]), enc(mean[1]), enc(mean[2])
	ParallelChunks(len(cov), func(lo, hi int) {
		for o := lo; o < hi; o++ {
			p := img.Pix[4*o : 4*o+4 : 4*o+4]
			if cov[o] {
				p[0], p[1], p[2] = enc(float64(lin[3*o])), enc(float64(lin[3*o+1])), enc(float64(lin[3*o+2]))
			} else {
				p[0], p[1], p[2] = mr, mg, mb
			}
			p[3] = 255
		}
	})
	return img
}
