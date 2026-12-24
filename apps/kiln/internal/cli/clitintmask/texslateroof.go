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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

const (
	tsltrDefaultStyle  = "rectangular"
	tsltrDefaultSize   = 512
	tsltrMinSize       = 16
	tsltrMaxSize       = 4096
	tsltrDefaultRepeat = 4
	tsltrMinRepeat     = 1
	tsltrMaxRepeat     = 32
	tsltrDefaultWear   = 0.35
	tsltrMinWear       = 0.0
	tsltrMaxWear       = 1.0
	tsltrDefaultSeed   = int64(42)
)

func TexslateroofCommand() *cliassemble2.Command {
	return &cliassemble2.Command{
		Name:    "texslateroof",
		Summary: "Synthesize seamless procedural overlapping slate roof shingle PBR maps (rectangular Welsh slate, scalloped fish-scale, and weathered mossy slate)",
		Define:  tsltrDefine,
	}
}

type TsltrOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type TsltrReport struct {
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
	MossFraction     float64 `json:"mossFraction"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type TsltrResult struct {
	clicore.JSONResult
	TsltrReport
}

type tsltrRGB struct {
	R, G, B float64 `json:"-" yaml:"-" xml:"-"`
}

type tsltrMaps struct {
	width     int
	height    int
	Albedo    *image.NRGBA `json:"-" yaml:"-" xml:"-"`
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	HeightImg *image.NRGBA `json:"-" yaml:"-" xml:"-"`
	Report    TsltrReport  `json:"-" yaml:"-" xml:"-"`
}

type tsltrShingleHit struct {
	covered    bool
	courseIdx  int
	colIdx     int
	tileHash   uint64
	lu         float64 // local horizontal coordinate inside tile [0, 1]
	lv         float64 // local vertical coordinate along exposed tile [0, ~1.25]
	normV      float64 // normalized vertical position from top (0) to bottom lip (1)
	edgeDist   float64 // distance to nearest side or bottom edge
	bottomDist float64 // distance to bottom lip edge
	sideDist   float64 // distance to nearest side joint edge
	chipMask   float64 // 0..1 corner/edge chip depression
	lapShadow  float64 // 0..1 contact shadow cast by overlapping upper course
	jointDepth float64 // 0..1 depth inside side joint recess
}

func tsltrDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tsltrDefaultStyle, "slate roof shingle `style` (rectangular, scalloped, mossy)")
	size := clikit.SizeVar(fs, tsltrDefaultSize, tsltrMinSize, tsltrMaxSize)
	fs.IntVar(&repeat, "repeat", tsltrDefaultRepeat, fmt.Sprintf("shingle column `repeat` count per tile (%d..%d)", tsltrMinRepeat, tsltrMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional slate base tint `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", tsltrDefaultWear, fmt.Sprintf("weathering, chipping, and moss/lichen `wear` intensity (%g..%g)", tsltrMinWear, tsltrMaxWear))
	fs.Int64Var(&seed, "seed", tsltrDefaultSeed, "deterministic integer `seed` for tile variation and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("gen tex slateroof takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clicore.Usagef("gen tex slateroof requires -o <directory>")
		}

		style, err := tsltrParseStyle(styleStr)
		if err != nil {
			return clicore.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tsltrCheckIntRange("repeat", repeat, tsltrMinRepeat, tsltrMaxRepeat); err != nil {
			return err
		}
		if err := tsltrCheckFloatRange("wear", wear, tsltrMinWear, tsltrMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tsltrParseHexColor(tintHex); err != nil {
				return clicore.Usagef("-tint: %v", err)
			}
		}

		opts := TsltrOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tsltrGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := TsltrResult{
			JSONResult:  clicore.JSONResult{Version: clicore.JsonVersion, Command: "texslateroof"},
			TsltrReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, moss=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.MossFraction)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func tsltrParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "rectangular", "scalloped", "mossy":
		return strings.ToLower(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("expected rectangular, scalloped, or mossy, got %q", s)
	}
}

func tsltrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clicore.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tsltrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clicore.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tsltrParseHexColor(s string) (tsltrRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tsltrRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tsltrRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tsltrRGB{
		R: float64((v>>16)&0xFF) / 255.0,
		G: float64((v>>8)&0xFF) / 255.0,
		B: float64(v&0xFF) / 255.0,
	}, nil
}

func tsltrGenerateFiles(opts TsltrOptions) (TsltrReport, error) {
	maps, err := TsltrSynthesize(opts)
	if err != nil {
		return TsltrReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return TsltrReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughnessPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

	files := []struct {
		path string
		img  image.Image
	}{
		{albedoPath, maps.Albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.HeightImg},
	}
	for _, f := range files {
		if err := tsltrWritePNG(f.path, f.img); err != nil {
			return TsltrReport{}, err
		}
	}

	rep := maps.Report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tsltrWritePNG(path string, img image.Image) error {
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

func TsltrSynthesize(opts TsltrOptions) (*tsltrMaps, error) {
	// Each axis spans one tile, so the courses and noise stretch with the aspect ratio and both edges stay seamless.
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tsltrRGB
	if opts.Tint != "" {
		c, err := tsltrParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xA5A3564E27F8862D
	cols := opts.Repeat
	rows := opts.Repeat * 2 // Always even so 0.5-course stagger wraps seamlessly in V.
	wear := opts.Wear

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma    float64
		sumLumaSq  float64
		sumHeight  float64
		sumRough   float64
		mossPixels int
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			hit := tsltrSampleShingle(u, v, opts.Style, cols, rows, wear, seedBase)

			// Seamless multi-scale noise fields for slate cleavage, weathering, moss, and lichen.
			macroNoise := tsltrTileFBM(u, v, 4, 4, 4, seedBase^0x101)
			cleaveFreqU := max(4, cols*2)
			cleaveFreqV := max(16, rows*5)
			cleaveFine := tsltrTileFBM(u, v, cleaveFreqU, cleaveFreqV, 4, seedBase^0x202)
			cleaveMicro := tsltrTileFBM(u, v, cleaveFreqU*2, cleaveFreqV*2, 3, seedBase^0x303)
			detailNoise := tsltrTileFBM(u, v, 16, 16, 4, seedBase^0x404)
			streakNoise := tsltrTileFBM(u, v, max(8, cols*4), max(2, rows/2), 4, seedBase^0x505)

			// Per-tile deterministic attributes from tileHash.
			hValRand := tsltrHashFloat(hit.tileHash ^ 0x11)
			hHueRand := tsltrHashFloat(hit.tileHash ^ 0x22)
			hTiltRand := tsltrHashFloat(hit.tileHash ^ 0x33)
			hThickRand := tsltrHashFloat(hit.tileHash ^ 0x44)
			hVeinRand := tsltrHashFloat(hit.tileHash ^ 0x55)

			// Compute tile-local anisotropic slate cleavage grain.
			grainAngle := (hTiltRand - 0.5) * 0.16
			cleavePhase := hit.lv*14.0 + hit.lu*2.2*grainAngle + hVeinRand*6.0
			cleaveLamina := 0.5 + 0.5*math.Sin(cleavePhase*math.Pi+cleaveFine*3.6)
			cleaveSteps := tsltrSmoothstep(0.32, 0.72, cleaveLamina*0.6+cleaveFine*0.4)

			// Base overlapped shingle elevation: pitched from top (tucked) to bottom (exposed lip).
			var hVal float64
			var aoBias float64
			if hit.covered {
				pitchRamp := 0.28 + 0.46*tsltrClamp(hit.normV, 0, 1)
				tiltJitter := (hTiltRand - 0.5) * 0.045 * (hit.lu - 0.5)
				thickJitter := (hThickRand - 0.5) * 0.055

				bevelW := 0.055
				if opts.Style == "scalloped" {
					bevelW = 0.068
				}
				edgeBevel := tsltrSmoothstep(0.0, bevelW, hit.edgeDist)
				lipBevel := tsltrSmoothstep(0.0, bevelW*0.85, hit.bottomDist)
				bevel := 0.25 + 0.75*math.Min(edgeBevel, lipBevel)

				hVal = (pitchRamp + tiltJitter + thickJitter) * (0.78 + 0.22*bevel)
				// Mineral cleavage steps and micro-flaking.
				hVal += (cleaveSteps - 0.5) * 0.028
				hVal += (cleaveMicro - 0.5) * 0.016
				// Chipped edges depress height locally.
				hVal -= hit.chipMask * (0.08 + 0.05*detailNoise)

				// Overlap lip shadow AO right below upper course.
				aoBias = hit.lapShadow*0.62 + (1.0-edgeBevel)*0.24 + hit.chipMask*0.18
			} else {
				// Recessed side-joint channel between adjacent shingles.
				hVal = 0.10 + 0.06*detailNoise + 0.04*hit.normV
				aoBias = 0.78 + hit.lapShadow*0.18
			}

			// Style-specific base slate palette and surface synthesis.
			var col tsltrRGB
			var rough float64
			var mossAmt float64

			switch opts.Style {
			case "rectangular":
				// Classic Welsh blue-grey cleaved slate.
				slateA := tsltrRGB{0.23, 0.27, 0.32} // cool Welsh blue-slate
				slateB := tsltrRGB{0.29, 0.32, 0.37} // lighter silver-blue slate
				slateC := tsltrRGB{0.26, 0.25, 0.30} // subtle heather/plum Welsh slate
				slateD := tsltrRGB{0.19, 0.22, 0.26} // deep charcoal slate

				var baseCol tsltrRGB
				switch {
				case hHueRand < 0.45:
					baseCol = tsltrLerpRGB(slateA, slateB, hValRand)
				case hHueRand < 0.75:
					baseCol = tsltrLerpRGB(slateA, slateD, hValRand)
				default:
					baseCol = tsltrLerpRGB(slateC, slateB, hValRand*0.75)
				}
				if hasTint {
					baseCol = tsltrApplyTint(baseCol, tintColor)
				}

				// Cleavage grain, pale mineral veins, and subtle weathered edge chalking.
				grainDelta := (cleaveSteps-0.5)*0.055 + (cleaveMicro-0.5)*0.025 + (macroNoise-0.5)*0.035
				col = tsltrShiftRGB(baseCol, grainDelta)

				// Pale mineral quartz/calcite streak along occasional cleavage planes.
				vein := tsltrSmoothstep(0.76, 0.92, cleaveFine*0.7+detailNoise*0.3) * (0.18 + 0.35*hVeinRand)
				col = tsltrLerpRGB(col, tsltrRGB{0.50, 0.53, 0.56}, vein*0.35)

				// Subtle weathered lip highlight & vertical rain runoff patina.
				lipEdge := (1.0 - tsltrSmoothstep(0.0, 0.07, hit.bottomDist)) * (0.25 + 0.75*wear)
				col = tsltrLerpRGB(col, tsltrRGB{col.R + 0.07, col.G + 0.07, col.B + 0.06}, lipEdge*0.40)

				runoff := tsltrSmoothstep(0.45, 0.85, streakNoise) * wear * (0.25 + 0.75*hit.lapShadow)
				col = tsltrLerpRGB(col, tsltrRGB{0.15, 0.16, 0.17}, runoff*0.42)

				// Slight pale dust/lichen hints only at high wear.
				if wear > 0.25 {
					speck := tsltrSmoothstep(0.80-0.18*wear, 0.93-0.10*wear, detailNoise*0.65+macroNoise*0.35) * wear
					col = tsltrLerpRGB(col, tsltrRGB{0.44, 0.47, 0.42}, speck*0.38)
				}

				rough = tsltrClamp(0.54+0.12*(1.0-cleaveSteps)+0.10*detailNoise+0.14*wear*(0.4+0.6*hit.chipMask)+0.12*runoff, 0.34, 0.92)

			case "scalloped":
				// Decorative beaver-tail / fish-scale rounded architectural slate.
				slateA := tsltrRGB{0.21, 0.25, 0.30} // deep architectural blue-grey
				slateB := tsltrRGB{0.28, 0.31, 0.36} // dressed slate grey
				slateC := tsltrRGB{0.27, 0.24, 0.28} // muted plum-charcoal accent
				slateD := tsltrRGB{0.18, 0.20, 0.24} // dark shadow slate

				var baseCol tsltrRGB
				switch {
				case hHueRand < 0.50:
					baseCol = tsltrLerpRGB(slateA, slateB, hValRand)
				case hHueRand < 0.80:
					baseCol = tsltrLerpRGB(slateA, slateD, hValRand*0.85)
				default:
					baseCol = tsltrLerpRGB(slateC, slateB, hValRand*0.65)
				}
				if hasTint {
					baseCol = tsltrApplyTint(baseCol, tintColor)
				}

				// Finer dressed cleavage layering following the rounded shingle face.
				grainDelta := (cleaveSteps-0.5)*0.048 + (cleaveMicro-0.5)*0.022 + (macroNoise-0.5)*0.030
				col = tsltrShiftRGB(baseCol, grainDelta)

				// Crisp light catch along the curved beaver-tail lap ridge.
				curvedRim := 1.0 - tsltrSmoothstep(0.0, 0.085, hit.bottomDist)
				col = tsltrLerpRGB(col, tsltrRGB{col.R + 0.09, col.G + 0.09, col.B + 0.10}, curvedRim*(0.30+0.35*wear))

				// Subtle dark patina tracing the curved shadow pocket under the overlapping tongue.
				pocketPatina := hit.lapShadow * (0.28 + 0.42*wear) * (0.5 + 0.5*streakNoise)
				col = tsltrLerpRGB(col, tsltrRGB{0.12, 0.14, 0.16}, pocketPatina*0.55)

				// Fine mineral sheen variation and light edge wear.
				hVal += curvedRim * 0.018
				rough = tsltrClamp(0.49+0.12*(1.0-cleaveSteps)+0.10*detailNoise+0.15*wear+0.12*hit.lapShadow-0.06*curvedRim, 0.30, 0.90)

			case "mossy":
				// Aged weathered medieval dark slate with chipped corners, lichen speckles, and lap-crevice moss.
				slateA := tsltrRGB{0.17, 0.19, 0.22} // dark aged charcoal slate
				slateB := tsltrRGB{0.23, 0.25, 0.27} // weathered dull grey slate
				slateC := tsltrRGB{0.24, 0.22, 0.20} // iron-weathered warm slate
				slateD := tsltrRGB{0.14, 0.16, 0.18} // damp soot-darkened slate

				var baseCol tsltrRGB
				switch {
				case hHueRand < 0.45:
					baseCol = tsltrLerpRGB(slateA, slateB, hValRand)
				case hHueRand < 0.72:
					baseCol = tsltrLerpRGB(slateA, slateD, hValRand)
				default:
					baseCol = tsltrLerpRGB(slateC, slateB, hValRand*0.7)
				}
				if hasTint {
					baseCol = tsltrApplyTint(baseCol, tintColor)
				}

				grainDelta := (cleaveSteps-0.5)*0.060 + (cleaveMicro-0.5)*0.030 + (macroNoise-0.5)*0.040
				col = tsltrShiftRGB(baseCol, grainDelta)

				// Freshly chipped slate corners reveal slightly lighter blue-grey cleaved interior.
				if hit.chipMask > 0.01 {
					freshSlate := tsltrRGB{0.31, 0.34, 0.38}
					if hasTint {
						freshSlate = tsltrApplyTint(freshSlate, tintColor)
					}
					col = tsltrLerpRGB(col, freshSlate, hit.chipMask*0.55)
				}

				// Crustose lichen speckles on exposed weathered shingle faces.
				lichID, lichEdge := tsltrTileVoronoi(u, v, max(10, cols*4), max(10, cols*4), seedBase^0x606)
				lichenField := detailNoise*0.55 + macroNoise*0.30 + lichID*0.25
				lichenThresh := 0.72 - 0.22*wear
				lichenMask := tsltrSmoothstep(lichenThresh, lichenThresh+0.14, lichenField) *
					(1.0 - lichEdge*0.45) * (0.35 + 0.65*wear) * (1.0 - hit.lapShadow*0.5)
				lichenMask = tsltrClamp(lichenMask, 0, 0.85)
				lichenCol := tsltrLerpRGB(tsltrRGB{0.46, 0.50, 0.35}, tsltrRGB{0.62, 0.63, 0.49}, detailNoise)
				col = tsltrLerpRGB(col, lichenCol, lichenMask*0.72)

				// Damp velvet-green moss concentrated along horizontal lap crevices and side joints.
				mossNoise := tsltrTileFBM(u, v, max(8, cols*3), max(8, rows*2), 4, seedBase^0x707)
				mossMicro := tsltrTileFBM(u, v, 32, 32, 3, seedBase^0x808)
				creviceAffinity := hit.lapShadow*0.95 + hit.jointDepth*0.85 + (1.0-tsltrSmoothstep(0.0, 0.14, hit.edgeDist))*0.42
				mossDrive := creviceAffinity*(0.55+0.65*mossNoise) + macroNoise*0.28 - 0.42 + 0.42*wear
				mossAmt = tsltrSmoothstep(0.08, 0.44, mossDrive) * (0.45 + 0.55*wear)
				mossAmt = tsltrClamp(mossAmt, 0, 0.96)

				mossDark := tsltrRGB{0.11, 0.20, 0.08}
				mossMid := tsltrRGB{0.18, 0.30, 0.11}
				mossBright := tsltrRGB{0.27, 0.39, 0.14}
				mossCol := tsltrLerpRGB(mossDark, mossMid, tsltrClamp(mossMicro*0.7+mossNoise*0.3, 0, 1))
				mossCol = tsltrLerpRGB(mossCol, mossBright, tsltrSmoothstep(0.55, 0.92, mossMicro)*0.65)
				col = tsltrLerpRGB(col, mossCol, mossAmt*0.92)

				// Damp dark runoff streaks beneath mossy lap seams.
				damp := tsltrSmoothstep(0.45, 0.85, streakNoise) * hit.lapShadow * (1.0 - mossAmt) * (0.35 + 0.65*wear)
				col = tsltrLerpRGB(col, tsltrRGB{0.09, 0.10, 0.11}, damp*0.48)

				// Moss puffs up heightfield softly with fuzzy micro-relief.
				hVal += mossAmt * (0.045 + 0.032*mossMicro)
				hVal += lichenMask * 0.008

				rough = tsltrClamp(0.62+0.12*(1.0-cleaveSteps)+0.10*detailNoise+0.10*lichenMask+0.26*mossAmt-0.16*damp, 0.36, 0.96)
				aoBias = tsltrClamp(aoBias+mossAmt*0.18, 0, 0.92)
			}

			// Darken side joints and overlap lap contact shadows in albedo for crisp read.
			if !hit.covered {
				col.R *= 0.42
				col.G *= 0.42
				col.B *= 0.42
				rough = tsltrClamp(rough+0.18, 0.60, 0.98)
			}
			shadowDark := 1.0 - hit.lapShadow*(0.42+0.14*wear)
			col.R = tsltrClamp(col.R*shadowDark, 0, 1)
			col.G = tsltrClamp(col.G*shadowDark, 0, 1)
			col.B = tsltrClamp(col.B*shadowDark, 0, 1)

			hVal = tsltrClamp(hVal, 0, 1)
			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			aoBiasBuf[idx] = tsltrClamp(aoBias, 0, 0.92)

			luma := 0.2126*col.R + 0.7152*col.G + 0.0722*col.B
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
			if mossAmt >= 0.25 {
				mossPixels++
			}

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = tsltrToByte(col.R)
			albedoImg.Pix[off+1] = tsltrToByte(col.G)
			albedoImg.Pix[off+2] = tsltrToByte(col.B)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normStrX := tsltrClamp(2.8*(float64(w)/256.0), 1.4, 10.0)
	normStrY := tsltrClamp(2.8*(float64(h)/256.0), 1.4, 10.0)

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
			normalImg.Pix[off] = tsltrToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = tsltrToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = tsltrToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion, roughness, and height maps.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	// The occlusion rings follow the features, which stretch with each axis.
	aoStepsX := [2]int{max(1, w/64), max(2, w/24)}
	aoStepsY := [2]int{max(1, h/64), max(2, h/24)}
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			occ := 0.0
			for i := range aoStepsX {
				xm := (x - aoStepsX[i] + w) % w
				xp := (x + aoStepsX[i]) % w
				ym := (y - aoStepsY[i] + h) % h
				yp := (y + aoStepsY[i]) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := tsltrClamp(1.0-occ*1.65-aoBiasBuf[idx]*0.48, 0.12, 1.0)
			sumAO += aoVal

			tsltrSetGray(aoImg, x, y, aoVal)
			tsltrSetGray(roughImg, x, y, roughBuf[idx])
			tsltrSetGray(heightImg, x, y, hc)
		}
	}

	// Measure seamless wrap continuity across horizontal and vertical borders.
	seamDiff := 0.5 * (tsltrEdgeDiff(heightBuf, w, h, true) + tsltrEdgeDiff(heightBuf, w, h, false))

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)

	rep := TsltrReport{
		Style:            opts.Style,
		Resolution:       [2]int{w, h},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tsltrRound4(meanLuma),
		ContrastStdDev:   tsltrRound4(math.Sqrt(variance)),
		MeanHeight:       tsltrRound4(sumHeight * invN),
		MeanRoughness:    tsltrRound4(sumRough * invN),
		MeanAO:           tsltrRound4(sumAO * invN),
		MossFraction:     tsltrRound4(float64(mossPixels) * invN),
		SeamlessEdgeDiff: tsltrRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &tsltrMaps{
		width:     w,
		height:    h,
		Albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		HeightImg: heightImg,
		Report:    rep,
	}, nil
}

// tsltrSampleShingle evaluates overlapping roof courses in top-to-bottom order so upper shingles
// overlap lower courses cleanly and wrap seamlessly across [0, 1)^2.
func tsltrSampleShingle(u, v float64, style string, cols, rows int, wear float64, seed uint64) tsltrShingleHit {
	rowsF := float64(rows)
	colsF := float64(cols)

	// Periodic organic hand-dressed edge wobble.
	wobbleAmp := 0.008 + 0.014*wear
	if style == "mossy" {
		wobbleAmp = 0.014 + 0.022*wear
	}
	wobbleU := (tsltrTileFBM(u, v, max(6, cols*3), max(6, rows*2), 3, seed^0x911) - 0.5) * wobbleAmp
	wobbleV := (tsltrTileFBM(u, v, max(6, cols*3), max(6, rows*2), 3, seed^0x922) - 0.5) * wobbleAmp

	rBase := int(math.Floor(v * rowsF))
	var upperShadow float64

	// Check upper course (dr=-1), current course (dr=0), then underlap course (dr=+1).
	for dr := -1; dr <= 1; dr++ {
		rRaw := rBase + dr
		rWrapped := ((rRaw % rows) + rows) % rows
		lv := v*rowsF - float64(rRaw) // 0 at top of this course, 1 at nominal bottom

		stagger := 0.0
		if rWrapped%2 == 1 {
			stagger = 0.5
		}
		uCourse := u*colsF + stagger
		cRaw := int(math.Floor(uCourse))
		cWrapped := ((cRaw % cols) + cols) % cols
		lu := uCourse - float64(cRaw) // [0, 1)

		tileHash := tsltrMix64(uint64(rWrapped)*0x9E3779B185EBCA87 ^ uint64(cWrapped)*0xC2B2AE3D27D4EB4F ^ seed)

		// Per-tile subtle width and overhang variation.
		overhangJitter := (tsltrHashFloat(tileHash^0xA1) - 0.5) * (0.04 + 0.04*wear)
		gapHalf := 0.022 + tsltrHashFloat(tileHash^0xA2)*0.010
		if style == "scalloped" {
			gapHalf = 0.016 + tsltrHashFloat(tileHash^0xA2)*0.006
		} else if style == "mossy" {
			gapHalf = 0.026 + tsltrHashFloat(tileHash^0xA2)*0.014 + 0.010*wear
		}

		luW := lu + wobbleU
		lvW := lv + wobbleV

		var bottomY float64
		var insideX bool
		var sideDist float64
		var chipMask float64

		if style == "scalloped" {
			// Beaver-tail / fish-scale rounded bottom tongue.
			hw := 0.5 - gapHalf
			dx := math.Abs(luW - 0.5)
			insideX = dx <= hw
			sideDist = hw - dx
			if insideX {
				t := dx / hw
				arch := math.Sqrt(math.Max(0, 1.0-t*t))
				bottomY = 0.80 + 0.44*arch + overhangJitter
			} else {
				bottomY = 0.80 + overhangJitter
			}
		} else {
			// Rectangular cleaved slate shingle (classic Welsh or mossy medieval).
			leftEdge := gapHalf
			rightEdge := 1.0 - gapHalf
			insideX = luW >= leftEdge && luW <= rightEdge
			sideDist = math.Min(luW-leftEdge, rightEdge-luW)
			bottomY = 1.02 + overhangJitter

			// Corner chipping along bottom-left and bottom-right corners.
			chipScale := 0.06 + 0.14*wear
			if style == "mossy" {
				chipScale = 0.10 + 0.22*wear
			}
			chipL := tsltrHashFloat(tileHash^0xB1) * chipScale
			chipR := tsltrHashFloat(tileHash^0xB2) * chipScale
			if luW < leftEdge+chipL && lvW > bottomY-chipL*1.3 {
				diag := (leftEdge + chipL - luW) + (lvW - (bottomY - chipL*1.3))
				if diag > chipL*0.85 {
					bottomY -= (diag - chipL*0.85) * 0.9
					chipMask = tsltrClamp((diag-chipL*0.55)/(chipL+1e-6), 0, 1)
				}
			}
			if luW > rightEdge-chipR && lvW > bottomY-chipR*1.3 {
				diag := (luW - (rightEdge - chipR)) + (lvW - (bottomY - chipR*1.3))
				if diag > chipR*0.85 {
					bottomY -= (diag - chipR*0.85) * 0.9
					chipMask = math.Max(chipMask, tsltrClamp((diag-chipR*0.55)/(chipR+1e-6), 0, 1))
				}
			}
		}

		// Accumulate soft contact shadow cast just below this course's bottom lip onto lower courses.
		if insideX && lvW > bottomY {
			distBelow := lvW - bottomY
			shadowSpan := 0.16
			if style == "scalloped" {
				shadowSpan = 0.18
			} else if style == "mossy" {
				shadowSpan = 0.22
			}
			if distBelow < shadowSpan {
				s := 1.0 - tsltrSmoothstep(0.0, shadowSpan, distBelow)
				if s > upperShadow {
					upperShadow = s
				}
			}
		}

		if insideX && lvW >= 0.0 && lvW <= bottomY {
			bottomDist := bottomY - lvW
			edgeDist := math.Min(sideDist, bottomDist)
			normV := tsltrClamp(lvW/math.Max(bottomY, 0.01), 0, 1)
			jointDepth := 1.0 - tsltrSmoothstep(0.0, 0.09, sideDist)
			return tsltrShingleHit{
				covered:    true,
				courseIdx:  rWrapped,
				colIdx:     cWrapped,
				tileHash:   tileHash,
				lu:         tsltrClamp(lu, 0, 1),
				lv:         lvW,
				normV:      normV,
				edgeDist:   edgeDist,
				bottomDist: bottomDist,
				sideDist:   sideDist,
				chipMask:   chipMask,
				lapShadow:  upperShadow,
				jointDepth: jointDepth,
			}
		}
	}

	// Fallback: narrow recessed side joint between adjacent tiles in current course.
	rWrapped := ((rBase % rows) + rows) % rows
	stagger := 0.0
	if rWrapped%2 == 1 {
		stagger = 0.5
	}
	uCourse := u*colsF + stagger
	cWrapped := ((int(math.Floor(uCourse)) % cols) + cols) % cols
	tileHash := tsltrMix64(uint64(rWrapped)*0x9E3779B185EBCA87 ^ uint64(cWrapped)*0xC2B2AE3D27D4EB4F ^ seed)
	lv := v*rowsF - float64(rBase)

	return tsltrShingleHit{
		covered:    false,
		courseIdx:  rWrapped,
		colIdx:     cWrapped,
		tileHash:   tileHash,
		lu:         uCourse - math.Floor(uCourse),
		lv:         lv,
		normV:      tsltrClamp(lv, 0, 1),
		edgeDist:   0,
		bottomDist: 0,
		sideDist:   0,
		lapShadow:  upperShadow,
		jointDepth: 1.0,
	}
}

// tsltrTileFBM computes strictly periodic 2D fractal Brownian motion over [0, 1)^2.
func tsltrTileFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px, py := max(1, periodX), max(1, periodY)
	for o := 0; o < octaves; o++ {
		sum += amp * tsltrTileValueNoise(u, v, px, py, seed^uint64(o+1)*0x9E3779B97F4A7C15)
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

func tsltrTileValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	x := u * float64(periodX)
	y := v * float64(periodY)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := ((x0 % periodX) + periodX) % periodX
	iy0 := ((y0 % periodY) + periodY) % periodY
	ix1 := (ix0 + 1) % periodX
	iy1 := (iy0 + 1) % periodY

	v00 := tsltrGridHash(ix0, iy0, seed)
	v10 := tsltrGridHash(ix1, iy0, seed)
	v01 := tsltrGridHash(ix0, iy1, seed)
	v11 := tsltrGridHash(ix1, iy1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

// tsltrTileVoronoi computes periodic cellular Voronoi cell ID [0, 1] and edge mask [0, 1].
func tsltrTileVoronoi(u, v float64, periodX, periodY int, seed uint64) (cellVal, edgeMask float64) {
	px, py := max(1, periodX), max(1, periodY)
	x := u * float64(px)
	y := v * float64(py)
	cx := int(math.Floor(x))
	cy := int(math.Floor(y))

	d1 := 1e9
	d2 := 1e9
	bestVal := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := ((nx % px) + px) % px
			wy := ((ny % py) + py) % py

			h := tsltrMix64(uint64(wx)*0x9E3779B185EBCA87 ^ uint64(wy)*0xC2B2AE3D27D4EB4F ^ seed)
			ox := float64(nx) + 0.15 + 0.70*tsltrHashFloat(h^0x1)
			oy := float64(ny) + 0.15 + 0.70*tsltrHashFloat(h^0x2)

			ddx := x - ox
			ddy := y - oy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestVal = tsltrHashFloat(h ^ 0x3)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	edgeMask = 1.0 - tsltrSmoothstep(0.02, 0.14, d2-d1)
	return bestVal, edgeMask
}

func tsltrGridHash(x, y int, seed uint64) float64 {
	h := tsltrMix64(uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed)
	return tsltrHashFloat(h)
}

func tsltrMix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func tsltrHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsltrApplyTint(base, tint tsltrRGB) tsltrRGB {
	// Preserve per-tile luminance variation while shifting chromaticity toward tint.
	baseLuma := 0.2126*base.R + 0.7152*base.G + 0.0722*base.B
	tintLuma := math.Max(0.05, 0.2126*tint.R+0.7152*tint.G+0.0722*tint.B)
	scale := tsltrClamp(baseLuma/tintLuma, 0.45, 1.65)
	tinted := tsltrRGB{
		R: tsltrClamp(tint.R*scale, 0, 1),
		G: tsltrClamp(tint.G*scale, 0, 1),
		B: tsltrClamp(tint.B*scale, 0, 1),
	}
	return tsltrLerpRGB(base, tinted, 0.72)
}

func tsltrShiftRGB(c tsltrRGB, delta float64) tsltrRGB {
	return tsltrRGB{
		R: tsltrClamp(c.R+delta, 0, 1),
		G: tsltrClamp(c.G+delta, 0, 1),
		B: tsltrClamp(c.B+delta, 0, 1),
	}
}

func tsltrLerpRGB(a, b tsltrRGB, t float64) tsltrRGB {
	t = tsltrClamp(t, 0, 1)
	return tsltrRGB{
		R: a.R + (b.R-a.R)*t,
		G: a.G + (b.G-a.G)*t,
		B: a.B + (b.B-a.B)*t,
	}
}

func tsltrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsltrClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tsltrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tsltrToByte(v float64) uint8 {
	v = tsltrClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tsltrSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tsltrToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func tsltrRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tsltrEdgeDiff(buf []float64, w, h int, horizontal bool) float64 {
	var sum float64
	if horizontal {
		for y := 0; y < h; y++ {
			sum += math.Abs(buf[y*w] - buf[y*w+w-1])
		}
		return sum / float64(h)
	}
	for x := 0; x < w; x++ {
		sum += math.Abs(buf[x] - buf[(h-1)*w+x])
	}
	return sum / float64(w)
}
