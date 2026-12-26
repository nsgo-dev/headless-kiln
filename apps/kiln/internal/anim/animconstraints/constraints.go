package animconstraints

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// EditConstrain is the clip operation for evaluating and baking bone constraints.
const EditConstrain = "constrain"

// Supported Blender-style bone constraint types.
const (
	ConstraintCopyLocation  = "copy_location"
	ConstraintCopyRotation  = "copy_rotation"
	ConstraintCopyScale     = "copy_scale"
	ConstraintLimitRotation = "limit_rotation"
	ConstraintDampedTrack   = "damped_track"
	ConstraintTrackTo       = "track_to"
	ConstraintFloor         = "floor"
	ConstraintTwoBoneIK     = "two_bone_ik"

	ConstraintCopyTransforms = "copy_transforms"
	ConstraintLimitLocation  = "limit_location"
	ConstraintLimitScale     = "limit_scale"
	ConstraintLimitDistance  = "limit_distance"
	ConstraintMaintainVolume = "maintain_volume"
	ConstraintLockedTrack    = "locked_track"
	ConstraintStretchTo      = "stretch_to"
	ConstraintChildOf        = "child_of"
	ConstraintTransformation = "transformation"
	ConstraintFollowPath     = "follow_path"
	ConstraintClampTo        = "clamp_to"
	ConstraintPivot          = "pivot"
	ConstraintShrinkwrap     = "shrinkwrap"
)

// constraintTypeList names every supported type for error messages.
const constraintTypeList = "copy_location, copy_rotation, copy_scale, copy_transforms, limit_location, limit_rotation, limit_scale, limit_distance, maintain_volume, damped_track, track_to, locked_track, stretch_to, child_of, transformation, follow_path, clamp_to, pivot, shrinkwrap, floor or two_bone_ik"

// Space modes for copy_* constraints.
const (
	ConstraintSpaceWorld = "world"
	ConstraintSpaceLocal = "local"
)

// BoneConstraint describes a single bone constraint evaluated each frame in stack order.
type BoneConstraint struct {
	// Type is one of the Constraint* type names.
	Type string `json:"type"`
	// Bone is the constrained bone name (or humanoid role name).
	Bone string `json:"bone"`
	// Target is the target bone name (for copy_*, damped_track, track_to, two_bone_ik).
	Target string `json:"target,omitempty"`
	// TargetPos is a fixed world-space target position [x, y, z] (alternative to Target).
	TargetPos *[3]float64 `json:"targetPos,omitempty"`
	// Space is "world" (default) or "local": the owner and target space of copy_*, limit_location, limit_scale, maintain_volume and transformation, and the space of shrinkwrap's projectAxis.
	Space string `json:"space,omitempty"`
	// Axes selects which axes to copy ("x", "y", "z", e.g. "xyz", "xz") for copy_location and copy_scale, and which to limit for limit_location and limit_scale.
	Axes string `json:"axes,omitempty"`
	// UseOffset adds the bone's original location into the copied location for copy_location and into the path point for follow_path.
	UseOffset bool `json:"useOffset,omitempty"`
	// FloorOffset is the plane offset along FloorAxis for floor constraints.
	FloorOffset float64 `json:"floorOffset,omitempty"`
	// FloorAxis is the plane normal axis ("+y", "-y", "+x", "-x", "+z", "-z", default "+y") for floor.
	FloorAxis string `json:"floorAxis,omitempty"`
	// Influence blends the constraint result in [0, 1]; nil defaults to 1.
	Influence *float64 `json:"influence,omitempty"`
	// Min and Max are local Euler XYZ rotation bounds in degrees for limit_rotation, and the per-axis location or scale bounds of limit_location and limit_scale, where an infinite bound leaves that side free.
	Min *[3]float64 `json:"min,omitempty"`
	Max *[3]float64 `json:"max,omitempty"`
	// AimAxis is the bone axis aimed at the target ("+x", "-x", "+y", "-y", "+z", "-z", default "+y") for damped_track, track_to, locked_track and stretch_to, the forward axis of follow_path, and the axis shrinkwrap aligns to the surface normal.
	AimAxis string `json:"aimAxis,omitempty"`
	// UpAxis is the bone axis aligned with WorldUp for track_to and follow_path (default "+z" when AimAxis is ±y, else "+y").
	UpAxis string `json:"upAxis,omitempty"`
	// WorldUp is the world reference up vector for track_to and follow_path (default [0, 1, 0]).
	WorldUp *[3]float64 `json:"worldUp,omitempty"`
	// Upper, Lower and End optionally specify the 2-bone IK chain; omitted joints are derived from Bone's parent chain.
	Upper string `json:"upper,omitempty"`
	Lower string `json:"lower,omitempty"`
	End   string `json:"end,omitempty"`
	// Pole is an optional pole target bone name for two_bone_ik.
	Pole string `json:"pole,omitempty"`
	// PolePos is an optional world-space pole position [x, y, z] for two_bone_ik.
	PolePos *[3]float64 `json:"polePos,omitempty"`
	// PoleAngle rotates the pole vector around the upper-to-target axis in degrees for two_bone_ik.
	PoleAngle float64 `json:"poleAngle,omitempty"`

	// Mix is how copy_transforms combines target and owner (replace, before or after) and how transformation writes its result (replace, add, before, after or multiply).
	Mix string `json:"mix,omitempty"`
	// Mode selects limit_distance's inside, outside or surface, maintain_volume's strict, uniform or single_axis, stretch_to's volume (xz, x, y, z or none) and shrinkwrap's nearest_surface, project or nearest_vertex.
	Mode string `json:"mode,omitempty"`
	// Distance is limit_distance's radius (0 takes the rest-pose distance) and shrinkwrap's offset from the surface.
	Distance float64 `json:"distance,omitempty"`
	// FreeAxis is the axis maintain_volume leaves free (x, y or z, default y).
	FreeAxis string `json:"freeAxis,omitempty"`
	// Volume is maintain_volume's target volume (default 1).
	Volume *float64 `json:"volume,omitempty"`
	// LockAxis is the bone axis locked_track turns around (default "+z", or "+x" when AimAxis is ±z).
	LockAxis string `json:"lockAxis,omitempty"`
	// RestLength is stretch_to's unstretched length; 0 takes the rest-pose distance to the target.
	RestLength float64 `json:"restLength,omitempty"`
	// Bulge is stretch_to's volume variation exponent (default 1); BulgeMin and BulgeMax bound it, softened by BulgeSmooth in [0, 1].
	Bulge       *float64 `json:"bulge,omitempty"`
	BulgeMin    *float64 `json:"bulgeMin,omitempty"`
	BulgeMax    *float64 `json:"bulgeMax,omitempty"`
	BulgeSmooth float64  `json:"bulgeSmooth,omitempty"`
	// SetInverse makes child_of cancel the target's transform at InverseFrame (a frame index at the output fps), so the owner keeps its pose there.
	SetInverse   bool `json:"setInverse,omitempty"`
	InverseFrame int  `json:"inverseFrame,omitempty"`
	// UseLocation, UseRotation and UseScale select the target channels child_of inherits (axes like "xyz", default all, or "none").
	UseLocation string `json:"useLocation,omitempty"`
	UseRotation string `json:"useRotation,omitempty"`
	UseScale    string `json:"useScale,omitempty"`
	// MapFrom and MapTo are transformation's source and destination channels (location, rotation or scale, default location); rotations are Euler XYZ degrees in Blender's order, turning about X first, then Y, then Z.
	MapFrom string `json:"mapFrom,omitempty"`
	MapTo   string `json:"mapTo,omitempty"`
	// FromMin, FromMax, ToMin and ToMax are transformation's per-axis ranges (default 0, or 1 for scale).
	FromMin *[3]float64 `json:"fromMin,omitempty"`
	FromMax *[3]float64 `json:"fromMax,omitempty"`
	ToMin   *[3]float64 `json:"toMin,omitempty"`
	ToMax   *[3]float64 `json:"toMax,omitempty"`
	// FromAxes names the source axis of each destination axis for transformation (default "xyz").
	FromAxes string `json:"fromAxes,omitempty"`
	// Extrapolate lets transformation map source values beyond the from range.
	Extrapolate bool `json:"extrapolate,omitempty"`
	// Path is the world-space Catmull-Rom spline of follow_path and clamp_to; PathNodes names nodes whose animated positions are its points instead.
	Path      [][3]float64 `json:"path,omitempty"`
	PathNodes []string     `json:"pathNodes,omitempty"`
	// Closed makes the path cyclic.
	Closed bool `json:"closed,omitempty"`
	// PathOffset is follow_path's position along the path as a fraction of its length.
	PathOffset float64 `json:"pathOffset,omitempty"`
	// AnimatePath moves follow_path's owner from the start to the end of the path over the clip, shifted by PathOffset.
	AnimatePath bool `json:"animatePath,omitempty"`
	// FollowCurve turns follow_path's owner so AimAxis runs along the path.
	FollowCurve bool `json:"followCurve,omitempty"`
	// MainAxis is the world axis clamp_to measures the owner along (auto, x, y or z, default auto).
	MainAxis string `json:"mainAxis,omitempty"`
	// PivotOffset is added to the pivot point: the target, targetPos, or the owner when neither is given.
	PivotOffset *[3]float64 `json:"pivotOffset,omitempty"`
	// RotationRange limits pivot to frames whose world Euler rotation about an axis is positive (+x, +y, +z) or negative (-x, -y, -z); default always.
	RotationRange string `json:"rotationRange,omitempty"`
	// ProjectAxis is shrinkwrap's project direction (default "-y"), ProjectBoth also casts the opposite way, and ProjectLimit caps the cast distance (0 for none).
	ProjectAxis  string  `json:"projectAxis,omitempty"`
	ProjectBoth  bool    `json:"projectBoth,omitempty"`
	ProjectLimit float64 `json:"projectLimit,omitempty"`
}

