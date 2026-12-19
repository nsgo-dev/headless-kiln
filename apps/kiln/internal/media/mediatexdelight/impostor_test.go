package mediatexdelight

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestOctahedralRoundTripHemi(t *testing.T) {
	// Dense (u, v) -> dir -> (u, v) round-trip on the upper hemisphere.
	const steps = 17
	for r := range steps {
		v := float64(r) / float64(steps-1)
		for c := range steps {
			u := float64(c) / float64(steps-1)
			dir := OctahedralDecode(u, v, true)
			length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
			if math.Abs(length-1) > 1e-9 {
				t.Fatalf("hemi (%v,%v) non-unit length %v", u, v, length)
			}
			if dir[1] < -1e-9 {
				t.Fatalf("hemi (%v,%v) has negative Y: %v", u, v, dir[1])
			}
			u2, v2 := OctahedralEncode(dir, true)
			if math.Abs(u-u2) > 1e-6 || math.Abs(v-v2) > 1e-6 {
				t.Fatalf("hemi round-trip (%v,%v) -> %v -> (%v,%v)", u, v, dir, u2, v2)
			}
		}
	}

	// Direction -> (u, v) -> direction round-trip on arbitrary upper-hemisphere directions.
	dirs := [][3]float64{
		{0, 1, 0},
		{1, 0, 0},
		{-1, 0, 0},
		{0, 0, 1},
		{0, 0, -1},
		{1, 1, 1},
		{-2, 3, 1},
		{0.5, 0.25, -0.75},
		{-0.3, 0.9, -0.4},
	}
	for _, raw := range dirs {
		l := math.Sqrt(raw[0]*raw[0] + raw[1]*raw[1] + raw[2]*raw[2])
		want := [3]float64{raw[0] / l, raw[1] / l, raw[2] / l}
		u, v := OctahedralEncode(want, true)
		got := OctahedralDecode(u, v, true)
		for i := range 3 {
			if math.Abs(got[i]-want[i]) > 1e-6 {
				t.Fatalf("hemi dir round-trip want %v, got %v (uv=%v,%v)", want, got, u, v)
			}
		}
	}
}

func TestOctahedralRoundTripFull(t *testing.T) {
	// Interior and lower-hemisphere directions: dir -> (u, v) -> dir round-trip.
	dirs := [][3]float64{
		{0, 1, 0},
		{0, -1, 0},
		{1, 0, 0},
		{-1, 0, 0},
		{0, 0, 1},
		{0, 0, -1},
		{1, 1, 1},
		{-1, 1, -1},
		{1, -1, 1},
		{-1, -1, -1},
		{2, -3, 1},
		{-0.6, -0.2, 0.7},
		{0.3, -0.8, -0.5},
	}
	for _, raw := range dirs {
		l := math.Sqrt(raw[0]*raw[0] + raw[1]*raw[1] + raw[2]*raw[2])
		want := [3]float64{raw[0] / l, raw[1] / l, raw[2] / l}
		u, v := OctahedralEncode(want, false)
		if u < -1e-9 || u > 1+1e-9 || v < -1e-9 || v > 1+1e-9 {
			t.Fatalf("full encode out of [0,1]: (%v,%v) for %v", u, v, want)
		}
		got := OctahedralDecode(u, v, false)
		for i := range 3 {
			if math.Abs(got[i]-want[i]) > 1e-6 {
				t.Fatalf("full dir round-trip want %v, got %v (uv=%v,%v)", want, got, u, v)
			}
		}
	}

	// Dense (u, v) -> dir -> (u, v) -> dir round-trip (comparing unit vectors handles seam equivalence).
	const steps = 17
	for r := range steps {
		v := float64(r) / float64(steps-1)
		for c := range steps {
			u := float64(c) / float64(steps-1)
			dir := OctahedralDecode(u, v, false)
			length := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
			if math.Abs(length-1) > 1e-9 {
				t.Fatalf("full (%v,%v) non-unit length %v", u, v, length)
			}
			u2, v2 := OctahedralEncode(dir, false)
			dir2 := OctahedralDecode(u2, v2, false)
			for i := range 3 {
				if math.Abs(dir[i]-dir2[i]) > 1e-6 {
					t.Fatalf("full (%v,%v) -> %v -> (%v,%v) -> %v", u, v, dir, u2, v2, dir2)
				}
			}
		}
	}
}

