package meshfi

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

func TestMeshFiretruckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLadder := filepath.Join(dir, "ladder.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "firetruck",
		"-preset", "ladder",
		"-ladder-angle", "40",
		"-ladder-extend", "0.75",
		"-ladder-yaw", "25",
		"-segments", "24",
		"-paint-color", "#c81d18",
		"-stripe-color", "#f2f4f7",
		"-chrome-color", "#d4dbe0",
		"-tire-color", "#1c1e22",
		"-light-color", "#ff1e1e",
		"-seed", "7",
		"-json",
		"-o", outLadder,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh firetruck ladder exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mftrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLadder ||
		doc.Preset != "ladder" || doc.Segments != 24 || doc.Seed != 7 ||
		doc.Submeshes < 7 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-3 {
		t.Fatalf("expected grounded tires at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLadder)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for airport ARFF crash tender.
	outAirport := filepath.Join(dir, "airport.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "firetruck",
		"-preset", "airport",
		"-o", outAirport,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh firetruck airport exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAirport) || !strings.Contains(stdout.String(), "preset=airport") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshFiretruckCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "firetruck"},
		{"gen", "mesh", "firetruck", "extra.glb", "-o", outPath},
		{"gen", "mesh", "firetruck", "-preset", "ambulance", "-o", outPath},
		{"gen", "mesh", "firetruck", "-length", "-1", "-o", outPath},
		{"gen", "mesh", "firetruck", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "firetruck", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "firetruck", "-ladder-angle", "95", "-o", outPath},
		{"gen", "mesh", "firetruck", "-ladder-extend", "1.5", "-o", outPath},
		{"gen", "mesh", "firetruck", "-ladder-yaw", "200", "-o", outPath},
		{"gen", "mesh", "firetruck", "-segments", "7", "-o", outPath},
		{"gen", "mesh", "firetruck", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "firetruck", "-paint-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad paint-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
