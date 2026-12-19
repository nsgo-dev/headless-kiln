package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// CausticStyle names a seamless tileable, time-looping caustic and water-normal preset.
type CausticStyle string

const (
	CausticStylePool  CausticStyle = "pool"
	CausticStyleOcean CausticStyle = "ocean"
	CausticStyleMagic CausticStyle = "magic"
	CausticStyleLava  CausticStyle = "lava"
)

const (
	DefaultCausticStyle          = CausticStylePool
	DefaultCausticCols           = 4
	DefaultCausticRows           = 4
	DefaultCausticFrameSize      = 128
	DefaultCausticFPS            = 24
	DefaultCausticScale          = 1
	DefaultCausticDispersion     = 0.2
	DefaultCausticNormalStrength = 2.5
	DefaultCausticSeed           = int64(1)
	MinCausticGrid               = 1
	MaxCausticGrid               = 16
	MinCausticFrameSize          = 16
	MaxCausticFrameSize          = 1024
	MaxCausticSheetEdge          = 8192
	MinCausticScale              = 1
	MaxCausticScale              = 16
)

// CausticStyles returns all supported caustic flipbook style names in stable order.
func CausticStyles() []string {
	return []string{
		string(CausticStylePool),
		string(CausticStyleOcean),
		string(CausticStyleMagic),
		string(CausticStyleLava),
	}
}

// ParseCausticStyle validates and normalizes a caustic style preset name.
func ParseCausticStyle(raw string) (CausticStyle, error) {
	s := CausticStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case CausticStylePool, CausticStyleOcean, CausticStyleMagic, CausticStyleLava:
		return s, nil
	default:
		return "", fmt.Errorf("unknown caustic style %q (want %s)", raw, strings.Join(CausticStyles(), ", "))
	}
}

// CausticOptions configures seamless tileable, time-looping caustic and water-normal flipbook baking.
type CausticOptions struct {
	Style          CausticStyle // preset style (empty defaults to DefaultCausticStyle)
	Cols           int          // columns in flipbook grid (0 defaults to DefaultCausticCols)
	Rows           int          // rows in flipbook grid (0 defaults to DefaultCausticRows)
	FrameSize      int          // square frame resolution in pixels (0 defaults to DefaultCausticFrameSize)
	Scale          int          // integer spatial tiling frequency multiplier (0 defaults to DefaultCausticScale)
	Dispersion     float64      // RGB chromatic dispersion strength in [0, 1]
	NormalStrength float64      // tangent-space normal slope multiplier (0 defaults to DefaultCausticNormalStrength)
	Seed           int64        // deterministic integer seed
	WithHeight     bool         // also synthesize grayscale wave height/foam flipbook
}

// CausticManifest is written to caustics.json alongside the baked flipbook textures.
type CausticManifest struct {
	Style               CausticStyle `json:"style"`
	Cols                int          `json:"cols"`
	Rows                int          `json:"rows"`
	Frames              int          `json:"frames"`
	FrameSize           int          `json:"frameSize"`
	Width               int          `json:"width"`
	Height              int          `json:"height"`
	FPS                 int          `json:"fps"`
	Scale               int          `json:"scale"`
	Seed                int64        `json:"seed"`
	NormalStrength      float64      `json:"normalStrength"`
	Tileable            bool         `json:"tileable"`
	Loopable            bool         `json:"loopable"`
	ChromaticDispersion float64      `json:"chromaticDispersion"`
	Caustics            string       `json:"caustics"`
	WaterNormal         string       `json:"waterNormal"`
	WaterHeight         string       `json:"waterHeight,omitempty"`
}

// CausticResult holds the baked seamless flipbook sheets and resolved metadata.
type CausticResult struct {
	Style          CausticStyle
	Cols           int
	Rows           int
	Frames         int
	FrameSize      int
	Width          int
	Height         int
	Scale          int
	Dispersion     float64
	NormalStrength float64
	Seed           int64
	Caustics       *image.NRGBA
	WaterNormal    *image.NRGBA
	WaterHeight    *image.Gray
}

