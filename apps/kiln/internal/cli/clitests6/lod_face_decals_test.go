package clitests6

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// paintedHead is a head as a generator paints one: a sphere of radius 0.1 m about (0, 1.5, 0) whose base colour texture, projected from the front, is skin with two eyes, dark lashes over a blue iris, and a thin mouth line; a skin's Neck and Head joints stand under it.
func paintedHead(t *testing.T) *scenemodel.Built {
	t.Helper()
	const size = 256
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			u, v := (float64(x)+0.5)/size, (float64(y)+0.5)/size
			c := color.RGBA{244, 212, 199, 255}
			for _, eu := range []float64{0.32, 0.68} {
				du, dv := (u-eu)/0.08, (v-0.45)/0.06
				if du*du+dv*dv <= 1 {
					c = color.RGBA{60, 80, 150, 255}
					if dv < -0.4 {
						c = color.RGBA{40, 30, 35, 255}
					}
				}
			}
			if math.Abs(v-0.72) < 0.006 && math.Abs(u-0.5) < 0.07 {
				c = color.RGBA{170, 90, 95, 255}
			}
			img.Set(x, y, c)
		}
	}
	var mesh render3d.Mesh
	const rings, segs = 64, 96
	for r := 0; r <= rings; r++ {
		th := math.Pi * float64(r) / rings
		for s := 0; s <= segs; s++ {
			ph := 2 * math.Pi * float64(s) / segs
			p := math3d.Vec3{X: float32(0.1 * math.Sin(th) * math.Sin(ph)), Y: float32(1.5 + 0.1*math.Cos(th)), Z: float32(0.1 * math.Sin(th) * math.Cos(ph))}
			mesh.Positions = append(mesh.Positions, p)
			mesh.Normals = append(mesh.Normals, p.Sub(math3d.Vec3{Y: 1.5}).Norm())
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: (p.X + 0.1) / 0.2, Y: (1.6 - p.Y) / 0.2})
		}
	}
	for r := range rings {
		for s := range segs {
			a := uint32(r*(segs+1) + s)
			b, c, d := a+1, a+uint32(segs+1), a+uint32(segs+2)
			mesh.Indices = append(mesh.Indices, a, c, b, b, c, d)
		}
	}
	root := scene3d.NewNode("head")
	neck, head := scene3d.NewNode("Neck"), scene3d.NewNode("Head")
	neck.SetPosition(math3d.Vec3{Y: 1.4})
	head.SetPosition(math3d.Vec3{Y: 0.05})
	geo := scene3d.NewNode("geo")
	for _, add := range [][2]*scene3d.Node{{root, neck}, {neck, head}, {root, geo}} {
		if err := add[0].AddChild(add[1]); err != nil {
			t.Fatal(err)
		}
	}
	return &scenemodel.Built{
		Objects: map[string]*scene3d.Node{"head": root},
		Skins:   []*scenemodel.Skin{{Name: "head", Joints: []*scene3d.Node{neck, head}}},
		Drawables: []*scenemodel.Drawable{{Node: geo, Object: "head", Parts: []scenemodel.Part{{
			Mesh: mesh, MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.8, BaseColorTexture: &scenemodel.Texture{Image: img}},
		}}}},
		Meshes: 1, Materials: 1,
	}
}

// posedArea is the area d draws, its first part posed at weight 1 of each target of names and 0 of the rest.
func posedArea(t *testing.T, d *scenemodel.Drawable, names ...string) float64 {
	t.Helper()
	w := make([]float32, len(d.MorphTargetNames()))
	for _, n := range names {
		i := d.MorphTargetIndex(n)
		if i < 0 {
			t.Fatalf("%s has no target %q", d.Node.Name, n)
		}
		w[i] = 1
	}
	if err := d.SetMorphWeights(w); err != nil {
		t.Fatal(err)
	}
	m, _ := d.PosedMesh(0)
	area := 0.0
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		area += float64(b.Sub(a).Cross(c.Sub(a)).Len()) / 2
	}
	return area
}

