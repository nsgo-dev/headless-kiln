package sceneinspect

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// skinQuality reports skin-weight-bleed for a skin with vertices weighted to joints far apart in its hierarchy, and skin-joint-outside for weighted joints that sit outside the mesh they deform at bind pose.
func (in *Inspector) skinQuality(r *scenecore3.SkinRec, info scenecore6.SkinInfo, field string) {
	s := scenelod.GatherSkinSurface(r)
	if len(s.Pos) == 0 {
		return
	}
	in.weightBleed(r, info, field, s)
	in.jointsOutside(r, info, field, s)
}

func (in *Inspector) weightBleed(r *scenecore3.SkinRec, info scenecore6.SkinInfo, field string, s scenelod.InternalSkinSurface) {
	hops := map[[2]uint16]int{}
	side := map[[2]uint16]bool{}
	pairs := map[[2]uint16]int{}
	bled := 0
	for v := range s.Pos {
		js, ws := s.Joints[v], s.Weights[v]
		far := false
		for a := range 4 {
			for b := a + 1; b < 4; b++ {
				ja, jb := js[a], js[b]
				if ws[a] < scenelod.BleedWeight || ws[b] < scenelod.BleedWeight || ja == jb || int(ja) >= len(info.Joints) || int(jb) >= len(info.Joints) {
					continue
				}
				key := [2]uint16{min(ja, jb), max(ja, jb)}
				h, ok := hops[key]
				if !ok {
					h = scenelod.JointHops(info.Joints, int(key[0]), int(key[1]))
					hops[key] = h
					side[key] = h >= scenelod.BleedHops && scenelod.SideBySide(info.Joints, int(key[0]), int(key[1]))
				}
				if h >= scenelod.BleedHops && !side[key] {
					pairs[key]++
					far = true
				}
			}
		}
		if far {
			bled++
		}
	}
	if bled == 0 || float64(bled) < scenelod.BleedShare*float64(len(s.Pos)) {
		return
	}
	var worst [2]uint16
	most := 0
	for k, n := range pairs {
		if n > most || (n == most && (k[0] < worst[0] || (k[0] == worst[0] && k[1] < worst[1]))) {
			worst, most = k, n
		}
	}
	in.Add(r.Object, field, diag.Warning, diag.CodeSkinWeightBleed,
		fmt.Sprintf("%d of the %d vertices of skin %q of %q are weighted at least %g to two joints %d or more bones apart, most often %s and %s (%d vertices, %d bones apart), so moving one drags the other's part of the mesh",
			bled, len(s.Pos), info.Name, r.Object, scenelod.BleedWeight, scenelod.BleedHops, info.Joints[worst[0]].ID, info.Joints[worst[1]].ID, most, hops[worst]),
		"weight those vertices to the bones beside them; kiln rig weights an unskinned mesh by distance through the mesh, which keeps limbs that touch apart")
}

func (in *Inspector) jointsOutside(r *scenecore3.SkinRec, info scenecore6.SkinInfo, field string, s scenelod.InternalSkinSurface) {
	if len(s.Tris) == 0 {
		return
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range s.Pos {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	tol := scenelod.JointOutsideShare * math.Max(hi[0]-lo[0], math.Max(hi[1]-lo[1], hi[2]-lo[2]))
	sk := r.Skin
	type outside struct {
		joint int
		dist  float64
	}
	found := make([]outside, len(sk.Joints))
	var wg sync.WaitGroup
	for i := range sk.Joints {
		found[i].joint = -1
		if i >= len(info.Joints) || info.Joints[i].Vertices == 0 || i >= len(sk.InverseBind) {
			continue
		}
		m, ok := sk.InverseBind[i].Inverse()
		if !ok {
			continue
		}
		jp := m.TransformPoint(scenesculpt.Vec3f([3]float64{}))
		p := [3]float64{float64(jp.X), float64(jp.Y), float64(jp.Z)}
		wg.Go(func() {
			if math.Abs(scenelod.WindingNumber(p, s)) >= 0.5 {
				return
			}
			d := math.Inf(1)
			for _, t := range s.Tris {
				d = math.Min(d, scenelod.PointTriangleDist(p, s.Pos[t[0]], s.Pos[t[1]], s.Pos[t[2]]))
			}
			if d > tol {
				found[i] = outside{i, d}
			}
		})
	}
	wg.Wait()
	var names []string
	worst := 0.0
	for _, o := range found {
		if o.joint >= 0 {
			names = append(names, info.Joints[o.joint].ID)
			worst = math.Max(worst, o.dist)
		}
	}
	if len(names) == 0 {
		return
	}
	slices.Sort(names)
	list := strings.Join(names, ", ")
	if len(names) > 12 {
		list = strings.Join(names[:12], ", ") + fmt.Sprintf(" and %d more", len(names)-12)
	}
	in.Add(r.Object, field, diag.Warning, diag.CodeSkinJointOutside,
		fmt.Sprintf("%d weighted joints of skin %q of %q sit outside the mesh they deform at bind pose, up to %.3g m from its surface: %s; a limb turns about its joint, so the mesh around it shears instead of bending", len(names), info.Name, r.Object, worst, list),
		"move each joint inside the part it bends, at the centre of the crease; with kiln rig, set it with -landmark")
}
