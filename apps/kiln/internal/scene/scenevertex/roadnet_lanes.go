package scenevertex

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
)

// RoadLaneGraph is the lane graph of a road network for traffic and AI: every lane's centre polyline in its driving direction, and every connection through a junction from a lane arriving at it to a lane leaving it. Traffic keeps to the right.
type RoadLaneGraph struct {
	Version     int                  `json:"version"`
	DriveSide   string               `json:"driveSide"`
	Nodes       []RoadLaneNode       `json:"nodes"`
	Lanes       []RoadLane           `json:"lanes"`
	Connections []RoadLaneConnection `json:"connections"`
}

// RoadLaneNode is a network node: its kind (end, bend, t, y, x, multi or roundabout) and its arms' edges, clockwise seen from above.
type RoadLaneNode struct {
	ID       string     `json:"id"`
	Kind     string     `json:"kind"`
	Position [3]float64 `json:"position"`
	Arms     []string   `json:"arms"`
	UTurns   bool       `json:"uTurns"`
}

// RoadLane is one lane of an edge between its junctions' mouths; forward lanes run from the edge's From node to its To node. Index 0 is the lane beside the centre line.
type RoadLane struct {
	ID        string             `json:"id"`
	Edge      string             `json:"edge"`
	Direction string             `json:"direction"`
	Index     int                `json:"index"`
	From      string             `json:"from"`
	To        string             `json:"to"`
	Width     float64            `json:"width"`
	Length    float64            `json:"length"`
	Waypoints []RoadLaneWaypoint `json:"waypoints"`
}

// RoadLaneWaypoint is a point of a lane or connection centre line, s metres along it, with its horizontal heading.
type RoadLaneWaypoint struct {
	Index    int        `json:"index"`
	S        float64    `json:"s"`
	Position [3]float64 `json:"position"`
	Tangent  [3]float64 `json:"tangent"`
}

// RoadLaneConnection is a path through a junction from lane From to lane To, with its turn: left, straight, right or u.
type RoadLaneConnection struct {
	Index     int                `json:"index"`
	Node      string             `json:"node"`
	From      string             `json:"from"`
	To        string             `json:"to"`
	Turn      string             `json:"turn"`
	Length    float64            `json:"length"`
	Waypoints []RoadLaneWaypoint `json:"waypoints"`
}

// rnLane is a lane while the graph is built: its points in driving direction.
type rnLane struct {
	id    string
	edge  *rnEdge
	index int
	pts   [][3]float64
}

func (l *rnLane) heading(end int) [2]float64 {
	a, b := l.pts[0], l.pts[1]
	if end == 1 {
		a, b = l.pts[len(l.pts)-2], l.pts[len(l.pts)-1]
	}
	d := [2]float64{b[0] - a[0], b[2] - a[2]}
	if n := math.Hypot(d[0], d[1]); n > 1e-12 {
		d = [2]float64{d[0] / n, d[1] / n}
	}
	return d
}

// rnDriverRight is the driver's right of heading d, seen from above with Y up.
func rnDriverRight(d [2]float64) [2]float64 { return [2]float64{-d[1], d[0]} }

func roadLaneWaypoints(pts [][3]float64) ([]RoadLaneWaypoint, float64) {
	out := make([]RoadLaneWaypoint, len(pts))
	s := 0.0
	for i, p := range pts {
		if i > 0 {
			s += scenecore1.CVecDist(p, pts[i-1])
		}
		var t [2]float64
		switch {
		case len(pts) < 2:
		case i == 0:
			t = [2]float64{pts[1][0] - p[0], pts[1][2] - p[2]}
		case i == len(pts)-1:
			t = [2]float64{p[0] - pts[i-1][0], p[2] - pts[i-1][2]}
		default:
			t = [2]float64{pts[i+1][0] - pts[i-1][0], pts[i+1][2] - pts[i-1][2]}
		}
		if n := math.Hypot(t[0], t[1]); n > 1e-12 {
			t = [2]float64{t[0] / n, t[1] / n}
		}
		out[i] = RoadLaneWaypoint{
			Index:    i,
			S:        scenescatter.Round6(s),
			Position: [3]float64{scenescatter.Round6(p[0]), scenescatter.Round6(p[1]), scenescatter.Round6(p[2])},
			Tangent:  [3]float64{scenescatter.Round6(t[0]), 0, scenescatter.Round6(t[1])},
		}
	}
	return out, scenescatter.Round6(s)
}

