package clitests4

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeDecalTestCylinderGLB(t *testing.T, dir string) string {
	t.Helper()
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	const radius = 0.5
	const height = 1.2
	const segs = 32
	const rings = 6
	for iy := 0; iy <= rings; iy++ {
		v := float64(iy) / float64(rings)
		y := (v - 0.5) * height
		for ix := 0; ix <= segs; ix++ {
			u := float64(ix) / float64(segs)
			ang := u * 2 * math.Pi
			nx, nz := math.Cos(ang), math.Sin(ang)
			positions = append(positions, math3d.Vec3{X: float32(radius * nx), Y: float32(y), Z: float32(radius * nz)})
			normals = append(normals, math3d.Vec3{X: float32(nx), Y: 0, Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for iy := 0; iy < rings; iy++ {
		for ix := 0; ix < segs; ix++ {
			a := uint32(iy)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			indices = append(indices, a, c, b, b, c, d)
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("barrel")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"barrel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "barrel",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      "metal",
					BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
					Roughness: 0.5,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test cylinder GLB: %v", err)
	}
	path := filepath.Join(dir, "barrel.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeDecalTestStickerPNG(t *testing.T, dir string) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			dx, dy := float64(x)-7.5, float64(y)-7.5
			if dx*dx+dy*dy <= 36 {
				img.SetNRGBA(x, y, color.NRGBA{R: 230, G: 50, B: 50, A: 255})
			}
		}
	}
	path := filepath.Join(dir, "sticker.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDecalCLIMergedAndDecalOnly(t *testing.T) {
	dir := t.TempDir()
	targetPath := writeDecalTestCylinderGLB(t, dir)
	stickerPath := writeDecalTestStickerPNG(t, dir)
	mergedOut := filepath.Join(dir, "merged.glb")
	onlyOut := filepath.Join(dir, "only.glb")

	// 1. Default merged mode with texture + JSON report.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"decal", targetPath,
		"-o", mergedOut,
		"-pos", "0,0,1.5",
		"-size", "0.4,0.4",
		"-subdiv", "8",
		"-offset", "0.003",
		"-texture", stickerPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("decal merged failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK            bool                    `json:"ok"`
		Command       string                  `json:"command"`
		File          string                  `json:"file"`
		Bytes         int                     `json:"bytes"`
		DecalOnly     bool                    `json:"decalOnly"`
		HitVertices   int                     `json:"hitVertices"`
		TotalVertices int                     `json:"totalVertices"`
		Triangles     int                     `json:"triangles"`
		Coverage      float64                 `json:"coverage"`
		Bounds        sceneobject.DecalBounds `json:"bounds"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("parse decal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "decal" {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.HitVertices != 81 || doc.TotalVertices != 81 || doc.Triangles != 128 || doc.Coverage != 1 {
		t.Fatalf("unexpected decal counts: %+v", doc)
	}
	if doc.Bytes <= 0 || doc.Bounds.Max[2] <= 0.5 {
		t.Fatalf("unexpected output bytes/bounds: %+v", doc)
	}

	// Reload merged GLB and verify both barrel and decal parts exist.
	loaded, ds, err := climesh.LoadMeshInput(mergedOut)
	if err != nil {
		t.Fatalf("reload merged GLB: %v (ds=%v)", err, ds)
	}
	if len(loaded.Built.Drawables) < 2 {
		t.Fatalf("expected merged GLB to have >= 2 drawables, got %d", len(loaded.Built.Drawables))
	}

	// 2. Decal-only mode with -normal, -rot, -color.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"decal", targetPath,
		"-o", onlyOut,
		"-pos", "0,0,1.5",
		"-normal",
		"-rot", "30",
		"-size", "0.35",
		"-subdiv", "6",
		"-color", "#e63946cc",
		"-decal-only",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("decal-only failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	doc = struct {
		OK            bool                    `json:"ok"`
		Command       string                  `json:"command"`
		File          string                  `json:"file"`
		Bytes         int                     `json:"bytes"`
		DecalOnly     bool                    `json:"decalOnly"`
		HitVertices   int                     `json:"hitVertices"`
		TotalVertices int                     `json:"totalVertices"`
		Triangles     int                     `json:"triangles"`
		Coverage      float64                 `json:"coverage"`
		Bounds        sceneobject.DecalBounds `json:"bounds"`
	}{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("parse decal-only json: %v", err)
	}
	if !doc.OK || !doc.DecalOnly || doc.Triangles != 72 {
		t.Fatalf("unexpected decal-only result: %+v", doc)
	}
	loadedOnly, _, err := climesh.LoadMeshInput(onlyOut)
	if err != nil {
		t.Fatalf("reload decal-only GLB: %v", err)
	}
	if len(loadedOnly.Built.Drawables) != 1 {
		t.Fatalf("expected decal-only GLB to have 1 drawable, got %d", len(loadedOnly.Built.Drawables))
	}
}

func TestDecalCLIValidation(t *testing.T) {
	cases := [][]string{
		{"decal"},
		{"decal", "target.glb"},
		{"decal", "target.glb", "-o", "out.obj"},
		{"decal", "target.glb", "-o", "out.glb", "-pos", "1,2"},
		{"decal", "target.glb", "-o", "out.glb", "-dir", "0,0,0"},
		{"decal", "target.glb", "-o", "out.glb", "-size", "-1,1"},
		{"decal", "target.glb", "-o", "out.glb", "-subdiv", "0"},
		{"decal", "target.glb", "-o", "out.glb", "-color", "not-a-color"},
		{"decal", "target.glb", "-o", "out.glb", "-depth-layer", "17"},
		{"decal", "target.glb", "-o", "out.glb", "-max-angle", "-1"},
		{"decal", "target.glb", "-o", "out.glb", "-max-angle", "181"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: got exit %d, want %d (stderr=%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

// writeDecalTestPlaneGLB writes a 2 m square facing +Z at z = 0, a flat target a decal with -offset 0 lies exactly on.
func writeDecalTestPlaneGLB(t *testing.T, dir string) string {
	t.Helper()
	n := math3d.Vec3{Z: 1}
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Object: "wall",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: []math3d.Vec3{{X: -1, Y: -1}, {X: 1, Y: -1}, {X: 1, Y: 1}, {X: -1, Y: 1}},
					Normals:   []math3d.Vec3{n, n, n, n},
					UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
					Indices:   []uint32{0, 1, 2, 0, 2, 3},
				},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "plaster", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.8},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("wall")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built.Drawables[0].Node = node
	built.Layers = map[string]*scene3d.Node{"main": root}
	built.Objects = map[string]*scene3d.Node{"wall": node}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test plane GLB: %v", err)
	}
	path := filepath.Join(dir, "wall.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestDecalDepthLayerAndCoplanarCheck holds kiln decal -depth-layer to the material extra NSGo Game's glTF loader reads, and kiln check's coplanar-overlap warning to a decal left on its surface without a layer.
func TestDecalDepthLayerAndCoplanarCheck(t *testing.T) {
	dir := t.TempDir()
	target := writeDecalTestPlaneGLB(t, dir)
	decal := func(name string, extra ...string) string {
		t.Helper()
		out := filepath.Join(dir, name)
		args := append([]string{"decal", target, "-o", out, "-pos", "0,0,1", "-size", "0.5", "-subdiv", "2"}, extra...)
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d: %s", args, code, stderr.String())
		}
		return out
	}
	layerOf := func(path, material string) (float32, bool) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range doc.Materials {
			if m.Name == material {
				layer, err := m.DepthLayer()
				if err != nil {
					t.Fatalf("%s: material %q: %v", path, material, err)
				}
				return layer, len(m.Extras) > 0
			}
		}
		t.Fatalf("%s has no material %q", path, material)
		return 0, false
	}
	coplanar := func(path string) []diag.Diagnostic {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"check", path, "-json"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln check %s: exit %d: %s %s", path, code, stdout.String(), stderr.String())
		}
		var doc struct {
			Diagnostics []diag.Diagnostic `json:"diagnostics"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		var out []diag.Diagnostic
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeCoplanarOverlap {
				out = append(out, d)
			}
		}
		return out
	}

	lifted := decal("lifted.glb")
	if layer, extras := layerOf(lifted, "decal"); layer != 0 || extras {
		t.Errorf("default decal material: depthLayer %v, extras %v; want neither", layer, extras)
	}
	if ds := coplanar(lifted); len(ds) != 0 {
		t.Errorf("decal lifted by the default -offset: %v, want no coplanar-overlap", ds)
	}

	flat := decal("flat.glb", "-offset", "0")
	ds := coplanar(flat)
	if len(ds) != 1 || ds[0].Severity != diag.Warning || !strings.Contains(ds[0].Message, `material "plaster"`) || !strings.Contains(ds[0].Message, `material "decal"`) || !strings.Contains(ds[0].Message, "0.25 m2") {
		t.Fatalf("decal on its surface: %+v, want one coplanar-overlap warning between plaster and decal over 0.25 m2", ds)
	}

	layered := decal("layered.glb", "-offset", "0", "-depth-layer", "2")
	if layer, _ := layerOf(layered, "decal"); layer != 2 {
		t.Errorf("-depth-layer 2: NSGo Game reads depthLayer %v", layer)
	}
	if layer, extras := layerOf(layered, "plaster"); layer != 0 || extras {
		t.Errorf("-depth-layer tagged the target's material too: depthLayer %v, extras %v", layer, extras)
	}
	// NSGo Game's scene loader keeps the layer too, so kiln render and NSGo Game scenes draw the decal over the plaster by depth bias.
	sc, lds, _, err := clibakemaps.LoadBakeInput(layered)
	if err != nil || diag.HasErrors(lds) {
		t.Fatalf("load %s: %v %v", layered, err, lds)
	}
	built := map[string]float32{}
	for _, d := range sc.Built.Drawables {
		for pi := range d.Parts {
			built[d.Parts[pi].MaterialExportName()] = d.Parts[pi].Material.DepthLayer
		}
	}
	if built["decal"] != 2 || built["plaster"] != 0 {
		t.Errorf("-depth-layer 2: built materials have depth layers %v, want decal 2 and plaster 0", built)
	}
	if ds := coplanar(layered); len(ds) != 0 {
		t.Errorf("decal on its surface with -depth-layer 2: %v, want no coplanar-overlap", ds)
	}
}

// TestCheckCoplanarScene holds kiln check -coplanar to a scene's objects: two overlapping planes at one height z-fight, while a scene is not checked for it without the flag.
func TestCheckCoplanarScene(t *testing.T) {
	dir := t.TempDir()
	scene := filepath.Join(dir, "floor.scene.yaml")
	src := "version: 4\nname: Floor\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        \"y\": 2\n        posZ: 3\n        rotX: -0.5\n        camera:\n          fov: 40\n          current: true\n      - id: sun\n        \"y\": 3\n        rotX: -0.9\n        light:\n          kind: directional\n      - id: floor\n        scaleX: 2\n        scaleZ: 2\n        mesh: plane\n      - id: rug\n        x: 0.25\n        scaleX: 0.5\n        scaleZ: 0.5\n        mesh: plane\n"
	if err := os.WriteFile(scene, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	count := func(args ...string) int {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"check", scene, "-json"}, args...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln check %v: exit %d: %s %s", args, code, stdout.String(), stderr.String())
		}
		var doc struct {
			Diagnostics []diag.Diagnostic `json:"diagnostics"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, d := range doc.Diagnostics {
			if d.Code == diag.CodeCoplanarOverlap {
				if d.Object != "rug" || d.Line == 0 {
					t.Errorf("finding %+v: want it on the rug's line", d)
				}
				n++
			}
		}
		return n
	}
	if n := count(); n != 0 {
		t.Errorf("kiln check without -coplanar: %d coplanar-overlap findings, want 0", n)
	}
	if n := count("-coplanar"); n != 1 {
		t.Errorf("kiln check -coplanar: %d coplanar-overlap findings, want 1", n)
	}
}
