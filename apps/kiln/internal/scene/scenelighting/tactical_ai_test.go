package scenelighting

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// appendBoxTris appends an axis-aligned closed box [lo, hi] with outward CCW triangles.
func appendBoxTris(dst [][3][3]float64, lo, hi [3]float64) [][3][3]float64 {
	x0, y0, z0 := lo[0], lo[1], lo[2]
	x1, y1, z1 := hi[0], hi[1], hi[2]
	quad := func(a, b, c, d [3]float64) {
		dst = append(dst, [3][3]float64{a, b, c}, [3][3]float64{a, c, d})
	}
	// +Y top
	quad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0})
	// -Y bottom
	quad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
	// +X right
	quad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1})
	// -X left
	quad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
	// +Z front
	quad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	// -Z back
	quad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0})
	return dst
}

// buildTacticalTestArena constructs a multi-feature combat arena:
// - West room: x=[0,8], z=[0,8], floor top at y=0
// - East room: x=[9,17], z=[0,8], floor top at y=0
// - Partition wall at x=[8,9] with a 2m wide doorway at z=[3,5] (choke point)
// - Waist-high crate in west room: x=[3,5], z=[3,5], y=[0,1.0] (low-cover)
// - Tall cover wall in east room: x=[12,13], z=[2.5,5.5], y=[0,2.5] (high-cover)
// - Elevated balcony overlooking west room: x=[0,3], z=[0,8], floor top at y=3.0 (vantage)
func buildTacticalTestArena() [][3][3]float64 {
	var tris [][3][3]float64
	// Main floor slab: x=[0,17], y=[-0.5,0], z=[0,8]
	tris = appendBoxTris(tris, [3]float64{0, -0.5, 0}, [3]float64{17, 0, 8})
	// Partition wall north and south jambs at x=[8,9], leaving doorway z=[3,5]
	tris = appendBoxTris(tris, [3]float64{8, 0, 0}, [3]float64{9, 3.0, 3.0})
	tris = appendBoxTris(tris, [3]float64{8, 0, 5.0}, [3]float64{9, 3.0, 8.0})
	// Waist-high crate in west room: height 1.0m -> low-cover
	tris = appendBoxTris(tris, [3]float64{3.0, 0, 3.0}, [3]float64{5.0, 1.0, 5.0})
	// Tall freestanding cover wall in east room: height 2.5m -> high-cover
	tris = appendBoxTris(tris, [3]float64{12.0, 0, 2.5}, [3]float64{13.0, 2.5, 5.5})
	// Elevated balcony on far west edge: y=[2.7,3.0], overlooking the arena
	tris = appendBoxTris(tris, [3]float64{0.0, 2.7, 0.0}, [3]float64{2.5, 3.0, 8.0})
	return tris
}

