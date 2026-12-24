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
	"strings"
)

const (
	tqltlDefaultSize   = 512
	tqltlMinSize       = 16
	tqltlMaxSize       = 4096
	tqltlDefaultRepeat = 4
	tqltlMinRepeat     = 1
	tqltlMaxRepeat     = 16
	tqltlDefaultStyle  = "chesterfield"
	tqltlDefaultTint   = "oxblood"
	tqltlDefaultWear   = 0.30
	tqltlDefaultSeed   = int64(42)
)

var tqltlStyles = []string{"chesterfield", "sportscar", "gambeson"}
var tqltlTints = []string{"oxblood", "cognac", "espresso", "obsidian", "olive"}

var TexquiltedleatherCommand = &clikit.Command{
	Name:    "texquiltedleather",
	Summary: "Synthesize seamless procedural diamond-tufted Chesterfield, sports-car stitched, and padded gambeson leather PBR textures",
	Define:  tqltlDefine,
}

type tqltlRGB struct {
	r, g, b float64
}

type tqltlPalette struct {
	base     tqltlRGB
	dark     tqltlRGB
	pullup   tqltlRGB
	thread   tqltlRGB
	scuff    tqltlRGB
	hardware tqltlRGB
}

type tqltlOptions struct {
	Size   int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tqltlOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tqltlResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tqltlMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tqltlSample struct {
	albedo    tqltlRGB
	height    float64
	roughness float64
	cavity    float64
}

type tqltlDiamondCoords struct {
	a, b     float64
	ia, ib   int
	fa, fb   float64
	da, db   float64
	va, vb   float64
	rVertex  float64
	theta    float64
	cellHash float64
	vertHash float64
}

func tqltlDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		size      int
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tqltlDefaultStyle, "quilted leather `style` ("+strings.Join(tqltlStyles, ", ")+")")
	fs.IntVar(&size, "size", tqltlDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tqltlMinSize, tqltlMaxSize))
	fs.IntVar(&repeat, "repeat", tqltlDefaultRepeat, fmt.Sprintf("diamond tuft `repeats` per edge (%d..%d)", tqltlMinRepeat, tqltlMaxRepeat))
	fs.StringVar(&tint, "tint", tqltlDefaultTint, "leather dye `tint` ("+strings.Join(tqltlTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tqltlDefaultWear, "patina, scuffing, and crease `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tqltlDefaultSeed, "deterministic integer `seed` for hide grain and variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex quiltedleather takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex quiltedleather requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tqltlIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tqltlStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tqltlIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tqltlTints, ", "), tint)
		}

		if size < tqltlMinSize || size > tqltlMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tqltlMinSize, tqltlMaxSize, size)
		}
		if repeat < tqltlMinRepeat || repeat > tqltlMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tqltlMinRepeat, tqltlMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tqltlOptions{
			Size:   size,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tqltlSynthesize(opts)
		paths := tqltlResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := tqltlWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tqltlResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texquiltedleather"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Size:             opts.Size,
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tqltlIsValidStyle(s string) bool {
	for _, v := range tqltlStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tqltlIsValidTint(t string) bool {
	for _, v := range tqltlTints {
		if t == v {
			return true
		}
	}
	return false
}

func tqltlLookupPalette(tint string) tqltlPalette {
	switch tint {
	case "cognac":
		return tqltlPalette{
			base:     tqltlRGB{0.46, 0.24, 0.11},
			dark:     tqltlRGB{0.19, 0.085, 0.035},
			pullup:   tqltlRGB{0.64, 0.38, 0.19},
			thread:   tqltlRGB{0.84, 0.76, 0.62},
			scuff:    tqltlRGB{0.58, 0.42, 0.28},
			hardware: tqltlRGB{0.62, 0.50, 0.28},
		}
	case "espresso":
		return tqltlPalette{
			base:     tqltlRGB{0.21, 0.13, 0.085},
			dark:     tqltlRGB{0.075, 0.045, 0.03},
			pullup:   tqltlRGB{0.34, 0.22, 0.145},
			thread:   tqltlRGB{0.78, 0.68, 0.52},
			scuff:    tqltlRGB{0.38, 0.28, 0.20},
			hardware: tqltlRGB{0.56, 0.45, 0.27},
		}
	case "obsidian":
		return tqltlPalette{
			base:     tqltlRGB{0.13, 0.135, 0.145},
			dark:     tqltlRGB{0.045, 0.047, 0.052},
			pullup:   tqltlRGB{0.24, 0.25, 0.27},
			thread:   tqltlRGB{0.78, 0.18, 0.15},
			scuff:    tqltlRGB{0.31, 0.30, 0.29},
			hardware: tqltlRGB{0.48, 0.50, 0.54},
		}
	case "olive":
		return tqltlPalette{
			base:     tqltlRGB{0.24, 0.26, 0.17},
			dark:     tqltlRGB{0.09, 0.105, 0.065},
			pullup:   tqltlRGB{0.38, 0.40, 0.27},
			thread:   tqltlRGB{0.76, 0.71, 0.56},
			scuff:    tqltlRGB{0.43, 0.41, 0.31},
			hardware: tqltlRGB{0.54, 0.46, 0.28},
		}
	default: // oxblood
		return tqltlPalette{
			base:     tqltlRGB{0.31, 0.095, 0.085},
			dark:     tqltlRGB{0.11, 0.03, 0.028},
			pullup:   tqltlRGB{0.48, 0.165, 0.135},
			thread:   tqltlRGB{0.82, 0.72, 0.56},
			scuff:    tqltlRGB{0.44, 0.24, 0.19},
			hardware: tqltlRGB{0.60, 0.48, 0.26},
		}
	}
}

func tqltlResolvePaths(outPrefix string) tqltlOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tqltlOutputPaths{
			albedo:    filepath.Join(outPrefix, "albedo.png"),
			normal:    filepath.Join(outPrefix, "normal.png"),
			roughness: filepath.Join(outPrefix, "roughness.png"),
			ao:        filepath.Join(outPrefix, "ao.png"),
			height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tqltlOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tqltlWritePNG(path string, img *image.NRGBA) error {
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

func tqltlSynthesize(opts tqltlOptions) tqltlMaps {
	n := opts.Size
	total := n * n
	rect := image.Rect(0, 0, n, n)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := tqltlLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invN := 1.0 / float64(n)

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			s := tqltlEvalSurface(u, v, opts, pal, seed)

			idx := y*n + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tqltlClamp01(s.albedo.r)
			gC := tqltlClamp01(s.albedo.g)
			bC := tqltlClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tqltlToByte(rC),
				G: tqltlToByte(gC),
				B: tqltlToByte(bC),
				A: 255,
			})

			h8 := tqltlToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tqltlClamp01(s.roughness)
			ro8 := tqltlToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 4.4
	aoStrength := 1.65
	switch opts.Style {
	case "sportscar":
		normalStrength = 3.2
		aoStrength = 1.15
	case "gambeson":
		normalStrength = 3.9
		aoStrength = 1.45
	}

	gradScale := normalStrength * (float64(n) / 256.0)
	if gradScale < 1.1 {
		gradScale = 1.1
	}

	aoR1 := tqltlMaxInt(1, n/48)
	aoR2 := tqltlMaxInt(2, n/18)
	var sumAO float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			hTL := heights[ym*n+xm]
			hT := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hL := heights[y*n+xm]
			hC := heights[idx]
			hR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hB := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScale
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScale

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tqltlToByte(nx*0.5 + 0.5),
				G: tqltlToByte(ny*0.5 + 0.5),
				B: tqltlToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tqltlSampleAO(heights, n, x, y, hC, aoR1)*0.55 +
				tqltlSampleAO(heights, n, x, y, hC, aoR2)*0.45
			aoVal := tqltlClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tqltlToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < n; y++ {
		edgeDiff += math.Abs(albedoLuma[y*n] - albedoLuma[y*n+(n-1)])
	}
	for x := 0; x < n; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(n-1)*n+x])
	}
	edgeDiff /= float64(2 * n)

	invTotal := 1.0 / float64(total)
	return tqltlMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: edgeDiff,
	}
}

