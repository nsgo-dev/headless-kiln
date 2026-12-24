package texr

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
	trbrrDefaultSize   = 512
	trbrrMinSize       = 16
	trbrrMaxSize       = 4096
	trbrrDefaultRepeat = 4
	trbrrMinRepeat     = 1
	trbrrMaxRepeat     = 32
	trbrrDefaultWear   = 0.2
	trbrrDefaultSeed   = int64(42)
)

var trbrrStyles = []string{"corrugated", "gym", "truckbed"}
var trbrrTints = []string{"charcoal", "black", "slate", "terracotta", "safety"}

var TexribbedrubberCommand = &clikit.Command{
	Name:    "texribbedrubber",
	Summary: "Synthesize seamless procedural anti-slip ribbed rubber floor runner, gym speckled cable-mat, and truck-bed liner PBR textures",
	Define:  trbrrDefine,
}

type trbrrResult struct {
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
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type trbrrOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type trbrrMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type trbrrRGB struct {
	r, g, b float64
}

type trbrrPalette struct {
	base       trbrrRGB // primary vulcanized rubber body
	crown      trbrrRGB // raised rib / high-spot rubber tone
	valley     trbrrRGB // recessed trough / channel shadow tone
	scuff      trbrrRGB // abraded / chalked rubber wear highlight
	dust       trbrrRGB // trapped grit / dust inside grooves
	fleckA     trbrrRGB // primary EPDM speckle color (gym style)
	fleckB     trbrrRGB // secondary EPDM speckle color (gym style)
	baseRough  float64  // nominal rubber roughness
	crownRough float64  // smoother molded crown roughness
}

type trbrrOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type trbrrSample struct {
	albedo  trbrrRGB
	height  float64 // normalized [0..1]
	rough   float64 // normalized [0..1]
	crevice float64 // analytical cavity / valley occlusion [0..1]
}

func trbrrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", "corrugated", "anti-slip rubber `style` ("+strings.Join(trbrrStyles, ", ")+")")
	size := clikit.SizeVar(fs, trbrrDefaultSize, trbrrMinSize, trbrrMaxSize)
	fs.IntVar(&repeat, "repeat", trbrrDefaultRepeat, fmt.Sprintf("rib or mat cell `repeats` per tile (%d..%d)", trbrrMinRepeat, trbrrMaxRepeat))
	fs.StringVar(&tint, "tint", "charcoal", "rubber compound color `tint` ("+strings.Join(trbrrTints, ", ")+")")
	fs.Float64Var(&wear, "wear", trbrrDefaultWear, "scuffing, crown abrasion, and groove dust `wear` (0..1)")
	fs.Int64Var(&seed, "seed", trbrrDefaultSeed, "deterministic integer `seed` for micro-pebble grain, EPDM speckles, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex ribbedrubber takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex ribbedrubber requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !trbrrIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(trbrrStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !trbrrIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(trbrrTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < trbrrMinRepeat || repeat > trbrrMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", trbrrMinRepeat, trbrrMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := trbrrOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := trbrrSynthesize(opts)
		paths := trbrrResolvePaths(outPrefix)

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
			if err := trbrrWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := trbrrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texribbedrubber"},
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
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trbrrResolvePaths(outPrefix string) trbrrOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return trbrrOutputPaths{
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
	return trbrrOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func trbrrIsValidStyle(s string) bool {
	for _, v := range trbrrStyles {
		if s == v {
			return true
		}
	}
	return false
}

func trbrrIsValidTint(t string) bool {
	for _, v := range trbrrTints {
		if t == v {
			return true
		}
	}
	return false
}

func trbrrPaletteForTint(tint string) trbrrPalette {
	switch tint {
	case "black":
		return trbrrPalette{
			base:       trbrrRGB{0.085, 0.088, 0.092},
			crown:      trbrrRGB{0.125, 0.128, 0.134},
			valley:     trbrrRGB{0.045, 0.047, 0.050},
			scuff:      trbrrRGB{0.24, 0.245, 0.255},
			dust:       trbrrRGB{0.22, 0.21, 0.195},
			fleckA:     trbrrRGB{0.46, 0.48, 0.51},
			fleckB:     trbrrRGB{0.26, 0.34, 0.44},
			baseRough:  0.66,
			crownRough: 0.50,
		}
	case "slate":
		return trbrrPalette{
			base:       trbrrRGB{0.22, 0.25, 0.29},
			crown:      trbrrRGB{0.29, 0.33, 0.38},
			valley:     trbrrRGB{0.12, 0.14, 0.17},
			scuff:      trbrrRGB{0.44, 0.48, 0.52},
			dust:       trbrrRGB{0.34, 0.33, 0.31},
			fleckA:     trbrrRGB{0.72, 0.76, 0.80},
			fleckB:     trbrrRGB{0.16, 0.42, 0.58},
			baseRough:  0.68,
			crownRough: 0.52,
		}
	case "terracotta":
		return trbrrPalette{
			base:       trbrrRGB{0.42, 0.20, 0.15},
			crown:      trbrrRGB{0.52, 0.26, 0.20},
			valley:     trbrrRGB{0.24, 0.11, 0.08},
			scuff:      trbrrRGB{0.62, 0.42, 0.34},
			dust:       trbrrRGB{0.40, 0.34, 0.28},
			fleckA:     trbrrRGB{0.84, 0.78, 0.68},
			fleckB:     trbrrRGB{0.18, 0.16, 0.15},
			baseRough:  0.72,
			crownRough: 0.56,
		}
	case "safety":
		return trbrrPalette{
			base:       trbrrRGB{0.58, 0.45, 0.12},
			crown:      trbrrRGB{0.70, 0.56, 0.16},
			valley:     trbrrRGB{0.32, 0.24, 0.07},
			scuff:      trbrrRGB{0.78, 0.70, 0.42},
			dust:       trbrrRGB{0.36, 0.32, 0.24},
			fleckA:     trbrrRGB{0.14, 0.14, 0.15},
			fleckB:     trbrrRGB{0.88, 0.86, 0.78},
			baseRough:  0.64,
			crownRough: 0.48,
		}
	default: // charcoal
		return trbrrPalette{
			base:       trbrrRGB{0.15, 0.155, 0.162},
			crown:      trbrrRGB{0.21, 0.218, 0.228},
			valley:     trbrrRGB{0.085, 0.088, 0.094},
			scuff:      trbrrRGB{0.34, 0.345, 0.355},
			dust:       trbrrRGB{0.30, 0.285, 0.265},
			fleckA:     trbrrRGB{0.64, 0.66, 0.69},
			fleckB:     trbrrRGB{0.28, 0.46, 0.62},
			baseRough:  0.68,
			crownRough: 0.52,
		}
	}
}

func trbrrSynthesize(opts trbrrOptions) trbrrMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	pal := trbrrPaletteForTint(opts.Tint)
	seedU := uint64(opts.Seed)

	heights := make([]float64, total)
	albedoBuf := make([]trbrrRGB, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	// One pixel of edge softening in tile units; the styles' bevels run along either axis, so it takes the coarser one.
	aa := 1.25 / float64(min(w, h))

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)

			var samp trbrrSample
			switch opts.Style {
			case "gym":
				samp = trbrrEvalGym(u, v, opts.Repeat, opts.Wear, aa, seedU, pal)
			case "truckbed":
				samp = trbrrEvalTruckBed(u, v, opts.Repeat, opts.Wear, aa, seedU, pal)
			default:
				samp = trbrrEvalCorrugated(u, v, opts.Repeat, opts.Wear, aa, seedU, pal)
			}

			idx := y*w + x
			heights[idx] = trbrrClamp01(samp.height)
			albedoBuf[idx] = samp.albedo
			roughBuf[idx] = trbrrClamp01(samp.rough)
			creviceBuf[idx] = trbrrClamp01(samp.crevice)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 3.0
	switch opts.Style {
	case "gym":
		normalStrength = 2.4
	case "truckbed":
		normalStrength = 3.4
	}
	// Each axis spans one tile, so the slope scales with that axis's side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.85)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.85)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic 3x3 Sobel finite differences for strictly seamless tangent-space normals.
			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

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
				R: trbrrToByte(nx*0.5 + 0.5),
				G: trbrrToByte(ny*0.5 + 0.5),
				B: trbrrToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			microDip := trbrrClamp01((localMean - hC) * 2.8)
			ao := trbrrClamp01(1.0 - creviceBuf[idx]*0.58 - microDip*0.24)
			aoByte := trbrrToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := trbrrToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := roughBuf[idx]
			rByte := trbrrToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := trbrrClamp01(c.r)
			gC := trbrrClamp01(c.g)
			bC := trbrrClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: trbrrToByte(rC),
				G: trbrrToByte(gC),
				B: trbrrToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := trbrrSeamlessEdgeDiff(albedoImg)

	return trbrrMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma / float64(total),
		MeanRoughness:    sumRough / float64(total),
		SeamlessEdgeDiff: seamDiff,
	}
}

// trbrrEvalCorrugated synthesizes an industrial corrugated anti-slip rubber floor runner:
// fine parallel trapezoidal ribs grouped with periodic wider drainage troughs, molded
// micro-grip cross-serrations on rib crowns, and foot-traffic wear/dust accumulation.
func trbrrEvalCorrugated(u, v float64, repeat int, wear, aa float64, seed uint64, pal trbrrPalette) trbrrSample {
	// 4 ribs per repeat unit so repeat=4 yields 16 crisp parallel runner ribs across the tile.
	ribCount := repeat * 4
	if ribCount < 4 {
		ribCount = 4
	}
	uRib := u * float64(ribCount)
	ribIdx := trbrrMod(int(math.Floor(uRib)), ribCount)
	fu := trbrrFrac(uRib) // [0..1) within one rib pitch

	// Distance from rib centerline at fu = 0.5.
	dCenter := math.Abs(fu - 0.5)

	// Every 4th rib boundary acts as a slightly deeper drainage channel.
	isDrainNeighbor := (ribIdx % 4) == 0
	crownHalf := 0.22
	baseHalf := 0.41
	if isDrainNeighbor {
		crownHalf = 0.19
		baseHalf = 0.38
	}
	bevel := math.Max(0.03, aa*float64(ribCount)*1.4)

	// Trapezoidal anti-slip rib profile with subtly crowned top.
	ribProfile := 1.0 - trbrrSmoothstep(crownHalf, baseHalf+bevel, dCenter)
	crownMask := 1.0 - trbrrSmoothstep(crownHalf-bevel, crownHalf+bevel*1.5, dCenter)
	crownArch := 1.0 - 0.08*math.Pow(dCenter/math.Max(crownHalf, 1e-6), 2)
	if crownArch < 0.88 {
		crownArch = 0.88
	}

	// Fine molded transverse micro-serrations along rib crowns for wet-floor grip.
	serrFreq := ribCount * 3
	serrWave := 0.5 + 0.5*math.Sin(v*float64(serrFreq)*2.0*math.Pi)
	microSerr := crownMask * (serrWave - 0.5) * 0.045

	// Vulcanized rubber micro-grain and subtle batch mottling.
	grainPeriod := ribCount * 2
	if grainPeriod < 8 {
		grainPeriod = 8
	}
	mottle := trbrrPeriodicFBM(u, v, repeat*2, repeat*2, 3, seed^0x13579b)
	microGrain := trbrrPeriodicNoise(u, v, grainPeriod*2, grainPeriod*2, seed^0x2468ac)

	// Foot-traffic wear: longitudinal scuff streaks + chalked crown abrasion + dust in troughs.
	scuffStreak := trbrrPeriodicFBM(u, v, repeat*3, repeat, 3, seed^0x77aa33)
	scuffMask := trbrrSmoothstep(0.55-0.25*wear, 0.85, scuffStreak) * wear * crownMask
	valleyMask := 1.0 - ribProfile
	dustNoise := trbrrPeriodicFBM(u, v, repeat*4, repeat*4, 3, seed^0x99cc55)
	dustMask := valleyMask * wear * trbrrClamp01(0.35+0.65*dustNoise)

	// Slight per-rib extrusion variation.
	ribVar := (trbrrHash1(uint64(ribIdx), seed^0x5151) - 0.5) * 0.04

	// Height synthesis.
	baseH := 0.14 + 0.68*ribProfile*crownArch + microSerr
	baseH += (microGrain-0.5)*0.024 + (mottle-0.5)*0.016
	baseH -= scuffMask * 0.025
	height := trbrrClamp01(baseH)

	// Albedo synthesis.
	col := trbrrLerpRGB(pal.valley, pal.base, trbrrSmoothstep(0.05, 0.55, ribProfile))
	col = trbrrLerpRGB(col, pal.crown, crownMask*0.75)
	col = trbrrScaleRGB(col, 1.0+ribVar+(mottle-0.5)*0.10+(microGrain-0.5)*0.04)
	col = trbrrLerpRGB(col, pal.scuff, scuffMask*0.52)
	col = trbrrLerpRGB(col, pal.dust, dustMask*0.42)

	// Roughness: molded rib crowns are slightly smoother, rubber troughs are matte;
	// heavy foot wear polishes/burnishes high-contact spots slightly while dust raises trough roughness.
	rough := trbrrLerp(pal.baseRough+0.12, pal.crownRough, ribProfile)
	rough += (microGrain - 0.5) * 0.06
	rough -= scuffMask * 0.10
	rough += dustMask * 0.16
	rough += wear * 0.04 * (1.0 - crownMask)

	// Analytical crevice occlusion strongest at the base of each rib flank.
	flankOcclusion := trbrrSmoothstep(crownHalf, baseHalf, dCenter) * (1.0 - trbrrSmoothstep(baseHalf, 0.5, dCenter))
	crevice := trbrrClamp01(valleyMask*0.72 + flankOcclusion*0.35)

	return trbrrSample{
		albedo:  col,
		height:  height,
		rough:   trbrrClamp01(rough),
		crevice: crevice,
	}
}

// trbrrEvalGym synthesizes heavy-duty gym speckled vulcanized crumb-rubber cable-mat flooring:
// interlocking modular tile seams, recessed cable-management channels, dense multi-scale
// crumb-rubber granular relief, and contrasting EPDM colored flecks.
func trbrrEvalGym(u, v float64, repeat int, wear, aa float64, seed uint64, pal trbrrPalette) trbrrSample {
	// Modular interlocking mat grid (repeat x repeat tiles).
	tu := u * float64(repeat)
	tv := v * float64(repeat)
	tileX := trbrrMod(int(math.Floor(tu)), repeat)
	tileY := trbrrMod(int(math.Floor(tv)), repeat)
	fu := trbrrFrac(tu)
	fv := trbrrFrac(tv)

	// Distance to nearest tile border seam.
	distEdgeU := math.Min(fu, 1.0-fu)
	distEdgeV := math.Min(fv, 1.0-fv)
	distSeam := math.Min(distEdgeU, distEdgeV)

	seamHalf := 0.018
	seamBevel := math.Max(0.012, aa*float64(repeat)*1.5)
	seamMask := 1.0 - trbrrSmoothstep(seamHalf, seamHalf+seamBevel*2.2, distSeam)

	// Subtle recessed underside/cable-mat relief ribs (3 shallow grooves per tile along v).
	chanCoord := trbrrFrac(fu * 3.0)
	distChan := math.Abs(chanCoord - 0.5)
	chanMask := (1.0 - trbrrSmoothstep(0.06, 0.11+seamBevel, distChan)) * (1.0 - seamMask) * 0.45

	// Multi-scale vulcanized crumb-rubber Worley cells for authentic recycled rubber granulation.
	crumbPeriod := repeat * 8
	if crumbPeriod < 16 {
		crumbPeriod = 16
	}
	f1Big, f2Big, cellBig := trbrrPeriodicWorley(u, v, crumbPeriod, crumbPeriod, 0.85, seed^0x314159)
	f1Fine, _, cellFine := trbrrPeriodicWorley(u, v, crumbPeriod*2, crumbPeriod*2, 0.90, seed^0x271828)

	// Crumb dome relief: rounded rubber granules with micro-pits between crumbs.
	crumbEdge := trbrrSmoothstep(0.0, 0.28, f2Big-f1Big)
	crumbDome := trbrrClamp01(1.0 - f1Big*1.15)
	fineGranule := trbrrClamp01(1.0 - f1Fine*1.10)

	// EPDM colored flecks distributed deterministically per Worley crumb cell (~18% coverage).
	hBig := trbrrHash1(cellBig, seed^0xaa11bb)
	hFine := trbrrHash1(cellFine, seed^0xcc22dd)

	var fleckColor trbrrRGB
	fleckMix := 0.0
	if hBig > 0.86 {
		fleckColor = pal.fleckA
		fleckMix = 0.82 * crumbEdge
	} else if hBig > 0.78 {
		fleckColor = pal.fleckB
		fleckMix = 0.78 * crumbEdge
	} else if hFine > 0.87 {
		fleckColor = pal.fleckA
		fleckMix = 0.65
	} else if hFine > 0.82 {
		fleckColor = pal.fleckB
		fleckMix = 0.60
	}

	// Subtle per-tile tonal variation + gym chalk/traffic wear patches.
	tileTone := (trbrrHash2(uint64(tileX), uint64(tileY), seed^0x445566) - 0.5) * 0.055
	mottle := trbrrPeriodicFBM(u, v, repeat*2, repeat*2, 3, seed^0x667788)
	chalkNoise := trbrrPeriodicFBM(u, v, repeat*3, repeat*3, 3, seed^0x8899aa)
	// Chalk & shoe scuffs concentrate away from tile seams.
	centerFactor := trbrrSmoothstep(0.04, 0.25, distSeam)
	chalkMask := trbrrSmoothstep(0.52-0.24*wear, 0.86, chalkNoise) * wear * centerFactor

	// Height synthesis.
	height := 0.62 + 0.14*crumbDome*crumbEdge + 0.06*(fineGranule-0.5)
	height -= seamMask * 0.44
	height -= chanMask * 0.14
	height = trbrrClamp01(height)

	// Albedo synthesis.
	col := trbrrLerpRGB(pal.valley, pal.base, 0.45+0.55*crumbEdge)
	col = trbrrLerpRGB(col, pal.crown, crumbDome*0.28)
	col = trbrrScaleRGB(col, 1.0+tileTone+(mottle-0.5)*0.08)
	if fleckMix > 0 {
		col = trbrrLerpRGB(col, fleckColor, fleckMix*(1.0-seamMask*0.7))
	}
	// Chalky gym-floor scuffs & dust in seams.
	col = trbrrLerpRGB(col, pal.scuff, chalkMask*0.38)
	col = trbrrLerpRGB(col, pal.valley, seamMask*0.58)
	col = trbrrLerpRGB(col, pal.dust, seamMask*wear*0.45)

	// Gym crumb rubber is noticeably more matte/rough than smooth extruded runners.
	rough := pal.baseRough + 0.13 + (1.0-crumbEdge)*0.08 + (1.0-fineGranule)*0.05
	rough += chalkMask * 0.08
	rough += seamMask * 0.10
	rough -= fleckMix * 0.04 // EPDM flecks are slightly less porous than recycled black binder

	crevice := trbrrClamp01(seamMask*0.88 + chanMask*0.32 + (1.0-crumbEdge)*0.22)

	return trbrrSample{
		albedo:  col,
		height:  height,
		rough:   trbrrClamp01(rough),
		crevice: crevice,
	}
}

// trbrrEvalTruckBed synthesizes a heavy-duty vehicle truck-bed liner:
// deep stamped structural floor channels with draft-angle bevels, periodic transverse
// stiffening beads, aggressive spray-on polyurethane pebble-coat texture, and cargo-drag wear.
func trbrrEvalTruckBed(u, v float64, repeat int, wear, aa float64, seed uint64, pal trbrrPalette) trbrrSample {
	// Wide structural bed channels repeating `repeat` times across u.
	uChan := u * float64(repeat)
	chanIdx := trbrrMod(int(math.Floor(uChan)), repeat)
	fu := trbrrFrac(uChan)
	dCenter := math.Abs(fu - 0.5)

	// Flat-crowned structural rib (width ~48% of pitch) with sloped draft walls and flat floor valley.
	crownHalf := 0.22
	slopeEnd := 0.34
	bevel := math.Max(0.015, aa*float64(repeat)*1.5)

	ribProfile := 1.0 - trbrrSmoothstep(crownHalf, slopeEnd+bevel, dCenter)
	crownFlat := 1.0 - trbrrSmoothstep(crownHalf-bevel, crownHalf+bevel*1.5, dCenter)
	shoulderMask := trbrrSmoothstep(crownHalf-0.04, crownHalf+0.02, dCenter) *
		(1.0 - trbrrSmoothstep(crownHalf+0.02, slopeEnd+0.02, dCenter))

	// Subtle periodic transverse stiffening beads stamped along the floor valleys.
	beadFreq := repeat * 2
	if beadFreq < 2 {
		beadFreq = 2
	}
	fvBead := trbrrFrac(v * float64(beadFreq))
	dBead := math.Abs(fvBead - 0.5)
	beadProfile := (1.0 - trbrrSmoothstep(0.06, 0.15, dBead)) * (1.0 - ribProfile) * 0.14

	// Heavy spray-on polyurethane / polyurea orange-peel pebble-coat stipple.
	pebblePeriod := repeat * 10
	if pebblePeriod < 20 {
		pebblePeriod = 20
	}
	f1Peb, f2Peb, _ := trbrrPeriodicWorley(u, v, pebblePeriod, pebblePeriod, 0.88, seed^0x5a5a5a)
	pebbleBump := trbrrClamp01(1.0-f1Peb*1.25)*0.65 + trbrrSmoothstep(0.0, 0.35, f2Peb-f1Peb)*0.35
	fineStipple := trbrrPeriodicNoise(u, v, pebblePeriod*2, pebblePeriod*2, seed^0xa5a5a5)
	macroCoat := trbrrPeriodicFBM(u, v, repeat*3, repeat*3, 3, seed^0x3c3c3c)

	// Cargo-drag scratches along v (elongated in v, narrow in u) + shoulder burnishing + valley grit.
	dragNoise := trbrrPeriodicNoise(u, v, repeat*12, repeat*2, seed^0xdead11)
	dragFine := trbrrPeriodicNoise(u, v, repeat*24, repeat*3, seed^0xbeef22)
	scratchMask := trbrrSmoothstep(0.76-0.22*wear, 0.94, dragNoise*0.65+dragFine*0.35) * wear * (crownFlat*0.85 + shoulderMask*0.95)
	shoulderWear := shoulderMask * wear * (0.35 + 0.65*macroCoat)

	valleyMask := 1.0 - ribProfile
	grimeNoise := trbrrPeriodicFBM(u, v, repeat*4, repeat*4, 3, seed^0x778899)
	// Grime settles especially along the bottom corner of the channel walls.
	cornerMask := trbrrSmoothstep(slopeEnd-0.04, slopeEnd+0.03, dCenter) * (1.0 - trbrrSmoothstep(slopeEnd+0.03, 0.48, dCenter))
	grimeMask := trbrrClamp01((valleyMask*0.55 + cornerMask*0.65) * wear * (0.35 + 0.65*grimeNoise))

	chanVar := (trbrrHash1(uint64(chanIdx), seed^0x9191) - 0.5) * 0.035

	// Height synthesis: deep stamped structural profile + prominent spray-liner pebble coat.
	height := 0.12 + 0.64*ribProfile + beadProfile
	height += (pebbleBump-0.5)*0.11 + (fineStipple-0.5)*0.032 + (macroCoat-0.5)*0.02
	height -= scratchMask * 0.045
	height = trbrrClamp01(height)

	// Albedo synthesis.
	col := trbrrLerpRGB(pal.valley, pal.base, trbrrSmoothstep(0.08, 0.65, ribProfile))
	col = trbrrLerpRGB(col, pal.crown, crownFlat*0.55+pebbleBump*0.18)
	col = trbrrScaleRGB(col, 1.0+chanVar+(macroCoat-0.5)*0.09+(fineStipple-0.5)*0.04)
	col = trbrrLerpRGB(col, pal.scuff, trbrrClamp01(scratchMask*0.65+shoulderWear*0.42))
	col = trbrrLerpRGB(col, pal.dust, grimeMask*0.48)

	// Roughness: rugged polyurethane coating is semi-matte with glossy micro-peaks and matte grit in channels.
	rough := trbrrLerp(pal.baseRough+0.08, pal.crownRough+0.08, ribProfile)
	rough += (1.0-pebbleBump)*0.10 + (fineStipple-0.5)*0.05
	rough -= (scratchMask + shoulderWear*0.5) * 0.12
	rough += grimeMask * 0.16

	crevice := trbrrClamp01(valleyMask*0.62 + cornerMask*0.48 + (1.0-pebbleBump)*0.14)

	return trbrrSample{
		albedo:  col,
		height:  height,
		rough:   trbrrClamp01(rough),
		crevice: crevice,
	}
}

// trbrrPeriodicWorley computes strictly periodic 2D Worley (cellular) noise on [0,1)^2
// with integer cell counts (px, py), returning (f1, f2, nearestCellID).
func trbrrPeriodicWorley(u, v float64, px, py int, jitter float64, seed uint64) (float64, float64, uint64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	f1 := 1e9
	f2 := 1e9
	var bestID uint64

	for dy := -1; dy <= 1; dy++ {
		cy := trbrrMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := trbrrMod(ix+dx, px)
			cellID := uint64(cx)*0x9e3779b97f4a7c15 ^ uint64(cy)*0x517cc1b727220a95
			rx := 0.5 + (trbrrHash1(cellID, seed^0x1234567)-0.5)*jitter
			ry := 0.5 + (trbrrHash1(cellID, seed^0x7654321)-0.5)*jitter

			ddx := float64(dx) + rx - fx
			ddy := float64(dy) + ry - fy
			d := math.Hypot(ddx, ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = cellID
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestID
}

func trbrrPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * trbrrPeriodicNoise(u, v, px<<i, py<<i, seed^uint64(i*0x51a7+17))
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func trbrrPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := trbrrMod(int(math.Floor(x)), px)
	y0 := trbrrMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := trbrrHash2(uint64(x0), uint64(y0), seed)
	n10 := trbrrHash2(uint64(x1), uint64(y0), seed)
	n01 := trbrrHash2(uint64(x0), uint64(y1), seed)
	n11 := trbrrHash2(uint64(x1), uint64(y1), seed)

	nx0 := trbrrLerp(n00, n10, sx)
	nx1 := trbrrLerp(n01, n11, sx)
	return trbrrLerp(nx0, nx1, sy)
}

func trbrrHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func trbrrHash2(x, y, seed uint64) float64 {
	return trbrrHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func trbrrSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += trbrrRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += trbrrRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func trbrrRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func trbrrWritePNG(path string, img image.Image) error {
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

func trbrrMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func trbrrFrac(x float64) float64 {
	return x - math.Floor(x)
}

func trbrrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trbrrLerpRGB(a, b trbrrRGB, t float64) trbrrRGB {
	return trbrrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func trbrrScaleRGB(c trbrrRGB, s float64) trbrrRGB {
	return trbrrRGB{
		r: c.r * s,
		g: c.g * s,
		b: c.b * s,
	}
}

func trbrrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trbrrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func trbrrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trbrrToByte(v float64) uint8 {
	v = trbrrClamp01(v)
	return uint8(math.Round(v * 255.0))
}
