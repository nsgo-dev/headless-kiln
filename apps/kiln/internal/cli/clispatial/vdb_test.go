package clispatial

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestZUp checks that the cells are numbered anew with kiln's x, -z and y as x, y and z.
func TestZUp(t *testing.T) {
	from, dims := zUp([3]int{2, 3, 4})
	if dims != [3]int{2, 4, 3} {
		t.Fatalf("size %v", dims)
	}
	for i, f := range from {
		x, y, z := i%2, i/2%4, i/8
		if want := x + 2*(z+3*(3-y)); f != want {
			t.Fatalf("cell (%d, %d, %d) was %d, want %d", x, y, z, f, want)
		}
	}
}

// TestEncodeLiquidVDB checks that a full tank, which is negative up to its walls, still makes a file.
func TestEncodeLiquidVDB(t *testing.T) {
	l := sceneboids.LiquidLevel{Dims: [3]int{9, 9, 9}, Cell: 0.1, Distance: make([]float32, 9*9*9)}
	for i := range l.Distance {
		l.Distance[i] = float32(math.Inf(-1))
	}
	if data, err := EncodeLiquidVDB(l); err != nil || len(data) == 0 {
		t.Fatalf("%d bytes, %v", len(data), err)
	}
}

// TestEncodeLiquidVDBDistance fills a tank to half its height, with a field that is cut off close to the surface as the solver's is, and wants the distance in metres in a band of three cells around the water and nowhere else.
func TestEncodeLiquidVDBDistance(t *testing.T) {
	const n, cell = 21, 0.1
	l := sceneboids.LiquidLevel{Dims: [3]int{n, n, n}, Cell: cell, Min: [3]float64{-1, 0, -1}, Distance: make([]float32, n*n*n)}
	for i := range l.Distance {
		l.Distance[i] = float32(min(max(float64(i/n%n)-10.25, -0.5), 2.8) * cell)
	}
	data, err := EncodeLiquidVDB(l)
	if err != nil {
		t.Fatal(err)
	}
	f, err := render3d.LoadOpenVDBBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	g := f.Grid("surface")
	if g == nil {
		t.Fatalf("no grid surface in %v", f.GridNames())
	}
	// Above the middle of the tank; the grid begins three cells outside its walls, and its z is up.
	for up := -2.25; up < 3; up++ {
		z := int32(math.Round(10.25+up)) + vdbBand
		if d := float64(g.Value(13, 13, z)); !(math.Abs(d-up*cell) < 1e-3*cell) || !g.IsActive(13, 13, z) {
			t.Errorf("%g cells above the water the distance is %g, active %v", up, d, g.IsActive(13, 13, z))
		}
	}
	for z, want := range map[int32]float64{8: -vdbBand * cell, 20: vdbBand * cell} {
		if d := float64(g.Value(13, 13, z)); !(math.Abs(d-want) < 1e-3*cell) || g.IsActive(13, 13, z) {
			t.Errorf("far from the surface, at %d, the distance is %g, want %g, active %v", z, d, want, g.IsActive(13, 13, z))
		}
	}
}
