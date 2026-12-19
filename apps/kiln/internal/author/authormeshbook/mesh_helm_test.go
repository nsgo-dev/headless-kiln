package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mhlmAssertValidBuilt(t *testing.T, built *scenemodel.Built) {
	t.Helper()
	if built == nil || len(built.Drawables) == 0 {
		t.Fatal("expected non-empty built scene")
	}
	for di, d := range built.Drawables {
		if len(d.Parts) == 0 {
			t.Fatalf("drawable %d has no parts", di)
		}
		for pi, p := range d.Parts {
			m := p.Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 || len(m.Indices) == 0 {
				t.Fatalf("drawable %d part %d has empty mesh", di, pi)
			}
			if len(m.Normals) != nVerts {
				t.Fatalf("drawable %d part %d normals=%d != positions=%d", di, pi, len(m.Normals), nVerts)
			}
			if len(m.UVs) != nVerts {
				t.Fatalf("drawable %d part %d uvs=%d != positions=%d", di, pi, len(m.UVs), nVerts)
			}
			if len(m.Indices)%3 != 0 {
				t.Fatalf("drawable %d part %d indices=%d not divisible by 3", di, pi, len(m.Indices))
			}
			for i, v := range m.Positions {
				if !mhlmIsFinite(float64(v.X)) || !mhlmIsFinite(float64(v.Y)) || !mhlmIsFinite(float64(v.Z)) {
					t.Fatalf("non-finite position at vertex %d: %+v", i, v)
				}
			}
			for i, n := range m.Normals {
				if !mhlmIsFinite(float64(n.X)) || !mhlmIsFinite(float64(n.Y)) || !mhlmIsFinite(float64(n.Z)) {
					t.Fatalf("non-finite normal at vertex %d: %+v", i, n)
				}
				length := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(length-1.0) > 1e-3 {
					t.Fatalf("non-unit normal at vertex %d: %+v (len=%g)", i, n, length)
				}
			}
			for i, uv := range m.UVs {
				if !mhlmIsFinite(float64(uv.X)) || !mhlmIsFinite(float64(uv.Y)) {
					t.Fatalf("non-finite UV at vertex %d: %+v", i, uv)
				}
			}
			for _, idx := range m.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("index %d out of range [0, %d)", idx, nVerts)
				}
			}
		}
	}
}

func TestMeshHelmAllStylesHeadCentered(t *testing.T) {
	styles := []string{"greathelm", "viking", "spartan", "kabuto", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshHelmOptions()
			opts.Style = style
			opts.Radius = 0.13
			opts.Crest = true

			built, rep, err := BuildMeshHelm(opts)
			if err != nil {
				t.Fatalf("BuildMeshHelm(%s): %v", style, err)
			}
			mhlmAssertValidBuilt(t, built)

			if rep.Style != style || rep.Radius != 0.13 || !rep.Crest {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-zero geometry: %+v", rep)
			}
			if rep.Materials != 3 {
				t.Fatalf("%s with crest: expected 3 materials, got %d", style, rep.Materials)
			}

			// Head-centered origin (0, 0, 0) must lie strictly inside bounding box.
			for axis := range 3 {
				if rep.BoundsMin[axis] >= 0 || rep.BoundsMax[axis] <= 0 {
					t.Fatalf("%s axis %d not centered around origin: [%g, %g]",
						style, axis, rep.BoundsMin[axis], rep.BoundsMax[axis])
				}
			}

			// Outer extents should be at least radius along every axis.
			if rep.BoundsMax[1] < opts.Radius*0.95 {
				t.Fatalf("%s crown too low: maxY=%g (radius=%g)", style, rep.BoundsMax[1], opts.Radius)
			}
			if rep.BoundsMax[2] < opts.Radius*0.95 {
				t.Fatalf("%s front (+Z) too shallow: maxZ=%g (radius=%g)", style, rep.BoundsMax[2], opts.Radius)
			}

			// Sci-fi visor accent material should carry emissive glow.
			if style == "scifi" {
				foundEmissive := false
				for _, p := range built.Drawables[0].Parts {
					if p.Material.Name == "helm_accent" && p.Material.Emissive != (math3d.Vec3{}) {
						foundEmissive = true
					}
				}
				if !foundEmissive {
					t.Fatalf("scifi style expected emissive helm_accent visor material")
				}
			}
		})
	}
}

