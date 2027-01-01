package authorcrowd

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

type obj = map[string]any

// attachGLB builds a test model's binary chunk and accessors.
type attachGLB struct {
	bin              []byte
	views, accessors []obj
}

func (b *attachGLB) view(data []byte) int {
	for len(b.bin)%4 != 0 {
		b.bin = append(b.bin, 0)
	}
	b.views = append(b.views, obj{"buffer": 0, "byteOffset": len(b.bin), "byteLength": len(data)})
	b.bin = append(b.bin, data...)
	return len(b.views) - 1
}

func (b *attachGLB) floats(typ string, comps int, bounds bool, vals ...float32) int {
	var raw []byte
	for _, v := range vals {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
	}
	acc := obj{"bufferView": b.view(raw), "componentType": 5126, "count": len(vals) / comps, "type": typ}
	if bounds {
		lo, hi := slices.Clone(vals[:comps]), slices.Clone(vals[:comps])
		for i, v := range vals {
			lo[i%comps], hi[i%comps] = min(lo[i%comps], v), max(hi[i%comps], v)
		}
		acc["min"], acc["max"] = lo, hi
	}
	b.accessors = append(b.accessors, acc)
	return len(b.accessors) - 1
}

func (b *attachGLB) joints(vals ...uint8) int {
	b.accessors = append(b.accessors, obj{"bufferView": b.view(vals), "componentType": 5121, "count": len(vals) / 4, "type": "VEC4"})
	return len(b.accessors) - 1
}

func (b *attachGLB) pack(t *testing.T, doc obj) []byte {
	t.Helper()
	doc["asset"] = obj{"version": "2.0"}
	doc["scene"] = 0
	doc["buffers"] = []obj{{"byteLength": len(b.bin)}}
	doc["bufferViews"], doc["accessors"] = b.views, b.accessors
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return authormeshislands.PackGLBBytes(js, b.bin)
}

