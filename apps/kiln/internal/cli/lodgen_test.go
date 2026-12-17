package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

func makeCLILODSphereMesh(rings, segs int, radius float32) render3d.Mesh {
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			nx := float32(sinPhi * math.Cos(theta))
			ny := float32(cosPhi)
			nz := float32(sinPhi * math.Sin(theta))
			pos = append(pos, math3d.Vec3{X: nx * radius, Y: ny * radius, Z: nz * radius})
			nrm = append(nrm, math3d.Vec3{X: nx, Y: ny, Z: nz})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := segs + 1
	var idx []uint32
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := uint32(r*stride + s)
			b := uint32((r+1)*stride + s)
			c := uint32((r+1)*stride + s + 1)
			d := uint32(r*stride + s + 1)
			if r > 0 {
				idx = append(idx, a, b, d)
			}
			if r < rings-1 {
				idx = append(idx, b, c, d)
			}
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func TestLODGenCLIOutDirAndManifest(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero_orb.glb")
	outDir := filepath.Join(dir, "lods")

	writeTransformedTestGLB(t, inPath, "orb", makeCLILODSphereMesh(16, 24, 1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"lodgen", inPath, "-out-dir", outDir, "-preset", "hero", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln lodgen exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc lodgenResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "lodgen" || doc.Preset != "hero" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if len(doc.Levels) != 4 {
		t.Fatalf("expected 4 levels for hero preset, got %d", len(doc.Levels))
	}

	// Verify manifest file and per-level GLB files.
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "lods.json"))
	if err != nil {
		t.Fatalf("read lods.json: %v", err)
	}
	var manifest lodgenManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("unmarshal lods.json: %v", err)
	}
	if len(manifest.Levels) != 4 {
		t.Fatalf("manifest levels = %d, want 4", len(manifest.Levels))
	}

	wantFiles := []string{"hero_orb_LOD0.glb", "hero_orb_LOD1.glb", "hero_orb_LOD2.glb", "hero_orb_LOD3.glb"}
	for i, lv := range manifest.Levels {
		if lv.File != wantFiles[i] {
			t.Fatalf("manifest level %d file = %q, want %q", i, lv.File, wantFiles[i])
		}
		if _, err := os.Stat(filepath.Join(outDir, lv.File)); err != nil {
			t.Fatalf("missing exported file %s: %v", lv.File, err)
		}
		if i > 0 {
			prev := manifest.Levels[i-1]
			if lv.Triangles >= prev.Triangles {
				t.Fatalf("LOD%d tris (%d) >= LOD%d tris (%d)", i, lv.Triangles, i-1, prev.Triangles)
			}
			if lv.ScreenSize <= 0 || lv.ScreenSize >= prev.ScreenSize {
				t.Fatalf("LOD%d screenSize (%g) not strictly < LOD%d (%g)", i, lv.ScreenSize, i-1, prev.ScreenSize)
			}
			if lv.MaxError <= 0 || lv.MeanError <= 0 {
				t.Fatalf("LOD%d expected positive error, got max=%g mean=%g", i, lv.MaxError, lv.MeanError)
			}
		}
	}
}

