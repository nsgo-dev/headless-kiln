package texco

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
	tcrgrDefaultStyle  = "rust"
	tcrgrDefaultSize   = 512
	tcrgrMinSize       = 32
	tcrgrMaxSize       = 4096
	tcrgrDefaultRepeat = 4
	tcrgrMinRepeat     = 1
	tcrgrMaxRepeat     = 32
	tcrgrDefaultWear   = 0.55
	tcrgrMinWear       = 0.0
	tcrgrMaxWear       = 1.0
	tcrgrDefaultSeed   = int64(1)
)

var tcrgrStyleNames = []string{
	"rust",
	"shanty",
	"barn",
}

var TexcorrugatedrustCommand = &clikit.Command{
	Name:    "texcorrugatedrust",
	Summary: "Synthesize seamless procedural rusted corrugated iron, flaking shanty cladding, and weathered galvanized barn tin PBR textures",
	Define:  tcrgrDefine,
}

type tcrgrConfig struct {
	Style  string
	Size   int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrgrOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tcrgrReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tcrgrOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	MeanHeight       float64      `json:"meanHeight"`
	RustFraction     float64      `json:"rustFraction"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tcrgrResult struct {
	clikit.Result
	tcrgrReport
}

type tcrgrRGB struct {
	r, g, b float64
}

type tcrgrMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	report    tcrgrReport
}

func tcrgrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&out, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&style, "style", tcrgrDefaultStyle, "corrugated weathered metal `style` ("+strings.Join(tcrgrStyleNames, ", ")+")")
	fs.IntVar(&size, "size", tcrgrDefaultSize, fmt.Sprintf("square texture resolution in `pixels` (%d..%d)", tcrgrMinSize, tcrgrMaxSize))
	fs.IntVar(&repeat, "repeat", tcrgrDefaultRepeat, fmt.Sprintf("corrugation tile `repeat` density across the sheet (%d..%d)", tcrgrMinRepeat, tcrgrMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional base metal or paint `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tcrgrDefaultWear, fmt.Sprintf("corrosion, flaking, oxidation, and denting `intensity` (%g..%g)", tcrgrMinWear, tcrgrMaxWear))
	fs.Int64Var(&seed, "seed", tcrgrDefaultSeed, "deterministic integer `seed` for corrosion, spangle, and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex corrugatedrust takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex corrugatedrust requires -o <directory>")
		}
		parsedStyle, err := tcrgrParseStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := tcrgrCheckIntRange("size", size, tcrgrMinSize, tcrgrMaxSize); err != nil {
			return err
		}
		if err := tcrgrCheckIntRange("repeat", repeat, tcrgrMinRepeat, tcrgrMaxRepeat); err != nil {
			return err
		}
		if err := tcrgrCheckFloatRange("wear", wear, tcrgrMinWear, tcrgrMaxWear); err != nil {
			return err
		}
		tint = strings.TrimSpace(tint)
		if tint != "" {
			if _, err := tcrgrParseHexColor(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		cfg := tcrgrConfig{
			Style:  parsedStyle,
			Size:   size,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tcrgrGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := tcrgrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texcorrugatedrust"},
			tcrgrReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, rust=%.4f, seam=%.4f)\n",
				report.Out, report.Size, report.Size, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.RustFraction, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrgrParseStyle(s string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(s))
	switch key {
	case "rust", "shanty", "barn":
		return key, nil
	default:
		return "", fmt.Errorf("expected %s, got %q", strings.Join(tcrgrStyleNames, ", "), s)
	}
}

func tcrgrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcrgrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcrgrParseHexColor(s string) (tcrgrRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tcrgrRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcrgrRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tcrgrRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tcrgrGenerateFiles(outDir string, cfg tcrgrConfig) (tcrgrReport, error) {
	maps, err := tcrgrSynthesize(cfg)
	if err != nil {
		return tcrgrReport{}, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return tcrgrReport{}, fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	paths := tcrgrOutputs{
		Albedo:    filepath.Join(outDir, "albedo.png"),
		Normal:    filepath.Join(outDir, "normal.png"),
		Roughness: filepath.Join(outDir, "roughness.png"),
		AO:        filepath.Join(outDir, "ao.png"),
		Height:    filepath.Join(outDir, "height.png"),
	}

	if err := tcrgrWritePNG(paths.Albedo, maps.albedo); err != nil {
		return tcrgrReport{}, err
	}
	if err := tcrgrWritePNG(paths.Normal, maps.normal); err != nil {
		return tcrgrReport{}, err
	}
	if err := tcrgrWritePNG(paths.Roughness, maps.roughness); err != nil {
		return tcrgrReport{}, err
	}
	if err := tcrgrWritePNG(paths.AO, maps.ao); err != nil {
		return tcrgrReport{}, err
	}
	if err := tcrgrWritePNG(paths.Height, maps.height); err != nil {
		return tcrgrReport{}, err
	}

	rep := maps.report
	rep.Out = outDir
	rep.Maps = paths
	return rep, nil
}

func tcrgrWritePNG(path string, img image.Image) error {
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

func tcrgrSynthesize(cfg tcrgrConfig) (*tcrgrMaps, error) {
	n := cfg.Size
	total := n * n

	hasTint := false
	var tintColor tcrgrRGB
	if cfg.Tint != "" {
		c, err := tcrgrParseHexColor(cfg.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(cfg.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9
	wear := cfg.Wear
	ribs := cfg.Repeat * 2
	ribsF := float64(ribs)

	sheetRows := 2
	if cfg.Repeat == 1 {
		sheetRows = 1
	} else if cfg.Repeat >= 8 {
		sheetRows = 4
	}
	sheetRowsF := float64(sheetRows)

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))

	var (
		sumLuma    float64
		sumRough   float64
		sumHeight  float64
		rustPixels int
	)

	// Normal strength calibrated per style so corrugation ribs, rust pitting,
	// flaking paint lips, and fasteners read clearly under PBR lighting.
	normalStrength := 3.6
	switch cfg.Style {
	case "rust":
		normalStrength = 4.2
	case "shanty":
		normalStrength = 4.0
	case "barn":
		normalStrength = 3.2
	}

	invN := 1.0 / float64(n)

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			var (
				col     tcrgrRGB
				hVal    float64
				rVal    float64
				aoBias  float64
				isRusty bool
			)

			switch cfg.Style {
			case "rust":
				col, hVal, rVal, aoBias, isRusty = tcrgrEvalRust(
					u, v, ribs, ribsF, sheetRows, sheetRowsF, wear, hasTint, tintColor, seedBase,
				)
			case "shanty":
				col, hVal, rVal, aoBias, isRusty = tcrgrEvalShanty(
					u, v, ribs, ribsF, sheetRows, sheetRowsF, wear, hasTint, tintColor, seedBase,
				)
			case "barn":
				col, hVal, rVal, aoBias, isRusty = tcrgrEvalBarn(
					u, v, ribs, ribsF, sheetRows, sheetRowsF, wear, hasTint, tintColor, seedBase,
				)
			default:
				return nil, fmt.Errorf("unsupported style %q", cfg.Style)
			}

			hVal = tcrgrClamp01(hVal)
			rVal = tcrgrClamp01(rVal)
			aoBias = tcrgrClamp01(aoBias)

			heightBuf[idx] = hVal
			roughBuf[idx] = rVal
			aoBiasBuf[idx] = aoBias

			r8 := tcrgrFloatToU8(col.r)
			g8 := tcrgrFloatToU8(col.g)
			b8 := tcrgrFloatToU8(col.b)
			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off+0] = r8
			albedoImg.Pix[off+1] = g8
			albedoImg.Pix[off+2] = b8
			albedoImg.Pix[off+3] = 255

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumRough += rVal
			sumHeight += hVal
			if isRusty {
				rustPixels++
			}
		}
	}

	normalImg := tcrgrBuildNormalMap(heightBuf, n, normalStrength)
	roughImg := tcrgrBuildGrayMap(roughBuf, n)
	heightImg := tcrgrBuildGrayMap(heightBuf, n)
	aoImg, meanAO := tcrgrBuildAOMap(heightBuf, aoBiasBuf, n)
	seamDiff := tcrgrMeasureSeamDiff(albedoImg, heightBuf, n)

	invTotal := 1.0 / float64(total)
	rep := tcrgrReport{
		Style:            cfg.Style,
		Size:             n,
		Repeat:           cfg.Repeat,
		Tint:             cfg.Tint,
		Wear:             cfg.Wear,
		Seed:             cfg.Seed,
		MeanLuminance:    tcrgrRound4(sumLuma * invTotal),
		MeanRoughness:    tcrgrRound4(sumRough * invTotal),
		MeanAO:           tcrgrRound4(meanAO),
		MeanHeight:       tcrgrRound4(sumHeight * invTotal),
		RustFraction:     tcrgrRound4(float64(rustPixels) * invTotal),
		SeamlessEdgeDiff: tcrgrRound4(seamDiff),
	}

	return &tcrgrMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// tcrgrEvalRust evaluates sinusoidal corrugated galvanized steel sheets heavily consumed by
// orange-brown iron oxide corrosion blooms, horizontal overlap seams with hex bolts,
// and rough pitted rust contrasting against shiny bare steel peaks.
func tcrgrEvalRust(
	u, v float64,
	ribs int, ribsF float64,
	sheetRows int, sheetRowsF float64,
	wear float64,
	hasTint bool, tintColor tcrgrRGB,
	seed uint64,
) (tcrgrRGB, float64, float64, float64, bool) {
	// Subtle low-frequency warp so aged corrugated sheets feel slightly buckled.
	warpU := (tcrgrPeriodicFBM(u, v, 2, 2, 3, seed^0x101) - 0.5) * 0.012 * (0.35 + wear)
	phase := (u + warpU) * ribsF
	sinWave := 0.5 - 0.5*math.Cos(2.0*math.Pi*phase)
	// Valley factor is 1 in troughs, 0 on crests.
	valley := 1.0 - sinWave

	// Horizontal sheet overlap seams: each row is an overlapping sheet with a crisp lip.
	rowPos := v * sheetRowsF
	rowIdx := int(math.Floor(rowPos)) % sheetRows
	rowFrac := rowPos - math.Floor(rowPos)
	// Sharp overlap step near rowFrac == 0.04.
	seamCenter := 0.04
	seamDist := math.Abs(rowFrac - seamCenter)
	seamCrevice := math.Exp(-seamDist * seamDist / (0.00018))
	sheetOverlapLift := tcrgrSmoothstep(0.025, 0.065, rowFrac) * 0.055
	sheetTone := (tcrgrHash1D(uint64(rowIdx), seed^0x202) - 0.5) * 0.08

	// Hex bolts + washers placed on rib crests just above each overlap seam.
	boltHeight, boltMask, boltCrevice := tcrgrHexBoltField(u, v, ribs, sheetRows, 0.085, true)

	// Multi-scale periodic iron oxide corrosion blooms + pitted cellular crust.
	macroRust := tcrgrPeriodicFBM(u, v, 4, 4, 4, seed^0x303)
	midRust := tcrgrPeriodicFBM(u*1.0+0.17, v*1.0+0.31, 8, 8, 4, seed^0x404)
	f1, f2, _ := tcrgrPeriodicVoronoi(u, v, 10, 10, seed^0x505)
	blister := tcrgrClamp01(1.0 - (f2-f1)*3.2)
	pitting := tcrgrPeriodicFBM(u, v, 24, 24, 3, seed^0x606)

	// Vertical rust streaks running downward from overlap seams and bolt washers.
	dripField := tcrgrVerticalDripField(u, v, ribs, sheetRows, 0.085, seed^0x707)

	// Corrosion accumulates more aggressively in troughs, along seams, and around bolts.
	rustDrive := 0.42*macroRust + 0.30*midRust + 0.14*(1.0-f1) + 0.24*valley + 0.28*seamCrevice + 0.22*dripField
	rustThreshold := 0.86 - 0.62*wear
	rustMask := tcrgrSmoothstep(rustThreshold-0.16, rustThreshold+0.16, rustDrive)
	deepRust := tcrgrSmoothstep(rustThreshold+0.04, rustThreshold+0.32, rustDrive+0.12*blister)

	// Base galvanized bare steel peaks (cool silver-blue steel with micro-brushed grain).
	bareSteel := tcrgrRGB{0.58, 0.61, 0.65}
	if hasTint {
		bareSteel = tcrgrLerpRGB(bareSteel, tintColor, 0.72)
	}
	grain := (tcrgrPeriodicFBM(u, v, 16, 4, 3, seed^0x808) - 0.5) * 0.08
	bareSteel = tcrgrAddScalarRGB(bareSteel, sheetTone+grain+0.05*sinWave)

	// Layered iron oxide palette: bright ochre halo -> ferric orange-brown -> dark burnt umber scale.
	ochreRust := tcrgrRGB{0.62, 0.31, 0.12}
	ferricRust := tcrgrRGB{0.44, 0.17, 0.07}
	darkScale := tcrgrRGB{0.21, 0.09, 0.05}

	rustColor := tcrgrLerpRGB(ochreRust, ferricRust, tcrgrClamp01(midRust*1.15))
	rustColor = tcrgrLerpRGB(rustColor, darkScale, deepRust*0.82)
	rustColor = tcrgrAddScalarRGB(rustColor, (pitting-0.5)*0.09)

	col := tcrgrLerpRGB(bareSteel, rustColor, rustMask)

	// Hex bolt coloration: darkened oxidized steel head with bright specular chamfer.
	if boltMask > 0.001 {
		boltCol := tcrgrLerpRGB(tcrgrRGB{0.34, 0.35, 0.37}, darkScale, 0.35+0.45*wear)
		col = tcrgrLerpRGB(col, boltCol, boltMask)
	}

	// Darken overlap seam crevices and bolt undercuts.
	col = tcrgrScaleRGB(col, 1.0-0.38*seamCrevice-0.28*boltCrevice)

	// Heightmap: sinusoidal ribs + sheet overlap step + pitted rust crust + raised hex bolts.
	hVal := 0.16 + 0.56*sinWave + sheetOverlapLift - 0.08*seamCrevice
	hVal += rustMask * ((pitting-0.45)*0.11 + blister*0.04 - deepRust*0.03)
	hVal += boltHeight*0.18 - boltCrevice*0.04

	// Roughness: shiny bare steel peaks (~0.24-0.38) vs rough pitted iron oxide (~0.80-0.96).
	steelRough := tcrgrClamp01(0.28 + 0.10*valley + (grain * 0.6))
	rustRough := tcrgrClamp01(0.82 + 0.14*pitting + 0.04*deepRust)
	rVal := tcrgrLerp(steelRough, rustRough, rustMask)
	if boltMask > 0.001 {
		rVal = tcrgrLerp(rVal, 0.48+0.25*wear, boltMask)
	}

	// AO bias: deeper occlusion in corrugation troughs, overlap crevices, and around bolts.
	aoBias := tcrgrClamp01(1.0 - 0.24*valley - 0.42*seamCrevice - 0.35*boltCrevice - 0.08*deepRust)

	return col, hVal, rVal, aoBias, rustMask > 0.45
}

// tcrgrEvalShanty evaluates trapezoidal ribbed siding with flaking faded teal/ochre paint,
// exposed dark corroded steel patches, vertical rust-drip streaks below rivets, and dented ribs.
func tcrgrEvalShanty(
	u, v float64,
	ribs int, ribsF float64,
	sheetRows int, sheetRowsF float64,
	wear float64,
	hasTint bool, tintColor tcrgrRGB,
	seed uint64,
) (tcrgrRGB, float64, float64, float64, bool) {
	// Dented ribs: localized smooth dents perturbing the rib profile height & lateral position.
	dentNoise := tcrgrPeriodicFBM(u, v, 3, 3, 3, seed^0x1101)
	dentMask := tcrgrSmoothstep(0.62, 0.86, dentNoise) * (0.35 + 0.65*wear)
	dentWarp := (tcrgrPeriodicFBM(u+0.23, v+0.11, 4, 4, 2, seed^0x1102) - 0.5) * 0.022 * dentMask

	// Trapezoidal rib profile: flat crest, angled flank, flat trough.
	cellU := (u + dentWarp) * ribsF
	fracU := cellU - math.Floor(cellU)
	trap := tcrgrTrapezoidWave(fracU)
	trough := 1.0 - trap

	// Horizontal overlap seams and riveted fastener rows.
	rowPos := v * sheetRowsF
	rowIdx := int(math.Floor(rowPos)) % sheetRows
	rowFrac := rowPos - math.Floor(rowPos)
	seamDist := math.Abs(rowFrac - 0.045)
	seamCrevice := math.Exp(-seamDist * seamDist / 0.00016)
	sheetOverlapLift := tcrgrSmoothstep(0.03, 0.07, rowFrac) * 0.05

	// Round domed rivets on rib crests along the seam.
	rivetHeight, rivetMask, rivetCrevice := tcrgrHexBoltField(u, v, ribs, sheetRows, 0.09, false)

	// Vertical rust-drip streaks below each rivet.
	dripMask := tcrgrVerticalDripField(u, v, ribs, sheetRows, 0.09, seed^0x1202)
	dripStrength := tcrgrClamp01(dripMask * (0.45 + 0.85*wear))

	// Flaking paint mask using Voronoi flakes + FBM so chips have crisp irregular edges.
	f1, f2, cellHash := tcrgrPeriodicVoronoi(u, v, 7, 7, seed^0x1303)
	edgeDist := f2 - f1
	chipField := 0.52*tcrgrPeriodicFBM(u, v, 4, 4, 4, seed^0x1404) + 0.30*cellHash + 0.18*(1.0-f1)
	// Paint peels more near seams, dents, and rib flank transitions.
	flankStress := 4.0 * trap * (1.0 - trap)
	peelDrive := chipField + 0.22*dentMask + 0.24*seamCrevice + 0.10*flankStress
	peelThresh := 0.84 - 0.56*wear
	// paintMask == 1 means intact paint, 0 means exposed corroded steel.
	paintMask := 1.0 - tcrgrSmoothstep(peelThresh-0.035, peelThresh+0.035, peelDrive)
	// Raised paint-chip lip right at the peeling boundary.
	paintLip := math.Exp(-math.Pow((peelDrive-peelThresh)/0.03, 2.0)) * (0.4 + 0.6*wear)
	// Fine craquelure micro-cracks in remaining paint.
	paintCrack := (1.0 - tcrgrSmoothstep(0.0, 0.045, edgeDist)) * paintMask * (0.3 + 0.7*wear)

	// Paint color: alternating faded teal and weathered ochre sheets (or custom -tint).
	tealPaint := tcrgrRGB{0.23, 0.45, 0.44}
	ochrePaint := tcrgrRGB{0.64, 0.47, 0.22}
	var basePaint tcrgrRGB
	if hasTint {
		basePaint = tintColor
	} else {
		sheetPick := tcrgrHash1D(uint64(rowIdx), seed^0x1505)
		if sheetPick < 0.55 {
			basePaint = tealPaint
		} else {
			basePaint = ochrePaint
		}
	}
	// Sun-bleached chalky fade on crests + dirty streaking.
	fadeNoise := tcrgrPeriodicFBM(u, v, 6, 6, 3, seed^0x1606)
	bleached := tcrgrLerpRGB(basePaint, tcrgrRGB{0.78, 0.77, 0.72}, 0.22*trap+0.18*fadeNoise*wear)
	bleached = tcrgrAddScalarRGB(bleached, (fadeNoise-0.5)*0.07)

	// Exposed dark corroded steel underneath flaking paint.
	rustMicro := tcrgrPeriodicFBM(u, v, 18, 18, 3, seed^0x1707)
	darkSteel := tcrgrRGB{0.19, 0.17, 0.16}
	corrodedRust := tcrgrRGB{0.43, 0.18, 0.08}
	exposedSteel := tcrgrLerpRGB(darkSteel, corrodedRust, tcrgrClamp01(0.28+0.68*rustMicro+0.25*wear))

	// Combine intact paint with exposed corroded steel.
	col := tcrgrLerpRGB(exposedSteel, bleached, paintMask)
	// Darken paint micro-cracks slightly.
	col = tcrgrScaleRGB(col, 1.0-0.25*paintCrack)

	// Overlay vertical rust-drip streaks trailing down from rivets over paint & steel.
	dripColor := tcrgrLerpRGB(tcrgrRGB{0.46, 0.18, 0.07}, tcrgrRGB{0.26, 0.10, 0.05}, rustMicro)
	col = tcrgrLerpRGB(col, dripColor, dripStrength*0.78)

	if rivetMask > 0.001 {
		rivetCol := tcrgrLerpRGB(tcrgrRGB{0.38, 0.36, 0.34}, tcrgrRGB{0.32, 0.14, 0.06}, 0.4+0.5*wear)
		col = tcrgrLerpRGB(col, rivetCol, rivetMask)
	}
	col = tcrgrScaleRGB(col, 1.0-0.36*seamCrevice-0.26*rivetCrevice)

	// Heightmap: trapezoidal ribs, dents, overlap step, paint thickness & curling lip, rivets.
	hVal := 0.16 + 0.54*trap - 0.14*dentMask*trap + sheetOverlapLift - 0.075*seamCrevice
	hVal += 0.032*paintMask + 0.038*paintLip - 0.018*paintCrack
	hVal += (1.0 - paintMask) * (rustMicro - 0.5) * 0.065
	hVal += rivetHeight*0.16 - rivetCrevice*0.035

	// Roughness: chalky weathered paint (~0.58-0.78), rough corroded steel (~0.78-0.94),
	// slightly glossier rivet heads (~0.45).
	paintRough := tcrgrClamp01(0.58 + 0.18*fadeNoise + 0.10*wear)
	exposedRough := tcrgrClamp01(0.76 + 0.18*rustMicro)
	rVal := tcrgrLerp(exposedRough, paintRough, paintMask)
	rVal = tcrgrLerp(rVal, 0.86, dripStrength*0.65)
	if rivetMask > 0.001 {
		rVal = tcrgrLerp(rVal, 0.45+0.25*wear, rivetMask)
	}

	aoBias := tcrgrClamp01(1.0 - 0.22*trough - 0.40*seamCrevice - 0.32*rivetCrevice - 0.14*dentMask - 0.12*paintLip)
	isRusty := (1.0-paintMask) > 0.5 || dripStrength > 0.35

	return col, hVal, rVal, aoBias, isRusty
}

// tcrgrEvalBarn evaluates aged galvanized zinc roofing sheets with crystalline spangle grain,
// chalky white zinc oxidation, and subtle reddish-brown patina along fastener rows.
func tcrgrEvalBarn(
	u, v float64,
	ribs int, ribsF float64,
	sheetRows int, sheetRowsF float64,
	wear float64,
	hasTint bool, tintColor tcrgrRGB,
	seed uint64,
) (tcrgrRGB, float64, float64, float64, bool) {
	// Classic sinusoidal barn tin corrugation with slight thermal waviness.
	warpU := (tcrgrPeriodicFBM(u, v, 2, 2, 2, seed^0x2101) - 0.5) * 0.006
	sinWave := 0.5 - 0.5*math.Cos(2.0*math.Pi*(u+warpU)*ribsF)
	valley := 1.0 - sinWave

	// Horizontal purlin/sheet overlap seams.
	rowPos := v * sheetRowsF
	rowIdx := int(math.Floor(rowPos)) % sheetRows
	rowFrac := rowPos - math.Floor(rowPos)
	seamDist := math.Abs(rowFrac - 0.04)
	seamCrevice := math.Exp(-seamDist * seamDist / 0.00015)
	sheetOverlapLift := tcrgrSmoothstep(0.025, 0.06, rowFrac) * 0.045
	sheetTone := (tcrgrHash1D(uint64(rowIdx), seed^0x2202) - 0.5) * 0.06

	// Roofing fasteners along horizontal fastener rows on rib crests.
	boltHeight, boltMask, boltCrevice := tcrgrHexBoltField(u, v, ribs, sheetRows, 0.085, true)

	// Crystalline galvanized zinc spangle: multi-scale Voronoi crystal facets.
	_, f2A, cellA := tcrgrPeriodicVoronoi(u, v, 18, 18, seed^0x2303)
	_, _, cellB := tcrgrPeriodicVoronoi(u+0.13, v+0.27, 36, 36, seed^0x2404)
	spangleFacet := 0.68*cellA + 0.32*cellB
	// Subtle specular/luminance contrast between neighboring zinc crystals.
	spangleShift := (spangleFacet - 0.5) * 0.19

	// Chalky white zinc oxidation ("white rust" / zinc carbonate) blooms in troughs and weathered patches.
	chalkNoise := tcrgrPeriodicFBM(u, v, 6, 6, 4, seed^0x2505)
	chalkFine := tcrgrPeriodicFBM(u, v, 20, 20, 3, seed^0x2606)
	chalkDrive := 0.58*chalkNoise + 0.24*valley + 0.18*chalkFine + 0.16*seamCrevice
	chalkThresh := 0.78 - 0.42*wear
	chalkMask := tcrgrSmoothstep(chalkThresh-0.14, chalkThresh+0.18, chalkDrive)

	// Subtle reddish-brown iron patina concentrated along fastener rows and seam edges.
	fastenerRowDist := tcrgrWrapDist(rowFrac, 0.085)
	fastenerBand := math.Exp(-fastenerRowDist * fastenerRowDist / 0.0045)
	patinaNoise := tcrgrPeriodicFBM(u, v, 8, 8, 4, seed^0x2707)
	dripMask := tcrgrVerticalDripField(u, v, ribs, sheetRows, 0.085, seed^0x2808)
	patinaDrive := (0.55*fastenerBand + 0.45*seamCrevice + 0.45*dripMask) * (0.45 + 0.75*patinaNoise) * (0.35 + 0.90*wear)
	patinaMask := tcrgrSmoothstep(0.28, 0.72, patinaDrive)

	// Base galvanized zinc color (silvery cool grey with crystal spangle).
	zincBase := tcrgrRGB{0.64, 0.66, 0.68}
	if hasTint {
		zincBase = tcrgrLerpRGB(zincBase, tintColor, 0.65)
	}
	zincCol := tcrgrAddScalarRGB(zincBase, sheetTone+spangleShift+0.03*sinWave)

	// Chalky white zinc oxide tint.
	whiteOxide := tcrgrRGB{0.83, 0.84, 0.82}
	whiteOxide = tcrgrAddScalarRGB(whiteOxide, (chalkFine-0.5)*0.06)
	col := tcrgrLerpRGB(zincCol, whiteOxide, chalkMask*0.72)

	// Subtle reddish-brown patina around fastener rows.
	patinaCol := tcrgrLerpRGB(tcrgrRGB{0.48, 0.25, 0.15}, tcrgrRGB{0.34, 0.16, 0.10}, patinaNoise)
	col = tcrgrLerpRGB(col, patinaCol, patinaMask*0.82)

	if boltMask > 0.001 {
		screwCol := tcrgrLerpRGB(tcrgrRGB{0.52, 0.54, 0.56}, patinaCol, 0.25+0.45*wear)
		col = tcrgrLerpRGB(col, screwCol, boltMask)
	}
	col = tcrgrScaleRGB(col, 1.0-0.30*seamCrevice-0.24*boltCrevice)

	// Heightmap: smooth sinusoidal ribs + micro crystal etching + chalk deposit + fasteners.
	hVal := 0.18 + 0.54*sinWave + sheetOverlapLift - 0.065*seamCrevice
	hVal += (spangleFacet - 0.5) * 0.014 * (1.0 - chalkMask)
	hVal += chalkMask * (chalkFine - 0.45) * 0.028
	hVal += patinaMask * (patinaNoise - 0.5) * 0.035
	hVal += boltHeight*0.17 - boltCrevice*0.035

	// Roughness: crisp anisotropic-feel spangle zinc (~0.24-0.46) vs chalky white oxidation (~0.76-0.90)
	// and matte patina (~0.78-0.90).
	zincRough := tcrgrClamp01(0.28 + 0.18*cellA + 0.06*f2A)
	chalkRough := tcrgrClamp01(0.76 + 0.14*chalkFine)
	rVal := tcrgrLerp(zincRough, chalkRough, chalkMask*0.85)
	rVal = tcrgrLerp(rVal, 0.84+0.08*patinaNoise, patinaMask)
	if boltMask > 0.001 {
		rVal = tcrgrLerp(rVal, 0.38+0.20*wear, boltMask)
	}

	aoBias := tcrgrClamp01(1.0 - 0.20*valley - 0.34*seamCrevice - 0.28*boltCrevice)
	return col, hVal, rVal, aoBias, patinaMask > 0.35
}

// tcrgrTrapezoidWave returns a smooth trapezoidal rib profile in [0, 1] for fracU in [0, 1).
func tcrgrTrapezoidWave(fracU float64) float64 {
	// Flat trough [0.0, 0.18], rising flank [0.18, 0.34], flat crest [0.34, 0.66],
	// falling flank [0.66, 0.82], flat trough [0.82, 1.0].
	switch {
	case fracU < 0.18:
		return 0.0
	case fracU < 0.34:
		return tcrgrSmoothstep(0.18, 0.34, fracU)
	case fracU < 0.66:
		return 1.0
	case fracU < 0.82:
		return 1.0 - tcrgrSmoothstep(0.66, 0.82, fracU)
	default:
		return 0.0
	}
}

// tcrgrHexBoltField evaluates periodic fasteners (hex bolts or domed rivets) placed on rib crests
// at row offset rowV. Returns (height, mask, crevice).
func tcrgrHexBoltField(u, v float64, ribs, sheetRows int, rowV float64, hexHead bool) (float64, float64, float64) {
	ribsF := float64(ribs)
	rowsF := float64(sheetRows)

	// Place bolts on every rib crest (phase 0.5 for both cosine ribs and trapezoidal ribs).
	cellU := u*ribsF - 0.5
	du := (cellU - math.Round(cellU)) / ribsF

	rowPos := v*rowsF - rowV
	dv := (rowPos - math.Round(rowPos)) / rowsF

	// Aspect-neutral radius scaled inversely with rib count so bolts stay proportional.
	rad := math.Min(0.016, 0.14/ribsF)
	dist := math.Hypot(du, dv)
	if dist > rad*2.2 {
		return 0, 0, 0
	}

	var headDist float64
	if hexHead {
		// Regular hexagon signed distance for hex bolt head.
		ax := math.Abs(du)
		ay := math.Abs(dv)
		headDist = math.Max(ax*0.8660254+ay*0.5, ay)
	} else {
		headDist = dist
	}

	headR := rad * 0.72
	washerR := rad * 1.15

	headMask := 1.0 - tcrgrSmoothstep(headR*0.82, headR*1.05, headDist)
	washerMask := 1.0 - tcrgrSmoothstep(washerR*0.88, washerR*1.08, dist)

	var h float64
	if hexHead {
		h = 0.35*washerMask + 0.65*headMask
	} else {
		// Domed rivet cap.
		dome := math.Sqrt(math.Max(0.0, 1.0-math.Pow(math.Min(1.0, dist/math.Max(headR, 1e-6)), 2.0)))
		h = 0.25*washerMask + 0.75*dome*headMask
	}

	// Narrow crevice ring right outside the washer edge.
	ring := math.Abs(dist - washerR*1.12)
	crevice := math.Exp(-ring * ring / math.Max(1e-8, (rad*0.28)*(rad*0.28)))
	return h, math.Max(headMask, washerMask*0.85), crevice
}

// tcrgrVerticalDripField produces seamless vertical rust-drip streaks trailing downward
// (increasing v) below fastener positions along each horizontal sheet seam.
func tcrgrVerticalDripField(u, v float64, ribs, sheetRows int, rowV float64, seed uint64) float64 {
	ribsF := float64(ribs)
	rowsF := float64(sheetRows)

	// Align with rib crests.
	cellU := u*ribsF - 0.5
	nearestRib := math.Round(cellU)
	du := (cellU - nearestRib) / ribsF

	// Vertical distance downward from the nearest seam row above v (periodic in [0, 1/rowsF)).
	rowPos := v*rowsF - rowV
	dvRow := rowPos - math.Floor(rowPos) // in [0, 1)
	dv := dvRow / rowsF

	// Slight organic horizontal wiggle as the rust streak flows down.
	wiggle := (tcrgrPeriodicFBM(u, v, ribs, sheetRows*4, 2, seed^0x901) - 0.5) * (0.08 / ribsF)
	ad := math.Abs(du + wiggle)

	width := math.Min(0.018, 0.16/ribsF) * (1.0 + 0.6*dvRow)
	horiz := math.Exp(-(ad * ad) / math.Max(1e-8, width*width))

	// Vary drip length per rib & row deterministically.
	ribKey := uint64(((int(nearestRib) % ribs) + ribs) % ribs)
	rowKey := uint64(((int(math.Floor(rowPos)) % sheetRows) + sheetRows) % sheetRows)
	lengthFactor := 0.45 + 0.95*tcrgrHash2D(int(ribKey), int(rowKey), seed^0x902)

	vert := math.Exp(-dv*5.2/lengthFactor) * tcrgrSmoothstep(0.0, 0.015, dv)
	streakTex := 0.65 + 0.35*tcrgrPeriodicFBM(u, v, ribs*2, 12, 2, seed^0x903)
	return tcrgrClamp01(horiz * vert * streakTex)
}

func tcrgrBuildNormalMap(heightBuf []float64, n int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	scale := strength * float64(n) / 128.0
	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n

			// Periodic 3x3 Sobel gradient for crisp, seamless tangent-space normals.
			tl := heightBuf[ym*n+xm]
			tc := heightBuf[ym*n+x]
			tr := heightBuf[ym*n+xp]
			ml := heightBuf[y*n+xm]
			mr := heightBuf[y*n+xp]
			bl := heightBuf[yp*n+xm]
			bc := heightBuf[yp*n+x]
			br := heightBuf[yp*n+xp]

			dhdx := (tr + 2.0*mr + br - tl - 2.0*ml - bl) * 0.125
			dhdy := (bl + 2.0*bc + br - tl - 2.0*tc - tr) * 0.125

			nx := -dhdx * scale
			ny := -dhdy * scale
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := img.PixOffset(x, y)
			img.Pix[off+0] = tcrgrFloatToU8(nx*0.5 + 0.5)
			img.Pix[off+1] = tcrgrFloatToU8(ny*0.5 + 0.5)
			img.Pix[off+2] = tcrgrFloatToU8(nz*0.5 + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

func tcrgrBuildGrayMap(buf []float64, n int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			img.SetGray(x, y, color.Gray{Y: tcrgrFloatToU8(buf[y*n+x])})
		}
	}
	return img
}

func tcrgrBuildAOMap(heightBuf, aoBiasBuf []float64, n int) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, n, n))
	r1 := max(1, n/64)
	r2 := max(2, n/24)
	dirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			idx := y*n + x
			hc := heightBuf[idx]
			var occ float64
			for _, d := range dirs {
				x1 := (x + d[0]*r1 + n) % n
				y1 := (y + d[1]*r1 + n) % n
				diff1 := heightBuf[y1*n+x1] - hc
				if diff1 > 0 {
					occ += diff1 * 0.75
				}
				x2 := (x + d[0]*r2 + n) % n
				y2 := (y + d[1]*r2 + n) % n
				diff2 := heightBuf[y2*n+x2] - hc
				if diff2 > 0 {
					occ += diff2 * 0.45
				}
			}
			occ /= float64(len(dirs))
			ao := tcrgrClamp01(aoBiasBuf[idx] * (1.0 - math.Min(0.55, occ*1.65)))
			ao = math.Max(0.15, ao)
			sumAO += ao
			img.SetGray(x, y, color.Gray{Y: tcrgrFloatToU8(ao)})
		}
	}
	return img, sumAO / float64(n*n)
}