// BakeCaustics synthesizes deterministic, 100% X/Y tileable and time-looping caustic light-web
// and OpenGL (+Y-up) water surface normal-map flipbook sheets on the torus T^2 x S^1.
func BakeCaustics(opts CausticOptions) (*CausticResult, error) {
	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultCausticStyle
	} else {
		var err error
		style, err = ParseCausticStyle(string(style))
		if err != nil {
			return nil, err
		}
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultCausticCols
	}
	rows := opts.Rows
	if rows == 0 {
		rows = DefaultCausticRows
	}
	if cols < MinCausticGrid || cols > MaxCausticGrid || rows < MinCausticGrid || rows > MaxCausticGrid {
		return nil, fmt.Errorf("grid dimensions must be between %d and %d, got %dx%d", MinCausticGrid, MaxCausticGrid, cols, rows)
	}

	frameSize := opts.FrameSize
	if frameSize == 0 {
		frameSize = DefaultCausticFrameSize
	}
	if frameSize < MinCausticFrameSize || frameSize > MaxCausticFrameSize {
		return nil, fmt.Errorf("frame size must be between %d and %d, got %d", MinCausticFrameSize, MaxCausticFrameSize, frameSize)
	}

	width := cols * frameSize
	height := rows * frameSize
	if width > MaxCausticSheetEdge || height > MaxCausticSheetEdge {
		return nil, fmt.Errorf("flipbook sheet %dx%d exceeds maximum %dx%d", width, height, MaxCausticSheetEdge, MaxCausticSheetEdge)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultCausticScale
	}
	if scale < MinCausticScale || scale > MaxCausticScale {
		return nil, fmt.Errorf("scale must be between %d and %d, got %d", MinCausticScale, MaxCausticScale, scale)
	}

	dispersion := opts.Dispersion
	if math.IsNaN(dispersion) || math.IsInf(dispersion, 0) || dispersion < 0 || dispersion > 1 {
		return nil, fmt.Errorf("dispersion must be between 0 and 1, got %v", opts.Dispersion)
	}

	normalStrength := opts.NormalStrength
	if normalStrength == 0 {
		normalStrength = DefaultCausticNormalStrength
	}
	if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength <= 0 {
		return nil, fmt.Errorf("normal-strength must be > 0, got %v", opts.NormalStrength)
	}

	frames := cols * rows
	causticsImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	normalImg := image.NewNRGBA(image.Rect(0, 0, width, height))
	var heightImg *image.Gray
	if opts.WithHeight {
		heightImg = image.NewGray(image.Rect(0, 0, width, height))
	}

	baseSeed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invFrame := 1.0 / float64(frameSize)
	frameHeights := make([]float64, frameSize*frameSize)

	for f := range frames {
		// Exact periodic phase t in [0, 1): frame N wraps smoothly back to frame 0.
		t := float64(f) / float64(frames)
		ox := (f % cols) * frameSize
		oy := (f / cols) * frameSize

		for py := range frameSize {
			v := (float64(py) + 0.5) * invFrame
			cRow := (oy + py) * causticsImg.Stride
			hRow := py * frameSize
			var ghRow int
			if heightImg != nil {
				ghRow = (oy + py) * heightImg.Stride
			}
			for px := range frameSize {
				u := (float64(px) + 0.5) * invFrame
				r, g, b, h := evalCausticPixel(style, u, v, t, scale, dispersion, baseSeed)

				off := cRow + (ox+px)*4
				causticsImg.Pix[off+0] = mediatexpack.QuantizeU8(r)
				causticsImg.Pix[off+1] = mediatexpack.QuantizeU8(g)
				causticsImg.Pix[off+2] = mediatexpack.QuantizeU8(b)
				causticsImg.Pix[off+3] = 255

				frameHeights[hRow+px] = h
				if heightImg != nil {
					heightImg.Pix[ghRow+ox+px] = mediatexpack.QuantizeU8(h)
				}
			}
		}

		writePeriodicFrameNormals(normalImg, ox, oy, frameSize, frameHeights, normalStrength)
	}

	return &CausticResult{
		Style:          style,
		Cols:           cols,
		Rows:           rows,
		Frames:         frames,
		FrameSize:      frameSize,
		Width:          width,
		Height:         height,
		Scale:          scale,
		Dispersion:     dispersion,
		NormalStrength: normalStrength,
		Seed:           opts.Seed,
		Caustics:       causticsImg,
		WaterNormal:    normalImg,
		WaterHeight:    heightImg,
	}, nil
}

