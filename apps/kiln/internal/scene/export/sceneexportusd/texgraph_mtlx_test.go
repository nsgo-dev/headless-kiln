package sceneexportusd

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// mtlxGraph exercises every node kind, shaping step, ramp and blend a texture graph exports with.
const mtlxGraph = `version: 1
name: rusted bands
seed: 4
color: '#6a6f74'
roughness: 0.4
metallic: 0.8
emissive: '#000000'
bump: 2
graph:
  nodes:
    - {name: p, node: position}
    - {name: w, node: position, space: world}
    - {name: n, node: normal, space: world}
    - {name: uv, node: uv}
    - {name: up, node: vector, value: [0, 1, 0]}
    - {name: facing, node: vmath, op: dot, of: [n, up], mapRange: [0.2, 0.9, 0, 1]}
    - {name: shifted, node: vmath, op: add, of: [p, up]}
    - {name: scaled, node: vmath, op: scale, of: [shifted], factor: 0.5}
    - {name: sub, node: vmath, op: subtract, of: [w, p]}
    - {name: prod, node: vmath, op: multiply, of: [sub, up]}
    - {name: quot, node: vmath, op: divide, of: [prod, shifted]}
    - {name: cr, node: vmath, op: cross, of: [quot, up]}
    - {name: unit, node: vmath, op: normalize, of: [cr]}
    - {name: mag, node: vmath, op: abs, of: [unit]}
    - {name: len, node: vmath, op: length, of: [mag], math: fract}
    - {name: dist, node: vmath, op: distance, of: [p, w], math: snap, mathValue: 0.25}
    - {name: x, node: separate, of: [uv]}
    - {name: y, node: separate, of: [scaled], output: y, math: sin}
    - {name: back, node: combine, of: [x, y, len]}
    - {name: rust, node: fbm3d, frequency: 3, octaves: 3, gain: 0.6, levels: [0.4, 0.7]}
    - {name: specks, node: noise3d, vector: back, frequency: 12, seed: 3, pow: 2}
    - {name: cells, node: voronoi3d, frequency: 2, output: cell, steps: 4}
    - {name: cracks, node: voronoi3d, frequency: 2, output: edge, invert: true, math: max, mathWith: specks}
    - {name: pits, node: voronoi3d, vector: w, math: cos}
    - {name: relief, node: sum, of: [rust, cracks, dist], weights: [0.5, 1, 0.1], bias: 0.2}
    - {name: wear, node: product, of: [facing, pits], math: abs, mapClamp: false, mapRange: [0, 1, 1, 0]}
    - {name: glow, node: sum, of: [cells], math: min, mathValue: 0.5}
  paint:
    - {field: rust, color: ['#3a1c10', '#8a3b1a', '#c06a2a'], roughness: [0.6, 0.95], metallic: 0}
    - {field: wear, mask: cells, opacity: 0.7, color: [{pos: 0.2, color: '#202020'}, {pos: 0.8, color: '#e0e0e0'}], blend: multiply}
    - {field: specks, color: '#ffffff', blend: screen}
    - {field: cracks, color: '#101010', blend: add, opacity: 0.2}
    - {field: dist, color: '#ff0000', blend: darken}
    - {field: len, color: '#00ff00', blend: lighten}
    - {field: y, color: '#0000ff', blend: difference}
    - {field: glow, emissive: '#ff8000'}
  height: relief
`

func parseTex(t *testing.T, src string) *sceneassembly.TextureStack {
	t.Helper()
	st, ds := sceneassembly.ParseTexture("t.texture.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	return st
}

// TestTextureGraphMtlxValidates is the export's acceptance test: a graph using every exportable node, shaping step, ramp and blend writes a MaterialX document that passes the validator for both surface shaders, whose node definitions TestMtlxDefsMatchLibrary holds to the MaterialX 1.39 libraries.
func TestTextureGraphMtlxValidates(t *testing.T) {
	st := parseTex(t, mtlxGraph)
	for _, shader := range sceneexportmtlx.MtlxShaders {
		g, notes, err := sceneexportmtlx.TextureGraphMtlx(st, shader)
		if err != nil {
			t.Fatalf("%s: %v", shader, err)
		}
		doc := EncodeMtlxGraph(st.Name, g)
		if err := sceneexportmtlx.ValidateMaterialX(doc); err != nil {
			t.Fatalf("%s: %v\n%s", shader, err, doc)
		}
		text := string(doc)
		for _, want := range []string{`<position name="p" type="vector3" nodedef="ND_position_vector3">`, `name="space" type="string" value="world"`, "ND_noise3d_float", "ND_fractal3d_float", "ND_worleynoise3d_vector2", "ND_heighttonormal_vector3", `<surfacematerial name="rusted_bands"`} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the document has no %s", shader, want)
			}
		}
		if len(notes) != 1 || !strings.Contains(notes[0], "heighttonormal") {
			t.Errorf("%s: notes %q, want the height's normal", shader, notes)
		}
	}
	// A flat graph's occlusion has no MaterialX input, which a note says.
	flat := parseTex(t, "version: 1\nocclusion: 0.5\ngraph:\n  nodes:\n    - {name: uv, node: uv}\n    - {name: u, node: separate, of: [uv]}\n  paint:\n    - {field: u, color: '#ffffff'}\n")
	g, notes, err := sceneexportmtlx.TextureGraphMtlx(flat, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := sceneexportmtlx.ValidateMaterialX(EncodeMtlxGraph("flat", g)); err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "occlusion") {
		t.Errorf("flat graph notes %q, want the missing occlusion", notes)
	}
}

