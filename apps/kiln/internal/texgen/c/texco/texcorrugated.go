package texco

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
	txcrDefaultSize  = 512
	txcrMinDim       = 16
	txcrMaxDim       = 4096
	txcrDefaultStyle = "galvanized"
	txcrDefaultMode  = "albedo"
	txcrDefaultRibs  = 8
	txcrMinRibs      = 2
	txcrMaxRibs      = 64
	txcrDefaultDepth = 1.0
	txcrMinDepth     = 0.1
	txcrMaxDepth     = 2.0
	txcrDefaultWear  = 0.35
	txcrMinWear      = 0.0
	txcrMaxWear      = 1.0
	txcrDefaultSeams = 2
	txcrMinSeams     = 0
	txcrMaxSeams     = 8
	txcrDefaultSeed  = int64(1)
)

var TexcorrugatedCommand = &clikit.Command{
	Name:    "texcorrugated",
	Summary: "Synthesize seamless procedural galvanized corrugated metal roofing, ribbed shipping container steel, rusted scrap iron, and painted cladding PBR maps",
	Define:  txcrDefine,
}

type txcrOptions struct {
	Width        int
	Height       int
	Style        string
	Mode         string
	Ribs         int
	Depth        float64
	Wear         float64
	Seams        int
	Color        string
	Seed         int64
	OutPrimary   string
	OutNormal    string
	OutRoughness string
	OutMetallic  string
	OutAO        string
	OutHeight    string
}

