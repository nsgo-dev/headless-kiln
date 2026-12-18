package cli

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeUSDScene writes a scene with one box and a cutscene that raises it over a second, and returns their paths.
func writeUSDScene(t *testing.T) (scenePath, cutPath string) {
	t.Helper()
	dir := t.TempDir()
	scenePath = filepath.Join(dir, "lift.scene.yaml")
	writeFile(t, scenePath, `version: 4
name: Lift
layers:
  - name: main
    objects:
      - id: box
        "y": 1
        csg: {shape: box, size: [0.5, 0.5, 0.5]}
`)
	writeFile(t, filepath.Join(dir, "rise.animation.yaml"), `type: animation
version: 1
length: 1
tracks:
  - property: "y"
    keys: [{time: 0, value: 1}, {time: 1, value: 2}]
`)
	cutPath = filepath.Join(dir, "lift.cutscene.yaml")
	writeFile(t, cutPath, `version: 2
kind: timeline
scene: lift.scene.yaml
length: 1s
tracks:
  - id: rise
    kind: animation
    target: box
    clips:
      - {start: 0s, duration: 1s, animation: rise.animation.yaml}
`)
	return scenePath, cutPath
}

func TestExportUSD(t *testing.T) {
	scenePath, cutPath := writeUSDScene(t)
	dir := filepath.Dir(scenePath)

	usda := filepath.Join(dir, "lift.usda")
	code, stdout, stderr := runCapture(t, "export", scenePath, "-anim", cutPath, "-fps", "10", "-o", usda, "-json")
	if code != ExitOK {
		t.Fatalf("export .usda: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc exportResult
	decodeOne(t, stdout, &doc)
	if doc.Format != "usda" || doc.Animations != 1 || doc.FPS != 10 || doc.Triangles == 0 {
		t.Fatalf("export .usda: %+v", doc)
	}
	data, err := os.ReadFile(usda)
	if err != nil {
		t.Fatal(err)
	}
	layer := string(data)
	for _, want := range []string{"#usda 1.0", `defaultPrim = "lift"`, "endTimeCode = 10", `def Xform "box"`, "float3 xformOp:translate.timeSamples = {", "10: (0, 2, 0),", `def Mesh "Mesh"`} {
		if !strings.Contains(layer, want) {
			t.Fatalf("lift.usda lacks %q:\n%s", want, layer)
		}
	}

	usdz := filepath.Join(dir, "lift.usdz")
	if code, stdout, stderr := runCapture(t, "export", scenePath, "-o", usdz, "-json"); code != ExitOK {
		t.Fatalf("export .usdz: exit %d\n%s\n%s", code, stdout, stderr)
	}
	zr, err := zip.OpenReader(usdz)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) == 0 || zr.File[0].Name != "lift.usda" || zr.File[0].Method != zip.Store {
		t.Fatalf("lift.usdz entries %v, want the stored layer lift.usda first", zr.File)
	}

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"unknown extension", []string{"-o", filepath.Join(dir, "lift.dae")}, "must end with .glb, .obj, .stl, .3mf, .step, .fbx, .usda, .usdz, .abc or .map"},
		{"unit", []string{"-o", usda, "-unit", "mm"}, "-unit does not apply to .usda"},
		{"clip on obj", []string{"-o", filepath.Join(dir, "lift.obj"), "-clip", "rise"}, "-clip applies only to .usda, .usdz and .abc"},
		{"missing clip", []string{"-o", usda, "-anim", cutPath, "-clip", "nope"}, `-clip "nope" names no clip; the clips are lift`},
	} {
		code, _, stderr := runCapture(t, append([]string{"export", scenePath}, tc.args...)...)
		if code != ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Fatalf("%s: exit %d, stderr %q, want a usage error with %q", tc.name, code, stderr, tc.want)
		}
	}
}

func TestExportUSDMaterialX(t *testing.T) {
	scenePath, _ := writeUSDScene(t)
	dir := filepath.Dir(scenePath)
	layer := func(name string, args ...string) string {
		t.Helper()
		out := filepath.Join(dir, name)
		if code, stdout, stderr := runCapture(t, append([]string{"export", scenePath, "-o", out}, args...)...); code != ExitOK {
			t.Fatalf("export %v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	def := layer("default.usda")
	if preview := layer("preview.usda", "-usd-material", "preview"); preview != def {
		t.Fatal("-usd-material preview changed the default layer")
	}
	if !strings.Contains(def, "token outputs:surface.connect") || strings.Contains(def, "mtlx") {
		t.Fatalf("default layer binds more than the preview surface:\n%s", def)
	}

	for _, tc := range []struct {
		name          string
		args          []string
		preview       bool
		shader, nodef string
	}{
		{"materialx.usda", []string{"-usd-material", "materialx"}, false, "ND_open_pbr_surface_surfaceshader", "ND_UsdPreviewSurface"},
		{"both.usda", []string{"-usd-material", "both", "-mtlx-shader", "standard_surface"}, true, "ND_standard_surface_surfaceshader", "ND_open_pbr_surface_surfaceshader"},
	} {
		got := layer(tc.name, tc.args...)
		if !strings.Contains(got, "token outputs:mtlx:surface.connect") || !strings.Contains(got, tc.shader) || strings.Contains(got, tc.nodef) {
			t.Errorf("%s: want a %s network on outputs:mtlx:surface and no %s:\n%s", tc.name, tc.shader, tc.nodef, got)
		}
		if strings.Contains(got, "token outputs:surface.connect") != tc.preview {
			t.Errorf("%s: preview surface bound = %v, want %v", tc.name, !tc.preview, tc.preview)
		}
	}

	usdz := filepath.Join(dir, "both.usdz")
	if code, stdout, stderr := runCapture(t, "export", scenePath, "-o", usdz, "-usd-material", "both"); code != ExitOK {
		t.Fatalf("export .usdz -usd-material both: exit %d\n%s\n%s", code, stdout, stderr)
	}

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"glb", []string{"-o", filepath.Join(dir, "lift.glb"), "-usd-material", "materialx"}, "-usd-material and -mtlx-shader apply only to .usda and .usdz"},
		{"fbx shader", []string{"-o", filepath.Join(dir, "lift.fbx"), "-mtlx-shader", "openpbr"}, "-usd-material and -mtlx-shader apply only to .usda and .usdz"},
		{"unknown mode", []string{"-o", filepath.Join(dir, "x.usda"), "-usd-material", "mdl"}, "-usd-material must be preview, materialx, both"},
		{"unknown shader", []string{"-o", filepath.Join(dir, "x.usda"), "-usd-material", "both", "-mtlx-shader", "gltf_pbr"}, "-mtlx-shader must be openpbr or standard_surface"},
		{"shader without network", []string{"-o", filepath.Join(dir, "x.usda"), "-mtlx-shader", "standard_surface"}, "-mtlx-shader needs -usd-material materialx or both"},
	} {
		code, _, stderr := runCapture(t, append([]string{"export", scenePath}, tc.args...)...)
		if code != ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: exit %d, stderr %q, want a usage error with %q", tc.name, code, stderr, tc.want)
		}
	}
}
