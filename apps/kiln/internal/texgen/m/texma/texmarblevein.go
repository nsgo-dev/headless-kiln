package texma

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

var TexmarbleveinCommand = &clikit.Command{
	Name:    "texmarblevein",
	Summary: "Synthesize seamless procedural Carrara white, Nero Marquina gold-veined black, and Verde Guatemala emerald marble PBR texture sets",
	Define:  tmrbvDefine,
}

const (
	tmrbvDefaultStyle  = "carrara"
	tmrbvDefaultSize   = 512
	tmrbvMinSize       = 16
	tmrbvMaxSize       = 4096
	tmrbvDefaultRepeat = 2
	tmrbvMinRepeat     = 1
	tmrbvMaxRepeat     = 16
	tmrbvDefaultWear   = 0.15
	tmrbvMinWear       = 0.0
	tmrbvMaxWear       = 1.0
	tmrbvDefaultSeed   = int64(42)

	tmrbvStyleCarrara = "carrara"
	tmrbvStyleNero    = "nero"
	tmrbvStyleVerde   = "verde"
)

var tmrbvValidStyles = []string{tmrbvStyleCarrara, tmrbvStyleNero, tmrbvStyleVerde}

type tmrbvRGB struct {
	r, g, b float64
}

type tmrbvStyleSpec struct {
	name             string
	baseLight        tmrbvRGB
	baseDark         tmrbvRGB
	cloudTint        tmrbvRGB
	primaryVeinCore  tmrbvRGB
	primaryVeinHalo  tmrbvRGB
	secondaryVein    tmrbvRGB
	accentVein       tmrbvRGB
	baseRoughness    float64
	veinRoughness    float64
	grooveDepth      float64
	normalStrength   float64
	warpAmp          float64
	fineWarpAmp      float64
	primaryDirX      int
	primaryDirY      int
	secondaryDirX    int
	secondaryDirY    int
	veinSharpness    float64
	haloWidth        float64
	fractureStrength float64
	brecciaAmount    float64
	crystalDepth     float64
}

type tmrbvOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB *tmrbvRGB
	Wear    float64
	Seed    int64
}

