package sceneclothedit2

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/glassdepth"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefeather"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneglass"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehand"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenetailor"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// SculptField is a compiled sculpt document: its primitives, materials and sampling grid, ready to polygonise and to answer distance and blend-weight queries in the sculpt's own space.
type SculptField struct {
	Prims []scenesculpt.CompiledPrim `json:"-" yaml:"-" xml:"-"`
	// groups are the blend groups in file order, and order the primitives in the order the fold visits them: file order, except that each group's members come together, in file order, at the position of its first member.
	Groups        []scenesculpt.CompiledGroup `json:"-" yaml:"-" xml:"-"`
	order         []int32
	Materials     []scenesculpt.SculptSurface `json:"-" yaml:"-" xml:"-"`
	MinB          [3]float64                  `json:"-" yaml:"-" xml:"-"`
	InternalVoxel float64
	Nx            int `json:"-" yaml:"-" xml:"-"`
	Ny            int
	Nz            int
	MirAx         int `json:"-" yaml:"-" xml:"-"`
	Half          int `json:"-" yaml:"-" xml:"-"`
	// res is the resolution the grid was sized for, and span and inflation the unpadded longest side of the sampled box and the most the smooth unions can swell the surface, from which sculptPadVoxel sizes the grid for any resolution.
	Res       int `json:"-" yaml:"-" xml:"-"`
	span      float64
	inflation float64
	// solid is the box that the main solid's grid samples before its padding, and the widest blend in it, for a grid of another resolution.
	solid struct {
		lo, hi [3]float64
		k      float64
	}
	// bones is the skeleton in file order (parents first) and skinBlend the blend radius of the skin weights, both unused without bones.
	Bones     []scenesculpt.InternalSculptBone `json:"-" yaml:"-" xml:"-"`
	SkinBlend float64
	// snaps lists every anchor surface snapping moved, in file order, in sculpt space.
	snaps []scenesculpt.SculptSnapUse
	// notes are the compile's warnings, which SculptNoteDiagnostics reports.
	notes []scenesculpt.SculptNote
	// lowered are the shells fitShells sampled at less than their resolution.
	lowered []scenesculpt.SculptNote
	// frames are the compiled local frames in file order, pose applied.
	frames []scenesculpt.InternalSculptFrame
	// paths is each primitive's field path, "primitives[i]" or a repeated copy's "primitives[i]#j", and srcs the index i in the file's primitives list.
	Paths []string `json:"-" yaml:"-" xml:"-"`
	Srcs  []int    `json:"-" yaml:"-" xml:"-"`
	// laid marks the primitives, by their place in the document, that kiln laid for a body: its file has no line for them, so nothing is said about them.
	laid []bool
	// names is each authored primitive's name, "" for one without, indexed like the file's primitives list; label prints a path with it. tags is the name, or sculptTag's label of a primitive without one, which tag prints a path with for diagnostics and legends.
	Names []string `json:"-" yaml:"-" xml:"-"`
	tags  []string
	// shells are the separate groups' shells in group declaration order, then member order (sculpt_shell.go), and primShell each primitive's surface tag: 0 for the main solid, k for shells[k-1]; both nil without separate groups. noMain is whether every solid primitive is in a separate group, so the main solid has no surface. resKey is the field that set res, "" for the document's resolution.
	Shells    []sculptShell `json:"-" yaml:"-" xml:"-"`
	primShell []int32
	NoMain    bool
	ResKey    string `json:"-" yaml:"-" xml:"-"`
	// clip is, for a blend shell, 1 + the index of the group whose shell it is: the field is then the fused sculpt's cut to where that group's field is within the group's k, the fillet's reach (sculpt_shell.go). 0 for every other field.
	Clip int `json:"-" yaml:"-" xml:"-"`
	// clipAx is, for a blend shell sampled on one side of the mirror plane and reflected, 1 + the axis it is reflected across: its grid then bounds the reflection too, for what reads the field there, as the bake of its maps does. 0 for every other field.
	clipAx int
	// sharp lists every sharp primitive of the sculpt in file order with the boxes their gate tests a cell against, sized for this field's voxel; only those this field's fold visits gate its cells (sculpt_sharp.go).
	Sharp []scenesculpt.SculptSharpPrim `json:"-" yaml:"-" xml:"-"`
	// detail is the document's surface detail, applied to the whole folded field in sculpt space; nil for none.
	Detail *scenesculpt.CompiledDetail `json:"-" yaml:"-" xml:"-"`
	// deform is the document's domain warp, applied to the whole folded field in sculpt space; nil for none.
	deform *scenesculpt.CompiledDeform
	// noDetail leaves every detail layer out of the field, its intervals and its bounds: the field a snap reads, which targets the base surface.
	noDetail bool
	// normalLayers adds the `layer: normal` detail layers to the field and its bounds: the field BakeSculptNormals reads, on a copy of the meshed one.
	NormalLayers bool `json:"-" yaml:"-" xml:"-"`
	// CoverPlans are how each cover, by its authored index, laid its plates, for the shapes of the sculpt to lay the same ones.
	CoverPlans map[int][]scenesculpt.CoverPlan `json:"-" yaml:"-" xml:"-"`
	// lays is how each paint, by its index, was laid on the surface (layPaints).
	lays map[int]paintLay
	// aoRadius and aoStrength are the document's AO bake settings (0 and 1 when unset), and hasAOSettings / hasORMSettings record whether the file opted into automatic AO or ORM baking.
	aoRadius       float64
	aoStrength     float64
	hasAOSettings  bool
	hasORMSettings bool
	// draft enables fast draft extraction and painting (no sharp QEF, no Newton projection, brick-pruned single-pass painting).
	Draft bool `json:"-" yaml:"-" xml:"-"`
	// edges and groupEdges are how thin the wall gets that each cut, by primitive and by group, leaves of the solid (measureWalls), +Inf for none and nil when no cut leaves one.
	edges, groupEdges []float64
	// runs and groupRuns number the runs of cuts those walls are held by, all of one run cutting the same solid one after another, 0 for none, and cutK is the widest blend of a cut.
	runs, groupRuns []int32
	cutK            float64
	// slots and groupSlots mark the cuts whose own walls are not held, as they are too narrow for the grid themselves.
	slots, groupSlots []bool
	// held is set when the grid is too coarse for one of those walls.
	held bool
	// sampler samples the grid's corners on a hardware GPU (SetGPU), nil on the CPU.
	sampler *SculptGPU
}

// BuildSculptMesh evaluates doc's smooth-blended signed distance field on a padded voxel grid and extracts a watertight, outward-wound, analytical-normal triangle mesh via Surface Nets. A value problem is a *SculptFieldError naming its field, and a surface that does not come out closed is an error rather than a mesh with holes.
func BuildSculptMesh(doc *scenesculpt.SculptDoc, resOverride int) (render3d.Mesh, math3d.AABB, error) {
	f, err := CompileSculpt(doc, resOverride)
	if err != nil {
		return render3d.Mesh{}, math3d.AABB{}, err
	}
	return f.Polygonize()
}

// CompileSculpt validates doc and compiles it into a SculptField, sizing the sampling grid for resOverride (or the document's resolution when 0). A value problem is a *SculptFieldError naming its field.
func CompileSculpt(doc *scenesculpt.SculptDoc, resOverride int) (*SculptField, error) {
	return CompileSculptCtx(context.Background(), doc, resOverride)
}

// CompleteSculpt is doc with what its author left unsaid about its eyes, its clothes and its glass, for the field CompileSculpt compiles at resOverride.
func CompleteSculpt(doc *scenesculpt.SculptDoc, resOverride int) *scenesculpt.SculptDoc {
	doc, _ = completeGlass(context.Background(), scenehand.Complete(scenebody.Complete(scenetailor.Complete(scenefeather.Complete(doc)))), resOverride)
	return doc
}

// completeGlass is doc with its glass completed, and its field when that had to be compiled to tell whether it is glass: what is so by its name alone stays opaque when it lies on something, as the glass eyes of a head and the visor of a helmet do, since it would show that and not itself.
func completeGlass(ctx context.Context, doc *scenesculpt.SculptDoc, resOverride int) (*scenesculpt.SculptDoc, *SculptField) {
	done, named := sceneglass.Complete(doc)
	if len(named) == 0 {
		return done, nil
	}
	f, err := CompileSculptCtx(ctx, done, resOverride)
	if err != nil {
		return done, nil // the caller compiles it and gets the same error
	}
	var sealed []string
	for again := true; again; {
		again = false
		for _, name := range named {
			if !slices.Contains(sealed, name) && f.glassLies(doc, name, sealed) {
				sealed, again = append(sealed, name), true
			}
		}
	}
	if len(sealed) == 0 {
		return done, f
	}
	done, _ = sceneglass.Complete(sceneglass.Opaque(doc, sealed))
	return done, nil
}

// glassLies reports whether the glass doc names name lies on something nearly everywhere, sealed being those found to. Glass in the skin of a body, which shares a group with it, does.
func (f *SculptField) glassLies(doc *scenesculpt.SculptDoc, name string, sealed []string) bool {
	if f.deform != nil {
		return false
	}
	material := func(i int) string { return strings.TrimSpace(doc.Primitives[f.Srcs[i]].Material) }
	adds := func(i int) bool { return f.Prims[i].Op == "union" }
	var glass, opaque scenesculpt.SculptKeep
	var pieces []glassdepth.Piece
	var others []int
	keep := func(k *scenesculpt.SculptKeep, members []int32) {
		k.Prims, k.Span = append(k.Prims, members...), append(k.Span, make([][2]int32, len(members))...)
	}
	sort := func(members []int32) bool {
		own, clear := 0, 0
		solid := 0
		for _, m := range members {
			if i := int(m); adds(i) {
				solid++
				if material(i) == name {
					own++
				} else if f.Materials[f.Prims[i].Mat].Mat.Transmission > 0 && !slices.Contains(sealed, material(i)) {
					clear++
				}
			}
		}
		switch {
		case own > 0 && own < solid:
			return false
		case own > 0:
			keep(&glass, members)
			for _, m := range members {
				if i := int(m); adds(i) {
					lo, hi := scenesculpt.PrimBounds(&f.Prims[i])
					pieces = append(pieces, glassdepth.Piece{Box: glassdepth.Box{lo, hi}, At: func(p [3]float64) float64 {
						return f.PrimDistanceOf(i, nil, p[0], p[1], p[2])
					}})
				}
			}
		case clear == 0:
			keep(&opaque, members)
			for _, m := range members {
				if adds(int(m)) {
					others = append(others, int(m))
				}
			}
		}
		return true
	}
	seen := make([]bool, len(f.Groups))
	for i := range f.Prims {
		members := []int32{int32(i)}
		if g := f.Prims[i].Group; g >= 0 {
			if seen[g] {
				continue
			}
			seen[g], members = true, f.Groups[g].Members
		}
		if !sort(members) {
			return true
		}
	}
	if len(pieces) == 0 || len(others) == 0 {
		return false
	}
	at := func(k *scenesculpt.SculptKeep) func(p [3]float64) float64 {
		return func(p [3]float64) float64 { return f.SdfOf(k, p[0], p[1], p[2]) }
	}
	on, all := glassdepth.Field{Glass: at(&glass), Opaque: at(&opaque), Whose: func(p [3]float64) glassdepth.Box {
		best, least, mirrored := others[0], math.Inf(1), false
		for _, i := range others {
			if d, m := f.PrimDistance(i, p[0], p[1], p[2]); d < least {
				best, least, mirrored = i, d, m
			}
		}
		lo, hi := scenesculpt.PrimBounds(&f.Prims[best])
		if mirrored {
			ax := scenesculpt.AxisIdx(f.Prims[best].MirrorAxis)
			lo[ax], hi[ax] = -hi[ax], -lo[ax]
		}
		return glassdepth.Box{lo, hi}
	}}.Sealed(pieces)
	return all > 0 && on >= glassdepth.Share*all
}

