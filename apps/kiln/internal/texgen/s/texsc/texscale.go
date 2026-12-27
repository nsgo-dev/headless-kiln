package texsc

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

var TexscaleCommand = &clikit.Command{
	Name:    "texscale",
	Summary: "Generate seamless procedural dragon, scale-mail armor, and koi fish scale PBR textures, single-map teardrop, fish and lamellar scales, and five-map steel, gilded dragon and bronze scale armor",
	Define:  txscDefine,
	Out:     clikit.OutByStyle,
}

const (
	txscMinDim     = 16
	txscMaxDim     = 4096
	txscDefaultDim = 256

	txscMinGrid     = 2
	txscMaxGrid     = 64
	txscDefaultCols = 8
	txscDefaultRows = 10

	txscMinOverlap     = 0.1
	txscMaxOverlap     = 0.9
	txscDefaultOverlap = 0.55

	txscMinWear     = 0.0
	txscMaxWear     = 1.0
	txscDefaultWear = 0.35

	txscDefaultSeed = int64(42)
)

type txscStyle string

const (
	txscStyleDragon txscStyle = "dragon"
	txscStyleArmor  txscStyle = "armor"
	txscStyleKoi    txscStyle = "koi"
)

type txscMode string

const (
	txscModeAlbedo    txscMode = "albedo"
	txscModeNormal    txscMode = "normal"
	txscModeRoughness txscMode = "roughness"
	txscModeMetallic  txscMode = "metallic"
	txscModeAO        txscMode = "ao"
	txscModeHeight    txscMode = "height"
)

type txscOptions struct {
	Width        int
	Height       int
	Style        txscStyle
	Mode         txscMode
	Cols         int
	Rows         int
	Overlap      float64
	Wear         float64
	Seed         int64
	OutAlbedo    string
	OutNormal    string
	OutRoughness string
	OutMetallic  string
	OutAO        string
	OutHeight    string
}

