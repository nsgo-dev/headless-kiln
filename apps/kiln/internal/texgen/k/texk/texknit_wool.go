package texk

import (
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
	tknwlDefaultSize   = 512
	tknwlMinSize       = 16
	tknwlMaxSize       = 4096
	tknwlDefaultRepeat = 4
	tknwlMinRepeat     = 1
	tknwlMaxRepeat     = 32
	tknwlDefaultStyle  = tknwlStyleCable
	tknwlDefaultWear   = 0.15
	tknwlMinWear       = 0.0
	tknwlMaxWear       = 1.0
	tknwlDefaultSeed   = int64(42)
)

type tknwlStyle string

const (
	tknwlStyleCable  tknwlStyle = "cable"
	tknwlStyleRibbed tknwlStyle = "ribbed"
	tknwlStyleNordic tknwlStyle = "nordic"
)

var tknwlStyles = []string{
	string(tknwlStyleCable),
	string(tknwlStyleRibbed),
	string(tknwlStyleNordic),
}

// tknwlStyleValues maps the -style values of gen tex knit that draw the wool kiln gen tex knitwool drew, before it was merged into knit, to the knitwool style each draws.
var tknwlStyleValues = map[string]string{
	"aran-cable":    "cable",
	"fisherman-rib": "ribbed",
	"fair-isle":     "nordic",
}

// tknwlStyleNames lists tknwlStyleValues in help order.
var tknwlStyleNames = []string{"aran-cable", "fisherman-rib", "fair-isle"}

// tknwlOnly are the knit flags only the wool styles read.
var tknwlOnly = []string{"repeat", "wear"}

// tknwlArgs are the knit flags the wool styles read.
type tknwlArgs struct {
	style, outDir, size, tint string
	repeat                    int
	wear                      float64
	seed                      int64
	asJSON                    bool
}

type tknwlOptions struct {
	Width   int
	Height  int
	Style   tknwlStyle
	Repeat  int
	HasTint bool
	Tint    tknwlRGB
	TintHex string
	Wear    float64
	Seed    int64
}

type tknwlReport struct {
	OutDir           string  `json:"outDir"`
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
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tknwlResult struct {
	clikit.Result
	tknwlReport
}

type tknwlRGB struct {
	r, g, b float64
}

type tknwlSample struct {
	albedo    tknwlRGB
	height    float64
	roughness float64
	creviceAO float64
}

type tknwlMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
}

// tknwlNordicPattern is a seamless 16x16 traditional Fair-Isle Selburose snowflake motif:
// 0 = crimson red field, 1 = winter ivory star/border, 2 = charcoal slate accent.
var tknwlNordicPattern = [16][16]uint8{
	{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2},
	{1, 2, 1, 2, 1, 2, 1, 2, 2, 1, 2, 1, 2, 1, 2, 1},
	{0, 0, 1, 0, 0, 0, 1, 0, 0, 1, 0, 0, 0, 1, 0, 0},
	{0, 0, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 0},
	{0, 2, 0, 0, 1, 0, 1, 1, 1, 1, 0, 1, 0, 0, 2, 0},
	{2, 1, 2, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 2, 1, 2},
	{0, 2, 0, 0, 1, 1, 0, 2, 2, 0, 1, 1, 0, 0, 2, 0},
	{0, 0, 0, 1, 1, 0, 2, 1, 1, 2, 0, 1, 1, 0, 0, 0},
	{0, 0, 0, 1, 1, 0, 2, 1, 1, 2, 0, 1, 1, 0, 0, 0},
	{0, 2, 0, 0, 1, 1, 0, 2, 2, 0, 1, 1, 0, 0, 2, 0},
	{2, 1, 2, 0, 0, 1, 1, 0, 0, 1, 1, 0, 0, 2, 1, 2},
	{0, 2, 0, 0, 1, 0, 1, 1, 1, 1, 0, 1, 0, 0, 2, 0},
	{0, 0, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 0},
	{0, 0, 1, 0, 0, 0, 1, 0, 0, 1, 0, 0, 0, 1, 0, 0},
	{1, 2, 1, 2, 1, 2, 1, 2, 2, 1, 2, 1, 2, 1, 2, 1},
	{2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2},
}

