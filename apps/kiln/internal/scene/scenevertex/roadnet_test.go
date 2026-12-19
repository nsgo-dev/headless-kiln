package scenevertex

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// roadNetTestNets are a T, an X (two lanes each way, U-turns allowed), a Y, a three-arm roundabout whose own U-turns are allowed, and the authoring guide's town, whose two-lane edge joins an X and a roundabout of one-lane edges.
var roadNetTestNets = map[string]string{
	"town": `
defaults: {lanes: 1, filletRadius: 4, crosswalks: true, stopLines: true}
nodes:
  - {id: square, pos: [0, 0]}
  - {id: circus, pos: [80, 0], junction: roundabout}
  - {id: west, pos: [-50, 0]}
  - {id: north, pos: [0, -50]}
  - {id: south, pos: [0, 50]}
  - {id: east, pos: [140, 10]}
  - {id: harbour, pos: [80, 60], uTurns: true}
edges:
  - {from: square, to: circus, lanes: 2}
  - {from: west, to: square}
  - {from: north, to: square, points: [[5, -25]]}
  - {from: square, to: south}
  - {from: circus, to: east}
  - {from: circus, to: harbour}
`,
	"t": `
nodes:
  - {id: c, pos: [0, 0]}
  - {id: e, pos: [40, 0]}
  - {id: w, pos: [-40, 0]}
  - {id: s, pos: [0, 40]}
edges:
  - {from: c, to: e}
  - {from: w, to: c}
  - {from: c, to: s, points: [[2, 20]]}
`,
	"x": `
defaults: {lanes: 2, uTurns: true}
nodes:
  - {id: c, pos: [0, 0]}
  - {id: e, pos: [45, 0]}
  - {id: w, pos: [-45, 0]}
  - {id: n, pos: [0, -45]}
  - {id: s, pos: [0, 45]}
edges:
  - {from: c, to: e}
  - {from: w, to: c}
  - {from: n, to: c}
  - {from: c, to: s}
`,
	"y": `
nodes:
  - {id: c, pos: [0, 0]}
  - {id: a, pos: [0, -40]}
  - {id: b, pos: [34.641, 20]}
  - {id: d, pos: [-34.641, 20]}
edges:
  - {from: a, to: c}
  - {from: c, to: b}
  - {from: d, to: c}
`,
	"roundabout": `
nodes:
  - {id: c, pos: [0, 0], junction: roundabout, uTurns: true}
  - {id: e, pos: [50, 0]}
  - {id: s, pos: [-8.68, 49.24]}
  - {id: w, pos: [-38.3, -32.14]}
edges:
  - {from: c, to: e}
  - {from: s, to: c}
  - {from: c, to: w}
`,
}

func buildRoadNetTest(t *testing.T, name string, mod func(*RoadNetOptions)) *RoadNetResult {
	t.Helper()
	spec, err := ParseRoadNet([]byte(roadNetTestNets[name]), false)
	if err != nil {
		t.Fatalf("%s: ParseRoadNet: %v", name, err)
	}
	opts := RoadNetOptions{Name: name, Spec: spec}
	if mod != nil {
		mod(&opts)
	}
	res, err := BuildRoadNet(opts)
	if err != nil {
		t.Fatalf("%s: BuildRoadNet: %v", name, err)
	}
	return res
}

func TestRoadNetJunctionKinds(t *testing.T) {
	for name, want := range map[string]string{"t": "t", "x": "x", "y": "y", "roundabout": "roundabout"} {
		res := buildRoadNetTest(t, name, nil)
		if res.Stats.Junctions[want] != 1 {
			t.Errorf("%s: junctions %v, want one %s", name, res.Stats.Junctions, want)
		}
		if _, _, err := sceneexportglb.ExportGLB(res.Scene.Built, nil); err != nil {
			t.Errorf("%s: ExportGLB: %v", name, err)
		}
	}
}

type rnQuant struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func rnQ(v math3d.Vec3) rnQuant {
	return rnQuant{int64(math.Round(float64(v.X) * 1e5)), int64(math.Round(float64(v.Y) * 1e5)), int64(math.Round(float64(v.Z) * 1e5))}
}

