package scene

import (
	"context"
	"math"
	"slices"
)

// Draft sculpt grid sizing and minimum-thickness constants.
// Each surface (main solid and separate shells) picks a coarse grid from its
// thinnest union primitive, clamped to [sculptDraftMinRes, sculptDraftMaxRes]
// and never above its authored resolution. Additive primitives thinner than
// sculptDraftMinRadiusVoxels * voxel on a coarsened surface are lifted to that
// floor so thin limbs, ears, horns and wing membranes stay solid and connected
// without breaking into floating fragments.
const (
	sculptDraftMinRes          = 24
	sculptDraftMaxRes          = 96
	sculptDraftTargetVoxels    = 2.0
	sculptDraftMinRadiusVoxels = 0.85
)

// CompileSculptDraftCtx validates and compiles doc for fast draft previewing:
// coarser tube spline tessellation, thickness-aware per-surface draft grid
// resolutions, sub-voxel union thickening on coarsened surfaces, and fast
// Surface Nets extraction and painting without sharp QEF or Newton projection.
func CompileSculptDraftCtx(ctx context.Context, doc *SculptDoc) (*SculptField, error) {
	if doc == nil {
		return CompileSculptCtx(ctx, nil, 0)
	}
	cp := *doc
	cp.draft = true
	return CompileSculptCtx(ctx, &cp, 0)
}

// prepareDraft coarsens each surface of f (main solid and separate shells) for
// draft extraction and thickens sub-voxel additive primitives on coarsened
// surfaces so thin parts stay solid and connected.
func (f *SculptField) prepareDraft(docMirror string, mainMinB, mainMaxB [3]float64, mainMaxK float64) {
	f.draft = true
	f.sharp = nil

	// Track each surface's original authored voxel before coarsening so we only
	// thicken primitives whose surface actually became coarser than authored.
	mainFullVoxel := f.voxel
	if !f.noMain {
		draftRes := f.pickDraftRes(func(i int32) bool {
			return f.primShell == nil || f.primShell[i] == 0
		})
		if draftRes < f.res {
			// Reserve one draft voxel of extra inflation so thickening up to
			// sculptDraftMinRadiusVoxels*voxel never approaches the grid border.
			_, estVoxel := sculptPadVoxel(f.span, f.inflation, draftRes)
			f.res = draftRes
			f.setGrid(sizeSculptGrid(mainMinB, mainMaxB, math.Max(mainMaxK, estVoxel), draftRes, f.mirAx))
		}
	}

	shellFullVoxels := make([]float64, len(f.shells))
	for k := range f.shells {
		sh := &f.shells[k]
		sf := sh.field
		sf.draft = true
		sf.sharp = nil
		shellFullVoxels[k] = sf.voxel

		tag := int32(k + 1)
		in := func(i int32) bool {
			return f.primShell != nil && f.primShell[i] == tag
		}
		draftRes := sf.pickDraftRes(in)
		if draftRes >= sf.res {
			continue
		}
		_, estVoxel := sculptPadVoxel(sf.span, sf.inflation, draftRes)
		maxK := 0.0
		for i := range f.prims {
			if in(int32(i)) {
				maxK = math.Max(maxK, f.prims[i].k)
			}
		}
		padK := math.Max(maxK, estVoxel)
		sf.res = draftRes
		if sh.mirror >= 0 {
			lo, hi := shellBounds(f.prims, f.groups, f.detail, in, false)
			d := sizeSculptGrid(lo, hi, padK, draftRes, -1)
			top := d.minB[sh.mirror] + float64([3]int{d.nx, d.ny, d.nz}[sh.mirror])*d.voxel
			if d.minB[sh.mirror] > 0 || top < 0 {
				sf.setGrid(d)
				continue
			}
			// Wider draft padding crossed the mirror plane; sample both sides symmetrically.
			lo, hi = shellBounds(f.prims, f.groups, f.detail, in, true)
			sf.mirAx = sh.mirror
			sh.mirror = -1
			sf.setGrid(sizeSculptGrid(lo, hi, padK, draftRes, sf.mirAx))
			continue
		}
		lo, hi := shellBounds(f.prims, f.groups, f.detail, in, sf.mirAx >= 0)
		sf.setGrid(sizeSculptGrid(lo, hi, padK, draftRes, sf.mirAx))
	}

	// Lift additive primitives thinner than sculptDraftMinRadiusVoxels*voxel on
	// every coarsened surface.
	for i := range f.prims {
		cp := &f.prims[i]
		if cp.op != "union" {
			continue
		}
		if cp.group >= 0 && f.groups[cp.group].op != "union" {
			continue
		}
		sf := f
		fullVoxel := mainFullVoxel
		if f.primShell != nil && f.primShell[i] > 0 {
			si := f.primShell[i] - 1
			sf = f.shells[si].field
			fullVoxel = shellFullVoxels[si]
		}
		if sf.voxel <= fullVoxel {
			continue
		}
		minR := sculptDraftMinRadiusVoxels * sf.voxel
		thickenDraftPrim(cp, minR)
	}

	// Share the thickened primitive slice with every shell (already aliased, keep
	// shell pointers consistent with any field copies).
	for k := range f.shells {
		f.shells[k].field.prims = f.prims
	}
}

