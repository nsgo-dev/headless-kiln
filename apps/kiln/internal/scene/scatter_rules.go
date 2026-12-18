package scene

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"math"
	"path"

	"go.yaml.in/yaml/v3"
)

// ScatterRules is a kiln scatter -rules file: ordered layers, each placed after the ones before it so it can keep clear of or cluster near them, and keep-out zones every layer obeys.
type ScatterRules struct {
	KeepOut []ScatterZone      `yaml:"keepOut"`
	Layers  []ScatterLayerSpec `yaml:"layers"`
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
	Footprint        float64       `yaml:"footprint"`
	MinSlope         float64       `yaml:"minSlope"`
	MaxSlope         *float64      `yaml:"maxSlope"`
	MinHeight        *float64      `yaml:"minHeight"`
	MaxHeight        *float64      `yaml:"maxHeight"`
	Scale            []float64     `yaml:"scale"`
	YawRandom        *bool         `yaml:"yawRandom"`
	TiltMax          float64       `yaml:"tiltMax"`
	NormalAlign      float64       `yaml:"normalAlign"`
	Sink             float64       `yaml:"sink"`
	DensityAttr      string        `yaml:"densityAttr"`
	DensityTexture   string        `yaml:"densityTexture"`
	DensityThreshold float64       `yaml:"densityThreshold"`
	KeepOut          []ScatterZone `yaml:"keepOut"`
	Near             []ScatterZone `yaml:"near"`
}

// ScatterZone is an area in the XZ plane: exactly one of Layer, Node, Spline, Mesh, NavMesh or Polygon, grown by Distance metres.
type ScatterZone struct {
	Distance float64 `yaml:"distance"`
	// Layer is an earlier layer's instances, each grown by its footprint times its scale.
	Layer string `yaml:"layer"`
	// Node globs the names of the surface's objects, whose triangles make the zone.
	Node string `yaml:"node"`
	// Spline is Catmull-Rom control points [x, z] or [x, y, z], as kiln road -points takes them, Width metres wide.
	Spline [][]float64 `yaml:"spline"`
	Closed bool        `yaml:"closed"`
	Width  float64     `yaml:"width"`
	// Mesh is a model file, such as a kiln road output, whose triangles make the zone.
	Mesh string `yaml:"mesh"`
	// NavMesh is a kiln navmesh JSON file; Areas picks its polygons by area type, unwalkable picks its left-out outlines, and none picks every polygon.
	NavMesh string   `yaml:"navmesh"`
	Areas   []string `yaml:"areas"`
	// Polygon is an outline of [x, z] or [x, y, z] points.
	Polygon [][]float64 `yaml:"polygon"`
}

// ScatterRuleLoader reads the files a rules file names, given as written in it.
type ScatterRuleLoader struct {
	Mesh  func(path string) (*Scene, error)
	Image func(path string) (image.Image, error)
	File  func(path string) ([]byte, error)
}

// ScatterLayerResult is one rules layer's placement.
type ScatterLayerResult struct {
	Name   string         `json:"name"`
	Assets []string       `json:"assets,omitempty"`
	Stats  ScatterStats   `json:"stats"`
	Points []ScatterPoint `json:"-"`
}

