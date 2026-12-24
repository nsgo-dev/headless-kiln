package texsn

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
	tsntkDefaultStyle  = "tire"
	tsntkDefaultSize   = 512
	tsntkMinSize       = 16
	tsntkMaxSize       = 4096
	tsntkDefaultRepeat = 2
	tsntkMinRepeat     = 1
	tsntkMaxRepeat     = 32
	tsntkDefaultTint   = "fresh"
	tsntkDefaultWear   = 0.35
	tsntkMinWear       = 0.0
	tsntkMaxWear       = 1.0
	tsntkDefaultSeed   = int64(42)
)

var tsntkValidStyles = []string{"tire", "corduroy", "trail"}
var tsntkValidTints = []string{"fresh", "alpine", "slush", "twilight"}

var TexsnowtrackCommand = &clikit.Command{
	Name:    "texsnowtrack",
	Summary: "Synthesize seamless procedural snow track PBR textures (tire ruts, groomed corduroy, and boot-trampled trail)",
	Define:  tsntkDefine,
}

type tsntkRGB struct {
	r, g, b float64
}

type tsntkPalette struct {
	powderHi     tsntkRGB
	powderLo     tsntkRGB
	shadowSnow   tsntkRGB
	compactedIce tsntkRGB
	slush        tsntkRGB
	mudGravel    tsntkRGB
	sparkle      tsntkRGB
}

type tsntkOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tsntkOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tsntkReport struct {
	Out              string  `json:"out"`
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

type tsntkResult struct {
	clikit.Result
	tsntkReport
}

type tsntkMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	meanLuma  float64
	meanRough float64
	meanAO    float64
	seamDiff  float64
}

type tsntkBootPrint struct {
	cu, cv    float64
	cosA      float64
	sinA      float64
	halfLen   float64
	halfWid   float64
	depth     float64
	rimScale  float64
	freshness float64
	lugPhase  float64
}

func tsntkDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output directory or file `prefix` for 5-map PBR PNGs (required)")
	fs.StringVar(&style, "style", tsntkDefaultStyle, "snow track `style` ("+strings.Join(tsntkValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tsntkDefaultSize, tsntkMinSize, tsntkMaxSize)
	fs.IntVar(&repeat, "repeat", tsntkDefaultRepeat, fmt.Sprintf("periodic track or rib `repeats` per tile (%d..%d)", tsntkMinRepeat, tsntkMaxRepeat))
	fs.StringVar(&tint, "tint", tsntkDefaultTint, "snow and ice color `tint` ("+strings.Join(tsntkValidTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tsntkDefaultWear, fmt.Sprintf("compaction, slush thaw, and grit `wear` intensity (%g..%g)", tsntkMinWear, tsntkMaxWear))
	fs.Int64Var(&seed, "seed", tsntkDefaultSeed, "deterministic integer `seed` for drift, tracks, and crystal sparkle")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex snowtrack takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex snowtrack requires -o <prefix-or-dir>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tsntkIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tsntkValidStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tsntkIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tsntkValidTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if err := tsntkCheckIntRange("repeat", repeat, tsntkMinRepeat, tsntkMaxRepeat); err != nil {
			return err
		}
		if err := tsntkCheckFloatRange("wear", wear, tsntkMinWear, tsntkMaxWear); err != nil {
			return err
		}

		opts := tsntkOptions{
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		paths, err := tsntkResolvePaths(out)
		if err != nil {
			return err
		}

		maps := tsntkSynthesize(opts)
		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.Albedo, maps.albedo},
			{paths.Normal, maps.normal},
			{paths.Roughness, maps.roughness},
			{paths.AO, maps.ao},
			{paths.Height, maps.height},
		}
		for _, item := range toWrite {
			if err := tsntkWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tsntkReport{
			Out:              out,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tsntkRound4(maps.meanLuma),
			MeanRoughness:    tsntkRound4(maps.meanRough),
			MeanAO:           tsntkRound4(maps.meanAO),
			SeamlessEdgeDiff: tsntkRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}
		doc := tsntkResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texsnowtrack"},
			tsntkReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tsntkIsValidStyle(s string) bool {
	for _, v := range tsntkValidStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tsntkIsValidTint(t string) bool {
	for _, v := range tsntkValidTints {
		if t == v {
			return true
		}
	}
	return false
}

func tsntkCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsntkCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tsntkResolvePaths(out string) (tsntkOutputPaths, error) {
	isDir := strings.HasSuffix(out, string(os.PathSeparator)) || strings.HasSuffix(out, "/")
	if !isDir {
		if info, err := os.Stat(out); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		if err := os.MkdirAll(out, 0o755); err != nil {
			return tsntkOutputPaths{}, fmt.Errorf("create output directory %s: %w", out, err)
		}
		return tsntkOutputPaths{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}, nil
	}

	dir := filepath.Dir(out)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return tsntkOutputPaths{}, fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
	stem := out
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tsntkOutputPaths{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}, nil
}

func tsntkPaletteForTint(tint string) tsntkPalette {
	switch tint {
	case "alpine":
		return tsntkPalette{
			powderHi:     tsntkRGB{0.96, 0.98, 1.00},
			powderLo:     tsntkRGB{0.83, 0.89, 0.96},
			shadowSnow:   tsntkRGB{0.62, 0.74, 0.89},
			compactedIce: tsntkRGB{0.52, 0.69, 0.86},
			slush:        tsntkRGB{0.44, 0.54, 0.64},
			mudGravel:    tsntkRGB{0.27, 0.25, 0.23},
			sparkle:      tsntkRGB{0.99, 1.00, 1.00},
		}
	case "slush":
		return tsntkPalette{
			powderHi:     tsntkRGB{0.89, 0.90, 0.91},
			powderLo:     tsntkRGB{0.76, 0.79, 0.82},
			shadowSnow:   tsntkRGB{0.58, 0.63, 0.69},
			compactedIce: tsntkRGB{0.47, 0.54, 0.62},
			slush:        tsntkRGB{0.34, 0.37, 0.40},
			mudGravel:    tsntkRGB{0.24, 0.19, 0.14},
			sparkle:      tsntkRGB{0.95, 0.97, 0.98},
		}
	case "twilight":
		return tsntkPalette{
			powderHi:     tsntkRGB{0.84, 0.87, 0.96},
			powderLo:     tsntkRGB{0.69, 0.75, 0.88},
			shadowSnow:   tsntkRGB{0.47, 0.56, 0.76},
			compactedIce: tsntkRGB{0.40, 0.53, 0.74},
			slush:        tsntkRGB{0.32, 0.39, 0.52},
			mudGravel:    tsntkRGB{0.21, 0.20, 0.24},
			sparkle:      tsntkRGB{0.94, 0.97, 1.00},
		}
	default: // fresh
		return tsntkPalette{
			powderHi:     tsntkRGB{0.95, 0.97, 0.99},
			powderLo:     tsntkRGB{0.85, 0.89, 0.94},
			shadowSnow:   tsntkRGB{0.69, 0.77, 0.87},
			compactedIce: tsntkRGB{0.59, 0.71, 0.83},
			slush:        tsntkRGB{0.45, 0.50, 0.56},
			mudGravel:    tsntkRGB{0.28, 0.23, 0.18},
			sparkle:      tsntkRGB{1.00, 1.00, 1.00},
		}
	}
}

func tsntkSynthesize(opts tsntkOptions) tsntkMaps {
	width, height := opts.Width, opts.Height
	total := width * height
	pal := tsntkPaletteForTint(opts.Tint)

	heightBuf := make([]float64, total)
	cavityBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	roughImg := image.NewGray(image.Rect(0, 0, width, height))
	heightImg := image.NewGray(image.Rect(0, 0, width, height))

	var boots []tsntkBootPrint
	if opts.Style == "trail" {
		boots = tsntkBuildBootPrints(opts)
	}

	var sumLuma, sumRough float64
	invW := 1.0 / float64(width)
	invH := 1.0 / float64(height)

	for y := 0; y < height; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < width; x++ {
			u := (float64(x) + 0.5) * invW
			var col tsntkRGB
			var h, rough, cavity float64

			switch opts.Style {
			case "corduroy":
				col, h, rough, cavity = tsntkEvalCorduroy(u, v, opts, pal)
			case "trail":
				col, h, rough, cavity = tsntkEvalTrail(u, v, opts, pal, boots)
			default: // tire
				col, h, rough, cavity = tsntkEvalTire(u, v, opts, pal)
			}

			idx := y*width + x
			heightBuf[idx] = h
			cavityBuf[idx] = cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tsntkToByte(col.r),
				G: tsntkToByte(col.g),
				B: tsntkToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tsntkToByte(rough)})
			heightImg.SetGray(x, y, color.Gray{Y: tsntkToByte(h)})

			sumLuma += tsntkLuma(col)
			sumRough += rough
		}
	}

	normalStrength := 3.6
	switch opts.Style {
	case "corduroy":
		normalStrength = 4.2
	case "trail":
		normalStrength = 3.9
	}

	normalImg := tsntkComputeNormals(heightBuf, width, height, normalStrength)
	aoImg, meanAO := tsntkComputeAO(heightBuf, cavityBuf, width, height)
	seamDiff := tsntkComputeSeamDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return tsntkMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		meanLuma:  sumLuma * invTotal,
		meanRough: sumRough * invTotal,
		meanAO:    meanAO,
		seamDiff:  seamDiff,
	}
}

