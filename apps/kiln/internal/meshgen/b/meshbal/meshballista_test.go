package meshbal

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

func TestMeshBallistaCLIJSON(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "elven_ballista.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "ballista",
		"-o", outPath,
		"-style", "elven",
		"-length", "2.4",
		"-span", "2.1",
		"-elevation", "15",
		"-loaded=true",
		"-wood-color", "#4b382a",
		"-metal-color", "#6e747c",
		"-rope-color", "#d2be96",
		"-seed", "7",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool    `json:"ok"`
		Command   string  `json:"command"`
		Output    string  `json:"output"`
		Style     string  `json:"style"`
		Length    float64 `json:"length"`
		Span      float64 `json:"span"`
		Elevation float64 `json:"elevation"`
		Loaded    bool    `json:"loaded"`
		Seed      int64   `json:"seed"`
		Materials int     `json:"materials"`
		Vertices  int     `json:"vertices"`
		Triangles int     `json:"triangles"`
		MinY      float64 `json:"minY"`
		MaxY      float64 `json:"maxY"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Style != "elven" || !doc.Loaded || doc.Seed != 7 {
		t.Fatalf("unexpected options in report: %+v", doc)
	}
	if doc.Materials != 5 {
		t.Fatalf("Materials = %d, want 5 for elven", doc.Materials)
	}
	if doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
	}
	if math.Abs(doc.MinY) > 1e-4 {
		t.Fatalf("MinY = %v, want 0.0", doc.MinY)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != 5 {
		t.Fatalf("decoded glb materials = %d, want 5", len(parsed.Materials))
	}
}

func TestMeshBallistaCLITextAndStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"siege", "scorpion", "rampart", "harpoon", "elven"} {
		outPath := filepath.Join(dir, style+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "ballista",
			"-o", outPath,
			"-style", style,
			"-loaded=false",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("style %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style="+style) {
			t.Fatalf("stdout missing style=%s: %s", style, stdout.String())
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load(%s): %v", style, err)
		}
	}
}

func TestMeshBallistaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")
	cases := [][]string{
		{"gen", "mesh", "ballista"},
		{"gen", "mesh", "ballista", "-o", outPath, "extra"},
		{"gen", "mesh", "ballista", "-o", outPath, "-length", "0.1"},
		{"gen", "mesh", "ballista", "-o", outPath, "-span", "0"},
		{"gen", "mesh", "ballista", "-o", outPath, "-elevation", "60"},
		{"gen", "mesh", "ballista", "-o", outPath, "-elevation", "-25"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Unknown style returns ExitFailed from author validation.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "ballista", "-o", outPath, "-style", "catapult"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("unknown style exit = %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