type txcrReport struct {
	Output          string  `json:"output"`
	NormalOutput    string  `json:"normalOutput,omitempty"`
	RoughnessOutput string  `json:"roughnessOutput,omitempty"`
	MetallicOutput  string  `json:"metallicOutput,omitempty"`
	AOOutput        string  `json:"aoOutput,omitempty"`
	HeightOutput    string  `json:"heightOutput,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Style           string  `json:"style"`
	Mode            string  `json:"mode"`
	Ribs            int     `json:"ribs"`
	Depth           float64 `json:"depth"`
	Wear            float64 `json:"wear"`
	Seams           int     `json:"seams"`
	Color           string  `json:"color,omitempty"`
	Seed            int64   `json:"seed"`
	MeanLuminance   float64 `json:"meanLuminance"`
	ContrastStdDev  float64 `json:"contrastStdDev"`
	MeanHeight      float64 `json:"meanHeight"`
	MeanRoughness   float64 `json:"meanRoughness"`
	MeanMetallic    float64 `json:"meanMetallic"`
	MeanAO          float64 `json:"meanAO"`
	RustFraction    float64 `json:"rustFraction"`
}

type txcrResult struct {
	clikit.Result
	txcrReport
}

type txcrRGB struct {
	r, g, b float64
}

type txcrMaps struct {
	width     int
	height    int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	metallic  *image.NRGBA
	ao        *image.NRGBA
	heightImg *image.NRGBA
	report    txcrReport
}

func txcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outNormal    string
		outRoughness string
		outMetallic  string
		outAO        string
		outHeight    string
		styleStr     string
		modeStr      string
		width        int
		height       int
		ribs         int
		depth        float64
		wear         float64
		seams        int
		colorHex     string
		seed         int64
		repeat       int
		tint         string
		asJSON       bool
	)

	fs.StringVar(&out, "o", "", "output primary corrugated metal PNG `file`, or the directory or file prefix of a merged style's maps (required)")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion grayscale roughness map PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional companion grayscale metallic map PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion grayscale ambient occlusion PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.StringVar(&styleStr, "style", txcrDefaultStyle, "corrugated metal `style` (galvanized, container, rusted, painted), or one that writes its albedo, normal, roughness, AO and height maps beside -o: galvanized-tin (zinc-spangled roofing with lap seams and screws), scrap-siding (dented rust-streaked scrap sheets), box-rib (enamelled trapezoidal warehouse cladding), rusted-iron (rusted sinusoidal sheets with bolted seams), shanty (flaking painted ribbed siding) or barn (aged zinc roofing)")
	fs.StringVar(&modeStr, "mode", txcrDefaultMode, "primary output PBR channel `mode` (albedo, normal, roughness, metallic, ao, height)")
	fs.IntVar(&width, "width", txcrDefaultSize, fmt.Sprintf("output texture `width` in pixels (%d..%d)", txcrMinDim, txcrMaxDim))
	fs.IntVar(&height, "height", txcrDefaultSize, fmt.Sprintf("output texture `height` in pixels (%d..%d)", txcrMinDim, txcrMaxDim))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, txcrMinDim, txcrMaxDim)
	fs.IntVar(&ribs, "ribs", txcrDefaultRibs, fmt.Sprintf("corrugated `ribs` across tile width (%d..%d)", txcrMinRibs, txcrMaxRibs))
	fs.Float64Var(&depth, "depth", txcrDefaultDepth, fmt.Sprintf("corrugation profile relief `depth` (%g..%g)", txcrMinDepth, txcrMaxDepth))
	fs.Float64Var(&wear, "wear", txcrDefaultWear, fmt.Sprintf("rust, paint chipping, dents, and grime `intensity` (%g..%g; %g by default with rusted-iron, shanty and barn)", txcrMinWear, txcrMaxWear, tcrgrDefaultWear))
	fs.IntVar(&seams, "seams", txcrDefaultSeams, fmt.Sprintf("horizontal sheet overlap `seams` per tile (%d..%d)", txcrMinSeams, txcrMaxSeams))
	fs.StringVar(&colorHex, "color", "", "optional base paint or metal tint `#RRGGBB` hex color override (not with galvanized-tin, scrap-siding or box-rib, which take -tint)")
	fs.IntVar(&repeat, "repeat", tcrgtDefaultRepeat, fmt.Sprintf("with the merged styles, corrugation tile `repeats` per edge (galvanized-tin, scrap-siding and box-rib %d..%d, rusted-iron, shanty and barn %d..%d)", tcrgtMinRepeat, tcrgtMaxRepeat, tcrgrMinRepeat, tcrgrMaxRepeat))
	fs.StringVar(&tint, "tint", tcrgtDefaultTint, "with -style galvanized-tin, scrap-siding or box-rib, sheet metal or enamel `tint` ("+strings.Join(tcrgtTints, ", ")+")")
	fs.Int64Var(&seed, "seed", txcrDefaultSeed, fmt.Sprintf("deterministic integer `seed` for spangle, rust, and weathering (%d by default with galvanized-tin, scrap-siding and box-rib)", tcrgtDefaultSeed))
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex corrugated takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex corrugated requires -o <output.png>")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		merged := txcrMergedArgs{
			style: strings.ToLower(strings.TrimSpace(styleStr)), out: out, tint: tint, color: colorHex,
			size: width, repeat: repeat, wear: wear, seed: seed, asJSON: asJSON,
		}
		_, tin := txcrTinStyles[merged.style]
		_, rust := txcrRustStyles[merged.style]
		if (tin || rust) && width != height {
			return clikit.Usagef("-size takes one number, N, with -style %s, whose maps are square", merged.style)
		}
		if tin {
			return tcrgtRun(a, set, merged)
		}
		if rust {
			return tcrgrRun(a, set, merged)
		}
		for _, name := range []string{"repeat", "tint"} {
			if set[name] {
				return clikit.Usagef("-%s applies to the styles of the merged corrugatedtin and corrugatedrust only", name)
			}
		}

		style, err := txcrParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := txcrParseMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}
		if err := txcrCheckIntRange("width", width, txcrMinDim, txcrMaxDim); err != nil {
			return err
		}
		if err := txcrCheckIntRange("height", height, txcrMinDim, txcrMaxDim); err != nil {
			return err
		}
		w, h := width, height
		if err := txcrCheckIntRange("ribs", ribs, txcrMinRibs, txcrMaxRibs); err != nil {
			return err
		}
		if err := txcrCheckFloatRange("depth", depth, txcrMinDepth, txcrMaxDepth); err != nil {
			return err
		}
		if err := txcrCheckFloatRange("wear", wear, txcrMinWear, txcrMaxWear); err != nil {
			return err
		}
		if err := txcrCheckIntRange("seams", seams, txcrMinSeams, txcrMaxSeams); err != nil {
			return err
		}
		colorHex = strings.TrimSpace(colorHex)
		if colorHex != "" {
			if _, err := txcrParseHexColor(colorHex); err != nil {
				return clikit.Usagef("-color: %v", err)
			}
		}

		opts := txcrOptions{
			Width:        w,
			Height:       h,
			Style:        style,
			Mode:         mode,
			Ribs:         ribs,
			Depth:        depth,
			Wear:         wear,
			Seams:        seams,
			Color:        colorHex,
			Seed:         seed,
			OutPrimary:   out,
			OutNormal:    strings.TrimSpace(outNormal),
			OutRoughness: strings.TrimSpace(outRoughness),
			OutMetallic:  strings.TrimSpace(outMetallic),
			OutAO:        strings.TrimSpace(outAO),
			OutHeight:    strings.TrimSpace(outHeight),
		}

		report, err := txcrGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := txcrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texcorrugated"},
			txcrReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, ribs=%d, wear=%.2f, rough=%.4f, metal=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Ribs, report.Wear, report.MeanRoughness, report.MeanMetallic, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func txcrParseStyle(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "galvanized", "container", "rusted", "painted":
		return strings.ToLower(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("expected galvanized, container, rusted, painted, galvanized-tin, scrap-siding, box-rib, rusted-iron, shanty, or barn, got %q", s)
	}
}

