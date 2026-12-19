package scenespline

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestExportHairGLBMasks checks that hair cards and multi-part fur shells export with no COLOR_0, that _HAIR_MASK holds exactly the masks the builders computed, that NSGo Game's loader reads the file, and that the export is byte-identical across runs.
func TestExportHairGLBMasks(t *testing.T) {
	cards := func() *sceneclothedit1.Scene {
		sc, _, err := BuildHairCards(scenescatter.HairCardSpec{Style: scenescatter.HairStyleBob, Strands: 12, Segments: 4, Seed: 3})
		if err != nil {
			t.Fatal(err)
		}
		return sc
	}
	shells := func() *sceneclothedit1.Scene {
		src := buildTestUVSphereScene([3]float64{0, 0, 0}, 0.5, 6, 8)
		d := src.Built.Drawables[0]
		extra := d.Parts[0]
		extra.Mesh.Positions = make([]math3d.Vec3, len(d.Parts[0].Mesh.Positions))
		for i, p := range d.Parts[0].Mesh.Positions {
			extra.Mesh.Positions[i] = math3d.Vec3{X: p.X + 2, Y: p.Y, Z: p.Z}
		}
		extra.MeshID, extra.MaterialID = 2, 2
		d.Parts = append(d.Parts, extra)
		sc, _, err := BuildFurShells(src, scenescatter.FurShellSpec{Layers: 4, Length: 0.05})
		if err != nil {
			t.Fatal(err)
		}
		if n := len(sc.Built.Drawables[0].Parts); n != 2 {
			t.Fatalf("fur shells have %d parts, want 2", n)
		}
		return sc
	}
	for name, build := range map[string]func() *sceneclothedit1.Scene{"cards": cards, "fur-shells": shells} {
		t.Run(name, func(t *testing.T) {
			sc := build()
			var want [][]math3d.Vec4
			for _, p := range sc.Built.Drawables[0].Parts {
				want = append(want, p.VertexColors)
			}
			glb, _, err := ExportHairGLB(sc)
			if err != nil {
				t.Fatal(err)
			}
			if len(sc.Built.Drawables[0].Parts[0].VertexColors) == 0 {
				t.Fatal("ExportHairGLB modified the source scene")
			}

			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("NSGo Game gltf.Load: %v", err)
			}
			for _, m := range doc.Meshes {
				for _, p := range m.Primitives {
					if len(p.Colors0) != 0 {
						t.Fatalf("mesh %q primitive has COLOR_0 (%d values)", m.Name, len(p.Colors0))
					}
				}
			}

			ed, err := scenecore8.NewGLBEditor(glb)
			if err != nil {
				t.Fatal(err)
			}
			part := 0
			for _, mesh := range ed.Meshes {
				var prims []struct {
					Attributes map[string]int `json:"attributes"`
				}
				if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
					t.Fatal(err)
				}
				for _, prim := range prims {
					if _, ok := prim.Attributes["COLOR_0"]; ok {
						t.Fatal("primitive has a COLOR_0 attribute")
					}
					acc, ok := prim.Attributes[scenescatter.HairMaskAttribute]
					if !ok {
						t.Fatalf("primitive has no %s: %v", scenescatter.HairMaskAttribute, prim.Attributes)
					}
					var typ string
					_ = json.Unmarshal(ed.Accessors[acc]["type"], &typ)
					off, stride, count, comp, err := ed.AccessorLayout(acc)
					if err != nil || comp != 5126 || typ != "VEC3" {
						t.Fatalf("%s accessor type %s component %d: %v", scenescatter.HairMaskAttribute, typ, comp, err)
					}
					if stride == 0 {
						stride = 12
					}
					w := want[part]
					if count != len(w) {
						t.Fatalf("part %d: %d mask values, want %d", part, count, len(w))
					}
					for vi, v := range w {
						for c, x := range [3]float32{v.X, v.Y, v.Z} {
							got := math.Float32frombits(binary.LittleEndian.Uint32(ed.Bin[off+vi*stride+4*c:]))
							if got != x {
								t.Fatalf("part %d vertex %d channel %d = %v, want %v", part, vi, c, got, x)
							}
						}
					}
					part++
				}
			}
			if part != len(want) {
				t.Fatalf("wrote %s on %d primitives, want %d", scenescatter.HairMaskAttribute, part, len(want))
			}

			again, _, err := ExportHairGLB(build())
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(glb, again) {
				t.Fatal("ExportHairGLB is not deterministic")
			}
		})
	}
}
