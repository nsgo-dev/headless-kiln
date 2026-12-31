package clitests2

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const heavyJoints = 70

// writeHeavyBudgetGLB writes a character over the mobile budget on every count budgetfit reduces: a 24000-triangle body skinned to a 70-joint chain with six influences per vertex (four in JOINTS_0 and two in JOINTS_1) and a 2048px base color texture, beside 11 static props of their own materials, so 12 draw calls; with a "walk" clip of two events.
func writeHeavyBudgetGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("main")
	body := scene3d.NewNode("body")
	_ = root.AddChild(body)
	skin := &scenemodel.Skin{Name: "rig"}
	parent := root
	for j := range heavyJoints {
		n := scene3d.NewNode(fmt.Sprintf("spine_%02d", j))
		y := float32(0)
		if j > 0 {
			y = 4.0 / heavyJoints
		}
		n.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: y}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		_ = parent.AddChild(n)
		inv, _ := n.WorldMatrix().Inverse()
		skin.Joints = append(skin.Joints, n)
		skin.InverseBind = append(skin.InverseBind, inv)
		parent = n
	}

	const cols, rows = 100, 120
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			x, y := float32(c)/cols, 4*float32(r)/rows
			z := 0.1 * float32(math.Sin(float64(x)*9)*math.Cos(float64(y)*5))
			m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y, Z: z})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: x, Y: y / 4})
			j := min(r*(heavyJoints-4)/rows, heavyJoints-6)
			ps.Joints = append(ps.Joints, [4]uint16{uint16(j), uint16(j + 1), uint16(j + 2), uint16(j + 3)})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.5, Y: 0.3, Z: 0.1, W: 0.06})
		}
	}
	for r := range rows {
		for c := range cols {
			v := uint32(r*(cols+1) + c)
			m.Indices = append(m.Indices, v, v+1, v+uint32(cols)+1, v+1, v+uint32(cols)+2, v+uint32(cols)+1)
		}
	}
	tex := image.NewNRGBA(image.Rect(0, 0, 2048, 2048))
	for y := range 2048 {
		for x := range 2048 {
			tex.SetNRGBA(x, y, color.NRGBA{R: uint8(x / 8), G: uint8(y / 8), B: 128, A: 255})
		}
	}
	bodyD := &scenemodel.Drawable{Node: body, Object: "body", Skin: skin, Parts: []scenemodel.Part{{
		Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps,
		Material: scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.6, BaseColorTexture: &scenemodel.Texture{Name: "skin.png", Image: tex}},
	}}}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"body": body},
		Drawables: []*scenemodel.Drawable{bodyD},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	for i := range 11 {
		name := fmt.Sprintf("prop_%02d", i)
		n := scene3d.NewNode(name)
		n.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 2 + float32(i)*0.5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 0.3, Y: 0.3, Z: 0.3}})
		_ = root.AddChild(n)
		b.Objects[name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{
			Mesh: makeBudgetFitCube(), MeshID: uint32(i + 2), MaterialID: uint32(i + 2),
			Material: scenemodel.Material{Name: "prop_mat_" + name, BaseColor: math3d.Vec4{X: float32(i) / 11, Y: 1 - float32(i)/11, Z: 0.3, W: 1}, Roughness: 0.4 + float32(i)*0.05},
		}}})
		b.Meshes++
		b.Materials++
	}
	turn := func(n *scene3d.Node, angle float32) scenemodel.GLBChannel {
		return scenemodel.GLBChannel{Node: n, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, angle)}}
	}
	anims := []scenemodel.GLBAnimation{{
		Name: "walk", Times: []float32{0, 1},
		Channels: []scenemodel.GLBChannel{turn(skin.Joints[10], 0.3), turn(skin.Joints[40], -0.3)},
		Events:   []anim3d.ClipEvent{{Time: 0.25, Name: "step_l"}, {Time: 0.75, Name: "step_r"}},
	}}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		t.Fatal(err)
	}
	data = addSecondSkinSet(t, data)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// makeBudgetFitCube is a unit cube of 12 triangles with flat normals.
