package smear

import (
	"bytes"
	"math"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// cube is a 0.2 m box centred on the origin with one flat face per axis direction, so its -X face trails a move along +X.
func cube() render3d.Mesh {
	var m render3d.Mesh
	for axis := range 3 {
		for _, sign := range []float32{1, -1} {
			var n math3d.Vec3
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
			set(&n, axis, sign)
			u, w := (axis+1)%3, (axis+2)%3
			base := uint32(len(m.Positions))
			for _, c := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				var p math3d.Vec3
				set(&p, axis, 0.1*sign)
				set(&p, u, 0.1*c[0])
				set(&p, w, 0.1*c[1]*sign)
				m.Positions = append(m.Positions, p)
				m.Normals = append(m.Normals, n)
				m.UVs = append(m.UVs, math3d.Vec2{X: (c[0] + 1) / 2, Y: (c[1] + 1) / 2})
			}
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	return m
}

func move(node int, times []float32, xs ...float32) gltf.AnimationChannel {
	var vals []float32
	for _, x := range xs {
		vals = append(vals, x, 0, 0)
	}
	return gltf.AnimationChannel{TargetNode: node, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: vals, Stride: 3}
}

// fixture builds a "blade" cube and a still "anchor" cube 2 m above it; clip "swing" moves the blade 3 m along +X in 1 s, and "drift" 0.5 m.
func fixture(t *testing.T) *scenemodel.Built {
	t.Helper()
	root := scene3d.NewNode("main")
	blade, anchor := scene3d.NewNode("blade"), scene3d.NewNode("anchor")
	anchor.SetPosition(math3d.Vec3{Y: 2})
	for _, n := range []*scene3d.Node{blade, anchor} {
		if err := root.AddChild(n); err != nil {
			t.Fatal(err)
		}
	}
	doc := &gltf.Document{Nodes: []gltf.Node{{Name: "blade"}, {Name: "anchor"}}, Animations: []gltf.Animation{
		{Name: "swing", Duration: 1, Channels: []gltf.AnimationChannel{move(0, []float32{0, 1}, 0, 3)}},
		{Name: "drift", Duration: 1, Channels: []gltf.AnimationChannel{move(0, []float32{0, 1}, 0, 0.5)}},
	}}
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.1, W: 1}, Roughness: 0.5}
	mk := func(n *scene3d.Node, id uint32) *scenemodel.Drawable {
		return &scenemodel.Drawable{Node: n, Object: n.Name, Parts: []scenemodel.Part{{Mesh: cube(), MeshID: id, Material: mat, MaterialID: id}}}
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"blade": blade, "anchor": anchor},
		Drawables: []*scenemodel.Drawable{mk(blade, 1), mk(anchor, 2)},
		Models:    map[string]*scenemodel.Model{"rig": {Doc: doc, Nodes: []*scene3d.Node{blade, anchor}}},
		Meshes:    2,
		Materials: 2,
	}
}

func apply(t *testing.T, b *scenemodel.Built, o Options) (Report, []scenemodel.GLBAnimation) {
	t.Helper()
	rep, anims, err := Apply(b, o)
	if err != nil {
		t.Fatalf("Apply(%+v): %v", o, err)
	}
	return rep, anims
}

// played returns the deltas frame f plays on part pi of d: its target's, scaled by its weight.
func played(t *testing.T, d *scenemodel.Drawable, pi int, f Frame) []math3d.Vec3 {
	t.Helper()
	for _, mt := range d.MorphTargets(pi) {
		if mt.Name == f.Morph {
			out := make([]math3d.Vec3, len(mt.Positions))
			for v, x := range mt.Positions {
				out[v] = x.Scale(float32(f.Weight))
			}
			return out
		}
	}
	t.Fatalf("%s has no target %q for frame %d", d.Object, f.Morph, f.Frame)
	return nil
}

func TestNoSmearBelowThreshold(t *testing.T) {
	for _, tc := range []struct {
		clip      string
		threshold float64
		bones     []string
	}{
		{"drift", 1, nil},                // 0.5 m/s
		{"swing", 3.5, nil},              // 3 m/s
		{"swing", 1, []string{"anchor"}}, // fast, but only the still anchor may smear
	} {
		for _, st := range Styles {
			b := fixture(t)
			rep, anims := apply(t, b, Options{Clip: tc.clip, FPS: 10, Threshold: tc.threshold, Style: st, Bones: tc.bones})
			if len(rep.Smeared) != 0 || rep.Morphs != 0 || len(rep.Warnings) != 1 || rep.GhostNode != "" {
				t.Errorf("%s %s at %g m/s: report %+v, want nothing smeared and a warning", st, tc.clip, tc.threshold, rep)
			}
			for _, d := range b.Drawables {
				if len(d.MorphTargetNames()) != 0 {
					t.Errorf("%s %s: %s gained morph targets %q", st, tc.clip, d.Object, d.MorphTargetNames())
				}
			}
			if len(b.Drawables) != 2 || len(anims) != 2 {
				t.Errorf("%s %s: %d drawables and %d clips, want the model unchanged", st, tc.clip, len(b.Drawables), len(anims))
			}
		}
	}
	if _, _, err := Apply(fixture(t), Options{Clip: "swing", Bones: []string{"nope"}}); err == nil || !strings.Contains(err.Error(), "no node named") {
		t.Errorf("unknown bone: %v", err)
	}
}

