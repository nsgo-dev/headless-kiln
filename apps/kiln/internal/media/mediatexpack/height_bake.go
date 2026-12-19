package mediatexpack

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// HeightBakeOptions configures BakeHeightMaps and BakeHeightMapsFile.
// Use DefaultHeightBakeOptions when overriding fields to zero (such as Tile: false
// or AOStrength: 0); a bare zero-value HeightBakeOptions{} applies all defaults.
type HeightBakeOptions struct {
	Strength             float64
	StrengthSet          bool
	DirectX              bool
	Tile                 bool
	TileSet              bool
	AORadius             int
	AORadiusSet          bool
	AOStrength           float64
	AOStrengthSet        bool
	CurvatureStrength    float64
	CurvatureStrengthSet bool
}

// DefaultHeightBakeOptions returns height-map baking options with all defaults explicitly set.
func DefaultHeightBakeOptions() HeightBakeOptions {
	return HeightBakeOptions{
		Strength:             4.0,
		StrengthSet:          true,
		DirectX:              false,
		Tile:                 true,
		TileSet:              true,
		AORadius:             8,
		AORadiusSet:          true,
		AOStrength:           1.5,
		AOStrengthSet:        true,
		CurvatureStrength:    4.0,
		CurvatureStrengthSet: true,
	}
}

