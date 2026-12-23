package text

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
	ttrctxDefaultStyle  = "saltillo"
	ttrctxDefaultSize   = 512
	ttrctxMinSize       = 32
	ttrctxMaxSize       = 4096
	ttrctxDefaultRepeat = 4
	ttrctxMinRepeat     = 1
	ttrctxMaxRepeat     = 32
	ttrctxDefaultWear   = 0.25
	ttrctxMinWear       = 0.0
	ttrctxMaxWear       = 1.0
	ttrctxDefaultSeed   = int64(1)
)

var ttrctxStyleNames = []string{
	"saltillo",
	"hexagonal",
	"quarry",
}

var TexterracottatileCommand = &clikit.Command{
	Name:    "texterracottatile",
	Summary: "Synthesize seamless procedural Mexican Saltillo, Provençal hexagonal tomette, and weathered courtyard quarry terracotta floor tile PBR texture sets",
	Define:  ttrctxDefine,
}

type ttrctxConfig struct {
	Style   string
	Size    int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB ttrctxRGB
	Wear    float64
	WearSet bool
	Seed    int64
}

type ttrctxOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type ttrctxReport struct {
	Out              string        `json:"out"`
	Style            string        `json:"style"`
	Size             int           `json:"size"`
	Repeat           int           `json:"repeat"`
	Tint             string        `json:"tint,omitempty"`
	Wear             float64       `json:"wear"`
	Seed             int64         `json:"seed"`
	Maps             ttrctxOutputs `json:"maps"`
	MeanLuminance    float64       `json:"meanLuminance"`
	MeanRoughness    float64       `json:"meanRoughness"`
	MeanAO           float64       `json:"meanAO"`
	SeamlessEdgeDiff float64       `json:"seamlessEdgeDiff"`
}

type ttrctxResult struct {
	clikit.Result
	ttrctxReport
}

type ttrctxRGB struct {
	r, g, b float64
}

type ttrctxStyleSpec struct {
	name           string
	defaultWear    float64
	normalStrength float64
	aoStrength     float64
}

type ttrctxSquareCell struct {
	idX        int
	idY        int
	localX     float64 // 0..1 within tile pitch
	localY     float64 // 0..1 within tile pitch
	edgeDist   float64 // 0 at joint center, 0.5 at tile center
	cornerDist float64 // distance to nearest tile corner (0 at corner)
	tileHash   uint64
	tileTone   float64 // 0..1 per-tile tone variation
	tileWarmth float64 // -1..1 per-tile kiln warmth shift
	tileLift   float64 // -1..1 subtle per-tile height lippage
}

type ttrctxHexCell struct {
	idC        int
	idR        int
	localX     float64 // local coords in hex units (apothem = 0.5)
	localY     float64
	edgeDist   float64 // 0 at hex boundary, 0.5 at hex center
	cornerProx float64 // 0..1 proximity to a hex vertex
	tileHash   uint64
	tileTone   float64 // 0..1 per-tile tone variation
	tileWarmth float64 // -1..1 per-tile ochre-to-rose shift
	tileLift   float64 // -1..1 subtle per-tile height lippage
}

type ttrctxMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	report    ttrctxReport
}

func ttrctxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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

	fs.StringVar(&out, "o", "", "output `directory` (writes albedo/normal/roughness/ao/height PNGs) or .png file prefix (required)")
	fs.StringVar(&style, "style", ttrctxDefaultStyle, "terracotta tile `style` ("+strings.Join(ttrctxStyleNames, ", ")+")")
	fs.IntVar(&size, "size", ttrctxDefaultSize, fmt.Sprintf("square texture resolution in `pixels` (%d..%d)", ttrctxMinSize, ttrctxMaxSize))
	fs.IntVar(&repeat, "repeat", ttrctxDefaultRepeat, fmt.Sprintf("terracotta tile `repeats` across the texture (%d..%d)", ttrctxMinRepeat, ttrctxMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint applied to the clay tile palette")
	fs.Float64Var(&wear, "wear", ttrctxDefaultWear, fmt.Sprintf("surface wear, scuffing, dust, and corner chipping `intensity` (%g..%g; uses style default when omitted)", ttrctxMinWear, ttrctxMaxWear))
	fs.Int64Var(&seed, "seed", ttrctxDefaultSeed, "deterministic integer `seed` for per-tile kiln variation and surface wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex terracottatile takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex terracottatile requires -o <dir-or-prefix.png>")
		}
		spec, err := ttrctxLookupStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := ttrctxCheckIntRange("size", size, ttrctxMinSize, ttrctxMaxSize); err != nil {
			return err
		}
		if err := ttrctxCheckIntRange("repeat", repeat, ttrctxMinRepeat, ttrctxMaxRepeat); err != nil {
			return err
		}
		if err := ttrctxCheckFloatRange("wear", wear, ttrctxMinWear, ttrctxMaxWear); err != nil {
			return err
		}

		var (
			hasTint bool
			tintRGB ttrctxRGB
			normHex string
		)
		tintTrim := strings.TrimSpace(tint)
		if tintTrim != "" {
			parsed, hexStr, err := ttrctxParseHexColor(tintTrim)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normHex = hexStr
		}

		wearSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearSet = true
			}
		})

		cfg := ttrctxConfig{
			Style:   spec.name,
			Size:    size,
			Repeat:  repeat,
			Tint:    normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			WearSet: wearSet,
			Seed:    seed,
		}

		report, err := ttrctxGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := ttrctxResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "texterracottatile"},
			ttrctxReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Out, report.Size, report.Size, report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func ttrctxCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func ttrctxCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func ttrctxLookupStyle(name string) (ttrctxStyleSpec, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "saltillo":
		return ttrctxStyleSpec{
			name:           "saltillo",
			defaultWear:    0.25,
			normalStrength: 3.6,
			aoStrength:     0.78,
		}, nil
	case "hexagonal":
		return ttrctxStyleSpec{
			name:           "hexagonal",
			defaultWear:    0.22,
			normalStrength: 3.1,
			aoStrength:     0.68,
		}, nil
	case "quarry":
		return ttrctxStyleSpec{
			name:           "quarry",
			defaultWear:    0.35,
			normalStrength: 3.9,
			aoStrength:     0.82,
		}, nil
	default:
		return ttrctxStyleSpec{}, fmt.Errorf("unknown style %q (valid: %s)", name, strings.Join(ttrctxStyleNames, ", "))
	}
}

