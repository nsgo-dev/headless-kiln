package scenesurface

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// shelf is an Options.Kept in memory that counts what is put on it and what is found.
type shelf struct {
	on         map[string][]byte
	put, found int
}

func (s *shelf) Kept(name string) ([]byte, bool) {
	raw, ok := s.on[name]
	if ok {
		s.found++
	}
	return raw, ok
}

func (s *shelf) Keep(name string, raw []byte) { s.on[name], s.put = raw, s.put+1 }

// TestKeptTiles checks that a model dressed with the tiles of a run before is the same file as one that draws them, worn or not, and that another model and another colour take up those tiles too, save for brick, which holds its own colour.
func TestKeptTiles(t *testing.T) {
	for _, wear := range []float64{0, 0.5} {
		s := &shelf{on: map[string][]byte{}}
		glb := func(wide, red float32, kept *shelf) []byte {
			b := model([]string{"oak", "brick", "steel_polished", "red_paint"}, box(wide, 0.05, 0.1), box(0.5, 0.5, 0.5), box(0.1, 0.1, 0.1), box(0.2, 0.3, 0.2))
			for i := range b.Drawables[0].Parts {
				b.Drawables[0].Parts[i].Material.BaseColor = math3d.Vec4{X: red, Y: 0.2, Z: 0.1, W: 1}
			}
			o := Options{Strength: 1, Wear: wear, Size: 256}
			if kept != nil {
				o.Kept = kept
			}
			if _, err := Dress(t.Context(), b, o, nameOf); err != nil {
				t.Fatal(err)
			}
			var raw bytes.Buffer
			if err := scenemodel.ExportGLB(b, &raw, scenemodel.ExportOptions{}); err != nil {
				t.Fatal(err)
			}
			return raw.Bytes()
		}
		drawn := glb(0.3, 0.5, nil)
		if !bytes.Equal(drawn, glb(0.3, 0.5, s)) {
			t.Errorf("wear %v: keeping the tiles changes the model", wear)
		}
		tiles := s.put
		if tiles < 4 || s.found > 0 {
			t.Fatalf("wear %v: %d tiles kept and %d found in the first run", wear, tiles, s.found)
		}
		if !bytes.Equal(drawn, glb(0.3, 0.5, s)) {
			t.Errorf("wear %v: the kept tiles make another model", wear)
		}
		if s.put != tiles || s.found != tiles {
			t.Errorf("wear %v: %d of %d tiles taken up, %d drawn again", wear, s.found, tiles, s.put-tiles)
		}
		if other := glb(0.35, 0.4, s); !bytes.Equal(other, glb(0.35, 0.4, nil)) || s.put != tiles+1 {
			t.Errorf("wear %v: another model and colour draw %d tiles again, want only the brick", wear, s.put-tiles)
		}
	}
}
