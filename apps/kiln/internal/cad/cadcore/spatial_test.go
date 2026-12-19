package cadcore

import (
	"math"
	"testing"
)

func TestQueryPairBoxesAtKnownGap(t *testing.T) {
	a, _ := Box(1, 1, 1)
	b, _ := Box(1, 1, 1)
	b.Translate(Vec3{1.25, 0.2, 0})
	q := QueryPair(NewSpatialMesh(a), NewSpatialMesh(b), 1e-4, 0.5)
	if q.State != ContactNearGap || math.Abs(q.Clearance-0.25) > 1e-12 {
		t.Fatalf("pair = %+v, want NEAR_GAP at 0.25", q)
	}
	if math.Abs(q.PointA.X-0.5) > 1e-12 || math.Abs(q.PointB.X-0.75) > 1e-12 || math.Abs(q.PointA.Y-q.PointB.Y) > 1e-12 || math.Abs(q.PointA.Z-q.PointB.Z) > 1e-12 {
		t.Fatalf("nearest points %+v and %+v, want x=0.5 and x=0.75 facing each other", q.PointA, q.PointB)
	}
	if q = QueryPair(NewSpatialMesh(a), NewSpatialMesh(b), 1e-4, 0.1); q.State != ContactDisjoint || math.Abs(q.Clearance-0.25) > 1e-12 {
		t.Fatalf("pair = %+v, want DISJOINT at 0.25 beyond a 0.1 near gap", q)
	}
}

func TestQueryPairContainmentAndPenetration(t *testing.T) {
	outer, _ := Box(2, 2, 2)
	inner, _ := Box(0.5, 0.5, 0.5)
	if !NewSpatialMesh(outer).Closed() {
		t.Fatal("box is not closed")
	}
	// A box wholly inside another shares no surface point with it, yet their volumes overlap.
	q := QueryPair(NewSpatialMesh(outer), NewSpatialMesh(inner), 1e-4, 2e-3)
	if q.State != ContactIntersecting || q.Clearance != 0 {
		t.Fatalf("contained pair = %+v, want INTERSECTING", q)
	}
	if math.Abs(q.Penetration-0.75) > 1e-9 {
		t.Fatalf("contained penetration = %g, want 0.75 (inner corner to the outer face)", q.Penetration)
	}

	// A 1 x 0.6 x 0.6 bar pushed 0.2 into a unit box: its four inner corners lie 0.2 inside it.
	a, _ := Box(1, 1, 1)
	b, _ := Box(1, 0.6, 0.6)
	b.Translate(Vec3{0.8, 0, 0})
	q = QueryPair(NewSpatialMesh(a), NewSpatialMesh(b), 1e-4, 2e-3)
	if q.State != ContactIntersecting || math.Abs(q.Penetration-0.2) > 1e-9 {
		t.Fatalf("overlapping pair = %+v, want INTERSECTING with penetration 0.2", q)
	}
	if q.PointA != q.PointB {
		t.Fatalf("crossing points %+v and %+v differ", q.PointA, q.PointB)
	}
}

func TestWallThicknessOfKnownTube(t *testing.T) {
	// A pipe with outer radius 1 and inner 0.8 has a 0.2 wall; its 64-sided polygon wall is 0.2*cos(pi/64) thick across the flats.
	pipe, _ := Pipe(1, 0.8, 4, 64)
	r := NewSpatialMesh(pipe).WallThickness(0.25)
	flat := 0.2 * math.Cos(math.Pi/64)
	if math.Abs(r.Min-flat) > 1e-3 || math.Abs(r.P05-flat) > 1e-3 {
		t.Fatalf("pipe wall = %+v, want min and p05 ~%g", r, flat)
	}
	if r.Samples == 0 || r.Thin == 0 || r.Thin > r.Samples {
		t.Fatalf("pipe samples %d, thin %d", r.Samples, r.Thin)
	}
	if again := NewSpatialMesh(pipe).WallThickness(0.25); again != r {
		t.Fatalf("wall thickness not deterministic: %+v then %+v", r, again)
	}
}
