package texbr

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
	txbrDefaultSize           = 256
	txbrMinDim                = 16
	txbrMaxDim                = 2048
	txbrDefaultStyle          = txbrStyleRope
	txbrDefaultMode           = txbrModeAlbedo
	txbrDefaultStrands        = 4
	txbrMinStrands            = 1
	txbrMaxStrands            = 16
	txbrDefaultTightness      = 0.72
	txbrMinTightness          = 0.2
	txbrMaxTightness          = 1.0
	txbrDefaultWear           = 0.2
	txbrMinWear               = 0.0
	txbrMaxWear               = 1.0
	txbrDefaultNormalStrength = 2.5
	txbrMinNormalStrength     = 0.1
	txbrMaxNormalStrength     = 10.0
	txbrDefaultSeed           = int64(42)
)

type txbrStyle string

const (
	txbrStyleRope   txbrStyle = "rope"
	txbrStyleWicker txbrStyle = "wicker"
	txbrStyleWire   txbrStyle = "wire"
)

type txbrMode string

const (
	txbrModeAlbedo    txbrMode = "albedo"
	txbrModeNormal    txbrMode = "normal"
	txbrModeRoughness txbrMode = "roughness"
	txbrModeMetallic  txbrMode = "metallic"
	txbrModeHeight    txbrMode = "height"
	txbrModeAO        txbrMode = "ao"
)

var TexbraidCommand = &clikit.Command{
	Name:    "texbraid",
	Summary: "Synthesize seamless procedural braided hemp rope, woven rattan wicker basket, and steel wire-mesh cable braid PBR textures",
	Define:  txbrDefine,
}

type txbrOptions struct {
	Width          int
	Height         int
	Style          txbrStyle
	Mode           txbrMode
	Strands        int
	Tightness      float64
	Wear           float64
	NormalStrength float64
	Seed           int64
	OutNormal      string
	OutRoughness   string
	OutMetallic    string
	OutHeight      string
	OutAO          string
}

