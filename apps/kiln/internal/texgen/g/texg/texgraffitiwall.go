package texg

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
	tgrfwDefaultSize   = 512
	tgrfwMinSize       = 16
	tgrfwMaxSize       = 4096
	tgrfwDefaultStyle  = "concrete"
	tgrfwDefaultRepeat = 2
	tgrfwMinRepeat     = 1
	tgrfwMaxRepeat     = 16
	tgrfwDefaultWear   = 0.35
	tgrfwMinWear       = 0.0
	tgrfwMaxWear       = 1.0
	tgrfwDefaultSeed   = int64(1)
)

var tgrfwStyles = []string{"concrete", "brick", "subway"}

var TexgraffitiwallCommand = &clikit.Command{
	Name:    "texgraffitiwall",
	Summary: "Synthesize seamless procedural urban graffiti concrete wall, street-art alley brick wall, and tagged glossy subway tile PBR texture sets",
	Define:  tgrfwDefine,
}

type tgrfwOptions struct {
	Out    string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tgrfwReport struct {
	Out              string  `json:"out"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	PaintCoverage    float64 `json:"paintCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tgrfwResult struct {
	clikit.Result
	tgrfwReport
}

type tgrfwRGB struct {
	r, g, b float64
}

type tgrfwMaps struct {
	width     int
	height    int
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	heightImg *image.NRGBA
	report    tgrfwReport
}

type tgrfwRNG struct {
	state uint64
}

func tgrfwNewRNG(seed int64) *tgrfwRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &tgrfwRNG{state: s}
}

func (r *tgrfwRNG) nextUint64() uint64 {
	r.state += 0x9E3779B97F4A7C15
	z := r.state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func (r *tgrfwRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *tgrfwRNG) rangeFloat(lo, hi float64) float64 {
	return lo + (hi-lo)*r.nextFloat()
}

func (r *tgrfwRNG) nextInt(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.nextUint64() % uint64(n))
}

type tgrfwSeg struct {
	ax, ay float64
	bx, by float64
	rad    float64
}

type tgrfwStroke struct {
	segs        []tgrfwSeg
	color       tgrfwRGB
	outline     tgrfwRGB
	hasOutline  bool
	outlineW    float64
	oversprayW  float64
	opacity     float64
	paintRough  float64
	paintThick  float64
	isNeon      bool
	highlightOn bool
}

type tgrfwDrip struct {
	x       float64
	yStart  float64
	length  float64
	width   float64
	color   tgrfwRGB
	rough   float64
	opacity float64
}

type tgrfwSplatter struct {
	x, y    float64
	rad     float64
	color   tgrfwRGB
	rough   float64
	opacity float64
}

type tgrfwGraffitiScene struct {
	strokes   []tgrfwStroke
	drips     []tgrfwDrip
	splatters []tgrfwSplatter
}

type tgrfwSurfaceSample struct {
	albedo    tgrfwRGB
	height    float64
	roughness float64
	crevice   float64 // 0 on raised face, 1 in deep mortar/grout/seam
}

func tgrfwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png; required)")
	fs.StringVar(&styleStr, "style", tgrfwDefaultStyle, "graffiti wall `style` ("+strings.Join(tgrfwStyles, ", ")+")")
	size := clikit.SizeVar(fs, tgrfwDefaultSize, tgrfwMinSize, tgrfwMaxSize)
	fs.IntVar(&repeat, "repeat", tgrfwDefaultRepeat, fmt.Sprintf("integer tile `repeat` count for panels, bricks, or tiles (%d..%d)", tgrfwMinRepeat, tgrfwMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for graffiti accent palette")
	fs.Float64Var(&wear, "wear", tgrfwDefaultWear, fmt.Sprintf("weathering, flaking paint, grime streaks, and crack `intensity` (%g..%g)", tgrfwMinWear, tgrfwMaxWear))
	fs.Int64Var(&seed, "seed", tgrfwDefaultSeed, "deterministic integer `seed` for tags, drips, and surface distress")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex graffitiwall takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex graffitiwall requires -o <directory>")
		}

		style, err := tgrfwParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tgrfwCheckIntRange("repeat", repeat, tgrfwMinRepeat, tgrfwMaxRepeat); err != nil {
			return err
		}
		if err := tgrfwCheckFloatRange("wear", wear, tgrfwMinWear, tgrfwMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tgrfwParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tgrfwOptions{
			Out:    outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tgrfwGenerateDir(opts)
		if err != nil {
			return err
		}

		doc := tgrfwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texgraffitiwall"},
			tgrfwReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, paint=%.4f, seam=%.4f)\n",
				report.Out, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.PaintCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tgrfwParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "concrete", "brick", "subway":
		return v, nil
	default:
		return "", fmt.Errorf("expected concrete, brick, or subway, got %q", s)
	}
}

func tgrfwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tgrfwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tgrfwParseHexColor(s string) (tgrfwRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tgrfwRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tgrfwRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tgrfwRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tgrfwGenerateDir(opts tgrfwOptions) (tgrfwReport, error) {
	maps, err := tgrfwSynthesize(opts)
	if err != nil {
		return tgrfwReport{}, err
	}

	if err := os.MkdirAll(opts.Out, 0o755); err != nil {
		return tgrfwReport{}, fmt.Errorf("create output directory %s: %w", opts.Out, err)
	}

	albedoPath := filepath.Join(opts.Out, "albedo.png")
	normalPath := filepath.Join(opts.Out, "normal.png")
	roughnessPath := filepath.Join(opts.Out, "roughness.png")
	aoPath := filepath.Join(opts.Out, "ao.png")
	heightPath := filepath.Join(opts.Out, "height.png")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.heightImg},
	}
	for _, f := range files {
		if err := tgrfwWritePNG(f.path, f.img); err != nil {
			return tgrfwReport{}, err
		}
	}

	report := maps.report
	report.Out = opts.Out
	report.Albedo = albedoPath
	report.Normal = normalPath
	report.Roughness = roughnessPath
	report.AO = aoPath
	report.Height = heightPath
	return report, nil
}