func ttrctxParseHexColor(s string) (ttrctxRGB, string, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(clean) != 6 {
		return ttrctxRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	val, err := strconv.ParseUint(clean, 16, 32)
	if err != nil {
		return ttrctxRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return ttrctxRGB{r: r, g: g, b: b}, "#" + strings.ToLower(clean), nil
}

func ttrctxResolveOutputs(out string) ttrctxOutputs {
	lower := strings.ToLower(out)
	if strings.HasSuffix(lower, ".png") {
		stem := out[:len(out)-4]
		return ttrctxOutputs{
			Albedo:    out,
			Normal:    stem + "_normal.png",
			Roughness: stem + "_roughness.png",
			AO:        stem + "_ao.png",
			Height:    stem + "_height.png",
		}
	}
	return ttrctxOutputs{
		Albedo:    filepath.Join(out, "albedo.png"),
		Normal:    filepath.Join(out, "normal.png"),
		Roughness: filepath.Join(out, "roughness.png"),
		AO:        filepath.Join(out, "ao.png"),
		Height:    filepath.Join(out, "height.png"),
	}
}

func ttrctxGenerateFiles(out string, cfg ttrctxConfig) (ttrctxReport, error) {
	maps, err := ttrctxSynthesize(cfg)
	if err != nil {
		return ttrctxReport{}, err
	}
	paths := ttrctxResolveOutputs(out)
	if err := ttrctxWritePNG(paths.Albedo, maps.albedo); err != nil {
		return ttrctxReport{}, err
	}
	if err := ttrctxWritePNG(paths.Normal, maps.normal); err != nil {
		return ttrctxReport{}, err
	}
	if err := ttrctxWritePNG(paths.Roughness, maps.roughness); err != nil {
		return ttrctxReport{}, err
	}
	if err := ttrctxWritePNG(paths.AO, maps.ao); err != nil {
		return ttrctxReport{}, err
	}
	if err := ttrctxWritePNG(paths.Height, maps.height); err != nil {
		return ttrctxReport{}, err
	}
	maps.report.Out = out
	maps.report.Maps = paths
	return maps.report, nil
}

func ttrctxWritePNG(path string, img image.Image) error {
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

func ttrctxSynthesize(cfg ttrctxConfig) (*ttrctxMaps, error) {
	spec, err := ttrctxLookupStyle(cfg.Style)
	if err != nil {
		return nil, err
	}
	if cfg.Size < ttrctxMinSize || cfg.Size > ttrctxMaxSize {
		return nil, fmt.Errorf("size %d out of range [%d..%d]", cfg.Size, ttrctxMinSize, ttrctxMaxSize)
	}
	if cfg.Repeat < ttrctxMinRepeat || cfg.Repeat > ttrctxMaxRepeat {
		return nil, fmt.Errorf("repeat %d out of range [%d..%d]", cfg.Repeat, ttrctxMinRepeat, ttrctxMaxRepeat)
	}
	wear := spec.defaultWear
	if cfg.WearSet {
		wear = ttrctxClamp(cfg.Wear, 0, 1)
	}

	n := cfg.Size
	albedo := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughness := image.NewGray(image.Rect(0, 0, n, n))
	heightImg := image.NewGray(image.Rect(0, 0, n, n))
	heightBuf := make([]float64, n*n)
	creviceBuf := make([]float64, n*n)

	seedU := uint64(cfg.Seed) ^ 0x9e3779b97f4a7c15
	invN := 1.0 / float64(n)

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			idx := y*n + x

			var (
				col     ttrctxRGB
				rough   float64
				hVal    float64
				crevice float64
			)

			switch spec.name {
			case "saltillo":
				col, rough, hVal, crevice = ttrctxEvalSaltillo(u, v, cfg, wear, seedU)
			case "hexagonal":
				col, rough, hVal, crevice = ttrctxEvalHexagonal(u, v, cfg, wear, seedU)
			case "quarry":
				col, rough, hVal, crevice = ttrctxEvalQuarry(u, v, cfg, wear, seedU)
			}

			col.r = ttrctxClamp(col.r, 0, 1)
			col.g = ttrctxClamp(col.g, 0, 1)
			col.b = ttrctxClamp(col.b, 0, 1)
			rough = ttrctxClamp(rough, 0.04, 0.99)
			hVal = ttrctxClamp(hVal, 0, 1)
			crevice = ttrctxClamp(crevice, 0, 1)

			albedo.SetNRGBA(x, y, ttrctxRGBToNRGBA(col))
			roughness.SetGray(x, y, ttrctxFloatToGray(rough))
			heightImg.SetGray(x, y, ttrctxFloatToGray(hVal))
			heightBuf[idx] = hVal
			creviceBuf[idx] = crevice

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += rough
		}
	}

	normalImg := ttrctxBuildNormal(heightBuf, n, spec.normalStrength)
	aoImg, meanAO := ttrctxBuildAO(heightBuf, creviceBuf, n, spec.aoStrength)
	seamDiff := ttrctxEdgeDiff(albedo)

	totalPixels := float64(n * n)
	report := ttrctxReport{
		Style:            spec.name,
		Size:             n,
		Repeat:           cfg.Repeat,
		Tint:             cfg.Tint,
		Wear:             wear,
		Seed:             cfg.Seed,
		MeanLuminance:    sumLuma / totalPixels,
		MeanRoughness:    sumRough / totalPixels,
		MeanAO:           meanAO,
		SeamlessEdgeDiff: seamDiff,
	}

	return &ttrctxMaps{
		albedo:    albedo,
		normal:    normalImg,
		roughness: roughness,
		ao:        aoImg,
		height:    heightImg,
		report:    report,
	}, nil
}

// ttrctxSampleSquareGrid samples a periodic square tile grid with repeat tiles per axis.
func ttrctxSampleSquareGrid(u, v float64, repeat int, seed uint64) ttrctxSquareCell {
	fu := u - math.Floor(u)
	fv := v - math.Floor(v)
	gx := fu * float64(repeat)
	gy := fv * float64(repeat)

	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	lx := gx - float64(ix)
	ly := gy - float64(iy)

	idX := ttrctxModInt(ix, repeat)
	idY := ttrctxModInt(iy, repeat)

	dx := math.Min(lx, 1.0-lx)
	dy := math.Min(ly, 1.0-ly)
	edgeDist := math.Min(dx, dy)
	cornerDist := math.Hypot(dx, dy)

	h := ttrctxHash(uint64(idX), uint64(idY), seed^0x71b3c9e5a2d4f019)
	tone := ttrctxHashFloat(h, 1)
	warmth := ttrctxHashFloat(h, 2)*2.0 - 1.0
	lift := ttrctxHashFloat(h, 3)*2.0 - 1.0

	return ttrctxSquareCell{
		idX:        idX,
		idY:        idY,
		localX:     lx,
		localY:     ly,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		tileHash:   h,
		tileTone:   tone,
		tileWarmth: warmth,
		tileLift:   lift,
	}
}

// ttrctxHexGridDims returns the periodic column and even row counts for a seamless honeycomb lattice.
func ttrctxHexGridDims(repeat int) (cols, rows int) {
	cols = repeat
	if cols < 1 {
		cols = 1
	}
	// Choose the nearest even row count so vertical spacing approximates sqrt(3)/2 * dx
	// and odd/even half-row offsets wrap cleanly across the v=0/1 seam.
	halfRows := int(math.Round(float64(cols) / math.Sqrt(3.0)))
	if halfRows < 1 {
		halfRows = 1
	}
	rows = halfRows * 2
	return cols, rows
}

// ttrctxSampleHexGrid samples a seamlessly periodic pointy-top hexagonal lattice on [0,1)^2.
func ttrctxSampleHexGrid(u, v float64, repeat int, seed uint64) ttrctxHexCell {
	cols, rows := ttrctxHexGridDims(repeat)
	fu := u - math.Floor(u)
	fv := v - math.Floor(v)

	c0 := int(math.Round(fu * float64(cols)))
	r0 := int(math.Round(fv * float64(rows)))

	const sqrt3Half = 0.8660254037844386
	scaleX := float64(cols)
	scaleY := float64(rows) * sqrt3Half

	bestDist2 := math.MaxFloat64
	bestDX := 0.0
	bestDY := 0.0
	bestC := 0
	bestR := 0

	for dr := -1; dr <= 1; dr++ {
		r := r0 + dr
		rMod := ttrctxModInt(r, rows)
		rowShift := 0.0
		if rMod&1 == 1 {
			rowShift = 0.5
		}
		cy := float64(r) / float64(rows)
		dv := fv - cy
		dv -= math.Round(dv)
		ly := dv * scaleY

		for dc := -2; dc <= 2; dc++ {
			c := c0 + dc
			cx := (float64(c) + rowShift) / float64(cols)
			du := fu - cx
			du -= math.Round(du)
			lx := du * scaleX

			d2 := lx*lx + ly*ly
			if d2 < bestDist2 {
				bestDist2 = d2
				bestDX = lx
				bestDY = ly
				bestC = ttrctxModInt(c, cols)
				bestR = rMod
			}
		}
	}

	// Exact pointy-top regular hexagon SDF (apothem = 0.5, circumradius = 1/sqrt(3)).
	ax := math.Abs(bestDX)
	ay := math.Abs(bestDY)
	hexMetric := math.Max(ax, 0.5*ax+sqrt3Half*ay)
	edgeDist := ttrctxClamp(0.5-hexMetric, 0, 0.5)

	// Corner proximity: 0 at edge midpoints, approaches 1 near the 6 hex vertices.
	rad := math.Hypot(bestDX, bestDY)
	const circumR = 0.5773502691896257
	cornerProx := ttrctxSmoothstep(0.46, circumR, rad)

	h := ttrctxHash(uint64(bestC), uint64(bestR), seed^0x3c6ef372fe94f82b)
	tone := ttrctxHashFloat(h, 1)
	warmth := ttrctxHashFloat(h, 2)*2.0 - 1.0
	lift := ttrctxHashFloat(h, 3)*2.0 - 1.0

	return ttrctxHexCell{
		idC:        bestC,
		idR:        bestR,
		localX:     bestDX,
		localY:     bestDY,
		edgeDist:   edgeDist,
		cornerProx: cornerProx,
		tileHash:   h,
		tileTone:   tone,
		tileWarmth: warmth,
		tileLift:   lift,
	}
}

// ttrctxEvalSaltillo evaluates hand-molded Mexican Saltillo square terracotta tiles:
// warm golden-orange and burnt-sienna kiln blush, pillowed irregular edges,
// wide recessed sandy mortar joints, and satin-waxed sealer sheen.
func ttrctxEvalSaltillo(u, v float64, cfg ttrctxConfig, wear float64, seed uint64) (ttrctxRGB, float64, float64, float64) {
	// Subtle hand-molded organic edge wobble (periodic in UV).
	wobbleFreq := cfg.Repeat * 2
	if wobbleFreq < 4 {
		wobbleFreq = 4
	}
	wobbleU := (ttrctxPeriodicFBM(u, v, wobbleFreq, 3, seed^0x1101) - 0.5) * (0.022 / float64(cfg.Repeat))
	wobbleV := (ttrctxPeriodicFBM(u, v, wobbleFreq, 3, seed^0x1102) - 0.5) * (0.022 / float64(cfg.Repeat))
	cell := ttrctxSampleSquareGrid(u+wobbleU, v+wobbleV, cfg.Repeat, seed)

	// Hand-molded irregular edge jitter along the tile shoulder.
	edgeJitter := (ttrctxPeriodicFBM(u, v, cfg.Repeat*4, 3, seed^0x1103) - 0.5) * 0.028
	jointHalf := 0.068 + edgeJitter*0.45
	bevelWidth := 0.085

	// Rounded-square SDF so Saltillo corners are softly hand-rounded.
	dx := math.Abs(cell.localX-0.5) - (0.5 - jointHalf - 0.045)
	dy := math.Abs(cell.localY-0.5) - (0.5 - jointHalf - 0.045)
	ox := math.Max(dx, 0)
	oy := math.Max(dy, 0)
	insideDist := -(math.Hypot(ox, oy) + math.Min(math.Max(dx, dy), 0) - 0.045)
	effEdge := insideDist + edgeJitter*0.55

	tileMask := ttrctxSmoothstep(0.0, 0.024, effEdge)
	pillow := ttrctxSmoothstep(0.0, bevelWidth, effEdge)
	// Gentle hand-molded pillow dome across the tile face.
	centerRad := math.Hypot(cell.localX-0.5, cell.localY-0.5)
	dome := 1.0 - 0.14*ttrctxSmoothstep(0.05, 0.45, centerRad)

	// Macro clay hand-trowel undulation and fine clay grain.
	undulation := ttrctxPeriodicFBM(u, v, cfg.Repeat*3, 3, seed^0x1104)
	fineClay := ttrctxPeriodicFBM(u, v, cfg.Repeat*12, 3, seed^0x1105)
	sandGrit := ttrctxPeriodicFBM(u, v, cfg.Repeat*20, 3, seed^0x1106)
	wearNoise := ttrctxPeriodicFBM(u, v, cfg.Repeat*5, 4, seed^0x1107)

	// Warm Saltillo palette: golden-apricot, sun-baked ochre, rich terracotta, burnt sienna.
	goldenApricot := ttrctxRGB{0.78, 0.45, 0.23}
	warmTerracotta := ttrctxRGB{0.68, 0.34, 0.18}
	burntSienna := ttrctxRGB{0.53, 0.23, 0.13}
	paleKilnBlush := ttrctxRGB{0.83, 0.56, 0.34}

	tileCol := ttrctxRGBLerp(burntSienna, warmTerracotta, ttrctxSmoothstep(0.10, 0.60, cell.tileTone))
	tileCol = ttrctxRGBLerp(tileCol, goldenApricot, ttrctxSmoothstep(0.45, 0.95, cell.tileTone))

	// Kiln-blush color shifts: organic firing clouds inside each tile.
	blushField := ttrctxValueNoise2D(
		cell.localX*2.4+float64(cell.idX)*3.7+cell.tileWarmth*2.0,
		cell.localY*2.4+float64(cell.idY)*5.1,
		seed^0x1108,
	)
	blushDark := ttrctxSmoothstep(0.58, 0.90, blushField) * (0.35 + 0.25*math.Max(0, -cell.tileWarmth))
	blushLight := ttrctxSmoothstep(0.58, 0.90, 1.0-blushField) * (0.30 + 0.25*math.Max(0, cell.tileWarmth))
	tileCol = ttrctxRGBLerp(tileCol, burntSienna, blushDark)
	tileCol = ttrctxRGBLerp(tileCol, paleKilnBlush, blushLight)

	// Subtle dark mineral specks and clay micro-variation.
	speckNoise := ttrctxPeriodicNoise(u, v, cfg.Repeat*24, seed^0x1109)
	speck := ttrctxSmoothstep(0.86, 0.96, speckNoise)
	tileCol = ttrctxRGBScale(tileCol, 0.92+0.14*undulation+0.06*(fineClay-0.5))
	tileCol = ttrctxRGBLerp(tileCol, ttrctxRGB{0.26, 0.14, 0.09}, speck*0.45)

	if cfg.HasTint {
		tileCol = ttrctxApplyTint(tileCol, cfg.TintRGB, 0.65)
	}

	// Foot-traffic wear: subtle pale dusty scuffs and worn sealer on raised shoulders.
	scuffMask := wear * ttrctxSmoothstep(0.45, 0.85, wearNoise) * (0.55 + 0.45*(1.0-pillow))
	tileCol = ttrctxRGBLerp(tileCol, ttrctxRGB{0.70, 0.54, 0.40}, scuffMask*0.32)

	// Wide recessed sandy mortar joints.
	mortarCol := ttrctxRGBLerp(ttrctxRGB{0.62, 0.56, 0.47}, ttrctxRGB{0.73, 0.67, 0.57}, sandGrit)
	mortarCol = ttrctxRGBScale(mortarCol, 0.86+0.20*undulation)
	// Darken mortar slightly with dirt/wear in recessed grooves.
	mortarCol = ttrctxRGBScale(mortarCol, 1.0-0.18*wear*(1.0-sandGrit))

	col := ttrctxRGBLerp(mortarCol, tileCol, tileMask)

	// Height: wide recessed sandy mortar (~0.18..0.28) rising smoothly onto pillowed clay tiles (~0.62..0.92).
	mortarH := 0.20 + 0.08*sandGrit + 0.03*undulation
	clayH := 0.58 + 0.24*math.Pow(pillow, 0.72)*dome + 0.05*cell.tileLift + 0.04*(undulation-0.5) + 0.02*(fineClay-0.5)
	// Tiny clay pits from hand-molding & wear.
	pit := ttrctxSmoothstep(0.88, 0.98, ttrctxPeriodicNoise(u, v, cfg.Repeat*18, seed^0x110a))
	clayH -= pit * (0.04 + 0.06*wear)
	hVal := ttrctxLerp(mortarH, clayH, tileMask)

	// Roughness: satin-waxed sealer sheen on Saltillo tiles (glossier on smooth crowns,
	// slightly rougher where wear scuffs the wax), high matte roughness in sandy mortar.
	tileRough := 0.31 + 0.10*(1.0-pillow) + 0.07*(fineClay-0.5) + 0.24*scuffMask + 0.06*pit
	mortarRough := 0.86 + 0.10*sandGrit
	rough := ttrctxLerp(mortarRough, tileRough, tileMask)

	// Crevice factor for AO inside wide recessed joints.
	crevice := (1.0 - tileMask) * 0.92
	return col, rough, hVal, crevice
}

// ttrctxEvalHexagonal evaluates French Provençal hexagonal terracotta floor pavers ("tomettes"):
// tight honeycomb grid, rich rose-terracotta to ochre tile variation,
// subtle worn satin patina, and fine lime grout.
func ttrctxEvalHexagonal(u, v float64, cfg ttrctxConfig, wear float64, seed uint64) (ttrctxRGB, float64, float64, float64) {
	// Very subtle organic hand-cut wobble along hex edges.
	wobbleFreq := cfg.Repeat * 3
	if wobbleFreq < 6 {
		wobbleFreq = 6
	}
	wobbleU := (ttrctxPeriodicFBM(u, v, wobbleFreq, 2, seed^0x2201) - 0.5) * (0.008 / float64(cfg.Repeat))
	wobbleV := (ttrctxPeriodicFBM(u, v, wobbleFreq, 2, seed^0x2202) - 0.5) * (0.008 / float64(cfg.Repeat))
	cell := ttrctxSampleHexGrid(u+wobbleU, v+wobbleV, cfg.Repeat, seed)

	groutHalf := 0.028
	bevelWidth := 0.048
	edgeNoise := (ttrctxPeriodicFBM(u, v, cfg.Repeat*6, 3, seed^0x2203) - 0.5) * 0.010
	effEdge := cell.edgeDist - groutHalf + edgeNoise

	tileMask := ttrctxSmoothstep(0.0, 0.016, effEdge)
	bevel := ttrctxSmoothstep(0.0, bevelWidth, effEdge)

	clayGrain := ttrctxPeriodicFBM(u, v, cfg.Repeat*14, 3, seed^0x2204)
	patinaNoise := ttrctxPeriodicFBM(u, v, cfg.Repeat*4, 4, seed^0x2205)
	limeGrit := ttrctxPeriodicFBM(u, v, cfg.Repeat*22, 3, seed^0x2206)

	// Provençal tomette palette: dusty rose-terracotta, salmon clay, warm ochre, deep brick rose.
	deepRoseClay := ttrctxRGB{0.58, 0.25, 0.20}
	provencalRose := ttrctxRGB{0.71, 0.35, 0.25}
	warmOchre := ttrctxRGB{0.79, 0.49, 0.30}
	paleApricot := ttrctxRGB{0.84, 0.58, 0.39}

	tileCol := ttrctxRGBLerp(deepRoseClay, provencalRose, ttrctxSmoothstep(0.05, 0.55, cell.tileTone))
	tileCol = ttrctxRGBLerp(tileCol, warmOchre, ttrctxSmoothstep(0.45, 0.92, cell.tileTone))
	if cell.tileWarmth > 0.15 {
		tileCol = ttrctxRGBLerp(tileCol, paleApricot, (cell.tileWarmth-0.15)*0.45)
	} else if cell.tileWarmth < -0.15 {
		tileCol = ttrctxRGBLerp(tileCol, deepRoseClay, (-cell.tileWarmth-0.15)*0.40)
	}

	// Subtle per-tile firing gradient and fine clay pores.
	gradField := ttrctxValueNoise2D(
		cell.localX*3.2+float64(cell.idC)*4.3,
		cell.localY*3.2+float64(cell.idR)*5.7,
		seed^0x2207,
	)
	tileCol = ttrctxRGBScale(tileCol, 0.90+0.16*gradField+0.06*(clayGrain-0.5))

	if cfg.HasTint {
		tileCol = ttrctxApplyTint(tileCol, cfg.TintRGB, 0.65)
	}

	// Subtle worn satin patina: burnished warm sheen in tile interiors, pale dusty edge wear.
	centerBurnish := ttrctxSmoothstep(0.08, 0.34, cell.edgeDist) * (0.4 + 0.6*patinaNoise)
	edgeWear := wear * (1.0 - bevel) * (0.5 + 0.5*cell.cornerProx) * ttrctxSmoothstep(0.35, 0.80, patinaNoise)
	tileCol = ttrctxRGBLerp(tileCol, ttrctxRGB{0.77, 0.62, 0.50}, edgeWear*0.38)

	// Fine pale lime-cream grout.
	groutCol := ttrctxRGBLerp(ttrctxRGB{0.72, 0.68, 0.61}, ttrctxRGB{0.82, 0.78, 0.71}, limeGrit)
	groutCol = ttrctxRGBScale(groutCol, 1.0-0.22*wear*(1.0-patinaNoise))

	col := ttrctxRGBLerp(groutCol, tileCol, tileMask)

	// Height: tight recessed lime grout (~0.24..0.30) and flat-topped gently beveled hex tomettes.
	groutH := 0.24 + 0.06*limeGrit
	tileH := 0.68 + 0.16*math.Pow(bevel, 0.85) + 0.045*cell.tileLift + 0.03*(gradField-0.5) + 0.02*(clayGrain-0.5)
	tileH -= edgeWear * 0.07
	hVal := ttrctxLerp(groutH, tileH, tileMask)

	// Roughness: subtle worn satin patina (slightly smoother in burnished centers, rougher at worn edges).
	tileRough := 0.44 - 0.07*centerBurnish + 0.08*(clayGrain-0.5) + 0.22*edgeWear + 0.10*wear*(1.0-patinaNoise)
	groutRough := 0.84 + 0.10*limeGrit
	rough := ttrctxLerp(groutRough, tileRough, tileMask)

	crevice := (1.0 - tileMask) * 0.85
	return col, rough, hVal, crevice
}

// ttrctxEvalQuarry evaluates rugged unglazed dark russet-red outdoor courtyard quarry tiles:
// crisp square corners, porous matte clay grit, dusty mortar joints, and subtle chipped corner wear.
func ttrctxEvalQuarry(u, v float64, cfg ttrctxConfig, wear float64, seed uint64) (ttrctxRGB, float64, float64, float64) {
	cell := ttrctxSampleSquareGrid(u, v, cfg.Repeat, seed)

	jointHalf := 0.042
	chamferWidth := 0.028

	// Crisp geometric square edges (no hand-molded wobble).
	effEdge := cell.edgeDist - jointHalf
	tileMask := ttrctxSmoothstep(0.0, 0.010, effEdge)
	chamfer := ttrctxSmoothstep(0.0, chamferWidth, effEdge)

	// Porous clay grit, subtle extrusion striations, and outdoor dust/weathering noise.
	coarseGrit := ttrctxPeriodicFBM(u, v, cfg.Repeat*10, 4, seed^0x3301)
	finePores := ttrctxPeriodicFBM(u, v, cfg.Repeat*24, 3, seed^0x3302)
	dustField := ttrctxPeriodicFBM(u, v, cfg.Repeat*4, 4, seed^0x3303)
	chipNoise := ttrctxPeriodicFBM(u, v, cfg.Repeat*16, 3, seed^0x3304)

	// Subtle kiln extrusion direction (alternating slightly per tile for realism).
	extCoord := cell.localX
	if cell.tileHash&1 == 1 {
		extCoord = cell.localY
	}
	extrusion := ttrctxValueNoise2D(extCoord*2.0+float64(cell.idX)*2.3, float64(cell.idY)*3.1+extCoord*14.0, seed^0x3305)

	// Corner chipping mask: concentrated near crisp square corners and scaled by wear.
	cornerProx := 1.0 - ttrctxSmoothstep(0.04, 0.17, cell.cornerDist)
	edgeProx := 1.0 - ttrctxSmoothstep(0.0, 0.075, effEdge)
	chipThreshold := 0.72 - 0.34*wear
	chipMask := tileMask * (cornerProx*0.85 + edgeProx*0.25) * ttrctxSmoothstep(chipThreshold, chipThreshold+0.14, chipNoise)
	chipMask = ttrctxClamp(chipMask, 0, 1)

	// Rugged unglazed dark russet-red quarry clay palette.
	darkRusset := ttrctxRGB{0.34, 0.14, 0.10}
	ironRed := ttrctxRGB{0.44, 0.18, 0.12}
	weatheredUmber := ttrctxRGB{0.38, 0.17, 0.13}
	rawClayInterior := ttrctxRGB{0.56, 0.29, 0.19}

	tileCol := ttrctxRGBLerp(darkRusset, ironRed, ttrctxSmoothstep(0.10, 0.88, cell.tileTone))
	if cell.tileWarmth < 0 {
		tileCol = ttrctxRGBLerp(tileCol, weatheredUmber, -cell.tileWarmth*0.40)
	}
	tileCol = ttrctxRGBScale(tileCol, 0.88+0.16*coarseGrit+0.08*(finePores-0.5)+0.04*(extrusion-0.5))

	// Dark mineral grog specks in unglazed quarry clay.
	grogSpeck := ttrctxSmoothstep(0.84, 0.96, ttrctxPeriodicNoise(u, v, cfg.Repeat*28, seed^0x3306))
	tileCol = ttrctxRGBLerp(tileCol, ttrctxRGB{0.16, 0.09, 0.07}, grogSpeck*0.50)

	if cfg.HasTint {
		tileCol = ttrctxApplyTint(tileCol, cfg.TintRGB, 0.60)
	}

	// Chipped corners expose slightly lighter raw fired clay.
	tileCol = ttrctxRGBLerp(tileCol, rawClayInterior, chipMask*0.72)

	// Courtyard dust and subtle pale efflorescence settling near joints and weathered spots.
	dustAmount := wear * (0.35 + 0.65*(1.0-chamfer)) * ttrctxSmoothstep(0.40, 0.85, dustField)
	dustCol := ttrctxRGB{0.56, 0.51, 0.45}
	tileCol = ttrctxRGBLerp(tileCol, dustCol, dustAmount*0.38)

	// Dusty warm-gray outdoor courtyard mortar joints.
	mortarCol := ttrctxRGBLerp(ttrctxRGB{0.43, 0.40, 0.36}, ttrctxRGB{0.55, 0.51, 0.46}, finePores)
	mortarCol = ttrctxRGBScale(mortarCol, 0.88+0.18*dustField)

	col := ttrctxRGBLerp(mortarCol, tileCol, tileMask)

	// Height: recessed dusty mortar (~0.18..0.28), crisp chamfered flat quarry face (~0.70..0.90),
	// with carved corner chips and porous grit micro-relief.
	mortarH := 0.18 + 0.08*finePores + 0.03*coarseGrit
	tileH := 0.70 + 0.16*chamfer + 0.04*cell.tileLift + 0.045*(coarseGrit-0.5) + 0.03*(finePores-0.5)
	tileH -= chipMask * (0.18 + 0.12*chipNoise)
	// Micro clay pores.
	pore := ttrctxSmoothstep(0.84, 0.97, 1.0-finePores)
	tileH -= pore * 0.045
	hVal := ttrctxLerp(mortarH, tileH, tileMask)

	// Roughness: porous matte unglazed clay (~0.74..0.88), rougher in chips and dusty mortar (~0.88..0.96).
	tileRough := 0.75 + 0.09*(1.0-coarseGrit) + 0.06*pore + 0.09*chipMask + 0.07*dustAmount
	mortarRough := 0.88 + 0.08*finePores
	rough := ttrctxLerp(mortarRough, tileRough, tileMask)

	crevice := (1.0-tileMask)*0.94 + chipMask*0.35
	return col, rough, hVal, crevice
}

func ttrctxBuildNormal(height []float64, n int, strength float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, n, n))
	scale := strength * float64(n) / 512.0
	if scale < strength*0.45 {
		scale = strength * 0.45
	}
	sample := func(x, y int) float64 {
		wx := ttrctxModInt(x, n)
		wy := ttrctxModInt(y, n)
		return height[wy*n+wx]
	}

	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			tl := sample(x-1, y-1)
			tc := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			bc := sample(x, y+1)
			br := sample(x+1, y+1)

			dx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			dy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -dx * scale
			ny := -dy * scale
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			out.SetNRGBA(x, y, color.NRGBA{
				R: ttrctxFloatToByte(0.5 + 0.5*nx),
				G: ttrctxFloatToByte(0.5 + 0.5*ny),
				B: ttrctxFloatToByte(0.5 + 0.5*nz),
				A: 255,
			})
		}
	}
	return out
}

