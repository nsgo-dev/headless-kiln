package animconstraints

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacequery"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// This file holds the constraints of Blender's set beyond the original eight, following source/blender/blenkernel/intern/constraint.cc. Each computes the owner's wanted local transform and blends it in with the influence; world is the rig's model space, as for the original eight.

// Mix modes of copy_transforms and transformation.
const (
	constraintMixReplace  = "replace"
	constraintMixBefore   = "before"
	constraintMixAfter    = "after"
	constraintMixAdd      = "add"
	constraintMixMultiply = "multiply"
)

// Channels transformation maps between.
const (
	transformChannelLocation = "location"
	transformChannelRotation = "rotation"
	transformChannelScale    = "scale"
)

// pathSamplesPerSegment is how finely follow_path and clamp_to measure a path's length, so that a fraction of the path is a fraction of its length as in Blender.
const pathSamplesPerSegment = 32

func isBlenderConstraint(typ string) bool {
	switch typ {
	case ConstraintCopyTransforms, ConstraintLimitLocation, ConstraintLimitScale, ConstraintLimitDistance, ConstraintMaintainVolume, ConstraintLockedTrack, ConstraintStretchTo, ConstraintChildOf, ConstraintTransformation, ConstraintFollowPath, ConstraintClampTo, ConstraintPivot, ConstraintShrinkwrap:
		return true
	}
	return false
}

// blenderConstraint is the resolved state of one constraint beyond the original eight.
type blenderConstraint struct {
	mix  string
	mode string

	// limit_location, limit_scale
	lo, hi [3]float64
	axes   [3]bool

	// limit_distance, shrinkwrap
	distance float64

	// maintain_volume
	freeAxis int
	volume   float64

	// locked_track, stretch_to, follow_path, shrinkwrap
	aim, up, lock, worldUp math3d.Vec3

	// stretch_to
	restLength                float64
	bulge, bulgeMin, bulgeMax float64
	useBulgeMin, useBulgeMax  bool
	bulgeSmooth               float64

	// child_of
	setInverse                     bool
	inverseFrame                   int
	inverse                        math3d.Mat4
	childLoc, childRot, childScale [3]bool

	// transformation
	mapFrom, mapTo                 string
	fromMin, fromMax, toMin, toMax [3]float64
	fromAxes                       [3]int
	extrapolate                    bool

	// follow_path, clamp_to
	path        [][3]float64
	pathNodes   []int
	closed      bool
	offset      float64
	animate     bool
	follow      bool
	useOffset   bool
	mainAxis    int // -1 for auto
	pivotOffset math3d.Vec3
	rotRange    int // 0 always, ±(axis+1) for the positive or negative range

	// shrinkwrap
	surface      *scenesurfacequery.SurfaceQuery
	verts        [][3]float64
	projectAxis  math3d.Vec3
	projectLocal bool
	projectBoth  bool
	projectLimit float64
	alignNormal  bool
}

