package kiln_test

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

const testMinimalSculptYAML = `version: 1
name: test_blob
resolution: 16
materials:
  - name: clay
    color: "#c87a58"
    roughness: 0.6
primitives:
  - shape: sphere
    pos: [0, 0.5, 0]
    radius: 0.45
    material: clay
`

const testMinimalCADYAML = `version: 1
name: test_block
units: m
parts:
  - name: body
    primitive: box
    size: [0.8, 0.4, 0.6]
`

const testMinimalSTL = `solid tri
  facet normal 0 0 1
    outer loop
      vertex 0 0 0
      vertex 1 0 0
      vertex 0 1 0
    endloop
  endfacet
  facet normal 0 0 -1
    outer loop
      vertex 0 0 0
      vertex 0 1 0
      vertex 1 0 0
    endloop
  endfacet
  facet normal 0 -1 0
    outer loop
      vertex 0 0 0
      vertex 0 0 1
      vertex 1 0 0
    endloop
  endfacet
  facet normal 1 1 1
    outer loop
      vertex 1 0 0
      vertex 0 0 1
      vertex 0 1 0
    endloop
  endfacet
endsolid tri
`

func writeMinimalGLTF(t *testing.T, path string) {
	t.Helper()
	// Single right triangle in XY plane, positions only (3 * 3 * 4 = 36 bytes).
	buf := make([]byte, 36)
	coords := []float32{
		0, 0, 0,
		1, 0, 0,
		0, 1, 0,
	}
	for i, v := range coords {
		binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
	}
	b64 := base64.StdEncoding.EncodeToString(buf)
	gltfJSON := fmt.Sprintf(`{
  "asset": { "version": "2.0" },
  "scene": 0,
  "scenes": [ { "nodes": [0] } ],
  "nodes": [ { "name": "tri", "mesh": 0 } ],
  "meshes": [ { "primitives": [ { "attributes": { "POSITION": 0 } } ] } ],
  "buffers": [ { "uri": "data:application/octet-stream;base64,%s", "byteLength": 36 } ],
  "bufferViews": [ { "buffer": 0, "byteOffset": 0, "byteLength": 36, "target": 34962 } ],
  "accessors": [ { "bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": [0, 0, 0], "max": [1, 1, 0] } ]
}`, b64)
	if err := os.WriteFile(path, []byte(gltfJSON), 0o644); err != nil {
		t.Fatalf("write gltf: %v", err)
	}
}

