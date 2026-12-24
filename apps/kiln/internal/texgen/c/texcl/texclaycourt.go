package texcl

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
	tclycDefaultStyle  = "redclay"
	tclycDefaultSize   = 512
	tclycMinSize       = 16
	tclycMaxSize       = 4096
	tclycDefaultRepeat = 3
	tclycMinRepeat     = 1
	tclycMaxRepeat     = 16
	tclycDefaultWear   = 0.35
	tclycMinWear       = 0.0
	tclycMaxWear       = 1.0
	tclycDefaultSeed   = int64(42)
)

var tclycValidStyles = []string{"redclay", "greenclay", "infield"}

var TexclaycourtCommand = &clikit.Command{
	Name:    "texclaycourt",
	Summary: "Synthesize seamless procedural tennis clay court (red Roland-Garros, green Har-Tru) and groomed baseball infield dirt PBR maps",
	Define:  tclycDefine,
}

type tclycOptions struct {
	OutDir  string
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tclycRGB
	Wear    float64
	Seed    int64
}

type tclycResult struct {
	clikit.Result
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
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tclycRGB struct {
	r, g, b float64
}

type tclycMaps struct {
	sizeW            int
	sizeH            int
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	seamlessEdgeDiff float64
}

type tclycSample struct {
	albedo    tclycRGB
	height    float64
	roughness float64
	cavity    float64
}

func tclycDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tclycDefaultStyle, "surface `style` ("+strings.Join(tclycValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tclycDefaultSize, tclycMinSize, tclycMaxSize)
	fs.IntVar(&repeat, "repeat", tclycDefaultRepeat, fmt.Sprintf("pattern sweep or rake `repeat` count per tile (%d..%d)", tclycMinRepeat, tclycMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex base color override")
	fs.Float64Var(&wear, "wear", tclycDefaultWear, fmt.Sprintf("surface `wear`, scuff, and loose-dust intensity (%g..%g)", tclycMinWear, tclycMaxWear))
	fs.Int64Var(&seed, "seed", tclycDefaultSeed, "deterministic integer `seed` for grit, mottling, and scuff patterns")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex claycourt takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex claycourt requires -o <directory>")
		}

		style, err := tclycParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tclycMinRepeat || repeat > tclycMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tclycMinRepeat, tclycMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tclycMinWear || wear > tclycMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tclycMinWear, tclycMaxWear, wear)
		}

		var (
			hasTint bool
			tintRGB tclycRGB
			normHex string
		)
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			parsed, canon, err := tclycParseHexColor(tintHex)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normHex = canon
		}

		opts := tclycOptions{
			OutDir:  outDir,
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tclycSynthesize(opts)

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		roughnessPath := filepath.Join(outDir, "roughness.png")
		aoPath := filepath.Join(outDir, "ao.png")
		heightPath := filepath.Join(outDir, "height.png")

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
		for _, item := range outputs {
			if err := tclycWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tclycResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texclaycourt"},
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughnessPath,
			AO:               aoPath,
			Height:           heightPath,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tclycRound4(maps.meanLuminance),
			MeanRoughness:    tclycRound4(maps.meanRoughness),
			MeanAO:           tclycRound4(maps.meanAO),
			MeanHeight:       tclycRound4(maps.meanHeight),
			SeamlessEdgeDiff: tclycRound4(maps.seamlessEdgeDiff),
		}

		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				doc.OutDir, opts.Width, opts.Height, doc.Style, doc.Repeat, doc.Wear,
				doc.MeanLuminance, doc.MeanRoughness, doc.MeanAO, doc.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tclycParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "redclay", "greenclay", "infield":
		return v, nil
	default:
		return "", fmt.Errorf("expected one of %s, got %q", strings.Join(tclycValidStyles, ", "), s)
	}
}

func tclycParseHexColor(raw string) (tclycRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tclycRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tclycRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	rgb := tclycRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}
	return rgb, "#" + strings.ToUpper(s), nil
}

