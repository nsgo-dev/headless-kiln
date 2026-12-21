package sceneterraingen

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// wallStack is the authoring guide's brick wall layer stack, and wallGraph the same surface as a graph: its height is the explicit sum the stack accumulates (the grit's 0.1 scaled again by its 0.3 opacity), and the dirt reads the cavity of that sum, as the stack's later layer reads the cavity of the height above it.
const (
	wallStack = `version: 1
size: 128
color: '#8a3b2a'
occlusion: 0.6
layers:
  - {name: brick, pattern: bricks, period: [4, 8], jitter: 0.2, height: 1}
  - {pattern: bricks, period: [4, 8], output: cell, color: ['#6e2d20', '#a8543a'], roughness: [0.75, 0.85]}
  - {pattern: bricks, period: [4, 8], output: mask, invert: true, color: '#b8b0a0', roughness: 0.95}
  - {name: grit, pattern: fbm, period: 16, height: 0.1, color: '#000000', blend: multiply, opacity: 0.3}
  - {pattern: sum, of: [cavity], levels: [0.2, 0.6], mask: grit, color: '#3a3026', opacity: 0.6}
`
	wallGraph = `version: 1
size: 128
color: '#8a3b2a'
occlusion: 0.6
graph:
  nodes:
    - {name: dirt, node: cavity, of: [relief], levels: [0.2, 0.6]}
    - {name: relief, node: sum, of: [brick, gritHeight], weights: [1, 0.3]}
    - {name: gritHeight, node: sum, of: [grit], weights: [0.1]}
    - {name: brick, node: bricks, period: [4, 8], jitter: 0.2}
    - {name: cell, node: bricks, period: [4, 8], output: cell}
    - {name: mortar, node: bricks, period: [4, 8], output: mask, invert: true}
    - {name: grit, node: fbm, period: 16}
  paint:
    - {field: cell, color: ['#6e2d20', '#a8543a'], roughness: [0.75, 0.85]}
    - {field: mortar, color: '#b8b0a0', roughness: 0.95}
    - {field: grit, color: '#000000', blend: multiply, opacity: 0.3}
    - {field: dirt, mask: grit, color: '#3a3026', opacity: 0.6}
  height: relief
`
)

// mapsDiffer reports which of a's and b's maps differ in any byte.
func mapsDiffer(a, b *sceneproctex.ProcTexResult) []string {
	var bad []string
	for _, m := range []struct {
		name string
		a, b []byte
	}{
		{"basecolor", a.BaseColor.Pix, b.BaseColor.Pix},
		{"normal", a.Normal.Pix, b.Normal.Pix},
		{"orm", a.ORM.Pix, b.ORM.Pix},
		{"height", a.HeightMap.Pix, b.HeightMap.Pix},
	} {
		if !bytes.Equal(m.a, m.b) {
			bad = append(bad, m.name)
		}
	}
	return bad
}