func lowerTrim(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// parseBlenderConstraintRule fills c from the colon-separated parts of an inline rule of a constraint beyond the original eight.
func parseBlenderConstraintRule(rule string, parts []string, c *BoneConstraint) error {
	arg := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	influence := func(i int) error {
		if arg(i) == "" {
			return nil
		}
		inf, err := parseFiniteFloat("influence", arg(i))
		if err != nil {
			return err
		}
		c.Influence = &inf
		return nil
	}
	targetOrPos := func(s string) {
		if pos, ok := parseVec3CSV(s); ok {
			c.TargetPos = &pos
		} else {
			c.Target = s
		}
	}
	number := func(name string, i int, dst *float64) error {
		if arg(i) == "" {
			return nil
		}
		v, err := parseFiniteFloat(name, arg(i))
		if err != nil {
			return err
		}
		*dst = v
		return nil
	}
	want := func(lo, hi int, form string) error {
		if len(parts) < lo || len(parts) > hi {
			return fmt.Errorf("%s rule %q: want %s", c.Type, rule, form)
		}
		return nil
	}

	switch c.Type {
	case ConstraintCopyTransforms:
		if err := want(3, 6, "copy_transforms:bone:target[:influence[:mix[:space]]]"); err != nil {
			return err
		}
		c.Target = arg(2)
		c.Mix, c.Space = strings.ToLower(arg(4)), strings.ToLower(arg(5))
		return influence(3)

	case ConstraintLimitLocation, ConstraintLimitScale:
		if err := want(3, 5, c.Type+":bone:minX,maxX,minY,maxY,minZ,maxZ[:influence[:space]]"); err != nil {
			return err
		}
		lo, hi, err := parseOpenBounds(arg(2))
		if err != nil {
			return fmt.Errorf("%s rule %q: %w", c.Type, rule, err)
		}
		c.Min, c.Max = &lo, &hi
		c.Space = strings.ToLower(arg(4))
		return influence(3)

	case ConstraintLimitDistance:
		if err := want(3, 6, "limit_distance:bone:target|x,y,z[:distance[:mode[:influence]]]"); err != nil {
			return err
		}
		targetOrPos(arg(2))
		c.Mode = strings.ToLower(arg(4))
		if err := number("distance", 3, &c.Distance); err != nil {
			return err
		}
		return influence(5)

	case ConstraintMaintainVolume:
		if err := want(2, 6, "maintain_volume:bone[:mode[:freeAxis[:volume[:influence]]]]"); err != nil {
			return err
		}
		c.Mode, c.FreeAxis = strings.ToLower(arg(2)), strings.ToLower(arg(3))
		if arg(4) != "" {
			v, err := parseFiniteFloat("volume", arg(4))
			if err != nil {
				return err
			}
			c.Volume = &v
		}
		return influence(5)

	case ConstraintLockedTrack:
		if err := want(3, 6, "locked_track:bone:target|x,y,z[:aimAxis[:lockAxis[:influence]]]"); err != nil {
			return err
		}
		targetOrPos(arg(2))
		c.AimAxis, c.LockAxis = strings.ToLower(arg(3)), strings.ToLower(arg(4))
		return influence(5)

	case ConstraintStretchTo:
		if err := want(3, 7, "stretch_to:bone:target|x,y,z[:restLength[:volume[:bulge[:influence]]]]"); err != nil {
			return err
		}
		targetOrPos(arg(2))
		if err := number("restLength", 3, &c.RestLength); err != nil {
			return err
		}
		c.Mode = strings.ToLower(arg(4))
		if arg(5) != "" {
			v, err := parseFiniteFloat("bulge", arg(5))
			if err != nil {
				return err
			}
			c.Bulge = &v
		}
		return influence(6)

	case ConstraintChildOf:
		if err := want(3, 8, "child_of:bone:target[:influence[:inverseFrame[:useLocation[:useRotation[:useScale]]]]]"); err != nil {
			return err
		}
		c.Target = arg(2)
		if arg(4) != "" {
			f, err := strconv.Atoi(arg(4))
			if err != nil {
				return fmt.Errorf("child_of rule %q: invalid inverseFrame %q", rule, arg(4))
			}
			c.SetInverse, c.InverseFrame = true, f
		}
		c.UseLocation, c.UseRotation, c.UseScale = strings.ToLower(arg(5)), strings.ToLower(arg(6)), strings.ToLower(arg(7))
		return influence(3)

	case ConstraintTransformation:
		if err := want(7, 10, "transformation:bone:target:from:minX,maxX,minY,maxY,minZ,maxZ:to:minX,maxX,minY,maxY,minZ,maxZ[:influence[:mix[:extrapolate]]]"); err != nil {
			return err
		}
		c.Target = arg(2)
		c.MapFrom, c.MapTo = strings.ToLower(arg(3)), strings.ToLower(arg(5))
		for _, r := range []struct {
			i      int
			lo, hi **[3]float64
		}{{4, &c.FromMin, &c.FromMax}, {6, &c.ToMin, &c.ToMax}} {
			lo, hi, err := parseOpenBounds(arg(r.i))
			if err != nil {
				return fmt.Errorf("transformation rule %q: %w", rule, err)
			}
			for a := range 3 {
				if math.IsInf(lo[a], 0) || math.IsInf(hi[a], 0) {
					return fmt.Errorf("transformation rule %q: every range bound is required", rule)
				}
			}
			*r.lo, *r.hi = &lo, &hi
		}
		c.Mix = strings.ToLower(arg(8))
		switch strings.ToLower(arg(9)) {
		case "":
		case "extrapolate", "true", "1":
			c.Extrapolate = true
		case "false", "0":
		default:
			return fmt.Errorf("transformation rule %q: invalid extrapolate flag %q", rule, arg(9))
		}
		return influence(7)

	case ConstraintFollowPath:
		if err := want(3, 6, "follow_path:bone:x,y,z;x,y,z;...|node,node,...[:offset|animate[:forwardAxis[:influence]]]"); err != nil {
			return err
		}
		if err := parseRulePath(arg(2), c); err != nil {
			return fmt.Errorf("follow_path rule %q: %w", rule, err)
		}
		if strings.EqualFold(arg(3), "animate") {
			c.AnimatePath = true
		} else if err := number("offset", 3, &c.PathOffset); err != nil {
			return err
		}
		if arg(4) != "" {
			c.AimAxis, c.FollowCurve = strings.ToLower(arg(4)), true
		}
		return influence(5)

	case ConstraintClampTo:
		if err := want(3, 5, "clamp_to:bone:x,y,z;x,y,z;...|node,node,...[:mainAxis[:influence]]"); err != nil {
			return err
		}
		if err := parseRulePath(arg(2), c); err != nil {
			return fmt.Errorf("clamp_to rule %q: %w", rule, err)
		}
		c.MainAxis = strings.ToLower(arg(3))
		return influence(4)

	case ConstraintPivot:
		if err := want(2, 6, "pivot:bone[:target|x,y,z[:offset x,y,z[:rotationRange[:influence]]]]"); err != nil {
			return err
		}
		if arg(2) != "" {
			targetOrPos(arg(2))
		}
		if arg(3) != "" {
			off, ok := parseVec3CSV(arg(3))
			if !ok {
				return fmt.Errorf("pivot rule %q: invalid offset %q (want x,y,z)", rule, arg(3))
			}
			c.PivotOffset = &off
		}
		c.RotationRange = strings.ToLower(arg(4))
		return influence(5)

	case ConstraintShrinkwrap:
		if err := want(3, 6, "shrinkwrap:bone:meshNode[:mode[:distance[:influence]]]"); err != nil {
			return err
		}
		c.Target, c.Mode = arg(2), strings.ToLower(arg(3))
		if err := number("distance", 4, &c.Distance); err != nil {
			return err
		}
		return influence(5)
	}
	return fmt.Errorf("unknown constraint type %q (want %s)", c.Type, constraintTypeList)
}

// parseOpenBounds parses minX,maxX,minY,maxY,minZ,maxZ where an empty entry leaves that side free.
func parseOpenBounds(s string) (lo, hi [3]float64, err error) {
	parts := strings.Split(s, ",")
	if len(parts) != 6 {
		return lo, hi, fmt.Errorf("bounds %q: want minX,maxX,minY,maxY,minZ,maxZ", s)
	}
	for i, p := range parts {
		v := math.Inf(1)
		if i%2 == 0 {
			v = math.Inf(-1)
		}
		if p = strings.TrimSpace(p); p != "" {
			if v, err = parseFiniteFloat("bound", p); err != nil {
				return lo, hi, err
			}
		}
		if i%2 == 0 {
			lo[i/2] = v
		} else {
			hi[i/2] = v
		}
	}
	return lo, hi, nil
}

// parseRulePath reads a rule's path as semicolon-separated points or as comma-separated node names.
func parseRulePath(s string, c *BoneConstraint) error {
	if strings.Contains(s, ";") {
		pts, err := animbvh.ParsePoints(s)
		if err != nil {
			return err
		}
		c.Path = pts
		return nil
	}
	for n := range strings.SplitSeq(s, ",") {
		if n = strings.TrimSpace(n); n != "" {
			c.PathNodes = append(c.PathNodes, n)
		}
	}
	if len(c.PathNodes) < 2 {
		return fmt.Errorf("path %q: want x,y,z;x,y,z;... points or at least two node names", s)
	}
	return nil
}

// resolveBlenderConstraint validates a constraint beyond the original eight and binds it to rig joints; resolveTargetOrPos and resolveSpace are resolveConstraint's own helpers writing into rc.
func resolveBlenderConstraint(rp *animclipedit.RigPose, bm *anim3d.BoneMap, doc *gltf.Document, c BoneConstraint, rc *resolvedConstraint, resolveTargetOrPos, resolveSpace func() error) (*blenderConstraint, error) {
	b := &blenderConstraint{inverse: math3d.Mat4Identity(), mainAxis: -1}
	targetBone := func() error {
		if c.TargetPos != nil {
			return fmt.Errorf("%s needs a target bone, not targetPos", rc.typ)
		}
		return resolveTargetOrPos()
	}
	signedAxis := func(name, s, def string) (math3d.Vec3, error) {
		if s = lowerTrim(s); s == "" {
			s = def
		}
		v, ok := parseSignedAxis(s)
		if !ok {
			return v, fmt.Errorf("invalid %s %q (want +x, -x, +y, -y, +z or -z)", name, s)
		}
		return v, nil
	}
	mode := func(def string, allowed ...string) error {
		b.mode = lowerTrim(c.Mode)
		if b.mode == "" {
			b.mode = def
		}
		if !slices.Contains(allowed, b.mode) {
			return fmt.Errorf("%s mode must be one of %s, got %q", rc.typ, strings.Join(allowed, ", "), c.Mode)
		}
		return nil
	}
	finite := func(name string, v float64) error {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s must be finite", name)
		}
		return nil
	}

	switch rc.typ {
	case ConstraintCopyTransforms:
		if err := targetBone(); err != nil {
			return nil, err
		}
		if err := resolveSpace(); err != nil {
			return nil, err
		}
		b.mix = lowerTrim(c.Mix)
		if b.mix == "" {
			b.mix = constraintMixReplace
		}
		if b.mix != constraintMixReplace && b.mix != constraintMixBefore && b.mix != constraintMixAfter {
			return nil, fmt.Errorf("copy_transforms mix must be replace, before or after, got %q", c.Mix)
		}

	case ConstraintLimitLocation, ConstraintLimitScale:
		if c.Min == nil && c.Max == nil {
			return nil, fmt.Errorf("%s requires min and/or max bounds", rc.typ)
		}
		if err := resolveSpace(); err != nil {
			return nil, err
		}
		x, y, z, err := parseAxesMask(c.Axes)
		if err != nil {
			return nil, err
		}
		b.axes = [3]bool{x, y, z}
		b.lo = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		b.hi = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		if c.Min != nil {
			b.lo = *c.Min
		}
		if c.Max != nil {
			b.hi = *c.Max
		}
		for a := range 3 {
			if math.IsNaN(b.lo[a]) || math.IsNaN(b.hi[a]) || math.IsInf(b.lo[a], 1) || math.IsInf(b.hi[a], -1) {
				return nil, fmt.Errorf("%s bounds must be numbers, with only -inf as a min and +inf as a max", rc.typ)
			}
			if b.lo[a] > b.hi[a] {
				return nil, fmt.Errorf("%s min (%g) > max (%g) on axis %d", rc.typ, b.lo[a], b.hi[a], a)
			}
		}

	case ConstraintLimitDistance:
		if err := resolveTargetOrPos(); err != nil {
			return nil, err
		}
		if err := mode("inside", "inside", "outside", "surface"); err != nil {
			return nil, err
		}
		if err := finite("distance", c.Distance); err != nil {
			return nil, err
		}
		if c.Distance < 0 {
			return nil, errors.New("limit_distance distance must not be negative")
		}
		b.distance = c.Distance
		if b.distance == 0 {
			b.distance = float64(restTargetPos(rp, *rc).Sub(rp.RestG[rc.bone].Pos).Len())
			if b.distance < 1e-9 {
				return nil, errors.New("limit_distance needs a distance: the bone rests on its target")
			}
		}

	case ConstraintMaintainVolume:
		if err := resolveSpace(); err != nil {
			return nil, err
		}
		if err := mode("strict", "strict", "uniform", "single_axis"); err != nil {
			return nil, err
		}
		free := lowerTrim(c.FreeAxis)
		if free == "" {
			free = "y"
		}
		idx := strings.Index("xyz", strings.TrimPrefix(free, "+"))
		if idx < 0 || len(strings.TrimPrefix(free, "+")) != 1 {
			return nil, fmt.Errorf("maintain_volume freeAxis must be x, y or z, got %q", c.FreeAxis)
		}
		b.freeAxis = idx
		b.volume = 1
		if c.Volume != nil {
			b.volume = *c.Volume
		}
		if err := finite("volume", b.volume); err != nil || b.volume <= 0 {
			return nil, errors.New("maintain_volume volume must be a positive number")
		}

	case ConstraintLockedTrack:
		if err := resolveTargetOrPos(); err != nil {
			return nil, err
		}
		var err error
		if b.aim, err = signedAxis("aimAxis", c.AimAxis, "+y"); err != nil {
			return nil, err
		}
		def := "+z"
		if math.Abs(float64(b.aim.Z)) > 0.5 {
			def = "+x"
		}
		if b.lock, err = signedAxis("lockAxis", c.LockAxis, def); err != nil {
			return nil, err
		}
		if math.Abs(float64(b.aim.Dot(b.lock))) > 0.5 {
			return nil, errors.New("locked_track aimAxis and lockAxis must differ")
		}

	case ConstraintStretchTo:
		if err := resolveTargetOrPos(); err != nil {
			return nil, err
		}
		var err error
		if b.aim, err = signedAxis("aimAxis", c.AimAxis, "+y"); err != nil {
			return nil, err
		}
		if err := mode("xz", "xz", "x", "y", "z", "none"); err != nil {
			return nil, err
		}
		if b.mode != "xz" && b.mode != "none" && axisIndex(b.aim) == strings.Index("xyz", b.mode) {
			return nil, fmt.Errorf("stretch_to volume %q is the stretch axis; pick another or xz", b.mode)
		}
		if err := finite("restLength", c.RestLength); err != nil || c.RestLength < 0 {
			return nil, errors.New("stretch_to restLength must be a non-negative number")
		}
		b.restLength = c.RestLength
		if b.restLength == 0 {
			rs := float64(absAxis(rp.RestG[rc.bone].Scale, axisIndex(b.aim)))
			d := float64(restTargetPos(rp, *rc).Sub(rp.RestG[rc.bone].Pos).Len())
			if rs < 1e-9 || d < 1e-9 {
				return nil, errors.New("stretch_to needs a restLength: the bone rests on its target")
			}
			b.restLength = d / rs
		}
		b.bulge = 1
		if c.Bulge != nil {
			b.bulge = *c.Bulge
		}
		if err := finite("bulge", b.bulge); err != nil || b.bulge <= 0 {
			return nil, errors.New("stretch_to bulge must be a positive number")
		}
		if c.BulgeMin != nil {
			if err := finite("bulgeMin", *c.BulgeMin); err != nil {
				return nil, err
			}
			b.useBulgeMin, b.bulgeMin = true, min(1, max(0, *c.BulgeMin))
		}
		if c.BulgeMax != nil {
			if err := finite("bulgeMax", *c.BulgeMax); err != nil {
				return nil, err
			}
			b.useBulgeMax, b.bulgeMax = true, max(1, *c.BulgeMax)
		}
		if err := finite("bulgeSmooth", c.BulgeSmooth); err != nil || c.BulgeSmooth < 0 || c.BulgeSmooth > 1 {
			return nil, errors.New("stretch_to bulgeSmooth must be in [0, 1]")
		}
		b.bulgeSmooth = c.BulgeSmooth

	case ConstraintChildOf:
		if err := targetBone(); err != nil {
			return nil, err
		}
		for _, m := range []struct {
			name, s string
			dst     *[3]bool
		}{{"useLocation", c.UseLocation, &b.childLoc}, {"useRotation", c.UseRotation, &b.childRot}, {"useScale", c.UseScale, &b.childScale}} {
			if lowerTrim(m.s) == "none" {
				continue
			}
			x, y, z, err := parseAxesMask(m.s)
			if err != nil {
				return nil, fmt.Errorf("child_of %s: %w", m.name, err)
			}
			*m.dst = [3]bool{x, y, z}
		}
		if c.InverseFrame < 0 {
			return nil, errors.New("child_of inverseFrame must not be negative")
		}
		b.setInverse, b.inverseFrame = c.SetInverse, c.InverseFrame

	case ConstraintTransformation:
		if err := targetBone(); err != nil {
			return nil, err
		}
		if err := resolveSpace(); err != nil {
			return nil, err
		}
		channel := func(name, s string) (string, error) {
			switch s = lowerTrim(s); s {
			case "":
				return transformChannelLocation, nil
			case transformChannelLocation, transformChannelRotation, transformChannelScale:
				return s, nil
			}
			return "", fmt.Errorf("transformation %s must be location, rotation or scale, got %q", name, s)
		}
		var err error
		if b.mapFrom, err = channel("mapFrom", c.MapFrom); err != nil {
			return nil, err
		}
		if b.mapTo, err = channel("mapTo", c.MapTo); err != nil {
			return nil, err
		}
		rng := func(name string, v *[3]float64, channel string) ([3]float64, error) {
			out := [3]float64{}
			if channel == transformChannelScale {
				out = [3]float64{1, 1, 1}
			}
			if v != nil {
				out = *v
			}
			for _, x := range out {
				if err := finite(name, x); err != nil {
					return out, err
				}
			}
			return out, nil
		}
		for _, r := range []struct {
			name    string
			v       *[3]float64
			channel string
			dst     *[3]float64
		}{{"fromMin", c.FromMin, b.mapFrom, &b.fromMin}, {"fromMax", c.FromMax, b.mapFrom, &b.fromMax}, {"toMin", c.ToMin, b.mapTo, &b.toMin}, {"toMax", c.ToMax, b.mapTo, &b.toMax}} {
			if *r.dst, err = rng(r.name, r.v, r.channel); err != nil {
				return nil, err
			}
		}
		axes := lowerTrim(c.FromAxes)
		if axes == "" {
			axes = "xyz"
		}
		if len(axes) != 3 {
			return nil, fmt.Errorf("transformation fromAxes must name three axes like xyz or zxy, got %q", c.FromAxes)
		}
		for i, r := range axes {
			idx := strings.IndexRune("xyz", r)
			if idx < 0 {
				return nil, fmt.Errorf("transformation fromAxes must name three axes like xyz or zxy, got %q", c.FromAxes)
			}
			b.fromAxes[i] = idx
		}
		b.extrapolate = c.Extrapolate
		b.mix = lowerTrim(c.Mix)
		if b.mix == "" {
			b.mix = constraintMixReplace
		}
		allowed := map[string][]string{
			transformChannelLocation: {constraintMixReplace, constraintMixAdd},
			transformChannelRotation: {constraintMixReplace, constraintMixAdd, constraintMixBefore, constraintMixAfter},
			transformChannelScale:    {constraintMixReplace, constraintMixMultiply},
		}[b.mapTo]
		if !slices.Contains(allowed, b.mix) {
			return nil, fmt.Errorf("transformation mix for %s must be one of %s, got %q", b.mapTo, strings.Join(allowed, ", "), c.Mix)
		}

	case ConstraintFollowPath, ConstraintClampTo:
		if err := resolvePath(rp, bm, c, b); err != nil {
			return nil, err
		}
		if rc.typ == ConstraintClampTo {
			switch ax := lowerTrim(c.MainAxis); ax {
			case "", "auto":
			case "x", "y", "z":
				b.mainAxis = strings.Index("xyz", ax)
			default:
				return nil, fmt.Errorf("clamp_to mainAxis must be auto, x, y or z, got %q", c.MainAxis)
			}
			break
		}
		if err := finite("offset", c.PathOffset); err != nil {
			return nil, err
		}
		b.offset, b.animate, b.follow, b.useOffset = c.PathOffset, c.AnimatePath, c.FollowCurve, c.UseOffset
		var err error
		if b.aim, err = signedAxis("aimAxis", c.AimAxis, "+y"); err != nil {
			return nil, err
		}
		def := "+y"
		if math.Abs(float64(b.aim.Y)) > 0.5 {
			def = "+z"
		}
		if b.up, err = signedAxis("upAxis", c.UpAxis, def); err != nil {
			return nil, err
		}
		if math.Abs(float64(b.aim.Dot(b.up))) > 0.5 {
			return nil, errors.New("follow_path aimAxis and upAxis must differ")
		}
		b.worldUp = math3d.Vec3{Y: 1}
		if c.WorldUp != nil {
			wu, err := vec3FromArray(*c.WorldUp, "worldUp")
			if err != nil {
				return nil, err
			}
			if wu.LenSq() < 1e-12 {
				return nil, errors.New("worldUp must be non-zero")
			}
			b.worldUp = wu.Norm()
		}

	case ConstraintPivot:
		if c.Target != "" || c.TargetPos != nil {
			if err := resolveTargetOrPos(); err != nil {
				return nil, err
			}
		}
		if c.PivotOffset != nil {
			v, err := vec3FromArray(*c.PivotOffset, "pivotOffset")
			if err != nil {
				return nil, err
			}
			b.pivotOffset = v
		}
		switch r := lowerTrim(c.RotationRange); r {
		case "", "always":
		default:
			ax, ok := parseSignedAxis(r)
			if !ok {
				return nil, fmt.Errorf("pivot rotationRange must be always, +x, -x, +y, -y, +z or -z, got %q", c.RotationRange)
			}
			b.rotRange = axisIndex(ax) + 1
			if ax.X+ax.Y+ax.Z < 0 {
				b.rotRange = -b.rotRange
			}
		}

	case ConstraintShrinkwrap:
		if err := targetBone(); err != nil {
			return nil, err
		}
		if err := mode("nearest_surface", "nearest_surface", "project", "nearest_vertex"); err != nil {
			return nil, err
		}
		if err := finite("distance", c.Distance); err != nil {
			return nil, err
		}
		b.distance = c.Distance
		tris, verts, err := meshNodeTriangles(doc, rc.target)
		if err != nil {
			return nil, err
		}
		b.surface, b.verts = scenesurfacequery.NewSurfaceQuery(tris), verts
		if b.projectAxis, err = signedAxis("projectAxis", c.ProjectAxis, "-y"); err != nil {
			return nil, err
		}
		sp := lowerTrim(c.Space)
		if sp != "" && sp != ConstraintSpaceWorld && sp != ConstraintSpaceLocal {
			return nil, fmt.Errorf("space must be world or local, got %q", c.Space)
		}
		b.projectLocal = sp == ConstraintSpaceLocal
		b.projectBoth = c.ProjectBoth
		if err := finite("projectLimit", c.ProjectLimit); err != nil || c.ProjectLimit < 0 {
			return nil, errors.New("shrinkwrap projectLimit must be a non-negative number")
		}
		b.projectLimit = c.ProjectLimit
		if lowerTrim(c.AimAxis) != "" {
			if b.aim, err = signedAxis("aimAxis", c.AimAxis, ""); err != nil {
				return nil, err
			}
			b.alignNormal = true
		}
	}
	return b, nil
}

