package sceneperf

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func streamTestTexture(name string, size int, c color.RGBA) *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return &scenemodel.Texture{Name: name, Image: img, Mipmaps: true}
}

// streamTestLevel is a row of ten 10 m floor tiles along +X, one per 10 m chunk: every tile samples its own copy of one shared 256 px normal map and a unique 128 px base colour, except tile 7, whose base colour is a unique 1024 px hero texture.
func streamTestLevel(t *testing.T) []PartitionChunk {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	for i := range 10 {
		base := streamTestTexture(fmt.Sprintf("tile%d", i), 128, color.RGBA{uint8(20 * i), 40, 60, 255})
		if i == 7 {
			base = streamTestTexture("hero", 1024, color.RGBA{200, 10, 10, 255})
		}
		mat := scenemodel.Material{
			Name:             fmt.Sprintf("tile%d", i),
			BaseColor:        math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
			BaseColorTexture: base,
			NormalTexture:    streamTestTexture("shared", 256, color.RGBA{128, 128, 255, 255}),
		}
		addQuadDrawable(root, b, fmt.Sprintf("tile%d", i), math3d.Vec3{X: float32(10*i + 5), Z: 5}, math3d.Vec3{X: 5, Y: 1, Z: 5}, uint32(i+1), mat, nil)
	}
	chunks, _, err := PartitionBuilt(b, PartitionOptions{ChunkSize: 10, Mode: PartitionMode2D})
	if err != nil {
		t.Fatalf("PartitionBuilt: %v", err)
	}
	if len(chunks) != 10 {
		t.Fatalf("got %d chunks, want 10", len(chunks))
	}
	return chunks
}

func bc7(size int) int64 {
	return mediatexpack.EstimateVRAMBytes(size, size, mediatexpack.TextureFormatBC7, true)
}

func TestStreamBudgetCountsSharedTexturesOnce(t *testing.T) {
	chunks := streamTestLevel(t)
	rep, err := StreamBudget(chunks, StreamBudgetOptions{Mode: PartitionMode2D, Radius: 10, Positions: []scenecore2.Vec{{5, 0, 5}}})
	if err != nil {
		t.Fatalf("StreamBudget: %v", err)
	}
	s := rep.Samples[0]
	if !reflect.DeepEqual(s.Chunks, []string{"chunk_0_0", "chunk_1_0"}) {
		t.Fatalf("resident chunks = %v, want chunk_0_0 and chunk_1_0", s.Chunks)
	}
	if s.Textures != 3 {
		t.Fatalf("resident textures = %d, want 3 (shared normal map once, two base colours)", s.Textures)
	}
	if want := bc7(256) + 2*bc7(128); s.TextureFullBytes != want {
		t.Fatalf("full texture bytes = %d, want %d", s.TextureFullBytes, want)
	}
	if rep.UniqueTextures != 11 {
		t.Fatalf("unique textures in level = %d, want 11", rep.UniqueTextures)
	}
	if rep.Format != mediatexpack.TextureFormatBC7 || rep.Target != PerfTargetDesktop {
		t.Fatalf("format %s target %s, want bc7 on desktop", rep.Format, rep.Target)
	}
	for _, tex := range rep.WorstTextures {
		if tex.Name == "shared" && tex.Chunks != 2 {
			t.Fatalf("shared texture resident in %d chunks, want 2", tex.Chunks)
		}
	}
}

func TestStreamBudgetCountsSharedMeshesOnce(t *testing.T) {
	mesh := makePartitionQuadMesh(2)
	chunk := func(id string, x float32) PartitionChunk {
		n := scene3d.NewNode(id)
		n.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: x}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		return PartitionChunk{
			Info: PartitionChunkInfo{ID: id},
			Built: &scenemodel.Built{Drawables: []*scenemodel.Drawable{{
				Node:  n,
				Parts: []scenemodel.Part{{Mesh: mesh}},
			}}},
		}
	}
	rep, err := StreamBudget([]PartitionChunk{chunk("a", 0), chunk("b", 4)}, StreamBudgetOptions{Mode: PartitionMode2D, Radius: 10, Positions: []scenecore2.Vec{{2, 0, 0}}})
	if err != nil {
		t.Fatalf("StreamBudget: %v", err)
	}
	s := rep.Samples[0]
	if len(s.Chunks) != 2 || s.Meshes != 1 || rep.UniqueMeshes != 1 {
		t.Fatalf("chunks %v, meshes %d, unique %d; want two chunks sharing one mesh", s.Chunks, s.Meshes, rep.UniqueMeshes)
	}
	if want := int64(perfMeshBufferBytes(mesh)); s.MeshBytes != want {
		t.Fatalf("mesh bytes = %d, want %d", s.MeshBytes, want)
	}
	if s.Triangles != 4 {
		t.Fatalf("triangles = %d, want 4 drawn", s.Triangles)
	}
}