func tclycWritePNG(path string, img *image.NRGBA) error {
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

func tclycSynthesize(opts tclycOptions) tclycMaps {
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedo := image.NewNRGBA(rect)
	normal := image.NewNRGBA(rect)
	roughness := image.NewNRGBA(rect)
	ao := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, w*h)
	cavities := make([]float64, w*h)

	var sumLuma, sumRough, sumHeight float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW

			var s tclycSample
			switch opts.Style {
			case "redclay":
				s = tclycEvalRedClay(u, v, opts)
			case "greenclay":
				s = tclycEvalGreenClay(u, v, opts)
			case "infield":
				s = tclycEvalInfield(u, v, opts)
			default:
				s = tclycEvalRedClay(u, v, opts)
			}

			s.height = tclycClamp01(s.height)
			s.roughness = tclycClamp01(s.roughness)
			s.cavity = tclycClamp01(s.cavity)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			r := tclycClamp01(s.albedo.r)
			g := tclycClamp01(s.albedo.g)
			b := tclycClamp01(s.albedo.b)

			sumLuma += 0.2126*r + 0.7152*g + 0.0722*b
			sumRough += s.roughness
			sumHeight += s.height

			off := albedo.PixOffset(x, y)
			albedo.Pix[off] = tclycFloatToByte(r)
			albedo.Pix[off+1] = tclycFloatToByte(g)
			albedo.Pix[off+2] = tclycFloatToByte(b)
			albedo.Pix[off+3] = 255

			rb := tclycFloatToByte(s.roughness)
			roughness.Pix[off] = rb
			roughness.Pix[off+1] = rb
			roughness.Pix[off+2] = rb
			roughness.Pix[off+3] = 255

			hb := tclycFloatToByte(s.height)
			heightImg.Pix[off] = hb
			heightImg.Pix[off+1] = hb
			heightImg.Pix[off+2] = hb
			heightImg.Pix[off+3] = 255
		}
	}

	// Build seamless tangent-space normal map and cavity-based ambient occlusion map.
	normalStrengthX := tclycNormalStrength(opts.Style, w)
	normalStrengthY := tclycNormalStrength(opts.Style, h)
	var sumAO float64
	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		ym2 := (y - 2 + h) % h
		yp2 := (y + 2) % h
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			xm2 := (x - 2 + w) % w
			xp2 := (x + 2) % w

			// 3x3 Sobel gradient on wrapped height field for seamless normals.
			tl := heights[ym1*w+xm1]
			tc := heights[ym1*w+x]
			tr := heights[ym1*w+xp1]
			ml := heights[y*w+xm1]
			mc := heights[y*w+x]
			mr := heights[y*w+xp1]
			bl := heights[yp1*w+xm1]
			bc := heights[yp1*w+x]
			br := heights[yp1*w+xp1]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25

			nx := -dx * normalStrengthX
			ny := -dy * normalStrengthY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := normal.PixOffset(x, y)
			normal.Pix[off] = tclycFloatToByte(nx*0.5 + 0.5)
			normal.Pix[off+1] = tclycFloatToByte(ny*0.5 + 0.5)
			normal.Pix[off+2] = tclycFloatToByte(nz*0.5 + 0.5)
			normal.Pix[off+3] = 255

			// Multi-radius neighborhood average for periodic micro-cavity AO.
			localAvg := (tl + tc + tr + ml + mr + bl + bc + br) * 0.125
			wideAvg := (heights[ym2*w+x] + heights[yp2*w+x] + heights[y*w+xm2] + heights[y*w+xp2]) * 0.25
			depression := math.Max(0, localAvg-mc)*1.8 + math.Max(0, wideAvg-mc)*1.1
			aoVal := tclycClamp(1.0-depression*0.9-cavities[y*w+x]*0.32, 0.32, 1.0)
			sumAO += aoVal

			ab := tclycFloatToByte(aoVal)
			ao.Pix[off] = ab
			ao.Pix[off+1] = ab
			ao.Pix[off+2] = ab
			ao.Pix[off+3] = 255
		}
	}

	total := float64(w * h)
	return tclycMaps{
		sizeW:            w,
		sizeH:            h,
		albedo:           albedo,
		normal:           normal,
		roughness:        roughness,
		ao:               ao,
		height:           heightImg,
		meanLuminance:    sumLuma / total,
		meanRoughness:    sumRough / total,
		meanAO:           sumAO / total,
		meanHeight:       sumHeight / total,
		seamlessEdgeDiff: tclycComputeSeamlessEdgeDiff(albedo),
	}
}

func tclycNormalStrength(style string, size int) float64 {
	scale := math.Sqrt(float64(size) / 512.0)
	if scale < 0.5 {
		scale = 0.5
	}
	switch style {
	case "infield":
		return 3.4 * scale
	case "greenclay":
		return 2.8 * scale
	default:
		return 2.5 * scale
	}
}