// CompileSculptCtx is CompileSculpt that stops promptly when ctx is cancelled.
func CompileSculptCtx(ctx context.Context, doc *scenesculpt.SculptDoc, resOverride int) (*SculptField, error) {
	draft := doc != nil && doc.Draft
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if doc == nil || len(doc.Primitives) == 0 {
		return nil, scenesculpt.SculptFieldErr("primitives", "the sculpt has no primitives")
	}
	doc, done := completeGlass(ctx, scenehand.Complete(scenebody.Complete(scenetailor.Complete(scenefeather.Complete(doc)))), resOverride)
	if done != nil {
		return done, nil
	}
	doc = scenesculpt.WithTubeFlows(doc)
	res := doc.Resolution
	if resOverride > 0 {
		res = resOverride
	}
	if res == 0 {
		res = 48
	}
	if res < scenesculpt.SculptMinResolution || res > scenesculpt.SculptMaxResolution {
		return nil, scenesculpt.SculptFieldErr("resolution", "must be between %d and %d, got %d", scenesculpt.SculptMinResolution, scenesculpt.SculptMaxResolution, res)
	}
	docMirror := strings.ToLower(strings.TrimSpace(doc.Mirror))
	if docMirror != "" && !slices.Contains(scenemarina.SculptAxes, docMirror) {
		return nil, scenesculpt.SculptFieldErr("mirror", "must be x, y or z, got %q", doc.Mirror)
	}
	if err := scenesculpt.CheckFinite("smoothness", doc.Smoothness); err != nil {
		return nil, err
	}
	defaultK := doc.Smoothness
	if defaultK < 0 {
		return nil, scenesculpt.SculptFieldErr("smoothness", "must be non-negative, got %v", defaultK)
	}
	surfaces, matByName, err := scenesculpt.CompileSculptMaterials(doc)
	if err != nil {
		return nil, err
	}
	frames, err := scenesculpt.CompileSculptFrames(doc)
	if err != nil {
		return nil, err
	}
	bones, boneByName, err := scenesculpt.CompileSculptBones(doc, frames)
	if err != nil {
		return nil, err
	}
	if doc.Triangles < 0 {
		return nil, scenesculpt.SculptFieldErr("triangles", "must be positive, or absent to keep every triangle, got %d", doc.Triangles)
	}
	if doc.SkinBlend != nil {
		if err := scenesculpt.CheckFinite("skinBlend", *doc.SkinBlend); err != nil {
			return nil, err
		}
		if *doc.SkinBlend <= 0 {
			return nil, scenesculpt.SculptFieldErr("skinBlend", "must be positive, got %v", *doc.SkinBlend)
		}
	}

	var aoRadius float64
	if doc.AORadius != nil {
		if err := scenesculpt.CheckFinite("aoRadius", *doc.AORadius); err != nil {
			return nil, err
		}
		if *doc.AORadius <= 0 {
			return nil, scenesculpt.SculptFieldErr("aoRadius", "must be positive, got %v", *doc.AORadius)
		}
		aoRadius = *doc.AORadius
	}
	aoStrength := 1.0
	if doc.AOStrength != nil {
		s, err := scenesculpt.SculptUnit("aoStrength", doc.AOStrength, 1)
		if err != nil {
			return nil, err
		}
		aoStrength = float64(s)
	}
	hasAOSettings := doc.AORadius != nil || doc.AOStrength != nil
	hasORMSettings := false
	for _, s := range surfaces {
		if s.AoDarken > 0 {
			hasAOSettings = true
		}
		if s.CurvRough != 0 {
			hasORMSettings = true
		}
	}

	var docCB *float64
	if doc.ColorBlend != nil {
		if err := scenesculpt.CheckColorBlend("colorBlend", *doc.ColorBlend); err != nil {
			return nil, err
		}
		docCB = doc.ColorBlend
	}
	groups, groupByName, err := scenemarina.CompileSculptGroups(doc, defaultK, docCB, frames, docMirror, surfaces[0].Fur)
	if err != nil {
		return nil, err
	}
	// A primitive is written in its own frame, else in its group's.
	frameOf := func(i int, p *scenesculpt.SculptPrimitive) (*scenesculpt.RepeatXform, error) {
		if strings.TrimSpace(p.Frame) != "" {
			return frames.Xform(loaderr.Path("primitives", i, "frame"), p.Frame)
		}
		if g, ok := groupByName[strings.TrimSpace(p.Group)]; ok {
			return frames.Xform(loaderr.Path("groups", g, "frame"), doc.Groups[g].Frame)
		}
		return nil, nil
	}
	names, err := scenesculpt.SculptPrimitiveNames(doc)
	if err != nil {
		return nil, err
	}
	expanded, err := scenesculpt.ExpandSculptPrimitives(doc, frameOf, frames.Xform)
	if err != nil {
		return nil, err
	}

	if expanded, err = scenebody.Expand(doc, expanded); err != nil {
		return nil, err
	}
	if expanded, err = scenehand.Expand(expanded); err != nil {
		return nil, err
	}
	expanded, notes := scenesculpt.OrderLaid(doc, scenetailor.Order(doc, expanded))
	expanded = scenesculpt.FeathersUnder(expanded)

	prims := make([]scenesculpt.CompiledPrim, 0, len(expanded))
	paths := make([]string, 0, len(expanded))
	srcs := make([]int, 0, len(expanded))
	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	groupMin := make([][3]float64, len(groups))
	groupMax := make([][3]float64, len(groups))
	for gi := range groups {
		groupMin[gi] = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		groupMax[gi] = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	}
	maxK := defaultK
	tubeSegs := 0
	var snaps []scenesculpt.SculptSnapUse
	coverPlans := map[int][]scenesculpt.CoverPlan{}
	var covers []laidCover
	var planted planter

	expandBounds := func(lo, hi [3]float64) {
		for k := range 3 {
			if lo[k] < minB[k] {
				minB[k] = lo[k]
			}
			if hi[k] > maxB[k] {
				maxB[k] = hi[k]
			}
		}
	}
	// spread widens the bounds of cp's group, and of the main solid when it is part of that, to cp and its reflection over axis.
	spread := func(cp *scenesculpt.CompiledPrim, axis string) {
		lo, hi := scenesculpt.PrimBounds(cp)
		if cp.Group >= 0 {
			if gdet := groups[cp.Group].Detail; gdet != nil {
				// The group's detail moves every member's surface by up to its amplitude.
				for c := range 3 {
					lo[c] -= gdet.Amp
					hi[c] += gdet.Amp
				}
			}
		}

		if cp.Group >= 0 && cp.Op == "union" {
			gi := cp.Group
			for c := range 3 {
				groupMin[gi][c] = math.Min(groupMin[gi][c], lo[c])
				groupMax[gi][c] = math.Max(groupMax[gi][c], hi[c])
			}
			if axis != "" {
				ax := scenesculpt.AxisIdx(axis)
				groupMin[gi][ax] = math.Min(groupMin[gi][ax], -hi[ax])
				groupMax[gi][ax] = math.Max(groupMax[gi][ax], -lo[ax])
			}
		}

		if cp.Op == "union" && (cp.Group < 0 || groups[cp.Group].Op == "union" && !groups[cp.Group].Separate) {
			expandBounds(lo, hi)
			if axis != "" {
				mlo, mhi := lo, hi
				ax := scenesculpt.AxisIdx(axis)
				mlo[ax], mhi[ax] = -hi[ax], -lo[ax]
				expandBounds(mlo, mhi)
			}
		}
	}

	for i := 0; i < len(expanded); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if expanded[i].P.Cover != nil {
			// A cover's plates lie on the solid built so far, so they take its place in the list only now.
			src := expanded[i].Src
			on, g, err := scenesculpt.CoverTarget(doc, &expanded[i], srcs, groupByName)
			if err != nil {
				return nil, err
			}
			fuse := &coverFuse{plans: doc.CoverPlans[src]}
			bodies, err := fusedBodies(prims, groups, bones, on, g, expanded[i].Sub("cover", "on"), fuse)
			if err != nil {
				return nil, err
			}
			plates, plans, err := scenesculpt.LayCover(doc, &expanded[i], bodies, doc.CoverPlans[src], scenesculpt.SculptMaxExpandedPrimitives-len(expanded)+1)
			if err != nil {
				return nil, err
			}
			covers = append(covers, fuse.laid(src, expanded[i].P.Cover.On, prims, groups, on, int32(g), plans))
			coverPlans[src] = plans
			expanded = slices.Replace(expanded, i, i+1, plates...)
		}
		if expanded[i].P.Ribs != nil {
			ribs, err := layRibs(doc, &expanded[i], prims, groups, srcs, groupByName, scenesculpt.SculptMaxExpandedPrimitives-len(expanded)+1)
			if err != nil {
				return nil, err
			}
			expanded = slices.Replace(expanded, i, i+1, ribs...)
		}
		if w := expanded[i].Worn; w != nil {
			if w.Op != "paint" && w.Group >= 0 {
				// The hem of a cloth is a part of its own beside it.
				groups[w.Group].Members = append(groups[w.Group].Members, int32(i))
			}
			if w.Op != "paint" {
				spread(w, w.MirrorAxis)
			}
			prims, paths, srcs = append(prims, *w), append(paths, expanded[i].Path), append(srcs, expanded[i].Src)
			continue
		}
		e := &expanded[i]
		p := e.P
		if e.On != "" {
			if err := planted.stand(doc, e, prims, groups, srcs, groupByName); err != nil {
				return nil, err
			}
		}
		xf := e.Xf
		field := func(key string) string { return e.Sub(key) }
		for _, fv := range []struct {
			Key string    `json:"-" yaml:"-" xml:"-"`
			Vs  []float64 `json:"-" yaml:"-" xml:"-"`
		}{
			{"pos", p.Pos[:]}, {"radius", []float64{p.Radius}}, {"radiusB", []float64{p.RadiusB}}, {"tubeRadius", []float64{p.TubeRadius}},
			{"radii", p.Radii[:]}, {"size", p.Size[:]}, {"round", []float64{p.Round}}, {"a", p.A[:]}, {"b", p.B[:]}, {"rot", p.Rot[:]},
		} {
			if err := scenesculpt.CheckFinite(field(fv.Key), fv.Vs...); err != nil {
				return nil, err
			}
		}
		sh := strings.ToLower(strings.TrimSpace(p.Shape))
		// plumed is whether it is made of feathers, which say themselves what they take.
		plumed := scenefeather.Is(&p)
		if sh != "tube" && !plumed {
			switch {
			case p.Sets("points", len(p.Points) > 0):
				return nil, scenesculpt.SculptFieldErr(field("points"), "only a tube has points, not a %s", p.Shape)
			case p.Sets("up", p.Up != nil):
				return nil, scenesculpt.SculptFieldErr(field("up"), "only a tube has up, not a %s", p.Shape)
			case p.Sets("closed", p.Closed):
				return nil, scenesculpt.SculptFieldErr(field("closed"), "only a tube can be closed, not a %s", p.Shape)
			}
		}
		op := strings.ToLower(strings.TrimSpace(p.Op))
		if op == "" {
			op = "union"
		}
		if !slices.Contains(scenemarina.SculptPrimOps, op) {
			return nil, scenesculpt.SculptFieldErrFix(field("op"), formspec.ValueFix("op", p.Op, []string{"union", "subtract", "intersect", "paint"}, ""), "unknown op %q (want union, subtract, intersect or paint)", p.Op)
		}
		if i == 0 && op != "union" {
			// The first primitive starts the solid, so a subtract, intersect or paint there has nothing to act on.
			return nil, scenesculpt.SculptFieldErr(field("op"), "the first primitive must be a union (it starts the solid), got %q", op)
		}
		paint := op == "paint"
		if paint {
			// A paint primitive never enters the distance fold, so it has no blend radius, no seams and no detail, and joins no group's fold, its group giving it only a frame; keys for those are left out with a warning. It exists only to colour, so it must say with what.
			for _, kv := range []struct {
				key, why, fix string
				set           bool
			}{
				{"k", "a paint primitive does not change the surface, so it has no k", "drop k: colorBlend sets how wide the paint's edge fades", p.K != nil},
				{"sharp", "a paint primitive never moves the surface, so it has no creases", "drop sharp", p.Sharp},
				{"sharpWith", "a paint primitive never joins the surface, so it has no seam to sharpen", "drop sharpWith", len(p.SharpWith) > 0},
				{"detail", "a paint primitive does not change the surface, so it has no detail", "drop detail, or put it on the primitives whose surface it should move", len(p.Detail) > 0},
			} {
				if kv.set {
					notes = append(notes, scenesculpt.SculptNote{Src: e.Src, Code: diag.CodeSculptKeyIgnored, Field: field(kv.key), Key: kv.key, Why: kv.why, Fix: kv.fix})
				}
			}
			p.K, p.Sharp, p.SharpWith, p.Detail = nil, false, nil, nil
			bare := strings.TrimSpace(p.Color) == "" && strings.TrimSpace(p.Material) == "" && (xf == nil || xf.Fade == nil) && p.Gradient == nil && p.Glow == nil
			if o := p.Ornament; bare && o != nil && o.Named() {
				// The band is cut to the motif, so what the motif is drawn in is the band's.
				cut := *o
				p.Color, p.Material, cut.Color, cut.Material = o.Color, o.Material, "", ""
				p.Ornament, bare = &cut, false
			}
			switch {
			case bare:
				return nil, scenesculpt.SculptFieldErrFix(field("op"), "set color or material on it", "a paint primitive only colours the surface, so it needs a color or a material to paint with")
			}
		}
		kVal := defaultK
		if p.K != nil {
			if err := scenesculpt.CheckFinite(field("k"), *p.K); err != nil {
				return nil, err
			}
			if *p.K < 0 {
				return nil, scenesculpt.SculptFieldErr(field("k"), "must be non-negative, got %v", *p.K)
			}
			kVal = *p.K
		}
		if paint {
			kVal = 0
		}
		mAxis := docMirror
		if p.Mirror != nil && !*p.Mirror {
			mAxis = ""
		}

		eye := sh == "eye"
		if eye && mAxis != "" && onPlane(&p, xf, scenesculpt.AxisIdx(mAxis)) {
			// An eye in the middle of the face is the only one.
			mAxis = ""
		}
		layer := sh == "layer"
		if layer {
			if p.K == nil {
				kVal = 0
			}
			if mAxis != "" && p.Mirror == nil {
				if ax := scenesculpt.AxisIdx(mAxis); math.Abs(p.Pos[ax]) < .1*p.Radii[ax] {
					// One across the mirror plane is whole, and frays differently on its two sides.
					mAxis = ""
				}
			}
		}
		garment := sh == scenetailor.Shape
		if plumed && op != "union" {
			return nil, scenesculpt.SculptFieldErrFix(field("op"), "drop op", "feathers are a surface of their own, not a %s", op)
		}
		if garment && op != "union" {
			return nil, scenesculpt.SculptFieldErrFix(field("op"), "drop op", "a garment is cloth of its own, so it is not a %s", op)
		}
		if garment {
			// It is cut to the whole body, and its edge is clean unless the file melts it into something.
			mAxis = ""
			if p.K == nil {
				kVal = 0
			}
		}
		var lay *layBody
		if sh == "band" || sh == "beard" {
			if p.K == nil {
				// It lies on the body with a clean edge unless the file melts them together.
				kVal = 0
			}
			if lay, err = layBodyOf(doc, prims, groups, e.Src, srcs, groupByName, p.On, sh, e.Sub("on")); err != nil {
				return nil, err
			}
			if p.Mirror == nil && !lay.solid.half {
				// The body spans the mirror plane, so one band round it is whole.
				mAxis = ""
			}
		}
		// A paint's colour band defaults to the document's colorBlend, then 0, a hard edge where its shape crosses the surface; every other primitive's falls back to its k.
		cp := scenesculpt.CompiledPrim{Shape: sh, Op: op, K: kVal, Cb: kVal, Pos: p.Pos, MirrorAxis: mAxis, Bone: -1, MirrorBone: -1, Group: -1, Sharp: p.Sharp || len(p.SharpWith) > 0, SeamOnly: !p.Sharp && len(p.SharpWith) > 0, Plate: e.Plate, Ride: e.Ride}
		// groupOp is the op the primitive's surface reaches the sculpt with: its group's, or its own outside a group.
		groupOp := op
		if name := strings.TrimSpace(p.Group); name != "" {
			g, ok := groupByName[name]
			if !ok {
				return nil, scenesculpt.SculptFieldErr(field("group"), "unknown group %q (declare it under groups)", p.Group)
			}
			if paint && len(doc.Groups[g].Deform) > 0 {
				return nil, scenesculpt.SculptFieldErrFix(field("group"), "drop group and place the paint on the deformed surface", "group %q has a deform, which moves its members' surface but not a paint", name)
			}
			if !paint {
				cp.Group = int32(g)
			}
		}
		if cp.Group >= 0 {
			g := int(cp.Group)
			grp := &groups[g]
			if len(grp.Members) == 0 {
				if op != "union" {
					// The first member starts the group's solid, as the first primitive starts the sculpt's.
					return nil, scenesculpt.SculptFieldErr(field("op"), "the first member of group %q must be a union (it starts the group's solid), got %q; the group's own op says how the group joins the sculpt", grp.Name, op)
				}
				if i == 0 && grp.Op != "union" {
					return nil, scenesculpt.SculptFieldErr(loaderr.Path("groups", g, "op"), "group %q holds the first primitive, so it starts the solid and must be a union, got %q", grp.Name, grp.Op)
				}
			}
			grp.Members = append(grp.Members, int32(i))
			groupOp = grp.Op
		}
		// sep is whether the primitive is part of a separate group's shells rather than the sculpt's main solid, whose padding and bounds it then leaves alone.
		sep := cp.Group >= 0 && groups[cp.Group].Separate
		if !sep {
			maxK = math.Max(maxK, kVal)
			if cp.Group >= 0 {
				// A smooth union inside the group swells the group's surface by up to its k/4, and the group's own blend adds up to k_g/4 on top.
				maxK = math.Max(maxK, kVal+groups[cp.Group].K)
			}
		}
		switch {
		case p.ColorBlend != nil:
			if err := scenesculpt.CheckColorBlend(field("colorBlend"), *p.ColorBlend); err != nil {
				return nil, err
			}
			cp.Cb = *p.ColorBlend
			cp.OwnCB = true
		case docCB != nil:
			cp.Cb = *docCB
			if eye || plumed {
				// A drawing has the edges it is drawn with.
				cp.Cb = 0
			}
		}
		for _, b := range []struct {
			key, name string
			dst       *int
		}{{"bone", p.Bone, &cp.Bone}, {"mirrorBone", p.MirrorBone, &cp.MirrorBone}} {
			name := strings.TrimSpace(b.name)
			if name == "" {
				continue
			}
			if len(bones) == 0 {
				return nil, scenesculpt.SculptFieldErr(field(b.key), "names bone %q, but the sculpt declares no bones", name)
			}
			idx, ok := boneByName[name]
			if !ok {
				return nil, scenesculpt.SculptFieldErr(field(b.key), "unknown bone %q (declare it under bones)", name)
			}
			*b.dst = idx
		}
		if cp.MirrorBone >= 0 && mAxis == "" {
			return nil, scenesculpt.SculptFieldErr(field("mirrorBone"), "the primitive is not mirrored, so it has no reflection to bind; set the document's mirror, or drop mirrorBone")
		}
		if name := strings.TrimSpace(p.Material); name != "" {
			idx, ok := matByName[name]
			if !ok {
				return nil, scenesculpt.SculptFieldErr(field("material"), "unknown material %q (declare it under materials)", p.Material)
			}
			cp.Mat = idx
		}
		cp.Color = surfaces[cp.Mat].Mat.BaseColor
		if strings.TrimSpace(p.Color) != "" {
			if cp.Color, err = scenesculpt.ParseSculptColor(field("color"), p.Color); err != nil {
				return nil, err
			}
		}
		fades := xf != nil && xf.Fade != nil
		if fades {
			cp.Color = xf.Color(cp.Color)
		}
		// Inside a subtract or intersect group even a union member is part of a cut, so like a cut it paints and weighs only when it sets them; a repeat's colour fade sets a colour.
		union := op == "union" && groupOp == "union"
		cp.Tints = paint && strings.TrimSpace(p.Material) == ""
		under := func(key string) func(parts ...any) string {
			return func(parts ...any) string { return e.Sub(append([]any{key}, parts...)...) }
		}
		surf := &surfaces[cp.Mat]
		if cp.Tint, cp.Light, err = scenesculpt.CompileGradient(under("gradient"), p.Gradient, true, p.Rot, xf); err != nil {
			return nil, err
		}
		if cp.Glow, err = scenesculpt.CompileGlow(under("glow"), p.Glow, true, xf); err != nil {
			return nil, err
		}
		ownTint := cp.Tint != nil
		cp.Sheer = paint && cp.Light == nil && cp.Glow == nil && (strings.TrimSpace(p.Material) == "" || !surf.Lit)
		if cp.Tint == nil && strings.TrimSpace(p.Color) == "" {
			cp.Tint = surf.Tint.Faded(xf)
		}
		if cp.Light == nil {
			cp.Light = surf.Light
		}
		if cp.Glow == nil {
			cp.Glow = surf.Glow
		}
		cp.Paints = union || strings.TrimSpace(p.Material) != "" || strings.TrimSpace(p.Color) != "" || fades || p.Gradient != nil || p.Glow != nil
		cp.Weighs = union || cp.Bone >= 0 || cp.MirrorBone >= 0
		if cp.Group >= 0 {
			grp := &groups[cp.Group]
			grp.Paints = grp.Paints || cp.Paints
			grp.Weighs = grp.Weighs || cp.Weighs
		}
		// Surface snapping (sculpt_snap.go) reads the solid the primitives before this one built, so it runs here in file order, after rot has turned the shape and before its bounds are taken.
		var primSnap *scenesculpt.ResolvedSnap
		if p.Snap != nil {
			if p.Snap.Off && !paint {
				return nil, scenesculpt.SculptFieldErrFix(field("snap"), "drop snap from the primitive, or write it on the point you mean", "snap: false keeps a tube point where it is written when its tube snaps, and a paint where it is written; on a primitive that is no paint it means nothing")
			}
			if p.Snap.Off {
				cp.Kept = true
			} else {
				if primSnap, err = scenesculpt.CompileSnap(field("snap"), p.Snap, groupByName); err != nil {
					return nil, err
				}
				e.FrameDir(primSnap)
				if primSnap.Align && sh == "tube" {
					return nil, scenesculpt.SculptFieldErrFix(field("snap.align"), "drop align, or put the tube's points where you want them", "align turns a whole primitive to the surface, and a tube snaps each of its points")
				}
			}
		}
		pointSnaps := make([]*scenesculpt.ResolvedSnap, len(p.Points))
		anyPointSnap := false
		for j := range p.Points {
			if ps := p.Points[j].Snap; ps != nil && sh == "tube" {
				if pointSnaps[j], err = scenesculpt.CompileSnap(e.Sub("points", j, "snap"), ps, groupByName); err != nil {
					return nil, err
				}
				if ps.Align {
					return nil, scenesculpt.SculptFieldErrFix(e.Sub("points", j, "snap", "align"), "drop align", "align turns a whole primitive to the surface, and a point has no direction")
				}
				e.FrameDir(pointSnaps[j])
				anyPointSnap = anyPointSnap || !ps.Off
			}
		}
		snapper := &snapContext{prims: prims, groups: groups, i: i, path: e.Path, uses: &snaps}
		switch sh {
		case "sphere":
			if p.Radius <= 0 {
				return nil, scenesculpt.SculptFieldErr(field("radius"), "sphere radius must be positive")
			}
			cp.R1 = p.Radius
		case "ellipsoid":
			if p.Radii[0] <= 0 || p.Radii[1] <= 0 || p.Radii[2] <= 0 {
				return nil, scenesculpt.SculptFieldErr(field("radii"), "ellipsoid radii must be positive")
			}
			cp.Radii = p.Radii
		case "capsule":
			if p.Radius <= 0 {
				return nil, scenesculpt.SculptFieldErr(field("radius"), "capsule radius must be positive")
			}
			r2 := p.RadiusB
			if r2 <= 0 {
				r2 = p.Radius
			}
			cp.A, cp.B, cp.R1, cp.R2 = p.A, p.B, p.Radius, r2
			if p.Rot != [3]float64{} {
				// A capsule turns about the midpoint of its segment: rotating its ends there rotates the whole shape, so evalPrim needs no frame for it.
				rot := scenesculpt.SculptRotation(p.Rot)
				var mid [3]float64
				for c := range 3 {
					mid[c] = (p.A[c] + p.B[c]) * 0.5
				}
				cp.A, cp.B = scenesculpt.RotateAbout(rot, mid, p.A), scenesculpt.RotateAbout(rot, mid, p.B)
			}
		case "box":
			if p.Size[0] <= 0 || p.Size[1] <= 0 || p.Size[2] <= 0 {
				return nil, scenesculpt.SculptFieldErr(field("size"), "box size must be positive")
			}
			cp.HalfSize = [3]float64{p.Size[0] * 0.5, p.Size[1] * 0.5, p.Size[2] * 0.5}
			cp.Round = math.Max(0, p.Round)
		case "torus":
			if p.Radius <= 0 || p.TubeRadius <= 0 {
				return nil, scenesculpt.SculptFieldErr(field("radius"), "torus radius and tubeRadius must be positive")
			}
			cp.R1, cp.R2 = p.Radius, p.TubeRadius
		case "tube":
			var snapPts func([][3]float64) error
			if primSnap != nil || anyPointSnap {
				snapPts = func(pts [][3]float64) error {
					for j := range pts {
						rs := primSnap
						if ps := pointSnaps[j]; ps != nil {
							rs = ps
						}
						if rs == nil || rs.Off {
							continue
						}
						var err error
						if pts[j], err = snapper.Apply(rs, e.Sub("points", j, "pos"), fmt.Sprintf("points[%d]", j), pts[j]); err != nil {
							return err
						}
					}
					return nil
				}
			}
			if cp.Tube, err = scenesculpt.CompileTube(e.Path, &p, tubeSegs, xf, snapPts, draft); err != nil {
				return nil, err
			}
			if err := scenesculpt.CompileTubeRamps(e.Sub, &p, cp.Tube, cp.Tube.PointT, bones, boneByName, mAxis); err != nil {
				return nil, err
			}
			if cp.Tube.Colors != nil {
				if ownTint {
					return nil, scenesculpt.SculptFieldErrFix(field("gradient"), "keep the points' colours or the gradient, and drop the other", "the tube's points set colours, so it takes no gradient of colour")
				}
				cp.Tint = nil
			}
			if cp.Tube.Chain != nil {
				if strings.TrimSpace(p.Bone) != "" {
					notes = append(notes, scenesculpt.SculptNote{Src: e.Src, Code: diag.CodeSculptKeyIgnored, Field: field("bone"), Key: "bone", Why: "the bones along the tube bind it, so its single bone does nothing", Fix: "drop bone, or drop the bones along the tube"})
				}
				cp.Weighs = true
				if cp.Group >= 0 {
					groups[cp.Group].Weighs = true
				}
			}
			tubeSegs += len(cp.Tube.Segs)
		case "panel":
			for _, fv := range []struct {
				key string
				set bool
			}{{"radius", p.Radius != 0}, {"radii", p.Radii != [3]float64{}}, {"size", p.Size != [3]float64{}}, {"a", p.A != [3]float64{}}, {"b", p.B != [3]float64{}}, {"tubeRadius", p.TubeRadius != 0}} {
				if p.Sets(fv.key, fv.set) {
					return nil, scenesculpt.SculptFieldErrFix(field(fv.key), "drop "+fv.key+": a panel's outline and thickness give its shape", "a panel takes no %s", fv.key)
				}
			}
			if cp.Panel, err = scenesculpt.CompilePanel(e.Sub, &p); err != nil {
				return nil, err
			}
			if e.Plate && len(p.Wrap) > 0 {
				cp.Panel.Narrow()
			}
			if folds := p.Cloth().Folds; folds != nil {
				if p.Conform != nil || p.Cover != nil || e.Plate {
					return nil, scenesculpt.SculptFieldErrFix(field("folds"), "drop folds, or conform and cover", "a panel laid on a body lies flat on it")
				}
				if err := cp.Panel.Pleat(e.Sub, folds); err != nil {
					return nil, err
				}
			}
			if e.Skirt > 0 {
				cp.Panel.Deepen(e.Skirt)
			}
		case "band", "beard":
			if err := layPrim(&cp, doc, &p, xf, lay, e.Sub, op); err != nil {
				return nil, err
			}
		case "layer":
			if err := layCoat(&cp, doc, &p, xf, prims, groups, srcs, e.Src, groupByName, e.Sub, op); err != nil {
				return nil, err
			}
		case "garment":
			said, err := garmentPrim(&cp, doc, &p, xf, prims, groups, srcs, e.Src, groupByName, e.Sub)
			if err != nil {
				return nil, err
			}
			notes = append(notes, said...)
		case "eye":
			if err := eyePrim(&cp, doc, &p, xf, snapper, srcs, e.Src, groupByName, e.Sub, docMirror); err != nil {
				return nil, err
			}
		case "wing", "fan", "plume", "plumage":
			whole, err := featherPrim(&cp, doc, &p, xf, snapper, bones, srcs, e.Src, groupByName, e.Sub)
			if err != nil {
				return nil, err
			}
			if whole && p.Mirror == nil {
				cp.MirrorAxis, mAxis = "", ""
			}
		case "hand":
			return nil, scenesculpt.SculptFieldErr(field("shape"), "a hand cannot stand here")
		case "body":
			return nil, scenesculpt.SculptFieldErr(field("shape"), "a body cannot stand here")
		default:
			msg, fix := scenesculpt.UnknownShapeError(p.Shape)
			return nil, scenesculpt.SculptFieldErrFix(field("shape"), fix, "%s", msg)
		}
		if lay == nil {
			if err := refuseLayKeys(&p, e.Sub, eye || garment || layer || plumed); err != nil {
				return nil, err
			}
		}
		if key := map[bool]string{true: "folds", false: "hem"}[p.Folds != nil]; !garment && sh != "panel" && (p.Folds != nil || p.Hem != nil) {
			return nil, scenesculpt.SculptFieldErrFix(field(key), "write shape: garment or panel, or drop "+key, "only a garment or a panel has %s, not a %s", key, p.Shape)
		}
		if !garment && p.Cut != nil {
			return nil, scenesculpt.SculptFieldErrFix(field("cut"), "write shape: garment, or drop cut", "only a garment has cut, not a %s", p.Shape)
		}
		if !eye && (p.Style != "" && !garment || p.Eye != nil) {
			key := "style"
			if p.Style == "" {
				key = "eye"
			}
			return nil, scenesculpt.SculptFieldErrFix(field(key), "write shape: eye, or drop "+key, "only an eye has %s, not a %s", key, p.Shape)
		}
		if sh != "panel" {
			for _, fv := range []struct {
				key string
				set bool
			}{{"outline", len(p.Outline) > 0}, {"thickness", p.Thickness != 0}, {"wrap", len(p.Wrap) > 0}, {"aspect", p.Aspect != nil}, {"conform", p.Conform != nil}, {"roll", p.Roll != 0}} {
				if p.Sets(fv.key, fv.set) && !((lay != nil || garment || layer) && (fv.key == "thickness" || fv.key == "roll" && (sh == "band" || garment))) {
					return nil, scenesculpt.SculptFieldErr(field(fv.key), "only a panel has %s, not a %s", fv.key, p.Shape)
				}
			}
		}
		if sh != "tube" {
			if p.Gather != nil {
				return nil, scenesculpt.SculptFieldErr(field("gather"), "only a tube's ribbon gathers, not a %s", p.Shape)
			}
			if err := scenesculpt.CompileTubeRamps(e.Sub, &p, nil, nil, nil, nil, ""); err != nil {
				return nil, err
			}
		}
		// A sphere is the same shape whatever its rotation, and a capsule's is already in a and b, so only an ellipsoid, box or torus evaluates in a rotated frame.
		if p.Rot != [3]float64{} && (sh == "ellipsoid" || sh == "box" || sh == "torus" || sh == "panel") {
			cp.Rotated, cp.Rot = true, scenesculpt.SculptRotation(p.Rot)
		}
		if !plumed && p.Feathers != nil {
			return nil, scenesculpt.SculptFieldErrFix(field("feathers"), "write shape: wing, fan, plume or plumage, or drop feathers", "a %s has no feathers", p.Shape)
		}
		if xf != nil && sh != "tube" && lay == nil && !eye && !garment && !layer && !plumed {
			// A repeated copy is the primitive, turned by its own rot, then scaled, turned and moved by the repeat; its snap then moves the copy.
			xf.Apply(&cp)
		}
		if err := scenesculpt.CompileLobes(e.Sub, p.Lobes, &cp, e.Scale()); err != nil {
			return nil, err
		}
		if p.Joints != nil && sh != "tube" {
			return nil, scenesculpt.SculptFieldErr(field("joints"), "only a tube has joints, not a %s", p.Shape)
		}
		if primSnap != nil && sh != "tube" {
			// The anchor is pos, or a capsule's a with b following by the same offset so the capsule keeps its length and direction.
			anchor, key := &cp.Pos, "pos"
			if sh == "capsule" {
				anchor, key = &cp.A, "a"
			}
			q, err := snapper.Apply(primSnap, field(key), key, *anchor)
			if err != nil {
				return nil, err
			}
			if primSnap.Align {
				if err := snapper.align(&cp, primSnap, q); err != nil {
					return nil, err
				}
			}
			if sh == "capsule" {
				cp.B = [3]float64{cp.B[0] + q[0] - cp.A[0], cp.B[1] + q[1] - cp.A[1], cp.B[2] + q[2] - cp.A[2]}
			}
			*anchor = q
		}
		if cp.Bone >= 0 && cp.MirrorBone < 0 && mAxis != "" && !paint && (cp.Tube == nil || cp.Tube.Chain == nil) {
			if o := bones[cp.Bone].Other; o >= 0 {
				cp.MirrorBone = o
			} else if m, sided := scenecore3.MirrorBoneName(bones[cp.Bone].Name); sided {
				if _, ok := boneByName[m]; ok {
					notes = append(notes, scenesculpt.SculptNote{Src: e.Src, Code: diag.CodeSculptMirrorBone, Field: field("bone"), Key: "bone", Why: fmt.Sprintf("the primitive's reflection follows bone %q too, not %q", bones[cp.Bone].Name, m), Fix: fmt.Sprintf("set mirrorBone: %s on it, or declare only %s, with mirror: true", m, bones[cp.Bone].Name)})
				}
			}
		}
		if cp.Trim, err = scenesculpt.CompileTrim(e.Sub, p.Trim, &cp); err != nil {
			return nil, err
		}
		if cp.Trim != nil && cp.Op == "paint" {
			return nil, scenesculpt.SculptFieldErr(field("trim"), "a paint has no edge of its own to trim; trim the cloth it colours")
		}
		if sh == "panel" && p.Conform != nil {
			if err := conformPanel(&cp, snapper, field("conform"), *p.Conform); err != nil {
				return nil, err
			}
		}
		if cp.Detail, err = scenesculpt.CompileDetail(e.Path, p.Detail, scenesculpt.PrimDetailFrame(&p, &cp, xf), int64(e.J), cp.Tube); err != nil {
			return nil, err
		}
		if (ownTint && cp.Tint.Edged() || cp.Light.Edged() && cp.Light.Space.Own) && cp.Panels() == nil {
			notes = append(notes, edgeNote(e.Src, field("gradient")))
		}
		worn, err := wearOrnament(e.Sub, doc, &p, &cp, i, e.Scale(), prims, groups, surfaces, matByName)
		if err != nil {
			return nil, err
		}
		var carried []scenesculpt.ExpandedPrim
		if garment {
			if carried, err = garmentCarries(e, doc, &p, &cp, i, groups, surfaces, matByName); err != nil {
				return nil, err
			}
		}
		if hem := p.Cloth().Hem; sh == "panel" && hem != nil {
			strip, err := panelHem(e, &p, &cp, hem.Width, surfaces, matByName)
			if err != nil {
				return nil, err
			}
			carried = append(carried, e.WornBy(strip)...)
		}
		if paint := coatFringe(&cp); paint != nil {
			carried = append(carried, e.WornBy(paint)...)
		}
		spread(&cp, mAxis)
		if !paint {
			if cp.Pairs, err = scenesculpt.SharpPairs(doc, prims, srcs, e.Src, cp.Group); err != nil {
				return nil, err
			}
		}
		prims = append(prims, cp)
		paths = append(paths, e.Path)
		srcs = append(srcs, e.Src)
		if worn != nil {
			carried = slices.Concat(e.WornBy(worn), carried)
		}
		if len(carried) > 0 {
			expanded = slices.Insert(expanded, i+1, carried...)
		}
	}
	notes = append(notes, materialEdgeNotes(surfaces, prims, srcs)...)
	notes = append(notes, coverNotes(covers, prims, groups, srcs, names)...)
	notes = append(notes, footNotes(doc, prims, groups, srcs, paths, names)...)
	mirAx := -1
	if docMirror != "" {
		mirAx = scenesculpt.AxisIdx(docMirror)
	}
	for gi := range groups {
		if len(doc.Groups[gi].Deform) == 0 || groupMin[gi][0] > groupMax[gi][0] {
			continue
		}
		gx, err := frames.Xform(loaderr.Path("groups", gi, "frame"), doc.Groups[gi].Frame)
		if err != nil {
			return nil, err
		}
		groups[gi].Deform = scenesculpt.CompileSculptDeforms(doc.Groups[gi].Deform, groupMin[gi], groupMax[gi], gx, mirAx)
		if !groups[gi].Separate && groups[gi].Op == "union" && groups[gi].Deform != nil {
			dlo, dhi := groups[gi].Deform.Bounds(groupMin[gi], groupMax[gi])
			expandBounds(dlo, dhi)
		}
	}
	order := make([]int32, 0, len(prims))
	placed := make([]bool, len(groups))
	for i := range prims {
		g := prims[i].Group
		switch {
		case g < 0:
			order = append(order, int32(i))
		case groups[g].Separate:
			// A separate group's members make shells of their own (sculpt_shell.go) and stay out of the main solid's fold.
		case !placed[g]:
			placed[g] = true
			order = append(order, groups[g].Members...)
		}
	}
	noMain, err := scenesculpt.CheckMainStart(prims, groups, order, paths)
	if err != nil {
		return nil, err
	}
	docDetail, err := scenesculpt.CompileDetail("", doc.Detail, scenesculpt.DetailFrame{S: 1, Fold: mirAx}, 0, nil)
	if err != nil {
		return nil, err
	}
	if err := scenemarina.ValidateSculptDeforms("", doc.Deform); err != nil {
		return nil, err
	}
	if noMain {
		// Every solid primitive is in a separate group: the main grid, which then samples nothing, spans them all so the reported resolution and voxel stay meaningful.
		minB, maxB = scenesculpt.ShellBounds(prims, groups, docDetail, func(int32) bool { return true }, true)
	} else if docDetail != nil && docDetail.Amp > 0 {
		for c := range 3 {
			minB[c] -= docDetail.Amp
			maxB[c] += docDetail.Amp
		}
	}
	docDeform := scenesculpt.CompileSculptDeforms(doc.Deform, minB, maxB, nil, mirAx)
	if docDeform != nil {
		minB, maxB = docDeform.Bounds(minB, maxB)
	}
	dims := scenesculpt.SizeSculptGrid(minB, maxB, maxK, res, mirAx)
	scenesculpt.FitLooks(surfaces, prims, dims.Span)
	skinBlend := math.Max(defaultK, 2*dims.Voxel)
	if doc.SkinBlend != nil {
		skinBlend = *doc.SkinBlend
	}
	f := &SculptField{Prims: prims, Groups: groups, order: order, Materials: surfaces, MirAx: mirAx, Res: res, Bones: bones, SkinBlend: skinBlend, snaps: snaps, notes: notes, frames: frames.List, Paths: paths, Srcs: srcs, Names: names, tags: scenesculpt.SculptPrimitiveTags(doc, names), NoMain: noMain, Detail: docDetail, deform: docDeform, aoRadius: aoRadius, aoStrength: aoStrength, hasAOSettings: hasAOSettings, hasORMSettings: hasORMSettings, CoverPlans: coverPlans, laid: make([]bool, len(doc.Primitives))}
	for i := range doc.Primitives {
		f.laid[i] = doc.Primitives[i].Laid
	}
	for k := range f.snaps {
		f.snaps[k].Field = scenesculpt.LabelSculptPath(f.snaps[k].Field, names)
	}
	f.Draft = draft
	f.solid.lo, f.solid.hi, f.solid.k = minB, maxB, maxK
	f.setGrid(dims)
	if aoRadius == 0 {
		scenesculpt.BoundCavities(f.Materials, f.Prims, f.Srcs, f.InternalVoxel, f.AORadius())
	}
	f.compileShells(res, docMirror)
	if err := f.layPaints(ctx); err != nil {
		return nil, err
	}
	scenesculpt.FitRamps(f.Materials, f.Prims)
	if draft {
		f.prepareDraft(docMirror, minB, maxB, maxK)
	}
	if err := f.holdWalls(ctx); err != nil {
		return nil, err
	}
	return f, nil
}

