package sceneplanetgen

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// Noise selects the relief basis.
type Noise string

const (
	NoiseFBM    Noise = "fbm"
	NoiseRidged Noise = "ridged"
)

const (
	DefaultRadius       = 1000.0
	DefaultMaxElevation = 60.0
	DefaultLevel        = 1
	MaxLevel            = 4
	DefaultTileRes      = 32
	MinTileRes          = 4
	MaxTileRes          = 128
	// MaxFaceCells bounds a face's LOD0 grid, the tiles per face edge times -tile-res, which sets the memory and time a planet takes.
	MaxFaceCells       = 512
	DefaultLODs        = 3
	MaxLODs            = 6
	DefaultOctaves     = 6
	MaxOctaves         = 12
	DefaultFrequency   = 1.6
	DefaultRoughness   = 0.5
	DefaultOcean       = 0.6
	MaxOcean           = 0.95
	DefaultSeaLevel    = 0.4
	MaxSeaLevel        = 0.8
	DefaultPreviewSize = 256
	// oceanCells is the grid of each face of the ocean shell, fine enough that its chords sag well under a metre on the default planet.
	oceanCells = 32
)

// Options configures a planet.
type Options struct {
	Seed         int64
	Radius       float64 // ocean floor's distance from the centre in metres
	MaxElevation float64 // highest peak above Radius in metres
	Level        int     // quadtree level: 2^Level tiles along each face edge
	TileRes      int     // LOD0 cells along each tile edge, a power of two
	LODs         int     // LODs per tile, each half the resolution of the last
	Noise        Noise
	Octaves      int
	Frequency    float64 // noise features per planet radius
	Roughness    float64 // fBm gain in [0, 1]
	Ocean        float64 // share of the surface under the sea, in [0, MaxOcean]
	SeaLevel     float64 // sea level as a fraction of MaxElevation, in (0, MaxSeaLevel]
	Skirt        float64 // skirt depth in metres; 0 sizes it from the LOD chain's largest edge error
	Rules        string  // kiln splat -rules overrides of the default biome layers
	PreviewSize  int     // width of the equirectangular preview map; its height is half
	Atmosphere   *Atmosphere
}

// Atmosphere carries the parameters of kiln's Nishita sky model into the scene, for renders and engines that draw the sky from the surface.
type Atmosphere struct {
	Preset       string  `json:"preset"`
	SunElevation float64 `json:"sunElevation"`
	SunAzimuth   float64 `json:"sunAzimuth"`
	SunIntensity float64 `json:"sunIntensity"`
	SunDisc      bool    `json:"sunDisc"`
	AirDensity   float64 `json:"airDensity"`
	DustDensity  float64 `json:"dustDensity"`
	OzoneDensity float64 `json:"ozoneDensity"`
	// Radius and Height are the Nishita model's Earth atmosphere scaled to this planet's sea level: 60 km over 6360 km.
	Radius float64 `json:"radius"`
	Height float64 `json:"height"`
}

// DefaultOptions returns the defaults kiln gen kit planet uses.
func DefaultOptions() Options {
	return Options{
		Radius:       DefaultRadius,
		MaxElevation: DefaultMaxElevation,
		Level:        DefaultLevel,
		TileRes:      DefaultTileRes,
		LODs:         DefaultLODs,
		Noise:        NoiseFBM,
		Octaves:      DefaultOctaves,
		Frequency:    DefaultFrequency,
		Roughness:    DefaultRoughness,
		Ocean:        DefaultOcean,
		SeaLevel:     DefaultSeaLevel,
		PreviewSize:  DefaultPreviewSize,
	}
}

func (o Options) tilesPerEdge() int { return 1 << o.Level }

