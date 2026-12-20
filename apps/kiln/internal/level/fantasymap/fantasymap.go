// Package fantasymap generates illustrated fantasy world maps for kiln fantasymap, as Azgaar's Fantasy Map Generator and Wonderdraft draw them: a heightfield from kiln terrain's generators or a heightmap, a sea level, rivers that drain every land cell to the sea, biomes from height, moisture and temperature, kingdoms grown from their capitals, named settlements, and a hand-drawn rendering with coastline ripples, mountain, hill and tree glyphs, dashed borders, labels placed apart, a compass rose and a scale bar.
package fantasymap

import (
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/random"
)

// Limits and defaults of Options.
const (
	DefaultWidth    = 1536
	DefaultHeight   = 1024
	MinSide         = 32
	MaxSide         = 4096
	DefaultSea      = 0.55
	MinSea          = 0.05
	MaxSea          = 0.95
	DefaultKingdoms = 6
	MaxKingdoms     = 24
	DefaultTowns    = 24
	MaxTowns        = 400
	// LeaguesAcross is how many leagues the map's width spans, for the scale bar and Map.LeaguesPerPixel.
	LeaguesAcross = 600.0
)

// Style is how a map is drawn.
type Style string

const (
	StyleParchment Style = "parchment" // sepia ink on aged paper
	StyleAtlas     Style = "atlas"     // political colours, blue sea and a graticule
	StyleInk       Style = "ink"       // black pen on white paper
)

// Styles lists the styles in the order kiln fantasymap documents them.
func Styles() []string { return []string{string(StyleParchment), string(StyleAtlas), string(StyleInk)} }

// ParseStyle returns the style named s.
func ParseStyle(s string) (Style, error) {
	st := Style(s)
	if slices.Contains(Styles(), s) {
		return st, nil
	}
	return "", fmt.Errorf("unknown style %q (valid: parchment, atlas, ink)", s)
}

// Options configure Generate.
type Options struct {
	Seed     uint64
	Width    int         // image width in pixels
	Height   int         // image height in pixels
	From     image.Image // optional heightmap; nil generates one from Seed
	Sea      float64     // fraction of the map under water, which sets the sea level
	Kingdoms int         // number of kingdoms, each with a capital
	Towns    int         // towns and villages besides the capitals
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	switch {
	case o.Width < MinSide || o.Height < MinSide || o.Width > MaxSide || o.Height > MaxSide:
		return fmt.Errorf("size must be within %dx%d..%dx%d, got %dx%d", MinSide, MinSide, MaxSide, MaxSide, o.Width, o.Height)
	case math.IsNaN(o.Sea) || o.Sea < MinSea || o.Sea > MaxSea:
		return fmt.Errorf("sea must be in [%g, %g], got %v", MinSea, MaxSea, o.Sea)
	case o.Kingdoms < 1 || o.Kingdoms > MaxKingdoms:
		return fmt.Errorf("kingdoms must be in 1..%d, got %d", MaxKingdoms, o.Kingdoms)
	case o.Towns < 0 || o.Towns > MaxTowns:
		return fmt.Errorf("towns must be in 0..%d, got %d", MaxTowns, o.Towns)
	}
	return nil
}

// Map is a generated world on a grid of cells. Cell (i, j) is index j*GridW+i and sits at pixel (i*CellX, j*CellY) of the image; every per-cell slice is in that order.
type Map struct {
	Options
	GridW, GridH int
	CellX, CellY float64

	// Heights is the normalized elevation, depression-filled so every land cell drains to water or the map's edge strictly downhill.
	Heights  []float64
	SeaLevel float64
	Water    []bool // at or below SeaLevel
	Ocean    []bool // water connected to the map's edge or covering most of the water; other water is a lake
	Lake     []bool // water filling a basin above the sea level, which drains on through its outlet
	// Down is the cell each land or lake cell drains to, -1 for the other water and for land draining off the map's edge.
	Down []int32
	// Flow is the number of cells, weighted by rainfall, draining through each cell.
	Flow        []float64
	Moisture    []float64 // 0 dry .. 1 wet
	Temperature []float64 // 0 frozen .. 1 tropical
	Biome       []Biome
	Region      []int16 // kingdom of each land cell, -1 for water
	// MountainLevel and HillLevel are the heights above which land is drawn with mountain and hill glyphs.
	MountainLevel, HillLevel float64

	Rivers      []River
	Kingdoms    []Kingdom
	Settlements []Settlement
	// MinSpacing is the distance in pixels every two settlements keep at least.
	MinSpacing float64

	capitals []int
	shore    []float64 // positive on land, negative on water, zero along every coast and lake shore
}

