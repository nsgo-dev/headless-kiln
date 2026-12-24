package texsl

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
	tsltfDefaultSize   = 512
	tsltfMinSize       = 16
	tsltfMaxSize       = 4096
	tsltfDefaultRepeat = 4
	tsltfMinRepeat     = 1
	tsltfMaxRepeat     = 16
	tsltfDefaultStyle  = "ashlar"
	tsltfDefaultTint   = "charcoal"
	tsltfDefaultWear   = 0.30
	tsltfDefaultSeed   = int64(42)
)

var tsltfStyles = []string{"ashlar", "multicolor", "honed"}
var tsltfTints = []string{"charcoal", "bluegrey", "autumn", "sage", "graphite"}

var TexslatefloorCommand = &clikit.Command{
	Name:    "texslatefloor",
	Summary: "Synthesize seamless procedural cleft slate flagstone and architectural stone floor tile PBR textures",
	Define:  tsltfDefine,
}

type tsltfRGB struct {
	r, g, b float64
}

type tsltfPalette struct {
	base      tsltfRGB
	dark      tsltfRGB
	highlight tsltfRGB
	vein      tsltfRGB
	oxide     tsltfRGB
	teal      tsltfRGB
	grout     tsltfRGB
	dust      tsltfRGB
}

type tsltfOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tsltfOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tsltfResult struct {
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

type tsltfMaps struct {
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

type tsltfSample struct {
	albedo    tsltfRGB
	height    float64
	roughness float64
	cavity    float64
}

type tsltfTileInfo struct {
	id         uint64
	localU     float64
	localV     float64
	edgeDist   float64 // distance to nearest tile edge in normalized tile-width units
	cornerDist float64 // distance to nearest corner
	groutMask  float64 // 0 on tile face, 1 in grout joint
	bevelMask  float64 // 0 flat interior, 1 at beveled rim
}

func tsltfDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", tsltfDefaultStyle, "slate floor `style` ("+strings.Join(tsltfStyles, ", ")+")")
	size := clikit.SizeVar(fs, tsltfDefaultSize, tsltfMinSize, tsltfMaxSize)
	fs.IntVar(&repeat, "repeat", tsltfDefaultRepeat, fmt.Sprintf("tile course `repeats` per edge (%d..%d)", tsltfMinRepeat, tsltfMaxRepeat))
	fs.StringVar(&tint, "tint", tsltfDefaultTint, "slate stone `tint` ("+strings.Join(tsltfTints, ", ")+")")
	fs.Float64Var(&wear, "wear", tsltfDefaultWear, "surface scuffing, edge chipping, and crevice dust `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tsltfDefaultSeed, "deterministic integer `seed` for surface variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex slatefloor takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex slatefloor requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tsltfIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tsltfStyles, ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tsltfIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tsltfTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tsltfMinRepeat || repeat > tsltfMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tsltfMinRepeat, tsltfMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tsltfOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tsltfSynthesize(opts)
		paths := tsltfResolvePaths(outPrefix)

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
			if err := tsltfWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tsltfResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texslatefloor"},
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

func tsltfIsValidStyle(s string) bool {
	for _, v := range tsltfStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tsltfIsValidTint(t string) bool {
	for _, v := range tsltfTints {
		if t == v {
			return true
		}
	}
	return false
}

func tsltfLookupPalette(tint string) tsltfPalette {
	switch tint {
	case "bluegrey":
		return tsltfPalette{
			base:      tsltfRGB{0.21, 0.25, 0.29},
			dark:      tsltfRGB{0.10, 0.12, 0.15},
			highlight: tsltfRGB{0.35, 0.40, 0.45},
			vein:      tsltfRGB{0.58, 0.62, 0.65},
			oxide:     tsltfRGB{0.42, 0.24, 0.14},
			teal:      tsltfRGB{0.19, 0.30, 0.31},
			grout:     tsltfRGB{0.34, 0.35, 0.36},
			dust:      tsltfRGB{0.44, 0.45, 0.44},
		}
	case "autumn":
		return tsltfPalette{
			base:      tsltfRGB{0.28, 0.24, 0.21},
			dark:      tsltfRGB{0.13, 0.11, 0.10},
			highlight: tsltfRGB{0.46, 0.38, 0.31},
			vein:      tsltfRGB{0.62, 0.56, 0.48},
			oxide:     tsltfRGB{0.52, 0.27, 0.14},
			teal:      tsltfRGB{0.20, 0.31, 0.29},
			grout:     tsltfRGB{0.36, 0.33, 0.29},
			dust:      tsltfRGB{0.48, 0.44, 0.38},
		}
	case "sage":
		return tsltfPalette{
			base:      tsltfRGB{0.23, 0.27, 0.24},
			dark:      tsltfRGB{0.11, 0.14, 0.12},
			highlight: tsltfRGB{0.37, 0.42, 0.38},
			vein:      tsltfRGB{0.57, 0.60, 0.56},
			oxide:     tsltfRGB{0.44, 0.28, 0.16},
			teal:      tsltfRGB{0.18, 0.31, 0.26},
			grout:     tsltfRGB{0.34, 0.36, 0.33},
			dust:      tsltfRGB{0.45, 0.47, 0.42},
		}
	case "graphite":
		return tsltfPalette{
			base:      tsltfRGB{0.16, 0.17, 0.18},
			dark:      tsltfRGB{0.07, 0.08, 0.09},
			highlight: tsltfRGB{0.29, 0.31, 0.33},
			vein:      tsltfRGB{0.52, 0.54, 0.56},
			oxide:     tsltfRGB{0.36, 0.21, 0.13},
			teal:      tsltfRGB{0.15, 0.22, 0.23},
			grout:     tsltfRGB{0.24, 0.25, 0.26},
			dust:      tsltfRGB{0.38, 0.39, 0.40},
		}
	default: // charcoal
		return tsltfPalette{
			base:      tsltfRGB{0.20, 0.21, 0.22},
			dark:      tsltfRGB{0.09, 0.10, 0.11},
			highlight: tsltfRGB{0.34, 0.36, 0.38},
			vein:      tsltfRGB{0.56, 0.58, 0.59},
			oxide:     tsltfRGB{0.45, 0.24, 0.13},
			teal:      tsltfRGB{0.18, 0.28, 0.28},
			grout:     tsltfRGB{0.31, 0.31, 0.30},
			dust:      tsltfRGB{0.43, 0.43, 0.41},
		}
	}
}

func tsltfResolvePaths(outPrefix string) tsltfOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tsltfOutputPaths{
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
	return tsltfOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tsltfWritePNG(path string, img *image.NRGBA) error {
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

func tsltfSynthesize(opts tsltfOptions) tsltfMaps {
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

	pal := tsltfLookupPalette(opts.Tint)
	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tsltfEvalSurface(u, v, opts, pal, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tsltfClamp01(s.albedo.r)
			gC := tsltfClamp01(s.albedo.g)
			bC := tsltfClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tsltfToByte(rC),
				G: tsltfToByte(gC),
				B: tsltfToByte(bC),
				A: 255,
			})

			h8 := tsltfToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tsltfClamp01(s.roughness)
			ro8 := tsltfToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 3.4
	aoStrength := 1.40
	switch opts.Style {
	case "multicolor":
		normalStrength = 4.0
		aoStrength = 1.55
	case "honed":
		normalStrength = 2.1
		aoStrength = 1.05
	}

	// Each axis spans one tile, so the slope and the AO ring reach scale with that axis's side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 1.0)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 1.0)

	aoR1X, aoR1Y := tsltfMaxInt(1, w/64), tsltfMaxInt(1, h/64)
	aoR2X, aoR2Y := tsltfMaxInt(2, w/24), tsltfMaxInt(2, h/24)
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
				R: tsltfToByte(nx*0.5 + 0.5),
				G: tsltfToByte(ny*0.5 + 0.5),
				B: tsltfToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-ring wrap-around horizon occlusion combined with tile joint cavity.
			var occ float64
			for _, rad := range [][2]int{{aoR1X, aoR1Y}, {aoR2X, aoR2Y}} {
				ymr := (y - rad[1] + h) % h
				ypr := (y + rad[1]) % h
				xmr := (x - rad[0] + w) % w
				xpr := (x + rad[0]) % w
				ringAvg := 0.125 * (heights[ymr*w+x] + heights[ypr*w+x] +
					heights[y*w+xmr] + heights[y*w+xpr] +
					heights[ymr*w+xmr] + heights[ymr*w+xpr] +
					heights[ypr*w+xmr] + heights[ypr*w+xpr])
				if ringAvg > hC {
					occ += (ringAvg - hC)
				}
			}
			ao := tsltfClamp01(1.0 - (occ*aoStrength*1.55 + cavities[idx]*0.58))
			ao8 := tsltfToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += ao
		}
	}

	seamDiff := tsltfComputeEdgeDiff(albedoImg)

	return tsltfMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma / float64(total),
		MeanRoughness:    sumRough / float64(total),
		MeanAO:           sumAO / float64(total),
		SeamlessEdgeDiff: seamDiff,
	}
}

func tsltfComputeEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	var diff float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		diff += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		diff += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	return diff / float64(w+h)
}

func tsltfEvalSurface(u, v float64, opts tsltfOptions, pal tsltfPalette, seed uint64) tsltfSample {
	switch opts.Style {
	case "multicolor":
		return tsltfEvalMulticolor(u, v, opts, pal, seed)
	case "honed":
		return tsltfEvalHoned(u, v, opts, pal, seed)
	default:
		return tsltfEvalAshlar(u, v, opts, pal, seed)
	}
}

// tsltfAshlarTile computes a running-bond rectangular ashlar slate layout with subtle periodic edge warp.
func tsltfAshlarTile(u, v float64, repeat int, seed uint64) tsltfTileInfo {
	rows := repeat * 2
	cols := repeat
	if rows < 2 {
		rows = 2
	}
	if cols < 1 {
		cols = 1
	}

	// Organic periodic joint wobble so hand-cleft tile edges are never razor-straight.
	warpFreq := tsltfMaxInt(4, repeat*2)
	du := (tsltfFBM(u, v, warpFreq, warpFreq, 3, seed^0x1011) - 0.5) * (0.014 / float64(cols))
	dv := (tsltfFBM(u, v, warpFreq, warpFreq, 3, seed^0x2022) - 0.5) * (0.016 / float64(rows))

	uw := u + du
	vw := v + dv

	gy := vw * float64(rows)
	rowRaw := int(math.Floor(gy))
	rowIdx := ((rowRaw % rows) + rows) % rows
	localV := gy - math.Floor(gy)

	// Stagger alternate courses with deterministic half-bond + slight course jitter.
	rowJitter := (tsltfHash2(uint64(rowIdx), 13, seed^0x3033) - 0.5) * 0.22
	stagger := float64(rowIdx%2)*0.5 + rowJitter

	gx := uw*float64(cols) + stagger
	colRaw := int(math.Floor(gx))
	colIdx := ((colRaw % cols) + cols) % cols
	localU := gx - math.Floor(gx)

	// Normalize edge distance in physical-aspect space (rows = 2*cols).
	dx := math.Min(localU, 1.0-localU) * 2.0
	dy := math.Min(localV, 1.0-localV)
	edgeDist := math.Min(dx, dy)
	cornerDist := math.Hypot(dx, dy)

	groutHalf := 0.048
	bevelWidth := 0.065
	groutMask := 1.0 - tsltfSmoothstep(groutHalf-0.014, groutHalf+0.014, edgeDist)
	bevelMask := (1.0 - groutMask) * (1.0 - tsltfSmoothstep(groutHalf, groutHalf+bevelWidth, edgeDist))

	id := tsltfMixID(uint64(colIdx), uint64(rowIdx), 1, seed)
	return tsltfTileInfo{
		id:         id,
		localU:     localU,
		localV:     localV,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		groutMask:  groutMask,
		bevelMask:  bevelMask,
	}
}

// tsltfMulticolorTile computes a periodic 3-piece modular flagstone paver layout per macro-cell with rustic joints.
func tsltfMulticolorTile(u, v float64, repeat int, seed uint64) tsltfTileInfo {
	// Organic cleft flagstone joint warp.
	warpFreq := tsltfMaxInt(4, repeat*2)
	du := (tsltfFBM(u, v, warpFreq, warpFreq, 3, seed^0x4111) - 0.5) * (0.026 / float64(repeat))
	dv := (tsltfFBM(u, v, warpFreq, warpFreq, 3, seed^0x4222) - 0.5) * (0.026 / float64(repeat))

	gx := (u + du) * float64(repeat)
	gy := (v + dv) * float64(repeat)
	mx := ((int(math.Floor(gx)) % repeat) + repeat) % repeat
	my := ((int(math.Floor(gy)) % repeat) + repeat) % repeat
	mu := gx - math.Floor(gx)
	mv := gy - math.Floor(gy)

	// Alternate orientation across macro-cells so the opus layout never looks repetitive.
	flipU := ((mx + my) & 1) == 1
	flipV := (my & 1) == 1
	su, sv := mu, mv
	if flipU {
		su = 1.0 - su
	}
	if flipV {
		sv = 1.0 - sv
	}

	// Deterministic 3-piece modular paver split inside each macro-cell:
	// Piece 0: left wide/tall slab [0, splitX] x [0, splitY1]
	// Piece 1: left lower slab [0, splitX] x [splitY1, 1]
	// Piece 2: right tall slab [splitX, 1] x [0, splitY2]
	// Piece 3: right lower slab [splitX, 1] x [splitY2, 1]
	splitX := 0.48 + (tsltfHash2(uint64(mx), uint64(my), seed^0x4333)-0.5)*0.14
	splitY1 := 0.56 + (tsltfHash2(uint64(mx), uint64(my), seed^0x4444)-0.5)*0.14
	splitY2 := 0.38 + (tsltfHash2(uint64(mx), uint64(my), seed^0x4555)-0.5)*0.14

	var (
		subID          uint64
		x0, x1, y0, y1 float64
	)
	if su < splitX {
		x0, x1 = 0.0, splitX
		if sv < splitY1 {
			subID = 0
			y0, y1 = 0.0, splitY1
		} else {
			subID = 1
			y0, y1 = splitY1, 1.0
		}
	} else {
		x0, x1 = splitX, 1.0
		if sv < splitY2 {
			subID = 2
			y0, y1 = 0.0, splitY2
		} else {
			subID = 3
			y0, y1 = splitY2, 1.0
		}
	}

	dx := math.Min(su-x0, x1-su)
	dy := math.Min(sv-y0, y1-sv)
	edgeDist := math.Min(dx, dy)
	cornerDist := math.Hypot(dx, dy)

	localU := (su - x0) / math.Max(1e-6, x1-x0)
	localV := (sv - y0) / math.Max(1e-6, y1-y0)

	groutHalf := 0.036
	bevelWidth := 0.055
	groutMask := 1.0 - tsltfSmoothstep(groutHalf-0.011, groutHalf+0.011, edgeDist)
	bevelMask := (1.0 - groutMask) * (1.0 - tsltfSmoothstep(groutHalf, groutHalf+bevelWidth, edgeDist))

	id := tsltfMixID(uint64(mx), uint64(my), subID+10, seed)
	return tsltfTileInfo{
		id:         id,
		localU:     localU,
		localV:     localV,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		groutMask:  groutMask,
		bevelMask:  bevelMask,
	}
}

// tsltfHonedTile computes a rectified architectural large-format slate flagstone grid with tight clean joints.
func tsltfHonedTile(u, v float64, repeat int, seed uint64) tsltfTileInfo {
	rows := repeat
	cols := repeat
	if rows < 1 {
		rows = 1
	}

	// Minimal machining tolerance wobble for rectified honed slabs.
	warpFreq := tsltfMaxInt(4, repeat*2)
	du := (tsltfFBM(u, v, warpFreq, warpFreq, 2, seed^0x5111) - 0.5) * (0.003 / float64(cols))
	dv := (tsltfFBM(u, v, warpFreq, warpFreq, 2, seed^0x5222) - 0.5) * (0.003 / float64(rows))

	gy := (v + dv) * float64(rows)
	rowIdx := ((int(math.Floor(gy)) % rows) + rows) % rows
	localV := gy - math.Floor(gy)

	// Clean half-bond architectural offset on alternating rows.
	stagger := float64(rowIdx%2) * 0.5
	gx := (u+du)*float64(cols) + stagger
	colIdx := ((int(math.Floor(gx)) % cols) + cols) % cols
	localU := gx - math.Floor(gx)

	dx := math.Min(localU, 1.0-localU)
	dy := math.Min(localV, 1.0-localV)
	edgeDist := math.Min(dx, dy)
	cornerDist := math.Hypot(dx, dy)

	groutHalf := 0.022
	bevelWidth := 0.028
	groutMask := 1.0 - tsltfSmoothstep(groutHalf-0.007, groutHalf+0.007, edgeDist)
	bevelMask := (1.0 - groutMask) * (1.0 - tsltfSmoothstep(groutHalf, groutHalf+bevelWidth, edgeDist))

	id := tsltfMixID(uint64(colIdx), uint64(rowIdx), 30, seed)
	return tsltfTileInfo{
		id:         id,
		localU:     localU,
		localV:     localV,
		edgeDist:   edgeDist,
		cornerDist: cornerDist,
		groutMask:  groutMask,
		bevelMask:  bevelMask,
	}
}

// tsltfCleftRelief computes stepped riven slate cleavage terraces inside a tile using tile-local rotated coordinates.
func tsltfCleftRelief(tile tsltfTileInfo, steps float64, seed uint64) (terraced, ridgeEdge, grain float64) {
	angle := (tsltfHash1(tile.id, seed^0x6101) - 0.5) * 0.55
	ca := math.Cos(angle)
	sa := math.Sin(angle)

	// Tile-local coordinates centered at 0, rotated along cleavage plane.
	lu := tile.localU - 0.5
	lv := tile.localV - 0.5
	ru := lu*ca - lv*sa
	rv := lu*sa + lv*ca

	// Non-periodic local FBM is safe inside a tile because (tile.id, localU, localV) is strictly periodic in (u, v).
	tileSeed := seed ^ (tile.id * 0x9e3779b97f4a7c15)
	baseField := tsltfLocalFBM(ru*3.2+4.0, rv*1.6+4.0, 4, tileSeed^0x6202)
	flakeWarp := tsltfLocalFBM(ru*6.5+9.0, rv*3.5+9.0, 3, tileSeed^0x6303)
	raw := tsltfClamp01(baseField*0.78 + flakeWarp*0.22)

	// Quantize with smooth ramps to form natural laminar slate cleavage ledges.
	scaled := raw * steps
	stepIdx := math.Floor(scaled)
	frac := scaled - stepIdx
	smoothStep := stepIdx + tsltfSmoothstep(0.18, 0.82, frac)
	terraced = tsltfClamp01(smoothStep / steps)

	// Highlight sharp cleavage ledge edges where frac transitions rapidly.
	ridgeEdge = 1.0 - math.Abs(frac*2.0-1.0)
	ridgeEdge = tsltfSmoothstep(0.55, 0.96, ridgeEdge)

	// Directional fine metamorphic slate grain along the foliation axis.
	grain = tsltfLocalFBM(ru*14.0+2.0, rv*4.5+2.0, 3, tileSeed^0x6404)
	return terraced, ridgeEdge, grain
}

// tsltfEvalAshlar synthesizes charcoal ashlar cleft slate floor tiles with recessed sanded mortar grout.
func tsltfEvalAshlar(u, v float64, opts tsltfOptions, pal tsltfPalette, seed uint64) tsltfSample {
	tile := tsltfAshlarTile(u, v, opts.Repeat, seed)
	tileRand1 := tsltfHash1(tile.id, seed^0x7001)
	tileRand2 := tsltfHash1(tile.id, seed^0x7002)
	tileRand3 := tsltfHash1(tile.id, seed^0x7003)

	cleft, ledge, grain := tsltfCleftRelief(tile, 4.5, seed)
	microFreq := tsltfMaxInt(12, opts.Repeat*6)
	micro := tsltfFBM(u, v, microFreq, microFreq, 3, seed^0x7101)
	macroVar := tsltfFBM(u, v, tsltfMaxInt(2, opts.Repeat), tsltfMaxInt(2, opts.Repeat), 3, seed^0x7102)

	// Per-tile slight bedding tilt and height offset.
	tilt := (tileRand2-0.5)*0.07*(tile.localU-0.5) + (tileRand3-0.5)*0.07*(tile.localV-0.5)
	tileBaseH := 0.56 + (tileRand1-0.5)*0.10 + tilt

	// Edge spalling / chipping driven by wear and high-frequency fracture noise.
	chipNoise := tsltfFBM(u, v, microFreq*2, microFreq*2, 2, seed^0x7103)
	chipMask := tile.bevelMask * tsltfSmoothstep(0.68-0.28*opts.Wear, 0.92-0.20*opts.Wear, chipNoise)

	stoneH := tileBaseH + (cleft-0.5)*0.24 + (grain-0.5)*0.055 + (micro-0.5)*0.025
	stoneH -= tile.bevelMask * 0.11
	stoneH -= chipMask * 0.08

	// Recessed sanded mortar grout.
	groutGrain := tsltfFBM(u, v, microFreq*2, microFreq*2, 3, seed^0x7104)
	groutH := 0.16 + (groutGrain-0.5)*0.06
	height := tsltfClamp01(tsltfLerp(stoneH, groutH, tile.groutMask))

	// Stone color: charcoal base modulated by per-tile tone, cleavage depth, and subtle mineral veins.
	toneShift := (tileRand1 - 0.5) * 0.24
	stoneCol := tsltfMixRGB(pal.dark, pal.base, tsltfClamp01(0.52+toneShift+(cleft-0.5)*0.34))
	stoneCol = tsltfMixRGB(stoneCol, pal.highlight, tsltfClamp01(ledge*0.24+tsltfSmoothstep(0.62, 0.92, cleft)*0.18))
	stoneCol = tsltfMixRGB(stoneCol, pal.dark, tsltfClamp01((1.0-grain)*0.14+(1.0-macroVar)*0.10))

	// Fine quartz/calcite mineral veining.
	veinField := tsltfFBM(u*1.0+0.13, v*1.0+0.27, tsltfMaxInt(6, opts.Repeat*3), tsltfMaxInt(6, opts.Repeat*3), 4, seed^0x7105)
	veinMask := (1.0 - tsltfSmoothstep(0.0, 0.026, math.Abs(veinField-0.5))) * (0.25 + 0.55*tileRand2)
	stoneCol = tsltfMixRGB(stoneCol, pal.vein, veinMask*0.32)

	// Wear: pale dusty scuffing on exposed ridges, chipped pale edges, and crevice dust in riven valleys.
	scuffNoise := tsltfFBM(u, v, microFreq, microFreq, 3, seed^0x7106)
	scuffMask := tsltfWearMask(scuffNoise*0.65+cleft*0.35, opts.Wear) * 0.35
	creviceDust := (1.0 - cleft) * opts.Wear * 0.28
	stoneCol = tsltfMixRGB(stoneCol, pal.highlight, chipMask*0.42+scuffMask*0.25)
	stoneCol = tsltfMixRGB(stoneCol, pal.dust, creviceDust)

	// Grout color: recessed sandy mortar darkened in deep pockets.
	groutCol := tsltfMixRGB(pal.grout, pal.dark, (1.0-groutGrain)*0.32+0.12)
	groutCol = tsltfMixRGB(groutCol, pal.dust, opts.Wear*0.22)
	albedo := tsltfMixRGB(stoneCol, groutCol, tile.groutMask)

	// Roughness: natural cleaved slate satin-matte (0.48..0.74), worn ridges slightly burnished, rough mortar grout.
	stoneRough := 0.58 + (1.0-cleft)*0.12 + (0.5-grain)*0.08 + (tileRand3-0.5)*0.08
	stoneRough -= scuffMask * 0.14
	stoneRough += chipMask*0.12 + creviceDust*0.18
	groutRough := 0.87 + (groutGrain-0.5)*0.09
	roughness := tsltfClamp01(tsltfLerp(stoneRough, groutRough, tile.groutMask))

	// Cavity tracks recessed mortar joints and sharp cleavage ledges.
	cavity := tsltfClamp01(tile.groutMask*0.86 + tile.bevelMask*0.25 + (1.0-cleft)*0.18 + chipMask*0.22)

	return tsltfSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		cavity:    cavity,
	}
}