// writePeriodicFrameNormals computes OpenGL (+Y-up) tangent-space unit normals for one
// frameSize x frameSize flipbook cell using a 3x3 Sobel filter that wraps periodically
// within the cell so every frame tiles seamlessly in X and Y.
func writePeriodicFrameNormals(dst *image.NRGBA, ox, oy, size int, heights []float64, strength float64) {
	slopeScale := strength * float64(size) / 128.0
	for y := range size {
		ym := (y - 1 + size) % size
		yp := (y + 1) % size
		rowM := ym * size
		rowC := y * size
		rowP := yp * size
		dstRow := (oy + y) * dst.Stride
		for x := range size {
			xm := (x - 1 + size) % size
			xp := (x + 1) % size

			tl := heights[rowM+xm]
			tc := heights[rowM+x]
			tr := heights[rowM+xp]
			ml := heights[rowC+xm]
			mr := heights[rowC+xp]
			bl := heights[rowP+xm]
			bc := heights[rowP+x]
			br := heights[rowP+xp]

			gx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.25
			gy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.25

			nx := -gx * slopeScale
			ny := gy * slopeScale // OpenGL +Y-up (image y increases downward)
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := dstRow + (ox+x)*4
			dst.Pix[off+0] = mediatexpack.QuantizeU8(nx*0.5 + 0.5)
			dst.Pix[off+1] = mediatexpack.QuantizeU8(ny*0.5 + 0.5)
			dst.Pix[off+2] = mediatexpack.QuantizeU8(nz*0.5 + 0.5)
			dst.Pix[off+3] = 255
		}
	}
}

// evalCausticPixel evaluates RGB caustic intensity and matching water surface height on T^2 x S^1.
func evalCausticPixel(style CausticStyle, u, v, t float64, scale int, dispersion float64, seed uint64) (r, g, b, h float64) {
	cG, hVal := evalCausticScalarAndHeight(style, u, v, t, scale, seed)
	cR := cG
	cB := cG
	if dispersion > 0 {
		// Chromatic prism shift along a fixed periodic direction preserves exact T^2 x S^1 periodicity.
		du := dispersion * 0.016
		dv := dispersion * 0.009
		cR, _ = evalCausticScalarAndHeight(style, u+du, v+dv, t, scale, seed)
		cB, _ = evalCausticScalarAndHeight(style, u-du, v-dv, t, scale, seed)
	}
	r, g, b = shadeCausticStyle(style, cR, cG, cB)
	return r, g, b, mediatexpack.Clamp01(hVal)
}

func evalCausticScalarAndHeight(style CausticStyle, u, v, t float64, scale int, seed uint64) (caustic, height float64) {
	switch style {
	case CausticStylePool:
		return evalPoolCaustics(u, v, t, scale, seed)
	case CausticStyleOcean:
		return evalOceanCaustics(u, v, t, scale, seed)
	case CausticStyleMagic:
		return evalMagicCaustics(u, v, t, scale, seed)
	case CausticStyleLava:
		return evalLavaCaustics(u, v, t, scale, seed)
	default:
		return evalPoolCaustics(u, v, t, scale, seed)
	}
}