func TestStreamBudgetMipDropsWithDistance(t *testing.T) {
	chunks := streamTestLevel(t)
	pxAt1m := float64(DefaultStreamHeight) / 2 / math.Tan(DefaultStreamFOVDeg*math.Pi/360)
	// The hero tile spans x 70..80, z 0..10; the camera stands 1.7 m over (5, 0, 5).
	dist := math.Hypot(65, DefaultStreamEyeHeight)
	// A 10 m tile under 0..1 UVs holds 1024/10 texels per metre.
	wantFar := int(math.Floor(math.Log2(102.4 * dist / pxAt1m)))
	if wantFar < 1 {
		t.Fatalf("test setup: hero should need a reduced mip far away, got %d", wantFar)
	}

	mips := func(pos scenecore2.Vec) map[string]int {
		rep, err := StreamBudget(chunks, StreamBudgetOptions{Mode: PartitionMode2D, Radius: 200, Positions: []scenecore2.Vec{pos}, EyeHeight: DefaultStreamEyeHeight})
		if err != nil {
			t.Fatalf("StreamBudget: %v", err)
		}
		out := map[string]int{}
		for _, tex := range rep.WorstTextures {
			out[tex.Name] = tex.Mip
		}
		return out
	}
	far := mips(scenecore2.Vec{5, 0, 5})
	if far["hero"] != wantFar {
		t.Fatalf("hero mip from 65 m = %d, want %d", far["hero"], wantFar)
	}
	if far["tile0"] != 0 || far["shared"] != 0 {
		t.Fatalf("textures under the camera need mip 0, got tile0 %d shared %d", far["tile0"], far["shared"])
	}
	if near := mips(scenecore2.Vec{75, 0, 5}); near["hero"] != 0 {
		t.Fatalf("standing on the hero tile: hero mip %d, want 0", near["hero"])
	}

	// The same density needs coarser mips further away and never fewer.
	prev := 0
	for _, d := range []float64{1, 5, 10, 20, 40, 80, 160, 320, 1e5} {
		m := streamRequiredMip(1024, 1024, 0.1, d, pxAt1m)
		if m < prev {
			t.Fatalf("mip at %v m = %d, below %d nearer", d, m, prev)
		}
		prev = m
	}
	if prev != 10 {
		t.Fatalf("mip far away = %d, want the 1x1 level 10", prev)
	}
	if m := streamRequiredMip(1024, 1024, 0, 1000, pxAt1m); m != 0 {
		t.Fatalf("unknown texel density must keep mip 0, got %d", m)
	}
}

