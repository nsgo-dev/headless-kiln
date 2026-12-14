package cad

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec/formspectest"
)

// TestCADSpecMatchesParser holds the format description to the parser and compiler: every key a parse function switches on is a key of its object and the reverse, and every primitive, op, face name and expression function the code accepts is one the description names. A key, primitive or op added to the code without the description fails here.
func TestCADSpecMatchesParser(t *testing.T) {
	keyed := []struct {
		fn  string
		obj *formspec.Object
	}{
		{"Parse", cadDocObj}, {"parseMaterialBody", cadMaterialObj}, {"parseTemplateBody", cadTemplateObj}, {"parsePart", cadPartObj},
		{"parseOn", cadOnObj}, {"parseSheen", cadSheenObj}, {"parseSubsurface", cadSubsurfaceObj}, {"parseAlign", cadAlignObj}, {"parseAxisAlign", cadAxisAlignObj}, {"parsePattern", cadPatternObj}, {"parseCurve", cadCurveObj},
		{"parseOp", cadOpObj}, {"parseRegion", cadRegionObj}, {"parseEdgeSelector", cadEdgeSelObj}, {"parseFaceSelector", cadFaceSelObj},
		{"parseProfileEntry", cadSegObj}, {"parseProfileShape", cadShapeObj},
	}
	for _, k := range keyed {
		got, err := formspectest.SwitchCases("parse.go", k.fn, "key")
		if err != nil {
			t.Fatal(err)
		}
		if want := formspectest.Sorted(k.obj.Keys()); !slices.Equal(got, want) {
			t.Errorf("%s switches on keys %v, but %s declares %v", k.fn, got, k.obj.Name, want)
		}
	}
	enums := []struct {
		file, fn, tag string
		want          []string
	}{
		{"compile.go", "buildPrimitive", "kind", cadPartObj.VariantNames()},
		{"parse.go", "parseOp", "op.Op", cadOpObj.VariantNames()},
		{"compile.go", "applyOps", "op.Op", cadOpObj.VariantNames()},
		{"compile.go", "applyOn", "strings.ToLower(strings.TrimSpace(on.Face))", faceNames},
		{"../expr/expr.go", "parseFuncCall", "name", exprFuncs},
		{"compile.go", "applyPattern", "pat.Kind", patternKinds},
	}
	for _, e := range enums {
		got, err := formspectest.SwitchCases(e.file, e.fn, e.tag)
		if err != nil {
			t.Fatal(err)
		}
		if want := formspectest.Sorted(e.want); !slices.Equal(got, want) {
			t.Errorf("%s switch %s accepts %v, but the description names %v", e.fn, e.tag, got, want)
		}
	}
	consts, err := formspectest.SwitchCases("../expr/expr.go", "parsePrimary", "ident")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range exprConsts {
		if !slices.Contains(consts, c) {
			t.Errorf("expression constant %q is not parsed", c)
		}
	}
	if errs := formspectest.CheckFormat(cadFormat); len(errs) > 0 {
		t.Error(strings.Join(errs, "\n"))
	}
}

// TestCADSpecRequiredOpKeys parses each op with its required keys, then without each of them in turn: the first parses cleanly and each of the others is refused, so the ! marks match the parser.
func TestCADSpecRequiredOpKeys(t *testing.T) {
	sample := map[string]string{"width": "0.1", "thickness": "0.1", "amount": "0.1", "distance": "0.1", "angle": "0.1", "factor": "0.5"}
	for _, v := range cadOpObj.Variants {
		var req []string
		for _, p := range v.Params {
			if p.Required {
				req = append(req, strings.Split(p.Name, "|")[0])
			}
		}
		doc := func(keys []string) string {
			var b strings.Builder
			fmt.Fprintf(&b, "version: 1\nparts:\n  - primitive: box\n    ops:\n      - op: %s\n", v.Name)
			for _, k := range keys {
				fmt.Fprintf(&b, "        %s: %s\n", k, sample[k])
			}
			if slices.Contains([]string{"union", "subtract", "intersect"}, v.Name) {
				b.WriteString("        part: {primitive: sphere}\n")
			}
			return b.String()
		}
		if _, ds := Parse("t.cad.yaml", []byte(doc(req))); len(ds) > 0 {
			t.Errorf("%s with %v: %v", v.Name, req, ds)
		}
		for i, k := range req {
			rest := slices.Delete(slices.Clone(req), i, i+1)
			if _, ds := Parse("t.cad.yaml", []byte(doc(rest))); len(ds) == 0 {
				t.Errorf("%s without its required %s parses", v.Name, k)
			}
		}
	}
}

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
		doc, ds := Parse("t.cad.yaml", []byte(src))
		if len(ds) > 0 {
			t.Fatalf("%s: %v\n%s", name, ds, src)
		}
		asm, ds := CompileWith(doc, CompileOptions{LoadMesh: meshTestLoader})
		if len(ds) > 0 || asm == nil {
			t.Fatalf("%s: %v\n%s", name, ds, src)
		}
		return asm
	}
	for _, v := range cadPartObj.Variants {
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

// TestUnknownPartKeyFix holds a misspelt part key to the key it likely means, on its line and column.
func TestUnknownPartKeyFix(t *testing.T) {
	src := "version: 1\nparts:\n  - name: a\n    primitive: box\n    width: 1\n    heigth: 1\n    depth: 1\n"
	_, ds := Parse("a.cad.yaml", []byte(src))
	if len(ds) == 0 || ds[0].Line != 6 || ds[0].Column != 5 || ds[0].Message != `unknown part key "heigth"` || ds[0].Fix != `did you mean "height"?` || ds[0].Field != "parts[0].heigth" {
		t.Fatalf("got %v", ds)
	}
}
