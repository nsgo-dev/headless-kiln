package meshpl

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

func TestMeshPlaneCLIJSON(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "jet.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "plane",
		"-o", outPath,
		"-style", "jet",
		"-wingspan", "14.0",
		"-lit=true",
		"-hull-color", "#5A6978",
		"-trim-color", "#2C353E",
		"-glass-color", "#E0A838",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK         bool       `json:"ok"`
		Command    string     `json:"command"`
		Output     string     `json:"output"`
		Style      string     `json:"style"`
		Wingspan   float64    `json:"wingspan"`
		Lit        bool       `json:"lit"`
		HullColor  string     `json:"hullColor"`
		TrimColor  string     `json:"trimColor"`
		GlassColor string     `json:"glassColor"`
		Vertices   int        `json:"vertices"`
		Triangles  int        `json:"triangles"`
		Materials  []string   `json:"materials"`
		BoundsMin  [3]float64 `json:"boundsMin"`
		BoundsMax  [3]float64 `json:"boundsMax"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "jet" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if math.Abs(doc.Wingspan-14.0) > 1e-6 || !doc.Lit {
		t.Fatalf("unexpected wingspan/lit: %+v", doc)
	}
	if doc.HullColor != "#5A6978" || doc.TrimColor != "#2C353E" || doc.GlassColor != "#E0A838" {
		t.Fatalf("unexpected colors: %+v", doc)
	}
	if doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) < 5 {
		t.Fatalf("unexpected mesh stats: verts=%d tris=%d mats=%v", doc.Vertices, doc.Triangles, doc.Materials)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Materials) != len(doc.Materials) {
		t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(doc.Materials))
	}
}

func TestMeshPlaneCLIAllStylesText(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"biplane", "fighter", "jet", "seaplane", "airliner"} {
		outPath := filepath.Join(dir, style+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "plane", "-o", outPath, "-style", style, "-lit=false"}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("%s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), style) {
			t.Fatalf("%s stdout = %q, want style name", style, stdout.String())
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("%s output missing: %v", style, err)
		}
	}
}

func TestMeshPlaneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")
	cases := [][]string{
		{"gen", "mesh", "plane"},
		{"gen", "mesh", "plane", "-o", outPath, "extra"},
		{"gen", "mesh", "plane", "-o", outPath, "-wingspan", "-1"},
		{"gen", "mesh", "plane", "-o", outPath, "-style", "blimp"},
		{"gen", "mesh", "plane", "-o", outPath, "-hull-color", "nothex"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("args %v: expected non-zero exit code, got ExitOK", args)
		}
	}
}