// tsntkEvalTire evaluates twin depressed chevron-tread tire ruts flanked by soft powder berms.
func tsntkEvalTire(u, v float64, opts tsntkOptions, pal tsntkPalette) (tsntkRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	repF := float64(rep)

	// Periodic snow drift base and fine powder grain.
	drift := tsntkPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x1337a5a5)
	grain := tsntkPeriodicFBM(u, v, rep*8, rep*8, 3, seed^0x517cc1b7)
	fine := tsntkPeriodicNoise(u, v, rep*24, rep*24, seed^0x9e3779b9)

	// Periodic lateral meander along V so tracks feel naturally driven.
	meanderPhase := tsntkHashUnit(seed^0x243f6a88) * 2 * math.Pi
	meander := 0.022*math.Sin(2*math.Pi*v*repF+meanderPhase) +
		0.009*math.Sin(4*math.Pi*v*repF-meanderPhase*0.7)

	// Map U into [0, 1) per lane repeat; each lane carries twin wheel ruts at 0.27 and 0.73.
	lu := tsntkWrap01(u*repF + meander)
	dLeft := math.Abs(tsntkWrapDelta(lu - 0.27))
	dRight := math.Abs(tsntkWrapDelta(lu - 0.73))

	var dist float64
	var signedOffset float64
	var wheelID int
	if dLeft <= dRight {
		dist = dLeft
		signedOffset = tsntkWrapDelta(lu - 0.27)
		wheelID = 0
	} else {
		dist = dRight
		signedOffset = tsntkWrapDelta(lu - 0.73)
		wheelID = 1
	}

	rutHalfW := 0.115
	// Edge jitter keeps rut walls slightly broken rather than extruded metal.
	edgeJitter := (grain - 0.5) * 0.014
	effDist := math.Max(0, dist+edgeJitter)

	// Trough profile: 1 at rut center, 0 outside rut shoulder.
	trough := 1.0 - tsntkSmoothstep(rutHalfW*0.58, rutHalfW*1.08, effDist)
	deepTrough := 1.0 - tsntkSmoothstep(rutHalfW*0.18, rutHalfW*0.82, effDist)

	// Raised displaced powder berms flanking both sides of each tire rut.
	bermDist := math.Abs(effDist - rutHalfW*1.28)
	berm := (1.0 - tsntkSmoothstep(0.0, rutHalfW*0.62, bermDist)) * (0.72 + 0.56*drift)

	// Chevron V-tread lugs stamped inside the depressed rut.
	lugsPerTile := float64(rep * 10)
	sideSign := 1.0
	if signedOffset < 0 {
		sideSign = -1.0
	}
	normAcross := tsntkClamp(math.Abs(signedOffset)/rutHalfW, 0, 1)
	// Slight phase offset between left and right wheels.
	wheelPhase := float64(wheelID) * 0.37
	chevronCoord := v*lugsPerTile - normAcross*0.58 + wheelPhase
	chevFrac := chevronCoord - math.Floor(chevronCoord)
	// Crisp rectangular-beveled lug block with gap between lugs.
	lugWave := tsntkSmoothstep(0.14, 0.28, chevFrac) * (1.0 - tsntkSmoothstep(0.68, 0.82, chevFrac))
	// Central longitudinal tire drainage groove splits left and right chevrons.
	centerGroove := tsntkSmoothstep(0.08, 0.20, normAcross)
	outerWall := 1.0 - tsntkSmoothstep(0.76, 0.96, normAcross)
	// Side shoulder tread notches.
	shoulderBlock := (1.0 - outerWall) * (0.5 + 0.5*math.Sin(2*math.Pi*(v*lugsPerTile+0.25*sideSign)))
	treadRelief := (lugWave*centerGroove*outerWall + shoulderBlock*0.45) * trough

	// Combine macro height: snowfield + raised berms - depressed ruts + tire tread imprint.
	h := 0.56 + (drift-0.5)*0.16 + (grain-0.5)*0.05 + (fine-0.5)*0.018
	h += berm * 0.17
	h -= trough * (0.34 + 0.08*opts.Wear)
	h += (treadRelief - 0.35*trough) * 0.075

	// Compaction, icy slush, and muddy gravel hints in troughs controlled by wear.
	slushNoise := tsntkPeriodicFBM(u, v, rep*6, rep*6, 3, seed^0xc2b2ae3d)
	compaction := tsntkClamp(deepTrough*(0.55+0.45*opts.Wear), 0, 1)
	slushMask := tsntkSmoothstep(0.56-0.32*opts.Wear, 0.84-0.18*opts.Wear, slushNoise) * deepTrough * (0.35 + 0.65*opts.Wear)

	// Muddy gravel pebbles exposed in deepest rut floor when wear > 0.
	gravelF1, _, gHash := tsntkPeriodicVoronoi(u, v, rep*16, rep*16, 0.85, seed^0x7f4a7c15)
	pebble := (1.0 - tsntkSmoothstep(0.10, 0.32, gravelF1)) * tsntkHashUnit(gHash^0xaa55)
	mudMask := tsntkClamp(deepTrough*opts.Wear*tsntkSmoothstep(0.45-0.25*opts.Wear, 0.82, slushNoise)*(0.45+0.95*pebble), 0, 1)
	h += pebble * mudMask * 0.025

	// Crystalline snow sparkle on untouched powder and berm crests.
	sparkle := tsntkEvalSparkle(u, v, rep*28, seed^0x3c6ef372) * (1.0 - trough*0.82)

	// Albedo blending.
	snowCol := tsntkMixRGB(pal.powderLo, pal.powderHi, tsntkClamp(0.35+0.55*drift+0.25*berm, 0, 1))
	// Cool blue-white subsurface shadow tint on sloped trough walls and lug recesses.
	wallShadow := tsntkClamp(trough*(1.0-treadRelief*0.65)*0.65+(1.0-drift)*0.18, 0, 1)
	col := tsntkMixRGB(snowCol, pal.shadowSnow, wallShadow*0.58)
	// Compacted icy-blue floor inside tire ruts.
	col = tsntkMixRGB(col, pal.compactedIce, compaction*0.62)
	// Darker wet slush pools.
	col = tsntkMixRGB(col, pal.slush, slushMask*0.68)
	// Muddy gravel grit hints.
	col = tsntkMixRGB(col, pal.mudGravel, mudMask*0.72)
	// Subtle crystalline frost glints.
	col = tsntkMixRGB(col, pal.sparkle, sparkle*0.65)

	// Roughness: fluffy powder is matte, compacted ice/slush is glossy, mud grit is rough.
	rough := 0.82 - 0.08*berm + (grain-0.5)*0.08
	rough = tsntkLerp(rough, 0.26-0.08*opts.Wear, compaction*0.78)
	rough = tsntkLerp(rough, 0.18, slushMask*0.82)
	rough = tsntkLerp(rough, 0.86, mudMask*0.75)
	rough = tsntkLerp(rough, 0.34, sparkle*0.60)

	cavity := tsntkClamp(trough*0.72+(trough*(1.0-treadRelief))*0.28, 0, 1)
	return tsntkClampRGB(col), tsntkClamp(h, 0.02, 0.98), tsntkClamp(rough, 0.10, 0.98), cavity
}

