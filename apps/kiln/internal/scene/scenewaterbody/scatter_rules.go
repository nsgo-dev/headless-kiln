package scenewaterbody

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"math"
	"path"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatterrules"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneworldmesh"
	"go.yaml.in/yaml/v3"
)

// ScatterRules is a kiln scatter -rules file: ordered layers, each placed after the ones before it so it can keep clear of or cluster near them, and keep-out zones every layer obeys.
type ScatterRules struct {
	KeepOut []scenescatter.ScatterZone `yaml:"keepOut"`
	Layers  []ScatterLayerSpec         `yaml:"layers"`
}

// ScatterLayerSpec is one rules layer: what it places, how densely, on which part of the surface, and the zones it keeps out of or stays near.
type ScatterLayerSpec struct {
	Name    string    `yaml:"name"`
	Assets  []string  `yaml:"assets"`
	Weights []float64 `yaml:"weights"`
	Count   int       `yaml:"count"`
	Density float64   `yaml:"density"`
	MinDist float64   `yaml:"minDist"`
	// Footprint is the radius in metres, at scale 1, that a later layer's `layer` zone measures its distance from, such as a trunk.
	Footprint        float64                    `yaml:"footprint"`
	MinSlope         float64                    `yaml:"minSlope"`
	MaxSlope         *float64                   `yaml:"maxSlope"`
	MinHeight        *float64                   `yaml:"minHeight"`
	MaxHeight        *float64                   `yaml:"maxHeight"`
	Scale            []float64                  `yaml:"scale"`
	YawRandom        *bool                      `yaml:"yawRandom"`
	TiltMax          float64                    `yaml:"tiltMax"`
	NormalAlign      float64                    `yaml:"normalAlign"`
	Sink             float64                    `yaml:"sink"`
	DensityAttr      string                     `yaml:"densityAttr"`
	DensityTexture   string                     `yaml:"densityTexture"`
	DensityThreshold float64                    `yaml:"densityThreshold"`
	KeepOut          []scenescatter.ScatterZone `yaml:"keepOut"`
	Near             []scenescatter.ScatterZone `yaml:"near"`
}

// ScatterRuleLoader reads the files a rules file names, given as written in it.
type ScatterRuleLoader struct {
	Mesh  func(path string) (*sceneclothedit1.Scene, error)
	Image func(path string) (image.Image, error)
	File  func(path string) ([]byte, error)
}

// ParseScatterRules strictly decodes and checks a rules file.
func ParseScatterRules(data []byte) (*ScatterRules, error) {
	var r ScatterRules
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("scene: parse scatter rules: %w", err)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *ScatterRules) Validate() error {
	if len(r.Layers) == 0 {
		return errors.New("scene: scatter rules need at least one layer")
	}
	for i, z := range r.KeepOut {
		if z.Layer != "" {
			return fmt.Errorf("scene: scatter rules keepOut[%d]: a layer zone belongs to a layer's own keepOut or near", i)
		}
		if err := z.Validate(); err != nil {
			return fmt.Errorf("scene: scatter rules keepOut[%d]: %w", i, err)
		}
	}
	seen := map[string]bool{}
	for i, l := range r.Layers {
		where := fmt.Sprintf("layers[%d]", i)
		if l.Name == "" {
			return fmt.Errorf("scene: scatter rules %s needs a name", where)
		}
		where = fmt.Sprintf("layers[%d] (%s)", i, l.Name)
		if seen[l.Name] {
			return fmt.Errorf("scene: scatter rules %s: duplicate layer name", where)
		}
		if len(l.Weights) > 0 && len(l.Weights) != len(l.Assets) {
			return fmt.Errorf("scene: scatter rules %s: %d weights for %d assets", where, len(l.Weights), len(l.Assets))
		}
		if len(l.Scale) > 2 {
			return fmt.Errorf("scene: scatter rules %s: scale is [min, max] or [scale], got %d values", where, len(l.Scale))
		}
		if !scenescatter.FiniteNonNeg(l.Footprint) {
			return fmt.Errorf("scene: scatter rules %s: footprint must be finite and >= 0, got %v", where, l.Footprint)
		}
		if l.DensityAttr == "" && (l.DensityTexture != "" || l.DensityThreshold != 0) {
			return fmt.Errorf("scene: scatter rules %s: densityTexture and densityThreshold need densityAttr", where)
		}
		if l.DensityThreshold < 0 || l.DensityThreshold > 1 || math.IsNaN(l.DensityThreshold) {
			return fmt.Errorf("scene: scatter rules %s: densityThreshold must be in [0, 1], got %v", where, l.DensityThreshold)
		}
		for _, zones := range []struct {
			key   string
			zones []scenescatter.ScatterZone
		}{{"keepOut", l.KeepOut}, {"near", l.Near}} {
			for j, z := range zones.zones {
				if err := z.Validate(); err != nil {
					return fmt.Errorf("scene: scatter rules %s %s[%d]: %w", where, zones.key, j, err)
				}
				if z.Layer != "" && !seen[z.Layer] {
					return fmt.Errorf("scene: scatter rules %s %s[%d]: layer %q must be listed before this layer", where, zones.key, j, z.Layer)
				}
			}
		}
		seen[l.Name] = true
	}
	return nil
}

