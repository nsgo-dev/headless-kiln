package sceneclothproxy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// simBonesStrip is a 2×cols strip along x whose frames come from deform: one morph target per frame, keyed one-hot so frame f samples exactly target f.
func simBonesStrip(t *testing.T, cols, frames int, deform func(f int, p [3]float64) [3]float64) (*scenemodel.Built, [][][3]float64) {
	t.Helper()
	var mesh render3d.Mesh
	for c := range cols {
		for r := range 2 {
			x := float32(c) / float32(cols-1) * 4
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: x, Z: float32(r) * 0.3})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{Y: 1})
			mesh.UVs = append(mesh.UVs, math3d.Vec2{X: x / 4, Y: float32(r)})
		}
		if c > 0 {
			a := uint32(2 * (c - 1))
			mesh.Indices = append(mesh.Indices, a, a+1, a+2, a+1, a+3, a+2)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("strip")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	d := &scenemodel.Drawable{Node: node, Object: "strip", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1}}}
	want := make([][][3]float64, frames)
	targets := make([]scenemodel.MorphTarget, frames)
	for f := range frames {
		want[f] = make([][3]float64, len(mesh.Positions))
		targets[f].Positions = make([]math3d.Vec3, len(mesh.Positions))
		for v, p := range mesh.Positions {
			rest := [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			q := deform(f, rest)
			want[f][v] = q
			targets[f].Positions[v] = math3d.Vec3{X: float32(q[0] - rest[0]), Y: float32(q[1] - rest[1]), Z: float32(q[2] - rest[2])}
		}
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMorphWeights(make([]float32, frames)); err != nil {
		t.Fatal(err)
	}
	ch := gltf.AnimationChannel{TargetNode: 0, Path: gltf.PathWeights, Interpolation: gltf.InterpolationLinear, Stride: frames}
	for f := range frames {
		ch.Times = append(ch.Times, float32(f)/10)
		for g := range frames {
			ch.Values = append(ch.Values, map[bool]float32{true: 1}[g == f])
		}
	}
	// One extra key past the last sampled frame so the clip spans frames/10 seconds and vatSampleTimes samples every target.
	ch.Times = append(ch.Times, float32(frames)/10)
	ch.Values = append(ch.Values, ch.Values[len(ch.Values)-frames:]...)
	doc := &gltf.Document{Nodes: []gltf.Node{{Name: "strip"}}, Animations: []gltf.Animation{{Name: "sim", Channels: []gltf.AnimationChannel{ch}}}}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"strip": node},
		Drawables: []*scenemodel.Drawable{d},
		Models:    map[string]*scenemodel.Model{"strip": {Doc: doc, Nodes: []*scene3d.Node{node}}},
		Meshes:    1, Materials: 1,
	}, want
}

// simBonesBend rotates the strip's far half about y at x = 2, blending linearly over the middle, an exactly two-bone linear blend skin.
func simBonesBend(f int, p [3]float64) [3]float64 {
	a := 0.12 * float64(f)
	w := math.Min(1, math.Max(0, (p[0]-1.5)/1.0))
	c, s := math.Cos(a), math.Sin(a)
	dx, dz := p[0]-2, p[2]
	rot := [3]float64{2 + c*dx + s*dz, p[1] + 0.05*float64(f), -s*dx + c*dz}
	still := [3]float64{p[0], p[1] + 0.05*float64(f), p[2]}
	return [3]float64{(1-w)*still[0] + w*rot[0], (1-w)*still[1] + w*rot[1], (1-w)*still[2] + w*rot[2]}
}

// simBonesWave is cloth-like: a travelling wave with no rigid parts.
func simBonesWave(f int, p [3]float64) [3]float64 {
	ph := 0.4 * float64(f)
	return [3]float64{p[0], p[1] + 0.25*math.Sin(1.6*p[0]-ph)*p[0]/4, p[2] + 0.05*math.Cos(1.6*p[0]-ph)}
}

func TestSimBonesRecoversBlendSkin(t *testing.T) {
	b, want := simBonesStrip(t, 21, 12, simBonesBend)
	res, err := BakeSimBones(b, SimBonesOptions{FPS: 10, Bones: 2, Influences: 2})
	if err != nil {
		t.Fatal(err)
	}
	r := res.Report
	if r.Vertices != 42 || r.Frames != 13 || r.Bones != 2 || r.Clip != "sim" {
		t.Fatalf("report %+v", r)
	}
	t.Logf("two bones: rms %g max %g of diagonal %g", r.RMSError, r.MaxError, r.Diagonal)
	if r.MaxError > 1e-3*r.Diagonal {
		t.Fatalf("two-bone blend not recovered: rms %g max %g (diagonal %g)", r.RMSError, r.MaxError, r.Diagonal)
	}
	simBonesCheckGLB(t, res, want, 2, 2, 2e-3*r.Diagonal)
}

