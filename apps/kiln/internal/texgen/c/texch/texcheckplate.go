package texch

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var TexcheckplateCommand = &clikit.Command{
	Name:    "texcheckplate",
	Summary: "Synthesize seamless procedural industrial diamond tread, five-bar checker-plate, and studded catwalk steel floor PBR textures",
	Define:  tchkpDefine,
}

const (
	tchkpDefaultStyle  = "diamond"
	tchkpDefaultSize   = 512
	tchkpMinSize       = 16
	tchkpMaxSize       = 4096
	tchkpDefaultRepeat = 8
	tchkpMinRepeat     = 1
	tchkpMaxRepeat     = 64
	tchkpDefaultWear   = 0.30
	tchkpMinWear       = 0.0
	tchkpMaxWear       = 1.0
	tchkpDefaultSeed   = int64(42)
)

var tchkpStyles = []string{"diamond", "fivebar", "studded"}

var tchkpNamedTints = map[string]tchkpRGB{
	"steel":         {0.44, 0.47, 0.51},
	"aluminum":      {0.68, 0.71, 0.74},
	"gunmetal":      {0.26, 0.28, 0.32},
	"galvanized":    {0.56, 0.59, 0.61},
	"safety-yellow": {0.74, 0.58, 0.14},
	"oxide":         {0.45, 0.24, 0.17},
}

type tchkpRGB struct {
	r, g, b float64
}

type tchkpOptions struct {
	Style   string
	Size    int
	Repeat  int
	Tint    string
	TintRGB tchkpRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tchkpPaths struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tchkpReport struct {
	Out              string     `json:"out"`
	Style            string     `json:"style"`
	Size             int        `json:"size"`
	Repeat           int        `json:"repeat"`
	Tint             string     `json:"tint,omitempty"`
	Wear             float64    `json:"wear"`
	Seed             int64      `json:"seed"`
	Maps             tchkpPaths `json:"maps"`
	TreadCoverage    float64    `json:"treadCoverage"`
	MeanLuminance    float64    `json:"meanLuminance"`
	MeanRoughness    float64    `json:"meanRoughness"`
	MeanAO           float64    `json:"meanAO"`
	SeamlessEdgeDiff float64    `json:"seamlessEdgeDiff"`
}

type tchkpResult struct {
	clikit.Result
	tchkpReport
}

type tchkpMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	report    tchkpReport
}

type tchkpSample struct {
	height    float64
	lugMask   float64
	crestMask float64
	rootAO    float64
	drainMask float64
	brushDirX float64
	brushDirY float64
}

func tchkpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		size   int
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output `directory` or file prefix for albedo, normal, roughness, AO, and height PNGs (required)")
	fs.StringVar(&style, "style", tchkpDefaultStyle, "industrial tread plate `style` ("+strings.Join(tchkpStyles, ", ")+")")
	fs.IntVar(&size, "size", tchkpDefaultSize, fmt.Sprintf("square texture resolution in `pixels` (%d..%d)", tchkpMinSize, tchkpMaxSize))
	fs.IntVar(&repeat, "repeat", tchkpDefaultRepeat, fmt.Sprintf("pattern cell `repeats` per tile along U and V (%d..%d)", tchkpMinRepeat, tchkpMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional metal or coating `tint` (#RRGGBB or steel, aluminum, gunmetal, galvanized, safety-yellow, oxide)")
	fs.Float64Var(&wear, "wear", tchkpDefaultWear, fmt.Sprintf("foot-traffic scuffing, corner grime, and rust `intensity` (%g..%g)", tchkpMinWear, tchkpMaxWear))
	fs.Int64Var(&seed, "seed", tchkpDefaultSeed, "deterministic integer `seed` for surface wear, scratches, and grime variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex checkplate takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex checkplate requires -o <dir-or-prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tchkpIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tchkpStyles, ", "), style)
		}
		if size < tchkpMinSize || size > tchkpMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tchkpMinSize, tchkpMaxSize, size)
		}
		if repeat < tchkpMinRepeat || repeat > tchkpMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tchkpMinRepeat, tchkpMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tchkpMinWear || wear > tchkpMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tchkpMinWear, tchkpMaxWear, wear)
		}

		tintRGB, normTint, hasTint, err := tchkpParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tchkpOptions{
			Style:   style,
			Size:    size,
			Repeat:  repeat,
			Tint:    normTint,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tchkpSynthesize(opts)
		paths := tchkpResolvePaths(out)
		if err := tchkpWriteAll(paths, &maps); err != nil {
			return err
		}

		maps.report.Out = out
		maps.report.Maps = paths

		doc := tchkpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcheckplate"},
			tchkpReport: maps.report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.Albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.report.MeanLuminance, maps.report.MeanRoughness, maps.report.MeanAO, maps.report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tchkpIsValidStyle(s string) bool {
	for _, v := range tchkpStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tchkpParseTint(raw string) (tchkpRGB, string, bool, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return tchkpRGB{}, "", false, nil
	}
	if c, ok := tchkpNamedTints[trimmed]; ok {
		return c, trimmed, true, nil
	}
	hexStr := strings.TrimPrefix(trimmed, "#")
	if len(hexStr) != 6 {
		return tchkpRGB{}, "", false, fmt.Errorf("expected #RRGGBB or named tint (steel, aluminum, gunmetal, galvanized, safety-yellow, oxide), got %q", raw)
	}
	val, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return tchkpRGB{}, "", false, fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return tchkpRGB{r, g, b}, "#" + hexStr, true, nil
}

func tchkpResolvePaths(out string) tchkpPaths {
	isDir := strings.HasSuffix(out, string(os.PathSeparator)) || strings.HasSuffix(out, "/")
	if !isDir {
		if info, err := os.Stat(out); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tchkpPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	stem := out
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tchkpPaths{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func tchkpWriteAll(paths tchkpPaths, maps *tchkpMaps) error {
	items := []struct {
		path string
		img  image.Image
	}{
		{paths.Albedo, maps.albedo},
		{paths.Normal, maps.normal},
		{paths.Roughness, maps.roughness},
		{paths.AO, maps.ao},
		{paths.Height, maps.height},
	}
	for _, it := range items {
		if err := tchkpWritePNG(it.path, it.img); err != nil {
			return err
		}
	}
	return nil
}

func tchkpWritePNG(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tchkpSynthesize(opts tchkpOptions) tchkpMaps {
	n := opts.Size
	total := n * n

	heights := make([]float64, total)
	albedoBuf := make([]tchkpRGB, total)
	roughBuf := make([]float64, total)
	aoBuf := make([]float64, total)
	microNX := make([]float64, total)
	microNY := make([]float64, total)

	seedU := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95

	// Style-specific base palettes and material parameters.
	var (
		basePlateCol tchkpRGB
		lugSideCol   tchkpRGB
		lugTopCol    tchkpRGB
		oilGrimeCol  tchkpRGB
		rustCol      tchkpRGB
		baseRough    float64
		lugTopRough  float64
		normalGain   float64
	)

	switch opts.Style {
	case "fivebar":
		// Brushed aluminum 5-bar checker-plate decking.
		basePlateCol = tchkpRGB{0.56, 0.59, 0.63}
		lugSideCol = tchkpRGB{0.64, 0.67, 0.71}
		lugTopCol = tchkpRGB{0.82, 0.85, 0.88}
		oilGrimeCol = tchkpRGB{0.16, 0.17, 0.18}
		rustCol = tchkpRGB{0.44, 0.42, 0.36} // oxidized aluminum tarnish
		baseRough = 0.42
		lugTopRough = 0.18
		normalGain = 3.2
	case "studded":
		// Heavy industrial catwalk steel with dark painted safety coating that wears to bright bare steel.
		basePlateCol = tchkpRGB{0.24, 0.27, 0.30}
		lugSideCol = tchkpRGB{0.31, 0.34, 0.37}
		lugTopCol = tchkpRGB{0.66, 0.70, 0.74}
		oilGrimeCol = tchkpRGB{0.09, 0.10, 0.11}
		rustCol = tchkpRGB{0.40, 0.19, 0.11}
		baseRough = 0.56
		lugTopRough = 0.22
		normalGain = 3.6
	default: // diamond
		// Classic hot-rolled dark steel diamond tread plate with polished scuffed lug crests.
		basePlateCol = tchkpRGB{0.30, 0.33, 0.37}
		lugSideCol = tchkpRGB{0.40, 0.44, 0.48}
		lugTopCol = tchkpRGB{0.70, 0.74, 0.78}
		oilGrimeCol = tchkpRGB{0.10, 0.11, 0.13}
		rustCol = tchkpRGB{0.42, 0.20, 0.11}
		baseRough = 0.48
		lugTopRough = 0.19
		normalGain = 3.4
	}

	if opts.HasTint {
		// Blend user tint into base plate and lug flanks while keeping polished steel crests realistic.
		basePlateCol = tchkpMixRGB(basePlateCol, tchkpScaleRGB(opts.TintRGB, 0.82), 0.72)
		lugSideCol = tchkpMixRGB(lugSideCol, opts.TintRGB, 0.68)
		lugTopCol = tchkpMixRGB(lugTopCol, tchkpMixRGB(opts.TintRGB, tchkpRGB{0.85, 0.87, 0.90}, 0.55), 0.45)
	}

	var treadHits int
	repF := float64(opts.Repeat)

	// Scale periodic noise frequencies proportionally to repeat count while keeping integer periods.
	macroP := tchkpMaxInt(2, opts.Repeat/2)
	midP := tchkpMaxInt(4, opts.Repeat*2)
	fineP := tchkpMaxInt(8, opts.Repeat*6)

	for y := 0; y < n; y++ {
		v := float64(y) / float64(n)
		for x := 0; x < n; x++ {
			u := float64(x) / float64(n)
			idx := y*n + x

			// Evaluate style-specific periodic geometric tread profile.
			var s tchkpSample
			switch opts.Style {
			case "fivebar":
				s = tchkpSampleFiveBar(u*repF, v*repF)
			case "studded":
				s = tchkpSampleStudded(u*repF, v*repF)
			default:
				s = tchkpSampleDiamond(u*repF, v*repF)
			}

			if s.lugMask > 0.5 {
				treadHits++
			}

			// Strictly periodic multi-scale procedural surface fields.
			macroNoise := tchkpPeriodicFBM(u, v, macroP, 3, seedU^0x1111)
			midNoise := tchkpPeriodicFBM(u, v, midP, 3, seedU^0x2222)
			fineNoise := tchkpPeriodicNoise(u, v, fineP, seedU^0x3333)

			// Anisotropic brushed metal / rolled steel grain aligned with local brush direction.
			brushCoordA := u*s.brushDirX + v*s.brushDirY
			brushCoordB := -u*s.brushDirY + v*s.brushDirX
			brushGrain := tchkpPeriodicNoise(brushCoordA, brushCoordB, tchkpMaxInt(8, opts.Repeat*4), seedU^0x4444)*0.6 +
				tchkpPeriodicNoise(u, v, tchkpMaxInt(16, opts.Repeat*8), seedU^0x5555)*0.4

			// Foot-traffic fine scuffing scratches (strictly periodic via trigonometric hash bands).
			scratches := tchkpPeriodicScratches(u, v, opts.Repeat, seedU^0x6666)

			// Subtle macro oil patches & rust pockets concentrated in recessed base & lug root corners.
			oilPatch := tchkpSmoothstep(0.46, 0.76, macroNoise*0.65+midNoise*0.35) * (1.0 - s.lugMask*0.85)
			cornerMask := tchkpClamp01(s.rootAO*1.35 + s.drainMask*0.8)
			rustNoise := tchkpPeriodicFBM(u, v, midP, 3, seedU^0x7777)
			rustMask := tchkpSmoothstep(0.56-opts.Wear*0.26, 0.80-opts.Wear*0.18, rustNoise) *
				tchkpClamp01(cornerMask*0.75+(1.0-s.lugMask)*0.35) * opts.Wear

			// Scuffing & polished bare-metal exposure on raised lug crests and chamfered rims.
			scuffAmount := tchkpClamp01((s.crestMask*(0.35+0.65*opts.Wear) + scratches*s.lugMask*0.55*opts.Wear) * (0.75 + 0.4*midNoise))
			grimeAmount := tchkpClamp01((cornerMask*(0.28+0.65*opts.Wear) + oilPatch*(0.20+0.45*opts.Wear)) * (0.65 + 0.5*macroNoise))

			// Plate height combines geometry, subtle mill undulation, brushed micro-texture, and scuff grooves.
			plateUndulation := (macroNoise - 0.5) * 0.045
			microRelief := (brushGrain - 0.5) * 0.022
			scratchGroove := -scratches * 0.025 * opts.Wear * (0.4 + 0.6*s.lugMask)
			h := tchkpClamp01(s.height + plateUndulation*(1.0-s.lugMask*0.4) + microRelief + scratchGroove)
			heights[idx] = h

			// Subtle micro-normal perturbation from brushed grain & fine noise.
			microNX[idx] = (fineNoise - 0.5) * 0.08 * s.brushDirY
			microNY[idx] = (fineNoise - 0.5) * 0.08 * s.brushDirX

			// Compose PBR albedo color.
			col := tchkpMixRGB(basePlateCol, lugSideCol, s.lugMask)
			// Metallic mill sheen & brushed tonal variation.
			tonalVar := 0.90 + 0.16*macroNoise + 0.08*(brushGrain-0.5)
			col = tchkpScaleRGB(col, tonalVar)

			// Darken recessed drain rings and oil puddles.
			col = tchkpMixRGB(col, oilGrimeCol, grimeAmount*0.72)

			// Apply subtle rust/oxide in lug corners and wear pockets.
			col = tchkpMixRGB(col, rustCol, rustMask*0.78)

			// Brighten polished/scuffed lug tops and scratch edges.
			col = tchkpMixRGB(col, lugTopCol, scuffAmount*0.82)
			if scratches > 0.35 && opts.Wear > 0.05 {
				scratchPol := tchkpClamp01((scratches - 0.35) * 1.4 * opts.Wear)
				col = tchkpMixRGB(col, lugTopCol, scratchPol*0.45)
			}

			albedoBuf[idx] = tchkpClampRGB(col)

			// Compose PBR roughness: polished crests are smooth, base plate is semi-matte, rust/grime is rougher, oil has slight sheen.
			rough := tchkpLerp(baseRough, lugTopRough, s.lugMask*0.55+scuffAmount*0.45)
			rough += (midNoise - 0.5) * 0.12
			rough += (brushGrain - 0.5) * 0.06
			rough += grimeAmount * 0.18
			rough += rustMask * 0.34
			rough -= oilPatch * 0.12 * (1.0 - rustMask) // oily sheen in recessed plate
			rough -= scratches * 0.10 * opts.Wear
			roughBuf[idx] = tchkpClamp01(rough)

			// Base geometric AO from lug root crevices and drain rings (refined with height-field cavity below).
			aoBuf[idx] = tchkpClamp01(1.0 - s.rootAO*0.52 - s.drainMask*0.35 - grimeAmount*0.14)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewGray(image.Rect(0, 0, n, n))
	aoImg := image.NewGray(image.Rect(0, 0, n, n))
	heightImg := image.NewGray(image.Rect(0, 0, n, n))

	// Scale Sobel gradient strength relative to 512px baseline so normals stay crisp at any resolution.
	gradScale := normalGain * (float64(n) / 512.0)
	if gradScale < 0.85 {
		gradScale = 0.85
	}

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			// Periodic 3x3 Sobel filter for seamless tangent-space normal map.
			hTL := heights[ym*n+xm]
			hT := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hL := heights[y*n+xm]
			hC := heights[idx]
			hR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hB := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScale
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScale

			nx := -dx + microNX[idx]
			ny := -dy + microNY[idx]
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tchkpToByte(nx*0.5 + 0.5),
				G: tchkpToByte(ny*0.5 + 0.5),
				B: tchkpToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine geometric AO with periodic height-field crevice occlusion.
			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tchkpClamp01((localMean - hC) * 2.6)
			aoVal := tchkpClamp01(aoBuf[idx] - crevice*0.26)
			aoImg.SetGray(x, y, color.Gray{Y: tchkpToByte(aoVal)})
			sumAO += aoVal

			heightImg.SetGray(x, y, color.Gray{Y: tchkpToByte(hC)})

			rVal := roughBuf[idx]
			roughImg.SetGray(x, y, color.Gray{Y: tchkpToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tchkpToByte(c.r),
				G: tchkpToByte(c.g),
				B: tchkpToByte(c.b),
				A: 255,
			})
			sumLuma += 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tchkpSeamlessEdgeDiff(albedoImg)

	return tchkpMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report: tchkpReport{
			Style:            opts.Style,
			Size:             opts.Size,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			TreadCoverage:    float64(treadHits) * invTotal,
			MeanLuminance:    sumLuma * invTotal,
			MeanRoughness:    sumRough * invTotal,
			MeanAO:           sumAO * invTotal,
			SeamlessEdgeDiff: seamDiff,
		},
	}
}

// tchkpSampleDiamond evaluates one periodic 2x2 alternating 90-degree raised teardrop/diamond steel tread unit.
func tchkpSampleDiamond(u, v float64) tchkpSample {
	// Subdivide each repeat unit into a 2x2 checkerboard of alternating +45° and -45° lugs.
	gx := u * 2.0
	gy := v * 2.0
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - math.Floor(gx) - 0.5
	fy := gy - math.Floor(gy) - 0.5

	// Rotate local coordinates by +45° or -45° depending on checkerboard parity.
	const invSqrt2 = 0.7071067811865476
	var lx, ly float64
	if (ix+iy)&1 == 0 {
		lx = (fx + fy) * invSqrt2
		ly = (-fx + fy) * invSqrt2
	} else {
		lx = (fx - fy) * invSqrt2
		ly = (fx + fy) * invSqrt2
	}

	// Almond / diamond teardrop SDF: tapered along major axis (lx), fuller at center along minor axis (ly).
	ax := math.Abs(lx) / 0.42
	ay := math.Abs(ly) / 0.145
	// Pointed teardrop profile: width narrows smoothly toward the ends.
	taper := math.Max(0.0, 1.0-ax*ax*0.82)
	d := 1.0
	if ax < 1.0 && taper > 1e-4 {
		ny := ay / math.Sqrt(taper)
		d = math.Sqrt(ax*ax*0.65 + ny*ny*0.85)
	} else {
		// Smooth exterior distance for root AO falloff.
		dx := math.Max(0.0, ax-1.0)
		d = 1.0 + math.Sqrt(dx*dx+ay*ay*0.45)
	}

	// Bevelled raised tread profile: base plate at 0.24, lug crest rises to 0.90.
	lugMask := 1.0 - tchkpSmoothstep(0.76, 1.02, d)
	// Crowned ridge along the lug center for realistic light catch.
	ridge := math.Pow(tchkpClamp01(1.0-d), 0.65)
	height := 0.24 + lugMask*(0.42+0.24*ridge)
	crestMask := 1.0 - tchkpSmoothstep(0.32, 0.72, d)

	// Tight ambient occlusion ring right around the lug root.
	rootAO := tchkpSmoothstep(0.72, 1.02, d) * (1.0 - tchkpSmoothstep(1.02, 1.48, d))

	return tchkpSample{
		height:    height,
		lugMask:   lugMask,
		crestMask: crestMask,
		rootAO:    rootAO,
		drainMask: 0,
		brushDirX: 0.707,
		brushDirY: 0.707,
	}
}

// tchkpSampleFiveBar evaluates one periodic 2x2 alternating horizontal/vertical 5-bar aluminum checker-plate unit.
func tchkpSampleFiveBar(u, v float64) tchkpSample {
	gx := u * 2.0
	gy := v * 2.0
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - math.Floor(gx) - 0.5
	fy := gy - math.Floor(gy) - 0.5

	// Alternate cluster orientation 90° on a 2x2 grid.
	horiz := ((ix + iy) & 1) == 0
	lx, ly := fx, fy
	brushX, brushY := 1.0, 0.0
	if !horiz {
		lx, ly = fy, fx
		brushX, brushY = 0.0, 1.0
	}

	// 5 parallel raised lozenge bars spaced evenly across ly in [-0.36, +0.36].
	const barCount = 5
	const spacing = 0.165
	const halfLen = 0.34
	const halfWid = 0.052

	minDist := 10.0
	for b := 0; b < barCount; b++ {
		cy := (float64(b) - 2.0) * spacing
		// Slight outer-bar length taper typical of authentic 5-bar tread plates.
		edgeShrink := 1.0
		if b == 0 || b == barCount-1 {
			edgeShrink = 0.88
		}
		barHalfLen := halfLen * edgeShrink
		// Capsule / lozenge distance field.
		dx := math.Max(0.0, math.Abs(lx)-(barHalfLen-halfWid))
		dy := ly - cy
		// Subtle almond taper toward bar ends.
		endFrac := tchkpClamp01(math.Abs(lx) / barHalfLen)
		localWid := halfWid * (1.0 - 0.28*endFrac*endFrac)
		dist := math.Sqrt((dx/halfWid)*(dx/halfWid) + (dy/localWid)*(dy/localWid))
		if dist < minDist {
			minDist = dist
		}
	}

	lugMask := 1.0 - tchkpSmoothstep(0.74, 1.04, minDist)
	ridge := math.Pow(tchkpClamp01(1.0-minDist*0.92), 0.55)
	height := 0.22 + lugMask*(0.46+0.22*ridge)
	crestMask := 1.0 - tchkpSmoothstep(0.28, 0.72, minDist)

	// Deep AO trapped between parallel bars and around bar perimeters.
	rootAO := tchkpSmoothstep(0.72, 1.06, minDist) * (1.0 - tchkpSmoothstep(1.06, 1.75, minDist))

	return tchkpSample{
		height:    height,
		lugMask:   lugMask,
		crestMask: crestMask,
		rootAO:    rootAO,
		drainMask: 0,
		brushDirX: brushX,
		brushDirY: brushY,
	}
}

// tchkpSampleStudded evaluates a periodic heavy industrial coin-dot / raised circular stud catwalk plate with recessed drain rings.
func tchkpSampleStudded(u, v float64) tchkpSample {
	// Staggered 2x2 periodic stud layout inside each repeat unit.
	fx := u - math.Floor(u)
	fy := v - math.Floor(v)

	// Two stud centers per repeat unit at (0.25, 0.25) and (0.75, 0.75) wrapped toroidally.
	d1 := tchkpTorusDist(fx, fy, 0.25, 0.25)
	d2 := tchkpTorusDist(fx, fy, 0.75, 0.75)
	d := math.Min(d1, d2)

	// Secondary subtle stamped drainage dimple at (0.75, 0.25) and (0.25, 0.75).
	dd1 := tchkpTorusDist(fx, fy, 0.75, 0.25)
	dd2 := tchkpTorusDist(fx, fy, 0.25, 0.75)
	dDimple := math.Min(dd1, dd2)

	const studRad = 0.17
	const bevelW = 0.038
	const ringInner = 0.18
	const ringOuter = 0.228

	// Raised flat-top coin-dot stud with crisp chamfered rim and concentric micro-machining rings.
	lugMask := 1.0 - tchkpSmoothstep(studRad-bevelW, studRad, d)
	concentric := 0.5 + 0.5*math.Sin(d*140.0)
	studTop := 0.62 + 0.025*concentric*(1.0-tchkpSmoothstep(studRad*0.2, studRad*0.85, d))

	// Recessed circular drain ring around each stud base.
	ringMid := 0.5 * (ringInner + ringOuter)
	ringHalf := 0.5 * (ringOuter - ringInner)
	ringProfile := 1.0 - tchkpSmoothstep(0.0, ringHalf, math.Abs(d-ringMid))

	// Subtle drainage dimple recessed between studs.
	dimpleMask := 1.0 - tchkpSmoothstep(0.04, 0.11, dDimple)

	drainMask := tchkpClamp01(ringProfile*0.85 + dimpleMask*0.55)
	height := 0.30 + lugMask*studTop - ringProfile*0.16 - dimpleMask*0.10

	// Rim and top surface wear heavily from boots.
	rimWear := tchkpSmoothstep(studRad-bevelW*1.8, studRad-bevelW*0.3, d) * lugMask
	topFlat := 1.0 - tchkpSmoothstep(studRad*0.55, studRad*0.92, d)
	crestMask := tchkpClamp01(topFlat*0.75 + rimWear*0.65)

	// Deep AO in the recessed drain ring and stud root fillet.
	rootAO := tchkpClamp01(ringProfile*0.90 + tchkpSmoothstep(studRad-0.02, studRad+0.015, d)*(1.0-tchkpSmoothstep(studRad+0.015, studRad+0.065, d))*0.85)

	return tchkpSample{
		height:    height,
		lugMask:   lugMask,
		crestMask: crestMask,
		rootAO:    rootAO,
		drainMask: drainMask,
		brushDirX: 1.0,
		brushDirY: 0.0,
	}
}

func tchkpTorusDist(x, y, cx, cy float64) float64 {
	dx := math.Abs(x - cx)
	if dx > 0.5 {
		dx = 1.0 - dx
	}
	dy := math.Abs(y - cy)
	if dy > 0.5 {
		dy = 1.0 - dy
	}
	return math.Sqrt(dx*dx + dy*dy)
}

func tchkpHash2D(ix, iy int, seed uint64) float64 {
	h := uint64(ix)*0x2545f4914f6cdd1d ^ uint64(iy)*0x9e3779b97f4a7c15 ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

// tchkpPeriodicNoise evaluates strictly periodic 2D value noise with integer period along U and V.
func tchkpPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := (u - math.Floor(u)) * pf
	y := (v - math.Floor(v)) * pf
	ix := int(math.Floor(x)) % period
	iy := int(math.Floor(y)) % period
	if ix < 0 {
		ix += period
	}
	if iy < 0 {
		iy += period
	}
	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix1 := (ix + 1) % period
	iy1 := (iy + 1) % period

	v00 := tchkpHash2D(ix, iy, seed)
	v10 := tchkpHash2D(ix1, iy, seed)
	v01 := tchkpHash2D(ix, iy1, seed)
	v11 := tchkpHash2D(ix1, iy1, seed)

	a := tchkpLerp(v00, v10, sx)
	b := tchkpLerp(v01, v11, sx)
	return tchkpLerp(a, b, sy)
}

func tchkpPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	p := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tchkpPeriodicNoise(u, v, p, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tchkpPeriodicScratches generates strictly periodic directional scuff scratches across the tile.
func tchkpPeriodicScratches(u, v float64, repeat int, seed uint64) float64 {
	// Combine three integer-ratio periodic wave directions so scratches wrap cleanly across tile borders.
	freq := float64(tchkpMaxInt(4, repeat*2))
	p1 := u*freq + v*freq
	p2 := u*freq - v*freq*2.0
	p3 := u*freq*2.0 + v*freq

	n1 := tchkpPeriodicNoise(u, v, tchkpMaxInt(4, repeat), seed^0xa1)
	n2 := tchkpPeriodicNoise(u, v, tchkpMaxInt(6, repeat*2), seed^0xb2)
	n3 := tchkpPeriodicNoise(u, v, tchkpMaxInt(8, repeat*2), seed^0xc3)

	s1 := math.Pow(0.5+0.5*math.Sin(2.0*math.Pi*p1+n1*5.0), 14.0) * tchkpSmoothstep(0.45, 0.78, n1)
	s2 := math.Pow(0.5+0.5*math.Sin(2.0*math.Pi*p2+n2*5.0), 16.0) * tchkpSmoothstep(0.48, 0.80, n2)
	s3 := math.Pow(0.5+0.5*math.Sin(2.0*math.Pi*p3+n3*5.0), 18.0) * tchkpSmoothstep(0.50, 0.82, n3)

	return tchkpClamp01(s1 + s2 + s3)
}

func tchkpSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tchkpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tchkpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tchkpSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tchkpClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tchkpMixRGB(a, b tchkpRGB, t float64) tchkpRGB {
	t = tchkpClamp01(t)
	return tchkpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tchkpScaleRGB(c tchkpRGB, s float64) tchkpRGB {
	return tchkpRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tchkpClampRGB(c tchkpRGB) tchkpRGB {
	return tchkpRGB{
		r: tchkpClamp01(c.r),
		g: tchkpClamp01(c.g),
		b: tchkpClamp01(c.b),
	}
}

func tchkpToByte(v float64) uint8 {
	v = tchkpClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tchkpMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
