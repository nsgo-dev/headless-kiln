package texst

import (
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	tstcwDefaultSize   = 512
	tstcwMinSize       = 16
	tstcwMaxSize       = 4096
	tstcwDefaultRepeat = 3
	tstcwMinRepeat     = 1
	tstcwMaxRepeat     = 32
	tstcwDefaultStyle  = "mediterranean"
	tstcwDefaultWear   = 0.35
	tstcwMinWear       = 0.0
	tstcwMaxWear       = 1.0
	tstcwDefaultSeed   = int64(42)
)

var tstcwStyles = []string{"mediterranean", "adobe", "peeling"}

// tstcWallPresets maps the -style values of gen tex stucco that draw what kiln gen tex stuccowall drew, before it was merged into stucco, to that command's -style values.
var tstcWallPresets = map[string]string{"lime-stucco": "mediterranean", "sunbaked-adobe": "adobe", "peeling": "peeling"}

// tstcWallNames are the keys of tstcWallPresets in kiln gen tex stuccowall's order of its styles.
var tstcWallNames = []string{"lime-stucco", "sunbaked-adobe", "peeling"}

// tstcOwnOnly are the stucco flags that the presets in tstcWallPresets reject: they write five maps in the -o directory at -size.
var tstcOwnOnly = []string{"mode", "width", "height", "scale", "trowel", "grit", "cracks", "out-normal", "out-roughness", "out-height", "out-ao"}

type tstcwOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tstcwResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tstcwMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	ContrastStdDev   float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	SeamlessEdgeDiff float64
}

type tstcwRGB struct {
	r, g, b float64
}

type tstcwStraw struct {
	cx, cy float64
	cosA   float64
	sinA   float64
	halfL  float64
	halfW  float64
	tone   float64
	depth  float64
}

// tstcwRun draws the -style values in tstcWallPresets with the generator kiln gen tex stuccowall ran before it was merged into stucco: -o is the directory of its maps, its -wear is -weathering, and -weathering and -seed take its defaults when unset.
func tstcwRun(a *clikit.IO, set map[string]bool, outDir, mergedPreset string, size *clikit.Size, repeat int, tint string, wear float64, seed int64, asJSON bool) error {
	if !set["weathering"] {
		wear = tstcwDefaultWear
	}
	if !set["seed"] {
		seed = tstcwDefaultSeed
	}
	styleNorm, err := tstcwParseStyle(tstcWallPresets[mergedPreset])
	if err != nil {
		return clikit.Usagef("-style: %v", err)
	}
	if size.W < tstcwMinSize || size.W > tstcwMaxSize || size.H < tstcwMinSize || size.H > tstcwMaxSize {
		return clikit.Usagef("-size must be between %d and %d, got %s", tstcwMinSize, tstcwMaxSize, size)
	}
	if repeat < tstcwMinRepeat || repeat > tstcwMaxRepeat {
		return clikit.Usagef("-repeat must be between %d and %d, got %d", tstcwMinRepeat, tstcwMaxRepeat, repeat)
	}
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tstcwMinWear || wear > tstcwMaxWear {
		return clikit.Usagef("-weathering must be between %g and %g, got %v", tstcwMinWear, tstcwMaxWear, wear)
	}

	tint = strings.TrimSpace(tint)
	if tint != "" {
		if _, err := tstcwParseHexColor(tint); err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
	}

	opts := tstcwOptions{
		OutDir: outDir,
		Style:  styleNorm,
		Width:  size.W,
		Height: size.H,
		Repeat: repeat,
		Tint:   tint,
		Wear:   wear,
		Seed:   seed,
	}

	maps, err := tstcwSynthesize(opts)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(clikit.MapDir(outDir), 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", clikit.MapDir(outDir), err)
	}

	albedoPath := clikit.MapPath(outDir, "albedo")
	normalPath := clikit.MapPath(outDir, "normal")
	roughPath := clikit.MapPath(outDir, "roughness")
	aoPath := clikit.MapPath(outDir, "ao")
	heightPath := clikit.MapPath(outDir, "height")

	outputs := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.Albedo},
		{normalPath, maps.Normal},
		{roughPath, maps.Roughness},
		{aoPath, maps.AO},
		{heightPath, maps.Height},
	}
	for _, item := range outputs {
		if err := tstcwWritePNG(item.path, item.img); err != nil {
			return err
		}
	}

	doc := tstcwResult{
		Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texstucco"},
		OutDir:           clikit.MapDir(outDir),
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughPath,
		AO:               aoPath,
		Height:           heightPath,
		Style:            opts.Style,
		Resolution:       [2]int{opts.Width, opts.Height},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    maps.MeanLuminance,
		ContrastStdDev:   maps.ContrastStdDev,
		MeanRoughness:    maps.MeanRoughness,
		MeanAO:           maps.MeanAO,
		MeanHeight:       maps.MeanHeight,
		SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
	}
	if opts.Width == opts.Height {
		doc.Size = opts.Width
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
			outDir, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
			maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

func tstcwParseStyle(s string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	for _, candidate := range tstcwStyles {
		if norm == candidate {
			return norm, nil
		}
	}
	return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tstcwStyles, ", "), s)
}

