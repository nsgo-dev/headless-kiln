package cli

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeClothBakeTestGLB(t *testing.T, path string, withVColorPins bool) {
	t.Helper()
	nx, ny := 5, 5
	w, h := float32(1.2), float32(1.0)
	nVerts := (nx + 1) * (ny + 1)
	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	var vcolors []math3d.Vec4
	if withVColorPins {
		vcolors = make([]math3d.Vec4, 0, nVerts)
	}
	for iy := range ny + 1 {
		v := float32(iy) / float32(ny)
		for ix := range nx + 1 {
			u := float32(ix) / float32(nx)
			positions = append(positions, math3d.Vec3{X: u * w, Y: v * h, Z: 0})
			normals = append(normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
			uvs = append(uvs, math3d.Vec2{X: u, Y: v})
			if withVColorPins {
				if ix == 0 {
					vcolors = append(vcolors, math3d.Vec4{X: 0, Y: 0, Z: 0, W: 1})
				} else {
					vcolors = append(vcolors, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
				}
			}
		}
	}
	indices := make([]uint32, 0, nx*ny*6)
	stride := uint32(nx + 1)
	for iy := range ny {
		for ix := range nx {
			i0 := uint32(iy)*stride + uint32(ix)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			indices = append(indices, i0, i1, i3, i0, i3, i2)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("flag")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("AddChild: %v", err)
	}
	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	if vcolors != nil {
		mesh.LinearColors = vcolors
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"flag": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "flag",
			Parts: []scenemodel.Part{{
				Mesh:         mesh,
				MeshID:       1,
				MaterialID:   1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1}, Roughness: 0.7, DoubleSided: true},
				VertexColors: vcolors,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestClothBakeCLIMorphLoop(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "flag.glb")
	outPath := filepath.Join(dir, "flag_baked.glb")
	writeClothBakeTestGLB(t, inPath, false)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"clothbake",
		inPath,
		"-wind", "3.5,0,1.0",
		"-turbulence", "0.4",
		"-stiffness", "0.85",
		"-damping", "0.05",
		"-gravity", "-9.81",
		"-pin", "left",
		"-frames", "10",
		"-fps", "24",
		"-warmup", "6",
		"-loop",
		"-format", "morph",
		"-seed", "11",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("clothbake morph exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clothBakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Format != "morph" || doc.Stats == nil {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.Stats.MorphTargets != 10 || !doc.Stats.Loop || doc.Stats.LoopEndError > 1e-5 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read baked glb: %v", err)
	}
	loaded, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked glb: %v", err)
	}
	if len(loaded.Meshes) != 1 || len(loaded.Meshes[0].Primitives[0].Targets) != 10 {
		t.Fatalf("expected 10 morph targets in baked GLB")
	}
	if len(loaded.Animations) != 1 {
		t.Fatalf("expected 1 weights animation in baked GLB, got %d", len(loaded.Animations))
	}
}

func TestClothBakeCLIVATBundleAndVColorPin(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "banner.glb")
	outDir := filepath.Join(dir, "vat-out")
	writeClothBakeTestGLB(t, inPath, true)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"clothbake",
		inPath,
		"-wind", "2.5,0,0.8",
		"-frames", "8",
		"-fps", "24",
		"-warmup", "4",
		"-loop",
		"-format", "vat",
		"-out-dir", outDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("clothbake vat exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clothBakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Format != "vat" || doc.Stats == nil || doc.VAT == nil {
		t.Fatalf("unexpected vat result: %+v", doc)
	}
	if doc.Stats.Pin != "vcolor" || doc.Stats.PinnedParticles != 6 {
		t.Fatalf("expected auto vcolor pin with 6 pinned particles, got pin=%q pinned=%d", doc.Stats.Pin, doc.Stats.PinnedParticles)
	}

	// Verify vat_pos.png, vat_norm.png, clothbake.json, and base .glb exist and are valid.
	posBytes, err := os.ReadFile(filepath.Join(outDir, "vat_pos.png"))
	if err != nil {
		t.Fatalf("read vat_pos.png: %v", err)
	}
	posImg, err := png.Decode(bytes.NewReader(posBytes))
	if err != nil {
		t.Fatalf("decode vat_pos.png: %v", err)
	}
	if posImg.Bounds().Dx() != 36 || posImg.Bounds().Dy() != 8 {
		t.Fatalf("unexpected vat_pos.png dimensions: %v", posImg.Bounds())
	}

	normBytes, err := os.ReadFile(filepath.Join(outDir, "vat_norm.png"))
	if err != nil {
		t.Fatalf("read vat_norm.png: %v", err)
	}
	normImg, err := png.Decode(bytes.NewReader(normBytes))
	if err != nil {
		t.Fatalf("decode vat_norm.png: %v", err)
	}
	if normImg.Bounds().Dx() != 36 || normImg.Bounds().Dy() != 8 {
		t.Fatalf("unexpected vat_norm.png dimensions: %v", normImg.Bounds())
	}

	metaBytes, err := os.ReadFile(filepath.Join(outDir, "clothbake.json"))
	if err != nil {
		t.Fatalf("read clothbake.json: %v", err)
	}
	var meta authormorph.ClothBakeVATMetadata
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		t.Fatalf("decode clothbake.json: %v", err)
	}
	if meta.Frames != 8 || meta.FPS != 24 || meta.VertexCount != 36 || !meta.Loop {
		t.Fatalf("unexpected clothbake.json metadata: %+v", meta)
	}

	meshBytes, err := os.ReadFile(filepath.Join(outDir, meta.MeshFile))
	if err != nil {
		t.Fatalf("read base glb %s: %v", meta.MeshFile, err)
	}
	if len(meshBytes) == 0 {
		t.Fatalf("empty base glb")
	}
}

func TestClothBakeCLIUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"clothbake"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing input, got %d", code)
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"clothbake", "a.glb", "-format", "bad", "-o", "out.glb"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("expected ExitUsage for bad format, got %d", code)
	}
}