func makeBudgetFitCube() render3d.Mesh {
	var m render3d.Mesh
	faces := []struct{ n, u, v math3d.Vec3 }{
		{math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}}, {math3d.Vec3{X: -1}, math3d.Vec3{Z: 1}, math3d.Vec3{Y: 1}},
		{math3d.Vec3{Y: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}}, {math3d.Vec3{Y: -1}, math3d.Vec3{X: 1}, math3d.Vec3{Z: 1}},
		{math3d.Vec3{Z: 1}, math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}}, {math3d.Vec3{Z: -1}, math3d.Vec3{Y: 1}, math3d.Vec3{X: 1}},
	}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, c := range [4][2]float32{{-0.5, -0.5}, {0.5, -0.5}, {0.5, 0.5}, {-0.5, 0.5}} {
			p := f.n.Scale(0.5).Add(f.u.Scale(c[0])).Add(f.v.Scale(c[1]))
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: c[0] + 0.5, Y: c[1] + 0.5})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

// addSecondSkinSet gives every skinned primitive of the binary glTF data a JOINTS_1 / WEIGHTS_1 set of two more influences of 0.02 each, on the joints after its fourth, so its vertices have six influences that sum to one.
func addSecondSkinSet(t *testing.T, data []byte) []byte {
	t.Helper()
	jsonLen := int(binary.LittleEndian.Uint32(data[12:16]))
	var doc map[string]any
	if err := json.Unmarshal(data[20:20+jsonLen], &doc); err != nil {
		t.Fatal(err)
	}
	bin := slices.Clone(data[20+jsonLen+8:])
	accessors := doc["accessors"].([]any)
	views := doc["bufferViews"].([]any)
	readJoints := func(acc int) [][4]uint16 {
		a := accessors[acc].(map[string]any)
		v := views[int(a["bufferView"].(float64))].(map[string]any)
		off, _ := v["byteOffset"].(float64)
		aoff, _ := a["byteOffset"].(float64)
		n := int(a["count"].(float64))
		size := map[float64]int{5121: 1, 5123: 2}[a["componentType"].(float64)]
		stride := size * 4
		if s, ok := v["byteStride"].(float64); ok {
			stride = int(s)
		}
		out := make([][4]uint16, n)
		for i := range n {
			for c := range 4 {
				p := int(off+aoff) + i*stride + c*size
				if size == 1 {
					out[i][c] = uint16(bin[p])
				} else {
					out[i][c] = binary.LittleEndian.Uint16(bin[p:])
				}
			}
		}
		return out
	}
	add := func(buf []byte, typ float64, count int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(buf)})
		bin = append(bin, buf...)
		accessors = append(accessors, map[string]any{"bufferView": len(views) - 1, "componentType": typ, "count": count, "type": "VEC4"})
		return len(accessors) - 1
	}
	for _, mesh := range doc["meshes"].([]any) {
		for _, p := range mesh.(map[string]any)["primitives"].([]any) {
			attrs := p.(map[string]any)["attributes"].(map[string]any)
			j0, ok := attrs["JOINTS_0"]
			if !ok {
				continue
			}
			joints := readJoints(int(j0.(float64)))
			var jb, wb []byte
			for _, js := range joints {
				top := slices.Max(js[:])
				for k, w := range [4]float32{0.02, 0.02, 0, 0} {
					j := uint16(0)
					if w > 0 {
						j = min(top+uint16(k)+1, heavyJoints-1)
					}
					jb = binary.LittleEndian.AppendUint16(jb, j)
					wb = binary.LittleEndian.AppendUint32(wb, math.Float32bits(w))
				}
			}
			attrs["JOINTS_1"] = add(jb, 5123, len(joints))
			attrs["WEIGHTS_1"] = add(wb, 5126, len(joints))
		}
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	doc["accessors"], doc["bufferViews"] = accessors, views
	doc["buffers"].([]any)[0].(map[string]any)["byteLength"] = len(bin)
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var out bytes.Buffer
	for _, v := range []uint32{0x46546C67, 2, uint32(12 + 8 + len(js) + 8 + len(bin)), uint32(len(js)), 0x4E4F534A} {
		_ = binary.Write(&out, binary.LittleEndian, v)
	}
	out.Write(js)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(bin)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(bin)
	return out.Bytes()
}

