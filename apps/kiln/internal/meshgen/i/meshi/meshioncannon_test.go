package meshi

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

func TestMeshIonCannonAllStyles(t *testing.T) {
	styles := []string{"planetary", "orbital", "siege"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "ioncannon",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc micnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s unmarshal json: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("style %s unexpected doc: %+v", style, doc)
			}
			if !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 7 {
				t.Fatalf("style %s insufficient geometry or materials: verts=%d tris=%d submeshes=%d hasEmissive=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.HasEmissive)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < doc.Height*0.65 {
				t.Fatalf("style %s unexpectedly short: maxY=%.3f height=%.3f", style, doc.BoundsMax[1], doc.Height)
			}

			// Verify GLB parses cleanly and has matching PBR materials.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", style, len(g.Materials), doc.Submeshes)
			}

			// Validate internal built mesh integrity (finite positions, unit normals, finite UVs, valid indices).
			built, _, err := micnBuildModel(micnOptions{
				style: style,
				coils: micnDefaultCoils,
				seed:  42,
			})
			if err != nil {
				t.Fatalf("micnBuildModel(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s malformed attribute lengths", style, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if !micnIsFinite(float64(pos.X)) || !micnIsFinite(float64(pos.Y)) || !micnIsFinite(float64(pos.Z)) {
							t.Fatalf("style %s non-finite vertex position %+v", style, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s non-unit normal %+v (len=%.4f)", style, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if !micnIsFinite(float64(uv.X)) || !micnIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s non-finite uv %+v", style, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s out-of-range index %d >= %d", style, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshIonCannonCustomFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "custom_a.glb")
	outB := filepath.Join(dir, "custom_b.glb")
	outDiff := filepath.Join(dir, "custom_diff.glb")

	runArgs := func(out string, seed string, elev string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "ioncannon",
			"-style", "planetary",
			"-width", "18.5",
			"-depth", "18.5",
			"-height", "14.0",
			"-elevation", elev,
			"-azimuth", "35",
			"-coils", "7",
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	code, plain, stderr := runArgs(outA, "19", "55")
	if code != ExitOK {
		t.Fatalf("custom A exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(plain, outA) || !strings.Contains(plain, "style=planetary") ||
		!strings.Contains(plain, "elev=55.0deg") || !strings.Contains(plain, "azim=35.0deg") || !strings.Contains(plain, "coils=7") {
		t.Fatalf("unexpected plain output: %q", plain)
	}

	code, _, stderr = runArgs(outB, "19", "55")
	if code != ExitOK {
		t.Fatalf("custom B exit %d, stderr=%s", code, stderr)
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
		t.Fatalf("expected deterministic byte-identical GLB for identical flags and seed")
	}

	code, _, stderr = runArgs(outDiff, "99", "30")
	if code != ExitOK {
		t.Fatalf("custom diff exit %d, stderr=%s", code, stderr)
	}
	bytesDiff, err := os.ReadFile(outDiff)
	if err != nil {
		t.Fatalf("read diff: %v", err)
	}
	if bytes.Equal(bytesA, bytesDiff) {
		t.Fatalf("expected different GLB bytes for different seed/elevation")
	}
}

func TestMeshIonCannonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ioncannon"},
		{"gen", "mesh", "ioncannon", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-elevation", "-5", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-elevation", "90", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-azimuth", "400", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-azimuth", "-400", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-coils", "1", "-o", outPath},
		{"gen", "mesh", "ioncannon", "-coils", "13", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
