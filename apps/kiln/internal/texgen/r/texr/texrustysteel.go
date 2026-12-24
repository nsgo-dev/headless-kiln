package texr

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
	trstsDefaultSize   = 512
	trstsMinSize       = 16
	trstsMaxSize       = 4096
	trstsDefaultRepeat = 4
	trstsMinRepeat     = 1
	trstsMaxRepeat     = 32
	trstsDefaultWear   = 0.55
	trstsMinWear       = 0.0
	trstsMaxWear       = 1.0
	trstsDefaultSeed   = int64(42)
)

type trstsStyle string

const (
	trstsStyleHull      trstsStyle = "hull"
	trstsStyleCorten    trstsStyle = "corten"
	trstsStyleBlistered trstsStyle = "blistered"
)

var trstsStyles = []string{
	string(trstsStyleHull),
	string(trstsStyleCorten),
	string(trstsStyleBlistered),
}

var trstsNamedTints = []string{
	"oxide",
	"corten",
	"navy",
	"ochre",
	"slate",
	"crimson",
}

var TexrustysteelCommand = &clikit.Command{
	Name:    "texrustysteel",
	Summary: "Generate seamless procedural corroded shipyard hull, flaking red-oxide Corten weathering steel, and blistered painted industrial steel PBR textures",
	Define:  trstsDefine,
}

type trstsOptions struct {
	Width  int
	Height int
	Repeat int
	Style  trstsStyle
	Tint   string
	Wear   float64
	Seed   int64
}

type trstsOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type trstsReport struct {
	Out              string       `json:"out"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Style            string       `json:"style"`
	Tint             string       `json:"tint"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             trstsOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	MeanHeight       float64      `json:"meanHeight"`
	ContrastStdDev   float64      `json:"contrastStdDev"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type trstsResult struct {
	clikit.Result
	trstsReport
}

type trstsMaps struct {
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

type trstsRGB struct {
	r, g, b float64
}

type trstsSample struct {
	r, g, b   float64
	height    float64
	roughness float64
	ao        float64
}

type trstsWorleyHit struct {
	f1   float64
	f2   float64
	edge float64
	hash float64
}

type trstsState struct {
	opts      trstsOptions
	seed      uint64
	baseColor trstsRGB
}

func trstsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", string(trstsStyleHull), "corroded steel surface `style` ("+strings.Join(trstsStyles, ", ")+"), or a steel plate grid with a hex -tint: hull-plate (weathered ship-hull plates), peeling (peeling painted bulkhead) or flaked (flaked oxide scale)")
	size := clikit.SizeVar(fs, trstsDefaultSize, trstsMinSize, trstsMaxSize)
	fs.Lookup("size").Usage = fmt.Sprintf("output size `N|WxH` in pixels, each side %d..%d (%d..%d with hull-plate, peeling or flaked)", trstsMinSize, trstsMaxSize, trstpMinSize, trstpMaxSize)
	fs.IntVar(&repeat, "repeat", trstsDefaultRepeat, fmt.Sprintf("integer periodic plate/pattern `repeat` count per tile (%d..%d; with hull-plate, peeling or flaked %d by default and %d..%d)", trstsMinRepeat, trstsMaxRepeat, trstpDefaultRepeat, trstpMinRepeat, trstpMaxRepeat))
	fs.StringVar(&tint, "tint", "oxide", "oxide or industrial paint `tint` ("+strings.Join(trstsNamedTints, ", ")+" or #RRGGBB; with hull-plate, peeling or flaked only #RRGGBB, unset by default)")
	fs.Float64Var(&wear, "wear", trstsDefaultWear, fmt.Sprintf("corrosion, pitting, rust bleed-through, and paint flaking `wear` coverage (%g..%g; the style's own default with hull-plate, peeling or flaked)", trstsMinWear, trstsMaxWear))
	fs.Int64Var(&seed, "seed", trstsDefaultSeed, "deterministic integer `seed` for corrosion pits, rust flakes, drips, and blisters")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex rustysteel takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex rustysteel requires -o <prefix>")
		}
		if key := strings.ToLower(strings.TrimSpace(styleStr)); trstsPlateStyles[key] != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return trstpRun(a, set, outPrefix, key, size, repeat, tint, wear, seed, asJSON)
		}

		style, err := trstsParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < trstsMinRepeat || repeat > trstsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", trstsMinRepeat, trstsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < trstsMinWear || wear > trstsMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", trstsMinWear, trstsMaxWear, wear)
		}

		tintNorm, _, err := trstsParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := trstsOptions{
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Style:  style,
			Tint:   tintNorm,
			Wear:   wear,
			Seed:   seed,
		}

		maps := trstsGenerate(opts)
		paths := trstsResolvePaths(outPrefix)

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
			if err := trstsWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := trstsReport{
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

		doc := trstsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texrustysteel"},
			trstsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.Albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trstsParseStyle(s string) (trstsStyle, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(trstsStyleHull):
		return trstsStyleHull, nil
	case string(trstsStyleCorten):
		return trstsStyleCorten, nil
	case string(trstsStyleBlistered):
		return trstsStyleBlistered, nil
	default:
		return "", fmt.Errorf("unknown style %q (want one of: %s, hull-plate, peeling, flaked)", s, strings.Join(trstsStyles, ", "))
	}
}

func trstsParseTint(s string) (string, trstsRGB, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	switch norm {
	case "oxide":
		return norm, trstsRGB{r: 0.56, g: 0.24, b: 0.13}, nil
	case "corten":
		return norm, trstsRGB{r: 0.68, g: 0.34, b: 0.14}, nil
	case "navy":
		return norm, trstsRGB{r: 0.18, g: 0.29, b: 0.42}, nil
	case "ochre":
		return norm, trstsRGB{r: 0.68, g: 0.48, b: 0.18}, nil
	case "slate":
		return norm, trstsRGB{r: 0.30, g: 0.35, b: 0.40}, nil
	case "crimson":
		return norm, trstsRGB{r: 0.56, g: 0.17, b: 0.15}, nil
	}
	if strings.HasPrefix(norm, "#") && len(norm) == 7 {
		v, err := strconv.ParseUint(norm[1:], 16, 32)
		if err == nil {
			r := float64((v>>16)&0xff) / 255.0
			g := float64((v>>8)&0xff) / 255.0
			b := float64(v&0xff) / 255.0
			return norm, trstsRGB{r: r, g: g, b: b}, nil
		}
	}
	return "", trstsRGB{}, fmt.Errorf("unknown tint %q (want one of: %s, or #RRGGBB)", s, strings.Join(trstsNamedTints, ", "))
}

func trstsResolvePaths(outPrefix string) trstsOutputs {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return trstsOutputs{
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
	return trstsOutputs{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func trstsNewState(opts trstsOptions) trstsState {
	_, baseCol, err := trstsParseTint(opts.Tint)
	if err != nil {
		baseCol = trstsRGB{r: 0.56, g: 0.24, b: 0.13}
	}
	seedU := uint64(opts.Seed) ^ 0x6a09e667f3bcc909
	return trstsState{
		opts:      opts,
		seed:      seedU,
		baseColor: baseCol,
	}
}

func trstsGenerate(opts trstsOptions) trstsMaps {
	st := trstsNewState(opts)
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
			s := trstsEvalSample(u, v, &st)

			idx := y*w + x
			heights[idx] = s.height
			rawAO[idx] = s.ao

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: trstsToByte(s.r),
				G: trstsToByte(s.g),
				B: trstsToByte(s.b),
				A: 255,
			})
			rb := trstsToByte(s.roughness)
			roughness.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			hb := trstsToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			luma := trstsLuminance(s.r, s.g, s.b)
			sumLuma += luma
			sumLumaSq += luma * luma
			sumRough += s.roughness
			sumHeight += s.height
		}
	}

	normalStrength := 4.2
	switch opts.Style {
	case trstsStyleCorten:
		normalStrength = 2.4
	case trstsStyleBlistered:
		normalStrength = 3.8
	}
	normal := trstsBuildNormalMap(heights, w, h, normalStrength)
	aoMean := trstsBuildAOMap(heights, rawAO, w, h, aoImg)

	total := float64(w * h)
	meanLuma := sumLuma / total
	variance := sumLumaSq/total - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	return trstsMaps{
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
		SeamlessEdgeDiff: trstsSeamlessEdgeDiff(albedo),
	}
}

func trstsEvalSample(u, v float64, st *trstsState) trstsSample {
	u = trstsWrapUnit(u)
	v = trstsWrapUnit(v)
	switch st.opts.Style {
	case trstsStyleCorten:
		return trstsEvalCorten(u, v, st)
	case trstsStyleBlistered:
		return trstsEvalBlistered(u, v, st)
	default:
		return trstsEvalHull(u, v, st)
	}
}

// trstsEvalHull synthesizes deep pitted flaking shipyard hull rust with staggered
// welded steel plates, multi-layered red-oxide flaking scales, deep corrosion pits,
// and vertical saltwater rust runoff streaks.
func trstsEvalHull(u, v float64, st *trstsState) trstsSample {
	rep := st.opts.Repeat
	wear := st.opts.Wear
	seed := st.seed

	// Staggered welded shipyard hull plates.
	rows := rep
	cols := rep
	vPlate := v * float64(rows)
	rowIdx := int(math.Floor(vPlate))
	wRow := ((rowIdx % rows) + rows) % rows
	localV := vPlate - float64(rowIdx)

	stagger := 0.0
	if wRow%2 == 1 {
		stagger = 0.5
	}
	uPlate := trstsWrapUnit(u+stagger/float64(cols)) * float64(cols)
	colIdx := int(math.Floor(uPlate))
	wCol := ((colIdx % cols) + cols) % cols
	localU := uPlate - float64(colIdx)

	plateHash := trstsHash2(uint64(wCol), uint64(wRow), seed^0x1101)

	// Distort weld bead width slightly with periodic noise for hand-welded bead feel.
	weldRipple := trstsPeriodicNoise(u, v, rep*16, rep*16, seed^0x1102)
	distH := math.Min(localV, 1.0-localV)
	distV := math.Min(localU, 1.0-localU)
	seamDist := math.Min(distH, distV)

	// Narrow dark crevice at the plate butt joint flanked by a raised weld bead.
	seamCrevice := 1.0 - trstsSmoothstep(0.0, 0.016, seamDist)
	weldBead := trstsSmoothstep(0.010, 0.024, seamDist) * (1.0 - trstsSmoothstep(0.024, 0.052+weldRipple*0.016, seamDist))
	weldBead *= 0.70 + 0.30*weldRipple

	// Periodic domain warp for organic corrosion fronts.
	warpU := (trstsPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x1201) - 0.5) * 0.055
	warpV := (trstsPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x1202) - 0.5) * 0.055
	wu := trstsWrapUnit(u + warpU)
	wv := trstsWrapUnit(v + warpV)

	// Broad corrosion coverage mask biased higher near welded seams where water traps.
	macroRust := trstsPeriodicFBM(wu, wv, rep*2, rep*2, 4, seed^0x1301)
	seamBias := (1.0 - trstsSmoothstep(0.0, 0.22, seamDist)) * 0.24
	rustField := macroRust*0.82 + seamBias + (wear-0.5)*0.58

	// Cellular flaking oxide scales (Worley cells) that peel and step down abruptly.
	flakeCell := trstsPeriodicWorley(wu, wv, rep*5, rep*5, seed^0x1401)
	flakeScaleField := rustField + (flakeCell.hash-0.5)*0.22
	flakeMask := trstsSmoothstep(0.30, 0.54, flakeScaleField)
	// Crisp lifted rim along flaking scale boundaries.
	flakeRim := (1.0 - trstsSmoothstep(0.0, 0.14, flakeCell.edge)) * flakeMask * (0.35 + 0.65*wear)

	// Deep corrosion pits (two scales of Worley cavities + ridged micro-erosion).
	pitCoarse := trstsPeriodicWorley(u, v, rep*7, rep*7, seed^0x1501)
	pitFine := trstsPeriodicWorley(u, v, rep*14, rep*14, seed^0x1502)
	pitDepthCoarse := math.Pow(1.0-trstsSmoothstep(0.0, 0.42, pitCoarse.f1), 1.7)
	pitDepthFine := math.Pow(1.0-trstsSmoothstep(0.0, 0.36, pitFine.f1), 1.5)
	pitPresence := trstsSmoothstep(0.34, 0.68, rustField+0.12) * (0.25 + 0.75*wear)
	pitDepth := trstsClamp01((pitDepthCoarse*0.68 + pitDepthFine*0.32) * pitPresence)

	// Vertical rust-water runoff streaks below horizontal seams and corrosion pockets.
	streak := trstsStreakFBM(u, v, rep*10, rep*2, 3, seed^0x1601)
	dripMask := trstsSmoothstep(0.46, 0.80, streak) * (0.25 + 0.75*wear) * (0.45 + 0.55*(1.0-trstsSmoothstep(0.0, 0.45, localV)))

	// High-frequency granular iron-oxide crust and ridged scale fracture detail.
	crustGrain := trstsPeriodicFBM(u, v, rep*16, rep*16, 3, seed^0x1701)
	ridgedDetail := trstsPeriodicRidgedFBM(u, v, rep*8, rep*8, 3, seed^0x1702)

	// Color palette: dark mill-scale hull steel -> deep ferric umber -> flaking red-oxide -> active orange bloom.
	steelCol := trstsRGB{
		r: 0.16 + plateHash*0.04,
		g: 0.18 + plateHash*0.04,
		b: 0.21 + plateHash*0.04,
	}
	deepPitCol := trstsRGB{r: 0.13, g: 0.06, b: 0.04}
	darkOxideCol := trstsRGB{
		r: trstsLerp(0.28, st.baseColor.r*0.72, 0.55),
		g: trstsLerp(0.11, st.baseColor.g*0.62, 0.55),
		b: trstsLerp(0.06, st.baseColor.b*0.55, 0.55),
	}
	flakeRedCol := trstsLerpRGB(
		trstsRGB{r: 0.52, g: 0.19, b: 0.09},
		st.baseColor,
		0.60,
	)
	activeOrangeCol := trstsRGB{r: 0.76, g: 0.34, b: 0.11}

	// Blend base dark steel with dark rust crust, flaking red-oxide scales, and orange drip bloom.
	col := trstsLerpRGB(steelCol, darkOxideCol, trstsSmoothstep(0.18, 0.48, rustField))
	col = trstsLerpRGB(col, flakeRedCol, flakeMask*(0.55+0.45*crustGrain))
	col = trstsLerpRGB(col, activeOrangeCol, trstsClamp01(dripMask*0.58+flakeRim*0.55+ridgedDetail*flakeMask*0.22))
	col = trstsLerpRGB(col, deepPitCol, pitDepth*0.80)

	// Weld bead catches slightly cooler metallic-slag highlights where less corroded.
	weldCol := trstsRGB{r: 0.28, g: 0.27, b: 0.26}
	col = trstsLerpRGB(col, weldCol, weldBead*(1.0-flakeMask*0.65)*0.45)
	col = trstsLerpRGB(col, deepPitCol, seamCrevice*0.75)

	// Heightfield: steel plate baseline + raised weld bead + stepped flaking scales + curled flake rims - deep corrosion pits.
	height := 0.50 +
		(plateHash-0.5)*0.04 +
		weldBead*0.18 -
		seamCrevice*0.24 +
		flakeMask*0.11 +
		flakeRim*0.10 +
		(crustGrain-0.5)*0.12 +
		(ridgedDetail-0.5)*0.08 -
		pitDepth*0.36

	// Roughness: bare weathered hull steel (~0.48) vs matte flaking red-oxide crust (~0.84..0.95).
	rough := 0.48 +
		(1.0-crustGrain)*0.08 +
		flakeMask*0.30 +
		pitDepth*0.16 +
		dripMask*0.10 +
		wear*0.08 -
		weldBead*0.06

	// AO: deep occlusion in pits, seam crevices, and under flaking scale rims.
	ao := 1.0 - pitDepth*0.44 - seamCrevice*0.38 - flakeRim*0.22 - (1.0-crustGrain)*0.07

	return trstsSample{
		r:         trstsClamp01(col.r),
		g:         trstsClamp01(col.g),
		b:         trstsClamp01(col.b),
		height:    trstsClamp01(height),
		roughness: trstsClamp01(rough),
		ao:        trstsClamp01(ao),
	}
}

// trstsEvalCorten synthesizes architectural warm orange Corten weathering steel
// plates with hairline shadow-gap joints, velvety fine-grained iron-oxide patina,
// organic magnetite clouding, and soft vertical rainwater runoff banding.
func trstsEvalCorten(u, v float64, st *trstsState) trstsSample {
	rep := st.opts.Repeat
	wear := st.opts.Wear
	seed := st.seed

	// Clean architectural Corten facade panel grid with crisp shadow-gap joints.
	// Half-panel offset keeps joints off pixel 0 so tile borders sit in smooth interior steel.
	cols := rep
	rows := rep
	uPanel := trstsWrapUnit(u+0.5/float64(cols)) * float64(cols)
	vPanel := trstsWrapUnit(v+0.5/float64(rows)) * float64(rows)
	colIdx := int(math.Floor(uPanel))
	rowIdx := int(math.Floor(vPanel))
	wCol := ((colIdx % cols) + cols) % cols
	wRow := ((rowIdx % rows) + rows) % rows
	localU := uPanel - float64(colIdx)
	localV := vPanel - float64(rowIdx)

	panelHash := trstsHash2(uint64(wCol), uint64(wRow), seed^0x2101)

	distU := math.Min(localU, 1.0-localU)
	distV := math.Min(localV, 1.0-localV)
	edgeDist := math.Min(distU, distV)
	panelJoint := 1.0 - trstsSmoothstep(0.0, 0.015, edgeDist)
	panelBevel := trstsSmoothstep(0.012, 0.026, edgeDist) * (1.0 - trstsSmoothstep(0.026, 0.044, edgeDist))

	// Domain-warped broad patina clouding (warm burnt-orange vs matured deep umber).
	warpU := (trstsPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x2201) - 0.5) * 0.08
	warpV := (trstsPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0x2202) - 0.5) * 0.08
	wu := trstsWrapUnit(u + warpU)
	wv := trstsWrapUnit(v + warpV)

	patinaCloud := trstsPeriodicFBM(wu, wv, rep*2, rep*2, 4, seed^0x2301)
	patinaMid := trstsPeriodicFBM(u, v, rep*5, rep*5, 3, seed^0x2302)

	// Characteristic Corten vertical rain-wash tiger-striping.
	rainStreak := trstsStreakFBM(u, v, rep*8, rep, 4, seed^0x2401)
	fineStreak := trstsStreakFBM(u, v, rep*18, rep*2, 3, seed^0x2402)
	washBand := trstsClamp01((0.65*rainStreak + 0.35*fineStreak) * (0.45 + 0.55*wear))

	// Tight, velvety sandy micro-grain across the stabilized oxide skin.
	velvetGrain := trstsPeriodicFBM(u, v, rep*20, rep*20, 3, seed^0x2501)
	microSpeck := trstsPeriodicNoise(u, v, rep*36, rep*36, seed^0x2502)

	// Color palette anchored to warm architectural Corten orange + matured umber-mahogany.
	warmCorten := trstsLerpRGB(
		trstsRGB{r: 0.72, g: 0.35, b: 0.13},
		st.baseColor,
		0.45,
	)
	brightOchre := trstsRGB{
		r: trstsClamp01(warmCorten.r*1.16 + 0.06),
		g: trstsClamp01(warmCorten.g*1.22 + 0.05),
		b: trstsClamp01(warmCorten.b*0.95 + 0.02),
	}
	matureUmber := trstsRGB{
		r: warmCorten.r * 0.42,
		g: warmCorten.g * 0.38,
		b: warmCorten.b * 0.44,
	}
	violetIron := trstsRGB{r: 0.24, g: 0.16, b: 0.15}
	jointDark := trstsRGB{r: 0.09, g: 0.06, b: 0.05}

	// Maturity shifts more area toward deep umber-mahogany while rain-wash reveals bright orange-ochre streaks.
	matureMask := trstsSmoothstep(0.32-wear*0.18, 0.78-wear*0.12, patinaCloud*0.70+patinaMid*0.30)
	col := trstsLerpRGB(warmCorten, matureUmber, matureMask*0.72)
	col = trstsLerpRGB(col, brightOchre, trstsSmoothstep(0.45, 0.82, washBand)*0.58)
	col = trstsLerpRGB(col, violetIron, trstsSmoothstep(0.68, 0.90, patinaCloud)*(0.22+0.35*wear))

	// Subtle per-panel weathering tone shift and fine velvet grain modulation.
	panelTone := 0.92 + panelHash*0.16
	grainMod := 0.92 + velvetGrain*0.14 + (microSpeck-0.5)*0.06
	col.r *= panelTone * grainMod
	col.g *= panelTone * grainMod
	col.b *= panelTone * grainMod

	// Slight dark drip accumulation along top of each panel joint.
	topStain := (1.0 - trstsSmoothstep(0.0, 0.12, localV)) * (0.20 + 0.45*wear)
	col = trstsLerpRGB(col, matureUmber, topStain*0.50)
	col = trstsLerpRGB(col, jointDark, panelJoint*0.85)

	// Heightfield: flat architectural panels with fine sandy patina relief and crisp recessed shadow-gap joints.
	height := 0.56 +
		(panelHash-0.5)*0.02 +
		panelBevel*0.04 +
		(velvetGrain-0.5)*0.11 +
		(patinaMid-0.5)*0.08 +
		(washBand-0.5)*0.05 +
		(microSpeck-0.5)*0.04 -
		panelJoint*0.34

	// Roughness: uniform matte velvety iron oxide (~0.66..0.84), slightly smoother where rain-washed.
	rough := 0.66 +
		matureMask*0.10 +
		(1.0-velvetGrain)*0.08 +
		wear*0.06 -
		washBand*0.06 +
		panelJoint*0.12

	// AO: crisp darkening in architectural panel shadow gaps + mild patina micro-cavity.
	ao := 1.0 - panelJoint*0.46 - topStain*0.10 - (1.0-velvetGrain)*0.06

	return trstsSample{
		r:         trstsClamp01(col.r),
		g:         trstsClamp01(col.g),
		b:         trstsClamp01(col.b),
		height:    trstsClamp01(height),
		roughness: trstsClamp01(rough),
		ao:        trstsClamp01(ao),
	}
}

// trstsEvalBlistered synthesizes blistered painted industrial steel with sub-surface
// corrosion bubbles, ruptured peeling paint cliffs, exposed pitted red-oxide rust,
// industrial rivets, and rust bleed-through staining over semi-gloss enamel paint.
func trstsEvalBlistered(u, v float64, st *trstsState) trstsSample {
	rep := st.opts.Repeat
	wear := st.opts.Wear
	seed := st.seed

	// Industrial bulkhead plate grid with subtle seams and edge rivets.
	cols := rep
	rows := rep
	uPlate := u * float64(cols)
	vPlate := v * float64(rows)
	colIdx := int(math.Floor(uPlate))
	rowIdx := int(math.Floor(vPlate))
	wCol := ((colIdx % cols) + cols) % cols
	wRow := ((rowIdx % rows) + rows) % rows
	localU := uPlate - float64(colIdx)
	localV := vPlate - float64(rowIdx)

	plateHash := trstsHash2(uint64(wCol), uint64(wRow), seed^0x3101)
	distU := math.Min(localU, 1.0-localU)
	distV := math.Min(localV, 1.0-localV)
	seamDist := math.Min(distU, distV)
	seamGroove := 1.0 - trstsSmoothstep(0.0, 0.016, seamDist)

	// Rivet heads spaced along horizontal plate borders.
	rivetMask := 0.0
	rivetSpacing := 4.0
	rivetU := math.Mod(localU*rivetSpacing, 1.0) - 0.5
	for _, rv := range []float64{0.07, 0.93} {
		dy := (localV - rv) * rivetSpacing
		rDist := math.Hypot(rivetU, dy)
		if rDist < 0.16 {
			dome := math.Sqrt(trstsClamp01(1.0 - (rDist/0.16)*(rDist/0.16)))
			if dome > rivetMask {
				rivetMask = dome
			}
		}
	}

	// Organic domain warp for irregular paint-peel edges.
	warpU := (trstsPeriodicFBM(u, v, rep*3, rep*3, 3, seed^0x3201) - 0.5) * 0.055
	warpV := (trstsPeriodicFBM(u, v, rep*3, rep*3, 3, seed^0x3202) - 0.5) * 0.055
	wu := trstsWrapUnit(u + warpU)
	wv := trstsWrapUnit(v + warpV)

	// Corrosion pressure field: concentrates around seams, rivets, and organic pockets.
	corrMacro := trstsPeriodicFBM(wu, wv, rep*2, rep*2, 4, seed^0x3301)
	corrFine := trstsPeriodicFBM(u, v, rep*8, rep*8, 3, seed^0x3302)
	seamPressure := (1.0 - trstsSmoothstep(0.0, 0.16, seamDist)) * 0.22
	rivetPressure := rivetMask * 0.16
	corrPressure := corrMacro*0.72 + corrFine*0.28 + seamPressure + rivetPressure

	// Sub-surface paint blisters (periodic Worley bubbles).
	blisterCell := trstsPeriodicWorley(wu, wv, rep*6, rep*6, seed^0x3401)
	blisterDome := math.Pow(1.0-trstsSmoothstep(0.0, 0.44, blisterCell.f1), 1.4)
	blisterActive := trstsSmoothstep(0.32, 0.62, corrPressure+(wear-0.5)*0.55)
	blisterHeight := blisterDome * blisterActive * (0.35 + 0.65*blisterCell.hash)

	// Ruptured paint-peel threshold controlled by wear:
	// low wear -> mostly intact painted steel with localized blisters;
	// high wear -> wide ruptured flaking patches exposing deep rust.
	peelThreshold := 0.88 - wear*0.62
	peelDriver := corrPressure + blisterHeight*0.26 + (corrFine-0.5)*0.16
	// Sharp cliff transition between intact paint (paintMask=1) and exposed rust (paintMask=0).
	exposedRust := trstsSmoothstep(peelThreshold-0.035, peelThreshold+0.035, peelDriver)
	paintMask := 1.0 - exposedRust

	// Curled, lifted paint lip right along the rupture boundary.
	peelLip := trstsSmoothstep(peelThreshold-0.085, peelThreshold-0.025, peelDriver) * paintMask

	// Rust bleed-through halo staining intact paint near cracks and weeping downward.
	bleedHalo := trstsSmoothstep(peelThreshold-0.18, peelThreshold-0.01, peelDriver) * paintMask
	bleedStreak := trstsStreakFBM(u, v, rep*12, rep*2, 3, seed^0x3501)
	bleedDrip := trstsSmoothstep(0.48, 0.80, bleedStreak) * paintMask * (0.20 + 0.80*wear) * (0.35 + 0.65*trstsSmoothstep(0.28, 0.68, corrMacro))
	bleedMask := trstsClamp01(bleedHalo*0.72 + bleedDrip*0.62)

	// Exposed rust interior texture: pitted dark oxide + powdery bright rust.
	rustPit := trstsPeriodicWorley(u, v, rep*11, rep*11, seed^0x3601)
	pitDepth := math.Pow(1.0-trstsSmoothstep(0.0, 0.40, rustPit.f1), 1.6) * exposedRust
	rustGrain := trstsPeriodicFBM(u, v, rep*18, rep*18, 3, seed^0x3602)
	paintOrangePeel := trstsPeriodicNoise(u, v, rep*24, rep*24, seed^0x3603)

	// Paint color uses baseColor directly (with subtle per-plate fade and orange-peel modulation).
	paintCol := trstsRGB{
		r: st.baseColor.r * (0.94 + plateHash*0.10 + (paintOrangePeel-0.5)*0.04),
		g: st.baseColor.g * (0.94 + plateHash*0.10 + (paintOrangePeel-0.5)*0.04),
		b: st.baseColor.b * (0.94 + plateHash*0.10 + (paintOrangePeel-0.5)*0.04),
	}
	// Stretched blister crowns fade slightly lighter/chalkier.
	chalkPaint := trstsRGB{
		r: trstsClamp01(paintCol.r*0.86 + 0.14),
		g: trstsClamp01(paintCol.g*0.86 + 0.14),
		b: trstsClamp01(paintCol.b*0.86 + 0.14),
	}
	paintCol = trstsLerpRGB(paintCol, chalkPaint, blisterHeight*0.42+peelLip*0.28)

	// Rust bleed stain & exposed iron-oxide colors.
	bleedStainCol := trstsRGB{r: 0.56, g: 0.25, b: 0.10}
	rustDarkCol := trstsRGB{r: 0.22, g: 0.10, b: 0.06}
	rustMidCol := trstsRGB{r: 0.50, g: 0.19, b: 0.09}
	rustBrightCol := trstsRGB{r: 0.76, g: 0.35, b: 0.12}

	paintedSurface := trstsLerpRGB(paintCol, bleedStainCol, bleedMask*0.64)
	rustSurface := trstsLerpRGB(rustDarkCol, rustMidCol, 0.35+0.65*rustGrain)
	rustSurface = trstsLerpRGB(rustSurface, rustBrightCol, trstsSmoothstep(0.55, 0.86, rustGrain)*0.65)
	rustSurface = trstsLerpRGB(rustSurface, trstsRGB{r: 0.12, g: 0.06, b: 0.04}, pitDepth*0.75)

	col := trstsLerpRGB(rustSurface, paintedSurface, paintMask)
	col = trstsLerpRGB(col, trstsRGB{r: 0.10, g: 0.06, b: 0.05}, seamGroove*0.80)

	// Heightfield: thick intact paint film sits above recessed rust cavity;
	// blisters dome upward, peel lips curl upward, rivets protrude, pits recess deeply.
	paintElevation := 0.62 +
		(paintOrangePeel-0.5)*0.03 +
		blisterHeight*0.22 +
		peelLip*0.10 +
		rivetMask*0.14
	rustElevation := 0.38 +
		(rustGrain-0.5)*0.12 -
		pitDepth*0.24
	height := trstsLerp(rustElevation, paintElevation, paintMask) - seamGroove*0.22

	// Roughness: strong material separation between semi-gloss enamel paint (~0.24..0.36),
	// stained/chalked blister paint (~0.46..0.58), and rough exposed rust (~0.80..0.94).
	paintRough := 0.25 + (1.0-paintOrangePeel)*0.06 + blisterHeight*0.18 + bleedMask*0.24 + peelLip*0.12
	rustRough := 0.80 + (1.0-rustGrain)*0.10 + pitDepth*0.08
	rough := trstsLerp(rustRough, paintRough, paintMask) + seamGroove*0.12

	// AO: crisp undercut occlusion at paint-peel edges, pits, seam grooves, and rivet bases.
	peelUndercut := exposedRust * (1.0 - trstsSmoothstep(peelThreshold, peelThreshold+0.12, peelDriver))
	ao := 1.0 - seamGroove*0.40 - pitDepth*0.36 - peelUndercut*0.34 - (1.0-paintMask)*0.10

	return trstsSample{
		r:         trstsClamp01(col.r),
		g:         trstsClamp01(col.g),
		b:         trstsClamp01(col.b),
		height:    trstsClamp01(height),
		roughness: trstsClamp01(rough),
		ao:        trstsClamp01(ao),
	}
}

// trstsStreakFBM generates periodic vertical rust-runoff streaks with subtle
// periodic horizontal meander so drips never tile-seam.
func trstsStreakFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	meander := (trstsPeriodicNoise(u, v, freqX/2+1, freqY*2+1, seed^0x7711) - 0.5) * (0.35 / float64(freqX+1))
	su := trstsWrapUnit(u + meander)
	return trstsPeriodicFBM(su, v, freqX, freqY, octaves, seed)
}

// trstsPeriodicWorley evaluates seamless toroidal cellular distance (F1, F2, edge=F2-F1, cellHash).
func trstsPeriodicWorley(u, v float64, freqX, freqY int, seed uint64) trstsWorleyHit {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	px := trstsWrapUnit(u) * float64(freqX)
	py := trstsWrapUnit(v) * float64(freqY)
	cx := int(math.Floor(px))
	cy := int(math.Floor(py))

	f1 := math.MaxFloat64
	f2 := math.MaxFloat64
	bestHash := 0.0

	for dy := -1; dy <= 1; dy++ {
		ry := cy + dy
		wy := ((ry % freqY) + freqY) % freqY
		for dx := -1; dx <= 1; dx++ {
			rx := cx + dx
			wx := ((rx % freqX) + freqX) % freqX

			jx := 0.15 + 0.70*trstsHash2(uint64(wx), uint64(wy), seed^0x4101)
			jy := 0.15 + 0.70*trstsHash2(uint64(wx), uint64(wy), seed^0x4102)
			cellHash := trstsHash2(uint64(wx), uint64(wy), seed^0x4103)

			fx := float64(rx) + jx
			fy := float64(ry) + jy
			dist := math.Hypot(px-fx, py-fy)

			if dist < f1 {
				f2 = f1
				f1 = dist
				bestHash = cellHash
			} else if dist < f2 {
				f2 = dist
			}
		}
	}

	return trstsWorleyHit{
		f1:   f1,
		f2:   f2,
		edge: f2 - f1,
		hash: bestHash,
	}
}

func trstsPeriodicRidgedFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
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
		n := trstsPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x517cc1b7)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * ridge * ridge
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

// trstsBuildNormalMap computes a 100% seamless tangent-space normal map from a
// periodic heightfield using a wrapped 3x3 Sobel kernel.
func trstsBuildNormalMap(heights []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Each axis spans one tile, so the slope scales with that axis's side.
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
				R: trstsToByte(nx*0.5 + 0.5),
				G: trstsToByte(ny*0.5 + 0.5),
				B: trstsToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

// trstsBuildAOMap combines per-pixel analytic AO with wrapped neighborhood cavity
// occlusion from the heightfield so pits and crevices darken seamlessly across tile edges.
func trstsBuildAOMap(heights, rawAO []float64, w, h int, dst *image.NRGBA) float64 {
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
			ao := trstsClamp01(rawAO[idx] - cavity)
			sumAO += ao
			b := trstsToByte(ao)
			dst.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return sumAO / float64(w*h)
}

func trstsPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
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
		sum += amp * trstsPeriodicNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b9)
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

func trstsPeriodicNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	px := trstsWrapUnit(u) * float64(freqX)
	py := trstsWrapUnit(v) * float64(freqY)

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

	n00 := trstsHash2(uint64(ix0), uint64(iy0), seed)
	n10 := trstsHash2(uint64(ix1), uint64(iy0), seed)
	n01 := trstsHash2(uint64(ix0), uint64(iy1), seed)
	n11 := trstsHash2(uint64(ix1), uint64(iy1), seed)

	nx0 := trstsLerp(n00, n10, sx)
	nx1 := trstsLerp(n01, n11, sx)
	return trstsLerp(nx0, nx1, sy)
}

func trstsHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func trstsHash2(x, y, seed uint64) float64 {
	return trstsHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func trstsWrapUnit(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func trstsSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += trstsRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += trstsRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func trstsRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func trstsWritePNG(path string, img image.Image) error {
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

func trstsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trstsLerpRGB(a, b trstsRGB, t float64) trstsRGB {
	return trstsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func trstsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trstsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trstsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trstsToByte(v float64) uint8 {
	v = trstsClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func trstsLuminance(r, g, b float64) float64 {
	return 0.2126*r + 0.7152*g + 0.0722*b
}