// ScatterByRules places every layer of rules on surface in order. Each layer's PRNG is seeded from seed and its name, so a layer's points depend only on the seed, its own rule and the layers it refers to.
func ScatterByRules(surface *sceneclothedit1.Scene, rules *ScatterRules, seed int64, load ScatterRuleLoader) ([]scenescatter.ScatterLayerResult, error) {
	if surface == nil || surface.Built == nil {
		return nil, errors.New("scene: nil built surface scene")
	}
	if err := rules.Validate(); err != nil {
		return nil, err
	}
	zb := scatterZoneBuilder{surface: surface, load: load, meshes: map[string][]scenescatter.ScatterZonePrim{}, navmeshes: map[string]*scenescatter.NavMeshData{}, layers: map[string][]scenescatter.ScatterDisc{}}
	globalPrims, err := zb.prims(rules.KeepOut, "keepOut")
	if err != nil {
		return nil, err
	}
	out := make([]scenescatter.ScatterLayerResult, 0, len(rules.Layers))
	for i, l := range rules.Layers {
		where := fmt.Sprintf("layers[%d] (%s)", i, l.Name)
		opts, err := l.ScatterOptions(load)
		if err != nil {
			return nil, fmt.Errorf("scene: scatter rules %s: %w", where, err)
		}
		opts.Seed = scenescatter.ScatterLayerSeed(seed, l.Name)
		keepPrims, err := zb.prims(l.KeepOut, where+" keepOut")
		if err != nil {
			return nil, err
		}
		nearPrims, err := zb.prims(l.Near, where+" near")
		if err != nil {
			return nil, err
		}
		var keep, near *scenescatter.ScatterZoneSet
		if all := append(append([]scenescatter.ScatterZonePrim{}, globalPrims...), keepPrims...); len(all) > 0 {
			keep = scenescatter.NewScatterZoneSet(all)
		}
		if len(l.Near) > 0 {
			near = scenescatter.NewScatterZoneSet(nearPrims)
		}
		if keep != nil || near != nil {
			opts.Reject = func(p [3]float64) bool {
				if keep != nil && keep.Hit(p[0], p[2]) {
					return true
				}
				return near != nil && !near.Hit(p[0], p[2])
			}
		}
		pts, stats, err := sceneclothedit3.ScatterPointsFromScene(surface, opts)
		if err != nil {
			return nil, fmt.Errorf("scene: scatter rules %s: %w", where, err)
		}
		discs := make([]scenescatter.ScatterDisc, len(pts))
		for k := range pts {
			pts[k].Layer = l.Name
			discs[k] = scenescatter.ScatterDisc{X: pts[k].Pos[0], Z: pts[k].Pos[2], Radius: l.Footprint * pts[k].Scale}
		}
		zb.layers[l.Name] = discs
		out = append(out, scenescatter.ScatterLayerResult{Name: l.Name, Assets: l.Assets, Stats: stats, Points: pts})
	}
	return out, nil
}

