package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeTestBonesGLBForVAT writes a skinned "body" on a skeleton with two roots, hips (with a spine child) and tail_root (with a non-uniformly scaled tail_tip child), plus an unskinned "hat" parented to the spine.
// The tail_root joint's inverse bind matrix is not the inverse of its rest pose, so the bind pose differs from the rest pose. Clip "sway" bends the spine and moves the hips; clip "wag" swings the tail and returns, so it loops.
func writeTestBonesGLBForVAT(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	hips := scene3d.NewNode("hips")
	spine := scene3d.NewNode("spine")
	tailRoot := scene3d.NewNode("tail_root")
	tailTip := scene3d.NewNode("tail_tip")
	body := scene3d.NewNode("body")
	hat := scene3d.NewNode("hat")
	hipsRot := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/6)
	spineRot := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/9)
	tailRot := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, math.Pi/4)
	hips.SetPosition(math3d.Vec3{Y: 1})
	hips.SetRotation(hipsRot)
	spine.SetPosition(math3d.Vec3{Y: 0.6})
	spine.SetRotation(spineRot)
	tailRoot.SetPosition(math3d.Vec3{X: 1.5, Y: 0.5})
	tailRoot.SetRotation(tailRot)
	tailTip.SetPosition(math3d.Vec3{Y: 0.5})
	tailTip.SetScale(math3d.Vec3{X: 1.3, Y: 1, Z: 0.8})
	hat.SetPosition(math3d.Vec3{Y: 0.3})
	for _, e := range [][2]*scene3d.Node{{root, hips}, {hips, spine}, {spine, hat}, {root, tailRoot}, {tailRoot, tailTip}, {root, body}} {
		if err := e[0].AddChild(e[1]); err != nil {
			t.Fatalf("AddChild: %v", err)
		}
	}

	joints := []*scene3d.Node{hips, spine, tailRoot, tailTip}
	ibm := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		inv, ok := j.WorldMatrix().Inverse()
		if !ok {
			t.Fatalf("joint %s has no inverse", j.Name)
		}
		ibm[i] = inv
	}
	ibm[2] = math3d.Translate(math3d.Vec3{X: -1.5, Y: -0.2})

	// Two columns of five vertices from the hips up the spine, then four along the tail.
	var positions []math3d.Vec3
	var js [][4]uint16
	var ws []math3d.Vec4
	for row := range 5 {
		y := 0.8 + 0.3*float32(row)
		up := float32(row) / 4
		for _, x := range []float32{-0.2, 0.2} {
			positions = append(positions, math3d.Vec3{X: x, Y: y, Z: 0.1 * x})
			js = append(js, [4]uint16{0, 1})
			ws = append(ws, math3d.Vec4{X: 1 - up, Y: up})
		}
	}
	positions = append(positions, math3d.Vec3{X: 1.4, Y: 0.4}, math3d.Vec3{X: 1.6, Y: 0.4}, math3d.Vec3{X: 1.4, Y: 1.1, Z: 0.2}, math3d.Vec3{X: 1.6, Y: 1.1, Z: 0.2})
	js = append(js, [4]uint16{2, 0}, [4]uint16{2, 3}, [4]uint16{3, 2, 1, 0}, [4]uint16{3, 2, 1, 0})
	// The last weights do not sum to 1, and one vertex uses all four influences.
	ws = append(ws, math3d.Vec4{X: 0.9, Y: 0.1}, math3d.Vec4{X: 0.6, Y: 0.4}, math3d.Vec4{X: 0.4, Y: 0.3, Z: 0.2, W: 0.1}, math3d.Vec4{X: 0.5, Y: 0.25})
	var indices []uint32
	for row := range 4 {
		a := uint32(2 * row)
		indices = append(indices, a, a+1, a+2, a+1, a+3, a+2)
	}
	indices = append(indices, 10, 11, 12, 11, 13, 12)
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{X: 0.3, Y: 0.1, Z: 1}.Norm()
	}
	skin := &scenemodel.Skin{Name: "body_skin", Joints: joints, InverseBind: ibm}
	bodyD := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{
		Mesh:   render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
		MeshID: 1, MaterialID: 1,
		Skin: &scenemodel.PartSkin{Joints: js, Weights: ws},
	}}}
	n := math3d.Vec3{Z: 1}
	hatD := &scenemodel.Drawable{Node: hat, Object: "hat", Parts: []scenemodel.Part{{
		Mesh: render3d.Mesh{
			Positions: []math3d.Vec3{{X: -0.1}, {X: 0.1}, {X: -0.1, Y: 0.2}, {X: 0.1, Y: 0.2}},
			Normals:   []math3d.Vec3{n, n, n, n},
			UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
			Indices:   []uint32{0, 1, 2, 1, 3, 2},
		},
		MeshID: 2, MaterialID: 2,
	}}}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"body": body, "hat": hat},
		Drawables: []*scenemodel.Drawable{bodyD, hatD},
		Meshes:    2,
		Materials: 2,
	}
	turn := func(q math3d.Quat, axis math3d.Vec3, deg float32) math3d.Quat {
		return q.Mul(math3d.QuatFromAxisAngle(axis, deg*math.Pi/180))
	}
	anims := []scenemodel.GLBAnimation{
		{Name: "sway", Times: []float32{0, 0.5, 1}, Channels: []scenemodel.GLBChannel{
			{Node: spine, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{spineRot, turn(spineRot, math3d.Vec3{Z: 1}, 40), turn(spineRot, math3d.Vec3{X: 1}, 25)}},
			{Node: hips, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{Y: 1}, {X: 0.3, Y: 1.1}, {X: 0.5, Y: 1}}},
		}},
		{Name: "wag", Times: []float32{0, 0.5, 1}, Channels: []scenemodel.GLBChannel{
			{Node: tailRoot, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{tailRot, turn(tailRot, math3d.Vec3{Y: 1}, 60), tailRot}},
			{Node: tailTip, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, math.Pi/4), math3d.QuatIdentity()}},
		}},
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	p := filepath.Join(dir, "critter.glb")
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}

