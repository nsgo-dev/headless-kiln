package texco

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
	"strings"
)

const (
	tcprpDefaultSize   = 512
	tcprpMinSize       = 16
	tcprpMaxSize       = 4096
	tcprpDefaultRepeat = 4
	tcprpMinRepeat     = 1
	tcprpMaxRepeat     = 32
	tcprpDefaultWear   = 0.45
	tcprpDefaultSeed   = int64(42)
)

var tcprpStyles = []string{"roof", "riveted", "statue"}
var tcprpTints = []string{"verdigris", "copper", "bronze", "brass", "antique"}

var TexcopperpatinaCommand = &clikit.Command{
	Name:    "texcopperpatina",
	Summary: "Synthesize seamless procedural oxidized verdigris copper, riveted boiler plate, and patinated statue bronze PBR textures (albedo, normal, roughness, ao, height)",
	Define:  tcprpDefine,
}

type tcprpResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcprpOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcprpMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tcprpRGB struct {
	r, g, b float64
}

type tcprpPalette struct {
	metalBright tcprpRGB
	metalMid    tcprpRGB
	metalDark   tcprpRGB
	oxide       tcprpRGB
	patinaMid   tcprpRGB
	patinaLight tcprpRGB
	seam        tcprpRGB
}

type tcprpVoronoiSample struct {
	f1       float64
	f2       float64
	edgeDist float64
	cellTone float64
	cellHash float64
	dx       float64
	dy       float64
}

type tcprpOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func tcprpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&style, "style", "roof", "copper patina surface `style` ("+strings.Join(tcprpStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcprpDefaultSize, tcprpMinSize, tcprpMaxSize)
	fs.IntVar(&repeat, "repeat", tcprpDefaultRepeat, fmt.Sprintf("panel, plate, or casting pattern `repeats` per tile (%d..%d)", tcprpMinRepeat, tcprpMaxRepeat))
	fs.StringVar(&tint, "tint", "verdigris", "metal alloy and patina `tint` ("+strings.Join(tcprpTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tcprpDefaultWear, "verdigris oxidation and patina buildup `wear` (0..1)")
	fs.Int64Var(&seed, "seed", tcprpDefaultSeed, "deterministic integer `seed` for oxidation streaks, hammering, and patina")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex copperpatina takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex copperpatina requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tcprpIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcprpStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tcprpIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tcprpTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcprpMinRepeat || repeat > tcprpMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcprpMinRepeat, tcprpMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tcprpOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tcprpSynthesize(opts)
		paths := tcprpResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tcprpWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcprpResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcopperpatina"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcprpResolvePaths(outPrefix string) tcprpOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcprpOutputPaths{
			albedo:    filepath.Join(outPrefix, "albedo.png"),
			normal:    filepath.Join(outPrefix, "normal.png"),
			roughness: filepath.Join(outPrefix, "roughness.png"),
			ao:        filepath.Join(outPrefix, "ao.png"),
			height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tcprpOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcprpIsValidStyle(s string) bool {
	for _, v := range tcprpStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tcprpIsValidTint(t string) bool {
	for _, v := range tcprpTints {
		if t == v {
			return true
		}
	}
	return false
}

func tcprpPaletteForTint(tint string) tcprpPalette {
	switch tint {
	case "copper":
		return tcprpPalette{
			metalBright: tcprpRGB{0.88, 0.52, 0.34},
			metalMid:    tcprpRGB{0.72, 0.37, 0.22},
			metalDark:   tcprpRGB{0.44, 0.21, 0.13},
			oxide:       tcprpRGB{0.26, 0.14, 0.10},
			patinaMid:   tcprpRGB{0.28, 0.62, 0.54},
			patinaLight: tcprpRGB{0.52, 0.80, 0.72},
			seam:        tcprpRGB{0.14, 0.10, 0.08},
		}
	case "bronze":
		return tcprpPalette{
			metalBright: tcprpRGB{0.68, 0.52, 0.30},
			metalMid:    tcprpRGB{0.46, 0.34, 0.20},
			metalDark:   tcprpRGB{0.26, 0.19, 0.12},
			oxide:       tcprpRGB{0.18, 0.15, 0.11},
			patinaMid:   tcprpRGB{0.22, 0.56, 0.50},
			patinaLight: tcprpRGB{0.44, 0.76, 0.69},
			seam:        tcprpRGB{0.10, 0.11, 0.09},
		}
	case "brass":
		return tcprpPalette{
			metalBright: tcprpRGB{0.84, 0.69, 0.34},
			metalMid:    tcprpRGB{0.64, 0.50, 0.22},
			metalDark:   tcprpRGB{0.38, 0.29, 0.13},
			oxide:       tcprpRGB{0.25, 0.22, 0.12},
			patinaMid:   tcprpRGB{0.31, 0.58, 0.48},
			patinaLight: tcprpRGB{0.54, 0.76, 0.65},
			seam:        tcprpRGB{0.13, 0.11, 0.07},
		}
	case "antique":
		return tcprpPalette{
			metalBright: tcprpRGB{0.48, 0.36, 0.24},
			metalMid:    tcprpRGB{0.31, 0.23, 0.16},
			metalDark:   tcprpRGB{0.17, 0.13, 0.09},
			oxide:       tcprpRGB{0.12, 0.11, 0.09},
			patinaMid:   tcprpRGB{0.20, 0.45, 0.41},
			patinaLight: tcprpRGB{0.36, 0.62, 0.57},
			seam:        tcprpRGB{0.07, 0.07, 0.06},
		}
	default: // verdigris
		return tcprpPalette{
			metalBright: tcprpRGB{0.78, 0.46, 0.30},
			metalMid:    tcprpRGB{0.58, 0.33, 0.21},
			metalDark:   tcprpRGB{0.34, 0.19, 0.13},
			oxide:       tcprpRGB{0.22, 0.15, 0.12},
			patinaMid:   tcprpRGB{0.24, 0.60, 0.54},
			patinaLight: tcprpRGB{0.48, 0.81, 0.74},
			seam:        tcprpRGB{0.11, 0.11, 0.10},
		}
	}
}

func tcprpSynthesize(opts tcprpOptions) tcprpMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tcprpRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	pal := tcprpPaletteForTint(opts.Tint)

	switch opts.Style {
	case "riveted":
		tcprpSynthesizeRiveted(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	case "statue":
		tcprpSynthesizeStatue(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	default:
		tcprpSynthesizeRoof(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 3.2
	switch opts.Style {
	case "riveted":
		normalStrength = 3.8
	case "statue":
		normalStrength = 3.6
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := normalStrength * (float64(w) / 512.0)
	if gradScaleX < 0.90 {
		gradScaleX = 0.90
	}
	gradScaleY := normalStrength * (float64(h) / 512.0)
	if gradScaleY < 0.90 {
		gradScaleY = 0.90
	}

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			// Periodic Sobel finite differences for strictly seamless normal map.
			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcprpToByte(nx*0.5 + 0.5),
				G: tcprpToByte(ny*0.5 + 0.5),
				B: tcprpToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tcprpClamp01((localMean - hC) * 2.8)
			ao := tcprpClamp01(1.0 - cavityBuf[idx]*0.64 - crevice*0.28)
			aoByte := tcprpToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += ao

			hByte := tcprpToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tcprpClamp01(roughBuf[idx])
			rByte := tcprpToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tcprpClamp01(c.r)
			gC := tcprpClamp01(c.g)
			bC := tcprpClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcprpToByte(rC),
				G: tcprpToByte(gC),
				B: tcprpToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tcprpSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tcprpMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tcprpSynthesizeRoof generates standing-seam oxidized architectural roof copper sheets
// with raised double-folded vertical ribs, staggered horizontal lap cross-seams, subtle
// sheet oil-canning, rainwater runoff drips, and wear-driven verdigris patina.
func tcprpSynthesizeRoof(
	opts tcprpOptions,
	pal tcprpPalette,
	heights []float64,
	albedoBuf []tcprpRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	seedU := uint64(opts.Seed)
	cols := opts.Repeat
	colsF := float64(cols)
	crossRows := opts.Repeat / 2
	if crossRows < 1 {
		crossRows = 1
	}
	crossRowsF := float64(crossRows)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			// Column coordinates shifted by 0.5 so standing seams sit away from u=0/1 edges.
			gx := u*colsF + 0.5
			col := ((int(math.Floor(gx)) % cols) + cols) % cols
			fx := gx - math.Floor(gx)

			// Distance from nearest standing seam border in [0, 0.5].
			seamDist := math.Min(fx, 1.0-fx)

			// Per-column staggered horizontal lock-seam phase.
			colPhase := tcprpHash1(uint64(col), seedU^0x11a7)
			gy := v*crossRowsF + colPhase
			row := ((int(math.Floor(gy)) % crossRows) + crossRows) % crossRows
			fy := gy - math.Floor(gy)

			panelTone := tcprpHash2(uint64(col), uint64(row), seedU^0x22b9)
			panelOxBias := (tcprpHash2(uint64(col), uint64(row), seedU^0x33cb) - 0.5) * 0.16

			// Standing seam geometry: raised folded rib with central crimp crease and flanking shadow groove.
			ribHalfW := 0.058
			ribProfile := 1.0 - tcprpSmoothstep(ribHalfW*0.42, ribHalfW, seamDist)
			ribCrown := 1.0 - tcprpSmoothstep(0.0, ribHalfW*0.32, seamDist)
			crimpLine := 1.0 - tcprpSmoothstep(0.004, 0.015, seamDist)
			ribGroove := tcprpSmoothstep(ribHalfW*0.78, ribHalfW*1.12, seamDist) *
				(1.0 - tcprpSmoothstep(ribHalfW*1.12, ribHalfW*1.75, seamDist))

			// Horizontal overlapping lap cross-seam (upper sheet overlaps lower sheet).
			lapLine := 1.0 - tcprpSmoothstep(0.008, 0.032, fy)
			lapShadow := tcprpSmoothstep(0.018, 0.045, fy) * (1.0 - tcprpSmoothstep(0.045, 0.11, fy))
			lapStep := (1.0 - tcprpSmoothstep(0.0, 0.045, fy)) * (1.0 - ribProfile)

			// Subtle sheet oil-canning waviness and vertical rolling-mill brushed micro-grain.
			oilCan := tcprpPeriodicFBMAniso(u, v, cols*2, crossRows*2, 2, seedU^0x44dd)
			brush := tcprpPeriodicFBMAniso(u, v, cols*18, crossRows*3, 3, seedU^0x55ef)
			microPit := tcprpPeriodicFBM(u, v, opts.Repeat*12, 3, seedU^0x6601)

			// Rainwater runoff streaks flowing vertically down the copper sheets.
			streakField := tcprpPeriodicFBMAniso(u, v, cols*10, crossRows*2, 4, seedU^0x7713)
			cloudPatina := tcprpPeriodicFBM(u, v, opts.Repeat*3, 4, seedU^0x8825)
			crustNoise := tcprpPeriodicFBM(u, v, opts.Repeat*9, 3, seedU^0x9937)

			// Oxidation pools strongly in seam grooves, below horizontal laps, and along drip streaks.
			rainTrap := tcprpClamp01(ribGroove*0.85 + lapShadow*0.90 + lapLine*0.55)
			dripMask := tcprpSmoothstep(0.36, 0.78, streakField) * (0.45 + 0.55*tcprpSmoothstep(0.0, 0.45, 1.0-fy))
			patinaField := 0.44*cloudPatina + 0.34*dripMask + 0.22*crustNoise + rainTrap*0.36 + panelOxBias

			// Wear controls verdigris spread from sparse seam traces (wear=0) to full turquoise roof (wear=1).
			patinaThresh := tcprpLerp(1.06, 0.14, opts.Wear)
			patinaMask := tcprpSmoothstep(patinaThresh-0.22, patinaThresh+0.24, patinaField)
			if opts.Wear <= 0.001 {
				patinaMask = 0
			} else {
				patinaMask = tcprpClamp01(patinaMask * (0.25 + 0.85*opts.Wear))
			}

			// Intermediate dark cuprite brown oxide halo around verdigris edges.
			oxideHalo := tcprpSmoothstep(patinaThresh-0.40, patinaThresh-0.05, patinaField) * (1.0 - patinaMask*0.7) * (0.30 + 0.70*opts.Wear)
			oxideHalo = tcprpClamp01(oxideHalo)

			// Heightfield: flat sheet + oil-canning + lap step + tall standing rib + verdigris crust micro-bump.
			sheetH := 0.38 + 0.05*(oilCan-0.5) + 0.015*(brush-0.5) + 0.045*lapStep
			ribH := 0.44*ribProfile + 0.07*ribCrown - 0.06*crimpLine
			crustH := 0.045 * patinaMask * (crustNoise - 0.35)
			height := sheetH + ribH - 0.09*ribGroove - 0.07*lapLine + crustH
			height = tcprpClamp01(height)

			// Base copper sheet albedo with panel-to-panel variation and rolling streaks.
			metalBase := tcprpLerpRGB(pal.metalDark, pal.metalBright, 0.30+0.42*panelTone+0.18*(brush-0.5))
			metalBase = tcprpLerpRGB(metalBase, pal.metalBright, ribCrown*0.25)

			// Layer cuprite oxide tarnish and turquoise verdigris patina crust.
			colRGB := tcprpLerpRGB(metalBase, pal.oxide, oxideHalo*0.72)
			patinaCol := tcprpLerpRGB(pal.patinaMid, pal.patinaLight, tcprpClamp01(0.30+0.60*crustNoise+0.25*rainTrap))
			colRGB = tcprpLerpRGB(colRGB, patinaCol, patinaMask*0.92)
			colRGB = tcprpLerpRGB(colRGB, pal.seam, tcprpClamp01(crimpLine*0.55+lapLine*0.65+ribGroove*0.35))

			// Roughness: satin rolled copper (0.24..0.38) -> tarnished oxide (0.50) -> chalky verdigris (0.76..0.90).
			metalRough := 0.25 + 0.08*(1.0-panelTone) + 0.06*(microPit-0.5) + 0.14*oxideHalo
			patinaRough := 0.78 + 0.12*crustNoise
			rough := tcprpLerp(metalRough, patinaRough, patinaMask)
			rough += 0.12*ribGroove + 0.10*lapLine
			rough = tcprpClamp01(rough)

			cavity := tcprpClamp01(ribGroove*0.88 + lapLine*0.82 + crimpLine*0.55 + lapShadow*0.30)

			heights[idx] = height
			albedoBuf[idx] = colRGB
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tcprpSynthesizeRiveted generates hammered steampunk boiler riveted copper plates with
// staggered brick-bond overlapping steel/copper plates, hand-hammered planishing dimples,
// domed perimeter rivets with recessed collars, and crevice-trapped verdigris patina.
func tcprpSynthesizeRiveted(
	opts tcprpOptions,
	pal tcprpPalette,
	heights []float64,
	albedoBuf []tcprpRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	seedU := uint64(opts.Seed)
	cols := opts.Repeat
	rows := opts.Repeat
	if rows%2 != 0 {
		rows *= 2
	}
	colsF := float64(cols)
	rowsF := float64(rows)

	hammerCellsX := cols * 7
	hammerCellsY := rows * 7
	rivetsPerEdge := 4

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		gy := v*rowsF + 0.5
		iy := ((int(math.Floor(gy)) % rows) + rows) % rows
		fy := gy - math.Floor(gy)

		rowStagger := 0.0
		if iy%2 == 1 {
			rowStagger = 0.5
		}

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			gx := u*colsF + 0.25 + rowStagger
			ix := ((int(math.Floor(gx)) % cols) + cols) % cols
			fx := gx - math.Floor(gx)

			// Distance from nearest plate edge in [0, 0.5].
			edgeX := math.Min(fx, 1.0-fx)
			edgeY := math.Min(fy, 1.0-fy)
			edgeDist := math.Min(edgeX, edgeY)

			seamMask := 1.0 - tcprpSmoothstep(0.008, 0.022, edgeDist)
			bevelRamp := tcprpSmoothstep(0.016, 0.056, edgeDist)
			chamferZone := (1.0 - bevelRamp) * (1.0 - seamMask)

			// Per-plate deterministic alloy tone and subtle mounting elevation offset.
			plateTone := tcprpHash2(uint64(ix), uint64(iy), seedU^0x1a2b)
			plateElev := (tcprpHash2(uint64(ix), uint64(iy), seedU^0x2b3c) - 0.5) * 0.045
			plateOx := (tcprpHash2(uint64(ix), uint64(iy), seedU^0x3c4d) - 0.5) * 0.14

			// Hand-hammered planishing dimples via periodic Voronoi bowls.
			vHammer := tcprpVoronoiAniso(u, v, hammerCellsX, hammerCellsY, 0.82, seedU^0x4d5e)
			dimpleBowl := tcprpClamp01(vHammer.f1 * 1.45)
			dimpleCrest := dimpleBowl * dimpleBowl
			dimpleValley := 1.0 - dimpleCrest

			// Perimeter domed boiler rivets inset from plate border.
			rivetDome, rivetCollar := tcprpRivetField(fx, fy, rivetsPerEdge)

			// Fine metal grain, oxidation blotches, and mineral crust noise.
			metalGrain := tcprpPeriodicFBM(u, v, opts.Repeat*14, 3, seedU^0x5e6f)
			oxBlotch := tcprpPeriodicFBM(u, v, opts.Repeat*4, 4, seedU^0x6f70)
			crustNoise := tcprpPeriodicFBM(u, v, opts.Repeat*10, 3, seedU^0x7081)

			// Verdigris pools in plate seams, around rivet collars, and inside hammered dimples,
			// while rivet domes and chamfer crests stay burnished by handling/wear.
			trapZone := tcprpClamp01(seamMask*0.90 + rivetCollar*0.95 + chamferZone*0.35 + dimpleValley*0.22)
			burnishZone := tcprpClamp01(rivetDome*0.95 + dimpleCrest*0.22)
			patinaField := 0.45*oxBlotch + 0.25*crustNoise + 0.48*trapZone - 0.36*burnishZone + plateOx

			patinaThresh := tcprpLerp(1.04, 0.18, opts.Wear)
			patinaMask := tcprpSmoothstep(patinaThresh-0.22, patinaThresh+0.22, patinaField)
			if opts.Wear <= 0.001 {
				patinaMask = 0
			} else {
				patinaMask = tcprpClamp01(patinaMask * (0.28 + 0.80*opts.Wear))
			}
			// Keep rivet dome tops cleaner/burnished even under heavy oxidation.
			patinaMask *= (1.0 - rivetDome*0.78)

			oxideHalo := tcprpSmoothstep(patinaThresh-0.38, patinaThresh-0.02, patinaField) * (1.0 - patinaMask*0.65) * (0.25 + 0.75*opts.Wear)
			oxideHalo = tcprpClamp01(oxideHalo)

			// Heightfield: beveled plate + hammered dimples + tall domed rivets - collar & seam grooves.
			plateH := 0.50 + plateElev + 0.065*dimpleCrest + 0.02*(metalGrain-0.5)
			beveledH := 0.16 + (plateH-0.16)*bevelRamp
			height := beveledH - 0.12*seamMask - 0.08*rivetCollar + 0.34*rivetDome + 0.03*patinaMask*(crustNoise-0.4)
			height = tcprpClamp01(height)

			// Albedo: warm hammered copper/brass plates, brighter burnished rivet domes, turquoise collars.
			baseTone := tcprpClamp01(0.28 + 0.44*plateTone + 0.18*dimpleCrest + 0.10*(metalGrain-0.5))
			metalCol := tcprpLerpRGB(pal.metalDark, pal.metalBright, baseTone)
			metalCol = tcprpLerpRGB(metalCol, pal.metalBright, rivetDome*0.36)

			colRGB := tcprpLerpRGB(metalCol, pal.oxide, oxideHalo*0.70)
			patinaCol := tcprpLerpRGB(pal.patinaMid, pal.patinaLight, tcprpClamp01(0.25+0.60*crustNoise+0.25*rivetCollar))
			colRGB = tcprpLerpRGB(colRGB, patinaCol, patinaMask*0.90)
			colRGB = tcprpLerpRGB(colRGB, pal.seam, tcprpClamp01(seamMask*0.86+rivetCollar*0.42))

			// Roughness: polished hammered crests & rivet domes (0.18..0.34), chalky verdigris crevices (0.76..0.92).
			metalRough := 0.24 + 0.10*(1.0-dimpleCrest) + 0.06*(1.0-plateTone) + 0.05*(metalGrain-0.5) - 0.08*rivetDome + 0.15*oxideHalo
			patinaRough := 0.79 + 0.12*crustNoise
			rough := tcprpLerp(metalRough, patinaRough, patinaMask)
			rough += 0.14*seamMask + 0.10*rivetCollar
			rough = tcprpClamp01(rough)

			cavity := tcprpClamp01(seamMask*0.95 + rivetCollar*0.82 + chamferZone*0.34 + dimpleValley*0.18)

			heights[idx] = height
			albedoBuf[idx] = colRGB
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tcprpSynthesizeStatue generates ancient cast-bronze monument patina with sculptural
// chiseled relief ridges, cast-metal micro-pitting, deep crazing crevices packed with
// turquoise verdigris crust, and rubbed golden-bronze high points.
func tcprpSynthesizeStatue(
	opts tcprpOptions,
	pal tcprpPalette,
	heights []float64,
	albedoBuf []tcprpRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	seedU := uint64(opts.Seed)
	baseFreq := opts.Repeat * 2

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			// Periodic domain warp for organic sculptural contours and cast bronze flow.
			warpU := (tcprpPeriodicFBM(u, v, baseFreq, 3, seedU^0x8192) - 0.5) * (0.12 / float64(opts.Repeat))
			warpV := (tcprpPeriodicFBM(u, v, baseFreq, 3, seedU^0x92a3) - 0.5) * (0.12 / float64(opts.Repeat))
			uw := tcprpWrap01(u + warpU)
			vw := tcprpWrap01(v + warpV)

			// Broad sculptural bosses/flutes + chiseled relief ridges.
			broadRelief := tcprpPeriodicFBM(uw, vw, baseFreq, 4, seedU^0xa3b4)
			ridgeRelief := tcprpPeriodicRidgedFBMAniso(uw, vw, baseFreq, baseFreq, 4, seedU^0xb4c5)

			// Fine cast-bronze patina crazing crevices and chiseled tool facets.
			vCraze := tcprpVoronoi(uw, vw, opts.Repeat*3, 0.85, seedU^0xc5d6)
			crazeCrevice := 1.0 - tcprpSmoothstep(0.02, 0.22, vCraze.edgeDist)

			// Cast-metal sand-mold micro-pitting and mineral crust grain.
			castPitsField := tcprpPeriodicFBM(u, v, opts.Repeat*8, 3, seedU^0xd6e7)
			castPit := 1.0 - tcprpSmoothstep(0.24, 0.38, castPitsField)
			crustNoise := tcprpPeriodicFBM(u, v, opts.Repeat*6, 3, seedU^0xe7f8)
			rainWash := tcprpPeriodicFBMAniso(u, v, opts.Repeat*4, opts.Repeat*2, 3, seedU^0xf809)

			// Sculptural heightfield: high bosses, chiseled ridges, recessed crazing cracks and pits.
			baseH := 0.52*broadRelief + 0.34*ridgeRelief + 0.14*(1.0-crazeCrevice)
			height := 0.16 + 0.74*baseH - 0.24*crazeCrevice - 0.14*castPit + 0.045*(crustNoise-0.5)
			height = tcprpClamp01(height)

			// Crevice accumulation vs rubbed-high-point exposure (classic monument bronze look).
			recessMask := tcprpClamp01((1.0-height)*0.95 + crazeCrevice*0.85 + castPit*0.70)
			rubbedCrest := tcprpSmoothstep(0.62, 0.88, height)

			patinaField := 0.52*recessMask + 0.26*crustNoise + 0.22*rainWash - 0.34*rubbedCrest
			patinaThresh := tcprpLerp(0.92, 0.08, opts.Wear)
			patinaMask := tcprpSmoothstep(patinaThresh-0.20, patinaThresh+0.22, patinaField)
			if opts.Wear <= 0.001 {
				patinaMask = 0
			} else {
				patinaMask = tcprpClamp01(patinaMask * (0.30 + 0.82*opts.Wear))
			}

			// Dark aged bronze oxide layer under and around the verdigris crust.
			oxideMask := tcprpSmoothstep(0.28, 0.72, 1.0-rubbedCrest+0.25*crustNoise) * (1.0 - patinaMask*0.65)

			// Albedo: dark antique cast bronze in mid-tones, warm rubbed golden bronze on high bosses,
			// vibrant turquoise-emerald verdigris packed into crevices.
			bronzeCol := tcprpLerpRGB(pal.metalDark, pal.metalMid, tcprpClamp01(0.35+0.45*broadRelief+0.20*vCraze.cellTone))
			bronzeCol = tcprpLerpRGB(bronzeCol, pal.metalBright, rubbedCrest*0.72)
			bronzeCol = tcprpLerpRGB(bronzeCol, pal.oxide, oxideMask*0.58)

			patinaCol := tcprpLerpRGB(pal.patinaMid, pal.patinaLight, tcprpClamp01(0.28+0.55*crustNoise+0.30*crazeCrevice))
			colRGB := tcprpLerpRGB(bronzeCol, patinaCol, patinaMask*0.95)
			colRGB = tcprpLerpRGB(colRGB, pal.seam, tcprpClamp01(castPit*0.52+crazeCrevice*(1.0-patinaMask)*0.48))

			// Roughness: glossy hand-rubbed bronze bosses (0.20..0.34), satin oxide (0.48..0.60),
			// thick powdery turquoise verdigris crevices (0.80..0.95).
			bronzeRough := tcprpLerp(0.52, 0.22, rubbedCrest) + 0.08*(castPitsField-0.5) + 0.12*castPit
			patinaRough := 0.82 + 0.13*crustNoise
			rough := tcprpLerp(bronzeRough, patinaRough, patinaMask)
			rough = tcprpClamp01(rough)

			cavity := tcprpClamp01(crazeCrevice*0.58 + castPit*0.38 + (1.0-height)*0.36)

			heights[idx] = height
			albedoBuf[idx] = colRGB
			roughBuf[idx] = rough
			cavityBuf[idx] = cavity
		}
	}
}

// tcprpRivetField computes domed perimeter rivets and their recessed collars in plate-local [0, 1)^2.
func tcprpRivetField(fx, fy float64, perEdge int) (dome, collar float64) {
	inset := 0.11
	radius := 0.042
	collarOuter := radius * 1.55

	evalRivet := func(rx, ry float64) {
		dx := fx - rx
		dy := fy - ry
		dist := math.Sqrt(dx*dx + dy*dy)
		if dist < collarOuter {
			if dist < radius {
				t := dist / radius
				d := math.Sqrt(math.Max(0, 1.0-t*t))
				if d > dome {
					dome = d
				}
			}
			c := tcprpSmoothstep(radius*0.82, radius*1.08, dist) * (1.0 - tcprpSmoothstep(radius*1.08, collarOuter, dist))
			if c > collar {
				collar = c
			}
		}
	}

	span := 1.0 - 2.0*inset
	denom := float64(perEdge - 1)
	if denom < 1 {
		denom = 1
	}
	for i := 0; i < perEdge; i++ {
		t := inset + span*(float64(i)/denom)
		// Top and bottom rows of rivets.
		evalRivet(t, inset)
		evalRivet(t, 1.0-inset)
		// Left and right inner rivets (skip corners already evaluated).
		if i > 0 && i < perEdge-1 {
			evalRivet(inset, t)
			evalRivet(1.0-inset, t)
		}
	}
	return dome, collar
}

// tcprpVoronoi evaluates a periodic isotropic Voronoi cellular field on [0, 1)^2.
func tcprpVoronoi(u, v float64, cells int, jitter float64, seed uint64) tcprpVoronoiSample {
	return tcprpVoronoiAniso(u, v, cells, cells, jitter, seed)
}

// tcprpVoronoiAniso evaluates a periodic anisotropic Voronoi cellular field on [0, 1)^2.
func tcprpVoronoiAniso(u, v float64, cellsX, cellsY int, jitter float64, seed uint64) tcprpVoronoiSample {
	if cellsX < 1 {
		cellsX = 1
	}
	if cellsY < 1 {
		cellsY = 1
	}
	gx := u * float64(cellsX)
	gy := v * float64(cellsY)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestNX, bestNY int
	var bestDX, bestDY float64

	for dy := -1; dy <= 1; dy++ {
		ny := ((iy+dy)%cellsY + cellsY) % cellsY
		for dx := -1; dx <= 1; dx++ {
			nx := ((ix+dx)%cellsX + cellsX) % cellsX
			rx := 0.5 + (tcprpHash2(uint64(nx), uint64(ny), seed^0x9e37)-0.5)*jitter
			ry := 0.5 + (tcprpHash2(uint64(nx), uint64(ny), seed^0x85eb)-0.5)*jitter
			px := float64(dx) + rx - fx
			py := float64(dy) + ry - fy
			dist := math.Sqrt(px*px + py*py)
			if dist < f1 {
				f2 = f1
				f1 = dist
				bestNX = nx
				bestNY = ny
				bestDX = px
				bestDY = py
			} else if dist < f2 {
				f2 = dist
			}
		}
	}

	return tcprpVoronoiSample{
		f1:       f1,
		f2:       f2,
		edgeDist: f2 - f1,
		cellTone: tcprpHash2(uint64(bestNX), uint64(bestNY), seed^0xc2b2),
		cellHash: tcprpHash2(uint64(bestNX), uint64(bestNY), seed^0x27d4),
		dx:       bestDX,
		dy:       bestDY,
	}
}

func tcprpPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	return tcprpPeriodicFBMAniso(u, v, basePeriod, basePeriod, octaves, seed)
}

func tcprpPeriodicFBMAniso(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	amp := 0.5
	var sum, norm float64
	px, py := periodX, periodY
	for o := 0; o < octaves; o++ {
		sum += amp * tcprpPeriodicNoiseAniso(u, v, px, py, seed+uint64(o)*0x9e3779b9)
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

func tcprpPeriodicRidgedFBMAniso(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	amp := 0.5
	var sum, norm float64
	px, py := periodX, periodY
	for o := 0; o < octaves; o++ {
		n := tcprpPeriodicNoiseAniso(u, v, px, py, seed+uint64(o)*0x7f4a7c15)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += amp * ridge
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

func tcprpPeriodicNoiseAniso(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := u * float64(periodX)
	y := v * float64(periodY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	x0 := ((ix % periodX) + periodX) % periodX
	x1 := (x0 + 1) % periodX
	y0 := ((iy % periodY) + periodY) % periodY
	y1 := (y0 + 1) % periodY

	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := tcprpHash2(uint64(x0), uint64(y0), seed)
	n10 := tcprpHash2(uint64(x1), uint64(y0), seed)
	n01 := tcprpHash2(uint64(x0), uint64(y1), seed)
	n11 := tcprpHash2(uint64(x1), uint64(y1), seed)

	nx0 := tcprpLerp(n00, n10, sx)
	nx1 := tcprpLerp(n01, n11, sx)
	return tcprpLerp(nx0, nx1, sy)
}

func tcprpHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tcprpHash2(x, y, seed uint64) float64 {
	return tcprpHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tcprpSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += tcprpRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tcprpRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tcprpRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tcprpWritePNG(path string, img image.Image) error {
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

func tcprpWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	if v >= 1.0 {
		v = 0
	}
	return v
}

func tcprpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcprpLerpRGB(a, b tcprpRGB, t float64) tcprpRGB {
	return tcprpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcprpSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcprpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcprpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcprpToByte(v float64) uint8 {
	v = tcprpClamp01(v)
	return uint8(math.Round(v * 255.0))
}
