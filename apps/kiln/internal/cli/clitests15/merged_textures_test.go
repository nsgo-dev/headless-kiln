package clitests15

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"image"
	"image/draw"
	_ "image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// mergedTextures lists calls of the texture kinds merged into another one, and of the gradient types whose names changed, as the last kiln that had them ran: the old call, the call that replaces it, and each PNG the old one wrote with its size, the start of the SHA-256 of its RGBA pixels on arm64 and the average colour of its four quarters. The presets mossy-bark, linen, mud, scifi-hull and grass-ground were redrawn later, and their images are those of the preset as it is now.
//
//go:embed testdata/merged_textures.golden
var mergedTextures string

// TestMergedTexturesDrawTheSame runs the call that replaces each call of a merged texture kind and compares its images with those of the old one: every pixel on arm64, where they were recorded, and the average of each quarter elsewhere.
func TestMergedTexturesDrawTheSame(t *testing.T) {
	for block := range strings.SplitSeq(strings.TrimSpace(mergedTextures), "\n\n") {
		lines := strings.Split(block, "\n")
		old, replacement := strings.TrimPrefix(lines[0], "old kiln "), strings.TrimPrefix(lines[1], "new kiln ")
		t.Run(strings.ReplaceAll(old, " -o {}", " "), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			var args []string
			for _, arg := range strings.Fields(replacement) {
				args = append(args, strings.ReplaceAll(arg, "{}", filepath.ToSlash(dir)))
			}
			if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("kiln %s: exit %d\n%s", replacement, code, stderr)
			}
			for _, line := range lines[2:] {
				f := strings.Fields(line)
				size, sum, quarters := texturePixels(t, filepath.Join(dir, filepath.FromSlash(f[1])))
				if size != f[2] {
					t.Errorf("%s is %s, want %s", f[1], size, f[2])
				} else if runtime.GOARCH == "arm64" && sum != f[3] {
					t.Errorf("%s has other pixels than kiln %s drew: quarters %s, want %s", f[1], old, quarters, f[4])
				} else if !sameQuarters(t, quarters, f[4]) {
					t.Errorf("%s averages %s, want %s", f[1], quarters, f[4])
				}
			}
		})
	}
}

// TestMergedTextureNamesExitWithTheirReplacement runs the old call of each kind that is gone: it exits 2 and names the command that replaces it, which a search for the old name finds.
func TestMergedTextureNamesExitWithTheirReplacement(t *testing.T) {
	seen := map[string]bool{}
	for block := range strings.SplitSeq(strings.TrimSpace(mergedTextures), "\n\n") {
		lines := strings.Split(block, "\n")
		old, replacement := strings.Fields(lines[0])[2:], strings.Fields(lines[1])[2:]
		if seen[old[2]] || slices.Contains([]string{"gradient", "pegboard", "trackrubber"}, old[2]) { // kinds that still are, without some of their values
			continue
		}
		seen[old[2]] = true
		want := "kiln " + strings.Join(replacement[:3], " ")
		if replacement[0] == "texture" {
			want = "kiln texture"
		}
		dir := t.TempDir()
		for i, arg := range old {
			old[i] = strings.ReplaceAll(arg, "{}", dir)
		}
		if code, _, stderr := clitest1.RunCapture(t, old...); code != clicore.ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("kiln %s: exit %d, want %d naming %s\n%s", strings.Join(old, " "), code, clicore.ExitUsage, want, stderr)
		}
		for _, query := range []string{old[2], "tex" + old[2]} {
			if code, stdout, _ := clitest1.RunCapture(t, "gen", "-search", query); replacement[0] == "gen" && (code != clicore.ExitOK || !strings.Contains("\n"+stdout, "\n"+want+" ")) {
				t.Errorf("kiln gen -search %s: exit %d, want %s listed\n%s", query, code, want, stdout)
			}
		}
	}
	if len(seen) != 62 {
		t.Errorf("the golden file covers %d removed kinds, want 62", len(seen))
	}
	for _, moved := range [][4]string{{"pegboard", "metal", "perforatedmetal", "toolwall"}, {"pegboard", "hex", "perforatedmetal", "hex-grille"}, {"trackrubber", "gym", "rubbermat", "gym-tiles"}} {
		code, _, stderr := clitest1.RunCapture(t, "gen", "tex", moved[0], "-style", moved[1], "-o", filepath.Join(t.TempDir(), "x"))
		if code != clicore.ExitUsage || !strings.Contains(stderr, "kiln gen tex "+moved[2]) || !strings.Contains(stderr, moved[3]) {
			t.Errorf("gen tex %s -style %s: exit %d, want %d naming kiln gen tex %s -style %s\n%s", moved[0], moved[1], code, clicore.ExitUsage, moved[2], moved[3], stderr)
		}
	}
	for old, want := range map[string]string{"spherical": "-type radial -invert", "quadratic-sphere": "-type quadratic-radial -invert"} {
		if code, _, stderr := clitest1.RunCapture(t, "gen", "tex", "gradient", "-type", old, "-o", filepath.Join(t.TempDir(), "x.png")); code != clicore.ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("gen tex gradient -type %s: exit %d, want %d naming %s\n%s", old, code, clicore.ExitUsage, want, stderr)
		}
	}
}

// texturePixels is the size of a PNG, the start of the SHA-256 of its RGBA pixels and the average colour of its quarters, as the golden file has them.
func texturePixels(t *testing.T, path string) (size, sum, quarters string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	b := src.Bounds()
	img, ok := src.(*image.NRGBA)
	if !ok {
		img = image.NewNRGBA(b)
		draw.Draw(img, b, src, b.Min, draw.Src)
	}
	w, h := b.Dx(), b.Dy()
	for qy := range 2 {
		for qx := range 2 {
			var total [4]int
			n := 0
			for y := h * qy / 2; y < h*(qy+1)/2; y++ {
				for x := w * qx / 2; x < w*(qx+1)/2; x++ {
					for c := range total {
						total[c] += int(img.Pix[y*img.Stride+x*4+c])
					}
					n++
				}
			}
			for _, v := range total {
				quarters += fmt.Sprintf("%02x", (v+n/2)/n)
			}
		}
	}
	hash := sha256.Sum256(img.Pix)
	return fmt.Sprintf("%dx%d", w, h), hex.EncodeToString(hash[:8]), quarters
}

// sameQuarters says whether two lists of quarter averages differ by no more than what another architecture's rounding moves.
func sameQuarters(t *testing.T, got, want string) bool {
	t.Helper()
	g, err1 := hex.DecodeString(got)
	w, err2 := hex.DecodeString(want)
	if err1 != nil || err2 != nil || len(g) != len(w) {
		t.Fatalf("quarters %q and %q", got, want)
	}
	for i := range g {
		if d := int(g[i]) - int(w[i]); d < -2 || d > 2 {
			return false
		}
	}
	return true
}