type tmrbvOutputPaths struct {
	Dir       string
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tmrbvReport struct {
	Output           string  `json:"output"`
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
	VeinCoverage     float64 `json:"veinCoverage"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmrbvResult struct {
	clikit.Result
	tmrbvReport
}

type tmrbvSample struct {
	albedo    tmrbvRGB
	height    float64
	roughness float64
	veinMask  float64
	crevice   float64
}

type tmrbvMaps struct {
	albedo       *image.NRGBA
	normal       *image.NRGBA
	roughness    *image.Gray
	ao           *image.Gray
	height       *image.Gray
	veinCoverage float64
	meanLuma     float64
	meanRough    float64
	meanAO       float64
	seamDiff     float64
}

func tmrbvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out      string
		styleStr string
		repeat   int
		tint     string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&out, "o", "", "output directory for seamless veined marble PBR PNG maps (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&styleStr, "style", tmrbvDefaultStyle, "marble stone `style` ("+strings.Join(tmrbvValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tmrbvDefaultSize, tmrbvMinSize, tmrbvMaxSize)
	fs.IntVar(&repeat, "repeat", tmrbvDefaultRepeat, fmt.Sprintf("vein pattern tile `repeat` frequency (%d..%d)", tmrbvMinRepeat, tmrbvMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional base stone `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tmrbvDefaultWear, fmt.Sprintf("surface polish wear, micro-etching, and fissure `wear` (%g..%g)", tmrbvMinWear, tmrbvMaxWear))
	fs.Int64Var(&seed, "seed", tmrbvDefaultSeed, "deterministic integer `seed` for domain-warped mineral veining")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex marblevein takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex marblevein requires -o <dir>")
		}

		spec, err := tmrbvResolveStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tmrbvCheckIntRange("repeat", repeat, tmrbvMinRepeat, tmrbvMaxRepeat); err != nil {
			return err
		}
		if err := tmrbvCheckFloatRange("wear", wear, tmrbvMinWear, tmrbvMaxWear); err != nil {
			return err
		}

		var tintRGB *tmrbvRGB
		tintCanon := ""
		if strings.TrimSpace(tint) != "" {
			parsed, canon, err := tmrbvParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = &parsed
			tintCanon = canon
		}

		opts := tmrbvOptions{
			Style:   spec.name,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tintCanon,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		paths, err := tmrbvResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tmrbvSynthesize(opts, spec)
		if err := tmrbvWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tmrbvWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tmrbvWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tmrbvWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tmrbvWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tmrbvReport{
			Output:           paths.Dir,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			VeinCoverage:     tmrbvRound4(maps.veinCoverage),
			MeanLuminance:    tmrbvRound4(maps.meanLuma),
			MeanRoughness:    tmrbvRound4(maps.meanRough),
			MeanAO:           tmrbvRound4(maps.meanAO),
			SeamlessEdgeDiff: tmrbvRound4(maps.seamDiff),
		}

		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tmrbvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texmarblevein"},
			tmrbvReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, veins=%.4f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Output, opts.Width, opts.Height, report.Style, report.Repeat,
				report.Wear, report.Seed, report.VeinCoverage,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmrbvResolveStyle(raw string) (tmrbvStyleSpec, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case tmrbvStyleCarrara:
		return tmrbvStyleSpec{
			name:             tmrbvStyleCarrara,
			baseLight:        tmrbvRGB{0.945, 0.941, 0.929}, // luminous milk-white Italian Carrara
			baseDark:         tmrbvRGB{0.855, 0.859, 0.871}, // cool dove-grey mineral cloud
			cloudTint:        tmrbvRGB{0.910, 0.902, 0.886}, // subtle warm calcite undertone
			primaryVeinCore:  tmrbvRGB{0.460, 0.495, 0.545}, // blue-grey mineral vein core
			primaryVeinHalo:  tmrbvRGB{0.720, 0.745, 0.780}, // feathery diffused vein halo
			secondaryVein:    tmrbvRGB{0.345, 0.380, 0.425}, // fine spider-web hairline fractures
			accentVein:       tmrbvRGB{0.620, 0.640, 0.670}, // wispy tertiary filaments
			baseRoughness:    0.10,
			veinRoughness:    0.27,
			grooveDepth:      0.16,
			normalStrength:   2.4,
			warpAmp:          0.62,
			fineWarpAmp:      0.24,
			primaryDirX:      1,
			primaryDirY:      1,
			secondaryDirX:    -1,
			secondaryDirY:    2,
			veinSharpness:    4.2,
			haloWidth:        1.6,
			fractureStrength: 0.78,
			brecciaAmount:    0.08,
			crystalDepth:     0.15,
		}, nil
	case tmrbvStyleNero:
		return tmrbvStyleSpec{
			name:             tmrbvStyleNero,
			baseLight:        tmrbvRGB{0.105, 0.110, 0.125}, // polished charcoal-obsidian highlight
			baseDark:         tmrbvRGB{0.038, 0.041, 0.050}, // deep jet-black Nero Marquina base
			cloudTint:        tmrbvRGB{0.070, 0.068, 0.078}, // subtle dark graphite depth
			primaryVeinCore:  tmrbvRGB{0.865, 0.675, 0.285}, // sharp golden-ochre Portoro lightning vein
			primaryVeinHalo:  tmrbvRGB{0.560, 0.375, 0.130}, // warm amber-bronze fringe
			secondaryVein:    tmrbvRGB{0.925, 0.918, 0.895}, // crisp white calcite lightning fractures
			accentVein:       tmrbvRGB{0.730, 0.560, 0.245}, // fine gold branch filaments
			baseRoughness:    0.07,
			veinRoughness:    0.23,
			grooveDepth:      0.18,
			normalStrength:   2.7,
			warpAmp:          0.74,
			fineWarpAmp:      0.30,
			primaryDirX:      1,
			primaryDirY:      2,
			secondaryDirX:    2,
			secondaryDirY:    -1,
			veinSharpness:    9.5,
			haloWidth:        3.2,
			fractureStrength: 0.92,
			brecciaAmount:    0.05,
			crystalDepth:     0.12,
		}, nil
	case tmrbvStyleVerde:
		return tmrbvStyleSpec{
			name:             tmrbvStyleVerde,
			baseLight:        tmrbvRGB{0.125, 0.340, 0.245}, // rich forest-emerald serpentine
			baseDark:         tmrbvRGB{0.048, 0.165, 0.118}, // deep dark serpentine mineral core
			cloudTint:        tmrbvRGB{0.085, 0.255, 0.185}, // layered emerald crystalline cloud
			primaryVeinCore:  tmrbvRGB{0.860, 0.875, 0.785}, // cream brecciated calcite band
			primaryVeinHalo:  tmrbvRGB{0.420, 0.695, 0.555}, // swirling pale-jade serpentine sheath
			secondaryVein:    tmrbvRGB{0.032, 0.110, 0.078}, // deep chlorite fracture lines
			accentVein:       tmrbvRGB{0.925, 0.935, 0.875}, // crisp pale-cream calcite filaments
			baseRoughness:    0.11,
			veinRoughness:    0.29,
			grooveDepth:      0.20,
			normalStrength:   2.9,
			warpAmp:          0.68,
			fineWarpAmp:      0.28,
			primaryDirX:      2,
			primaryDirY:      1,
			secondaryDirX:    -1,
			secondaryDirY:    1,
			veinSharpness:    4.8,
			haloWidth:        1.5,
			fractureStrength: 0.70,
			brecciaAmount:    0.65,
			crystalDepth:     0.48,
		}, nil
	default:
		return tmrbvStyleSpec{}, fmt.Errorf("unknown style %q (want %s)", raw, strings.Join(tmrbvValidStyles, ", "))
	}
}