func runVATBones(t *testing.T, in, outDir string, extra ...string) clitexpack.VatResult {
	t.Helper()
	args := append([]string{"vat", in, "-mode", "bones", "-clips", "sway,wag", "-fps", "10", "-max-width", "7", "-out-dir", outDir, "-json"}, extra...)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stdout %s, stderr %s", code, stdout.String(), stderr.String())
	}
	var res clitexpack.VatResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return res
}

// vatBonesTexture is a decoded bones texture: raw matrix rows for EXR, and for png16 the 0..1 texels, which row remaps through vat.json's boneRange, with the largest rounding error of each row entry in quant.
type vatBonesTexture struct {
	w, h  int
	ch    map[string][]float32
	quant [3][4]float64
}

// row returns the rgba of the texel holding matrix row r of bone b in the frame starting at frameRow, addressed and decoded as vat.json's decode.bone says.
func (tex vatBonesTexture) row(meta sceneclothproxy.VATMetadata, frameRow, b, r int) [4]float64 {
	perRow := meta.TexWidth / 3
	x, y := 3*(b%perRow)+r, frameRow+b/perRow
	i := y*tex.w + x
	v := [4]float64{float64(tex.ch["R"][i]), float64(tex.ch["G"][i]), float64(tex.ch["B"][i]), float64(tex.ch["A"][i])}
	if br := meta.BoneRange; br != nil {
		for c := range 3 {
			v[c] = (v[c]*2 - 1) * br.Scale
		}
		v[3] = br.TranslationMin[r] + v[3]*(br.TranslationMax[r]-br.TranslationMin[r])
	}
	return v
}

// skin applies decode.position and decode.normal to one vertex, and returns with them the largest rounding error of a position component when every texel value carries a relative error up to rel and each entry of row r, column c an absolute error up to tex.quant[r][c]: rel times the weighted sum of the magnitudes of the component's terms, plus the weighted sum of each term's absolute error.
func (tex vatBonesTexture) skin(meta sceneclothproxy.VATMetadata, frameRow int, pos, nrm math3d.Vec3, joints [4]uint16, w math3d.Vec4, rel float64) (p, n [3]float64, bound float64) {
	ws := [4]float64{float64(w.X), float64(w.Y), float64(w.Z), float64(w.W)}
	p4 := [4]float64{float64(pos.X), float64(pos.Y), float64(pos.Z), 1}
	n3 := [3]float64{float64(nrm.X), float64(nrm.Y), float64(nrm.Z)}
	var mag, quant [3]float64
	for k := range 4 {
		if ws[k] == 0 {
			continue
		}
		for r := range 3 {
			row := tex.row(meta, frameRow, int(joints[k]), r)
			for c := range 4 {
				p[r] += ws[k] * row[c] * p4[c]
				mag[r] += ws[k] * math.Abs(row[c]*p4[c])
				quant[r] += ws[k] * tex.quant[r][c] * math.Abs(p4[c])
			}
			for c := range 3 {
				n[r] += ws[k] * row[c] * n3[c]
			}
		}
	}
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	return p, [3]float64{n[0] / l, n[1] / l, n[2] / l}, max(mag[0], mag[1], mag[2])*rel + max(quant[0], quant[1], quant[2])
}

