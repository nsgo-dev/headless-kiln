package osmcity

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/osm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// roadClass is how a highway value is built: lanes per direction and lane width when the way tags neither lanes nor width.
type roadClass struct {
	lanes int
	// width overrides lanes x 2 x the lane width, for classes narrower than two full lanes.
	width float64
}

// roadClasses are the highway values a vehicle drives on, which form the network; footways, paths, cycleways and steps are left out.
var roadClasses = map[string]roadClass{
	"motorway": {lanes: 2}, "trunk": {lanes: 2}, "primary": {lanes: 2},
	"secondary": {lanes: 1}, "tertiary": {lanes: 1}, "unclassified": {lanes: 1}, "residential": {lanes: 1}, "road": {lanes: 1}, "busway": {lanes: 1},
	"motorway_link": {lanes: 1}, "trunk_link": {lanes: 1}, "primary_link": {lanes: 1}, "secondary_link": {lanes: 1}, "tertiary_link": {lanes: 1},
	"living_street": {lanes: 1, width: 5}, "service": {lanes: 1, width: 4.5}, "pedestrian": {lanes: 1, width: 6}, "track": {lanes: 1, width: 3},
}

// maxLanes is the most lanes per direction kiln roadnet builds.
const maxLanes = 8

// roadEdge is one stretch of road between two network nodes.
type roadEdge struct {
	from, to int64
	via      []int64 // OSM nodes between them
	way      int64
	lanes    int
	width    float64
	alive    bool
}

// roadSpan is a drawn road way's run of nodes with its cross-section.
type roadSpan struct {
	way   int64
	ids   []int64
	lanes int
	width float64
}

// roads builds every drivable road into one kiln roadnet network: OSM nodes shared by two or more roads become junctions, the nodes between them the roads' control points. A stretch too short for the junctions at its ends joins them into one, and a road the network cannot fit, such as one meeting another at too sharp an angle, is skipped with kiln roadnet's reason.
func (b *builder) roads(feats []*feature) (*scenevertex.RoadLaneGraph, error) {
	var spans []roadSpan
	for _, f := range feats {
		if f.cat != CatRoad {
			continue
		}
		hw := f.tags["highway"]
		class, ok := roadClasses[hw]
		switch {
		case !ok:
			b.skip(f.kind, f.id, f.cat, fmt.Sprintf("highway=%s is not a road vehicles drive on", hw))
			continue
		case f.tags["area"] == "yes":
			b.skip(f.kind, f.id, f.cat, "a highway area, such as a square, is not a road")
			continue
		case osm.Yes(f.tags["tunnel"]):
			b.skip(f.kind, f.id, f.cat, "tunnels run underground and are not drawn")
			continue
		}
		lanes, width := b.crossSection(f.tags, class)
		for _, ln := range f.lines {
			spans = append(spans, roadSpan{way: f.id, ids: ln.ids, lanes: lanes, width: width})
		}
		b.rep.Counts.Roads++
		if b.rep.Roads == nil {
			b.rep.Roads = &RoadReport{}
		}
		if osm.Yes(f.tags["bridge"]) {
			b.rep.Roads.Bridges++
		}
		if v := strings.TrimSpace(f.tags["layer"]); v != "" && v != "0" {
			b.rep.Roads.Layered++
		}
	}
	if len(spans) == 0 {
		return nil, nil
	}
	pos := map[int64][2]float64{}
	for _, s := range spans {
		for _, id := range s.ids {
			pos[id], _ = b.xz(id)
		}
	}
	edges := splitSpans(spans)
	edges = mergeBends(edges)

	terrain := &sceneclothedit1.Scene{}
	if !b.ground.flat {
		gl := &layer{}
		b.ground.mesh(gl)
		terrain.Built, _ = gl.built()
	}
	lift := liftRoad
	for attempt := 0; ; attempt++ {
		spec := roadSpec(edges, pos)
		if len(spec.Edges) == 0 {
			return nil, nil
		}
		opts := scenevertex.RoadNetOptions{Name: "roads", Spec: spec, LaneWidth: b.opt.LaneWidth, Lift: &lift}
		if terrain.Built != nil {
			opts.Terrain = terrain
		}
		res, err := scenevertex.BuildRoadNet(opts)
		if err == nil {
			built := res.Scene.Built
			b.roadModel = built
			for _, d := range built.Drawables {
				for i := range d.Parts {
					p := &d.Parts[i]
					// The road ribbon's vertex colours are a cross-section mask (centre, edge, curb), not a tint; exported as COLOR_0 they would multiply the asphalt to red and green.
					p.VertexColors, p.Mesh.LinearColors = nil, nil
					b.roadStats.Vertices += len(p.Mesh.Positions)
					b.roadStats.Triangles += len(p.Mesh.Indices) / 3
				}
				b.roadStats.Nodes++
			}
			b.rep.Roads.RoadNetStats = res.Stats
			graph := res.LaneGraph
			return &graph, nil
		}
		if attempt > len(edges) || !b.repair(&edges, pos, err) {
			return nil, fmt.Errorf("osm: roads: %w", err)
		}
	}
}