func tmrbvResolvePaths(out string) (tmrbvOutputPaths, error) {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return tmrbvOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
	}
	return tmrbvOutputPaths{
		Dir:       out,
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}, nil
}

func tmrbvSynthesize(opts tmrbvOptions, spec tmrbvStyleSpec) tmrbvMaps {
	w, h := opts.Width, opts.Height
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, w*h)
	creviceBuf := make([]float64, w*h)

	var sumLuma, sumRough, sumVein float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		rowOff := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tmrbvEvalSample(u, v, opts, spec)

			idx := rowOff + x
			heightBuf[idx] = s.height
			creviceBuf[idx] = s.crevice

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmrbvFloatToByte(s.albedo.r),
				G: tmrbvFloatToByte(s.albedo.g),
				B: tmrbvFloatToByte(s.albedo.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tmrbvFloatToByte(s.roughness)})
			heightImg.SetGray(x, y, color.Gray{Y: tmrbvFloatToByte(s.height)})

			sumLuma += 0.2126*s.albedo.r + 0.7152*s.albedo.g + 0.0722*s.albedo.b
			sumRough += s.roughness
			if s.veinMask > 0.25 {
				sumVein++
			}
		}
	}

	// Build seamless tangent-space normal map via periodic 3x3 Sobel filter on heightBuf.
	// Each axis spans one tile, so the slope along it scales with that side.
	normalScaleX := max(spec.normalStrength*(1.0+0.45*opts.Wear)*(float64(w)/512.0), 0.8)
	normalScaleY := max(spec.normalStrength*(1.0+0.45*opts.Wear)*(float64(h)/512.0), 0.8)
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[y*w+xm]
			hR := heightBuf[y*w+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			dx := (hTR + 2.0*hR + hBR - (hTL + 2.0*hL + hBL)) * 0.25
			dy := (hBL + 2.0*hB + hBR - (hTL + 2.0*hT + hTR)) * 0.25

			nx := -dx * normalScaleX
			ny := -dy * normalScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tmrbvFloatToByte(0.5*nx + 0.5),
				G: tmrbvFloatToByte(0.5*ny + 0.5),
				B: tmrbvFloatToByte(0.5*nz + 0.5),
				A: 255,
			})
		}
	}

	// Build seamless ambient occlusion map from multi-ring periodic height cavities and vein grooves.
	aoRadii := []int{1, 2, 4}
	var sumAO float64
	for y := 0; y < h; y++ {
		rowOff := y * w
		for x := 0; x < w; x++ {
			hCenter := heightBuf[rowOff+x]
			var occ float64
			for _, rad := range aoRadii {
				var ringAvg float64
				for _, dir := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, 1}, {1, -1}, {-1, -1}} {
					sx := (x + dir[0]*rad + w) % w
					sy := (y + dir[1]*rad + h) % h
					ringAvg += heightBuf[sy*w+sx]
				}
				ringAvg /= 8.0
				if ringAvg > hCenter {
					occ += (ringAvg - hCenter) * 2.2
				}
			}
			occ /= float64(len(aoRadii))
			occ += creviceBuf[rowOff+x] * (0.14 + 0.16*opts.Wear)
			ao := tmrbvClamp01(1.0 - occ)
			aoImg.SetGray(x, y, color.Gray{Y: tmrbvFloatToByte(ao)})
			sumAO += ao
		}
	}

	totalPix := float64(w * h)
	return tmrbvMaps{
		albedo:       albedoImg,
		normal:       normalImg,
		roughness:    roughImg,
		ao:           aoImg,
		height:       heightImg,
		veinCoverage: sumVein / totalPix,
		meanLuma:     sumLuma / totalPix,
		meanRough:    sumRough / totalPix,
		meanAO:       sumAO / totalPix,
		seamDiff:     tmrbvComputeSeamlessEdgeDiff(albedoImg),
	}
}

