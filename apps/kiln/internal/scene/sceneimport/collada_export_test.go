package sceneimport

import (
	"bytes"
	"image/color"
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportdae"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// poseKey sets the nodes a's tracks move to their values at key k.
func poseKey(a scenemodel.GLBAnimation, k int) {
	for _, ch := range a.Channels {
		switch ch.Path {
		case scenemodel.GLBPathTranslation:
			ch.Node.SetPosition(ch.Translations[k])
		case scenemodel.GLBPathRotation:
			ch.Node.SetRotation(ch.Rotations[k])
		case scenemodel.GLBPathScale:
			ch.Node.SetScale(ch.Scales[k])
		}
	}
}

// posedCorners returns, per material name, the world corners of the triangles drawn with it in order, skinned parts posed by their joints.
func posedCorners(b *scenemodel.Built) map[string][]math3d.Vec3 {
	out := map[string][]math3d.Vec3{}
	for _, d := range b.Drawables {
		w := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, i := range p.Mesh.Indices {
				pos := p.Mesh.Positions[i]
				if p.Skin == nil || d.Skin == nil {
					out[p.Material.Name] = append(out[p.Material.Name], w.TransformPoint(pos))
					continue
				}
				var sum math3d.Vec3
				wt := p.Skin.Weights[i]
				for k, x := range [4]float32{wt.X, wt.Y, wt.Z, wt.W} {
					if x == 0 {
						continue
					}
					j := p.Skin.Joints[i][k]
					sum = sum.Add(d.Skin.Joints[j].WorldMatrix().Mul(d.Skin.InverseBind[j]).TransformPoint(pos).Scale(x))
				}
				out[p.Material.Name] = append(out[p.Material.Name], sum)
			}
		}
	}
	return out
}

func sameCorners(t *testing.T, what string, got, want map[string][]math3d.Vec3) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("%s: materials %d, want %d", what, len(got), len(want))
	}
	for name, ws := range want {
		gs := got[name]
		if len(gs) != len(ws) {
			t.Errorf("%s: %s has %d corners, want %d", what, name, len(gs), len(ws))
			continue
		}
		for i := range ws {
			if !near(gs[i], ws[i], 1e-5) {
				t.Errorf("%s: %s corner %d at %v, want %v", what, name, i, gs[i], ws[i])
				break
			}
		}
	}
}

// morphCorners returns, per object and target name, the position offsets of the corners of its triangles in order.
func morphCorners(b *scenemodel.Built) map[string][]math3d.Vec3 {
	out := map[string][]math3d.Vec3{}
	for _, d := range b.Drawables {
		names := d.MorphTargetNames()
		for pi, p := range d.Parts {
			for ti, tg := range d.MorphTargets(pi) {
				key := d.Object + "/" + names[ti]
				for _, i := range p.Mesh.Indices {
					out[key] = append(out[key], tg.Positions[i])
				}
			}
		}
	}
	return out
}

