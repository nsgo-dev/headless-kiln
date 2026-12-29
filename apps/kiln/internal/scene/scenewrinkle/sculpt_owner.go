package scenewrinkle

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// SculptOwnership is who owns the final mesh of a sculpt: every primitive's vertices and the stray pieces of the main solid.
type SculptOwnership struct {
	// Owners lists every primitive, repeated copies one by one, in the order the sculpt expands them.
	Owners []scenesculpt.SculptOwnerUse
	// Fragments lists the main solid's pieces other than its largest, largest first; the shells of surface: separate groups are meant to stand apart and are not counted.
	Fragments []scenesculpt.SculptFragment
	// owner is each vertex's owning primitive, per part, -1 for none.
	owner [][]int32
	// shapes is, per primitive, whether it has any shape weight at some vertex.
	shapes []bool
}

// AnalyzeSculptOwners finds, on the final mesh of sc (a sculpt built by WrapSculptAsScene or BuildSculptShellScene, toWorld the transform its mesh modifiers applied), the primitive owning each vertex, every vertex blending on the field of the surface it came from, and the pieces of the main solid's surface: triangles connected through vertices welded by position, sorted by size, each piece but the largest a fragment owned by the primitive with the most weight at its centroid. data is the sculpt file, for the primitives' lines.
func AnalyzeSculptOwners(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, data []byte) (*SculptOwnership, error) {
	return AnalyzeSculptOwnersCtx(context.Background(), sc, f, toWorld, data)
}

// AnalyzeSculptOwnersCtx is AnalyzeSculptOwners that stops promptly when ctx is cancelled.
func AnalyzeSculptOwnersCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, data []byte) (*SculptOwnership, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 {
		return nil, errors.New("sculpt owners: expected one drawable")
	}
	if err := scenefloristry.TakeShellTags(sc, f); err != nil {
		return nil, err
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return nil, errors.New("sculpt owners: the mesh transform is not invertible")
	}
	shapes := make([]atomic.Bool, len(f.Prims))
	owner, err := sculptVertexOwnersCtx(ctx, sc, f, inv, scenesculpt.SculptOwnerPrimitive, shapes)
	if err != nil {
		return nil, err
	}
	o := &SculptOwnership{owner: owner, shapes: make([]bool, len(f.Prims))}
	for i := range shapes {
		o.shapes[i] = shapes[i].Load()
	}
	counts := make([]int, len(f.Prims))
	total := 0
	for _, part := range o.owner {
		for _, id := range part {
			if id >= 0 {
				counts[id]++
			}
			total++
		}
	}
	o.Owners = make([]scenesculpt.SculptOwnerUse, len(f.Prims))
	for i := range f.Prims {
		line, _ := scenesculpt.SculptFindField(data, f.Paths[i])
		u := scenesculpt.SculptOwnerUse{Primitive: f.Srcs[i], Field: f.Label(f.Paths[i]), Line: line, Vertices: counts[i]}
		if n := f.Names[f.Srcs[i]]; n != "" {
			u.Name = n + strings.TrimPrefix(f.Paths[i], loaderr.Path("primitives", f.Srcs[i]))
		}
		if total > 0 {
			u.VertexShare = math.Round(float64(counts[i])/float64(total)*1e6) / 1e6
		}
		o.Owners[i] = u
	}
	if !f.NoMain {
		o.Fragments = f.MainFragments(sc, inv)
	}
	return o, nil
}

// sculptVertexOwners is the owner of every vertex of every part of sc in the view by: the primitive with the largest shape weight (shapeBlend), its group (-1 for none), the material with the most colour weight, as PaintSculpt assigns materials, or the bone with the most skin weight, as SkinSculpt binds them (-1 without bones). Ties go to the lower index. In the view by primitive, shapes, when not nil, gets true for each primitive with any shape weight at a vertex.
func sculptVertexOwners(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, inv math3d.Mat4, by string) [][]int32 {
	out, _ := sculptVertexOwnersCtx(context.Background(), sc, f, inv, by, nil)
	return out
}

func sculptVertexOwnersCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, inv math3d.Mat4, by string, shapes []atomic.Bool) ([][]int32, error) {
	d := sc.Built.Drawables[0]
	out := make([][]int32, len(d.Parts))
	for pi := range d.Parts {
		pos := d.Parts[pi].Mesh.Positions
		ids := make([]int32, len(pos))
		if err := scenesculpt.ParallelChunksCtx(ctx, len(pos), func(lo, hi int) {
			w := make([]float64, len(f.Prims))
			matW := make([]float64, len(f.Materials))
			var ws *scenesculpt.SculptWeightScratch
			if by == scenesculpt.SculptOwnerBone && len(f.Bones) > 0 {
				ws = scenesubway.NewSculptWeightScratch(f)
			}
			for v := lo; v < hi; v++ {
				if (v&63) == 0 && ctx.Err() != nil {
					return
				}
				q := inv.TransformPoint(pos[v])
				x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
				sf := f.SurfaceField(sc.ShellTag(pi, v))
				switch by {
				case scenesculpt.SculptOwnerMaterial:
					sf.Blend(x, y, z, 0, w, nil, false)
					clear(matW)
					for i, wi := range w {
						matW[f.Prims[i].Mat] += wi
					}
					ids[v] = int32(scenesculpt.Argmax(matW))
				case scenesculpt.SculptOwnerBone:
					ids[v] = -1
					if ws != nil {
						js, bw := sf.BoneWeights(x, y, z, ws)
						ids[v] = int32(js[scenesculpt.Argmax([]float64{float64(bw.X), float64(bw.Y), float64(bw.Z), float64(bw.W)})])
					}
				default:
					sf.ShapeBlend(x, y, z, w)
					for i := range shapes {
						if w[i] > 0 && !shapes[i].Load() {
							shapes[i].Store(true)
						}
					}
					i := scenesculpt.Argmax(w)
					switch {
					case i < 0 || w[i] <= 0:
						ids[v] = -1
					case by == scenesculpt.SculptOwnerGroup:
						ids[v] = f.Prims[i].Group
					default:
						ids[v] = int32(i)
					}
				}
			}
		}); err != nil {
			return nil, err
		}
		out[pi] = ids
	}
	return out, nil
}

// Diagnostics adds the findings ownership settles to ds, the diagnostics kiln sculpt collected before extracting the surface: a sculpt-fragment warning on the line of the primitive owning each fragment, a sculpt-primitive-buried note for every union primitive that owns no vertex, a sculpt-cut-unused warning for every subtract or intersect none of whose copies shapes a vertex, and it turns each sculpt-thin-feature warning into a note unless its primitive owns a fragment or no vertex, and each sculpt-thin-feature note about a fine tip or rim into a warning when its primitive, in any of its repeated copies, owns a fragment, so a warning stays exactly where the mesh shows the damage.
func (o *SculptOwnership) Diagnostics(file string, data []byte, f *sceneclothedit2.SculptField, ds []diag.Diagnostic) []diag.Diagnostic {
	fragmented := map[int]bool{}
	// crumbs counts the fragments of each authored primitive, over its repeated copies, and firstCrumb is its largest one, since a tip note is reported once per authored primitive.
	crumbs := map[int]int{}
	firstCrumb := map[int]scenesculpt.SculptFragment{}
	for _, fr := range o.Fragments {
		fragmented[fr.Owner] = true
		src := f.Srcs[fr.Owner]
		if crumbs[src] == 0 {
			firstCrumb[src] = fr
		}
		crumbs[src]++
	}
	byPath := make(map[string]int, len(f.Paths))
	for i, p := range f.Paths {
		byPath[p] = i
	}
	for k := range ds {
		d := &ds[k]
		if d.Code != diag.CodeSculptThinFeature {
			continue
		}
		i, ok := byPath[d.Field]
		if !ok {
			continue
		}
		switch {
		case d.Severity == diag.Warning && !fragmented[i] && o.Owners[i].Vertices > 0:
			d.Severity = diag.Info
			d.Message += "; here it came out in one piece, so this is a note"
		case d.Severity == diag.Info && crumbs[f.Srcs[i]] > 0:
			// A fine tip or rim is meant to round off, but this one crumbled into stray pieces, so it is not left alone.
			src := f.Srcs[i]
			fr := firstCrumb[src]
			d.Severity = diag.Warning
			d.Message += fmt.Sprintf("; here it also left %s of the surface, each a sculpt-fragment warning on this line, so this is a warning", scenefbx.Plural(crumbs[src], "stray piece", "stray pieces"))
			d.Fix = f.FragmentFix(fr.Owner, &f.Prims[fr.Owner], f.Tag(f.Paths[fr.Owner]), fr)
		}
	}
	pieces := len(o.Fragments) + 1
	twin := f.MirrorTwins(o.Fragments)
	for k, fr := range o.Fragments {
		if twin[k] >= 0 && twin[k] < k {
			// The pair's warning went on its first fragment.
			continue
		}
		i := fr.Owner
		cp := &f.Prims[i]
		label := f.Tag(f.Paths[i])
		line, col := scenesculpt.SculptFindField(data, f.Paths[i])
		msg := fmt.Sprintf("%s owns a stray piece of the surface, %d triangles %.3g m across, %.3g m from the main body, so the mesh is %d separate pieces", label, fr.Triangles, fr.Size, fr.Gap, pieces)
		switch ax := "xyz"[max(f.MirAx, 0)]; {
		case twin[k] >= 0:
			msg = fmt.Sprintf("%s owns two stray pieces of the surface, mirror images of each other across the %c = 0 plane, each %d triangles %.3g m across, %.3g m from the main body, so the mesh is %d separate pieces", label, ax, fr.Triangles, fr.Size, fr.Gap, pieces)
		case f.MirAx >= 0 && cp.MirrorAxis != "":
			side := "+"
			if fr.Centroid[f.MirAx] < 0 {
				side = "-"
			}
			msg = fmt.Sprintf("%s owns a stray piece of the surface on its %s%c side, %d triangles %.3g m across, %.3g m from the main body, so the mesh is %d separate pieces", label, side, ax, fr.Triangles, fr.Size, fr.Gap, pieces)
		}
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptFragment,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    f.Paths[i],
			Message:  msg,
			Fix:      f.FragmentFix(i, cp, label, fr),
		})
	}
	for i := range f.Prims {
		cp := &f.Prims[i]
		if cp.Op != "union" || o.Owners[i].Vertices > 0 {
			continue
		}
		line, col := scenesculpt.SculptFindField(data, f.Paths[i])
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeSculptPrimitiveBuried,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    f.Paths[i],
			Message:  fmt.Sprintf("%s (%s) owns no vertex of the mesh: it lies inside other primitives, is cut away, or extracted nothing", f.Tag(f.Paths[i]), cp.Shape),
			Fix:      "nothing, if it only fills the inside; otherwise move or grow it until it reaches the surface",
		})
	}
	return append(ds, o.unusedCuts(file, data, f, ds)...)
}