// tknwlRun draws a knitwool style with knitwool's generator into the directory -o, writing the five maps knitwool wrote; -size N is its square size, -color1 its -tint, and -size, -repeat, -color1, -wear and -seed take its defaults and ranges when unset, so every output knitwool wrote is written byte for byte. Knit's single-map flags do not apply.
func tknwlRun(a *clikit.IO, set map[string]bool, styleStr string, v tknwlArgs) error {
	for _, name := range []string{"width", "height", "mode", "rows", "cols", "fuzz", "color2", "out-height", "out-roughness", "out-mask"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s, which writes its five maps into the directory -o", name, v.style)
		}
	}
	outDir := v.outDir
	w, h := tknwlDefaultSize, tknwlDefaultSize
	if set["size"] {
		var err error
		if w, h, err = clikit.ParseSize(v.size); err != nil {
			return clikit.Usagef("-size: %v", err)
		}
	}
	repeat := tknwlDefaultRepeat
	if set["repeat"] {
		repeat = v.repeat
	}
	tintStr := ""
	if set["color1"] {
		tintStr = v.tint
	}
	wear := tknwlDefaultWear
	if set["wear"] {
		wear = v.wear
	}
	seed := tknwlDefaultSeed
	if set["seed"] {
		seed = v.seed
	}
	asJSON := v.asJSON

	style, err := tknwlParseStyle(styleStr)
	if err != nil {
		return clikit.Usagef("-style: %v", err)
	}
	if err := tknwlCheckIntRange("size", w, tknwlMinSize, tknwlMaxSize); err != nil {
		return err
	}
	if err := tknwlCheckIntRange("size", h, tknwlMinSize, tknwlMaxSize); err != nil {
		return err
	}
	if err := tknwlCheckIntRange("repeat", repeat, tknwlMinRepeat, tknwlMaxRepeat); err != nil {
		return err
	}
	if err := tknwlCheckFloatRange("wear", wear, tknwlMinWear, tknwlMaxWear); err != nil {
		return err
	}

	var hasTint bool
	var tintRGB tknwlRGB
	var tintHex string
	if strings.TrimSpace(tintStr) != "" {
		parsed, normHex, err := tknwlParseHexColor(tintStr)
		if err != nil {
			return clikit.Usagef("-color1: %v", err)
		}
		hasTint = true
		tintRGB = parsed
		tintHex = normHex
	}

	opts := tknwlOptions{
		Width:   w,
		Height:  h,
		Style:   style,
		Repeat:  repeat,
		HasTint: hasTint,
		Tint:    tintRGB,
		TintHex: tintHex,
		Wear:    wear,
		Seed:    seed,
	}

	report, err := tknwlGenerateDir(outDir, opts)
	if err != nil {
		return err
	}

	doc := tknwlResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texknit"},
		tknwlReport: report,
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, height=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
			report.OutDir, report.Resolution[0], report.Resolution[1], v.style, report.Repeat, report.Wear, report.Seed,
			report.MeanHeight, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
	}
	return a.Finish(asJSON, &doc, &doc.Result)
}

func tknwlParseStyle(s string) (tknwlStyle, error) {
	switch tknwlStyle(strings.ToLower(strings.TrimSpace(s))) {
	case tknwlStyleCable:
		return tknwlStyleCable, nil
	case tknwlStyleRibbed:
		return tknwlStyleRibbed, nil
	case tknwlStyleNordic:
		return tknwlStyleNordic, nil
	default:
		return "", fmt.Errorf("unknown style %q (want cable, ribbed, or nordic)", s)
	}
}

func tknwlParseHexColor(s string) (tknwlRGB, string, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tknwlRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", s)
	}
	val, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tknwlRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xff) / 255.0
	g := float64((val>>8)&0xff) / 255.0
	b := float64(val&0xff) / 255.0
	return tknwlRGB{r: r, g: g, b: b}, "#" + strings.ToLower(raw), nil
}

func tknwlCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tknwlCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tknwlGenerateDir(outDir string, opts tknwlOptions) (tknwlReport, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return tknwlReport{}, fmt.Errorf("create output directory %s: %w", outDir, err)
	}

	maps, report := tknwlSynthesize(opts)
	report.OutDir = outDir
	report.Albedo = filepath.Join(outDir, "albedo.png")
	report.Normal = filepath.Join(outDir, "normal.png")
	report.Roughness = filepath.Join(outDir, "roughness.png")
	report.AO = filepath.Join(outDir, "ao.png")
	report.Height = filepath.Join(outDir, "height.png")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{report.Albedo, maps.albedo},
		{report.Normal, maps.normal},
		{report.Roughness, maps.roughness},
		{report.AO, maps.ao},
		{report.Height, maps.height},
	}
	for _, item := range files {
		if err := tknwlWritePNG(item.path, item.img); err != nil {
			return tknwlReport{}, err
		}
	}

	return report, nil
}

