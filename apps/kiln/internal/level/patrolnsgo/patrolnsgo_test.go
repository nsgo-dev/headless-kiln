package patrolnsgo

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/ai"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// box appends an axis-aligned box [lo, hi] with outward triangles.
func box(dst [][3][3]float64, lo, hi [3]float64) [][3][3]float64 {
	x0, y0, z0, x1, y1, z1 := lo[0], lo[1], lo[2], hi[0], hi[1], hi[2]
	quad := func(a, b, c, d [3]float64) { dst = append(dst, [3][3]float64{a, b, c}, [3][3]float64{a, c, d}) }
	quad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	quad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
	quad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	quad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	quad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	quad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	return dst
}

// arenaOptions are the tactical analysis settings of the arena: the defaults, with waypoints every 2.5 m.
func arenaOptions() scenelighting.TacticalAIOptions {
	opts := scenelighting.DefaultTacticalAIOptions()
	opts.WaypointSpacing = 2.5
	return opts
}

// arena is the tactical analysis of the arenaLevel.
func arena(t *testing.T) *scenelighting.TacticalAIData {
	t.Helper()
	_, d := arenaLevel(t)
	return d
}

// arenaLevel is two rooms joined by a doorway, with a waist-high crate in the west room, a tall wall in the east room and a balcony over the west room, and its tactical analysis.
func arenaLevel(t *testing.T) ([][3][3]float64, *scenelighting.TacticalAIData) {
	t.Helper()
	var tris [][3][3]float64
	tris = box(tris, [3]float64{0, -0.5, 0}, [3]float64{17, 0, 8})
	tris = box(tris, [3]float64{8, 0, 0}, [3]float64{9, 3, 3})
	tris = box(tris, [3]float64{8, 0, 5}, [3]float64{9, 3, 8})
	tris = box(tris, [3]float64{3, 0, 3}, [3]float64{5, 1, 5})
	tris = box(tris, [3]float64{12, 0, 2.5}, [3]float64{13, 2.5, 5.5})
	tris = box(tris, [3]float64{0, 2.7, 0}, [3]float64{2.5, 3, 8})
	d, err := scenelighting.AnalyzeTacticalAITriangles(tris, arenaOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.CoverPoints) == 0 || d.Stats.ClosedLoopCount == 0 {
		t.Fatalf("arena analysis = %+v", d.Stats)
	}
	return tris, d
}

func parse(t *testing.T, d *scenelighting.TacticalAIData) *sceneformat.SceneDoc {
	t.Helper()
	data, err := Encode(Scene("arena", d))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: "arena.patrol.scene.yaml", Components: Registry()})
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, data)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestCoverPointsReadBackAndAnswerThreatQueries(t *testing.T) {
	d := arena(t)
	doc := parse(t, d)
	cps, err := sceneformat.ExtractCoverPoints3D(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(cps) != len(d.CoverPoints) {
		t.Fatalf("%d cover points read back, kiln found %d", len(cps), len(d.CoverPoints))
	}
	var low, high, peek int
	for i, cp := range cps {
		k := d.CoverPoints[i]
		if math.Abs(float64(cp.Pos.X)-k.Position[0]) > 1e-4 || math.Abs(float64(cp.Pos.Y)-k.Position[2]) > 1e-4 || math.Abs(float64(cp.Elevation)-k.Position[1]) > 1e-4 {
			t.Errorf("cover %d at %v elevation %v, kiln's at %v", i, cp.Pos, cp.Elevation, k.Position)
		}
		if math.Abs(float64(cp.Facing.X)-k.CoverNormal[0]) > 1e-3 || math.Abs(float64(cp.Facing.Y)-k.CoverNormal[2]) > 1e-3 {
			t.Errorf("cover %d facing %v, kiln's normal %v", i, cp.Facing, k.CoverNormal)
		}
		switch {
		case k.Type == scenelighting.CoverTypeLow && cp.Height == ai.CoverHalf && cp.HasTag("cover.low"):
			low++
		case k.Type == scenelighting.CoverTypeHigh && cp.Height == ai.CoverFull && cp.HasTag("cover.high"):
			high++
		default:
			t.Errorf("cover %d is %v tagged %v, kiln's is %s", i, cp.Height, cp.Tags, k.Type)
		}
		if k.PeekLeft != cp.HasExactTag(TagPeekLeft) || k.PeekRight != cp.HasExactTag(TagPeekRight) {
			t.Errorf("cover %d tags %v, kiln's peeks %v %v", i, cp.Tags, k.PeekLeft, k.PeekRight)
		}
		if k.PeekLeft || k.PeekRight {
			peek++
		}
	}
	if low == 0 || high == 0 || peek == 0 {
		t.Errorf("%d low, %d high and %d peeking cover points", low, high, peek)
	}

	// Cover against a threat from each side is the cover facing it, by NSGo Game's own tactical query.
	for _, threat := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		q := ai.NewTacticalQuery([]ai.CandidateGenerator{&ai.CoverPointGenerator{Points: cps}},
			&ai.AngleTest{Mode: ai.AngleToDirection, ReferenceDir: math2d.V2(float32(threat[0]), float32(threat[1])), Purpose: ai.TestFilterOnly, Filter: ai.AtMost(math.Pi / 4)})
		var got, want []int
		for _, c := range q.Run(ai.TacticalContext{QuerierPos: math2d.V2(8, 4)}) {
			got = append(got, c.CoverIndex)
		}
		for i, k := range d.CoverPoints {
			if k.CoverNormal[0]*threat[0]+k.CoverNormal[2]*threat[1] >= math.Cos(math.Pi/4)-1e-3 {
				want = append(want, i)
			}
		}
		slices.Sort(got)
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("threat from %v: query found cover %v, kiln's facing it are %v", threat, got, want)
		}
	}
}

