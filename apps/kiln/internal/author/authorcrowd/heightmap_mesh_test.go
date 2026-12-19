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

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func hmapTestWritePNG(t *testing.T, path string, img image.Image) {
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

func hmapTestRampGray16(w, h int) *image.Gray16 {
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			val := uint16(0)
			if w > 1 {
				val = uint16(math.Round(float64(x) / float64(w-1) * 65535.0))
			}
			img.SetGray16(x, y, color.Gray16{Y: val})
		}
	}
	return img
}

func hmapTestAlbedoRGBA(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: 128, A: 255})
		}
	}
	return img
}

func hmapTestSignedVolume(m render3d.Mesh) float64 {
	var vol6 float64
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a := m.Positions[m.Indices[i]]
		b := m.Positions[m.Indices[i+1]]
		c := m.Positions[m.Indices[i+2]]
		ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
		bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
		cx, cy, cz := float64(c.X), float64(c.Y), float64(c.Z)
		crossX := by*cz - bz*cy
		crossY := bz*cx - bx*cz
		crossZ := bx*cy - by*cx
		vol6 += ax*crossX + ay*crossY + az*crossZ
	}
	return vol6 / 6.0
}

type hmapTestPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

func hmapTestQuantizePos(p math3d.Vec3) hmapTestPosKey {
	const scale = 10000.0
	return hmapTestPosKey{
		X: int64(math.Round(float64(p.X) * scale)),
		Y: int64(math.Round(float64(p.Y) * scale)),
		Z: int64(math.Round(float64(p.Z) * scale)),
	}
}

func hmapTestCountOpenEdges(m render3d.Mesh) int {
	type dirEdge struct {
		a, b hmapTestPosKey
	}
	counts := make(map[dirEdge]int, len(m.Indices))
	for i := 0; i+2 < len(m.Indices); i += 3 {
		k0 := hmapTestQuantizePos(m.Positions[m.Indices[i]])
		k1 := hmapTestQuantizePos(m.Positions[m.Indices[i+1]])
		k2 := hmapTestQuantizePos(m.Positions[m.Indices[i+2]])
		edges := [3]dirEdge{{k0, k1}, {k1, k2}, {k2, k0}}
		for _, e := range edges {
			if e.a == e.b {
				continue
			}
			counts[e]++
		}
	}
	open := 0
	for e, c := range counts {
		rev := dirEdge{a: e.b, b: e.a}
		if counts[rev] != c {
			open++
		}
	}
	return open
}

func TestHeightmapMeshRampBoundsAndNormals(t *testing.T) {
	dir := t.TempDir()
	hPath := filepath.Join(dir, "ramp.png")
	hmapTestWritePNG(t, hPath, hmapTestRampGray16(32, 32))

	mesh, rep, err := GenerateHeightmapMesh(HeightmapMeshOptions{
		HeightmapPath: hPath,
		Width:         10,
		Depth:         10,
		Height:        4,
		Resolution:    16,
	})
	if err != nil {
		t.Fatalf("GenerateHeightmapMesh: %v", err)
	}

	if rep.InputWidth != 32 || rep.InputHeight != 32 || rep.Resolution != 16 {
		t.Fatalf("unexpected dimensions: %+v", rep)
	}
	if math.Abs(rep.MinElevation-0) > 1e-4 || math.Abs(rep.MaxElevation-4) > 1e-4 {
		t.Fatalf("elevations = [%v, %v], want [0, 4]", rep.MinElevation, rep.MaxElevation)
	}
	wantMin := [3]float64{-5, 0, -5}
	wantMax := [3]float64{5, 4, 5}
	for i := range 3 {
		if math.Abs(rep.Bounds.Min[i]-wantMin[i]) > 1e-4 {
			t.Errorf("bounds.min[%d] = %v, want %v", i, rep.Bounds.Min[i], wantMin[i])
		}
		if math.Abs(rep.Bounds.Max[i]-wantMax[i]) > 1e-4 {
			t.Errorf("bounds.max[%d] = %v, want %v", i, rep.Bounds.Max[i], wantMax[i])
		}
	}

	wantVerts := 17 * 17
	wantTris := 16 * 16 * 2
	if rep.Vertices != wantVerts || rep.Triangles != wantTris {
		t.Errorf("verts/tris = %d/%d, want %d/%d", rep.Vertices, rep.Triangles, wantVerts, wantTris)
	}

	// Verify unit normals and expected ramp slope normal (-0.4, 1, 0) normalized.
	wantN := hmapNormalize3([3]float64{-0.4, 1.0, 0.0})
	for i, n := range mesh.Normals {
		l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] not unit length: %v (len %v)", i, n, l)
		}
		if math.Abs(float64(n.X)-wantN[0]) > 1e-2 || math.Abs(float64(n.Y)-wantN[1]) > 1e-2 || math.Abs(float64(n.Z)-wantN[2]) > 1e-2 {
			t.Fatalf("normal[%d] = (%v,%v,%v), want ~(%v,%v,%v)", i, n.X, n.Y, n.Z, wantN[0], wantN[1], wantN[2])
		}
	}

	// Verify tangents and UVs.
	if len(mesh.Tangents) != len(mesh.Positions) {
		t.Fatalf("tangents len %d != positions len %d", len(mesh.Tangents), len(mesh.Positions))
	}
	for i, uv := range mesh.UVs {
		if uv.X < -1e-6 || uv.X > 1+1e-6 || uv.Y < -1e-6 || uv.Y > 1+1e-6 {
			t.Fatalf("uv[%d] out of [0,1]: %v", i, uv)
		}
	}
}

