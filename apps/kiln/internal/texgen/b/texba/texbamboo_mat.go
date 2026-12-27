package texba

import (
	"flag"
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
	tbmbmDefaultSize   = 512
	tbmbmMinSize       = 16
	tbmbmMaxSize       = 4096
	tbmbmDefaultRepeat = 3
	tbmbmMinRepeat     = 1
	tbmbmMaxRepeat     = 32
	tbmbmDefaultWear   = 0.2
	tbmbmMinWear       = 0.0
	tbmbmMaxWear       = 1.0
	tbmbmDefaultSeed   = int64(42)
)

type tbmbmStyle string

const (
	tbmbmStyleWoven   tbmbmStyle = "woven-mat"
	tbmbmStyleCharred tbmbmStyle = "charred"
	tbmbmStyleReed    tbmbmStyle = "reed"
)

// tbmbmVariant is the generator kiln gen tex bamboomat ran before it was merged into bamboo: these values draw what it drew, with the defaults and ranges it had.
var tbmbmVariant = clikit.Variant{Command: &clikit.Command{Define: tbmbmDefine, Out: clikit.OutMaps}, Values: []string{string(tbmbmStyleWoven), string(tbmbmStyleCharred), string(tbmbmStyleReed)}}

type tbmbmRGB struct {
	r, g, b float64
}

type tbmbmOptions struct {
	OutDir  string
	Style   tbmbmStyle
	Width   int
	Height  int
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB tbmbmRGB
	Wear    float64
	Seed    int64
}

type tbmbmReport struct {
	OutDir         string  `json:"out"`
	Albedo         string  `json:"albedo"`
	Normal         string  `json:"normal"`
	Roughness      string  `json:"roughness"`
	AO             string  `json:"ao"`
	Height         string  `json:"height"`
	Style          string  `json:"style"`
	Size           int     `json:"size,omitempty"`
	Resolution     [2]int  `json:"resolution"`
	Repeat         int     `json:"repeat"`
	Tint           string  `json:"tint,omitempty"`
	Wear           float64 `json:"wear"`
	Seed           int64   `json:"seed"`
	MeanLuminance  float64 `json:"mean_luminance"`
	MeanRoughness  float64 `json:"mean_roughness"`
	MeanHeight     float64 `json:"mean_height"`
	MeanAO         float64 `json:"mean_ao"`
	ContrastStdDev float64 `json:"contrast_std_dev"`
	SeamMAE        float64 `json:"seam_mae"`
}

type tbmbmResult struct {
	clikit.Result
	tbmbmReport
}

type tbmbmSample struct {
	albedo    tbmbmRGB
	height    float64
	roughness float64
	creviceAO float64
}

type tbmbmMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
}

func tbmbmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "style", string(tbmbmStyleWoven), "bamboo mat material `style` (woven-mat, charred, reed)")
	size := clikit.SizeVar(fs, tbmbmDefaultSize, tbmbmMinSize, tbmbmMaxSize)
	fs.IntVar(&repeat, "repeat", tbmbmDefaultRepeat, fmt.Sprintf("periodic pattern `repeat` count per tile (%d..%d)", tbmbmMinRepeat, tbmbmMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional hex color `tint` override (e.g. #d4a259)")
	fs.Float64Var(&wear, "wear", tbmbmDefaultWear, fmt.Sprintf("aging, scuffing, and weathering `wear` intensity (%g..%g)", tbmbmMinWear, tbmbmMaxWear))
	fs.Int64Var(&seed, "seed", tbmbmDefaultSeed, "deterministic integer `seed` for fiber, node, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex bamboo takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex bamboo requires -o <folder or albedo.png>")
		}

		style, err := tbmbmParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tbmbmMinRepeat || repeat > tbmbmMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbmbmMinRepeat, tbmbmMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tbmbmMinWear || wear > tbmbmMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tbmbmMinWear, tbmbmMaxWear, wear)
		}

		var hasTint bool
		var tintRGB tbmbmRGB
		var normTint string
		tintTrim := strings.TrimSpace(tintStr)
		if tintTrim != "" {
			rgb, canonical, err := tbmbmParseHexColor(tintTrim)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = rgb
			normTint = canonical
		}

		opts := tbmbmOptions{
			OutDir:  outDir,
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			TintHex: normTint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tbmbmGenerateDir(opts)
		if err != nil {
			return err
		}

		doc := tbmbmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbamboo"},
			tbmbmReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamMAE)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbmbmParseStyle(s string) (tbmbmStyle, error) {
	switch tbmbmStyle(strings.ToLower(strings.TrimSpace(s))) {
	case tbmbmStyleWoven:
		return tbmbmStyleWoven, nil
	case tbmbmStyleCharred:
		return tbmbmStyleCharred, nil
	case tbmbmStyleReed:
		return tbmbmStyleReed, nil
	default:
		return "", fmt.Errorf("unknown style %q (want woven-mat, charred, or reed)", s)
	}
}

