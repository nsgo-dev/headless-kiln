package clitests6

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// lodMatPatch appends to m an n x n grid spanning o + s*u + t*v for s, t in [0, 1], raised by h(s, t) along u x v, which faces out, with h's slopes along s and t; its UVs are (s, t).
func lodMatPatch(m *render3d.Mesh, n int, o, u, v math3d.Vec3, h func(s, t float32) (height, ds, dt float32)) {
	nrm := u.Cross(v).Norm()
	base := uint32(len(m.Positions))
	for j := 0; j <= n; j++ {
		for i := 0; i <= n; i++ {
			s, t := float32(i)/float32(n), float32(j)/float32(n)
			hv, hs, ht := h(s, t)
			m.Positions = append(m.Positions, o.Add(u.Scale(s)).Add(v.Scale(t)).Add(nrm.Scale(hv)))
			m.Normals = append(m.Normals, u.Add(nrm.Scale(hs)).Cross(v.Add(nrm.Scale(ht))).Norm())
			m.UVs = append(m.UVs, math3d.Vec2{X: s, Y: t})
		}
	}
	for j := range n {
		for i := range n {
			a := base + uint32(j*(n+1)+i)
			b, c, d := a+1, a+uint32(n+1)+1, a+uint32(n+1)
			m.Indices = append(m.Indices, a, b, c, a, c, d)
		}
	}
}

// lodMatTexture is a 32x32 texture of two colours in bands 8 texels wide, across both axes when checker is set and across s alone otherwise.
func lodMatTexture(name string, a, b color.NRGBA, checker bool) *scenemodel.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			k := x / 8
			if checker {
				k += y / 8
			}
			c := a
			if k%2 == 1 {
				c = b
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return &scenemodel.Texture{Name: name, Image: img, Mipmaps: true, Sampler: render3d.SamplerOptions{
		MinFilter: gpu.FilterLinear, MagFilter: gpu.FilterLinear, MipmapFilter: gpu.FilterLinear,
		AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat,
	}}
}

// writeLODMaterialCrate writes a unit crate of two textured materials to dir: a striped wooden lid embossed with a grid of bumps finer than a coarse level keeps, and steel sides and bottom.
func writeLODMaterialCrate(t *testing.T, dir string) string {
	t.Helper()
	var lid, sides render3d.Mesh
	bumps := func(s, t float32) (float32, float32, float32) {
		const amp, waves = 0.03, 4
		w := 2 * math.Pi * waves
		ss, cs := math.Sincos(w * float64(s))
		st, ct := math.Sincos(w * float64(t))
		return float32(amp * ss * st), float32(amp * w * cs * st), float32(amp * w * ss * ct)
	}
	flat := func(float32, float32) (float32, float32, float32) { return 0, 0, 0 }
	lodMatPatch(&lid, 48, math3d.Vec3{X: -0.5, Y: 0.5, Z: 0.5}, math3d.Vec3{X: 1}, math3d.Vec3{Z: -1}, bumps)
	for _, f := range [][3]math3d.Vec3{
		{{X: -0.5, Y: -0.5, Z: -0.5}, {X: 1}, {Z: 1}},
		{{X: 0.5, Y: -0.5, Z: 0.5}, {Z: -1}, {Y: 1}},
		{{X: -0.5, Y: -0.5, Z: -0.5}, {Z: 1}, {Y: 1}},
		{{X: -0.5, Y: -0.5, Z: 0.5}, {X: 1}, {Y: 1}},
		{{X: 0.5, Y: -0.5, Z: -0.5}, {X: -1}, {Y: 1}},
	} {
		lodMatPatch(&sides, 6, f[0], f[1], f[2], flat)
	}
	wood := scenemodel.Material{Name: "Wood", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.7,
		BaseColorTexture: lodMatTexture("wood.png", color.NRGBA{R: 196, G: 128, B: 64, A: 255}, color.NRGBA{R: 120, G: 72, B: 36, A: 255}, false)}
	steel := scenemodel.Material{Name: "Steel", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.35, Metallic: 0.6,
		BaseColorTexture: lodMatTexture("steel.png", color.NRGBA{R: 70, G: 96, B: 150, A: 255}, color.NRGBA{R: 150, G: 156, B: 166, A: 255}, true)}

	layer := scene3d.NewNode("main")
	n := scene3d.NewNode("Crate")
	_ = layer.AddChild(n)
	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "Crate", Parts: []scenemodel.Part{
			{Mesh: lid, MeshID: 1, Material: wood, MaterialID: 1},
			{Mesh: sides, MeshID: 2, Material: steel, MaterialID: 2},
		}}},
		Meshes:    2,
		Materials: 2,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"Crate": n},
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "crate.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// lodMatRatios gives the crate four levels, the coarser ones flattening the lid's bumps.
const lodMatRatios = "1,0.4,0.12,0.05"

func runLODMaterial(t *testing.T, args ...string) cliuv.LodgenResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"lodgen", "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lodgen %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var doc cliuv.LodgenResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	return doc
}

