package meshla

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

func TestMeshLanternCLIJSON(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "medieval.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "lantern",
		"-o", outPath,
		"-style", "medieval",
		"-height", "0.55",
		"-lit=true",
		"-handle=true",
		"-frame-color", "#202226",
		"-glow-color", "#ffbb44",
		"-seed", "7",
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
		Height     float64  `json:"height"`
		Lit        bool     `json:"lit"`
		Handle     bool     `json:"handle"`
		FrameColor string   `json:"frameColor"`
		GlowColor  string   `json:"glowColor"`
		Seed       int64    `json:"seed"`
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
	if doc.Style != "medieval" || math.Abs(doc.Height-0.55) > 1e-3 {
		t.Fatalf("unexpected style/height: %+v", doc)
	}
	if !doc.Lit || !doc.Handle || doc.Seed != 7 {
		t.Fatalf("unexpected flags: %+v", doc)
	}
	if doc.FrameColor != "#202226" || doc.GlowColor != "#ffbb44" {
		t.Fatalf("unexpected colors: %+v", doc)
	}
	if doc.Meshes != 3 || len(doc.Materials) != 3 || !doc.HasUVs || doc.Vertices == 0 || doc.Triangles == 0 {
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
	if len(parsed.Materials) != 3 {
		t.Fatalf("gltf materials = %d, want 3", len(parsed.Materials))
	}
}

func TestMeshLanternCLIStylesText(t *testing.T) {
	dir := t.TempDir()

	// Stone default height (1.4m)
	stonePath := filepath.Join(dir, "toro.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "lantern", "-o", stonePath, "-style", "stone"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("stone exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=stone") || !strings.Contains(stdout.String(), "height=1.4m") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}

	// Paper unlit without handle
	paperPath := filepath.Join(dir, "chochin.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "lantern", "-o", paperPath, "-style", "paper", "-lit=false", "-handle=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("paper exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "lit=false") || !strings.Contains(stdout.String(), "handle=false") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}

	// Wall style
	wallPath := filepath.Join(dir, "wall.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "lantern", "-o", wallPath, "-style", "wall"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("wall exit %d, stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(wallPath); err != nil {
		t.Fatalf("wall glb missing: %v", err)
	}
}

func TestMeshLanternCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing-o", []string{"gen", "mesh", "lantern"}, ExitUsage},
		{"positional-arg", []string{"gen", "mesh", "lantern", "-o", outPath, "extra"}, ExitUsage},
		{"negative-height", []string{"gen", "mesh", "lantern", "-o", outPath, "-height", "-1"}, ExitUsage},
		{"unknown-style", []string{"gen", "mesh", "lantern", "-o", outPath, "-style", "laser"}, ExitFailed},
		{"bad-color", []string{"gen", "mesh", "lantern", "-o", outPath, "-frame-color", "nope"}, ExitFailed},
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
	code := Run([]string{"gen", "mesh", "lantern", "-o", outPath, "-style", "invalid", "-json"}, nil, &stdout, &stderr)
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
