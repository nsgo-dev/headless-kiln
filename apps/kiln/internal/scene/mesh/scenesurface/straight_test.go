package scenesurface

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestGrainFollowsWarp bends a wall, a beam and a roof and lays their courses, grain and shingles: every corner has the place on the tile that it has on the straight part, by what a part built here carries and by the extras of a file.
func TestGrainFollowsWarp(t *testing.T) {
	for _, c0 := range []struct {
		name string
		mesh render3d.Mesh
	}{{"brick", box(4, 2, 0.3)}, {"oak_wood", box(4, 0.2, 0.2)}, {"roof_tiles", box(4, 0.1, 3)}} {
		var pts []cadcore.Vec3
		for _, p := range c0.mesh.Positions {
			pts = append(pts, cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)})
		}
		field, err := cadwarp.New([]cadwarp.Step{{Kind: cadwarp.Sag, Amount: .4, Axis: 0, Whole: true}, {Kind: cadwarp.Twist, Amount: .3, Axis: 0}, {Kind: cadwarp.Bend, Amount: .8, Axis: 0, Toward: 2}}, slices.Clone(pts), 1)
		if err != nil {
			t.Fatal(err)
		}
		path := cadwarp.Path{{Frame: cadwarp.Frame{X: cadcore.Vec3{X: 1}, Y: cadcore.Vec3{Y: 1}, Z: cadcore.Vec3{Z: 1}}, Field: field}}
		bent := render3d.Mesh{}
		for _, p := range pts {
			p = field.At(p)
			bent.Positions = append(bent.Positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
		}
		raw, err := json.Marshal(map[string]any{partnodes.WarpKey: path})
		if err != nil {
			t.Fatal(err)
		}
		for _, wear := range []float64{0, 0.3} {
			plain := model([]string{c0.name}, c0.mesh)
			dress(t, plain, Options{Strength: 1, Wear: wear, Size: 512, Repeat: 0.9})
			if wear > 0 {
				// The atlas is laid out by the bent form, so only that it can be drawn is checked.
				b := model([]string{c0.name}, bent)
				MarkWarp(b.Drawables[0].Node, path)
				dress(t, b, Options{Strength: 1, Wear: wear, Size: 512, Repeat: 0.9})
				continue
			}
			for how, mark := range map[string]func(*scenemodel.Built){
				"built": func(b *scenemodel.Built) { MarkWarp(b.Drawables[0].Node, path) },
				"read": func(b *scenemodel.Built) {
					b.Drawables[0].Node.SetAttachment(scenemodel.ExtrasAttachmentKey, json.RawMessage(raw))
				},
				"planned": func(b *scenemodel.Built) {
					n := b.Drawables[0].Node
					n.Name = "a"
					plan, err := json.Marshal(map[string]any{"kiln_nodes": partnodes.Plan{Nodes: []partnodes.Node{{Name: "all", Parent: -1, Parts: []string{"a"}, Warp: path}}}})
					if err != nil {
						t.Fatal(err)
					}
					n.SetAttachment(scenemodel.ExtrasAttachmentKey, json.RawMessage(plan))
				},
			} {
				b := model([]string{c0.name}, bent)
				mark(b)
				dress(t, b, Options{Strength: 1, Wear: wear, Size: 512, Repeat: 0.9})
				for i, p := range plain.Drawables[0].Parts {
					got := b.Drawables[0].Parts[i].Mesh.UVs
					if len(got) != len(p.Mesh.UVs) || len(got) == 0 {
						t.Fatalf("%s %s: part %d has %d places, straight %d", c0.name, how, i, len(got), len(p.Mesh.UVs))
					}
					// Where the tile begins on a part may go by the last bit of its corners, so each triangle is held to its first one.
					for k, uv := range p.Mesh.UVs {
						a, c := p.Mesh.UVs[k-k%3], got[k-k%3]
						if d := math.Hypot(float64(uv.X-a.X-got[k].X+c.X), float64(uv.Y-a.Y-got[k].Y+c.Y)); d > 1e-3 {
							t.Fatalf("%s %s: corner %d lies %v from the first, straight %v", c0.name, how, k, got[k].Sub(c), uv.Sub(a))
						}
					}
				}
			}
		}
	}
}