// ConstrainOptions configures ApplyConstraints.
type ConstrainOptions struct {
	// Clip names the animation clip in the document to constrain.
	Clip string
	// Constraints is the ordered stack of bone constraints evaluated on each frame.
	Constraints []BoneConstraint
	// Map maps humanoid roles to rig bone names; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// FPS is the output sample rate in frames per second.
	FPS int
}

// ConstrainReport describes what ApplyConstraints baked.
type ConstrainReport struct {
	Source        string               `json:"source"`
	Constraints   int                  `json:"constraints"`
	AffectedBones []string             `json:"affectedBones,omitempty"`
	Duration      float64              `json:"duration"`
	Frames        int                  `json:"frames"`
	Events        []animcore.GaitEvent `json:"events,omitempty"`
}

type yamlBoneConstraint struct {
	Type        string      `yaml:"type"`
	Bone        string      `yaml:"bone"`
	Target      string      `yaml:"target"`
	TargetPos   *[3]float64 `yaml:"targetPos"`
	Space       string      `yaml:"space"`
	Axes        string      `yaml:"axes"`
	Offset      yaml.Node   `yaml:"offset"`
	UseOffset   bool        `yaml:"useOffset"`
	FloorOffset *float64    `yaml:"floorOffset"`
	FloorAxis   string      `yaml:"floorAxis"`
	Influence   *float64    `yaml:"influence"`
	Min         *[3]float64 `yaml:"min"`
	Max         *[3]float64 `yaml:"max"`
	AimAxis     string      `yaml:"aimAxis"`
	UpAxis      string      `yaml:"upAxis"`
	WorldUp     *[3]float64 `yaml:"worldUp"`
	Upper       string      `yaml:"upper"`
	Lower       string      `yaml:"lower"`
	End         string      `yaml:"end"`
	Pole        string      `yaml:"pole"`
	PolePos     *[3]float64 `yaml:"polePos"`
	PoleAngle   float64     `yaml:"poleAngle"`

	Mix           string       `yaml:"mix"`
	Mode          string       `yaml:"mode"`
	Distance      float64      `yaml:"distance"`
	FreeAxis      string       `yaml:"freeAxis"`
	Volume        *float64     `yaml:"volume"`
	LockAxis      string       `yaml:"lockAxis"`
	RestLength    float64      `yaml:"restLength"`
	Bulge         *float64     `yaml:"bulge"`
	BulgeMin      *float64     `yaml:"bulgeMin"`
	BulgeMax      *float64     `yaml:"bulgeMax"`
	BulgeSmooth   float64      `yaml:"bulgeSmooth"`
	SetInverse    bool         `yaml:"setInverse"`
	InverseFrame  int          `yaml:"inverseFrame"`
	UseLocation   string       `yaml:"useLocation"`
	UseRotation   string       `yaml:"useRotation"`
	UseScale      string       `yaml:"useScale"`
	MapFrom       string       `yaml:"mapFrom"`
	MapTo         string       `yaml:"mapTo"`
	FromMin       *[3]float64  `yaml:"fromMin"`
	FromMax       *[3]float64  `yaml:"fromMax"`
	ToMin         *[3]float64  `yaml:"toMin"`
	ToMax         *[3]float64  `yaml:"toMax"`
	FromAxes      string       `yaml:"fromAxes"`
	Extrapolate   bool         `yaml:"extrapolate"`
	Path          [][3]float64 `yaml:"path"`
	PathNodes     []string     `yaml:"pathNodes"`
	Closed        bool         `yaml:"closed"`
	AnimatePath   bool         `yaml:"animatePath"`
	FollowCurve   bool         `yaml:"followCurve"`
	MainAxis      string       `yaml:"mainAxis"`
	RotationRange string       `yaml:"rotationRange"`
	ProjectAxis   string       `yaml:"projectAxis"`
	ProjectBoth   bool         `yaml:"projectBoth"`
	ProjectLimit  float64      `yaml:"projectLimit"`
}

type yamlConstraintFile struct {
	Constraints []yamlBoneConstraint `yaml:"constraints"`
}