func tbmbmParseHexColor(s string) (tbmbmRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tbmbmRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	val, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tbmbmRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xff) / 255.0
	g := float64((val>>8)&0xff) / 255.0
	b := float64(val&0xff) / 255.0
	return tbmbmRGB{r: r, g: g, b: b}, "#" + strings.ToLower(raw), nil
}

func tbmbmGenerateDir(opts tbmbmOptions) (tbmbmReport, error) {
	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tbmbmReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	maps, report := tbmbmSynthesize(opts)
	report.OutDir = clikit.MapDir(opts.OutDir)
	report.Albedo = clikit.MapPath(opts.OutDir, "albedo")
	report.Normal = clikit.MapPath(opts.OutDir, "normal")
	report.Roughness = clikit.MapPath(opts.OutDir, "roughness")
	report.AO = clikit.MapPath(opts.OutDir, "ao")
	report.Height = clikit.MapPath(opts.OutDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{report.Albedo, maps.albedo},
		{report.Normal, maps.normal},
		{report.Roughness, maps.roughness},
		{report.AO, maps.ao},
		{report.Height, maps.height},
	}
	for _, item := range files {
		if err := tbmbmWritePNG(item.path, item.img); err != nil {
			return tbmbmReport{}, err
		}
	}
	return report, nil
}

func tbmbmWritePNG(path string, img *image.NRGBA) error {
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

func tbmbmSynthesize(opts tbmbmOptions) (tbmbmMaps, tbmbmReport) {
	w, h := opts.Width, opts.Height
	n := w * h

	heights := make([]float64, n)
	roughs := make([]float64, n)
	creviceAOs := make([]float64, n)
	albedos := make([]tbmbmRGB, n)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := tbmbmEvalStyle(u, v, opts)
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = tbmbmClamp01(s.height)
			roughs[idx] = tbmbmClamp01(s.roughness)
			creviceAOs[idx] = tbmbmClamp01(s.creviceAO)
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Scale normal gradient relative to resolution so apparent bump relief stays consistent across sizes.
	normalStrength := 2.8
	if opts.Style == tbmbmStyleReed {
		normalStrength = 3.2
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := normalStrength * float64(w) * 0.016
	gradScaleY := normalStrength * float64(h) * 0.016

	aoRad := max(1, min(w, h)/64)
	aoOffsets := [8][2]int{
		{aoRad, 0}, {-aoRad, 0}, {0, aoRad}, {0, -aoRad},
		{aoRad, aoRad}, {-aoRad, aoRad}, {aoRad, -aoRad}, {-aoRad, -aoRad},
	}

	var sumH, sumR, sumAO, sumLum, sumLum2 float64

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			idx := row + x

			c := albedos[idx]
			r8 := tbmbmToByte(tbmbmClamp01(c.r))
			g8 := tbmbmToByte(tbmbmClamp01(c.g))
			b8 := tbmbmToByte(tbmbmClamp01(c.b))
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			lum := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLum += lum
			sumLum2 += lum * lum

			hv := heights[idx]
			rv := roughs[idx]
			sumH += hv
			sumR += rv

			hb := tbmbmToByte(hv)
			rb := tbmbmToByte(rv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			// Toroidal Sobel gradient for seamless OpenGL (+Y up) tangent-space normal map.
			hTL := heights[ym1*w+xm1]
			hT := heights[ym1*w+x]
			hTR := heights[ym1*w+xp1]
			hL := heights[row+xm1]
			hR := heights[row+xp1]
			hBL := heights[yp1*w+xm1]
			hB := heights[yp1*w+x]
			hBR := heights[yp1*w+xp1]

			dx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.125
			dy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.125

			nx := -dx * gradScaleX
			ny := dy * gradScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbmbmToByte(nx*0.5 + 0.5),
				G: tbmbmToByte(ny*0.5 + 0.5),
				B: tbmbmToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine analytical crevice AO with toroidal height-horizon occlusion.
			occ := 0.0
			for _, off := range aoOffsets {
				ox := (x + off[0] + w) % w
				oy := (y + off[1] + h) % h
				diff := heights[oy*w+ox] - hv
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := tbmbmClamp01(1.0 - (occ/8.0)*2.3)
			ao := tbmbmClamp01(creviceAOs[idx]*0.70 + horizonAO*0.30)
			sumAO += ao
			aob := tbmbmToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aob, G: aob, B: aob, A: 255})
		}
	}

	invN := 1.0 / float64(n)
	meanLum := sumLum * invN
	variance := sumLum2*invN - meanLum*meanLum
	if variance < 0 {
		variance = 0
	}

	report := tbmbmReport{
		Style:          string(opts.Style),
		Resolution:     [2]int{w, h},
		Repeat:         opts.Repeat,
		Tint:           opts.TintHex,
		Wear:           opts.Wear,
		Seed:           opts.Seed,
		MeanLuminance:  meanLum,
		MeanRoughness:  sumR * invN,
		MeanHeight:     sumH * invN,
		MeanAO:         sumAO * invN,
		ContrastStdDev: math.Sqrt(variance),
		SeamMAE:        tbmbmComputeSeamMAE(albedos, w, h),
	}

	if w == h {
		report.Size = w
	}

	return tbmbmMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
	}, report
}