func tknwlWritePNG(path string, img *image.NRGBA) error {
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

func tknwlSynthesize(opts tknwlOptions) (tknwlMaps, tknwlReport) {
	w, h := opts.Width, opts.Height
	total := w * h

	albedos := make([]tknwlRGB, total)
	heights := make([]float64, total)
	roughs := make([]float64, total)
	creviceAOs := make([]float64, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tknwlEvalStyle(u, v, opts)
			idx := row + x
			albedos[idx] = s.albedo
			heights[idx] = tknwlClamp01(s.height)
			roughs[idx] = tknwlClamp01(s.roughness)
			creviceAOs[idx] = tknwlClamp01(s.creviceAO)
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Scale normal gradient relative to resolution for consistent bump depth across sizes; each axis spans one tile, so it scales with that side.
	gradScaleX := 2.8 * float64(w) * 0.016
	gradScaleY := 2.8 * float64(h) * 0.016

	// Multi-ring toroidal horizon AO offsets scaled with texture size.
	r1 := max(1, min(w, h)/128)
	r2 := max(2, min(w, h)/48)
	aoOffsets := [12][2]int{
		{r1, 0}, {-r1, 0}, {0, r1}, {0, -r1},
		{r1, r1}, {-r1, r1}, {r1, -r1}, {-r1, -r1},
		{r2, 0}, {-r2, 0}, {0, r2}, {0, -r2},
	}

	var sumH, sumR, sumAO, sumLum, sumLum2 float64

	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w
			idx := row + x

			c := albedos[idx]
			r8 := tknwlToByte(tknwlClamp01(c.r))
			g8 := tknwlToByte(tknwlClamp01(c.g))
			b8 := tknwlToByte(tknwlClamp01(c.b))
			albedoImg.SetNRGBA(x, y, color.NRGBA{R: r8, G: g8, B: b8, A: 255})

			lum := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLum += lum
			sumLum2 += lum * lum

			hv := heights[idx]
			rv := roughs[idx]
			sumH += hv
			sumR += rv

			hb := tknwlToByte(hv)
			rb := tknwlToByte(rv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			// Toroidal Sobel gradient for seamless tangent-space normal map (OpenGL +Y up).
			hTL := heights[ym1*w+xm1]
			hT := heights[ym1*w+x]
			hTR := heights[ym1*w+xp1]
			hL := heights[row+xm1]
			hR := heights[row+xp1]
			hBL := heights[yp1*w+xm1]
			hB := heights[yp1*w+x]
			hBR := heights[yp1*w+xp1]

			dx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.125
			dy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.125

			nx := -dx * gradScaleX
			ny := dy * gradScaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tknwlToByte(nx*0.5 + 0.5),
				G: tknwlToByte(ny*0.5 + 0.5),
				B: tknwlToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := 0.0
			for _, off := range aoOffsets {
				ox := (x + off[0] + w) % w
				oy := (y + off[1] + h) % h
				diff := heights[oy*w+ox] - hv
				if diff > 0 {
					occ += diff
				}
			}
			horizonAO := tknwlClamp01(1.0 - (occ/float64(len(aoOffsets)))*2.4)
			ao := tknwlClamp01(creviceAOs[idx]*0.66 + horizonAO*0.34)
			sumAO += ao
			aob := tknwlToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aob, G: aob, B: aob, A: 255})
		}
	}

	invTotal := 1.0 / float64(total)
	meanLum := sumLum * invTotal
	variance := sumLum2*invTotal - meanLum*meanLum
	if variance < 0 {
		variance = 0
	}

	seamDiff := tknwlComputeSeamDiff(albedos, w, h)

	report := tknwlReport{
		Resolution:       [2]int{w, h},
		Style:            string(opts.Style),
		Repeat:           opts.Repeat,
		Tint:             opts.TintHex,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanHeight:       sumH * invTotal,
		MeanRoughness:    sumR * invTotal,
		MeanAO:           sumAO * invTotal,
		MeanLuminance:    meanLum,
		ContrastStdDev:   math.Sqrt(variance),
		SeamlessEdgeDiff: seamDiff,
	}
	if w == h {
		report.Size = w
	}

	return tknwlMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
	}, report
}

func tknwlEvalStyle(u, v float64, opts tknwlOptions) tknwlSample {
	switch opts.Style {
	case tknwlStyleCable:
		return tknwlEvalCable(u, v, opts)
	case tknwlStyleRibbed:
		return tknwlEvalRibbed(u, v, opts)
	default:
		return tknwlEvalNordic(u, v, opts)
	}
}

// tknwlEvalVStitch evaluates a single V-shaped stockinette knit stitch in local cell (su, sv) in [0,1)^2.
// Returns height in [0,1], ply twist modulation in [0,1], fiber micro-striation in [0,1], and yarn mask in [0,1].
func tknwlEvalVStitch(su, sv float64) (height, ply, fiber, mask float64) {
	// Left and right yarn legs converge downward to form the iconic knitted V.
	// Subtle sinusoidal S-bend makes the loop nest cleanly into the course below.
	bend := 0.045 * math.Sin(2.0*math.Pi*sv)
	leftCenter := 0.22 + 0.22*sv + bend
	rightCenter := 0.78 - 0.22*sv - bend

	// Plump yarn leg radius and vertical arch (tucks under at top/bottom, crowns in middle).
	legRad := 0.235
	arch := 0.36 + 0.64*math.Pow(math.Sin(math.Pi*sv), 0.78)

	dL := (su - leftCenter) / legRad
	dR := (su - rightCenter) / legRad

	profL := 0.0
	if math.Abs(dL) < 1.0 {
		profL = math.Sqrt(1.0 - dL*dL)
	}
	profR := 0.0
	if math.Abs(dR) < 1.0 {
		profR = math.Sqrt(1.0 - dR*dR)
	}

	// Opposite helical 3-ply twist along left vs right leg.
	plyL := 0.5 + 0.5*math.Sin(2.0*math.Pi*(sv*3.0+dL*1.35))
	plyR := 0.5 + 0.5*math.Sin(2.0*math.Pi*(sv*3.0-dR*1.35))

	// Fine spun wool micro-fibers spiraling along the ply.
	fibL := 0.5 + 0.5*math.Sin(2.0*math.Pi*(sv*9.0+dL*4.2))
	fibR := 0.5 + 0.5*math.Sin(2.0*math.Pi*(sv*9.0-dR*4.2))

	hL := profL * (arch*(0.84+0.16*plyL) + 0.04*fibL)
	hR := profR * (arch*(0.84+0.16*plyR) + 0.04*fibR)

	if hL >= hR {
		height = hL
		ply = plyL
		fiber = fibL
		mask = tknwlSmoothstep(0.05, 0.28, profL)
	} else {
		height = hR
		ply = plyR
		fiber = fibR
		mask = tknwlSmoothstep(0.05, 0.28, profR)
	}
	return tknwlClamp01(height), ply, fiber, mask
}