// Laid reports whether kiln laid primitive i for a body, rather than the file.
func (f *SculptField) Laid(i int) bool { return f.Srcs[i] < len(f.laid) && f.laid[f.Srcs[i]] }

// setGrid makes d the field's sampling grid, and sizes the sharp primitives' gates for its voxel: a shell's grid has its own.
func (f *SculptField) setGrid(d scenesculpt.SculptGridDims) {
	f.MinB, f.InternalVoxel, f.Nx, f.Ny, f.Nz, f.Half, f.span, f.inflation = d.MinB, d.Voxel, d.Nx, d.Ny, d.Nz, d.Half, d.Span, d.Inflation
	f.held = f.thinWall()
	if f.Draft {
		f.Sharp = nil
		return
	}
	f.Sharp = scenesculpt.CompileSharpGates(f.Prims, f.order, d.Voxel)
}

// Resolution is the resolution the field's grid was sized for, and Voxel the edge of one voxel in metres.
func (f *SculptField) Resolution() int { return f.Res }

// Voxel is the edge of one of the field's voxels in metres.
func (f *SculptField) Voxel() float64 { return f.InternalVoxel }

// SculptThinDiagnostics warns, with sculpt-thin-feature on the primitive's line, about every primitive thinner than two of the field's voxels, which the grid cannot keep: Polygonize still gives a closed surface, but the primitive comes out thinner, broken into pieces or missing, and a cut that thin may not cut at all. The fix names the resolution that samples it, or how thick it must be at SculptMaxResolution.
func SculptThinDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	out, _ := SculptThinDiagnosticsCtx(context.Background(), file, data, f)
	return out
}