// buildRoadLaneGraph lays every edge's lanes along its ribbon and connects them through each junction: a right turn from the outermost lane, a left from the innermost, straight on lane by lane, and every other lane to the nearer turn when there is no straight on; U-turns only at nodes that allow them.
func buildRoadLaneGraph(nodes []*rnNode, edges []*rnEdge) RoadLaneGraph {
	g := RoadLaneGraph{Version: 1, DriveSide: "right"}
	lanes := map[*rnEdge][2][]*rnLane{} // per edge: forward and backward lanes, by index
	for _, e := range edges {
		var dirs [2][]*rnLane
		for dir, name := range [2]string{"forward", "backward"} {
			for i := range e.lanes {
				off := -(float64(i) + 0.5) * e.laneW // forward lanes lie opposite the road's right vector
				if dir == 1 {
					off = -off
				}
				l := &rnLane{id: fmt.Sprintf("%s:%c%d", e.id, name[0], i), edge: e, index: i}
				for _, smp := range e.samples {
					l.pts = append(l.pts, [3]float64{smp.Pos[0] + smp.Right[0]*off, smp.Pos[1] + e.carriageDy(off) + e.norm.lift, smp.Pos[2] + smp.Right[2]*off})
				}
				from, to := nodes[e.from].id, nodes[e.to].id
				if dir == 1 {
					slices.Reverse(l.pts)
					from, to = to, from
				}
				wps, length := roadLaneWaypoints(l.pts)
				g.Lanes = append(g.Lanes, RoadLane{ID: l.id, Edge: e.id, Direction: name, Index: i, From: from, To: to, Width: scenescatter.Round6(e.laneW), Length: length, Waypoints: wps})
				dirs[dir] = append(dirs[dir], l)
			}
		}
		lanes[e] = dirs
	}
	// in returns the lanes arriving at the node along arm a, out those leaving along it.
	in := func(a *rnArm) []*rnLane {
		if a.end == 1 {
			return lanes[a.edge][0]
		}
		return lanes[a.edge][1]
	}
	out := func(a *rnArm) []*rnLane {
		if a.end == 0 {
			return lanes[a.edge][0]
		}
		return lanes[a.edge][1]
	}
	for _, n := range nodes {
		node := RoadLaneNode{ID: n.id, Kind: n.kind, Position: [3]float64{scenescatter.Round6(n.pos[0]), scenescatter.Round6(n.pos[1]), scenescatter.Round6(n.pos[2])}, UTurns: n.uTurns}
		for _, a := range n.arms {
			node.Arms = append(node.Arms, a.edge.id)
		}
		g.Nodes = append(g.Nodes, node)
		if !n.junction() && !n.uTurns {
			continue
		}
		for ai, a := range n.arms {
			ins := in(a)
			dIn := ins[0].heading(1)
			type move struct {
				arm   int
				delta float64 // signed turn, right positive
				turn  string
			}
			var moves []move
			for bi, b := range n.arms {
				if bi == ai {
					continue
				}
				dOut := out(b)[0].heading(0)
				r := rnDriverRight(dIn)
				delta := math.Atan2(dOut[0]*r[0]+dOut[1]*r[1], dOut[0]*dIn[0]+dOut[1]*dIn[1])
				moves = append(moves, move{arm: bi, delta: delta})
			}
			straight := -1
			for mi, m := range moves {
				if math.Abs(m.delta) <= math.Pi/4 && (straight < 0 || math.Abs(m.delta) < math.Abs(moves[straight].delta)) {
					straight = mi
				}
			}
			if len(n.arms) == 2 && !n.roundabout {
				straight = 0 // a bend carries the road on
			}
			for mi := range moves {
				switch {
				case mi == straight:
					moves[mi].turn = "straight"
				case moves[mi].delta > 0:
					moves[mi].turn = "right"
				default:
					moves[mi].turn = "left"
				}
			}
			// Leftmost turn first.
			slices.SortStableFunc(moves, func(x, y move) int {
				switch {
				case x.delta < y.delta:
					return -1
				case x.delta > y.delta:
					return 1
				}
				return 0
			})
			for li, l := range ins {
				type target struct {
					arm, lane int
					turn      string
				}
				var targets []target
				for _, m := range moves {
					outs := out(n.arms[m.arm])
					switch {
					case m.turn == "straight":
						targets = append(targets, target{m.arm, min(li, len(outs)-1), m.turn})
					case m.turn == "left" && li == 0:
						targets = append(targets, target{m.arm, 0, m.turn})
					case m.turn == "right" && li == len(ins)-1:
						targets = append(targets, target{m.arm, len(outs) - 1, m.turn})
					}
				}
				if len(targets) == 0 && len(moves) > 0 {
					m := moves[len(moves)-1]
					if 2*li < len(ins) {
						m = moves[0]
					}
					targets = append(targets, target{m.arm, min(li, len(out(n.arms[m.arm]))-1), m.turn})
				}
				if n.uTurns && li == 0 {
					targets = append(targets, target{ai, 0, "u"})
				}
				if n.uTurns && !n.junction() && li > 0 {
					targets = append(targets, target{ai, min(li, len(out(a))-1), "u"})
				}
				// Connections in the order of the arms they lead to.
				slices.SortStableFunc(targets, func(x, y target) int { return x.arm - y.arm })
				for _, t := range targets {
					to := out(n.arms[t.arm])[t.lane]
					pts := roadNetConnectionPath(n, a, n.arms[t.arm], l, to)
					wps, length := roadLaneWaypoints(pts)
					g.Connections = append(g.Connections, RoadLaneConnection{Index: len(g.Connections), Node: n.id, From: l.id, To: to.id, Turn: t.turn, Length: length, Waypoints: wps})
				}
			}
		}
	}
	return g
}

