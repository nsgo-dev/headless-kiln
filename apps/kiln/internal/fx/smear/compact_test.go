package smear

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// gridCube is cube with each face split into n by n quads, so a face is a sixth of its vertices.
func gridCube(n int) render3d.Mesh {
	var m render3d.Mesh
	set := func(v *math3d.Vec3, i int, x float32) {
		switch i {
		case 0:
			v.X = x
		case 1:
			v.Y = x
		default:
			v.Z = x
		}
	}
	for axis := range 3 {
		for _, sign := range []float32{1, -1} {
			var nrm math3d.Vec3
			set(&nrm, axis, sign)
			u, w := (axis+1)%3, (axis+2)%3
			base := uint32(len(m.Positions))
			for j := 0; j <= n; j++ {
				for i := 0; i <= n; i++ {
					a, b := 2*float32(i)/float32(n)-1, 2*float32(j)/float32(n)-1
					var p math3d.Vec3
					set(&p, axis, 0.1*sign)
					set(&p, u, 0.1*a)
					set(&p, w, 0.1*b*sign)
					m.Positions = append(m.Positions, p)
					m.Normals = append(m.Normals, nrm)
					m.UVs = append(m.UVs, math3d.Vec2{X: float32(i) / float32(n), Y: float32(j) / float32(n)})
				}
			}
			row := uint32(n + 1)
			for j := range uint32(n) {
				for i := range uint32(n) {
					c := base + j*row + i
					m.Indices = append(m.Indices, c, c+1, c+row+1, c, c+row+1, c+row)
				}
			}
		}
	}
	return m
}

// zigzag gives the fixture's swing a 2 s path: +X at 3 m/s, +Y at 3 m/s, +X at 3 m/s again and +X at 1.5 m/s, so straight runs repeat one stretch, the slow run a scaled copy of it, and each corner a stretch of its own.
func zigzag(t *testing.T, grid int) *scenemodel.Built {
	t.Helper()
	b := fixture(t)
	if grid > 0 {
		b.Drawables[0].Parts[0].Mesh = gridCube(grid)
	}
	a := &b.Models["rig"].Doc.Animations[0]
	a.Duration = 2
	a.Channels[0] = gltf.AnimationChannel{TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: []float32{0, 0.5, 1, 1.5, 2}, Values: []float32{0, 0, 0, 1.5, 0, 0, 1.5, 1.5, 0, 3, 1.5, 0, 3.75, 1.5, 0}, Stride: 3}
	return b
}