// shadeCausticStyle maps per-channel caustic intensities into the style's luminous palette.
func shadeCausticStyle(style CausticStyle, cR, cG, cB float64) (r, g, b float64) {
	cR = mediatexpack.Clamp01(cR)
	cG = mediatexpack.Clamp01(cG)
	cB = mediatexpack.Clamp01(cB)
	switch style {
	case CausticStylePool:
		// Crisp bright aqua-cyan swimming pool caustic web with hot white filaments.
		hotR := math.Pow(cR, 2.2)
		hotG := math.Pow(cG, 2.2)
		hotB := math.Pow(cB, 2.2)
		r = mediatexpack.Clamp01(0.02 + 0.42*cR + 0.68*hotR)
		g = mediatexpack.Clamp01(0.11 + 0.68*cG + 0.34*hotG)
		b = mediatexpack.Clamp01(0.18 + 0.72*cB + 0.24*hotB)
	case CausticStyleOcean:
		// Broad sunlit turquoise-blue ocean floor light bands.
		hotR := math.Pow(cR, 2.0)
		hotG := math.Pow(cG, 2.0)
		hotB := math.Pow(cB, 2.0)
		r = mediatexpack.Clamp01(0.01 + 0.34*cR + 0.62*hotR)
		g = mediatexpack.Clamp01(0.09 + 0.64*cG + 0.38*hotG)
		b = mediatexpack.Clamp01(0.16 + 0.74*cB + 0.22*hotB)
	case CausticStyleMagic:
		// Ethereal arcane violet-cyan energy ripples with radiant white-magenta cores.
		hotR := math.Pow(cR, 1.9)
		hotG := math.Pow(cG, 2.1)
		hotB := math.Pow(cB, 1.8)
		r = mediatexpack.Clamp01(0.06 + 0.56*cR + 0.48*hotR)
		g = mediatexpack.Clamp01(0.03 + 0.46*cG + 0.54*hotG)
		b = mediatexpack.Clamp01(0.14 + 0.78*cB + 0.24*hotB)
	case CausticStyleLava:
		// Dark cooled basalt crust with glowing incandescent orange-yellow magma veins.
		hotR := math.Pow(cR, 1.2)
		hotG := math.Pow(cG, 2.1)
		hotB := math.Pow(cB, 3.6)
		r = mediatexpack.Clamp01(0.06 + 0.94*hotR)
		g = mediatexpack.Clamp01(0.02 + 0.88*hotG)
		b = mediatexpack.Clamp01(0.01 + 0.72*hotB)
	default:
		r, g, b = cR, cG, cB
	}
	return r, g, b
}

// --- 1. POOL: sharp bright Voronoi caustic filaments + rippling pool surface ---

func evalPoolCaustics(u, v, t float64, scale int, seed uint64) (caustic, height float64) {
	// Gentle periodic 3D refractive domain warp on T^2 x S^1.
	wp := 2 * scale
	wu := (periodicFBM3D(u*float64(wp), v*float64(wp), t*2.0, wp, wp, 2, 2, seed^0x1011) - 0.5) * 0.045
	wv := (periodicFBM3D(u*float64(wp)+0.5, v*float64(wp)+0.5, t*2.0, wp, wp, 2, 2, seed^0x1022) - 0.5) * 0.045

	u1, v1 := u+wu, v+wv

	// Two counter-orbiting periodic Voronoi edge networks produce realistic intersecting caustic webs.
	edge1, dome1 := periodicVoronoiTorus(u1, v1, t, 1, 4*scale, seed^0x1101)
	edge2, dome2 := periodicVoronoiTorus(u1+0.31, v1+0.47, t, -1, 6*scale, seed^0x1102)

	web1 := math.Pow(1.0-Smoothstep(0.0, 0.24, edge1), 2.6)
	web2 := math.Pow(1.0-Smoothstep(0.0, 0.26, edge2), 2.4)
	// Bright intersection nodes where two refracted filaments cross.
	caustic = mediatexpack.Clamp01(web1*0.72 + web2*0.46 + web1*web2*0.65)

	// Matching smooth pool surface wave height (periodic waves + cellular wavelets).
	waves := periodicWaveSum(u, v, t, scale, poolWaves[:], seed^0x1103)
	height = mediatexpack.Clamp01(0.50 + 0.26*waves + 0.16*(dome1-0.5) + 0.08*(dome2-0.5))
	return caustic, height
}

