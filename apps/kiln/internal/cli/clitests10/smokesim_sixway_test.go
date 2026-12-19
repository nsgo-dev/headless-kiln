package clitests10

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// decodeNRGBA reads an 8-bit RGBA PNG as the straight bytes it stores.
func decodeNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	switch m := img.(type) {
	case *image.NRGBA:
		return m
	case *image.RGBA: // an opaque image, whose premultiplied bytes are its straight ones
		return &image.NRGBA{Pix: m.Pix, Stride: m.Stride, Rect: m.Rect}
	}
	t.Fatalf("%s decodes as %T, want 8-bit RGBA", path, img)
	return nil
}

// TestSmokesimSixWay checks -sixway writes both lightmaps in the sheet's layout, opacity equal to the sheet's alpha, emission only for fire, and a sidecar naming Unity's channel packing.
func TestSmokesimSixWay(t *testing.T) {
	for _, flow := range []string{"smoke", "fire"} {
		dir := t.TempDir()
		out := filepath.Join(dir, "puff.png")
		doc := clitest3.RunSmokesim(t, clitest3.SmokesimTiny(out, "-type", flow, "-sixway"))
		pos, neg, meta := clispatial.SmokeSixWayPaths(out)
		if doc.SixWayPositive != pos || doc.SixWayNegative != neg || doc.SixWaySidecar != meta {
			t.Fatalf("%s: six-way paths %q %q %q", flow, doc.SixWayPositive, doc.SixWayNegative, doc.SixWaySidecar)
		}
		sheet, p, n := decodeNRGBA(t, out), decodeNRGBA(t, pos), decodeNRGBA(t, neg)
		if p.Rect != sheet.Rect || n.Rect != sheet.Rect {
			t.Fatalf("%s: lightmaps %v and %v, sheet %v", flow, p.Rect, n.Rect, sheet.Rect)
		}
		lit, glow := 0, 0
		for i := 3; i < len(sheet.Pix); i += 4 {
			if p.Pix[i] != sheet.Pix[i] {
				t.Fatalf("%s: pixel %d opacity %d, sheet alpha %d", flow, i/4, p.Pix[i], sheet.Pix[i])
			}
			if p.Pix[i-3] != 0 || p.Pix[i-2] != 0 || n.Pix[i-1] != 0 {
				lit++
			}
			if n.Pix[i] != 0 {
				glow++
			}
		}
		if lit == 0 || (glow > 0) != (flow == "fire") {
			t.Fatalf("%s: %d lit and %d emitting pixels", flow, lit, glow)
		}
		data, err := os.ReadFile(meta)
		if err != nil {
			t.Fatal(err)
		}
		var m clispatial.SmokeSixWayMeta
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Positive != "puff_sixway_positive.png" || m.Negative != "puff_sixway_negative.png" ||
			m.Channels["positive"] != [4]string{"right", "top", "back", "opacity"} || m.Channels["negative"] != [4]string{"left", "bottom", "front", "emission"} ||
			m.Lights["back"] != [3]float64{0, 0, -1} || m.Lights["right"] != [3]float64{1, 0, 0} ||
			m.Flipbook.Frames != 5 || m.Flipbook.Cols != 3 || m.Flipbook.Rows != 2 || m.Flipbook.CellWidth != doc.CellWidth || len(m.Engines) != 2 {
			t.Fatalf("%s: unexpected sidecar %+v", flow, m)
		}
	}
}