// tsntkEvalCorduroy evaluates alpine ski-resort snowcat-groomed parallel corduroy ribs.
func tsntkEvalCorduroy(u, v float64, opts tsntkOptions, pal tsntkPalette) (tsntkRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat

	// Periodic wind-blown drift undulation and snowcat pass variation.
	drift := tsntkPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x1f83d9ab)
	micro := tsntkPeriodicFBM(u, v, rep*12, rep*12, 3, seed^0x5be0cd19)

	// Parallel corduroy ribs running along V (periodic across U).
	ribs := rep * 12
	ribsF := float64(ribs)

	// Very subtle organic tracking wobble along V so groomer lines feel real.
	wobble := (tsntkPeriodicFBM(u, v, rep*2, rep*4, 2, seed^0x6a09e667) - 0.5) * 0.004 * (0.4 + 0.6*opts.Wear)
	ribCoord := (u + wobble) * ribsF
	ribPhase := ribCoord - math.Floor(ribCoord)

	// Crisp triangular-crowned corduroy rib profile (groomer tiller tooth shape).
	tri := 1.0 - math.Abs(2.0*ribPhase-1.0)
	ribProfile := math.Pow(tri, 0.78)
	// Fine secondary tiller comb striations inside each rib.
	combFine := 0.5 + 0.5*math.Sin(2*math.Pi*ribPhase*3.0)

	// Subtle snowcat overlap seam once per repeat lane.
	lanePhase := tsntkWrap01(u * float64(rep))
	seamDist := math.Min(lanePhase, 1.0-lanePhase)
	passSeam := 1.0 - tsntkSmoothstep(0.0, 0.045, seamDist)

	// Ski-edge carving scuffs and wind-blown drift softening controlled by wear.
	carveWarp := tsntkPeriodicFBM(u, v, rep*3, rep*2, 3, seed^0xbb67ae85)
	carveRidge := 1.0 - math.Abs(2.0*carveWarp-1.0)
	skiScuff := math.Pow(tsntkClamp(carveRidge, 0, 1), 7.0) * opts.Wear
	windFill := tsntkSmoothstep(0.55-0.22*opts.Wear, 0.90, drift) * (0.20 + 0.45*opts.Wear)

	// Rib amplitude softens slightly under wind drift and ski scuffs.
	ribAmp := 0.24 * (1.0 - 0.52*windFill) * (1.0 - 0.35*passSeam)
	h := 0.46 + (drift-0.5)*0.14 + (ribProfile-0.5)*ribAmp + (combFine-0.5)*0.022*(1.0-windFill)
	h += (micro - 0.5) * 0.032
	h -= skiScuff * 0.09
	h -= passSeam * 0.035

	// Crisp crystalline micro-facets sparkling across rib crests.
	sparkle := tsntkEvalSparkle(u, v, rep*32, seed^0xa54ff53a) * (0.45 + 0.55*ribProfile)

	// Albedo: radiant powder on rib crests, cool glacial-blue shadow in furrows.
	crestMix := tsntkClamp(ribProfile*0.75+drift*0.25, 0, 1)
	col := tsntkMixRGB(pal.shadowSnow, pal.powderLo, tsntkSmoothstep(0.05, 0.55, crestMix))
	col = tsntkMixRGB(col, pal.powderHi, tsntkSmoothstep(0.45, 0.95, crestMix))
	// Skied/scuffed icy polish streaks.
	col = tsntkMixRGB(col, pal.compactedIce, skiScuff*0.58)
	// High-altitude crystalline sparkle.
	col = tsntkMixRGB(col, pal.sparkle, sparkle*0.78)

	// Roughness: groomed packed snow has crisp medium-high roughness, polished lower in ski scuffs and facet glints.
	rough := tsntkLerp(0.70, 0.80, ribProfile) + (micro-0.5)*0.06
	rough = tsntkLerp(rough, 0.32, skiScuff*0.75)
	rough = tsntkLerp(rough, 0.28, sparkle*0.65)

	cavity := tsntkClamp((1.0-ribProfile)*0.68*(1.0-0.45*windFill)+skiScuff*0.35, 0, 1)
	return tsntkClampRGB(col), tsntkClamp(h, 0.02, 0.98), tsntkClamp(rough, 0.12, 0.98), cavity
}