// TestGuardPatrolsItsLoop bakes the arena's navigation mesh as NavMesh writes it, loads it as a game does and lets each closed loop's guard patrol its path3d on its own, reaching every point in turn and its first point again.
func TestGuardPatrolsItsLoop(t *testing.T) {
	tris, d := arenaLevel(t)
	doc := parse(t, d)
	if doc.NavMesh != NavMeshFile("arena") {
		t.Fatalf("navMesh %q, want %q", doc.NavMesh, NavMeshFile("arena"))
	}
	data, _, err := NavMesh("arena", tris, nil, arenaOptions())
	if err != nil {
		t.Fatal(err)
	}
	f, err := navbake3d.ParseWith(data, doc.NavMesh)
	if err != nil {
		t.Fatal(err)
	}
	mesh, ok := f.Mesh(navarea.NSGoAgent)
	if !ok {
		t.Fatalf("no mesh for agent %q", navarea.NSGoAgent)
	}
	built, err := sceneformat.Build(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	built.NavMesh3D = mesh.NavMesh()
	walked := 0
	for _, r := range d.PatrolRoutes {
		if !r.Closed || len(r.Waypoints) < 3 {
			continue
		}
		var path *sceneformat.Path3DDoc
		for _, o := range doc.Layers[0].Objects {
			if o.ID == "patrol_"+strconv.Itoa(r.ID) {
				path = o.Path3D
			}
		}
		if path == nil || !path.Closed || len(path.Points) != len(r.Waypoints) {
			t.Fatalf("route %d path = %+v", r.ID, path)
		}
		guard := "patrol_" + strconv.Itoa(r.ID) + "_guard"
		// Each time the guard turns to its next point, it stands at the one it reached.
		var reached []int
		prev := -1
		for step := 0; step < 60*300 && len(reached) <= len(path.Points); step++ {
			built.Step(time.Second / 60)
			st, ok := built.PathAgentState(guard)
			if !ok || st.Follow != "patrol_"+strconv.Itoa(r.ID) || !st.Loop {
				t.Fatalf("route %d guard state %+v", r.ID, st)
			}
			if prev >= 0 && st.Waypoint != prev {
				o, p := built.Object(guard).Doc, path.Points[prev].P
				if math.Hypot(float64(o.X-p[0]), float64(o.PosZ-p[2])) > 0.6 {
					t.Fatalf("route %d guard turned at (%v, %v, %v), away from point %d at %v", r.ID, o.X, o.Y, o.PosZ, prev, p)
				}
				reached = append(reached, prev)
			}
			prev = st.Waypoint
		}
		// The guard starts at point 0, so the first it turns at is point 1, and it goes round to 1 again.
		want := make([]int, 0, len(path.Points)+1)
		for i := range path.Points {
			want = append(want, (i+1)%len(path.Points))
		}
		if want = append(want, 1); !slices.Equal(reached, want) {
			t.Fatalf("route %d guard reached points %v, want %v", r.ID, reached, want)
		}
		walked++
	}
	if walked == 0 {
		t.Fatalf("no closed loop to walk in %+v", d.PatrolRoutes)
	}
}

func TestCoverTagsVantageAndChoke(t *testing.T) {
	d := &scenelighting.TacticalAIData{
		CoverPoints:   []scenelighting.CoverPoint{{ID: 1, Type: scenelighting.CoverTypeLow, Position: [3]float64{1, 3, 1}, CoverNormal: [3]float64{1, 0, 0}, PeekLeft: true}},
		VantagePoints: []scenelighting.VantagePoint{{Position: [3]float64{2, 3, 2}}},
		ChokePoints:   []scenelighting.ChokePoint{{Position: [3]float64{1, 0, 2}, Width: 2}},
	}
	if got := coverTags(d.CoverPoints[0], d); got != "cover.low,peek.left,vantage" {
		t.Errorf("tags = %q, want vantage and no choke a floor below", got)
	}
	d.ChokePoints[0].Position[1] = 3
	if got := coverTags(d.CoverPoints[0], d); !strings.HasSuffix(got, ",choke") {
		t.Errorf("tags = %q, want choke", got)
	}
}
