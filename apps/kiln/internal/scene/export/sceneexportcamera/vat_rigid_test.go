package sceneexportcamera

import (
	"bytes"
	"encoding/json"
	"image"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func vatQuad(size float32) render3d.Mesh {
	n := math3d.Vec3{Z: 1}
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: -size, Y: -size}, {X: size, Y: -size}, {X: -size, Y: size}, {X: size, Y: size}},
		Normals:   []math3d.Vec3{n, n, n, n},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}},
		Indices:   []uint32{0, 1, 2, 1, 3, 2},
	}
}

func vatQuatChannel(node int, times []float32, qs ...math3d.Quat) gltf.AnimationChannel {
	vals := make([]float32, 0, 4*len(qs))
	for _, q := range qs {
		vals = append(vals, q.X, q.Y, q.Z, q.W)
	}
	return gltf.AnimationChannel{TargetNode: node, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: vals, Stride: 4}
}

func vatVecChannel(node int, times []float32, vs ...math3d.Vec3) gltf.AnimationChannel {
	vals := make([]float32, 0, 3*len(vs))
	for _, v := range vs {
		vals = append(vals, v.X, v.Y, v.Z)
	}
	return gltf.AnimationChannel{TargetNode: node, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: vals, Stride: 3}
}

// makeRigidVATTestScene builds two rigid quads: "spinner" at the origin and "flipper" resting at (3, 0, 0) turned 30 degrees about Z.
// Clip "spin" turns the spinner a quarter turn about Y while the flipper rises one unit and turns a quarter turn about X; clip "bob" lifts the flipper and sets it back down.
func makeRigidVATTestScene(t *testing.T) *scenemodel.Built {
	t.Helper()
	root := scene3d.NewNode("main")
	a := scene3d.NewNode("spinner")
	b := scene3d.NewNode("flipper")
	restB := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/6)
	b.SetPosition(math3d.Vec3{X: 3})
	b.SetRotation(restB)
	for _, n := range []*scene3d.Node{a, b} {
		if err := root.AddChild(n); err != nil {
			t.Fatalf("AddChild: %v", err)
		}
	}
	id := math3d.QuatIdentity()
	turnY := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/2)
	turnX := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, math.Pi/2).Mul(restB)
	spin := gltf.Animation{Name: "spin", Duration: 1, Channels: []gltf.AnimationChannel{
		vatQuatChannel(0, []float32{0, 1}, id, turnY),
		vatVecChannel(1, []float32{0, 1}, math3d.Vec3{X: 3}, math3d.Vec3{X: 3, Y: 1}),
		vatQuatChannel(1, []float32{0, 1}, restB, turnX),
	}}
	bob := gltf.Animation{Name: "bob", Duration: 1, Channels: []gltf.AnimationChannel{
		vatVecChannel(1, []float32{0, 0.5, 1}, math3d.Vec3{X: 3}, math3d.Vec3{X: 3, Y: 2}, math3d.Vec3{X: 3}),
	}}
	model := &scenemodel.Model{
		Doc:   &gltf.Document{Nodes: []gltf.Node{{Name: "spinner"}, {Name: "flipper"}}, Animations: []gltf.Animation{spin, bob}},
		Nodes: []*scene3d.Node{a, b},
	}
	mk := func(n *scene3d.Node, id uint32, size float32) *scenemodel.Drawable {
		return &scenemodel.Drawable{Node: n, Object: n.Name, Parts: []scenemodel.Part{{Mesh: vatQuad(size), MeshID: id, MaterialID: id}}}
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"spinner": a, "flipper": b},
		Drawables: []*scenemodel.Drawable{mk(a, 1, 0.5), mk(b, 2, 0.75)},
		Models:    map[string]*scenemodel.Model{"rig": model},
		Meshes:    2,
		Materials: 2,
	}
}

