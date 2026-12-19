package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/faceart"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
)

// testGLB is a GLB of doc with an empty binary chunk.
func testGLB(t *testing.T, doc map[string]any) []byte {
	t.Helper()
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var b bytes.Buffer
	b.WriteString("glTF")
	binary.Write(&b, binary.LittleEndian, uint32(2))
	binary.Write(&b, binary.LittleEndian, uint32(20+len(js)))
	binary.Write(&b, binary.LittleEndian, uint32(len(js)))
	b.WriteString("JSON")
	b.Write(js)
	return b.Bytes()
}

func TestScoreEditsGLB(t *testing.T) {
	glb := testGLB(t, map[string]any{
		"meshes":    []any{map[string]any{"extras": map[string]any{"targetNames": []any{"blink", "aa"}}}},
		"nodes":     []any{map[string]any{"mesh": 0}},
		"materials": []any{map[string]any{"name": "FacePartsIris", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []any{1, 1, 1, 1}}}},
	})
	out, err := editGLB(glb, func(doc map[string]any) error {
		if err := setWeights(doc, map[string]float64{"blink": 1}); err != nil {
			return err
		}
		return blacken(doc, []string{"FacePartsIris"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if int(binary.LittleEndian.Uint32(out[8:12])) != len(out) {
		t.Fatal("the edited GLB's length is wrong")
	}
	doc, err := glbDoc(out)
	if err != nil {
		t.Fatal(err)
	}
	w := listOf(doc["nodes"])[0]["weights"].([]any)
	if w[0].(float64) != 1 || w[1].(float64) != 0 {
		t.Errorf("node weights = %v, want blink alone", w)
	}
	f := listOf(doc["materials"])[0]["pbrMetallicRoughness"].(map[string]any)["baseColorFactor"].([]any)
	if f[0].(float64) != 0 {
		t.Errorf("the iris's factor = %v, want black", f)
	}
	if _, err := editGLB(glb, func(doc map[string]any) error { return setWeights(doc, map[string]float64{"smile": 1}) }); err == nil {
		t.Error("a shape the model lacks was set")
	}
}

// TestScoreFinestLevel draws only the finest level of a model exported with levels of detail: the coarser levels' nodes lose their meshes, skins and weights, the finest keeps them.
func TestScoreFinestLevel(t *testing.T) {
	doc := map[string]any{"nodes": []any{
		map[string]any{"name": "node_0", "mesh": 0, "skin": 0},
		map[string]any{"name": "node_0_LOD1", "mesh": 1, "skin": 0, "weights": []any{0}},
		map[string]any{"name": "FaceDecals_LOD2", "mesh": 2},
		map[string]any{"name": "FaceDecals", "mesh": 3},
	}}
	finestLevel(doc)
	for i, n := range listOf(doc["nodes"]) {
		_, hasMesh := n["mesh"]
		_, hasSkin := n["skin"]
		_, hasWeights := n["weights"]
		if coarse := i == 1 || i == 2; hasMesh == coarse || (coarse && (hasSkin || hasWeights)) {
			t.Errorf("node %s: mesh %v, skin %v, weights %v", n["name"], hasMesh, hasSkin, hasWeights)
		}
	}
}

func TestScorePresetsBound(t *testing.T) {
	targets := map[string]bool{}
	for _, n := range scenelod.VRMPresetExpressions {
		targets[n] = true
	}
	if ps := presetsBound(targets, nil); !ps.Pass || ps.Bound != len(scenelod.VRMPresetExpressions) {
		t.Errorf("all shapes: %+v", ps)
	}
	preset := map[string]any{}
	for _, n := range scenelod.VRMPresetExpressions[1:] {
		preset[n] = map[string]any{"morphTargetBinds": []any{map[string]any{"node": 0, "index": 0, "weight": 1}}}
	}
	vrm := testGLB(t, map[string]any{"extensions": map[string]any{"VRMC_vrm": map[string]any{"expressions": map[string]any{"preset": preset}}}})
	ps := presetsBound(nil, vrm)
	if ps.Pass || ps.Bound != len(scenelod.VRMPresetExpressions)-1 || len(ps.Missing) != 1 || ps.Missing[0] != scenelod.VRMPresetExpressions[0] {
		t.Errorf("one preset unbound: %+v", ps)
	}
}

// An iris drawn with a hard edge has more edge energy than the same iris blurred, and closeIris finds it.
func TestScoreIrisEdge(t *testing.T) {
	draw := func(soft float64) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 120, 120))
		for y := range 120 {
			for x := range 120 {
				d := math.Hypot((float64(x)+0.5-60)/30, (float64(y)+0.5-62)/33)
				a := 1.0
				if soft > 0 {
					a = min(max((1-d)/soft+0.5, 0), 1)
				} else if d > 1 {
					a = 0
				}
				white := [3]float64{250, 248, 245}
				blue := [3]float64{40, 80, 200}
				var c [3]uint8
				for i := range 3 {
					c[i] = uint8(white[i] + (blue[i]-white[i])*a)
				}
				img.Set(x, y, color.RGBA{c[0], c[1], c[2], 255})
			}
		}
		return img
	}
	sharp, soft := draw(0), draw(0.3)
	ir, ok := closeIris(sharp, image.Rect(10, 10, 110, 110), 1.1)
	if !ok || math.Abs(ir.C.X-60) > 1.5 || math.Abs(ir.RX-30) > 1.5 {
		t.Fatalf("closeIris = %+v, %v; want about (60, 62) radius 30", ir, ok)
	}
	e := faceart.Ellipse{C: faceart.Pt{X: 60, Y: 62}, RX: 30, RY: 33}
	if es, eb := ringEnergy(sharp, e), ringEnergy(soft, e); es <= 2*eb {
		t.Errorf("sharp edge energy %.4f, soft %.4f; want the sharp well above", es, eb)
	}
}
