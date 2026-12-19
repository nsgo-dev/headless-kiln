package clitests2

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// setsBoxMesh is a 0.8 m box centred at x = cx, each face's UVs squeezed into u0 .. u0+du.
func setsBoxMesh(cx, u0, du float32) render3d.Mesh {
	const h = 0.4
	faces := [6][4]math3d.Vec3{
		{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}},
		{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}},
		{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}},
		{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}},
		{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}},
		{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}},
	}
	normals := [6]math3d.Vec3{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}}
	uvs := [4]math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}}
	var m render3d.Mesh
	for fi, f := range faces {
		base := uint32(len(m.Positions))
		for k, p := range f {
			p.X += cx
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, normals[fi])
			m.UVs = append(m.UVs, math3d.Vec2{X: u0 + uvs[k].X*du, Y: uvs[k].Y})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func writeSetsGLB(t *testing.T, path string, parts ...scenemodel.Part) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("model")
	_ = root.AddChild(n)
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"model": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "model", Parts: parts}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBakemapsMaterialSets bakes an opaque body and a blended hair onto a two-material -low mesh with -sets material.
func TestBakemapsMaterialSets(t *testing.T) {
	dir := t.TempDir()
	high, low := filepath.Join(dir, "high.glb"), filepath.Join(dir, "low.glb")
	writeSetsGLB(t, high,
		scenemodel.Part{Mesh: setsBoxMesh(-1, 0, 1), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 0.8, Y: 0.1, Z: 0.1, W: 1}, Roughness: 0.6}},
		scenemodel.Part{Mesh: setsBoxMesh(1, 0, 1), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "strands", BaseColor: math3d.Vec4{X: 0.1, Y: 0.1, Z: 0.8, W: 0.5}, Roughness: 0.4, AlphaMode: render3d.AlphaBlend, DoubleSided: true}},
	)
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	writeSetsGLB(t, low,
		scenemodel.Part{Mesh: setsBoxMesh(-1, 0, 0.5), MeshID: 1, MaterialID: 1, Material: scenemodel.Material{Name: "body", BaseColor: white}},
		scenemodel.Part{Mesh: setsBoxMesh(1, 0.5, 0.5), MeshID: 2, MaterialID: 2, Material: scenemodel.Material{Name: "hair", BaseColor: white}},
	)
	mapsDir, out := filepath.Join(dir, "maps"), filepath.Join(dir, "out.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "bakemaps", high, "-low", low, "-sets", "material", "-set-size", "hair=128", "-size", "64", "-maps-dir", mapsDir, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps -sets material failed (exit %d): %s\n%s", code, stderr, stdout)
	}
	var doc clibakemaps.BakemapsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if doc.SetMode != "material" || len(doc.Sets) != 2 || doc.Sets[0].Name != "body" || doc.Sets[1].Name != "hair" || doc.MapFiles != nil {
		t.Fatalf("unexpected sets: mode %q sets %+v mapFiles %v", doc.SetMode, doc.Sets, doc.MapFiles)
	}
	if doc.Sets[0].AlphaMode != "opaque" || doc.Sets[1].AlphaMode != "blend" || !doc.Sets[1].DoubleSided {
		t.Errorf("set materials %+v", doc.Sets)
	}
	for _, s := range doc.Sets {
		want := filepath.Join(mapsDir, s.Name+"_basecolor.png")
		if s.MapFiles["basecolor"] != want {
			t.Fatalf("set %s basecolor written to %q, want %q", s.Name, s.MapFiles["basecolor"], want)
		}
		f, err := os.Open(want)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != s.Size || (s.Name == "hair") != (s.Size == 128) {
			t.Errorf("set %s map is %d wide, size %d", s.Name, img.Bounds().Dx(), s.Size)
		}
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var gltf struct {
		Materials []struct {
			Name        string `json:"name"`
			AlphaMode   string `json:"alphaMode"`
			DoubleSided bool   `json:"doubleSided"`
		} `json:"materials"`
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	if err := json.Unmarshal(data[20:20+n], &gltf); err != nil {
		t.Fatal(err)
	}
	modes := map[string]string{}
	for _, m := range gltf.Materials {
		modes[m.Name] = m.AlphaMode
	}
	if len(gltf.Materials) != 2 || modes["body"] != "" || modes["hair"] != "BLEND" {
		t.Errorf("baked .glb materials %+v, want an opaque body and a blended hair", gltf.Materials)
	}
}

func TestBakemapsSetsUsageErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-set-size", "body=128"}, "-set-size needs -sets"},
		{[]string{"-sets", "object"}, "-sets:"},
		{[]string{"-sets", "material", "-set-size", "body"}, "-set-size:"},
		{[]string{"-sets", "udim", "-cage", "cage.glb"}, "-cage cannot be used with -sets"},
	} {
		args := append([]string{"bakemaps", "-low", "x.glb"}, tc.args...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr+stdout, tc.want) {
			t.Errorf("%v: exit %d, output %q, want usage error %q", tc.args, code, stderr+stdout, tc.want)
		}
	}
}

