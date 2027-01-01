package sceneimport

import (
	"fmt"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/alembic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// IsAlembic reports whether name is an Alembic .abc file.
func IsAlembic(name string) bool { return strings.EqualFold(path.Ext(name), ".abc") }

// maxMorphDeltas bounds what an animated cache's morph targets hold, about 400 MB of them in the GLB: each sample after the first of a moving mesh adds a target of an offset per point, another per normal when the normals move too, and a weight at each of the clip's samples.
var maxMorphDeltas = 1 << 25

// ReadAlembic reads an Ogawa Alembic archive, as alembic.Decode reads it, into a built scene and its clip in glTF's frame, which is Alembic's: Y up, its units taken for metres. Each Xform is a node at its first sample's matrix and each PolyMesh or SubD a drawable of the default material on its Xform's node, its normals and texture coordinates kept. A cache whose points move becomes morph targets, one for each sample after the first, which the clip "animation" keys one at a time at the samples' times, so the clip plays the cache's positions at each sample and blends linearly between them; moving normals become the targets' normal offsets. Animated Xforms key the same clip. Normals that change while the points do not keep their first sample. Curves are left out, and so is what Decode skips; the report lists them, and gives the samples' count and rate only when the clip keys something.
func ReadAlembic(data []byte) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, error) {
	rep := Report{Format: "alembic"}
	a, dr, err := alembic.Decode(data)
	if err != nil {
		return nil, nil, rep, fmt.Errorf("scene: %w", err)
	}
	rep.Creator, rep.Polygons = a.Application, dr.Polygons
	for _, s := range dr.Skipped {
		rep.Dropped = append(rep.Dropped, Drop{Kind: s.Kind, Target: s.Target, Detail: s.Detail})
	}
	bd := newBuilder(&rep)
	sc := &ixScene{up: "y", unit: 1}
	clip := ixClip{name: "animation"}
	for _, t := range dr.Times {
		clip.times = append(clip.times, t-dr.Times[0])
	}
	deltas := 0
	var node func(x *alembic.Xform, at string) (*ixNode, error)
	node = func(x *alembic.Xform, at string) (*ixNode, error) {
		at += "/" + x.Name
		n := &ixNode{name: x.Name, m: polymesh.Mat4(x.Matrices[0])}
		if len(x.Matrices) > 1 {
			ch := ixChannel{node: n}
			for _, m := range x.Matrices {
				ch.matrices = append(ch.matrices, polymesh.Mat4(m))
			}
			clip.channels = append(clip.channels, ch)
		}
		for _, m := range x.Meshes {
			im := &ixMesh{name: m.Name, pos: vec64s(m.P[0]), groups: [][]uint32{m.Triangles}, faces: [][]uint32{m.Faces}}
			if m.N != nil {
				im.nrm = vec64s(m.N[0])
			}
			if m.UV != nil {
				im.uv = make([][2]float64, len(m.UV))
				for i, uv := range m.UV {
					// ixMesh keeps V up, as Alembic stores it; Decode gives glTF's V down.
					im.uv[i] = [2]float64{float64(uv[0]), 1 - float64(uv[1])}
				}
			}
			d := ixDraw{mesh: im}
			if len(m.P) > 1 {
				per := len(m.P[0]) + len(m.P)
				if len(m.N) > 1 {
					per += len(m.N[0])
				}
				if deltas += (len(m.P) - 1) * per; deltas > maxMorphDeltas {
					return nil, fmt.Errorf("scene: the Alembic cache moves %d points over %d samples, more than the %d offsets and weights Kiln turns into morph targets", len(m.P[0]), len(m.P), maxMorphDeltas)
				}
				morph := &ixMorph{weights: make([]float64, len(m.P)-1)}
				w := ixWeights{morph: morph, values: make([][]float64, len(m.P))}
				for f := range m.P {
					w.values[f] = make([]float64, len(m.P)-1)
					if f == 0 {
						continue
					}
					w.values[f][f-1] = 1
					morph.names = append(morph.names, fmt.Sprintf("frame%d", f))
					t := ixTarget{pos: offsets(m.P[f], m.P[0])}
					if len(m.N) > 1 {
						t.nrm = offsets(m.N[f], m.N[0])
					}
					im.targets = append(im.targets, t)
				}
				d.morph = morph
				clip.weights = append(clip.weights, w)
			} else if len(m.N) > 1 {
				bd.drop("normals", at+"/"+m.Name, "the normals change over time while the points do not; their first sample is kept")
			}
			n.draws = append(n.draws, d)
		}
		for _, c := range x.Curves {
			bd.drop("curves", at+"/"+c.Name, "curves are left out; only meshes are converted")
		}
		for _, c := range x.Xforms {
			k, err := node(c, at)
			if err != nil {
				return nil, err
			}
			n.kids = append(n.kids, k)
		}
		return n, nil
	}
	for _, x := range a.Xforms {
		n, err := node(x, "")
		if err != nil {
			return nil, nil, rep, err
		}
		sc.roots = append(sc.roots, n)
	}
	if len(clip.times) > 1 {
		sc.clips = append(sc.clips, clip)
	}
	b, anims, err := bd.build(sc)
	// A static archive sampled over a frame range has times but no clip, so it is not reported as animated.
	if err == nil && len(rep.Clips) > 0 {
		rep.Frames, rep.FPS = a.Frames, a.FPS
	}
	return b, anims, rep, err
}

func vec64s(vs [][3]float32) [][3]float64 {
	out := make([][3]float64, len(vs))
	for i, v := range vs {
		out[i] = [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
	}
	return out
}

// offsets returns each point of vs less the same point of base.
func offsets(vs, base [][3]float32) [][3]float64 {
	out := make([][3]float64, len(vs))
	for i, v := range vs {
		out[i] = [3]float64{float64(v[0] - base[i][0]), float64(v[1] - base[i][1]), float64(v[2] - base[i][2])}
	}
	return out
}

// ConvertAlembic converts an Alembic archive to a GLB, as ReadAlembic reads it.
func ConvertAlembic(data []byte) ([]byte, Report, error) {
	b, anims, rep, err := ReadAlembic(data)
	if err != nil {
		return nil, rep, err
	}
	glb, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		return nil, rep, fmt.Errorf("scene: write the Alembic cache as GLB: %w", err)
	}
	return glb, rep, nil
}