// SculptThinDiagnosticsCtx is SculptThinDiagnostics stopping with ctx's error between primitives, since measuring a large sculpt's tube tips takes a while.
func SculptThinDiagnosticsCtx(ctx context.Context, file string, data []byte, f *SculptField) ([]diag.Diagnostic, error) {
	var out []diag.Diagnostic
	// tipped marks the authored primitives whose tube tip is reported already, so the copies of a repeated tube report their rounded tips once.
	tipped := map[int]bool{}
	// plates counts, by authored primitive, the plates of a cover that are thin, all reported on the first, and first is that one's place in out.
	plates, first := map[int]int{}, map[int]int{}
	for i := range f.Prims {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cp := &f.Prims[i]
		if cp.Op == "paint" || f.Laid(i) {
			// A paint adds no geometry, so the grid has nothing of it to keep.
			continue
		}
		t := scenesculpt.PrimThickness(cp)
		field := f.Paths[i]
		line, col := scenesculpt.SculptFindField(data, field)
		sf, setRes := f.GridOf(i)
		if t >= scenesculpt.SculptThinVoxels*sf.InternalVoxel {
			if tipped[f.Srcs[i]] {
				continue
			}
			if d, ok := sf.tubeTipDiagnostic(file, field, f.Tag(field), line, col, cp); ok {
				tipped[f.Srcs[i]] = true
				out = append(out, d)
			}
			continue
		}
		if cp.Plate {
			src := f.Srcs[i]
			if plates[src]++; plates[src] > 1 {
				continue
			}
			first[src] = len(out)
		}
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptThinFeature,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Message:  fmt.Sprintf("%s (%s %s) is %.3g m thick, less than two voxels of %.3g m at resolution %d, so it may come out thinner, in pieces or not at all", f.Tag(field), cp.Op, cp.Shape, t, sf.InternalVoxel, sf.Res),
			Fix:      sf.thinFix(setRes, cp, t),
		})
	}
	for src, k := range first {
		if n := plates[src] - 1; n > 0 {
			out[k].Message += fmt.Sprintf(" (and so for %d more of its plates)", n)
		}
	}
	return out, nil
}

