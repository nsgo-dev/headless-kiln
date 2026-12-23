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

func TestMeshCrystalCLIJSONAndGLB(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "mana_spire.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"gen", "mesh", "crystal",
		"-style", "spire",
		"-height", "2.2",
		"-shards", "9",
		"-sides", "6",
		"-glow=true",
		"-base=true",
		"-crystal-color", "#7a5cff",
		"-base-color", "#2f323a",
		"-seed", "19",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen mesh crystal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected json envelope: %+v", doc)
	}
	if doc.Style != "spire" || doc.Shards != 9 || doc.Sides != 6 || !doc.Glow || !doc.Base {
		t.Fatalf("unexpected report fields: %+v", doc.MeshCrystalReport)
	}
	if doc.CrystalColor != "#7a5cff" || doc.BaseColor != "#2f323a" || doc.Seed != 19 {
		t.Fatalf("unexpected color/seed fields: %+v", doc.MeshCrystalReport)
	}
	if doc.Submeshes != 2 || len(doc.Materials) != 2 || doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected mesh stats: %+v", doc.MeshCrystalReport)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 || math.Abs(doc.BoundsMax[1]-2.2) > 1e-3 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != 2 {
		t.Fatalf("parsed materials=%d, want 2", len(parsed.Materials))
	}
}

func TestMeshCrystalCLIAllStylesTextOutput(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"cluster", "spire", "geode", "ore", "floating"} {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "crystal",
				"-style", style,
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style=%s exit=%d stderr=%s", style, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "style="+style) {
				t.Errorf("stdout %q missing style=%s", stdout.String(), style)
			}
			if _, err := os.Stat(outPath); err != nil {
				t.Errorf("missing output file %s: %v", outPath, err)
			}
		})
	}
}

func TestMeshCrystalCLIToggles(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "raw_shard.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"gen", "mesh", "crystal",
		"-style", "floating",
		"-shards", "5",
		"-sides", "8",
		"-glow=false",
		"-base=false",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}

	var doc mcryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Glow || doc.Base || doc.Submeshes != 1 {
		t.Fatalf("expected glow=false base=false submeshes=1, got %+v", doc.MeshCrystalReport)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != 1 {
		t.Fatalf("expected 1 material, got %d", len(parsed.Materials))
	}
	em := parsed.Materials[0].EmissiveFactor
	if em.X != 0 || em.Y != 0 || em.Z != 0 {
		t.Fatalf("expected zero emissive when -glow=false, got %+v", em)
	}
}

func TestMeshCrystalCLIValidationErrors(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "err.glb")
	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_output", []string{"gen", "mesh", "crystal"}, ExitUsage},
		{"unexpected_positional", []string{"gen", "mesh", "crystal", "extra.glb", "-o", outPath}, ExitUsage},
		{"invalid_style", []string{"gen", "mesh", "crystal", "-style", "pyramid", "-o", outPath}, ExitUsage},
		{"non_positive_height", []string{"gen", "mesh", "crystal", "-height", "0", "-o", outPath}, ExitUsage},
		{"shards_out_of_range", []string{"gen", "mesh", "crystal", "-shards", "30", "-o", outPath}, ExitUsage},
		{"sides_out_of_range", []string{"gen", "mesh", "crystal", "-sides", "3", "-o", outPath}, ExitUsage},
		{"invalid_color", []string{"gen", "mesh", "crystal", "-crystal-color", "not-a-color", "-o", outPath}, ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("case %s: exit=%d, want %d (stderr=%s)", tc.name, code, tc.wantCode, stderr.String())
			}
		})
	}
}
