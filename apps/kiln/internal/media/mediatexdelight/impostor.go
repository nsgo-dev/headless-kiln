package mediatexdelight

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Octahedral impostor grid and atlas limits and defaults.
const (
	ImpostorMinGrid          = 2
	ImpostorMaxGrid          = 32
	ImpostorDefaultGrid      = 8
	ImpostorMinAtlasSize     = 16
	ImpostorMaxAtlasSize     = 4096
	ImpostorDefaultAtlasSize = 1024

	ImpostorNormalSpaceWorld   = "world"
	ImpostorNormalSpaceTangent = "tangent"
)

// ImpostorSphere records the tight bounding sphere enclosing the baked asset.
type ImpostorSphere struct {
	Center [3]float64 `json:"center"`
	Radius float64    `json:"radius"`
}

// ImpostorShaderParams holds the constants a game shader needs to decode the
// octahedral impostor atlas, reconstruct normals and unpack linear depth.
type ImpostorShaderParams struct {
	GridSize     int        `json:"gridSize"`
	InvGridSize  float64    `json:"invGridSize"`
	Hemisphere   bool       `json:"hemisphere"`
	SphereCenter [3]float64 `json:"sphereCenter"`
	SphereRadius float64    `json:"sphereRadius"`
	DepthNear    float64    `json:"depthNear"`
	DepthFar     float64    `json:"depthFar"`
	NormalSpace  string     `json:"normalSpace,omitempty"`
	UVCellSize   [2]float64 `json:"uvCellSize"`
}

// ImpostorCell describes one baked octahedral view cell in row-major order.
type ImpostorCell struct {
	Row       int        `json:"row"`
	Col       int        `json:"col"`
	OctUV     [2]float64 `json:"octUV"`
	UVRect    [4]float64 `json:"uvRect"`
	Direction [3]float64 `json:"direction"`
}

// ImpostorManifest is the JSON metadata file (impostor.json) written alongside
// an octahedral impostor atlas.
type ImpostorManifest struct {
	Version        int                  `json:"version"`
	Mode           string               `json:"mode"`
	Grid           int                  `json:"grid"`
	Hemisphere     bool                 `json:"hemisphere"`
	AtlasWidth     int                  `json:"atlasWidth"`
	AtlasHeight    int                  `json:"atlasHeight"`
	CellWidth      int                  `json:"cellWidth"`
	CellHeight     int                  `json:"cellHeight"`
	UVCellSize     [2]float64           `json:"uvCellSize"`
	BoundingSphere ImpostorSphere       `json:"boundingSphere"`
	Albedo         string               `json:"albedo"`
	Normal         string               `json:"normal,omitempty"`
	Depth          string               `json:"depth,omitempty"`
	Mesh           string               `json:"mesh,omitempty"`
	ShaderParams   ImpostorShaderParams `json:"shaderParams"`
	Cells          []ImpostorCell       `json:"cells"`
	GOARCH         string               `json:"goarch,omitempty"`
	PixelSHA256    string               `json:"pixelSha256,omitempty"`
}