// setsGridMesh is a 0.8 m square at x = cx facing +Z, cut into n by n quads so a LOD chain can decimate it, its UVs squeezed into u0 .. u0+du.
func setsGridMesh(cx, u0, du float32, n int) render3d.Mesh {
	var m render3d.Mesh
	for r := range n + 1 {
		for c := range n + 1 {
			s, t := float32(c)/float32(n), float32(r)/float32(n)
			// A gentle bulge keeps the decimation from flattening the square to two triangles.
			z := 0.05 * (1 - (2*s-1)*(2*s-1)) * (1 - (2*t-1)*(2*t-1))
			m.Positions = append(m.Positions, math3d.Vec3{X: cx - 0.4 + 0.8*s, Y: -0.4 + 0.8*t, Z: z})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: u0 + s*du, Y: 1 - t})
		}
	}
	w := uint32(n + 1)
	for r := range uint32(n) {
		for c := range uint32(n) {
			i := r*w + c
			m.Indices = append(m.Indices, i, i+1, i+w, i+1, i+w+1, i+w)
		}
	}
	return m
}

// writeSkinnedSetsGLB writes a body and a hair grid as two parts of one drawable, skinned to a two-joint rig and sharing a "blink" morph target.
func writeSkinnedSetsGLB(t *testing.T, path string, white bool) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("model")
	_ = root.AddChild(n)
	j0, j1 := scene3d.NewNode("j0"), scene3d.NewNode("j1")
	_ = root.AddChild(j0)
	_ = j0.AddChild(j1)
	body, hair := scenemodel.Material{Name: "skin", BaseColor: math3d.Vec4{X: 0.8, Y: 0.1, Z: 0.1, W: 1}}, scenemodel.Material{Name: "strands", BaseColor: math3d.Vec4{X: 0.1, Y: 0.1, Z: 0.8, W: 1}}
	bodyU, hairU, du := float32(0), float32(0), float32(1)
	if white {
		body = scenemodel.Material{Name: "body", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
		hair = scenemodel.Material{Name: "hair", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
		hairU, du = 0.5, 0.5
	}
	d := &scenemodel.Drawable{Node: n, Object: "model", Parts: []scenemodel.Part{
		{Mesh: setsGridMesh(-0.5, bodyU, du, 12), MeshID: 1, MaterialID: 1, Material: body},
		{Mesh: setsGridMesh(0.5, hairU, du, 12), MeshID: 2, MaterialID: 2, Material: hair},
	}}
	d.Skin = &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()}}
	for pi := range d.Parts {
		pos := d.Parts[pi].Mesh.Positions
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, len(pos)), Weights: make([]math3d.Vec4, len(pos))}
		morph := make([]math3d.Vec3, len(pos))
		for i, p := range pos {
			w := p.Y + 0.5
			ps.Joints[i] = [4]uint16{0, 1, 0, 0}
			ps.Weights[i] = math3d.Vec4{X: 1 - w, Y: w}
			morph[i] = math3d.Vec3{Z: 0.1 * p.Y}
		}
		d.Parts[pi].Skin = ps
		if err := d.SetMorphTargets(pi, []scenemodel.MorphTarget{{Name: "blink", Positions: morph}}); err != nil {
			t.Fatal(err)
		}
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"model": n},
		Drawables: []*scenemodel.Drawable{d},
		Skins:     []*scenemodel.Skin{d.Skin},
		Meshes:    3,
		Materials: 3,
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBakemapsMaterialSetsLODs bakes a skinned, morphing two-material character with -sets material -lods: every level draws each part with its set's material, and the maps baked from level 0 are written once.
func TestBakemapsMaterialSetsLODs(t *testing.T) {
	dir := t.TempDir()
	high, low := filepath.Join(dir, "high.glb"), filepath.Join(dir, "low.glb")
	writeSkinnedSetsGLB(t, high, false)
	writeSkinnedSetsGLB(t, low, true)
	run := func(outDir string) (clibakemaps.BakemapsResult, []byte) {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, "bakemaps", high, "-low", low, "-sets", "material", "-lods", "1,0.5", "-size", "64", "-aa", "1", "-maps", "basecolor,normal", "-o", outDir, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln bakemaps -sets material -lods failed (exit %d): %s\n%s", code, stderr, stdout)
		}
		var doc clibakemaps.BakemapsResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout)
		}
		data, err := os.ReadFile(doc.File)
		if err != nil {
			t.Fatal(err)
		}
		return doc, data
	}
	doc, data := run(filepath.Join(dir, "lods"))
	if doc.SetMode != "material" || len(doc.Sets) != 2 || doc.Sets[0].Name != "body" || doc.Sets[1].Name != "hair" {
		t.Fatalf("unexpected sets: mode %q sets %+v", doc.SetMode, doc.Sets)
	}
	if len(doc.LODs) != 2 || doc.LODs[1].Triangles >= doc.LODs[0].Triangles {
		t.Fatalf("unexpected LOD chain %+v", doc.LODs)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("parse lod chain glb: %v", err)
	}
	if len(g.Materials) != 2 || len(g.Skins) == 0 {
		t.Fatalf("chain has %d materials and %d skins, want the two set materials and a skin", len(g.Materials), len(g.Skins))
	}
	// The two set materials draw distinct baked base colors, which both levels share.
	if g.Materials[0].BaseColorTexture == nil || g.Materials[1].BaseColorTexture == nil || g.Materials[0].BaseColorTexture.TextureIndex == g.Materials[1].BaseColorTexture.TextureIndex {
		t.Fatalf("set materials do not bind their own base color maps: %+v / %+v", g.Materials[0].BaseColorTexture, g.Materials[1].BaseColorTexture)
	}
	levels := map[int]bool{}
	for _, nd := range g.Nodes {
		if nd.Mesh < 0 {
			continue
		}
		level := 0
		if strings.Contains(nd.Name, "_LOD1") {
			level = 1
		}
		mesh := g.Meshes[nd.Mesh]
		var mats []string
		for _, prim := range mesh.Primitives {
			mats = append(mats, g.Materials[prim.Material].Name)
			if len(prim.Joints0) == 0 {
				t.Errorf("level %d primitive of %s lost its skin", level, nd.Name)
			}
			if level == 0 && len(prim.Targets) != 1 {
				t.Errorf("level 0 primitive of %s has %d morph targets, want the blink target", nd.Name, len(prim.Targets))
			}
		}
		slices.Sort(mats)
		if !slices.Equal(mats, []string{"body", "hair"}) {
			t.Errorf("level %d node %s draws materials %v, want body and hair", level, nd.Name, mats)
		}
		levels[level] = true
	}
	if !levels[0] || !levels[1] {
		t.Fatalf("chain levels %v, want 0 and 1", levels)
	}
	if _, again := run(filepath.Join(dir, "again")); !bytes.Equal(data, again) {
		t.Error("the -sets -lods chain is not deterministic")
	}
}
