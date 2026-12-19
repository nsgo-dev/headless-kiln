package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// writeTexAtlasFixture writes a fixed set of sprites with gradients, trims and mixed aspect ratios that exercises trim, extrude and packing order.
func writeTexAtlasFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for i, s := range []struct {
		name                     string
		w, h, l, top, innerW, iH int
	}{
		{"bar_h", 72, 20, 2, 3, 64, 12},
		{"bar_v", 20, 72, 4, 2, 10, 66},
		{"coin", 24, 24, 0, 0, 24, 24},
		{"gem", 30, 26, 5, 4, 18, 17},
		{"plank", 90, 14, 1, 1, 86, 10},
		{"pole", 12, 80, 2, 3, 6, 70},
	} {
		img := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
		for y := s.top; y < s.top+s.iH; y++ {
			for x := s.l; x < s.l+s.innerW; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 5), B: uint8(40 * i), A: uint8(155 + (x+y)%100)})
			}
		}
		if err := media.WritePNG(filepath.Join(dir, s.name+".png"), img); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func texatlasFileHash(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// TestTexAtlasDefaultOutputsUnchanged holds the files and report texatlas writes without -rotate, -multipack, -alias or -scales to the bytes it wrote before those flags existed.
func TestTexAtlasDefaultOutputsUnchanged(t *testing.T) {
	in := writeTexAtlasFixture(t)
	// Hashes of the PNG, the metadata file and the -json report (output directory replaced) recorded before -rotate, -multipack, -alias and -scales existed.
	want := map[string]string{
		"json":   "e65cbb695ed1f108 e90d939327dcd521 46db84cddd4afc4d",
		"phaser": "e65cbb695ed1f108 6abc1c34f20faf66 f2201a7298e3669a",
		"godot":  "e65cbb695ed1f108 3779b951823250f5 5f528158defb5079",
		"unity":  "e65cbb695ed1f108 049d34534cdcaaf8 b002a78738044312",
		"tight":  "7b7a0c2341a88bfe a05b9887d519696f e26d22e52eb25b2f",
	}
	for _, tc := range []struct {
		key  string
		args []string
		ext  string
	}{
		{"json", []string{"-format", "json"}, ".json"},
		{"phaser", []string{"-format", "phaser"}, ".json"},
		{"godot", []string{"-format", "godot"}, ".tres"},
		{"unity", []string{"-format", "unity"}, ".json"},
		{"tight", []string{"-pow2=false", "-trim=false", "-pad", "0", "-extrude", "3"}, ".json"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			out := t.TempDir()
			var stdout, stderr bytes.Buffer
			args := append([]string{"texatlas", "-out-dir", out, "-name", "hud", "-json"}, tc.args...)
			if code := Run(append(args, in), strings.NewReader(""), &stdout, &stderr); code != ExitOK {
				t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
			}
			report := strings.ReplaceAll(stdout.String(), out, "OUT")
			sum := sha256.Sum256([]byte(report))
			got := texatlasFileHash(t, filepath.Join(out, "hud.png")) + " " + texatlasFileHash(t, filepath.Join(out, "hud"+tc.ext)) + " " + hex.EncodeToString(sum[:8])
			if w := want[tc.key]; got != w {
				t.Errorf("%s outputs = %q, want %q", tc.key, got, w)
			}
		})
	}
}
