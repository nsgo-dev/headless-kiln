package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad"
)

func TestDestructCLIBundleAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outDir := filepath.Join(dir, "crate-kit")

	box, err := cad.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	writeCADPolyGLB(t, inPath, "crate", box)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"destruct", inPath,
		"-chunks", "12",
		"-material", "stone",
		"-impact", "0.8,0.2,0.5",
		"-radial-bias", "0.8",
		"-inner-color", "#b5651d",
		"-inner-roughness", "0.92",
		"-seed", "7",
		"-out-dir", outDir,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("destruct exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res destructResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal destruct JSON: %v\n%s", err, stdout.String())
	}
	if !res.OK || !res.Watertight {
		t.Fatalf("expected ok & watertight result: %+v", res)
	}
	if res.Command != "destruct" {
		t.Errorf("Command = %q, want destruct", res.Command)
	}
	if res.ChunkCount != 12 {
		t.Errorf("ChunkCount = %d, want 12", res.ChunkCount)
	}
	if res.MaterialPreset.Name != "stone" {
		t.Errorf("MaterialPreset.Name = %q, want stone", res.MaterialPreset.Name)
	}
	if math.Abs(res.TotalMassKg-8.0*2600.0) > 5.0 {
		t.Errorf("TotalMassKg = %v, want ~%v", res.TotalMassKg, 8.0*2600.0)
	}
	if res.RecommendedSwapImpulse <= 0 {
		t.Errorf("RecommendedSwapImpulse = %v, want > 0", res.RecommendedSwapImpulse)
	}

	// Verify all three bundle files exist on disk.
	intactPath := filepath.Join(outDir, "intact.glb")
	fracturedPath := filepath.Join(outDir, "fractured.glb")
	manifestPath := filepath.Join(outDir, "destruct.json")

	intactBytes, err := os.ReadFile(intactPath)
	if err != nil {
		t.Fatalf("ReadFile(intact.glb): %v", err)
	}
	fracturedBytes, err := os.ReadFile(fracturedPath)
	if err != nil {
		t.Fatalf("ReadFile(fractured.glb): %v", err)
	}
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("ReadFile(destruct.json): %v", err)
	}

	if len(intactBytes) != res.IntactBytes || len(fracturedBytes) != res.FracturedBytes || len(manifestBytes) != res.ManifestBytes {
		t.Errorf("reported byte sizes do not match files on disk")
	}

	var diskManifest author.DestructManifest
	if err := json.Unmarshal(manifestBytes, &diskManifest); err != nil {
		t.Fatalf("unmarshal destruct.json: %v", err)
	}
	if diskManifest.ChunkCount != 12 || len(diskManifest.Chunks) != 12 {
		t.Fatalf("diskManifest chunks = %d (len=%d), want 12", diskManifest.ChunkCount, len(diskManifest.Chunks))
	}
	if diskManifest.InnerColor != "#b5651d" {
		t.Errorf("diskManifest.InnerColor = %q, want #b5651d", diskManifest.InnerColor)
	}
	if math.Abs(diskManifest.InnerRoughness-0.92) > 1e-4 {
		t.Errorf("diskManifest.InnerRoughness = %v, want 0.92", diskManifest.InnerRoughness)
	}
	if diskManifest.ImpactPoint == nil || math.Abs(diskManifest.ImpactPoint[0]-0.8) > 1e-4 {
		t.Errorf("diskManifest.ImpactPoint = %+v, want [0.8 0.2 0.5]", diskManifest.ImpactPoint)
	}

	// Verify fractured.glb contains chunk_000..chunk_011 and both outer/inner material slots.
	glbDoc := parseGLBJSONChunk(t, fracturedBytes)
	nodeNames := make(map[string]bool, len(glbDoc.Nodes))
	for _, n := range glbDoc.Nodes {
		nodeNames[n.Name] = true
	}
	for _, ch := range diskManifest.Chunks {
		if !nodeNames[ch.Name] {
			t.Errorf("fractured.glb missing node %q", ch.Name)
		}
	}
	hasOuter, hasInner := false, false
	for _, m := range glbDoc.Materials {
		if m.Name == author.DestructOuterMaterialName {
			hasOuter = true
		}
		if m.Name == author.DestructInnerMaterialName {
			hasInner = true
		}
	}
	if !hasOuter || !hasInner {
		t.Errorf("fractured.glb materials %+v missing outer (%v) or inner (%v)", glbDoc.Materials, hasOuter, hasInner)
	}
}

func TestDestructCLIExplodePreviewAndHumanOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "vase.glb")
	outDir := filepath.Join(dir, "vase-kit")

	box, err := cad.Box(1, 1.5, 1)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	writeCADPolyGLB(t, inPath, "vase", box)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"destruct", inPath,
		"-chunks", "8",
		"-material", "ceramic",
		"-explode-preview", "0.25",
		"-out-dir", outDir,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("destruct exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "ceramic") || !strings.Contains(stdout.String(), "8 chunks") {
		t.Errorf("unexpected human output: %q", stdout.String())
	}
}

func TestDestructCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"destruct"},
		{"destruct", "a.glb", "b.glb"},
		{"destruct", "a.glb", "-chunks", "0"},
		{"destruct", "a.glb", "-material", "plasma"},
		{"destruct", "a.glb", "-radial-bias", "2"},
		{"destruct", "a.glb", "-explode-preview", "-1"},
		{"destruct", "a.glb", "-inner-roughness", "1.5"},
		{"destruct", "a.glb", "-impact", "1,2"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
