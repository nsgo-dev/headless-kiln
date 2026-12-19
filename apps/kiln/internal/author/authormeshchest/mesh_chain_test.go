package authormeshchest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshChainAllStylesGeometryAndNormals(t *testing.T) {
	styles := []string{"hanging", "catenary", "anchor", "shackle", "coiled"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshChainOptions()
			opts.Style = style
			built, rep, err := BuildMeshChain(opts)
			if err != nil {
				t.Fatalf("BuildMeshChain(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("expected style %q, got %q", style, rep.Style)
			}
			if rep.LinkCount < 2 {
				t.Fatalf("%s: expected >= 2 links, got %d", style, rep.LinkCount)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("%s: empty mesh report: %+v", style, rep)
			}
			if rep.Materials != 2 {
				t.Fatalf("%s: expected 2 materials with mounts=true, got %d", style, rep.Materials)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 2 {
				t.Fatalf("%s: expected 1 drawable with 2 parts, got %d", style, len(built.Drawables[0].Parts))
			}

			// Grounded styles must rest at Y = 0.
			if style == "hanging" || style == "anchor" || style == "shackle" || style == "coiled" {
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s: expected grounded BoundsMin[1] == 0, got %g", style, rep.BoundsMin[1])
				}
			}

			// Verify unit outward normals, clean UVs, and consistent CCW face winding on every part.
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d: attribute length mismatch pos=%d norm=%d uv=%d",
						style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d: invalid index count %d", style, pi, len(m.Indices))
				}
				for vi, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d: non-unit normal length %g", style, pi, vi, l)
					}
				}
				for vi, uv := range m.UVs {
					if uv.X < -1e-5 || uv.X > 1.0+1e-5 || uv.Y < -1e-5 || uv.Y > 1.0+1e-5 {
						t.Fatalf("%s part %d vert %d: UV out of [0,1]: (%g,%g)", style, pi, vi, uv.X, uv.Y)
					}
				}
				for ti := 0; ti < len(m.Indices); ti += 3 {
					i0, i1, i2 := m.Indices[ti], m.Indices[ti+1], m.Indices[ti+2]
					p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
					e1 := mchnVec3{x: float64(p1.X - p0.X), y: float64(p1.Y - p0.Y), z: float64(p1.Z - p0.Z)}
					e2 := mchnVec3{x: float64(p2.X - p0.X), y: float64(p2.Y - p0.Y), z: float64(p2.Z - p0.Z)}
					fn := mchnCross(e1, e2)
					if mchnLen(fn) < 1e-12 {
						continue
					}
					fn = mchnNorm(fn)
					n0 := m.Normals[i0]
					n1 := m.Normals[i1]
					n2 := m.Normals[i2]
					avgN := mchnNorm(mchnVec3{
						x: float64(n0.X + n1.X + n2.X),
						y: float64(n0.Y + n1.Y + n2.Y),
						z: float64(n0.Z + n1.Z + n2.Z),
					})
					if mchnDot(fn, avgN) <= 0 {
						t.Fatalf("%s part %d tri %d: inward winding detected (dot=%g)", style, pi, ti/3, mchnDot(fn, avgN))
					}
				}
			}
		})
	}
}

func TestMeshChainLengthScalesLinkCount(t *testing.T) {
	shortOpts := DefaultMeshChainOptions()
	shortOpts.Style = "hanging"
	shortOpts.Length = 1.0
	_, shortRep, err := BuildMeshChain(shortOpts)
	if err != nil {
		t.Fatalf("short hanging: %v", err)
	}

	longOpts := DefaultMeshChainOptions()
	longOpts.Style = "hanging"
	longOpts.Length = 3.0
	_, longRep, err := BuildMeshChain(longOpts)
	if err != nil {
		t.Fatalf("long hanging: %v", err)
	}

	if longRep.LinkCount <= shortRep.LinkCount*2 {
		t.Fatalf("expected 3m chain to have >2x links of 1m chain, got short=%d long=%d",
			shortRep.LinkCount, longRep.LinkCount)
	}
	if longRep.BoundsMax[1] <= shortRep.BoundsMax[1]*2.0 {
		t.Fatalf("expected 3m chain height >2x 1m chain height, got short=%g long=%g",
			shortRep.BoundsMax[1], longRep.BoundsMax[1])
	}
}