// attachHero is a fingerless humanoid in a T-pose, its right arm along -X, with a skin, a morph target, a LOD, extras, spring bones and the clips attack, which swings the right arm, and idle. Its skeleton hangs from an armature scaled by scale, its bones placed in the units that gives.
func attachHero(t *testing.T, scale float64) []byte {
	t.Helper()
	b := &attachGLB{}
	at := func(x, y, z float64) []float64 { return []float64{x / scale, y / scale, z / scale} }
	nodes := []obj{
		{"name": "Body", "mesh": 0, "skin": 0, "weights": []float64{0.25}, "extras": obj{"team": "blue"}, "extensions": obj{"MSFT_lod": obj{"ids": []int{1}}}},
		{"name": "Body_LOD1", "mesh": 1, "skin": 0},
		{"name": "Armature", "scale": []float64{scale, scale, scale}, "children": []int{3}},
		{"name": "Hips", "translation": at(0, 1, 0), "children": []int{4, 7}},
		{"name": "RightUpperArm", "translation": at(-0.2, 0.4, 0), "children": []int{5}},
		{"name": "RightLowerArm", "translation": at(-0.3, 0, 0), "children": []int{6}},
		{"name": "RightHand", "translation": at(-0.3, 0, 0), "children": []int{10}},
		{"name": "LeftUpperArm", "translation": at(0.2, 0.4, 0), "children": []int{8}},
		{"name": "LeftLowerArm", "translation": at(0.3, 0, 0), "children": []int{9}},
		{"name": "LeftHand", "translation": at(0.3, 0, 0)},
		{"name": "socket_wrist", "translation": at(0, 0.1, 0), "rotation": []float64{0, 0, math.Sqrt(0.5), math.Sqrt(0.5)}},
	}
	world := [][3]float64{{0, 1, 0}, {-0.2, 1.4, 0}, {-0.5, 1.4, 0}, {-0.8, 1.4, 0}, {0.2, 1.4, 0}, {0.5, 1.4, 0}, {0.8, 1.4, 0}}
	var ibm []float32
	for _, w := range world {
		s := float32(1 / scale)
		ibm = append(ibm, s, 0, 0, 0, 0, s, 0, 0, 0, 0, s, 0, float32(-w[0]/scale), float32(-w[1]/scale), float32(-w[2]/scale), 1)
	}
	// Triangles on the hips and round each hand.
	pos := b.floats("VEC3", 3, true, -0.2, 0.9, 0, 0.2, 0.9, 0, 0, 1.4, 0, -0.84, 1.4, -0.045, -0.96, 1.4, -0.045, -0.9, 1.4, 0.045, 0.84, 1.4, -0.045, 0.96, 1.4, -0.045, 0.9, 1.4, 0.045)
	jnt := b.joints(0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0, 0, 0, 3, 0, 0, 0, 3, 0, 0, 0, 6, 0, 0, 0, 6, 0, 0, 0, 6, 0, 0, 0)
	wts := b.floats("VEC4", 4, false, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0)
	morph := b.floats("VEC3", 3, true, make([]float32, 27)...)
	inv := b.floats("MAT4", 16, false, ibm...)
	times := b.floats("SCALAR", 1, true, 0, 0.25, 0.5)
	h := float32(math.Sqrt(0.5))
	swing := b.floats("VEC4", 4, false, 0, 0, 0, 1, 0, 0, h, h, 0, h, 0, h)
	bend := b.floats("VEC4", 4, false, 0, 0, 0, 1, h, 0, 0, h, 0, 0, 0, 1)
	attrs := obj{"POSITION": pos, "JOINTS_0": jnt, "WEIGHTS_0": wts}
	return b.pack(t, obj{
		"scenes": []obj{{"name": "hero", "nodes": []int{0, 2}}},
		"nodes":  nodes,
		"meshes": []obj{
			{"name": "Body", "primitives": []obj{{"attributes": attrs, "material": 0, "targets": []obj{{"POSITION": morph}}}}, "extras": obj{"targetNames": []string{"smile"}}},
			{"name": "Body_LOD1", "primitives": []obj{{"attributes": attrs, "material": 0}}},
		},
		"materials": []obj{{"name": "Skin <b>", "pbrMetallicRoughness": obj{"baseColorFactor": []float64{0.8, 0.6, 0.5, 1}}}},
		"skins":     []obj{{"name": "Rig", "joints": []int{3, 4, 5, 6, 7, 8, 9}, "skeleton": 3, "inverseBindMatrices": inv}},
		"animations": []obj{
			{"name": "attack", "samplers": []obj{{"input": times, "output": swing}, {"input": times, "output": bend}}, "channels": []obj{{"sampler": 0, "target": obj{"node": 4, "path": "rotation"}}, {"sampler": 1, "target": obj{"node": 5, "path": "rotation"}}}, "extras": obj{"events": []obj{{"t": 0.25, "name": "hit"}}}},
			{"name": "idle", "samplers": []obj{{"input": times, "output": bend}}, "channels": []obj{{"sampler": 0, "target": obj{"node": 7, "path": "rotation"}}}},
		},
		"extensions":     obj{"VRMC_springBone": obj{"specVersion": "1.0", "springs": []obj{{"joints": []obj{{"node": 4}, {"node": 5}}}}}},
		"extensionsUsed": []string{"MSFT_lod", "VRMC_springBone"},
		"extras":         obj{"source": "hero"},
	})
}

