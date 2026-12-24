package texca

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
	"strconv"
	"strings"
)

const (
	tcnvsDefaultStyle  = "primed"
	tcnvsDefaultSize   = 512
	tcnvsMinSize       = 16
	tcnvsMaxSize       = 4096
	tcnvsDefaultRepeat = 16
	tcnvsMinRepeat     = 2
	tcnvsMaxRepeat     = 128
	tcnvsDefaultWear   = 0.35
	tcnvsDefaultSeed   = int64(42)
)

var tcnvsValidStyles = []string{"primed", "tarp", "aged"}

var TexcanvasCommand = &clikit.Command{
	Name:    "texcanvas",
	Summary: "Synthesize seamless procedural primed oil canvas, heavy tent duck tarpaulin, and aged military canvas PBR textures",
	Define:  tcnvsDefine,
}

type tcnvsRGB struct {
	r, g, b float64
}

type tcnvsStyleSpec struct {
	name           string
	baseColor      tcnvsRGB
	weftColor      tcnvsRGB
	valleyColor    tcnvsRGB
	accentColor    tcnvsRGB // gesso highlight / wax chalk / sun-bleached highlight
	grimeColor     tcnvsRGB // dust / seam dirt / mildew-grime
	defaultWear    float64
	baseRoughness  float64
	normalStrength float64
}

type tcnvsOptions struct {
	Style     string
	Width     int
	Height    int
	Repeat    int
	TintHex   string
	TintColor tcnvsRGB
	HasTint   bool
	Wear      float64
	Seed      int64
}

type tcnvsOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tcnvsReport struct {
	Output           string  `json:"output"`
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcnvsResult struct {
	clikit.Result
	tcnvsReport
}

type tcnvsMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.Gray
	ao               *image.Gray
	height           *image.Gray
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tcnvsSample struct {
	albedo tcnvsRGB
	height float64
	rough  float64
	cavity float64
	anisoX float64
	anisoY float64
}

func tcnvsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		styleStr  string
		repeat    int
		tintStr   string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output directory or file `prefix` for 5-map PBR PNG set (required)")
	fs.StringVar(&styleStr, "style", tcnvsDefaultStyle, "canvas material `style` ("+strings.Join(tcnvsValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcnvsDefaultSize, tcnvsMinSize, tcnvsMaxSize)
	fs.IntVar(&repeat, "repeat", tcnvsDefaultRepeat, fmt.Sprintf("weave thread repeat `density` per tile (%d..%d)", tcnvsMinRepeat, tcnvsMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex color tint overriding style base tone")
	fs.Float64Var(&wear, "wear", tcnvsDefaultWear, "surface aging, crease, grime, and fiber fray `wear` factor (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tcnvsDefaultSeed, "deterministic integer `seed` for slub, crease, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex canvas takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex canvas requires -o <dir-or-prefix>")
		}

		style := strings.ToLower(strings.TrimSpace(styleStr))
		spec, ok := tcnvsResolveStyle(style)
		if !ok {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcnvsValidStyles, ", "), styleStr)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcnvsMinRepeat || repeat > tcnvsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcnvsMinRepeat, tcnvsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		if !wearExplicit {
			wear = spec.defaultWear
		}

		var (
			tintCol tcnvsRGB
			tintHex string
			hasTint bool
		)
		tintStr = strings.TrimSpace(tintStr)
		if tintStr != "" {
			parsed, normHex, err := tcnvsParseHexRGB(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintCol = parsed
			tintHex = normHex
			hasTint = true
		} else {
			tintHex = tcnvsFormatHexRGB(spec.baseColor)
		}

		opts := tcnvsOptions{
			Style:     style,
			Width:     size.W,
			Height:    size.H,
			Repeat:    repeat,
			TintHex:   tintHex,
			TintColor: tintCol,
			HasTint:   hasTint,
			Wear:      wear,
			Seed:      seed,
		}

		maps := tcnvsSynthesize(opts, spec)
		paths := tcnvsResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.albedo, maps.albedo},
			{paths.normal, maps.normal},
			{paths.roughness, maps.roughness},
			{paths.ao, maps.ao},
			{paths.height, maps.height},
		}
		for _, item := range toWrite {
			if err := tcnvsWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcnvsResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "texcanvas"},
			tcnvsReport: tcnvsReport{
				Output:           paths.albedo,
				OutPrefix:        outPrefix,
				Albedo:           paths.albedo,
				Normal:           paths.normal,
				Roughness:        paths.roughness,
				AO:               paths.ao,
				Height:           paths.height,
				Style:            opts.Style,
				Resolution:       [2]int{opts.Width, opts.Height},
				Repeat:           opts.Repeat,
				Tint:             opts.TintHex,
				Wear:             opts.Wear,
				Seed:             opts.Seed,
				MeanLuminance:    maps.meanLuminance,
				MeanRoughness:    maps.meanRoughness,
				MeanAO:           maps.meanAO,
				SeamlessEdgeDiff: maps.seamlessEdgeDiff,
			},
		}

		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.TintHex, opts.Wear, opts.Seed,
				maps.meanLuminance, maps.meanRoughness, maps.meanAO, maps.seamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcnvsResolveStyle(style string) (tcnvsStyleSpec, bool) {
	switch style {
	case "primed":
		return tcnvsStyleSpec{
			name:           "primed",
			baseColor:      tcnvsRGB{0.93, 0.91, 0.86},
			weftColor:      tcnvsRGB{0.90, 0.88, 0.82},
			valleyColor:    tcnvsRGB{0.78, 0.74, 0.67},
			accentColor:    tcnvsRGB{0.97, 0.96, 0.93},
			grimeColor:     tcnvsRGB{0.73, 0.68, 0.59},
			defaultWear:    0.15,
			baseRoughness:  0.66,
			normalStrength: 2.1,
		}, true
	case "tarp":
		return tcnvsStyleSpec{
			name:           "tarp",
			baseColor:      tcnvsRGB{0.31, 0.37, 0.28},
			weftColor:      tcnvsRGB{0.27, 0.33, 0.25},
			valleyColor:    tcnvsRGB{0.14, 0.17, 0.12},
			accentColor:    tcnvsRGB{0.50, 0.54, 0.44},
			grimeColor:     tcnvsRGB{0.17, 0.16, 0.12},
			defaultWear:    0.35,
			baseRoughness:  0.50,
			normalStrength: 2.8,
		}, true
	case "aged":
		return tcnvsStyleSpec{
			name:           "aged",
			baseColor:      tcnvsRGB{0.47, 0.45, 0.34},
			weftColor:      tcnvsRGB{0.42, 0.40, 0.30},
			valleyColor:    tcnvsRGB{0.22, 0.20, 0.14},
			accentColor:    tcnvsRGB{0.67, 0.63, 0.50},
			grimeColor:     tcnvsRGB{0.21, 0.20, 0.15},
			defaultWear:    0.65,
			baseRoughness:  0.86,
			normalStrength: 3.1,
		}, true
	default:
		return tcnvsStyleSpec{}, false
	}
}

func tcnvsApplyTint(spec tcnvsStyleSpec, opts tcnvsOptions) tcnvsStyleSpec {
	if !opts.HasTint {
		return spec
	}
	out := spec
	t := opts.TintColor
	out.baseColor = t
	out.weftColor = tcnvsRGB{
		r: tcnvsClamp01(t.r * 0.92),
		g: tcnvsClamp01(t.g * 0.92),
		b: tcnvsClamp01(t.b * 0.91),
	}
	out.valleyColor = tcnvsRGB{
		r: tcnvsClamp01(t.r * 0.52),
		g: tcnvsClamp01(t.g * 0.50),
		b: tcnvsClamp01(t.b * 0.47),
	}
	out.accentColor = tcnvsLerpRGB(t, tcnvsRGB{0.96, 0.95, 0.92}, 0.38)
	out.grimeColor = tcnvsLerpRGB(out.valleyColor, spec.grimeColor, 0.55)
	return out
}

func tcnvsResolvePaths(outPrefix string) tcnvsOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcnvsOutputPaths{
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
	return tcnvsOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcnvsSynthesize(opts tcnvsOptions, baseSpec tcnvsStyleSpec) tcnvsMaps {
	spec := tcnvsApplyTint(baseSpec, opts)
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]tcnvsRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tcnvsEvaluate(u, v, opts, spec)
			idx := y*w + x
			heights[idx] = s.height
			anisoX[idx] = s.anisoX
			anisoY[idx] = s.anisoY
			albedoBuf[idx] = s.albedo
			roughBuf[idx] = s.rough
			cavityBuf[idx] = s.cavity
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(spec.normalStrength*(float64(w)/512.0), 0.85)
	gradScaleY := max(spec.normalStrength*(float64(h)/512.0), 0.85)

	var sumLuma, sumRough, sumAO float64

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

			nx := -dx + anisoX[idx]*0.10
			ny := -dy + anisoY[idx]*0.10
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcnvsToByte(nx*0.5 + 0.5),
				G: tcnvsToByte(ny*0.5 + 0.5),
				B: tcnvsToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tcnvsClamp01((localMean - hC) * 2.4)
			aoVal := tcnvsClamp01(1.0 - cavityBuf[idx]*0.54 - crevice*0.26)
			aoImg.SetGray(x, y, color.Gray{Y: tcnvsToByte(aoVal)})
			sumAO += aoVal

			heightImg.SetGray(x, y, color.Gray{Y: tcnvsToByte(hC)})

			rVal := tcnvsClamp01(roughBuf[idx])
			roughImg.SetGray(x, y, color.Gray{Y: tcnvsToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tcnvsClamp01(c.r)
			gC := tcnvsClamp01(c.g)
			bC := tcnvsClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcnvsToByte(rC),
				G: tcnvsToByte(gC),
				B: tcnvsToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	return tcnvsMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma * invTotal,
		meanRoughness:    sumRough * invTotal,
		meanAO:           sumAO * invTotal,
		seamlessEdgeDiff: tcnvsSeamlessEdgeDiff(albedoImg),
	}
}

// tcnvsEvaluate computes one strictly periodic [0,1)^2 canvas PBR sample.
func tcnvsEvaluate(u, v float64, opts tcnvsOptions, spec tcnvsStyleSpec) tcnvsSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	seedU := uint64(opts.Seed)

	switch opts.Style {
	case "tarp":
		return tcnvsEvaluateTarp(u, v, opts, spec, seedU)
	case "aged":
		return tcnvsEvaluateAged(u, v, opts, spec, seedU)
	default:
		return tcnvsEvaluatePrimed(u, v, opts, spec, seedU)
	}
}

func tcnvsEvaluatePrimed(u, v float64, opts tcnvsOptions, spec tcnvsStyleSpec, seedU uint64) tcnvsSample {
	threads := opts.Repeat * 2
	threadsF := float64(threads)

	// Very subtle loom tension drift, integer-periodic so edges match exactly.
	warpJit := (tcnvsPeriodicFBM(u, v, 4, 2, seedU^0x1101) - 0.5) * 0.004
	weftJit := (tcnvsPeriodicFBM(u, v, 4, 2, seedU^0x2202) - 0.5) * 0.004
	uw := u + warpJit
	uw -= math.Floor(uw)
	vw := v + weftJit
	vw -= math.Floor(vw)

	gx := uw * threadsF
	gy := vw * threadsF
	ix := int(math.Floor(gx)) % threads
	iy := int(math.Floor(gy)) % threads
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	isWarp := (ix+iy)%2 == 0

	// Per-thread slub and cotton fiber tone variance.
	warpSlub := tcnvsHash1(uint64(ix), seedU^0x3303)
	weftSlub := tcnvsHash1(uint64(iy+threads), seedU^0x4404)

	var fCross, fLong, slub float64
	if isWarp {
		fCross, fLong, slub = fx, fy, warpSlub
	} else {
		fCross, fLong, slub = fy, fx, weftSlub
	}

	// Tight uniform cotton duck tooth with smooth cross-section and gentle arch.
	halfW := 0.43 + 0.04*(slub-0.5)
	distCross := math.Abs(fCross-0.5) / halfW
	profileCross := 0.0
	if distCross < 1.0 {
		profileCross = math.Sqrt(1.0 - distCross*distCross)
	}
	archLong := 0.62 + 0.38*math.Sin(math.Pi*fLong)
	weaveDome := profileCross * archLong

	// Spun yarn micro-twist striations.
	twist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(fCross*4.0+fLong*1.5)+slub*6.28318)

	// Gesso primer fills interstitial valleys partially and leaves soft chalky brush strokes.
	brushHoriz := tcnvsPeriodicNoise(u*1.0, v*1.0, 6, seedU^0x5505)
	brushStroke := tcnvsPeriodicFBM(u, v, 8, 3, seedU^0x6606)*0.55 +
		tcnvsPeriodicNoise(u, v, 24, seedU^0x7707)*0.45
	gessoFill := 0.38 + 0.14*brushStroke + 0.06*(brushHoriz-0.5)
	chalkGrain := tcnvsPeriodicNoise(u, v, threads*2, seedU^0x8808)

	// Combined primed surface height: gesso bridges low troughs while preserving tooth crests.
	rawHeight := 0.18 + 0.72*weaveDome + 0.045*(twist-0.5)*weaveDome
	heightVal := math.Max(rawHeight, gessoFill)
	heightVal = tcnvsClamp01(heightVal + 0.04*(brushStroke-0.5) + 0.025*(chalkGrain-0.5))

	// Albedo: bright gesso ivory with subtle raw linen undertone in deep pinholes and wear scuffs.
	threadCol := spec.baseColor
	if !isWarp {
		threadCol = spec.weftColor
	}
	threadCol = tcnvsScaleRGB(threadCol, 0.96+0.06*(slub-0.5))
	gessoCol := tcnvsLerpRGB(threadCol, spec.accentColor, 0.32+0.25*brushStroke)
	pixelCol := tcnvsLerpRGB(spec.valleyColor, gessoCol, tcnvsClamp01(0.35+0.65*weaveDome))

	// Subtle aging/scuffing controlled by -wear.
	wearNoise := tcnvsPeriodicFBM(u, v, 6, 3, seedU^0x9909)
	scuff := tcnvsSmoothstep(0.52, 0.85, wearNoise) * opts.Wear
	pixelCol = tcnvsLerpRGB(pixelCol, spec.grimeColor, scuff*0.36)

	// Satin-matte gesso roughness: smoother on primer flats, slightly toothier on crests & wear.
	rough := spec.baseRoughness +
		0.08*weaveDome +
		0.05*(chalkGrain-0.5) -
		0.06*(brushStroke-0.5) +
		0.14*scuff
	rough = tcnvsClamp01(rough)

	// Fine thread ambient occlusion cavity (attenuated slightly by gesso fill).
	cavity := tcnvsClamp01((1.0-weaveDome)*0.68*(1.0-0.35*gessoFill) + scuff*0.12)

	slopeLong := math.Cos(math.Pi * fLong)
	var ax, ay float64
	if isWarp {
		ax = (fCross - 0.5) * 0.5
		ay = slopeLong * 0.55
	} else {
		ax = slopeLong * 0.55
		ay = (fCross - 0.5) * 0.5
	}

	return tcnvsSample{
		albedo: pixelCol,
		height: heightVal,
		rough:  rough,
		cavity: cavity,
		anisoX: ax,
		anisoY: ay,
	}
}

