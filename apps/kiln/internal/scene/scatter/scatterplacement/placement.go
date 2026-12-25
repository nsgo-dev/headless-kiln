// Package scatterplacement writes kiln scatter's layers as an NSGo Game procedural placement (pkg/procgen *.placement.yaml) that the game re-runs on its terrain, per streamed cell, instead of baked instances; kiln scatter -engine nsgo calls it.
package scatterplacement

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// Handling values of a Note.
const (
	Approximated = "approximated"
	Dropped      = "dropped"
)

// Options configures Build.
type Options struct {
	// Seed is kiln scatter's -seed: it seeds kiln's own layers and becomes the placement's seed.
	Seed int64
	// Name is the stem of every file Build writes, such as forest for forest.placement.yaml.
	Name string
	// HeightmapRes is the number of heightmap samples along the longer side of the surface; 0 means DefaultHeightmapRes.
	HeightmapRes int
	// Protos maps each asset as a layer lists it to the mesh path the placement spawns.
	Protos map[string]string
}

// File is one file Build writes beside the placement.
type File struct {
	Name string
	Role string
	Data []byte
}

// Note records a scatter option NSGo Game's placement has no equivalent for, and what Build did with it.
type Note struct {
	Layer    string `json:"layer,omitempty"`
	Option   string `json:"option"`
	Handling string `json:"handling"`
	Detail   string `json:"detail"`
}

// LayerReport is one layer's placement steps and its point count from kiln and from NSGo Game on the same surface. DensityMap is the density map file its density filter names, relative to the placement.
type LayerReport struct {
	Name        string   `json:"name"`
	Steps       []string `json:"steps"`
	Density     float64  `json:"density,omitempty"`
	MinDistance float64  `json:"minDistance,omitempty"`
	Keep        float64  `json:"keep,omitempty"`
	DensityMap  string   `json:"densityMap,omitempty"`
	Kiln        int      `json:"kiln"`
	NSGo        int      `json:"nsgo"`
	Streaming   string   `json:"streaming"`
}

// Report is what -json says about the placement. DensityMaps maps each baked density map, a densityAttr layer's name or coverage, to the file written beside the placement, which NSGo Game loads by that path (sceneformat.ResolvePlacementDensityMaps).
type Report struct {
	File        string            `json:"file,omitempty"`
	Seed        uint64            `json:"seed"`
	Terrain     string            `json:"terrain"`
	Heightmap   [2]int            `json:"heightmap"`
	CellSize    float64           `json:"cellSize"`
	DensityMaps map[string]string `json:"densityMaps,omitempty"`
	Prototypes  []string          `json:"prototypes,omitempty"`
	Layers      []LayerReport     `json:"layers"`
	Notes       []Note            `json:"notes"`
	Files       []string          `json:"files,omitempty"`
	Scene       string            `json:"scene,omitempty"`
	Objects     int               `json:"objects,omitempty"`
}

// Result is a built placement with the files it needs and the input that runs it on the surface it was built for.
type Result struct {
	Placement *procgen.Placement
	// Input runs Placement on the baked terrain and density maps, the maps keyed by the file names the density filters give, as NSGo Game loads them from the files.
	Input procgen.PlacementInput
	// Files are the placement, terrain, heightmap and density maps, placement first.
	Files []File
	// Kiln is kiln's own scatter of the same rules on the same surface.
	Kiln   []scenescatter.ScatterLayerResult
	Report Report
}

// layerPlan is one layer's translation, with the parameters calibration tunes.
type layerPlan struct {
	spec      scenewaterbody.ScatterLayerSpec
	id        string
	poisson   bool
	density   float64
	keep      float64
	mapName   string
	shapes    []procgen.PlacementShape
	clear     []procgen.PlacementStep
	near      []procgen.PlacementStep
	spawnMesh string
	spawn     []procgen.PlacementSpawn
}

