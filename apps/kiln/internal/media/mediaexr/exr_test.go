package mediaexr

import (
	"bytes"
	"math"
	"testing"
)

func TestEXRRoundTripAndHDRRange(t *testing.T) {
	img := NewLinearImage(4, 3)
	samples := [][4]float32{
		{0, 0, 0, 0},
		{12.5, 0.25, 0.002, 0.5},
		{400.0, 1.0, 2.5, 1.0},
		{0.5, 0.75, 1.25, 0.25},
	}
	for y := range 3 {
		for x := range 4 {
			img.Set(x, y, samples[(y*4+x)%len(samples)])
		}
	}

	var buf1, buf2 bytes.Buffer
	if err := EncodeEXR(&buf1, img); err != nil {
		t.Fatalf("EncodeEXR 1: %v", err)
	}
	if err := EncodeEXR(&buf2, img); err != nil {
		t.Fatalf("EncodeEXR 2: %v", err)
	}
	if !bytes.Equal(buf1.Bytes(), buf2.Bytes()) {
		t.Fatal("EncodeEXR is not deterministic")
	}

	got, err := DecodeEXR(bytes.NewReader(buf1.Bytes()))
	if err != nil {
		t.Fatalf("DecodeEXR: %v", err)
	}
	if got.Width != 4 || got.Height != 3 {
		t.Fatalf("decoded size = %dx%d, want 4x3", got.Width, got.Height)
	}
	for y := range 3 {
		for x := range 4 {
			want := img.At(x, y)
			act := got.At(x, y)
			for c := range 4 {
				tol := float32(math.Max(1e-3, float64(want[c])*1e-3))
				if float32(math.Abs(float64(act[c]-want[c]))) > tol {
					t.Errorf("pixel (%d,%d) ch %d = %g, want %g (tol %g)", x, y, c, act[c], want[c], tol)
				}
			}
		}
	}
}

func TestMultiLayerEXRRoundTrip(t *testing.T) {
	w, h := 3, 2
	// Deliberately pass channels out of alphabetical order to verify sorting.
	chans := []EXRChannel{
		{Name: "R", Data: []float32{8.5, 1.0, 0.25, 0.0, 2.0, 4.0}},
		{Name: "depth.Z", Data: []float32{0.1, 0.2, 0.3, 0.4, 0.5, 1.0}},
		{Name: "normal.X", Data: []float32{-1.0, 0.0, 1.0, -0.5, 0.5, 0.0}},
		{Name: "roughness.Y", Data: []float32{0.0, 0.25, 0.5, 0.75, 1.0, 0.1}},
		{Name: "metallic.Y", Data: []float32{1.0, 0.0, 0.5, 1.0, 0.0, 0.8}},
		{Name: "emission.R", Data: []float32{0.0, 3.5, 12.0, 0.0, 0.5, 1.0}},
		{Name: "velocity.X", Data: []float32{-4.5, 0.0, 2.25, -0.5, 6.0, 0.0}},
		{Name: "velocity.Y", Data: []float32{1.5, -2.0, 0.0, 0.25, -3.25, 0.0}},
		{Name: "CryptoObject00.R", Data: []float32{math.Float32frombits(0x3f123456), math.Float32frombits(0xbe654321), 0, math.Float32frombits(0x41abcdef), 0, math.Float32frombits(0x3e000001)}, Float32: true},
		{Name: "A", Data: []float32{1, 1, 1, 0.5, 1, 0}},
	}
	var buf bytes.Buffer
	if err := EncodeMultiLayerEXR(&buf, w, h, chans); err != nil {
		t.Fatalf("EncodeMultiLayerEXR: %v", err)
	}
	gw, gh, got, err := DecodeMultiLayerEXR(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("DecodeMultiLayerEXR: %v", err)
	}
	if gw != w || gh != h {
		t.Fatalf("size = %dx%d, want %dx%d", gw, gh, w, h)
	}
	if len(got) != len(chans) {
		t.Fatalf("channel count = %d, want %d", len(got), len(chans))
	}
	for _, ch := range chans {
		plane, ok := got[ch.Name]
		if !ok {
			t.Fatalf("missing channel %q", ch.Name)
		}
		for i, want := range ch.Data {
			if ch.Float32 {
				if math.Float32bits(plane[i]) != math.Float32bits(want) {
					t.Errorf("float32 channel %s[%d] bits = %08x, want %08x", ch.Name, i, math.Float32bits(plane[i]), math.Float32bits(want))
				}
				continue
			}
			if math.Abs(float64(plane[i]-want)) > 5e-3 {
				t.Errorf("channel %s[%d] = %g, want %g", ch.Name, i, plane[i], want)
			}
		}
	}
}
