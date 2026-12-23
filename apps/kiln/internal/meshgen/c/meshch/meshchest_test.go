package meshch

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshChestCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outScifi := filepath.Join(dir, "loot_pod.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chest",
		"-style", "scifi",
		"-width", "1.1",
		"-depth", "0.65",
		"-height", "0.7",
		"-open-angle", "75",
		"-hollow=true",
		"-body-color", "#2b3440",
		"-trim-color", "#8a96a3",
		"-lock-color", "#00e5ff",
		"-seed", "7",
		"-json",
		"-o", outScifi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chest exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outScifi ||
		doc.Style != "scifi" || doc.OpenAngle != 75 || !doc.Hollow ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 {
		t.Fatalf("expected grounded BoundsMin[1]==0, got %g", doc.BoundsMin[1])
	}
	if doc.BoundsMax[1] <= 0.85 {
		t.Fatalf("expected open lid (75 deg) to raise BoundsMax[1] > 0.85, got %g", doc.BoundsMax[1])
	}

	raw, err := os.ReadFile(outScifi)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 || len(g.Meshes) == 0 {
		t.Fatalf("unexpected glTF materials=%d meshes=%d", len(g.Materials), len(g.Meshes))
	}

	// Plain text run with footlocker style and hollow=false.
	outLocker := filepath.Join(dir, "footlocker.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chest",
		"-style", "footlocker",
		"-hollow=false",
		"-o", outLocker,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chest footlocker exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLocker) ||
		!strings.Contains(stdout.String(), "style=footlocker") ||
		!strings.Contains(stdout.String(), "hollow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshChestCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "chest"},
		{"gen", "mesh", "chest", "extra.glb", "-o", outPath},
		{"gen", "mesh", "chest", "-style", "crate", "-o", outPath},
		{"gen", "mesh", "chest", "-width", "0", "-o", outPath},
		{"gen", "mesh", "chest", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "chest", "-height", "100", "-o", outPath},
		{"gen", "mesh", "chest", "-open-angle", "-5", "-o", outPath},
		{"gen", "mesh", "chest", "-open-angle", "130", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "chest", "-body-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
