package cli

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

var handRigFingers = []string{"index_01_l", "index_02_l", "thumb_01_l", "thumb_02_l"}

// writeHandRigGLB writes a forearm, palm and two two-joint fingers as one grid up Y, skinned to lowerarm_l, a lowerarm_twist_01_l that weighs 0.02 on the forearm, hand_l, which alone poses the palm (1 <= y <= 2), and the index (x < 0.5) and thumb finger joints above it. With clip it also writes a "wave" clip that turns hand_l, index_01_l and thumb_01_l.
func writeHandRigGLB(t *testing.T, path string, clip bool) {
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
	var anims []scenemodel.GLBAnimation
	if clip {
		turn := func(n *scene3d.Node, angle float32) scenemodel.GLBChannel {
			return scenemodel.GLBChannel{Node: n, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, angle)}}
		}
		anims = []scenemodel.GLBAnimation{{Name: "wave", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{turn(hand, 0.4), turn(i1, 0.8), turn(t1, -0.8)}}}
	}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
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
	writeHandRigGLB(t, in, false)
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
	writeHandRigGLB(t, in, false)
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

// glbSkeleton returns the parent name of every node of the binary glTF at path by node name, and the target node names of each animation's channels.
func glbSkeleton(t *testing.T, path string) (map[string]string, [][]string) {
	t.Helper()
	g, err := gltf.Load(mustRead(t, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	parents := map[string]string{}
	for _, n := range g.Nodes {
		parents[n.Name] = ""
	}
	for _, n := range g.Nodes {
		for _, c := range n.Children {
			parents[g.Nodes[c].Name] = n.Name
		}
	}
	var clips [][]string
	for _, a := range g.Animations {
		var targets []string
		for _, ch := range a.Channels {
			targets = append(targets, g.Nodes[ch.TargetNode].Name)
		}
		clips = append(clips, targets)
	}
	return parents, clips
}

func TestLODGenBoneLODOutDirKeepsSkeleton(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hand.glb")
	writeHandRigGLB(t, in, true)
	lodgen := func(out string, extra ...string) {
		t.Helper()
		args := append([]string{"lodgen", in, "-ratios", "1,0.6,0.35", "-out-dir", out}, extra...)
		if code, stdout, stderr := runCapture(t, args...); code != ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
	}
	levels := filepath.Join(dir, "levels")
	lodgen(levels, "-bone-lod", "2:fingers", "-bone-lod-min-weight", "0.05")

	wantSkins := [][]string{
		{"lowerarm_l", "lowerarm_twist_01_l", "hand_l", "index_01_l", "index_02_l", "thumb_01_l", "thumb_02_l"},
		{"lowerarm_l", "hand_l", "index_01_l", "index_02_l", "thumb_01_l", "thumb_02_l"},
		{"lowerarm_l", "hand_l"},
	}
	base, baseClips := glbSkeleton(t, filepath.Join(levels, "hand_LOD0.glb"))
	for _, j := range wantSkins[0] {
		if _, ok := base[j]; !ok {
			t.Fatalf("hand_LOD0.glb has no node %q: %v", j, base)
		}
	}
	baseBind := map[string]math3d.Mat4{}
	if len(baseClips) != 1 || len(baseClips[0]) != 3 {
		t.Fatalf("hand_LOD0.glb clips %v, want one clip of three channels", baseClips)
	}
	for i, want := range wantSkins {
		file := filepath.Join(levels, fmt.Sprintf("hand_LOD%d.glb", i))
		if skins, _ := glbLevelSkins(t, file); !slices.Equal(skins[0], want) {
			t.Fatalf("%s skin %v, want %v", file, skins[0], want)
		}
		// Every level carries LOD0's skeleton and clip channels; only its skin binds fewer joints.
		parents, clips := glbSkeleton(t, file)
		if !maps.Equal(parents, base) {
			t.Fatalf("%s nodes by parent %v, want LOD0's %v", file, parents, base)
		}
		if !reflect.DeepEqual(clips, baseClips) {
			t.Fatalf("%s clip channels %v, want LOD0's %v", file, clips, baseClips)
		}
		// NSGo Game loads the level with its reduced skin and the clip.
		sc, _, err := loadMeshInput(file)
		if err != nil || sc == nil || sc.Built == nil {
			t.Fatalf("load %s: %v", file, err)
		}
		var d *scenemodel.Drawable
		for _, dd := range sc.Built.Drawables {
			if dd.Skin != nil {
				d = dd
			}
		}
		if d == nil || len(d.Skin.Joints) != len(want) {
			t.Fatalf("NSGo Game loaded %s without its %d-joint skin", file, len(want))
		}
		// Each kept joint keeps its inverse bind matrix.
		for k, n := range d.Skin.Joints {
			if i == 0 {
				baseBind[n.Name] = d.Skin.InverseBind[k]
			} else if d.Skin.InverseBind[k] != baseBind[n.Name] {
				t.Fatalf("%s joint %q inverse bind %v, want LOD0's %v", file, n.Name, d.Skin.InverseBind[k], baseBind[n.Name])
			}
		}
		clipsLoaded, drops := scenefbx.ModelClips(sc.Built, 30)
		if len(drops) != 0 || len(clipsLoaded) != 1 || len(clipsLoaded[0].Animation.Channels) != 3 {
			t.Fatalf("NSGo Game read clips %+v (drops %v) from %s, want one clip of three channels", clipsLoaded, drops, file)
		}
	}

	again := filepath.Join(dir, "again")
	lodgen(again, "-bone-lod", "2:fingers", "-bone-lod-min-weight", "0.05")
	for i := range wantSkins {
		name := fmt.Sprintf("hand_LOD%d.glb", i)
		if !bytes.Equal(mustRead(t, filepath.Join(levels, name)), mustRead(t, filepath.Join(again, name))) {
			t.Fatalf("%s differs between runs", name)
		}
	}
	plain := filepath.Join(dir, "plain")
	lodgen(plain)
	noop := filepath.Join(dir, "noop")
	lodgen(noop, "-bone-lod", "2:face")
	for i := range wantSkins {
		name := fmt.Sprintf("hand_LOD%d.glb", i)
		if !bytes.Equal(mustRead(t, filepath.Join(plain, name)), mustRead(t, filepath.Join(noop, name))) {
			t.Fatalf("%s: -bone-lod that drops no joint changed the output", name)
		}
	}
	if !bytes.Equal(mustRead(t, filepath.Join(plain, "hand_LOD0.glb")), mustRead(t, filepath.Join(levels, "hand_LOD0.glb"))) {
		t.Fatal("-bone-lod changed the finest level's file")
	}
}

// envelopeArmYAML is a capsule arm skinned by envelopes (ObjectDoc.Skin) to a forearm, hand and two-joint index finger chain.
const envelopeArmYAML = `version: 4
name: EnvelopeArm
layers:
  - name: main
    objects:
      - id: lowerarm_l
        children:
          - id: hand_l
            "y": 0.8
            children:
              - id: index_01_l
                "y": 0.5
                children:
                  - id: index_02_l
                    "y": 0.4
      - id: arm
        "y": 0.85
        scaleX: 0.3
        scaleZ: 0.3
        mesh: capsule
        skin:
          joints: [lowerarm_l, hand_l, index_01_l, index_02_l]
`

func TestLODGenBoneLODEnvelopeSkin(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "arm.scene.yaml")
	if err := os.WriteFile(in, []byte(envelopeArmYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(extra ...string) lodgenResult {
		t.Helper()
		args := append([]string{"lodgen", in, "-ratios", "1,0.6,0.35", "-json"}, extra...)
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		var doc lodgenResult
		decodeOne(t, stdout, &doc)
		return doc
	}

	plain := filepath.Join(dir, "plain.glb")
	run("-o", plain)
	noop := filepath.Join(dir, "noop.glb")
	run("-o", noop, "-bone-lod", "2:face")
	if !bytes.Equal(mustRead(t, plain), mustRead(t, noop)) {
		t.Fatal("-bone-lod that drops no joint changed the output")
	}

	out := filepath.Join(dir, "lod.glb")
	doc := run("-o", out, "-bone-lod", "2:fingers")
	if len(doc.Diagnostics) != 0 {
		t.Fatalf("diagnostics %+v", doc.Diagnostics)
	}
	if got := []int{doc.Levels[0].Joints, doc.Levels[1].Joints, doc.Levels[2].Joints}; !slices.Equal(got, []int{4, 4, 2}) {
		t.Fatalf("joints by level %v, want [4 4 2]", got)
	}
	if !slices.Equal(doc.Levels[2].DroppedJoints, []string{"index_01_l", "index_02_l"}) {
		t.Fatalf("level 2 dropped %v, want the index joints", doc.Levels[2].DroppedJoints)
	}
	if skins, _ := glbLevelSkins(t, out); len(skins[0]) != 4 || len(skins[1]) != 4 || !slices.Equal(skins[2], []string{"lowerarm_l", "hand_l"}) {
		t.Fatalf("skins by level %v", skins)
	}

	// NSGo Game binds level 2 to the finest skin, and with hand_l turned every vertex of level 2 poses as it does without -bone-lod: the finger joints, which follow the hand, carried part of its weight.
	posed := func(file string) ([]math3d.Vec3, int) {
		t.Helper()
		sc, _, err := loadMeshInput(file)
		if err != nil || sc == nil || sc.Built == nil {
			t.Fatalf("load %s: %v", file, err)
		}
		var d *scenemodel.Drawable
		for _, dd := range sc.Built.Drawables {
			if dd.Skin != nil && len(dd.Parts) == 1 && len(dd.Parts[0].LODs) == 3 {
				d = dd
			}
		}
		if d == nil {
			t.Fatalf("NSGo Game did not load the three-level skinned chain of %s", file)
		}
		hand := slices.IndexFunc(d.Skin.Joints, func(n *scene3d.Node) bool { return n.Name == "hand_l" })
		if hand < 0 {
			t.Fatalf("%s has no hand_l joint", file)
		}
		hn := d.Skin.Joints[hand]
		pose := hn.Local
		pose.Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.6)
		hn.SetLocal(pose)
		jm := d.Skin.JointMatrices(nil, d.Node)
		coarse := d.Parts[0].LODs[2]
		var out []math3d.Vec3
		onFingers := 0
		for v, p := range coarse.Mesh.Positions {
			js, ws := coarse.Skin.Joints[v], coarse.Skin.Weights[v]
			for k, w := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
				if n := d.Skin.Joints[js[k]].Name; w > 0.01 && (n == "index_01_l" || n == "index_02_l") {
					onFingers++
					break
				}
			}
			out = append(out, skinVertex(jm, p, js, ws))
		}
		return out, onFingers
	}
	got, gotFingers := posed(out)
	want, wantFingers := posed(plain)
	if len(got) != len(want) || gotFingers != 0 || wantFingers == 0 {
		t.Fatalf("level 2 has %d vertices (%d on finger joints), %d without -bone-lod (%d on finger joints)", len(got), gotFingers, len(want), wantFingers)
	}
	for v := range got {
		if got[v].Sub(want[v]).Len() > 1e-4 {
			t.Fatalf("level 2 vertex %d poses to %v, %v without -bone-lod", v, got[v], want[v])
		}
	}

	again := filepath.Join(dir, "again.glb")
	run("-o", again, "-bone-lod", "2:fingers")
	if !bytes.Equal(mustRead(t, out), mustRead(t, again)) {
		t.Fatal("-bone-lod output differs between runs")
	}

	// The per-level files keep the whole skeleton; level 2's skin binds two joints.
	levels := filepath.Join(dir, "levels")
	run("-out-dir", levels, "-bone-lod", "2:fingers")
	baseNodes, _ := glbSkeleton(t, filepath.Join(levels, "arm_LOD0.glb"))
	for i, want := range []int{4, 4, 2} {
		file := filepath.Join(levels, fmt.Sprintf("arm_LOD%d.glb", i))
		if skins, _ := glbLevelSkins(t, file); len(skins[0]) != want {
			t.Fatalf("%s skin %v, want %d joints", file, skins[0], want)
		}
		if nodes, _ := glbSkeleton(t, file); !maps.Equal(nodes, baseNodes) {
			t.Fatalf("%s nodes by parent %v, want LOD0's %v", file, nodes, baseNodes)
		}
	}
}
