package texd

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

var TexdenimfabricCommand = &clikit.Command{
	Name:    "texdenimfabric",
	Summary: "Synthesize seamless procedural raw selvedge indigo twill denim, stonewashed faded denim, and heavy workwear duck-canvas PBR textures",
	Define:  tdnmfDefine,
}

const (
	tdnmfDefaultStyle  = "raw"
	tdnmfDefaultSize   = 512
	tdnmfMinSize       = 32
	tdnmfMaxSize       = 2048
	tdnmfDefaultRepeat = 4
	tdnmfMinRepeat     = 1
	tdnmfMaxRepeat     = 16
	tdnmfDefaultTint   = "natural"
	tdnmfDefaultWear   = 0.22
	tdnmfDefaultSeed   = int64(42)
)

var tdnmfStyleList = []string{"raw", "stonewash", "workwear"}
var tdnmfTintList = []string{"natural", "warm", "cool", "aged"}

type tdnmfResult struct {
	clikit.Result
	tdnmfReport
}

type tdnmfReport struct {
	Output           string  `json:"output"`
	OutAlbedo        string  `json:"outAlbedo"`
	OutNormal        string  `json:"outNormal"`
	OutRoughness     string  `json:"outRoughness"`
	OutAO            string  `json:"outAO"`
	OutHeight        string  `json:"outHeight"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	FadeCoverage     float64 `json:"fadeCoverage"`
	WeftExposure     float64 `json:"weftExposure"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tdnmfOptions struct {
	Style  string
	Size   int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tdnmfOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tdnmfRGB struct {
	r, g, b float64
}

type tdnmfMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
}

type tdnmfStyleSpec struct {
	name            string
	defaultWear     float64
	isDuckCanvas    bool
	warpDark        tdnmfRGB
	warpMid         tdnmfRGB
	warpHighlight   tdnmfRGB
	weftBase        tdnmfRGB
	weftShadow      tdnmfRGB
	fadeCore        tdnmfRGB
	dustColor       tdnmfRGB
	warpRoughMin    float64
	warpRoughMax    float64
	weftRough       float64
	fadeRoughBoost  float64
	fadeStrength    float64
	whiskerStrength float64
	pumiceStrength  float64
	slubStrength    float64
	lintStrength    float64
	normalStrength  float64
	creviceDarken   float64
	weaveWarpScale  float64
	weaveWeftScale  float64
}

func tdnmfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		size   int
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output PNG path, prefix, or directory for seamless PBR maps (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&style, "style", tdnmfDefaultStyle, "denim fabric `style` ("+strings.Join(tdnmfStyleList, ", ")+")")
	fs.IntVar(&size, "size", tdnmfDefaultSize, fmt.Sprintf("square texture `size` in pixels (%d..%d)", tdnmfMinSize, tdnmfMaxSize))
	fs.IntVar(&repeat, "repeat", tdnmfDefaultRepeat, fmt.Sprintf("periodic weave `repeat` count per tile (%d..%d)", tdnmfMinRepeat, tdnmfMaxRepeat))
	fs.StringVar(&tint, "tint", tdnmfDefaultTint, "fabric dye `tint` ("+strings.Join(tdnmfTintList, ", ")+")")
	fs.Float64Var(&wear, "wear", tdnmfDefaultWear, "fading, whiskering, abrasion, and lint `wear` intensity (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tdnmfDefaultSeed, "deterministic integer `seed` for yarn slubs, fading, and surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex denimfabric takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex denimfabric requires -o <path>")
		}

		spec, err := tdnmfLookupStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		tintKey, err := tdnmfValidateTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}
		if err := tdnmfCheckIntRange("size", size, tdnmfMinSize, tdnmfMaxSize); err != nil {
			return err
		}
		if err := tdnmfCheckIntRange("repeat", repeat, tdnmfMinRepeat, tdnmfMaxRepeat); err != nil {
			return err
		}
		if err := tdnmfCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		effectiveWear := wear
		if !wearExplicit {
			effectiveWear = spec.defaultWear
		}

		opts := tdnmfOptions{
			Style:  spec.name,
			Size:   size,
			Repeat: repeat,
			Tint:   tintKey,
			Wear:   effectiveWear,
			Seed:   seed,
		}

		paths := tdnmfResolveOutputPaths(out)
		maps, report := tdnmfGenerate(opts, spec)
		report.Output = paths.Albedo
		report.OutAlbedo = paths.Albedo
		report.OutNormal = paths.Normal
		report.OutRoughness = paths.Roughness
		report.OutAO = paths.AO
		report.OutHeight = paths.Height

		if err := tdnmfWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tdnmfWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tdnmfWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tdnmfWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tdnmfWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		doc := tdnmfResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texdenimfabric"},
			tdnmfReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, fade=%.3f, weft=%.3f, seam=%.4f)\n",
				report.Output, report.Size, report.Size, report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.FadeCoverage, report.WeftExposure, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tdnmfCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tdnmfCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tdnmfLookupStyle(name string) (tdnmfStyleSpec, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	switch key {
	case "raw":
		return tdnmfStyleSpec{
			name:            "raw",
			defaultWear:     0.22,
			isDuckCanvas:    false,
			warpDark:        tdnmfRGB{0.07, 0.11, 0.21}, // deep raw selvedge indigo
			warpMid:         tdnmfRGB{0.12, 0.18, 0.32}, // rich unwashed indigo warp
			warpHighlight:   tdnmfRGB{0.21, 0.29, 0.46}, // subtle indigo ridge sheen
			weftBase:        tdnmfRGB{0.83, 0.80, 0.74}, // unbleached ecru cotton weft
			weftShadow:      tdnmfRGB{0.58, 0.56, 0.52}, // shaded recessed weft
			fadeCore:        tdnmfRGB{0.58, 0.67, 0.78}, // light abraded cotton core
			dustColor:       tdnmfRGB{0.34, 0.36, 0.40}, // subtle lint/starch dust
			warpRoughMin:    0.66,
			warpRoughMax:    0.80,
			weftRough:       0.84,
			fadeRoughBoost:  0.10,
			fadeStrength:    0.22,
			whiskerStrength: 0.14,
			pumiceStrength:  0.12,
			slubStrength:    0.72,
			lintStrength:    0.24,
			normalStrength:  3.2,
			creviceDarken:   0.52,
			weaveWarpScale:  1.0,
			weaveWeftScale:  1.0,
		}, nil
	case "stonewash":
		return tdnmfStyleSpec{
			name:            "stonewash",
			defaultWear:     0.58,
			isDuckCanvas:    false,
			warpDark:        tdnmfRGB{0.17, 0.27, 0.44}, // washed indigo valley
			warpMid:         tdnmfRGB{0.29, 0.42, 0.60}, // classic faded blue jeans
			warpHighlight:   tdnmfRGB{0.50, 0.62, 0.76}, // worn twill ridge highlight
			weftBase:        tdnmfRGB{0.87, 0.87, 0.85}, // washed pale cotton weft
			weftShadow:      tdnmfRGB{0.64, 0.67, 0.70}, // softened weft crevice
			fadeCore:        tdnmfRGB{0.78, 0.83, 0.89}, // exposed white cotton core
			dustColor:       tdnmfRGB{0.68, 0.73, 0.78}, // tumbled stonewash haze
			warpRoughMin:    0.74,
			warpRoughMax:    0.88,
			weftRough:       0.90,
			fadeRoughBoost:  0.09,
			fadeStrength:    0.96,
			whiskerStrength: 0.92,
			pumiceStrength:  0.88,
			slubStrength:    0.84,
			lintStrength:    0.58,
			normalStrength:  2.8,
			creviceDarken:   0.46,
			weaveWarpScale:  1.0,
			weaveWeftScale:  1.0,
		}, nil
	case "workwear":
		return tdnmfStyleSpec{
			name:            "workwear",
			defaultWear:     0.42,
			isDuckCanvas:    true,
			warpDark:        tdnmfRGB{0.10, 0.11, 0.12}, // charcoal black heavy warp
			warpMid:         tdnmfRGB{0.16, 0.17, 0.19}, // graphite duck canvas warp
			warpHighlight:   tdnmfRGB{0.25, 0.26, 0.28}, // worn slate yarn crown
			weftBase:        tdnmfRGB{0.23, 0.24, 0.25}, // heavy charcoal-slate weft
			weftShadow:      tdnmfRGB{0.13, 0.14, 0.15}, // recessed canvas weft
			fadeCore:        tdnmfRGB{0.44, 0.44, 0.43}, // dry abraded workwear crease
			dustColor:       tdnmfRGB{0.39, 0.37, 0.34}, // workshop chalk and grit dust
			warpRoughMin:    0.80,
			warpRoughMax:    0.93,
			weftRough:       0.94,
			fadeRoughBoost:  0.06,
			fadeStrength:    0.54,
			whiskerStrength: 0.38,
			pumiceStrength:  0.46,
			slubStrength:    0.90,
			lintStrength:    0.42,
			normalStrength:  3.6,
			creviceDarken:   0.58,
			weaveWarpScale:  1.0,
			weaveWeftScale:  1.0,
		}, nil
	default:
		return tdnmfStyleSpec{}, fmt.Errorf("unknown style %q (want one of: %s)", name, strings.Join(tdnmfStyleList, ", "))
	}
}

