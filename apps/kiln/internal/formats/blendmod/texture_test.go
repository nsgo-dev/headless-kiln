package blendmod

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestTexturedDeformMatchesBlender runs every object's modifiers of the texture fixture (testdata/gen/make_texture_fixtures.py), Displace modifiers sampling procedural and image textures through each coordinate mode and direction, and compares each vertex with where Blender 5.2 moves it, within 1e-4 of the mesh's bounding-box diagonal. Files the fixture names beside the .blend are read as the importer reads them, so its missing image samples as zero, and is the one reported through Modifier.Warn. The images in the other formats kiln decodes (imagefiles.py) are read through blend.DecodeImage, as materials read them.
func TestTexturedDeformMatchesBlender(t *testing.T) {
	const dir = "../blend/testdata/deform/"
	data, err := os.ReadFile(dir + "texture_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: func(p string) ([]byte, error) {
		rel, ok := strings.CutPrefix(p, "//")
		if !ok {
			return nil, fs.ErrNotExist
		}
		return os.ReadFile(dir + rel)
	}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "texture_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden deformGolden
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, o := range sc.Objects {
		if o.Mesh == nil || o.Type != "mesh" {
			continue
		}
		seen++
		t.Run(o.Name, func(t *testing.T) {
			var warned []string
			for i := range o.Modifiers {
				o.Modifiers[i].Warn = func(detail string) { warned = append(warned, detail) }
			}
			m, err := evaluate(o)
			if err != nil {
				t.Fatal(err)
			}
			checkPositions(t, o.Name, m.Positions, golden.Deformed[o.Name])
			if missing := o.Name == "DispImageMissing"; missing != (len(warned) == 1) || missing && !strings.Contains(warned[0], "Missing") {
				t.Errorf("warnings %q", warned)
			}
		})
	}
	if seen != len(golden.Deformed) || seen == 0 {
		t.Errorf("the fixture has %d mesh objects, its golden %d", seen, len(golden.Deformed))
	}
}

// TestModifierTextureReportsUnreadImages checks that a modifier texture whose image is a file kiln was given no way to read fails, naming the image, rather than sampling it as missing.
func TestModifierTextureReportsUnreadImages(t *testing.T) {
	data, err := os.ReadFile("../blend/testdata/deform/texture_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range sc.Objects {
		if o.Name != "DispImageMissing" {
			continue
		}
		_, err := evaluate(o)
		var unevaluated *unevaluated
		if err == nil || errors.As(err, &unevaluated) || !strings.Contains(err.Error(), "Missing") {
			t.Fatalf("got error %v, want one naming the image Missing", err)
		}
		return
	}
	t.Fatal("no DispImageMissing object")
}