func tmrbvEvalSample(u, v float64, opts tmrbvOptions, spec tmrbvStyleSpec) tmrbvSample {
	rep := opts.Repeat
	seed := opts.Seed

	// Periodic multi-octave domain warp fields (exact integer periods -> exact tile periodicity).
	warpU1 := tmrbvPeriodicFBM(u, v, rep*2, rep*2, 4, 0.52, seed+101) - 0.5
	warpV1 := tmrbvPeriodicFBM(u, v, rep*2, rep*2, 4, 0.52, seed+211) - 0.5

	// Second-stage nested domain warp for organic geological marble flow.
	wu := u + warpU1*spec.warpAmp*0.35
	wv := v + warpV1*spec.warpAmp*0.35
	warpU2 := tmrbvPeriodicFBM(wu, wv, rep*4, rep*4, 4, 0.50, seed+307) - 0.5
	warpV2 := tmrbvPeriodicFBM(wu, wv, rep*4, rep*4, 4, 0.50, seed+409) - 0.5

	fineWarp := tmrbvPeriodicFBM(u+warpU2*0.20, v+warpV2*0.20, rep*8, rep*8, 3, 0.48, seed+521) - 0.5

	// Base mineral cloud variation across the marble slab.
	cloud := tmrbvPeriodicFBM(u+warpU1*0.18, v+warpV1*0.18, rep*2, rep*2, 5, 0.54, seed+613)
	cloudFine := tmrbvPeriodicFBM(u+warpU2*0.12, v+warpV2*0.12, rep*6, rep*6, 3, 0.50, seed+719)
	mineralGrain := tmrbvPeriodicFBM(u, v, rep*16, rep*16, 2, 0.45, seed+823)

	// Primary geological vein field: integer direction * repeat ensures f(u+1, v) == f(u, v).
	primaryPhase := (u*float64(spec.primaryDirX)+v*float64(spec.primaryDirY))*float64(rep) +
		spec.warpAmp*(warpU1*0.95+warpV1*0.55) +
		spec.fineWarpAmp*(warpU2*0.85+fineWarp*0.65)
	primaryWave := math.Abs(math.Sin(math.Pi * primaryPhase))
	primaryRidge := 1.0 - primaryWave
	primaryCore := math.Pow(tmrbvClamp01(primaryRidge), spec.veinSharpness)
	primaryHalo := math.Pow(tmrbvClamp01(primaryRidge), spec.haloWidth)

	// Modulate primary vein intensity along its length so veins naturally taper and swell.
	veinMod := tmrbvSmoothstep(0.20, 0.85, tmrbvPeriodicFBM(wu, wv, rep*2, rep*2, 3, 0.55, seed+929))
	primaryCore *= 0.45 + 0.55*veinMod
	primaryHalo *= 0.35 + 0.65*veinMod

	// Secondary spider-web / lightning fracture veins on a cross-cutting integer axis.
	secPhase := (u*float64(spec.secondaryDirX)+v*float64(spec.secondaryDirY))*float64(rep) +
		(spec.warpAmp*0.82)*(warpV1*0.9-warpU1*0.5) +
		(spec.fineWarpAmp*1.15)*(warpV2*0.8-fineWarp*0.75)
	secRidge := 1.0 - math.Abs(math.Sin(math.Pi*secPhase))
	// Ridged multifractal branching for crisp lightning/spider-web hairline fractures.
	ridgeNoise := 1.0 - math.Abs(2.0*tmrbvPeriodicFBM(u+warpU2*0.25, v+warpV2*0.25, rep*4, rep*4, 4, 0.52, seed+1031)-1.0)
	secondaryVein := math.Pow(tmrbvClamp01(secRidge), spec.veinSharpness*1.65) * spec.fractureStrength
	spiderWeb := math.Pow(tmrbvClamp01(ridgeNoise), 9.0) * (0.45 + 0.55*spec.fractureStrength)

	// Brecciated cellular & crystalline depth (prominent in Verde Guatemala, subtle in others).
	brecciaBand := 0.0
	crystalShade := 0.5
	if spec.brecciaAmount > 0.0 || spec.crystalDepth > 0.0 {
		cellF1, cellF2, cellID := tmrbvPeriodicWorley(u+warpU1*0.16, v+warpV1*0.16, rep*3, rep*3, seed+1151)
		edgeDist := tmrbvClamp01(cellF2 - cellF1)
		brecciaEdge := tmrbvSmoothstep(0.24, 0.02, edgeDist)
		brecciaBand = brecciaEdge * spec.brecciaAmount * (0.45 + 0.55*cloud)
		crystalShade = tmrbvLerp(0.5, cellID, spec.crystalDepth)
	}

	// Compose base stone color.
	baseLight := spec.baseLight
	baseDark := spec.baseDark
	cloudTint := spec.cloudTint
	if opts.TintRGB != nil {
		baseLight, baseDark, cloudTint = tmrbvApplyTint(baseLight, baseDark, cloudTint, *opts.TintRGB)
	}

	col := tmrbvLerpRGB(baseDark, baseLight, tmrbvClamp01(0.32+0.68*cloud))
	col = tmrbvLerpRGB(col, cloudTint, tmrbvClamp01(cloudFine*0.42))
	if spec.crystalDepth > 0 {
		// Subtle crystalline facet depth inside the stone matrix.
		cFactor := (crystalShade - 0.5) * 0.24 * spec.crystalDepth
		col = tmrbvRGB{
			r: tmrbvClamp01(col.r + cFactor*0.65),
			g: tmrbvClamp01(col.g + cFactor*1.00),
			b: tmrbvClamp01(col.b + cFactor*0.80),
		}
	}

	// Blend style-specific mineral veins onto the base stone.
	var veinMask float64
	var crevice float64
	switch spec.name {
	case tmrbvStyleCarrara:
		// Feathery blue-grey halos, denser core, and delicate spider-web fractures.
		col = tmrbvLerpRGB(col, spec.primaryVeinHalo, tmrbvClamp01(primaryHalo*0.48))
		col = tmrbvLerpRGB(col, spec.accentVein, tmrbvClamp01(spiderWeb*0.45))
		col = tmrbvLerpRGB(col, spec.primaryVeinCore, tmrbvClamp01(primaryCore*0.82))
		col = tmrbvLerpRGB(col, spec.secondaryVein, tmrbvClamp01(secondaryVein*0.72))
		veinMask = tmrbvClamp01(primaryCore*0.95 + primaryHalo*0.35 + secondaryVein*0.80 + spiderWeb*0.55)
		crevice = tmrbvClamp01(primaryCore*0.70 + secondaryVein*0.85 + spiderWeb*0.50)

	case tmrbvStyleNero:
		// Dramatic sharp golden-ochre primary lightning veins + crisp white calcite fractures.
		col = tmrbvLerpRGB(col, spec.primaryVeinHalo, tmrbvClamp01(primaryHalo*0.55))
		col = tmrbvLerpRGB(col, spec.accentVein, tmrbvClamp01(spiderWeb*0.55*(1.0-secondaryVein)))
		col = tmrbvLerpRGB(col, spec.primaryVeinCore, tmrbvClamp01(primaryCore*0.95))
		col = tmrbvLerpRGB(col, spec.secondaryVein, tmrbvClamp01(secondaryVein*0.92))
		veinMask = tmrbvClamp01(primaryCore*1.0 + primaryHalo*0.25 + secondaryVein*0.95 + spiderWeb*0.50)
		crevice = tmrbvClamp01(primaryCore*0.85 + secondaryVein*0.95 + spiderWeb*0.45)

	case tmrbvStyleVerde:
		// Swirling pale-jade sheaths, cream brecciated calcite bands, and dark chlorite fractures.
		col = tmrbvLerpRGB(col, spec.primaryVeinHalo, tmrbvClamp01((primaryHalo*0.55 + brecciaBand*0.55)))
		col = tmrbvLerpRGB(col, spec.primaryVeinCore, tmrbvClamp01(primaryCore*0.80+brecciaBand*0.62))
		col = tmrbvLerpRGB(col, spec.accentVein, tmrbvClamp01(spiderWeb*0.65))
		col = tmrbvLerpRGB(col, spec.secondaryVein, tmrbvClamp01(secondaryVein*0.82))
		veinMask = tmrbvClamp01(primaryCore*0.90 + brecciaBand*0.85 + secondaryVein*0.75 + spiderWeb*0.55)
		crevice = tmrbvClamp01(primaryCore*0.55 + brecciaBand*0.65 + secondaryVein*0.90 + spiderWeb*0.45)
	}

	// Micro-grain stone texture for realism at close range.
	grainDelta := (mineralGrain - 0.5) * 0.032
	col = tmrbvRGB{
		r: tmrbvClamp01(col.r + grainDelta),
		g: tmrbvClamp01(col.g + grainDelta),
		b: tmrbvClamp01(col.b + grainDelta),
	}

	// Wear: micro-scratches, dulled matte traffic patches, and fine fissure etching.
	wearPatch := tmrbvPeriodicFBM(u, v, rep*3, rep*3, 4, 0.55, seed+1277)
	scuffA := 1.0 - math.Abs(2.0*tmrbvPeriodicFBM(u*1.0, v*1.0, rep*12, rep*3, 2, 0.5, seed+1381)-1.0)
	scuffB := 1.0 - math.Abs(2.0*tmrbvPeriodicFBM(u*1.0, v*1.0, rep*3, rep*12, 2, 0.5, seed+1493)-1.0)
	microScratch := math.Pow(tmrbvClamp01(math.Max(scuffA, scuffB)), 12.0) * opts.Wear

	if opts.Wear > 0 {
		// Subtle pale dusty/chalky wear along micro-scratches and worn fissures.
		dustColor := tmrbvRGB{0.78, 0.77, 0.74}
		if spec.name == tmrbvStyleNero {
			dustColor = tmrbvRGB{0.32, 0.31, 0.30}
		} else if spec.name == tmrbvStyleVerde {
			dustColor = tmrbvRGB{0.58, 0.64, 0.59}
		}
		wearDust := opts.Wear * (0.14*wearPatch*crevice + 0.22*microScratch)
		col = tmrbvLerpRGB(col, dustColor, tmrbvClamp01(wearDust))
	}

	// Height field: polished slab surface near 0.78..0.86, slightly recessed vein micro-grooves and wear etch.
	slabUndulation := (cloud - 0.5) * 0.045
	groove := crevice * spec.grooveDepth * (1.0 + 0.55*opts.Wear)
	wearEtch := microScratch*0.09 + opts.Wear*wearPatch*0.04
	height := tmrbvClamp01(0.82 + slabUndulation + (mineralGrain-0.5)*0.018 - groove - wearEtch)

	// Roughness field: mirror-polished base, slightly rougher vein micro-grooves, wear increases matte scuffing.
	rough := spec.baseRoughness +
		(spec.veinRoughness-spec.baseRoughness)*tmrbvClamp01(crevice*0.85+veinMask*0.25) +
		(mineralGrain-0.5)*0.025 +
		opts.Wear*(0.18*wearPatch+0.26*microScratch+0.10*crevice)
	rough = tmrbvClamp(rough, 0.03, 0.92)

	return tmrbvSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		veinMask:  veinMask,
		crevice:   tmrbvClamp01(crevice + microScratch*0.5),
	}
}