// --- 2. OCEAN: broad layered Gerstner-like wave interference caustics ---

func evalOceanCaustics(u, v, t float64, scale int, seed uint64) (caustic, height float64) {
	// Evaluate multi-directional periodic Gerstner-like wave train on T^2 x S^1.
	var hSum, focusSum, normH, normF float64
	for i, w := range oceanWaves {
		kx := float64(w.kx * scale)
		ky := float64(w.ky * scale)
		kt := float64(w.kt)
		phi := HashFloat(uint64(i+1), 0x2201, seed) * 2.0 * math.Pi
		theta := 2.0*math.Pi*(kx*u+ky*v+kt*t) + phi

		// Trochoidal / Gerstner sharpening: sharper crests, broader troughs.
		s := math.Sin(theta)
		c := math.Cos(theta)
		trochoid := s + 0.24*w.steep*(c*c-0.5)

		hSum += w.amp * trochoid
		normH += w.amp

		// Refractive caustic focusing peaks along wave convergence bands.
		band := math.Pow(0.5+0.5*math.Sin(theta+0.35*c), 3.0)
		focusSum += w.amp * band
		normF += w.amp
	}

	waveH := 0.5
	waveFocus := 0.5
	if normH > 0 {
		waveH = mediatexpack.Clamp01(0.5 + 0.42*(hSum/normH))
		waveFocus = mediatexpack.Clamp01(focusSum / normF)
	}

	// Secondary refracted Voronoi web modulated by the broad ocean wave bands.
	edge, _ := periodicVoronoiTorus(u+0.03*(waveH-0.5), v-0.03*(waveH-0.5), t, 1, 3*scale, seed^0x2202)
	filaments := math.Pow(1.0-Smoothstep(0.0, 0.34, edge), 2.1)

	// Fine periodic capillary chop for crisp water normal detail.
	chopP := 6 * scale
	chop := periodicFBM3D(u*float64(chopP), v*float64(chopP), t*2.0, chopP, chopP, 2, 2, seed^0x2203)

	caustic = mediatexpack.Clamp01(math.Pow(waveFocus, 1.35)*0.68 + filaments*0.52 + waveFocus*filaments*0.42)
	height = mediatexpack.Clamp01(waveH*0.76 + chop*0.24)
	return caustic, height
}

// --- 3. MAGIC: ethereal glowing arcane energy ripples ---

func evalMagicCaustics(u, v, t float64, scale int, seed uint64) (caustic, height float64) {
	// Swirling periodic 3D FBM domain warp on T^2 x S^1.
	wp := 3 * scale
	warpU := (periodicFBM3D(u*float64(wp), v*float64(wp), t*2.0, wp, wp, 2, 3, seed^0x3301) - 0.5) * 0.11
	warpV := (periodicFBM3D(u*float64(wp)+1.3, v*float64(wp)+0.7, t*2.0, wp, wp, 2, 3, seed^0x3302) - 0.5) * 0.11

	// Periodic interference harmonics create ethereal energy ripples.
	ripples := periodicWaveSum(u+warpU*0.6, v+warpV*0.6, t, scale, magicWaves[:], seed^0x3303)
	rippleRidge := math.Pow(1.0-math.Abs(ripples), 3.2)

	// Counter-rotating arcane Voronoi lattice.
	edge1, dome1 := periodicVoronoiTorus(u+warpU, v+warpV, t, 1, 3*scale, seed^0x3304)
	edge2, _ := periodicVoronoiTorus(u-warpU*0.7+0.25, v-warpV*0.7+0.5, t, -2, 5*scale, seed^0x3305)
	arc1 := math.Pow(1.0-Smoothstep(0.0, 0.28, edge1), 2.2)
	arc2 := math.Pow(1.0-Smoothstep(0.0, 0.25, edge2), 2.5)

	caustic = mediatexpack.Clamp01(rippleRidge*0.55 + arc1*0.58 + arc2*0.36 + rippleRidge*arc1*0.45)
	height = mediatexpack.Clamp01(0.50 + 0.28*ripples + 0.14*(dome1-0.5) + 0.08*(arc1-0.5))
	return caustic, height
}

