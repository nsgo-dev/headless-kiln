package animrootmotion

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// pbakeTestSkinnedBarGLB builds a synthetic 2-bone vertical bar (y in [0, 2], x/z in [-0.1, 0.1]):
//   - Node 0: "Root" at (0, 0, 0), child = [1]
//   - Node 1: "Arm" at (0, 1, 0), animated to rotate +90 deg around Z over [0, 1.0]s
//   - Node 2: "BarMesh" referencing mesh 0 and skin 0
//
// Lower vertices (y <= 1) are weighted 100% to Root (joint 0); upper vertices (y > 1) are weighted 100% to Arm (joint 1).
func pbakeTestSkinnedBarGLB(t *testing.T) []byte {
	t.Helper()

	// Build a simple 2-segment vertical box: 3 rings at y=0, y=1, y=2 (4 verts per ring = 12 verts).
	const hw = float32(0.1)
	ys := []float32{0, 1, 2}
	ringOffsets := [4][2]float32{
		{-hw, -hw},
		{hw, -hw},
		{hw, hw},
		{-hw, hw},
	}

	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var joints [][4]uint16
	var weights []math3d.Vec4

	for ri, y := range ys {
		j := uint16(0)
		if ri == 2 {
			j = 1
		}
		for ci, off := range ringOffsets {
			positions = append(positions, math3d.Vec3{X: off[0], Y: y, Z: off[1]})
			nx, nz := off[0], off[1]
			nl := float32(math.Sqrt(float64(nx*nx + nz*nz)))
			normals = append(normals, math3d.Vec3{X: nx / nl, Y: 0, Z: nz / nl})
			uvs = append(uvs, math3d.Vec2{X: float32(ci) / 4.0, Y: y / 2.0})
			joints = append(joints, [4]uint16{j, 0, 0, 0})
			weights = append(weights, math3d.Vec4{X: 1, Y: 0, Z: 0, W: 0})
		}
	}

	// Side quads between ring 0->1 and ring 1->2, plus bottom and top caps.
	var indices []uint32
	for r := 0; r < 2; r++ {
		base := uint32(r * 4)
		next := uint32((r + 1) * 4)
		for c := uint32(0); c < 4; c++ {
			c2 := (c + 1) % 4
			indices = append(indices,
				base+c, base+c2, next+c2,
				base+c, next+c2, next+c,
			)
		}
	}
	// Bottom cap (ring 0) and top cap (ring 2).
	indices = append(indices, 0, 2, 1, 0, 3, 2)
	indices = append(indices, 8, 9, 10, 8, 10, 11)

	var bin []byte
	var bvs []map[string]any
	var accs []map[string]any

	appendBV := func(data []byte, target int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		bin = append(bin, data...)
		bv := map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(data)}
		if target != 0 {
			bv["target"] = target
		}
		idx := len(bvs)
		bvs = append(bvs, bv)
		return idx
	}

	// Accessor 0: POSITION
	posRaw := make([]byte, len(positions)*12)
	for i, p := range positions {
		binary.LittleEndian.PutUint32(posRaw[i*12:], math.Float32bits(p.X))
		binary.LittleEndian.PutUint32(posRaw[i*12+4:], math.Float32bits(p.Y))
		binary.LittleEndian.PutUint32(posRaw[i*12+8:], math.Float32bits(p.Z))
	}
	posAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(posRaw, pbakeTargetArray),
		"componentType": pbakeCompFloat,
		"count":         len(positions),
		"type":          "VEC3",
		"min":           []float32{-hw, 0, -hw},
		"max":           []float32{hw, 2, hw},
	})

	// Accessor 1: NORMAL
	normRaw := make([]byte, len(normals)*12)
	for i, n := range normals {
		binary.LittleEndian.PutUint32(normRaw[i*12:], math.Float32bits(n.X))
		binary.LittleEndian.PutUint32(normRaw[i*12+4:], math.Float32bits(n.Y))
		binary.LittleEndian.PutUint32(normRaw[i*12+8:], math.Float32bits(n.Z))
	}
	normAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(normRaw, pbakeTargetArray),
		"componentType": pbakeCompFloat,
		"count":         len(normals),
		"type":          "VEC3",
	})

	// Accessor 2: TEXCOORD_0
	uvRaw := make([]byte, len(uvs)*8)
	for i, u := range uvs {
		binary.LittleEndian.PutUint32(uvRaw[i*8:], math.Float32bits(u.X))
		binary.LittleEndian.PutUint32(uvRaw[i*8+4:], math.Float32bits(u.Y))
	}
	uvAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(uvRaw, pbakeTargetArray),
		"componentType": pbakeCompFloat,
		"count":         len(uvs),
		"type":          "VEC2",
	})

	// Accessor 3: JOINTS_0 (UNSIGNED_SHORT VEC4)
	jRaw := make([]byte, len(joints)*8)
	for i, j := range joints {
		binary.LittleEndian.PutUint16(jRaw[i*8:], j[0])
		binary.LittleEndian.PutUint16(jRaw[i*8+2:], j[1])
		binary.LittleEndian.PutUint16(jRaw[i*8+4:], j[2])
		binary.LittleEndian.PutUint16(jRaw[i*8+6:], j[3])
	}
	jAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(jRaw, pbakeTargetArray),
		"componentType": pbakeCompUShort,
		"count":         len(joints),
		"type":          "VEC4",
	})

	// Accessor 4: WEIGHTS_0 (FLOAT VEC4)
	wRaw := make([]byte, len(weights)*16)
	for i, w := range weights {
		binary.LittleEndian.PutUint32(wRaw[i*16:], math.Float32bits(w.X))
		binary.LittleEndian.PutUint32(wRaw[i*16+4:], math.Float32bits(w.Y))
		binary.LittleEndian.PutUint32(wRaw[i*16+8:], math.Float32bits(w.Z))
		binary.LittleEndian.PutUint32(wRaw[i*16+12:], math.Float32bits(w.W))
	}
	wAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(wRaw, pbakeTargetArray),
		"componentType": pbakeCompFloat,
		"count":         len(weights),
		"type":          "VEC4",
	})

	// Accessor 5: INDICES
	idxRaw := make([]byte, len(indices)*2)
	for i, idx := range indices {
		binary.LittleEndian.PutUint16(idxRaw[i*2:], uint16(idx))
	}
	idxAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(idxRaw, pbakeTargetElements),
		"componentType": pbakeCompUShort,
		"count":         len(indices),
		"type":          "SCALAR",
	})

	// Accessor 6: InverseBindMatrices for Root (identity) and Arm (translate(0, -1, 0)).
	ibms := []math3d.Mat4{
		math3d.Mat4Identity(),
		math3d.Translate(math3d.Vec3{X: 0, Y: -1, Z: 0}),
	}
	ibmRaw := make([]byte, len(ibms)*64)
	for i, m := range ibms {
		for c := 0; c < 16; c++ {
			binary.LittleEndian.PutUint32(ibmRaw[i*64+c*4:], math.Float32bits(m[c]))
		}
	}
	ibmAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(ibmRaw, 0),
		"componentType": pbakeCompFloat,
		"count":         len(ibms),
		"type":          "MAT4",
	})

	// Accessor 7: Animation times [0.0, 1.0]
	times := []float32{0.0, 1.0}
	tRaw := make([]byte, len(times)*4)
	for i, ts := range times {
		binary.LittleEndian.PutUint32(tRaw[i*4:], math.Float32bits(ts))
	}
	tAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(tRaw, 0),
		"componentType": pbakeCompFloat,
		"count":         len(times),
		"type":          "SCALAR",
		"min":           []float32{0.0},
		"max":           []float32{1.0},
	})

	// Accessor 8: Animation rotations for Arm: identity -> +90 deg around Z.
	q0 := math3d.QuatIdentity()
	q1 := math3d.QuatFromAxisAngle(math3d.Vec3{X: 0, Y: 0, Z: 1}, float32(math.Pi/2))
	rots := []math3d.Quat{q0, q1}
	rRaw := make([]byte, len(rots)*16)
	for i, q := range rots {
		binary.LittleEndian.PutUint32(rRaw[i*16:], math.Float32bits(q.X))
		binary.LittleEndian.PutUint32(rRaw[i*16+4:], math.Float32bits(q.Y))
		binary.LittleEndian.PutUint32(rRaw[i*16+8:], math.Float32bits(q.Z))
		binary.LittleEndian.PutUint32(rRaw[i*16+12:], math.Float32bits(q.W))
	}
	rAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(rRaw, 0),
		"componentType": pbakeCompFloat,
		"count":         len(rots),
		"type":          "VEC4",
	})

	gltfDoc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, 2}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1}},
			{"name": "Arm", "translation": []float32{0, 1, 0}},
			{"name": "BarMesh", "mesh": 0, "skin": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Bar",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{
							"POSITION":   posAcc,
							"NORMAL":     normAcc,
							"TEXCOORD_0": uvAcc,
							"JOINTS_0":   jAcc,
							"WEIGHTS_0":  wAcc,
						},
						"indices":  idxAcc,
						"material": 0,
					},
				},
			},
		},
		"materials": []map[string]any{
			{
				"name": "BarMat",
				"pbrMetallicRoughness": map[string]any{
					"baseColorFactor": []float32{0.8, 0.2, 0.2, 1.0},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "BarSkin",
				"joints":              []int{0, 1},
				"inverseBindMatrices": ibmAcc,
			},
		},
		"animations": []map[string]any{
			{
				"name": "Bend",
				"samplers": []map[string]any{
					{"input": tAcc, "output": rAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
		},
		"accessors":   accs,
		"bufferViews": bvs,
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
	}

	jBytes, err := json.Marshal(gltfDoc)
	if err != nil {
		t.Fatalf("marshal test skinned glb: %v", err)
	}
	return packGLBBytes(jBytes, bin)
}

// pbakeTestRigidAnimatedGLB builds a rigid triangle whose node translates from (0, 2, 0) to (3, 4, 0) over 1.0s.
func pbakeTestRigidAnimatedGLB(t *testing.T) []byte {
	t.Helper()

	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	normals := []math3d.Vec3{
		{X: 0, Y: 0, Z: 1},
		{X: 0, Y: 0, Z: 1},
		{X: 0, Y: 0, Z: 1},
	}

	var bin []byte
	var bvs []map[string]any
	var accs []map[string]any

	appendBV := func(data []byte, target int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		bin = append(bin, data...)
		bv := map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(data)}
		if target != 0 {
			bv["target"] = target
		}
		idx := len(bvs)
		bvs = append(bvs, bv)
		return idx
	}

	posRaw := make([]byte, len(positions)*12)
	for i, p := range positions {
		binary.LittleEndian.PutUint32(posRaw[i*12:], math.Float32bits(p.X))
		binary.LittleEndian.PutUint32(posRaw[i*12+4:], math.Float32bits(p.Y))
		binary.LittleEndian.PutUint32(posRaw[i*12+8:], math.Float32bits(p.Z))
	}
	posAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(posRaw, pbakeTargetArray),
		"componentType": pbakeCompFloat,
		"count":         len(positions),
		"type":          "VEC3",
		"min":           []float32{0, 0, 0},
		"max":           []float32{1, 1, 0},
	})

	normRaw := make([]byte, len(normals)*12)
	for i, n := range normals {
		binary.LittleEndian.PutUint32(normRaw[i*12:], math.Float32bits(n.X))
		binary.LittleEndian.PutUint32(normRaw[i*12+4:], math.Float32bits(n.Y))
		binary.LittleEndian.PutUint32(normRaw[i*12+8:], math.Float32bits(n.Z))
	}
	normAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(normRaw, pbakeTargetArray),
		"componentType": pbakeCompFloat,
		"count":         len(normals),
		"type":          "VEC3",
	})

	times := []float32{0.0, 1.0}
	tRaw := make([]byte, 8)
	binary.LittleEndian.PutUint32(tRaw[0:], math.Float32bits(times[0]))
	binary.LittleEndian.PutUint32(tRaw[4:], math.Float32bits(times[1]))
	tAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(tRaw, 0),
		"componentType": pbakeCompFloat,
		"count":         2,
		"type":          "SCALAR",
		"min":           []float32{0.0},
		"max":           []float32{1.0},
	})

	trans := []math3d.Vec3{{X: 0, Y: 2, Z: 0}, {X: 3, Y: 4, Z: 0}}
	trRaw := make([]byte, 24)
	for i, v := range trans {
		binary.LittleEndian.PutUint32(trRaw[i*12:], math.Float32bits(v.X))
		binary.LittleEndian.PutUint32(trRaw[i*12+4:], math.Float32bits(v.Y))
		binary.LittleEndian.PutUint32(trRaw[i*12+8:], math.Float32bits(v.Z))
	}
	trAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    appendBV(trRaw, 0),
		"componentType": pbakeCompFloat,
		"count":         2,
		"type":          "VEC3",
	})

	gltfDoc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Mover", "mesh": 0, "translation": []float32{0, 2, 0}},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc, "NORMAL": normAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "Slide",
				"samplers": []map[string]any{
					{"input": tAcc, "output": trAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		},
		"accessors":   accs,
		"bufferViews": bvs,
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
	}
	jBytes, err := json.Marshal(gltfDoc)
	if err != nil {
		t.Fatalf("marshal test rigid glb: %v", err)
	}
	return packGLBBytes(jBytes, bin)
}

