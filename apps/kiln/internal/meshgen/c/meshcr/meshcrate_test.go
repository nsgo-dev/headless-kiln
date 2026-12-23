package meshcr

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

func TestMeshCrateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outScifi := filepath.Join(dir, "scifi_loot.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "crate",
		"-style", "scifi",
		"-width", "1.5",
		"-height", "0.8",
		"-depth", "0.9",
		"-body-color", "#334455",
		"-trim-color", "#11161c",
		"-json",
		"-o", outScifi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crate scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outScifi ||
		doc.Style != "scifi" || doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-6 || math.Abs(doc.BoundsMax[1]-0.8) > 1e-4 {
		t.Fatalf("expected grounded Y in [0, 0.8], got [%g, %g]", doc.BoundsMin[1], doc.BoundsMax[1])
	}

	data, err := os.ReadFile(outScifi)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials for scifi, got %d", len(g.Materials))
	}

	// Plain text crate run.
	outCrate := filepath.Join(dir, "wood_crate.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "crate",
		"-style", "crate",
		"-o", outCrate,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh crate crate exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCrate) || !strings.Contains(stdout.String(), "style=crate") || !strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCrateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "crate"},
		{"gen", "mesh", "crate", "extra.glb", "-o", outPath},
		{"gen", "mesh", "crate", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "crate", "-width", "0", "-o", outPath},
		{"gen", "mesh", "crate", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "crate", "-depth", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "crate", "-body-color", "bad-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "crate", "-trim-color", "#12345", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad trim-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
