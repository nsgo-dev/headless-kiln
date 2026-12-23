package meshro

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRoofCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPagoda := filepath.Join(dir, "pagoda.glb")

	// JSON pagoda run with custom dimensions, trim, colors, and UV scale.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "roof",
		"-style", "pagoda",
		"-width", "5.0",
		"-depth", "4.0",
		"-height", "2.2",
		"-overhang", "0.45",
		"-thickness", "0.14",
		"-trim=true",
		"-uv-scale", "1.5",
		"-base-color", "#7a3026",
		"-trim-color", "#332820",
		"-json",
		"-o", outPagoda,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roof exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrofResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPagoda ||
		doc.Style != "pagoda" || doc.Submeshes != 2 || !doc.Trim ||
		doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPagoda)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 || g.Materials[0].Name != "roof" || g.Materials[1].Name != "trim" {
		t.Fatalf("unexpected glTF materials: %+v", g.Materials)
	}

	// Plain text dome run with trim disabled.
	outDome := filepath.Join(dir, "dome.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "roof",
		"-style", "dome",
		"-trim=false",
		"-o", outDome,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh roof dome exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDome) || !strings.Contains(stdout.String(), "style=dome") || !strings.Contains(stdout.String(), "submeshes=1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRoofCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "roof"},
		{"gen", "mesh", "roof", "extra.glb", "-o", outPath},
		{"gen", "mesh", "roof", "-style", "mansard", "-o", outPath},
		{"gen", "mesh", "roof", "-width", "0", "-o", outPath},
		{"gen", "mesh", "roof", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "roof", "-height", "0", "-o", outPath},
		{"gen", "mesh", "roof", "-overhang", "-0.1", "-o", outPath},
		{"gen", "mesh", "roof", "-thickness", "0", "-o", outPath},
		{"gen", "mesh", "roof", "-uv-scale", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "roof", "-base-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
