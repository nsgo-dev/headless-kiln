package sceneterraingen

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Thermal erosion and gameplay flatten pads post-process the normalized terrain heightfield after hydraulic erosion, so both reach the mesh, the splatmap and the 16-bit heightmap that terraintile can re-import.

const (
	DefaultTerrainTalusAngle     = 35.0
	MinTerrainTalusAngle         = 5.0
	MaxTerrainTalusAngle         = 85.0
	MaxTerrainThermalIterations  = 500
	DefaultTerrainFlattenBlend   = 4.0
	MaxTerrainFlattenPads        = 64
	terrainThermalTransferFactor = 0.5
)

// TerrainFlattenPad levels a disc of terrain for gameplay (building plots, arenas, spawn points). X and Z are world coordinates in metres with the terrain centred on the origin.
type TerrainFlattenPad struct {
	X      float64 `json:"x"`
	Z      float64 `json:"z"`
	Radius float64 `json:"radius"`
	// Height is the pad elevation in metres; when HasHeight is false the mean elevation inside the disc is used.
	Height    float64 `json:"height"`
	HasHeight bool    `json:"-"`
}

// ParseTerrainFlattenPads parses a semicolon-separated list of `x,z,radius[,height]` pads.
func ParseTerrainFlattenPads(spec string) ([]TerrainFlattenPad, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	var pads []TerrainFlattenPad
	for _, item := range strings.Split(spec, ";") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, ",")
		if len(parts) != 3 && len(parts) != 4 {
			return nil, fmt.Errorf("pad %q must be x,z,radius or x,z,radius,height", item)
		}
		vals := make([]float64, len(parts))
		for i, p := range parts {
			v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("pad %q: invalid number %q", item, p)
			}
			vals[i] = v
		}
		pad := TerrainFlattenPad{X: vals[0], Z: vals[1], Radius: vals[2]}
		if len(vals) == 4 {
			pad.Height, pad.HasHeight = vals[3], true
		}
		pads = append(pads, pad)
	}
	return pads, nil
}

// thermalErodeHeightfield moves material downhill wherever the slope to a neighbour exceeds the talus angle, the way loose rock settles into scree. Each iteration is a Jacobi pass over a snapshot, so the result does not depend on traversal order. A non-nil talus accumulates the material each cell gives up or receives.
func thermalErodeHeightfield(hf []float64, resX, resZ, iterations int, talusDeg, sizeX, sizeZ, height float64, talus []float64) {
	if iterations <= 0 || resX < 2 || resZ < 2 {
		return
	}
	stepX := sizeX / float64(resX-1)
	stepZ := sizeZ / float64(resZ-1)
	tanTalus := math.Tan(talusDeg * math.Pi / 180)
	type nb struct {
		dx, dz int
		limit  float64 // maximum stable height difference in normalized units
	}
	var nbs [8]nb
	n := 0
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			dist := math.Hypot(float64(dx)*stepX, float64(dz)*stepZ)
			nbs[n] = nb{dx: dx, dz: dz, limit: tanTalus * dist / height}
			n++
		}
	}

	snap := make([]float64, len(hf))
	var excess [8]float64
	for range iterations {
		copy(snap, hf)
		moved := false
		for iz := range resZ {
			for ix := range resX {
				i := iz*resX + ix
				h := snap[i]
				total, maxEx := 0.0, 0.0
				for k, o := range nbs {
					jx, jz := ix+o.dx, iz+o.dz
					excess[k] = 0
					if jx < 0 || jz < 0 || jx >= resX || jz >= resZ {
						continue
					}
					e := h - snap[jz*resX+jx] - o.limit
					if e > 0 {
						excess[k] = e
						total += e
						maxEx = max(maxEx, e)
					}
				}
				if total <= 0 {
					continue
				}
				amount := terrainThermalTransferFactor * maxEx
				for k, o := range nbs {
					if excess[k] == 0 {
						continue
					}
					share := amount * excess[k] / total
					hf[(iz+o.dz)*resX+ix+o.dx] += share
					hf[i] -= share
					if talus != nil {
						talus[(iz+o.dz)*resX+ix+o.dx] += share
						talus[i] += share
					}
				}
				moved = true
			}
		}
		if !moved {
			return
		}
	}
	for i, h := range hf {
		hf[i] = scenesculpt.ClampF64(h, 0, 1)
	}
}

