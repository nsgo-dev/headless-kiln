package animclipedit

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func asmtWriteTestGLB(t *testing.T, path string, animations []map[string]any, accessors []map[string]any, bufferViews []map[string]any, bin []byte) {
	t.Helper()
	posOff := len(bin)
	for posOff%4 != 0 {
		bin = append(bin, 0)
		posOff = len(bin)
	}
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}
	posBV := len(bufferViews)
	bufferViews = append(bufferViews, map[string]any{
		"buffer":     0,
		"byteOffset": posOff,
		"byteLength": 9 * 4,
	})
	posAcc := len(accessors)
	accessors = append(accessors, map[string]any{
		"bufferView":    posBV,
		"componentType": 5126,
		"count":         3,
		"type":          "VEC3",
		"min":           []float32{0, 0, 0},
		"max":           []float32{1, 1, 0},
	})

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name":    "Tri",
				"weights": []float32{0, 0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets": []map[string]int{
							{"POSITION": posAcc},
							{"POSITION": posAcc},
						},
					},
				},
			},
		},
		"animations":  animations,
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0x00)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

type asmtGLBBuilder struct {
	bin         []byte
	bufferViews []map[string]any
	accessors   []map[string]any
}

func (b *asmtGLBBuilder) addFloatAcc(vals []float32, typ string, comps int, minmax bool) int {
	for len(b.bin)%4 != 0 {
		b.bin = append(b.bin, 0)
	}
	off := len(b.bin)
	for _, v := range vals {
		b.bin = binary.LittleEndian.AppendUint32(b.bin, math.Float32bits(v))
	}
	bvIdx := len(b.bufferViews)
	b.bufferViews = append(b.bufferViews, map[string]any{
		"buffer":     0,
		"byteOffset": off,
		"byteLength": len(vals) * 4,
	})
	acc := map[string]any{
		"bufferView":    bvIdx,
		"componentType": 5126,
		"count":         len(vals) / comps,
		"type":          typ,
	}
	if minmax && len(vals) > 0 {
		lo, hi := vals[0], vals[0]
		for _, v := range vals[1:] {
			lo = min(lo, v)
			hi = max(hi, v)
		}
		acc["min"] = []float32{lo}
		acc["max"] = []float32{hi}
	}
	idx := len(b.accessors)
	b.accessors = append(b.accessors, acc)
	return idx
}