// tknwlEvalPurlBump evaluates a horizontal purl-stitch yarn bump in local cell (su, sv) in [0,1)^2.
func tknwlEvalPurlBump(su, sv float64, rowParity int) (height, ply, fiber, mask float64) {
	// Slight horizontal wave so adjacent purl bumps interlock across wales.
	phaseShift := 0.0
	if (rowParity & 1) != 0 {
		phaseShift = 0.5
	}
	waveY := 0.5 + 0.14*math.Cos(2.0*math.Pi*(su+phaseShift))
	d := (sv - waveY) / 0.34

	prof := 0.0
	if math.Abs(d) < 1.0 {
		prof = math.Sqrt(1.0 - d*d)
	}
	// Horizontal arch peaks at the center of each purl bump and dips into wale boundaries.
	arch := 0.45 + 0.55*math.Pow(math.Sin(math.Pi*su), 0.7)
	ply = 0.5 + 0.5*math.Sin(2.0*math.Pi*(su*3.0+d*1.3))
	fiber = 0.5 + 0.5*math.Sin(2.0*math.Pi*(su*9.0+d*4.0))

	height = tknwlClamp01(prof * (arch*(0.84+0.16*ply) + 0.04*fiber))
	mask = tknwlSmoothstep(0.05, 0.28, prof)
	return height, ply, fiber, mask
}

