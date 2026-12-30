package sceneproject

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultCADBakeAOSize is the default crevice AO texture dimension per side in texels.
	DefaultCADBakeAOSize = 512
	// DefaultCADBakeAOSamples is the default deterministic hemisphere ray count per texel.
	DefaultCADBakeAOSamples = 32
	// DefaultCADBakeAODistanceFraction is the default AO ray length as a fraction of the assembly diagonal.
	DefaultCADBakeAODistanceFraction = 0.15
)

// CADBakeAOOptions configures BakeCADAO, which bakes raytraced geometric crevice ambient occlusion
// onto each part's non-overlapping UV atlas and composites it into the part's occlusion or ORM texture.
type CADBakeAOOptions struct {
	// Size is the baked crevice AO texture width and height in texels of the part with the largest surface (power of two in 64..MaxTextureSize; 0 uses 512). A smaller part gets the power of two, 64 or more, that keeps about the same texels per metre.
	Size int
	// Samples is the deterministic cosine-weighted hemisphere ray count per texel (1..256; 0 uses 32).
	Samples int
	// Distance is the maximum occlusion ray length in metres (0 uses 15% of the assembly bounding diagonal).
	Distance float64
	// Strength is glTF occlusionTexture.strength in [0, 1] (0 defaults to 1.0 unless SetStrength is true).
	Strength    float64
	SetStrength bool
	// Device traces the rays: cpu (bit-exact per GOARCH, the default when empty), gpu or auto, as sceneassembly.OpenAOTracer opens them.
	Device string
}

// CADBakeAOResult summarizes the geometric crevice AO bake across all baked parts.
type CADBakeAOResult struct {
	Size     int     `json:"size"`
	Samples  int     `json:"samples"`
	Distance float64 `json:"distance"`
	Strength float64 `json:"strength"`
	MeanAO   float64 `json:"meanAO"`
	MinAO    float64 `json:"minAO"`
	Parts    int     `json:"parts"`
	// Device is the device that traced the rays.
	Device rendercore.DeviceInfo `json:"-"`
}

