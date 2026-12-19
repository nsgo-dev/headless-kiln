package scenelod

import (
	"math"
	"testing"
)

func TestSkinModifierInlineEdgesFlag(t *testing.T) {
	nodes, edges, err := ParseSkinEdgesFlag("0,0,0:0.18 -> 0,1,0:0.12; 0,1,0 -> -0.5,1.6,0:0.06,0.04 | 0,1,0 -- 0.5,1.6,0", 0.05)
	if err != nil {
		t.Fatalf("ParseSkinEdgesFlag: %v", err)
	}
	if len(nodes) != 4 {
		t.Fatalf("expected 4 welded nodes, got %d: %+v", len(nodes), nodes)
	}
	if len(edges) != 3 {
		t.Fatalf("expected 3 edges, got %d", len(edges))
	}
	// Shared junction (0,1,0) should keep radius 0.12.
	if math.Abs(nodes[1].Radius.Rx-0.12) > 1e-9 {
		t.Fatalf("expected junction radius 0.12, got %+v", nodes[1].Radius)
	}
	// Elliptical endpoint (-0.5,1.6,0) should have Rx=0.06, Ry=0.04.
	if math.Abs(nodes[2].Radius.Rx-0.06) > 1e-9 || math.Abs(nodes[2].Radius.Ry-0.04) > 1e-9 {
		t.Fatalf("expected elliptical radius [0.06, 0.04], got %+v", nodes[2].Radius)
	}
	// Default radius fallback on (0.5,1.6,0) should be 0.05.
	if math.Abs(nodes[3].Radius.Rx-0.05) > 1e-9 {
		t.Fatalf("expected default radius 0.05, got %+v", nodes[3].Radius)
	}
}
