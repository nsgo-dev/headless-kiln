package texw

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
	twvbrDefaultSize   = 512
	twvbrMinSize       = 16
	twvbrMaxSize       = 4096
	twvbrDefaultRepeat = 4
	twvbrMinRepeat     = 1
	twvbrMaxRepeat     = 32
	twvbrDefaultStyle  = "jute"
	twvbrDefaultTint   = "natural"
	twvbrDefaultWear   = 0.30
	twvbrDefaultSeed   = int64(42)
)

var twvbrStyles = []string{"jute", "sandbag", "hemp"}
var twvbrTints = []string{"natural", "oatmeal", "olive", "khaki", "charcoal"}

var TexwovenburlapCommand = &clikit.Command{
	Name:    "texwovenburlap",
	Summary: "Synthesize seamless procedural coarse jute burlap sack, military sandbag canvas, and medieval undyed hemp cloth PBR textures",
	Define:  twvbrDefine,
}

type twvbrRGB struct {
	r, g, b float64
}

type twvbrPalette struct {
	warpBase  twvbrRGB
	weftBase  twvbrRGB
	highlight twvbrRGB
	shadow    twvbrRGB
	slub      twvbrRGB
	dirt      twvbrRGB
	bleach    twvbrRGB
}

type twvbrOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type twvbrOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type twvbrResult struct {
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

type twvbrMaps struct {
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

type twvbrSample struct {
	albedo    twvbrRGB
	height    float64
	roughness float64
	cavity    float64
}

type twvbrWeaveSpec struct {
	threads       int
	baseHalfW     float64
	crownPow      float64
	twistFreq     int
	twistAmp      float64
	slubAmp       float64
	wanderAmp     float64
	fuzzStrength  float64
	foldStrength  float64
	voidHeight    float64
	voidCavity    float64
	baseRoughness float64
	crownSheen    float64
	grimeWeight   float64
}

func twvbrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", twvbrDefaultStyle, "woven cloth `style` ("+strings.Join(twvbrStyles, ", ")+")")
	size := clikit.SizeVar(fs, twvbrDefaultSize, twvbrMinSize, twvbrMaxSize)
	fs.IntVar(&repeat, "repeat", twvbrDefaultRepeat, fmt.Sprintf("weave pattern `repeats` per edge (%d..%d)", twvbrMinRepeat, twvbrMaxRepeat))
	fs.StringVar(&tint, "tint", twvbrDefaultTint, "cloth dye or fiber `tint` ("+strings.Join(twvbrTints, ", ")+")")
	fs.Float64Var(&wear, "wear", twvbrDefaultWear, "fraying, dirt, and sun-bleached fiber `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", twvbrDefaultSeed, "deterministic integer `seed` for weave and fiber variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex wovenburlap takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex wovenburlap requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !twvbrIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(twvbrStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !twvbrIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(twvbrTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < twvbrMinRepeat || repeat > twvbrMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", twvbrMinRepeat, twvbrMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := twvbrOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := twvbrSynthesize(opts)
		paths := twvbrResolvePaths(outPrefix)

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
			if err := twvbrWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := twvbrResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texwovenburlap"},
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

func twvbrIsValidStyle(s string) bool {
	for _, v := range twvbrStyles {
		if s == v {
			return true
		}
	}
	return false
}

func twvbrIsValidTint(t string) bool {
	for _, v := range twvbrTints {
		if t == v {
			return true
		}
	}
	return false
}

func twvbrLookupPalette(tint string) twvbrPalette {
	switch tint {
	case "oatmeal":
		return twvbrPalette{
			warpBase:  twvbrRGB{0.66, 0.60, 0.50},
			weftBase:  twvbrRGB{0.61, 0.55, 0.45},
			highlight: twvbrRGB{0.80, 0.75, 0.65},
			shadow:    twvbrRGB{0.23, 0.19, 0.14},
			slub:      twvbrRGB{0.75, 0.69, 0.58},
			dirt:      twvbrRGB{0.34, 0.28, 0.20},
			bleach:    twvbrRGB{0.84, 0.80, 0.72},
		}
	case "olive":
		return twvbrPalette{
			warpBase:  twvbrRGB{0.34, 0.36, 0.24},
			weftBase:  twvbrRGB{0.30, 0.32, 0.21},
			highlight: twvbrRGB{0.48, 0.50, 0.35},
			shadow:    twvbrRGB{0.11, 0.12, 0.08},
			slub:      twvbrRGB{0.42, 0.43, 0.30},
			dirt:      twvbrRGB{0.24, 0.20, 0.14},
			bleach:    twvbrRGB{0.56, 0.56, 0.44},
		}
	case "khaki":
		return twvbrPalette{
			warpBase:  twvbrRGB{0.58, 0.50, 0.36},
			weftBase:  twvbrRGB{0.53, 0.45, 0.32},
			highlight: twvbrRGB{0.73, 0.65, 0.50},
			shadow:    twvbrRGB{0.20, 0.16, 0.10},
			slub:      twvbrRGB{0.67, 0.59, 0.44},
			dirt:      twvbrRGB{0.33, 0.26, 0.17},
			bleach:    twvbrRGB{0.78, 0.72, 0.59},
		}
	case "charcoal":
		return twvbrPalette{
			warpBase:  twvbrRGB{0.22, 0.21, 0.20},
			weftBase:  twvbrRGB{0.19, 0.18, 0.17},
			highlight: twvbrRGB{0.34, 0.33, 0.31},
			shadow:    twvbrRGB{0.06, 0.06, 0.06},
			slub:      twvbrRGB{0.29, 0.28, 0.26},
			dirt:      twvbrRGB{0.18, 0.15, 0.12},
			bleach:    twvbrRGB{0.42, 0.41, 0.39},
		}
	default: // natural raw jute burlap
		return twvbrPalette{
			warpBase:  twvbrRGB{0.52, 0.40, 0.25},
			weftBase:  twvbrRGB{0.47, 0.36, 0.22},
			highlight: twvbrRGB{0.68, 0.55, 0.37},
			shadow:    twvbrRGB{0.15, 0.11, 0.06},
			slub:      twvbrRGB{0.63, 0.50, 0.33},
			dirt:      twvbrRGB{0.25, 0.19, 0.12},
			bleach:    twvbrRGB{0.74, 0.64, 0.48},
		}
	}
}

func twvbrLookupSpec(opts twvbrOptions) twvbrWeaveSpec {
	switch opts.Style {
	case "sandbag":
		// Tightly woven heavy-duty military sandbag canvas with pressed crowns and bag folds.
		return twvbrWeaveSpec{
			threads:       opts.Repeat * 6,
			baseHalfW:     0.44,
			crownPow:      0.38,
			twistFreq:     3,
			twistAmp:      0.07,
			slubAmp:       0.04,
			wanderAmp:     0.004,
			fuzzStrength:  0.14,
			foldStrength:  0.16,
			voidHeight:    0.16,
			voidCavity:    0.62,
			baseRoughness: 0.78,
			crownSheen:    0.10,
			grimeWeight:   0.85,
		}
	case "hemp":
		// Rough medieval undyed hand-loomed hemp tunic linen with irregular slubs and loom wander.
		return twvbrWeaveSpec{
			threads:       opts.Repeat * 6,
			baseHalfW:     0.39,
			crownPow:      0.46,
			twistFreq:     4,
			twistAmp:      0.10,
			slubAmp:       0.11,
			wanderAmp:     0.011,
			fuzzStrength:  0.26,
			foldStrength:  0.12,
			voidHeight:    0.10,
			voidCavity:    0.78,
			baseRoughness: 0.82,
			crownSheen:    0.09,
			grimeWeight:   0.72,
		}
	default: // jute: loose-weave coffee-sack burlap with coarse twisted yarn and deep shadow gaps
		return twvbrWeaveSpec{
			threads:       opts.Repeat * 4,
			baseHalfW:     0.31,
			crownPow:      0.54,
			twistFreq:     3,
			twistAmp:      0.14,
			slubAmp:       0.09,
			wanderAmp:     0.007,
			fuzzStrength:  0.42,
			foldStrength:  0.07,
			voidHeight:    0.04,
			voidCavity:    0.94,
			baseRoughness: 0.85,
			crownSheen:    0.07,
			grimeWeight:   0.78,
		}
	}
}

func twvbrResolvePaths(outPrefix string) twvbrOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return twvbrOutputPaths{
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
	return twvbrOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func twvbrWritePNG(path string, img *image.NRGBA) error {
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

func twvbrSynthesize(opts twvbrOptions) twvbrMaps {
	nw, nh := opts.Width, opts.Height
	total := nw * nh
	rect := image.Rect(0, 0, nw, nh)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := twvbrLookupPalette(opts.Tint)
	spec := twvbrLookupSpec(opts)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(nw)
	invH := 1.0 / float64(nh)

	var sumLuma, sumRough float64

	for y := 0; y < nh; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < nw; x++ {
			u := (float64(x) + 0.5) * invW
			s := twvbrEvalSurface(u, v, opts, pal, spec, seed)

			idx := y*nw + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := twvbrClamp01(s.albedo.r)
			gC := twvbrClamp01(s.albedo.g)
			bC := twvbrClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: twvbrToByte(rC),
				G: twvbrToByte(gC),
				B: twvbrToByte(bC),
				A: 255,
			})

			h8 := twvbrToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := twvbrClamp01(s.roughness)
			ro8 := twvbrToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.8
	aoStrength := 1.45
	switch opts.Style {
	case "sandbag":
		normalStrength = 3.2
		aoStrength = 1.25
	case "hemp":
		normalStrength = 3.5
		aoStrength = 1.35
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(nw)/256.0), 1.1)
	gradScaleY := max(normalStrength*(float64(nh)/256.0), 1.1)

	aoR1 := twvbrMaxInt(1, min(nw, nh)/64)
	aoR2 := twvbrMaxInt(2, min(nw, nh)/24)
	var sumAO float64

	for y := 0; y < nh; y++ {
		ym := (y - 1 + nh) % nh
		yp := (y + 1) % nh
		for x := 0; x < nw; x++ {
			xm := (x - 1 + nw) % nw
			xp := (x + 1) % nw
			idx := y*nw + x

			hTL := heights[ym*nw+xm]
			hT := heights[ym*nw+x]
			hTR := heights[ym*nw+xp]
			hL := heights[y*nw+xm]
			hC := heights[idx]
			hR := heights[y*nw+xp]
			hBL := heights[yp*nw+xm]
			hB := heights[yp*nw+x]
			hBR := heights[yp*nw+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: twvbrToByte(nx*0.5 + 0.5),
				G: twvbrToByte(ny*0.5 + 0.5),
				B: twvbrToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := twvbrSampleAO(heights, nw, nh, x, y, hC, aoR1)*0.6 +
				twvbrSampleAO(heights, nw, nh, x, y, hC, aoR2)*0.4
			aoVal := twvbrClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := twvbrToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < nh; y++ {
		edgeDiff += math.Abs(albedoLuma[y*nw] - albedoLuma[y*nw+(nw-1)])
	}
	for x := 0; x < nw; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(nh-1)*nw+x])
	}
	edgeDiff /= float64(nw + nh)

	invTotal := 1.0 / float64(total)
	return twvbrMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: edgeDiff,
	}
}

func twvbrSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-r, 0}, {r, 0}, {0, -r}, {0, r},
		{-r, -r}, {r, -r}, {-r, r}, {r, r},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%w + w) % w
		sy := ((y+off[1])%h + h) % h
		diff := heights[sy*w+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

// twvbrEvalSurface evaluates one periodic surface sample for jute burlap,
// military sandbag canvas, or medieval undyed hemp cloth.
func twvbrEvalSurface(u, v float64, opts twvbrOptions, pal twvbrPalette, spec twvbrWeaveSpec, seed uint64) twvbrSample {
	// Wrap (u, v) into [0, 1) so evaluation is strictly periodic for any real inputs.
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	// Periodic low-frequency hand-loom drift so threads subtly breathe instead of forming rigid digital lines.
	driftPeriod := twvbrMaxInt(2, opts.Repeat)
	driftU := (twvbrFBM(u, v, driftPeriod, driftPeriod, 3, seed+101) - 0.5) * 2.0 * spec.wanderAmp
	driftV := (twvbrFBM(u, v, driftPeriod, driftPeriod, 3, seed+211) - 0.5) * 2.0 * spec.wanderAmp

	uw := u + driftU
	vw := v + driftV
	uw = uw - math.Floor(uw)
	vw = vw - math.Floor(vw)

	threads := spec.threads
	tf := float64(threads)
	gx := uw * tf
	gy := vw * tf

	ix := int(math.Floor(gx)) % threads
	iy := int(math.Floor(gy)) % threads
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// Centered local cross-thread coordinates in [-0.5, 0.5].
	lx := fx - 0.5
	ly := fy - 0.5

	// Per-thread deterministic traits and periodic along-thread slub thickness variation.
	warpSeed := seed ^ (uint64(ix+1) * 0x9e3779b185ebca87)
	weftSeed := seed ^ (uint64(iy+1) * 0xc2b2ae3d27d4eb4f)

	warpTone := twvbrHash1(uint64(ix), seed+307)
	weftTone := twvbrHash1(uint64(iy), seed+409)

	slubPeriod := threads * 2
	warpSlubNoise := twvbrPeriodic1D(vw, slubPeriod, warpSeed+503)
	weftSlubNoise := twvbrPeriodic1D(uw, slubPeriod, weftSeed+607)

	// Localized thickened yarn knots (slubs) especially visible in hand-spun hemp and coarse jute.
	warpSlub := twvbrSmoothstep(0.62, 0.94, warpSlubNoise)
	weftSlub := twvbrSmoothstep(0.62, 0.94, weftSlubNoise)

	warpHalfW := spec.baseHalfW + (warpTone-0.5)*0.04 + warpSlub*spec.slubAmp
	weftHalfW := spec.baseHalfW + (weftTone-0.5)*0.04 + weftSlub*spec.slubAmp

	// Keep half-widths below 0.49 so neighboring thread cells stay distinct and continuous at cell boundaries.
	if warpHalfW > 0.485 {
		warpHalfW = 0.485
	}
	if weftHalfW > 0.485 {
		weftHalfW = 0.485
	}

	// Sandbag canvas adds subtle double-thread rib modulation across alternating warp pairs.
	if opts.Style == "sandbag" {
		if ix%2 == 0 {
			warpHalfW = math.Min(0.485, warpHalfW+0.015)
		} else {
			warpHalfW = math.Max(0.20, warpHalfW-0.012)
		}
	}

	// Plain-weave over-under undulation. Since threads is always even, cos(pi*(g-0.5) + pi*(idx%2))
	// is strictly periodic on [0, 1) and continuous along each thread.
	warpWave := math.Cos(math.Pi*(gy-0.5) + math.Pi*float64(ix%2))
	weftWave := -math.Cos(math.Pi*(gx-0.5) + math.Pi*float64(iy%2))

	warpH, warpMask, warpFiber, warpEdge := twvbrEvalYarn(lx, vw, warpHalfW, warpWave, spec, warpSlub, warpSeed)
	weftH, weftMask, weftFiber, weftEdge := twvbrEvalYarn(ly, uw, weftHalfW, weftWave, spec, weftSlub, weftSeed)

	// Determine which thread is on top at crossings with a smooth micro-blend along overlap borders.
	var (
		threadMask  float64
		threadH     float64
		threadFiber float64
		threadEdge  float64
		threadTone  float64
		threadSlub  float64
		isWarp      float64
	)

	if warpMask <= 0.0001 && weftMask <= 0.0001 {
		threadMask = 0
	} else if warpMask > 0.0001 && weftMask <= 0.0001 {
		threadMask = warpMask
		threadH = warpH
		threadFiber = warpFiber
		threadEdge = warpEdge
		threadTone = warpTone
		threadSlub = warpSlub
		isWarp = 1.0
	} else if weftMask > 0.0001 && warpMask <= 0.0001 {
		threadMask = weftMask
		threadH = weftH
		threadFiber = weftFiber
		threadEdge = weftEdge
		threadTone = weftTone
		threadSlub = weftSlub
		isWarp = 0.0
	} else {
		// Crossing intersection: pick higher undulation with soft transition so normal gradients stay smooth.
		diff := warpH - weftH
		wBlend := twvbrSmoothstep(-0.04, 0.04, diff)
		threadMask = math.Max(warpMask, weftMask)
		threadH = twvbrLerp(weftH, warpH, wBlend)
		threadFiber = twvbrLerp(weftFiber, warpFiber, wBlend)
		threadEdge = twvbrLerp(weftEdge, warpEdge, wBlend)
		threadTone = twvbrLerp(weftTone, warpTone, wBlend)
		threadSlub = twvbrLerp(weftSlub, warpSlub, wBlend)
		isWarp = wBlend
	}

	// Broad fabric drape / sandbag fold undulation (strictly periodic).
	foldPeriod := twvbrMaxInt(1, opts.Repeat/2)
	foldFBM := twvbrFBM(u, v, foldPeriod*2, foldPeriod*2, 3, seed+701)
	diagCrease := 0.5 + 0.5*math.Sin(2.0*math.Pi*(u*float64(foldPeriod)+v*float64(foldPeriod))+foldFBM*2.4)
	foldH := (foldFBM-0.5)*spec.foldStrength + (diagCrease-0.5)*spec.foldStrength*0.45

	// Stray hairy fibers / frayed fuzz bridging the interstice voids, amplified by -wear.
	fuzzPeriod := threads * 3
	fuzzA := twvbrFBM(u, v, fuzzPeriod, fuzzPeriod*2, 3, seed+811)
	fuzzB := twvbrFBM(u, v, fuzzPeriod*2, fuzzPeriod, 3, seed+857)
	fuzzField := math.Max(fuzzA, fuzzB)
	fuzzThreshold := twvbrLerp(0.76, 0.54, opts.Wear)
	fuzzMask := twvbrSmoothstep(fuzzThreshold, fuzzThreshold+0.14, fuzzField) * (1.0 - threadMask) * (spec.fuzzStrength + opts.Wear*0.38)
	fuzzMask = twvbrClamp01(fuzzMask)

	// Macro grime / earth staining and sun-bleached fiber wear fields.
	grimeNoise := twvbrFBM(u, v, twvbrMaxInt(2, opts.Repeat), twvbrMaxInt(2, opts.Repeat), 4, seed+919)
	gritNoise := twvbrFBM(u, v, threads*2, threads*2, 3, seed+977)
	bleachNoise := twvbrFBM(u, v, twvbrMaxInt(2, opts.Repeat), twvbrMaxInt(2, opts.Repeat), 3, seed+1031)

	// Combine thread height, stray fuzz height, and void height.
	voidH := spec.voidHeight + fuzzMask*0.14 + (gritNoise-0.5)*0.02
	rawH := twvbrLerp(voidH, threadH, threadMask) + foldH
	height := twvbrClamp01(rawH)

	// Albedo synthesis.
	baseYarn := twvbrMixRGB(pal.weftBase, pal.warpBase, isWarp)
	// Per-thread dye/fiber tone variation and twisted strand fiber striations.
	toneShift := (threadTone - 0.5) * 0.22
	yarnCol := twvbrRGB{
		r: baseYarn.r * (1.0 + toneShift),
		g: baseYarn.g * (1.0 + toneShift),
		b: baseYarn.b * (1.0 + toneShift),
	}
	// Highlight raised yarn crowns and twisted ply ridges; darken yarn flanks near crossings.
	crown := twvbrClamp01((threadH - 0.32) / 0.56)
	yarnCol = twvbrMixRGB(pal.shadow, yarnCol, twvbrClamp01(0.38+crown*0.62))
	yarnCol = twvbrMixRGB(yarnCol, pal.highlight, twvbrClamp01(threadFiber*0.36*crown))
	yarnCol = twvbrMixRGB(yarnCol, pal.slub, twvbrClamp01(threadSlub*0.42))

	// Void color is deep shadow with subtle stray fuzz fibers catching light.
	voidCol := twvbrMixRGB(
		twvbrRGB{pal.shadow.r * 0.35, pal.shadow.g * 0.35, pal.shadow.b * 0.35},
		pal.highlight,
		fuzzMask*0.58,
	)

	col := twvbrMixRGB(voidCol, yarnCol, threadMask)

	// Wear effects:
	// 1. Dirt/sand/grime settles in weave valleys, thread edges, and low fold pockets.
	valley := twvbrClamp01((1.0-crown)*0.60 + threadEdge*0.45 + (1.0-threadMask)*0.35)
	dirtField := valley*0.54 + grimeNoise*0.44 + gritNoise*0.22 - crown*0.20
	dirtMask := twvbrWearMask(dirtField, opts.Wear) * spec.grimeWeight

	// 2. Sun-bleached/abraded dry fibers appear on exposed raised thread crowns and fold crests.
	bleachField := crown*0.58 + bleachNoise*0.48 + twvbrClamp01(foldH*3.5)*0.22 - valley*0.30
	bleachMask := twvbrWearMask(bleachField, opts.Wear) * threadMask * 0.65

	col = twvbrMixRGB(col, pal.dirt, dirtMask*0.72)
	col = twvbrMixRGB(col, pal.bleach, bleachMask*0.52)

	// Roughness: natural bast fibers are matte; worn/frayed fibers and gritty dirt push roughness higher.
	threadRough := spec.baseRoughness - crown*spec.crownSheen + (1.0-threadFiber)*0.06 +
		threadEdge*0.08 + dirtMask*0.12 + bleachMask*0.07 + opts.Wear*0.05
	voidRough := 0.95 - fuzzMask*0.03
	rough := twvbrClamp01(twvbrLerp(voidRough, threadRough, threadMask))

	// Analytical cavity for AO reinforcement in weave gaps and under-crossings.
	threadCavity := twvbrClamp01((1.0-crown)*0.48 + threadEdge*0.32)
	voidCavity := twvbrClamp01(spec.voidCavity - fuzzMask*0.18)
	cavity := twvbrClamp01(twvbrLerp(voidCavity, threadCavity, threadMask))

	return twvbrSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// twvbrEvalYarn computes height, coverage mask, twisted fiber ridge, and flank edge weight
// for a single warp or weft yarn strand.
func twvbrEvalYarn(localCross, alongCoord, halfW, weaveWave float64, spec twvbrWeaveSpec, slub float64, strandSeed uint64) (height, mask, fiber, edge float64) {
	absC := math.Abs(localCross)
	if absC >= halfW+0.025 {
		return 0, 0, 0, 0
	}

	// Smooth antialiased yarn edge mask.
	mask = 1.0 - twvbrSmoothstep(halfW-0.022, halfW+0.022, absC)
	t := twvbrClamp01(absC / halfW)

	// Rounded or flattened-elliptical yarn cross-section.
	crossProfile := math.Pow(math.Max(0, 1.0-t*t), spec.crownPow)

	// Two-ply diagonal twist ridges along the yarn, strictly periodic because twistCycles is an integer.
	twistCycles := float64(spec.threads * spec.twistFreq)
	phaseOffset := twvbrHash1(1, strandSeed+17) * 2.0 * math.Pi
	twistAngle := 2.0*math.Pi*alongCoord*twistCycles + localCross*14.0 + phaseOffset
	plyTwist := 0.5 + 0.5*math.Sin(twistAngle)

	// Fine parallel bast-fiber micro-striations running along the thread.
	fineFiber := twvbrPeriodic1D(alongCoord, spec.threads*6, strandSeed+uint64(math.Round((localCross+0.5)*12.0))*31+73)

	// Combine over-under weave arch with cross-section, ply twist, and slub bulge.
	undulation := 0.5 + 0.5*weaveWave // [0, 1]: 1 when over, 0 when under
	archH := 0.24 + undulation*0.42
	height = archH + crossProfile*(0.24+slub*0.07) + (plyTwist-0.5)*spec.twistAmp*crossProfile + (fineFiber-0.5)*0.04
	height = twvbrClamp01(height)

	fiber = twvbrClamp01(plyTwist*0.65 + fineFiber*0.35)
	edge = twvbrSmoothstep(0.55, 0.98, t)
	return height, mask, fiber, edge
}

func twvbrWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := twvbrLerp(0.95, 0.26, wear)
	return twvbrSmoothstep(threshold-0.14, threshold+0.14, field) * twvbrClamp01(0.35+0.65*wear)
}

func twvbrPeriodic1D(t float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	x := t * float64(period)
	i0 := ((int(math.Floor(x)) % period) + period) % period
	i1 := (i0 + 1) % period
	f := x - math.Floor(x)
	s := f * f * (3.0 - 2.0*f)
	v0 := twvbrHash1(uint64(i0), seed)
	v1 := twvbrHash1(uint64(i1), seed)
	return twvbrLerp(v0, v1, s)
}

func twvbrFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * twvbrPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		px *= 2
		py *= 2
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func twvbrPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := ((int(math.Floor(x)) % px) + px) % px
	y0 := ((int(math.Floor(y)) % py) + py) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := twvbrHash2(uint64(x0), uint64(y0), seed)
	n10 := twvbrHash2(uint64(x1), uint64(y0), seed)
	n01 := twvbrHash2(uint64(x0), uint64(y1), seed)
	n11 := twvbrHash2(uint64(x1), uint64(y1), seed)

	nx0 := twvbrLerp(n00, n10, sx)
	nx1 := twvbrLerp(n01, n11, sx)
	return twvbrLerp(nx0, nx1, sy)
}

func twvbrHash1(x, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twvbrHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twvbrMixRGB(a, b twvbrRGB, t float64) twvbrRGB {
	t = twvbrClamp01(t)
	return twvbrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func twvbrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twvbrClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func twvbrSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twvbrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func twvbrToByte(v float64) uint8 {
	v = twvbrClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func twvbrMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