// BakeCADAO traces deterministic cosine-weighted hemisphere rays against the full CAD assembly BVH
// for every covered UV texel of each visible part in b, capturing self-occlusion in recessed alcoves
// and cross-part occlusion at bevel joints and contact seams.
//
// For materials carrying a procedural MetallicRoughnessTexture (such as materials.<name>.texture),
// geometric crevice AO multiplies into the ORM R channel (preserving any procedural micro-AO,
// roughness G, metallic B, baseColor, and normal maps) and binds both MetallicRoughnessTexture and
// OcclusionTexture to the composited per-part ORM texture. For untextured CAD materials, a per-part
// OcclusionTexture is attached while preserving their exact scalar Roughness and Metallic factors.
// Each baked part receives a distinct MaterialID so GLB export keeps every part's occlusion map separate.
func BakeCADAO(ctx context.Context, b *scenemodel.Built, opts CADBakeAOOptions) (CADBakeAOResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return CADBakeAOResult{}, err
	}
	if b == nil {
		return CADBakeAOResult{}, errors.New("cad bake-ao: nil scene")
	}

	size := opts.Size
	if size == 0 {
		size = DefaultCADBakeAOSize
	}
	if !scenecore5.IsValidBakeSize(size) {
		return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: size %d must be a power of two between 64 and %d", size, scenecore3.MaxTextureSize)
	}
	samples := opts.Samples
	if samples == 0 {
		samples = DefaultCADBakeAOSamples
	}
	if samples < 1 || samples > 256 {
		return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: samples %d must be between 1 and 256", samples)
	}
	if math.IsNaN(opts.Distance) || math.IsInf(opts.Distance, 0) || opts.Distance < 0 {
		return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: distance must be finite and non-negative, got %v", opts.Distance)
	}
	strength := opts.Strength
	if !opts.SetStrength && strength == 0 {
		strength = 1.0
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: strength must be in [0, 1], got %v", strength)
	}

	parts := CollectProjectParts(b)
	if len(parts) == 0 {
		return CADBakeAOResult{}, errors.New("cad bake-ao: scene has no visible geometry")
	}
	for _, pp := range parts {
		if len(pp.P.Mesh.UVs) != len(pp.P.Mesh.Positions) {
			return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: part %q has no UVs (%d UVs for %d vertices)", pp.D.Object, len(pp.P.Mesh.UVs), len(pp.P.Mesh.Positions))
		}
	}

	bvh, _ := ProjectBVH(parts)
	tracer, err := sceneassembly.OpenAOTracer(opts.Device, bvh)
	if err != nil {
		return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: %w", err)
	}
	defer tracer.Close()
	diagLen := max(bvh.Diag, 1e-4)
	aoDist := opts.Distance
	if aoDist <= 0 {
		aoDist = DefaultCADBakeAODistanceFraction * diagLen
	}
	aoEps := max(1e-5*diagLen, 1e-6)
	if aoEps > 0.01*aoDist {
		aoEps = max(0.01*aoDist, 1e-9)
	}

	// Track existing MaterialIDs so parts that previously shared a CAD material each get
	// a distinct MaterialID for their per-part baked occlusion/ORM map.
	var maxMatID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if d.Parts[pi].MaterialID > maxMatID {
				maxMatID = d.Parts[pi].MaterialID
			}
		}
	}
	usedMatID := make(map[uint32]bool, len(parts))

	var (
		totalCovered int
		totalSumAO   float64
		minAO        = 1.0
	)

	areas := make([]float64, len(parts))
	largest := 0.0
	for i, pp := range parts {
		areas[i] = partArea(pp)
		largest = max(largest, areas[i])
	}

	fullSize := size
	for partIdx, pp := range parts {
		if err := ctx.Err(); err != nil {
			return CADBakeAOResult{}, err
		}
		size := partAOSize(fullSize, areas[partIdx], largest)
		meshes := []render3d.Mesh{pp.P.Mesh}
		owner, tris := scenesculpt.RasterizeAtlas(size, meshes)

		triGeomN := make([][3]float64, len(tris))
		for ti, t := range tris {
			p0, p1, p2 := pp.Pos[t.Idx[0]], pp.Pos[t.Idx[1]], pp.Pos[t.Idx[2]]
			fn := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0))
			if scenesculpt.Norm3(fn) > 1e-20 {
				triGeomN[ti] = scenesculpt.Unit3(fn)
			} else {
				triGeomN[ti] = pp.Nrm[t.Idx[0]]
			}
		}

		aoBuf := make([]float32, size*size*3)
		if err := tracer.Each(ctx, size*size, func(o int, trace sceneassembly.AOTrace) {
			own := owner[o]
			if own == scenesculpt.AtlasUncovered {
				return
			}
			x, y := o%size, o/size
			bw, t, ok := scenesculpt.AtlasTexelBary(size, meshes, tris, own, x, y)
			if !ok {
				return
			}
			bw = clampBary3(bw)
			var hitPos, nh [3]float64
			for k := range 3 {
				vi := t.Idx[k]
				w := bw[k]
				p, n := pp.Pos[vi], pp.Nrm[vi]
				hitPos[0] += w * p[0]
				hitPos[1] += w * p[1]
				hitPos[2] += w * p[2]
				nh[0] += w * n[0]
				nh[1] += w * n[1]
				nh[2] += w * n[2]
			}
			geomN := triGeomN[AtlasOwnerTri(own)]
			if scenecore3.Dot3(nh, nh) > 1e-18 {
				nh = scenesculpt.Unit3(nh)
			} else {
				nh = geomN
			}
			if scenecore3.Dot3(nh, geomN) < 0 {
				geomN = scenesculpt.Scale3(geomN, -1)
			}
			ao := 1.0
			if len(bvh.Tris) > 0 {
				ao = trace.HitAO(hitPos, nh, geomN, aoDist, aoEps, samples, x, y, partIdx)
			}
			ao32 := float32(ao)
			aoBuf[3*o], aoBuf[3*o+1], aoBuf[3*o+2] = ao32, ao32, ao32
		}); err != nil {
			return CADBakeAOResult{}, err
		}

		for o, own := range owner {
			if own == scenesculpt.AtlasUncovered {
				continue
			}
			v := float64(aoBuf[3*o])
			totalCovered++
			totalSumAO += v
			if v < minAO {
				minAO = v
			}
		}

		aoImg := scenesculpt.FinishLinearAtlas(size, aoBuf, owner, [3]float64{1, 1, 1})

		if usedMatID[pp.P.MaterialID] {
			maxMatID++
			pp.P.MaterialID = maxMatID
		}
		usedMatID[pp.P.MaterialID] = true

		texPrefix := pp.D.Object
		if texPrefix == "" {
			texPrefix = fmt.Sprintf("part_%d", partIdx)
		}
		if pp.P.Material.Name != "" {
			texPrefix += "_" + pp.P.Material.Name
		} else if len(pp.D.Parts) > 1 {
			texPrefix = fmt.Sprintf("%s_%d", texPrefix, partIdx)
		}

		m := &pp.P.Material
		switch {
		case m.MetallicRoughnessTexture != nil && m.MetallicRoughnessTexture.Image != nil:
			ormImg, err := compositeCADORM(m.MetallicRoughnessTexture, m.OcclusionTexture, aoImg)
			if err != nil {
				return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: composite ORM for %q: %w", pp.D.Object, err)
			}
			ormTex := &scenemodel.Texture{
				Name:    texPrefix + "_orm",
				Image:   ormImg,
				Sampler: render3d.SamplerLinearClamp(),
				Mipmaps: true,
			}
			m.MetallicRoughnessTexture = ormTex
			m.OcclusionTexture = ormTex
			m.OcclusionStrength = float32(strength)
		case m.OcclusionTexture != nil && m.OcclusionTexture.Image != nil:
			occImg, err := compositeCADOcclusion(m.OcclusionTexture, aoImg)
			if err != nil {
				return CADBakeAOResult{}, fmt.Errorf("cad bake-ao: composite occlusion for %q: %w", pp.D.Object, err)
			}
			occTex := &scenemodel.Texture{
				Name:    texPrefix + "_ao",
				Image:   occImg,
				Sampler: render3d.SamplerLinearClamp(),
				Mipmaps: true,
			}
			m.OcclusionTexture = occTex
			m.OcclusionStrength = float32(strength)
		default:
			aoTex := &scenemodel.Texture{
				Name:    texPrefix + "_ao",
				Image:   aoImg,
				Sampler: render3d.SamplerLinearClamp(),
				Mipmaps: true,
			}
			m.OcclusionTexture = aoTex
			m.OcclusionStrength = float32(strength)
		}
	}

	distinctMats := map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			distinctMats[d.Parts[pi].MaterialID] = true
		}
	}
	b.Materials = len(distinctMats)

	meanAO := 1.0
	if totalCovered > 0 {
		meanAO = totalSumAO / float64(totalCovered)
	}
	return CADBakeAOResult{
		Size:     size,
		Samples:  samples,
		Distance: math.Round(aoDist*1e6) / 1e6,
		Strength: math.Round(strength*1e4) / 1e4,
		MeanAO:   math.Round(meanAO*1e4) / 1e4,
		MinAO:    math.Round(minAO*1e4) / 1e4,
		Parts:    len(parts),
		Device:   tracer.Device,
	}, nil
}

