package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mlmpMakeCubeBuilt() *scenemodel.Built {
	h := float32(0.5)
	s := float32(0.57735027)
	// 8 shared vertices with distinct TEXCOORD_0 values so we can verify both seam splitting and UV0 preservation.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -h, Y: -h, Z: -h},
			{X: +h, Y: -h, Z: -h},
			{X: +h, Y: +h, Z: -h},
			{X: -h, Y: +h, Z: -h},
			{X: -h, Y: -h, Z: +h},
			{X: +h, Y: -h, Z: +h},
			{X: +h, Y: +h, Z: +h},
			{X: -h, Y: +h, Z: +h},
		},
		Normals: []math3d.Vec3{
			{X: -s, Y: -s, Z: -s},
			{X: +s, Y: -s, Z: -s},
			{X: +s, Y: +s, Z: -s},
			{X: -s, Y: +s, Z: -s},
			{X: -s, Y: -s, Z: +s},
			{X: +s, Y: -s, Z: +s},
			{X: +s, Y: +s, Z: +s},
			{X: -s, Y: +s, Z: +s},
		},
		UVs: []math3d.Vec2{
			{X: 0.11, Y: 0.12},
			{X: 0.21, Y: 0.22},
			{X: 0.31, Y: 0.32},
			{X: 0.41, Y: 0.42},
			{X: 0.51, Y: 0.52},
			{X: 0.61, Y: 0.62},
			{X: 0.71, Y: 0.72},
			{X: 0.81, Y: 0.82},
		},
		Indices: []uint32{
			4, 5, 6, 4, 6, 7, // +Z
			1, 0, 3, 1, 3, 2, // -Z
			5, 1, 2, 5, 2, 6, // +X
			0, 4, 7, 0, 7, 3, // -X
			7, 6, 2, 7, 2, 3, // +Y
			0, 1, 5, 0, 5, 4, // -Y
		},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func mlmpMakeIcosphereBuilt(subdivisions int) *scenemodel.Built {
	t := (1.0 + math.Sqrt(5.0)) / 2.0
	verts := [][3]float64{
		{-1, t, 0}, {1, t, 0}, {-1, -t, 0}, {1, -t, 0},
		{0, -1, t}, {0, 1, t}, {0, -1, -t}, {0, 1, -t},
		{t, 0, -1}, {t, 0, 1}, {-t, 0, -1}, {-t, 0, 1},
	}
	norm := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	for i := range verts {
		verts[i] = norm(verts[i])
	}
	faces := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	for s := 0; s < subdivisions; s++ {
		midCache := make(map[[2]int]int)
		getMid := func(a, b int) int {
			if a > b {
				a, b = b, a
			}
			k := [2]int{a, b}
			if idx, ok := midCache[k]; ok {
				return idx
			}
			va, vb := verts[a], verts[b]
			m := norm([3]float64{0.5 * (va[0] + vb[0]), 0.5 * (va[1] + vb[1]), 0.5 * (va[2] + vb[2])})
			idx := len(verts)
			verts = append(verts, m)
			midCache[k] = idx
			return idx
		}
		nextFaces := make([][3]int, 0, len(faces)*4)
		for _, f := range faces {
			a := getMid(f[0], f[1])
			b := getMid(f[1], f[2])
			c := getMid(f[2], f[0])
			nextFaces = append(nextFaces,
				[3]int{f[0], a, c},
				[3]int{f[1], b, a},
				[3]int{f[2], c, b},
				[3]int{a, b, c},
			)
		}
		faces = nextFaces
	}

	pos := make([]math3d.Vec3, len(verts))
	nrm := make([]math3d.Vec3, len(verts))
	for i, v := range verts {
		vec := math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		pos[i] = vec
		nrm[i] = vec
	}
	idx := make([]uint32, 0, len(faces)*3)
	for _, f := range faces {
		idx = append(idx, uint32(f[0]), uint32(f[1]), uint32(f[2]))
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("sphere")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sphere": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "sphere",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: pos,
							Normals:   nrm,
							Indices:   idx,
						},
						MeshID:     0,
						MaterialID: 0,
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

type mlmpTestAABB struct {
	minU, minV, maxU, maxV float64
}

func mlmpExtractIslandAABBs(m *render3d.Mesh, uvs []math3d.Vec2) []mlmpTestAABB {
	n := len(uvs)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		a, b, c := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
		union(a, b)
		union(b, c)
	}
	boxes := make(map[int]*mlmpTestAABB)
	for i := 0; i < n; i++ {
		r := find(i)
		u, v := float64(uvs[i].X), float64(uvs[i].Y)
		b, ok := boxes[r]
		if !ok {
			boxes[r] = &mlmpTestAABB{minU: u, minV: v, maxU: u, maxV: v}
		} else {
			if u < b.minU {
				b.minU = u
			}
			if u > b.maxU {
				b.maxU = u
			}
			if v < b.minV {
				b.minV = v
			}
			if v > b.maxV {
				b.maxV = v
			}
		}
	}
	out := make([]mlmpTestAABB, 0, len(boxes))
	for _, b := range boxes {
		out = append(out, *b)
	}
	return out
}