type txscReport struct {
	Output          string  `json:"output"`
	AlbedoOutput    string  `json:"albedo_output,omitempty"`
	NormalOutput    string  `json:"normal_output,omitempty"`
	RoughnessOutput string  `json:"roughness_output,omitempty"`
	MetallicOutput  string  `json:"metallic_output,omitempty"`
	AOOutput        string  `json:"ao_output,omitempty"`
	HeightOutput    string  `json:"height_output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Style           string  `json:"style"`
	Mode            string  `json:"mode"`
	Cols            int     `json:"cols"`
	Rows            int     `json:"rows"`
	Overlap         float64 `json:"overlap"`
	Wear            float64 `json:"wear"`
	Seed            int64   `json:"seed"`
	ScaleCoverage   float64 `json:"scale_coverage"`
	MeanHeight      float64 `json:"mean_height"`
	MeanRoughness   float64 `json:"mean_roughness"`
	MeanMetallic    float64 `json:"mean_metallic"`
	MeanAO          float64 `json:"mean_ao"`
	MeanLuminance   float64 `json:"mean_luminance"`
	ContrastStdDev  float64 `json:"contrast_stddev"`
}

type txscResult struct {
	clikit.Result
	txscReport
}

type txscMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	metallic  *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    txscReport
}

func txscListStyles() []string {
	return []string{string(txscStyleDragon), string(txscStyleArmor), string(txscStyleKoi)}
}

func txscListModes() []string {
	return []string{
		string(txscModeAlbedo),
		string(txscModeNormal),
		string(txscModeRoughness),
		string(txscModeMetallic),
		string(txscModeAO),
		string(txscModeHeight),
	}
}

func txscParseStyle(s string) (txscStyle, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(txscStyleDragon):
		return txscStyleDragon, nil
	case string(txscStyleArmor):
		return txscStyleArmor, nil
	case string(txscStyleKoi):
		return txscStyleKoi, nil
	default:
		return "", fmt.Errorf("unknown style %q (want one of: %s)", s, strings.Join(slices.Concat(txscListStyles(), tsclStyleNames, tsclaStyleNames), ", "))
	}
}

func txscParseMode(s string) (txscMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(txscModeAlbedo):
		return txscModeAlbedo, nil
	case string(txscModeNormal):
		return txscModeNormal, nil
	case string(txscModeRoughness):
		return txscModeRoughness, nil
	case string(txscModeMetallic):
		return txscModeMetallic, nil
	case string(txscModeAO):
		return txscModeAO, nil
	case string(txscModeHeight):
		return txscModeHeight, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want one of: %s)", s, strings.Join(txscListModes(), ", "))
	}
}

func txscDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out          string
		outAlbedo    string
		outNormal    string
		outRoughness string
		outMetallic  string
		outAO        string
		outHeight    string
		styleStr     string
		modeStr      string
		width        int
		height       int
		cols         int
		rows         int
		overlap      float64
		wear         float64
		seed         int64
		asJSON       bool

		tint      string
		variation float64
		color1    string
		color2    string
		repeat    int
	)

	fs.StringVar(&out, "o", "", "primary output scale texture PNG `file`; with the scale armor, "+clikit.PBRMapsAlsoUsage)
	fs.StringVar(&styleStr, "style", string(txscStyleDragon), "scale material and geometry `style` ("+strings.Join(txscListStyles(), ", ")+"), the single-map scales "+strings.Join(tsclStyleNames, ", ")+", or the scale armor "+strings.Join(tsclaStyleNames, ", ")+", which writes albedo, normal, roughness, ao and height maps; kiln gen tex chainmail makes ring mail")
	fs.StringVar(&modeStr, "mode", string(txscModeAlbedo), "primary output PBR channel `mode` ("+strings.Join(txscListModes(), ", ")+"; albedo or height with the single-map scales)")
	fs.IntVar(&width, "width", txscDefaultDim, fmt.Sprintf("output texture `width` in pixels (%d..%d; default %d with the single-map scales)", txscMinDim, txscMaxDim, mediasprite.DefaultTexScalesWidth))
	fs.IntVar(&height, "height", txscDefaultDim, fmt.Sprintf("output texture `height` in pixels (%d..%d; default %d with the single-map scales)", txscMinDim, txscMaxDim, mediasprite.DefaultTexScalesHeight))
	sizeFlag := clikit.AddSizeFlag(fs, &width, &height, txscMinDim, txscMaxDim)
	fs.IntVar(&cols, "cols", txscDefaultCols, fmt.Sprintf("overlapping scale `columns` across X (%d..%d)", txscMinGrid, txscMaxGrid))
	fs.IntVar(&rows, "rows", txscDefaultRows, fmt.Sprintf("overlapping scale `rows` across Y (%d..%d)", txscMinGrid, txscMaxGrid))
	fs.Float64Var(&overlap, "overlap", txscDefaultOverlap, fmt.Sprintf("imbricated scale `overlap` factor (%g..%g)", txscMinOverlap, txscMaxOverlap))
	fs.Float64Var(&wear, "wear", txscDefaultWear, fmt.Sprintf("edge wear, patina, or organic mottling `intensity` (%g..%g)", txscMinWear, txscMaxWear))
	fs.Int64Var(&seed, "seed", txscDefaultSeed, fmt.Sprintf("deterministic integer `seed` for scale jitter, pigment, and micro-detail (default %d with the single-map scales)", mediasprite.DefaultTexScalesSeed))
	fs.StringVar(&outAlbedo, "out-albedo", "", "optional companion seamless albedo PNG `file`")
	fs.StringVar(&outNormal, "out-normal", "", "optional companion seamless tangent-space normal map PNG `file`")
	fs.StringVar(&outRoughness, "out-roughness", "", "optional companion seamless grayscale roughness PNG `file`")
	fs.StringVar(&outMetallic, "out-metallic", "", "optional companion seamless grayscale metallic PNG `file`")
	fs.StringVar(&outAO, "out-ao", "", "optional companion seamless grayscale ambient occlusion PNG `file`")
	fs.StringVar(&outHeight, "out-height", "", "optional companion seamless grayscale heightmap PNG `file`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.StringVar(&tint, "tint", "", "with the single-map scales, color `preset` ("+strings.Join(mediasprite.ListTexScalesPresets(), ", ")+"; default "+string(mediasprite.DefaultTexScalesPreset)+"), or with the scale armor an optional #RRGGBB base metal or lacquer tint")
	fs.Float64Var(&variation, "variation", mediasprite.DefaultTexScalesVariation, fmt.Sprintf("with the single-map scales, per-scale color and value `jitter` (%g..%g)", mediasprite.MinTexScalesVariation, mediasprite.MaxTexScalesVariation))
	fs.StringVar(&color1, "color1", "", "with the single-map scales, override scale center/highlight `#RRGGBB` color")
	fs.StringVar(&color2, "color2", "", "with the single-map scales, override scale edge/shadow `#RRGGBB` color")
	fs.IntVar(&repeat, "repeat", tsclaDefaultRepeat, fmt.Sprintf("with the scale armor, seamless scale grid `repeat` factor (%d..%d)", tsclaMinRepeat, tsclaMaxRepeat))

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex scale takes no positional arguments, got %d", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		key := strings.ToLower(strings.TrimSpace(styleStr))
		_, maps := tsclaStyleValues[key]
		if err := clikit.CheckTextureOut(out, maps); err != nil {
			return err
		}
		merged := txscArgs{
			style: key, out: out, size: fs.Lookup("size").Value.String(), mode: modeStr, width: width, height: height,
			cols: cols, rows: rows, repeat: repeat, wear: wear, variation: variation, tint: tint, color1: color1, color2: color2,
			seed: seed, asJSON: asJSON,
		}
		if pattern, ok := tsclStyleValues[key]; ok {
			return tsclRun(a, set, pattern, merged)
		}
		if style, ok := tsclaStyleValues[key]; ok {
			return tsclaRun(a, set, style, merged)
		}
		if err := txscReject(set, key, txscFlags); err != nil {
			return err
		}
		if err := sizeFlag.Apply(); err != nil {
			return err
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("gen tex scale requires -o <output.png>")
		}

		style, err := txscParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		mode, err := txscParseMode(modeStr)
		if err != nil {
			return clikit.Usagef("-mode: %v", err)
		}

		if err := txscCheckIntRange("width", width, txscMinDim, txscMaxDim); err != nil {
			return err
		}
		if err := txscCheckIntRange("height", height, txscMinDim, txscMaxDim); err != nil {
			return err
		}
		w, h := width, height
		if err := txscCheckIntRange("cols", cols, txscMinGrid, txscMaxGrid); err != nil {
			return err
		}
		if err := txscCheckIntRange("rows", rows, txscMinGrid, txscMaxGrid); err != nil {
			return err
		}
		if err := txscCheckFloatRange("overlap", overlap, txscMinOverlap, txscMaxOverlap); err != nil {
			return err
		}
		if err := txscCheckFloatRange("wear", wear, txscMinWear, txscMaxWear); err != nil {
			return err
		}

		opts := txscOptions{
			Width:        w,
			Height:       h,
			Style:        style,
			Mode:         mode,
			Cols:         cols,
			Rows:         rows,
			Overlap:      overlap,
			Wear:         wear,
			Seed:         seed,
			OutAlbedo:    strings.TrimSpace(outAlbedo),
			OutNormal:    strings.TrimSpace(outNormal),
			OutRoughness: strings.TrimSpace(outRoughness),
			OutMetallic:  strings.TrimSpace(outMetallic),
			OutAO:        strings.TrimSpace(outAO),
			OutHeight:    strings.TrimSpace(outHeight),
		}

		report, err := txscGenerateFiles(out, opts)
		if err != nil {
			return err
		}

		doc := txscResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "texscale"},
			txscReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, mode=%s, grid=%dx%d, overlap=%.2f, cov=%.4f, rough=%.4f, metal=%.4f, ao=%.4f)\n",
				report.Output, report.Width, report.Height, report.Style, report.Mode,
				report.Cols, report.Rows, report.Overlap, report.ScaleCoverage,
				report.MeanRoughness, report.MeanMetallic, report.MeanAO)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// txscArgs are the scale flags the merged single-map scale and scale armor styles read.