func tbmbmEvalStyle(u, v float64, opts tbmbmOptions) tbmbmSample {
	var s tbmbmSample
	switch opts.Style {
	case tbmbmStyleWoven:
		s = tbmbmEvalWoven(u, v, opts)
	case tbmbmStyleCharred:
		s = tbmbmEvalCharred(u, v, opts)
	default:
		s = tbmbmEvalReed(u, v, opts)
	}
	if opts.HasTint {
		s.albedo = tbmbmApplyTint(s.albedo, opts.TintRGB)
	}
	return s
}

// tbmbmEvalWoven synthesizes golden-honey split bamboo strips interwoven in a crisp
// 2-over-2 twill basketweave with longitudinal vascular fibers, subtle glossy silica
// epidermis sheen, and dark inter-strip shadow gaps.
func tbmbmEvalWoven(u, v float64, opts tbmbmOptions) tbmbmSample {
	// 4 cells per repeat guarantees exact 2-over-2 twill periodicity on [0,1)^2.
	cells := 4 * opts.Repeat
	cf := float64(cells)
	seed := uint64(opts.Seed) ^ 0x6b616d626f6f0001

	// Very subtle periodic hand-woven organic wobble.
	jitU := (tbmbmPeriodicFBM(u, v, cells, cells, 2, seed+13) - 0.5) * 0.005
	jitV := (tbmbmPeriodicFBM(u, v, cells, cells, 2, seed+29) - 0.5) * 0.005
	wu := u + jitU
	wv := v + jitV

	pu := wu * cf
	pv := wv * cf
	iu, fu := tbmbmFloorFrac(pu)
	iv, fv := tbmbmFloorFrac(pv)

	xu := fu - 0.5
	xv := fv - 0.5

	// Flat-crowned split-bamboo strip cross-section with crisp dark inter-strip gap.
	const halfW = 0.435
	profWeft := tbmbmStripProfile(xv, halfW, 0.42)
	profWarp := tbmbmStripProfile(xu, halfW, 0.42)

	// Continuous 2-over-2 twill weave arches:
	// weft is over warp on (iu+iv) mod 4 in {0, 1}, under on {2, 3}.
	// Because cells is a multiple of 4, shifting u or v by 1 shifts phase by an integer.
	phaseWeft := (pu + float64(iv)) * 0.25
	phaseWarp := (pv + float64(iu)) * 0.25
	archWeft := 0.5 + 0.5*math.Sin(2.0*math.Pi*phaseWeft)
	archWarp := 0.5 - 0.5*math.Sin(2.0*math.Pi*phaseWarp)

	// Sharpen transitions slightly so 2-over-2 plateaus read crisply.
	archWeft = tbmbmSmoothstep(0.05, 0.95, archWeft)
	archWarp = tbmbmSmoothstep(0.05, 0.95, archWarp)

	hWeft := 0.0
	if profWeft > 0 {
		hWeft = profWeft * (0.24 + 0.68*archWeft)
	}
	hWarp := 0.0
	if profWarp > 0 {
		hWarp = profWarp * (0.24 + 0.68*archWarp)
	}

	var height, alongCoord, acrossCoord, archVal, profVal float64
	var stripID int
	isWeft := hWeft >= hWarp
	if isWeft {
		height = hWeft
		alongCoord = u
		acrossCoord = xv
		archVal = archWeft
		profVal = profWeft
		stripID = tbmbmWrapInt(iv, cells)
	} else {
		height = hWarp
		alongCoord = v
		acrossCoord = xu
		archVal = archWarp
		profVal = profWarp
		stripID = tbmbmWrapInt(iu, cells) + cells
	}

	inStrip := tbmbmSmoothstep(0.02, 0.12, height)

	// Longitudinal vascular fibers along the strip axis (strictly periodic frequencies).
	var fiberFBM, fineVascular, nodeScar float64
	stripSeed := tbmbmHash1D(uint64(stripID), seed+97)
	if isWeft {
		fiberFBM = tbmbmPeriodicFBM(u, v, cells*2, cells*12, 3, seed+41)
		fineVascular = 0.5 + 0.5*math.Sin(2.0*math.Pi*(acrossCoord*16.0+stripSeed*3.0))
		nodeScar = math.Pow(0.5+0.5*math.Cos(2.0*math.Pi*(alongCoord*float64(opts.Repeat)+stripSeed)), 26.0)
	} else {
		fiberFBM = tbmbmPeriodicFBM(u, v, cells*12, cells*2, 3, seed+53)
		fineVascular = 0.5 + 0.5*math.Sin(2.0*math.Pi*(acrossCoord*16.0+stripSeed*3.0))
		nodeScar = math.Pow(0.5+0.5*math.Cos(2.0*math.Pi*(alongCoord*float64(opts.Repeat)+stripSeed)), 26.0)
	}
	wearNoise := tbmbmPeriodicFBM(u, v, cells*3, cells*3, 3, seed+131)
	stripTone := tbmbmHash1D(uint64(stripID), seed+173)

	// Micro relief: vascular ridges and subtle split-culm node bump.
	height = tbmbmClamp01(height + inStrip*((fiberFBM-0.5)*0.032+(fineVascular-0.5)*0.016+nodeScar*0.038))

	// Golden-honey split-bamboo palette with deep inter-strip shadow gaps.
	colGap := tbmbmRGB{0.08, 0.05, 0.02}
	colAmber := tbmbmRGB{0.64, 0.44, 0.18}
	colHoney := tbmbmRGB{0.84, 0.66, 0.34}
	colVascular := tbmbmRGB{0.52, 0.35, 0.14}
	colNode := tbmbmRGB{0.42, 0.26, 0.10}

	stripCol := tbmbmLerpRGB(colAmber, colHoney, 0.45*stripTone+0.35*fiberFBM+0.20*profVal)
	stripCol = tbmbmLerpRGB(stripCol, colVascular, (1.0-fineVascular)*0.22)
	stripCol = tbmbmLerpRGB(stripCol, colNode, nodeScar*0.40)

	// Crisp bevel shading along split-strip edges.
	rimShade := tbmbmSmoothstep(0.0, 0.45, profVal)
	stripCol.r *= 0.80 + 0.20*rimShade
	stripCol.g *= 0.78 + 0.22*rimShade
	stripCol.b *= 0.74 + 0.26*rimShade

	// Wear scuffs the glossy silica epidermis on raised crowns, exposing paler matte pith.
	scuffMask := tbmbmClamp01(tbmbmSmoothstep(0.42, 0.80, wearNoise) * opts.Wear * archVal * inStrip)
	pithCol := tbmbmRGB{0.82, 0.75, 0.58}
	stripCol = tbmbmLerpRGB(stripCol, pithCol, scuffMask*0.50)

	// Inter-strip shadow pockets and tuck-under occlusion.
	crevice := tbmbmClamp01(inStrip * (0.24 + 0.76*archVal))
	albedo := tbmbmLerpRGB(colGap, stripCol, tbmbmSmoothstep(0.03, 0.82, crevice))

	// Subtle glossy silica epidermis sheen on crowns, rougher in vascular streaks, scuffs, and gaps.
	roughness := tbmbmClamp01(0.86 - 0.50*inStrip*profVal*(0.45+0.55*archVal) + (1.0-fineVascular)*0.06 + scuffMask*0.38)

	return tbmbmSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: tbmbmClamp01(0.10 + 0.90*crevice),
	}
}

