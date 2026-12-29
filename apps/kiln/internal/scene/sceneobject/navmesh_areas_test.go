package sceneobject

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// navAreaLevel is a 12 x 8 m floor of 1 m cells: stone pads at both ends of the bottom row, a grass strip between them, and a road loop round a water pool that links the pads the long way. Area indices are 0 walk (stone, grass), 1 road and -1 or 2 for water.
func navAreaLevel(waterArea int) ([][3][3]float64, []int) {
	var tris [][3][3]float64
	var tags []int
	for x := range 12 {
		for z := range 8 {
			area := 0
			switch {
			case z < 2:
				area = 0
			case z >= 6 || x < 2 || x >= 10:
				area = 1
			default:
				area = waterArea
			}
			for _, t := range navQuadTris(float64(x), float64(z), float64(x+1), float64(z+1), 0) {
				tris = append(tris, t)
				tags = append(tags, area)
			}
		}
	}
	return tris, tags
}

func navPathAreas(nm *scenescatter.NavMeshData, p scenescatter.NavPath) []string {
	var out []string
	for _, id := range p.PolyIDs {
		if a := nm.Polys[id].AreaType; !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	slices.Sort(out)
	return out
}

func TestNavMeshAreasCostAndExclusion(t *testing.T) {
	tris, tri := navAreaLevel(scenescatter.NavAreaUnwalkable)
	opts := scenescatter.DefaultNavMeshOptions()
	build := func(roadCost float64) *scenescatter.NavMeshData {
		t.Helper()
		nm, err := BuildNavMeshAreas(tris, scenescatter.NavAreaTags{Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}, {Name: "road", Cost: roadCost}}, Tri: tri}, opts)
		if err != nil {
			t.Fatal(err)
		}
		return nm
	}
	start, goal := [3]float64{1, 0, 1}, [3]float64{11, 0, 1}

	nm := build(0.8)
	if nm.Stats.AreaExcluded != 8*4*2 {
		t.Errorf("AreaExcluded = %d, want 64", nm.Stats.AreaExcluded)
	}
	if want := 12.0*8 - 8*4; math.Abs(nm.TotalArea-want) > 1e-6 {
		t.Errorf("TotalArea = %v, want %v without the pool", nm.TotalArea, want)
	}
	for _, p := range nm.Polys {
		if p.Centroid[0] > 2.01 && p.Centroid[0] < 9.99 && p.Centroid[2] > 2.01 && p.Centroid[2] < 5.99 {
			t.Errorf("polygon %d at %v lies over the pool", p.ID, p.Centroid)
		}
		if (p.AreaType == "road") != (p.Centroid[2] > 2) || p.Cost != map[string]float64{"walk": 1, "road": 0.8}[p.AreaType] {
			t.Errorf("polygon %d at %v has area %q cost %v", p.ID, p.Centroid, p.AreaType, p.Cost)
		}
	}
	if len(nm.Excluded) == 0 {
		t.Error("no excluded outlines for the pool")
	}
	if nm.Areas[0].Polys == 0 || nm.Areas[1].Polys == 0 || math.Abs(nm.Areas[0].Area+nm.Areas[1].Area-nm.TotalArea) > 1e-6 {
		t.Errorf("area summary %+v does not add up to %v", nm.Areas, nm.TotalArea)
	}
	if p := nm.FindPath(start, goal); !p.Found || !reflect.DeepEqual(navPathAreas(nm, p), []string{"walk"}) {
		t.Errorf("road at 0.8: path over %v, want the grass only", navPathAreas(nm, p))
	}

	cheap := build(0.25)
	p := cheap.FindPath(start, goal)
	if !p.Found || !slices.Contains(navPathAreas(cheap, p), "road") {
		t.Fatalf("road at 0.25: path over %v, want the road loop", navPathAreas(cheap, p))
	}
	for _, w := range p.Waypoints {
		if w[0] > 2.01 && w[0] < 9.99 && w[2] < 1.99 {
			t.Errorf("road path crosses the grass at %v", w)
		}
	}

	// Wading: water as an area of its own joins the mesh and the direct grass route still wins.
	wtris, wtri := navAreaLevel(2)
	wet, err := BuildNavMeshAreas(wtris, scenescatter.NavAreaTags{Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}, {Name: "road", Cost: 0.8}, {Name: "water", Cost: 3}}, Tri: wtri}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if wet.Stats.AreaExcluded != 0 || math.Abs(wet.TotalArea-96) > 1e-6 || wet.Areas[2].Polys == 0 {
		t.Errorf("wading mesh: excluded %d, area %v, water %+v", wet.Stats.AreaExcluded, wet.TotalArea, wet.Areas[2])
	}
}

