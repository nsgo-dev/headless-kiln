package authormeshdecimate

import (
	"bytes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestVikingAllKinds(t *testing.T) {
	kinds := VikingKinds()
	if len(kinds) != 8 {
		t.Fatalf("VikingKinds() len=%d, want 8", len(kinds))
	}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			built, rep, err := BuildVikingKit(VikingOptions{Kind: kind, Seed: 7})
			if err != nil {
				t.Fatalf("BuildVikingKit(%s): %v", kind, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("empty built scene for %s", kind)
			}
			if rep.Kind != kind {
				t.Errorf("report.Kind=%q, want %q", rep.Kind, kind)
			}
			if rep.Vertices < 60 || rep.Triangles < 30 {
				t.Errorf("unexpectedly small mesh for %s: verts=%d tris=%d", kind, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 3 {
				t.Errorf("expected at least 3 PBR materials for %s, got %v", kind, rep.Materials)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Errorf("%s missing UVs (%v) or tangents (%v)", kind, rep.HasUVs, rep.HasTangents)
			}
			if math.Abs(rep.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s not grounded at y=0: minY=%v", kind, rep.Bounds.Min[1])
			}
			if rep.Width <= 0 || rep.Depth <= 0 || rep.Height <= 0 {
				t.Errorf("%s invalid dimensions: %.3fx%.3fx%.3f", kind, rep.Width, rep.Depth, rep.Height)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Normals) != len(m.Positions) {
						t.Fatalf("%s part %s normal count mismatch", kind, p.Material.Name)
					}
					if len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s UV count mismatch", kind, p.Material.Name)
					}
					if len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s tangent count mismatch", kind, p.Material.Name)
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal[%d] not unit length: %v", kind, p.Material.Name, i, l)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index out of range: %d >= %d", kind, p.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestVikingDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := VikingOptions{Kind: VikingLonghouseHall, Seed: 42}

	repA, err := WriteVikingGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteVikingGLB A: %v", err)
	}
	repB, err := WriteVikingGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteVikingGLB B: %v", err)
	}
	if repA.Bytes <= 12 || repA.Bytes != repB.Bytes {
		t.Fatalf("unexpected GLB byte counts: A=%d B=%d", repA.Bytes, repB.Bytes)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("WriteVikingGLB not deterministic for identical seed/options")
	}
	if string(dataA[:4]) != "glTF" {
		t.Fatalf("invalid GLB magic header: %q", string(dataA[:4]))
	}
	// Verify longhouse-hall combines rich multi-material slots including glowing hearth embers.
	if len(repA.Materials) < 7 {
		t.Errorf("expected longhouse-hall to use at least 7 materials, got %v", repA.Materials)
	}
}

func TestVikingDimensionOverrides(t *testing.T) {
	_, defRep, err := BuildVikingKit(VikingOptions{Kind: VikingRunestone, Seed: 3})
	if err != nil {
		t.Fatalf("default BuildVikingKit: %v", err)
	}
	_, scaledRep, err := BuildVikingKit(VikingOptions{
		Kind:   VikingRunestone,
		Width:  3.4,
		Depth:  2.4,
		Height: 6.4,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("scaled BuildVikingKit: %v", err)
	}
	if math.Abs(scaledRep.Height/defRep.Height-2.0) > 1e-2 {
		t.Errorf("height scaling mismatch: def=%.3f scaled=%.3f", defRep.Height, scaledRep.Height)
	}
	if math.Abs(scaledRep.Width/defRep.Width-2.0) > 1e-2 {
		t.Errorf("width scaling mismatch: def=%.3f scaled=%.3f", defRep.Width, scaledRep.Width)
	}
	if math.Abs(scaledRep.Depth/defRep.Depth-2.0) > 1e-2 {
		t.Errorf("depth scaling mismatch: def=%.3f scaled=%.3f", defRep.Depth, scaledRep.Depth)
	}
}

func TestVikingInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		opts VikingOptions
	}{
		{"unknown kind", VikingOptions{Kind: "plasma-cannon"}},
		{"negative width", VikingOptions{Kind: VikingDragonProw, Width: -1}},
		{"negative depth", VikingOptions{Kind: VikingMeadTable, Depth: -0.5}},
		{"negative height", VikingOptions{Kind: VikingWarBanner, Height: -2}},
		{"NaN width", VikingOptions{Kind: VikingHearthPit, Width: math.NaN()}},
		{"Inf height", VikingOptions{Kind: VikingTimberGate, Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildVikingKit(tc.opts); err == nil {
				t.Errorf("BuildVikingKit(%+v) succeeded, want error", tc.opts)
			}
		})
	}
	if _, err := WriteVikingGLB("", VikingOptions{Kind: VikingDragonProw}); err == nil {
		t.Errorf("WriteVikingGLB empty path succeeded, want error")
	}
}

func TestVikingExportGLBValid(t *testing.T) {
	built, _, err := BuildVikingKit(VikingOptions{Kind: VikingShieldRack, Seed: 11})
	if err != nil {
		t.Fatalf("BuildVikingKit: %v", err)
	}
	glb, rep, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if len(glb) < 12 || rep.Meshes == 0 {
		t.Fatalf("unexpected GLB export: len=%d meshes=%d", len(glb), rep.Meshes)
	}
}

// TestVikingHallPillarRows holds the hall to four rows of pillars, evenly spaced from the dais to the entrance, each under a tie beam.
func TestVikingHallPillarRows(t *testing.T) {
	const w, d, h = 14.0, 18.0, 5.8
	var bs vkngBuilderSet
	vkngBuildLonghouseHall(&bs, w, d, h, vkngNewRNG(7))
	end, top := float32(-(w*0.5*0.68 + 0.30)), float32(h*0.68+0.14) // the upper left corners of a tie beam
	sides := map[float32]bool{}
	for _, p := range bs.tarredOak.pos {
		if math.Abs(float64(p.X-end)) < 1e-4 && math.Abs(float64(p.Y-top)) < 1e-4 {
			sides[p.Z] = true
		}
	}
	if len(sides) != 8 {
		t.Fatalf("tie beams have %d sides, want the 8 of 4 rows: %v", len(sides), sides)
	}
	for i := range 4 {
		z := d * 0.5 * (-0.62 + 0.40*float64(i))
		found := false
		for s := range sides {
			found = found || math.Abs(float64(s)-(z+0.14)) < 1e-4
		}
		if !found {
			t.Errorf("no tie beam over row %d at z %.2f: %v", i, z, sides)
		}
	}
}
