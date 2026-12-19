package authormeshshrinkwrap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mshpBoolPtr(v bool) *bool { return &v }

func TestMeshShipAllStylesGeometryAndGLB(t *testing.T) {
	dir := t.TempDir()
	for _, style := range ShipStyles() {
		t.Run(string(style), func(t *testing.T) {
			opts := MeshShipOptions{
				Style: style,
				Seed:  42,
			}
			built, report, err := BuildMeshShip(opts)
			if err != nil {
				t.Fatalf("BuildMeshShip(%s): %v", style, err)
			}
			if report.Style != style {
				t.Fatalf("style = %q, want %q", report.Style, style)
			}
			wantLen := DefaultShipLength(style)
			if math.Abs(report.Length-wantLen) > 1e-3 {
				t.Fatalf("length = %.6f, want %.6f", report.Length, wantLen)
			}
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("expected grounded at Y=0, got minY=%.6f", report.Bounds.Min[1])
			}
			if report.Width <= 0 || report.Height <= 0 {
				t.Fatalf("expected positive width/height, got W=%.3f H=%.3f", report.Width, report.Height)
			}
			if report.Sails != DefaultShipSails(style) {
				t.Fatalf("sails = %v, want %v", report.Sails, DefaultShipSails(style))
			}
			if report.Glow != DefaultShipGlow(style) {
				t.Fatalf("glow = %v, want %v", report.Glow, DefaultShipGlow(style))
			}
			if report.Vertices == 0 || report.Triangles == 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", report.Vertices, report.Triangles)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("expected UVs and tangents, got hasUVs=%v hasTangents=%v", report.HasUVs, report.HasTangents)
			}

			// Verify unit normals, finite coordinates, and valid indices on all parts.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Positions) != len(p.Mesh.Normals) {
						t.Fatalf("part %s: pos/normal count mismatch", p.Material.Name)
					}
					if len(p.Mesh.Positions) != len(p.Mesh.UVs) {
						t.Fatalf("part %s: pos/uv count mismatch", p.Material.Name)
					}
					if p.Material.Name == "ship_sail" && (style == ShipStyleGalleon || style == ShipStyleCaravel || style == ShipStyleStarfighter) {
						if !p.Material.DoubleSided {
							t.Fatalf("style %s: expected ship_sail to be DoubleSided", style)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
							t.Fatalf("part %s normal[%d] not unit length: %v (mag=%.6f)", p.Material.Name, i, n, mag)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= len(p.Mesh.Positions) {
							t.Fatalf("part %s: index %d out of range %d", p.Material.Name, idx, len(p.Mesh.Positions))
						}
					}
				}
			}

			// GLB write + gltf.Load round-trip.
			outPath := filepath.Join(dir, string(style)+".glb")
			wrep, err := WriteMeshShipGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshShipGLB(%s): %v", style, err)
			}
			if wrep.Bytes == 0 || wrep.File != outPath {
				t.Fatalf("unexpected write report: %+v", wrep)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read GLB: %v", err)
			}
			loaded, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(loaded.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s): expected at least 1 mesh", style)
			}
		})
	}
}

func TestMeshShipSailsToggle(t *testing.T) {
	for _, style := range []ShipStyle{ShipStyleGalleon, ShipStyleCaravel} {
		t.Run(string(style), func(t *testing.T) {
			_, withSails, err := BuildMeshShip(MeshShipOptions{
				Style: style,
				Sails: mshpBoolPtr(true),
			})
			if err != nil {
				t.Fatalf("with sails: %v", err)
			}
			_, withoutSails, err := BuildMeshShip(MeshShipOptions{
				Style: style,
				Sails: mshpBoolPtr(false),
			})
			if err != nil {
				t.Fatalf("without sails: %v", err)
			}
			if !withSails.Sails || withoutSails.Sails {
				t.Fatalf("unexpected sails flags: with=%v without=%v", withSails.Sails, withoutSails.Sails)
			}
			if withSails.Triangles <= withoutSails.Triangles {
				t.Fatalf("expected sails=true to add triangles: with=%d without=%d", withSails.Triangles, withoutSails.Triangles)
			}
		})
	}
}

func TestMeshShipGlowToggle(t *testing.T) {
	hasEmissive := func(style ShipStyle, glow bool) bool {
		t.Helper()
		built, rep, err := BuildMeshShip(MeshShipOptions{
			Style: style,
			Glow:  mshpBoolPtr(glow),
		})
		if err != nil {
			t.Fatalf("BuildMeshShip(%s, glow=%v): %v", style, glow, err)
		}
		if rep.Glow != glow {
			t.Fatalf("report.Glow = %v, want %v", rep.Glow, glow)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				if p.Material.Name == "ship_glow" {
					e := p.Material.Emissive
					return e.X > 0 || e.Y > 0 || e.Z > 0
				}
			}
		}
		t.Fatalf("style %s: missing ship_glow material slot", style)
		return false
	}

	for _, style := range ShipStyles() {
		if !hasEmissive(style, true) {
			t.Fatalf("style %s: expected emissive > 0 when glow=true", style)
		}
		if hasEmissive(style, false) {
			t.Fatalf("style %s: expected emissive == 0 when glow=false", style)
		}
	}
}

func TestMeshShipDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := MeshShipOptions{
		Style:     ShipStyleGalleon,
		Length:    20.0,
		Sails:     mshpBoolPtr(true),
		Glow:      mshpBoolPtr(true),
		HullColor: "#4f311b",
		SailColor: "#f3ead8",
		TrimColor: "#d4a648",
		Seed:      12345,
	}
	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshShipGLB(p1, opts); err != nil {
		t.Fatalf("write p1: %v", err)
	}
	if _, err := WriteMeshShipGLB(p2, opts); err != nil {
		t.Fatalf("write p2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read p1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	opts.Seed = 99999
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshShipGLB(p3, opts); err != nil {
		t.Fatalf("write p3: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read p3: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seed to produce distinct GLB output")
	}
}

func TestMeshShipValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshShipOptions
	}{
		{"invalid style", MeshShipOptions{Style: "submarine"}},
		{"negative length", MeshShipOptions{Style: ShipStyleGalleon, Length: -5}},
		{"too small length", MeshShipOptions{Style: ShipStyleGalleon, Length: 0.2}},
		{"too large length", MeshShipOptions{Style: ShipStyleGalleon, Length: 500}},
		{"nan length", MeshShipOptions{Style: ShipStyleGalleon, Length: math.NaN()}},
		{"bad hull color", MeshShipOptions{Style: ShipStyleGalleon, HullColor: "not-hex"}},
		{"bad sail color", MeshShipOptions{Style: ShipStyleGalleon, SailColor: "#123"}},
		{"bad trim color", MeshShipOptions{Style: ShipStyleGalleon, TrimColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshShip(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshShipGLB("", MeshShipOptions{Style: ShipStyleGalleon}); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