// lodMatParts loads the model at path and returns its parts.
func lodMatParts(t *testing.T, path string) []scenemodel.Part {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	var parts []scenemodel.Part
	for _, d := range sc.Built.Drawables {
		parts = append(parts, d.Parts...)
	}
	return parts
}

// renderLODMat renders the model at path at 64x36 on the CPU.
func renderLODMat(t *testing.T, path string) *image.RGBA {
	t.Helper()
	out := strings.TrimSuffix(path, ".glb") + ".png"
	if code, stdout, stderr := clitest1.RunCapture(t, "render", path, "-size", "64x36", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s\n%s", path, code, stdout, stderr)
	}
	return clitest1.ReadPNG(t, out)
}

// meanDiff is the mean absolute difference of a and b's colour channels, from 0 to 1.
func meanDiff(a, b *image.RGBA) float64 {
	var sum float64
	for i := 0; i+3 < len(a.Pix); i += 4 {
		for c := range 3 {
			sum += math.Abs(float64(a.Pix[i+c]) - float64(b.Pix[i+c]))
		}
	}
	return sum / float64(len(a.Pix)/4*3) / 255
}

func TestLODGenMaterialLOD(t *testing.T) {
	dir := t.TempDir()
	in := writeLODMaterialCrate(t, dir)
	plainDir, mergedDir, againDir := filepath.Join(dir, "plain"), filepath.Join(dir, "merged"), filepath.Join(dir, "again")
	combined := filepath.Join(dir, "crate_lods.glb")

	plain := runLODMaterial(t, in, "-ratios", lodMatRatios, "-out-dir", plainDir)
	merged := runLODMaterial(t, in, "-ratios", lodMatRatios, "-material-lod", "2:256", "-out-dir", mergedDir, "-o", combined)
	runLODMaterial(t, in, "-ratios", lodMatRatios, "-material-lod", "2:256", "-out-dir", againDir)

	// Every level reports its materials and textures; from LOD2 on the level draws one material whose atlas halves per level.
	for i, lv := range plain.Levels {
		if lv.Materials != 2 || lv.AtlasSize != 0 || len(lv.Textures) != 2 {
			t.Fatalf("plain LOD%d = %d materials, atlas %d, textures %+v; want the source's 2 materials and 2 textures", i, lv.Materials, lv.AtlasSize, lv.Textures)
		}
	}
	wantAtlas := []int{0, 0, 256, 128}
	for i, lv := range merged.Levels {
		if lv.AtlasSize != wantAtlas[i] {
			t.Fatalf("LOD%d atlas = %d, want %d", i, lv.AtlasSize, wantAtlas[i])
		}
		if lv.ScreenSize != plain.Levels[i].ScreenSize || lv.Triangles != plain.Levels[i].Triangles {
			t.Fatalf("LOD%d screenSize %g tris %d, want the plain chain's %g and %d", i, lv.ScreenSize, lv.Triangles, plain.Levels[i].ScreenSize, plain.Levels[i].Triangles)
		}
		if i < 2 {
			if lv.Materials != 2 {
				t.Fatalf("LOD%d materials = %d, want 2 kept", i, lv.Materials)
			}
			continue
		}
		var bytes int64
		maps := map[string]bool{}
		for _, tex := range lv.Textures {
			if tex.Width != wantAtlas[i] || tex.Height != wantAtlas[i] {
				t.Fatalf("LOD%d texture %+v, want %dx%d", i, tex, wantAtlas[i], wantAtlas[i])
			}
			maps[tex.Maps] = true
			bytes += scenelod.MipChainBytes(tex.Width, tex.Height)
		}
		if lv.Materials != 1 || !maps["baseColor"] || !maps["normal"] || !maps["metallicRoughness+occlusion"] || len(lv.Textures) != 3 {
			t.Fatalf("LOD%d = %d materials, textures %+v; want one material drawing one base color, normal and ORM atlas", i, lv.Materials, lv.Textures)
		}
		if lv.TextureBytes != bytes {
			t.Fatalf("LOD%d textureBytes = %d, want %d", i, lv.TextureBytes, bytes)
		}
	}
	if l2, l3 := merged.Levels[2].TextureBytes, merged.Levels[3].TextureBytes; l2-4*l3 < 0 || l2-4*l3 > 64 {
		t.Fatalf("textureBytes LOD3 %d, LOD2 %d: want about a quarter at half the width", l3, l2)
	}
	var manifest cliuv.LodgenManifest
	if data, err := os.ReadFile(merged.Manifest); err != nil || json.Unmarshal(data, &manifest) != nil {
		t.Fatalf("read manifest %s: %v", merged.Manifest, err)
	}
	for i, lv := range manifest.Levels {
		if lv.AtlasSize != wantAtlas[i] || lv.Materials != merged.Levels[i].Materials || lv.TextureBytes != merged.Levels[i].TextureBytes {
			t.Fatalf("manifest LOD%d = %+v, want the result's %+v", i, lv, merged.Levels[i])
		}
	}

	// The written level draws one material on every part, and its normal atlas carries the lid's bumps the coarse mesh flattened.
	for _, level := range []int{2, 3} {
		parts := lodMatParts(t, merged.Levels[level].File)
		mat := parts[0].Material
		for _, p := range parts {
			if p.MaterialID != parts[0].MaterialID || p.Material.BaseColorTexture == nil || p.Material.BaseColorTexture.Image != mat.BaseColorTexture.Image {
				t.Fatalf("LOD%d parts draw more than one material", level)
			}
		}
		if mat.NormalTexture == nil || mat.NormalTexture.Image.Bounds().Dx() != wantAtlas[level] {
			t.Fatalf("LOD%d has no %dpx normal atlas", level, wantAtlas[level])
		}
		img := mat.NormalTexture.Image
		tilted, total := 0, 0
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				r, g, _, _ := img.At(x, y).RGBA()
				nx, ny := float64(r)/0xffff*2-1, float64(g)/0xffff*2-1
				total++
				if math.Hypot(nx, ny) > 0.2 {
					tilted++
				}
			}
		}
		if frac := float64(tilted) / float64(total); frac < 0.04 {
			t.Fatalf("LOD%d normal atlas tilts %.4f of its texels, want the lid's bumps", level, frac)
		}
	}
	for i, lv := range plain.Levels[2:] {
		for _, p := range lodMatParts(t, lv.File) {
			if p.Material.NormalTexture != nil {
				t.Fatalf("plain LOD%d has a normal map", i+2)
			}
		}
	}

	// Rendered at the size it is seen, the merged level looks like the level drawing the source's materials. They differ by the relief the merged level's normal atlas keeps and the plain one lost with its geometry, and by the atlas's resampling of the source textures: about 0.005 of full scale here, so 0.02 leaves room for the tolerance between architectures while a lost or mismatched atlas, which recolours the whole box, does not.
	for _, level := range []int{2, 3} {
		d := meanDiff(renderLODMat(t, plain.Levels[level].File), renderLODMat(t, merged.Levels[level].File))
		if d > 0.02 {
			t.Fatalf("LOD%d merged render differs from the plain level by %.4f, want at most 0.02", level, d)
		}
	}

	// The same input bakes the same bytes.
	for i := range merged.Levels {
		a, _ := os.ReadFile(merged.Levels[i].File)
		b, _ := os.ReadFile(filepath.Join(againDir, filepath.Base(merged.Levels[i].File)))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Fatalf("LOD%d bytes differ between two runs", i)
		}
	}

	// The combined file holds every level: LOD0's two materials and one of each merged level, each with its own atlas images.
	if merged.CombinedFile != combined || merged.CombinedBytes == 0 {
		t.Fatalf("combined file = %q (%d bytes)", merged.CombinedFile, merged.CombinedBytes)
	}
	gdoc := clitest2.LoadGLBDoc(t, combined)
	if len(gdoc.Materials) != 4 || len(gdoc.Images) != 2+3+3 {
		t.Fatalf("combined file has %d materials and %d images, want 4 and 8", len(gdoc.Materials), len(gdoc.Images))
	}
}

