package scenespline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

var floorplanCases = []struct {
	name string
	spec FloorplanSpec
}{
	{"rect-1", FloorplanSpec{Shape: FloorplanShapeRect, Floors: 1, Seed: 3}},
	{"rect-3", FloorplanSpec{Shape: FloorplanShapeRect, Floors: 3, Seed: 3}},
	{"l-1", FloorplanSpec{Shape: FloorplanShapeL, Floors: 1, Seed: 5}},
	{"l-3", FloorplanSpec{Shape: FloorplanShapeL, Floors: 3, Seed: 5}},
	{"l-3-furnished", FloorplanSpec{Shape: FloorplanShapeL, Floors: 3, Seed: 9, Furnish: true}},
	{"polygon-2", FloorplanSpec{Footprint: [][2]float64{{0, 0}, {14, 0}, {14, 8.5}, {8, 8.5}, {8, 14}, {0, 14}}, Floors: 2, Seed: 2, Style: BuildingStyleMedieval}},
}

// TestFloorplanRoomsReachable walks every room from the entrance twice: through the room graph's doors and stairs, and on the navigation mesh of the model itself, upstairs through the stair core.
func TestFloorplanRoomsReachable(t *testing.T) {
	for _, tc := range floorplanCases {
		t.Run(tc.name, func(t *testing.T) {
			sc, st, err := BuildFloorplan(tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			g := st.Graph
			floors := tc.spec.Floors
			for f := range floors + 1 {
				name := "roof"
				if f < floors {
					name = fmt.Sprintf("floor%d", f)
				}
				if sc.Built.Objects[name] == nil {
					t.Errorf("model has no %s node", name)
				}
			}
			if g.Floors != floors || len(g.Stairs) != floors-1 {
				t.Fatalf("graph has %d floors and %d stairs, want %d and %d", g.Floors, len(g.Stairs), floors, floors-1)
			}
			perFloor := map[int]int{}
			for _, r := range g.Rooms {
				if r.Type != FloorplanRoomCorridor && r.Type != FloorplanRoomStair {
					perFloor[r.Floor]++
					w, d := r.Polygon[2][0]-r.Polygon[0][0], r.Polygon[2][1]-r.Polygon[0][1]
					if w < DefaultFloorplanMinRoom-1e-9 || d < DefaultFloorplanMinRoom-1e-9 {
						t.Errorf("%s is %.2fx%.2f m, smaller than the %.2f m minimum", r.ID, w, d, DefaultFloorplanMinRoom)
					}
					if math.Abs(r.Area-w*d) > 1e-6 {
						t.Errorf("%s area %.3f, want %.3f", r.ID, r.Area, w*d)
					}
				}
			}
			for f := range floors {
				if perFloor[f] < 2 {
					t.Errorf("floor %d has %d rooms, want at least 2", f, perFloor[f])
				}
			}

			// Through the graph.
			adj := map[string][]string{}
			link := func(a, b string) {
				adj[a] = append(adj[a], b)
				adj[b] = append(adj[b], a)
			}
			for _, d := range g.Doors {
				if math.Abs(d.Width-DefaultFloorplanDoorWidth) > 1e-9 || d.Height != DefaultFloorplanDoorHeight {
					t.Errorf("door %s is %.3fx%.3f m", d.ID, d.Width, d.Height)
				}
				link(d.From, d.To)
			}
			for _, s := range g.Stairs {
				link(s.From, s.To)
			}
			seen := map[string]bool{"outside": true}
			queue := []string{"outside"}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, nb := range adj[cur] {
					if !seen[nb] {
						seen[nb] = true
						queue = append(queue, nb)
					}
				}
			}
			for _, r := range g.Rooms {
				if !seen[r.ID] {
					t.Errorf("%s is not reachable from the entrance in the room graph", r.ID)
				}
			}

			// On the navigation mesh.
			nm, err := sceneobject.BuildNavMesh(sc, scenescatter.DefaultNavMeshOptions())
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range g.Rooms {
				p := nm.FindPath(g.Entrance, r.Anchor)
				if !p.Found {
					t.Errorf("no walkable path from the entrance %v to %s at %v", g.Entrance, r.ID, r.Anchor)
					continue
				}
				if end := p.Waypoints[len(p.Waypoints)-1]; math.Abs(end[1]-r.Anchor[1]) > 0.05 {
					t.Errorf("path to %s ends at height %.2f, want floor %.2f", r.ID, end[1], r.Anchor[1])
				}
			}
		})
	}
}

