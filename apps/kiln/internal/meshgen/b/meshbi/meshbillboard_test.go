package meshbi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBillboardCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClump := filepath.Join(dir, "grass_clump.glb")

	// JSON clump run with custom bend, subdiv-y, radial normals, material, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "billboard",
		"-layout", "clump",
		"-cards", "5",
		"-width", "0.8",
		"-height", "1.2",
		"-subdiv-y", "3",
		"-bend", "0.2",
		"-spread", "0.3",
		"-normal-mode", "radial",
		"-base-color", "#44aa33",
		"-material", "grass_mat",
		"-seed", "7",
		"-json",
		"-o", outClump,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh billboard exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClump ||
		doc.Layout != "clump" || doc.Cards != 5 || doc.SubdivY != 3 ||
		doc.NormalMode != "radial" || doc.Triangles != 30 ||
		!doc.DoubleSided || !doc.WindColors {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outClump)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 1 || g.Materials[0].Name != "grass_mat" || !g.Materials[0].DoubleSided {
		t.Fatalf("unexpected glTF material: %+v", g.Materials)
	}
	if _, ok := g.Meshes[0].Primitives[0].Attributes["COLOR_0"]; !ok {
		t.Fatalf("expected COLOR_0 attribute in output GLB")
	}

	// Plain text star run with backfaces enabled and wind-colors disabled.
	outStar := filepath.Join(dir, "bush_star.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "billboard",
		"-layout", "star",
		"-cards", "4",
		"-backfaces",
		"-wind-colors=false",
		"-o", outStar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh billboard star exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStar) || !strings.Contains(stdout.String(), "layout=star") || !strings.Contains(stdout.String(), "tris=16") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBillboardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "billboard"},
		{"gen", "mesh", "billboard", "extra.glb", "-o", outPath},
		{"gen", "mesh", "billboard", "-layout", "grid", "-o", outPath},
		{"gen", "mesh", "billboard", "-layout", "star", "-cards", "1", "-o", outPath},
		{"gen", "mesh", "billboard", "-layout", "star", "-cards", "13", "-o", outPath},
		{"gen", "mesh", "billboard", "-layout", "clump", "-cards", "17", "-o", outPath},
		{"gen", "mesh", "billboard", "-layout", "single", "-cards", "2", "-o", outPath},
		{"gen", "mesh", "billboard", "-width", "0", "-o", outPath},
		{"gen", "mesh", "billboard", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "billboard", "-subdiv-y", "0", "-o", outPath},
		{"gen", "mesh", "billboard", "-subdiv-y", "9", "-o", outPath},
		{"gen", "mesh", "billboard", "-bend", "1.5", "-o", outPath},
		{"gen", "mesh", "billboard", "-spread", "-0.1", "-o", outPath},
		{"gen", "mesh", "billboard", "-normal-mode", "tangent", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "billboard", "-base-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
