package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mbncBoolPtr(v bool) *bool { return &v }

func TestMeshBenchAllStylesGeometryAndGrounding(t *testing.T) {
	styles := []struct {
		name            string
		wantDefBackrest bool
		wantDefArmrests bool
	}{
		{"park", true, true},
		{"tavern", false, false},
		{"stone", false, false},
		{"picnic", false, false},
		{"modern", false, false},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBenchOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshBench(opts)
			if err != nil {
				t.Fatalf("BuildMeshBench(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Backrest != tc.wantDefBackrest || rep.Armrests != tc.wantDefArmrests {
				t.Fatalf("defaults for %s: backrest=%v armrests=%v, want %v %v",
					tc.name, rep.Backrest, rep.Armrests, tc.wantDefBackrest, tc.wantDefArmrests)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 2 {
				t.Fatalf("expected 2 PBR materials for %s, got %v", tc.name, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.SeatHeight*0.95 {
				t.Fatalf("%s maxY=%.3f unexpectedly below seatHeight=%.3f", tc.name, rep.BoundsMax[1], opts.SeatHeight)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			if math.Abs(spanX-opts.Length) > 0.15 {
				t.Fatalf("%s X span=%.3f far from length=%.3f", tc.name, spanX, opts.Length)
			}

			// Verify unit outward normals, finite UVs, and valid winding on every triangle.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("part %d attribute length mismatch", pi)
				}
				for vi, n := range m.Normals {
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("part %d vert %d non-unit normal len=%.6f", pi, vi, nl)
					}
				}
				for vi, uv := range m.UVs {
					if !mbncIsFinite(float64(uv.X)) || !mbncIsFinite(float64(uv.Y)) {
						t.Fatalf("part %d vert %d non-finite UV %v", pi, vi, uv)
					}
				}
				for ti := 0; ti+2 < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := mbncVec3{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
					e2 := mbncVec3{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
					geo := e1.Cross(e2)
					if geo.Len() <= 1e-10 {
						continue
					}
					vn := mbncVec3{float64(m.Normals[i0].X), float64(m.Normals[i0].Y), float64(m.Normals[i0].Z)}
					if geo.Dot(vn) <= 0 {
						t.Fatalf("part %d tri %d winding disagrees with vertex normal", pi, ti/3)
					}
				}
			}
		})
	}
}

func TestMeshBenchTogglesAndSlats(t *testing.T) {
	// Park bench: disabling backrest and armrests reduces triangles and height.
	base := DefaultMeshBenchOptions()
	base.Style = "park"
	_, repFull, err := BuildMeshBench(base)
	if err != nil {
		t.Fatalf("park full failed: %v", err)
	}

	noBack := base
	noBack.Backrest = mbncBoolPtr(false)
	_, repNoBack, err := BuildMeshBench(noBack)
	if err != nil {
		t.Fatalf("park no backrest failed: %v", err)
	}
	if repNoBack.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer tris without backrest: %d vs %d", repNoBack.Triangles, repFull.Triangles)
	}
	if repNoBack.BoundsMax[1] >= repFull.BoundsMax[1]-0.15 {
		t.Fatalf("expected lower maxY without backrest: %.3f vs %.3f", repNoBack.BoundsMax[1], repFull.BoundsMax[1])
	}

	noArms := base
	noArms.Armrests = mbncBoolPtr(false)
	_, repNoArms, err := BuildMeshBench(noArms)
	if err != nil {
		t.Fatalf("park no armrests failed: %v", err)
	}
	if repNoArms.Triangles >= repFull.Triangles {
		t.Fatalf("expected fewer tris without armrests: %d vs %d", repNoArms.Triangles, repFull.Triangles)
	}

	// Slats count changes triangle count.
	moreSlats := base
	moreSlats.Slats = 7
	_, repMoreSlats, err := BuildMeshBench(moreSlats)
	if err != nil {
		t.Fatalf("park 7 slats failed: %v", err)
	}
	if repMoreSlats.Triangles <= repFull.Triangles {
		t.Fatalf("expected more tris with 7 slats than 4: %d vs %d", repMoreSlats.Triangles, repFull.Triangles)
	}

	// Enabling backrest & armrests on tavern, stone, and modern adds geometry.
	for _, st := range []string{"tavern", "stone", "modern"} {
		plain := DefaultMeshBenchOptions()
		plain.Style = st
		_, repPlain, err := BuildMeshBench(plain)
		if err != nil {
			t.Fatalf("%s plain failed: %v", st, err)
		}
		withExtras := plain
		withExtras.Backrest = mbncBoolPtr(true)
		withExtras.Armrests = mbncBoolPtr(true)
		_, repExtras, err := BuildMeshBench(withExtras)
		if err != nil {
			t.Fatalf("%s extras failed: %v", st, err)
		}
		if repExtras.Triangles <= repPlain.Triangles {
			t.Fatalf("%s with backrest+armrests should have more tris: %d vs %d", st, repExtras.Triangles, repPlain.Triangles)
		}
		if math.Abs(repExtras.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s with extras not grounded: minY=%v", st, repExtras.BoundsMin[1])
		}
	}

	// Long bench triggers 3-support leg structure.
	longOpts := DefaultMeshBenchOptions()
	longOpts.Style = "park"
	longOpts.Length = 3.0
	_, repLong, err := BuildMeshBench(longOpts)
	if err != nil {
		t.Fatalf("long park failed: %v", err)
	}
	if repLong.Triangles <= repFull.Triangles {
		t.Fatalf("expected extra center support frame for 3.0m bench: %d vs %d", repLong.Triangles, repFull.Triangles)
	}
}

func TestMeshBenchDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bench_a.glb")
	outB := filepath.Join(dir, "bench_b.glb")
	outC := filepath.Join(dir, "bench_c.glb")

	opts := DefaultMeshBenchOptions()
	opts.Style = "picnic"
	opts.Length = 2.1
	opts.Slats = 5
	opts.WoodColor = "#a86f32"
	opts.FrameColor = "#3d2b1f"
	opts.Seed = 42

	repA, err := WriteMeshBenchGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBenchGLB A failed: %v", err)
	}
	repB, err := WriteMeshBenchGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBenchGLB B failed: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("same seed produced non-deterministic GLB bytes")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("reports differ for same seed: %+v vs %+v", repA, repB)
	}

	// Different seed yields distinct geometry.
	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshBenchGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshBenchGLB C failed: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}

	// gltf.Load round-trip check.
	doc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(doc.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(doc.Materials))
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("expected non-empty glTF meshes")
	}
}

func TestMeshBenchValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshBenchOptions)
	}{
		{"bad style", func(o *MeshBenchOptions) { o.Style = "hammock" }},
		{"length too short", func(o *MeshBenchOptions) { o.Length = 0.2 }},
		{"length too long", func(o *MeshBenchOptions) { o.Length = 9.0 }},
		{"length NaN", func(o *MeshBenchOptions) { o.Length = math.NaN() }},
		{"seat height too low", func(o *MeshBenchOptions) { o.SeatHeight = 0.1 }},
		{"seat height too high", func(o *MeshBenchOptions) { o.SeatHeight = 1.5 }},
		{"slats zero", func(o *MeshBenchOptions) { o.Slats = 0 }},
		{"slats too many", func(o *MeshBenchOptions) { o.Slats = 20 }},
		{"bad wood color", func(o *MeshBenchOptions) { o.WoodColor = "cedar" }},
		{"bad frame color", func(o *MeshBenchOptions) { o.FrameColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBenchOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBench(opts); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBenchGLB("", DefaultMeshBenchOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