func TestMeshLightmapUnitCube(t *testing.T) {
	b := mlmpMakeCubeBuilt()
	origMesh := b.Drawables[0].Parts[0].Mesh
	// Map original 3D position -> expected TEXCOORD_0 to verify preservation after seam splitting.
	posToUV0 := make(map[math3d.Vec3]math3d.Vec2, len(origMesh.Positions))
	for i, p := range origMesh.Positions {
		posToUV0[p] = origMesh.UVs[i]
	}

	opts := DefaultMeshLightmapOptions()
	rep, err := BuildMeshLightmapBuilt(b, opts)
	if err != nil {
		t.Fatalf("BuildMeshLightmapBuilt: %v", err)
	}

	if rep.ChartCount != 6 {
		t.Fatalf("ChartCount = %d, want 6", rep.ChartCount)
	}
	if rep.Triangles != 12 {
		t.Fatalf("Triangles = %d, want 12", rep.Triangles)
	}
	if rep.Vertices != 24 {
		t.Fatalf("Vertices = %d, want 24 (6 split faces x 4 verts)", rep.Vertices)
	}
	if rep.UVChannel != 1 || rep.Resolution != 512 || rep.PadPixels != 4 || rep.AngleLimit != 66 {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if rep.Coverage <= 0.4 || rep.Coverage > 1.0 {
		t.Fatalf("unexpected coverage: %v", rep.Coverage)
	}
	if rep.TexelDensity <= 0 {
		t.Fatalf("expected positive TexelDensity, got %v", rep.TexelDensity)
	}

	m := &b.Drawables[0].Parts[0].Mesh
	if len(m.UV2s) != len(m.Positions) {
		t.Fatalf("UV2s len = %d, want %d", len(m.UV2s), len(m.Positions))
	}
	if len(m.UVs) != len(m.Positions) {
		t.Fatalf("UVs len = %d, want %d", len(m.UVs), len(m.Positions))
	}

	// Verify TEXCOORD_0 preserved intact at every vertex and TEXCOORD_1 strictly inside (0, 1).
	for i, p := range m.Positions {
		wantUV0, ok := posToUV0[p]
		if !ok {
			t.Fatalf("unexpected vertex position %v", p)
		}
		if m.UVs[i] != wantUV0 {
			t.Fatalf("vertex %d TEXCOORD_0 modified: got %v, want %v", i, m.UVs[i], wantUV0)
		}
		uv2 := m.UV2s[i]
		if uv2.X <= 0 || uv2.X >= 1 || uv2.Y <= 0 || uv2.Y >= 1 {
			t.Fatalf("vertex %d TEXCOORD_1 out of strict (0,1)^2: %v", i, uv2)
		}
	}

	// Verify 6 UV2 islands with zero AABB overlap.
	boxes := mlmpExtractIslandAABBs(m, m.UV2s)
	if len(boxes) != 6 {
		t.Fatalf("UV2 island count = %d, want 6", len(boxes))
	}
	const tol = 1e-6
	for i := 0; i < len(boxes); i++ {
		for j := i + 1; j < len(boxes); j++ {
			a, c := boxes[i], boxes[j]
			overlapU := a.minU < c.maxU-tol && c.minU < a.maxU-tol
			overlapV := a.minV < c.maxV-tol && c.minV < a.maxV-tol
			if overlapU && overlapV {
				t.Fatalf("chart %d %+v overlaps chart %d %+v", i, a, j, c)
			}
		}
	}
}

func TestMeshLightmapAngleLimitSphere(t *testing.T) {
	b30 := mlmpMakeIcosphereBuilt(2)
	opts30 := DefaultMeshLightmapOptions()
	opts30.AngleLimit = 30
	rep30, err := BuildMeshLightmapBuilt(b30, opts30)
	if err != nil {
		t.Fatalf("angle=30 failed: %v", err)
	}

	b85 := mlmpMakeIcosphereBuilt(2)
	opts85 := DefaultMeshLightmapOptions()
	opts85.AngleLimit = 85
	rep85, err := BuildMeshLightmapBuilt(b85, opts85)
	if err != nil {
		t.Fatalf("angle=85 failed: %v", err)
	}

	if rep30.ChartCount <= rep85.ChartCount {
		t.Fatalf("expected smaller angle (30) to produce more charts than larger angle (85): got %d vs %d", rep30.ChartCount, rep85.ChartCount)
	}
	if rep30.UVMin[0] < 0 || rep30.UVMin[1] < 0 || rep30.UVMax[0] > 1 || rep30.UVMax[1] > 1 {
		t.Fatalf("angle=30 UVs out of [0,1]: min=%v max=%v", rep30.UVMin, rep30.UVMax)
	}
	if rep85.UVMin[0] < 0 || rep85.UVMin[1] < 0 || rep85.UVMax[0] > 1 || rep85.UVMax[1] > 1 {
		t.Fatalf("angle=85 UVs out of [0,1]: min=%v max=%v", rep85.UVMin, rep85.UVMax)
	}
}

func TestMeshLightmapUVChannel0(t *testing.T) {
	b := mlmpMakeCubeBuilt()
	opts := DefaultMeshLightmapOptions()
	opts.UVChannel = 0
	rep, err := BuildMeshLightmapBuilt(b, opts)
	if err != nil {
		t.Fatalf("BuildMeshLightmapBuilt channel=0: %v", err)
	}
	if rep.UVChannel != 0 || rep.ChartCount != 6 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	m := &b.Drawables[0].Parts[0].Mesh
	if len(m.UV2s) != 0 {
		t.Fatalf("expected UV2s to remain empty when UVChannel=0, got %d", len(m.UV2s))
	}
	boxes := mlmpExtractIslandAABBs(m, m.UVs)
	if len(boxes) != 6 {
		t.Fatalf("UV0 island count = %d, want 6", len(boxes))
	}
	for i, uv := range m.UVs {
		if uv.X <= 0 || uv.X >= 1 || uv.Y <= 0 || uv.Y >= 1 {
			t.Fatalf("vertex %d UV0 out of (0,1): %v", i, uv)
		}
	}
}

func TestMeshLightmapPadPixelsMargin(t *testing.T) {
	bNoPad := mlmpMakeCubeBuilt()
	optsNoPad := DefaultMeshLightmapOptions()
	optsNoPad.Resolution = 256
	optsNoPad.PadPixels = 0
	repNoPad, err := BuildMeshLightmapBuilt(bNoPad, optsNoPad)
	if err != nil {
		t.Fatalf("pad=0: %v", err)
	}

	bPad := mlmpMakeCubeBuilt()
	optsPad := DefaultMeshLightmapOptions()
	optsPad.Resolution = 256
	optsPad.PadPixels = 16
	repPad, err := BuildMeshLightmapBuilt(bPad, optsPad)
	if err != nil {
		t.Fatalf("pad=16: %v", err)
	}

	if repPad.Coverage >= repNoPad.Coverage {
		t.Fatalf("expected larger padding to reduce coverage: pad=16 (%v) >= pad=0 (%v)", repPad.Coverage, repNoPad.Coverage)
	}
	if repPad.TexelDensity >= repNoPad.TexelDensity {
		t.Fatalf("expected larger padding to reduce texel density: pad=16 (%v) >= pad=0 (%v)", repPad.TexelDensity, repNoPad.TexelDensity)
	}

	margin := float64(optsPad.PadPixels) / float64(optsPad.Resolution)
	halfPad := 0.5 * margin
	if repPad.UVMin[0] < halfPad-1e-5 || repPad.UVMin[1] < halfPad-1e-5 {
		t.Fatalf("expected UVMin >= %v, got %v", halfPad, repPad.UVMin)
	}
	if repPad.UVMax[0] > 1.0-halfPad+1e-5 || repPad.UVMax[1] > 1.0-halfPad+1e-5 {
		t.Fatalf("expected UVMax <= %v, got %v", 1.0-halfPad, repPad.UVMax)
	}

	boxes := mlmpExtractIslandAABBs(&bPad.Drawables[0].Parts[0].Mesh, bPad.Drawables[0].Parts[0].Mesh.UV2s)
	for i := 0; i < len(boxes); i++ {
		for j := i + 1; j < len(boxes); j++ {
			a, c := boxes[i], boxes[j]
			gapU := math.Max(c.minU-a.maxU, a.minU-c.maxU)
			gapV := math.Max(c.minV-a.maxV, a.minV-c.maxV)
			sep := math.Max(gapU, gapV)
			if sep < margin-1e-5 {
				t.Fatalf("charts %d and %d separated by %v, want >= margin %v", i, j, sep, margin)
			}
		}
	}
}

func TestMeshLightmapDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	out1 := filepath.Join(dir, "cube_lm1.glb")
	out2 := filepath.Join(dir, "cube_lm2.glb")

	glbIn, _, err := sceneexportglb.ExportGLB(mlmpMakeCubeBuilt(), nil)
	if err != nil {
		t.Fatalf("export input glb: %v", err)
	}
	if err := os.WriteFile(inPath, glbIn, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshLightmapOptions()
	rep1, err := BuildMeshLightmapGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("BuildMeshLightmapGLB #1: %v", err)
	}
	rep2, err := BuildMeshLightmapGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("BuildMeshLightmapGLB #2: %v", err)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output: len1=%d len2=%d", len(b1), len(b2))
	}
	if rep1.ChartCount != rep2.ChartCount || rep1.Coverage != rep2.Coverage || rep1.TexelDensity != rep2.TexelDensity {
		t.Fatalf("report mismatch between deterministic runs: %+v vs %+v", rep1, rep2)
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("decode output glb: %v", err)
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("output glb missing mesh primitive")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != 24 {
		t.Fatalf("reloaded TEXCOORD_0 len = %d, want 24", len(prim.TexCoords0))
	}
	if len(prim.TexCoords1) != 24 {
		t.Fatalf("reloaded TEXCOORD_1 len = %d, want 24", len(prim.TexCoords1))
	}
	for i, uv := range prim.TexCoords1 {
		if uv.X <= 0 || uv.X >= 1 || uv.Y <= 0 || uv.Y >= 1 {
			t.Fatalf("reloaded TEXCOORD_1[%d] out of (0,1): %v", i, uv)
		}
	}
}

