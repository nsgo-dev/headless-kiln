package sceneface

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// mcTestSide is the vertex grid side of mcFaceGLB; its 400 vertices need 16-bit sparse indices.
const mcTestSide = 20

// mcFaceGLB writes a face-like 20 by 20 vertex grid 0.2 m across with a jawOpen target moving the lower quarter with normal deltas, a puff target moving every vertex, a noise target moving none beyond 1e-6 m, and a clip keying the three weights.
func mcFaceGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var views, accs []map[string]any
	add := func(vals []float32, ct int, typ string, count int, extra map[string]any) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		start := len(bin)
		for _, v := range vals {
			if ct == 5123 {
				bin = binary.LittleEndian.AppendUint16(bin, uint16(v))
			} else {
				bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
			}
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": start, "byteLength": len(bin) - start})
		a := map[string]any{"bufferView": len(views) - 1, "componentType": ct, "count": count, "type": typ}
		for k, v := range extra {
			a[k] = v
		}
		accs = append(accs, a)
		return len(accs) - 1
	}
	n := mcTestSide * mcTestSide
	var pos, nrm, jaw, jawN, puff, noise, zero []float32
	for j := range mcTestSide {
		for i := range mcTestSide {
			x := -0.1 + 0.2*float64(i)/float64(mcTestSide-1)
			y := -0.1 + 0.2*float64(j)/float64(mcTestSide-1)
			pos = append(pos, float32(x), float32(y), 0)
			nrm = append(nrm, 0, 0, 1)
			open := 0.0
			if y < -0.05 {
				open = (-0.05 - y) / 0.05
			}
			jaw = append(jaw, 0, float32(-0.02*open), float32(0.004*open*x/0.1))
			jawN = append(jawN, 0, float32(-0.3*open), 0)
			puff = append(puff, 0, 0, float32(0.003+0.01*(x+0.1)))
			noise = append(noise, 1e-6, 0, 0)
			zero = append(zero, 0, 0, 0)
		}
	}
	var idx []float32
	for j := range mcTestSide - 1 {
		for i := range mcTestSide - 1 {
			a := float32(j*mcTestSide + i)
			idx = append(idx, a, a+1, a+mcTestSide, a+1, a+mcTestSide+1, a+mcTestSide)
		}
	}
	bounds := func(v []float32) map[string]any {
		lo := []float32{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}
		hi := []float32{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
		for i, f := range v {
			lo[i%3], hi[i%3] = min(lo[i%3], f), max(hi[i%3], f)
		}
		return map[string]any{"min": lo, "max": hi}
	}
	p := add(pos, 5126, "VEC3", n, bounds(pos))
	nm := add(nrm, 5126, "VEC3", n, nil)
	ix := add(idx, 5123, "SCALAR", len(idx), nil)
	targets := []any{
		map[string]int{"POSITION": add(jaw, 5126, "VEC3", n, bounds(jaw)), "NORMAL": add(jawN, 5126, "VEC3", n, nil)},
		map[string]int{"POSITION": add(puff, 5126, "VEC3", n, bounds(puff)), "NORMAL": add(zero, 5126, "VEC3", n, nil)},
		map[string]int{"POSITION": add(noise, 5126, "VEC3", n, bounds(noise))},
	}
	times := add([]float32{0, 0.5, 1}, 5126, "SCALAR", 3, map[string]any{"min": []float32{0}, "max": []float32{1}})
	weights := add([]float32{0, 0, 0, 1, 0.5, 0.25, 0, 1, 0}, 5126, "SCALAR", 9, nil)
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "face", "mesh": 0}},
		"meshes": []any{map[string]any{
			"name":       "face",
			"weights":    []float32{0, 0, 0},
			"extras":     map[string]any{"targetNames": []string{"jawOpen", "puff", "noise"}},
			"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": p, "NORMAL": nm}, "indices": ix, "targets": targets}},
		}},
		"animations": []any{map[string]any{
			"name":     "talk",
			"samplers": []any{map[string]any{"input": times, "output": weights, "interpolation": "LINEAR"}},
			"channels": []any{map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "weights"}}},
		}},
		"accessors":   accs,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(js, bin)
}

// mcAccessorJSON returns the JSON document of glb and its accessors.
func mcAccessorJSON(t *testing.T, glb []byte) (map[string]any, []any) {
	t.Helper()
	jLen := binary.LittleEndian.Uint32(glb[12:16])
	var doc map[string]any
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	accs, _ := doc["accessors"].([]any)
	return doc, accs
}

