package scenemeshops

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestModifiersKeepGLTFTangentHandedness builds a normal-mapped sphere through NSGo Game, which gives the part the tangents its renderer shades the normal map with (W negated from GenerateTangents' convention), and checks that a modifier that only moves the mesh regenerates MikkTSpace tangents with the handedness NSGo Game shades with, so kiln mesh exports TANGENT with glTF's handedness.
func TestModifiersKeepGLTFTangentHandedness(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 128, 128, 255, 255
	}
	f, err := os.Create(filepath.Join(dir, "normal.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "n.material.yaml"), []byte("type: material\nversion: 1\nname: N\nnormalMap:\n  texture: normal.png\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "t.scene.yaml")
	if err := os.WriteFile(path, []byte("version: 4\nname: T\nlayers:\n  - name: main\n    objects:\n      - id: ball\n        \"y\": 2\n        mesh: sphere\n        material: n.material.yaml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil || s == nil {
		t.Fatalf("Load: %v %v", err, ds)
	}
	part := -1
	d := s.Built.Drawables[0]
	for i := range d.Parts {
		if d.Parts[i].Material.NormalTexture != nil {
			part = i
		}
	}
	if part < 0 || len(d.Parts[part].Mesh.Tangents) == 0 {
		t.Fatal("the normal-mapped sphere has no tangents")
	}
	built := append([]math3d.Vec4(nil), d.Parts[part].Mesh.Tangents...)
	orig := d.Parts[part].Mesh
	want, _ := scenemesh.MikkTSpace(orig.Positions, orig.Normals, orig.UVs, orig.Indices)
	if _, err := ApplyMeshModifiers(s.Built, scenemesh.MeshProcessOptions{Ground: true}); err != nil {
		t.Fatal(err)
	}
	m := s.Built.Drawables[0].Parts[part].Mesh
	got := m.Tangents
	if len(got) != len(want) {
		t.Fatalf("%d tangents after -ground, want %d", len(got), len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.W != w.W {
			t.Fatalf("tangent %d W = %v after -ground, want MikkTSpace's %v", i, g.W, w.W)
		}
		if dx, dy, dz := g.X-w.X, g.Y-w.Y, g.Z-w.Z; dx*dx+dy*dy+dz*dz > 1e-8 {
			t.Fatalf("tangent %d = %v after -ground, want %v", i, g, w)
		}
		// Away from the poles, where NSGo Game's GenerateTangents flips the sign of the pole vertices, the handedness is the one NSGo Game shades with.
		if n := m.Normals[i]; n.Y*n.Y < 0.998 && g.W != built[i].W {
			t.Fatalf("tangent %d W = %v after -ground, want %v as NSGo Game shades it", i, g.W, built[i].W)
		}
	}
}