// ParseConstraintYAML decodes a declarative YAML constraint stack, accepting either a top-level list or a mapping with a "constraints" key.
func ParseConstraintYAML(data []byte) ([]BoneConstraint, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("constraints yaml: %w", err)
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return nil, errors.New("constraints yaml: file is empty")
	}
	doc := root.Content[0]
	var raw []yamlBoneConstraint
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	switch doc.Kind {
	case yaml.SequenceNode:
		if err := dec.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("constraints yaml: %w", err)
		}
	case yaml.MappingNode:
		var file yamlConstraintFile
		if err := dec.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("constraints yaml: %w", err)
		}
		raw = file.Constraints
	default:
		return nil, errors.New("constraints yaml: expected a list of constraints or a mapping with a constraints list")
	}
	if len(raw) == 0 {
		return nil, errors.New("constraints yaml: no constraints defined")
	}
	out := make([]BoneConstraint, len(raw))
	for i, r := range raw {
		c, err := r.toConstraint()
		if err != nil {
			return nil, fmt.Errorf("constraints[%d]: %w", i, err)
		}
		out[i] = c
	}
	return out, nil
}

func (r yamlBoneConstraint) toConstraint() (BoneConstraint, error) {
	c := BoneConstraint{
		Type:      strings.ToLower(strings.TrimSpace(r.Type)),
		Bone:      strings.TrimSpace(r.Bone),
		Target:    strings.TrimSpace(r.Target),
		TargetPos: r.TargetPos,
		Space:     strings.ToLower(strings.TrimSpace(r.Space)),
		Axes:      strings.ToLower(strings.TrimSpace(r.Axes)),
		UseOffset: r.UseOffset,
		FloorAxis: strings.ToLower(strings.TrimSpace(r.FloorAxis)),
		Influence: r.Influence,
		Min:       r.Min,
		Max:       r.Max,
		AimAxis:   strings.ToLower(strings.TrimSpace(r.AimAxis)),
		UpAxis:    strings.ToLower(strings.TrimSpace(r.UpAxis)),
		WorldUp:   r.WorldUp,
		Upper:     strings.TrimSpace(r.Upper),
		Lower:     strings.TrimSpace(r.Lower),
		End:       strings.TrimSpace(r.End),
		Pole:      strings.TrimSpace(r.Pole),
		PolePos:   r.PolePos,
		PoleAngle: r.PoleAngle,

		Mix:           lowerTrim(r.Mix),
		Mode:          lowerTrim(r.Mode),
		Distance:      r.Distance,
		FreeAxis:      lowerTrim(r.FreeAxis),
		Volume:        r.Volume,
		LockAxis:      lowerTrim(r.LockAxis),
		RestLength:    r.RestLength,
		Bulge:         r.Bulge,
		BulgeMin:      r.BulgeMin,
		BulgeMax:      r.BulgeMax,
		BulgeSmooth:   r.BulgeSmooth,
		SetInverse:    r.SetInverse,
		InverseFrame:  r.InverseFrame,
		UseLocation:   lowerTrim(r.UseLocation),
		UseRotation:   lowerTrim(r.UseRotation),
		UseScale:      lowerTrim(r.UseScale),
		MapFrom:       lowerTrim(r.MapFrom),
		MapTo:         lowerTrim(r.MapTo),
		FromMin:       r.FromMin,
		FromMax:       r.FromMax,
		ToMin:         r.ToMin,
		ToMax:         r.ToMax,
		FromAxes:      lowerTrim(r.FromAxes),
		Extrapolate:   r.Extrapolate,
		Path:          r.Path,
		Closed:        r.Closed,
		AnimatePath:   r.AnimatePath,
		FollowCurve:   r.FollowCurve,
		MainAxis:      lowerTrim(r.MainAxis),
		RotationRange: lowerTrim(r.RotationRange),
		ProjectAxis:   lowerTrim(r.ProjectAxis),
		ProjectBoth:   r.ProjectBoth,
		ProjectLimit:  r.ProjectLimit,
	}
	for _, n := range r.PathNodes {
		c.PathNodes = append(c.PathNodes, strings.TrimSpace(n))
	}
	if r.FloorOffset != nil {
		c.FloorOffset = *r.FloorOffset
	}
	if r.Offset.Kind != 0 {
		switch c.Type {
		case ConstraintCopyLocation:
			var b bool
			if err := r.Offset.Decode(&b); err != nil {
				return c, fmt.Errorf("copy_location offset must be a boolean: %w", err)
			}
			c.UseOffset = b
		case ConstraintFloor:
			var f float64
			if err := r.Offset.Decode(&f); err != nil {
				return c, fmt.Errorf("floor offset must be a number: %w", err)
			}
			c.FloorOffset = f
		case ConstraintFollowPath:
			var f float64
			if err := r.Offset.Decode(&f); err != nil {
				return c, fmt.Errorf("follow_path offset must be a number: %w", err)
			}
			c.PathOffset = f
		case ConstraintPivot:
			var v [3]float64
			if err := r.Offset.Decode(&v); err != nil {
				return c, fmt.Errorf("pivot offset must be [x, y, z]: %w", err)
			}
			c.PivotOffset = &v
		default:
			return c, fmt.Errorf("constraint %q does not use offset", c.Type)
		}
	}
	return c, nil
}

