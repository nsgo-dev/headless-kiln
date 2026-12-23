package meshsw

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

func TestMeshSwordCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outScifi := filepath.Join(dir, "plasma_blade.glb")

	// JSON scifi run with custom length, blade-width, and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sword",
		"-style", "scifi",
		"-length", "1.25",
		"-blade-width", "0.05",
		"-blade-color", "#44eeff",
		"-guard-color", "#8899aa",
		"-grip-color", "#1f2228",
		"-json",
		"-o", outScifi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sword exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mswdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outScifi ||
		doc.Style != "scifi" || doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	spanY := doc.BoundsMax[1] - doc.BoundsMin[1]
	if math.Abs(spanY-1.25) > 1e-3 {
		t.Fatalf("unexpected Y span %v, want ~1.25", spanY)
	}
	if doc.BoundsMin[1] >= 0 || doc.BoundsMax[1] <= 0 {
		t.Fatalf("expected grip-centered pivot spanning Y<0..Y>0, got min=%v max=%v", doc.BoundsMin[1], doc.BoundsMax[1])
	}

	data, err := os.ReadFile(outScifi)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("glTF materials = %d, want 3", len(g.Materials))
	}

	// Plain text katana run.
	outKatana := filepath.Join(dir, "katana.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sword",
		"-style", "katana",
		"-o", outKatana,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sword katana exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outKatana) || !strings.Contains(stdout.String(), "style=katana") || !strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSwordCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sword"},
		{"gen", "mesh", "sword", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sword", "-style", "axe", "-o", outPath},
		{"gen", "mesh", "sword", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "sword", "-blade-width", "-0.05", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "sword", "-blade-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
