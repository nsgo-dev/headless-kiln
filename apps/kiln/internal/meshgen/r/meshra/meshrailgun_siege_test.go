package meshra

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestMeshRailgunSiegeCLI runs -style siege, which builds the railgun siege cannon kiln gen mesh artillerygun -style railgun made, through the command line.
func TestMeshRailgunSiegeCLI(t *testing.T) {
	dir := t.TempDir()
	outRail := filepath.Join(dir, "railgun.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "railgun",
		"-style", "siege",
		"-width", "3.4",
		"-depth", "9.2",
		"-elevation", "28",
		"-material", "scifi_dark",
		"-seed", "7",
		"-json",
		"-o", outRail,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh railgun siege exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK        bool    `json:"ok"`
		Command   string  `json:"command"`
		Output    string  `json:"output"`
		Style     string  `json:"style"`
		Material  string  `json:"material"`
		Width     float64 `json:"width"`
		Length    float64 `json:"length"`
		Elev      float64 `json:"elev"`
		Vertices  int     `json:"vertices"`
		Triangles int     `json:"triangles"`
		Submeshes int     `json:"submeshes"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRail ||
		doc.Style != "siege" || doc.Material != "scifi_dark" || doc.Elev != 28 ||
		math.Abs(doc.Width-3.4) > 1e-3 || math.Abs(doc.Length-9.2) > 1e-3 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outRail)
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

	for _, args := range [][]string{
		{"gen", "mesh", "railgun", "-style", "siege", "-coils", "6", "-o", outRail},
		{"gen", "mesh", "railgun", "-style", "siege", "-depth", "20", "-o", outRail},
		{"gen", "mesh", "railgun", "-style", "rifle", "-material", "olive", "-o", outRail},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}
}