// checkVATBonesBundle decodes bones.exr or bones.png on the CPU, skins mesh.glb with it frame by frame, and compares every vertex with NSGo Game posing the input: anim3d.Player samples the clip, Skin.ApplyPose poses the joints and Drawable.PosedMesh skins the mesh.
// A texel value carries a relative error up to rel; posTol and nrmTol are added to the rounding bound of each position and the error allowed for each normal.
func checkVATBonesBundle(t *testing.T, in, outDir string, rel, posTol, nrmTol float64) {
	t.Helper()
	var meta sceneclothproxy.VATMetadata
	raw, err := os.ReadFile(filepath.Join(outDir, "vat.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("vat.json: %v", err)
	}
	var tex vatBonesTexture
	if br := meta.BoneRange; br != nil {
		// A png16 texel rounds by up to half of 1/65535, which the remap scales into each entry's range.
		var texels [][4]float64
		tex.w, texels = vatReadPNG16(t, filepath.Join(outDir, meta.BoneTexture))
		tex.h = len(texels) / tex.w
		tex.ch = map[string][]float32{}
		for _, v := range texels {
			for c, name := range []string{"R", "G", "B", "A"} {
				tex.ch[name] = append(tex.ch[name], float32(v[c]))
			}
		}
		for r := range 3 {
			tex.quant[r] = [4]float64{br.Scale / 65535, br.Scale / 65535, br.Scale / 65535, (br.TranslationMax[r] - br.TranslationMin[r]) / 131070}
		}
	} else {
		f, err := os.Open(filepath.Join(outDir, meta.BoneTexture))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if tex.w, tex.h, tex.ch, err = mediaexr.DecodeMultiLayerEXR(f); err != nil {
			t.Fatalf("decode %s: %v", meta.BoneTexture, err)
		}
	}
	if tex.w != meta.TexWidth || tex.h != meta.TexHeight {
		t.Fatalf("%s is %dx%d, vat.json says %dx%d", meta.BoneTexture, tex.w, tex.h, meta.TexWidth, meta.TexHeight)
	}

	glb, err := os.ReadFile(filepath.Join(outDir, meta.MeshFile))
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("load mesh.glb: %v", err)
	}
	prims := map[string][]gltf.Primitive{}
	for _, n := range mesh.Nodes {
		if n.Mesh >= 0 {
			prims[n.Name] = mesh.Meshes[n.Mesh].Primitives
		}
	}

	sc, _, _, err := clibakemaps.LoadBakeInput(in)
	if err != nil {
		t.Fatalf("LoadBakeInput: %v", err)
	}
	var model *scenemodel.Model
	for _, m := range sc.Built.Models {
		model = m
	}
	player, err := anim3d.NewPlayer(model.Doc)
	if err != nil {
		t.Fatalf("NewPlayer: %v", err)
	}
	player.SetLoop(false)
	skins := map[*scenemodel.Skin]bool{}
	for _, d := range sc.Built.Drawables {
		if d.Skin != nil {
			skins[d.Skin] = true
		}
	}

	checked := 0
	for _, clip := range meta.Clips {
		if err := player.PlayByName(clip.Name); err != nil {
			t.Fatalf("PlayByName %s: %v", clip.Name, err)
		}
		for frame := range clip.FrameCount {
			player.Seek(time.Duration(float64(frame) / clip.FPS * float64(time.Second)))
			pose := player.Pose()
			for s := range skins {
				s.ApplyPose(pose)
			}
			frameRow := clip.StartRow + frame*meta.RowsPerFrame
			for _, d := range sc.Built.Drawables {
				ps := prims[d.Node.Name]
				if len(ps) != len(d.Parts) {
					t.Fatalf("mesh.glb node %q has %d primitives, the input %d parts", d.Node.Name, len(ps), len(d.Parts))
				}
				for pi := range d.Parts {
					posed, world := d.PosedMesh(pi)
					nm := posed.Normals
					prim := ps[pi]
					if len(prim.Positions) != len(posed.Positions) || len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) || len(prim.TexCoords1) != 0 {
						t.Fatalf("%s part %d: mesh.glb has %d positions, %d joints, %d weights, %d TEXCOORD_1 for %d vertices", d.Node.Name, pi, len(prim.Positions), len(prim.Joints0), len(prim.Weights0), len(prim.TexCoords1), len(posed.Positions))
					}
					worldNormal := func(v int) [3]float64 {
						// PosedMesh's normals are in the part's draw space; a rigid part's world matrix here has no non-uniform scale, so it turns them as its normal matrix would.
						w := world.MulVec4(nm[v].Vec4(0))
						l := math.Sqrt(float64(w.X*w.X + w.Y*w.Y + w.Z*w.Z))
						return [3]float64{float64(w.X) / l, float64(w.Y) / l, float64(w.Z) / l}
					}
					for v, want := range posed.Positions {
						wp := world.TransformPoint(want)
						w := prim.Weights0[v]
						if sum := w.X + w.Y + w.Z + w.W; math.Abs(float64(sum)-1) > 1e-6 {
							t.Fatalf("%s vertex %d weights %v sum to %v", d.Node.Name, v, w, sum)
						}
						gotP, gotN, bound := tex.skin(meta, frameRow, prim.Positions[v], prim.Normals[v], prim.Joints0[v], w, rel)
						wantP := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
						for c := range 3 {
							if math.Abs(gotP[c]-wantP[c]) > bound+posTol {
								t.Fatalf("%s %s frame %d vertex %d: decoded %v, NSGo Game %v (allowed %g)", clip.Name, d.Node.Name, frame, v, gotP, wantP, bound+posTol)
							}
						}
						wantN := worldNormal(v)
						if sceneclothproxy.VatDist(gotN, wantN) > nrmTol {
							t.Fatalf("%s %s frame %d vertex %d: decoded normal %v, NSGo Game %v", clip.Name, d.Node.Name, frame, v, gotN, wantN)
						}
						checked++
					}
				}
			}
		}
	}
	if want := 20 * 18; checked != want {
		t.Fatalf("checked %d vertex frames, want %d", checked, want)
	}
}