// ParseConstraintRule parses an inline -rule string into a BoneConstraint.
//
// Supported forms:
//   - copy_location:<bone>:<target|x,y,z>[:<influence>[:<axes>[:<space>[:offset]]]]
//   - copy_rotation:<bone>:<target>[:<influence>[:<space>]]
//   - copy_scale:<bone>:<target>[:<influence>[:<axes>[:<space>]]]
//   - limit_rotation:<bone>:<minX,maxX,minY,maxY,minZ,maxZ>[:<influence>]
//   - damped_track:<bone>:<target|x,y,z>[:<aimAxis>[:<influence>]]
//   - track_to:<bone>:<target|x,y,z>[:<aimAxis>[:<upAxis>[:<influence>]]]
//   - floor:<bone>[:<offset>[:<axis>[:<influence>]]]
//   - two_bone_ik:<bone>:<target|x,y,z>[:<pole|x,y,z>[:<influence>[:<poleAngle>]]]
//   - copy_transforms:<bone>:<target>[:<influence>[:<mix>[:<space>]]]
//   - limit_location:<bone>:<minX,maxX,minY,maxY,minZ,maxZ>[:<influence>[:<space>]] (an empty bound is free)
//   - limit_scale:<bone>:<minX,maxX,minY,maxY,minZ,maxZ>[:<influence>[:<space>]] (an empty bound is free)
//   - limit_distance:<bone>:<target|x,y,z>[:<distance>[:<mode>[:<influence>]]]
//   - maintain_volume:<bone>[:<mode>[:<freeAxis>[:<volume>[:<influence>]]]]
//   - locked_track:<bone>:<target|x,y,z>[:<aimAxis>[:<lockAxis>[:<influence>]]]
//   - stretch_to:<bone>:<target|x,y,z>[:<restLength>[:<volume>[:<bulge>[:<influence>]]]]
//   - child_of:<bone>:<target>[:<influence>[:<inverseFrame>[:<useLocation>[:<useRotation>[:<useScale>]]]]]
//   - transformation:<bone>:<target>:<from>:<minX,maxX,minY,maxY,minZ,maxZ>:<to>:<minX,maxX,minY,maxY,minZ,maxZ>[:<influence>[:<mix>[:extrapolate]]]
//   - follow_path:<bone>:<x,y,z;x,y,z;...|node,node,...>[:<offset|animate>[:<forwardAxis>[:<influence>]]]
//   - clamp_to:<bone>:<x,y,z;x,y,z;...|node,node,...>[:<mainAxis>[:<influence>]]
//   - pivot:<bone>[:<target|x,y,z>[:<offset x,y,z>[:<rotationRange>[:<influence>]]]]
//   - shrinkwrap:<bone>:<meshNode>[:<mode>[:<distance>[:<influence>]]]
func ParseConstraintRule(rule string) (BoneConstraint, error) {
	var c BoneConstraint
	parts := strings.Split(rule, ":")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) < 2 || parts[0] == "" {
		return c, fmt.Errorf("constraint rule %q: expected type:bone[:args...]", rule)
	}
	c.Type = strings.ToLower(parts[0])
	c.Bone = parts[1]
	if c.Bone == "" {
		return c, fmt.Errorf("constraint rule %q: bone name is required", rule)
	}

	switch c.Type {
	case ConstraintCopyLocation:
		if len(parts) < 3 || len(parts) > 7 {
			return c, fmt.Errorf("copy_location rule %q: want copy_location:bone:target[:influence[:axes[:space[:offset]]]]", rule)
		}
		if pos, ok := parseVec3CSV(parts[2]); ok {
			c.TargetPos = &pos
		} else {
			c.Target = parts[2]
		}
		if len(parts) >= 4 && parts[3] != "" {
			inf, err := parseFiniteFloat("influence", parts[3])
			if err != nil {
				return c, err
			}
			c.Influence = &inf
		}
		if len(parts) >= 5 && parts[4] != "" {
			c.Axes = strings.ToLower(parts[4])
		}
		if len(parts) >= 6 && parts[5] != "" {
			c.Space = strings.ToLower(parts[5])
		}
		if len(parts) == 7 && parts[6] != "" {
			switch strings.ToLower(parts[6]) {
			case "offset", "true", "1":
				c.UseOffset = true
			case "false", "0":
				c.UseOffset = false
			default:
				return c, fmt.Errorf("copy_location rule %q: invalid offset flag %q", rule, parts[6])
			}
		}

	case ConstraintCopyRotation:
		if len(parts) < 3 || len(parts) > 5 {
			return c, fmt.Errorf("copy_rotation rule %q: want copy_rotation:bone:target[:influence[:space]]", rule)
		}
		c.Target = parts[2]
		if len(parts) >= 4 && parts[3] != "" {
			inf, err := parseFiniteFloat("influence", parts[3])
			if err != nil {
				return c, err
			}
			c.Influence = &inf
		}
		if len(parts) == 5 && parts[4] != "" {
			c.Space = strings.ToLower(parts[4])
		}

	case ConstraintCopyScale:
		if len(parts) < 3 || len(parts) > 6 {
			return c, fmt.Errorf("copy_scale rule %q: want copy_scale:bone:target[:influence[:axes[:space]]]", rule)
		}
		c.Target = parts[2]
		if len(parts) >= 4 && parts[3] != "" {
			inf, err := parseFiniteFloat("influence", parts[3])
			if err != nil {
				return c, err
			}
			c.Influence = &inf
		}
		if len(parts) >= 5 && parts[4] != "" {
			c.Axes = strings.ToLower(parts[4])
		}
		if len(parts) == 6 && parts[5] != "" {
			c.Space = strings.ToLower(parts[5])
		}

	case ConstraintLimitRotation:
		if len(parts) < 3 || len(parts) > 4 {
			return c, fmt.Errorf("limit_rotation rule %q: want limit_rotation:bone:minX,maxX,minY,maxY,minZ,maxZ[:influence]", rule)
		}
		lim, err := animbvh.ParseRotLimits(parts[2])
		if err != nil {
			return c, err
		}
		minV := [3]float64{lim[0], lim[2], lim[4]}
		maxV := [3]float64{lim[1], lim[3], lim[5]}
		c.Min, c.Max = &minV, &maxV
		if len(parts) == 4 && parts[3] != "" {
			inf, err := parseFiniteFloat("influence", parts[3])
			if err != nil {
				return c, err
			}
			c.Influence = &inf
		}

	case ConstraintDampedTrack:
		if len(parts) < 3 || len(parts) > 5 {
			return c, fmt.Errorf("damped_track rule %q: want damped_track:bone:target[:aimAxis[:influence]]", rule)
		}
		if pos, ok := parseVec3CSV(parts[2]); ok {
			c.TargetPos = &pos
		} else {
			c.Target = parts[2]
		}
		if len(parts) == 4 && parts[3] != "" {
			if _, ok := parseSignedAxis(parts[3]); ok {
				c.AimAxis = strings.ToLower(parts[3])
			} else if inf, err := parseFiniteFloat("influence", parts[3]); err == nil {
				c.Influence = &inf
			} else {
				return c, fmt.Errorf("damped_track rule %q: invalid aimAxis or influence %q", rule, parts[3])
			}
		} else if len(parts) == 5 {
			if parts[3] != "" {
				c.AimAxis = strings.ToLower(parts[3])
			}
			if parts[4] != "" {
				inf, err := parseFiniteFloat("influence", parts[4])
				if err != nil {
					return c, err
				}
				c.Influence = &inf
			}
		}

	case ConstraintTrackTo:
		if len(parts) < 3 || len(parts) > 6 {
			return c, fmt.Errorf("track_to rule %q: want track_to:bone:target[:aimAxis[:upAxis[:influence]]]", rule)
		}
		if pos, ok := parseVec3CSV(parts[2]); ok {
			c.TargetPos = &pos
		} else {
			c.Target = parts[2]
		}
		if len(parts) >= 4 && parts[3] != "" {
			if len(parts) == 4 {
				if _, ok := parseSignedAxis(parts[3]); ok {
					c.AimAxis = strings.ToLower(parts[3])
				} else if inf, err := parseFiniteFloat("influence", parts[3]); err == nil {
					c.Influence = &inf
				} else {
					return c, fmt.Errorf("track_to rule %q: invalid aimAxis or influence %q", rule, parts[3])
				}
			} else {
				c.AimAxis = strings.ToLower(parts[3])
			}
		}
		if len(parts) >= 5 && parts[4] != "" {
			if len(parts) == 5 {
				if _, ok := parseSignedAxis(parts[4]); ok {
					c.UpAxis = strings.ToLower(parts[4])
				} else if inf, err := parseFiniteFloat("influence", parts[4]); err == nil {
					c.Influence = &inf
				} else {
					return c, fmt.Errorf("track_to rule %q: invalid upAxis or influence %q", rule, parts[4])
				}
			} else {
				c.UpAxis = strings.ToLower(parts[4])
			}
		}
		if len(parts) == 6 && parts[5] != "" {
			inf, err := parseFiniteFloat("influence", parts[5])
			if err != nil {
				return c, err
			}
			c.Influence = &inf
		}

	case ConstraintFloor:
		if len(parts) < 2 || len(parts) > 5 {
			return c, fmt.Errorf("floor rule %q: want floor:bone[:offset[:axis[:influence]]]", rule)
		}
		if len(parts) >= 3 && parts[2] != "" {
			off, err := parseFiniteFloat("offset", parts[2])
			if err != nil {
				return c, err
			}
			c.FloorOffset = off
		}
		if len(parts) >= 4 && parts[3] != "" {
			c.FloorAxis = strings.ToLower(parts[3])
		}
		if len(parts) == 5 && parts[4] != "" {
			inf, err := parseFiniteFloat("influence", parts[4])
			if err != nil {
				return c, err
			}
			c.Influence = &inf
		}

	case ConstraintTwoBoneIK:
		if len(parts) < 3 || len(parts) > 6 {
			return c, fmt.Errorf("two_bone_ik rule %q: want two_bone_ik:bone:target|x,y,z[:pole|x,y,z[:influence[:poleAngle]]]", rule)
		}
		if pos, ok := parseVec3CSV(parts[2]); ok {
			c.TargetPos = &pos
		} else {
			c.Target = parts[2]
		}
		if len(parts) >= 4 && parts[3] != "" {
			if pos, ok := parseVec3CSV(parts[3]); ok {
				c.PolePos = &pos
			} else if len(parts) == 4 {
				if inf, err := parseFiniteFloat("influence", parts[3]); err == nil {
					c.Influence = &inf
				} else {
					c.Pole = parts[3]
				}
			} else {
				c.Pole = parts[3]
			}
		}
		if len(parts) >= 5 && parts[4] != "" {
			inf, err := parseFiniteFloat("influence", parts[4])
			if err != nil {
				return c, err
			}
			c.Influence = &inf
		}
		if len(parts) == 6 && parts[5] != "" {
			ang, err := parseFiniteFloat("poleAngle", parts[5])
			if err != nil {
				return c, err
			}
			c.PoleAngle = ang
		}

	default:
		if isBlenderConstraint(c.Type) {
			return c, parseBlenderConstraintRule(rule, parts, &c)
		}
		return c, fmt.Errorf("unknown constraint type %q (want %s)", c.Type, constraintTypeList)
	}
	return c, nil
}

