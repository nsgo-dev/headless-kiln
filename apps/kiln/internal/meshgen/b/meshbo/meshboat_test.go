package meshbo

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

func TestMeshBoatCLIJSON(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "rowboat.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "boat",
		"-o", outPath,
		"-style", "rowboat",
		"-length", "4.0",
		"-beam", "1.5",
		"-oars=true",
		"-sail=true",
		"-hull-color", "#8B5A2B",
		"-trim-color", "#3E2723",
		"-sail-color", "#F5EFE0",
		"-seed", "7",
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
		Beam      float64    `json:"beam"`
		Oars      bool       `json:"oars"`
		Sail      bool       `json:"sail"`
		Seed      int64      `json:"seed"`
		Vertices  int        `json:"vertices"`
		Triangles int        `json:"triangles"`
		Materials []string   `json:"materials"`
		MinY      float64    `json:"minY"`
		MaxY      float64    `json:"maxY"`
		BoundsMin [3]float64 `json:"boundsMin"`
		BoundsMax [3]float64 `json:"boundsMax"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "rowboat" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if !doc.Oars || !doc.Sail || doc.Seed != 7 {
		t.Fatalf("unexpected options: %+v", doc)
	}
	if doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected mesh stats: verts=%d tris=%d mats=%v", doc.Vertices, doc.Triangles, doc.Materials)
	}
	if math.Abs(doc.MinY) > 1e-4 {
		t.Fatalf("MinY = %v, want 0", doc.MinY)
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
		t.Fatalf("decoded materials = %d, want 3", len(parsed.Materials))
	}
}

func TestMeshBoatCLILongboatDefaultSail(t *testing.T) {
	dir := t.TempDir()
	outDefault := filepath.Join(dir, "longboat_default.glb")
	outNoSail := filepath.Join(dir, "longboat_nosail.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "boat", "-o", outDefault, "-style", "longboat", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("longboat default exit %d, stderr=%s", code, stderr.String())
	}
	var d1 struct {
		Sail      bool     `json:"sail"`
		Materials []string `json:"materials"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &d1); err != nil {
		t.Fatalf("unmarshal d1: %v", err)
	}
	if !d1.Sail {
		t.Fatalf("expected longboat to default sail=true")
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"gen", "mesh", "boat", "-o", outNoSail, "-style", "longboat", "-sail=false", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("longboat -sail=false exit %d, stderr=%s", code, stderr.String())
	}
	var d2 struct {
		Sail      bool     `json:"sail"`
		Materials []string `json:"materials"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &d2); err != nil {
		t.Fatalf("unmarshal d2: %v", err)
	}
	if d2.Sail {
		t.Fatalf("expected -sail=false to disable sail on longboat")
	}
}

func TestMeshBoatCLITextAndOtherStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"canoe", "raft", "skiff"} {
		outPath := filepath.Join(dir, style+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "boat", "-o", outPath, "-style", style, "-oars=false"}, nil, &stdout, &stderr)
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

func TestMeshBoatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")
	cases := [][]string{
		{"gen", "mesh", "boat"},
		{"gen", "mesh", "boat", "-o", outPath, "extra"},
		{"gen", "mesh", "boat", "-o", outPath, "-length", "0"},
		{"gen", "mesh", "boat", "-o", outPath, "-beam", "-1"},
		{"gen", "mesh", "boat", "-o", outPath, "-style", "submarine"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("args %v: expected non-zero exit code, got ExitOK", args)
		}
	}
}