// River is one stream from its source to its mouth; a tributary ends on the cell where it joins another river.
type River struct {
	ID    int
	Cells []int // source first, strictly downhill, ending on the water or river cell it flows into (on the edge cell for edge)
	// Mouth is where the river ends: sea, lake, edge (off the map) or river (joining Joins).
	Mouth string
	Joins int // the river it joins, -1 unless Mouth is river
}

// Kingdom is a region grown from its capital.
type Kingdom struct {
	ID      int
	Name    string // such as "Kingdom of Varn"
	Short   string // the name drawn on the map, such as "Varn"
	Capital int    // index into Map.Settlements
	Cells   int    // land cells it holds
	Color   [3]uint8
	culture int
}

// Settlement is a capital, town or village on land.
type Settlement struct {
	ID      int
	Name    string
	Kind    string // capital, town or village
	Cell    int
	Kingdom int
	Coastal bool // next to the sea
	River   bool // on or beside a river
}

// Pos returns the pixel position of cell c.
func (m *Map) Pos(c int) (x, y float64) {
	return float64(c%m.GridW) * m.CellX, float64(c/m.GridW) * m.CellY
}

// LeaguesPerPixel is the map's scale.
func (m *Map) LeaguesPerPixel() float64 { return LeaguesAcross / float64(m.Width) }

// Generate builds the world for o.
func Generate(o Options) (*Map, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	m := &Map{Options: o}
	long := max(o.Width, o.Height)
	gLong := min(max(long/2, 48), 640)
	step := float64(long-1) / float64(gLong-1)
	m.GridW = max(int(math.Round(float64(o.Width-1)/step))+1, 8)
	m.GridH = max(int(math.Round(float64(o.Height-1)/step))+1, 8)
	m.CellX = float64(o.Width-1) / float64(m.GridW-1)
	m.CellY = float64(o.Height-1) / float64(m.GridH-1)

	hf, err := heightfield(o, m.GridW, m.GridH)
	if err != nil {
		return nil, err
	}
	m.Heights = hf
	rng := random.New(o.Seed)
	m.seaAndDrainage(random.NewNoise(rng.Fork("drainage").Uint64()))
	m.climate(random.NewNoise(rng.Fork("climate").Uint64()))
	m.flowAccumulation()
	m.extractRivers()
	m.biomes()
	names := newNamer(rng.Fork("names"))
	if err := m.growKingdoms(rng.Fork("kingdoms"), names); err != nil {
		return nil, err
	}
	m.placeSettlements(rng.Fork("settlements"), names)
	return m, nil
}

// neighbours8 are the offsets of a cell's eight neighbours, orthogonal ones first.
var neighbours8 = [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, 1}, {1, -1}, {-1, -1}}

// each calls f with every in-grid neighbour of c and its step length in cells.
func (m *Map) each(c int, f func(n int, dist float64)) {
	x, y := c%m.GridW, c/m.GridW
	for k, d := range neighbours8 {
		nx, ny := x+d[0], y+d[1]
		if nx < 0 || ny < 0 || nx >= m.GridW || ny >= m.GridH {
			continue
		}
		dist := 1.0
		if k >= 4 {
			dist = math.Sqrt2
		}
		f(ny*m.GridW+nx, dist)
	}
}

// shoreAt bilinearly samples the shore field at pixel (px, py): above zero on land.
func (m *Map) shoreAt(px, py float64) float64 {
	return bilinear(m.shore, m.GridW, m.GridH, px/m.CellX, py/m.CellY)
}

// heightAt bilinearly samples Heights at pixel (px, py).
func (m *Map) heightAt(px, py float64) float64 {
	return bilinear(m.Heights, m.GridW, m.GridH, px/m.CellX, py/m.CellY)
}

func bilinear(f []float64, w, h int, gx, gy float64) float64 {
	gx = math.Max(0, math.Min(gx, float64(w-1)))
	gy = math.Max(0, math.Min(gy, float64(h-1)))
	x0, y0 := min(int(gx), w-2), min(int(gy), h-2)
	tx, ty := gx-float64(x0), gy-float64(y0)
	i := y0*w + x0
	a := f[i] + (f[i+1]-f[i])*tx
	b := f[i+w] + (f[i+w+1]-f[i+w])*tx
	return a + (b-a)*ty
}

func smoothstep(e0, e1, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-e0)/(e1-e0)))
	return t * t * (3 - 2*t)
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }
