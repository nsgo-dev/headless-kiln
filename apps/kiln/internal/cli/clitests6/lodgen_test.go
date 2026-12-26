package clitests6

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestLODGenCLIOutDirAndManifest(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero_orb.glb")
	outDir := filepath.Join(dir, "lods")

	clitest2.WriteTransformedTestGLB(t, inPath, "orb", clitest2.MakeCLILODSphereMesh(16, 24, 1.0), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"lodgen", inPath, "-out-dir", outDir, "-preset", "hero", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lodgen exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.LodgenResult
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
	var manifest cliuv.LodgenManifest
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

	clitest2.WriteTransformedTestGLB(t, inPath, "barrel", clitest2.MakeCLILODSphereMesh(14, 20, 0.75), math3d.TransformIdentity())

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"lodgen", inPath, "-o", combinedPath, "-ratios", "1.0,0.5,0.2", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lodgen -o exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.LodgenResult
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
	clitest2.WriteTransformedTestGLB(t, inPath, "box", clitest2.MakeCLILODSphereMesh(8, 12, 0.5), math3d.TransformIdentity())

	cases := [][]string{
		{"lodgen", "-json"},
		{"lodgen", inPath, "-preset", "ultra", "-json"},
		{"lodgen", inPath, "-ratios", "0.5,0.8", "-json"},
		{"lodgen", inPath, "-o", filepath.Join(dir, "bad.obj"), "-json"},
		{"lodgen", inPath, "-min-tris", "-1", "-json"},
		{"lodgen", inPath, "-prefix", "a/b", "-json"},
		{"lodgen", inPath, "-prefix", "rock", "-o", filepath.Join(dir, "all.glb"), "-json"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, clicore.ExitUsage, stderr.String())
		}
		var env clicore.JSONResult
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
	clitest2.WriteTransformedTestGLB(t, inPath, "orb", clitest2.MakeCLILODSphereMesh(14, 20, 0.75), math3d.TransformIdentity())

	run := func(name string, extra ...string) (cliuv.LodgenResult, string, string) {
		t.Helper()
		combined := filepath.Join(dir, name, "orb_lods.glb")
		outDir := filepath.Join(dir, name, "lods")
		args := append([]string{"lodgen", inPath, "-ratios", "1.0,0.5,0.2", "-o", combined, "-out-dir", outDir, "-json"}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		var doc cliuv.LodgenResult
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

	var manifest cliuv.LodgenManifest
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
	tris, _, msft := clitest1.GlbLODLevels(t, combined)
	if msft || len(tris["orb"]) != 4 || tris["orb"][3] != 4 {
		t.Fatalf("combined chain = %v (msft %v), want 4 sibling levels ending in the card", tris, msft)
	}

	opt := filepath.Join(dir, "orb_opt.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "glbopt", combined, "-o", opt, "-json"); code != clicore.ExitOK {
		t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
	}
	optTris, _, _ := clitest1.GlbLODLevels(t, opt)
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
	clitest2.WriteTransformedTestGLB(t, inPath, "box", clitest2.MakeCLILODSphereMesh(8, 12, 0.5), math3d.TransformIdentity())
	out := filepath.Join(dir, "out")
	for _, args := range [][]string{
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "octahedral", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "sphere", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-screen", "0.01", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "quad", "-far-screen", "1.5", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "quad", "-far-size", "8", "-json"},
		{"lodgen", inPath, "-out-dir", out, "-far-lod", "quad", "-far-screen", "0.9", "-far-size", "16", "-json"},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want %d\n%s\n%s", args, code, clicore.ExitUsage, stdout, stderr)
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

// lodgenTerrainTile is an (n+1)x(n+1) open grid over [-2, 2] in XZ, flat along its borders and domed inside, the kind of terrain tile whose neighbours must meet at every LOD.
func lodgenTerrainTile(n int) render3d.Mesh {
	cols := n + 1
	var m render3d.Mesh
	for iz := 0; iz <= n; iz++ {
		for ix := 0; ix <= n; ix++ {
			u, v := float64(ix)/float64(n), float64(iz)/float64(n)
			y := 0.35 * math.Sin(u*math.Pi) * math.Sin(v*math.Pi)
			m.Positions = append(m.Positions, math3d.Vec3{X: float32((u - 0.5) * 4), Y: float32(y), Z: float32((v - 0.5) * 4)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for iz := 0; iz < n; iz++ {
		for ix := 0; ix < n; ix++ {
			i0, i1 := uint32(iz*cols+ix), uint32(iz*cols+ix+1)
			i2, i3 := uint32((iz+1)*cols+ix), uint32((iz+1)*cols+ix+1)
			m.Indices = append(m.Indices, i0, i2, i1, i1, i2, i3)
		}
	}
	return m
}

// lodgenMissingBorder counts the border vertices of tile that the first primitive of the GLB at path lacks.
func lodgenMissingBorder(t *testing.T, path string, tile render3d.Mesh) int {
	t.Helper()
	doc, err := gltf.Load(readFileT(t, path), nil)
	if err != nil || len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("gltf.Load %s: %v", path, err)
	}
	out := doc.Meshes[0].Primitives[0].Positions
	missing := 0
	for _, p := range tile.Positions {
		if math.Abs(float64(p.X)) < 2-1e-4 && math.Abs(float64(p.Z)) < 2-1e-4 {
			continue
		}
		found := false
		for _, q := range out {
			if q.Sub(p).LenSq() < 1e-8 {
				found = true
				break
			}
		}
		if !found {
			missing++
		}
	}
	return missing
}

// TestLODGenCLIPreserveBorders decimates a terrain tile with -pin-boundaries and checks every level keeps each of the tile's 40 border vertices where it was while the interior still decimates, which the default simplifier, sliding border vertices along the straight edges, does not.
func TestLODGenCLIPreserveBorders(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tile.glb")
	tile := lodgenTerrainTile(10)
	clitest2.WriteTransformedTestGLB(t, inPath, "tile", tile, math3d.TransformIdentity())

	run := func(outDir string, extra ...string) cliuv.LodgenResult {
		t.Helper()
		args := append([]string{"lodgen", inPath, "-out-dir", outDir, "-ratios", "1,0.5,0.35", "-json"}, extra...)
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc cliuv.LodgenResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	locked := run(filepath.Join(dir, "locked"), "-pin-boundaries")
	if len(locked.Levels) != 3 || !(locked.Levels[0].Triangles > locked.Levels[1].Triangles && locked.Levels[1].Triangles > locked.Levels[2].Triangles) {
		t.Fatalf("-pin-boundaries levels do not decimate the interior: %+v", locked.Levels)
	}
	for _, lv := range locked.Levels {
		if n := lodgenMissingBorder(t, lv.File, tile); n != 0 {
			t.Fatalf("LOD%d lost %d border vertices with -pin-boundaries", lv.Level, n)
		}
	}

	// NSGo Game's simplifier locks the borders and still honours an error bound.
	bounded := run(filepath.Join(dir, "bounded"), "-pin-boundaries", "-max-error", "0.05")
	for _, lv := range bounded.Levels {
		if n := lodgenMissingBorder(t, lv.File, tile); n != 0 {
			t.Fatalf("LOD%d lost %d border vertices with -pin-boundaries -max-error 0.05", lv.Level, n)
		}
	}

	free := run(filepath.Join(dir, "free"))
	if n := lodgenMissingBorder(t, free.Levels[2].File, tile); n == 0 {
		t.Fatalf("the default simplifier kept every border vertex at ratio 0.35, so the test no longer tells -pin-boundaries apart")
	}
}

// TestLODGenCLIMinTrisAndPrefix floors a level's triangles with -min-tris and names the level files after -prefix.
func TestLODGenCLIMinTrisAndPrefix(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "orb.glb")
	clitest2.WriteTransformedTestGLB(t, inPath, "orb", clitest2.MakeCLILODSphereMesh(16, 24, 1.0), math3d.TransformIdentity())

	run := func(outDir string, extra ...string) cliuv.LodgenResult {
		t.Helper()
		args := append([]string{"lodgen", inPath, "-out-dir", outDir, "-ratios", "1,0.02", "-json"}, extra...)
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var doc cliuv.LodgenResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	plain := run(filepath.Join(dir, "plain"))
	floored := run(filepath.Join(dir, "floored"), "-min-tris", "200", "-prefix", "rock")
	if plain.Levels[1].Triangles >= 200 {
		t.Fatalf("ratio 0.02 kept %d triangles, so the test no longer exercises -min-tris", plain.Levels[1].Triangles)
	}
	if got := floored.Levels[1].Triangles; got < 190 || got > floored.Levels[0].Triangles {
		t.Fatalf("-min-tris 200 kept %d triangles of %d", got, floored.Levels[0].Triangles)
	}
	if floored.Levels[1].Ratio != 0.02 {
		t.Fatalf("-min-tris changed the reported ratio to %g", floored.Levels[1].Ratio)
	}
	for i, lv := range floored.Levels {
		if want := filepath.Join(dir, "floored", fmt.Sprintf("rock_LOD%d.glb", i)); lv.File != want {
			t.Fatalf("level %d file = %q, want %q", i, lv.File, want)
		}
	}
}

// TestLodgenFarCardFollowsCoarsestLevel holds the far card to taking over below the coarsest level when that level switches in under the default -far-screen, and a -far-screen given there to being refused.
func TestLodgenFarCardFollowsCoarsestLevel(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "orb.glb")
	clitest2.WriteTransformedTestGLB(t, in, "orb", clitest2.MakeCLILODSphereMesh(14, 20, 0.75), math3d.TransformIdentity())
	args := []string{"lodgen", in, "-ratios", "1,0.2", "-pixel-error", "0.02", "-far-lod", "cross", "-far-size", "16", "-out-dir", filepath.Join(dir, "lods"), "-json"}
	code, stdout, stderr := clitest1.RunCapture(t, args...)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc cliuv.LodgenResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	last, card := doc.Levels[1].ScreenSize, doc.Levels[2].ScreenSize
	if last > 0.02 || card != last/2 {
		t.Errorf("LOD1 switches in at %g and the card at %g, want LOD1 at 0.02 or less and the card at half of it", last, card)
	}
	if code, _, stderr := clitest1.RunCapture(t, append(args, "-far-screen", "0.02")...); code != clicore.ExitUsage || !strings.Contains(stderr, "-far-screen") {
		t.Errorf("-far-screen 0.02: exit %d, want a usage error naming the flag\n%s", code, stderr)
	}
}