// TestFloorplanWindowsClearOfInteriorWalls checks that no interior wall meets the facade inside a window and that every window lies in its room's outside wall.
func TestFloorplanWindowsClearOfInteriorWalls(t *testing.T) {
	for _, tc := range floorplanCases {
		t.Run(tc.name, func(t *testing.T) {
			norm, err := resolveFloorplanSpec(tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			p, err := planFloorplan(norm)
			if err != nil {
				t.Fatal(err)
			}
			windows := 0
			for f, fl := range p.floors {
				for _, w := range fl.windows {
					windows++
					e := p.edges[w.edge]
					band := p.edgeBand(e)
					var win scenecore2.FpRect
					if e.alongX {
						win = scenecore2.FpRect{X0: w.u0, Z0: band.Z0, X1: w.u1, Z1: band.Z1}
					} else {
						win = scenecore2.FpRect{X0: band.X0, Z0: w.u0, X1: band.X1, Z1: w.u1}
					}
					for _, wall := range fl.walls {
						if wall.Overlaps(win) {
							t.Errorf("floor %d: interior wall %+v runs into the window %+v", f, wall, win)
						}
					}
					c := p.nodes[w.node].clear
					lo, hi := c.X0, c.X1
					if !e.alongX {
						lo, hi = c.Z0, c.Z1
					}
					if w.u0 < lo || w.u1 > hi {
						t.Errorf("floor %d: window %.2f-%.2f leaves %s's wall %.2f-%.2f", f, w.u0, w.u1, p.nodes[w.node].id, lo, hi)
					}
				}
			}
			if windows == 0 {
				t.Fatal("no windows")
			}
		})
	}
}

func TestFloorplanDeterministic(t *testing.T) {
	build := func(seed int64) ([]byte, []byte) {
		sc, st, err := BuildFloorplan(FloorplanSpec{Shape: FloorplanShapeL, Floors: 3, Seed: seed, Furnish: true})
		if err != nil {
			t.Fatal(err)
		}
		glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
		if err != nil {
			t.Fatal(err)
		}
		graph, err := json.Marshal(st.Graph)
		if err != nil {
			t.Fatal(err)
		}
		return glb, graph
	}
	a, ga := build(4)
	b, gb := build(4)
	if !bytes.Equal(a, b) || !bytes.Equal(ga, gb) {
		t.Fatal("the same seed built different floorplans")
	}
	_, gc := build(11)
	if bytes.Equal(ga, gc) {
		t.Fatal("seeds 4 and 11 built the same room graph")
	}
}

func TestFloorplanRejectsBadInput(t *testing.T) {
	cases := []struct {
		spec FloorplanSpec
		want string
	}{
		{FloorplanSpec{Footprint: [][2]float64{{0, 0}, {10, 0}, {10, 8}, {1, 9}}}, "axis-aligned"},
		{FloorplanSpec{Footprint: [][2]float64{{0, 0}, {10.2, 0}, {10.2, 8}, {0, 8}}}, "grid"},
		{FloorplanSpec{Footprint: [][2]float64{{0, 0}, {20, 0}, {20, 2}, {0, 2}}}, "narrower"},
		{FloorplanSpec{Footprint: [][2]float64{{0, 0}, {6, 0}, {6, 4}, {0, 4}}, Floors: 2}, "stair core"},
		{FloorplanSpec{Shape: "star"}, "unsupported floorplan footprint"},
		{FloorplanSpec{DoorHeight: 1.5}, "door-height"},
		{FloorplanSpec{Floors: 13}, "floors"},
		{FloorplanSpec{Style: "gothic"}, "style"},
	}
	for _, c := range cases {
		if _, _, err := BuildFloorplan(c.spec); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("BuildFloorplan(%+v) = %v, want an error about %q", c.spec, err, c.want)
		}
	}
}

func TestFloorplanRectsMinus(t *testing.T) {
	got := fpRectsMinus([]scenecore2.FpRect{{X0: 0, Z0: 0, X1: 4, Z1: 4}}, []scenecore2.FpRect{{X0: 1, Z0: 1, X1: 2, Z1: 2}})
	area := 0.0
	for i, r := range got {
		area += (r.X1 - r.X0) * (r.Z1 - r.Z0)
		if r.Overlaps(scenecore2.FpRect{X0: 1, Z0: 1, X1: 2, Z1: 2}) {
			t.Errorf("rect %+v covers the hole", r)
		}
		for _, o := range got[i+1:] {
			if r.Overlaps(o) {
				t.Errorf("rects %+v and %+v overlap", r, o)
			}
		}
	}
	if math.Abs(area-15) > 1e-9 {
		t.Fatalf("area %v, want 15", area)
	}
}

// TestFloorplanNSGoLitWindowsUseEmissiveStrength holds the lit windows' material file to an emission brighter than 1 through emissiveStrength alone, with no emission map, as the .glb's emissive strength gives it.
func TestFloorplanNSGoLitWindowsUseEmissiveStrength(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		_, _, out, err := BuildFloorplanNSGo(FloorplanSpec{Shape: FloorplanShapeRect, Width: 8, Depth: 6, Floors: 1, Seed: seed}, "house")
		if err != nil {
			t.Fatal(err)
		}
		for name, m := range out.Materials {
			if m.EmissiveStrength == nil {
				continue
			}
			if m.EmissiveMap != nil || *m.EmissiveStrength <= 1 || m.Emissive != m.BaseColor {
				t.Fatalf("%s: emissive %v at strength %v with map %+v, want the base colour %v above 1 without a map", name, m.Emissive, *m.EmissiveStrength, m.EmissiveMap, m.BaseColor)
			}
			return
		}
	}
	t.Fatal("no floorplan of 40 seeds has a lit window")
}