// TestRoadNetWatertight welds every road surface by position and requires every mesh edge to be shared by at most two triangles, and every edge used once to lie on the network's open border (the shoulders' outer edges and dead ends): a crack at any seam between a ribbon and a junction would leave carriageway or curb edges open. Each mouth ring of a ribbon must also have its vertices in its junction within 1e-5.
func TestRoadNetWatertight(t *testing.T) {
	for name := range roadNetTestNets {
		res := buildRoadNetTest(t, name, nil)
		ids := map[rnQuant]int{}
		id := func(v math3d.Vec3) int {
			k := rnQ(v)
			i, ok := ids[k]
			if !ok {
				i = len(ids)
				ids[k] = i
			}
			return i
		}
		outer := map[int]bool{}
		edgeUse := map[[2]int]int{}
		for _, p := range res.pieces {
			for _, v := range p.outer {
				outer[id(v)] = true
			}
			for _, mesh := range []render3d.Mesh{p.road, p.island} {
				pos, m := mesh.Positions, mesh.Indices
				for i := 0; i+2 < len(m); i += 3 {
					tri := [3]int{id(pos[m[i]]), id(pos[m[i+1]]), id(pos[m[i+2]])}
					for q := range 3 {
						a, b := tri[q], tri[(q+1)%3]
						if a == b {
							continue
						}
						edgeUse[[2]int{min(a, b), max(a, b)}]++
					}
				}
			}
		}
		open := 0
		for e, n := range edgeUse {
			if n > 2 {
				t.Errorf("%s: an edge is shared by %d triangles", name, n)
			}
			if n == 1 {
				open++
				if !outer[e[0]] || !outer[e[1]] {
					t.Errorf("%s: open edge inside the network between vertices %d and %d", name, e[0], e[1])
				}
			}
		}
		if open == 0 {
			t.Errorf("%s: no open border at all", name)
		}
		// The mouths.
		for _, p := range res.pieces {
			if p.node == nil {
				continue
			}
			for _, a := range p.node.arms {
				for _, v := range a.ring().pos {
					found := false
					for _, w := range p.road.Positions {
						if math.Abs(float64(v.X-w.X)) <= 1e-5 && math.Abs(float64(v.Y-w.Y)) <= 1e-5 && math.Abs(float64(v.Z-w.Z)) <= 1e-5 {
							found = true
							break
						}
					}
					if !found {
						t.Fatalf("%s: mouth vertex %v of edge %s has no junction vertex", name, v, a.edge.id)
					}
				}
			}
		}
	}
}

