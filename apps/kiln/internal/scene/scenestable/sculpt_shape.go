package scenestable

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SculptShapeField is one compiled shape of a sculpt: the field the sculpt has with the shape applied, and how far and which way each primitive moved.
type SculptShapeField struct {
	// Name is the shape's name and Path its field path, shapes[i].
	Name, Path string
	Field      *sceneclothedit2.SculptField `json:"-" yaml:"-" xml:"-"`
	// moves holds, for each primitive of the sculpt, the rigid motion that carries it to its place in the shape, nil for one the shape leaves where it is.
	Moves []*scenesculpt.ShapeMove `json:"-" yaml:"-" xml:"-"`
	// moved is whether any primitive moved, and band the width the moved primitives' weights blend over (carry).
	moved bool
	band  float64
	// blink is whether the shape closes the eyes that blink, look where it turns them and eyesOnly whether it changes nothing else, so that Field is the sculpt's own.
	blink    bool
	look     [2]float64
	eyesOnly bool
}

// CompileSculptShapes checks doc's shapes and compiles each into the field the sculpt has with it applied, at the resolution CompileSculpt compiled base for. A value problem is a *SculptFieldError naming the shape's key; a problem the shape causes elsewhere names the primitive's key and says which shape caused it.
func CompileSculptShapes(doc *scenesculpt.SculptDoc, resOverride int, base *sceneclothedit2.SculptField) ([]*SculptShapeField, error) {
	doc = sceneclothedit2.CompleteSculpt(doc, resOverride)
	if len(doc.Shapes) == 0 {
		return nil, nil
	}
	if len(doc.Shapes) > scenesculpt.SculptMaxShapes {
		return nil, scenesculpt.SculptFieldErr("shapes", "declares %d shapes, more than the %d a sculpt may have", len(doc.Shapes), scenesculpt.SculptMaxShapes)
	}
	byName := map[string]int{}
	for i, n := range base.Names {
		if n != "" {
			byName[n] = i
		}
	}
	frames := map[string]bool{}
	for _, f := range doc.Frames {
		frames[strings.TrimSpace(f.Name)] = true
	}
	seen := map[string]int{}
	out := make([]*SculptShapeField, 0, len(doc.Shapes))
	for si := range doc.Shapes {
		s := &doc.Shapes[si]
		path := loaderr.Path("shapes", si)
		name := strings.TrimSpace(s.Name)
		switch {
		case name == "":
			return nil, scenesculpt.SculptFieldErrFix(path, "add name: the morph target's name, which animations key as morph.<name>", "every shape needs a name")
		case !scenesculpt.SculptNameRE.MatchString(name):
			return nil, scenesculpt.SculptFieldErrFix(loaderr.Join(path, "name"), "use letters, digits, _, . and - only", "a shape's name is made of letters, digits, _, . and -, got %q", name)
		case len(s.Frames) == 0 && len(s.Primitives) == 0 && !s.EyesOnly():
			return nil, scenesculpt.SculptFieldErrFix(path, "list the frames or primitives it changes", "shape %q changes nothing", name)
		}
		if j, dup := seen[name]; dup {
			return nil, scenesculpt.SculptFieldErrFix(loaderr.Join(path, "name"), "give each shape its own name", "shapes[%d] is already named %q", j, name)
		}
		seen[name] = si
		if s.EyesOnly() {
			out = append(out, &SculptShapeField{Name: name, Path: path, Field: base, blink: s.Blink, look: s.Look, eyesOnly: true})
			continue
		}

		v := *doc
		v.Shapes = nil
		v.Primitives = slices.Clone(doc.Primitives)
		for _, fn := range slices.Sorted(maps.Keys(s.Frames)) {
			ff := func(key string) string { return loaderr.Join(path, "frames", fn, key) }
			if !frames[strings.TrimSpace(fn)] {
				return nil, scenesculpt.SculptFieldErr(loaderr.Join(path, "frames", fn), "shape %q names unknown frame %q (declare it under frames)", name, fn)
			}
			if err := scenesculpt.CheckFramePose(ff, s.Frames[fn]); err != nil {
				return nil, err
			}
		}
		v.ShapeFrames, v.ShapePath, v.CoverPlans = s.Frames, path, base.CoverPlans
		// edited maps the path of each primitive key the shape sets to the shape's own, so an error on it points at the shape.
		edited := map[string]string{}
		for _, pn := range slices.Sorted(maps.Keys(s.Primitives)) {
			e := s.Primitives[pn]
			ef := func(key string) string { return loaderr.Join(path, "primitives", pn, key) }
			i, ok := byName[strings.TrimSpace(pn)]
			if !ok {
				return nil, scenesculpt.SculptFieldErrFix(loaderr.Join(path, "primitives", pn), "give that primitive the name, or use a name under primitives", "shape %q names unknown primitive %q", name, pn)
			}
			p := &v.Primitives[i]
			if strings.ToLower(strings.TrimSpace(p.Op)) == "paint" {
				return nil, scenesculpt.SculptFieldErr(loaderr.Join(path, "primitives", pn), "%q is a paint primitive, which changes no surface, so the shape has nothing to change on it", pn)
			}
			entries := e.Entries()
			if len(entries) == 0 {
				return nil, scenesculpt.SculptFieldErrFix(loaderr.Join(path, "primitives", pn), "set move or a key that shapes the primitive", "shape %q changes nothing on %q", name, pn)
			}
			sh := strings.ToLower(strings.TrimSpace(p.Shape))
			allowed := scenesculpt.SculptFitFields[sh]
			for _, en := range entries {
				if en.Key != "move" && !slices.Contains(allowed, en.Key) {
					return nil, scenesculpt.SculptFieldErrFix(ef(en.Key), "change move or "+strings.Join(allowed, ", "), "a shape can change only what shapes a %s's surface, not %s", sh, en.Key)
				}
				if err := scenesculpt.CheckFinite(ef(en.Key), en.Vs...); err != nil {
					return nil, err
				}
				edited[loaderr.Path("primitives", i, en.Key)] = ef(en.Key)
			}
			e.Apply(p)
		}
		f, err := sceneclothedit2.CompileSculpt(&v, resOverride)
		if err != nil {
			if fe, ok := errors.AsType[*scenesculpt.SculptFieldError](err); ok {
				c := *fe
				if p, ok := edited[c.Field]; ok {
					c.Field = p
				}
				c.Msg = fmt.Sprintf("with shape %q: %s", name, c.Msg)
				return nil, &c
			}
			return nil, fmt.Errorf("with shape %q: %w", name, err)
		}
		if len(f.Prims) != len(base.Prims) || len(f.Shells) != len(base.Shells) {
			return nil, scenesculpt.SculptFieldErr(path, "shape %q changes how many primitives or shells the sculpt has", name)
		}
		sf := &SculptShapeField{Name: name, Path: path, Field: f, blink: s.Blink, look: s.Look, Moves: make([]*scenesculpt.ShapeMove, len(base.Prims))}
		sf.band = base.SkinBlend
		for i := range base.Prims {
			m := scenesculpt.PrimMove(&base.Prims[i], &f.Prims[i])
			sf.Moves[i] = m
			if m != nil {
				sf.moved = true
				// The blend is at least as wide as the farthest the primitive's surface travels, so a part that moves far stretches the surface over a band that wide rather than over its k.
				sf.band = math.Max(sf.band, scenesculpt.PrimTravel(&base.Prims[i], m))
			}
		}
		out = append(out, sf)
	}
	return out, nil
}