func tgrfwWritePNG(path string, img *image.NRGBA) error {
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

func tgrfwSynthesize(opts tgrfwOptions) (*tgrfwMaps, error) {
	var tintColor tgrfwRGB
	hasTint := false
	if opts.Tint != "" {
		c, err := tgrfwParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	w, hgt := opts.Width, opts.Height
	scene := tgrfwBuildGraffitiScene(opts.Style, opts.Repeat, opts.Wear, opts.Seed, tintColor, hasTint)

	heightField := make([]float64, w*hgt)
	roughField := make([]float64, w*hgt)
	creviceField := make([]float64, w*hgt)
	albedoField := make([]tgrfwRGB, w*hgt)

	var sumLuma, sumLumaSq, sumHeight, sumRough, sumPaint float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(hgt)
	wear := opts.Wear
	seed := opts.Seed

	for y := 0; y < hgt; y++ {
		v := (float64(y) + 0.5) * invH
		rowOff := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW

			var base tgrfwSurfaceSample
			switch opts.Style {
			case "concrete":
				base = tgrfwSampleConcrete(u, v, opts.Repeat, wear, seed)
			case "brick":
				base = tgrfwSampleBrick(u, v, opts.Repeat, wear, seed)
			case "subway":
				base = tgrfwSampleSubway(u, v, opts.Repeat, wear, seed)
			}

			col, h, rough, paintAlpha := tgrfwCompositeGraffiti(u, v, opts.Style, wear, seed, base, scene)

			// Apply subtle urban vertical rain/exhaust grime over both wall and graffiti.
			grimeStreak := tgrfwPeriodicFBM(u, v, 8*opts.Repeat, 2*opts.Repeat, 3, seed+7103)
			grimeFine := tgrfwPeriodicFBM(u, v, 16, 16, 3, seed+7159)
			grimeMask := tgrfwClamp01((grimeStreak*0.65+grimeFine*0.35-0.42)*1.6) * (0.12 + 0.55*wear)
			if opts.Style == "subway" {
				// Subway grime pools more heavily near grout seams.
				grimeMask = tgrfwClamp01(grimeMask*(0.65+0.95*base.crevice) + base.crevice*0.20*wear)
			}
			grimeCol := tgrfwRGB{0.14, 0.13, 0.12}
			col = tgrfwLerpRGB(col, grimeCol, grimeMask*0.58)
			rough = tgrfwClamp01(rough + grimeMask*(0.22*(1.0-rough)))

			idx := rowOff + x
			albedoField[idx] = tgrfwClampRGB(col)
			heightField[idx] = tgrfwClamp01(h)
			roughField[idx] = tgrfwClamp01(rough)
			creviceField[idx] = tgrfwClamp01(base.crevice)

			luma := tgrfwLuminance(albedoField[idx])
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += heightField[idx]
			sumRough += roughField[idx]
			if paintAlpha > 0.25 {
				sumPaint += 1.0
			}
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, hgt))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, hgt))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, hgt))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, hgt))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, hgt))

	normalStrength := 3.8
	switch opts.Style {
	case "brick":
		normalStrength = 5.4
	case "subway":
		normalStrength = 4.6
	}

	var sumAO float64
	aoRadius1 := max(1, min(w, hgt)/64)
	aoRadius2 := max(2, min(w, hgt)/24)

	for y := 0; y < hgt; y++ {
		ym := (y - 1 + hgt) % hgt
		yp := (y + 1) % hgt
		rowOff := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := rowOff + x

			c := albedoField[idx]
			tgrfwSetPixel(albedoImg, x, y, tgrfwToByte(c.r), tgrfwToByte(c.g), tgrfwToByte(c.b))

			hb := tgrfwToByte(heightField[idx])
			tgrfwSetPixel(heightImg, x, y, hb, hb, hb)

			rb := tgrfwToByte(roughField[idx])
			tgrfwSetPixel(roughImg, x, y, rb, rb, rb)

			// 3x3 periodic Sobel normal map.
			hTL := heightField[ym*w+xm]
			hT := heightField[ym*w+x]
			hTR := heightField[ym*w+xp]
			hL := heightField[y*w+xm]
			hR := heightField[y*w+xp]
			hBL := heightField[yp*w+xm]
			hB := heightField[yp*w+x]
			hBR := heightField[yp*w+xp]

			dx := (hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)
			dy := (hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)

			nx := -dx * normalStrength
			ny := -dy * normalStrength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			tgrfwSetPixel(
				normalImg, x, y,
				tgrfwToByte(nx*0.5+0.5),
				tgrfwToByte(ny*0.5+0.5),
				tgrfwToByte(nz*0.5+0.5),
			)

			// Multi-scale toroidal cavity + crevice AO.
			hc := heightField[idx]
			avg1 := 0.25 * (heightField[y*w+((x+aoRadius1)%w)] +
				heightField[y*w+((x-aoRadius1+w)%w)] +
				heightField[((y+aoRadius1)%hgt)*w+x] +
				heightField[((y-aoRadius1+hgt)%hgt)*w+x])
			avg2 := 0.25 * (heightField[y*w+((x+aoRadius2)%w)] +
				heightField[y*w+((x-aoRadius2+w)%w)] +
				heightField[((y+aoRadius2)%hgt)*w+x] +
				heightField[((y-aoRadius2+hgt)%hgt)*w+x])

			cavity := math.Max(0, avg1-hc)*1.4 + math.Max(0, avg2-hc)*0.85
			ao := tgrfwClamp(1.0-cavity-creviceField[idx]*0.42, 0.18, 1.0)
			sumAO += ao
			ab := tgrfwToByte(ao)
			tgrfwSetPixel(aoImg, x, y, ab, ab, ab)
		}
	}

	totalPx := float64(w * hgt)
	meanLuma := sumLuma / totalPx
	variance := math.Max(0, sumLumaSq/totalPx-meanLuma*meanLuma)
	seamDiff := tgrfwMeasureSeamDiff(albedoImg)

	report := tgrfwReport{
		Resolution:       [2]int{w, hgt},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    tgrfwRound4(meanLuma),
		ContrastStdDev:   tgrfwRound4(math.Sqrt(variance)),
		MeanHeight:       tgrfwRound4(sumHeight / totalPx),
		MeanRoughness:    tgrfwRound4(sumRough / totalPx),
		MeanAO:           tgrfwRound4(sumAO / totalPx),
		PaintCoverage:    tgrfwRound4(sumPaint / totalPx),
		SeamlessEdgeDiff: tgrfwRound4(seamDiff),
	}
	if w == hgt {
		report.Size = w
	}

	return &tgrfwMaps{
		width:     w,
		height:    hgt,
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		heightImg: heightImg,
		report:    report,
	}, nil
}

