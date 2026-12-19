package sceneterraingen

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// Erosion data maps record where erosion acted, as Gaea's Erosion2 Flow, Wear and Deposits outputs and World Machine's flow, wear and deposition channels do, so splat rules and engine shaders can place wet sediment, gullies and scree where the terrain was actually shaped.

// TerrainErosionMap names one erosion data map.
type TerrainErosionMap string

const (
	TerrainMapFlow       TerrainErosionMap = "flow"       // water that passed each cell
	TerrainMapWear       TerrainErosionMap = "wear"       // material hydraulic erosion removed
	TerrainMapDeposition TerrainErosionMap = "deposition" // material hydraulic erosion deposited
	TerrainMapTalus      TerrainErosionMap = "talus"      // material thermal erosion moved off or onto each cell
)

var terrainErosionMaps = []TerrainErosionMap{TerrainMapFlow, TerrainMapWear, TerrainMapDeposition, TerrainMapTalus}

// TerrainErosionMapNames returns the erosion map names in canonical order.
func TerrainErosionMapNames() []string {
	out := make([]string, len(terrainErosionMaps))
	for i, m := range terrainErosionMaps {
		out[i] = string(m)
	}
	return out
}

// ParseTerrainErosionMaps parses a comma-separated list of erosion map names, or "all".
func ParseTerrainErosionMaps(spec string) ([]TerrainErosionMap, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	if strings.EqualFold(spec, "all") {
		return slices.Clone(terrainErosionMaps), nil
	}
	var out []TerrainErosionMap
	for _, raw := range strings.Split(spec, ",") {
		m := TerrainErosionMap(strings.ToLower(strings.TrimSpace(raw)))
		if !slices.Contains(terrainErosionMaps, m) {
			return nil, fmt.Errorf("unknown erosion map %q (valid: %s, or all)", raw, strings.Join(TerrainErosionMapNames(), ", "))
		}
		if slices.Contains(out, m) {
			return nil, fmt.Errorf("erosion map %q listed twice", m)
		}
		out = append(out, m)
	}
	return out, nil
}

// TerrainErosionMapStats records how a map's raw values became its 16-bit pixels: a pixel is round(65535 * ln(1+raw)/ln(1+max)) for "log" and round(65535 * raw/max) for "linear", and 0 everywhere when max is 0.
type TerrainErosionMapStats struct {
	Name          string  `json:"name"`
	File          string  `json:"file,omitempty"`
	Normalization string  `json:"normalization"`
	Unit          string  `json:"unit"`
	Max           float64 `json:"max"`
	Mean          float64 `json:"mean"`     // mean normalized value in [0, 1]
	Coverage      float64 `json:"coverage"` // fraction of cells with a non-zero pixel
}

// TerrainErosionMapImage is one erosion map at heightmap resolution: pixel (x, z) is heightfield cell z*ResX+x.
type TerrainErosionMapImage struct {
	Image *image.Gray16
	Stats TerrainErosionMapStats
}

// TerrainErosionMaps holds the four erosion data maps of one terrain.
type TerrainErosionMaps struct {
	Flow, Wear, Deposition, Talus TerrainErosionMapImage
}

// Map returns the named map.
func (m *TerrainErosionMaps) Map(name TerrainErosionMap) *TerrainErosionMapImage {
	switch name {
	case TerrainMapFlow:
		return &m.Flow
	case TerrainMapWear:
		return &m.Wear
	case TerrainMapDeposition:
		return &m.Deposition
	case TerrainMapTalus:
		return &m.Talus
	}
	return nil
}

// terrainErosionTrack accumulates raw erosion activity per heightfield cell: flow in droplet water volume (a droplet starts with 1), the others in normalized height units.
type terrainErosionTrack struct {
	flow, wear, deposit, talus []float64
}

func newTerrainErosionTrack(n int) *terrainErosionTrack {
	return &terrainErosionTrack{flow: make([]float64, n), wear: make([]float64, n), deposit: make([]float64, n), talus: make([]float64, n)}
}

// splat adds amount to the four cells around (cellX+u, cellZ+v) with bilinear weights, as the droplet deposits.
func (t *terrainErosionTrack) splat(dst []float64, resX, cellX, cellZ int, u, v, amount float64) {
	i := cellZ*resX + cellX
	dst[i] += amount * (1 - u) * (1 - v)
	dst[i+1] += amount * u * (1 - v)
	dst[i+resX] += amount * (1 - u) * v
	dst[i+resX+1] += amount * u * v
}

// maps normalizes the tracked activity. Flow spans orders of magnitude between hillsides and the valley lines droplets converge on, so it is log-normalized; the material maps are linear in metres.
func (t *terrainErosionTrack) maps(resX, resZ int, height float64) *TerrainErosionMaps {
	return &TerrainErosionMaps{
		Flow:       normalizeTerrainErosionMap(TerrainMapFlow, t.flow, 1, true, resX, resZ),
		Wear:       normalizeTerrainErosionMap(TerrainMapWear, t.wear, height, false, resX, resZ),
		Deposition: normalizeTerrainErosionMap(TerrainMapDeposition, t.deposit, height, false, resX, resZ),
		Talus:      normalizeTerrainErosionMap(TerrainMapTalus, t.talus, height, false, resX, resZ),
	}
}

func normalizeTerrainErosionMap(name TerrainErosionMap, raw []float64, unitScale float64, logScale bool, resX, resZ int) TerrainErosionMapImage {
	stats := TerrainErosionMapStats{Name: string(name), Normalization: "linear", Unit: "metres"}
	if logScale {
		stats.Normalization, stats.Unit = "log", "water"
	}
	maxV := 0.0
	for _, v := range raw {
		maxV = max(maxV, v*unitScale)
	}
	img := image.NewGray16(image.Rect(0, 0, resX, resZ))
	sum, nonZero := 0.0, 0
	if maxV > 0 {
		inv := 1 / maxV
		if logScale {
			inv = 1 / math.Log1p(maxV)
		}
		for i, v := range raw {
			v = max(v*unitScale, 0)
			n := v * inv
			if logScale {
				n = math.Log1p(v) * inv
			}
			p := uint16(math.Round(min(n, 1) * 65535))
			img.Pix[2*i], img.Pix[2*i+1] = uint8(p>>8), uint8(p)
			sum += float64(p) / 65535
			if p > 0 {
				nonZero++
			}
		}
	}
	stats.Max = scenescatter.Round6(maxV)
	stats.Mean = scenescatter.Round6(sum / float64(len(raw)))
	stats.Coverage = scenescatter.Round6(float64(nonZero) / float64(len(raw)))
	return TerrainErosionMapImage{Image: img, Stats: stats}
}