func TestStretchTrailsOppositeVelocity(t *testing.T) {
	b := fixture(t)
	rep, anims := apply(t, b, Options{Clip: "swing", FPS: 10, Threshold: 1, Length: 2})
	// 3 m/s is past twice the threshold, so every frame after the first smears fully, 2 frames of 0.3 m back; the first reaches only 0.3 m, held at frame 0, so all ten share one target, the first at half weight.
	if rep.Frames != 11 || len(rep.Smeared) != 10 || rep.Morphs != 1 || math.Abs(rep.MaxSpeed-3) > 1e-4 || len(rep.Drawables) != 1 || rep.Drawables[0] != "blade" {
		t.Fatalf("report %+v", rep)
	}
	blade, anchor := b.Drawables[0], b.Drawables[1]
	if len(anchor.MorphTargetNames()) != 0 {
		t.Fatalf("the still anchor gained targets %q", anchor.MorphTargetNames())
	}
	mesh := blade.Parts[0].Mesh
	vel := math3d.Vec3{X: 3}
	for _, f := range rep.Smeared {
		want := float32(0.6)
		if f.Frame == 1 {
			want = 0.3 // held at frame 0
		}
		if f.Morph != "swing_smear_001" || f.Vertices != 4 {
			t.Fatalf("frame %+v", f)
		}
		for v, d := range played(t, blade, 0, f) {
			n := mesh.Normals[v]
			if n.X < 0 {
				if math.Abs(float64(d.X+want)) > 1e-5 || d.Y != 0 || d.Z != 0 {
					t.Fatalf("frame %d trailing vertex %d moves %v, want %v back along -X", f.Frame, v, d, want)
				}
				if d.Dot(vel) >= 0 {
					t.Fatalf("frame %d vertex %d moves %v, not against the velocity", f.Frame, v, d)
				}
			} else if d != (math3d.Vec3{}) {
				t.Fatalf("frame %d vertex %d with normal %v moves %v; only the trailing face stretches", f.Frame, v, n, d)
			}
		}
	}

	// The clip turns frame k's target fully on at k/10 s, and the other clip pads its weights with zeros.
	var swing scenemodel.GLBAnimation
	for _, a := range anims {
		if a.Name == "swing" {
			swing = a
		}
	}
	var ch *scenemodel.GLBChannel
	for i := range swing.Channels {
		if swing.Channels[i].Path == scenemodel.GLBPathWeights && swing.Channels[i].Node == blade.Node {
			ch = &swing.Channels[i]
		}
	}
	if ch == nil || len(swing.Times) != 11 {
		t.Fatalf("swing: %d keys, weights %v", len(swing.Times), ch)
	}
	for k, w := range ch.Weights {
		want := float32(0)
		if k > 0 {
			want = float32(rep.Smeared[k-1].Weight)
		}
		if len(w) != 1 || math.Abs(float64(w[0]-want)) > 1e-6 {
			t.Fatalf("key %d (t=%v) weights %v, want [%v]", k, swing.Times[k], w, want)
		}
	}
	if tr := swing.Channels[0]; tr.Path != scenemodel.GLBPathTranslation || math.Abs(float64(tr.Translations[4].X)-1.2) > 1e-5 {
		t.Fatalf("resampled translation at 0.4 s: %+v", tr.Translations[4])
	}
}

func TestStretchBoneFilterAndRamp(t *testing.T) {
	// At 2 m/s past a 1.5 m/s threshold the smear reaches a third of the way: (2-1.5)/1.5 of 2 frames.
	b := fixture(t)
	b.Models["rig"].Doc.Animations[0].Channels[0] = move(0, []float32{0, 1}, 0, 2)
	rep, _ := apply(t, b, Options{Clip: "swing", FPS: 10, Threshold: 1.5, Length: 2, Bones: []string{"blade"}})
	if rep.Vertices != 24 || len(rep.Smeared) != 10 {
		t.Fatalf("report %+v", rep)
	}
	d := played(t, b.Drawables[0], 0, rep.Smeared[5])
	want := float32(-2.0 / 3 * 0.2)
	for v, n := range b.Drawables[0].Parts[0].Mesh.Normals {
		if n.X < 0 && math.Abs(float64(d[v].X-want)) > 1e-5 {
			t.Fatalf("vertex %d moves %v, want %v", v, d[v], want)
		}
	}
}