// tknwlEvalCable synthesizes warm cream Aran fisherman cable-knit wool with thick braided
// rope-twist columns flanked by recessed purl gutters and stockinette V-stitch wales.
func tknwlEvalCable(u, v float64, opts tknwlOptions) tknwlSample {
	rep := opts.Repeat
	repF := float64(rep)
	seed := uint64(opts.Seed) ^ 0xca81e001f15e2a11

	// Subtle hand-knit organic warp, strictly periodic on [0,1)^2.
	warpU := (tknwlPeriodicFBM(u, v, rep*2, rep*2, 2, seed+11) - 0.5) * 0.008 / repF
	warpV := (tknwlPeriodicFBM(u, v, rep*2, rep*2, 2, seed+23) - 0.5) * 0.008 / repF
	wu := u + warpU
	wv := v + warpV

	pu := wu * repF
	pv := wv * repF
	colIdx, fx := tknwlFloorFrac(pu)
	_, fy := tknwlFloorFrac(pv)
	colID := tknwlWrapInt(colIdx, rep)

	// 1. Evaluate background layer: flanking stockinette V-stitch wales (wrapping cleanly across fx=0/1)
	// and recessed purl gutter framing the central cable column.
	bgHeight := 0.0
	bgPly := 0.5
	bgFiber := 0.5
	bgMask := 0.0
	bgAO := 0.22

	// Wrap flanking region [0.87, 1.0) U [0.0, 0.13) into a continuous [0.0, 0.26) double-wale rib strip.
	edgeU := fx + 0.13
	if edgeU >= 1.0 {
		edgeU -= 1.0
	}
	if edgeU < 0.26 {
		walePos := (edgeU / 0.26) * 2.0 // 2 crisp flanking V-stitch wales
		_, su := tknwlFloorFrac(walePos)
		_, sv := tknwlFloorFrac(wv * repF * 6.0)
		vh, vp, vf, vm := tknwlEvalVStitch(su, sv)
		// Slight crown toward the center of the double-wale rib, tapering into the purl gutter.
		ribEnv := tknwlSmoothstep(0.0, 0.14, edgeU/0.26) * tknwlSmoothstep(0.0, 0.14, 1.0-edgeU/0.26)
		bgHeight = (0.20 + 0.44*vh) * (0.55 + 0.45*ribEnv)
		bgPly = vp
		bgFiber = vf
		bgMask = vm
		bgAO = 0.28 + 0.56*vh*ribEnv
	} else {
		// Recessed purl-stitch background trough behind and beside the cable.
		_, su := tknwlFloorFrac(fx * 6.0)
		rowIdx, sv := tknwlFloorFrac(wv * repF * 6.0)
		ph, pp, pf, pm := tknwlEvalPurlBump(su, sv, rowIdx)
		bgHeight = 0.08 + 0.26*ph
		bgPly = pp
		bgFiber = pf
		bgMask = pm
		bgAO = 0.14 + 0.34*ph
	}

	// 2. Evaluate central intertwined 2-rope Aran fisherman cable column (fx centered at 0.5).
	vPhase := 2.0 * math.Pi * fy
	sinP := math.Sin(vPhase)
	cosP := math.Cos(vPhase)

	amp := 0.155
	centerA := 0.5 + amp*sinP
	centerB := 0.5 - amp*sinP
	// Derivative dc/dfy for perpendicular thickness correction.
	slopeA := amp * 2.0 * math.Pi * cosP
	slopeB := -slopeA
	invNormA := 1.0 / math.Sqrt(1.0+slopeA*slopeA)
	invNormB := 1.0 / math.Sqrt(1.0+slopeB*slopeB)

	// Half-width of each braided cable rope (in perpendicular panel units).
	ropeHalfW := 0.125

	// Over-under arch: A passes over B at fy=0, B passes over A at fy=0.5.
	archA := 0.5 + 0.5*cosP
	archB := 0.5 - 0.5*cosP

	evalRope := func(center, invNorm, arch, phaseSign float64) (h, ply, fib, mask, ao float64) {
		perp := (fx - center) * invNorm
		d := perp / ropeHalfW
		if math.Abs(d) >= 1.0 {
			return 0, 0.5, 0.5, 0, 0
		}
		// Macro cylindrical rope cross-section.
		macroProf := math.Sqrt(1.0 - d*d)

		// Each cable rope consists of 3 parallel knitted sub-wales running along the curve.
		subPos := (d*0.5 + 0.5) * 3.0
		_, subF := tknwlFloorFrac(subPos)
		subD := (subF - 0.5) * 2.0
		subProf := math.Sqrt(math.Max(0.0, 1.0-subD*subD))

		// Helical multi-ply yarn twist along the braided rope.
		along := fy*6.0 + phaseSign*d*0.65
		ply = 0.5 + 0.5*math.Sin(2.0*math.Pi*(along*2.0+subD*1.15))
		fib = 0.5 + 0.5*math.Sin(2.0*math.Pi*(along*6.0+subD*3.5))

		// Plump raised Aran relief with strong over-under crossing modulation.
		crown := macroProf * (0.68 + 0.32*subProf)
		h = crown*(0.42+0.52*arch) + crown*0.055*ply + crown*0.025*fib
		mask = tknwlSmoothstep(0.04, 0.24, macroProf)
		ao = (0.28 + 0.72*arch) * (0.55 + 0.45*subProf) * (0.45 + 0.55*macroProf)
		return tknwlClamp01(h), ply, fib, mask, tknwlClamp01(ao)
	}

	hA, plyA, fibA, maskA, aoA := evalRope(centerA, invNormA, archA, 1.0)
	hB, plyB, fibB, maskB, aoB := evalRope(centerB, invNormB, archB, -1.0)

	// Select highest visible layer among rope A, rope B, and background knit.
	height := bgHeight
	ply := bgPly
	fiber := bgFiber
	yarnMask := bgMask
	creviceAO := bgAO
	isCable := false

	if hA > height {
		height = hA
		ply = plyA
		fiber = fibA
		yarnMask = maskA
		creviceAO = aoA
		isCable = true
	}
	if hB > height {
		height = hB
		ply = plyB
		fiber = fibB
		yarnMask = maskB
		creviceAO = aoB
		isCable = true
	}

	// Micro wool fuzz and organic fleece variation (strictly periodic).
	fleeceFBM := tknwlPeriodicFBM(u, v, rep*4, rep*4, 3, seed+53)
	fuzzNoise := tknwlPeriodicValueNoise(u, v, rep*24, rep*24, seed+97)
	pillNoise := tknwlPeriodicValueNoise(u, v, rep*10, rep*10, seed+149)
	colTone := tknwlHash1D(uint64(colID), seed+211)

	// Wear creates soft pilling bobbles on exposed raised crests and subtle fiber halo.
	pillMask := tknwlSmoothstep(0.70, 0.94, pillNoise) * opts.Wear * tknwlSmoothstep(0.45, 0.85, height)
	height = tknwlClamp01(height + yarnMask*((fuzzNoise-0.5)*0.032+pillMask*0.055))

	// Warm unbleached Aran cream palette (or tinted override).
	var colShadow, colMid, colLight tknwlRGB
	if opts.HasTint {
		colShadow, colMid, colLight = tknwlPaletteFromTint(opts.Tint)
	} else {
		colShadow = tknwlRGB{0.34, 0.29, 0.22}
		colMid = tknwlRGB{0.81, 0.76, 0.65}
		colLight = tknwlRGB{0.93, 0.89, 0.80}
	}

	tone := tknwlClamp01(0.32*ply + 0.24*fiber + 0.24*fleeceFBM + 0.12*colTone + 0.08*height)
	yarnCol := tknwlLerpRGB(colMid, colLight, tone)
	if !isCable {
		// Slightly cooler/deeper shadow in recessed background knit.
		yarnCol = tknwlScaleRGB(yarnCol, 0.92)
	}

	// Wear adds pale lint/pilling and gentle surface felting.
	lintCol := tknwlLerpRGB(colLight, tknwlRGB{0.92, 0.91, 0.88}, 0.45)
	wearMask := tknwlClamp01((pillMask*0.75 + fuzzNoise*0.25*opts.Wear) * (0.4 + 0.6*height))
	yarnCol = tknwlLerpRGB(yarnCol, lintCol, wearMask*0.35)

	// Inter-stitch and under-cable crevice darkening.
	shade := tknwlSmoothstep(0.06, 0.86, creviceAO)
	albedo := tknwlLerpRGB(colShadow, yarnCol, shade)

	// Chunky wool is very matte and fuzzy; raised smooth yarn crests are slightly less rough than fuzz/crevices.
	roughness := tknwlClamp01(0.95 - 0.11*yarnMask*height + (fuzzNoise-0.5)*0.05 + wearMask*0.04)

	return tknwlSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		creviceAO: tknwlClamp01(0.14 + 0.86*creviceAO),
	}
}

