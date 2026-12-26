package sceneprop

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestBuildSignAllTypes(t *testing.T) {
	types := SignTypes()
	if len(types) != 7 {
		t.Fatalf("expected 7 sign types, got %d", len(types))
	}

	for _, st := range types {
		t.Run(st, func(t *testing.T) {
			sc, stats, err := BuildSign(SignSpec{
				Type: st,
				Text: "INN",
				Icon: mediatrimsheet.SignIconShield,
				Seed: 7,
			})
			if err != nil {
				t.Fatalf("BuildSign(%s): %v", st, err)
			}
			if stats.Type != st {
				t.Errorf("stats.Type = %q, want %q", stats.Type, st)
			}
			if stats.Vertices == 0 || stats.Triangles == 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", stats.Vertices, stats.Triangles)
			}
			if !stats.HasTangents {
				t.Errorf("expected glTF tangents on %s", st)
			}
			if !stats.HasDisplayTexture {
				t.Errorf("expected HasDisplayTexture on %s", st)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("expected bottom-center pivot resting on Y=0, got MinY=%.4f", stats.Bounds.Min[1])
			}

			// Verify emissive defaults for neon-sign and holo-kiosk.
			wantEmissive := st == SignTypeNeonSign || st == SignTypeHoloKiosk
			if stats.HasEmissiveTexture != wantEmissive {
				t.Errorf("HasEmissiveTexture = %v, want %v", stats.HasEmissiveTexture, wantEmissive)
			}

			// Inspect parts for sign_display UVs, textures, and normals.
			foundDisplay := false
			for _, d := range sc.Built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Errorf("part %q normals count mismatch", p.Material.Name)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Errorf("part %q UVs count mismatch", p.Material.Name)
					}
					if p.Material.Name == "sign_display" {
						foundDisplay = true
						if p.Material.BaseColorTexture == nil || p.Material.BaseColorTexture.Image == nil {
							t.Fatalf("sign_display missing BaseColorTexture")
						}
						// Verify UVs stay cleanly in [0..1]x[0..1].
						for i, uv := range p.Mesh.UVs {
							if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
								t.Errorf("sign_display UV[%d] out of [0..1]: %+v", i, uv)
								break
							}
						}
						// Verify display image has non-uniform pixels.
						if nrgba, ok := p.Material.BaseColorTexture.Image.(*image.NRGBA); ok {
							first := nrgba.NRGBAAt(0, 0)
							diff := false
							for y := 0; y < nrgba.Bounds().Dy() && !diff; y++ {
								for x := 0; x < nrgba.Bounds().Dx(); x++ {
									if nrgba.NRGBAAt(x, y) != first {
										diff = true
										break
									}
								}
							}
							if !diff {
								t.Error("sign_display BaseColorTexture is uniform")
							}
						}
					}
				}
			}
			if !foundDisplay {
				t.Error("missing sign_display material part")
			}

			// Export to GLB and verify non-empty valid glTF binary.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", st, err)
			}
			if len(glb) < 128 || string(glb[:4]) != "glTF" {
				t.Fatalf("invalid GLB output: %d bytes", len(glb))
			}
			if report.Meshes == 0 {
				t.Errorf("expected exported meshes > 0")
			}
		})
	}
}