// attachSword is a blade of one material and a handle of another, textured, a metre long along +Y from its root, with its socket_grip 0.1 up and its tip marked.
func attachSword(t *testing.T) []byte {
	t.Helper()
	b := &attachGLB{}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(1, 1, color.NRGBA{200, 40, 40, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	pic := b.view(buf.Bytes())
	blade := b.floats("VEC3", 3, true, -0.03, 0.2, 0, 0.03, 0.2, 0, 0, 1, 0)
	handle := b.floats("VEC3", 3, true, -0.02, 0, 0, 0.02, 0, 0, 0, 0.2, 0)
	uv := b.floats("VEC2", 2, false, 0, 0, 1, 0, 0.5, 1)
	return b.pack(t, obj{
		"scenes": []obj{{"nodes": []int{0}}},
		"nodes": []obj{
			{"name": "root", "children": []int{1, 2, 3, 4}},
			{"name": "blade", "mesh": 0}, {"name": "handle", "mesh": 1},
			{"name": "socket_grip", "translation": []float64{0, 0.1, 0}},
			{"name": "socket_tip", "translation": []float64{0, 1, 0}},
		},
		"meshes": []obj{
			{"name": "blade", "primitives": []obj{{"attributes": obj{"POSITION": blade}, "material": 0}}},
			{"name": "handle", "primitives": []obj{{"attributes": obj{"POSITION": handle, "TEXCOORD_0": uv}, "material": 1}}},
		},
		"materials": []obj{
			{"name": "steel", "pbrMetallicRoughness": obj{"metallicFactor": 1}},
			{"name": "leather", "pbrMetallicRoughness": obj{"baseColorTexture": obj{"index": 0}}},
		},
		"textures": []obj{{"source": 0, "sampler": 0}},
		"samplers": []obj{{"magFilter": 9728}},
		"images":   []obj{{"bufferView": pic, "mimeType": "image/png"}},
	})
}

func mustAttach(t *testing.T, glb []byte, models ...SocketAttachment) ([]byte, []SocketAttachReport, *gltf.Document) {
	t.Helper()
	out, reps, err := AttachModels(glb, models)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("load the output: %v", err)
	}
	for _, m := range gltfvalidate.Validate(out, "out.glb", gltfvalidate.Options{GLB: true}).Issues.Messages {
		if m.Severity == 0 {
			t.Errorf("glTF validation: %+v", m)
		}
	}
	return out, reps, doc
}

// checkHostKept checks that every object of host is in out as it was and at its index, but for the length of its buffer and the children of the nodes models hang from.
func checkHostKept(t *testing.T, host, out []byte, hung ...string) {
	t.Helper()
	a, err := DecodeGLBSocketDoc(host)
	if err != nil {
		t.Fatal(err)
	}
	b, err := DecodeGLBSocketDoc(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b.Bin, a.Bin) {
		t.Error("the binary chunk no longer begins with the character's")
	}
	compact := func(raw json.RawMessage) string {
		var buf bytes.Buffer
		if err := json.Compact(&buf, raw); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	for _, key := range slices.Sorted(maps.Keys(a.Doc)) {
		if key == "buffers" || key == "extensionsUsed" {
			continue
		}
		var before, after []json.RawMessage
		if json.Unmarshal(a.Doc[key], &before) != nil {
			if compact(a.Doc[key]) != compact(b.Doc[key]) {
				t.Errorf("%s changed from %s to %s", key, a.Doc[key], b.Doc[key])
			}
			continue
		}
		if err := json.Unmarshal(b.Doc[key], &after); err != nil || len(after) < len(before) {
			t.Errorf("%s: %d objects left of %d (%v)", key, len(after), len(before), err)
			continue
		}
		for i := range before {
			if key == "nodes" && slices.Contains(hung, a.Nodes[i].Name) {
				var x, y map[string]any
				_ = json.Unmarshal(before[i], &x)
				_ = json.Unmarshal(after[i], &y)
				delete(x, "children")
				delete(y, "children")
				bx, _ := json.Marshal(x)
				by, _ := json.Marshal(y)
				if !bytes.Equal(bx, by) || !slices.Equal(a.Nodes[i].Children, b.Nodes[i].Children[:len(a.Nodes[i].Children)]) {
					t.Errorf("node %s changed from %s to %s", a.Nodes[i].Name, before[i], after[i])
				}
				continue
			}
			if compact(before[i]) != compact(after[i]) {
				t.Errorf("%s %d changed from %s to %s", key, i, before[i], after[i])
			}
		}
	}
	for _, key := range []string{"skins", "animations"} {
		if compact(a.Doc[key]) != compact(b.Doc[key]) {
			t.Errorf("%s changed", key)
		}
	}
}

func nodeAt(t *testing.T, doc *gltf.Document, name string) int {
	t.Helper()
	i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
	if i < 0 {
		t.Fatalf("no node %q", name)
	}
	return i
}

func pointOf(doc *gltf.Document, node int, p math3d.Vec3) math3d.Vec3 {
	return doc.Nodes[node].WorldMatrix.TransformPoint(p)
}

func wantPoint(t *testing.T, what string, got math3d.Vec3, x, y, z float32) {
	t.Helper()
	if got.Sub(math3d.Vec3{X: x, Y: y, Z: z}).Len() > 1e-4 {
		t.Errorf("%s is at %v, want %g %g %g", what, got, x, y, z)
	}
}

// TestAttachModelsFollowsHand puts a textured sword in the right hand of a skinned, animated character: everything the character held stays as it was, the sword keeps its shape, materials and texture, and at every key of the attack clip its grip is in the hand and its blade turned with it.
func TestAttachModelsFollowsHand(t *testing.T) {
	for _, scale := range []float64{1, 0.01} {
		hero, sword := attachHero(t, scale), attachSword(t)
		out, reps, doc := mustAttach(t, hero, SocketAttachment{Name: "sword", GLB: sword, Target: "RightHand"})
		checkHostKept(t, hero, out, "RightHand")
		r := reps[0]
		if r.Node != "sword" || r.Parent != "RightHand" || r.Place != AttachHand || !r.Grip || r.Triangles != 2 || r.Materials != 2 || r.Textures != 1 || r.Prefix != "" || len(r.Dropped) > 0 {
			t.Errorf("scale %g: report %+v", scale, r)
		}

		prop, err := gltf.Load(sword, nil)
		if err != nil {
			t.Fatal(err)
		}
		handle := doc.Meshes[doc.Nodes[nodeAt(t, doc, "handle")].Mesh].Primitives[0]
		if !slices.Equal(handle.Positions, prop.Meshes[1].Primitives[0].Positions) || !slices.Equal(handle.TexCoords0, prop.Meshes[1].Primitives[0].TexCoords0) {
			t.Error("the handle's vertices changed")
		}
		if name := doc.Materials[handle.Material].Name; name != "leather" {
			t.Errorf("the handle's material is %q, want leather", name)
		}
		blade := doc.Meshes[doc.Nodes[nodeAt(t, doc, "blade")].Mesh].Primitives[0]
		if name := doc.Materials[blade.Material].Name; name != "steel" {
			t.Errorf("the blade's material is %q, want steel", name)
		}
		if a, b := attachImage(t, sword, 0), attachImage(t, out, 0); !bytes.Equal(a, b) {
			t.Error("the texture's image changed")
		}

		// At rest the arm lies along -X and the middle of the hand's skin is 0.1 m out from the wrist.
		grip, tip, hand := nodeAt(t, doc, "socket_grip"), nodeAt(t, doc, "socket_tip"), nodeAt(t, doc, "RightHand")
		wantPoint(t, "the grip", pointOf(doc, grip, math3d.Vec3{}), -0.9, 1.4, 0)
		wantPoint(t, "the tip", pointOf(doc, tip, math3d.Vec3{}), -0.9, 1.4, 0.9)

		inv, _ := doc.Nodes[hand].WorldMatrix.Inverse()
		inHand := inv.Mul(doc.Nodes[tip].WorldMatrix)
		var tips []math3d.Vec3
		clip := doc.Animations[0]
		for k := range 3 {
			for _, ch := range clip.Channels {
				doc.Nodes[ch.TargetNode].Rotation = attachKeys[ch.TargetNode][k]
			}
			if err := doc.ComputeWorldMatrices(); err != nil {
				t.Fatal(err)
			}
			want := doc.Nodes[hand].WorldMatrix.Mul(inHand)
			for i := range want {
				if math.Abs(float64(want[i]-doc.Nodes[tip].WorldMatrix[i])) > 1e-4 {
					t.Fatalf("scale %g key %d: the tip's matrix is %v, want the hand's turned with it, %v", scale, k, doc.Nodes[tip].WorldMatrix, want)
				}
			}
			tips = append(tips, pointOf(doc, tip, math3d.Vec3{}))
		}
		if tips[0].Sub(tips[1]).Len() < 0.5 || tips[1].Sub(tips[2]).Len() < 0.5 {
			t.Errorf("scale %g: the tip hardly moves over the attack: %v", scale, tips)
		}
	}
}

// attachKeys are the rotations attachHero's attack clip keys, by node.
var attachKeys = func() map[int][]math3d.Quat {
	h := float32(math.Sqrt(0.5))
	return map[int][]math3d.Quat{
		4: {{W: 1}, {Z: h, W: h}, {Y: h, W: h}},
		5: {{W: 1}, {X: h, W: h}, {W: 1}},
	}
}()

// attachImage returns the bytes of image i of a .glb.
func attachImage(t *testing.T, glb []byte, i int) []byte {
	t.Helper()
	g, err := DecodeGLBSocketDoc(glb)
	if err != nil {
		t.Fatal(err)
	}
	var images []struct{ BufferView int }
	var views []struct{ ByteOffset, ByteLength int }
	if json.Unmarshal(g.Doc["images"], &images) != nil || json.Unmarshal(g.Doc["bufferViews"], &views) != nil {
		t.Fatal("no images")
	}
	v := views[images[i].BufferView]
	return g.Bin[v.ByteOffset : v.ByteOffset+v.ByteLength]
}

// TestAttachModelsSocket hangs a model beside a socket, where NSGo Game draws it, at the socket's transform with the offset and scale its extras add, and keeps it in metres under a skeleton in centimetres.
func TestAttachModelsSocket(t *testing.T) {
	for _, scale := range []float64{1, 0.01} {
		hero := attachHero(t, scale)
		out, reps, doc := mustAttach(t, hero, SocketAttachment{Name: "socket_blade", GLB: attachSword(t), Target: "socket_wrist"})
		checkHostKept(t, hero, out, "RightHand")
		if r := reps[0]; r.Place != AttachSocket || r.Parent != "RightHand" || r.Target != "socket_wrist" || r.Node != "socket-blade" || len(r.SocketClips) > 0 {
			t.Errorf("report %+v", r)
		}
		mount := nodeAt(t, doc, "socket-blade")
		for p := mount; p >= 0; p = doc.Nodes[p].Parent {
			if doc.IsSocketNode(p) {
				t.Errorf("the model hangs below the socket %q", doc.Nodes[p].Name)
			}
		}
		// The socket is 0.1 above the wrist and turns +Y to -X.
		wantPoint(t, "the grip", pointOf(doc, nodeAt(t, doc, "socket_grip"), math3d.Vec3{}), -0.8, 1.5, 0)
		wantPoint(t, "the tip", pointOf(doc, nodeAt(t, doc, "socket_tip"), math3d.Vec3{}), -1.7, 1.5, 0)
	}

	g, err := DecodeGLBSocketDoc(attachHero(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	g.RawNodes[10] = json.RawMessage(`{"name":"mount","extras":{"socket":{"name":"wrist","bone":"LeftHand","offset":[0,0,0.2],"scale":[2,2,2]}}}`)
	hero, err := g.Encode()
	if err != nil {
		t.Fatal(err)
	}
	_, reps, doc := mustAttach(t, hero, SocketAttachment{Name: "sword", GLB: attachSword(t), Target: "mount"})
	if r := reps[0]; r.Parent != "LeftHand" || r.Place != AttachSocket {
		t.Errorf("report %+v", r)
	}
	wantPoint(t, "the grip", pointOf(doc, nodeAt(t, doc, "socket_grip"), math3d.Vec3{}), 0.8, 1.4, 0.2)
	wantPoint(t, "the tip", pointOf(doc, nodeAt(t, doc, "socket_tip"), math3d.Vec3{}), 0.8, 3.2, 0.2)

	// A socket bound to a node that is itself below a socket still takes the model to a node that is drawn.
	g.RawNodes[10] = json.RawMessage(`{"name":"socket_wrist","translation":[0,0.1,0],"children":[11]}`)
	g.RawNodes = append(g.RawNodes, json.RawMessage(`{"name":"hook","translation":[0,0.1,0]}`), json.RawMessage(`{"name":"socket_hung","extras":{"socket":{"bone":"hook","offset":[0,0,0.2]}}}`))
	g.Doc["scenes"] = json.RawMessage(`[{"nodes":[0,2,12]}]`)
	if hero, err = g.Encode(); err != nil {
		t.Fatal(err)
	}
	_, reps, doc = mustAttach(t, hero, SocketAttachment{Name: "sword", GLB: attachSword(t), Target: "socket_hung"})
	if r := reps[0]; r.Parent != "RightHand" || r.Place != AttachSocket {
		t.Errorf("report %+v", r)
	}
	wantPoint(t, "the grip", pointOf(doc, nodeAt(t, doc, "socket_grip"), math3d.Vec3{}), -0.8, 1.6, 0.2)
}

// TestAttachModelsSocketMovedByClip reports a clip that moves the socket itself, which a model beside it does not follow.
func TestAttachModelsSocketMovedByClip(t *testing.T) {
	g, err := DecodeGLBSocketDoc(attachHero(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	g.Doc["animations"] = bytes.Replace(g.Doc["animations"], []byte(`"node":7`), []byte(`"node":10`), 1)
	hero, err := g.Encode()
	if err != nil {
		t.Fatal(err)
	}
	_, reps, _ := mustAttach(t, hero, SocketAttachment{Name: "sword", GLB: attachSword(t), Target: "socket_wrist"})
	if !slices.Equal(reps[0].SocketClips, []string{"idle"}) {
		t.Errorf("socket clips %v, want idle", reps[0].SocketClips)
	}
}

// TestAttachModelsSeveral attaches one model to three places at once: each finds its own nodes, none of which share a name.
func TestAttachModelsSeveral(t *testing.T) {
	hero, sword := attachHero(t, 1), attachSword(t)
	out, reps, doc := mustAttach(t, hero,
		SocketAttachment{Name: "sword", GLB: sword, Target: "RightHand"},
		SocketAttachment{Name: "sword", GLB: sword, Target: "LeftHand"},
		SocketAttachment{Name: "sword", GLB: sword, Target: "Hips"})
	checkHostKept(t, hero, out, "RightHand", "LeftHand", "Hips")
	if reps[1].Node != "sword_2" || reps[1].Prefix != "sword_2" || reps[2].Node != "sword_3" || reps[2].Place != AttachNode {
		t.Errorf("reports %+v", reps)
	}
	names := map[string]bool{}
	for _, n := range doc.Nodes {
		if names[n.Name] {
			t.Errorf("two nodes are called %q", n.Name)
		}
		names[n.Name] = true
	}
	wantPoint(t, "the left grip", pointOf(doc, nodeAt(t, doc, "socket_sword_2_grip"), math3d.Vec3{}), 0.9, 1.4, 0)
	wantPoint(t, "the left tip", pointOf(doc, nodeAt(t, doc, "socket_sword_2_tip"), math3d.Vec3{}), 0.9, 1.4, 0.9)
	wantPoint(t, "the tip at the hips", pointOf(doc, nodeAt(t, doc, "socket_sword_3_tip"), math3d.Vec3{}), 0, 1.9, 0)
	if rep, err := ValidateSockets(out); err != nil || !rep.Passed {
		t.Errorf("socket validation: %v %+v", err, rep)
	}

	// A model whose root is called what its file is.
	_, reps, _ = mustAttach(t, hero, SocketAttachment{Name: "root", GLB: sword, Target: "RightHand"})
	if reps[0].Node != "root_mount" || reps[0].Prefix != "" {
		t.Errorf("report %+v, want the node root_mount", reps[0])
	}
}

// TestAttachModelsSkinnedAnimated attaches a character to another: its skin's joints hang from the hand with it, and its clips follow the host's, renamed where the host has one of that name.
func TestAttachModelsSkinnedAnimated(t *testing.T) {
	hero := attachHero(t, 1)
	out, reps, doc := mustAttach(t, hero, SocketAttachment{Name: "puppet", GLB: attachHero(t, 1), Target: "LeftHand"})
	r := reps[0]
	if r.Skins != 1 || !slices.Equal(r.Clips, []string{"puppet_attack", "puppet_idle"}) || r.Prefix != "puppet" || r.Grip || !slices.Equal(r.Dropped, []string{"VRMC_springBone"}) {
		t.Errorf("report %+v", r)
	}
	a, _ := DecodeGLBSocketDoc(hero)
	b, _ := DecodeGLBSocketDoc(out)
	for _, key := range []string{"skins", "animations"} {
		had, _ := rawList(a.Doc[key])
		has, _ := rawList(b.Doc[key])
		if len(has) != 2*len(had) {
			t.Fatalf("%d %s, want %d", len(has), key, 2*len(had))
		}
		for i := range had {
			if !bytes.Equal(had[i], has[i]) {
				t.Errorf("%s %d changed from %s to %s", key, i, had[i], has[i])
			}
		}
	}
	mount := nodeAt(t, doc, "puppet")
	under := func(n int) bool {
		for ; n >= 0; n = doc.Nodes[n].Parent {
			if n == mount {
				return true
			}
		}
		return false
	}
	for _, j := range doc.Skins[1].Joints {
		if !under(j) || !strings.HasPrefix(doc.Nodes[j].Name, "puppet_") {
			t.Errorf("joint %q of the puppet does not hang from the hand", doc.Nodes[j].Name)
		}
	}
	for _, clip := range doc.Animations[2:] {
		for _, ch := range clip.Channels {
			if !under(ch.TargetNode) {
				t.Errorf("clip %s moves %q", clip.Name, doc.Nodes[ch.TargetNode].Name)
			}
		}
	}
	if n := &doc.Nodes[nodeAt(t, doc, "puppet_Body")]; n.Skin != 1 || doc.Meshes[n.Mesh].Primitives[0].Material != 1 {
		t.Errorf("the puppet's body has skin %d and material %d, want its own", n.Skin, doc.Meshes[n.Mesh].Primitives[0].Material)
	}
}

// TestAppendModelMovesIndices appends a document that refers to its objects in every way carried over, and drops the extensions whose references it does not know.
func TestAppendModelMovesIndices(t *testing.T) {
	g, err := DecodeGLBSocketDoc(attachHero(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	g.Doc["textures"] = json.RawMessage(`[{},{},{}]`)
	g.Doc["images"] = json.RawMessage(`[{},{}]`)
	g.Doc["extensions"] = json.RawMessage(`{"KHR_lights_punctual":{"lights":[{"type":"point"}]},"KHR_materials_variants":{"variants":[{"name":"a"},{"name":"b"}]}}`)
	bin := len(g.Bin)
	views, accessors := g.count(t, "bufferViews"), g.count(t, "accessors")
	src := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(`{
		"extensions": {"KHR_lights_punctual": {"lights": [{"type": "spot"}]}, "KHR_materials_variants": {"variants": [{"name": "c"}]}, "KHR_physics_rigid_bodies": {}},
		"extensionsUsed": ["KHR_lights_punctual", "KHR_physics_rigid_bodies", "MSFT_lod"],
		"buffers": [{"byteLength": 8}, {"byteLength": 4, "uri": "data:;base64,AAAAAA=="}],
		"bufferViews": [{"buffer": 0, "byteLength": 4}, {"buffer": 1, "byteLength": 4, "extensions": {"EXT_meshopt_compression": {"buffer": 0, "byteOffset": 4}}}],
		"accessors": [{"bufferView": 1, "sparse": {"indices": {"bufferView": 0}, "values": {"bufferView": 1}}}],
		"images": [{"bufferView": 0}],
		"textures": [{"source": 0, "extensions": {"KHR_texture_basisu": {"source": 0}}}],
		"materials": [{"normalTexture": {"index": 0}, "extensions": {"KHR_materials_clearcoat": {"clearcoatTexture": {"index": 0}}, "MOZ_lightmap": {"index": 0}, "MSFT_lod": {"ids": [0]}, "ACME_glow": {"map": 0}}}],
		"meshes": [{"primitives": [{"attributes": {"POSITION": 0}, "indices": 0, "extensions": {"KHR_draco_mesh_compression": {"bufferView": 1, "attributes": {"POSITION": 0}}, "KHR_materials_variants": {"mappings": [{"material": 0, "variants": [0]}]}}}]}],
		"cameras": [{}],
		"nodes": [{"mesh": 0, "camera": 0, "extensions": {"KHR_lights_punctual": {"light": 0}, "KHR_physics_rigid_bodies": {"motion": {}}, "MSFT_lod": {"ids": [1]}, "EXT_mesh_gpu_instancing": {"attributes": {"TRANSLATION": 0}}}}, {}],
		"animations": [{"channels": [{"target": {"path": "pointer", "extensions": {"KHR_animation_pointer": {"pointer": "/extensions/KHR_lights_punctual/lights/0/intensity"}}}}, {"target": {"path": "pointer", "extensions": {"KHR_animation_pointer": {"pointer": "/materials/0/alphaCutoff"}}}}]}]
	}`), &src); err != nil {
		t.Fatal(err)
	}
	first, dropped, err := g.appendModel(src, make([]byte, 8), "x")
	if err != nil {
		t.Fatal(err)
	}
	if first != 11 || !slices.Equal(dropped, []string{"ACME_glow", "KHR_physics_rigid_bodies"}) {
		t.Errorf("first node %d, dropped %v", first, dropped)
	}
	last := func(section string, back int) string {
		list, err := rawList(g.Doc[section])
		if err != nil {
			t.Fatal(err)
		}
		if section == "nodes" {
			list = g.RawNodes
		}
		return string(list[len(list)-1-back])
	}
	num := func(format string, n ...int) string {
		for _, v := range n {
			b, _ := json.Marshal(v)
			format = strings.Replace(format, "#", string(b), 1)
		}
		return format
	}
	for _, c := range []struct{ got, want string }{
		{last("bufferViews", 1), num(`{"buffer":0,"byteLength":4,"byteOffset":#}`, bin)},
		{last("bufferViews", 0), num(`{"buffer":1,"byteLength":4,"extensions":{"EXT_meshopt_compression":{"buffer":0,"byteOffset":#}}}`, bin+4)},
		{last("accessors", 0), num(`{"bufferView":#,"sparse":{"indices":{"bufferView":#},"values":{"bufferView":#}}}`, views+1, views, views+1)},
		{last("images", 0), num(`{"bufferView":#}`, views)},
		{last("textures", 0), `{"extensions":{"KHR_texture_basisu":{"source":2}},"source":2}`},
		{last("materials", 0), `{"extensions":{"KHR_materials_clearcoat":{"clearcoatTexture":{"index":3}},"MOZ_lightmap":{"index":3},"MSFT_lod":{"ids":[1]}},"normalTexture":{"index":3}}`},
		{last("meshes", 0), num(`{"primitives":[{"attributes":{"POSITION":#},"extensions":{"KHR_draco_mesh_compression":{"attributes":{"POSITION":0},"bufferView":#},"KHR_materials_variants":{"mappings":[{"material":1,"variants":[2]}]}},"indices":#}]}`, accessors, views+1, accessors)},
		{last("nodes", 1), num(`{"camera":0,"extensions":{"EXT_mesh_gpu_instancing":{"attributes":{"TRANSLATION":#}},"KHR_lights_punctual":{"light":1},"MSFT_lod":{"ids":[12]}},"mesh":2}`, accessors)},
		{last("animations", 0), `{"channels":[{"target":{"extensions":{"KHR_animation_pointer":{"pointer":"/extensions/KHR_lights_punctual/lights/1/intensity"}},"path":"pointer"}},{"target":{"extensions":{"KHR_animation_pointer":{"pointer":"/materials/1/alphaCutoff"}},"path":"pointer"}}]}`},
		{string(g.Doc["extensionsUsed"]), `["MSFT_lod","VRMC_springBone","KHR_lights_punctual"]`},
		{string(g.Doc["extensions"]), `{"KHR_lights_punctual":{"lights":[{"type":"point"},{"type":"spot"}]},"KHR_materials_variants":{"variants":[{"name":"a"},{"name":"b"},{"name":"c"}]}}`},
	} {
		if c.got != c.want {
			t.Errorf("got  %s\nwant %s", c.got, c.want)
		}
	}
}

func (g *GlbSocketDoc) count(t *testing.T, section string) int {
	t.Helper()
	list, err := rawList(g.Doc[section])
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

// TestAttachModelsErrors names what is wrong with a target or a model, and for a target the names it may have meant.
func TestAttachModelsErrors(t *testing.T) {
	hero, sword := attachHero(t, 1), attachSword(t)
	g, err := DecodeGLBSocketDoc(sword)
	if err != nil {
		t.Fatal(err)
	}
	g.Doc["extensionsUsed"], g.Doc["extensionsRequired"] = json.RawMessage(`["ACME_mesh"]`), json.RawMessage(`["ACME_mesh"]`)
	requires, err := g.Encode()
	if err != nil {
		t.Fatal(err)
	}
	b := &attachGLB{}
	b.view([]byte{0, 0, 0, 0})
	empty := b.pack(t, obj{"scenes": []obj{{"nodes": []int{0}}}, "nodes": []obj{{"name": "nothing"}}})
	for _, c := range []struct {
		name, target string
		glb          []byte
		want         []string
	}{
		{"typo", "RightHnad", sword, []string{`no node "RightHnad"`, `did you mean "RightHand"`}},
		{"other convention", "mixamorig:RightHand", sword, []string{`did you mean "RightHand"?`}},
		{"unknown", "tentacle", sword, []string{`its sockets and bones are "socket_wrist", "Hips"`}},
		{"empty model", "RightHand", empty, []string{"attach x: it holds no triangles"}},
		{"required extension", "RightHand", requires, []string{"ACME_mesh"}},
	} {
		_, _, err := AttachModels(hero, []SocketAttachment{{Name: "x", GLB: c.glb, Target: c.target}})
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %q lacks %q", c.name, err, w)
			}
		}
	}

	for _, c := range []struct{ raw, model, target string }{
		{"sword.glb:RightHand", "sword.glb", "RightHand"},
		{`C:\art\Sword.GLB:mixamorig:RightHand`, `C:\art\Sword.GLB`, "mixamorig:RightHand"},
		{"sword.glb", "", ""}, {"sword.glb:", "", ""}, {"sword.obj:RightHand", "", ""},
	} {
		model, target, err := ParseSocketAttachment(c.raw)
		if model != c.model || target != c.target || (err == nil) != (c.model != "") {
			t.Errorf("%q: %q %q %v", c.raw, model, target, err)
		}
	}
}
