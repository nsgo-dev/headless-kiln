package texh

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
	thrrgDefaultStyle  = "parquet"
	thrrgDefaultSize   = 512
	thrrgMinSize       = 32
	thrrgMaxSize       = 4096
	thrrgDefaultRepeat = 4
	thrrgMinRepeat     = 1
	thrrgMaxRepeat     = 32
	thrrgDefaultWear   = 0.25
	thrrgMinWear       = 0.0
	thrrgMaxWear       = 1.0
	thrrgDefaultSeed   = int64(1)
)

var thrrgStyleNames = []string{
	"parquet",
	"brick",
	"tile",
	"tweed",
}

var TexherringboneCommand = &clikit.Command{
	Name:    "texherringbone",
	Summary: "Synthesize seamless procedural herringbone parquet, paving brick, red-clay, charcoal and terracotta brick pavers, glazed ceramic tile, and tweed fabric PBR texture sets",
	Define:  thrrgDefine,
	Out:     clikit.OutMaps,
}

type thrrgConfig struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB thrrgRGB
	Wear    float64
	WearSet bool
	Seed    int64
}

type thrrgOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type thrrgReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             thrrgOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

// thrrgVariants are the generators merged into gen tex herringbone.
var thrrgVariants = []clikit.Variant{tbrkhVariant, ttwdwHerringbone}

type thrrgResult struct {
	clikit.Result
	thrrgReport
}

type thrrgRGB struct {
	r, g, b float64
}

type thrrgStyleSpec struct {
	name           string
	aspect         int
	defaultWear    float64
	normalStrength float64
	aoStrength     float64
}

type thrrgCell struct {
	orient     int     // 0 (+45 deg) or 1 (-45 deg)
	along      float64 // 0..1 along brick/plank length
	across     float64 // 0..1 across brick/plank width
	distLong   float64 // distance to nearest short end in width units
	distShort  float64 // distance to nearest long side in width units
	edgeDist   float64 // min(distLong, distShort)
	idS        int     // canonical periodic brick coordinate S
	idT        int     // canonical periodic brick coordinate T
	brickHash  uint64  // deterministic per-brick hash
	brickTone  float64 // 0..1 per-brick tonal variation
	brickShift float64 // -1..1 per-brick hue/height shift
}

type thrrgMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	report    thrrgReport
}

func thrrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", thrrgDefaultStyle, "herringbone material `style` ("+strings.Join(thrrgStyleNames, ", ")+"; kiln gen tex parquet has more patterned wood floors)")
	size := clikit.SizeVar(fs, thrrgDefaultSize, thrrgMinSize, thrrgMaxSize)
	fs.IntVar(&repeat, "repeat", thrrgDefaultRepeat, fmt.Sprintf("herringbone pattern `repeats` across the tile (%d..%d)", thrrgMinRepeat, thrrgMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint applied to the base material palette")
	fs.Float64Var(&wear, "wear", thrrgDefaultWear, fmt.Sprintf("surface wear, grime, chipping, or abrasion `intensity` (%g..%g; uses style default when omitted)", thrrgMinWear, thrrgMaxWear))
	fs.Int64Var(&seed, "seed", thrrgDefaultSeed, "deterministic integer `seed` for per-piece variation and surface wear")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	runVariant := clikit.TakeVariants(a, fs, "style", thrrgVariants...)

	return func(args []string) error {
		if ran, err := runVariant(args); ran {
			return err
		}
		if len(args) != 0 {
			return clikit.Usagef("gen tex herringbone takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex herringbone requires -o <folder or albedo.png>")
		}
		spec, err := thrrgLookupStyle(style)
		if err != nil {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(clikit.VariantValues(thrrgStyleNames, thrrgVariants...), ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := thrrgCheckIntRange("repeat", repeat, thrrgMinRepeat, thrrgMaxRepeat); err != nil {
			return err
		}
		if err := thrrgCheckFloatRange("wear", wear, thrrgMinWear, thrrgMaxWear); err != nil {
			return err
		}

		var (
			hasTint bool
			tintRGB thrrgRGB
			normHex string
		)
		tintTrim := strings.TrimSpace(tint)
		if tintTrim != "" {
			parsed, hexStr, err := thrrgParseHexColor(tintTrim)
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

		cfg := thrrgConfig{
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

		report, err := thrrgGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := thrrgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texherringbone"},
			thrrgReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Out, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thrrgCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func thrrgCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func thrrgLookupStyle(name string) (thrrgStyleSpec, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "parquet":
		return thrrgStyleSpec{
			name:           "parquet",
			aspect:         4,
			defaultWear:    0.20,
			normalStrength: 2.6,
			aoStrength:     0.65,
		}, nil
	case "brick":
		return thrrgStyleSpec{
			name:           "brick",
			aspect:         2,
			defaultWear:    0.35,
			normalStrength: 4.2,
			aoStrength:     0.85,
		}, nil
	case "tile":
		return thrrgStyleSpec{
			name:           "tile",
			aspect:         3,
			defaultWear:    0.10,
			normalStrength: 3.0,
			aoStrength:     0.60,
		}, nil
	case "tweed":
		return thrrgStyleSpec{
			name:           "tweed",
			aspect:         4,
			defaultWear:    0.15,
			normalStrength: 2.2,
			aoStrength:     0.55,
		}, nil
	default:
		return thrrgStyleSpec{}, fmt.Errorf("unknown style %q (valid: %s)", name, strings.Join(thrrgStyleNames, ", "))
	}
}

func thrrgParseHexColor(s string) (thrrgRGB, string, error) {
	clean := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(clean) != 6 {
		return thrrgRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	val, err := strconv.ParseUint(clean, 16, 32)
	if err != nil {
		return thrrgRGB{}, "", fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	r := float64((val>>16)&0xFF) / 255.0
	g := float64((val>>8)&0xFF) / 255.0
	b := float64(val&0xFF) / 255.0
	return thrrgRGB{r: r, g: g, b: b}, "#" + strings.ToLower(clean), nil
}

func thrrgResolveOutputs(out string) thrrgOutputs {
	return thrrgOutputs{
		Albedo:    clikit.MapPath(out, "albedo"),
		Normal:    clikit.MapPath(out, "normal"),
		Roughness: clikit.MapPath(out, "roughness"),
		AO:        clikit.MapPath(out, "ao"),
		Height:    clikit.MapPath(out, "height"),
	}
}

func thrrgGenerateFiles(out string, cfg thrrgConfig) (thrrgReport, error) {
	maps, err := thrrgSynthesize(cfg)
	if err != nil {
		return thrrgReport{}, err
	}
	paths := thrrgResolveOutputs(out)
	if err := thrrgWritePNG(paths.Albedo, maps.albedo); err != nil {
		return thrrgReport{}, err
	}
	if err := thrrgWritePNG(paths.Normal, maps.normal); err != nil {
		return thrrgReport{}, err
	}
	if err := thrrgWritePNG(paths.Roughness, maps.roughness); err != nil {
		return thrrgReport{}, err
	}
	if err := thrrgWritePNG(paths.AO, maps.ao); err != nil {
		return thrrgReport{}, err
	}
	if err := thrrgWritePNG(paths.Height, maps.height); err != nil {
		return thrrgReport{}, err
	}
	maps.report.Out = out
	maps.report.Maps = paths
	return maps.report, nil
}

func thrrgWritePNG(path string, img image.Image) error {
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

func thrrgSynthesize(cfg thrrgConfig) (*thrrgMaps, error) {
	spec, err := thrrgLookupStyle(cfg.Style)
	if err != nil {
		return nil, err
	}
	if cfg.Width < thrrgMinSize || cfg.Width > thrrgMaxSize || cfg.Height < thrrgMinSize || cfg.Height > thrrgMaxSize {
		return nil, fmt.Errorf("size %dx%d out of range [%d..%d]", cfg.Width, cfg.Height, thrrgMinSize, thrrgMaxSize)
	}
	if cfg.Repeat < thrrgMinRepeat || cfg.Repeat > thrrgMaxRepeat {
		return nil, fmt.Errorf("repeat %d out of range [%d..%d]", cfg.Repeat, thrrgMinRepeat, thrrgMaxRepeat)
	}
	wear := spec.defaultWear
	if cfg.WearSet {
		wear = thrrgClamp(cfg.Wear, 0, 1)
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
				col     thrrgRGB
				rough   float64
				hVal    float64
				crevice float64
			)

			switch spec.name {
			case "parquet":
				cell := thrrgSampleHerringbone(u, v, cfg.Repeat, spec.aspect, seedU)
				col, rough, hVal, crevice = thrrgEvalParquet(u, v, cell, cfg, wear, seedU)
			case "brick":
				cell := thrrgSampleHerringbone(u, v, cfg.Repeat, spec.aspect, seedU)
				col, rough, hVal, crevice = thrrgEvalBrick(u, v, cell, cfg, wear, seedU)
			case "tile":
				cell := thrrgSampleHerringbone(u, v, cfg.Repeat, spec.aspect, seedU)
				col, rough, hVal, crevice = thrrgEvalTile(u, v, cell, cfg, wear, seedU)
			case "tweed":
				col, rough, hVal, crevice = thrrgEvalTweed(u, v, cfg, wear, seedU)
			}

			rough = thrrgClamp(rough, 0.02, 0.99)
			hVal = thrrgClamp(hVal, 0, 1)
			crevice = thrrgClamp(crevice, 0, 1)

			heightBuf[idx] = hVal
			creviceBuf[idx] = crevice

			px := thrrgRGBToNRGBA(col)
			albedo.SetNRGBA(x, y, px)
			roughness.SetGray(x, y, thrrgFloatToGray(rough))
			heightImg.SetGray(x, y, thrrgFloatToGray(hVal))

			luma := 0.2126*thrrgClamp(col.r, 0, 1) + 0.7152*thrrgClamp(col.g, 0, 1) + 0.0722*thrrgClamp(col.b, 0, 1)
			sumLuma += luma
			sumRough += rough
		}
	}

	normal := thrrgBuildNormal(heightBuf, w, h, spec.normalStrength)
	ao, meanAO := thrrgBuildAO(heightBuf, creviceBuf, w, h, spec.aoStrength)
	seamDiff := thrrgEdgeDiff(albedo)

	totalPixels := float64(w * h)
	report := thrrgReport{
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

	return &thrrgMaps{
		albedo:    albedo,
		normal:    normal,
		roughness: roughness,
		ao:        ao,
		height:    heightImg,
		report:    report,
	}, nil
}

// thrrgSampleHerringbone evaluates a strictly periodic 45-degree interlocking
// L:1 herringbone lattice on [0, 1) x [0, 1). With M = repeat * L, shifting u
// or v by 1 preserves orientation, local (along, across), and canonical (idS, idT).
func thrrgSampleHerringbone(u, v float64, repeat, aspect int, seed uint64) thrrgCell {
	mScale := repeat * aspect
	p := float64(mScale) * (u + v)
	q := float64(mScale) * (u - v)

	ix := int(math.Floor(p))
	iy := int(math.Floor(q))
	fx := p - float64(ix)
	fy := q - float64(iy)

	period2L := 2 * aspect
	diagMod := thrrgModInt(ix+iy, period2L)

	var (
		orient int
		along  float64
		across float64
		bx, by int
	)

	if diagMod < aspect {
		orient = 0
		along = (float64(diagMod) + fx) / float64(aspect)
		across = fy
		bx = ix - diagMod
		by = iy
	} else {
		orient = 1
		k := diagMod - aspect
		along = (float64(k) + fy) / float64(aspect)
		across = fx
		bx = ix
		by = iy - k
	}

	distLong := math.Min(along, 1.0-along) * float64(aspect)
	distShort := math.Min(across, 1.0-across)
	edgeDist := math.Min(distLong, distShort)

	period2M := 2 * mScale
	idS := thrrgModInt(bx+by, period2M)
	idT := thrrgModInt(bx-by, period2M)

	bh := thrrgHash(uint64(idS), uint64(idT), uint64(orient)^seed)
	tone := thrrgHashFloat(bh, 1)
	shift := thrrgHashFloat(bh, 2)*2.0 - 1.0

	return thrrgCell{
		orient:     orient,
		along:      along,
		across:     across,
		distLong:   distLong,
		distShort:  distShort,
		edgeDist:   edgeDist,
		idS:        idS,
		idT:        idT,
		brickHash:  bh,
		brickTone:  tone,
		brickShift: shift,
	}
}

func thrrgEvalParquet(u, v float64, cell thrrgCell, cfg thrrgConfig, wear float64, seed uint64) (thrrgRGB, float64, float64, float64) {
	grooveW := 0.022
	bevelW := 0.070

	// Plank elevation profile with crisp V-groove bevel.
	plankMask := thrrgSmoothstep(grooveW*0.5, grooveW*1.35, cell.edgeDist)
	bevel := thrrgSmoothstep(grooveW, grooveW+bevelW, cell.edgeDist)

	// Per-plank anisotropic wood grain along the plank's long axis.
	ringFreq := 9.0 + thrrgHashFloat(cell.brickHash, 3)*7.0
	ringPhase := thrrgHashFloat(cell.brickHash, 4) * 10.0
	ringWarp := thrrgValueNoise2D(cell.along*3.2+ringPhase, cell.across*2.0+ringPhase*0.7, cell.brickHash^0x11)
	ringCoord := (cell.across*ringFreq + ringWarp*2.4 + math.Sin(cell.along*math.Pi*2.0+ringPhase)*0.65)
	ringWave := 0.5 + 0.5*math.Sin(ringCoord*math.Pi*2.0)
	ringContrast := math.Pow(ringWave, 0.72)

	// Fine wood fibers and micro-pores running along the plank length.
	fiber := thrrgValueNoise2D(cell.along*6.0+ringPhase, cell.across*46.0+ringPhase, cell.brickHash^0x23)
	pores := thrrgValueNoise2D(cell.along*18.0+ringPhase, cell.across*64.0+ringPhase, cell.brickHash^0x37)
	poreDip := thrrgSmoothstep(0.78, 0.96, pores)

	// Base oak/walnut palette with per-plank tone & subtle orientation sheen difference.
	lightWood := thrrgRGB{0.67, 0.48, 0.29}
	darkWood := thrrgRGB{0.42, 0.27, 0.15}
	if cfg.HasTint {
		lightWood = thrrgApplyTint(lightWood, cfg.TintRGB, 0.68)
		darkWood = thrrgApplyTint(darkWood, cfg.TintRGB, 0.68)
	}

	grainMix := thrrgClamp(0.25+0.55*ringContrast+0.20*(fiber-0.5), 0, 1)
	col := thrrgRGBLerp(darkWood, lightWood, grainMix)

	// Per-plank tonal variation + directional light catch between 90-degree planks.
	plankFactor := 0.84 + 0.30*cell.brickTone + 0.04*float64(cell.orient)
	col = thrrgRGBScale(col, plankFactor)
	col = thrrgRGBLerp(col, thrrgRGBScale(col, 0.72), poreDip*0.45)

	// Edge wear and foot-traffic scuffing.
	wearNoise := thrrgPeriodicFBM(u, v, 6, 4, seed^0x401)
	scuffMask := thrrgClamp(wear*(0.55*(1.0-bevel)+0.45*thrrgSmoothstep(0.42, 0.80, wearNoise)), 0, 1)
	scuffCol := thrrgRGBLerp(col, thrrgRGB{0.72, 0.62, 0.50}, 0.38)
	col = thrrgRGBLerp(col, scuffCol, scuffMask*0.65)

	// Dark recessed groove.
	grooveCol := thrrgRGB{0.11, 0.07, 0.04}
	if cfg.HasTint {
		grooveCol = thrrgRGBLerp(grooveCol, thrrgRGBScale(cfg.TintRGB, 0.22), 0.35)
	}
	col = thrrgRGBLerp(grooveCol, col, plankMask)

	// Satin varnish roughness with wood grain modulation and scuffed patches.
	baseRough := 0.30 + 0.12*(1.0-ringContrast) + 0.08*poreDip + 0.05*cell.brickShift
	baseRough += scuffMask * 0.22
	rough := thrrgLerp(0.84, baseRough, plankMask)

	// Height: subtle per-plank lippage + bevel + fine grain relief.
	lippage := cell.brickShift * 0.025
	hVal := 0.12 + plankMask*(0.62+0.18*bevel+lippage+(fiber-0.5)*0.03-poreDip*0.04)
	crevice := (1.0-plankMask)*0.95 + (1.0-bevel)*0.25

	return col, rough, hVal, crevice
}

func thrrgEvalBrick(u, v float64, cell thrrgCell, cfg thrrgConfig, wear float64, seed uint64) (thrrgRGB, float64, float64, float64) {
	// Organic hand-laid edge wobble (strictly periodic in u, v).
	wobble := (thrrgPeriodicFBM(u, v, 16, 3, seed^0x501) - 0.5) * (0.045 + 0.035*wear)
	// Rounded brick corners.
	cornerR := 0.11
	dx := math.Max(0, cornerR-cell.distLong)
	dy := math.Max(0, cornerR-cell.distShort)
	roundDist := cell.edgeDist
	if dx > 0 && dy > 0 {
		roundDist = cornerR - math.Hypot(dx, dy)
	}
	effDist := roundDist + wobble

	mortarW := 0.090
	bevelW := 0.115
	brickMask := thrrgSmoothstep(mortarW*0.75, mortarW*1.25, effDist)
	bevel := thrrgSmoothstep(mortarW, mortarW+bevelW, effDist)

	// Clay pitting & granular mineral noise.
	clayFine := thrrgPeriodicFBM(u, v, 24, 4, seed^0x509)
	clayCoarse := thrrgPeriodicFBM(u, v, 6, 3, seed^0x513)
	pitting := thrrgSmoothstep(0.66, 0.92, thrrgPeriodicFBM(u, v, 32, 3, seed^0x521))

	// Kiln-fired terracotta / courtyard brick palette.
	clayA := thrrgRGB{0.62, 0.29, 0.19}
	clayB := thrrgRGB{0.46, 0.22, 0.16}
	clayAccent := thrrgRGB{0.68, 0.42, 0.26}
	if cfg.HasTint {
		clayA = thrrgApplyTint(clayA, cfg.TintRGB, 0.72)
		clayB = thrrgApplyTint(clayB, cfg.TintRGB, 0.72)
		clayAccent = thrrgApplyTint(clayAccent, cfg.TintRGB, 0.65)
	}

	col := thrrgRGBLerp(clayB, clayA, cell.brickTone)
	if thrrgHashFloat(cell.brickHash, 5) > 0.72 {
		col = thrrgRGBLerp(col, clayAccent, 0.45)
	}
	// Subtle mineral variation across each brick face.
	col = thrrgRGBScale(col, 0.88+0.24*clayFine-0.14*pitting)

	// Chipped brick edges exposing slightly paler clay when wear > 0.
	chipNoise := thrrgPeriodicFBM(u, v, 14, 3, seed^0x533)
	chipMask := brickMask * (1.0 - bevel) * thrrgSmoothstep(0.45, 0.78, chipNoise) * wear
	col = thrrgRGBLerp(col, thrrgRGBLerp(col, thrrgRGB{0.74, 0.56, 0.44}, 0.55), chipMask*0.75)

	// Recessed sandy mortar + moss/grime accumulation in joints.
	mortarCol := thrrgRGB{0.52, 0.49, 0.44}
	mortarCol = thrrgRGBScale(mortarCol, 0.85+0.28*clayFine)
	mossNoise := thrrgPeriodicFBM(u, v, 8, 4, seed^0x547)
	mossMask := thrrgClamp((1.0-brickMask*0.75)*thrrgSmoothstep(0.42, 0.76, mossNoise)*wear*1.35, 0, 1)
	mossCol := thrrgRGB{0.22, 0.30, 0.14}
	grimeCol := thrrgRGB{0.18, 0.16, 0.14}
	jointCol := thrrgRGBLerp(mortarCol, grimeCol, wear*0.35*clayCoarse)
	jointCol = thrrgRGBLerp(jointCol, mossCol, mossMask*0.75)

	col = thrrgRGBLerp(jointCol, col, brickMask)
	// Slight moss creep onto worn brick edges.
	col = thrrgRGBLerp(col, mossCol, mossMask*brickMask*(1.0-bevel)*0.55)

	// Roughness: porous clay vs rougher mortar, slightly smoother foot-worn centers.
	brickRough := 0.72 + 0.14*clayFine + 0.08*pitting - 0.10*wear*bevel*(1.0-clayCoarse)
	mortarRough := 0.90 + 0.06*(clayFine-0.5)
	rough := thrrgLerp(mortarRough, brickRough, brickMask)

	// Height: deep mortar recess, pillowed/tilted brick face, chips, and pits.
	brickTilt := cell.brickShift * 0.04 * (cell.along - 0.5)
	brickHeight := 0.58 + 0.24*bevel + brickTilt + (clayFine-0.5)*0.07 - pitting*0.09 - chipMask*0.18
	mortarHeight := 0.14 + clayFine*0.08
	hVal := thrrgLerp(mortarHeight, brickHeight, brickMask)
	crevice := (1.0-brickMask)*0.95 + (1.0-bevel)*0.30 + pitting*0.15

	return col, rough, hVal, crevice
}

func thrrgEvalTile(u, v float64, cell thrrgCell, cfg thrrgConfig, wear float64, seed uint64) (thrrgRGB, float64, float64, float64) {
	cornerR := 0.06
	dx := math.Max(0, cornerR-cell.distLong)
	dy := math.Max(0, cornerR-cell.distShort)
	roundDist := cell.edgeDist
	if dx > 0 && dy > 0 {
		roundDist = cornerR - math.Hypot(dx, dy)
	}

	groutW := 0.060
	bevelW := 0.095
	tileMask := thrrgSmoothstep(groutW*0.75, groutW*1.20, roundDist)
	bevel := thrrgSmoothstep(groutW, groutW+bevelW, roundDist)

	// Handmade ceramic glaze micro-ripple (subtle, strictly periodic).
	ripple := thrrgPeriodicFBM(u, v, 10, 3, seed^0x601)
	microGrain := thrrgPeriodicFBM(u, v, 28, 3, seed^0x611)

	// Glazed ceramic tile palette (luminous porcelain ivory/celadon by default).
	glazeA := thrrgRGB{0.89, 0.90, 0.88}
	glazeB := thrrgRGB{0.81, 0.84, 0.82}
	if cfg.HasTint {
		glazeA = thrrgApplyTint(glazeA, cfg.TintRGB, 0.80)
		glazeB = thrrgApplyTint(glazeB, cfg.TintRGB, 0.80)
	}

	col := thrrgRGBLerp(glazeB, glazeA, cell.brickTone)
	// Subtle glaze pooling slightly darker near the beveled rim.
	col = thrrgRGBScale(col, 0.95+0.06*bevel+0.03*(ripple-0.5))

	// Recessed matte grout with subtle wear-based darkening.
	groutCol := thrrgRGB{0.68, 0.68, 0.66}
	groutCol = thrrgRGBScale(groutCol, 0.92+0.14*microGrain)
	groutWear := thrrgPeriodicFBM(u, v, 6, 3, seed^0x623)
	groutCol = thrrgRGBLerp(groutCol, thrrgRGB{0.34, 0.33, 0.30}, wear*0.65*thrrgSmoothstep(0.30, 0.80, groutWear))

	col = thrrgRGBLerp(groutCol, col, tileMask)

	// Surface soap-scum / fine scratches from wear.
	wearFilm := thrrgSmoothstep(0.45, 0.85, thrrgPeriodicFBM(u, v, 12, 3, seed^0x635)) * wear
	col = thrrgRGBLerp(col, thrrgRGB{0.78, 0.78, 0.76}, wearFilm*tileMask*0.18)

	// Glossy vitreous ceramic glaze vs matte grout.
	tileRough := 0.10 + 0.05*ripple + 0.03*cell.brickTone + wearFilm*0.26
	groutRough := 0.82 + 0.08*(microGrain-0.5)
	rough := thrrgLerp(groutRough, tileRough, tileMask)

	// Pillowed ceramic dome + subtle glaze ripple + recessed grout channel.
	dome := math.Sin(cell.across*math.Pi) * math.Sin(cell.along*math.Pi)
	tileHeight := 0.62 + 0.22*bevel + 0.06*dome + (ripple-0.5)*0.025 + cell.brickShift*0.015
	groutHeight := 0.18 + microGrain*0.04
	hVal := thrrgLerp(groutHeight, tileHeight, tileMask)
	crevice := (1.0-tileMask)*0.90 + (1.0-bevel)*0.20

	return col, rough, hVal, crevice
}

func thrrgEvalTweed(u, v float64, cfg thrrgConfig, wear float64, seed uint64) (thrrgRGB, float64, float64, float64) {
	// Classic woven herringbone twill: 2*repeat vertical chevron columns,
	// each column containing 8 warp threads and alternating diagonal twill direction.
	cols := 2 * cfg.Repeat
	threadsPerCol := 8
	totalWarp := cols * threadsPerCol
	totalWeft := totalWarp

	colIdx := int(math.Floor(u * float64(cols)))
	dir := 1
	if colIdx%2 == 1 {
		dir = -1
	}

	uThread := u * float64(totalWarp)
	vThread := v * float64(totalWeft)
	ix := int(math.Floor(uThread))
	iy := int(math.Floor(vThread))
	fx := uThread - float64(ix)
	fy := vThread - float64(iy)

	// 2/2 twill weave phase that reverses slope in alternating columns.
	// Using column-local x keeps the chevron V-peak aligned cleanly at column boundaries.
	localX := ix - colIdx*threadsPerCol
	var phase int
	if dir > 0 {
		phase = thrrgModInt(localX+iy, 4)
	} else {
		phase = thrrgModInt((threadsPerCol-1-localX)+iy, 4)
	}
	isWarpTop := phase < 2

	// Cylindrical yarn cross-section profiles.
	warpArch := math.Sin(fx * math.Pi)
	weftArch := math.Sin(fy * math.Pi)

	// Yarn twist & slubbing (strictly periodic in u, v).
	slub := thrrgPeriodicFBM(u, v, totalWarp/2, 3, seed^0x701)
	fuzz := thrrgPeriodicFBM(u, v, totalWarp, 2, seed^0x713)
	fleck := thrrgSmoothstep(0.84, 0.96, thrrgPeriodicFBM(u, v, totalWarp, 2, seed^0x727))

	warpCol := thrrgRGB{0.26, 0.22, 0.19}
	weftCol := thrrgRGB{0.66, 0.61, 0.52}
	fleckCol := thrrgRGB{0.48, 0.30, 0.18}
	if cfg.HasTint {
		warpCol = thrrgApplyTint(warpCol, cfg.TintRGB, 0.65)
		weftCol = thrrgApplyTint(weftCol, cfg.TintRGB, 0.55)
	}

	var (
		col     thrrgRGB
		yarnH   float64
		crevice float64
	)
	if isWarpTop {
		col = thrrgRGBScale(warpCol, 0.85+0.25*warpArch+0.12*(slub-0.5))
		yarnH = 0.42 + 0.46*warpArch*(0.85+0.15*weftArch)
		crevice = (1.0 - warpArch) * 0.75
	} else {
		col = thrrgRGBScale(weftCol, 0.86+0.22*weftArch+0.12*(slub-0.5))
		yarnH = 0.40 + 0.44*weftArch*(0.85+0.15*warpArch)
		crevice = (1.0 - weftArch) * 0.75
	}

	// Highland tweed heather flecks + wear-driven dye fade & nap fuzz.
	col = thrrgRGBLerp(col, fleckCol, fleck*0.45)
	fadeNoise := thrrgPeriodicFBM(u, v, 4, 3, seed^0x739)
	col = thrrgRGBLerp(col, thrrgRGB{0.62, 0.60, 0.56}, wear*0.32*(0.5+0.5*fadeNoise))

	rough := 0.82 + 0.10*fuzz + wear*0.06 - 0.05*yarnH
	hVal := yarnH + (fuzz-0.5)*0.05

	return col, rough, hVal, crevice
}

func thrrgBuildNormal(height []float64, w, h int, strength float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		wx := thrrgModInt(x, w)
		wy := thrrgModInt(y, h)
		return height[wy*w+wx]
	}

	// Scale strength proportionally to resolution so perceived slope is resolution-consistent; each axis spans one tile, so it scales with that side.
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
				R: thrrgFloatToByte(0.5 + 0.5*nx),
				G: thrrgFloatToByte(0.5 + 0.5*ny),
				B: thrrgFloatToByte(0.5 + 0.5*nz),
				A: 255,
			})
		}
	}
	return out
}

func thrrgBuildAO(height, crevice []float64, w, h int, strength float64) (*image.Gray, float64) {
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
					wx := thrrgModInt(x+off[0]*r, w)
					wy := thrrgModInt(y+off[1]*r, h)
					dh := height[wy*w+wx] - h0
					if dh > 0 {
						localHigher += dh
					}
				}
				occ += localHigher / float64(len(offsets))
			}
			occ = occ / float64(len(radii))
			aoVal := 1.0 - strength*(occ*2.4+crevice[idx]*0.55)
			aoVal = thrrgClamp(aoVal, 0.15, 1.0)
			out.SetGray(x, y, thrrgFloatToGray(aoVal))
			sumAO += aoVal
		}
	}
	return out, sumAO / float64(w*h)
}

