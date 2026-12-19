package clitests3

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestClothBakeCLIMorphLoop(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "flag.glb")
	outPath := filepath.Join(dir, "flag_baked.glb")
	clitest1.WriteClothBakeTestGLB(t, inPath, false)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"clothbake",
		inPath,
		"-wind", "3.5,0,1.0",
		"-turbulence", "0.4",
		"-stiffness", "0.85",
		"-damping", "0.05",
		"-gravity", "-9.81",
		"-pin", "left",
		"-frames", "10",
		"-fps", "24",
		"-warmup", "6",
		"-loop",
		"-format", "morph",
		"-seed", "11",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("clothbake morph exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clidraw.ClothBakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Format != "morph" || doc.Stats == nil {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Stats.MorphTargets != 10 || !doc.Stats.Loop || doc.Stats.LoopEndError > 1e-5 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read baked glb: %v", err)
	}
	loaded, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked glb: %v", err)
	}
	if len(loaded.Meshes) != 1 || len(loaded.Meshes[0].Primitives[0].Targets) != 10 {
		t.Fatalf("expected 10 morph targets in baked GLB")
	}
	if len(loaded.Animations) != 1 {
		t.Fatalf("expected 1 weights animation in baked GLB, got %d", len(loaded.Animations))
	}
}

func TestClothBakeCLIVATBundleAndVColorPin(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "banner.glb")
	outDir := filepath.Join(dir, "vat-out")
	clitest1.WriteClothBakeTestGLB(t, inPath, true)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"clothbake",
		inPath,
		"-wind", "2.5,0,0.8",
		"-frames", "8",
		"-fps", "24",
		"-warmup", "4",
		"-loop",
		"-format", "vat",
		"-out-dir", outDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("clothbake vat exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clidraw.ClothBakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Format != "vat" || doc.Stats == nil || doc.VAT == nil {
		t.Fatalf("unexpected vat result: %+v", doc)
	}
	if doc.Stats.Pin != "vcolor" || doc.Stats.PinnedParticles != 6 {
		t.Fatalf("expected auto vcolor pin with 6 pinned particles, got pin=%q pinned=%d", doc.Stats.Pin, doc.Stats.PinnedParticles)
	}

	// Verify vat_pos.png, vat_norm.png, clothbake.json, and base .glb exist and are valid.
	posBytes, err := os.ReadFile(filepath.Join(outDir, "vat_pos.png"))
	if err != nil {
		t.Fatalf("read vat_pos.png: %v", err)
	}
	posImg, err := png.Decode(bytes.NewReader(posBytes))
	if err != nil {
		t.Fatalf("decode vat_pos.png: %v", err)
	}
	if posImg.Bounds().Dx() != 36 || posImg.Bounds().Dy() != 8 {
		t.Fatalf("unexpected vat_pos.png dimensions: %v", posImg.Bounds())
	}

	normBytes, err := os.ReadFile(filepath.Join(outDir, "vat_norm.png"))
	if err != nil {
		t.Fatalf("read vat_norm.png: %v", err)
	}
	normImg, err := png.Decode(bytes.NewReader(normBytes))
	if err != nil {
		t.Fatalf("decode vat_norm.png: %v", err)
	}
	if normImg.Bounds().Dx() != 36 || normImg.Bounds().Dy() != 8 {
		t.Fatalf("unexpected vat_norm.png dimensions: %v", normImg.Bounds())
	}

	metaBytes, err := os.ReadFile(filepath.Join(outDir, "clothbake.json"))
	if err != nil {
		t.Fatalf("read clothbake.json: %v", err)
	}
	var meta authormorph.ClothBakeVATMetadata
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		t.Fatalf("decode clothbake.json: %v", err)
	}
	if meta.Frames != 8 || meta.FPS != 24 || meta.VertexCount != 36 || !meta.Loop {
		t.Fatalf("unexpected clothbake.json metadata: %+v", meta)
	}

	meshBytes, err := os.ReadFile(filepath.Join(outDir, meta.MeshFile))
	if err != nil {
		t.Fatalf("read base glb %s: %v", meta.MeshFile, err)
	}
	if len(meshBytes) == 0 {
		t.Fatalf("empty base glb")
	}
}

func TestClothBakeCLIUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"clothbake"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for missing input, got %d", code)
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"clothbake", "a.glb", "-format", "bad", "-o", "out.glb"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for bad format, got %d", code)
	}
}