// vatExpectedWorld is the world matrix of model node ni at time t of anim, computed straight from the channel samples.
func vatExpectedWorld(m *scenemodel.Model, anim *gltf.Animation, ni int, t float32) math3d.Mat4 {
	local := m.Nodes[ni].Local
	pos, rot := local.Pos, local.Rot
	for ci := range anim.Channels {
		ch := &anim.Channels[ci]
		if ch.TargetNode != ni {
			continue
		}
		s := ch.Sample(t)
		switch ch.Path {
		case gltf.PathTranslation:
			pos = s.Translation
		case gltf.PathRotation:
			rot = s.Rotation.Norm()
		}
	}
	return math3d.TRS(pos, rot, math3d.Vec3{X: 1, Y: 1, Z: 1})
}

type vatMeshVertex struct {
	pos, nrm [3]float64
	piece    int
	pivot    [3]float64
}

// readRigidVATMesh reads every vertex of a rigid VAT mesh the way a shader sees it: POSITION, NORMAL, TEXCOORD_1 and TEXCOORD_2.
func readRigidVATMesh(t *testing.T, glb []byte) []vatMeshVertex {
	t.Helper()
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		t.Fatalf("newGLBEditor: %v", err)
	}
	var out []vatMeshVertex
	for _, mesh := range ed.Meshes {
		var prims []struct {
			Attributes map[string]int `json:"attributes"`
		}
		if err := json.Unmarshal(mesh["primitives"], &prims); err != nil {
			t.Fatalf("primitives: %v", err)
		}
		for _, p := range prims {
			pos, err := ed.ReadVec3FloatAccessor(p.Attributes["POSITION"])
			if err != nil {
				t.Fatalf("POSITION: %v", err)
			}
			nrm, err := ed.ReadVec3FloatAccessor(p.Attributes["NORMAL"])
			if err != nil {
				t.Fatalf("NORMAL: %v", err)
			}
			uv1, err := ed.ReadVec2FloatAccessor(p.Attributes["TEXCOORD_1"])
			if err != nil {
				t.Fatalf("TEXCOORD_1: %v", err)
			}
			uv2acc, ok := p.Attributes["TEXCOORD_2"]
			if !ok {
				t.Fatalf("rigid VAT mesh has no TEXCOORD_2")
			}
			uv2, err := ed.ReadVec2FloatAccessor(uv2acc)
			if err != nil {
				t.Fatalf("TEXCOORD_2: %v", err)
			}
			for i := range pos {
				out = append(out, vatMeshVertex{
					pos:   [3]float64{float64(pos[i].X), float64(pos[i].Y), float64(pos[i].Z)},
					nrm:   [3]float64{float64(nrm[i].X), float64(nrm[i].Y), float64(nrm[i].Z)},
					piece: int(math.Round(float64(uv1[i][0]))),
					pivot: [3]float64{float64(uv1[i][1]), float64(uv2[i][0]), float64(uv2[i][1])},
				})
			}
		}
	}
	return out
}

// vatTexel reads texel (x, y) of a VAT texture as raw values, undoing the PNG encoding vat.json describes.
func vatTexel(t *testing.T, res *sceneclothproxy.VATBakeResult, rot bool, x, y int) [4]float64 {
	t.Helper()
	m := res.Metadata
	img, exr := res.PositionImage, res.PositionEXR
	if rot {
		img, exr = res.RotationImage, res.RotationEXR
	}
	if exr != nil {
		v := exr.At(x, y)
		return [4]float64{float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])}
	}
	c := img.(*image.NRGBA64).NRGBA64At(x, y)
	e := [4]float64{float64(c.R) / 65535, float64(c.G) / 65535, float64(c.B) / 65535, float64(c.A) / 65535}
	if rot {
		return [4]float64{2*e[0] - 1, 2*e[1] - 1, 2*e[2] - 1, 2*e[3] - 1}
	}
	var out [4]float64
	for c := range 3 {
		out[c] = m.BoundsMin[c] + e[c]*(m.BoundsMax[c]-m.BoundsMin[c])
	}
	return out
}