// tsntkBuildBootPrints generates a deterministic periodic set of overlapping boot footprints for the trail style.
func tsntkBuildBootPrints(opts tsntkOptions) []tsntkBootPrint {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	repF := float64(rep)

	// Each trail repeat carries alternating left/right stride steps plus extra overlapping prints.
	stepsPerLane := 6
	extraPrints := int(math.Round(float64(rep*4) * (0.35 + 0.65*opts.Wear)))
	prints := make([]tsntkBootPrint, 0, rep*stepsPerLane+extraPrints)

	for lane := 0; lane < rep; lane++ {
		laneCenter := (float64(lane) + 0.5) / repF
		lanePhase := tsntkHashUnit(seed^uint64(lane*7919+17)) * 2 * math.Pi

		for s := 0; s < stepsPerLane; s++ {
			id := uint64(lane*1009 + s*97 + 1)
			h1 := tsntkHashUnit(seed ^ (id * 0x9e3779b97f4a7c15))
			h2 := tsntkHashUnit(seed ^ (id * 0xbf58476d1ce4e5b9))
			h3 := tsntkHashUnit(seed ^ (id * 0x94d049bb133111eb))
			h4 := tsntkHashUnit(seed ^ (id * 0x517cc1b727220a95))

			sv := tsntkWrap01((float64(s) + 0.35 + (h1-0.5)*0.28) / float64(stepsPerLane))
			// Winding path centerline along V.
			pathShift := (0.14 / repF) * math.Sin(2*math.Pi*sv+lanePhase)
			// Alternate left/right foot stance.
			side := -1.0
			if s%2 == 1 {
				side = 1.0
			}
			stanceOffset := side * (0.095 + 0.03*h2) / repF
			cu := tsntkWrap01(laneCenter + pathShift + stanceOffset + (h3-0.5)*0.03/repF)

			// Slight natural toe-out angle following path tangent.
			tangentAngle := math.Atan((0.14 / repF) * 2 * math.Pi * math.Cos(2*math.Pi*sv+lanePhase))
			angle := tangentAngle + side*(0.16+0.14*h4) + (h2-0.5)*0.12

			scale := 1.0 / repF
			prints = append(prints, tsntkBootPrint{
				cu:        cu,
				cv:        sv,
				cosA:      math.Cos(angle),
				sinA:      math.Sin(angle),
				halfLen:   (0.115 + 0.015*h3) * math.Min(1.0, scale*1.35),
				halfWid:   (0.052 + 0.008*h4) * math.Min(1.0, scale*1.35),
				depth:     0.24 + 0.09*h1,
				rimScale:  0.85 + 0.35*h2,
				freshness: 0.65 + 0.35*h4,
				lugPhase:  h3 * 2 * math.Pi,
			})
		}
	}

	// Overlapping trampled prints scattered along the worn corridor.
	for i := 0; i < extraPrints; i++ {
		id := uint64(0x10000 + i*131)
		h1 := tsntkHashUnit(seed ^ (id * 0x9e3779b97f4a7c15))
		h2 := tsntkHashUnit(seed ^ (id * 0xbf58476d1ce4e5b9))
		h3 := tsntkHashUnit(seed ^ (id * 0x94d049bb133111eb))
		h4 := tsntkHashUnit(seed ^ (id * 0x517cc1b727220a95))
		h5 := tsntkHashUnit(seed ^ (id * 0x2545f4914f6cdd1d))

		lane := i % rep
		laneCenter := (float64(lane) + 0.5) / repF
		lanePhase := tsntkHashUnit(seed^uint64(lane*7919+17)) * 2 * math.Pi

		sv := h1
		pathShift := (0.14 / repF) * math.Sin(2*math.Pi*sv+lanePhase)
		cu := tsntkWrap01(laneCenter + pathShift + (h2-0.5)*(0.38/repF))
		angle := (h3 - 0.5) * 1.1
		scale := 1.0 / repF

		prints = append(prints, tsntkBootPrint{
			cu:        cu,
			cv:        sv,
			cosA:      math.Cos(angle),
			sinA:      math.Sin(angle),
			halfLen:   (0.105 + 0.02*h4) * math.Min(1.0, scale*1.35),
			halfWid:   (0.048 + 0.01*h5) * math.Min(1.0, scale*1.35),
			depth:     0.18 + 0.12*h5,
			rimScale:  0.70 + 0.45*h4,
			freshness: 0.35 + 0.65*h3,
			lugPhase:  h4 * 2 * math.Pi,
		})
	}

	return prints
}

