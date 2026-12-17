package cli

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var handRigFingers = []string{"index_01_l", "index_02_l", "thumb_01_l", "thumb_02_l"}

// writeHandRigGLB writes a forearm, palm and two two-joint fingers as one grid up Y, skinned to lowerarm_l, a lowerarm_twist_01_l that weighs 0.02 on the forearm, hand_l, which alone poses the palm (1 <= y <= 2), and the index (x < 0.5) and thumb finger joints above it.
func writeHandRigGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	model := scene3d.NewNode("hand_model")
	_ = root.AddChild(model)
	skin := &scenemodel.Skin{Name: "rig"}
	joint := func(name string, parent *scene3d.Node, x, y float32) *scene3d.Node {
		j := scene3d.NewNode(name)
		j.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: x, Y: y}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		_ = parent.AddChild(j)
		inv, _ := j.WorldMatrix().Inverse()
		skin.Joints = append(skin.Joints, j)
		skin.InverseBind = append(skin.InverseBind, inv)
		return j
	}
	arm := joint("lowerarm_l", root, 0, 0)
	joint("lowerarm_twist_01_l", arm, 0, 0.5)
	hand := joint("hand_l", arm, 0, 1)
	i1 := joint("index_01_l", hand, 0.25, 1)
	joint("index_02_l", i1, 0, 0.75)
	t1 := joint("thumb_01_l", hand, 0.75, 1)
	joint("thumb_02_l", t1, 0, 0.75)
	const lowerarm, twist, handJ, index1, thumb1 = 0, 1, 2, 3, 5

	cols, rows := 8, 32
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			x, y := float32(c)/float32(cols), 4*float32(r)/float32(rows)
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: x, Y: y / 4})
			f := uint16(index1)
			if x >= 0.5 {
				f = thumb1
			}
			switch {
			case y < 1:
				ps.Joints = append(ps.Joints, [4]uint16{lowerarm, twist})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.98, Y: 0.02})
			case y <= 2:
				ps.Joints = append(ps.Joints, [4]uint16{handJ})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
			case y <= 2.75:
				w := (y - 2) / 0.75
				ps.Joints = append(ps.Joints, [4]uint16{handJ, f})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
			default:
				w := (y - 2.75) / 1.25
				ps.Joints = append(ps.Joints, [4]uint16{f, f + 1})
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
			}
		}
	}
	for r := range rows {
		for c := range cols {
			v := uint32(r*(cols+1) + c)
			m.Indices = append(m.Indices, v, v+1, v+uint32(cols)+1, v+1, v+uint32(cols)+2, v+uint32(cols)+1)
		}
	}
	d := &scenemodel.Drawable{Node: model, Object: "hand_model", Skin: skin, Parts: []scenemodel.Part{{
		Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
		Material: scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 0.8, Y: 0.6, Z: 0.5, W: 1}},
	}}}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"hand_model": model},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := scene.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// glbLevelSkins returns, by LOD level, the joint names of the skin of each mesh node of the binary glTF at path, and the document.
func glbLevelSkins(t *testing.T, path string) (map[int][]string, *gltf.Document) {
	t.Helper()
	g, err := gltf.Load(mustRead(t, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int][]string{}
	for _, n := range g.Nodes {
		if n.Mesh < 0 {
			continue
		}
		if n.Skin < 0 {
			t.Fatalf("mesh node %q has no skin", n.Name)
		}
		level := 0
		if _, lv, ok := gltf.ParseLODNodeName(n.Name); ok {
			level = lv
		}
		var names []string
		for _, j := range g.Skins[n.Skin].Joints {
			names = append(names, g.Nodes[j].Name)
		}
		out[level] = names
	}
	return out, g
}

// skinVertex poses position p with influences js and ws through joint matrices jm.
func skinVertex(jm []math3d.Mat4, p math3d.Vec3, js [4]uint16, ws math3d.Vec4) math3d.Vec3 {
	var out math3d.Vec3
	for k, w := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
		if w != 0 {
			out = out.Add(jm[js[k]].TransformPoint(p).Scale(w))
		}
	}
	return out
}