func thrrgEdgeDiff(img *image.NRGBA) float64 {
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

func thrrgPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	amp := 0.5
	norm := 0.0
	total := 0.0
	period := basePeriod
	for o := 0; o < octaves; o++ {
		total += amp * thrrgPeriodicNoise(u, v, period, seed+uint64(o)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func thrrgPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	px := u * float64(period)
	py := v * float64(period)
	x0 := int(math.Floor(px))
	y0 := int(math.Floor(py))
	fx := px - float64(x0)
	fy := py - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := thrrgModInt(x0, period)
	iy0 := thrrgModInt(y0, period)
	ix1 := thrrgModInt(x0+1, period)
	iy1 := thrrgModInt(y0+1, period)

	v00 := thrrgHashFloat(thrrgHash(uint64(ix0), uint64(iy0), seed), 0)
	v10 := thrrgHashFloat(thrrgHash(uint64(ix1), uint64(iy0), seed), 0)
	v01 := thrrgHashFloat(thrrgHash(uint64(ix0), uint64(iy1), seed), 0)
	v11 := thrrgHashFloat(thrrgHash(uint64(ix1), uint64(iy1), seed), 0)

	nx0 := thrrgLerp(v00, v10, sx)
	nx1 := thrrgLerp(v01, v11, sx)
	return thrrgLerp(nx0, nx1, sy)
}

func thrrgValueNoise2D(x, y float64, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	v00 := thrrgHashFloat(thrrgHash(uint64(x0), uint64(y0), seed), 0)
	v10 := thrrgHashFloat(thrrgHash(uint64(x0+1), uint64(y0), seed), 0)
	v01 := thrrgHashFloat(thrrgHash(uint64(x0), uint64(y0+1), seed), 0)
	v11 := thrrgHashFloat(thrrgHash(uint64(x0+1), uint64(y0+1), seed), 0)

	return thrrgLerp(thrrgLerp(v00, v10, sx), thrrgLerp(v01, v11, sx), sy)
}

func thrrgHash(a, b, c uint64) uint64 {
	h := a*0x9e3779b97f4a7c15 ^ b*0xbf58476d1ce4e5b9 ^ c*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func thrrgHashFloat(h, salt uint64) float64 {
	x := thrrgHash(h, salt, 0x517cc1b727220a95)
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func thrrgModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func thrrgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func thrrgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func thrrgSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := thrrgClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func thrrgRGBLerp(a, b thrrgRGB, t float64) thrrgRGB {
	return thrrgRGB{
		r: thrrgLerp(a.r, b.r, t),
		g: thrrgLerp(a.g, b.g, t),
		b: thrrgLerp(a.b, b.b, t),
	}
}

func thrrgRGBScale(c thrrgRGB, s float64) thrrgRGB {
	return thrrgRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func thrrgApplyTint(base, tint thrrgRGB, strength float64) thrrgRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 0.04 {
		scale = thrrgClamp(baseLuma/tintLuma, 0.55, 1.45)
	}
	target := thrrgRGB{
		r: thrrgClamp(tint.r*scale, 0, 1),
		g: thrrgClamp(tint.g*scale, 0, 1),
		b: thrrgClamp(tint.b*scale, 0, 1),
	}
	return thrrgRGBLerp(base, target, strength)
}

func thrrgFloatToByte(v float64) uint8 {
	return uint8(math.Round(thrrgClamp(v, 0, 1) * 255.0))
}

func thrrgFloatToGray(v float64) color.Gray {
	return color.Gray{Y: thrrgFloatToByte(v)}
}

func thrrgRGBToNRGBA(c thrrgRGB) color.NRGBA {
	return color.NRGBA{
		R: thrrgFloatToByte(c.r),
		G: thrrgFloatToByte(c.g),
		B: thrrgFloatToByte(c.b),
		A: 255,
	}
}