// tgrfwSampleConcrete synthesizes a poured urban overpass concrete wall with
// formwork panel joints, tie-bolt dimples, aggregate pores, and mineral mottling.
func tgrfwSampleConcrete(u, v float64, repeat int, wear float64, seed int64) tgrfwSurfaceSample {
	px := repeat
	py := repeat

	// Formwork panel seams (periodic on [0,1)).
	pu := math.Mod(u*float64(px), 1.0)
	pv := math.Mod(v*float64(py), 1.0)
	distU := math.Min(pu, 1.0-pu)
	distV := math.Min(pv, 1.0-pv)

	seamW := 0.012
	seamU := 1.0 - tgrfwSmoothstep(seamW*0.35, seamW, distU)
	seamV := 1.0 - tgrfwSmoothstep(seamW*0.35, seamW, distV)
	seam := math.Max(seamU, seamV)

	// Circular form-tie holes at panel quarter points.
	tieHole := 0.0
	for _, tx := range []float64{0.25, 0.75} {
		for _, ty := range []float64{0.25, 0.75} {
			du := pu - tx
			dv := pv - ty
			d := math.Sqrt(du*du + dv*dv)
			h := 1.0 - tgrfwSmoothstep(0.014, 0.028, d)
			if h > tieHole {
				tieHole = h
			}
		}
	}

	// Macro mineral mottling and fine aggregate grain.
	macro := tgrfwPeriodicFBM(u, v, 3*repeat, 3*repeat, 4, seed+101)
	mid := tgrfwPeriodicFBM(u, v, 10*repeat, 10*repeat, 3, seed+211)
	fine := tgrfwPeriodicFBM(u, v, 32*repeat, 32*repeat, 2, seed+307)
	f1, _, _ := tgrfwPeriodicVoronoi(u, v, 18*repeat, 18*repeat, 0.85, seed+409)
	pores := 1.0 - tgrfwSmoothstep(0.05, 0.17, f1)

	// Subtle weathering spall patches at higher wear.
	spallNoise := tgrfwPeriodicFBM(u, v, 6*repeat, 6*repeat, 3, seed+521)
	spall := tgrfwSmoothstep(0.76-0.24*wear, 0.88-0.20*wear, spallNoise) * wear

	baseTone := 0.43 + (macro-0.5)*0.14 + (mid-0.5)*0.07 + (fine-0.5)*0.04
	warmShift := (tgrfwPeriodicNoise(u, v, 4*repeat, 4*repeat, seed+613) - 0.5) * 0.03
	col := tgrfwRGB{
		r: baseTone + warmShift,
		g: baseTone + warmShift*0.4,
		b: baseTone - warmShift*0.6 + 0.008,
	}

	// Darken seams, tie holes, pores, and weathered spalls.
	col = tgrfwLerpRGB(col, tgrfwRGB{0.22, 0.22, 0.23}, seam*0.65)
	col = tgrfwLerpRGB(col, tgrfwRGB{0.18, 0.18, 0.19}, tieHole*0.72)
	col = tgrfwLerpRGB(col, tgrfwRGB{0.28, 0.28, 0.29}, pores*0.32)
	col = tgrfwLerpRGB(col, tgrfwRGB{0.34, 0.32, 0.30}, spall*0.50)

	height := 0.56 + (macro-0.5)*0.08 + (mid-0.5)*0.06 + (fine-0.5)*0.04
	height -= seam*0.18 + tieHole*0.22 + pores*0.09 + spall*0.12

	rough := 0.85 + (mid-0.5)*0.07 + seam*0.07 + pores*0.06 + wear*0.05
	crevice := tgrfwClamp01(seam*0.85 + tieHole*0.90 + pores*0.25 + spall*0.35)

	return tgrfwSurfaceSample{
		albedo:    tgrfwClampRGB(col),
		height:    tgrfwClamp01(height),
		roughness: tgrfwClamp(rough, 0.72, 0.98),
		crevice:   crevice,
	}
}

