package sceneimport

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// waveArchive is a quad under an Xform 2 m up, its far edge rising 1 m a frame over four frames at 24 fps, with normals, texture coordinates and a groom's curves beside it.
func waveArchive(frames int) *alembic.Archive {
	m := [16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 2, 0, 1}
	mesh := &alembic.PolyMesh{
		Name:      "waveShape",
		Triangles: []uint32{0, 1, 3, 0, 3, 2},
		N:         [][][3]float32{{{0, 1, 0}, {0, 1, 0}, {0, 1, 0}, {0, 1, 0}}},
		UV:        [][2]float32{{0, 0}, {1, 0}, {0, 1}, {1, 1}},
	}
	for f := range frames {
		h := float32(f)
		mesh.P = append(mesh.P, [][3]float32{{0, 0, 0}, {1, h, 0}, {0, 0, -1}, {1, h, -1}})
	}
	return &alembic.Archive{Application: "Kiln", Frames: frames, FPS: 24, Xforms: []*alembic.Xform{{
		Name:     "wave",
		Matrices: [][16]float64{m},
		Meshes:   []*alembic.PolyMesh{mesh},
		Curves:   []*alembic.Curves{{Name: "hair", Counts: []int32{2}, P: [][3]float32{{0, 0, 0}, {0, 1, 0}}, Widths: []float32{0.1, 0.1}}},
	}}}
}

func readArchive(t *testing.T, a *alembic.Archive) (*scenemodel.Built, []scenemodel.GLBAnimation, Report) {
	t.Helper()
	data, err := alembic.Encode(a)
	if err != nil {
		t.Fatal(err)
	}
	b, anims, rep, err := ReadAlembic(data)
	if err != nil {
		t.Fatal(err)
	}
	return b, anims, rep
}

// TestReadAlembicAnimated reads a moving cache as morph targets one per sample after the first, keyed one at a time by the clip at the samples' times, so the base plus each key's target is that sample's positions.
func TestReadAlembicAnimated(t *testing.T) {
	a := waveArchive(4)
	b, anims, rep := readArchive(t, a)
	if rep.Format != "alembic" || rep.Creator != "Kiln" || rep.Frames != 4 || rep.FPS != 24 || rep.Triangles != 2 || rep.Meshes != 1 || rep.MorphTargets != 3 || rep.Up != "+y" || rep.UnitScale != 1 {
		t.Fatalf("report %+v", rep)
	}
	if len(rep.Dropped) != 1 || rep.Dropped[0].Kind != "curves" || rep.Dropped[0].Target != "/wave/hair" {
		t.Fatalf("dropped %+v", rep.Dropped)
	}
	if len(b.Drawables) != 1 || len(anims) != 1 || anims[0].Name != "animation" {
		t.Fatalf("%d drawables, clips %+v", len(b.Drawables), anims)
	}
	d := b.Drawables[0]
	if d.Object != "wave" || d.Node.Local.Pos != (math3d.Vec3{Y: 2}) {
		t.Fatalf("drawable %s at %v", d.Object, d.Node.Local.Pos)
	}
	clip := anims[0]
	if len(clip.Times) != 4 || math.Abs(float64(clip.Times[3])-3.0/24) > 1e-6 || len(clip.Channels) != 1 || clip.Channels[0].Path != scenemodel.GLBPathWeights {
		t.Fatalf("clip times %v, %d channels", clip.Times, len(clip.Channels))
	}
	weights := clip.Channels[0].Weights
	targets := d.MorphTargets(0)
	base := d.Parts[0].Mesh.Positions
	if len(targets) != 3 || len(base) != 4 {
		t.Fatalf("%d targets on %d vertices", len(targets), len(base))
	}
	for f, want := range a.Xforms[0].Meshes[0].P {
		for i, p := range base {
			// The part's vertex i is the cache's point whose first-frame position it has.
			src := -1
			for v := range want {
				if a.Xforms[0].Meshes[0].P[0][v] == [3]float32{p.X, p.Y, p.Z} {
					src = v
				}
			}
			if src < 0 {
				t.Fatalf("vertex %d at %v is no point of the cache", i, p)
			}
			got := p
			for k, w := range weights[f] {
				got = got.Add(targets[k].Positions[i].Scale(w))
			}
			if q := want[src]; math.Abs(float64(got.X-q[0]))+math.Abs(float64(got.Y-q[1]))+math.Abs(float64(got.Z-q[2])) > 1e-6 {
				t.Fatalf("frame %d vertex %d at %v, want %v", f, i, got, q)
			}
		}
	}
	if n := d.Parts[0].Mesh.Normals; len(n) != 4 || n[0] != (math3d.Vec3{Y: 1}) {
		t.Fatalf("normals %v", n)
	}
	// The quad's corner (0, 0, -1) has glTF UV (0, 1).
	for i, p := range base {
		if p == (math3d.Vec3{Z: -1}) && d.Parts[0].Mesh.UVs[i] != (math3d.Vec2{Y: 1}) {
			t.Fatalf("uv %v at %v", d.Parts[0].Mesh.UVs[i], p)
		}
	}
}