// mcLongest is the longest difference between two delta lists, nil reading as zeros.
func mcLongest(t *testing.T, a, b []math3d.Vec3) float64 {
	t.Helper()
	if len(a) == 0 {
		a = make([]math3d.Vec3, len(b))
	}
	if len(b) == 0 {
		b = make([]math3d.Vec3, len(a))
	}
	if len(a) != len(b) {
		t.Fatalf("delta counts %d and %d", len(a), len(b))
	}
	worst := 0.0
	for i := range a {
		worst = max(worst, float64(a[i].Sub(b[i]).Len()))
	}
	return worst
}

// mcSamplerBytes returns the raw bytes of the input and output accessors of every animation sampler of glb.
func mcSamplerBytes(t *testing.T, glb []byte) [][]byte {
	t.Helper()
	doc, accs := mcAccessorJSON(t, glb)
	jLen := binary.LittleEndian.Uint32(glb[12:16])
	bin := glb[20+jLen+8:]
	views, _ := doc["bufferViews"].([]any)
	var out [][]byte
	for _, an := range doc["animations"].([]any) {
		for _, s := range an.(map[string]any)["samplers"].([]any) {
			for _, k := range []string{"input", "output"} {
				a := accs[int(s.(map[string]any)[k].(float64))].(map[string]any)
				v := views[int(a["bufferView"].(float64))].(map[string]any)
				off, _ := v["byteOffset"].(float64)
				out = append(out, bin[int(off):int(off)+int(v["byteLength"].(float64))])
			}
		}
	}
	return out
}

