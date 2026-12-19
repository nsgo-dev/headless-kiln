package cadcompile

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// TestCADSpecPrimitiveDefaults builds each primitive with no parameters and again with every numeric default the description gives written out: both meshes must match, so the defaults kiln spec prints are the ones the compiler uses.
func TestCADSpecPrimitiveDefaults(t *testing.T) {
	required := map[string]string{
		"extrude2d": "profile: [[0, 0], [1, 0], [1, 1], [0, 1]]",
		"revolve":   "profile: [[0, 0], [1, 0], [1, 1], [0, 1]]",
		"loft":      "sections: [[[0, 0, 0], [1, 0, 0], [1, 0, 1], [0, 0, 1]], [[0, 1, 0], [1, 1, 0], [1, 1, 1], [0, 1, 1]]]",
		"sweep":     "profile: [[0, 0], [0.1, 0], [0.1, 0.1], [0, 0.1]]\n    path: [[0, 0, 0], [0, 1, 0]]",
		"text":      "text: Hi",
		"mesh":      "file: block.stl",
	}
	build := func(name, extra string) *CompiledAssembly {
		t.Helper()
		src := "version: 1\nparts:\n  - name: p\n    primitive: " + name + "\n"
		if r := required[name]; r != "" {
			src += "    " + r + "\n"
		}
		src += extra
		doc, ds := cadcore.Parse("t.cad.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatalf("%s: %v\n%s", name, ds, src)
		}
		asm, ds := CompileWith(doc, CompileOptions{LoadMesh: meshTestLoader})
		if len(ds) > 0 || asm == nil {
			t.Fatalf("%s: %v\n%s", name, ds, src)
		}
		return asm
	}
	for _, v := range cadcore.CadPartObj.Variants {
		var extra strings.Builder
		n := 0
		for _, p := range v.Params {
			if strings.Contains(p.Name, "|") || p.Doc == "or:" {
				continue
			}
			if _, err := strconv.ParseFloat(p.Default, 64); err != nil && p.Default != "false" && p.Default != "true" {
				continue
			}
			fmt.Fprintf(&extra, "    %s: %s\n", p.Name, p.Default)
			n++
		}
		if n == 0 {
			continue
		}
		a, b := build(v.Name, ""), build(v.Name, extra.String())
		if !slices.Equal(a.Parts[0].Mesh.Verts, b.Parts[0].Mesh.Verts) || len(a.Parts[0].Mesh.Faces) != len(b.Parts[0].Mesh.Faces) {
			t.Errorf("%s: writing out the defaults\n%schanges the mesh", v.Name, extra.String())
		}
	}
}