// tbmbmEvalCharred synthesizes a dark roasted smoked-bamboo vertical slatted panel
// with periodic raised culm nodes, dark-brown/espresso caramelized mottling, and
// a satin lacquered finish.
func tbmbmEvalCharred(u, v float64, opts tbmbmOptions) tbmbmSample {
	slats := 4 * opts.Repeat
	sf := float64(slats)
	seed := uint64(opts.Seed) ^ 0x6368617272656402

	// Subtle organic slat seam wander (strictly periodic).
	warpU := (tbmbmPeriodicFBM(u, v, slats, opts.Repeat*2, 2, seed+19) - 0.5) * 0.004
	pu := (u + warpU) * sf
	iu, fu := tbmbmFloorFrac(pu)
	xu := fu - 0.5

	slatID := tbmbmWrapInt(iu, slats)
	slatTone := tbmbmHash1D(uint64(slatID), seed+61)
	nodeOffset := tbmbmHash1D(uint64(slatID), seed+83)

	// Rounded split-culm vertical slat profile with tight dark vertical seam grooves.
	const halfW = 0.468
	prof := tbmbmStripProfile(xu, halfW, 0.58)
	inSlat := tbmbmSmoothstep(0.02, 0.14, prof)

	// Periodic raised culm nodes along V: double-ridge bamboo node collar flanking a tight nodal groove.
	nodesPerTile := float64(2 * opts.Repeat)
	nodePhase := v*nodesPerTile + nodeOffset
	_, nf := tbmbmFloorFrac(nodePhase)
	nd := nf - 0.5 // [-0.5, 0.5)

	ridge1 := math.Exp(-math.Pow((nd+0.024)/0.015, 2.0))
	ridge2 := math.Exp(-math.Pow((nd-0.024)/0.015, 2.0))
	nodeGroove := math.Exp(-math.Pow(nd/0.011, 2.0))
	nodeHalo := math.Exp(-math.Pow(nd/0.085, 2.0))
	nodeBump := (ridge1+ridge2)*0.16 - nodeGroove*0.085

	// Longitudinal bamboo vascular fibers + smoky caramelized torch-roast mottling.
	fiberGrain := tbmbmPeriodicFBM(u, v, slats*10, opts.Repeat*4, 3, seed+107)
	fineFibers := 0.5 + 0.5*math.Sin(2.0*math.Pi*(xu*18.0+slatTone*5.0))
	mottle := tbmbmPeriodicFBM(u, v, slats*2, opts.Repeat*3, 4, seed+149)
	charBlotch := tbmbmSmoothstep(0.32, 0.72, mottle)
	wearNoise := tbmbmPeriodicFBM(u, v, slats*4, opts.Repeat*4, 3, seed+191)

	height := tbmbmClamp01(prof*0.76 + inSlat*(nodeBump+(fiberGrain-0.5)*0.028+(fineFibers-0.5)*0.012))

	// Dark roasted espresso, caramelized chestnut-umber, and deep charred node/seam tones.
	colSeam := tbmbmRGB{0.03, 0.02, 0.015}
	colChar := tbmbmRGB{0.10, 0.06, 0.035}
	colEspresso := tbmbmRGB{0.21, 0.12, 0.065}
	colCaramel := tbmbmRGB{0.37, 0.21, 0.10}

	slatCol := tbmbmLerpRGB(colEspresso, colCaramel, 0.45*slatTone+0.35*fiberGrain+0.20*prof)
	// Caramelized smoky mottling darkens roasted zones.
	slatCol = tbmbmLerpRGB(slatCol, colChar, charBlotch*0.58)
	// Stronger carbonization around the raised culm node collar.
	slatCol = tbmbmLerpRGB(slatCol, colChar, nodeHalo*0.45+nodeGroove*0.35)
	// Subtle dark vascular streaks.
	slatCol = tbmbmLerpRGB(slatCol, colChar, (1.0-fineFibers)*0.16)

	// Wear scuffs satin lacquer on raised node ridges and slat crowns, revealing warm toasted tan wood.
	wearExposure := tbmbmClamp01((prof*0.65 + (ridge1+ridge2)*0.55) * tbmbmSmoothstep(0.40, 0.80, wearNoise) * opts.Wear * inSlat)
	toastedCol := tbmbmRGB{0.52, 0.35, 0.19}
	slatCol = tbmbmLerpRGB(slatCol, toastedCol, wearExposure*0.52)

	crevice := tbmbmClamp01(inSlat * (0.28 + 0.72*prof) * (1.0 - 0.30*nodeGroove))
	albedo := tbmbmLerpRGB(colSeam, slatCol, tbmbmSmoothstep(0.03, 0.80, crevice))

	// Satin lacquered finish (0.26..0.46 on intact internodes), rougher in seams, grooves, and scuffed wear.
	roughness := tbmbmClamp01(0.82 - 0.48*inSlat*prof + charBlotch*0.07 + nodeGroove*0.18 + wearExposure*0.34 + (fiberGrain-0.5)*0.05)

	return tbmbmSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: tbmbmClamp01(0.12 + 0.88*crevice),
	}
}