// ScatterZonePrims turns the zones that are not layer zones into XZ primitives, reading each mesh and navmesh file once; layer zones, which need the layers placed before them, are skipped.
func ScatterZonePrims(surface *sceneclothedit1.Scene, zones []scenescatter.ScatterZone, load ScatterRuleLoader) ([][]scenescatter.ScatterZonePrim, error) {
	zb := scatterZoneBuilder{surface: surface, load: load, meshes: map[string][]scenescatter.ScatterZonePrim{}, navmeshes: map[string]*scenescatter.NavMeshData{}, layers: map[string][]scenescatter.ScatterDisc{}}
	out := make([][]scenescatter.ScatterZonePrim, len(zones))
	for i, z := range zones {
		if z.Layer != "" {
			continue
		}
		ps, err := zb.zone(z)
		if err != nil {
			return nil, fmt.Errorf("scene: scatter zone %d: %w", i, err)
		}
		out[i] = ps
	}
	return out, nil
}

func (l ScatterLayerSpec) ScatterOptions(load ScatterRuleLoader) (scenescatter.ScatterOptions, error) {
	rule := scenescatter.ScatterLayerRule{MinSpacing: l.MinDist, MinSlopeDeg: l.MinSlope, MaxSlopeDeg: 90, NormalAlign: l.NormalAlign}
	if l.MaxSlope != nil {
		rule.MaxSlopeDeg = *l.MaxSlope
	}
	switch len(l.Scale) {
	case 1:
		rule.ScaleMin, rule.ScaleMax = l.Scale[0], l.Scale[0]
	case 2:
		rule.ScaleMin, rule.ScaleMax = l.Scale[0], l.Scale[1]
	}
	opts := rule.ScatterOptions()
	opts.Count = l.Count
	opts.Density = l.Density
	opts.YawRandom = l.YawRandom == nil || *l.YawRandom
	opts.TiltMaxDeg = l.TiltMax
	opts.Sink = l.Sink
	opts.InstanceCount = max(1, len(l.Assets))
	opts.Weights = l.Weights
	if l.MinHeight != nil {
		opts.HasMinHeight, opts.MinHeight = true, *l.MinHeight
	}
	if l.MaxHeight != nil {
		opts.HasMaxHeight, opts.MaxHeight = true, *l.MaxHeight
	}
	if l.DensityAttr != "" {
		attr, err := scenescatter.ParseScatterDensityAttr(l.DensityAttr)
		if err != nil {
			return opts, fmt.Errorf("densityAttr: %w", err)
		}
		if (attr.Kind == scenescatter.ScatterDensityTexture) != (l.DensityTexture != "") {
			return opts, errors.New("densityTexture goes with densityAttr texture:<channel> and only with it")
		}
		if l.DensityTexture != "" {
			if load.Image == nil {
				return opts, errors.New("densityTexture: no image loader")
			}
			img, err := load.Image(l.DensityTexture)
			if err != nil {
				return opts, fmt.Errorf("densityTexture: %w", err)
			}
			attr.Texture = img
		}
		attr.Threshold = l.DensityThreshold
		opts.DensityAttr = &attr
	}
	return opts, nil
}

// scatterZoneBuilder turns zones into XZ primitives, reading each mesh and navmesh file once.
type scatterZoneBuilder struct {
	surface   *sceneclothedit1.Scene
	load      ScatterRuleLoader
	surfaceWM []sceneworldmesh.WorldMesh
	meshes    map[string][]scenescatter.ScatterZonePrim
	navmeshes map[string]*scenescatter.NavMeshData
	layers    map[string][]scenescatter.ScatterDisc
}

