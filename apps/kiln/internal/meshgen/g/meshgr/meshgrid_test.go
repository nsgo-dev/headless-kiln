package meshgr

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func mgrdCLITestHeightmap(t *testing.T, path string) {
	t.Helper()
	const size = 9
	img := image.NewGray(image.Rect(0, 0, size, size))
	cx, cy := float64(size-1)*0.5, float64(size-1)*0.5
	maxR := math.Hypot(cx, cy)
	for y := range size {
		for x := range size {
			r := math.Hypot(float64(x)-cx, float64(y)-cy) / maxR
			h := max(0.0, 1.0-r)
			img.SetGray(x, y, color.Gray{Y: uint8(math.Round(h * 255.0))})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create heightmap: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode heightmap: %v", err)
	}
}

func TestMeshGridCLI(t *testing.T) {
	dir := t.TempDir()
	hmapPath := filepath.Join(dir, "peak.png")
	outPath := filepath.Join(dir, "terrain.glb")
	mgrdCLITestHeightmap(t, hmapPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "grid",
		"-o", outPath,
		"-width", "12",
		"-depth", "8",
		"-segs-x", "6",
		"-segs-z", "4",
		"-heightmap", hmapPath,
		"-height-scale", "3.0",
		"-base-y", "0.5",
		"-uv-tile-u", "2",
		"-uv-tile-v", "2",
		"-skirt", "1.5",
		"-base-color", "#667755",
		"-material", "grass_chunk",
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc struct {
		OK             bool    `json:"ok"`
		Command        string  `json:"command"`
		Output         string  `json:"output"`
		Width          float64 `json:"width"`
		Depth          float64 `json:"depth"`
		SegsX          int     `json:"segsX"`
		SegsZ          int     `json:"segsZ"`
		UsedHeightmap  bool    `json:"usedHeightmap"`
		Vertices       int     `json:"vertices"`
		Triangles      int     `json:"triangles"`
		SkirtTriangles int     `json:"skirtTriangles"`
		MinY           float64 `json:"minY"`
		MaxY           float64 `json:"maxY"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if !doc.UsedHeightmap {
		t.Fatalf("UsedHeightmap = false, want true")
	}
	if doc.SkirtTriangles != 4*(6+4) {
		t.Fatalf("SkirtTriangles = %d, want %d", doc.SkirtTriangles, 4*(6+4))
	}
	if doc.Triangles != 6*4*2+doc.SkirtTriangles {
		t.Fatalf("Triangles = %d, want %d", doc.Triangles, 6*4*2+doc.SkirtTriangles)
	}
	if math.Abs(doc.MinY+1.0) > 1e-4 {
		t.Fatalf("MinY = %v, want -1.0 (baseY 0.5 - skirt 1.5)", doc.MinY)
	}
	if math.Abs(doc.MaxY-3.5) > 0.05 {
		t.Fatalf("MaxY = %v, want ≈ 3.5 (baseY 0.5 + heightScale 3.0)", doc.MaxY)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 || parsed.Materials[0].Name != "grass_chunk" {
		t.Fatalf("unexpected decoded glb: meshes=%d mats=%+v", len(parsed.Meshes), parsed.Materials)
	}
}

func TestMeshGridCLITextAndFlat(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "floor.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "grid", "-o", outPath, "-segs-x", "4", "-segs-z", "4"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("4x4 grid")) {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestMeshGridCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing -o", []string{"gen", "mesh", "grid"}, ExitUsage},
		{"extra positional arg", []string{"gen", "mesh", "grid", "-o", outPath, "extra.glb"}, ExitUsage},
		{"zero width", []string{"gen", "mesh", "grid", "-o", outPath, "-width", "0"}, ExitUsage},
		{"bad segs-x", []string{"gen", "mesh", "grid", "-o", outPath, "-segs-x", "999"}, ExitUsage},
		{"negative skirt", []string{"gen", "mesh", "grid", "-o", outPath, "-skirt", "-1"}, ExitUsage},
		{"bad color", []string{"gen", "mesh", "grid", "-o", outPath, "-base-color", "zzzz"}, ExitFailed},
		{"missing heightmap", []string{"gen", "mesh", "grid", "-o", outPath, "-heightmap", filepath.Join(dir, "missing.png")}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("Run(%v) exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}

// mgrdCLIRun runs meshgrid with args and the output file, returning the JSON report and the decoded GLB.
func mgrdCLIRun(t *testing.T, outPath string, args ...string) (map[string]any, *gltf.Document) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(append([]string{"gen", "mesh", "grid", "-o", outPath, "-json"}, args...), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh grid %v: exit %d, stderr=%s", args, code, stderr.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	return doc, parsed
}

// TestMeshGridCLINeutralFlagsKeepOutput checks that the flags meshgrid took over from kiln heightmap change nothing at their defaults, for a flat grid and a displaced grid with a skirt.
func TestMeshGridCLINeutralFlagsKeepOutput(t *testing.T) {
	dir := t.TempDir()
	hmapPath := filepath.Join(dir, "peak.png")
	mgrdCLITestHeightmap(t, hmapPath)
	run := func(name string, args ...string) []byte {
		t.Helper()
		out := filepath.Join(dir, name)
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "mesh", "grid", "-o", out}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh grid %v: exit %d, stderr=%s", args, code, stderr.String())
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	neutral := []string{"-solid-base", "0", "-roughness", "0.85"}
	if !bytes.Equal(run("flat.glb"), run("flat-neutral.glb", neutral...)) {
		t.Error("-solid-base 0 -roughness 0.85 changed the flat grid")
	}
	skirt := []string{"-heightmap", hmapPath, "-segs-x", "6", "-segs-z", "4", "-skirt", "1.5", "-base-y", "0.5"}
	if !bytes.Equal(run("skirt.glb", skirt...), run("skirt-neutral.glb", append(append(skirt, neutral...), "-smooth", "0", "-invert=false")...)) {
		t.Error("-smooth 0 -invert=false -solid-base 0 -roughness 0.85 changed the displaced grid")
	}
}

// TestMeshGridCLIHeightmapFlags covers the flags meshgrid took over from kiln heightmap: -smooth, -invert, -solid-base, -albedo and -roughness.
func TestMeshGridCLIHeightmapFlags(t *testing.T) {
	dir := t.TempDir()
	hmapPath := filepath.Join(dir, "peak.png")
	mgrdCLITestHeightmap(t, hmapPath)
	base := []string{"-heightmap", hmapPath, "-segs-x", "8", "-segs-z", "6", "-height-scale", "2"}

	raw, _ := mgrdCLIRun(t, filepath.Join(dir, "raw.glb"), base...)
	smooth, _ := mgrdCLIRun(t, filepath.Join(dir, "smooth.glb"), append(base, "-smooth", "4")...)
	if !(smooth["maxY"].(float64) < raw["maxY"].(float64)-1e-3) {
		t.Errorf("-smooth 4 maxY = %v, want below the unsmoothed %v", smooth["maxY"], raw["maxY"])
	}

	// The peak heightmap is 1 at the centre and 0 at the corners, so inverting it lifts the corners to the full height and sinks the centre.
	_, inv := mgrdCLIRun(t, filepath.Join(dir, "inv.glb"), append(base, "-invert")...)
	_, plain := mgrdCLIRun(t, filepath.Join(dir, "plain.glb"), base...)
	centre := 3*(8+1) + 4 // iz=3, ix=4 on a 9-column grid
	p, q := plain.Meshes[0].Primitives[0].Positions, inv.Meshes[0].Primitives[0].Positions
	if math.Abs(float64(p[centre].Y+q[centre].Y)-2) > 1e-3 || math.Abs(float64(q[0].Y)-2) > 0.2 {
		t.Errorf("-invert centre y = %v (plain %v), corner y = %v; want the two centres to sum to the height scale and the corner near it", q[centre].Y, p[centre].Y, q[0].Y)
	}

	solidDoc, solid := mgrdCLIRun(t, filepath.Join(dir, "solid.glb"), append(base, "-solid-base", "0.75", "-base-y", "0.25")...)
	if got, want := int(solidDoc["baseTriangles"].(float64)), 4*(8+6)+2*(8+6); got != want {
		t.Errorf("baseTriangles = %d, want %d", got, want)
	}
	if got := solidDoc["skirtTriangles"].(float64); got != 0 {
		t.Errorf("skirtTriangles = %v with -solid-base, want 0", got)
	}
	if math.Abs(solidDoc["minY"].(float64)+0.5) > 1e-5 {
		t.Errorf("minY = %v, want -0.5 (base-y 0.25 - solid-base 0.75)", solidDoc["minY"])
	}
	prim := solid.Meshes[0].Primitives[0]
	if open := mgrdOpenEdges(prim.Positions, prim.Indices); open != 0 {
		t.Errorf("-solid-base left %d open edges, want a watertight slab", open)
	}

	albedoPath := filepath.Join(dir, "albedo.png")
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	f, err := os.Create(albedoPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	_, tex := mgrdCLIRun(t, filepath.Join(dir, "tex.glb"), append(base, "-albedo", albedoPath, "-roughness", "0.4")...)
	mat := tex.Materials[0]
	if mat.BaseColorTexture == nil || len(tex.Images) != 1 {
		t.Fatalf("-albedo embedded no base colour texture: %+v", mat)
	}
	if mat.BaseColorFactor != (math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}) {
		t.Errorf("-albedo base colour = %v, want white", mat.BaseColorFactor)
	}
	if math.Abs(float64(mat.RoughnessFactor)-0.4) > 1e-6 {
		t.Errorf("-roughness 0.4 wrote %v", mat.RoughnessFactor)
	}

	for _, args := range [][]string{
		{"-smooth", "2"},
		{"-invert"},
		{"-smooth", "11", "-heightmap", hmapPath},
		{"-skirt", "1", "-solid-base", "1"},
		{"-solid-base", "-1"},
		{"-roughness", "1.5"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "mesh", "grid", "-o", filepath.Join(dir, "bad.glb")}, args...), nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("gen mesh grid %v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}

// mgrdOpenEdges counts the edges, between vertices welded by position, that fewer or more than two triangles share.
func mgrdOpenEdges(positions []math3d.Vec3, indices []uint32) int {
	key := func(i uint32) [3]float32 {
		return [3]float32{positions[i].X, positions[i].Y, positions[i].Z}
	}
	ids := map[[3]float32]int{}
	id := func(i uint32) int {
		k := key(i)
		if v, ok := ids[k]; ok {
			return v
		}
		ids[k] = len(ids)
		return ids[k]
	}
	edges := map[[2]int]int{}
	for t := 0; t+2 < len(indices); t += 3 {
		v := [3]int{id(indices[t]), id(indices[t+1]), id(indices[t+2])}
		for k := range 3 {
			a, b := v[k], v[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			edges[[2]int{a, b}]++
		}
	}
	open := 0
	for _, n := range edges {
		if n != 2 {
			open++
		}
	}
	return open
}
