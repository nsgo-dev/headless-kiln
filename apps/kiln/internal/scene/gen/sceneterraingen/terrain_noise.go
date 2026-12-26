package sceneterraingen

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TerrainNoiseBasis names a fractal noise basis in the style of Blender's A.N.T. Landscape.
type TerrainNoiseBasis string

const (
	TerrainNoiseFBM     TerrainNoiseBasis = "fbm"
	TerrainNoiseRidged  TerrainNoiseBasis = "ridged"
	TerrainNoiseHybrid  TerrainNoiseBasis = "hybrid"
	TerrainNoiseHetero  TerrainNoiseBasis = "hetero"
	TerrainNoiseVoronoi TerrainNoiseBasis = "voronoi"
)

// TerrainFalloff names the edge falloff that pulls the terrain border down to base height.
type TerrainFalloff string

const (
	TerrainFalloffNone   TerrainFalloff = "none"
	TerrainFalloffRadial TerrainFalloff = "radial"
	TerrainFalloffSquare TerrainFalloff = "square"
)

const (
	DefaultTerrainFalloffWidth = 0.35
	MaxTerrainWarp             = 4.0
	MaxTerrainTerraces         = 64
)

var terrainNoiseBases = []TerrainNoiseBasis{TerrainNoiseFBM, TerrainNoiseRidged, TerrainNoiseHybrid, TerrainNoiseHetero, TerrainNoiseVoronoi}

var terrainFalloffs = []TerrainFalloff{TerrainFalloffNone, TerrainFalloffRadial, TerrainFalloffSquare}

// TerrainNoiseBases returns the ordered list of noise basis names.
func TerrainNoiseBases() []string {
	out := make([]string, len(terrainNoiseBases))
	for i, b := range terrainNoiseBases {
		out[i] = string(b)
	}
	return out
}

// TerrainFalloffs returns the ordered list of edge falloff names.
func TerrainFalloffs() []string {
	out := make([]string, len(terrainFalloffs))
	for i, f := range terrainFalloffs {
		out[i] = string(f)
	}
	return out
}

// TerrainNoiseControls overrides a preset's built-in noise basis, domain warp, terracing and edge falloff. The zero value keeps every preset's output unchanged.
type TerrainNoiseControls struct {
	Basis        TerrainNoiseBasis // replaces the preset's primary noise term ("" keeps it)
	Warp         float64           // domain warp amount, used when WarpSet
	WarpSet      bool              // mountains warp 0.32 and hills 0.2 by default, the rest not at all
	Terraces     int               // strata step count, used when TerracesSet (0 removes a preset's own strata)
	TerracesSet  bool              // canyon has 6 softened steps and terraced-valley 5 by default, the rest none
	Falloff      TerrainFalloff    // edge falloff shape ("" keeps the coasts of island and round-island and no falloff elsewhere)
	FalloffWidth float64           // falloff ramp as a fraction of the half-extent in (0, 1] (default 0.35)
}

// TerrainNoiseStats records the noise controls a terrain was generated with.
type TerrainNoiseStats struct {
	Basis        string  `json:"basis,omitempty"`
	Warp         float64 `json:"warp"`
	Terraces     int     `json:"terraces"`
	Falloff      string  `json:"falloff,omitempty"`
	FalloffWidth float64 `json:"falloffWidth,omitempty"`
}

func (c TerrainNoiseControls) Active() bool {
	return c.Basis != "" || c.WarpSet || c.TerracesSet || c.Falloff != ""
}