// txcrMergedArgs are the corrugated flags the styles of the merged kiln gen tex corrugatedtin and corrugatedrust read.
type txcrMergedArgs struct {
	style, out, tint, color string
	size, repeat            int
	wear                    float64
	seed                    int64
	asJSON                  bool
}

// txcrOwnOnly are the corrugated flags that only its own styles read: the merged styles write their maps beside -o, square, -size N on a side.
var txcrOwnOnly = []string{"mode", "width", "height", "ribs", "depth", "seams", "out-normal", "out-roughness", "out-metallic", "out-ao", "out-height"}

// txcrRejectOwn fails when a flag the merged -style style cannot honour is set: one of txcrOwnOnly or of also.
func txcrRejectOwn(set map[string]bool, style string, also ...string) error {
	for _, name := range append(append([]string{}, txcrOwnOnly...), also...) {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, style)
		}
	}
	return nil
}

func txcrParseMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "albedo", "normal", "roughness", "metallic", "ao", "height":
		return strings.ToLower(strings.TrimSpace(s)), nil
	default:
		return "", fmt.Errorf("expected albedo, normal, roughness, metallic, ao, or height, got %q", s)
	}
}

func txcrCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txcrCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txcrParseHexColor(s string) (txcrRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return txcrRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return txcrRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return txcrRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func txcrGenerateFiles(opts txcrOptions) (txcrReport, error) {
	maps, err := txcrSynthesize(opts)
	if err != nil {
		return txcrReport{}, err
	}

	var primaryImg *image.NRGBA
	switch opts.Mode {
	case "albedo":
		primaryImg = maps.albedo
	case "normal":
		primaryImg = maps.normal
	case "roughness":
		primaryImg = maps.roughness
	case "metallic":
		primaryImg = maps.metallic
	case "ao":
		primaryImg = maps.ao
	case "height":
		primaryImg = maps.heightImg
	default:
		return txcrReport{}, fmt.Errorf("unsupported mode %q", opts.Mode)
	}

	if err := txcrWritePNG(opts.OutPrimary, primaryImg); err != nil {
		return txcrReport{}, err
	}

	rep := maps.report
	rep.Output = opts.OutPrimary

	companions := []struct {
		path string
		img  *image.NRGBA
		dst  *string
	}{
		{opts.OutNormal, maps.normal, &rep.NormalOutput},
		{opts.OutRoughness, maps.roughness, &rep.RoughnessOutput},
		{opts.OutMetallic, maps.metallic, &rep.MetallicOutput},
		{opts.OutAO, maps.ao, &rep.AOOutput},
		{opts.OutHeight, maps.heightImg, &rep.HeightOutput},
	}
	for _, c := range companions {
		if c.path == "" {
			continue
		}
		if err := txcrWritePNG(c.path, c.img); err != nil {
			return txcrReport{}, err
		}
		*c.dst = c.path
	}

	return rep, nil
}

func txcrWritePNG(path string, img image.Image) error {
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
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func txcrSynthesize(opts txcrOptions) (*txcrMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasCustomColor := false
	var customColor txcrRGB
	if opts.Color != "" {
		c, err := txcrParseHexColor(opts.Color)
		if err != nil {
			return nil, err
		}
		customColor = c
		hasCustomColor = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x517CC1B727220A95

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	metalBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma    float64
		sumLumaSq  float64
		sumHeight  float64
		sumRough   float64
		sumMetal   float64
		rustPixels int
	)

	ribsF := float64(opts.Ribs)
	seamsF := float64(opts.Seams)
	wear := opts.Wear
	depth := opts.Depth

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			idx := y*w + x

			// Base rib geometry and edge-slope mask (strictly periodic in u).
			profileH, crestMask, valleyMask, shoulderMask := txcrRibProfile(u, v, opts.Style, ribsF, wear, seedBase)

			// Horizontal sheet overlap seams and rivets (strictly periodic in u, v).
			seamStep, seamCrevice, seamRunoff, rivetH, rivetMask := txcrSeamAndRivets(u, v, opts.Style, ribsF, seamsF, seedBase)

			// Periodic multi-scale surface noise fields.
			macroNoise := txcrTileFBM(u, v, 4, 4, 4, seedBase^0x101)
			detailNoise := txcrTileFBM(u, v, 16, 16, 4, seedBase^0x202)
			microNoise := txcrTileFBM(u, v, 48, 48, 3, seedBase^0x303)
			streakNoise := txcrTileFBM(u, v, 24, 3, 4, seedBase^0x404)

			// Assemble combined heightfield in [0, 1].
			hVal := 0.14 + 0.56*profileH*txcrClamp(0.55+0.45*depth, 0.2, 1.35)
			hVal += seamStep * 0.08
			hVal -= seamCrevice * 0.14
			hVal += rivetH * 0.14

			var col txcrRGB
			var rough, metal, aoBias, rustAmt float64

			switch opts.Style {
			case "galvanized":
				// Crystalline zinc spangle via two-scale seamless Voronoi cells.
				spID1, spEdge1 := txcrTileVoronoi(u, v, 18, 18, seedBase^0xA11)
				spID2, spEdge2 := txcrTileVoronoi(u, v, 36, 36, seedBase^0xA22)
				spangle := 0.65*spID1 + 0.35*spID2
				spEdge := math.Max(spEdge1, 0.6*spEdge2)

				baseZinc := txcrRGB{0.66, 0.69, 0.72}
				if hasCustomColor {
					baseZinc = customColor
				}
				// Spangle facets shift brightness and cool/warm specular tint.
				facetShift := (spangle - 0.5) * 0.24
				zinc := txcrRGB{
					r: txcrClamp(baseZinc.r+facetShift*0.95+(microNoise-0.5)*0.04, 0, 1),
					g: txcrClamp(baseZinc.g+facetShift*1.00+(microNoise-0.5)*0.04, 0, 1),
					b: txcrClamp(baseZinc.b+facetShift*1.08+(microNoise-0.5)*0.04, 0, 1),
				}
				// Subtle dark crystal boundary etching.
				zinc = txcrLerpRGB(zinc, txcrRGB{zinc.r * 0.88, zinc.g * 0.89, zinc.b * 0.91}, spEdge*0.35)

				// Vertical grime streaks concentrated in valleys and below overlap seams.
				grimeRaw := streakNoise*0.65 + detailNoise*0.35
				grime := txcrSmoothstep(0.42-0.25*wear, 0.82-0.15*wear, grimeRaw) * (0.35 + 0.65*valleyMask + 0.45*seamRunoff) * wear
				grime = txcrClamp(grime, 0, 0.85)
				grimeCol := txcrRGB{0.24, 0.23, 0.21}
				col = txcrLerpRGB(zinc, grimeCol, grime*0.68)

				// Light zinc white-rust / edge oxidation at higher wear.
				rustSeed := txcrTileFBM(u, v, 10, 6, 4, seedBase^0xA33)
				rustAmt = txcrSmoothstep(0.72-0.38*wear, 0.92-0.22*wear, rustSeed*0.7+seamRunoff*0.5+valleyMask*0.25) * wear
				rustCol := txcrLerpRGB(txcrRGB{0.48, 0.24, 0.13}, txcrRGB{0.62, 0.34, 0.17}, detailNoise)
				col = txcrLerpRGB(col, rustCol, rustAmt*0.75)

				// Fastener rivets slightly brighter machined steel with dark halo.
				if rivetMask > 0.01 {
					rivetCol := txcrRGB{0.76, 0.78, 0.80}
					col = txcrLerpRGB(col, rivetCol, rivetMask*0.8)
				}

				hVal += (spangle-0.5)*0.012 + (microNoise-0.5)*0.010 - rustAmt*0.03*detailNoise
				rough = txcrClamp(0.28+0.18*(1.0-spangle)+0.08*spEdge+0.34*grime+0.42*rustAmt+(microNoise-0.5)*0.05, 0.14, 0.96)
				metal = txcrClamp(0.90-0.06*spEdge-0.42*grime-0.78*rustAmt+0.06*rivetMask, 0.05, 0.98)
				aoBias = seamCrevice*0.45 + grime*0.18

			case "container":
				// Heavy marine-painted trapezoidal shipping container steel.
				basePaint := txcrRGB{0.17, 0.31, 0.43} // weathered ocean-cargo slate blue
				if hasCustomColor {
					basePaint = customColor
				}
				// Sun-fade mottling on paint.
				fade := (macroNoise - 0.5) * 0.12 * (0.4 + 0.6*wear)
				paintCol := txcrRGB{
					r: txcrClamp(basePaint.r+fade+(microNoise-0.5)*0.03, 0, 1),
					g: txcrClamp(basePaint.g+fade+(microNoise-0.5)*0.03, 0, 1),
					b: txcrClamp(basePaint.b+fade*0.9+(microNoise-0.5)*0.03, 0, 1),
				}

				// Edge chipping along rib shoulders and crests.
				chipNoise := detailNoise*0.65 + microNoise*0.35
				chipEdge := (shoulderMask*0.85 + crestMask*0.45 + seamCrevice*0.9) * (0.25 + 0.95*wear)
				primerMask := txcrSmoothstep(0.56-0.28*wear, 0.72-0.22*wear, chipNoise*0.65+chipEdge*0.65)
				bareMask := txcrSmoothstep(0.68-0.26*wear, 0.82-0.18*wear, chipNoise*0.65+chipEdge*0.72)

				primerCol := txcrRGB{0.28, 0.21, 0.18}
				bareSteel := txcrRGB{0.55, 0.58, 0.61}
				col = txcrLerpRGB(paintCol, primerCol, primerMask*0.85)
				col = txcrLerpRGB(col, bareSteel, bareMask*0.92)

				// Vertical water-runoff rust streaks from overlap seams and chipped zones.
				runoffField := streakNoise*0.7 + detailNoise*0.3
				rustAmt = txcrSmoothstep(0.58-0.32*wear, 0.85-0.18*wear, runoffField*0.75+seamRunoff*0.55+bareMask*0.35) * (0.2 + 0.8*wear)
				rustAmt = txcrClamp(rustAmt, 0, 0.92)
				rustCol := txcrLerpRGB(txcrRGB{0.44, 0.20, 0.10}, txcrRGB{0.64, 0.31, 0.14}, detailNoise)
				col = txcrLerpRGB(col, rustCol, rustAmt*0.85)

				// Subtle dirt accumulation in deep valleys.
				dirt := valleyMask * (0.25 + 0.55*macroNoise) * wear * 0.45
				col = txcrLerpRGB(col, txcrRGB{0.16, 0.15, 0.14}, dirt)

				if rivetMask > 0.01 {
					col = txcrLerpRGB(col, txcrLerpRGB(paintCol, bareSteel, 0.35+0.4*wear), rivetMask*0.75)
				}

				// Paint layer thickness step at chipped edges.
				hVal -= primerMask * 0.018
				hVal -= bareMask * 0.014
				hVal += (microNoise - 0.5) * 0.012
				hVal -= rustAmt * 0.022 * detailNoise

				rough = txcrClamp(0.46+0.12*macroNoise+0.14*primerMask-0.22*bareMask+0.38*rustAmt+0.15*dirt, 0.18, 0.96)
				metal = txcrClamp(0.10+0.74*bareMask*(1.0-rustAmt)-0.06*rustAmt, 0.02, 0.92)
				aoBias = seamCrevice*0.50 + valleyMask*0.14 + dirt*0.18

			case "rusted":
				// Heavily oxidized scrap corrugated iron with flaking rust blooms & pits.
				flakeID, flakeEdge := txcrTileVoronoi(u, v, 14, 14, seedBase^0xB11)
				pitID, _ := txcrTileVoronoi(u, v, 32, 32, seedBase^0xB22)
				rustBloom := txcrTileFBM(u, v, 8, 8, 5, seedBase^0xB33)

				// Base dark oxidized iron.
				ironCol := txcrRGB{0.23, 0.21, 0.20}
				if hasCustomColor {
					ironCol = txcrLerpRGB(ironCol, customColor, 0.45)
				}

				// Multi-tone rust palette: dark scale -> burnt iron oxide -> bright orange ochre.
				darkRust := txcrRGB{0.24, 0.12, 0.08}
				midRust := txcrRGB{0.48, 0.21, 0.10}
				brightRust := txcrRGB{0.69, 0.35, 0.14}
				ochreRust := txcrRGB{0.76, 0.46, 0.19}

				rustCov := txcrClamp(0.48+0.48*wear+(rustBloom-0.5)*0.55+(valleyMask-0.3)*0.22+seamRunoff*0.25, 0.15, 1.0)
				rustAmt = txcrSmoothstep(0.24, 0.68, rustCov)

				tone := txcrClamp(rustBloom*0.55+detailNoise*0.30+flakeID*0.25-valleyMask*0.18, 0, 1)
				var rustCol txcrRGB
				switch {
				case tone < 0.35:
					rustCol = txcrLerpRGB(darkRust, midRust, tone/0.35)
				case tone < 0.72:
					rustCol = txcrLerpRGB(midRust, brightRust, (tone-0.35)/0.37)
				default:
					rustCol = txcrLerpRGB(brightRust, ochreRust, (tone-0.72)/0.28)
				}
				// Dark flake cracks and corrosion pits.
				pitMask := txcrSmoothstep(0.76-0.18*wear, 0.94-0.10*wear, pitID*0.7+detailNoise*0.3)
				rustCol = txcrLerpRGB(rustCol, darkRust, txcrClamp(flakeEdge*0.55+pitMask*0.65, 0, 0.85))

				// Vertical dark oxidation streaks.
				streak := txcrSmoothstep(0.52, 0.86, streakNoise) * (0.35 + 0.65*seamRunoff + 0.3*valleyMask)
				rustCol = txcrLerpRGB(rustCol, txcrRGB{0.18, 0.09, 0.06}, streak*0.45)

				col = txcrLerpRGB(ironCol, rustCol, rustAmt)
				if rivetMask > 0.01 {
					col = txcrLerpRGB(col, darkRust, rivetMask*0.6)
				}

				// Heavy pitting & flaking relief in heightfield.
				hVal += (flakeID-0.5)*0.035*rustAmt - flakeEdge*0.030*rustAmt - pitMask*0.055 + (detailNoise-0.5)*0.025
				rough = txcrClamp(0.56+0.34*rustAmt+0.10*pitMask+(microNoise-0.5)*0.08, 0.38, 0.98)
				metal = txcrClamp(0.76*(1.0-rustAmt)+0.06*rustAmt, 0.03, 0.84)
				aoBias = seamCrevice*0.55 + pitMask*0.35 + flakeEdge*0.22 + valleyMask*0.16

			case "painted":
				// Crisp architectural box-rib powder-coated cladding.
				baseCoat := txcrRGB{0.25, 0.28, 0.31} // architectural charcoal slate
				if hasCustomColor {
					baseCoat = customColor
				}
				// Fine powder-coat orange-peel micro variation.
				coatCol := txcrRGB{
					r: txcrClamp(baseCoat.r+(microNoise-0.5)*0.025+(macroNoise-0.5)*0.03, 0, 1),
					g: txcrClamp(baseCoat.g+(microNoise-0.5)*0.025+(macroNoise-0.5)*0.03, 0, 1),
					b: txcrClamp(baseCoat.b+(microNoise-0.5)*0.025+(macroNoise-0.5)*0.03, 0, 1),
				}

				// Subtle light dust settling at rib corners and seams.
				dust := txcrClamp((valleyMask*0.55+seamRunoff*0.65)*(0.35+0.65*streakNoise)*wear*0.75, 0, 0.65)
				dustCol := txcrRGB{0.45, 0.44, 0.41}
				col = txcrLerpRGB(coatCol, dustCol, dust*0.55)

				// Small edge scuffs exposing bare aluminum/steel at high wear.
				scuff := txcrSmoothstep(0.74-0.30*wear, 0.88-0.20*wear, detailNoise*0.6+shoulderMask*0.65) * wear
				col = txcrLerpRGB(col, txcrRGB{0.66, 0.69, 0.72}, scuff*0.80)

				// Minimal rust trace at lap seams only when wear is elevated.
				rustAmt = txcrSmoothstep(0.78-0.30*wear, 0.94-0.18*wear, streakNoise*0.6+seamRunoff*0.65) * wear * 0.7
				col = txcrLerpRGB(col, txcrRGB{0.52, 0.25, 0.12}, rustAmt*0.75)

				if rivetMask > 0.01 {
					// Flush hex-head painted or zinc bolt.
					col = txcrLerpRGB(col, txcrRGB{0.58, 0.60, 0.63}, rivetMask*0.70)
				}

				hVal += (microNoise - 0.5) * 0.008
				rough = txcrClamp(0.36+0.06*microNoise+0.26*dust-0.14*scuff+0.36*rustAmt, 0.18, 0.94)
				metal = txcrClamp(0.18+0.66*scuff-0.12*dust-0.14*rustAmt+0.45*rivetMask, 0.04, 0.92)
				aoBias = seamCrevice*0.42 + dust*0.12
			}

			// Darken seam crevices slightly in albedo for contact shadow crispness.
			creviceDark := 1.0 - seamCrevice*0.45
			col.r = txcrClamp(col.r*creviceDark, 0, 1)
			col.g = txcrClamp(col.g*creviceDark, 0, 1)
			col.b = txcrClamp(col.b*creviceDark, 0, 1)

			hVal = txcrClamp(hVal, 0, 1)
			heightBuf[idx] = hVal
			roughBuf[idx] = rough
			metalBuf[idx] = metal
			aoBiasBuf[idx] = txcrClamp(aoBias, 0, 0.85)

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += rough
			sumMetal += metal
			if rustAmt >= 0.25 {
				rustPixels++
			}

			off := albedoImg.PixOffset(x, y)
			albedoImg.Pix[off] = txcrToByte(col.r)
			albedoImg.Pix[off+1] = txcrToByte(col.g)
			albedoImg.Pix[off+2] = txcrToByte(col.b)
			albedoImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal tangent-space normals via 3x3 Sobel filter.
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normStr := (1.8 + 2.4*depth) * (float64(min(w, h)) / 256.0)
	normStr = txcrClamp(normStr, 1.0, 12.0)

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

			nx := -dx * normStr
			ny := -dy * normStr
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			off := normalImg.PixOffset(x, y)
			normalImg.Pix[off] = txcrToByte(nx*invLen*0.5 + 0.5)
			normalImg.Pix[off+1] = txcrToByte(ny*invLen*0.5 + 0.5)
			normalImg.Pix[off+2] = txcrToByte(nz*invLen*0.5 + 0.5)
			normalImg.Pix[off+3] = 255
		}
	}

	// Derive seamless toroidal ambient occlusion from heightfield cavity + seam bias.
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	metalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	aoStep1 := max(1, min(w, h)/64)
	aoStep2 := max(2, min(w, h)/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			// Two-ring wrapped horizon occlusion sampling (8 directions x 2 radii).
			occ := 0.0
			for _, step := range [2]int{aoStep1, aoStep2} {
				xm := (x - step + w) % w
				xp := (x + step) % w
				ym := (y - step + h) % h
				yp := (y + step) % h

				ring := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := ring - hc; diff > 0 {
					occ += diff
				}
			}

			aoVal := txcrClamp(1.0-occ*1.45*txcrClamp(0.6+0.4*depth, 0.5, 1.4)-aoBiasBuf[idx]*0.45, 0.12, 1.0)
			sumAO += aoVal

			txcrSetGray(aoImg, x, y, aoVal)
			txcrSetGray(roughImg, x, y, roughBuf[idx])
			txcrSetGray(metalImg, x, y, metalBuf[idx])
			txcrSetGray(heightImg, x, y, hc)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)

	rep := txcrReport{
		Width:          w,
		Height:         h,
		Style:          opts.Style,
		Mode:           opts.Mode,
		Ribs:           opts.Ribs,
		Depth:          opts.Depth,
		Wear:           opts.Wear,
		Seams:          opts.Seams,
		Color:          opts.Color,
		Seed:           opts.Seed,
		MeanLuminance:  txcrRound4(meanLuma),
		ContrastStdDev: txcrRound4(math.Sqrt(variance)),
		MeanHeight:     txcrRound4(sumHeight * invN),
		MeanRoughness:  txcrRound4(sumRough * invN),
		MeanMetallic:   txcrRound4(sumMetal * invN),
		MeanAO:         txcrRound4(sumAO * invN),
		RustFraction:   txcrRound4(float64(rustPixels) * invN),
	}

	return &txcrMaps{
		width:     w,
		height:    h,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		metallic:  metalImg,
		ao:        aoImg,
		heightImg: heightImg,
		report:    rep,
	}, nil
}

