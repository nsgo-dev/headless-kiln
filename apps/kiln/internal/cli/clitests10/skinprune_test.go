package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

func TestSkinPruneCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	glb := clitest2.BuildRigCheckTestGLB(t,
		[][4]uint16{{0, 1, 2, 3}, {3, 2, 1, 0}},
		[][4]float32{{0.55, 0.35, 0.09, 0.01}, {0.55, 0.35, 0.09, 0.01}},
		[]string{"Root", "Spine", "Chest", "Head"},
	)
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	t.Run("json max-influences 2", func(t *testing.T) {
		outPath := filepath.Join(dir, "pruned.glb")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"skinprune", inPath, "-max-influences", "2", "-threshold", "0.02", "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("expected ExitOK, got %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		var doc struct {
			OK                  bool    `json:"ok"`
			Command             string  `json:"command"`
			MaxInfluences       int     `json:"maxInfluences"`
			PrimitivesProcessed int     `json:"primitivesProcessed"`
			VerticesProcessed   int     `json:"verticesProcessed"`
			VerticesPruned      int     `json:"verticesPruned"`
			WeightsDropped      int     `json:"weightsDropped"`
			AvgInfluencesBefore float64 `json:"avgInfluencesBefore"`
			AvgInfluencesAfter  float64 `json:"avgInfluencesAfter"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v (raw=%s)", err, stdout.String())
		}
		if !doc.OK || doc.Command != "skinprune" {
			t.Fatalf("unexpected envelope: %+v", doc)
		}
		if doc.MaxInfluences != 2 || doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 2 || doc.VerticesPruned != 2 || doc.WeightsDropped != 4 {
			t.Fatalf("unexpected metrics: %+v", doc)
		}
		if doc.AvgInfluencesBefore != 4.0 || doc.AvgInfluencesAfter != 2.0 {
			t.Fatalf("unexpected avg influences: %g -> %g", doc.AvgInfluencesBefore, doc.AvgInfluencesAfter)
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("output file missing: %v", err)
		}
	})

	t.Run("human output with quantize", func(t *testing.T) {
		outPath := filepath.Join(dir, "quantized.glb")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"skinprune", inPath, "-quantize", "10", "-o", outPath}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("expected ExitOK, got %d (stderr=%s)", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "skinprune ") {
			t.Fatalf("expected human summary, got %q", stdout.String())
		}
	})

	t.Run("json weight-format u8", func(t *testing.T) {
		outPath := filepath.Join(dir, "u8.glb")
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"skinprune", inPath, "-weight-format", "u8", "-o", outPath, "-json"}, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("expected ExitOK, got %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		var doc struct {
			WeightFormat   string `json:"weightFormat"`
			JointsNarrowed int    `json:"jointsNarrowed"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v (raw=%s)", err, stdout.String())
		}
		if doc.WeightFormat != "u8" || doc.JointsNarrowed != 1 {
			t.Fatalf("unexpected format report: %+v", doc)
		}
	})

	t.Run("invalid flags", func(t *testing.T) {
		outPath := filepath.Join(dir, "bad.glb")
		cases := []struct {
			name string
			args []string
		}{
			{"max-influences 0", []string{"skinprune", inPath, "-max-influences", "0", "-o", outPath}},
			{"max-influences 5", []string{"skinprune", inPath, "-max-influences", "5", "-o", outPath}},
			{"negative threshold", []string{"skinprune", inPath, "-threshold", "-0.01", "-o", outPath}},
			{"negative quantize", []string{"skinprune", inPath, "-quantize", "-1", "-o", outPath}},
			{"unknown weight-format", []string{"skinprune", inPath, "-weight-format", "u32", "-o", outPath}},
			{"missing -o", []string{"skinprune", inPath}},
			{"non-glb output", []string{"skinprune", inPath, "-o", filepath.Join(dir, "bad.gltf")}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
				if code != clicore.ExitUsage {
					t.Fatalf("case %s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, clicore.ExitUsage, code, stderr.String())
				}
			})
		}
	})
}
