package clitests13

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// wrapBody shapes a fixture body for kiln wrap.
type wrapBody struct {
	// stretch scales the standard landmarks across (x) and up (y).
	sx, sy float64
	// scale and at place the whole body.
	scale float32
	at    math3d.Vec3
	// noise displaces each vertex along its normal by up to this many metres.
	noise float64
	// template gives the body a UV checker texture, a "belly" morph target and a clip keying the hips' translation and the left forearm's rotation.
	template bool
	// tint is the material's base colour, white when zero.
	tint math3d.Vec4
}

// writeWrapBody writes Kiln's template body on a skeleton from the standard landmarks stretched by o, skinned with its standard weights, as a .glb.
func writeWrapBody(t *testing.T, path string, o wrapBody) {
	t.Helper()
	lm := map[string]basebody.V3{}
	for _, n := range basebody.LandmarkNames {
		p := basebody.StandardLandmarks[n]
		lm[n] = basebody.V3{p[0] * o.sx, p[1] * o.sy, p[2]}
	}
	sk, err := basebody.NewSkeleton(lm)
	if err != nil {
		t.Fatal(err)
	}
	bd, err := basebody.Build(basebody.Layout(sk))
	if err != nil {
		t.Fatal(err)
	}
	infl, err := basebody.Weights(bd, sk)
	if err != nil {
		t.Fatal(err)
	}
	vec := func(p basebody.V3) math3d.Vec3 {
		return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("Armature")
	_ = layer.AddChild(root)
	if o.scale != 0 {
		root.SetScale(math3d.Vec3{X: o.scale, Y: o.scale, Z: o.scale})
	}
	root.SetPosition(o.at)
	joints := make([]*scene3d.Node, len(sk.Joints))
	ibms := make([]math3d.Mat4, len(sk.Joints))
	for i, j := range sk.Joints {
		n := scene3d.NewNode(j.Name)
		parent, local := root, j.Pos
		if j.Parent >= 0 {
			parent = joints[j.Parent]
			pp := sk.Joints[j.Parent].Pos
			local = basebody.V3{j.Pos[0] - pp[0], j.Pos[1] - pp[1], j.Pos[2] - pp[2]}
		}
		n.SetPosition(vec(local))
		_ = parent.AddChild(n)
		joints[i] = n
		ibms[i] = math3d.Translate(vec(basebody.V3{-j.Pos[0], -j.Pos[1], -j.Pos[2]}))
	}
	skin := &scenemodel.Skin{Name: "Armature", Joints: joints, InverseBind: ibms}
	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	for v := range bd.Pos {
		p := bd.Pos[v]
		if o.noise > 0 {
			h := math.Sin(math.Round(p[0]*1e5)*12.9898+math.Round(p[1]*1e5)*78.233+math.Round(p[2]*1e5)*37.719) * 43758.5453
			k := (2*(h-math.Floor(h)) - 1) * o.noise
			p = basebody.V3{p[0] + k*bd.Nrm[v][0], p[1] + k*bd.Nrm[v][1], p[2] + k*bd.Nrm[v][2]}
		}
		m.Positions = append(m.Positions, vec(p))
		m.Normals = append(m.Normals, vec(bd.Nrm[v]))
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(bd.UV[v][0]), Y: float32(bd.UV[v][1])})
		in := infl[v]
		var js [4]uint16
		for k := range 4 {
			js[k] = uint16(in.Joints[k])
		}
		ps.Joints = append(ps.Joints, js)
		ps.Weights = append(ps.Weights, math3d.Vec4{X: float32(in.Weights[0]), Y: float32(in.Weights[1]), Z: float32(in.Weights[2]), W: float32(in.Weights[3])})
	}
	for _, tri := range bd.Triangles() {
		m.Indices = append(m.Indices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	mat := scenemodel.Material{Name: "Skin", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.6}
	if o.tint != (math3d.Vec4{}) {
		mat.BaseColor = o.tint
	}
	if o.template {
		mat.BaseColorTexture = &scenemodel.Texture{Name: "uv-checker.png", Image: uvChecker(), Sampler: render3d.SamplerOptions{MinFilter: gpu.FilterNearest, MagFilter: gpu.FilterNearest, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat}}
	}
	meshNode := scene3d.NewNode("Body")
	_ = root.AddChild(meshNode)
	d := &scenemodel.Drawable{
		Object: "Armature", Node: meshNode, Skin: skin,
		Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, Skin: ps, Material: mat}},
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"Armature": root},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	var anims []scenemodel.GLBAnimation
	if o.template {
		deltas := make([]math3d.Vec3, len(m.Positions))
		for v, p := range bd.Pos {
			if p[1] > 0.85 && p[1] < 1.15 && bd.Nrm[v][2] > 0.3 {
				deltas[v] = vec(basebody.V3{bd.Nrm[v][0] * 0.03, bd.Nrm[v][1] * 0.03, bd.Nrm[v][2] * 0.03})
			}
		}
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "belly", Positions: deltas}}); err != nil {
			t.Fatal(err)
		}
		hips, fore := joints[sk.Index("Hips")], joints[sk.Index("LeftLowerArm")]
		h := hips.Local.Pos
		anims = append(anims, scenemodel.GLBAnimation{
			Name:  "wave",
			Times: []float32{0, 0.5, 1},
			Channels: []scenemodel.GLBChannel{
				{Node: hips, NodeName: hips.Name, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{h, {X: h.X, Y: h.Y - 0.05, Z: h.Z}, h}},
				{Node: fore, NodeName: fore.Name, Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 1), math3d.QuatIdentity()}},
			},
		})
	}
	data, err := sceneexportglb.EncodeGLBFull(b, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// uvChecker is an 8x8 checker in two colours a UV seam or stretch breaks visibly.
func uvChecker() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			c := color.NRGBA{R: 235, G: 235, B: 225, A: 255}
			if (x/8+y/8)%2 == 1 {
				c = color.NRGBA{R: uint8(40 + 3*x), G: uint8(60 + 2*y), B: 170, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func runWrap(t *testing.T, args ...string) clitintmask.WrapResult {
	t.Helper()
	args = append(append([]string{"wrap"}, args...), "-json")
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	var doc clitintmask.WrapResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitOK || !doc.OK {
		t.Fatalf("kiln %s: exit %d\n%s\n%s", strings.Join(args, " "), code, stdout, stderr)
	}
	return doc
}

func loadSkinned(t *testing.T, path string) *scenemodel.Drawable {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	for _, d := range sc.Built.Drawables {
		if d.Skin != nil && len(d.Parts) == 1 {
			return d
		}
	}
	t.Fatalf("%s has no skinned drawable", path)
	return nil
}

// TestWrapCLIEndToEnd wraps the template body, with its UV checker, morph target and clip, onto a wider, taller, noisy body: the report holds the fit's guarantees, a second run writes the same bytes, and the output keeps the template's topology, UVs, weights, morph target and clip, draws its rest pose as its mesh and bends at the elbow.
func TestWrapCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	tpl, tgt := filepath.Join(dir, "template.glb"), filepath.Join(dir, "target.glb")
	writeWrapBody(t, tpl, wrapBody{sx: 1, sy: 1, template: true})
	writeWrapBody(t, tgt, wrapBody{sx: 1.12, sy: 1.08, scale: 1.1, at: math3d.Vec3{X: 0.2}, noise: 0.002})
	out := filepath.Join(dir, "wrapped.glb")
	doc := runWrap(t, tpl, tgt, "-o", out)
	if doc.Report == nil || doc.Flipped != 0 || doc.Degenerate != 0 {
		t.Fatalf("report %+v", doc.Report)
	}
	if doc.Distance.CoveredMean > 0.004 || doc.Distance.TargetToWrap > 0.006 || doc.Distance.Covered < 0.99 {
		t.Errorf("distance %+v", doc.Distance)
	}
	if doc.Stretch.P5 < 0.8 || doc.Stretch.P95 > 1.25 {
		t.Errorf("stretch %+v", doc.Stretch)
	}
	if doc.Clips != 1 || doc.MorphTargets != 1 || len(doc.Joints) == 0 || doc.MaxJointMove < 0.1 {
		t.Errorf("clips %d, morph targets %d, %d joints moved up to %v", doc.Clips, doc.MorphTargets, len(doc.Joints), doc.MaxJointMove)
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(dir, "again.glb")
	runWrap(t, tpl, tgt, "-o", again)
	if second, err := os.ReadFile(again); err != nil || !bytes.Equal(first, second) {
		t.Errorf("a second run wrote different bytes (%v)", err)
	}

	src, got := loadSkinned(t, tpl), loadSkinned(t, out)
	sp, gp := &src.Parts[0], &got.Parts[0]
	if len(gp.Mesh.Positions) != len(sp.Mesh.Positions) || len(gp.Mesh.Indices) != len(sp.Mesh.Indices) {
		t.Fatalf("topology changed: %d/%d vertices, %d/%d indices", len(gp.Mesh.Positions), len(sp.Mesh.Positions), len(gp.Mesh.Indices), len(sp.Mesh.Indices))
	}
	for i := range sp.Mesh.Indices {
		if gp.Mesh.Indices[i] != sp.Mesh.Indices[i] {
			t.Fatalf("index %d changed", i)
		}
	}
	for i := range sp.Mesh.UVs {
		if gp.Mesh.UVs[i] != sp.Mesh.UVs[i] || gp.Skin.Joints[i] != sp.Skin.Joints[i] {
			t.Fatalf("vertex %d's UV or joints changed", i)
		}
	}
	if gp.Material.BaseColorTexture == nil {
		t.Error("the UV checker texture was dropped")
	}
	if names := got.MorphTargetNames(); len(names) != 1 || names[0] != "belly" {
		t.Errorf("morph targets %v", names)
	}
	// At rest the skin draws the wrapped mesh as it is: the inverse bind matrices match the moved joints.
	rest, _ := got.PosedMesh(0)
	for i, p := range rest.Positions {
		if d := p.Sub(gp.Mesh.Positions[i]).Len(); d > 1e-4 {
			t.Fatalf("vertex %d draws %.6f m from its bind position at rest", i, d)
		}
	}
	var fore *scene3d.Node
	for _, j := range got.Skin.Joints {
		if j.Name == "LeftLowerArm" {
			fore = j
		}
	}
	fore.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 1))
	posed, _ := got.PosedMesh(0)
	moved := 0
	for i := range posed.Positions {
		if posed.Positions[i].Sub(rest.Positions[i]).Len() > 0.05 {
			moved++
		}
	}
	if moved < 50 {
		t.Errorf("bending the elbow moved only %d vertices", moved)
	}
}

// TestWrapCLIJointsGolden wraps the template onto a copy of itself scaled by 1.15 and moved, where the exact answer is known, and holds the re-fitted joints to a pose golden at 1e-4 across architectures.
func TestWrapCLIJointsGolden(t *testing.T) {
	dir := t.TempDir()
	tpl, tgt := filepath.Join(dir, "template.glb"), filepath.Join(dir, "target.glb")
	writeWrapBody(t, tpl, wrapBody{sx: 1, sy: 1, template: true})
	writeWrapBody(t, tgt, wrapBody{sx: 1, sy: 1, scale: 1.15, at: math3d.Vec3{X: -0.3, Z: 0.1}})
	out := filepath.Join(dir, "wrapped.glb")
	doc := runWrap(t, tpl, tgt, "-o", out)
	if math.Abs(doc.Alignment.Scale-1.15) > 0.01 || doc.Distance.Max > 0.002 {
		t.Errorf("alignment %+v, distance %+v", doc.Alignment, doc.Distance)
	}
	d := loadSkinned(t, out)
	var nodes []clitest2.RetargetPoseNode
	for _, j := range d.Skin.Joints {
		switch j.Name {
		case "Hips", "Chest", "Head", "LeftUpperArm", "LeftLowerArm", "LeftHand", "RightUpperLeg", "RightLowerLeg", "RightFoot":
			p := j.WorldMatrix()
			nodes = append(nodes, clitest2.RetargetPoseNode{Name: j.Name, Pos: [3]float32{p[12], p[13], p[14]}})
		}
	}
	clitest4.AssertPoseGolden(t, filepath.Join("clitests13", "testdata", "wrap-joints.pose.json"), []clitest4.RetargetPoseAt{{T: 0, Nodes: nodes}})
}

// TestWrapCLILandmarks wraps with a landmark file's vertex pairs and the humanoid auto landmarks: the pairs are reported and met.
func TestWrapCLILandmarks(t *testing.T) {
	dir := t.TempDir()
	tpl, tgt := filepath.Join(dir, "template.glb"), filepath.Join(dir, "target.glb")
	writeWrapBody(t, tpl, wrapBody{sx: 1, sy: 1, template: true})
	writeWrapBody(t, tgt, wrapBody{sx: 1.1, sy: 1.06})
	// The bodies share their topology, so a vertex index names the same place on both.
	var b strings.Builder
	b.WriteString("version: 1\nauto: humanoid\nlandmarks:\n")
	for i, v := range []int{0, 400, 900, 1500, 2500} {
		b.WriteString("  - {name: p" + strconv.Itoa(i) + ", template: {vertex: " + strconv.Itoa(v) + "}, target: {vertex: " + strconv.Itoa(v) + "}}\n")
	}
	lmPath := filepath.Join(dir, "pairs.landmarks.yaml")
	if err := os.WriteFile(lmPath, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runWrap(t, tpl, tgt, "-landmarks", lmPath, "-o", filepath.Join(dir, "wrapped.glb"))
	if doc.Alignment.Method != "landmarks" || doc.Landmarks.Count < 15 {
		t.Fatalf("alignment %s with %d landmarks (auto skipped %v)", doc.Alignment.Method, doc.Landmarks.Count, doc.Landmarks.AutoSkipped)
	}
	// The auto landmarks are joints guessed from each mesh's shape, which guide only the stiff steps, so only the file's pairs must meet.
	for _, p := range doc.Landmarks.Pairs {
		if !strings.HasPrefix(p.Name, "auto:") && p.Error > 0.003 {
			t.Errorf("landmark %s ends %.4f m from its target", p.Name, p.Error)
		}
	}
	if doc.Flipped != 0 {
		t.Errorf("%d flipped triangles", doc.Flipped)
	}
}

// TestWrapCLIBakeTexture bakes a red target's colour onto the template's UVs.
func TestWrapCLIBakeTexture(t *testing.T) {
	dir := t.TempDir()
	tpl, tgt := filepath.Join(dir, "template.glb"), filepath.Join(dir, "target.glb")
	writeWrapBody(t, tpl, wrapBody{sx: 1, sy: 1, template: true})
	writeWrapBody(t, tgt, wrapBody{sx: 1.05, sy: 1.05, tint: math3d.Vec4{X: 0.9, Y: 0.1, Z: 0.1, W: 1}})
	out := filepath.Join(dir, "wrapped.glb")
	doc := runWrap(t, tpl, tgt, "-bake-texture", "-bake-size", "64", "-steps", "3", "-o", out)
	if doc.BakedTexture != 64 {
		t.Fatalf("bakedTexture %d", doc.BakedTexture)
	}
	tex := loadSkinned(t, out).Parts[0].Material.BaseColorTexture
	if tex == nil || tex.Image == nil || tex.Image.Bounds().Dx() != 64 {
		t.Fatalf("baked texture %+v", tex)
	}
	red := 0
	img := tex.Image
	for y := range 64 {
		for x := range 64 {
			r, g, _, a := img.At(x, y).RGBA()
			if a > 0 && r > 2*g && r > 0xc000 {
				red++
			}
		}
	}
	if red < 64*64/4 {
		t.Errorf("only %d of the baked texels are the target's red", red)
	}
}

func TestWrapCLIUsage(t *testing.T) {
	dir := t.TempDir()
	tpl := filepath.Join(dir, "template.glb")
	writeWrapBody(t, tpl, wrapBody{sx: 1, sy: 1})
	bad := filepath.Join(dir, "bad.landmarks.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nlandmarks:\n  - template: {vertex: 1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{tpl},
		{tpl, tpl, "-stiffness", "1,5"},
		{tpl, tpl, "-stiffness", "x"},
		{tpl, tpl, "-align", "sideways"},
		{tpl, tpl, "-auto-landmarks", "quadruped"},
		{tpl, tpl, "-project", "2"},
		{tpl, tpl, "-steps", "0"},
		{tpl, tpl, "-bake-texture", "-bake-size", "100"},
		{tpl, tpl, "-o", "x.obj"},
		{tpl, tpl, "-landmarks", bad},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"wrap"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("kiln wrap %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