type budgetFitDoc struct {
	OK       bool                           `json:"ok"`
	Error    string                         `json:"error"`
	Profiles []cliuv.BudgetfitProfileReport `json:"profiles"`
}

func runBudgetFit(t *testing.T, wantCode int, args ...string) budgetFitDoc {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"budgetfit"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != wantCode {
		t.Fatalf("budgetfit exit %d, want %d (stderr=%s stdout=%s)", code, wantCode, stderr.String(), stdout.String())
	}
	var doc budgetFitDoc
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v (%s)", err, stdout.String())
	}
	return doc
}

func budgetFitStepNames(p cliuv.BudgetfitProfileReport) []string {
	var out []string
	for _, s := range p.Steps {
		out = append(out, s.Step)
	}
	return out
}

func TestBudgetFitHeavyAsset(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hero.glb")
	writeHeavyBudgetGLB(t, in)
	before, err := authorglb.AuditGLBBudget(in, authorglb.GLBBudgetOptions{Profile: authorglb.GLBBudgetProfileMobile})
	if err != nil {
		t.Fatal(err)
	}
	if before.Pass || before.DrawCalls != 12 || before.MaxInfluences != 6 || before.MaxSkinJoints != heavyJoints || before.MaxTextureDim != 2048 || before.Triangles <= 15000 {
		t.Fatalf("heavy asset is not over the mobile budget as built: %+v", before)
	}

	out := filepath.Join(dir, "out")
	doc := runBudgetFit(t, clicore.ExitOK, in, "-profile", "mobile,desktop", "-out-dir", out)
	if !doc.OK || len(doc.Profiles) != 2 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	mobile, desktop := doc.Profiles[0], doc.Profiles[1]
	order := []string{cliuv.BfStepMerge, cliuv.BfStepDecimate, cliuv.BfStepAtlas, cliuv.BfStepTextures, cliuv.BfStepInfluences, cliuv.BfStepBones, cliuv.BfStepMorphs}

	steps := budgetFitStepNames(mobile)
	t.Logf("mobile steps: %v", steps)
	if !mobile.Passed || mobile.Copied || len(mobile.Failures) != 0 {
		t.Fatalf("mobile did not fit: %+v", mobile)
	}
	if mobile.Passes != 1 {
		t.Errorf("mobile took %d passes, want 1", mobile.Passes)
	}
	// The triangles go before the atlas, whose bake then paints over what the decimation moved. The atlas is drawn at mobile's largest texture size, so it also brings the textures within budget, and the reload keeps each vertex's four strongest influences.
	if want := []string{cliuv.BfStepDecimate, cliuv.BfStepAtlas, cliuv.BfStepBones}; !slices.Equal(steps, want) {
		t.Fatalf("mobile steps = %v, want %v", steps, want)
	}
	if a := mobile.Steps[1].After; a.DrawCalls > 8 || a.Materials > 8 || a.MaxTextureDim > 1024 || a.MaxInfluences > 4 {
		t.Errorf("after the atlas: %+v", a)
	}
	for i := 1; i < len(steps); i++ {
		if slices.Index(order, steps[i-1]) >= slices.Index(order, steps[i]) {
			t.Errorf("mobile steps %v are out of the fixed order", steps)
		}
	}
	for _, s := range mobile.Steps {
		if len(s.For) == 0 || s.Detail == "" {
			t.Errorf("step %s does not say what it was for or did: %+v", s.Step, s)
		}
	}
	if first := mobile.Steps[0]; first.Before.Triangles <= 15000 || first.After.Triangles > 15000 {
		t.Errorf("decimation went %d -> %d triangles, want from over 15000 to within", first.Before.Triangles, first.After.Triangles)
	}
	audit, err := authorglb.AuditGLBBudget(mobile.File, authorglb.GLBBudgetOptions{Profile: authorglb.GLBBudgetProfileMobile})
	if err != nil {
		t.Fatal(err)
	}
	if !audit.Pass {
		t.Fatalf("mobile output fails glbbudget: %+v", audit.Violations)
	}
	if audit.Skins != 1 || audit.Animations != 1 {
		t.Errorf("mobile output has %d skins and %d animations, want 1 and 1", audit.Skins, audit.Animations)
	}

	dsteps := budgetFitStepNames(desktop)
	t.Logf("desktop steps: %v", dsteps)
	if !desktop.Passed || len(dsteps) >= len(steps) {
		t.Fatalf("desktop = %+v, want a pass in fewer steps than mobile's %v", desktop, steps)
	}
	if want := []string{cliuv.BfStepInfluences}; !slices.Equal(dsteps, want) {
		t.Errorf("desktop steps = %v, want %v", dsteps, want)
	}
	if d := desktop.After; d.DrawCalls != 12 || d.MaxBones != heavyJoints || d.MaxTextureDim != 2048 || d.Triangles != before.Triangles {
		t.Errorf("desktop changed what was within its budget: %+v", d)
	}

	for _, p := range doc.Profiles {
		if len(p.Clips) != 1 || p.Clips[0].Name != "walk" || p.Clips[0].Events != 2 {
			t.Errorf("%s clips = %+v, want walk with 2 events", p.Profile, p.Clips)
		}
		var rep cliuv.BudgetfitProfileReport
		if err := json.Unmarshal(clitest1.MustRead(t, p.Report), &rep); err != nil {
			t.Fatalf("%s report: %v", p.Profile, err)
		}
		if rep.Profile != p.Profile || len(rep.Steps) != len(p.Steps) {
			t.Errorf("%s report file does not match the result", p.Profile)
		}
		if filepath.Base(p.File) != "hero."+p.Profile+".glb" {
			t.Errorf("%s file = %s", p.Profile, p.File)
		}
	}

	// The clip still poses the skin: it loads with its channels and events.
	sc, ds, err := climesh.LoadMeshInput(mobile.File)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load mobile output: %v %v", err, ds)
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	if len(clips) != 1 || len(clips[0].Animation.Channels) == 0 || len(clips[0].Animation.Events) != 2 {
		t.Fatalf("mobile output clips = %+v", clips)
	}

	// Determinism: a second run writes the same bytes.
	out2 := filepath.Join(dir, "out2")
	runBudgetFit(t, clicore.ExitOK, in, "-profile", "mobile", "-out-dir", out2)
	if !bytes.Equal(clitest1.MustRead(t, mobile.File), clitest1.MustRead(t, filepath.Join(out2, "hero.mobile.glb"))) {
		t.Error("two runs wrote different mobile GLBs")
	}
}

