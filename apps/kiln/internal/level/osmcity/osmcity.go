// Package osmcity turns OpenStreetMap data into a city scene, the engine of kiln osm: buildings extruded from their footprints with their heights and roofs, roads built as one kiln roadnet network with its junctions and lane graph, railways as engine splines, and water, parks and land use as flat regions, all on one local tangent plane and optionally draped over an elevation grid.
package osmcity

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/osm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/pathexport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Defaults of Options.
const (
	DefaultLevelHeight = 3.0
	DefaultLevels      = 2
	DefaultLaneWidth   = scenevertex.DefaultRoadNetLaneWidth
)

// Options configures Build.
type Options struct {
	// Origin is the latitude and longitude of the scene's origin; nil takes the middle of the file's bounds, or of its nodes.
	Origin *[2]float64
	// LevelHeight is the height of one storey in metres, for building:levels, building:min_level and roof:levels.
	LevelHeight float64
	// Levels is the storeys of a building that gives no height or levels.
	Levels int
	// LaneWidth is the width of a lane in metres, for roads whose width is not tagged.
	LaneWidth float64
	// Heightmap drapes everything over an elevation grid; nil keeps the ground flat at y = 0.
	Heightmap *Heightmap
}

// Category names, as the report and the written models use them.
const (
	CatBuilding = "building"
	CatPart     = "building:part"
	CatRoad     = "road"
	CatRailway  = "railway"
	CatWater    = "water"
	CatPark     = "park"
	CatLanduse  = "landuse"
)

// Counts are the features drawn in each category.
type Counts struct {
	Buildings     int `json:"buildings"`
	BuildingParts int `json:"buildingParts"`
	Roads         int `json:"roads"`
	Railways      int `json:"railways"`
	Water         int `json:"water"`
	Parks         int `json:"parks"`
	Landuse       int `json:"landuse"`
}

// Skip is a feature that maps to a category but was not drawn, or drawn only in part.
type Skip struct {
	Element  string `json:"element"` // way/12 or relation/5
	Category string `json:"category"`
	Reason   string `json:"reason"`
}

// RoadReport describes the road network.
type RoadReport struct {
	scenevertex.RoadNetStats
	// Bridges and Layered count drawn road ways tagged bridge or with a layer other than 0, which the network lays at ground level.
	Bridges int `json:"bridges,omitempty"`
	Layered int `json:"layered,omitempty"`
	// Merged counts junctions joined because the road between them was too short for both.
	Merged int `json:"merged,omitempty"`
}

// TerrainReport describes the ground under a heightmap.
type TerrainReport struct {
	Format string `json:"format"`
	// Placed is how the grid was placed: "geographic" by its corner, "centred" on the origin.
	Placed string `json:"placed"`
	// Reference is the elevation in metres that y = 0 stands for, the heightmap's at the origin.
	Reference float64 `json:"reference"`
	MinY      float64 `json:"minY"`
	MaxY      float64 `json:"maxY"`
	Cell      float64 `json:"cell"`
	// Outside counts terrain vertices beyond the heightmap's edge, held at its edge height.
	Outside int `json:"outside,omitempty"`
}

// Report summarizes a Build.
type Report struct {
	// Origin is the latitude and longitude at the scene's origin; OriginFrom says where it came from: "flag", "bounds" or "nodes".
	Origin     [2]float64 `json:"origin"`
	OriginFrom string     `json:"originFrom"`
	// Min and Max are the scene's x, z extent in metres, of every node of the features imported.
	Min    [2]float64     `json:"min"`
	Max    [2]float64     `json:"max"`
	Counts Counts         `json:"counts"`
	Roads  *RoadReport    `json:"roads,omitempty"`
	Ground *TerrainReport `json:"terrain,omitempty"`
	// FlatRoofs counts buildings whose roof:shape was drawn flat, by shape.
	FlatRoofs map[string]int `json:"flatRoofs,omitempty"`
	// Replaced counts building outlines left out because building:part features inside them draw the building.
	Replaced int `json:"replacedByParts,omitempty"`
	// Unmapped counts tagged ways and relations no category takes, by their first tag key in sorted order.
	Unmapped map[string]int `json:"unmapped,omitempty"`
	Skipped  []Skip         `json:"skipped"`
}