// tsltfEvalMulticolor synthesizes multi-color autumn rust/teal natural cleft slate pavers.
func tsltfEvalMulticolor(u, v float64, opts tsltfOptions, pal tsltfPalette, seed uint64) tsltfSample {
	tile := tsltfMulticolorTile(u, v, opts.Repeat, seed)
	tileRand1 := tsltfHash1(tile.id, seed^0x8001)
	tileRand2 := tsltfHash1(tile.id, seed^0x8002)
	tileRand3 := tsltfHash1(tile.id, seed^0x8003)

	cleft, ledge, grain := tsltfCleftRelief(tile, 5.5, seed^0x8009)
	microFreq := tsltfMaxInt(12, opts.Repeat*6)
	micro := tsltfFBM(u, v, microFreq, microFreq, 3, seed^0x8101)
	oxideField := tsltfFBM(u, v, tsltfMaxInt(4, opts.Repeat*2), tsltfMaxInt(4, opts.Repeat*2), 4, seed^0x8102)

	// Pronounced natural paver elevation variation and riven flakes.
	tilt := (tileRand2-0.5)*0.09*(tile.localU-0.5) + (tileRand3-0.5)*0.09*(tile.localV-0.5)
	tileBaseH := 0.58 + (tileRand1-0.5)*0.14 + tilt

	chipNoise := tsltfFBM(u, v, microFreq*2, microFreq*2, 2, seed^0x8103)
	chipMask := tile.bevelMask * tsltfSmoothstep(0.62-0.25*opts.Wear, 0.88-0.18*opts.Wear, chipNoise)

	stoneH := tileBaseH + (cleft-0.5)*0.29 + (grain-0.5)*0.065 + (micro-0.5)*0.03
	stoneH -= tile.bevelMask * 0.13
	stoneH -= chipMask * 0.09

	// Wider rustic sandy mortar joints.
	groutGrain := tsltfFBM(u, v, microFreq*2, microFreq*2, 3, seed^0x8104)
	groutH := 0.13 + (groutGrain-0.5)*0.07
	height := tsltfClamp01(tsltfLerp(stoneH, groutH, tile.groutMask))

	// Per-paver mineral family: charcoal-blue, deep teal-green, autumn iron-rust, warm ochre-copper, plum-slate.
	var slabBase tsltfRGB
	switch {
	case tileRand1 < 0.24:
		// Deep blue-charcoal slate
		slabBase = tsltfMixRGB(pal.base, pal.dark, 0.22)
	case tileRand1 < 0.48:
		// Natural teal-green mineral slate
		slabBase = tsltfMixRGB(pal.base, pal.teal, 0.62)
	case tileRand1 < 0.72:
		// Autumn iron-oxide rust/copper slate
		slabBase = tsltfMixRGB(pal.base, pal.oxide, 0.64)
	case tileRand1 < 0.88:
		// Warm golden-ochre weathered slate
		ochre := tsltfRGB{
			r: tsltfClamp01(pal.oxide.r*0.95 + 0.10),
			g: tsltfClamp01(pal.oxide.g*1.15 + 0.08),
			b: tsltfClamp01(pal.oxide.b*0.85 + 0.03),
		}
		slabBase = tsltfMixRGB(pal.base, ochre, 0.56)
	default:
		// Plum-grey metamorphic slate
		plum := tsltfRGB{
			r: tsltfClamp01(pal.base.r + 0.07),
			g: tsltfClamp01(pal.base.g - 0.01),
			b: tsltfClamp01(pal.base.b + 0.04),
		}
		slabBase = plum
	}

	stoneCol := tsltfMixRGB(pal.dark, slabBase, tsltfClamp01(0.62+(cleft-0.5)*0.36))
	// Iron-oxide staining streaks along cleavage terraces.
	rustBand := tsltfSmoothstep(0.46, 0.78, oxideField*0.65+cleft*0.35) * (0.25 + 0.45*tileRand2)
	stoneCol = tsltfMixRGB(stoneCol, pal.oxide, rustBand*0.46)
	// Teal mineral undertones in deeper flakes.
	tealBand := tsltfSmoothstep(0.55, 0.85, (1.0-oxideField)*0.6+(1.0-cleft)*0.4) * (0.20 + 0.35*tileRand3)
	stoneCol = tsltfMixRGB(stoneCol, pal.teal, tealBand*0.34)
	stoneCol = tsltfMixRGB(stoneCol, pal.highlight, ledge*0.22)

	// Weathering: dusty patina, pale chipped edges, earthy crevice grime.
	scuffNoise := tsltfFBM(u, v, microFreq, microFreq, 3, seed^0x8105)
	scuffMask := tsltfWearMask(scuffNoise*0.6+cleft*0.4, opts.Wear) * 0.34
	creviceGrime := (1.0 - cleft) * opts.Wear * 0.30
	stoneCol = tsltfMixRGB(stoneCol, pal.highlight, chipMask*0.38+scuffMask*0.18)
	stoneCol = tsltfMixRGB(stoneCol, pal.dust, creviceGrime)

	// Rustic earthy mortar grout.
	groutCol := tsltfMixRGB(pal.grout, pal.dark, (1.0-groutGrain)*0.35+0.15)
	groutCol = tsltfMixRGB(groutCol, pal.dust, opts.Wear*0.26)
	albedo := tsltfMixRGB(stoneCol, groutCol, tile.groutMask)

	// Roughness: oxidized rust bands are rougher; dense teal/charcoal faces slightly smoother.
	stoneRough := 0.56 + rustBand*0.16 + (1.0-cleft)*0.11 + (0.5-grain)*0.07
	stoneRough -= scuffMask * 0.12
	stoneRough += chipMask*0.14 + creviceGrime*0.16
	groutRough := 0.89 + (groutGrain-0.5)*0.08
	roughness := tsltfClamp01(tsltfLerp(stoneRough, groutRough, tile.groutMask))

	cavity := tsltfClamp01(tile.groutMask*0.92 + tile.bevelMask*0.28 + (1.0-cleft)*0.22 + chipMask*0.24)

	return tsltfSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		cavity:    cavity,
	}
}

