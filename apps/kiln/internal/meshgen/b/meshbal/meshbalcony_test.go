package meshbal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBalconyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outModern := filepath.Join(dir, "modern_balcony.glb")

	// JSON modern balcony run with custom dimensions and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "balcony",
		"-style", "modern",
		"-width", "3.2",
		"-depth", "1.3",
		"-rail-height", "1.1",
		"-deck-color", "#9ca2a8",
		"-rail-color", "#383d42",
		"-json",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh balcony exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outModern ||
		doc.Style != "modern" || !doc.Corbels || doc.Submeshes != 3 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outModern)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials for modern (deck, rail, glass), got %d", len(g.Materials))
	}

	// Plain text iron balcony with -corbels=false.
	outIron := filepath.Join(dir, "iron_no_corbels.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "balcony",
		"-style", "iron",
		"-corbels=false",
		"-o", outIron,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh balcony iron exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outIron) ||
		!strings.Contains(stdout.String(), "style=iron") ||
		!strings.Contains(stdout.String(), "corbels=false") ||
		!strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataIron, err := os.ReadFile(outIron)
	if err != nil {
		t.Fatalf("read iron glb: %v", err)
	}
	gIron, err := gltf.Load(dataIron, nil)
	if err != nil {
		t.Fatalf("gltf.Load iron failed: %v", err)
	}
	if len(gIron.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials for iron (deck, rail), got %d", len(gIron.Materials))
	}
}

func TestMeshBalconyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "balcony"},
		{"gen", "mesh", "balcony", "extra.glb", "-o", outPath},
		{"gen", "mesh", "balcony", "-style", "baroque", "-o", outPath},
		{"gen", "mesh", "balcony", "-width", "0", "-o", outPath},
		{"gen", "mesh", "balcony", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "balcony", "-rail-height", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "balcony", "-deck-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad deck-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "balcony", "-rail-color", "#123", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad rail-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