// crossSection reads lanes and width: lanes counts both directions, so a two-way road of 4 lanes has 2 each way, and a width tag is the carriageway's.
func (b *builder) crossSection(tags map[string]string, c roadClass) (int, float64) {
	lanes := c.lanes
	if n, ok := osm.ParseCount(tags["lanes"]); ok && n > 0 {
		lanes = max(1, (n+1)/2)
	}
	lanes = min(lanes, maxLanes)
	width := c.width
	if v, ok := osm.ParseLength(tags["width"]); ok && v >= 2 {
		width = v
	} else if n, ok := osm.ParseCount(tags["lanes"]); ok && n > 0 && osm.Yes(tags["oneway"]) {
		// A one-way road's lanes all run one way, so they span the carriageway on their own.
		width = float64(n) * b.opt.LaneWidth
	}
	return lanes, width
}

// splitSpans cuts the spans at every node two or more roads share, and at their ends, into edges; a stretch that would start and end at one node is cut again at its middle.
func splitSpans(spans []roadSpan) []*roadEdge {
	uses := map[int64]int{}
	for _, s := range spans {
		for i, id := range s.ids {
			uses[id]++
			if i == 0 || i == len(s.ids)-1 {
				uses[id]++
			}
		}
	}
	var edges []*roadEdge
	add := func(s roadSpan, run []int64) {
		if len(run) < 2 {
			return
		}
		e := &roadEdge{from: run[0], to: run[len(run)-1], via: slices.Clone(run[1 : len(run)-1]), way: s.way, lanes: s.lanes, width: s.width, alive: true}
		if e.from == e.to {
			if len(e.via) == 0 {
				return
			}
			k := len(run) / 2
			edges = append(edges,
				&roadEdge{from: run[0], to: run[k], via: slices.Clone(run[1:k]), way: s.way, lanes: s.lanes, width: s.width, alive: true},
				&roadEdge{from: run[k], to: run[len(run)-1], via: slices.Clone(run[k+1 : len(run)-1]), way: s.way, lanes: s.lanes, width: s.width, alive: true})
			return
		}
		edges = append(edges, e)
	}
	for _, s := range spans {
		start := 0
		for i := 1; i < len(s.ids); i++ {
			if uses[s.ids[i]] >= 2 {
				add(s, s.ids[start:i+1])
				start = i
			}
		}
	}
	return edges
}

// mergeBends joins two edges that meet at a node no other edge touches, when they have the same cross-section, so where one way continues another the network draws one road instead of a bend junction.
func mergeBends(edges []*roadEdge) []*roadEdge {
	for changed := true; changed; {
		changed = false
		at := map[int64][]*roadEdge{}
		var order []int64
		for _, e := range edges {
			for _, n := range []int64{e.from, e.to} {
				if at[n] == nil {
					order = append(order, n)
				}
				at[n] = append(at[n], e)
			}
		}
		for _, n := range order {
			es := at[n]
			if len(es) != 2 || es[0] == es[1] {
				continue
			}
			a, c := es[0], es[1]
			if a.lanes != c.lanes || a.width != c.width {
				continue
			}
			// Orient a to end at n and c to start there.
			if a.from == n {
				a.reverse()
			}
			if c.to == n {
				c.reverse()
			}
			if a.from == c.to {
				continue // joining would close a loop
			}
			a.via = append(append(a.via, n), c.via...)
			a.to = c.to
			edges = slices.DeleteFunc(edges, func(e *roadEdge) bool { return e == c })
			changed = true
			break
		}
	}
	return edges
}