// tknwlEvalRibbed synthesizes cozy heather-navy 2x2 vertical ribbed knit wool with crisp
// alternating raised knit columns and recessed purl troughs.
func tknwlEvalRibbed(u, v float64, opts tknwlOptions) tknwlSample {
	rep := opts.Repeat
	repF := float64(rep)
	seed := uint64(opts.Seed) ^ 0x71bbed02a93c5511

	// Subtle hand-knit stretch irregularity (periodic).
	warpU := (tknwlPeriodicFBM(u, v, rep*4, rep*4, 2, seed+13) - 0.5) * 0.005 / repF
	warpV := (tknwlPeriodicFBM(u, v, rep*4, rep*4, 2, seed+29) - 0.5) * 0.006 / repF
	wu := u + warpU
	wv := v + warpV

	// 2x2 rib: 4 wales per repeat cycle (2 raised knit wales + 2 recessed purl wales).
	totalWales := 4 * rep
	totalCourses := 6 * rep

	waleCoord := wu * float64(totalWales)
	courseCoord := wv * float64(totalCourses)
	waleIdx, su := tknwlFloorFrac(waleCoord)
	courseIdx, sv := tknwlFloorFrac(courseCoord)

	waleInCycle := tknwlWrapInt(waleIdx, 4)
	wrappedWale := tknwlWrapInt(waleIdx, totalWales)

	// Continuous horizontal rib elevation envelope across the 2x2 cycle:
	// [0..2) is raised knit rib, [2..4) is recessed purl trough.
	cyclePos := math.Mod(wu*repF, 1.0)
	if cyclePos < 0 {
		cyclePos += 1.0
	}
	// Smooth macro profile peaking in [0, 0.5) and dipping in [0.5, 1.0).
	ribMacro := 0.5 + 0.5*math.Sin(2.0*math.Pi*cyclePos)

	var h, ply, fiber, yarnMask, creviceAO float64
	isRaisedRib := waleInCycle < 2
	if isRaisedRib {
		vh, vp, vf, vm := tknwlEvalVStitch(su, sv)
		// Plump raised knit column sitting high above the trough.
		h = 0.28 + 0.64*vh*(0.76+0.24*ribMacro)
		ply = vp
		fiber = vf
		yarnMask = vm
		creviceAO = 0.34 + 0.64*vh*(0.65+0.35*ribMacro)
	} else {
		ph, pp, pf, pm := tknwlEvalPurlBump(su, sv, courseIdx)
		// Deeply recessed purl trough between raised knit ribs.
		h = 0.06 + 0.34*ph*(0.65+0.35*(1.0-ribMacro))
		ply = pp
		fiber = pf
		yarnMask = pm
		creviceAO = 0.12 + 0.42*ph
	}

	// Spun heather wool flecks and micro-fiber detail (periodic).
	heatherMacro := tknwlPeriodicFBM(u, v, rep*6, rep*6, 3, seed+61)
	heatherFleck := tknwlPeriodicValueNoise(u, v, rep*20, rep*20, seed+103)
	fuzzNoise := tknwlPeriodicValueNoise(u, v, rep*28, rep*28, seed+157)
	pillNoise := tknwlPeriodicValueNoise(u, v, rep*12, rep*12, seed+199)
	waleTone := tknwlHash1D(uint64(wrappedWale), seed+241)

	pillMask := tknwlSmoothstep(0.72, 0.94, pillNoise) * opts.Wear * tknwlSmoothstep(0.42, 0.82, h)
	h = tknwlClamp01(h + yarnMask*((fuzzNoise-0.5)*0.03+pillMask*0.05))

	// Cozy heather-navy palette (or tinted override).
	var colShadow, colMid, colLight, colFleck tknwlRGB
	if opts.HasTint {
		colShadow, colMid, colLight = tknwlPaletteFromTint(opts.Tint)
		colFleck = tknwlLerpRGB(colLight, tknwlRGB{0.85, 0.87, 0.90}, 0.35)
	} else {
		colShadow = tknwlRGB{0.055, 0.082, 0.145}
		colMid = tknwlRGB{0.145, 0.205, 0.325}
		colLight = tknwlRGB{0.265, 0.345, 0.485}
		colFleck = tknwlRGB{0.46, 0.53, 0.64}
	}

	yarnCol := tknwlLerpRGB(colMid, colLight, tknwlClamp01(0.34*ply+0.26*fiber+0.25*heatherMacro+0.15*waleTone))

	// Characteristic heather wool silver/light fiber flecks spun into the yarn.
	fleckMask := tknwlSmoothstep(0.68, 0.92, heatherFleck) * yarnMask
	yarnCol = tknwlLerpRGB(yarnCol, colFleck, fleckMask*0.36)

	// Wear gently fades raised rib crests and adds soft surface fuzz/pilling.
	fadeMask := tknwlClamp01(opts.Wear * (0.35*ribMacro + 0.65*pillMask) * yarnMask)
	yarnCol = tknwlLerpRGB(yarnCol, colFleck, fadeMask*0.34)

	shade := tknwlSmoothstep(0.05, 0.85, creviceAO)
	albedo := tknwlLerpRGB(colShadow, yarnCol, shade)

	// Soft woolly matte roughness.
	roughness := tknwlClamp01(0.94 - 0.12*yarnMask*h + (fuzzNoise-0.5)*0.055 + fadeMask*0.04)

	return tknwlSample{
		albedo:    albedo,
		height:    h,
		roughness: roughness,
		creviceAO: tknwlClamp01(0.12 + 0.88*creviceAO),
	}
}

