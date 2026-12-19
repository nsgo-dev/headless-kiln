package sceneassembly

import (
	"strings"
	"testing"
)

func TestParseAssemblyShapes(t *testing.T) {
	src := `version: 1
parts:
  - id: head
    model: head.glb
    shapes:
      - preset: arkit
      - preset: arkit
      - name: jawOpen
        regions: [{center: [0, 0, 0], radius: 0.1, move: [0, 1, 0]}]
      - name: dent
        regions: [{center: [0, 0, 0], radius: 0, move: [0, 1, 0]}]
      - name: empty
      - preset: blink
        name: x
`
	_, ds := ParseAssembly("a.assembly.yaml", []byte(src))
	var msgs []string
	for _, d := range ds {
		msgs = append(msgs, d.Message)
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{`preset "arkit" is given twice`, `"jawOpen" is also a name the arkit preset adds`, "regions[0].radius must be positive", "shapes[4].regions must list at least one region", "set preset, or name and regions, not both"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
}
