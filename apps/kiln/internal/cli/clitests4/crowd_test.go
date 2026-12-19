package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestCLICrowdBatchGenerationAndManifest(t *testing.T) {
	tmp := t.TempDir()
	inPath := clitest3.WriteSocketTestGLB(t, tmp, "guard.glb", [3]float32{-0.3, 0.0, -0.2}, [3]float32{0.3, 1.8, 0.2}, true)
	outDir := filepath.Join(tmp, "crowd-out")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"crowd", inPath,
		"-count", "5",
		"-seed", "77",
		"-palette", "medieval",
		"-height-range", "0.90,1.10",
		"-width-range", "0.95,1.05",
		"-out-dir", outDir,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln crowd failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clidraw.CrowdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal -json stdout: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "crowd" {
		t.Fatalf("unexpected envelope: ok=%v cmd=%q err=%q", doc.OK, doc.Command, doc.Error)
	}
	if doc.Count != 5 || len(doc.Variants) != 5 {
		t.Fatalf("expected 5 variants, got count=%d len=%d", doc.Count, len(doc.Variants))
	}
	if doc.Palette != "medieval" {
		t.Fatalf("expected palette medieval, got %q", doc.Palette)
	}
	if doc.SharedSkeletonHash == "" {
		t.Fatalf("expected non-empty sharedSkeletonHash for rigged character")
	}

	// Verify crowd.json exists and decodes cleanly.
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "crowd.json"))
	if err != nil {
		t.Fatalf("read crowd.json: %v", err)
	}
	var manifest authorcrowd.CrowdManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("parse crowd.json: %v", err)
	}
	if manifest.Count != 5 || len(manifest.Variants) != 5 {
		t.Fatalf("crowd.json count mismatch: %+v", manifest)
	}

	// Verify every generated GLB exists and is valid glTF.
	for i, v := range manifest.Variants {
		p := filepath.Join(outDir, v.Filename)
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", v.Filename, err)
		}
		parsed, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("parse %s: %v", v.Filename, err)
		}
		if len(parsed.Skins) != 1 {
			t.Fatalf("variant %d lost skin", i)
		}
		if v.SkeletonHash != manifest.SharedSkeletonHash {
			t.Fatalf("variant %d skeleton hash mismatch", i)
		}
	}

	// Verify determinism across runs.
	outDir2 := filepath.Join(tmp, "crowd-out-2")
	var stdout2, stderr2 bytes.Buffer
	code2 := cliassetgraph.Run([]string{
		"crowd", inPath,
		"-count", "5",
		"-seed", "77",
		"-palette", "medieval",
		"-height-range", "0.90,1.10",
		"-width-range", "0.95,1.05",
		"-out-dir", outDir2,
	}, nil, &stdout2, &stderr2)
	if code2 != clicore.ExitOK {
		t.Fatalf("second run failed (exit %d): %s", code2, stderr2.String())
	}
	if !strings.Contains(stdout2.String(), "generated 5 crowd variants") {
		t.Fatalf("unexpected text output: %s", stdout2.String())
	}
	b1, _ := os.ReadFile(filepath.Join(outDir, "variant_000.glb"))
	b2, _ := os.ReadFile(filepath.Join(outDir2, "variant_000.glb"))
	if !bytes.Equal(b1, b2) {
		t.Fatalf("variant_000.glb differed between identical runs")
	}
	m1, _ := os.ReadFile(filepath.Join(outDir, "crowd.json"))
	m2, _ := os.ReadFile(filepath.Join(outDir2, "crowd.json"))
	if !bytes.Equal(m1, m2) {
		t.Fatalf("crowd.json differed between identical runs")
	}
}

func TestCLICrowdUsageErrors(t *testing.T) {
	tmp := t.TempDir()
	inPath := clitest3.WriteSocketTestGLB(t, tmp, "prop.glb", [3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, false)

	cases := [][]string{
		{"crowd"},
		{"crowd", "not-a-glb.obj"},
		{"crowd", inPath, "-count", "0"},
		{"crowd", inPath, "-palette", "unknown_faction"},
		{"crowd", inPath, "-height-range", "1.2,0.8"},
		{"crowd", inPath, "-width-range", "bad"},
		{"crowd", inPath, "-hue-jitter", "200"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
