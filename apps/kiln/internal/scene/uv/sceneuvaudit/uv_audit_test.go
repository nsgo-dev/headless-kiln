package sceneuvaudit

import "testing"

// TestRasterizeUVTriSharesNoPixel covers a square with triangles whose sides run through pixel centres: each pixel is in one of them.
func TestRasterizeUVTriSharesNoPixel(t *testing.T) {
	const size = 16
	hits, total := make([]uint16, size*size), make([]uint16, size*size)
	corners := [][2]float64{{0, 0}, {16, 0}, {16, 16}, {0, 16}}
	for i, a := range corners {
		b := corners[(i+1)%4]
		if i%2 == 1 {
			// The other way round, as a mirrored chart lies.
			a, b = b, a
		}
		RasterizeUVTri(hits, total, size, a[0], a[1], b[0], b[1], 7.5, 9.5)
	}
	for i, n := range hits {
		if n != 1 || total[i] != 1 {
			t.Fatalf("pixel %d,%d is covered %d times, want once", i%size, i/size, n)
		}
	}
}
