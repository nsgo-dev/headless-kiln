package scenevertex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"go.yaml.in/yaml/v3"
)

// Road network defaults.
const (
	DefaultRoadNetLanes        = 1
	DefaultRoadNetLaneWidth    = 3.5
	DefaultRoadNetFilletRadius = 4.0
	DefaultRoadNetSnap         = 1.0
	DefaultRoadNetIslandColor  = "#4f7a3a"
	DefaultRoadNetMarkingColor = "#e8e6dc"

	roadNetMaxLanes = 8
)

// RoadNetMaskAttribute is the custom vertex attribute (glTF `_ROAD_MASK`, four floats) on a network's road surfaces holding the cross-section mask a game's road shader reads: R runs from 1 at the centre to 0 at the edge, G marks the curb and shoulder, A fades the outer edge.
const RoadNetMaskAttribute = "_ROAD_MASK"

// Road network junction types a node can ask for.
const (
	RoadNetJunctionAuto       = "auto"
	RoadNetJunctionRoundabout = "roundabout"
)

// RoadNetSpec is a road network: nodes at positions joined by edges, each edge a two-way road swept along a spline from its From node through its Points to its To node.
type RoadNetSpec struct {
	Defaults RoadNetDefaults `yaml:"defaults" json:"defaults"`
	Nodes    []RoadNetNode   `yaml:"nodes" json:"nodes"`
	Edges    []RoadNetEdge   `yaml:"edges" json:"edges"`
}

// RoadNetDefaults are the network-wide settings nodes and edges fall back on; a zero or absent value keeps kiln's default.
type RoadNetDefaults struct {
	Lanes        int     `yaml:"lanes" json:"lanes"`               // lanes per direction
	LaneWidth    float64 `yaml:"laneWidth" json:"laneWidth"`       // metres
	FilletRadius float64 `yaml:"filletRadius" json:"filletRadius"` // curb return radius in metres
	Crosswalks   *bool   `yaml:"crosswalks" json:"crosswalks"`
	StopLines    *bool   `yaml:"stopLines" json:"stopLines"`
	UTurns       *bool   `yaml:"uTurns" json:"uTurns"`
}

// RoadNetNode is a network node: a junction where three or more edges meet, a bend where two do, or a dead end.
type RoadNetNode struct {
	ID           string    `yaml:"id" json:"id"`
	Pos          []float64 `yaml:"pos" json:"pos"`                   // [x, z] or [x, y, z]
	Junction     string    `yaml:"junction" json:"junction"`         // auto (default) or roundabout
	Radius       float64   `yaml:"radius" json:"radius"`             // roundabout: outer radius of the ring carriageway
	Island       float64   `yaml:"island" json:"island"`             // roundabout: central island radius
	FilletRadius float64   `yaml:"filletRadius" json:"filletRadius"` // curb return radius at this node
	UTurns       *bool     `yaml:"uTurns" json:"uTurns"`
}

// RoadNetEdge is a two-way road between two nodes.
type RoadNetEdge struct {
	ID     string      `yaml:"id" json:"id"`
	From   string      `yaml:"from" json:"from"`
	To     string      `yaml:"to" json:"to"`
	Points [][]float64 `yaml:"points" json:"points"` // control points between From and To, [x, z] or [x, y, z]
	Lanes  int         `yaml:"lanes" json:"lanes"`   // lanes per direction
	Width  float64     `yaml:"width" json:"width"`   // carriageway width; default lanes x 2 x laneWidth
}

// ParseRoadNet strictly decodes a road network file, JSON when isJSON and YAML otherwise, and checks its references.
func ParseRoadNet(data []byte, isJSON bool) (*RoadNetSpec, error) {
	var spec RoadNetSpec
	if isJSON {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&spec); err != nil {
			return nil, fmt.Errorf("roadnet: parse: %w", err)
		}
	} else {
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&spec); err != nil {
			return nil, fmt.Errorf("roadnet: parse: %w", err)
		}
	}
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	return &spec, nil
}

func roadNetPoint(v []float64) ([3]float64, error) {
	for _, c := range v {
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return [3]float64{}, errors.New("non-finite coordinate")
		}
	}
	switch len(v) {
	case 2:
		return [3]float64{v[0], 0, v[1]}, nil
	case 3:
		return [3]float64{v[0], v[1], v[2]}, nil
	}
	return [3]float64{}, fmt.Errorf("want [x, z] or [x, y, z], got %d numbers", len(v))
}