func (c TerrainNoiseControls) Normalize(prefix string) (TerrainNoiseControls, error) {
	if c.Basis != "" {
		b := TerrainNoiseBasis(strings.ToLower(strings.TrimSpace(string(c.Basis))))
		if !slices.Contains(terrainNoiseBases, b) {
			return c, fmt.Errorf("%s: unknown noise basis %q (valid: %s)", prefix, c.Basis, strings.Join(TerrainNoiseBases(), ", "))
		}
		c.Basis = b
	}
	if c.WarpSet && (math.IsNaN(c.Warp) || c.Warp < 0 || c.Warp > MaxTerrainWarp) {
		return c, fmt.Errorf("%s: warp must be in [0, %g], got %v", prefix, MaxTerrainWarp, c.Warp)
	}
	if c.TerracesSet && (c.Terraces < 0 || c.Terraces > MaxTerrainTerraces) {
		return c, fmt.Errorf("%s: terraces must be in 0..%d, got %d", prefix, MaxTerrainTerraces, c.Terraces)
	}
	if c.Falloff != "" {
		f := TerrainFalloff(strings.ToLower(strings.TrimSpace(string(c.Falloff))))
		if !slices.Contains(terrainFalloffs, f) {
			return c, fmt.Errorf("%s: unknown falloff %q (valid: %s)", prefix, c.Falloff, strings.Join(TerrainFalloffs(), ", "))
		}
		c.Falloff = f
	}
	if c.FalloffWidth == 0 {
		c.FalloffWidth = DefaultTerrainFalloffWidth
	}
	if math.IsNaN(c.FalloffWidth) || c.FalloffWidth <= 0 || c.FalloffWidth > 1 {
		return c, fmt.Errorf("%s: falloff width must be in (0, 1], got %v", prefix, c.FalloffWidth)
	}
	return c, nil
}

// stats resolves the controls against a preset's built-in choices, or returns nil when none is overridden.
func (c TerrainNoiseControls) Stats(p TerrainPreset) *TerrainNoiseStats {
	if !c.Active() {
		return nil
	}
	s := &TerrainNoiseStats{
		Basis:    string(c.Basis),
		Warp:     scenescatter.Round6(c.warpOr(terrainPresetWarp(p))),
		Terraces: c.terracesOr(terrainPresetTerraces(p)),
		Falloff:  string(c.Falloff),
	}
	if c.Falloff == TerrainFalloffRadial || c.Falloff == TerrainFalloffSquare {
		s.FalloffWidth = scenescatter.Round6(c.FalloffWidth)
	}
	return s
}

func terrainPresetWarp(p TerrainPreset) float64 {
	switch p {
	case TerrainPresetMountains:
		return 0.32
	case TerrainPresetHills:
		return 0.20
	}
	return 0
}

func terrainPresetTerraces(p TerrainPreset) int {
	switch p {
	case TerrainPresetCanyon:
		return 6
	case TerrainPresetTerracedValley:
		return 5
	}
	return 0
}

func (c TerrainNoiseControls) basisOr(def TerrainNoiseBasis) TerrainNoiseBasis {
	if c.Basis != "" {
		return c.Basis
	}
	return def
}

func (c TerrainNoiseControls) warpOr(def float64) float64 {
	if c.WarpSet {
		return c.Warp
	}
	return def
}

func (c TerrainNoiseControls) terracesOr(def int) int {
	if c.TerracesSet {
		return c.Terraces
	}
	return def
}

// extraWarp displaces sample coordinates for presets without a built-in domain warp; it is a no-op unless -warp was given.
func (c TerrainNoiseControls) extraWarp(p TerrainPreset, sx, sz float64, seed uint64) (float64, float64) {
	if !c.WarpSet || c.Warp == 0 || terrainPresetWarp(p) != 0 {
		return sx, sz
	}
	wx := c.Warp * terrainPerlin2Signed(sx*1.4, sz*1.4, seed^0x8181)
	wz := c.Warp * terrainPerlin2Signed(sx*1.4+5.2, sz*1.4+1.3, seed^0x8282)
	return sx + wx, sz + wz
}

// terrace quantizes h into steps flat strata joined by smoothstep risers, mixed back into h by blend.
func terrace(h float64, steps int, blend float64) float64 {
	if steps <= 0 {
		return h
	}
	n := float64(steps)
	s := h * n
	fl := math.Floor(s)
	return sceneproctex.LerpF64(h, (fl+sceneproctex.Smoothstep(0.15, 0.85, s-fl))/n, blend)
}

// falloffMask is 1 inside the terrain and ramps to 0 at its border; u and v are in [-1, 1] across each axis.
func (c TerrainNoiseControls) falloffMask(u, v float64) float64 {
	var d float64
	switch c.Falloff {
	case TerrainFalloffRadial:
		d = math.Sqrt(u*u + v*v)
	case TerrainFalloffSquare:
		d = math.Max(math.Abs(u), math.Abs(v))
	default:
		return 1
	}
	return 1 - sceneproctex.Smoothstep(1-c.FalloffWidth, 1, d)
}