// tknwlEvalNordic synthesizes traditional red, ivory, and charcoal Fair-Isle winter knit
// sweater fabric where every discrete V-shaped knit stitch carries a geometric snowflake/star motif.
func tknwlEvalNordic(u, v float64, opts tknwlOptions) tknwlSample {
	rep := opts.Repeat
	seed := uint64(opts.Seed) ^ 0x407d1c03f8a1b221

	const patternSize = 16
	gridCols := patternSize * rep
	gridRows := patternSize * rep

	// Subtle periodic knit-tension warp so stitches feel hand-knitted without blurring stitch identity.
	warpU := (tknwlPeriodicFBM(u, v, rep*4, rep*4, 2, seed+17) - 0.5) * 0.0035 / float64(rep)
	warpV := (tknwlPeriodicFBM(u, v, rep*4, rep*4, 2, seed+31) - 0.5) * 0.0035 / float64(rep)
	wu := u + warpU
	wv := v + warpV

	colIdx, su := tknwlFloorFrac(wu * float64(gridCols))
	rowIdx, sv := tknwlFloorFrac(wv * float64(gridRows))

	patCol := tknwlWrapInt(colIdx, patternSize)
	patRow := tknwlWrapInt(rowIdx, patternSize)
	wrapCol := tknwlWrapInt(colIdx, gridCols)
	wrapRow := tknwlWrapInt(rowIdx, gridRows)

	colorID := tknwlNordicPattern[patRow][patCol]

	// Evaluate crisp V-shaped knit stitch geometry.
	vh, ply, fiber, yarnMask := tknwlEvalVStitch(su, sv)

	// Per-stitch subtle height and dye variation (periodic via wrapped indices).
	stitchHash := tknwlHash2D(uint64(wrapCol), uint64(wrapRow), seed+73)
	fuzzNoise := tknwlPeriodicValueNoise(u, v, rep*32, rep*32, seed+127)
	fleeceFBM := tknwlPeriodicFBM(u, v, rep*8, rep*8, 3, seed+179)
	pillNoise := tknwlPeriodicValueNoise(u, v, rep*12, rep*12, seed+223)

	// Stranded Fair-Isle colorwork stitches are plump and uniform with crisp inter-stitch shadow crevices.
	h := tknwlClamp01(0.10 + 0.82*vh*(0.92+0.08*stitchHash))
	pillMask := tknwlSmoothstep(0.74, 0.95, pillNoise) * opts.Wear * tknwlSmoothstep(0.45, 0.85, h)
	h = tknwlClamp01(h + yarnMask*((fuzzNoise-0.5)*0.032+pillMask*0.048))

	// Traditional Fair-Isle yarn palettes: crimson red, winter ivory, charcoal slate.
	var colShadow, colMid, colLight tknwlRGB
	switch colorID {
	case 1: // Winter ivory
		colShadow = tknwlRGB{0.34, 0.31, 0.26}
		colMid = tknwlRGB{0.86, 0.82, 0.73}
		colLight = tknwlRGB{0.96, 0.93, 0.86}
	case 2: // Charcoal slate
		colShadow = tknwlRGB{0.055, 0.06, 0.07}
		colMid = tknwlRGB{0.165, 0.18, 0.21}
		colLight = tknwlRGB{0.27, 0.29, 0.33}
	default: // Traditional Nordic crimson red (or -tint override)
		if opts.HasTint {
			colShadow, colMid, colLight = tknwlPaletteFromTint(opts.Tint)
		} else {
			colShadow = tknwlRGB{0.22, 0.04, 0.05}
			colMid = tknwlRGB{0.62, 0.12, 0.14}
			colLight = tknwlRGB{0.78, 0.21, 0.22}
		}
	}

	yarnCol := tknwlLerpRGB(colMid, colLight, tknwlClamp01(0.36*ply+0.24*fiber+0.22*fleeceFBM+0.18*stitchHash))

	// Wear gently softens colors with vintage wash fade and pale wool fuzz/pilling.
	fuzzCol := tknwlRGB{0.88, 0.85, 0.79}
	wearMask := tknwlClamp01(opts.Wear * (0.28 + 0.72*pillMask) * (0.4 + 0.6*yarnMask))
	yarnCol = tknwlLerpRGB(yarnCol, fuzzCol, wearMask*0.28)

	// Deep inter-stitch crevice AO darkening.
	creviceAO := tknwlClamp01(0.14 + 0.86*vh)
	shade := tknwlSmoothstep(0.06, 0.84, creviceAO)
	albedo := tknwlLerpRGB(colShadow, yarnCol, shade)

	roughness := tknwlClamp01(0.95 - 0.11*yarnMask*vh + (fuzzNoise-0.5)*0.05 + wearMask*0.04)

	return tknwlSample{
		albedo:    albedo,
		height:    h,
		roughness: roughness,
		creviceAO: creviceAO,
	}
}