func TestGhostCopies(t *testing.T) {
	b := fixture(t)
	rep, anims := apply(t, b, Options{Clip: "swing", FPS: 10, Threshold: 1, Length: 3, Style: StyleGhosts, Ghosts: 3, GhostOpacity: 0.6})
	if rep.GhostNode != "swing_smear_ghosts" || rep.Triangles != 12 || len(rep.Smeared) != 10 || len(rep.Drawables) != 0 {
		t.Fatalf("report %+v", rep)
	}
	if len(b.Drawables) != 3 {
		t.Fatalf("%d drawables, want the ghost node added", len(b.Drawables))
	}
	g := b.Drawables[2]
	if g.Node.Name != rep.GhostNode || g.Skin != nil || len(g.Parts) != 3 {
		t.Fatalf("ghost drawable %s with %d parts, want 3 copies", g.Node.Name, len(g.Parts))
	}
	for i, p := range g.Parts {
		wantA := float32(0.6 * float64(3-i) / 3)
		if p.Material.AlphaMode != render3d.AlphaBlend || math.Abs(float64(p.Material.BaseColor.W-wantA)) > 1e-6 {
			t.Fatalf("copy %d material alpha %v mode %v, want %v blended", i+1, p.Material.BaseColor.W, p.Material.AlphaMode, wantA)
		}
		if len(p.Mesh.Positions) != 42 {
			t.Fatalf("copy %d has %d corners, want the 12 triangles and 2 bounds anchors", i+1, len(p.Mesh.Positions))
		}
		// At rest every triangle is collapsed to a point, and the anchors span where the copies go: from 0.3 m behind the start to the end.
		for c := 0; c < 42; c += 3 {
			if p.Mesh.Positions[c] != p.Mesh.Positions[c+1] || p.Mesh.Positions[c] != p.Mesh.Positions[c+2] {
				t.Fatalf("copy %d triangle %d is not collapsed at rest", i+1, c/3)
			}
		}
		lo, hi := p.Mesh.Positions[36], p.Mesh.Positions[39]
		if math.Abs(float64(lo.X+0.1)) > 1e-5 || math.Abs(float64(hi.X-2.8)) > 1e-5 || math.Abs(float64(lo.Y+0.1)) > 1e-5 || math.Abs(float64(hi.Y-0.1)) > 1e-5 {
			t.Fatalf("copy %d anchors %v..%v", i+1, lo, hi)
		}
		// On frame 5 (blade at 1.5 m) copy i sits i frames, 0.3 m each, behind.
		f := 4
		ts := g.MorphTargets(i)
		if ts[f].Name != "swing_ghost_005" {
			t.Fatalf("target %d is %q", f, ts[f].Name)
		}
		src := cube()
		idx := src.Indices
		for c := range 36 {
			got := p.Mesh.Positions[c].Add(ts[f].Positions[c])
			want := src.Positions[idx[c]].Add(math3d.Vec3{X: 1.5 - 0.3*float32(i+1)})
			if got.Sub(want).Len() > 1e-5 {
				t.Fatalf("copy %d corner %d at %v, want %v", i+1, c, got, want)
			}
		}
	}
	var ch *scenemodel.GLBChannel
	for _, a := range anims {
		for i := range a.Channels {
			if a.Name == "swing" && a.Channels[i].Node == g.Node {
				ch = &a.Channels[i]
			}
		}
	}
	if ch == nil || len(ch.Weights) != 11 || ch.Weights[0][0] != 0 || ch.Weights[5][4] != 1 {
		t.Fatalf("ghost weights %+v", ch)
	}
	if _, _, err := Apply(b, Options{Clip: "swing", FPS: 10, Threshold: 1, Style: StyleGhosts}); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Fatalf("smearing twice: %v", err)
	}
}

func TestExportDeterministic(t *testing.T) {
	for _, st := range Styles {
		var out [2][]byte
		for i := range out {
			b := fixture(t)
			_, anims := apply(t, b, Options{Clip: "swing", FPS: 12, Threshold: 1, Style: st})
			data, _, err := sceneexportglb.ExportGLB(b, anims)
			if err != nil {
				t.Fatal(err)
			}
			out[i] = data
		}
		if !bytes.Equal(out[0], out[1]) {
			t.Errorf("%s: two bakes differ", st)
		}
		doc, err := gltf.Load(out[0], nil)
		if err != nil {
			t.Fatal(err)
		}
		weights := 0
		for _, a := range doc.Animations {
			for _, c := range a.Channels {
				if c.Path == gltf.PathWeights {
					weights++
				}
			}
		}
		if weights != 1 {
			t.Errorf("%s: %d weights channels, want 1", st, weights)
		}
	}
}

func TestOptionsValidate(t *testing.T) {
	for _, o := range []Options{{FPS: 300}, {Threshold: -1}, {Length: 20}, {Style: "blur"}, {Ghosts: 9}, {GhostOpacity: 2}} {
		if err := o.Validate(); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
	var o Options
	if err := o.Validate(); err != nil || o.FPS != DefaultFPS || o.Style != StyleStretch || o.Ghosts != DefaultGhosts {
		t.Errorf("defaults %+v: %v", o, err)
	}
	if _, _, err := Apply(fixture(t), Options{}); err == nil || !strings.Contains(err.Error(), "-clip") {
		t.Errorf("two clips without -clip: %v", err)
	}
}
