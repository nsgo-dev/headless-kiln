package authorcrowd

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mgrdTestWritePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png %s: %v", path, err)
	}
}

func mgrdTestPeakHeightmap8(size int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, size, size))
	cx := float64(size-1) * 0.5
	cy := float64(size-1) * 0.5
	maxR := math.Hypot(cx, cy)
	for y := range size {
		for x := range size {
			r := math.Hypot(float64(x)-cx, float64(y)-cy) / maxR
			h := 1.0 - r
			if h < 0 {
				h = 0
			}
			img.SetGray(x, y, color.Gray{Y: uint8(math.Round(h * 255.0))})
		}
	}
	return img
}

func TestMeshGridFlat(t *testing.T) {
	opts := DefaultMeshGridOptions()
	opts.SegsX = 4
	opts.SegsZ = 4

	built, rep, err := BuildMeshGrid(opts)
	if err != nil {
		t.Fatalf("BuildMeshGrid: %v", err)
	}
	if rep.Vertices != 25 {
		t.Fatalf("Vertices = %d, want 25", rep.Vertices)
	}
	if rep.Triangles != 32 {
		t.Fatalf("Triangles = %d, want 32", rep.Triangles)
	}
	if rep.SkirtTriangles != 0 {
		t.Fatalf("SkirtTriangles = %d, want 0", rep.SkirtTriangles)
	}
	if rep.UsedHeightmap {
		t.Fatalf("UsedHeightmap = true, want false")
	}
	if rep.MinY != 0 || rep.MaxY != 0 {
		t.Fatalf("MinY/MaxY = (%v, %v), want (0, 0)", rep.MinY, rep.MaxY)
	}

	mesh := built.Drawables[0].Parts[0].Mesh
	if len(mesh.Positions) != 25 || len(mesh.Normals) != 25 || len(mesh.UVs) != 25 {
		t.Fatalf("mesh attribute lengths = (%d, %d, %d), want 25", len(mesh.Positions), len(mesh.Normals), len(mesh.UVs))
	}

	minU, maxU := float32(math.Inf(1)), float32(math.Inf(-1))
	minV, maxV := float32(math.Inf(1)), float32(math.Inf(-1))
	minX, maxX := float32(math.Inf(1)), float32(math.Inf(-1))
	minZ, maxZ := float32(math.Inf(1)), float32(math.Inf(-1))

	for i, n := range mesh.Normals {
		if math.Abs(float64(n.X)) > 1e-5 || math.Abs(float64(n.Y)-1.0) > 1e-5 || math.Abs(float64(n.Z)) > 1e-5 {
			t.Fatalf("normal[%d] = (%v, %v, %v), want (0, 1, 0)", i, n.X, n.Y, n.Z)
		}
		uv := mesh.UVs[i]
		minU = min(minU, uv.X)
		maxU = max(maxU, uv.X)
		minV = min(minV, uv.Y)
		maxV = max(maxV, uv.Y)
		p := mesh.Positions[i]
		minX = min(minX, p.X)
		maxX = max(maxX, p.X)
		minZ = min(minZ, p.Z)
		maxZ = max(maxZ, p.Z)
	}
	if math.Abs(float64(minU)) > 1e-5 || math.Abs(float64(maxU)-1.0) > 1e-5 ||
		math.Abs(float64(minV)) > 1e-5 || math.Abs(float64(maxV)-1.0) > 1e-5 {
		t.Fatalf("UV range = [%v..%v] x [%v..%v], want [0..1] x [0..1]", minU, maxU, minV, maxV)
	}
	if math.Abs(float64(minX)+5.0) > 1e-5 || math.Abs(float64(maxX)-5.0) > 1e-5 ||
		math.Abs(float64(minZ)+5.0) > 1e-5 || math.Abs(float64(maxZ)-5.0) > 1e-5 {
		t.Fatalf("XZ bounds = [%v..%v] x [%v..%v], want [-5..5] x [-5..5]", minX, maxX, minZ, maxZ)
	}
}

