package clitests8

import (
	"bytes"
	"encoding/json"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestORMCLIPackAndUnpack(t *testing.T) {
	dir := t.TempDir()

	aoPath := filepath.Join(dir, "ao.png")
	roughPath := filepath.Join(dir, "rough.png")
	metalPath := filepath.Join(dir, "metal.png")
	albedoPath := filepath.Join(dir, "albedo.png")
	alphaPath := filepath.Join(dir, "alpha.png")

	clitest3.WriteTestNRGBA(t, aoPath, clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 204, G: 204, B: 204, A: 255}))
	clitest3.WriteTestNRGBA(t, roughPath, clitest3.SolidNRGBA(32, 32, color.NRGBA{R: 102, G: 102, B: 102, A: 255}))
	clitest3.WriteTestNRGBA(t, metalPath, clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 51, G: 51, B: 51, A: 255}))
	clitest3.WriteTestNRGBA(t, albedoPath, clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 200, G: 100, B: 50, A: 255}))
	clitest3.WriteTestNRGBA(t, alphaPath, clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	// 1. Pack gltf with mixed resolutions -> auto-resized to 32x32, JSON output.
	gltfOut := filepath.Join(dir, "orm_gltf.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"orm",
		"-preset", "gltf",
		"-ao", aoPath,
		"-roughness", roughPath,
		"-metallic", metalPath,
		"-o", gltfOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("pack gltf exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clitexpack.OrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "orm" || doc.Mode != "pack" || doc.Preset != "gltf" || doc.Width != 32 || doc.Height != 32 {
		t.Fatalf("unexpected gltf doc: %+v", doc)
	}
	if len(doc.Outputs) != 1 || doc.Outputs[0] != gltfOut {
		t.Fatalf("unexpected outputs: %v", doc.Outputs)
	}
	gotGLTF := clitest3.ReadTestNRGBA(t, gltfOut)
	if p := gotGLTF.NRGBAAt(16, 16); p != (color.NRGBA{R: 204, G: 102, B: 51, A: 255}) {
		t.Fatalf("gltf pixel = %+v, want {204 102 51 255}", p)
	}

	// 2. Pack unity-hdrp with explicit -size 24.
	hdrpOut := filepath.Join(dir, "mask_hdrp.png")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"orm",
		"-preset", "unity-hdrp",
		"-ao", aoPath,
		"-roughness", roughPath,
		"-metallic", metalPath,
		"-size", "24",
		"-o", hdrpOut,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("pack unity-hdrp exit %d, stderr=%s", code, stderr.String())
	}
	gotHDRP := clitest3.ReadTestNRGBA(t, hdrpOut)
	if gotHDRP.Bounds().Dx() != 24 || gotHDRP.Bounds().Dy() != 24 {
		t.Fatalf("hdrp size = %dx%d, want 24x24", gotHDRP.Bounds().Dx(), gotHDRP.Bounds().Dy())
	}
	if p := gotHDRP.NRGBAAt(12, 12); p != (color.NRGBA{R: 51, G: 204, B: 255, A: 153}) {
		t.Fatalf("hdrp pixel = %+v, want {51 204 255 153}", p)
	}

	// 3. Unpack unity-hdrp with -emit-roughness and -json.
	unpackDir := filepath.Join(dir, "unpacked_hdrp")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"orm",
		"-preset", "unity-hdrp",
		"-unpack", hdrpOut,
		"-out-dir", unpackDir,
		"-emit-roughness",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("unpack unity-hdrp exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var unpackDoc clitexpack.OrmResult
	if err := json.Unmarshal(stdout.Bytes(), &unpackDoc); err != nil {
		t.Fatalf("unmarshal unpack json: %v\n%s", err, stdout.String())
	}
	if !unpackDoc.OK || unpackDoc.Mode != "unpack" || len(unpackDoc.Outputs) != 5 {
		t.Fatalf("unexpected unpack doc: %+v", unpackDoc)
	}
	if p := clitest3.ReadTestNRGBA(t, filepath.Join(unpackDir, "smoothness.png")).NRGBAAt(4, 4); p.R != 153 {
		t.Fatalf("unpacked smoothness = %d, want 153", p.R)
	}
	if p := clitest3.ReadTestNRGBA(t, filepath.Join(unpackDir, "roughness.png")).NRGBAAt(4, 4); p.R != 102 {
		t.Fatalf("unpacked inverted roughness = %d, want 102", p.R)
	}

	// 4. Pack custom preset with inv:<path> and constant + explicit WxH size.
	custOut := filepath.Join(dir, "custom.png")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"orm",
		"-preset", "custom",
		"-r", aoPath,
		"-g", "inv:" + roughPath,
		"-b", "0.2",
		"-a", "1.0",
		"-size", "20x12",
		"-o", custOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("pack custom exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	gotCust := clitest3.ReadTestNRGBA(t, custOut)
	if gotCust.Bounds().Dx() != 20 || gotCust.Bounds().Dy() != 12 {
		t.Fatalf("custom size = %dx%d, want 20x12", gotCust.Bounds().Dx(), gotCust.Bounds().Dy())
	}
	if p := gotCust.NRGBAAt(5, 5); p != (color.NRGBA{R: 204, G: 153, B: 51, A: 255}) {
		t.Fatalf("custom pixel = %+v, want {204 153 51 255}", p)
	}

	// 5. Pack albedo-alpha.
	aaOut := filepath.Join(dir, "albedo_alpha.png")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"orm",
		"-preset", "albedo-alpha",
		"-albedo", albedoPath,
		"-alpha", alphaPath,
		"-o", aaOut,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("pack albedo-alpha exit %d, stderr=%s", code, stderr.String())
	}
	if p := clitest3.ReadTestNRGBA(t, aaOut).NRGBAAt(4, 4); p != (color.NRGBA{R: 200, G: 100, B: 50, A: 128}) {
		t.Fatalf("albedo-alpha pixel = %+v, want {200 100 50 128}", p)
	}
}

func TestORMCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	outDir := filepath.Join(dir, "out")
	clitest3.WriteTestNRGBA(t, inPath, clitest3.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"orm"},
		{"orm", "extra-positional"},
		{"orm", "-ao", inPath},
		{"orm", "-o", outPath},
		{"orm", "-preset", "bogus", "-ao", inPath, "-o", outPath},
		{"orm", "-roughness", inPath, "-smoothness", inPath, "-o", outPath},
		{"orm", "-r", inPath, "-o", outPath},
		{"orm", "-preset", "custom", "-o", outPath},
		{"orm", "-ao", inPath, "-size", "bad", "-o", outPath},
		{"orm", "-unpack", inPath},
		{"orm", "-unpack", inPath, "-out-dir", outDir, "-o", outPath},
		{"orm", "-unpack", inPath, "-out-dir", outDir, "-ao", inPath},
		{"orm", "-out-dir", outDir, "-o", outPath},
		{"orm", "-emit-roughness", "-ao", inPath, "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
