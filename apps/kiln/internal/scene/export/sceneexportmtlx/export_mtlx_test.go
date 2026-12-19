package sceneexportmtlx

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestMtlxDefsMatchLibrary compares mtlxDefs with the MaterialX data libraries in $MATERIALX_LIBRARIES (the libraries directory of a MaterialX 1.39 install), when it is set.
func TestMtlxDefsMatchLibrary(t *testing.T) {
	dir := os.Getenv("MATERIALX_LIBRARIES")
	if dir == "" {
		t.Skip("MATERIALX_LIBRARIES is not set")
	}
	lib := map[string]MtlxElem{}
	for _, f := range []string{"stdlib/stdlib_defs.mtlx", "pbrlib/pbrlib_defs.mtlx", "bxdf/open_pbr_surface.mtlx", "bxdf/standard_surface.mtlx"} {
		data, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		var root MtlxElem
		if err := xml.Unmarshal(data, &root); err != nil {
			t.Fatal(err)
		}
		for _, k := range root.Kids {
			if k.XMLName.Local == "nodedef" {
				name, _ := k.Attr("name")
				lib[name] = k
			}
		}
	}
	for name, def := range MtlxDefs {
		nd, ok := lib[name]
		if !ok {
			t.Errorf("%s is not in the library", name)
			continue
		}
		if node, _ := nd.Attr("node"); node != def.Node {
			t.Errorf("%s: node %s, want %s", name, node, def.Node)
		}
		// A definition that inherits another takes its ports, overriding those it declares again.
		var ins []mtlxPort
		var out string
		chain := []MtlxElem{nd}
		for parent, ok := nd.Attr("inherit"); ok; {
			p := lib[parent]
			chain = append([]MtlxElem{p}, chain...)
			parent, ok = p.Attr("inherit")
		}
		for _, d := range chain {
			for _, p := range d.Kids {
				pn, _ := p.Attr("name")
				pt, _ := p.Attr("type")
				switch p.XMLName.Local {
				case "input":
					if i := slices.IndexFunc(ins, func(q mtlxPort) bool { return q.name == pn }); i >= 0 {
						ins[i].typ = pt
					} else {
						ins = append(ins, mtlxPort{pn, pt})
					}
				case "output":
					out = pt
				}
			}
		}
		if out != def.Out || !slices.Equal(ins, def.ins) {
			t.Errorf("%s: library declares %v -> %s, mtlxDefs %v -> %s", name, ins, out, def.ins, def.Out)
		}
	}
}
