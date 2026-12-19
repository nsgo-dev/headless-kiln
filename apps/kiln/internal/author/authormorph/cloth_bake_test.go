package authormorph

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestClothGrid builds a subdivided vertical cloth sheet in the XY plane
// spanning x in [0, w], y in [0, h], z = 0, optionally with COLOR_0 vertex colors.
func makeTestClothGrid(t *testing.T, nx, ny int, w, h float32, vcolorFn func(ix, iy int) math3d.Vec4) *scenemodel.Built {
	t.Helper()
	nVerts := (nx + 1) * (ny + 1)
	positions := make([]math3d.Vec3, 0, nVerts)
	normals := make([]math3d.Vec3, 0, nVerts)
	uvs := make([]math3d.Vec2, 0, nVerts)
	var vcolors []math3d.Vec4
	if vcolorFn != nil {
		vcolors = make([]math3d.Vec4, 0, nVerts)
	}
	for iy := range ny + 1 {
		v := float32(iy) / float32(ny)
		for ix := range nx + 1 {
			u := float32(ix) / float32(nx)
			positions = append(positions, math3d.Vec3{X: u * w, Y: v * h, Z: 0})
			normals = append(normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
			uvs = append(uvs, math3d.Vec2{X: u, Y: v})
			if vcolorFn != nil {
				vcolors = append(vcolors, vcolorFn(ix, iy))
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
	node := scene3d.NewNode("banner")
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
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"banner": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "banner",
			Parts: []scenemodel.Part{{
				Mesh:         mesh,
				MeshID:       1,
				MaterialID:   1,
				Material:     scenemodel.Material{BaseColor: math3d.Vec4{X: 0.7, Y: 0.2, Z: 0.2, W: 1}, Roughness: 0.8},
				VertexColors: vcolors,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

type clothTestGLBDoc struct {
	Meshes []struct {
		Primitives []struct {
			Targets []map[string]int `json:"targets"`
		} `json:"primitives"`
		Weights []float64 `json:"weights"`
		Extras  struct {
			TargetNames []string `json:"targetNames"`
		} `json:"extras"`
	} `json:"meshes"`
	Animations []struct {
		Name     string `json:"name"`
		Channels []struct {
			Sampler int `json:"sampler"`
			Target  struct {
				Node *int   `json:"node"`
				Path string `json:"path"`
			} `json:"target"`
		} `json:"channels"`
		Samplers []struct {
			Input         int    `json:"input"`
			Interpolation string `json:"interpolation"`
			Output        int    `json:"output"`
		} `json:"samplers"`
	} `json:"animations"`
}

func parseTestGLBJSON(t *testing.T, glb []byte) clothTestGLBDoc {
	t.Helper()
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 {
		t.Fatalf("invalid GLB header")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	var doc clothTestGLBDoc
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatalf("unmarshal GLB JSON: %v", err)
	}
	return doc
}

func TestBakeClothCacheMorphWindPinAndLoop(t *testing.T) {
	built := makeTestClothGrid(t, 6, 6, 1.2, 1.0, nil)
	warmup := 8
	res, err := BakeClothCache(built, ClothBakeOptions{
		Name:   "flag",
		Wind:   [3]float64{4.0, 0.2, 1.5},
		Pin:    ClothBakePinLeft,
		Frames: 12,
		FPS:    24,
		Warmup: &warmup,
		Loop:   true,
		Format: ClothBakeFormatMorph,
		Seed:   42,
	})
	if err != nil {
		t.Fatalf("BakeClothCache: %v", err)
	}
	if res.Stats.PinnedParticles != 7 {
		t.Fatalf("expected 7 pinned particles along left edge, got %d", res.Stats.PinnedParticles)
	}
	if res.Stats.MaxDisplacement < 0.05 {
		t.Fatalf("expected free vertices to displace under wind, maxDisplacement=%v", res.Stats.MaxDisplacement)
	}
	if res.Stats.LoopEndError > 1e-6 {
		t.Fatalf("expected seamless loop continuity (error ~0), got %v", res.Stats.LoopEndError)
	}
	if res.Stats.MorphTargets != 12 {
		t.Fatalf("expected 12 morph targets, got %d", res.Stats.MorphTargets)
	}

	// Verify GLB morph targets & weights animation channel.
	doc := parseTestGLBJSON(t, res.GLB)
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected GLB mesh count: %d", len(doc.Meshes))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Targets) != 12 {
		t.Fatalf("expected 12 GLB morph targets, got %d", len(prim.Targets))
	}
	names := doc.Meshes[0].Extras.TargetNames
	if len(names) != 12 || names[0] != "cloth_frame_000" || names[11] != "cloth_frame_011" {
		t.Fatalf("unexpected targetNames: %v", names)
	}
	if len(doc.Animations) != 1 {
		t.Fatalf("expected 1 animation, got %d", len(doc.Animations))
	}
	if len(doc.Animations[0].Channels) != 1 || doc.Animations[0].Channels[0].Target.Path != "weights" {
		t.Fatalf("expected weights animation channel, got %+v", doc.Animations[0].Channels)
	}

	// Load back via gltf package to verify pinned vertices stay stationary and frame 0 == frame 11.
	loaded, err := gltf.Load(res.GLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked morph GLB: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Meshes[0].Primitives) == 0 {
		t.Fatalf("loaded GLB missing mesh primitive")
	}
	mp := loaded.Meshes[0].Primitives[0]
	if len(mp.Targets) != 12 {
		t.Fatalf("loaded morph targets = %d, want 12", len(mp.Targets))
	}
	// Left edge vertices (ix == 0, every stride=7) must have zero position delta in every frame.
	for fi, mt := range mp.Targets {
		for iy := range 7 {
			vi := iy * 7
			d := mt.Positions[vi]
			mag := math.Sqrt(float64(d.X*d.X + d.Y*d.Y + d.Z*d.Z))
			if mag > 1e-5 {
				t.Fatalf("pinned vertex %d moved in frame %d: delta=%v", vi, fi, d)
			}
		}
	}
	// Frame 0 and Frame 11 must match closely due to -loop.
	first := mp.Targets[0].Positions
	last := mp.Targets[11].Positions
	for vi := range first {
		diff := first[vi].Sub(last[vi])
		if diff.Len() > 1e-4 {
			t.Fatalf("loop seam mismatch at vert %d: diff=%v", vi, diff)
		}
	}
}

func TestBakeClothCacheVertexColorPinAuto(t *testing.T) {
	// Paint COLOR_0.R = 0 on top row (iy == 5), 1 everywhere else.
	built := makeTestClothGrid(t, 5, 5, 1.0, 1.0, func(ix, iy int) math3d.Vec4 {
		if iy == 5 {
			return math3d.Vec4{X: 0, Y: 0, Z: 0, W: 1}
		}
		return math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	})
	warmup := 4
	res, err := BakeClothCache(built, ClothBakeOptions{
		Name:   "vcolor_banner",
		Wind:   [3]float64{0, 0, 3.0},
		Pin:    ClothBakePinAuto,
		Frames: 8,
		FPS:    24,
		Warmup: &warmup,
		Format: ClothBakeFormatMorph,
	})
	if err != nil {
		t.Fatalf("BakeClothCache vcolor: %v", err)
	}
	if res.Stats.Pin != string(ClothBakePinVColor) {
		t.Fatalf("expected auto pin mode to pick vcolor, got %q", res.Stats.Pin)
	}
	if res.Stats.PinnedParticles != 6 {
		t.Fatalf("expected 6 pinned particles from COLOR_0.R==0, got %d", res.Stats.PinnedParticles)
	}
	if res.Stats.MaxDisplacement < 0.02 {
		t.Fatalf("expected free vertices to displace, got %v", res.Stats.MaxDisplacement)
	}
}

func TestBakeClothCachePinModes(t *testing.T) {
	built := makeTestClothGrid(t, 4, 4, 1.0, 1.0, nil)
	warmup := 2
	cases := []struct {
		mode       ClothBakePinMode
		wantPinned int
	}{
		{ClothBakePinTop, 5},
		{ClothBakePinBottom, 5},
		{ClothBakePinLeft, 5},
		{ClothBakePinRight, 5},
		{ClothBakePinCorners, 4},
	}
	for _, tc := range cases {
		res, err := BakeClothCache(built, ClothBakeOptions{
			Name:   "grid",
			Wind:   [3]float64{2, 0, 1},
			Pin:    tc.mode,
			Frames: 4,
			FPS:    24,
			Warmup: &warmup,
			Format: ClothBakeFormatMorph,
		})
		if err != nil {
			t.Fatalf("pin %s: %v", tc.mode, err)
		}
		if res.Stats.PinnedParticles != tc.wantPinned {
			t.Fatalf("pin %s: pinned=%d, want %d", tc.mode, res.Stats.PinnedParticles, tc.wantPinned)
		}
	}
}

func TestBakeClothCacheVATOutputAndDeterminism(t *testing.T) {
	built := makeTestClothGrid(t, 5, 5, 1.0, 1.0, nil)
	warmup := 6
	opts := ClothBakeOptions{
		Name:   "curtain",
		Wind:   [3]float64{1.5, 0, 2.5},
		Pin:    ClothBakePinTop,
		Frames: 10,
		FPS:    30,
		Warmup: &warmup,
		Loop:   true,
		Format: ClothBakeFormatVAT,
		Seed:   7,
	}

	res1, err := BakeClothCache(built, opts)
	if err != nil {
		t.Fatalf("BakeClothCache VAT run 1: %v", err)
	}
	res2, err := BakeClothCache(built, opts)
	if err != nil {
		t.Fatalf("BakeClothCache VAT run 2: %v", err)
	}

	if res1.VATMetadata == nil || res1.PositionImage == nil || res1.NormalImage == nil {
		t.Fatalf("expected VAT metadata and images")
	}
	meta := res1.VATMetadata
	if meta.VertexCount != 36 || meta.Frames != 10 || meta.FPS != 30 || !meta.Loop {
		t.Fatalf("unexpected VAT metadata: %+v", meta)
	}
	if meta.TexWidth != 36 || meta.TexHeight != 10 {
		t.Fatalf("expected 36x10 VAT texture, got %dx%d", meta.TexWidth, meta.TexHeight)
	}
	if res1.PositionImage.Bounds().Dx() != 36 || res1.PositionImage.Bounds().Dy() != 10 {
		t.Fatalf("unexpected pos image bounds: %v", res1.PositionImage.Bounds())
	}
	if res1.NormalImage.Bounds().Dx() != 36 || res1.NormalImage.Bounds().Dy() != 10 {
		t.Fatalf("unexpected norm image bounds: %v", res1.NormalImage.Bounds())
	}
	if meta.PosTexture != "vat_pos.png" || meta.NormTexture != "vat_norm.png" {
		t.Fatalf("unexpected VAT texture names: %+v", meta)
	}

	// Determinism: identical GLB and PNG bytes across runs.
	if !bytes.Equal(res1.GLB, res2.GLB) {
		t.Fatalf("VAT GLB output is not deterministic")
	}
	var p1, p2 bytes.Buffer
	if err := png.Encode(&p1, res1.PositionImage); err != nil {
		t.Fatalf("encode pos1: %v", err)
	}
	if err := png.Encode(&p2, res2.PositionImage); err != nil {
		t.Fatalf("encode pos2: %v", err)
	}
	if !bytes.Equal(p1.Bytes(), p2.Bytes()) {
		t.Fatalf("VAT position PNG is not deterministic")
	}
}