func writeMinimalGLB(t *testing.T, path string) {
	t.Helper()
	// Build a minimal scene and export it to GLB using NSGo Game's scenemodel encoder.
	sc, ds, err := kiln.LoadSceneBytes("cube.scene.yaml", []byte(testSphereSceneYAML), nil, kiln.SceneOptions{})
	if err != nil || kiln.HasErrors(ds) {
		t.Fatalf("LoadSceneBytes for glb fixture: err=%v ds=%v", err, ds)
	}
	glb, err := scenemodel.EncodeGLB(sc.Built(), scenemodel.GLBExportOptions{})
	if err != nil {
		t.Fatalf("EncodeGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
}

func TestDetectAssetKind(t *testing.T) {
	cases := []struct {
		path string
		want kiln.AssetKind
		ok   bool
	}{
		{"model.glb", kiln.AssetModel, true},
		{"MODEL.GLTF", kiln.AssetModel, true},
		{"mesh.obj", kiln.AssetModel, true},
		{"part.stl", kiln.AssetModel, true},
		{"hero.scene.yaml", kiln.AssetScene, true},
		{"hero.scene.yml", kiln.AssetScene, true},
		{"blob.sculpt.yaml", kiln.AssetSculpt, true},
		{"blob.sculpt.yml", kiln.AssetSculpt, true},
		{"bracket.cad.yaml", kiln.AssetCAD, true},
		{"bracket.cad.yml", kiln.AssetCAD, true},
		{"mech.assembly.yaml", kiln.AssetAssembly, true},
		{"mech.assembly.yml", kiln.AssetAssembly, true},
		{"clip.cutscene.yaml", "", false},
		{"notes.txt", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, ok := kiln.DetectAssetKind(tc.path)
		if got != tc.want || ok != tc.ok {
			t.Errorf("DetectAssetKind(%q) = (%q, %v), want (%q, %v)", tc.path, got, ok, tc.want, tc.ok)
		}
	}
}

func TestLoadAssetAllFormats(t *testing.T) {
	dir := t.TempDir()

	scenePath := filepath.Join(dir, "sphere.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(testSphereSceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	objPath := filepath.Join(dir, "cube.obj")
	if err := os.WriteFile(objPath, []byte(minimalCubeOBJ), 0o644); err != nil {
		t.Fatal(err)
	}

	stlPath := filepath.Join(dir, "tetra.stl")
	if err := os.WriteFile(stlPath, []byte(testMinimalSTL), 0o644); err != nil {
		t.Fatal(err)
	}

	gltfPath := filepath.Join(dir, "tri.gltf")
	writeMinimalGLTF(t, gltfPath)

	glbPath := filepath.Join(dir, "sphere.glb")
	writeMinimalGLB(t, glbPath)

	sculptPath := filepath.Join(dir, "blob.sculpt.yaml")
	if err := os.WriteFile(sculptPath, []byte(testMinimalSculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	cadPath := filepath.Join(dir, "block.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(testMinimalCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	asmPath := filepath.Join(dir, "hybrid.assembly.yaml")
	asmYAML := `version: 1
name: hybrid_test
materials:
  metal:
    preset: brushed-metal
    size: 64
parts:
  - id: organic
    sculpt: blob.sculpt.yaml
  - id: plate
    cad: block.cad.yaml
    pos: [0, 0.5, 0]
    material: metal
    texSize: 64
  - id: prop
    model: cube.obj
    pos: [1.5, 0, 0]
    scale: [0.2, 0.2, 0.2]
`
	if err := os.WriteFile(asmPath, []byte(asmYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		path string
		opts kiln.AssetOptions
	}{
		{"scene", scenePath, kiln.AssetOptions{}},
		{"glb", glbPath, kiln.AssetOptions{StudioLighting: true}},
		{"gltf", gltfPath, kiln.AssetOptions{StudioLighting: true}},
		{"obj", objPath, kiln.AssetOptions{NormalizeSize: 2.0, StudioLighting: true}},
		{"stl", stlPath, kiln.AssetOptions{Floor: true}},
		{"sculpt", sculptPath, kiln.AssetOptions{NormalizeSize: 1.5, StudioLighting: true}},
		{"cad", cadPath, kiln.AssetOptions{Floor: true, StudioLighting: true}},
		{"assembly", asmPath, kiln.AssetOptions{StudioLighting: true}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sc, ds, err := kiln.LoadAsset(tc.path, tc.opts)
			if err != nil {
				t.Fatalf("LoadAsset(%s) error: %v (diags=%v)", tc.name, err, ds)
			}
			if kiln.HasErrors(ds) {
				t.Fatalf("LoadAsset(%s) unexpected error diagnostics: %v", tc.name, ds)
			}
			if sc == nil {
				t.Fatalf("LoadAsset(%s) returned nil Scene", tc.name)
			}

			// Read-only accessors for external NSGo GPU viewports.
			built := sc.Built()
			if built == nil {
				t.Fatalf("LoadAsset(%s): Built() is nil", tc.name)
			}
			if len(built.Drawables) == 0 {
				t.Fatalf("LoadAsset(%s): Built().Drawables is empty", tc.name)
			}
			if sc.World() == nil {
				t.Fatalf("LoadAsset(%s): World() is nil", tc.name)
			}

			// Auto-framed active camera and valid bounds.
			bounds, ok, err := sc.Bounds("")
			if err != nil || !ok {
				t.Fatalf("LoadAsset(%s): Bounds failed: ok=%v err=%v", tc.name, ok, err)
			}
			if _, ok := sc.ActiveCamera(64.0 / 36.0); !ok {
				t.Fatalf("LoadAsset(%s): ActiveCamera returned false", tc.name)
			}

			// Check NormalizeSize + grounding when requested.
			if tc.opts.NormalizeSize > 0 {
				sz := bounds.Size()
				maxDim := math.Max(float64(sz.X), math.Max(float64(sz.Y), float64(sz.Z)))
				if math.Abs(maxDim-tc.opts.NormalizeSize) > 0.05 {
					t.Errorf("LoadAsset(%s): normalized maxDim = %v, want ~%v", tc.name, maxDim, tc.opts.NormalizeSize)
				}
				if !tc.opts.NoGround && math.Abs(float64(bounds.Min.Y)) > 0.05 {
					t.Errorf("LoadAsset(%s): grounded Min.Y = %v, want ~0", tc.name, bounds.Min.Y)
				}
			}

			// Verify the built scene renders cleanly through NewSession (which uses scenemodel.NewRenderer).
			sess, err := kiln.NewSession(sc, kiln.SessionOptions{Width: 32, Height: 24, MSAA: 1, Device: kiln.DeviceCPU})
			if err != nil {
				t.Fatalf("LoadAsset(%s): NewSession failed: %v", tc.name, err)
			}
			defer sess.Close()
			img, stats, err := sess.RenderActive()
			if err != nil {
				t.Fatalf("LoadAsset(%s): RenderActive failed: %v", tc.name, err)
			}
			if stats.Triangles == 0 {
				t.Errorf("LoadAsset(%s): RenderActive drew 0 triangles", tc.name)
			}
			if maxRGB, _ := imageBrightness(img); maxRGB == 0 {
				t.Errorf("LoadAsset(%s): rendered frame is completely black", tc.name)
			}
		})
	}
}

// TestLoadAssetSourceFormatsRenderLit verifies that *.cad.yaml, *.sculpt.yaml,
// and *.assembly.yaml assets loaded through LoadAsset render lit (not black)
// under every combination of StudioLighting (false/true) and Transparent
// (false/true), and share the same default environment as an imported .glb.
func TestLoadAssetSourceFormatsRenderLit(t *testing.T) {
	dir := t.TempDir()

	sculptPath := filepath.Join(dir, "blob.sculpt.yaml")
	if err := os.WriteFile(sculptPath, []byte(testMinimalSculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	cadPath := filepath.Join(dir, "block.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(testMinimalCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	objPath := filepath.Join(dir, "cube.obj")
	if err := os.WriteFile(objPath, []byte(minimalCubeOBJ), 0o644); err != nil {
		t.Fatal(err)
	}
	asmPath := filepath.Join(dir, "hybrid.assembly.yaml")
	asmYAML := `version: 1
name: hybrid_test
materials:
  metal:
    preset: brushed-metal
    size: 64
parts:
  - id: organic
    sculpt: blob.sculpt.yaml
  - id: plate
    cad: block.cad.yaml
    pos: [0, 0.5, 0]
    material: metal
    texSize: 64
  - id: prop
    model: cube.obj
    pos: [1.5, 0, 0]
    scale: [0.2, 0.2, 0.2]
`
	if err := os.WriteFile(asmPath, []byte(asmYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	glbPath := filepath.Join(dir, "ref.glb")
	writeMinimalGLB(t, glbPath)

	refScene, refDiags, err := kiln.LoadAsset(glbPath, kiln.AssetOptions{})
	if err != nil || kiln.HasErrors(refDiags) {
		t.Fatalf("LoadAsset(ref.glb): err=%v diags=%v", err, refDiags)
	}
	refEnv := refScene.Built().Environment

	sources := []struct {
		name string
		path string
	}{
		{"cad", cadPath},
		{"sculpt", sculptPath},
		{"assembly", asmPath},
	}

	const w, h = 64, 48

	for _, src := range sources {
		for _, studio := range []bool{false, true} {
			name := fmt.Sprintf("%s/studio=%v", src.name, studio)
			t.Run(name, func(t *testing.T) {
				sc, ds, err := kiln.LoadAsset(src.path, kiln.AssetOptions{StudioLighting: studio})
				if err != nil || kiln.HasErrors(ds) {
					t.Fatalf("LoadAsset: err=%v diags=%v", err, ds)
				}

				env := sc.Built().Environment
				if env.ToneMap != refEnv.ToneMap || env.SkyKind != refEnv.SkyKind || env.Ambient != refEnv.Ambient {
					t.Errorf("environment drifted from .glb default:\n got: ToneMap=%+v SkyKind=%q Ambient=%+v\nwant: ToneMap=%+v SkyKind=%q Ambient=%+v",
						env.ToneMap, env.SkyKind, env.Ambient, refEnv.ToneMap, refEnv.SkyKind, refEnv.Ambient)
				}

				// Render both transparent and opaque frames from the same camera so the
				// transparent alpha channel cleanly identifies silhouette vs background
				// pixels in the opaque frame as well.
				bounds, ok, err := sc.Bounds("")
				if err != nil || !ok {
					t.Fatalf("Bounds: ok=%v err=%v", ok, err)
				}
				cam := kiln.OrbitCamera(bounds, 35, 20, 0, 40, float32(w)/float32(h))

				sTrans, err := kiln.NewSession(sc, kiln.SessionOptions{
					Width:       w,
					Height:      h,
					MSAA:        1,
					Transparent: true,
					Device:      kiln.DeviceCPU,
				})
				if err != nil {
					t.Fatalf("NewSession(transparent): %v", err)
				}
				defer sTrans.Close()
				imgTrans, stT, err := sTrans.Render(cam)
				if err != nil {
					t.Fatalf("Render(transparent): %v", err)
				}
				if stT.Triangles == 0 {
					t.Fatalf("Render(transparent) drew 0 triangles")
				}

				sOpaque, err := kiln.NewSession(sc, kiln.SessionOptions{
					Width:       w,
					Height:      h,
					MSAA:        1,
					Transparent: false,
					Device:      kiln.DeviceCPU,
				})
				if err != nil {
					t.Fatalf("NewSession(opaque): %v", err)
				}
				defer sOpaque.Close()
				imgOpaque, stO, err := sOpaque.Render(cam)
				if err != nil {
					t.Fatalf("Render(opaque): %v", err)
				}
				if stO.Triangles == 0 {
					t.Fatalf("Render(opaque) drew 0 triangles")
				}

				// Corners of transparent render must be transparent black.
				for _, pt := range [][2]int{{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1}} {
					if got := imgTrans.RGBAAt(pt[0], pt[1]); got != (color.RGBA{0, 0, 0, 0}) {
						t.Errorf("transparent corner (%d,%d) = %v, want (0,0,0,0)", pt[0], pt[1], got)
					}
				}

				var (
					fgPixels         int
					bgPixels         int
					transMaxRGB      uint8
					opaqueFGMaxRGB   uint8
					opaqueBGMaxRGB   uint8
					transLumSum      float64
					opaqueFGLumSum   float64
					transMinLum      = 255.0
					transMaxLum      = 0.0
					opaqueAlphaZeros int
				)
				for y := range h {
					for x := range w {
						pt := imgTrans.RGBAAt(x, y)
						po := imgOpaque.RGBAAt(x, y)
						if po.A != 255 {
							opaqueAlphaZeros++
						}
						switch pt.A {
						case 255:
							fgPixels++
							tMax := max(pt.R, max(pt.G, pt.B))
							oMax := max(po.R, max(po.G, po.B))
							if tMax > transMaxRGB {
								transMaxRGB = tMax
							}
							if oMax > opaqueFGMaxRGB {
								opaqueFGMaxRGB = oMax
							}
							tLum := 0.2126*float64(pt.R) + 0.7152*float64(pt.G) + 0.0722*float64(pt.B)
							oLum := 0.2126*float64(po.R) + 0.7152*float64(po.G) + 0.0722*float64(po.B)
							transLumSum += tLum
							opaqueFGLumSum += oLum
							if tLum < transMinLum {
								transMinLum = tLum
							}
							if tLum > transMaxLum {
								transMaxLum = tLum
							}
						case 0:
							bgPixels++
							if bgMax := max(po.R, max(po.G, po.B)); bgMax > opaqueBGMaxRGB {
								opaqueBGMaxRGB = bgMax
							}
						}
					}
				}

				if fgPixels < 20 {
					t.Fatalf("expected visible foreground silhouette, got only %d opaque pixels", fgPixels)
				}
				if bgPixels < 20 {
					t.Fatalf("expected visible background pixels, got only %d", bgPixels)
				}
				if opaqueAlphaZeros != 0 {
					t.Errorf("opaque render had %d pixels with alpha != 255", opaqueAlphaZeros)
				}
				if transMaxRGB < 60 {
					t.Errorf("transparent foreground is dark/black: maxRGB=%d (want >= 60)", transMaxRGB)
				}
				if opaqueFGMaxRGB < 60 {
					t.Errorf("opaque foreground is dark/black: maxRGB=%d (want >= 60)", opaqueFGMaxRGB)
				}
				if mean := transLumSum / float64(fgPixels); mean < 25 {
					t.Errorf("transparent foreground mean luminance = %.1f, want >= 25", mean)
				}
				if mean := opaqueFGLumSum / float64(fgPixels); mean < 25 {
					t.Errorf("opaque foreground mean luminance = %.1f, want >= 25", mean)
				}
				if transMaxLum-transMinLum < 5 {
					t.Errorf("expected lit shading variation across foreground, got minLum=%.1f maxLum=%.1f", transMinLum, transMaxLum)
				}
				if opaqueBGMaxRGB < 20 {
					t.Errorf("opaque background sky is dark/black: maxRGB=%d (want >= 20)", opaqueBGMaxRGB)
				}
			})
		}
	}
}

func imageBrightness(img *image.RGBA) (maxRGB uint8, nonZero int) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			m := max(c.R, max(c.G, c.B))
			if m > 0 {
				nonZero++
			}
			if m > maxRGB {
				maxRGB = m
			}
		}
	}
	return maxRGB, nonZero
}

func TestLoadAssetErrorsAndDiagnostics(t *testing.T) {
	dir := t.TempDir()

	// 1. Unsupported extension.
	if _, _, err := kiln.LoadAsset(filepath.Join(dir, "readme.txt"), kiln.AssetOptions{}); err == nil {
		t.Errorf("expected error for unsupported extension")
	}

	// 2. Negative NormalizeSize.
	if _, _, err := kiln.LoadAsset(filepath.Join(dir, "x.obj"), kiln.AssetOptions{NormalizeSize: -1}); err == nil {
		t.Errorf("expected error for negative NormalizeSize")
	}

	// 3. Missing file.
	if _, _, err := kiln.LoadAsset(filepath.Join(dir, "missing.cad.yaml"), kiln.AssetOptions{}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected os.ErrNotExist for missing file, got %v", err)
	}

	// 4. Invalid scene YAML -> ErrNotBuilt + error diagnostics.
	badScene := filepath.Join(dir, "bad.scene.yaml")
	if err := os.WriteFile(badScene, []byte("version: 999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ds, err := kiln.LoadAsset(badScene, kiln.AssetOptions{}); !errors.Is(err, kiln.ErrNotBuilt) || !kiln.HasErrors(ds) {
		t.Errorf("bad scene: err=%v ds=%v, want ErrNotBuilt + error diagnostics", err, ds)
	}

	// 5. Invalid sculpt YAML -> ErrNotBuilt + error diagnostics.
	badSculpt := filepath.Join(dir, "bad.sculpt.yaml")
	if err := os.WriteFile(badSculpt, []byte("version: 99\nprimitives: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ds, err := kiln.LoadAsset(badSculpt, kiln.AssetOptions{}); !errors.Is(err, kiln.ErrNotBuilt) || !kiln.HasErrors(ds) {
		t.Errorf("bad sculpt: err=%v ds=%v, want ErrNotBuilt + error diagnostics", err, ds)
	}

	// 6. Invalid CAD YAML -> ErrNotBuilt + error diagnostics.
	badCAD := filepath.Join(dir, "bad.cad.yaml")
	if err := os.WriteFile(badCAD, []byte("version: 99\nparts: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ds, err := kiln.LoadAsset(badCAD, kiln.AssetOptions{}); !errors.Is(err, kiln.ErrNotBuilt) || !kiln.HasErrors(ds) {
		t.Errorf("bad cad: err=%v ds=%v, want ErrNotBuilt + error diagnostics", err, ds)
	}

	// 7. Invalid assembly YAML -> ErrNotBuilt + error diagnostics.
	badAsm := filepath.Join(dir, "bad.assembly.yaml")
	if err := os.WriteFile(badAsm, []byte("version: 99\nparts: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ds, err := kiln.LoadAsset(badAsm, kiln.AssetOptions{}); !errors.Is(err, kiln.ErrNotBuilt) || !kiln.HasErrors(ds) {
		t.Errorf("bad assembly: err=%v ds=%v, want ErrNotBuilt + error diagnostics", err, ds)
	}

	// 8. Nil *Scene accessors return nil safely.
	var nilScene *kiln.Scene
	if nilScene.Built() != nil || nilScene.World() != nil {
		t.Errorf("expected nil Built() and World() on nil *Scene")
	}
}