// SculptMorphs is the morph targets of a sculpt's final mesh, one per shape.
type SculptMorphs struct {
	// Names are the shapes' names, in file order, and Targets the targets of each part of the mesh, indexed by part and then shape, aligned with the part's vertices.
	Names   []string
	Targets [][]render3d.MorphTarget
	Shapes  []scenesculpt.SculptShapeInfo
}

// MorphSculpt computes the morph target of every shape for the final mesh of sc, a sculpt built by WrapSculptAsScene or BuildSculptShellScene whose modifiers applied toWorld. Each vertex is first moved onto the sculpt's own surface (smoothing and decimation leave it a little off) and then carried towards the shape: by the rigid motions of the primitives the shape moves, blended by their shape weights there as bone weights blend a skin, and onto the shape's surface by Newton steps along the field's gradient. Its offset is the difference of the two surface points, so a vertex keeps the place smoothing gave it, and its normal turns by the rotation between the two surfaces' normals, so split and smoothed normals stay as they are. A vertex the shape does not reach keeps an offset of exactly zero. The drawable's parts get the targets through Drawable.SetMorphTargets, named after the shapes. data is the sculpt file, for the shapes' lines.
func MorphSculpt(sc *sceneclothedit1.Scene, base *sceneclothedit2.SculptField, shapes []*SculptShapeField, toWorld math3d.Mat4, data []byte) (*SculptMorphs, error) {
	return MorphSculptCtx(context.Background(), sc, base, shapes, toWorld, data)
}