// tbmbmEvalReed synthesizes weathered sun-bleached parallel coastal reed stalks
// bound by horizontal twisted hemp twine lashings with rough matte organic fibers
// and deep stalk crevices.
func tbmbmEvalReed(u, v float64, opts tbmbmOptions) tbmbmSample {
	stalks := 6 * opts.Repeat
	stf := float64(stalks)
	seed := uint64(opts.Seed) ^ 0x7265656466656e03

	// Gentle organic horizontal sway along V (strictly periodic).
	sway := (tbmbmPeriodicFBM(u, v, stalks/2+1, opts.Repeat*2, 2, seed+11) - 0.5) * 0.008
	pu := (u + sway) * stf
	iu, fu := tbmbmFloorFrac(pu)
	xu := fu - 0.5

	stalkID := tbmbmWrapInt(iu, stalks)
	stalkTone := tbmbmHash1D(uint64(stalkID), seed+43)
	stalkWidthJitter := tbmbmHash1D(uint64(stalkID), seed+67)
	stalkJointPhase := tbmbmHash1D(uint64(stalkID), seed+89)

	// Natural variation in reed stalk thickness; leaves deep dark crevices between stalks.
	halfW := 0.39 + 0.085*stalkWidthJitter
	stalkProf := tbmbmRoundProfile(xu, halfW)
	inStalk := tbmbmSmoothstep(0.02, 0.14, stalkProf)

	// Fine longitudinal reed fluting and faint dry stalk nodes.
	reedFlute := 0.5 + 0.5*math.Sin(2.0*math.Pi*(xu*14.0+stalkTone*4.0))
	reedFibers := tbmbmPeriodicFBM(u, v, stalks*8, opts.Repeat*4, 3, seed+113)
	jointPos := math.Pow(0.5+0.5*math.Cos(2.0*math.Pi*(v*float64(opts.Repeat)+stalkJointPhase)), 30.0)
	wearNoise := tbmbmPeriodicFBM(u, v, stalks*2, opts.Repeat*4, 3, seed+157)

	reedHeight := tbmbmClamp01(stalkProf*0.72 + inStalk*((reedFibers-0.5)*0.045+(reedFlute-0.5)*0.022+jointPos*0.04))

	// Sun-bleached coastal reed palette: weathered straw, driftwood-tan, dry olive-ochre, deep crevices.
	colCrevice := tbmbmRGB{0.07, 0.055, 0.035}
	colDryOchre := tbmbmRGB{0.46, 0.39, 0.25}
	colSunStraw := tbmbmRGB{0.71, 0.64, 0.48}
	colSilverBleach := tbmbmRGB{0.70, 0.68, 0.62}

	reedCol := tbmbmLerpRGB(colDryOchre, colSunStraw, 0.45*stalkTone+0.35*reedFibers+0.20*stalkProf)
	reedCol = tbmbmLerpRGB(reedCol, colCrevice, (1.0-reedFlute)*0.14+jointPos*0.20)

	// Coastal salt-and-sun weathering bleaches stalks silver-grey and increases fibrous mottling.
	bleachMask := tbmbmClamp01((0.35 + 0.65*wearNoise) * (0.20 + 0.80*opts.Wear) * inStalk)
	reedCol = tbmbmLerpRGB(reedCol, colSilverBleach, bleachMask*0.48)

	reedCrevice := tbmbmClamp01(inStalk * (0.20 + 0.80*stalkProf))
	reedAlbedo := tbmbmLerpRGB(colCrevice, reedCol, tbmbmSmoothstep(0.03, 0.82, reedCrevice))
	reedRough := tbmbmClamp01(0.95 - 0.11*inStalk*stalkProf + (reedFibers-0.5)*0.06 + bleachMask*0.05)

	// Horizontal twisted hemp twine lashings binding the reed stalks.
	// Periodic along V with `repeat` double-cord lashing bands per tile.
	bands := float64(opts.Repeat)
	pv := v * bands
	_, fv := tbmbmFloorFrac(pv)
	// Place lashing centered at fv = 0.5 with subtle undulation over each stalk.
	twineCenter := 0.5 + 0.012*math.Sin(2.0*math.Pi*pu)
	dv := fv - twineCenter

	// Twin parallel twisted hemp cords per lashing band.
	const cordOffset = 0.030
	const cordHalfH = 0.026
	profCordA := tbmbmRoundProfile(dv-cordOffset, cordHalfH)
	profCordB := tbmbmRoundProfile(dv+cordOffset, cordHalfH)
	twineProf := profCordA
	cordLocalY := (dv - cordOffset) / cordHalfH
	cordSign := 1.0
	if profCordB > profCordA {
		twineProf = profCordB
		cordLocalY = (dv + cordOffset) / cordHalfH
		cordSign = -1.0
	}

	// Twine shadow halo cast onto the reeds just above and below the lashing.
	lashingShadow := math.Exp(-math.Pow(dv/0.078, 2.0))

	if twineProf > 0.01 {
		// 3-ply twisted hemp helical ridges along U (strictly periodic: integer frequency in u).
		twistFreq := float64(stalks * 2)
		twist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*twistFreq+cordSign*cordLocalY*0.65))
		twineFiber := tbmbmPeriodicFBM(u, v, stalks*10, opts.Repeat*12, 2, seed+211)

		// Twine arches up over each reed stalk and hugs slightly into valleys.
		twineBaseH := 0.72 + 0.12*stalkProf
		twineH := tbmbmClamp01(twineBaseH + twineProf*(0.15+0.07*twist+(twineFiber-0.5)*0.04))

		colTwineDark := tbmbmRGB{0.25, 0.18, 0.11}
		colTwineLight := tbmbmRGB{0.58, 0.46, 0.30}
		twineCol := tbmbmLerpRGB(colTwineDark, colTwineLight, 0.35+0.40*twist+0.25*twineFiber)
		// Sun-bleached twine fray under wear.
		twineCol = tbmbmLerpRGB(twineCol, colSilverBleach, opts.Wear*0.30*twineFiber)

		// Blend cleanly at cord boundary.
		mask := tbmbmSmoothstep(0.01, 0.22, twineProf)
		twineEdgeShade := 0.55 + 0.45*twineProf
		twineCol.r *= twineEdgeShade
		twineCol.g *= twineEdgeShade
		twineCol.b *= twineEdgeShade

		albedo := tbmbmLerpRGB(reedAlbedo, twineCol, mask)
		height := reedHeight*(1.0-mask) + twineH*mask
		rough := reedRough*(1.0-mask) + tbmbmClamp01(0.92-0.08*twist+(twineFiber-0.5)*0.06)*mask
		ao := tbmbmClamp01(reedCrevice*(1.0-mask) + (0.35+0.65*twineProf)*mask)
		return tbmbmSample{
			albedo:    albedo,
			height:    height,
			roughness: rough,
			creviceAO: tbmbmClamp01(0.10 + 0.90*ao),
		}
	}

	// Darken reed albedo and AO slightly immediately adjacent to the twine lashing.
	shadowMul := 1.0 - 0.32*lashingShadow
	reedAlbedo.r *= shadowMul
	reedAlbedo.g *= shadowMul
	reedAlbedo.b *= shadowMul
	ao := tbmbmClamp01((0.10 + 0.90*reedCrevice) * (1.0 - 0.26*lashingShadow))

	return tbmbmSample{
		albedo:    reedAlbedo,
		height:    reedHeight,
		roughness: reedRough,
		creviceAO: ao,
	}
}