func TestPoseBakeSkinnedBar(t *testing.T) {
	inGLB := pbakeTestSkinnedBarGLB(t)

	// 1. Bake at t=0.0: bar stays vertical (maxY ~= 2.0, |X| <= 0.1).
	opts0 := DefaultPoseBakeOptions()
	opts0.Time = 0.0
	out0, rep0, err := BakePoseGLB(inGLB, opts0)
	if err != nil {
		t.Fatalf("BakePoseGLB(t=0): %v", err)
	}
	if rep0.Clip != "Bend" || math.Abs(rep0.ClipDuration-1.0) > 1e-4 || math.Abs(rep0.SampleTime-0.0) > 1e-4 {
		t.Fatalf("unexpected report at t=0: %+v", rep0)
	}
	if rep0.SkinnedPrimitives != 1 || rep0.RigidPrimitives != 0 {
		t.Fatalf("expected 1 skinned, 0 rigid primitives, got %d / %d", rep0.SkinnedPrimitives, rep0.RigidPrimitives)
	}
	if math.Abs(rep0.Bounds.Max[1]-2.0) > 1e-3 || math.Abs(rep0.Bounds.Max[0]) > 0.2 || math.Abs(rep0.Bounds.Min[0]) > 0.2 {
		t.Fatalf("t=0 bar should be vertical (maxY~=2, |X|<0.2), got bounds %+v", rep0.Bounds)
	}

	// Verify clean static GLB loads cleanly with no skins and no animations.
	doc0, err := gltf.Load(out0, nil)
	if err != nil {
		t.Fatalf("gltf.Load(out0): %v", err)
	}
	if len(doc0.Skins) != 0 {
		t.Errorf("expected 0 skins in baked static GLB, got %d", len(doc0.Skins))
	}
	if len(doc0.Animations) != 0 {
		t.Errorf("expected 0 animations in baked static GLB, got %d", len(doc0.Animations))
	}
	if len(doc0.Materials) != 1 || doc0.Materials[0].Name != "BarMat" {
		t.Errorf("expected BarMat material preserved, got %+v", doc0.Materials)
	}
	if len(doc0.Meshes) != 1 || len(doc0.Meshes[0].Primitives) != 1 {
		t.Fatalf("expected 1 mesh with 1 primitive, got %d meshes", len(doc0.Meshes))
	}
	if len(doc0.Meshes[0].Primitives[0].Tangents) != len(doc0.Meshes[0].Primitives[0].Positions) {
		t.Errorf("expected recalculated tangents on baked primitive, got %d", len(doc0.Meshes[0].Primitives[0].Tangents))
	}

	// 2. Bake at t=1.0: top ring bends 90 deg around +Z (from (0, 2, 0) to (-1, 1, 0)).
	opts1 := DefaultPoseBakeOptions()
	opts1.Time = 1.0
	out1, rep1, err := BakePoseGLB(inGLB, opts1)
	if err != nil {
		t.Fatalf("BakePoseGLB(t=1): %v", err)
	}
	if rep1.Bounds.Min[0] > -0.9 {
		t.Errorf("t=1 bar should bend horizontally to X <= -0.9, got minX=%.4f", rep1.Bounds.Min[0])
	}
	if rep1.Bounds.Max[1] > 1.25 {
		t.Errorf("t=1 bar maxY should drop near 1.1, got maxY=%.4f", rep1.Bounds.Max[1])
	}

	// 3. -ratio 1.0 and -frame 30 -fps 30 produce identical output to -time 1.0.
	optsRatio := DefaultPoseBakeOptions()
	optsRatio.Ratio = 1.0
	outRatio, repRatio, err := BakePoseGLB(inGLB, optsRatio)
	if err != nil {
		t.Fatalf("BakePoseGLB(ratio=1): %v", err)
	}
	if !bytes.Equal(out1, outRatio) {
		t.Errorf("ratio=1.0 output differs from time=1.0 output")
	}
	if math.Abs(repRatio.SampleTime-1.0) > 1e-4 {
		t.Errorf("ratio=1.0 sampleTime = %v, want 1.0", repRatio.SampleTime)
	}

	optsFrame := DefaultPoseBakeOptions()
	optsFrame.Frame = 30
	optsFrame.FPS = 30
	outFrame, repFrame, err := BakePoseGLB(inGLB, optsFrame)
	if err != nil {
		t.Fatalf("BakePoseGLB(frame=30, fps=30): %v", err)
	}
	if !bytes.Equal(out1, outFrame) {
		t.Errorf("frame=30 fps=30 output differs from time=1.0 output")
	}
	if math.Abs(repFrame.SampleTime-1.0) > 1e-4 {
		t.Errorf("frame=30 sampleTime = %v, want 1.0", repFrame.SampleTime)
	}
}

