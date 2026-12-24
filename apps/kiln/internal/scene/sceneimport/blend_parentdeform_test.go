package sceneimport

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// parentTruth is what testdata/gen/make_parentdeform_fixtures.py records of a mesh object at a frame: its world matrix, by rows, and its evaluated vertices in its own space.
type parentTruth struct {
	World [4][4]float64 `json:"world"`
	Verts [][3]float64  `json:"verts"`
}

func truthMatrix(w [4][4]float64) polymesh.Mat4 {
	var m polymesh.Mat4
	for r := range 4 {
		for c := range 4 {
			m[c*4+r] = w[r][c]
		}
	}
	return m
}

// TestBlendParentDeform reads objects a lattice parent deforms, one that the lattice's action carries and one its own action moves through a still lattice, and objects a curve parent moves along its path, one whose curve's path time is keyed and its own action moves it, with an object below it, and one at a still path time turned by its own track and up axes, and holds their world matrices and world vertices, posed at frame 0 and solved at frames 1, 4, 8 and 12, to Blender's within 1e-4; the clip of Rider's action keys its node where the path puts it at each frame.
func TestBlendParentDeform(t *testing.T) {
	data, err := os.ReadFile("testdata/parentdeform_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	_, _, rep, bi, err := readBlend(data, os.DirFS("testdata"), ".", BlendOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range rep.Dropped {
		if d.Kind == "parent" || d.Kind == "animation" || d.Kind == "modifier" {
			t.Errorf("dropped %+v", d)
		}
	}
	raw, err := os.ReadFile("testdata/parentdeform_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Frames map[string]map[string]parentTruth `json:"frames"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	byName := map[string]*blend.Object{}
	for _, o := range bi.sc.Objects {
		byName[o.Name] = o
	}
	near := func(what string, got, want [3]float64) {
		t.Helper()
		for k := range 3 {
			if math.Abs(got[k]-want[k]) > 1e-4 {
				t.Errorf("%s %.5f, Blender %.5f", what, got, want)
				return
			}
		}
	}
	for _, f := range slices.Sorted(maps.Keys(golden.Frames)) {
		frame, err := strconv.Atoi(f)
		if err != nil {
			t.Fatal(err)
		}
		p := bi.cons.Solve(bi.sc.Evaluate(float64(frame)))
		for name, w := range golden.Frames[f] {
			o := byName[name]
			if o == nil {
				t.Fatalf("no object %s", name)
			}
			world, want := p.World[o], truthMatrix(w.World)
			for c := range 4 {
				near("frame "+f+" "+name+" world column "+strconv.Itoa(c), [3]float64{world[c*4], world[c*4+1], world[c*4+2]}, [3]float64{want[c*4], want[c*4+1], want[c*4+2]})
			}
			_, placed := bi.timeVarying(o)
			m := bi.meshAt(o, placed, float64(frame))
			if len(m.Positions) != len(w.Verts) {
				t.Fatalf("frame %s %s: %d vertices, Blender %d", f, name, len(m.Positions), len(w.Verts))
			}
			for i, v := range m.Positions {
				near("frame "+f+" "+name+" vertex "+strconv.Itoa(i), world.Point([3]float64{float64(v[0]), float64(v[1]), float64(v[2])}), want.Point(w.Verts[i]))
			}
		}
	}
	// Rider's action is a clip, which keys its node below Track's where the path puts it.
	rider, track := byName["Rider"], byName["Track"]
	found := false
	for _, c := range bi.ix.clips {
		i := slices.IndexFunc(c.channels, func(ch ixChannel) bool { return ch.node == bi.nodes[rider] })
		if i < 0 || c.channels[i].matrices == nil {
			continue
		}
		found = true
		ms := c.channels[i].matrices
		for _, f := range []int{1, 4, 8, 12} {
			w := golden.Frames[strconv.Itoa(f)]
			// Track stands still, so kiln's world matrix for it is its saved one.
			inv, ok := bi.cons.Solve(bi.sc.Evaluate(float64(f))).World[track].Inverse()
			if !ok || f-1 >= len(ms) {
				t.Fatalf("frame %d: %d matrices", f, len(ms))
			}
			want := inv.Mul(truthMatrix(w["Rider"].World))
			for col := range 4 {
				near("clip frame "+strconv.Itoa(f)+" Rider column "+strconv.Itoa(col), [3]float64{ms[f-1][col*4], ms[f-1][col*4+1], ms[f-1][col*4+2]}, [3]float64{want[col*4], want[col*4+1], want[col*4+2]})
			}
		}
	}
	if !found || track == nil {
		t.Error("no clip keys Rider's node")
	}
}
