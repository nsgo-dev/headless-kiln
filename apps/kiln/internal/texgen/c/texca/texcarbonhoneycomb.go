package texca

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
	tcrbhDefaultSize   = 512
	tcrbhMinSize       = 16
	tcrbhMaxSize       = 4096
	tcrbhDefaultRepeat = 4
	tcrbhMinRepeat     = 1
	tcrbhMaxRepeat     = 16
	tcrbhDefaultStyle  = "carbon"
	tcrbhDefaultTint   = "graphite"
	tcrbhDefaultWear   = 0.25
	tcrbhDefaultSeed   = int64(42)
)

var tcrbhStyles = []string{"carbon", "aluminum", "armor"}
var tcrbhTints = []string{"graphite", "titanium", "gold", "cobalt", "crimson", "emerald"}

var TexcarbonhoneycombCommand = &clikit.Command{
	Name:    "texcarbonhoneycomb",
	Summary: "Synthesize seamless procedural aerospace carbon-fiber honeycomb panel, anodized aluminum honeycomb mesh, and sci-fi metallic hex armor plating PBR textures",
	Define:  tcrbhDefine,
}

type tcrbhRGB struct {
	r, g, b float64
}

type tcrbhPalette struct {
	primary   tcrbhRGB
	secondary tcrbhRGB
	accent    tcrbhRGB
	deep      tcrbhRGB
	bareMetal tcrbhRGB
	grime     tcrbhRGB
}

type tcrbhOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcrbhOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tcrbhResult struct {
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

type tcrbhMaps struct {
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

type tcrbhSample struct {
	albedo    tcrbhRGB
	height    float64
	roughness float64
	cavity    float64
}

type tcrbhHexCell struct {
	cellX      int
	cellY      int
	localX     float64
	localY     float64
	centerDist float64
	edgeDist   float64
	vertexDist float64
	wallAngle  float64
	cellRand1  float64
	cellRand2  float64
}

func tcrbhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tcrbhDefaultStyle, "honeycomb surface `style` ("+strings.Join(tcrbhStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcrbhDefaultSize, tcrbhMinSize, tcrbhMaxSize)
	fs.IntVar(&repeat, "repeat", tcrbhDefaultRepeat, fmt.Sprintf("hexagonal lattice `repeats` per edge (%d..%d)", tcrbhMinRepeat, tcrbhMaxRepeat))
	fs.StringVar(&tint, "tint", tcrbhDefaultTint, "aerospace finish `tint` ("+strings.Join(tcrbhTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tcrbhDefaultWear, "edge chipping, scuffing, clearcoat abrasion, and grime `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tcrbhDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex carbonhoneycomb takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex carbonhoneycomb requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tcrbhIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcrbhStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tcrbhIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tcrbhTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcrbhMinRepeat || repeat > tcrbhMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrbhMinRepeat, tcrbhMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tcrbhOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tcrbhSynthesize(opts)
		paths := tcrbhResolvePaths(outPrefix)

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
			if err := tcrbhWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcrbhResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcarbonhoneycomb"},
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

func tcrbhIsValidStyle(s string) bool {
	for _, v := range tcrbhStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tcrbhIsValidTint(t string) bool {
	for _, v := range tcrbhTints {
		if t == v {
			return true
		}
	}
	return false
}

func tcrbhLookupPalette(tint string) tcrbhPalette {
	switch tint {
	case "titanium":
		return tcrbhPalette{
			primary:   tcrbhRGB{0.34, 0.36, 0.39},
			secondary: tcrbhRGB{0.58, 0.61, 0.65},
			accent:    tcrbhRGB{0.72, 0.75, 0.78},
			deep:      tcrbhRGB{0.055, 0.060, 0.068},
			bareMetal: tcrbhRGB{0.82, 0.84, 0.87},
			grime:     tcrbhRGB{0.14, 0.13, 0.12},
		}
	case "gold":
		return tcrbhPalette{
			primary:   tcrbhRGB{0.34, 0.27, 0.14},
			secondary: tcrbhRGB{0.66, 0.52, 0.23},
			accent:    tcrbhRGB{0.82, 0.68, 0.34},
			deep:      tcrbhRGB{0.060, 0.048, 0.025},
			bareMetal: tcrbhRGB{0.84, 0.80, 0.70},
			grime:     tcrbhRGB{0.16, 0.13, 0.09},
		}
	case "cobalt":
		return tcrbhPalette{
			primary:   tcrbhRGB{0.13, 0.21, 0.36},
			secondary: tcrbhRGB{0.23, 0.39, 0.65},
			accent:    tcrbhRGB{0.38, 0.56, 0.82},
			deep:      tcrbhRGB{0.032, 0.048, 0.082},
			bareMetal: tcrbhRGB{0.78, 0.82, 0.88},
			grime:     tcrbhRGB{0.11, 0.12, 0.15},
		}
	case "crimson":
		return tcrbhPalette{
			primary:   tcrbhRGB{0.32, 0.11, 0.12},
			secondary: tcrbhRGB{0.58, 0.18, 0.19},
			accent:    tcrbhRGB{0.74, 0.29, 0.27},
			deep:      tcrbhRGB{0.065, 0.025, 0.028},
			bareMetal: tcrbhRGB{0.81, 0.78, 0.77},
			grime:     tcrbhRGB{0.15, 0.11, 0.10},
		}
	case "emerald":
		return tcrbhPalette{
			primary:   tcrbhRGB{0.13, 0.27, 0.20},
			secondary: tcrbhRGB{0.22, 0.48, 0.35},
			accent:    tcrbhRGB{0.34, 0.64, 0.48},
			deep:      tcrbhRGB{0.032, 0.062, 0.048},
			bareMetal: tcrbhRGB{0.77, 0.82, 0.79},
			grime:     tcrbhRGB{0.12, 0.14, 0.12},
		}
	default: // graphite
		return tcrbhPalette{
			primary:   tcrbhRGB{0.15, 0.16, 0.18},
			secondary: tcrbhRGB{0.38, 0.40, 0.43},
			accent:    tcrbhRGB{0.54, 0.57, 0.61},
			deep:      tcrbhRGB{0.038, 0.041, 0.048},
			bareMetal: tcrbhRGB{0.79, 0.81, 0.85},
			grime:     tcrbhRGB{0.12, 0.12, 0.11},
		}
	}
}

func tcrbhResolvePaths(outPrefix string) tcrbhOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcrbhOutputPaths{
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
	return tcrbhOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcrbhWritePNG(path string, img *image.NRGBA) error {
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

func tcrbhSynthesize(opts tcrbhOptions) tcrbhMaps {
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

	pal := tcrbhLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tcrbhEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tcrbhClamp01(s.albedo.r)
			gC := tcrbhClamp01(s.albedo.g)
			bC := tcrbhClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrbhToByte(rC),
				G: tcrbhToByte(gC),
				B: tcrbhToByte(bC),
				A: 255,
			})

			h8 := tcrbhToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tcrbhClamp01(s.roughness)
			ro8 := tcrbhToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.4
	aoStrength := 1.25
	cavityWeight := 0.45
	switch opts.Style {
	case "aluminum":
		normalStrength = 4.6
		aoStrength = 1.75
		cavityWeight = 0.68
	case "armor":
		normalStrength = 4.2
		aoStrength = 1.45
		cavityWeight = 0.55
	}

	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.1)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.1)

	aoR1 := tcrbhMaxInt(1, min(w, h)/64)
	aoR2 := tcrbhMaxInt(2, min(w, h)/24)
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
				R: tcrbhToByte(nx*0.5 + 0.5),
				G: tcrbhToByte(ny*0.5 + 0.5),
				B: tcrbhToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tcrbhSampleAO(heights, w, h, x, y, hC, aoR1)*0.6 +
				tcrbhSampleAO(heights, w, h, x, y, hC, aoR2)*0.4
			aoVal := tcrbhClamp01(1.0 - occ*aoStrength - cavities[idx]*cavityWeight)
			ao8 := tcrbhToByte(aoVal)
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

	return tcrbhMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma / float64(total),
		MeanRoughness:    sumRough / float64(total),
		MeanAO:           sumAO / float64(total),
		SeamlessEdgeDiff: edgeDiff,
	}
}

func tcrbhSampleAO(heights []float64, w, h, x, y int, hC float64, radius int) float64 {
	offsets := [8][2]int{
		{radius, 0}, {-radius, 0}, {0, radius}, {0, -radius},
		{radius, radius}, {-radius, radius}, {radius, -radius}, {-radius, -radius},
	}
	var sum float64
	for _, off := range offsets {
		sx := ((x+off[0])%w + w) % w
		sy := ((y+off[1])%h + h) % h
		diff := heights[sy*w+sx] - hC
		if diff > 0 {
			sum += diff
		}
	}
	return sum / 8.0
}

func tcrbhHexGridDims(repeat int) (cols, rows int) {
	cols = repeat
	if cols < 1 {
		cols = 1
	}
	// Keep rows even so staggered hex rows wrap seamlessly across v = 0 and v = 1.
	halfRows := int(math.Round(float64(cols) / math.Sqrt(3.0)))
	if halfRows < 1 {
		halfRows = 1
	}
	rows = halfRows * 2
	return cols, rows
}

func tcrbhEvalHexLattice(u, v float64, repeat int, seed uint64) tcrbhHexCell {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	cols, rows := tcrbhHexGridDims(repeat)
	fCols := float64(cols)
	fRows := float64(rows)
	vScale := fCols / fRows

	gy := v * fRows
	baseIy := int(math.Floor(gy))

	type cand struct {
		ix, iy int
		dx, dy float64
		dist2  float64
	}
	var cands [16]cand
	count := 0
	bestIdx := 0
	bestDist2 := 1e18

	for offY := -1; offY <= 2; offY++ {
		iy := baseIy + offY
		parity := ((iy % 2) + 2) % 2
		gx := u*fCols - 0.5*float64(parity)
		baseIx := int(math.Floor(gx))
		for offX := -1; offX <= 2; offX++ {
			ix := baseIx + offX
			dx := u*fCols - (float64(ix) + 0.5*float64(parity))
			dy := (gy - float64(iy)) * vScale
			d2 := dx*dx + dy*dy
			if count < len(cands) {
				cands[count] = cand{ix: ix, iy: iy, dx: dx, dy: dy, dist2: d2}
				if d2 < bestDist2 {
					bestDist2 = d2
					bestIdx = count
				}
				count++
			}
		}
	}

	best := cands[bestIdx]
	minBisector := 1e9
	secondBisector := 1e9
	wallAngle := 0.0

	for i := 0; i < count; i++ {
		if i == bestIdx {
			continue
		}
		// Vector from best center to neighbor center in local hex-metric coordinates.
		nx := best.dx - cands[i].dx
		ny := best.dy - cands[i].dy
		nLen := math.Hypot(nx, ny)
		if nLen < 1e-9 {
			continue
		}
		// Distance from query point to the perpendicular bisector between best and neighbor.
		// Query relative to midpoint is (best.dx - 0.5*nx, best.dy - 0.5*ny).
		mx := 0.5 * nx
		my := 0.5 * ny
		dBis := ((mx-best.dx)*nx + (my-best.dy)*ny) / nLen
		if dBis < minBisector {
			secondBisector = minBisector
			minBisector = dBis
			wallAngle = math.Atan2(ny, nx)
		} else if dBis < secondBisector {
			secondBisector = dBis
		}
	}

	// Approximate distance to the nearest hex corner from the two closest bisectors.
	vertexDist := math.Hypot(math.Max(0, minBisector), math.Max(0, secondBisector))

	wrapX := ((best.ix % cols) + cols) % cols
	wrapY := ((best.iy % rows) + rows) % rows

	return tcrbhHexCell{
		cellX:      wrapX,
		cellY:      wrapY,
		localX:     best.dx,
		localY:     best.dy,
		centerDist: math.Sqrt(bestDist2),
		edgeDist:   math.Max(0, minBisector),
		vertexDist: vertexDist,
		wallAngle:  wallAngle,
		cellRand1:  tcrbhHash2(uint64(wrapX), uint64(wrapY), seed^0x51a7b3c9),
		cellRand2:  tcrbhHash2(uint64(wrapX), uint64(wrapY), seed^0x9d2c5680),
	}
}

func tcrbhEvalSurface(u, v float64, opts tcrbhOptions, pal tcrbhPalette, seed uint64) tcrbhSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)
	cell := tcrbhEvalHexLattice(u, v, opts.Repeat, seed)

	switch opts.Style {
	case "aluminum":
		return tcrbhEvalAluminum(u, v, cell, opts, pal, seed)
	case "armor":
		return tcrbhEvalArmor(u, v, cell, opts, pal, seed)
	default:
		return tcrbhEvalCarbon(u, v, cell, opts, pal, seed)
	}
}