// tclycEvalRedClay evaluates Roland-Garros crushed red-brick tennis clay:
// terracotta-orange granular dust, drag-broom sweep striations, dusty sneaker slide marks,
// and a crisp white chalk/tape baseline stripe.
func tclycEvalRedClay(u, v float64, opts tclycOptions) tclycSample {
	seed := opts.Seed
	rep := opts.Repeat
	wear := opts.Wear

	// Base terracotta red-brick palette.
	clayDark := tclycRGB{0.56, 0.23, 0.13}
	clayMid := tclycRGB{0.73, 0.34, 0.20}
	clayBright := tclycRGB{0.84, 0.45, 0.28}
	brickDust := tclycRGB{0.89, 0.57, 0.39}

	if opts.HasTint {
		clayDark, clayMid, clayBright, brickDust = tclycApplyTintPalette(opts.TintRGB, 0.68, 1.0, 1.16, 1.28)
	}

	// Broad court moisture/compaction variation.
	macro := tclycFBMPeriodic(u, v, 3, 3, 4, seed+101)
	// Fine granular crushed-brick dust.
	fineGrit := tclycFBMPeriodic(u, v, 24*rep, 24*rep, 3, seed+211)
	f1, f2, grainHash := tclycWorleyPeriodic(u, v, 18*rep, 18*rep, seed+307)
	granule := tclycClamp01(1.0 - f1*1.45)
	edgeCrack := tclycClamp01(1.0 - (f2-f1)*4.5)

	// Drag-broom sweep striations along u with slight organic waviness.
	sweepWarp := (tclycFBMPeriodic(u, v, 2*rep, 4*rep, 3, seed+409) - 0.5) * 0.22
	broomFreq := float64(rep * 6)
	broomWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*broomFreq+sweepWarp))
	broomFine := tclycFBMPeriodic(u, v, 4*rep, 28*rep, 2, seed+503)
	broom := broomWave*0.65 + broomFine*0.35

	// Dusty sneaker slide marks: elongated diagonal/curved scuffs scaled by wear.
	// Shear factors are chosen so (u+1, v) and (u, v+1) shift lattice coordinates by exact integers.
	slideU := u + 0.5*v
	slideV := v - 0.25*u
	slideWarp := (tclycFBMPeriodic(u, v, 3, 3, 3, seed+607) - 0.5) * 0.16
	slideField := tclycFBMPeriodic(slideU+slideWarp, slideV-slideWarp*0.5, 2*rep, 8*rep, 3, seed+709)
	slideMask := tclycSmoothstep(0.68-wear*0.26, 0.86-wear*0.18, slideField) * wear
	// Pushed-up powdery dust rim alongside the slide track.
	slideRim := tclycSmoothstep(0.56-wear*0.22, 0.69-wear*0.24, slideField) * (1.0 - slideMask) * wear

	// Assemble clay color.
	col := tclycLerpRGB(clayDark, clayMid, tclycClamp01(macro*0.75+0.25))
	col = tclycLerpRGB(col, clayBright, fineGrit*0.55+broom*0.18)
	// Crushed brick sparkle/speckle variation per grain.
	if grainHash > 0.62 {
		col = tclycLerpRGB(col, brickDust, granule*0.38)
	} else if grainHash < 0.22 {
		col = tclycLerpRGB(col, clayDark, granule*0.28)
	}
	// Slide marks expose slightly darker compacted sub-clay in the center and lighter dust at rims.
	col = tclycLerpRGB(col, clayDark, slideMask*0.36)
	col = tclycLerpRGB(col, brickDust, slideRim*0.42)

	// Height field: granules + broom striations + slide groove/rim.
	height := 0.44 + macro*0.10 + broom*0.11 + fineGrit*0.13 + granule*0.14 - slideMask*0.10 + slideRim*0.07
	rough := 0.88 + fineGrit*0.06 + slideRim*0.04 - slideMask*0.11 - macro*0.03
	cavity := edgeCrack*0.28 + (1.0-broom)*0.16 + slideMask*0.18

	// Crisp white chalk/tape baseline stripe across u at v = 0.5.
	distLine := math.Abs(v - 0.5)
	lineHalfW := 0.024
	lineEdgeJitter := (fineGrit - 0.5) * (0.002 + wear*0.004)
	lineMask := 1.0 - tclycSmoothstep(lineHalfW-0.003+lineEdgeJitter, lineHalfW+0.003+lineEdgeJitter, distLine)

	if lineMask > 0.001 {
		// Court tape / chalk line gets lightly dusted with clay as wear increases.
		dustOverLine := tclycSmoothstep(0.45, 0.82, fineGrit*0.65+slideField*0.35) * wear * 0.52
		lineAlpha := lineMask * (1.0 - dustOverLine)
		tapeWhite := tclycRGB{0.93, 0.92, 0.89}
		// Subtle embossed grip dimples on tennis court line tape.
		dimple := 0.5 + 0.5*math.Sin(2.0*math.Pi*u*float64(rep*36))*math.Sin(2.0*math.Pi*v*float64(rep*36))
		tapeCol := tclycLerpRGB(tclycRGB{0.85, 0.84, 0.81}, tapeWhite, 0.72+dimple*0.28)

		col = tclycLerpRGB(col, tapeCol, lineAlpha)
		height = tclycLerp(height, 0.68+dimple*0.04, lineMask*0.85)
		rough = tclycLerp(rough, 0.74+(1.0-dimple)*0.08, lineAlpha)
		cavity = tclycLerp(cavity, 0.06, lineAlpha)
	}

	return tclycSample{
		albedo:    col,
		height:    height,
		roughness: tclycClamp(rough, 0.62, 0.98),
		cavity:    cavity,
	}
}