func TestHeightmapMeshSkirt(t *testing.T) {
	ramp := hmapTestRampGray16(16, 16)
	const res = 16
	_, rep, err := GenerateHeightmapMesh(HeightmapMeshOptions{
		Heightmap:  ramp,
		Width:      10,
		Depth:      10,
		Height:     4,
		Resolution: res,
		Skirt:      1.0,
	})
	if err != nil {
		t.Fatalf("GenerateHeightmapMesh skirt: %v", err)
	}
	if math.Abs(rep.Bounds.Min[1]-(-1.0)) > 1e-4 {
		t.Errorf("skirt minY = %v, want -1.0", rep.Bounds.Min[1])
	}
	if math.Abs(rep.Bounds.Max[1]-4.0) > 1e-4 {
		t.Errorf("skirt maxY = %v, want 4.0", rep.Bounds.Max[1])
	}
	wantTris := res*res*2 + 8*res
	if rep.Triangles != wantTris {
		t.Errorf("skirt triangles = %d, want %d (top %d + skirt %d)", rep.Triangles, wantTris, res*res*2, 8*res)
	}
}

func TestHeightmapMeshSolidBaseWatertightAndVolume(t *testing.T) {
	ramp := hmapTestRampGray16(16, 16)
	const res = 16
	mesh, rep, err := GenerateHeightmapMesh(HeightmapMeshOptions{
		Heightmap:  ramp,
		Width:      10,
		Depth:      10,
		Height:     4,
		Resolution: res,
		SolidBase:  0.5,
	})
	if err != nil {
		t.Fatalf("GenerateHeightmapMesh solid-base: %v", err)
	}
	if math.Abs(rep.Bounds.Min[1]-(-0.5)) > 1e-4 {
		t.Errorf("solid-base minY = %v, want -0.5", rep.Bounds.Min[1])
	}
	if open := hmapTestCountOpenEdges(mesh); open != 0 {
		t.Errorf("solid-base mesh not watertight: %d unmatched directed edges", open)
	}
	vol := hmapTestSignedVolume(mesh)
	// Analytic volume: base 10*10*0.5 = 50 + ramp average height 2.0 * 10*10 = 200 -> 250.0 m^3.
	if vol <= 0 || math.Abs(vol-250.0) > 1.0 {
		t.Errorf("solid-base signed volume = %v, want ~250.0 (> 0)", vol)
	}
}

func TestHeightmapMeshAlbedoEmbedsInGLB(t *testing.T) {
	dir := t.TempDir()
	hPath := filepath.Join(dir, "h.png")
	aPath := filepath.Join(dir, "albedo.png")
	hmapTestWritePNG(t, hPath, hmapTestRampGray16(16, 16))
	hmapTestWritePNG(t, aPath, hmapTestAlbedoRGBA(16, 16))

	built, rep, err := GenerateHeightmapBuilt(HeightmapMeshOptions{
		HeightmapPath: hPath,
		AlbedoPath:    aPath,
		Width:         10,
		Depth:         10,
		Height:        3,
		Resolution:    8,
	})
	if err != nil {
		t.Fatalf("GenerateHeightmapBuilt: %v", err)
	}
	if !rep.HasAlbedo {
		t.Fatal("expected HasAlbedo == true")
	}

	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Images) != 1 {
		t.Fatalf("expected 1 embedded image in GLB, got %d", len(doc.Images))
	}
}