// Result is a built city.
type Result struct {
	Projection *osm.Projection
	// Models holds each category's model: buildings, roads, railways, water, landuse (parks included) and ground; a category with nothing drawn is absent.
	Models map[string]*scenemodel.Built
	Stats  map[string]Stats
	// LaneGraph is the road network's, when there are roads.
	LaneGraph *scenevertex.RoadLaneGraph
	// Rails are the railways' centre lines.
	Rails  pathexport.Set
	Report Report
}

// Model keys of Result.Models, in the order a scene lists them.
var ModelOrder = []string{"ground", "landuse", "water", "roads", "railways", "buildings"}

// builder holds a Build in progress.
type builder struct {
	d      *osm.Data
	opt    Options
	proj   *osm.Projection
	ground *ground
	rep    *Report
	layers map[string]*layer
	// roadModel is the road network, which kiln roadnet builds as a model of its own.
	roadModel *scenemodel.Built
	roadStats Stats
	// The extent of every feature's nodes.
	minX, minZ, maxX, maxZ float64
}

func (b *builder) skip(kind string, id int64, cat, reason string) {
	b.rep.Skipped = append(b.rep.Skipped, Skip{Element: fmt.Sprintf("%s/%d", kind, id), Category: cat, Reason: reason})
}

func (b *builder) layer(name string) *layer {
	l := b.layers[name]
	if l == nil {
		l = &layer{}
		b.layers[name] = l
	}
	return l
}

// xz projects a node.
func (b *builder) xz(id int64) ([2]float64, bool) {
	n := b.d.Nodes[id]
	if n == nil {
		return [2]float64{}, false
	}
	x, z := b.proj.Project(n.Lat, n.Lon)
	return [2]float64{x, z}, true
}

// maxExtent is how many metres across an area Build builds at most, far beyond any city's.
const maxExtent = 500000