// txcrRibProfile computes periodic corrugation height, crest mask, valley mask, and shoulder mask.
func txcrRibProfile(u, v float64, style string, ribs, wear float64, seed uint64) (height, crest, valley, shoulder float64) {
	// Subtle periodic warping/denting for rusted scrap iron.
	uEff := u
	dent := 0.0
	if style == "rusted" && wear > 0 {
		warp := (txcrTileFBM(u, v, 3, 3, 3, seed^0xC01) - 0.5) * 0.018 * wear
		uEff = u + warp
		uEff -= math.Floor(uEff)
		dent = (txcrTileFBM(u, v, 4, 4, 2, seed^0xC02) - 0.5) * 0.14 * wear
	}

	phase := uEff * ribs
	f := phase - math.Floor(phase) // [0, 1)

	switch style {
	case "container":
		// Heavy trapezoidal shipping-container rib: flat valley, steep flank, flat crest.
		// Symmetric around f = 0.5.
		d := math.Abs(f - 0.5) // 0 at crest center, 0.5 at valley center
		height = 1.0 - txcrSmoothstep(0.16, 0.30, d)
		crest = 1.0 - txcrSmoothstep(0.14, 0.22, d)
		valley = txcrSmoothstep(0.26, 0.34, d)
		// Shoulders sit right on the upper fold edges where paint chips most.
		shoulder = math.Exp(-math.Pow((d-0.175)/0.045, 2.0))

	case "painted":
		// Architectural box-rib cladding: wide flat pan with narrow crisp raised rib.
		d := math.Abs(f - 0.5)
		height = 1.0 - txcrSmoothstep(0.11, 0.18, d)
		crest = 1.0 - txcrSmoothstep(0.10, 0.15, d)
		valley = txcrSmoothstep(0.17, 0.24, d)
		shoulder = math.Exp(-math.Pow((d-0.125)/0.032, 2.0))

	default:
		// Sinusoidal corrugated sheet metal (galvanized & rusted).
		s := math.Sin(2.0 * math.Pi * f) // -1..1, crest at f=0.25, valley at f=0.75
		height = 0.5 + 0.5*s
		crest = txcrSmoothstep(0.35, 0.92, height)
		valley = txcrSmoothstep(0.65, 0.08, height)
		shoulder = txcrSmoothstep(0.55, 0.88, height) * (1.0 - txcrSmoothstep(0.90, 1.0, height))
	}

	height = txcrClamp(height+dent, 0, 1)
	return height, crest, valley, shoulder
}