// tbmbmApplyTint shifts the sample albedo toward the user-supplied hex color while
// preserving natural luminance contrast, crevices, and fiber shading.
func tbmbmApplyTint(base, tint tbmbmRGB) tbmbmRGB {
	lum := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLum := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLum > 1e-4 {
		// Preserve relative shadow/highlight modulation from the procedural surface.
		scale = (0.35 + 1.30*lum) / math.Max(0.25, tintLum)
	}
	tinted := tbmbmRGB{
		r: tbmbmClamp01(tint.r * scale),
		g: tbmbmClamp01(tint.g * scale),
		b: tbmbmClamp01(tint.b * scale),
	}
	return tbmbmLerpRGB(base, tinted, 0.65)
}

func tbmbmStripProfile(x, halfW, power float64) float64 {
	ax := math.Abs(x)
	if ax >= halfW {
		return 0.0
	}
	t := ax / halfW
	return math.Pow(1.0-t*t, power)
}

func tbmbmRoundProfile(x, halfW float64) float64 {
	ax := math.Abs(x)
	if ax >= halfW {
		return 0.0
	}
	t := ax / halfW
	return math.Sqrt(1.0 - t*t)
}

func tbmbmFloorFrac(x float64) (int, float64) {
	f := math.Floor(x)
	return int(f), x - f
}

