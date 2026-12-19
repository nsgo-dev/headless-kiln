package texo

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexORMCLIOperations(t *testing.T) {
	dir := t.TempDir()
	aoPath := filepath.Join(dir, "ao.png")
	roughPath := filepath.Join(dir, "rough.png")
	metalPath := filepath.Join(dir, "metal.png")
	clikittest.WriteNRGBA(t, aoPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 200, G: 200, B: 200, A: 255}))
	clikittest.WriteNRGBA(t, roughPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 100, G: 100, B: 100, A: 255}))
	clikittest.WriteNRGBA(t, metalPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 50, G: 50, B: 50, A: 255}))

	// 1. Pack ORM with -json and mixed input sizes.
	ormOut := filepath.Join(dir, "orm.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texormpack",
		"-layout", "orm",
		"-ao", aoPath,
		"-roughness", roughPath,
		"-metallic", metalPath,
		"-o", ormOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texormpack pack orm exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var packDoc tormPackResult
	if err := json.Unmarshal(stdout.Bytes(), &packDoc); err != nil {
		t.Fatalf("unmarshal pack json: %v\n%s", err, stdout.String())
	}
	if !packDoc.OK || packDoc.Command != "texormpack" || packDoc.Mode != "pack" ||
		packDoc.Layout != "orm" || packDoc.Width != 8 || packDoc.Height != 8 || packDoc.Output != ormOut {
		t.Fatalf("unexpected pack doc: %+v", packDoc)
	}
	gotORM := clikittest.ReadNRGBA(t, ormOut)
	if p := gotORM.NRGBAAt(2, 2); p != (color.NRGBA{R: 200, G: 100, B: 50, A: 255}) {
		t.Fatalf("packed ORM pixel = %+v, want (200,100,50,255)", p)
	}

	// 2. Unpack ORM with -json.
	unpackDir := filepath.Join(dir, "unpacked_orm")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texormpack",
		"-mode", "unpack",
		"-layout", "orm",
		"-out-dir", unpackDir,
		"-json",
		ormOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texormpack unpack orm exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var unpackDoc tormUnpackResult
	if err := json.Unmarshal(stdout.Bytes(), &unpackDoc); err != nil {
		t.Fatalf("unmarshal unpack json: %v\n%s", err, stdout.String())
	}
	if !unpackDoc.OK || unpackDoc.Command != "texormpack" || unpackDoc.Mode != "unpack" ||
		unpackDoc.Layout != "orm" || unpackDoc.Width != 8 || unpackDoc.Height != 8 || len(unpackDoc.Files) != 4 {
		t.Fatalf("unexpected unpack doc: %+v", unpackDoc)
	}
	if got := clikittest.ReadNRGBA(t, filepath.Join(unpackDir, "ao.png")).NRGBAAt(0, 0).R; got != 200 {
		t.Fatalf("unpacked ao = %d, want 200", got)
	}
	if got := clikittest.ReadNRGBA(t, filepath.Join(unpackDir, "roughness.png")).NRGBAAt(0, 0).R; got != 100 {
		t.Fatalf("unpacked roughness = %d, want 100", got)
	}
	if got := clikittest.ReadNRGBA(t, filepath.Join(unpackDir, "metallic.png")).NRGBAAt(0, 0).R; got != 50 {
		t.Fatalf("unpacked metallic = %d, want 50", got)
	}

	// 3. Constant-only Unity Mask pack + text output, then unpack unity-mask.
	unityOut := filepath.Join(dir, "unity_mask.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texormpack",
		"-layout", "unity-mask",
		"-ao-val", "0.8",
		"-roughness-val", "0.2",
		"-metallic-val", "0.6",
		"-width", "6",
		"-height-px", "6",
		"-o", unityOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texormpack unity-mask exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), unityOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotUnity := clikittest.ReadNRGBA(t, unityOut)
	// Unity Mask: R=Metallic(~153), G=AO(~204), B=Height(255), A=Smoothness=1-0.2=0.8(~204).
	up := gotUnity.NRGBAAt(0, 0)
	if up.R != 153 || up.G != 204 || up.B != 255 || up.A != 204 {
		t.Fatalf("unity-mask pixel = %+v, want (153,204,255,204)", up)
	}

	unityUnpackDir := filepath.Join(dir, "unpacked_unity")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texormpack",
		"-mode", "unpack",
		"-layout", "unity-mask",
		"-out-dir", unityUnpackDir,
		unityOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texormpack unpack unity-mask exit %d, stderr=%s", code, stderr.String())
	}
	if got := clikittest.ReadNRGBA(t, filepath.Join(unityUnpackDir, "smoothness.png")).NRGBAAt(0, 0).R; got != 204 {
		t.Fatalf("unpacked smoothness = %d, want 204", got)
	}
	if got := clikittest.ReadNRGBA(t, filepath.Join(unityUnpackDir, "roughness.png")).NRGBAAt(0, 0).R; got != 51 {
		t.Fatalf("unpacked roughness = %d, want 51", got)
	}
}

func TestTexORMCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	outDir := filepath.Join(dir, "out")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texormpack"},
		{"texormpack", "-mode", "invalid", "-o", outPath},
		{"texormpack", "-layout", "invalid", "-o", outPath},
		{"texormpack", "-o", outPath, inPath},
		{"texormpack", "-ao-val", "-0.1", "-o", outPath},
		{"texormpack", "-roughness-val", "1.5", "-o", outPath},
		{"texormpack", "-metallic-val", "-1", "-o", outPath},
		{"texormpack", "-height-val", "2", "-o", outPath},
		{"texormpack", "-width", "-4", "-o", outPath},
		{"texormpack", "-height-px", "-4", "-o", outPath},
		{"texormpack", "-mode", "unpack", "-out-dir", outDir},
		{"texormpack", "-mode", "unpack", inPath},
		{"texormpack", "-mode", "unpack", "-out-dir", outDir, inPath, inPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
