package scenebiome

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// IslandPreset identifies a built-in procedural island or archipelago preset.
type IslandPreset string

const (
	IslandPresetTropical  IslandPreset = "tropical"
	IslandPresetVolcanic  IslandPreset = "volcanic"
	IslandPresetNordic    IslandPreset = "nordic"
	IslandPresetAtoll     IslandPreset = "atoll"
	IslandPresetRockyCrag IslandPreset = "rocky-crag"
)

// Island generator defaults and limits.
const (
	DefaultIslandType       = IslandPresetTropical
	DefaultIslandRadius     = 45.0
	MinIslandRadius         = 8.0
	MaxIslandRadius         = 500.0
	DefaultIslandHeight     = 16.0
	MinIslandHeight         = 1.0
	MaxIslandHeight         = 200.0
	DefaultIslandResolution = 160
	MinIslandResolution     = 16
	MaxIslandResolution     = 160
	DefaultIslandIslets     = 2
	MaxIslandIslets         = 8
	DefaultIslandFoliage    = 0.5
	DefaultIslandSeed       = int64(1)

	islandExtentScale = 3.2
	islandMaxProps    = 240
)

var islandPresetList = []IslandPreset{
	IslandPresetTropical,
	IslandPresetVolcanic,
	IslandPresetNordic,
	IslandPresetAtoll,
	IslandPresetRockyCrag,
}

// IslandPresets returns the canonical ordered list of built-in island preset names.
func IslandPresets() []string {
	out := make([]string, len(islandPresetList))
	for i, p := range islandPresetList {
		out[i] = string(p)
	}
	return out
}

