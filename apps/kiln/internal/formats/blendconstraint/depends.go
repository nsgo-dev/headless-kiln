package blendconstraint

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"

// Depends returns the objects constraint c reads, each with the bone of it when it reads one: its targets, the object of a custom space it uses, an IK constraint's pole target, the camera and depth object of a tracking constraint, and what the modifiers that move its target curve's control points read for one that follows the curve's path.
func (s *Stacks) Depends(c *Constraint) []Target {
	var out []Target
	add := func(o *blend.Object, bone string) {
		if o != nil {
			out = append(out, Target{Object: o, Bone: bone, Weight: 1})
		}
	}
	for _, t := range c.Targets {
		add(t.Object, t.Bone)
	}
	if c.OwnSpace == spaceCustom || c.TarSpace == spaceCustom {
		add(c.Custom, c.CustomBone)
	}
	if c.followsPath() {
		out = append(out, s.PathReads(c.Targets[0].Object)...)
	}
	switch c.Kind {
	case "ik":
		add(s.object(c.Data.Deref("poletar")), c.Data.String("polesubtarget"))
	case "follow_track", "object_solver":
		cam := s.object(c.Data.Deref("camera"))
		if cam == nil {
			cam = s.sc.Camera
		}
		add(cam, "")
		if c.Kind == "follow_track" {
			add(s.object(c.Data.Deref("depth_ob")), "")
		}
	}
	return out
}

// Turns returns the bones that c, a constraint on bone b, poses: b, and for an IK or Spline IK constraint the parents of b in its chain.
func (c *Constraint) Turns(b *blend.Bone) []*blend.Bone {
	switch c.Kind {
	case "ik":
		return append(ikChain(b, c), b)
	case "spline_ik":
		var out []*blend.Bone
		for p, n := b, c.Data.Int("chainlen"); p != nil && n > 0; p, n = p.Parent, n-1 {
			out = append(out, p)
		}
		return append(out, b)
	}
	return []*blend.Bone{b}
}

// InWorld reports whether c reads its owner in World Space, so that what it does depends on where the owner's parents are even when it reads no object.
func (c *Constraint) InWorld() bool { return c.OwnSpace == spaceWorld }