func (s *RoadNetSpec) Validate() error {
	d := s.Defaults
	if d.Lanes < 0 || d.Lanes > roadNetMaxLanes {
		return fmt.Errorf("roadnet: defaults.lanes must be in [1, %d], got %d", roadNetMaxLanes, d.Lanes)
	}
	if math.IsNaN(d.LaneWidth) || math.IsInf(d.LaneWidth, 0) || d.LaneWidth < 0 {
		return fmt.Errorf("roadnet: defaults.laneWidth must be positive, got %v", d.LaneWidth)
	}
	if math.IsNaN(d.FilletRadius) || math.IsInf(d.FilletRadius, 0) || d.FilletRadius < 0 {
		return fmt.Errorf("roadnet: defaults.filletRadius must be positive, got %v", d.FilletRadius)
	}
	if len(s.Nodes) == 0 || len(s.Edges) == 0 {
		return errors.New("roadnet: a network needs nodes and edges")
	}
	nodes := map[string]bool{}
	for i, n := range s.Nodes {
		if n.ID == "" {
			return fmt.Errorf("roadnet: nodes[%d] needs an id", i)
		}
		if nodes[n.ID] {
			return fmt.Errorf("roadnet: node id %q is used twice", n.ID)
		}
		nodes[n.ID] = true
		if _, err := roadNetPoint(n.Pos); err != nil {
			return fmt.Errorf("roadnet: node %q pos: %w", n.ID, err)
		}
		switch n.Junction {
		case "", RoadNetJunctionAuto, RoadNetJunctionRoundabout:
		default:
			return fmt.Errorf("roadnet: node %q: junction must be auto or roundabout, got %q", n.ID, n.Junction)
		}
		for _, v := range []struct {
			name string
			v    float64
		}{{"radius", n.Radius}, {"island", n.Island}, {"filletRadius", n.FilletRadius}} {
			if math.IsNaN(v.v) || math.IsInf(v.v, 0) || v.v < 0 {
				return fmt.Errorf("roadnet: node %q: %s must be positive, got %v", n.ID, v.name, v.v)
			}
		}
		if (n.Radius > 0 || n.Island > 0) && n.Junction != RoadNetJunctionRoundabout {
			return fmt.Errorf("roadnet: node %q: radius and island are for junction: roundabout", n.ID)
		}
	}
	edges := map[string]bool{}
	for i := range s.Edges {
		e := &s.Edges[i]
		if e.ID == "" {
			e.ID = fmt.Sprintf("e%d", i+1)
		}
		if edges[e.ID] {
			return fmt.Errorf("roadnet: edge id %q is used twice", e.ID)
		}
		edges[e.ID] = true
		if !nodes[e.From] || !nodes[e.To] {
			return fmt.Errorf("roadnet: edge %q: from %q and to %q must be node ids", e.ID, e.From, e.To)
		}
		if e.From == e.To {
			return fmt.Errorf("roadnet: edge %q starts and ends at node %q; split a loop with a node", e.ID, e.From)
		}
		for k, p := range e.Points {
			if _, err := roadNetPoint(p); err != nil {
				return fmt.Errorf("roadnet: edge %q points[%d]: %w", e.ID, k, err)
			}
		}
		if e.Lanes < 0 || e.Lanes > roadNetMaxLanes {
			return fmt.Errorf("roadnet: edge %q: lanes must be in [1, %d], got %d", e.ID, roadNetMaxLanes, e.Lanes)
		}
		if math.IsNaN(e.Width) || math.IsInf(e.Width, 0) || e.Width < 0 {
			return fmt.Errorf("roadnet: edge %q: width must be positive, got %v", e.ID, e.Width)
		}
	}
	return nil
}

// roadNetEvent is a point where a spline meets a node: one of its ends, a crossing with another spline, or another spline's end landing on it.
type roadNetEvent struct {
	spline   int
	s        float64
	pos      [3]float64
	interior bool
}

