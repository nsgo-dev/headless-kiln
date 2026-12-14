package anim

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// Track each sole sample in the frame of its dominant foot or toe joint.
type loopFoot struct {
	side        string
	heldAtBlend bool
	leg         gaitLeg
	points      map[int][]math3d.Vec3
}

func (foot *loopFoot) low(g []math3d.Transform) float32 {
	low := float32(math.MaxFloat32)
	for j, pts := range foot.points {
		m := g[j].ToMat4()
		for _, pt := range pts {
			low = min(low, m.TransformPoint(pt).Y)
		}
	}
	return low
}

// Infer a common lower bound from the unedited feet at the seam and in the source blend. Do not assume that the character stands at world height zero.
func (p *rigPose) loopFeet(doc *gltf.Document, m *anim3d.BoneMap, c sampledClip, start, hips int) []loopFoot {
	if hips < 0 || start >= len(c.times)-1 {
		return nil
	}
	var feet []loopFoot
	for _, side := range []string{"Left", "Right"} {
		upper, u := p.rig.BoneIndex(m.Bones[side+"UpperLeg"])
		lower, l := p.rig.BoneIndex(m.Bones[side+"LowerLeg"])
		foot, f := p.rig.BoneIndex(m.Bones[side+"Foot"])
		if !u || !l || !f || !p.rig.IsDescendant(hips, upper) || !p.rig.IsDescendant(upper, lower) || !p.rig.IsDescendant(lower, foot) {
			continue
		}
		feet = append(feet, loopFoot{side: strings.ToLower(side), leg: gaitLeg{upper: upper, lower: lower, foot: foot}, points: make(map[int][]math3d.Vec3)})
	}
	if len(feet) == 0 {
		return nil
	}
	type binding struct {
		inv  math3d.Mat4
		foot *loopFoot
	}
	bindings := map[int]binding{}
	for j := range p.restG {
		for i := range feet {
			foot := &feet[i]
			if j == foot.leg.foot || p.rig.IsDescendant(foot.leg.foot, j) {
				if mat, ok := p.restG[j].InverseMat4(); ok {
					bindings[j] = binding{mat, foot}
				}
			}
		}
	}
	restSkin(doc, p, func(pos math3d.Vec3, j int, w float32) {
		if b, ok := bindings[j]; ok && w > .5 {
			b.foot.points[j] = append(b.foot.points[j], b.inv.TransformPoint(pos))
		}
	})
	floor := float32(math.MaxFloat32)
	first := p.globals(c.frames[0])
	for i := range feet {
		floor = min(floor, feet[i].low(first))
	}
	for k := start - 1; k < len(c.frames); k++ {
		g := p.globals(c.frames[k])
		for i := range feet {
			floor = min(floor, feet[i].low(g))
		}
	}
	if floor == math.MaxFloat32 {
		return nil
	}
	before, after := p.globals(c.frames[start-1]), p.globals(c.frames[start])
	limit := floor + .005*(after[hips].Pos.Y-floor)
	for i := range feet {
		feet[i].heldAtBlend = max(feet[i].low(before), feet[i].low(after)) <= limit
		feet[i].leg.soleY = floor
	}
	return feet
}

func (p *rigPose) clearLoopFeet(c sampledClip, start int, feet []loopFoot, hips int) {
	if len(feet) == 0 {
		return
	}
	n := len(c.times) - 1
	// Estimate swing travel relative to the velocity at the start of the next cycle. This removes constant root motion for both treadmill and travelling clips.
	a, b := p.globals(c.frames[start-1]), p.globals(c.frames[n])
	first, next := p.globals(c.frames[0]), p.globals(c.frames[1])
	swing := -1
	var stride float32
	duration := c.times[n] - c.times[start-1]
	for i, foot := range feet {
		if len(foot.points) == 0 {
			continue
		}
		j := foot.leg.foot
		relative := func(g []math3d.Transform) math3d.Vec3 { return g[j].Pos.Sub(g[hips].Pos) }
		velocity := relative(next).Sub(relative(first)).Scale(float32(duration / c.times[1]))
		d := relative(b).Sub(relative(a)).Sub(velocity)
		d.Y = 0
		if d.Len() > stride {
			stride, swing = d.Len(), i
		}
	}
	for i := range feet {
		foot := &feet[i]
		if len(foot.points) == 0 {
			continue
		}
		j := foot.leg.foot
		floor := foot.leg.soleY
		lift := make([]float32, n+1)
		path := make([]math3d.Vec3, n+1)
		var depth float32
		for k := start; k < n; k++ {
			g := p.globals(c.frames[k])
			lift[k] = floor - foot.low(g)
			path[k] = g[j].Pos
			depth = max(depth, lift[k])
		}
		if depth <= 1e-5 {
			continue
		}
		if start >= 2 && n-start >= 3 {
			path[start-2] = p.globals(c.frames[start-2])[j].Pos
			path[start-1] = a[j].Pos
			path[n] = b[j].Pos
			smoothFootPath(path[start-2:], c.times[start-2:], .05*max(0, first[hips].Pos.Y-floor))
		}
		for k := start; k < n; k++ {
			if i == swing && len(feet) == 2 && len(feet[1-i].points) > 0 && k < n-1 {
				u := float32(smoothstep(c.times[start-1], c.times[n-1], c.times[k]))
				height := min(.1*stride, .08*max(0, first[hips].Pos.Y-floor), 2*depth)
				lift[k] += height * 4 * u * (1 - u)
			}
			target := p.globals(c.frames[k])[j]
			if lift[k] > 1e-5 || path[k] != target.Pos {
				target.Pos = path[k]
				target.Pos.Y += max(0, lift[k])
				p.placeFoot(c.frames[k], foot.leg, target)
			}
		}
		// Interpolating the joint rotations can lower the sole between clear keys. Measure that arc before distributing the missing clearance to its editable endpoints.
		clear(lift)
		mid := make([]math3d.Transform, len(first))
		for k := start; k <= n; k++ {
			for j := range mid {
				mid[j] = c.frames[k-1][j].Lerp(c.frames[k][j], .5)
			}
			dy := floor - foot.low(p.globals(mid))
			if k == start || k == n {
				dy *= 2
			}
			lift[k-1] = max(lift[k-1], dy)
			lift[k] = max(lift[k], dy)
		}
		for k := start; k < n; k++ {
			if lift[k] > 1e-5 {
				target := p.globals(c.frames[k])[j]
				target.Pos.Y += lift[k]
				p.placeFoot(c.frames[k], foot.leg, target)
			}
		}
	}
}

