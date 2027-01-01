package cadcompile

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// AnalyzeCraftsmanship computes the deterministic pairwise assembly contact graph,
// exact 3D clearances, wall-thickness sampling, and mid-plane cross-section summary.
func AnalyzeCraftsmanship(asm *CompiledAssembly, opts cadcore.CraftsmanshipOptions) *cadcore.CraftsmanshipReport {
	o := opts.WithDefaults()
	rep := &cadcore.CraftsmanshipReport{}
	if asm == nil || len(asm.Parts) == 0 {
		return rep
	}

	bvhs := make([]*cadcore.TriBVH, len(asm.Parts))
	boxes := make([]cadcore.BBox, len(asm.Parts))
	rep.Parts = make([]cadcore.PartCraftsmanship, len(asm.Parts))
	for i, p := range asm.Parts {
		bvhs[i], boxes[i] = cadcore.BuildMeshBVH(p.Mesh), p.Mesh.Bounds()
		wt := cadcore.WallThicknessBVH(bvhs[i], o.MinWallThreshold)
		midY := 0.5 * (p.Bounds.Min.Y + p.Bounds.Max.Y)
		cs, _ := cadcore.CrossSection(p.Mesh, "y", midY)
		rep.Parts[i] = cadcore.PartCraftsmanship{
			Name:            p.Name,
			WallThickness:   wt,
			Shelled:         p.Shelled,
			MidSectionArea:  cs.Area,
			MidSectionLoops: cs.LoopCount,
		}
	}

	for i := 0; i < len(asm.Parts); i++ {
		for j := i + 1; j < len(asm.Parts); j++ {
			// Parts whose boxes are further apart than a near gap are disjoint. How far apart nobody asks, and in a model of hundreds of parts finding out took nearly all the time of a check.
			if !o.IncludeDisjoint && !cadcore.BoxesOverlap(boxes[i], boxes[j], max(o.ContactTol, o.NearGapTol)) {
				rep.DisjointPairs++
				continue
			}
			state, dist := cadcore.ClassifyPairBVH(asm.Parts[i].Mesh, asm.Parts[j].Mesh, bvhs[i], bvhs[j], o.ContactTol, o.NearGapTol)
			switch state {
			case cadcore.ContactIntersecting:
				rep.IntersectingPairs++
			case cadcore.ContactTouching:
				rep.ContactPairs++
			case cadcore.ContactNearGap:
				rep.NearGapPairs++
			case cadcore.ContactDisjoint:
				rep.DisjointPairs++
			}
			if state != cadcore.ContactDisjoint || o.IncludeDisjoint {
				rep.Contacts = append(rep.Contacts, cadcore.PartContact{
					PartA:     asm.Parts[i].Name,
					PartB:     asm.Parts[j].Name,
					State:     state,
					Clearance: dist,
				})
			}
		}
	}

	return rep
}
