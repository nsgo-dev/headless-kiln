package meshpo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPortalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGate := filepath.Join(dir, "stargate.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "portal",
		"-style", "stargate",
		"-radius", "1.8",
		"-chevrons", "8",
		"-active",
		"-steps",
		"-frame-color", "#4c5460",
		"-vortex-color", "#11ccff",
		"-accent-color", "#e0aa3e",
		"-seed", "7",
		"-json",
		"-o", outGate,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh portal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mprtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGate ||
		doc.Style != "stargate" || doc.Chevrons != 8 || !doc.Active || !doc.Steps ||
		doc.Submeshes != 3 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outGate)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in GLB, got %d", len(g.Materials))
	}

	// Plain-text run for telepad with -active=false and -steps=false.
	outPad := filepath.Join(dir, "telepad.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "portal",
		"-style", "telepad",
		"-active=false",
		"-steps=false",
		"-o", outPad,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh portal telepad exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPad) || !strings.Contains(outText, "style=telepad") || !strings.Contains(outText, "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshPortalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "portal.glb")

	cases := [][]string{
		{"gen", "mesh", "portal"},
		{"gen", "mesh", "portal", "extra.glb", "-o", outPath},
		{"gen", "mesh", "portal", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "portal", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "portal", "-radius", "-2", "-o", outPath},
		{"gen", "mesh", "portal", "-chevrons", "3", "-o", outPath},
		{"gen", "mesh", "portal", "-chevrons", "13", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "portal", "-vortex-color", "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
