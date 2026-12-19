package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBusAllStyles(t *testing.T) {
	styles := []struct {
		name       string
		wantLength float64
		minHeight  float64
		maxHeight  float64
	}{
		{name: "city", wantLength: 11.0, minHeight: 3.0, maxHeight: 3.6},
		{name: "doubledecker", wantLength: 10.0, minHeight: 4.1, maxHeight: 4.7},
		{name: "school", wantLength: 10.0, minHeight: 2.9, maxHeight: 3.4},
		{name: "coach", wantLength: 11.0, minHeight: 3.5, maxHeight: 4.1},
		{name: "shuttle", wantLength: 5.5, minHeight: 2.5, maxHeight: 3.1},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBusOptions()
			opts.Style = tc.name

			built, rep, err := BuildMeshBus(opts)
			if err != nil {
				t.Fatalf("BuildMeshBus(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style=%q, want %q", rep.Style, tc.name)
			}
			if math.Abs(rep.Length-tc.wantLength) > 1e-6 {
				t.Fatalf("length=%v, want %v", rep.Length, tc.wantLength)
			}
			if !rep.Lit {
				t.Fatalf("expected Lit=true by default")
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Materials != 7 {
				t.Fatalf("materials=%d, want 7", rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("not grounded at Y=0: boundsMin=%v", rep.BoundsMin)
			}
			height := rep.BoundsMax[1] - rep.BoundsMin[1]
			if height < tc.minHeight || height > tc.maxHeight {
				t.Fatalf("height=%v out of [%v, %v]", height, tc.minHeight, tc.maxHeight)
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(spanZ-tc.wantLength) > 0.45 {
				t.Fatalf("spanZ=%v too far from length=%v", spanZ, tc.wantLength)
			}

			// Verify every part has geometry, unit normals, finite UVs, and valid indices.
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 7 {
				t.Fatalf("unexpected drawables/parts structure")
			}
			for _, p := range built.Drawables[0].Parts {
				m := p.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("part %q has empty mesh", p.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("part %q attribute count mismatch", p.Material.Name)
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("part %q normal[%d] not unit length: %v (len=%v)", p.Material.Name, i, n, l)
					}
				}
				for i, uv := range m.UVs {
					if !mbusIsFinite(float64(uv.X)) || !mbusIsFinite(float64(uv.Y)) {
						t.Fatalf("part %q uv[%d] non-finite: %v", p.Material.Name, i, uv)
					}
				}
				for _, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("part %q index out of range: %d >= %d", p.Material.Name, idx, len(m.Positions))
					}
				}
			}

			// Write GLB and verify gltf.Load round-trip.
			outPath := filepath.Join(dir, tc.name+".glb")
			wrep, err := WriteMeshBusGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshBusGLB(%s) failed: %v", tc.name, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("report output=%q, want %q", wrep.Output, outPath)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			gdoc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			if len(gdoc.Materials) != 7 {
				t.Fatalf("gltf materials=%d, want 7", len(gdoc.Materials))
			}
		})
	}
}

func TestMeshBusLitToggle(t *testing.T) {
	litOpts := DefaultMeshBusOptions()
	litOpts.Style = "shuttle"
	litOpts.Lit = true
	litBuilt, _, err := BuildMeshBus(litOpts)
	if err != nil {
		t.Fatalf("lit build failed: %v", err)
	}

	unlitOpts := litOpts
	unlitOpts.Lit = false
	unlitBuilt, unlitRep, err := BuildMeshBus(unlitOpts)
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	if unlitRep.Lit {
		t.Fatalf("expected unlit report Lit=false")
	}

	for _, name := range []string{"bus_light_front", "bus_light_rear"} {
		var litFound, unlitFound bool
		for _, p := range litBuilt.Drawables[0].Parts {
			if p.Material.Name == name {
				litFound = true
				e := p.Material.Emissive
				if e.X <= 0 && e.Y <= 0 && e.Z <= 0 {
					t.Fatalf("lit %s should have non-zero emissive, got %+v", name, e)
				}
			}
		}
		for _, p := range unlitBuilt.Drawables[0].Parts {
			if p.Material.Name == name {
				unlitFound = true
				e := p.Material.Emissive
				if e.X != 0 || e.Y != 0 || e.Z != 0 {
					t.Fatalf("unlit %s should have zero emissive, got %+v", name, e)
				}
			}
		}
		if !litFound || !unlitFound {
			t.Fatalf("material %s missing from built scene", name)
		}
	}
}

func TestMeshBusLengthAndColors(t *testing.T) {
	opts := DefaultMeshBusOptions()
	opts.Style = "city"
	opts.Length = 14.0
	opts.BodyColor = "#112233"
	opts.GlassColor = "#0A1B2C"
	opts.TrimColor = "#445566"

	_, rep, err := BuildMeshBus(opts)
	if err != nil {
		t.Fatalf("BuildMeshBus failed: %v", err)
	}
	if math.Abs(rep.Length-14.0) > 1e-6 {
		t.Fatalf("length=%v, want 14.0", rep.Length)
	}
	if rep.BodyColor != "#112233" || rep.GlassColor != "#0a1b2c" || rep.TrimColor != "#445566" {
		t.Fatalf("unexpected normalized colors: %+v", rep)
	}
	spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
	if math.Abs(spanZ-14.0) > 0.45 {
		t.Fatalf("spanZ=%v, expected near 14.0", spanZ)
	}
}

func TestMeshBusDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshBusOptions()
	opts.Style = "doubledecker"
	opts.Length = 10.5

	p1 := filepath.Join(dir, "bus1.glb")
	p2 := filepath.Join(dir, "bus2.glb")
	if _, err := WriteMeshBusGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshBusGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshBusValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshBusOptions
	}{
		{name: "unknown style", opts: MeshBusOptions{Style: "submarine"}},
		{name: "length too small", opts: MeshBusOptions{Style: "city", Length: 1.0}},
		{name: "length too large", opts: MeshBusOptions{Style: "city", Length: 40.0}},
		{name: "length NaN", opts: MeshBusOptions{Style: "city", Length: math.NaN()}},
		{name: "length Inf", opts: MeshBusOptions{Style: "city", Length: math.Inf(1)}},
		{name: "bad body color", opts: MeshBusOptions{Style: "city", BodyColor: "red"}},
		{name: "bad glass color", opts: MeshBusOptions{Style: "city", GlassColor: "#12345z"}},
		{name: "bad trim color", opts: MeshBusOptions{Style: "city", TrimColor: "#fff"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshBus(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshBusGLB("", DefaultMeshBusOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
