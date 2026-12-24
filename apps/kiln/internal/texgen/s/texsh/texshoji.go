package texsh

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
	tshojDefaultSize   = 512
	tshojMinSize       = 16
	tshojMaxSize       = 4096
	tshojDefaultRepeat = 4
	tshojMinRepeat     = 1
	tshojMaxRepeat     = 32
	tshojDefaultWear   = 0.2
	tshojDefaultSeed   = int64(42)
)

var tshojStyles = []string{"grid", "asanoha", "koshi"}
var tshojTints = []string{"hinoki", "cedar", "smoked", "ebony", "ivory"}

var TexshojiCommand = &clikit.Command{
	Name:    "texshoji",
	Summary: "Synthesize seamless procedural Japanese shoji washi-paper screen, kumiko cedar lattice, and koshi panel PBR textures",
	Define:  tshojDefine,
}

type tshojResult struct {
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

type tshojOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tshojMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tshojRGB struct {
	r, g, b float64
}

type tshojPalette struct {
	woodLight  tshojRGB
	woodDark   tshojRGB
	woodEdge   tshojRGB
	paperBase  tshojRGB
	paperFiber tshojRGB
	paperAge   tshojRGB
	woodRough  float64
	paperRough float64
}

type tshojOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tshojSample struct {
	woodMask    float64 // 0 = pure washi paper, 1 = solid wood lattice
	height      float64 // normalized [0..1]
	crevice     float64 // architectural crevice occlusion [0..1]
	grainCoordU float64 // coordinate along wood bar length (periodic)
	grainCoordV float64 // coordinate across wood bar width
	grainPeriod int     // integer period along bar length
	barID       uint64  // periodic bar identifier for tonal variation
	isSecondary bool    // secondary / recessed rail or inner kumiko rib
}

func tshojDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", "grid", "Japanese shoji lattice `style` ("+strings.Join(tshojStyles, ", ")+")")
	size := clikit.SizeVar(fs, tshojDefaultSize, tshojMinSize, tshojMaxSize)
	fs.IntVar(&repeat, "repeat", tshojDefaultRepeat, fmt.Sprintf("lattice cell `repeats` per tile (%d..%d)", tshojMinRepeat, tshojMaxRepeat))
	fs.StringVar(&tint, "tint", "hinoki", "wood and washi color `tint` ("+strings.Join(tshojTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tshojDefaultWear, "paper aging, foxing, and wood patina `wear` (0..1)")
	fs.Int64Var(&seed, "seed", tshojDefaultSeed, "deterministic integer `seed` for wood grain, washi fibers, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex shoji takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex shoji requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tshojIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tshojStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tshojIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tshojTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tshojMinRepeat || repeat > tshojMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tshojMinRepeat, tshojMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tshojOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tshojSynthesize(opts)
		paths := tshojResolvePaths(outPrefix)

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
			if err := tshojWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tshojResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texshoji"},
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

func tshojResolvePaths(outPrefix string) tshojOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tshojOutputPaths{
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
	return tshojOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tshojIsValidStyle(s string) bool {
	for _, v := range tshojStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tshojIsValidTint(t string) bool {
	for _, v := range tshojTints {
		if t == v {
			return true
		}
	}
	return false
}

func tshojPaletteForTint(tint string) tshojPalette {
	switch tint {
	case "cedar":
		return tshojPalette{
			woodLight:  tshojRGB{0.68, 0.44, 0.25},
			woodDark:   tshojRGB{0.44, 0.25, 0.13},
			woodEdge:   tshojRGB{0.34, 0.19, 0.10},
			paperBase:  tshojRGB{0.93, 0.90, 0.82},
			paperFiber: tshojRGB{0.98, 0.96, 0.90},
			paperAge:   tshojRGB{0.78, 0.68, 0.50},
			woodRough:  0.50,
			paperRough: 0.83,
		}
	case "smoked":
		return tshojPalette{
			woodLight:  tshojRGB{0.32, 0.23, 0.16},
			woodDark:   tshojRGB{0.17, 0.12, 0.08},
			woodEdge:   tshojRGB{0.11, 0.08, 0.05},
			paperBase:  tshojRGB{0.87, 0.81, 0.68},
			paperFiber: tshojRGB{0.93, 0.88, 0.77},
			paperAge:   tshojRGB{0.68, 0.56, 0.39},
			woodRough:  0.46,
			paperRough: 0.85,
		}
	case "ebony":
		return tshojPalette{
			woodLight:  tshojRGB{0.16, 0.15, 0.14},
			woodDark:   tshojRGB{0.08, 0.075, 0.07},
			woodEdge:   tshojRGB{0.05, 0.05, 0.05},
			paperBase:  tshojRGB{0.95, 0.94, 0.90},
			paperFiber: tshojRGB{0.99, 0.99, 0.96},
			paperAge:   tshojRGB{0.82, 0.77, 0.65},
			woodRough:  0.34,
			paperRough: 0.80,
		}
	case "ivory":
		return tshojPalette{
			woodLight:  tshojRGB{0.84, 0.74, 0.57},
			woodDark:   tshojRGB{0.68, 0.56, 0.40},
			woodEdge:   tshojRGB{0.58, 0.46, 0.31},
			paperBase:  tshojRGB{0.97, 0.95, 0.90},
			paperFiber: tshojRGB{1.00, 0.99, 0.95},
			paperAge:   tshojRGB{0.86, 0.79, 0.64},
			woodRough:  0.54,
			paperRough: 0.82,
		}
	default: // hinoki
		return tshojPalette{
			woodLight:  tshojRGB{0.80, 0.65, 0.44},
			woodDark:   tshojRGB{0.58, 0.43, 0.25},
			woodEdge:   tshojRGB{0.46, 0.33, 0.18},
			paperBase:  tshojRGB{0.94, 0.91, 0.83},
			paperFiber: tshojRGB{0.99, 0.97, 0.91},
			paperAge:   tshojRGB{0.80, 0.70, 0.52},
			woodRough:  0.48,
			paperRough: 0.84,
		}
	}
}

func tshojSynthesize(opts tshojOptions) tshojMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	pal := tshojPaletteForTint(opts.Tint)
	seedU := uint64(opts.Seed)

	heights := make([]float64, total)
	albedoBuf := make([]tshojRGB, total)
	roughBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	// Pixel footprint in UV space for smooth anti-aliased bevel transitions.
	// The anti-aliasing width is isotropic, so it covers a pixel of the shorter side, the larger footprint in UV.
	aa := 1.25 / float64(min(w, h))

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)

			var samp tshojSample
			switch opts.Style {
			case "asanoha":
				samp = tshojEvalAsanoha(u, v, opts.Repeat, aa)
			case "koshi":
				samp = tshojEvalKoshi(u, v, opts.Repeat, aa)
			default:
				samp = tshojEvalGrid(u, v, opts.Repeat, aa)
			}

			paperCol, paperHeight, paperRough := tshojEvalWashi(u, v, opts.Repeat, opts.Wear, seedU, pal)

			var finalCol tshojRGB
			var finalHeight, finalRough float64

			if samp.woodMask > 0.001 {
				woodCol, woodHeightDelta, woodRough := tshojEvalWood(samp, opts.Wear, seedU, pal)
				// Slightly darken secondary/recessed rails for natural architectural depth.
				if samp.isSecondary {
					woodCol = tshojScaleRGB(woodCol, 0.93)
				}
				// Blend across the chamfered boundary between paper and wood.
				m := samp.woodMask
				finalCol = tshojLerpRGB(paperCol, woodCol, m)
				finalHeight = tshojLerp(paperHeight, samp.height+woodHeightDelta, m)
				finalRough = tshojLerp(paperRough, woodRough, m)
			} else {
				finalCol = paperCol
				finalHeight = paperHeight
				finalRough = paperRough
			}

			// Apply subtle architectural contact darkening inside crevices.
			if samp.crevice > 0 {
				darken := 1.0 - samp.crevice*(0.16+0.08*opts.Wear)
				finalCol = tshojScaleRGB(finalCol, darken)
			}

			idx := y*w + x
			heights[idx] = tshojClamp01(finalHeight)
			albedoBuf[idx] = finalCol
			roughBuf[idx] = tshojClamp01(finalRough)
			creviceBuf[idx] = tshojClamp01(samp.crevice)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	switch opts.Style {
	case "koshi":
		normalStrength = 3.2
	case "asanoha":
		normalStrength = 2.8
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.8)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.8)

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
				R: tshojToByte(nx*0.5 + 0.5),
				G: tshojToByte(ny*0.5 + 0.5),
				B: tshojToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			microDip := tshojClamp01((localMean - hC) * 2.5)
			ao := tshojClamp01(1.0 - creviceBuf[idx]*0.55 - microDip*0.25)
			aoByte := tshojToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tshojToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := roughBuf[idx]
			rByte := tshojToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tshojClamp01(c.r)
			gC := tshojClamp01(c.g)
			bC := tshojClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tshojToByte(rC),
				G: tshojToByte(gC),
				B: tshojToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tshojSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tshojMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tshojEvalGrid evaluates classic rectangular hinoki-cedar shoji muntin lattice
// (kumiko) with horizontal rectangular panes (cols = repeat, rows = repeat*2).
func tshojEvalGrid(u, v float64, repeat int, aa float64) tshojSample {
	cols := repeat
	rows := repeat * 2
	colsF := float64(cols)
	rowsF := float64(rows)

	gx := u * colsF
	gy := v * rowsF

	ix := tshojMod(int(math.Floor(gx+0.5)), cols)
	iy := tshojMod(int(math.Floor(gy+0.5)), rows)

	// Distance to nearest vertical muntin center (at integer gx) and horizontal rail center (at integer gy).
	dx := math.Abs(gx - math.Round(gx))
	dy := math.Abs(gy - math.Round(gy))

	// Convert to uniform UV-scale half-widths so vertical and horizontal bars have matching physical thickness.
	barHalfUV := 0.052 / colsF
	bevelUV := math.Max(aa, barHalfUV*0.28)
	creviceSpanUV := barHalfUV * 2.4

	distV := dx / colsF
	distH := dy / rowsF

	maskV, profV := tshojBarProfile(distV, barHalfUV, bevelUV)
	maskH, profH := tshojBarProfile(distH, barHalfUV*0.92, bevelUV)

	// Soft crevice AO cast onto the recessed washi paper around both muntin axes.
	crevV := (1.0 - tshojSmoothstep(barHalfUV, barHalfUV+creviceSpanUV, distV)) * (1.0 - maskV)
	crevH := (1.0 - tshojSmoothstep(barHalfUV*0.92, barHalfUV*0.92+creviceSpanUV, distH)) * (1.0 - maskH)
	crevice := tshojClamp01(crevV + crevH - crevV*crevH*0.35)

	// Vertical stiles sit slightly proud of horizontal kumiko rails (classic half-lap joinery).
	hV := 0.72 + 0.22*profV
	hH := 0.68 + 0.20*profH

	if maskV >= maskH && maskV > 0.001 {
		return tshojSample{
			woodMask:    maskV,
			height:      hV,
			crevice:     crevice,
			grainCoordU: v,
			grainCoordV: distV / math.Max(barHalfUV, 1e-6),
			grainPeriod: rows * 2,
			barID:       uint64(ix) + 1,
			isSecondary: false,
		}
	}
	if maskH > 0.001 {
		return tshojSample{
			woodMask:    maskH,
			height:      hH,
			crevice:     crevice,
			grainCoordU: u,
			grainCoordV: distH / math.Max(barHalfUV*0.92, 1e-6),
			grainPeriod: cols * 2,
			barID:       uint64(iy+cols) + 101,
			isSecondary: true,
		}
	}

	return tshojSample{
		woodMask: 0,
		height:   0.20,
		crevice:  crevice,
	}
}

// tshojEvalAsanoha evaluates the traditional Japanese Kumiko hemp-leaf (asanoha)
// geometric star lattice on a strictly periodic rectangular fundamental domain.
func tshojEvalAsanoha(u, v float64, repeat int, aa float64) tshojSample {
	// Fundamental cell: cols = repeat*2 horizontal triangle bases, rows = repeat vertical double-rows.
	// Each double-row contains an unshifted triangle row (y in [0, 0.5)) and a half-shifted row (y in [0.5, 1)).
	cols := repeat * 2
	rows := repeat
	colsF := float64(cols)
	rowsF := float64(rows)

	gx := u * colsF
	gy := v * rowsF

	rowBand := int(math.Floor(gy * 2.0))
	isOddBand := tshojMod(rowBand, 2) == 1

	// Local vertical coordinate within the triangle band in [0, 1).
	ty := gy*2.0 - math.Floor(gy*2.0)

	// Shift alternate triangle bands by 0.5 in X so vertices form a seamless rhombic/triangular lattice.
	sx := gx
	if isOddBand {
		sx += 0.5
	}
	cellX := int(math.Floor(sx))
	tx := sx - math.Floor(sx) // [0, 1)

	// Split the 1x1 band cell into upward and downward triangles:
	//   Upward triangle:   A=(0,0), B=(1,0), C=(0.5,1) -> inside when ty <= 2*tx and ty <= 2*(1-tx)
	//   Downward left:     (0,0), (0.5,1), (-0.5,1)
	//   Downward right:    (1,0), (1.5,1), (0.5,1)
	var ax, ay, bx, by, cx, cy float64
	var triID uint64
	rowBandWrapped := tshojMod(rowBand, rows*2)
	cellXWrapped := tshojMod(cellX, cols)

	if ty <= 2.0*tx && ty <= 2.0*(1.0-tx) {
		ax, ay = 0.0, 0.0
		bx, by = 1.0, 0.0
		cx, cy = 0.5, 1.0
		triID = uint64(rowBandWrapped*cols*2 + cellXWrapped*2)
	} else if tx < 0.5 {
		ax, ay = 0.0, 0.0
		bx, by = 0.5, 1.0
		cx, cy = -0.5, 1.0
		triID = uint64(rowBandWrapped*cols*2 + cellXWrapped*2 + 1)
	} else {
		ax, ay = 1.0, 0.0
		bx, by = 1.5, 1.0
		cx, cy = 0.5, 1.0
		triID = uint64(rowBandWrapped*cols*2 + tshojMod(cellX+1, cols)*2 + 1)
	}

	// Triangle centroid G where the three internal asanoha ribs meet.
	centX := (ax + bx + cx) / 3.0
	centY := (ay + by + cy) / 3.0

	// Compute distances in local isotropic triangle-cell units (1 cell = 1/(repeat*2) UV).
	dOuter1, tOuter1 := tshojSegDist(tx, ty, ax, ay, bx, by)
	dOuter2, tOuter2 := tshojSegDist(tx, ty, bx, by, cx, cy)
	dOuter3, tOuter3 := tshojSegDist(tx, ty, cx, cy, ax, ay)

	dOuter := dOuter1
	tOuter := tOuter1
	outerEdgeID := uint64(0)
	if dOuter2 < dOuter {
		dOuter = dOuter2
		tOuter = tOuter2
		outerEdgeID = 1
	}
	if dOuter3 < dOuter {
		dOuter = dOuter3
		tOuter = tOuter3
		outerEdgeID = 2
	}

	dInner1, tInner1 := tshojSegDist(tx, ty, centX, centY, ax, ay)
	dInner2, tInner2 := tshojSegDist(tx, ty, centX, centY, bx, by)
	dInner3, tInner3 := tshojSegDist(tx, ty, centX, centY, cx, cy)

	dInner := dInner1
	tInner := tInner1
	innerEdgeID := uint64(0)
	if dInner2 < dInner {
		dInner = dInner2
		tInner = tInner2
		innerEdgeID = 1
	}
	if dInner3 < dInner {
		dInner = dInner3
		tInner = tInner3
		innerEdgeID = 2
	}

	// Convert cell-space AA to local triangle units.
	localAA := aa * colsF
	outerHalf := 0.044
	innerHalf := 0.030
	outerBevel := math.Max(localAA, outerHalf*0.32)
	innerBevel := math.Max(localAA, innerHalf*0.32)

	maskOuter, profOuter := tshojBarProfile(dOuter, outerHalf, outerBevel)
	maskInner, profInner := tshojBarProfile(dInner, innerHalf, innerBevel)

	crevOuter := (1.0 - tshojSmoothstep(outerHalf, outerHalf+0.12, dOuter)) * (1.0 - maskOuter)
	crevInner := (1.0 - tshojSmoothstep(innerHalf, innerHalf+0.09, dInner)) * (1.0 - maskInner)
	crevice := tshojClamp01(crevOuter*0.9 + crevInner*0.75)

	// Outer jigumi framework sits slightly taller than the inner asanoha ha (leaf) ribs.
	hOuter := 0.72 + 0.22*profOuter
	hInner := 0.63 + 0.18*profInner

	if maskOuter >= maskInner && maskOuter > 0.001 {
		return tshojSample{
			woodMask:    maskOuter,
			height:      hOuter,
			crevice:     crevice,
			grainCoordU: tOuter,
			grainCoordV: dOuter / outerHalf,
			grainPeriod: 2,
			barID:       triID*3 + outerEdgeID + 1,
			isSecondary: false,
		}
	}
	if maskInner > 0.001 {
		return tshojSample{
			woodMask:    maskInner,
			height:      hInner,
			crevice:     crevice,
			grainCoordU: tInner,
			grainCoordV: dInner / innerHalf,
			grainPeriod: 2,
			barID:       triID*3 + innerEdgeID + 5000,
			isSecondary: true,
		}
	}

	return tshojSample{
		woodMask: 0,
		height:   0.20,
		crevice:  crevice,
	}
}

// tshojEvalKoshi evaluates dense vertical Kyoto machiya slatted wooden lattice
// screens (koshi-ko) with horizontal cross-tie rails (nuki) over deeply recessed paper.
func tshojEvalKoshi(u, v float64, repeat int, aa float64) tshojSample {
	slats := repeat * 4
	rails := repeat
	slatsF := float64(slats)
	railsF := float64(rails)

	gx := u * slatsF
	gy := v * railsF

	ix := tshojMod(int(math.Floor(gx+0.5)), slats)
	iy := tshojMod(int(math.Floor(gy+0.5)), rails)

	dx := math.Abs(gx - math.Round(gx))
	dy := math.Abs(gy - math.Round(gy))

	distSlat := dx / slatsF
	distRail := dy / railsF

	// Dense vertical slats occupy ~58% of pitch width; cross-tie rails are spaced horizontally.
	slatHalfUV := 0.29 / slatsF
	railHalfUV := 0.065 / railsF
	slatBevel := math.Max(aa, slatHalfUV*0.24)
	railBevel := math.Max(aa, railHalfUV*0.26)

	maskSlat, profSlat := tshojBarProfile(distSlat, slatHalfUV, slatBevel)
	maskRail, profRail := tshojBarProfile(distRail, railHalfUV, railBevel)

	// Deep vertical shadow channels between closely spaced slats.
	crevSlat := (1.0 - tshojSmoothstep(slatHalfUV, slatHalfUV+0.19/slatsF, distSlat)) * (1.0 - maskSlat)
	crevRail := (1.0 - tshojSmoothstep(railHalfUV, railHalfUV+railHalfUV*2.2, distRail)) * (1.0 - maskRail)
	crevice := tshojClamp01(0.28*(1.0-maskSlat) + crevSlat*0.72 + crevRail*0.45)

	// Vertical slats sit proud of the horizontal cross-tie nuki rails.
	hSlat := 0.74 + 0.22*profSlat
	hRail := 0.56 + 0.16*profRail

	if maskSlat > 0.001 && (maskSlat >= maskRail || hSlat > hRail) {
		return tshojSample{
			woodMask:    maskSlat,
			height:      hSlat,
			crevice:     crevice,
			grainCoordU: v,
			grainCoordV: distSlat / math.Max(slatHalfUV, 1e-6),
			grainPeriod: rails * 3,
			barID:       uint64(ix) + 1,
			isSecondary: false,
		}
	}
	if maskRail > 0.001 {
		return tshojSample{
			woodMask:    maskRail,
			height:      hRail,
			crevice:     crevice,
			grainCoordU: u,
			grainCoordV: distRail / math.Max(railHalfUV, 1e-6),
			grainPeriod: slats,
			barID:       uint64(iy+slats) + 201,
			isSecondary: true,
		}
	}

	return tshojSample{
		woodMask: 0,
		height:   0.14,
		crevice:  crevice,
	}
}

// tshojBarProfile returns (mask, chamferProfile) in [0,1] for distance d from bar centerline.
func tshojBarProfile(d, halfWidth, bevel float64) (float64, float64) {
	mask := 1.0 - tshojSmoothstep(halfWidth-bevel*0.5, halfWidth+bevel*0.5, d)
	if mask <= 0 {
		return 0, 0
	}
	// Flat crown with crisp chamfered shoulders near the outer edges.
	edgeStart := math.Max(0, halfWidth-bevel*1.35)
	chamfer := 1.0 - tshojSmoothstep(edgeStart, halfWidth+bevel*0.35, d)
	// Subtle crown arch for natural planed-wood reflection.
	crown := 1.0 - 0.12*(d/math.Max(halfWidth, 1e-6))*(d/math.Max(halfWidth, 1e-6))
	return mask, tshojClamp01(chamfer * crown)
}

// tshojEvalWashi synthesizes handmade mulberry (kozo) washi paper with organic pulp clouds,
// criss-crossing bast fibers, and age/foxing wear.
func tshojEvalWashi(u, v float64, repeat int, wear float64, seed uint64, pal tshojPalette) (tshojRGB, float64, float64) {
	basePeriod := repeat * 2
	if basePeriod < 4 {
		basePeriod = 4
	}

	// Translucent organic pulp density variation.
	pulp := tshojPeriodicFBM(u, v, basePeriod, basePeriod, 3, seed^0x1a2b3c)

	// Fine criss-crossing kozo mulberry bast fibers using sheared integer-periodic noise.
	f1 := tshojPeriodicNoise(u, v, basePeriod*2, basePeriod*10, seed^0x4d5e6f)
	f2 := tshojPeriodicNoise(u, v, basePeriod*10, basePeriod*2, seed^0x7a8b9c)
	// Integer-sheared diagonal coordinates (u+v, u-v) stay strictly 1-periodic in both u and v.
	d1 := tshojPeriodicNoise(tshojFrac(u+v), tshojFrac(u-v), basePeriod*3, basePeriod*9, seed^0xa1b2c3)
	d2 := tshojPeriodicNoise(tshojFrac(u-v), tshojFrac(u+v), basePeriod*3, basePeriod*9, seed^0xd4e5f6)

	fiberStrand := math.Max(
		tshojSmoothstep(0.68, 0.94, f1)*0.7+tshojSmoothstep(0.68, 0.94, f2)*0.7,
		tshojSmoothstep(0.72, 0.95, d1)*0.85+tshojSmoothstep(0.72, 0.95, d2)*0.85,
	)
	fiberStrand = tshojClamp01(fiberStrand)

	// Subtle paper grain micro-texture.
	grain := tshojPeriodicNoise(u, v, basePeriod*12, basePeriod*12, seed^0x314159)

	col := tshojLerpRGB(pal.paperBase, pal.paperFiber, 0.35*(pulp-0.5)+0.42*fiberStrand+0.06*(grain-0.5))

	// Aging, warm tea-stain yellowing, and foxing specks driven by wear.
	ageHeightDelta := 0.0
	if wear > 0 {
		stain := tshojPeriodicFBM(u, v, repeat, repeat, 3, seed^0x55aa55)
		foxing := tshojSmoothstep(0.84-0.14*wear, 0.96, tshojPeriodicNoise(u, v, basePeriod*8, basePeriod*8, seed^0x996633))
		ageAmt := tshojClamp01(wear*(0.32+0.55*stain) + foxing*wear*0.55)
		col = tshojLerpRGB(col, pal.paperAge, ageAmt*0.62)
		ageHeightDelta = (stain - 0.5) * 0.025 * wear
	}

	height := 0.19 + 0.028*(pulp-0.5) + 0.022*fiberStrand + 0.010*(grain-0.5) + ageHeightDelta
	rough := pal.paperRough + 0.06*(1.0-fiberStrand) + 0.05*(grain-0.5) + 0.07*wear

	return col, tshojClamp01(height), tshojClamp01(rough)
}

// tshojEvalWood synthesizes straight-grained hinoki/cedar/basswood timber along each lattice bar.
func tshojEvalWood(samp tshojSample, wear float64, seed uint64, pal tshojPalette) (tshojRGB, float64, float64) {
	periodL := samp.grainPeriod
	if periodL < 2 {
		periodL = 2
	}
	// Coordinate along bar length (periodic) and across bar width.
	uL := tshojFrac(samp.grainCoordU)
	vW := tshojClamp01(samp.grainCoordV)

	barSeed := seed ^ (samp.barID * 0x9e3779b97f4a7c15)
	barTone := tshojHash1(samp.barID, seed^0x7171) - 0.5

	// Elongated straight wood grain fibers + subtle growth ring bands.
	streak := tshojPeriodicNoise(uL, vW*0.5, periodL, 6, barSeed^0x1111)
	fineGrain := tshojPeriodicNoise(uL, vW*0.5, periodL*4, 14, barSeed^0x2222)
	ringPhase := vW*3.2 + streak*1.4 + barTone*2.0
	rings := 0.5 + 0.5*math.Sin(ringPhase*math.Pi*2.0)

	grainMix := tshojClamp01(0.45*rings + 0.35*streak + 0.20*fineGrain)
	col := tshojLerpRGB(pal.woodDark, pal.woodLight, grainMix)
	col = tshojScaleRGB(col, 1.0+barTone*0.12)

	// Slight edge darkening along chamfered shoulders.
	edgeFactor := tshojSmoothstep(0.68, 1.0, vW)
	col = tshojLerpRGB(col, pal.woodEdge, edgeFactor*(0.24+0.25*wear))

	// Wear patina and fine handling scuffs.
	if wear > 0 {
		patina := tshojPeriodicNoise(uL, vW*0.5, periodL*2, 4, barSeed^0x3333)
		col = tshojLerpRGB(col, pal.woodEdge, wear*0.26*patina)
	}

	heightDelta := (fineGrain-0.5)*0.022 + (rings-0.5)*0.012
	rough := pal.woodRough + (1.0-grainMix)*0.11 + edgeFactor*0.05 + wear*0.14*(fineGrain-0.3)

	return col, heightDelta, tshojClamp01(rough)
}

// tshojSegDist returns the Euclidean distance from point (px,py) to line segment (ax,ay)-(bx,by)
// and the clamped projection parameter t in [0,1].
func tshojSegDist(px, py, ax, ay, bx, by float64) (float64, float64) {
	abx := bx - ax
	aby := by - ay
	apx := px - ax
	apy := py - ay
	denom := abx*abx + aby*aby
	if denom <= 1e-12 {
		return math.Hypot(apx, apy), 0
	}
	t := tshojClamp01((apx*abx + apy*aby) / denom)
	dx := apx - abx*t
	dy := apy - aby*t
	return math.Hypot(dx, dy), t
}

func tshojPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tshojPeriodicNoise(u, v, px<<i, py<<i, seed^uint64(i*0x51a7+17))
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tshojPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := tshojMod(int(math.Floor(x)), px)
	y0 := tshojMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tshojHash2(uint64(x0), uint64(y0), seed)
	n10 := tshojHash2(uint64(x1), uint64(y0), seed)
	n01 := tshojHash2(uint64(x0), uint64(y1), seed)
	n11 := tshojHash2(uint64(x1), uint64(y1), seed)

	nx0 := tshojLerp(n00, n10, sx)
	nx1 := tshojLerp(n01, n11, sx)
	return tshojLerp(nx0, nx1, sy)
}

func tshojHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tshojHash2(x, y, seed uint64) float64 {
	return tshojHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tshojSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += tshojRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tshojRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tshojRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tshojWritePNG(path string, img image.Image) error {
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

func tshojMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tshojFrac(x float64) float64 {
	return x - math.Floor(x)
}

func tshojLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tshojLerpRGB(a, b tshojRGB, t float64) tshojRGB {
	return tshojRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tshojScaleRGB(c tshojRGB, s float64) tshojRGB {
	return tshojRGB{
		r: c.r * s,
		g: c.g * s,
		b: c.b * s,
	}
}

func tshojSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tshojClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tshojClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tshojToByte(v float64) uint8 {
	v = tshojClamp01(v)
	return uint8(math.Round(v * 255.0))
}
