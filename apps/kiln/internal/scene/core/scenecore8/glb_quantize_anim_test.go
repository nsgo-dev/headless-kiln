package scenecore8

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// qzAnimTestGLB writes a node turning about a tilted axis over keys rotation keys, moving, and blending two morph weights, plus a cubic-spline rotation clip on a second node. It returns the file and the accessor indices of the linear rotation, translation and weights outputs and of the cubic output.
func qzAnimTestGLB(t *testing.T, keys int) (glb []byte, rot, move, weights, cubic int) {
	t.Helper()
	var bin []byte
	var views, accs []map[string]any
	add := func(vals []float32, typ string, count int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		start := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": start, "byteLength": len(bin) - start})
		accs = append(accs, map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": count, "type": typ})
		return len(accs) - 1
	}
	var times, quats, moves, ws []float32
	axis := [3]float64{0.3, 0.8, 0.52}
	al := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	for k := range keys {
		tm := float64(k) / 30
		times = append(times, float32(tm))
		half := 1.7 * math.Sin(tm*2.3) / 2
		s := math.Sin(half) / al
		quats = append(quats, float32(axis[0]*s), float32(axis[1]*s), float32(axis[2]*s), float32(math.Cos(half)))
		moves = append(moves, float32(tm), float32(math.Sin(tm)), 0)
		w := (math.Sin(tm*3) + 1) / 2
		ws = append(ws, float32(w), float32(1-w))
	}
	input := add(times, "SCALAR", keys)
	accs[input]["min"] = []float32{0}
	accs[input]["max"] = []float32{times[keys-1]}
	rot = add(quats, "VEC4", keys)
	move = add(moves, "VEC3", keys)
	weights = add(ws, "SCALAR", 2*keys)
	cin := add([]float32{0, 1}, "SCALAR", 2)
	accs[cin]["min"] = []float32{0}
	accs[cin]["max"] = []float32{1}
	// In-tangent, value, out-tangent per key; the tangents leave the unit range.
	cubic = add([]float32{0, 0, 0, 0, 0, 0, 0, 1, 0, 2, 0, 0, 0, -2, 0, 0, 0, 0.7071068, 0, 0.7071068, 0, 0, 0, 0}, "VEC4", 6)
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0, 1}}},
		"nodes": []any{
			map[string]any{"name": "arm", "mesh": 0},
			map[string]any{"name": "lid"},
		},
		"meshes": []any{map[string]any{"name": "blob", "weights": []float32{0, 0}, "primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": add([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3)},
			"targets": []any{
				map[string]int{"POSITION": add([]float32{0, 0, 1, 0, 0, 1, 0, 0, 1}, "VEC3", 3)},
				map[string]int{"POSITION": add([]float32{1, 0, 0, 1, 0, 0, 1, 0, 0}, "VEC3", 3)},
			},
		}}}},
		"animations": []any{
			map[string]any{"name": "swing", "samplers": []any{
				map[string]any{"input": input, "output": rot},
				map[string]any{"input": input, "output": move},
				map[string]any{"input": input, "output": weights},
			}, "channels": []any{
				map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "rotation"}},
				map[string]any{"sampler": 1, "target": map[string]any{"node": 0, "path": "translation"}},
				map[string]any{"sampler": 2, "target": map[string]any{"node": 0, "path": "weights"}},
			}},
			map[string]any{"name": "open", "samplers": []any{
				map[string]any{"input": cin, "output": cubic, "interpolation": "CUBICSPLINE"},
			}, "channels": []any{
				map[string]any{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
			}},
		},
		"accessors":   accs,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(js, bin), rot, move, weights, cubic
}

func TestQuantizeAnimationGLB(t *testing.T) {
	const keys = 60
	in, rot, move, weights, cubic := qzAnimTestGLB(t, keys)
	out, rep, err := QuantizeAnimationGLB(in)
	if err != nil {
		t.Fatal(err)
	}
	if again, _, _ := QuantizeAnimationGLB(in); !bytes.Equal(out, again) {
		t.Error("two runs differ")
	}
	if rep.Rotations != 1 || rep.Weights != 1 || rep.FloatRotations != 1 || rep.FloatWeights != 0 {
		t.Errorf("report %+v", rep)
	}
	// Float32 VEC4 to int16 VEC4 halves the rotation keys and float to uint16 halves the weights, saving keys*12 bytes of binary data less the JSON the integer accessors add.
	if saved := rep.BytesBefore - rep.BytesAfter; saved < keys*12-64 {
		t.Errorf("saved %d bytes of %d, want at least %d", saved, rep.BytesBefore, keys*12-64)
	}
	t.Logf("%d -> %d bytes, max rotation error %.5f deg, max weight error %.2g", rep.BytesBefore, rep.BytesAfter, rep.MaxRotErrorDeg, rep.MaxWeightError)
	const rotTolDeg, weightTol = 0.01, 1.0 / 65535
	if rep.MaxRotErrorDeg <= 0 || rep.MaxRotErrorDeg > rotTolDeg || rep.MaxWeightError > weightTol/2+1e-12 {
		t.Errorf("reported errors %v deg, %v", rep.MaxRotErrorDeg, rep.MaxWeightError)
	}

	before, err := gltf.Load(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load quantized: %v", err)
	}
	bq, _ := before.ReadVec4(rot)
	aq, err := after.ReadVec4(rot)
	if err != nil {
		t.Fatal(err)
	}
	for k := range bq {
		b := [4]float64{float64(bq[k].X), float64(bq[k].Y), float64(bq[k].Z), float64(bq[k].W)}
		a := [4]float64{float64(aq[k].X), float64(aq[k].Y), float64(aq[k].Z), float64(aq[k].W)}
		la := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2] + a[3]*a[3])
		lb := math.Sqrt(b[0]*b[0] + b[1]*b[1] + b[2]*b[2] + b[3]*b[3])
		dot := math.Abs(a[0]*b[0]+a[1]*b[1]+a[2]*b[2]+a[3]*b[3]) / la / lb
		if deg := 2 * math.Acos(min(dot, 1)) * 180 / math.Pi; deg > rotTolDeg {
			t.Errorf("key %d: rotation off by %v deg", k, deg)
		}
	}
	bw, _ := before.ReadScalar(weights)
	aw, err := after.ReadScalar(weights)
	if err != nil {
		t.Fatal(err)
	}
	for k := range bw {
		if d := math.Abs(float64(aw[k] - bw[k])); d > weightTol {
			t.Errorf("weight %d off by %v", k, d)
		}
	}
	bm, _ := before.ReadVec3(move)
	am, _ := after.ReadVec3(move)
	bc, _ := before.ReadVec4(cubic)
	ac, _ := after.ReadVec4(cubic)
	for k := range bm {
		if bm[k] != am[k] {
			t.Fatalf("translation key %d changed: %v -> %v", k, bm[k], am[k])
		}
	}
	for k := range bc {
		if bc[k] != ac[k] {
			t.Fatalf("cubic rotation key %d changed: %v -> %v", k, bc[k], ac[k])
		}
	}
	if len(after.Animations) != 2 || len(after.Animations[0].Channels) != 3 {
		t.Fatalf("animations %+v", after.Animations)
	}

	// Nothing left to rewrite: the file comes back as it was.
	same, rep, err := QuantizeAnimationGLB(out)
	if err != nil || !bytes.Equal(same, out) || rep.Rotations+rep.Weights != 0 {
		t.Errorf("second pass changed the file: %v, %+v", err, rep)
	}
}