func tdnmfValidateTint(name string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, valid := range tdnmfTintList {
		if key == valid {
			return key, nil
		}
	}
	return "", fmt.Errorf("unknown tint %q (want one of: %s)", name, strings.Join(tdnmfTintList, ", "))
}

func tdnmfApplyTint(c tdnmfRGB, tint string) tdnmfRGB {
	switch tint {
	case "warm":
		return tdnmfRGB{
			r: tdnmfClamp01(c.r*1.08 + 0.012),
			g: tdnmfClamp01(c.g*1.02 + 0.005),
			b: tdnmfClamp01(c.b * 0.90),
		}
	case "cool":
		return tdnmfRGB{
			r: tdnmfClamp01(c.r * 0.92),
			g: tdnmfClamp01(c.g * 0.98),
			b: tdnmfClamp01(c.b*1.09 + 0.010),
		}
	case "aged":
		return tdnmfRGB{
			r: tdnmfClamp01(c.r*0.97 + 0.032),
			g: tdnmfClamp01(c.g*0.95 + 0.024),
			b: tdnmfClamp01(c.b*0.84 + 0.008),
		}
	default: // natural
		return c
	}
}

func tdnmfResolveOutputPaths(out string) tdnmfOutputPaths {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return tdnmfOutputPaths{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}
	}
	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, "\\") {
		return tdnmfOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	if st, err := os.Stat(out); err == nil && st.IsDir() {
		return tdnmfOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	return tdnmfOutputPaths{
		Albedo:    out + "_albedo.png",
		Normal:    out + "_normal.png",
		Roughness: out + "_roughness.png",
		AO:        out + "_ao.png",
		Height:    out + "_height.png",
	}
}

func tdnmfGenerate(opts tdnmfOptions, spec tdnmfStyleSpec) (tdnmfMaps, tdnmfReport) {
	n := opts.Size
	total := n * n
	rep := opts.Repeat
	invN := 1.0 / float64(n)

	seedBase := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0xbf58476d1ce4e5b9
	sWarp := seedBase ^ 0x1337c0de55aa1122
	sSlub := seedBase ^ 0x243f6a8885a308d3
	sFade := seedBase ^ 0x3c6ef372fe94f82b
	sWhisker := seedBase ^ 0x517cc1b727220a95
	sPumice := seedBase ^ 0x6a09e667f3bcc908
	sLint := seedBase ^ 0x94d049bb133111eb
	sFiber := seedBase ^ 0xa0761d6478bd642f

	albR := make([]float64, total)
	albG := make([]float64, total)
	albB := make([]float64, total)
	hBuf := make([]float64, total)
	rBuf := make([]float64, total)
	aoBuf := make([]float64, total)

	// Thread grid: 8 yarns per repeat (divisible by both 4 for 3x1 twill and 2 for duck canvas).
	warpCount := 8 * rep
	weftCount := 8 * rep
	warpCountF := float64(warpCount)
	weftCountF := float64(weftCount)

	// Precompute per-yarn periodic slub thickness and dye absorption variation.
	warpWidth := make([]float64, warpCount)
	warpDye := make([]float64, warpCount)
	for i := 0; i < warpCount; i++ {
		h0 := tdnmfHash2(i, 17, sSlub)
		h1 := tdnmfHash2(i, 41, sSlub^0x1111)
		warpWidth[i] = 1.0 + (h0-0.5)*0.22*spec.slubStrength
		warpDye[i] = (h1 - 0.5) * 0.24
	}
	weftWidth := make([]float64, weftCount)
	weftDye := make([]float64, weftCount)
	for j := 0; j < weftCount; j++ {
		h0 := tdnmfHash2(29, j, sSlub^0x2222)
		h1 := tdnmfHash2(53, j, sSlub^0x3333)
		weftWidth[j] = 1.0 + (h0-0.5)*0.22*spec.slubStrength
		weftDye[j] = (h1 - 0.5) * 0.20
	}

	var fadeSum, weftSum float64

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		row := y * n
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := row + x

			// 1. Subtle woven cloth tension warp (strictly periodic in [0,1)^2).
			warpU := (tdnmfPeriodicFBM(u, v, 2*rep, 2*rep, 2, sWarp) - 0.5) * 0.0085
			warpV := (tdnmfPeriodicFBM(u, v, 2*rep, 2*rep, 2, sWarp^0x7777) - 0.5) * 0.0085
			wu := tdnmfWrap01(u + warpU)
			wv := tdnmfWrap01(v + warpV)

			// 2. Yarn grid coordinates.
			gx := wu * warpCountF
			gy := wv * weftCountF
			ix := int(math.Floor(gx))
			iy := int(math.Floor(gy))
			fx := gx - float64(ix) // [0, 1) across warp yarn
			fy := gy - float64(iy) // [0, 1) across weft yarn

			px := tdnmfMod(ix, warpCount)
			py := tdnmfMod(iy, weftCount)

			// Along-yarn cotton slub modulation (periodic along the tile).
			warpSlub := tdnmfPeriodicFBM(wu, wv, warpCount, 2*rep, 2, sSlub^0x4444)
			weftSlub := tdnmfPeriodicFBM(wu, wv, 2*rep, weftCount, 2, sSlub^0x5555)

			// Cylindrical yarn cross-sections.
			dxWarp := (fx - 0.5) * 2.0 / warpWidth[px]
			dyWeft := (fy - 0.5) * 2.0 / weftWidth[py]

			var warpProfile, weftProfile float64
			if spec.isDuckCanvas {
				// Heavy duck canvas uses paired 2-ply warp yarns and thick single-ply weft yarns.
				subFx := tdnmfWrap01(fx * 2.0)
				dSub := (subFx - 0.5) * 2.0 / (0.94 + 0.14*warpSlub)
				twinPly := math.Sqrt(tdnmfClamp01(1.0 - dSub*dSub*0.86))
				outerEnv := math.Sqrt(tdnmfClamp01(1.0 - dxWarp*dxWarp*0.82))
				warpProfile = outerEnv * (0.72 + 0.28*twinPly)
				weftProfile = math.Sqrt(tdnmfClamp01(1.0 - dyWeft*dyWeft*0.86))
			} else {
				// Ring-spun denim warp and weft yarns with slight elliptical flattening.
				warpProfile = math.Sqrt(tdnmfClamp01(1.0 - dxWarp*dxWarp*0.88))
				weftProfile = math.Sqrt(tdnmfClamp01(1.0 - dyWeft*dyWeft*0.90))
			}

			// Spun yarn twist micro-ridges (integer-periodic along u and v).
			warpTwist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(wv*float64(warpCount*2)+fx*1.4))
			weftTwist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(wu*float64(weftCount*2)-fy*1.4))
			microFiber := tdnmfPeriodicFBM(wu, wv, warpCount*2, weftCount*2, 2, sFiber)

			// 3. Weave interlacing height & dominance: 3x1 right-hand diagonal twill vs 1x1 duck canvas.
			var warpH, weftH float64
			if spec.isDuckCanvas {
				// 1x1 heavy duck canvas weave: warp over weft when (ix+iy)%2 == 0.
				// Smooth cosine undulation along each yarn gives continuous height across cell borders.
				sign := 1.0
				if tdnmfMod(ix+iy, 2) == 1 {
					sign = -1.0
				}
				warpArch := 0.5 + 0.5*sign*math.Sin(math.Pi*fy)
				weftArch := 0.5 - 0.5*sign*math.Sin(math.Pi*fx)
				warpH = warpProfile * (0.28 + 0.62*warpArch + 0.08*warpTwist + 0.05*(warpSlub-0.5))
				weftH = weftProfile * (0.28 + 0.62*weftArch + 0.08*weftTwist + 0.05*(weftSlub-0.5))
			} else {
				// 3x1 right-hand diagonal twill: warp floats over 3 weft picks and dives under 1.
				// Continuous phase along V for warp and along U for weft ensures C1 continuity across seams.
				twillWarpPhase := tdnmfWrap01((float64(ix) - gy) * 0.25)
				// Warp is high on [0, 0.75) (peaking near 0.375) and dips under weft on [0.75, 1.0).
				warpFloat := tdnmfTwillFloat3x1(twillWarpPhase)

				twillWeftPhase := tdnmfWrap01((gx - float64(iy)) * 0.25)
				// Weft rises only where warp dips (phase near [0.75, 1.0)).
				weftFloat := 1.0 - tdnmfTwillFloat3x1(twillWeftPhase)

				// Diagonal twill ridge boost for crisp denim wale lines.
				diagCoord := tdnmfWrap01((gx - gy) * 0.25)
				twillRidge := 0.5 + 0.5*math.Cos(2.0*math.Pi*(diagCoord-0.375))

				warpH = warpProfile * (0.22 + 0.64*warpFloat + 0.09*twillRidge + 0.07*warpTwist + 0.06*(warpSlub-0.5))
				weftH = weftProfile * (0.18 + 0.66*weftFloat + 0.06*weftTwist + 0.05*(weftSlub-0.5))
			}

			// Determine warp vs weft surface visibility with soft anti-aliased transition at crossovers.
			isWeft := tdnmfSmoothstep(-0.045, 0.045, weftH-warpH)
			baseHeight := math.Max(warpH, weftH)
			// Micro-crevice dip where neither yarn crown is thick.
			gapDip := 1.0 - tdnmfClamp01(math.Max(warpProfile, weftProfile))
			height := baseHeight - gapDip*0.18 + (microFiber-0.5)*0.025

			// 4. Base yarn colors (indigo warp + ecru weft for denim; charcoal warp + slate weft for duck canvas).
			warpTone := tdnmfClamp01(0.45 + 0.38*warpProfile + 0.14*warpTwist + warpDye[px] + (warpSlub-0.5)*0.18)
			warpCol := tdnmfMixRGB(spec.warpDark, spec.warpMid, tdnmfSmoothstep(0.18, 0.72, warpTone))
			warpCol = tdnmfMixRGB(warpCol, spec.warpHighlight, tdnmfSmoothstep(0.68, 0.98, warpTone)*0.55)

			weftTone := tdnmfClamp01(0.40 + 0.45*weftProfile + 0.10*weftTwist + weftDye[py] + (weftSlub-0.5)*0.12)
			weftCol := tdnmfMixRGB(spec.weftShadow, spec.weftBase, tdnmfSmoothstep(0.15, 0.85, weftTone))

			col := tdnmfMixRGB(warpCol, weftCol, isWeft)
			rough := tdnmfLerp(
				tdnmfLerp(spec.warpRoughMax, spec.warpRoughMin, warpProfile*0.65+warpTwist*0.35),
				spec.weftRough,
				isWeft,
			)
			// Yarn crossover AO: deepest in interstices and right where a yarn dives under.
			crossoverAO := 0.76 + 0.24*tdnmfClamp01(baseHeight*1.08) - gapDip*0.24

			// 5. Stonewash fading, high-low ridge abrasion, and horizontal whiskering creases.
			wearAmt := opts.Wear
			fadeMask := 0.0
			if wearAmt > 0.005 {
				// Macro wash blotches (tumbled pumice clouds).
				washMacro := tdnmfPeriodicFBM(u, v, 2*rep, 2*rep, 4, sFade)
				pumiceMottle := tdnmfPeriodicFBM(wu, wv, 5*rep, 5*rep, 3, sPumice)

				// Horizontal whiskering / wear creases (elongated along U, gently undulating in V).
				whiskerWarpV := tdnmfWrap01(v + (tdnmfPeriodicFBM(u, v, 2*rep, 2*rep, 3, sWhisker)-0.5)*0.11)
				whiskerBand := tdnmfPeriodicFBM(u, whiskerWarpV, 1*rep, 5*rep, 3, sWhisker^0x3333)
				// Sharp crease highlight along the crest of whisker bands.
				whiskerCrease := tdnmfSmoothstep(0.56, 0.84, whiskerBand) * (0.45 + 0.55*tdnmfPeriodicFBM(u, v, 3*rep, 8*rep, 2, sWhisker^0x6666))

				// High-low indigo abrasion: raised warp crowns lose indigo first, exposing pale cotton core.
				ridgeExposure := tdnmfSmoothstep(0.48, 0.88, baseHeight) * (1.0 - isWeft*0.75)

				fadeField := washMacro*0.50 + pumiceMottle*0.36*spec.pumiceStrength + whiskerCrease*0.62*spec.whiskerStrength
				fadeThreshold := 0.74 - 0.58*tdnmfClamp01(wearAmt*spec.fadeStrength)
				macroFade := tdnmfSmoothstep(fadeThreshold-0.14, fadeThreshold+0.20, fadeField)

				// Combine macro fade with ridge-top abrasion speckles.
				ridgeFade := ridgeExposure * tdnmfClamp01(wearAmt*spec.fadeStrength) * (0.28 + 0.72*pumiceMottle)
				fadeMask = tdnmfClamp01(macroFade*0.78 + ridgeFade*0.58 + whiskerCrease*wearAmt*spec.whiskerStrength*0.45)

				if fadeMask > 0.001 {
					// Fading shifts warp toward lighter washed blue / exposed cotton core.
					fadedCol := tdnmfMixRGB(spec.warpHighlight, spec.fadeCore, tdnmfSmoothstep(0.25, 0.90, fadeMask))
					// Subtle dusty/chalky mottling on workwear canvas and tumbled stonewash.
					dustMix := tdnmfSmoothstep(0.55, 0.92, pumiceMottle) * wearAmt * 0.35
					fadedCol = tdnmfMixRGB(fadedCol, spec.dustColor, dustMix)

					col = tdnmfMixRGB(col, fadedCol, fadeMask*(0.88-0.55*isWeft))
					rough += fadeMask * spec.fadeRoughBoost
					// Abraded areas flatten slightly on the top of yarn crowns.
					height -= fadeMask * ridgeExposure * 0.045
				}
			}

			// 6. Micro cotton lint / fuzz fibers (increases slightly with wear).
			lintAmt := spec.lintStrength * (0.35 + 0.65*wearAmt)
			if lintAmt > 0.01 {
				lintNoise := tdnmfPeriodicFBM(u, v, 14*rep, 14*rep, 2, sLint)
				lintMask := tdnmfSmoothstep(0.76-0.12*lintAmt, 0.94, lintNoise) * lintAmt
				if lintMask > 0.001 {
					col = tdnmfMixRGB(col, spec.fadeCore, lintMask*0.30)
					rough = tdnmfLerp(rough, 0.96, lintMask*0.45)
					height += lintMask * 0.018
				}
			}

			// Subtle macro fabric drape/dye shading so large surfaces do not look flat.
			macroShade := tdnmfPeriodicFBM(u, v, 1*rep, 1*rep, 3, sFade^0x9999)
			col = tdnmfScaleRGB(col, 0.93+0.13*macroShade)

			// Apply tint transform.
			col = tdnmfApplyTint(col, opts.Tint)

			albR[idx] = tdnmfClamp01(col.r)
			albG[idx] = tdnmfClamp01(col.g)
			albB[idx] = tdnmfClamp01(col.b)
			hBuf[idx] = height
			rBuf[idx] = tdnmfClamp(rough, 0.45, 0.99)
			aoBuf[idx] = tdnmfClamp(crossoverAO, 0.25, 1.0)

			if fadeMask > 0.35 {
				fadeSum++
			}
			if isWeft > 0.5 {
				weftSum++
			}
		}
	}

	// Normalize height buffer into [0, 1].
	minH, maxH := hBuf[0], hBuf[0]
	for _, hv := range hBuf {
		if hv < minH {
			minH = hv
		}
		if hv > maxH {
			maxH = hv
		}
	}
	hSpan := maxH - minH
	if hSpan < 1e-6 {
		hSpan = 1
	}
	for i := range hBuf {
		hBuf[i] = tdnmfClamp01((hBuf[i] - minH) / hSpan)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewGray(image.Rect(0, 0, n, n))
	aoImg := image.NewGray(image.Rect(0, 0, n, n))
	heightImg := image.NewGray(image.Rect(0, 0, n, n))

	// Resolution-normalized Sobel normal strength.
	normScale := spec.normalStrength * (float64(n) / 256.0)
	if normScale < 1.2 {
		normScale = 1.2
	}

	var sumLuma, sumRough float64
	for y := 0; y < n; y++ {
		ym1 := (y - 1 + n) % n
		yp1 := (y + 1) % n
		ym2 := (y - 2 + n) % n
		yp2 := (y + 2) % n
		row := y * n
		for x := 0; x < n; x++ {
			xm1 := (x - 1 + n) % n
			xp1 := (x + 1) % n
			xm2 := (x - 2 + n) % n
			xp2 := (x + 2) % n
			idx := row + x

			// Periodic 3x3 Sobel gradient for strictly seamless tangent-space normals.
			tl := hBuf[ym1*n+xm1]
			tc := hBuf[ym1*n+x]
			tr := hBuf[ym1*n+xp1]
			ml := hBuf[row+xm1]
			mr := hBuf[row+xp1]
			bl := hBuf[yp1*n+xm1]
			bc := hBuf[yp1*n+x]
			br := hBuf[yp1*n+xp1]

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * normScale * 0.25
			ny := -dy * normScale * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			// Local height-cavity AO combined with analytical yarn-crossover AO.
			avgNbr := (hBuf[ym1*n+x] + hBuf[yp1*n+x] + hBuf[row+xm1] + hBuf[row+xp1] +
				hBuf[ym2*n+x] + hBuf[yp2*n+x] + hBuf[row+xm2] + hBuf[row+xp2]) * 0.125
			cavity := tdnmfClamp01(1.0 - math.Max(0, avgNbr-hBuf[idx])*3.0)
			finalAO := tdnmfClamp01(aoBuf[idx] * (0.72 + 0.28*cavity))

			// Subtle crevice darkening on albedo for woven yarn depth.
			aoAlbedo := 1.0 - (1.0-finalAO)*spec.creviceDarken*0.34
			r := tdnmfClamp01(albR[idx] * aoAlbedo)
			g := tdnmfClamp01(albG[idx] * aoAlbedo)
			b := tdnmfClamp01(albB[idx] * aoAlbedo)

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tdnmfFloatToByte(r),
				G: tdnmfFloatToByte(g),
				B: tdnmfFloatToByte(b),
				A: 255,
			})
			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tdnmfFloatToByte(nx*0.5 + 0.5),
				G: tdnmfFloatToByte(ny*0.5 + 0.5),
				B: tdnmfFloatToByte(nz*0.5 + 0.5),
				A: 255,
			})
			rVal := tdnmfClamp01(rBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tdnmfFloatToByte(rVal)})
			aoImg.SetGray(x, y, color.Gray{Y: tdnmfFloatToByte(finalAO)})
			heightImg.SetGray(x, y, color.Gray{Y: tdnmfFloatToByte(hBuf[idx])})

			sumLuma += 0.2126*r + 0.7152*g + 0.0722*b
			sumRough += rVal
		}
	}

	invTotal := 1.0 / float64(total)
	report := tdnmfReport{
		Size:             opts.Size,
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		FadeCoverage:     fadeSum * invTotal,
		WeftExposure:     weftSum * invTotal,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: tdnmfMeasureSeamDiff(albedoImg),
	}

	return tdnmfMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
	}, report
}