// Build translates rules into a placement for the surface, bakes the surface into the terrain the placement runs on, and sizes each layer so that NSGo Game places as many points on it as kiln's own scatter does.
func Build(surface *sceneclothedit1.Scene, rules *scenewaterbody.ScatterRules, load scenewaterbody.ScatterRuleLoader, opts Options) (*Result, error) {
	if opts.Name == "" {
		return nil, errors.New("placement: no file name")
	}
	kiln, err := scenewaterbody.ScatterByRules(surface, rules, opts.Seed, load)
	if err != nil {
		return nil, err
	}
	var verts [][3]float64
	var tris [][3]int32
	for _, wm := range sceneclothedit3.WorldMeshes(surface) {
		base := int32(len(verts))
		verts = append(verts, wm.Verts...)
		for _, t := range wm.Tris {
			tris = append(tris, [3]int32{t[0] + base, t[1] + base, t[2] + base})
		}
	}
	res := opts.HeightmapRes
	if res == 0 {
		res = DefaultHeightmapRes
	}
	g, err := newGrid(verts, res)
	if err != nil {
		return nil, fmt.Errorf("placement: %w", err)
	}
	ter, err := bakeTerrain(g, verts, tris, opts.Name)
	if err != nil {
		return nil, fmt.Errorf("placement: %w", err)
	}

	r := &Result{Kiln: kiln, Input: procgen.PlacementInput{Heightmap: ter.hm, DensityMaps: map[string]*world3d.DensityMap{}}}
	r.Report = Report{Seed: uint64(opts.Seed), Terrain: opts.Name + ".terrain.yaml", Heightmap: [2]int{g.cols, g.rows}, CellSize: roundSig(g.cell), Notes: []Note{}}
	note := func(layer, option, handling, format string, args ...any) {
		r.Report.Notes = append(r.Report.Notes, Note{Layer: layer, Option: option, Handling: handling, Detail: fmt.Sprintf(format, args...)})
	}
	surfaceDetail := fmt.Sprintf("baked top-down to a %dx%d heightmap at %.4g m (%s), keeping only the topmost surface under each sample", g.cols, g.rows, g.cell, r.Report.Terrain)
	if ter.partial {
		surfaceDetail += "; samples outside the surface get density 0 from a density map"
	}
	note("", "surface", Approximated, "%s", surfaceDetail)

	// One zone builder reads every mesh and navmesh file once: global keep-outs first, then each layer's keep-outs and near zones.
	var zones []scenescatter.ScatterZone
	zones = append(zones, rules.KeepOut...)
	for _, l := range rules.Layers {
		zones = append(zones, l.KeepOut...)
		zones = append(zones, l.Near...)
	}
	prims, err := scenewaterbody.ScatterZonePrims(surface, zones, load)
	if err != nil {
		return nil, err
	}
	var global []procgen.PlacementShape
	for i := range rules.KeepOut {
		global = append(global, zoneShapes(prims[i])...)
	}
	at := len(rules.KeepOut)

	files := []File{
		{Name: opts.Name + ".terrain.yaml", Role: "terrain"},
		{Name: ter.doc.Heightmap, Role: "heightmap", Data: ter.heightPN},
	}
	if files[0].Data, err = world3d.EncodeTerrain(ter.doc); err != nil {
		return nil, fmt.Errorf("placement: %w", err)
	}
	r.Report.DensityMaps = map[string]string{}
	// addMap writes a density map beside the placement and returns its file name, which the density filter names so NSGo Game's ResolvePlacementDensityMaps loads it relative to the placement.
	addMap := func(name string, factor func(int) float64) (string, error) {
		img := ter.densityImage(factor)
		data, err := encodePNG(img)
		if err != nil {
			return "", err
		}
		file := opts.Name + "." + name + ".density.png"
		files = append(files, File{Name: file, Role: "densitymap", Data: data})
		r.Input.DensityMaps[file] = world3d.LoadDensityMapGray(img)
		r.Report.DensityMaps[name] = file
		return file, nil
	}

	plans := make([]*layerPlan, len(rules.Layers))
	ids := map[string]string{}
	maxScale := map[string]float64{}
	for li, l := range rules.Layers {
		p := &layerPlan{spec: l, id: l.Name, keep: 1, poisson: l.MinDist > 0}
		plans[li] = p
		ids[l.Name] = p.id
		lo, hi := 1.0, 1.0
		switch len(l.Scale) {
		case 1:
			lo, hi = l.Scale[0], l.Scale[0]
		case 2:
			lo, hi = l.Scale[0], l.Scale[1]
		}
		maxScale[l.Name] = hi
		if len(l.Assets) == 0 {
			return nil, fmt.Errorf("placement: layer %q needs assets to spawn", l.Name)
		}
		var total float64
		for ai, a := range l.Assets {
			w := 1.0
			if len(l.Weights) > 0 {
				w = l.Weights[ai]
			}
			if w <= 0 {
				continue
			}
			total += w
			mesh, ok := opts.Protos[a]
			if !ok {
				return nil, fmt.Errorf("placement: layer %q asset %q has no prototype", l.Name, a)
			}
			e := procgen.PlacementSpawn{Mesh: mesh}
			if len(l.Weights) > 0 {
				e.Weight = roundSig(w)
			}
			p.spawn = append(p.spawn, e)
		}
		if total <= 0 {
			return nil, fmt.Errorf("placement: layer %q has no asset with a positive weight", l.Name)
		}
		if len(p.spawn) == 1 {
			p.spawnMesh, p.spawn = p.spawn[0].Mesh, nil
		}
		if (lo != 1 || hi != 1) && lo <= 0 {
			return nil, fmt.Errorf("placement: layer %q scale %v is not above 0, which NSGo Game's scale range needs", l.Name, lo)
		}

		p.shapes = append(p.shapes, global...)
		for j, z := range l.KeepOut {
			if z.Layer != "" {
				d := zoneRadius(rules, z, maxScale)
				if d <= 0 {
					continue
				}
				p.clear = append(p.clear, procgen.PlacementStep{ID: fmt.Sprintf("%s.clear-%s", p.id, z.Layer), Filter: procgen.FilterDistanceTo, To: ids[z.Layer], MinDistance: roundSig(d)})
				if layerScaleVaries(rules, z.Layer) {
					note(l.Name, fmt.Sprintf("keepOut[%d].layer", j), Approximated, "keeps %.4g m from every %s point, its footprint at the largest scale plus distance, where kiln grows each instance by its own scale", d, z.Layer)
				}
				continue
			}
			p.shapes = append(p.shapes, zoneShapes(prims[at+j])...)
		}
		at += len(l.KeepOut)
		layerNear := 0
		for j, z := range l.Near {
			if z.Layer == "" {
				// NSGo Game v0.7.0 has no filter that keeps points inside shapes, only subtract (pkg/procgen/placement.go:44).
				note(l.Name, fmt.Sprintf("near[%d]", j), Dropped, "NSGo Game's placement filters keep points only outside shapes (subtract) or near other steps' points (distanceTo), so a near zone that is not a layer is not written")
				continue
			}
			d := zoneRadius(rules, z, maxScale)
			if d <= 0 {
				note(l.Name, fmt.Sprintf("near[%d].layer", j), Dropped, "a near zone of radius 0 would keep nothing, but distanceTo reads maxDistance 0 as no limit")
				continue
			}
			layerNear++
			p.near = append(p.near, procgen.PlacementStep{ID: fmt.Sprintf("%s.near-%s", p.id, z.Layer), Filter: procgen.FilterDistanceTo, To: ids[z.Layer], MaxDistance: roundSig(d)})
			if layerScaleVaries(rules, z.Layer) {
				note(l.Name, fmt.Sprintf("near[%d].layer", j), Approximated, "stays within %.4g m of a %s point, its footprint at the largest scale plus distance, where kiln grows each instance by its own scale", d, z.Layer)
			}
		}
		at += len(l.Near)
		if layerNear > 1 {
			note(l.Name, "near", Approximated, "each near layer is its own distanceTo filter, so a point must be near every one of them, where kiln keeps it near any")
		}

		switch {
		case l.DensityAttr != "":
			so, err := l.ScatterOptions(load)
			if err != nil {
				return nil, fmt.Errorf("placement: layer %q: %w", l.Name, err)
			}
			dv, dt, field, err := sceneclothedit1.ScatterSurfaceWithDensity(surface, *so.DensityAttr)
			if err != nil {
				return nil, fmt.Errorf("placement: layer %q: %w", l.Name, err)
			}
			hits := g.raster(dv, dt)
			if p.mapName, err = addMap(p.id, func(i int) float64 {
				h := hits[i]
				if !h.ok {
					return 0
				}
				return field.Value(dt[h.tri], h.b0, h.b1, h.b2)
			}); err != nil {
				return nil, err
			}
			detail := fmt.Sprintf("baked from %s into density map %s, which a density filter names and NSGo Game loads beside the placement", l.DensityAttr, p.mapName)
			if l.DensityThreshold > 0 {
				detail += fmt.Sprintf(", with samples below densityThreshold %g written as 0", l.DensityThreshold)
			}
			note(l.Name, "densityAttr", Approximated, "%s", detail)
		case ter.partial:
			file, ok := r.Report.DensityMaps["coverage"]
			if !ok {
				if file, err = addMap("coverage", nil); err != nil {
					return nil, err
				}
			}
			p.mapName = file
		}

		maxSlope := 90.0
		if l.MaxSlope != nil {
			maxSlope = *l.MaxSlope
		}
		if maxSlope > 90 {
			note(l.Name, "maxSlope", Approximated, "a heightmap has no face past vertical and NSGo Game's slope filter stops at 90 degrees, so %g reads as 90", maxSlope)
		}
		if l.MinSlope > 90 {
			return nil, fmt.Errorf("placement: layer %q minSlope %g is past vertical, which a heightmap has no face for", l.Name, l.MinSlope)
		}
		if l.Sink != 0 && l.NormalAlign > 0 {
			note(l.Name, "sink", Approximated, "written as heightOffset %g, which lowers each object straight down, where kiln sinks it along its up axis leaned by normalAlign, so on a slope kiln's objects also shift downhill", -l.Sink)
		}
		if p.poisson {
			note(l.Name, "minDist", Approximated, "spaced by minDistance %g m measured top-down in XZ, where kiln measures it in 3D, so slopes space NSGo Game's points slightly wider", l.MinDist)
		}
	}

	// Size each layer in order, since later layers' distanceTo filters read the earlier ones. Workaround: a surface step's count applies before the filters after it (pkg/procgen/placement_surface.go:177) and per streamed cell, so a layer is sized by density instead.
	var steps []procgen.PlacementStep
	for li, p := range plans {
		P := kiln[li].Stats.PlacedCount
		sizeOpt := "count"
		if p.spec.Density > 0 {
			sizeOpt = "density"
		}
		if p.poisson {
			p.keep = 1
		} else if P > 0 {
			p.density = float64(P) / ter.footprintArea()
		} else {
			switch {
			case p.spec.Density > 0:
				p.density = p.spec.Density
			default:
				n := p.spec.Count
				if n == 0 {
					n = scenescatter.DefaultScatterCount
				}
				p.density = float64(n) / ter.footprintArea()
			}
			note(p.spec.Name, sizeOpt, Approximated, "kiln places no points on this surface, so the layer keeps the density its count or density asks for without calibration")
		}
		run := func() (int, error) {
			pl := &procgen.Placement{Version: procgen.PlacementVersion, Seed: uint64(opts.Seed), Steps: append(append([]procgen.PlacementStep{}, steps...), p.steps()...)}
			pts, err := pl.Points(r.Input)
			if err != nil {
				return 0, err
			}
			n := 0
			for _, pt := range pts {
				if pt.Step == p.id {
					n++
				}
			}
			return n, nil
		}
		// The surface sampler adds candidates as its density grows, and the density filter keeps a point when its fixed draw is below keep, so the count only grows with either parameter and bisection finds the value that places kiln's count.
		param := &p.density
		if p.poisson {
			param = &p.keep
		}
		eval := func(v float64) (int, error) {
			*param = v
			return run()
		}
		K, err := eval(*param)
		if err != nil {
			return nil, fmt.Errorf("placement: layer %q: %w", p.spec.Name, err)
		}
		tol := max(1, int(math.Round(0.02*float64(P))))
		if P > 0 && K != P && !(p.poisson && K < P) {
			lo, hi := 0.0, *param
			best, bestK := *param, K
			if K < P {
				for range 30 {
					lo, hi = hi, hi*2
					k, err := eval(hi)
					if err != nil {
						return nil, fmt.Errorf("placement: layer %q: %w", p.spec.Name, err)
					}
					if abs(k-P) < abs(bestK-P) {
						best, bestK = hi, k
					}
					if k >= P {
						break
					}
				}
			}
			for range 40 {
				if bestK == P {
					break
				}
				mid := (lo + hi) / 2
				k, err := eval(mid)
				if err != nil {
					return nil, fmt.Errorf("placement: layer %q: %w", p.spec.Name, err)
				}
				if abs(k-P) < abs(bestK-P) {
					best, bestK = mid, k
				}
				if k < P {
					lo = mid
				} else {
					hi = mid
				}
			}
			if K, err = eval(best); err != nil {
				return nil, fmt.Errorf("placement: layer %q: %w", p.spec.Name, err)
			}
		}
		switch {
		case p.poisson && K < P-tol:
			note(p.spec.Name, sizeOpt, Approximated, "minDistance %g m leaves room for %d points after the filters, fewer than kiln's %d", p.spec.MinDist, K, P)
		case p.poisson:
			note(p.spec.Name, sizeOpt, Approximated, "a Poisson disk fills the terrain at minDistance and a density filter keeps %.4g of the points, which gives %d here for kiln's %d", p.keep, K, P)
		case P > 0:
			note(p.spec.Name, sizeOpt, Approximated, "NSGo Game samples %.4g candidates per m^2 of the terrain's footprint before its filters; that density gives %d points here for kiln's %d", roundSig(p.density), K, P)
		}
		steps = append(steps, p.steps()...)
		lr := LayerReport{Name: p.spec.Name, DensityMap: p.mapName, Kiln: P, NSGo: K}
		for _, s := range p.steps() {
			lr.Steps = append(lr.Steps, s.ID)
		}
		if p.poisson {
			lr.MinDistance = p.spec.MinDist
			if p.keep < 1 {
				lr.Keep = roundSig(p.keep)
			}
		} else {
			lr.Density = roundSig(p.density)
		}
		lr.Streaming = streaming(steps, p.id)
		r.Report.Layers = append(r.Report.Layers, lr)
	}
	r.Placement = &procgen.Placement{Version: procgen.PlacementVersion, Seed: uint64(opts.Seed), Steps: steps}
	data, err := procgen.EncodePlacement(r.Placement)
	if err != nil {
		return nil, fmt.Errorf("placement: %w", err)
	}
	r.Files = append([]File{{Name: opts.Name + ".placement.yaml", Role: "placement", Data: data}}, files...)
	return r, nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// zoneRadius is the distance a layer zone keeps from each point of its layer: the layer's footprint at its largest scale plus the zone's distance.
func zoneRadius(rules *scenewaterbody.ScatterRules, z scenescatter.ScatterZone, maxScale map[string]float64) float64 {
	for _, l := range rules.Layers {
		if l.Name == z.Layer {
			return l.Footprint*maxScale[l.Name] + z.Distance
		}
	}
	return z.Distance
}

func layerScaleVaries(rules *scenewaterbody.ScatterRules, name string) bool {
	for _, l := range rules.Layers {
		if l.Name == name {
			return l.Footprint > 0 && len(l.Scale) == 2 && l.Scale[0] != l.Scale[1]
		}
	}
	return false
}

// steps writes the layer as placement steps: a surface sampler, then its slope, height, keep-out, clearance, near and density filters, the last one named after the layer and carrying the transform and the spawn.
func (p *layerPlan) steps() []procgen.PlacementStep {
	l := p.spec
	sample := procgen.PlacementStep{ID: p.id + ".sample", Sampler: procgen.SamplerSurface}
	if p.poisson {
		sample.MinDistance = l.MinDist
	} else {
		sample.Density = roundSig(p.density)
	}
	out := []procgen.PlacementStep{sample}
	add := func(s procgen.PlacementStep) {
		s.Input = out[len(out)-1].ID
		out = append(out, s)
	}
	maxSlope := 90.0
	if l.MaxSlope != nil {
		maxSlope = math.Min(*l.MaxSlope, 90)
	}
	if l.MinSlope > 0 || maxSlope < 90 {
		s := procgen.PlacementStep{ID: p.id + ".slope", Filter: procgen.FilterSlope}
		if l.MinSlope > 0 {
			v := l.MinSlope
			s.MinSlope = &v
		}
		if maxSlope < 90 {
			v := maxSlope
			s.MaxSlope = &v
		}
		add(s)
	}
	if l.MinHeight != nil || l.MaxHeight != nil {
		add(procgen.PlacementStep{ID: p.id + ".height", Filter: procgen.FilterHeight, MinHeight: l.MinHeight, MaxHeight: l.MaxHeight})
	}
	if len(p.shapes) > 0 {
		add(procgen.PlacementStep{ID: p.id + ".keepout", Filter: procgen.FilterSubtract, Shapes: p.shapes})
	}
	for _, s := range p.clear {
		add(s)
	}
	for _, s := range p.near {
		add(s)
	}
	if p.mapName != "" || p.keep < 1 {
		add(procgen.PlacementStep{ID: p.id + ".density", Filter: procgen.FilterDensity, Density: roundSig(p.keep), DensityMap: p.mapName})
	}
	last := &out[len(out)-1]
	last.ID = p.id
	if l.YawRandom == nil || *l.YawRandom {
		last.Rotation = []float64{0, 360}
	}
	switch len(l.Scale) {
	case 1:
		if l.Scale[0] != 1 {
			last.Scale = []float64{l.Scale[0], l.Scale[0]}
		}
	case 2:
		if l.Scale[0] != 1 || l.Scale[1] != 1 {
			last.Scale = []float64{l.Scale[0], l.Scale[1]}
		}
	}
	if l.TiltMax > 0 {
		last.Tilt = []float64{0, l.TiltMax}
	}
	if l.Sink != 0 {
		last.HeightOffset = []float64{-l.Sink, -l.Sink}
	}
	last.AlignToNormal = l.NormalAlign
	last.Mesh = p.spawnMesh
	last.Spawn = p.spawn
	return out
}

// streaming says how the layer whose last step is id behaves when NSGo Game runs it per streamed cell (procgen.Placement.PointsForCell), by NSGo Game's rules (pkg/procgen/placement_seamless.go): a sampler is seamless unless it is a shape sampler, a surface sampler with foliageSeed or a sampler that keeps count points, and a filter is seamless when its input and a distanceTo filter's target are.
func streaming(steps []procgen.PlacementStep, id string) string {
	byID := make(map[string]procgen.PlacementStep, len(steps))
	seamless := make(map[string]bool, len(steps))
	why := map[string]string{}
	for _, s := range steps {
		byID[s.ID] = s
		switch {
		case s.Sampler == procgen.SamplerShape:
			why[s.ID] = fmt.Sprintf("the shape sampler %s samples each cell on its own", s.ID)
		case s.Sampler == procgen.SamplerSurface && s.FoliageSeed != nil:
			why[s.ID] = fmt.Sprintf("the foliage sampler %s samples each cell on its own", s.ID)
		case s.Sampler != "" && s.Count > 0:
			why[s.ID] = fmt.Sprintf("%s keeps %d points per cell rather than per world", s.ID, s.Count)
		case s.Sampler != "":
			seamless[s.ID] = true
		default:
			seamless[s.ID] = seamless[s.Input] && (s.Filter != procgen.FilterDistanceTo || seamless[s.To])
		}
	}
	if seamless[id] {
		return "seamless: every point is sampled at a world-anchored place and draws its filters, rotation and scale from a stream keyed by that place, so the cells' points together are the whole-world points"
	}
	// Walk back from the layer's last step to the samplers that keep it from joining.
	var out []string
	seen := map[string]bool{}
	var walk func(string)
	walk = func(id string) {
		if seen[id] || seamless[id] {
			return
		}
		seen[id] = true
		if w, ok := why[id]; ok {
			out = append(out, w)
			return
		}
		s := byID[id]
		walk(s.Input)
		if s.Filter == procgen.FilterDistanceTo {
			walk(s.To)
		}
	}
	walk(id)
	return strings.Join(out, "; ") + ", so its cells do not join into the whole-world points"
}
