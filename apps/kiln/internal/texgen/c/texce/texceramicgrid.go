package texce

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
	tcrmgxDefaultSize   = 512
	tcrmgxMinSize       = 16
	tcrmgxMaxSize       = 4096
	tcrmgxDefaultRepeat = 4
	tcrmgxMinRepeat     = 1
	tcrmgxMaxRepeat     = 16
	tcrmgxDefaultStyle  = "subway"
	tcrmgxDefaultTint   = "auto"
	tcrmgxDefaultWear   = 0.35
	tcrmgxDefaultSeed   = int64(42)
)

var tcrmgxStyles = []string{"subway", "pool", "clinical"}
var tcrmgxTints = []string{"auto", "white", "turquoise", "mint", "cobalt", "ivory", "sage"}

var TexceramicgridCommand = &clikit.Command{
	Name:    "texceramicgrid",
	Summary: "Synthesize seamless procedural glazed subway brick, swimming-pool mosaic, and grimy clinical ceramic grid tile PBR textures",
	Define:  tcrmgxDefine,
}

type tcrmgxRGB struct {
	r, g, b float64
}

type tcrmgxPalette struct {
	glaze      tcrmgxRGB
	glazeAlt   tcrmgxRGB
	glazeEdge  tcrmgxRGB
	grout      tcrmgxRGB
	groutMold  tcrmgxRGB
	grime      tcrmgxRGB
	rust       tcrmgxRGB
	bisque     tcrmgxRGB
	limescale  tcrmgxRGB
	crackColor tcrmgxRGB
}

type tcrmgxOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrmgxOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tcrmgxResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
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