func TestBuildSignWarBannerWindColors(t *testing.T) {
	sc, stats, err := BuildSign(SignSpec{
		Type:       SignTypeWarBanner,
		Text:       "IRON",
		Icon:       mediatrimsheet.SignIconSword,
		Seed:       3,
		WindColors: true,
	})
	if err != nil {
		t.Fatalf("BuildSign(war-banner): %v", err)
	}
	if !stats.HasWindColors {
		t.Fatal("expected war-banner HasWindColors == true")
	}

	foundBanner := false
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name != "sign_display" {
				continue
			}
			foundBanner = true
			if len(p.VertexColors) != len(p.Mesh.Positions) {
				t.Fatalf("VertexColors len %d != Positions len %d", len(p.VertexColors), len(p.Mesh.Positions))
			}
			if len(p.Mesh.LinearColors) != len(p.Mesh.Positions) {
				t.Fatalf("LinearColors len %d != Positions len %d", len(p.Mesh.LinearColors), len(p.Mesh.Positions))
			}

			minR, maxR := float32(2), float32(-1)
			topCount, botCount := 0, 0
			for i, uv := range p.Mesh.UVs {
				r := p.VertexColors[i].X
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if uv.Y <= 1e-4 {
					topCount++
					if r > 1e-4 {
						t.Errorf("top banner vertex %d (v=%.3f) expected R=0, got %.4f", i, uv.Y, r)
					}
				}
				if uv.Y >= 1-1e-4 {
					botCount++
					if math.Abs(float64(r-1.0)) > 1e-4 {
						t.Errorf("bottom banner vertex %d (v=%.3f) expected R=1, got %.4f", i, uv.Y, r)
					}
				}
			}
			if topCount == 0 || botCount == 0 {
				t.Fatalf("expected both top (%d) and bottom (%d) banner vertices", topCount, botCount)
			}
			if minR > 1e-4 || maxR < 1-1e-4 {
				t.Errorf("wind-sway R range [%.4f, %.4f] should span [0, 1]", minR, maxR)
			}
		}
	}
	if !foundBanner {
		t.Fatal("war-banner missing sign_display cloth part")
	}
}

func TestBuildSignGLBRoundTripAndDeterminism(t *testing.T) {
	spec := SignSpec{
		Type:     SignTypeNeonSign,
		Text:     "OPEN",
		Icon:     mediatrimsheet.SignIconStar,
		BgColor:  "#101420",
		FgColor:  "#00ffcc",
		Emissive: 2.5,
		Width:    1.6,
		Height:   0.8,
		Seed:     11,
	}

	scA, _, err := BuildSign(spec)
	if err != nil {
		t.Fatalf("BuildSign A: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}

	scB, _, err := BuildSign(spec)
	if err != nil {
		t.Fatalf("BuildSign B: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatal("BuildSign GLB export is not deterministic")
	}

	// Write GLB to disk and reload via LoadModelFS to verify embedded textures survive round-trip.
	dir := t.TempDir()
	path := filepath.Join(dir, "neon.glb")
	if err := os.WriteFile(path, glbA, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
	loaded, diags, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), "neon.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS round-trip GLB: %v (diags: %+v)", err, diags)
	}
	hasBase, hasEmis := false, false
	for _, d := range loaded.Built.Drawables {
		for _, p := range d.Parts {
			if p.Material.BaseColorTexture != nil {
				hasBase = true
			}
			if p.Material.EmissiveTexture != nil {
				hasEmis = true
			}
		}
	}
	if !hasBase || !hasEmis {
		t.Errorf("round-trip GLB missing embedded textures: base=%v emissive=%v", hasBase, hasEmis)
	}
}

func TestBuildSignValidationErrors(t *testing.T) {
	cases := []SignSpec{
		{Type: "billboard-mega"},
		{Type: SignTypeRoadSign, Icon: "invalid-icon"},
		{Type: SignTypeRoadSign, BgColor: "not-a-color"},
		{Type: SignTypeRoadSign, FgColor: "#123"},
		{Type: SignTypeRoadSign, Width: -1},
		{Type: SignTypeRoadSign, Height: -0.5},
		{Type: SignTypeRoadSign, Emissive: -2},
		{Type: SignTypeRoadSign, WindColors: true},
	}
	for i, tc := range cases {
		if _, _, err := BuildSign(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}

	// Explicit Emissive=0 on neon-sign disables emissive texture.
	_, stats, err := BuildSign(SignSpec{
		Type:             SignTypeNeonSign,
		Emissive:         0,
		EmissiveExplicit: true,
	})
	if err != nil {
		t.Fatalf("neon-sign with explicit emissive=0: %v", err)
	}
	if stats.HasEmissiveTexture || stats.Emissive != 0 {
		t.Errorf("expected emissive disabled, got emissive=%v hasTex=%v", stats.Emissive, stats.HasEmissiveTexture)
	}
}