func tstcwParseHexColor(s string) (tstcwRGB, error) {
	hex := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(hex) != 6 {
		return tstcwRGB{}, fmt.Errorf("expected 6-digit hex color #RRGGBB, got %q", s)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return tstcwRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tstcwRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func tstcwSynthesize(opts tstcwOptions) (*tstcwMaps, error) {
	var tintCol tstcwRGB
	hasTint := false
	if opts.Tint != "" {
		c, err := tstcwParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	width, height := opts.Width, opts.Height
	total := width * height
	albedoBuf := make([]tstcwRGB, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	seedU := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x243f6a8885a308d3

	var normalStrength float64
	switch opts.Style {
	case "mediterranean":
		tstcwRenderMediterranean(opts, seedU, hasTint, tintCol, albedoBuf, heightBuf, roughBuf, cavityBuf)
		normalStrength = 4.2
	case "adobe":
		tstcwRenderAdobe(opts, seedU, hasTint, tintCol, albedoBuf, heightBuf, roughBuf, cavityBuf)
		normalStrength = 5.4
	case "peeling":
		tstcwRenderPeeling(opts, seedU, hasTint, tintCol, albedoBuf, heightBuf, roughBuf, cavityBuf)
		normalStrength = 6.2
	default:
		return nil, fmt.Errorf("unsupported style %q", opts.Style)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	normalImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	aoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	heightImg := image.NewNRGBA(image.Rect(0, 0, width, height))

	// Scale normal strength gently with resolution so slope gradients stay physically plausible.
	// Each axis spans one tile, so the slope and the AO ring reach scale with that axis's side.
	scaleFactorX := min(max(normalStrength*(float64(width)/256.0), 1.5), 14.0)
	scaleFactorY := min(max(normalStrength*(float64(height)/256.0), 1.5), 14.0)

	aoRadiusX := min(max(width/48, 2), 10)
	aoRadiusY := min(max(height/48, 2), 10)

	var sumLuma, sumLumaSq, sumRough, sumAO, sumHeight float64

	for y := 0; y < height; y++ {
		ym := (y - 1 + height) % height
		yp := (y + 1) % height
		for x := 0; x < width; x++ {
			xm := (x - 1 + width) % width
			xp := (x + 1) % width
			idx := y*width + x

			// Albedo
			c := albedoBuf[idx]
			r := tstcwClamp01(c.r)
			g := tstcwClamp01(c.g)
			b := tstcwClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tstcwToByte(r),
				G: tstcwToByte(g),
				B: tstcwToByte(b),
				A: 255,
			})
			luma := 0.2126*r + 0.7152*g + 0.0722*b
			sumLuma += luma
			sumLumaSq += luma * luma

			// Height
			hVal := tstcwClamp01(heightBuf[idx])
			hb := tstcwToByte(hVal)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
			sumHeight += hVal

			// Roughness
			roughVal := tstcwClamp01(roughBuf[idx])
			rb := tstcwToByte(roughVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			sumRough += roughVal

			// Tangent-space normal via wrapped 3x3 Sobel filter
			hTL := heightBuf[ym*width+xm]
			hT := heightBuf[ym*width+x]
			hTR := heightBuf[ym*width+xp]
			hL := heightBuf[y*width+xm]
			hR := heightBuf[y*width+xp]
			hBL := heightBuf[yp*width+xm]
			hB := heightBuf[yp*width+x]
			hBR := heightBuf[yp*width+xp]

			dx := (hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)
			dy := (hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)

			nx := -dx * scaleFactorX * 0.25
			ny := -dy * scaleFactorY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tstcwToByte(nx*0.5 + 0.5),
				G: tstcwToByte(ny*0.5 + 0.5),
				B: tstcwToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-ring wrapped horizon AO + explicit surface cavity occlusion
			occ := 0.0
			rings := [2][2]int{{1, 1}, {aoRadiusX, aoRadiusY}}
			weights := [2]float64{0.45, 0.55}
			for ri, rad := range rings {
				var ringHigher float64
				for k := 0; k < 8; k++ {
					ox, _ := tstcwAOOffset(k, rad[0])
					_, oy := tstcwAOOffset(k, rad[1])
					sx := (x + ox + width*4) % width
					sy := (y + oy + height*4) % height
					diff := heightBuf[sy*width+sx] - hVal
					if diff > 0 {
						ringHigher += diff
					}
				}
				occ += weights[ri] * (ringHigher / 8.0) * 3.8
			}
			aoVal := tstcwClamp01(1.0 - occ - cavityBuf[idx]*0.58)
			ab := tstcwToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
			sumAO += aoVal
		}
	}

	invTotal := 1.0 / float64(total)
	meanLuma := sumLuma * invTotal
	variance := sumLumaSq*invTotal - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	return &tstcwMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    meanLuma,
		ContrastStdDev:   math.Sqrt(variance),
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: tstcwSeamlessEdgeDiff(albedoImg),
	}, nil
}

// tstcwRenderMediterranean synthesizes warm cream-white hand-troweled lime plaster
// with sweeping curved trowel-arc ridges, fine sand-aggregate micro-pitting, and chalky matte roughness.
func tstcwRenderMediterranean(
	opts tstcwOptions,
	seed uint64,
	hasTint bool,
	tintCol tstcwRGB,
	albedoBuf []tstcwRGB,
	heightBuf []float64,
	roughBuf []float64,
	cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	wear := opts.Wear

	baseCoat := tstcwRGB{0.91, 0.875, 0.81}
	warmShadow := tstcwRGB{0.79, 0.74, 0.66}
	chalkHigh := tstcwRGB{0.955, 0.935, 0.885}
	pitDark := tstcwRGB{0.64, 0.59, 0.52}
	dustTint := tstcwRGB{0.77, 0.70, 0.59}

	if hasTint {
		baseCoat = tstcwApplyTint(baseCoat, tintCol, 0.72)
		warmShadow = tstcwApplyTint(warmShadow, tstcwScaleRGB(tintCol, 0.82), 0.65)
		chalkHigh = tstcwApplyTint(chalkHigh, tstcwLerpRGB(tintCol, tstcwRGB{1, 1, 1}, 0.35), 0.55)
		pitDark = tstcwApplyTint(pitDark, tstcwScaleRGB(tintCol, 0.65), 0.50)
	}

	trowelCells := rep * 2
	if trowelCells < 2 {
		trowelCells = 2
	}
	sandPeriod := rep * 28
	if sandPeriod > 256 {
		sandPeriod = 256
	}
	pitPeriod := rep * 18
	if pitPeriod > 192 {
		pitPeriod = 192
	}

	for y := 0; y < height; y++ {
		v := float64(y) / float64(height)
		for x := 0; x < width; x++ {
			u := float64(x) / float64(width)
			idx := y*width + x

			// Subtle domain warp so trowel sweeps feel organic and hand-applied.
			warpU := (tstcwPeriodicFBM(u, v, rep*2, 3, seed^0x11) - 0.5) * 0.045
			warpV := (tstcwPeriodicFBM(u, v, rep*2, 3, seed^0x22) - 0.5) * 0.045
			wu := tstcwWrap01(u + warpU)
			wv := tstcwWrap01(v + warpV)

			// Broad plaster coat undulation.
			undulation := tstcwPeriodicFBM(u, v, rep, 4, seed^0x33)

			// Sweeping curved trowel-arc ridges across a periodic cell lattice.
			arcRidge, arcFlat, arcCrevice := tstcwEvalTrowelArcs(wu, wv, trowelCells, seed^0x44)

			// Fine sand-aggregate micro-grain.
			sandGrain := tstcwPeriodicFBM(u, v, sandPeriod, 2, seed^0x55)

			// Micro-pitting from lime bubbles and coarse aggregate pop-outs.
			pitNoise := tstcwPeriodicNoise(u, v, pitPeriod, seed^0x66)*0.65 +
				tstcwPeriodicNoise(u, v, pitPeriod*2, seed^0x77)*0.35
			pitThreshold := 0.21 + wear*0.09
			pitMask := tstcwSmoothstep(pitThreshold, pitThreshold-0.11, pitNoise)

			// Chalky mineral mottling and subtle weathering stain.
			mottle := tstcwPeriodicFBM(u, v, rep*3, 4, seed^0x88)
			weatherStain := tstcwSmoothstep(0.45, 0.85, tstcwPeriodicFBM(u, v, rep*2, 3, seed^0x99)) * wear

			h := 0.44 +
				(undulation-0.5)*0.22 +
				arcFlat*0.14 +
				arcRidge*0.24 -
				arcCrevice*0.12 +
				(sandGrain-0.5)*0.075 -
				pitMask*(0.20+0.12*wear)
			h = tstcwClamp01(h)

			col := tstcwLerpRGB(warmShadow, baseCoat, tstcwClamp01(0.35+0.65*undulation))
			col = tstcwLerpRGB(col, chalkHigh, tstcwClamp01(arcRidge*0.55+mottle*0.28))
			col = tstcwLerpRGB(col, warmShadow, tstcwClamp01(arcCrevice*0.55))
			col = tstcwLerpRGB(col, dustTint, tstcwClamp01(weatherStain*0.42))
			col = tstcwLerpRGB(col, pitDark, tstcwClamp01(pitMask*(0.65+0.25*wear)))

			// Subtle warm grain sparkle.
			grainDelta := (sandGrain - 0.5) * 0.045
			col = tstcwRGB{col.r + grainDelta, col.g + grainDelta*0.95, col.b + grainDelta*0.85}

			rough := 0.80 +
				(1.0-arcFlat)*0.06 +
				arcRidge*0.04 +
				(sandGrain-0.5)*0.08 +
				pitMask*0.12 +
				weatherStain*0.07 +
				wear*0.04
			rough = tstcwClamp(rough, 0.70, 0.98)

			cavity := tstcwClamp01(arcCrevice*0.45 + pitMask*0.85 + weatherStain*0.15)

			albedoBuf[idx] = col
			heightBuf[idx] = h
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tstcwRenderAdobe synthesizes warm terracotta-ochre sun-baked mud-plaster wall
// with organic hand-smoothed undulations, embedded dry straw flecks, and fine hairline drying cracks.
func tstcwRenderAdobe(
	opts tstcwOptions,
	seed uint64,
	hasTint bool,
	tintCol tstcwRGB,
	albedoBuf []tstcwRGB,
	heightBuf []float64,
	roughBuf []float64,
	cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	wear := opts.Wear

	mudBase := tstcwRGB{0.72, 0.49, 0.34}
	mudWarmHigh := tstcwRGB{0.81, 0.59, 0.42}
	mudDeep := tstcwRGB{0.52, 0.33, 0.22}
	crackDark := tstcwRGB{0.23, 0.14, 0.09}
	strawLight := tstcwRGB{0.82, 0.71, 0.46}
	strawDark := tstcwRGB{0.64, 0.52, 0.31}

	if hasTint {
		mudBase = tstcwApplyTint(mudBase, tintCol, 0.70)
		mudWarmHigh = tstcwApplyTint(mudWarmHigh, tstcwLerpRGB(tintCol, tstcwRGB{1, 0.96, 0.90}, 0.22), 0.62)
		mudDeep = tstcwApplyTint(mudDeep, tstcwScaleRGB(tintCol, 0.68), 0.62)
	}

	// Precompute periodic embedded dry straw flecks.
	strawCount := rep * rep * 16
	if strawCount < 24 {
		strawCount = 24
	}
	if strawCount > 360 {
		strawCount = 360
	}
	straws := tstcwBuildStraws(strawCount, rep, seed^0xa1)

	crackCells := rep * 4
	if crackCells < 4 {
		crackCells = 4
	}
	if crackCells > 48 {
		crackCells = 48
	}
	gritPeriod := rep * 24
	if gritPeriod > 224 {
		gritPeriod = 224
	}

	for y := 0; y < height; y++ {
		v := float64(y) / float64(height)
		for x := 0; x < width; x++ {
			u := float64(x) / float64(width)
			idx := y*width + x

			// Organic hand-smoothed mud undulations via domain-warped FBM.
			warpU := (tstcwPeriodicFBM(u, v, rep, 3, seed^0xb1) - 0.5) * 0.08
			warpV := (tstcwPeriodicFBM(u, v, rep, 3, seed^0xb2) - 0.5) * 0.08
			wu := tstcwWrap01(u + warpU)
			wv := tstcwWrap01(v + warpV)

			macroUndul := tstcwPeriodicFBM(wu, wv, rep, 4, seed^0xb3)
			palmPress := tstcwPeriodicFBM(wu, wv, rep*2, 3, seed^0xb4)
			earthGrit := tstcwPeriodicFBM(u, v, gritPeriod, 2, seed^0xb5)

			// Fine hairline drying cracks via domain-warped periodic Voronoi edges.
			cWarpU := (tstcwPeriodicFBM(u, v, rep*3, 3, seed^0xc1) - 0.5) * 0.04
			cWarpV := (tstcwPeriodicFBM(u, v, rep*3, 3, seed^0xc2) - 0.5) * 0.04
			edgeDist := tstcwPeriodicVoronoiEdge(tstcwWrap01(u+cWarpU), tstcwWrap01(v+cWarpV), crackCells, seed^0xc3)

			// Regional mask so hairline cracks cluster naturally rather than forming a uniform net.
			crackRegion := tstcwPeriodicFBM(u, v, rep*2, 3, seed^0xc4)
			crackGate := tstcwSmoothstep(0.58-wear*0.30, 0.78-wear*0.22, crackRegion)
			crackWidth := 0.028 + wear*0.045
			crackMask := tstcwSmoothstep(crackWidth, 0.004, edgeDist) * (0.28 + 0.72*crackGate)

			// Sun-baked dusty erosion patches.
			dustPatch := tstcwSmoothstep(0.52, 0.85, tstcwPeriodicFBM(u, v, rep*3, 3, seed^0xd1)) * (0.25 + 0.75*wear)

			// Embedded dry straw flecks (toroidal distance check).
			strawMask, strawTone, strawRelief := tstcwEvalStraws(u, v, straws)

			h := 0.46 +
				(macroUndul-0.5)*0.34 +
				(palmPress-0.5)*0.14 +
				(earthGrit-0.5)*0.085 +
				strawRelief*0.07 -
				crackMask*(0.30+0.12*wear)
			h = tstcwClamp01(h)

			col := tstcwLerpRGB(mudDeep, mudBase, tstcwClamp01(0.25+0.75*macroUndul))
			col = tstcwLerpRGB(col, mudWarmHigh, tstcwClamp01(palmPress*0.45+dustPatch*0.38))

			// Earthy mineral speckle.
			speck := (earthGrit - 0.5) * 0.08
			col = tstcwRGB{col.r + speck, col.g + speck*0.82, col.b + speck*0.68}

			// Blend embedded straw flecks.
			if strawMask > 0 {
				sCol := tstcwLerpRGB(strawDark, strawLight, strawTone)
				col = tstcwLerpRGB(col, sCol, strawMask*0.88)
			}

			// Darken hairline drying cracks.
			col = tstcwLerpRGB(col, crackDark, tstcwClamp01(crackMask*0.92))

			rough := 0.84 +
				(1.0-macroUndul)*0.06 +
				(earthGrit-0.5)*0.07 +
				dustPatch*0.06 +
				crackMask*0.10 +
				wear*0.04 -
				strawMask*0.06
			rough = tstcwClamp(rough, 0.72, 0.98)

			cavity := tstcwClamp01(crackMask*0.95 + (1.0-macroUndul)*0.18 + dustPatch*0.12)

			albedoBuf[idx] = col
			heightBuf[idx] = h
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tstcwRenderPeeling synthesizes an aged pastel ochre/terracotta colonial facade
// with flaked-off limewash patches exposing rougher grey under-plaster, subtle damp
// rain streaks, and stepped paint-flake edges.
func tstcwRenderPeeling(
	opts tstcwOptions,
	seed uint64,
	hasTint bool,
	tintCol tstcwRGB,
	albedoBuf []tstcwRGB,
	heightBuf []float64,
	roughBuf []float64,
	cavityBuf []float64,
) {
	width, height := opts.Width, opts.Height
	rep := opts.Repeat
	wear := opts.Wear

	paintBase := tstcwRGB{0.81, 0.58, 0.39}
	paintFaded := tstcwRGB{0.88, 0.71, 0.53}
	paintEdge := tstcwRGB{0.91, 0.80, 0.67}
	underGrey := tstcwRGB{0.51, 0.50, 0.47}
	underDark := tstcwRGB{0.37, 0.36, 0.34}
	dampDark := tstcwRGB{0.34, 0.31, 0.27}

	if hasTint {
		paintBase = tstcwApplyTint(paintBase, tintCol, 0.76)
		paintFaded = tstcwApplyTint(paintFaded, tstcwLerpRGB(tintCol, tstcwRGB{0.96, 0.94, 0.90}, 0.28), 0.68)
		paintEdge = tstcwApplyTint(paintEdge, tstcwLerpRGB(tintCol, tstcwRGB{1.0, 0.98, 0.94}, 0.42), 0.55)
	}

	coarsePeriod := rep * 16
	if coarsePeriod > 192 {
		coarsePeriod = 192
	}
	finePeriod := rep * 28
	if finePeriod > 256 {
		finePeriod = 256
	}
	streakU := rep * 9
	if streakU > 96 {
		streakU = 96
	}
	streakV := rep
	if streakV < 1 {
		streakV = 1
	}

	// Threshold controlling how much limewash has flaked away.
	// Even at wear=0 a small amount of age remains; higher wear opens larger patches.
	peelThreshold := 0.26 + wear*0.44

	for y := 0; y < height; y++ {
		v := float64(y) / float64(height)
		for x := 0; x < width; x++ {
			u := float64(x) / float64(width)
			idx := y*width + x

			// Warped multi-scale peel field for ragged, organic flake silhouettes.
			pWarpU := (tstcwPeriodicFBM(u, v, rep*3, 3, seed^0xe1) - 0.5) * 0.07
			pWarpV := (tstcwPeriodicFBM(u, v, rep*3, 3, seed^0xe2) - 0.5) * 0.07
			pu := tstcwWrap01(u + pWarpU)
			pv := tstcwWrap01(v + pWarpV)

			peelField := tstcwPeriodicFBM(pu, pv, rep*2, 5, seed^0xe3)*0.72 +
				tstcwPeriodicNoise(pu, pv, rep*8, seed^0xe4)*0.28

			// Sharp stepped boundary between exposed under-plaster (0) and intact limewash (1).
			coatMask := tstcwSmoothstep(peelThreshold-0.022, peelThreshold+0.022, peelField)

			// Curled/lifted paint lip right along the intact side of the flake edge.
			lipBand := tstcwSmoothstep(peelThreshold, peelThreshold+0.04, peelField) *
				(1.0 - tstcwSmoothstep(peelThreshold+0.04, peelThreshold+0.095, peelField))

			// Shadowed undercut crevice just on the exposed side of the stepped edge.
			edgeShadow := (1.0 - coatMask) * tstcwSmoothstep(peelThreshold-0.065, peelThreshold-0.005, peelField)

			// Intact limewash texture: subtle trowel variation and sun-faded mottling.
			paintMottle := tstcwPeriodicFBM(u, v, rep*2, 4, seed^0xf1)
			paintMicro := tstcwPeriodicFBM(u, v, finePeriod, 2, seed^0xf2)

			// Exposed grey under-plaster: coarser mortar bumps and sandy aggregate.
			underCoarse := tstcwPeriodicFBM(u, v, coarsePeriod, 4, seed^0xf3)
			underGrit := tstcwPeriodicFBM(u, v, finePeriod, 2, seed^0xf4)
			underPit := tstcwSmoothstep(0.28, 0.14, tstcwPeriodicNoise(u, v, coarsePeriod, seed^0xf5))

			// Subtle vertical damp rain streaks (anisotropic periodic FBM).
			streakBase := tstcwPeriodicFBMAniso(u, v, streakU, streakV, 3, seed^0xf6)
			streakBreak := tstcwPeriodicFBM(u, v, rep*2, 3, seed^0xf7)
			dampStreak := tstcwSmoothstep(0.56, 0.84, streakBase) * tstcwSmoothstep(0.35, 0.78, streakBreak) * (0.28 + 0.72*wear)

			// Stepped height: exposed under-plaster sits lower, intact limewash forms a raised step.
			underHeight := 0.28 + (underCoarse-0.5)*0.16 + (underGrit-0.5)*0.09 - underPit*0.10
			paintHeight := 0.62 + (paintMottle-0.5)*0.12 + (paintMicro-0.5)*0.04 + lipBand*0.13
			h := tstcwLerp(underHeight, paintHeight, coatMask)
			h = tstcwClamp01(h)

			// Color synthesis.
			paintCol := tstcwLerpRGB(paintBase, paintFaded, tstcwClamp01(paintMottle*0.75))
			paintCol = tstcwLerpRGB(paintCol, paintEdge, tstcwClamp01(lipBand*0.55))
			pGrain := (paintMicro - 0.5) * 0.04
			paintCol = tstcwRGB{paintCol.r + pGrain, paintCol.g + pGrain*0.95, paintCol.b + pGrain*0.9}

			underCol := tstcwLerpRGB(underDark, underGrey, tstcwClamp01(0.25+0.75*underCoarse))
			uGrain := (underGrit - 0.5) * 0.09
			underCol = tstcwRGB{underCol.r + uGrain, underCol.g + uGrain, underCol.b + uGrain}
			underCol = tstcwLerpRGB(underCol, underDark, underPit*0.55)

			col := tstcwLerpRGB(underCol, paintCol, coatMask)
			col = tstcwLerpRGB(col, dampDark, tstcwClamp01(dampStreak*0.48))
			col = tstcwLerpRGB(col, underDark, tstcwClamp01(edgeShadow*0.45))

			// Roughness: intact limewash is moderately matte; exposed mortar is rougher; damp streaks slightly darker/less rough.
			paintRough := 0.78 + (paintMicro-0.5)*0.06 + (1.0-paintMottle)*0.05 + lipBand*0.04
			underRough := 0.90 + (underGrit-0.5)*0.07 + underPit*0.06
			rough := tstcwLerp(underRough, paintRough, coatMask) - dampStreak*0.10 + wear*0.03
			rough = tstcwClamp(rough, 0.66, 0.98)

			cavity := tstcwClamp01(edgeShadow*0.90 + underPit*(1.0-coatMask)*0.65 + (1.0-coatMask)*0.18 + dampStreak*0.15)

			albedoBuf[idx] = col
			heightBuf[idx] = h
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tstcwEvalTrowelArcs evaluates sweeping curved hand-trowel arcs on a periodic lattice.
// Returns (ridge, flat, crevice) all in [0, 1].
func tstcwEvalTrowelArcs(u, v float64, cells int, seed uint64) (ridge, flat, crevice float64) {
	cf := float64(cells)
	gx := u * cf
	gy := v * cf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	bestRidge := 0.0
	bestFlat := 0.0
	bestCrevice := 0.0

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cxCell := tstcwWrapInt(ix+dx, cells)
			cyCell := tstcwWrapInt(iy+dy, cells)

			h0 := tstcwHash2(uint64(cxCell), uint64(cyCell), seed^0x101)
			h1 := tstcwHash2(uint64(cxCell), uint64(cyCell), seed^0x202)
			h2 := tstcwHash2(uint64(cxCell), uint64(cyCell), seed^0x303)
			h3 := tstcwHash2(uint64(cxCell), uint64(cyCell), seed^0x404)

			px := float64(ix+dx) + 0.15 + 0.70*h0
			py := float64(iy+dy) + 0.15 + 0.70*h1

			rx := gx - px
			ry := gy - py
			dist := math.Sqrt(rx*rx + ry*ry)
			if dist > 1.35 {
				continue
			}

			angle := math.Atan2(ry, rx)
			sweepAngle := h2 * 2.0 * math.Pi
			angDiff := tstcwWrapAngle(angle - sweepAngle)

			// Crescent arc spans roughly +/- 65 degrees around sweepAngle.
			angMask := tstcwSmoothstep(1.25, 0.35, math.Abs(angDiff))
			if angMask <= 0 {
				continue
			}

			arcRadius := 0.48 + 0.34*h3
			deltaR := dist - arcRadius

			// Raised plaster ridge at the outer edge of the trowel sweep.
			rProfile := math.Exp(-(deltaR * deltaR) / (2.0 * 0.085 * 0.085))
			rVal := rProfile * angMask

			// Smooth compressed plaster flat inside the sweep arc.
			fProfile := tstcwSmoothstep(arcRadius+0.02, arcRadius-0.14, dist) * tstcwSmoothstep(0.08, 0.25, dist)
			fVal := fProfile * angMask

			// Slight recessed shadow crease just outside the ridge lip.
			cDelta := deltaR - 0.11
			cProfile := math.Exp(-(cDelta * cDelta) / (2.0 * 0.055 * 0.055))
			cVal := cProfile * angMask

			if rVal > bestRidge {
				bestRidge = rVal
			}
			if fVal > bestFlat {
				bestFlat = fVal
			}
			if cVal > bestCrevice {
				bestCrevice = cVal
			}
		}
	}

	return tstcwClamp01(bestRidge), tstcwClamp01(bestFlat), tstcwClamp01(bestCrevice)
}

func tstcwBuildStraws(count, rep int, seed uint64) []tstcwStraw {
	straws := make([]tstcwStraw, count)
	scale := 1.0 / float64(rep)
	for i := 0; i < count; i++ {
		ui := uint64(i) + 1
		cx := tstcwHash1(ui*7+1, seed)
		cy := tstcwHash1(ui*7+2, seed)
		ang := tstcwHash1(ui*7+3, seed) * math.Pi
		halfL := (0.014 + 0.024*tstcwHash1(ui*7+4, seed)) * (0.65 + 0.55*scale)
		halfW := (0.0022 + 0.0024*tstcwHash1(ui*7+5, seed)) * (0.75 + 0.35*scale)
		tone := tstcwHash1(ui*7+6, seed)
		depth := (tstcwHash1(ui*7+7, seed) - 0.35) // slightly raised or recessed

		straws[i] = tstcwStraw{
			cx:    cx,
			cy:    cy,
			cosA:  math.Cos(ang),
			sinA:  math.Sin(ang),
			halfL: halfL,
			halfW: halfW,
			tone:  tone,
			depth: depth,
		}
	}
	return straws
}

func tstcwEvalStraws(u, v float64, straws []tstcwStraw) (mask, tone, relief float64) {
	for i := range straws {
		s := &straws[i]
		dx := tstcwWrappedDelta(u, s.cx)
		dy := tstcwWrappedDelta(v, s.cy)
		// Quick bounding reject.
		lim := s.halfL + s.halfW + 0.004
		if math.Abs(dx) > lim || math.Abs(dy) > lim {
			continue
		}
		lx := dx*s.cosA + dy*s.sinA
		ly := -dx*s.sinA + dy*s.cosA

		// Capsule/box SDF for a crisp embedded straw fleck.
		qx := math.Abs(lx) - s.halfL
		qy := math.Abs(ly) - s.halfW
		if qx < 0 {
			qx = 0
		}
		if qy < 0 {
			qy = 0
		}
		dist := math.Sqrt(qx*qx + qy*qy)
		m := tstcwSmoothstep(0.0028, 0.0, dist)
		if m > mask {
			mask = m
			tone = s.tone
			relief = s.depth * m
		}
	}
	return mask, tone, relief
}

// tstcwPeriodicVoronoiEdge returns the distance (d2 - d1) to the nearest Voronoi cell boundary
// on a periodic [0, 1)^2 torus with cells x cells lattice.
func tstcwPeriodicVoronoiEdge(u, v float64, cells int, seed uint64) float64 {
	cf := float64(cells)
	gx := u * cf
	gy := v * cf
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	d1 := 1e9
	d2 := 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tstcwWrapInt(ix+dx, cells)
			cy := tstcwWrapInt(iy+dy, cells)
			jx := tstcwHash2(uint64(cx), uint64(cy), seed^0x5a5a)
			jy := tstcwHash2(uint64(cx), uint64(cy), seed^0xa5a5)
			px := float64(ix+dx) + 0.1 + 0.8*jx
			py := float64(iy+dy) + 0.1 + 0.8*jy
			rx := gx - px
			ry := gy - py
			d := math.Sqrt(rx*rx + ry*ry)
			if d < d1 {
				d2 = d1
				d1 = d
			} else if d < d2 {
				d2 = d
			}
		}
	}
	return d2 - d1
}

func tstcwPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * tstcwPeriodicNoise(u, v, period, seed+uint64(o)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tstcwPeriodicFBMAniso(u, v float64, periodU, periodV, octaves int, seed uint64) float64 {
	if periodU < 1 {
		periodU = 1
	}
	if periodV < 1 {
		periodV = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	pu, pv := periodU, periodV
	for o := 0; o < octaves; o++ {
		sum += amp * tstcwPeriodicNoiseAniso(u, v, pu, pv, seed+uint64(o)*0x85ebca6b)
		norm += amp
		amp *= 0.5
		pu *= 2
		pv *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tstcwPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	return tstcwPeriodicNoiseAniso(u, v, period, period, seed)
}

func tstcwPeriodicNoiseAniso(u, v float64, periodU, periodV int, seed uint64) float64 {
	if periodU < 1 {
		periodU = 1
	}
	if periodV < 1 {
		periodV = 1
	}
	x := u * float64(periodU)
	y := v * float64(periodV)
	x0 := tstcwWrapInt(int(math.Floor(x)), periodU)
	y0 := tstcwWrapInt(int(math.Floor(y)), periodV)
	x1 := (x0 + 1) % periodU
	y1 := (y0 + 1) % periodV

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tstcwHash2(uint64(x0), uint64(y0), seed)
	n10 := tstcwHash2(uint64(x1), uint64(y0), seed)
	n01 := tstcwHash2(uint64(x0), uint64(y1), seed)
	n11 := tstcwHash2(uint64(x1), uint64(y1), seed)

	nx0 := tstcwLerp(n00, n10, sx)
	nx1 := tstcwLerp(n01, n11, sx)
	return tstcwLerp(nx0, nx1, sy)
}

func tstcwAOOffset(k, rad int) (int, int) {
	switch k {
	case 0:
		return rad, 0
	case 1:
		return -rad, 0
	case 2:
		return 0, rad
	case 3:
		return 0, -rad
	case 4:
		return rad, rad
	case 5:
		return -rad, rad
	case 6:
		return rad, -rad
	default:
		return -rad, -rad
	}
}

func tstcwApplyTint(base, tint tstcwRGB, strength float64) tstcwRGB {
	// Blend luminance-preserving tint so the plaster retains natural contrast.
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	target := tint
	if tintLuma > 1e-4 {
		scale := tstcwClamp(baseLuma/tintLuma, 0.55, 1.35)
		target = tstcwRGB{
			r: tstcwClamp01(tint.r * scale),
			g: tstcwClamp01(tint.g * scale),
			b: tstcwClamp01(tint.b * scale),
		}
	}
	return tstcwLerpRGB(base, target, strength)
}

func tstcwScaleRGB(c tstcwRGB, factor float64) tstcwRGB {
	return tstcwRGB{
		r: tstcwClamp01(c.r * factor),
		g: tstcwClamp01(c.g * factor),
		b: tstcwClamp01(c.b * factor),
	}
}

func tstcwHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tstcwHash2(x, y, seed uint64) float64 {
	return tstcwHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tstcwSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += tstcwRGBDiff(img.NRGBAAt(0, y), img.NRGBAAt(w-1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += tstcwRGBDiff(img.NRGBAAt(x, 0), img.NRGBAAt(x, h-1))
		count++
	}
	return sum / float64(count)
}

func tstcwRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tstcwWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode png %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tstcwWrapInt(v, period int) int {
	r := v % period
	if r < 0 {
		r += period
	}
	return r
}

func tstcwWrap01(v float64) float64 {
	r := v - math.Floor(v)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tstcwWrappedDelta(a, b float64) float64 {
	d := a - b
	if d > 0.5 {
		d -= 1.0
	} else if d < -0.5 {
		d += 1.0
	}
	return d
}

func tstcwWrapAngle(a float64) float64 {
	for a > math.Pi {
		a -= 2.0 * math.Pi
	}
	for a < -math.Pi {
		a += 2.0 * math.Pi
	}
	return a
}

func tstcwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tstcwLerpRGB(a, b tstcwRGB, t float64) tstcwRGB {
	return tstcwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tstcwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tstcwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tstcwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tstcwClamp01(v float64) float64 {
	return tstcwClamp(v, 0.0, 1.0)
}

func tstcwToByte(v float64) uint8 {
	return uint8(math.Round(tstcwClamp01(v) * 255.0))
}
