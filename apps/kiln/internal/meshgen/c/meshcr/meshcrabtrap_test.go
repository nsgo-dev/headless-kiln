package meshcr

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

func TestMeshCrabTrapAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantMinMats  int
		wantMaterial string
	}{
		{"lobster", 5, "crabtrap_oak_lath"},
		{"kingcrab", 4, "crabtrap_rusted_steel"},
		{"creel", 5, "crabtrap_wicker"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "crabtrap",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh crabtrap %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrptResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Buoy || !doc.Rope || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.wantMinMats ||
				len(doc.Materials) != doc.Submeshes || doc.Bytes == 0 {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v bytes=%d",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials, doc.Bytes)
			}
			if !mcrptContainsString(doc.Materials, tc.wantMaterial) {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.wantMaterial, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.3 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			if len(raw) != doc.Bytes {
				t.Fatalf("%s byte length %d != report bytes %d", tc.name, len(raw), doc.Bytes)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			defW, defD, defH, _ := mcrptDefaultDims(tc.name)
			built, _, err := mcrptBuild(mcrptOptions{
				Style:  tc.name,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Buoy:   true,
				Rope:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcrptBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if mcrptBadFloat(v.X) || mcrptBadFloat(v.Y) || mcrptBadFloat(v.Z) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if mcrptBadFloat(uv.X) || mcrptBadFloat(uv.Y) {
							t.Fatalf("%s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshCrabTrapDeterministicOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "crabtrap", "-style", "lobster", "-seed", "77", "-o", out}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen mesh crabtrap exit %d: %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=lobster") {
			t.Fatalf("expected human summary, got %q", stdout.String())
		}
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("gen mesh crabtrap output is not deterministic (%d vs %d bytes)", len(rawA), len(rawB))
	}
}

func TestMeshCrabTrapTogglesAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()

	// Bare kingcrab pot without buoy or rope.
	barePath := filepath.Join(dir, "kingcrab_bare.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "crabtrap",
		"-style", "kingcrab",
		"-width", "1.8",
		"-depth", "1.5",
		"-height", "0.9",
		"-buoy=false",
		"-rope=false",
		"-json",
		"-o", barePath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kingcrab bare exit %d: %s", code, stderr.String())
	}

	var doc mcrptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Buoy || doc.Rope {
		t.Fatalf("expected buoy=false rope=false, got buoy=%t rope=%t", doc.Buoy, doc.Rope)
	}
	if mcrptContainsString(doc.Materials, "crabtrap_buoy_orange") {
		t.Fatalf("buoy material should be omitted when -buoy=false: %v", doc.Materials)
	}
	spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
	spanY := doc.BoundsMax[1] - doc.BoundsMin[1]
	if spanX < 1.75 || spanY < 0.85 {
		t.Fatalf("custom dimensions not reflected in bounds: spanX=%.3f spanY=%.3f", spanX, spanY)
	}
}

func TestMeshCrabTrapValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "crabtrap"}},
		{"positional_arg", []string{"gen", "mesh", "crabtrap", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "crabtrap", "-style", "shrimp", "-o", outPath}},
		{"negative_width", []string{"gen", "mesh", "crabtrap", "-width", "-1", "-o", outPath}},
		{"huge_height", []string{"gen", "mesh", "crabtrap", "-height", "99", "-o", outPath}},
		{"tiny_depth", []string{"gen", "mesh", "crabtrap", "-depth", "0.01", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stdout=%q stderr=%q)",
					tc.name, ExitUsage, code, stdout.String(), stderr.String())
			}
		})
	}
}

func mcrptContainsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func mcrptBadFloat(f float32) bool {
	v := float64(f)
	return math.IsNaN(v) || math.IsInf(v, 0)
}
