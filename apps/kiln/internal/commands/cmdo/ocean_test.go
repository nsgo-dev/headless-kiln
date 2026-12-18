package cmdo

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func runOcean(t *testing.T, args ...string) (oceanResult, int, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"ocean", "-json"}, args...), nil, &stdout, &stderr)
	var doc oceanResult
	if code == ExitOK {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
	}
	return doc, code, stderr.String() + stdout.String()
}

func readOceanPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return img
}

func oceanPixel(img image.Image, x, y int) [3]float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return [3]float64{float64(r), float64(g), float64(b)}
}

// oceanSeamRatio compares the mean change across the wrap seam (last column or row to the first) with the mean change between interior neighbours; a tileable map has a seam no rougher than its interior.
func oceanSeamRatio(img image.Image, vertical bool) float64 {
	n := img.Bounds().Dx()
	diff := func(a, b [3]float64) float64 {
		return abs64(a[0]-b[0]) + abs64(a[1]-b[1]) + abs64(a[2]-b[2])
	}
	at := func(line, along int) [3]float64 {
		if vertical {
			return oceanPixel(img, along, line)
		}
		return oceanPixel(img, line, along)
	}
	var seam, interior float64
	for along := range n {
		seam += diff(at(n-1, along), at(0, along))
		for line := range n - 1 {
			interior += diff(at(line, along), at(line+1, along))
		}
	}
	return (seam / float64(n)) / (interior / float64(n*(n-1)))
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func TestOceanMapsTileAndJSON(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sea")
	mesh := filepath.Join(t.TempDir(), "sea.glb")
	doc, code, out := runOcean(t, "-resolution", "32", "-wave-alignment", "2", "-choppiness", "1.5", "-seed", "3", "-out-dir", dir, "-mesh", mesh)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !doc.OK || doc.Frames != 1 || doc.Displacement != "xyz" || doc.DisplacementRange <= 0 || doc.Stats == nil || doc.Bytes == 0 {
		t.Fatalf("unexpected result %+v", doc)
	}
	if _, err := os.Stat(filepath.Join(dir, "ocean.json")); err != nil {
		t.Fatal(err)
	}
	for _, name := range oceanMapNames {
		img := readOceanPNG(t, filepath.Join(dir, name+"_0000.png"))
		if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
			t.Fatalf("%s is %v, want 32x32", name, b)
		}
		for _, vertical := range []bool{false, true} {
			if r := oceanSeamRatio(img, vertical); r > 2 {
				t.Errorf("%s seam (vertical=%v) is %.2fx rougher than the interior", name, vertical, r)
			}
		}
	}
}

func TestOceanLoopFrameMatchesFirst(t *testing.T) {
	dir := t.TempDir()
	// Nine frames at 8 fps over a one second period: frame 8 is one period after frame 0.
	_, code, out := runOcean(t, "-resolution", "16", "-frames", "9", "-fps", "8", "-loop", "-loop-period", "1", "-maps", "displacement,foam", "-disp-range", "4", "-out-dir", dir)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, name := range []string{"displacement", "foam"} {
		first, _ := os.ReadFile(filepath.Join(dir, name+"_0000.png"))
		last, _ := os.ReadFile(filepath.Join(dir, name+"_0008.png"))
		mid, _ := os.ReadFile(filepath.Join(dir, name+"_0004.png"))
		if !bytes.Equal(first, last) {
			t.Errorf("%s frame 8 differs from frame 0", name)
		}
		if name == "displacement" && bytes.Equal(first, mid) {
			t.Errorf("%s did not change within the loop", name)
		}
	}
}

func TestOceanDeterministicForSeed(t *testing.T) {
	bake := func(seed string) []byte {
		dir := t.TempDir()
		if _, code, out := runOcean(t, "-resolution", "16", "-seed", seed, "-maps", "displacement", "-out-dir", dir); code != ExitOK {
			t.Fatalf("exit %d: %s", code, out)
		}
		b, err := os.ReadFile(filepath.Join(dir, "displacement_0000.png"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	a, b, c := bake("5"), bake("5"), bake("6")
	if !bytes.Equal(a, b) {
		t.Fatal("same seed baked different maps")
	}
	if bytes.Equal(a, c) {
		t.Fatal("different seeds baked identical maps")
	}
}

func TestOceanZeroWindFlat(t *testing.T) {
	dir := t.TempDir()
	doc, code, out := runOcean(t, "-resolution", "16", "-wind-velocity", "0", "-out-dir", dir, "-mesh", filepath.Join(dir, "flat.glb"))
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	if doc.Stats.MinHeight != 0 || doc.Stats.MaxHeight != 0 || doc.Stats.MeanFoam != 0 {
		t.Fatalf("zero wind mesh not flat: %+v", doc.Stats)
	}
	normal := readOceanPNG(t, filepath.Join(dir, "normal_0000.png"))
	foam := readOceanPNG(t, filepath.Join(dir, "foam_0000.png"))
	for y := range 16 {
		for x := range 16 {
			if p := oceanPixel(normal, x, y); p[0] != 0x8080 || p[1] != 0x8080 || p[2] != 0xffff {
				t.Fatalf("normal at %d,%d = %v, want straight up", x, y, p)
			}
			if p := oceanPixel(foam, x, y); p[0] != 0 {
				t.Fatalf("foam at %d,%d = %v, want none", x, y, p)
			}
		}
	}
}

func TestOceanUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{},
		{"extra", "-out-dir", dir},
		{"-out-dir", dir, "-resolution", "48"},
		{"-out-dir", dir, "-resolution", "4"},
		{"-out-dir", dir, "-spectrum", "texel"},
		{"-out-dir", dir, "-maps", "height"},
		{"-out-dir", dir, "-displacement", "rgb"},
		{"-out-dir", dir, "-frames", "0"},
		{"-out-dir", dir, "-fps", "0"},
		{"-out-dir", dir, "-damping", "2"},
		{"-out-dir", dir, "-depth", "0"},
		{"-out-dir", dir, "-loop-period", "2"},
		{"-out-dir", dir, "-wind-velocity", "-1"},
		{"-mesh", filepath.Join(dir, "sea.obj")},
	}
	for _, args := range cases {
		if _, code, _ := runOcean(t, args...); code != ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage (%d)", args, code, ExitUsage)
		}
	}
}
