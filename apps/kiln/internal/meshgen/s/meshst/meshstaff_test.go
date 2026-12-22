package meshst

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

func TestMeshStaffCLIJSONAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cleric_staff.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "staff",
		"-o", outPath,
		"-style", "cleric",
		"-length", "2.1",
		"-glow=false",
		"-shaft-color", "#e0d8c8",
		"-metal-color", "#f0c850",
		"-gem-color", "#ffee66",
		"-seed", "7",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool     `json:"ok"`
		Command   string   `json:"command"`
		Output    string   `json:"output"`
		Style     string   `json:"style"`
		Length    float64  `json:"length"`
		Glow      bool     `json:"glow"`
		Seed      int64    `json:"seed"`
		Meshes    int      `json:"meshes"`
		Vertices  int      `json:"vertices"`
		Triangles int      `json:"triangles"`
		Materials []string `json:"materials"`
		MinY      float64  `json:"minY"`
		MaxY      float64  `json:"maxY"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Output != outPath || doc.Style != "cleric" || doc.Glow || doc.Seed != 7 {
		t.Fatalf("unexpected fields: %+v", doc)
	}
	if doc.Meshes != 4 || len(doc.Materials) != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected mesh stats: %+v", doc)
	}
	if doc.MinY >= 0 || doc.MaxY <= 0 {
		t.Fatalf("expected grip-centered bounds, got [%.4f..%.4f]", doc.MinY, doc.MaxY)
	}
	if math.Abs(doc.Length-2.1) > 0.25 {
		t.Fatalf("Length = %.4f, want ~2.1", doc.Length)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read GLB: %v", err)
	}
	loaded, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(loaded.Materials) != 4 {
		t.Fatalf("loaded materials = %d, want 4", len(loaded.Materials))
	}
}

func TestMeshStaffCLIScepterDefaultLengthAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "scepter.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "staff",
		"-o", outPath,
		"-style", "scepter",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "style=scepter") || !strings.Contains(line, "glow=true") {
		t.Fatalf("unexpected plain output: %q", line)
	}

	// Verify scepter default length (~0.65m) via JSON mode.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "staff",
		"-o", outPath,
		"-style", "scepter",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run json exit %d, stderr=%s", code, stderr.String())
	}
	var doc struct {
		Length float64 `json:"length"`
		Glow   bool    `json:"glow"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !doc.Glow || math.Abs(doc.Length-0.65) > 0.08 {
		t.Fatalf("scepter defaults: glow=%v len=%.4f, want glow=true len~0.65", doc.Glow, doc.Length)
	}
}

func TestMeshStaffCLIUsageAndValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing -o", args: []string{"gen", "mesh", "staff", "-style", "arcane"}},
		{name: "positional arg", args: []string{"gen", "mesh", "staff", "-o", outPath, "extra"}},
		{name: "negative length", args: []string{"gen", "mesh", "staff", "-o", outPath, "-length", "-1"}},
		{name: "unknown style", args: []string{"gen", "mesh", "staff", "-o", outPath, "-style", "wand"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("Run(%v) exited OK, want error", tc.args)
			}
		})
	}
}
