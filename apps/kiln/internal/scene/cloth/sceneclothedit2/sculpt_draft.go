package sceneclothedit2

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// prepareDraft coarsens each surface of f (main solid and separate shells) for
// draft extraction and thickens sub-voxel additive primitives on coarsened
// surfaces so thin parts stay solid and connected.
func (f *SculptField) prepareDraft(docMirror string, mainMinB, mainMaxB [3]float64, mainMaxK float64) {
	f.Draft = true
	f.Sharp = nil

	// Track each surface's original authored voxel before coarsening so we only
	// thicken primitives whose surface actually became coarser than authored.
	mainFullVoxel := f.InternalVoxel
	if !f.NoMain {
		draftRes := f.pickDraftRes(func(i int32) bool {
			return f.primShell == nil || f.primShell[i] == 0
		})
		if draftRes < f.Res {
			// Reserve one draft voxel of extra inflation so thickening up to
			// sculptDraftMinRadiusVoxels*voxel never approaches the grid border.
			_, estVoxel := scenesculpt.SculptPadVoxel(f.span, f.inflation, draftRes)
			f.Res = draftRes
			f.setGrid(scenesculpt.SizeSculptGrid(mainMinB, mainMaxB, math.Max(mainMaxK, estVoxel), draftRes, f.MirAx))
		}
	}

	shellFullVoxels := make([]float64, len(f.Shells))
	for k := range f.Shells {
		sh := &f.Shells[k]
		sf := sh.Field
		sf.Draft = true
		sf.Sharp = nil
		shellFullVoxels[k] = sf.InternalVoxel

		tag := int32(k + 1)
		in := func(i int32) bool {
			return f.primShell != nil && f.primShell[i] == tag || slices.Contains(sh.members, i)
		}
		draftRes := sf.pickDraftRes(in)
		if draftRes >= sf.Res {
			continue
		}
		_, estVoxel := scenesculpt.SculptPadVoxel(sf.span, sf.inflation, draftRes)
		maxK := 0.0
		for i := range f.Prims {
			if in(int32(i)) {
				maxK = math.Max(maxK, f.Prims[i].K)
			}
		}
		padK := math.Max(maxK, estVoxel)
		sf.Res = draftRes
		if sh.Mirror >= 0 {
			lo, hi := scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, false)
			d := scenesculpt.SizeSculptGrid(lo, hi, padK, draftRes, -1)
			top := d.MinB[sh.Mirror] + float64([3]int{d.Nx, d.Ny, d.Nz}[sh.Mirror])*d.Voxel
			if d.MinB[sh.Mirror] > 0 || top < 0 {
				sf.setGrid(d)
				continue
			}
			// Wider draft padding crossed the mirror plane; sample both sides symmetrically.
			lo, hi = scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, true)
			sf.MirAx = sh.Mirror
			sh.Mirror = -1
			sf.setGrid(scenesculpt.SizeSculptGrid(lo, hi, padK, draftRes, sf.MirAx))
			continue
		}
		lo, hi := scenesculpt.ShellBounds(f.Prims, f.Groups, f.Detail, in, sf.MirAx >= 0)
		sf.setGrid(scenesculpt.SizeSculptGrid(lo, hi, padK, draftRes, sf.MirAx))
	}

	// Lift additive primitives thinner than sculptDraftMinRadiusVoxels*voxel on
	// every coarsened surface.
	for i := range f.Prims {
		cp := &f.Prims[i]
		if cp.Op != "union" {
			continue
		}
		if cp.Group >= 0 && f.Groups[cp.Group].Op != "union" {
			continue
		}
		sf := f
		fullVoxel := mainFullVoxel
		if f.primShell != nil && f.primShell[i] > 0 {
			si := f.primShell[i] - 1
			sf = f.Shells[si].Field
			fullVoxel = shellFullVoxels[si]
		}
		if sf.InternalVoxel <= fullVoxel {
			continue
		}
		minR := scenesculpt.SculptDraftMinRadiusVoxels * sf.InternalVoxel
		scenesculpt.ThickenDraftPrim(cp, minR)
	}
	for i := range f.Prims {
		if in := f.Prims[i].Inlay(); in != nil {
			// An ornament lies on its wearer as the draft thickened it.
			f.Prims[i].Lay = in.On(f.Prims)
		}
	}

	// Share the thickened primitive slice with every shell (already aliased, keep
	// shell pointers consistent with any field copies).
	for k := range f.Shells {
		f.Shells[k].Field.Prims = f.Prims
	}
}