func TestAnalyzeTacticalAIArenaFeatures(t *testing.T) {
	tris := buildTacticalTestArena()
	opts := DefaultTacticalAIOptions()
	opts.CellSize = 0.5
	opts.WaypointSpacing = 2.5

	data, err := AnalyzeTacticalAITriangles(tris, opts)
	if err != nil {
		t.Fatalf("AnalyzeTacticalAITriangles: %v", err)
	}

	if data.Stats.WalkableCells == 0 {
		t.Fatalf("expected walkable cells > 0")
	}

	// 1. Verify both low-cover (crate) and high-cover (wall) are detected with valid normals and peeks.
	var lowCovers, highCovers []CoverPoint
	hasPeek := false
	for _, cp := range data.CoverPoints {
		nLen := math.Sqrt(scenecore3.Dot3(cp.CoverNormal, cp.CoverNormal))
		if math.Abs(nLen-1.0) > 1e-2 {
			t.Errorf("cover %d normal not unit length: %v (len=%v)", cp.ID, cp.CoverNormal, nLen)
		}
		if cp.PeekLeft || cp.PeekRight {
			hasPeek = true
		}
		switch cp.Type {
		case CoverTypeLow:
			if cp.Height < LowCoverMinHeight-1e-3 || cp.Height > LowCoverMaxHeight+1e-3 {
				t.Errorf("low-cover %d height %v out of [%.2f, %.2f]", cp.ID, cp.Height, LowCoverMinHeight, LowCoverMaxHeight)
			}
			lowCovers = append(lowCovers, cp)
		case CoverTypeHigh:
			if cp.Height <= LowCoverMaxHeight-1e-3 {
				t.Errorf("high-cover %d height %v <= %.2f", cp.ID, cp.Height, LowCoverMaxHeight)
			}
			highCovers = append(highCovers, cp)
		default:
			t.Errorf("unexpected cover type %q", cp.Type)
		}
	}
	if len(lowCovers) == 0 {
		t.Errorf("expected low-cover points around waist-high crate, got 0")
	}
	if len(highCovers) == 0 {
		t.Errorf("expected high-cover points around tall walls, got 0")
	}
	if !hasPeek {
		t.Errorf("expected at least one cover point with corner peekLeft or peekRight")
	}

	// Verify at least one low-cover point is directly adjacent to the crate [3..5] x [3..5].
	crateCoverFound := false
	for _, cp := range lowCovers {
		if cp.Position[0] >= 2.0 && cp.Position[0] <= 6.0 && cp.Position[2] >= 2.0 && cp.Position[2] <= 6.0 && math.Abs(cp.Position[1]) < 0.1 {
			crateCoverFound = true
			// Normal should point roughly toward the crate center (4, 0, 4).
			toCrate := [3]float64{4.0 - cp.Position[0], 0, 4.0 - cp.Position[2]}
			if scenecore3.Dot3(cp.CoverNormal, toCrate) <= 0 {
				t.Errorf("crate cover normal %v does not face into crate from %v", cp.CoverNormal, cp.Position)
			}
		}
	}
	if !crateCoverFound {
		t.Errorf("expected low-cover adjacent to crate [3..5]x[3..5], got %+v", lowCovers)
	}

	// 2. Verify vantage points on the elevated balcony at y=3.0.
	if len(data.VantagePoints) == 0 {
		t.Fatalf("expected vantage points on elevated balcony, got 0")
	}
	balconyVantage := false
	for _, vp := range data.VantagePoints {
		if math.Abs(vp.Position[1]-3.0) < 0.1 && vp.ElevationAdvantage >= 2.5 && vp.VisibleWalkablePercent >= 15.0 {
			balconyVantage = true
			break
		}
	}
	if !balconyVantage {
		t.Errorf("expected elevated balcony vantage point at y≈3.0, got %+v", data.VantagePoints)
	}

	// 3. Verify doorway choke point around x=[8..9], z=[3..5].
	if len(data.ChokePoints) == 0 {
		t.Fatalf("expected doorway choke point, got 0")
	}
	doorChoke := false
	for _, ch := range data.ChokePoints {
		if ch.Position[0] >= 7.5 && ch.Position[0] <= 9.5 && ch.Position[2] >= 2.5 && ch.Position[2] <= 5.5 {
			doorChoke = true
			if math.Abs(ch.Direction[0]) < 0.9 {
				t.Errorf("expected doorway choke passage along X, got direction %v", ch.Direction)
			}
			if ch.Width < 1.0 || ch.Width > 3.0 {
				t.Errorf("expected doorway choke width ~2.0m, got %v", ch.Width)
			}
		}
	}
	if !doorChoke {
		t.Errorf("expected choke point in doorway x=[8..9], z=[3..5], got %+v", data.ChokePoints)
	}

	// 4. Verify connected patrol graph and at least one closed guard patrol loop.
	if len(data.Waypoints) < 4 {
		t.Fatalf("expected >= 4 patrol waypoints, got %d", len(data.Waypoints))
	}
	if len(data.PatrolEdges) < 4 {
		t.Fatalf("expected >= 4 patrol edges, got %d", len(data.PatrolEdges))
	}
	if len(data.PatrolRoutes) == 0 {
		t.Fatalf("expected at least one patrol route, got 0")
	}
	closedLoops := 0
	for _, r := range data.PatrolRoutes {
		if r.Closed {
			closedLoops++
			if len(r.Waypoints) < 4 {
				t.Errorf("closed patrol route %d has too few waypoints: %v", r.ID, r.Waypoints)
			}
			if r.Waypoints[0] != r.Waypoints[len(r.Waypoints)-1] {
				t.Errorf("closed patrol route %d does not return to start: %v", r.ID, r.Waypoints)
			}
			if r.TotalLength <= 0 {
				t.Errorf("closed patrol route %d has non-positive length %v", r.ID, r.TotalLength)
			}
		}
	}
	if closedLoops == 0 {
		t.Errorf("expected at least one closed cyclic patrol loop, got routes: %+v", data.PatrolRoutes)
	}

	// 5. Verify debug GLB generation produces a valid GLB with all 5 color-coded material layers.
	dbgScene, err := BuildTacticalDebugScene(data)
	if err != nil {
		t.Fatalf("BuildTacticalDebugScene: %v", err)
	}
	if len(dbgScene.MaterialNames) != 5 {
		t.Errorf("expected 5 color-coded debug materials (low, high, vantage, choke, patrol), got %d: %v", len(dbgScene.MaterialNames), dbgScene.MaterialNames)
	}
	glbBytes, err := EncodeTacticalDebugGLB(data)
	if err != nil {
		t.Fatalf("EncodeTacticalDebugGLB: %v", err)
	}
	if len(glbBytes) < 12 || string(glbBytes[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(glbBytes))
	}
}

func TestAnalyzeTacticalAIDeterminism(t *testing.T) {
	tris := buildTacticalTestArena()
	opts := DefaultTacticalAIOptions()

	a, err := AnalyzeTacticalAITriangles(tris, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b, err := AnalyzeTacticalAITriangles(tris, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}

	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("marshal a: %v", err)
	}
	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("marshal b: %v", err)
	}
	if !bytes.Equal(ja, jb) {
		t.Fatalf("AnalyzeTacticalAITriangles output is not deterministic across identical runs")
	}
}