// tdnmfTwillFloat3x1 returns a smooth periodic float elevation in [0, 1] for a 3-over-1 twill cycle.
// Phase in [0, 0.75) corresponds to the warp floating over 3 weft picks; [0.75, 1.0) is the 1-pick tuck under.
func tdnmfTwillFloat3x1(phase float64) float64 {
	if phase < 0.75 {
		// Smooth arch across the 3-pick float peaking near 0.375.
		t := phase / 0.75
		return 0.42 + 0.58*math.Sin(math.Pi*t)
	}
	// Smooth trough across the 1-pick tuck under the weft.
	t := (phase - 0.75) / 0.25
	return 0.42 * (1.0 - math.Sin(math.Pi*t))
}

// tdnmfPeriodicFBM evaluates an integer-periodic anisotropic value FBM in [0, 1].
func tdnmfPeriodicFBM(u, v float64, freqU, freqV, octaves int, seed uint64) float64 {
	if freqU < 1 {
		freqU = 1
	}
	if freqV < 1 {
		freqV = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fu := freqU
	fv := freqV
	for o := 0; o < octaves; o++ {
		sum += amp * tdnmfPeriodicValueNoise(u, v, fu, fv, seed+uint64(o)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		fu *= 2
		fv *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tdnmfPeriodicValueNoise(u, v float64, periodU, periodV int, seed uint64) float64 {
	x := u * float64(periodU)
	y := v * float64(periodV)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	px0 := tdnmfMod(x0, periodU)
	px1 := tdnmfMod(x0+1, periodU)
	py0 := tdnmfMod(y0, periodV)
	py1 := tdnmfMod(y0+1, periodV)

	n00 := tdnmfHash2(px0, py0, seed)
	n10 := tdnmfHash2(px1, py0, seed)
	n01 := tdnmfHash2(px0, py1, seed)
	n11 := tdnmfHash2(px1, py1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tdnmfHash2(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tdnmfMeasureSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	var cnt float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		cnt += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		cnt += 3
	}
	return sum / (cnt * 255.0)
}

func tdnmfWritePNG(path string, img image.Image) error {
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
		return fmt.Errorf("encode PNG %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tdnmfMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tdnmfWrap01(x float64) float64 {
	x -= math.Floor(x)
	if x < 0 {
		x += 1
	}
	return x
}

func tdnmfClamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func tdnmfClamp01(x float64) float64 {
	return tdnmfClamp(x, 0, 1)
}

func tdnmfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tdnmfSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tdnmfClamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}

func tdnmfMixRGB(a, b tdnmfRGB, t float64) tdnmfRGB {
	t = tdnmfClamp01(t)
	return tdnmfRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tdnmfScaleRGB(c tdnmfRGB, s float64) tdnmfRGB {
	return tdnmfRGB{
		r: tdnmfClamp01(c.r * s),
		g: tdnmfClamp01(c.g * s),
		b: tdnmfClamp01(c.b * s),
	}
}

func tdnmfFloatToByte(v float64) uint8 {
	v = tdnmfClamp01(v)
	return uint8(math.Round(v * 255.0))
}
