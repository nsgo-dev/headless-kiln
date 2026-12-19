package voxwrite_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/voxwrite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
)

// lcg is a fixed pseudo-random sequence, so the grids are the same on every run.
type lcg uint32

func (l *lcg) next(n int) int {
	*l = *l*1664525 + 1013904223
	return int(uint32(*l)>>8) % n
}

// testGrid fills about half the cells of a grid of size with colours drawn from swatches, and its eight corners, so the grid is tight around its voxels as the reader returns it.
func testGrid(size [3]int, swatches []voxwrite.Swatch, seed lcg) *voxwrite.Grid {
	g := &voxwrite.Grid{Size: size, Cells: make([]int32, size[0]*size[1]*size[2]), Swatches: swatches}
	for i := range g.Cells {
		if seed.next(2) == 0 {
			g.Cells[i] = int32(1 + seed.next(len(swatches)))
		}
	}
	for _, x := range []int{0, size[0] - 1} {
		for _, y := range []int{0, size[1] - 1} {
			for _, z := range []int{0, size[2] - 1} {
				g.Cells[(z*size[1]+y)*size[0]+x] = int32(1 + seed.next(len(swatches)))
			}
		}
	}
	return g
}

func colors(n int, seed lcg) []voxwrite.Swatch {
	out := make([]voxwrite.Swatch, n)
	for i := range out {
		out[i] = voxwrite.Swatch{R: uint8(seed.next(256)), G: uint8(seed.next(256)), B: uint8(seed.next(256))}
	}
	return out
}

func encode(t *testing.T, g *voxwrite.Grid) ([]byte, voxwrite.Report, *sceneboids.VoxGrid) {
	t.Helper()
	data, rep, err := voxwrite.Encode(g)
	if err != nil {
		t.Fatal(err)
	}
	back, err := sceneboids.ReadVoxGrid(data)
	if err != nil {
		t.Fatal(err)
	}
	return data, rep, back
}

// compare checks every cell of back against g: the same cells filled, each in a colour within tol of its swatch's.
func compare(t *testing.T, g *voxwrite.Grid, back *sceneboids.VoxGrid, tol float64) {
	t.Helper()
	if back.Size != g.Size {
		t.Fatalf("read back size %v, want %v", back.Size, g.Size)
	}
	bad := 0
	for z := range g.Size[2] {
		for y := range g.Size[1] {
			for x := range g.Size[0] {
				c := g.Cells[(z*g.Size[1]+y)*g.Size[0]+x]
				idx := back.At(x, y, z)
				if (c == 0) != (idx == 0) {
					t.Fatalf("cell (%d, %d, %d) filled %v, read back %v", x, y, z, c != 0, idx != 0)
				}
				if c == 0 {
					continue
				}
				s, p := g.Swatches[c-1], back.Palette[idx]
				d := math.Sqrt(float64((int(s.R)-int(p[0]))*(int(s.R)-int(p[0])) + (int(s.G)-int(p[1]))*(int(s.G)-int(p[1])) + (int(s.B)-int(p[2]))*(int(s.B)-int(p[2]))))
				if d > tol+1e-6 && bad < 5 {
					t.Errorf("cell (%d, %d, %d) colour %v, want %v within %v", x, y, z, p, s, tol)
					bad++
				}
			}
		}
	}
}

// TestRoundTripExact writes a grid of 200 colours and reads back every voxel in place in its exact colour.
func TestRoundTripExact(t *testing.T) {
	g := testGrid([3]int{11, 7, 5}, colors(200, 7), 3)
	_, rep, back := encode(t, g)
	compare(t, g, back, 0)
	if rep.Models != 1 || rep.Size != [3]int{11, 5, 7} || rep.PaletteError != (voxwrite.PaletteError{}) || rep.Palette != rep.Colors || rep.Materials != 0 {
		t.Fatalf("report %+v", rep)
	}
}

// TestRoundTripQuantized writes a grid of 3000 colours: the palette holds 255, and every voxel reads back within the reported largest error.
func TestRoundTripQuantized(t *testing.T) {
	g := testGrid([3]int{24, 20, 16}, colors(3000, 11), 5)
	_, rep, back := encode(t, g)
	if rep.Palette != 255 || rep.Colors <= 255 {
		t.Fatalf("report %+v, want 255 palette entries for more colours", rep)
	}
	if !(rep.PaletteError.Mean > 0 && rep.PaletteError.Mean <= rep.PaletteError.Max && rep.PaletteError.Max < 80) {
		t.Fatalf("palette error %+v", rep.PaletteError)
	}
	compare(t, g, back, rep.PaletteError.Max)
}