// gridOf is the field whose grid samples primitive i, the main solid's or, for a member of a separate group, its shell's, with the key that sets that grid's resolution.
func (f *SculptField) GridOf(i int) (sf *SculptField, setRes string) {
	if f.primShell != nil && f.primShell[i] > 0 {
		sh := &f.Shells[f.primShell[i]-1]
		return sh.Field, fmt.Sprintf("group %q's resolution", f.Groups[sh.Group].Name)
	}
	return f, "resolution"
}

// resolutionFor is the lowest resolution above the grid's whose voxel is at most voxel, or 0 when even SculptMaxResolution's is larger.
func (f *SculptField) ResolutionFor(voxel float64) int {
	for res := f.Res + 1; res <= scenesculpt.SculptMaxResolution; res++ {
		if _, v := scenesculpt.SculptPadVoxel(f.span, f.inflation, res); v <= voxel {
			return res
		}
	}
	return 0
}

// thinFix is the fix for primitive cp, t thick, that the grid samples too coarsely: the resolution (set by setRes) that samples it in two voxels, or how thick it must be at SculptMaxResolution.
func (f *SculptField) thinFix(setRes string, cp *scenesculpt.CompiledPrim, t float64) string {
	if res := f.ResolutionFor(t / scenesculpt.SculptThinVoxels); res > 0 {
		return fmt.Sprintf("set %s to %d or more, or make the %s at least %.3g m thick", setRes, res, cp.Shape, scenesculpt.SculptThinVoxels*f.InternalVoxel) + f.separateHint(cp, t)
	}
	_, v := scenesculpt.SculptPadVoxel(f.span, f.inflation, scenesculpt.SculptMaxResolution)
	return fmt.Sprintf("make the %s at least %.3g m thick: even resolution %d samples voxels of %.3g m", cp.Shape, scenesculpt.SculptThinVoxels*v, scenesculpt.SculptMaxResolution, v) + f.separateHint(cp, t)
}

// separateHint is the fix, appended to another, of a part t thick that a fused union blend group holds: the group made a separate surface at the resolution whose voxels its own bounds give sample t in two, so the part gets a fine grid of its own instead of the whole sculpt being sampled finer. It is "" outside such a group, or when no resolution samples it.
func (f *SculptField) separateHint(cp *scenesculpt.CompiledPrim, t float64) string {
	if cp.Group < 0 || int(cp.Group) >= len(f.Groups) {
		return ""
	}
	g := &f.Groups[cp.Group]
	if g.Separate || g.Op != "union" || len(g.Members) == 0 {
		return ""
	}
	maxK := 0.0
	for _, m := range g.Members {
		maxK = math.Max(maxK, f.Prims[m].K)
	}
	lo, hi := scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, func(i int32) bool { return slices.Contains(g.Members, i) }, false)
	if lo[0] > hi[0] {
		return ""
	}
	for res := scenesculpt.SculptMinResolution; res <= scenesculpt.SculptMaxResolution; res++ {
		if scenesculpt.SizeSculptGrid(lo, hi, maxK, res, -1).Voxel <= t/scenesculpt.SculptThinVoxels {
			return fmt.Sprintf("; or, if group %q need not blend into the rest of the sculpt, give it surface: separate and resolution: %d, so it is a surface of its own sampled on a grid of its own", g.Name, res)
		}
	}
	return ""
}

// SculptColorBlendDiagnostics warns, with sculpt-color-blend-ignored on the key's line, about every primitive whose own colorBlend changes nothing: a primitive's colorBlend is the band of its colour edge against the solid the primitives before it built, the way k is for its shape, so the first primitive's has no edge to blend, and a subtract or intersect that sets neither color nor material does not paint, keeping the colour of what it cuts, as does a member of a subtract or intersect group none of whose members paints. The edge between a primitive and a later one that touches it follows the later one's colorBlend.
func SculptColorBlendDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	var out []diag.Diagnostic
	// reason says why primitive i's own colorBlend changes nothing, if it does not; positional marks the reasons that hold for one copy of a repeated primitive only, because it starts the solid or its group.
	reason := func(i int) (why, fix string, positional, ignored bool) {
		cp := &f.Prims[i]
		switch {
		case i == 0:
			return "the first primitive starts the solid, so it has no colour edge of its own: each edge blends over the colorBlend of the later primitive that meets it",
				"set colorBlend on the primitives that meet it, or the document's colorBlend for every edge; or drop this one", true, true
		case cp.Group >= 0 && f.Groups[cp.Group].Members[0] == int32(i):
			return fmt.Sprintf("the first member of group %q starts the group's solid, so it has no colour edge of its own: an edge inside the group blends over the colorBlend of the later member that meets it, and the group's edge against the rest of the sculpt over the group's colorBlend", f.Groups[cp.Group].Name),
				"set colorBlend on the members that meet it, or on the group; or drop this one", true, true
		case !cp.Paints && cp.Op == "union" && cp.Group >= 0:
			// A union member of a subtract or intersect group that does not paint still bounds, over its colorBlend, the colour of the members that do, so its colorBlend has no effect only when none of them paints.
			g := &f.Groups[cp.Group]
			if g.Paints {
				return "", "", false, false
			}
			return fmt.Sprintf("no member of the %s group %q sets color or material, so the group does not paint and the surface it cuts keeps the colour of what it cuts", g.Op, g.Name),
				"set color or material on a member to paint the cut, or drop colorBlend", false, true
		case !cp.Paints:
			return fmt.Sprintf("a %s that sets neither color nor material does not paint, so the surface it cuts keeps the colour of what it cuts", cp.Op),
				"set color or material on it to paint the cut, or drop colorBlend", false, true
		}
		return "", "", false, false
	}
	// The copies of a repeated primitive share the authored colorBlend key and lie next to each other in f.prims, so each run of one authored primitive gets at most one warning, and only when no copy's colour edge follows the key: copy #0 may start the solid or its group while the later copies still blend over it.
	for i := 0; i < len(f.Prims); {
		end := i + 1
		for end < len(f.Prims) && f.Srcs[end] == f.Srcs[i] {
			end++
		}
		if !f.Prims[i].OwnCB {
			i = end
			continue
		}
		at, why, fix, atPositional, all := -1, "", "", false, true
		for j := i; j < end; j++ {
			w, fx, positional, ignored := reason(j)
			if !ignored {
				all = false
				break
			}
			// Name the first copy whose reason holds for every copy: a positional reason holds for one copy only, so with two or more copies all ignored another copy gives the reason that covers them all.
			if at < 0 || (atPositional && !positional) {
				at, why, fix, atPositional = j, w, fx, positional
			}
		}
		if all {
			out = append(out, scenesculpt.ColorBlendIgnored(file, data, f.Paths[at]+".colorBlend", f.Tag(f.Paths[at]+".colorBlend"), why, fix))
		}
		i = end
	}
	for gi := range f.Groups {
		g := &f.Groups[gi]
		if !g.OwnCB || len(g.Members) == 0 {
			continue
		}
		var why, fix string
		switch {
		case g.Members[0] == 0:
			why = fmt.Sprintf("group %q holds the first primitive, so it starts the solid and has no colour edge of its own against the rest of the sculpt", g.Name)
			fix = "set colorBlend on the primitives or groups that meet it, or the document's colorBlend; or drop this one"
		case !g.Paints:
			why = fmt.Sprintf("no member of the %s group %q sets color or material, so the group does not paint and the surface it cuts keeps the colour of what it cuts", g.Op, g.Name)
			fix = "set color or material on a member to paint the cut, or drop colorBlend"
		default:
			continue
		}
		out = append(out, scenesculpt.ColorBlendIgnored(file, data, loaderr.Path("groups", gi, "colorBlend"), loaderr.Path("groups", gi, "colorBlend"), why, fix))
	}
	return out
}

// SculptErrorDiagnostics are the diagnostics of a document read from file's data that CompileSculptCtx refused with err at resOverride: err's and those of the other mistakes in it (scenesculpt.SculptErrorDiagnostics).
func SculptErrorDiagnostics(ctx context.Context, file string, data []byte, doc *scenesculpt.SculptDoc, resOverride int, err error) []diag.Diagnostic {
	return scenesculpt.SculptErrorDiagnostics(file, data, doc, err, func(d *scenesculpt.SculptDoc) error {
		_, err := CompileSculptCtx(ctx, d, resOverride)
		return err
	})
}