// --- 4. LAVA: slow viscous glowing magma veins + cooled basalt crust ---

func evalLavaCaustics(u, v, t float64, scale int, seed uint64) (caustic, height float64) {
	// Slow viscous periodic 3D FBM drift (temporal period 1 for sluggish magma flow).
	wp := 3 * scale
	warpU := (periodicFBM3D(u*float64(wp), v*float64(wp), t*1.0, wp, wp, 1, 3, seed^0x4401) - 0.5) * 0.09
	warpV := (periodicFBM3D(u*float64(wp)+0.7, v*float64(wp)+1.1, t*1.0, wp, wp, 1, 3, seed^0x4402) - 0.5) * 0.09

	// Primary crust plates + secondary fissure veins.
	edge1, dome1 := periodicVoronoiTorus(u+warpU, v+warpV, t, 1, 3*scale, seed^0x4403)
	edge2, _ := periodicVoronoiTorus(u+warpU*0.5+0.41, v+warpV*0.5+0.19, t, -1, 6*scale, seed^0x4404)

	// Molten veins glow brightly in the cracks between cooled basalt plates.
	vein1 := math.Pow(1.0-Smoothstep(0.0, 0.24, edge1), 2.0)
	vein2 := math.Pow(1.0-Smoothstep(0.0, 0.18, edge2), 2.6)
	pulse := 0.88 + 0.12*math.Sin(2.0*math.Pi*t+HashFloat(1, 2, seed)*2.0*math.Pi)

	caustic = mediatexpack.Clamp01((vein1*0.86 + vein2*0.40) * pulse)

	// Crust plates sit high with rocky micro-relief; magma cracks are recessed channels.
	rockP := 8 * scale
	rock := periodicFBM3D(u*float64(rockP), v*float64(rockP), t*1.0, rockP, rockP, 1, 3, seed^0x4405)
	crustMask := Smoothstep(0.06, 0.26, edge1)
	crustH := 0.48 + 0.28*dome1 + 0.18*rock
	magmaH := 0.14 + 0.08*rock
	height = mediatexpack.Clamp01(Lerp(magmaH, crustH, crustMask))
	return caustic, height
}

// --- Periodic T^2 x S^1 primitives ---

type periodicWave struct {
	kx, ky int     // integer spatial wavevector (exact [0,1)^2 periodicity)
	kt     int     // integer temporal frequency (exact [0,1) loop periodicity)
	amp    float64 // relative amplitude
	steep  float64 // trochoidal crest steepness
}

var poolWaves = [5]periodicWave{
	{kx: 2, ky: 1, kt: 1, amp: 0.34, steep: 0.3},
	{kx: -1, ky: 3, kt: 1, amp: 0.26, steep: 0.3},
	{kx: 3, ky: -2, kt: -2, amp: 0.18, steep: 0.25},
	{kx: -3, ky: -1, kt: 2, amp: 0.13, steep: 0.2},
	{kx: 1, ky: 4, kt: -1, amp: 0.09, steep: 0.2},
}

var oceanWaves = [6]periodicWave{
	{kx: 1, ky: 2, kt: 1, amp: 0.34, steep: 0.85},
	{kx: -2, ky: 1, kt: 1, amp: 0.28, steep: 0.75},
	{kx: 2, ky: -1, kt: -1, amp: 0.18, steep: 0.65},
	{kx: 3, ky: 2, kt: 2, amp: 0.10, steep: 0.55},
	{kx: -1, ky: -3, kt: 2, amp: 0.06, steep: 0.50},
	{kx: 4, ky: -2, kt: -2, amp: 0.04, steep: 0.45},
}

