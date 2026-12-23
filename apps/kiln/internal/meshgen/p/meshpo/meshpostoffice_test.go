package meshpo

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

func TestMeshPostofficeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassical := filepath.Join(dir, "classical.glb")

	// JSON run for classical Beaux-Arts central post office.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "postoffice",
		"-preset", "classical",
		"-width", "15.5",
		"-depth", "10.5",
		"-height", "8.5",
		"-columns", "6",
		"-steps", "5",
		"-flagpole=true",
		"-mailboxes", "2",
		"-segments", "20",
		"-wall-color", "#dcd4c6",
		"-roof-color", "#454c54",
		"-trim-color", "#eee8dc",
		"-accent-color", "#1a4980",
		"-glass-color", "#f4d898",
		"-seed", "7",
		"-json",
		"-o", outClassical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh postoffice classical exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassical ||
		doc.Preset != "classical" || doc.Columns != 6 || doc.Steps != 5 || !doc.Flagpole ||
		doc.Mailboxes != 2 || doc.Segments != 20 || doc.Submeshes != 6 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outClassical)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for british preset with pillar box.
	outBritish := filepath.Join(dir, "british.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "postoffice",
		"-preset", "british",
		"-mailboxes", "1",
		"-flagpole=false",
		"-o", outBritish,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh postoffice british exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBritish) || !strings.Contains(stdout.String(), "preset=british") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPostofficeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "postoffice"},
		{"gen", "mesh", "postoffice", "extra.glb", "-o", outPath},
		{"gen", "mesh", "postoffice", "-preset", "unknown", "-o", outPath},
		{"gen", "mesh", "postoffice", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "postoffice", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "postoffice", "-height", "-3", "-o", outPath},
		{"gen", "mesh", "postoffice", "-columns", "1", "-o", outPath},
		{"gen", "mesh", "postoffice", "-columns", "9", "-o", outPath},
		{"gen", "mesh", "postoffice", "-steps", "0", "-o", outPath},
		{"gen", "mesh", "postoffice", "-steps", "9", "-o", outPath},
		{"gen", "mesh", "postoffice", "-mailboxes", "-1", "-o", outPath},
		{"gen", "mesh", "postoffice", "-mailboxes", "5", "-o", outPath},
		{"gen", "mesh", "postoffice", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "postoffice", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "postoffice", "-wall-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wall-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
