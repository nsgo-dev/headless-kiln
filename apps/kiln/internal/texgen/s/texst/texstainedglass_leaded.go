package texst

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
	tmsglDefaultSize   = 512
	tmsglMinSize       = 32
	tmsglMaxSize       = 4096
	tmsglDefaultRepeat = 3
	tmsglMinRepeat     = 1
	tmsglMaxRepeat     = 32
	tmsglDefaultWear   = 0.20
	tmsglMinWear       = 0.0
	tmsglMaxWear       = 1.0
	tmsglDefaultSeed   = int64(1)
)

// The generator kiln gen tex mosaicglass ran before its leaded windows became patterns of gen tex stainedglass and its glass blocks a mode of gen tex glass, where they draw what they drew, with the defaults and ranges it had.
var (
	tmsglLeaded = tmsglVariant("stainedglass", "pattern", "cathedral", "tiffany")
	// GlassBlocks are its glass blocks, for gen tex glass.
	GlassBlocks = tmsglVariant("glass", "mode", "glassblock")
)

// tmsglVariant is styles as kiln gen tex kind has them, values of its flag pick.
func tmsglVariant(kind, pick string, styles ...string) clikit.Variant {
	return clikit.Variant{Values: styles, Command: &clikit.Command{Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		return tmsglDefine(a, fs, kind, pick, styles...)
	}}}
}

type tmsglConfig struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tmsglRGB
	Wear    float64
	WearSet bool
	Seed    int64
}

type tmsglOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tmsglReport struct {
	Out string `json:"out"`
	// Style is Pattern or Mode in the generators that call it so.
	Style            string       `json:"style,omitempty"`
	Pattern          string       `json:"pattern,omitempty"`
	Mode             string       `json:"mode,omitempty"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tmsglOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tmsglResult struct {
	clikit.Result
	tmsglReport
}

type tmsglRGB struct {
	r, g, b float64
}

type tmsglStyleSpec struct {
	name           string
	defaultWear    float64
	normalStrength float64
	aoStrength     float64
}

type tmsglMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	report    tmsglReport
}

type tmsglVoronoiSample struct {
	cellX    int
	cellY    int
	cellHash uint64
	distSite float64
	distEdge float64
	localX   float64
	localY   float64
}

func tmsglDefine(a *clikit.IO, fs *flag.FlagSet, kind, pick string, styles ...string) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&style, pick, styles[0], "glass mosaic `style` ("+strings.Join(styles, ", ")+")")
	size := clikit.SizeVar(fs, tmsglDefaultSize, tmsglMinSize, tmsglMaxSize)
	fs.IntVar(&repeat, "repeat", tmsglDefaultRepeat, fmt.Sprintf("pattern `repeats` across the tile (%d..%d)", tmsglMinRepeat, tmsglMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint applied to the glass palette")
	fs.Float64Var(&wear, "wear", tmsglDefaultWear, fmt.Sprintf("patina, oxidation, dust, and grime `intensity` (%g..%g; uses style default when omitted)", tmsglMinWear, tmsglMaxWear))
	fs.Int64Var(&seed, "seed", tmsglDefaultSeed, "deterministic integer `seed` for pane colors, swirls, and surface wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex %s takes no positional arguments, got %d", kind, len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex %s requires -o <folder or albedo.png>", kind)
		}
		spec, err := tmsglLookupStyle(style)
		if err != nil {
			return clikit.Usagef("-%s must be one of %s, got %q", pick, strings.Join(styles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tmsglCheckIntRange("repeat", repeat, tmsglMinRepeat, tmsglMaxRepeat); err != nil {
			return err
		}
		if err := tmsglCheckFloatRange("wear", wear, tmsglMinWear, tmsglMaxWear); err != nil {
			return err
		}

		var (
			hasTint bool
			tintRGB tmsglRGB
			normHex string
		)
		tintTrim := strings.TrimSpace(tint)
		if tintTrim != "" {
			parsed, hexStr, err := tmsglParseHexColor(tintTrim)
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

		cfg := tmsglConfig{
			Style:   spec.name,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			WearSet: wearSet,
			Seed:    seed,
		}

		report, err := tmsglGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		switch pick {
		case "pattern":
			report.Style, report.Pattern = "", spec.name
		case "mode":
			report.Style, report.Mode = "", spec.name
		}
		doc := tmsglResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "tex" + kind},
			tmsglReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %s=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Out, report.Resolution[0], report.Resolution[1], pick, spec.name, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmsglCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tmsglCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tmsglLookupStyle(name string) (tmsglStyleSpec, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "cathedral":
		return tmsglStyleSpec{
			name:           "cathedral",
			defaultWear:    0.25,
			normalStrength: 3.2,
			aoStrength:     0.78,
		}, nil
	case "tiffany":
		return tmsglStyleSpec{
			name:           "tiffany",
			defaultWear:    0.18,
			normalStrength: 2.8,
			aoStrength:     0.68,
		}, nil
	case "glassblock":
		return tmsglStyleSpec{
			name:           "glassblock",
			defaultWear:    0.12,
			normalStrength: 3.6,
			aoStrength:     0.72,
		}, nil
	default:
		return tmsglStyleSpec{}, fmt.Errorf("unknown style %q", name)
	}
}

func tmsglParseHexColor(s string) (tmsglRGB, string, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(clean) != 6 {
		return tmsglRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	val, err := strconv.ParseUint(clean, 16, 32)
	if err != nil {
		return tmsglRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return tmsglRGB{r: r, g: g, b: b}, "#" + strings.ToLower(clean), nil
}

func tmsglResolveOutputs(out string) tmsglOutputs {
	return tmsglOutputs{
		Albedo:    clikit.MapPath(out, "albedo"),
		Normal:    clikit.MapPath(out, "normal"),
		Roughness: clikit.MapPath(out, "roughness"),
		AO:        clikit.MapPath(out, "ao"),
		Height:    clikit.MapPath(out, "height"),
	}
}

func tmsglGenerateFiles(out string, cfg tmsglConfig) (tmsglReport, error) {
	maps, err := tmsglSynthesize(cfg)
	if err != nil {
		return tmsglReport{}, err
	}
	paths := tmsglResolveOutputs(out)
	if err := tmsglWritePNG(paths.Albedo, maps.albedo); err != nil {
		return tmsglReport{}, err
	}
	if err := tmsglWritePNG(paths.Normal, maps.normal); err != nil {
		return tmsglReport{}, err
	}
	if err := tmsglWritePNG(paths.Roughness, maps.roughness); err != nil {
		return tmsglReport{}, err
	}
	if err := tmsglWritePNG(paths.AO, maps.ao); err != nil {
		return tmsglReport{}, err
	}
	if err := tmsglWritePNG(paths.Height, maps.height); err != nil {
		return tmsglReport{}, err
	}
	maps.report.Out = out
	maps.report.Maps = paths
	return maps.report, nil
}

func tmsglWritePNG(path string, img image.Image) error {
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

func tmsglSynthesize(cfg tmsglConfig) (*tmsglMaps, error) {
	spec, err := tmsglLookupStyle(cfg.Style)
	if err != nil {
		return nil, err
	}
	if cfg.Width < tmsglMinSize || cfg.Width > tmsglMaxSize || cfg.Height < tmsglMinSize || cfg.Height > tmsglMaxSize {
		return nil, fmt.Errorf("size %dx%d out of range [%d..%d]", cfg.Width, cfg.Height, tmsglMinSize, tmsglMaxSize)
	}
	if cfg.Repeat < tmsglMinRepeat || cfg.Repeat > tmsglMaxRepeat {
		return nil, fmt.Errorf("repeat %d out of range [%d..%d]", cfg.Repeat, tmsglMinRepeat, tmsglMaxRepeat)
	}
	wear := spec.defaultWear
	if cfg.WearSet {
		wear = tmsglClamp(cfg.Wear, 0, 1)
	}

	w, h := cfg.Width, cfg.Height
	albedo := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughness := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))
	heightBuf := make([]float64, w*h)
	creviceBuf := make([]float64, w*h)

	seedU := uint64(cfg.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			var (
				col     tmsglRGB
				rough   float64
				hVal    float64
				crevice float64
			)

			switch spec.name {
			case "cathedral":
				col, rough, hVal, crevice = tmsglEvalCathedral(u, v, cfg, wear, seedU)
			case "tiffany":
				col, rough, hVal, crevice = tmsglEvalTiffany(u, v, cfg, wear, seedU)
			case "glassblock":
				col, rough, hVal, crevice = tmsglEvalGlassBlock(u, v, cfg, wear, seedU)
			}

			rough = tmsglClamp(rough, 0.02, 0.99)
			hVal = tmsglClamp(hVal, 0, 1)
			crevice = tmsglClamp(crevice, 0, 1)

			heightBuf[idx] = hVal
			creviceBuf[idx] = crevice

			albedo.SetNRGBA(x, y, tmsglRGBToNRGBA(col))
			roughness.SetGray(x, y, tmsglFloatToGray(rough))
			heightImg.SetGray(x, y, tmsglFloatToGray(hVal))

			luma := 0.2126*tmsglClamp(col.r, 0, 1) + 0.7152*tmsglClamp(col.g, 0, 1) + 0.0722*tmsglClamp(col.b, 0, 1)
			sumLuma += luma
			sumRough += rough
		}
	}

	normal := tmsglBuildNormal(heightBuf, w, h, spec.normalStrength)
	ao, meanAO := tmsglBuildAO(heightBuf, creviceBuf, w, h, spec.aoStrength)
	seamDiff := tmsglEdgeDiff(albedo)

	totalPixels := float64(w * h)
	report := tmsglReport{
		Style:            spec.name,
		Resolution:       [2]int{w, h},
		Repeat:           cfg.Repeat,
		Tint:             cfg.Tint,
		Wear:             wear,
		Seed:             cfg.Seed,
		MeanLuminance:    sumLuma / totalPixels,
		MeanRoughness:    sumRough / totalPixels,
		MeanAO:           meanAO,
		SeamlessEdgeDiff: seamDiff,
	}

	if w == h {
		report.Size = w
	}

	return &tmsglMaps{
		albedo:    albedo,
		normal:    normal,
		roughness: roughness,
		ao:        ao,
		height:    heightImg,
		report:    report,
	}, nil
}

// tmsglEvalCathedral synthesizes Gothic cathedral diamond-and-rosette stained glass
// separated by raised dark-charcoal lead came strips with hand-blown glass waves.
func tmsglEvalCathedral(u, v float64, cfg tmsglConfig, wear float64, seed uint64) (tmsglRGB, float64, float64, float64) {
	rep := cfg.Repeat
	su := u * float64(rep)
	sv := v * float64(rep)

	cx := tmsglModInt(int(math.Floor(su)), rep)
	cy := tmsglModInt(int(math.Floor(sv)), rep)
	lx := su - math.Floor(su)
	ly := sv - math.Floor(sv)

	// Local coordinates centered on the Gothic rosette medallion.
	dx := lx - 0.5
	dy := ly - 0.5
	r := math.Hypot(dx, dy)
	ang := math.Atan2(dy, dx)
	if ang < 0 {
		ang += 2.0 * math.Pi
	}

	const (
		rCenter  = 0.115
		rRosette = 0.305
		petals   = 8
	)

	// Periodic 45-degree diamond quarry lattice outside the medallion.
	p := (su + sv) * 2.0
	q := (su - sv) * 2.0
	ix := int(math.Floor(p))
	iy := int(math.Floor(q))
	fp := p - float64(ix)
	fq := q - float64(iy)
	dDiamond := math.Min(math.Min(fp, 1.0-fp), math.Min(fq, 1.0-fq)) * 0.3535533905932738

	period4R := 4 * rep
	idS := tmsglModInt(ix+iy, period4R)
	idT := tmsglModInt(ix-iy, period4R)

	var (
		distCame float64
		paneHash uint64
		paneKind int // 0 = center boss, 1 = rosette petal, 2 = diamond quarry
		sector   int
	)

	if r < rCenter {
		distCame = rCenter - r
		paneHash = tmsglHash(uint64(cx), uint64(cy), seed^0x101)
		paneKind = 0
	} else if r < rRosette {
		sectorSpan := (2.0 * math.Pi) / float64(petals)
		sector = int(math.Floor(ang/sectorSpan)) % petals
		angInSector := ang - float64(sector)*sectorSpan
		angEdge := math.Min(angInSector, sectorSpan-angInSector)
		dSpoke := r * math.Sin(angEdge)
		distCame = math.Min(math.Min(r-rCenter, rRosette-r), dSpoke)
		paneHash = tmsglHash(uint64(cx*17+sector), uint64(cy*31+sector), seed^0x207)
		paneKind = 1
	} else {
		distCame = math.Min(r-rRosette, dDiamond)
		paneHash = tmsglHash(uint64(idS), uint64(idT), seed^0x30d)
		paneKind = 2
	}

	// Subtle hand-forged organic wobble on lead came edges.
	wobble := (tmsglPeriodicFBM(u, v, rep*6, 3, seed^0x411) - 0.5) * 0.0075
	effDist := distCame + wobble

	// Lead came strip width and rounded ridge profile.
	cameHalfW := 0.026
	bevelW := 0.020
	glassMask := tmsglSmoothstep(cameHalfW*0.78, cameHalfW*1.25, effDist)
	edgeBevel := tmsglSmoothstep(cameHalfW, cameHalfW+bevelW, effDist)

	// Jewel-toned cathedral stained glass palette: ruby, sapphire, emerald, amber, amethyst.
	jewels := [5]tmsglRGB{
		{0.72, 0.08, 0.13}, // deep ruby crimson
		{0.09, 0.24, 0.68}, // cobalt sapphire
		{0.08, 0.48, 0.27}, // cathedral emerald
		{0.84, 0.56, 0.10}, // warm honey amber
		{0.44, 0.14, 0.54}, // royal amethyst
	}

	var baseCol tmsglRGB
	switch paneKind {
	case 0:
		// Central boss glows warm amber-gold.
		baseCol = tmsglRGB{0.90, 0.65, 0.16}
	case 1:
		// Alternating ruby / sapphire / emerald / amber petals.
		petalIdx := (sector + int(tmsglHash(uint64(cx), uint64(cy), seed)%4)) % 4
		baseCol = jewels[petalIdx]
	default:
		// Diamond quarry panes cycle richly across the jewel palette.
		idx := int(paneHash % uint64(len(jewels)))
		baseCol = jewels[idx]
	}

	if cfg.HasTint {
		baseCol = tmsglApplyTint(baseCol, cfg.TintRGB, 0.62)
	}

	// Per-pane tonal shift and hand-blown crown-glass concentric / wavy thickness.
	toneShift := 0.84 + 0.30*tmsglHashFloat(paneHash, 1)
	waveFreq := rep * 4
	wave1 := tmsglPeriodicFBM(u, v, waveFreq, 3, seed^0x517)
	wave2 := tmsglPeriodicFBM(u+0.31, v+0.19, waveFreq*2, 2, seed^0x523)
	// Crown-glass subtle ripple waves for realistic hand-blown normals.
	panePhase := tmsglHashFloat(paneHash, 2) * 2.0 * math.Pi
	blownRipple := 0.5 + 0.5*math.Sin((su*2.0+sv*1.0)*2.0*math.Pi+wave1*4.2+panePhase)
	glassThickness := 0.62*wave1 + 0.24*blownRipple + 0.14*wave2

	// Subtle dark patina & solder shadow along pane edges; luminous jewel core.
	coreGlow := 0.78 + 0.34*edgeBevel + 0.16*(glassThickness-0.5)
	glassCol := tmsglRGBScale(baseCol, toneShift*coreGlow)

	// Occasional tiny seed-bubble highlights in antique glass.
	bubbleN := tmsglPeriodicNoise(u, v, rep*16, seed^0x535)
	bubbleSpark := tmsglSmoothstep(0.91, 0.99, bubbleN)
	glassCol = tmsglRGBLerp(glassCol, tmsglRGB{0.96, 0.95, 0.92}, bubbleSpark*0.22)

	// Dust and grime accumulation near lead cames controlled by -wear.
	dustNoise := tmsglPeriodicFBM(u, v, rep*4, 3, seed^0x547)
	edgeDust := tmsglClamp(wear*(0.72*(1.0-edgeBevel)+0.32*tmsglSmoothstep(0.45, 0.85, dustNoise)), 0, 1)
	dustCol := tmsglRGB{0.24, 0.22, 0.19}
	glassCol = tmsglRGBLerp(glassCol, dustCol, edgeDust*0.52)

	// Raised dark-charcoal lead came strips with oxidized pewter highlights.
	leadNoise := tmsglPeriodicFBM(u, v, rep*10, 3, seed^0x559)
	cameCrown := 1.0 - tmsglClamp(effDist/(cameHalfW*1.15), 0, 1)
	leadBase := tmsglRGB{0.10, 0.105, 0.115}
	leadOxide := tmsglRGB{0.23, 0.235, 0.24}
	leadCol := tmsglRGBLerp(leadBase, leadOxide, 0.22*cameCrown+wear*0.42*leadNoise)

	col := tmsglRGBLerp(leadCol, glassCol, glassMask)

	// Stark PBR roughness contrast: glossy hand-blown glass vs matte oxidized lead came.
	glassRough := 0.06 + 0.05*(1.0-glassThickness) + edgeDust*0.28 + bubbleSpark*0.04
	leadRough := 0.66 + 0.16*leadNoise + wear*0.10
	rough := tmsglLerp(leadRough, glassRough, glassMask)

	// Height: raised rounded lead cames (~0.78..0.92) above undulating wavy glass (~0.32..0.52).
	leadH := 0.76 + 0.16*math.Sqrt(tmsglClamp(cameCrown, 0, 1)) + (leadNoise-0.5)*0.03
	glassH := 0.34 + 0.12*blownRipple + 0.08*(wave1-0.5) + 0.04*edgeBevel - bubbleSpark*0.02
	hVal := tmsglLerp(leadH, glassH, glassMask)

	// Strong crevice darkening right where glass tucks under the raised lead came flange.
	junctionBand := glassMask * (1.0 - edgeBevel)
	crevice := junctionBand*0.92 + (1.0-glassMask)*0.12 + edgeDust*0.18

	return col, rough, hVal, crevice
}

// tmsglEvalTiffany synthesizes Art-Nouveau Voronoi opalescent glass mosaic with
// warm amber, turquoise, rose, and cream streaky glass and fine copper-foil solder veins.
func tmsglEvalTiffany(u, v float64, cfg tmsglConfig, wear float64, seed uint64) (tmsglRGB, float64, float64, float64) {
	grid := cfg.Repeat * 2
	if grid < 3 {
		grid = 3
	}

	// Smooth periodic domain warp for curved Art-Nouveau organic glass contours.
	warpAmp := 0.055 / float64(grid)
	wu := u + (tmsglPeriodicFBM(u, v, grid, 3, seed^0x601)-0.5)*2.0*warpAmp
	wv := v + (tmsglPeriodicFBM(u+0.37, v+0.61, grid, 3, seed^0x613)-0.5)*2.0*warpAmp

	cell := tmsglSamplePeriodicVoronoi(wu, wv, grid, seed^0x629)

	// Fine copper-foil solder vein with slight organic width variation and pixel-footprint AA.
	veinW := 0.048
	bevelW := 0.055
	veinJitter := (tmsglPeriodicFBM(u, v, grid*4, 2, seed^0x63b) - 0.5) * 0.010
	effEdge := cell.distEdge + veinJitter
	aa := 0.0
	// The anti-aliasing footprint widens an isotropic edge distance, so it follows the shorter side.
	if side := min(cfg.Width, cfg.Height); side > 0 {
		aa = 0.45 * float64(grid) / float64(side)
	}

	glassMask := tmsglSmoothstep(veinW*0.72-aa, veinW*1.28+aa, effEdge)
	bevel := tmsglSmoothstep(veinW, veinW+bevelW+aa, effEdge)

	// Art-Nouveau Tiffany opalescent glass palette: warm amber, turquoise, rose, cream, sage.
	palette := [5]tmsglRGB{
		{0.88, 0.62, 0.22}, // warm honey amber
		{0.20, 0.66, 0.64}, // Venetian turquoise
		{0.82, 0.42, 0.48}, // Art-Nouveau rose
		{0.93, 0.88, 0.74}, // opalescent cream
		{0.46, 0.68, 0.44}, // soft jade leaf
	}
	baseCol := palette[int(cell.cellHash%uint64(len(palette)))]
	creamCol := tmsglRGB{0.95, 0.91, 0.80}

	if cfg.HasTint {
		baseCol = tmsglApplyTint(baseCol, cfg.TintRGB, 0.58)
		creamCol = tmsglApplyTint(creamCol, cfg.TintRGB, 0.25)
	}

	// Streaky swirled opalescent glass color variation aligned to per-shard flow angle.
	angle := tmsglHashFloat(cell.cellHash, 1) * math.Pi
	ca := math.Cos(angle)
	sa := math.Sin(angle)
	rx := cell.localX*ca - cell.localY*sa
	ry := cell.localX*sa + cell.localY*ca

	swirlWarp := tmsglPeriodicFBM(u, v, grid*2, 3, seed^0x64f)
	streakFreq := 1.8 + tmsglHashFloat(cell.cellHash, 2)*1.6
	streakPhase := tmsglHashFloat(cell.cellHash, 3) * 2.0 * math.Pi
	streakWave := 0.5 + 0.5*math.Sin((rx*streakFreq+swirlWarp*2.2+math.Sin(ry*2.5)*0.35)*math.Pi+streakPhase)
	streakSharp := math.Pow(streakWave, 1.25)

	// Subtle iridescent mother-of-pearl hue shift across each opalescent shard.
	iridNoise := tmsglPeriodicFBM(u+0.19, v+0.43, grid*3, 3, seed^0x661)
	iridCol := tmsglRGB{
		r: 0.72 + 0.24*math.Sin(iridNoise*6.28318+0.0),
		g: 0.74 + 0.22*math.Sin(iridNoise*6.28318+2.1),
		b: 0.76 + 0.22*math.Sin(iridNoise*6.28318+4.2),
	}

	tone := 0.88 + 0.22*tmsglHashFloat(cell.cellHash, 4)
	glassCol := tmsglRGBScale(baseCol, tone)
	glassCol = tmsglRGBLerp(glassCol, creamCol, streakSharp*0.42)
	glassCol = tmsglRGBLerp(glassCol, iridCol, 0.14*tmsglSmoothstep(0.35, 0.80, iridNoise))

	// Slight translucent depth darkening near solder edges.
	glassCol = tmsglRGBScale(glassCol, 0.85+0.18*bevel)

	// Surface patina / dust near veins controlled by -wear.
	patinaNoise := tmsglPeriodicFBM(u, v, grid*3, 3, seed^0x673)
	patinaMask := tmsglClamp(wear*(0.65*(1.0-bevel)+0.35*tmsglSmoothstep(0.45, 0.85, patinaNoise)), 0, 1)
	glassCol = tmsglRGBLerp(glassCol, tmsglRGB{0.34, 0.30, 0.25}, patinaMask*0.36)

	// Fine copper-foil solder veins: aged dark bronze/copper with optional verdigris wear.
	veinCrown := 1.0 - tmsglClamp(effEdge/(veinW*1.15), 0, 1)
	solderDark := tmsglRGB{0.19, 0.13, 0.09}
	solderCopper := tmsglRGB{0.44, 0.27, 0.16}
	verdigris := tmsglRGB{0.26, 0.42, 0.36}
	solderCol := tmsglRGBLerp(solderDark, solderCopper, 0.38*veinCrown+0.20*patinaNoise)
	solderCol = tmsglRGBLerp(solderCol, verdigris, wear*0.38*tmsglSmoothstep(0.55, 0.90, patinaNoise))

	col := tmsglRGBLerp(solderCol, glassCol, glassMask)

	// Glossy opalescent glass vs satin-matte aged copper-foil solder.
	glassRough := 0.08 + 0.06*(1.0-streakSharp) + 0.04*iridNoise + patinaMask*0.24
	solderRough := 0.46 + 0.16*patinaNoise + wear*0.14
	rough := tmsglLerp(solderRough, glassRough, glassMask)

	// Height: fine raised solder beads (~0.76..0.90) above gently swirled opalescent glass (~0.40..0.58).
	solderH := 0.74 + 0.16*math.Sqrt(tmsglClamp(veinCrown, 0, 1))
	glassH := 0.40 + 0.09*bevel + 0.07*streakWave + 0.04*(swirlWarp-0.5)
	hVal := tmsglLerp(solderH, glassH, glassMask)

	crevice := glassMask*(1.0-bevel)*0.85 + patinaMask*0.15

	return col, rough, hVal, crevice
}

// tmsglEvalGlassBlock synthesizes modern architectural square hollow glass blocks
// with pillowed wavy-ribbed frosted centers, smooth glossy rims, and recessed matte white mortar joints.
func tmsglEvalGlassBlock(u, v float64, cfg tmsglConfig, wear float64, seed uint64) (tmsglRGB, float64, float64, float64) {
	rep := cfg.Repeat
	su := u * float64(rep)
	sv := v * float64(rep)

	bx := tmsglModInt(int(math.Floor(su)), rep)
	by := tmsglModInt(int(math.Floor(sv)), rep)
	lx := su - math.Floor(su)
	ly := sv - math.Floor(sv)

	blockHash := tmsglHash(uint64(bx), uint64(by), seed^0x701)

	// Rounded-square SDF from block center for realistic molded glass-block edges.
	ax := math.Abs(lx - 0.5)
	ay := math.Abs(ly - 0.5)
	const (
		halfBlock   = 0.445 // mortar joint occupies remaining 0.055 per side (0.11 total)
		cornerRad   = 0.055
		rimWidth    = 0.095
		innerHalf   = halfBlock - rimWidth
		innerCorner = 0.045
	)

	blockSDF := tmsglRoundedBoxSDF(ax, ay, halfBlock, cornerRad)
	innerSDF := tmsglRoundedBoxSDF(ax, ay, innerHalf, innerCorner)

	// Masks: blockMask = 1 on glass, 0 on mortar; centerMask = 1 on frosted pillowed center.
	blockMask := 1.0 - tmsglSmoothstep(-0.012, 0.012, blockSDF)
	rimBevel := 1.0 - tmsglSmoothstep(-0.045, 0.005, blockSDF)
	centerMask := 1.0 - tmsglSmoothstep(-0.025, 0.025, innerSDF)

	// Pillowed convex dome inside the frosted center.
	nx := tmsglClamp((lx-0.5)/innerHalf, -1, 1)
	ny := tmsglClamp((ly-0.5)/innerHalf, -1, 1)
	pillow := math.Cos(nx*math.Pi*0.5) * math.Cos(ny*math.Pi*0.5)
	pillow = math.Pow(tmsglClamp(pillow, 0, 1), 0.65)

	// Wavy-ribbed architectural glass pattern inside the center (classic wave block).
	phase := tmsglHashFloat(blockHash, 1) * 2.0 * math.Pi
	waveWarp := math.Sin(ny*math.Pi*1.5+phase) * 0.45
	ribWave := 0.5 + 0.5*math.Sin((nx*4.5+waveWarp)*math.Pi)
	crossWave := 0.5 + 0.5*math.Sin((ny*3.5+math.Sin(nx*math.Pi)*0.35)*math.Pi+phase*0.5)
	wavyRibs := 0.68*ribWave + 0.32*crossWave

	// Frosted micro-texture and subtle soda-lime glass tint.
	frostGrain := tmsglPeriodicFBM(u, v, rep*14, 3, seed^0x719)
	blockTone := 0.96 + 0.07*tmsglHashFloat(blockHash, 2)

	// Smooth glossy soda-lime glass rim (slightly deeper sea-green internal edge refraction).
	rimCol := tmsglRGB{0.73, 0.85, 0.84}
	// Bright frosted translucent architectural glass center with subtle rib shading.
	centerCol := tmsglRGB{0.83, 0.91, 0.90}
	if cfg.HasTint {
		rimCol = tmsglApplyTint(rimCol, cfg.TintRGB, 0.55)
		centerCol = tmsglApplyTint(centerCol, cfg.TintRGB, 0.45)
	}

	// Internal hollow-wall refraction band right where the rim meets the frosted center.
	rimWallBand := math.Exp(-math.Pow(innerSDF/0.032, 2.0))
	rimCol = tmsglRGBScale(rimCol, (0.88+0.14*rimBevel-0.14*rimWallBand)*blockTone)
	centerCol = tmsglRGBScale(centerCol, (0.90+0.10*pillow+0.06*(wavyRibs-0.5))*blockTone)
	glassCol := tmsglRGBLerp(rimCol, centerCol, centerMask)

	// Recessed matte white architectural mortar joints with fine cement grain.
	mortarGrain := tmsglPeriodicFBM(u, v, rep*12, 4, seed^0x72b)
	mortarGrime := tmsglPeriodicFBM(u, v, rep*3, 3, seed^0x73f)
	mortarCol := tmsglRGB{0.86, 0.87, 0.85}
	mortarCol = tmsglRGBScale(mortarCol, 0.90+0.14*mortarGrain-wear*0.22*mortarGrime)

	// Light grime / water-spot wear on glass edges.
	glassWear := tmsglClamp(wear*(0.55*(1.0-rimBevel)+0.35*tmsglSmoothstep(0.50, 0.88, mortarGrime)), 0, 1)
	glassCol = tmsglRGBLerp(glassCol, tmsglRGB{0.66, 0.69, 0.67}, glassWear*0.35)

	col := tmsglRGBLerp(mortarCol, glassCol, blockMask)

	// Roughness: smooth glossy rim (~0.06..0.11), frosted wavy center (~0.26..0.38), matte white mortar (~0.85..0.95).
	rimRough := 0.06 + 0.04*(1.0-rimBevel) + glassWear*0.18
	centerRough := 0.27 + 0.10*frostGrain + 0.04*(1.0-wavyRibs) + glassWear*0.12
	glassRough := tmsglLerp(rimRough, centerRough, centerMask)
	mortarRough := 0.84 + 0.09*mortarGrain + wear*0.05
	rough := tmsglLerp(mortarRough, glassRough, blockMask)

	// Height: recessed mortar (~0.14..0.22), raised glossy rim (~0.72..0.78), pillowed wavy-ribbed center (~0.66..0.94).
	mortarH := 0.16 + 0.05*mortarGrain
	rimH := 0.64 + 0.14*rimBevel - 0.05*rimWallBand
	centerH := 0.66 + 0.16*pillow + 0.13*wavyRibs + (frostGrain-0.5)*0.02
	glassH := tmsglLerp(rimH, centerH, centerMask)
	hVal := tmsglLerp(mortarH, glassH, blockMask)

	// Crevice occlusion in recessed mortar joints and inner rim lip.
	crevice := (1.0-blockMask)*0.88 + blockMask*(1.0-rimBevel)*0.40 + rimWallBand*0.18

	return col, rough, hVal, crevice
}

func tmsglRoundedBoxSDF(ax, ay, halfExtent, radius float64) float64 {
	qx := ax - (halfExtent - radius)
	qy := ay - (halfExtent - radius)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - radius
}

// tmsglSamplePeriodicVoronoi evaluates a strictly periodic 2D Voronoi diagram
// on [0, 1) x [0, 1) with G x G cells, returning exact perpendicular distance
// to the nearest cell bisector so solder veins have uniform width.
func tmsglSamplePeriodicVoronoi(u, v float64, grid int, seed uint64) tmsglVoronoiSample {
	px := u * float64(grid)
	py := v * float64(grid)
	gx := int(math.Floor(px))
	gy := int(math.Floor(py))

	var (
		bestDist2 = math.MaxFloat64
		bestSX    float64
		bestSY    float64
		bestCX    int
		bestCY    int
		bestHash  uint64
	)

	type siteInfo struct {
		sx, sy float64
		cx, cy int
		h      uint64
	}
	var sites [9]siteInfo
	siteIdx := 0

	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			nx := gx + ox
			ny := gy + oy
			wx := tmsglModInt(nx, grid)
			wy := tmsglModInt(ny, grid)
			h := tmsglHash(uint64(wx), uint64(wy), seed)
			jx := 0.14 + 0.72*tmsglHashFloat(h, 1)
			jy := 0.14 + 0.72*tmsglHashFloat(h, 2)
			sx := float64(nx) + jx
			sy := float64(ny) + jy

			sites[siteIdx] = siteInfo{sx: sx, sy: sy, cx: wx, cy: wy, h: h}
			siteIdx++

			dx := sx - px
			dy := sy - py
			d2 := dx*dx + dy*dy
			if d2 < bestDist2 {
				bestDist2 = d2
				bestSX = sx
				bestSY = sy
				bestCX = wx
				bestCY = wy
				bestHash = h
			}
		}
	}

	minEdge := math.MaxFloat64
	for i := 0; i < 9; i++ {
		s := sites[i]
		if s.sx == bestSX && s.sy == bestSY {
			continue
		}
		vx := s.sx - bestSX
		vy := s.sy - bestSY
		vLen := math.Hypot(vx, vy)
		if vLen < 1e-9 {
			continue
		}
		mx := 0.5 * (bestSX + s.sx)
		my := 0.5 * (bestSY + s.sy)
		// Perpendicular distance from point (px, py) to bisector between best and s.
		dEdge := ((mx-px)*vx + (my-py)*vy) / vLen
		if dEdge < minEdge {
			minEdge = dEdge
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}

	return tmsglVoronoiSample{
		cellX:    bestCX,
		cellY:    bestCY,
		cellHash: bestHash,
		distSite: math.Sqrt(bestDist2),
		distEdge: minEdge,
		localX:   px - bestSX,
		localY:   py - bestSY,
	}
}

func tmsglBuildNormal(height []float64, w, h int, strength float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := tmsglModInt(x, w)
		wy := tmsglModInt(y, h)
		return height[wy*w+wx]
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := strength * (float64(w) / 256.0)
	scaleY := strength * (float64(h) / 256.0)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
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

			nx := -dx * scaleX
			ny := -dy * scaleY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			out.SetNRGBA(x, y, color.NRGBA{
				R: tmsglFloatToByte(0.5 + 0.5*nx),
				G: tmsglFloatToByte(0.5 + 0.5*ny),
				B: tmsglFloatToByte(0.5 + 0.5*nz),
				A: 255,
			})
		}
	}
	return out
}

func tmsglBuildAO(height, crevice []float64, w, h int, strength float64) (*image.Gray, float64) {
	out := image.NewGray(image.Rect(0, 0, w, h))
	radii := []int{1, 2, 4}
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := height[idx]
			occ := 0.0
			for _, r := range radii {
				localHigher := 0.0
				for _, off := range offsets {
					wx := tmsglModInt(x+off[0]*r, w)
					wy := tmsglModInt(y+off[1]*r, h)
					dh := height[wy*w+wx] - h0
					if dh > 0 {
						localHigher += dh
					}
				}
				occ += localHigher / float64(len(offsets))
			}
			occ /= float64(len(radii))
			aoVal := 1.0 - strength*(occ*2.4+crevice[idx]*0.55)
			aoVal = tmsglClamp(aoVal, 0.15, 1.0)
			out.SetGray(x, y, tmsglFloatToGray(aoVal))
			sumAO += aoVal
		}
	}
	return out, sumAO / float64(w*h)
}

func tmsglEdgeDiff(img *image.NRGBA) float64 {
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

func tmsglPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	amp := 0.5
	norm := 0.0
	total := 0.0
	period := basePeriod
	for o := 0; o < octaves; o++ {
		total += amp * tmsglPeriodicNoise(u, v, period, seed+uint64(o)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func tmsglPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	px := u * float64(period)
	py := v * float64(period)
	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	fx := px - float64(x0)
	fy := py - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tmsglModInt(x0, period)
	iy0 := tmsglModInt(y0, period)
	ix1 := tmsglModInt(x0+1, period)
	iy1 := tmsglModInt(y0+1, period)

	v00 := tmsglHashFloat(tmsglHash(uint64(ix0), uint64(iy0), seed), 0)
	v10 := tmsglHashFloat(tmsglHash(uint64(ix1), uint64(iy0), seed), 0)
	v01 := tmsglHashFloat(tmsglHash(uint64(ix0), uint64(iy1), seed), 0)
	v11 := tmsglHashFloat(tmsglHash(uint64(ix1), uint64(iy1), seed), 0)

	nx0 := tmsglLerp(v00, v10, sx)
	nx1 := tmsglLerp(v01, v11, sx)
	return tmsglLerp(nx0, nx1, sy)
}

func tmsglHash(a, b, c uint64) uint64 {
	h := a*0x9e3779b97f4a7c15 ^ b*0xbf58476d1ce4e5b9 ^ c*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tmsglHashFloat(h, salt uint64) float64 {
	x := tmsglHash(h, salt, 0x517cc1b727220a95)
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func tmsglModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tmsglClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tmsglLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmsglSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tmsglClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tmsglRGBLerp(a, b tmsglRGB, t float64) tmsglRGB {
	return tmsglRGB{
		r: tmsglLerp(a.r, b.r, t),
		g: tmsglLerp(a.g, b.g, t),
		b: tmsglLerp(a.b, b.b, t),
	}
}

func tmsglRGBScale(c tmsglRGB, s float64) tmsglRGB {
	return tmsglRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tmsglApplyTint(base, tint tmsglRGB, strength float64) tmsglRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 0.04 {
		scale = tmsglClamp(baseLuma/tintLuma, 0.55, 1.45)
	}
	target := tmsglRGB{
		r: tmsglClamp(tint.r*scale, 0, 1),
		g: tmsglClamp(tint.g*scale, 0, 1),
		b: tmsglClamp(tint.b*scale, 0, 1),
	}
	return tmsglRGBLerp(base, target, strength)
}

func tmsglFloatToByte(v float64) uint8 {
	return uint8(math.Round(tmsglClamp(v, 0, 1) * 255.0))
}

func tmsglFloatToGray(v float64) color.Gray {
	return color.Gray{Y: tmsglFloatToByte(v)}
}

func tmsglRGBToNRGBA(c tmsglRGB) color.NRGBA {
	return color.NRGBA{
		R: tmsglFloatToByte(c.r),
		G: tmsglFloatToByte(c.g),
		B: tmsglFloatToByte(c.b),
		A: 255,
	}
}