type txbrReport struct {
	Output          string  `json:"output"`
	NormalOutput    string  `json:"normal_output,omitempty"`
	RoughnessOutput string  `json:"roughness_output,omitempty"`
	MetallicOutput  string  `json:"metallic_output,omitempty"`
	HeightOutput    string  `json:"height_output,omitempty"`
	AOOutput        string  `json:"ao_output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Style           string  `json:"style"`
	Mode            string  `json:"mode"`
	Strands         int     `json:"strands"`
	Tightness       float64 `json:"tightness"`
	Wear            float64 `json:"wear"`
	NormalStrength  float64 `json:"normal_strength"`
	Seed            int64   `json:"seed"`
	MeanHeight      float64 `json:"mean_height"`
	MeanRoughness   float64 `json:"mean_roughness"`
	MeanMetallic    float64 `json:"mean_metallic"`
	MeanAO          float64 `json:"mean_ao"`
	MeanLuminance   float64 `json:"mean_luminance"`
	ContrastStdDev  float64 `json:"contrast_std_dev"`
	SeamMAE         float64 `json:"seam_mae"`
}

type txbrResult struct {
	clikit.Result
	txbrReport
}

type txbrRGB struct {
	r, g, b float64
}

type txbrSample struct {
	albedo    txbrRGB
	height    float64
	roughness float64
	metallic  float64
	creviceAO float64
}

type txbrMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	metallic  *image.NRGBA
	height    *image.NRGBA
	ao        *image.NRGBA
}

func txbrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		size           int
		width          int
		height         int
		styleStr       string
		modeStr        string
		strands        int
		tightness      float64
		wear           float64
		normalStrength float64
		seed           int64
		out            string
		outNormal      string
		outRoughness   string
		outMetallic    string
		outHeight      string
		outAO          string
		asJSON         bool
	)

	fs.IntVar(&size, "size", txbrDefaultSize, fmt.Sprintf("square texture `size` in pixels (%d..%d; overridden by -width/-height)", txbrMinDim, txbrMaxDim))
	fs.IntVar(&width, "width", txbrDefaultSize, fmt.Sprintf("output texture `width` in pixels (%d..%d)", txbrMinDim, txbrMaxDim))
	fs.IntVar(&height, "height", txbrDefaultSize, fmt.Sprintf("output texture `height` in pixels (%d..%d)", txbrMinDim, txbrMaxDim))
	fs.StringVar(&styleStr, "style", string(txbrDefaultStyle), "braid material `style` (rope, wicker, wire)")
	fs.StringVar(&modeStr, "mode", string(txbrDefaultMode), "primary output PBR channel `mode` (albedo, normal, roughness, metallic, height, ao)")
	fs.IntVar(&strands, "strands", txbrDefaultStrands, fmt.Sprintf("periodic braid repeat `count` per tile (%d..%d)", txbrMinStrands, txbrMaxStrands))
	fs.Float64Var(&tightness, "tightness", txbrDefaultTightness, fmt.Sprintf("braid weave packing `tightness` (%g..%g)", txbrMinTightness, txbrMaxTightness))
	fs.Float64Var(&wear, "wear", txbrDefaultWear, fmt.Sprintf("aging, fray, scuff, or tarnish `wear` intensity (%g..%g)", txbrMinWear, txbrMaxWear))
	fs.Float64Var(&normalStrength, "normal-strength", txbrDefaultNormalStrength, fmt.Sprintf("tangent-space normal map `strength` (%g..%g)", txbrMinNormalStrength, txbrMaxNormalStrength))
	fs.Int64Var(&seed, "seed", txbrDefaultSeed, "deterministic integer `seed` for fiber, tonal, and wear variation")
	fs.StringVar(&out, "o", "", "primary output braided texture PNG `file` (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional companion grayscale metallic map PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion grayscale height/displacement map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion map PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex braid takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex braid requires -o <output.png>")
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		if set["size"] {
			if err := txbrCheckIntRange("size", size, txbrMinDim, txbrMaxDim); err != nil {
				return err
			}
			if !set["width"] {
				width = size
			}
			if !set["height"] {
				height = size
			}
		}

		style, err := txbrParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := txbrParseMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := txbrCheckIntRange("width", width, txbrMinDim, txbrMaxDim); err != nil {
			return err
		}
		if err := txbrCheckIntRange("height", height, txbrMinDim, txbrMaxDim); err != nil {
			return err
		}
		if err := txbrCheckIntRange("strands", strands, txbrMinStrands, txbrMaxStrands); err != nil {
			return err
		}
		if err := txbrCheckFloatRange("tightness", tightness, txbrMinTightness, txbrMaxTightness); err != nil {
			return err
		}
		if err := txbrCheckFloatRange("wear", wear, txbrMinWear, txbrMaxWear); err != nil {
			return err
		}
		if err := txbrCheckFloatRange("normal-strength", normalStrength, txbrMinNormalStrength, txbrMaxNormalStrength); err != nil {
			return err
		}

		opts := txbrOptions{
			Width:          width,
			Height:         height,
			Style:          style,
			Mode:           mode,
			Strands:        strands,
			Tightness:      tightness,
			Wear:           wear,
			NormalStrength: normalStrength,
			Seed:           seed,
			OutNormal:      outNormal,
			OutRoughness:   outRoughness,
			OutMetallic:    outMetallic,
			OutHeight:      outHeight,
			OutAO:          outAO,
		}

		report, err := txbrGenerateFile(out, opts)
		if err != nil {
			return err
		}

		doc := txbrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texbraid"},
			txbrReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, strands=%d, height=%.4f, rough=%.4f, metal=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Strands, report.MeanHeight, report.MeanRoughness, report.MeanMetallic, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txbrParseStyle(s string) (txbrStyle, error) {
	switch txbrStyle(strings.ToLower(strings.TrimSpace(s))) {
	case txbrStyleRope:
		return txbrStyleRope, nil
	case txbrStyleWicker:
		return txbrStyleWicker, nil
	case txbrStyleWire:
		return txbrStyleWire, nil
	default:
		return "", fmt.Errorf("unknown style %q (want rope, wicker, or wire)", s)
	}
}

func txbrParseMode(s string) (txbrMode, error) {
	switch txbrMode(strings.ToLower(strings.TrimSpace(s))) {
	case txbrModeAlbedo:
		return txbrModeAlbedo, nil
	case txbrModeNormal:
		return txbrModeNormal, nil
	case txbrModeRoughness:
		return txbrModeRoughness, nil
	case txbrModeMetallic:
		return txbrModeMetallic, nil
	case txbrModeHeight:
		return txbrModeHeight, nil
	case txbrModeAO:
		return txbrModeAO, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want albedo, normal, roughness, metallic, height, or ao)", s)
	}
}

func txbrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txbrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txbrGenerateFile(outPath string, opts txbrOptions) (txbrReport, error) {
	maps, report := txbrSynthesize(opts)
	report.Output = outPath

	var primary *image.NRGBA
	switch opts.Mode {
	case txbrModeAlbedo:
		primary = maps.albedo
	case txbrModeNormal:
		primary = maps.normal
	case txbrModeRoughness:
		primary = maps.roughness
	case txbrModeMetallic:
		primary = maps.metallic
	case txbrModeHeight:
		primary = maps.height
	case txbrModeAO:
		primary = maps.ao
	}
	if err := txbrWritePNG(outPath, primary); err != nil {
		return txbrReport{}, err
	}

	if strings.TrimSpace(opts.OutNormal) != "" {
		if err := txbrWritePNG(opts.OutNormal, maps.normal); err != nil {
			return txbrReport{}, err
		}
		report.NormalOutput = opts.OutNormal
	}
	if strings.TrimSpace(opts.OutRoughness) != "" {
		if err := txbrWritePNG(opts.OutRoughness, maps.roughness); err != nil {
			return txbrReport{}, err
		}
		report.RoughnessOutput = opts.OutRoughness
	}
	if strings.TrimSpace(opts.OutMetallic) != "" {
		if err := txbrWritePNG(opts.OutMetallic, maps.metallic); err != nil {
			return txbrReport{}, err
		}
		report.MetallicOutput = opts.OutMetallic
	}
	if strings.TrimSpace(opts.OutHeight) != "" {
		if err := txbrWritePNG(opts.OutHeight, maps.height); err != nil {
			return txbrReport{}, err
		}
		report.HeightOutput = opts.OutHeight
	}
	if strings.TrimSpace(opts.OutAO) != "" {
		if err := txbrWritePNG(opts.OutAO, maps.ao); err != nil {
			return txbrReport{}, err
		}
		report.AOOutput = opts.OutAO
	}

	return report, nil
}

func txbrWritePNG(path string, img *image.NRGBA) error {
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

func txbrSynthesize(opts txbrOptions) (txbrMaps, txbrReport) {
	w, h := opts.Width, opts.Height
	n := w * h

	heights := make([]float64, n)
	roughs := make([]float64, n)
	metals := make([]float64, n)
	creviceAOs := make([]float64, n)
	albedos := make([]txbrRGB, n)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			var s txbrSample
			switch opts.Style {
			case txbrStyleRope:
				s = txbrEvalRope(u, v, opts)
			case txbrStyleWicker:
				s = txbrEvalWicker(u, v, opts)
			case txbrStyleWire:
				s = txbrEvalWire(u, v, opts)
			}
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = txbrClamp01(s.height)
			roughs[idx] = txbrClamp01(s.roughness)
			metals[idx] = txbrClamp01(s.metallic)
			creviceAOs[idx] = txbrClamp01(s.creviceAO)
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	metalImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)

	// Scale normal gradient relative to resolution so apparent bump depth stays consistent across sizes.
	gradScale := opts.NormalStrength * float64(w+h) * 0.008

	// Compute toroidal horizon/cavity AO offsets scaled gently with texture size.
	aoRad := max(1, min(w, h)/64)
	aoOffsets := [8][2]int{
		{aoRad, 0}, {-aoRad, 0}, {0, aoRad}, {0, -aoRad},
		{aoRad, aoRad}, {-aoRad, aoRad}, {aoRad, -aoRad}, {-aoRad, -aoRad},
	}

	var sumH, sumR, sumM, sumAO, sumLum, sumLum2 float64

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			idx := row + x

			// Albedo
			c := albedos[idx]
			r8 := txbrToByte(txbrClamp01(c.r))
			g8 := txbrToByte(txbrClamp01(c.g))
			b8 := txbrToByte(txbrClamp01(c.b))
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			lum := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLum += lum
			sumLum2 += lum * lum

			// Height, Roughness, Metallic
			hv := heights[idx]
			rv := roughs[idx]
			mv := metals[idx]
			sumH += hv
			sumR += rv
			sumM += mv

			hb := txbrToByte(hv)
			rb := txbrToByte(rv)
			mb := txbrToByte(mv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			metalImg.SetNRGBA(x, y, color.NRGBA{R: mb, G: mb, B: mb, A: 255})

			// Toroidal Sobel gradient for seamless tangent-space normal map (OpenGL +Y up).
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

			nx := -dx * gradScale
			ny := dy * gradScale
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: txbrToByte(nx*0.5 + 0.5),
				G: txbrToByte(ny*0.5 + 0.5),
				B: txbrToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Combine analytical weave crevice AO with local height-horizon occlusion.
			occ := 0.0
			for _, off := range aoOffsets {
				ox := (x + off[0] + w) % w
				oy := (y + off[1] + h) % h
				diff := heights[oy*w+ox] - hv
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := txbrClamp01(1.0 - (occ/8.0)*2.2)
			ao := txbrClamp01(creviceAOs[idx]*0.68 + horizonAO*0.32)
			sumAO += ao
			aob := txbrToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aob, G: aob, B: aob, A: 255})
		}
	}

	invN := 1.0 / float64(n)
	meanLum := sumLum * invN
	variance := sumLum2*invN - meanLum*meanLum
	if variance < 0 {
		variance = 0
	}

	// Measure toroidal edge continuity (adjacent-pixel step across seam vs interior).
	seamMAE := txbrComputeSeamMAE(albedos, w, h)

	report := txbrReport{
		Width:          w,
		Height:         h,
		Style:          string(opts.Style),
		Mode:           string(opts.Mode),
		Strands:        opts.Strands,
		Tightness:      opts.Tightness,
		Wear:           opts.Wear,
		NormalStrength: opts.NormalStrength,
		Seed:           opts.Seed,
		MeanHeight:     sumH * invN,
		MeanRoughness:  sumR * invN,
		MeanMetallic:   sumM * invN,
		MeanAO:         sumAO * invN,
		MeanLuminance:  meanLum,
		ContrastStdDev: math.Sqrt(variance),
		SeamMAE:        seamMAE,
	}

	return txbrMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		metallic:  metalImg,
		height:    heightImg,
		ao:        aoImg,
	}, report
}

// txbrEvalRope synthesizes a twisted multi-strand hemp/manila rope braid.
func txbrEvalRope(u, v float64, opts txbrOptions) txbrSample {
	m := 2 * opts.Strands
	mf := float64(m)
	seed := uint64(opts.Seed) ^ 0x51a7e123c0ffee01

	// Subtle organic warp so strands feel hand-laid rather than mechanically rigid,
	// strictly periodic on [0,1)^2.
	warpU := (txbrPeriodicFBM(u, v, m, m, 2, seed+11) - 0.5) * 0.012
	warpV := (txbrPeriodicFBM(u, v, m, m, 2, seed+29) - 0.5) * 0.012
	wu := u + warpU
	wv := v + warpV

	// +45 and -45 degree diagonal braid coordinates; shifting u or v by 1 shifts both by even integer m.
	p := (wu + wv) * mf
	q := (wu - wv) * mf

	ip, fp := txbrFloorFrac(p)
	iq, fq := txbrFloorFrac(q)

	// Centered cross-section coordinates in [-0.5, 0.5).
	xp := fp - 0.5
	xq := fq - 0.5

	// Over-under parity invariant across tile boundaries because m is even.
	pOver := ((ip + iq) & 1) == 0

	// Strand half-width controlled by tightness.
	halfW := 0.27 + 0.21*opts.Tightness

	// Evaluate rounded cylindrical cross-section + over-under weave arch for both crossing strands.
	// When strand P is over Q at this cell, P arches up near xq=0 and dips near |xq|=0.5.
	archP := 0.5 + 0.5*math.Cos(math.Pi*2.0*xq)
	archQ := 0.5 + 0.5*math.Cos(math.Pi*2.0*xp)
	if !pOver {
		archP = 1.0 - archP
	} else {
		archQ = 1.0 - archQ
	}

	profP := txbrRoundProfile(xp, halfW)
	profQ := txbrRoundProfile(xq, halfW)

	// Twist sub-plies (3 twisted cordage plies spiraling along each diagonal strand).
	plyP := 0.5 + 0.5*math.Sin(2.0*math.Pi*(q*1.5+xp*3.2))
	plyQ := 0.5 + 0.5*math.Sin(2.0*math.Pi*(p*1.5+xq*3.2))

	hP := 0.0
	if profP > 0 {
		hP = profP*(0.30+0.56*archP) + profP*0.09*plyP
	}
	hQ := 0.0
	if profQ > 0 {
		hQ = profQ*(0.30+0.56*archQ) + profQ*0.09*plyQ
	}

	// Pick the dominant visible strand (smooth overlap at crossing shoulders).
	var height, alongCoord, acrossCoord, plyVal, archVal float64
	var strandID int
	isP := hP >= hQ
	if isP {
		height = hP
		alongCoord = q
		acrossCoord = xp
		plyVal = plyP
		archVal = archP
		strandID = txbrWrapInt(ip, m)
	} else {
		height = hQ
		alongCoord = p
		acrossCoord = xq
		plyVal = plyQ
		archVal = archQ
		strandID = txbrWrapInt(iq, m) + m
	}

	// Fine diagonal hemp fiber striations running along the twisted plies.
	fiberWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(acrossCoord*14.0+alongCoord*4.0))
	microFiber := txbrPeriodicFBM(u, v, m*6, m*6, 3, seed+71)
	fuzzyNoise := txbrPeriodicValueNoise(u, v, m*12, m*12, seed+137)

	// Per-strand tonal variation (periodic via wrapped strandID).
	strandTone := txbrHash1D(uint64(strandID), seed+211)

	inStrand := txbrSmoothstep(0.02, 0.14, height)
	height = txbrClamp01(height + inStrand*((fiberWave-0.5)*0.055+(microFiber-0.5)*0.06))

	// Hemp / manila color palette: warm straw highlight, raw hemp midtone, deep shadow valley.
	colDark := txbrRGB{0.22, 0.15, 0.08}
	colMid := txbrRGB{0.56, 0.43, 0.26}
	colLight := txbrRGB{0.76, 0.63, 0.43}

	base := txbrLerpRGB(colMid, colLight, 0.35*plyVal+0.35*fiberWave+0.30*strandTone)
	// Slight golden-brown variation across fibers.
	base.r += (microFiber - 0.5) * 0.08
	base.g += (microFiber - 0.5) * 0.065
	base.b += (microFiber - 0.5) * 0.04

	// Wear introduces sun-bleached pale frayed lint fibers on raised crowns.
	wearMask := txbrClamp01((microFiber*0.65 + fuzzyNoise*0.35) * opts.Wear * (0.4 + 0.6*archVal))
	frayCol := txbrRGB{0.82, 0.76, 0.64}
	base = txbrLerpRGB(base, frayCol, wearMask*0.42)

	// Deep inter-strand crevice occlusion darkening.
	crevice := txbrClamp01(inStrand*(0.35+0.65*archVal) + 0.08)
	albedo := txbrLerpRGB(colDark, base, txbrSmoothstep(0.05, 0.85, crevice))

	// Organic hemp is matte and fibrous.
	roughness := txbrClamp01(0.94 - 0.14*inStrand*archVal + (fuzzyNoise-0.5)*0.06 + wearMask*0.04)

	return txbrSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		metallic:  0.0,
		creviceAO: txbrClamp01(0.16 + 0.84*crevice),
	}
}

// txbrEvalWicker synthesizes an over-under basketweave woven rattan/bamboo wicker surface.
func txbrEvalWicker(u, v float64, opts txbrOptions) txbrSample {
	m := 2 * opts.Strands
	mf := float64(m)
	seed := uint64(opts.Seed) ^ 0x771c3e4b900d1234

	// Very slight organic hand-woven irregularity (periodic).
	jitU := (txbrPeriodicFBM(u, v, m, m, 2, seed+17) - 0.5) * 0.008
	jitV := (txbrPeriodicFBM(u, v, m, m, 2, seed+37) - 0.5) * 0.008
	wu := u + jitU
	wv := v + jitV

	pu := wu * mf
	pv := wv * mf
	iu, fu := txbrFloorFrac(pu)
	iv, fv := txbrFloorFrac(pv)

	xu := fu - 0.5
	xv := fv - 0.5

	// Over-under checkerboard parity: weft (horizontal) over warp (vertical) when (iu+iv) is even.
	weftOver := ((iu + iv) & 1) == 0

	// Split-cane strip half-width.
	halfW := 0.29 + 0.19*opts.Tightness

	// Flatter-topped domed cane cross-section with crisp rolled edges.
	profWeft := txbrCaneProfile(xv, halfW)
	profWarp := txbrCaneProfile(xu, halfW)

	// Arch height along strip length.
	archWeft := 0.5 + 0.5*math.Cos(math.Pi*2.0*xu)
	archWarp := 0.5 + 0.5*math.Cos(math.Pi*2.0*xv)
	if !weftOver {
		archWeft = 1.0 - archWeft
	} else {
		archWarp = 1.0 - archWarp
	}

	hWeft := 0.0
	if profWeft > 0 {
		hWeft = profWeft * (0.28 + 0.64*archWeft)
	}
	hWarp := 0.0
	if profWarp > 0 {
		hWarp = profWarp * (0.28 + 0.64*archWarp)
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
		stripID = txbrWrapInt(iv, m)
	} else {
		height = hWarp
		alongCoord = v
		acrossCoord = xu
		archVal = archWarp
		profVal = profWarp
		stripID = txbrWrapInt(iu, m) + m
	}

	inCane := txbrSmoothstep(0.02, 0.12, height)

	// Longitudinal vascular cane fibers running along each rattan strip.
	// Periodic because frequencies are integer multiples of m.
	var fiberGrain, nodeRing float64
	if isWeft {
		fiberGrain = txbrPeriodicFBM(u, v, m*2, m*16, 3, seed+83)
		nodeRing = math.Pow(0.5+0.5*math.Cos(2.0*math.Pi*(alongCoord*float64(opts.Strands)+txbrHash1D(uint64(stripID), seed+97))), 18.0)
	} else {
		fiberGrain = txbrPeriodicFBM(u, v, m*16, m*2, 3, seed+89)
		nodeRing = math.Pow(0.5+0.5*math.Cos(2.0*math.Pi*(alongCoord*float64(opts.Strands)+txbrHash1D(uint64(stripID), seed+103))), 18.0)
	}
	fineStriation := 0.5 + 0.5*math.Sin(2.0*math.Pi*acrossCoord*10.0)
	wearNoise := txbrPeriodicFBM(u, v, m*4, m*4, 3, seed+149)

	// Per-strip honey-tan tonal variation.
	stripTone := txbrHash1D(uint64(stripID), seed+191)

	// Subtle cane ridge + vascular fiber height detail + bamboo node bump.
	height = txbrClamp01(height + inCane*((fiberGrain-0.5)*0.035+(fineStriation-0.5)*0.018+nodeRing*0.045))

	// Warm honey-tan / golden rattan palette.
	colPocket := txbrRGB{0.16, 0.09, 0.04}
	colAmber := txbrRGB{0.62, 0.40, 0.17}
	colHoney := txbrRGB{0.81, 0.61, 0.34}
	colNode := txbrRGB{0.44, 0.27, 0.11}

	caneCol := txbrLerpRGB(colAmber, colHoney, 0.45*stripTone+0.35*fiberGrain+0.20*profVal)
	caneCol = txbrLerpRGB(caneCol, colNode, nodeRing*0.42)

	// Edge darkening along the rolled rims of each cane strip.
	edgeShade := txbrSmoothstep(0.0, 0.55, profVal)
	caneCol.r *= 0.80 + 0.20*edgeShade
	caneCol.g *= 0.78 + 0.22*edgeShade
	caneCol.b *= 0.74 + 0.26*edgeShade

	// Wear scuffs varnish on raised crowns, exposing paler dry inner pith.
	scuffMask := txbrClamp01(txbrSmoothstep(0.45, 0.82, wearNoise) * opts.Wear * archVal * inCane)
	pithCol := txbrRGB{0.83, 0.74, 0.56}
	caneCol = txbrLerpRGB(caneCol, pithCol, scuffMask*0.48)

	// Deep recessed shadow pockets between strips.
	crevice := txbrClamp01(inCane * (0.28 + 0.72*archVal))
	albedo := txbrLerpRGB(colPocket, caneCol, txbrSmoothstep(0.04, 0.82, crevice))

	// Glossy varnished cane ridges (low-mid roughness), matte dry scuffs and shadow pockets.
	roughness := txbrClamp01(0.84 - 0.46*inCane*profVal*(0.5+0.5*archVal) + (fiberGrain-0.5)*0.07 + scuffMask*0.34)

	return txbrSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		metallic:  0.0,
		creviceAO: txbrClamp01(0.12 + 0.88*crevice),
	}
}

// txbrEvalWire synthesizes an industrial stainless-steel braided hydraulic hose / armored cable sheath.
func txbrEvalWire(u, v float64, opts txbrOptions) txbrSample {
	m := 2 * opts.Strands
	mf := float64(m)
	seed := uint64(opts.Seed) ^ 0x57ee1b4a1d009911

	// Crisp +45 and -45 degree diamond wire-braid coordinates.
	p := (u + v) * mf
	q := (u - v) * mf

	ip, fp := txbrFloorFrac(p)
	iq, fq := txbrFloorFrac(q)

	xp := fp - 0.5
	xq := fq - 0.5

	pOver := ((ip + iq) & 1) == 0

	// Multi-filament flat wire ribbon width.
	halfW := 0.28 + 0.20*opts.Tightness

	archP := 0.5 + 0.5*math.Cos(math.Pi*2.0*xq)
	archQ := 0.5 + 0.5*math.Cos(math.Pi*2.0*xp)
	if !pOver {
		archP = 1.0 - archP
	} else {
		archQ = 1.0 - archQ
	}

	// Ribbon envelope + 4 parallel stainless-steel wire filaments per ribbon.
	const filaments = 4.0
	envP, filP := txbrWireRibbonProfile(xp, halfW, filaments)
	envQ, filQ := txbrWireRibbonProfile(xq, halfW, filaments)

	hP := 0.0
	if envP > 0 {
		hP = envP*(0.24+0.52*archP) + envP*0.22*filP
	}
	hQ := 0.0
	if envQ > 0 {
		hQ = envQ*(0.24+0.52*archQ) + envQ*0.22*filQ
	}

	var height, filVal, envVal, archVal float64
	var ribbonID int
	isP := hP >= hQ
	if isP {
		height = hP
		filVal = filP
		envVal = envP
		archVal = archP
		ribbonID = txbrWrapInt(ip, m)
	} else {
		height = hQ
		filVal = filQ
		envVal = envQ
		archVal = archQ
		ribbonID = txbrWrapInt(iq, m) + m
	}

	inWire := txbrSmoothstep(0.02, 0.10, envVal)

	// Brushed micro-anisotropic metal grain + subtle tarnish/oil wear noise.
	brushed := txbrPeriodicFBM(u, v, m*8, m*8, 3, seed+53)
	grimeNoise := txbrPeriodicFBM(u, v, m*3, m*3, 3, seed+127)
	ribbonTone := txbrHash1D(uint64(ribbonID), seed+223)

	// Crisp metallic filament micro-grooves.
	height = txbrClamp01(height + inWire*(brushed-0.5)*0.022)

	// Cool brushed stainless-steel / titanium-silver palette.
	colPocket := txbrRGB{0.15, 0.17, 0.20}
	colSteelDark := txbrRGB{0.56, 0.60, 0.65}
	colSteelBright := txbrRGB{0.80, 0.84, 0.88}

	// Anisotropic specular sheen band along the wire crown.
	sheen := math.Pow(txbrClamp01(filVal*(0.45+0.55*archVal)), 1.6)
	steel := txbrLerpRGB(colSteelDark, colSteelBright, 0.55*sheen+0.25*brushed+0.20*ribbonTone)

	// Wear adds subtle warm oil-tarnish / hydraulic grime concentrated in crevices and oxidized patches.
	grimeMask := txbrClamp01(txbrSmoothstep(0.38, 0.80, grimeNoise) * opts.Wear * (1.15 - 0.55*archVal))
	tarnishCol := txbrRGB{0.34, 0.28, 0.21}
	steel = txbrLerpRGB(steel, tarnishCol, grimeMask*0.52)

	crevice := txbrClamp01(inWire * (0.25 + 0.75*archVal) * (0.55 + 0.45*filVal))
	albedo := txbrLerpRGB(colPocket, steel, txbrSmoothstep(0.04, 0.80, crevice))

	// Low roughness on clean stainless crowns, rougher in micro-grooves, crevices, and grime.
	roughness := txbrClamp01(0.76 - 0.54*inWire*(0.45*archVal+0.55*filVal) + (brushed-0.5)*0.05 + grimeMask*0.32)

	// High metallic on exposed steel wire filaments, lower in deep pockets and oil grime.
	metallic := txbrClamp01(inWire*(0.96-0.14*(1.0-filVal)) - grimeMask*0.42 + (1.0-inWire)*0.22)

	return txbrSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		metallic:  metallic,
		creviceAO: txbrClamp01(0.14 + 0.86*crevice),
	}
}

func txbrRoundProfile(x, halfW float64) float64 {
	ax := math.Abs(x)
	if ax >= halfW {
		return 0
	}
	t := ax / halfW
	return math.Sqrt(1.0 - t*t)
}

func txbrCaneProfile(x, halfW float64) float64 {
	ax := math.Abs(x)
	if ax >= halfW {
		return 0
	}
	t := ax / halfW
	t2 := t * t
	return math.Pow(1.0-t2*t2, 0.45)
}

func txbrWireRibbonProfile(x, halfW, filaments float64) (env, fil float64) {
	ax := math.Abs(x)
	if ax >= halfW {
		return 0, 0
	}
	t := ax / halfW
	// Slightly domed ribbon envelope with crisp edges.
	env = math.Pow(1.0-t*t*t*t, 0.35)
	// Map [-halfW, halfW] -> [0, filaments] for cylindrical individual steel wires.
	uFil := ((x/halfW)*0.5 + 0.5) * filaments
	f := uFil - math.Floor(uFil)
	d := 2.0*f - 1.0 // [-1, 1] across one individual wire
	fil = math.Sqrt(math.Max(0, 1.0-d*d))
	return env, fil
}

func txbrComputeSeamMAE(albedos []txbrRGB, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var count int
	for y := 0; y < h; y++ {
		left := albedos[y*w]
		right := albedos[y*w+w-1]
		sum += math.Abs(left.r-right.r) + math.Abs(left.g-right.g) + math.Abs(left.b-right.b)
		count += 3
	}
	for x := 0; x < w; x++ {
		top := albedos[x]
		bot := albedos[(h-1)*w+x]
		sum += math.Abs(top.r-bot.r) + math.Abs(top.g-bot.g) + math.Abs(top.b-bot.b)
		count += 3
	}
	return sum / float64(count)
}

func txbrPeriodicFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := periodX, periodY
	for i := 0; i < octaves; i++ {
		sum += amp * txbrPeriodicValueNoise(u, v, px, py, seed+uint64(i)*0x9e3779b97f4a7c15)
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

func txbrPeriodicValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	gx := u * float64(periodX)
	gy := v * float64(periodY)

	ix, fx := txbrFloorFrac(gx)
	iy, fy := txbrFloorFrac(gy)

	x0 := txbrWrapInt(ix, periodX)
	x1 := txbrWrapInt(ix+1, periodX)
	y0 := txbrWrapInt(iy, periodY)
	y1 := txbrWrapInt(iy+1, periodY)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := txbrHash2D(x0, y0, seed)
	n10 := txbrHash2D(x1, y0, seed)
	n01 := txbrHash2D(x0, y1, seed)
	n11 := txbrHash2D(x1, y1, seed)

	nx0 := txbrLerp(n00, n10, sx)
	nx1 := txbrLerp(n01, n11, sx)
	return txbrLerp(nx0, nx1, sy)
}

func txbrSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func txbrHash1D(a, seed uint64) float64 {
	h := txbrSplitMix64(a ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func txbrHash2D(x, y int, seed uint64) float64 {
	h := txbrSplitMix64(uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func txbrWrapInt(i, period int) int {
	r := i % period
	if r < 0 {
		r += period
	}
	return r
}

func txbrFloorFrac(x float64) (int, float64) {
	fl := math.Floor(x)
	return int(fl), x - fl
}

func txbrClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func txbrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txbrLerpRGB(a, b txbrRGB, t float64) txbrRGB {
	return txbrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func txbrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := txbrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func txbrToByte(v float64) uint8 {
	v = txbrClamp01(v)
	return uint8(math.Round(v * 255.0))
}