// tgrfwSampleBrick synthesizes a running-bond urban alley red-brown brick wall
// with recessed sandy mortar joints, beveled/chipped brick edges, and clay texture.
func tgrfwSampleBrick(u, v float64, repeat int, wear float64, seed int64) tgrfwSurfaceSample {
	cols := repeat * 4
	rows := repeat * 8 // Even count guarantees seamless vertical running-bond wrap.

	fy := v * float64(rows)
	row := int(math.Floor(fy)) % rows
	if row < 0 {
		row += rows
	}
	ly := fy - math.Floor(fy)

	// Half-brick horizontal stagger on odd rows.
	rowOffset := 0.0
	if row%2 == 1 {
		rowOffset = 0.5
	}
	fx := u*float64(cols) + rowOffset
	colIdx := int(math.Floor(fx)) % cols
	if colIdx < 0 {
		colIdx += cols
	}
	lx := fx - math.Floor(fx)

	// Slight organic mortar wobble using low-amplitude periodic noise.
	wobbleX := (tgrfwPeriodicNoise(u, v, cols*2, rows*2, seed+809) - 0.5) * (0.018 + 0.022*wear)
	wobbleY := (tgrfwPeriodicNoise(u, v, cols*2, rows*2, seed+827) - 0.5) * (0.025 + 0.030*wear)

	mortarX := 0.055
	mortarY := 0.115
	dx := math.Min(lx, 1.0-lx) + wobbleX
	dy := math.Min(ly, 1.0-ly) + wobbleY

	bevelX := tgrfwSmoothstep(mortarX, mortarX+0.055, dx)
	bevelY := tgrfwSmoothstep(mortarY, mortarY+0.095, dy)
	brickMask := bevelX * bevelY

	// Per-brick deterministic color & height variation.
	bHash1 := tgrfwHash2D(colIdx, row, seed+907)
	bHash2 := tgrfwHash2D(colIdx, row, seed+941)
	bHash3 := tgrfwHash2D(colIdx, row, seed+977)

	clayFine := tgrfwPeriodicFBM(u, v, cols*4, rows*4, 3, seed+1013)
	clayMacro := tgrfwPeriodicFBM(u, v, repeat*4, repeat*4, 3, seed+1061)

	// Alley red-brown / terracotta / burnt-kiln palette.
	brickR := 0.44 + bHash1*0.16 + (clayFine-0.5)*0.08 - bHash2*0.08
	brickG := 0.21 + bHash1*0.07 + (clayFine-0.5)*0.05 - bHash2*0.05
	brickB := 0.15 + bHash3*0.05 + (clayFine-0.5)*0.04 - bHash2*0.04
	// Occasional dark kiln-fired clinker brick.
	if bHash2 > 0.82 {
		brickR *= 0.68
		brickG *= 0.68
		brickB *= 0.72
	}
	brickCol := tgrfwRGB{brickR, brickG, brickB}

	// Sandy dusty urban mortar.
	mortarGrain := tgrfwPeriodicFBM(u, v, cols*6, rows*6, 2, seed+1109)
	mortarTone := 0.46 + (mortarGrain-0.5)*0.12 - wear*0.10
	mortarCol := tgrfwRGB{mortarTone * 1.02, mortarTone * 0.98, mortarTone * 0.91}

	// Edge chipping increases with wear.
	chipNoise := tgrfwPeriodicFBM(u, v, cols*5, rows*5, 2, seed+1163)
	edgeBand := brickMask * (1.0 - brickMask) * 4.0
	chip := edgeBand * tgrfwSmoothstep(0.60-0.25*wear, 0.82-0.20*wear, chipNoise) * wear

	col := tgrfwLerpRGB(mortarCol, brickCol, brickMask)
	col = tgrfwLerpRGB(col, tgrfwRGB{0.34, 0.24, 0.19}, chip*0.55)
	// Subtle macro dampness variation.
	col = tgrfwLerpRGB(col, tgrfwRGB{0.16, 0.14, 0.13}, (1.0-clayMacro)*0.18*wear)

	brickHeight := 0.68 + (bHash3-0.5)*0.10 + (clayFine-0.5)*0.07 - chip*0.14
	mortarHeight := 0.20 + (mortarGrain-0.5)*0.05 - wear*0.04
	height := tgrfwLerp(mortarHeight, brickHeight, brickMask)

	brickRough := 0.79 + (clayFine-0.5)*0.09 + wear*0.06
	mortarRough := 0.93 + (mortarGrain-0.5)*0.04
	rough := tgrfwLerp(mortarRough, brickRough, brickMask)

	crevice := tgrfwClamp01((1.0 - brickMask) + chip*0.35)

	return tgrfwSurfaceSample{
		albedo:    tgrfwClampRGB(col),
		height:    tgrfwClamp01(height),
		roughness: tgrfwClamp(rough, 0.68, 0.98),
		crevice:   crevice,
	}
}