// Build turns d into a city.
func Build(d *osm.Data, opt Options) (*Result, error) {
	if opt.LevelHeight == 0 {
		opt.LevelHeight = DefaultLevelHeight
	}
	if opt.Levels == 0 {
		opt.Levels = DefaultLevels
	}
	if opt.LaneWidth == 0 {
		opt.LaneWidth = DefaultLaneWidth
	}
	for _, v := range []struct {
		name string
		v    float64
	}{{"level height", opt.LevelHeight}, {"lane width", opt.LaneWidth}} {
		if math.IsNaN(v.v) || math.IsInf(v.v, 0) || v.v <= 0 {
			return nil, fmt.Errorf("osm: %s must be positive, got %v", v.name, v.v)
		}
	}
	if opt.Levels < 0 {
		return nil, fmt.Errorf("osm: levels must be positive, got %d", opt.Levels)
	}
	rep := &Report{Skipped: []Skip{}}
	var lat, lon float64
	switch {
	case opt.Origin != nil:
		lat, lon, rep.OriginFrom = opt.Origin[0], opt.Origin[1], "flag"
	case d.Bounds != nil:
		lat, lon, _ = d.Centre()
		rep.OriginFrom = "bounds"
	default:
		var ok bool
		if lat, lon, ok = d.Centre(); !ok {
			return nil, errors.New("osm: the file has no nodes")
		}
		rep.OriginFrom = "nodes"
	}
	proj, err := osm.NewProjection(lat, lon)
	if err != nil {
		return nil, err
	}
	rep.Origin = [2]float64{lat, lon}
	b := &builder{d: d, opt: opt, proj: proj, rep: rep, layers: map[string]*layer{},
		minX: math.Inf(1), minZ: math.Inf(1), maxX: math.Inf(-1), maxZ: math.Inf(-1)}

	feats := b.features()
	if len(feats) == 0 {
		return nil, errors.New("osm: no buildings, roads, railways, water, parks or land use to import")
	}
	// The ground covers every node of every feature, with a margin.
	for _, f := range feats {
		for _, line := range f.lines {
			for _, p := range line.pts {
				b.extend(p)
			}
		}
		for _, pg := range f.polys {
			for _, p := range pg.outer {
				b.extend(p)
			}
		}
	}
	if math.IsInf(b.minX, 1) {
		return nil, errors.New("osm: no feature has nodes in the file")
	}
	if w, d := b.maxX-b.minX, b.maxZ-b.minZ; !(math.Max(w, d) <= maxExtent) {
		return nil, fmt.Errorf("osm: the features cover %.0f by %.0f km, and kiln builds at most %d km a side: export a smaller area, or correct the node that lies far from the rest", w/1000, d/1000, maxExtent/1000)
	}
	rep.Min = [2]float64{round3(b.minX), round3(b.minZ)}
	rep.Max = [2]float64{round3(b.maxX), round3(b.maxZ)}
	margin := math.Max(20, 0.1*math.Max(b.maxX-b.minX, b.maxZ-b.minZ))
	if b.ground, err = newGround(b.minX-margin, b.minZ-margin, b.maxX+margin, b.maxZ+margin, opt.Heightmap, proj); err != nil {
		return nil, fmt.Errorf("osm: %w", err)
	}
	b.basins(feats)
	b.ground.mesh(b.layer("ground"))
	if hm := opt.Heightmap; hm != nil {
		tr := &TerrainReport{Format: hm.Grid.Format, Placed: "centred", Reference: round3(b.ground.ref), Cell: round3(b.ground.sx), Outside: b.ground.outside}
		if hm.Geographic {
			tr.Placed = "geographic"
		}
		tr.MinY, tr.MaxY = math.Inf(1), math.Inf(-1)
		for _, h := range b.ground.h {
			tr.MinY, tr.MaxY = math.Min(tr.MinY, h), math.Max(tr.MaxY, h)
		}
		tr.MinY, tr.MaxY = round3(tr.MinY), round3(tr.MaxY)
		rep.Ground = tr
	}

	res := &Result{Projection: proj, Models: map[string]*scenemodel.Built{}, Stats: map[string]Stats{}}
	b.buildings(feats)
	b.regions(feats)
	res.Rails = b.railways(feats)
	graph, err := b.roads(feats)
	if err != nil {
		return nil, err
	}
	res.LaneGraph = graph

	for name, l := range b.layers {
		built, st := l.built()
		if st.Nodes == 0 {
			continue
		}
		res.Models[name] = built
		res.Stats[name] = st
	}
	if b.roadModel != nil {
		res.Models["roads"] = b.roadModel
		res.Stats["roads"] = b.roadStats
	}
	if len(rep.FlatRoofs) == 0 {
		rep.FlatRoofs = nil
	}
	if len(rep.Unmapped) == 0 {
		rep.Unmapped = nil
	}
	res.Report = *rep
	return res, nil
}