// txcrSeamAndRivets computes periodic horizontal sheet overlap seams, runoff proximity, and fasteners.
func txcrSeamAndRivets(u, v float64, style string, ribs, seams float64, seed uint64) (step, crevice, runoff, rivetH, rivetMask float64) {
	if seams <= 0 {
		return 0, 0, 0, 0, 0
	}

	sv := v * seams
	sf := sv - math.Floor(sv) // [0, 1); seam edge at sf = 0

	// Upper sheet overlaps lower sheet slightly (gentle ramp across sheet + crisp drop at sf=0).
	step = 1.0 - sf
	// Tight shadow crevice immediately below the overlap edge.
	crevice = math.Exp(-sf*55.0) + 0.35*math.Exp(-(1.0-sf)*90.0)
	crevice = txcrClamp(crevice, 0, 1)
	// Runoff zone extends downward below each horizontal seam.
	runoff = math.Exp(-sf * 4.5)

	// Place fasteners slightly above the overlap seam (at sf around 0.92).
	// Rib crest position in u-phase depends on style: 0.25 for sinusoidal, 0.50 for trapezoidal.
	crestPhase := 0.25
	if style == "container" || style == "painted" {
		crestPhase = 0.50
	}

	phase := u * ribs
	ribIdx := math.Floor(phase)
	rf := phase - ribIdx

	// Container places fasteners on every second rib; others on every rib.
	placeRivet := true
	if style == "container" && int(ribIdx)%2 != 0 {
		placeRivet = false
	}
	if placeRivet {
		du := (rf - crestPhase) / ribs
		dv := (sf - 0.92) / seams
		// Wrap dv across seam boundary if needed.
		if dv > 0.5/seams {
			dv -= 1.0 / seams
		} else if dv < -0.5/seams {
			dv += 1.0 / seams
		}

		rad := 0.0085
		if style == "painted" {
			rad = 0.0068
		}
		dist := math.Sqrt(du*du + dv*dv)
		if dist < rad*1.35 {
			t := txcrClamp(1.0-dist/rad, 0, 1)
			rivetH = math.Sqrt(t)
			rivetMask = txcrSmoothstep(rad*1.15, rad*0.75, dist)
			// Subtle washer ring indentation around fastener.
			if dist > rad*0.85 {
				crevice = math.Max(crevice, (1.0-(dist-rad*0.85)/(rad*0.5))*0.35)
			}
		}
	}

	_ = seed
	return step, crevice, runoff, rivetH, rivetMask
}