type txscArgs struct {
	style, out, size, mode, tint, color1, color2 string
	width, height, cols, rows, repeat            int
	wear, variation                              float64
	seed                                         int64
	asJSON                                       bool
}

// txscFlags are the scale flags scale's own styles read, besides -style, -o, -seed and -json.
var txscFlags = []string{"mode", "width", "height", "size", "cols", "rows", "overlap", "wear", "out-albedo", "out-normal", "out-roughness", "out-metallic", "out-ao", "out-height"}

// txscReject fails on a set flag that -style does not read; every style reads -style, -o, -seed and -json.
func txscReject(set map[string]bool, style string, reads []string) error {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "style" || name == "o" || name == "seed" || name == "json" || slices.Contains(reads, name) {
			continue
		}
		return clikit.Usagef("-%s does not apply to -style %s", name, style)
	}
	return nil
}

// txscSize returns the output size of a merged style from -size N|WxH, or from -width and -height, with that style's own defaults and range.
func txscSize(set map[string]bool, v txscArgs, defW, defH, lo, hi int) (int, int, error) {
	if set["size"] {
		if set["width"] || set["height"] {
			return 0, 0, clikit.Usagef("-size sets both sides; give -size or -width and -height, not both")
		}
		w, h, err := clikit.ParseSize(v.size)
		if err != nil {
			return 0, 0, clikit.Usagef("-size: %v", err)
		}
		if w < lo || w > hi || h < lo || h > hi {
			return 0, 0, clikit.Usagef("-size sides must be between %d and %d, got %s", lo, hi, v.size)
		}
		return w, h, nil
	}
	w := txscPickInt(set, "width", v.width, defW)
	h := txscPickInt(set, "height", v.height, defH)
	if err := txscCheckIntRange("width", w, lo, hi); err != nil {
		return 0, 0, err
	}
	if err := txscCheckIntRange("height", h, lo, hi); err != nil {
		return 0, 0, err
	}
	return w, h, nil
}

func txscPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func txscPickFloat(set map[string]bool, name string, flagValue, rDefault float64) float64 {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func txscCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func txscCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func txscGenerateFiles(outPath string, opts txscOptions) (txscReport, error) {
	maps := txscGenerate(opts)
	primary := txscSelectModeImage(maps, opts.Mode)
	if err := txscWritePNG(outPath, primary); err != nil {
		return txscReport{}, err
	}
	report := maps.report
	report.Output = outPath

	companions := []struct {
		path string
		img  *image.NRGBA
		dst  *string
	}{
		{opts.OutAlbedo, maps.albedo, &report.AlbedoOutput},
		{opts.OutNormal, maps.normal, &report.NormalOutput},
		{opts.OutRoughness, maps.roughness, &report.RoughnessOutput},
		{opts.OutMetallic, maps.metallic, &report.MetallicOutput},
		{opts.OutAO, maps.ao, &report.AOOutput},
		{opts.OutHeight, maps.height, &report.HeightOutput},
	}
	for _, c := range companions {
		if c.path == "" {
			continue
		}
		if err := txscWritePNG(c.path, c.img); err != nil {
			return txscReport{}, err
		}
		*c.dst = c.path
	}
	return report, nil
}

func txscSelectModeImage(m txscMaps, mode txscMode) *image.NRGBA {
	switch mode {
	case txscModeNormal:
		return m.normal
	case txscModeRoughness:
		return m.roughness
	case txscModeMetallic:
		return m.metallic
	case txscModeAO:
		return m.ao
	case txscModeHeight:
		return m.height
	default:
		return m.albedo
	}
}

func txscWritePNG(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output dir %s: %w", dir, err)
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

type txscSample struct {
	r, g, b   float64
	height    float64
	roughness float64
	metallic  float64
	ao        float64
	covered   bool
}

type txscScaleHit struct {
	inside    bool
	height    float64
	lx, ly    float64 // normalized local coordinates inside scale
	edgeDist  float64 // distance inside scale boundary (0 at edge, >0 inside)
	keel      float64 // central ridge or crown strength
	rivet     float64 // armor rivet boss mask
	cellHash  float64 // deterministic per-scale [0,1)
	cellHash2 float64 // second deterministic per-scale [0,1)
	cellHash3 float64 // third deterministic per-scale [0,1)
}

func txscGenerate(opts txscOptions) txscMaps {
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedo := image.NewNRGBA(rect)
	normal := image.NewNRGBA(rect)
	roughness := image.NewNRGBA(rect)
	metallic := image.NewNRGBA(rect)
	ao := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, w*h)

	var (
		sumHeight    float64
		sumRoughness float64
		sumMetallic  float64
		sumAO        float64
		sumLum       float64
		sumLumSq     float64
		coveredCount int
	)

	for y := 0; y < h; y++ {
		v := float64(y) / float64(h)
		for x := 0; x < w; x++ {
			u := float64(x) / float64(w)
			s := txscEvalPixel(u, v, opts)
			idx := y*w + x
			heights[idx] = s.height

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: txscToByte(s.r),
				G: txscToByte(s.g),
				B: txscToByte(s.b),
				A: 255,
			})
			rb := txscToByte(s.roughness)
			roughness.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			mb := txscToByte(s.metallic)
			metallic.SetNRGBA(x, y, color.NRGBA{R: mb, G: mb, B: mb, A: 255})
			ab := txscToByte(s.ao)
			ao.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
			hb := txscToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			sumHeight += s.height
			sumRoughness += s.roughness
			sumMetallic += s.metallic
			sumAO += s.ao
			lum := 0.2126*s.r + 0.7152*s.g + 0.0722*s.b
			sumLum += lum
			sumLumSq += lum * lum
			if s.covered {
				coveredCount++
			}
		}
	}

	// Build seamless tangent-space normal map from toroidal Sobel derivatives of height.
	strength := 3.4
	switch opts.Style {
	case txscStyleArmor:
		strength = 4.2
	case txscStyleKoi:
		strength = 2.4
	}
	scaleRatio := float64(opts.Cols+opts.Rows) / 18.0
	normalGain := strength * math.Max(0.75, scaleRatio) * (float64(w) / 256.0)
	if normalGain < 1.2 {
		normalGain = 1.2
	}
	if normalGain > 9.0 {
		normalGain = 9.0
	}

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w

			tl := heights[ym1*w+xm1]
			tc := heights[ym1*w+x]
			tr := heights[ym1*w+xp1]
			ml := heights[y*w+xm1]
			mr := heights[y*w+xp1]
			bl := heights[yp1*w+xm1]
			bc := heights[yp1*w+x]
			br := heights[yp1*w+xp1]

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * normalGain
			ny := -dy * normalGain
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normal.SetNRGBA(x, y, color.NRGBA{
				R: txscToByte(nx*0.5 + 0.5),
				G: txscToByte(ny*0.5 + 0.5),
				B: txscToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}

	n := float64(w * h)
	meanLum := sumLum / n
	variance := sumLumSq/n - meanLum*meanLum
	if variance < 0 {
		variance = 0
	}

	return txscMaps{
		albedo:    albedo,
		normal:    normal,
		roughness: roughness,
		metallic:  metallic,
		ao:        ao,
		height:    heightImg,
		report: txscReport{
			Width:          w,
			Height:         h,
			Style:          string(opts.Style),
			Mode:           string(opts.Mode),
			Cols:           opts.Cols,
			Rows:           opts.Rows,
			Overlap:        opts.Overlap,
			Wear:           opts.Wear,
			Seed:           opts.Seed,
			ScaleCoverage:  float64(coveredCount) / n,
			MeanHeight:     sumHeight / n,
			MeanRoughness:  sumRoughness / n,
			MeanMetallic:   sumMetallic / n,
			MeanAO:         sumAO / n,
			MeanLuminance:  meanLum,
			ContrastStdDev: math.Sqrt(variance),
		},
	}
}

