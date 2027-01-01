package sceneexportcamera

import (
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbximport"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// fbxPoseTol is the tolerance of pose comparisons: joint world matrices and skinned vertices in metres.
const fbxPoseTol = 1e-4

// convertFBXToScene converts an FBX file with ConvertFBX and loads the GLB back the way kiln loads a model, returning the scene and its clips.
func convertFBXToScene(t *testing.T, data []byte, fsys fs.FS) (*sceneclothedit1.Scene, []scenemodel.GLBAnimation, scenefbx.FBXReport) {
	t.Helper()
	glb, rep, err := scenefbximport.ConvertFBX(data, fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	sc, ds, err := sceneclothedit1.LoadBytes("fbx.scene.yaml", scenecore8.WrapModelYAML("fbx", "fbx", "fbx.glb"), scenecore2.LoadOptions{FS: fstest.MapFS{"fbx.glb": {Data: glb}}, SkipAutoLightmaps: true})
	if err != nil || diag.HasErrors(ds) {
		t.Fatalf("load the converted GLB: %v %v", err, ds)
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, c := range clips {
		anims = append(anims, c.Animation)
	}
	return sc, anims, rep
}

// findNode returns the first node named name under the layers of b.
func findNode(b *scenemodel.Built, name string) *scene3d.Node {
	for _, l := range b.Layers {
		if n := l.FindByName(name); n != nil {
			return n
		}
	}
	return nil
}

// poseClip sets the nodes a's channels animate to their values at t, interpolating linearly (spherically for rotations) between keys.
func poseClip(a scenemodel.GLBAnimation, t float32) {
	i := 0
	for i+1 < len(a.Times) && a.Times[i+1] <= t {
		i++
	}
	j, u := i, float32(0)
	if i+1 < len(a.Times) && t > a.Times[i] {
		j = i + 1
		u = (t - a.Times[i]) / (a.Times[j] - a.Times[i])
	}
	for _, ch := range a.Channels {
		if ch.Node == nil {
			continue
		}
		switch ch.Path {
		case scenemodel.GLBPathTranslation:
			ch.Node.SetPosition(ch.Translations[i].Lerp(ch.Translations[j], u))
		case scenemodel.GLBPathRotation:
			ch.Node.SetRotation(ch.Rotations[i].Slerp(ch.Rotations[j], u))
		case scenemodel.GLBPathScale:
			ch.Node.SetScale(ch.Scales[i].Lerp(ch.Scales[j], u))
		}
	}
}

// worldVertices returns the world positions of every vertex b draws, skinned vertices deformed by their joints.
func worldVertices(b *scenemodel.Built) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			p := &d.Parts[pi]
			for v, pos := range p.Mesh.Positions {
				if d.Skin == nil || p.Skin == nil {
					out = append(out, d.Node.WorldMatrix().TransformPoint(pos))
					continue
				}
				var sum math3d.Vec3
				w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				for k, wk := range []float32{w.X, w.Y, w.Z, w.W} {
					if wk == 0 {
						continue
					}
					j := p.Skin.Joints[v][k]
					m := d.Skin.Joints[j].WorldMatrix().Mul(d.Skin.InverseBind[j])
					sum = sum.Add(m.TransformPoint(pos).Scale(wk))
				}
				out = append(out, sum)
			}
		}
	}
	return out
}

// hausdorff returns the largest distance from a point of a to its nearest in b, and back.
func hausdorff(a, b []math3d.Vec3) float64 {
	one := func(a, b []math3d.Vec3) float64 {
		worst := 0.0
		for _, p := range a {
			best := math.Inf(1)
			for _, q := range b {
				best = math.Min(best, float64(p.Sub(q).Len()))
			}
			worst = math.Max(worst, best)
		}
		return worst
	}
	return math.Max(one(a, b), one(b, a))
}

