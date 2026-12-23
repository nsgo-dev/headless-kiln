package meshbe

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

func TestMeshBellCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTemple := filepath.Join(dir, "temple_bell.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bell",
		"-style", "temple",
		"-radius", "0.5",
		"-swing", "20",
		"-frame",
		"-bell-color", "#556655",
		"-wood-color", "#4a321f",
		"-json",
		"-o", outTemple,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bell exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbelResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTemple ||
		doc.Style != "temple" || !doc.Frame || doc.Submeshes != 3 ||
		math.Abs(doc.Radius-0.5) > 1e-6 || math.Abs(doc.Swing-20) > 1e-6 ||
		doc.BellColor != "#556655" || doc.WoodColor != "#4a321f" ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || doc.BoundsMax[1] <= 0 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outTemple)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Plain text run with default church style and -frame=false.
	outChurch := filepath.Join(dir, "church_bell.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bell",
		"-frame=false",
		"-o", outChurch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bell plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outChurch) ||
		!strings.Contains(stdout.String(), "style=church") ||
		!strings.Contains(stdout.String(), "frame=false") ||
		!strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBellCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bell"},
		{"gen", "mesh", "bell", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bell", "-style", "sleigh", "-o", outPath},
		{"gen", "mesh", "bell", "-radius", "-0.5", "-o", outPath},
		{"gen", "mesh", "bell", "-swing", "60", "-o", outPath},
		{"gen", "mesh", "bell", "-swing", "-50", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"gen", "mesh", "bell", "-bell-color", "gold", "-o", outPath},
		{"gen", "mesh", "bell", "-wood-color", "#12345", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