func txscEvalPixel(u, v float64, opts txscOptions) txscSample {
	gx := u * float64(opts.Cols)
	gy := v * float64(opts.Rows)
	baseC := int(math.Floor(gx))
	baseR := int(math.Floor(gy))

	var (
		best    txscScaleHit
		secondH float64
	)

	// Search neighboring cells on the torus; upper rows overlap lower rows via local tip elevation.
	for dr := -2; dr <= 1; dr++ {
		r := baseR + dr
		rW := txscWrapInt(r, opts.Rows)
		stagger := 0.0
		if rW%2 == 1 {
			stagger = 0.5
		}
		for dc := -1; dc <= 1; dc++ {
			c := baseC + dc
			cW := txscWrapInt(c, opts.Cols)

			h1 := txscHash2D(cW, rW, opts.Seed^0x51a7c1)
			h2 := txscHash2D(cW, rW, opts.Seed^0x9e3779)
			h3 := txscHash2D(cW, rW, opts.Seed^0x3c6ef3)

			// Subtle organic jitter (kept tight for armor, slightly livelier for dragon/koi).
			jitAmt := 0.045
			if opts.Style == txscStyleArmor {
				jitAmt = 0.015
			}
			cx := float64(c) + stagger + (h1-0.5)*2.0*jitAmt
			cy := float64(r) + (h2-0.5)*2.0*jitAmt

			lx := gx - cx
			ly := gy - cy

			hit := txscEvalScaleShape(lx, ly, opts.Style, opts.Overlap, h1, h2, h3)
			if !hit.inside {
				continue
			}
			if !best.inside || hit.height > best.height {
				if best.inside && best.height > secondH {
					secondH = best.height
				}
				best = hit
			} else if hit.height > secondH {
				secondH = hit.height
			}
		}
	}

	// Periodic micro-noise fields (toroidally tileable across [0,1)^2).
	fineNoise := txscPeriodicFBM(u, v, opts.Cols*4, opts.Rows*4, 3, opts.Seed+101)
	medNoise := txscPeriodicFBM(u, v, opts.Cols*2, opts.Rows*2, 3, opts.Seed+211)
	macroNoise := txscPeriodicFBM(u, v, txscMaxInt(2, opts.Cols/2), txscMaxInt(2, opts.Rows/2), 3, opts.Seed+307)

	if !best.inside {
		return txscEvalCrevice(opts.Style, fineNoise, medNoise, opts.Wear)
	}

	// Contact AO right underneath overlapping lips and along scale seams.
	overlapGap := best.height - secondH
	seamAO := 1.0
	if secondH > 0.01 {
		// Near the rim where the upper scale meets the lower scale, darken slightly.
		rimShadow := txscSmoothstep(0.0, 0.22, best.edgeDist)
		seamAO = 0.58 + 0.42*rimShadow
	} else {
		seamAO = 0.45 + 0.55*txscSmoothstep(0.0, 0.18, best.edgeDist)
	}
	// Extra occlusion toward the tucked root of the scale (negative ly).
	tuckAO := 0.62 + 0.38*txscSmoothstep(-0.85, 0.25, best.ly)
	baseAO := txscClamp01(seamAO * tuckAO * (0.85 + 0.15*txscClamp01(overlapGap*2.0)))

	switch opts.Style {
	case txscStyleArmor:
		return txscShadeArmor(u, v, best, baseAO, fineNoise, medNoise, opts)
	case txscStyleKoi:
		return txscShadeKoi(u, v, best, baseAO, fineNoise, medNoise, macroNoise, opts)
	default:
		return txscShadeDragon(u, v, best, baseAO, fineNoise, medNoise, macroNoise, opts)
	}
}

