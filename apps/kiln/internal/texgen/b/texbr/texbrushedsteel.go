package texbr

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
	tbrstDefaultSize   = 512
	tbrstMinSize       = 16
	tbrstMaxSize       = 4096
	tbrstDefaultRepeat = 4
	tbrstMinRepeat     = 1
	tbrstMaxRepeat     = 32
	tbrstDefaultWear   = 0.30
	tbrstMinWear       = 0.0
	tbrstMaxWear       = 1.0
	tbrstDefaultSeed   = int64(42)
)

type tbrstStyle string

const (
	tbrstStyleLinear  tbrstStyle = "linear"
	tbrstStylePerlage tbrstStyle = "perlage"
	tbrstStyleMilled  tbrstStyle = "milled"
)

var tbrstStyles = []string{
	string(tbrstStyleLinear),
	string(tbrstStylePerlage),
	string(tbrstStyleMilled),
}

var tbrstNamedTints = []string{
	"steel",
	"chrome",
	"titanium",
	"aluminum",
	"bronze",
	"gunmetal",
}

var TexbrushedsteelCommand = &clikit.Command{
	Name:    "texbrushedsteel",
	Summary: "Generate seamless procedural anisotropic brushed stainless steel, engine-turned perlage metal, and CNC-milled aluminum PBR textures",
	Define:  tbrstDefine,
}