// rawStretch returns the stretch frames of o on b and each one's deltas per part, before any frames share a target.
func rawStretch(t *testing.T, b *scenemodel.Built, o Options) ([]Frame, []deltas) {
	t.Helper()
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	dur, _ := scenecore5.GLTFClipDuration(b, o.Clip)
	parts, err := collectParts(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	times := frameTimes(dur, o.FPS)
	if err := sample(b, o.Clip, times, parts); err != nil {
		t.Fatal(err)
	}
	var rep Report
	return stretchFrames(parts, times, o, &rep)
}

func vecs(xs ...float32) []math3d.Vec3 {
	var out []math3d.Vec3
	for i := 0; i+2 < len(xs); i += 3 {
		out = append(out, math3d.Vec3{X: xs[i], Y: xs[i+1], Z: xs[i+2]})
	}
	return out
}

func TestCompactSharesScaledFrames(t *testing.T) {
	a := deltas{pos: [][]math3d.Vec3{vecs(1, 0, 0, 0, 0, 0, 0.5, 0.5, 0), nil}}
	frames := []deltas{
		a,
		scaled(a, 2), // the same shape, stronger: the target takes it and frame 0 halves
		{pos: [][]math3d.Vec3{nil, vecs(0, 1, 0)}},                                // another slot
		{pos: [][]math3d.Vec3{vecs(0.5, 0, 0, 0, 0, 0, 0.25, 0.25+3e-7, 0), nil}}, // a, within Epsilon
		{pos: [][]math3d.Vec3{vecs(1, 0, 0, 0, 0, 0, 0.5, -0.5, 0), nil}},         // same support, other direction
		{pos: [][]math3d.Vec3{vecs(-1, 0, 0, 0, 0, 0, -0.5, -0.5, 0), nil}},       // a reversed: no negative weights
	}
	targets, uses := compact(frames, 0)
	if len(targets) != 4 {
		t.Fatalf("%d targets, want 4: %+v", len(targets), uses)
	}
	wantT := []int{0, 0, 1, 0, 2, 3}
	for i, u := range uses {
		if u.t != wantT[i] || !(u.w > 0 && u.w <= 1) {
			t.Fatalf("frame %d plays %+v, want target %d at a weight in (0, 1]", i, u, wantT[i])
		}
		for s := range frames[i].pos {
			got := targets[u.t].pos[s]
			for v, want := range frames[i].pos[s] {
				if d := got[v].Scale(u.w).Sub(want).Len(); d > 1e-5 {
					t.Fatalf("frame %d slot %d vertex %d off by %v", i, s, v, d)
				}
			}
		}
	}
	if uses[0].w != 0.5 || uses[1].w != 1 || uses[3].w != 0.25 {
		t.Fatalf("weights %+v", uses)
	}
}

func TestCompactBudgetKeepsStrongest(t *testing.T) {
	var frames []deltas
	for _, x := range []float32{0.2, 0.9, 0.5, 0.9} {
		frames = append(frames, deltas{pos: [][]math3d.Vec3{vecs(0, 0, 0, 0, x, 0)}})
		frames = append(frames, deltas{pos: [][]math3d.Vec3{vecs(x, 0, 0, 0, 0, 0)}})
	}
	// The Y frames share one target and the X frames another, both 0.9 strong: the tie keeps the first.
	if targets, uses := compact(frames, 1); len(targets) != 1 || math.Abs(float64(targets[0].pos[0][1].Y)-0.9) > 1e-6 || uses[1].t != -1 || uses[2].t != 0 {
		t.Fatalf("budget 1 kept %+v, uses %+v", targets, uses)
	}
	frames = frames[:0]
	for i, x := range []float32{0.2, 0.9, 0.5, 0.9} {
		frames = append(frames, deltas{pos: [][]math3d.Vec3{vecs(x, float32(i), 0)}})
	}
	targets, uses := compact(frames, 2)
	if len(targets) != 2 {
		t.Fatalf("%d targets, want 2", len(targets))
	}
	// The strongest are frames 3 (|(0.9, 3)|) and 2 (|(0.5, 2)|), kept in frame order.
	want := []int{-1, -1, 0, 1}
	for i, u := range uses {
		if u.t != want[i] {
			t.Fatalf("uses %+v, want targets %v", uses, want)
		}
	}
}

func TestStretchSharedTargetsReplayEveryFrame(t *testing.T) {
	o := Options{Clip: "swing", FPS: 10, Threshold: 1, Length: 2}
	cand, raw := rawStretch(t, zigzag(t, 0), o)
	b := zigzag(t, 0)
	rep, _ := apply(t, b, o)
	if len(rep.Smeared) != len(cand) || len(cand) != 20 {
		t.Fatalf("%d frames smeared, %d before sharing; want 20", len(rep.Smeared), len(cand))
	}
	// The straight runs and the slow run share one -X target and the +Y run another; each of the two corners stretches its own way.
	if rep.Morphs != 4 || len(b.Drawables[0].MorphTargetNames()) != 4 || len(b.Drawables[1].MorphTargetNames()) != 0 {
		t.Fatalf("%d targets %q", rep.Morphs, b.Drawables[0].MorphTargetNames())
	}
	for i, f := range rep.Smeared {
		if f.Frame != cand[i].Frame || f.Vertices != cand[i].Vertices {
			t.Fatalf("frame %+v, want %+v", f, cand[i])
		}
		got := played(t, b.Drawables[0], 0, f)
		want := raw[i].pos[0]
		for v := range got {
			var w math3d.Vec3
			if want != nil {
				w = want[v]
			}
			if d := got[v].Sub(w).Len(); d > 1e-5 {
				t.Fatalf("frame %d vertex %d plays %v, want %v", f.Frame, v, got[v], w)
			}
		}
	}
}

func TestMaxTargetsDropsWeakest(t *testing.T) {
	b := zigzag(t, 0)
	rep, anims := apply(t, b, Options{Clip: "swing", FPS: 10, Threshold: 1, Length: 2, MaxTargets: 2})
	names := b.Drawables[0].MorphTargetNames()
	// The corners stretch 0.42 m, the straight runs 0.6 m.
	if rep.Morphs != 2 || !slices.Equal(names, []string{"swing_smear_001", "swing_smear_007"}) {
		t.Fatalf("%d targets %q", rep.Morphs, names)
	}
	var dropped []int
	for _, f := range rep.Dropped {
		dropped = append(dropped, f.Frame)
	}
	if !slices.Equal(dropped, []int{6, 11}) || len(rep.Smeared) != 18 || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "-max-targets 2") {
		t.Fatalf("dropped %v, %d smeared, warnings %q", dropped, len(rep.Smeared), rep.Warnings)
	}
	for _, a := range anims {
		for _, ch := range a.Channels {
			if ch.Path != scenemodel.GLBPathWeights {
				continue
			}
			for k, w := range ch.Weights {
				if len(w) != 2 {
					t.Fatalf("%s key %d weights %v, want 2", a.Name, k, w)
				}
				if a.Name == "swing" && (k == 6 || k == 11) && (w[0] != 0 || w[1] != 0) {
					t.Fatalf("dropped frame %d plays %v", k, w)
				}
			}
		}
	}
	if err := (&Options{MaxTargets: -1}).Validate(); err == nil {
		t.Fatal("-1 targets validated")
	}
}

