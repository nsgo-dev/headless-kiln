package sceneclothedit2

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const keepSculpt = `version: 1
resolution: 64
mirror: x
colorBlend: 0.03
skinBlend: 0.06
materials:
  - {name: skin, color: '#80a040'}
  - {name: cloth, color: '#a03020'}
bones:
  - {name: hip, head: [0, 0, 0], tail: [0, 0.3, 0]}
  - {name: arm, parent: hip, head: [0.1, 0.3, 0], tail: [0.4, 0.3, 0]}
groups:
  - {name: hand, k: 0.02}
  - {name: bite, op: subtract, k: 0.01}
primitives:
  - {shape: ellipsoid, pos: [0, 0.15, 0], radii: [0.12, 0.2, 0.1], material: skin, bone: hip}
  - {shape: capsule, a: [0.1, 0.3, 0], b: [0.35, 0.3, 0], radius: 0.03, k: 0.03, material: cloth, bone: arm}
  - {shape: sphere, pos: [0.38, 0.3, 0], radius: 0.04, group: hand, material: skin, bone: arm}
  - {shape: tube, points: [{pos: [0.38, 0.3, 0], radius: 0.02}, {pos: [0.44, 0.32, 0.02], radius: 0.012}, {pos: [0.48, 0.3, 0.03], radius: 0.004}], k: 0.01, group: hand, material: cloth}
  - {shape: box, pos: [0.38, 0.33, 0], size: [0.02, 0.03, 0.2], op: subtract, group: hand}
  - {shape: sphere, pos: [0, 0.2, 0.1], radius: 0.03, group: bite}
  - {shape: sphere, pos: [0.03, 0.2, 0.11], radius: 0.02, group: bite, k: 0.01}
  - {shape: sphere, pos: [0.05, 0.05, 0.09], radius: 0.04, op: paint, color: '#ffffff', colorBlend: 0.01}
  - {shape: torus, pos: [0, 0.34, 0], radius: 0.08, tubeRadius: 0.015, k: 0.005, material: cloth}
`

// TestKeepsGiveTheFullWeights folds random points of every brick over the brick's own list and over every primitive, in each mode a mesh pass uses, and wants the same weights: what a list drops must hold no weight there at all.
func TestKeepsGiveTheFullWeights(t *testing.T) {
	docs := map[string][]byte{"keep.sculpt.yaml": []byte(keepSculpt)}
	examples := filepath.Join("..", "..", "..", "..", "examples")
	for _, name := range []string{"goblin/goblin_body.sculpt.yaml", "pelican/models/head.sculpt.yaml", "sculpt/anime-figure.sculpt.yaml"} {
		data, err := os.ReadFile(filepath.Join(examples, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		docs[name] = data
	}
	for name, data := range docs {
		t.Run(name, func(t *testing.T) {
			doc, ds := sceneparams.ParseSculpt(name, data)
			if doc == nil {
				t.Fatal(ds)
			}
			f, err := CompileSculpt(doc, 0)
			if err != nil {
				t.Fatal(err)
			}
			rng := rand.New(rand.NewPCG(1, 2))
			want, got := make([]float64, len(f.Prims)), make([]float64, len(f.Prims))
			wm, gm := make([]bool, len(f.Prims)), make([]bool, len(f.Prims))
			dropped := 0
			for _, m := range []struct {
				mode scenesculpt.BlendMode
				minK float64
			}{{scenesculpt.BlendColour, 0}, {scenesculpt.BlendBones, f.SkinBlend}, {scenesculpt.BlendShape, 0}} {
				cur := f.NewKeeps(m.mode, m.minK).Cursor()
				for range 4000 {
					tag := int32(rng.IntN(len(f.Shells) + 1))
					if tag == 0 && f.NoMain {
						tag = 1
					}
					sf := f.SurfaceField(tag)
					// Most points lie within a few voxels of a primitive, where weights are shared.
					var p [3]float64
					b := sf.Bounds()
					lo, hi := [3]float32{b.Min.X, b.Min.Y, b.Min.Z}, [3]float32{b.Max.X, b.Max.Y, b.Max.Z}
					for a := range p {
						p[a] = float64(lo[a]) + rng.Float64()*float64(hi[a]-lo[a])
					}
					near, keep := cur.At(tag, p[0], p[1], p[2])
					if near != sf {
						t.Fatalf("At(%d) returned another surface's field", tag)
					}
					dropped += len(f.Prims) - len(keep.Prims)
					sf.BlendOf(nil, p[0], p[1], p[2], m.minK, want, wm, m.mode)
					sf.BlendOf(keep, p[0], p[1], p[2], m.minK, got, gm, m.mode)
					for i := range want {
						// The sign of a zero is dropped with the rest: nothing downstream reads a weight of zero.
						if want[i] != got[i] || want[i] != 0 && wm[i] != gm[i] {
							t.Fatalf("mode %d at %v, surface %d: %s weighs %v (mirrored %v) over the brick's list, %v (%v) over every primitive", m.mode, p, tag, f.Paths[i], got[i], gm[i], want[i], wm[i])
						}
					}
				}
			}
			if dropped == 0 {
				t.Error("no list dropped a primitive, so this compared nothing")
			}
		})
	}
}