// unusedCuts warns of each authored subtract and intersect that, in all its repeated copies, shapes no vertex of the mesh. One in a group whose shell ds, the findings so far, says is empty is left out: it cut away what it would have shaped.
func (o *SculptOwnership) unusedCuts(file string, data []byte, f *sceneclothedit2.SculptField, ds []diag.Diagnostic) []diag.Diagnostic {
	used := map[int]bool{}
	empty := map[int]bool{}
	for _, s := range f.Shells {
		if slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.Code == diag.CodeSculptShellEmpty && d.Field == s.Path }) {
			empty[s.Group] = true
		}
	}
	for i := range f.Prims {
		used[f.Srcs[i]] = used[f.Srcs[i]] || o.shapes[i]
	}
	var out []diag.Diagnostic
	for i := range f.Prims {
		cp := &f.Prims[i]
		if (cp.Op != "subtract" && cp.Op != "intersect") || used[f.Srcs[i]] || empty[int(cp.Group)] {
			continue
		}
		// The first copy speaks for all of them.
		used[f.Srcs[i]] = true
		line, col := scenesculpt.SculptFindField(data, f.Paths[i])
		why, fix := "it misses the solid, or primitives after it fill what it cut", "move or grow the shape so it crosses the surface, or put it after the primitives it is to cut"
		if cp.Op == "intersect" {
			why, fix = "the solid lies inside it", "move or shrink the shape so the surface crosses it, or remove it"
		}
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptCutUnused,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    f.Paths[i],
			Message:  fmt.Sprintf("%s (op: %s) shapes no vertex of the mesh: %s", f.Tag(f.Paths[i]), cp.Op, why),
			Fix:      fix,
		})
	}
	return out
}

// View is the owner of every vertex of sc, per part, in the view by (SculptOwnerPrimitive, SculptOwnerGroup, SculptOwnerMaterial or SculptOwnerBone), and a legend of the owners holding at least one vertex in id order, without the screen positions only a camera gives: the primitive's index in the expanded list, the group's, the material's (0 the document's own) or the bone's, -1 for vertices of no group or no bone.
func (o *SculptOwnership) View(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, data []byte, by string) ([][]int32, []scenesculpt.SculptLegendEntry, error) {
	ids := o.owner
	if by != scenesculpt.SculptOwnerPrimitive {
		inv, ok := toWorld.Inverse()
		if !ok {
			return nil, nil, errors.New("sculpt owners: the mesh transform is not invertible")
		}
		ids = sculptVertexOwners(sc, f, inv, by)
	}
	counts := map[int32]int{}
	total := 0
	for _, part := range ids {
		for _, id := range part {
			counts[id]++
			total++
		}
	}
	var legend []scenesculpt.SculptLegendEntry
	for id := int32(-1); int(id) < max(len(f.Prims), len(f.Groups), len(f.Materials), len(f.Bones)); id++ {
		n := counts[id]
		if n == 0 {
			continue
		}
		e := scenesculpt.SculptLegendEntry{ID: int(id), Colour: scenesculpt.SculptOwnerColour(int(id)), VertexShare: math.Round(float64(n)/float64(total)*1e6) / 1e6}
		field := ""
		switch {
		case id < 0:
			e.Name = "(no " + by + ")"
		case by == scenesculpt.SculptOwnerPrimitive:
			field, e.Name = f.Paths[id], f.Tag(f.Paths[id])
		case by == scenesculpt.SculptOwnerGroup:
			field, e.Name = loaderr.Path("groups", int(id)), f.Groups[id].Name
		case by == scenesculpt.SculptOwnerMaterial:
			e.Name = f.Materials[id].Name
			if id > 0 {
				field = loaderr.Path("materials", int(id)-1)
			}
		default:
			field, e.Name = loaderr.Path("bones", int(id)), f.Bones[id].Name
		}
		if field != "" {
			e.Line, _ = scenesculpt.SculptFindField(data, field)
		}
		legend = append(legend, e)
	}
	return ids, legend, nil
}
