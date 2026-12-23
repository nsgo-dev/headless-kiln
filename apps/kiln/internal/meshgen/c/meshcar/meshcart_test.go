package meshcar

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

func TestMeshCartCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON wagon run with custom colors, spokes, and canopy enabled.
	outWagon := filepath.Join(dir, "wagon.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cart",
		"-style", "wagon",
		"-length", "2.4",
		"-width", "1.2",
		"-wheel-radius", "0.48",
		"-spokes", "10",
		"-canopy=true",
		"-wood-color", "#7a4e25",
		"-metal-color", "#2f353b",
		"-canopy-color", "#e8dfc8",
		"-seed", "9",
		"-json",
		"-o", outWagon,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cart wagon exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrtwResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWagon ||
		doc.Style != "wagon" || doc.Spokes != 10 || !doc.Canopy ||
		doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("wagon not grounded at Y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outWagon)
	if err != nil {
		t.Fatalf("read wagon glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load wagon failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials for covered wagon, got %d", len(g.Materials))
	}

	// Plain text minecart run.
	outMinecart := filepath.Join(dir, "minecart.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cart",
		"-style", "minecart",
		"-o", outMinecart,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh cart minecart exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMinecart) || !strings.Contains(stdout.String(), "style=minecart") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCartCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cart"},
		{"gen", "mesh", "cart", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cart", "-style", "sled", "-o", outPath},
		{"gen", "mesh", "cart", "-length", "0", "-o", outPath},
		{"gen", "mesh", "cart", "-width", "-0.5", "-o", outPath},
		{"gen", "mesh", "cart", "-wheel-radius", "0", "-o", outPath},
		{"gen", "mesh", "cart", "-spokes", "2", "-o", outPath},
		{"gen", "mesh", "cart", "-spokes", "33", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "cart", "-wood-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad wood color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