func tcrgrMeasureSeamDiff(albedo *image.NRGBA, heightBuf []float64, n int) float64 {
	var lrSum, tbSum float64
	for y := 0; y < n; y++ {
		offL := albedo.PixOffset(0, y)
		offR := albedo.PixOffset(n-1, y)
		dr := math.Abs(float64(albedo.Pix[offL+0])-float64(albedo.Pix[offR+0])) / 255.0
		dg := math.Abs(float64(albedo.Pix[offL+1])-float64(albedo.Pix[offR+1])) / 255.0
		db := math.Abs(float64(albedo.Pix[offL+2])-float64(albedo.Pix[offR+2])) / 255.0
		dh := math.Abs(heightBuf[y*n+0] - heightBuf[y*n+(n-1)])
		lrSum += (dr+dg+db)/3.0*0.5 + dh*0.5
	}
	for x := 0; x < n; x++ {
		offT := albedo.PixOffset(x, 0)
		offB := albedo.PixOffset(x, n-1)
		dr := math.Abs(float64(albedo.Pix[offT+0])-float64(albedo.Pix[offB+0])) / 255.0
		dg := math.Abs(float64(albedo.Pix[offT+1])-float64(albedo.Pix[offB+1])) / 255.0
		db := math.Abs(float64(albedo.Pix[offT+2])-float64(albedo.Pix[offB+2])) / 255.0
		dh := math.Abs(heightBuf[0*n+x] - heightBuf[(n-1)*n+x])
		tbSum += (dr+dg+db)/3.0*0.5 + dh*0.5
	}
	return 0.5 * (lrSum/float64(n) + tbSum/float64(n))
}

