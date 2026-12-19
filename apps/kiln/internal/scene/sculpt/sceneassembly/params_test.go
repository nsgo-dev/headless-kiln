package sceneassembly

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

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
		if reflect.PointerTo(rt).Implements(scenesculpt.YamlUnmarshalerType) {
			if _, ok := sceneparams.ExprOpaque[rt]; !ok {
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
	visit(reflect.TypeFor[scenesculpt.SculptDoc]())
	visit(reflect.TypeFor[AssemblyDoc]())
}
