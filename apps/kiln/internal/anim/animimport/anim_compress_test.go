package animimport

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type testChannelSpec struct {
	node          int
	path          string
	interpolation string
	times         []float32
	values        []float32
}

type testAnimSpec struct {
	name     string
	channels []testChannelSpec
	extras   map[string]any
}

// buildTestAnimatedGLB builds a valid binary glTF (.glb) containing a skinned mesh with a morph target,
// a material, a socket node with custom extras, and the specified animation clips.
func buildTestAnimatedGLB(t *testing.T, anims []testAnimSpec) []byte {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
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
			lo := make([]float32, comps)
			hi := make([]float32, comps)
			copy(lo, vals[:comps])
			copy(hi, vals[:comps])
			for i := comps; i < len(vals); i += comps {
				for c := range comps {
					lo[c] = min(lo[c], vals[i+c])
					hi[c] = max(hi[c], vals[i+c])
				}
			}
			acc["min"] = lo
			acc["max"] = hi
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	// Triangle mesh positions + morph target delta.
	posAcc := addFloatAcc([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 1, 0,
	}, "VEC3", 3, true)
	morphDeltaAcc := addFloatAcc([]float32{
		0, 0.2, 0,
		0, 0.2, 0,
		0, 0.2, 0,
	}, "VEC3", 3, true)
	// Inverse bind matrices for 2 joints (identity 4x4 each).
	ibm := []float32{
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	var gltfAnims []map[string]any
	for _, a := range anims {
		var samplers []map[string]any
		var channels []map[string]any
		for _, ch := range a.channels {
			inAcc := addFloatAcc(ch.times, "SCALAR", 1, true)
			typ, comps := "VEC3", 3
			switch ch.path {
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			outAcc := addFloatAcc(ch.values, typ, comps, false)
			interp := ch.interpolation
			if interp == "" {
				interp = "LINEAR"
			}
			sIdx := len(samplers)
			samplers = append(samplers, map[string]any{
				"input":         inAcc,
				"output":        outAcc,
				"interpolation": interp,
			})
			channels = append(channels, map[string]any{
				"sampler": sIdx,
				"target": map[string]any{
					"node": ch.node,
					"path": ch.path,
				},
			})
		}
		animObj := map[string]any{
			"name":     a.name,
			"samplers": samplers,
			"channels": channels,
		}
		if len(a.extras) > 0 {
			animObj["extras"] = a.extras
		}
		gltfAnims = append(gltfAnims, animObj)
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0", "generator": "kiln-test"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, 1, 3}},
		},
		"nodes": []map[string]any{
			{"name": "MeshNode", "mesh": 0, "skin": 0, "weights": []float32{0}},
			{"name": "RootBone", "translation": []float32{0, 0, 0}, "rotation": []float32{0, 0, 0, 1}, "scale": []float32{1, 1, 1}, "children": []int{2}},
			{"name": "ArmBone", "translation": []float32{0, 1, 0}, "rotation": []float32{0, 0, 0, 1}, "scale": []float32{1, 1, 1}},
			{"name": "WeaponSocket", "translation": []float32{0.5, 1.0, 0}, "extras": map[string]any{"socket": true}},
		},
		"meshes": []map[string]any{
			{
				"name":    "HeroMesh",
				"weights": []float32{0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]any{"POSITION": posAcc},
						"material":   0,
						"targets": []map[string]any{
							{"POSITION": morphDeltaAcc},
						},
					},
				},
			},
		},
		"materials": []map[string]any{
			{
				"name": "HeroMat",
				"pbrMetallicRoughness": map[string]any{
					"baseColorFactor": []float32{0.8, 0.2, 0.2, 1.0},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "HeroSkin",
				"joints":              []int{1, 2},
				"inverseBindMatrices": ibmAcc,
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}
	if len(gltfAnims) > 0 {
		doc["animations"] = gltfAnims
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func axisAngleQuat(ax, ay, az, deg float64) [4]float32 {
	rad := deg * math.Pi / 180.0
	half := rad * 0.5
	s := math.Sin(half)
	c := math.Cos(half)
	l := math.Sqrt(ax*ax + ay*ay + az*az)
	if l == 0 {
		return [4]float32{0, 0, 0, 1}
	}
	return [4]float32{float32(ax / l * s), float32(ay / l * s), float32(az / l * s), float32(c)}
}

func TestCompressGLBLinearAndConstantCollapse(t *testing.T) {
	const n = 61
	times := make([]float32, n)
	transVals := make([]float32, 0, n*3)
	rotVals := make([]float32, 0, n*4)
	restScaleVals := make([]float32, 0, n*3)
	constScaleVals := make([]float32, 0, n*3)
	weightVals := make([]float32, 0, n)

	for i := range n {
		u := float64(i) / float64(n-1)
		times[i] = float32(u * 2.0)
		// Linear translation ramp (0,0,0) -> (3, 1.5, -2)
		transVals = append(transVals, float32(3*u), float32(1.5*u), float32(-2*u))
		// Constant-velocity SLERP rotation 0 -> 90 deg around Y
		q := axisAngleQuat(0, 1, 0, 90*u)
		rotVals = append(rotVals, q[0], q[1], q[2], q[3])
		// Rest-pose constant scale [1,1,1]
		restScaleVals = append(restScaleVals, 1, 1, 1)
		// Non-rest constant scale [2,2,2]
		constScaleVals = append(constScaleVals, 2, 2, 2)
		// Linear morph weight ramp 0 -> 1
		weightVals = append(weightVals, float32(u))
	}

	glb := buildTestAnimatedGLB(t, []testAnimSpec{
		{
			name: "ramp",
			extras: map[string]any{
				"events": []map[string]any{{"time": 1.0, "name": "midpoint"}},
			},
			channels: []testChannelSpec{
				{node: 1, path: "translation", times: times, values: transVals},
				{node: 1, path: "rotation", times: times, values: rotVals},
				{node: 1, path: "scale", times: times, values: restScaleVals},
				{node: 2, path: "scale", times: times, values: constScaleVals},
				{node: 0, path: "weights", times: times, values: weightVals},
			},
		},
	})

	// Test 1: default options (StripStatic=true, DropRest=false)
	outGLB, rep, err := animcore.CompressGLBAnimations(glb, animcore.DefaultAnimCompressOptions())
	if err != nil {
		t.Fatalf("CompressGLBAnimations failed: %v", err)
	}
	if rep.KeyframesBefore != 5*n {
		t.Fatalf("KeyframesBefore = %d, want %d", rep.KeyframesBefore, 5*n)
	}
	// Linear translation (2) + SLERP rotation (2) + static scale (1) + static scale (1) + linear weights (2) = 8 keyframes!
	if rep.KeyframesAfter != 8 {
		t.Fatalf("KeyframesAfter = %d, want 8", rep.KeyframesAfter)
	}
	if rep.ChannelsCollapsed != 2 || rep.ChannelsDropped != 0 || rep.ChannelsPruned != 2 {
		t.Fatalf("pruned stats = collapsed:%d dropped:%d pruned:%d, want 2/0/2", rep.ChannelsCollapsed, rep.ChannelsDropped, rep.ChannelsPruned)
	}
	if rep.MaxPosError > 1e-4 {
		t.Fatalf("MaxPosError = %g, want <= 1e-4", rep.MaxPosError)
	}
	if rep.MaxRotErrorDeg > 1e-3 {
		t.Fatalf("MaxRotErrorDeg = %g, want <= 1e-3", rep.MaxRotErrorDeg)
	}
	if rep.MaxWeightError > 1e-4 {
		t.Fatalf("MaxWeightError = %g, want <= 1e-4", rep.MaxWeightError)
	}
	if rep.BytesAfter >= rep.BytesBefore {
		t.Fatalf("expected smaller GLB: bytesBefore=%d bytesAfter=%d", rep.BytesBefore, rep.BytesAfter)
	}

	// Verify round-trip glTF load & preservation of non-animation data.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load compressed GLB failed: %v", err)
	}
	if len(doc.Meshes) != 1 || doc.Meshes[0].Name != "HeroMesh" {
		t.Fatalf("meshes not preserved: %+v", doc.Meshes)
	}
	if len(doc.Skins) != 1 || doc.Skins[0].Name != "HeroSkin" {
		t.Fatalf("skins not preserved: %+v", doc.Skins)
	}
	if len(doc.Materials) != 1 || doc.Materials[0].Name != "HeroMat" {
		t.Fatalf("materials not preserved: %+v", doc.Materials)
	}
	if len(doc.Nodes) != 4 || doc.Nodes[3].Name != "WeaponSocket" || len(doc.Nodes[3].Extras) == 0 {
		t.Fatalf("socket node or extras not preserved: %+v", doc.Nodes)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Extras) == 0 {
		t.Fatalf("animation extras not preserved: %+v", doc.Animations)
	}

	// Test 2: DropRest=true should drop node 1's [1,1,1] scale track completely while keeping node 2's [2,2,2] as 1 keyframe.
	optsDrop := animcore.DefaultAnimCompressOptions()
	optsDrop.DropRest = true
	outDrop, repDrop, err := animcore.CompressGLBAnimations(glb, optsDrop)
	if err != nil {
		t.Fatalf("CompressGLBAnimations (DropRest) failed: %v", err)
	}
	if repDrop.ChannelsDropped != 1 || repDrop.ChannelsCollapsed != 1 || repDrop.ChannelsAfter != 4 {
		t.Fatalf("DropRest stats = dropped:%d collapsed:%d after:%d, want 1/1/4", repDrop.ChannelsDropped, repDrop.ChannelsCollapsed, repDrop.ChannelsAfter)
	}
	if repDrop.KeyframesAfter != 7 {
		t.Fatalf("DropRest KeyframesAfter = %d, want 7", repDrop.KeyframesAfter)
	}
	if _, err := gltf.Load(outDrop, nil); err != nil {
		t.Fatalf("gltf.Load DropRest GLB failed: %v", err)
	}
}

func TestCompressGLBSinusoidalAndCombatTolerance(t *testing.T) {
	const n = 121 // 60fps for 2.0s
	times := make([]float32, n)
	transVals := make([]float32, 0, n*3)
	rotVals := make([]float32, 0, n*4)
	weightVals := make([]float32, 0, n)

	for i := range n {
		sec := float64(i) / 60.0
		times[i] = float32(sec)
		// Smooth combat arc
		tx := 0.5 * math.Sin(2*math.Pi*0.5*sec)
		ty := 0.15 * math.Sin(2*math.Pi*1.0*sec)
		tz := 0.3 * math.Cos(2*math.Pi*0.5*sec)
		transVals = append(transVals, float32(tx), float32(ty), float32(tz))

		// Sinusoidal sword swing with intentional hemisphere sign flip at i==60
		angleDeg := 45.0 * math.Sin(2*math.Pi*0.75*sec)
		q := axisAngleQuat(0.2, 1.0, 0.1, angleDeg)
		if i >= 60 {
			q = [4]float32{-q[0], -q[1], -q[2], -q[3]}
		}
		rotVals = append(rotVals, q[0], q[1], q[2], q[3])

		w := 0.5 + 0.5*math.Sin(2*math.Pi*0.5*sec)
		weightVals = append(weightVals, float32(w))
	}

	glb := buildTestAnimatedGLB(t, []testAnimSpec{
		{
			name: "combat_slash",
			channels: []testChannelSpec{
				{node: 1, path: "translation", times: times, values: transVals},
				{node: 2, path: "rotation", times: times, values: rotVals},
				{node: 0, path: "weights", times: times, values: weightVals},
			},
		},
	})

	opts := animcore.AnimCompressOptions{
		PosTol:      0.002,
		RotTolDeg:   0.5,
		ScaleTol:    0.002,
		WeightTol:   0.005,
		StripStatic: true,
	}
	outGLB, rep, err := animcore.CompressGLBAnimations(glb, opts)
	if err != nil {
		t.Fatalf("CompressGLBAnimations failed: %v", err)
	}
	if rep.KeyframesAfter >= rep.KeyframesBefore {
		t.Fatalf("expected keyframe reduction: before=%d after=%d", rep.KeyframesBefore, rep.KeyframesAfter)
	}
	if rep.ReductionPercent < 30 {
		t.Fatalf("expected substantial reduction (>30%%), got %.2f%%", rep.ReductionPercent)
	}
	if rep.BytesAfter >= rep.BytesBefore {
		t.Fatalf("expected smaller GLB: before=%d after=%d", rep.BytesBefore, rep.BytesAfter)
	}
	if rep.MaxPosError > opts.PosTol+1e-6 {
		t.Fatalf("MaxPosError = %g exceeds PosTol %g", rep.MaxPosError, opts.PosTol)
	}
	if rep.MaxRotErrorDeg > opts.RotTolDeg+1e-6 {
		t.Fatalf("MaxRotErrorDeg = %g exceeds RotTolDeg %g", rep.MaxRotErrorDeg, opts.RotTolDeg)
	}
	if rep.MaxWeightError > opts.WeightTol+1e-6 {
		t.Fatalf("MaxWeightError = %g exceeds WeightTol %g", rep.MaxWeightError, opts.WeightTol)
	}

	// Independently verify round-tripped GLB against original samples.
	origDoc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	compDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(compDoc.Animations) != 1 || len(compDoc.Animations[0].Channels) != 3 {
		t.Fatalf("unexpected compressed animation channels: %+v", compDoc.Animations)
	}
	for ci, origCh := range origDoc.Animations[0].Channels {
		compCh := compDoc.Animations[0].Channels[ci]
		for _, ts := range origCh.Times {
			o := animcore.SampleOrigChannelFlat(origCh, ts)
			c := animcore.SampleOrigChannelFlat(compCh, ts)
			d := animcore.SampleDistance(string(origCh.Path), o, c)
			tol := animcore.ToleranceForPath(string(origCh.Path), opts)
			if d > tol+1e-5 {
				t.Fatalf("channel %s at t=%g: round-trip error %g > tol %g", origCh.Path, ts, d, tol)
			}
		}
	}
}

func TestCompressGLBUniformResamplingFPS(t *testing.T) {
	const n = 121 // 60fps for 2.0s
	times := make([]float32, n)
	rotVals := make([]float32, 0, n*4)
	for i := range n {
		sec := float64(i) / 60.0
		times[i] = float32(sec)
		q := axisAngleQuat(0, 1, 0, 60.0*math.Sin(2*math.Pi*sec))
		rotVals = append(rotVals, q[0], q[1], q[2], q[3])
	}
	glb := buildTestAnimatedGLB(t, []testAnimSpec{
		{
			name:     "mocap60",
			channels: []testChannelSpec{{node: 2, path: "rotation", times: times, values: rotVals}},
		},
	})

	opts := animcore.AnimCompressOptions{
		FPS:         24,
		PosTol:      0.001,
		RotTolDeg:   0.25,
		ScaleTol:    0.001,
		WeightTol:   0.002,
		StripStatic: true,
	}
	outGLB, rep, err := animcore.CompressGLBAnimations(glb, opts)
	if err != nil {
		t.Fatalf("CompressGLBAnimations (-fps 24) failed: %v", err)
	}
	if rep.KeyframesAfter > 49 {
		t.Fatalf("resampled 24fps over 2s should have <= 49 keys, got %d", rep.KeyframesAfter)
	}
	if rep.BytesAfter >= rep.BytesBefore {
		t.Fatalf("expected smaller GLB after 24fps resampling: before=%d after=%d", rep.BytesBefore, rep.BytesAfter)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(doc.Animations[0].Duration)-2.0) > 1e-4 {
		t.Fatalf("duration = %g, want 2.0", doc.Animations[0].Duration)
	}
}

func TestCompressGLBDeterminismAndClipFilter(t *testing.T) {
	const n = 41
	times := make([]float32, n)
	vals1 := make([]float32, 0, n*3)
	vals2 := make([]float32, 0, n*3)
	for i := range n {
		u := float64(i) / float64(n-1)
		times[i] = float32(u)
		vals1 = append(vals1, float32(u), 0, 0)
		vals2 = append(vals2, 0, float32(math.Sin(math.Pi*u)), 0)
	}
	glb := buildTestAnimatedGLB(t, []testAnimSpec{
		{name: "idle", channels: []testChannelSpec{{node: 1, path: "translation", times: times, values: vals1}}},
		{name: "attack", channels: []testChannelSpec{{node: 1, path: "translation", times: times, values: vals2}}},
	})

	out1, rep1, err := animcore.CompressGLBAnimations(glb, animcore.DefaultAnimCompressOptions())
	if err != nil {
		t.Fatal(err)
	}
	out2, rep2, err := animcore.CompressGLBAnimations(glb, animcore.DefaultAnimCompressOptions())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatal("CompressGLBAnimations output is not byte-for-byte deterministic")
	}
	if rep1.KeyframesAfter != rep2.KeyframesAfter || rep1.BytesAfter != rep2.BytesAfter {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	// Filter to only "attack" clip: "idle" should remain untouched with all 41 keys.
	optsFilter := animcore.DefaultAnimCompressOptions()
	optsFilter.Clips = []string{"attack"}
	outFiltered, repFiltered, err := animcore.CompressGLBAnimations(glb, optsFilter)
	if err != nil {
		t.Fatal(err)
	}
	if len(repFiltered.Clips) != 1 || repFiltered.Clips[0].Name != "attack" {
		t.Fatalf("expected only attack clip in report, got %+v", repFiltered.Clips)
	}
	doc, err := gltf.Load(outFiltered, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations[0].Channels[0].Times) != n {
		t.Fatalf("unselected clip idle was modified: keys=%d, want %d", len(doc.Animations[0].Channels[0].Times), n)
	}
	if len(doc.Animations[1].Channels[0].Times) >= n {
		t.Fatalf("selected clip attack was not compressed: keys=%d", len(doc.Animations[1].Channels[0].Times))
	}
}

func TestCompressGLBNoAnimationsError(t *testing.T) {
	glb := buildTestAnimatedGLB(t, nil)
	if _, _, err := animcore.CompressGLBAnimations(glb, animcore.DefaultAnimCompressOptions()); err == nil {
		t.Fatal("expected error for GLB with no animations")
	}
}