// tgrfwSampleSubway synthesizes a grimy cream-white glossy ceramic subway tile
// station wall with beveled tile faces, stained grout seams, and glaze cracks.
func tgrfwSampleSubway(u, v float64, repeat int, wear float64, seed int64) tgrfwSurfaceSample {
	cols := repeat * 4
	rows := repeat * 8 // Even count guarantees seamless vertical running-bond wrap.

	fy := v * float64(rows)
	row := int(math.Floor(fy)) % rows
	if row < 0 {
		row += rows
	}
	ly := fy - math.Floor(fy)

	rowOffset := 0.0
	if row%2 == 1 {
		rowOffset = 0.5
	}
	fx := u*float64(cols) + rowOffset
	colIdx := int(math.Floor(fx)) % cols
	if colIdx < 0 {
		colIdx += cols
	}
	lx := fx - math.Floor(fx)

	groutX := 0.032
	groutY := 0.064
	dx := math.Min(lx, 1.0-lx)
	dy := math.Min(ly, 1.0-ly)

	tileX := tgrfwSmoothstep(groutX, groutX+0.038, dx)
	tileY := tgrfwSmoothstep(groutY, groutY+0.068, dy)
	tileMask := tileX * tileY

	// Subtle pillowed ceramic bevel on the tile face.
	pillowX := math.Sin(tgrfwClamp01((lx-groutX)/(1.0-2*groutX)) * math.Pi)
	pillowY := math.Sin(tgrfwClamp01((ly-groutY)/(1.0-2*groutY)) * math.Pi)
	pillow := math.Pow(math.Max(0, pillowX*pillowY), 0.35)

	tHash1 := tgrfwHash2D(colIdx, row, seed+1301)
	tHash2 := tgrfwHash2D(colIdx, row, seed+1361)

	stainNoise := tgrfwPeriodicFBM(u, v, repeat*6, repeat*6, 3, seed+1423)
	microGlaze := tgrfwPeriodicFBM(u, v, cols*4, rows*4, 2, seed+1481)

	// Cream-white ceramic with slight tile-to-tile warmth variation and grime yellowing.
	creamR := 0.86 + (tHash1-0.5)*0.05 - stainNoise*0.09*wear
	creamG := 0.84 + (tHash1-0.5)*0.05 - stainNoise*0.11*wear
	creamB := 0.78 + (tHash2-0.5)*0.06 - stainNoise*0.15*wear
	tileCol := tgrfwRGB{creamR, creamG, creamB}

	// Dark stained grout seam.
	groutTone := 0.32 - wear*0.12 + (microGlaze-0.5)*0.08
	groutCol := tgrfwRGB{groutTone * 1.02, groutTone * 1.0, groutTone * 0.94}

	// Deterministic hairline cracks across select tiles when worn.
	crack := 0.0
	if tHash2 < 0.16+0.34*wear {
		angle := tHash1 * math.Pi
		cx := lx - (0.3 + 0.4*tHash2)
		cy := (ly - (0.3 + 0.4*tHash1)) * 0.5
		lineDist := math.Abs(cx*math.Cos(angle)+cy*math.Sin(angle)) +
			(tgrfwPeriodicNoise(u, v, cols*6, rows*6, seed+1543)-0.5)*0.035
		crack = (1.0 - tgrfwSmoothstep(0.004, 0.016, lineDist)) * tileMask
	}

	col := tgrfwLerpRGB(groutCol, tileCol, tileMask)
	col = tgrfwLerpRGB(col, tgrfwRGB{0.24, 0.22, 0.20}, crack*0.70)

	tileHeight := 0.70 + pillow*0.14 + (tHash1-0.5)*0.03 - crack*0.14
	groutHeight := 0.18 + (microGlaze-0.5)*0.04
	height := tgrfwLerp(groutHeight, tileHeight, tileMask)

	// Glossy ceramic glaze contrasts sharply with matte rough grout, dulling with wear scuffs and grime.
	tileRough := 0.11 + (0.10+stainNoise*0.22)*wear + (microGlaze-0.5)*0.03 + crack*0.48
	groutRough := 0.90 + (microGlaze-0.5)*0.05
	rough := tgrfwLerp(groutRough, tileRough, tileMask)

	crevice := tgrfwClamp01((1.0 - tileMask) + crack*0.65)

	return tgrfwSurfaceSample{
		albedo:    tgrfwClampRGB(col),
		height:    tgrfwClamp01(height),
		roughness: tgrfwClamp(rough, 0.08, 0.97),
		crevice:   crevice,
	}
}