func TestLODGenBoneLOD(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hand.glb")
	writeHandRigGLB(t, in)
	run := func(out string, extra ...string) lodgenResult {
		t.Helper()
		args := append([]string{"lodgen", in, "-ratios", "1,0.6,0.35", "-o", out, "-json"}, extra...)
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		var doc lodgenResult
		decodeOne(t, stdout, &doc)
		return doc
	}

	plain := filepath.Join(dir, "plain.glb")
	if doc := run(plain); doc.Levels[0].Joints != 0 || doc.Levels[2].Joints != 0 {
		t.Fatalf("lodgen without -bone-lod reports joints %+v", doc.Levels)
	}
	noop := filepath.Join(dir, "noop.glb")
	run(noop, "-bone-lod", "2:face")
	if !bytes.Equal(mustRead(t, plain), mustRead(t, noop)) {
		t.Fatal("-bone-lod that drops no joint changed the output")
	}

	out := filepath.Join(dir, "lod.glb")
	doc := run(out, "-bone-lod", "2:fingers")
	if got := []int{doc.Levels[0].Joints, doc.Levels[1].Joints, doc.Levels[2].Joints}; !slices.Equal(got, []int{7, 7, 3}) {
		t.Fatalf("joints by level %v, want [7 7 3]", got)
	}
	if !slices.Equal(doc.Levels[2].DroppedJoints, handRigFingers) || len(doc.Levels[1].DroppedJoints) != 0 {
		t.Fatalf("dropped joints %v / %v, want the fingers on level 2 only", doc.Levels[1].DroppedJoints, doc.Levels[2].DroppedJoints)
	}
	skins, g := glbLevelSkins(t, out)
	if len(skins[0]) != 7 || len(skins[1]) != 7 || !slices.Equal(skins[2], []string{"lowerarm_l", "lowerarm_twist_01_l", "hand_l"}) {
		t.Fatalf("skins by level %v", skins)
	}
	// The finger vertices of level 2 follow the hand bone alone.
	fingers := 0
	for _, n := range g.Nodes {
		if _, lv, ok := gltf.ParseLODNodeName(n.Name); !ok || lv != 2 || n.Mesh < 0 {
			continue
		}
		for _, p := range g.Meshes[n.Mesh].Primitives {
			for v, pos := range p.Positions {
				if pos.Y <= 2.8 {
					continue
				}
				fingers++
				js, ws := p.Joints0[v], p.Weights0[v]
				var onHand float32
				for k, w := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
					if w != 0 && g.Nodes[g.Skins[n.Skin].Joints[js[k]]].Name == "hand_l" {
						onHand += w
					}
				}
				if math.Abs(float64(onHand-1)) > 1e-5 {
					t.Fatalf("level 2 finger vertex %v weighs %v on hand_l, want 1 (joints %v weights %v)", pos, onHand, js, ws)
				}
			}
		}
	}
	if fingers == 0 {
		t.Fatal("level 2 kept no finger vertex")
	}

	// NSGo Game binds level 2 to the finest skin, and a palm vertex poses the same on both levels.
	sc, _, err := loadMeshInput(out)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", out, err)
	}
	var d *scenemodel.Drawable
	for _, dd := range sc.Built.Drawables {
		if dd.Skin != nil && len(dd.Parts) == 1 && len(dd.Parts[0].LODs) == 3 {
			d = dd
		}
	}
	if d == nil {
		t.Fatal("NSGo Game did not load the three-level skinned chain")
	}
	hand := slices.IndexFunc(d.Skin.Joints, func(n *scene3d.Node) bool { return n.Name == "hand_l" })
	if hand < 0 {
		t.Fatal("no hand_l joint")
	}
	hn := d.Skin.Joints[hand]
	pose := hn.Local
	pose.Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.6)
	hn.SetLocal(pose)
	jm := d.Skin.JointMatrices(nil, d.Node)
	base, coarse := d.Parts[0], d.Parts[0].LODs[2]
	compared := 0
	for v, p := range coarse.Mesh.Positions {
		if p.Y < 1 || p.Y > 2 {
			continue
		}
		b := slices.Index(base.Mesh.Positions, p)
		if b < 0 {
			continue
		}
		got := skinVertex(jm, p, coarse.Skin.Joints[v], coarse.Skin.Weights[v])
		want := skinVertex(jm, p, base.Skin.Joints[b], base.Skin.Weights[b])
		if got.Sub(want).Len() > 1e-5 {
			t.Fatalf("palm vertex %v poses to %v on level 2, %v on level 0", p, got, want)
		}
		if p == (math3d.Vec3{X: 1, Y: 2}) || p == (math3d.Vec3{Y: 2}) {
			if jm[hand].TransformPoint(p).Sub(got).Len() > 1e-5 {
				t.Fatalf("palm vertex %v does not follow hand_l", p)
			}
		}
		compared++
	}
	if compared == 0 {
		t.Fatal("no palm vertex of level 2 is a vertex of level 0")
	}

	again := filepath.Join(dir, "again.glb")
	run(again, "-bone-lod", "2:fingers")
	if !bytes.Equal(mustRead(t, out), mustRead(t, again)) {
		t.Fatal("-bone-lod output differs between runs")
	}

	// kiln glbopt keeps the levels and their skins.
	opt := filepath.Join(dir, "opt.glb")
	if code, stdout, stderr := runCapture(t, "glbopt", out, "-o", opt, "-json"); code != ExitOK {
		t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if optSkins, _ := glbLevelSkins(t, opt); len(optSkins[0]) != 7 || len(optSkins[2]) != 3 {
		t.Fatalf("skins by level after glbopt %v", optSkins)
	}
	osc, _, err := loadMeshInput(opt)
	if err != nil || osc == nil || osc.Built == nil {
		t.Fatalf("load %s: %v", opt, err)
	}
	if !slices.ContainsFunc(osc.Built.Drawables, func(dd *scenemodel.Drawable) bool {
		return dd.Skin != nil && len(dd.Parts) == 1 && len(dd.Parts[0].LODs) == 3
	}) {
		t.Fatal("NSGo Game did not load the chain glbopt wrote")
	}

	// -bone-lod-min-weight drops the twist joint from both coarser levels, and the per-level files carry the same skins.
	dirOut := filepath.Join(dir, "levels")
	code, stdout, stderr := runCapture(t, "lodgen", in, "-ratios", "1,0.6,0.35", "-out-dir", dirOut, "-bone-lod", "2:fingers", "-bone-lod-min-weight", "0.05", "-json")
	if code != ExitOK {
		t.Fatalf("lodgen -out-dir: exit %d\n%s\n%s", code, stdout, stderr)
	}
	decodeOne(t, stdout, &doc)
	if got := []int{doc.Levels[0].Joints, doc.Levels[1].Joints, doc.Levels[2].Joints}; !slices.Equal(got, []int{7, 6, 2}) {
		t.Fatalf("joints by level with -bone-lod-min-weight %v, want [7 6 2]", got)
	}
	if level2, _ := glbLevelSkins(t, filepath.Join(dirOut, "hand_LOD2.glb")); !slices.Equal(level2[0], []string{"lowerarm_l", "hand_l"}) {
		t.Fatalf("hand_LOD2.glb skin %v, want lowerarm_l and hand_l", level2)
	}
}

func TestLODGenBoneLODUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hand.glb")
	writeHandRigGLB(t, in)
	for _, extra := range [][]string{
		{"-bone-lod", "3:fingers"},
		{"-bone-lod", "0:fingers"},
		{"-bone-lod", "2:finger"},
		{"-bone-lod", "2"},
		{"-bone-lod", "1:face;1:twist"},
		{"-bone-lod", "2:[x"},
		{"-bone-lod-min-weight", "1"},
		{"-bone-lod-min-weight", "-0.1"},
	} {
		args := append([]string{"lodgen", in, "-ratios", "1,0.6,0.35", "-o", filepath.Join(dir, "x.glb")}, extra...)
		if code, _, stderr := runCapture(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d\n%s", extra, code, ExitUsage, stderr)
		}
	}
}
