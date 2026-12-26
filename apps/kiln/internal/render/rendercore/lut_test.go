package rendercore

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildIdentityCube(size int) string {
	var sb strings.Builder
	sb.WriteString("# Identity 3D LUT\n")
	sb.WriteString("TITLE \"Identity\"\n")
	fmt.Fprintf(&sb, "LUT_3D_SIZE %d\n", size)
	sb.WriteString("DOMAIN_MIN 0.0 0.0 0.0\n")
	sb.WriteString("DOMAIN_MAX 1.0 1.0 1.0\n")
	denom := float64(size - 1)
	for b := range size {
		for g := range size {
			for r := range size {
				fmt.Fprintf(&sb, "%.6f %.6f %.6f\n", float64(r)/denom, float64(g)/denom, float64(b)/denom)
			}
		}
	}
	return sb.String()
}

func TestLUTParseIdentityAndTrilinear(t *testing.T) {
	lut, err := ParseCubeLUT(strings.NewReader(buildIdentityCube(5)))
	if err != nil {
		t.Fatalf("ParseCubeLUT: %v", err)
	}
	if lut.Title != "Identity" || lut.Size != 5 || len(lut.Table) != 125 {
		t.Fatalf("unexpected parsed LUT metadata: title=%q size=%d len=%d", lut.Title, lut.Size, len(lut.Table))
	}
	for _, sample := range [][3]float64{
		{0, 0, 0},
		{1, 1, 1},
		{0.37, 0.62, 0.19},
		{0.83, 0.11, 0.94},
	} {
		r, g, b := lut.Apply(sample[0], sample[1], sample[2])
		if math.Abs(r-sample[0]) > 1e-5 || math.Abs(g-sample[1]) > 1e-5 || math.Abs(b-sample[2]) > 1e-5 {
			t.Fatalf("identity LUT(%v) = (%v,%v,%v)", sample, r, g, b)
		}
	}
}

func TestLUTChannelSwapAndLoadFile(t *testing.T) {
	// 2x2x2 cube that swaps R and B channels (in .cube R varies fastest, then G, then B).
	const cube = `
TITLE "SwapRB"
LUT_3D_SIZE 2
0 0 0
0 0 1
0 1 0
0 1 1
1 0 0
1 0 1
1 1 0
1 1 1
`
	p := filepath.Join(t.TempDir(), "swap.cube")
	if err := os.WriteFile(p, []byte(cube), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	lut, err := LoadCubeLUT(p)
	if err != nil {
		t.Fatalf("LoadCubeLUT: %v", err)
	}
	r, g, b := lut.Apply(0.8, 0.3, 0.2)
	if math.Abs(r-0.2) > 1e-5 || math.Abs(g-0.3) > 1e-5 || math.Abs(b-0.8) > 1e-5 {
		t.Fatalf("SwapRB(0.8,0.3,0.2) = (%v,%v,%v), want (0.2,0.3,0.8)", r, g, b)
	}

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 180})
	lut.ApplyImage(img)
	got := img.RGBAAt(0, 0)
	if got != (color.RGBA{R: 50, G: 100, B: 200, A: 180}) {
		t.Fatalf("ApplyImage = %v, want {50 100 200 180}", got)
	}
}

func TestLUTParseErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"missing size", "0 0 0\n"},
		{"1D LUT", "LUT_1D_SIZE 4\n0 0 0\n1 1 1\n"},
		{"wrong count", "LUT_3D_SIZE 2\n0 0 0\n1 1 1\n"},
		{"bad domain", "LUT_3D_SIZE 2\nDOMAIN_MIN 1 0 0\nDOMAIN_MAX 0 1 1\n0 0 0\n1 0 0\n0 1 0\n1 1 0\n0 0 1\n1 0 1\n0 1 1\n1 1 1\n"},
		{"size too small", "LUT_3D_SIZE 1\n0 0 0\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseCubeLUT(strings.NewReader(tc.body)); err == nil {
				t.Fatalf("expected parse error for %s", tc.name)
			}
		})
	}
}

func TestParseCubeLUTRejectsBinary(t *testing.T) {
	for name, data := range map[string]string{
		"png":     "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
		"control": "LUT_3D_SIZE 2\n\x01\x02\x03 1 2\n",
	} {
		_, err := ParseCubeLUT(strings.NewReader(data))
		if err == nil || !strings.Contains(err.Error(), "is not text") {
			t.Errorf("%s: error %v, want one that says it is not text", name, err)
		}
	}
	if _, err := ParseCubeLUT(strings.NewReader("# \xa9 studio\nTITLE \"caf\xe9\"\n" + buildIdentityCube(2))); err != nil {
		t.Errorf("a Latin-1 comment and title: %v", err)
	}
}
