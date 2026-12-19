package animclipedit

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Infer a common lower bound from the unedited feet at the seam and in the source blend. Do not assume that the character stands at world height zero.
func (p *RigPose) loopFeet(doc *gltf.Document, m *anim3d.BoneMap, c animcore.SampledClip, start, hips int) []animcore.LoopFoot {
	if hips < 0 || start >= len(c.Times)-1 {
		return nil
	}
	var feet []animcore.LoopFoot
	for _, side := range []string{"Left", "Right"} {
		upper, u := p.Rig.BoneIndex(m.Bones[side+"UpperLeg"])
		lower, l := p.Rig.BoneIndex(m.Bones[side+"LowerLeg"])
		foot, f := p.Rig.BoneIndex(m.Bones[side+"Foot"])
		if !u || !l || !f || !p.Rig.IsDescendant(hips, upper) || !p.Rig.IsDescendant(upper, lower) || !p.Rig.IsDescendant(lower, foot) {
			continue
		}
		feet = append(feet, animcore.LoopFoot{Side: strings.ToLower(side), Leg: animcore.GaitLeg{Upper: upper, Lower: lower, Foot: foot}, Points: make(map[int][]math3d.Vec3)})
	}
	if len(feet) == 0 {
		return nil
	}
	type binding struct {
		inv  math3d.Mat4
		foot *animcore.LoopFoot
	}
	bindings := map[int]binding{}
	for j := range p.RestG {
		for i := range feet {
			foot := &feet[i]
			if j == foot.Leg.Foot || p.Rig.IsDescendant(foot.Leg.Foot, j) {
				if mat, ok := p.RestG[j].InverseMat4(); ok {
					bindings[j] = binding{mat, foot}
				}
			}
		}
	}
	RestSkin(doc, p, func(pos math3d.Vec3, j int, w float32) {
		if b, ok := bindings[j]; ok && w > .5 {
			b.foot.Points[j] = append(b.foot.Points[j], b.inv.TransformPoint(pos))
		}
	})
	floor := float32(math.MaxFloat32)
	first := p.Globals(c.Frames[0])
	for i := range feet {
		floor = min(floor, feet[i].Low(first))
	}
	for k := start - 1; k < len(c.Frames); k++ {
		g := p.Globals(c.Frames[k])
		for i := range feet {
			floor = min(floor, feet[i].Low(g))
		}
	}
	if floor == math.MaxFloat32 {
		return nil
	}
	before, after := p.Globals(c.Frames[start-1]), p.Globals(c.Frames[start])
	limit := floor + .005*(after[hips].Pos.Y-floor)
	for i := range feet {
		feet[i].HeldAtBlend = max(feet[i].Low(before), feet[i].Low(after)) <= limit
		feet[i].Leg.SoleY = floor
	}
	return feet
}

func (p *RigPose) clearLoopFeet(c animcore.SampledClip, start int, feet []animcore.LoopFoot, hips int) {
	if len(feet) == 0 {
		return
	}
	n := len(c.Times) - 1
	// Estimate swing travel relative to the velocity at the start of the next cycle. This removes constant root motion for both treadmill and travelling clips.
	a, b := p.Globals(c.Frames[start-1]), p.Globals(c.Frames[n])
	first, next := p.Globals(c.Frames[0]), p.Globals(c.Frames[1])
	swing := -1
	var stride float32
	duration := c.Times[n] - c.Times[start-1]
	for i, foot := range feet {
		if len(foot.Points) == 0 {
			continue
		}
		j := foot.Leg.Foot
		relative := func(g []math3d.Transform) math3d.Vec3 { return g[j].Pos.Sub(g[hips].Pos) }
		velocity := relative(next).Sub(relative(first)).Scale(float32(duration / c.Times[1]))
		d := relative(b).Sub(relative(a)).Sub(velocity)
		d.Y = 0
		if d.Len() > stride {
			stride, swing = d.Len(), i
		}
	}
	for i := range feet {
		foot := &feet[i]
		if len(foot.Points) == 0 {
			continue
		}
		j := foot.Leg.Foot
		floor := foot.Leg.SoleY
		lift := make([]float32, n+1)
		path := make([]math3d.Vec3, n+1)
		var depth float32
		for k := start; k < n; k++ {
			g := p.Globals(c.Frames[k])
			lift[k] = floor - foot.Low(g)
			path[k] = g[j].Pos
			depth = max(depth, lift[k])
		}
		if depth <= 1e-5 {
			continue
		}
		if start >= 2 && n-start >= 3 {
			path[start-2] = p.Globals(c.Frames[start-2])[j].Pos
			path[start-1] = a[j].Pos
			path[n] = b[j].Pos
			animcore.SmoothFootPath(path[start-2:], c.Times[start-2:], .05*max(0, first[hips].Pos.Y-floor))
		}
		for k := start; k < n; k++ {
			if i == swing && len(feet) == 2 && len(feet[1-i].Points) > 0 && k < n-1 {
				u := float32(animcore.Smoothstep(c.Times[start-1], c.Times[n-1], c.Times[k]))
				height := min(.1*stride, .08*max(0, first[hips].Pos.Y-floor), 2*depth)
				lift[k] += height * 4 * u * (1 - u)
			}
			target := p.Globals(c.Frames[k])[j]
			if lift[k] > 1e-5 || path[k] != target.Pos {
				target.Pos = path[k]
				target.Pos.Y += max(0, lift[k])
				p.placeFoot(c.Frames[k], foot.Leg, target)
			}
		}
		// Interpolating the joint rotations can lower the sole between clear keys. Measure that arc before distributing the missing clearance to its editable endpoints.
		clear(lift)
		mid := make([]math3d.Transform, len(first))
		for k := start; k <= n; k++ {
			for j := range mid {
				mid[j] = c.Frames[k-1][j].Lerp(c.Frames[k][j], .5)
			}
			dy := floor - foot.Low(p.Globals(mid))
			if k == start || k == n {
				dy *= 2
			}
			lift[k-1] = max(lift[k-1], dy)
			lift[k] = max(lift[k], dy)
		}
		for k := start; k < n; k++ {
			if lift[k] > 1e-5 {
				target := p.Globals(c.Frames[k])[j]
				target.Pos.Y += lift[k]
				p.placeFoot(c.Frames[k], foot.Leg, target)
			}
		}
	}
}

