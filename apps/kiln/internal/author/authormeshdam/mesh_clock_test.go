package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshClockAllStylesAndRoundTrip(t *testing.T) {
	cases := []struct {
		style          string
		expectedHeight float64
		expectedLit    bool
	}{
		{style: "grandfather", expectedHeight: 2.15, expectedLit: false},
		{style: "street", expectedHeight: 3.2, expectedLit: true},
		{style: "wall", expectedHeight: 0.42, expectedLit: false},
		{style: "mantel", expectedHeight: 0.28, expectedLit: false},
		{style: "alarm", expectedHeight: 0.16, expectedLit: false},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshClockOptions()
			opts.Style = tc.style
			built, rep, err := BuildMeshClock(opts)
			if err != nil {
				t.Fatalf("BuildMeshClock(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Submeshes != 3 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 3 {
				t.Fatalf("expected 3 submeshes, got report=%d parts=%d", rep.Submeshes, len(built.Drawables[0].Parts))
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Lit != tc.expectedLit {
				t.Fatalf("lit = %v, want %v", rep.Lit, tc.expectedLit)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("not grounded at Y=0: boundsMin=%v", rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-tc.expectedHeight) > 1e-3 {
				t.Fatalf("height = %v, want %v (boundsMax=%v)", rep.BoundsMax[1], tc.expectedHeight, rep.BoundsMax)
			}

			// Verify unit outward normals, valid UVs, and in-bounds indices for every part.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("part %d: degenerate mesh pos=%d idx=%d", pi, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %d: attribute length mismatch pos=%d nrm=%d uv=%d", pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("part %d vert %d: non-unit normal %v (len=%v)", pi, vi, n, l)
					}
				}
				for vi, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
						math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("part %d vert %d: invalid UV %v", pi, vi, uv)
					}
				}
				for ii, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %d index %d out of range: %d >= %d", pi, ii, idx, len(m.Positions))
					}
				}
			}

			// Round-trip through GLB export and gltf.Load.
			outPath := filepath.Join(dir, tc.style+".glb")
			wrep, err := WriteMeshClockGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshClockGLB(%s): %v", tc.style, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("output = %q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.style, err)
			}
			if len(g.Materials) != 3 {
				t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
			}
		})
	}
}

func TestMeshClockHandRotationGeometry(t *testing.T) {
	optsA := DefaultMeshClockOptions()
	optsA.Style = "wall"
	optsA.Hour = 10
	optsA.Minute = 10

	optsB := DefaultMeshClockOptions()
	optsB.Style = "wall"
	optsB.Hour = 3
	optsB.Minute = 45

	builtA, repA, err := BuildMeshClock(optsA)
	if err != nil {
		t.Fatalf("BuildMeshClock A: %v", err)
	}
	builtB, repB, err := BuildMeshClock(optsB)
	if err != nil {
		t.Fatalf("BuildMeshClock B: %v", err)
	}

	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("expected identical topology for different times, got A=(%d,%d) B=(%d,%d)",
			repA.Vertices, repA.Triangles, repB.Vertices, repB.Triangles)
	}

	// Submesh 2 (index 2) is the brass hand/hardware mesh; vertices must move when time changes.
	handsA := builtA.Drawables[0].Parts[2].Mesh.Positions
	handsB := builtB.Drawables[0].Parts[2].Mesh.Positions
	maxDiff := 0.0
	for i := range handsA {
		dx := float64(handsA[i].X - handsB[i].X)
		dy := float64(handsA[i].Y - handsB[i].Y)
		dz := float64(handsA[i].Z - handsB[i].Z)
		d := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff < 0.02 {
		t.Fatalf("expected significant hand vertex displacement between 10:10 and 3:45, maxDiff=%v", maxDiff)
	}
}

