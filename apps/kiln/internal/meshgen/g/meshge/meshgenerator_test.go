package meshge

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

func TestMeshGeneratorCLIJSON(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "diesel.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "generator",
		"-o", outPath,
		"-style", "diesel",
		"-scale", "1.25",
		"-lit=true",
		"-body-color", "#d49b24",
		"-frame-color", "#22262b",
		"-glow-color", "#ffe077",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK         bool     `json:"ok"`
		Command    string   `json:"command"`
		Output     string   `json:"output"`
		Style      string   `json:"style"`
		Scale      float64  `json:"scale"`
		Lit        bool     `json:"lit"`
		BodyColor  string   `json:"bodyColor"`
		FrameColor string   `json:"frameColor"`
		GlowColor  string   `json:"glowColor"`
		Meshes     int      `json:"meshes"`
		Vertices   int      `json:"vertices"`
		Triangles  int      `json:"triangles"`
		Materials  []string `json:"materials"`
		HasUVs     bool     `json:"hasUVs"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Style != "diesel" || math.Abs(doc.Scale-1.25) > 1e-6 || !doc.Lit {
		t.Fatalf("unexpected style/scale/lit: %+v", doc)
	}
	if doc.BodyColor != "#d49b24" || doc.FrameColor != "#22262b" || doc.GlowColor != "#ffe077" {
		t.Fatalf("unexpected colors: %+v", doc)
	}
	if doc.Meshes != 4 || len(doc.Materials) != 4 || !doc.HasUVs || doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected mesh stats: %+v", doc)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != 4 {
		t.Fatalf("gltf materials = %d, want 4", len(parsed.Materials))
	}
}

func TestMeshGeneratorCLIStylesText(t *testing.T) {
	dir := t.TempDir()

	for _, tc := range []struct {
		style string
		lit   string
	}{
		{"portable", "true"},
		{"transformer", "true"},
		{"steam", "true"},
		{"fusion", "false"},
	} {
		outPath := filepath.Join(dir, tc.style+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "generator",
			"-o", outPath,
			"-style", tc.style,
			"-lit=" + tc.lit,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("%s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style="+tc.style) || !strings.Contains(stdout.String(), "lit="+tc.lit) {
			t.Fatalf("%s unexpected stdout: %s", tc.style, stdout.String())
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("%s glb missing: %v", tc.style, err)
		}
	}
}

func TestMeshGeneratorCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "mesh", "generator"}, ExitUsage},
		{"positional-arg", []string{"gen", "mesh", "generator", "-o", outPath, "extra"}, ExitUsage},
		{"scale-too-low", []string{"gen", "mesh", "generator", "-o", outPath, "-scale", "0.25"}, ExitUsage},
		{"scale-too-high", []string{"gen", "mesh", "generator", "-o", outPath, "-scale", "2.5"}, ExitUsage},
		{"unknown-style", []string{"gen", "mesh", "generator", "-o", outPath, "-style", "solar"}, ExitFailed},
		{"bad-color", []string{"gen", "mesh", "generator", "-o", outPath, "-body-color", "nope"}, ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("%s: exit %d, want %d (stderr=%s)", tc.name, code, tc.wantCode, stderr.String())
			}
		})
	}

	// JSON failure envelope
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "generator", "-o", outPath, "-style", "invalid", "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("json failure exit %d, want %d", code, ExitFailed)
	}
	var failDoc struct {
		OK      bool   `json:"ok"`
		Command string `json:"command"`
		Error   string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\nraw: %s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "gen" || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
