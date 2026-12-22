package meshcat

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

func TestMeshCatapultCLIJSON(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "trebuchet.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "catapult",
		"-o", outPath,
		"-style", "trebuchet",
		"-length", "4.2",
		"-height", "3.6",
		"-arm-angle", "40",
		"-loaded=true",
		"-wood-color", "#5c3d24",
		"-metal-color", "#2f3338",
		"-stone-color", "#7a7872",
		"-seed", "77",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool       `json:"ok"`
		Command   string     `json:"command"`
		Output    string     `json:"output"`
		Style     string     `json:"style"`
		Length    float64    `json:"length"`
		Height    float64    `json:"height"`
		ArmAngle  float64    `json:"armAngle"`
		Loaded    bool       `json:"loaded"`
		Seed      int64      `json:"seed"`
		Parts     int        `json:"parts"`
		Materials []string   `json:"materials"`
		Vertices  int        `json:"vertices"`
		Triangles int        `json:"triangles"`
		BoundsMin [3]float64 `json:"boundsMin"`
		BoundsMax [3]float64 `json:"boundsMax"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "trebuchet" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.Output != outPath || doc.Parts < 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: BoundsMin=%v", doc.BoundsMin)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) == 0 || len(parsed.Materials) != doc.Parts {
		t.Fatalf("decoded glb mismatch: meshes=%d mats=%d want %d", len(parsed.Meshes), len(parsed.Materials), doc.Parts)
	}
}

func TestMeshCatapultCLITextAndAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"mangonel", "onager", "ram", "warwagon"} {
		outPath := filepath.Join(dir, style+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "catapult",
			"-o", outPath,
			"-style", style,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("style %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), style) {
			t.Fatalf("expected stdout to mention %s, got %q", style, stdout.String())
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("output missing for %s: %v", style, err)
		}
	}
}

func TestMeshCatapultCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")
	cases := [][]string{
		{"gen", "mesh", "catapult"},
		{"gen", "mesh", "catapult", "-o", outPath, "extra-arg"},
		{"gen", "mesh", "catapult", "-o", outPath, "-style", "unknown"},
		{"gen", "mesh", "catapult", "-o", outPath, "-arm-angle", "120"},
		{"gen", "mesh", "catapult", "-o", outPath, "-length", "0"},
		{"gen", "mesh", "catapult", "-o", outPath, "-height", "0"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
