// Package sceneterrainfoliage adds NSGo Game foliage scatter layers to a kiln terrain -export nsgo terrain, as Unity Terrain's trees and details and Unreal's Procedural Foliage Spawner place vegetation: each layer names a mesh, a density map derived from the terrain's splat layers and erosion maps, slope and height limits, a scale range and a draw distance, which NSGo Game's world3d.Scatter and procgen placement read at runtime.
package sceneterrainfoliage

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

// DefaultBudget is the most instances, over every layer at full density, an export takes before it warns.
const DefaultBudget = 100000

// Rules is a kiln terrain -foliage rules file: the foliage layers to scatter over the exported terrain.
type Rules struct {
	Layers []Layer `yaml:"layers"`
}

// Layer is one foliage layer of a rules file.
type Layer struct {
	Name          string     `yaml:"name"`
	Mesh          string     `yaml:"mesh"`
	Material      string     `yaml:"material"`
	Density       float64    `yaml:"density"`
	Spacing       float64    `yaml:"spacing"`
	Splat         []string   `yaml:"splat"`
	Maps          []string   `yaml:"maps"`
	Slope         []float64  `yaml:"slope"`
	Altitude      []float64  `yaml:"altitude"`
	Scale         []float64  `yaml:"scale"`
	AlignToNormal float64    `yaml:"alignToNormal"`
	DrawDistance  float64    `yaml:"drawDistance"`
	Seed          *uint64    `yaml:"seed"`
	Budget        int        `yaml:"budget"`
	Instances     []Instance `yaml:"instances"`
}

// Instance is one hand-placed instance of a layer.
type Instance struct {
	Position [2]float64 `yaml:"position"`
	Yaw      float64    `yaml:"yaw"`
	Scale    float64    `yaml:"scale"`
}

// Generator kinds a layer's mesh may name as <kind>:<preset>.
const (
	GenTree  = "tree"
	GenGrass = "grass"
	GenRock  = "rock"
)

var layerName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Generator splits a mesh of the form <kind>:<preset> into its generator kind and preset, reporting false for a model path.
func Generator(mesh string) (kind, preset string, ok bool) {
	kind, preset, ok = strings.Cut(mesh, ":")
	if !ok || !slices.Contains([]string{GenTree, GenGrass, GenRock}, kind) {
		return "", "", false
	}
	return kind, preset, true
}

func generatorPresets(kind string) []string {
	switch kind {
	case GenTree:
		return []string{scenevfx.TreePresetOak, scenevfx.TreePresetPine, scenevfx.TreePresetBirch, scenevfx.TreePresetDead, scenevfx.TreePresetBush}
	case GenGrass:
		return scenevfx.GrassKitPresets()
	case GenRock:
		return sceneperf.RockPresets()
	}
	return nil
}

