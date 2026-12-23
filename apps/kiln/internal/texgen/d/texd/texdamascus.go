package texd

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
)

const (
	txdmsMinDim     = 16
	txdmsMaxDim     = 4096
	txdmsDefaultDim = 512

	txdmsMinLayers     = 2
	txdmsMaxLayers     = 32
	txdmsDefaultLayers = 10

	txdmsMinWarp     = 0.0
	txdmsMaxWarp     = 2.0
	txdmsDefaultWarp = 0.75

	txdmsMinEtch     = 0.0
	txdmsMaxEtch     = 1.0
	txdmsDefaultEtch = 0.6

	txdmsMinHammer     = 0.0
	txdmsMaxHammer     = 1.0
	txdmsDefaultHammer = 0.25

	txdmsDefaultSeed int64 = 1

	txdmsStyleSteel    = "steel"
	txdmsStyleMokume   = "mokume"
	txdmsStyleValyrian = "valyrian"

	txdmsModeAlbedo    = "albedo"
	txdmsModeNormal    = "normal"
	txdmsModeRoughness = "roughness"
	txdmsModeMetallic  = "metallic"
	txdmsModeHeight    = "height"
	txdmsModeAO        = "ao"
)

var TexdamascusCommand = &clikit.Command{
	Name:    "texdamascus",
	Summary: "Synthesize seamless procedural Damascus steel, mokume-gane copper-gold woodgrain metal, and Valyrian folded-steel PBR texture sets",
	Define:  txdmsDefine,
}

type txdmsOptions struct {
	Width        int
	Height       int
	Style        string
	Mode         string
	Layers       int
	Warp         float64
	Etch         float64
	Hammer       float64
	Seed         int64
	OutAlbedo    string
	OutNormal    string
	OutRoughness string
	OutMetallic  string
	OutHeight    string
	OutAO        string
}