var magicWaves = [5]periodicWave{
	{kx: 2, ky: 2, kt: 1, amp: 0.30, steep: 0.4},
	{kx: -2, ky: 2, kt: -1, amp: 0.30, steep: 0.4},
	{kx: 3, ky: 0, kt: 2, amp: 0.18, steep: 0.3},
	{kx: 0, ky: 3, kt: -2, amp: 0.18, steep: 0.3},
	{kx: 1, ky: -4, kt: 1, amp: 0.10, steep: 0.2},
}

func periodicWaveSum(u, v, t float64, scale int, waves []periodicWave, seed uint64) float64 {
	var sum, norm float64
	for i, w := range waves {
		kx := float64(w.kx * scale)
		ky := float64(w.ky * scale)
		kt := float64(w.kt)
		phi := HashFloat(uint64(i+1), 0x9901, seed) * 2.0 * math.Pi
		theta := 2.0*math.Pi*(kx*u+ky*v+kt*t) + phi
		sum += w.amp * math.Sin(theta)
		norm += w.amp
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// periodicVoronoiTorus evaluates an animated periodic Voronoi partition on T^2 x S^1.
// Feature points orbit smoothly on closed circles with integer temporal frequency kt,
// returning exact Euclidean distance to the nearest Voronoi cell boundary (edgeDist in [0,1])
// and a smooth dome height (dome in [0,1]) with zero spatial or temporal seams.
func periodicVoronoiTorus(u, v, t float64, kt, cells int, seed uint64) (edgeDist, dome float64) {
	// Seed-derived toroidal phase offset prevents Voronoi cell borders from aligning with tile edges u=0, v=0.
	offU := HashFloat(0x51a7, 1, seed)
	offV := HashFloat(0x51a7, 2, seed)
	fx := (u + offU) * float64(cells)
	fy := (v + offV) * float64(cells)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	var pts [9][2]float64
	bestIdx := 0
	minDistSq := math.MaxFloat64
	omega := 2.0 * math.Pi * float64(kt) * t

	k := 0
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wx := ModPos(cx, cells)
			wy := ModPos(cy, cells)

			px0 := HashFloat(uint64(wx), uint64(wy)*31+1, seed)
			py0 := HashFloat(uint64(wx), uint64(wy)*31+2, seed)
			phase := HashFloat(uint64(wx), uint64(wy)*31+3, seed) * 2.0 * math.Pi
			orbitR := 0.12 + 0.14*HashFloat(uint64(wx), uint64(wy)*31+4, seed)

			ptX := float64(cx) + 0.5 + (px0-0.5)*0.34 + orbitR*math.Cos(omega+phase) - fx
			ptY := float64(cy) + 0.5 + (py0-0.5)*0.34 + orbitR*math.Sin(omega+phase) - fy
			pts[k] = [2]float64{ptX, ptY}
			dSq := ptX*ptX + ptY*ptY
			if dSq < minDistSq {
				minDistSq = dSq
				bestIdx = k
			}
			k++
		}
	}

	v1 := pts[bestIdx]
	minEdge := math.MaxFloat64
	for i := range 9 {
		if i == bestIdx {
			continue
		}
		vj := pts[i]
		diffX := vj[0] - v1[0]
		diffY := vj[1] - v1[1]
		lenDiff := math.Hypot(diffX, diffY)
		if lenDiff <= 1e-12 {
			continue
		}
		midX := 0.5 * (v1[0] + vj[0])
		midY := 0.5 * (v1[1] + vj[1])
		d := (midX*diffX + midY*diffY) / lenDiff
		if d < minEdge {
			minEdge = d
		}
	}
	if minEdge < 0 {
		minEdge = 0
	}

	centerDist := math.Sqrt(minDistSq)
	dome = math.Sqrt(mediatexpack.Clamp01(1.0 - centerDist*centerDist*0.75))
	return mediatexpack.Clamp01(minEdge * 2.0), dome
}