func (b *builder) extend(p [2]float64) {
	b.minX, b.maxX = math.Min(b.minX, p[0]), math.Max(b.maxX, p[0])
	b.minZ, b.maxZ = math.Min(b.minZ, p[1]), math.Max(b.maxZ, p[1])
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// line is a run of a way's nodes that are all in the file, projected.
type line struct {
	ids []int64
	pts [][2]float64
}

// poly is a projected area: its outer ring anticlockwise in x, z and its holes clockwise, without the closing repeat.
type poly struct {
	outer [][2]float64
	holes [][][2]float64
}

// contains reports whether q is inside the outer ring and outside every hole.
func (p poly) contains(q [2]float64) bool {
	if !pointInRing(q, p.outer) {
		return false
	}
	for _, h := range p.holes {
		if pointInRing(q, h) {
			return false
		}
	}
	return true
}

// feature is one way or relation that maps to a category.
type feature struct {
	kind  string // "way" or "relation"
	id    int64
	cat   string
	tags  map[string]string
	lines []line // linear features
	polys []poly // areas
	// levels holds each water polygon's surface height, set by basins.
	levels []float64
}

func (f *feature) element() string { return fmt.Sprintf("%s/%d", f.kind, f.id) }

// category picks the category of an element's tags; area reports whether the element encloses an area (a closed way or a multipolygon).
func category(tags map[string]string, area bool) string {
	if v, ok := tags["building"]; ok && v != "no" && area {
		return CatBuilding
	}
	if v, ok := tags["building:part"]; ok && v != "no" && area {
		return CatPart
	}
	if area && (tags["natural"] == "water" || tags["waterway"] == "riverbank" || tags["landuse"] == "reservoir" || tags["landuse"] == "basin") {
		return CatWater
	}
	if _, ok := tags["highway"]; ok {
		return CatRoad
	}
	if _, ok := tags["railway"]; ok {
		return CatRailway
	}
	if area {
		if parkClass(tags) != "" {
			return CatPark
		}
		if landuseMaterial(tags) != nil {
			return CatLanduse
		}
	}
	return ""
}

// unmappedKey is the key a tagged element no category takes is counted under: its first in sorted order, ignoring metadata such as name and source.
func unmappedKey(tags map[string]string) string {
	keys := make([]string, 0, len(tags))
	for k := range tags {
		switch {
		case k == "type", k == "name", k == "source", k == "note", k == "fixme", strings.HasPrefix(k, "name:"), strings.HasPrefix(k, "addr:"), strings.HasPrefix(k, "source:"):
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return ""
	}
	sort.Strings(keys)
	return keys[0]
}

// features collects every way and relation that maps to a category, in file order, ways first. Ways that only draw a multipolygon's rings are left to it.
func (b *builder) features() []*feature {
	d := b.d
	// Relations first, so the ways they draw are known.
	var rels []*feature
	consumed := map[int64]string{}
	for _, r := range d.Relations {
		if !osm.IsArea(r) {
			if k := unmappedKey(r.Tags); k != "" && r.Tags["type"] != "route" {
				b.unmapped(k)
			}
			continue
		}
		tags := r.Tags
		legacy := false
		if category(tags, true) == "" {
			// An old-style multipolygon carries its tags on its outer way.
			for _, m := range r.Members {
				if w := d.Way(m.Ref); m.Type == "way" && (m.Role == "outer" || m.Role == "") && w != nil && category(w.Tags, true) != "" {
					tags, legacy = w.Tags, true
					break
				}
			}
		}
		cat := category(tags, true)
		if cat == "" || cat == CatRoad || cat == CatRailway {
			if k := unmappedKey(r.Tags); k != "" {
				b.unmapped(k)
			}
			continue
		}
		f := &feature{kind: "relation", id: r.ID, cat: cat, tags: tags}
		polys, err := d.Multipolygon(r)
		if err != nil {
			b.skip("relation", r.ID, cat, err.Error())
			continue
		}
		for _, pg := range polys {
			p, err := b.project(pg)
			if err != nil {
				b.skip("relation", r.ID, cat, err.Error())
				f = nil
				break
			}
			f.polys = append(f.polys, p)
		}
		if f == nil {
			continue
		}
		for _, m := range r.Members {
			if m.Type != "way" || (m.Role != "outer" && m.Role != "") {
				continue
			}
			if w := d.Way(m.Ref); w != nil && (legacy || category(w.Tags, true) == cat || category(w.Tags, true) == "") {
				consumed[m.Ref] = cat
			}
		}
		rels = append(rels, f)
	}
	var feats []*feature
	for _, w := range d.Ways {
		if len(w.Tags) == 0 || consumed[w.ID] != "" {
			continue
		}
		area := w.Closed() && w.Tags["area"] != "no"
		cat := category(w.Tags, area)
		if c := category(w.Tags, true); cat == "" && c != "" {
			b.skip("way", w.ID, c, "way is not closed, so it encloses no area")
			continue
		}
		if cat == "" {
			if k := unmappedKey(w.Tags); k != "" {
				b.unmapped(k)
			}
			continue
		}
		f := &feature{kind: "way", id: w.ID, cat: cat, tags: w.Tags}
		if cat == CatRoad || cat == CatRailway {
			f.lines = b.lines(w)
			if len(f.lines) == 0 {
				b.skip("way", w.ID, cat, "none of its nodes are in the file")
				continue
			}
			if len(f.lines) > 1 || len(f.lines[0].ids) < len(w.Nodes) {
				b.skip("way", w.ID, cat, "some of its nodes are not in the file; drawn in pieces")
			}
		} else {
			p, err := b.project(osm.Polygon{Outer: w.Nodes})
			if err != nil {
				b.skip("way", w.ID, cat, err.Error())
				continue
			}
			f.polys = []poly{p}
		}
		feats = append(feats, f)
	}
	return append(feats, rels...)
}

func (b *builder) unmapped(k string) {
	if b.rep.Unmapped == nil {
		b.rep.Unmapped = map[string]int{}
	}
	b.rep.Unmapped[k]++
}

// lines splits a way at nodes missing from the file into runs of at least two nodes.
func (b *builder) lines(w *osm.Way) []line {
	var out []line
	var cur line
	flush := func() {
		if len(cur.ids) >= 2 {
			out = append(out, cur)
		}
		cur = line{}
	}
	for _, id := range w.Nodes {
		p, ok := b.xz(id)
		if !ok {
			flush()
			continue
		}
		if n := len(cur.ids); n > 0 && cur.ids[n-1] == id {
			continue
		}
		cur.ids = append(cur.ids, id)
		cur.pts = append(cur.pts, p)
	}
	flush()
	return out
}

// minArea is the smallest footprint drawn, in square metres.
const minArea = 1.0

// project turns a polygon of node IDs into a cleaned, oriented polygon in metres.
func (b *builder) project(pg osm.Polygon) (poly, error) {
	ring := func(ids []int64, outer bool) ([][2]float64, error) {
		var pts [][2]float64
		for _, id := range ids {
			p, ok := b.xz(id)
			if !ok {
				return nil, fmt.Errorf("node %d is not in the file", id)
			}
			// Drop the closing repeat and points within a centimetre of the last.
			if n := len(pts); n > 0 && math.Hypot(p[0]-pts[n-1][0], p[1]-pts[n-1][1]) < 0.01 {
				continue
			}
			pts = append(pts, p)
		}
		for len(pts) > 1 && math.Hypot(pts[0][0]-pts[len(pts)-1][0], pts[0][1]-pts[len(pts)-1][1]) < 0.01 {
			pts = pts[:len(pts)-1]
		}
		if len(pts) < 3 {
			return nil, errors.New("ring has fewer than three distinct points")
		}
		a := signedArea(pts)
		if math.Abs(a) < minArea {
			return nil, fmt.Errorf("ring encloses %.2g m², under %g", math.Abs(a), minArea)
		}
		if (a > 0) != outer {
			slices.Reverse(pts)
		}
		return pts, nil
	}
	if len(pg.Outer) < 4 || pg.Outer[0] != pg.Outer[len(pg.Outer)-1] {
		return poly{}, errors.New("way is not closed")
	}
	out, err := ring(pg.Outer, true)
	if err != nil {
		return poly{}, err
	}
	p := poly{outer: out}
	for _, h := range pg.Inners {
		hp, err := ring(h, false)
		if err != nil {
			return poly{}, fmt.Errorf("inner %w", err)
		}
		p.holes = append(p.holes, hp)
	}
	return p, nil
}

// signedArea is the shoelace area of an open ring in x, z, positive when it runs anticlockwise in those axes.
func signedArea(pts [][2]float64) float64 {
	a := 0.0
	for i := range pts {
		j := (i + 1) % len(pts)
		a += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return a / 2
}

func pointInRing(p [2]float64, ring [][2]float64) bool {
	in := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, c := ring[i], ring[j]
		if (a[1] > p[1]) != (c[1] > p[1]) && p[0] < (c[0]-a[0])*(p[1]-a[1])/(c[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}
