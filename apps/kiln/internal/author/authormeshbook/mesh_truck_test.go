package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mthkAssertValidBuilt(t *testing.T, built *scenemodel.Built) {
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
				if !mthkIsFinite(float64(v.X)) || !mthkIsFinite(float64(v.Y)) || !mthkIsFinite(float64(v.Z)) {
					t.Fatalf("non-finite position at vertex %d: %+v", i, v)
				}
			}
			for i, n := range m.Normals {
				if !mthkIsFinite(float64(n.X)) || !mthkIsFinite(float64(n.Y)) || !mthkIsFinite(float64(n.Z)) {
					t.Fatalf("non-finite normal at vertex %d: %+v", i, n)
				}
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("non-unit normal at vertex %d: %+v (len=%g)", i, n, l)
				}
			}
			for i, uv := range m.UVs {
				if !mthkIsFinite(float64(uv.X)) || !mthkIsFinite(float64(uv.Y)) {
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

func TestMeshTruckAllStylesGrounded(t *testing.T) {
	cases := []struct {
		style      string
		wantLength float64
	}{
		{"pickup", mthkCanonicalPickupLen},
		{"semi", mthkCanonicalSemiLen},
		{"dump", mthkCanonicalDumpLen},
		{"military", mthkCanonicalMilitaryLen},
		{"fire", mthkCanonicalFireLen},
	}
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := DefaultMeshTruckOptions()
			opts.Style = tc.style

			built, rep, err := BuildMeshTruck(opts)
			if err != nil {
				t.Fatalf("BuildMeshTruck(%s): %v", tc.style, err)
			}
			mthkAssertValidBuilt(t, built)

			if rep.Style != tc.style || math.Abs(rep.Length-tc.wantLength) > 1e-6 {
				t.Fatalf("unexpected header: %+v (want length %g)", rep, tc.wantLength)
			}
			if !rep.Lit || !rep.HasEmissive {
				t.Fatalf("expected lit=true with emissive materials: %+v", rep)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("expected non-zero geometry: %+v", rep)
			}
			if rep.Materials != 7 || rep.Submeshes != 7 {
				t.Fatalf("expected 7 PBR materials/submeshes, got %d/%d", rep.Materials, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s BoundsMin[1]=%g, want ~0", tc.style, rep.BoundsMin[1])
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanZ <= spanX*1.5 {
				t.Fatalf("%s expected truck to face +Z with Z span (%g) >> X span (%g)", tc.style, spanZ, spanX)
			}
		})
	}
}

func TestMeshTruckDumpBedAngleAndLitToggle(t *testing.T) {
	flatOpts := DefaultMeshTruckOptions()
	flatOpts.Style = "dump"
	flatOpts.BedAngle = 0
	flatOpts.Lit = true
	bFlat, rFlat, err := BuildMeshTruck(flatOpts)
	if err != nil {
		t.Fatalf("dump flat: %v", err)
	}
	mthkAssertValidBuilt(t, bFlat)

	tiltedOpts := flatOpts
	tiltedOpts.BedAngle = 40
	bTilted, rTilted, err := BuildMeshTruck(tiltedOpts)
	if err != nil {
		t.Fatalf("dump tilted: %v", err)
	}
	mthkAssertValidBuilt(t, bTilted)

	if math.Abs(rTilted.BoundsMin[1]) > 1e-5 {
		t.Fatalf("tilted dump truck BoundsMin[1]=%g, want ~0", rTilted.BoundsMin[1])
	}
	if rTilted.BoundsMax[1] <= rFlat.BoundsMax[1]+1.2 {
		t.Fatalf("expected 40-deg bed tilt to raise height significantly: tilted=%g vs flat=%g",
			rTilted.BoundsMax[1], rFlat.BoundsMax[1])
	}

	// Verify -lit=false disables emissive on fire truck as well.
	fireUnlit := DefaultMeshTruckOptions()
	fireUnlit.Style = "fire"
	fireUnlit.Lit = false
	bUnlit, rUnlit, err := BuildMeshTruck(fireUnlit)
	if err != nil {
		t.Fatalf("fire unlit: %v", err)
	}
	mthkAssertValidBuilt(t, bUnlit)
	if rUnlit.Lit || rUnlit.HasEmissive {
		t.Fatalf("expected unlit fire truck to have HasEmissive=false: %+v", rUnlit)
	}
	for _, p := range bUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("unexpected emissive on unlit part %s: %+v", p.Material.Name, p.Material.Emissive)
		}
	}
}

func TestMeshTruckLengthScaling(t *testing.T) {
	base := DefaultMeshTruckOptions()
	base.Style = "pickup"
	_, rBase, err := BuildMeshTruck(base)
	if err != nil {
		t.Fatalf("base pickup: %v", err)
	}

	scaled := base
	scaled.Length = 8.1 // 1.5x default 5.4m
	bScaled, rScaled, err := BuildMeshTruck(scaled)
	if err != nil {
		t.Fatalf("scaled pickup: %v", err)
	}
	mthkAssertValidBuilt(t, bScaled)

	baseSpanZ := rBase.BoundsMax[2] - rBase.BoundsMin[2]
	scaledSpanZ := rScaled.BoundsMax[2] - rScaled.BoundsMin[2]
	ratio := scaledSpanZ / baseSpanZ
	if math.Abs(ratio-1.5) > 1e-3 {
		t.Fatalf("expected Z span ratio ~1.5, got %g (%g / %g)", ratio, scaledSpanZ, baseSpanZ)
	}
	if math.Abs(rScaled.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled pickup BoundsMin[1]=%g, want ~0", rScaled.BoundsMin[1])
	}
}

func TestMeshTruckDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "fire1.glb")
	out2 := filepath.Join(dir, "fire2.glb")

	opts := DefaultMeshTruckOptions()
	opts.Style = "fire"
	opts.Length = 9.0
	opts.Lit = true
	opts.BodyColor = "#d12020"
	opts.TrimColor = "#e0e5eb"
	opts.WheelColor = "#1a1d21"

	rep1, err := WriteMeshTruckGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshTruckGLB 1: %v", err)
	}
	rep2, err := WriteMeshTruckGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshTruckGLB 2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("expected byte-identical GLB output for identical options")
	}

	gdoc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 7 {
		t.Fatalf("expected 7 PBR materials, got %d", len(gdoc.Materials))
	}
	if len(gdoc.Meshes) == 0 {
		t.Fatal("expected non-empty gltf meshes")
	}
}

func TestMeshTruckValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshTruckOptions)
	}{
		{"unknown style", func(o *MeshTruckOptions) { o.Style = "hovercraft" }},
		{"negative length", func(o *MeshTruckOptions) { o.Length = -2.0 }},
		{"length too short", func(o *MeshTruckOptions) { o.Length = 1.0 }},
		{"length too long", func(o *MeshTruckOptions) { o.Length = 25.0 }},
		{"nan length", func(o *MeshTruckOptions) { o.Length = math.NaN() }},
		{"negative bed angle", func(o *MeshTruckOptions) { o.BedAngle = -5 }},
		{"bed angle too high", func(o *MeshTruckOptions) { o.BedAngle = 60 }},
		{"nan bed angle", func(o *MeshTruckOptions) { o.BedAngle = math.NaN() }},
		{"bad body color", func(o *MeshTruckOptions) { o.BodyColor = "red" }},
		{"bad trim color", func(o *MeshTruckOptions) { o.TrimColor = "#12345z" }},
		{"bad wheel color", func(o *MeshTruckOptions) { o.WheelColor = "#fff" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTruckOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshTruck(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshTruckGLB("", DefaultMeshTruckOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