func TestVATCommandBonesMatchesNSGoSkinning(t *testing.T) {
	dir := t.TempDir()
	in := writeTestBonesGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "out")
	res := runVATBones(t, in, outDir)
	// Four joints and the hat's node; -max-width 7 fits two bones (six texels) per row, so each frame takes three rows.
	if res.Mode != "bones" || res.Format != "exr-float" || res.BitDepth != 32 || res.BoneCount != 5 || res.VertexCount != 18 || res.TexWidth != 6 || res.RowsPerFrame != 3 || res.FrameCount != 20 || res.TexHeight != 60 || res.BoneTexture != "bones.exr" || res.PosTexture != "" || res.NormTexture != "" || res.RotTexture != "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.Clips) != 2 || res.Clips[0].Name != "sway" || res.Clips[0].StartRow != 0 || res.Clips[0].Loop || res.Clips[1].Name != "wag" || res.Clips[1].StartRow != 30 || !res.Clips[1].Loop {
		t.Fatalf("clip table = %+v", res.Clips)
	}
	raw, err := os.ReadFile(filepath.Join(outDir, "vat.json"))
	if err != nil {
		t.Fatal(err)
	}
	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}
	if len(meta.Bones) != 5 || meta.Bones[0] != "hips" || meta.Bones[3] != "tail_tip" || meta.Bones[4] != "hat" || meta.Decode.Bone == "" || meta.Decode.Position == "" || meta.Decode.Mesh == "" {
		t.Fatalf("vat.json bones %v, decode %+v", meta.Bones, meta.Decode)
	}
	for _, name := range []string{"pos.exr", "norm.exr", "rot.exr"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err == nil {
			t.Fatalf("bones bundle wrote %s", name)
		}
	}
	// exr-float stores the matrices exactly, so only float32 arithmetic separates the decode from NSGo Game's skinning.
	checkVATBonesBundle(t, in, outDir, 0, 1e-4, 1e-4)
}

func TestVATCommandBonesHalf(t *testing.T) {
	dir := t.TempDir()
	in := writeTestBonesGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "out")
	if res := runVATBones(t, in, outDir, "-format", "exr-half"); res.Format != "exr-half" || res.BitDepth != 16 {
		t.Fatalf("unexpected result: %+v", res)
	}
	// A half float keeps 11 significant bits, so each texel value is off by at most 2^-11 of itself; the bound sums that over the terms of each skinned component.
	checkVATBonesBundle(t, in, outDir, math.Ldexp(1, -11), 1e-4, 5e-3)
}

func TestVATCommandBonesDeterministic(t *testing.T) {
	dir := t.TempDir()
	in := writeTestBonesGLBForVAT(t, dir)
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	runVATBones(t, in, a)
	runVATBones(t, in, b)
	for _, name := range []string{"bones.exr", "mesh.glb", "vat.json"} {
		x, err := os.ReadFile(filepath.Join(a, name))
		if err != nil {
			t.Fatal(err)
		}
		y, err := os.ReadFile(filepath.Join(b, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(x, y) {
			t.Fatalf("%s differs between two runs", name)
		}
	}
}

func TestVATCommandBonesFlagErrors(t *testing.T) {
	dir := t.TempDir()
	in := writeTestBonesGLBForVAT(t, dir)
	for _, args := range [][]string{
		{"-format", "png8"},
		{"-nsgo", "-format", "exr-float"},
		{"-bit-depth", "8"},
		{"-delta"},
		{"-max-width", "2"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"vat", in, "-mode", "bones"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