// TestSplit writes grids longer than 256 voxels along each axis as several models that read back in place.
func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		size   [3]int
		models int
	}{
		{[3]int{300, 3, 2}, 2},
		{[3]int{2, 520, 3}, 3},
		{[3]int{3, 2, 257}, 2},
	} {
		g := testGrid(tc.size, colors(4, 13), 17)
		_, rep, back := encode(t, g)
		if rep.Models != tc.models {
			t.Errorf("size %v: %d models, want %d", tc.size, rep.Models, tc.models)
		}
		compare(t, g, back, 0)
	}
}

// TestDeterministic encodes the same grid to the same bytes, twice and quantised.
func TestDeterministic(t *testing.T) {
	for _, n := range []int{9, 1000} {
		a, _, _ := encode(t, testGrid([3]int{30, 9, 280}, colors(n, 19), 23))
		b, _, _ := encode(t, testGrid([3]int{30, 9, 280}, colors(n, 19), 23))
		if !bytes.Equal(a, b) {
			t.Fatalf("%d colours: two encodings differ", n)
		}
	}
}

// TestMaterials writes metal, glass and emissive swatches as MATL entries the reader maps back onto PBR, and keeps a material's colour apart from a diffuse swatch of the same colour.
func TestMaterials(t *testing.T) {
	sw := []voxwrite.Swatch{
		{R: 200, G: 200, B: 200},
		{R: 200, G: 200, B: 200, Material: voxwrite.Material{Kind: voxwrite.Metal, Metal: 1, Rough: 0.25}},
		{R: 40, G: 90, B: 220, Material: voxwrite.Material{Kind: voxwrite.Glass, Trans: 0.75, Rough: 0.1, IOR: 1.45}},
		{R: 255, G: 128, B: 0, Material: voxwrite.Material{Kind: voxwrite.Emit, Emit: 3}},
	}
	g := &voxwrite.Grid{Size: [3]int{4, 1, 1}, Cells: []int32{1, 2, 3, 4}, Swatches: sw}
	data, rep, back := encode(t, g)
	compare(t, g, back, 0)
	if rep.Palette != 4 || rep.Materials != 3 {
		t.Fatalf("report %+v, want 4 entries and 3 materials", rep)
	}
	b, _, err := sceneboids.ReadVox(data, sceneboids.VoxOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var metal, glass, emit bool
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			m := p.Material
			switch {
			case m.Metallic == 1 && math.Abs(float64(m.Roughness)-0.25) < 1e-6:
				metal = true
			case math.Abs(float64(m.Transmission)-0.75) < 1e-6 && math.Abs(float64(m.IOR)-1.45) < 1e-6:
				glass = true
			case m.Emissive.X > 0:
				// Emission 3 is _emit 1 at _flux 2: three times the voxel's linear colour.
				emit = math.Abs(float64(m.Emissive.X/m.BaseColor.X)-3) < 1e-4
			}
		}
	}
	if !metal || !glass || !emit {
		t.Fatalf("read back metal %v, glass %v, emissive %v", metal, glass, emit)
	}
}

func TestEncodeRefuses(t *testing.T) {
	sw := []voxwrite.Swatch{{R: 1}}
	for name, g := range map[string]*voxwrite.Grid{
		"empty":  {Size: [3]int{2, 1, 1}, Cells: []int32{0, 0}, Swatches: sw},
		"size":   {Size: [3]int{2, 0, 1}, Swatches: sw},
		"cells":  {Size: [3]int{2, 1, 1}, Cells: []int32{1}, Swatches: sw},
		"swatch": {Size: [3]int{1, 1, 1}, Cells: []int32{2}, Swatches: sw},
		"nan":    {Size: [3]int{1, 1, 1}, Cells: []int32{1}, Swatches: []voxwrite.Swatch{{Material: voxwrite.Material{Kind: voxwrite.Metal, Metal: math.NaN()}}}},
	} {
		if _, _, err := voxwrite.Encode(g); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
