package texpa

import (
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tprqwDefaultSize   = 512
	tprqwMinSize       = 16
	tprqwMaxSize       = 4096
	tprqwDefaultStyle  = "herringbone"
	tprqwDefaultRepeat = 2
	tprqwMinRepeat     = 1
	tprqwMaxRepeat     = 16
	tprqwDefaultWear   = 0.25
	tprqwMinWear       = 0.0
	tprqwMaxWear       = 1.0
	tprqwDefaultSeed   = int64(42)
)

var tprqwStyles = []string{"herringbone", "chevron", "versailles"}

// tprqwPatternValues maps the -pattern values of gen tex parquet that draw the floors kiln gen tex parquetwood drew, before it was merged into parquet, to the parquetwood style each draws.
var tprqwPatternValues = map[string]string{
	"oak-herringbone": "herringbone",
	"walnut-chevron":  "chevron",
	"aged-versailles": "versailles",
}

// tprqwPatternNames lists tprqwPatternValues in help order.
var tprqwPatternNames = []string{"oak-herringbone", "walnut-chevron", "aged-versailles"}

// tprqwArgs are the parquet flags the wood floor patterns read.
type tprqwArgs struct {
	pattern, outDir, size, tint string
	scale                       int
	wear                        float64
	seed                        int64
	asJSON                      bool
}

type tprqwOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tprqwResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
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

type tprqwRGB struct {
	r, g, b float64
}

type tprqwMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	contrastStdDev   float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	seamlessEdgeDiff float64
}

type tprqwCellSample struct {
	plankID   uint64
	along     float64 // 0..1 along wood grain direction
	across    float64 // 0..1 across wood grain direction
	edgeDist  float64 // normalized distance to nearest seam in plank-width units
	groove    float64 // 0..1 seam groove depth mask
	bevel     float64 // 0..1 micro-bevel drop near seam
	elevation float64 // subtle per-piece height offset
	isFrame   bool    // Versailles outer frame vs interior slat
}

// tprqwRun draws a parquetwood style with parquetwood's generator into the directory -o, writing the five maps parquetwood wrote; -size N is its square size, -scale its -repeat, -color1 its -tint, and -size, -scale, -color1, -wear and -seed take its defaults and ranges when unset, so every output parquetwood wrote is written byte for byte. Parquet's single-map flags do not apply.
func tprqwRun(a *clikit.IO, set map[string]bool, styleStr string, v tprqwArgs) error {
	for _, name := range []string{"width", "height", "mode", "gap", "gloss", "color2", "gap-color", "out-height", "out-roughness", "out-mask"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -pattern %s, which writes its five maps into the directory -o", name, v.pattern)
		}
	}
	outDir := v.outDir
	w, h := tprqwDefaultSize, tprqwDefaultSize
	if set["size"] {
		var err error
		if w, h, err = clikit.ParseSize(v.size); err != nil {
			return clikit.Usagef("-size: %v", err)
		}
	}
	repeat := tprqwDefaultRepeat
	if set["scale"] {
		repeat = v.scale
	}
	tintHex := ""
	if set["color1"] {
		tintHex = v.tint
	}
	wear := tprqwDefaultWear
	if set["wear"] {
		wear = v.wear
	}
	seed := tprqwDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	asJSON := v.asJSON

	style, err := tprqwParseStyle(styleStr)
	if err != nil {
		return clikit.Usagef("-pattern: %v", err)
	}
	if err := tprqwCheckIntRange("size", w, tprqwMinSize, tprqwMaxSize); err != nil {
		return err
	}
	if err := tprqwCheckIntRange("size", h, tprqwMinSize, tprqwMaxSize); err != nil {
		return err
	}
	if err := tprqwCheckIntRange("scale", repeat, tprqwMinRepeat, tprqwMaxRepeat); err != nil {
		return err
	}
	if err := tprqwCheckFloatRange("wear", wear, tprqwMinWear, tprqwMaxWear); err != nil {
		return err
	}
	tintHex = strings.TrimSpace(tintHex)
	if tintHex != "" {
		if _, err := tprqwParseHexColor(tintHex); err != nil {
			return clikit.Usagef("-color1: %v", err)
		}
	}

	opts := tprqwOptions{
		OutDir: outDir,
		Style:  style,
		Width:  w,
		Height: h,
		Repeat: repeat,
		Tint:   tintHex,
		Wear:   wear,
		Seed:   seed,
	}

	maps, err := tprqwSynthesize(opts)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	albedoPath := filepath.Join(outDir, "albedo.png")
	normalPath := filepath.Join(outDir, "normal.png")
	roughPath := filepath.Join(outDir, "roughness.png")
	aoPath := filepath.Join(outDir, "ao.png")
	heightPath := filepath.Join(outDir, "height.png")

	outputs := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, item := range outputs {
		if err := tprqwWritePNG(item.path, item.img); err != nil {
			return err
		}
	}

	doc := tprqwResult{
		Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texparquet"},
		OutDir:           outDir,
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughPath,
		AO:               aoPath,
		Height:           heightPath,
		Resolution:       [2]int{opts.Width, opts.Height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    maps.meanLuminance,
		ContrastStdDev:   maps.contrastStdDev,
		MeanRoughness:    maps.meanRoughness,
		MeanAO:           maps.meanAO,
		MeanHeight:       maps.meanHeight,
		SeamlessEdgeDiff: maps.seamlessEdgeDiff,
	}
	if opts.Width == opts.Height {
		doc.Size = opts.Width
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
			outDir, opts.Width, opts.Height, v.pattern, opts.Repeat, opts.Wear, opts.Seed,
			maps.meanLuminance, maps.meanRoughness, maps.meanAO, maps.seamlessEdgeDiff)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

func tprqwParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "herringbone", "chevron", "versailles":
		return v, nil
	default:
		return "", fmt.Errorf("expected %s, got %q", strings.Join(tprqwStyles, ", "), s)
	}
}

func tprqwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tprqwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tprqwParseHexColor(s string) (tprqwRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tprqwRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tprqwRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tprqwRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tprqwWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tprqwSynthesize(opts tprqwOptions) (*tprqwMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintCol tprqwRGB
	if opts.Tint != "" {
		c, err := tprqwParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma   float64
		sumLumaSq float64
		sumHeight float64
		sumRough  float64
	)

	wear := opts.Wear
	rep := opts.Repeat

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			var cell tprqwCellSample
			switch opts.Style {
			case "herringbone":
				cell = tprqwSampleHerringbone(u, v, rep, seedBase)
			case "chevron":
				cell = tprqwSampleChevron(u, v, rep, seedBase)
			case "versailles":
				cell = tprqwSampleVersailles(u, v, rep, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			// Strictly periodic global wear, scuff, and patina fields.
			macroWear := tprqwTileFBM(u, v, 4, 4, 4, seedBase^0x1111)
			scuffField := tprqwTileFBM(u, v, 12, 12, 4, seedBase^0x2222)
			microNoise := tprqwTileFBM(u, v, 36, 36, 3, seedBase^0x3333)
			scratchNoise := tprqwTileFBM(u, v, 24, 6, 3, seedBase^0x4444)

			// Per-plank deterministic random parameters.
			pHash1 := tprqwHashFloat(cell.plankID ^ 0xA1B2C3D4)
			pHash2 := tprqwHashFloat(cell.plankID ^ 0x5E6F7A8B)
			pHash3 := tprqwHashFloat(cell.plankID ^ 0x99887766)
			pHash4 := tprqwHashFloat(cell.plankID ^ 0x33445566)

			// Directional wood grain evaluation in plank-local coordinates.
			grainRing, fineFiber, poreVal := tprqwWoodGrain(cell.along, cell.across, opts.Style, pHash1, pHash2, pHash3, cell.plankID)

			var earlyCol, lateCol, seamCol, scuffCol tprqwRGB
			var baseRough, glossVar, grooveDepth, bevelDepth, grainRelief, aoStrength float64

			switch opts.Style {
			case "herringbone":
				// Classic warm honey-oak parquet with satin varnished sheen.
				earlyCol = tprqwRGB{0.77, 0.56, 0.32}
				lateCol = tprqwRGB{0.52, 0.33, 0.16}
				seamCol = tprqwRGB{0.16, 0.10, 0.05}
				scuffCol = tprqwRGB{0.68, 0.53, 0.36}
				baseRough = 0.36
				glossVar = 0.06
				grooveDepth = 0.24
				bevelDepth = 0.10
				grainRelief = 0.040
				aoStrength = 0.55

			case "chevron":
				// Rich dark walnut floorboards with glossy polished lacquer.
				earlyCol = tprqwRGB{0.39, 0.23, 0.14}
				lateCol = tprqwRGB{0.18, 0.09, 0.05}
				seamCol = tprqwRGB{0.08, 0.04, 0.02}
				scuffCol = tprqwRGB{0.44, 0.31, 0.22}
				baseRough = 0.20
				glossVar = 0.05
				grooveDepth = 0.22
				bevelDepth = 0.09
				grainRelief = 0.032
				aoStrength = 0.52

			case "versailles":
				// Aged distressed amber-oak palace parquetry with dark grooved joints.
				earlyCol = tprqwRGB{0.63, 0.42, 0.21}
				lateCol = tprqwRGB{0.34, 0.19, 0.09}
				seamCol = tprqwRGB{0.10, 0.06, 0.03}
				scuffCol = tprqwRGB{0.58, 0.43, 0.27}
				baseRough = 0.52
				glossVar = 0.09
				grooveDepth = 0.34
				bevelDepth = 0.14
				grainRelief = 0.052
				aoStrength = 0.72
			}

			if hasTint {
				earlyCol = tprqwLerpRGB(earlyCol, tprqwScaleRGB(tintCol, 1.12), 0.85)
				lateCol = tprqwLerpRGB(lateCol, tprqwScaleRGB(tintCol, 0.54), 0.85)
				seamCol = tprqwLerpRGB(seamCol, tprqwScaleRGB(tintCol, 0.18), 0.55)
				scuffCol = tprqwLerpRGB(scuffCol, tprqwLerpRGB(tintCol, tprqwRGB{0.78, 0.74, 0.68}, 0.35), 0.75)
			}

			// Base wood color from growth rings + fine longitudinal fibers.
			woodCol := tprqwLerpRGB(earlyCol, lateCol, grainRing)
			woodCol = tprqwLerpRGB(woodCol, lateCol, fineFiber*0.24)

			// Subtle open wood pores darken the color slightly.
			woodCol = tprqwScaleRGB(woodCol, 1.0-poreVal*0.18)

			// Board-to-board tone and warmth variation.
			toneShift := (pHash1 - 0.5) * 0.16
			warmShift := (pHash4 - 0.5) * 0.06
			if opts.Style == "versailles" {
				toneShift *= 1.35
				if cell.isFrame {
					// Frame rails are slightly richer/deeper amber oak.
					toneShift -= 0.03
				}
			}
			woodCol = tprqwRGB{
				r: tprqwClamp(woodCol.r*(1.0+toneShift+warmShift), 0, 1),
				g: tprqwClamp(woodCol.g*(1.0+toneShift), 0, 1),
				b: tprqwClamp(woodCol.b*(1.0+toneShift-warmShift*0.8), 0, 1),
			}

			// Aged patina edge darkening near joints (strongest on Versailles).
			patinaAmt := 0.0
			if opts.Style == "versailles" {
				edgePatina := 1.0 - tprqwSmoothstep(0.04, 0.34, cell.edgeDist)
				patinaAmt = tprqwClamp(edgePatina*(0.30+0.40*wear)*(0.6+0.4*macroWear), 0, 0.75)
				woodCol = tprqwLerpRGB(woodCol, tprqwRGB{0.18, 0.10, 0.05}, patinaAmt*0.55)
			} else if wear > 0 {
				edgeDirt := (1.0 - tprqwSmoothstep(0.02, 0.18, cell.edgeDist)) * wear * 0.35
				woodCol = tprqwLerpRGB(woodCol, seamCol, edgeDirt*0.40)
			}

			// Varnish scuffing and foot-traffic wear patches.
			scuffRaw := macroWear*0.55 + scuffField*0.30 + scratchNoise*0.15
			scuffThreshold := 0.68 - 0.42*wear
			scuffMask := tprqwSmoothstep(scuffThreshold, scuffThreshold+0.26, scuffRaw) * wear
			if opts.Style == "versailles" {
				// Aged Versailles panels always carry light distressed character even at moderate wear.
				scuffMask = tprqwClamp(scuffMask+tprqwSmoothstep(0.62, 0.90, scuffRaw)*0.18, 0, 1)
			}
			// Fine micro-scratches from wear.
			microScratch := tprqwSmoothstep(0.76-0.16*wear, 0.94-0.10*wear, scratchNoise) * wear * 0.55

			woodCol = tprqwLerpRGB(woodCol, scuffCol, tprqwClamp(scuffMask*0.42+microScratch*0.28, 0, 0.65))

			// Blend plank surface into dark grooved seams.
			seamBlend := tprqwClamp(cell.groove*0.92+cell.bevel*0.22, 0, 1)
			col := tprqwLerpRGB(woodCol, seamCol, seamBlend)

			// Heightfield in [0, 1]: plank top + subtle plank elevation + wood grain relief - bevel - groove - wear abrasion.
			hVal := 0.78 + cell.elevation*0.035
			hVal += (0.5 - grainRing) * grainRelief
			hVal -= fineFiber * grainRelief * 0.35
			hVal -= poreVal * 0.024
			hVal -= cell.bevel * bevelDepth
			hVal -= cell.groove * grooveDepth
			hVal -= microScratch * 0.025
			hVal += (microNoise - 0.5) * 0.010
			hVal = tprqwClamp(hVal, 0.02, 0.99)

			// Physically calibrated roughness: satin oak, glossy walnut lacquer, aged distressed Versailles.
			rough := baseRough + (pHash2-0.5)*glossVar
			rough += grainRing * 0.05
			rough += poreVal * 0.14
			rough += scuffMask * 0.28
			rough += microScratch * 0.18
			rough += patinaAmt * 0.12
			rough += cell.bevel * 0.10
			rough += cell.groove * 0.36
			rough += (microNoise - 0.5) * 0.03
			rough = tprqwClamp(rough, 0.08, 0.96)

			aoBias := tprqwClamp(cell.groove*aoStrength+cell.bevel*0.22+poreVal*0.08+patinaAmt*0.14, 0, 0.88)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = tprqwToByte(col.r)
			albedoImg.Pix[off+1] = tprqwToByte(col.g)
			albedoImg.Pix[off+2] = tprqwToByte(col.b)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Each axis spans one tile, so the slope along it scales with that side.
	normStrX := tprqwClamp(3.2*(float64(w)/256.0), 1.5, 10.0)
	normStrY := tprqwClamp(3.2*(float64(h)/256.0), 1.5, 10.0)
	if opts.Style == "versailles" {
		normStrX *= 1.15
		normStrY *= 1.15
	}

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normStrX
			ny := -dy * normStrY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			off := normalImg.PixOffset(x, y)
			normalImg.Pix[off] = tprqwToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = tprqwToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = tprqwToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion, roughness, and height PNGs.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	aoStep1 := max(1, min(w, h)/64)
	aoStep2 := max(2, min(w, h)/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			occ := 0.0
			for _, step := range [2]int{aoStep1, aoStep2} {
				xm := (x - step + w) % w
				xp := (x + step) % w
				ym := (y - step + h) % h
				yp := (y + step) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := tprqwClamp(1.0-occ*1.65-aoBiasBuf[idx]*0.42, 0.12, 1.0)
			sumAO += aoVal

			tprqwSetGray(aoImg, x, y, aoVal)
			tprqwSetGray(roughImg, x, y, roughBuf[idx])
			tprqwSetGray(heightImg, x, y, hc)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := tprqwComputeSeamlessEdgeDiff(albedoImg)

	return &tprqwMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    tprqwRound4(meanLuma),
		contrastStdDev:   tprqwRound4(math.Sqrt(variance)),
		meanRoughness:    tprqwRound4(sumRough * invN),
		meanAO:           tprqwRound4(sumAO * invN),
		meanHeight:       tprqwRound4(sumHeight * invN),
		seamlessEdgeDiff: tprqwRound4(seamDiff),
	}, nil
}

// tprqwSampleHerringbone computes a strictly periodic interlocking 90-degree parquet block grid.
// Each plank is L=4 units long and 1 unit wide; period = 2*L*repeat in both X and Y.
func tprqwSampleHerringbone(u, v float64, repeat int, seed uint64) tprqwCellSample {
	const plankLen = 4
	period := 2 * plankLen * repeat

	px := u * float64(period)
	py := v * float64(period)

	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	m := tprqwPosMod(ix+iy, 2*plankLen)

	var dir, startX, startY int
	var along, across float64

	if m < plankLen {
		// Horizontal plank spanning L units along +X.
		dir = 0
		startX = ix - m
		startY = iy
		along = (float64(m) + fx) / float64(plankLen)
		across = fy
	} else {
		// Vertical plank spanning L units along +Y.
		dir = 1
		startX = ix
		startY = iy - (m - plankLen)
		along = (float64(m-plankLen) + fy) / float64(plankLen)
		across = fx
	}

	wStartX := tprqwPosMod(startX, period)
	wStartY := tprqwPosMod(startY, period)
	plankID := tprqwHashCoords(wStartX, wStartY, dir, seed^0x1001)

	distAcross := math.Min(across, 1.0-across)
	distAlong := math.Min(along, 1.0-along) * float64(plankLen)
	edgeDist := math.Min(distAcross, distAlong)

	groove := 1.0 - tprqwSmoothstep(0.018, 0.042, edgeDist)
	bevel := (1.0 - tprqwSmoothstep(0.030, 0.115, edgeDist)) * (1.0 - groove*0.65)
	elev := (tprqwHashFloat(plankID^0x777) - 0.5) * 2.0

	return tprqwCellSample{
		plankID:   plankID,
		along:     along,
		across:    across,
		edgeDist:  edgeDist,
		groove:    groove,
		bevel:     bevel,
		elevation: elev,
	}
}

// tprqwSampleChevron computes a strictly periodic mitered 45-degree chevron floorboard layout
// with crisp V-spine joints between alternating columns.
func tprqwSampleChevron(u, v float64, repeat int, seed uint64) tprqwCellSample {
	cols := 2 * repeat
	rows := 6 * repeat
	colW := 1.0 / float64(cols)

	colF := u * float64(cols)
	colIdx := int(math.Floor(colF))
	colLocal := colF - float64(colIdx)

	var slopeCoord, along float64
	if colIdx%2 == 0 {
		// Up-right 45-degree plank.
		slopeCoord = v - colLocal*colW
		along = colLocal
	} else {
		// Down-right 45-degree plank, meeting even column at a crisp 45-degree V-spine.
		slopeCoord = v - (1.0-colLocal)*colW
		along = 1.0 - colLocal
	}

	rowF := slopeCoord * float64(rows)
	rowIdx := int(math.Floor(rowF))
	across := rowF - float64(rowIdx)

	wCol := tprqwPosMod(colIdx, cols)
	wRow := tprqwPosMod(rowIdx, rows)
	plankID := tprqwHashCoords(wCol, wRow, wCol%2, seed^0x2002)

	// Normalize both longitudinal seam distance and V-spine miter distance to plank-width units.
	distLong := math.Min(across, 1.0-across)
	spineScale := (float64(rows) / float64(cols)) * math.Sqrt2
	distSpine := math.Min(colLocal, 1.0-colLocal) * spineScale
	edgeDist := math.Min(distLong, distSpine)

	// Make the V-spine joint slightly crisper than longitudinal plank seams.
	grooveLong := 1.0 - tprqwSmoothstep(0.020, 0.048, distLong)
	grooveSpine := 1.0 - tprqwSmoothstep(0.024, 0.056, distSpine)
	groove := math.Max(grooveLong, grooveSpine)
	bevel := (1.0 - tprqwSmoothstep(0.036, 0.13, edgeDist)) * (1.0 - groove*0.65)
	elev := (tprqwHashFloat(plankID^0x888) - 0.5) * 2.0

	return tprqwCellSample{
		plankID:   plankID,
		along:     along,
		across:    across,
		edgeDist:  edgeDist,
		groove:    groove,
		bevel:     bevel,
		elevation: elev,
	}
}

// tprqwSampleVersailles computes ornate framed square Versailles parquetry panels
// with mitered outer rails and diagonal interwoven basketweave interior slats.
func tprqwSampleVersailles(u, v float64, repeat int, seed uint64) tprqwCellSample {
	px := u * float64(repeat)
	py := v * float64(repeat)

	panelX := tprqwPosMod(int(math.Floor(px)), repeat)
	panelY := tprqwPosMod(int(math.Floor(py)), repeat)
	lx := px - math.Floor(px)
	ly := py - math.Floor(py)

	const frameW = 0.135
	inFrame := lx < frameW || lx > 1.0-frameW || ly < frameW || ly > 1.0-frameW

	if inFrame {
		// Determine which of the 4 mitered outer rails owns (lx, ly).
		dLeft := lx
		dRight := 1.0 - lx
		dTop := ly
		dBottom := 1.0 - ly

		minH := math.Min(dLeft, dRight)
		minV := math.Min(dTop, dBottom)

		var side int
		var along, across, dOuter, dInner, dMiter float64
		if minV <= minH {
			// Top or bottom horizontal rail.
			if dTop <= dBottom {
				side = 0
				across = dTop / frameW
				dOuter = dTop
				dInner = frameW - dTop
			} else {
				side = 1
				across = dBottom / frameW
				dOuter = dBottom
				dInner = frameW - dBottom
			}
			along = lx
			dMiter = (minH - minV) * (math.Sqrt2 * 0.5)
		} else {
			// Left or right vertical stile.
			if dLeft <= dRight {
				side = 2
				across = dLeft / frameW
				dOuter = dLeft
				dInner = frameW - dLeft
			} else {
				side = 3
				across = dRight / frameW
				dOuter = dRight
				dInner = frameW - dRight
			}
			along = ly
			dMiter = (minV - minH) * (math.Sqrt2 * 0.5)
		}

		// Express edge distance in frame-width units for uniform grooves.
		edgeDist := math.Min(math.Min(dOuter, dInner), dMiter) / frameW
		plankID := tprqwHashCoords(panelX*8+side, panelY*8+1, 10, seed^0x3003)

		groove := 1.0 - tprqwSmoothstep(0.032, 0.085, edgeDist)
		bevel := (1.0 - tprqwSmoothstep(0.065, 0.20, edgeDist)) * (1.0 - groove*0.65)
		elev := (tprqwHashFloat(plankID^0x555)-0.5)*1.4 + 0.15

		return tprqwCellSample{
			plankID:   plankID,
			along:     along,
			across:    across,
			edgeDist:  edgeDist,
			groove:    groove,
			bevel:     bevel,
			elevation: elev,
			isFrame:   true,
		}
	}

	// Interior diagonal interwoven basketweave slats + diamond infill squares.
	innerSpan := 1.0 - 2.0*frameW
	ix := (lx - frameW) / innerSpan // 0..1
	iy := (ly - frameW) / innerSpan // 0..1

	// Distance to interior frame boundary (in interior-cell units).
	dFrameInner := math.Min(math.Min(ix, 1.0-ix), math.Min(iy, 1.0-iy))

	// Rotate 45 degrees into diagonal weave coordinates centered at (0.5, 0.5).
	cx := ix - 0.5
	cy := iy - 0.5
	const gridN = 3.0
	su := (cx + cy) * gridN
	sv := (cx - cy) * gridN

	cu := int(math.Floor(su))
	cv := int(math.Floor(sv))
	fu := su - float64(cu)
	fv := sv - float64(cv)

	// Each unit cell has a central slat band along U and V of half-width 0.24.
	const slatHalf = 0.24
	duCenter := math.Abs(fu - 0.5)
	dvCenter := math.Abs(fv - 0.5)
	inBandU := duCenter < slatHalf // slat runs along V
	inBandV := dvCenter < slatHalf // slat runs along U

	var partType, idU, idV int
	var along, across, dLocal float64
	var elevBias float64

	switch {
	case inBandU && inBandV:
		// Interweaving crossing: checkerboard alternation decides which diagonal slat passes over.
		if tprqwPosMod(cu+cv, 2) == 0 {
			// BandU (running along V) passes OVER BandV.
			partType = 1
			idU = cu
			idV = cv / 2
			along = tprqwFract(sv * 0.5)
			across = (fu - (0.5 - slatHalf)) / (2.0 * slatHalf)
			dLocal = (slatHalf - duCenter) / (2.0 * slatHalf)
			elevBias = 0.25
		} else {
			// BandV (running along U) passes OVER BandU.
			partType = 2
			idU = cu / 2
			idV = cv
			along = tprqwFract(su * 0.5)
			across = (fv - (0.5 - slatHalf)) / (2.0 * slatHalf)
			dLocal = (slatHalf - dvCenter) / (2.0 * slatHalf)
			elevBias = 0.25
		}

	case inBandU:
		// Diagonal slat running along V, passing under crossing at fv near 0.5 +/- slatHalf.
		partType = 1
		idU = cu
		idV = cv
		along = tprqwFract(sv * 0.5)
		across = (fu - (0.5 - slatHalf)) / (2.0 * slatHalf)
		dEdgeSide := (slatHalf - duCenter) / (2.0 * slatHalf)
		dEdgeCross := (dvCenter - slatHalf) / (2.0 * slatHalf)
		dLocal = math.Min(dEdgeSide, dEdgeCross)
		elevBias = 0.05

	case inBandV:
		// Diagonal slat running along U.
		partType = 2
		idU = cu
		idV = cv
		along = tprqwFract(su * 0.5)
		across = (fv - (0.5 - slatHalf)) / (2.0 * slatHalf)
		dEdgeSide := (slatHalf - dvCenter) / (2.0 * slatHalf)
		dEdgeCross := (duCenter - slatHalf) / (2.0 * slatHalf)
		dLocal = math.Min(dEdgeSide, dEdgeCross)
		elevBias = 0.05

	default:
		// Recessed diamond infill panel nestled between the diagonal slats.
		partType = 3
		// Shift cell index so each diamond spanning a corner gets a single unified ID.
		duIdx := int(math.Floor(su + 0.5))
		dvIdx := int(math.Floor(sv + 0.5))
		idU = duIdx
		idV = dvIdx

		infillSpan := 1.0 - 2.0*slatHalf
		uIn := tprqwFract(su + 0.5)
		vIn := tprqwFract(sv + 0.5)
		if tprqwPosMod(duIdx+dvIdx, 2) == 0 {
			along = uIn
			across = vIn
		} else {
			along = vIn
			across = uIn
		}
		dU := (duCenter - slatHalf) / infillSpan
		dV := (dvCenter - slatHalf) / infillSpan
		dLocal = math.Min(dU, dV)
		elevBias = -0.25
	}

	// Scale interior frame boundary distance to match slat-width units.
	dFrameNorm := dFrameInner * gridN / (2.0 * slatHalf)
	edgeDist := math.Min(dLocal, dFrameNorm)

	plankID := tprqwHashCoords(panelX*31+idU+16, panelY*31+idV+16, partType, seed^0x3004)
	groove := 1.0 - tprqwSmoothstep(0.032, 0.092, edgeDist)
	bevel := (1.0 - tprqwSmoothstep(0.070, 0.22, edgeDist)) * (1.0 - groove*0.65)
	elev := (tprqwHashFloat(plankID^0x999)-0.5)*1.5 + elevBias

	return tprqwCellSample{
		plankID:   plankID,
		along:     along,
		across:    across,
		edgeDist:  edgeDist,
		groove:    groove,
		bevel:     bevel,
		elevation: elev,
		isFrame:   false,
	}
}

// tprqwWoodGrain synthesizes directional wood growth rings, fine fibers, and open pores
// in plank-local (along, across) coordinates.
func tprqwWoodGrain(along, across float64, style string, h1, h2, h3 float64, plankID uint64) (ring, fiber, pore float64) {
	// Unique per-plank grain window so adjacent planks never look cloned.
	offA := h1 * 17.3
	offC := h2 * 13.7

	var ringFreq, warpAmp, contrast float64
	switch style {
	case "chevron":
		// Rich, sweeping walnut heartwood cathedral rings.
		ringFreq = 5.5 + h3*3.5
		warpAmp = 1.15
		contrast = 1.25
	case "versailles":
		// Tight quarter-sawn European oak grain with pronounced rays.
		ringFreq = 7.0 + h3*4.0
		warpAmp = 0.85
		contrast = 1.10
	default:
		// Classic honey oak parquet grain.
		ringFreq = 6.2 + h3*3.6
		warpAmp = 0.95
		contrast = 1.05
	}

	// Stretch coordinates along the plank length to form elongated wood cathedral arches.
	gx := along*2.2 + offA
	gy := across*ringFreq + offC

	warp := (tprqwValueFBM(gx*0.65, gy*0.28, 3, plankID^0x11) - 0.5) * warpAmp
	ringPhase := gy + warp*2.4 + math.Sin(gx*1.35+h1*6.28)*0.45

	// Asymmetric wood growth-ring profile (sharp latewood transition, broader earlywood).
	wave := 0.5 + 0.5*math.Sin(ringPhase*math.Pi*2.0)
	ring = math.Pow(tprqwClamp(wave, 0, 1), 1.45/contrast)

	// Fine longitudinal wood fibers.
	fiberNoise := tprqwValueFBM(along*4.5+offA*1.7, across*34.0+offC*2.1, 3, plankID^0x22)
	fiber = tprqwSmoothstep(0.28, 0.82, fiberNoise)

	// Elongated microscopic oak/walnut open pores.
	poreNoise := tprqwValueFBM(along*14.0+offA*2.3, across*56.0+offC*3.1, 2, plankID^0x33)
	pore = tprqwSmoothstep(0.74, 0.92, poreNoise)

	return ring, fiber, pore
}

// tprqwTileFBM evaluates strictly periodic 2D value-noise FBM on [0, 1) x [0, 1)
// with integer base frequencies (freqX, freqY).
func tprqwTileFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := freqX
	fy := freqY

	for i := 0; i < octaves; i++ {
		sum += amp * tprqwTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B9)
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

func tprqwTileValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	px := u * float64(periodX)
	py := v * float64(periodY)

	ix0 := tprqwPosMod(int(math.Floor(px)), periodX)
	iy0 := tprqwPosMod(int(math.Floor(py)), periodY)
	ix1 := (ix0 + 1) % periodX
	iy1 := (iy0 + 1) % periodY

	tx := px - math.Floor(px)
	ty := py - math.Floor(py)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	n00 := tprqwHashFloat(tprqwHashCoords(ix0, iy0, 0, seed))
	n10 := tprqwHashFloat(tprqwHashCoords(ix1, iy0, 0, seed))
	n01 := tprqwHashFloat(tprqwHashCoords(ix0, iy1, 0, seed))
	n11 := tprqwHashFloat(tprqwHashCoords(ix1, iy1, 0, seed))

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

// tprqwValueFBM evaluates non-periodic 2D FBM in plank-local coordinates.
func tprqwValueFBM(x, y float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0

	for i := 0; i < octaves; i++ {
		sum += amp * tprqwValueNoise2D(x*freq, y*freq, seed+uint64(i)*0x85EBCA6B)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tprqwValueNoise2D(x, y float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	tx := x - float64(ix)
	ty := y - float64(iy)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	n00 := tprqwHashFloat(tprqwHashCoords(ix, iy, 0, seed))
	n10 := tprqwHashFloat(tprqwHashCoords(ix+1, iy, 0, seed))
	n01 := tprqwHashFloat(tprqwHashCoords(ix, iy+1, 0, seed))
	n11 := tprqwHashFloat(tprqwHashCoords(ix+1, iy+1, 0, seed))

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tprqwComputeSeamlessEdgeDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		oL := img.PixOffset(0, y)
		oR := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[oL+c])-float64(img.Pix[oR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		oT := img.PixOffset(x, 0)
		oB := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[oT+c])-float64(img.Pix[oB+c])) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tprqwHashCoords(x, y, z int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9E3779B185EBCA87) ^
		(uint64(uint32(y)) * 0xC2B2AE3D27D4EB4F) ^
		(uint64(uint32(z)) * 0x165667B19E3779F9)
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func tprqwHashFloat(h uint64) float64 {
	h ^= h >> 33
	h *= 0xFF51AFD7ED558CCD
	h ^= h >> 33
	h *= 0xC4CEB9FE1A85EC53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tprqwPosMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tprqwFract(x float64) float64 {
	return x - math.Floor(x)
}

func tprqwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tprqwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tprqwClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tprqwLerpRGB(a, b tprqwRGB, t float64) tprqwRGB {
	t = tprqwClamp(t, 0, 1)
	return tprqwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tprqwScaleRGB(c tprqwRGB, s float64) tprqwRGB {
	return tprqwRGB{
		r: tprqwClamp(c.r*s, 0, 1),
		g: tprqwClamp(c.g*s, 0, 1),
		b: tprqwClamp(c.b*s, 0, 1),
	}
}

func tprqwToByte(v float64) uint8 {
	v = tprqwClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tprqwSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tprqwToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tprqwRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