func TestMeshLightmapInvalidOptions(t *testing.T) {
	b := mlmpMakeCubeBuilt()

	if _, err := BuildMeshLightmapBuilt(nil, DefaultMeshLightmapOptions()); err == nil {
		t.Fatal("expected error for nil built")
	}

	cases := []struct {
		name string
		mod  func(*MeshLightmapOptions)
	}{
		{"uv-channel=-1", func(o *MeshLightmapOptions) { o.UVChannel = -1 }},
		{"uv-channel=2", func(o *MeshLightmapOptions) { o.UVChannel = 2 }},
		{"angle=0", func(o *MeshLightmapOptions) { o.AngleLimit = 0 }},
		{"angle=180", func(o *MeshLightmapOptions) { o.AngleLimit = 180 }},
		{"angle=NaN", func(o *MeshLightmapOptions) { o.AngleLimit = math.NaN() }},
		{"resolution=8", func(o *MeshLightmapOptions) { o.Resolution = 8 }},
		{"resolution=32768", func(o *MeshLightmapOptions) { o.Resolution = 32768 }},
		{"pad=-1", func(o *MeshLightmapOptions) { o.PadPixels = -1 }},
		{"pad>=res/2", func(o *MeshLightmapOptions) { o.Resolution = 64; o.PadPixels = 32 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultMeshLightmapOptions()
			tc.mod(&o)
			if _, err := BuildMeshLightmapBuilt(b, o); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := BuildMeshLightmapGLB("", "out.glb", DefaultMeshLightmapOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := BuildMeshLightmapGLB("in.glb", "", DefaultMeshLightmapOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