// MorphSculptCtx is MorphSculpt that stops promptly when ctx is cancelled.
func MorphSculptCtx(ctx context.Context, sc *sceneclothedit1.Scene, base *sceneclothedit2.SculptField, shapes []*SculptShapeField, toWorld math3d.Mat4, data []byte) (*SculptMorphs, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		return nil, errors.New("sculpt shapes: expected one drawable")
	}
	if err := scenefloristry.TakeShellTags(sc, base); err != nil {
		return nil, err
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return nil, errors.New("sculpt shapes: the mesh transform is not invertible")
	}
	scale := float64(toWorld.TransformDir(math3d.Vec3{X: 1}).Len())
	voxel := base.InternalVoxel
	parts := sc.Built.Drawables[0].Parts
	out := &SculptMorphs{Targets: make([][]render3d.MorphTarget, len(parts))}
	// rest is each vertex in sculpt space moved onto the sculpt's surface, and restG the field's gradient there.
	rest := make([][][3]float64, len(parts))
	restG := make([][][3]float64, len(parts))
	eyesOnly := !slices.ContainsFunc(shapes, func(s *SculptShapeField) bool { return !s.eyesOnly })
	for pi := range parts {
		out.Targets[pi] = make([]render3d.MorphTarget, len(shapes))
		if eyesOnly {
			continue
		}
		pos := parts[pi].Mesh.Positions
		rest[pi] = make([][3]float64, len(pos))
		restG[pi] = make([][3]float64, len(pos))
		if err := scenesculpt.ParallelChunksCtx(ctx, len(pos), func(lo, hi int) {
			for v := lo; v < hi; v++ {
				if (v&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(pos[v])
				rest[pi][v], restG[pi][v], _ = base.SurfaceField(sc.ShellTag(pi, v)).Project([3]float64{float64(q.X), float64(q.Y), float64(q.Z)}, voxel)
			}
		}); err != nil {
			return nil, err
		}
	}
	eyes := base.Eyes()
	lenses := make([]*sceneeyes.Lens, len(base.Shells)+1)
	for k := range base.Shells {
		lenses[k+1] = base.Lens(int32(k + 1))
	}
	for si, s := range shapes {
		out.Names = append(out.Names, s.Name)
		line, _ := scenesculpt.SculptFindField(data, s.Path)
		info := scenesculpt.SculptShapeInfo{Name: s.Name, Field: s.Path, Line: line, Eyes: s.blink || s.look != [2]float64{}, EyesOnly: s.eyesOnly}
		for pi := range parts {
			m := &parts[pi].Mesh
			n := len(m.Positions)
			hasNormals := len(m.Normals) == n
			t := render3d.MorphTarget{Positions: make([]math3d.Vec3, n)}
			if hasNormals {
				t.Normals = make([]math3d.Vec3, n)
			}
			matched := make([]bool, n)
			if err := scenesculpt.ParallelChunksCtx(ctx, n, func(lo, hi int) {
				w := make([]float64, len(base.Prims))
				mirrored := make([]bool, len(base.Prims))
				for v := lo; v < hi; v++ {
					if (v&63) == 0 && ctx.Err() != nil {
						return
					}
					tag := sc.ShellTag(pi, v)
					if s.eyesOnly {
						matched[v] = true
						at := inv.TransformPoint(m.Positions[v])
						p, n0 := scenecore3.V64(at), [3]float64{0, 0, 1}
						if hasNormals {
							n0 = scenesculpt.Unit3(scenecore3.V64(inv.TransformDir(m.Normals[v])))
						}
						q, n1 := eyes.Move(tag, s.blink, s.look, p, n0)
						d := scenecore3.Sub3(q, p)
						if scenesculpt.Norm3(d) <= 1e-3*scenesculpt.ShapeTolerance*voxel {
							continue
						}
						t.Positions[v] = toWorld.TransformDir(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
						if hasNormals && n1 != n0 {
							w := toWorld.TransformDir(math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])}).Norm()
							t.Normals[v] = w.Sub(m.Normals[v])
						}
						continue
					}
					if l := lenses[max(tag, 0)]; l != nil {
						// A lens's vertices go where the same places of it are in the shape, rather than to the nearest point of that.
						matched[v] = true
						at := inv.TransformPoint(m.Positions[v])
						p, n0 := scenecore3.V64(at), [3]float64{0, 0, 1}
						if hasNormals {
							n0 = scenesculpt.Unit3(scenecore3.V64(inv.TransformDir(m.Normals[v])))
						}
						q, n1 := l.Morph(s.Field.Lens(tag), s.blink, p, n0)
						if s.look != [2]float64{} {
							e, _ := eyes.Move(tag, false, s.look, p, n0)
							q = scenecore1.Add3(q, scenecore3.Sub3(e, p))
						}
						d := scenecore3.Sub3(q, p)
						if scenesculpt.Norm3(d) <= 1e-6*l.Eye.Half() {
							continue
						}
						t.Positions[v] = toWorld.TransformDir(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
						if hasNormals {
							w := toWorld.TransformDir(math3d.Vec3{X: float32(n1[0]), Y: float32(n1[1]), Z: float32(n1[2])}).Norm()
							t.Normals[v] = w.Sub(m.Normals[v])
						}
						continue
					}
					if base.Vanes(tag) != nil {
						// Feathers are laid anew on a body that moves, in other numbers, so they stay as they are.
						matched[v] = true
						continue
					}
					p := rest[pi][v]
					goal := p
					if s.moved {
						goal = s.carry(base.SurfaceField(tag), p, w, mirrored)
					}
					q, g, ok := s.Field.SurfaceField(tag).Project(goal, voxel)
					matched[v] = ok
					if s.blink || s.look != [2]float64{} {
						// The eyes that are part of this surface move from where the shape leaves them.
						e, _ := eyes.Move(tag, s.blink, s.look, p, [3]float64{0, 0, 1})
						q = scenecore1.Add3(q, scenecore3.Sub3(e, p))
					}
					d := scenecore3.Sub3(q, p)
					if scenesculpt.Norm3(d) <= scenesculpt.ShapeTolerance*voxel {
						continue
					}
					t.Positions[v] = toWorld.TransformDir(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
					if hasNormals {
						r := scenesculpt.RotationBetween(scenesculpt.Unit3(restG[pi][v]), scenesculpt.Unit3(g))
						nv := m.Normals[v]
						rn := scenesculpt.RotateAbout(r, [3]float64{}, [3]float64{float64(nv.X), float64(nv.Y), float64(nv.Z)})
						t.Normals[v] = math3d.Vec3{X: float32(rn[0]) - nv.X, Y: float32(rn[1]) - nv.Y, Z: float32(rn[2]) - nv.Z}
					}
				}
			}); err != nil {
				return nil, err
			}
			for v := range n {
				l := float64(t.Positions[v].Len())
				if l > scenesculpt.ShapeMatched*voxel*scale {
					info.Vertices++
				}
				info.MaxMove = math.Max(info.MaxMove, l)
				if !matched[v] {
					if info.Unmatched == 0 {
						q := m.Positions[v]
						info.UnmatchedAt = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
					}
					info.Unmatched++
				}
			}
			out.Targets[pi][si] = t
		}
		info.MaxMove = scenesculpt.RoundSig(info.MaxMove)
		out.Shapes = append(out.Shapes, info)
	}
	// The drawable carries the targets, so the exporter writes them and morph.<name> poses the drawable.
	d := sc.Built.Drawables[0]
	for pi := range parts {
		ts := make([]scenemodel.MorphTarget, len(shapes))
		for si, t := range out.Targets[pi] {
			ts[si] = scenemodel.MorphTarget{Name: out.Names[si], Positions: t.Positions, Normals: t.Normals}
		}
		if err := d.SetMorphTargets(pi, ts); err != nil {
			return nil, fmt.Errorf("sculpt shapes: %w", err)
		}
	}
	return out, nil
}

