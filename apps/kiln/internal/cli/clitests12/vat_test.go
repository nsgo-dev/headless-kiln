package clitests12

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestVATCommandJSONAndArtifacts(t *testing.T) {
	dir := t.TempDir()
	rigPath := clitest3.WriteTestRiggedGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "vat-out")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"vat", rigPath, "-out-dir", outDir, "-clip", "walk", "-fps", "10", "-bit-depth", "16", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln vat exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res clitexpack.VatResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "vat" {
		t.Fatalf("unexpected envelope: %+v", res.JSONResult)
	}
	if res.Clip != "walk" || res.VertexCount != 4 || res.FrameCount != 10 || res.FPS != 10 || res.TexWidth != 4 || res.TexHeight != 10 || res.RowsPerFrame != 1 || res.DeltaMode || res.BitDepth != 16 {
		t.Fatalf("unexpected vatResult: %+v", res)
	}

	// Verify vat.json on disk.
	metaRaw, err := os.ReadFile(filepath.Join(outDir, "vat.json"))
	if err != nil {
		t.Fatalf("read vat.json: %v", err)
	}
	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		t.Fatalf("unmarshal vat.json: %v", err)
	}
	if meta.Clip != "walk" || meta.PosTexture != "pos.png" || meta.NormTexture != "norm.png" || meta.MeshFile != "mesh.glb" {
		t.Fatalf("unexpected vat.json: %+v", meta)
	}

	// Verify pos.png and norm.png decode as 16-bit PNGs with exact dimensions.
	for _, name := range []string{"pos.png", "norm.png"} {
		raw, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		switch img.(type) {
		case *image.NRGBA64, *image.RGBA64:
		default:
			t.Errorf("%s decoded as %T, want 16-bit *image.NRGBA64 or *image.RGBA64", name, img)
		}
		if b := img.Bounds(); b.Dx() != 4 || b.Dy() != 10 {
			t.Errorf("%s size = %dx%d, want 4x10", name, b.Dx(), b.Dy())
		}
	}

	// Verify mesh.glb has 0 skins, 0 animations, preserved UV0, and valid UV2.
	meshRaw, err := os.ReadFile(filepath.Join(outDir, "mesh.glb"))
	if err != nil {
		t.Fatalf("read mesh.glb: %v", err)
	}
	doc, err := gltf.Load(meshRaw, nil)
	if err != nil {
		t.Fatalf("gltf.Load mesh.glb: %v", err)
	}
	if len(doc.Skins) != 0 || len(doc.Animations) != 0 {
		t.Errorf("mesh.glb skins=%d animations=%d, want 0, 0", len(doc.Skins), len(doc.Animations))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != 4 || len(prim.TexCoords1) != 4 {
		t.Fatalf("UV counts: UV0=%d UV2=%d, want 4, 4", len(prim.TexCoords0), len(prim.TexCoords1))
	}
	if math.Abs(float64(prim.TexCoords0[0].X-0.25)) > 1e-6 || math.Abs(float64(prim.TexCoords0[0].Y-0.25)) > 1e-6 {
		t.Errorf("UV0[0] = %v, want (0.25, 0.25)", prim.TexCoords0[0])
	}
}

func TestVATCommandDelta8BitAndErrors(t *testing.T) {
	dir := t.TempDir()
	rigPath := clitest3.WriteTestRiggedGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "vat-delta")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"vat", rigPath, "-out-dir", outDir, "-delta", "-bit-depth", "8", "-frames", "5"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln vat -delta exit=%d stderr=%s", code, stderr.String())
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "pos.png"))
	if err != nil {
		t.Fatalf("read pos.png: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode pos.png: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 4 || b.Dy() != 5 {
		t.Errorf("pos.png size = %dx%d, want 4x5", b.Dx(), b.Dy())
	}

	// Usage error on invalid bit-depth.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"vat", rigPath, "-bit-depth", "24"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("invalid bit-depth exit=%d, want %d", code, clicore.ExitUsage)
	}

	// Missing clip returns ExitFailed with JSON envelope when -json is set.
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"vat", rigPath, "-clip", "missing", "-json"}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Errorf("missing clip exit=%d, want %d", code, clicore.ExitFailed)
	}
	var failRes clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &failRes); err != nil {
		t.Fatalf("unmarshal failure JSON: %v", err)
	}
	if failRes.OK || failRes.Error == "" {
		t.Errorf("expected ok=false with error message, got %+v", failRes)
	}
}