func tmrbvApplyTint(baseLight, baseDark, cloudTint, tint tmrbvRGB) (tmrbvRGB, tmrbvRGB, tmrbvRGB) {
	// Blend base palette toward the requested tint while preserving internal luminance contrast.
	tintLight := tmrbvRGB{
		r: tmrbvClamp01(tint.r*1.08 + 0.03),
		g: tmrbvClamp01(tint.g*1.08 + 0.03),
		b: tmrbvClamp01(tint.b*1.08 + 0.03),
	}
	tintDark := tmrbvRGB{
		r: tmrbvClamp01(tint.r * 0.76),
		g: tmrbvClamp01(tint.g * 0.76),
		b: tmrbvClamp01(tint.b * 0.76),
	}
	tintCloud := tmrbvRGB{
		r: tmrbvClamp01(tint.r * 0.92),
		g: tmrbvClamp01(tint.g * 0.92),
		b: tmrbvClamp01(tint.b * 0.92),
	}
	return tmrbvLerpRGB(baseLight, tintLight, 0.72),
		tmrbvLerpRGB(baseDark, tintDark, 0.72),
		tmrbvLerpRGB(cloudTint, tintCloud, 0.72)
}

func tmrbvPeriodicFBM(u, v float64, basePX, basePY, octaves int, gain float64, seed int64) float64 {
	var sum, norm float64
	amp := 1.0
	px := basePX
	py := basePY
	for i := 0; i < octaves; i++ {
		sum += amp * tmrbvPeriodicValueNoise(u, v, px, py, seed+int64(i)*7919)
		norm += amp
		amp *= gain
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tmrbvPeriodicValueNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fu := tmrbvWrap01(u) * float64(px)
	fv := tmrbvWrap01(v) * float64(py)

	x0 := int(math.Floor(fu))
	y0 := int(math.Floor(fv))
	fx := fu - float64(x0)
	fy := fv - float64(y0)

	sx := tmrbvFade(fx)
	sy := tmrbvFade(fy)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	n00 := tmrbvHashFloat(ix0, iy0, seed)
	n10 := tmrbvHashFloat(ix1, iy0, seed)
	n01 := tmrbvHashFloat(ix0, iy1, seed)
	n11 := tmrbvHashFloat(ix1, iy1, seed)

	nx0 := tmrbvLerp(n00, n10, sx)
	nx1 := tmrbvLerp(n01, n11, sx)
	return tmrbvLerp(nx0, nx1, sy)
}

func tmrbvPeriodicWorley(u, v float64, px, py int, seed int64) (float64, float64, float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fu := tmrbvWrap01(u) * float64(px)
	fv := tmrbvWrap01(v) * float64(py)

	cx := int(math.Floor(fu))
	cy := int(math.Floor(fv))
	fx := fu - float64(cx)
	fy := fv - float64(cy)

	f1 := 1e9
	f2 := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := ((cx+dx)%px + px) % px
			ny := ((cy+dy)%py + py) % py

			jx := 0.15 + 0.70*tmrbvHashFloat(nx, ny, seed+17)
			jy := 0.15 + 0.70*tmrbvHashFloat(nx, ny, seed+53)

			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = tmrbvHashFloat(nx, ny, seed+97)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestID
}

func tmrbvHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tmrbvComputeSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tmrbvParseHexColor(raw string) (tmrbvRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tmrbvRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tmrbvRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tmrbvRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tmrbvWritePNG(path string, img image.Image) error {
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

func tmrbvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmrbvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tmrbvWrap01(v float64) float64 {
	w := v - math.Floor(v)
	if w >= 1.0 {
		return 0.0
	}
	return w
}

func tmrbvFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tmrbvSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmrbvClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tmrbvLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmrbvLerpRGB(a, b tmrbvRGB, t float64) tmrbvRGB {
	return tmrbvRGB{
		r: tmrbvLerp(a.r, b.r, t),
		g: tmrbvLerp(a.g, b.g, t),
		b: tmrbvLerp(a.b, b.b, t),
	}
}

func tmrbvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmrbvClamp01(v float64) float64 {
	return tmrbvClamp(v, 0, 1)
}

func tmrbvFloatToByte(v float64) uint8 {
	c := tmrbvClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tmrbvRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
