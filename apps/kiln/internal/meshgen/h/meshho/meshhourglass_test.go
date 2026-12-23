package meshho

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

func TestMeshHourglassCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outGothic := filepath.Join(dir, "gothic_hourglass.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "hourglass",
		"-style", "gothic",
		"-height", "0.40",
		"-progress", "0.5",
		"-pillars", "5",
		"-frame-color", "#202228",
		"-sand-color", "#44eeff",
		"-glass-color", "#d8f0ff",
		"-json",
		"-o", outGothic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hourglass exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outGothic ||
		doc.Style != "gothic" || doc.Pillars != 5 || !doc.Glow ||
		doc.FrameColor != "#202228" || doc.SandColor != "#44eeff" || doc.GlassColor != "#d8f0ff" ||
		doc.Submeshes != 3 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || math.Abs(doc.BoundsMax[1]-0.40) > 1e-3 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outGothic)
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

	// Plain text run with default brass style.
	outBrass := filepath.Join(dir, "brass.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hourglass",
		"-o", outBrass,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hourglass plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBrass) ||
		!strings.Contains(stdout.String(), "style=brass") ||
		!strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Explicit -glow=false overrides gothic default glow.
	outGothicNoGlow := filepath.Join(dir, "gothic_noglow.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "hourglass",
		"-style", "gothic",
		"-glow=false",
		"-json",
		"-o", outGothicNoGlow,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh hourglass gothic -glow=false exit %d, stderr=%s", code, stderr.String())
	}
	var noGlowDoc mhrgResult
	if err := json.Unmarshal(stdout.Bytes(), &noGlowDoc); err != nil {
		t.Fatalf("unmarshal no-glow json: %v", err)
	}
	if noGlowDoc.Glow {
		t.Fatalf("expected glow=false with -glow=false, got %+v", noGlowDoc)
	}
}

func TestMeshHourglassCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "hourglass"},
		{"gen", "mesh", "hourglass", "extra.glb", "-o", outPath},
		{"gen", "mesh", "hourglass", "-style", "crystal", "-o", outPath},
		{"gen", "mesh", "hourglass", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "hourglass", "-progress", "-0.1", "-o", outPath},
		{"gen", "mesh", "hourglass", "-progress", "1.5", "-o", outPath},
		{"gen", "mesh", "hourglass", "-pillars", "2", "-o", outPath},
		{"gen", "mesh", "hourglass", "-pillars", "7", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"gen", "mesh", "hourglass", "-frame-color", "brass", "-o", outPath},
		{"gen", "mesh", "hourglass", "-sand-color", "#12345", "-o", outPath},
		{"gen", "mesh", "hourglass", "-glass-color", "clear", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
