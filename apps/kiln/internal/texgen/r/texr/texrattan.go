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
	trttnDefaultSize   = 512
	trttnMinSize       = 16
	trttnMaxSize       = 4096
	trttnDefaultRepeat = 6
	trttnMinRepeat     = 1
	trttnMaxRepeat     = 32
	trttnDefaultWear   = 0.15
	trttnDefaultSeed   = int64(42)
)

var trttnStyles = []string{"cane", "wicker", "herringbone"}
var trttnTints = []string{"natural", "honey", "walnut", "bleached", "ebony"}

var TexrattanCommand = &clikit.Command{
	Name:    "texrattan",
	Summary: "Synthesize seamless procedural woven rattan, wicker, and Viennese cane PBR textures (albedo, normal, roughness, AO, height)",
	Define:  trttnDefine,
}

type trttnResult struct {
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

type trttnOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type trttnMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type trttnRGB struct {
	r, g, b float64
}

type trttnPalette struct {
	crown  trttnRGB
	mid    trttnRGB
	edge   trttnRGB
	void   trttnRGB
	fray   trttnRGB
	glossy float64
}

type trttnOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func trttnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", "cane", "woven rattan `style` ("+strings.Join(trttnStyles, ", ")+")")
	size := clikit.SizeVar(fs, trttnDefaultSize, trttnMinSize, trttnMaxSize)
	fs.IntVar(&repeat, "repeat", trttnDefaultRepeat, fmt.Sprintf("weave pattern `repeats` per tile (%d..%d)", trttnMinRepeat, trttnMaxRepeat))
	fs.StringVar(&tint, "tint", "natural", "rattan finish `tint` ("+strings.Join(trttnTints, ", ")+")")
	fs.Float64Var(&wear, "wear", trttnDefaultWear, "surface `wear`, fiber fray, and patina aging factor (0..1)")
	fs.Int64Var(&seed, "seed", trttnDefaultSeed, "deterministic integer `seed` for strand and fiber variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex rattan takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex rattan requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !trttnContains(trttnStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(trttnStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !trttnContains(trttnTints, tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(trttnTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < trttnMinRepeat || repeat > trttnMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", trttnMinRepeat, trttnMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := trttnOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := trttnSynthesize(opts)
		paths := trttnResolvePaths(outPrefix)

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
			if err := trttnWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := trttnResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texrattan"},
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

func trttnContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func trttnResolvePaths(outPrefix string) trttnOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return trttnOutputPaths{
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
	return trttnOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func trttnWritePNG(path string, img *image.NRGBA) error {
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

func trttnPaletteForTint(tint string) trttnPalette {
	switch tint {
	case "honey":
		return trttnPalette{
			crown:  trttnRGB{0.82, 0.56, 0.25},
			mid:    trttnRGB{0.68, 0.42, 0.16},
			edge:   trttnRGB{0.44, 0.25, 0.09},
			void:   trttnRGB{0.08, 0.05, 0.02},
			fray:   trttnRGB{0.86, 0.72, 0.48},
			glossy: 0.72,
		}
	case "walnut":
		return trttnPalette{
			crown:  trttnRGB{0.46, 0.31, 0.19},
			mid:    trttnRGB{0.34, 0.22, 0.13},
			edge:   trttnRGB{0.20, 0.12, 0.07},
			void:   trttnRGB{0.05, 0.03, 0.02},
			fray:   trttnRGB{0.58, 0.44, 0.30},
			glossy: 0.58,
		}
	case "bleached":
		return trttnPalette{
			crown:  trttnRGB{0.87, 0.82, 0.72},
			mid:    trttnRGB{0.77, 0.71, 0.60},
			edge:   trttnRGB{0.57, 0.51, 0.42},
			void:   trttnRGB{0.10, 0.09, 0.07},
			fray:   trttnRGB{0.92, 0.89, 0.82},
			glossy: 0.34,
		}
	case "ebony":
		return trttnPalette{
			crown:  trttnRGB{0.21, 0.19, 0.17},
			mid:    trttnRGB{0.14, 0.13, 0.11},
			edge:   trttnRGB{0.08, 0.07, 0.06},
			void:   trttnRGB{0.025, 0.022, 0.020},
			fray:   trttnRGB{0.34, 0.31, 0.27},
			glossy: 0.52,
		}
	default: // natural
		return trttnPalette{
			crown:  trttnRGB{0.80, 0.65, 0.42},
			mid:    trttnRGB{0.69, 0.53, 0.31},
			edge:   trttnRGB{0.48, 0.35, 0.19},
			void:   trttnRGB{0.09, 0.06, 0.03},
			fray:   trttnRGB{0.88, 0.79, 0.61},
			glossy: 0.55,
		}
	}
}

func trttnSynthesize(opts trttnOptions) trttnMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]trttnRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	pal := trttnPaletteForTint(opts.Tint)

	switch opts.Style {
	case "wicker":
		trttnSynthesizeWicker(opts, pal, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	case "herringbone":
		trttnSynthesizeHerringbone(opts, pal, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	default: // cane
		trttnSynthesizeCane(opts, pal, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.8
	switch opts.Style {
	case "wicker":
		normalStrength = 3.2
	case "herringbone":
		normalStrength = 2.5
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

			nx := -dx + anisoX[idx]*0.08
			ny := -dy + anisoY[idx]*0.08
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: trttnToByte(nx*0.5 + 0.5),
				G: trttnToByte(ny*0.5 + 0.5),
				B: trttnToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := trttnClamp01((localMean - hC) * 2.4)
			ao := trttnClamp01(1.0 - cavityBuf[idx]*0.74 - crevice*0.26)
			aoByte := trttnToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := trttnToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := trttnClamp01(roughBuf[idx])
			rByte := trttnToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := trttnClamp01(c.r)
			gC := trttnClamp01(c.g)
			bC := trttnClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: trttnToByte(rC),
				G: trttnToByte(gC),
				B: trttnToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := trttnSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return trttnMaps{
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

type trttnStrandSample struct {
	hit      bool
	z        float64
	arch     float64
	t        float64
	along    float64
	strandID int
	dirX     float64
	dirY     float64
	periodA  int
}

// trttnSynthesizeCane builds a classic 6-way Viennese open-hole radio-weave cane pattern:
// paired horizontal strands, paired vertical strands, and alternating +/-45 degree diagonals
// framing dark recessed octagonal openings.
func trttnSynthesizeCane(
	opts trttnOptions,
	pal trttnPalette,
	heights, anisoX, anisoY []float64,
	albedoBuf []trttnRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	repF := float64(rep)
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	invSqrt2 := 1.0 / math.Sqrt2

	const (
		pairOffset = 0.125
		hwHV       = 0.068
		hwDiag     = 0.058
	)

	var strands [6]trttnStrandSample

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// Subtle periodic hand-woven organic wobble.
			wobbleAmp := 0.011 + 0.008*opts.Wear
			wx := (trttnPeriodicFBM(u, v, rep*2, rep*2, 2, opts.Seed+11) - 0.5) * wobbleAmp
			wy := (trttnPeriodicFBM(u, v, rep*2, rep*2, 2, opts.Seed+23) - 0.5) * wobbleAmp

			cx := (u + wx) * repF
			cy := (v + wy) * repF

			// 0: Horizontal A (y = k + pairOffset)
			strands[0] = trttnEvalCaneStrand(cy-pairOffset, cx, hwHV, 1.0, 0.56+0.11*math.Cos(2*math.Pi*(cx-pairOffset)), rep, 0, 1, 0)
			// 1: Horizontal B (y = k - pairOffset)
			strands[1] = trttnEvalCaneStrand(cy+pairOffset, cx, hwHV, 1.0, 0.56-0.11*math.Cos(2*math.Pi*(cx-pairOffset)), rep, 1, 1, 0)
			// 2: Vertical A (x = k + pairOffset)
			strands[2] = trttnEvalCaneStrand(cx-pairOffset, cy, hwHV, 1.0, 0.56-0.11*math.Cos(2*math.Pi*(cy-pairOffset)), rep, 2, 0, 1)
			// 3: Vertical B (x = k - pairOffset)
			strands[3] = trttnEvalCaneStrand(cx+pairOffset, cy, hwHV, 1.0, 0.56+0.11*math.Cos(2*math.Pi*(cy-pairOffset)), rep, 3, 0, 1)
			// 4: Diagonal +45 (x - y = k + 0.5)
			alongD1 := (cx + cy) * 0.5
			strands[4] = trttnEvalCaneStrand(cx-cy-0.5, alongD1, hwDiag, invSqrt2, 0.60+0.13*math.Sin(2*math.Pi*alongD1), rep, 4, invSqrt2, invSqrt2)
			// 5: Diagonal -45 (x + y = k + 0.5)
			alongD2 := (cx - cy) * 0.5
			strands[5] = trttnEvalCaneStrand(cx+cy-0.5, alongD2, hwDiag, invSqrt2, 0.60-0.13*math.Sin(2*math.Pi*alongD2), rep, 5, invSqrt2, -invSqrt2)

			bestIdx := -1
			bestZ := -1.0
			secondZ := -1.0
			for k := 0; k < 6; k++ {
				if !strands[k].hit {
					continue
				}
				if strands[k].z > bestZ {
					secondZ = bestZ
					bestZ = strands[k].z
					bestIdx = k
				} else if strands[k].z > secondZ {
					secondZ = strands[k].z
				}
			}

			if bestIdx < 0 {
				// Recessed octagonal void behind the open cane mesh.
				voidNoise := trttnPeriodicFBM(u, v, rep*4, rep*4, 2, opts.Seed+71)
				heights[idx] = 0.03 + 0.025*voidNoise
				albedoBuf[idx] = trttnScaleRGB(pal.void, 0.85+0.30*voidNoise)
				roughBuf[idx] = trttnClamp01(0.92 + 0.05*voidNoise)
				cavityBuf[idx] = 0.94
				continue
			}

			win := strands[bestIdx]
			col, rough, hAdj, cav, ax, ay := trttnShadeStrand(
				win, secondZ, u, v, rep, pal, opts.Wear, opts.Seed, 0.28,
			)

			heights[idx] = trttnClamp01(win.z + hAdj)
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cav
			anisoX[idx] = ax
			anisoY[idx] = ay
		}
	}
}

func trttnEvalCaneStrand(
	coordAcross, coordAlong, halfWidth, distScale, baseZ float64,
	rep, family int,
	dirX, dirY float64,
) trttnStrandSample {
	nearest := math.Floor(coordAcross + 0.5)
	d := (coordAcross - nearest) * distScale
	if math.Abs(d) >= halfWidth {
		return trttnStrandSample{}
	}
	t := d / halfWidth
	arch := math.Pow(math.Max(0, 1.0-t*t), 0.68)
	strandIdx := trttnModInt(int(nearest), rep)
	return trttnStrandSample{
		hit:      true,
		z:        baseZ + 0.25*arch,
		arch:     arch,
		t:        t,
		along:    coordAlong,
		strandID: family*1024 + strandIdx,
		dirX:     dirX,
		dirY:     dirY,
		periodA:  rep,
	}
}

// trttnSynthesizeWicker builds a dense basketweave with horizontal rounded reeds
// weaving over and under vertical ribs, with organic fiber striations and crevice AO.
func trttnSynthesizeWicker(
	opts trttnOptions,
	pal trttnPalette,
	heights, anisoX, anisoY []float64,
	albedoBuf []trttnRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	cols := rep * 2
	rows := rep * 4
	colsF := float64(cols)
	rowsF := float64(rows)
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			wobbleAmp := 0.008 + 0.006*opts.Wear
			wx := (trttnPeriodicFBM(u, v, cols, rows, 2, opts.Seed+31) - 0.5) * wobbleAmp
			wy := (trttnPeriodicFBM(u, v, cols, rows, 2, opts.Seed+47) - 0.5) * wobbleAmp

			gx := (u+wx)*colsF + 0.5
			gy := (v+wy)*rowsF + 0.5

			colIdx := int(math.Floor(gx))
			rowIdx := int(math.Floor(gy))
			fx := gx - float64(colIdx)
			fy := gy - float64(rowIdx)

			colWrapped := trttnModInt(colIdx, cols)
			rowWrapped := trttnModInt(rowIdx, rows)

			// Horizontal reed course across the row.
			tReed := (fy - 0.5) / 0.48
			var reed trttnStrandSample
			if math.Abs(tReed) < 1.0 {
				archR := math.Pow(math.Max(0, 1.0-tReed*tReed), 0.72)
				// Reed arches over even (col+row) ribs and dips under odd (col+row) ribs.
				phase := float64(rowWrapped & 1)
				wave := math.Cos(math.Pi * (gx - 0.5 - phase))
				zReed := 0.50 + 0.19*wave + 0.26*archR
				reed = trttnStrandSample{
					hit:      true,
					z:        zReed,
					arch:     archR,
					t:        tReed,
					along:    gx,
					strandID: 10000 + rowWrapped,
					dirX:     1,
					dirY:     0,
					periodA:  cols,
				}
			}

			// Vertical stake/rib centered at fx = 0.5.
			tRib := (fx - 0.5) / 0.30
			var rib trttnStrandSample
			if math.Abs(tRib) < 1.0 {
				archV := math.Pow(math.Max(0, 1.0-tRib*tRib), 0.75)
				// Rib rises where horizontal reed dips.
				phase := float64(rowWrapped & 1)
				ribWave := -math.Cos(math.Pi * (gx - 0.5 - phase))
				zRib := 0.48 + 0.12*ribWave + 0.24*archV
				rib = trttnStrandSample{
					hit:      true,
					z:        zRib,
					arch:     archV,
					t:        tRib,
					along:    gy,
					strandID: 20000 + colWrapped,
					dirX:     0,
					dirY:     1,
					periodA:  rows,
				}
			}

			var win trttnStrandSample
			secondZ := -1.0
			if reed.hit && (!rib.hit || reed.z >= rib.z) {
				win = reed
				if rib.hit {
					secondZ = rib.z
				}
			} else if rib.hit {
				win = rib
				if reed.hit {
					secondZ = reed.z
				}
			}

			if !win.hit {
				// Tight dark gap between reed courses.
				gapNoise := trttnPeriodicFBM(u, v, cols*2, rows*2, 2, opts.Seed+83)
				heights[idx] = 0.10 + 0.03*gapNoise
				albedoBuf[idx] = trttnScaleRGB(pal.void, 0.90+0.25*gapNoise)
				roughBuf[idx] = 0.92
				cavityBuf[idx] = 0.90
				continue
			}

			col, rough, hAdj, cav, ax, ay := trttnShadeStrand(
				win, secondZ, u, v, rep, pal, opts.Wear, opts.Seed, 0.36,
			)
			// Slightly warmer tonal shift on horizontal reeds vs vertical stakes.
			if win.dirX > 0.5 {
				col.r *= 1.03
				col.g *= 1.01
			} else {
				col.r *= 0.93
				col.g *= 0.92
				col.b *= 0.91
			}

			heights[idx] = trttnClamp01(win.z + hAdj)
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = cav
			anisoX[idx] = ax
			anisoY[idx] = ay
		}
	}
}

// trttnSynthesizeHerringbone builds a tight interlocking 2-over-2 diagonal twill
// rattan matting weave with glossy outer rind highlights and crisp crevice AO.
func trttnSynthesizeHerringbone(
	opts trttnOptions,
	pal trttnPalette,
	heights, anisoX, anisoY []float64,
	albedoBuf []trttnRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	grid := rep * 8
	gridF := float64(grid)
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			wobbleAmp := 0.004 + 0.004*opts.Wear
			wx := (trttnPeriodicFBM(u, v, rep*4, rep*4, 2, opts.Seed+53) - 0.5) * wobbleAmp
			wy := (trttnPeriodicFBM(u, v, rep*4, rep*4, 2, opts.Seed+67) - 0.5) * wobbleAmp

			gx := (u+wx)*gridF + 0.5
			gy := (v+wy)*gridF + 0.5

			ix := int(math.Floor(gx))
			iy := int(math.Floor(gy))
			fx := gx - float64(ix)
			fy := gy - float64(iy)

			ixWrap := trttnModInt(ix, grid)
			iyWrap := trttnModInt(iy, grid)

			cx := ixWrap % 8
			var phase int
			var slope int
			if cx < 4 {
				phase = trttnModInt(cx+iyWrap, 4)
				slope = 1
			} else {
				phase = trttnModInt((7-cx)+iyWrap+2, 4)
				slope = -1
			}

			isWarp := phase < 2
			const bevelGap = 0.045

			var win trttnStrandSample
			var spanT float64
			if isWarp {
				// Vertical split-cane strip spanning 2 vertical cells (phase 0 -> 1).
				across := (fx - 0.5) / (0.5 - bevelGap)
				if math.Abs(across) < 1.0 {
					arch := math.Pow(math.Max(0, 1.0-across*across), 0.42)
					spanPos := (float64(phase) + fy) * 0.5
					spanT = math.Sin(math.Pi * spanPos)
					z := 0.34 + 0.24*spanT + 0.28*arch
					win = trttnStrandSample{
						hit:      true,
						z:        z,
						arch:     arch,
						t:        across,
						along:    gy,
						strandID: 30000 + ixWrap,
						dirX:     0,
						dirY:     1,
						periodA:  grid,
					}
				}
			} else {
				// Horizontal split-cane strip spanning 2 horizontal cells (phase 2 -> 3).
				across := (fy - 0.5) / (0.5 - bevelGap)
				if math.Abs(across) < 1.0 {
					arch := math.Pow(math.Max(0, 1.0-across*across), 0.42)
					var spanPos float64
					if slope > 0 {
						spanPos = (float64(phase-2) + fx) * 0.5
					} else {
						spanPos = (float64(3-phase) + fx) * 0.5
					}
					spanT = math.Sin(math.Pi * trttnClamp01(spanPos))
					z := 0.34 + 0.24*spanT + 0.28*arch
					win = trttnStrandSample{
						hit:      true,
						z:        z,
						arch:     arch,
						t:        across,
						along:    gx,
						strandID: 40000 + iyWrap,
						dirX:     1,
						dirY:     0,
						periodA:  grid,
					}
				}
			}

			if !win.hit {
				// Sharp dark crevice between interlocking split-cane strips.
				gapNoise := trttnPeriodicFBM(u, v, rep*8, rep*8, 2, opts.Seed+97)
				heights[idx] = 0.14 + 0.03*gapNoise
				albedoBuf[idx] = trttnScaleRGB(pal.void, 1.15+0.25*gapNoise)
				roughBuf[idx] = 0.88
				cavityBuf[idx] = 0.88
				continue
			}

			// Simulate under-strip proximity near the ends of the 2-cell over-span.
			pseudoSecond := win.z - 0.04 - 0.22*spanT
			col, rough, hAdj, cav, ax, ay := trttnShadeStrand(
				win, pseudoSecond, u, v, rep, pal, opts.Wear, opts.Seed, 0.22,
			)

			// Split-cane outer silica rind is glossier on the crown of herringbone strips.
			rindMask := trttnSmoothstep(0.55, 0.95, win.arch) * trttnSmoothstep(0.25, 0.85, spanT)
			rough = trttnClamp01(rough - 0.14*pal.glossy*rindMask*(1.0-0.75*opts.Wear))
			// Subtle directional sheen difference between warp and weft strips.
			if isWarp {
				col = trttnScaleRGB(col, 1.02)
			} else {
				col = trttnScaleRGB(col, 0.96)
			}

			heights[idx] = trttnClamp01(win.z + hAdj)
			albedoBuf[idx] = col
			roughBuf[idx] = rough
			cavityBuf[idx] = trttnClamp01(cav + (1.0-spanT)*0.22)
			anisoX[idx] = ax
			anisoY[idx] = ay
		}
	}
}

func trttnShadeStrand(
	s trttnStrandSample,
	secondZ float64,
	u, v float64,
	rep int,
	pal trttnPalette,
	wear float64,
	seed int64,
	baseRough float64,
) (col trttnRGB, rough, hAdj, cavity, ax, ay float64) {
	// Per-strand deterministic warmth and brightness variation (strictly periodic via wrapped strandID).
	strandRand := trttnHashFloat(s.strandID, 17, seed)
	warmShift := (trttnHashFloat(s.strandID, 31, seed) - 0.5) * 0.14
	lumaShift := (strandRand - 0.5) * 0.18

	// Longitudinal vascular fiber striations along the strand.
	// Use periodic noise along the strand (period = s.periodA) and high-frequency across t.
	alongU := s.along / float64(s.periodA)
	acrossV := s.t*0.5 + 0.5
	fiberFine := trttnPeriodicFBM(alongU, acrossV, s.periodA*2, 16, 3, seed+int64(s.strandID%97)+101)
	fiberGroove := math.Sin(s.t*math.Pi*7.0 + (fiberFine-0.5)*3.2)

	// Occasional faint natural bamboo/rattan node ticks along the strand.
	nodeNoise := trttnPeriodicNoise(alongU, 0.25, s.periodA*2, 2, seed+211)
	nodeRing := trttnSmoothstep(0.84, 0.96, nodeNoise) * 0.18

	// Base color gradient from beveled edge -> mid -> bright glossy crown.
	c := trttnLerpRGB(pal.edge, pal.mid, trttnSmoothstep(0.05, 0.55, s.arch))
	c = trttnLerpRGB(c, pal.crown, trttnSmoothstep(0.45, 0.96, s.arch))

	// Apply per-strand natural organic variation.
	c.r *= 1.0 + lumaShift + warmShift*0.7
	c.g *= 1.0 + lumaShift + warmShift*0.25
	c.b *= 1.0 + lumaShift - warmShift*0.5

	// Apply longitudinal fiber striation and subtle node darkening.
	fiberMod := 1.0 + (fiberFine-0.5)*0.16 + fiberGroove*0.035 - nodeRing*0.35
	c = trttnScaleRGB(c, fiberMod)

	// Contact shadow where another strand passes closely underneath.
	contactGap := 1.0
	if secondZ > 0 {
		contactGap = trttnClamp01((s.z - secondZ) / 0.18)
	}
	edgeAO := (1.0 - trttnSmoothstep(0.0, 0.55, s.arch)) * 0.45
	overlapAO := (1.0 - contactGap) * 0.38
	cavity = trttnClamp01(edgeAO + overlapAO)

	// Subtle crevice patina darkening.
	patina := 1.0 - cavity*(0.20+0.18*wear)
	c = trttnScaleRGB(c, patina)

	// Surface wear: rubbed-off silica rind / pale fiber fray on exposed crowns.
	wearNoise := trttnPeriodicFBM(u, v, rep*4, rep*4, 3, seed+307)
	wearMask := trttnClamp01(wear * trttnSmoothstep(0.35, 0.85, s.arch) * (0.45 + 0.85*wearNoise))
	c = trttnLerpRGB(c, pal.fray, wearMask*0.42)

	// Roughness: outer bamboo/rattan rind has a natural satin-gloss sheen on the crown,
	// rougher in fiber grooves, beveled edges, and worn areas.
	crownSheen := trttnSmoothstep(0.45, 0.95, s.arch) * pal.glossy
	rough = baseRough + 0.34*(1.0-crownSheen) + (0.5-fiberFine)*0.10 + edgeAO*0.22 + wearMask*0.32 + wear*0.14
	rough = trttnClamp01(rough)

	// Micro height perturbation from fibers, nodes, and wear fray.
	hAdj = (fiberFine-0.5)*0.028 + fiberGroove*0.008 - nodeRing*0.020 - wearMask*0.015

	// Anisotropic micro-normal tilt perpendicular to strand direction.
	perpX := -s.dirY
	perpY := s.dirX
	tilt := fiberGroove*0.65 + (fiberFine-0.5)*0.55
	ax = perpX * tilt
	ay = perpY * tilt

	return c, rough, hAdj, cavity, ax, ay
}

func trttnSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		iL := img.PixOffset(0, y)
		iR := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iL+c])-float64(img.Pix[iR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(x, 0)
		iB := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iT+c])-float64(img.Pix[iB+c])) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func trttnPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	amp := 0.5
	total := 0.0
	norm := 0.0
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		total += amp * trttnPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func trttnPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := trttnModInt(x0, px)
	iy0 := trttnModInt(y0, py)
	ix1 := trttnModInt(x0+1, px)
	iy1 := trttnModInt(y0+1, py)

	n00 := trttnHashFloat(ix0, iy0, seed)
	n10 := trttnHashFloat(ix1, iy0, seed)
	n01 := trttnHashFloat(ix0, iy1, seed)
	n11 := trttnHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func trttnHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trttnModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func trttnLerpRGB(a, b trttnRGB, t float64) trttnRGB {
	return trttnRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func trttnScaleRGB(c trttnRGB, s float64) trttnRGB {
	return trttnRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func trttnSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trttnClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trttnClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trttnToByte(v float64) uint8 {
	c := trttnClamp01(v)
	return uint8(math.Round(c * 255.0))
}
