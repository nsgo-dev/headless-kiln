package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTerrainAllPresetsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	presets := []string{"hills", "mountains", "canyon", "island", "crater", "dunes"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTerrainOptions()
			opts.Preset = preset
			opts.Segs = 24
			opts.Seed = 42

			built, rep, err := BuildMeshTerrain(opts)
			if err != nil {
				t.Fatalf("BuildMeshTerrain(%s): %v", preset, err)
			}
			wantVerts := (opts.Segs + 1) * (opts.Segs + 1)
			wantTris := opts.Segs * opts.Segs * 2
			if rep.Preset != preset || rep.Vertices != wantVerts || rep.Triangles != wantTris || !rep.BiomeColors {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if rep.MaxY <= rep.MinY {
				t.Fatalf("preset %s: expected MaxY > MinY, got MinY=%g MaxY=%g", preset, rep.MinY, rep.MaxY)
			}
			if rep.MeanY < rep.MinY-1e-6 || rep.MeanY > rep.MaxY+1e-6 {
				t.Fatalf("preset %s: MeanY %g outside [%g, %g]", preset, rep.MeanY, rep.MinY, rep.MaxY)
			}

			part := built.Drawables[0].Parts[0]
			if len(part.Mesh.Normals) != wantVerts {
				t.Fatalf("preset %s: expected %d normals, got %d", preset, wantVerts, len(part.Mesh.Normals))
			}
			for i, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(l-1.0) > 1e-4 {
					t.Fatalf("preset %s: vertex %d normal not unit length: len=%g (%g,%g,%g)", preset, i, l, n.X, n.Y, n.Z)
				}
				if n.Y <= 0 {
					t.Fatalf("preset %s: vertex %d normal should point upward, got ny=%g", preset, i, n.Y)
				}
			}

			outPath := filepath.Join(dir, preset+".glb")
			wrep, err := WriteMeshTerrainGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshTerrainGLB(%s): %v", preset, err)
			}
			if wrep.Output != outPath {
				t.Fatalf("expected Output=%q, got %q", outPath, wrep.Output)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Meshes) != 1 || len(g.Meshes[0].Primitives) != 1 {
				t.Fatalf("preset %s: unexpected glTF mesh count: %d", preset, len(g.Meshes))
			}
			prim := g.Meshes[0].Primitives[0]
			if _, ok := prim.Attributes["POSITION"]; !ok {
				t.Fatalf("preset %s: missing POSITION", preset)
			}
			if _, ok := prim.Attributes["NORMAL"]; !ok {
				t.Fatalf("preset %s: missing NORMAL", preset)
			}
			if _, ok := prim.Attributes["TEXCOORD_0"]; !ok {
				t.Fatalf("preset %s: missing TEXCOORD_0", preset)
			}
			if _, ok := prim.Attributes["COLOR_0"]; !ok {
				t.Fatalf("preset %s: missing COLOR_0 when BiomeColors=true", preset)
			}
		})
	}
}

func TestMeshTerrainIslandCenterHigherThanCorners(t *testing.T) {
	opts := DefaultMeshTerrainOptions()
	opts.Preset = "island"
	opts.Segs = 32
	opts.Seed = 7

	built, _, err := BuildMeshTerrain(opts)
	if err != nil {
		t.Fatalf("BuildMeshTerrain(island): %v", err)
	}
	pos := built.Drawables[0].Parts[0].Mesh.Positions
	cols := opts.Segs + 1
	centerIdx := (opts.Segs/2)*cols + (opts.Segs / 2)
	centerY := pos[centerIdx].Y

	corners := []int{
		0,
		opts.Segs,
		opts.Segs * cols,
		opts.Segs*cols + opts.Segs,
	}
	for _, ci := range corners {
		if centerY <= pos[ci].Y {
			t.Fatalf("island center Y (%g) should be strictly higher than corner %d Y (%g)", centerY, ci, pos[ci].Y)
		}
		if pos[ci].Y > 1e-4 {
			t.Fatalf("island corner %d should taper near 0, got Y=%g", ci, pos[ci].Y)
		}
	}
}

