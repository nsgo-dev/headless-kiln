package meshro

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

func TestMeshRockCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMossy := filepath.Join(dir, "mossy_boulder.glb")

	// JSON boulder run with moss vertex colors, custom radius, scale-y, detail, roughness, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "rock",
		"-type", "smooth-boulder",
		"-radius", "1.5",
		"-scale-y", "0.8",
		"-subdiv", "2",
		"-roughness-geo", "0.45",
		"-moss", "0.8",
		"-base-color", "#7a7670",
		"-moss-color", "#4a6b3a",
		"-seed", "17",
		"-json",
		"-o", outMossy,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh rock exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrckResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMossy ||
		doc.Style != "smooth-boulder" || doc.Radius != 1.5 || doc.Detail != 2 ||
		doc.Seed != 17 || doc.FlatShade || doc.Triangles != 320 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-6 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %g", doc.BoundsMin[1])
	}

	data, err := os.ReadFile(outMossy)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if _, ok := g.Meshes[0].Primitives[0].Attributes["COLOR_0"]; !ok {
		t.Fatalf("expected COLOR_0 attribute in mossy output GLB")
	}

	// Plain text lowpoly run defaults to flat=true without passing -flat.
	outLowpoly := filepath.Join(dir, "lowpoly.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "rock",
		"-type", "lowpoly",
		"-subdiv", "1",
		"-o", outLowpoly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh rock lowpoly exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLowpoly) ||
		!strings.Contains(stdout.String(), "type=lowpoly") ||
		!strings.Contains(stdout.String(), "flat=true") ||
		!strings.Contains(stdout.String(), "tris=80") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Explicit -flat=false overrides lowpoly default.
	outSmooth := filepath.Join(dir, "lowpoly_smooth.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "rock",
		"-type", "lowpoly",
		"-subdiv", "1",
		"-flat=false",
		"-json",
		"-o", outSmooth,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh rock lowpoly smooth exit %d, stderr=%s", code, stderr.String())
	}
	var smoothDoc mrckResult
	if err := json.Unmarshal(stdout.Bytes(), &smoothDoc); err != nil {
		t.Fatalf("unmarshal smooth json: %v", err)
	}
	if smoothDoc.FlatShade {
		t.Fatalf("expected -flat=false to override lowpoly default, got %+v", smoothDoc)
	}
}

func TestMeshRockCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "rock"},
		{"gen", "mesh", "rock", "extra.glb", "-o", outPath},
		{"gen", "mesh", "rock", "-type", "volcano", "-o", outPath},
		{"gen", "mesh", "rock", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "rock", "-radius", "-2", "-o", outPath},
		{"gen", "mesh", "rock", "-scale-y", "0", "-o", outPath},
		{"gen", "mesh", "rock", "-subdiv", "0", "-o", outPath},
		{"gen", "mesh", "rock", "-subdiv", "6", "-o", outPath},
		{"gen", "mesh", "rock", "-roughness-geo", "-0.1", "-o", outPath},
		{"gen", "mesh", "rock", "-roughness-geo", "1.5", "-o", outPath},
		{"gen", "mesh", "rock", "-moss", "-0.2", "-o", outPath},
		{"gen", "mesh", "rock", "-moss", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "rock", "-base-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