// partAOSize is the side of the occlusion map of a part of the given area, full for the largest part and at least 64.
func partAOSize(full int, area, largest float64) int {
	size := full
	// Halving the side quarters the texels.
	for size > 64 && area*4 <= largest*float64(size)/float64(full)*float64(size)/float64(full) {
		size /= 2
	}
	return size
}

// partArea is the world-space surface area of pp in square metres.
func partArea(pp ProjectPart) float64 {
	idx := func(i int) int { return i }
	n := len(pp.Pos)
	if len(pp.P.Mesh.Indices) > 0 {
		idx = func(i int) int { return int(pp.P.Mesh.Indices[i]) }
		n = len(pp.P.Mesh.Indices)
	}
	sum := 0.0
	for i := 0; i+2 < n; i += 3 {
		a, b, c := pp.Pos[idx(i)], pp.Pos[idx(i+1)], pp.Pos[idx(i+2)]
		sum += scenesculpt.Norm3(scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))) / 2
	}
	return sum
}

func clampBary3(bw [3]float64) [3]float64 {
	if bw[0] >= 0 && bw[1] >= 0 && bw[2] >= 0 {
		return bw
	}
	w0, w1, w2 := max(bw[0], 0), max(bw[1], 0), max(bw[2], 0)
	s := w0 + w1 + w2
	if s > 1e-12 {
		return [3]float64{w0 / s, w1 / s, w2 / s}
	}
	return [3]float64{1.0 / 3.0, 1.0 / 3.0, 1.0 / 3.0}
}