func TestPoseBakeRigidAndGroundCenter(t *testing.T) {
	inGLB := pbakeTestRigidAnimatedGLB(t)

	// Mid-clip (ratio=0.5): translation is (1.5, 3.0, 0), so min=(1.5, 3.0, 0), max=(2.5, 4.0, 0).
	opts := DefaultPoseBakeOptions()
	opts.Ratio = 0.5
	_, rep, err := BakePoseGLB(inGLB, opts)
	if err != nil {
		t.Fatalf("BakePoseGLB rigid: %v", err)
	}
	if rep.RigidPrimitives != 1 || rep.SkinnedPrimitives != 0 {
		t.Fatalf("expected 1 rigid, 0 skinned, got %d / %d", rep.RigidPrimitives, rep.SkinnedPrimitives)
	}
	if math.Abs(rep.Bounds.Min[0]-1.5) > 1e-3 || math.Abs(rep.Bounds.Min[1]-3.0) > 1e-3 {
		t.Fatalf("unexpected rigid bounds at ratio=0.5: %+v", rep.Bounds)
	}

	// Ground + CenterXZ snaps minY to 0 and centers XZ around 0.
	opts.Ground = true
	opts.CenterXZ = true
	outGrounded, repG, err := BakePoseGLB(inGLB, opts)
	if err != nil {
		t.Fatalf("BakePoseGLB grounded: %v", err)
	}
	if math.Abs(repG.Bounds.Min[1]) > 1e-5 {
		t.Errorf("grounded minY = %v, want 0", repG.Bounds.Min[1])
	}
	centerX := (repG.Bounds.Min[0] + repG.Bounds.Max[0]) * 0.5
	centerZ := (repG.Bounds.Min[2] + repG.Bounds.Max[2]) * 0.5
	if math.Abs(centerX) > 1e-5 || math.Abs(centerZ) > 1e-5 {
		t.Errorf("centered XZ = (%v, %v), want (0, 0)", centerX, centerZ)
	}

	doc, err := gltf.Load(outGrounded, nil)
	if err != nil {
		t.Fatalf("gltf.Load(outGrounded): %v", err)
	}
	if len(doc.Animations) != 0 || len(doc.Skins) != 0 {
		t.Errorf("expected static mesh with 0 skins and 0 animations")
	}

	// Baking a GLB with no animations succeeds cleanly in rest/bind pose.
	_, repStatic, err := BakePoseGLB(outGrounded, DefaultPoseBakeOptions())
	if err != nil {
		t.Fatalf("BakePoseGLB static rest pose: %v", err)
	}
	if repStatic.Clip != "" || repStatic.ClipDuration != 0 || repStatic.SampleTime != 0 || repStatic.VerticesBaked == 0 {
		t.Fatalf("unexpected static rest pose report: %+v", repStatic)
	}
}