// tsntkEvalTrail evaluates a woodland snow trail packed with overlapping boot footprints and raised rims.
func tsntkEvalTrail(u, v float64, opts tsntkOptions, pal tsntkPalette, boots []tsntkBootPrint) (tsntkRGB, float64, float64, float64) {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	repF := float64(rep)

	drift := tsntkPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x31415926)
	grain := tsntkPeriodicFBM(u, v, rep*8, rep*8, 3, seed^0x27182818)
	fine := tsntkPeriodicNoise(u, v, rep*24, rep*24, seed^0x16180339)

	// Gentle packed corridor depression along each trail repeat.
	lu := tsntkWrap01(u * repF)
	corridorDist := math.Abs(tsntkWrapDelta(lu - 0.5))
	corridor := 1.0 - tsntkSmoothstep(0.14, 0.38, corridorDist)

	var maxDepress float64
	var maxRim float64
	var maxTread float64
	var maxFresh float64

	for _, bp := range boots {
		du := tsntkWrapDelta(u - bp.cu)
		dv := tsntkWrapDelta(v - bp.cv)

		// Quick bounding-box reject before rotation.
		bound := bp.halfLen * 1.9
		if math.Abs(du) > bound || math.Abs(dv) > bound {
			continue
		}

		// Rotate into boot-local frame: lx across width, ly along heel-to-toe length.
		lx := du*bp.cosA + dv*bp.sinA
		ly := -du*bp.sinA + dv*bp.cosA

		// Normalized boot sole coordinates.
		ny := ly / bp.halfLen // -1 (heel) .. +1 (toe)
		// Boot sole narrows slightly at midfoot arch and rounds at toe and heel.
		widthFactor := 1.0 - 0.22*math.Exp(-math.Pow((ny+0.12)/0.38, 2))
		if ny > 0.25 {
			// Taper slightly toward rounded toe box.
			widthFactor *= 1.0 - 0.18*tsntkSmoothstep(0.25, 1.0, ny)
		} else if ny < -0.35 {
			// Slightly narrower rounded heel.
			widthFactor *= 0.88
		}
		nx := lx / (bp.halfWid * widthFactor)

		// Capsule/stadium signed distance in normalized sole space.
		ay := math.Max(0, math.Abs(ny)-0.52)
		sd := math.Hypot(nx, ay*1.9) - 1.0

		// Break sole outline slightly with snow grain so edges look crumbly.
		sd += (grain - 0.5) * 0.12

		if sd < 0.75 {
			// Depressed boot interior.
			inside := 1.0 - tsntkSmoothstep(-0.22, 0.12, sd)
			// Arch bridge slightly shallower than heel and forefoot pads.
			archLift := 0.24 * math.Exp(-math.Pow((ny+0.12)/0.22, 2))
			// Boot lug sole bars running across the boot bottom.
			lugBar := 0.5 + 0.5*math.Sin((ny*7.5+bp.lugPhase)*math.Pi)
			tread := inside * lugBar * (1.0 - archLift)

			dep := inside * bp.depth * (1.0 - archLift*0.55)
			if dep > maxDepress {
				maxDepress = dep
				maxTread = tread
				maxFresh = bp.freshness
			}

			// Displaced snow rim piled around the outside perimeter of the boot.
			rim := math.Exp(-math.Pow((sd-0.18)/0.24, 2)) * bp.rimScale * bp.depth * 0.42
			if rim > maxRim {
				maxRim = rim
			}
		}
	}

	// Combine snowfield height, packed corridor, depressed footprints, and raised rims.
	h := 0.58 + (drift-0.5)*0.16 + (grain-0.5)*0.055 + (fine-0.5)*0.02
	h -= corridor * (0.06 + 0.05*opts.Wear)
	h += maxRim * (1.0 - tsntkClamp(maxDepress*2.8, 0, 1))
	h -= maxDepress
	h += maxTread * 0.028

	// Compacted icy footprint floor and subtle woodland dirt/needle specks under high wear.
	compaction := tsntkClamp(maxDepress*3.1+corridor*opts.Wear*0.28, 0, 1)
	gritNoise := tsntkPeriodicFBM(u, v, rep*14, rep*14, 3, seed^0xdead1234)
	gritMask := tsntkSmoothstep(0.76-0.24*opts.Wear, 0.94-0.10*opts.Wear, gritNoise) * (compaction*0.75 + corridor*0.25) * opts.Wear

	// Crisp frost sparkle on untouched drift banks and footprint rims.
	sparkle := tsntkEvalSparkle(u, v, rep*30, seed^0x510e527f) * (1.0 - compaction*0.72)

	// Albedo blending.
	snowCol := tsntkMixRGB(pal.powderLo, pal.powderHi, tsntkClamp(0.32+0.55*drift+0.35*maxRim, 0, 1))
	col := tsntkMixRGB(snowCol, pal.shadowSnow, tsntkClamp(maxDepress*2.6+corridor*0.18, 0, 1)*0.68)
	col = tsntkMixRGB(col, pal.compactedIce, compaction*(0.35+0.35*maxFresh))
	col = tsntkMixRGB(col, pal.mudGravel, gritMask*0.65)
	col = tsntkMixRGB(col, pal.sparkle, sparkle*0.72)

	// Roughness: soft powder matte, packed boot soles smoother/icier, grit flecks rough.
	rough := 0.84 - 0.06*maxRim + (grain-0.5)*0.08
	rough = tsntkLerp(rough, 0.30-0.08*opts.Wear, compaction*0.72)
	rough = tsntkLerp(rough, 0.88, gritMask*0.70)
	rough = tsntkLerp(rough, 0.32, sparkle*0.60)

	cavity := tsntkClamp(maxDepress*2.9+corridor*0.12, 0, 1)
	return tsntkClampRGB(col), tsntkClamp(h, 0.02, 0.98), tsntkClamp(rough, 0.12, 0.98), cavity
}