// SculptNoteDiagnostics warns about the keys the compile left out because they do nothing where they stand (sculpt-key-ignored), the reflections that follow the wrong side's bone (sculpt-mirror-bone) and the bands that do not bend with what they lie on (sculpt-band-bone).
func SculptNoteDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	return scenesculpt.NoteDiagnostics(file, data, append(slices.Clone(f.notes), f.stiffBands()...), f.Tag)
}

// SculptRoundDiagnostics says, with sculpt-box-round, how large a box is whose round, which goes on around its size, adds more than a tenth to a side of it.
func SculptRoundDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	var notes []scenesculpt.SculptNote
	for i := range f.Prims {
		cp := &f.Prims[i]
		if h := cp.HalfSize; cp.Shape == "box" && cp.Op != "paint" && cp.Round > 0.1*min(h[0], h[1], h[2]) {
			out := func(x float64) float64 { return 2 * (x + cp.Round) }
			notes = append(notes, scenesculpt.SculptNote{Src: f.Srcs[i], Code: diag.CodeSculptBoxRound, Field: f.Paths[i] + ".round", Key: "round",
				Why: fmt.Sprintf("round goes on around size, so the box is %.3g x %.3g x %.3g m outside", out(h[0]), out(h[1]), out(h[2])),
				Fix: "fine if it looks right; to make size the outside, take twice round off each of its sides"})
		}
	}
	ds := scenesculpt.NoteDiagnostics(file, data, notes, f.Tag)
	for i := range ds {
		ds[i].Severity = diag.Info
	}
	return ds
}

// SculptGroupDiagnostics warns, with sculpt-empty-group on the group's line, about every declared blend group no primitive joins, which changes nothing.
func SculptGroupDiagnostics(file string, data []byte, f *SculptField) []diag.Diagnostic {
	var out []diag.Diagnostic
	for gi := range f.Groups {
		g := &f.Groups[gi]
		if len(g.Members) > 0 {
			continue
		}
		field := loaderr.Path("groups", gi)
		line, col := diag.FindField(data, field)
		out = append(out, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeSculptEmptyGroup,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Message:  fmt.Sprintf("group %q has no members, so it changes nothing", g.Name),
			Fix:      fmt.Sprintf("set group: %s on the primitives that belong to it, or drop the group", g.Name),
		})
	}
	return out
}

// tubeTipDiagnostic is the sculpt-thin-feature info about a tube that is thick enough but tapers to an open end thinner than two voxels, or whose lens section thins to a rim that fine: a tip or a rim is meant to be thin, so it is not a warning, but the grid rounds it off shorter or blunter than written.
func (f *SculptField) tubeTipDiagnostic(file, field, label string, line, col int, cp *scenesculpt.CompiledPrim) (diag.Diagnostic, bool) {
	if cp.Tube == nil {
		return diag.Diagnostic{}, false
	}
	var ends []string
	if !cp.Tube.Closed {
		for k, r := range cp.Tube.Tips {
			if 2*r < scenesculpt.SculptThinVoxels*f.InternalVoxel {
				ends = append(ends, [2]string{"first", "last"}[k])
			}
		}
	}
	rim := 2 * cp.Tube.Edge * cp.Tube.Rmax
	thinRim := cp.Tube.Section == scenesculpt.TubeLens && rim < scenesculpt.SculptThinVoxels*f.InternalVoxel
	if len(ends) == 0 && !thinRim {
		return diag.Diagnostic{}, false
	}
	var msg, fix string
	switch {
	case len(ends) > 0:
		msg = fmt.Sprintf("%s (%s tube) tapers at its %s point to less than two voxels of %.3g m at resolution %d, so the tip comes out rounded off and a little shorter than written", label, cp.Op, strings.Join(ends, " and "), f.InternalVoxel, f.Res)
		if thinRim {
			msg += fmt.Sprintf(", and its lens rim, at most %.3g m thick, comes out blunter", rim)
		}
		fix = "nothing, if the tip is meant to be fine; raise resolution for a sharper one"
	default:
		msg = fmt.Sprintf("%s (%s tube) has a lens rim at most %.3g m thick, less than two voxels of %.3g m at resolution %d, so the rim comes out blunter and a little narrower than written", label, cp.Op, rim, f.InternalVoxel, f.Res)
		fix = "nothing, if the rim is meant to be fine; raise resolution to keep it, or edge to thicken it"
	}
	return diag.Diagnostic{
		Severity: diag.Info,
		Code:     diag.CodeSculptThinFeature,
		Stage:    diag.StageBuild,
		File:     file,
		Line:     line,
		Column:   col,
		Field:    field,
		Message:  msg,
		Fix:      fix,
	}, true
}

// gridCoord is the world coordinate of grid node i on axis c; on the mirror axis it is an exact integer multiple of the voxel, so mirrored nodes sample exactly mirrored points.
func (f *SculptField) GridCoord(c, i int) float64 {
	if c == f.MirAx {
		return float64(i-f.Half) * f.InternalVoxel
	}
	return f.MinB[c] + float64(i)*f.InternalVoxel
}

// primDistance is primitive i's signed distance at (x, y, z), joined with its reflection by a hard union when it mirrors, and whether the reflection was the nearer of the two.
func (f *SculptField) PrimDistance(i int, x, y, z float64) (float64, bool) {
	return f.primDistanceSegs(i, nil, math.Inf(1), x, y, z, true)
}

// primDistanceOf is primDistance's distance evaluating a tube over only the sub-segments segs lists (all of them when nil), as a region's sculptKeep gives them.
func (f *SculptField) PrimDistanceOf(i int, segs []int32, x, y, z float64) float64 {
	d, _ := f.primDistanceSegs(i, segs, math.Inf(1), x, y, z, false)
	return d
}

// primDistanceSegs is primDistance with a tube evaluated over only the sub-segments segs lists, all of them when nil. A distance that is above lose whatever the primitive's detail does may leave the detail out, and come out as any value above lose. Which half is the nearer holds only when whose asks for it.
func (f *SculptField) primDistanceSegs(i int, segs []int32, lose, x, y, z float64, whose bool) (float64, bool) {
	cp := &f.Prims[i]
	// above is a distance the shape loses at however far its detail moves it.
	above := lose + scenesculpt.SculptMargin(lose)
	if cp.Detail != nil {
		above += cp.Detail.MaxReach(true) * (1 + 1e-9)
	}
	if cp.MirrorAxis == "" {
		dp := scenesculpt.EvalPrimSegs(cp, segs, above, x, y, z)
		if f.detailLoses(cp.Detail, dp, lose) {
			return dp, false
		}
		return f.primDetail(cp, dp, x, y, z), false
	}
	ax := scenesculpt.AxisIdx(cp.MirrorAxis)
	m := [3]float64{x, y, z}
	m[ax] = -m[ax]
	// Join a primitive and its reflection with a hard union: a smooth one would inflate every primitive near the plane by up to k/4 and bridge it to its own reflection. The primitive's op blends the pair into the rest of the field.
	near, far := [3]float64{x, y, z}, m
	if !whose && m[ax]*cp.TubeSide(ax) > 0 {
		// The tube lies on the other side, so the reflection is the one to lose to.
		near, far = far, near
	}
	dp := scenesculpt.EvalPrimSegs(cp, segs, above, near[0], near[1], near[2])
	dm := scenesculpt.EvalPrimSegs(cp, segs, min(dp, above), far[0], far[1], far[2])
	d := math.Min(dp, dm)
	// The detail displaces the joined pair once, at the point folded onto the primitive's own side of the plane, so the reflection carries the reflected pattern and a primitive centred on the plane one continuous symmetric pattern; displacing each half before the union would keep only the higher of two patterns there, a surface that only rises.
	if cp.Detail != nil && !f.noDetail && !f.detailLoses(cp.Detail, d, lose) {
		q := [3]float64{x, y, z}
		if (cp.Detail.Origin[ax] >= 0) != (q[ax] >= 0) {
			q = m
		}
		d = f.primDetail(cp, d, q[0], q[1], q[2])
	}
	return d, dm < dp
}

// SDF is the sculpt's signed distance at (x, y, z) in sculpt space: the primitives other than paints folded in file order, the first starting the solid, a union as a smooth minimum, a subtract as smax(d, -dp) and an intersect as smax(d, dp). A blend group's members fold the same way into the group's own field, the first starting it, and the group's field enters the sculpt's fold once, at its first member's position, by the group's op over its k.
func (f *SculptField) SDF(x, y, z float64) float64 {
	return f.SdfOf(nil, x, y, z)
}

// foldItem is the n-th primitive the fold visits and the tube sub-segments to evaluate it over: of keep when not nil, else of the whole field.
func (f *SculptField) foldItem(keep *scenesculpt.SculptKeep, n int) (int, []int32) {
	if keep == nil {
		return int(f.order[n]), nil
	}
	return int(keep.Prims[n]), keep.TubeSegs(n)
}

// foldLen is how many primitives the fold visits: those keep lists, or all of them when nil.
func (f *SculptField) foldLen(keep *scenesculpt.SculptKeep) int {
	if keep == nil {
		return len(f.order)
	}
	return len(keep.Prims)
}

// groupEnds reports whether the n-th visited primitive, a member of a group, is the last of its group the fold visits, so the group's field joins the sculpt after it.
func (f *SculptField) groupEnds(keep *scenesculpt.SculptKeep, n int) bool {
	if n+1 >= f.foldLen(keep) {
		return true
	}
	i, _ := f.foldItem(keep, n)
	j, _ := f.foldItem(keep, n+1)
	return f.Prims[j].Group != f.Prims[i].Group
}

// Primitives is the number of primitives, the length Blend's weight vector needs.
func (f *SculptField) Primitives() int { return len(f.Prims) }

// Blend writes into w (one entry per primitive) how much each primitive owns the surface at (x, y, z), by running SDF's fold with a weight vector alongside the distance: the first primitive starts with all the weight, and each later primitive that paints takes the share of the weight the smooth minimum or maximum gives its operand, h²/2 for the losing operand with h = max(band-|a-b|, 0)/band, so the weights change smoothly across the band and always sum to 1. A band of 0 is a hard step whose ties keep the existing weights. A subtract or intersect primitive paints only when it sets material or color, so a plain cut leaves the colour of what it cuts. The colour and material weights blend over each primitive's colorBlend, which is its k unless the file sets one, so a smooth shape join can carry a crisp colour edge or a hard one a soft gradient. With weights set the fold runs for bone weights instead, over k, where a primitive takes its share when it weighs rather than when it paints, so a cut bound to a bone owns the surface it cuts whatever its colour. The distance always follows each primitive's own k, while the weights blend over max(band, minK), so a caller can widen the colour or weight transitions without moving the surface. When mirrored is not nil, mirrored[i] reports whether primitive i's reflection rather than the primitive itself was the nearer.
//
// A blend group runs the same fold over its members, giving them shares that sum to 1 within the group, and then takes the share own its field wins against the sculpt's by the same rule over the group's colorBlend (or max(k, minK) for bones): the members' shares are scaled by own and the earlier primitives' by 1 - own. Within the group every union member takes its share, painting or not, and a subtract or intersect member only when it paints (or weighs); a member that does not paint (or weigh) then gives up its share, which the earlier primitives keep, so where it is the surface that surface keeps the colour (and bones) of the solid before the group, whatever the members' order, and the weights still sum to 1.
//
// A paint primitive does not take part in the distance: its share is paintShare of its own operand over max(colorBlend, minK), applied like any other primitive's (the weights before it scaled by 1 - own), so a later paint overrides an earlier one and a later primitive paints over it as usual. Without a bone it takes no share of the bone weights.
func (f *SculptField) Blend(x, y, z, minK float64, w []float64, mirrored []bool, weights bool) {
	mode := scenesculpt.BlendColour
	if weights {
		mode = scenesculpt.BlendBones
	}
	f.BlendOf(nil, x, y, z, minK, w, mirrored, mode)
}

// shapeBlend writes into w the shape weights at (x, y, z): Blend's fold over k in which every primitive but a paint takes its share, a cut whatever it binds or paints, so a cut owns the surface it cuts and a paint, which changes no surface, owns none of it, however it is coloured or bound.
func (f *SculptField) ShapeBlend(x, y, z float64, w []float64) {
	f.BlendOf(nil, x, y, z, 0, w, nil, scenesculpt.BlendShape)
}

// blendOf is Blend folding only the primitives keep lists, and of each tube only the sub-segments it lists, or every primitive when keep is nil. colorBound returns a keep inside whose ball blendOf's colour weights (minK 0, weights false) equal Blend's exactly; mirrored is written only for the kept primitives.
func (f *SculptField) BlendOf(keep *scenesculpt.SculptKeep, x, y, z, minK float64, w []float64, mirrored []bool, mode scenesculpt.BlendMode) {
	f.blendFacing(keep, x, y, z, minK, w, mirrored, mode, nil)
}

// BlendLook is BlendOf with the colour weights of a texel that is drawn, on a triangle of the mesh that faces n: as scenesculpt.BlendLook, and a cut colours only triangles that face into it, since the mesh runs across the edge of a thin wall in triangles that lie on neither side.
func (f *SculptField) BlendLook(keep *scenesculpt.SculptKeep, p, n [3]float64, minK float64, w []float64) {
	f.blendFacing(keep, p[0], p[1], p[2], minK, w, nil, scenesculpt.BlendLook, &n)
}