func (e *roadEdge) reverse() {
	e.from, e.to = e.to, e.from
	slices.Reverse(e.via)
}

func nodeID(n int64) string { return "n" + strconv.FormatInt(n, 10) }

// roadSpec turns the live edges into a network file, naming edges after their way (w12, then w12.2 ...).
func roadSpec(edges []*roadEdge, pos map[int64][2]float64) *scenevertex.RoadNetSpec {
	spec := &scenevertex.RoadNetSpec{}
	seen := map[int64]bool{}
	ids := map[int64]int{}
	addNode := func(n int64) {
		if !seen[n] {
			seen[n] = true
			p := pos[n]
			spec.Nodes = append(spec.Nodes, scenevertex.RoadNetNode{ID: nodeID(n), Pos: []float64{round3(p[0]), round3(p[1])}})
		}
	}
	for _, e := range edges {
		if !e.alive {
			continue
		}
		addNode(e.from)
		addNode(e.to)
		ids[e.way]++
		id := "w" + strconv.FormatInt(e.way, 10)
		if k := ids[e.way]; k > 1 {
			id += "." + strconv.Itoa(k)
		}
		re := scenevertex.RoadNetEdge{ID: id, From: nodeID(e.from), To: nodeID(e.to), Lanes: e.lanes, Width: e.width}
		for _, v := range e.via {
			p := pos[v]
			re.Points = append(re.Points, []float64{round3(p[0]), round3(p[1])})
		}
		spec.Edges = append(spec.Edges, re)
	}
	return spec
}

var (
	reShortEdge = regexp.MustCompile(`edge "([^"]+)" is [0-9.]+ m long, too short`)
	reTwoEdges  = regexp.MustCompile(`edges "([^"]+)" and "([^"]+)"`)
	reEdge      = regexp.MustCompile(`edge "([^"]+)"`)
)

// repair changes the network so kiln roadnet's error does not recur: it merges the junctions at the ends of an edge too short for them, and otherwise drops the edge the error names (the second of two), recording why. It reports false when the error names no edge.
func (b *builder) repair(list *[]*roadEdge, pos map[int64][2]float64, err error) bool {
	edges := *list
	byID := map[string]*roadEdge{}
	ids := map[int64]int{}
	for _, e := range edges {
		if !e.alive {
			continue
		}
		ids[e.way]++
		id := "w" + strconv.FormatInt(e.way, 10)
		if k := ids[e.way]; k > 1 {
			id += "." + strconv.Itoa(k)
		}
		byID[id] = e
	}
	msg := err.Error()
	if m := reShortEdge.FindStringSubmatch(msg); m != nil && byID[m[1]] != nil {
		e := byID[m[1]]
		e.alive = false
		keep, gone := e.from, e.to
		a, c := pos[keep], pos[gone]
		pos[keep] = [2]float64{(a[0] + c[0]) / 2, (a[1] + c[1]) / 2}
		for _, o := range edges {
			if !o.alive {
				continue
			}
			if o.from == gone {
				o.from = keep
			}
			if o.to == gone {
				o.to = keep
			}
			if o.from == o.to {
				if len(o.via) == 0 {
					o.alive = false
					continue
				}
				// A stretch that now leaves and returns to the merged node keeps its middle as a node of its own.
				k := len(o.via) / 2
				mid := o.via[k]
				tail := &roadEdge{from: mid, to: o.to, via: slices.Clone(o.via[k+1:]), way: o.way, lanes: o.lanes, width: o.width, alive: true}
				o.to, o.via = mid, o.via[:k]
				*list = append(*list, tail)
			}
		}
		b.rep.Roads.Merged++
		return true
	}
	var e *roadEdge
	if m := reTwoEdges.FindStringSubmatch(msg); m != nil {
		e = byID[m[2]]
	} else if m := reEdge.FindStringSubmatch(msg); m != nil {
		e = byID[m[1]]
	}
	if e == nil {
		return false
	}
	e.alive = false
	b.skip("way", e.way, CatRoad, "part not drawn: "+strings.TrimPrefix(msg, "roadnet: "))
	return true
}