func tbmbmWrapInt(v, period int) int {
	if period <= 0 {
		return 0
	}
	r := v % period
	if r < 0 {
		r += period
	}
	return r
}

func tbmbmClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func tbmbmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbmbmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tbmbmLerpRGB(a, b tbmbmRGB, t float64) tbmbmRGB {
	t = tbmbmClamp01(t)
	return tbmbmRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbmbmToByte(v float64) uint8 {
	v = tbmbmClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tbmbmSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tbmbmHash1D(id, seed uint64) float64 {
	h := tbmbmSplitMix64(id*0x9e3779b97f4a7c15 ^ seed)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tbmbmHash2D(ix, iy int, seed uint64) float64 {
	k := uint64(uint32(ix)) | (uint64(uint32(iy)) << 32)
	h := tbmbmSplitMix64(k ^ seed)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

// tbmbmPeriodicValueNoise evaluates tileable 2D value noise with integer periods (px, py) on [0,1)^2.
func tbmbmPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix, fx := tbmbmFloorFrac(gx)
	iy, fy := tbmbmFloorFrac(gy)

	x0 := tbmbmWrapInt(ix, px)
	x1 := tbmbmWrapInt(ix+1, px)
	y0 := tbmbmWrapInt(iy, py)
	y1 := tbmbmWrapInt(iy+1, py)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tbmbmHash2D(x0, y0, seed)
	n10 := tbmbmHash2D(x1, y0, seed)
	n01 := tbmbmHash2D(x0, y1, seed)
	n11 := tbmbmHash2D(x1, y1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

// tbmbmPeriodicFBM evaluates multi-octave tileable fractional Brownian motion.
func tbmbmPeriodicFBM(u, v float64, basePX, basePY, octaves int, seed uint64) float64 {
	if octaves < 1 {
		octaves = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := max(1, basePX)
	py := max(1, basePY)
	for o := 0; o < octaves; o++ {
		sum += amp * tbmbmPeriodicValueNoise(u, v, px, py, seed+uint64(o)*0x517cc1b727220a95)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tbmbmComputeSeamMAE(albedos []tbmbmRGB, w, h int) float64 {
	if w <= 1 || h <= 1 {
		return 0
	}
	total := 0.0
	count := 0.0
	// Horizontal wrap seam (x=0 vs x=w-1).
	for y := 0; y < h; y++ {
		a := albedos[y*w]
		b := albedos[y*w+(w-1)]
		total += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
		count++
	}
	// Vertical wrap seam (y=0 vs y=h-1).
	for x := 0; x < w; x++ {
		a := albedos[x]
		b := albedos[(h-1)*w+x]
		total += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
		count++
	}
	return total / count
}
