package sceneimport

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"golang.org/x/image/font/gofont/goregular"
)

// renderTruth is what testdata/rendermode_b52.json records for one of Blender's depsgraphs (testdata/gen/make_rendermode_fixtures.py).
type renderTruth struct {
	// Drawn names the objects and, as <instancer>><object>, the copies the depsgraph holds.
	Drawn []string
	// Meshes holds each geometry object's evaluated vertices, in its own space.
	Meshes map[string][][3]float64
	// Hair holds the points of each of Scalp's hairs, in its space; hairs whose paths Python does not give are at Scalp's origin, (-36, 0, 0) in its space.
	Hair [][][3]float64
}

// TestBlendRenderEvaluation reads testdata/rendermode_b52.blend, whose objects' viewport and render settings differ, with -evaluate render and viewport: each mesh, curve, surface, text and metaball object's evaluated vertices are Blender's for the render depsgraph, or the viewport one, within 1e-4, and the objects and copies drawn are those of Blender's depsgraph; with render, Scalp's hairs are drawn at their render steps as Blender renders them.
func TestBlendRenderEvaluation(t *testing.T) {
	data, err := os.ReadFile("testdata/rendermode_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	js, err := os.ReadFile("testdata/rendermode_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var truth map[string]renderTruth
	if err := json.Unmarshal(js, &truth); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{EvaluateRender, EvaluateViewport} {
		t.Run(mode, func(t *testing.T) {
			want := truth[mode]
			// The text is set in Go Regular, which the file names beside itself.
			fonts := fstest.MapFS{"Go-Regular.ttf": {Data: goregular.TTF}}
			_, _, rep, bi, err := readBlend(data, fonts, ".", BlendOptions{Evaluate: mode})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range rep.Dropped {
				// What is hidden in renders is reported as exported only where it is drawn.
				if d.Kind == "render_hidden" && mode == EvaluateRender {
					t.Errorf("dropped %+v", d)
				}
			}
			var drawn []string
			objects := map[string]*blend.Object{}
			for _, o := range bi.sc.Objects {
				objects[o.Name] = o
				n := bi.nodes[o]
				if n == nil {
					continue
				}
				if len(n.draws) > 0 {
					drawn = append(drawn, o.Name)
				}
				if o.Instance != nil {
					for _, k := range n.kids {
						if len(k.draws) > 0 {
							drawn = append(drawn, o.Name+">"+k.name)
						}
					}
				}
			}
			slices.Sort(drawn)
			// Blender's depsgraph also holds the objects that draw no geometry and a curve, text or metaball object's own geometry as a copy of it.
			wantDrawn := slices.DeleteFunc(slices.Clone(want.Drawn), func(s string) bool {
				a, b, copied := strings.Cut(s, ">")
				return copied && a == b || !copied && want.Meshes[s] == nil
			})
			if !slices.Equal(drawn, wantDrawn) {
				t.Errorf("drawn %v, Blender %v", drawn, wantDrawn)
			}
			for name, verts := range want.Meshes {
				o := objects[name]
				if o == nil || bi.nodes[o] == nil || len(bi.nodes[o].draws) == 0 {
					continue
				}
				m := bi.nodes[o].draws[0].mesh
				got := map[int][3]float64{}
				for i, v := range m.points {
					got[v] = m.pos[i]
				}
				if len(got) != len(verts) {
					t.Errorf("%s: %d vertices, Blender %d", name, len(got), len(verts))
					continue
				}
				used := make([]bool, len(verts))
				for _, g := range got {
					j := -1
					for k, w := range verts {
						if !used[k] && near3(g, w) {
							j = k
							break
						}
					}
					if j < 0 {
						t.Errorf("%s: vertex %v is not one of Blender's", name, g)
						break
					}
					used[j] = true
				}
			}
			if mode == EvaluateRender {
				renderHair(t, bi, objects["Scalp"], want.Hair)
			}
		})
	}
}

// renderHair checks that Scalp draws all its hairs at its render steps, through the points Blender's render depsgraph gives for those whose paths Python gives, about the half its viewport displays.
func renderHair(t *testing.T, bi *blendImport, scalp *blend.Object, want [][][3]float64) {
	t.Helper()
	var pts *ixPoints
	for _, k := range bi.nodes[scalp].kids {
		if k.name == "Scalp.Groom" && len(k.draws) == 1 {
			pts = k.draws[0].points
		}
	}
	if pts == nil || pts.curves != len(want) || len(pts.pos) != len(want)*len(want[0]) {
		t.Fatalf("hair %+v, want %d hairs of %d points", pts, len(want), len(want[0]))
	}
	given := 0
	for c, hair := range want {
		if !slices.ContainsFunc(hair, func(p [3]float64) bool { return p != hair[0] }) {
			continue
		}
		given++
		for i, w := range hair {
			g := pts.pos[c*len(hair)+i]
			if !near3(g, w) {
				t.Fatalf("hair %d point %d at %v, Blender %v", c, i, g, w)
			}
		}
	}
	if given == 0 {
		t.Error("Blender gives the paths of no hair")
	}
}

// near3 reports whether a and b are within 1e-4 of each other in every coordinate.
func near3(a, b [3]float64) bool {
	return math.Abs(a[0]-b[0]) <= 1e-4 && math.Abs(a[1]-b[1]) <= 1e-4 && math.Abs(a[2]-b[2]) <= 1e-4
}

// TestAddPointPrimitivesRefusesNonFinite gives addPointPrimitives a point at an infinite place, whose bounds JSON cannot hold: an error, not a GLB with a null accessor.
func TestAddPointPrimitivesRefusesNonFinite(t *testing.T) {
	g := &glbChunks{doc: map[string]json.RawMessage{"asset": json.RawMessage(`{"version":"2.0"}`), "nodes": json.RawMessage(`[{"name":"P"}]`)}}
	glb, err := g.join()
	if err != nil {
		t.Fatal(err)
	}
	pts := []builtPoints{{name: "P", pts: &ixPoints{name: "P", pos: [][3]float64{{0, math.Inf(1), 0}}}}}
	point := func(p [3]float64) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	if _, _, err := addPointPrimitives(glb, pts, point, nil); err == nil || !strings.Contains(err.Error(), "points or curves of P") {
		t.Errorf("error %v", err)
	}
}