func tcnvsEvaluateTarp(u, v float64, opts tcnvsOptions, spec tcnvsStyleSpec, seedU uint64) tcnvsSample {
	// Heavy 2x2 double-ply basketweave: unit cell is 4 threads (2 paired warp over 2 paired weft).
	cells := opts.Repeat * 2
	cellsF := float64(cells)

	// Organic heavy fabric tension ripple.
	wobbleU := (tcnvsPeriodicFBM(u, v, 3, 2, seedU^0xa101) - 0.5) * 0.007
	wobbleV := (tcnvsPeriodicFBM(u, v, 3, 2, seedU^0xa202) - 0.5) * 0.007
	uw := u + wobbleU
	uw -= math.Floor(uw)
	vw := v + wobbleV
	vw -= math.Floor(vw)

	gx := uw * cellsF
	gy := vw * cellsF
	ix := int(math.Floor(gx)) % cells
	iy := int(math.Floor(gy)) % cells
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	// 2x2 basketweave block parity.
	isWarp := (ix+iy)%2 == 0

	var fCross, fLong float64
	var threadID int
	if isWarp {
		fCross, fLong = fx, fy
		threadID = ix
	} else {
		fCross, fLong = fy, fx
		threadID = iy + cells
	}

	// Double-ply split: two parallel yarns per basketweave ribbon with a crisp center groove.
	plyCoord := fCross * 2.0
	plyIdx := 0
	if plyCoord >= 1.0 {
		plyCoord -= 1.0
		plyIdx = 1
	}
	slub := tcnvsHash1(uint64(threadID*2+plyIdx), seedU^0xa303)

	distPly := math.Abs(plyCoord-0.5) / (0.45 + 0.04*(slub-0.5))
	plyProfile := 0.0
	if distPly < 1.0 {
		plyProfile = math.Sqrt(1.0 - distPly*distPly)
	}
	archLong := 0.52 + 0.48*math.Sin(math.Pi*fLong)
	weaveDome := plyProfile * archLong

	twist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(plyCoord*3.0+fLong*2.0)+slub*6.28318)

	// Stitched lap-felled seam line along u = 0.5 (strictly periodic in v).
	seamDist := math.Abs(u - 0.5)
	if seamDist > 0.5 {
		seamDist = 1.0 - seamDist
	}
	seamBand := 1.0 - tcnvsSmoothstep(0.018, 0.038, seamDist)
	seamLapEdge := 1.0 - tcnvsSmoothstep(0.0, 0.007, math.Abs(seamDist-0.022))

	// Double-row lockstitch lines flanking the lap-felled seam.
	stitchRowA := math.Abs(seamDist - 0.012)
	stitchRowB := math.Abs(seamDist - 0.028)
	stitchRowDist := math.Min(stitchRowA, stitchRowB)
	stitchCount := float64(opts.Repeat * 2)
	sv := v * stitchCount
	sf := sv - math.Floor(sv)
	// Dash-gap stitch profile along V.
	stitchDash := tcnvsSmoothstep(0.12, 0.25, sf) * (1.0 - tcnvsSmoothstep(0.75, 0.88, sf))
	stitchWidth := 1.0 - tcnvsSmoothstep(0.0012, 0.0038, stitchRowDist)
	stitchMask := stitchDash * stitchWidth
	stitchHole := (1.0 - stitchDash) * stitchWidth

	// Waxed canvas fold / crease marks using periodic ridged FBM.
	creaseA := 1.0 - math.Abs(tcnvsPeriodicFBM(u, v, 4, 3, seedU^0xa404)*2.0-1.0)
	creaseB := 1.0 - math.Abs(tcnvsPeriodicFBM(u+0.37, v+0.61, 6, 2, seedU^0xa505)*2.0-1.0)
	creaseLine := math.Pow(math.Max(creaseA, creaseB*0.88), 5.0) * (0.35 + 0.65*opts.Wear)

	// Water-repellent wax mottling patina.
	waxPatina := tcnvsPeriodicFBM(u, v, 5, 3, seedU^0xa606)
	microGrain := tcnvsPeriodicNoise(u, v, cells*2, seedU^0xa707)

	// Height synthesis: basketweave + raised lap-felled seam + stitch thread bumps + crease ridges.
	heightVal := 0.14 + 0.58*weaveDome + 0.055*(twist-0.5)*weaveDome
	heightVal += 0.14*seamBand - 0.10*seamLapEdge + 0.12*stitchMask - 0.08*stitchHole
	heightVal += 0.06*creaseLine + 0.03*(microGrain-0.5)
	heightVal = tcnvsClamp01(heightVal)

	// Albedo: deep waxed expedition canvas with chalky wax creases, dark seam groove & lighter stitch thread.
	yarnCol := spec.baseColor
	if !isWarp {
		yarnCol = spec.weftColor
	}
	yarnCol = tcnvsScaleRGB(yarnCol, 0.90+0.16*(slub-0.5)+0.10*(waxPatina-0.5))
	pixelCol := tcnvsLerpRGB(spec.valleyColor, yarnCol, tcnvsClamp01(0.24+0.76*weaveDome))
	// Wax craze chalking along sharp creases.
	pixelCol = tcnvsLerpRGB(pixelCol, spec.accentColor, tcnvsClamp01(creaseLine*0.72))
	// Seam darkening along lap fold and stitch punctures.
	pixelCol = tcnvsLerpRGB(pixelCol, spec.grimeColor, tcnvsClamp01(seamLapEdge*0.55+stitchHole*0.5+opts.Wear*0.20*(1.0-waxPatina)))
	// Heavy waxed cotton stitch thread.
	stitchCol := tcnvsLerpRGB(spec.accentColor, tcnvsRGB{0.76, 0.72, 0.58}, 0.45)
	pixelCol = tcnvsLerpRGB(pixelCol, stitchCol, stitchMask*0.85)

	// Roughness: waxy sheen in smooth water-repellent patches, chalky/matte along creases & worn fibers.
	rough := spec.baseRoughness +
		0.14*(1.0-waxPatina) +
		0.26*creaseLine +
		0.12*(1.0-weaveDome) +
		0.16*opts.Wear*(1.0-waxPatina) +
		0.04*(microGrain-0.5)
	rough = tcnvsLerp(rough, 0.78, stitchMask)
	rough = tcnvsClamp01(rough)

	cavity := tcnvsClamp01((1.0-weaveDome)*0.78 + seamLapEdge*0.42 + stitchHole*0.45)

	slopeLong := math.Cos(math.Pi * fLong)
	var ax, ay float64
	if isWarp {
		ax = (plyCoord - 0.5) * 0.65
		ay = slopeLong * 0.6
	} else {
		ax = slopeLong * 0.6
		ay = (plyCoord - 0.5) * 0.65
	}

	return tcnvsSample{
		albedo: pixelCol,
		height: heightVal,
		rough:  rough,
		cavity: cavity,
		anisoX: ax,
		anisoY: ay,
	}
}

