package clitests5

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// writeCylinderGLB writes a capped cylinder of radius r and length l with n sides, its axis along +Y through the origin, as a .glb with a socket_grip node at the origin.
func writeCylinderGLB(t *testing.T, path string, r, l float64, n int) {
	t.Helper()
	var pos []float32
	for _, y := range []float64{-l / 2, l / 2} {
		for i := range n {
			a := 2 * math.Pi * float64(i) / float64(n)
			pos = append(pos, float32(r*math.Cos(a)), float32(y), float32(r*math.Sin(a)))
		}
	}
	pos = append(pos, 0, float32(-l/2), 0, 0, float32(l/2), 0)
	bottom, top := uint32(2*n), uint32(2*n+1)
	var idx []uint32
	for i := range n {
		a0, a1 := uint32(i), uint32((i+1)%n)
		b0, b1 := a0+uint32(n), a1+uint32(n)
		idx = append(idx, a0, b1, a1, a0, b0, b1, top, b1, b0, bottom, a0, a1)
	}
	var bin []byte
	for _, v := range pos {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}
	posLen := len(bin)
	for _, i := range idx {
		bin = binary.LittleEndian.AppendUint32(bin, i)
	}
	lo, hi := []float32{float32(-r), float32(-l / 2), float32(-r)}, []float32{float32(r), float32(l / 2), float32(r)}
	doc := map[string]any{
		"asset":   map[string]any{"version": "2.0"},
		"scene":   0,
		"scenes":  []map[string]any{{"nodes": []int{0, 1}}},
		"nodes":   []map[string]any{{"name": "handle", "mesh": 0}, {"name": animbvh.GripSocket}},
		"meshes":  []map[string]any{{"name": "handle", "primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}, "indices": 1}}}},
		"buffers": []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": posLen},
			{"buffer": 0, "byteOffset": posLen, "byteLength": len(bin) - posLen},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": len(pos) / 3, "type": "VEC3", "min": lo, "max": hi},
			{"bufferView": 1, "componentType": 5125, "count": len(idx), "type": "SCALAR"},
		},
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(12+8+len(jb)+8+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

type gripTestResult struct {
	clicore.JSONResult
	Output    string                 `json:"output"`
	Placement *animbvh.GripPlacement `json:"placement"`
	GLB       string                 `json:"glb"`
	animbvh.GripReport
}

func runGrip(t *testing.T, args ...string) (int, gripTestResult, string) {
	t.Helper()
	code, st, stderr := clitest1.RunCapture(t, append([]string{"grip", "-json"}, args...)...)
	var r gripTestResult
	clitest1.DecodeOne(t, st, &r)
	return code, r, stderr
}

// TestGripAutorigCylinder rigs autorig's humanoid with the template body, whose fingers have bones and skin, and grips a 15 mm cylinder put in its right palm by the socket: every finger touches it, the pose holds the right hand's fifteen finger joints and nothing else, and posed by kiln pose apply, no vertex of the fingers lies inside the cylinder and each finger comes to within its skin gap. The pose is the same at every run.
func TestGripAutorigCylinder(t *testing.T) {
	dir := t.TempDir()
	rig, _ := clitest4.RigModel(t, dir, clitest4.PlainToonRigSource(t, dir), "-body")
	cyl := filepath.Join(dir, "handle.glb")
	const radius, length, skin = 0.015, 0.14, 0.002
	writeCylinderGLB(t, cyl, radius, length, 48)
	code, r, stderr := runGrip(t, rig, "-prop", cyl)
	if code != clicore.ExitOK || !r.OK {
		t.Fatalf("grip: exit %d %s %s", code, r.Error, stderr)
	}
	if r.Placement == nil || math.Abs(r.Placement.Radius-radius) > 1e-4 || r.Probes != "skin" || len(r.Hands) != 1 || r.Hands[0].Side != "right" {
		t.Fatalf("report %+v placement %+v", r.GripReport, r.Placement)
	}
	raw, err := os.ReadFile(r.Output)
	if err != nil {
		t.Fatal(err)
	}
	pose, err := scenelod.UnmarshalPoseYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(pose.Bones) != 15 || pose.Name != "grip" {
		t.Fatalf("pose %q has %d bones, want 15", pose.Name, len(pose.Bones))
	}
	for name := range pose.Bones {
		if !strings.HasPrefix(name, "Right") {
			t.Errorf("the pose moves %s", name)
		}
	}
	for _, f := range r.Hands[0].Fingers {
		if !f.Contact {
			t.Errorf("%s does not touch the cylinder: curl %v", f.Finger, f.Curl)
		}
	}

	// Pose the rig and skin its finger vertices, independently of the solver.
	rigRaw, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	posed, _, err := scenevertex.ApplyPose(rigRaw, pose, scenelod.PoseApplyOptions{Blend: 1})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(posed, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := r.Placement
	o := math3d.Vec3{X: float32(p.Translation[0]), Y: float32(p.Translation[1]), Z: float32(p.Translation[2])}
	u := math3d.Quat{X: float32(p.Rotation[0]), Y: float32(p.Rotation[1]), Z: float32(p.Rotation[2]), W: float32(p.Rotation[3])}.RotateVec3(math3d.Vec3{Y: 1}).Norm()
	gap := func(v math3d.Vec3) float64 {
		d := v.Sub(o)
		axial := float64(d.Dot(u))
		radial := float64(d.Sub(u.Scale(float32(axial))).Len())
		dr, dy := radial-radius, math.Abs(axial)-length/2
		if dr <= 0 && dy <= 0 {
			return max(dr, dy)
		}
		return math.Hypot(max(dr, 0), max(dy, 0))
	}
	closest := map[string]float64{}
	deepest := math.Inf(1)
	for ni := range doc.Nodes {
		n := &doc.Nodes[ni]
		if n.Mesh < 0 || n.Skin < 0 {
			continue
		}
		sk := &doc.Skins[n.Skin]
		for _, pr := range doc.Meshes[n.Mesh].Primitives {
			for v, pos := range pr.Positions {
				js, ws := pr.Joints0[v], pr.Weights0[v]
				w := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				best := 0
				for k := range 4 {
					if w[k] > w[best] {
						best = k
					}
				}
				name := doc.Nodes[sk.Joints[js[best]]].Name
				finger := ""
				for _, f := range []string{"Thumb", "Index", "Middle", "Ring", "Little"} {
					if strings.HasPrefix(name, "Right"+f) {
						finger = f
					}
				}
				if finger == "" || w[best] < 0.5 {
					continue
				}
				var at math3d.Vec3
				for k := range 4 {
					m := doc.Nodes[sk.Joints[js[k]]].WorldMatrix.Mul(sk.InverseBindMatrices[js[k]])
					at = at.Add(m.TransformPoint(pos).Scale(w[k]))
				}
				g := gap(at)
				deepest = min(deepest, g)
				if c, ok := closest[finger]; !ok || g < c {
					closest[finger] = g
				}
			}
		}
	}
	// Skinning blends a vertex near a knuckle between two joints the solver moves it with only one of, so it may sink a little.
	const sink, reach = 0.0005, 0.0005
	if deepest < -sink {
		t.Errorf("a finger vertex lies %.2f mm inside the cylinder", -1000*deepest)
	}
	for _, f := range []string{"Thumb", "Index", "Middle", "Ring", "Little"} {
		c, ok := closest[f]
		if !ok || c > skin+reach {
			t.Errorf("%s comes no nearer than %.2f mm (found %t)", f, 1000*c, ok)
		}
	}

	// Every run poses the same.
	again := filepath.Join(dir, "again.pose.yaml")
	if code, _, stderr := runGrip(t, rig, "-prop", cyl, "-o", again); code != clicore.ExitOK {
		t.Fatalf("second grip: %d %s", code, stderr)
	}
	if b, _ := os.ReadFile(again); string(b) != string(raw) {
		t.Error("the grip differs between runs")
	}
}

// TestGripPresetsAndClip writes every preset for both hands of an autorigged humanoid as a pose kiln pose apply takes, holds a grip over a generated idle clip as an override of its finger curves only, and rejects bad flags.
func TestGripPresetsAndClip(t *testing.T) {
	dir := t.TempDir()
	rig, _ := clitest4.RigModel(t, dir, clitest4.PlainToonRigSource(t, dir), "-body")
	for _, p := range animbvh.HandPresets {
		code, r, stderr := runGrip(t, rig, "-preset", p, "-hand", "both")
		if code != clicore.ExitOK || r.Bones != 30 || !strings.HasSuffix(r.Output, "."+p+"-both.pose.yaml") {
			t.Fatalf("%s: exit %d bones %d output %s %s", p, code, r.Bones, r.Output, stderr)
		}
		if code, st, stderr := clitest1.RunCapture(t, "pose", "apply", rig, "-pose", r.Output, "-o", filepath.Join(dir, p+".glb"), "-json"); code != clicore.ExitOK {
			t.Fatalf("pose apply %s: %d %s %s", p, code, st, stderr)
		}
	}

	if code, c := clitest3.ClipOn(t, rig, "idle"); code != clicore.ExitOK {
		t.Fatalf("clip idle: %d %+v", code, c)
	}
	before := clitest1.LoadDoc(t, rig)
	out := filepath.Join(dir, "held.glb")
	code, r, stderr := runGrip(t, rig, "-preset", animbvh.HandSword, "-clip", "idle", "-glb", out)
	if code != clicore.ExitOK || r.GLB != out {
		t.Fatalf("grip -clip: %d %+v %s", code, r, stderr)
	}
	after := clitest1.LoadDoc(t, out)
	find := func(doc *gltf.Document) *gltf.Animation {
		i := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "idle" })
		if i < 0 {
			t.Fatal("no idle clip")
		}
		return &doc.Animations[i]
	}
	a, b := find(before), find(after)
	if a.Duration != b.Duration || len(b.Channels) < len(a.Channels) {
		t.Fatalf("idle: %g s with %d channels, was %g s with %d", b.Duration, len(b.Channels), a.Duration, len(a.Channels))
	}
	held := 0
	for _, ch := range b.Channels {
		name := after.Nodes[ch.TargetNode].Name
		if strings.HasPrefix(name, "Right") && slices.ContainsFunc([]string{"Thumb", "Index", "Middle", "Ring", "Little"}, func(f string) bool { return strings.HasPrefix(name, "Right"+f) }) {
			if ch.Path != gltf.PathRotation || len(ch.Values) != 8 || !slices.Equal(ch.Values[:4], ch.Values[4:]) {
				t.Errorf("%s %s: %d values, want a hold", name, ch.Path, len(ch.Values))
			}
			held++
			continue
		}
		ai := slices.IndexFunc(a.Channels, func(c gltf.AnimationChannel) bool { return c.TargetNode == ch.TargetNode && c.Path == ch.Path })
		if ai < 0 || !slices.Equal(a.Channels[ai].Values, ch.Values) {
			t.Errorf("%s %s changed", name, ch.Path)
		}
	}
	if held != 15 {
		t.Errorf("%d finger curves held, want 15", held)
	}

	for _, args := range [][]string{
		{rig},
		{rig, "-preset", "fist", "-prop", "x.glb"},
		{rig, "-preset", "claw"},
		{rig, "-preset", "fist", "-hand", "middle"},
		{rig, "-prop", "x.glb", "-hand", "both"},
		{rig, "-preset", "fist", "-max-curl", "3"},
		{rig, "-preset", "fist", "-glb", "x.glb"},
		{rig, "-preset", "fist", "-in-place"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"grip"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("grip %v: exit %d, want usage", args, code)
		}
	}
	if code, r, _ := runGrip(t, rig, "-prop", "NoSuchNode"); code == clicore.ExitOK || !strings.Contains(r.Error, "no node") {
		t.Errorf("missing prop node: %d %q", code, r.Error)
	}
}

// TestGripFittedFingers rigs a figure whose skeleton comes from its shape alone with kiln rig -fingers: 15 joints a hand under it, and kiln grip closes them round a handle.
func TestGripFittedFingers(t *testing.T) {
	dir := t.TempDir()
	rig, rr := clitest4.RigModel(t, dir, clitest2.RigHuman, "-fingers")
	n := 0
	for _, b := range rr.Bones {
		for _, f := range []string{"Thumb", "Index", "Middle", "Ring", "Little"} {
			if strings.HasPrefix(b.Name, "Right"+f) || strings.HasPrefix(b.Name, "Left"+f) {
				n++
			}
		}
	}
	if n != 30 {
		t.Fatalf("%d finger bones, want 30", n)
	}
	cyl := filepath.Join(dir, "handle.glb")
	writeCylinderGLB(t, cyl, 0.015, 0.14, 48)
	code, r, stderr := runGrip(t, rig, "-prop", cyl)
	if code != clicore.ExitOK || !r.OK {
		t.Fatalf("grip: exit %d %s %s", code, r.Error, stderr)
	}
	touch := 0
	for _, f := range r.Hands[0].Fingers {
		if f.Contact {
			touch++
		}
	}
	if touch < 3 {
		t.Errorf("%d fingers touch the handle: %+v", touch, r.Hands[0].Fingers)
	}
}
