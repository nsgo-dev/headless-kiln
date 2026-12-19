package authorbuild

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var mcacheQuad = []math3d.Vec3{{X: -0.5}, {X: 0.5}, {X: -0.5, Y: 1}, {X: 0.5, Y: 1}}

// mcacheQuadGLB writes a quad whose node rests at x=2 and slides up 3 over one second, and returns its path.
func mcacheQuadGLB(t *testing.T) string {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("quad")
	n.SetPosition(math3d.Vec3{X: 2})
	_ = root.AddChild(n)
	normals := make([]math3d.Vec3, 4)
	for i := range normals {
		normals[i] = math3d.Vec3{Z: 1}
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: "quad", Parts: []scenemodel.Part{{
			Mesh:   render3d.Mesh{Positions: mcacheQuad, Normals: normals, Indices: []uint32{0, 1, 2, 1, 3, 2}},
			MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		}}}},
		Meshes: 1, Materials: 1,
	}
	anims := []scenemodel.GLBAnimation{{
		Name:     "slide",
		Times:    []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathTranslation, Translations: []math3d.Vec3{{X: 2}, {X: 2, Y: 3}}}},
	}}
	data, err := sceneexportglb.EncodeGLBFull(b, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	path := filepath.Join(t.TempDir(), "quad.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func mcacheLoad(t *testing.T, path string) *scenemodel.Built {
	t.Helper()
	sc, _, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(path)), filepath.Base(path), scenecore2.ImportOptions{})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	return sc.Built
}

func mcacheLoadBytes(t *testing.T, glb []byte) *scenemodel.Built {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	return mcacheLoad(t, path)
}

// mcacheShifted is a cache of the quad's rest positions moved by one offset per frame.
func mcacheShifted(format string, offsets ...[3]float32) *MeshCache {
	c := &MeshCache{Format: format, Points: len(mcacheQuad), Version: 1, SampleRate: 1}
	for i, off := range offsets {
		fr := make([][3]float32, len(mcacheQuad))
		for v, p := range mcacheQuad {
			fr[v] = [3]float32{p.X + off[0], p.Y + off[1], p.Z + off[2]}
		}
		c.Frames = append(c.Frames, fr)
		c.Times = append(c.Times, float64(i)/30)
	}
	return c
}