func TestCompressMorphTargetsGLBSparse(t *testing.T) {
	in := mcFaceGLB(t)
	opts := scenecore2.MorphCompressOptions{PositionTolerance: scenecore2.DefaultMorphPositionTolerance, NormalTolerance: scenecore2.DefaultMorphNormalTolerance}
	out, rep, err := scenecore8.CompressMorphTargetsGLB(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := scenecore8.CompressMorphTargetsGLB(in, opts)
	if err != nil || !bytes.Equal(out, again) {
		t.Fatalf("two runs differ (%v)", err)
	}
	src, err := gltf.Load(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the compressed file: %v", err)
	}
	sp, gp := src.Meshes[0].Primitives[0], got.Meshes[0].Primitives[0]

	// The expected moved counts come from the source deltas.
	var want [3]int
	for ti := range 3 {
		for v, d := range sp.Targets[ti].Positions {
			moves := float64(d.Len()) > opts.PositionTolerance
			if ti == 0 && float64(sp.Targets[0].Normals[v].Len()) > opts.NormalTolerance {
				moves = true
			}
			if moves {
				want[ti]++
			}
		}
	}
	if want[0] == 0 || want[0] >= mcTestSide*mcTestSide || want[1] != mcTestSide*mcTestSide || want[2] != 0 {
		t.Fatalf("fixture moves %v", want)
	}
	if len(rep.Targets) != 3 || rep.Targets[0].Name != "jawOpen" || rep.Targets[2].Name != "noise" {
		t.Fatalf("report targets %+v", rep.Targets)
	}
	_, accs := mcAccessorJSON(t, out)
	for ti, tc := range rep.Targets {
		if tc.Moved != want[ti] || tc.Vertices != mcTestSide*mcTestSide {
			t.Errorf("%s moved %d of %d, want %d", tc.Name, tc.Moved, tc.Vertices, want[ti])
		}
		if tc.BytesAfter >= tc.BytesBefore {
			t.Errorf("%s: %d bytes after, %d before", tc.Name, tc.BytesAfter, tc.BytesBefore)
		}
		for _, ac := range tc.Attributes {
			tol := opts.PositionTolerance
			if ac.Semantic != "POSITION" {
				tol = opts.NormalTolerance
			}
			if ac.Type != scenecore2.MorphDeltaFloat || ac.MaxError > tol {
				t.Errorf("%s %s: %+v", tc.Name, ac.Semantic, ac)
			}
		}
	}
	// The sparse count in the file is the kept count; nothing kept leaves no data at all.
	targets := mcRawTargets(t, out)
	for ti, tc := range rep.Targets {
		for _, ac := range tc.Attributes {
			a := accs[targets[ti][ac.Semantic]].(map[string]any)
			_, dense := a["bufferView"]
			sparse, _ := a["sparse"].(map[string]any)
			switch {
			case dense != ac.Dense || dense && sparse != nil:
				t.Errorf("%s %s: dense %v, report %+v", tc.Name, ac.Semantic, dense, ac)
			case dense:
			case ac.Kept == 0 && sparse != nil:
				t.Errorf("%s %s: empty delta written as sparse %v", tc.Name, ac.Semantic, sparse)
			case ac.Kept > 0 && (sparse == nil || int(sparse["count"].(float64)) != ac.Kept):
				t.Errorf("%s %s: sparse %v, want count %d", tc.Name, ac.Semantic, sparse, ac.Kept)
			}
			if ac.Semantic == "POSITION" && (a["min"] == nil || a["max"] == nil) {
				t.Errorf("%s POSITION lost its bounds", tc.Name)
			}
		}
	}
	// puff moves every vertex, which is smaller dense than sparse.
	if !rep.Targets[1].Attributes[0].Dense || rep.Targets[0].Attributes[0].Dense {
		t.Errorf("dense choice %+v", rep.Targets)
	}
	if k := rep.Targets[0].Attributes[0].Kept; k != want[0] {
		t.Errorf("jawOpen POSITION kept %d, want %d", k, want[0])
	}
	if rep.BytesAfter >= rep.BytesBefore {
		t.Errorf("file grew from %d to %d bytes", rep.BytesBefore, rep.BytesAfter)
	}
	for ti := range 3 {
		if e := mcLongest(t, sp.Targets[ti].Positions, gp.Targets[ti].Positions); e > opts.PositionTolerance {
			t.Errorf("target %d positions decode %g m off", ti, e)
		}
		if e := mcLongest(t, sp.Targets[ti].Normals, gp.Targets[ti].Normals); e > opts.NormalTolerance {
			t.Errorf("target %d normals decode %g off", ti, e)
		}
	}
	if !slices.EqualFunc(mcSamplerBytes(t, in), mcSamplerBytes(t, out), bytes.Equal) {
		t.Error("the weights animation data changed")
	}
	if !slices.Equal(src.Meshes[0].Weights, got.Meshes[0].Weights) {
		t.Errorf("mesh weights %v, want %v", got.Meshes[0].Weights, src.Meshes[0].Weights)
	}

	// Kiln's scene loader reads the same deltas.
	before, after := mcKilnShapes(t, in), mcKilnShapes(t, out)
	if len(before) != 3 || len(after) != 3 {
		t.Fatalf("kiln lists %d and %d shapes", len(before), len(after))
	}
	for i := range before {
		if before[i].Name != after[i].Name || math.Abs(before[i].MaxDelta-after[i].MaxDelta) > opts.PositionTolerance {
			t.Errorf("kiln shape %d: %+v, want %+v", i, after[i], before[i])
		}
	}
}

func TestCompressMorphTargetsGLBQuantized(t *testing.T) {
	in := mcFaceGLB(t)
	floatOut, floatRep, err := scenecore8.CompressMorphTargetsGLB(in, scenecore2.MorphCompressOptions{PositionTolerance: 1e-4, NormalTolerance: 0.01})
	if err != nil {
		t.Fatal(err)
	}
	opts := scenecore2.MorphCompressOptions{PositionTolerance: 1e-4, NormalTolerance: 0.01, Quantize: scenecore2.MorphDeltaInt8}
	out, rep, err := scenecore8.CompressMorphTargetsGLB(in, opts)
	if err != nil {
		t.Fatal(err)
	}
	again, _, _ := scenecore8.CompressMorphTargetsGLB(in, opts)
	if !bytes.Equal(out, again) {
		t.Error("two runs differ")
	}
	if len(out) >= len(floatOut) {
		t.Errorf("quantized file %d bytes, float sparse %d", len(out), len(floatOut))
	}
	// int8 rounds positions by up to 4 mm, so positions take int16; normal deltas fit int8 within 0.01.
	for ti, tc := range rep.Targets {
		if tc.Moved != floatRep.Targets[ti].Moved {
			t.Errorf("%s moved %d, float sparse moved %d", tc.Name, tc.Moved, floatRep.Targets[ti].Moved)
		}
		for _, ac := range tc.Attributes {
			want, tol := scenecore2.MorphDeltaInt16, opts.PositionTolerance
			if ac.Semantic == "NORMAL" {
				want, tol = scenecore2.MorphDeltaInt8, opts.NormalTolerance
			}
			if ac.Kept > 0 && ac.Type != want || ac.MaxError > tol {
				t.Errorf("%s %s: %+v, want %s within %g", tc.Name, ac.Semantic, ac, want, tol)
			}
		}
	}
	doc, _ := mcAccessorJSON(t, out)
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		if !slices.Contains(doc[key].([]any), any(scenecore2.ExtMeshQuantization)) {
			t.Errorf("%s %v lacks %s", key, doc[key], scenecore2.ExtMeshQuantization)
		}
	}
	src, err := gltf.Load(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("NSGo Game cannot load the quantized file: %v", err)
	}
	sp, gp := src.Meshes[0].Primitives[0], got.Meshes[0].Primitives[0]
	for ti := range 3 {
		if e := mcLongest(t, sp.Targets[ti].Positions, gp.Targets[ti].Positions); e > opts.PositionTolerance {
			t.Errorf("target %d positions decode %g m off", ti, e)
		}
		if e := mcLongest(t, sp.Targets[ti].Normals, gp.Targets[ti].Normals); e > opts.NormalTolerance {
			t.Errorf("target %d normals decode %g off", ti, e)
		}
	}
	if !slices.EqualFunc(mcSamplerBytes(t, in), mcSamplerBytes(t, out), bytes.Equal) {
		t.Error("the weights animation data changed")
	}
	after := mcKilnShapes(t, out)
	if len(after) != 3 || after[0].Name != "jawOpen" {
		t.Fatalf("kiln lists %+v", after)
	}

	// Compressing the compressed file reads its sparse integers back and keeps them.
	twice, rep2, err := scenecore8.CompressMorphTargetsGLB(out, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(twice) != len(out) || rep2.Targets[0].Moved != rep.Targets[0].Moved {
		t.Errorf("second pass: %d bytes (first %d), moved %d (first %d)", len(twice), len(out), rep2.Targets[0].Moved, rep.Targets[0].Moved)
	}
}

func TestCompressMorphTargetsGLBRejectsOptions(t *testing.T) {
	in := mcFaceGLB(t)
	for _, o := range []scenecore2.MorphCompressOptions{{Quantize: "int4"}, {PositionTolerance: -1}, {NormalTolerance: math.NaN()}} {
		if _, _, err := scenecore8.CompressMorphTargetsGLB(in, o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}

func TestQuantizeGLBMorphDeltas(t *testing.T) {
	in := mcFaceGLB(t)
	out, rep, err := scenecore8.QuantizeGLB(in)
	if err != nil {
		t.Fatal(err)
	}
	// Three POSITION and two NORMAL target accessors.
	if rep.MorphDeltas != 5 || len(out) >= len(in) {
		t.Fatalf("report %+v, %d bytes from %d", rep, len(out), len(in))
	}
	src, _ := gltf.Load(in, nil)
	got, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load quantized: %v", err)
	}
	sp, gp := src.Meshes[0].Primitives[0], got.Meshes[0].Primitives[0]
	for ti := range 3 {
		if e := mcLongest(t, sp.Targets[ti].Positions, gp.Targets[ti].Positions); e > 3e-5 {
			t.Errorf("target %d positions decode %g m off", ti, e)
		}
		if e := mcLongest(t, sp.Targets[ti].Normals, gp.Targets[ti].Normals); e > 0.007 {
			t.Errorf("target %d normals decode %g off", ti, e)
		}
	}
	if !slices.EqualFunc(mcSamplerBytes(t, in), mcSamplerBytes(t, out), bytes.Equal) {
		t.Error("the weights animation data changed")
	}
}

// mcRawTargets returns the morph target accessor indices of the first primitive of the first mesh of glb.
func mcRawTargets(t *testing.T, glb []byte) []map[string]int {
	t.Helper()
	doc, _ := mcAccessorJSON(t, glb)
	p := doc["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)
	var out []map[string]int
	for _, tg := range p["targets"].([]any) {
		m := map[string]int{}
		for k, v := range tg.(map[string]any) {
			m[k] = int(v.(float64))
		}
		out = append(out, m)
	}
	return out
}

// mcKilnShapes loads glb through Kiln's scene loader and lists its morph targets.
func mcKilnShapes(t *testing.T, glb []byte) []MorphShapeInfo {
	t.Helper()
	sc, ds, err := sceneclothedit1.LoadBytes("face.scene.yaml", scenecore8.WrapModelYAML("face", "face", "face.glb"), scenecore2.LoadOptions{FS: fstest.MapFS{"face.glb": {Data: glb}}, SkipAutoLightmaps: true})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("kiln load: %v %v", err, ds)
	}
	return ListMorphShapes(sc.Built)
}
