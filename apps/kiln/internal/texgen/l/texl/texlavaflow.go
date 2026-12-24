package texl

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
	tlvfvDefaultStyle  = "magma"
	tlvfvDefaultSize   = 512
	tlvfvMinSize       = 16
	tlvfvMaxSize       = 4096
	tlvfvDefaultRepeat = 3
	tlvfvMinRepeat     = 1
	tlvfvMaxRepeat     = 16
	tlvfvDefaultWear   = 0.35
	tlvfvMinWear       = 0.0
	tlvfvMaxWear       = 1.0
	tlvfvDefaultSeed   = int64(42)
)

var tlvfvValidStyles = []string{"magma", "pahoehoe", "obsidian"}

var TexlavaflowCommand = &clikit.Command{
	Name:    "texlavaflow",
	Summary: "Synthesize seamless procedural volcanic lava PBR textures (magma fissures, ropey pahoehoe folds, and glassy obsidian flow)",
	Define:  tlvfvDefine,
}

type tlvfvOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tlvfvReport struct {
	OutDir           string  `json:"outDir"`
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
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MoltenFraction   float64 `json:"moltenFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tlvfvResult struct {
	clikit.Result
	tlvfvReport
}

type tlvfvRGB struct {
	r, g, b float64
}

type tlvfvMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tlvfvReport
}

func tlvfvDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&styleStr, "style", tlvfvDefaultStyle, "volcanic lava flow `style` ("+strings.Join(tlvfvValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tlvfvDefaultSize, tlvfvMinSize, tlvfvMaxSize)
	fs.IntVar(&repeat, "repeat", tlvfvDefaultRepeat, fmt.Sprintf("pattern tile `repeat` count per axis (%d..%d)", tlvfvMinRepeat, tlvfvMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", tlvfvDefaultWear, fmt.Sprintf("volcanic ash, cooling crust, and pumice dust `wear` (%g..%g)", tlvfvMinWear, tlvfvMaxWear))
	fs.Int64Var(&seed, "seed", tlvfvDefaultSeed, "deterministic integer `seed` for fractures, flow warps, and ash")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex lavaflow takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex lavaflow requires -o <directory>")
		}

		style, err := tlvfvParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tlvfvCheckIntRange("repeat", repeat, tlvfvMinRepeat, tlvfvMaxRepeat); err != nil {
			return err
		}
		if err := tlvfvCheckFloatRange("wear", wear, tlvfvMinWear, tlvfvMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tlvfvParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tlvfvOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tlvfvGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tlvfvResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texlavaflow"},
			tlvfvReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, luma=%.4f, rough=%.4f, ao=%.4f, molten=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.MoltenFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlvfvParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "magma", "pahoehoe", "obsidian":
		return v, nil
	default:
		return "", fmt.Errorf("expected magma, pahoehoe, or obsidian, got %q", s)
	}
}

func tlvfvCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlvfvCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tlvfvParseHexColor(s string) (tlvfvRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tlvfvRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tlvfvRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tlvfvRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tlvfvGenerateFiles(opts tlvfvOptions) (tlvfvReport, error) {
	maps, err := tlvfvSynthesize(opts)
	if err != nil {
		return tlvfvReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tlvfvReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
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
		if err := tlvfvWritePNG(out.path, out.img); err != nil {
			return tlvfvReport{}, err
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

func tlvfvWritePNG(path string, img image.Image) error {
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

func tlvfvSynthesize(opts tlvfvOptions) (*tlvfvMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintCol tlvfvRGB
	if opts.Tint != "" {
		c, err := tlvfvParseHexColor(opts.Tint)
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
		sumLuma      float64
		sumLumaSq    float64
		sumHeight    float64
		sumRough     float64
		moltenPixels int
	)

	rep := opts.Repeat
	wear := opts.Wear

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			var col tlvfvRGB
			var hVal, rough, aoBias, molten float64

			switch opts.Style {
			case "magma":
				col, hVal, rough, aoBias, molten = tlvfvSampleMagma(u, v, rep, wear, hasTint, tintCol, seedBase)
			case "pahoehoe":
				col, hVal, rough, aoBias, molten = tlvfvSamplePahoehoe(u, v, rep, wear, hasTint, tintCol, seedBase)
			case "obsidian":
				col, hVal, rough, aoBias, molten = tlvfvSampleObsidian(u, v, rep, wear, hasTint, tintCol, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			hVal = tlvfvClamp(hVal, 0, 1)
			rough = tlvfvClamp(rough, 0.04, 0.99)
			aoBias = tlvfvClamp(aoBias, 0, 0.85)

			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = aoBias

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
			if molten >= 0.30 {
				moltenPixels++
			}

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = tlvfvToByte(col.r)
			albedoImg.Pix[off+1] = tlvfvToByte(col.g)
			albedoImg.Pix[off+2] = tlvfvToByte(col.b)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	baseNormStr := 3.2
	if opts.Style == "obsidian" {
		baseNormStr = 4.2
	} else if opts.Style == "pahoehoe" {
		baseNormStr = 3.6
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	normStrX := tlvfvClamp(baseNormStr*(float64(w)/256.0), 1.4, 14.0)
	normStrY := tlvfvClamp(baseNormStr*(float64(h)/256.0), 1.4, 14.0)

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
			normalImg.Pix[off] = tlvfvToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = tlvfvToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = tlvfvToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion from two-ring horizon sampling + cavity bias.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	// The horizon rings scale per axis, like the features they sample.
	aoSteps := [2][2]int{{max(1, w/64), max(1, h/64)}, {max(2, w/20), max(2, h/20)}}
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			occ := 0.0
			for _, step := range aoSteps {
				xm := (x - step[0] + w) % w
				xp := (x + step[0]) % w
				ym := (y - step[1] + h) % h
				yp := (y + step[1]) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := tlvfvClamp(1.0-occ*1.65-aoBiasBuf[idx]*0.42, 0.10, 1.0)
			sumAO += aoVal

			tlvfvSetGray(aoImg, x, y, aoVal)
			tlvfvSetGray(roughImg, x, y, roughBuf[idx])
			tlvfvSetGray(heightImg, x, y, hc)
		}
	}

	seamDiff := tlvfvComputeSeamDiff(heightBuf, w, h)

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)

	report := tlvfvReport{
		Style:            opts.Style,
		Resolution:       [2]int{w, h},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tlvfvRound4(meanLuma),
		ContrastStdDev:   tlvfvRound4(math.Sqrt(variance)),
		MeanHeight:       tlvfvRound4(sumHeight * invN),
		MeanRoughness:    tlvfvRound4(sumRough * invN),
		MeanAO:           tlvfvRound4(sumAO * invN),
		MoltenFraction:   tlvfvRound4(float64(moltenPixels) * invN),
		SeamlessEdgeDiff: tlvfvRound4(seamDiff),
	}
	if w == h {
		report.Size = w
	}

	return &tlvfvMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    report,
	}, nil
}

// tlvfvSampleMagma evaluates dark charred basalt crust plates fractured by incandescent molten fissures.
func tlvfvSampleMagma(u, v float64, rep int, wear float64, hasTint bool, tintCol tlvfvRGB, seed uint64) (col tlvfvRGB, height, rough, aoBias, molten float64) {
	// Periodic domain warp for organic fractured basalt crust boundaries.
	warpFreq := max(2, rep*2)
	wx := (tlvfvTileFBM(u, v, warpFreq, warpFreq, 4, seed^0x101) - 0.5) * 0.14
	wy := (tlvfvTileFBM(u, v, warpFreq, warpFreq, 4, seed^0x202) - 0.5) * 0.14
	wu := tlvfvWrap01(u + wx)
	wv := tlvfvWrap01(v + wy)

	// Primary tectonic basalt crust plates and secondary branching fissure veins.
	p1 := max(2, rep*2)
	p2 := max(4, rep*4)
	_, edge1, id1 := tlvfvTileVoronoi(wu, wv, p1, p1, seed^0x303)
	_, edge2, _ := tlvfvTileVoronoi(wu, wv, p2, p2, seed^0x404)

	macroNoise := tlvfvTileFBM(u, v, max(2, rep*2), max(2, rep*2), 4, seed^0x505)
	detailNoise := tlvfvTileFBM(u, v, max(6, rep*6), max(6, rep*6), 4, seed^0x606)
	microNoise := tlvfvTileFBM(u, v, max(16, rep*16), max(16, rep*16), 3, seed^0x707)
	vesicle := tlvfvTileRidgedFBM(u, v, max(10, rep*10), max(10, rep*10), 3, seed^0x808)

	// Fissure width narrows slightly as cooling wear increases, with organic turbulence.
	crackJitter := (detailNoise - 0.5) * 0.045
	primaryWidth := 0.15 - 0.045*wear
	secondaryWidth := 0.075 - 0.030*wear

	primaryCrack := 1.0 - tlvfvSmoothstep(0.015, primaryWidth, edge1+crackJitter)
	secondaryCrack := (1.0 - tlvfvSmoothstep(0.008, secondaryWidth, edge2+crackJitter*0.7)) * 0.72
	molten = tlvfvClamp(math.Max(primaryCrack, secondaryCrack), 0, 1)

	// Incandescent core temperature peaks at the deepest center of the fissure.
	coreHeat := tlvfvClamp(
		(1.0-tlvfvSmoothstep(0.0, primaryWidth*0.58, edge1+crackJitter*0.5))*0.95+
			secondaryCrack*0.45+(macroNoise-0.5)*0.18,
		0, 1,
	)

	// Blackbody magma color ramp: dark crimson -> bright molten orange -> yellow-white core.
	crimson := tlvfvRGB{0.46, 0.06, 0.02}
	orange := tlvfvRGB{0.96, 0.34, 0.04}
	gold := tlvfvRGB{1.00, 0.78, 0.18}
	whiteHot := tlvfvRGB{1.00, 0.96, 0.72}

	var magmaCol tlvfvRGB
	switch {
	case coreHeat < 0.35:
		magmaCol = tlvfvLerpRGB(crimson, orange, coreHeat/0.35)
	case coreHeat < 0.72:
		magmaCol = tlvfvLerpRGB(orange, gold, (coreHeat-0.35)/0.37)
	default:
		magmaCol = tlvfvLerpRGB(gold, whiteHot, (coreHeat-0.72)/0.28)
	}
	if hasTint {
		magmaCol = tlvfvLerpRGB(magmaCol, tlvfvRGB{
			r: tlvfvClamp(tintCol.r*1.15+0.12, 0, 1),
			g: tlvfvClamp(tintCol.g*1.05+0.06, 0, 1),
			b: tlvfvClamp(tintCol.b*1.05+0.04, 0, 1),
		}, 0.42)
	}

	// Dark charred volcanic basalt crust with per-plate variation and vesicular roughness.
	plateShade := (id1 - 0.5) * 0.06
	crustBase := tlvfvRGB{
		r: tlvfvClamp(0.095+plateShade+(detailNoise-0.5)*0.045, 0.03, 0.22),
		g: tlvfvClamp(0.088+plateShade+(detailNoise-0.5)*0.040, 0.03, 0.20),
		b: tlvfvClamp(0.094+plateShade+(detailNoise-0.5)*0.045, 0.03, 0.22),
	}
	if hasTint {
		crustBase = tlvfvLerpRGB(crustBase, tlvfvRGB{tintCol.r * 0.32, tintCol.g * 0.30, tintCol.b * 0.32}, 0.40)
	}

	// Scorched reddish-brown heat halo along fissure rims.
	rimHalo := tlvfvSmoothstep(primaryWidth*0.65, primaryWidth*1.65, edge1) * (1.0 - tlvfvSmoothstep(primaryWidth*1.4, primaryWidth*2.6, edge1))
	crustBase = tlvfvLerpRGB(crustBase, tlvfvRGB{0.24, 0.09, 0.05}, rimHalo*0.48*(1.0-0.4*wear))

	// Matte gray volcanic ash settling on plate interiors and pits as wear increases.
	ashMask := tlvfvSmoothstep(0.46-0.24*wear, 0.84-0.16*wear, macroNoise*0.6+detailNoise*0.4) * wear * (1.0 - molten)
	ashCol := tlvfvRGB{0.34, 0.32, 0.30}
	crustCol := tlvfvLerpRGB(crustBase, ashCol, ashMask*0.65)
	crustCol = tlvfvLerpRGB(crustCol, tlvfvRGB{0.04, 0.04, 0.05}, (1.0-vesicle)*0.22)

	col = tlvfvLerpRGB(crustCol, magmaCol, molten)

	// Height: jagged raised basalt slabs dropping cleanly into sunken liquid magma channels.
	plateElev := 0.62 + 0.14*id1 + 0.12*detailNoise + 0.07*vesicle + (microNoise-0.5)*0.04
	lavaElev := 0.14 + 0.08*coreHeat + (macroNoise-0.5)*0.03
	height = tlvfvLerp(plateElev, lavaElev, molten)

	// Roughness: smooth low-roughness liquid lava veins vs rough matte ash-crusted basalt plates.
	crustRough := tlvfvClamp(0.76+0.12*detailNoise+0.10*ashMask+(1.0-vesicle)*0.06, 0.66, 0.98)
	lavaRough := tlvfvClamp(0.14+0.12*(1.0-coreHeat)+0.04*microNoise, 0.10, 0.32)
	rough = tlvfvLerp(crustRough, lavaRough, molten)

	// Occlusion concentrates along fractured cliff walls and pitted basalt cavities.
	fissureWall := molten * (1.0 - molten) * 4.0
	aoBias = fissureWall*0.48 + (1.0-vesicle)*0.20*(1.0-molten)
	return col, height, rough, aoBias, molten
}

// tlvfvSamplePahoehoe evaluates ropey flowing volcanic lava folds with sinuous compression ridges.
func tlvfvSamplePahoehoe(u, v float64, rep int, wear float64, hasTint bool, tintCol tlvfvRGB, seed uint64) (col tlvfvRGB, height, rough, aoBias, molten float64) {
	// Periodic lateral lobe arches: lava flows faster at lobe centers, bowing folds forward.
	lobeFreq := float64(rep)
	lobeArc := math.Cos(2.0*math.Pi*u*lobeFreq) * 0.22
	flowNoise := tlvfvTileFBM(u, v, max(2, rep*2), max(2, rep*2), 4, seed^0xA01)
	fineFlow := tlvfvTileFBM(u, v, max(6, rep*6), max(6, rep*6), 3, seed^0xA02)
	microNoise := tlvfvTileFBM(u, v, max(16, rep*16), max(16, rep*16), 3, seed^0xA03)

	// Ropey fold phase strictly periodic on [0, 1) x [0, 1).
	ropeFreq := float64(rep * 4)
	phase := 2.0*math.Pi*(v*ropeFreq) + lobeArc*ropeFreq*0.42 + (flowNoise-0.5)*3.2 + (fineFlow-0.5)*0.9
	primaryRope := 0.5 + 0.5*math.Sin(phase)
	// Asymmetric ropey profile: plump rounded crests with pinched narrow compression troughs.
	ropeProfile := math.Pow(primaryRope, 0.68)

	// Secondary fine longitudinal skin stretch wrinkles running across the ropes.
	wrinklePhase := 2.0*math.Pi*(v*ropeFreq*2.0+u*lobeFreq*2.0) + (fineFlow-0.5)*4.0
	wrinkle := 0.5 + 0.5*math.Sin(wrinklePhase)

	troughMask := 1.0 - tlvfvSmoothstep(0.04, 0.30, ropeProfile)
	crestMask := tlvfvSmoothstep(0.58, 0.96, ropeProfile)

	// Iridescent dark-charcoal cooled basaltic glass skin.
	skinDark := tlvfvRGB{0.08, 0.085, 0.10}
	skinMid := tlvfvRGB{0.15, 0.16, 0.19}
	iridCool := tlvfvRGB{0.20, 0.24, 0.33}
	iridWarm := tlvfvRGB{0.27, 0.20, 0.17}

	iridMix := tlvfvClamp(0.5+0.5*math.Sin(2.0*math.Pi*(u*lobeFreq+v*lobeFreq)+(flowNoise-0.5)*3.0), 0, 1)
	iridCol := tlvfvLerpRGB(iridCool, iridWarm, iridMix)

	skinCol := tlvfvLerpRGB(skinDark, skinMid, ropeProfile*0.75+wrinkle*0.25)
	skinCol = tlvfvLerpRGB(skinCol, iridCol, crestMask*0.42*(1.0-0.55*wear))

	if hasTint {
		skinCol = tlvfvLerpRGB(skinCol, tlvfvRGB{tintCol.r * 0.45, tintCol.g * 0.45, tintCol.b * 0.45}, 0.45)
	}

	// Subtle red-hot cooling seams tucked inside the deepest pinched troughs.
	seamNoise := tlvfvTileFBM(u, v, max(4, rep*4), max(4, rep*4), 3, seed^0xA04)
	seamStrength := troughMask * tlvfvSmoothstep(0.32+0.25*wear, 0.72+0.15*wear, seamNoise) * (1.0 - 0.55*wear)
	molten = tlvfvClamp(seamStrength*1.15, 0, 1)
	seamCol := tlvfvLerpRGB(tlvfvRGB{0.58, 0.08, 0.02}, tlvfvRGB{0.96, 0.36, 0.06}, tlvfvClamp(seamNoise*1.2, 0, 1))

	// Volcanic ash dust settling into non-molten troughs at elevated wear.
	ashMask := troughMask * (1.0 - molten) * tlvfvClamp(wear*(0.45+0.55*fineFlow), 0, 1)
	col = tlvfvLerpRGB(skinCol, tlvfvRGB{0.32, 0.30, 0.28}, ashMask*0.68)
	col = tlvfvLerpRGB(col, seamCol, molten*0.92)

	// Height: rounded ropey arches + micro skin ripples + deep pinched seams.
	height = 0.16 + 0.62*ropeProfile + 0.09*wrinkle*crestMask + (flowNoise-0.5)*0.08 + (microNoise-0.5)*0.03 - troughMask*0.10

	// Roughness: semi-glossy cooled basalt skin on crests, rougher dusty troughs, glossy molten seams.
	rough = 0.30 + 0.18*(1.0-crestMask) + 0.28*ashMask + 0.14*wear*crestMask + (microNoise-0.5)*0.06
	rough = tlvfvLerp(rough, 0.20, molten)

	aoBias = troughMask*0.52*(1.0-0.5*molten) + (1.0-wrinkle)*0.10
	return col, height, rough, aoBias, molten
}

// tlvfvSampleObsidian evaluates cooled volcanic black glass flow with conchoidal fracture ripples.
func tlvfvSampleObsidian(u, v float64, rep int, wear float64, hasTint bool, tintCol tlvfvRGB, seed uint64) (col tlvfvRGB, height, rough, aoBias, molten float64) {
	// Gentle flow-band warp for vitreous fracture facets.
	warpFreq := max(2, rep*2)
	wx := (tlvfvTileFBM(u, v, warpFreq, warpFreq, 3, seed^0xB01) - 0.5) * 0.08
	wy := (tlvfvTileFBM(u, v, warpFreq, warpFreq, 3, seed^0xB02) - 0.5) * 0.08
	wu := tlvfvWrap01(u + wx)
	wv := tlvfvWrap01(v + wy)

	// Sharp angular volcanic glass facets from periodic Voronoi.
	cellFreq := max(2, rep*2)
	f1, edgeDist, cellID := tlvfvTileVoronoi(wu, wv, cellFreq, cellFreq, seed^0xB03)
	_, subEdge, _ := tlvfvTileVoronoi(wu, wv, cellFreq*2, cellFreq*2, seed^0xB04)

	flowBand := tlvfvTileFBM(u, v, max(2, rep), max(6, rep*6), 4, seed^0xB05)
	detailNoise := tlvfvTileFBM(u, v, max(8, rep*8), max(8, rep*8), 4, seed^0xB06)
	microNoise := tlvfvTileFBM(u, v, max(20, rep*20), max(20, rep*20), 3, seed^0xB07)

	// Conchoidal fracture ripples: curved shell-like shockwave arcs radiating inside each facet.
	rippleFreq := 6.0 + 4.0*cellID
	conchoidal := 0.5 + 0.5*math.Sin(f1*rippleFreq*math.Pi*2.0+flowBand*3.5)
	conchoidal = math.Pow(conchoidal, 1.35)

	// Deep fracture crevices between obsidian blocks and fine secondary splinters.
	crevice := 1.0 - tlvfvSmoothstep(0.012, 0.085+0.03*wear, edgeDist)
	subCrevice := (1.0 - tlvfvSmoothstep(0.006, 0.042, subEdge)) * 0.55
	crackMask := tlvfvClamp(math.Max(crevice, subCrevice), 0, 1)

	// Deep smoky black glass with subtle cool slate/blue-violet sheen across facets.
	facetTone := (cellID - 0.5) * 0.065
	glassBase := tlvfvRGB{
		r: tlvfvClamp(0.055+facetTone*0.85+conchoidal*0.032+flowBand*0.025, 0.02, 0.22),
		g: tlvfvClamp(0.060+facetTone*0.95+conchoidal*0.038+flowBand*0.028, 0.02, 0.24),
		b: tlvfvClamp(0.074+facetTone*1.15+conchoidal*0.048+flowBand*0.032, 0.03, 0.28),
	}
	// Subtle sharp glint along fracture rims.
	rimHighlight := tlvfvSmoothstep(0.06, 0.14, edgeDist) * (1.0 - tlvfvSmoothstep(0.14, 0.24, edgeDist))
	glassBase = tlvfvLerpRGB(glassBase, tlvfvRGB{0.18, 0.21, 0.26}, rimHighlight*0.32*(1.0-0.5*wear))

	if hasTint {
		glassBase = tlvfvLerpRGB(glassBase, tlvfvRGB{tintCol.r * 0.42, tintCol.g * 0.42, tintCol.b * 0.46}, 0.48)
	}

	// Dusty pumice ash settled in fracture crevices and weathered pits.
	pumiceMask := tlvfvClamp(crackMask*(0.35+0.65*wear)+wear*0.28*tlvfvSmoothstep(0.58, 0.88, detailNoise), 0, 1)
	pumiceCol := tlvfvLerpRGB(tlvfvRGB{0.34, 0.33, 0.31}, tlvfvRGB{0.48, 0.46, 0.43}, detailNoise)
	col = tlvfvLerpRGB(glassBase, pumiceCol, pumiceMask*0.82)

	// Height: terraced glossy glass slabs + sharp conchoidal ripples + sunken fracture seams.
	slabElev := 0.56 + 0.18*cellID + 0.10*conchoidal + 0.05*flowBand + (microNoise-0.5)*0.015
	creviceElev := 0.14 + 0.08*detailNoise
	height = tlvfvLerp(slabElev, creviceElev, crackMask)

	// Roughness: very low glossy vitreous facets contrasted sharply against matte pumice dust.
	glassRough := tlvfvClamp(0.08+0.07*conchoidal+0.05*flowBand+0.08*wear*detailNoise, 0.06, 0.28)
	pumiceRough := tlvfvClamp(0.80+0.14*detailNoise, 0.74, 0.96)
	rough = tlvfvLerp(glassRough, pumiceRough, pumiceMask)

	aoBias = crackMask*0.58 + (1.0-conchoidal)*0.08
	molten = 0
	return col, height, rough, aoBias, molten
}

// tlvfvComputeSeamDiff returns the average absolute wrap-boundary height jump in [0, 1].
func tlvfvComputeSeamDiff(buf []float64, w, h int) float64 {
	var sum float64
	for y := 0; y < h; y++ {
		sum += math.Abs(buf[y*w] - buf[y*w+w-1])
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(buf[x] - buf[(h-1)*w+x])
	}
	return sum / float64(w+h)
}

// tlvfvTileVoronoi evaluates a strictly periodic 2D Voronoi cellular field.
// Returns f1 (distance to nearest site), edgeDist (f2 - f1), and deterministic cellID in [0, 1].
func tlvfvTileVoronoi(u, v float64, px, py int, seed uint64) (f1, edgeDist, cellID float64) {
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	d1 := 1e9
	d2 := 1e9
	var bestHash uint64

	for dy := -1; dy <= 1; dy++ {
		cy := tlvfvMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tlvfvMod(ix+dx, px)
			h := tlvfvHash2D(cx, cy, seed)
			ox := float64(h&0xFFFF) / 65536.0
			oy := float64((h>>16)&0xFFFF) / 65536.0

			rx := float64(dx) + ox - fx
			ry := float64(dy) + oy - fy
			dist := math.Sqrt(rx*rx + ry*ry)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestHash = h
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return d1, d2 - d1, float64((bestHash>>32)&0xFFFF) / 65535.0
}

func tlvfvTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tlvfvTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B97F4A7C15)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tlvfvTileRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		n := tlvfvTileValueNoise(u, v, fx, fy, seed+uint64(i)*0x94D049BB133111EB)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tlvfvTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	gx := u * float64(px)
	gy := v * float64(py)
	x0 := int(math.Floor(gx))
	y0 := int(math.Floor(gy))
	fx := gx - float64(x0)
	fy := gy - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tlvfvMod(x0, px)
	iy0 := tlvfvMod(y0, py)
	ix1 := tlvfvMod(x0+1, px)
	iy1 := tlvfvMod(y0+1, py)

	n00 := tlvfvHashFloat(ix0, iy0, seed)
	n10 := tlvfvHashFloat(ix1, iy0, seed)
	n01 := tlvfvHashFloat(ix0, iy1, seed)
	n11 := tlvfvHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tlvfvHash2D(x, y int, seed uint64) uint64 {
	z := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func tlvfvHashFloat(x, y int, seed uint64) float64 {
	return float64(tlvfvHash2D(x, y, seed)&0xFFFFFF) / 16777215.0
}

func tlvfvMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tlvfvWrap01(v float64) float64 {
	return v - math.Floor(v)
}

func tlvfvClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tlvfvLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlvfvLerpRGB(a, b tlvfvRGB, t float64) tlvfvRGB {
	t = tlvfvClamp(t, 0, 1)
	return tlvfvRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tlvfvSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlvfvClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tlvfvToByte(v float64) uint8 {
	v = tlvfvClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tlvfvSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tlvfvToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tlvfvRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