// RoadNetFromSplines builds a network from open splines given as kiln road -points control points: ends closer than snap become one node, a spline end within snap of another spline splits that spline there (a T), and two splines that cross split each other at the crossing (an X). A spline that returns to a node it already left is an error.
func RoadNetFromSplines(splines [][][3]float64, snap float64) (*RoadNetSpec, error) {
	if len(splines) == 0 {
		return nil, errors.New("roadnet: no splines")
	}
	if !sceneterraingen.IsFinitePositive(snap) {
		return nil, fmt.Errorf("roadnet: snap must be positive, got %v", snap)
	}
	dense := make([][][3]float64, len(splines))
	cum := make([][]float64, len(splines))
	for i, pts := range splines {
		if len(pts) < 2 {
			return nil, fmt.Errorf("roadnet: spline %d needs at least 2 points, got %d", i+1, len(pts))
		}
		dense[i] = scenewaterbody.DenseRoadSpline(pts, false)
		c := make([]float64, len(dense[i]))
		for k := 1; k < len(c); k++ {
			c[k] = c[k-1] + scenecore1.CVecDist(dense[i][k], dense[i][k-1])
		}
		if c[len(c)-1] <= 2*snap {
			return nil, fmt.Errorf("roadnet: spline %d is shorter than twice the snap distance", i+1)
		}
		cum[i] = c
	}

	var events []roadNetEvent
	for i := range splines {
		last := len(dense[i]) - 1
		events = append(events,
			roadNetEvent{spline: i, s: 0, pos: dense[i][0]},
			roadNetEvent{spline: i, s: cum[i][last], pos: dense[i][last]})
	}
	// Crossings between two splines.
	for i := range splines {
		for j := i + 1; j < len(splines); j++ {
			a, b := dense[i], dense[j]
			for ka := range len(a) - 1 {
				for kb := range len(b) - 1 {
					ta, tb, ok := roadNetSegHit(a[ka], a[ka+1], b[kb], b[kb+1])
					if !ok {
						continue
					}
					pa := scenecore1.CVecLerp(a[ka], a[ka+1], ta)
					pb := scenecore1.CVecLerp(b[kb], b[kb+1], tb)
					pos := scenecore1.CVecLerp(pa, pb, 0.5)
					events = append(events,
						roadNetEvent{spline: i, s: cum[i][ka] + ta*(cum[i][ka+1]-cum[i][ka]), pos: pos, interior: true},
						roadNetEvent{spline: j, s: cum[j][kb] + tb*(cum[j][kb+1]-cum[j][kb]), pos: pos, interior: true})
				}
			}
		}
	}
	// Spline ends landing on another spline.
	for i := range splines {
		for _, end := range [2][3]float64{dense[i][0], dense[i][len(dense[i])-1]} {
			for j := range splines {
				if j == i {
					continue
				}
				best, bestS := math.Inf(1), 0.0
				var bestP [3]float64
				for k := range len(dense[j]) - 1 {
					t, p, d := roadNetClosestXZ(end, dense[j][k], dense[j][k+1])
					if d < best {
						best, bestS, bestP = d, cum[j][k]+t*(cum[j][k+1]-cum[j][k]), p
					}
				}
				if best < snap {
					events = append(events, roadNetEvent{spline: j, s: bestS, pos: bestP, interior: true})
				}
			}
		}
	}

	// Cluster events closer than snap into nodes.
	parent := make([]int, len(events))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := range events {
		for j := i + 1; j < len(events); j++ {
			if math.Hypot(events[i].pos[0]-events[j].pos[0], events[i].pos[2]-events[j].pos[2]) < snap {
				if ri, rj := find(i), find(j); ri != rj {
					parent[max(ri, rj)] = min(ri, rj)
				}
			}
		}
	}
	type cluster struct {
		members []int
		spline  int
		s       float64
	}
	byRoot := map[int]*cluster{}
	var roots []int
	for i := range events {
		r := find(i)
		c, ok := byRoot[r]
		if !ok {
			c = &cluster{spline: events[i].spline, s: events[i].s}
			byRoot[r] = c
			roots = append(roots, r)
		}
		c.members = append(c.members, i)
		if ev := events[i]; ev.spline < c.spline || (ev.spline == c.spline && ev.s < c.s) {
			c.spline, c.s = ev.spline, ev.s
		}
	}
	slices.SortFunc(roots, func(a, b int) int {
		ca, cb := byRoot[a], byRoot[b]
		if ca.spline != cb.spline {
			return ca.spline - cb.spline
		}
		if ca.s != cb.s {
			if ca.s < cb.s {
				return -1
			}
			return 1
		}
		return a - b
	})
	spec := &RoadNetSpec{}
	nodeOf := make([]int, len(events))
	nodePos := make([][3]float64, len(roots))
	for ni, r := range roots {
		c := byRoot[r]
		var sum, sumAll [3]float64
		nInt := 0
		for _, m := range c.members {
			nodeOf[m] = ni
			p := events[m].pos
			sumAll = [3]float64{sumAll[0] + p[0], sumAll[1] + p[1], sumAll[2] + p[2]}
			if events[m].interior {
				sum = [3]float64{sum[0] + p[0], sum[1] + p[1], sum[2] + p[2]}
				nInt++
			}
		}
		n := float64(len(c.members))
		pos := [3]float64{sumAll[0] / n, sumAll[1] / n, sumAll[2] / n}
		if nInt > 0 {
			pos[0], pos[2] = sum[0]/float64(nInt), sum[2]/float64(nInt)
		}
		nodePos[ni] = pos
		spec.Nodes = append(spec.Nodes, RoadNetNode{ID: fmt.Sprintf("n%d", ni+1), Pos: []float64{scenescatter.Round6(pos[0]), scenescatter.Round6(pos[1]), scenescatter.Round6(pos[2])}})
	}

	for i := range splines {
		var evs []int
		for k, ev := range events {
			if ev.spline == i {
				evs = append(evs, k)
			}
		}
		slices.SortStableFunc(evs, func(a, b int) int {
			switch {
			case events[a].s < events[b].s:
				return -1
			case events[a].s > events[b].s:
				return 1
			}
			return 0
		})
		// Collapse consecutive events at one node.
		var stops []int
		for _, k := range evs {
			if len(stops) > 0 && nodeOf[stops[len(stops)-1]] == nodeOf[k] {
				if events[k].s-events[stops[len(stops)-1]].s > 4*snap {
					return nil, fmt.Errorf("roadnet: spline %d returns to node n%d; split the loop with a third spline end", i+1, nodeOf[k]+1)
				}
				continue
			}
			stops = append(stops, k)
		}
		ctrlS := make([]float64, len(splines[i]))
		for k := range ctrlS {
			ctrlS[k] = cum[i][k*scenewaterbody.RoadDensePerSpan]
		}
		for k := range len(stops) - 1 {
			a, b := events[stops[k]], events[stops[k+1]]
			na, nb := nodeOf[stops[k]], nodeOf[stops[k+1]]
			id := fmt.Sprintf("s%d", i+1)
			if len(stops) > 2 {
				id = fmt.Sprintf("s%d.%d", i+1, k+1)
			}
			e := RoadNetEdge{ID: id, From: spec.Nodes[na].ID, To: spec.Nodes[nb].ID}
			for c, cs := range ctrlS {
				if cs > a.s+snap && cs < b.s-snap {
					p := splines[i][c]
					e.Points = append(e.Points, []float64{p[0], p[1], p[2]})
				}
			}
			spec.Edges = append(spec.Edges, e)
		}
	}
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	return spec, nil
}