func TestStreamBudgetWorstPositionAndBudgetFlags(t *testing.T) {
	chunks := streamTestLevel(t)
	path := SamplePolyline([]scenecore2.Vec{{5, 0, 5}, {95, 0, 5}}, 10)
	if len(path) != 10 {
		t.Fatalf("path samples = %d, want 10", len(path))
	}
	rep, err := StreamBudget(chunks, StreamBudgetOptions{Mode: PartitionMode2D, Radius: 10, Positions: path})
	if err != nil {
		t.Fatalf("StreamBudget: %v", err)
	}
	// Samples 6, 7 and 8 all load the hero tile; the first of equal totals is the worst.
	if rep.Worst != 6 || !slices.Contains(rep.Samples[rep.Worst].Chunks, "chunk_7_0") {
		t.Fatalf("worst sample = %d with chunks %v, want 6, beside the hero tile", rep.Worst, rep.Samples[rep.Worst].Chunks)
	}
	if rep.WorstTextures[0].Name != "hero" || rep.WorstTextures[0].Mip != 0 {
		t.Fatalf("largest texture at the worst position = %+v, want hero at mip 0", rep.WorstTextures[0])
	}
	if rep.PeakStreamedMB > rep.PeakFullMB || rep.PeakFullMB > rep.LevelFullMB {
		t.Fatalf("streamed %v <= full %v <= level %v must hold", rep.PeakStreamedMB, rep.PeakFullMB, rep.LevelFullMB)
	}
	if !rep.Passed || rep.Status != PerfStatusOK || rep.OverBudget != 0 || rep.BudgetMB != 2048 {
		t.Fatalf("desktop budget: status %s passed %v over %d budget %v", rep.Status, rep.Passed, rep.OverBudget, rep.BudgetMB)
	}

	// A budget between the hero chunks' total and everyone else's flags exactly the positions that load the hero tile.
	limit := (rep.Samples[5].StreamedMB + rep.PeakStreamedMB) / 2
	tight, err := StreamBudget(chunks, StreamBudgetOptions{Mode: PartitionMode2D, Radius: 10, Positions: path, Target: PerfTargetMobile, MaxVRAMMB: limit})
	if err != nil {
		t.Fatalf("StreamBudget: %v", err)
	}
	if tight.Passed || tight.Status != PerfStatusFail || tight.Format != mediatexpack.TextureFormatASTC4 {
		t.Fatalf("tight budget: status %s passed %v format %s", tight.Status, tight.Passed, tight.Format)
	}
	var over []int
	for _, s := range tight.Samples {
		if s.OverBudget {
			over = append(over, s.Index)
		}
	}
	if !reflect.DeepEqual(over, []int{6, 7, 8}) || tight.OverBudget != 3 {
		t.Fatalf("over-budget samples = %v (count %d), want 6, 7 and 8 beside the hero tile", over, tight.OverBudget)
	}
}

func TestStreamBudgetDefaultsToChunkCentresAndIsDeterministic(t *testing.T) {
	opts := StreamBudgetOptions{Mode: PartitionMode2D, Radius: 15, Target: PerfTargetMobile}
	a, err := StreamBudget(streamTestLevel(t), opts)
	if err != nil {
		t.Fatalf("StreamBudget: %v", err)
	}
	b, err := StreamBudget(streamTestLevel(t), opts)
	if err != nil {
		t.Fatalf("StreamBudget: %v", err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs over the same level differ")
	}
	if len(a.Samples) != 10 || a.Samples[3].Position != (scenecore2.Vec{35, 0, 5}) {
		t.Fatalf("default samples: %d, fourth at %v; want one per chunk at its floor centre", len(a.Samples), a.Samples[3].Position)
	}
}

func TestSamplePolyline(t *testing.T) {
	got := SamplePolyline([]scenecore2.Vec{{0, 0, 0}, {3, 0, 0}, {3, 0, 4}}, 2)
	want := []scenecore2.Vec{{0, 0, 0}, {2, 0, 0}, {3, 0, 1}, {3, 0, 3}, {3, 0, 4}}
	if len(got) != len(want) {
		t.Fatalf("samples = %v, want %v", got, want)
	}
	for i := range want {
		for k := range 3 {
			if math.Abs(got[i][k]-want[i][k]) > 1e-9 {
				t.Fatalf("samples = %v, want %v", got, want)
			}
		}
	}
	if got := SamplePolyline([]scenecore2.Vec{{1, 2, 3}}, 5); len(got) != 1 {
		t.Fatalf("one point gives %v", got)
	}
}

func TestStreamBudgetErrors(t *testing.T) {
	chunks := streamTestLevel(t)
	if _, err := StreamBudget(nil, StreamBudgetOptions{Radius: 1}); err == nil {
		t.Fatal("no chunks: want an error")
	}
	if _, err := StreamBudget(chunks, StreamBudgetOptions{}); err == nil {
		t.Fatal("zero radius: want an error")
	}
	if _, err := StreamBudget(chunks, StreamBudgetOptions{Radius: 1, FOVDeg: 190}); err == nil {
		t.Fatal("bad field of view: want an error")
	}
}