func TestPoseBakeDeterminism(t *testing.T) {
	inGLB := pbakeTestSkinnedBarGLB(t)
	opts := DefaultPoseBakeOptions()
	opts.Ratio = 0.5
	opts.Ground = true
	opts.CenterXZ = true

	a, _, err := BakePoseGLB(inGLB, opts)
	if err != nil {
		t.Fatalf("first bake: %v", err)
	}
	b, _, err := BakePoseGLB(inGLB, opts)
	if err != nil {
		t.Fatalf("second bake: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("BakePoseGLB output is not byte-deterministic")
	}
}

func TestPoseBakeErrors(t *testing.T) {
	inGLB := pbakeTestSkinnedBarGLB(t)

	// Unknown clip name.
	opts := DefaultPoseBakeOptions()
	opts.Clip = "DoesNotExist"
	if _, _, err := BakePoseGLB(inGLB, opts); err == nil {
		t.Error("expected error for unknown clip")
	}

	// Ratio > 1.
	opts = DefaultPoseBakeOptions()
	opts.Ratio = 1.5
	if _, _, err := BakePoseGLB(inGLB, opts); err == nil {
		t.Error("expected error for ratio > 1")
	}

	// Invalid GLB bytes.
	if _, _, err := BakePoseGLB([]byte("not a glb"), DefaultPoseBakeOptions()); err == nil {
		t.Error("expected error for invalid GLB")
	}
}

// pbakTestRigidTransRotGLB builds a single CCW triangle on the XY plane whose
// node translates (0,0,0)->(4,0,0) and rotates 0->180 deg around +Y over [0,1]s.
// Its source normals are intentionally inverted (0,0,-1) to exercise RecalcNormals.
func pbakTestRigidTransRotGLB(t *testing.T) []byte {
	t.Helper()

	var bin []byte
	var views []map[string]any
	var accs []map[string]any

	addBuf := func(raw []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		bin = append(bin, raw...)
		idx := len(views)
		views = append(views, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(raw),
		})
		return idx
	}
	addFloats := func(vals []float32, accType string, minV, maxV []float32) int {
		raw := make([]byte, len(vals)*4)
		for i, v := range vals {
			binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
		}
		bv := addBuf(raw)
		count := len(vals)
		switch accType {
		case "VEC3":
			count /= 3
		case "VEC4":
			count /= 4
		}
		acc := map[string]any{
			"bufferView":    bv,
			"componentType": 5126,
			"count":         count,
			"type":          accType,
		}
		if len(minV) > 0 {
			acc["min"] = minV
			acc["max"] = maxV
		}
		idx := len(accs)
		accs = append(accs, acc)
		return idx
	}

	// CCW triangle in XY plane: geometric normal is (0, 0, +1).
	posAcc := addFloats([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 1, 0,
	}, "VEC3", []float32{0, 0, 0}, []float32{1, 1, 0})
	// Deliberately flipped source normals (0, 0, -1).
	normAcc := addFloats([]float32{
		0, 0, -1,
		0, 0, -1,
		0, 0, -1,
	}, "VEC3", nil, nil)

	idxRaw := make([]byte, 6)
	binary.LittleEndian.PutUint16(idxRaw[0:], 0)
	binary.LittleEndian.PutUint16(idxRaw[2:], 1)
	binary.LittleEndian.PutUint16(idxRaw[4:], 2)
	idxBV := addBuf(idxRaw)
	idxAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    idxBV,
		"componentType": 5123,
		"count":         3,
		"type":          "SCALAR",
	})

	timeAcc := addFloats([]float32{0, 1}, "SCALAR", []float32{0}, []float32{1})
	transAcc := addFloats([]float32{
		0, 0, 0,
		4, 0, 0,
	}, "VEC3", nil, nil)
	// Rotate around +Y: 0 deg at t=0 -> 180 deg at t=1 (at t=0.5 SLERP gives 90 deg around +Y).
	// Use 0 -> 120 deg? Note: 180 deg has q=(0,1,0,0), dot(q0,q1)=0 which is well-defined shortest arc;
	// at t=0.5, SLERP((0,0,0,1), (0,1,0,0), 0.5) = (0, sin(45), 0, cos(45)) = +90 deg around +Y.
	rotAcc := addFloats([]float32{
		0, 0, 0, 1,
		0, 1, 0, 0,
	}, "VEC4", nil, nil)

	gltfDoc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes": []any{
			map[string]any{
				"name": "SpinTri",
				"mesh": 0,
			},
		},
		"meshes": []any{
			map[string]any{
				"name": "SpinTriMesh",
				"primitives": []any{
					map[string]any{
						"attributes": map[string]int{
							"POSITION": posAcc,
							"NORMAL":   normAcc,
						},
						"indices": idxAcc,
					},
				},
			},
		},
		"animations": []any{
			map[string]any{
				"name": "MoveSpin",
				"samplers": []any{
					map[string]any{"input": timeAcc, "output": transAcc, "interpolation": "LINEAR"},
					map[string]any{"input": timeAcc, "output": rotAcc, "interpolation": "LINEAR"},
				},
				"channels": []any{
					map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					map[string]any{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				},
			},
		},
		"accessors":   accs,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
	}
	jBytes, err := json.Marshal(gltfDoc)
	if err != nil {
		t.Fatalf("marshal rigid trans+rot glb: %v", err)
	}
	return packGLBBytes(jBytes, bin)
}