func resolvePath(rp *animclipedit.RigPose, bm *anim3d.BoneMap, c BoneConstraint, b *blenderConstraint) error {
	b.closed = c.Closed
	switch {
	case len(c.Path) > 0 && len(c.PathNodes) > 0:
		return errors.New("give path or pathNodes, not both")
	case len(c.Path) > 0:
		if len(c.Path) < 2 {
			return errors.New("path needs at least two points")
		}
		for i, p := range c.Path {
			if _, err := vec3FromArray(p, fmt.Sprintf("path[%d]", i)); err != nil {
				return err
			}
		}
		b.path = c.Path
	case len(c.PathNodes) > 0:
		if len(c.PathNodes) < 2 {
			return errors.New("pathNodes needs at least two nodes")
		}
		for _, n := range c.PathNodes {
			j, ok := animcore.FindRigBone(rp.Rig, bm, n)
			if !ok {
				return fmt.Errorf("unknown path node %q", n)
			}
			b.pathNodes = append(b.pathNodes, j)
		}
	default:
		return errors.New("needs a path of points or pathNodes")
	}
	return nil
}

// meshNodeTriangles returns the triangles and vertices of node j's mesh in the node's own space: its rest geometry, without skinning or morph targets.
func meshNodeTriangles(doc *gltf.Document, j int) ([][3][3]float64, [][3]float64, error) {
	node := doc.Nodes[j]
	if node.Mesh < 0 || node.Mesh >= len(doc.Meshes) {
		return nil, nil, fmt.Errorf("shrinkwrap target %q has no mesh", node.Name)
	}
	var tris [][3][3]float64
	var verts [][3]float64
	for _, prim := range doc.Meshes[node.Mesh].Primitives {
		pos := make([][3]float64, len(prim.Positions))
		for i, p := range prim.Positions {
			pos[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		}
		verts = append(verts, pos...)
		if prim.Mode != gltf.ModeTriangles {
			continue
		}
		idx := prim.Indices
		if idx == nil {
			idx = make([]uint32, len(pos))
			for i := range idx {
				idx[i] = uint32(i)
			}
		}
		for i := 0; i+2 < len(idx); i += 3 {
			a, b, c := int(idx[i]), int(idx[i+1]), int(idx[i+2])
			if a < len(pos) && b < len(pos) && c < len(pos) {
				tris = append(tris, [3][3]float64{pos[a], pos[b], pos[c]})
			}
		}
	}
	if len(tris) == 0 {
		return nil, nil, fmt.Errorf("shrinkwrap target %q has no triangles", node.Name)
	}
	return tris, verts, nil
}

// restTargetPos is the target position of rc in the rest pose.
func restTargetPos(rp *animclipedit.RigPose, rc resolvedConstraint) math3d.Vec3 {
	if rc.targetPos != nil {
		return *rc.targetPos
	}
	return rp.RestG[rc.target].Pos
}

func axisIndex(v math3d.Vec3) int {
	switch {
	case math.Abs(float64(v.X)) > 0.5:
		return 0
	case math.Abs(float64(v.Y)) > 0.5:
		return 1
	}
	return 2
}

func vecAxis(v math3d.Vec3, i int) float32 {
	switch i {
	case 0:
		return v.X
	case 1:
		return v.Y
	}
	return v.Z
}

func setVecAxis(v *math3d.Vec3, i int, x float32) {
	switch i {
	case 0:
		v.X = x
	case 1:
		v.Y = x
	default:
		v.Z = x
	}
}

func absAxis(v math3d.Vec3, i int) float32 { return float32(math.Abs(float64(vecAxis(v, i)))) }

// setChildOfInverse stores the inverse of child_of's masked target transform in g, the pose at the inverse frame.
func setChildOfInverse(g []math3d.Transform, rc resolvedConstraint) {
	if inv, ok := childOfParent(g[rc.target], rc.blender).Inverse(); ok {
		rc.blender.inverse = inv
	}
}

// childOfParent is the target's world matrix with the channels child_of does not inherit cleared, as Blender does through a location, Euler XYZ and scale decomposition.
func childOfParent(t math3d.Transform, b *blenderConstraint) math3d.Mat4 {
	all := func(m [3]bool) bool { return m[0] && m[1] && m[2] }
	if all(b.childLoc) && all(b.childRot) && all(b.childScale) {
		return t.ToMat4()
	}
	pos, scl := t.Pos, t.Scale
	ex, ey, ez := t.Rot.Norm().ToEulerXYZ()
	eul := [3]float32{ex, ey, ez}
	for a := range 3 {
		if !b.childLoc[a] {
			setVecAxis(&pos, a, 0)
		}
		if !b.childRot[a] {
			eul[a] = 0
		}
		if !b.childScale[a] {
			setVecAxis(&scl, a, 1)
		}
	}
	return math3d.TRS(pos, math3d.QuatFromEulerXYZ(eul[0], eul[1], eul[2]), scl)
}

// evaluateConstraintAt applies rc to local on the frame at u, its fraction of the clip.
func evaluateConstraintAt(rp *animclipedit.RigPose, local []math3d.Transform, rc resolvedConstraint, u float64) {
	b := rc.blender
	if b == nil {
		evaluateConstraint(rp, local, rc)
		return
	}
	if rc.influence <= 0 {
		return
	}
	g := rp.Globals(local)
	cur := local[rc.bone]
	want, ok := blenderWant(rp, g, local, rc, u)
	if !ok {
		return
	}
	local[rc.bone] = blendLocal(cur, want, rc.influence)
}

// blenderWant returns the local transform the constraint wants for its bone, false to leave the bone alone this frame.
func blenderWant(rp *animclipedit.RigPose, g, local []math3d.Transform, rc resolvedConstraint, u float64) (math3d.Transform, bool) {
	b := rc.blender
	j := rc.bone
	cur := local[j]
	own := g[j]
	world := rc.space != ConstraintSpaceLocal
	switch rc.typ {
	case ConstraintCopyTransforms:
		if world {
			m, ok := mixMatrices(g[rc.target], own, b.mix)
			if !ok {
				return cur, false
			}
			return toLocal(rp, g, j, m, cur), true
		}
		m, ok := mixMatrices(local[rc.target], cur, b.mix)
		if !ok {
			return cur, false
		}
		return m, true

	case ConstraintLimitLocation:
		if world {
			p := clampVec(own.Pos, b)
			want := cur
			want.Pos = parentInverse(rp, g, j).TransformPoint(p)
			return want, true
		}
		want := cur
		want.Pos = clampVec(cur.Pos, b)
		return want, true

	case ConstraintLimitScale:
		if world {
			w := own
			w.Scale = clampVec(own.Scale, b)
			return toLocal(rp, g, j, w, cur), true
		}
		want := cur
		want.Scale = clampVec(cur.Scale, b)
		return want, true

	case ConstraintLimitDistance:
		t := constraintTargetPos(g, rc)
		d := own.Pos.Sub(t)
		dist := float64(d.Len())
		if dist < 1e-9 {
			return cur, false
		}
		switch b.mode {
		case "inside":
			if dist <= b.distance {
				return cur, false
			}
		case "outside":
			if dist >= b.distance {
				return cur, false
			}
		}
		p := t.Add(d.Scale(float32(b.distance / dist)))
		want := cur
		want.Pos = parentInverse(rp, g, j).TransformPoint(p)
		return want, true

	case ConstraintMaintainVolume:
		if world {
			w := own
			w.Scale = maintainVolume(own.Scale, b)
			return toLocal(rp, g, j, w, cur), true
		}
		want := cur
		want.Scale = maintainVolume(cur.Scale, b)
		return want, true

	case ConstraintLockedTrack:
		toTarget := constraintTargetPos(g, rc).Sub(own.Pos)
		rot := own.Rot.Norm()
		lock := rot.RotateVec3(b.lock).Norm()
		aim := rot.RotateVec3(b.aim)
		dir := toTarget.Sub(lock.Scale(toTarget.Dot(lock)))
		aimP := aim.Sub(lock.Scale(aim.Dot(lock)))
		if dir.LenSq() < 1e-12 || aimP.LenSq() < 1e-12 {
			return cur, false
		}
		dir, aimP = dir.Norm(), aimP.Norm()
		angle := math.Atan2(float64(lock.Dot(aimP.Cross(dir))), float64(aimP.Dot(dir)))
		w := own
		w.Rot = math3d.QuatFromAxisAngle(lock, float32(angle)).Mul(rot).Norm()
		return toLocal(rp, g, j, w, cur), true

	case ConstraintStretchTo:
		toTarget := constraintTargetPos(g, rc).Sub(own.Pos)
		dist := float64(toTarget.Len())
		ai := axisIndex(b.aim)
		size := absAxis(own.Scale, ai)
		if dist < 1e-9 || size < 1e-9 {
			return cur, false
		}
		dist /= float64(size)
		w := own
		rot := own.Rot.Norm()
		w.Rot = animcore.QuatFromTo(rot.RotateVec3(b.aim), toTarget).Mul(rot).Norm()
		bulge := stretchBulge(b, b.restLength/dist)
		setVecAxis(&w.Scale, ai, vecAxis(own.Scale, ai)*float32(dist/b.restLength))
		for a := range 3 {
			if a == ai {
				continue
			}
			f := 1.0
			switch b.mode {
			case "xz":
				f = math.Sqrt(bulge)
			case "x", "y", "z":
				if a == strings.Index("xyz", b.mode) {
					f = bulge
				}
			}
			setVecAxis(&w.Scale, a, vecAxis(own.Scale, a)*float32(f))
		}
		return toLocal(rp, g, j, w, cur), true

	case ConstraintChildOf:
		m := childOfParent(g[rc.target], b).Mul(b.inverse).Mul(own.ToMat4())
		w, ok := decomposeTransform(m)
		if !ok {
			return cur, false
		}
		return toLocal(rp, g, j, w, cur), true

	case ConstraintTransformation:
		return transformationWant(rp, g, local, rc)

	case ConstraintFollowPath:
		path := newPathTable(b.points(g), b.closed)
		s := b.offset
		if b.animate {
			s += u
		}
		if b.closed {
			s -= math.Floor(s)
		} else {
			s = min(1, max(0, s))
		}
		p, tan := path.At(s)
		w := own
		w.Pos = vec3From64(p)
		if b.useOffset {
			w.Pos = w.Pos.Add(own.Pos)
		}
		if b.follow {
			w.Rot = alignAimUp(vec3From64(tan), b.aim, b.up, b.worldUp)
		}
		return toLocal(rp, g, j, w, cur), true

	case ConstraintClampTo:
		path := newPathTable(b.points(g), b.closed)
		lo, hi := path.bounds()
		ax := b.mainAxis
		if ax < 0 {
			size := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
			switch {
			case size[0] > size[1] && size[0] > size[2]:
				ax = 0
			case size[1] > size[0] && size[1] > size[2]:
				ax = 1
			default:
				ax = 2
			}
		}
		ownAx := float64(vecAxis(own.Pos, ax))
		length := hi[ax] - lo[ax]
		var s float64
		switch {
		case length < 1e-9:
		case b.closed:
			s = (ownAx - lo[ax]) / length
			s -= math.Floor(s)
		default:
			s = min(1, max(0, (ownAx-lo[ax])/length))
		}
		p, _ := path.At(s)
		want := cur
		want.Pos = parentInverse(rp, g, j).TransformPoint(vec3From64(p))
		return want, true

	case ConstraintPivot:
		rot := own.Rot.Norm()
		if b.rotRange != 0 {
			ex, ey, ez := rot.ToEulerXYZ()
			v := [3]float32{ex, ey, ez}[abs(b.rotRange)-1]
			if (b.rotRange < 0 && v > 0) || (b.rotRange > 0 && v < 0) {
				return cur, false
			}
		}
		pivot := own.Pos
		switch {
		case rc.target >= 0:
			pivot = g[rc.target].Pos
		case rc.targetPos != nil:
			pivot = *rc.targetPos
		}
		pivot = pivot.Add(b.pivotOffset)
		p := pivot.Add(rot.RotateVec3(own.Pos.Sub(pivot)))
		want := cur
		want.Pos = parentInverse(rp, g, j).TransformPoint(p)
		return want, true

	case ConstraintShrinkwrap:
		return shrinkwrapWant(rp, g, rc, cur)
	}
	return cur, false
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// stretchBulge is Blender's stretch_to volume factor for the ratio rest/stretched, bounded softly by bulgeMin and bulgeMax.
func stretchBulge(b *blenderConstraint, ratio float64) float64 {
	bulge := math.Pow(ratio, b.bulge)
	if bulge > 1 && b.useBulgeMax {
		hard := min(bulge, b.bulgeMax)
		rng := b.bulgeMax - 1
		scale := 0.0
		if rng > 0 {
			scale = 1 / rng
		}
		soft := 1 + rng*math.Atan((bulge-1)*scale)/(math.Pi/2)
		bulge = b.bulgeSmooth*soft + (1-b.bulgeSmooth)*hard
	}
	if bulge < 1 && b.useBulgeMin {
		hard := max(bulge, b.bulgeMin)
		rng := 1 - b.bulgeMin
		scale := 0.0
		if rng > 0 {
			scale = 1 / rng
		}
		soft := 1 - rng*math.Atan((1-bulge)*scale)/(math.Pi/2)
		bulge = b.bulgeSmooth*soft + (1-b.bulgeSmooth)*hard
	}
	return bulge
}

// maintainVolume scales the two axes other than the free one so the volume is b.volume, as Blender's samevolume_evaluate.
func maintainVolume(s math3d.Vec3, b *blenderConstraint) math3d.Vec3 {
	f := float64(vecAxis(s, b.freeAxis))
	var total float64
	switch b.mode {
	case "strict":
		total = float64(s.X) * float64(s.Y) * float64(s.Z)
	case "uniform":
		total = f * f * f
	default:
		total = f
	}
	if total == 0 || b.volume/total <= 0 {
		return s
	}
	fac := math.Sqrt(b.volume / total)
	for a := range 3 {
		if a != b.freeAxis {
			setVecAxis(&s, a, float32(float64(vecAxis(s, a))*fac))
		}
	}
	return s
}

func clampVec(v math3d.Vec3, b *blenderConstraint) math3d.Vec3 {
	for a := range 3 {
		if b.axes[a] {
			setVecAxis(&v, a, float32(min(b.hi[a], max(b.lo[a], float64(vecAxis(v, a))))))
		}
	}
	return v
}

// mixMatrices composes copy_transforms' target t and owner o: t alone, t before o (as a parent) or t after o (as a child).
func mixMatrices(t, o math3d.Transform, mix string) (math3d.Transform, bool) {
	switch mix {
	case constraintMixBefore:
		return decomposeTransform(t.ToMat4().Mul(o.ToMat4()))
	case constraintMixAfter:
		return decomposeTransform(o.ToMat4().Mul(t.ToMat4()))
	}
	return t, true
}

func decomposeTransform(m math3d.Mat4) (math3d.Transform, bool) {
	pos, rot, scl, ok := m.Decompose()
	return math3d.Transform{Pos: pos, Rot: rot.Norm(), Scale: scl}, ok
}

// parentInverse is the exact inverse of j's parent model-space matrix.
func parentInverse(rp *animclipedit.RigPose, g []math3d.Transform, j int) math3d.Mat4 {
	pg := rp.ParentG(g, j)
	if m, ok := pg.InverseMat4(); ok {
		return m
	}
	return pg.Inverse().ToMat4()
}

// toLocal converts j's wanted model-space transform w to its local transform, keeping cur's scale on axes whose parent scale is zero.
func toLocal(rp *animclipedit.RigPose, g []math3d.Transform, j int, w, cur math3d.Transform) math3d.Transform {
	pg := rp.ParentG(g, j)
	return math3d.Transform{
		Pos: parentInverse(rp, g, j).TransformPoint(w.Pos),
		Rot: pg.Rot.Norm().Inverse().Mul(w.Rot).Norm(),
		Scale: math3d.Vec3{
			X: safeScaleDiv(w.Scale.X, pg.Scale.X, cur.Scale.X),
			Y: safeScaleDiv(w.Scale.Y, pg.Scale.Y, cur.Scale.Y),
			Z: safeScaleDiv(w.Scale.Z, pg.Scale.Z, cur.Scale.Z),
		},
	}
}

// blendLocal mixes a toward b by influence w; at w = 1 it is b exactly.
func blendLocal(a, b math3d.Transform, w float32) math3d.Transform {
	if w >= 1 {
		return b
	}
	return math3d.Transform{Pos: a.Pos.Lerp(b.Pos, w), Rot: slerpShort(a.Rot, b.Rot, w), Scale: a.Scale.Lerp(b.Scale, w)}
}

func eulerDeg(q math3d.Quat) [3]float64 {
	x, y, z := q.Norm().ToEulerXYZ()
	const r2d = 180 / math.Pi
	return [3]float64{float64(x) * r2d, float64(y) * r2d, float64(z) * r2d}
}

func quatDeg(e [3]float64) math3d.Quat {
	const d2r = math.Pi / 180
	return math3d.QuatFromEulerXYZ(float32(e[0]*d2r), float32(e[1]*d2r), float32(e[2]*d2r)).Norm()
}

func vec3Of(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

func vec3From64(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// transformationWant maps the target's channel from the from range to the to range of the owner's channel, as Blender's transformation constraint.
func transformationWant(rp *animclipedit.RigPose, g, local []math3d.Transform, rc resolvedConstraint) (math3d.Transform, bool) {
	b := rc.blender
	j := rc.bone
	cur := local[j]
	src, own := local[rc.target], cur
	world := rc.space != ConstraintSpaceLocal
	if world {
		src, own = g[rc.target], g[j]
	}
	var in [3]float64
	switch b.mapFrom {
	case transformChannelLocation:
		in = vec3Of(src.Pos)
	case transformChannelRotation:
		in = eulerDeg(src.Rot)
	default:
		in = vec3Of(src.Scale)
	}
	var out [3]float64
	for i := range 3 {
		a := b.fromAxes[i]
		x, lo, hi := in[a], b.fromMin[a], b.fromMax[a]
		if !b.extrapolate {
			x = min(max(lo, hi), max(min(lo, hi), x))
		}
		s := 0.0
		if hi != lo {
			s = (x - lo) / (hi - lo)
		}
		out[i] = b.toMin[i] + s*(b.toMax[i]-b.toMin[i])
	}
	w := own
	switch b.mapTo {
	case transformChannelLocation:
		v := vec3From64(out)
		if b.mix == constraintMixAdd {
			v = own.Pos.Add(v)
		}
		w.Pos = v
	case transformChannelRotation:
		switch b.mix {
		case constraintMixAdd:
			e := eulerDeg(own.Rot)
			w.Rot = quatDeg([3]float64{e[0] + out[0], e[1] + out[1], e[2] + out[2]})
		case constraintMixBefore:
			w.Rot = quatDeg(out).Mul(own.Rot).Norm()
		case constraintMixAfter:
			w.Rot = own.Rot.Mul(quatDeg(out)).Norm()
		default:
			w.Rot = quatDeg(out)
		}
	default:
		v := vec3From64(out)
		if b.mix == constraintMixMultiply {
			v = own.Scale.Mul(v)
		}
		w.Scale = v
	}
	if world {
		return toLocal(rp, g, j, w, cur), true
	}
	return w, true
}

// alignAimUp is the rotation taking the bone's aim axis onto dir and its up axis as close to worldUp as dir allows.
func alignAimUp(dir, aim, up, worldUp math3d.Vec3) math3d.Quat {
	if dir.LenSq() < 1e-12 {
		return math3d.QuatIdentity()
	}
	w1 := dir.Norm()
	w2 := worldUp.Sub(w1.Scale(worldUp.Dot(w1)))
	if w2.LenSq() < 1e-10 {
		fallback := math3d.Vec3{X: 1}
		if math.Abs(float64(w1.X)) > 0.9 {
			fallback = math3d.Vec3{Z: 1}
		}
		w2 = fallback.Sub(w1.Scale(fallback.Dot(w1)))
	}
	w2 = w2.Norm()
	wm := math3d.Mat3FromCols(w1, w2, w1.Cross(w2).Norm())
	lm := math3d.Mat3FromCols(aim, up, aim.Cross(up))
	return math3d.QuatFromMat3(wm.Mul(lm.Transpose())).Norm()
}

// points returns the path's control points on the frame whose pose is g.
func (b *blenderConstraint) points(g []math3d.Transform) [][3]float64 {
	if b.path != nil {
		return b.path
	}
	pts := make([][3]float64, len(b.pathNodes))
	for i, n := range b.pathNodes {
		pts[i] = vec3Of(g[n].Pos)
	}
	return pts
}

// pathTable measures a Catmull-Rom path so that positions along it go by length.
type pathTable struct {
	pts     [][3]float64
	closed  bool
	samples [][3]float64
	cum     []float64
}

func newPathTable(pts [][3]float64, closed bool) pathTable {
	segs := len(pts) - 1
	if closed {
		segs = len(pts)
	}
	n := max(1, segs*pathSamplesPerSegment)
	t := pathTable{pts: pts, closed: closed, samples: make([][3]float64, n+1), cum: make([]float64, n+1)}
	for i := range n + 1 {
		t.samples[i] = animbvh.EvalCatmullRom(pts, float64(i)/float64(n), closed)
		if i > 0 {
			t.cum[i] = t.cum[i-1] + animbvh.Vec3Len(animbvh.SubVec3(t.samples[i], t.samples[i-1]))
		}
	}
	return t
}

// at returns the point and unit tangent at fraction s of the path's length.
func (t pathTable) At(s float64) (p, tan [3]float64) {
	n := len(t.cum) - 1
	total := t.cum[n]
	u := s
	if total > 0 {
		target := s * total
		i, _ := slices.BinarySearch(t.cum, target)
		switch {
		case i <= 0:
			u = 0
		case i > n:
			u = 1
		default:
			frac := 0.0
			if d := t.cum[i] - t.cum[i-1]; d > 0 {
				frac = (target - t.cum[i-1]) / d
			}
			u = (float64(i-1) + frac) / float64(n)
		}
	}
	u = min(1, max(0, u))
	return animbvh.EvalCatmullRom(t.pts, u, t.closed), animbvh.EvalCatmullRomTangent(t.pts, u, t.closed)
}

func (t pathTable) bounds() (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range t.samples {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	return lo, hi
}

// shrinkwrapWant moves the bone onto the target mesh, distance away from it, as Blender's shrinkwrap constraint.
func shrinkwrapWant(rp *animclipedit.RigPose, g []math3d.Transform, rc resolvedConstraint, cur math3d.Transform) (math3d.Transform, bool) {
	b := rc.blender
	j := rc.bone
	own := g[j]
	mesh := g[rc.target].ToMat4()
	inv, ok := g[rc.target].InverseMat4()
	if !ok {
		return cur, false
	}
	normalToWorld := func(n [3]float64) math3d.Vec3 {
		v := inv.Transpose().TransformDir(vec3From64(n))
		if v.LenSq() < 1e-20 {
			return v
		}
		return v.Norm()
	}
	p := own.Pos
	pl := vec3Of(inv.TransformPoint(p))
	var hit, normal math3d.Vec3
	switch b.mode {
	case "nearest_surface":
		q, n, ok := b.surface.Nearest(pl)
		if !ok {
			return cur, false
		}
		hit, normal = mesh.TransformPoint(vec3From64(q)), normalToWorld(n)
	case "nearest_vertex":
		best := math.Inf(1)
		for _, v := range b.verts {
			wv := mesh.TransformPoint(vec3From64(v))
			if d := float64(wv.Sub(p).LenSq()); d < best {
				best, hit = d, wv
			}
		}
		normal = p.Sub(hit)
	default:
		dir := b.projectAxis
		if b.projectLocal {
			dir = own.Rot.Norm().RotateVec3(dir)
		}
		limit := math.Inf(1)
		if b.projectLimit > 0 {
			limit = b.projectLimit
		}
		best, found := math.Inf(1), false
		for _, d := range []math3d.Vec3{dir, dir.Neg()} {
			if t, n, ok := b.surface.Raycast(pl, vec3Of(inv.TransformDir(d)), limit); ok && t < best {
				best, found, hit, normal = t, true, p.Add(d.Scale(float32(t))), normalToWorld(n)
			}
			if !b.projectBoth {
				break
			}
		}
		if !found {
			return cur, false
		}
	}
	away := p.Sub(hit)
	if normal.Dot(away) < 0 {
		normal = normal.Neg()
	}
	dist := float64(away.Len())
	w := own
	switch {
	case dist > 1e-9:
		w.Pos = hit.Add(away.Scale(float32(b.distance / dist)))
	case normal.LenSq() > 1e-12:
		w.Pos = hit.Add(normal.Norm().Scale(float32(b.distance)))
	default:
		w.Pos = hit
	}
	if b.alignNormal && normal.LenSq() > 1e-12 {
		rot := own.Rot.Norm()
		w.Rot = animcore.QuatFromTo(rot.RotateVec3(b.aim), normal).Mul(rot).Norm()
	}
	return toLocal(rp, g, j, w, cur), true
}