func TestSmearSparseRoundTripAndSize(t *testing.T) {
	const grid = 16
	o := Options{Clip: "swing", FPS: 30, Threshold: 1, Length: 2}
	plainB := zigzag(t, grid)
	calm := o
	calm.Threshold = 1000
	_, plainAnims := apply(t, plainB, calm)
	plain, _, err := sceneexportglb.ExportGLB(plainB, plainAnims)
	if err != nil {
		t.Fatal(err)
	}
	b := zigzag(t, grid)
	rep, anims := apply(t, b, o)
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		t.Fatal(err)
	}
	blade := b.Drawables[0]
	verts := len(blade.Parts[0].Mesh.Positions)
	dense := len(rep.Smeared) * verts * 12
	grown := len(data) - len(plain)
	t.Logf("%d vertices, %d smeared frames, %d targets: the smear adds %d bytes; a dense target per frame would hold %d", verts, len(rep.Smeared), rep.Morphs, grown, dense)
	if grown*10 > dense {
		t.Fatalf("the smear adds %d bytes, want under a tenth of %d", grown, dense)
	}

	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	sparse := 0
	for _, a := range doc.Accessors {
		if a.Sparse != nil {
			if a.BufferView != -1 {
				t.Fatalf("sparse accessor %+v has a base bufferView", a)
			}
			sparse++
		}
	}
	if sparse != rep.Morphs {
		t.Fatalf("%d sparse accessors, want one per target, %d", sparse, rep.Morphs)
	}
	want := blade.MorphTargets(0)
	checked := false
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			if len(p.Targets) == 0 {
				continue
			}
			if len(p.Targets) != len(want) {
				t.Fatalf("%d targets read back, want %d", len(p.Targets), len(want))
			}
			for ti, tg := range p.Targets {
				for v, x := range tg.Positions {
					if x != want[ti].Positions[v] {
						t.Fatalf("target %d vertex %d reads back %v, want %v", ti, v, x, want[ti].Positions[v])
					}
				}
			}
			checked = true
		}
	}
	if !checked {
		t.Fatal("no mesh with targets read back")
	}
}
