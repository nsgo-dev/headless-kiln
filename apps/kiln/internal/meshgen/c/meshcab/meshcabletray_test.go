package meshcab

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCableTrayAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"ladder", "basket", "scifi"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mcbltBuildScene(mcbltOptions{
				Style:    style,
				Length:   mcbltDefaultLength,
				Width:    mcbltDefaultWidth,
				Height:   mcbltDefaultHeight,
				Cables:   mcbltDefaultCables,
				Mount:    mcbltDefaultMount,
				Material: mcbltDefaultMaterialForStyle(style),
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mcbltBuildScene(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit=true", style)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", style)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						style, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", style, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, nl, n)
					}
					uv := uvs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, uv)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, k, len(pos))
					}
				}
			}
		})
	}
}

func TestMeshCableTrayVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mcbltOptions{
		Style:    "basket",
		Length:   3.4,
		Width:    0.65,
		Height:   0.95,
		Cables:   6,
		Mount:    "both",
		Material: "painted",
		Lit:      true,
		Seed:     77,
	}
	if _, err := mcbltWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcbltWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Unlit disables emissive flag.
	_, unlitRep, err := mcbltBuildScene(mcbltOptions{
		Style:    "scifi",
		Length:   mcbltDefaultLength,
		Width:    mcbltDefaultWidth,
		Height:   mcbltDefaultHeight,
		Cables:   4,
		Mount:    "trapeze",
		Material: "titanium",
		Lit:      false,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	// Changing cables, mount, material, and seed changes the generated GLB bytes.
	base := mcbltOptions{
		Style:    "ladder",
		Length:   3.0,
		Width:    0.60,
		Height:   0.85,
		Cables:   2,
		Mount:    "trapeze",
		Material: "galvanized",
		Lit:      true,
		Seed:     5,
	}
	outBase := filepath.Join(dir, "base.glb")
	if _, err := mcbltWriteGLB(outBase, base); err != nil {
		t.Fatalf("write base: %v", err)
	}
	bBase, _ := os.ReadFile(outBase)

	variants := []struct {
		name string
		mod  func(*mcbltOptions)
	}{
		{"cables8", func(o *mcbltOptions) { o.Cables = 8 }},
		{"cantilever", func(o *mcbltOptions) { o.Mount = "cantilever" }},
		{"weathered", func(o *mcbltOptions) { o.Material = "weathered" }},
		{"seed99", func(o *mcbltOptions) { o.Seed = 99 }},
	}
	for _, v := range variants {
		vo := base
		v.mod(&vo)
		p := filepath.Join(dir, v.name+".glb")
		if _, err := mcbltWriteGLB(p, vo); err != nil {
			t.Fatalf("write %s: %v", v.name, err)
		}
		bv, _ := os.ReadFile(p)
		if bytes.Equal(bBase, bv) {
			t.Fatalf("expected different GLB for variant %s", v.name)
		}
	}
}

func TestMeshCableTrayCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLadder := filepath.Join(dir, "ladder.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cabletray",
		"-style", "ladder",
		"-length", "3.6",
		"-width", "0.65",
		"-height", "0.95",
		"-cables", "6",
		"-mount", "both",
		"-material", "galvanized",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-out", outLadder,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcabletray ladder exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcbltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLadder ||
		doc.Style != "ladder" || doc.Cables != 6 || doc.Mount != "both" ||
		doc.Material != "galvanized" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLadder)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for scifi style.
	outSciFi := filepath.Join(dir, "scifi.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cabletray",
		"-style", "scifi",
		"-cables", "4",
		"-mount", "cantilever",
		"-lit=false",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcabletray scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "style=scifi") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCableTrayCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cabletray"},
		{"gen", "mesh", "cabletray", "extra.glb", "-out", outPath},
		{"gen", "mesh", "cabletray", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "cabletray", "-length", "0", "-out", outPath},
		{"gen", "mesh", "cabletray", "-width", "-0.5", "-out", outPath},
		{"gen", "mesh", "cabletray", "-height", "0", "-out", outPath},
		{"gen", "mesh", "cabletray", "-cables", "1", "-out", outPath},
		{"gen", "mesh", "cabletray", "-cables", "9", "-out", outPath},
		{"gen", "mesh", "cabletray", "-mount", "ceiling", "-out", outPath},
		{"gen", "mesh", "cabletray", "-material", "wood", "-out", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}
