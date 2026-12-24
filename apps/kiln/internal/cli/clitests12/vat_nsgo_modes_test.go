package clitests12

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// vatNSGoProject returns a fresh NSGo Game project directory.
func vatNSGoProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte("name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// vatNSGoMaterial reads the material kiln vat -nsgo wrote.
func vatNSGoMaterial(t *testing.T, res clitexpack.VatResult) *resource.Material {
	t.Helper()
	if res.NSGo == nil {
		t.Fatalf("vat result has no NSGo Game files: %+v", res)
	}
	data, err := os.ReadFile(res.NSGo.Material)
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// vatNSGoMergedPrim returns the one primitive of the merged mesh kiln vat -nsgo wrote.
func vatNSGoMergedPrim(t *testing.T, path string) gltf.Primitive {
	t.Helper()
	doc, err := gltf.Load(clitest1.MustRead(t, path), nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("%s has %d meshes, want one mesh of one primitive", path, len(doc.Meshes))
	}
	return doc.Meshes[0].Primitives[0]
}

// vatStaticVertices concatenates every primitive of a bundle's mesh.glb, node by node in document order, which is the bake's vertex order.
func vatStaticVertices(t *testing.T, path string) []gltf.Primitive {
	t.Helper()
	doc, err := gltf.Load(clitest1.MustRead(t, path), nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	var out []gltf.Primitive
	for _, n := range doc.Nodes {
		if n.Mesh >= 0 {
			out = append(out, doc.Meshes[n.Mesh].Primitives...)
		}
	}
	return out
}

// vatNSGoReference poses in as NSGo Game plays clip at time at, anim3d.Player sampling it onto the model's nodes, and returns every baked vertex's world position in the bake's order.
func vatNSGoReference(t *testing.T, in string) func(clip string, at float64) [][3]float64 {
	t.Helper()
	sc, _, _, err := clibakemaps.LoadBakeInput(in)
	if err != nil {
		t.Fatalf("LoadBakeInput: %v", err)
	}
	if len(sc.Built.Models) != 1 {
		t.Fatalf("%s builds %d models, want 1", in, len(sc.Built.Models))
	}
	var model *scenemodel.Model
	for _, md := range sc.Built.Models {
		model = md
	}
	player, err := anim3d.NewPlayer(model.Doc)
	if err != nil {
		t.Fatalf("NewPlayer: %v", err)
	}
	player.SetLoop(false)
	return func(clip string, at float64) [][3]float64 {
		if err := player.PlayByName(clip); err != nil {
			t.Fatalf("PlayByName %s: %v", clip, err)
		}
		player.Seek(time.Duration(at * float64(time.Second)))
		pose := player.Pose()
		for i, n := range model.Nodes {
			if n != nil && i < len(pose.Joints) {
				n.SetLocal(pose.Joints[i])
			}
		}
		var out [][3]float64
		for _, d := range sc.Built.Drawables {
			for pi := range d.Parts {
				posed, world := d.PosedMesh(pi)
				for _, p := range posed.Positions {
					w := world.TransformPoint(p)
					out = append(out, [3]float64{float64(w.X), float64(w.Y), float64(w.Z)})
				}
			}
		}
		return out
	}
}

// vatReadPNG16 decodes a 16-bit PNG texture into rgba in 0..1 per texel, row-major.
func vatReadPNG16(t *testing.T, path string) (w int, texels [][4]float64) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	// An opaque 16-bit PNG, saved as RGB, decodes as RGBA64, which holds the same values.
	switch img.(type) {
	case *image.NRGBA64, *image.RGBA64:
	default:
		t.Fatalf("%s decodes as %T, want a 16-bit PNG", path, img)
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBA64Model.Convert(img.At(x, y)).(color.NRGBA64)
			texels = append(texels, [4]float64{float64(c.R) / 65535, float64(c.G) / 65535, float64(c.B) / 65535, float64(c.A) / 65535})
		}
	}
	return b.Dx(), texels
}

// vatNSGoCompare renders the VAT of a -nsgo bundle in project dir unlit at each time, beside the source model src posed by a cutscene playing clip at the same time, checks that each pair covers the same pixels, and returns the VAT renders' masks.
func vatNSGoCompare(t *testing.T, dir string, res clitexpack.VatResult, src, clip string, times []float32) [][]bool {
	t.Helper()
	m := vatNSGoMaterial(t, res)
	doc, err := sceneformat.ParseWith(clitest1.MustRead(t, res.NSGo.Scene), sceneformat.ParseOptions{File: filepath.Base(res.NSGo.Scene)})
	if err != nil {
		t.Fatal(err)
	}
	objs := doc.Layers[0].Objects
	if len(objs) != 4 || objs[3].ID != "vat" || !(objs[3].ExtraCullMargin > 0) {
		t.Fatalf("scene objects %+v", objs)
	}
	writeScene := func(name string, obj sceneformat.ObjectDoc) string {
		d := *doc
		d.Layers = []sceneformat.LayerDoc{{Name: "main", Objects: append(slices.Clone(objs[:3]), obj)}}
		enc, err := sceneformat.Encode(&d)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name+".scene.yaml")
		if err := os.WriteFile(p, enc, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	render := func(scene, out string, extra ...string) []bool {
		args := append([]string{"render", scene, "-size", "64x36", "-device", "cpu", "-shading", "unlit", "-o", out}, extra...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d\n%s", scene, code, stderr)
		}
		img := clitest1.ReadPNG(t, out)
		mask := make([]bool, len(img.Pix)/4)
		for i := range mask {
			for k := range 3 {
				if d := int(img.Pix[4*i+k]) - int(img.Pix[k]); d < -24 || d > 24 {
					mask[i] = true
				}
			}
		}
		return mask
	}
	srcScene := writeScene("source", sceneformat.ObjectDoc{ID: "src", Model: src})
	cut := filepath.Join(dir, "clip.cutscene.yaml")
	if err := os.WriteFile(cut, fmt.Appendf(nil, "version: 2\nkind: timeline\nscene: source.scene.yaml\nlength: 2s\ntracks:\n  - id: clip\n    kind: animation\n    target: src\n    clips:\n      - start: 0s\n        duration: 2s\n        gltfClip: %s\n", clip), 0o644); err != nil {
		t.Fatal(err)
	}
	var masks [][]bool
	for _, tm := range times {
		m.Params.Scalars[clitexpack.VATNSGoTime] = tm
		enc, err := resource.Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("unlit-%02.0f", tm*10)
		if err := os.WriteFile(filepath.Join(dir, name+".material.yaml"), enc, 0o644); err != nil {
			t.Fatal(err)
		}
		vat := render(writeScene(name, sceneformat.ObjectDoc{ID: "vat", Model: objs[3].Model, Material: name + ".material.yaml", ExtraCullMargin: objs[3].ExtraCullMargin}), filepath.Join(dir, name+".png"))
		ref := render(srcScene, filepath.Join(dir, fmt.Sprintf("source-%02.0f.png", tm*10)), "-anim", cut, "-t", fmt.Sprint(tm))
		diff, covered := vatNSGoMismatch(vat, ref)
		if covered < 40 || diff > covered/10 {
			t.Errorf("at %vs the VAT and the source differ on %d of %d covered pixels", tm, diff, covered)
		}
		masks = append(masks, vat)
	}
	return masks
}

func vatNSGoMismatch(a, b []bool) (diff, covered int) {
	for i := range a {
		if a[i] || b[i] {
			covered++
		}
		if a[i] != b[i] {
			diff++
		}
	}
	return diff, covered
}

// TestVATNSGoRigid bakes the two shards with kiln vat -nsgo -mode rigid: the merged mesh carries each vertex's piece, the png16 textures decode to where NSGo Game's animation player puts every vertex within 1e-4 plus their rounding at every sampled frame, and the player draws what NSGo Game draws of the source.
func TestVATNSGoRigid(t *testing.T) {
	dir := vatNSGoProject(t)
	in := writeTestRigidGLBForVAT(t, dir)
	out := filepath.Join(dir, "shards-vat")
	code, stdout, stderr := clitest1.RunCapture(t, "vat", in, "-mode", "rigid", "-clips", "spin,lift", "-fps", "10", "-nsgo", "-out-dir", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("vat exit %d: %s %s", code, stderr, stdout)
	}
	var res clitexpack.VatResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatal(err)
	}
	if res.Mode != "rigid" || res.Format != "png16" || res.PieceCount != 2 || res.VertexCount != 8 || res.NSGo == nil {
		t.Fatalf("vat result %+v", res)
	}

	m := vatNSGoMaterial(t, res)
	if m.Shader != "shards-vat/nsgo/"+clitexpack.VATNSGoRigidShaderFile || m.Params.Textures["vat_pos"].Path != "shards-vat/pos.png" || m.Params.Textures["vat_rot"].Path != "shards-vat/rot.png" || !slices.Equal(m.VertexInputs, []string{"custom:" + sceneclothproxy.VATPieceAttribute}) {
		t.Fatalf("shader %q textures %v inputs %v", m.Shader, m.Params.Textures, m.VertexInputs)
	}
	if m.Params.TexturePrecision["vat_pos"] != resource.TexturePrecisionFloat || m.Params.TexturePrecision["vat_rot"] != resource.TexturePrecisionFloat {
		t.Fatalf("texture precision %v", m.Params.TexturePrecision)
	}

	// The merged mesh is mesh.glb's rest pose as one primitive, its _VAT_PIECE the pieces and pivots mesh.glb keeps in TEXCOORD_1 and TEXCOORD_2.
	merged := vatNSGoMergedPrim(t, res.NSGo.Mesh)
	piece := merged.Custom[sceneclothproxy.VATPieceAttribute]
	if piece.Components != 4 || len(piece.Data) != 4*res.VertexCount || len(merged.Positions) != res.VertexCount {
		t.Fatalf("merged mesh: %d positions, _VAT_PIECE %d components of %d values", len(merged.Positions), piece.Components, len(piece.Data))
	}
	vi := 0
	for _, p := range vatStaticVertices(t, filepath.Join(out, "mesh.glb")) {
		for v := range p.Positions {
			uv2, uv3 := p.TexCoords[1][v], p.TexCoords[2][v]
			if p.Positions[v] != merged.Positions[vi] || [4]float32(piece.Data[4*vi:4*vi+4]) != [4]float32{uv2.Y, uv3.X, uv3.Y, uv2.X} {
				t.Fatalf("merged vertex %d: %v %v, mesh.glb %v pivot (%v, %v, %v) piece %v", vi, merged.Positions[vi], piece.Data[4*vi:4*vi+4], p.Positions[v], uv2.Y, uv3.X, uv3.Y, uv2.X)
			}
			vi++
		}
	}

	// Decoded as kiln_vat_rigid.wgsl decodes them, the textures put every vertex where NSGo Game's player does.
	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(clitest1.MustRead(t, filepath.Join(out, "vat.json")), &meta); err != nil {
		t.Fatal(err)
	}
	w, pos := vatReadPNG16(t, filepath.Join(out, meta.PosTexture))
	_, rot := vatReadPNG16(t, filepath.Join(out, meta.RotTexture))
	ref := vatNSGoReference(t, in)
	checked := 0
	for _, clip := range meta.Clips {
		for f := range clip.FrameCount {
			want := ref(clip.Name, float64(f)/clip.FPS)
			for v := range res.VertexCount {
				pc := piece.Data[4*v : 4*v+4]
				i := int(pc[3])
				texel := (clip.StartRow+f*meta.RowsPerFrame+i/w)*w + i%w
				var pivot, local [3]float64
				rest := [3]float64{float64(merged.Positions[v].X), float64(merged.Positions[v].Y), float64(merged.Positions[v].Z)}
				posBound := 0.0
				for c := range 3 {
					span := meta.BoundsMax[c] - meta.BoundsMin[c]
					pivot[c] = meta.BoundsMin[c] + pos[texel][c]*span
					local[c] = rest[c] - float64(pc[c])
					posBound += span / 131070
				}
				q := [4]float64{}
				for c := range 4 {
					q[c] = rot[texel][c]*2 - 1
				}
				l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
				for c := range 4 {
					q[c] /= l
				}
				d := vatNSGoRotate(q, local)
				got := [3]float64{pivot[0] + d[0], pivot[1] + d[1], pivot[2] + d[2]}
				// Each quaternion component rounds by up to 1/65535, which turns the offset from the pivot by up to about four times that.
				bound := 1e-4 + posBound + 4*math.Sqrt(local[0]*local[0]+local[1]*local[1]+local[2]*local[2])*2/65535
				if dist := sceneclothproxy.VatDist(got, want[v]); dist > bound {
					t.Fatalf("%s frame %d vertex %d: decoded %v, NSGo Game %v (%g apart, allowed %g)", clip.Name, f, v, got, want[v], dist, bound)
				}
				checked++
			}
		}
	}
	if checked != 20*8 {
		t.Fatalf("checked %d vertex frames, want %d", checked, 20*8)
	}

	// NSGo Game plays the turning shard as the source animation turns it.
	masks := vatNSGoCompare(t, dir, res, "shards.glb", "spin", []float32{0, 0.9})
	if diff, _ := vatNSGoMismatch(masks[0], masks[1]); diff < 15 {
		t.Errorf("the VAT at 0 s and 0.9 s differ on only %d pixels", diff)
	}
}

// vatNSGoRotate turns v by the unit quaternion q (x, y, z, w), as kiln_vat_rotate does.
func vatNSGoRotate(q [4]float64, v [3]float64) [3]float64 {
	cross := func(a, b [3]float64) [3]float64 {
		return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	u := [3]float64{q[0], q[1], q[2]}
	c := cross(u, v)
	c = cross(u, [3]float64{c[0] + q[3]*v[0], c[1] + q[3]*v[1], c[2] + q[3]*v[2]})
	return [3]float64{v[0] + 2*c[0], v[1] + 2*c[1], v[2] + 2*c[2]}
}

// TestVATNSGoBones bakes the critter with kiln vat -nsgo -mode bones: it defaults to png16, whose matrices skin mesh.glb to NSGo Game's own skinning within 1e-4 plus their rounding, the merged mesh carries mesh.glb's bind-space vertices, joints and weights as custom attributes, and the player draws what NSGo Game draws of the source.
func TestVATNSGoBones(t *testing.T) {
	dir := vatNSGoProject(t)
	in := writeTestBonesGLBForVAT(t, dir)
	out := filepath.Join(dir, "critter-vat")
	res := runVATBones(t, in, out, "-nsgo")
	if res.Format != "png16" || res.BitDepth != 16 || res.BoneTexture != "bones.png" || res.NSGo == nil {
		t.Fatalf("vat result %+v", res)
	}
	checkVATBonesBundle(t, in, out, 0, 1e-4, 1e-3)

	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(clitest1.MustRead(t, filepath.Join(out, "vat.json")), &meta); err != nil {
		t.Fatal(err)
	}
	m := vatNSGoMaterial(t, res)
	r := meta.BoneRange
	if r == nil || m.Shader != "critter-vat/nsgo/"+clitexpack.VATNSGoBonesShaderFile || m.Params.Textures["vat_bones"].Path != "critter-vat/bones.png" || m.Params.TexturePrecision["vat_bones"] != resource.TexturePrecisionFloat ||
		!slices.Equal(m.VertexInputs, []string{"custom:" + sceneclothproxy.VATJointsAttribute, "custom:" + sceneclothproxy.VATWeightsAttribute}) {
		t.Fatalf("bone range %v shader %q textures %v precision %v inputs %v", r, m.Shader, m.Params.Textures, m.Params.TexturePrecision, m.VertexInputs)
	}
	for k := range 3 {
		if m.Params.Scalars["vat_bone_scale"] != float32(r.Scale) || m.Params.Vec3["vat_bone_translation_min"][k] != float32(r.TranslationMin[k]) || m.Params.Vec3["vat_bone_translation_max"][k] != float32(r.TranslationMax[k]) {
			t.Fatalf("bone params %v %v, want %+v", m.Params.Scalars, m.Params.Vec3, *r)
		}
	}
	if m.Params.Scalars["vat_tex_width"] != 6 || m.Params.Scalars["vat_rows_per_frame"] != 3 {
		t.Fatalf("layout params %v", m.Params.Scalars)
	}

	merged := vatNSGoMergedPrim(t, res.NSGo.Mesh)
	joints, weights := merged.Custom[sceneclothproxy.VATJointsAttribute], merged.Custom[sceneclothproxy.VATWeightsAttribute]
	if len(merged.Positions) != res.VertexCount || len(joints.Data) != 4*res.VertexCount || len(weights.Data) != 4*res.VertexCount {
		t.Fatalf("merged mesh: %d positions, %d joint and %d weight values", len(merged.Positions), len(joints.Data), len(weights.Data))
	}
	vi := 0
	for _, p := range vatStaticVertices(t, filepath.Join(out, "mesh.glb")) {
		for v := range p.Positions {
			j, w := p.Joints0[v], p.Weights0[v]
			if p.Positions[v] != merged.Positions[vi] || p.Normals[v] != merged.Normals[vi] || [4]float32(joints.Data[4*vi:4*vi+4]) != [4]float32{float32(j[0]), float32(j[1]), float32(j[2]), float32(j[3])} || [4]float32(weights.Data[4*vi:4*vi+4]) != [4]float32{w.X, w.Y, w.Z, w.W} {
				t.Fatalf("merged vertex %d: %v joints %v weights %v, mesh.glb %v %v %v", vi, merged.Positions[vi], joints.Data[4*vi:4*vi+4], weights.Data[4*vi:4*vi+4], p.Positions[v], j, w)
			}
			vi++
		}
	}

	// NSGo Game plays the swaying critter as it skins the source.
	masks := vatNSGoCompare(t, dir, res, "critter.glb", "sway", []float32{0.1, 0.6})
	if diff, _ := vatNSGoMismatch(masks[0], masks[1]); diff < 15 {
		t.Errorf("the VAT at 0.1 s and 0.6 s differ on only %d pixels", diff)
	}
}
