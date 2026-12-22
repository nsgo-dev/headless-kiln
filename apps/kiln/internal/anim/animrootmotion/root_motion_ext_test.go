package animrootmotion

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// buildRootMotionTestGLB constructs a valid skinned .glb with either [Hips -> Spine] or [Root -> Hips -> Spine],
// plus a mesh with morph targets and the given animation clips.
func buildRootMotionTestGLB(t *testing.T, hipsName string, withRoot bool, cyclicSpine bool, vx, vz, bounceY, yawTotalDeg, duration float64, nKeys int) []byte {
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

	posAcc := addFloatAcc([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 1, 0,
	}, "VEC3", 3, true)
	ibm := []float32{
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	var nodes []map[string]any
	var sceneRoots []int
	hipsIdx := 0
	spineIdx := 1
	meshIdx := 2
	if withRoot {
		hipsIdx = 1
		spineIdx = 2
		meshIdx = 3
		nodes = []map[string]any{
			{"name": "Root", "children": []int{hipsIdx}},
			{"name": hipsName, "translation": []float32{0, 0.9, 0}, "children": []int{spineIdx}},
			{"name": "Spine", "translation": []float32{0, 0.3, 0}},
			{"name": "Body", "mesh": 0, "skin": 0},
		}
		sceneRoots = []int{0, meshIdx}
	} else {
		nodes = []map[string]any{
			{"name": hipsName, "translation": []float32{0, 0.9, 0}, "children": []int{spineIdx}},
			{"name": "Spine", "translation": []float32{0, 0.3, 0}},
			{"name": "Body", "mesh": 0, "skin": 0},
		}
		sceneRoots = []int{hipsIdx, meshIdx}
	}

	times := make([]float32, nKeys)
	hipsPos := make([]float32, 0, nKeys*3)
	hipsRot := make([]float32, 0, nKeys*4)
	spineRot := make([]float32, 0, nKeys*4)
	yawTotalRad := yawTotalDeg * math.Pi / 180.0
	for k := range nKeys {
		u := float64(k) / float64(nKeys-1)
		ts := u * duration
		times[k] = float32(ts)
		y := 0.9 + bounceY*math.Sin(u*math.Pi)
		hipsPos = append(hipsPos, float32(vx*ts), float32(y), float32(vz*ts))

		q := animcore.RotY(u * yawTotalRad).Mul(animcore.RotX(0.08 * math.Sin(u*math.Pi))).Norm()
		hipsRot = append(hipsRot, q.X, q.Y, q.Z, q.W)

		var sqAngle float64
		if cyclicSpine {
			sqAngle = 0.25 * math.Sin(u*2*math.Pi)
		} else {
			sqAngle = 0.5 * u
		}
		sq := animcore.RotX(sqAngle).Norm()
		spineRot = append(spineRot, sq.X, sq.Y, sq.Z, sq.W)
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	hpAcc := addFloatAcc(hipsPos, "VEC3", 3, false)
	hrAcc := addFloatAcc(hipsRot, "VEC4", 4, false)
	srAcc := addFloatAcc(spineRot, "VEC4", 4, false)

	gltfDoc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": sceneRoots}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"name": "Tri", "primitives": []map[string]any{{"attributes": map[string]any{"POSITION": posAcc}}}}},
		"skins":       []map[string]any{{"joints": []int{hipsIdx, spineIdx}, "inverseBindMatrices": ibmAcc}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
		"animations": []map[string]any{
			{
				"name": "walk_cycle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": hpAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": hrAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": srAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": hipsIdx, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": hipsIdx, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": spineIdx, "path": "rotation"}},
				},
			},
		},
	}
	jb, err := json.Marshal(gltfDoc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func TestRootMotionExtInPlace(t *testing.T) {
	glb := buildRootMotionTestGLB(t, "Hips", false, true, 1.5, 3.0, 0.12, 60.0, 1.0, 11)

	outGLB, manifest, err := ProcessGLBRootMotion(glb, RootMotionExtOptions{
		Mode:    RootMotionExtInPlace,
		LockXZ:  true,
		LockY:   false,
		LockYaw: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Mode != RootMotionExtInPlace || manifest.RootBone != "Hips" {
		t.Fatalf("unexpected manifest header: %+v", manifest)
	}
	if !manifest.IsCyclicLoop {
		t.Errorf("expected cyclic walk clip to report isCyclicLoop=true")
	}

	// Reload output GLB and verify Hips has ~0 XZ displacement while preserving Y bounce.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("reload output GLB: %v", err)
	}
	if len(doc.Animations) != 1 {
		t.Fatalf("want 1 animation, got %d", len(doc.Animations))
	}
	var posCh *gltf.AnimationChannel
	for i := range doc.Animations[0].Channels {
		ch := &doc.Animations[0].Channels[i]
		if doc.Nodes[ch.TargetNode].Name == "Hips" && ch.Path == gltf.PathTranslation {
			posCh = ch
			break
		}
	}
	if posCh == nil {
		t.Fatal("missing Hips translation channel in output GLB")
	}
	maxY := float32(0)
	for k := range len(posCh.Times) {
		x, y, z := posCh.Values[k*3], posCh.Values[k*3+1], posCh.Values[k*3+2]
		if math.Abs(float64(x)) > 1e-4 || math.Abs(float64(z)) > 1e-4 {
			t.Errorf("frame %d: expected Hips XZ ~0, got (%g, %g, %g)", k, x, y, z)
		}
		if y > maxY {
			maxY = y
		}
	}
	if maxY < 1.01 {
		t.Errorf("expected Hips Y bounce preserved (>= 1.01), got maxY=%g", maxY)
	}

	// Now test with LockY=true and LockYaw=true: Y stays constant at 0.9 and yaw stays ~0.
	outLocked, _, err := ProcessGLBRootMotion(glb, RootMotionExtOptions{
		Mode:    RootMotionExtInPlace,
		LockXZ:  true,
		LockY:   true,
		LockYaw: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	docLocked, err := gltf.Load(outLocked, nil)
	if err != nil {
		t.Fatalf("reload locked GLB: %v", err)
	}
	for _, ch := range docLocked.Animations[0].Channels {
		if docLocked.Nodes[ch.TargetNode].Name != "Hips" {
			continue
		}
		if ch.Path == gltf.PathTranslation {
			for k := range len(ch.Times) {
				y := ch.Values[k*3+1]
				if math.Abs(float64(y)-0.9) > 1e-4 {
					t.Errorf("frame %d: expected locked Y=0.9, got %g", k, y)
				}
			}
		}
		if ch.Path == gltf.PathRotation {
			for k := range len(ch.Times) {
				q := animbvh.ReadQuat(ch.Values, k)
				yawDeg := ExtractYaw(q) * 180.0 / math.Pi
				if math.Abs(yawDeg) > 0.5 {
					t.Errorf("frame %d: expected locked yaw ~0, got %g deg", k, yawDeg)
				}
			}
		}
	}
}

func TestRootMotionExtExtract(t *testing.T) {
	glb := buildRootMotionTestGLB(t, "Hips", false, false, 1.5, 3.0, 0.12, 90.0, 1.0, 11)

	outGLB, manifest, err := ProcessGLBRootMotion(glb, RootMotionExtOptions{
		Mode:    RootMotionExtExtract,
		LockXZ:  true,
		LockY:   false,
		LockYaw: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !manifest.RootCreated || manifest.TargetRootBone != "Root" {
		t.Fatalf("expected new Root bone created, got created=%v target=%q", manifest.RootCreated, manifest.TargetRootBone)
	}
	if manifest.IsCyclicLoop {
		t.Errorf("non-cyclic spine clip should report isCyclicLoop=false")
	}

	origDoc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("reload extract GLB: %v", err)
	}

	rootIdx, hipsIdx := -1, -1
	for i, nd := range outDoc.Nodes {
		if nd.Name == "Root" {
			rootIdx = i
		}
		if nd.Name == "Hips" {
			hipsIdx = i
		}
	}
	if rootIdx < 0 || hipsIdx < 0 {
		t.Fatalf("expected both Root and Hips nodes, got root=%d hips=%d", rootIdx, hipsIdx)
	}

	var rootPosCh, rootRotCh, hipsPosCh *gltf.AnimationChannel
	for i := range outDoc.Animations[0].Channels {
		ch := &outDoc.Animations[0].Channels[i]
		if ch.TargetNode == rootIdx && ch.Path == gltf.PathTranslation {
			rootPosCh = ch
		}
		if ch.TargetNode == rootIdx && ch.Path == gltf.PathRotation {
			rootRotCh = ch
		}
		if ch.TargetNode == hipsIdx && ch.Path == gltf.PathTranslation {
			hipsPosCh = ch
		}
	}
	if rootPosCh == nil || rootRotCh == nil || hipsPosCh == nil {
		t.Fatalf("missing expected extracted channels: rootPos=%v rootRot=%v hipsPos=%v", rootPosCh != nil, rootRotCh != nil, hipsPosCh != nil)
	}

	// Verify Root stays strictly on ground plane (y=0) and carries full XZ travel & 90 deg yaw.
	n := len(rootPosCh.Times)
	for k := range n {
		rx, ry, rz := rootPosCh.Values[k*3], rootPosCh.Values[k*3+1], rootPosCh.Values[k*3+2]
		if math.Abs(float64(ry)) > 1e-5 {
			t.Errorf("frame %d: Root Y must be 0, got %g", k, ry)
		}
		u := float64(rootPosCh.Times[k])
		if math.Abs(float64(rx)-1.5*u) > 1e-3 || math.Abs(float64(rz)-3.0*u) > 1e-3 {
			t.Errorf("frame %d: Root XZ=(%g,%g), want (%g,%g)", k, rx, rz, 1.5*u, 3.0*u)
		}
		// Hips local XZ must be 0 while preserving Y bounce.
		hx, hy, hz := hipsPosCh.Values[k*3], hipsPosCh.Values[k*3+1], hipsPosCh.Values[k*3+2]
		if math.Abs(float64(hx)) > 1e-4 || math.Abs(float64(hz)) > 1e-4 {
			t.Errorf("frame %d: Hips local XZ must be 0, got (%g,%g)", k, hx, hz)
		}
		wantY := 0.9 + 0.12*math.Sin(u*math.Pi)
		if math.Abs(float64(hy)-wantY) > 1e-3 {
			t.Errorf("frame %d: Hips local Y=%g, want %g", k, hy, wantY)
		}
	}
	endYaw := ExtractYaw(animbvh.ReadQuat(rootRotCh.Values, n-1)) * 180.0 / math.Pi
	if math.Abs(endYaw-90.0) > 0.5 {
		t.Errorf("Root end yaw=%g deg, want 90 deg", endYaw)
	}

	// Verify combined world pose of Hips matches original GLB exactly on every frame.
	origTree := newGLTFNodeTree(origDoc)
	outTree := newGLTFNodeTree(outDoc)
	origClip := origDoc.Animations[0]
	outClip := outDoc.Animations[0]
	for k, ts := range rootPosCh.Times {
		lOrig := append(origTree.restLocal[:0:0], origTree.restLocal...)
		for _, ch := range origClip.Channels {
			v := animcore.SampleOrigChannelFlat(ch, ts)
			switch ch.Path {
			case gltf.PathTranslation:
				lOrig[ch.TargetNode].Pos.X, lOrig[ch.TargetNode].Pos.Y, lOrig[ch.TargetNode].Pos.Z = v[0], v[1], v[2]
			case gltf.PathRotation:
				lOrig[ch.TargetNode].Rot = animbvh.ReadQuat(v, 0).Norm()
			}
		}
		lOut := append(outTree.restLocal[:0:0], outTree.restLocal...)
		for _, ch := range outClip.Channels {
			v := animcore.SampleOrigChannelFlat(ch, ts)
			switch ch.Path {
			case gltf.PathTranslation:
				lOut[ch.TargetNode].Pos.X, lOut[ch.TargetNode].Pos.Y, lOut[ch.TargetNode].Pos.Z = v[0], v[1], v[2]
			case gltf.PathRotation:
				lOut[ch.TargetNode].Rot = animbvh.ReadQuat(v, 0).Norm()
			}
		}
		gOrig := origTree.Globals(lOrig)[0] // Hips was node 0 in origDoc
		gOut := outTree.Globals(lOut)[hipsIdx]
		if d := gOrig.Pos.Sub(gOut.Pos).Len(); d > 1e-4 {
			t.Errorf("frame %d: world Hips pos drifted by %g", k, d)
		}
	}

	// Re-running extract on a GLB that already has Root should reuse it (rootCreated=false).
	glbWithRoot := buildRootMotionTestGLB(t, "Hips", true, false, 1.0, 2.0, 0.1, 0, 1.0, 5)
	_, m2, err := ProcessGLBRootMotion(glbWithRoot, RootMotionExtOptions{
		Mode:   RootMotionExtExtract,
		LockXZ: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if m2.RootCreated || m2.TargetRootBone != "Root" {
		t.Errorf("expected existing Root reused, got created=%v target=%q", m2.RootCreated, m2.TargetRootBone)
	}
}

func TestRootMotionExtCurveAnalytical(t *testing.T) {
	// Constant analytical velocity: vx = 2.0 m/s, vz = 4.0 m/s, yawRate = 90 deg/s over 1.0 s.
	glb := buildRootMotionTestGLB(t, "mixamorig:Hips", false, true, 2.0, 4.0, 0.0, 90.0, 1.0, 11)

	outGLB, m, err := ProcessGLBRootMotion(glb, RootMotionExtOptions{
		Mode: RootMotionExtCurve,
	})
	if err != nil {
		t.Fatal(err)
	}
	if outGLB != nil {
		t.Fatalf("curve mode must be read-only and return nil GLB bytes, got %d bytes", len(outGLB))
	}
	if m.RootBone != "mixamorig:Hips" {
		t.Fatalf("expected DetectRigBoneMap auto-detection of mixamorig:Hips, got %q", m.RootBone)
	}
	wantSpeed := math.Hypot(2.0, 4.0)
	if math.Abs(m.TotalDistanceXZ-wantSpeed) > 1e-3 {
		t.Errorf("totalDistanceXZ=%g, want %g", m.TotalDistanceXZ, wantSpeed)
	}
	if math.Abs(m.NetDisplacement[0]-2.0) > 1e-3 || math.Abs(m.NetDisplacement[1]) > 1e-5 || math.Abs(m.NetDisplacement[2]-4.0) > 1e-3 {
		t.Errorf("netDisplacement=%v, want [2, 0, 4]", m.NetDisplacement)
	}
	if math.Abs(m.AvgSpeedXZ-wantSpeed) > 1e-3 || math.Abs(m.PeakSpeedXZ-wantSpeed) > 1e-3 {
		t.Errorf("avgSpeedXZ=%g peakSpeedXZ=%g, want %g", m.AvgSpeedXZ, m.PeakSpeedXZ, wantSpeed)
	}
	if math.Abs(m.TotalYawDeg-90.0) > 0.2 {
		t.Errorf("totalYawDeg=%g, want 90", m.TotalYawDeg)
	}
	if m.Frames != 11 || len(m.Samples) != 11 {
		t.Fatalf("frames=%d len(samples)=%d, want 11", m.Frames, len(m.Samples))
	}
	for k, s := range m.Samples {
		if math.Abs(s.Vel[0]-2.0) > 1e-3 || math.Abs(s.Vel[2]-4.0) > 1e-3 {
			t.Errorf("sample %d: vel=%v, want [2, 0, 4]", k, s.Vel)
		}
		if math.Abs(s.SpeedXZ-wantSpeed) > 1e-3 {
			t.Errorf("sample %d: speedXZ=%g, want %g", k, s.SpeedXZ, wantSpeed)
		}
		if math.Abs(s.YawRateDegPerSec-90.0) > 0.5 {
			t.Errorf("sample %d: yawRateDegPerSec=%g, want 90", k, s.YawRateDegPerSec)
		}
	}
}

func TestRootMotionExtExplicitBoneAndDeterminism(t *testing.T) {
	glb := buildRootMotionTestGLB(t, "CustomPelvis", false, true, 1.0, 2.0, 0.1, 45.0, 1.0, 9)

	opts := RootMotionExtOptions{
		Mode:     RootMotionExtExtract,
		RootBone: "CustomPelvis",
		LockXZ:   true,
		LockYaw:  true,
		FPS:      24,
	}
	out1, m1, err := ProcessGLBRootMotion(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	out2, m2, err := ProcessGLBRootMotion(glb, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatal("ProcessGLBRootMotion output GLB is not byte-deterministic")
	}
	j1, _ := json.Marshal(m1)
	j2, _ := json.Marshal(m2)
	if !bytes.Equal(j1, j2) {
		t.Fatal("ProcessGLBRootMotion curve manifest JSON is not deterministic")
	}

	// Missing bone returns a clear error.
	if _, _, err := ProcessGLBRootMotion(glb, RootMotionExtOptions{RootBone: "NoSuchBone"}); err == nil {
		t.Error("expected error for missing -root-bone")
	}
	// Missing clip returns a clear error.
	if _, _, err := ProcessGLBRootMotion(glb, RootMotionExtOptions{Clip: "NoSuchClip"}); err == nil {
		t.Error("expected error for missing -clip")
	}
}

// TestRootMotionExtUnwrapsFlips checks that every rotation channel ProcessGLBRootMotion writes takes the short way round between keys, the job clip rootmotion -fix-flips did, keeping each key's orientation.
func TestRootMotionExtUnwrapsFlips(t *testing.T) {
	glb := buildRootMotionTestGLB(t, "Hips", false, true, 1.5, 3.0, 0.12, 60.0, 1.0, 11)
	// Negate the spine's rotation keys 2 and 5 in the BIN chunk: the same orientations in the opposite hemisphere.
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	var doc struct {
		Animations []struct {
			Samplers []struct {
				Output int `json:"output"`
			} `json:"samplers"`
		} `json:"animations"`
		Accessors []struct {
			BufferView int `json:"bufferView"`
		} `json:"accessors"`
		BufferViews []struct {
			ByteOffset int `json:"byteOffset"`
		} `json:"bufferViews"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	bin := glb[20+jLen+8:]
	off := doc.BufferViews[doc.Accessors[doc.Animations[0].Samplers[2].Output].BufferView].ByteOffset
	for _, k := range []int{2, 5} {
		for m := range 4 {
			p := off + k*16 + m*4
			binary.LittleEndian.PutUint32(bin[p:], math.Float32bits(-math.Float32frombits(binary.LittleEndian.Uint32(bin[p:]))))
		}
	}

	// spineRot reads the spine's rotation keys from a written clip.
	spineRot := func(b []byte) []float32 {
		t.Helper()
		d, err := gltf.Load(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, ch := range d.Animations[0].Channels {
			if ch.TargetNode == 1 && ch.Path == gltf.PathRotation {
				return ch.Values
			}
		}
		t.Fatal("no spine rotation channel")
		return nil
	}
	for _, mode := range []string{RootMotionExtInPlace, RootMotionExtExtract} {
		out, _, err := ProcessGLBRootMotion(glb, RootMotionExtOptions{Mode: mode, LockXZ: true})
		if err != nil {
			t.Fatal(err)
		}
		before, after := make([]float32, 11*4), spineRot(out)
		for i := range before {
			before[i] = math.Float32frombits(binary.LittleEndian.Uint32(bin[off+i*4:]))
		}
		flips := 0
		for k := range len(after) / 4 {
			a := animcore.ReadQuat64(after, k)
			if b := animcore.ReadQuat64(before, k); math.Abs(math.Abs(a.Dot(b))-1) > 1e-6 {
				t.Errorf("%s: key %d changed orientation: %v -> %v", mode, k, b, a)
			}
			if k > 0 && animcore.ReadQuat64(after, k-1).Dot(a) < 0 {
				t.Errorf("%s: key %d is in the opposite hemisphere from key %d", mode, k, k-1)
			}
			if k > 0 && animcore.ReadQuat64(before, k-1).Dot(animcore.ReadQuat64(before, k)) < 0 {
				flips++
			}
		}
		if flips != 4 {
			t.Fatalf("the source has %d sign changes between keys, want 4, into and out of each negated key", flips)
		}
	}
}