// facesCut reports whether a surface at (x, y, z) that faces n bounds the cut i, whose distance there is d: whether a step along n leads into it.
func (f *SculptField) facesCut(i int, segs []int32, d, x, y, z float64, n *[3]float64) bool {
	e := 0.05 * f.InternalVoxel
	x, y, z = x+e*n[0], y+e*n[1], z+e*n[2]
	if f.deform != nil {
		x, y, z = f.deform.Inv(x, y, z)
	}
	if g := f.Prims[i].Group; g >= 0 && f.Groups[g].Deform != nil {
		x, y, z = f.Groups[g].Deform.Inv(x, y, z)
	}
	to, _ := f.primDistanceSegs(i, segs, math.Inf(1), x, y, z, true)
	return d-to > 0.3*e
}

func (f *SculptField) blendFacing(keep *scenesculpt.SculptKeep, x, y, z, minK float64, w []float64, mirrored []bool, mode scenesculpt.BlendMode, facing *[3]float64) {
	clear(w)
	sx, sy, sz := x, y, z
	if f.deform != nil {
		x, y, z = f.deform.Inv(x, y, z)
	}
	n := f.foldLen(keep)
	d, gd := 1e9, 0.0
	// top is the highest index of a primitive the sculpt's fold holds weight for, so scaling the earlier weights visits w[:top+1]; the primitives it has not reached hold 0.
	top := -1
	contributes := mode.Contributes
	paintK := minK
	if mode == scenesculpt.BlendTexel || mode == scenesculpt.BlendLook || mode == scenesculpt.BlendLight {
		minK = 0
	}
	// lip is how far a cut's colour keeps behind its edge.
	lip := 0.0
	if mode == scenesculpt.BlendLook {
		lip = scenesculpt.CutLip * f.InternalVoxel
	}
	// The round rim of a held wall keeps the colour of what was cut, so the two meet on the smooth inside of it.
	behind := func(hold float64) float64 {
		if !mode.Colour() || mode == scenesculpt.BlendColour {
			return lip
		}
		return max(lip, rimLip*hold)
	}
	for kn := range n {
		i, segs := f.foldItem(keep, kn)
		cp := &f.Prims[i]
		px, py, pz := x, y, z
		if cp.Group >= 0 {
			if gdef := f.Groups[cp.Group].Deform; gdef != nil {
				px, py, pz = gdef.Inv(x, y, z)
			}
		}
		// A primitive that loses by more than the widest band its weight or its distance blends over takes no share and leaves the solid as it is, however far it is; mirrored alone asks for the exact distances.
		lose := math.Inf(1)
		if band := max(cp.K, cp.Cb, paintK, f.holdPrim(i)); mirrored != nil {
		} else if cp.Op == "paint" {
			lose = band + scenesculpt.SculptMargin(band)
		} else if cp.Group < 0 && i > 0 {
			lose = losesAbove(d, cp.Op, band)
		} else if cp.Group >= 0 && int32(i) != f.Groups[cp.Group].Members[0] {
			lose = losesAbove(gd, cp.Op, band)
		}
		dp, mir := f.primDistanceSegs(i, segs, lose, px, py, pz, true)
		if mirrored != nil {
			mirrored[i] = mir
		}
		if cp.Op == "paint" {
			// A paint takes its share from its own operand alone, whatever the solid there, and leaves d as it is; without a bone it leaves the bone weights alone.
			if contributes(cp) {
				if own := scenesculpt.PaintShare(dp, math.Max(cp.Cb, paintK)); own != 0 {
					for j := 0; j <= top; j++ {
						w[j] *= 1 - own
					}
					w[i] = own
				}
			}
			top = max(top, i)
			continue
		}
		if cp.Group >= 0 {
			g := &f.Groups[cp.Group]
			if int32(i) == g.Members[0] {
				gd = dp
				w[i] = 1
			} else {
				a, b := gd, dp
				if cp.Op == "subtract" {
					b = -dp - behind(f.holdPrim(i))
				}
				k := f.joinK(cp, gd, px, py, pz)
				// A union member owns the group's surface where it wins, whether or not it paints, so it takes its share here and joinGroup hands the share of one that does not paint (or weigh) back to the solid before the group; a cut inside the group takes one only when it contributes, keeping the colour of what it cuts as a plain cut does.
				if cp.Op == "union" || contributes(cp) {
					band, hold := cp.Cb, 0.0
					if !mode.Colour() {
						band = k
					} else if mode == scenesculpt.BlendColour && cp.Op == "subtract" {
						hold = f.holdPrim(i)
					}
					if own := rimShare(a, b, math.Max(band, minK), cp.Op != "union", hold); own != 0 && (facing == nil || cp.Op != "subtract" || f.facesCut(i, segs, dp, sx, sy, sz, facing)) {
						for _, m := range g.Members {
							if int(m) == i {
								break
							}
							w[m] *= 1 - own
						}
						w[i] = own
					}
				}
				gd = scenesculpt.SculptCombine(gd, dp, cp.Op, k)
			}
			if !f.groupEnds(keep, kn) {
				continue
			}
			gd = f.groupDetail(g, gd, px, py, pz)
			if g.Deform != nil {
				gd *= g.Deform.Scale
			}
			f.joinGroup(g, d, gd, top, minK, w, mode)
			if g.Members[0] == 0 {
				d = gd
			} else {
				d = scenesculpt.SculptCombine(d, gd, g.Op, g.K)
			}
			top = max(top, int(g.Members[len(g.Members)-1]))
			continue
		}
		if i == 0 {
			d = dp
			w[0] = 1
			top = 0
			continue
		}
		// a is the existing solid's operand and b the primitive's, as the smooth min or max sees them.
		a, b := d, dp
		isMax := cp.Op != "union"
		if cp.Op == "subtract" {
			b = -dp - behind(f.holdPrim(i))
		}
		k := f.joinK(cp, d, x, y, z)
		if contributes(cp) {
			band, hold := cp.Cb, 0.0
			if !mode.Colour() {
				band = k
			} else if mode == scenesculpt.BlendColour && isMax {
				hold = f.holdPrim(i)
			}
			if own := rimShare(a, b, math.Max(band, minK), isMax, hold); own != 0 && (facing == nil || cp.Op != "subtract" || f.facesCut(i, segs, dp, sx, sy, sz, facing)) {
				// Without groups top is i-1; a group's later members can lie beyond i.
				for j := 0; j <= top; j++ {
					w[j] *= 1 - own
				}
				w[i] = own
			}
		}
		top = max(top, i)
		d = scenesculpt.SculptCombine(a, dp, cp.Op, k)
	}
}

// rimShare is the share scenesculpt.BlendShare gives a cut, or, for the colours of a mesh's vertices on a wall that is held hold thick, one that grows evenly from the outer side of the wall to the inner one: only what is even between two vertices shows none of them, where a border narrower than the rim comes out toothed.
func rimShare(a, b, band float64, isMax bool, hold float64) float64 {
	if hold <= band {
		return scenesculpt.BlendShare(a, b, band, isMax)
	}
	return scenesculpt.ClampF64(.5+.5*(b-a)/hold, 0, 1)
}

// joinGroup turns the weights the group's members hold within the group into their shares of the sculpt as the group's field gd joins the solid d: own, the share gd wins over the group's band, is split among the members that paint (or weigh) by their shares, and the weights of the primitives the sculpt's fold already holds, up to index top, keep the rest.
func (f *SculptField) joinGroup(g *scenesculpt.CompiledGroup, d, gd float64, top int, minK float64, w []float64, mode scenesculpt.BlendMode) {
	var held float64
	for _, m := range g.Members {
		if !mode.Contributes(&f.Prims[m]) {
			w[m] = 0
		}
		held += w[m]
	}
	if g.Members[0] == 0 {
		// The group starts the solid and holds all of it, and it is a union group, whose union members always contribute and whose cuts take a share only when they do.
		return
	}
	own := 0.0
	// A group holds no paint, so in the shape fold it always takes its share.
	if (mode == scenesculpt.BlendBones && g.Weighs) || (mode.Colour() && g.Paints) || mode == scenesculpt.BlendShape {
		band, hold := g.Cb, 0.0
		if !mode.Colour() {
			band = g.K
		}
		b := gd
		if g.Op == "subtract" {
			b = -gd
			if mode.Colour() {
				hold = f.holdGroup(int(f.Prims[g.Members[0]].Group))
			}
			if mode != scenesculpt.BlendColour {
				b, hold = b-rimLip*hold, 0
			}
		}
		own = rimShare(d, b, math.Max(band, minK), g.Op != "union", hold)
	}
	if own == 0 || held == 0 {
		for _, m := range g.Members {
			w[m] = 0
		}
		return
	}
	scale := 1 - own*held
	for j := 0; j <= top; j++ {
		if f.Prims[j].Group != f.Prims[g.Members[0]].Group {
			w[j] *= scale
		}
	}
	for _, m := range g.Members {
		w[m] *= own
	}
}

// Polygonize samples the field on its padded voxel grid and extracts a watertight, outward-wound, analytical-normal triangle mesh via Surface Nets; a surface that does not come out closed is an error rather than a mesh with holes.
//
// It samples only the 8x8x8-cell bricks whose interval bound (sculptGrid) does not exclude the surface, evaluating each with the primitives that can change the field there, and walks the cells, faces and edges of those bricks in the order a sweep of the whole grid would. Every other cell has corners of one sign and adds nothing, so the mesh is the one the whole grid gives, while the time and memory follow the surface's area.
//
// A cell within 1.5 voxels of a sharp primitive's own surface places its vertex by dual contouring instead (sculpt_sharp.go), on the crease or corner its surface makes; the quads at those feature vertices split along the crease, and after the closed-mesh check their normals split per side of each crease, so the mesh is closed by index before the split and by position after it.
//
// A surface that would sample more than SculptMaxSampledTriangles is a *SculptFieldError on resolution, found from the sampled corners before any vertex is placed.
//
// A sculpt with separate groups gives the main solid followed by every shell (sculpt_shell.go), each extracted on its own grid, as one mesh of separate closed surfaces; the limit counts them all.
func (f *SculptField) Polygonize() (render3d.Mesh, math3d.AABB, error) {
	m, box, _, err := f.PolygonizeStats()
	return m, box, err
}

// PolygonizeStats is Polygonize that also reports how many vertices dual contouring placed on creases and corners, across the main solid and every shell.
func (f *SculptField) PolygonizeStats() (render3d.Mesh, math3d.AABB, scenesculpt.SculptExtraction, error) {
	return f.PolygonizeStatsCtx(context.Background())
}

// PolygonizeStatsCtx is PolygonizeStats that stops promptly when ctx is cancelled and leaves no workers running.
func (f *SculptField) PolygonizeStatsCtx(ctx context.Context) (render3d.Mesh, math3d.AABB, scenesculpt.SculptExtraction, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
	}
	if !f.HasShells() {
		return f.extractCtx(ctx, scenesculpt.SculptMaxSampledTriangles)
	}
	pieces, ext, err := f.PolygonizeFittedShellsCtx(ctx, scenesculpt.SculptMaxSampledTriangles)
	if err != nil {
		return render3d.Mesh{}, math3d.AABB{}, ext, err
	}
	m, _ := scenesculpt.MergePieces(pieces)
	return m, m.Bounds(), ext, nil
}

// polygonize is Polygonize refusing a surface of more than maxTris sampled triangles.
func (f *SculptField) InternalPolygonize(maxTris int) (render3d.Mesh, math3d.AABB, error) {
	m, box, _, err := f.Extract(maxTris)
	return m, box, err
}

// extract is polygonize with the extraction's feature counts.
func (f *SculptField) Extract(maxTris int) (render3d.Mesh, math3d.AABB, scenesculpt.SculptExtraction, error) {
	return f.extractCtx(context.Background(), maxTris)
}

func (f *SculptField) extractCtx(ctx context.Context, maxTris int) (render3d.Mesh, math3d.AABB, scenesculpt.SculptExtraction, error) {
	g, err := NewSculptGridCtx(ctx, f)
	if err != nil {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
	}
	return f.extractGridCtx(ctx, g, maxTris)
}

// sampledLimitErr is the error of a surface that would sample tris triangles, more than the maxTris it may.
func (f *SculptField) sampledLimitErr(tris, maxTris int) error {
	// The surface's triangles grow with the square of the resolution; the margin covers the rounding of the grid.
	fit := max(scenesculpt.SculptMinResolution, int(float64(f.Res)*math.Sqrt(float64(maxTris)/float64(tris))*0.97))
	key := f.ResKey
	if key == "" {
		key = "resolution"
	}
	return scenesculpt.SculptFieldErr(key, "resolution %d samples about %d triangles, more than the %d kiln sculpt extracts: the triangles budget decimates only after extraction, so memory grows with the sampled triangles, about 1 GB per million; set resolution to about %d or less", f.Res, tris, maxTris, fit)
}

// extractGrid is extract over g, the field's sampled grid.
func (f *SculptField) extractGrid(g *SculptGrid, maxTris int) (render3d.Mesh, math3d.AABB, scenesculpt.SculptExtraction, error) {
	return f.extractGridCtx(context.Background(), g, maxTris)
}