func tqltlSampleAO(heights []float64, n, x, y int, centerH float64, r int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-r, 0}, {r, 0}, {0, -r}, {0, r},
		{-r, -r}, {r, -r}, {-r, r}, {r, r},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%n + n) % n
		sy := ((y+off[1])%n + n) % n
		diff := heights[sy*n+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

// tqltlEvalDiamond computes strictly periodic diamond lattice coordinates on
// [0, 1)^2 for integer repeat count. Shifting u or v by 1 shifts (ia, ib) by
// (+/-repeat, +/-repeat), so modulo-repeat cell and vertex hashes tile seamlessly.
func tqltlEvalDiamond(u, v float64, repeat int, seed uint64) tqltlDiamondCoords {
	repF := float64(repeat)
	a := (u + v) * repF
	b := (u - v) * repF

	ia := int(math.Floor(a))
	ib := int(math.Floor(b))
	fa := a - float64(ia)
	fb := b - float64(ib)

	da := math.Min(fa, 1.0-fa)
	db := math.Min(fb, 1.0-fb)

	va := fa
	via := ia
	if fa >= 0.5 {
		va = fa - 1.0
		via = ia + 1
	}
	vb := fb
	vib := ib
	if fb >= 0.5 {
		vb = fb - 1.0
		vib = ib + 1
	}

	rVertex := math.Hypot(va, vb)
	theta := math.Atan2(vb, va)

	cia := tqltlMod(ia, repeat)
	cib := tqltlMod(ib, repeat)
	wvia := tqltlMod(via, repeat)
	wvib := tqltlMod(vib, repeat)

	return tqltlDiamondCoords{
		a:        a,
		b:        b,
		ia:       cia,
		ib:       cib,
		fa:       fa,
		fb:       fb,
		da:       da,
		db:       db,
		va:       va,
		vb:       vb,
		rVertex:  rVertex,
		theta:    theta,
		cellHash: tqltlHash2D(cia, cib, seed+17),
		vertHash: tqltlHash2D(wvia, wvib, seed+31),
	}
}

func tqltlEvalSurface(u, v float64, opts tqltlOptions, pal tqltlPalette, seed uint64) tqltlSample {
	switch opts.Style {
	case "sportscar":
		return tqltlEvalSportsCar(u, v, opts, pal, seed)
	case "gambeson":
		return tqltlEvalGambeson(u, v, opts, pal, seed)
	default:
		return tqltlEvalChesterfield(u, v, opts, pal, seed)
	}
}

// tqltlLeatherGrain evaluates periodic full-grain leather dermis: polygonal
// pebble islands separated by fine pore crevices, plus low-frequency hide tone.
func tqltlLeatherGrain(u, v float64, scale int, seed uint64) (pebble, pore, hideTone float64) {
	f1, f2, cellRand := tqltlVoronoi(u, v, scale, scale, 0.86, seed+101)
	edge := tqltlSmoothstep(0.02, 0.16, f2-f1)
	dome := tqltlClamp01(1.0 - f1*f1*1.45)
	pebble = edge*(0.65+0.35*dome) + (cellRand-0.5)*0.08
	pore = 1.0 - edge
	hideTone = tqltlFBM(u, v, tqltlMaxInt(2, scale/8), tqltlMaxInt(2, scale/8), 4, seed+211)
	return tqltlClamp01(pebble), tqltlClamp01(pore), hideTone
}

// tqltlEvalChesterfield models Victorian Chesterfield button-tufted leather:
// plush pillowed diamond cushions, deep folded pleat creases connecting
// recessed leather-covered buttons, radial tension wrinkles, and antique pull-up patina.
func tqltlEvalChesterfield(u, v float64, opts tqltlOptions, pal tqltlPalette, seed uint64) tqltlSample {
	d := tqltlEvalDiamond(u, v, opts.Repeat, seed)
	grainScale := opts.Repeat * 14
	pebble, pore, hideTone := tqltlLeatherGrain(u, v, grainScale, seed+401)
	fineNoise := tqltlFBM(u, v, opts.Repeat*6, opts.Repeat*6, 4, seed+509)
	wearNoise := tqltlFBM(u, v, opts.Repeat*3, opts.Repeat*3, 4, seed+613)

	// Deep plush diamond pillow profile peaking at (fa, fb) = (0.5, 0.5).
	pillowA := math.Sin(math.Pi * d.fa)
	pillowB := math.Sin(math.Pi * d.fb)
	pillow := math.Pow(tqltlClamp01(pillowA*pillowB), 0.56)

	// Folded leather pleat channels along the 4 diagonal edges connecting buttons.
	creaseDist := math.Min(d.da, d.db)
	pleatGroove := 1.0 - tqltlSmoothstep(0.0, 0.125, creaseDist)
	pleatLip := tqltlSmoothstep(0.03, 0.11, creaseDist) * (1.0 - tqltlSmoothstep(0.11, 0.24, creaseDist))

	// Deep circular tuft socket around each diamond vertex.
	socket := 1.0 - tqltlSmoothstep(0.075, 0.26, d.rVertex)
	socketBowl := math.Pow(socket, 1.35)

	// Radial tension folds pinching inward toward the button.
	radialFreq := 8.0
	radialWave := 0.5 + 0.5*math.Sin(d.theta*radialFreq+d.vertHash*math.Pi*2.0)
	radialMask := tqltlSmoothstep(0.09, 0.16, d.rVertex) * (1.0 - tqltlSmoothstep(0.22, 0.44, d.rVertex))
	tensionWrinkles := (radialWave - 0.5) * radialMask * 0.065

	// Recessed leather-covered tuft button centered at each vertex.
	buttonR := 0.105
	buttonMask := 1.0 - tqltlSmoothstep(buttonR-0.012, buttonR+0.008, d.rVertex)
	buttonNormR := tqltlClamp01(d.rVertex / buttonR)
	buttonDome := math.Sqrt(math.Max(0.0, 1.0-buttonNormR*buttonNormR*0.85))
	buttonCollar := tqltlSmoothstep(buttonR-0.015, buttonR+0.012, d.rVertex) *
		(1.0 - tqltlSmoothstep(buttonR+0.012, buttonR+0.055, d.rVertex))

	// Assemble cushion height with recessed button sitting inside the tuft dimple.
	cushionH := 0.20 + pillow*0.64 + pleatLip*0.045 - pleatGroove*0.20 - socketBowl*0.28 + tensionWrinkles
	cushionH += (pebble - 0.5) * 0.032
	cushionH += (d.cellHash - 0.5) * 0.025

	buttonH := 0.22 + buttonDome*0.27 + (pebble-0.5)*0.018
	h := tqltlMix(cushionH, buttonH, buttonMask)
	h -= buttonCollar * 0.11
	h = tqltlClamp01(h)

	// Cavity map drives dark crevices in pleats, tuft sockets, and around buttons.
	cavity := tqltlClamp01(pleatGroove*0.72 + socketBowl*0.88*(1.0-buttonMask) + buttonCollar*0.95 + pore*0.18)

	// Pull-up leather color: warm lighter crown where stretched, deep oxblood/dark in creases.
	crownFactor := tqltlSmoothstep(0.45, 0.88, pillow) * (1.0 - buttonMask)
	col := tqltlMixRGB(pal.dark, pal.base, tqltlClamp01(0.28+pillow*0.72))
	col = tqltlMixRGB(col, pal.pullup, crownFactor*(0.24+0.34*opts.Wear))
	col = tqltlMixRGB(col, pal.dark, pleatGroove*0.68+buttonCollar*0.78)
	col = tqltlScaleRGB(col, 0.92+0.14*hideTone+0.05*(pebble-0.5))

	// Button leather slightly richer with subtle rim highlight.
	btnCol := tqltlMixRGB(pal.dark, pal.base, 0.35+0.60*buttonDome)
	btnCol = tqltlMixRGB(btnCol, pal.pullup, buttonDome*buttonDome*0.25)
	col = tqltlMixRGB(col, btnCol, buttonMask)

	// Antique wear: subtle micro-crackle patina and crown scuffing.
	crackle := tqltlSmoothstep(0.56, 0.78, wearNoise*0.65+fineNoise*0.35) * opts.Wear
	col = tqltlMixRGB(col, pal.scuff, crackle*crownFactor*0.32)
	col = tqltlMixRGB(col, pal.dark, crackle*pleatGroove*0.35)

	// Roughness: polished waxed crowns, rougher pores, creases, and worn scuffs.
	rough := 0.31 + (1.0-crownFactor)*0.16 + pore*0.16 + pleatGroove*0.20 + buttonCollar*0.22
	rough += (fineNoise - 0.5) * 0.06
	rough += opts.Wear * (0.08 + 0.14*crackle)
	rough = tqltlMix(rough, 0.28+pore*0.10+opts.Wear*0.08, buttonMask)

	return tqltlSample{
		albedo:    col,
		height:    h,
		roughness: tqltlClamp01(rough),
		cavity:    cavity,
	}
}

// tqltlEvalSportsCar models luxury automotive diamond-stitched Nappa seat leather:
// taut flatter-crowned quilted panels, crisp bevelled stitch channels with
// contrast saddle-stitching dashes, and micro-perforated ventilation holes inside each diamond.
func tqltlEvalSportsCar(u, v float64, opts tqltlOptions, pal tqltlPalette, seed uint64) tqltlSample {
	d := tqltlEvalDiamond(u, v, opts.Repeat, seed)
	grainScale := opts.Repeat * 18
	pebble, pore, hideTone := tqltlLeatherGrain(u, v, grainScale, seed+701)
	wearNoise := tqltlFBM(u, v, opts.Repeat*4, opts.Repeat*4, 4, seed+809)

	// Taut automotive cushion: flatter crown with crisp bevel into stitch seams.
	bevelA := tqltlSmoothstep(0.015, 0.14, d.da)
	bevelB := tqltlSmoothstep(0.015, 0.14, d.db)
	tautCrown := bevelA * bevelB
	gentleDome := math.Pow(tqltlClamp01(math.Sin(math.Pi*d.fa)*math.Sin(math.Pi*d.fb)), 0.30)

	// Crisp narrow seam trench along both diamond diagonals.
	seamDist := math.Min(d.da, d.db)
	seamGroove := 1.0 - tqltlSmoothstep(0.0, 0.055, seamDist)

	// Contrast saddle-stitching dashes running along both diamond edges.
	stitchCount := 9.0
	stitchA, needleA := tqltlEvalStitchLine(d.da, d.b, stitchCount, 0.014, 0.024)
	stitchB, needleB := tqltlEvalStitchLine(d.db, d.a, stitchCount, 0.014, 0.024)
	stitchMask := math.Max(stitchA, stitchB)
	needleMask := math.Max(needleA, needleB) * (1.0 - stitchMask)

	// Micro-perforation ventilation grid masked strictly inside each diamond interior.
	perfRegion := tqltlSmoothstep(0.16, 0.24, d.da) * tqltlSmoothstep(0.16, 0.24, d.db)
	perfFreq := float64(opts.Repeat * 8)
	pu := tqltlFract(u*perfFreq) - 0.5
	pv := tqltlFract(v*perfFreq) - 0.5
	perfDist := math.Hypot(pu, pv)
	perfHole := (1.0 - tqltlSmoothstep(0.16, 0.25, perfDist)) * perfRegion

	// Height synthesis.
	h := 0.42 + tautCrown*0.26 + gentleDome*0.18 - seamGroove*0.26
	h += (pebble - 0.5) * 0.020
	h -= perfHole * 0.24
	h -= needleMask * 0.15
	h = tqltlMix(h, 0.60, stitchMask)
	h = tqltlClamp01(h)

	cavity := tqltlClamp01(seamGroove*0.62*(1.0-stitchMask) + perfHole*0.92 + needleMask*0.75 + pore*0.12)

	// Clean automotive Nappa leather albedo with contrast thread and dark perforations.
	col := tqltlMixRGB(pal.dark, pal.base, 0.52+0.48*tautCrown)
	col = tqltlMixRGB(col, pal.pullup, gentleDome*0.18)
	col = tqltlScaleRGB(col, 0.95+0.09*hideTone+0.03*(pebble-0.5))
	col = tqltlMixRGB(col, pal.dark, seamGroove*0.52+needleMask*0.72)
	col = tqltlMixRGB(col, tqltlRGB{0.025, 0.025, 0.028}, perfHole*0.88)

	// Bolster wear: subtle seat-creasing and light scuff haze.
	bolsterWear := tqltlSmoothstep(0.50, 0.80, wearNoise) * opts.Wear
	col = tqltlMixRGB(col, pal.scuff, bolsterWear*tautCrown*0.26)

	// Contrast saddle-stitch thread.
	col = tqltlMixRGB(col, pal.thread, stitchMask*0.92)

	// Roughness: smooth semi-matte Nappa, matte woven thread, dark rough perforations.
	rough := 0.36 + (1.0-tautCrown)*0.12 + pore*0.10 + seamGroove*0.18
	rough += opts.Wear * (0.09 + 0.12*bolsterWear)
	rough = tqltlMix(rough, 0.72, stitchMask)
	rough = tqltlMix(rough, 0.85, perfHole)

	return tqltlSample{
		albedo:    col,
		height:    h,
		roughness: tqltlClamp01(rough),
		cavity:    cavity,
	}
}

// tqltlEvalGambeson models medieval padded gambeson leather armor:
// thick hand-stuffed organic diamond pads, coarse waxed-linen quilting stitches,
// metallic reinforcement rivets at diamond corners, and rugged battle-scuffed hide.
func tqltlEvalGambeson(u, v float64, opts tqltlOptions, pal tqltlPalette, seed uint64) tqltlSample {
	d := tqltlEvalDiamond(u, v, opts.Repeat, seed)
	grainScale := opts.Repeat * 12
	pebble, pore, hideTone := tqltlLeatherGrain(u, v, grainScale, seed+907)
	lumpNoise := tqltlFBM(u, v, opts.Repeat*2, opts.Repeat*2, 4, seed+1009)
	scuffNoise := tqltlFBM(u, v, opts.Repeat*5, opts.Repeat*5, 4, seed+1103)
	scratchNoise := tqltlFBM(u+v, u-v, opts.Repeat*6, opts.Repeat*2, 3, seed+1217)

	// Hand-stuffed thick armor batting: plump diamond with organic lumpiness.
	pillow := math.Pow(tqltlClamp01(math.Sin(math.Pi*d.fa)*math.Sin(math.Pi*d.fb)), 0.48)
	lump := (lumpNoise - 0.5) * 0.11

	// Recessed hand-quilted seam channel along diamond edges.
	seamDist := math.Min(d.da, d.db)
	quiltGroove := 1.0 - tqltlSmoothstep(0.0, 0.095, seamDist)

	// Coarse waxed-linen running stitch along quilted channels.
	stitchA, holeA := tqltlEvalStitchLine(d.da, d.b, 5.0, 0.022, 0.036)
	stitchB, holeB := tqltlEvalStitchLine(d.db, d.a, 5.0, 0.022, 0.036)
	stitchMask := math.Max(stitchA, stitchB)
	holeMask := math.Max(holeA, holeB) * (1.0 - stitchMask)

	// Forged brass/iron reinforcement rivet at each diamond vertex.
	rivetR := 0.082
	washerR := 0.125
	rivetMask := 1.0 - tqltlSmoothstep(rivetR-0.010, rivetR+0.008, d.rVertex)
	rivetNorm := tqltlClamp01(d.rVertex / rivetR)
	rivetCap := math.Sqrt(math.Max(0.0, 1.0-rivetNorm*rivetNorm*0.72))
	washerIndent := tqltlSmoothstep(rivetR, rivetR+0.012, d.rVertex) *
		(1.0 - tqltlSmoothstep(washerR-0.015, washerR+0.025, d.rVertex))

	// Height synthesis.
	h := 0.30 + pillow*0.52 + lump - quiltGroove*0.24
	h += (pebble - 0.5) * 0.042
	h += (d.cellHash - 0.5) * 0.035
	h -= holeMask * 0.14
	h -= washerIndent * 0.13
	h = tqltlMix(h, 0.50, stitchMask*(1.0-rivetMask))
	h = tqltlMix(h, 0.54+rivetCap*0.22, rivetMask)

	// Battle scratches carve shallow lines into the hide when wear > 0.
	scratch := tqltlSmoothstep(0.68, 0.84, scratchNoise) * opts.Wear * (1.0 - rivetMask)
	h -= scratch * 0.055
	h = tqltlClamp01(h)

	cavity := tqltlClamp01(quiltGroove*0.72*(1.0-rivetMask) + washerIndent*0.82 + holeMask*0.70 + pore*0.24)

	// Rugged vegetable-tanned leather with oil/grime darkening in channels and scuffs on crowns.
	col := tqltlMixRGB(pal.dark, pal.base, 0.36+0.64*pillow)
	col = tqltlMixRGB(col, pal.pullup, pillow*pillow*(0.16+0.18*opts.Wear))
	col = tqltlScaleRGB(col, 0.88+0.20*hideTone+0.06*(pebble-0.5))
	col = tqltlMixRGB(col, pal.dark, quiltGroove*0.64+washerIndent*0.72)

	// Scuffs and battle scratches lighten raw abraded leather fibers.
	scuffMask := tqltlSmoothstep(0.48, 0.78, scuffNoise) * opts.Wear * pillow
	col = tqltlMixRGB(col, pal.scuff, tqltlClamp01(scuffMask*0.42+scratch*0.52))

	// Waxed linen thread (earthy, slightly darkened by wear).
	linenCol := tqltlMixRGB(pal.thread, pal.dark, 0.22+0.25*opts.Wear)
	col = tqltlMixRGB(col, linenCol, stitchMask*(1.0-rivetMask)*0.88)

	// Oxidized rivet hardware at intersections.
	rivetCol := tqltlMixRGB(pal.dark, pal.hardware, 0.45+0.55*rivetCap)
	rivetCol = tqltlMixRGB(rivetCol, pal.dark, opts.Wear*0.32*(1.0-rivetCap))
	col = tqltlMixRGB(col, rivetCol, rivetMask)

	// Roughness: rugged matte hide, coarse linen thread, satin-worn metal rivets.
	rough := 0.56 + (1.0-pillow)*0.16 + pore*0.14 + quiltGroove*0.14
	rough += opts.Wear * (0.10 + 0.14*scuffMask + 0.10*scratch)
	rough = tqltlMix(rough, 0.80, stitchMask*(1.0-rivetMask))
	rough = tqltlMix(rough, 0.34+opts.Wear*0.16*(1.0-rivetCap), rivetMask)

	return tqltlSample{
		albedo:    col,
		height:    h,
		roughness: tqltlClamp01(rough),
		cavity:    cavity,
	}
}

// tqltlEvalStitchLine returns (threadMask, needleHoleMask) for a periodic dashed
// stitch line running along coordinate alongCoord at perpendicular distance perpDist.
func tqltlEvalStitchLine(perpDist, alongCoord, stitchesPerCell, halfWidth, gapRadius float64) (thread, hole float64) {
	u := tqltlFract(alongCoord * stitchesPerCell)
	// Thread lozenge occupies [0.14, 0.86] of each stitch cycle; needle holes sit at 0.0 / 1.0.
	alongThread := tqltlSmoothstep(0.10, 0.22, u) * (1.0 - tqltlSmoothstep(0.78, 0.90, u))
	acrossThread := 1.0 - tqltlSmoothstep(halfWidth*0.45, halfWidth, perpDist)
	thread = alongThread * acrossThread

	dEnd := math.Min(u, 1.0-u) / stitchesPerCell
	needleDist := math.Hypot(perpDist, dEnd)
	hole = 1.0 - tqltlSmoothstep(gapRadius*0.35, gapRadius, needleDist)
	return thread, hole
}

func tqltlVoronoi(u, v float64, periodX, periodY int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	px := u * float64(periodX)
	py := v * float64(periodY)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := tqltlMod(ix+dx, periodX)
			cy := tqltlMod(iy+dy, periodY)
			rx := tqltlHash2D(cx, cy, seed)
			ry := tqltlHash2D(cx, cy, seed+7919)
			ox := float64(dx) + 0.5 + (rx-0.5)*jitter
			oy := float64(dy) + 0.5 + (ry-0.5)*jitter
			ddx := ox - fx
			ddy := oy - fy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)
			if dist < f1 {
				f2 = f1
				f1 = dist
				cellRand = tqltlHash2D(cx, cy, seed+15485863)
			} else if dist < f2 {
				f2 = dist
			}
		}
	}
	return f1, f2, cellRand
}

func tqltlFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	px := periodX
	py := periodY
	for i := 0; i < octaves; i++ {
		sum += amp * tqltlValueNoise(u, v, px, py, seed+uint64(i)*104729)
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

func tqltlValueNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	px := u * float64(periodX)
	py := v * float64(periodY)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := tqltlMod(ix, periodX)
	x1 := tqltlMod(ix+1, periodX)
	y0 := tqltlMod(iy, periodY)
	y1 := tqltlMod(iy+1, periodY)

	v00 := tqltlHash2D(x0, y0, seed)
	v10 := tqltlHash2D(x1, y0, seed)
	v01 := tqltlHash2D(x0, y1, seed)
	v11 := tqltlHash2D(x1, y1, seed)

	a := v00 + (v10-v00)*sx
	b := v01 + (v11-v01)*sx
	return a + (b-a)*sy
}

func tqltlHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9e3779b185ebca87 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ seed
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h&0x00ffffff) / float64(0x01000000)
}

func tqltlMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tqltlFract(x float64) float64 {
	return x - math.Floor(x)
}

func tqltlClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tqltlMix(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tqltlMixRGB(a, b tqltlRGB, t float64) tqltlRGB {
	t = tqltlClamp01(t)
	return tqltlRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tqltlScaleRGB(c tqltlRGB, s float64) tqltlRGB {
	return tqltlRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tqltlSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tqltlClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tqltlToByte(x float64) uint8 {
	v := math.Round(tqltlClamp01(x) * 255.0)
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

func tqltlMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
