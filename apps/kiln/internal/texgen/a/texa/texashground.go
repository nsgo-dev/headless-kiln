package texa

import (
	"flag"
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
	tashgDefaultSize   = 512
	tashgMinSize       = 16
	tashgMaxSize       = 4096
	tashgDefaultStyle  = "volcanic"
	tashgDefaultRepeat = 3
	tashgMinRepeat     = 1
	tashgMaxRepeat     = 16
	tashgDefaultWear   = 0.35
	tashgMinWear       = 0.0
	tashgMaxWear       = 1.0
	tashgDefaultSeed   = int64(42)
)

var tashgStyles = []string{"volcanic", "embers", "wildfire"}

var TexashgroundCommand = &clikit.Command{
	Name:    "texashground",
	Summary: "Synthesize seamless procedural volcanic ash, smoldering charcoal embers, and burned wildfire soot ground PBR maps",
	Define:  tashgDefine,
}

type tashgOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tashgReport struct {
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
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	EmberFraction    float64 `json:"emberFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tashgResult struct {
	clikit.Result
	tashgReport
}

type tashgRGB struct {
	r, g, b float64
}

type tashgMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tashgReport
}

func tashgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo, normal, roughness, ao, height; required)")
	fs.StringVar(&styleStr, "style", tashgDefaultStyle, "ash ground `style` ("+strings.Join(tashgStyles, ", ")+")")
	size := clikit.SizeVar(fs, tashgDefaultSize, tashgMinSize, tashgMaxSize)
	fs.IntVar(&repeat, "repeat", tashgDefaultRepeat, fmt.Sprintf("tiling pattern `repeat` frequency per tile (%d..%d)", tashgMinRepeat, tashgMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color tint override for base ash and soot tone")
	fs.Float64Var(&wear, "wear", tashgDefaultWear, fmt.Sprintf("erosion, ash buildup, and surface `wear` (%g..%g)", tashgMinWear, tashgMaxWear))
	fs.Int64Var(&seed, "seed", tashgDefaultSeed, "deterministic integer `seed` for ash, ember, and cinder variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex ashground takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex ashground requires -o <directory>")
		}

		style, err := tashgParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tashgCheckIntRange("repeat", repeat, tashgMinRepeat, tashgMaxRepeat); err != nil {
			return err
		}
		if err := tashgCheckFloatRange("wear", wear, tashgMinWear, tashgMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tashgParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tashgOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tashgGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tashgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texashground"},
			tashgReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tashgParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, valid := range tashgStyles {
		if v == valid {
			return v, nil
		}
	}
	return "", fmt.Errorf("expected %s, got %q", strings.Join(tashgStyles, ", "), s)
}

func tashgCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tashgCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tashgParseHexColor(s string) (tashgRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tashgRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tashgRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tashgRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tashgGenerateFiles(opts tashgOptions) (tashgReport, error) {
	maps, err := tashgSynthesize(opts)
	if err != nil {
		return tashgReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tashgReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughnessPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	outputs := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, out := range outputs {
		if err := tashgWritePNG(out.path, out.img); err != nil {
			return tashgReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tashgWritePNG(path string, img image.Image) error {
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

func tashgSynthesize(opts tashgOptions) (*tashgMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintCol tashgRGB
	if opts.Tint != "" {
		c, err := tashgParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintCol = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9
	rep := opts.Repeat
	wear := opts.Wear

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma     float64
		sumLumaSq   float64
		sumHeight   float64
		sumRough    float64
		emberPixels int
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			var col tashgRGB
			var hVal, rough, aoBias, emberAmt float64

			switch opts.Style {
			case "volcanic":
				col, hVal, rough, aoBias = tashgSampleVolcanic(u, v, rep, wear, seedBase)
			case "embers":
				col, hVal, rough, aoBias, emberAmt = tashgSampleEmbers(u, v, rep, wear, seedBase)
			case "wildfire":
				col, hVal, rough, aoBias = tashgSampleWildfire(u, v, rep, wear, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			if hasTint {
				// Shift base ash/soot tone toward requested tint while preserving glowing embers.
				tintStrength := 0.55 * (1.0 - emberAmt*0.9)
				luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
				tinted := tashgRGB{
					r: tashgClamp(tintCol.r*(0.45+0.95*luma), 0, 1),
					g: tashgClamp(tintCol.g*(0.45+0.95*luma), 0, 1),
					b: tashgClamp(tintCol.b*(0.45+0.95*luma), 0, 1),
				}
				col = tashgLerpRGB(col, tinted, tintStrength)
			}

			hVal = tashgClamp(hVal, 0, 1)
			rough = tashgClamp(rough, 0.08, 0.99)
			aoBias = tashgClamp(aoBias, 0, 0.9)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
			if emberAmt >= 0.20 {
				emberPixels++
			}

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = tashgToByte(col.r)
			albedoImg.Pix[off+1] = tashgToByte(col.g)
			albedoImg.Pix[off+2] = tashgToByte(col.b)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normScale := 3.6
	if opts.Style == "embers" {
		normScale = 4.6
	} else if opts.Style == "wildfire" {
		normScale = 4.0
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	normStrX := tashgClamp(normScale*(float64(w)/256.0), 1.4, 10.0)
	normStrY := tashgClamp(normScale*(float64(h)/256.0), 1.4, 10.0)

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
			normalImg.Pix[off] = tashgToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = tashgToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = tashgToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion, roughness, and height PNGs.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	// The AO ring offsets are fractions of the tile, so each axis takes its own from its side.
	aoStepsX := [2]int{max(1, w/64), max(2, w/24)}
	aoStepsY := [2]int{max(1, h/64), max(2, h/24)}
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			occ := 0.0
			for i := range 2 {
				xm := (x - aoStepsX[i] + w) % w
				xp := (x + aoStepsX[i]) % w
				ym := (y - aoStepsY[i] + h) % h
				yp := (y + aoStepsY[i]) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := tashgClamp(1.0-occ*1.75-aoBiasBuf[idx]*0.48, 0.10, 1.0)
			sumAO += aoVal

			tashgSetGray(aoImg, x, y, aoVal)
			tashgSetGray(roughImg, x, y, roughBuf[idx])
			tashgSetGray(heightImg, x, y, hc)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := tashgSeamlessEdgeDiff(albedoImg)

	report := tashgReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tashgRound4(meanLuma),
		ContrastStdDev:   tashgRound4(math.Sqrt(variance)),
		MeanHeight:       tashgRound4(sumHeight * invN),
		MeanRoughness:    tashgRound4(sumRough * invN),
		MeanAO:           tashgRound4(sumAO * invN),
		EmberFraction:    tashgRound4(float64(emberPixels) * invN),
		SeamlessEdgeDiff: tashgRound4(seamDiff),
	}
	if w == h {
		report.Size = w
	}

	return &tashgMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    report,
	}, nil
}

// tashgSampleVolcanic synthesizes wind-drifted fine grey-black tephra ash with
// scattered porous pumice cinders, shallow drift ripples, and matte high roughness.
func tashgSampleVolcanic(u, v float64, repeat int, wear float64, seed uint64) (tashgRGB, float64, float64, float64) {
	// Periodic domain warp for organic wind-sculpted tephra ripples.
	warpU := (tashgTileFBM(u, v, repeat, repeat, 3, seed^0x101) - 0.5) * 0.14
	warpV := (tashgTileFBM(u, v, repeat, repeat, 3, seed^0x102) - 0.5) * 0.14
	uW := tashgWrap01(u + warpU)
	vW := tashgWrap01(v + warpV)

	// Shallow wind-drift ripples (integer harmonics guarantee seamless tiling).
	rippleFreq := float64(repeat * 2)
	ripplePhase := (uW*rippleFreq + vW*float64(repeat)) * 2.0 * math.Pi
	ripplePrimary := 0.5 + 0.5*math.Sin(ripplePhase+1.6*(tashgTileFBM(uW, vW, repeat*2, repeat*2, 3, seed^0x103)-0.5))
	rippleSoft := math.Pow(ripplePrimary, 1.35)

	// Multi-scale tephra blanket undulations and fine powdery dust grain.
	macroAsh := tashgTileFBM(u, v, repeat, repeat, 4, seed^0x104)
	fineTephra := tashgTileFBM(u, v, repeat*6, repeat*6, 4, seed^0x105)
	dustGrain := tashgTileFBM(u, v, repeat*16, repeat*16, 3, seed^0x106)

	// Scattered porous pumice cinders (two scales of periodic Voronoi nodules).
	cinderD1, cinderD2, cinderID := tashgTileVoronoi(uW, vW, repeat*4, repeat*4, seed^0x107)
	pebbleD1, _, pebbleID := tashgTileVoronoi(u, v, repeat*10, repeat*10, seed^0x108)

	// Select a sparse subset of Voronoi cells to act as raised pumice cinders.
	cinderThresh := 0.62 - 0.24*wear
	cinderPresence := tashgSmoothstep(cinderThresh, cinderThresh+0.12, cinderID)
	cinderBody := (1.0 - tashgSmoothstep(0.14, 0.34, cinderD1)) * cinderPresence
	cinderHalo := tashgSmoothstep(0.06, 0.22, cinderD1) * (1.0 - tashgSmoothstep(0.24, 0.42, cinderD1)) * cinderPresence
	_ = cinderD2

	pebblePresence := tashgSmoothstep(0.68-0.20*wear, 0.80-0.16*wear, pebbleID)
	pebbleBody := (1.0 - tashgSmoothstep(0.12, 0.28, pebbleD1)) * pebblePresence

	// Fine vesicular pores pitted into the pumice cinders.
	poreD1, _, _ := tashgTileVoronoi(u, v, repeat*24, repeat*24, seed^0x109)
	pores := (1.0 - tashgSmoothstep(0.10, 0.24, poreD1)) * (cinderBody*0.85 + pebbleBody*0.45)

	// Wear erodes thin drift crests, exposing darker compacted volcanic scoria.
	scoriaMask := tashgSmoothstep(0.64-0.36*wear, 0.86-0.22*wear, (1.0-macroAsh)*0.65+(1.0-rippleSoft)*0.35) * wear

	// Assemble heightfield.
	hVal := 0.34 + 0.16*macroAsh + 0.10*rippleSoft*(1.0-0.45*wear) + (fineTephra-0.5)*0.08 + (dustGrain-0.5)*0.03
	hVal += cinderBody * 0.24
	hVal += pebbleBody * 0.11
	hVal -= pores * 0.09
	hVal -= scoriaMask * 0.06

	// Palette: fine cool grey-black tephra, pale wind-sorted ash crests, dark scoria, porous pumice.
	darkTephra := tashgRGB{0.15, 0.155, 0.165}
	midAsh := tashgRGB{0.29, 0.30, 0.315}
	paleDrift := tashgRGB{0.44, 0.45, 0.465}
	scoriaCol := tashgRGB{0.11, 0.105, 0.11}
	pumiceLight := tashgRGB{0.38, 0.385, 0.39}
	pumiceDark := tashgRGB{0.17, 0.165, 0.17}

	ashMix := tashgClamp(0.32+0.42*rippleSoft+0.28*(fineTephra-0.5)+0.18*(macroAsh-0.5), 0, 1)
	col := tashgLerpRGB(darkTephra, midAsh, ashMix)
	col = tashgLerpRGB(col, paleDrift, tashgSmoothstep(0.55, 0.92, rippleSoft)*0.48*(1.0-0.35*wear))
	col = tashgLerpRGB(col, scoriaCol, scoriaMask*0.75)

	// Color cinders and their dark micro-pores.
	cinderTone := tashgLerpRGB(pumiceDark, pumiceLight, 0.35+0.65*tashgHash01(uint64(cinderID*10000), seed^0x10A))
	col = tashgLerpRGB(col, cinderTone, tashgClamp(cinderBody*0.88+pebbleBody*0.65, 0, 0.92))
	col = tashgLerpRGB(col, tashgRGB{0.08, 0.08, 0.085}, pores*0.68)

	// Fine mineral dust speckle.
	speck := (dustGrain - 0.5) * 0.055
	col = tashgRGB{
		r: tashgClamp(col.r+speck, 0, 1),
		g: tashgClamp(col.g+speck, 0, 1),
		b: tashgClamp(col.b+speck*1.05, 0, 1),
	}

	// Dusty matte volcanic ash has consistently high roughness.
	rough := tashgClamp(0.87+0.08*dustGrain+0.04*cinderBody+0.03*pores-0.06*scoriaMask, 0.78, 0.98)
	aoBias := cinderHalo*0.42 + pores*0.55 + (1.0-rippleSoft)*0.12
	return col, hVal, rough, aoBias
}

// tashgSampleEmbers synthesizes fractured blackened charcoal chunks with subtle
// glowing red-orange smoldering ember pockets deep in crevices and powdery wood ash on top.
func tashgSampleEmbers(u, v float64, repeat int, wear float64, seed uint64) (tashgRGB, float64, float64, float64, float64) {
	// Organic warping so charcoal fracture polygons look naturally cracked.
	warpU := (tashgTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x201) - 0.5) * 0.08
	warpV := (tashgTileFBM(u, v, repeat*2, repeat*2, 3, seed^0x202) - 0.5) * 0.08
	uW := tashgWrap01(u + warpU)
	vW := tashgWrap01(v + warpV)

	// Primary and secondary charcoal chunk Voronoi fracture networks.
	d1, d2, cellID := tashgTileVoronoi(uW, vW, repeat*3, repeat*3, seed^0x203)
	edgeDist := d2 - d1
	subD1, subD2, subID := tashgTileVoronoi(uW, vW, repeat*7, repeat*7, seed^0x204)
	subEdge := subD2 - subD1

	// Deep crevices between chunks and finer thermal cracks across chunk faces.
	crackWidth := 0.13 + 0.07*wear
	creviceMask := 1.0 - tashgSmoothstep(0.015, crackWidth, edgeDist)
	deepCore := 1.0 - tashgSmoothstep(0.0, crackWidth*0.52, edgeDist)
	subCrack := (1.0 - tashgSmoothstep(0.01, 0.075, subEdge)) * 0.55

	// Fine charred wood-grain striations & micro-fracture roughness.
	grain := tashgTileFBM(uW, vW, repeat*12, repeat*3, 4, seed^0x205)
	micro := tashgTileFBM(u, v, repeat*18, repeat*18, 3, seed^0x206)

	// Per-chunk height variation with slightly beveled tops.
	chunkTop := tashgSmoothstep(0.04, crackWidth+0.08, edgeDist)
	chunkElev := 0.52 + (cellID-0.5)*0.22 + (subID-0.5)*0.06
	hVal := chunkElev*chunkTop + 0.12*(1.0-chunkTop)
	hVal -= subCrack * 0.14
	hVal += (grain - 0.5) * 0.05 * chunkTop
	hVal += (micro - 0.5) * 0.025

	// Glowing smoldering ember pockets clustered by a low-frequency heat field in deep crevices.
	heatField := tashgTileFBM(u, v, repeat, repeat, 4, seed^0x207)
	heatPulse := tashgTileFBM(u, v, repeat*3, repeat*3, 3, seed^0x208)
	hotspot := tashgSmoothstep(0.36-0.12*wear, 0.72-0.08*wear, heatField*0.72+heatPulse*0.28)
	emberGlow := tashgClamp((deepCore*0.95+creviceMask*0.42+subCrack*0.28)*hotspot, 0, 1)
	emberCore := tashgSmoothstep(0.42, 0.92, emberGlow)

	// Powdery pale-grey wood-ash dust settled on top of charcoal chunks.
	ashField := tashgTileFBM(u, v, repeat*4, repeat*4, 4, seed^0x209)
	ashMask := tashgSmoothstep(0.46-0.28*wear, 0.80-0.18*wear, ashField*0.68+micro*0.32) * chunkTop * (0.28 + 0.72*wear) * (1.0 - emberGlow)
	ashMask = tashgClamp(ashMask, 0, 0.88)

	// Palette: blackened charcoal -> pale grey wood ash -> deep red-orange glowing embers.
	charcoalDark := tashgRGB{0.055, 0.052, 0.055}
	charcoalMid := tashgRGB{0.12, 0.115, 0.12}
	woodAsh := tashgRGB{0.62, 0.61, 0.59}
	emberDeepRed := tashgRGB{0.58, 0.09, 0.02}
	emberOrange := tashgRGB{0.96, 0.34, 0.05}
	emberHotGold := tashgRGB{1.0, 0.68, 0.18}

	chunkShade := tashgClamp(0.25+0.55*cellID+0.25*(grain-0.5), 0, 1)
	col := tashgLerpRGB(charcoalDark, charcoalMid, chunkShade)
	// Darken non-glowing crevices.
	col = tashgLerpRGB(col, tashgRGB{0.025, 0.022, 0.024}, creviceMask*(1.0-emberGlow)*0.75)
	// Layer pale-grey powdery wood ash on chunk tops.
	col = tashgLerpRGB(col, woodAsh, ashMask*0.76)

	// Blend smoldering ember pockets deep in cracks.
	if emberGlow > 0.005 {
		emberCol := tashgLerpRGB(emberDeepRed, emberOrange, tashgSmoothstep(0.15, 0.75, emberGlow))
		emberCol = tashgLerpRGB(emberCol, emberHotGold, emberCore*0.65)
		col = tashgLerpRGB(col, emberCol, tashgClamp(emberGlow*1.15, 0, 1))
	}

	// Charcoal facets have subtle dry carbon sheen; wood ash is ultra-matte; embers moderate.
	rough := tashgClamp(0.74+0.08*(micro-0.5)+0.22*ashMask-0.12*emberGlow, 0.52, 0.98)
	// Active glowing crevices reduce AO darkening slightly while cold cracks remain deeply occluded.
	aoBias := creviceMask*0.78*(1.0-0.55*emberGlow) + subCrack*0.35
	return col, hVal, rough, aoBias, emberGlow
}

// tashgSampleWildfire synthesizes scorched forest-floor soot with charred bark chips,
// pale-grey ash patches, and compacted blackened earth.
func tashgSampleWildfire(u, v float64, repeat int, wear float64, seed uint64) (tashgRGB, float64, float64, float64) {
	// Compacted blackened earth base undulations.
	earthMacro := tashgTileFBM(u, v, repeat, repeat, 4, seed^0x301)
	earthMid := tashgTileFBM(u, v, repeat*4, repeat*4, 4, seed^0x302)
	sootGrain := tashgTileFBM(u, v, repeat*16, repeat*16, 3, seed^0x303)

	// Pale-grey ash patches settled in shallow depressions & wind-drifted pockets.
	ashPatchNoise := tashgTileFBM(u, v, repeat*2, repeat*2, 4, seed^0x304)
	ashEdgeDetail := tashgTileFBM(u, v, repeat*8, repeat*8, 3, seed^0x305)
	ashField := ashPatchNoise*0.68 + ashEdgeDetail*0.32 + (0.5-earthMacro)*0.22
	ashMask := tashgSmoothstep(0.54-0.24*wear, 0.76-0.16*wear, ashField)

	// Charred bark chips: two anisotropic periodic Voronoi layers at crossed orientations.
	bark1D1, bark1D2, bark1ID := tashgTileVoronoi(u, v, repeat*6, repeat*3, seed^0x306)
	bark2D1, bark2D2, bark2ID := tashgTileVoronoi(u, v, repeat*3, repeat*7, seed^0x307)
	barkEdge1 := bark1D2 - bark1D1
	barkEdge2 := bark2D2 - bark2D1

	chipSel1 := tashgSmoothstep(0.48-0.16*wear, 0.58-0.14*wear, bark1ID)
	chipMask1 := tashgSmoothstep(0.05, 0.16, barkEdge1) * (1.0 - tashgSmoothstep(0.28, 0.44, bark1D1)) * chipSel1

	chipSel2 := tashgSmoothstep(0.54-0.14*wear, 0.64-0.12*wear, bark2ID)
	chipMask2 := tashgSmoothstep(0.05, 0.16, barkEdge2) * (1.0 - tashgSmoothstep(0.26, 0.42, bark2D1)) * chipSel2

	barkMask := math.Max(chipMask1, chipMask2*0.92)
	barkRim := math.Max(
		(1.0-tashgSmoothstep(0.02, 0.12, barkEdge1))*chipSel1,
		(1.0-tashgSmoothstep(0.02, 0.12, barkEdge2))*chipSel2,
	)

	// Fine fibrous wood-char striation on bark chips.
	barkFiber := tashgTileFBM(u, v, repeat*14, repeat*4, 3, seed^0x308)

	// Assemble heightfield: compacted earth + raised bark chips + soft ash drifts.
	hVal := 0.28 + 0.18*earthMacro + 0.10*earthMid + (sootGrain-0.5)*0.04
	hVal += barkMask * (0.20 + 0.06*barkFiber)
	hVal += ashMask * (1.0 - barkMask*0.7) * 0.05

	// Palette: blackened earth, scorched dark umber soil, charred bark chips, pale-grey ash patches.
	blackEarth := tashgRGB{0.09, 0.082, 0.078}
	scorchedUmber := tashgRGB{0.17, 0.135, 0.11}
	charredBarkDark := tashgRGB{0.065, 0.058, 0.055}
	charredBarkEdge := tashgRGB{0.19, 0.155, 0.125}
	paleAsh := tashgRGB{0.56, 0.565, 0.56}
	midAsh := tashgRGB{0.34, 0.345, 0.35}

	col := tashgLerpRGB(blackEarth, scorchedUmber, tashgClamp(earthMid*0.75+(earthMacro-0.3)*0.4, 0, 1))

	// Layer pale-grey ash patches over scorched soil.
	ashCol := tashgLerpRGB(midAsh, paleAsh, tashgClamp(ashEdgeDetail*0.75+0.2, 0, 1))
	col = tashgLerpRGB(col, ashCol, ashMask*0.84)

	// Layer charred bark chips on top, with subtle dusty ash dusting at high wear.
	barkCol := tashgLerpRGB(charredBarkDark, charredBarkEdge, tashgClamp(barkFiber*0.65+bark1ID*0.35, 0, 1))
	barkCol = tashgLerpRGB(barkCol, midAsh, ashMask*wear*0.35)
	col = tashgLerpRGB(col, barkCol, tashgClamp(barkMask*0.92, 0, 0.94))

	// Fine soot dust variation.
	speck := (sootGrain - 0.5) * 0.045
	col = tashgRGB{
		r: tashgClamp(col.r+speck, 0, 1),
		g: tashgClamp(col.g+speck, 0, 1),
		b: tashgClamp(col.b+speck, 0, 1),
	}

	rough := tashgClamp(0.84+0.10*ashMask+0.05*sootGrain-0.06*barkMask, 0.72, 0.98)
	aoBias := barkRim*0.48 + (1.0-earthMacro)*0.16
	return col, hVal, rough, aoBias
}

// tashgTileFBM evaluates strictly periodic 2D fractal Brownian motion on [0,1)^2.
func tashgTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, norm float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tashgTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B9)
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

func tashgTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := x - float64(x0)
	ty := y - float64(y0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	ix0 := tashgMod(x0, px)
	ix1 := tashgMod(x0+1, px)
	iy0 := tashgMod(y0, py)
	iy1 := tashgMod(y0+1, py)

	n00 := tashgHash2D(ix0, iy0, seed)
	n10 := tashgHash2D(ix1, iy0, seed)
	n01 := tashgHash2D(ix0, iy1, seed)
	n11 := tashgHash2D(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

// tashgTileVoronoi evaluates strictly periodic 2D cellular Voronoi on [0,1)^2,
// returning nearest distance d1, second-nearest distance d2, and nearest cell ID in [0,1).
func tashgTileVoronoi(u, v float64, px, py int, seed uint64) (d1, d2, cellID float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	cx := int(math.Floor(x))
	cy := int(math.Floor(y))

	best1 := 1e9
	best2 := 1e9
	bestID := 0.0

	for dy := -1; dy <= 1; dy++ {
		ny := cy + dy
		wy := tashgMod(ny, py)
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			wx := tashgMod(nx, px)

			jx := tashgHash2D(wx, wy, seed^0x517CC1B727220A95)
			jy := tashgHash2D(wx, wy, seed^0x94D049BB133111EB)
			pxPos := float64(nx) + 0.15 + 0.70*jx
			pyPos := float64(ny) + 0.15 + 0.70*jy

			ddx := pxPos - x
			ddy := pyPos - y
			distSq := ddx*ddx + ddy*ddy

			if distSq < best1 {
				best2 = best1
				best1 = distSq
				bestID = tashgHash2D(wx, wy, seed^0xD6E8FEB86659FD93)
			} else if distSq < best2 {
				best2 = distSq
			}
		}
	}

	return math.Sqrt(best1), math.Sqrt(best2), bestID
}

func tashgHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F
	return tashgHash01(h, seed)
}

func tashgHash01(h, salt uint64) float64 {
	z := h ^ salt
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	z = z ^ (z >> 31)
	return float64(z>>11) * (1.0 / float64(uint64(1)<<53))
}

func tashgMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tashgWrap01(x float64) float64 {
	return x - math.Floor(x)
}

func tashgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tashgSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tashgClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tashgLerpRGB(a, b tashgRGB, t float64) tashgRGB {
	t = tashgClamp(t, 0, 1)
	return tashgRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tashgToByte(v float64) uint8 {
	v = tashgClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tashgSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tashgToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tashgRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tashgSeamlessEdgeDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[o0+c])-float64(img.Pix[o1+c])) / 255.0
		}
		count += 3
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[o0+c])-float64(img.Pix[o1+c])) / 255.0
		}
		count += 3
	}
	return sum / float64(count)
}
