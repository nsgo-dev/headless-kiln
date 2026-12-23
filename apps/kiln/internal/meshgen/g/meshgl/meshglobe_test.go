package meshgl

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGlobeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outHolo := filepath.Join(dir, "holo_globe.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "globe",
		"-style", "holo",
		"-radius", "0.32",
		"-tilt", "18.5",
		"-globe-color", "#22eeff",
		"-metal-color", "#667788",
		"-stand-color", "#1a2028",
		"-json",
		"-o", outHolo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh globe exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mglbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outHolo ||
		doc.Style != "holo" || doc.Radius != 0.32 || doc.Tilt != 18.5 || !doc.Glow ||
		doc.GlobeColor != "#22eeff" || doc.MetalColor != "#667788" || doc.StandColor != "#1a2028" ||
		doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || doc.BoundsMax[1] <= 0.6 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outHolo)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Plain text run with default desk style.
	outDesk := filepath.Join(dir, "desk_globe.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "globe",
		"-o", outDesk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh globe plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDesk) ||
		!strings.Contains(stdout.String(), "style=desk") ||
		!strings.Contains(stdout.String(), "glow=false") ||
		!strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Explicit -glow=false overrides holo default glow.
	outHoloOff := filepath.Join(dir, "holo_off.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "globe",
		"-style", "holo",
		"-glow=false",
		"-json",
		"-o", outHoloOff,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh globe holo -glow=false exit %d, stderr=%s", code, stderr.String())
	}
	var docOff mglbResult
	if err := json.Unmarshal(stdout.Bytes(), &docOff); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if docOff.Glow {
		t.Fatalf("expected glow=false with -glow=false, got true")
	}
}

func TestMeshGlobeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "globe"},
		{"gen", "mesh", "globe", "extra.glb", "-o", outPath},
		{"gen", "mesh", "globe", "-style", "compass", "-o", outPath},
		{"gen", "mesh", "globe", "-radius", "-0.2", "-o", outPath},
		{"gen", "mesh", "globe", "-tilt", "-5", "-o", outPath},
		{"gen", "mesh", "globe", "-tilt", "50", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"gen", "mesh", "globe", "-globe-color", "invalid", "-o", outPath},
		{"gen", "mesh", "globe", "-metal-color", "#12345", "-o", outPath},
		{"gen", "mesh", "globe", "-stand-color", "#gggggg", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