type tbrstOptions struct {
	Width  int
	Height int
	Repeat int
	Style  tbrstStyle
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrstOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tbrstReport struct {
	Out              string       `json:"out"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Style            string       `json:"style"`
	Tint             string       `json:"tint"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tbrstOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	MeanHeight       float64      `json:"meanHeight"`
	ContrastStdDev   float64      `json:"contrastStdDev"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tbrstResult struct {
	clikit.Result
	tbrstReport
}

type tbrstMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	MeanHeight       float64
	ContrastStdDev   float64
	SeamlessEdgeDiff float64
}

type tbrstRGB struct {
	r, g, b float64
}

type tbrstSample struct {
	r, g, b   float64
	height    float64
	roughness float64
	ao        float64
}

type tbrstScratch struct {
	cx, cy float64
	cosA   float64
	sinA   float64
	halfL  float64
	halfW  float64
	depth  float64
	bright float64
}

type tbrstState struct {
	opts      tbrstOptions
	seed      uint64
	baseColor tbrstRGB
	scratches []tbrstScratch
}

func tbrstDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		styleStr  string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&styleStr, "style", string(tbrstStyleLinear), "machined metal surface `style` ("+strings.Join(tbrstStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbrstDefaultSize, tbrstMinSize, tbrstMaxSize)
	fs.IntVar(&repeat, "repeat", tbrstDefaultRepeat, fmt.Sprintf("integer periodic pattern `repeat` count per tile (%d..%d)", tbrstMinRepeat, tbrstMaxRepeat))
	fs.StringVar(&tint, "tint", "steel", "metal alloy `tint` ("+strings.Join(tbrstNamedTints, ", ")+" or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tbrstDefaultWear, fmt.Sprintf("smudge, scuff, oxidation, and scratch `wear` intensity (%g..%g)", tbrstMinWear, tbrstMaxWear))
	fs.Int64Var(&seed, "seed", tbrstDefaultSeed, "deterministic integer `seed` for micro-striations, scratches, and smudges")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex brushedsteel takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex brushedsteel requires -o <prefix>")
		}

		style, err := tbrstParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tbrstMinRepeat || repeat > tbrstMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbrstMinRepeat, tbrstMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < tbrstMinWear || wear > tbrstMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", tbrstMinWear, tbrstMaxWear, wear)
		}

		tintNorm, _, err := tbrstParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tbrstOptions{
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Style:  style,
			Tint:   tintNorm,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tbrstGenerate(opts)
		paths := tbrstResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.Albedo, maps.Albedo},
			{paths.Normal, maps.Normal},
			{paths.Roughness, maps.Roughness},
			{paths.AO, maps.AO},
			{paths.Height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tbrstWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tbrstReport{
			Out:              outPrefix,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Style:            string(opts.Style),
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			Maps:             paths,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			MeanHeight:       maps.MeanHeight,
			ContrastStdDev:   maps.ContrastStdDev,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tbrstResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbrushedsteel"},
			tbrstReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.Albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrstParseStyle(s string) (tbrstStyle, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(tbrstStyleLinear):
		return tbrstStyleLinear, nil
	case string(tbrstStylePerlage):
		return tbrstStylePerlage, nil
	case string(tbrstStyleMilled):
		return tbrstStyleMilled, nil
	default:
		return "", fmt.Errorf("unknown style %q (want one of: %s)", s, strings.Join(tbrstStyles, ", "))
	}
}

func tbrstParseTint(s string) (string, tbrstRGB, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	switch norm {
	case "steel":
		return norm, tbrstRGB{r: 0.74, g: 0.76, b: 0.79}, nil
	case "chrome":
		return norm, tbrstRGB{r: 0.86, g: 0.88, b: 0.90}, nil
	case "titanium":
		return norm, tbrstRGB{r: 0.64, g: 0.63, b: 0.61}, nil
	case "aluminum":
		return norm, tbrstRGB{r: 0.80, g: 0.82, b: 0.84}, nil
	case "bronze":
		return norm, tbrstRGB{r: 0.72, g: 0.58, b: 0.42}, nil
	case "gunmetal":
		return norm, tbrstRGB{r: 0.36, g: 0.39, b: 0.43}, nil
	}
	if strings.HasPrefix(norm, "#") && len(norm) == 7 {
		v, err := strconv.ParseUint(norm[1:], 16, 32)
		if err == nil {
			r := float64((v>>16)&0xff) / 255.0
			g := float64((v>>8)&0xff) / 255.0
			b := float64(v&0xff) / 255.0
			return norm, tbrstRGB{r: r, g: g, b: b}, nil
		}
	}
	return "", tbrstRGB{}, fmt.Errorf("unknown tint %q (want one of: %s, or #RRGGBB)", s, strings.Join(tbrstNamedTints, ", "))
}

func tbrstResolvePaths(outPrefix string) tbrstOutputs {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tbrstOutputs{
			Albedo:    filepath.Join(outPrefix, "albedo.png"),
			Normal:    filepath.Join(outPrefix, "normal.png"),
			Roughness: filepath.Join(outPrefix, "roughness.png"),
			AO:        filepath.Join(outPrefix, "ao.png"),
			Height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tbrstOutputs{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func tbrstNewState(opts tbrstOptions) tbrstState {
	_, baseCol, err := tbrstParseTint(opts.Tint)
	if err != nil {
		baseCol = tbrstRGB{r: 0.74, g: 0.76, b: 0.79}
	}
	seedU := uint64(opts.Seed) ^ 0x5f3759df9e3779b9
	scratchCount := 18 + int(math.Round(opts.Wear*42.0))
	if opts.Wear <= 0.001 {
		scratchCount = 0
	}
	scratches := make([]tbrstScratch, scratchCount)
	for i := 0; i < scratchCount; i++ {
		idx := uint64(i + 1)
		cx := tbrstHash1(idx*7+1, seedU^0x1111)
		cy := tbrstHash1(idx*7+2, seedU^0x2222)
		var angle float64
		if opts.Style == tbrstStyleLinear {
			// Bias cross-scratches away from pure horizontal so they read against the brush grain.
			baseAng := (tbrstHash1(idx*7+3, seedU^0x3333)*1.4 + 0.25) * math.Pi
			if tbrstHash1(idx*7+4, seedU^0x4444) > 0.5 {
				baseAng = -baseAng
			}
			angle = baseAng
		} else {
			angle = tbrstHash1(idx*7+3, seedU^0x3333) * math.Pi * 2.0
		}
		halfL := 0.03 + tbrstHash1(idx*7+5, seedU^0x5555)*0.11
		halfW := 0.0012 + tbrstHash1(idx*7+6, seedU^0x6666)*0.0022
		depth := 0.35 + tbrstHash1(idx*7+7, seedU^0x7777)*0.65
		bright := tbrstHash1(idx*11+3, seedU^0x8888)
		scratches[i] = tbrstScratch{
			cx:     cx,
			cy:     cy,
			cosA:   math.Cos(angle),
			sinA:   math.Sin(angle),
			halfL:  halfL,
			halfW:  halfW,
			depth:  depth,
			bright: bright,
		}
	}
	return tbrstState{
		opts:      opts,
		seed:      seedU,
		baseColor: baseCol,
		scratches: scratches,
	}
}

func tbrstGenerate(opts tbrstOptions) tbrstMaps {
	st := tbrstNewState(opts)
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)

	albedo := image.NewNRGBA(rect)
	roughness := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, w*h)
	rawAO := make([]float64, w*h)

	var sumLuma, sumLumaSq, sumRough, sumHeight float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			s := tbrstEvalSample(u, v, &st)

			idx := y*w + x
			heights[idx] = s.height
			rawAO[idx] = s.ao

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: tbrstToByte(s.r),
				G: tbrstToByte(s.g),
				B: tbrstToByte(s.b),
				A: 255,
			})
			rb := tbrstToByte(s.roughness)
			roughness.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			hb := tbrstToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			luma := tbrstLuminance(s.r, s.g, s.b)
			sumLuma += luma
			sumLumaSq += luma * luma
			sumRough += s.roughness
			sumHeight += s.height
		}
	}

	normalStrength := 2.4
	switch opts.Style {
	case tbrstStylePerlage:
		normalStrength = 3.2
	case tbrstStyleMilled:
		normalStrength = 3.6
	}
	normal := tbrstBuildNormalMap(heights, w, h, normalStrength)
	aoMean := tbrstBuildAOMap(heights, rawAO, w, h, aoImg)

	total := float64(w * h)
	meanLuma := sumLuma / total
	variance := sumLumaSq/total - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	return tbrstMaps{
		Albedo:           albedo,
		Normal:           normal,
		Roughness:        roughness,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    meanLuma,
		MeanRoughness:    sumRough / total,
		MeanAO:           aoMean,
		MeanHeight:       sumHeight / total,
		ContrastStdDev:   math.Sqrt(variance),
		SeamlessEdgeDiff: tbrstSeamlessEdgeDiff(albedo),
	}
}

func tbrstEvalSample(u, v float64, st *tbrstState) tbrstSample {
	u = tbrstWrapUnit(u)
	v = tbrstWrapUnit(v)
	switch st.opts.Style {
	case tbrstStylePerlage:
		return tbrstEvalPerlage(u, v, st)
	case tbrstStyleMilled:
		return tbrstEvalMilled(u, v, st)
	default:
		return tbrstEvalLinear(u, v, st)
	}
}

// tbrstEvalLinear synthesizes anisotropic fine horizontally brushed stainless steel
// with dense micro-striations, subtle smudge roughness clouds, and hairline cross-scratches.
func tbrstEvalLinear(u, v float64, st *tbrstState) tbrstSample {
	rep := st.opts.Repeat
	wear := st.opts.Wear
	seed := st.seed

	// Multi-scale anisotropic horizontal brush striations (high Y frequency, low X frequency).
	coarseBrush := tbrstPeriodicFBM(u, v, rep*2, rep*24, 3, seed^0x101)
	fineBrush := tbrstPeriodicFBM(u, v, rep*4, rep*64, 3, seed^0x202)
	microGroove := tbrstPeriodicNoise(u, v, rep*6, rep*128, seed^0x303)

	// Subtle sinusoidal grain shimmer along V for crisp brushed filaments.
	grainWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*float64(rep*36)+coarseBrush*3.2)
	striation := 0.42*coarseBrush + 0.36*fineBrush + 0.14*microGroove + 0.08*grainWave

	// Faint vertical mill-rolling band sheen across the sheet.
	rollBand := tbrstPeriodicFBM(u, v, rep, rep*2, 2, seed^0x404)

	// Soft isotropic smudge / fingerprint roughness clouds.
	smudgeNoise := tbrstPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x505)
	smudge := tbrstSmoothstep(0.50, 0.80, smudgeNoise) * (0.20 + 0.80*wear)

	// Hairline cross-scratches.
	scDepth, scBright := tbrstEvalScratches(u, v, st)

	// Heightfield: fine horizontal micro-grooves + recessed cross-scratches.
	height := 0.50 + (striation-0.50)*0.42 + (rollBand-0.50)*0.08 - scDepth*0.26

	// Albedo: bright stainless tone modulated by anisotropic reflection contrast, smudges, and scratch glints.
	albedoMod := 0.88 + striation*0.22 + (rollBand-0.50)*0.07
	col := tbrstRGB{
		r: st.baseColor.r * albedoMod,
		g: st.baseColor.g * albedoMod,
		b: st.baseColor.b * albedoMod,
	}
	// Smudges slightly darken and warm/dull the steel.
	smudgeTint := tbrstRGB{r: col.r * 0.84, g: col.g * 0.83, b: col.b * 0.80}
	col = tbrstLerpRGB(col, smudgeTint, smudge*0.45)

	// Hairline scratches catch specular highlight on their rims and darken slightly inside deep troughs.
	if scDepth > 0 {
		scratchCol := tbrstLerpRGB(
			tbrstRGB{r: col.r * 0.72, g: col.g * 0.73, b: col.b * 0.76},
			tbrstRGB{r: tbrstClamp01(col.r + 0.18), g: tbrstClamp01(col.g + 0.18), b: tbrstClamp01(col.b + 0.20)},
			scBright,
		)
		col = tbrstLerpRGB(col, scratchCol, tbrstClamp01(scDepth*0.85))
	}

	// Roughness: brushed stainless sits around 0.20..0.34, rising on smudges and scratches.
	rough := 0.18 + (1.0-striation)*0.14 + smudge*0.26 + scDepth*0.22 + wear*0.04

	// AO: shallow darkening in deeper brush striations and scratch grooves.
	ao := 1.0 - (1.0-striation)*0.08 - scDepth*0.24 - smudge*0.05

	return tbrstSample{
		r:         tbrstClamp01(col.r),
		g:         tbrstClamp01(col.g),
		b:         tbrstClamp01(col.b),
		height:    tbrstClamp01(height),
		roughness: tbrstClamp01(rough),
		ao:        tbrstClamp01(ao),
	}
}

// tbrstEvalPerlage synthesizes vintage aviation/watchmaker/hot-rod engine-turned
// overlapping circular swirled stainless steel discs with concentric micro-grooves
// and gleaming low-roughness highlights.
func tbrstEvalPerlage(u, v float64, st *tbrstState) tbrstSample {
	rep := st.opts.Repeat
	wear := st.opts.Wear
	seed := st.seed

	cols := rep * 2
	rows := rep * 2
	invCols := 1.0 / float64(cols)
	invRows := 1.0 / float64(rows)
	discRadius := invCols * 0.74

	baseColIdx := int(math.Floor(u * float64(cols)))
	baseRowIdx := int(math.Floor(v * float64(rows)))

	bestScore := math.MaxFloat64
	secondScore := math.MaxFloat64
	bestDist := discRadius
	bestAngle := 0.0
	bestHash := 0.0

	for dr := -2; dr <= 2; dr++ {
		rawRow := baseRowIdx + dr
		wRow := ((rawRow % rows) + rows) % rows
		stagger := 0.0
		if wRow%2 == 1 {
			stagger = 0.5
		}
		for dc := -2; dc <= 2; dc++ {
			rawCol := baseColIdx + dc
			wCol := ((rawCol % cols) + cols) % cols

			cellHash := tbrstHash2(uint64(wCol), uint64(wRow), seed^0x9101)
			jx := (tbrstHash2(uint64(wCol), uint64(wRow), seed^0x9102) - 0.5) * 0.06 * invCols
			jy := (tbrstHash2(uint64(wCol), uint64(wRow), seed^0x9103) - 0.5) * 0.06 * invRows

			cx := tbrstWrapUnit((float64(wCol)+0.5+stagger)*invCols + jx)
			cy := tbrstWrapUnit((float64(wRow)+0.5)*invRows + jy)

			dx := tbrstWrapDelta(u, cx)
			dy := tbrstWrapDelta(v, cy)
			dist := math.Hypot(dx, dy)

			// Periodic priority: normalized radial distance with slight per-disc depth bias
			// produces crisp interlocking overlapping perlage lenses seamlessly across tile seams.
			score := dist/discRadius + (cellHash-0.5)*0.08
			if score < bestScore {
				secondScore = bestScore
				bestScore = score
				bestDist = dist
				bestAngle = math.Atan2(dy, dx)
				bestHash = cellHash
			} else if score < secondScore {
				secondScore = score
			}
		}
	}

	normR := tbrstClamp01(bestDist / discRadius)
	overlapEdge := 1.0 - tbrstSmoothstep(0.0, 0.14, secondScore-bestScore)

	// Dense concentric engine-turned abrasive rings inside each disc.
	ringFreq := 18.0 + bestHash*5.0
	ringPhase := bestHash * math.Pi * 2.0
	concentric := 0.5 + 0.5*math.Sin(2.0*math.Pi*normR*ringFreq+ringPhase)
	fineRings := 0.5 + 0.5*math.Sin(2.0*math.Pi*normR*ringFreq*2.5-ringPhase)
	groove := 0.65*concentric + 0.35*fineRings

	// Anisotropic circular brushed sheen (two-lobe specular reflection rotating around disc center).
	anisoAngle := bestAngle - (0.35 + bestHash*0.25)
	sheen := 0.5 + 0.5*math.Cos(2.0*anisoAngle)
	sheen = math.Pow(sheen, 1.35)

	// Center abrasive pivot dimple and outer disc rim lip.
	centerDimple := 1.0 - tbrstSmoothstep(0.0, 0.12, normR)
	rimHighlight := tbrstSmoothstep(0.84, 0.96, normR) * (1.0 - tbrstSmoothstep(0.96, 1.02, normR))

	// Wear patina and fine cross-scratches.
	patinaNoise := tbrstPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x9204)
	patina := tbrstSmoothstep(0.52, 0.82, patinaNoise) * wear
	scDepth, scBright := tbrstEvalScratches(u, v, st)

	// Height: slightly cupped disc interior with concentric micro-grooves and overlap ridge.
	height := 0.54 + (groove-0.50)*0.30 + rimHighlight*0.14 - overlapEdge*0.18 - centerDimple*0.08 - scDepth*0.22

	// Albedo: gleaming brushed metal with strong radial anisotropic highlights.
	toneVar := 0.94 + bestHash*0.10
	brightMod := toneVar * (0.82 + sheen*0.26 + groove*0.09 + rimHighlight*0.08 - overlapEdge*0.14)
	col := tbrstRGB{
		r: st.baseColor.r * brightMod,
		g: st.baseColor.g * brightMod,
		b: st.baseColor.b * brightMod,
	}
	patinaCol := tbrstRGB{r: col.r * 0.80, g: col.g * 0.78, b: col.b * 0.74}
	col = tbrstLerpRGB(col, patinaCol, patina*0.42)
	if scDepth > 0 {
		scCol := tbrstLerpRGB(
			tbrstRGB{r: col.r * 0.70, g: col.g * 0.72, b: col.b * 0.75},
			tbrstRGB{r: tbrstClamp01(col.r + 0.16), g: tbrstClamp01(col.g + 0.16), b: tbrstClamp01(col.b + 0.18)},
			scBright,
		)
		col = tbrstLerpRGB(col, scCol, tbrstClamp01(scDepth*0.80))
	}

	// Roughness: gleaming low roughness on polished perlage sheen, higher in overlap seams & wear.
	rough := 0.11 + (1.0-sheen)*0.11 + (1.0-groove)*0.07 + overlapEdge*0.14 + patina*0.26 + scDepth*0.20 + wear*0.03

	// AO: crisp darkening along overlapping disc boundaries and center dimple.
	ao := 1.0 - overlapEdge*0.28 - (1.0-groove)*0.07 - centerDimple*0.08 - scDepth*0.20

	return tbrstSample{
		r:         tbrstClamp01(col.r),
		g:         tbrstClamp01(col.g),
		b:         tbrstClamp01(col.b),
		height:    tbrstClamp01(height),
		roughness: tbrstClamp01(rough),
		ao:        tbrstClamp01(ao),
	}
}

// tbrstEvalMilled synthesizes heavy CNC-machined billet aluminum & steel plate with
// overlapping curved end-mill cutter arcs, faint coolant oxidation, and edge scuff wear.
func tbrstEvalMilled(u, v float64, st *tbrstState) tbrstSample {
	rep := st.opts.Repeat
	wear := st.opts.Wear
	seed := st.seed

	// Parallel CNC face-mill passes along U, stepped across V with slight overlap.
	lanes := rep * 2
	invLanes := 1.0 / float64(lanes)
	cutterRadius := invLanes * 0.72

	vScaled := v * float64(lanes)
	laneIdx := int(math.Floor(vScaled))
	wLane := ((laneIdx % lanes) + lanes) % lanes
	laneLocalV := vScaled - float64(laneIdx) - 0.5 // [-0.5, 0.5)

	// Alternating climb / conventional milling pass direction per lane.
	passDir := 1.0
	if wLane%2 == 1 {
		passDir = -1.0
	}
	laneHash := tbrstHash1(uint64(wLane+1), seed^0xa101)

	// Step-over ridge at lane boundaries (|laneLocalV| -> 0.5).
	distToSeam := 0.5 - math.Abs(laneLocalV)
	seamCrease := 1.0 - tbrstSmoothstep(0.0, 0.10, distToSeam)
	edgeScuffMask := (1.0 - tbrstSmoothstep(0.0, 0.18, distToSeam)) * wear

	// Curved end-mill cutter arcs advancing periodically along U.
	// Using a periodic arc wave whose wavefront curves with sqrt(R^2 - dy^2) guarantees
	// exact periodicity in U and V while reproducing authentic circular face-mill scallops.
	dy := laneLocalV * invLanes
	radSq := cutterRadius*cutterRadius - dy*dy
	if radSq < 0 {
		radSq = 0
	}
	arcOffset := math.Sqrt(radSq)

	arcFreq := float64(rep * 14)
	primaryArcPhase := 2.0 * math.Pi * (u*arcFreq*passDir + arcOffset*arcFreq + laneHash)
	trailingArcPhase := 2.0 * math.Pi * (u*arcFreq*passDir - arcOffset*arcFreq*0.85 + laneHash*1.7)

	primaryCutter := 0.5 + 0.5*math.Sin(primaryArcPhase)
	trailingCutter := 0.5 + 0.5*math.Sin(trailingArcPhase)
	// Leading cutter tooth cuts deeper than the trailing back-cut mark.
	cutterGrooves := 0.72*primaryCutter + 0.28*trailingCutter

	// High-frequency chatter vibration along the cutter arc.
	chatter := tbrstPeriodicFBM(u, v, rep*16, rep*8, 2, seed^0xa202)
	cutterProfile := 0.80*cutterGrooves + 0.20*chatter

	// Faint coolant oxidation / heat-tint stains (periodic low-frequency clouds).
	oxideCloud := tbrstPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0xa303)
	oxideMask := tbrstSmoothstep(0.46, 0.78, oxideCloud) * (0.18 + 0.82*wear)
	oxideHue := tbrstPeriodicNoise(u, v, rep*3, rep*3, seed^0xa404)

	// Edge scuff noise near pass boundaries.
	scuffNoise := tbrstPeriodicFBM(u, v, rep*8, rep*16, 3, seed^0xa505)
	edgeScuff := edgeScuffMask * tbrstSmoothstep(0.38, 0.74, scuffNoise)

	scDepth, scBright := tbrstEvalScratches(u, v, st)

	// Height: machined cutter arc relief, recessed step-over lane trough, edge scuffing, and scratches.
	height := 0.52 + (cutterProfile-0.50)*0.36 - seamCrease*0.24 - edgeScuff*0.14 - scDepth*0.24

	// Albedo: raw billet metal with lane-to-lane sheen shift, cutter arc contrast, and faint coolant oxidation.
	laneShift := 0.94 + laneHash*0.09
	if passDir < 0 {
		laneShift *= 0.97
	}
	brightMod := laneShift * (0.86 + cutterProfile*0.20 - seamCrease*0.12 + edgeScuff*0.10)
	col := tbrstRGB{
		r: st.baseColor.r * brightMod,
		g: st.baseColor.g * brightMod,
		b: st.baseColor.b * brightMod,
	}

	// Coolant oxidation shifts tint subtly between faint straw-amber and cool slate-blue-gray.
	warmOxide := tbrstRGB{r: col.r * 0.90, g: col.g * 0.84, b: col.b * 0.73}
	coolOxide := tbrstRGB{r: col.r * 0.78, g: col.g * 0.83, b: col.b * 0.89}
	oxideCol := tbrstLerpRGB(warmOxide, coolOxide, oxideHue)
	col = tbrstLerpRGB(col, oxideCol, oxideMask*0.48)

	if scDepth > 0 {
		scCol := tbrstLerpRGB(
			tbrstRGB{r: col.r * 0.72, g: col.g * 0.74, b: col.b * 0.77},
			tbrstRGB{r: tbrstClamp01(col.r + 0.16), g: tbrstClamp01(col.g + 0.16), b: tbrstClamp01(col.b + 0.18)},
			scBright,
		)
		col = tbrstLerpRGB(col, scCol, tbrstClamp01(scDepth*0.82))
	}

	// Roughness: CNC-milled billet sits slightly rougher than mirror perlage (~0.24..0.44),
	// with duller oxidation patches and scuffed pass edges.
	rough := 0.22 + (1.0-cutterProfile)*0.16 + seamCrease*0.14 + oxideMask*0.24 + edgeScuff*0.20 + scDepth*0.20 + wear*0.04

	// AO: darker step-over seams, cutter trough bottoms, and scratches.
	ao := 1.0 - seamCrease*0.30 - (1.0-cutterProfile)*0.10 - oxideMask*0.06 - scDepth*0.22

	return tbrstSample{
		r:         tbrstClamp01(col.r),
		g:         tbrstClamp01(col.g),
		b:         tbrstClamp01(col.b),
		height:    tbrstClamp01(height),
		roughness: tbrstClamp01(rough),
		ao:        tbrstClamp01(ao),
	}
}

func tbrstEvalScratches(u, v float64, st *tbrstState) (depth, bright float64) {
	if len(st.scratches) == 0 {
		return 0, 0
	}
	wearScale := 0.35 + 0.65*st.opts.Wear
	for i := range st.scratches {
		sc := &st.scratches[i]
		dx := tbrstWrapDelta(u, sc.cx)
		dy := tbrstWrapDelta(v, sc.cy)

		along := dx*sc.cosA + dy*sc.sinA
		absAlong := math.Abs(along)
		if absAlong >= sc.halfL {
			continue
		}
		perp := math.Abs(-dx*sc.sinA + dy*sc.cosA)
		if perp >= sc.halfW {
			continue
		}

		// Taper scratch smoothly toward both ends and across its cross-section.
		lenFade := 1.0 - tbrstSmoothstep(sc.halfL*0.65, sc.halfL, absAlong)
		widthFade := 1.0 - tbrstSmoothstep(0.0, sc.halfW, perp)
		d := lenFade * widthFade * sc.depth * wearScale
		if d > depth {
			depth = d
			bright = sc.bright
		}
	}
	return tbrstClamp01(depth), bright
}

// tbrstBuildNormalMap computes a 100% seamless tangent-space normal map from a
// periodic heightfield using a wrapped 3x3 Sobel kernel.
func tbrstBuildNormalMap(heights []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	scaleX := min(max(strength*(float64(w)/256.0), 0.8), 8.0)
	scaleY := min(max(strength*(float64(h)/256.0), 0.8), 8.0)

	at := func(x, y int) float64 {
		wx := ((x % w) + w) % w
		wy := ((y % h) + h) % h
		return heights[wy*w+wx]
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tl := at(x-1, y-1)
			tc := at(x, y-1)
			tr := at(x+1, y-1)
			ml := at(x-1, y)
			mr := at(x+1, y)
			bl := at(x-1, y+1)
			bc := at(x, y+1)
			br := at(x+1, y+1)

			gx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			gy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -gx * scaleX
			ny := -gy * scaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tbrstToByte(nx*0.5 + 0.5),
				G: tbrstToByte(ny*0.5 + 0.5),
				B: tbrstToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

// tbrstBuildAOMap combines per-pixel analytic AO with wrapped neighborhood cavity
// occlusion from the heightfield so crevices darken seamlessly across tile edges.
func tbrstBuildAOMap(heights, rawAO []float64, w, h int, dst *image.NRGBA) float64 {
	atH := func(x, y int) float64 {
		wx := ((x % w) + w) % w
		wy := ((y % h) + h) % h
		return heights[wy*w+wx]
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := heights[idx]
			avg := (atH(x-1, y) + atH(x+1, y) + atH(x, y-1) + atH(x, y+1) +
				atH(x-2, y) + atH(x+2, y) + atH(x, y-2) + atH(x, y+2)) * 0.125
			cavity := 0.0
			if avg > h0 {
				cavity = (avg - h0) * 1.4
			}
			ao := tbrstClamp01(rawAO[idx] - cavity)
			sumAO += ao
			b := tbrstToByte(ao)
			dst.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return sumAO / float64(w*h)
}

func tbrstPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	var sum, ampSum float64
	amp := 1.0
	fx, fy := freqX, freqY
	for i := 0; i < octaves; i++ {
		sum += amp * tbrstPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b9)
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

func tbrstPeriodicNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	px := tbrstWrapUnit(u) * float64(freqX)
	py := tbrstWrapUnit(v) * float64(freqY)

	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	tx := px - float64(x0)
	ty := py - float64(y0)

	ix0 := ((x0 % freqX) + freqX) % freqX
	iy0 := ((y0 % freqY) + freqY) % freqY
	ix1 := (ix0 + 1) % freqX
	iy1 := (iy0 + 1) % freqY

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	n00 := tbrstHash2(uint64(ix0), uint64(iy0), seed)
	n10 := tbrstHash2(uint64(ix1), uint64(iy0), seed)
	n01 := tbrstHash2(uint64(ix0), uint64(iy1), seed)
	n11 := tbrstHash2(uint64(ix1), uint64(iy1), seed)

	nx0 := tbrstLerp(n00, n10, sx)
	nx1 := tbrstLerp(n01, n11, sx)
	return tbrstLerp(nx0, nx1, sy)
}

func tbrstHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tbrstHash2(x, y, seed uint64) float64 {
	return tbrstHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tbrstWrapUnit(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tbrstWrapDelta(a, b float64) float64 {
	d := a - b
	d -= math.Round(d)
	return d
}

func tbrstSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += tbrstRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tbrstRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tbrstRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tbrstWritePNG(path string, img image.Image) error {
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

func tbrstLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbrstLerpRGB(a, b tbrstRGB, t float64) tbrstRGB {
	return tbrstRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrstSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbrstClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tbrstClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbrstToByte(v float64) uint8 {
	v = tbrstClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tbrstLuminance(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}