func TestOctahedralGrid(t *testing.T) {
	if _, err := OctahedralGrid(1, true); err == nil {
		t.Fatal("expected error for grid < 2")
	}
	if _, err := OctahedralGrid(64, false); err == nil {
		t.Fatal("expected error for grid > 32")
	}

	hemiCells, err := OctahedralGrid(4, true)
	if err != nil {
		t.Fatalf("OctahedralGrid hemi: %v", err)
	}
	if len(hemiCells) != 16 {
		t.Fatalf("len = %d, want 16", len(hemiCells))
	}
	for _, c := range hemiCells {
		if c.Direction[1] < -1e-6 {
			t.Fatalf("hemi cell (%d,%d) has negative Y: %v", c.Row, c.Col, c.Direction)
		}
	}

	fullCells, err := OctahedralGrid(4, false)
	if err != nil {
		t.Fatalf("OctahedralGrid full: %v", err)
	}
	hasNegY := false
	for _, c := range fullCells {
		if c.Direction[1] < -0.1 {
			hasNegY = true
			break
		}
	}
	if !hasNegY {
		t.Fatal("full-sphere grid should contain lower-hemisphere directions (Y < 0)")
	}
}

func TestPackAtlasGridAndStrip(t *testing.T) {
	mkCell := func(c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		for y := range 8 {
			for x := range 8 {
				img.SetRGBA(x, y, c)
			}
		}
		return img
	}
	cells := []*image.RGBA{
		mkCell(color.RGBA{255, 0, 0, 255}),
		mkCell(color.RGBA{0, 255, 0, 255}),
		mkCell(color.RGBA{0, 0, 255, 255}),
		mkCell(color.RGBA{255, 255, 0, 255}),
	}

	atlas, err := PackAtlasGrid(cells, 2, 2)
	if err != nil {
		t.Fatalf("PackAtlasGrid: %v", err)
	}
	if atlas.Bounds() != image.Rect(0, 0, 16, 16) {
		t.Fatalf("atlas bounds = %v, want 16x16", atlas.Bounds())
	}
	if got := atlas.RGBAAt(2, 2); got != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("cell (0,0) = %v, want red", got)
	}
	if got := atlas.RGBAAt(10, 2); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("cell (0,1) = %v, want green", got)
	}
	if got := atlas.RGBAAt(2, 10); got != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("cell (1,0) = %v, want blue", got)
	}
	if got := atlas.RGBAAt(10, 10); got != (color.RGBA{255, 255, 0, 255}) {
		t.Errorf("cell (1,1) = %v, want yellow", got)
	}

	strip, rects, err := PackBillboardStrip(cells[:3])
	if err != nil {
		t.Fatalf("PackBillboardStrip: %v", err)
	}
	if strip.Bounds() != image.Rect(0, 0, 24, 8) {
		t.Fatalf("strip bounds = %v, want 24x8", strip.Bounds())
	}
	if len(rects) != 3 {
		t.Fatalf("len(rects) = %d, want 3", len(rects))
	}
	if rects[0][0] != 0 || math.Abs(rects[2][2]-1) > 1e-6 {
		t.Errorf("unexpected strip rects: %v", rects)
	}
}

func TestWriteImpostorManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "impostor.json")
	cells, err := OctahedralGrid(2, true)
	if err != nil {
		t.Fatal(err)
	}
	m := ImpostorManifest{
		Version:     1,
		Mode:        "octahedral",
		Grid:        2,
		Hemisphere:  true,
		AtlasWidth:  128,
		AtlasHeight: 128,
		CellWidth:   64,
		CellHeight:  64,
		UVCellSize:  [2]float64{0.5, 0.5},
		BoundingSphere: ImpostorSphere{
			Center: [3]float64{0, 1, 0},
			Radius: 1.5,
		},
		Albedo: "albedo.png",
		Normal: "normal.png",
		Depth:  "depth.png",
		Cells:  cells,
	}
	if err := WriteImpostorManifest(path, m); err != nil {
		t.Fatalf("WriteImpostorManifest: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var got ImpostorManifest
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if got.Grid != 2 || !got.Hemisphere || len(got.Cells) != 4 || got.BoundingSphere.Radius != 1.5 {
		t.Fatalf("unexpected manifest round-trip: %+v", got)
	}
}