type txdmsReport struct {
	Output          string  `json:"output"`
	AlbedoOutput    string  `json:"albedo_output,omitempty"`
	NormalOutput    string  `json:"normal_output,omitempty"`
	RoughnessOutput string  `json:"roughness_output,omitempty"`
	MetallicOutput  string  `json:"metallic_output,omitempty"`
	HeightOutput    string  `json:"height_output,omitempty"`
	AOOutput        string  `json:"ao_output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Style           string  `json:"style"`
	Mode            string  `json:"mode"`
	Layers          int     `json:"layers"`
	Warp            float64 `json:"warp"`
	Etch            float64 `json:"etch"`
	Hammer          float64 `json:"hammer"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"mean_height"`
	MeanRoughness   float64 `json:"mean_roughness"`
	MeanMetallic    float64 `json:"mean_metallic"`
	MeanAO          float64 `json:"mean_ao"`
	MeanLuminance   float64 `json:"mean_luminance"`
	ContrastStdDev  float64 `json:"contrast_std_dev"`
	HorizSeamMAE    float64 `json:"horiz_seam_mae"`
	VertSeamMAE     float64 `json:"vert_seam_mae"`
}

type txdmsResult struct {
	clikit.Result
	txdmsReport
}

func txdmsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		size         int
		width        int
		height       int
		styleStr     string
		modeStr      string
		layers       int
		warp         float64
		etch         float64
		hammer       float64
		seed         int64
		out          string
		outAlbedo    string
		outNormal    string
		outRoughness string
		outMetallic  string
		outHeight    string
		outAO        string
		asJSON       bool
	)

	fs.IntVar(&size, "size", txdmsDefaultDim, fmt.Sprintf("square output texture `size` in pixels (%d..%d)", txdmsMinDim, txdmsMaxDim))
	fs.IntVar(&width, "width", 0, fmt.Sprintf("optional output texture `width` in pixels (%d..%d; overrides -size)", txdmsMinDim, txdmsMaxDim))
	fs.IntVar(&height, "height", 0, fmt.Sprintf("optional output texture `height` in pixels (%d..%d; overrides -size)", txdmsMinDim, txdmsMaxDim))
	fs.StringVar(&styleStr, "style", txdmsStyleSteel, "folded-metal `style` (steel, mokume, valyrian)")
	fs.StringVar(&modeStr, "mode", txdmsModeAlbedo, "primary output PBR channel `mode` (albedo, normal, roughness, metallic, height, ao)")
	fs.IntVar(&layers, "layers", txdmsDefaultLayers, fmt.Sprintf("folded billet lamination band `count` (%d..%d)", txdmsMinLayers, txdmsMaxLayers))
	fs.Float64Var(&warp, "warp", txdmsDefaultWarp, fmt.Sprintf("domain-warp swirl turbulence `strength` (%g..%g)", txdmsMinWarp, txdmsMaxWarp))
	fs.Float64Var(&etch, "etch", txdmsDefaultEtch, fmt.Sprintf("acid-etch relief and micro-groove `depth` (%g..%g)", txdmsMinEtch, txdmsMaxEtch))
	fs.Float64Var(&hammer, "hammer", txdmsDefaultHammer, fmt.Sprintf("forged hammer dimple `intensity` (%g..%g)", txdmsMinHammer, txdmsMaxHammer))
	fs.Int64Var(&seed, "seed", txdmsDefaultSeed, "deterministic integer `seed` for swirl and hammer variation")
	fs.StringVar(&out, "o", "", "output primary Damascus metal PNG `file` (required)")
	fs.StringVar(&outAlbedo, "out-albedo", "", "optional companion sRGB albedo PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional companion grayscale metallic map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex damascus takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex damascus requires -o <output.png>")
		}

		style, err := txdmsParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := txdmsParseMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}

		if err := txdmsCheckIntRange("size", size, txdmsMinDim, txdmsMaxDim); err != nil {
			return err
		}
		w := size
		h := size
		if width != 0 {
			if err := txdmsCheckIntRange("width", width, txdmsMinDim, txdmsMaxDim); err != nil {
				return err
			}
			w = width
		}
		if height != 0 {
			if err := txdmsCheckIntRange("height", height, txdmsMinDim, txdmsMaxDim); err != nil {
				return err
			}
			h = height
		}
		if err := txdmsCheckIntRange("layers", layers, txdmsMinLayers, txdmsMaxLayers); err != nil {
			return err
		}
		if err := txdmsCheckFloatRange("warp", warp, txdmsMinWarp, txdmsMaxWarp); err != nil {
			return err
		}
		if err := txdmsCheckFloatRange("etch", etch, txdmsMinEtch, txdmsMaxEtch); err != nil {
			return err
		}
		if err := txdmsCheckFloatRange("hammer", hammer, txdmsMinHammer, txdmsMaxHammer); err != nil {
			return err
		}

		opts := txdmsOptions{
			Width:        w,
			Height:       h,
			Style:        style,
			Mode:         mode,
			Layers:       layers,
			Warp:         warp,
			Etch:         etch,
			Hammer:       hammer,
			Seed:         seed,
			OutAlbedo:    outAlbedo,
			OutNormal:    outNormal,
			OutRoughness: outRoughness,
			OutMetallic:  outMetallic,
			OutHeight:    outHeight,
			OutAO:        outAO,
		}

		report, err := txdmsGenerateFile(out, opts)
		if err != nil {
			return err
		}

		doc := txdmsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texdamascus"},
			txdmsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, layers=%d, warp=%.2f, etch=%.2f, hammer=%.2f, rough=%.4f, metal=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Layers, report.Warp, report.Etch, report.Hammer,
				report.MeanRoughness, report.MeanMetallic, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txdmsParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case txdmsStyleSteel:
		return txdmsStyleSteel, nil
	case txdmsStyleMokume:
		return txdmsStyleMokume, nil
	case txdmsStyleValyrian:
		return txdmsStyleValyrian, nil
	default:
		return "", fmt.Errorf("unknown style %q (want steel, mokume, valyrian)", s)
	}
}

func txdmsParseMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case txdmsModeAlbedo:
		return txdmsModeAlbedo, nil
	case txdmsModeNormal:
		return txdmsModeNormal, nil
	case txdmsModeRoughness:
		return txdmsModeRoughness, nil
	case txdmsModeMetallic:
		return txdmsModeMetallic, nil
	case txdmsModeHeight:
		return txdmsModeHeight, nil
	case txdmsModeAO:
		return txdmsModeAO, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want albedo, normal, roughness, metallic, height, ao)", s)
	}
}

func txdmsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txdmsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

type txdmsSample struct {
	albedo    [3]float64
	height    float64
	roughness float64
	metallic  float64
	crevice   float64
}

func txdmsGenerateFile(outPath string, opts txdmsOptions) (txdmsReport, error) {
	w := opts.Width
	h := opts.Height
	total := w * h

	albedoBuf := make([][3]float64, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	metalBuf := make([]float64, total)
	creviceBuf := make([]float64, total)

	var heightSum, roughSum, metalSum float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		rowIdx := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := txdmsEvalPixel(u, v, opts)
			idx := rowIdx + x
			albedoBuf[idx] = s.albedo
			heightBuf[idx] = s.height
			roughBuf[idx] = s.roughness
			metalBuf[idx] = s.metallic
			creviceBuf[idx] = s.crevice
			heightSum += s.height
			roughSum += s.roughness
			metalSum += s.metallic
		}
	}

	// Derive seamless toroidal cavity ambient occlusion from the heightfield and etch crevices.
	aoBuf := make([]float64, total)
	var aoSum float64
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		rowIdx := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w

			hc := heightBuf[rowIdx+x]
			avg1 := 0.25 * (heightBuf[rowIdx+xm] + heightBuf[rowIdx+xp] + heightBuf[ym*w+x] + heightBuf[yp*w+x])
			avg2 := 0.25 * (heightBuf[rowIdx+xm2] + heightBuf[rowIdx+xp2] + heightBuf[ym2*w+x] + heightBuf[yp2*w+x])
			cavity := math.Max(0, (0.6*avg1+0.4*avg2)-hc)
			ao := txdmsClamp01(1.0 - cavity*2.8 - creviceBuf[rowIdx+x]*0.32)
			aoBuf[rowIdx+x] = ao
			aoSum += ao
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	wantAlbedo := strings.TrimSpace(opts.OutAlbedo) != ""
	wantNormal := strings.TrimSpace(opts.OutNormal) != ""
	wantRough := strings.TrimSpace(opts.OutRoughness) != ""
	wantMetal := strings.TrimSpace(opts.OutMetallic) != ""
	wantHeight := strings.TrimSpace(opts.OutHeight) != ""
	wantAO := strings.TrimSpace(opts.OutAO) != ""

	needNormal := wantNormal || opts.Mode == txdmsModeNormal
	var normalBuf [][3]float64
	if needNormal {
		normalBuf = make([][3]float64, total)
		baseStrength := 1.6
		if opts.Style == txdmsStyleValyrian {
			baseStrength = 2.0
		} else if opts.Style == txdmsStyleMokume {
			baseStrength = 1.35
		}
		str := baseStrength * (0.45 + 0.9*opts.Etch + 0.4*opts.Hammer) * (float64(min(w, h)) / 256.0)
		str = txdmsClamp(str, 0.75, 10.0)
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

				nx := -dx * str
				ny := -dy * str
				nz := 1.0
				invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
				normalBuf[y*w+x] = [3]float64{
					nx*invLen*0.5 + 0.5,
					ny*invLen*0.5 + 0.5,
					nz*invLen*0.5 + 0.5,
				}
			}
		}
	}

	rect := image.Rect(0, 0, w, h)
	primary := image.NewNRGBA(rect)
	var albedoImg, normalImg, roughImg, metalImg, heightImg, aoImg *image.NRGBA
	if wantAlbedo {
		albedoImg = image.NewNRGBA(rect)
	}
	if wantNormal {
		normalImg = image.NewNRGBA(rect)
	}
	if wantRough {
		roughImg = image.NewNRGBA(rect)
	}
	if wantMetal {
		metalImg = image.NewNRGBA(rect)
	}
	if wantHeight {
		heightImg = image.NewNRGBA(rect)
	}
	if wantAO {
		aoImg = image.NewNRGBA(rect)
	}

	var lumaSum, lumaSqSum float64
	for y := 0; y < h; y++ {
		rowOff := y * primary.Stride
		rowIdx := y * w
		for x := 0; x < w; x++ {
			idx := rowIdx + x
			o := rowOff + x*4

			var r8, g8, b8 uint8
			switch opts.Mode {
			case txdmsModeNormal:
				nrm := normalBuf[idx]
				r8, g8, b8 = txdmsQuantizeU8(nrm[0]), txdmsQuantizeU8(nrm[1]), txdmsQuantizeU8(nrm[2])
			case txdmsModeRoughness:
				v := txdmsQuantizeU8(roughBuf[idx])
				r8, g8, b8 = v, v, v
			case txdmsModeMetallic:
				v := txdmsQuantizeU8(metalBuf[idx])
				r8, g8, b8 = v, v, v
			case txdmsModeHeight:
				v := txdmsQuantizeU8(heightBuf[idx])
				r8, g8, b8 = v, v, v
			case txdmsModeAO:
				v := txdmsQuantizeU8(aoBuf[idx])
				r8, g8, b8 = v, v, v
			default:
				c := albedoBuf[idx]
				r8, g8, b8 = txdmsQuantizeU8(c[0]), txdmsQuantizeU8(c[1]), txdmsQuantizeU8(c[2])
			}

			primary.Pix[o+0] = r8
			primary.Pix[o+1] = g8
			primary.Pix[o+2] = b8
			primary.Pix[o+3] = 255

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			lumaSum += luma
			lumaSqSum += luma * luma

			if albedoImg != nil {
				c := albedoBuf[idx]
				albedoImg.Pix[o+0] = txdmsQuantizeU8(c[0])
				albedoImg.Pix[o+1] = txdmsQuantizeU8(c[1])
				albedoImg.Pix[o+2] = txdmsQuantizeU8(c[2])
				albedoImg.Pix[o+3] = 255
			}
			if normalImg != nil {
				nrm := normalBuf[idx]
				normalImg.Pix[o+0] = txdmsQuantizeU8(nrm[0])
				normalImg.Pix[o+1] = txdmsQuantizeU8(nrm[1])
				normalImg.Pix[o+2] = txdmsQuantizeU8(nrm[2])
				normalImg.Pix[o+3] = 255
			}
			if roughImg != nil {
				v := txdmsQuantizeU8(roughBuf[idx])
				roughImg.Pix[o+0] = v
				roughImg.Pix[o+1] = v
				roughImg.Pix[o+2] = v
				roughImg.Pix[o+3] = 255
			}
			if metalImg != nil {
				v := txdmsQuantizeU8(metalBuf[idx])
				metalImg.Pix[o+0] = v
				metalImg.Pix[o+1] = v
				metalImg.Pix[o+2] = v
				metalImg.Pix[o+3] = 255
			}
			if heightImg != nil {
				v := txdmsQuantizeU8(heightBuf[idx])
				heightImg.Pix[o+0] = v
				heightImg.Pix[o+1] = v
				heightImg.Pix[o+2] = v
				heightImg.Pix[o+3] = 255
			}
			if aoImg != nil {
				v := txdmsQuantizeU8(aoBuf[idx])
				aoImg.Pix[o+0] = v
				aoImg.Pix[o+1] = v
				aoImg.Pix[o+2] = v
				aoImg.Pix[o+3] = 255
			}
		}
	}

	if err := txdmsWritePNG(outPath, primary); err != nil {
		return txdmsReport{}, err
	}
	if albedoImg != nil {
		if err := txdmsWritePNG(opts.OutAlbedo, albedoImg); err != nil {
			return txdmsReport{}, err
		}
	}
	if normalImg != nil {
		if err := txdmsWritePNG(opts.OutNormal, normalImg); err != nil {
			return txdmsReport{}, err
		}
	}
	if roughImg != nil {
		if err := txdmsWritePNG(opts.OutRoughness, roughImg); err != nil {
			return txdmsReport{}, err
		}
	}
	if metalImg != nil {
		if err := txdmsWritePNG(opts.OutMetallic, metalImg); err != nil {
			return txdmsReport{}, err
		}
	}
	if heightImg != nil {
		if err := txdmsWritePNG(opts.OutHeight, heightImg); err != nil {
			return txdmsReport{}, err
		}
	}
	if aoImg != nil {
		if err := txdmsWritePNG(opts.OutAO, aoImg); err != nil {
			return txdmsReport{}, err
		}
	}

	invTotal := 1.0 / float64(total)
	meanLuma := lumaSum * invTotal
	variance := math.Max(0, lumaSqSum*invTotal-meanLuma*meanLuma)
	horizSeam, vertSeam := txdmsSeamMAE(primary)

	return txdmsReport{
		Output:          outPath,
		AlbedoOutput:    strings.TrimSpace(opts.OutAlbedo),
		NormalOutput:    strings.TrimSpace(opts.OutNormal),
		RoughnessOutput: strings.TrimSpace(opts.OutRoughness),
		MetallicOutput:  strings.TrimSpace(opts.OutMetallic),
		HeightOutput:    strings.TrimSpace(opts.OutHeight),
		AOOutput:        strings.TrimSpace(opts.OutAO),
		Width:           w,
		Height:          h,
		Style:           opts.Style,
		Mode:            opts.Mode,
		Layers:          opts.Layers,
		Warp:            opts.Warp,
		Etch:            opts.Etch,
		Hammer:          opts.Hammer,
		Seed:            opts.Seed,
		MeanHeight:      txdmsRound4(heightSum * invTotal),
		MeanRoughness:   txdmsRound4(roughSum * invTotal),
		MeanMetallic:    txdmsRound4(metalSum * invTotal),
		MeanAO:          txdmsRound4(aoSum * invTotal),
		MeanLuminance:   txdmsRound4(meanLuma),
		ContrastStdDev:  txdmsRound4(math.Sqrt(variance)),
		HorizSeamMAE:    txdmsRound4(horizSeam),
		VertSeamMAE:     txdmsRound4(vertSeam),
	}, nil
}

// txdmsEvalPixel evaluates a seamless toroidal folded-metal PBR sample at UV (u, v) in [0, 1).
func txdmsEvalPixel(u, v float64, opts txdmsOptions) txdmsSample {
	seed := opts.Seed
	warp := opts.Warp
	etch := opts.Etch
	hammer := opts.Hammer
	layers := float64(opts.Layers)

	// Two-stage periodic domain warping for forged billet flow and swirling eddies.
	q1x := txdmsPeriodicFBM(u, v, 3, 3, 4, seed+101) - 0.5
	q1y := txdmsPeriodicFBM(u, v, 3, 3, 4, seed+211) - 0.5

	u1 := txdmsWrap01(u + 0.16*warp*q1x)
	v1 := txdmsWrap01(v + 0.16*warp*q1y)

	q2x := txdmsPeriodicFBM(u1, v1, 5, 5, 4, seed+307) - 0.5
	q2y := txdmsPeriodicFBM(u1, v1, 5, 5, 4, seed+409) - 0.5

	// Forged hammer dimple field via periodic Worley cellular distance.
	hammerDimple := 0.0
	hammerRim := 0.0
	if hammer > 0 {
		hCells := 6
		if opts.Style == txdmsStyleValyrian {
			hCells = 7
		}
		f1, f2, _ := txdmsPeriodicWorley(u, v, hCells, hCells, seed+911)
		// Concave bowl inside each peen mark with subtle raised lip at cell edges.
		bowl := 1.0 - txdmsSmoothstep(0.05, 0.68, f1)
		rim := 1.0 - txdmsSmoothstep(0.0, 0.18, f2-f1)
		hammerDimple = bowl * hammer
		hammerRim = rim * hammer
	}

	// Fine anisotropic grind/polish streaks and acid micro-pitting.
	fineGrain := txdmsPeriodicFBM(u, v, 24, 6, 3, seed+701) - 0.5
	microPit := txdmsPeriodicFBM(u, v, 32, 32, 2, seed+809) - 0.5

	switch opts.Style {
	case txdmsStyleMokume:
		return txdmsEvalMokume(u, v, q1x, q1y, q2x, q2y, layers, warp, etch, hammerDimple, hammerRim, fineGrain, microPit, seed)
	case txdmsStyleValyrian:
		return txdmsEvalValyrian(u, v, q1x, q1y, q2x, q2y, layers, warp, etch, hammerDimple, hammerRim, fineGrain, microPit, seed)
	default:
		return txdmsEvalSteel(u, v, q1x, q1y, q2x, q2y, layers, warp, etch, hammerDimple, hammerRim, fineGrain, microPit, seed)
	}
}

// txdmsEvalSteel synthesizes acid-etched Damascus folded high-carbon/nickel steel
// with swirling ladder/raindrop wave bands and alternating bright/dark metallic roughness.
func txdmsEvalSteel(u, v, q1x, q1y, q2x, q2y, layers, warp, etch, hammerDimple, hammerRim, fineGrain, microPit float64, seed int64) txdmsSample {
	// Periodic raindrop pools forged into the billet.
	rf1, _, _ := txdmsPeriodicWorley(u, v, 4, 4, seed+521)
	raindrop := math.Exp(-rf1 * rf1 * 7.5)

	// Integer direction (1, 1) guarantees exact periodicity when u or v advances by 1.
	wu := u + warp*(0.15*q1x+0.09*q2x)
	wv := v + warp*(0.15*q1y+0.09*q2y)
	swirl := txdmsPeriodicFBM(txdmsWrap01(wu), txdmsWrap01(wv), 4, 4, 3, seed+613) - 0.5

	phase := 2.0 * math.Pi * (layers*(wu+wv) + 1.65*warp*swirl + 1.15*raindrop)
	// Multi-harmonic lamination wave produces crisp folded-steel strata.
	rawWave := 0.62*math.Sin(phase) + 0.26*math.Sin(2.0*phase+0.45) + 0.12*math.Sin(3.0*phase-0.2)
	band := txdmsClamp01(0.5 + 0.5*rawWave)
	// Sharpen nickel-vs-carbon layer boundaries slightly.
	nickel := txdmsSmoothstep(0.18, 0.84, band)
	// Secondary fine internal lamination lines inside each fold.
	subLayer := 0.5 + 0.5*math.Sin(2.0*phase+0.8)

	// Palette: dark acid-etched 1095 high-carbon steel vs bright 15N20 nickel steel.
	darkSteel := [3]float64{0.20, 0.225, 0.26}
	midSteel := [3]float64{0.44, 0.48, 0.53}
	brightNickel := [3]float64{0.79, 0.825, 0.865}

	var col [3]float64
	if nickel < 0.5 {
		col = txdmsLerpRGB(darkSteel, midSteel, nickel*2.0)
	} else {
		col = txdmsLerpRGB(midSteel, brightNickel, (nickel-0.5)*2.0)
	}

	// Subtle tonal sheen variation across billet folds and hammer dimples.
	tint := 0.045*(subLayer-0.5) + 0.035*fineGrain - 0.07*hammerDimple + 0.03*hammerRim
	col = txdmsAddScalarRGB(col, tint)

	// Acid etching recesses the dark high-carbon layers while nickel ridges stand proud.
	etchRelief := (nickel - 0.5) * 0.52 * etch
	microEtch := (1.0 - nickel) * microPit * 0.06 * etch
	height := txdmsClamp01(0.54 + etchRelief + 0.06*(subLayer-0.5)*etch - 0.20*hammerDimple + 0.05*hammerRim + 0.03*fineGrain + microEtch)

	// Bright nickel bands polish smoother; etched carbon troughs stay satin-matte.
	roughness := txdmsClamp(0.41-0.23*nickel+0.08*etch*(1.0-nickel)+0.06*hammerDimple-0.03*fineGrain+0.04*microPit, 0.10, 0.72)
	metallic := txdmsClamp(0.86+0.11*nickel-0.03*etch*(1.0-nickel)-0.02*hammerDimple, 0.78, 0.99)
	crevice := txdmsClamp01((1.0-nickel)*0.45*etch + hammerDimple*0.65)

	return txdmsSample{
		albedo:    col,
		height:    height,
		roughness: roughness,
		metallic:  metallic,
		crevice:   crevice,
	}
}

// txdmsEvalMokume synthesizes Japanese mokume-gane forged copper, brass, and silver
// woodgrain-layered metal ripples.
func txdmsEvalMokume(u, v, q1x, q1y, q2x, q2y, layers, warp, etch, hammerDimple, hammerRim, fineGrain, microPit float64, seed int64) txdmsSample {
	// Elongated woodgrain knots via periodic cellular eyes stretched along U.
	kf1, _, _ := txdmsPeriodicWorley(u, v, 3, 5, seed+547)
	knot := math.Exp(-kf1 * kf1 * 6.0)

	// Horizontal grain direction (0, 1) with fluid lateral swirl produces authentic woodgrain metal strata.
	wu := u + warp*(0.18*q1x+0.10*q2x)
	wv := v + warp*(0.13*q1y+0.09*q2y)
	grainFlow := txdmsPeriodicFBM(txdmsWrap01(wu), txdmsWrap01(wv), 3, 6, 3, seed+641) - 0.5

	phase := 2.0 * math.Pi * (layers*wv + 1.55*warp*grainFlow + 1.35*knot)
	// Smooth cyclic alloy coordinate in [0, 1) through copper -> brass -> silver -> bronze.
	cycle := 0.5 + 0.5*math.Sin(phase)
	harmonic := 0.5 + 0.5*math.Sin(2.0*phase+0.6)

	copper := [3]float64{0.73, 0.37, 0.24}
	bronze := [3]float64{0.44, 0.26, 0.19}
	brass := [3]float64{0.83, 0.65, 0.31}
	silver := [3]float64{0.84, 0.83, 0.80}

	var col [3]float64
	var alloyRelief float64
	var alloyRough float64
	switch {
	case cycle < 0.25:
		t := cycle / 0.25
		col = txdmsLerpRGB(bronze, copper, t)
		alloyRelief = -0.35 + 0.35*t
		alloyRough = 0.37 - 0.08*t
	case cycle < 0.58:
		t := (cycle - 0.25) / 0.33
		col = txdmsLerpRGB(copper, brass, t)
		alloyRelief = 0.0 + 0.28*t
		alloyRough = 0.29 - 0.08*t
	case cycle < 0.82:
		t := (cycle - 0.58) / 0.24
		col = txdmsLerpRGB(brass, silver, t)
		alloyRelief = 0.28 + 0.22*t
		alloyRough = 0.21 - 0.05*t
	default:
		t := (cycle - 0.82) / 0.18
		col = txdmsLerpRGB(silver, bronze, t)
		alloyRelief = 0.50 - 0.85*t
		alloyRough = 0.16 + 0.21*t
	}

	// Fine laminated sheen and subtle patina darkening inside hammer marks.
	col = txdmsAddScalarRGB(col, 0.035*(harmonic-0.5)+0.03*fineGrain-0.06*hammerDimple+0.025*hammerRim)

	height := txdmsClamp01(0.53 + alloyRelief*0.44*etch + 0.05*(harmonic-0.5)*etch - 0.18*hammerDimple + 0.05*hammerRim + 0.03*fineGrain + 0.02*microPit)
	roughness := txdmsClamp(alloyRough+0.05*etch*(0.5-alloyRelief)+0.06*hammerDimple-0.025*fineGrain+0.03*microPit, 0.12, 0.62)
	metallic := txdmsClamp(0.89+0.08*txdmsClamp01(0.5+alloyRelief)-0.02*hammerDimple, 0.80, 0.98)
	crevice := txdmsClamp01(math.Max(0, -alloyRelief)*0.55*etch + hammerDimple*0.60)

	return txdmsSample{
		albedo:    col,
		height:    height,
		roughness: roughness,
		metallic:  metallic,
		crevice:   crevice,
	}
}

// txdmsEvalValyrian synthesizes dark smoked fantasy dragon-steel with high-contrast
// swirling charcoal-and-silver ripples and forged hammer dimples.
func txdmsEvalValyrian(u, v, q1x, q1y, q2x, q2y, layers, warp, etch, hammerDimple, hammerRim, fineGrain, microPit float64, seed int64) txdmsSample {
	// Strong secondary curl turbulence for dramatic folded dragon-steel smoke ripples.
	wu := u + warp*(0.19*q1x+0.13*q2x)
	wv := v + warp*(0.19*q1y+0.13*q2y)
	eddy := txdmsPeriodicFBM(txdmsWrap01(wu), txdmsWrap01(wv), 5, 5, 4, seed+677) - 0.5

	// Integer direction (1, 1) preserves seamless periodicity across tile edges.
	phase := 2.0 * math.Pi * (layers*(wu+wv) + 2.1*warp*eddy)
	// Narrow luminous silver veins cutting through broad smoked-obsidian steel bands.
	wave := 0.5 + 0.5*math.Sin(phase)
	vein := math.Pow(txdmsClamp01(0.5+0.5*math.Sin(phase+0.35*math.Sin(2.0*phase))), 2.6)
	secondaryVein := math.Pow(txdmsClamp01(0.5+0.5*math.Sin(2.0*phase-0.5)), 4.0) * 0.45
	silverFactor := txdmsClamp01(vein + secondaryVein)

	obsidian := [3]float64{0.105, 0.118, 0.148}
	smokedBlue := [3]float64{0.23, 0.265, 0.335}
	brightSilver := [3]float64{0.78, 0.83, 0.89}

	base := txdmsLerpRGB(obsidian, smokedBlue, txdmsSmoothstep(0.2, 0.85, wave))
	col := txdmsLerpRGB(base, brightSilver, silverFactor)

	// Hammer dimples darken concave basins and catch faint specular highlights on rims.
	col = txdmsAddScalarRGB(col, 0.03*fineGrain-0.065*hammerDimple+0.04*hammerRim)

	height := txdmsClamp01(0.50 + (silverFactor-0.35)*0.56*etch + (wave-0.5)*0.12*etch - 0.24*hammerDimple + 0.07*hammerRim + 0.025*fineGrain + 0.04*(1.0-silverFactor)*microPit*etch)
	roughness := txdmsClamp(0.46-0.31*silverFactor+0.07*etch*(1.0-silverFactor)+0.08*hammerDimple-0.03*hammerRim+0.04*microPit, 0.10, 0.76)
	metallic := txdmsClamp(0.84+0.14*silverFactor-0.03*hammerDimple, 0.76, 0.99)
	crevice := txdmsClamp01((1.0-silverFactor)*0.40*etch + hammerDimple*0.75)

	return txdmsSample{
		albedo:    col,
		height:    height,
		roughness: roughness,
		metallic:  metallic,
		crevice:   crevice,
	}
}

func txdmsPeriodicFBM(u, v float64, basePX, basePY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := basePX, basePY
	for i := 0; i < octaves; i++ {
		sum += amp * txdmsPeriodicValueNoise(u, v, px, py, seed+int64(i)*131)
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func txdmsPeriodicValueNoise(u, v float64, px, py int, seed int64) float64 {
	fx := txdmsWrap01(u) * float64(px)
	fy := txdmsWrap01(v) * float64(py)

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	n00 := txdmsHash2D(ix0, iy0, seed)
	n10 := txdmsHash2D(ix1, iy0, seed)
	n01 := txdmsHash2D(ix0, iy1, seed)
	n11 := txdmsHash2D(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func txdmsPeriodicWorley(u, v float64, cx, cy int, seed int64) (f1, f2, cellHash float64) {
	fx := txdmsWrap01(u) * float64(cx)
	fy := txdmsWrap01(v) * float64(cy)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		ny := iy + dy
		wy := ((ny % cy) + cy) % cy
		for dx := -1; dx <= 1; dx++ {
			nx := ix + dx
			wx := ((nx % cx) + cx) % cx

			jx := 0.15 + 0.70*txdmsHash2D(wx, wy, seed+17)
			jy := 0.15 + 0.70*txdmsHash2D(wx, wy, seed+53)
			px := float64(nx) + jx
			py := float64(ny) + jy
			dist := math.Hypot(px-fx, py-fy)
			if dist < f1 {
				f2 = f1
				f1 = dist
				cellHash = txdmsHash2D(wx, wy, seed+97)
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2, cellHash
}

func txdmsHash2D(x, y int, seed int64) float64 {
	h := uint64(int64(x))*0x9e3779b97f4a7c15 ^
		uint64(int64(y))*0xbf58476d1ce4e5b9 ^
		uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func txdmsWritePNG(path string, img image.Image) error {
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

func txdmsSeamMAE(img *image.NRGBA) (horiz, vert float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	var hSum float64
	for y := 0; y < h; y++ {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
	}
	var vSum float64
	for x := 0; x < w; x++ {
		oT := x * 4
		oB := (h-1)*img.Stride + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	horiz = hSum / (float64(h) * 3.0 * 255.0)
	vert = vSum / (float64(w) * 3.0 * 255.0)
	return horiz, vert
}

func txdmsWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v >= 1.0 {
		return 0.0
	}
	return v
}

func txdmsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txdmsClamp01(v float64) float64 {
	return txdmsClamp(v, 0.0, 1.0)
}

func txdmsSmoothstep(edge0, edge1, x float64) float64 {
	t := txdmsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func txdmsLerpRGB(a, b [3]float64, t float64) [3]float64 {
	t = txdmsClamp01(t)
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func txdmsAddScalarRGB(c [3]float64, delta float64) [3]float64 {
	return [3]float64{
		txdmsClamp01(c[0] + delta),
		txdmsClamp01(c[1] + delta),
		txdmsClamp01(c[2] + delta),
	}
}

func txdmsQuantizeU8(v float64) uint8 {
	return uint8(math.Round(txdmsClamp01(v) * 255.0))
}

func txdmsRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