// TestLODFaceDecalsWhole keeps a painted face's decals whole on every level of a LOD chain while the head decimates: each coarser level draws the finest decals' mesh, with every target, even with the body's shapes kept on the finest level alone, so blink unfolds its lids and aa opens its mouth as far as on the finest level, and the .glb writes the decals' geometry once for every level.
func TestLODFaceDecalsWhole(t *testing.T) {
	b := paintedHead(t)
	if _, _, err := sceneface.AddFaceShapes(b, []string{"vrm"}); err != nil {
		t.Fatal(err)
	}
	decals := b.Drawables[1]
	if decals.Node.Name != "FaceDecals" {
		t.Fatalf("drawable %q, want the FaceDecals", decals.Node.Name)
	}
	finest := decals.Parts[0]
	baseTris, baseVerts := climesh.CountLODParts(scenelod.CaptureLODParts(b))
	coarse, stats, restore, err := climesh.DecimateLODLevels(b, []float64{1, 0.3, 0.15}, 1, 0, false, true, nil, false, false, baseTris, baseVerts, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer restore()
	decalTris := climesh.PartTriangles(finest)
	for k, lv := range coarse {
		ps := lv[decals]
		if len(ps) != 1 || ps[0].MeshID != finest.MeshID || climesh.PartTriangles(ps[0]) != decalTris {
			t.Fatalf("level %d decals: %d parts, mesh %d of %d triangles; want the finest's mesh %d of %d", k+1, len(ps), ps[0].MeshID, climesh.PartTriangles(ps[0]), finest.MeshID, decalTris)
		}
		if head := lv[b.Drawables[0]][0]; climesh.PartTriangles(head) >= climesh.PartTriangles(b.Drawables[0].Parts[0]) {
			t.Errorf("level %d head kept %d triangles", k+1, climesh.PartTriangles(head))
		}
		if stats[k+1].Triangles < decalTris {
			t.Errorf("level %d counts %d triangles, fewer than its decals' %d", k+1, stats[k+1].Triangles, decalTris)
		}
	}

	rep, detach, err := scenelod.AttachLODLevels(b, coarse, scenelod.LODAttachOptions{KeepShapes: sceneface.KeepLODShapes(1), DropBlank: true})
	if err != nil {
		t.Fatal(err)
	}
	defer detach()
	if !slices.Contains(rep.Nodes, "FaceDecals") {
		t.Fatalf("LOD chains %v, want the FaceDecals'", rep.Nodes)
	}
	restA, blinkA, aaA := posedArea(t, decals), posedArea(t, decals, "blink"), posedArea(t, decals, "aa")
	posedArea(t, decals)
	for level := 1; level <= len(coarse); level++ {
		for _, d := range b.Drawables {
			if d != decals && len(d.LODMorphTargets(0, level)) != 0 {
				t.Errorf("%s keeps targets on level %d", d.Node.Name, level)
			}
		}
		// drawn is the decals as they draw at the level.
		drawn := &scenemodel.Drawable{Node: decals.Node, Object: decals.Object, Parts: []scenemodel.Part{{Mesh: decals.Parts[0].LODs[level].Mesh}}}
		if err := drawn.SetMorphTargets(0, decals.LODMorphTargets(0, level)); err != nil {
			t.Fatal(err)
		}
		if got := drawn.MorphTargetNames(); !slices.Equal(got, decals.MorphTargetNames()) {
			t.Errorf("level %d decals have targets %v, want %v", level, got, decals.MorphTargetNames())
			continue
		}
		rest, blink, aa := posedArea(t, drawn), posedArea(t, drawn, "blink"), posedArea(t, drawn, "aa")
		near := func(what string, got, want float64) {
			if math.Abs(got-want) > 1e-3*want {
				t.Errorf("level %d decals: %s draws %.4g m², the finest %.4g m²", level, what, got, want)
			}
		}
		near("rest", rest, restA)
		near("blink", blink-rest, blinkA-restA)
		near("aa", aa-rest, aaA-restA)
		if aa-rest < 1e-5 {
			t.Errorf("level %d decals: aa opens %.3g m² of mouth", level, aa-rest)
		}
	}

	glb, _, err := sceneexportglb.ExportGLBWith(b, scenemodel.ExportOptions{LODs: true})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "head.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	doc, _ := clitest2.GlbParts(t, path)
	var nodes []struct {
		Name string `json:"name"`
		Mesh *int   `json:"mesh"`
	}
	if err := json.Unmarshal(doc["nodes"], &nodes); err != nil {
		t.Fatal(err)
	}
	var meshes []struct {
		Primitives json.RawMessage `json:"primitives"`
	}
	if err := json.Unmarshal(doc["meshes"], &meshes); err != nil {
		t.Fatal(err)
	}
	levels, drawn := 0, map[string]bool{}
	for _, nd := range nodes {
		name := nd.Name[strings.LastIndex(nd.Name, "/")+1:]
		if base, _, ok := gltf.ParseLODNodeName(name); (ok && base == "FaceDecals" || name == "FaceDecals") && nd.Mesh != nil {
			levels++
			drawn[string(meshes[*nd.Mesh].Primitives)] = true
		}
	}
	if levels != 3 || len(drawn) != 1 {
		t.Errorf("%d levels of the decals draw %d sets of accessors, want 3 sharing one", levels, len(drawn))
	}
}