// roadNetSegHit intersects segments a0-a1 and b0-b1 in XZ, returning their parameters.
func roadNetSegHit(a0, a1, b0, b1 [3]float64) (float64, float64, bool) {
	dax, daz := a1[0]-a0[0], a1[2]-a0[2]
	dbx, dbz := b1[0]-b0[0], b1[2]-b0[2]
	den := dax*dbz - daz*dbx
	if math.Abs(den) < 1e-12 {
		return 0, 0, false
	}
	ox, oz := b0[0]-a0[0], b0[2]-a0[2]
	ta := (ox*dbz - oz*dbx) / den
	tb := (ox*daz - oz*dax) / den
	if ta < 0 || ta > 1 || tb < 0 || tb > 1 {
		return 0, 0, false
	}
	return ta, tb, true
}

// roadNetClosestXZ returns the parameter, point and XZ distance of the point of segment a-b closest to p.
func roadNetClosestXZ(p, a, b [3]float64) (float64, [3]float64, float64) {
	dx, dz := b[0]-a[0], b[2]-a[2]
	l2 := dx*dx + dz*dz
	t := 0.0
	if l2 > 1e-18 {
		t = scenesculpt.ClampF64(((p[0]-a[0])*dx+(p[2]-a[2])*dz)/l2, 0, 1)
	}
	q := scenecore1.CVecLerp(a, b, t)
	return t, q, math.Hypot(p[0]-q[0], p[2]-q[2])
}