// flattenTerrainPads levels each pad disc to its target elevation and blends back to the surrounding terrain with a smoothstep ring blend metres wide. Pads apply in order, so a later pad sees earlier ones.
func flattenTerrainPads(hf []float64, resX, resZ int, sizeX, sizeZ, height, blend float64, pads []TerrainFlattenPad) ([]TerrainFlattenPad, error) {
	applied := make([]TerrainFlattenPad, len(pads))
	worldAt := func(ix, iz int) (float64, float64) {
		return (float64(ix)/float64(resX-1) - 0.5) * sizeX, (float64(iz)/float64(resZ-1) - 0.5) * sizeZ
	}
	for p, pad := range pads {
		target := 0.0
		if pad.HasHeight {
			target = scenesculpt.ClampF64(pad.Height/height, 0, 1)
		} else {
			sum, count := 0.0, 0
			for iz := range resZ {
				for ix := range resX {
					x, z := worldAt(ix, iz)
					if math.Hypot(x-pad.X, z-pad.Z) <= pad.Radius {
						sum += hf[iz*resX+ix]
						count++
					}
				}
			}
			if count == 0 {
				return nil, fmt.Errorf("terrain: flatten pad %d at (%g, %g) radius %g covers no grid vertex", p+1, pad.X, pad.Z, pad.Radius)
			}
			target = sum / float64(count)
		}
		outer := pad.Radius + blend
		for iz := range resZ {
			for ix := range resX {
				x, z := worldAt(ix, iz)
				d := math.Hypot(x-pad.X, z-pad.Z)
				if d > outer {
					continue
				}
				w := 1.0
				if d > pad.Radius {
					w = 1 - sceneproctex.Smoothstep(pad.Radius, outer, d)
				}
				i := iz*resX + ix
				hf[i] = sceneproctex.LerpF64(hf[i], target, w)
			}
		}
		pad.Height = scenescatter.Round6(target * height)
		pad.HasHeight = true
		applied[p] = pad
	}
	return applied, nil
}

func validateTerrainShapeOptions(opts *TerrainOptions) error {
	if opts.ThermalIterations < 0 || opts.ThermalIterations > MaxTerrainThermalIterations {
		return fmt.Errorf("terrain: thermal iterations must be in 0..%d, got %d", MaxTerrainThermalIterations, opts.ThermalIterations)
	}
	if opts.TalusAngle == 0 {
		opts.TalusAngle = DefaultTerrainTalusAngle
	}
	if math.IsNaN(opts.TalusAngle) || opts.TalusAngle < MinTerrainTalusAngle || opts.TalusAngle > MaxTerrainTalusAngle {
		return fmt.Errorf("terrain: talus angle must be in %g..%g degrees, got %v", MinTerrainTalusAngle, MaxTerrainTalusAngle, opts.TalusAngle)
	}
	if len(opts.FlattenPads) > MaxTerrainFlattenPads {
		return fmt.Errorf("terrain: at most %d flatten pads, got %d", MaxTerrainFlattenPads, len(opts.FlattenPads))
	}
	for i, p := range opts.FlattenPads {
		if !IsFinitePositive(p.Radius) {
			return fmt.Errorf("terrain: flatten pad %d radius must be positive, got %v", i+1, p.Radius)
		}
		if p.HasHeight && (p.Height < 0 || p.Height > opts.Height) {
			return fmt.Errorf("terrain: flatten pad %d height %v must be within 0..%v metres", i+1, p.Height, opts.Height)
		}
	}
	if math.IsNaN(opts.FlattenBlend) || math.IsInf(opts.FlattenBlend, 0) || opts.FlattenBlend < 0 {
		return fmt.Errorf("terrain: flatten blend must be finite and >= 0, got %v", opts.FlattenBlend)
	}
	return nil
}