// ParseScatterRules strictly decodes and checks a rules file.
func ParseScatterRules(data []byte) (*ScatterRules, error) {
	var r ScatterRules
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("scene: parse scatter rules: %w", err)
	}
	if err := r.validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *ScatterRules) validate() error {
	if len(r.Layers) == 0 {
		return errors.New("scene: scatter rules need at least one layer")
	}
	for i, z := range r.KeepOut {
		if z.Layer != "" {
			return fmt.Errorf("scene: scatter rules keepOut[%d]: a layer zone belongs to a layer's own keepOut or near", i)
		}
		if err := z.validate(); err != nil {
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
		if !finiteNonNeg(l.Footprint) {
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
			zones []ScatterZone
		}{{"keepOut", l.KeepOut}, {"near", l.Near}} {
			for j, z := range zones.zones {
				if err := z.validate(); err != nil {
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

func (z ScatterZone) validate() error {
	sources := 0
	for _, set := range []bool{z.Layer != "", z.Node != "", len(z.Spline) > 0, z.Mesh != "", z.NavMesh != "", len(z.Polygon) > 0} {
		if set {
			sources++
		}
	}
	if sources != 1 {
		return errors.New("a zone takes exactly one of layer, node, spline, mesh, navmesh or polygon")
	}
	if !finiteNonNeg(z.Distance) {
		return fmt.Errorf("distance must be finite and >= 0, got %v", z.Distance)
	}
	if !finiteNonNeg(z.Width) {
		return fmt.Errorf("width must be finite and >= 0, got %v", z.Width)
	}
	if (z.Width != 0 || z.Closed) && len(z.Spline) == 0 {
		return errors.New("width and closed go with spline")
	}
	if len(z.Areas) > 0 && z.NavMesh == "" {
		return errors.New("areas go with navmesh")
	}
	if z.Node != "" {
		if _, err := path.Match(z.Node, ""); err != nil {
			return fmt.Errorf("node %q: %w", z.Node, err)
		}
	}
	if len(z.Spline) > 0 {
		if len(z.Spline) < 2 {
			return fmt.Errorf("spline needs at least 2 points, got %d", len(z.Spline))
		}
		if _, err := zonePointsXZ(z.Spline); err != nil {
			return fmt.Errorf("spline: %w", err)
		}
	}
	if len(z.Polygon) > 0 {
		if len(z.Polygon) < 3 {
			return fmt.Errorf("polygon needs at least 3 points, got %d", len(z.Polygon))
		}
		if _, err := zonePointsXZ(z.Polygon); err != nil {
			return fmt.Errorf("polygon: %w", err)
		}
	}
	return nil
}

func finiteNonNeg(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

// zonePointsXZ reads [x, z] or [x, y, z] points as XZ pairs.
func zonePointsXZ(pts [][]float64) ([][2]float64, error) {
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		switch len(p) {
		case 2:
			out[i] = [2]float64{p[0], p[1]}
		case 3:
			out[i] = [2]float64{p[0], p[2]}
		default:
			return nil, fmt.Errorf("point %d has %d values, want [x, z] or [x, y, z]", i, len(p))
		}
		if math.IsNaN(out[i][0]) || math.IsInf(out[i][0], 0) || math.IsNaN(out[i][1]) || math.IsInf(out[i][1], 0) {
			return nil, fmt.Errorf("point %d is not finite", i)
		}
	}
	return out, nil
}

// ScatterByRules places every layer of rules on surface in order. Each layer's PRNG is seeded from seed and its name, so a layer's points depend only on the seed, its own rule and the layers it refers to.
func ScatterByRules(surface *Scene, rules *ScatterRules, seed int64, load ScatterRuleLoader) ([]ScatterLayerResult, error) {
	if surface == nil || surface.Built == nil {
		return nil, errors.New("scene: nil built surface scene")
	}
	if err := rules.validate(); err != nil {
		return nil, err
	}
	zb := scatterZoneBuilder{surface: surface, load: load, meshes: map[string][]scatterZonePrim{}, navmeshes: map[string]*NavMeshData{}, layers: map[string][]scatterDisc{}}
	globalPrims, err := zb.prims(rules.KeepOut, "keepOut")
	if err != nil {
		return nil, err
	}
	out := make([]ScatterLayerResult, 0, len(rules.Layers))
	for i, l := range rules.Layers {
		where := fmt.Sprintf("layers[%d] (%s)", i, l.Name)
		opts, err := l.scatterOptions(load)
		if err != nil {
			return nil, fmt.Errorf("scene: scatter rules %s: %w", where, err)
		}
		opts.Seed = scatterLayerSeed(seed, l.Name)
		keepPrims, err := zb.prims(l.KeepOut, where+" keepOut")
		if err != nil {
			return nil, err
		}
		nearPrims, err := zb.prims(l.Near, where+" near")
		if err != nil {
			return nil, err
		}
		var keep, near *scatterZoneSet
		if all := append(append([]scatterZonePrim{}, globalPrims...), keepPrims...); len(all) > 0 {
			keep = newScatterZoneSet(all)
		}
		if len(l.Near) > 0 {
			near = newScatterZoneSet(nearPrims)
		}
		if keep != nil || near != nil {
			opts.Reject = func(p [3]float64) bool {
				if keep != nil && keep.hit(p[0], p[2]) {
					return true
				}
				return near != nil && !near.hit(p[0], p[2])
			}
		}
		pts, stats, err := ScatterPointsFromScene(surface, opts)
		if err != nil {
			return nil, fmt.Errorf("scene: scatter rules %s: %w", where, err)
		}
		discs := make([]scatterDisc, len(pts))
		for k := range pts {
			pts[k].Layer = l.Name
			discs[k] = scatterDisc{x: pts[k].Pos[0], z: pts[k].Pos[2], radius: l.Footprint * pts[k].Scale}
		}
		zb.layers[l.Name] = discs
		out = append(out, ScatterLayerResult{Name: l.Name, Assets: l.Assets, Stats: stats, Points: pts})
	}
	return out, nil
}

func scatterLayerSeed(seed int64, name string) int64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	return seed ^ int64(h.Sum64()&0x7fffffffffffffff)
}

func (l ScatterLayerSpec) scatterOptions(load ScatterRuleLoader) (ScatterOptions, error) {
	rule := scatterLayerRule{minSpacing: l.MinDist, minSlopeDeg: l.MinSlope, maxSlopeDeg: 90, normalAlign: l.NormalAlign}
	if l.MaxSlope != nil {
		rule.maxSlopeDeg = *l.MaxSlope
	}
	switch len(l.Scale) {
	case 1:
		rule.scaleMin, rule.scaleMax = l.Scale[0], l.Scale[0]
	case 2:
		rule.scaleMin, rule.scaleMax = l.Scale[0], l.Scale[1]
	}
	opts := rule.scatterOptions()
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
		attr, err := ParseScatterDensityAttr(l.DensityAttr)
		if err != nil {
			return opts, fmt.Errorf("densityAttr: %w", err)
		}
		if (attr.Kind == ScatterDensityTexture) != (l.DensityTexture != "") {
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
	surface   *Scene
	load      ScatterRuleLoader
	surfaceWM []WorldMesh
	meshes    map[string][]scatterZonePrim
	navmeshes map[string]*NavMeshData
	layers    map[string][]scatterDisc
}

func (b *scatterZoneBuilder) prims(zones []ScatterZone, where string) ([]scatterZonePrim, error) {
	var out []scatterZonePrim
	for i, z := range zones {
		ps, err := b.zone(z)
		if err != nil {
			return nil, fmt.Errorf("scene: scatter rules %s[%d]: %w", where, i, err)
		}
		out = append(out, ps...)
	}
	return out, nil
}

func (b *scatterZoneBuilder) zone(z ScatterZone) ([]scatterZonePrim, error) {
	d := z.Distance
	switch {
	case z.Layer != "":
		discs := b.layers[z.Layer]
		out := make([]scatterZonePrim, len(discs))
		for i, disc := range discs {
			out[i] = newScatterDiscPrim(disc, d)
		}
		return out, nil
	case z.Node != "":
		if b.surfaceWM == nil {
			b.surfaceWM = WorldMeshes(b.surface)
		}
		var out []scatterZonePrim
		for _, wm := range b.surfaceWM {
			if ok, _ := path.Match(z.Node, wm.Object); ok {
				out = appendTrianglePrims(out, wm, d)
			}
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("node %q matches no object of the surface", z.Node)
		}
		return out, nil
	case len(z.Spline) > 0:
		xz, _ := zonePointsXZ(z.Spline)
		ctrl := make([][3]float64, len(xz))
		for i, p := range xz {
			ctrl[i] = [3]float64{p[0], 0, p[1]}
		}
		samples, err := sampleRoadSplineUniform(ctrl, z.Closed, 0)
		if err != nil {
			return nil, fmt.Errorf("spline: %w", err)
		}
		margin := z.Width/2 + d
		out := make([]scatterZonePrim, 0, len(samples)-1)
		for i := 1; i < len(samples); i++ {
			a, c := samples[i-1].pos, samples[i].pos
			out = append(out, newScatterSegmentPrim([2]float64{a[0], a[2]}, [2]float64{c[0], c[2]}, margin))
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
			for _, wm := range WorldMeshes(sc) {
				base = appendTrianglePrims(base, wm, 0)
			}
			if len(base) == 0 {
				return nil, fmt.Errorf("mesh %s has no triangles", z.Mesh)
			}
			b.meshes[z.Mesh] = base
		}
		return withScatterMargin(base, d), nil
	case z.NavMesh != "":
		nm, err := b.navmesh(z.NavMesh)
		if err != nil {
			return nil, err
		}
		return navMeshZonePrims(nm, z.Areas, d)
	default:
		xz, _ := zonePointsXZ(z.Polygon)
		return []scatterZonePrim{newScatterPolyPrim(xz, d)}, nil
	}
}

func (b *scatterZoneBuilder) navmesh(p string) (*NavMeshData, error) {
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
	var nm NavMeshData
	if err := json.Unmarshal(data, &nm); err != nil {
		return nil, fmt.Errorf("navmesh %s: %w", p, err)
	}
	b.navmeshes[p] = &nm
	return &nm, nil
}

// navMeshZonePrims selects the polygons of the named areas; unwalkable selects the outlines the mesh left out, and no areas select every polygon.
func navMeshZonePrims(nm *NavMeshData, areas []string, d float64) ([]scatterZonePrim, error) {
	want := map[string]bool{}
	known := map[string]bool{"unwalkable": true}
	for _, a := range nm.Areas {
		known[a.Name] = true
	}
	for _, a := range areas {
		if !known[a] {
			return nil, fmt.Errorf("navmesh has no area %q", a)
		}
		want[a] = true
	}
	var out []scatterZonePrim
	for _, p := range nm.Polys {
		if len(areas) > 0 && !want[p.AreaType] {
			continue
		}
		poly := make([][2]float64, 0, len(p.Vertices))
		for _, vi := range p.Vertices {
			if vi < 0 || vi >= len(nm.Vertices) {
				return nil, fmt.Errorf("navmesh polygon %d indexes vertex %d of %d", p.ID, vi, len(nm.Vertices))
			}
			v := nm.Vertices[vi]
			poly = append(poly, [2]float64{v[0], v[2]})
		}
		if len(poly) >= 3 {
			out = append(out, newScatterPolyPrim(poly, d))
		}
	}
	if want["unwalkable"] {
		for _, outline := range nm.Excluded {
			poly := make([][2]float64, len(outline))
			for i, v := range outline {
				poly[i] = [2]float64{v[0], v[2]}
			}
			if len(poly) >= 3 {
				out = append(out, newScatterPolyPrim(poly, d))
			}
		}
	}
	return out, nil
}

// scatterZonePrim is a disc, segment or polygon in XZ grown by margin.
type scatterZonePrim struct {
	disc     *scatterDisc
	poly     [][2]float64
	seg      [2][2]float64
	isSeg    bool
	margin   float64
	min, max [2]float64
}

func newScatterDiscPrim(d scatterDisc, margin float64) scatterZonePrim {
	r := d.radius + margin
	return scatterZonePrim{disc: &d, margin: margin, min: [2]float64{d.x - r, d.z - r}, max: [2]float64{d.x + r, d.z + r}}
}

func newScatterSegmentPrim(a, b [2]float64, margin float64) scatterZonePrim {
	p := scatterZonePrim{seg: [2][2]float64{a, b}, isSeg: true}
	p.setBounds([][2]float64{a, b}, margin)
	return p
}

func newScatterPolyPrim(poly [][2]float64, margin float64) scatterZonePrim {
	p := scatterZonePrim{poly: poly}
	p.setBounds(poly, margin)
	return p
}

func (p *scatterZonePrim) setBounds(pts [][2]float64, margin float64) {
	p.margin = margin
	p.min = [2]float64{math.Inf(1), math.Inf(1)}
	p.max = [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, q := range pts {
		p.min = [2]float64{math.Min(p.min[0], q[0]-margin), math.Min(p.min[1], q[1]-margin)}
		p.max = [2]float64{math.Max(p.max[0], q[0]+margin), math.Max(p.max[1], q[1]+margin)}
	}
}

func withScatterMargin(base []scatterZonePrim, margin float64) []scatterZonePrim {
	out := make([]scatterZonePrim, len(base))
	for i, p := range base {
		out[i] = newScatterPolyPrim(p.poly, margin)
	}
	return out
}

func appendTrianglePrims(out []scatterZonePrim, wm WorldMesh, margin float64) []scatterZonePrim {
	for _, t := range wm.Tris {
		a, b, c := wm.Verts[t[0]], wm.Verts[t[1]], wm.Verts[t[2]]
		out = append(out, newScatterPolyPrim([][2]float64{{a[0], a[2]}, {b[0], b[2]}, {c[0], c[2]}}, margin))
	}
	return out
}

// hit reports whether (x, z) lies inside the primitive or closer than its margin to it.
func (p *scatterZonePrim) hit(x, z float64) bool {
	if x < p.min[0] || x > p.max[0] || z < p.min[1] || z > p.max[1] {
		return false
	}
	if p.disc != nil {
		return p.disc.within(x, z, p.margin)
	}
	q := [2]float64{x, z}
	if p.isSeg {
		return segDistSqXZ(q, p.seg[0], p.seg[1]) < p.margin*p.margin
	}
	inside := false
	n := len(p.poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		a, b := p.poly[i], p.poly[j]
		if (a[1] > z) != (b[1] > z) && x < (b[0]-a[0])*(z-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	if inside {
		return true
	}
	if p.margin <= 0 {
		return false
	}
	m2 := p.margin * p.margin
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		if segDistSqXZ(q, p.poly[j], p.poly[i]) < m2 {
			return true
		}
	}
	return false
}

func segDistSqXZ(p, a, b [2]float64) float64 {
	abx, abz := b[0]-a[0], b[1]-a[1]
	apx, apz := p[0]-a[0], p[1]-a[1]
	l2 := abx*abx + abz*abz
	t := 0.0
	if l2 > 0 {
		t = clampF64((apx*abx+apz*abz)/l2, 0, 1)
	}
	dx, dz := apx-t*abx, apz-t*abz
	return dx*dx + dz*dz
}

// scatterZoneSet buckets primitives in a uniform XZ grid so a query tests only the primitives whose grown bounds cover its cell.
type scatterZoneSet struct {
	prims  []scatterZonePrim
	origin [2]float64
	cell   float64
	nx, nz int
	cells  [][]int32
}

const scatterZoneGridCells = 128

func newScatterZoneSet(prims []scatterZonePrim) *scatterZoneSet {
	if len(prims) == 0 {
		return &scatterZoneSet{}
	}
	lo := [2]float64{math.Inf(1), math.Inf(1)}
	hi := [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, p := range prims {
		lo = [2]float64{math.Min(lo[0], p.min[0]), math.Min(lo[1], p.min[1])}
		hi = [2]float64{math.Max(hi[0], p.max[0]), math.Max(hi[1], p.max[1])}
	}
	cell := math.Max(math.Max(hi[0]-lo[0], hi[1]-lo[1])/scatterZoneGridCells, 1e-3)
	s := &scatterZoneSet{prims: prims, origin: lo, cell: cell}
	s.nx = int((hi[0]-lo[0])/cell) + 1
	s.nz = int((hi[1]-lo[1])/cell) + 1
	s.cells = make([][]int32, s.nx*s.nz)
	for i, p := range prims {
		x0, z0 := s.cellOf(p.min[0], p.min[1])
		x1, z1 := s.cellOf(p.max[0], p.max[1])
		for cz := z0; cz <= z1; cz++ {
			for cx := x0; cx <= x1; cx++ {
				s.cells[cz*s.nx+cx] = append(s.cells[cz*s.nx+cx], int32(i))
			}
		}
	}
	return s
}

func (s *scatterZoneSet) cellOf(x, z float64) (int, int) {
	cx := min(max(int((x-s.origin[0])/s.cell), 0), s.nx-1)
	cz := min(max(int((z-s.origin[1])/s.cell), 0), s.nz-1)
	return cx, cz
}

// hit reports whether (x, z) falls in any primitive of the set.
func (s *scatterZoneSet) hit(x, z float64) bool {
	if len(s.prims) == 0 {
		return false
	}
	cx, cz := s.cellOf(x, z)
	for _, i := range s.cells[cz*s.nx+cx] {
		if s.prims[i].hit(x, z) {
			return true
		}
	}
	return false
}