func vatRotate(q [4]float64, v [3]float64) [3]float64 {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	x, y, z, w := q[0]/l, q[1]/l, q[2]/l, q[3]/l
	// rotate(q, v) = v + 2 * cross(q.xyz, cross(q.xyz, v) + q.w * v), as vat.json spells it.
	cx := y*v[2] - z*v[1] + w*v[0]
	cy := z*v[0] - x*v[2] + w*v[1]
	cz := x*v[1] - y*v[0] + w*v[2]
	return [3]float64{
		v[0] + 2*(y*cz-z*cy),
		v[1] + 2*(z*cx-x*cz),
		v[2] + 2*(x*cy-y*cx),
	}
}

func TestVATBakeRigidReconstructsVertices(t *testing.T) {
	for _, tc := range []struct {
		format string
		tol    float64
	}{
		{sceneclothproxy.VATFormatPNG16, 1e-3},
		{sceneclothproxy.VATFormatEXRFloat, 1e-5},
	} {
		t.Run(tc.format, func(t *testing.T) {
			built := makeRigidVATTestScene(t)
			res, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Mode: sceneclothproxy.VATModeRigid, Clip: "spin", Frames: 5, Format: tc.format})
			if err != nil {
				t.Fatalf("BakeVAT: %v", err)
			}
			m := res.Metadata
			if m.Mode != sceneclothproxy.VATModeRigid || m.PieceCount != 2 || m.VertexCount != 8 || m.TexWidth != 2 || m.TexHeight != 5 || m.NormTexture != "" || res.NormalImage != nil {
				t.Fatalf("unexpected rigid layout: %+v", m)
			}
			model := built.Models["rig"]
			anim := &model.Doc.Animations[0]
			restWorld := []math3d.Mat4{vatExpectedWorld(model, anim, 0, 0), vatExpectedWorld(model, anim, 1, 0)}

			verts := readRigidVATMesh(t, res.StaticMeshGLB)
			if len(verts) != 8 {
				t.Fatalf("mesh vertices = %d, want 8", len(verts))
			}
			for fi := range m.FrameCount {
				tSec := float32(fi) / float32(m.FrameCount-1)
				for _, v := range verts {
					pivotPos := vatTexel(t, res, false, v.piece, fi)
					q := vatTexel(t, res, true, v.piece, fi)
					d := vatRotate(q, [3]float64{v.pos[0] - v.pivot[0], v.pos[1] - v.pivot[1], v.pos[2] - v.pivot[2]})
					got := [3]float64{pivotPos[0] + d[0], pivotPos[1] + d[1], pivotPos[2] + d[2]}

					inv, _ := restWorld[v.piece].Inverse()
					rel := vatExpectedWorld(model, anim, v.piece, tSec).Mul(inv)
					w := rel.TransformPoint(math3d.Vec3{X: float32(v.pos[0]), Y: float32(v.pos[1]), Z: float32(v.pos[2])})
					want := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
					if sceneclothproxy.VatDist(got, want) > tc.tol {
						t.Errorf("frame %d piece %d vertex %v: reconstructed %v, want %v", fi, v.piece, v.pos, got, want)
					}
					wn := rel.TransformDir(math3d.Vec3{X: float32(v.nrm[0]), Y: float32(v.nrm[1]), Z: float32(v.nrm[2])})
					if gn := vatRotate(q, v.nrm); sceneclothproxy.VatDist(gn, [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}) > tc.tol {
						t.Errorf("frame %d piece %d normal: reconstructed %v, want %v", fi, v.piece, gn, wn)
					}
				}
			}
			// The flipper's pivot is the centre of its rest bounds, which its rest transform puts at (3, 0, 0).
			for _, v := range verts {
				if v.piece == 1 && sceneclothproxy.VatDist(v.pivot, [3]float64{3, 0, 0}) > 1e-5 {
					t.Fatalf("flipper pivot = %v, want (3, 0, 0)", v.pivot)
				}
			}
			if pos := built.Models["rig"].Nodes[1].Local.Pos; math.Abs(float64(pos.Y)) > 1e-6 {
				t.Errorf("source scene not restored to rest pose: %v", pos)
			}
		})
	}
}