func TestMeshClockLitToggle(t *testing.T) {
	// Unlit grandfather by default.
	optsUnlit := DefaultMeshClockOptions()
	optsUnlit.Style = "grandfather"
	bUnlit, rUnlit, err := BuildMeshClock(optsUnlit)
	if err != nil {
		t.Fatalf("BuildMeshClock unlit: %v", err)
	}
	if rUnlit.Lit {
		t.Fatalf("expected grandfather default lit=false")
	}
	eUnlit := bUnlit.Drawables[0].Parts[1].Material.Emissive
	if eUnlit.X != 0 || eUnlit.Y != 0 || eUnlit.Z != 0 {
		t.Fatalf("expected zero emissive when unlit, got %v", eUnlit)
	}

	// Lit grandfather when -lit is enabled.
	optsLit := DefaultMeshClockOptions()
	optsLit.Style = "grandfather"
	optsLit.Lit = true
	optsLit.LitSet = true
	bLit, rLit, err := BuildMeshClock(optsLit)
	if err != nil {
		t.Fatalf("BuildMeshClock lit: %v", err)
	}
	if !rLit.Lit {
		t.Fatalf("expected lit=true")
	}
	eLit := bLit.Drawables[0].Parts[1].Material.Emissive
	if eLit.X <= 0 || eLit.Y <= 0 || eLit.Z <= 0 {
		t.Fatalf("expected positive emissive when lit, got %v", eLit)
	}

	// Street clock defaults to lit=true, but explicit Lit=false, LitSet=true turns it off.
	optsStreetOff := DefaultMeshClockOptions()
	optsStreetOff.Style = "street"
	optsStreetOff.Lit = false
	optsStreetOff.LitSet = true
	bStreetOff, rStreetOff, err := BuildMeshClock(optsStreetOff)
	if err != nil {
		t.Fatalf("BuildMeshClock street unlit: %v", err)
	}
	if rStreetOff.Lit {
		t.Fatalf("expected street explicit lit=false")
	}
	eOff := bStreetOff.Drawables[0].Parts[1].Material.Emissive
	if eOff.X != 0 || eOff.Y != 0 || eOff.Z != 0 {
		t.Fatalf("expected zero emissive for unlit street clock, got %v", eOff)
	}
}

func TestMeshClockDeterminismAndHeightOverride(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshClockOptions()
	opts.Style = "mantel"
	opts.Hour = 6
	opts.Minute = 30
	opts.Height = 0.55

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	rep1, err := WriteMeshClockGLB(p1, opts)
	if err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshClockGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	if math.Abs(rep1.BoundsMax[1]-0.55) > 1e-3 {
		t.Fatalf("height override failed: maxY=%v, want 0.55", rep1.BoundsMax[1])
	}

	raw1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	raw2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(raw1), len(raw2))
	}
}

func TestMeshClockValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshClockOptions)
	}{
		{name: "bad style", mod: func(o *MeshClockOptions) { o.Style = "cuckoo" }},
		{name: "hour negative", mod: func(o *MeshClockOptions) { o.Hour = -1 }},
		{name: "hour over 12", mod: func(o *MeshClockOptions) { o.Hour = 13 }},
		{name: "hour NaN", mod: func(o *MeshClockOptions) { o.Hour = math.NaN() }},
		{name: "minute negative", mod: func(o *MeshClockOptions) { o.Minute = -0.1 }},
		{name: "minute over 60", mod: func(o *MeshClockOptions) { o.Minute = 61 }},
		{name: "height negative", mod: func(o *MeshClockOptions) { o.Height = -0.5 }},
		{name: "height Inf", mod: func(o *MeshClockOptions) { o.Height = math.Inf(1) }},
		{name: "bad case color", mod: func(o *MeshClockOptions) { o.CaseColor = "brown" }},
		{name: "bad dial color", mod: func(o *MeshClockOptions) { o.DialColor = "#fff" }},
		{name: "bad hand color", mod: func(o *MeshClockOptions) { o.HandColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshClockOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshClock(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshClockGLB("", DefaultMeshClockOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