func TestSimBonesWaveErrorFallsWithBones(t *testing.T) {
	b, want := simBonesStrip(t, 41, 16, simBonesWave)
	prev := math.Inf(1)
	for _, n := range []int{2, 6, 12} {
		res, err := BakeSimBones(b, SimBonesOptions{FPS: 10, Bones: n})
		if err != nil {
			t.Fatal(err)
		}
		r := res.Report
		if r.Bones != n || len(r.BoneVertices) != n {
			t.Fatalf("bones %d: report %+v", n, r)
		}
		t.Logf("wave, %d bones: rms %g max %g of diagonal %g", n, r.RMSError, r.MaxError, r.Diagonal)
		if r.RMSError >= prev {
			t.Fatalf("bones %d: rms %g did not fall below %g", n, r.RMSError, prev)
		}
		prev = r.RMSError
		if n == 12 {
			if r.RMSError > 0.01*r.Diagonal || r.MaxError > 0.03*r.Diagonal {
				t.Fatalf("12 bones: rms %g max %g, diagonal %g", r.RMSError, r.MaxError, r.Diagonal)
			}
			simBonesCheckGLB(t, res, want, n, 4, r.MaxError+1e-3*r.Diagonal)
		}
	}
}

func TestSimBonesDeterministicAndBounded(t *testing.T) {
	b, _ := simBonesStrip(t, 31, 10, simBonesWave)
	a, err := BakeSimBones(b, SimBonesOptions{FPS: 10, Bones: 5, Influences: 3})
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := simBonesStrip(t, 31, 10, simBonesWave)
	c, err := BakeSimBones(b2, SimBonesOptions{FPS: 10, Bones: 5, Influences: 3})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.GLB, c.GLB) {
		t.Fatal("same input gave different GLB bytes")
	}
	if a.Report.MeanInfluence > 3 {
		t.Fatalf("mean influence %g over 3", a.Report.MeanInfluence)
	}
	// More bones than vertices clamp to the vertex count.
	tiny, _ := simBonesStrip(t, 2, 4, simBonesBend)
	r, err := BakeSimBones(tiny, SimBonesOptions{FPS: 10, Bones: 9})
	if err != nil {
		t.Fatal(err)
	}
	if r.Report.Bones != 4 || r.Report.MaxError > 1e-6 {
		t.Fatalf("one bone per vertex: %+v", r.Report)
	}
	for _, o := range []SimBonesOptions{{Bones: -1}, {Bones: MaxSimBonesBones + 1}, {Influences: 5}, {Iterations: -1}, {FPS: 300}, {Clip: "nope"}} {
		o.FPS = max(o.FPS, 10)
		if _, err := BakeSimBones(b, o); err == nil {
			t.Fatalf("options %+v: no error", o)
		}
	}
}

// simBonesCheckGLB loads the written GLB as a model, plays its clip through the skin and checks every frame against the source within tol, with nBones joints and at most infl influences per vertex.
func simBonesCheckGLB(t *testing.T, res *SimBonesResult, want [][][3]float64, nBones, infl int, tol float64) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "out.glb"), res.GLB, 0o644); err != nil {
		t.Fatal(err)
	}
	sc, _, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "w.scene.yaml"), scenecore8.WrapModelYAML("out", "out", "out.glb"), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil {
		t.Fatal(err)
	}
	b := sc.Built
	for _, d := range b.Drawables {
		if d.Skin == nil || len(d.Skin.Joints) != nBones {
			t.Fatalf("drawable %q: want a skin of %d joints", d.Object, nBones)
		}
	}
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			if p.Skin == nil {
				t.Fatal("unskinned part")
			}
			for _, w := range p.Skin.Weights {
				n := 0
				for _, c := range []float32{w.X, w.Y, w.Z, w.W} {
					if c > 0 {
						n++
					}
				}
				if n > infl {
					t.Fatalf("vertex has %d influences, want at most %d", n, infl)
				}
			}
		}
	}
	s, err := sampleSimBonesClip(b, "sim", 10, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	// The strip holds its last frame to the clip's end, which both clips key.
	want = append(want, want[len(want)-1])
	if len(s.frames) != len(want) {
		t.Fatalf("frames %d, want %d", len(s.frames), len(want))
	}
	for f := range want {
		for v := range want[f] {
			if d := math.Sqrt(sbSq(scenecore3.Sub3(s.frames[f][v], want[f][v]))); d > tol {
				t.Fatalf("frame %d vertex %d off by %g (tol %g)", f, v, d, tol)
			}
		}
	}
}
