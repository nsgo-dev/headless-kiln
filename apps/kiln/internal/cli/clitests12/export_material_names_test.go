package clitests12

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// texturedPartsGLB is a model of a triangle per name, each with a material of that name and a base colour map of its own. ExportGLB makes equal names unique.
func texturedPartsGLB(t *testing.T, names ...string) []byte {
	t.Helper()
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("model")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	parts := make([]scenemodel.Part, len(names))
	for i, name := range names {
		img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		for p := range 4 {
			img.SetNRGBA(p%2, p/2, color.NRGBA{R: uint8(40 * i), G: uint8(60 * p), B: 90, A: 255})
		}
		x := float32(2 * i)
		parts[i] = scenemodel.Part{
			MeshID: uint32(i + 1), MaterialID: uint32(i + 1),
			Material: scenemodel.Material{
				Name: name, BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5, IOR: 1.5,
				BaseColorTexture: &scenemodel.Texture{Name: name, Image: img},
			},
			Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{{X: x}, {X: x + 1}, {X: x, Y: 1}},
				Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
				UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
				Indices:   []uint32{0, 1, 2},
			},
		}
	}
	data, _, err := sceneexportglb.ExportGLB(&scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"model": node},
		Drawables: []*scenemodel.Drawable{{Object: "model", Node: node, Parts: parts}},
		Meshes:    len(parts), Materials: len(parts),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestExportKeepsMaterialNames exports a .glb to the formats whose writers name materials: each keeps its name, equal names are made unique, characters a format or a file name cannot hold are replaced, and no map overwrites another's file.
func TestExportKeepsMaterialNames(t *testing.T) {
	model := texturedPartsGLB(t, "barrel_wood", "old iron#2", "a/b", "a:b", "same_1", "same_2", "Barrel_Wood")
	model = bytes.ReplaceAll(model, []byte("same_2"), []byte("same_1"))
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	if err := os.WriteFile(in, model, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ext, file string
		want      []string
	}{
		{"obj", "out.mtl", []string{"newmtl barrel_wood\n", "newmtl old_iron_2\n", "newmtl a/b\n", "newmtl a:b\n", "newmtl same_1\n", "newmtl same_1_2\n"}},
		{"fbx", "out.fbx", []string{"barrel_wood\x00\x01Material", "old iron#2\x00\x01Material", "a/b\x00\x01Material", "a:b\x00\x01Material", "same_1\x00\x01Material", "same_1_2\x00\x01Material"}},
		{"dae", "out.dae", []string{`name="barrel_wood"`, `name="old iron#2"`, `name="a/b"`, `name="a:b"`, `name="same_1"`, `name="same_1_2"`}},
		{"usda", "out.usda", []string{`def Material "barrel_wood"`, `def Material "Barrel_Wood"`}},
	} {
		t.Run(tc.ext, func(t *testing.T) {
			dir := t.TempDir()
			if code, stdout, stderr := clitest1.RunCapture(t, "export", "-o", filepath.Join(dir, "out."+tc.ext), in); code != clicore.ExitOK {
				t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
			}
			data, err := os.ReadFile(filepath.Join(dir, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !bytes.Contains(data, []byte(w)) {
					t.Errorf("%s has no %q", tc.file, w)
				}
			}
			maps, err := filepath.Glob(filepath.Join(dir, "*.png"))
			if err != nil {
				t.Fatal(err)
			}
			images, files := map[string]bool{}, map[string]bool{}
			for _, m := range maps {
				b, err := os.ReadFile(m)
				if err != nil {
					t.Fatal(err)
				}
				images[string(b)] = true
				// macOS and Windows keep one file for names that differ in case alone.
				files[strings.ToLower(filepath.Base(m))] = true
				if !bytes.Contains(data, []byte(filepath.Base(m))) {
					t.Errorf("%s does not name %s", tc.file, filepath.Base(m))
				}
			}
			if len(images) != 7 || len(files) != 7 {
				t.Errorf("%d different maps in %d files, %v, want 7", len(images), len(files), maps)
			}
		})
	}
	t.Run("back from fbx", func(t *testing.T) {
		dir := t.TempDir()
		fbx, back := filepath.Join(dir, "out.fbx"), filepath.Join(dir, "back.glb")
		for _, args := range [][]string{{"export", "-o", fbx, in}, {"export", "-o", back, fbx}} {
			if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
				t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout, stderr)
			}
		}
		data, err := os.ReadFile(back)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(data, []byte(`"name":"barrel_wood"`)) {
			t.Error("barrel_wood lost its name on the way through .fbx")
		}
	})
}
