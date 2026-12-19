package sceneexportglb

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarinagen"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMarinaAllPresets(t *testing.T) {
	types := scenemarina.MarinaTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 marina presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := scenemarinagen.BuildMarina(scenemarina.MarinaOptions{
				Type:  preset,
				Style: scenemarina.MarinaStyleNewEnglandCedar,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildMarina(%s): %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildMarina(%s) returned nil or empty drawables", preset)
			}
			if rep.Type != preset {
				t.Fatalf("rep.Type = %q, want %q", rep.Type, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, rep)
			}
			if !rep.HasUVs || !rep.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, rep)
			}
			if len(rep.Materials) < 4 {
				t.Fatalf("%s: expected >= 4 distinct PBR materials, got %v", preset, rep.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.5m", preset, rep.Bounds.Max[1])
			}

			// Verify outward unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(rep.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(rep.Materials))
			}
			for i, p := range parts {
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents mismatch", i)
				}
				for j, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] not unit length: %.6f", i, j, nLen)
					}
				}
			}

			// glTF export & load round-trip.
			glbBytes, expRep, err := ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || expRep.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), expRep)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(rep.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(rep.Materials))
			}
		})
	}
}

func TestBuildMarinaDeterministic(t *testing.T) {
	opts := scenemarina.MarinaOptions{
		Type:  scenemarina.MarinaTypeMarinaCove,
		Style: scenemarina.MarinaStyleFoggyHarbor,
		Seed:  42,
	}
	b1, _, err := scenemarinagen.BuildMarina(opts)
	if err != nil {
		t.Fatalf("first BuildMarina: %v", err)
	}
	glb1, _, err := ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, _, err := scenemarinagen.BuildMarina(opts)
	if err != nil {
		t.Fatalf("second BuildMarina: %v", err)
	}
	glb2, _, err := ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildMarina/ExportGLB is not byte-for-byte deterministic")
	}
}
