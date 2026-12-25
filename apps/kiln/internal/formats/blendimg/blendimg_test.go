package blendimg

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// dpx10 is a big-endian DPX of 2x1 RGB pixels of 10-bit codes filled by method A.
func dpx10() []byte {
	data := make([]byte, 2048+8)
	be := binary.BigEndian
	copy(data, "SDPX")
	be.PutUint32(data[4:], 2048)
	be.PutUint16(data[770:], 1)
	be.PutUint32(data[772:], 2)
	be.PutUint32(data[776:], 1)
	data[800], data[801], data[803] = 50, 2, 10
	be.PutUint16(data[804:], 1)
	be.PutUint32(data[808:], 2048)
	be.PutUint32(data[2048:], 0<<22|511<<12|1023<<2)
	be.PutUint32(data[2052:], 95<<22|685<<12|1<<2)
	return data
}

// cineon is a big-endian Cineon of 2x1 pixels of 10-bit codes at the black and white points and beyond them.
func cineon() []byte {
	data := make([]byte, 1024+8)
	be := binary.BigEndian
	be.PutUint32(data, cineonMagic)
	be.PutUint32(data[4:], 1024)
	data[193] = 3
	for ch := range 3 {
		c := data[196+28*ch:]
		c[2] = 10
		be.PutUint32(c[4:], 2)
		be.PutUint32(c[8:], 1)
		be.PutUint32(c[24:], math.Float32bits(2.048))
	}
	data[681] = 5
	be.PutUint32(data[1024:], 95<<22|685<<12|1023<<2)
	be.PutUint32(data[1028:], 0<<22|445<<12|600<<2)
	return data
}

// iris is a run-length encoded IRIS of 3x2 grey bytes, its rows from the bottom.
func iris() []byte {
	data := make([]byte, 512+16)
	be := binary.BigEndian
	be.PutUint16(data, irisMagic)
	data[2], data[3] = 1, 1
	be.PutUint16(data[4:], 2)
	be.PutUint16(data[6:], 3)
	be.PutUint16(data[8:], 2)
	be.PutUint16(data[10:], 1)
	be.PutUint32(data[512:], 520)
	be.PutUint32(data[516:], 523)
	// The bottom row repeats 7 three times; the top row copies 1, 2, 3.
	copy(data[520:], []byte{3, 7, 0, 0x83, 1, 2, 3, 0})
	return data
}

func TestDecodeReadsCodesAsBlender(t *testing.T) {
	p, ok, err := Decode(dpx10())
	if !ok || err != nil || p.Image != nil {
		t.Fatalf("DPX: ok %v, err %v, image %T", ok, err, p.Image)
	}
	want := []float32{0, 511.0 / 1023, 1, 1, 95.0 / 1023, 685.0 / 1023, 1.0 / 1023, 1}
	for i, v := range want {
		if p.Float[i] != v {
			t.Errorf("DPX value %d is %v, want %v", i, p.Float[i], v)
		}
	}
	if p, ok, err = Decode(cineon()); !ok || err != nil {
		t.Fatalf("Cineon: ok %v, err %v", ok, err)
	}
	// Black at 95 and below, white at 685 and above; between, 445 and 600 as Blender reads them.
	want = []float32{0, 1, 1, 1, 0, 0.01928287, 0.2283341, 1}
	for i, v := range want {
		if math.Abs(float64(p.Float[i]-v)) > 1e-6 {
			t.Errorf("Cineon value %d is %v, want %v", i, p.Float[i], v)
		}
	}
	if p, ok, err = Decode(iris()); !ok || err != nil {
		t.Fatalf("IRIS: ok %v, err %v", ok, err)
	}
	img := p.Image.(*image.NRGBA)
	for i, v := range []uint8{1, 2, 3, 7, 7, 7} {
		if got := img.Pix[i*4]; got != v || img.Pix[i*4+3] != 255 {
			t.Errorf("IRIS pixel %d is %v, want grey %d", i, img.Pix[i*4:i*4+4], v)
		}
	}
	if _, ok, _ := Decode([]byte("\x89PNG\r\n\x1a\n")); ok {
		t.Error("a PNG decoded as DPX, Cineon or IRIS")
	}
}

func TestDecodeRejectsTruncatedFiles(t *testing.T) {
	for _, data := range [][]byte{dpx10(), cineon(), iris()} {
		for n := 4; n < len(data); n++ {
			if _, ok, err := Decode(data[:n]); ok && err == nil && n < len(data)-8 {
				t.Errorf("%q cut to %d bytes decoded", data[:4], n)
			}
		}
	}
}

// TestIsAVIFReadsTheBrands finds an AVIF by its ftyp box's major or compatible brands, skipping the minor version between them.
func TestIsAVIFReadsTheBrands(t *testing.T) {
	ftyp := func(brands ...string) []byte {
		b := binary.BigEndian.AppendUint32(nil, uint32(8+4*len(brands)))
		b = append(b, "ftyp"...)
		for _, br := range brands {
			b = append(b, br...)
		}
		return append(b, "meta"...)
	}
	for _, c := range []struct {
		data []byte
		want bool
	}{
		{ftyp("avif", "\x00\x00\x00\x00", "mif1"), true},
		{ftyp("mif1", "\x00\x00\x00\x00", "miaf", "avis"), true},
		{ftyp("heic", "\x00\x00\x00\x00", "mif1", "heic"), false},
		{ftyp("mif1", "avif", "mif1"), false},
		{[]byte("\x00\x00\x00\x10ftypavif"), false},
	} {
		if got := isAVIF(c.data); got != c.want {
			t.Errorf("isAVIF(%q) = %v, want %v", c.data, got, c.want)
		}
	}
}

// TestDecodeAVIFSurvivesDamagedFiles feeds gav1d Blender-written AVIF files cut short and with bytes flipped, as a damaged or hostile .blend could hold, and checks each decode ends in an error or a picture of the file's size rather than a panic or an empty image.
func TestDecodeAVIFSurvivesDamagedFiles(t *testing.T) {
	for _, name := range []string{"ramp.avif", "ramp_bw.avif", "ramp10.avif", "ramp12.avif"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "scene", "sceneimport", "testdata", "formats", name))
		if err != nil {
			t.Fatal(err)
		}
		whole, err := decodeAVIF(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		check := func(what string, b []byte) {
			pic, err := decodeAVIF(b)
			if err == nil && (pic.Image == nil || pic.W != whole.W || pic.H != whole.H) {
				t.Errorf("%s %s: decoded %dx%d without an error", name, what, pic.W, pic.H)
			}
		}
		for n := 0; n < len(data); n += max(1, len(data)/97) {
			check(fmt.Sprintf("cut to %d bytes", n), data[:n])
		}
		for i := 0; i < len(data); i += max(1, len(data)/251) {
			b := bytes.Clone(data)
			b[i] ^= 0xa5
			check(fmt.Sprintf("byte %d flipped", i), b)
		}
	}
}