func signNotZero(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// OctahedralDecode maps normalized octahedral coordinates (u, v) in [0, 1]^2
// to a Y-up unit view direction. When hemi is true, it maps onto the upper
// hemisphere (Y >= 0); when false, it maps onto the full unit sphere.
func OctahedralDecode(u, v float64, hemi bool) [3]float64 {
	ox := u*2 - 1
	oz := v*2 - 1
	var x, y, z float64
	if hemi {
		// Hemi-octahedron: rotate [-1, 1]^2 by 45 degrees into |x| + |z| <= 1, y >= 0.
		x = (ox + oz) * 0.5
		z = (ox - oz) * 0.5
		y = 1 - math.Abs(x) - math.Abs(z)
		if y < 0 {
			y = 0
		}
	} else {
		y = 1 - math.Abs(ox) - math.Abs(oz)
		x, z = ox, oz
		if y < 0 {
			x = (1 - math.Abs(oz)) * signNotZero(ox)
			z = (1 - math.Abs(ox)) * signNotZero(oz)
		}
	}
	length := math.Sqrt(x*x + y*y + z*z)
	if length < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	inv := 1 / length
	return [3]float64{x * inv, y * inv, z * inv}
}

// OctahedralEncode maps a Y-up direction vector to normalized octahedral
// coordinates (u, v) in [0, 1]^2. It is the exact inverse of OctahedralDecode
// on the upper hemisphere (hemi=true) or full unit sphere (hemi=false).
func OctahedralEncode(dir [3]float64, hemi bool) (u, v float64) {
	x, y, z := dir[0], dir[1], dir[2]
	if hemi && y < 0 {
		y = 0
	}
	l1 := math.Abs(x) + math.Abs(y) + math.Abs(z)
	if l1 < 1e-12 {
		return 0.5, 0.5
	}
	px, py, pz := x/l1, y/l1, z/l1
	if hemi {
		ox := px + pz
		oz := px - pz
		return ox*0.5 + 0.5, oz*0.5 + 0.5
	}
	if py < 0 {
		nx := (1 - math.Abs(pz)) * signNotZero(px)
		nz := (1 - math.Abs(px)) * signNotZero(pz)
		px, pz = nx, nz
	}
	return px*0.5 + 0.5, pz*0.5 + 0.5
}

// OctahedralGrid returns the grid*grid octahedral view cells in row-major order.
func OctahedralGrid(grid int, hemi bool) ([]ImpostorCell, error) {
	if grid < ImpostorMinGrid || grid > ImpostorMaxGrid {
		return nil, fmt.Errorf("media: octahedral grid must be between %d and %d, got %d", ImpostorMinGrid, ImpostorMaxGrid, grid)
	}
	cells := make([]ImpostorCell, 0, grid*grid)
	denom := float64(grid - 1)
	step := 1.0 / float64(grid)
	for row := range grid {
		v := float64(row) / denom
		v0 := float64(row) * step
		v1 := float64(row+1) * step
		for col := range grid {
			u := float64(col) / denom
			u0 := float64(col) * step
			u1 := float64(col+1) * step
			dir := OctahedralDecode(u, v, hemi)
			cells = append(cells, ImpostorCell{
				Row:       row,
				Col:       col,
				OctUV:     [2]float64{impostorRound6(u), impostorRound6(v)},
				UVRect:    [4]float64{impostorRound6(u0), impostorRound6(v0), impostorRound6(u1), impostorRound6(v1)},
				Direction: [3]float64{impostorRound6(dir[0]), impostorRound6(dir[1]), impostorRound6(dir[2])},
			})
		}
	}
	return cells, nil
}

// PackAtlasGrid packs cols*rows equal-sized cell images in row-major order into
// a single tightly-packed RGBA atlas image with no gutters.
func PackAtlasGrid(cells []*image.RGBA, cols, rows int) (*image.RGBA, error) {
	if cols < 1 || rows < 1 {
		return nil, fmt.Errorf("media: atlas grid must be at least 1x1, got %dx%d", cols, rows)
	}
	if len(cells) != cols*rows {
		return nil, fmt.Errorf("media: atlas grid %dx%d needs %d cells, got %d", cols, rows, cols*rows, len(cells))
	}
	if cells[0] == nil {
		return nil, errors.New("media: atlas cell 0 is nil")
	}
	cellSize := cells[0].Bounds().Size()
	if cellSize.X <= 0 || cellSize.Y <= 0 {
		return nil, errors.New("media: atlas cell is empty")
	}
	for i, c := range cells {
		if c == nil {
			return nil, fmt.Errorf("media: atlas cell %d is nil", i)
		}
		if c.Bounds().Size() != cellSize {
			return nil, fmt.Errorf("media: atlas cell %d has size %v, want %v", i, c.Bounds().Size(), cellSize)
		}
	}

	atlas := image.NewRGBA(image.Rect(0, 0, cols*cellSize.X, rows*cellSize.Y))
	for row := range rows {
		for col := range cols {
			src := cells[row*cols+col]
			dstRect := image.Rect(
				col*cellSize.X,
				row*cellSize.Y,
				(col+1)*cellSize.X,
				(row+1)*cellSize.Y,
			)
			draw.Draw(atlas, dstRect, src, src.Bounds().Min, draw.Src)
		}
	}
	return atlas, nil
}

// PackBillboardStrip packs rendered billboard views side-by-side in a horizontal
// strip atlas and returns the atlas plus each view's normalized UV rectangle [u0, v0, u1, v1].
func PackBillboardStrip(views []*image.RGBA) (*image.RGBA, [][4]float64, error) {
	if len(views) == 0 {
		return nil, nil, errors.New("media: billboard strip needs at least one view")
	}
	atlas, err := PackAtlasGrid(views, len(views), 1)
	if err != nil {
		return nil, nil, err
	}
	rects := make([][4]float64, len(views))
	step := 1.0 / float64(len(views))
	for i := range views {
		rects[i] = [4]float64{
			impostorRound6(float64(i) * step),
			0,
			impostorRound6(float64(i+1) * step),
			1,
		}
	}
	return atlas, rects, nil
}

// WriteImpostorManifest atomically writes m as indented JSON to path.
func WriteImpostorManifest(path string, m ImpostorManifest) error {
	return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(m)
	})
}

func impostorRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

// ImpostorDepthStraight rewrites a depth cell whose alpha follows the beauty's in place into straight (not premultiplied) depth, keeping its alpha, and gives each empty pixel beside the silhouette the mean depth of its covered neighbours. GPUs filter textures in straight alpha, so a shader reading a filtered depth sample on the silhouette gets the depth of the surface there instead of one pulled toward the empty pixels' zero depth or pushed back by dividing by partial coverage, while its alpha still traces the beauty's silhouette. The cell no longer follows image.RGBA's premultiplied convention: write it through StraightView.
func ImpostorDepthStraight(depth *image.RGBA) {
	b := depth.Bounds()
	w, h := b.Dx(), b.Dy()
	for y := range h {
		row := depth.Pix[y*depth.Stride:]
		for x := range w {
			px := row[x*4 : x*4+4]
			if a := uint32(px[3]); a > 0 {
				for c := range 3 {
					px[c] = uint8(min(255, (uint32(px[c])*255+a/2)/a))
				}
			}
		}
	}
	covered := make([]bool, w*h)
	for y := range h {
		for x := range w {
			covered[y*w+x] = depth.Pix[y*depth.Stride+x*4+3] > 0
		}
	}
	for y := range h {
		for x := range w {
			if covered[y*w+x] {
				continue
			}
			var sum [3]uint32
			var n uint32
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h || !covered[ny*w+nx] {
						continue
					}
					o := ny*depth.Stride + nx*4
					for c := range 3 {
						sum[c] += uint32(depth.Pix[o+c])
					}
					n++
				}
			}
			if n == 0 {
				continue
			}
			o := y*depth.Stride + x*4
			for c := range 3 {
				depth.Pix[o+c] = uint8((sum[c] + n/2) / n)
			}
		}
	}
}

// StraightView returns img, whose pixels hold straight colour as ImpostorDepthStraight leaves them, as the *image.NRGBA they are, sharing its pixels.
func StraightView(img *image.RGBA) *image.NRGBA {
	return &image.NRGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}
}