// tclycEvalGreenClay evaluates Har-Tru American crushed metabasalt green tennis clay:
// muted slate-green stone grit, damp watering mottling, drag sweep, and matte powdery roughness.
func tclycEvalGreenClay(u, v float64, opts tclycOptions) tclycSample {
	seed := opts.Seed
	rep := opts.Repeat
	wear := opts.Wear

	// Muted slate-green metabasalt palette.
	slateDamp := tclycRGB{0.23, 0.29, 0.25}
	slateBase := tclycRGB{0.36, 0.43, 0.38}
	slateDry := tclycRGB{0.48, 0.54, 0.48}
	mineralFleck := tclycRGB{0.64, 0.68, 0.63}

	if opts.HasTint {
		slateDamp, slateBase, slateDry, mineralFleck = tclycApplyTintPalette(opts.TintRGB, 0.62, 1.0, 1.24, 1.44)
	}

	// Damp watering mottling: broad organic wet/dry patches.
	warpU := (tclycFBMPeriodic(u, v, 2, 2, 3, seed+131) - 0.5) * 0.15
	warpV := (tclycFBMPeriodic(u, v, 2, 2, 3, seed+197) - 0.5) * 0.15
	mottle := tclycFBMPeriodic(u+warpU, v+warpV, 3, 3, 4, seed+251)
	dampness := tclycSmoothstep(0.32, 0.70, 1.0-mottle) * (0.85 - wear*0.25)

	// Fine angular metabasalt mineral grit.
	gritNoise := tclycFBMPeriodic(u, v, 26*rep, 26*rep, 3, seed+353)
	f1, f2, cellHash := tclycWorleyPeriodic(u, v, 22*rep, 22*rep, seed+443)
	mineralGrain := tclycClamp01(1.0 - f1*1.5)
	mineralSeam := tclycClamp01(1.0 - (f2-f1)*5.0)

	// Subtle mat-drag sweep striations.
	sweepWarp := (tclycFBMPeriodic(u, v, 2*rep, 3*rep, 2, seed+541) - 0.5) * 0.18
	sweep := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*float64(rep*5)+sweepWarp))

	// Footwork wear patches that loosen dry pale stone dust (exact integer-period shear).
	scuffField := tclycFBMPeriodic(u+0.25*v, v-0.25*u, 4*rep, 8*rep, 3, seed+643)
	scuff := tclycSmoothstep(0.62-wear*0.24, 0.84-wear*0.18, scuffField) * wear

	col := tclycLerpRGB(slateBase, slateDry, tclycClamp01(mottle*0.8+gritNoise*0.2))
	col = tclycLerpRGB(col, slateDamp, dampness*0.62)
	if cellHash > 0.70 {
		col = tclycLerpRGB(col, mineralFleck, mineralGrain*0.44)
	} else if cellHash < 0.25 {
		col = tclycLerpRGB(col, slateDamp, mineralGrain*0.32)
	}
	col = tclycLerpRGB(col, slateDry, sweep*0.09)
	col = tclycLerpRGB(col, mineralFleck, scuff*0.30)

	height := 0.42 + mottle*0.08 + sweep*0.09 + gritNoise*0.16 + mineralGrain*0.18 - scuff*0.06
	// Damp areas are moderately smoother; dry powdery Har-Tru grit is very matte.
	rough := 0.90 + gritNoise*0.06 + scuff*0.04 - dampness*0.17
	cavity := mineralSeam*0.34 + (1.0-sweep)*0.14 + dampness*0.08

	return tclycSample{
		albedo:    col,
		height:    height,
		roughness: tclycClamp(rough, 0.64, 0.98),
		cavity:    cavity,
	}
}

