package sceneassembly

import (
	"strings"
	"testing"
)

func TestTextureGraphValidationErrors(t *testing.T) {
	const paint = "  paint:\n    - {field: a, color: '#ffffff'}\n"
	cases := []struct {
		src, want, field string
		line             int
	}{
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: sum, of: [b]}\n    - {name: b, node: sum, of: [a]}\n" + paint, "cycle", "graph.nodes[0].name", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: c, node: sum, of: [a]}\n    - {name: a, node: sum, of: [b]}\n    - {name: b, node: sum, of: [a]}\n  paint:\n    - {field: c, color: '#ffffff'}\n", "nodes a, b read each other in a cycle", "graph.nodes[1].name", 5},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: bogus}\n" + paint, "unknown node", "graph.nodes[0].node", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: sum, of: [cavity]}\n" + paint, "through a node", "graph.nodes[0].of", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: fbm}\n    - {name: a, node: noise}\n" + paint, "used twice", "graph.nodes[1].name", 5},
		{"version: 1\ngraph:\n  nodes:\n    - {name: slope, node: fbm}\n" + paint, "is a node kind", "graph.nodes[0].name", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: fbm}\n  paint:\n    - {field: b, color: '#ffffff'}\n", "names no node", "graph.paint[0].field", 6},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: uv}\n" + paint, "is a vector where a field is needed", "graph.paint[0].field", 6},
		{"version: 1\ngraph:\n  nodes:\n    - {name: f, node: fbm}\n    - {name: a, node: noise3d, vector: f}\n" + paint, "is a field where a vector is needed", "graph.nodes[1].vector", 5},
		{"version: 1\ngraph:\n  nodes:\n    - {name: p, node: uv}\n    - {name: a, node: vmath, op: dot, of: [p]}\n" + paint, "vmath dot reads 2 input(s), got 1", "graph.nodes[1].of", 5},
		{"version: 1\ngraph:\n  nodes:\n    - {name: p, node: uv}\n    - {name: a, node: vmath, of: [p, p]}\n" + paint, "vmath needs op", "graph.nodes[1].op", 5},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: uv, levels: [0, 1]}\n" + paint, "is a vector", "graph.nodes[0].node", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: fbm, space: world}\n" + paint, "space applies to position and normal", "graph.nodes[0].space", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: noise3d, period: 4}\n" + paint, "period applies to the 2D patterns", "graph.nodes[0].period", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: noise3d, frequency: 0}\n" + paint, "frequency must be positive", "graph.nodes[0].frequency", 4},
		{"version: 1\ngraph:\n  nodes:\n    - {name: n, node: noise3d}\n    - {name: a, node: slope, of: [n]}\n" + paint, "derives a map over the flat tile", "graph.nodes[1].node", 5},
		{"version: 1\nocclusion: 0.5\ngraph:\n  nodes:\n    - {name: a, node: noise3d}\n" + paint, "occlusion darkens", "occlusion", 0},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: fbm}\n", "paints nothing", "graph", 0},
		{"version: 1\nlayers:\n  - {pattern: fbm}\ngraph:\n  nodes:\n    - {name: a, node: fbm}\n" + paint, "layers or a graph", "graph", 0},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: fbm}\n  height: b\n", "names no node", "graph.height", 0},
		{"version: 1\ngraph:\n  nodes:\n    - {name: a, node: fbm}\n  paint:\n    - {field: a, mask: a}\n", "paints no channel", "graph.paint[0].field", 6},
	}
	for _, tc := range cases {
		st, ds := ParseTexture("bad.texture.yaml", []byte(tc.src))
		if st != nil || len(ds) == 0 {
			t.Errorf("%q: expected an error containing %q, got none", tc.src, tc.want)
			continue
		}
		found := false
		for _, d := range ds {
			if strings.Contains(d.Message, tc.want) && d.Field == tc.field && (tc.line == 0 || d.Line == tc.line) {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: diagnostics %v have no %q at %s line %d", tc.src, ds, tc.want, tc.field, tc.line)
		}
	}
}

// TestTextureGraphLowering checks nodes lower in dependency order, keeping their listed order where they are free to, then the paint steps in order and the height last.
func TestTextureGraphLowering(t *testing.T) {
	st, ds := ParseTexture("g.texture.yaml", []byte(`version: 1
graph:
  nodes:
    - {name: c, node: sum, of: [a, b]}
    - {name: b, node: noise}
    - {name: d, node: fbm}
    - {name: a, node: sum, of: [d]}
    - {name: p, node: position}
  paint:
    - {field: d, color: '#ffffff'}
    - {field: c, color: '#000000'}
  height: a
`))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	var got []string
	for i := range st.Layers {
		l := &st.Layers[i]
		name := l.Name()
		if l.Kind == PatField {
			name = "paint:" + st.Layers[l.Of[0]].Name()
			if l.Height != 0 {
				name = "height:" + st.Layers[l.Of[0]].Name()
			}
		}
		got = append(got, name)
	}
	if want := "b d a c p paint:d paint:c height:a"; strings.Join(got, " ") != want {
		t.Errorf("lowered %v, want %s", got, want)
	}
	if !st.Graph || st.Spatial {
		t.Errorf("Graph %v, Spatial %v; want a flat graph, as nothing reads its position node", st.Graph, st.Spatial)
	}
}
