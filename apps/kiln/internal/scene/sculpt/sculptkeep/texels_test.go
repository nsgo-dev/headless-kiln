package sculptkeep

import (
	"math/rand/v2"
	"testing"
)

// TestTexelsFindsWhatWasPut writes rows with gaps and less than they have room for, and looks for every column, with the place each texel was measured from and with another.
func TestTexelsFindsWhatWasPut(t *testing.T) {
	const size = 64
	r := rand.New(rand.NewPCG(3, 4))
	want := make([]map[int]Texel, size)
	counts := make([]int, size)
	for y := range want {
		want[y] = map[int]Texel{}
		for x := range size {
			if y%5 == 0 || r.IntN(3) == 0 {
				continue
			}
			tx := Texel{Hit: [3]float64{r.NormFloat64(), float64(x), -0.0}, Normal: [3]float64{r.Float64(), 1, 0}, Open: r.Float64(), Curve: r.NormFloat64(), Found: r.IntN(2) == 0}
			want[y][x] = tx
		}
		counts[y] = len(want[y]) + y%3
	}
	place := func(x, y int) uint64 { return Place(int32(y%2), [3]float64{float64(x), float64(y)}, [3]float64{1}) }
	w := NewTexels(counts)
	for y := range size {
		row := w.Row(y)
		for x := range size {
			if tx, ok := want[y][x]; ok {
				row.Put(x, place(x, y), &tx)
			}
		}
		row.End()
	}
	got := ReadTexels(w.Bytes(), size)
	if got == nil {
		t.Fatal("the bytes do not read back")
	}
	for y := range size {
		row := got.Row(y)
		for x := range size {
			tx, ok := want[y][x]
			moved := x%7 == 3
			p := place(x, y)
			if moved {
				p++
			}
			if g, found := row.Find(x, p); found != (ok && !moved) || found && g != tx {
				t.Fatalf("texel %d,%d: %+v %v, want %+v %v", x, y, g, found, tx, ok && !moved)
			}
		}
	}
	if ReadTexels(w.Bytes()[1:], size) != nil || ReadTexels(w.Bytes(), size/2) != nil || ReadTexels(nil, size) != nil {
		t.Error("bytes of another length read as texels")
	}
	var none *Texels
	row := none.Row(3)
	if _, ok := row.Find(0, 0); ok {
		t.Error("no texels hold one")
	}
}