func TestMeshTerrainBiomeColorsToggle(t *testing.T) {
	dir := t.TempDir()

	optsOn := DefaultMeshTerrainOptions()
	optsOn.Segs = 12
	optsOn.BiomeColors = true
	pOn := filepath.Join(dir, "on.glb")
	if _, err := WriteMeshTerrainGLB(pOn, optsOn); err != nil {
		t.Fatalf("WriteMeshTerrainGLB(on): %v", err)
	}
	dOn, err := os.ReadFile(pOn)
	if err != nil {
		t.Fatalf("read on.glb: %v", err)
	}
	gOn, err := gltf.Load(dOn, nil)
	if err != nil {
		t.Fatalf("gltf.Load(on): %v", err)
	}
	if _, ok := gOn.Meshes[0].Primitives[0].Attributes["COLOR_0"]; !ok {
		t.Fatalf("expected COLOR_0 when BiomeColors=true")
	}

	optsOff := optsOn
	optsOff.BiomeColors = false
	pOff := filepath.Join(dir, "off.glb")
	repOff, err := WriteMeshTerrainGLB(pOff, optsOff)
	if err != nil {
		t.Fatalf("WriteMeshTerrainGLB(off): %v", err)
	}
	if repOff.BiomeColors {
		t.Fatalf("expected report BiomeColors=false")
	}
	dOff, err := os.ReadFile(pOff)
	if err != nil {
		t.Fatalf("read off.glb: %v", err)
	}
	gOff, err := gltf.Load(dOff, nil)
	if err != nil {
		t.Fatalf("gltf.Load(off): %v", err)
	}
	if _, ok := gOff.Meshes[0].Primitives[0].Attributes["COLOR_0"]; ok {
		t.Fatalf("did not expect COLOR_0 when BiomeColors=false")
	}
}

func TestMeshTerrainSkirt(t *testing.T) {
	optsNoSkirt := DefaultMeshTerrainOptions()
	optsNoSkirt.Segs = 16
	optsNoSkirt.SkirtDepth = 0
	_, repNoSkirt, err := BuildMeshTerrain(optsNoSkirt)
	if err != nil {
		t.Fatalf("BuildMeshTerrain(no skirt): %v", err)
	}

	optsSkirt := optsNoSkirt
	optsSkirt.SkirtDepth = 1.0
	builtSkirt, repSkirt, err := BuildMeshTerrain(optsSkirt)
	if err != nil {
		t.Fatalf("BuildMeshTerrain(skirt): %v", err)
	}

	wantAddedTris := 4 * optsSkirt.Segs * 2
	if repSkirt.Triangles != repNoSkirt.Triangles+wantAddedTris {
		t.Fatalf("expected %d triangles with skirt (+%d), got %d", repNoSkirt.Triangles+wantAddedTris, wantAddedTris, repSkirt.Triangles)
	}

	minVertY := float32(1e9)
	for _, p := range builtSkirt.Drawables[0].Parts[0].Mesh.Positions {
		if p.Y < minVertY {
			minVertY = p.Y
		}
	}
	if math.Abs(float64(minVertY)+1.0) > 1e-5 {
		t.Fatalf("expected skirt bottom at Y=-1.0, got minVertY=%g", minVertY)
	}
}

func TestMeshTerrainDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshTerrainOptions()
	opts.Preset = "mountains"
	opts.Segs = 20
	opts.Seed = 12345
	opts.SkirtDepth = 0.5

	p1 := filepath.Join(dir, "a.glb")
	p2 := filepath.Join(dir, "b.glb")
	if _, err := WriteMeshTerrainGLB(p1, opts); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := WriteMeshTerrainGLB(p2, opts); err != nil {
		t.Fatalf("write b: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("same seed should produce byte-identical GLB output")
	}

	optsDiff := opts
	optsDiff.Seed = 99999
	p3 := filepath.Join(dir, "c.glb")
	if _, err := WriteMeshTerrainGLB(p3, optsDiff); err != nil {
		t.Fatalf("write c: %v", err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("different seeds should produce different GLB output")
	}
}

func TestMeshTerrainInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshTerrainOptions)
	}{
		{"bad preset", func(o *MeshTerrainOptions) { o.Preset = "volcano" }},
		{"zero width", func(o *MeshTerrainOptions) { o.Width = 0 }},
		{"negative depth", func(o *MeshTerrainOptions) { o.Depth = -5 }},
		{"nan height", func(o *MeshTerrainOptions) { o.Height = math.NaN() }},
		{"segs too small", func(o *MeshTerrainOptions) { o.Segs = 3 }},
		{"segs too large", func(o *MeshTerrainOptions) { o.Segs = 257 }},
		{"zero freq", func(o *MeshTerrainOptions) { o.Frequency = 0 }},
		{"octaves too small", func(o *MeshTerrainOptions) { o.Octaves = 0 }},
		{"octaves too large", func(o *MeshTerrainOptions) { o.Octaves = 9 }},
		{"negative skirt", func(o *MeshTerrainOptions) { o.SkirtDepth = -0.5 }},
		{"zero uv-tile", func(o *MeshTerrainOptions) { o.UVTile = 0 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTerrainOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshTerrain(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTerrainGLB("   ", DefaultMeshTerrainOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
