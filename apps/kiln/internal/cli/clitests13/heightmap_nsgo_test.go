package clitests13

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// heightBricks draws 64x64 texels of bricks, 32 by 16 with every other row offset by half a brick, in 3-texel mortar joints: brick in the base colour image and white in the height image, mortar in light grey and black.
func heightBricks(t *testing.T, dir string) (base, height string) {
	t.Helper()
	col, hgt := image.NewNRGBA(image.Rect(0, 0, 64, 64)), image.NewGray(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			bx := (x + (y/16%2)*16) % 32
			mortar := y%16 < 3 || bx < 3
			c, h := color.NRGBA{170, 70, 50, 255}, uint8(255)
			if mortar {
				c, h = color.NRGBA{215, 210, 200, 255}, 0
			}
			col.SetNRGBA(x, y, c)
			hgt.Pix[y*hgt.Stride+x] = h
		}
	}
	base, height = filepath.Join(dir, "bricks.png"), filepath.Join(dir, "bricks_height.png")
	for _, f := range []struct {
		path string
		img  image.Image
	}{{base, col}, {height, hgt}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, f.img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return base, height
}

// writeWallGLB writes wall.glb: a wall 4 m wide and 2 m high in the XY plane facing +Z, its UVs repeating bricks.png once a metre.
func writeWallGLB(t *testing.T, path string) {
	t.Helper()
	var bin bytes.Buffer
	for _, part := range []any{
		[]float32{-2, -1, 0, 2, -1, 0, 2, 1, 0, -2, 1, 0},
		[]float32{0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1},
		[]float32{0, 2, 4, 2, 4, 0, 0, 0},
		[]uint16{0, 1, 2, 0, 2, 3},
	} {
		if err := binary.Write(&bin, binary.LittleEndian, part); err != nil {
			t.Fatal(err)
		}
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "wall", "mesh": 0}},
		"meshes":      []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}, "indices": 3, "material": 0}}}},
		"materials":   []any{map[string]any{"name": "wall", "pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}, "metallicFactor": 0, "roughnessFactor": 0.8}}},
		"images":      []any{map[string]any{"uri": "bricks.png"}},
		"textures":    []any{map[string]any{"source": 0}},
		"buffers":     []any{map[string]any{"byteLength": bin.Len()}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 48}, map[string]any{"buffer": 0, "byteOffset": 48, "byteLength": 48}, map[string]any{"buffer": 0, "byteOffset": 96, "byteLength": 32}, map[string]any{"buffer": 0, "byteOffset": 128, "byteLength": 12}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 4, "type": "VEC3", "min": []float32{-2, -1, 0}, "max": []float32{2, 1, 0}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 4, "type": "VEC3"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 4, "type": "VEC2"},
			map[string]any{"bufferView": 3, "componentType": 5123, "count": 6, "type": "SCALAR"},
		},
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

// wallScene places wall.glb drawn with material, seen from 77° off its normal so the relief shows.
func wallScene(material string) string {
	return `version: 4
name: wall
environment:
  ambientIntensity: 0.35
layers:
  - name: main
    objects:
      - id: cam
        x: 1.6
        posZ: 0.6
        rotY: 1.36
        camera: {fov: 40, current: true}
      - id: key
        rotX: -0.5
        rotY: -0.4
        light: {kind: directional, intensity: 2.5}
      - id: wall
        model: wall.glb
        material: ` + material + "\n"
}

// TestMaterialExportNSGoHeightMap exports a brick wall's material with material -export nsgo -height-map and renders the wall through NSGo Game at a grazing angle: with the written heightMap, 8 cm deep on a wall whose texture repeats every metre, the parallax march shifts the bricks against the same material without it.
func TestMaterialExportNSGoHeightMap(t *testing.T) {
	dir := t.TempDir()
	_, height := heightBricks(t, dir)
	writeWallGLB(t, filepath.Join(dir, "wall.glb"))
	if code, stdout, stderr := clitest1.RunCapture(t, "material", "-export", "nsgo", "-height-map", "wall="+height, "-height-depth", "0.08", "-out-dir", dir, "-json", filepath.Join(dir, "wall.glb")); code != clicore.ExitOK {
		t.Fatalf("material -export nsgo -height-map: exit %d\n%s\n%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(filepath.Join(dir, "nsgo", "wall.material.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rm, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	h := rm.HeightMap
	if h == nil || h.Texture != "textures/height_bricks_height.png" || h.Scale == nil || math.Abs(float64(*h.Scale)-0.08) > 1e-6 || h.MinLayers != resource.DefaultHeightMinLayers || h.MaxLayers != resource.DefaultHeightMaxLayers {
		t.Fatalf("heightMap %+v, want textures/height_bricks_height.png at 0.08 repeats over %d..%d layers\n%s", h, resource.DefaultHeightMinLayers, resource.DefaultHeightMaxLayers, data)
	}
	rm.HeightMap = nil
	flat, err := resource.Encode(rm)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nsgo", "flat.material.yaml"), flat, 0o644); err != nil {
		t.Fatal(err)
	}
	var imgs [2]*image.NRGBA
	for i, name := range []string{"wall", "flat"} {
		p := filepath.Join(dir, name+".scene.yaml")
		if err := os.WriteFile(p, []byte(wallScene("nsgo/"+name+".material.yaml")), 0o644); err != nil {
			t.Fatal(err)
		}
		imgs[i] = renderSpherePNG(t, p, filepath.Join(dir, name+".png"))
	}
	relief, plain := imgs[0], imgs[1]
	bg := plain.Pix[:3]
	covered, shifted := 0, 0
	for o := 0; o < len(plain.Pix); o += 4 {
		if math.Abs(float64(plain.Pix[o])-float64(bg[0]))+math.Abs(float64(plain.Pix[o+1])-float64(bg[1]))+math.Abs(float64(plain.Pix[o+2])-float64(bg[2])) > 12 {
			covered++
		}
		for k := range 3 {
			if math.Abs(float64(relief.Pix[o+k])-float64(plain.Pix[o+k])) > 24 {
				shifted++
				break
			}
		}
	}
	t.Logf("the wall covers %d pixels; the height map changes %d by more than 24", covered, shifted)
	if covered < 64*36/3 {
		t.Fatalf("the wall covers %d pixels; the scene does not frame it", covered)
	}
	if shifted < covered/20 {
		t.Errorf("the height map changes %d of the wall's %d pixels by more than 24; the parallax does not shift the bricks", shifted, covered)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "heightmap-nsgo.png"), relief, clitest1.PixelTolerance)
}

// TestMaterialExportHeightMapUsage checks that -height-map and -height-depth are refused where they do nothing.
func TestMaterialExportHeightMapUsage(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "wall.glb")
	writeWallGLB(t, model)
	for _, c := range [][]string{
		{"-export", "godot", "-height-map", "wall=h.png"},
		{"-export", "nsgo", "-height-depth", "0.05"},
		{"-export", "nsgo", "-height-map", "wall=h.png", "-height-depth", "0"},
		{"-export", "nsgo", "-height-map", "wall"},
		{"-height-map", "wall=h.png"},
	} {
		args := append(append([]string{"material"}, c...), "-out-dir", dir, model)
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("material %v: exit %d, want the usage error %d", c, code, clicore.ExitUsage)
		}
	}
}