func tgrfwBuildGraffitiScene(style string, repeat int, wear float64, seed int64, tint tgrfwRGB, hasTint bool) tgrfwGraffitiScene {
	rng := tgrfwNewRNG(seed + 4201)

	var palette []tgrfwRGB
	switch style {
	case "concrete":
		palette = []tgrfwRGB{
			{0.06, 0.84, 0.94}, // electric cyan
			{0.96, 0.16, 0.56}, // hot magenta
			{0.98, 0.82, 0.12}, // canary yellow
			{0.97, 0.40, 0.08}, // tangerine orange
			{0.46, 0.92, 0.18}, // acid lime
			{0.18, 0.42, 0.96}, // cobalt blue
			{0.94, 0.94, 0.92}, // spray white
		}
	case "brick":
		palette = []tgrfwRGB{
			{0.10, 0.86, 0.88}, // turquoise cyan
			{0.98, 0.78, 0.14}, // street-art gold
			{0.95, 0.22, 0.46}, // vibrant crimson-pink
			{0.52, 0.90, 0.24}, // lime green
			{0.56, 0.26, 0.92}, // violet purple
			{0.96, 0.95, 0.91}, // highlight white
			{0.98, 0.46, 0.14}, // bright orange
		}
	case "subway":
		// Bold black-and-neon spray tags.
		palette = []tgrfwRGB{
			{0.07, 0.07, 0.08}, // carbon black
			{0.08, 0.95, 0.88}, // neon cyan
			{0.98, 0.12, 0.68}, // neon magenta
			{0.76, 0.98, 0.10}, // neon lime
			{0.09, 0.09, 0.11}, // carbon black (weighted)
			{0.98, 0.36, 0.08}, // neon orange
		}
	}

	if hasTint {
		// Harmonize the hero colors toward the user's -tint override while keeping contrast.
		for i := range palette {
			weight := 0.62
			if style == "subway" && tgrfwLuminance(palette[i]) < 0.12 {
				// Preserve deep black tags on subway tiles; tint the neon strokes strongly.
				weight = 0.12
			}
			palette[i] = tgrfwClampRGB(tgrfwLerpRGB(palette[i], tint, weight))
		}
		palette = append(palette, tint)
	}

	strokeCount := 9 + min(repeat*2, 8)
	if style == "brick" {
		strokeCount = 10 + min(repeat*2, 8)
	} else if style == "subway" {
		strokeCount = 8 + min(repeat*2, 7)
	}

	scene := tgrfwGraffitiScene{
		strokes:   make([]tgrfwStroke, 0, strokeCount),
		drips:     make([]tgrfwDrip, 0, strokeCount*2),
		splatters: make([]tgrfwSplatter, 0, strokeCount*3),
	}

	for i := 0; i < strokeCount; i++ {
		col := palette[rng.nextInt(len(palette))]
		isThrowup := i < strokeCount/2

		var segCount int
		var baseRad, stepLen, oversprayW, outlineW, paintRough, paintThick float64
		hasOutline := false
		outlineCol := tgrfwRGB{0.06, 0.06, 0.07}

		switch style {
		case "concrete":
			if isThrowup {
				segCount = 3 + rng.nextInt(3)
				baseRad = rng.rangeFloat(0.036, 0.068)
				stepLen = rng.rangeFloat(0.08, 0.18)
				oversprayW = baseRad * 0.75
				hasOutline = true
				outlineW = rng.rangeFloat(0.008, 0.015)
				paintRough = rng.rangeFloat(0.28, 0.42)
				paintThick = 0.042
			} else {
				segCount = 3 + rng.nextInt(4)
				baseRad = rng.rangeFloat(0.012, 0.026)
				stepLen = rng.rangeFloat(0.07, 0.16)
				oversprayW = baseRad * 1.15
				paintRough = rng.rangeFloat(0.32, 0.46)
				paintThick = 0.024
			}
		case "brick":
			if isThrowup {
				// Bold bubble/geometric mural strokes.
				segCount = 3 + rng.nextInt(3)
				baseRad = rng.rangeFloat(0.045, 0.080)
				stepLen = rng.rangeFloat(0.09, 0.19)
				oversprayW = baseRad * 0.55
				hasOutline = true
				outlineW = rng.rangeFloat(0.009, 0.016)
				paintRough = rng.rangeFloat(0.36, 0.50)
				paintThick = 0.030
			} else {
				segCount = 2 + rng.nextInt(3)
				baseRad = rng.rangeFloat(0.015, 0.032)
				stepLen = rng.rangeFloat(0.08, 0.17)
				oversprayW = baseRad * 0.90
				paintRough = rng.rangeFloat(0.38, 0.52)
				paintThick = 0.020
			}
		case "subway":
			if isThrowup {
				segCount = 3 + rng.nextInt(3)
				baseRad = rng.rangeFloat(0.024, 0.046)
				stepLen = rng.rangeFloat(0.08, 0.17)
				oversprayW = baseRad * 0.95
				hasOutline = rng.nextFloat() < 0.65
				outlineW = rng.rangeFloat(0.006, 0.012)
				if tgrfwLuminance(col) < 0.15 {
					// Give black tags a bright neon outline occasionally.
					outlineCol = palette[1+rng.nextInt(len(palette)-1)]
				}
				paintRough = rng.rangeFloat(0.34, 0.48)
				paintThick = 0.036
			} else {
				segCount = 3 + rng.nextInt(4)
				baseRad = rng.rangeFloat(0.010, 0.022)
				stepLen = rng.rangeFloat(0.06, 0.15)
				oversprayW = baseRad * 1.25
				paintRough = rng.rangeFloat(0.36, 0.52)
				paintThick = 0.024
			}
		}

		// Build a sweeping multi-segment curved tag path on the torus.
		cx := rng.nextFloat()
		cy := rng.nextFloat()
		angle := rng.rangeFloat(0, 2*math.Pi)
		turnBias := rng.rangeFloat(-1.1, 1.1)

		segs := make([]tgrfwSeg, 0, segCount)
		for s := 0; s < segCount; s++ {
			nx := tgrfwWrap01(cx + math.Cos(angle)*stepLen)
			ny := tgrfwWrap01(cy + math.Sin(angle)*stepLen)
			taper := 1.0 - 0.25*math.Abs(float64(s)/float64(max(1, segCount-1))-0.5)
			segs = append(segs, tgrfwSeg{
				ax:  cx,
				ay:  cy,
				bx:  nx,
				by:  ny,
				rad: baseRad * taper,
			})
			cx = nx
			cy = ny
			angle += turnBias + rng.rangeFloat(-0.65, 0.65)
		}

		scene.strokes = append(scene.strokes, tgrfwStroke{
			segs:        segs,
			color:       col,
			outline:     outlineCol,
			hasOutline:  hasOutline,
			outlineW:    outlineW,
			oversprayW:  oversprayW,
			opacity:     rng.rangeFloat(0.84, 0.98),
			paintRough:  paintRough,
			paintThick:  paintThick,
			isNeon:      style == "subway" && tgrfwLuminance(col) > 0.25,
			highlightOn: isThrowup && rng.nextFloat() < 0.70,
		})

		// Spawn vertical paint drips hanging off the stroke.
		dripCount := 1
		if style == "subway" {
			dripCount = 2 // Paint runs more freely on glossy ceramic tiles.
		}
		for d := 0; d < dripCount; d++ {
			anchor := segs[rng.nextInt(len(segs))]
			t := rng.nextFloat()
			dx := tgrfwTorusDelta(anchor.bx, anchor.ax)
			dy := tgrfwTorusDelta(anchor.by, anchor.ay)
			dripX := tgrfwWrap01(anchor.ax + dx*t + rng.rangeFloat(-anchor.rad*0.4, anchor.rad*0.4))
			dripY := tgrfwWrap01(anchor.ay + dy*t + anchor.rad*0.3)
			dripLen := rng.rangeFloat(0.05, 0.16)
			if style == "subway" {
				dripLen = rng.rangeFloat(0.09, 0.24)
			}
			scene.drips = append(scene.drips, tgrfwDrip{
				x:       dripX,
				yStart:  dripY,
				length:  dripLen,
				width:   rng.rangeFloat(0.004, 0.009),
				color:   col,
				rough:   tgrfwClamp(paintRough-0.08, 0.18, 0.55),
				opacity: rng.rangeFloat(0.75, 0.95),
			})
		}

		// Spawn spray splatters around the stroke.
		splatCount := 2
		if style == "brick" {
			splatCount = 3
		}
		for sp := 0; sp < splatCount; sp++ {
			anchor := segs[rng.nextInt(len(segs))]
			scene.splatters = append(scene.splatters, tgrfwSplatter{
				x:       tgrfwWrap01(anchor.ax + rng.rangeFloat(-0.09, 0.09)),
				y:       tgrfwWrap01(anchor.ay + rng.rangeFloat(-0.09, 0.09)),
				rad:     rng.rangeFloat(0.004, 0.014),
				color:   col,
				rough:   paintRough,
				opacity: rng.rangeFloat(0.55, 0.90),
			})
		}
	}

	return scene
}

