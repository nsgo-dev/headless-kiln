package meshcan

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

func TestMeshCannonCLIJSONAndGLB(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "turret.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "cannon",
		"-o", outPath,
		"-style", "scifi",
		"-length", "2.4",
		"-elevation", "20",
		"-ammo",
		"-barrel-color", "#445566",
		"-carriage-color", "#22262E",
		"-accent-color", "#00F0FF",
		"-seed", "99",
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
		Elevation float64  `json:"elevation"`
		Ammo      bool     `json:"ammo"`
		Seed      int64    `json:"seed"`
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
	if doc.Style != "scifi" || doc.Length != 2.4 || doc.Elevation != 20 || !doc.Ammo || doc.Seed != 99 {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 4 {
		t.Fatalf("unexpected geometry counts: %+v", doc)
	}
	if math.Abs(doc.MinY) > 1e-4 || doc.MaxY <= 0.5 {
		t.Fatalf("unexpected Y bounds: min=%v max=%v", doc.MinY, doc.MaxY)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) != 4 {
		t.Fatalf("unexpected decoded glb: meshes=%d mats=%d", len(parsed.Meshes), len(parsed.Materials))
	}
}

func TestMeshCannonCLIMortarDefaultAndText(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "mortar.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "cannon",
		"-o", outPath,
		"-style", "mortar",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "mortar cannon") || !strings.Contains(out, "elev=45deg") {
		t.Fatalf("unexpected text output: %q", out)
	}
}

func TestMeshCannonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing -o", []string{"gen", "mesh", "cannon"}, ExitUsage},
		{"positional arg", []string{"gen", "mesh", "cannon", "-o", outPath, "extra"}, ExitUsage},
		{"bad style", []string{"gen", "mesh", "cannon", "-o", outPath, "-style", "catapult"}, ExitUsage},
		{"bad length", []string{"gen", "mesh", "cannon", "-o", outPath, "-length", "0.05"}, ExitUsage},
		{"bad elevation", []string{"gen", "mesh", "cannon", "-o", outPath, "-elevation", "80"}, ExitUsage},
		{"bad color", []string{"gen", "mesh", "cannon", "-o", outPath, "-barrel-color", "xyz"}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