func TestVATBakeMultiClipTable(t *testing.T) {
	built := makeRigidVATTestScene(t)
	res, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Mode: sceneclothproxy.VATModeRigid, Clips: []string{"spin", "bob"}, FPS: 10})
	if err != nil {
		t.Fatalf("BakeVAT rigid: %v", err)
	}
	m := res.Metadata
	want := []sceneclothproxy.VATClip{
		{Name: "spin", StartRow: 0, FrameCount: 10, FPS: 10, Duration: 1, Loop: false},
		{Name: "bob", StartRow: 10, FrameCount: 10, FPS: 10, Duration: 1, Loop: true},
	}
	if m.Clip != "spin,bob" || m.FrameCount != 20 || m.TexHeight != 20 || len(m.Clips) != 2 || m.Clips[0] != want[0] || m.Clips[1] != want[1] {
		t.Fatalf("clip table = %+v (clip %q, frames %d, height %d), want %+v", m.Clips, m.Clip, m.FrameCount, m.TexHeight, want)
	}
	// Frame 5 of bob (t = 0.5) holds the flipper at its peak, (3, 2, 0).
	if p := vatTexel(t, res, false, 1, m.Clips[1].StartRow+5); sceneclothproxy.VatDist([3]float64{p[0], p[1], p[2]}, [3]float64{3, 2, 0}) > 1e-3 {
		t.Errorf("bob frame 5 flipper pivot = %v, want (3, 2, 0)", p)
	}

	// Soft mode with wrapped rows: each frame spans three rows, so bob starts at row 30.
	soft, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Clips: []string{"spin", "bob"}, FPS: 10, MaxWidth: 3, Format: sceneclothproxy.VATFormatEXRHalf})
	if err != nil {
		t.Fatalf("BakeVAT soft: %v", err)
	}
	sm := soft.Metadata
	if sm.RowsPerFrame != 3 || sm.TexHeight != 60 || sm.Clips[1].StartRow != 30 || !sm.Clips[1].Loop || sm.Clips[0].Loop {
		t.Fatalf("soft clip table = %+v, rows/frame %d, height %d", sm.Clips, sm.RowsPerFrame, sm.TexHeight)
	}
	// Vertex 4 (the flipper's first) at bob frame 5 sits on row 30 + 5*3 + 4/3 = 46, column 4%3 = 1, lifted by 2.
	rest := soft.PositionEXR.At(1, 1)
	peak := soft.PositionEXR.At(1, 46)
	if math.Abs(float64(peak[1]-rest[1])-2) > 2e-3 || math.Abs(float64(peak[0]-rest[0])) > 2e-3 {
		t.Errorf("soft bob peak vertex 4 = %v, rest %v, want lifted by 2", peak, rest)
	}

	if _, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Clip: "spin", Clips: []string{"bob"}}); err == nil {
		t.Error("clip with clips: want error")
	}
	if _, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Clips: []string{"spin", "spin"}}); err == nil {
		t.Error("duplicate clip: want error")
	}
	if _, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Clips: []string{"spin", "missing"}}); err == nil {
		t.Error("missing clip: want error")
	}
}

