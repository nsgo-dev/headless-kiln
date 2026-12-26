package sceneexportmtlx

import (
	"encoding/xml"
	"math"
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

// TestMtlxPlacement places a map as its glTF transform does: place2d divides by its scale, turns clockwise by its degrees and takes its offset away.
func TestMtlxPlacement(t *testing.T) {
	tex := &MtlxTexture{TexCoord: 1, Scale: [2]float64{2, 4}, Offset: [2]float64{0.25, -0.5}, Rotation: math.Pi / 6}
	b := mtlxBuilder{used: map[string]bool{}, cache: map[string]string{}}
	name := b.uv(tex)
	i := slices.IndexFunc(b.g.Nodes, func(n MtlxNode) bool { return n.Name == name && n.Def == "ND_place2d_vector2" })
	if i < 0 {
		t.Fatalf("no place2d in %+v", b.g.Nodes)
	}
	in := map[string][]float64{}
	for _, p := range b.g.Nodes[i].Ins {
		if MtlxPortType(b.g.Nodes[i].Def, p.Name) == "" {
			t.Errorf("place2d has no input %s", p.Name)
		}
		in[p.Name] = p.nums
	}
	if len(in["scale"]) != 2 || len(in["rotate"]) != 1 || len(in["offset"]) != 2 {
		t.Fatalf("place2d inputs %+v", b.g.Nodes[i].Ins)
	}
	for _, uv := range [][2]float64{{0, 0}, {1, 0}, {0.3, 0.8}} {
		sin, cos := math.Sincos(tex.Rotation)
		x, y := uv[0]*tex.Scale[0], uv[1]*tex.Scale[1]
		wantU, wantV := cos*x+sin*y+tex.Offset[0], 1-(-sin*x+cos*y+tex.Offset[1])
		x, y = uv[0]/in["scale"][0], (1-uv[1])/in["scale"][1]
		sin, cos = math.Sincos(-in["rotate"][0] * math.Pi / 180)
		gotU, gotV := cos*x-sin*y-in["offset"][0], sin*x+cos*y-in["offset"][1]
		if math.Abs(gotU-wantU) > 1e-9 || math.Abs(gotV-wantV) > 1e-9 {
			t.Errorf("%v goes to %v, %v, want %v, %v", uv, gotU, gotV, wantU, wantV)
		}
	}
}
