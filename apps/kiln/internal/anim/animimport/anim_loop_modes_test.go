package animimport

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func aloopModesTestGLB(t *testing.T, withChild bool) []byte {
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
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)

	// 11 keyframes over [0, 1.0]s at 0.1s intervals.
	const n = 11
	times := make([]float32, n)
	rootTrans := make([]float32, n*3)
	rootRot := make([]float32, n*4)
	childTrans := make([]float32, n*3)

	for k := range n {
		u := float64(k) / float64(n-1)
		times[k] = float32(u)

		// Root moves forward along Z from 0 to 2.0 (non-looping translation).
		rootTrans[k*3+0] = float32(0.1 * math.Sin(u*math.Pi))
		rootTrans[k*3+1] = float32(0.0)
		rootTrans[k*3+2] = float32(2.0 * u)

		// Root yaw rotates from 0 deg to 60 deg (non-looping rotation).
		ang := (60.0 * u) * (math.Pi / 180.0)
		rootRot[k*4+0] = 0
		rootRot[k*4+1] = float32(math.Sin(ang * 0.5))
		rootRot[k*4+2] = 0
		rootRot[k*4+3] = float32(math.Cos(ang * 0.5))

		// Child moves along X from 1.0 to 3.0 (non-looping).
		childTrans[k*3+0] = float32(1.0 + 2.0*u)
		childTrans[k*3+1] = 0
		childTrans[k*3+2] = 0
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	rtAcc := addFloatAcc(rootTrans, "VEC3", 3, false)
	rrAcc := addFloatAcc(rootRot, "VEC4", 4, false)

	nodes := []map[string]any{
		{"name": "Root", "mesh": 0},
	}
	samplers := []map[string]any{
		{"input": tAcc, "output": rtAcc, "interpolation": "LINEAR"},
		{"input": tAcc, "output": rrAcc, "interpolation": "LINEAR"},
	}
	channels := []map[string]any{
		{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
		{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
	}

	if withChild {
		ctAcc := addFloatAcc(childTrans, "VEC3", 3, false)
		nodes[0]["children"] = []int{1}
		nodes = append(nodes, map[string]any{"name": "Arm"})
		samplers = append(samplers, map[string]any{"input": tAcc, "output": ctAcc, "interpolation": "LINEAR"})
		channels = append(channels, map[string]any{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}})
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  nodes,
		"meshes": []map[string]any{{
			"name":       "Mesh",
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": posAcc}}},
		}},
		"animations": []map[string]any{
			{
				"name":     "walk",
				"samplers": samplers,
				"channels": channels,
			},
			{
				"name":     "idle",
				"samplers": samplers,
				"channels": channels,
			},
		},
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
	return out
}

// aloopModesClose closes the GLB's clips with opts and returns the report and the output document.
func aloopModesClose(t *testing.T, glb []byte, opts AnimLoopOptions) ([]AnimLoopReport, *gltf.Document) {
	t.Helper()
	out, reps, err := CloseAnimLoops(glb, opts)
	if err != nil {
		t.Fatalf("CloseAnimLoops %+v: %v", opts, err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	return reps, doc
}

func aloopModesAngle(ch gltf.AnimationChannel, a, b int) float64 {
	return aloopQuatAngleDeg(aloopReadQuat(ch.Values, a*4), aloopReadQuat(ch.Values, b*4))
}

func TestAnimLoopTailMode(t *testing.T) {
	reps, doc := aloopModesClose(t, aloopModesTestGLB(t, false), AnimLoopOptions{Mode: "tail", BlendPct: 0.25, Clip: "walk"})
	if len(reps) != 1 || reps[0].Clip != "walk" || reps[0].Mode != "tail" || reps[0].MaxPosSeamErrBefore < 1.9 || !reps[0].IsSeamlessAfter {
		t.Fatalf("unexpected report: %+v", reps)
	}
	for _, ch := range doc.Animations[0].Channels {
		n, s := len(ch.Times), ch.Stride
		if n != 11 {
			t.Fatalf("tail mode changed the key count to %d", n)
		}
		switch ch.Path {
		case gltf.PathTranslation:
			for c := range 3 {
				if math.Abs(float64(ch.Values[(n-1)*s+c]-ch.Values[c])) > 1e-5 || math.Abs(float64(ch.Values[c])) > 1e-6 {
					t.Fatalf("tail mode: start %v end %v", ch.Values[:3], ch.Values[(n-1)*s:])
				}
			}
			// t=0.5 lies before the blend window [0.75, 1.0] and keeps z=1.0.
			if math.Abs(float64(ch.Values[5*s+2])-1.0) > 1e-5 {
				t.Fatalf("tail mode altered a key outside the blend window: z=%v", ch.Values[5*s+2])
			}
		case gltf.PathRotation:
			if ang := aloopModesAngle(ch, 0, n-1); ang > 1e-3 {
				t.Fatalf("tail mode left a rotation seam of %v deg", ang)
			}
		}
	}
}

func TestAnimLoopSymmetricModeByIndex(t *testing.T) {
	reps, doc := aloopModesClose(t, aloopModesTestGLB(t, false), AnimLoopOptions{Mode: "symmetric", BlendPct: 0.4, Clip: "0"})
	if len(reps) != 1 || reps[0].Clip != "walk" || !reps[0].IsSeamlessAfter {
		t.Fatalf("unexpected report: %+v", reps)
	}
	for _, ch := range doc.Animations[0].Channels {
		n, s := len(ch.Times), ch.Stride
		switch ch.Path {
		case gltf.PathTranslation:
			// Start z was 0 and end z 2, so both ends meet at 1.
			if math.Abs(float64(ch.Values[2])-1.0) > 1e-5 || math.Abs(float64(ch.Values[(n-1)*s+2])-1.0) > 1e-5 {
				t.Fatalf("symmetric ends z = %v and %v, want 1", ch.Values[2], ch.Values[(n-1)*s+2])
			}
		case gltf.PathRotation:
			// Start yaw was 0 and end yaw 60 degrees, so both ends meet at 30 degrees.
			half := 15.0 * math.Pi / 180
			want := aloopQuat{Y: math.Sin(half), W: math.Cos(half)}
			for _, k := range []int{0, n - 1} {
				if ang := aloopQuatAngleDeg(aloopReadQuat(ch.Values, k*4), want); ang > 1e-2 {
					t.Fatalf("symmetric key %d is %v deg off 30 deg yaw", k, ang)
				}
			}
		}
	}
}

func TestAnimLoopSnapKeepsRootTranslation(t *testing.T) {
	_, doc := aloopModesClose(t, aloopModesTestGLB(t, true), AnimLoopOptions{Mode: "snap", Clip: "walk", KeepRootTranslation: true})
	for _, ch := range doc.Animations[0].Channels {
		n, s := len(ch.Times), ch.Stride
		switch {
		case ch.TargetNode == 0 && ch.Path == gltf.PathTranslation:
			if math.Abs(float64(ch.Values[(n-1)*s+2])-2.0) > 1e-5 {
				t.Fatalf("root translation was closed: end z = %v, want 2", ch.Values[(n-1)*s+2])
			}
		case ch.TargetNode == 0 && ch.Path == gltf.PathRotation:
			if ang := aloopModesAngle(ch, 0, n-1); ang > 1e-3 {
				t.Fatalf("root rotation not closed: %v deg", ang)
			}
		case ch.TargetNode == 1 && ch.Path == gltf.PathTranslation:
			// Snap copies the first key (x=1) to the last and leaves the one before it (x=2.8).
			if math.Abs(float64(ch.Values[(n-1)*s])-1.0) > 1e-5 || math.Abs(float64(ch.Values[(n-2)*s])-2.8) > 1e-5 {
				t.Fatalf("child keys x = %v, %v; want 2.8, 1", ch.Values[(n-2)*s], ch.Values[(n-1)*s])
			}
		}
	}

	// -root-node picks the kept node by name: keeping Arm closes Root's translation instead.
	_, doc = aloopModesClose(t, aloopModesTestGLB(t, true), AnimLoopOptions{Mode: "snap", Clip: "walk", KeepRootTranslation: true, RootNode: "Arm"})
	for _, ch := range doc.Animations[0].Channels {
		n, s := len(ch.Times), ch.Stride
		if ch.Path != gltf.PathTranslation {
			continue
		}
		closed := math.Abs(float64(ch.Values[(n-1)*s+2]-ch.Values[2])) < 1e-5 && math.Abs(float64(ch.Values[(n-1)*s]-ch.Values[0])) < 1e-5
		if closed != (ch.TargetNode == 0) {
			t.Fatalf("node %d translation closed=%t with -root-node Arm", ch.TargetNode, closed)
		}
	}
}

func TestAnimLoopAllClips(t *testing.T) {
	reps, doc := aloopModesClose(t, aloopModesTestGLB(t, false), AnimLoopOptions{All: true})
	if len(reps) != 2 || reps[0].Clip != "walk" || reps[1].Clip != "idle" || reps[0].Mode != "" {
		t.Fatalf("unexpected reports: %+v", reps)
	}
	for _, r := range reps {
		if !r.IsSeamlessAfter {
			t.Fatalf("clip %q not closed: %+v", r.Clip, r)
		}
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("got %d clips, want 2", len(doc.Animations))
	}
}

func TestAnimLoopModeOptionErrors(t *testing.T) {
	glb := aloopModesTestGLB(t, false)
	for _, opts := range []AnimLoopOptions{
		{Mode: "bounce"},
		{All: true, Clip: "walk"},
		{Clip: "7"},
	} {
		if _, _, err := CloseAnimLoops(glb, opts); err == nil {
			t.Errorf("%+v: want an error", opts)
		}
	}
	if _, _, err := CloseAnimLoop(glb, AnimLoopOptions{All: true}); err == nil {
		t.Error("CloseAnimLoop with All: want an error")
	}
}