// resolvedConstraint is a validated constraint bound to rig joint indices.
type resolvedConstraint struct {
	typ              string
	bone             int
	target           int // -1 when TargetPos is used or not applicable
	targetPos        *math3d.Vec3
	space            string
	useX, useY, useZ bool
	useOffset        bool
	floorOffset      float32
	floorAxis        math3d.Vec3
	influence        float32
	minDeg           [3]float64
	maxDeg           [3]float64
	aimAxis          math3d.Vec3
	upAxis           math3d.Vec3
	worldUp          math3d.Vec3
	upper            int
	lower            int
	end              int
	pole             int // -1 when PolePos or default pole is used
	polePos          *math3d.Vec3
	poleAngle        float32
	blender          *blenderConstraint // state of the constraints beyond the original eight
}

// ApplyConstraints evaluates o.Constraints in stack order on every sampled frame of o.Clip and bakes the resulting glTF animation.
func ApplyConstraints(doc *gltf.Document, o ConstrainOptions) (scenecore4.GLBNodeAnimation, ConstrainReport, error) {
	rep := ConstrainReport{
		Source:      o.Clip,
		Constraints: len(o.Constraints),
	}
	var none scenecore4.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip constrain: fps must be positive")
	}
	if len(o.Constraints) == 0 {
		return none, rep, errors.New("clip constrain: specify at least one constraint via -constraints or -rule")
	}
	ai := animcore.FindClipIndex(doc, o.Clip)
	if ai < 0 {
		return none, rep, diag.Usagef("clip constrain: the model has no clip %q (it has %v)", o.Clip, animcore.AvailableClipNames(doc))
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip constrain: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	bm := o.Map
	if bm == nil {
		bm = animcore.InferredBoneMap(doc, rig)
	}

	resolved := make([]resolvedConstraint, len(o.Constraints))
	affected := make([]bool, rig.JointCount())
	for i, c := range o.Constraints {
		rc, err := resolveConstraint(rp, bm, doc, c)
		if err != nil {
			return none, rep, fmt.Errorf("clip constrain: constraint[%d] (%s): %w", i, c.Type, err)
		}
		resolved[i] = rc
		if rc.typ == ConstraintTwoBoneIK {
			affected[rc.upper] = true
			affected[rc.lower] = true
			affected[rc.end] = true
		} else {
			affected[rc.bone] = true
		}
	}
	for j, ok := range affected {
		if ok {
			if name := rig.BoneName(j); name != "" {
				rep.AffectedBones = append(rep.AffectedBones, name)
			}
		}
	}

	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip constrain: %w", err)
	}
	player.SetLoop(false)
	srcClip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, rep, fmt.Errorf("clip constrain: %w", err)
	}

	dur := player.Duration().Seconds()
	if dur <= 0 {
		return none, rep, fmt.Errorf("clip constrain: %q has no length", o.Clip)
	}

	// child_of's set inverse reads the target as the stack before it leaves it at the inverse frame.
	for i, rc := range resolved {
		if rc.blender == nil || !rc.blender.setInverse {
			continue
		}
		t := min(dur, max(0, float64(rc.blender.inverseFrame)/float64(o.FPS)))
		player.Seek(time.Duration(math.Round(t * float64(time.Second))))
		local := slices.Clone(player.LocalTransforms())
		for _, prev := range resolved[:i] {
			evaluateConstraintAt(rp, local, prev, t/dur)
		}
		setChildOfInverse(rp.Globals(local), rc)
	}

	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, o.FPS)}
	c.Frames = make([][]math3d.Transform, len(c.Times))
	for k, t := range c.Times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		local := slices.Clone(player.LocalTransforms())
		for _, rc := range resolved {
			evaluateConstraintAt(rp, local, rc, min(1, max(0, t/dur)))
		}
		c.Frames[k] = local
	}

	an := rp.Animation("", c)
	// Preserve morph target weight channels from the source clip.
	animbvh.SampleMorphsForCurve(&an, doc, ai, c.Times, false, 0, 0)

	// Preserve clip events.
	for _, ev := range srcClip.Events {
		t := float64(ev.Time)
		if t >= -1e-6 && t <= dur+1e-6 {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scenecore2.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, animcore.GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	rep.Duration, rep.Frames = animcore.R6(dur), len(c.Times)
	return an, rep, nil
}

func resolveConstraint(rp *animclipedit.RigPose, bm *anim3d.BoneMap, doc *gltf.Document, c BoneConstraint) (resolvedConstraint, error) {
	typ := strings.ToLower(strings.TrimSpace(c.Type))
	rc := resolvedConstraint{
		typ:    typ,
		bone:   -1,
		target: -1,
		upper:  -1,
		lower:  -1,
		end:    -1,
		pole:   -1,
	}

	inf := 1.0
	if c.Influence != nil {
		inf = *c.Influence
	}
	if math.IsNaN(inf) || math.IsInf(inf, 0) || inf < 0 || inf > 1 {
		return rc, fmt.Errorf("influence must be in [0, 1], got %g", inf)
	}
	rc.influence = float32(inf)

	boneName := strings.TrimSpace(c.Bone)
	if typ == ConstraintTwoBoneIK && boneName == "" && strings.TrimSpace(c.End) != "" {
		boneName = strings.TrimSpace(c.End)
	}
	if boneName == "" {
		return rc, errors.New("bone is required")
	}
	bIdx, ok := animcore.FindRigBone(rp.Rig, bm, boneName)
	if !ok {
		return rc, fmt.Errorf("unknown bone %q (available: %v)", boneName, animcore.RigBones(rp.Rig))
	}
	rc.bone = bIdx

	resolveTargetBone := func() error {
		tName := strings.TrimSpace(c.Target)
		if tName == "" {
			return errors.New("target bone is required")
		}
		tIdx, ok := animcore.FindRigBone(rp.Rig, bm, tName)
		if !ok {
			return fmt.Errorf("unknown target bone %q (available: %v)", tName, animcore.RigBones(rp.Rig))
		}
		rc.target = tIdx
		return nil
	}
	resolveTargetOrPos := func() error {
		if c.TargetPos != nil {
			v, err := vec3FromArray(*c.TargetPos, "targetPos")
			if err != nil {
				return err
			}
			rc.targetPos = &v
			return nil
		}
		return resolveTargetBone()
	}
	resolveSpace := func() error {
		sp := strings.ToLower(strings.TrimSpace(c.Space))
		if sp == "" {
			sp = ConstraintSpaceWorld
		}
		if sp != ConstraintSpaceWorld && sp != ConstraintSpaceLocal {
			return fmt.Errorf("space must be world or local, got %q", c.Space)
		}
		rc.space = sp
		return nil
	}

	switch typ {
	case ConstraintCopyLocation:
		if err := resolveTargetOrPos(); err != nil {
			return rc, err
		}
		if err := resolveSpace(); err != nil {
			return rc, err
		}
		var err error
		rc.useX, rc.useY, rc.useZ, err = parseAxesMask(c.Axes)
		if err != nil {
			return rc, err
		}
		rc.useOffset = c.UseOffset

	case ConstraintCopyRotation:
		if err := resolveTargetBone(); err != nil {
			return rc, err
		}
		if err := resolveSpace(); err != nil {
			return rc, err
		}

	case ConstraintCopyScale:
		if err := resolveTargetBone(); err != nil {
			return rc, err
		}
		if err := resolveSpace(); err != nil {
			return rc, err
		}
		var err error
		rc.useX, rc.useY, rc.useZ, err = parseAxesMask(c.Axes)
		if err != nil {
			return rc, err
		}

	case ConstraintLimitRotation:
		if c.Min == nil && c.Max == nil {
			return rc, errors.New("limit_rotation requires min and/or max Euler XYZ bounds in degrees")
		}
		rc.minDeg = [3]float64{-180, -180, -180}
		rc.maxDeg = [3]float64{180, 180, 180}
		if c.Min != nil {
			rc.minDeg = *c.Min
		}
		if c.Max != nil {
			rc.maxDeg = *c.Max
		}
		for axis := range 3 {
			if math.IsNaN(rc.minDeg[axis]) || math.IsInf(rc.minDeg[axis], 0) || math.IsNaN(rc.maxDeg[axis]) || math.IsInf(rc.maxDeg[axis], 0) {
				return rc, errors.New("limit_rotation bounds must be finite")
			}
			if rc.minDeg[axis] > rc.maxDeg[axis] {
				return rc, fmt.Errorf("limit_rotation min (%g) > max (%g) on axis %d", rc.minDeg[axis], rc.maxDeg[axis], axis)
			}
		}

	case ConstraintDampedTrack:
		if err := resolveTargetOrPos(); err != nil {
			return rc, err
		}
		aimStr := strings.ToLower(strings.TrimSpace(c.AimAxis))
		if aimStr == "" {
			aimStr = "+y"
		}
		aim, ok := parseSignedAxis(aimStr)
		if !ok {
			return rc, fmt.Errorf("invalid aimAxis %q (want +x, -x, +y, -y, +z or -z)", c.AimAxis)
		}
		rc.aimAxis = aim

	case ConstraintTrackTo:
		if err := resolveTargetOrPos(); err != nil {
			return rc, err
		}
		aimStr := strings.ToLower(strings.TrimSpace(c.AimAxis))
		if aimStr == "" {
			aimStr = "+y"
		}
		aim, ok := parseSignedAxis(aimStr)
		if !ok {
			return rc, fmt.Errorf("invalid aimAxis %q (want +x, -x, +y, -y, +z or -z)", c.AimAxis)
		}
		upStr := strings.ToLower(strings.TrimSpace(c.UpAxis))
		if upStr == "" {
			if math.Abs(float64(aim.Y)) > 0.5 {
				upStr = "+z"
			} else {
				upStr = "+y"
			}
		}
		up, ok := parseSignedAxis(upStr)
		if !ok {
			return rc, fmt.Errorf("invalid upAxis %q (want +x, -x, +y, -y, +z or -z)", c.UpAxis)
		}
		if math.Abs(float64(aim.Dot(up))) > 0.99 {
			return rc, fmt.Errorf("track_to aimAxis %q and upAxis %q must not be parallel", aimStr, upStr)
		}
		rc.aimAxis = aim
		rc.upAxis = up
		rc.worldUp = math3d.Vec3{Y: 1}
		if c.WorldUp != nil {
			wu, err := vec3FromArray(*c.WorldUp, "worldUp")
			if err != nil {
				return rc, err
			}
			if wu.LenSq() < 1e-12 {
				return rc, errors.New("worldUp must be non-zero")
			}
			rc.worldUp = wu.Norm()
		}

	case ConstraintFloor:
		if math.IsNaN(c.FloorOffset) || math.IsInf(c.FloorOffset, 0) {
			return rc, errors.New("floor offset must be finite")
		}
		rc.floorOffset = float32(c.FloorOffset)
		axisStr := strings.ToLower(strings.TrimSpace(c.FloorAxis))
		if axisStr == "" {
			axisStr = strings.ToLower(strings.TrimSpace(c.Axes))
		}
		if axisStr == "" {
			axisStr = "+y"
		}
		ax, ok := parseSignedAxis(axisStr)
		if !ok {
			return rc, fmt.Errorf("invalid floorAxis %q (want +x, -x, +y, -y, +z or -z)", axisStr)
		}
		rc.floorAxis = ax

	case ConstraintTwoBoneIK:
		if err := resolveTargetOrPos(); err != nil {
			return rc, err
		}
		endIdx := rc.bone
		if strings.TrimSpace(c.End) != "" {
			idx, ok := animcore.FindRigBone(rp.Rig, bm, strings.TrimSpace(c.End))
			if !ok {
				return rc, fmt.Errorf("unknown end bone %q", c.End)
			}
			endIdx = idx
		}
		var lowerIdx int
		if strings.TrimSpace(c.Lower) != "" {
			idx, ok := animcore.FindRigBone(rp.Rig, bm, strings.TrimSpace(c.Lower))
			if !ok {
				return rc, fmt.Errorf("unknown lower bone %q", c.Lower)
			}
			lowerIdx = idx
		} else {
			lowerIdx = rp.Parents[endIdx]
			if lowerIdx < 0 {
				return rc, fmt.Errorf("two_bone_ik: bone %q has no parent for lower joint", rp.Rig.BoneName(endIdx))
			}
		}
		var upperIdx int
		if strings.TrimSpace(c.Upper) != "" {
			idx, ok := animcore.FindRigBone(rp.Rig, bm, strings.TrimSpace(c.Upper))
			if !ok {
				return rc, fmt.Errorf("unknown upper bone %q", c.Upper)
			}
			upperIdx = idx
		} else {
			upperIdx = rp.Parents[lowerIdx]
			if upperIdx < 0 {
				return rc, fmt.Errorf("two_bone_ik: bone %q has no grandparent for upper joint", rp.Rig.BoneName(endIdx))
			}
		}
		if !rp.Rig.IsDescendant(upperIdx, lowerIdx) || !rp.Rig.IsDescendant(lowerIdx, endIdx) {
			return rc, fmt.Errorf("two_bone_ik: %q -> %q -> %q must form a descendant chain", rp.Rig.BoneName(upperIdx), rp.Rig.BoneName(lowerIdx), rp.Rig.BoneName(endIdx))
		}
		rc.upper, rc.lower, rc.end = upperIdx, lowerIdx, endIdx
		if c.PolePos != nil {
			v, err := vec3FromArray(*c.PolePos, "polePos")
			if err != nil {
				return rc, err
			}
			rc.polePos = &v
		} else if strings.TrimSpace(c.Pole) != "" {
			pIdx, ok := animcore.FindRigBone(rp.Rig, bm, strings.TrimSpace(c.Pole))
			if !ok {
				return rc, fmt.Errorf("unknown pole bone %q", c.Pole)
			}
			rc.pole = pIdx
		}
		if math.IsNaN(c.PoleAngle) || math.IsInf(c.PoleAngle, 0) {
			return rc, errors.New("poleAngle must be finite")
		}
		rc.poleAngle = float32(c.PoleAngle * math.Pi / 180.0)

	default:
		if isBlenderConstraint(typ) {
			bc, err := resolveBlenderConstraint(rp, bm, doc, c, &rc, resolveTargetOrPos, resolveSpace)
			if err != nil {
				return rc, err
			}
			rc.blender = bc
			return rc, nil
		}
		return rc, fmt.Errorf("unknown constraint type %q (want %s)", c.Type, constraintTypeList)
	}
	return rc, nil
}

// evaluateConstraint mutates local in place for a single constraint on one frame.
func evaluateConstraint(rp *animclipedit.RigPose, local []math3d.Transform, rc resolvedConstraint) {
	w := rc.influence
	if w <= 0 {
		return
	}
	g := rp.Globals(local)

	switch rc.typ {
	case ConstraintCopyLocation:
		if rc.space == ConstraintSpaceLocal {
			orig := local[rc.bone].Pos
			var tp math3d.Vec3
			if rc.targetPos != nil {
				tp = *rc.targetPos
			} else {
				tp = local[rc.target].Pos
			}
			if rc.useOffset {
				tp = tp.Add(orig)
			}
			out := orig
			if rc.useX {
				out.X = math3d.Lerp(orig.X, tp.X, w)
			}
			if rc.useY {
				out.Y = math3d.Lerp(orig.Y, tp.Y, w)
			}
			if rc.useZ {
				out.Z = math3d.Lerp(orig.Z, tp.Z, w)
			}
			local[rc.bone].Pos = out
		} else {
			orig := g[rc.bone].Pos
			var tp math3d.Vec3
			if rc.targetPos != nil {
				tp = *rc.targetPos
			} else {
				tp = g[rc.target].Pos
			}
			if rc.useOffset {
				tp = tp.Add(orig)
			}
			out := orig
			if rc.useX {
				out.X = math3d.Lerp(orig.X, tp.X, w)
			}
			if rc.useY {
				out.Y = math3d.Lerp(orig.Y, tp.Y, w)
			}
			if rc.useZ {
				out.Z = math3d.Lerp(orig.Z, tp.Z, w)
			}
			local[rc.bone].Pos = rp.ParentG(g, rc.bone).Inverse().TransformPoint(out)
		}

	case ConstraintCopyRotation:
		if rc.space == ConstraintSpaceLocal {
			local[rc.bone].Rot = slerpShort(local[rc.bone].Rot, local[rc.target].Rot, w)
		} else {
			desiredWorld := slerpShort(g[rc.bone].Rot, g[rc.target].Rot, w)
			local[rc.bone].Rot = rp.ParentG(g, rc.bone).Rot.Inverse().Mul(desiredWorld).Norm()
		}

	case ConstraintCopyScale:
		if rc.space == ConstraintSpaceLocal {
			orig := local[rc.bone].Scale
			tp := local[rc.target].Scale
			out := orig
			if rc.useX {
				out.X = math3d.Lerp(orig.X, tp.X, w)
			}
			if rc.useY {
				out.Y = math3d.Lerp(orig.Y, tp.Y, w)
			}
			if rc.useZ {
				out.Z = math3d.Lerp(orig.Z, tp.Z, w)
			}
			local[rc.bone].Scale = out
		} else {
			orig := g[rc.bone].Scale
			tp := g[rc.target].Scale
			desiredWorld := orig
			if rc.useX {
				desiredWorld.X = math3d.Lerp(orig.X, tp.X, w)
			}
			if rc.useY {
				desiredWorld.Y = math3d.Lerp(orig.Y, tp.Y, w)
			}
			if rc.useZ {
				desiredWorld.Z = math3d.Lerp(orig.Z, tp.Z, w)
			}
			ps := rp.ParentG(g, rc.bone).Scale
			local[rc.bone].Scale = math3d.Vec3{
				X: safeScaleDiv(desiredWorld.X, ps.X, local[rc.bone].Scale.X),
				Y: safeScaleDiv(desiredWorld.Y, ps.Y, local[rc.bone].Scale.Y),
				Z: safeScaleDiv(desiredWorld.Z, ps.Z, local[rc.bone].Scale.Z),
			}
		}

	case ConstraintLimitRotation:
		const rad2deg = 180.0 / math.Pi
		const deg2rad = math.Pi / 180.0
		orig := local[rc.bone].Rot.Norm()
		rx, ry, rz := orig.ToEulerXYZ()
		dx := min(rc.maxDeg[0], max(rc.minDeg[0], float64(rx)*rad2deg))
		dy := min(rc.maxDeg[1], max(rc.minDeg[1], float64(ry)*rad2deg))
		dz := min(rc.maxDeg[2], max(rc.minDeg[2], float64(rz)*rad2deg))
		clamped := math3d.QuatFromEulerXYZ(float32(dx*deg2rad), float32(dy*deg2rad), float32(dz*deg2rad)).Norm()
		local[rc.bone].Rot = slerpShort(orig, clamped, w)

	case ConstraintDampedTrack:
		targetPos := constraintTargetPos(g, rc)
		toTarget := targetPos.Sub(g[rc.bone].Pos)
		if toTarget.LenSq() < 1e-12 {
			return
		}
		origWorld := g[rc.bone].Rot.Norm()
		curAim := origWorld.RotateVec3(rc.aimAxis)
		delta := animcore.QuatFromTo(curAim, toTarget)
		desiredWorld := delta.Mul(origWorld).Norm()
		blendedWorld := slerpShort(origWorld, desiredWorld, w)
		local[rc.bone].Rot = rp.ParentG(g, rc.bone).Rot.Inverse().Mul(blendedWorld).Norm()

	case ConstraintTrackTo:
		targetPos := constraintTargetPos(g, rc)
		toTarget := targetPos.Sub(g[rc.bone].Pos)
		if toTarget.LenSq() < 1e-12 {
			return
		}
		origWorld := g[rc.bone].Rot.Norm()
		w1 := toTarget.Norm()
		projUp := rc.worldUp.Sub(w1.Scale(rc.worldUp.Dot(w1)))
		if projUp.LenSq() < 1e-10 {
			curUp := origWorld.RotateVec3(rc.upAxis)
			projUp = curUp.Sub(w1.Scale(curUp.Dot(w1)))
		}
		if projUp.LenSq() < 1e-10 {
			fallback := math3d.Vec3{X: 1}
			if math.Abs(float64(w1.X)) > 0.9 {
				fallback = math3d.Vec3{Z: 1}
			}
			projUp = fallback.Sub(w1.Scale(fallback.Dot(w1)))
		}
		w2 := projUp.Norm()
		w3 := w1.Cross(w2).Norm()
		l1 := rc.aimAxis
		l2 := rc.upAxis
		l3 := l1.Cross(l2)
		// R = W * L^T maps local basis (l1, l2, l3) to world basis (w1, w2, w3) with det(R) = +1.
		wMat := math3d.Mat3FromCols(w1, w2, w3)
		lMat := math3d.Mat3FromCols(l1, l2, l3)
		desiredWorld := math3d.QuatFromMat3(wMat.Mul(lMat.Transpose())).Norm()
		blendedWorld := slerpShort(origWorld, desiredWorld, w)
		local[rc.bone].Rot = rp.ParentG(g, rc.bone).Rot.Inverse().Mul(blendedWorld).Norm()

	case ConstraintFloor:
		p := g[rc.bone].Pos
		h := p.Dot(rc.floorAxis)
		if h < rc.floorOffset {
			clamped := p.Add(rc.floorAxis.Scale(rc.floorOffset - h))
			finalWorld := p.Lerp(clamped, w)
			local[rc.bone].Pos = rp.ParentG(g, rc.bone).Inverse().TransformPoint(finalWorld)
		}

	case ConstraintTwoBoneIK:
		u := g[rc.upper].Pos
		k := g[rc.lower].Pos
		f := g[rc.end].Pos
		targetPos := constraintTargetPos(g, rc)
		polePos := resolveIKPole(g, rc, u, k, f, targetPos)
		_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, k, f, targetPos, polePos)
		rRoot := slerpShort(math3d.QuatIdentity(), rootRot, w)
		rMid := slerpShort(math3d.QuatIdentity(), midRot, w)
		origUpperWorld := g[rc.upper].Rot.Norm()
		origLowerWorld := g[rc.lower].Rot.Norm()
		upperWorld := rRoot.Mul(origUpperWorld).Norm()
		local[rc.upper].Rot = rp.ParentG(g, rc.upper).Rot.Inverse().Mul(upperWorld).Norm()
		g = rp.Globals(local)
		lowerWorld := rMid.Mul(rRoot).Mul(origLowerWorld).Norm()
		local[rc.lower].Rot = rp.ParentG(g, rc.lower).Rot.Inverse().Mul(lowerWorld).Norm()
	}
}