func tgrfwCompositeGraffiti(
	u, v float64,
	style string,
	wear float64,
	seed int64,
	base tgrfwSurfaceSample,
	scene tgrfwGraffitiScene,
) (tgrfwRGB, float64, float64, float64) {
	col := base.albedo
	h := base.height
	rough := base.roughness
	totalPaint := 0.0

	// Fine periodic aerosol speckle for realistic spray mist edges.
	speckle := tgrfwPeriodicFBM(u, v, 48, 48, 2, seed+5101)
	// Paint flaking/peeling mask driven by -wear.
	peelNoise := tgrfwPeriodicFBM(u, v, 14, 14, 3, seed+5227)
	peelKeep := 1.0 - tgrfwSmoothstep(0.74-0.38*wear, 0.86-0.34*wear, peelNoise)*wear*0.92

	// Brick mortar recesses slightly resist shallow overspray and darken paint inside crevices.
	creviceResist := 1.0
	if style == "brick" {
		creviceResist = 1.0 - base.crevice*0.28
	} else if style == "subway" {
		creviceResist = 1.0 - base.crevice*0.18
	}

	for i := range scene.strokes {
		st := &scene.strokes[i]
		minDist := 1e9
		minRad := 0.02
		bestSignedY := 0.0

		for j := range st.segs {
			sg := &st.segs[j]
			d, sy := tgrfwPointToTorusSegDist(u, v, sg.ax, sg.ay, sg.bx, sg.by)
			dEdge := d - sg.rad
			if dEdge < minDist {
				minDist = dEdge
				minRad = sg.rad
				bestSignedY = sy
			}
		}

		if minDist > st.oversprayW+st.outlineW+0.01 {
			continue
		}

		// Overspray mist halo outside the core stroke.
		haloOuter := st.oversprayW
		if st.hasOutline {
			haloOuter += st.outlineW
		}
		if minDist > 0 && minDist < haloOuter {
			t := 1.0 - minDist/haloOuter
			mist := t * t * (0.28 + 0.55*speckle) * st.opacity * peelKeep * creviceResist
			if mist > 0.002 {
				col = tgrfwLerpRGB(col, st.color, mist*0.58)
				rough = tgrfwLerp(rough, st.paintRough, mist*0.45)
				totalPaint = math.Max(totalPaint, mist*0.5)
			}
		}

		// Outline ring around throw-up / mural strokes.
		if st.hasOutline && minDist > -0.002 && minDist < st.outlineW {
			edge := 1.0 - tgrfwSmoothstep(st.outlineW*0.55, st.outlineW, minDist)
			alpha := edge * st.opacity * peelKeep * creviceResist
			if alpha > 0.002 {
				col = tgrfwLerpRGB(col, st.outline, alpha)
				rough = tgrfwLerp(rough, st.paintRough+0.05, alpha)
				h += st.paintThick * 0.7 * alpha * (1.0 - base.crevice*0.5)
				totalPaint = math.Max(totalPaint, alpha)
			}
		}

		// Solid core spray-paint body.
		if minDist <= 0.002 {
			coreEdge := 1.0 - tgrfwSmoothstep(-0.005, 0.002, minDist)
			alpha := coreEdge * st.opacity * peelKeep * creviceResist
			if alpha > 0.002 {
				paintCol := st.color
				// Subtle top-left gloss highlight on bubble/throw-up strokes.
				if st.highlightOn && bestSignedY < -minRad*0.18 && minDist < -minRad*0.25 {
					paintCol = tgrfwLerpRGB(paintCol, tgrfwRGB{1.0, 1.0, 1.0}, 0.24)
				}
				// Deepen paint slightly inside recessed brick mortar or tile grout.
				if base.crevice > 0.05 {
					paintCol = tgrfwLerpRGB(paintCol, tgrfwRGB{0.08, 0.08, 0.09}, base.crevice*0.32)
				}
				col = tgrfwLerpRGB(col, paintCol, alpha)
				rough = tgrfwLerp(rough, st.paintRough, alpha)
				h += st.paintThick * alpha * (1.0 - base.crevice*0.45)
				totalPaint = math.Max(totalPaint, alpha)
			}
		}
	}

	// Composite vertical paint drips (running down +v on the torus).
	for i := range scene.drips {
		dr := &scene.drips[i]
		dx := math.Abs(tgrfwTorusDelta(u, dr.x))
		if dx > dr.width*2.2 {
			continue
		}
		dy := tgrfwWrap01(v - dr.yStart)
		if dy > dr.length+dr.width*2.0 {
			continue
		}

		// Narrow stem widening slightly into a teardrop bead at the tip.
		t := tgrfwClamp01(dy / math.Max(1e-4, dr.length))
		w := dr.width * (0.65 + 0.65*t*t)
		var d float64
		if dy <= dr.length {
			d = dx - w
		} else {
			tipDy := dy - dr.length
			d = math.Sqrt(dx*dx+tipDy*tipDy) - w
		}
		if d < 0.003 {
			alpha := (1.0 - tgrfwSmoothstep(-0.002, 0.003, d)) * dr.opacity * peelKeep
			if alpha > 0.002 {
				col = tgrfwLerpRGB(col, dr.color, alpha)
				rough = tgrfwLerp(rough, dr.rough, alpha)
				h += (0.032 + 0.025*t) * alpha
				totalPaint = math.Max(totalPaint, alpha)
			}
		}
	}

	// Composite spray splatters.
	for i := range scene.splatters {
		sp := &scene.splatters[i]
		dx := tgrfwTorusDelta(u, sp.x)
		dy := tgrfwTorusDelta(v, sp.y)
		d := math.Sqrt(dx*dx+dy*dy) - sp.rad*(0.75+0.5*speckle)
		if d < 0.003 {
			alpha := (1.0 - tgrfwSmoothstep(-0.002, 0.003, d)) * sp.opacity * peelKeep * creviceResist
			if alpha > 0.002 {
				col = tgrfwLerpRGB(col, sp.color, alpha)
				rough = tgrfwLerp(rough, sp.rough, alpha)
				h += 0.014 * alpha
				totalPaint = math.Max(totalPaint, alpha)
			}
		}
	}

	return col, h, rough, totalPaint
}

