package texca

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
	tcrppDefaultSize   = 512
	tcrppMinSize       = 16
	tcrppMaxSize       = 4096
	tcrppDefaultRepeat = 2
	tcrppMinRepeat     = 1
	tcrppMaxRepeat     = 16
	tcrppDefaultWear   = 0.18
	tcrppMinWear       = 0.0
	tcrppMaxWear       = 1.0
	tcrppDefaultSeed   = int64(42)
	tcrppDefaultStyle  = tcrppStyleMedallion
)

type tcrppStyle string

const (
	tcrppStyleMedallion tcrppStyle = "medallion"
	tcrppStyleKilim     tcrppStyle = "kilim"
	tcrppStyleRunner    tcrppStyle = "royal-runner"
)

// tcrppVariant is the generator kiln gen tex carpetpersian ran before it was merged into carpet: these values draw what it drew, with the defaults and ranges it had.
var tcrppVariant = clikit.Variant{Command: &clikit.Command{Define: tcrppDefine, Out: clikit.OutMaps}, Values: []string{string(tcrppStyleMedallion), string(tcrppStyleKilim), string(tcrppStyleRunner)}}

type tcrppOptions struct {
	Style   tcrppStyle
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tcrppRGB
	Wear    float64
	Seed    int64
}

type tcrppReport struct {
	OutDir         string  `json:"outDir"`
	Albedo         string  `json:"albedo"`
	Normal         string  `json:"normal"`
	Roughness      string  `json:"roughness"`
	AO             string  `json:"ao"`
	Height         string  `json:"height"`
	Style          string  `json:"pattern"`
	Size           int     `json:"size,omitempty"`
	Resolution     [2]int  `json:"resolution"`
	Repeat         int     `json:"repeat"`
	Tint           string  `json:"tint,omitempty"`
	Wear           float64 `json:"wear"`
	Seed           int64   `json:"seed"`
	MeanHeight     float64 `json:"meanHeight"`
	MeanRoughness  float64 `json:"meanRoughness"`
	MeanAO         float64 `json:"meanAO"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	SeamMAE        float64 `json:"seamMAE"`
}

type tcrppResult struct {
	clikit.Result
	tcrppReport
}

type tcrppRGB struct {
	r, g, b float64
}

type tcrppSample struct {
	albedo    tcrppRGB
	height    float64
	roughness float64
	creviceAO float64
}

type tcrppMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
}

func tcrppDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tint     string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, "pattern", string(tcrppDefaultStyle), "carpet weave and motif `style` (medallion, kilim, royal-runner)")
	size := clikit.SizeVar(fs, tcrppDefaultSize, tcrppMinSize, tcrppMaxSize)
	fs.IntVar(&repeat, "repeat", tcrppDefaultRepeat, fmt.Sprintf("pattern `repeat` count per tile (%d..%d)", tcrppMinRepeat, tcrppMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional hex `color` override for primary carpet field (e.g. #8B1E24)")
	fs.Float64Var(&wear, "wear", tcrppDefaultWear, fmt.Sprintf("foot-traffic fading and pile `wear` intensity (%g..%g)", tcrppMinWear, tcrppMaxWear))
	fs.Int64Var(&seed, "seed", tcrppDefaultSeed, "deterministic integer `seed` for dye abrash, knot, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex carpet takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex carpet requires -o <folder or albedo.png>")
		}

		style, err := tcrppParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-pattern: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcrppMinRepeat || repeat > tcrppMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrppMinRepeat, tcrppMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tcrppMinWear || wear > tcrppMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tcrppMinWear, tcrppMaxWear, wear)
		}

		tintClean := strings.TrimSpace(tint)
		var hasTint bool
		var tintRGB tcrppRGB
		if tintClean != "" {
			parsed, normHex, err := tcrppParseHexColor(tintClean)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			tintClean = normHex
		}

		opts := tcrppOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tintClean,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := tcrppGenerateDir(outDir, opts)
		if err != nil {
			return err
		}

		doc := tcrppResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcarpet"},
			tcrppReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, pattern=%s, repeat=%d, wear=%.2f, height=%.4f, rough=%.4f, ao=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.MeanHeight, report.MeanRoughness, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrppParseStyle(s string) (tcrppStyle, error) {
	switch tcrppStyle(strings.ToLower(strings.TrimSpace(s))) {
	case tcrppStyleMedallion:
		return tcrppStyleMedallion, nil
	case tcrppStyleKilim:
		return tcrppStyleKilim, nil
	case tcrppStyleRunner:
		return tcrppStyleRunner, nil
	default:
		return "", fmt.Errorf("unknown style %q (want medallion, kilim, or royal-runner)", s)
	}
}

func tcrppParseHexColor(s string) (tcrppRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tcrppRGB{}, "", fmt.Errorf("invalid hex color %q (expected #RRGGBB or #RGB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcrppRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tcrppRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(raw), nil
}

func tcrppGenerateDir(outDir string, opts tcrppOptions) (tcrppReport, error) {
	if err := os.MkdirAll(clikit.MapDir(outDir), 0o755); err != nil {
		return tcrppReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(outDir), err)
	}

	maps, report := tcrppSynthesize(opts)
	report.OutDir = clikit.MapDir(outDir)
	report.Albedo = clikit.MapPath(outDir, "albedo")
	report.Normal = clikit.MapPath(outDir, "normal")
	report.Roughness = clikit.MapPath(outDir, "roughness")
	report.AO = clikit.MapPath(outDir, "ao")
	report.Height = clikit.MapPath(outDir, "height")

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
	for _, f := range files {
		if err := tcrppWritePNG(f.path, f.img); err != nil {
			return tcrppReport{}, err
		}
	}
	return report, nil
}

func tcrppWritePNG(path string, img *image.NRGBA) error {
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

func tcrppSynthesize(opts tcrppOptions) (tcrppMaps, tcrppReport) {
	w, h := opts.Width, opts.Height
	n := w * h

	heights := make([]float64, n)
	roughs := make([]float64, n)
	creviceAOs := make([]float64, n)
	albedos := make([]tcrppRGB, n)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := tcrppEvalStyle(u, v, opts)
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = tcrppClamp01(s.height)
			roughs[idx] = tcrppClamp01(s.roughness)
			creviceAOs[idx] = tcrppClamp01(s.creviceAO)
		}
	}

	rect := image.Rect(0, 0, w, h)
	maps := tcrppMaps{
		albedo:    image.NewNRGBA(rect),
		normal:    image.NewNRGBA(rect),
		roughness: image.NewNRGBA(rect),
		ao:        image.NewNRGBA(rect),
		height:    image.NewNRGBA(rect),
	}

	normalStrength := 2.4
	if opts.Style == tcrppStyleKilim {
		normalStrength = 3.0
	} else if opts.Style == tcrppStyleRunner {
		normalStrength = 2.2
	}

	var sumHeight, sumRough, sumAO, sumLum, sumLumSq float64
	aoRadii := []int{1, 3}
	if min(w, h) >= 256 {
		aoRadii = []int{1, 3, 6}
	}

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := row + x

			// Tangent-space normal via toroidal 3x3 Sobel filter.
			hTL := heights[ym*w+xm]
			hTC := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hML := heights[row+xm]
			hMR := heights[row+xp]
			hBL := heights[yp*w+xm]
			hBC := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := (hTR + 2*hMR + hBR) - (hTL + 2*hML + hBL)
			dy := (hBL + 2*hBC + hBR) - (hTL + 2*hTC + hTR)
			nx := -dx * normalStrength
			ny := -dy * normalStrength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Cavity/horizon ambient occlusion combined with weave crevice AO.
			hCenter := heights[idx]
			occ := 0.0
			for _, rad := range aoRadii {
				var ringSum float64
				ringSum += heights[((y-rad+h)%h)*w+x]
				ringSum += heights[((y+rad)%h)*w+x]
				ringSum += heights[row+(x-rad+w)%w]
				ringSum += heights[row+(x+rad)%w]
				ringSum += heights[((y-rad+h)%h)*w+(x-rad+w)%w]
				ringSum += heights[((y-rad+h)%h)*w+(x+rad)%w]
				ringSum += heights[((y+rad)%h)*w+(x-rad+w)%w]
				ringSum += heights[((y+rad)%h)*w+(x+rad)%w]
				diff := ringSum*0.125 - hCenter
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := tcrppClamp01(1.0 - occ*1.65)
			aoVal := tcrppClamp01(creviceAOs[idx] * (0.68 + 0.32*horizonAO))

			c := albedos[idx]
			r8 := tcrppFloatToU8(c.r)
			g8 := tcrppFloatToU8(c.g)
			b8 := tcrppFloatToU8(c.b)
			maps.albedo.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			maps.normal.SetNRGBA(x, y, color.NRGBA{
				R: tcrppFloatToU8(nx*0.5 + 0.5),
				G: tcrppFloatToU8(ny*0.5 + 0.5),
				B: tcrppFloatToU8(nz*0.5 + 0.5),
				A: 255,
			})

			rough8 := tcrppFloatToU8(roughs[idx])
			maps.roughness.SetNRGBA(x, y, color.NRGBA{R: rough8, G: rough8, B: rough8, A: 255})

			ao8 := tcrppFloatToU8(aoVal)
			maps.ao.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})

			h8 := tcrppFloatToU8(hCenter)
			maps.height.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			lum := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumHeight += hCenter
			sumRough += roughs[idx]
			sumAO += aoVal
			sumLum += lum
			sumLumSq += lum * lum
		}
	}

	invN := 1.0 / float64(n)
	meanLum := sumLum * invN
	variance := math.Max(0, sumLumSq*invN-meanLum*meanLum)

	// Measure seam MAE across opposite image boundaries.
	var seamErr float64
	for y := 0; y < h; y++ {
		a := albedos[y*w]
		b := albedos[y*w+(w-1)]
		seamErr += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
	}
	for x := 0; x < w; x++ {
		a := albedos[x]
		b := albedos[(h-1)*w+x]
		seamErr += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
	}
	seamMAE := seamErr / float64(3*(w+h))

	report := tcrppReport{
		Style:          string(opts.Style),
		Resolution:     [2]int{opts.Width, opts.Height},
		Repeat:         opts.Repeat,
		Tint:           opts.Tint,
		Wear:           opts.Wear,
		Seed:           opts.Seed,
		MeanHeight:     sumHeight * invN,
		MeanRoughness:  sumRough * invN,
		MeanAO:         sumAO * invN,
		MeanLuminance:  meanLum,
		ContrastStdDev: math.Sqrt(variance),
		SeamMAE:        seamMAE,
	}
	if w == h {
		report.Size = w
	}
	return maps, report
}

func tcrppEvalStyle(u, v float64, opts tcrppOptions) tcrppSample {
	u = tcrppFract(u)
	v = tcrppFract(v)
	switch opts.Style {
	case tcrppStyleKilim:
		return tcrppEvalKilim(u, v, opts)
	case tcrppStyleRunner:
		return tcrppEvalRunner(u, v, opts)
	default:
		return tcrppEvalMedallion(u, v, opts)
	}
}

// tcrppEvalMedallion evaluates a hand-knotted Persian medallion wool carpet:
// rich madder-red field, midnight-indigo layered scalloped diamond medallions,
// antique-gold & ivory framed guard borders, and fine wool-knot pile relief.
func tcrppEvalMedallion(u, v float64, opts tcrppOptions) tcrppSample {
	rep := float64(opts.Repeat)
	cu := tcrppFract(u * rep)
	cv := tcrppFract(v * rep)

	// Palette
	madderRed := tcrppRGB{0.47, 0.10, 0.11}
	deepCrimson := tcrppRGB{0.31, 0.06, 0.08}
	indigo := tcrppRGB{0.08, 0.13, 0.24}
	antiqueGold := tcrppRGB{0.76, 0.58, 0.26}
	warmIvory := tcrppRGB{0.87, 0.80, 0.65}
	emeraldTeal := tcrppRGB{0.11, 0.30, 0.27}

	if opts.HasTint {
		madderRed = tcrppLerpRGB(madderRed, opts.TintRGB, 0.78)
		deepCrimson = tcrppScaleRGB(madderRed, 0.65)
	}

	// Symmetric coordinates centered at (0.5, 0.5) -> dx, dy in [0, 0.5].
	dx := math.Abs(cu - 0.5)
	dy := math.Abs(cv - 0.5)
	edgeDist := 0.5 - math.Max(dx, dy) // 0 at cell border, 0.5 at center

	// Base field color with subtle abrash (natural hand-dyed wool banding)
	abrash := tcrppPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*8, 3, opts.Seed+101)
	col := tcrppLerpRGB(deepCrimson, madderRed, 0.45+0.55*abrash)
	motifHeight := 0.0
	isGoldAccent := false

	// Subtle floral vine lattice in the madder-red field
	vineA := math.Sin(cu*2*math.Pi*4.0) * math.Sin(cv*2*math.Pi*4.0)
	vineB := math.Cos((cu+cv)*2*math.Pi*4.0) * math.Cos((cu-cv)*2*math.Pi*4.0)
	if math.Abs(vineA) < 0.16 && math.Abs(vineB) > 0.32 {
		col = tcrppLerpRGB(col, antiqueGold, 0.42)
		motifHeight = 0.04
	} else if vineB > 0.72 {
		col = tcrppLerpRGB(col, emeraldTeal, 0.55)
		motifHeight = 0.03
	}

	// Corner spandrels (quarter medallions in indigo/gold)
	cx := math.Min(cu, 1.0-cu)
	cy := math.Min(cv, 1.0-cv)
	cornerL1 := cx + cy
	cornerAngle := math.Atan2(cy, cx)
	cornerScallop := 0.016 * math.Cos(8.0*cornerAngle)
	if cornerL1 < 0.28+cornerScallop {
		col = indigo
		motifHeight = 0.05
		if cornerL1 > 0.255+cornerScallop {
			col = warmIvory
			motifHeight = 0.08
		} else if cornerL1 < 0.17+0.5*cornerScallop {
			col = antiqueGold
			isGoldAccent = true
			motifHeight = 0.07
		}
	}

	// Central layered scalloped geometric diamond medallion
	angle := math.Atan2(dy, dx)
	scallop := 0.020 * math.Cos(12.0*angle)
	medDist := dx*1.12 + dy*0.92 + scallop
	if medDist < 0.34 {
		col = indigo
		motifHeight = 0.06
		if medDist > 0.312 {
			col = warmIvory
			motifHeight = 0.09
		} else if medDist > 0.275 {
			col = antiqueGold
			isGoldAccent = true
			motifHeight = 0.08
		} else if medDist < 0.22 {
			// Inner scalloped lotus chamber
			innerScallop := 0.014 * math.Cos(8.0*angle)
			if medDist+innerScallop < 0.195 {
				col = madderRed
				motifHeight = 0.05
			}
			if medDist+innerScallop < 0.145 {
				col = emeraldTeal
				motifHeight = 0.07
			}
			// 8-point central rosette star
			starR := math.Hypot(dx, dy)
			starPetal := 0.075 + 0.025*math.Cos(8.0*angle)
			if starR < starPetal {
				col = antiqueGold
				isGoldAccent = true
				motifHeight = 0.10
			}
			if starR < 0.032 {
				col = warmIvory
				motifHeight = 0.11
			}
		}
	}

	// Axial palmette pendants extending from medallion tips
	pendantV := math.Abs(dx)*2.1 + math.Abs(dy-0.38)*1.3
	pendantH := math.Abs(dy)*2.1 + math.Abs(dx-0.34)*1.3
	if pendantV < 0.085 || pendantH < 0.072 {
		col = indigo
		motifHeight = 0.06
		if pendantV < 0.05 || pendantH < 0.042 {
			col = antiqueGold
			isGoldAccent = true
			motifHeight = 0.08
		}
	}

	// Framed guard borders along cell perimeter
	if edgeDist < 0.115 {
		// Inner guard line
		if edgeDist >= 0.098 {
			col = warmIvory
			motifHeight = 0.07
		} else if edgeDist >= 0.084 {
			col = antiqueGold
			isGoldAccent = true
			motifHeight = 0.06
		} else if edgeDist >= 0.026 {
			// Main indigo floral-cartouche border band
			col = indigo
			motifHeight = 0.05
			borderPos := cu
			if dx > dy {
				borderPos = cv
			}
			cartouche := math.Abs(math.Sin(borderPos * math.Pi * 12.0))
			bandMid := math.Abs(edgeDist - 0.055)
			if bandMid < 0.019*cartouche {
				col = madderRed
				motifHeight = 0.07
				if bandMid < 0.008*cartouche {
					col = antiqueGold
					isGoldAccent = true
					motifHeight = 0.09
				}
			} else if bandMid > 0.022 {
				// Running bead trim
				bead := math.Cos(borderPos * 2 * math.Pi * 24.0)
				if bead > 0.25 {
					col = warmIvory
					motifHeight = 0.08
				}
			}
		} else if edgeDist >= 0.014 {
			col = antiqueGold
			isGoldAccent = true
			motifHeight = 0.06
		} else {
			col = deepCrimson
			motifHeight = 0.03
		}
	}

	// Fine hand-knotted wool pile micro-texture (strictly periodic integer knot grid)
	knotFreq := opts.Repeat * 64
	ku := u * float64(knotFreq)
	kv := v * float64(knotFreq)
	kix := int(math.Floor(ku)) % knotFreq
	kiy := int(math.Floor(kv)) % knotFreq
	kfx := ku - math.Floor(ku) - 0.5
	kfy := kv - math.Floor(kv) - 0.5

	// Knot tuft dome profile
	tuftR2 := kfx*kfx*3.6 + kfy*kfy*4.4
	tuftDome := tcrppClamp01(1.0 - tuftR2)
	knotHash := tcrppHash2D(kix, kiy, opts.Seed+211)
	knotVar := (knotHash - 0.5) * 0.14
	fiberNoise := tcrppPeriodicFBM(u, v, opts.Repeat*32, opts.Repeat*32, 2, opts.Seed+307)

	pileHeight := 0.42 + 0.34*tuftDome + motifHeight + knotVar*0.45 + (fiberNoise-0.5)*0.08
	creviceAO := 0.58 + 0.42*math.Sqrt(tuftDome)

	// Matte fibrous wool roughness
	rough := 0.85 + 0.08*(1.0-tuftDome) + (fiberNoise-0.5)*0.06
	if isGoldAccent {
		rough -= 0.08 // subtle silk/lurex sheen on antique gold accents
	}

	// Natural tuft shading variation
	col = tcrppScaleRGB(col, 0.90+0.16*tuftDome+knotVar*0.35)

	// Apply foot-traffic wear
	col, pileHeight, rough, creviceAO = tcrppApplyWear(u, v, opts, col, pileHeight, rough, creviceAO, 1.0)

	return tcrppSample{
		albedo:    tcrppClampRGB(col),
		height:    tcrppClamp01(pileHeight),
		roughness: tcrppClamp01(rough),
		creviceAO: tcrppClamp01(creviceAO),
	}
}

// tcrppEvalKilim evaluates a flat-woven tribal kilim rug:
// terracotta, ivory, turquoise and charcoal stepped zigzag diamonds,
// sawtooth border stripes, and crisp weft-ribbed flat-weave relief.
func tcrppEvalKilim(u, v float64, opts tcrppOptions) tcrppSample {
	rep := float64(opts.Repeat)
	cu := tcrppFract(u * rep)
	cv := tcrppFract(v * rep)

	// Palette
	terracotta := tcrppRGB{0.72, 0.29, 0.18}
	ivory := tcrppRGB{0.89, 0.84, 0.74}
	turquoise := tcrppRGB{0.16, 0.48, 0.47}
	charcoal := tcrppRGB{0.14, 0.15, 0.17}
	saffron := tcrppRGB{0.82, 0.58, 0.22}

	if opts.HasTint {
		terracotta = tcrppLerpRGB(terracotta, opts.TintRGB, 0.78)
	}

	// Quantize pattern coordinates onto a kilim weft-step grid for authentic stepped diagonals
	stepX := 24.0
	stepY := 32.0
	qu := (math.Floor(cu*stepX) + 0.5) / stepX
	qv := (math.Floor(cv*stepY) + 0.5) / stepY

	// Track color-region ID to synthesize slit-tapestry micro-grooves at vertical transitions
	col, regionID := tcrppKilimPattern(qu, qv, terracotta, ivory, turquoise, charcoal, saffron)
	// Check horizontal neighbor step for slit-weave seam
	quNext := tcrppFract(qu + 1.0/stepX)
	_, regionNext := tcrppKilimPattern(quNext, qv, terracotta, ivory, turquoise, charcoal, saffron)

	slitGroove := 0.0
	if regionID != regionNext {
		localStepX := tcrppFract(cu * stepX)
		if localStepX > 0.84 {
			slitGroove = (localStepX - 0.84) / 0.16
		}
	}

	// Subtle natural dye variation across weft threads
	weftBand := tcrppPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*24, 2, opts.Seed+409)
	col = tcrppScaleRGB(col, 0.92+0.15*weftBand)

	// Crisp flat-woven weft-ribbed weave relief (strong horizontal weft ridges + warp tuck)
	weftFreq := opts.Repeat * 48
	warpFreq := opts.Repeat * 24
	weftPhase := v * float64(weftFreq) * 2.0 * math.Pi
	warpPhase := u * float64(warpFreq) * 2.0 * math.Pi

	// Interlocking plain-weave alternation
	weftIdx := int(math.Floor(v*float64(weftFreq))) % weftFreq
	warpIdx := int(math.Floor(u*float64(warpFreq))) % warpFreq
	phaseShift := 0.0
	if weftIdx%2 == 1 {
		phaseShift = math.Pi
	}

	weftRib := 0.5 + 0.5*math.Sin(weftPhase)
	warpUndulation := 0.5 + 0.5*math.Cos(warpPhase+phaseShift)
	threadHash := tcrppHash2D(warpIdx, weftIdx, opts.Seed+503)

	// Weft-faced flat weave: horizontal weft dominates relief
	weaveHeight := 0.34 + 0.38*math.Pow(weftRib, 0.75) + 0.12*warpUndulation + (threadHash-0.5)*0.06
	weaveHeight -= slitGroove * 0.22

	creviceAO := 0.52 + 0.38*weftRib + 0.10*warpUndulation - slitGroove*0.32
	rough := 0.80 + 0.12*(1.0-weftRib) + (threadHash-0.5)*0.05

	col = tcrppScaleRGB(col, 0.86+0.18*weftRib-0.12*slitGroove)

	col, weaveHeight, rough, creviceAO = tcrppApplyWear(u, v, opts, col, weaveHeight, rough, creviceAO, 0.85)

	return tcrppSample{
		albedo:    tcrppClampRGB(col),
		height:    tcrppClamp01(weaveHeight),
		roughness: tcrppClamp01(rough),
		creviceAO: tcrppClamp01(creviceAO),
	}
}

func tcrppKilimPattern(qu, qv float64, terracotta, ivory, turquoise, charcoal, saffron tcrppRGB) (tcrppRGB, int) {
	// Horizontal sawtooth border stripes near top/bottom of each repeat
	dvEdge := math.Min(qv, 1.0-qv)
	saw := math.Abs(tcrppFract(qu*6.0)*2.0 - 1.0) // 0..1 triangle wave

	if dvEdge < 0.045 {
		return charcoal, 1
	}
	if dvEdge < 0.095+0.035*saw {
		return ivory, 2
	}
	if dvEdge < 0.145+0.035*saw {
		if dvEdge < 0.12+0.035*saw {
			return turquoise, 3
		}
		return charcoal, 1
	}

	// Main field: stepped zigzag diamonds (nested lozenges)
	dx := math.Abs(qu - 0.5)
	dy := math.Abs(qv - 0.5)
	diamond := dx*1.15 + dy*1.35

	// Secondary half-diamonds at horizontal edges for seamless interlocking
	dxSide := math.Min(qu, 1.0-qu)
	sideDiamond := dxSide*1.15 + dy*1.35

	// Primary central stepped diamond
	if diamond < 0.36 {
		if diamond > 0.305 {
			return charcoal, 1
		}
		if diamond > 0.245 {
			return ivory, 2
		}
		if diamond > 0.165 {
			return turquoise, 3
		}
		if diamond > 0.105 {
			return saffron, 4
		}
		return charcoal, 1
	}

	// Interlocking side diamonds
	if sideDiamond < 0.24 {
		if sideDiamond > 0.19 {
			return ivory, 2
		}
		if sideDiamond > 0.11 {
			return turquoise, 3
		}
		return saffron, 4
	}

	// Zigzag chevron accents in terracotta field
	zig := math.Abs(tcrppFract(qu*4.0+0.25)*2.0 - 1.0)
	if math.Abs(dy-0.28-0.05*zig) < 0.028 {
		return ivory, 2
	}
	return terracotta, 5
}

// tcrppEvalRunner evaluates a regal burgundy-and-gold palace hallway runner carpet:
// repeating floral/arabesque crest motifs along the center field and double ornate
// braided border bands with directional hallway foot-traffic wear.
func tcrppEvalRunner(u, v float64, opts tcrppOptions) tcrppSample {
	rep := float64(opts.Repeat)
	// Runner borders run along V (corridor length); across U we keep symmetry with optional repeat.
	cu := tcrppFract(u)
	cv := tcrppFract(v * rep)

	// Palette
	burgundy := tcrppRGB{0.38, 0.06, 0.11}
	deepWine := tcrppRGB{0.22, 0.03, 0.06}
	royalGold := tcrppRGB{0.83, 0.64, 0.26}
	brightGold := tcrppRGB{0.92, 0.78, 0.42}
	creamSilk := tcrppRGB{0.92, 0.87, 0.76}
	royalNavy := tcrppRGB{0.10, 0.13, 0.22}

	if opts.HasTint {
		burgundy = tcrppLerpRGB(burgundy, opts.TintRGB, 0.78)
		deepWine = tcrppScaleRGB(burgundy, 0.58)
	}

	// Symmetric distance from runner centerline (0 at center, 0.5 at outer edge)
	dx := math.Abs(cu - 0.5)
	dy := math.Abs(cv - 0.5)

	abrash := tcrppPeriodicFBM(u, v, 4, opts.Repeat*6, 3, opts.Seed+607)
	col := tcrppLerpRGB(deepWine, burgundy, 0.40+0.60*abrash)
	motifHeight := 0.0
	isGoldThread := false

	// Outer selvedge & double ornate braided border bands (dx in [0.31, 0.50])
	if dx >= 0.475 {
		// Dark burgundy selvedge edge
		col = deepWine
		motifHeight = 0.02
	} else if dx >= 0.455 {
		// Outer gold pinstripe guard
		col = royalGold
		isGoldThread = true
		motifHeight = 0.07
	} else if dx >= 0.395 {
		// Outer ornate braided guilloche border band
		bandT := (dx - 0.395) / 0.060 // 0..1 across band
		col = royalNavy
		motifHeight = 0.04
		phase := cv * 2.0 * math.Pi * 4.0
		strandA := 0.5 + 0.32*math.Sin(phase)
		strandB := 0.5 - 0.32*math.Sin(phase)
		dA := math.Abs(bandT - strandA)
		dB := math.Abs(bandT - strandB)
		if dA < 0.15 || dB < 0.15 {
			col = royalGold
			isGoldThread = true
			motifHeight = 0.11
			if dA < 0.06 || dB < 0.06 {
				col = brightGold
				motifHeight = 0.13
			}
		} else if math.Abs(bandT-0.5) < 0.12 && math.Cos(phase*2.0) > 0.3 {
			col = creamSilk
			isGoldThread = true
			motifHeight = 0.08
		}
	} else if dx >= 0.378 {
		// Cream-and-gold divider guard
		col = creamSilk
		isGoldThread = true
		motifHeight = 0.08
	} else if dx >= 0.330 {
		// Inner braided rope & laurel border band
		bandT := (dx - 0.330) / 0.048
		col = deepWine
		motifHeight = 0.04
		phase := cv * 2.0 * math.Pi * 6.0
		twist := 0.5 + 0.30*math.Sin(phase)
		if math.Abs(bandT-twist) < 0.18 {
			col = royalGold
			isGoldThread = true
			motifHeight = 0.10
		} else if math.Abs(bandT-(1.0-twist)) < 0.14 {
			col = creamSilk
			isGoldThread = true
			motifHeight = 0.08
		}
	} else if dx >= 0.314 {
		// Innermost gold pinstripe
		col = royalGold
		isGoldThread = true
		motifHeight = 0.07
	} else {
		// Center field (dx < 0.314): continuous gold ogee filigree trellis + royal arabesque crests
		// Ogee lattice
		ogeeWave := 0.155 + 0.115*math.Cos(cv*2.0*math.Pi)
		if math.Abs(dx-ogeeWave) < 0.014 {
			col = royalGold
			isGoldThread = true
			motifHeight = 0.08
		} else if math.Abs(dx-ogeeWave) < 0.022 {
			col = deepWine
			motifHeight = 0.03
		}

		// Central repeating royal arabesque / floral crest medallion
		crestX := dx * 2.2
		crestY := dy * 1.45
		angle := math.Atan2(crestY, crestX)
		r := math.Hypot(crestX, crestY)
		lobe := 0.34 + 0.075*math.Cos(6.0*angle) + 0.035*math.Cos(12.0*angle)

		if r < lobe {
			col = deepWine
			motifHeight = 0.05
			if r > lobe-0.055 {
				col = royalGold
				isGoldThread = true
				motifHeight = 0.11
			} else if r > lobe-0.085 {
				col = creamSilk
				isGoldThread = true
				motifHeight = 0.09
			} else if r < 0.21+0.045*math.Cos(8.0*angle) {
				// Inner royal fleur-de-lis / rosette crest
				col = royalGold
				isGoldThread = true
				motifHeight = 0.12
				if r < 0.11+0.025*math.Cos(4.0*angle) {
					col = burgundy
					isGoldThread = false
					motifHeight = 0.07
				}
				if r < 0.055 {
					col = brightGold
					isGoldThread = true
					motifHeight = 0.13
				}
			}
		}

		// Connecting fleur-de-lis finial at cv = 0 / 1 seam
		seamY := math.Min(cv, 1.0-cv) * 1.6
		finialR := math.Hypot(dx*2.6, seamY)
		finialLobe := 0.14 + 0.04*math.Cos(4.0*math.Atan2(seamY, dx*2.6))
		if finialR < finialLobe {
			col = royalGold
			isGoldThread = true
			motifHeight = 0.10
			if finialR < 0.06 {
				col = creamSilk
				motifHeight = 0.11
			}
		}
	}

	// Plush fine cut-pile velvet-wool texture
	pileFreqU := 128
	pileFreqV := opts.Repeat * 64
	pu := u * float64(pileFreqU)
	pv := v * float64(pileFreqV)
	pix := int(math.Floor(pu)) % pileFreqU
	piy := int(math.Floor(pv)) % pileFreqV
	pfx := pu - math.Floor(pu) - 0.5
	pfy := pv - math.Floor(pv) - 0.5

	tuft := tcrppClamp01(1.0 - (pfx*pfx*3.2 + pfy*pfy*3.2))
	pileHash := tcrppHash2D(pix, piy, opts.Seed+709)
	napNoise := tcrppPeriodicFBM(u, v, 16, opts.Repeat*16, 2, opts.Seed+811)

	height := 0.44 + 0.28*tuft + motifHeight + (pileHash-0.5)*0.07 + (napNoise-0.5)*0.05
	creviceAO := 0.64 + 0.36*math.Sqrt(tuft)

	rough := 0.82 + 0.08*(1.0-tuft) + (napNoise-0.5)*0.05
	if isGoldThread {
		// Burnished gold brocade thread has distinct satin sheen
		rough = 0.54 + 0.10*(1.0-tuft) + (napNoise-0.5)*0.04
	}

	col = tcrppScaleRGB(col, 0.91+0.14*tuft+(pileHash-0.5)*0.08)

	// Hallway runner wear concentrates along the center walking lane
	laneWeight := 0.35 + 0.95*math.Exp(-dx*dx*18.0)
	col, height, rough, creviceAO = tcrppApplyWear(u, v, opts, col, height, rough, creviceAO, laneWeight)

	return tcrppSample{
		albedo:    tcrppClampRGB(col),
		height:    tcrppClamp01(height),
		roughness: tcrppClamp01(rough),
		creviceAO: tcrppClamp01(creviceAO),
	}
}

// tcrppApplyWear blends foot-traffic fading, pile flattening, fiber fraying,
// and dusty crevice lightening in a strictly periodic way.
func tcrppApplyWear(u, v float64, opts tcrppOptions, col tcrppRGB, height, rough, ao, spatialWeight float64) (tcrppRGB, float64, float64, float64) {
	if opts.Wear <= 0 {
		return col, height, rough, ao
	}
	patch := tcrppPeriodicFBM(u, v, 4, 4, 3, opts.Seed+919)
	scuff := tcrppPeriodicFBM(u, v, 16, 16, 2, opts.Seed+1021)
	localWear := tcrppClamp01(opts.Wear * spatialWeight * (0.45 + 0.85*patch) * (0.75 + 0.45*scuff))

	// Fade dye toward warm dusty wool / exposed cotton warp foundation
	lum := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
	faded := tcrppRGB{
		r: lum*0.86 + 0.16,
		g: lum*0.83 + 0.14,
		b: lum*0.76 + 0.11,
	}
	col = tcrppLerpRGB(col, faded, localWear*0.62)

	// Flatten pile relief and slightly increase diffuse roughness from frayed fibers
	height = tcrppLerp(height, 0.42, localWear*0.52)
	rough = tcrppClamp01(rough + localWear*0.12)
	ao = tcrppLerp(ao, 0.84, localWear*0.30)
	return col, height, rough, ao
}

// tcrppPeriodicFBM computes strictly toroidal value noise fBm over [0,1)^2
// using integer lattice frequencies freqX, freqY.
func tcrppPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := freqX
	fy := freqY
	for i := 0; i < octaves; i++ {
		sum += amp * tcrppPeriodicValueNoise(u, v, fx, fy, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcrppPeriodicValueNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := tcrppFract(u) * float64(freqX)
	y := tcrppFract(v) * float64(freqY)
	x0 := int(math.Floor(x)) % freqX
	y0 := int(math.Floor(y)) % freqY
	x1 := (x0 + 1) % freqX
	y1 := (y0 + 1) % freqY
	tx := tcrppSmoothstep(x - math.Floor(x))
	ty := tcrppSmoothstep(y - math.Floor(y))

	v00 := tcrppHash2D(x0, y0, seed)
	v10 := tcrppHash2D(x1, y0, seed)
	v01 := tcrppHash2D(x0, y1, seed)
	v11 := tcrppHash2D(x1, y1, seed)

	a := tcrppLerp(v00, v10, tx)
	b := tcrppLerp(v01, v11, tx)
	return tcrppLerp(a, b, ty)
}

func tcrppHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrppFract(x float64) float64 {
	f := x - math.Floor(x)
	if f < 0 {
		f += 1.0
	}
	if f >= 1.0 {
		f = 0.0
	}
	return f
}

func tcrppSmoothstep(t float64) float64 {
	return t * t * (3.0 - 2.0*t)
}

func tcrppLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrppClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tcrppLerpRGB(a, b tcrppRGB, t float64) tcrppRGB {
	return tcrppRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrppScaleRGB(c tcrppRGB, s float64) tcrppRGB {
	return tcrppRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tcrppClampRGB(c tcrppRGB) tcrppRGB {
	return tcrppRGB{
		r: tcrppClamp01(c.r),
		g: tcrppClamp01(c.g),
		b: tcrppClamp01(c.b),
	}
}

func tcrppFloatToU8(v float64) uint8 {
	v = tcrppClamp01(v)
	return uint8(math.Round(v * 255.0))
}
