package cmdsk

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

func TestSkyboxCLICubemapDefault(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"skybox", "-preset", "day", "-face-size", "32", "-out-dir", dir, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc skyboxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "skybox" {
		t.Fatalf("unexpected envelope: %+v", doc.Result)
	}
	if doc.Preset != "day" || doc.Format != "cubemap" || doc.FaceSize != 32 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.SeamContinuity == nil || doc.SeamContinuity.EdgesChecked != 12 || !doc.SeamContinuity.Seamless {
		t.Fatalf("expected seamless 12-edge check, got %+v", doc.SeamContinuity)
	}

	for _, face := range mediatrimsheet.CubemapFaces() {
		p := filepath.Join(dir, string(face)+".png")
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if cfg.Width != 32 || cfg.Height != 32 {
			t.Fatalf("%s size = %dx%d, want 32x32", p, cfg.Width, cfg.Height)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "skybox.png")); !os.IsNotExist(err) {
		t.Fatalf("did not expect skybox.png in cubemap format")
	}
	if _, err := os.Stat(filepath.Join(dir, "skybox.json")); !os.IsNotExist(err) {
		t.Fatalf("did not expect skybox.json in cubemap format")
	}
}

func TestSkyboxCLIEquirect(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"skybox", "-preset", "nebula", "-format", "equirect", "-face-size", "32", "-stars", "0.9", "-seed", "7", "-out-dir", dir}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "64x32 equirect") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}

	p := filepath.Join(dir, "skybox.png")
	f, err := os.Open(p)
	if err != nil {
		t.Fatalf("open %s: %v", p, err)
	}
	cfg, err := png.DecodeConfig(f)
	f.Close()
	if err != nil {
		t.Fatalf("decode %s: %v", p, err)
	}
	if cfg.Width != 64 || cfg.Height != 32 {
		t.Fatalf("equirect size = %dx%d, want 64x32", cfg.Width, cfg.Height)
	}
	if _, err := os.Stat(filepath.Join(dir, "px.png")); !os.IsNotExist(err) {
		t.Fatalf("did not expect px.png in equirect format")
	}
}

func TestSkyboxCLIBothWritesMetadata(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"skybox",
		"-preset", "alien-ring",
		"-format", "both",
		"-face-size", "32",
		"-sun-azimuth", "110",
		"-sun-elevation", "22",
		"-clouds", "0.3",
		"-stars", "0.7",
		"-seed", "13",
		"-out-dir", dir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s, stdout=%s", code, stderr.String(), stdout.String())
	}

	metaPath := filepath.Join(dir, "skybox.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("read skybox.json: %v", err)
	}
	var meta mediatrimsheet.SkyboxMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("unmarshal skybox.json: %v", err)
	}
	if meta.Preset != "alien-ring" || meta.Format != "both" || meta.FaceSize != 32 {
		t.Fatalf("unexpected skybox.json header: %+v", meta)
	}
	if meta.EquirectWidth != 64 || meta.EquirectHeight != 32 {
		t.Fatalf("unexpected equirect dims in skybox.json: %dx%d", meta.EquirectWidth, meta.EquirectHeight)
	}
	if meta.SunAzimuth != 110 || meta.SunElevation != 22 || meta.Clouds != 0.3 || meta.Stars != 0.7 || meta.Seed != 13 {
		t.Fatalf("flag overrides not preserved in skybox.json: %+v", meta)
	}
	if meta.SeamContinuity == nil || meta.SeamContinuity.EdgesChecked != 12 || !meta.SeamContinuity.Seamless {
		t.Fatalf("unexpected seam report in skybox.json: %+v", meta.SeamContinuity)
	}
	if len(meta.Files) != 7 {
		t.Fatalf("expected 7 file entries in skybox.json (6 faces + equirect), got %d: %v", len(meta.Files), meta.Files)
	}
}

func TestSkyboxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing-out-dir", []string{"skybox", "-json"}},
		{"unknown-preset", []string{"skybox", "-preset", "invalid", "-out-dir", dir, "-json"}},
		{"unknown-format", []string{"skybox", "-format", "ktx2", "-out-dir", dir, "-json"}},
		{"positional-arg", []string{"skybox", "extra", "-out-dir", dir, "-json"}},
		{"bad-clouds", []string{"skybox", "-clouds", "2.5", "-out-dir", dir, "-json"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("exit %d, want %d; stderr=%s stdout=%s", code, ExitUsage, stderr.String(), stdout.String())
			}
			var doc clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("expected valid JSON error envelope on stdout: %v\n%s", err, stdout.String())
			}
			if doc.OK || doc.Command != "skybox" || doc.Error == "" {
				t.Fatalf("unexpected error envelope: %+v", doc)
			}
		})
	}
}