// tsltfEvalHoned synthesizes honed matte dark-grey architectural patio slate flagstones.
func tsltfEvalHoned(u, v float64, opts tsltfOptions, pal tsltfPalette, seed uint64) tsltfSample {
	tile := tsltfHonedTile(u, v, opts.Repeat, seed)
	tileRand1 := tsltfHash1(tile.id, seed^0x9001)
	tileRand2 := tsltfHash1(tile.id, seed^0x9002)
	tileRand3 := tsltfHash1(tile.id, seed^0x9003)

	// Subtle ground-down sedimentary ghost bedding (no wild cleft steps).
	cleft, _, grain := tsltfCleftRelief(tile, 2.5, seed^0x9009)
	microFreq := tsltfMaxInt(14, opts.Repeat*6)
	micro := tsltfFBM(u, v, microFreq, microFreq, 3, seed^0x9101)
	bedding := tsltfFBM(u, v, tsltfMaxInt(4, opts.Repeat*2), tsltfMaxInt(6, opts.Repeat*3), 4, seed^0x9102)

	// Faint directional honing striae (fine linear abrasive marks from grinding).
	striae := tsltfFBM(u, v, tsltfMaxInt(6, opts.Repeat*2), microFreq*3, 2, seed^0x9103)

	// Tiny scattered natural mineral pits left after honing.
	pitF1, _, _ := tsltfVoronoi(u, v, microFreq, microFreq, 0.85, seed^0x9104)
	pitMask := (1.0 - tsltfSmoothstep(0.03, 0.11, pitF1)) * tsltfSmoothstep(0.55, 0.85, micro)

	// Flat architectural slab elevation with crisp micro-bevel.
	tileBaseH := 0.72 + (tileRand1-0.5)*0.035
	stoneH := tileBaseH + (cleft-0.5)*0.045 + (grain-0.5)*0.018 + (striae-0.5)*0.010
	stoneH -= pitMask * 0.045
	stoneH -= tile.bevelMask * 0.085

	// Tight, neat architectural grout joint.
	groutGrain := tsltfFBM(u, v, microFreq*2, microFreq*2, 2, seed^0x9105)
	groutH := 0.28 + (groutGrain-0.5)*0.035
	height := tsltfClamp01(tsltfLerp(stoneH, groutH, tile.groutMask))

	// Refined dark-grey honed stone color with ghosted sedimentary clouds.
	toneShift := (tileRand1 - 0.5) * 0.14
	stoneCol := tsltfMixRGB(pal.dark, pal.base, tsltfClamp01(0.58+toneShift+(bedding-0.5)*0.22))
	stoneCol = tsltfMixRGB(stoneCol, pal.highlight, tsltfClamp01((cleft-0.5)*0.16+(striae-0.5)*0.08))
	stoneCol = tsltfMixRGB(stoneCol, pal.dark, pitMask*0.35)

	// Faint hairline calcite veins.
	veinField := tsltfFBM(u+0.31, v+0.19, tsltfMaxInt(6, opts.Repeat*3), tsltfMaxInt(6, opts.Repeat*3), 4, seed^0x9106)
	veinMask := (1.0 - tsltfSmoothstep(0.0, 0.018, math.Abs(veinField-0.5))) * (0.20 + 0.40*tileRand2)
	stoneCol = tsltfMixRGB(stoneCol, pal.vein, veinMask*0.24)

	// Wear: matte foot-traffic scuffs, subtle calcium/dust bloom along edges.
	scuffField := tsltfFBM(u, v, tsltfMaxInt(6, opts.Repeat*2), tsltfMaxInt(6, opts.Repeat*2), 3, seed^0x9107)
	scuffMask := tsltfWearMask(scuffField, opts.Wear) * 0.32
	stoneCol = tsltfMixRGB(stoneCol, pal.dust, scuffMask*0.26+tile.bevelMask*opts.Wear*0.20)

	// Tight dark architectural grout.
	groutCol := tsltfMixRGB(pal.grout, pal.dark, 0.36+(1.0-groutGrain)*0.20)
	groutCol = tsltfMixRGB(groutCol, pal.dust, opts.Wear*0.18)
	albedo := tsltfMixRGB(stoneCol, groutCol, tile.groutMask)

	// Honed satin-matte roughness (0.35..0.52), noticeably smoother than raw cleft slate.
	stoneRough := 0.40 + (0.5-striae)*0.05 + (tileRand3-0.5)*0.05 + (1.0-bedding)*0.05
	stoneRough += scuffMask*0.16 + pitMask*0.22
	groutRough := 0.82 + (groutGrain-0.5)*0.07
	roughness := tsltfClamp01(tsltfLerp(stoneRough, groutRough, tile.groutMask))

	cavity := tsltfClamp01(tile.groutMask*0.72 + tile.bevelMask*0.18 + pitMask*0.35)

	return tsltfSample{
		albedo:    albedo,
		height:    height,
		roughness: roughness,
		cavity:    cavity,
	}
}

