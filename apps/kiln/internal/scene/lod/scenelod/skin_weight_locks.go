package scenelod

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lockEpsilon is how far a locked total may sit above 1, or a settled total from 1, before the locks count as unkeepable.
const lockEpsilon = 1e-6

// jointMask resolves bone names to a per-joint mask for each skinned part's skin, as Blender resolves vertex group locks by name. It fails when a name matches no joint of any part, so a misspelt lock never silently does nothing; with no names it returns nil masks.
func jointMask(ds []*scenemodel.Drawable, names []string, what string) ([][]bool, error) {
	if len(names) == 0 {
		return make([][]bool, len(ds)), nil
	}
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[n] = true
	}
	found := map[string]bool{}
	masks := make([][]bool, len(ds))
	for i, d := range ds {
		m := make([]bool, len(d.Skin.Joints))
		for k, j := range d.Skin.Joints {
			if j != nil && want[j.Name] {
				m[k] = true
				found[j.Name] = true
			}
		}
		masks[i] = m
	}
	var missing []string
	for _, n := range names {
		if !found[n] && !slices.Contains(missing, n) {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s: no joint named %s", what, strings.Join(missing, ", "))
	}
	return masks, nil
}

// maskFunc reports membership of a joint index in mask; a nil mask holds no joint.
func maskFunc(mask []bool) func(uint16) bool {
	if mask == nil {
		return nil
	}
	return func(j uint16) bool { return int(j) < len(mask) && mask[j] }
}

// settleWeights merges entries, keeps at most limit of them (locked influences first, then by weight), and rescales them to sum to 1 as Blender's Normalize All with locked groups does: the unlocked influences share 1 minus the locked total. held marks further joints to keep unchanged when the rest can absorb the difference, as Levels and auto-normalize keep the edited group. When even the locks cannot be kept, because the locked total exceeds 1 or nothing unlocked is left to absorb the difference, every influence scales together and conflict is true.
func settleWeights(entries []scenecore3.JointWeight, limit int, locked, held func(uint16) bool) (out []scenecore3.JointWeight, conflict bool) {
	if limit <= 0 || limit > 4 {
		limit = 4
	}
	merged := scenecore6.MergeJointWeights(entries)
	if locked != nil {
		// Locked influences outrank unlocked ones for the limited slots; the sort is stable, so each side stays in weight order.
		slices.SortStableFunc(merged, func(a, b scenecore3.JointWeight) int {
			la, lb := locked(a.Joint), locked(b.Joint)
			switch {
			case la && !lb:
				return -1
			case lb && !la:
				return 1
			}
			return 0
		})
	}
	if len(merged) > limit {
		merged = merged[:limit]
	}
	try := func(fixed func(uint16) bool) bool {
		var f, r float64
		for _, e := range merged {
			if fixed(e.Joint) {
				f += e.Weight
			} else {
				r += e.Weight
			}
		}
		if r == 0 {
			return math.Abs(f-1) <= lockEpsilon
		}
		if f > 1+lockEpsilon {
			return false
		}
		scale := max(0, 1-f) / r
		for i := range merged {
			if !fixed(merged[i].Joint) {
				merged[i].Weight *= scale
			}
		}
		return true
	}
	isLocked := func(j uint16) bool { return locked != nil && locked(j) }
	if held != nil && try(func(j uint16) bool { return isLocked(j) || held(j) }) {
		return merged, false
	}
	if locked != nil && try(isLocked) {
		return merged, false
	}
	hadLock := false
	for _, e := range merged {
		if isLocked(e.Joint) {
			hadLock = true
			break
		}
	}
	return merged, hadLock
}

// packSettled settles entries under the locks and packs them into a vertex's four skin slots, counting a lock conflict in rep.
func packSettled(entries []scenecore3.JointWeight, limit int, locked, held func(uint16) bool, fb uint16, rep *SkinWeightReport) ([4]uint16, math3d.Vec4, int) {
	settled, conflict := settleWeights(entries, limit, locked, held)
	if conflict {
		rep.LockConflicts++
	}
	return scenecore7.PackInfluences(settled, limit, fb)
}

// LevelSkinWeights runs Blender's Levels on the skin weights: each influence of a bone in bones (every bone when bones is empty) becomes clamp(weight*gain + offset, 0, 1), on the vertices it already influences. The vertex is then renormalized keeping the levelled bones as they are where the other unlocked bones can absorb the difference, and keeping the bones in locked unchanged throughout, as Blender's vertex group locks do.
func LevelSkinWeights(b *scenemodel.Built, offset, gain float64, bones, locked []string) (SkinWeightReport, error) {
	var rep SkinWeightReport
	if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < -1 || offset > 1 {
		return rep, fmt.Errorf("levels weights: offset must be in [-1, 1], got %g", offset)
	}
	if math.IsNaN(gain) || math.IsInf(gain, 0) || gain < 0 {
		return rep, fmt.Errorf("levels weights: gain must be finite and >= 0, got %g", gain)
	}
	ds, ps, err := CollectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	lockMasks, err := jointMask(ds, locked, "lock weights")
	if err != nil {
		return rep, err
	}
	selMasks, err := jointMask(ds, bones, "levels weights")
	if err != nil {
		return rep, err
	}
	for i, p := range ps {
		jointCount := len(ds[i].Skin.Joints)
		isLocked := maskFunc(lockMasks[i])
		var held func(uint16) bool
		if len(bones) > 0 {
			held = maskFunc(selMasks[i])
		}
		for v := range p.Mesh.Positions {
			infl := scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			sum := 0.0
			for _, e := range infl {
				sum += e.Weight
			}
			for k := range infl {
				infl[k].Weight /= sum
				j := infl[k].Joint
				if (isLocked != nil && isLocked(j)) || (held != nil && !held(j)) {
					continue
				}
				nw := min(1, max(0, infl[k].Weight*gain+offset))
				if nw != infl[k].Weight {
					rep.Levelled++
				}
				infl[k].Weight = nw
			}
			fb := FallbackJointFor(p.Skin.Joints[v], jointCount)
			j4, w4, n := packSettled(infl, 4, isLocked, held, fb, &rep)
			p.Skin.Joints[v] = j4
			p.Skin.Weights[v] = w4
			rep.Vertices++
			rep.MaxInfluences = max(rep.MaxInfluences, n)
		}
	}
	return rep, nil
}