// TestLODGenMaterialLODExplicitSizesAndFarCard names each level's atlas and keeps a -far-lod card as it is.
func TestLODGenMaterialLODExplicitSizesAndFarCard(t *testing.T) {
	dir := t.TempDir()
	in := writeLODMaterialCrate(t, dir)
	doc := runLODMaterial(t, in, "-ratios", lodMatRatios, "-material-lod", "1:512,3:64", "-far-lod", "cross", "-far-size", "64", "-out-dir", filepath.Join(dir, "lods"))
	want := []int{0, 512, 256, 64, 0}
	if len(doc.Levels) != len(want) {
		t.Fatalf("levels = %d, want %d", len(doc.Levels), len(want))
	}
	for i, lv := range doc.Levels {
		if lv.AtlasSize != want[i] {
			t.Fatalf("LOD%d atlas = %d, want %d", i, lv.AtlasSize, want[i])
		}
	}
	card := doc.Levels[4]
	if card.Billboard != "cross" || card.Materials != 1 || len(card.Textures) != 2 || card.Textures[0].Width != 64 {
		t.Fatalf("far card = %+v, want the cross card with its own 64px albedo and normal", card)
	}
}

func TestLODGenMaterialLODUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := writeLODMaterialCrate(t, dir)
	for _, spec := range []string{"0", "4", "x", "2:100", "2:32", "2:8192", "2:abc", "3,2", "2:256,3:512", ",", "2:256,2:128"} {
		code, stdout, stderr := clitest1.RunCapture(t, "lodgen", in, "-ratios", lodMatRatios, "-material-lod", spec, "-out-dir", filepath.Join(dir, "lods"))
		if code != clicore.ExitUsage || !strings.Contains(stderr, "-material-lod") {
			t.Errorf("-material-lod %q: exit %d, want a usage error naming the flag\n%s\n%s", spec, code, stdout, stderr)
		}
	}
}
