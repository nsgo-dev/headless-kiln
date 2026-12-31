package sceneinspect

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// skinQuality reports skin-weight-bleed for a skin with vertices weighted to joints far apart in its hierarchy that tear when those joints turn (see skinTears), and skin-joint-outside for weighted joints that sit outside the mesh they deform at bind pose, unless it is worn over a body they are inside.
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
	far := make([]bool, len(s.Pos))
	for v := range s.Pos {
		js, ws := s.Joints[v], s.Weights[v]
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
					far[v] = true
				}
			}
		}
		if far[v] {
			bled++
		}
	}
	if bled == 0 || float64(bled) < scenelod.BleedShare*float64(len(s.Pos)) {
		return
	}
	triangles, torn := skinTears(s, info.Joints, pairs, far)
	tears := 0
	for _, on := range torn {
		if on {
			tears++
		}
	}
	if tears == 0 || float64(tears) < tearShare*float64(len(s.Pos)) {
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
		fmt.Sprintf("%d of the %d vertices of skin %q of %q are weighted at least %g to two joints %d or more bones apart, most often %s and %s (%d vertices, %d bones apart), so moving one drags the other's part of the mesh: swinging the limbs between them 30 degrees stretches %d triangles to more than twice their length",
			bled, len(s.Pos), info.Name, r.Object, scenelod.BleedWeight, scenelod.BleedHops, info.Joints[worst[0]].ID, info.Joints[worst[1]].ID, most, hops[worst], triangles),
		"weight those vertices to the bones beside them; kiln rig weights an unskinned mesh by distance through the mesh, which keeps limbs that touch apart")
}

func (in *Inspector) jointsOutside(r *scenecore3.SkinRec, info scenecore6.SkinInfo, field string, s scenelod.InternalSkinSurface) {
	if len(s.Tris) == 0 {
		return
	}
	tol := outsideTolerance(s)
	sk := r.Skin
	type outside struct {
		joint int
		dist  float64
	}
	found := make([]outside, len(sk.Joints))
	var wg sync.WaitGroup
	for i := range sk.Joints {
		found[i].joint = -1
		if i >= len(info.Joints) || info.Joints[i].Vertices == 0 {
			continue
		}
		p, ok := bindPosition(sk, i)
		if !ok {
			continue
		}
		wg.Go(func() {
			if d := outsideBy(p, s); d > tol {
				found[i] = outside{i, d}
			}
		})
	}
	wg.Wait()
	var names []string
	worst := 0.0
	for _, o := range found {
		if o.joint >= 0 && !in.worn(r, info, o.joint) {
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

// outsideTolerance is how far outside s a joint may lie.
func outsideTolerance(s scenelod.InternalSkinSurface) float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range s.Pos {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	return scenelod.JointOutsideShare * math.Max(hi[0]-lo[0], math.Max(hi[1]-lo[1], hi[2]-lo[2]))
}

// outsideBy returns how far p is from the surface of s, zero inside it.
func outsideBy(p [3]float64, s scenelod.InternalSkinSurface) float64 {
	if math.Abs(scenelod.WindingNumber(p, s)) >= 0.5 {
		return 0
	}
	d := math.Inf(1)
	for _, t := range s.Tris {
		d = math.Min(d, scenelod.PointTriangleDist(p, s.Pos[t[0]], s.Pos[t[1]], s.Pos[t[2]]))
	}
	return d
}

// bindPosition returns where joint i of sk lies in the bind pose, in the space of the mesh it deforms.
func bindPosition(sk *scenemodel.Skin, i int) (p [3]float64, ok bool) {
	if i >= len(sk.InverseBind) {
		return p, false
	}
	m, ok := sk.InverseBind[i].Inverse()
	if !ok {
		return p, false
	}
	at := m.TransformPoint(math3d.Vec3{})
	return [3]float64{float64(at.X), float64(at.Y), float64(at.Z)}, true
}

// worn reports whether joint i of r is inside the mesh of another skin whose joint of the same name lies in the same place: r is then worn over that body, as armour or a glow is, and bends with it.
func (in *Inspector) worn(r *scenecore3.SkinRec, info scenecore6.SkinInfo, i int) bool {
	leaf := func(id string) string { return id[strings.LastIndexByte(id, '/')+1:] }
	inScene := func(r *scenecore3.SkinRec, p [3]float64) math3d.Vec3 {
		at := scenesculpt.Vec3f(p)
		if n := in.S.Built.Objects[r.Object]; n != nil && !r.Skin.WorldSpace {
			at = n.WorldTransform().TransformPoint(at)
		}
		return at
	}
	p, _ := bindPosition(r.Skin, i)
	at := inScene(r, p)
	for _, o := range scenecore5.SceneSkins(in.S.Built) {
		if o.Skin == r.Skin {
			continue
		}
		body := in.S.SkinInfo(o)
		for j := range min(len(o.Skin.Joints), len(body.Joints)) {
			if body.Joints[j].Vertices == 0 || leaf(body.Joints[j].ID) != leaf(info.Joints[i].ID) {
				continue
			}
			if q, ok := bindPosition(o.Skin, j); ok && inScene(o, q).Dist(at) <= attachedGap {
				if s := scenelod.GatherSkinSurface(o); outsideBy(q, s) <= outsideTolerance(s) {
					return true
				}
			}
		}
	}
	return false
}