func tcnvsEvaluateAged(u, v float64, opts tcnvsOptions, spec tcnvsStyleSpec, seedU uint64) tcnvsSample {
	threads := opts.Repeat * 2
	threadsF := float64(threads)

	// Weathered cloth relaxes and warps slightly more than stretched canvas.
	wobbleU := (tcnvsPeriodicFBM(u, v, 4, 3, seedU^0xb101) - 0.5) * (0.008 + 0.008*opts.Wear)
	wobbleV := (tcnvsPeriodicFBM(u, v, 4, 3, seedU^0xb202) - 0.5) * (0.008 + 0.008*opts.Wear)
	uw := u + wobbleU
	uw -= math.Floor(uw)
	vw := v + wobbleV
	vw -= math.Floor(vw)

	gx := uw * threadsF
	gy := vw * threadsF
	ix := int(math.Floor(gx)) % threads
	iy := int(math.Floor(gy)) % threads
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	isWarp := (ix+iy)%2 == 0

	warpSlub := tcnvsHash1(uint64(ix), seedU^0xb303)
	weftSlub := tcnvsHash1(uint64(iy+threads), seedU^0xb404)

	var fCross, fLong, slub float64
	if isWarp {
		fCross, fLong, slub = fx, fy, warpSlub
	} else {
		fCross, fLong, slub = fy, fx, weftSlub
	}

	// Pronounced slubbing and occasional thick/frayed yarns.
	slubKnot := tcnvsPeriodicNoise(u, v, threads/2+2, seedU^0xb505)
	isThickSlub := tcnvsSmoothstep(0.76, 0.96, slub)
	halfW := 0.41 + 0.07*(slub-0.5) + 0.05*isThickSlub*slubKnot
	distCross := math.Abs(fCross-0.5) / halfW
	profileCross := 0.0
	if distCross < 1.0 {
		profileCross = math.Sqrt(1.0 - distCross*distCross)
	}
	archLong := 0.50 + 0.50*math.Sin(math.Pi*fLong)
	weaveDome := profileCross * archLong

	// Coarse spun twist + frayed micro-fuzz.
	twist := 0.5 + 0.5*math.Sin(2.0*math.Pi*(fCross*3.5+fLong*2.0)+slub*6.28318)
	frayFuzz := tcnvsPeriodicNoise(u, v, threads*2, seedU^0xb606)

	// Sun-bleached directional streaks (broad anisotropic bands).
	sunStreak := tcnvsPeriodicFBM(u, v, 3, 3, seedU^0xb707)*0.6 +
		tcnvsPeriodicNoise(u, v, 6, seedU^0xb808)*0.4
	bleach := tcnvsSmoothstep(0.38, 0.78, sunStreak) * (0.25 + 0.75*opts.Wear)

	// Mildew and damp grime spotting clustered in organic pockets.
	mildewField := tcnvsPeriodicFBM(u+0.19, v+0.43, 5, 3, seedU^0xb909)
	mildewSpecks := tcnvsPeriodicNoise(u, v, 24, seedU^0xba0a)
	mildew := tcnvsSmoothstep(0.56, 0.80, mildewField) * (0.45 + 0.55*mildewSpecks) * opts.Wear

	// Worn-down patches where fibers are abraded and fuzzy.
	wearPatch := tcnvsSmoothstep(0.42, 0.78, tcnvsPeriodicFBM(u+0.53, v+0.17, 4, 2, seedU^0xbb0b)) * opts.Wear

	// Height: coarse duck weave + slub bumps + frayed fiber fuzz.
	heightVal := 0.12 + 0.66*weaveDome + 0.08*isThickSlub*weaveDome + 0.06*(twist-0.5)*weaveDome
	heightVal += 0.07 * (frayFuzz - 0.5) * (0.4 + 0.6*wearPatch)
	heightVal = tcnvsClamp01(heightVal)

	// Albedo: vintage military olive-khaki, sun-bleached highlights, mildew/grime pockets.
	yarnCol := spec.baseColor
	if !isWarp {
		yarnCol = spec.weftColor
	}
	yarnCol = tcnvsScaleRGB(yarnCol, 0.88+0.20*(slub-0.5))
	pixelCol := tcnvsLerpRGB(spec.valleyColor, yarnCol, tcnvsClamp01(0.20+0.80*weaveDome))
	// Sun bleaching lifts and warms exposed yarn crests.
	pixelCol = tcnvsLerpRGB(pixelCol, spec.accentColor, tcnvsClamp01(bleach*(0.45+0.45*weaveDome)))
	// Frayed pale cotton fibers in worn patches.
	frayHighlight := tcnvsSmoothstep(0.62, 0.92, frayFuzz) * wearPatch * 0.35
	pixelCol = tcnvsLerpRGB(pixelCol, spec.accentColor, frayHighlight)
	// Mildew & grime darken valleys and damp patches.
	pixelCol = tcnvsLerpRGB(pixelCol, spec.grimeColor, tcnvsClamp01(mildew*(0.65+0.35*(1.0-weaveDome))))

	// High-roughness worn dry cotton fibers.
	rough := spec.baseRoughness +
		0.08*wearPatch +
		0.06*(1.0-weaveDome) +
		0.05*(frayFuzz-0.5) -
		0.05*mildew
	rough = tcnvsClamp01(rough)

	cavity := tcnvsClamp01((1.0-weaveDome)*0.84 + mildew*0.24)

	slopeLong := math.Cos(math.Pi * fLong)
	var ax, ay float64
	if isWarp {
		ax = (fCross - 0.5) * 0.7
		ay = slopeLong * 0.65
	} else {
		ax = slopeLong * 0.65
		ay = (fCross - 0.5) * 0.7
	}

	return tcnvsSample{
		albedo: pixelCol,
		height: heightVal,
		rough:  rough,
		cavity: cavity,
		anisoX: ax,
		anisoY: ay,
	}
}

func tcnvsPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tcnvsPeriodicNoise(u, v, period, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcnvsPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := u * pf
	y := v * pf
	x0 := ((int(math.Floor(x)) % period) + period) % period
	y0 := ((int(math.Floor(y)) % period) + period) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tcnvsHash2(uint64(x0), uint64(y0), seed)
	n10 := tcnvsHash2(uint64(x1), uint64(y0), seed)
	n01 := tcnvsHash2(uint64(x0), uint64(y1), seed)
	n11 := tcnvsHash2(uint64(x1), uint64(y1), seed)

	nx0 := tcnvsLerp(n00, n10, sx)
	nx1 := tcnvsLerp(n01, n11, sx)
	return tcnvsLerp(nx0, nx1, sy)
}

func tcnvsHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tcnvsHash2(x, y, seed uint64) float64 {
	return tcnvsHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tcnvsSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += tcnvsRGBDiff(img.NRGBAAt(0, y), img.NRGBAAt(w-1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += tcnvsRGBDiff(img.NRGBAAt(x, 0), img.NRGBAAt(x, h-1))
		count++
	}
	return sum / float64(count)
}

func tcnvsRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tcnvsParseHexRGB(s string) (tcnvsRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tcnvsRGB{}, "", fmt.Errorf("expected 6-digit #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcnvsRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tcnvsRGB{r: r, g: g, b: b}, "#" + strings.ToLower(raw), nil
}

func tcnvsFormatHexRGB(c tcnvsRGB) string {
	return fmt.Sprintf("#%02x%02x%02x", tcnvsToByte(c.r), tcnvsToByte(c.g), tcnvsToByte(c.b))
}

func tcnvsWritePNG(path string, img image.Image) error {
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

func tcnvsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcnvsLerpRGB(a, b tcnvsRGB, t float64) tcnvsRGB {
	return tcnvsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcnvsScaleRGB(c tcnvsRGB, s float64) tcnvsRGB {
	return tcnvsRGB{
		r: tcnvsClamp01(c.r * s),
		g: tcnvsClamp01(c.g * s),
		b: tcnvsClamp01(c.b * s),
	}
}

func tcnvsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcnvsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcnvsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcnvsToByte(v float64) uint8 {
	v = tcnvsClamp01(v)
	return uint8(math.Round(v * 255.0))
}