func txscEvalScaleShape(lx, ly float64, style txscStyle, overlap, h1, h2, h3 float64) txscScaleHit {
	// Horizontal half-width and vertical extents scaled by overlap factor.
	halfW := 0.54 + 0.10*overlap
	topExt := 0.48 + 0.32*overlap
	botExt := 0.56 + 0.72*overlap

	if ly < -topExt || ly > botExt || math.Abs(lx) > halfW {
		return txscScaleHit{}
	}

	// Normalize vertical coordinate t in [0, 1] from tucked root (0) to free tip (1).
	t := (ly + topExt) / (topExt + botExt)
	// Normalize horizontal coordinate s in [-1, 1].
	s := lx / halfW
	absS := math.Abs(s)

	var (
		halfProfile float64
		dome        float64
		keel        float64
		rivet       float64
	)

	switch style {
	case txscStyleDragon:
		// Pointed kite-shield reptile scale with a strong central dorsal keel.
		if t < 0.35 {
			halfProfile = 0.86 + 0.14*(t/0.35)
		} else {
			uTip := (t - 0.35) / 0.65
			halfProfile = math.Pow(1.0-uTip, 0.72)
		}
		if absS > halfProfile {
			return txscScaleHit{}
		}
		edgeDist := (halfProfile - absS) / math.Max(0.08, halfProfile)
		tipDist := 1.0 - t
		edgeDist = math.Min(edgeDist, tipDist*2.2)

		// Central ridge/keel runs down the spine and softens near root.
		keel = math.Pow(txscClamp01(1.0-absS/(halfProfile+1e-6)), 1.65) * txscSmoothstep(0.08, 0.55, t)
		bevel := txscSmoothstep(0.0, 0.24, edgeDist)
		dome = (0.35 + 0.65*bevel) * (0.52 + 0.48*keel)

		// Sloped elevation: tip rides cleanly over lower rows while root tucks beneath upper rows.
		baseElev := 0.16 + 0.60*t + 0.22*dome + (h3-0.5)*0.03
		return txscScaleHit{
			inside:    true,
			height:    txscClamp01(baseElev),
			lx:        s,
			ly:        t*2.0 - 1.0,
			edgeDist:  txscClamp01(edgeDist),
			keel:      keel,
			cellHash:  h1,
			cellHash2: h2,
			cellHash3: h3,
		}

	case txscStyleArmor:
		// Medieval forged scale-mail lamella: straight upper sides tapering to an ogive shield bottom + top rivet boss.
		if t < 0.52 {
			halfProfile = 0.94
		} else {
			uTip := (t - 0.52) / 0.48
			halfProfile = 0.94 * math.Sqrt(math.Max(0.0, 1.0-uTip*uTip*0.92))
		}
		if absS > halfProfile {
			return txscScaleHit{}
		}
		edgeDist := (halfProfile - absS) / math.Max(0.1, halfProfile)
		edgeDist = math.Min(edgeDist, (1.0-t)*2.6)

		// Crisp hammered metal bevel around the outer margin.
		bevel := txscSmoothstep(0.0, 0.16, edgeDist)
		// Subtle central flute/crown.
		crown := 1.0 - 0.35*s*s
		// Raised domed rivet boss near upper-center of the exposed plate (t ≈ 0.44, s ≈ 0).
		rdx := s / 0.18
		rdy := (t - 0.44) / 0.12
		rDist := math.Sqrt(rdx*rdx + rdy*rdy)
		if rDist < 1.0 {
			rivet = math.Sqrt(1.0 - rDist*rDist)
		}

		dome = bevel*crown*0.72 + rivet*0.28
		baseElev := 0.18 + 0.56*t + 0.24*dome + (h3-0.5)*0.02
		return txscScaleHit{
			inside:    true,
			height:    txscClamp01(baseElev),
			lx:        s,
			ly:        t*2.0 - 1.0,
			edgeDist:  txscClamp01(edgeDist),
			keel:      crown,
			rivet:     rivet,
			cellHash:  h1,
			cellHash2: h2,
			cellHash3: h3,
		}

	default: // txscStyleKoi
		// Smooth rounded cycloid fish scale (semicircular fan tip).
		if t < 0.38 {
			halfProfile = 0.92 + 0.06*(t/0.38)
		} else {
			uTip := (t - 0.38) / 0.62
			halfProfile = 0.98 * math.Sqrt(math.Max(0.0, 1.0-uTip*uTip))
		}
		if absS > halfProfile {
			return txscScaleHit{}
		}
		edgeDist := (halfProfile - absS) / math.Max(0.08, halfProfile)
		edgeDist = math.Min(edgeDist, (1.0-t)*2.2)

		// Soft pillowy cycloid dome.
		rad := math.Sqrt(s*s + (t-0.42)*(t-0.42)*1.1)
		dome = math.Cos(txscClamp01(rad) * math.Pi * 0.5)
		bevel := txscSmoothstep(0.0, 0.22, edgeDist)
		baseElev := 0.18 + 0.54*t + 0.22*(0.4+0.6*bevel)*dome + (h3-0.5)*0.02
		return txscScaleHit{
			inside:    true,
			height:    txscClamp01(baseElev),
			lx:        s,
			ly:        t*2.0 - 1.0,
			edgeDist:  txscClamp01(edgeDist),
			keel:      dome,
			cellHash:  h1,
			cellHash2: h2,
			cellHash3: h3,
		}
	}
}

func txscEvalCrevice(style txscStyle, fineNoise, medNoise, wear float64) txscSample {
	switch style {
	case txscStyleArmor:
		// Dark oiled leather backing / oxidized gap between lamellae.
		v := 0.07 + 0.05*fineNoise + 0.03*medNoise
		return txscSample{
			r:         v * 1.15,
			g:         v * 0.98,
			b:         v * 0.86,
			height:    0.05 + 0.04*fineNoise,
			roughness: txscClamp01(0.78 + 0.14*fineNoise - 0.05*wear),
			metallic:  0.08 + 0.06*medNoise,
			ao:        0.16 + 0.08*fineNoise,
			covered:   false,
		}
	case txscStyleKoi:
		// Deep shadowed under-skin between fish scales.
		v := 0.14 + 0.06*fineNoise
		return txscSample{
			r:         v * 1.05,
			g:         v * 0.92,
			b:         v * 0.85,
			height:    0.08 + 0.03*fineNoise,
			roughness: 0.34 + 0.10*fineNoise,
			metallic:  0.02,
			ao:        0.28 + 0.08*fineNoise,
			covered:   false,
		}
	default: // dragon
		// Dark recessed leathery hide with fine pebble grain.
		v := 0.06 + 0.045*fineNoise + 0.025*medNoise
		return txscSample{
			r:         v * 1.18,
			g:         v * 0.82,
			b:         v * 0.72,
			height:    0.04 + 0.04*fineNoise,
			roughness: txscClamp01(0.82 + 0.12*fineNoise),
			metallic:  0.03,
			ao:        0.14 + 0.08*fineNoise,
			covered:   false,
		}
	}
}