// ParseIslandPreset validates and normalizes an island preset name.
func ParseIslandPreset(name string) (IslandPreset, error) {
	p := IslandPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(islandPresetList, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown island preset %q (valid: %s)", name, strings.Join(IslandPresets(), ", "))
}

// IslandOptions configures procedural coastal island and archipelago generation.
type IslandOptions struct {
	Name           string       // base name for mesh nodes (default "island")
	Type           IslandPreset // tropical|volcanic|nordic|atoll|rocky-crag (default tropical)
	Radius         float64      // main island radius in metres (default 45.0)
	Height         float64      // target peak elevation in metres (default 16.0)
	Resolution     int          // heightfield grid cells per axis, clamped 16..160 (default 160)
	Islets         *int         // satellite islet count around the main island (nil = 2, range 0..8)
	Foliage        *float64     // dry-land foliage/rock scatter density in [0, 1] (nil = 0.5)
	Seed           int64        // deterministic RNG seed
	WantScene      bool         // also generate prop GLB assets and a validated NSGo Game v4 SceneDoc
	IslandModelRef string       // model path referenced by the island object in SceneDoc (default "island.glb")
	PropPrefix     string       // what the prop GLB file names start with, before _tree_0.glb and so on (default "island")
}

// IslandStats summarizes a generated island mesh and optional scene placements.
type IslandStats struct {
	Type       string         `json:"type"`
	Vertices   int            `json:"vertices"`
	Triangles  int            `json:"triangles"`
	Materials  int            `json:"materials"`
	Radius     float64        `json:"radius"`
	PeakHeight float64        `json:"peak_height"`
	Islets     int            `json:"islets"`
	PropCount  int            `json:"prop_count"`
	Bounds     scenecore4.Box `json:"bounds"`
	Seed       int64          `json:"seed"`
}

// IslandPlacement records a deterministic dry-land prop instance on the island.
type IslandPlacement struct {
	ID       string     `json:"id"`
	Category string     `json:"category"` // tree|rock|grass
	Model    string     `json:"model"`
	Position [3]float64 `json:"position"`
	Rotation [3]float64 `json:"rotation"`
	Scale    float64    `json:"scale"`
	SlopeDeg float64    `json:"slopeDeg"`

	reach float64 // how far it reaches from its middle
}

// IslandPropAsset holds a generated GLB-ready companion foliage/rock prop for -scene output.
type IslandPropAsset struct {
	Name      string
	Category  string // tree|rock|grass|water
	Scene     *sceneclothedit1.Scene
	Vertices  int
	Triangles int
}

// IslandResult holds the built island+ocean scene, heightfield, stats, and optional companion scene.
type IslandResult struct {
	Scene      *sceneclothedit1.Scene
	Stats      IslandStats
	Resolution int
	Extent     float64
	Heights    []float64 // world-space Y elevation in metres, row-major (iz*(Resolution+1) + ix)
	Placements []IslandPlacement
	PropAssets []IslandPropAsset
	Sky        []byte // the panorama of the sky, which the scene names SkyFile
	SkyFile    string
	SceneDoc   *sceneformat.SceneDoc
	SceneYAML  []byte
}

// SampleHeight returns the elevation in metres, the unit normal and the slope in degrees of the island's surface at world coordinates (x, z), on the triangle of islandTerrainMesh that lies there, so that what is placed at it stands on the mesh.
func (r *IslandResult) SampleHeight(x, z float64) (float64, [3]float64, float64) {
	if r == nil || r.Resolution < 1 || len(r.Heights) != (r.Resolution+1)*(r.Resolution+1) || r.Extent <= 0 {
		return 0, [3]float64{0, 1, 0}, 0
	}
	res := r.Resolution
	stride := res + 1
	half := r.Extent * 0.5
	u := scenesculpt.ClampF64((x+half)/r.Extent, 0, 1)
	v := scenesculpt.ClampF64((z+half)/r.Extent, 0, 1)
	gx := u * float64(res)
	gz := v * float64(res)

	x0 := int(math.Floor(gx))
	z0 := int(math.Floor(gz))
	if x0 >= res {
		x0 = res - 1
	}
	if z0 >= res {
		z0 = res - 1
	}
	x1 := x0 + 1
	z1 := z0 + 1
	fx := gx - float64(x0)
	fz := gz - float64(z0)

	h00 := r.Heights[z0*stride+x0]
	h10 := r.Heights[z0*stride+x1]
	h01 := r.Heights[z1*stride+x0]
	h11 := r.Heights[z1*stride+x1]

	// The two triangles of a cell meet along its diagonal from h00 to h11.
	alongX, alongZ := h10-h00, h11-h10
	if fz > fx {
		alongX, alongZ = h11-h01, h01-h00
	}
	y := h00 + alongX*fx + alongZ*fz

	step := r.Extent / float64(res)
	dhdx, dhdz := alongX/step, alongZ/step
	nx, ny, nz := islandNormalize3(-dhdx, 1.0, -dhdz)
	slopeDeg := math.Acos(scenesculpt.ClampF64(ny, -1, 1)) * 180.0 / math.Pi
	return y, [3]float64{nx, ny, nz}, slopeDeg
}

type islandNormalizedOptions struct {
	name           string
	preset         IslandPreset
	radius         float64
	height         float64
	resolution     int
	islets         int
	foliage        float64
	seed           int64
	wantScene      bool
	islandModelRef string
	propPrefix     string
}

type islandSatellite struct {
	cx, cz float64
	radius float64
	height float64
	phase  float64
}

func islandNormalizeOptions(opts IslandOptions) (islandNormalizedOptions, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = "island"
	}

	preset := opts.Type
	if preset == "" {
		preset = DefaultIslandType
	}
	parsed, err := ParseIslandPreset(string(preset))
	if err != nil {
		return islandNormalizedOptions{}, fmt.Errorf("island: %w", err)
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultIslandRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < MinIslandRadius || radius > MaxIslandRadius {
		return islandNormalizedOptions{}, fmt.Errorf("island: radius must be within %.0f..%.0f metres, got %v", MinIslandRadius, MaxIslandRadius, opts.Radius)
	}

	height := opts.Height
	if height == 0 {
		height = DefaultIslandHeight
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < MinIslandHeight || height > MaxIslandHeight {
		return islandNormalizedOptions{}, fmt.Errorf("island: height must be within %.0f..%.0f metres, got %v", MinIslandHeight, MaxIslandHeight, opts.Height)
	}

	resolution := opts.Resolution
	if resolution == 0 {
		resolution = DefaultIslandResolution
	}
	if resolution < 0 {
		return islandNormalizedOptions{}, fmt.Errorf("island: resolution must be positive, got %d", resolution)
	}
	resolution = sceneproctex.ClampInt(resolution, MinIslandResolution, MaxIslandResolution)

	islets := DefaultIslandIslets
	if opts.Islets != nil {
		islets = *opts.Islets
	}
	if islets < 0 || islets > MaxIslandIslets {
		return islandNormalizedOptions{}, fmt.Errorf("island: islets must be within 0..%d, got %d", MaxIslandIslets, islets)
	}

	foliage := DefaultIslandFoliage
	if opts.Foliage != nil {
		foliage = *opts.Foliage
	}
	if math.IsNaN(foliage) || math.IsInf(foliage, 0) || foliage < 0 || foliage > 1 {
		return islandNormalizedOptions{}, fmt.Errorf("island: foliage must be within 0..1, got %v", foliage)
	}

	modelRef := strings.TrimSpace(opts.IslandModelRef)
	if modelRef == "" {
		modelRef = "island.glb"
	}
	propPrefix := strings.TrimSpace(opts.PropPrefix)
	if propPrefix == "" {
		propPrefix = "island"
	}

	return islandNormalizedOptions{
		name:           name,
		preset:         parsed,
		radius:         radius,
		height:         height,
		resolution:     resolution,
		islets:         islets,
		foliage:        foliage,
		seed:           opts.Seed,
		wantScene:      opts.WantScene,
		islandModelRef: modelRef,
		propPrefix:     propPrefix,
	}, nil
}

func islandGenerateSatellites(norm islandNormalizedOptions, channelAngle float64, rng *islandRNG) []islandSatellite {
	if norm.islets <= 0 {
		return nil
	}
	out := make([]islandSatellite, 0, norm.islets)
	baseAngle := rng.Float64() * 2.0 * math.Pi
	for i := range norm.islets {
		ang := baseAngle + (float64(i)/float64(norm.islets))*2.0*math.Pi + (rng.Float64()-0.5)*0.45
		// Keep satellite islets away from an atoll's navigable lagoon channel.
		if norm.preset == IslandPresetAtoll {
			diff := islandAngleDiff(ang, channelAngle)
			if math.Abs(diff) < 0.48 {
				ang += 0.65
			}
		}
		distFrac := 1.06 + rng.Float64()*0.20
		radFrac := 0.17 + rng.Float64()*0.10
		hFrac := 0.28 + rng.Float64()*0.24
		if norm.preset == IslandPresetRockyCrag {
			distFrac = 0.96 + rng.Float64()*0.28
			radFrac = 0.18 + rng.Float64()*0.11
			hFrac = 0.42 + rng.Float64()*0.30
		}
		out = append(out, islandSatellite{
			cx:     math.Cos(ang) * norm.radius * distFrac,
			cz:     math.Sin(ang) * norm.radius * distFrac,
			radius: norm.radius * radFrac,
			height: norm.height * hFrac,
			phase:  rng.Float64() * 100.0,
		})
	}
	return out
}

func islandEvalMainHeight(
	norm islandNormalizedOptions,
	seabed float64,
	channelAngle float64,
	seed uint64,
	x, z float64,
) float64 {
	r := math.Hypot(x, z)
	ang := math.Atan2(z, x)
	invR := 1.0 / norm.radius
	nx := x * invR
	nz := z * invR

	switch norm.preset {
	case IslandPresetVolcanic:
		coastWarp := 0.92 + 0.12*islandFBM(math.Cos(ang)*1.3+2.1, math.Sin(ang)*1.3-1.7, 3, seed+11)
		d := r / (norm.radius * coastWarp)
		rimD := 0.24
		ridge := islandRidgedFBM(nx*2.6+3.1, nz*2.6-2.4, 5, seed+23)
		detail := islandFBM(nx*5.5-1.2, nz*5.5+4.3, 4, seed+37)

		if d < rimD {
			// Steep inner volcanic crater plunging down to a flat-ish caldera floor.
			t := d / rimD // 0 at center, 1 at rim
			craterBowl := math.Pow(t, 2.3)
			floorElev := norm.height * 0.24
			rimElev := norm.height * (0.94 + 0.12*ridge)
			return floorElev + (rimElev-floorElev)*craterBowl + detail*norm.height*0.03
		}

		// Steep basalt cone outer flank falling off below sea level.
		outerT := scenesculpt.ClampF64((d-rimD)/(0.86-rimD), 0, 1)
		cone := math.Pow(1.0-outerT, 1.55)
		flank := cone * norm.height * (0.94 + 0.18*ridge)
		flank += detail * norm.height * 0.06 * (1.0 - outerT*0.7)
		if d > 0.78 {
			seaT := islandSmoothstep(0.78, 1.12, d)
			return flank*(1.0-seaT) + seabed*seaT
		}
		return flank

	case IslandPresetNordic:
		// Carve 2 glacial fjord coves into the coastline.
		cove := 0.16*math.Sin(ang*2.0+0.8) + 0.10*math.Cos(ang*3.0-1.1)
		coastWarp := 0.90 + cove + 0.14*islandFBM(math.Cos(ang)*1.5+1.4, math.Sin(ang)*1.5+2.7, 3, seed+17)
		d := r / (norm.radius * coastWarp)
		// Steep cliff transition from sea to highland plateau/ridge.
		cliffMask := 1.0 - islandSmoothstep(0.58, 0.94, d)
		ridge := islandRidgedFBM(nx*2.3-2.5, nz*2.3+1.8, 5, seed+29)
		hills := islandFBM(nx*3.8+4.2, nz*3.8-3.1, 4, seed+43)
		// Elongated highland spine across the island.
		spine := math.Exp(-math.Pow((nz*0.85+nx*0.35)*1.5, 2.0))
		slope := 1.0 - islandSmoothstep(0.02, 0.86, d)
		landH := norm.height * (cliffMask*(0.10+0.08*hills) + slope*(0.24+0.52*spine*(0.55+0.45*ridge)+0.26*ridge))
		// Subtle glacial cliff terraces.
		if landH > 1.2 {
			landH -= 0.14 * math.Sin(landH*0.9) * cliffMask
		}
		seaMask := islandSmoothstep(0.76, 1.10, d)
		return landH*(1.0-seaMask) + seabed*seaMask

	case IslandPresetAtoll:
		// Ring-shaped coral island with shallow turquoise central lagoon and navigable channel.
		ringWarp := 1.0 + 0.10*islandFBM(math.Cos(ang)*1.4-2.2, math.Sin(ang)*1.4+1.9, 3, seed+19)
		ringCenter := norm.radius * 0.60 * ringWarp
		ringHalfW := norm.radius * 0.21
		distFromRing := math.Abs(r - ringCenter)
		ringProfile := math.Exp(-math.Pow(distFromRing/ringHalfW, 2.1))

		dunes := 0.72 + 0.36*islandFBM(nx*3.4+1.1, nz*3.4-2.8, 4, seed+31)
		atollPeak := norm.height * 0.2
		ringH := ringProfile * atollPeak * dunes

		// Central lagoon floor: shallow turquoise basin strictly below y=0.
		lagoonMask := 1.0 - islandSmoothstep(ringCenter-ringHalfW*0.9, ringCenter+ringHalfW*0.15, r)
		lagoonFloor := -1.8 + 0.35*islandFBM(nx*4.0, nz*4.0, 3, seed+47)

		// Outer reef dropoff into deep ocean.
		outerMask := islandSmoothstep(ringCenter+ringHalfW*0.45, ringCenter+ringHalfW*1.95, r)

		h := ringH
		if r < ringCenter {
			h = h*(1.0-lagoonMask) + lagoonFloor*lagoonMask
		}
		h = h*(1.0-outerMask) + seabed*outerMask

		// Navigable channel opening cutting through the coral ring at channelAngle.
		angDist := math.Abs(islandAngleDiff(ang, channelAngle))
		if angDist < 0.34 && r > ringCenter*0.45 && r < ringCenter*1.65 {
			chanMask := (1.0 - islandSmoothstep(0.10, 0.34, angDist)) *
				islandSmoothstep(ringCenter*0.45, ringCenter*0.65, r) *
				(1.0 - islandSmoothstep(ringCenter*1.35, ringCenter*1.65, r))
			chanDepth := -2.1
			h = h*(1.0-chanMask) + chanDepth*chanMask
		}
		return h

	case IslandPresetRockyCrag:
		// Dramatic multi-spire sea-stack main crag with cliff strata and tidal rock shelves.
		coastWarp := 0.84 + 0.18*islandFBM(math.Cos(ang)*1.8+0.7, math.Sin(ang)*1.8-2.3, 3, seed+13)
		d := r / (norm.radius * coastWarp)

		// Three clustered sea-stack spires around the center.
		spire1 := math.Exp(-math.Pow(math.Hypot(nx-0.06, nz+0.04)/0.34, 2.2))
		spire2 := 0.78 * math.Exp(-math.Pow(math.Hypot(nx+0.28, nz-0.18)/0.25, 2.2))
		spire3 := 0.66 * math.Exp(-math.Pow(math.Hypot(nx-0.24, nz-0.26)/0.22, 2.2))
		spires := math.Max(spire1, math.Max(spire2, spire3))

		ridge := islandRidgedFBM(nx*3.2+2.3, nz*3.2-1.7, 5, seed+41)
		cragH := spires * norm.height * (0.78 + 0.32*ridge)

		// Stepped cliff strata.
		if cragH > 1.0 {
			cragH -= 0.24 * math.Sin(cragH*1.35) * spires
		}

		// Tidal rock shelf near sea level around the crag base.
		shelf := (1.0 - islandSmoothstep(0.50, 0.88, d)) * (0.45 + 0.35*islandFBM(nx*6.0, nz*6.0, 3, seed+53))
		h := islandSmoothMax(cragH, shelf, 0.35)

		seaMask := islandSmoothstep(0.70, 1.06, d)
		return h*(1.0-seaMask) + seabed*seaMask

	default: // IslandPresetTropical
		coastWarp := 0.94 + 0.14*islandFBM(math.Cos(ang)*1.2+1.7, math.Sin(ang)*1.2-0.9, 3, seed+7)
		d := r / (norm.radius * coastWarp)

		// Smooth interior hills rising from a sandy beach ring.
		interiorMask := 1.0 - islandSmoothstep(0.18, 0.88, d)
		hills := islandFBM(nx*2.2+1.5, nz*2.2-2.1, 5, seed+19)
		ridge := islandRidgedFBM(nx*1.8-3.0, nz*1.8+2.4, 4, seed+31)
		hillH := interiorMask * norm.height * (0.58 + 0.30*hills + 0.22*ridge)

		// Gentle sandy beach berm around d in [0.68, 0.95].
		beachMask := (1.0 - islandSmoothstep(0.76, 1.00, d)) * 1.15
		h := islandSmoothMax(hillH, beachMask, 0.55)

		// Shallow turquoise lagoon shelf before dropping to deeper ocean floor.
		if d > 0.86 {
			shelfT := islandSmoothstep(0.86, 1.06, d)
			shallowDepth := -1.1
			h = h*(1.0-shelfT) + shallowDepth*shelfT
		}
		if d > 1.06 {
			deepT := islandSmoothstep(1.06, 1.38, d)
			h = h*(1.0-deepT) + seabed*deepT
		}
		return h
	}
}

func islandEvalSatelliteHeight(preset IslandPreset, sat islandSatellite, seabed float64, seed uint64, x, z float64) float64 {
	dx := x - sat.cx
	dz := z - sat.cz
	r := math.Hypot(dx, dz)
	d := r / sat.radius
	if d > 1.6 {
		return seabed
	}
	nx := dx / sat.radius
	nz := dz / sat.radius
	n := islandFBM(nx*2.4+sat.phase, nz*2.4-sat.phase, 4, seed)
	if preset == IslandPresetRockyCrag {
		ridge := islandRidgedFBM(nx*3.0+sat.phase, nz*3.0, 4, seed+7)
		spire := math.Exp(-math.Pow(d/0.62, 2.2))
		h := spire * sat.height * (0.78 + 0.30*ridge)
		if h > 0.8 {
			h -= 0.18 * math.Sin(h*1.4) * spire
		}
		seaT := islandSmoothstep(0.75, 1.25, d)
		return h*(1.0-seaT) + seabed*seaT
	}
	dome := 1.0 - islandSmoothstep(0.0, 1.0, d)
	h := math.Pow(dome, 1.25) * sat.height * (0.76 + 0.34*n)
	seaT := islandSmoothstep(0.78, 1.28, d)
	return h*(1.0-seaT) + seabed*seaT
}

// --- Deterministic Math & Noise Helpers (all island-prefixed) ---

type islandRNG struct {
	state uint64
}

func islandNewRNG(seed int64) *islandRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &islandRNG{state: s}
}

func (r *islandRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *islandRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func islandHash2D(ix, iz int, seed uint64) float64 {
	h := uint64(int64(ix))*0x9e3779b185ebca87 ^ uint64(int64(iz))*0xc2b2ae3d27d4eb4f ^ seed
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return float64(h>>11) * (1.0 / (1 << 53))
}

func islandValueNoise2D(x, z float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	iz := int(math.Floor(z))
	fx := x - float64(ix)
	fz := z - float64(iz)
	ux := fx * fx * (3.0 - 2.0*fx)
	uz := fz * fz * (3.0 - 2.0*fz)

	v00 := islandHash2D(ix, iz, seed)
	v10 := islandHash2D(ix+1, iz, seed)
	v01 := islandHash2D(ix, iz+1, seed)
	v11 := islandHash2D(ix+1, iz+1, seed)

	a := v00 + (v10-v00)*ux
	b := v01 + (v11-v01)*ux
	return a + (b-a)*uz
}

func islandFBM(x, z float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := range octaves {
		sum += amp * islandValueNoise2D(x*freq, z*freq, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func islandRidgedFBM(x, z float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := range octaves {
		v := islandValueNoise2D(x*freq, z*freq, seed+uint64(i)*0x517cc1b7)
		ridge := 1.0 - math.Abs(2.0*v-1.0)
		sum += amp * ridge * ridge
		norm += amp
		amp *= 0.5
		freq *= 2.07
	}
	if norm <= 0 {
		return 0
	}
	return sum / norm
}

func islandSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := scenesculpt.ClampF64((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func islandSmoothMax(a, b, k float64) float64 {
	if k <= 0 {
		return math.Max(a, b)
	}
	h := math.Max(k-math.Abs(a-b), 0.0) / k
	return math.Max(a, b) + h*h*k*0.25
}

func islandNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func islandAngleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2.0*math.Pi)
	if d < 0 {
		d += 2.0 * math.Pi
	}
	return d - math.Pi
}
