package authormeshbook

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"sync"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlightmap"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultLightmapSize is the default square lightmap texture resolution in pixels.
	DefaultLightmapSize = 512
	// MinLightmapSize is the minimum allowed lightmap resolution in pixels.
	MinLightmapSize = 16
	// MaxLightmapSize is the maximum allowed lightmap resolution in pixels.
	MaxLightmapSize = 4096
	// DefaultLightmapSamples is the default number of jittered direct sun shadow rays per texel.
	DefaultLightmapSamples = 16
	// DefaultLightmapAOSamples is the default number of cosine-weighted hemisphere AO/sky rays per texel.
	DefaultLightmapAOSamples = 32
	// DefaultLightmapDilate is the default multi-pixel UV edge dilation radius in pixels.
	DefaultLightmapDilate = 4
	// DefaultLightmapSunIntensity is the default direct directional sun intensity.
	DefaultLightmapSunIntensity = 1.2
	// DefaultLightmapSunAngleDeg is the default sun angular radius in degrees for soft penumbras.
	DefaultLightmapSunAngleDeg = 2.0
)

// DefaultLightmapSunDir is the default world-space unit direction pointing toward the sun.
var DefaultLightmapSunDir = [3]float64{0.4, 0.85, 0.35}

// DefaultLightmapSunColor is the default linear RGB color for the direct sun light (#fff6e5 in sRGB).
var DefaultLightmapSunColor = [3]float64{1.0, 0.9216, 0.7835}

// DefaultLightmapSkyColor is the default linear RGB color for the upper hemisphere sky (#8eb4e6 in sRGB).
var DefaultLightmapSkyColor = [3]float64{0.2705, 0.4564, 0.7913}

// DefaultLightmapGroundColor is the default linear RGB color for the lower hemisphere ground bounce (#3b352e in sRGB).
var DefaultLightmapGroundColor = [3]float64{0.0437, 0.0356, 0.0273}

// LightmapBakeOptions configures BakeLightmap.
type LightmapBakeOptions struct {
	// Size is the square lightmap texture resolution in pixels (defaults to DefaultLightmapSize when 0).
	Size int
	// AutoUV2 generates non-overlapping TEXCOORD_1 (UV2) lightmap charts before baking.
	AutoUV2 bool
	// SunDir is the world-space direction pointing toward the directional sun light.
	SunDir [3]float64
	// HasSunDir indicates SunDir was explicitly provided.
	HasSunDir bool
	// SunColor is the linear RGB color of the directional sun light.
	SunColor [3]float64
	// HasSunColor indicates SunColor was explicitly provided.
	HasSunColor bool
	// SunIntensity scales the direct directional sun irradiance.
	SunIntensity float64
	// HasSunIntensity indicates SunIntensity was explicitly provided (allowing 0 to disable direct sun).
	HasSunIntensity bool
	// SunAngleDeg is the angular radius in degrees of the sun disc for soft shadow penumbras.
	SunAngleDeg float64
	// HasSunAngle indicates SunAngleDeg was explicitly provided (allowing 0 for hard shadows).
	HasSunAngle bool
	// Samples is the number of jittered shadow rays per texel for direct sun visibility (defaults to DefaultLightmapSamples when 0).
	Samples int
	// SkyColor is the linear RGB color of the upper hemisphere sky.
	SkyColor [3]float64
	// HasSkyColor indicates SkyColor was explicitly provided.
	HasSkyColor bool
	// GroundColor is the linear RGB color of the lower hemisphere ground bounce.
	GroundColor [3]float64
	// HasGroundColor indicates GroundColor was explicitly provided.
	HasGroundColor bool
	// AOSamples is the number of cosine-weighted hemisphere rays per texel for AO and sky/ground bounce.
	AOSamples int
	// HasAOSamples indicates AOSamples was explicitly provided (allowing 0 to disable hemisphere/AO rays).
	HasAOSamples bool
	// AORadius is the maximum hemisphere AO ray distance in world units (0 auto-computes 50% of scene diagonal).
	AORadius float64
	// Dilate is the number of iterative UV chart edge dilation passes in pixels.
	Dilate int
	// HasDilate indicates Dilate was explicitly provided (allowing 0 to disable dilation).
	HasDilate bool
	// Linear outputs linear HDR-clamped RGB instead of sRGB-encoded RGB in Lightmap and Direct images.
	Linear bool
	// Seed seeds the deterministic per-texel sampling PRNG.
	Seed int64
	// WantAO requests generating the standalone grayscale AO image in LightmapBakeResult.AO.
	WantAO bool
	// WantDirect requests generating the standalone direct lighting/shadow image in LightmapBakeResult.Direct.
	WantDirect bool
	// StitchSeams solves the texels along every UV seam of a smooth surface so bilinear lookups on both sides match, then dilates the gutters again.
	StitchSeams bool
	// CheckLeaks reports texels sampling inside geometry, texels straddling occluders, overlapping charts and under-sampled charts in LightmapBakeReport.Leaks.
	CheckLeaks bool
	// FixLeaks moves the samples of texels inside geometry out to the nearest outside face, or fills them from valid neighbours when none is near; it implies CheckLeaks.
	FixLeaks bool
	// LeakDistance is the ray length in world units within which a back face makes a texel's sample count as inside geometry (0 picks 10% of the scene diagonal).
	LeakDistance float64
	// TexelsPerUnit is the lightmap texel density charts are held to (0 uses the area-weighted median of the charts).
	TexelsPerUnit float64
	// WantOverlay requests LightmapBakeResult.Overlay, the lightmap with the leak findings drawn over it; it implies CheckLeaks.
	WantOverlay bool
}