// anchorLoop works backwards from the fixed seam. A travelling cut can end on a different footprint than the one planted before the blend. Move that landing during the preceding swing, leaving the root track and the other leg alone.
func (p *RigPose) anchorLoop(c animcore.SampledClip, start int, feet []animcore.LoopFoot, hips int, requested string) string {
	n := len(c.Times) - 1
	if start >= n {
		return "hips"
	}
	end := p.Globals(c.Frames[n])
	var support *animcore.LoopFoot
	mid := p.Globals(c.Frames[(start+n-1)/2])
	for i := range feet {
		f := &feet[i]
		if requested != "auto" && f.Side != requested {
			continue
		}
		height := end[hips].Pos.Y - f.Leg.SoleY
		if height <= 0 || f.Low(end)-f.Leg.SoleY > .015*height {
			continue
		}

		if f.Low(mid)-f.Leg.SoleY > .02*height {
			continue
		}
		if support != nil {
			return "hips"
		}
		support = f
	}
	if support == nil {
		return "hips"
	}
	j := support.Leg.Foot
	floor := support.Leg.SoleY
	height := end[hips].Pos.Y - floor
	contact := .015 * height
	landing := n
	next := end
	// Keep summation order stable for rigs with independently animated toes.
	joints := slices.Sorted(maps.Keys(support.Points))
	var maxShift float32
	offsets := make([]math3d.Vec3, n+1)
	for k := n - 1; k > 0; k-- {
		g := p.Globals(c.Frames[k])
		threshold := floor + contact
		if low := support.Low(g); low > threshold {
			// Bring touchdown forward by one key only if the blend lifted the previously planted leg early. Leave authored flight and high swings alone.
			if k < 3 || landing != start || len(feet) != 2 || low > floor+3*contact {
				break
			}
			old := &feet[0]
			if old == support {
				old = &feet[1]
			}
			if !old.HeldAtBlend || old.Low(next) <= threshold {
				break
			}
			threshold = low + contact
		}
		// Match the same patch of sole on both frames. The patch can change as contact rolls from heel to toe.
		var delta math3d.Vec3
		var count int
		for _, joint := range joints {
			pts := support.Points[joint]
			a, b := g[joint].ToMat4(), next[joint].ToMat4()
			for _, pt := range pts {
				x, y := a.TransformPoint(pt), b.TransformPoint(pt)
				if x.Y <= threshold && y.Y <= floor+contact {
					delta = delta.Add(y.Sub(x))
					count++
				}
			}
		}
		if count == 0 {
			return "hips"
		}
		landing = k
		delta.Y = 0
		offsets[k] = offsets[k+1].Add(delta.Scale(1 / float32(count)))
		maxShift = max(maxShift, offsets[k].Len())
		next = g
	}
	if landing > start || landing < 3 {
		return "hips"
	}
	// Preserve already planted cycles instead of re-solving for sub-contact noise.
	if maxShift < .01*height {
		if requested == "auto" {
			return "hips"
		}
		return support.Side
	}
	takeoff := landing - 1
	for takeoff > 0 && support.Low(p.Globals(c.Frames[takeoff])) > floor+contact {
		takeoff--
	}
	if landing-takeoff < 3 {
		return "hips"
	}
	for k := takeoff + 1; k < landing; k++ {
		u := animcore.Smoothstep(c.Times[takeoff], c.Times[landing-1], c.Times[k])
		offsets[k] = offsets[landing].Scale(float32(u))
	}
	adjusted := make([][]math3d.Transform, 0, n-takeoff-1)
	for k := takeoff + 1; k < n; k++ {
		pose := slices.Clone(c.Frames[k])
		g := p.Globals(pose)
		target := g[j]
		target.Pos = target.Pos.Add(offsets[k])
		// Leave a small clearance for rotation interpolation while keeping the planted sole close to the floor.
		if k >= landing {
			target.Pos.Y += min(0, floor+.001*height-support.Low(g))
		}
		p.placeFoot(pose, support.Leg, target)
		if p.Globals(pose)[j].Pos.Sub(target.Pos).Len() > .002*height {
			return "hips"
		}
		adjusted = append(adjusted, pose)
	}
	copy(c.Frames[takeoff+1:n], adjusted)
	return support.Side
}
