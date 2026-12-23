package meshcab

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCabinetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWardrobe := filepath.Join(dir, "wardrobe.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cabinet",
		"-style", "wardrobe",
		"-width", "1.2",
		"-depth", "0.6",
		"-height", "2.1",
		"-open-angle", "75",
		"-body-color", "#5e3a20",
		"-trim-color", "#402412",
		"-handle-color", "#d4af37",
		"-seed", "7",
		"-json",
		"-o", outWardrobe,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cabinet exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcbnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWardrobe ||
		doc.Style != "wardrobe" || doc.OpenAngle != 75 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 {
		t.Fatalf("expected grounded BoundsMin[1]==0, got %g", doc.BoundsMin[1])
	}
	if doc.BoundsMax[2] <= 0.65 {
		t.Fatalf("expected open wardrobe doors (75 deg) to extend BoundsMax[2] > 0.65, got %g", doc.BoundsMax[2])
	}

	raw, err := os.ReadFile(outWardrobe)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 4 || len(g.Meshes) == 0 {
		t.Fatalf("unexpected glTF materials=%d meshes=%d", len(g.Materials), len(g.Meshes))
	}

	// Plain text run with filing cabinet style and pulled-out top drawer.
	outFiling := filepath.Join(dir, "filing.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cabinet",
		"-style", "filing",
		"-open-angle", "60",
		"-o", outFiling,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cabinet filing exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outFiling) ||
		!strings.Contains(stdout.String(), "style=filing") ||
		!strings.Contains(stdout.String(), "open=60.0deg") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCabinetCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cabinet"},
		{"gen", "mesh", "cabinet", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cabinet", "-style", "crate", "-o", outPath},
		{"gen", "mesh", "cabinet", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "cabinet", "-width", "0.01", "-o", outPath},
		{"gen", "mesh", "cabinet", "-depth", "100", "-o", outPath},
		{"gen", "mesh", "cabinet", "-height", "-2", "-o", outPath},
		{"gen", "mesh", "cabinet", "-open-angle", "-5", "-o", outPath},
		{"gen", "mesh", "cabinet", "-open-angle", "130", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cabinet", "-handle-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
