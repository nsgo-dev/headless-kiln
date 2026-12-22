package texcu

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// tcrvBumpNormal is a tangent-space normal map of a dome in the middle of a flat size x size tile.
func tcrvBumpNormal(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size-1)*0.5, float64(size-1)*0.5
	rad := float64(size) * 0.4
	for y := range size {
		for x := range size {
			dx := (float64(x) - cx) / rad
			dy := (float64(y) - cy) / rad
			nx, ny, nz := 0.0, 0.0, 1.0
			if dx*dx+dy*dy < 1.0 {
				nx = dx * 0.85
				ny = -dy * 0.85
				nz = math.Sqrt(math.Max(0.01, 1.0-nx*nx-ny*ny))
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round((nx*0.5 + 0.5) * 255.0)),
				G: uint8(math.Round((ny*0.5 + 0.5) * 255.0)),
				B: uint8(math.Round((nz*0.5 + 0.5) * 255.0)),
				A: 255,
			})
		}
	}
	return img
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// TestTexCurvMultiScaleBlurInvert checks the flags kiln texcurvature had before it was merged into texcurvature: -input normal with -multi-scale, -blur and -invert gives the mask texcurvature gave for the same normal map.
func TestTexCurvMultiScaleBlurInvert(t *testing.T) {
	dir := t.TempDir()
	src := tcrvBumpNormal(32)
	inPath := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, inPath, src)

	for _, tc := range []struct {
		mode, oldMode string
		invert        bool
	}{
		{"signed", mediasprite.TexCurvatureModeBoth, false},
		{"convex", mediasprite.TexCurvatureModeConvex, true},
		{"concave", mediasprite.TexCurvatureModeConcave, false},
	} {
		outPath := filepath.Join(dir, tc.mode+".png")
		args := []string{"texcurvature", inPath, "-input", "normal", "-mode", tc.mode, "-strength", "3", "-radius", "4", "-multi-scale", "-blur", "0.8", "-o", outPath, "-json"}
		if tc.invert {
			args = append(args, "-invert")
		}
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr.String())
		}
		var doc tcrvResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		if !doc.MultiScale || doc.Blur != 0.8 || doc.Invert != tc.invert {
			t.Fatalf("%s: report = %+v", tc.mode, doc.TexCurvReport)
		}
		want, _, err := mediasprite.TexCurvature(src, mediasprite.TexCurvatureOptions{Mode: tc.oldMode, Strength: 3, Radius: 4, MultiScale: true, Wrap: true, Blur: 0.8, Invert: tc.invert})
		if err != nil {
			t.Fatal(err)
		}
		got := clikittest.ReadNRGBA(t, outPath)
		for y := range 32 {
			for x := range 32 {
				// Convex and concave map through the signed value, so rounding may move a level by one.
				if g, w := got.NRGBAAt(x, y), want.NRGBAAt(x, y); absDiff(g.R, w.R) > 1 || g.G != g.R || g.A != 255 {
					t.Fatalf("%s: pixel (%d,%d) = %+v, texcurvature gave %+v", tc.mode, x, y, g, w)
				}
			}
		}
	}

	// Without the new flags, the JSON report carries none of their fields.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texcurvature", inPath, "-input", "normal", "-o", filepath.Join(dir, "plain.png"), "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain exit %d: %s", code, stderr.String())
	}
	if bytes.Contains(stdout.Bytes(), []byte(`"multiScale"`)) || bytes.Contains(stdout.Bytes(), []byte(`"blur"`)) || bytes.Contains(stdout.Bytes(), []byte(`"invert"`)) {
		t.Fatalf("plain report has new fields: %s", stdout.String())
	}
	if code := Run([]string{"texcurvature", inPath, "-blur", "-1", "-o", filepath.Join(dir, "bad.png")}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("-blur -1: exit %d, want ExitUsage", code)
	}
}