func ttrctxBuildAO(height, crevice []float64, n int, strength float64) (*image.Gray, float64) {
	out := image.NewGray(image.Rect(0, 0, n, n))
	radii := []int{1, 2, 4}
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			idx := y*n + x
			h0 := height[idx]
			occ := 0.0
			for _, r := range radii {
				localHigher := 0.0
				for _, off := range offsets {
					wx := ttrctxModInt(x+off[0]*r, n)
					wy := ttrctxModInt(y+off[1]*r, n)
					dh := height[wy*n+wx] - h0
					if dh > 0 {
						localHigher += dh
					}
				}
				occ += localHigher / float64(len(offsets))
			}
			occ = occ / float64(len(radii))
			aoVal := 1.0 - strength*(occ*2.4+crevice[idx]*0.55)
			aoVal = ttrctxClamp(aoVal, 0.15, 1.0)
			out.SetGray(x, y, ttrctxFloatToGray(aoVal))
			sumAO += aoVal
		}
	}
	return out, sumAO / float64(n*n)
}

func ttrctxEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
	}
	return sum / (float64(w+h) * 3.0 * 255.0)
}

func ttrctxPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	amp := 0.5
	norm := 0.0
	total := 0.0
	period := basePeriod
	for o := 0; o < octaves; o++ {
		total += amp * ttrctxPeriodicNoise(u, v, period, seed+uint64(o)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func ttrctxPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	px := u * float64(period)
	py := v * float64(period)
	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	fx := px - float64(x0)
	fy := py - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := ttrctxModInt(x0, period)
	iy0 := ttrctxModInt(y0, period)
	ix1 := ttrctxModInt(x0+1, period)
	iy1 := ttrctxModInt(y0+1, period)

	v00 := ttrctxHashFloat(ttrctxHash(uint64(ix0), uint64(iy0), seed), 0)
	v10 := ttrctxHashFloat(ttrctxHash(uint64(ix1), uint64(iy0), seed), 0)
	v01 := ttrctxHashFloat(ttrctxHash(uint64(ix0), uint64(iy1), seed), 0)
	v11 := ttrctxHashFloat(ttrctxHash(uint64(ix1), uint64(iy1), seed), 0)

	nx0 := ttrctxLerp(v00, v10, sx)
	nx1 := ttrctxLerp(v01, v11, sx)
	return ttrctxLerp(nx0, nx1, sy)
}

func ttrctxValueNoise2D(x, y float64, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	v00 := ttrctxHashFloat(ttrctxHash(uint64(x0), uint64(y0), seed), 0)
	v10 := ttrctxHashFloat(ttrctxHash(uint64(x0+1), uint64(y0), seed), 0)
	v01 := ttrctxHashFloat(ttrctxHash(uint64(x0), uint64(y0+1), seed), 0)
	v11 := ttrctxHashFloat(ttrctxHash(uint64(x0+1), uint64(y0+1), seed), 0)

	return ttrctxLerp(ttrctxLerp(v00, v10, sx), ttrctxLerp(v01, v11, sx), sy)
}

func ttrctxHash(a, b, c uint64) uint64 {
	h := a*0x9e3779b97f4a7c15 ^ b*0xbf58476d1ce4e5b9 ^ c*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func ttrctxHashFloat(h, salt uint64) float64 {
	x := ttrctxHash(h, salt, 0x517cc1b727220a95)
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func ttrctxModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func ttrctxClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ttrctxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ttrctxSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := ttrctxClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func ttrctxRGBLerp(a, b ttrctxRGB, t float64) ttrctxRGB {
	return ttrctxRGB{
		r: ttrctxLerp(a.r, b.r, t),
		g: ttrctxLerp(a.g, b.g, t),
		b: ttrctxLerp(a.b, b.b, t),
	}
}

func ttrctxRGBScale(c ttrctxRGB, s float64) ttrctxRGB {
	return ttrctxRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func ttrctxApplyTint(base, tint ttrctxRGB, strength float64) ttrctxRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 0.04 {
		scale = ttrctxClamp(baseLuma/tintLuma, 0.55, 1.45)
	}
	target := ttrctxRGB{
		r: ttrctxClamp(tint.r*scale, 0, 1),
		g: ttrctxClamp(tint.g*scale, 0, 1),
		b: ttrctxClamp(tint.b*scale, 0, 1),
	}
	return ttrctxRGBLerp(base, target, strength)
}

func ttrctxFloatToByte(v float64) uint8 {
	return uint8(math.Round(ttrctxClamp(v, 0, 1) * 255.0))
}

func ttrctxFloatToGray(v float64) color.Gray {
	return color.Gray{Y: ttrctxFloatToByte(v)}
}

func ttrctxRGBToNRGBA(c ttrctxRGB) color.NRGBA {
	return color.NRGBA{
		R: ttrctxFloatToByte(c.r),
		G: ttrctxFloatToByte(c.g),
		B: ttrctxFloatToByte(c.b),
		A: 255,
	}
}