// tknwlPaletteFromTint derives a natural wool shadow, midtone, and highlight triad from a hex tint.
func tknwlPaletteFromTint(tint tknwlRGB) (shadow, mid, light tknwlRGB) {
	shadow = tknwlRGB{
		r: tknwlClamp01(tint.r * 0.34),
		g: tknwlClamp01(tint.g * 0.32),
		b: tknwlClamp01(tint.b * 0.30),
	}
	mid = tint
	light = tknwlRGB{
		r: tknwlClamp01(tint.r*0.82 + 0.18),
		g: tknwlClamp01(tint.g*0.82 + 0.18),
		b: tknwlClamp01(tint.b*0.80 + 0.17),
	}
	return shadow, mid, light
}

// tknwlComputeSeamDiff measures mean absolute RGB difference across left/right and top/bottom tile edges.
func tknwlComputeSeamDiff(albedos []tknwlRGB, w, h int) float64 {
	if w <= 1 || h <= 1 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		a := albedos[y*w]
		b := albedos[y*w+(w-1)]
		sum += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
	}
	for x := 0; x < w; x++ {
		a := albedos[x]
		b := albedos[(h-1)*w+x]
		sum += math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)
	}
	return sum / float64(3*h+3*w)
}

func tknwlPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var total, amp, norm float64
	amp = 1.0
	for i := 0; i < octaves; i++ {
		total += amp * tknwlPeriodicValueNoise(u, v, px<<i, py<<i, seed+uint64(i)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func tknwlPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	uu := u - math.Floor(u)
	vv := v - math.Floor(v)
	x := uu * float64(px)
	y := vv * float64(py)
	ix, fx := tknwlFloorFrac(x)
	iy, fy := tknwlFloorFrac(y)

	x0 := tknwlWrapInt(ix, px)
	x1 := tknwlWrapInt(ix+1, px)
	y0 := tknwlWrapInt(iy, py)
	y1 := tknwlWrapInt(iy+1, py)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tknwlHash2D(uint64(x0), uint64(y0), seed)
	n10 := tknwlHash2D(uint64(x1), uint64(y0), seed)
	n01 := tknwlHash2D(uint64(x0), uint64(y1), seed)
	n11 := tknwlHash2D(uint64(x1), uint64(y1), seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tknwlHash1D(x, seed uint64) float64 {
	h := x*0xbf58476d1ce4e5b9 ^ seed*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tknwlHash2D(x, y, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ y*0xbf58476d1ce4e5b9 ^ seed*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tknwlFloorFrac(x float64) (int, float64) {
	f := math.Floor(x)
	return int(f), x - f
}

func tknwlWrapInt(i, period int) int {
	if period <= 0 {
		return 0
	}
	r := i % period
	if r < 0 {
		r += period
	}
	return r
}

func tknwlSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tknwlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tknwlClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tknwlLerpRGB(a, b tknwlRGB, t float64) tknwlRGB {
	return tknwlRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tknwlScaleRGB(c tknwlRGB, s float64) tknwlRGB {
	return tknwlRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tknwlToByte(x float64) uint8 {
	v := math.Round(tknwlClamp01(x) * 255.0)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}
