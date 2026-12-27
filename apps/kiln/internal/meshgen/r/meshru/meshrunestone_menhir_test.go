package meshru

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshMenhirAllStylesAndValidity(t *testing.T) {
	cases := []struct {
		style         string
		wantMaterials []string
	}{
		{
			style:         mmnhStyleCeltic,
			wantMaterials: []string{"menhir_granite", "menhir_moss_slate", "menhir_rune_glow"},
		},
		{
			style:         mmnhStyleRunic,
			wantMaterials: []string{"menhir_granite", "menhir_moss_slate", "menhir_rune_glow"},
		},
		{
			style:         mmnhStyleForest,
			wantMaterials: []string{"menhir_granite", "menhir_moss_slate", "menhir_roots", "menhir_hemp_cord", "menhir_rune_glow"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			built, rep, err := mmnhBuildMenhir(mmnhOptions{
				Style:  tc.style,
				Width:  mmnhDefaultWidth,
				Depth:  mmnhDefaultDepth,
				Height: mmnhDefaultHeight,
				Glow:   true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mmnhBuildMenhir(%s) error: %v", tc.style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("style %s: empty geometry verts=%d tris=%d", tc.style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != len(tc.wantMaterials) {
				t.Fatalf("style %s: got %d submeshes (%v), want %d (%v)", tc.style, rep.Submeshes, rep.Materials, len(tc.wantMaterials), tc.wantMaterials)
			}
			for i, want := range tc.wantMaterials {
				if rep.Materials[i] != want {
					t.Fatalf("style %s: material[%d] = %q, want %q", tc.style, i, rep.Materials[i], want)
				}
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: not grounded on y=0, minY=%v", tc.style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < mmnhDefaultHeight*0.95 {
				t.Fatalf("style %s: maxY=%v smaller than expected height %v", tc.style, rep.BoundsMax[1], mmnhDefaultHeight)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.style, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.style, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if !mmnhIsFinite(float64(pos.X)) || !mmnhIsFinite(float64(pos.Y)) || !mmnhIsFinite(float64(pos.Z)) {
							t.Fatalf("style %s part %s vert %d: non-finite position %v", tc.style, p.Material.Name, i, pos)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d: non-unit length %v", tc.style, p.Material.Name, i, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if !mmnhIsFinite(float64(uv.X)) || !mmnhIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %s uv %d: non-finite uv %v", tc.style, p.Material.Name, i, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.style, p.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshMenhirGlowToggleAndDimensions(t *testing.T) {
	// -lit=false switches carved runes from emissive menhir_rune_glow to menhir_carved_stone.
	_, repGlow, err := mmnhBuildMenhir(mmnhOptions{
		Style:  mmnhStyleForest,
		Width:  1.2,
		Depth:  0.75,
		Height: 3.6,
		Glow:   true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("forest glow=true failed: %v", err)
	}
	_, repNoGlow, err := mmnhBuildMenhir(mmnhOptions{
		Style:  mmnhStyleForest,
		Width:  1.2,
		Depth:  0.75,
		Height: 3.6,
		Glow:   false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("forest glow=false failed: %v", err)
	}
	if repNoGlow.Vertices != repGlow.Vertices || repNoGlow.Triangles != repGlow.Triangles {
		t.Fatalf("glow toggle changed mesh topology: glow=(%d,%d) noGlow=(%d,%d)",
			repGlow.Vertices, repGlow.Triangles, repNoGlow.Vertices, repNoGlow.Triangles)
	}
	hasCarved := false
	for _, m := range repNoGlow.Materials {
		if m == "menhir_rune_glow" {
			t.Fatalf("glow=false should not emit menhir_rune_glow material")
		}
		if m == "menhir_carved_stone" {
			hasCarved = true
		}
	}
	if !hasCarved {
		t.Fatalf("glow=false expected menhir_carved_stone material, got %v", repNoGlow.Materials)
	}

	// Larger height/width/depth increases bounding box proportionally while staying grounded.
	_, repSmall, err := mmnhBuildMenhir(mmnhOptions{
		Style:  mmnhStyleRunic,
		Width:  1.0,
		Depth:  0.6,
		Height: 2.5,
		Glow:   true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("small runic failed: %v", err)
	}
	_, repLarge, err := mmnhBuildMenhir(mmnhOptions{
		Style:  mmnhStyleRunic,
		Width:  2.0,
		Depth:  1.2,
		Height: 5.0,
		Glow:   true,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("large runic failed: %v", err)
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1]*1.8 {
		t.Fatalf("expected taller menhir: small=%v large=%v", repSmall.BoundsMax[1], repLarge.BoundsMax[1])
	}
	if math.Abs(repLarge.BoundsMin[1]) > 1e-4 {
		t.Fatalf("large runic not grounded on y=0: minY=%v", repLarge.BoundsMin[1])
	}
}

func TestMeshMenhirDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mmnhOptions{
		Style:  mmnhStyleCeltic,
		Width:  1.3,
		Depth:  0.8,
		Height: 4.0,
		Glow:   true,
		Seed:   42,
	}
	if _, err := mmnhWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmnhWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := mmnhWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("same seed produced non-identical GLBs")
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("different seeds produced identical GLBs")
	}
}

func TestMeshMenhirCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "forest.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mmnhCommand}, []string{
		"gen", "mesh", "runestone",
		"-style", "forest",
		"-width", "1.4",
		"-depth", "0.85",
		"-height", "4.2",
		"-lit",
		"-seed", "17",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh runestone forest exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmnhResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Style != "forest" || !doc.Glow || doc.Submeshes != 5 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in forest GLB, got %d", len(g.Materials))
	}

	// Plain text CLI run for runic style with glow disabled.
	outPlain := filepath.Join(dir, "runic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mmnhCommand}, []string{
		"gen", "mesh", "runestone",
		"-style", "runic",
		"-height", "3.8",
		"-lit=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh runestone runic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "style=runic") || !strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMenhirCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "runestone"},
		{"gen", "mesh", "runestone", "extra.glb", "-o", outPath},
		{"gen", "mesh", "runestone", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "runestone", "-width", "0", "-o", outPath},
		{"gen", "mesh", "runestone", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "runestone", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "runestone", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "runestone", "-height", "0", "-o", outPath},
		{"gen", "mesh", "runestone", "-height", "-3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mmnhCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