// tclycEvalInfield evaluates groomed ochre-brown baseball diamond infield clay-silt mix:
// raked drag-mat parallel grooves, scattered fine grit pebbles, and dry dusty matte roughness.
func tclycEvalInfield(u, v float64, opts tclycOptions) tclycSample {
	seed := opts.Seed
	rep := opts.Repeat
	wear := opts.Wear

	// Groomed baseball infield ochre-brown clay-silt palette.
	dirtDark := tclycRGB{0.47, 0.33, 0.21}
	dirtMid := tclycRGB{0.66, 0.49, 0.33}
	dirtDry := tclycRGB{0.79, 0.63, 0.46}
	pebbleLight := tclycRGB{0.78, 0.72, 0.62}
	pebbleDark := tclycRGB{0.44, 0.38, 0.31}

	if opts.HasTint {
		dirtDark, dirtMid, dirtDry, pebbleLight = tclycApplyTintPalette(opts.TintRGB, 0.66, 1.0, 1.18, 1.24)
		pebbleDark = tclycScaleRGB(opts.TintRGB, 0.62)
	}

	// Soil moisture and silt variation.
	soilMacro := tclycFBMPeriodic(u, v, 3, 3, 4, seed+151)
	siltFine := tclycFBMPeriodic(u, v, 22*rep, 22*rep, 3, seed+257)

	// Raked drag-mat parallel grooves running horizontally (periodic in v).
	rakeWarp := (tclycFBMPeriodic(u, v, 2*rep, 4*rep, 3, seed+367) - 0.5) * 0.24
	rakePhase := v*float64(rep*4) + rakeWarp
	// Asymmetric rounded-ridge rake groove profile.
	rakeSin := math.Sin(2.0 * math.Pi * rakePhase)
	rakeGroove := 0.5 + 0.5*rakeSin
	rakeRidge := math.Pow(tclycClamp01(rakeGroove), 0.75)

	// Cleat-scuffed / flattened wear patches that disrupt the fresh drag-mat grooves.
	scuffWarp := (tclycFBMPeriodic(u, v, 3, 3, 2, seed+461) - 0.5) * 0.14
	scuffField := tclycFBMPeriodic(u+scuffWarp, v-scuffWarp, 3*rep, 3*rep, 3, seed+563)
	scuffMask := tclycSmoothstep(0.60-wear*0.28, 0.80-wear*0.20, scuffField) * wear
	effectiveRake := tclycLerp(rakeRidge, 0.5, scuffMask*0.78)

	// Scattered fine grit pebbles using two-scale periodic Worley cells.
	pf1, _, pHash := tclycWorleyPeriodic(u, v, 10*rep, 10*rep, seed+673)
	pebbleMask := 0.0
	pebbleHeight := 0.0
	pebbleRim := 0.0
	if pHash > 0.74 {
		radius := 0.16 + (pHash-0.74)*0.45
		if pf1 < radius {
			t := 1.0 - pf1/radius
			pebbleMask = tclycSmoothstep(0.0, 0.35, t)
			pebbleHeight = math.Sqrt(tclycClamp01(t)) * 0.24
		} else if pf1 < radius*1.45 {
			pebbleRim = 1.0 - (pf1-radius)/(radius*0.45)
		}
	}

	// Secondary micro-grit crumbs.
	mf1, mf2, mHash := tclycWorleyPeriodic(u, v, 28*rep, 28*rep, seed+787)
	crumb := tclycClamp01(1.0 - mf1*1.65)
	crumbCrevice := tclycClamp01(1.0 - (mf2-mf1)*4.5)

	// Assemble dirt albedo.
	col := tclycLerpRGB(dirtDark, dirtMid, tclycClamp01(soilMacro*0.7+0.3))
	// Groove ridges catch dry dusty silt; troughs are slightly darker compacted clay.
	col = tclycLerpRGB(col, dirtDry, effectiveRake*0.32+siltFine*0.24+scuffMask*0.22)
	col = tclycLerpRGB(col, dirtDark, (1.0-effectiveRake)*0.24)
	if mHash > 0.65 {
		col = tclycLerpRGB(col, dirtDry, crumb*0.25)
	}
	if pebbleMask > 0.001 {
		pCol := tclycLerpRGB(pebbleDark, pebbleLight, tclycClamp01((pHash-0.74)/0.26))
		col = tclycLerpRGB(col, pCol, pebbleMask*0.88)
	}

	height := 0.34 + soilMacro*0.09 + effectiveRake*0.24 + siltFine*0.11 + crumb*0.08 + pebbleHeight
	rough := 0.90 + siltFine*0.06 + scuffMask*0.03 - pebbleMask*0.12 - (1.0-effectiveRake)*0.03
	cavity := (1.0-effectiveRake)*0.36 + pebbleRim*0.30 + crumbCrevice*0.20

	return tclycSample{
		albedo:    col,
		height:    height,
		roughness: tclycClamp(rough, 0.72, 0.98),
		cavity:    cavity,
	}
}