// postShape applies user terraces and edge falloff to one preset sample; canyon and terraced-valley terrace themselves.
func (c TerrainNoiseControls) postShape(p TerrainPreset, h, u, v float64) float64 {
	if c.TerracesSet && terrainPresetTerraces(p) == 0 {
		h = terrace(h, c.Terraces, 1)
	}
	if c.Falloff != "" {
		h *= c.falloffMask(u, v)
	}
	return h
}

// terrainBasis2 evaluates a [0, 1] fractal of the given basis.
func terrainBasis2(b TerrainNoiseBasis, x, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	switch b {
	case TerrainNoiseRidged:
		return terrainRidged2(x, z, octaves, lacunarity, gain, seed)
	case TerrainNoiseHybrid:
		return terrainHybrid2(x, z, octaves, lacunarity, gain, seed)
	case TerrainNoiseHetero:
		return terrainHetero2(x, z, octaves, lacunarity, gain, seed)
	case TerrainNoiseVoronoi:
		return terrainVoronoi2(x, z, octaves, lacunarity, gain, seed)
	}
	return terrainFBM2(x, z, octaves, lacunarity, gain, seed)
}

const terrainMusgraveOffset = 0.7

// terrainHybrid2 is Musgrave's hybrid multifractal: smooth valleys whose roughness grows with altitude.
func terrainHybrid2(x, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	result := terrainPerlin2Signed(x, z, seed) + terrainMusgraveOffset
	weight := result
	norm := 1 + terrainMusgraveOffset
	freq, amp := lacunarity, gain
	for i := 1; i < octaves; i++ {
		weight = math.Min(weight, 1)
		signal := (terrainPerlin2Signed(x*freq, z*freq, seed+uint64(i)*0x100000001b3) + terrainMusgraveOffset) * amp
		result += weight * signal
		weight *= signal
		norm += amp * (1 + terrainMusgraveOffset)
		freq *= lacunarity
		amp *= gain
	}
	return scenesculpt.ClampF64(1.7*result/norm, 0, 1) // 1.7 puts the median near fBm's 0.5
}

// terrainHetero2 is Musgrave's heterogeneous terrain: each octave is scaled by the height so far, so lowlands stay smooth.
func terrainHetero2(x, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	val := terrainMusgraveOffset + terrainPerlin2Signed(x, z, seed)
	norm := 1 + terrainMusgraveOffset
	freq, amp := lacunarity, gain
	for i := 1; i < octaves; i++ {
		inc := (terrainPerlin2Signed(x*freq, z*freq, seed+uint64(i)*0x100000001b3) + terrainMusgraveOffset) * amp * val
		val += inc
		norm *= 1 + amp*(1+terrainMusgraveOffset)
		freq *= lacunarity
		amp *= gain
	}
	return scenesculpt.ClampF64(2.4*val/norm, 0, 1) // 2.4 puts the median near fBm's 0.5
}

// terrainVoronoi2 sums octaves of cellular F1 noise inverted into cone-shaped peaks at the jittered feature points.
func terrainVoronoi2(x, z float64, octaves int, lacunarity, gain float64, seed uint64) float64 {
	var sum, norm float64
	freq, amp := 1.0, 1.0
	for i := range octaves {
		sum += amp * (1 - math.Min(terrainCellF1(x*freq, z*freq, seed+uint64(i)*0x100000001b3), 1))
		norm += amp
		freq *= lacunarity
		amp *= gain
	}
	if norm == 0 {
		return 0
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// terrainCellF1 returns the distance from (x, z) to the nearest feature point, one per unit cell.
func terrainCellF1(x, z float64, seed uint64) float64 {
	cx := int(math.Floor(x))
	cz := int(math.Floor(z))
	best := math.Inf(1)
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			h := hash2DU64(cx+dx, cz+dz, seed^0xc3a5c85c97cb3127)
			px := float64(cx+dx) + float64(h&0xffff)/65535
			pz := float64(cz+dz) + float64((h>>16)&0xffff)/65535
			ddx, ddz := x-px, z-pz
			best = math.Min(best, ddx*ddx+ddz*ddz)
		}
	}
	return math.Sqrt(best)
}
