package clitintmask

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
)

const (
	ttrztDefaultSize   = 512
	ttrztMinSize       = 16
	ttrztMaxSize       = 4096
	ttrztDefaultStyle  = "venetian"
	ttrztDefaultRepeat = 2
	ttrztMinRepeat     = 1
	ttrztMaxRepeat     = 16
	ttrztDefaultWear   = 0.15
	ttrztMinWear       = 0.0
	ttrztMaxWear       = 1.0
	ttrztDefaultSeed   = int64(1)
	ttrztMaxChipPlanes = 6
)

// texterrazzotileCommand returns the kiln texterrazzotile subcommand definition.
func TexterrazzotileCommand() *cliassemble2.Command {
	return &cliassemble2.Command{
		Name:    "texterrazzotile",
		Summary: "Synthesize seamless procedural polished Venetian, modern, and dark basalt-brass terrazzo tile PBR texture maps",
		Define:  ttrztDefine,
	}
}

type TtrztOptions struct {
	OutDir  string
	Style   string
	Size    int
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB ttrztRGB
	Wear    float64
	Seed    int64
}

type TtrztReport struct {
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	ChipCoverage     float64 `json:"chipCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type TtrztResult struct {
	clicore.JSONResult
	TtrztReport
}

type ttrztRGB struct {
	R, G, B float64 `json:"-" yaml:"-" xml:"-"`
}

type ttrztChipSwatch struct {
	color     ttrztRGB
	veinColor ttrztRGB
	roughness float64
	heightAdd float64
	weight    float64
	isBrass   bool
}

type ttrztStyleConfig struct {
	name             string
	matrixLight      ttrztRGB
	matrixDark       ttrztRGB
	matrixRoughness  float64
	matrixSpeckle    float64
	dividerColor     ttrztRGB
	dividerRoughness float64
	dividerWidth     float64
	dividerIsBrass   bool
	normalStrength   float64
	aoStrength       float64
	swatches         []ttrztChipSwatch
}

type ttrztChip struct {
	active      bool
	cx, cy      float64
	boundR      float64
	planeCount  int
	nx          [ttrztMaxChipPlanes]float64
	ny          [ttrztMaxChipPlanes]float64
	dist        [ttrztMaxChipPlanes]float64
	color       ttrztRGB
	veinColor   ttrztRGB
	veinAngle   float64
	veinFreq    float64
	veinPhase   float64
	veinAmt     float64
	roughness   float64
	heightAdd   float64
	tiltX       float64
	tiltY       float64
	isBrass     bool
	swatchIndex int
}

type ttrztChipLayer struct {
	gridN int
	chips []ttrztChip
}

type ttrztMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	Height           *image.NRGBA `json:"-" yaml:"-" xml:"-"`
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	chipCoverage     float64
	seamlessEdgeDiff float64
}

func ttrztDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		size     int
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&styleStr, "style", ttrztDefaultStyle, "terrazzo material `style` (venetian, modern, basalt)")
	fs.IntVar(&size, "size", ttrztDefaultSize, fmt.Sprintf("square texture resolution in `pixels` (%d..%d)", ttrztMinSize, ttrztMaxSize))
	fs.IntVar(&repeat, "repeat", ttrztDefaultRepeat, fmt.Sprintf("tile bay `repeat` count per axis (%d..%d)", ttrztMinRepeat, ttrztMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for binder tint")
	fs.Float64Var(&wear, "wear", ttrztDefaultWear, fmt.Sprintf("surface scuffing, micro-pitting, and matte `wear` intensity (%g..%g)", ttrztMinWear, ttrztMaxWear))
	fs.Int64Var(&seed, "seed", ttrztDefaultSeed, "deterministic integer `seed` for aggregate chip scatter and noise")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("gen tex terrazzotile takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clicore.Usagef("gen tex terrazzotile requires -o <directory>")
		}

		style, err := ttrztParseStyle(styleStr)
		if err != nil {
			return clicore.Usagef("-style: %v", err)
		}
		if err := ttrztCheckIntRange("size", size, ttrztMinSize, ttrztMaxSize); err != nil {
			return err
		}
		if err := ttrztCheckIntRange("repeat", repeat, ttrztMinRepeat, ttrztMaxRepeat); err != nil {
			return err
		}
		if err := ttrztCheckFloatRange("wear", wear, ttrztMinWear, ttrztMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		var hasTint bool
		var tintRGB ttrztRGB
		if tintHex != "" {
			parsed, err := ttrztParseHexColor(tintHex)
			if err != nil {
				return clicore.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
		}

		opts := TtrztOptions{
			OutDir:  outDir,
			Style:   style,
			Size:    size,
			Repeat:  repeat,
			TintHex: tintHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		report, err := ttrztGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := TtrztResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "texterrazzotile"},
			TtrztReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, chips=%.3f, rough=%.3f, ao=%.3f, seam=%.4f)\n",
				report.OutDir, report.Size, report.Size, report.Style, report.Repeat,
				report.Wear, report.Seed, report.ChipCoverage, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func ttrztParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "venetian", "modern", "basalt":
		return strings.ToLower(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("expected venetian, modern, or basalt, got %q", s)
	}
}

func ttrztCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clicore.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttrztCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clicore.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttrztParseHexColor(s string) (ttrztRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return ttrztRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return ttrztRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return ttrztRGB{
		R: float64((v>>16)&0xFF) / 255.0,
		G: float64((v>>8)&0xFF) / 255.0,
		B: float64(v&0xFF) / 255.0,
	}, nil
}

func ttrztStylePreset(style string) ttrztStyleConfig {
	switch style {
	case "modern":
		return ttrztStyleConfig{
			name:             "modern",
			matrixLight:      ttrztRGB{0.87, 0.88, 0.89},
			matrixDark:       ttrztRGB{0.78, 0.80, 0.82},
			matrixRoughness:  0.34,
			matrixSpeckle:    0.035,
			dividerColor:     ttrztRGB{0.78, 0.64, 0.34},
			dividerRoughness: 0.18,
			dividerWidth:     0.011,
			dividerIsBrass:   true,
			normalStrength:   3.2,
			aoStrength:       1.35,
			swatches: []ttrztChipSwatch{
				{color: ttrztRGB{0.79, 0.37, 0.25}, veinColor: ttrztRGB{0.90, 0.54, 0.41}, roughness: 0.16, heightAdd: 0.14, weight: 0.24}, // terracotta
				{color: ttrztRGB{0.48, 0.60, 0.51}, veinColor: ttrztRGB{0.64, 0.74, 0.66}, roughness: 0.17, heightAdd: 0.13, weight: 0.24}, // sage
				{color: ttrztRGB{0.21, 0.24, 0.27}, veinColor: ttrztRGB{0.34, 0.38, 0.42}, roughness: 0.14, heightAdd: 0.16, weight: 0.22}, // charcoal
				{color: ttrztRGB{0.95, 0.95, 0.94}, veinColor: ttrztRGB{0.85, 0.86, 0.88}, roughness: 0.12, heightAdd: 0.15, weight: 0.20}, // white marble
				{color: ttrztRGB{0.85, 0.66, 0.60}, veinColor: ttrztRGB{0.93, 0.79, 0.74}, roughness: 0.17, heightAdd: 0.12, weight: 0.10}, // pastel blush
			},
		}
	case "basalt":
		return ttrztStyleConfig{
			name:             "basalt",
			matrixLight:      ttrztRGB{0.16, 0.17, 0.19},
			matrixDark:       ttrztRGB{0.10, 0.11, 0.13},
			matrixRoughness:  0.30,
			matrixSpeckle:    0.030,
			dividerColor:     ttrztRGB{0.76, 0.61, 0.31},
			dividerRoughness: 0.16,
			dividerWidth:     0.010,
			dividerIsBrass:   true,
			normalStrength:   3.4,
			aoStrength:       1.45,
			swatches: []ttrztChipSwatch{
				{color: ttrztRGB{0.84, 0.83, 0.79}, veinColor: ttrztRGB{0.94, 0.93, 0.90}, roughness: 0.12, heightAdd: 0.17, weight: 0.30},                // pale quartz
				{color: ttrztRGB{0.71, 0.62, 0.50}, veinColor: ttrztRGB{0.83, 0.75, 0.63}, roughness: 0.18, heightAdd: 0.14, weight: 0.26},                // warm travertine
				{color: ttrztRGB{0.80, 0.64, 0.30}, veinColor: ttrztRGB{0.93, 0.80, 0.46}, roughness: 0.13, heightAdd: 0.18, weight: 0.18, isBrass: true}, // gold/brass shards
				{color: ttrztRGB{0.30, 0.33, 0.37}, veinColor: ttrztRGB{0.44, 0.47, 0.52}, roughness: 0.16, heightAdd: 0.13, weight: 0.26},                // dark slate/basalt chip
			},
		}
	default: // venetian
		return ttrztStyleConfig{
			name:             "venetian",
			matrixLight:      ttrztRGB{0.91, 0.88, 0.81},
			matrixDark:       ttrztRGB{0.83, 0.78, 0.70},
			matrixRoughness:  0.36,
			matrixSpeckle:    0.042,
			dividerColor:     ttrztRGB{0.64, 0.59, 0.52},
			dividerRoughness: 0.55,
			dividerWidth:     0.009,
			dividerIsBrass:   false,
			normalStrength:   3.5,
			aoStrength:       1.40,
			swatches: []ttrztChipSwatch{
				{color: ttrztRGB{0.63, 0.31, 0.20}, veinColor: ttrztRGB{0.79, 0.48, 0.34}, roughness: 0.14, heightAdd: 0.16, weight: 0.26}, // sienna marble
				{color: ttrztRGB{0.79, 0.59, 0.29}, veinColor: ttrztRGB{0.90, 0.74, 0.45}, roughness: 0.15, heightAdd: 0.15, weight: 0.24}, // ochre marble
				{color: ttrztRGB{0.94, 0.90, 0.82}, veinColor: ttrztRGB{0.83, 0.78, 0.69}, roughness: 0.12, heightAdd: 0.15, weight: 0.26}, // cream marble
				{color: ttrztRGB{0.36, 0.40, 0.45}, veinColor: ttrztRGB{0.54, 0.58, 0.63}, roughness: 0.13, heightAdd: 0.17, weight: 0.24}, // slate marble
			},
		}
	}
}

func ttrztGenerateFiles(opts TtrztOptions) (TtrztReport, error) {
	maps := TtrztSynthesize(opts)

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return TtrztReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughnessPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.Height},
	}
	for _, f := range files {
		if err := ttrztWritePNG(f.path, f.img); err != nil {
			return TtrztReport{}, err
		}
	}

	return TtrztReport{
		OutDir:           opts.OutDir,
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughnessPath,
		AO:               aoPath,
		Height:           heightPath,
		Size:             opts.Size,
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.TintHex,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    ttrztRound4(maps.meanLuminance),
		MeanRoughness:    ttrztRound4(maps.meanRoughness),
		MeanAO:           ttrztRound4(maps.meanAO),
		MeanHeight:       ttrztRound4(maps.meanHeight),
		ChipCoverage:     ttrztRound4(maps.chipCoverage),
		SeamlessEdgeDiff: ttrztRound4(maps.seamlessEdgeDiff),
	}, nil
}

func ttrztWritePNG(path string, img *image.NRGBA) error {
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

func TtrztSynthesize(opts TtrztOptions) ttrztMaps {
	cfg := ttrztStylePreset(opts.Style)
	if opts.HasTint {
		cfg.matrixLight = ttrztMixRGB(cfg.matrixLight, opts.TintRGB, 0.55)
		cfg.matrixDark = ttrztMixRGB(cfg.matrixDark, ttrztScaleRGB(opts.TintRGB, 0.80), 0.55)
	}

	n := opts.Size
	repeat := opts.Repeat
	seed := uint64(opts.Seed) ^ 0x9E3779B97F4A7C15

	// Build three toroidal multi-scale angular aggregate chip layers:
	// large primary marble chunks, medium shards, and fine filler flecks.
	layers := [3]ttrztChipLayer{
		ttrztBuildChipLayer(repeat*5, 0.52, 0.20, 0.34, seed^0x11A3B5C7, cfg.swatches, 0),
		ttrztBuildChipLayer(repeat*9, 0.56, 0.16, 0.28, seed^0x22D4E6F8, cfg.swatches, 1),
		ttrztBuildChipLayer(repeat*16, 0.50, 0.12, 0.22, seed^0x33F5A7B9, cfg.swatches, 2),
	}

	heightBuf := make([]float64, n*n)
	roughBuf := make([]float64, n*n)
	aoExtraBuf := make([]float64, n*n)
	albedoBuf := make([]ttrztRGB, n*n)

	var sumLum, sumRough, sumHeight float64
	var chipHits int

	invN := 1.0 / float64(n)
	repF := float64(repeat)

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			// Cement / resin binder matrix base with periodic multi-octave clouds and fine sand speckle.
			cloud := ttrztFBM(u, v, repeat*3, 4, seed^0x44123456)
			fineGrain := ttrztValueNoise(u, v, repeat*24, seed^0x55789ABC)
			microSand := ttrztValueNoise(u, v, repeat*48, seed^0x66DEF012)

			baseCol := ttrztMixRGB(cfg.matrixDark, cfg.matrixLight, cloud)
			speck := (fineGrain - 0.5) * cfg.matrixSpeckle
			baseCol = ttrztAddScalarRGB(baseCol, speck+(microSand-0.5)*0.025)

			hVal := 0.46 + (cloud-0.5)*0.04 + (fineGrain-0.5)*0.03 + (microSand-0.5)*0.015
			rVal := cfg.matrixRoughness + (cloud-0.5)*0.08 + (fineGrain-0.5)*0.05
			aoMask := 1.0

			// Evaluate angular aggregate chip layers from fine to large so larger slabs sit prominently.
			hitChip := false
			for li := len(layers) - 1; li >= 0; li-- {
				chip, sdf, localX, localY := ttrztEvalChipLayer(&layers[li], u, v)
				if chip == nil {
					continue
				}
				// sdf <= 0 inside polygon; small positive band forms the ground edge transition.
				edgeWidth := 0.045
				if sdf < edgeWidth {
					if sdf <= 0 {
						hitChip = true
						// Internal marble veining or subtle brushed grain in chip-local coordinates (toroidally continuous).
						rotU := localX*math.Cos(chip.veinAngle) - localY*math.Sin(chip.veinAngle)
						rotV := localX*math.Sin(chip.veinAngle) + localY*math.Cos(chip.veinAngle)
						warp := ttrztFBM(u, v, repeat*6, 2, seed^0x77112233)
						veinWave := 0.5 + 0.5*math.Sin((rotU*chip.veinFreq*0.35+warp*1.8)*2*math.Pi+chip.veinPhase)
						veinWave = math.Pow(veinWave, 3.0)
						chipCol := ttrztMixRGB(chip.color, chip.veinColor, veinWave*chip.veinAmt)
						if chip.isBrass {
							brush := ttrztValueNoise(rotU*0.5, rotV*4.0, 4, seed^0x88445566)
							chipCol = ttrztAddScalarRGB(chipCol, (brush-0.5)*0.07)
						}

						// Subtle anti-aliased edge blend at the chip boundary.
						insideT := ttrztSmoothstep(0.0, -0.04, sdf)
						baseCol = ttrztMixRGB(baseCol, chipCol, insideT)

						// Polished stone chips sit slightly proud and are smoother than cement binder.
						chipH := 0.54 + chip.heightAdd + (rotU*chip.tiltX+rotV*chip.tiltY)*0.015
						hVal = ttrztLerp(hVal, chipH, insideT)
						rVal = ttrztLerp(rVal, chip.roughness+(1.0-veinWave)*0.03, insideT)

						// Micro-crevice right on the perimeter from diamond grinding.
						rim := math.Exp(-math.Pow(sdf/0.025, 2.0))
						hVal -= rim * 0.035
						aoMask = math.Min(aoMask, 1.0-rim*0.16)
						rVal += rim * 0.12
					} else {
						// Outer micro-grout lip just outside the chip edge.
						outerRim := 1.0 - ttrztSmoothstep(0.0, edgeWidth, sdf)
						hVal -= outerRim * 0.028
						aoMask = math.Min(aoMask, 1.0-outerRim*0.14)
						rVal += outerRim * 0.08
					}
				}
			}

			if hitChip {
				chipHits++
			}

			// Tile bay divider strips / expansion joints at repeat boundaries.
			tu := math.Mod(u*repF, 1.0)
			tv := math.Mod(v*repF, 1.0)
			distEdgeU := math.Min(tu, 1.0-tu)
			distEdgeV := math.Min(tv, 1.0-tv)
			distEdge := math.Min(distEdgeU, distEdgeV)

			halfW := cfg.dividerWidth * 0.5
			bevelW := halfW * 2.2
			if distEdge < bevelW {
				if distEdge < halfW {
					stripT := 1.0 - ttrztSmoothstep(halfW*0.65, halfW, distEdge)
					stripCol := cfg.dividerColor
					if cfg.dividerIsBrass {
						// Directional brushed sheen along the brass divider strip.
						along := u
						if distEdgeU < distEdgeV {
							along = v
						}
						brush := ttrztValueNoise(along, 0.25, repeat*32, seed^0x99AABBCC)
						stripCol = ttrztAddScalarRGB(stripCol, (brush-0.5)*0.08)
						baseCol = ttrztMixRGB(baseCol, stripCol, stripT)
						hVal = ttrztLerp(hVal, 0.58, stripT)
						rVal = ttrztLerp(rVal, cfg.dividerRoughness+(brush-0.5)*0.04, stripT)
						aoMask = math.Min(aoMask, 1.0-0.08*(1.0-stripT))
					} else {
						// Recessed cement expansion joint for Venetian slabs.
						baseCol = ttrztMixRGB(baseCol, stripCol, stripT*0.85)
						hVal = ttrztLerp(hVal, 0.26, stripT)
						rVal = ttrztLerp(rVal, cfg.dividerRoughness, stripT)
						aoMask = math.Min(aoMask, 1.0-0.38*stripT)
					}
				} else {
					// Narrow chamfered groove flanking the divider strip.
					grooveT := 1.0 - ttrztSmoothstep(halfW, bevelW, distEdge)
					hVal -= grooveT * 0.06
					aoMask = math.Min(aoMask, 1.0-grooveT*0.24)
					rVal += grooveT * 0.14
				}
			}

			// Surface wear: foot-traffic matte scuff patches, fine micro-scratches, and pitting.
			if opts.Wear > 0 {
				w := opts.Wear
				scuffMacro := ttrztFBM(u, v, repeat*2, 3, seed^0xAA11BB22)
				scuffMask := ttrztSmoothstep(0.58-0.35*w, 0.86-0.20*w, scuffMacro) * w

				// Fine directional floor scuffs (integer lattice shears preserve exact tiling).
				sc1 := ttrztValueNoise(u+v, v*12.0, repeat*6, seed^0xBB22CC33)
				sc2 := ttrztValueNoise(u*12.0, v-u, repeat*6, seed^0xCC33DD44)
				scratch := math.Max(ttrztSmoothstep(0.84, 0.96, sc1), ttrztSmoothstep(0.85, 0.97, sc2)) * w

				// Micro-pitting in binder.
				pitNoise := ttrztValueNoise(u, v, repeat*36, seed^0xDD44EE55)
				pit := ttrztSmoothstep(0.88-0.12*w, 0.97, pitNoise) * w
				if hitChip {
					pit *= 0.35 // Stone resists pitting better than cement.
				}

				// Dust/grime slightly dulls albedo and raises roughness.
				dustCol := ttrztRGB{0.52, 0.50, 0.47}
				baseCol = ttrztMixRGB(baseCol, dustCol, scuffMask*0.18+scratch*0.08)
				baseCol = ttrztScaleRGB(baseCol, 1.0-pit*0.28)
				rVal += scuffMask*0.34 + scratch*0.22 + pit*0.25
				hVal -= scratch*0.04 + pit*0.14
				aoMask = math.Min(aoMask, 1.0-pit*0.32-scratch*0.08)
			}

			baseCol = ttrztClampRGB(baseCol)
			hVal = ttrztClamp01(hVal)
			rVal = ttrztClamp01(rVal)
			aoMask = ttrztClamp01(aoMask)

			albedoBuf[idx] = baseCol
			heightBuf[idx] = hVal
			roughBuf[idx] = rVal
			aoExtraBuf[idx] = aoMask

			sumLum += 0.2126*baseCol.R + 0.7152*baseCol.G + 0.0722*baseCol.B
			sumRough += rVal
			sumHeight += hVal
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	aoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	heightImg := image.NewNRGBA(image.Rect(0, 0, n, n))

	var sumAO float64
	normScale := cfg.normalStrength * (float64(n) / 512.0)
	if normScale < 1.2 {
		normScale = 1.2
	}

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x
			off := albedoImg.PixOffset(x, y)

			// Albedo
			c := albedoBuf[idx]
			albedoImg.Pix[off+0] = ttrztToByte(c.R)
			albedoImg.Pix[off+1] = ttrztToByte(c.G)
			albedoImg.Pix[off+2] = ttrztToByte(c.B)
			albedoImg.Pix[off+3] = 255

			// Height
			hb := ttrztToByte(heightBuf[idx])
			heightImg.Pix[off+0] = hb
			heightImg.Pix[off+1] = hb
			heightImg.Pix[off+2] = hb
			heightImg.Pix[off+3] = 255

			// Roughness
			rb := ttrztToByte(roughBuf[idx])
			roughImg.Pix[off+0] = rb
			roughImg.Pix[off+1] = rb
			roughImg.Pix[off+2] = rb
			roughImg.Pix[off+3] = 255

			// Tangent-space normal via toroidal Sobel gradient on heightBuf.
			tl := heightBuf[ym*n+xm]
			tc := heightBuf[ym*n+x]
			tr := heightBuf[ym*n+xp]
			ml := heightBuf[y*n+xm]
			mc := heightBuf[idx]
			mr := heightBuf[y*n+xp]
			bl := heightBuf[yp*n+xm]
			bc := heightBuf[yp*n+x]
			br := heightBuf[yp*n+xp]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25

			nx := -dx * normScale
			ny := -dy * normScale
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.Pix[off+0] = ttrztToByte(nx*0.5 + 0.5)
			normalImg.Pix[off+1] = ttrztToByte(ny*0.5 + 0.5)
			normalImg.Pix[off+2] = ttrztToByte(nz*0.5 + 0.5)
			normalImg.Pix[off+3] = 255

			// Cavity-based ambient occlusion combined with analytical seam/edge occlusion.
			localMean := (tl + tc + tr + ml + mr + bl + bc + br) * 0.125
			cavity := math.Max(0, localMean-mc)
			aoVal := ttrztClamp01(aoExtraBuf[idx] - cavity*cfg.aoStrength*2.4)
			sumAO += aoVal
			ab := ttrztToByte(aoVal)
			aoImg.Pix[off+0] = ab
			aoImg.Pix[off+1] = ab
			aoImg.Pix[off+2] = ab
			aoImg.Pix[off+3] = 255
		}
	}

	totalPix := float64(n * n)
	seamDiff := ttrztMeasureSeamDiff(albedoImg)

	return ttrztMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		Height:           heightImg,
		meanLuminance:    sumLum / totalPix,
		meanRoughness:    sumRough / totalPix,
		meanAO:           sumAO / totalPix,
		meanHeight:       sumHeight / totalPix,
		chipCoverage:     float64(chipHits) / totalPix,
		seamlessEdgeDiff: seamDiff,
	}
}

func ttrztBuildChipLayer(gridN int, fillProb, minRadius, maxRadius float64, seed uint64, swatches []ttrztChipSwatch, layerID int) ttrztChipLayer {
	chips := make([]ttrztChip, gridN*gridN)
	var totalWeight float64
	for _, s := range swatches {
		totalWeight += s.weight
	}

	for cy := 0; cy < gridN; cy++ {
		for cx := 0; cx < gridN; cx++ {
			h0 := ttrztHash3(uint64(cx), uint64(cy), seed^uint64(layerID*0x9E37))
			if ttrztHashFloat(h0) > fillProb {
				continue
			}

			var chip ttrztChip
			chip.active = true
			chip.cx = float64(cx) + 0.18 + 0.64*ttrztHashFloat(ttrztSplitMix64(h0+1))
			chip.cy = float64(cy) + 0.18 + 0.64*ttrztHashFloat(ttrztSplitMix64(h0+2))

			// Pick swatch by weighted probability.
			pick := ttrztHashFloat(ttrztSplitMix64(h0+3)) * totalWeight
			swatchIdx := len(swatches) - 1
			acc := 0.0
			for i, sw := range swatches {
				acc += sw.weight
				if pick <= acc {
					swatchIdx = i
					break
				}
			}
			sw := swatches[swatchIdx]
			chip.swatchIndex = swatchIdx
			chip.isBrass = sw.isBrass

			// Per-chip color jitter for natural mineral variation.
			jLum := (ttrztHashFloat(ttrztSplitMix64(h0+4)) - 0.5) * 0.12
			jWarm := (ttrztHashFloat(ttrztSplitMix64(h0+5)) - 0.5) * 0.04
			chip.color = ttrztClampRGB(ttrztRGB{
				R: sw.color.R + jLum + jWarm,
				G: sw.color.G + jLum,
				B: sw.color.B + jLum - jWarm,
			})
			chip.veinColor = ttrztClampRGB(ttrztAddScalarRGB(sw.veinColor, jLum*0.7))
			chip.veinAngle = ttrztHashFloat(ttrztSplitMix64(h0+6)) * math.Pi * 2.0
			chip.veinFreq = 6.0 + 10.0*ttrztHashFloat(ttrztSplitMix64(h0+7))
			chip.veinPhase = ttrztHashFloat(ttrztSplitMix64(h0+8)) * math.Pi * 2.0
			chip.veinAmt = 0.25 + 0.45*ttrztHashFloat(ttrztSplitMix64(h0+9))
			chip.roughness = ttrztClamp01(sw.roughness + (ttrztHashFloat(ttrztSplitMix64(h0+10))-0.5)*0.05)
			chip.heightAdd = sw.heightAdd + (ttrztHashFloat(ttrztSplitMix64(h0+11))-0.5)*0.04
			chip.tiltX = (ttrztHashFloat(ttrztSplitMix64(h0+12)) - 0.5) * 2.0
			chip.tiltY = (ttrztHashFloat(ttrztSplitMix64(h0+13)) - 0.5) * 2.0

			// Build an angular 5- or 6-sided convex stone shard from half-planes.
			planes := 5
			if (ttrztSplitMix64(h0+14) & 1) == 1 {
				planes = 6
			}
			chip.planeCount = planes
			baseAngle := ttrztHashFloat(ttrztSplitMix64(h0+15)) * math.Pi * 2.0
			baseR := minRadius + (maxRadius-minRadius)*ttrztHashFloat(ttrztSplitMix64(h0+16))
			aspect := 0.65 + 0.70*ttrztHashFloat(ttrztSplitMix64(h0+17))

			maxD := 0.0
			for p := 0; p < planes; p++ {
				jitter := (ttrztHashFloat(ttrztSplitMix64(h0+20+uint64(p))) - 0.5) * (math.Pi / float64(planes)) * 0.75
				ang := baseAngle + float64(p)*(2.0*math.Pi/float64(planes)) + jitter
				nx := math.Cos(ang)
				ny := math.Sin(ang)
				// Elongate along baseAngle to create authentic shard aspect ratios.
				localCos := math.Cos(ang - baseAngle)
				scaleAxis := 1.0 + (aspect-1.0)*localCos*localCos
				d := baseR * scaleAxis * (0.72 + 0.45*ttrztHashFloat(ttrztSplitMix64(h0+30+uint64(p))))
				chip.nx[p] = nx
				chip.ny[p] = ny
				chip.dist[p] = d
				if d > maxD {
					maxD = d
				}
			}
			chip.boundR = maxD * 1.45
			chips[cy*gridN+cx] = chip
		}
	}

	return ttrztChipLayer{
		gridN: gridN,
		chips: chips,
	}
}

func ttrztEvalChipLayer(layer *ttrztChipLayer, u, v float64) (*ttrztChip, float64, float64, float64) {
	gn := layer.gridN
	gnF := float64(gn)
	gx := u * gnF
	gy := v * gnF
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))

	var bestChip *ttrztChip
	bestSDF := 1e9
	var bestDX, bestDY float64

	for oy := -1; oy <= 1; oy++ {
		ny := iy + oy
		wy := ((ny % gn) + gn) % gn
		shiftY := float64(ny - wy)
		for ox := -1; ox <= 1; ox++ {
			nx := ix + ox
			wx := ((nx % gn) + gn) % gn
			chip := &layer.chips[wy*gn+wx]
			if !chip.active {
				continue
			}
			shiftX := float64(nx - wx)
			dx := gx - (chip.cx + shiftX)
			dy := gy - (chip.cy + shiftY)
			if dx*dx+dy*dy > chip.boundR*chip.boundR {
				continue
			}

			sdf := -1e9
			for p := 0; p < chip.planeCount; p++ {
				d := dx*chip.nx[p] + dy*chip.ny[p] - chip.dist[p]
				if d > sdf {
					sdf = d
				}
			}
			if sdf < bestSDF {
				bestSDF = sdf
				bestChip = chip
				bestDX = dx
				bestDY = dy
			}
		}
	}
	return bestChip, bestSDF, bestDX, bestDY
}

func ttrztFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	period := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * ttrztValueNoise(u, v, period, seed^uint64(o*0x9E3779B9))
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func ttrztValueNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pF := float64(period)
	x := u * pF
	y := v * pF
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := ((x0 % period) + period) % period
	iy0 := ((y0 % period) + period) % period
	ix1 := (ix0 + 1) % period
	iy1 := (iy0 + 1) % period

	n00 := ttrztHashFloat(ttrztHash3(uint64(ix0), uint64(iy0), seed))
	n10 := ttrztHashFloat(ttrztHash3(uint64(ix1), uint64(iy0), seed))
	n01 := ttrztHashFloat(ttrztHash3(uint64(ix0), uint64(iy1), seed))
	n11 := ttrztHashFloat(ttrztHash3(uint64(ix1), uint64(iy1), seed))

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func ttrztSplitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

func ttrztHash3(x, y, seed uint64) uint64 {
	h := seed ^ (x * 0x9E3779B185EBCA87) ^ (y * 0xC2B2AE3D27D4EB4F)
	return ttrztSplitMix64(h)
}

func ttrztHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func ttrztSmoothstep(e0, e1, x float64) float64 {
	if e0 == e1 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := ttrztClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func ttrztLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ttrztClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ttrztMixRGB(a, b ttrztRGB, t float64) ttrztRGB {
	return ttrztRGB{
		R: a.R + (b.R-a.R)*t,
		G: a.G + (b.G-a.G)*t,
		B: a.B + (b.B-a.B)*t,
	}
}

func ttrztAddScalarRGB(a ttrztRGB, s float64) ttrztRGB {
	return ttrztRGB{R: a.R + s, G: a.G + s, B: a.B + s}
}

func ttrztScaleRGB(a ttrztRGB, s float64) ttrztRGB {
	return ttrztRGB{R: a.R * s, G: a.G * s, B: a.B * s}
}

func ttrztClampRGB(a ttrztRGB) ttrztRGB {
	return ttrztRGB{
		R: ttrztClamp01(a.R),
		G: ttrztClamp01(a.G),
		B: ttrztClamp01(a.B),
	}
}

func ttrztToByte(v float64) uint8 {
	v = ttrztClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func ttrztRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func ttrztMeasureSeamDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[o0+c])-float64(img.Pix[o1+c])) / 255.0
		}
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[o0+c])-float64(img.Pix[o1+c])) / 255.0
		}
	}
	return sum / float64((w+h)*3)
}