// pickDraftRes chooses a draft resolution for sf from the thinnest non-paint
// primitive include accepts, targeting sculptDraftTargetVoxels across it and
// clamping to [min(sf.res, minRes), min(sf.res, sculptDraftMaxRes)]. Surfaces
// with subtract or intersect cuts also keep at least half their authored
// resolution (up to sculptDraftMaxRes) because cuts can carve thin walls out of
// thick additive primitives.
func (sf *SculptField) pickDraftRes(include func(int32) bool) int {
	hi := min(sf.res, sculptDraftMaxRes)
	hasCut := false
	minThick := math.Inf(1)
	for i := range sf.prims {
		if !include(int32(i)) {
			continue
		}
		cp := &sf.prims[i]
		if cp.op == "paint" {
			continue
		}
		if cp.op != "union" || (cp.group >= 0 && sf.groups[cp.group].op != "union") {
			hasCut = true
		}
		if t := primThickness(cp); t > 0 && t < minThick {
			minThick = t
		}
	}
	minRes := sculptDraftMinRes
	if hasCut {
		minRes = max(minRes, sf.res/2)
	}
	lo := min(sf.res, minRes)
	if lo >= hi {
		return hi
	}
	if math.IsInf(minThick, 1) {
		return lo
	}
	wantVoxel := minThick / sculptDraftTargetVoxels
	for res := lo; res < hi; res++ {
		if _, v := sculptPadVoxel(sf.span, sf.inflation, res); v <= wantVoxel {
			return res
		}
	}
	return hi
}

// thickenDraftPrim raises any thin dimension of additive primitive cp to at
// least half-thickness minR while preserving wider dimensions (such as a ribbon
// tube's total width r + w) so the silhouette stays faithful and never breaks.
func thickenDraftPrim(cp *compiledPrim, minR float64) {
	switch cp.shape {
	case "sphere":
		if cp.r1 < minR {
			cp.r1 = minR
		}
	case "ellipsoid":
		for c := range 3 {
			if cp.radii[c] < minR {
				cp.radii[c] = minR
			}
		}
	case "capsule":
		if cp.r1 < minR {
			cp.r1 = minR
		}
		if cp.r2 < minR {
			cp.r2 = minR
		}
	case "box":
		for c := range 3 {
			if cp.halfSize[c]+cp.round < minR {
				cp.halfSize[c] = max(0, minR-cp.round)
			}
		}
	case "torus":
		if cp.r2 < minR {
			cp.r2 = minR
		}
	case "tube":
		if cp.tube == nil {
			return
		}
		// Copy the tube and its segments before mutating so no shared state is aliased.
		t := *cp.tube
		t.segs = slices.Clone(t.segs)
		t.chunks = nil
		flattenSection := false
		if t.section != tubeStadium {
			for i := range t.segs {
				if t.segs[i].qa < minR || t.segs[i].qb < minR {
					flattenSection = true
					break
				}
			}
		}
		changed := flattenSection
		for i := range t.segs {
			s := &t.segs[i]
			if s.ra < minR {
				s.wa = max(0, s.wa+s.ra-minR)
				s.ra = minR
				changed = true
			}
			if s.rb < minR {
				s.wb = max(0, s.wb+s.rb-minR)
				s.rb = minR
				changed = true
			}
			if flattenSection {
				s.sec = tubeStadium
				s.qa, s.qb = 0, 0
				s.mitreA, s.mitreB = false, false
				s.cosh = 1
			}
		}
		if !changed {
			return
		}
		if flattenSection {
			t.section = tubeStadium
			t.edge = 0
		}
		t.rmax = 0
		for i := range t.segs {
			t.rmax = max(t.rmax, max(t.segs[i].ra, t.segs[i].rb))
		}
		if !t.closed && len(t.segs) > 0 {
			t.tips = [2]float64{t.segs[0].ra, t.segs[len(t.segs)-1].rb}
		}
		t.rebuildBounds()
		cp.tube = &t
	}
}