func tsltfWearMask(field, wear float64) float64 {
	if wear <= 0.001 {
		return 0
	}
	threshold := tsltfLerp(0.95, 0.28, wear)
	return tsltfSmoothstep(threshold-0.14, threshold+0.14, field) * tsltfClamp01(0.35+0.65*wear)
}

func tsltfVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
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
			jx := 0.5 + (tsltfHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tsltfHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tsltfHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tsltfFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tsltfPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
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

func tsltfPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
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

	n00 := tsltfHash2(uint64(x0), uint64(y0), seed)
	n10 := tsltfHash2(uint64(x1), uint64(y0), seed)
	n01 := tsltfHash2(uint64(x0), uint64(y1), seed)
	n11 := tsltfHash2(uint64(x1), uint64(y1), seed)

	nx0 := tsltfLerp(n00, n10, sx)
	nx1 := tsltfLerp(n01, n11, sx)
	return tsltfLerp(nx0, nx1, sy)
}

func tsltfLocalFBM(x, y float64, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	freq := 1.0
	for i := 0; i < octaves; i++ {
		sum += amp * tsltfValueNoise(x*freq, y*freq, seed+uint64(i)*0x7f4a7c15)
		ampSum += amp
		freq *= 2.0
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tsltfValueNoise(x, y float64, seed uint64) float64 {
	ix := int64(math.Floor(x))
	iy := int64(math.Floor(y))
	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tsltfHash2(uint64(ix), uint64(iy), seed)
	n10 := tsltfHash2(uint64(ix+1), uint64(iy), seed)
	n01 := tsltfHash2(uint64(ix), uint64(iy+1), seed)
	n11 := tsltfHash2(uint64(ix+1), uint64(iy+1), seed)

	nx0 := tsltfLerp(n00, n10, sx)
	nx1 := tsltfLerp(n01, n11, sx)
	return tsltfLerp(nx0, nx1, sy)
}

func tsltfMixID(a, b, c, seed uint64) uint64 {
	h := a*0x9e3779b185ebca87 ^ b*0xc2b2ae3d27d4eb4f ^ c*0x165667b19e3779f9 ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	return h ^ (h >> 31)
}

func tsltfHash1(x, seed uint64) float64 {
	return tsltfHash2(x, 0x517cc1b727220a95, seed)
}

func tsltfHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tsltfMixRGB(a, b tsltfRGB, t float64) tsltfRGB {
	t = tsltfClamp01(t)
	return tsltfRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tsltfLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tsltfClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tsltfSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tsltfClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tsltfToByte(v float64) uint8 {
	v = tsltfClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tsltfMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