func TestMeshHelmCrestToggle(t *testing.T) {
	styles := []string{"greathelm", "viking", "spartan", "kabuto", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			noCrest := DefaultMeshHelmOptions()
			noCrest.Style = style
			noCrest.Crest = false
			builtNo, repNo, err := BuildMeshHelm(noCrest)
			if err != nil {
				t.Fatalf("BuildMeshHelm(%s, crest=false): %v", style, err)
			}
			mhlmAssertValidBuilt(t, builtNo)

			withCrest := noCrest
			withCrest.Crest = true
			builtYes, repYes, err := BuildMeshHelm(withCrest)
			if err != nil {
				t.Fatalf("BuildMeshHelm(%s, crest=true): %v", style, err)
			}
			mhlmAssertValidBuilt(t, builtYes)

			if repYes.Triangles <= repNo.Triangles {
				t.Fatalf("%s: expected crest=true tris (%d) > crest=false tris (%d)",
					style, repYes.Triangles, repNo.Triangles)
			}
			if repYes.BoundsMax[1] <= repNo.BoundsMax[1] {
				t.Fatalf("%s: expected crest=true maxY (%g) > crest=false maxY (%g)",
					style, repYes.BoundsMax[1], repNo.BoundsMax[1])
			}
		})
	}
}

func TestMeshHelmDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "viking-a.glb")
	outB := filepath.Join(dir, "viking-b.glb")
	outC := filepath.Join(dir, "viking-c.glb")

	opts := DefaultMeshHelmOptions()
	opts.Style = "viking"
	opts.Radius = 0.14
	opts.Crest = true
	opts.ShellColor = "#6e757f"
	opts.TrimColor = "#d4af37"
	opts.AccentColor = "#e8dcc4"
	opts.Seed = 42

	repA, err := WriteMeshHelmGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHelmGLB A: %v", err)
	}
	repB, err := WriteMeshHelmGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHelmGLB B: %v", err)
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
		t.Fatalf("non-deterministic GLB output for identical seed/options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", repA, repB)
	}

	// Verify GLB round-trips cleanly through gltf.Load.
	gdoc, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Meshes) == 0 || len(gdoc.Materials) != 3 {
		t.Fatalf("unexpected gltf meshes=%d materials=%d", len(gdoc.Meshes), len(gdoc.Materials))
	}

	// Different seed should produce subtly distinct output.
	optsC := opts
	optsC.Seed = 999
	if _, err := WriteMeshHelmGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshHelmGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to vary geometry")
	}
}

func TestMeshHelmValidationErrors(t *testing.T) {
	bad := []MeshHelmOptions{
		{Style: "knight", Radius: 0.13},
		{Style: "greathelm", Radius: 0},
		{Style: "greathelm", Radius: -0.1},
		{Style: "greathelm", Radius: 0.01},
		{Style: "greathelm", Radius: 5.0},
		{Style: "greathelm", Radius: math.NaN()},
		{Style: "greathelm", Radius: math.Inf(1)},
		{Style: "greathelm", Radius: 0.13, ShellColor: "red"},
		{Style: "greathelm", Radius: 0.13, TrimColor: "#12345"},
		{Style: "greathelm", Radius: 0.13, AccentColor: "#zzzzzz"},
	}
	for i, opts := range bad {
		if _, _, err := BuildMeshHelm(opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
	if _, err := WriteMeshHelmGLB("", DefaultMeshHelmOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