// tsntkEvalSparkle evaluates strictly periodic crystalline snow micro-facet glints.
func tsntkEvalSparkle(u, v float64, period int, seed uint64) float64 {
	f1, _, cellHash := tsntkPeriodicVoronoi(u, v, period, period, 0.9, seed)
	glintChance := tsntkHashUnit(cellHash ^ 0x6c62272e07bb0142)
	if glintChance < 0.84 {
		return 0
	}
	intensity := (glintChance - 0.84) / 0.16
	pinpoint := 1.0 - tsntkSmoothstep(0.06, 0.26, f1)
	return pinpoint * intensity
}

func tsntkComputeNormals(heightBuf []float64, width, height int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	sample := func(x, y int) float64 {
		return heightBuf[tsntkMod(y, height)*width+tsntkMod(x, width)]
	}

	// Each axis spans one tile, so the slope along it scales with that axis's side.
	scaleX := max(strength*(float64(width)/512.0), strength*0.5)
	scaleY := max(strength*(float64(height)/512.0), strength*0.5)

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			tl := sample(x-1, y-1)
			tc := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			bc := sample(x, y+1)
			br := sample(x+1, y+1)

			gx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			gy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -gx * scaleX
			ny := gy * scaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tsntkToByte(nx*0.5 + 0.5),
				G: tsntkToByte(ny*0.5 + 0.5),
				B: tsntkToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tsntkComputeAO(heightBuf, cavityBuf []float64, width, height int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, width, height))
	sample := func(x, y int) float64 {
		return heightBuf[tsntkMod(y, height)*width+tsntkMod(x, width)]
	}

	// The AO reach on each axis scales with that axis's side, as the height field does.
	r1x, r1y := tsntkMaxInt(1, width/128), tsntkMaxInt(1, height/128)
	r2x, r2y := tsntkMaxInt(2, width/40), tsntkMaxInt(2, height/40)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			idx := y*width + x
			h := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1x, y+off[1]*r1y) - h
				if dh1 > 0 {
					occ += dh1 * 1.45
				}
				dh2 := sample(x+off[0]*r2x, y+off[1]*r2y) - h
				if dh2 > 0 {
					occ += dh2 * 0.95
				}
			}
			occ /= float64(len(offsets))

			ao := tsntkClamp(1.0-occ*1.75-cavityBuf[idx]*0.34, 0.15, 1.0)
			img.SetGray(x, y, color.Gray{Y: tsntkToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(width*height)
}

func tsntkComputeSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tsntkPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, amp, norm float64
	amp = 0.5
	fx := tsntkMaxInt(1, px)
	fy := tsntkMaxInt(1, py)
	for o := 0; o < octaves; o++ {
		sum += amp * tsntkPeriodicNoise(u, v, fx, fy, seed^uint64(o*0x9e3779b9+1))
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

func tsntkPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := tsntkMod(int(math.Floor(x)), px)
	y0 := tsntkMod(int(math.Floor(y)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tsntkHashUnit(tsntkHash2D(x0, y0, seed))
	n10 := tsntkHashUnit(tsntkHash2D(x1, y0, seed))
	n01 := tsntkHashUnit(tsntkHash2D(x0, y1, seed))
	n11 := tsntkHashUnit(tsntkHash2D(x1, y1, seed))

	nx0 := tsntkLerp(n00, n10, sx)
	nx1 := tsntkLerp(n01, n11, sx)
	return tsntkLerp(nx0, nx1, sy)
}

func tsntkPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		ny := tsntkMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			nx := tsntkMod(ix+dx, px)
			h := tsntkHash2D(nx, ny, seed)
			ox := float64(dx) + 0.5 + (tsntkHashUnit(h^0x1111)-0.5)*jitter - fx
			oy := float64(dy) + 0.5 + (tsntkHashUnit(h^0x2222)-0.5)*jitter - fy
			d := math.Hypot(ox, oy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash
}

func tsntkHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(x) * 0x9e3779b97f4a7c15) ^ (uint64(y) * 0xbf58476d1ce4e5b9)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tsntkHashUnit(h uint64) float64 {
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / float64(1<<53))
}

func tsntkWritePNG(path string, img image.Image) error {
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

func tsntkMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tsntkWrap01(v float64) float64 {
	r := v - math.Floor(v)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tsntkWrapDelta(d float64) float64 {
	d = d - math.Round(d)
	return d
}

func tsntkMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tsntkClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsntkLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsntkSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsntkClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

func tsntkMixRGB(a, b tsntkRGB, t float64) tsntkRGB {
	t = tsntkClamp(t, 0, 1)
	return tsntkRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tsntkClampRGB(c tsntkRGB) tsntkRGB {
	return tsntkRGB{
		r: tsntkClamp(c.r, 0, 1),
		g: tsntkClamp(c.g, 0, 1),
		b: tsntkClamp(c.b, 0, 1),
	}
}

func tsntkLuma(c tsntkRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tsntkToByte(v float64) uint8 {
	v = tsntkClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tsntkRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