func TestHeightmapMeshInvertAndSmooth(t *testing.T) {
	// Invert test on ramp.
	ramp := hmapTestRampGray16(16, 16)
	mNorm, _, err := GenerateHeightmapMesh(HeightmapMeshOptions{
		Heightmap:  ramp,
		Width:      10,
		Depth:      10,
		Height:     4,
		Resolution: 8,
	})
	if err != nil {
		t.Fatalf("normal ramp: %v", err)
	}
	mInv, _, err := GenerateHeightmapMesh(HeightmapMeshOptions{
		Heightmap:  ramp,
		Width:      10,
		Depth:      10,
		Height:     4,
		Resolution: 8,
		Invert:     true,
	})
	if err != nil {
		t.Fatalf("inverted ramp: %v", err)
	}
	// Left vertex (ix=0, iz=0) should flip from 0 to 4; right vertex (ix=8, iz=0) from 4 to 0.
	if math.Abs(float64(mNorm.Positions[0].Y)-0) > 1e-4 || math.Abs(float64(mInv.Positions[0].Y)-4) > 1e-4 {
		t.Errorf("invert left mismatch: normal=%v invert=%v", mNorm.Positions[0].Y, mInv.Positions[0].Y)
	}
	if math.Abs(float64(mNorm.Positions[8].Y)-4) > 1e-4 || math.Abs(float64(mInv.Positions[8].Y)-0) > 1e-4 {
		t.Errorf("invert right mismatch: normal=%v invert=%v", mNorm.Positions[8].Y, mInv.Positions[8].Y)
	}

	// Smooth test on sharp center spike.
	spike := image.NewGray(image.Rect(0, 0, 9, 9))
	spike.SetGray(4, 4, color.Gray{Y: 255})
	_, repRaw, err := GenerateHeightmapMesh(HeightmapMeshOptions{
		Heightmap:  spike,
		Width:      8,
		Depth:      8,
		Height:     4,
		Resolution: 8,
		Smooth:     0,
	})
	if err != nil {
		t.Fatalf("raw spike: %v", err)
	}
	_, repSmooth, err := GenerateHeightmapMesh(HeightmapMeshOptions{
		Heightmap:  spike,
		Width:      8,
		Depth:      8,
		Height:     4,
		Resolution: 8,
		Smooth:     3,
	})
	if err != nil {
		t.Fatalf("smoothed spike: %v", err)
	}
	if !(repSmooth.MaxElevation < repRaw.MaxElevation) {
		t.Errorf("expected smoothing to attenuate sharp spike: raw=%v smooth=%v", repRaw.MaxElevation, repSmooth.MaxElevation)
	}
}

func TestHeightmapMeshDeterminism(t *testing.T) {
	ramp := hmapTestRampGray16(16, 16)
	albedo := hmapTestAlbedoRGBA(16, 16)
	opts := HeightmapMeshOptions{
		Heightmap:  ramp,
		Albedo:     albedo,
		Width:      12,
		Depth:      8,
		Height:     3.5,
		Resolution: 12,
		Smooth:     2,
		SolidBase:  0.5,
		Roughness:  0.8,
	}

	b1, _, err := GenerateHeightmapBuilt(opts)
	if err != nil {
		t.Fatalf("build 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, _, err := GenerateHeightmapBuilt(opts)
	if err != nil {
		t.Fatalf("build 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("ExportGLB bytes not deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
}

func TestHeightmapMeshValidationErrors(t *testing.T) {
	ramp := hmapTestRampGray16(8, 8)
	cases := []HeightmapMeshOptions{
		{}, // missing heightmap
		{Heightmap: ramp, Width: -1},
		{Heightmap: ramp, Depth: -1},
		{Heightmap: ramp, Height: -1},
		{Heightmap: ramp, Skirt: -0.5},
		{Heightmap: ramp, SolidBase: -0.5},
		{Heightmap: ramp, Skirt: 1.0, SolidBase: 0.5},
		{Heightmap: ramp, Color: "badhex"},
		{Heightmap: ramp, Roughness: 1.5, RoughnessSet: true},
	}
	for i, opts := range cases {
		if _, _, err := GenerateHeightmapMesh(opts); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
}
