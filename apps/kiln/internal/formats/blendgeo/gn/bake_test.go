package gn

import (
	"io/fs"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestBakesShareNoFrames asks bakes that share an import's memo for their frames: two packed over different ranges, and two of linked files whose directories have the same relative path, each answer for themselves, and a file on disk is looked for once.
func TestBakesShareNoFrames(t *testing.T) {
	memo := map[any]any{}
	a, b := &blend.Object{Name: "A"}, &blend.Object{Name: "B"}
	packed := func(o *blend.Object, frames ...int) *Bake {
		k := &Bake{ID: 1, memo: memo, owner: simKey{o, "GeometryNodes"}, packed: map[string][]byte{}}
		for _, f := range frames {
			k.packed["meta_files/"+bakeName(f)+".json"] = []byte("{}")
		}
		return k
	}
	looked := 0
	disk := func(o *blend.Object, frame int) *Bake {
		return &Bake{ID: 1, dir: "//sim", memo: memo, owner: simKey{o, "GeometryNodes"}, open: func(p string) ([]byte, error) {
			looked++
			if p == "//sim/meta/"+bakeName(frame)+".json" {
				return []byte("{}"), nil
			}
			return nil, fs.ErrNotExist
		}}
	}
	for _, c := range []struct {
		name          string
		first, second *Bake
	}{
		{"packed", packed(a, 1, 2), packed(b, 3, 4)},
		{"on disk", disk(a, 1), disk(b, 3)},
	} {
		for range 2 {
			for _, f := range []int{1, 3} {
				if got, want := c.first.has(f), f == 1; got != want {
					t.Errorf("%s: the first bake has frame %d: %v, want %v", c.name, f, got, want)
				}
				if got, want := c.second.has(f), f == 3; got != want {
					t.Errorf("%s: the second bake has frame %d: %v, want %v", c.name, f, got, want)
				}
			}
		}
	}
	if looked != 4 {
		t.Errorf("looked for %d files, want each of 4 once", looked)
	}
}