func tcrbhEvalCarbon(u, v float64, cell tcrbhHexCell, opts tcrbhOptions, pal tcrbhPalette, seed uint64) tcrbhSample {
	// Glossy hexagonal carbon-fiber honeycomb panel:
	// Raised beveled hex resin frame with recessed 2x2 twill carbon-fiber pockets.
	e := cell.edgeDist

	// Frame structure: crisp centerline seam, raised resin bevel rim, recessed carbon pocket.
	seamMask := 1.0 - tcrbhSmoothstep(0.012, 0.030, e)
	rimMask := tcrbhSmoothstep(0.020, 0.042, e) * (1.0 - tcrbhSmoothstep(0.070, 0.115, e))
	pocketMask := tcrbhSmoothstep(0.085, 0.130, e)

	// Periodic 2x2 diagonal twill weave inside each hex cell using local cell coordinates.
	// Slight per-cell orientation snap (0 or 60 deg) for woven composite realism.
	ang := 0.0
	if cell.cellRand1 > 0.5 {
		ang = math.Pi / 3.0
	}
	ca, sa := math.Cos(ang), math.Sin(ang)
	wx := (cell.localX*ca-cell.localY*sa)*8.0 + 0.5
	wy := (cell.localX*sa+cell.localY*ca)*8.0 + 0.5

	// 2x2 twill pattern: warp over weft shifts by 1 each row.
	twillPhase := math.Floor(wx) + math.Floor(wy)
	twillMod := math.Mod(math.Mod(twillPhase, 4.0)+4.0, 4.0)
	isWarp := twillMod < 2.0

	fx := wx - math.Floor(wx)
	fy := wy - math.Floor(wy)

	var towProfile, fiberStripes, towSheen float64
	if isWarp {
		// Warp tow runs along Y, arched across X.
		arch := math.Sin(fx * math.Pi)
		longArch := 0.85 + 0.15*math.Sin(fy*math.Pi)
		towProfile = arch * longArch
		fiberStripes = 0.5 + 0.5*math.Sin(fx*math.Pi*4.0)
		towSheen = 0.68 + 0.28*arch
	} else {
		// Weft tow runs along X, arched across Y.
		arch := math.Sin(fy * math.Pi)
		longArch := 0.85 + 0.15*math.Sin(fx*math.Pi)
		towProfile = arch * longArch
		fiberStripes = 0.5 + 0.5*math.Sin(fy*math.Pi*4.0)
		towSheen = 0.38 + 0.24*arch
	}
	interTowGroove := 1.0 - tcrbhSmoothstep(0.05, 0.30, towProfile)

	// Macro and micro periodic noise for epoxy clearcoat undulation and scuff wear.
	freq := opts.Repeat * 2
	macroNoise := tcrbhFBM(u, v, freq, freq, 3, seed^0x1111)
	scuffNoise := tcrbhFBM(u, v, freq*3, freq*3, 4, seed^0x2222)
	scratchField := tcrbhAnisoNoise(u, v, freq*6, freq*2, seed^0x3333)

	// Height field: raised hex frame, recessed woven pocket, fine tow undulations.
	frameH := 0.82*rimMask + 0.44*(1.0-seamMask)*(1.0-pocketMask)*(1.0-rimMask) + 0.18*seamMask
	weaveH := (0.48 + 0.20*towProfile + 0.025*fiberStripes) * pocketMask
	height := frameH*(1.0-pocketMask) + weaveH + (macroNoise-0.5)*0.02
	height = tcrbhClamp01(height)

	// Albedo: deep carbon base with anisotropic warp/weft contrast and tinted accent weave.
	carbonDark := tcrbhMixRGB(pal.deep, pal.primary, 0.55)
	carbonWarp := tcrbhMixRGB(pal.primary, pal.accent, 0.38)
	carbonWeft := tcrbhMixRGB(pal.deep, pal.secondary, 0.32)
	towCol := carbonWeft
	if isWarp {
		towCol = carbonWarp
	}
	towCol = tcrbhMixRGB(carbonDark, towCol, 0.35+0.65*towSheen)
	towCol = tcrbhMixRGB(towCol, pal.accent, fiberStripes*0.08*towProfile)
	// Cell-to-cell subtle resin depth shift.
	cellShade := 0.88 + 0.24*cell.cellRand2
	towCol = tcrbhRGB{towCol.r * cellShade, towCol.g * cellShade, towCol.b * cellShade}

	// Frame resin color: dark glossy composite with crisp bevel specular lift.
	rimCol := tcrbhMixRGB(pal.primary, pal.secondary, 0.42+0.15*macroNoise)
	seamCol := pal.deep

	col := tcrbhMixRGB(rimCol, towCol, pocketMask)
	col = tcrbhMixRGB(col, seamCol, seamMask*0.85)

	// Wear: clearcoat micro-scratches, rim abrasion exposing lighter fibers/matrix, seam dust.
	rimWear := tcrbhWearMask(rimMask*0.58+scuffNoise*0.42+scratchField*0.28, opts.Wear)
	scuffMask := tcrbhWearMask(scuffNoise*0.55+scratchField*0.45, opts.Wear)
	grimeMask := tcrbhWearMask(seamMask*0.75+(1.0-rimMask)*0.22+scuffNoise*0.35, opts.Wear)

	col = tcrbhMixRGB(col, pal.bareMetal, rimWear*0.45)
	col = tcrbhMixRGB(col, pal.grime, grimeMask*0.50)

	// Roughness: glossy epoxy clearcoat (~0.16..0.24), slightly rougher in grooves and scratches.
	rough := 0.17 + 0.10*interTowGroove*pocketMask + 0.14*seamMask + (macroNoise-0.5)*0.04
	rough += scuffMask*0.36 + rimWear*0.24 + grimeMask*0.28
	rough = tcrbhClamp01(rough)

	// Cavity for AO: seam groove + pocket border drop + subtle inter-tow micro-occlusion.
	pocketEdgeDrop := tcrbhSmoothstep(0.065, 0.105, e) * (1.0 - tcrbhSmoothstep(0.105, 0.165, e))
	cavity := tcrbhClamp01(seamMask*0.72 + pocketEdgeDrop*0.48 + interTowGroove*pocketMask*0.20)

	return tcrbhSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tcrbhEvalAluminum(u, v float64, cell tcrbhHexCell, opts tcrbhOptions, pal tcrbhPalette, seed uint64) tcrbhSample {
	// Anodized aerospace aluminum honeycomb mesh:
	// Crisp thin metallic foil walls around deep dark hexagonal core cells.
	e := cell.edgeDist

	// Wall thickness and steep inner wall slope into deep honeycomb core.
	wallTop := 1.0 - tcrbhSmoothstep(0.045, 0.068, e)
	innerSlope := tcrbhSmoothstep(0.055, 0.075, e) * (1.0 - tcrbhSmoothstep(0.145, 0.210, e))
	cellFloor := tcrbhSmoothstep(0.160, 0.230, e)

	// Brushed anodized aluminum grain + subtle foil bond-line variation along walls.
	freq := opts.Repeat * 2
	brushed := tcrbhAnisoNoise(u, v, freq*8, freq*2, seed^0x4444)
	anodizeVar := tcrbhFBM(u, v, freq, freq, 3, seed^0x5555)
	wearNoise := tcrbhFBM(u, v, freq*3, freq*3, 4, seed^0x6666)

	// Slight stamped foil seam line at the exact wall centerline on alternating faces.
	bondLine := (1.0 - tcrbhSmoothstep(0.004, 0.016, e)) * (0.5 + 0.5*math.Sin(cell.wallAngle*3.0))

	// Inner wall height ramps sharply down from top rim to deep perforated core floor.
	wallFalloff := 1.0 - tcrbhSmoothstep(0.050, 0.185, e)
	floorTex := 0.04 * tcrbhFBM(u, v, freq*4, freq*4, 2, seed^0x7777)
	height := 0.10 + 0.82*wallFalloff - 0.04*bondLine*wallTop + floorTex*cellFloor + (brushed-0.5)*0.025*wallTop
	height = tcrbhClamp01(height)

	// Albedo: bright anodized metallic rims, shadowed metallic inner walls, dark deep core.
	rimBase := tcrbhMixRGB(pal.secondary, pal.accent, 0.45+0.25*brushed+0.15*(anodizeVar-0.5))
	innerWallCol := tcrbhMixRGB(pal.deep, pal.primary, 0.35+0.30*wallFalloff)
	floorCol := tcrbhMixRGB(pal.deep, tcrbhRGB{0.02, 0.022, 0.026}, 0.55)

	col := tcrbhMixRGB(floorCol, innerWallCol, 1.0-cellFloor)
	col = tcrbhMixRGB(col, rimBase, wallTop)
	col = tcrbhMixRGB(col, pal.primary, bondLine*wallTop*0.28)

	// Subtle per-cell depth tinting inside core.
	cellMod := 0.85 + 0.30*cell.cellRand1
	if cellFloor > 0.2 {
		col = tcrbhRGB{col.r * tcrbhLerp(1.0, cellMod, cellFloor*0.5), col.g * tcrbhLerp(1.0, cellMod, cellFloor*0.5), col.b * tcrbhLerp(1.0, cellMod, cellFloor*0.5)}
	}

	// Wear: exposed shiny raw aluminum along rim edges, oxidation/dust inside cavities.
	edgeHighlight := tcrbhSmoothstep(0.030, 0.052, e) * (1.0 - tcrbhSmoothstep(0.055, 0.085, e))
	rimBurnish := tcrbhWearMask(edgeHighlight*0.68+wearNoise*0.42, opts.Wear)
	cavityDust := tcrbhWearMask(cellFloor*0.62+innerSlope*0.35+wearNoise*0.38, opts.Wear)

	col = tcrbhMixRGB(col, pal.bareMetal, rimBurnish*0.72)
	col = tcrbhMixRGB(col, pal.grime, cavityDust*0.48)

	// Roughness: satin anodized aluminum rims (~0.26..0.34), burnished bare edges, dusty core floor.
	rough := 0.28 + 0.08*(1.0-brushed)*wallTop + 0.22*innerSlope + 0.42*cellFloor
	rough = rough - rimBurnish*0.14 + cavityDust*0.24 + (anodizeVar-0.5)*0.05
	rough = tcrbhClamp01(rough)

	// Deep honeycomb cell occlusion drives strong AO inside cavities.
	cavity := tcrbhClamp01(cellFloor*0.92 + innerSlope*0.55 + bondLine*wallTop*0.22)

	return tcrbhSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tcrbhEvalArmor(u, v float64, cell tcrbhHexCell, opts tcrbhOptions, pal tcrbhPalette, seed uint64) tcrbhSample {
	// Sci-fi metallic hex armor plating:
	// Interlocking beveled hexagonal plates with recessed seams, tactical grooves, and corner micro-bolts.
	e := cell.edgeDist

	// Plate profile: deep mechanical seam -> 45-degree chamfer bevel -> flat armored plate face.
	seamMask := 1.0 - tcrbhSmoothstep(0.018, 0.040, e)
	bevelMask := tcrbhSmoothstep(0.032, 0.050, e) * (1.0 - tcrbhSmoothstep(0.085, 0.118, e))
	bevelRidge := tcrbhSmoothstep(0.068, 0.095, e) * (1.0 - tcrbhSmoothstep(0.095, 0.132, e))
	plateFace := tcrbhSmoothstep(0.095, 0.125, e)

	// Inner recessed tactical contour groove on ~60% of plates for sci-fi paneling detail.
	hasInnerGroove := cell.cellRand1 > 0.38
	innerGroove := 0.0
	if hasInnerGroove {
		innerGroove = (1.0 - tcrbhSmoothstep(0.008, 0.022, math.Abs(e-0.195))) * plateFace
	}

	// Corner micro-fastener dimples near the 6 vertices of each hex plate.
	boltDist := math.Abs(cell.vertexDist - 0.165)
	boltMask := (1.0 - tcrbhSmoothstep(0.016, 0.034, boltDist)) * tcrbhSmoothstep(0.080, 0.115, e) * (1.0 - tcrbhSmoothstep(0.165, 0.210, e))

	// Periodic brushed metal & micro-pitting noise.
	freq := opts.Repeat * 2
	machining := tcrbhAnisoNoise(u, v, freq*6, freq*2, seed^0x8888)
	plateNoise := tcrbhFBM(u, v, freq*2, freq*2, 4, seed^0x9999)
	chipNoise := tcrbhFBM(u, v, freq*4, freq*4, 3, seed^0xaaaa)

	// Per-plate slight elevation & subtle dome.
	plateElev := 0.78 + 0.09*(cell.cellRand2-0.5)
	dome := 0.035 * (1.0 - tcrbhClamp01(cell.centerDist*1.6))
	bevelRamp := tcrbhSmoothstep(0.026, 0.105, e)

	height := 0.12 + (plateElev-0.12)*bevelRamp + dome*plateFace
	height -= innerGroove * 0.16
	height -= boltMask * 0.14
	height += (machining - 0.5) * 0.022 * plateFace
	height = tcrbhClamp01(height)

	// Albedo: tactical metallic plate with slight per-plate tone shift, bright bevels, dark seams.
	plateTone := 0.86 + 0.28*cell.cellRand2
	plateBase := tcrbhMixRGB(pal.primary, pal.secondary, 0.35+0.25*machining+0.15*(plateNoise-0.5))
	plateBase = tcrbhRGB{plateBase.r * plateTone, plateBase.g * plateTone, plateBase.b * plateTone}

	bevelCol := tcrbhMixRGB(plateBase, pal.accent, 0.35)
	seamCol := tcrbhMixRGB(pal.deep, tcrbhRGB{0.03, 0.035, 0.04}, 0.5)

	col := tcrbhMixRGB(seamCol, bevelCol, bevelRamp)
	col = tcrbhMixRGB(col, plateBase, plateFace)
	col = tcrbhMixRGB(col, pal.deep, innerGroove*0.65)
	col = tcrbhMixRGB(col, pal.deep, boltMask*0.58)

	// Wear: edge chipping along hex bevel ridges + combat scratches + grime inside seams & grooves.
	edgeChip := tcrbhWearMask(bevelRidge*0.72+bevelMask*0.30+chipNoise*0.42, opts.Wear)
	faceScratch := tcrbhWearMask(plateFace*0.25+chipNoise*0.48+machining*0.32, opts.Wear)
	seamGrime := tcrbhWearMask(seamMask*0.78+innerGroove*0.65+boltMask*0.60+plateNoise*0.35, opts.Wear)

	col = tcrbhMixRGB(col, pal.bareMetal, tcrbhClamp01(edgeChip*0.80+faceScratch*0.35))
	col = tcrbhMixRGB(col, pal.grime, seamGrime*0.62)

	// Roughness: semi-matte tactical coating on plates, shiny bare metal on chipped bevels, rough grime in seams.
	rough := 0.42 - bevelMask*0.08 + seamMask*0.26 + innerGroove*0.18 + boltMask*0.16 + (plateNoise-0.5)*0.07
	rough = rough - edgeChip*0.22 + seamGrime*0.28 + faceScratch*0.10
	rough = tcrbhClamp01(rough)

	cavity := tcrbhClamp01(seamMask*0.85 + innerGroove*0.62 + boltMask*0.58 + bevelMask*0.18)

	return tcrbhSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tcrbhWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tcrbhLerp(0.96, 0.24, wear)
	return tcrbhSmoothstep(threshold-0.14, threshold+0.14, field) * tcrbhClamp01(0.35+0.65*wear)
}

func tcrbhAnisoNoise(u, v float64, px, py int, seed uint64) float64 {
	a := tcrbhPeriodicNoise(u, v, px, py, seed)
	b := tcrbhPeriodicNoise(u, v, px*2, py, seed^0x3c6ef372)
	return a*0.65 + b*0.35
}

func tcrbhFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tcrbhPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tcrbhPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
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

	n00 := tcrbhHash2(uint64(x0), uint64(y0), seed)
	n10 := tcrbhHash2(uint64(x1), uint64(y0), seed)
	n01 := tcrbhHash2(uint64(x0), uint64(y1), seed)
	n11 := tcrbhHash2(uint64(x1), uint64(y1), seed)

	nx0 := tcrbhLerp(n00, n10, sx)
	nx1 := tcrbhLerp(n01, n11, sx)
	return tcrbhLerp(nx0, nx1, sy)
}

func tcrbhHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcrbhMixRGB(a, b tcrbhRGB, t float64) tcrbhRGB {
	t = tcrbhClamp01(t)
	return tcrbhRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrbhLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrbhClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tcrbhSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrbhClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcrbhToByte(v float64) uint8 {
	v = tcrbhClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tcrbhMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