func asmtYawQuat(deg float64) [4]float32 {
	half := deg * (math.Pi / 180.0) * 0.5
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

func asmtBuildNoisyClipGLB(t *testing.T, path string) {
	t.Helper()
	var b asmtGLBBuilder
	const n = 15
	times := make([]float32, n)
	trans := make([]float32, n*3)
	rot := make([]float32, n*4)
	scale := make([]float32, n*3)
	weights := make([]float32, n*2)

	for k := range n {
		times[k] = float32(k) / float32(n-1)
		jitter := 0.25
		if k%2 == 1 {
			jitter = -0.25
		}
		if k == 0 || k == n-1 {
			jitter = 0
		}
		// Smooth linear ramp on X + alternating jitter on Y.
		trans[k*3+0] = float32(k) * 0.1
		trans[k*3+1] = float32(jitter)
		trans[k*3+2] = 0

		// Smooth yaw from 0 to 60 deg + alternating 12 deg jitter, with antipodal flips on odd frames.
		yaw := float64(k)/float64(n-1)*60.0 + jitter*48.0
		q := asmtYawQuat(yaw)
		if k%2 == 1 {
			q[0], q[1], q[2], q[3] = -q[0], -q[1], -q[2], -q[3]
		}
		copy(rot[k*4:(k+1)*4], q[:])

		scale[k*3+0] = 1 + float32(jitter*0.4)
		scale[k*3+1] = 1
		scale[k*3+2] = 1

		weights[k*2+0] = 0.5 + float32(jitter)
		weights[k*2+1] = 0.2 - float32(jitter*0.5)
	}

	tAcc := b.addFloatAcc(times, "SCALAR", 1, true)
	transAcc := b.addFloatAcc(trans, "VEC3", 3, false)
	rotAcc := b.addFloatAcc(rot, "VEC4", 4, false)
	scaleAcc := b.addFloatAcc(scale, "VEC3", 3, false)
	weightsAcc := b.addFloatAcc(weights, "SCALAR", 1, false)

	anims := []map[string]any{
		{
			"name": "mocap_walk",
			"samplers": []map[string]any{
				{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": weightsAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
				{"sampler": 3, "target": map[string]any{"node": 0, "path": "weights"}},
			},
		},
	}
	asmtWriteTestGLB(t, path, anims, b.accessors, b.bufferViews, b.bin)
}

func asmtLoadGLB(t *testing.T, path string) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	return doc
}

func asmtTranslationJitterEnergy(vals []float32) float64 {
	n := len(vals) / 3
	sum := 0.0
	for k := 1; k < n-1; k++ {
		for c := range 3 {
			d2 := float64(vals[(k-1)*3+c]) - 2*float64(vals[k*3+c]) + float64(vals[(k+1)*3+c])
			sum += d2 * d2
		}
	}
	return sum
}

func asmtRotationJitterEnergy(vals []float32) float64 {
	n := len(vals) / 4
	sum := 0.0
	for k := 1; k < n; k++ {
		qa := asmtReadQuat(vals[(k-1)*4 : k*4])
		qb := asmtReadQuat(vals[k*4 : (k+1)*4])
		deg := asmtQuatAngleDeg(qa, qb)
		sum += deg * deg
	}
	return sum
}

func TestAnimSmoothMethodsReduceJitter(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	asmtBuildNoisyClipGLB(t, inPath)
	inDoc := asmtLoadGLB(t, inPath)

	origTrans := inDoc.Animations[0].Channels[0].Values
	origRot := inDoc.Animations[0].Channels[1].Values
	origTransEnergy := asmtTranslationJitterEnergy(origTrans)
	origRotEnergy := asmtRotationJitterEnergy(origRot)

	for _, method := range []string{"gaussian", "box", "laplacian"} {
		t.Run(method, func(t *testing.T) {
			outPath := filepath.Join(dir, "out_"+method+".glb")
			opts := DefaultAnimSmoothOptions()
			opts.Method = method
			opts.Window = 5
			opts.Iterations = 2

			rep, err := SmoothAnimGLB(inPath, outPath, opts)
			if err != nil {
				t.Fatalf("SmoothAnimGLB(%s): %v", method, err)
			}
			if rep.ClipsProcessed != 1 || rep.ChannelsSmoothed != 4 {
				t.Fatalf("unexpected report counts: %+v", rep)
			}
			if rep.KeyframesSmoothed != 4*(15-2) {
				t.Fatalf("KeyframesSmoothed = %d, want %d", rep.KeyframesSmoothed, 4*(15-2))
			}
			if rep.MaxPositionDelta <= 0 || rep.MaxRotationDegDelta <= 0 {
				t.Fatalf("expected positive deltas, got pos=%v rot=%v", rep.MaxPositionDelta, rep.MaxRotationDegDelta)
			}

			outDoc := asmtLoadGLB(t, outPath)
			outTrans := outDoc.Animations[0].Channels[0].Values
			outRot := outDoc.Animations[0].Channels[1].Values

			gotTransEnergy := asmtTranslationJitterEnergy(outTrans)
			if gotTransEnergy >= origTransEnergy*0.5 {
				t.Fatalf("%s: translation jitter energy did not decrease significantly: orig=%.4f got=%.4f", method, origTransEnergy, gotTransEnergy)
			}
			gotRotEnergy := asmtRotationJitterEnergy(outRot)
			if gotRotEnergy >= origRotEnergy*0.5 {
				t.Fatalf("%s: rotation jitter energy did not decrease significantly: orig=%.4f got=%.4f", method, origRotEnergy, gotRotEnergy)
			}

			// Verify every quaternion is unit length and no antipodal spike occurred.
			n := len(outRot) / 4
			for k := range n {
				x, y, z, w := float64(outRot[k*4+0]), float64(outRot[k*4+1]), float64(outRot[k*4+2]), float64(outRot[k*4+3])
				norm := math.Sqrt(x*x + y*y + z*z + w*w)
				if math.Abs(norm-1.0) > 1e-5 {
					t.Fatalf("%s: key %d quat not unit length: norm=%f", method, k, norm)
				}
				if k > 0 {
					stepDeg := asmtQuatAngleDeg(asmtReadQuat(outRot[(k-1)*4:k*4]), asmtReadQuat(outRot[k*4:(k+1)*4]))
					if stepDeg > 25.0 {
						t.Fatalf("%s: unexpected large rotation jump %.2f deg at key %d", method, stepDeg, k)
					}
				}
			}
		})
	}
}

func TestAnimSmoothLockEnds(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "ends.glb")
	var b asmtGLBBuilder
	times := []float32{0, 0.25, 0.5, 0.75, 1.0}
	// Endpoints have spikes so we can detect whether they were modified.
	trans := []float32{
		10, 0, 0,
		0, 0, 0,
		0, 0, 0,
		0, 0, 0,
		-10, 0, 0,
	}
	tAcc := b.addFloatAcc(times, "SCALAR", 1, true)
	transAcc := b.addFloatAcc(trans, "VEC3", 3, false)
	anims := []map[string]any{{
		"name":     "clip",
		"samplers": []map[string]any{{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"}},
		"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}}},
	}}
	asmtWriteTestGLB(t, inPath, anims, b.accessors, b.bufferViews, b.bin)

	outLocked := filepath.Join(dir, "locked.glb")
	opts := DefaultAnimSmoothOptions()
	opts.LockEnds = true
	if _, err := SmoothAnimGLB(inPath, outLocked, opts); err != nil {
		t.Fatal(err)
	}
	lockedVals := asmtLoadGLB(t, outLocked).Animations[0].Channels[0].Values
	if lockedVals[0] != 10 || lockedVals[12] != -10 {
		t.Fatalf("LockEnds=true modified endpoints: first=%v last=%v", lockedVals[0], lockedVals[12])
	}

	outUnlocked := filepath.Join(dir, "unlocked.glb")
	opts.LockEnds = false
	if _, err := SmoothAnimGLB(inPath, outUnlocked, opts); err != nil {
		t.Fatal(err)
	}
	unlockedVals := asmtLoadGLB(t, outUnlocked).Animations[0].Channels[0].Values
	if unlockedVals[0] == 10 || unlockedVals[12] == -10 {
		t.Fatalf("LockEnds=false did not smooth endpoints: first=%v last=%v", unlockedVals[0], unlockedVals[12])
	}
}

func TestAnimSmoothLoopWrapAround(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "loop.glb")
	var b asmtGLBBuilder
	times := []float32{0, 0.2, 0.4, 0.6, 0.8, 1.0}
	// Values where index 0 is 0 and index 5 is 10: wrap-around pulls index 0 toward 10,
	// whereas clamped boundary keeps index 0 pulled toward 0.
	trans := []float32{
		0, 0, 0,
		0, 0, 0,
		0, 0, 0,
		0, 0, 0,
		10, 0, 0,
		10, 0, 0,
	}
	tAcc := b.addFloatAcc(times, "SCALAR", 1, true)
	transAcc := b.addFloatAcc(trans, "VEC3", 3, false)
	anims := []map[string]any{{
		"name":     "cycle",
		"samplers": []map[string]any{{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"}},
		"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}}},
	}}
	asmtWriteTestGLB(t, inPath, anims, b.accessors, b.bufferViews, b.bin)

	outClamp := filepath.Join(dir, "clamp.glb")
	outLoop := filepath.Join(dir, "loop_out.glb")

	opts := DefaultAnimSmoothOptions()
	opts.Method = "box"
	opts.Window = 3
	opts.LockEnds = false
	opts.Loop = false
	if _, err := SmoothAnimGLB(inPath, outClamp, opts); err != nil {
		t.Fatal(err)
	}
	opts.Loop = true
	if _, err := SmoothAnimGLB(inPath, outLoop, opts); err != nil {
		t.Fatal(err)
	}

	clampV := asmtLoadGLB(t, outClamp).Animations[0].Channels[0].Values
	loopV := asmtLoadGLB(t, outLoop).Animations[0].Channels[0].Values
	// Clamped index 0 averages (0, 0, 0) = 0; looped index 0 averages (10, 0, 0) = 3.333.
	if math.Abs(float64(clampV[0])) > 1e-5 {
		t.Fatalf("clamped index 0 = %v, want 0", clampV[0])
	}
	if math.Abs(float64(loopV[0])-10.0/3.0) > 1e-4 {
		t.Fatalf("looped index 0 = %v, want %.4f", loopV[0], 10.0/3.0)
	}
}

func TestAnimSmoothChannelsFilter(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	outPath := filepath.Join(dir, "trans_only.glb")
	asmtBuildNoisyClipGLB(t, inPath)
	inDoc := asmtLoadGLB(t, inPath)

	opts := DefaultAnimSmoothOptions()
	opts.Channels = "translation"
	rep, err := SmoothAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ChannelsSmoothed != 1 || rep.MaxPositionDelta <= 0 || rep.MaxRotationDegDelta != 0 {
		t.Fatalf("unexpected channel-filtered report: %+v", rep)
	}

	outDoc := asmtLoadGLB(t, outPath)
	// Rotation, scale, and weights must be unchanged.
	for _, ci := range []int{1, 2, 3} {
		inVals := inDoc.Animations[0].Channels[ci].Values
		outVals := outDoc.Animations[0].Channels[ci].Values
		if len(inVals) != len(outVals) {
			t.Fatalf("channel %d length changed", ci)
		}
		for i := range inVals {
			if inVals[i] != outVals[i] {
				t.Fatalf("channel %d value[%d] changed from %v to %v", ci, i, inVals[i], outVals[i])
			}
		}
	}
}

func TestAnimSmoothCubicSpline(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cubic.glb")
	outPath := filepath.Join(dir, "cubic_out.glb")

	var b asmtGLBBuilder
	const n = 7
	times := make([]float32, n)
	// 3 * 3 floats per keyframe: (inTangent, value, outTangent).
	cubicTrans := make([]float32, 3*3*n)
	for k := range n {
		times[k] = float32(k) * 0.2
		jitter := float32(0)
		if k > 0 && k < n-1 {
			if k%2 == 1 {
				jitter = 0.5
			} else {
				jitter = -0.5
			}
		}
		base := 3 * k * 3
		// inTangent
		cubicTrans[base+0] = 0.1
		// value
		cubicTrans[base+3] = float32(k)
		cubicTrans[base+4] = jitter
		// outTangent
		cubicTrans[base+6] = 0.2
	}
	tAcc := b.addFloatAcc(times, "SCALAR", 1, true)
	vAcc := b.addFloatAcc(cubicTrans, "VEC3", 3, false)
	anims := []map[string]any{{
		"name":     "cubic_clip",
		"samplers": []map[string]any{{"input": tAcc, "output": vAcc, "interpolation": "CUBICSPLINE"}},
		"channels": []map[string]any{{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}}},
	}}
	asmtWriteTestGLB(t, inPath, anims, b.accessors, b.bufferViews, b.bin)

	opts := DefaultAnimSmoothOptions()
	rep, err := SmoothAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ChannelsSmoothed != 1 || rep.MaxPositionDelta <= 0 {
		t.Fatalf("unexpected cubic report: %+v", rep)
	}

	outDoc := asmtLoadGLB(t, outPath)
	ch := outDoc.Animations[0].Channels[0]
	if ch.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("interpolation = %v, want CUBICSPLINE", ch.Interpolation)
	}
	if len(ch.Values) != 3*3*n {
		t.Fatalf("cubic values len = %d, want %d", len(ch.Values), 3*3*n)
	}
	// Verify tangents were preserved and middle value Y jitter decreased.
	if math.Abs(float64(ch.Values[3*3+0]-0.1)) > 1e-6 || math.Abs(float64(ch.Values[3*3+6]-0.2)) > 1e-6 {
		t.Fatalf("tangents were modified unexpectedly")
	}
	if math.Abs(float64(ch.Values[3*3+4])) >= 0.5 {
		t.Fatalf("expected cubic keyframe Y jitter to decrease, got %v", ch.Values[3*3+4])
	}
}

func TestAnimSmoothStrengthAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	asmtBuildNoisyClipGLB(t, inPath)

	outFull1 := filepath.Join(dir, "full1.glb")
	outFull2 := filepath.Join(dir, "full2.glb")
	outHalf := filepath.Join(dir, "half.glb")

	optsFull := DefaultAnimSmoothOptions()
	repFull1, err := SmoothAnimGLB(inPath, outFull1, optsFull)
	if err != nil {
		t.Fatal(err)
	}
	repFull2, err := SmoothAnimGLB(inPath, outFull2, optsFull)
	if err != nil {
		t.Fatal(err)
	}
	if repFull1.MaxPositionDelta != repFull2.MaxPositionDelta || repFull1.MaxRotationDegDelta != repFull2.MaxRotationDegDelta {
		t.Fatalf("non-deterministic report: %+v vs %+v", repFull1, repFull2)
	}
	b1, err := os.ReadFile(outFull1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(outFull2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("SmoothAnimGLB output is not deterministic")
	}

	optsHalf := DefaultAnimSmoothOptions()
	optsHalf.Strength = 0.5
	repHalf, err := SmoothAnimGLB(inPath, outHalf, optsHalf)
	if err != nil {
		t.Fatal(err)
	}
	if repHalf.MaxPositionDelta >= repFull1.MaxPositionDelta {
		t.Fatalf("expected strength 0.5 pos delta (%v) < strength 1.0 (%v)", repHalf.MaxPositionDelta, repFull1.MaxPositionDelta)
	}
}

func TestAnimSmoothInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "noisy.glb")
	outPath := filepath.Join(dir, "out.glb")
	asmtBuildNoisyClipGLB(t, inPath)

	cases := []struct {
		name string
		opts AnimSmoothOptions
	}{
		{"even window", AnimSmoothOptions{Window: 4}},
		{"small window", AnimSmoothOptions{Window: 1}},
		{"negative window", AnimSmoothOptions{Window: -3}},
		{"bad method", AnimSmoothOptions{Method: "median"}},
		{"negative sigma", AnimSmoothOptions{Sigma: -1}},
		{"nan sigma", AnimSmoothOptions{Sigma: math.NaN()}},
		{"too many iterations", AnimSmoothOptions{Iterations: 21}},
		{"negative iterations", AnimSmoothOptions{Iterations: -1}},
		{"strength > 1", AnimSmoothOptions{Strength: 1.5}},
		{"negative strength", AnimSmoothOptions{Strength: -0.2}},
		{"unknown channel", AnimSmoothOptions{Channels: "bogus"}},
		{"missing clip", AnimSmoothOptions{Clip: "nonexistent"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SmoothAnimGLB(inPath, outPath, tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := SmoothAnimGLB("", outPath, DefaultAnimSmoothOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := SmoothAnimGLB(inPath, "", DefaultAnimSmoothOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