// TestConvertAlembicStatic converts a one-frame cache to a GLB without targets or clips, and refuses a file that is not Alembic.
func TestConvertAlembicStatic(t *testing.T) {
	data, err := alembic.Encode(waveArchive(1))
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := ConvertAlembic(data)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Frames != 0 || rep.MorphTargets != 0 || len(rep.Clips) != 0 || rep.Triangles != 2 {
		t.Fatalf("report %+v", rep)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Animations) != 0 {
		t.Fatalf("%d meshes, %d animations", len(doc.Meshes), len(doc.Animations))
	}
	if _, _, err := ConvertAlembic([]byte("Ogawa but not really")); err == nil || !strings.HasPrefix(err.Error(), "scene: alembic:") {
		t.Fatalf("not alembic: %v", err)
	}
}

// TestReadAlembicStillSamples reads an archive sampled over 6 frames whose points never move: with nothing keyed it reports no frames or clip, and normals that change while the points do not are reported as kept at their first sample.
func TestReadAlembicStillSamples(t *testing.T) {
	a := waveArchive(1)
	a.Frames, a.Xforms[0].Curves = 6, nil
	_, anims, rep := readArchive(t, a)
	if rep.Frames != 0 || rep.FPS != 0 || len(rep.Clips) != 0 || len(anims) != 0 || len(rep.Dropped) != 0 {
		t.Fatalf("static over 6 samples: report %+v", rep)
	}
	mesh := a.Xforms[0].Meshes[0]
	for f := 1; f < 6; f++ {
		n := float32(f) / 10
		mesh.N = append(mesh.N, [][3]float32{{n, 1, 0}, {n, 1, 0}, {n, 1, 0}, {n, 1, 0}})
	}
	b, anims, rep := readArchive(t, a)
	if rep.Frames != 0 || len(rep.Clips) != 0 || len(anims) != 0 || rep.MorphTargets != 0 {
		t.Fatalf("moving normals only: report %+v", rep)
	}
	if len(rep.Dropped) != 1 || rep.Dropped[0].Kind != "normals" || rep.Dropped[0].Target != "/wave/waveShape" {
		t.Fatalf("dropped %+v", rep.Dropped)
	}
	if n := b.Drawables[0].Parts[0].Mesh.Normals; len(n) != 4 || n[0] != (math3d.Vec3{Y: 1}) {
		t.Fatalf("normals %v, want the first sample's", n)
	}
}

// TestReadAlembicBounded refuses a cache whose targets, 3 of 4 offsets and 4 weights, would exceed maxMorphDeltas, lowered for the test, rather than allocating them.
func TestReadAlembicBounded(t *testing.T) {
	data, err := alembic.Encode(waveArchive(4))
	if err != nil {
		t.Fatal(err)
	}
	defer func(n int) { maxMorphDeltas = n }(maxMorphDeltas)
	maxMorphDeltas = 23
	if _, _, _, err := ReadAlembic(data); err == nil || !strings.Contains(err.Error(), "morph targets") {
		t.Fatalf("24 offsets and weights over a limit of 23: error %v", err)
	}
	maxMorphDeltas = 24
	if _, _, _, err := ReadAlembic(data); err != nil {
		t.Fatalf("24 offsets and weights within a limit of 24: %v", err)
	}
}