// Redistribute the horizontal displacement with a triangular velocity pulse. Keep the two keys at each end, including the matched seam velocity, and reject changes that increase peak acceleration or deviate too far from the authored path.
func smoothFootPath(path []math3d.Vec3, times []float64, limit float32) {
	n := len(path) - 1
	step := float32(times[1] - times[0])
	velocity := func(k int) math3d.Vec3 {
		d := path[k].Sub(path[k-1])
		d.Y = 0
		return d.Scale(step / float32(times[k]-times[k-1]))
	}
	from, to := velocity(1), velocity(n)
	var peak, sum float32
	prev := from
	var residual math3d.Vec3
	for k := 2; k < n; k++ {
		v := velocity(k)
		peak = max(peak, v.Sub(prev).Len())
		prev = v
		u := float32(k-1) / float32(n-1)
		residual = residual.Add(v.Sub(from.Lerp(to, u)))
		sum += min(u, 1-u)
	}
	peak = max(peak, to.Sub(prev).Len())
	pulse := residual.Scale(1 / sum)
	if pulse.Len()+to.Sub(from).Len() >= peak*float32(n-1) {
		return
	}
	pos := path[1]
	candidate := make([]math3d.Vec3, n)
	for k := 2; k < n-1; k++ {
		u := float32(k-1) / float32(n-1)
		pos = pos.Add(from.Lerp(to, u)).Add(pulse.Scale(min(u, 1-u)))
		pos.Y = path[k].Y
		if pos.Sub(path[k]).Len() > limit {
			return
		}
		// Retain half of the authored timing to avoid concentrating the stride into the middle frame.
		candidate[k] = path[k].Lerp(pos, .5)
	}
	copy(path[2:n-1], candidate[2:n-1])
}

// anchorLoop works backwards from the fixed seam. A travelling cut can end on a different footprint than the one planted before the blend. Move that landing during the preceding swing, leaving the root track and the other leg alone.
func (p *rigPose) anchorLoop(c sampledClip, start int, feet []loopFoot, hips int, requested string) string {
	n := len(c.times) - 1
	if start >= n {
		return "hips"
	}
	end := p.globals(c.frames[n])
	var support *loopFoot
	mid := p.globals(c.frames[(start+n-1)/2])
	for i := range feet {
		f := &feet[i]
		if requested != "auto" && f.side != requested {
			continue
		}
		height := end[hips].Pos.Y - f.leg.soleY
		if height <= 0 || f.low(end)-f.leg.soleY > .015*height {
			continue
		}

		if f.low(mid)-f.leg.soleY > .02*height {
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
	j := support.leg.foot
	floor := support.leg.soleY
	height := end[hips].Pos.Y - floor
	contact := .015 * height
	landing := n
	next := end
	// Keep summation order stable for rigs with independently animated toes.
	joints := slices.Sorted(maps.Keys(support.points))
	var maxShift float32
	offsets := make([]math3d.Vec3, n+1)
	for k := n - 1; k > 0; k-- {
		g := p.globals(c.frames[k])
		threshold := floor + contact
		if low := support.low(g); low > threshold {
			// Bring touchdown forward by one key only if the blend lifted the previously planted leg early. Leave authored flight and high swings alone.
			if k < 3 || landing != start || len(feet) != 2 || low > floor+3*contact {
				break
			}
			old := &feet[0]
			if old == support {
				old = &feet[1]
			}
			if !old.heldAtBlend || old.low(next) <= threshold {
				break
			}
			threshold = low + contact
		}
		// Match the same patch of sole on both frames. The patch can change as contact rolls from heel to toe.
		var delta math3d.Vec3
		var count int
		for _, joint := range joints {
			pts := support.points[joint]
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
		return support.side
	}
	takeoff := landing - 1
	for takeoff > 0 && support.low(p.globals(c.frames[takeoff])) > floor+contact {
		takeoff--
	}
	if landing-takeoff < 3 {
		return "hips"
	}
	for k := takeoff + 1; k < landing; k++ {
		u := smoothstep(c.times[takeoff], c.times[landing-1], c.times[k])
		offsets[k] = offsets[landing].Scale(float32(u))
	}
	adjusted := make([][]math3d.Transform, 0, n-takeoff-1)
	for k := takeoff + 1; k < n; k++ {
		pose := slices.Clone(c.frames[k])
		g := p.globals(pose)
		target := g[j]
		target.Pos = target.Pos.Add(offsets[k])
		// Leave a small clearance for rotation interpolation while keeping the planted sole close to the floor.
		if k >= landing {
			target.Pos.Y += min(0, floor+.001*height-support.low(g))
		}
		p.placeFoot(pose, support.leg, target)
		if p.globals(pose)[j].Pos.Sub(target.Pos).Len() > .002*height {
			return "hips"
		}
		adjusted = append(adjusted, pose)
	}
	copy(c.frames[takeoff+1:n], adjusted)
	return support.side
}
