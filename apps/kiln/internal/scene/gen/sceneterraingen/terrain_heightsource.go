package sceneterraingen

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/dem"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"golang.org/x/image/tiff"
)

// TerrainHeightmapExtensions lists the heightmap files read as elevation grids rather than images.
var TerrainHeightmapExtensions = []string{".r16", ".raw", ".r32", ".hgt", ".asc", ".tif", ".tiff", ".exr"}

// TerrainHeightSource describes a heightmap read from a RAW or elevation file rather than an image.
type TerrainHeightSource struct {
	Format     string `json:"format"`
	Resolution [2]int `json:"resolution"`
	// Metric heights are in metres, and the terrain's 0 and full height are MinHeight and MaxHeight; otherwise both are fractions of the file's full scale, which the terrain's 0 and full height are.
	Metric    bool    `json:"metric"`
	MinHeight float64 `json:"minHeight"`
	MaxHeight float64 `json:"maxHeight"`
	// CellSize is the [x, z] spacing of samples in metres, when the file gives it; geographic grids convert degrees on a sphere.
	CellSize []float64 `json:"cellSize,omitempty"`
	// SourceCellSize is that spacing in SourceCellUnit, as the file states it.
	SourceCellSize []float64 `json:"sourceCellSize,omitempty"`
	SourceCellUnit string    `json:"sourceCellUnit,omitempty"`
	FilledVoids    int       `json:"filledVoids,omitempty"`
}

// Relief returns the metric height range, or 0 when the heights are not metric.
func (s *TerrainHeightSource) Relief() float64 {
	if s == nil || !s.Metric {
		return 0
	}
	return s.MaxHeight - s.MinHeight
}

// Footprint returns the world size the samples cover at their cell size, or false when the file gives none.
func (s *TerrainHeightSource) Footprint() (float64, float64, bool) {
	if s == nil || len(s.CellSize) != 2 {
		return 0, 0, false
	}
	return s.CellSize[0] * float64(s.Resolution[0]-1), s.CellSize[1] * float64(s.Resolution[1]-1), true
}

// terrainHeightGrid is a heightmap of normalized [0, 1] heights at full precision, which sampleHeightmapImage reads directly; as an image it is 16-bit gray.
type terrainHeightGrid struct {
	cols, rows int
	norm       []float64
}

func (g *terrainHeightGrid) ColorModel() color.Model { return color.Gray16Model }
func (g *terrainHeightGrid) Bounds() image.Rectangle { return image.Rect(0, 0, g.cols, g.rows) }
func (g *terrainHeightGrid) At(x, y int) color.Color {
	if x < 0 || y < 0 || x >= g.cols || y >= g.rows {
		return color.Gray16{}
	}
	return color.Gray16{Y: uint16(math.Round(g.norm[y*g.cols+x] * 65535))}
}

// NormalizedAt returns the sample at x, y in [0, 1] at full precision, which other heightmap readers prefer to the 16-bit gray of At.
func (g *terrainHeightGrid) NormalizedAt(x, y int) float64 {
	return g.norm[y*g.cols+x]
}

// IsTerrainHeightmapGrid reports whether LoadTerrainHeightmap reads path as an elevation grid rather than an image.
func IsTerrainHeightmapGrid(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range TerrainHeightmapExtensions {
		if e == ext {
			return true
		}
	}
	return false
}

// ParseTerrainHeightmapRes parses a -heightmap-res value, `C` or `CxR`, for the heightmap at path into the cols and rows LoadTerrainHeightmap takes; an empty value gives zero, a square RAW file.
func ParseTerrainHeightmapRes(path, res string) (cols, rows int, err error) {
	if res == "" {
		return 0, 0, nil
	}
	s := strings.TrimSpace(strings.ToLower(res))
	a, b, ok := strings.Cut(s, "x")
	if !ok {
		b = a
	}
	cols, err1 := strconv.Atoi(strings.TrimSpace(a))
	rows, err2 := strconv.Atoi(strings.TrimSpace(b))
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("-heightmap-res: want N or NxN with integers, got %q", s)
	}
	if cols <= 0 || rows <= 0 {
		return 0, 0, fmt.Errorf("-heightmap-res must be positive, got %q", res)
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".r16" && ext != ".raw" && ext != ".r32" {
		return 0, 0, fmt.Errorf("-heightmap-res applies to .r16, .raw and .r32 heightmaps, not %s", ext)
	}
	return cols, rows, nil
}

// LoadTerrainHeightmap reads a heightmap: an elevation grid when its extension is one of TerrainHeightmapExtensions, otherwise an 8- or 16-bit image such as a PNG, for which the source is nil. A TIFF that dem.IsImageTIFF calls a plain image, such as an RGB one, is read as an image too. cols and rows give a RAW file's size; zero reads it as a square.
func LoadTerrainHeightmap(path string, cols, rows int) (image.Image, *TerrainHeightSource, error) {
	ext := strings.ToLower(filepath.Ext(path))
	isGrid := IsTerrainHeightmapGrid(path)
	raw := ext == ".r16" || ext == ".raw" || ext == ".r32"
	if (cols != 0 || rows != 0) && !raw {
		return nil, nil, fmt.Errorf("terrain: heightmap %s: a size applies only to .r16, .raw and .r32 files", path)
	}
	if !isGrid {
		img, err := loadTerrainHeightImage(path)
		return img, nil, err
	}
	g, img, err := loadTerrainGrid(path, ext, cols, rows)
	if err != nil || img != nil {
		return img, nil, err
	}
	img, src := terrainGridHeightmap(g)
	return img, src, nil
}