// writeTexturedCubeGLB writes one cube whose material, changed by edit, samples a size x size texture.
func writeTexturedCubeGLB(t *testing.T, path string, size int, edit ...func(m *scenemodel.Material)) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("crate")
	_ = root.AddChild(n)
	tex := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			tex.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8(x ^ y), A: 255})
		}
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crate": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "crate", Parts: []scenemodel.Part{{
			Mesh: makeBudgetFitCube(), MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{Name: "crate", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.7, BaseColorTexture: &scenemodel.Texture{Name: "crate.png", Image: tex}},
		}}}},
		Meshes:    1,
		Materials: 1,
	}
	for _, e := range edit {
		e(&b.Drawables[0].Parts[0].Material)
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBudgetFitShrinksDataMapsFirst fits a crate with a colour and a normal map of one size to a VRAM budget both exceed together: the normal map alone gives way.
func TestBudgetFitShrinksDataMapsFirst(t *testing.T) {
	dir := t.TempDir()
	in, budget := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "budget.yaml")
	writeTexturedCubeGLB(t, in, 512, func(m *scenemodel.Material) {
		normals := image.NewNRGBA(image.Rect(0, 0, 512, 512))
		for i := range 512 * 512 {
			copy(normals.Pix[4*i:], []uint8{128, uint8(120 + i%16), 255, 255})
		}
		m.NormalTexture, m.NormalScale = &scenemodel.Texture{Name: "normal.png", Image: normals}, 1
	})
	if err := os.WriteFile(budget, []byte("small:\n  maxVramMB: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runBudgetFit(t, clicore.ExitOK, in, "-profile", "small", "-budget-file", budget, "-out-dir", dir)
	imgs, err := authorglb.GLBImages(clitest1.MustRead(t, doc.Profiles[0].File))
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for _, im := range imgs {
		sizes = append(sizes, im.Width)
	}
	slices.Sort(sizes)
	if want := []int{256, 512}; !slices.Equal(sizes, want) {
		t.Errorf("images of %v pixels, want the normal map at 256 and the colour map still at 512", sizes)
	}
}

func TestBudgetFitTextures(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	writeTexturedCubeGLB(t, in, 2048)
	budget := filepath.Join(dir, "budget.yaml")
	if err := os.WriteFile(budget, []byte("lowvram:\n  maxVramMB: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runBudgetFit(t, clicore.ExitOK, in, "-profile", "mobile,lowvram", "-budget-file", budget, "-out-dir", dir)
	// Mobile caps texture size at 1024px, which also fits its VRAM; 1 MiB of VRAM takes 256px, the largest power of two whose mip chain fits.
	for i, want := range []int{1024, 256} {
		p := doc.Profiles[i]
		if !p.Passed || !slices.Equal(budgetFitStepNames(p), []string{cliuv.BfStepTextures}) || p.After.MaxTextureDim != want {
			t.Errorf("%s = %+v, want one textures step to %dpx", p.Profile, p, want)
		}
		if p.After.Triangles != p.Before.Triangles || p.After.DrawCalls != p.Before.DrawCalls {
			t.Errorf("%s touched the geometry, which was within budget", p.Profile)
		}
	}
}

func TestBudgetFitWithinBudgetCopies(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hand.glb")
	clitest2.WriteHandRigGLB(t, in, true)
	doc := runBudgetFit(t, clicore.ExitOK, in, "-profile", "mobile", "-out-dir", dir)
	p := doc.Profiles[0]
	if !p.Passed || !p.Copied || len(p.Steps) != 0 || p.Passes != 0 {
		t.Fatalf("within-budget asset = %+v, want a copy with no steps", p)
	}
	if !bytes.Equal(clitest1.MustRead(t, in), clitest1.MustRead(t, p.File)) {
		t.Fatal("within-budget output is not a byte-identical copy")
	}
	if !strings.Contains(string(clitest1.MustRead(t, p.Report)), `"steps": []`) {
		t.Errorf("report does not list an empty steps array: %s", clitest1.MustRead(t, p.Report))
	}
}

func TestBudgetFitUnreachable(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hand.glb")
	clitest2.WriteHandRigGLB(t, in, true)
	budget := filepath.Join(dir, "budget.yaml")
	if err := os.WriteFile(budget, []byte("tiny:\n  maxFileMB: 0.0005\n  maxTriangles: 400\nmobile:\n  maxBones: 3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runBudgetFit(t, clicore.ExitFailed, in, "-profile", "tiny,mobile", "-budget-file", budget, "-out-dir", dir, "-max-passes", "2")
	if doc.OK || !strings.Contains(doc.Error, "tiny still over budget") || strings.Contains(doc.Error, "mobile still") {
		t.Fatalf("error = %q, want tiny alone over budget", doc.Error)
	}
	tiny, mobile := doc.Profiles[0], doc.Profiles[1]
	if tiny.Passed || tiny.Passes != 2 || len(tiny.Failures) != 1 {
		t.Fatalf("tiny = %+v, want one failure after two passes", tiny)
	}
	f := tiny.Failures[0]
	if f.Metric != cliuv.BfFile || f.Limit != 524 || f.Actual <= f.Limit || !strings.Contains(f.Reason, "after decimate") {
		t.Errorf("failure = %+v, want file_bytes over 524 after decimate", f)
	}
	if tiny.After.Triangles > 400 {
		t.Errorf("tiny kept %d triangles over its own limit of 400", tiny.After.Triangles)
	}
	if _, err := os.Stat(tiny.File); err != nil {
		t.Errorf("the best effort was not written: %v", err)
	}
	if !mobile.Passed || mobile.After.MaxBones > 3 || !slices.Equal(budgetFitStepNames(mobile), []string{cliuv.BfStepBones}) {
		t.Errorf("mobile with maxBones 3 = %+v, want one bone-lod step", mobile)
	}
	if len(mobile.Clips) != 1 || mobile.Clips[0].Name != "wave" {
		t.Errorf("mobile clips = %+v, want wave", mobile.Clips)
	}
}

func TestBudgetFitUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "hand.glb")
	clitest2.WriteHandRigGLB(t, in, false)
	for _, args := range [][]string{
		{in, "-out-dir", dir},
		{in, "-profile", "mobile"},
		{in, "-profile", "switch", "-out-dir", dir},
		{in, "-profile", "mobile,mobile", "-out-dir", dir},
		{in, "-profile", "mobile", "-out-dir", dir, "-max-passes", "0"},
		{filepath.Join(dir, "hand.obj"), "-profile", "mobile", "-out-dir", dir},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"budgetfit"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("budgetfit %v exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
	// The limits file was -budget, which kiln check uses for a platform preset; it fails with the flag that took its place.
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"budgetfit", in, "-profile", "mobile", "-budget", "limits.yaml", "-out-dir", dir}, nil, &stdout, &stderr); code != clicore.ExitUsage || !strings.Contains(stderr.String(), "-budget-file limits.yaml") {
		t.Errorf("budgetfit -budget <file>: exit %d, stderr %q; want a usage error naming -budget-file", code, stderr.String())
	}
}

func TestBudgetFitMorphPrune(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "face.glb")
	clitest3.WriteShapeTestGLB(t, in)
	rep, err := authorglb.MeasureGLBBudget(clitest1.MustRead(t, in))
	if err != nil {
		t.Fatal(err)
	}
	budget := filepath.Join(dir, "budget.yaml")
	if err := os.WriteFile(budget, fmt.Appendf(nil, "tight:\n  maxVramMB: %.12f\n", float64(rep.TotalVRAMBytes-1)/(1024*1024)), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runBudgetFit(t, clicore.ExitOK, in, "-profile", "tight", "-budget-file", budget, "-out-dir", dir)
	p := doc.Profiles[0]
	if !p.Passed || !slices.Equal(budgetFitStepNames(p), []string{cliuv.BfStepMorphs}) || !strings.Contains(p.Steps[0].Detail, "tiny") {
		t.Fatalf("tight = %+v, want one morph-prune step removing tiny", p)
	}
	if p.Before.MorphTargets != 3 || p.After.MorphTargets != 2 || p.After.Triangles != p.Before.Triangles {
		t.Errorf("morph targets %d -> %d, triangles %d -> %d", p.Before.MorphTargets, p.After.MorphTargets, p.Before.Triangles, p.After.Triangles)
	}
}