// --- Periodic procedural noise primitives ---

func tcrgrSplitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

func tcrgrHash1D(i uint64, seed uint64) float64 {
	h := tcrgrSplitMix64(i ^ seed)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcrgrHash2D(ix, iy int, seed uint64) float64 {
	x := uint64(int64(ix)) * 0x9E3779B97F4A7C15
	y := uint64(int64(iy)) * 0xBF58476D1CE4E5B9
	h := tcrgrSplitMix64(x ^ (y << 1) ^ seed)
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcrgrPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	// Quintic fade for C2 smoothness.
	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	v00 := tcrgrHash2D(ix0, iy0, seed)
	v10 := tcrgrHash2D(ix1, iy0, seed)
	v01 := tcrgrHash2D(ix0, iy1, seed)
	v11 := tcrgrHash2D(ix1, iy1, seed)

	a := v00 + (v10-v00)*sx
	b := v01 + (v11-v01)*sx
	return a + (b-a)*sy
}

func tcrgrPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var (
		sum  float64
		amp  = 0.5
		norm float64
	)
	cx, cy := px, py
	for o := 0; o < octaves; o++ {
		sum += amp * tcrgrPeriodicValueNoise(u, v, cx, cy, seed+uint64(o)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		cx *= 2
		cy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tcrgrPeriodicVoronoi(u, v float64, px, py int, seed uint64) (float64, float64, float64) {
	fx := u * float64(px)
	fy := v * float64(py)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	f1 := 1e9
	f2 := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		ny := cy + dy
		wy := ((ny % py) + py) % py
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			wx := ((nx % px) + px) % px

			jx := tcrgrHash2D(wx, wy, seed^0xA5A5A5A5)
			jy := tcrgrHash2D(wx, wy, seed^0x5A5A5A5A)
			pxPos := float64(nx) + 0.12 + 0.76*jx
			pyPos := float64(ny) + 0.12 + 0.76*jy
			d := math.Hypot(fx-pxPos, fy-pyPos)
			if d < f1 {
				f2 = f1
				f1 = d
				bestID = tcrgrHash2D(wx, wy, seed^0xC3C3C3C3)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, bestID
}

// --- Math & color helpers ---

func tcrgrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrgrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrgrSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrgrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcrgrWrapDist(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 0.5 {
		d = 1.0 - d
	}
	return d
}

func tcrgrLerpRGB(a, b tcrgrRGB, t float64) tcrgrRGB {
	return tcrgrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrgrAddScalarRGB(c tcrgrRGB, d float64) tcrgrRGB {
	return tcrgrRGB{
		r: tcrgrClamp01(c.r + d),
		g: tcrgrClamp01(c.g + d),
		b: tcrgrClamp01(c.b + d),
	}
}

func tcrgrScaleRGB(c tcrgrRGB, s float64) tcrgrRGB {
	return tcrgrRGB{
		r: tcrgrClamp01(c.r * s),
		g: tcrgrClamp01(c.g * s),
		b: tcrgrClamp01(c.b * s),
	}
}

func tcrgrFloatToU8(v float64) uint8 {
	v = tcrgrClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tcrgrRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