func TestLODGenCLICombinedGLBAndCustomRatios(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "barrel.glb")
	combinedPath := filepath.Join(dir, "barrel_lods.glb")

	writeTransformedTestGLB(t, inPath, "barrel", makeCLILODSphereMesh(14, 20, 0.75), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := Run([]string{"lodgen", inPath, "-o", combinedPath, "-ratios", "1.0,0.5,0.2", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln lodgen -o exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc lodgenResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.CombinedFile != combinedPath || doc.CombinedBytes == 0 {
		t.Fatalf("unexpected combined result: %+v", doc)
	}
	if len(doc.Levels) != 3 {
		t.Fatalf("expected 3 levels, got %d", len(doc.Levels))
	}

	raw, err := os.ReadFile(combinedPath)
	if err != nil {
		t.Fatalf("read combined glb: %v", err)
	}
	gdoc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	found := map[string]bool{}
	for _, n := range gdoc.Nodes {
		found[n.Name] = true
	}
	for _, want := range []string{"barrel_LOD0", "barrel_LOD1", "barrel_LOD2"} {
		if !found[want] {
			t.Fatalf("combined GLB missing node %q; got %v", want, found)
		}
	}
}

func TestLODGenCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	writeTransformedTestGLB(t, inPath, "box", makeCLILODSphereMesh(8, 12, 0.5), math3d.TransformIdentity())

	cases := [][]string{
		{"lodgen", "-json"},
		{"lodgen", inPath, "-preset", "ultra", "-json"},
		{"lodgen", inPath, "-ratios", "0.5,0.8", "-json"},
		{"lodgen", inPath, "-o", filepath.Join(dir, "bad.obj"), "-json"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
		var env result
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Fatalf("args %v: invalid json error envelope: %v\n%s", args, err, stdout.String())
		}
		if env.OK || env.Command != "lodgen" || env.Error == "" {
			t.Fatalf("args %v: unexpected envelope %+v", args, env)
		}
	}
}

// TestLODGenCLIFarLOD appends a cross billboard card as the far level and checks that the chain gains one level of a few quads with a textured alpha-cutout material, its threshold is recorded, kiln glbopt keeps it, a second run writes the same bytes, and the decimated levels are what a run without -far-lod writes.
func TestLODGenCLIFarLOD(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "orb.glb")
	writeTransformedTestGLB(t, inPath, "orb", makeCLILODSphereMesh(14, 20, 0.75), math3d.TransformIdentity())

	run := func(name string, extra ...string) (lodgenResult, string, string) {
		t.Helper()
		combined := filepath.Join(dir, name, "orb_lods.glb")
		outDir := filepath.Join(dir, name, "lods")
		args := append([]string{"lodgen", inPath, "-ratios", "1.0,0.5,0.2", "-o", combined, "-out-dir", outDir, "-json"}, extra...)
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		var doc lodgenResult
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout)
		}
		return doc, combined, outDir
	}
	far := []string{"-far-lod", "cross", "-far-screen", "0.015", "-far-size", "64"}
	doc, combined, outDir := run("far", far...)

	if len(doc.Levels) != 4 {
		t.Fatalf("levels = %d, want 3 decimated + 1 card", len(doc.Levels))
	}
	card := doc.Levels[3]
	if card.Level != 3 || card.Billboard != "cross" || card.Triangles != 4 || card.Vertices != 8 || card.ScreenSize != 0.015 {
		t.Fatalf("far level = %+v, want a 4-triangle cross card at screenSize 0.015", card)
	}
	if card.ScreenSize >= doc.Levels[2].ScreenSize {
		t.Fatalf("card screenSize %g not below LOD2's %g", card.ScreenSize, doc.Levels[2].ScreenSize)
	}

	var manifest lodgenManifest
	raw, err := os.ReadFile(filepath.Join(outDir, "lods.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if n := len(manifest.Levels); n != 4 || manifest.Levels[3].File != "orb_LOD3.glb" || manifest.Levels[3].ScreenSize != 0.015 || manifest.Levels[3].Billboard != "cross" {
		t.Fatalf("manifest levels = %+v, want the card as orb_LOD3.glb at 0.015", manifest.Levels)
	}
	if tris := farLODCard(t, filepath.Join(outDir, "orb_LOD3.glb"), "orb_billboard"); tris != 4 {
		t.Fatalf("orb_LOD3.glb card draws %d triangles, want 4", tris)
	}

	if tris := farLODCard(t, combined, "orb_LOD3"); tris != 4 {
		t.Fatalf("combined card draws %d triangles, want 4", tris)
	}
	tris, _, msft := glbLODLevels(t, combined)
	if msft || len(tris["orb"]) != 4 || tris["orb"][3] != 4 {
		t.Fatalf("combined chain = %v (msft %v), want 4 sibling levels ending in the card", tris, msft)
	}

	opt := filepath.Join(dir, "orb_opt.glb")
	if code, stdout, stderr := runCapture(t, "glbopt", combined, "-o", opt, "-json"); code != ExitOK {
		t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
	}
	optTris, _, _ := glbLODLevels(t, opt)
	if len(optTris["orb"]) != 4 || optTris["orb"][3] != 4 {
		t.Fatalf("glbopt chain = %v, want the card kept as LOD3", optTris)
	}
	if n := farLODCard(t, opt, "orb_LOD3"); n != 4 {
		t.Fatalf("glbopt card draws %d triangles, want 4", n)
	}

	_, combined2, outDir2 := run("again", far...)
	for _, pair := range [][2]string{{combined, combined2}, {filepath.Join(outDir, "orb_LOD3.glb"), filepath.Join(outDir2, "orb_LOD3.glb")}} {
		if !bytes.Equal(readFileT(t, pair[0]), readFileT(t, pair[1])) {
			t.Fatalf("%s and %s differ between identical runs", pair[0], pair[1])
		}
	}

	plain, _, plainDir := run("plain")
	if len(plain.Levels) != 3 {
		t.Fatalf("plain levels = %d, want 3", len(plain.Levels))
	}
	for i := range 3 {
		name := fmt.Sprintf("orb_LOD%d.glb", i)
		if !bytes.Equal(readFileT(t, filepath.Join(outDir, name)), readFileT(t, filepath.Join(plainDir, name))) {
			t.Fatalf("%s differs with -far-lod", name)
		}
		if a, b := doc.Levels[i], plain.Levels[i]; a.ScreenSize != b.ScreenSize || a.Triangles != b.Triangles {
			t.Fatalf("level %d = %+v with -far-lod, %+v without", i, a, b)
		}
	}
}