// txcrTileFBM evaluates strictly periodic 2D value-noise FBM over [0, 1)^2.
func txcrTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	amp := 0.5
	norm := 0.0
	sum := 0.0
	curX, curY := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * txcrTileValueNoise(u, v, curX, curY, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		curX *= 2
		curY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func txcrTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	// Quintic fade curve for C2 continuity.
	sx := tx * tx * tx * (tx*(tx*6-15) + 10)
	sy := ty * ty * ty * (ty*(ty*6-15) + 10)

	ix0 := ((x0 % px) + px) % px
	iy0 := ((y0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	v00 := txcrHash01(ix0, iy0, seed)
	v10 := txcrHash01(ix1, iy0, seed)
	v01 := txcrHash01(ix0, iy1, seed)
	v11 := txcrHash01(ix1, iy1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

// txcrTileVoronoi evaluates strictly periodic 2D Voronoi returning cell ID in [0,1] and crisp edge mask in [0,1].
func txcrTileVoronoi(u, v float64, gx, gy int, seed uint64) (cellID, edgeMask float64) {
	fx := u * float64(gx)
	fy := v * float64(gy)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	minD1 := 1e9
	minD2 := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := ((nx % gx) + gx) % gx
			wy := ((ny % gy) + gy) % gy

			jx := 0.12 + 0.76*txcrHash01(wx, wy, seed^0x1111)
			jy := 0.12 + 0.76*txcrHash01(wx, wy, seed^0x2222)

			px := float64(nx) + jx
			py := float64(ny) + jy
			ddx := px - fx
			ddy := py - fy
			d := math.Sqrt(ddx*ddx + ddy*ddy)
			if d < minD1 {
				minD2 = minD1
				minD1 = d
				bestID = txcrHash01(wx, wy, seed^0x3333)
			} else if d < minD2 {
				minD2 = d
			}
		}
	}

	edgeDist := minD2 - minD1
	edgeMask = 1.0 - txcrSmoothstep(0.02, 0.11, edgeDist)
	return bestID, edgeMask
}

func txcrHash01(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ seed
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func txcrSetGray(img *image.NRGBA, x, y int, v float64) {
	b := txcrToByte(v)
	off := img.PixOffset(x, y)
	img.Pix[off] = b
	img.Pix[off+1] = b
	img.Pix[off+2] = b
	img.Pix[off+3] = 255
}

func txcrLerpRGB(a, b txcrRGB, t float64) txcrRGB {
	t = txcrClamp(t, 0, 1)
	return txcrRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func txcrSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := txcrClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func txcrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txcrToByte(v float64) uint8 {
	v = txcrClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func txcrRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