// triangleSet returns b's world-space triangles, each as its corners sorted, so two meshes drawing the same surface compare equal however their vertices are numbered.
func triangleSet(b *scenemodel.Built) []string {
	var out []string
	for _, d := range b.Drawables {
		m := d.Node.WorldMatrix()
		for pi := range d.Parts {
			mesh := d.Parts[pi].Mesh
			for i := 0; i+2 < len(mesh.Indices); i += 3 {
				var c []string
				for k := range 3 {
					p := m.TransformPoint(mesh.Positions[mesh.Indices[i+k]])
					c = append(c, fmt.Sprintf("%.4f,%.4f,%.4f", p.X, p.Y, p.Z))
				}
				// A rotation of the corners is the same triangle; the winding must be kept.
				for range 3 {
					if c[0] <= c[1] && c[0] <= c[2] {
						break
					}
					c = append(c[1:], c[0])
				}
				out = append(out, strings.Join(c, " "))
			}
		}
	}
	slices.Sort(out)
	return out
}

func TestReadFBXCubeRoundTrip(t *testing.T) {
	for _, quads := range []int{0, 6} {
		t.Run(fmt.Sprintf("quads=%d", quads), func(t *testing.T) {
			b := fbxCubeScene(t)
			part := &b.Drawables[0].Parts[0]
			part.Mesh.Faces = slices.Repeat([]uint32{4}, quads)
			data, _, _, err := EncodeFBX(b, nil, sceneexportsolid.SolidOptions{MaterialNames: map[uint32]string{7: "clay"}})
			if err != nil {
				t.Fatal(err)
			}
			sc, _, rep := convertFBXToScene(t, data, nil)
			if rep.Triangles != 12 || rep.Materials != 1 || rep.Textures != 1 || rep.Up != "+y" || rep.UnitScale != 1 {
				t.Errorf("report %+v, want 12 triangles, one textured material, +y up in metres", rep)
			}
			if got, want := triangleSet(sc.Built), triangleSet(b); !slices.Equal(got, want) {
				t.Fatalf("triangles differ:\n got %v\nwant %v", got, want)
			}
			if d := hausdorff(worldVertices(sc.Built), worldVertices(b)); d > 1e-6 {
				t.Errorf("Hausdorff distance %v", d)
			}
			got := sc.Built.Drawables[0].Parts[0]
			if !slices.Equal(got.Mesh.Faces, part.Mesh.Faces) {
				t.Errorf("faces %v, want %v", got.Mesh.Faces, part.Mesh.Faces)
			}
			// Every corner keeps its normal and UV: match them through the corner's position and normal.
			type corner struct{ p, n math3d.Vec3 }
			uv := map[corner]math3d.Vec2{}
			for v, p := range part.Mesh.Positions {
				uv[corner{p, part.Mesh.Normals[v]}] = part.Mesh.UVs[v]
			}
			if len(got.Mesh.Positions) != 24 {
				t.Errorf("%d vertices, want the cube's 24", len(got.Mesh.Positions))
			}
			for v, p := range got.Mesh.Positions {
				want, ok := uv[corner{p, got.Mesh.Normals[v]}]
				if !ok || got.Mesh.UVs[v].Sub(want).Len() > 1e-6 {
					t.Fatalf("vertex %v normal %v UV %v, want a source corner with UV %v", p, got.Mesh.Normals[v], got.Mesh.UVs[v], want)
				}
			}
			m := got.Material
			if m.BaseColor.Sub(part.Material.BaseColor).Len() > 1e-6 || math.Abs(float64(m.Roughness-0.5)) > 1e-6 || m.Metallic != 0 || m.BaseColorTexture == nil {
				t.Errorf("material %+v, want the source's base colour, roughness 0.5 and its map", m)
			}
		})
	}
}

// fbxWalkClip is a one-second clip at 30 frames per second on the skinned strip's joints: the root slides and turns, the tip bends 90 degrees.
func fbxWalkClip(b *scenemodel.Built) scenemodel.GLBAnimation {
	j0, j1 := b.Drawables[0].Skin.Joints[0], b.Drawables[0].Skin.Joints[1]
	a := scenemodel.GLBAnimation{Name: "walk"}
	tr0 := scenemodel.GLBChannel{Node: j0, Path: scenemodel.GLBPathTranslation}
	r0 := scenemodel.GLBChannel{Node: j0, Path: scenemodel.GLBPathRotation}
	r1 := scenemodel.GLBChannel{Node: j1, Path: scenemodel.GLBPathRotation}
	for f := range 31 {
		s := float32(f) / 30
		a.Times = append(a.Times, s)
		tr0.Translations = append(tr0.Translations, math3d.Vec3{X: s, Z: -s / 2})
		r0.Rotations = append(r0.Rotations, math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, s*1.2))
		r1.Rotations = append(r1.Rotations, math3d.QuatFromAxisAngle(math3d.Vec3{X: 0.6, Z: 0.8}, s*math.Pi/2).Mul(j1.Local.Rot))
	}
	a.Channels = []scenemodel.GLBChannel{tr0, r0, r1}
	return a
}