// HeightBakeReport summarizes a completed heightmap-to-PBR surface map bake.
type HeightBakeReport struct {
	Input         string  `json:"input,omitempty"`
	OutDir        string  `json:"outDir,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	NormalPath    string  `json:"normalPath,omitempty"`
	AOPath        string  `json:"aoPath,omitempty"`
	CurvaturePath string  `json:"curvaturePath,omitempty"`
	Strength      float64 `json:"strength"`
	DirectX       bool    `json:"directx"`
	Tile          bool    `json:"tile"`
	MeanAO        float64 `json:"meanAO"`
	MeanCurvature float64 `json:"meanCurvature"`
}

type hbakResolved struct {
	strength          float64
	directX           bool
	tile              bool
	aoRadius          int
	aoStrength        float64
	curvatureStrength float64
}

const hbakAODirections = 16

// BakeHeightMaps synthesizes deterministic CPU tangent-space normal, horizon-based
// ambient occlusion, and discrete Laplacian curvature maps from a heightmap image.
func BakeHeightMaps(src image.Image, opts HeightBakeOptions) (normal, ao, curvature *image.NRGBA, report HeightBakeReport, err error) {
	if src == nil {
		return nil, nil, nil, HeightBakeReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := hbakResolveOptions(opts)
	if err != nil {
		return nil, nil, nil, HeightBakeReport{}, err
	}

	heights, w, h := hbakExtractHeight(src)
	if w <= 0 || h <= 0 {
		return nil, nil, nil, HeightBakeReport{}, fmt.Errorf("media: input image is empty")
	}

	normal = hbakBakeNormal(heights, w, h, cfg.strength, cfg.directX, cfg.tile)
	ao, meanAO := hbakBakeAO(heights, w, h, cfg.strength, cfg.aoRadius, cfg.aoStrength, cfg.tile)
	curvature, meanCurv := hbakBakeCurvature(heights, w, h, cfg.curvatureStrength, cfg.tile)

	report = HeightBakeReport{
		Width:         w,
		Height:        h,
		Strength:      cfg.strength,
		DirectX:       cfg.directX,
		Tile:          cfg.tile,
		MeanAO:        hbakRound6(meanAO),
		MeanCurvature: hbakRound6(meanCurv),
	}
	return normal, ao, curvature, report, nil
}

// BakeHeightMapsFile reads a PNG or JPEG heightmap from inPath, synthesizes normal,
// AO and curvature maps, and atomically writes normal.png, ao.png, curvature.png and
// heightbake.json into outDir.
func BakeHeightMapsFile(inPath, outDir string, opts HeightBakeOptions) (HeightBakeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return HeightBakeReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return HeightBakeReport{}, fmt.Errorf("media: output directory is empty")
	}
	if _, err := hbakResolveOptions(opts); err != nil {
		return HeightBakeReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return HeightBakeReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return HeightBakeReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	normal, ao, curvature, report, err := BakeHeightMaps(src, opts)
	if err != nil {
		return HeightBakeReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return HeightBakeReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}

	normalPath := filepath.Join(outDir, "normal.png")
	aoPath := filepath.Join(outDir, "ao.png")
	curvaturePath := filepath.Join(outDir, "curvature.png")

	if err := mediaexr.WritePNG(normalPath, normal); err != nil {
		return HeightBakeReport{}, err
	}
	if err := mediaexr.WritePNG(aoPath, ao); err != nil {
		return HeightBakeReport{}, err
	}
	if err := mediaexr.WritePNG(curvaturePath, curvature); err != nil {
		return HeightBakeReport{}, err
	}

	report.Input = inPath
	report.OutDir = outDir
	report.NormalPath = normalPath
	report.AOPath = aoPath
	report.CurvaturePath = curvaturePath

	manifestPath := filepath.Join(outDir, "heightbake.json")
	if err := mediaexr.WriteFileAtomic(manifestPath, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(report)
	}); err != nil {
		return HeightBakeReport{}, err
	}

	return report, nil
}

func hbakResolveOptions(opts HeightBakeOptions) (hbakResolved, error) {
	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 4.0
	}
	if err := hbakCheckRange("strength", strength, 0.1, 32.0); err != nil {
		return hbakResolved{}, err
	}

	tile := opts.Tile
	if !opts.TileSet && !tile {
		tile = true
	}

	aoRadius := opts.AORadius
	if !opts.AORadiusSet && aoRadius == 0 {
		aoRadius = 8
	}
	if aoRadius < 1 || aoRadius > 32 {
		return hbakResolved{}, fmt.Errorf("media: ao-radius must be between 1 and 32, got %d", aoRadius)
	}

	aoStrength := opts.AOStrength
	if !opts.AOStrengthSet && aoStrength == 0 {
		aoStrength = 1.5
	}
	if err := hbakCheckRange("ao-strength", aoStrength, 0.0, 4.0); err != nil {
		return hbakResolved{}, err
	}

	curvStrength := opts.CurvatureStrength
	if !opts.CurvatureStrengthSet && curvStrength == 0 {
		curvStrength = 4.0
	}
	if err := hbakCheckRange("curvature-strength", curvStrength, 0.1, 16.0); err != nil {
		return hbakResolved{}, err
	}

	return hbakResolved{
		strength:          strength,
		directX:           opts.DirectX,
		tile:              tile,
		aoRadius:          aoRadius,
		aoStrength:        aoStrength,
		curvatureStrength: curvStrength,
	}, nil
}

func hbakCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func hbakExtractHeight(src image.Image) ([]float64, int, int) {
	if g16, ok := src.(*image.Gray16); ok {
		b := g16.Bounds()
		w, h := b.Dx(), b.Dy()
		if w <= 0 || h <= 0 {
			return nil, w, h
		}
		heights := make([]float64, w*h)
		for y := range h {
			row := y * w
			for x := range w {
				heights[row+x] = float64(g16.Gray16At(b.Min.X+x, b.Min.Y+y).Y) / 65535.0
			}
		}
		return heights, w, h
	}

	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, w, h
	}
	heights := make([]float64, w*h)
	for y := range h {
		sRow := y * in.Stride
		dRow := y * w
		for x := range w {
			off := sRow + x*4
			r := float64(in.Pix[off+0]) / 255.0
			g := float64(in.Pix[off+1]) / 255.0
			b := float64(in.Pix[off+2]) / 255.0
			heights[dRow+x] = 0.2126*r + 0.7152*g + 0.0722*b
		}
	}
	return heights, w, h
}

func hbakIndex(i, n int, tile bool) int {
	if tile {
		m := i % n
		if m < 0 {
			m += n
		}
		return m
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func hbakSampleNearest(heights []float64, w, h, x, y int, tile bool) float64 {
	return heights[hbakIndex(y, h, tile)*w+hbakIndex(x, w, tile)]
}

func hbakSampleBilinear(heights []float64, w, h int, fx, fy float64, tile bool) float64 {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := hbakIndex(x0, w, tile)
	ix1 := hbakIndex(x0+1, w, tile)
	iy0 := hbakIndex(y0, h, tile)
	iy1 := hbakIndex(y0+1, h, tile)

	h00 := heights[iy0*w+ix0]
	h10 := heights[iy0*w+ix1]
	h01 := heights[iy1*w+ix0]
	h11 := heights[iy1*w+ix1]

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty
	return h00*w00 + h10*w10 + h01*w01 + h11*w11
}

// hbakBakeNormal computes a tangent-space normal map using the 3x3 Scharr gradient.
// Image coordinates have +X right and +Y down. In OpenGL tangent space (+X right, +Y up),
// a rising height slope along +X faces -X (R < 128) and along image +Y faces +Y (G > 128).
// Setting directX flips the green channel for DirectX -Y normal conventions.
func hbakBakeNormal(heights []float64, w, h int, strength float64, directX, tile bool) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	ySign := 1.0
	if directX {
		ySign = -1.0
	}

	for y := range h {
		dRow := y * out.Stride
		for x := range w {
			h00 := hbakSampleNearest(heights, w, h, x-1, y-1, tile)
			h10 := hbakSampleNearest(heights, w, h, x, y-1, tile)
			h20 := hbakSampleNearest(heights, w, h, x+1, y-1, tile)
			h01 := hbakSampleNearest(heights, w, h, x-1, y, tile)
			h21 := hbakSampleNearest(heights, w, h, x+1, y, tile)
			h02 := hbakSampleNearest(heights, w, h, x-1, y+1, tile)
			h12 := hbakSampleNearest(heights, w, h, x, y+1, tile)
			h22 := hbakSampleNearest(heights, w, h, x+1, y+1, tile)

			dhx := (3.0*(h20-h00) + 10.0*(h21-h01) + 3.0*(h22-h02)) / 32.0
			dhy := (3.0*(h02-h00) + 10.0*(h12-h10) + 3.0*(h22-h20)) / 32.0

			nx := -dhx * strength
			ny := dhy * strength * ySign
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := dRow + x*4
			out.Pix[off+0] = hbakToU8(nx*0.5 + 0.5)
			out.Pix[off+1] = hbakToU8(ny*0.5 + 0.5)
			out.Pix[off+2] = hbakToU8(nz*0.5 + 0.5)
			out.Pix[off+3] = 255
		}
	}
	return out
}

// hbakBakeAO computes horizon-based ambient occlusion by ray-marching along evenly spaced
// azimuth directions over the heightfield and tracking the maximum horizon elevation angle.
func hbakBakeAO(heights []float64, w, h int, strength float64, radius int, aoStrength float64, tile bool) (*image.NRGBA, float64) {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	dirX := [hbakAODirections]float64{}
	dirY := [hbakAODirections]float64{}
	for d := range hbakAODirections {
		angle := (2.0 * math.Pi * float64(d)) / float64(hbakAODirections)
		dirX[d] = math.Cos(angle)
		dirY[d] = math.Sin(angle)
	}

	attenuation := make([]float64, radius+1)
	maxDist2 := float64((radius + 1) * (radius + 1))
	for r := 1; r <= radius; r++ {
		attenuation[r] = 1.0 - float64(r*r)/maxDist2
	}

	invDirs := 1.0 / float64(hbakAODirections)
	var sumAO float64
	for y := range h {
		dRow := y * out.Stride
		fy := float64(y)
		for x := range w {
			h0 := heights[y*w+x]
			fx := float64(x)

			var occSum float64
			if aoStrength > 0 {
				for d := range hbakAODirections {
					dx, dy := dirX[d], dirY[d]
					var maxHorizon float64
					for r := 1; r <= radius; r++ {
						dist := float64(r)
						hs := hbakSampleBilinear(heights, w, h, fx+dx*dist, fy+dy*dist, tile)
						dh := (hs - h0) * strength
						if dh > 0 {
							sinH := (dh / math.Sqrt(dh*dh+dist*dist)) * attenuation[r]
							if sinH > maxHorizon {
								maxHorizon = sinH
							}
						}
					}
					occSum += maxHorizon
				}
			}

			occ := occSum * invDirs
			aoVal := hbakToU8(1.0 - occ*aoStrength)
			off := dRow + x*4
			out.Pix[off+0] = aoVal
			out.Pix[off+1] = aoVal
			out.Pix[off+2] = aoVal
			out.Pix[off+3] = 255
			sumAO += float64(aoVal) / 255.0
		}
	}
	return out, sumAO / float64(w*h)
}

// hbakBakeCurvature computes discrete isotropic 8-neighbor Laplacian curvature:
// 0.5 is flat, >0.5 is a convex ridge/peak, and <0.5 is a concave cavity/valley.
func hbakBakeCurvature(heights []float64, w, h int, curvatureStrength float64, tile bool) (*image.NRGBA, float64) {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumCurv float64
	for y := range h {
		dRow := y * out.Stride
		for x := range w {
			hc := heights[y*w+x]
			cardinal := hbakSampleNearest(heights, w, h, x-1, y, tile) +
				hbakSampleNearest(heights, w, h, x+1, y, tile) +
				hbakSampleNearest(heights, w, h, x, y-1, tile) +
				hbakSampleNearest(heights, w, h, x, y+1, tile)
			diagonal := hbakSampleNearest(heights, w, h, x-1, y-1, tile) +
				hbakSampleNearest(heights, w, h, x+1, y-1, tile) +
				hbakSampleNearest(heights, w, h, x-1, y+1, tile) +
				hbakSampleNearest(heights, w, h, x+1, y+1, tile)

			avgNeighbors := (4.0*cardinal + diagonal) / 20.0
			curv := 0.5 + curvatureStrength*(hc-avgNeighbors)
			val := hbakToU8(curv)

			off := dRow + x*4
			out.Pix[off+0] = val
			out.Pix[off+1] = val
			out.Pix[off+2] = val
			out.Pix[off+3] = 255
			sumCurv += float64(val) / 255.0
		}
	}
	return out, sumCurv / float64(w*h)
}

func hbakToU8(v float64) uint8 {
	return uint8(math.Round(Clamp01(v) * 255.0))
}

func hbakRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