// ParseRules strictly decodes and checks a rules file.
func ParseRules(data []byte) (*Rules, error) {
	var r Rules
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("foliage rules: %w", err)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

// Validate checks every layer, so the foliage layers written from r pass NSGo Game's ValidateFoliage and each value means to its runtime what the rules say.
func (r *Rules) Validate() error {
	if len(r.Layers) == 0 {
		return fmt.Errorf("foliage rules: need at least one layer")
	}
	seen := map[string]bool{}
	for i, l := range r.Layers {
		at := fmt.Sprintf("foliage rules: layers[%d]", i)
		if !layerName.MatchString(l.Name) {
			return fmt.Errorf("%s: name %q must be letters, digits, _ or -", at, l.Name)
		}
		if seen[l.Name] {
			return fmt.Errorf("%s: name %q is used twice", at, l.Name)
		}
		seen[l.Name] = true
		at = fmt.Sprintf("foliage rules: layer %q", l.Name)
		if err := checkMesh(l.Mesh); err != nil {
			return fmt.Errorf("%s: %w", at, err)
		}
		if (l.Density > 0) == (l.Spacing > 0) || !finite(l.Density) || !finite(l.Spacing) || l.Density < 0 || l.Spacing < 0 {
			return fmt.Errorf("%s: set exactly one of density (instances per m^2) and spacing (metres), positive", at)
		}
		for _, s := range l.Splat {
			if strings.TrimSpace(s) == "" {
				return fmt.Errorf("%s: an empty splat layer name", at)
			}
		}
		for _, m := range l.Maps {
			c, err := mediasprite.ParseSplatMapCondition(m)
			if err != nil {
				return fmt.Errorf("%s: maps: %w", at, err)
			}
			if c.Map == mediasprite.SplatMapLatitude {
				return fmt.Errorf("%s: maps: a terrain has no latitude map; use %s", at, strings.Join(sceneterraingen.TerrainErosionMapNames(), ", "))
			}
		}
		if l.Slope != nil {
			// NSGo Game reads maxSlopeDeg 0 as every slope, so a range ending at 0 cannot be written. https://github.com/nsgo-dev/nsgo-game/issues/4175
			if len(l.Slope) != 2 || !inRange(l.Slope[0], 0, 90) || !inRange(l.Slope[1], 0, 90) || l.Slope[0] > l.Slope[1] || l.Slope[1] == 0 {
				return fmt.Errorf("%s: slope must be [min, max] degrees with 0 <= min <= max <= 90 and max > 0, got %v", at, l.Slope)
			}
		}
		if l.Altitude != nil {
			// NSGo Game's world3d.Scatter reads minHeight 0 with maxHeight 0 as no height limit, so a range ending at 0 cannot be written. https://github.com/nsgo-dev/nsgo-game/issues/4175
			if len(l.Altitude) != 2 || !inRange(l.Altitude[0], 0, 1) || !inRange(l.Altitude[1], 0, 1) || l.Altitude[0] > l.Altitude[1] || l.Altitude[1] == 0 {
				return fmt.Errorf("%s: altitude must be [min, max] fractions of the terrain height with 0 <= min <= max <= 1 and max > 0, got %v", at, l.Altitude)
			}
		}
		if l.Scale != nil {
			if len(l.Scale) < 1 || len(l.Scale) > 2 || slices.ContainsFunc(l.Scale, func(s float64) bool { return !finite(s) || s <= 0 }) || (len(l.Scale) == 2 && l.Scale[0] > l.Scale[1]) {
				return fmt.Errorf("%s: scale must be [min, max] or [scale], positive, got %v", at, l.Scale)
			}
		}
		if !inRange(l.AlignToNormal, 0, 1) {
			return fmt.Errorf("%s: alignToNormal must be in [0, 1], got %v", at, l.AlignToNormal)
		}
		if !finite(l.DrawDistance) || l.DrawDistance < 0 {
			return fmt.Errorf("%s: drawDistance must be >= 0 metres, got %v", at, l.DrawDistance)
		}
		if l.Budget < 0 {
			return fmt.Errorf("%s: budget must be >= 0, got %d", at, l.Budget)
		}
		for j, inst := range l.Instances {
			if !finite(inst.Position[0]) || !finite(inst.Position[1]) || !finite(inst.Yaw) || !finite(inst.Scale) || inst.Scale < 0 {
				return fmt.Errorf("%s: instances[%d] needs a finite position and yaw and a scale >= 0", at, j)
			}
		}
	}
	return nil
}

func checkMesh(mesh string) error {
	if kind, preset, ok := Generator(mesh); ok {
		if !slices.Contains(generatorPresets(kind), preset) {
			return fmt.Errorf("mesh %q: unknown %s preset %q (want %s)", mesh, kind, preset, strings.Join(generatorPresets(kind), ", "))
		}
		return nil
	}
	if !sceneformat.IsModelPath(mesh) && !slices.Contains(sceneformat.MeshPrimitives(), mesh) {
		return fmt.Errorf("mesh %q: want tree:<preset>, grass:<preset>, rock:<preset>, a model path (.glb, .gltf, .obj, .stl) or an NSGo Game primitive (%s)", mesh, strings.Join(sceneformat.MeshPrimitives(), ", "))
	}
	return nil
}

// Maps returns the erosion maps r's layers test, in canonical order.
func (r *Rules) Maps() []sceneterraingen.TerrainErosionMap {
	var out []sceneterraingen.TerrainErosionMap
	for _, name := range sceneterraingen.TerrainErosionMapNames() {
		for _, l := range r.Layers {
			if slices.ContainsFunc(l.Maps, func(m string) bool {
				c, err := mediasprite.ParseSplatMapCondition(m)
				return err == nil && string(c.Map) == name
			}) {
				out = append(out, sceneterraingen.TerrainErosionMap(name))
				break
			}
		}
	}
	return out
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func inRange(v, lo, hi float64) bool { return finite(v) && v >= lo && v <= hi }