func (f *SculptField) extractGridCtx(ctx context.Context, g *SculptGrid, maxTris int) (render3d.Mesh, math3d.AABB, scenesculpt.SculptExtraction, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
	}
	nx, ny, nz := f.Nx, f.Ny, f.Nz
	tris, err := g.sampledTrianglesCtx(ctx)
	if err != nil {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
	}
	if tris > maxTris {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, f.sampledLimitErr(tris, maxTris)
	}

	// Eliminate 2x2 checkerboard sign faces so every dual quad edge has manifold incidence == 2 (guaranteeing watertightness). A face is resolved by moving its inside corner closest to the surface just outside. The move only ever turns inside corners outside, never back, so the passes converge: each one that changes anything removes at least one inside corner. A face with corners of both signs lies in a cell with corners of both signs, so only the live bricks hold one; the cells around a moved corner may gain corners of both signs, so their bricks become live, and the sweep reaches them as it would on the whole grid.
	resolveCheckerboard := func(c [4][3]int) bool {
		var v [4]*float64
		for i, p := range c {
			v[i] = g.At(p[0], p[1], p[2])
		}
		s0, s1, s2, s3 := *v[0] < 0, *v[1] < 0, *v[2] < 0, *v[3] < 0
		if s0 != s3 || s1 != s2 || s0 == s1 {
			return false
		}
		best := -1
		for i := range v {
			if *v[i] < 0 && (best < 0 || *v[i] > *v[best]) {
				best = i
			}
		}
		*v[best] = 1e-6
		g.activateAround(c[best][0], c[best][1], c[best][2])
		return true
	}
	for {
		changed := false
		// The three face orientations in turn, each swept in z, y, x order: faces normal to x, to y and to z.
		for _, face := range [3][2][3]int{{{0, 1, 0}, {0, 0, 1}}, {{1, 0, 0}, {0, 0, 1}}, {{1, 0, 0}, {0, 1, 0}}} {
			u, w := face[0], face[1]
			for z := range nz {
				if err := ctx.Err(); err != nil {
					return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
				}
				for y := range ny {
					g.eachLiveCell(y, z, func(x int) {
						if resolveCheckerboard([4][3]int{
							{x, y, z},
							{x + u[0], y + u[1], z + u[2]},
							{x + w[0], y + w[1], z + w[2]},
							{x + u[0] + w[0], y + u[1] + w[1], z + u[2] + w[2]},
						}) {
							changed = true
						}
					})
				}
			}
		}
		if !changed {
			break
		}
	}

	// Surface Nets pass 1: place one vertex inside every sign-changing cell (placeCellVertex), each live brick on its own core with the primitives its bound keeps. cellVert holds, per active brick and cell, the vertex's index in its brick's list and then in the mesh. A cell a sharp primitive gates (sharpGate) gets its vertex from dual contouring, and counts toward the feature vertices of every sharp primitive that gates it.
	type brickVerts struct {
		pos, nrm []math3d.Vec3
		feat     []bool
		gated    []bool
		sharpHit []int
	}
	cellVert := make([]int32, len(g.Actives)*scenesculpt.SculptBrickCells)
	verts := make([]brickVerts, len(g.Actives))
	// On a GPU the cells no sharp primitive gates get their vertices from it, by active brick and cell.
	gpuIndex, gpuVerts, err := g.placeVerticesGPU(ctx)
	if err != nil {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
	}
	if err := scenesculpt.ParallelCtx(ctx, len(g.Actives), func(s int) {
		b := int(g.Actives[s])
		bx, by, bz := b%g.pbx, (b/g.pbx)%g.pby, b/(g.pbx*g.pby)
		keep := g.keeps[g.Page[b]]
		evalSDF := func(x, y, z float64) float64 { return f.SdfOf(keep, x, y, z) }
		cv := cellVert[s*scenesculpt.SculptBrickCells : (s+1)*scenesculpt.SculptBrickCells]
		if !g.IsLive(b) {
			for i := range cv {
				cv[i] = -1
			}
			return
		}
		bv := &verts[s]
		var hits []int32
		for lz := range scenesculpt.SculptBrick {
			if ctx.Err() != nil {
				return
			}
			for ly := range scenesculpt.SculptBrick {
				for lx := range scenesculpt.SculptBrick {
					li := (lz*scenesculpt.SculptBrick+ly)*scenesculpt.SculptBrick + lx
					cv[li] = -1
					x, y, z := bx*scenesculpt.SculptBrick+lx, by*scenesculpt.SculptBrick+ly, bz*scenesculpt.SculptBrick+lz
					if x >= nx || y >= ny || z >= nz {
						continue
					}
					var cval [2][2][2]float64
					for dz := range 2 {
						for dy := range 2 {
							for dx := range 2 {
								cval[dx][dy][dz] = *g.At(x+dx, y+dy, z+dz)
							}
						}
					}
					if !scenesculpt.CellCrosses(&cval) {
						continue
					}
					hits = f.SharpGate(x, y, z, hits[:0])
					var pos, nrm math3d.Vec3
					var feature, ok bool
					if gpuIndex != nil && gpuIndex[s*scenesculpt.SculptBrickCells+li] > 0 {
						v := &gpuVerts[gpuIndex[s*scenesculpt.SculptBrickCells+li]-1]
						pos, nrm, ok = math3d.Vec3{X: v.pos[0], Y: v.pos[1], Z: v.pos[2]}, math3d.Vec3{X: v.nrm[0], Y: v.nrm[1], Z: v.nrm[2]}, true
					} else {
						pos, nrm, feature, ok = f.PlaceCellVertex(evalSDF, &cval, x, y, z, len(hits) > 0, false)
					}
					if !ok {
						continue
					}
					if feature {
						if bv.sharpHit == nil {
							bv.sharpHit = make([]int, len(f.Sharp))
						}
						for _, h := range hits {
							bv.sharpHit[h]++
						}
					}
					cv[li] = int32(len(bv.pos))
					bv.pos = append(bv.pos, pos)
					bv.nrm = append(bv.nrm, nrm)
					bv.feat = append(bv.feat, feature)
					bv.gated = append(bv.gated, len(hits) > 0)
				}
			}
		}
	}); err != nil {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
	}
	// Number the vertices in the z, y, x order of their cells across the whole grid.
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var feature, gated []bool
	featureCells := map[int32][3]int{}
	anyGated := false
	ext := scenesculpt.SculptExtraction{SharpFeatures: make([]int, len(f.Sharp))}
	for z := range nz {
		if err := ctx.Err(); err != nil {
			return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
		}
		for y := range ny {
			g.eachLiveCell(y, z, func(x int) {
				s, li := g.cellSlot(x, y, z)
				c := &cellVert[int(s)*scenesculpt.SculptBrickCells+li]
				if *c < 0 {
					return
				}
				ft := verts[s].feat[*c]
				if ft {
					ext.FeatureVertices++
					featureCells[int32(len(positions))] = [3]int{x, y, z}
				}
				feature = append(feature, ft)
				gt := verts[s].gated[*c]
				anyGated = anyGated || gt
				gated = append(gated, gt)
				*c, positions, normals = int32(len(positions)), append(positions, verts[s].pos[*c]), append(normals, verts[s].nrm[*c])
			})
		}
	}
	// The per-sharp-primitive counts are integers summed brick by brick in brick order.
	for s := range verts {
		for h, n := range verts[s].sharpHit {
			ext.SharpFeatures[h] += n
		}
	}
	if !anyGated {
		gated = nil
	}
	if len(positions) < 4 {
		return render3d.Mesh{}, math3d.AABB{}, ext, scenesculpt.ErrSculptEmpty
	}
	vertAt := func(x, y, z int) int32 {
		s, li := g.cellSlot(x, y, z)
		if s < 0 {
			return -1
		}
		return cellVert[int(s)*scenesculpt.SculptBrickCells+li]
	}

	// Surface Nets pass 2: one outward-oriented quad (2 triangles) per sign-changing interior grid edge.
	eachQuad := func(fn func(v0, v1, v2, v3 int32)) error {
		quad := func(v0, v1, v2, v3 int32, flip bool) {
			if v0 < 0 || v1 < 0 || v2 < 0 || v3 < 0 {
				return
			}
			if flip {
				v1, v3 = v3, v1
			}
			fn(v0, v1, v2, v3)
		}
		// A sign-changing edge lies in the cell at its lower corner, which therefore has corners of both signs and is in a live brick; edges on the grid's lower faces have no quad of four cells around them.
		// X-aligned edges (x -> x+1) shared by 4 cells around (y-1..y, z-1..z).
		for z := 1; z < nz; z++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			for y := 1; y < ny; y++ {
				g.eachLiveCell(y, z, func(x int) {
					va := *g.At(x, y, z)
					vb := *g.At(x+1, y, z)
					if (va < 0) == (vb < 0) {
						return
					}
					// if va < 0 && vb >= 0, outward is +X -> (c0,c1,c2,c3); else flip
					quad(vertAt(x, y-1, z-1), vertAt(x, y, z-1), vertAt(x, y, z), vertAt(x, y-1, z), va >= 0)
				})
			}
		}
		// Y-aligned edges (y -> y+1) shared by 4 cells around (x-1..x, z-1..z).
		for z := 1; z < nz; z++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			for y := range ny {
				g.eachLiveCell(y, z, func(x int) {
					if x == 0 {
						return
					}
					va := *g.At(x, y, z)
					vb := *g.At(x, y+1, z)
					if (va < 0) == (vb < 0) {
						return
					}
					quad(vertAt(x-1, y, z-1), vertAt(x-1, y, z), vertAt(x, y, z), vertAt(x, y, z-1), va >= 0)
				})
			}
		}
		// Z-aligned edges (z -> z+1) shared by 4 cells around (x-1..x, y-1..y).
		for z := range nz {
			if err := ctx.Err(); err != nil {
				return err
			}
			for y := 1; y < ny; y++ {
				g.eachLiveCell(y, z, func(x int) {
					if x == 0 {
						return
					}
					va := *g.At(x, y, z)
					vb := *g.At(x, y, z+1)
					if (va < 0) == (vb < 0) {
						return
					}
					quad(vertAt(x-1, y-1, z), vertAt(x, y-1, z), vertAt(x, y, z), vertAt(x-1, y, z), va >= 0)
				})
			}
		}
		return nil
	}
	if ext.FeatureVertices > 0 {
		if _, err := f.Unfold(eachQuad, positions, feature, func(v int32) {
			c := featureCells[v]
			var cval [2][2][2]float64
			for dz := range 2 {
				for dy := range 2 {
					for dx := range 2 {
						cval[dx][dy][dz] = *g.At(c[0]+dx, c[1]+dy, c[2]+dz)
					}
				}
			}
			positions[v], normals[v], feature[v], _ = f.PlaceCellVertex(f.SDF, &cval, c[0], c[1], c[2], true, true)
			if !feature[v] {
				ext.FeatureVertices--
				for _, h := range f.SharpGate(c[0], c[1], c[2], nil) {
					ext.SharpFeatures[h]--
				}
			}
		}); err != nil {
			return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
		}
	}
	if ext.FeatureVertices == 0 {
		feature = nil
	}
	var indices []uint32
	if err := eachQuad(func(v0, v1, v2, v3 int32) {
		indices = scenesculpt.AppendQuad(indices, f.QuadDiagonal(positions, gated, v0, v1, v2, v3), v0, v1, v2, v3)
	}); err != nil {
		return render3d.Mesh{}, math3d.AABB{}, scenesculpt.SculptExtraction{}, err
	}

	if len(indices) < 3 {
		return render3d.Mesh{}, math3d.AABB{}, ext, scenesculpt.ErrSculptNoTriangles
	}
	if boundary, nonManifold := scenesculpt.CountOpenEdges(indices); boundary > 0 || nonManifold > 0 {
		return render3d.Mesh{}, math3d.AABB{}, ext, fmt.Errorf("sculpt surface is not closed (%d boundary edges, %d non-manifold edges); raise resolution or simplify the primitives", boundary, nonManifold)
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
	if feature != nil {
		scenesculpt.SplitCreaseNormals(&mesh, feature)
	}
	return mesh, mesh.Bounds(), ext, nil
}

// WrapSculptAsScene wraps generated sculpt parts as a minimal built *Scene, one drawable whose parts get MeshID and MaterialID 1, 2, ... in order, so kiln's mesh modifiers (smooth, decimate, unwrap-uv, ground, center), topology analyzer, and GLB/OBJ/STL exporters work seamlessly on it.
func WrapSculptAsScene(name string, parts []scenemodel.Part) *sceneclothedit1.Scene {
	if name == "" {
		name = "sculpt"
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: name}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{d}}
	scenesculpt.SetSculptParts(b, d, parts)
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{name: n}
	return &sceneclothedit1.Scene{Path: name + ".sculpt.yaml", Built: b}
}

// label is field path p with its primitive's name, as labelSculptPath prints it.
func (f *SculptField) Label(p string) string { return scenesculpt.LabelSculptPath(p, f.Names) }

// tag is field path p with its primitive's tag, the name or the label sculptTag derives for a primitive without one, as diagnostics and -preview-by legends print it.
func (f *SculptField) Tag(p string) string { return scenesculpt.LabelSculptPath(p, f.tags) }