// farLODCard returns the triangles the node named node of the .glb at path draws, failing unless its material is an alpha-cutout material with an embedded base color texture.
func farLODCard(t *testing.T, path, node string) int {
	t.Helper()
	data := readFileT(t, path)
	jLen := binary.LittleEndian.Uint32(data[12:16])
	var doc struct {
		Nodes []struct {
			Name string `json:"name"`
			Mesh *int   `json:"mesh"`
		} `json:"nodes"`
		Meshes []struct {
			Primitives []struct {
				Indices  int  `json:"indices"`
				Material *int `json:"material"`
			} `json:"primitives"`
		} `json:"meshes"`
		Materials []struct {
			AlphaMode string `json:"alphaMode"`
			PBR       struct {
				BaseColorTexture *struct {
					Index int `json:"index"`
				} `json:"baseColorTexture"`
			} `json:"pbrMetallicRoughness"`
		} `json:"materials"`
		Textures []struct {
			Source int `json:"source"`
		} `json:"textures"`
		Images []struct {
			BufferView *int   `json:"bufferView"`
			MimeType   string `json:"mimeType"`
		} `json:"images"`
		Accessors []struct {
			Count int `json:"count"`
		} `json:"accessors"`
	}
	if err := json.Unmarshal(data[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	for _, n := range doc.Nodes {
		if n.Name != node || n.Mesh == nil {
			continue
		}
		tris := 0
		for _, p := range doc.Meshes[*n.Mesh].Primitives {
			if p.Material == nil {
				t.Fatalf("%s: %s has no material", path, node)
			}
			m := doc.Materials[*p.Material]
			if m.AlphaMode != "MASK" || m.PBR.BaseColorTexture == nil {
				t.Fatalf("%s: %s material = %+v, want MASK with a base color texture", path, node, m)
			}
			img := doc.Images[doc.Textures[m.PBR.BaseColorTexture.Index].Source]
			if img.BufferView == nil || img.MimeType != "image/png" {
				t.Fatalf("%s: %s texture image = %+v, want an embedded PNG", path, node, img)
			}
			tris += doc.Accessors[p.Indices].Count / 3
		}
		return tris
	}
	t.Fatalf("%s: no node %q with a mesh", path, node)
	return 0
}

func TestLODGenCLIFarLODUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	writeTransformedTestGLB(t, inPath, "box", makeCLILODSphereMesh(8, 12, 0.5), math3d.TransformIdentity())
	out := filepath.Join(dir, "out")
	for _, args := range [][]string{
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "octahedral", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "sphere", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-screen", "0.01", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "quad", "-far-screen", "1.5", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "quad", "-far-size", "8", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "quad", "-far-screen", "0.9", "-far-size", "16", "-json"},
	} {
		code, stdout, stderr := runCapture(t, args...)
		if code != ExitUsage {
			t.Fatalf("%v: exit %d, want %d\n%s\n%s", args, code, ExitUsage, stdout, stderr)
		}
	}
}

func readFileT(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