// LoadTerrainGrid reads the elevation grid at path, as LoadTerrainHeightmap does, keeping its heights, cell size and georeference as the file gives them. A file LoadTerrainHeightmap reads as an image is an error.
func LoadTerrainGrid(path string) (*dem.Grid, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if !IsTerrainHeightmapGrid(path) {
		return nil, fmt.Errorf("terrain: heightmap %s: want an elevation grid (%s)", path, strings.Join(TerrainHeightmapExtensions, ", "))
	}
	g, img, err := loadTerrainGrid(path, ext, 0, 0)
	if err != nil {
		return nil, err
	}
	if img != nil {
		return nil, fmt.Errorf("terrain: heightmap %s is a plain image TIFF, not an elevation grid", path)
	}
	return g, nil
}

// loadTerrainGrid decodes the grid file at path, or the image a plain TIFF holds.
func loadTerrainGrid(path, ext string, cols, rows int) (*dem.Grid, image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("terrain: open heightmap %s: %w", path, err)
	}
	var g *dem.Grid
	switch ext {
	case ".r16":
		g, err = dem.DecodeRaw16(data, cols, rows, dem.FormatR16)
	case ".raw":
		g, err = dem.DecodeRaw16(data, cols, rows, dem.FormatUnityRaw)
	case ".r32":
		g, err = dem.DecodeRaw32(data, cols, rows)
	case ".hgt":
		g, err = dem.DecodeHGT(data, path)
	case ".asc":
		g, err = dem.DecodeASC(data)
	case ".tif", ".tiff":
		if dem.IsImageTIFF(data) {
			img, err := tiff.Decode(bytes.NewReader(data))
			if err != nil {
				return nil, nil, fmt.Errorf("terrain: decode heightmap %s: %w", path, err)
			}
			return nil, img, nil
		}
		g, err = dem.DecodeGeoTIFF(data)
	case ".exr":
		g, err = decodeTerrainEXR(data)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("terrain: decode heightmap %s: %w", path, err)
	}
	return g, nil, nil
}

func loadTerrainHeightImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("terrain: open heightmap %s: %w", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("terrain: decode heightmap %s: %w", path, err)
	}
	return img, nil
}

// decodeTerrainEXR reads heights in metres from an OpenEXR file's only channel, or its Y or R channel.
func decodeTerrainEXR(data []byte) (*dem.Grid, error) {
	w, h, chans, err := mediaexr.DecodeMultiLayerEXR(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var plane []float32
	switch {
	case len(chans) == 1:
		for _, p := range chans {
			plane = p
		}
	case chans["Y"] != nil:
		plane = chans["Y"]
	case chans["R"] != nil:
		plane = chans["R"]
	default:
		return nil, fmt.Errorf("EXR has %d channels and none is Y or R", len(chans))
	}
	if w < 2 || h < 2 || w*h > dem.MaxSamples {
		return nil, fmt.Errorf("EXR size %dx%d is outside 2x2 to %d samples", w, h, dem.MaxSamples)
	}
	g := &dem.Grid{Format: "exr", Cols: w, Rows: h, Heights: make([]float64, w*h), Metric: true}
	for i, v := range plane {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return nil, fmt.Errorf("EXR sample %d is not finite", i)
		}
		g.Heights[i] = float64(v)
	}
	return g, nil
}

// terrainGridHeightmap normalizes a grid into a heightmap: metric heights span their own range, others their full scale.
func terrainGridHeightmap(g *dem.Grid) (image.Image, *TerrainHeightSource) {
	lo, hi := g.Range()
	base, span := lo, hi-lo
	if !g.Metric {
		base, span = 0, g.Full
	}
	img := &terrainHeightGrid{cols: g.Cols, rows: g.Rows, norm: make([]float64, len(g.Heights))}
	if span > 0 {
		for i, h := range g.Heights {
			img.norm[i] = min(max((h-base)/span, 0), 1)
		}
	}
	src := &TerrainHeightSource{
		Format:      g.Format,
		Resolution:  [2]int{g.Cols, g.Rows},
		Metric:      g.Metric,
		MinHeight:   scenescatter.Round6(lo),
		MaxHeight:   scenescatter.Round6(hi),
		FilledVoids: g.Filled,
	}
	if !g.Metric {
		src.MinHeight, src.MaxHeight = scenescatter.Round6(lo/g.Full), scenescatter.Round6(hi/g.Full)
	}
	if g.CellUnit != "" {
		src.SourceCellSize, src.SourceCellUnit = []float64{g.CellX, g.CellY}, g.CellUnit
	}
	if x, y, ok := g.CellMetres(); ok {
		src.CellSize = []float64{scenescatter.Round6(x), scenescatter.Round6(y)}
	}
	return img, src
}