// rnTriArea2 is twice the signed XZ area of a triangle, positive anticlockwise in (x, z).
func rnTriArea2(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

// rnClip clips a convex polygon by the convex polygon clip, both anticlockwise.
func rnClip(subject, clip [][2]float64) [][2]float64 {
	out := subject
	for i := range clip {
		a, b := clip[i], clip[(i+1)%len(clip)]
		in := out
		out = nil
		if len(in) == 0 {
			break
		}
		side := func(p [2]float64) float64 { return rnTriArea2(a, b, p) }
		for j := range in {
			p, q := in[j], in[(j+1)%len(in)]
			sp, sq := side(p), side(q)
			if sp >= 0 {
				out = append(out, p)
			}
			if (sp >= 0) != (sq >= 0) {
				t := sp / (sp - sq)
				out = append(out, [2]float64{p[0] + (q[0]-p[0])*t, p[1] + (q[1]-p[1])*t})
			}
		}
	}
	return out
}

func rnPolyArea(p [][2]float64) float64 {
	a := 0.0
	for i := range p {
		q := p[(i+1)%len(p)]
		a += p[i][0]*q[1] - q[0]*p[i][1]
	}
	return math.Abs(a) / 2
}

// TestRoadNetNoOverlap requires the junctions' road surfaces, with the ribbons near them, to face up and never overlap seen from above.
func TestRoadNetNoOverlap(t *testing.T) {
	for name := range roadNetTestNets {
		res := buildRoadNetTest(t, name, nil)
		for _, jp := range res.pieces {
			n := jp.node
			if n == nil {
				continue
			}
			type tri struct {
				p      [3][2]float64
				lo, hi [2]float64
			}
			var tris []tri
			collect := func(pos []math3d.Vec3, idx []uint32, near float64) {
				for i := 0; i+2 < len(idx); i += 3 {
					a, b, c := pos[idx[i]], pos[idx[i+1]], pos[idx[i+2]]
					nrm := b.Sub(a).Cross(c.Sub(a))
					if nrm.Len() < 1e-9 {
						continue
					}
					if math.Abs(float64(nrm.Y)) < 1e-3*float64(nrm.Len()) {
						continue // a vertical curb face
					}
					if nrm.Y < 0 {
						t.Fatalf("%s: a road triangle of %s faces down", name, jp.name)
					}
					var tr tri
					tr.lo, tr.hi = [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
					far := true
					for q, v := range [3]math3d.Vec3{a, b, c} {
						tr.p[q] = [2]float64{float64(v.X), float64(v.Z)}
						tr.lo = [2]float64{min(tr.lo[0], tr.p[q][0]), min(tr.lo[1], tr.p[q][1])}
						tr.hi = [2]float64{max(tr.hi[0], tr.p[q][0]), max(tr.hi[1], tr.p[q][1])}
						if math.Hypot(tr.p[q][0]-n.pos[0], tr.p[q][1]-n.pos[2]) < near {
							far = false
						}
					}
					if far {
						continue
					}
					if rnTriArea2(tr.p[0], tr.p[1], tr.p[2]) < 0 {
						tr.p[1], tr.p[2] = tr.p[2], tr.p[1]
					}
					tris = append(tris, tr)
				}
			}
			collect(jp.road.Positions, jp.road.Indices, math.Inf(1))
			collect(jp.island.Positions, jp.island.Indices, math.Inf(1))
			for _, a := range n.arms {
				collect(a.edge.piece.road.Positions, a.edge.piece.road.Indices, a.trim+6)
			}
			bad := 0
			for i := range tris {
				for k := i + 1; k < len(tris); k++ {
					x, y := tris[i], tris[k]
					if x.hi[0] <= y.lo[0] || y.hi[0] <= x.lo[0] || x.hi[1] <= y.lo[1] || y.hi[1] <= x.lo[1] {
						continue
					}
					if area := rnPolyArea(rnClip(x.p[:], y.p[:])); area > 1e-5 {
						bad++
						if bad <= 3 {
							t.Errorf("%s: %s: triangles %v and %v overlap by %.6f m2", name, jp.name, x.p, y.p, area)
						}
					}
				}
			}
			if len(tris) < 50 {
				t.Errorf("%s: only %d triangles checked", name, len(tris))
			}
		}
	}
}

func TestRoadNetLaneGraph(t *testing.T) {
	for name := range roadNetTestNets {
		res := buildRoadNetTest(t, name, nil)
		g := res.LaneGraph
		lanes := map[string]RoadLane{}
		for _, l := range g.Lanes {
			lanes[l.ID] = l
		}
		uTurns := map[string]bool{}
		junction := map[string]bool{}
		for _, n := range g.Nodes {
			uTurns[n.ID] = n.UTurns
			junction[n.ID] = n.Kind != "end"
		}
		outFrom := map[string]int{}
		turns := map[string]map[string]int{}
		for _, c := range g.Connections {
			from, to := lanes[c.From], lanes[c.To]
			if from.To != c.Node || to.From != c.Node {
				t.Errorf("%s: connection %d at %s joins lane %s (to %s) and %s (from %s)", name, c.Index, c.Node, c.From, from.To, c.To, to.From)
			}
			if c.Turn == "u" && !uTurns[c.Node] {
				t.Errorf("%s: U-turn at %s, which does not allow them", name, c.Node)
			}
			if (c.Turn == "u") != (from.Edge == to.Edge) {
				t.Errorf("%s: connection %s -> %s is a %s", name, c.From, c.To, c.Turn)
			}
			p0, p1 := c.Waypoints[0].Position, c.Waypoints[len(c.Waypoints)-1].Position
			if p0 != from.Waypoints[len(from.Waypoints)-1].Position || p1 != to.Waypoints[0].Position {
				t.Errorf("%s: connection %d does not join its lanes' ends", name, c.Index)
			}
			outFrom[c.From]++
			if turns[c.From] == nil {
				turns[c.From] = map[string]int{}
			}
			turns[c.From][c.Turn]++
		}
		for _, l := range g.Lanes {
			if junction[l.To] && outFrom[l.ID] == 0 {
				t.Errorf("%s: lane %s arrives at junction %s with no way on", name, l.ID, l.To)
			}
		}
		switch name {
		case "x":
			// From the north, heading +z (south): the inner lane turns left (east, +x) and goes straight, the outer turns right (west) and goes straight; the inner lane may U-turn.
			if got := turns["e3:f0"]; got["left"] != 1 || got["straight"] != 1 || got["u"] != 1 || got["right"] != 0 {
				t.Errorf("x: e3:f0 turns %v", got)
			}
			if got := turns["e3:f1"]; got["right"] != 1 || got["straight"] != 1 || got["left"] != 0 {
				t.Errorf("x: e3:f1 turns %v", got)
			}
			for _, c := range g.Connections {
				if c.From == "e3:f1" && c.Turn == "right" && lanes[c.To].Edge != "e2" {
					t.Errorf("x: right from the north leads to %s, want the west edge e2", c.To)
				}
			}
		case "t":
			// The stem (south) turns left (east) or right (west).
			if got := turns["e3:b0"]; got["left"] != 1 || got["right"] != 1 || got["straight"] != 0 || got["u"] != 0 {
				t.Errorf("t: stem turns %v", got)
			}
		case "roundabout":
			if got := turns["e2:f0"]; got["u"] != 1 || got["left"]+got["straight"]+got["right"] != 2 {
				t.Errorf("roundabout: entry from the south turns %v", got)
			}
		}
	}
}

// TestRoadNetCarveCoversNetwork carves hills under the X and the roundabout and requires the terrain to lie under every carriageway vertex, and far terrain to be left alone. The terrain's cells are finer than the shoulder, so no terrain triangle under a carriageway edge reaches past the flattened ground.
func TestRoadNetCarveCoversNetwork(t *testing.T) {
	terr, err := sceneterraingen.BuildTerrain(sceneterraingen.TerrainOptions{Preset: sceneterraingen.TerrainPresetHills, ResX: 240, ResZ: 240, SizeX: 120, SizeZ: 120, Height: 6, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"x", "roundabout"} {
		res := buildRoadNetTest(t, name, func(o *RoadNetOptions) {
			o.Terrain = terr.Scene
			o.CarveTerrain = true
		})
		if !res.Stats.CarvedTerrain || res.Stats.CarvedVertices == 0 {
			t.Fatalf("%s: nothing carved: %+v", name, res.Stats)
		}
		tq, err := buildTerrainHeightQuery(res.CarvedTerrain)
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, p := range res.pieces {
			var pts []math3d.Vec3
			if p.edge != nil {
				e := p.edge
				nc := len(e.profile)
				for r := range len(e.samples) {
					for c := e.cL; c <= e.cR; c++ {
						pts = append(pts, p.road.Positions[r*nc+c])
					}
				}
			} else {
				for _, v := range p.road.Positions {
					if v.Y <= float32(p.node.pos[1])+0.03+float32(p.node.crown)+1e-4 && math.Hypot(float64(v.X)-p.node.pos[0], float64(v.Z)-p.node.pos[2]) < p.node.diskR-1 {
						pts = append(pts, v)
					}
				}
			}
			for _, v := range pts {
				y, ok := tq.SampleY(float64(v.X), float64(v.Z))
				if !ok {
					continue
				}
				checked++
				if d := float64(v.Y) - 0.03 - y; d < -0.03 || d > 0.08 {
					t.Fatalf("%s: %s: road at %v sits %.3f m above the carved terrain", name, p.name, v, d)
				}
			}
		}
		if checked < 500 {
			t.Errorf("%s: only %d road vertices over the terrain", name, checked)
		}
		orig := terr.Scene.Built.Drawables[0].Parts[0].Mesh.Positions
		carved := res.CarvedTerrain.Built.Drawables[0].Parts[0].Mesh.Positions
		for i, v := range orig {
			if math.Abs(float64(v.X)) > 50 && math.Abs(float64(v.Z)) > 50 && carved[i].Y != v.Y {
				t.Fatalf("%s: far terrain vertex %v moved to %v", name, v, carved[i])
			}
		}
	}
}

func TestRoadNetDeterministic(t *testing.T) {
	terr, err := sceneterraingen.BuildTerrain(sceneterraingen.TerrainOptions{Preset: sceneterraingen.TerrainPresetHills, ResX: 48, ResZ: 48, SizeX: 120, SizeZ: 120, Height: 4, Seed: 5})
	if err != nil {
		t.Fatal(err)
	}
	on := true
	build := func() ([]byte, []byte) {
		res := buildRoadNetTest(t, "roundabout", func(o *RoadNetOptions) {
			o.Terrain = terr.Scene
			o.IncludeTerrain = true
			o.Crosswalks, o.StopLines = &on, &on
		})
		glb, _, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
		if err != nil {
			t.Fatal(err)
		}
		graph, err := json.Marshal(res.LaneGraph)
		if err != nil {
			t.Fatal(err)
		}
		if res.Stats.Markings == 0 {
			t.Fatalf("no markings: %+v", res.Stats)
		}
		return glb, graph
	}
	g1, l1 := build()
	g2, l2 := build()
	if !bytes.Equal(g1, g2) || !bytes.Equal(l1, l2) {
		t.Fatal("two builds of one network differ")
	}
}

func TestRoadNetFromSplines(t *testing.T) {
	for _, tc := range []struct {
		name    string
		splines [][][3]float64
		kind    string
		nodes   int
		edges   int
	}{
		{"x", [][][3]float64{{{-40, 0, 0}, {0, 0, 0.5}, {40, 0, 0}}, {{0, 0, -40}, {0, 0, 40}}}, "x", 5, 4},
		{"t", [][][3]float64{{{-40, 0, 0}, {40, 0, 0}}, {{0.4, 0, 40}, {0, 0, 20}, {0.3, 0, 0.6}}}, "t", 4, 3},
		{"joined", [][][3]float64{{{-40, 0, 0}, {0, 0, 0}}, {{0.5, 0, 0.3}, {40, 0, 10}}}, "bend", 3, 2},
	} {
		spec, err := RoadNetFromSplines(tc.splines, 1)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(spec.Nodes) != tc.nodes || len(spec.Edges) != tc.edges {
			t.Fatalf("%s: %d nodes and %d edges, want %d and %d", tc.name, len(spec.Nodes), len(spec.Edges), tc.nodes, tc.edges)
		}
		res, err := BuildRoadNet(RoadNetOptions{Spec: spec})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if res.Stats.Junctions[tc.kind] != 1 {
			t.Errorf("%s: junctions %v, want one %s", tc.name, res.Stats.Junctions, tc.kind)
		}
	}
	if _, err := RoadNetFromSplines([][][3]float64{{{0, 0, 0}, {20, 0, 0}, {20, 0, 20}, {0.2, 0, 0.3}}}, 1); err == nil || !strings.Contains(err.Error(), "returns to node") {
		t.Errorf("a looping spline: err %v", err)
	}
}

func TestRoadNetErrors(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{"nodes: [{id: a, pos: [0, 0]}]\nedges: [{from: a, to: b}]", "must be node ids"},
		{"nodes: [{id: a, pos: [0, 0]}, {id: b, pos: [1]}]\nedges: [{from: a, to: b}]", "pos"},
		{"nodes: [{id: a, pos: [0, 0], junction: circle}, {id: b, pos: [9, 0]}]\nedges: [{from: a, to: b}]", "junction"},
		{"nodes: [{id: a, pos: [0, 0]}, {id: b, pos: [9, 0]}]\nedges: [{from: a, to: b, lanes: 9}]", "lanes"},
		{"nodes: [{id: a, pos: [0, 0]}]\nedges: [{from: a, to: a}]", "starts and ends"},
		{"nodes: [{id: a, pos: [0, 0]}]\nedges: [{from: a, to: a, color: red}]", "color"},
	} {
		if _, err := ParseRoadNet([]byte(tc.doc), false); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err %v, want %q", tc.doc, err, tc.want)
		}
	}
	// A junction whose curb returns need more of a short edge than it has.
	spec, err := ParseRoadNet([]byte("nodes: [{id: c, pos: [0, 0]}, {id: a, pos: [6, 0]}, {id: b, pos: [0, 30]}, {id: d, pos: [-30, 0]}]\nedges: [{from: c, to: a}, {from: c, to: b}, {from: c, to: d}]"), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildRoadNet(RoadNetOptions{Spec: spec}); err == nil || !strings.Contains(err.Error(), "too short") {
		t.Errorf("short edge: err %v", err)
	}
}

// TestRoadUnchanged pins kiln road's mesh and carved terrain, which share their sweep and carve with road networks, to the values they had before networks existed.
func TestRoadUnchanged(t *testing.T) {
	terr, err := sceneterraingen.BuildTerrain(sceneterraingen.TerrainOptions{Preset: sceneterraingen.TerrainPresetHills, ResX: 48, ResZ: 48, SizeX: 40, SizeZ: 40, Height: 6, Seed: 9})
	if err != nil {
		t.Fatal(err)
	}
	res, err := BuildTerrainRoad(RoadOptions{Points: [][3]float64{{-14, 0, -6}, {0, 0, 0}, {14, 0, 6}}, Terrain: terr.Scene, CarveTerrain: true})
	if err != nil {
		t.Fatal(err)
	}
	m := res.Scene.Built.Drawables[0].Parts[0].Mesh
	var sums [8]float64
	for i, p := range m.Positions {
		sums[0] += float64(p.X) + 2*float64(p.Y) + 3*float64(p.Z)
		sums[1] += float64(m.UVs[i].X) + float64(m.UVs[i].Y)
		sums[2] += float64(m.Normals[i].X) + 2*float64(m.Normals[i].Y) + 3*float64(m.Normals[i].Z)
		sums[3] += float64(m.Tangents[i].X) + float64(m.Tangents[i].Z)
	}
	for i, p := range m.Positions {
		sums[4] += float64(i%7) * float64(p.Y)
	}
	for _, p := range res.CarvedTerrain.Built.Drawables[0].Parts[0].Mesh.Positions {
		sums[5] += float64(p.Y)
	}
	sums[6], sums[7] = float64(len(m.Positions)), float64(len(m.Indices))
	want := [8]float64{2622.678002, 2667.344608, 1066.985897, -262.562335, 3915.795187, 6803.851345, 558, 2928}
	for i := range sums {
		if math.Abs(sums[i]-want[i]) > 1e-4*max(1, math.Abs(want[i])) {
			t.Errorf("road checksum %d = %.6f, want %.6f (all: %v)", i, sums[i], want[i], sums)
		}
	}
}

// TestRoadNetMaskNotColour holds the road surfaces' cross-section mask out of COLOR_0, which glTF multiplies into the base colour and so would tint the asphalt red and its shoulders green, and in the _ROAD_MASK attribute instead, its centre at R 1 and its outer edges at A 0.
func TestRoadNetMaskNotColour(t *testing.T) {
	res := buildRoadNetTest(t, "town", nil)
	masks := 0
	for _, d := range res.Scene.Built.Drawables {
		for _, p := range d.Parts {
			if len(p.VertexColors) > 0 {
				t.Fatalf("%s: %s carries vertex colours", d.Object, p.Material.Name)
			}
			a, ok := p.Mesh.Custom[RoadNetMaskAttribute]
			if !ok {
				continue
			}
			if len(p.Mesh.LinearColors) > 0 {
				t.Fatalf("%s: the road surface keeps its mask as colours too", d.Object)
			}
			if err := a.Validate(len(p.Mesh.Positions)); err != nil || a.Components != 4 {
				t.Fatalf("%s: mask %v, %d components", d.Object, err, a.Components)
			}
			hiR, loA := float32(0), float32(1)
			for i := 0; i < len(a.Data); i += 4 {
				hiR, loA = max(hiR, a.Data[i]), min(loA, a.Data[i+3])
			}
			if hiR < 0.99 || loA > 0.01 {
				t.Fatalf("%s: mask R up to %v, A down to %v", d.Object, hiR, loA)
			}
			masks++
		}
	}
	if masks == 0 {
		t.Fatal("no road surface carries the mask")
	}
	glb, _, err := sceneexportglb.ExportGLB(res.Scene.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := int(glb[12]) | int(glb[13])<<8 | int(glb[14])<<16 | int(glb[15])<<24
	var doc struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	exported := 0
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			if _, ok := p.Attributes["COLOR_0"]; ok {
				t.Fatal("a road primitive exports COLOR_0")
			}
			if _, ok := p.Attributes[RoadNetMaskAttribute]; ok {
				exported++
			}
		}
	}
	if exported == 0 {
		t.Fatal("the GLB carries no _ROAD_MASK")
	}
}
