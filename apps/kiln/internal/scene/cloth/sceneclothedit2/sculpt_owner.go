package sceneclothedit2

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// mainFragments splits the main solid's triangles of sc (surface tag 0, positions mapped to sculpt space by inv) into pieces and returns every piece but the largest as a fragment.
func (f *SculptField) MainFragments(sc *sceneclothedit1.Scene, inv math3d.Mat4) []scenesculpt.SculptFragment {
	d := sc.Built.Drawables[0]
	ids := map[scenecore3.QuantVert]int32{}
	var pos [][3]float64
	var tris [][3]int32
	for pi := range d.Parts {
		m := d.Parts[pi].Mesh
		weld := make([]int32, len(m.Positions))
		for v, p := range m.Positions {
			if sc.ShellTag(pi, v) != 0 {
				weld[v] = -1
				continue
			}
			k := scenecore5.QuantizeWorld(p)
			id, ok := ids[k]
			if !ok {
				id = int32(len(pos))
				ids[k] = id
				q := inv.TransformPoint(p)
				pos = append(pos, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)})
			}
			weld[v] = id
		}
		for t := 0; t+2 < len(m.Indices); t += 3 {
			a, b, c := weld[m.Indices[t]], weld[m.Indices[t+1]], weld[m.Indices[t+2]]
			if a < 0 || b < 0 || c < 0 || a == b || b == c || a == c {
				continue
			}
			tris = append(tris, [3]int32{a, b, c})
		}
	}
	shells, shellOf := scenetopology.WeldShells(pos, tris)
	if len(shells) < 2 {
		return nil
	}
	vertShell := make([]int, len(pos))
	for ti, t := range tris {
		for _, v := range t {
			vertShell[v] = shellOf[ti]
		}
	}
	var main [][3]float64
	members := make([][][3]float64, len(shells))
	for v, p := range pos {
		if k := vertShell[v]; k == 0 {
			main = append(main, p)
		} else {
			members[k] = append(members[k], p)
		}
	}
	w := make([]float64, len(f.Prims))
	out := make([]scenesculpt.SculptFragment, 0, len(shells)-1)
	for k := 1; k < len(shells); k++ {
		sh := &shells[k]
		c := sh.Centroid()
		f.ShapeBlend(c[0], c[1], c[2], w)
		out = append(out, scenesculpt.SculptFragment{Owner: max(scenesculpt.Argmax(w), 0), Triangles: sh.Tris, Size: sh.InternalSize(), Gap: scenesculpt.ShellGap(members[k], sh.Lo, sh.Hi, main), Centroid: c})
	}
	return out
}

// mirrorTwins pairs each fragment of a mirrored sculpt with its mirror image, another fragment of the same primitive whose centroid is its own reflected across the mirror plane to within a voxel and whose triangles differ by at most a tenth, so a pair is reported once: twin[k] is the index of fragment k's twin, -1 for none. A fragment centred on the plane is its own image and has none.
func (f *SculptField) MirrorTwins(frags []scenesculpt.SculptFragment) []int {
	twin := make([]int, len(frags))
	for k := range twin {
		twin[k] = -1
	}
	if f.MirAx < 0 {
		return twin
	}
	for a := range frags {
		if twin[a] >= 0 || math.Abs(frags[a].Centroid[f.MirAx]) <= f.InternalVoxel {
			continue
		}
		for b := a + 1; b < len(frags); b++ {
			fa, fb := &frags[a], &frags[b]
			if twin[b] >= 0 || fa.Owner != fb.Owner || 10*scenesculpt.AbsInt(fa.Triangles-fb.Triangles) > max(fa.Triangles, fb.Triangles) {
				continue
			}
			r := fb.Centroid
			r[f.MirAx] = -r[f.MirAx]
			if scenesculpt.Dist3(fa.Centroid, r) <= f.InternalVoxel {
				twin[a], twin[b] = b, a
				break
			}
		}
	}
	return twin
}

// fragmentFix is the change that joins primitive i's fragment fr to the main body: where the primitive is thinner than two voxels, the resolution or thickness that samples it, the resolution that keeps a connection broken by sampling (a gap of at most two voxels), or else overlapping the primitive with the body. The primitive's thickness there is twice its depth at the fragment's centroid, when that lies inside it, so a tube tapering to a tip that crumbles is thin there however thick its root.
func (f *SculptField) FragmentFix(i int, cp *scenesculpt.CompiledPrim, label string, fr scenesculpt.SculptFragment) string {
	sf, setRes := f.GridOf(i)
	t := scenesculpt.PrimThickness(cp)
	if d, _ := f.PrimDistance(i, fr.Centroid[0], fr.Centroid[1], fr.Centroid[2]); d < 0 {
		t = math.Min(t, -2*d)
	}
	if t < scenesculpt.SculptThinVoxels*sf.InternalVoxel {
		return sf.thinFix(setRes, cp, t)
	}
	gap := fr.Gap
	if gap <= scenesculpt.SculptThinVoxels*sf.InternalVoxel {
		if res := sf.ResolutionFor(sf.InternalVoxel / 2); res > 0 {
			return fmt.Sprintf("a connection thinner than two voxels of %.3g m broke in sampling: set %s to %d or more, or make %s at least %.3g m thick where it joins the body", sf.InternalVoxel, setRes, res, label, scenesculpt.SculptThinVoxels*sf.InternalVoxel) + sf.separateHint(cp, sf.InternalVoxel)
		}
		return fmt.Sprintf("a connection thinner than two voxels of %.3g m broke in sampling: make %s at least %.3g m thick where it joins the body", sf.InternalVoxel, label, scenesculpt.SculptThinVoxels*sf.InternalVoxel) + sf.separateHint(cp, sf.InternalVoxel)
	}
	return fmt.Sprintf("move or grow %s by %.3g m so it overlaps the body, or put it in a group with surface: separate if it is meant to stand apart", label, gap)
}