func txscShadeDragon(u, v float64, hit txscScaleHit, baseAO, fineNoise, medNoise, macroNoise float64, opts txscOptions) txscSample {
	// Radiating micro-vein striations from central keel + keratin growth rings.
	veinPhase := math.Abs(hit.lx)*16.0 - hit.ly*5.0 + fineNoise*2.2
	veins := 0.5 + 0.5*math.Sin(veinPhase*math.Pi)
	rings := 0.5 + 0.5*math.Sin((hit.ly*7.5+medNoise*0.8)*math.Pi)
	microH := (veins-0.5)*0.045 + (rings-0.5)*0.025 + (fineNoise-0.5)*0.03

	height := txscClamp01(hit.height + microH)

	// Rich wyrm crimson-obsidian core with warm bronze/emerald iridescent sheen along keel & rim.
	scaleVar := (hit.cellHash - 0.5) * 0.16
	baseR := 0.30 + 0.16*hit.keel + 0.08*macroNoise + scaleVar
	baseG := 0.09 + 0.07*hit.keel + 0.05*hit.cellHash2 + 0.04*medNoise
	baseB := 0.08 + 0.05*hit.cellHash3 + 0.03*fineNoise

	// Subtle iridescent rim/keel highlight (bronze-emerald shift).
	irid := txscSmoothstep(0.45, 0.95, hit.keel) * (0.4 + 0.6*hit.edgeDist)
	baseR += 0.10 * irid
	baseG += 0.11 * irid * (0.4 + 0.6*hit.cellHash2)
	baseB += 0.08 * irid * (0.3 + 0.7*hit.cellHash3)

	// Edge wear / keratin abrasion along exposed keel and tip margins.
	edgeWear := opts.Wear * txscClamp01(hit.keel*0.65+(1.0-hit.edgeDist)*0.55) * (0.45 + 0.55*fineNoise)
	baseR = txscLerp(baseR, 0.54, edgeWear*0.42)
	baseG = txscLerp(baseG, 0.36, edgeWear*0.42)
	baseB = txscLerp(baseB, 0.24, edgeWear*0.42)

	// Darken crevices and tucked roots by AO.
	aoShade := 0.42 + 0.58*baseAO
	r := txscClamp01(baseR * aoShade)
	g := txscClamp01(baseG * aoShade)
	b := txscClamp01(baseB * aoShade)

	// Satin keratin roughness, smoother along polished keel, rougher in veins/wear.
	rough := 0.42 - 0.16*hit.keel + 0.10*(1.0-veins) + 0.12*edgeWear + (1.0-baseAO)*0.22
	metal := 0.06 + 0.16*irid + 0.04*hit.keel

	return txscSample{
		r:         r,
		g:         g,
		b:         b,
		height:    height,
		roughness: txscClamp01(rough),
		metallic:  txscClamp01(metal),
		ao:        txscClamp01(baseAO * (0.90 + 0.10*veins)),
		covered:   true,
	}
}

func txscShadeArmor(u, v float64, hit txscScaleHit, baseAO, fineNoise, medNoise float64, opts txscOptions) txscSample {
	// Directional brushed metal anisotropy (horizontal grain across each lamella, strictly periodic on torus).
	brush := txscPeriodicFBM(u, v, txscMaxInt(2, opts.Cols/2), opts.Rows*16, 2, opts.Seed+509)
	dimple := (medNoise - 0.5) * 0.03
	microH := (brush-0.5)*0.025 + dimple

	height := txscClamp01(hit.height + microH)

	// Forged gunmetal steel with subtle antique bronze/brass patina variation per plate.
	bronzeMix := 0.18 + 0.22*hit.cellHash2
	steelR, steelG, steelB := 0.48, 0.50, 0.53
	bronzeR, bronzeG, bronzeB := 0.56, 0.44, 0.28

	baseR := txscLerp(steelR, bronzeR, bronzeMix) + (hit.cellHash-0.5)*0.06
	baseG := txscLerp(steelG, bronzeG, bronzeMix) + (hit.cellHash-0.5)*0.05
	baseB := txscLerp(steelB, bronzeB, bronzeMix) + (hit.cellHash-0.5)*0.05

	// Bright burnished edge wear along beveled rim and hammered rivet crown.
	rimMask := txscSmoothstep(0.24, 0.02, hit.edgeDist)
	wearMask := txscClamp01(opts.Wear*(rimMask*0.85+hit.rivet*0.75) + (brush-0.5)*0.18*opts.Wear)
	baseR = txscLerp(baseR, 0.78, wearMask*0.65)
	baseG = txscLerp(baseG, 0.79, wearMask*0.65)
	baseB = txscLerp(baseB, 0.81, wearMask*0.65)

	// Subtle grime/oxidation tucked under the upper scale shadow.
	grime := txscClamp01((1.0 - baseAO) * (0.55 + 0.45*fineNoise) * (0.35 + 0.65*opts.Wear))
	baseR = txscLerp(baseR, 0.16, grime*0.65)
	baseG = txscLerp(baseG, 0.13, grime*0.65)
	baseB = txscLerp(baseB, 0.10, grime*0.65)

	// Rivet ring contact shadow around the boss base.
	rivetAO := 1.0
	if hit.rivet > 0.0 && hit.rivet < 0.42 {
		rivetAO = 0.76 + 0.24*(hit.rivet/0.42)
	}
	aoVal := txscClamp01(baseAO * rivetAO)
	aoShade := 0.52 + 0.48*aoVal

	rough := 0.34 + 0.10*(brush-0.5) - 0.14*wearMask + 0.34*grime - 0.08*hit.rivet
	metal := 0.90 + 0.06*wearMask - 0.55*grime

	return txscSample{
		r:         txscClamp01(baseR * aoShade),
		g:         txscClamp01(baseG * aoShade),
		b:         txscClamp01(baseB * aoShade),
		height:    height,
		roughness: txscClamp01(rough),
		metallic:  txscClamp01(metal),
		ao:        aoVal,
		covered:   true,
	}
}

