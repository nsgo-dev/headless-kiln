package scene

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

const paramsSculpt = `version: 1
seed: 4
params:
  w: 0.2
  h: w * 2
  r: rand(0.05, 0.1)
primitives:
  - {name: body, shape: box, pos: [0, h / 2, 0], size: [w, h, w]}
  - name: knob
    shape: sphere
    pos: ['jitter(0, 0.01)', h, 0]
    radius: r
  - {name: rail, shape: tube, points: [{pos: [0, 0, 0]}, {pos: [w, 0, 0]}], radius: [[0, r], [1, r / 2]]}
`

func parseVars(t *testing.T, src string, v Vars) (*SculptDoc, []diag.Diagnostic) {
	t.Helper()
	return ParseSculptVars("t.sculpt.yaml", []byte(src), v)
}

func TestSculptParamsAndExpressions(t *testing.T) {
	doc, ds := parseVars(t, paramsSculpt, Vars{})
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	if doc.Seed != 4 || doc.Params["w"] != 0.2 || doc.Params["h"] != 0.4 {
		t.Fatalf("seed %d params %v", doc.Seed, doc.Params)
	}
	r := doc.Params["r"]
	if r < 0.05 || r >= 0.1 {
		t.Fatalf("r = %v, want rand(0.05, 0.1)", r)
	}
	if p := doc.Primitives[0]; p.Pos != [3]float64{0, 0.2, 0} || p.Size != [3]float64{0.2, 0.4, 0.2} {
		t.Errorf("body pos %v size %v", p.Pos, p.Size)
	}
	if k := doc.Primitives[1]; k.Radius != r || k.Pos[1] != 0.4 || k.Pos[0] == 0 || k.Pos[0] < -0.01 || k.Pos[0] > 0.01 {
		t.Errorf("knob pos %v radius %v", k.Pos, k.Radius)
	}
	if keys := doc.Primitives[2].RadiusIn.Keys; len(keys) != 2 || keys[0][1] != r || keys[1][1] != r/2 {
		t.Errorf("rail radius keys %v, want r then r/2", keys)
	}

	seed := int64(5)
	other, ds := parseVars(t, paramsSculpt, Vars{Params: map[string]float64{"w": 0.3}, Seed: &seed})
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	if other.Seed != 5 || other.Params["h"] != 0.6 || other.Params["r"] == r {
		t.Errorf("with w=0.3 and seed 5: seed %d params %v", other.Seed, other.Params)
	}
}

// TestSculptRandKeysAreStable checks a rand call keeps its value when lines before it change, since it is keyed by its field with list items named by their name.
func TestSculptRandKeysAreStable(t *testing.T) {
	base := "version: 1\nprimitives:\n  - {name: a, shape: sphere, radius: 0.1}\n  - {name: b, shape: sphere, radius: 'rand(0.1, 0.2)'}\n"
	moved := "version: 1\nprimitives:\n  - {name: z, shape: sphere, radius: 0.3, pos: [1, 0, 0]}\n  - {name: a, shape: sphere, radius: 0.1}\n  - {name: b, shape: sphere, radius: 'rand(0.1, 0.2)'}\n"
	d1, ds1 := parseVars(t, base, Vars{})
	d2, ds2 := parseVars(t, moved, Vars{})
	if len(ds1)+len(ds2) > 0 {
		t.Fatal(ds1, ds2)
	}
	if d1.Primitives[1].Radius != d2.Primitives[2].Radius {
		t.Errorf("b's rand moved from %v to %v when a primitive was inserted before it", d1.Primitives[1].Radius, d2.Primitives[2].Radius)
	}
}

func TestSculptParamErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		v         Vars
		field     string
		line      int
		msg       string
	}{
		{"unknown override", "version: 1\nparams: {w: 1}\nprimitives: [{shape: sphere, radius: w}]\n", Vars{Params: map[string]float64{"x": 2}}, "", 0, `-param: unknown param "x"`},
		{"part override", "version: 1\nparams: {w: 1}\nprimitives: [{shape: sphere, radius: w}]\n", Vars{Params: map[string]float64{"x": 2}, File: "a.assembly.yaml", Field: "parts[1].params"}, "parts[1].params.x", 0, `unknown param "x"`},
		{"later param", "version: 1\nparams: {a: b, b: 1}\nprimitives: [{shape: sphere, radius: 1}]\n", Vars{}, "params.a", 2, `unknown parameter "b"`},
		{"bad name", "version: 1\nparams: {seed: 1}\nprimitives: [{shape: sphere, radius: 1}]\n", Vars{}, "params.seed", 2, "not seed"},
		{"fraction for an integer", "version: 1\nparams: {n: 2.5}\nresolution: n + 20\nprimitives: [{shape: sphere, radius: 1}]\n", Vars{}, "resolution", 3, "not a whole number"},
		{"bad expression", "version: 1\nprimitives:\n  - {shape: sphere, radius: 'sqrt(-1)'}\n", Vars{}, "primitives[0].radius", 3, "sqrt of negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ds := parseVars(t, tc.src, tc.v)
			if len(ds) != 1 || !strings.Contains(ds[0].Message, tc.msg) || ds[0].Field != tc.field || ds[0].Line != tc.line {
				t.Fatalf("diagnostics %+v, want one at %s line %d saying %q", ds, tc.field, tc.line, tc.msg)
			}
		})
	}
}

func TestAssemblyParamsAndSeed(t *testing.T) {
	src := "version: 1\nseed: 3\nparams: {gap: 0.1}\nmaterials:\n  m: {preset: wood, seed: seed + 1}\nparts:\n  - {id: a, sculpt: a.sculpt.yaml, params: {w: gap * 2}}\n  - {id: b, sculpt: a.sculpt.yaml, pos: [gap, 0, 0], material: m}\n"
	doc, ds := ParseAssembly("t.assembly.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	if doc.Seed == nil || *doc.Seed != 3 || doc.Materials["m"].Seed != 4 || doc.Parts[0].Params["w"] != 0.2 || doc.Parts[1].Pos[0] != 0.1 {
		t.Fatalf("seed %v material seed %d part params %v pos %v", doc.Seed, doc.Materials["m"].Seed, doc.Parts[0].Params, doc.Parts[1].Pos)
	}
}

// TestExprOpaqueTypes holds exprOpaque to the self-decoding types sculpt and assembly files reach, so a new one that holds numbers is not silently left out of expressions.
func TestExprOpaqueTypes(t *testing.T) {
	seen := map[reflect.Type]bool{}
	var visit func(t reflect.Type)
	visit = func(rt reflect.Type) {
		for rt.Kind() == reflect.Pointer || rt.Kind() == reflect.Slice || rt.Kind() == reflect.Array || rt.Kind() == reflect.Map {
			rt = rt.Elem()
		}
		if seen[rt] {
			return
		}
		seen[rt] = true
		if reflect.PointerTo(rt).Implements(yamlUnmarshalerType) {
			if _, ok := exprOpaque[rt]; !ok {
				t.Errorf("%s decodes itself but is not in exprOpaque", rt)
			}
			return
		}
		if rt.Kind() == reflect.Struct {
			for i := range rt.NumField() {
				if f := rt.Field(i); f.IsExported() && f.Tag.Get("yaml") != "-" {
					visit(f.Type)
				}
			}
		}
	}
	visit(reflect.TypeFor[SculptDoc]())
	visit(reflect.TypeFor[AssemblyDoc]())
}