// compositeCADORM multiplies baked geometric crevice AO (aoImg R) with any existing occlusion
// texture's R channel while preserving mrTex's roughness (G) and metallic (B) channels.
func compositeCADORM(mrTex, occTex *scenemodel.Texture, aoImg *image.NRGBA) (*image.NRGBA, error) {
	mrB := mrTex.Image.Bounds()
	mrW, mrH := mrB.Dx(), mrB.Dy()
	aoB := aoImg.Bounds()
	aoW, aoH := aoB.Dx(), aoB.Dy()
	outW, outH := max(mrW, aoW), max(mrH, aoH)

	// Fast exact path when procedural ORM and baked AO share identical NRGBA dimensions.
	if outW == mrW && outH == mrH && outW == aoW && outH == aoH && (occTex == nil || occTex == mrTex) {
		if mrNRGBA, ok := mrTex.Image.(*image.NRGBA); ok && mrB.Min.X == 0 && mrB.Min.Y == 0 {
			out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
			hasOcc := occTex != nil
			for y := range outH {
				mrRow := mrNRGBA.Pix[y*mrNRGBA.Stride:]
				aoRow := aoImg.Pix[y*aoImg.Stride:]
				outRow := out.Pix[y*out.Stride:]
				for x := range outW {
					i := 4 * x
					occ := float64(aoRow[i]) / 255.0
					if hasOcc {
						occ *= float64(mrRow[i]) / 255.0
					}
					outRow[i] = uint8(math.Round(scenesculpt.ClampF64(occ, 0, 1) * 255))
					outRow[i+1] = mrRow[i+1]
					outRow[i+2] = mrRow[i+2]
					outRow[i+3] = 255
				}
			}
			return out, nil
		}
	}

	mrSampler, err := scenecore5.NewBakeTex(mrTex)
	if err != nil {
		return nil, err
	}
	var occSampler *scenecore4.BakeTex
	if occTex == mrTex {
		occSampler = mrSampler
	} else if occTex != nil && occTex.Image != nil {
		occSampler, err = scenecore5.NewBakeTex(occTex)
		if err != nil {
			return nil, err
		}
	}
	var aoSampler *scenecore4.BakeTex
	if outW != aoW || outH != aoH {
		aoSampler, err = scenecore5.NewBakeTex(&scenemodel.Texture{Image: aoImg, Sampler: render3d.SamplerLinearClamp()})
		if err != nil {
			return nil, err
		}
	}

	mrNRGBA, mrDirect := mrTex.Image.(*image.NRGBA)
	mrDirect = mrDirect && outW == mrW && outH == mrH && mrB.Min.X == 0 && mrB.Min.Y == 0

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	enc := func(v float64) uint8 { return uint8(math.Round(scenesculpt.ClampF64(v, 0, 1) * 255)) }
	for y := range outH {
		v := (float64(y) + 0.5) / float64(outH)
		outRow := out.Pix[y*out.Stride:]
		for x := range outW {
			u := (float64(x) + 0.5) / float64(outW)
			var geom float64
			if aoSampler == nil {
				geom = float64(aoImg.Pix[y*aoImg.Stride+4*x]) / 255.0
			} else {
				geom = aoSampler.SampleBilinear(u, v, false)[0]
			}

			var gByte, bByte uint8
			var occ float64
			if mrDirect {
				i := y*mrNRGBA.Stride + 4*x
				gByte = mrNRGBA.Pix[i+1]
				bByte = mrNRGBA.Pix[i+2]
				occ = geom
				if occSampler == mrSampler {
					occ *= float64(mrNRGBA.Pix[i]) / 255.0
				} else if occSampler != nil {
					occ *= occSampler.SampleBilinear(u, v, false)[0]
				}
			} else {
				mr := mrSampler.SampleBilinear(u, v, false)
				gByte = enc(mr[1])
				bByte = enc(mr[2])
				occ = geom
				if occSampler == mrSampler {
					occ *= mr[0]
				} else if occSampler != nil {
					occ *= occSampler.SampleBilinear(u, v, false)[0]
				}
			}
			i := 4 * x
			outRow[i] = enc(occ)
			outRow[i+1] = gByte
			outRow[i+2] = bByte
			outRow[i+3] = 255
		}
	}
	return out, nil
}

// compositeCADOcclusion multiplies an existing standalone OcclusionTexture's R channel with aoImg.
func compositeCADOcclusion(occTex *scenemodel.Texture, aoImg *image.NRGBA) (*image.NRGBA, error) {
	occB := occTex.Image.Bounds()
	occW, occH := occB.Dx(), occB.Dy()
	aoB := aoImg.Bounds()
	aoW, aoH := aoB.Dx(), aoB.Dy()
	outW, outH := max(occW, aoW), max(occH, aoH)

	occSampler, err := scenecore5.NewBakeTex(occTex)
	if err != nil {
		return nil, err
	}
	var aoSampler *scenecore4.BakeTex
	if outW != aoW || outH != aoH {
		aoSampler, err = scenecore5.NewBakeTex(&scenemodel.Texture{Image: aoImg, Sampler: render3d.SamplerLinearClamp()})
		if err != nil {
			return nil, err
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	enc := func(v float64) uint8 { return uint8(math.Round(scenesculpt.ClampF64(v, 0, 1) * 255)) }
	for y := range outH {
		v := (float64(y) + 0.5) / float64(outH)
		outRow := out.Pix[y*out.Stride:]
		for x := range outW {
			u := (float64(x) + 0.5) / float64(outW)
			var geom float64
			if aoSampler == nil {
				geom = float64(aoImg.Pix[y*aoImg.Stride+4*x]) / 255.0
			} else {
				geom = aoSampler.SampleBilinear(u, v, false)[0]
			}
			prev := occSampler.SampleBilinear(u, v, false)[0]
			c := enc(prev * geom)
			i := 4 * x
			outRow[i], outRow[i+1], outRow[i+2], outRow[i+3] = c, c, c, 255
		}
	}
	return out, nil
}