func tgrfwPointToTorusSegDist(px, py, ax, ay, bx, by float64) (float64, float64) {
	abx := tgrfwTorusDelta(bx, ax)
	aby := tgrfwTorusDelta(by, ay)
	apx := tgrfwTorusDelta(px, ax)
	apy := tgrfwTorusDelta(py, ay)

	abLenSq := abx*abx + aby*aby
	t := 0.0
	if abLenSq > 1e-12 {
		t = tgrfwClamp01((apx*abx + apy*aby) / abLenSq)
	}
	cx := apx - abx*t
	cy := apy - aby*t
	return math.Sqrt(cx*cx + cy*cy), cy
}

func tgrfwPeriodicFBM(u, v float64, basePx, basePy, octaves int, seed int64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px := max(1, basePx)
	py := max(1, basePy)
	for o := 0; o < octaves; o++ {
		sum += amp * tgrfwPeriodicNoise(u, v, px, py, seed+int64(o)*1009)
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

func tgrfwPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	x := tgrfwWrap01(u) * float64(px)
	y := tgrfwWrap01(v) * float64(py)
	x0 := int(math.Floor(x)) % px
	y0 := int(math.Floor(y)) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	ux := tgrfwFade(fx)
	uy := tgrfwFade(fy)

	n00 := tgrfwHash2D(x0, y0, seed)
	n10 := tgrfwHash2D(x1, y0, seed)
	n01 := tgrfwHash2D(x0, y1, seed)
	n11 := tgrfwHash2D(x1, y1, seed)

	nx0 := tgrfwLerp(n00, n10, ux)
	nx1 := tgrfwLerp(n01, n11, ux)
	return tgrfwLerp(nx0, nx1, uy)
}

func tgrfwPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed int64) (float64, float64, float64) {
	x := tgrfwWrap01(u) * float64(px)
	y := tgrfwWrap01(v) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1 := 1e9
	f2 := 1e9
	cellHash := 0.0

	for oy := -1; oy <= 1; oy++ {
		cy := iy + oy
		wy := ((cy % py) + py) % py
		for ox := -1; ox <= 1; ox++ {
			cx := ix + ox
			wx := ((cx % px) + px) % px
			rx := 0.5 + (tgrfwHash2D(wx, wy, seed+17)-0.5)*jitter
			ry := 0.5 + (tgrfwHash2D(wx, wy, seed+53)-0.5)*jitter
			dx := float64(cx) + rx - x
			dy := float64(cy) + ry - y
			d := math.Sqrt(dx*dx + dy*dy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = tgrfwHash2D(wx, wy, seed+97)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash
}

func tgrfwHash2D(x, y int, seed int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(seed)*0x165667B19E3779F9
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tgrfwMeasureSeamDiff(img *image.NRGBA) float64 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		o0 := img.PixOffset(0, y)
		o1 := img.PixOffset(w-1, y)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	for x := 0; x < w; x++ {
		o0 := img.PixOffset(x, 0)
		o1 := img.PixOffset(x, h-1)
		sum += math.Abs(float64(img.Pix[o0])-float64(img.Pix[o1])) +
			math.Abs(float64(img.Pix[o0+1])-float64(img.Pix[o1+1])) +
			math.Abs(float64(img.Pix[o0+2])-float64(img.Pix[o1+2]))
	}
	return sum / (float64(w+h) * 3.0 * 255.0)
}

func tgrfwWrap01(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tgrfwTorusDelta(a, b float64) float64 {
	d := a - b
	d -= math.Round(d)
	return d
}

func tgrfwFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tgrfwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tgrfwLerpRGB(a, b tgrfwRGB, t float64) tgrfwRGB {
	return tgrfwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tgrfwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tgrfwClamp01(v float64) float64 {
	return tgrfwClamp(v, 0.0, 1.0)
}

func tgrfwClampRGB(c tgrfwRGB) tgrfwRGB {
	return tgrfwRGB{
		r: tgrfwClamp01(c.r),
		g: tgrfwClamp01(c.g),
		b: tgrfwClamp01(c.b),
	}
}

func tgrfwSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tgrfwClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tgrfwLuminance(c tgrfwRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tgrfwToByte(v float64) uint8 {
	v = tgrfwClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tgrfwSetPixel(img *image.NRGBA, x, y int, r, g, b uint8) {
	o := img.PixOffset(x, y)
	img.Pix[o] = r
	img.Pix[o+1] = g
	img.Pix[o+2] = b
	img.Pix[o+3] = 255
}

func tgrfwRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