// roadNetConnectionPath is the centre line from the end of lane from to the start of lane to: a cubic Bezier through a junction, or entry, ring and exit through a roundabout, which traffic circles anticlockwise seen from above.
func roadNetConnectionPath(n *rnNode, a, b *rnArm, from, to *rnLane) [][3]float64 {
	p0, p3 := from.pts[len(from.pts)-1], to.pts[0]
	d0, d3 := from.heading(1), to.heading(0)
	if !n.roundabout {
		chord := math.Hypot(p3[0]-p0[0], p3[2]-p0[2])
		k := chord * 0.39
		if a == b {
			k = max(chord, 0.6*a.trim, from.edge.laneW)
		}
		return roadNetBezier(p0, d0, p3, d3, k, 16)
	}
	o := [2]float64{n.pos[0], n.pos[2]}
	mid := (n.island + n.radius) / 2
	y := n.pos[1] + a.edge.norm.lift
	// Entry and exit points on the ring's centre line, short of each arm so the paths do not cross its neighbours'.
	reach := func(arm *rnArm, k int) float64 {
		g := math.Min(n.Gap(k), n.Gap((k+len(n.arms)-1)%len(n.arms)))
		return math.Min(math.Atan2(arm.edge.hw(), mid), 0.45*g)
	}
	ka, kb := slices.Index(n.arms, a), slices.Index(n.arms, b)
	angE := a.angle - reach(a, ka)
	angX := b.angle + reach(b, kb)
	sweep := math.Mod(angE-angX, 2*math.Pi)
	if sweep <= 1e-6 {
		sweep += 2 * math.Pi
	}
	ring := func(ang float64) ([3]float64, [2]float64) {
		return [3]float64{o[0] + math.Cos(ang)*mid, y, o[1] + math.Sin(ang)*mid}, [2]float64{math.Sin(ang), -math.Cos(ang)}
	}
	e, de := ring(angE)
	x, dx := ring(angE - sweep)
	pts := roadNetBezier(p0, d0, e, de, 0.39*math.Hypot(e[0]-p0[0], e[2]-p0[2]), 8)
	steps := max(2, int(math.Ceil(sweep/(math.Pi/36))))
	for i := 1; i < steps; i++ {
		p, _ := ring(angE - sweep*float64(i)/float64(steps))
		pts = append(pts, p)
	}
	return append(pts, roadNetBezier(x, dx, p3, d3, 0.39*math.Hypot(p3[0]-x[0], p3[2]-x[2]), 8)...)
}

// roadNetBezier samples the cubic Bezier from p0 heading d0 to p3 heading d3 with handles k long, heights eased linearly.
func roadNetBezier(p0 [3]float64, d0 [2]float64, p3 [3]float64, d3 [2]float64, k float64, steps int) [][3]float64 {
	c1 := [2]float64{p0[0] + d0[0]*k, p0[2] + d0[1]*k}
	c2 := [2]float64{p3[0] - d3[0]*k, p3[2] - d3[1]*k}
	pts := make([][3]float64, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1 - t
		b0, b1, b2, b3 := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		pts = append(pts, [3]float64{
			b0*p0[0] + b1*c1[0] + b2*c2[0] + b3*p3[0],
			sceneproctex.LerpF64(p0[1], p3[1], t),
			b0*p0[2] + b1*c1[1] + b2*c2[1] + b3*p3[2],
		})
	}
	return pts
}
