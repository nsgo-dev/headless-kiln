package clitests13

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

// writeSphereGLB writes a UV sphere of radius 1 drawn with the one glTF material mat.
func writeSphereGLB(t *testing.T, path string, mat map[string]any, extensions []string) {
	t.Helper()
	const rings, segs = 16, 32
	var pos, nrm []float32
	var idx []uint16
	for r := 0; r <= rings; r++ {
		phi := math.Pi * float64(r) / rings
		for s := 0; s <= segs; s++ {
			th := 2 * math.Pi * float64(s) / segs
			v := [3]float32{float32(math.Sin(phi) * math.Cos(th)), float32(math.Cos(phi)), float32(math.Sin(phi) * math.Sin(th))}
			pos, nrm = append(pos, v[:]...), append(nrm, v[:]...)
		}
	}
	for r := range rings {
		for s := range segs {
			a, b := uint16(r*(segs+1)+s), uint16((r+1)*(segs+1)+s)
			idx = append(idx, a, a+1, b, a+1, b+1, b)
		}
	}
	var bin bytes.Buffer
	for _, part := range []any{pos, nrm, idx} {
		if err := binary.Write(&bin, binary.LittleEndian, part); err != nil {
			t.Fatal(err)
		}
	}
	n := len(pos) / 3
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "sphere", "mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "NORMAL": 1}, "indices": 2, "material": 0}}}},
		"materials":   []any{mat},
		"buffers":     []any{map[string]any{"byteLength": bin.Len()}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": n * 12}, map[string]any{"buffer": 0, "byteOffset": n * 12, "byteLength": n * 12}, map[string]any{"buffer": 0, "byteOffset": n * 24, "byteLength": len(idx) * 2}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": n, "type": "VEC3", "min": []float32{-1, -1, -1}, "max": []float32{1, 1, 1}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": n, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5123, "count": len(idx), "type": "SCALAR"},
		},
	}
	if len(extensions) > 0 {
		doc["extensionsUsed"] = extensions
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	var glb bytes.Buffer
	le := func(v int) { _ = binary.Write(&glb, binary.LittleEndian, uint32(v)) }
	glb.WriteString("glTF")
	le(2)
	le(12 + 8 + len(jb) + 8 + bin.Len())
	le(len(jb))
	glb.WriteString("JSON")
	glb.Write(jb)
	le(bin.Len())
	glb.Write([]byte{'B', 'I', 'N', 0})
	glb.Write(bin.Bytes())
	if err := os.WriteFile(path, glb.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// sphereScene is a scene placing sphere.glb lit by a key light, drawn with material when it is not empty, or shrunk to a speck when ball is false.
func sphereScene(ball bool, material string) string {
	s := `version: 4
name: sphere
environment:
  ambientIntensity: 0.3
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3.2
        camera: {fov: 40, current: true}
      - id: key
        rotX: -0.6
        rotY: 0.7
        light: {kind: directional, intensity: 2.5}
`
	s += "      - id: ball\n        model: sphere.glb\n"
	if !ball {
		s += "        scaleX: 0.05\n        scaleY: 0.05\n        scaleZ: 0.05\n"
	}
	if material != "" {
		s += "        material: " + material + "\n"
	}
	return s
}

func renderSpherePNG(t *testing.T, scene, out string) *image.NRGBA {
	t.Helper()
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-size", "64x36", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s", scene, code, stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n := image.NewNRGBA(img.Bounds())
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			n.Set(x, y, img.At(x, y))
		}
	}
	return n
}

// TestMaterialExportNSGoRendersAsModel exports a sphere's glTF material with material -export nsgo and renders the sphere twice through NSGo Game's renderer: with its own material, as Kiln draws it, and with the written material file naming the scene object's material. The two must match but for the 8-bit sRGB colours of the file.
func TestMaterialExportNSGoRendersAsModel(t *testing.T) {
	for _, c := range []struct {
		name string
		mat  map[string]any
		ext  []string
	}{
		{"toon", map[string]any{"name": "ink", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.8, 0.3, 0.2, 1}, "metallicFactor": 0}, "extras": map[string]any{"kilnToon": map[string]any{
			"toon":    map[string]any{"bands": 3, "threshold": 0.15, "shadowColor": "#605080", "smoothness": 0.04, "rim": 0.3, "specular": "#fff0d0", "specularSize": 0.2},
			"outline": map[string]any{"color": "#202030", "width": 2},
		}}}, nil},
		{"pbr", map[string]any{"name": "lamp", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.3, 0.5, 0.7, 1}, "metallicFactor": 0.4, "roughnessFactor": 0.35}, "emissiveFactor": []float64{0.4, 0.1, 0}, "extensions": map[string]any{"KHR_materials_emissive_strength": map[string]any{"emissiveStrength": 2}, "KHR_materials_clearcoat": map[string]any{"clearcoatFactor": 0.5, "clearcoatRoughnessFactor": 0.2}}}, []string{"KHR_materials_emissive_strength", "KHR_materials_clearcoat"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			writeSphereGLB(t, filepath.Join(dir, "sphere.glb"), c.mat, c.ext)
			if code, stdout, stderr := clitest1.RunCapture(t, "material", "-export", "nsgo", "-out-dir", dir, "-json", filepath.Join(dir, "sphere.glb")); code != clicore.ExitOK {
				t.Fatalf("material -export nsgo: exit %d\n%s\n%s", code, stdout, stderr)
			}
			file := "nsgo/" + c.mat["name"].(string) + ".material.yaml"
			if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(file))); err != nil {
				t.Fatal(err)
			}
			var imgs [3]*image.NRGBA
			for i, sc := range []struct {
				name, material string
				ball           bool
			}{{"empty", "", false}, {"model", "", true}, {"file", file, true}} {
				p := filepath.Join(dir, sc.name+".scene.yaml")
				if err := os.WriteFile(p, []byte(sphereScene(sc.ball, sc.material)), 0o644); err != nil {
					t.Fatal(err)
				}
				imgs[i] = renderSpherePNG(t, p, filepath.Join(dir, sc.name+".png"))
			}
			diff := func(a, b *image.NRGBA, i int) int {
				d := 0
				for ch := range 3 {
					d = max(d, int(math.Abs(float64(a.Pix[i+ch])-float64(b.Pix[i+ch]))))
				}
				return d
			}
			empty, model, got := imgs[0], imgs[1], imgs[2]
			covered, off, worst := 0, 0, 0
			for i := 0; i < len(model.Pix); i += 4 {
				if diff(empty, model, i) > 6 {
					covered++
				}
				d := diff(model, got, i)
				worst = max(worst, d)
				if d > 6 {
					off++
				}
			}
			t.Logf("the sphere covers %d pixels; %d differ by more than 6, the worst by %d", covered, off, worst)
			if covered < 200 {
				t.Fatalf("the sphere covers %d pixels; the scene does not frame it", covered)
			}
			if off > len(model.Pix)/4/100 {
				t.Errorf("%d of %d pixels differ by more than 6 (worst %d) between the model's own material and %s", off, len(model.Pix)/4, worst, file)
			}
		})
	}
}
