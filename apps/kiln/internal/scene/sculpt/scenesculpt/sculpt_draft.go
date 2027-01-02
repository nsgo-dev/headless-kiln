package scenesculpt

import (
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
	SculptDraftMinRes          = 24
	SculptDraftMaxRes          = 96
	SculptDraftTargetVoxels    = 2.0
	SculptDraftMinRadiusVoxels = 0.85
)

// thickenDraftPrim raises any thin dimension of additive primitive cp to at
// least half-thickness minR while preserving wider dimensions (such as a ribbon
// tube's total width r + w) so the silhouette stays faithful and never breaks.
func ThickenDraftPrim(cp *CompiledPrim, minR float64) {
	switch cp.Shape {
	case "sphere":
		if cp.R1 < minR {
			cp.R1 = minR
		}
	case "ellipsoid":
		for c := range 3 {
			if cp.Radii[c] < minR {
				cp.Radii[c] = minR
			}
		}
	case "capsule":
		if cp.R1 < minR {
			cp.R1 = minR
		}
		if cp.R2 < minR {
			cp.R2 = minR
		}
	case "box":
		for c := range 3 {
			if cp.HalfSize[c]+cp.Round < minR {
				cp.HalfSize[c] = max(0, minR-cp.Round)
			}
		}
	case "torus":
		if cp.R2 < minR {
			cp.R2 = minR
		}
	case "tube":
		if cp.Tube == nil {
			return
		}
		// Copy the tube and its segments before mutating so no shared state is aliased.
		t := *cp.Tube
		t.Segs = slices.Clone(t.Segs)
		t.chunks = nil
		flattenSection := false
		if t.Section != tubeStadium {
			for i := range t.Segs {
				if t.Segs[i].qa < minR || t.Segs[i].qb < minR {
					flattenSection = true
					break
				}
			}
		}
		changed := flattenSection
		for i := range t.Segs {
			s := &t.Segs[i]
			if s.Ra < minR {
				s.Wa = max(0, s.Wa+s.Ra-minR)
				s.Ra = minR
				changed = true
			}
			if s.Rb < minR {
				s.Wb = max(0, s.Wb+s.Rb-minR)
				s.Rb = minR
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
			t.Section = tubeStadium
			t.Edge = 0
		}
		t.Rmax = 0
		for i := range t.Segs {
			t.Rmax = max(t.Rmax, max(t.Segs[i].Ra, t.Segs[i].Rb))
		}
		if !t.Closed && len(t.Segs) > 0 {
			t.Tips = [2]float64{t.Segs[0].Ra, t.Segs[len(t.Segs)-1].Rb}
		}
		t.rebuildBounds()
		cp.Tube = &t
	case "panel":
		if cp.Panel == nil || cp.Panel.half*cp.Panel.Scale >= minR {
			return
		}
		// The sheet grows on both faces; its outline stays.
		pn := *cp.Panel
		pn.half = minR / pn.Scale
		if pn.Body == nil {
			pn.Bounds()
		} else {
			pn.ConformBounds()
		}
		cp.Panel = &pn
	case "band", "beard", "layer", "eye", "garment", "wing", "fan", "plume", "plumage", "crystals":
		cp.Lay = cp.Lay.Thickened(minR)
	}
}