func resolveIKPole(g []math3d.Transform, rc resolvedConstraint, u, k, f, targetPos math3d.Vec3) math3d.Vec3 {
	var pole math3d.Vec3
	switch {
	case rc.polePos != nil:
		pole = *rc.polePos
	case rc.pole >= 0:
		pole = g[rc.pole].Pos
	default:
		// Derive pole from current hinge bend plane; fall back to +Z when the chain is straight.
		uf := f.Sub(u)
		uk := k.Sub(u)
		var bend math3d.Vec3
		if uf.LenSq() > 1e-12 {
			ufDir := uf.Norm()
			bend = uk.Sub(ufDir.Scale(uk.Dot(ufDir)))
		}
		if bend.LenSq() > 1e-10 {
			pole = k.Add(bend.Norm())
		} else {
			pole = k.Add(math3d.Vec3{Z: 1})
		}
	}
	if rc.poleAngle != 0 {
		axis := targetPos.Sub(u)
		if axis.LenSq() > 1e-12 {
			q := math3d.QuatFromAxisAngle(axis.Norm(), rc.poleAngle)
			pole = u.Add(q.RotateVec3(pole.Sub(u)))
		}
	}
	return pole
}

func constraintTargetPos(g []math3d.Transform, rc resolvedConstraint) math3d.Vec3 {
	if rc.targetPos != nil {
		return *rc.targetPos
	}
	return g[rc.target].Pos
}

