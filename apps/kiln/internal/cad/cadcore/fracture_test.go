package cadcore

import (
	"math"
	"testing"
)

func TestFractureCubeConservationAndMaterials(t *testing.T) {
	box, err := Box(2, 2, 2)
	if err != nil {
		t.Fatalf("Box: %v", err)
	}

	res, err := Fracture(box, FractureOptions{
		Pieces: 8,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("Fracture: %v", err)
	}
	if len(res.Shards) != 8 {
		t.Fatalf("got %d shards, want 8", len(res.Shards))
	}
	if math.Abs(res.InputVolume-8.0) > 1e-5 {
		t.Errorf("InputVolume = %v, want 8", res.InputVolume)
	}
	if math.Abs(res.TotalVolume-res.InputVolume) > 1e-4 {
		t.Errorf("TotalVolume = %v, want %v (volume conservation)", res.TotalVolume, res.InputVolume)
	}

	var weightedCOM Vec3
	for i, sh := range res.Shards {
		if !sh.Watertight {
			t.Errorf("shard %d (%s) is not watertight", i, sh.Name)
		}
		if sh.Volume <= 0 {
			t.Errorf("shard %d (%s) volume = %v, want > 0", i, sh.Name, sh.Volume)
		}
		// Local mesh origin must be at its own center of mass (0, 0, 0).
		localCOM, localVol := meshCenterOfMass(sh.Mesh)
		if localCOM.Len() > 1e-6 {
			t.Errorf("shard %d (%s) local COM = %v, want ~(0,0,0)", i, sh.Name, localCOM)
		}
		if math.Abs(localVol-sh.Volume) > 1e-6 {
			t.Errorf("shard %d (%s) localVol = %v, want %v", i, sh.Name, localVol, sh.Volume)
		}
		// Position equals CenterOfMass when Explode == 0.
		if sh.Position.Sub(sh.CenterOfMass).Len() > 1e-9 {
			t.Errorf("shard %d Position=%v != CenterOfMass=%v", i, sh.Position, sh.CenterOfMass)
		}
		weightedCOM = weightedCOM.Add(sh.CenterOfMass.Scale(sh.Volume))

		// Verify interior cut faces are tagged with FractureInnerMaterialName.
		hasInner := false
		hasOuter := false
		for _, f := range sh.Mesh.Faces {
			if f.Material == FractureInnerMaterialName {
				hasInner = true
			} else {
				hasOuter = true
			}
		}
		if !hasInner {
			t.Errorf("shard %d (%s) has no interior cut faces tagged %q", i, sh.Name, FractureInnerMaterialName)
		}
		if !hasOuter {
			t.Errorf("shard %d (%s) has no exterior faces", i, sh.Name)
		}
	}
	weightedCOM = weightedCOM.Scale(1.0 / res.TotalVolume)
	if weightedCOM.Len() > 1e-4 {
		t.Errorf("reconstructed COM = %v, want ~(0,0,0)", weightedCOM)
	}
}

func TestFractureDeterminism(t *testing.T) {
	box, err := Box(1.5, 1.5, 1.5)
	if err != nil {
		t.Fatalf("Box: %v", err)
	}
	opts := FractureOptions{Pieces: 6, Seed: 12345}
	r1, err := Fracture(box, opts)
	if err != nil {
		t.Fatalf("Fracture 1: %v", err)
	}
	r2, err := Fracture(box, opts)
	if err != nil {
		t.Fatalf("Fracture 2: %v", err)
	}
	if len(r1.Shards) != len(r2.Shards) {
		t.Fatalf("shard count mismatch: %d vs %d", len(r1.Shards), len(r2.Shards))
	}
	for i := range r1.Shards {
		if r1.Shards[i].Volume != r2.Shards[i].Volume ||
			r1.Shards[i].CenterOfMass != r2.Shards[i].CenterOfMass ||
			r1.Shards[i].Triangles != r2.Shards[i].Triangles {
			t.Errorf("shard %d non-deterministic: %+v vs %+v", i, r1.Shards[i], r2.Shards[i])
		}
	}
}

func TestFractureImpactBias(t *testing.T) {
	box, err := Box(2, 2, 2)
	if err != nil {
		t.Fatalf("Box: %v", err)
	}
	impact := Vec3{X: 0.95, Y: 0.95, Z: 0.95}
	res, err := Fracture(box, FractureOptions{
		Pieces:     16,
		Seed:       7,
		Impact:     &impact,
		ImpactBias: 0.85,
	})
	if err != nil {
		t.Fatalf("Fracture with impact: %v", err)
	}
	if len(res.Shards) < 10 {
		t.Fatalf("expected >= 10 shards, got %d", len(res.Shards))
	}
	// Shards closer to impact should be denser (more shards in the +X,+Y,+Z octant).
	nearCount := 0
	for _, sh := range res.Shards {
		if sh.CenterOfMass.Sub(impact).Len() < 1.2 {
			nearCount++
		}
	}
	if nearCount < len(res.Shards)/2 {
		t.Errorf("expected at least half of shards near impact, got %d/%d", nearCount, len(res.Shards))
	}
}

func TestFractureMarginAndExplode(t *testing.T) {
	box, err := Box(2, 2, 2)
	if err != nil {
		t.Fatalf("Box: %v", err)
	}
	res, err := Fracture(box, FractureOptions{
		Pieces:  6,
		Seed:    99,
		Margin:  0.04,
		Explode: 0.25,
	})
	if err != nil {
		t.Fatalf("Fracture margin+explode: %v", err)
	}
	if res.TotalVolume >= res.InputVolume {
		t.Errorf("expected TotalVolume (%v) < InputVolume (%v) with margin > 0", res.TotalVolume, res.InputVolume)
	}
	if res.TotalVolume < res.InputVolume*0.7 {
		t.Errorf("margin removed too much volume: %v vs %v", res.TotalVolume, res.InputVolume)
	}
	for i, sh := range res.Shards {
		if !sh.Watertight {
			t.Errorf("shard %d not watertight", i)
		}
		shift := sh.Position.Sub(sh.CenterOfMass).Len()
		if math.Abs(shift-0.25) > 1e-6 {
			t.Errorf("shard %d explode shift = %v, want 0.25", i, shift)
		}
	}
}

func TestFractureConcaveMesh(t *testing.T) {
	// Build a concave hollow crate: 2x2x2 outer box minus 1.2x1.2x2.4 through-hole.
	outer, err := Box(2, 2, 2)
	if err != nil {
		t.Fatalf("outer Box: %v", err)
	}
	hole, err := Box(1.2, 1.2, 2.4)
	if err != nil {
		t.Fatalf("hole Box: %v", err)
	}
	concave, err := Boolean(outer, hole, BoolSubtract)
	if err != nil {
		t.Fatalf("Boolean subtract: %v", err)
	}
	wantVol := 8.0 - 1.2*1.2*2.0 // 5.12

	res, err := Fracture(concave, FractureOptions{
		Pieces: 8,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("Fracture concave: %v", err)
	}
	if len(res.Shards) < 6 {
		t.Fatalf("expected >= 6 shards, got %d", len(res.Shards))
	}
	if math.Abs(res.TotalVolume-wantVol) > 1e-3 {
		t.Errorf("concave TotalVolume = %v, want %v", res.TotalVolume, wantVol)
	}
	for i, sh := range res.Shards {
		if !sh.Watertight {
			t.Errorf("concave shard %d not watertight", i)
		}
		topo := sh.Mesh.CheckTopology()
		if topo.Shells != 1 {
			t.Errorf("concave shard %d has %d shells, want 1", i, topo.Shells)
		}
	}
}

func TestFractureSinglePieceAndErrors(t *testing.T) {
	box, err := Box(1, 1, 1)
	if err != nil {
		t.Fatalf("Box: %v", err)
	}
	res, err := Fracture(box, FractureOptions{Pieces: 1})
	if err != nil {
		t.Fatalf("Fracture 1 piece: %v", err)
	}
	if len(res.Shards) != 1 || math.Abs(res.TotalVolume-1.0) > 1e-6 {
		t.Fatalf("unexpected 1-piece result: %+v", res)
	}

	if _, err := Fracture(nil, FractureOptions{Pieces: 4}); err == nil {
		t.Error("expected error for nil mesh")
	}
	if _, err := Fracture(box, FractureOptions{Pieces: -1}); err == nil {
		t.Error("expected error for negative pieces")
	}
	if _, err := Fracture(box, FractureOptions{Pieces: 4, Margin: -0.1}); err == nil {
		t.Error("expected error for negative margin")
	}
	if _, err := Fracture(box, FractureOptions{Pieces: 4, ImpactBias: 1.5}); err == nil {
		t.Error("expected error for impact bias > 1")
	}
}