func synth(t *testing.T, src string, opts sceneassembly.ProcTexOptions) *sceneproctex.ProcTexResult {
	t.Helper()
	opts.Stack = mustTexture(t, src)
	res, err := SynthesizeProcTex(opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestTextureGraphBakesAsStack is the acceptance test of the graph form: a graph equal to a layer stack bakes the same bytes, for the authoring guide's wall, whose dirt reads a derived cavity map, and for every pattern and output, read through a sum as the generator tests read them.
func TestTextureGraphBakesAsStack(t *testing.T) {
	for _, seed := range []int64{0, 7} {
		opts := sceneassembly.ProcTexOptions{Seed: seed, Scale: 1.5, Size: 128}
		if bad := mapsDiffer(synth(t, wallStack, opts), synth(t, wallGraph, opts)); len(bad) > 0 {
			t.Errorf("wall, seed %d: the graph's %v differ from the stack's", seed, bad)
		}
	}
	for _, layer := range generatorLayers {
		stack := "version: 1\nlayers:\n  - {name: w, pattern: fbm, period: 3}\n  - {name: g, " + strings.TrimPrefix(layer, "{") + "\n  - {pattern: sum, of: [g], height: 1, color: ['#000000', '#ffffff']}\n"
		node := strings.Replace(strings.TrimPrefix(layer, "{"), "pattern:", "node:", 1)
		graph := "version: 1\ngraph:\n  nodes:\n    - {name: s, node: sum, of: [g]}\n    - {name: g, " + node + "\n    - {name: w, node: fbm, period: 3}\n  paint:\n    - {field: s, color: ['#000000', '#ffffff']}\n  height: s\n"
		opts := sceneassembly.ProcTexOptions{Seed: 3, Size: 64}
		if bad := mapsDiffer(synth(t, stack, opts), synth(t, graph, opts)); len(bad) > 0 {
			t.Errorf("%s: the graph's %v differ from the stack's", layer, bad)
		}
	}
}

// TestTextureGraphVectorNodes checks the coordinate and vector nodes on the flat tile: a pattern reads its UV through a vector node, and vmath and separate give the fields their definitions do.
func TestTextureGraphVectorNodes(t *testing.T) {
	st := mustTexture(t, `version: 1
graph:
  nodes:
    - {name: uv, node: uv}
    - {name: shift, node: vector, value: [0.25, 0.5, 2]}
    - {name: moved, node: vmath, op: add, of: [uv, shift]}
    - {name: twice, node: vmath, op: scale, of: [moved], factor: 2}
    - {name: x, node: separate, of: [twice]}
    - {name: z, node: separate, of: [twice], output: z}
    - {name: len, node: vmath, op: length, of: [shift]}
    - {name: dot, node: vmath, op: dot, of: [uv, shift]}
    - {name: back, node: combine, of: [x, z, len]}
    - {name: cross, node: vmath, op: cross, of: [uv, shift]}
    - {name: cx, node: separate, of: [cross], output: y}
    - {name: plain, node: bricks, output: cell}
    - {name: offset, node: bricks, output: cell, vector: moved}
  paint:
    - {field: x, color: '#ffffff'}
  height: plain
`)
	ev := newTexEval(st, 64, 64, 1, 0)
	sc := ev.scratch()
	idx := map[string]int{}
	for i := range st.Layers {
		if n := st.Layers[i].Name(); n != "" {
			idx[n] = i
		}
	}
	at := func(u, v float64) map[string]float64 {
		clear(sc.have)
		out := map[string]float64{}
		for i := range st.Layers {
			sc.field[i] = ev.Field(i, sc, 0, 0, u, v)
		}
		for n, i := range idx {
			out[n] = sc.field[i]
		}
		return out
	}
	u, v := 0.3, 0.6
	f := at(u, v)
	want := map[string]float64{"x": 2 * (u + 0.25), "z": 4, "len": math.Sqrt(0.25*0.25 + 0.5*0.5 + 4), "dot": u*0.25 + v*0.5, "cx": 0*0.25 - u*2}
	for n, w := range want {
		if math.Abs(f[n]-w) > 1e-12 {
			t.Errorf("%s = %v, want %v", n, f[n], w)
		}
	}
	if got := sc.vec[idx["back"]]; got != [3]float64{f["x"], 4, f["len"]} {
		t.Errorf("combine = %v", got)
	}
	// Bricks read at the shifted UV give the plain bricks' value there.
	if g := at(u+0.25, v+0.5); math.Abs(f["offset"]-g["plain"]) > 1e-12 {
		t.Errorf("bricks at vector moved = %v, plain bricks at the moved UV = %v", f["offset"], g["plain"])
	}
}

// TestTextureGraphSpatialNeedsModel checks a graph sampling position bakes onto a model but not into a flat tile.
func TestTextureGraphSpatialNeedsModel(t *testing.T) {
	st := mustTexture(t, "version: 1\nname: speckle\ngraph:\n  nodes:\n    - {name: n, node: noise3d, frequency: 4}\n  paint:\n    - {field: n, color: '#ffffff'}\n")
	if !st.Spatial {
		t.Fatal("a graph sampling 3D noise at the position is not spatial")
	}
	if _, err := SynthesizeProcTex(sceneassembly.ProcTexOptions{Stack: st, Size: 64}); err == nil || !strings.Contains(err.Error(), "-bake-3d") {
		t.Errorf("SynthesizeProcTex of a spatial graph: %v, want an error pointing at -bake-3d", err)
	}
}

// spatialGraph paints the object-space height as a black-to-white ramp, roughness from world-space 3D noise and the height from fbm3d, so the bake shows which space each node read.
const spatialGraph = `version: 1
name: bands
graph:
  nodes:
    - {name: p, node: position}
    - {name: y, node: separate, of: [p], output: y, mapRange: [-0.5, 0.5, 0, 1]}
    - {name: w, node: position, space: world}
    - {name: speckle, node: noise3d, vector: w, frequency: 6}
    - {name: bumps, node: fbm3d, frequency: 8, octaves: 3}
    - {name: up, node: normal}
    - {name: facing, node: separate, of: [up], output: y}
  paint:
    - {field: y, color: ['#000000', '#ffffff']}
    - {field: speckle, roughness: [0.2, 0.9]}
    - {field: facing, metallic: 1}
  height: bumps
`

// TestTextureGraphBake3D checks a spatial graph bakes onto a model: the base colour follows the object-space height, the normal sampled faces up only on the top face, the height bends the normal, and the bake is deterministic.
func TestTextureGraphBake3D(t *testing.T) {
	st := mustTexture(t, spatialGraph)
	run := func() *Bake3DResult {
		res, err := Bake3DAtlas(makeTestUVCubeBuilt(), Bake3DOptions{Size: 128, Stack: st, Seed: 2})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	a, b := run(), run()
	if !bytes.Equal(a.BaseColor.Pix, b.BaseColor.Pix) || !bytes.Equal(a.Normal.Pix, b.Normal.Pix) || !bytes.Equal(a.ORM.Pix, b.ORM.Pix) {
		t.Fatal("two bakes of one graph differ")
	}
	// Faces sit in a 3x2 grid of the atlas: top (+Y) at column 0 row 0, bottom (-Y) at column 1 row 0.
	texel := func(col, row int) (lum, metal float64, nrm [3]uint8) {
		x, y := col*128/3+21, row*64+32
		o := a.BaseColor.PixOffset(x, y)
		lum = float64(a.BaseColor.Pix[o])
		metal = float64(a.ORM.Pix[a.ORM.PixOffset(x, y)+2])
		no := a.Normal.PixOffset(x, y)
		return lum, metal, [3]uint8{a.Normal.Pix[no], a.Normal.Pix[no+1], a.Normal.Pix[no+2]}
	}
	topLum, topMetal, _ := texel(0, 0)
	botLum, botMetal, _ := texel(1, 0)
	if topLum < 250 || botLum > 5 {
		t.Errorf("base colour at the top face %v and the bottom face %v, want white and black from the object-space height", topLum, botLum)
	}
	if topMetal < 250 || botMetal > 5 {
		t.Errorf("metallic at the top face %v and the bottom face %v, want the normal's y painting only the top", topMetal, botMetal)
	}
	flat := 0
	for o := 0; o < len(a.Normal.Pix); o += 4 {
		if a.Normal.Pix[o] == 128 && a.Normal.Pix[o+1] == 128 {
			flat++
		}
	}
	if flat > len(a.Normal.Pix)/4*9/10 {
		t.Errorf("%d of %d normal texels are flat; the fbm3d height should bend them", flat, len(a.Normal.Pix)/4)
	}
	// World-space noise moves with the object, object-space colour does not.
	moved := makeTestUVCubeBuilt()
	moved.Objects["cube"].SetPosition(math3d.Vec3{X: 3.3, Y: 0, Z: 1.7})
	m, err := Bake3DAtlas(moved, Bake3DOptions{Size: 128, Stack: st, Seed: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(m.BaseColor.Pix, a.BaseColor.Pix) {
		t.Error("moving the object changed the object-space base colour")
	}
	if bytes.Equal(m.ORM.Pix, a.ORM.Pix) {
		t.Error("moving the object left the world-space roughness noise unchanged")
	}
}