func txscShadeKoi(u, v float64, hit txscScaleHit, baseAO, fineNoise, medNoise, macroNoise float64, opts txscOptions) txscSample {
	// Fine concentric circuli (growth arcs) and faint radial striae on cycloid fish scales.
	rad := math.Sqrt(hit.lx*hit.lx + (hit.ly+0.15)*(hit.ly+0.15))
	circuli := 0.5 + 0.5*math.Sin(rad*22.0*math.Pi)
	radial := 0.5 + 0.5*math.Sin(math.Atan2(hit.ly+0.5, hit.lx)*10.0)
	microH := (circuli-0.5)*0.018 + (radial-0.5)*0.012 + (fineNoise-0.5)*0.01

	height := txscClamp01(hit.height + microH)

	// Seamless mottled Kohaku / Sanke koi markings spanning across scales:
	// pearl white base, vivid vermilion-orange patches, and deep sumi-ink black spots.
	patchOrange := txscSmoothstep(0.46-0.14*opts.Wear, 0.62-0.08*opts.Wear, macroNoise+0.12*(medNoise-0.5))
	sumiField := txscPeriodicFBM(u, v, txscMaxInt(2, opts.Cols/2), txscMaxInt(2, opts.Rows/2), 3, opts.Seed+733)
	patchBlack := txscSmoothstep(0.66-0.16*opts.Wear, 0.78-0.10*opts.Wear, sumiField)

	// Pearl ivory-white base.
	baseR, baseG, baseB := 0.90, 0.89, 0.85
	// Blend vermilion-orange koi pigment.
	baseR = txscLerp(baseR, 0.88, patchOrange)
	baseG = txscLerp(baseG, 0.26, patchOrange)
	baseB = txscLerp(baseB, 0.08, patchOrange)
	// Blend deep sumi-ink charcoal patches.
	baseR = txscLerp(baseR, 0.09, patchBlack)
	baseG = txscLerp(baseG, 0.09, patchBlack)
	baseB = txscLerp(baseB, 0.11, patchBlack)

	// Subtle per-scale organic pigment tint and pearlescent guanine rim sheen.
	tint := (hit.cellHash - 0.5) * 0.06
	rimSheen := txscSmoothstep(0.28, 0.02, hit.edgeDist) * (0.45 + 0.55*circuli)
	baseR = txscClamp01(baseR + tint + 0.10*rimSheen)
	baseG = txscClamp01(baseG + tint + 0.11*rimSheen)
	baseB = txscClamp01(baseB + tint + 0.13*rimSheen)

	aoShade := 0.58 + 0.42*baseAO

	// Damp clearcoat mucus sheen: very low roughness on wet domes, slightly softer in seams.
	rough := 0.12 + 0.07*(1.0-hit.keel) + 0.05*(1.0-circuli) + 0.16*(1.0-baseAO)
	metal := 0.02 + 0.14*rimSheen

	return txscSample{
		r:         txscClamp01(baseR * aoShade),
		g:         txscClamp01(baseG * aoShade),
		b:         txscClamp01(baseB * aoShade),
		height:    height,
		roughness: txscClamp01(rough),
		metallic:  txscClamp01(metal),
		ao:        txscClamp01(baseAO),
		covered:   true,
	}
}

func txscMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func txscWrapInt(v, period int) int {
	m := v % period
	if m < 0 {
		m += period
	}
	return m
}

func txscHash2D(x, y int, seed int64) float64 {
	h := uint64(int64(x)*374761393 + int64(y)*668265263)
	h ^= uint64(seed) * 0x9e3779b97f4a7c15
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h&0xffffffff) / float64(0x100000000)
}

func txscPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := txscWrapInt(x0, freqX)
	ix1 := txscWrapInt(x0+1, freqX)
	iy0 := txscWrapInt(y0, freqY)
	iy1 := txscWrapInt(y0+1, freqY)

	n00 := txscHash2D(ix0, iy0, seed)
	n10 := txscHash2D(ix1, iy0, seed)
	n01 := txscHash2D(ix0, iy1, seed)
	n11 := txscHash2D(ix1, iy1, seed)

	nx0 := txscLerp(n00, n10, sx)
	nx1 := txscLerp(n01, n11, sx)
	return txscLerp(nx0, nx1, sy)
}

func txscPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := 0; i < octaves; i++ {
		sum += amp * txscPeriodicNoise(u, v, fx, fy, seed+int64(i)*97)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func txscLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func txscSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := txscClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func txscClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func txscToByte(v float64) uint8 {
	return uint8(math.Round(txscClamp01(v) * 255.0))
}