func mcacheNear(t *testing.T, what string, got, want [3]float64, tol float64) {
	t.Helper()
	for k := range 3 {
		if math.Abs(got[k]-want[k]) > tol {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}

func mcacheVec(p math3d.Vec3) [3]float64 {
	return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
}

func TestMeshCachePC2Header(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("POINTCACHE2\x00")
	for _, v := range []any{int32(1), int32(2), float32(5), float32(0.5), int32(2)} {
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	for i := range 12 {
		_ = binary.Write(&buf, binary.LittleEndian, float32(i))
	}
	c, err := ParseMeshCache(buf.Bytes(), MeshCachePC2)
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != 1 || c.Points != 2 || c.StartFrame != 5 || c.SampleRate != 0.5 || len(c.Frames) != 2 {
		t.Fatalf("header %+v", c)
	}
	if c.Frames[1][1] != [3]float32{9, 10, 11} {
		t.Fatalf("frame 1 point 1 = %v", c.Frames[1][1])
	}
	if again, err := EncodeMeshCache(c); err != nil || !bytes.Equal(again, buf.Bytes()) {
		t.Fatalf("re-encode differs (%v)", err)
	}
	if _, err := ParseMeshCache(buf.Bytes()[:buf.Len()-4], MeshCachePC2); err == nil {
		t.Fatal("truncated pc2 parsed")
	}
	bad := bytes.Clone(buf.Bytes())
	bad[0] = 'X'
	if _, err := ParseMeshCache(bad, MeshCachePC2); err == nil {
		t.Fatal("pc2 without signature parsed")
	}
}

func TestMeshCacheMDDEndianness(t *testing.T) {
	var buf bytes.Buffer
	be := binary.BigEndian
	_ = binary.Write(&buf, be, int32(2))
	_ = binary.Write(&buf, be, int32(1))
	_ = binary.Write(&buf, be, []float32{0, 0.25})
	_ = binary.Write(&buf, be, []float32{1, 2, 3, 4, 5, 6})
	c, err := ParseMeshCache(buf.Bytes(), MeshCacheMDD)
	if err != nil {
		t.Fatal(err)
	}
	if c.Points != 1 || len(c.Frames) != 2 || c.Times[1] != 0.25 || c.Frames[1][0] != [3]float32{4, 5, 6} {
		t.Fatalf("mdd %+v", c)
	}
	if again, err := EncodeMeshCache(c); err != nil || !bytes.Equal(again, buf.Bytes()) {
		t.Fatalf("re-encode differs (%v)", err)
	}
	// Read little-endian, the counts are huge and the file too short.
	var le bytes.Buffer
	_ = binary.Write(&le, binary.LittleEndian, int32(2))
	_ = binary.Write(&le, binary.LittleEndian, int32(1))
	le.Write(buf.Bytes()[8:])
	if _, err := ParseMeshCache(le.Bytes(), MeshCacheMDD); err == nil {
		t.Fatal("little-endian mdd parsed")
	}
	// The same frame written as PC2 is little-endian.
	pc2, err := EncodeMeshCache(&MeshCache{Format: MeshCachePC2, Points: 1, Frames: [][][3]float32{{{1, 2, 3}}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := math.Float32frombits(binary.LittleEndian.Uint32(pc2[pc2HeaderSize:])); got != 1 {
		t.Fatalf("pc2 first coordinate %g, want 1", got)
	}
}

func TestMeshCacheAxisConversion(t *testing.T) {
	a, err := newMeshCacheAxes("y", "z", "")
	if err != nil {
		t.Fatal(err)
	}
	// Blender object space (Z up, -Y front) to Kiln's (Y up, +Z front), as Blender's glTF exporter converts.
	if got := a.toKiln([3]float32{1, 2, 3}); got != [3]float64{1, 3, -2} {
		t.Fatalf("y/z toKiln = %v", got)
	}
	if got := a.toCache([3]float64{1, 3, -2}); got != [3]float32{1, 2, 3} {
		t.Fatalf("y/z toCache = %v", got)
	}
	id, _ := newMeshCacheAxes(DefaultMeshCacheForward, DefaultMeshCacheUp, "")
	if !id.identity {
		t.Fatal("default axes are not the identity")
	}
	f, _ := newMeshCacheAxes(DefaultMeshCacheForward, DefaultMeshCacheUp, "x,z")
	if got := f.toKiln([3]float32{1, 2, 3}); got != [3]float64{-1, 2, -3} {
		t.Fatalf("flip xz = %v", got)
	}
	if _, err := newMeshCacheAxes("y", "-y", ""); err == nil {
		t.Fatal("parallel axes accepted")
	}
	if _, err := newMeshCacheAxes("w", "y", ""); err == nil {
		t.Fatal("unknown axis accepted")
	}
}

func TestMeshCacheRange(t *testing.T) {
	for _, tc := range []struct {
		frame  float64
		linear bool
		i0, i1 int
		a      float64
	}{
		{0.4, false, 0, 0, 0},
		{0.5, false, 1, 1, 0},
		{0.25, true, 0, 1, 0.25},
		{1.00001, true, 1, 1, 0},
		{-3, true, 0, 0, 0},
		{2.5, true, 2, 2, 0},
		{9, false, 2, 2, 0},
	} {
		i0, i1, a := meshCacheRange(tc.frame, tc.linear, 3)
		if i0 != tc.i0 || i1 != tc.i1 || math.Abs(a-tc.a) > 1e-12 {
			t.Errorf("range(%g, %v) = %d, %d, %g; want %d, %d, %g", tc.frame, tc.linear, i0, i1, a, tc.i0, tc.i1, tc.a)
		}
	}
}

func TestMeshCacheApplyCustomModes(t *testing.T) {
	path := mcacheQuadGLB(t)
	cache := mcacheShifted(MeshCachePC2, [3]float32{10, 0, 0}, [3]float32{10, 1, 0})
	run := func(edit func(*MeshCacheApplyOptions)) []math3d.Vec3 {
		t.Helper()
		b := mcacheLoad(t, path)
		o := DefaultMeshCacheApplyOptions()
		o.PlayMode = "custom"
		edit(&o)
		if _, _, err := ApplyMeshCacheGLB(b, cache, o); err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts[0].Mesh.Positions
	}
	rest := mcacheVec(mcacheQuad[3])
	for _, tc := range []struct {
		name string
		edit func(*MeshCacheApplyOptions)
		want [3]float64
	}{
		{"overwrite", func(o *MeshCacheApplyOptions) { o.EvalFrame = 1 }, [3]float64{rest[0] + 10, rest[1] + 1, 0}},
		{"integrate", func(o *MeshCacheApplyOptions) { o.EvalFrame = 1; o.DeformMode = "integrate" }, [3]float64{rest[0], rest[1] + 1, 0}},
		{"linear", func(o *MeshCacheApplyOptions) { o.EvalFrame = 0.25 }, [3]float64{rest[0] + 10, rest[1] + 0.25, 0}},
		{"none rounds down", func(o *MeshCacheApplyOptions) { o.EvalFrame = 0.4; o.Interpolation = "none" }, [3]float64{rest[0] + 10, rest[1], 0}},
		{"none rounds up", func(o *MeshCacheApplyOptions) { o.EvalFrame = 0.6; o.Interpolation = "none" }, [3]float64{rest[0] + 10, rest[1] + 1, 0}},
		{"factor", func(o *MeshCacheApplyOptions) { o.EvalFrame = 1; o.Factor = 0.5 }, [3]float64{rest[0] + 5, rest[1] + 0.5, 0}},
		{"axes", func(o *MeshCacheApplyOptions) { o.EvalFrame = 1; o.ForwardAxis, o.UpAxis = "y", "z" }, [3]float64{rest[0] + 10, 0, -(rest[1] + 1)}},
		{"world", func(o *MeshCacheApplyOptions) { o.EvalFrame = 1; o.Space = "world" }, [3]float64{rest[0] + 8, rest[1] + 1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mcacheNear(t, "vertex 3", mcacheVec(run(tc.edit)[3]), tc.want, 1e-6)
		})
	}
}

func TestMeshCacheApplySceneClip(t *testing.T) {
	path := mcacheQuadGLB(t)
	cache := mcacheShifted(MeshCacheMDD, [3]float32{}, [3]float32{0, 1, 0}, [3]float32{0, 2, 0})
	o := DefaultMeshCacheApplyOptions()
	o.FrameStart, o.FrameScale = 2, 0.5
	glb, rep, err := ApplyMeshCacheGLB(mcacheLoad(t, path), cache, o)
	if err != nil {
		t.Fatal(err)
	}
	// Scene frame f reads cache frame f/2 - 2, so frame 8 reaches cache frame 2.
	if rep.Keys != 9 || rep.MorphTargets != 3 || rep.Clip != DefaultMeshCacheClip || rep.Duration != 8.0/30 {
		t.Fatalf("report %+v", rep)
	}
	b := mcacheLoadBytes(t, glb)
	if names := b.Drawables[0].MorphTargetNames(); len(names) != 3 || names[2] != "meshcache_0002" {
		t.Fatalf("targets %v", names)
	}
	poser, err := sceneclothproxy.NewClipPoser(b, DefaultMeshCacheClip)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ frame, dy float64 }{{0, 0}, {4, 0}, {5, 0.5}, {6, 1}, {7, 1.5}, {8, 2}} {
		poser.Pose(tc.frame / 30)
		posed, _ := b.Drawables[0].PosedMesh(0)
		mcacheNear(t, "posed vertex 0", mcacheVec(posed.Positions[0]), [3]float64{-0.5, tc.dy, 0}, 1e-5)
	}
	if _, _, err := ApplyMeshCacheGLB(mcacheLoad(t, path), cache, o); err != nil {
		t.Fatal(err)
	}
	again, _, _ := ApplyMeshCacheGLB(mcacheLoad(t, path), cache, o)
	if !bytes.Equal(glb, again) {
		t.Fatal("apply is not deterministic")
	}
}

func TestMeshCacheRoundTripWorldSpace(t *testing.T) {
	path := mcacheQuadGLB(t)
	for _, format := range []string{MeshCachePC2, MeshCacheMDD} {
		t.Run(format, func(t *testing.T) {
			src, rep, err := ExportMeshCache(mcacheLoad(t, path), MeshCacheExportOptions{Format: format, FPS: 10, Space: "world", ForwardAxis: "y", UpAxis: "z"})
			if err != nil {
				t.Fatal(err)
			}
			if rep.Frames != 11 || rep.Clip != "slide" || rep.Points != 4 {
				t.Fatalf("export report %+v", rep)
			}
			// Frame 10 is the node at (2, 3, 0), written in Blender axes.
			if got := src.Frames[10][3]; math.Abs(float64(got[0])-2.5) > 1e-6 || math.Abs(float64(got[2])-4) > 1e-6 || math.Abs(float64(got[1])) > 1e-6 {
				t.Fatalf("frame 10 vertex 3 = %v", got)
			}
			data, err := EncodeMeshCache(src)
			if err != nil {
				t.Fatal(err)
			}
			c, err := ParseMeshCache(data, format)
			if err != nil {
				t.Fatal(err)
			}
			o := DefaultMeshCacheApplyOptions()
			o.FPS, o.Space, o.ForwardAxis, o.UpAxis = 10, "world", "y", "z"
			glb, _, err := ApplyMeshCacheGLB(mcacheLoad(t, path), c, o)
			if err != nil {
				t.Fatal(err)
			}
			back, _, err := ExportMeshCache(mcacheLoadBytes(t, glb), MeshCacheExportOptions{Format: format, Clip: DefaultMeshCacheClip, FPS: 10, Space: "world", ForwardAxis: "y", UpAxis: "z"})
			if err != nil {
				t.Fatal(err)
			}
			if len(back.Frames) != len(src.Frames) {
				t.Fatalf("%d frames back, want %d", len(back.Frames), len(src.Frames))
			}
			for f := range src.Frames {
				for v := range src.Frames[f] {
					for k := range 3 {
						if d := math.Abs(float64(back.Frames[f][v][k] - src.Frames[f][v][k])); d > 1e-5 {
							t.Fatalf("frame %d vertex %d: %v, want %v", f, v, back.Frames[f][v], src.Frames[f][v])
						}
					}
				}
			}
		})
	}
}

func TestMeshCacheObjectSpaceExcludesNodeMotion(t *testing.T) {
	c, _, err := ExportMeshCache(mcacheLoad(t, mcacheQuadGLB(t)), MeshCacheExportOptions{Format: MeshCachePC2, FPS: 10, Space: "object", ForwardAxis: DefaultMeshCacheForward, UpAxis: DefaultMeshCacheUp})
	if err != nil {
		t.Fatal(err)
	}
	if c.Frames[10][3] != [3]float32{0.5, 1, 0} || c.Frames[0][3] != c.Frames[10][3] {
		t.Fatalf("object space frames %v, %v", c.Frames[0][3], c.Frames[10][3])
	}
}

func TestMeshCacheVertexCountMismatch(t *testing.T) {
	c := &MeshCache{Format: MeshCachePC2, Points: 3, Frames: [][][3]float32{make([][3]float32, 3)}}
	_, _, err := ApplyMeshCacheGLB(mcacheLoad(t, mcacheQuadGLB(t)), c, DefaultMeshCacheApplyOptions())
	if !errors.Is(err, ErrMeshCacheVertexCount) {
		t.Fatalf("err = %v, want ErrMeshCacheVertexCount", err)
	}
}