// pbakTestMorphedGLB builds a single triangle with 1 morph target that lifts
// vertex 2 by (0, 2, 0), driven by an animated "weights" channel 0.0 -> 1.0 over [0, 1]s.
func pbakTestMorphedGLB(t *testing.T) []byte {
	t.Helper()

	var bin []byte
	var views []map[string]any
	var accs []map[string]any

	addBuf := func(raw []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		bin = append(bin, raw...)
		idx := len(views)
		views = append(views, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(raw),
		})
		return idx
	}
	addFloats := func(vals []float32, accType string, minV, maxV []float32) int {
		raw := make([]byte, len(vals)*4)
		for i, v := range vals {
			binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
		}
		bv := addBuf(raw)
		count := len(vals)
		if accType == "VEC3" {
			count /= 3
		}
		acc := map[string]any{
			"bufferView":    bv,
			"componentType": 5126,
			"count":         count,
			"type":          accType,
		}
		if len(minV) > 0 {
			acc["min"] = minV
			acc["max"] = maxV
		}
		idx := len(accs)
		accs = append(accs, acc)
		return idx
	}

	posAcc := addFloats([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 1, 0,
	}, "VEC3", []float32{0, 0, 0}, []float32{1, 1, 0})
	normAcc := addFloats([]float32{
		0, 0, 1,
		0, 0, 1,
		0, 0, 1,
	}, "VEC3", nil, nil)
	targetPosAcc := addFloats([]float32{
		0, 0, 0,
		0, 0, 0,
		0, 2, 0,
	}, "VEC3", []float32{0, 0, 0}, []float32{0, 2, 0})

	idxRaw := make([]byte, 6)
	binary.LittleEndian.PutUint16(idxRaw[0:], 0)
	binary.LittleEndian.PutUint16(idxRaw[2:], 1)
	binary.LittleEndian.PutUint16(idxRaw[4:], 2)
	idxBV := addBuf(idxRaw)
	idxAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    idxBV,
		"componentType": 5123,
		"count":         3,
		"type":          "SCALAR",
	})

	timeAcc := addFloats([]float32{0, 1}, "SCALAR", []float32{0}, []float32{1})
	weightAcc := addFloats([]float32{0, 1}, "SCALAR", nil, nil)

	gltfDoc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes": []any{
			map[string]any{
				"name": "MorphNode",
				"mesh": 0,
			},
		},
		"meshes": []any{
			map[string]any{
				"name":    "MorphMesh",
				"weights": []float32{0},
				"primitives": []any{
					map[string]any{
						"attributes": map[string]int{
							"POSITION": posAcc,
							"NORMAL":   normAcc,
						},
						"indices": idxAcc,
						"targets": []any{
							map[string]int{
								"POSITION": targetPosAcc,
							},
						},
					},
				},
			},
		},
		"animations": []any{
			map[string]any{
				"name": "Stretch",
				"samplers": []any{
					map[string]any{"input": timeAcc, "output": weightAcc, "interpolation": "LINEAR"},
				},
				"channels": []any{
					map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "weights"}},
				},
			},
		},
		"accessors":   accs,
		"bufferViews": views,
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
	}
	jBytes, err := json.Marshal(gltfDoc)
	if err != nil {
		t.Fatalf("marshal morphed glb: %v", err)
	}
	return packGLBBytes(jBytes, bin)
}