// TestColladaExportRoundTrip exports what ReadCollada read from the hand-written, Blender and morph documents with sceneexportdae.EncodeDAE, reads the document back, and finds the same triangles per material at rest and at every key of every clip, the same materials, skins and morphs; encoding twice gives the same bytes and files.
func TestColladaExportRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		dae  string
		fsys fstest.MapFS
		dir  string
	}{
		{"hand", handDAE, fstest.MapFS{"model/tex/wood grain.png": {Data: pngBytes(t, color.NRGBA{120, 80, 40, 255})}}, "model"},
		{"blender", blenderDAE, fstest.MapFS{"wood.png": {Data: pngBytes(t, color.NRGBA{120, 80, 40, 255})}, "textures/bump.png": {Data: pngBytes(t, color.NRGBA{128, 128, 255, 255})}}, "."},
		{"morph", morphDAE, nil, "."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src, srcAnims, _, err := ReadCollada([]byte(tc.dae), tc.fsys, tc.dir)
			if err != nil {
				t.Fatal(err)
			}
			opts := sceneexportsolid.SolidOptions{MapPrefix: "out"}
			dae, files, tris, err := sceneexportdae.EncodeDAE(src, srcAnims, opts)
			if err != nil {
				t.Fatal(err)
			}
			dae2, files2, _, err := sceneexportdae.EncodeDAE(src, srcAnims, opts)
			if err != nil || !bytes.Equal(dae, dae2) || len(files) != len(files2) {
				t.Fatalf("two encodings differ (%v)", err)
			}
			fsys := fstest.MapFS{}
			for i, f := range files {
				if f.Name != files2[i].Name || !bytes.Equal(f.Data, files2[i].Data) {
					t.Errorf("file %s differs between encodings", f.Name)
				}
				fsys[f.Name] = &fstest.MapFile{Data: f.Data}
			}
			got, gotAnims, rep, err := ReadCollada(dae, fsys, ".")
			if err != nil {
				t.Fatalf("read back: %v\n%s", err, dae)
			}
			if len(rep.Dropped) > 0 {
				t.Errorf("read back with drops %+v", rep.Dropped)
			}
			if rep.Triangles != tris {
				t.Errorf("read %d triangles of %d written", rep.Triangles, tris)
			}
			sameCorners(t, "rest", posedCorners(got), posedCorners(src))
			for _, d := range src.Drawables {
				for _, p := range d.Parts {
					want := p.Material
					m := materialByName(got, want.Name)
					if m == nil {
						t.Errorf("material %s is missing", want.Name)
						continue
					}
					alpha := want.BaseColor.W
					if want.AlphaMode == 0 {
						alpha = 1
					}
					if !near(m.BaseColor.XYZ(), want.BaseColor.XYZ(), 1e-6) || math.Abs(float64(m.BaseColor.W-alpha)) > 1e-6 || math.Abs(float64(m.Roughness-want.Roughness)) > 1e-5 || m.Unlit != want.Unlit || m.DoubleSided != want.DoubleSided || m.AlphaMode != want.AlphaMode || !near(m.Emissive, want.Emissive, 1e-6) {
						t.Errorf("material %s = %+v, want %+v", want.Name, *m, want)
					}
					if (m.BaseColorTexture == nil) != (want.BaseColorTexture == nil) || (m.NormalTexture == nil) != (want.NormalTexture == nil) || (m.EmissiveTexture == nil) != (want.EmissiveTexture == nil) {
						t.Errorf("material %s maps %v %v %v, want %v %v %v", want.Name, m.BaseColorTexture, m.NormalTexture, m.EmissiveTexture, want.BaseColorTexture, want.NormalTexture, want.EmissiveTexture)
					}
				}
			}
			skins := func(b *scenemodel.Built) []string {
				var out []string
				for _, d := range b.Drawables {
					if d.Skin != nil {
						for _, j := range d.Skin.Joints {
							out = append(out, j.Name)
						}
					}
				}
				return out
			}
			if !slices.Equal(skins(got), skins(src)) {
				t.Errorf("skin joints %v, want %v", skins(got), skins(src))
			}
			gm, sm := morphCorners(got), morphCorners(src)
			if len(gm) != len(sm) {
				t.Errorf("morph targets %d, want %d", len(gm), len(sm))
			}
			for k, ws := range sm {
				for i := range ws {
					if i >= len(gm[k]) || !near(gm[k][i], ws[i], 1e-5) {
						t.Errorf("target %s corner %d offsets %v, want %v", k, i, gm[k], ws)
						break
					}
				}
			}
			for _, d := range src.Drawables {
				for _, g := range got.Drawables {
					if g.Object == d.Object && !slices.Equal(g.MorphWeights(), d.MorphWeights()) {
						t.Errorf("%s weights %v, want %v", d.Object, g.MorphWeights(), d.MorphWeights())
					}
				}
			}
			if len(gotAnims) != len(srcAnims) {
				t.Fatalf("%d clips, want %d", len(gotAnims), len(srcAnims))
			}
			for ai, a := range srcAnims {
				g := gotAnims[ai]
				if g.Name != a.Name || !slices.Equal(g.Times, a.Times) {
					t.Errorf("clip %q at %v, want %q at %v", g.Name, g.Times, a.Name, a.Times)
					continue
				}
				weights := func(an scenemodel.GLBAnimation) [][]float32 {
					var out [][]float32
					for _, ch := range an.Channels {
						if ch.Path == scenemodel.GLBPathWeights {
							out = append(out, ch.Weights...)
						}
					}
					return out
				}
				if gw, sw := weights(g), weights(a); len(gw) != len(sw) {
					t.Errorf("clip %s weight keys %v, want %v", a.Name, gw, sw)
				} else {
					for i := range sw {
						if !slices.Equal(gw[i], sw[i]) {
							t.Errorf("clip %s weight key %d %v, want %v", a.Name, i, gw[i], sw[i])
						}
					}
				}
				for k := range a.Times {
					poseKey(a, k)
					poseKey(g, k)
					sameCorners(t, a.Name, posedCorners(got), posedCorners(src))
				}
			}
		})
	}
}