func tclycApplyTintPalette(base tclycRGB, kDark, kMid, kBright, kDust float64) (tclycRGB, tclycRGB, tclycRGB, tclycRGB) {
	dark := tclycScaleRGB(base, kDark)
	mid := tclycScaleRGB(base, kMid)
	bright := tclycLerpRGB(tclycScaleRGB(base, kBright), tclycRGB{0.96, 0.94, 0.90}, 0.14)
	dust := tclycLerpRGB(tclycScaleRGB(base, kDust), tclycRGB{0.98, 0.96, 0.92}, 0.28)
	return dark, mid, bright, dust
}

func tclycScaleRGB(c tclycRGB, s float64) tclycRGB {
	return tclycRGB{
		r: tclycClamp01(c.r * s),
		g: tclycClamp01(c.g * s),
		b: tclycClamp01(c.b * s),
	}
}

func tclycLerpRGB(a, b tclycRGB, t float64) tclycRGB {
	t = tclycClamp01(t)
	return tclycRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tclycFBMPeriodic(u, v float64, basePx, basePy, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := basePx, basePy
	for i := 0; i < octaves; i++ {
		sum += tclycValueNoisePeriodic(u, v, px, py, seed+int64(i)*977) * amp
		ampSum += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if ampSum == 0 {
		return 0
	}
	return sum / ampSum
}

func tclycValueNoisePeriodic(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fu := tclycFract(u) * float64(px)
	fv := tclycFract(v) * float64(py)
	x0 := int(math.Floor(fu))
	y0 := int(math.Floor(fv))
	fx := fu - float64(x0)
	fy := fv - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 = tclycMod(x0, px)
	y0 = tclycMod(y0, py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	v00 := tclycHash2D(x0, y0, seed)
	v10 := tclycHash2D(x1, y0, seed)
	v01 := tclycHash2D(x0, y1, seed)
	v11 := tclycHash2D(x1, y1, seed)

	ix0 := v00 + (v10-v00)*sx
	ix1 := v01 + (v11-v01)*sx
	return ix0 + (ix1-ix0)*sy
}

func tclycWorleyPeriodic(u, v float64, cellsX, cellsY int, seed int64) (f1, f2, cellHash float64) {
	if cellsX < 1 {
		cellsX = 1
	}
	if cellsY < 1 {
		cellsY = 1
	}
	fu := tclycFract(u) * float64(cellsX)
	fv := tclycFract(v) * float64(cellsY)
	cx := int(math.Floor(fu))
	cy := int(math.Floor(fv))
	fx := fu - float64(cx)
	fy := fv - float64(cy)

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		ny := tclycMod(cy+dy, cellsY)
		for dx := -1; dx <= 1; dx++ {
			nx := tclycMod(cx+dx, cellsX)
			px := float64(dx) + tclycHash2D(nx, ny, seed+17)
			py := float64(dy) + tclycHash2D(nx, ny, seed+53)
			ddx := px - fx
			ddy := py - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = tclycHash2D(nx, ny, seed+89)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash
}

func tclycHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tclycComputeSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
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
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tclycFract(v float64) float64 {
	return v - math.Floor(v)
}

func tclycMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tclycClamp01(v float64) float64 {
	return tclycClamp(v, 0, 1)
}

func tclycClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tclycLerp(a, b, t float64) float64 {
	return a + (b-a)*tclycClamp01(t)
}

func tclycSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tclycClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tclycFloatToByte(v float64) uint8 {
	v = tclycClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tclycRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
