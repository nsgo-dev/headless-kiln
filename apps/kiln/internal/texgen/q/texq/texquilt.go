package texq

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
	tqultDefaultStyle  = "chesterfield"
	tqultDefaultSize   = 512
	tqultMinSize       = 16
	tqultMaxSize       = 4096
	tqultDefaultRepeat = 4
	tqultMinRepeat     = 1
	tqultMaxRepeat     = 32
	tqultDefaultWear   = 0.2
	tqultDefaultSeed   = int64(42)
)

var tqultValidStyles = []string{"chesterfield", "diamond", "channel"}

var TexquiltCommand = &clikit.Command{
	Name:    "texquilt",
	Summary: "Synthesize seamless procedural diamond-quilted tufted Chesterfield leather, padded satin, channel-quilted upholstery, sports-car, cockpit and gambeson leather PBR textures",
	Define:  tqultDefine,
}

type tqultRGB struct {
	r, g, b float64
}

type tqultOptions struct {
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tqultOutputPaths struct {
	Albedo    string
	Normal    string
	Roughness string
	AO        string
	Height    string
}

type tqultReport struct {
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tqultResult struct {
	clikit.Result
	tqultReport
}

type tqultMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	meanLuma  float64
	meanRough float64
	meanAO    float64
	seamDiff  float64
}

type tqultStyleSpec struct {
	name           string
	defaultTintHex string
	baseColor      tqultRGB
	crestColor     tqultRGB
	creaseColor    tqultRGB
	accentColor    tqultRGB
	baseRoughness  float64
	creaseRough    float64
	normalStrength float64
}

func tqultDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		styleStr  string
		repeat    int
		tintStr   string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5 PBR PNG maps (required)")
	fs.StringVar(&styleStr, "style", tqultDefaultStyle, "quilted upholstery `style` ("+strings.Join(tqultValidStyles, ", ")+"), the dyed leathers "+strings.Join(tqltlStyleNames, ", ")+", or the leathers "+strings.Join(tlthqStyleNames, ", ")+", which write -o as a directory")
	size := clikit.SizeVar(fs, tqultDefaultSize, tqultMinSize, tqultMaxSize)
	fs.IntVar(&repeat, "repeat", tqultDefaultRepeat, fmt.Sprintf("quilt pattern `repeats` per tile (%d..%d; default %d with the dyed leathers and %d with the leathers)", tqultMinRepeat, tqultMaxRepeat, tqltlDefaultRepeat, tlthqDefaultRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional base upholstery `color` (#RRGGBB hex or named tint: oxblood, cognac, espresso, emerald, navy, ivory, charcoal, burgundy; with the dyed leathers, one of "+strings.Join(tqltlTints, ", ")+", default "+tqltlDefaultTint+"; with the leathers, an optional hex color)")
	fs.Float64Var(&wear, "wear", tqultDefaultWear, fmt.Sprintf("surface patina, crest scuffing, and crease `wear` intensity (0..1; default %g with the dyed leathers and %g with the leathers)", tqltlDefaultWear, tlthqDefaultWear))
	fs.Int64Var(&seed, "seed", tqultDefaultSeed, "deterministic integer `seed` for grain, mottling, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex quilt takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex quilt requires -o <prefix-or-dir>")
		}

		style := strings.ToLower(strings.TrimSpace(styleStr))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		merged := tqultArgs{style: style, outPrefix: outPrefix, size: size, repeat: repeat, tint: tintStr, wear: wear, seed: seed, asJSON: asJSON}
		if r, ok := tqltlStyleValues[style]; ok {
			return tqltlRun(a, set, r, merged)
		}
		if r, ok := tlthqStyleValues[style]; ok {
			return tlthqRun(a, set, r, merged)
		}
		spec, ok := tqultLookupStyle(style)
		if !ok {
			all := append(append(append([]string{}, tqultValidStyles...), tqltlStyleNames...), tlthqStyleNames...)
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(all, ", "), styleStr)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tqultMinRepeat || repeat > tqultMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tqultMinRepeat, tqultMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		effectiveTint := spec.defaultTintHex
		if strings.TrimSpace(tintStr) != "" {
			rgb, canonical, err := tqultParseTint(tintStr)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			spec = tqultApplyTint(spec, rgb)
			effectiveTint = canonical
		}

		opts := tqultOptions{
			Style:  spec.name,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   effectiveTint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tqultSynthesize(opts, spec)
		paths := tqultResolvePaths(outPrefix)

		if err := tqultWritePNG(paths.Albedo, maps.albedo); err != nil {
			return err
		}
		if err := tqultWritePNG(paths.Normal, maps.normal); err != nil {
			return err
		}
		if err := tqultWritePNG(paths.Roughness, maps.roughness); err != nil {
			return err
		}
		if err := tqultWritePNG(paths.AO, maps.ao); err != nil {
			return err
		}
		if err := tqultWritePNG(paths.Height, maps.height); err != nil {
			return err
		}

		report := tqultReport{
			OutPrefix:        outPrefix,
			Albedo:           paths.Albedo,
			Normal:           paths.Normal,
			Roughness:        paths.Roughness,
			AO:               paths.AO,
			Height:           paths.Height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tqultRound4(maps.meanLuma),
			MeanRoughness:    tqultRound4(maps.meanRough),
			MeanAO:           tqultRound4(maps.meanAO),
			SeamlessEdgeDiff: tqultRound4(maps.seamDiff),
		}
		if opts.Width == opts.Height {
			report.Size = opts.Width
		}

		doc := tqultResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texquilt"},
			tqultReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// tqultArgs are the quilt flags the merged quiltedleather and leatherquilt styles read.
type tqultArgs struct {
	style, outPrefix, tint string
	size                   *clikit.Size
	repeat                 int
	wear                   float64
	seed                   int64
	asJSON                 bool
}

func tqultPick(set map[string]bool, name, flagValue, rDefault string) string {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tqultPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tqultPickInt64(set map[string]bool, name string, flagValue, rDefault int64) int64 {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tqultPickFloat(set map[string]bool, name string, flagValue, rDefault float64) float64 {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tqultLookupStyle(style string) (tqultStyleSpec, bool) {
	switch style {
	case "chesterfield":
		return tqultStyleSpec{
			name:           "chesterfield",
			defaultTintHex: "#5c1f1a",
			baseColor:      tqultRGB{0.361, 0.122, 0.102},
			crestColor:     tqultRGB{0.520, 0.220, 0.165},
			creaseColor:    tqultRGB{0.115, 0.036, 0.032},
			accentColor:    tqultRGB{0.640, 0.490, 0.240}, // antique brass button sheen
			baseRoughness:  0.34,
			creaseRough:    0.72,
			normalStrength: 3.4,
		}, true
	case "diamond":
		return tqultStyleSpec{
			name:           "diamond",
			defaultTintHex: "#273b54",
			baseColor:      tqultRGB{0.153, 0.231, 0.329},
			crestColor:     tqultRGB{0.245, 0.345, 0.465},
			creaseColor:    tqultRGB{0.068, 0.105, 0.165},
			accentColor:    tqultRGB{0.840, 0.800, 0.710}, // contrast thread stitches
			baseRoughness:  0.54,
			creaseRough:    0.84,
			normalStrength: 2.8,
		}, true
	case "channel":
		return tqultStyleSpec{
			name:           "channel",
			defaultTintHex: "#1f4e46",
			baseColor:      tqultRGB{0.122, 0.306, 0.275},
			crestColor:     tqultRGB{0.215, 0.430, 0.388},
			creaseColor:    tqultRGB{0.042, 0.115, 0.105},
			accentColor:    tqultRGB{0.780, 0.720, 0.560}, // subtle top-stitch thread
			baseRoughness:  0.46,
			creaseRough:    0.82,
			normalStrength: 3.2,
		}, true
	default:
		return tqultStyleSpec{}, false
	}
}

func tqultParseTint(raw string) (tqultRGB, string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	named := map[string]string{
		"oxblood":  "#5c1f1a",
		"cognac":   "#8a4b25",
		"espresso": "#3b261c",
		"emerald":  "#1f4e46",
		"navy":     "#273b54",
		"ivory":    "#d8cfb8",
		"charcoal": "#2c2f33",
		"burgundy": "#5a1a2c",
	}
	if hexVal, ok := named[s]; ok {
		rgb, err := tqultParseHex(hexVal)
		return rgb, s, err
	}
	rgb, err := tqultParseHex(s)
	if err != nil {
		return tqultRGB{}, "", fmt.Errorf("expected #RRGGBB hex or named tint (oxblood, cognac, espresso, emerald, navy, ivory, charcoal, burgundy), got %q", raw)
	}
	if !strings.HasPrefix(s, "#") {
		s = "#" + s
	}
	return rgb, s, nil
}

func tqultParseHex(raw string) (tqultRGB, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tqultRGB{}, fmt.Errorf("invalid hex color %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tqultRGB{}, fmt.Errorf("invalid hex color %q", raw)
	}
	return tqultRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func tqultApplyTint(spec tqultStyleSpec, base tqultRGB) tqultStyleSpec {
	spec.baseColor = base
	spec.crestColor = tqultRGB{
		r: tqultClamp01(base.r*1.28 + 0.06),
		g: tqultClamp01(base.g*1.26 + 0.05),
		b: tqultClamp01(base.b*1.22 + 0.04),
	}
	spec.creaseColor = tqultRGB{
		r: tqultClamp01(base.r * 0.34),
		g: tqultClamp01(base.g * 0.33),
		b: tqultClamp01(base.b * 0.34),
	}
	return spec
}

func tqultResolvePaths(outPrefix string) tqultOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tqultOutputPaths{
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
	return tqultOutputPaths{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func tqultWritePNG(path string, img image.Image) error {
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
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tqultSynthesize(opts tqultOptions, spec tqultStyleSpec) tqultMaps {
	w, h := opts.Width, opts.Height
	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewGray(rect)
	aoImg := image.NewGray(rect)
	heightImg := image.NewGray(rect)

	heights := make([]float64, w*h)
	baseAO := make([]float64, w*h)
	roughVals := make([]float64, w*h)
	albedoVals := make([]tqultRGB, w*h)

	seed := uint64(opts.Seed)
	rep := opts.Repeat
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			var hv, rgh, ao float64
			var col tqultRGB

			switch opts.Style {
			case "chesterfield":
				hv, rgh, ao, col = tqultSampleChesterfield(u, v, rep, opts.Wear, seed, spec)
			case "diamond":
				hv, rgh, ao, col = tqultSampleDiamond(u, v, rep, opts.Wear, seed, spec)
			case "channel":
				hv, rgh, ao, col = tqultSampleChannel(u, v, rep, opts.Wear, seed, spec)
			default:
				hv, rgh, ao, col = tqultSampleChesterfield(u, v, rep, opts.Wear, seed, spec)
			}

			heights[idx] = tqultClamp01(hv)
			baseAO[idx] = tqultClamp01(ao)
			roughVals[idx] = tqultClamp01(rgh)
			albedoVals[idx] = col

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumRough += roughVals[idx]
		}
	}

	// Second pass: derive tangent-space normals and local cavity-enhanced AO with periodic wrapping.
	// Each axis spans one tile, so the slope and the cavity rings scale with that axis's side.
	scaleGradX := max(spec.normalStrength*float64(w)/256.0, 1.2)
	scaleGradY := max(spec.normalStrength*float64(h)/256.0, 1.2)
	aoRad1X, aoRad1Y := tqultMaxInt(1, w/64), tqultMaxInt(1, h/64)
	aoRad2X, aoRad2Y := tqultMaxInt(2, w/24), tqultMaxInt(2, h/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym1 := tqultWrapMod(y-1, h)
		yp1 := tqultWrapMod(y+1, h)
		ymR1 := tqultWrapMod(y-aoRad1Y, h)
		ypR1 := tqultWrapMod(y+aoRad1Y, h)
		ymR2 := tqultWrapMod(y-aoRad2Y, h)
		ypR2 := tqultWrapMod(y+aoRad2Y, h)

		for x := 0; x < w; x++ {
			xm1 := tqultWrapMod(x-1, w)
			xp1 := tqultWrapMod(x+1, w)
			xmR1 := tqultWrapMod(x-aoRad1X, w)
			xpR1 := tqultWrapMod(x+aoRad1X, w)
			xmR2 := tqultWrapMod(x-aoRad2X, w)
			xpR2 := tqultWrapMod(x+aoRad2X, w)

			idx := y*w + x
			hC := heights[idx]

			// 3x3 Sobel gradient on wrapped heightfield for smooth, noise-resilient normals.
			tl := heights[ym1*w+xm1]
			tc := heights[ym1*w+x]
			tr := heights[ym1*w+xp1]
			ml := heights[y*w+xm1]
			mr := heights[y*w+xp1]
			bl := heights[yp1*w+xm1]
			bc := heights[yp1*w+x]
			br := heights[yp1*w+xp1]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25 * scaleGradX
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25 * scaleGradY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tqultToByte(nx*0.5 + 0.5),
				G: tqultToByte(ny*0.5 + 0.5),
				B: tqultToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-ring wrapped cavity AO combined with analytical geometry AO.
			avg1 := 0.25 * (heights[y*w+xmR1] + heights[y*w+xpR1] + heights[ymR1*w+x] + heights[ypR1*w+x])
			avg2 := 0.25 * (heights[y*w+xmR2] + heights[y*w+xpR2] + heights[ymR2*w+x] + heights[ypR2*w+x])
			cavity := tqultClamp01((avg1-hC)*1.8 + (avg2-hC)*1.1)
			aoVal := tqultClamp01(baseAO[idx] * (1.0 - 0.35*cavity))
			sumAO += aoVal

			col := albedoVals[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tqultToByte(col.r),
				G: tqultToByte(col.g),
				B: tqultToByte(col.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tqultToByte(roughVals[idx])})
			aoImg.SetGray(x, y, color.Gray{Y: tqultToByte(aoVal)})
			heightImg.SetGray(x, y, color.Gray{Y: tqultToByte(hC)})
		}
	}

	totalPixels := float64(w * h)
	return tqultMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		meanLuma:  sumLuma / totalPixels,
		meanRough: sumRough / totalPixels,
		meanAO:    sumAO / totalPixels,
		seamDiff:  tqultEdgeDiff(albedoImg),
	}
}

// tqultSampleChesterfield evaluates deeply button-tufted diamond Chesterfield leather.
func tqultSampleChesterfield(u, v float64, rep int, wear float64, seed uint64, spec tqultStyleSpec) (float64, float64, float64, tqultRGB) {
	su := u * float64(rep)
	sv := v * float64(rep)
	p := su + sv
	q := su - sv

	ip := int(math.Floor(p))
	iq := int(math.Floor(q))
	fp := p - float64(ip)
	fq := q - float64(iq)

	// Periodic per-diamond cell hash (invariant under u->u+1 and v->v+1).
	cellU := tqultWrapMod(ip+iq, 2*rep)
	cellV := tqultWrapMod(ip-iq, 2*rep)
	cellHash := tqultHash2D(cellU, cellV, seed^0x517cc1b727220a95)
	cellTone := (tqultHashToFloat(cellHash) - 0.5) * 0.08

	// Coordinates relative to nearest diamond vertex (tuft button center).
	dvp := fp
	if dvp > 0.5 {
		dvp -= 1.0
	}
	dvq := fq
	if dvq > 0.5 {
		dvq -= 1.0
	}
	vertDist := math.Sqrt(0.5 * (dvp*dvp + dvq*dvq))
	angle := math.Atan2(dvq, dvp)

	// Plush diamond pillow dome pinched sharply along diagonal creases and into tuft pockets.
	domeP := math.Sin(math.Pi * fp)
	domeQ := math.Sin(math.Pi * fq)
	pillow := math.Pow(tqultClamp01(domeP*domeQ), 0.58)

	// Diagonal leather fold creases running between adjacent tufts.
	edgeDist := math.Min(math.Min(fp, 1.0-fp), math.Min(fq, 1.0-fq))
	foldCrease := 1.0 - tqultSmoothstep(0.0, 0.075, edgeDist)

	// Radial pleat puckers radiating from each button tuft pocket.
	radialEnv := math.Exp(-vertDist*7.5) * tqultSmoothstep(0.07, 0.16, vertDist)
	pleatWave := 0.5 + 0.5*math.Cos(4.0*angle)
	subPleat := 0.5 + 0.5*math.Cos(8.0*angle+0.4)
	pleatRelief := radialEnv * (0.085*pleatWave + 0.035*subPleat)

	// Conical tuft depression around each vertex.
	tuftDimple := 1.0 - tqultSmoothstep(0.06, 0.28, vertDist)

	// Recessed domed button sitting at the center of each tuft pocket.
	const buttonRadius = 0.092
	const collarOuter = 0.132
	buttonMask := 0.0
	buttonHeight := 0.0
	collarMask := 0.0
	if vertDist < buttonRadius {
		rNorm := vertDist / buttonRadius
		buttonMask = 1.0 - tqultSmoothstep(0.84, 1.0, rNorm)
		buttonHeight = 0.16 + 0.26*math.Sqrt(tqultClamp01(1.0-rNorm*rNorm))
	}
	if vertDist >= buttonRadius*0.82 && vertDist < collarOuter {
		collarMask = math.Sin(math.Pi * (vertDist - buttonRadius*0.82) / (collarOuter - buttonRadius*0.82))
	}

	// Periodic leather micro-grain (cellular pebble + fine wrinkle fBM).
	grainPer := rep * 14
	worley := tqultPeriodicWorley(u, v, grainPer, grainPer, seed^0x9e3779b97f4a7c15)
	pebble := tqultSmoothstep(0.08, 0.55, worley)
	macroMottle := tqultPeriodicFBM(u, v, rep*2, rep*2, 3, seed^0xbf58476d1ce4e5b9)
	microGrain := tqultPeriodicFBM(u, v, rep*24, rep*24, 2, seed^0x94d049bb133111eb)

	// Combine macro pillow, pleats, fold creases, leather pebble grain, and recessed button.
	leatherH := 0.22 + 0.68*pillow - 0.14*foldCrease - 0.18*tuftDimple + pleatRelief
	leatherH += (pebble-0.5)*0.028 + (microGrain-0.5)*0.014
	leatherH -= 0.09 * collarMask
	height := tqultLerp(leatherH, buttonHeight, buttonMask)

	// Pull-up leather color: stretched pillow crowns are warmer/lighter, creases and pockets are dark.
	crestFactor := tqultClamp01(pillow*0.85 + 0.15*macroMottle)
	col := tqultLerpRGB(spec.baseColor, spec.crestColor, crestFactor*(0.55+0.45*wear))
	col = tqultLerpRGB(col, spec.creaseColor, tqultClamp01(foldCrease*0.72+tuftDimple*0.62+collarMask*0.85))

	// Subtle per-cell and pebble tonal variation.
	grainShade := 1.0 + cellTone + (macroMottle-0.5)*0.12 + (pebble-0.5)*0.06
	col = tqultScaleRGB(col, grainShade)

	// Scuffed patina on worn crowns.
	if wear > 0 {
		scuffNoise := tqultPeriodicFBM(u, v, rep*6, rep*6, 3, seed^0x2545f4914f6cdd1d)
		scuff := wear * tqultSmoothstep(0.52, 0.92, pillow) * tqultSmoothstep(0.45, 0.78, scuffNoise)
		patina := tqultRGB{
			r: tqultClamp01(spec.crestColor.r*1.15 + 0.08),
			g: tqultClamp01(spec.crestColor.g*1.12 + 0.06),
			b: tqultClamp01(spec.crestColor.b*1.05 + 0.04),
		}
		col = tqultLerpRGB(col, patina, scuff*0.55)
	}

	// Button color: blend of leather cap center and antique brass bezel rim.
	if buttonMask > 0.001 {
		rNorm := tqultClamp01(vertDist / buttonRadius)
		rimMask := tqultSmoothstep(0.62, 0.88, rNorm)
		btnCap := tqultLerpRGB(spec.crestColor, spec.baseColor, rNorm*0.55)
		btnCol := tqultLerpRGB(btnCap, spec.accentColor, 0.35+0.55*rimMask)
		col = tqultLerpRGB(col, btnCol, buttonMask)
	}

	// Roughness: smooth semi-gloss leather on crowns, rougher in deep creases & pebble valleys, glossy on buttons.
	rough := tqultLerp(spec.creaseRough, spec.baseRoughness, tqultClamp01(pillow*0.9))
	rough += (0.5 - pebble) * 0.08
	rough += (macroMottle - 0.5) * 0.07
	rough += foldCrease*0.18 + collarMask*0.24
	rough -= wear * tqultSmoothstep(0.6, 0.95, pillow) * 0.08
	rough = tqultLerp(rough, 0.22, buttonMask)

	// Analytical AO: bright on pillow crowns, deep shadows in fold creases and tuft button pockets.
	ao := 0.34 + 0.66*math.Pow(pillow, 0.65)
	ao *= 1.0 - 0.42*foldCrease
	ao *= 1.0 - 0.52*tuftDimple
	ao *= 1.0 - 0.65*collarMask
	ao = tqultLerp(ao, 0.58+0.24*(1.0-tqultClamp01(vertDist/buttonRadius)), buttonMask)

	return height, rough, ao, col
}

// tqultSampleDiamond evaluates stitched diamond-quilted padded fabric/satin.
func tqultSampleDiamond(u, v float64, rep int, wear float64, seed uint64, spec tqultStyleSpec) (float64, float64, float64, tqultRGB) {
	su := u * float64(rep)
	sv := v * float64(rep)
	p := su + sv
	q := su - sv

	ip := int(math.Floor(p))
	iq := int(math.Floor(q))
	fp := p - float64(ip)
	fq := q - float64(iq)

	cellU := tqultWrapMod(ip+iq, 2*rep)
	cellV := tqultWrapMod(ip-iq, 2*rep)
	cellHash := tqultHash2D(cellU, cellV, seed^0x632be59bd9b4e019)
	cellTone := (tqultHashToFloat(cellHash) - 0.5) * 0.06

	// Soft puffy diamond pillow profile.
	domeP := math.Sin(math.Pi * fp)
	domeQ := math.Sin(math.Pi * fq)
	pillow := math.Pow(tqultClamp01(domeP*domeQ), 0.50)

	// Narrow stitched seam channels along fp=0,1 and fq=0,1.
	distP := math.Min(fp, 1.0-fp)
	distQ := math.Min(fq, 1.0-fq)
	edgeDist := math.Min(distP, distQ)
	seamTrough := 1.0 - tqultSmoothstep(0.0, 0.048, edgeDist)

	// Dashed contrast stitching running along both diagonal seam sets.
	const stitchesPerEdge = 8.0
	const stitchHalfWidth = 0.015
	stitchP := 0.0
	if distP < stitchHalfWidth {
		across := math.Cos(0.5 * math.Pi * distP / stitchHalfWidth)
		phase := tqultFrac(fq * stitchesPerEdge)
		along := tqultSmoothstep(0.14, 0.26, phase) * (1.0 - tqultSmoothstep(0.74, 0.86, phase))
		stitchP = across * along
	}
	stitchQ := 0.0
	if distQ < stitchHalfWidth {
		across := math.Cos(0.5 * math.Pi * distQ / stitchHalfWidth)
		phase := tqultFrac(fp * stitchesPerEdge)
		along := tqultSmoothstep(0.14, 0.26, phase) * (1.0 - tqultSmoothstep(0.74, 0.86, phase))
		stitchQ = across * along
	}
	stitchMask := math.Max(stitchP, stitchQ)

	// Fine woven satin/nylon micro-weave (strictly periodic in u, v).
	weaveFreq := float64(rep * 28)
	warp := 0.5 + 0.5*math.Sin(2.0*math.Pi*u*weaveFreq)
	weft := 0.5 + 0.5*math.Sin(2.0*math.Pi*v*weaveFreq)
	weave := 0.5*(warp+weft) + 0.25*math.Sin(2.0*math.Pi*(u+v)*weaveFreq*0.5)
	fabricFBM := tqultPeriodicFBM(u, v, rep*4, rep*4, 3, seed^0x3c79ac492ba7b653)

	// Heightfield: puffy pillows, tight seam crease, raised thread beads, micro-weave.
	height := 0.16 + 0.74*pillow - 0.14*seamTrough + 0.09*stitchMask + (weave-0.5)*0.018 + (fabricFBM-0.5)*0.012

	// Albedo: satin sheen on pillow crowns, deeper seam troughs, contrast thread dashes.
	col := tqultLerpRGB(spec.baseColor, spec.crestColor, pillow*0.75)
	col = tqultLerpRGB(col, spec.creaseColor, seamTrough*0.65)
	col = tqultScaleRGB(col, 1.0+cellTone+(weave-0.5)*0.05+(fabricFBM-0.5)*0.08)

	if wear > 0 {
		fuzz := wear * tqultSmoothstep(0.45, 0.9, pillow) * tqultPeriodicFBM(u, v, rep*8, rep*8, 2, seed^0x1c69b3f74ac4ae35)
		col = tqultLerpRGB(col, tqultRGB{0.78, 0.78, 0.80}, fuzz*0.20)
	}
	threadCol := tqultLerpRGB(spec.accentColor, spec.baseColor, wear*0.25)
	col = tqultLerpRGB(col, threadCol, stitchMask*0.92)

	// Roughness: silky satin pillows with matte seams and crisp thread roughness.
	rough := tqultLerp(spec.creaseRough, spec.baseRoughness, pillow)
	rough += (weave - 0.5) * 0.06
	rough += wear * 0.14 * tqultSmoothstep(0.4, 0.9, pillow)
	rough = tqultLerp(rough, 0.68, stitchMask)

	// AO: bright across pillows, dark in stitched troughs, lifted slightly on stitch beads.
	ao := 0.42 + 0.58*math.Pow(pillow, 0.60)
	ao *= 1.0 - 0.48*seamTrough
	ao = tqultLerp(ao, 0.82, stitchMask*0.7)

	return height, rough, ao, col
}

// tqultSampleChannel evaluates vertical ribbed channel-tufted booth / Art-Deco wall padding.
func tqultSampleChannel(u, v float64, rep int, wear float64, seed uint64, spec tqultStyleSpec) (float64, float64, float64, tqultRGB) {
	su := u * float64(rep)
	iu := int(math.Floor(su))
	fu := su - float64(iu)

	ribHash := tqultHash2D(tqultWrapMod(iu, rep), 0, seed^0x7f4a7c159e3779b9)
	ribTone := (tqultHashToFloat(ribHash) - 0.5) * 0.06

	// Plush vertical cylindrical bolster arch.
	arch := math.Pow(tqultClamp01(math.Sin(math.Pi*fu)), 0.54)

	// Deep pinched vertical shadow trough at fu=0 and fu=1.
	edgeU := math.Min(fu, 1.0-fu)
	trough := 1.0 - tqultSmoothstep(0.0, 0.075, edgeU)

	// Subtle twin-needle vertical top-stitching flanking each channel seam.
	const stitchOffset = 0.068
	const stitchHalfW = 0.011
	dStitch := math.Abs(edgeU - stitchOffset)
	stitchMask := 0.0
	if dStitch < stitchHalfW {
		across := math.Cos(0.5 * math.Pi * dStitch / stitchHalfW)
		phase := tqultFrac(v * float64(rep*10))
		along := tqultSmoothstep(0.15, 0.28, phase) * (1.0 - tqultSmoothstep(0.72, 0.85, phase))
		stitchMask = across * along
	}

	// Subtle vertical tension ripples and fine velvet/vinyl micro-grain.
	ripple := tqultPeriodicFBM(u, v, rep*2, rep*3, 3, seed^0x5851f42d4c957f2d)
	fineGrain := tqultPeriodicFBM(u, v, rep*18, rep*18, 2, seed^0x14057b7ef767814f)
	worley := tqultPeriodicWorley(u, v, rep*16, rep*16, seed^0x9e3779b97f4a7c15)

	height := 0.14 + 0.78*arch - 0.14*trough + 0.05*stitchMask
	height += (ripple-0.5)*0.025 + (fineGrain-0.5)*0.016 + (worley-0.5)*0.014

	// Albedo: rich bolster crown sheen, deep shadowed vertical troughs, subtle top-stitching.
	col := tqultLerpRGB(spec.baseColor, spec.crestColor, arch*0.78)
	col = tqultLerpRGB(col, spec.creaseColor, trough*0.80)
	col = tqultScaleRGB(col, 1.0+ribTone+(ripple-0.5)*0.10+(fineGrain-0.5)*0.05)

	if wear > 0 {
		rubNoise := tqultPeriodicFBM(u, v, rep*4, rep*6, 3, seed^0x85ebca6b)
		rub := wear * tqultSmoothstep(0.65, 0.96, arch) * tqultSmoothstep(0.42, 0.82, rubNoise)
		rubCol := tqultRGB{
			r: tqultClamp01(spec.crestColor.r*1.16 + 0.05),
			g: tqultClamp01(spec.crestColor.g*1.14 + 0.05),
			b: tqultClamp01(spec.crestColor.b*1.10 + 0.04),
		}
		col = tqultLerpRGB(col, rubCol, rub*0.48)
	}
	col = tqultLerpRGB(col, spec.accentColor, stitchMask*0.65)

	// Roughness: plush semi-matte bolster ridges, rougher in deep troughs.
	rough := tqultLerp(spec.creaseRough, spec.baseRoughness, arch)
	rough += (fineGrain-0.5)*0.07 + trough*0.14
	rough -= wear * tqultSmoothstep(0.68, 0.96, arch) * 0.09
	rough = tqultLerp(rough, 0.72, stitchMask)

	// AO: bright bolster ridges, deep dark vertical channel troughs.
	ao := 0.28 + 0.72*math.Pow(arch, 0.68)
	ao *= 1.0 - 0.62*trough
	ao = tqultLerp(ao, 0.76, stitchMask*0.5)

	return height, rough, ao, col
}

// --- Periodic seamless noise & math helpers ---

func tqultPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		if fx < 1 {
			fx = 1
		}
		if fy < 1 {
			fy = 1
		}
		sum += amp * tqultPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tqultPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tqultWrapMod(x0, px)
	ix1 := tqultWrapMod(x0+1, px)
	iy0 := tqultWrapMod(y0, py)
	iy1 := tqultWrapMod(y0+1, py)

	v00 := tqultHashToFloat(tqultHash2D(ix0, iy0, seed))
	v10 := tqultHashToFloat(tqultHash2D(ix1, iy0, seed))
	v01 := tqultHashToFloat(tqultHash2D(ix0, iy1, seed))
	v11 := tqultHashToFloat(tqultHash2D(ix1, iy1, seed))

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tqultPeriodicWorley(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	cx := int(math.Floor(x))
	cy := int(math.Floor(y))
	minDist2 := 4.0
	for dy := -1; dy <= 1; dy++ {
		ny := cy + dy
		wy := tqultWrapMod(ny, py)
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			wx := tqultWrapMod(nx, px)
			h := tqultHash2D(wx, wy, seed)
			ox := float64(nx) + 0.15 + 0.70*tqultHashToFloat(h)
			oy := float64(ny) + 0.15 + 0.70*tqultHashToFloat(tqultSplitMix64(h^0xa0761d6478bd642f))
			ddx := x - ox
			ddy := y - oy
			d2 := ddx*ddx + ddy*ddy
			if d2 < minDist2 {
				minDist2 = d2
			}
		}
	}
	return tqultClamp01(math.Sqrt(minDist2))
}

func tqultHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	return tqultSplitMix64(h)
}

func tqultSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tqultHashToFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tqultEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tqultWrapMod(i, n int) int {
	m := i % n
	if m < 0 {
		m += n
	}
	return m
}

func tqultFrac(v float64) float64 {
	return v - math.Floor(v)
}

func tqultClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tqultLerp(a, b, t float64) float64 {
	return a + (b-a)*tqultClamp01(t)
}

func tqultLerpRGB(a, b tqultRGB, t float64) tqultRGB {
	k := tqultClamp01(t)
	return tqultRGB{
		r: a.r + (b.r-a.r)*k,
		g: a.g + (b.g-a.g)*k,
		b: a.b + (b.b-a.b)*k,
	}
}

func tqultScaleRGB(c tqultRGB, s float64) tqultRGB {
	return tqultRGB{
		r: tqultClamp01(c.r * s),
		g: tqultClamp01(c.g * s),
		b: tqultClamp01(c.b * s),
	}
}

func tqultSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tqultClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tqultToByte(v float64) uint8 {
	c := tqultClamp01(v)
	return uint8(math.Round(c * 255.0))
}

func tqultRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tqultMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