// carry moves p, a point on the surface of f, by the rigid motions of the primitives the shape moves, each weighted by its shape weight at p (a mirrored primitive's reflection by its reflected motion), leaving the share of the primitives that stay where they are at p.
func (s *SculptShapeField) carry(f *sceneclothedit2.SculptField, p [3]float64, w []float64, mirrored []bool) [3]float64 {
	f.BlendOf(nil, p[0], p[1], p[2], s.band, w, mirrored, scenesculpt.BlendShape)
	out := p
	for i, m := range s.Moves {
		if m == nil || w[i] == 0 {
			continue
		}
		q := p
		ax := -1
		if mirrored[i] {
			ax = scenesculpt.AxisIdx(f.Prims[i].MirrorAxis)
		}
		if ax >= 0 {
			q[ax] = -q[ax]
		}
		q = m.Apply(q)
		if ax >= 0 {
			q[ax] = -q[ax]
		}
		out = scenecore1.Add3(out, scenesculpt.Scale3(scenecore3.Sub3(q, p), w[i]))
	}
	return out
}

// Apply adds the targets of shape si at weight to the positions and normals of sc's parts, as a renderer evaluating the morph target would, so a preview can show the shape.
func (m *SculptMorphs) Apply(sc *sceneclothedit1.Scene, si int, weight float32) {
	parts := sc.Built.Drawables[0].Parts
	for pi := range parts {
		mesh := &parts[pi].Mesh
		t := m.Targets[pi][si]
		pos := slices.Clone(mesh.Positions)
		for v, d := range t.Positions {
			pos[v] = pos[v].Add(d.Scale(weight))
		}
		mesh.Positions = pos
		if len(t.Normals) == len(mesh.Normals) && len(t.Normals) > 0 {
			nrm := slices.Clone(mesh.Normals)
			for v, d := range t.Normals {
				nrm[v] = nrm[v].Add(d.Scale(weight)).Norm()
			}
			mesh.Normals = nrm
		}
	}
}