func TestVATBakeEXRFloatRoundTrip(t *testing.T) {
	built, _ := makeSkinnedVATTestScene(t)
	res, err := sceneclothproxy.BakeVAT(built, sceneclothproxy.VATBakeOptions{Clip: "bend", Frames: 5, Format: sceneclothproxy.VATFormatEXRFloat})
	if err != nil {
		t.Fatalf("BakeVAT: %v", err)
	}
	m := res.Metadata
	if m.Format != sceneclothproxy.VATFormatEXRFloat || m.BitDepth != 32 || m.PosTexture != "pos.exr" || m.NormTexture != "norm.exr" || res.PositionImage != nil {
		t.Fatalf("unexpected exr-float metadata: %+v", m)
	}
	// EXR stores raw world positions: the tip vertices end at Y = 1.5, Z = 0.5.
	if p := res.PositionEXR.At(2, 4); math.Abs(float64(p[1])-1.5) > 1e-5 || math.Abs(float64(p[2])-0.5) > 1e-5 {
		t.Fatalf("frame 4 vertex 2 = %v, want Y 1.5, Z 0.5", p)
	}
	for _, img := range []*mediaexr.LinearImage{res.PositionEXR, res.NormalEXR} {
		var buf bytes.Buffer
		if err := mediaexr.EncodeLinearEXR(&buf, img, true); err != nil {
			t.Fatalf("EncodeLinearEXR: %v", err)
		}
		w, h, ch, err := mediaexr.DecodeMultiLayerEXR(&buf)
		if err != nil {
			t.Fatalf("DecodeMultiLayerEXR: %v", err)
		}
		if w != img.Width || h != img.Height {
			t.Fatalf("decoded %dx%d, want %dx%d", w, h, img.Width, img.Height)
		}
		for c, name := range []string{"R", "G", "B", "A"} {
			for i, v := range ch[name] {
				if math.Float32bits(v) != math.Float32bits(img.Pix[4*i+c]) {
					t.Fatalf("channel %s texel %d = %v, want %v bit for bit", name, i, v, img.Pix[4*i+c])
				}
			}
		}
	}
	// Half floats keep the same values to half precision.
	var buf bytes.Buffer
	if err := mediaexr.EncodeLinearEXR(&buf, res.PositionEXR, false); err != nil {
		t.Fatalf("EncodeLinearEXR half: %v", err)
	}
	_, _, ch, err := mediaexr.DecodeMultiLayerEXR(&buf)
	if err != nil {
		t.Fatalf("DecodeMultiLayerEXR half: %v", err)
	}
	for i, v := range ch["G"] {
		if want := res.PositionEXR.Pix[4*i+1]; math.Abs(float64(v-want)) > 1e-3*math.Max(1, math.Abs(float64(want))) {
			t.Fatalf("half G texel %d = %v, want %v", i, v, want)
		}
	}
}

func TestVATBakeModeAndFormatErrors(t *testing.T) {
	skinned, _ := makeSkinnedVATTestScene(t)
	if _, err := sceneclothproxy.BakeVAT(skinned, sceneclothproxy.VATBakeOptions{Mode: sceneclothproxy.VATModeRigid}); err == nil {
		t.Error("rigid mode on a skinned mesh: want error")
	}
	rigid := makeRigidVATTestScene(t)
	for name, opts := range map[string]sceneclothproxy.VATBakeOptions{
		"unknown mode":       {Mode: "cloth"},
		"rigid delta":        {Mode: sceneclothproxy.VATModeRigid, Delta: true},
		"unknown format":     {Format: "tiff"},
		"contradicting bits": {Format: sceneclothproxy.VATFormatPNG8, BitDepth: 16},
	} {
		if _, err := sceneclothproxy.BakeVAT(rigid, opts); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	res, err := sceneclothproxy.BakeVAT(rigid, sceneclothproxy.VATBakeOptions{Mode: sceneclothproxy.VATModeRigid, Format: sceneclothproxy.VATFormatPNG8})
	if err != nil {
		t.Fatalf("rigid png8: %v", err)
	}
	if _, ok := res.RotationImage.(*image.NRGBA); !ok || res.Metadata.BitDepth != 8 || res.Metadata.RotTexture != "rot.png" {
		t.Errorf("rigid png8 = %T, %+v", res.RotationImage, res.Metadata)
	}
}