func TestMeshChainCatenarySagGeometry(t *testing.T) {
	tautOpts := DefaultMeshChainOptions()
	tautOpts.Style = "catenary"
	tautOpts.Length = 3.0
	tautOpts.Sag = 0.0
	tautOpts.Mounts = false
	_, tautRep, err := BuildMeshChain(tautOpts)
	if err != nil {
		t.Fatalf("taut catenary: %v", err)
	}

	saggedOpts := DefaultMeshChainOptions()
	saggedOpts.Style = "catenary"
	saggedOpts.Length = 3.0
	saggedOpts.Sag = 0.8
	saggedOpts.Mounts = false
	_, saggedRep, err := BuildMeshChain(saggedOpts)
	if err != nil {
		t.Fatalf("sagged catenary: %v", err)
	}

	tautH := tautRep.BoundsMax[1] - tautRep.BoundsMin[1]
	saggedH := saggedRep.BoundsMax[1] - saggedRep.BoundsMin[1]
	if saggedH <= tautH+0.5 {
		t.Fatalf("expected sag=0.8 catenary height (%g) to exceed taut height (%g) by >0.5m", saggedH, tautH)
	}
	if saggedRep.LinkCount <= tautRep.LinkCount {
		t.Fatalf("expected sagged catenary to have more links than taut, got sagged=%d taut=%d",
			saggedRep.LinkCount, tautRep.LinkCount)
	}
}

func TestMeshChainMountsToggle(t *testing.T) {
	withMounts := DefaultMeshChainOptions()
	withMounts.Style = "hanging"
	withMounts.Mounts = true
	_, repWith, err := BuildMeshChain(withMounts)
	if err != nil {
		t.Fatalf("with mounts: %v", err)
	}

	noMounts := DefaultMeshChainOptions()
	noMounts.Style = "hanging"
	noMounts.Mounts = false
	_, repWithout, err := BuildMeshChain(noMounts)
	if err != nil {
		t.Fatalf("without mounts: %v", err)
	}

	if repWith.Materials != 2 || repWithout.Materials != 1 {
		t.Fatalf("expected materials 2 with mounts and 1 without, got with=%d without=%d",
			repWith.Materials, repWithout.Materials)
	}
	if repWith.Triangles <= repWithout.Triangles {
		t.Fatalf("expected mounts to add triangles, got with=%d without=%d",
			repWith.Triangles, repWithout.Triangles)
	}
}

func TestMeshChainDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "chain_a.glb")
	outB := filepath.Join(dir, "chain_b.glb")

	opts := DefaultMeshChainOptions()
	opts.Style = "anchor"
	opts.Length = 1.6
	opts.Seed = 42

	repA, err := WriteMeshChainGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshChainGLB A: %v", err)
	}
	repB, err := WriteMeshChainGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshChainGLB B: %v", err)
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
		t.Fatalf("expected byte-identical deterministic GLB output for same seed")
	}

	loaded, err := gltf.Load(dataA, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s): %v", outA, err)
	}
	if len(loaded.Meshes) == 0 {
		t.Fatalf("loaded GLB has no meshes")
	}
	if len(loaded.Materials) != repA.Materials {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Materials, len(loaded.Materials))
	}
	if repA.LinkCount != repB.LinkCount || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between deterministic runs: %+v vs %+v", repA, repB)
	}
}

func TestMeshChainValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshChainOptions)
	}{
		{"bad_style", func(o *MeshChainOptions) { o.Style = "rope" }},
		{"zero_length", func(o *MeshChainOptions) { o.Length = 0 }},
		{"neg_length", func(o *MeshChainOptions) { o.Length = -1 }},
		{"zero_link_size", func(o *MeshChainOptions) { o.LinkSize = 0 }},
		{"zero_thickness", func(o *MeshChainOptions) { o.Thickness = 0 }},
		{"too_thick", func(o *MeshChainOptions) { o.LinkSize = 0.10; o.Thickness = 0.03 }},
		{"neg_sag", func(o *MeshChainOptions) { o.Sag = -0.1 }},
		{"bad_chain_color", func(o *MeshChainOptions) { o.ChainColor = "iron" }},
		{"bad_mount_color", func(o *MeshChainOptions) { o.MountColor = "#123" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshChainOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshChain(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshChainGLB("", DefaultMeshChainOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