// LightmapBakeReport summarizes statistics from a BakeLightmap run.
type LightmapBakeReport struct {
	Size             int     `json:"size"`
	UVChannel        string  `json:"uvChannel"`
	AutoUV2          bool    `json:"autoUV2,omitempty"`
	TriangleCount    int     `json:"triangleCount"`
	CoveredTexels    int     `json:"coveredTexels"`
	TexelCoveragePct float64 `json:"texelCoveragePct"`
	DilatedPixels    int     `json:"dilatedPixels"`
	RayCount         int64   `json:"rayCount"`
	MinLuminance     float64 `json:"minLuminance"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MaxLuminance     float64 `json:"maxLuminance"`
	MeanAO           float64 `json:"meanAO"`
	AORadius         float64 `json:"aoRadius"`
	// Seams reports seam stitching when StitchSeams is set.
	Seams *LightmapSeamReport `json:"seams,omitempty"`
	// Leaks reports the light-leak checks when CheckLeaks, FixLeaks or WantOverlay is set.
	Leaks *LightmapLeakReport `json:"leaks,omitempty"`
}

// LightmapBakeResult holds the baked images and summary report returned by BakeLightmap.
type LightmapBakeResult struct {
	Lightmap *image.RGBA
	AO       *image.Gray
	Direct   *image.RGBA
	// Overlay is the lightmap dimmed to grey with each texel's leak finding drawn over it, when WantOverlay is set.
	Overlay *image.RGBA
	Report  LightmapBakeReport
}

// SRGBToLinearRGB converts an sRGB [0,1] RGB triple to linear RGB.
func SRGBToLinearRGB(c [3]float64) [3]float64 {
	return [3]float64{
		SrgbToLinearChannel(c[0]),
		SrgbToLinearChannel(c[1]),
		SrgbToLinearChannel(c[2]),
	}
}

func SrgbToLinearChannel(c float64) float64 {
	c = LbClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func LinearToSRGBChannel(c float64) float64 {
	c = LbClamp01(c)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func encodeChannelU8(v float64, linear bool) uint8 {
	if !linear {
		v = LinearToSRGBChannel(v)
	} else {
		v = LbClamp01(v)
	}
	return uint8(math.Round(LbClamp01(v) * 255.0))
}

// BakeLightmap rasterizes all visible mesh triangles of built into UV space (preferring
// TEXCOORD_1 / UV2, falling back to TEXCOORD_0, or auto-generating UV2 when opts.AutoUV2 is set),
// computes Cycles-inspired direct directional sun lighting with soft BVH shadows plus
// cosine-weighted hemisphere sky/ground bounce and ambient occlusion, and applies multi-pixel
// UV edge dilation to eliminate mipmap/bilinear seam bleeding.
func BakeLightmap(built *scenemodel.Built, opts LightmapBakeOptions) (LightmapBakeResult, error) {
	if built == nil {
		return LightmapBakeResult{}, errors.New("lightbake: nil built scene")
	}

	size := opts.Size
	if size == 0 {
		size = DefaultLightmapSize
	}
	if size < MinLightmapSize || size > MaxLightmapSize {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: size must be between %d and %d, got %d", MinLightmapSize, MaxLightmapSize, size)
	}

	sunDir := DefaultLightmapSunDir
	if opts.HasSunDir {
		sunDir = opts.SunDir
	}
	sunLen := LbLen3(sunDir)
	if math.IsNaN(sunLen) || math.IsInf(sunLen, 0) || sunLen <= 1e-12 {
		return LightmapBakeResult{}, errors.New("lightbake: sun-dir must be a non-zero vector")
	}
	sunDir = LbScale3(sunDir, 1.0/sunLen)

	sunColor := DefaultLightmapSunColor
	if opts.HasSunColor {
		sunColor = opts.SunColor
	}

	sunIntensity := DefaultLightmapSunIntensity
	if opts.HasSunIntensity {
		sunIntensity = opts.SunIntensity
	}
	if math.IsNaN(sunIntensity) || math.IsInf(sunIntensity, 0) || sunIntensity < 0 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: sun-intensity must be non-negative, got %v", sunIntensity)
	}

	sunAngleDeg := DefaultLightmapSunAngleDeg
	if opts.HasSunAngle {
		sunAngleDeg = opts.SunAngleDeg
	}
	if math.IsNaN(sunAngleDeg) || math.IsInf(sunAngleDeg, 0) || sunAngleDeg < 0 || sunAngleDeg > 45 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: sun-angle must be between 0 and 45 degrees, got %v", sunAngleDeg)
	}

	samples := opts.Samples
	if samples == 0 {
		samples = DefaultLightmapSamples
	}
	if samples < 1 || samples > 256 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: samples must be between 1 and 256, got %d", samples)
	}

	skyColor := DefaultLightmapSkyColor
	if opts.HasSkyColor {
		skyColor = opts.SkyColor
	}

	groundColor := DefaultLightmapGroundColor
	if opts.HasGroundColor {
		groundColor = opts.GroundColor
	}

	aoSamples := DefaultLightmapAOSamples
	if opts.HasAOSamples {
		aoSamples = opts.AOSamples
	}
	if aoSamples < 0 || aoSamples > 256 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: ao-samples must be between 0 and 256, got %d", aoSamples)
	}

	if math.IsNaN(opts.AORadius) || math.IsInf(opts.AORadius, 0) || opts.AORadius < 0 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: ao-radius must be non-negative, got %v", opts.AORadius)
	}
	if math.IsNaN(opts.LeakDistance) || math.IsInf(opts.LeakDistance, 0) || opts.LeakDistance < 0 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: leak-distance must be non-negative, got %v", opts.LeakDistance)
	}
	if math.IsNaN(opts.TexelsPerUnit) || math.IsInf(opts.TexelsPerUnit, 0) || opts.TexelsPerUnit < 0 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: texels-per-unit must be non-negative, got %v", opts.TexelsPerUnit)
	}

	dilate := DefaultLightmapDilate
	if opts.HasDilate {
		dilate = opts.Dilate
	}
	if dilate < 0 || dilate > 64 {
		return LightmapBakeResult{}, fmt.Errorf("lightbake: dilate must be between 0 and 64, got %d", dilate)
	}

	if opts.AutoUV2 {
		margin := max(dilate, 2)
		if margin*2 >= size {
			margin = max(1, size/8)
		}
		if _, err := sceneuvlightmap.GenerateBuiltUV2(built, "", sceneuvlightmap.UV2GenerateOptions{
			Size:   size,
			Margin: margin,
		}); err != nil {
			return LightmapBakeResult{}, fmt.Errorf("lightbake: auto-uv2: %w", err)
		}
	}

	tris, meshes, uvChannel, sceneMin, sceneMax, err := extractLightmapTriangles(built)
	if err != nil {
		return LightmapBakeResult{}, err
	}
	if len(tris) == 0 {
		return LightmapBakeResult{}, errors.New("lightbake: no visible mesh triangles to bake")
	}

	diagVec := LbSub3(sceneMax, sceneMin)
	sceneDiag := LbLen3(diagVec)
	if sceneDiag < 1e-6 {
		sceneDiag = 1.0
	}

	aoRadius := opts.AORadius
	if aoRadius == 0 {
		aoRadius = max(0.5, 0.5*sceneDiag)
	}
	rayBias := max(1e-4, sceneDiag*1e-4)

	charts := lbLabelCharts(tris, sceneDiag)
	bvh := BuildLBBVH(tris)
	texels, conflicts := rasterizeLightmapTexels(tris, size)

	totalPixels := size * size
	lightBuf := make([][3]float64, totalPixels)
	aoBuf := make([]float64, totalPixels)
	directBuf := make([][3]float64, totalPixels)
	valid := make([]bool, totalPixels)
	for i := range texels {
		if texels[i].valid {
			valid[i] = true
		}
	}

	// Light-leak checks run on the sample points before any is shaded, so FixLeaks can move them first.
	var leakJob *lbLeakJob
	var leaks lbLeakResult
	var holes []bool
	pushed := 0
	if opts.CheckLeaks || opts.FixLeaks || opts.WantOverlay {
		leakDist := opts.LeakDistance
		if leakDist == 0 {
			leakDist = 0.1 * sceneDiag
		}
		texelWorld := make([]float64, len(charts))
		for i := range charts {
			if d := charts[i].texelsPerUnit(size); d > 0 {
				texelWorld[i] = 1 / d
			}
		}
		leakJob = &lbLeakJob{size: size, texels: texels, tris: tris, charts: charts, bvh: bvh, leakDist: leakDist, rayBias: rayBias, texelWorld: texelWorld, seed: uint64(opts.Seed)}
		leaks = lbCheckLeaks(leakJob, conflicts, opts.TexelsPerUnit)
		if opts.FixLeaks {
			for idx, f := range leaks.flags {
				if f&lbFlagInside == 0 {
					continue
				}
				if leaks.canPush[idx] {
					texels[idx].pos = leaks.outside[idx]
					leaks.flags[idx] |= lbFlagFixed
					pushed++
					continue
				}
				if holes == nil {
					holes = make([]bool, totalPixels)
				}
				holes[idx] = true
			}
		}
	}

	sunT, sunB := lbBasis(sunDir)
	tanSunCone := math.Tan(sunAngleDeg * math.Pi / 180.0)
	seed := uint64(opts.Seed)

	type workerStats struct {
		rays    int64
		covered int
		minLum  float64
		maxLum  float64
		sumLum  float64
		sumAO   float64
	}

	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	if workers > size {
		workers = size
	}
	stats := make([]workerStats, workers)

	var wg sync.WaitGroup
	rowsPerWorker := (size + workers - 1) / workers
	for w := range workers {
		y0 := w * rowsPerWorker
		y1 := min(size, y0+rowsPerWorker)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func(workerIdx, startY, endY int) {
			defer wg.Done()
			ws := workerStats{
				minLum: math.Inf(1),
				maxLum: math.Inf(-1),
			}
			for py := startY; py < endY; py++ {
				rowOff := py * size
				for px := range size {
					idx := rowOff + px
					tex := &texels[idx]
					if !tex.valid {
						continue
					}
					ws.covered++

					rng := newLBRNG(seed, uint64(idx))
					origin := LbAdd3(tex.pos, LbScale3(tex.geoN, rayBias))

					// 1. Direct directional sun light with soft BVH shadow rays.
					var directRGB [3]float64
					ndotl := LbDot3(tex.normal, sunDir)
					if ndotl > 0 && sunIntensity > 0 {
						unoccluded := 0
						for s := range samples {
							rayDir := sunDir
							if samples > 1 && tanSunCone > 0 {
								// Stratified disk sampling around sunDir for soft penumbras.
								r := math.Sqrt((float64(s)+rng.NextFloat64())/float64(samples)) * tanSunCone
								phi := 2.0 * math.Pi * rng.NextFloat64()
								c, sn := math.Cos(phi), math.Sin(phi)
								rayDir = LbNorm3(LbAdd3(
									sunDir,
									LbAdd3(LbScale3(sunT, r*c), LbScale3(sunB, r*sn)),
								))
							}
							ws.rays++
							if !bvh.AnyHit(origin, rayDir, 0, math.Inf(1), tex.triID) {
								unoccluded++
							}
						}
						vis := float64(unoccluded) / float64(samples)
						directRGB = LbScale3(sunColor, sunIntensity*ndotl*vis)
					}

					// 2. Cosine-weighted hemisphere sky/ground bounce + ambient occlusion.
					aoVal := 1.0
					var indirectRGB [3]float64
					if aoSamples > 0 {
						nT, nB := lbBasis(tex.normal)
						aoUnoccluded := 0
						for s := range aoSamples {
							u1 := (float64(s) + rng.NextFloat64()) / float64(aoSamples)
							u2 := rng.NextFloat64()
							r := math.Sqrt(u1)
							phi := 2.0 * math.Pi * u2
							cosTheta := math.Sqrt(max(0.0, 1.0-u1))
							c, sn := math.Cos(phi), math.Sin(phi)
							rayDir := LbNorm3(LbAdd3(
								LbAdd3(LbScale3(nT, r*c), LbScale3(nB, r*sn)),
								LbScale3(tex.normal, cosTheta),
							))
							ws.rays++
							if !bvh.AnyHit(origin, rayDir, 0, aoRadius, tex.triID) {
								aoUnoccluded++
								hemiT := LbClamp01(0.5 * (rayDir[1] + 1.0))
								env := LbLerp3(groundColor, skyColor, hemiT)
								indirectRGB = LbAdd3(indirectRGB, env)
							}
						}
						invAO := 1.0 / float64(aoSamples)
						aoVal = float64(aoUnoccluded) * invAO
						indirectRGB = LbScale3(indirectRGB, invAO)
					}

					totalRGB := LbAdd3(directRGB, indirectRGB)
					lightBuf[idx] = totalRGB
					aoBuf[idx] = aoVal
					directBuf[idx] = directRGB

					lum := 0.2126*totalRGB[0] + 0.7152*totalRGB[1] + 0.0722*totalRGB[2]
					if lum < ws.minLum {
						ws.minLum = lum
					}
					if lum > ws.maxLum {
						ws.maxLum = lum
					}
					ws.sumLum += lum
					ws.sumAO += aoVal
				}
			}
			stats[workerIdx] = ws
		}(w, y0, y1)
	}
	wg.Wait()

	var totalRays int64
	coveredTexels := 0
	minLum := math.Inf(1)
	maxLum := math.Inf(-1)
	sumLum := 0.0
	sumAO := 0.0
	for _, ws := range stats {
		totalRays += ws.rays
		coveredTexels += ws.covered
		if ws.covered > 0 {
			if ws.minLum < minLum {
				minLum = ws.minLum
			}
			if ws.maxLum > maxLum {
				maxLum = ws.maxLum
			}
			sumLum += ws.sumLum
			sumAO += ws.sumAO
		}
	}
	meanLum := 0.0
	meanAO := 0.0
	if coveredTexels > 0 {
		meanLum = sumLum / float64(coveredTexels)
		meanAO = sumAO / float64(coveredTexels)
	} else {
		minLum = 0
		maxLum = 0
	}

	// Inside texels FixLeaks could not move out take their valid neighbours' lighting.
	filled := 0
	if holes != nil {
		for idx, h := range holes {
			if h {
				valid[idx] = false
			}
		}
		filled = dilateLightmapBuffers(size, size, valid, holes, lightBuf, aoBuf, directBuf)
		for idx, h := range holes {
			if !h {
				continue
			}
			if valid[idx] {
				leaks.flags[idx] |= lbFlagFixed
			}
			valid[idx] = true
		}
	}

	// 3. Multi-pixel UV edge dilation into empty gutter pixels.
	covered := slices.Clone(valid)
	dilatedPixels := dilateLightmapBuffers(size, dilate, valid, nil, lightBuf, aoBuf, directBuf)

	// 4. Seam stitching, then dilation again from the covered and stitched texels.
	var seamRep *LightmapSeamReport
	if opts.StitchSeams {
		var stitched []int
		seamRep, stitched = lbStitchSeams(tris, size, sceneDiag, opts.Linear, lightBuf, aoBuf, directBuf)
		if len(stitched) > 0 {
			copy(valid, covered)
			for _, idx := range stitched {
				valid[idx] = true
				if leaks.flags != nil {
					leaks.flags[idx] |= lbFlagSeam
				}
			}
			dilatedPixels = dilateLightmapBuffers(size, dilate, valid, nil, lightBuf, aoBuf, directBuf)
		}
	}

	// Encode output images.
	lightImg := image.NewRGBA(image.Rect(0, 0, size, size))
	var aoImg *image.Gray
	if opts.WantAO {
		aoImg = image.NewGray(image.Rect(0, 0, size, size))
	}
	var directImg *image.RGBA
	if opts.WantDirect {
		directImg = image.NewRGBA(image.Rect(0, 0, size, size))
	}

	for py := range size {
		rowOff := py * size
		for px := range size {
			idx := rowOff + px
			c := lightBuf[idx]
			lightImg.SetRGBA(px, py, color.RGBA{
				R: encodeChannelU8(c[0], opts.Linear),
				G: encodeChannelU8(c[1], opts.Linear),
				B: encodeChannelU8(c[2], opts.Linear),
				A: 255,
			})
			if aoImg != nil {
				v := uint8(math.Round(LbClamp01(aoBuf[idx]) * 255.0))
				aoImg.SetGray(px, py, color.Gray{Y: v})
			}
			if directImg != nil {
				d := directBuf[idx]
				directImg.SetRGBA(px, py, color.RGBA{
					R: encodeChannelU8(d[0], opts.Linear),
					G: encodeChannelU8(d[1], opts.Linear),
					B: encodeChannelU8(d[2], opts.Linear),
					A: 255,
				})
			}
		}
	}

	var leakRep *LightmapLeakReport
	var overlay *image.RGBA
	if leakJob != nil {
		leakRep = lbLeakReport(leakJob, meshes, &leaks, conflicts, pushed, filled)
		if opts.WantOverlay {
			overlay = lbOverlay(size, lightBuf, covered, leaks.flags)
		}
	}

	covPct := 0.0
	if totalPixels > 0 {
		covPct = 100.0 * float64(coveredTexels) / float64(totalPixels)
	}

	return LightmapBakeResult{
		Lightmap: lightImg,
		AO:       aoImg,
		Direct:   directImg,
		Overlay:  overlay,
		Report: LightmapBakeReport{
			Size:             size,
			UVChannel:        uvChannel,
			AutoUV2:          opts.AutoUV2,
			TriangleCount:    len(tris),
			CoveredTexels:    coveredTexels,
			TexelCoveragePct: covPct,
			DilatedPixels:    dilatedPixels,
			RayCount:         totalRays,
			MinLuminance:     minLum,
			MeanLuminance:    meanLum,
			MaxLuminance:     maxLum,
			MeanAO:           meanAO,
			AORadius:         aoRadius,
			Seams:            seamRep,
			Leaks:            leakRep,
		},
	}, nil
}

// lbTri holds one world-space triangle and its UV coordinates for rasterization and BVH raycasts.
type LbTri struct {
	P0, P1, P2    [3]float64 `json:"-" yaml:"-" xml:"-"`
	E1, E2        [3]float64
	n0, n1, n2    [3]float64
	geoN          [3]float64
	uv0, uv1, uv2 [2]float64
	Bmin, Bmax    [3]float64 `json:"-" yaml:"-" xml:"-"`
	Centroid      [3]float64
	Id            int32 `json:"-" yaml:"-" xml:"-"`
	// mesh indexes the lbMesh the triangle came from, and chart its lightmap chart, both set before the BVH copies the triangles.
	mesh, chart int32
}

// lbMesh names one baked part: a drawable's node (or object) and the part's index within it.
type lbMesh struct {
	name string
	part int
}

type lbTexel struct {
	valid  bool
	triID  int32
	pos    [3]float64
	normal [3]float64
	geoN   [3]float64
}

func LbNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func extractLightmapTriangles(built *scenemodel.Built) ([]LbTri, []lbMesh, string, [3]float64, [3]float64, error) {
	// Determine UV channel: prefer TEXCOORD_1 if all visible parts have it; otherwise fall back to TEXCOORD_0.
	hasParts := false
	allHaveUV2 := true
	allHaveUV0 := true
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !LbNodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n < 3 {
				continue
			}
			hasParts = true
			if len(p.Mesh.UV2s) != n {
				allHaveUV2 = false
			}
			if len(p.Mesh.UVs) != n {
				allHaveUV0 = false
			}
		}
	}
	if !hasParts {
		return nil, nil, "", [3]float64{}, [3]float64{}, errors.New("lightbake: no visible mesh geometry to bake")
	}

	useUV2 := false
	uvChannel := "TEXCOORD_0"
	switch {
	case allHaveUV2:
		useUV2 = true
		uvChannel = "TEXCOORD_1"
	case allHaveUV0:
		useUV2 = false
		uvChannel = "TEXCOORD_0"
	default:
		return nil, nil, "", [3]float64{}, [3]float64{}, errors.New("lightbake: mesh is missing UV coordinates (pass -auto-uv2 to generate non-overlapping TEXCOORD_1 charts)")
	}

	sceneMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	sceneMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var tris []LbTri
	var meshes []lbMesh
	var nextID int32

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !LbNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			positions := p.Mesh.Positions
			nVerts := len(positions)
			if nVerts < 3 {
				continue
			}
			meshIdx := int32(len(meshes))
			name := d.Object
			if d.Node.Name != "" {
				name = d.Node.Name
			}
			meshes = append(meshes, lbMesh{name: name, part: pi})
			uvs := p.Mesh.UVs
			if useUV2 {
				uvs = p.Mesh.UV2s
			}
			hasNormals := len(p.Mesh.Normals) == nVerts

			wPos := make([][3]float64, nVerts)
			wNorm := make([][3]float64, nVerts)
			for i, pos := range positions {
				wp := wm.TransformPoint(pos)
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				wPos[i] = v
				for a := range 3 {
					if v[a] < sceneMin[a] {
						sceneMin[a] = v[a]
					}
					if v[a] > sceneMax[a] {
						sceneMax[a] = v[a]
					}
				}
				if hasNormals {
					wn := normalMat.MulVec3(p.Mesh.Normals[i])
					wNorm[i] = LbNorm3([3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)})
				}
			}

			addTri := func(i0, i1, i2 int) {
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
				e1 := LbSub3(p1, p0)
				e2 := LbSub3(p2, p0)
				cross := LbCross3(e1, e2)
				cLen := LbLen3(cross)
				if cLen <= 1e-12 {
					return
				}
				geoN := LbScale3(cross, 1.0/cLen)
				n0, n1, n2 := geoN, geoN, geoN
				if hasNormals {
					if LbLen3(wNorm[i0]) > 1e-6 {
						n0 = wNorm[i0]
					}
					if LbLen3(wNorm[i1]) > 1e-6 {
						n1 = wNorm[i1]
					}
					if LbLen3(wNorm[i2]) > 1e-6 {
						n2 = wNorm[i2]
					}
				}
				bmin := [3]float64{
					min(p0[0], min(p1[0], p2[0])),
					min(p0[1], min(p1[1], p2[1])),
					min(p0[2], min(p1[2], p2[2])),
				}
				bmax := [3]float64{
					max(p0[0], max(p1[0], p2[0])),
					max(p0[1], max(p1[1], p2[1])),
					max(p0[2], max(p1[2], p2[2])),
				}
				tris = append(tris, LbTri{
					P0:       p0,
					P1:       p1,
					P2:       p2,
					E1:       e1,
					E2:       e2,
					n0:       n0,
					n1:       n1,
					n2:       n2,
					geoN:     geoN,
					uv0:      [2]float64{float64(uvs[i0].X), float64(uvs[i0].Y)},
					uv1:      [2]float64{float64(uvs[i1].X), float64(uvs[i1].Y)},
					uv2:      [2]float64{float64(uvs[i2].X), float64(uvs[i2].Y)},
					Bmin:     bmin,
					Bmax:     bmax,
					Centroid: LbScale3(LbAdd3(LbAdd3(p0, p1), p2), 1.0/3.0),
					Id:       nextID,
					mesh:     meshIdx,
				})
				nextID++
			}

			indices := p.Mesh.Indices
			if len(indices) >= 3 {
				for k := 0; k+2 < len(indices); k += 3 {
					addTri(int(indices[k]), int(indices[k+1]), int(indices[k+2]))
				}
			} else {
				for k := 0; k+2 < nVerts; k += 3 {
					addTri(k, k+1, k+2)
				}
			}
		}
	}

	return tris, meshes, uvChannel, sceneMin, sceneMax, nil
}

// lbConflict records a texel centre that triangles of two different charts both cover.
type lbConflict struct {
	idx            int
	chartA, chartB int32
}

// rasterizeLightmapTexels samples each texel centre covered by a triangle, the last triangle winning, and reports every texel two charts cover.
func rasterizeLightmapTexels(tris []LbTri, size int) ([]lbTexel, []lbConflict) {
	texels := make([]lbTexel, size*size)
	var conflicts []lbConflict
	fSize := float64(size)

	for i := range tris {
		tri := &tris[i]
		x0, y0 := tri.uv0[0]*fSize, tri.uv0[1]*fSize
		x1, y1 := tri.uv1[0]*fSize, tri.uv1[1]*fSize
		x2, y2 := tri.uv2[0]*fSize, tri.uv2[1]*fSize

		area := (x1-x0)*(y2-y0) - (x2-x0)*(y1-y0)
		if math.Abs(area) < 1e-12 {
			continue
		}
		invArea := 1.0 / area

		minX := max(0, int(math.Floor(min(x0, min(x1, x2)))))
		maxX := min(size-1, int(math.Ceil(max(x0, max(x1, x2)))))
		minY := max(0, int(math.Floor(min(y0, min(y1, y2)))))
		maxY := min(size-1, int(math.Ceil(max(y0, max(y1, y2)))))

		wroteAny := false
		for py := minY; py <= maxY; py++ {
			cy := float64(py) + 0.5
			rowOff := py * size
			for px := minX; px <= maxX; px++ {
				cx := float64(px) + 0.5
				w0 := ((x1-cx)*(y2-cy) - (x2-cx)*(y1-cy)) * invArea
				w1 := ((x2-cx)*(y0-cy) - (x0-cx)*(y2-cy)) * invArea
				w2 := 1.0 - w0 - w1
				if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
					continue
				}
				w0 = max(0.0, w0)
				w1 = max(0.0, w1)
				w2 = max(0.0, w2)
				wSum := w0 + w1 + w2
				if wSum <= 0 {
					continue
				}
				invSum := 1.0 / wSum
				w0 *= invSum
				w1 *= invSum
				w2 *= invSum

				pos := LbAdd3(LbAdd3(LbScale3(tri.P0, w0), LbScale3(tri.P1, w1)), LbScale3(tri.P2, w2))
				nrm := LbAdd3(LbAdd3(LbScale3(tri.n0, w0), LbScale3(tri.n1, w1)), LbScale3(tri.n2, w2))
				if LbLen3(nrm) > 1e-8 {
					nrm = LbNorm3(nrm)
				} else {
					nrm = tri.geoN
				}
				geoN := tri.geoN
				if LbDot3(geoN, nrm) < 0 {
					geoN = LbScale3(geoN, -1)
				}
				if prev := &texels[rowOff+px]; prev.valid && tris[prev.triID].chart != tri.chart {
					conflicts = append(conflicts, lbConflict{idx: rowOff + px, chartA: tris[prev.triID].chart, chartB: tri.chart})
				}
				texels[rowOff+px] = lbTexel{
					valid:  true,
					triID:  tri.Id,
					pos:    pos,
					normal: nrm,
					geoN:   geoN,
				}
				wroteAny = true
			}
		}

		// Ensure sub-pixel triangles still receive at least one sample at their UV centroid.
		if !wroteAny {
			cx := int(math.Floor((x0 + x1 + x2) / 3.0))
			cy := int(math.Floor((y0 + y1 + y2) / 3.0))
			if cx >= 0 && cx < size && cy >= 0 && cy < size {
				idx := cy*size + cx
				if !texels[idx].valid {
					nrm := LbAdd3(LbAdd3(tri.n0, tri.n1), tri.n2)
					if LbLen3(nrm) > 1e-8 {
						nrm = LbNorm3(nrm)
					} else {
						nrm = tri.geoN
					}
					geoN := tri.geoN
					if LbDot3(geoN, nrm) < 0 {
						geoN = LbScale3(geoN, -1)
					}
					texels[idx] = lbTexel{
						valid:  true,
						triID:  tri.Id,
						pos:    tri.Centroid,
						normal: nrm,
						geoN:   geoN,
					}
				}
			}
		}
	}

	return texels, conflicts
}

// dilateLightmapBuffers iteratively expands valid chart texels outward into empty gutter pixels
// using 8-connected neighbor averaging so bilinear and mipmap sampling never bleed dark seams.
// A non-nil fillable limits the texels it fills to those it marks.
func dilateLightmapBuffers(size, passes int, valid, fillable []bool, lightBuf [][3]float64, aoBuf []float64, directBuf [][3]float64) int {
	if passes <= 0 {
		return 0
	}
	n := size * size
	nextValid := make([]bool, n)
	copy(nextValid, valid)
	nextLight := make([][3]float64, n)
	nextAO := make([]float64, n)
	nextDirect := make([][3]float64, n)
	copy(nextLight, lightBuf)
	copy(nextAO, aoBuf)
	copy(nextDirect, directBuf)

	totalDilated := 0
	for range passes {
		filled := 0
		for py := range size {
			rowOff := py * size
			for px := range size {
				idx := rowOff + px
				if valid[idx] || (fillable != nil && !fillable[idx]) {
					continue
				}
				var sumL, sumD [3]float64
				var sumAO float64
				count := 0
				for dy := -1; dy <= 1; dy++ {
					ny := py + dy
					if ny < 0 || ny >= size {
						continue
					}
					nRow := ny * size
					for dx := -1; dx <= 1; dx++ {
						if dx == 0 && dy == 0 {
							continue
						}
						nx := px + dx
						if nx < 0 || nx >= size {
							continue
						}
						nIdx := nRow + nx
						if !valid[nIdx] {
							continue
						}
						sumL = LbAdd3(sumL, lightBuf[nIdx])
						sumD = LbAdd3(sumD, directBuf[nIdx])
						sumAO += aoBuf[nIdx]
						count++
					}
				}
				if count > 0 {
					inv := 1.0 / float64(count)
					nextLight[idx] = LbScale3(sumL, inv)
					nextDirect[idx] = LbScale3(sumD, inv)
					nextAO[idx] = sumAO * inv
					nextValid[idx] = true
					filled++
				}
			}
		}
		if filled == 0 {
			break
		}
		totalDilated += filled
		copy(valid, nextValid)
		copy(lightBuf, nextLight)
		copy(aoBuf, nextAO)
		copy(directBuf, nextDirect)
	}
	return totalDilated
}

// Flat BVH for fast shadow and AO any-hit raycasts.

type lbBVHNode struct {
	bmin, bmax [3]float64
	left       int32 // child index when count == 0, or start index in tris when count > 0
	right      int32 // right child index when count == 0
	count      int32 // > 0 for leaf node
}

type lbBVH struct {
	nodes []lbBVHNode
	tris  []LbTri
}

func BuildLBBVH(src []LbTri) *lbBVH {
	tris := make([]LbTri, len(src))
	copy(tris, src)
	b := &lbBVH{
		nodes: make([]lbBVHNode, 0, max(1, len(tris)*2)),
		tris:  tris,
	}
	if len(tris) > 0 {
		b.BuildNode(0, len(tris))
	}
	return b
}

func (b *lbBVH) BuildNode(start, end int) int32 {
	nodeIdx := int32(len(b.nodes))
	b.nodes = append(b.nodes, lbBVHNode{})

	bmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cmin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cmax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := start; i < end; i++ {
		t := &b.tris[i]
		for a := range 3 {
			if t.Bmin[a] < bmin[a] {
				bmin[a] = t.Bmin[a]
			}
			if t.Bmax[a] > bmax[a] {
				bmax[a] = t.Bmax[a]
			}
			if t.Centroid[a] < cmin[a] {
				cmin[a] = t.Centroid[a]
			}
			if t.Centroid[a] > cmax[a] {
				cmax[a] = t.Centroid[a]
			}
		}
	}

	count := end - start
	if count <= 4 {
		b.nodes[nodeIdx] = lbBVHNode{
			bmin:  bmin,
			bmax:  bmax,
			left:  int32(start),
			count: int32(count),
		}
		return nodeIdx
	}

	// Pick longest centroid extent axis.
	axis := 0
	ext0 := cmax[0] - cmin[0]
	ext1 := cmax[1] - cmin[1]
	ext2 := cmax[2] - cmin[2]
	if ext1 > ext0 {
		axis = 1
		ext0 = ext1
	}
	if ext2 > ext0 {
		axis = 2
		ext0 = ext2
	}

	mid := (start + end) / 2
	if ext0 > 1e-12 {
		split := 0.5 * (cmin[axis] + cmax[axis])
		i, j := start, end-1
		for i <= j {
			if b.tris[i].Centroid[axis] < split {
				i++
			} else {
				b.tris[i], b.tris[j] = b.tris[j], b.tris[i]
				j--
			}
		}
		if i > start && i < end {
			mid = i
		}
	}

	leftIdx := b.BuildNode(start, mid)
	rightIdx := b.BuildNode(mid, end)
	b.nodes[nodeIdx] = lbBVHNode{
		bmin:  bmin,
		bmax:  bmax,
		left:  leftIdx,
		right: rightIdx,
		count: 0,
	}
	return nodeIdx
}

// anyHit reports whether the ray (orig + t*dir, t in (tMin, tMax)) intersects any triangle other than ignoreID.
func (b *lbBVH) AnyHit(orig, dir [3]float64, tMin, tMax float64, ignoreID int32) bool {
	if len(b.nodes) == 0 {
		return false
	}
	var invDir [3]float64
	for a := range 3 {
		if math.Abs(dir[a]) < 1e-18 {
			invDir[a] = math.Inf(1)
		} else {
			invDir[a] = 1.0 / dir[a]
		}
	}

	var stack [64]int32
	sp := 0
	stack[sp] = 0
	sp++

	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if !lbRayAABB(orig, invDir, node.bmin, node.bmax, tMin, tMax) {
			continue
		}
		if node.count > 0 {
			start := int(node.left)
			end := start + int(node.count)
			for i := start; i < end; i++ {
				tri := &b.tris[i]
				if tri.Id == ignoreID {
					continue
				}
				if lbRayTriHit(orig, dir, tri, tMin, tMax) {
					return true
				}
			}
			continue
		}
		if sp+2 <= len(stack) {
			stack[sp] = node.left
			stack[sp+1] = node.right
			sp += 2
		}
	}
	return false
}

// lbRayAABB reports whether the ray orig + t*dir meets the box for some t in [tMin, tMax]. An axis the ray runs parallel to (an infinite invDir) bounds no t when orig lies in its slab, faces included, and misses otherwise: the slab formula there would keep only one side of an origin on a face.
func lbRayAABB(orig, invDir, bmin, bmax [3]float64, tMin, tMax float64) bool {
	for a := range 3 {
		if math.IsInf(invDir[a], 0) {
			if orig[a] < bmin[a] || orig[a] > bmax[a] {
				return false
			}
			continue
		}
		t0 := (bmin[a] - orig[a]) * invDir[a]
		t1 := (bmax[a] - orig[a]) * invDir[a]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > tMin {
			tMin = t0
		}
		if t1 < tMax {
			tMax = t1
		}
		if tMax < tMin {
			return false
		}
	}
	return true
}

// lbRayTriHit performs a two-sided Möller-Trumbore ray-triangle intersection test.
func lbRayTriHit(orig, dir [3]float64, tri *LbTri, tMin, tMax float64) bool {
	_, ok := lbRayTriT(orig, dir, tri, tMin, tMax)
	return ok
}

// Deterministic SplitMix64 per-texel PRNG.

type lbRNG struct {
	state uint64
}

func newLBRNG(seed, texelIdx uint64) lbRNG {
	s := seed*0x9e3779b97f4a7c15 ^ (texelIdx + 0xbf58476d1ce4e5b9)
	s = (s ^ (s >> 30)) * 0xbf58476d1ce4e5b9
	s = (s ^ (s >> 27)) * 0x94d049bb133111eb
	s ^= s >> 31
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return lbRNG{state: s}
}

func (r *lbRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *lbRNG) NextFloat64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

// Vector helpers.

func LbAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func LbSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func LbScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func LbLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func LbDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func LbCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func LbLen3(a [3]float64) float64 {
	return math.Sqrt(LbDot3(a, a))
}

func LbNorm3(a [3]float64) [3]float64 {
	l := LbLen3(a)
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return LbScale3(a, 1.0/l)
}

// lbBasis constructs an orthonormal tangent frame (t, b) perpendicular to unit vector n.
func lbBasis(n [3]float64) ([3]float64, [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.99 {
		up = [3]float64{1, 0, 0}
	}
	t := LbNorm3(LbCross3(up, n))
	b := LbCross3(n, t)
	return t, b
}

func LbClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