func TestNavMeshAreasSingleAreaMatchesPlainBuild(t *testing.T) {
	tris, _ := navAreaLevel(0)
	tris = append(tris, navWallTris(0, 12, 0, 0, 3)...)
	plain, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	tri := make([]int, len(tris))
	tagged, err := BuildNavMeshAreas(tris, scenescatter.NavAreaTags{Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}}, Tri: tri}, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	for i := range tagged.Polys {
		tagged.Polys[i].AreaType, tagged.Polys[i].Cost = "", 0
	}
	tagged.Areas = nil
	if !reflect.DeepEqual(plain, tagged) {
		t.Error("one walk area at cost 1 changed the mesh")
	}
	if pp, tp := plain.FindPath([3]float64{1, 0, 1}, [3]float64{11, 0, 7}), tagged.FindPath([3]float64{1, 0, 1}, [3]float64{11, 0, 7}); !reflect.DeepEqual(pp, tp) {
		t.Errorf("paths differ: %+v vs %+v", pp, tp)
	}
}

func TestNavMeshAreasRejectsBadTags(t *testing.T) {
	tris := navQuadTris(0, 0, 1, 1, 0)
	for name, tags := range map[string]scenescatter.NavAreaTags{
		"count":     {Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}}, Tri: []int{0}},
		"index":     {Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}}, Tri: []int{0, 1}},
		"cost":      {Areas: []scenescatter.NavArea{{Name: "walk", Cost: 0}}, Tri: []int{0, 0}},
		"duplicate": {Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}, {Name: "walk", Cost: 2}}, Tri: []int{0, 0}},
		"empty":     {Tri: []int{0, 0}},
	} {
		if _, err := BuildNavMeshAreas(tris, tags, scenescatter.DefaultNavMeshOptions()); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// navRoomTris is a 10 x 6 m room of 1 m floor cells with 3 m walls round it and a 2 x 2 m pillar in the middle, and the XZ wall segments at floor level.
func navRoomTris() ([][3][3]float64, [][2][2]float64) {
	var tris [][3][3]float64
	for x := range 10 {
		for z := range 6 {
			if x >= 4 && x < 6 && z >= 2 && z < 4 {
				continue
			}
			tris = append(tris, navQuadTris(float64(x), float64(z), float64(x+1), float64(z+1), 0)...)
		}
	}
	box := func(x0, z0, x1, z1, h float64, inward bool) [][2][2]float64 {
		corners := [][2]float64{{x0, z0}, {x1, z0}, {x1, z1}, {x0, z1}}
		var segs [][2][2]float64
		for i := range corners {
			a, b := corners[i], corners[(i+1)%4]
			if inward {
				a, b = b, a
			}
			tris = append(tris,
				[3][3]float64{{a[0], 0, a[1]}, {b[0], 0, b[1]}, {b[0], h, b[1]}},
				[3][3]float64{{a[0], 0, a[1]}, {b[0], h, b[1]}, {a[0], h, a[1]}})
			segs = append(segs, [2][2]float64{a, b})
		}
		return segs
	}
	walls := box(0, 0, 10, 6, 3, true)
	walls = append(walls, box(4, 2, 6, 4, 3, false)...)
	tris = append(tris, navQuadTris(4, 2, 6, 4, 3)...)
	return tris, walls
}

func TestNavMeshAgentRadiusKeepsClearance(t *testing.T) {
	tris, walls := navRoomTris()
	opts := scenescatter.DefaultNavMeshOptions()
	opts.AgentRadius = 0.4
	nm, err := BuildNavMeshTriangles(tris, opts)
	if err != nil {
		t.Fatal(err)
	}
	if nm.AgentRadius != 0.4 {
		t.Errorf("AgentRadius = %v", nm.AgentRadius)
	}
	// The floor shrinks by 0.4 m from the room's walls and the pillar's: (9.2 x 5.2) - (2.8 x 2.8) with the pillar's corners rounded.
	floor := 0.0
	for _, p := range nm.Polys {
		if p.Centroid[1] > 1 {
			continue
		}
		floor += p.Area
		loop := make([][2]float64, len(p.Vertices))
		for k, vi := range p.Vertices {
			loop[k] = [2]float64{nm.Vertices[vi][0], nm.Vertices[vi][2]}
		}
		for _, w := range walls {
			if d := scenescatter.NavLoopSegDist(loop, w[0], w[1]); d < 0.4-1e-6 {
				t.Fatalf("polygon %d is %v from wall %v", p.ID, d, w)
			}
		}
	}
	// The exact erosion rounds the pillar's corners, giving back 4 x (1 - pi/4) x 0.16 m^2; the capsule ends' polygons keep a little of that.
	if lo, hi := 9.2*5.2-2.8*2.8, 9.2*5.2-2.8*2.8+(4-math.Pi)*0.16; floor < lo-0.01 || floor > hi+1e-6 {
		t.Errorf("eroded floor area = %v, want in [%v, %v]", floor, lo, hi)
	}

	p := nm.FindPath([3]float64{1, 0, 3}, [3]float64{9, 0, 3})
	if !p.Found {
		t.Fatal("no path round the pillar")
	}
	for i := 1; i < len(p.Waypoints); i++ {
		a, b := p.Waypoints[i-1], p.Waypoints[i]
		for _, w := range walls {
			if d := navSegSegDist2([2]float64{a[0], a[2]}, [2]float64{b[0], b[2]}, w[0], w[1]); d < 0.4-1e-6 {
				t.Errorf("path leg %v-%v passes %v from wall %v", a, b, d, w)
			}
		}
	}
}

func navSegSegDist2(p, q, a, b [2]float64) float64 {
	if scenescatter.NavSegsCross(p, q, a, b) {
		return 0
	}
	return min(scenescatter.NavPointSegDist(p, a, b), scenescatter.NavPointSegDist(q, a, b), scenescatter.NavPointSegDist(a, p, q), scenescatter.NavPointSegDist(b, p, q))
}

func TestNavMeshAgentRadiusClosesNarrowGaps(t *testing.T) {
	// Two rooms joined by a 0.6 m wide corridor whose ends meet the rooms' edges in T-junctions.
	var tris [][3][3]float64
	tris = append(tris, navQuadTris(0, 0, 4, 4, 0)...)
	tris = append(tris, navQuadTris(6, 0, 10, 4, 0)...)
	tris = append(tris, navQuadTris(4, 1.7, 6, 2.3, 0)...)
	start, goal := [3]float64{1, 0, 2}, [3]float64{9, 0, 2}
	for _, tc := range []struct {
		radius float64
		found  bool
	}{{0, true}, {0.2, true}, {0.29, true}, {0.31, false}, {0.4, false}} {
		opts := scenescatter.DefaultNavMeshOptions()
		opts.AgentRadius = tc.radius
		nm, err := BuildNavMeshTriangles(tris, opts)
		if err != nil {
			t.Fatal(err)
		}
		if p := nm.FindPath(start, goal); p.Found != tc.found {
			t.Errorf("radius %v: path found %v, want %v (%d polys, %d regions)", tc.radius, p.Found, tc.found, len(nm.Polys), len(nm.Regions))
		}
	}
}

func TestNavMeshAreasErosionDeterministic(t *testing.T) {
	tris, tri := navAreaLevel(scenescatter.NavAreaUnwalkable)
	room, _ := navRoomTris()
	for _, tr := range room {
		for k := range tr {
			tr[k][0] += 20
		}
		tris = append(tris, tr)
		tri = append(tri, 0)
	}
	opts := scenescatter.DefaultNavMeshOptions()
	opts.AgentRadius = 0.3
	var first []byte
	for range 3 {
		nm, err := BuildNavMeshAreas(tris, scenescatter.NavAreaTags{Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}, {Name: "road", Cost: 0.5}}, Tri: tri}, opts)
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(nm)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = b
		} else if string(b) != string(first) {
			t.Fatal("eroded area mesh differs between builds")
		}
	}
	var nm scenescatter.NavMeshData
	if err := json.Unmarshal(first, &nm); err != nil {
		t.Fatal(err)
	}
	for _, p := range nm.Polys {
		for _, nb := range p.Neighbors {
			if !slices.Contains(nm.Polys[nb].Neighbors, p.ID) {
				t.Fatalf("polygon %d lists %d, which does not list it back", p.ID, nb)
			}
		}
		if p.RegionID < 0 || p.RegionID >= len(nm.Regions) {
			t.Fatalf("polygon %d region %d of %d", p.ID, p.RegionID, len(nm.Regions))
		}
	}
	// The pool's road loop is 2 m wide; eroded by 0.3 m on each side it still joins the pads.
	if p := nm.FindPath([3]float64{1, 0, 1}, [3]float64{11, 0, 7}); !p.Found {
		t.Error("eroded road loop lost its path")
	}
}