func slerpShort(a, b math3d.Quat, w float32) math3d.Quat {
	a, b = a.Norm(), b.Norm()
	if a.Dot(b) < 0 {
		b = math3d.Quat{X: -b.X, Y: -b.Y, Z: -b.Z, W: -b.W}
	}
	return a.Slerp(b, w).Norm()
}

func safeScaleDiv(num, den, fallback float32) float32 {
	if math.Abs(float64(den)) < 1e-8 {
		return fallback
	}
	return num / den
}

func parseSignedAxis(s string) (math3d.Vec3, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "+x", "x":
		return math3d.Vec3{X: 1}, true
	case "-x":
		return math3d.Vec3{X: -1}, true
	case "+y", "y":
		return math3d.Vec3{Y: 1}, true
	case "-y":
		return math3d.Vec3{Y: -1}, true
	case "+z", "z":
		return math3d.Vec3{Z: 1}, true
	case "-z":
		return math3d.Vec3{Z: -1}, true
	default:
		return math3d.Vec3{}, false
	}
}

func parseAxesMask(s string) (x, y, z bool, err error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "all" {
		return true, true, true, nil
	}
	for _, r := range s {
		switch r {
		case 'x':
			x = true
		case 'y':
			y = true
		case 'z':
			z = true
		case ',', ' ':
		default:
			return false, false, false, fmt.Errorf("invalid axes %q (want a combination of x, y, z)", s)
		}
	}
	if !x && !y && !z {
		return false, false, false, fmt.Errorf("invalid axes %q (want at least one of x, y, z)", s)
	}
	return x, y, z, nil
}

func parseVec3CSV(s string) ([3]float64, bool) {
	var out [3]float64
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return out, false
		}
		out[i] = v
	}
	return out, true
}

func parseFiniteFloat(name, s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid %s %q", name, s)
	}
	return v, nil
}

func vec3FromArray(a [3]float64, name string) (math3d.Vec3, error) {
	for _, v := range a {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return math3d.Vec3{}, fmt.Errorf("%s must contain finite numbers", name)
		}
	}
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}, nil
}