func (o Options) faceCells() int { return o.tilesPerEdge() * o.TileRes }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Validate reports the first option out of range, naming its kiln gen kit planet flag.
func (o Options) Validate() error {
	switch {
	case !finite(o.Radius) || o.Radius < 1 || o.Radius > 1e7:
		return fmt.Errorf("-radius must be between 1 and 1e7 metres, got %v", o.Radius)
	case !finite(o.MaxElevation) || o.MaxElevation <= 0 || o.MaxElevation > o.Radius/2:
		return fmt.Errorf("-max-elevation must be above 0 and at most half of -radius, got %v", o.MaxElevation)
	case o.Level < 0 || o.Level > MaxLevel:
		return fmt.Errorf("-level must be between 0 and %d, got %d", MaxLevel, o.Level)
	case o.TileRes < MinTileRes || o.TileRes > MaxTileRes || o.TileRes&(o.TileRes-1) != 0:
		return fmt.Errorf("-tile-res must be a power of two between %d and %d, got %d", MinTileRes, MaxTileRes, o.TileRes)
	case o.faceCells() > MaxFaceCells:
		return fmt.Errorf("-level %d with -tile-res %d puts %d cells along a face edge, more than %d", o.Level, o.TileRes, o.faceCells(), MaxFaceCells)
	case o.LODs < 1 || o.LODs > MaxLODs || o.TileRes>>(o.LODs-1) < 2:
		return fmt.Errorf("-lods must be between 1 and %d and leave the coarsest LOD at least 2 cells per tile edge, got %d with -tile-res %d", MaxLODs, o.LODs, o.TileRes)
	case o.Noise != NoiseFBM && o.Noise != NoiseRidged:
		return fmt.Errorf("-noise must be fbm or ridged, got %q", o.Noise)
	case o.Octaves < 1 || o.Octaves > MaxOctaves:
		return fmt.Errorf("-octaves must be between 1 and %d, got %d", MaxOctaves, o.Octaves)
	case !finite(o.Frequency) || o.Frequency <= 0 || o.Frequency > 64:
		return fmt.Errorf("-frequency must be above 0 and at most 64, got %v", o.Frequency)
	case !finite(o.Roughness) || o.Roughness < 0 || o.Roughness > 1:
		return fmt.Errorf("-roughness must be between 0 and 1, got %v", o.Roughness)
	case !finite(o.Ocean) || o.Ocean < 0 || o.Ocean > MaxOcean:
		return fmt.Errorf("-ocean must be between 0 and %v, got %v", MaxOcean, o.Ocean)
	case !finite(o.SeaLevel) || o.SeaLevel <= 0 || o.SeaLevel > MaxSeaLevel:
		return fmt.Errorf("-sea-level must be above 0 and at most %v, got %v", MaxSeaLevel, o.SeaLevel)
	case !finite(o.Skirt) || o.Skirt < 0:
		return fmt.Errorf("-skirt must be 0 (sized from the LOD error) or a depth in metres, got %v", o.Skirt)
	case o.PreviewSize < 16 || o.PreviewSize > 4096:
		return fmt.Errorf("-preview-size must be between 16 and 4096, got %d", o.PreviewSize)
	}
	_, err := o.rules()
	return err
}

// rules returns the biome layers: the defaults with Rules applied over them in kiln splat's grammar. Latitude is the only data map a planet has.
func (o Options) rules() ([]mediasprite.SplatLayerRule, error) {
	seaH := 0.0
	if o.Ocean > 0 {
		seaH = o.SeaLevel
	}
	rules, err := mediasprite.ParseSplatLayerRules(o.Rules, DefaultRules(seaH))
	if err != nil {
		return nil, fmt.Errorf("-rules: %w", err)
	}
	for _, m := range mediasprite.SplatRulesMaps(rules) {
		if m != mediasprite.SplatMapLatitude {
			return nil, fmt.Errorf("-rules: a planet has no %s map; its rules can test only latitude", m)
		}
	}
	return rules, nil
}

// ParseNoise validates a -noise name.
func ParseNoise(s string) (Noise, error) {
	n := Noise(strings.ToLower(strings.TrimSpace(s)))
	if n != NoiseFBM && n != NoiseRidged {
		return "", fmt.Errorf("-noise must be fbm or ridged, got %q", s)
	}
	return n, nil
}