// TestNavMeshWading holds the floor of a beach under a sea, and under lava, to where an agent can still stand: up to half a metre of water, and none of lava, while Excluded outlines the rest.
func TestNavMeshWading(t *testing.T) {
	// The beach falls 1 m over 20 m along x, 10 m wide, in one pair of triangles, and the liquid lies level with its top.
	beach := [][3][3]float64{{{0, 0, 0}, {0, 0, 10}, {20, -1, 10}}, {{0, 0, 0}, {20, -1, 10}, {20, -1, 0}}}
	sea := navQuadTris(-5, -5, 25, 15, 0)
	tris := append(slices.Clone(beach), sea...)
	for _, c := range []struct {
		kind ground.Kind
		area float64
	}{{ground.Water, 100}, {ground.Lava, 0.2}} {
		kinds := []ground.Kind{ground.Solid, ground.Solid}
		tri := []int{0, 0}
		for range sea {
			kinds, tri = append(kinds, c.kind), append(tri, scenescatter.NavAreaUnwalkable)
		}
		opts := scenescatter.DefaultNavMeshOptions()
		opts.MinArea = 0
		nm, err := BuildNavMeshGround(tris, kinds, opts)
		if err != nil {
			t.Fatal(err)
		}
		tagged, err := BuildNavMeshAreas(tris, scenescatter.NavAreaTags{Areas: []scenescatter.NavArea{{Name: "walk", Cost: 1}}, Tri: tri, Ground: kinds}, opts)
		if err != nil {
			t.Fatal(err)
		}
		for name, m := range map[string]*scenescatter.NavMeshData{"plain": nm, "with areas": tagged} {
			if math.Abs(m.TotalArea-c.area) > 0.3 {
				t.Errorf("kind %d, %s: %g m^2 of floor, want %g", c.kind, name, m.TotalArea, c.area)
			}
			for _, p := range m.Polys {
				if p.Centroid[1] < -0.5 || p.Normal[0] == 0 {
					t.Errorf("kind %d, %s: floor at %v", c.kind, name, p.Centroid)
				}
			}
			under := false
			for _, loop := range m.Excluded {
				under = under || slices.ContainsFunc(loop, func(v [3]float64) bool { return v[1] < -0.9 })
			}
			if !under {
				t.Errorf("kind %d, %s: the bed left out is not in Excluded: %v", c.kind, name, m.Excluded)
			}
		}
	}

	plain, err := BuildNavMeshTriangles(beach, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	solid, err := BuildNavMeshGround(beach, nil, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plain, solid) {
		t.Error("a level without liquids changes")
	}
}
