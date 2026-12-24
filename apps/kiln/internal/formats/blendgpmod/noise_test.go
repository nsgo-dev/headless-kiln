package blendgpmod

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// noiseLayer is the strokes Blender evaluates for one layer at one frame, as testdata/gen/make_gpnoise_fixtures.py records them.
type noiseLayer struct {
	Name    string
	Strokes []struct {
		FillOpacity float64 `json:"fill_opacity"`
		// Points are position, radius, opacity and rotation.
		Points [][]float64
	}
}

// TestNoiseMatchesBlender evaluates every Noise object of testdata/gpnoise_b52.blend (testdata/gen/make_gpnoise_fixtures.py) at each frame its golden records and holds each point's position, radius, opacity and rotation, and each stroke's fill opacity, to Blender's within 1e-4; only the objects whose noise changes with the frame in Step mode note it.
func TestNoiseMatchesBlender(t *testing.T) {
	const tol = 1e-4
	raw, err := os.ReadFile("testdata/gpnoise_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Frames  []float64
		Objects map[string][][]noiseLayer
	}
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/gpnoise_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		frames, ok := g.Objects[o.Name]
		if !ok || o.GreasePencil == nil {
			continue
		}
		seen++
		stepped := o.Name == "AllStep" || o.Name == "AllEveryFrame"
		t.Run(o.Name, func(t *testing.T) {
			for fi, frame := range g.Frames {
				for li, l := range o.GreasePencil.Layers {
					gi := slices.IndexFunc(frames[fi], func(gl noiseLayer) bool { return gl.Name == l.Name })
					if gi < 0 {
						t.Fatalf("frame %g: Blender evaluates no layer %s", frame, l.Name)
					}
					gl := frames[fi][gi]
					key := Key{Shown: true, Frame: frame}
					for ki, k := range l.Frames {
						if float64(k.Frame) <= frame {
							key.Start, key.End = k.Frame, 0
							if ki+1 < len(l.Frames) {
								key.End = l.Frames[ki+1].Frame
							}
						}
					}
					d, notes := Apply(o, li, o.GreasePencil.Drawings[l.At(frame)], key)
					if (len(notes) > 0) != stepped || slices.ContainsFunc(notes, func(n string) bool { return !strings.Contains(n, "changes its noise every") }) {
						t.Errorf("frame %g layer %s notes %q", frame, l.Name, notes)
					}
					if len(d.Strokes) != len(gl.Strokes) {
						t.Fatalf("frame %g layer %s: %d strokes, Blender %d", frame, l.Name, len(d.Strokes), len(gl.Strokes))
					}
					for si, s := range d.Strokes {
						gs := gl.Strokes[si]
						if len(s.Positions) != len(gs.Points) {
							t.Fatalf("frame %g layer %s stroke %d: %d points, Blender %d", frame, l.Name, si, len(s.Positions), len(gs.Points))
						}
						if math.Abs(float64(s.FillOpacity)-gs.FillOpacity) > tol {
							t.Errorf("frame %g layer %s stroke %d: fill opacity %v, Blender %v", frame, l.Name, si, s.FillOpacity, gs.FillOpacity)
						}
						for p, want := range gs.Points {
							var rot float32
							if s.Rotation != nil {
								rot = s.Rotation[p]
							}
							got := []float32{s.Positions[p][0], s.Positions[p][1], s.Positions[p][2], s.Radius[p], s.Opacity[p], rot}
							if !near(got, want, tol) {
								t.Errorf("frame %g layer %s stroke %d point %d: %v, Blender %v", frame, l.Name, si, p, got, want)
							}
						}
					}
				}
			}
		})
	}
	if seen != len(g.Objects) {
		t.Errorf("read %d of the golden's %d objects", seen, len(g.Objects))
	}
}

// TestNoiseNameHash holds the hash of names that seeds the Noise modifier to what renaming objects in Blender shows: A to B moves the noise as raising the seed by one, AA to BA as raising it by 37, and A to AA as raising it by 2405, over UTF-8 bytes read unsigned.
func TestNoiseNameHash(t *testing.T) {
	if nameHash("B")-nameHash("A") != 1 || nameHash("BA")-nameHash("AA") != 37 || nameHash("AA")-nameHash("A") != 2405 {
		t.Errorf("hashes A %d, B %d, AA %d, BA %d", nameHash("A"), nameHash("B"), nameHash("AA"), nameHash("BA"))
	}
	if nameHash("Ä") != 0xC3*37+0x84 {
		t.Errorf("hash of Ä %d", nameHash("Ä"))
	}
}