// TestTextureGraphMtlxUnsupported checks nodes without a MaterialX counterpart fail export by name.
func TestTextureGraphMtlxUnsupported(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"version: 1\ngraph:\n  nodes:\n    - {name: tiles, node: bricks}\n  paint:\n    - {field: tiles, color: '#ffffff'}\n", "node tiles: the flat tile's 2D patterns"},
		{"version: 1\ngraph:\n  nodes:\n    - {name: f, node: fbm}\n    - {name: c, node: cavity, of: [f]}\n  height: c\n", "node c: maps derived over the flat tile"},
		{"version: 1\ngraph:\n  nodes:\n    - {name: n, node: noise3d}\n  paint:\n    - {field: n, color: '#ffffff', blend: overlay}\n", "blend overlay"},
		{"version: 1\ngraph:\n  nodes:\n    - {name: n, node: noise3d}\n  paint:\n    - {field: n, color: ['#000000', '#ffffff'], rampInterp: ease}\n", "only a linear ramp"},
		{"version: 1\nlayers:\n  - {pattern: fbm, color: '#ffffff'}\n", "takes a texture graph"},
	} {
		_, _, err := sceneexportmtlx.TextureGraphMtlx(parseTex(t, tc.src), "")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error %v, want one containing %q", tc.src, err, tc.want)
		}
	}
}

// TestTextureGraphMtlxNames checks node names export as valid MaterialX names that keep clear of the graph outputs, which take the names of the shader inputs they feed.
func TestTextureGraphMtlxNames(t *testing.T) {
	st := parseTex(t, `version: 1
graph:
  nodes:
    - {name: normal, node: normal}
    - {name: base_color, node: separate, of: [normal], output: y}
    - {name: metalness, node: noise3d}
    - {name: rust-spots, node: fbm3d, frequency: 2}
    - {name: rust spots, node: noise3d, frequency: 3}
  paint:
    - {field: base_color, color: ['#000000', '#ffffff']}
    - {field: metalness, metallic: [0, 1]}
    - {field: rust-spots, roughness: [0.2, 0.9]}
    - {field: rust spots, emissive: '#ff8000'}
  height: rust-spots
`)
	for _, shader := range sceneexportmtlx.MtlxShaders {
		g, _, err := sceneexportmtlx.TextureGraphMtlx(st, shader)
		if err != nil {
			t.Fatalf("%s: %v", shader, err)
		}
		doc := EncodeMtlxGraph(st.Name, g)
		if err := sceneexportmtlx.ValidateMaterialX(doc); err != nil {
			t.Fatalf("%s: %v\n%s", shader, err, doc)
		}
		text := string(doc)
		want := []string{`<extract name="base_color_2"`, `name="rust_spots"`, `name="rust_spots_2"`}
		if shader == sceneexportmtlx.MtlxStandardSurface {
			want = append(want, `<normal name="normal_2"`, `<noise3d name="metalness_2"`)
		}
		for _, want := range want {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the document has no %s\n%s", shader, want, doc)
			}
		}
		// The validator holds names to MaterialX's own rule.
		bad := strings.Replace(text, `name="rust_spots"`, `name="rust-spots"`, 1)
		if err := sceneexportmtlx.ValidateMaterialX([]byte(bad)); err == nil || !strings.Contains(err.Error(), "not a valid element name") {
			t.Errorf("%s: a hyphenated name validates with %v", shader, err)
		}
	}
}

// TestTextureGraphMtlxZeroDivisors checks the network gives 0 where the evaluator does for a zero snap step or divisor component, instead of the engine's infinity or NaN.
func TestTextureGraphMtlxZeroDivisors(t *testing.T) {
	st := parseTex(t, `version: 1
graph:
  nodes:
    - {name: p, node: position}
    - {name: n, node: noise3d}
    - {name: flat, node: noise3d, frequency: 2, math: snap, mathValue: 0}
    - {name: steps, node: noise3d, frequency: 3, math: snap, mathWith: n}
    - {name: half, node: vmath, op: divide, of: [p, k]}
    - {name: k, node: vector, value: [2, 0, 4]}
    - {name: ratio, node: vmath, op: divide, of: [k, p]}
    - {name: hx, node: separate, of: [half]}
    - {name: ry, node: separate, of: [ratio], output: y}
    - {name: all, node: sum, of: [flat, steps, hx, ry]}
  paint:
    - {field: all, color: ['#000000', '#ffffff']}
`)
	g, _, err := sceneexportmtlx.TextureGraphMtlx(st, "")
	if err != nil {
		t.Fatal(err)
	}
	doc := EncodeMtlxGraph(st.Name, g)
	if err := sceneexportmtlx.ValidateMaterialX(doc); err != nil {
		t.Fatalf("%v\n%s", err, doc)
	}
	text := string(doc)
	for _, unwanted := range []string{`<noise3d name="flat"`, `name="flat_snap"`, `name="half_a_y"`, `name="half_b_`, `name="half_guard`, "ND_divide_vector3"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("the document has %s\n%s", unwanted, doc)
		}
	}
	for _, want := range []string{
		`<ifequal name="steps_snapguard" type="float" nodedef="ND_ifequal_float">`,
		`<ifequal name="ratio_guard_3" type="float" nodedef="ND_ifequal_float">`,
		`<combine3 name="half" type="vector3" nodedef="ND_combine3_vector3">`,
		`<input name="in2" type="float" value="0" />`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the document has no %s\n%s", want, doc)
		}
	}
}