// TestColladaExportSplitMorph exports a morphed drawable with a skinned part and a rigid one, which become two morph controllers, and keys the weights of both from the drawable's weight track.
func TestColladaExportSplitMorph(t *testing.T) {
	src, anims, _, err := ReadCollada([]byte(morphDAE), nil, ".")
	if err != nil {
		t.Fatal(err)
	}
	var lid *scenemodel.Drawable
	for _, d := range src.Drawables {
		if d.Skin != nil {
			lid = d
		}
	}
	if lid == nil || len(anims) != 1 {
		t.Fatalf("the fixture has no skinned drawable or %d clips", len(anims))
	}
	rigid := lid.Parts[0]
	rigid.Skin = nil
	lid.Parts = append(lid.Parts, rigid)
	if err := lid.SetMorphTargets(len(lid.Parts)-1, lid.MorphTargets(0)); err != nil {
		t.Fatal(err)
	}
	keys := make([][]float32, len(anims[0].Times))
	for k := range keys {
		keys[k] = []float32{float32(k+1) / float32(len(keys))}
	}
	anims[0].Channels = append(anims[0].Channels, scenemodel.GLBChannel{Node: lid.Node, Path: scenemodel.GLBPathWeights, Weights: keys})
	dae, _, _, err := sceneexportdae.EncodeDAE(src, anims, sceneexportsolid.SolidOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, gotAnims, _, err := ReadCollada(dae, nil, ".")
	if err != nil {
		t.Fatalf("read back: %v\n%s", err, dae)
	}
	if len(gotAnims) != 1 {
		t.Fatalf("%d clips, want 1", len(gotAnims))
	}
	keyed := map[*scene3d.Node][][]float32{}
	for _, ch := range gotAnims[0].Channels {
		if ch.Path == scenemodel.GLBPathWeights {
			keyed[ch.Node] = ch.Weights
		}
	}
	lids := 0
	for _, d := range got.Drawables {
		if len(d.MorphTargetNames()) == 0 {
			continue
		}
		w, ok := keyed[d.Node]
		if !ok {
			t.Errorf("%s (node %s) has morph targets but no weight track", d.Object, d.Node.Name)
			continue
		}
		if len(d.MorphTargetNames()) == 1 {
			lids++
			if !slices.EqualFunc(w, keys, slices.Equal) {
				t.Errorf("%s weight keys %v, want %v", d.Object, w, keys)
			}
		}
	}
	if lids != 2 {
		t.Errorf("%d one-target morphed drawables read back, want the lid's skinned and rigid parts\n%s", lids, dae)
	}
}

// TestColladaExportClashingMapNames exports two materials whose names sanitize to the same file name, each with its own base colour map, and a part without normals beside one with them: each map gets a PNG and an image of its own, and the group is written without normals so the reader generates them.
func TestColladaExportClashingMapNames(t *testing.T) {
	src, _, _, err := ReadCollada([]byte(handDAE), fstest.MapFS{"model/tex/wood grain.png": {Data: pngBytes(t, color.NRGBA{120, 80, 40, 255})}}, "model")
	if err != nil {
		t.Fatal(err)
	}
	d := src.Drawables[0]
	if len(d.Parts[0].Mesh.Normals) == 0 || len(d.Parts[0].Mesh.UVs) == 0 {
		t.Fatal("the fixture's first part has no normals or texture coordinates")
	}
	want := map[string]color.NRGBA{"金属": {200, 40, 40, 255}, "木材": {40, 200, 40, 255}}
	metal, wood := d.Parts[0], d.Parts[0]
	metal.Material.Name, metal.MaterialID = "金属", 100
	metal.Material.BaseColorTexture = &scenemodel.Texture{Name: "metal", Image: testImage(want["金属"])}
	wood.Material.Name, wood.MaterialID = "木材", 101
	wood.Material.BaseColorTexture = &scenemodel.Texture{Name: "wood", Image: testImage(want["木材"])}
	wood.Mesh.Normals = nil
	d.Parts = []scenemodel.Part{metal, wood}
	src.Drawables = src.Drawables[:1]
	dae, files, _, err := sceneexportdae.EncodeDAE(src, nil, sceneexportsolid.SolidOptions{MapPrefix: "out"})
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for _, f := range files {
		if _, ok := fsys[f.Name]; ok {
			t.Errorf("two maps are written as %s", f.Name)
		}
		fsys[f.Name] = &fstest.MapFile{Data: f.Data}
	}
	if len(fsys) != 2 {
		t.Fatalf("%d map files, want 2", len(fsys))
	}
	if n := bytes.Count(dae, []byte("<image ")); n != 2 {
		t.Errorf("%d image elements, want 2\n%s", n, dae)
	}
	if bytes.Contains(dae, []byte("NORMAL")) {
		t.Errorf("normals written for a group where one part has none\n%s", dae)
	}
	got, _, rep, err := ReadCollada(dae, fsys, ".")
	if err != nil {
		t.Fatalf("read back: %v\n%s", err, dae)
	}
	if len(rep.Dropped) > 0 {
		t.Errorf("read back with drops %+v", rep.Dropped)
	}
	seen := 0
	for _, gd := range got.Drawables {
		for _, p := range gd.Parts {
			c, ok := want[p.Material.Name]
			if !ok {
				continue
			}
			seen++
			tex := p.Material.BaseColorTexture
			if tex == nil || tex.Image == nil {
				t.Errorf("%s has no base colour map", p.Material.Name)
				continue
			}
			r, g, b, a := tex.Image.At(0, 0).RGBA()
			if (color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}) != c {
				t.Errorf("%s samples %v, want %v", p.Material.Name, tex.Image.At(0, 0), c)
			}
			if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
				t.Errorf("%s read back with %d normals for %d vertices", p.Material.Name, len(p.Mesh.Normals), len(p.Mesh.Positions))
			}
		}
	}
	if seen != 2 {
		t.Errorf("%d of the two materials read back", seen)
	}
}