func TestMeshGridHeightmapDisplacementAndNormals(t *testing.T) {
	dir := t.TempDir()
	hmapPath := filepath.Join(dir, "peak.png")
	mgrdTestWritePNG(t, hmapPath, mgrdTestPeakHeightmap8(17))

	opts := DefaultMeshGridOptions()
	opts.Width = 10
	opts.Depth = 10
	opts.SegsX = 8
	opts.SegsZ = 8
	opts.HeightmapPath = hmapPath
	opts.HeightScale = 3.0

	built, rep, err := BuildMeshGrid(opts)
	if err != nil {
		t.Fatalf("BuildMeshGrid: %v", err)
	}
	if !rep.UsedHeightmap {
		t.Fatalf("UsedHeightmap = false, want true")
	}

	mesh := built.Drawables[0].Parts[0].Mesh
	cols := opts.SegsX + 1
	centerIdx := (opts.SegsZ/2)*cols + (opts.SegsX / 2)
	centerY := float64(mesh.Positions[centerIdx].Y)
	if math.Abs(centerY-3.0) > 0.05 {
		t.Fatalf("center vertex Y = %v, want ≈ 3.0", centerY)
	}

	corners := []int{0, opts.SegsX, opts.SegsZ * cols, opts.SegsZ*cols + opts.SegsX}
	for _, ci := range corners {
		cy := float64(mesh.Positions[ci].Y)
		if math.Abs(cy) > 0.05 {
			t.Fatalf("corner[%d] Y = %v, want ≈ 0.0", ci, cy)
		}
	}

	// Slope vertex east of center should tilt outward toward +X with positive Y.
	eastIdx := (opts.SegsZ/2)*cols + (opts.SegsX/2 + 1)
	eastN := mesh.Normals[eastIdx]
	if eastN.X <= 0.05 || eastN.Y <= 0.1 {
		t.Fatalf("east slope normal = (%v, %v, %v), want X > 0.05 and Y > 0.1", eastN.X, eastN.Y, eastN.Z)
	}
	// Slope vertex west of center should tilt outward toward -X.
	westIdx := (opts.SegsZ/2)*cols + (opts.SegsX/2 - 1)
	westN := mesh.Normals[westIdx]
	if westN.X >= -0.05 || westN.Y <= 0.1 {
		t.Fatalf("west slope normal = (%v, %v, %v), want X < -0.05 and Y > 0.1", westN.X, westN.Y, westN.Z)
	}
	// Slope vertex south of center (+Z) should tilt outward toward +Z.
	southIdx := (opts.SegsZ/2+1)*cols + (opts.SegsX / 2)
	southN := mesh.Normals[southIdx]
	if southN.Z <= 0.05 || southN.Y <= 0.1 {
		t.Fatalf("south slope normal = (%v, %v, %v), want Z > 0.05 and Y > 0.1", southN.X, southN.Y, southN.Z)
	}
}

func TestMeshGridHeightmapGray16Precision(t *testing.T) {
	dir := t.TempDir()
	hmapPath := filepath.Join(dir, "ramp16.png")
	img := image.NewGray16(image.Rect(0, 0, 5, 5))
	for y := range 5 {
		for x := range 5 {
			v := uint16(x * 16383)
			if x == 4 {
				v = 65535
			}
			img.SetGray16(x, y, color.Gray16{Y: v})
		}
	}
	mgrdTestWritePNG(t, hmapPath, img)

	opts := DefaultMeshGridOptions()
	opts.SegsX = 4
	opts.SegsZ = 4
	opts.HeightmapPath = hmapPath
	opts.HeightScale = 4.0
	opts.BaseY = 1.0

	_, rep, err := BuildMeshGrid(opts)
	if err != nil {
		t.Fatalf("BuildMeshGrid gray16: %v", err)
	}
	if math.Abs(rep.MinY-1.0) > 1e-4 || math.Abs(rep.MaxY-5.0) > 1e-4 {
		t.Fatalf("gray16 MinY/MaxY = (%v, %v), want (1.0, 5.0)", rep.MinY, rep.MaxY)
	}
}

func TestMeshGridSkirt(t *testing.T) {
	opts := DefaultMeshGridOptions()
	opts.SegsX = 4
	opts.SegsZ = 4
	opts.SkirtDepth = 1.0

	built, rep, err := BuildMeshGrid(opts)
	if err != nil {
		t.Fatalf("BuildMeshGrid skirt: %v", err)
	}
	wantSkirtTris := 4 * (opts.SegsX + opts.SegsZ)
	if rep.SkirtTriangles != wantSkirtTris {
		t.Fatalf("SkirtTriangles = %d, want %d", rep.SkirtTriangles, wantSkirtTris)
	}
	if rep.Triangles != 32+wantSkirtTris {
		t.Fatalf("Triangles = %d, want %d", rep.Triangles, 32+wantSkirtTris)
	}
	if math.Abs(rep.MinY+1.0) > 1e-5 {
		t.Fatalf("MinY = %v, want -1.0", rep.MinY)
	}
	if math.Abs(rep.MaxY) > 1e-5 {
		t.Fatalf("MaxY = %v, want 0.0", rep.MaxY)
	}

	// Verify skirt vertices reach Y == -1.0 and have crisp horizontal outward normals.
	mesh := built.Drawables[0].Parts[0].Mesh
	skirtVerts := mesh.Positions[25:]
	skirtNorms := mesh.Normals[25:]
	foundBottom := false
	for i, p := range skirtVerts {
		if math.Abs(float64(p.Y)+1.0) < 1e-5 {
			foundBottom = true
		}
		n := skirtNorms[i]
		if math.Abs(float64(n.Y)) > 1e-5 {
			t.Fatalf("skirt normal[%d] = (%v, %v, %v), want horizontal outward normal (Y == 0)", i, n.X, n.Y, n.Z)
		}
	}
	if !foundBottom {
		t.Fatalf("no skirt vertex reached Y == -1.0")
	}
}