// pickDraftRes chooses a draft resolution for sf from the thinnest non-paint
// primitive include accepts, targeting sculptDraftTargetVoxels across it and
// clamping to [min(sf.res, minRes), min(sf.res, sculptDraftMaxRes)]. Surfaces
// with subtract or intersect cuts also keep at least half their authored
// resolution (up to sculptDraftMaxRes) because cuts can carve thin walls out of
// thick additive primitives.
func (sf *SculptField) pickDraftRes(include func(int32) bool) int {
	hi := min(sf.Res, scenesculpt.SculptDraftMaxRes)
	hasCut := false
	minThick := math.Inf(1)
	for i := range sf.Prims {
		if !include(int32(i)) {
			continue
		}
		cp := &sf.Prims[i]
		if cp.Op == "paint" {
			continue
		}
		if cp.Op != "union" || (cp.Group >= 0 && sf.Groups[cp.Group].Op != "union") {
			hasCut = true
		}
		if t := scenesculpt.PrimThickness(cp); t > 0 && t < minThick {
			minThick = t
		}
	}
	minRes := scenesculpt.SculptDraftMinRes
	if hasCut {
		minRes = max(minRes, sf.Res/2)
	}
	lo := min(sf.Res, minRes)
	if lo >= hi {
		return hi
	}
	if math.IsInf(minThick, 1) {
		return lo
	}
	wantVoxel := minThick / scenesculpt.SculptDraftTargetVoxels
	for res := lo; res < hi; res++ {
		if _, v := scenesculpt.SculptPadVoxel(sf.span, sf.inflation, res); v <= wantVoxel {
			return res
		}
	}
	return hi
}

// coarseMinRes is the resolution Coarsen leaves every surface that has it: below it a grid costs next to nothing.
const coarseMinRes = 48

// coarseThinVoxels is how many voxels across Coarsen leaves the thinnest part of a surface: the SculptThinVoxels that keep a part in one piece give a thin blade a stepped edge.
const coarseThinVoxels = 3

// Coarsen halves the grid of the main solid and of every shell, for a build that is only looked at. A surface with a part that the halved grid would sample with fewer than coarseThinVoxels voxels across gets the resolution which that part needs, and its own where that is not enough either. The field itself, and so what a bake reads of it, stays as it is. Call it before the surfaces are extracted.
func (f *SculptField) Coarsen() {
	if !f.NoMain {
		if res := f.coarseRes(func(i int32) bool { return f.primShell == nil || f.primShell[i] == 0 }); res < f.Res {
			f.Res = res
			f.setGrid(scenesculpt.SizeSculptGrid(f.solid.lo, f.solid.hi, f.solid.k, res, f.MirAx))
		}
	}
	for k := range f.Shells {
		sh := &f.Shells[k]
		if res := sh.Field.coarseRes(func(i int32) bool { return slices.Contains(sh.members, i) }); res < sh.Field.Res {
			sh.Field.Res = res
			f.sizeShell(sh, f.mirrorAxis(sh.members))
		}
	}
}

// coarseRes is the resolution Coarsen gives the surface sf, made of the primitives in accepts.
func (sf *SculptField) coarseRes(in func(int32) bool) int {
	half := max(sf.Res/2, min(coarseMinRes, sf.Res))
	thin := math.Inf(1)
	for i := range sf.Prims {
		if sf.Prims[i].Op != "paint" && in(int32(i)) {
			thin = math.Min(thin, scenesculpt.PrimThickness(&sf.Prims[i]))
		}
	}
	for res := half; res < sf.Res; res++ {
		if _, voxel := scenesculpt.SculptPadVoxel(sf.span, sf.inflation, res); coarseThinVoxels*voxel <= thin {
			return res
		}
	}
	return sf.Res
}
