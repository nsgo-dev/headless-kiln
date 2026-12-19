package texme

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexMetalPlateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "plate_albedo.png")
	outHeight := filepath.Join(dir, "plate_height.png")
	outRough := filepath.Join(dir, "plate_rough.png")
	outMetal := filepath.Join(dir, "plate_metal.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texmetalplate",
		"-pattern", "riveted",
		"-mode", "albedo",
		"-width", "64",
		"-height", "64",
		"-rows", "4",
		"-cols", "4",
		"-seam", "0.03",
		"-rust", "0.25",
		"-scratches", "0.3",
		"-base-color", "#7a848e",
		"-rust-color", "#8c3d1e",
		"-seed", "19",
		"-o", outAlbedo,
		"-out-height", outHeight,
		"-out-roughness", outRough,
		"-out-metallic", outMetal,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmetalplate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmtpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmetalplate" || doc.Pattern != "riveted" || doc.Mode != "albedo" ||
		doc.Width != 64 || doc.Height != 64 || doc.Rows != 4 || doc.Cols != 4 || !doc.Rivets {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outAlbedo || doc.HeightOutput != outHeight || doc.RoughnessOutput != outRough || doc.MetallicOutput != outMetal {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.RustFraction <= 0 {
		t.Fatalf("expected positive rustFraction, got %+v", doc)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMetal} {
		got := clikittest.ReadNRGBA(t, p)
		if got.Bounds().Dx() != 64 || got.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected size: %v", p, got.Bounds())
		}
	}

	// Text mode with scifi pattern and explicit -rivets=false.
	outSciFi := filepath.Join(dir, "scifi_height.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texmetalplate",
		"-pattern", "scifi",
		"-mode", "height",
		"-width", "48",
		"-height", "48",
		"-rivets=false",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmetalplate text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) || !strings.Contains(stdout.String(), "pattern=scifi") || !strings.Contains(stdout.String(), "mode=height") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotSciFi := clikittest.ReadNRGBA(t, outSciFi)
	if gotSciFi.Bounds().Dx() != 48 || gotSciFi.Bounds().Dy() != 48 {
		t.Fatalf("unexpected scifi size: %v", gotSciFi.Bounds())
	}
}

func TestTexMetalPlateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"texmetalplate"},
		{"texmetalplate", "extra-arg", "-o", outPath},
		{"texmetalplate", "-pattern", "unknown", "-o", outPath},
		{"texmetalplate", "-mode", "unknown", "-o", outPath},
		{"texmetalplate", "-width", "0", "-o", outPath},
		{"texmetalplate", "-height", "-5", "-o", outPath},
		{"texmetalplate", "-width", "8192", "-o", outPath},
		{"texmetalplate", "-rows", "0", "-o", outPath},
		{"texmetalplate", "-cols", "100", "-o", outPath},
		{"texmetalplate", "-seam", "-0.01", "-o", outPath},
		{"texmetalplate", "-seam", "0.25", "-o", outPath},
		{"texmetalplate", "-rust", "-0.1", "-o", outPath},
		{"texmetalplate", "-rust", "1.5", "-o", outPath},
		{"texmetalplate", "-scratches", "-0.1", "-o", outPath},
		{"texmetalplate", "-scratches", "1.5", "-o", outPath},
		{"texmetalplate", "-base-color", "invalid", "-o", outPath},
		{"texmetalplate", "-rust-color", "#12345", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code == ExitOK {
			t.Fatalf("expected error for args %v, got ExitOK", args)
		}
	}
}
