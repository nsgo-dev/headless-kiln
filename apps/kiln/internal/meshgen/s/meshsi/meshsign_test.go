package meshsi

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

func TestMeshSignCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outWaypost := filepath.Join(dir, "waypost.glb")

	// JSON waypost run with custom height, boards, colors, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sign",
		"-style", "waypost",
		"-height", "3.0",
		"-boards", "4",
		"-post-color", "#4b3621",
		"-panel-color", "#d9c29c",
		"-seed", "9",
		"-json",
		"-o", outWaypost,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sign exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msgnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outWaypost ||
		doc.Style != "waypost" || doc.Boards != 4 || doc.Submeshes != 2 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 ||
		doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-3.0) > 1e-3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	raw, err := os.ReadFile(outWaypost)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(g.Materials))
	}

	// Plain text billboard run.
	outBillboard := filepath.Join(dir, "billboard.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sign",
		"-style", "billboard",
		"-o", outBillboard,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sign billboard exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBillboard) || !strings.Contains(stdout.String(), "style=billboard") || !strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSignCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sign"},
		{"gen", "mesh", "sign", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sign", "-style", "hologram", "-o", outPath},
		{"gen", "mesh", "sign", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "sign", "-boards", "0", "-o", outPath},
		{"gen", "mesh", "sign", "-boards", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "sign", "-post-color", "badhex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad post-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "sign", "-panel-color", "#123", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad panel-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