func TestPoseBakeRigidTranslationAndRotation(t *testing.T) {
	inGLB := pbakTestRigidTransRotGLB(t)

	// At t=0.5: translation=(2,0,0), rotation=+90 deg around +Y.
	// Local (0,0,0) -> (2,0,0)
	// Local (1,0,0) -> (0,0,-1) + (2,0,0) = (2,0,-1)
	// Local (0,1,0) -> (0,1,0)  + (2,0,0) = (2,1,0)
	opts := DefaultPoseBakeOptions()
	opts.Clip = "MoveSpin"
	opts.Time = 0.5
	out, rep, err := BakePoseGLB(inGLB, opts)
	if err != nil {
		t.Fatalf("BakePoseGLB(MoveSpin, t=0.5): %v", err)
	}
	if rep.Primitives != 1 || rep.RigidPrimitives != 1 || rep.SkinnedPrimitives != 0 || rep.MorphedPrimitives != 0 {
		t.Fatalf("unexpected primitive counts: %+v", rep)
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 0 || len(doc.Skins) != 0 {
		t.Fatalf("expected 0 animations and 0 skins, got %d / %d", len(doc.Animations), len(doc.Skins))
	}
	got := doc.Meshes[0].Primitives[0].Positions
	want := []math3d.Vec3{
		{X: 2, Y: 0, Z: 0},
		{X: 2, Y: 0, Z: -1},
		{X: 2, Y: 1, Z: 0},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d positions, want %d", len(got), len(want))
	}
	for i := range want {
		if math.Abs(float64(got[i].X-want[i].X)) > 1e-4 ||
			math.Abs(float64(got[i].Y-want[i].Y)) > 1e-4 ||
			math.Abs(float64(got[i].Z-want[i].Z)) > 1e-4 {
			t.Errorf("pos[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestPoseBakeMorphedMesh(t *testing.T) {
	inGLB := pbakTestMorphedGLB(t)

	// At t=0.5: weight=0.5, vertex 2 moves from (0,1,0) to (0, 1 + 0.5*2, 0) = (0,2,0).
	opts := DefaultPoseBakeOptions()
	opts.Clip = "Stretch"
	opts.Time = 0.5
	out, rep, err := BakePoseGLB(inGLB, opts)
	if err != nil {
		t.Fatalf("BakePoseGLB(Stretch, t=0.5): %v", err)
	}
	if rep.MorphedPrimitives != 1 || rep.Primitives != 1 {
		t.Fatalf("expected 1 morphed primitive, got %+v", rep)
	}
	if math.Abs(rep.Bounds.Max[1]-2.0) > 1e-4 {
		t.Fatalf("expected maxY=2.0 at t=0.5, got %v", rep.Bounds.Max[1])
	}

	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 0 || len(doc.Skins) != 0 {
		t.Fatalf("expected 0 animations and 0 skins")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Targets) != 0 {
		t.Fatalf("expected 0 morph targets in baked static GLB, got %d", len(prim.Targets))
	}
	if math.Abs(float64(prim.Positions[2].Y-2.0)) > 1e-4 {
		t.Errorf("vertex 2 Y = %v, want 2.0", prim.Positions[2].Y)
	}
}

func TestPoseBakeFrameEquivalenceAndRecalcNormals(t *testing.T) {
	inGLB := pbakTestRigidTransRotGLB(t)

	// 1. -frame 15 -fps 30 is byte-identical to -time 0.5.
	optsTime := DefaultPoseBakeOptions()
	optsTime.Time = 0.5
	outTime, _, err := BakePoseGLB(inGLB, optsTime)
	if err != nil {
		t.Fatalf("BakePoseGLB(time=0.5): %v", err)
	}

	optsFrame := DefaultPoseBakeOptions()
	optsFrame.Frame = 15
	optsFrame.FPS = 30
	outFrame, repFrame, err := BakePoseGLB(inGLB, optsFrame)
	if err != nil {
		t.Fatalf("BakePoseGLB(frame=15, fps=30): %v", err)
	}
	if !bytes.Equal(outTime, outFrame) {
		t.Errorf("frame=15 fps=30 output differs from time=0.5 output")
	}
	if math.Abs(repFrame.SampleTime-0.5) > 1e-5 {
		t.Errorf("sampleTime = %v, want 0.5", repFrame.SampleTime)
	}

	// 2. RecalcNormals recomputes smooth area-weighted normals from baked geometry.
	// At t=0.5 (+90 deg around +Y), local CCW geometric normal (0,0,+1) maps to (+1,0,0),
	// whereas the deliberately inverted source normal (0,0,-1) maps to (-1,0,0).
	docOrig, err := gltf.Load(outTime, nil)
	if err != nil {
		t.Fatalf("gltf.Load(outTime): %v", err)
	}
	for i, n := range docOrig.Meshes[0].Primitives[0].Normals {
		if math.Abs(float64(n.X-(-1))) > 1e-4 || math.Abs(float64(n.Y)) > 1e-4 || math.Abs(float64(n.Z)) > 1e-4 {
			t.Errorf("transformed original normal[%d] = %+v, want (-1,0,0)", i, n)
		}
	}

	optsRecalc := DefaultPoseBakeOptions()
	optsRecalc.Time = 0.5
	optsRecalc.RecalcNormals = true
	outRecalc, _, err := BakePoseGLB(inGLB, optsRecalc)
	if err != nil {
		t.Fatalf("BakePoseGLB(RecalcNormals): %v", err)
	}
	docRecalc, err := gltf.Load(outRecalc, nil)
	if err != nil {
		t.Fatalf("gltf.Load(outRecalc): %v", err)
	}
	for i, n := range docRecalc.Meshes[0].Primitives[0].Normals {
		if math.Abs(float64(n.X-1)) > 1e-4 || math.Abs(float64(n.Y)) > 1e-4 || math.Abs(float64(n.Z)) > 1e-4 {
			t.Errorf("recalculated normal[%d] = %+v, want (+1,0,0)", i, n)
		}
	}
}