func TestMeshGridUVTiling(t *testing.T) {
	opts := DefaultMeshGridOptions()
	opts.SegsX = 4
	opts.SegsZ = 4
	opts.UVTileU = 4
	opts.UVTileV = 4

	built, _, err := BuildMeshGrid(opts)
	if err != nil {
		t.Fatalf("BuildMeshGrid UV tiling: %v", err)
	}
	mesh := built.Drawables[0].Parts[0].Mesh
	maxU, maxV := float32(0), float32(0)
	for _, uv := range mesh.UVs {
		maxU = max(maxU, uv.X)
		maxV = max(maxV, uv.Y)
	}
	if math.Abs(float64(maxU)-4.0) > 1e-5 || math.Abs(float64(maxV)-4.0) > 1e-5 {
		t.Fatalf("max UV = (%v, %v), want (4, 4)", maxU, maxV)
	}
}

func TestMeshGridDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	hmapPath := filepath.Join(dir, "peak.png")
	mgrdTestWritePNG(t, hmapPath, mgrdTestPeakHeightmap8(9))

	opts := DefaultMeshGridOptions()
	opts.SegsX = 8
	opts.SegsZ = 6
	opts.HeightmapPath = hmapPath
	opts.HeightScale = 2.5
	opts.SkirtDepth = 0.5
	opts.UVTileU = 2
	opts.UVTileV = 3
	opts.MaterialName = "alpine_ground"

	out1 := filepath.Join(dir, "grid1.glb")
	out2 := filepath.Join(dir, "grid2.glb")

	rep1, err := WriteMeshGridGLB(out1, opts)
	if err != nil {
		t.Fatalf("WriteMeshGridGLB 1: %v", err)
	}
	rep2, err := WriteMeshGridGLB(out2, opts)
	if err != nil {
		t.Fatalf("WriteMeshGridGLB 2: %v", err)
	}
	if rep1.Vertices != rep2.Vertices || rep1.Triangles != rep2.Triangles || rep1.SkirtTriangles != rep2.SkirtTriangles {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read grid1.glb: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read grid2.glb: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("decoded meshes/primitives = %d, want 1 mesh with 1 primitive", len(doc.Meshes))
	}
	if len(doc.Materials) != 1 || doc.Materials[0].Name != "alpine_ground" {
		t.Fatalf("decoded material = %+v, want name alpine_ground", doc.Materials)
	}
}

func TestMeshGridInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshGridOptions)
	}{
		{"zero width", func(o *MeshGridOptions) { o.Width = 0 }},
		{"negative depth", func(o *MeshGridOptions) { o.Depth = -2 }},
		{"segsX too low", func(o *MeshGridOptions) { o.SegsX = 0 }},
		{"segsX too high", func(o *MeshGridOptions) { o.SegsX = 513 }},
		{"segsZ too low", func(o *MeshGridOptions) { o.SegsZ = -1 }},
		{"segsZ too high", func(o *MeshGridOptions) { o.SegsZ = 600 }},
		{"negative height scale", func(o *MeshGridOptions) { o.HeightScale = -0.1 }},
		{"nan baseY", func(o *MeshGridOptions) { o.BaseY = math.NaN() }},
		{"zero uvTileU", func(o *MeshGridOptions) { o.UVTileU = 0 }},
		{"negative uvTileV", func(o *MeshGridOptions) { o.UVTileV = -1 }},
		{"negative skirt", func(o *MeshGridOptions) { o.SkirtDepth = -0.5 }},
		{"bad color", func(o *MeshGridOptions) { o.Color = "not-a-color" }},
		{"missing heightmap", func(o *MeshGridOptions) { o.HeightmapPath = "/nonexistent/heightmap.png" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGridOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshGrid(opts); err == nil {
				t.Fatalf("BuildMeshGrid(%s) succeeded, want error", tc.name)
			}
		})
	}

	if _, err := WriteMeshGridGLB("", DefaultMeshGridOptions()); err == nil {
		t.Fatalf("WriteMeshGridGLB with empty path succeeded, want error")
	}
}