type tcrmgxMaps struct {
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

type tcrmgxSample struct {
	albedo    tcrmgxRGB
	height    float64
	roughness float64
	cavity    float64
}

func tcrmgxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for 5-map PBR PNG set (required)")
	fs.StringVar(&style, "style", tcrmgxDefaultStyle, "ceramic tile grid `style` ("+strings.Join(tcrmgxStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcrmgxDefaultSize, tcrmgxMinSize, tcrmgxMaxSize)
	fs.IntVar(&repeat, "repeat", tcrmgxDefaultRepeat, fmt.Sprintf("tile grid `repeats` per edge (%d..%d)", tcrmgxMinRepeat, tcrmgxMaxRepeat))
	fs.StringVar(&tint, "tint", tcrmgxDefaultTint, "ceramic glaze `tint` ("+strings.Join(tcrmgxTints, ", ")+" or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tcrmgxDefaultWear, "grime, cracked glaze, chipped edges, and grout mildew `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tcrmgxDefaultSeed, "deterministic integer `seed` for tile, crack, and grime variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex ceramicgrid takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex ceramicgrid requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tcrmgxIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcrmgxStyles, ", "), style)
		}

		tintNorm, _, err := tcrmgxParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcrmgxMinRepeat || repeat > tcrmgxMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrmgxMinRepeat, tcrmgxMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tcrmgxOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tintNorm,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tcrmgxSynthesize(opts)
		paths := tcrmgxResolvePaths(outPrefix)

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
			if err := tcrmgxWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcrmgxResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texceramicgrid"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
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
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrmgxIsValidStyle(s string) bool {
	for _, v := range tcrmgxStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tcrmgxParseTint(raw string) (string, tcrmgxRGB, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		t = tcrmgxDefaultTint
	}
	switch t {
	case "auto":
		return "auto", tcrmgxRGB{}, nil
	case "white":
		return "white", tcrmgxRGB{0.93, 0.94, 0.93}, nil
	case "turquoise":
		return "turquoise", tcrmgxRGB{0.16, 0.71, 0.76}, nil
	case "mint":
		return "mint", tcrmgxRGB{0.73, 0.82, 0.77}, nil
	case "cobalt":
		return "cobalt", tcrmgxRGB{0.17, 0.42, 0.72}, nil
	case "ivory":
		return "ivory", tcrmgxRGB{0.91, 0.89, 0.81}, nil
	case "sage":
		return "sage", tcrmgxRGB{0.58, 0.69, 0.62}, nil
	}
	if strings.HasPrefix(t, "#") && len(t) == 7 {
		v, err := strconv.ParseUint(t[1:], 16, 32)
		if err != nil {
			return "", tcrmgxRGB{}, fmt.Errorf("invalid hex color %q", raw)
		}
		r := float64((v>>16)&0xff) / 255.0
		g := float64((v>>8)&0xff) / 255.0
		b := float64(v&0xff) / 255.0
		return t, tcrmgxRGB{r, g, b}, nil
	}
	return "", tcrmgxRGB{}, fmt.Errorf("must be one of %s or #RRGGBB, got %q", strings.Join(tcrmgxTints, ", "), raw)
}

func tcrmgxLookupPalette(style, tint string) tcrmgxPalette {
	normTint, customRGB, err := tcrmgxParseTint(tint)
	if err != nil {
		normTint = "auto"
	}

	var base tcrmgxRGB
	if normTint == "auto" {
		switch style {
		case "pool":
			base = tcrmgxRGB{0.14, 0.69, 0.75}
		case "clinical":
			base = tcrmgxRGB{0.78, 0.83, 0.79}
		default: // subway
			base = tcrmgxRGB{0.93, 0.94, 0.93}
		}
	} else {
		base = customRGB
	}

	switch style {
	case "pool":
		// Vitreous pool mosaic has rich cyan-blue edge pooling and bright waterproof grout.
		return tcrmgxPalette{
			glaze:      base,
			glazeAlt:   tcrmgxRGB{tcrmgxClamp01(base.r*0.76 + 0.02), tcrmgxClamp01(base.g*1.06 + 0.04), tcrmgxClamp01(base.b*1.08 + 0.05)},
			glazeEdge:  tcrmgxRGB{tcrmgxClamp01(base.r * 0.68), tcrmgxClamp01(base.g * 0.80), tcrmgxClamp01(base.b * 0.88)},
			grout:      tcrmgxRGB{0.83, 0.86, 0.87},
			groutMold:  tcrmgxRGB{0.20, 0.34, 0.28},
			grime:      tcrmgxRGB{0.34, 0.45, 0.41},
			rust:       tcrmgxRGB{0.44, 0.27, 0.16},
			bisque:     tcrmgxRGB{0.78, 0.74, 0.68},
			limescale:  tcrmgxRGB{0.92, 0.93, 0.90},
			crackColor: tcrmgxRGB{0.16, 0.28, 0.30},
		}
	case "clinical":
		// Abandoned hospital clinical wall tiles with yellow-gray mortar, mildew, and rust drips.
		return tcrmgxPalette{
			glaze:      base,
			glazeAlt:   tcrmgxRGB{tcrmgxClamp01(base.r*0.95 + 0.02), tcrmgxClamp01(base.g * 0.93), tcrmgxClamp01(base.b * 0.88)},
			glazeEdge:  tcrmgxRGB{tcrmgxClamp01(base.r * 0.85), tcrmgxClamp01(base.g * 0.86), tcrmgxClamp01(base.b * 0.82)},
			grout:      tcrmgxRGB{0.56, 0.55, 0.49},
			groutMold:  tcrmgxRGB{0.16, 0.17, 0.13},
			grime:      tcrmgxRGB{0.32, 0.31, 0.23},
			rust:       tcrmgxRGB{0.44, 0.22, 0.11},
			bisque:     tcrmgxRGB{0.66, 0.56, 0.46},
			limescale:  tcrmgxRGB{0.76, 0.77, 0.72},
			crackColor: tcrmgxRGB{0.22, 0.20, 0.17},
		}
	default: // subway
		// Classic glossy beveled subway brick tile with pale cement grout and soot grime.
		return tcrmgxPalette{
			glaze:      base,
			glazeAlt:   tcrmgxRGB{tcrmgxClamp01(base.r * 0.98), tcrmgxClamp01(base.g * 0.98), tcrmgxClamp01(base.b * 0.96)},
			glazeEdge:  tcrmgxRGB{tcrmgxClamp01(base.r * 0.91), tcrmgxClamp01(base.g * 0.92), tcrmgxClamp01(base.b * 0.93)},
			grout:      tcrmgxRGB{0.68, 0.69, 0.67},
			groutMold:  tcrmgxRGB{0.23, 0.24, 0.22},
			grime:      tcrmgxRGB{0.34, 0.33, 0.29},
			rust:       tcrmgxRGB{0.45, 0.26, 0.15},
			bisque:     tcrmgxRGB{0.77, 0.72, 0.65},
			limescale:  tcrmgxRGB{0.89, 0.89, 0.86},
			crackColor: tcrmgxRGB{0.30, 0.30, 0.28},
		}
	}
}

func tcrmgxResolvePaths(outPrefix string) tcrmgxOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcrmgxOutputPaths{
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
	return tcrmgxOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcrmgxWritePNG(path string, img *image.NRGBA) error {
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

func tcrmgxSynthesize(opts tcrmgxOptions) tcrmgxMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	rect := image.Rect(0, 0, w, h)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	pal := tcrmgxLookupPalette(opts.Style, opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tcrmgxEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tcrmgxClamp01(s.albedo.r)
			gC := tcrmgxClamp01(s.albedo.g)
			bC := tcrmgxClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrmgxToByte(rC),
				G: tcrmgxToByte(gC),
				B: tcrmgxToByte(bC),
				A: 255,
			})

			h8 := tcrmgxToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tcrmgxClamp01(s.roughness)
			ro8 := tcrmgxToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.4
	aoStrength := 1.25
	switch opts.Style {
	case "pool":
		normalStrength = 3.8
		aoStrength = 1.35
	case "clinical":
		normalStrength = 3.2
		aoStrength = 1.45
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.1)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.1)

	aoR1 := tcrmgxMaxInt(1, min(w, h)/64)
	aoR2 := tcrmgxMaxInt(2, min(w, h)/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrmgxToByte(nx*0.5 + 0.5),
				G: tcrmgxToByte(ny*0.5 + 0.5),
				B: tcrmgxToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tcrmgxSampleAO(heights, w, h, x, y, hC, aoR1)*0.6 +
				tcrmgxSampleAO(heights, w, h, x, y, hC, aoR2)*0.4
			aoVal := tcrmgxClamp01(1.0 - occ*aoStrength - cavities[idx]*0.55)
			ao8 := tcrmgxToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < h; y++ {
		edgeDiff += math.Abs(albedoLuma[y*w] - albedoLuma[y*w+(w-1)])
	}
	for x := 0; x < w; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(h-1)*w+x])
	}
	edgeDiff /= float64(w + h)

	invTotal := 1.0 / float64(total)
	return tcrmgxMaps{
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

func tcrmgxSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-r, 0}, {r, 0}, {0, -r}, {0, r},
		{-r, -r}, {r, -r}, {-r, r}, {r, r},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%w + w) % w
		sy := ((y+off[1])%h + h) % h
		diff := heights[sy*w+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

func tcrmgxEvalSurface(u, v float64, opts tcrmgxOptions, pal tcrmgxPalette, seed uint64) tcrmgxSample {
	// Strictly wrap UV into [0, 1) so every downstream coordinate is periodic modulo 1.
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	switch opts.Style {
	case "pool":
		return tcrmgxEvalPool(u, v, opts, pal, seed)
	case "clinical":
		return tcrmgxEvalClinical(u, v, opts, pal, seed)
	default:
		return tcrmgxEvalSubway(u, v, opts, pal, seed)
	}
}

// tcrmgxEvalSubway models classic glossy white beveled 2:1 running-bond subway
// station brick tiles with recessed sanded mortar grout, subtle kiln glaze
// waviness, edge chips, hairline crazing, and damp transit-tunnel grime.
func tcrmgxEvalSubway(u, v float64, opts tcrmgxOptions, pal tcrmgxPalette, seed uint64) tcrmgxSample {
	cols := opts.Repeat
	rows := opts.Repeat * 2

	gy := v * float64(rows)
	rowIdx := ((int(math.Floor(gy)) % rows) + rows) % rows
	fy := gy - math.Floor(gy)

	// Classic running bond: odd rows offset by half a brick width.
	rowShift := 0.0
	if rowIdx%2 == 1 {
		rowShift = 0.5
	}
	gx := u*float64(cols) + rowShift
	colIdx := ((int(math.Floor(gx)) % cols) + cols) % cols
	fx := gx - math.Floor(gx)

	// Per-tile deterministic hashes.
	tHashA := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x1011)
	tHashB := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x2022)
	tHashC := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x3033)
	tHashD := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x4044)

	// Equal-thickness grout joints in physical UV space (brick is 2:1, so X margin is half Y margin).
	groutY := 0.055
	groutX := groutY * 0.5
	bevelY := 0.145
	bevelX := bevelY * 0.5

	// Distance inward from nearest brick boundary, normalized to Y-units for uniform bevels.
	dxEdge := math.Min(fx, 1.0-fx) * 2.0
	dyEdge := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(dxEdge, dyEdge)

	// Subtle grout width wobble from mortar tooling.
	groutWobble := (tcrmgxFBM(u, v, cols*4, rows*4, 2, seed+19) - 0.5) * 0.012
	groutEdge := groutY + groutWobble

	// Smooth tile body mask (0 in grout, 1 on glazed tile).
	tileMask := tcrmgxSmoothstep(groutEdge-0.010, groutEdge+0.012, edgeDist)

	// Classic architectural subway bevel: crisp sloped chamfer rising to a subtly domed glossy plateau.
	bevelT := tcrmgxClamp01((edgeDist - groutEdge) / (bevelY - groutEdge))
	bevelProfile := math.Pow(tcrmgxSmoothstep(0.0, 1.0, bevelT), 0.72)
	// Slight corner miter rounding where horizontal and vertical bevels meet.
	bevelShoulder := tcrmgxSmoothstep(0.0, 0.25, bevelT) * (1.0 - tcrmgxSmoothstep(0.75, 1.0, bevelT))

	// Subtle kiln-fired glaze waviness and per-tile seating height/tilt variation.
	glazeWave := (tcrmgxFBM(u, v, cols*3, rows*3, 3, seed+71) - 0.5) * 0.022
	tileHeightJitter := (tHashA - 0.5) * 0.030
	tileTilt := ((fx-0.5)*(tHashB-0.5) + (fy-0.5)*(tHashC-0.5)) * 0.024
	faceDome := (1.0 - ((fx-0.5)*(fx-0.5)*1.4 + (fy-0.5)*(fy-0.5)*0.9)) * 0.025

	// Recessed concave mortar grout with fine sand grain.
	sandGrain := tcrmgxFBM(u, v, cols*12, rows*12, 3, seed+137)
	groutProfile := 0.15 + 0.06*(1.0-tcrmgxClamp01(edgeDist/groutEdge)) + (sandGrain-0.5)*0.055

	tileHeight := 0.62 + 0.25*bevelProfile + faceDome + glazeWave + tileHeightJitter + tileTilt

	// Glaze crazing (fine porcelain hairline cracks confined to individual tiles).
	crazeMask := tcrmgxEvalGlazeCracks(u, v, cols*3, rows*3, opts.Wear, tHashD, 0.35, seed+211) * tileMask

	// Occasional edge micro-chips along the bevel shoulder at higher wear.
	chipNoise := tcrmgxFBM(u, v, cols*8, rows*8, 3, seed+277)
	chipZone := bevelShoulder * tcrmgxSmoothstep(0.55, 0.92, chipNoise)
	chipMask := tcrmgxWearMask(chipZone*0.95+tHashC*0.20, opts.Wear) * tileMask * 0.85

	height := tcrmgxLerp(groutProfile, tileHeight, tileMask)
	height -= crazeMask * 0.045
	height -= chipMask * 0.14
	height = tcrmgxClamp01(height)

	// Tile glaze albedo with subtle kiln batch variation and bevel highlight/edge pooling.
	tileCol := tcrmgxMixRGB(pal.glaze, pal.glazeAlt, tHashA*0.65)
	tileCol = tcrmgxMixRGB(tileCol, pal.glazeEdge, bevelShoulder*0.42)
	// Slight warm/cool firing shift per brick.
	warmShift := (tHashB - 0.5) * 0.028
	tileCol.r = tcrmgxClamp01(tileCol.r + warmShift)
	tileCol.b = tcrmgxClamp01(tileCol.b - warmShift*0.8)

	// Grout color with damp mildew & subway soot darkening.
	grimeMacro := tcrmgxFBM(u, v, tcrmgxMaxInt(2, cols), tcrmgxMaxInt(2, cols), 4, seed+331)
	dripNoise := tcrmgxFBM(u, v, cols*4, tcrmgxMaxInt(1, rows/2), 3, seed+389)
	groutDarken := tcrmgxWearMask(grimeMacro*0.72+sandGrain*0.28, opts.Wear)
	groutCol := tcrmgxMixRGB(pal.grout, pal.groutMold, groutDarken*0.78)
	groutCol = tcrmgxScaleRGB(groutCol, 0.90+sandGrain*0.18)

	col := tcrmgxMixRGB(groutCol, tileCol, tileMask)

	// Apply grime film, subtle condensation streaks near lower tile edge, crazing, and chipped bisque.
	lowerEdgePool := (1.0 - tcrmgxSmoothstep(0.0, 0.32, fy-groutY)) * tileMask
	grimeField := grimeMacro*0.58 + dripNoise*0.32 + lowerEdgePool*0.30 + (1.0-tileMask)*0.18
	grimeMask := tcrmgxWearMask(grimeField, opts.Wear) * tileMask
	col = tcrmgxMixRGB(col, pal.grime, grimeMask*0.42)
	col = tcrmgxMixRGB(col, pal.crackColor, crazeMask*0.58)
	col = tcrmgxMixRGB(col, pal.bisque, chipMask*0.88)

	// Roughness: glossy glazed porcelain vs matte sanded mortar, roughened by grime and chips.
	tileRough := 0.09 + 0.05*bevelShoulder + (glazeWave+0.015)*0.6 + grimeMask*0.36 + crazeMask*0.32 + chipMask*0.68
	groutRough := 0.80 + (sandGrain-0.5)*0.12 + groutDarken*0.08
	rough := tcrmgxLerp(groutRough, tileRough, tileMask)
	rough = tcrmgxClamp01(rough)

	// Cavity tracks recessed mortar groove, bevel crease, cracks, and chips.
	groutCrevice := (1.0 - tileMask) * 0.72
	bevelCrease := tcrmgxSmoothstep(groutEdge+0.035, groutEdge, edgeDist) * tileMask * 0.25
	cavity := tcrmgxClamp01(groutCrevice + bevelCrease + crazeMask*0.45 + chipMask*0.50)

	// Suppress unused variable warnings for explicit X-dimension documentation constants.
	_ = groutX
	_ = bevelX

	return tcrmgxSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tcrmgxEvalPool models glossy turquoise square swimming-pool mosaic grid tiles
// with domed vitreous glaze, distinct per-tile aqua/cerulean variation, white
// waterproof grout, limescale deposits, and chlorine/algae grout mildew.
func tcrmgxEvalPool(u, v float64, opts tcrmgxOptions, pal tcrmgxPalette, seed uint64) tcrmgxSample {
	grid := opts.Repeat * 2

	gx := u * float64(grid)
	gy := v * float64(grid)
	colIdx := ((int(math.Floor(gx)) % grid) + grid) % grid
	rowIdx := ((int(math.Floor(gy)) % grid) + grid) % grid
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	tHashA := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x5111)
	tHashB := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x6222)
	tHashC := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x7333)
	tHashD := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x8444)

	groutW := 0.068
	groutWobble := (tcrmgxFBM(u, v, grid*3, grid*3, 2, seed+53) - 0.5) * 0.012
	groutEdge := groutW + groutWobble

	// Rounded square SDF for vitreous glass/ceramic mosaic cushion tiles.
	cx := math.Abs(fx-0.5) * 2.0
	cy := math.Abs(fy-0.5) * 2.0
	halfTile := 1.0 - groutEdge*2.0
	cornerRad := 0.16
	qx := cx - (halfTile - cornerRad)
	qy := cy - (halfTile - cornerRad)
	sdf := math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - cornerRad
	inward := -sdf * 0.5 // inward distance in tile-cell units

	tileMask := tcrmgxSmoothstep(-0.012, 0.014, inward)

	// Pillowed vitreous cushion profile: rounded edge rising into a gentle glossy dome.
	cushionT := tcrmgxClamp01(inward / 0.19)
	cushionProfile := math.Sqrt(tcrmgxClamp01(1.0 - (1.0-cushionT)*(1.0-cushionT)))
	centerDome := (1.0 - (cx*cx+cy*cy)*0.32) * 0.06
	glazeRipple := (tcrmgxFBM(u, v, grid*2, grid*2, 3, seed+97) - 0.5) * 0.018
	tileJitter := (tHashA - 0.5) * 0.036
	tileTilt := ((fx-0.5)*(tHashB-0.5) + (fy-0.5)*(tHashC-0.5)) * 0.028

	sandGrain := tcrmgxFBM(u, v, grid*8, grid*8, 3, seed+149)
	groutHeight := 0.16 + 0.05*tcrmgxClamp01(1.0+sdf*3.0) + (sandGrain-0.5)*0.045
	tileHeight := 0.58 + 0.27*cushionProfile + centerDome + glazeRipple + tileJitter + tileTilt

	// Occasional fine crazing and chipped tile corner on worn pools.
	crazeMask := tcrmgxEvalGlazeCracks(u, v, grid*2, grid*2, opts.Wear, tHashD, 0.28, seed+223) * tileMask
	cornerDist := math.Hypot(cx-(halfTile-0.06), cy-(halfTile-0.06))
	chipField := (1.0 - tcrmgxSmoothstep(0.0, 0.24, cornerDist)) * (0.45 + 0.55*tHashC)
	chipMask := tcrmgxWearMask(chipField, opts.Wear) * tileMask * 0.80

	height := tcrmgxLerp(groutHeight, tileHeight, tileMask)
	height -= crazeMask * 0.038
	height -= chipMask * 0.15
	height = tcrmgxClamp01(height)

	// Multi-tone vitreous swimming-pool mosaic color variation per tile.
	toneMix := tHashA
	tileCol := tcrmgxMixRGB(pal.glaze, pal.glazeAlt, toneMix)
	// Per-tile depth/brightness variation (some mosaic tiles are lighter sky-aqua, others deeper teal).
	brightScale := 0.84 + tHashB*0.30
	tileCol = tcrmgxScaleRGB(tileCol, brightScale)
	// Molten glaze edge pooling: deeper saturated rim around tile perimeter, luminous center.
	edgeRim := (1.0 - tcrmgxSmoothstep(0.02, 0.18, inward)) * tileMask
	tileCol = tcrmgxMixRGB(tileCol, pal.glazeEdge, edgeRim*0.52)
	// Subtle internal vitreous caustic-like depth variation.
	causticVar := (tcrmgxFBM(u, v, grid*3, grid*3, 3, seed+293) - 0.5) * 0.07
	tileCol = tcrmgxScaleRGB(tileCol, 1.0+causticVar)

	// Waterproof grout with greenish-teal algae/mildew buildup under wear.
	algaeMacro := tcrmgxFBM(u, v, tcrmgxMaxInt(2, opts.Repeat), tcrmgxMaxInt(2, opts.Repeat), 4, seed+347)
	groutAlgae := tcrmgxWearMask(algaeMacro*0.75+sandGrain*0.25, opts.Wear)
	groutCol := tcrmgxMixRGB(pal.grout, pal.groutMold, groutAlgae*0.74)
	groutCol = tcrmgxScaleRGB(groutCol, 0.92+sandGrain*0.14)

	col := tcrmgxMixRGB(groutCol, tileCol, tileMask)

	// White mineral limescale crust clinging to tile rims & grout edges when worn.
	scaleNoise := tcrmgxFBM(u, v, grid*4, grid*4, 3, seed+409)
	scaleBand := edgeRim*0.68 + (1.0-tileMask)*0.30
	scaleMask := tcrmgxWearMask(scaleBand*0.65+scaleNoise*0.55, opts.Wear)
	col = tcrmgxMixRGB(col, pal.limescale, scaleMask*0.48*tileMask)
	col = tcrmgxMixRGB(col, pal.crackColor, crazeMask*0.50)
	col = tcrmgxMixRGB(col, pal.bisque, chipMask*0.85)

	// Wet vitreous mosaic is ultra-glossy; limescale, grout, and chips are rough/matte.
	tileRough := 0.065 + 0.035*edgeRim + scaleMask*0.44 + crazeMask*0.28 + chipMask*0.72
	groutRough := 0.78 + (sandGrain-0.5)*0.10 + groutAlgae*0.10
	rough := tcrmgxLerp(groutRough, tileRough, tileMask)
	rough = tcrmgxClamp01(rough)

	cavity := tcrmgxClamp01((1.0-tileMask)*0.76 + edgeRim*0.20 + crazeMask*0.40 + chipMask*0.52)

	return tcrmgxSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tcrmgxEvalClinical models grimy abandoned hospital / clinical lab square wall
// tiles with crisp eased edges, heavy aged grout mildew, gravity-pulled rust
// and condensation drip streaks, spider-web glaze fractures, and spalled bisque.
func tcrmgxEvalClinical(u, v float64, opts tcrmgxOptions, pal tcrmgxPalette, seed uint64) tcrmgxSample {
	grid := opts.Repeat

	gx := u * float64(grid)
	gy := v * float64(grid)
	colIdx := ((int(math.Floor(gx)) % grid) + grid) % grid
	rowIdx := ((int(math.Floor(gy)) % grid) + grid) % grid
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	tHashA := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0x9111)
	tHashB := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0xa222)
	tHashC := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0xb333)
	tHashD := tcrmgxHash2(uint64(colIdx), uint64(rowIdx), seed^0xc444)

	// Institutional square tiles have crisp narrow mortar joints and slight edge easing.
	groutW := 0.044
	groutWobble := (tcrmgxFBM(u, v, grid*6, grid*6, 3, seed+67) - 0.5) * 0.014
	groutEdge := groutW + groutWobble

	dxEdge := math.Min(fx, 1.0-fx)
	dyEdge := math.Min(fy, 1.0-fy)
	edgeDist := math.Min(dxEdge, dyEdge)

	tileMask := tcrmgxSmoothstep(groutEdge-0.009, groutEdge+0.011, edgeDist)

	// Flat institutional enamel tile with narrow eased shoulder.
	easeT := tcrmgxClamp01((edgeDist - groutEdge) / 0.065)
	easeProfile := tcrmgxSmoothstep(0.0, 1.0, easeT)
	glazeWarp := (tcrmgxFBM(u, v, grid*2, grid*2, 3, seed+113) - 0.5) * 0.025
	tileJitter := (tHashA - 0.5) * 0.032
	tileTilt := ((fx-0.5)*(tHashB-0.5) + (fy-0.5)*(tHashC-0.5)) * 0.026

	mortarGrain := tcrmgxFBM(u, v, grid*10, grid*10, 3, seed+163)
	groutHeight := 0.14 + (mortarGrain-0.5)*0.075
	tileHeight := 0.68 + 0.18*easeProfile + glazeWarp + tileJitter + tileTilt

	// Clinical tiles carry stronger baseline aging plus wear-scaled cracks and spalling.
	effWear := tcrmgxClamp01(0.18 + opts.Wear*0.82)

	// Prominent Voronoi glaze cracks confined to individual tiles.
	crazeMask := tcrmgxEvalGlazeCracks(u, v, grid*3, grid*3, effWear, tHashD, 0.62, seed+239) * tileMask

	// Spalled / chipped enamel patches exposing rough porous ceramic bisque underneath.
	spallNoise := tcrmgxFBM(u, v, grid*5, grid*5, 4, seed+307)
	edgeWeakness := (1.0 - tcrmgxSmoothstep(0.0, 0.22, edgeDist-groutEdge)) * 0.35
	spallField := spallNoise*0.72 + edgeWeakness + (tHashC-0.5)*0.22
	spallMask := tcrmgxWearMask(spallField, opts.Wear) * tileMask
	spallMask = tcrmgxSmoothstep(0.28, 0.62, spallMask)

	height := tcrmgxLerp(groutHeight, tileHeight, tileMask)
	height -= crazeMask * 0.065
	height -= spallMask * 0.19
	height = tcrmgxClamp01(height)

	// Aged institutional enamel color with yellowing/staining per tile.
	tileCol := tcrmgxMixRGB(pal.glaze, pal.glazeAlt, tHashA*0.75)
	edgeShade := (1.0 - easeProfile) * tileMask
	tileCol = tcrmgxMixRGB(tileCol, pal.glazeEdge, edgeShade*0.45)

	// Moldy darkened grout with blotchy moisture blooms.
	grimeMacro := tcrmgxFBM(u, v, tcrmgxMaxInt(2, grid), tcrmgxMaxInt(2, grid), 4, seed+353)
	moldBloom := tcrmgxFBM(u, v, grid*3, grid*3, 3, seed+419)
	groutMoldMask := tcrmgxWearMask(grimeMacro*0.60+moldBloom*0.45, effWear)
	groutCol := tcrmgxMixRGB(pal.grout, pal.groutMold, groutMoldMask*0.88)
	groutCol = tcrmgxScaleRGB(groutCol, 0.86+mortarGrain*0.20)

	col := tcrmgxMixRGB(groutCol, tileCol, tileMask)

	// Vertical gravity-pulled rust and condensation drip streaks running down from top grout joint.
	dripStreak := tcrmgxFBM(u, v, grid*6, tcrmgxMaxInt(1, grid/2), 4, seed+467)
	// Stronger just below the top horizontal grout seam (small fy), tapering downward.
	topSeamFade := 1.0 - tcrmgxSmoothstep(0.02, 0.82, fy)
	jointLeak := (1.0 - tcrmgxSmoothstep(0.0, 0.22, dxEdge)) * 0.28
	rustField := dripStreak*0.72 + topSeamFade*0.34 + jointLeak - 0.12
	rustMask := tcrmgxWearMask(rustField, effWear) * tileMask

	// General grime film + corner mildew creeping out from grout lines.
	cornerCreep := (1.0 - tcrmgxSmoothstep(0.0, 0.26, edgeDist-groutEdge)) * moldBloom
	grimeField := grimeMacro*0.58 + cornerCreep*0.52 + dripStreak*0.22
	grimeMask := tcrmgxWearMask(grimeField, effWear) * tileMask

	col = tcrmgxMixRGB(col, pal.grime, grimeMask*0.62)
	col = tcrmgxMixRGB(col, pal.rust, rustMask*0.68)
	col = tcrmgxMixRGB(col, pal.groutMold, cornerCreep*effWear*0.55*tileMask)
	col = tcrmgxMixRGB(col, pal.crackColor, crazeMask*0.76)
	col = tcrmgxMixRGB(col, pal.bisque, spallMask*0.92)

	// Roughness: aged semi-gloss enamel heavily roughened by grime, rust drips, cracks, and raw bisque.
	tileRough := 0.20 + 0.08*edgeShade + grimeMask*0.44 + rustMask*0.38 + crazeMask*0.35 + spallMask*0.65
	groutRough := 0.84 + (mortarGrain-0.5)*0.10 + groutMoldMask*0.08
	rough := tcrmgxLerp(groutRough, tileRough, tileMask)
	rough = tcrmgxClamp01(rough)

	cavity := tcrmgxClamp01((1.0-tileMask)*0.82 + edgeShade*0.26 + crazeMask*0.58 + spallMask*0.62)

	return tcrmgxSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tcrmgxEvalGlazeCracks computes periodic Voronoi ridge hairline crazing masked
// by per-tile probability and wear intensity.
func tcrmgxEvalGlazeCracks(u, v float64, px, py int, wear, tileRand, baseProb float64, seed uint64) float64 {
	if wear <= 0.01 {
		return 0
	}
	// Only a fraction of tiles develop visible glaze cracking; more tiles crack as wear increases.
	tileThresh := 1.0 - tcrmgxClamp01(baseProb*(0.25+0.85*wear))
	if tileRand < tileThresh {
		return 0
	}
	// Subtle periodic domain warp makes crack lines organic instead of straight polygon edges.
	wx := (tcrmgxPeriodicNoise(u, v, px*2, py*2, seed^0x1357) - 0.5) * (0.14 / float64(px))
	wy := (tcrmgxPeriodicNoise(u, v, px*2, py*2, seed^0x2468) - 0.5) * (0.14 / float64(py))
	f1, f2, _ := tcrmgxVoronoi(u+wx, v+wy, px, py, 0.92, seed^0x3579)
	ridge := f2 - f1
	width := tcrmgxLerp(0.018, 0.048, wear)
	line := 1.0 - tcrmgxSmoothstep(0.0, width, ridge)
	strength := tcrmgxSmoothstep(tileThresh, math.Min(1.0, tileThresh+0.25), tileRand)
	return line * strength * tcrmgxClamp01(0.35+0.65*wear)
}

func tcrmgxWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tcrmgxLerp(0.95, 0.22, wear)
	return tcrmgxSmoothstep(threshold-0.14, threshold+0.14, field) * tcrmgxClamp01(0.30+0.70*wear)
}

func tcrmgxVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ((ix+dx)%px + px) % px
			cy := ((iy+dy)%py + py) % py
			jx := 0.5 + (tcrmgxHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tcrmgxHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tcrmgxHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tcrmgxFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tcrmgxPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		px *= 2
		py *= 2
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tcrmgxPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	x0 := ((int(math.Floor(x)) % px) + px) % px
	y0 := ((int(math.Floor(y)) % py) + py) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tcrmgxHash2(uint64(x0), uint64(y0), seed)
	n10 := tcrmgxHash2(uint64(x1), uint64(y0), seed)
	n01 := tcrmgxHash2(uint64(x0), uint64(y1), seed)
	n11 := tcrmgxHash2(uint64(x1), uint64(y1), seed)

	nx0 := tcrmgxLerp(n00, n10, sx)
	nx1 := tcrmgxLerp(n01, n11, sx)
	return tcrmgxLerp(nx0, nx1, sy)
}

func tcrmgxHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrmgxMixRGB(a, b tcrmgxRGB, t float64) tcrmgxRGB {
	t = tcrmgxClamp01(t)
	return tcrmgxRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrmgxScaleRGB(c tcrmgxRGB, s float64) tcrmgxRGB {
	return tcrmgxRGB{
		r: tcrmgxClamp01(c.r * s),
		g: tcrmgxClamp01(c.g * s),
		b: tcrmgxClamp01(c.b * s),
	}
}

func tcrmgxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrmgxClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tcrmgxSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrmgxClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcrmgxToByte(v float64) uint8 {
	v = tcrmgxClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tcrmgxMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
