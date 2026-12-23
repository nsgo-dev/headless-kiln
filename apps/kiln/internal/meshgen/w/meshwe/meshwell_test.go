package meshwe

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshWellCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVillage := filepath.Join(dir, "village_well.glb")

	// JSON village run with custom colors, dimensions, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "well",
		"-style", "village",
		"-radius", "0.85",
		"-wall-height", "0.95",
		"-segments", "18",
		"-stone-color", "#8f8b82",
		"-wood-color", "#6b472b",
		"-roof-color", "#523829",
		"-seed", "7",
		"-json",
		"-o", outVillage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh well village exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVillage ||
		doc.Style != "village" || !doc.Roof || !doc.Bucket ||
		doc.Segments != 18 || doc.Seed != 7 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outVillage)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material village well GLB, got %d materials", len(g.Materials))
	}

	// Plain text stone run (style default roof=false) and explicit -bucket=false.
	outStone := filepath.Join(dir, "stone_well.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "well",
		"-style", "stone",
		"-bucket=false",
		"-o", outStone,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh well stone exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStone) ||
		!strings.Contains(stdout.String(), "style=stone") ||
		!strings.Contains(stdout.String(), "roof=false") ||
		!strings.Contains(stdout.String(), "bucket=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Explicit -roof=true on desert and -roof=false on oriental.
	outDesert := filepath.Join(dir, "desert_well.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "well",
		"-style", "desert",
		"-roof=true",
		"-json",
		"-o", outDesert,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh well desert exit %d, stderr=%s", code, stderr.String())
	}
	var desertDoc mwelResult
	if err := json.Unmarshal(stdout.Bytes(), &desertDoc); err != nil {
		t.Fatalf("unmarshal desert json: %v", err)
	}
	if desertDoc.Style != "desert" || !desertDoc.Roof || !desertDoc.Bucket {
		t.Fatalf("unexpected desert doc: %+v", desertDoc)
	}

	outOriental := filepath.Join(dir, "oriental_well.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "well",
		"-style", "oriental",
		"-roof=false",
		"-json",
		"-o", outOriental,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh well oriental exit %d, stderr=%s", code, stderr.String())
	}
	var orientalDoc mwelResult
	if err := json.Unmarshal(stdout.Bytes(), &orientalDoc); err != nil {
		t.Fatalf("unmarshal oriental json: %v", err)
	}
	if orientalDoc.Style != "oriental" || orientalDoc.Roof {
		t.Fatalf("expected oriental with roof=false, got %+v", orientalDoc)
	}
}

func TestMeshWellCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "well"}},
		{"extra positional arg", []string{"gen", "mesh", "well", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "well", "-style", "cyberpunk", "-o", out}},
		{"radius too small", []string{"gen", "mesh", "well", "-radius", "0.1", "-o", out}},
		{"wall-height too large", []string{"gen", "mesh", "well", "-wall-height", "9", "-o", out}},
		{"segments too low", []string{"gen", "mesh", "well", "-segments", "2", "-o", out}},
		{"bad stone color", []string{"gen", "mesh", "well", "-stone-color", "nothex", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
