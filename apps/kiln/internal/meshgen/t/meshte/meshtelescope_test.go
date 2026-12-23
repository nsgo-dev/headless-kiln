package meshte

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

func TestMeshTelescopeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSciFi := filepath.Join(dir, "scifi_scope.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "telescope",
		"-style", "scifi",
		"-height", "1.6",
		"-elevation", "40",
		"-extend", "0.9",
		"-tube-color", "#2f3a46",
		"-stand-color", "#1d2228",
		"-lens-color", "#22eeff",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh telescope exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtlsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.Submeshes != 3 ||
		math.Abs(doc.Height-1.6) > 1e-6 || math.Abs(doc.Elevation-40) > 1e-6 ||
		math.Abs(doc.Extend-0.9) > 1e-6 ||
		doc.TubeColor != "#2f3a46" || doc.StandColor != "#1d2228" || doc.LensColor != "#22eeff" ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.BoundsMin[1] != 0 || doc.BoundsMax[1] <= 0 {
		t.Fatalf("unexpected vertical bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outSciFi)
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
	outBrass := filepath.Join(dir, "brass_telescope.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "telescope",
		"-o", outBrass,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh telescope plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBrass) ||
		!strings.Contains(stdout.String(), "style=brass") ||
		!strings.Contains(stdout.String(), "submeshes=3") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Spyglass style with custom extend.
	outSpyglass := filepath.Join(dir, "spyglass.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "telescope",
		"-style", "spyglass",
		"-extend", "0.25",
		"-json",
		"-o", outSpyglass,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh telescope spyglass exit %d, stderr=%s", code, stderr.String())
	}
	var spyDoc mtlsResult
	if err := json.Unmarshal(stdout.Bytes(), &spyDoc); err != nil {
		t.Fatalf("unmarshal spyglass json: %v", err)
	}
	if spyDoc.Style != "spyglass" || math.Abs(spyDoc.Height-0.45) > 1e-6 || spyDoc.BoundsMin[1] != 0 {
		t.Fatalf("unexpected spyglass doc: %+v", spyDoc)
	}
}

func TestMeshTelescopeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "telescope"},
		{"gen", "mesh", "telescope", "extra.glb", "-o", outPath},
		{"gen", "mesh", "telescope", "-style", "microscope", "-o", outPath},
		{"gen", "mesh", "telescope", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "telescope", "-elevation", "-30", "-o", outPath},
		{"gen", "mesh", "telescope", "-elevation", "90", "-o", outPath},
		{"gen", "mesh", "telescope", "-extend", "-0.2", "-o", outPath},
		{"gen", "mesh", "telescope", "-extend", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, badFlag := range [][]string{
		{"gen", "mesh", "telescope", "-tube-color", "brass", "-o", outPath},
		{"gen", "mesh", "telescope", "-stand-color", "#12345", "-o", outPath},
		{"gen", "mesh", "telescope", "-lens-color", "#gggggg", "-o", outPath},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(badFlag, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", badFlag, code, ExitFailed, stderr.String())
		}
	}
}
