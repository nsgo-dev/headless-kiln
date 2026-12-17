package cli

import (
	"encoding/binary"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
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
	data, _, err := scene.ExportGLB(b, nil)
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
	code, stdout, stderr := runCapture(t, "bakemaps", high, "-low", low, "-sets", "material", "-set-size", "hair=128", "-size", "64", "-maps-dir", mapsDir, "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("kiln bakemaps -sets material failed (exit %d): %s\n%s", code, stderr, stdout)
	}
	var doc bakemapsResult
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
		{[]string{"-sets", "udim", "-lods", "1,0.5"}, "-lods cannot be used with -sets"},
	} {
		args := append([]string{"bakemaps", "-low", "x.glb"}, tc.args...)
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitUsage || !strings.Contains(stderr+stdout, tc.want) {
			t.Errorf("%v: exit %d, output %q, want usage error %q", tc.args, code, stderr+stdout, tc.want)
		}
	}
}