func (b *scatterZoneBuilder) prims(zones []scenescatter.ScatterZone, where string) ([]scenescatter.ScatterZonePrim, error) {
	var out []scenescatter.ScatterZonePrim
	for i, z := range zones {
		ps, err := b.zone(z)
		if err != nil {
			return nil, fmt.Errorf("scene: scatter rules %s[%d]: %w", where, i, err)
		}
		out = append(out, ps...)
	}
	return out, nil
}

func (b *scatterZoneBuilder) zone(z scenescatter.ScatterZone) ([]scenescatter.ScatterZonePrim, error) {
	d := z.Distance
	switch {
	case z.Layer != "":
		discs := b.layers[z.Layer]
		out := make([]scenescatter.ScatterZonePrim, len(discs))
		for i, disc := range discs {
			out[i] = scenescatter.NewScatterDiscPrim(disc, d)
		}
		return out, nil
	case z.Node != "":
		if b.surfaceWM == nil {
			b.surfaceWM = sceneclothedit3.WorldMeshes(b.surface)
		}
		var out []scenescatter.ScatterZonePrim
		for _, wm := range b.surfaceWM {
			if ok, _ := path.Match(z.Node, wm.Object); ok {
				out = scenescatterrules.AppendTrianglePrims(out, wm, d)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("node %q matches no object of the surface", z.Node)
		}
		return out, nil
	case len(z.Spline) > 0:
		xz, _ := scenescatter.ZonePointsXZ(z.Spline)
		ctrl := make([][3]float64, len(xz))
		for i, p := range xz {
			ctrl[i] = [3]float64{p[0], 0, p[1]}
		}
		samples, err := SampleRoadSplineUniform(ctrl, z.Closed, 0)
		if err != nil {
			return nil, fmt.Errorf("spline: %w", err)
		}
		margin := z.Width/2 + d
		out := make([]scenescatter.ScatterZonePrim, 0, len(samples)-1)
		for i := 1; i < len(samples); i++ {
			a, c := samples[i-1].Pos, samples[i].Pos
			out = append(out, scenescatter.NewScatterSegmentPrim([2]float64{a[0], a[2]}, [2]float64{c[0], c[2]}, margin))
		}
		return out, nil
	case z.Mesh != "":
		base, ok := b.meshes[z.Mesh]
		if !ok {
			if b.load.Mesh == nil {
				return nil, errors.New("mesh: no model loader")
			}
			sc, err := b.load.Mesh(z.Mesh)
			if err != nil {
				return nil, fmt.Errorf("mesh %s: %w", z.Mesh, err)
			}
			for _, wm := range sceneclothedit3.WorldMeshes(sc) {
				base = scenescatterrules.AppendTrianglePrims(base, wm, 0)
			}
			if len(base) == 0 {
				return nil, fmt.Errorf("mesh %s has no triangles", z.Mesh)
			}
			b.meshes[z.Mesh] = base
		}
		return scenescatter.WithScatterMargin(base, d), nil
	case z.NavMesh != "":
		nm, err := b.navmesh(z.NavMesh)
		if err != nil {
			return nil, err
		}
		return scenescatter.NavMeshZonePrims(nm, z.Areas, d)
	default:
		xz, _ := scenescatter.ZonePointsXZ(z.Polygon)
		return []scenescatter.ScatterZonePrim{scenescatter.NewScatterPolyPrim(xz, d)}, nil
	}
}

func (b *scatterZoneBuilder) navmesh(p string) (*scenescatter.NavMeshData, error) {
	if nm, ok := b.navmeshes[p]; ok {
		return nm, nil
	}
	if b.load.File == nil {
		return nil, errors.New("navmesh: no file loader")
	}
	data, err := b.load.File(p)
	if err != nil {
		return nil, fmt.Errorf("navmesh %s: %w", p, err)
	}
	var nm scenescatter.NavMeshData
	if err := json.Unmarshal(data, &nm); err != nil {
		return nil, fmt.Errorf("navmesh %s: %w", p, err)
	}
	b.navmeshes[p] = &nm
	return &nm, nil
}