func TestReadFBXSkinPoseRoundTrip(t *testing.T) {
	b := fbxSkinnedScene(t)
	clip := fbxWalkClip(b)
	data, _, _, err := EncodeFBX(b, []scenemodel.GLBAnimation{clip}, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sc, anims, rep := convertFBXToScene(t, data, nil)
	if rep.Skins != 1 || rep.Joints != 2 || len(rep.Clips) != 1 || rep.Clips[0] != "walk" {
		t.Fatalf("report %+v, want one skin of 2 joints and the walk clip", rep)
	}
	if len(anims) != 1 || len(anims[0].Times) != 31 {
		t.Fatalf("clips %v, want walk with its 31 keys", anims)
	}
	if len(sc.Built.Drawables) != 1 || sc.Built.Drawables[0].Skin == nil {
		t.Fatalf("drawables %v, want the skinned strip", sc.Built.Drawables)
	}
	for _, tm := range []float32{0, 0.25, 0.5, 0.51, 0.9, 1} {
		poseClip(clip, tm)
		poseClip(anims[0], tm)
		for _, name := range []string{"root_joint", "tip_joint"} {
			src, got := findNode(b, name), findNode(sc.Built, name)
			if got == nil {
				t.Fatalf("no joint %s", name)
			}
			if !got.WorldMatrix().ApproxEqual(src.WorldMatrix(), fbxPoseTol) {
				t.Errorf("t=%v %s world %v, want %v", tm, name, got.WorldMatrix(), src.WorldMatrix())
			}
		}
		if d := hausdorff(worldVertices(sc.Built), worldVertices(b)); d > fbxPoseTol {
			t.Errorf("t=%v: skinned vertices %v apart", tm, d)
		}
	}
}

func TestReadFBXMorphRoundTrip(t *testing.T) {
	b := makeMorphVATTestScene(t)
	clip := scenemodel.GLBAnimation{
		Name:     "lift",
		Times:    []float32{0, 0.5, 1},
		Channels: []scenemodel.GLBChannel{{Node: b.Drawables[0].Node, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0}, {0.5}, {1}}}},
	}
	data, _, _, err := EncodeFBX(b, []scenemodel.GLBAnimation{clip}, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sc, anims, rep := convertFBXToScene(t, data, nil)
	if rep.MorphTargets != 1 {
		t.Fatalf("report %+v, want one morph target", rep)
	}
	d := sc.Built.Drawables[0]
	if names := d.MorphTargetNames(); fmt.Sprint(names) != "[lift]" {
		t.Errorf("targets %v, want [lift]", names)
	}
	src := b.Drawables[0].MorphTargets(0)[0]
	got := d.MorphTargets(0)[0]
	srcPos := b.Drawables[0].Parts[0].Mesh.Positions
	for v, p := range d.Parts[0].Mesh.Positions {
		k := slices.Index(srcPos, p)
		if k < 0 {
			t.Fatalf("vertex %v is not a source vertex", p)
		}
		if got.Positions[v].Sub(src.Positions[k]).Len() > 1e-6 {
			t.Errorf("vertex %v delta %v, want %v", p, got.Positions[v], src.Positions[k])
		}
	}
	if len(anims) != 1 {
		t.Fatalf("%d clips, want lift", len(anims))
	}
	var weights [][]float32
	for _, ch := range anims[0].Channels {
		if ch.Path == scenemodel.GLBPathWeights {
			weights = ch.Weights
		}
	}
	if fmt.Sprint(weights) != "[[0] [0.5] [1]]" {
		t.Errorf("weights %v, want [[0] [0.5] [1]]", weights)
	}
}
