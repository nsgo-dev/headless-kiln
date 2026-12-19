package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAxeAllStyles(t *testing.T) {
	dir := t.TempDir()
	var battleaxeLen float64

	for _, style := range MeshAxeStyles() {
		t.Run(string(style), func(t *testing.T) {
			outPath := filepath.Join(dir, string(style)+".glb")
			opts := DefaultMeshAxeOptions()
			opts.Style = style

			built, rep, err := BuildMeshAxe(opts)
			if err != nil {
				t.Fatalf("BuildMeshAxe(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) != 4 {
				t.Fatalf("Materials = %v, want 4 slots (blade, collar, haft, grip)", rep.Materials)
			}
			if rep.GripOrigin != [3]float64{0, 0, 0} {
				t.Fatalf("GripOrigin = %v, want [0 0 0]", rep.GripOrigin)
			}
			// Grip-centered: pommel at Y < 0, axe head at Y > 0.
			if rep.Bounds.Min[1] >= 0 || rep.Bounds.Max[1] <= 0 {
				t.Fatalf("expected grip-centered Y bounds spanning 0, got [%v, %v]", rep.Bounds.Min[1], rep.Bounds.Max[1])
			}
			totalH := rep.Bounds.Max[1] - rep.Bounds.Min[1]
			if totalH < rep.Length*0.85 || totalH > rep.Length*1.15 {
				t.Fatalf("height %v out of expected range for length %v", totalH, rep.Length)
			}

			// Verify scifi emissive blade vs non-emissive steel.
			wantEmissive := style == MeshAxeStyleSciFi
			if rep.EmissiveBlade != wantEmissive {
				t.Fatalf("EmissiveBlade = %v, want %v", rep.EmissiveBlade, wantEmissive)
			}

			// Verify unit normals, clean UVs, and valid indices on every part.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("part %s: normals=%d != positions=%d", p.Material.Name, len(p.Mesh.Normals), len(p.Mesh.Positions))
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("part %s: uvs=%d != positions=%d", p.Material.Name, len(p.Mesh.UVs), len(p.Mesh.Positions))
					}
					for i, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("part %s normal[%d] not unit length: %v (len=%v)", p.Material.Name, i, n, nLen)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s uv[%d] not finite: %v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= len(p.Mesh.Positions) {
							t.Fatalf("part %s index[%d]=%d out of range (%d)", p.Material.Name, i, idx, len(p.Mesh.Positions))
						}
					}
					if p.Material.Name == "blade" && wantEmissive {
						if p.Material.Emissive.X <= 0 && p.Material.Emissive.Y <= 0 && p.Material.Emissive.Z <= 0 {
							t.Fatalf("scifi blade expected positive emissive color, got %v", p.Material.Emissive)
						}
					}
				}
			}

			// Double-bit greataxe should have symmetrical blades along +X and -X.
			if style == MeshAxeStyleGreataxe {
				if math.Abs(rep.Bounds.Max[0]+rep.Bounds.Min[0]) > 1e-3 {
					t.Fatalf("greataxe X bounds not symmetrical: minX=%v maxX=%v", rep.Bounds.Min[0], rep.Bounds.Max[0])
				}
			}

			// GLB write + gltf.Load round-trip check.
			writeRep, err := WriteMeshAxeGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshAxeGLB(%s): %v", style, err)
			}
			if writeRep.Output != outPath || writeRep.Bytes <= 0 {
				t.Fatalf("unexpected write report: %+v", writeRep)
			}
			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(doc.Materials) != 4 {
				t.Fatalf("loaded GLB materials = %d, want 4", len(doc.Materials))
			}

			if style == MeshAxeStyleBattleaxe {
				battleaxeLen = rep.Length
			}
			if style == MeshAxeStyleGreataxe || style == MeshAxeStyleHalberd {
				if battleaxeLen > 0 && rep.Length <= battleaxeLen {
					t.Fatalf("%s default length %v should exceed battleaxe %v", style, rep.Length, battleaxeLen)
				}
			}
		})
	}
}

func TestMeshAxeScaling(t *testing.T) {
	smallHead, smallRep, err := BuildMeshAxe(MeshAxeOptions{
		Style:    MeshAxeStyleBattleaxe,
		Length:   1.0,
		HeadSize: 0.6,
	})
	if err != nil {
		t.Fatalf("small head: %v", err)
	}
	_ = smallHead

	largeHead, largeRep, err := BuildMeshAxe(MeshAxeOptions{
		Style:    MeshAxeStyleBattleaxe,
		Length:   1.0,
		HeadSize: 1.8,
	})
	if err != nil {
		t.Fatalf("large head: %v", err)
	}
	_ = largeHead

	smallSpanX := smallRep.Bounds.Max[0] - smallRep.Bounds.Min[0]
	largeSpanX := largeRep.Bounds.Max[0] - largeRep.Bounds.Min[0]
	if largeSpanX <= smallSpanX*1.8 {
		t.Fatalf("expected -head-size 1.8 to widen X span significantly: small=%v large=%v", smallSpanX, largeSpanX)
	}

	shortBuilt, shortRep, err := BuildMeshAxe(MeshAxeOptions{
		Style:    MeshAxeStyleBattleaxe,
		Length:   0.6,
		HeadSize: 1.0,
	})
	if err != nil {
		t.Fatalf("short: %v", err)
	}
	_ = shortBuilt

	longBuilt, longRep, err := BuildMeshAxe(MeshAxeOptions{
		Style:    MeshAxeStyleBattleaxe,
		Length:   1.8,
		HeadSize: 1.0,
	})
	if err != nil {
		t.Fatalf("long: %v", err)
	}
	_ = longBuilt

	shortH := shortRep.Bounds.Max[1] - shortRep.Bounds.Min[1]
	longH := longRep.Bounds.Max[1] - longRep.Bounds.Min[1]
	if longH <= shortH*2.5 {
		t.Fatalf("expected -length 1.8 to scale height ~3x over 0.6: short=%v long=%v", shortH, longH)
	}
}

func TestMeshAxeDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := MeshAxeOptions{
		Style:      MeshAxeStyleBattleaxe,
		Length:     1.05,
		HeadSize:   1.15,
		BladeColor: "#d0dce8",
		HaftColor:  "#6a4528",
		GripColor:  "#2b1b12",
		Seed:       42,
	}
	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshAxeGLB(p1, opts); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := WriteMeshAxeGLB(p2, opts); err != nil {
		t.Fatalf("second write: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected byte-identical GLB for identical seed and options")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshAxeGLB(p3, optsDiff); err != nil {
		t.Fatalf("third write: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different seeds to produce subtle variation")
	}
}

func TestMeshAxeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshAxeOptions
	}{
		{name: "bad style", opts: MeshAxeOptions{Style: "chainsaw"}},
		{name: "negative length", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, Length: -1}},
		{name: "too short length", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, Length: 0.05}},
		{name: "too long length", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, Length: 10.0}},
		{name: "head-size too small", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, HeadSize: 0.2}},
		{name: "head-size too large", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, HeadSize: 3.0}},
		{name: "bad blade color", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, BladeColor: "red"}},
		{name: "bad haft color", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, HaftColor: "#123"}},
		{name: "bad grip color", opts: MeshAxeOptions{Style: MeshAxeStyleBattleaxe, GripColor: "#zzzzzz"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildMeshAxe(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := WriteMeshAxeGLB("", DefaultMeshAxeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
