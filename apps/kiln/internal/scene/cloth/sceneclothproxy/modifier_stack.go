package sceneclothproxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothstack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelaplaciandeform"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvtransform"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

const (
	MaskSphere scenecore2.MaskType = "sphere"
	MaskBox    scenecore2.MaskType = "box"
	MaskHeight scenecore2.MaskType = "height"
	MaskSlope  scenecore2.MaskType = "slope"
	MaskRadial scenecore2.MaskType = "radial"
)

// MaskRef references a named vertex group in ModifierStackSpec.VertexGroups, an attribute an earlier attribute step captured (attr:<name>), or defines an inline MaskSpec.
type MaskRef struct {
	Group     string
	Attribute string
	Inline    *scenecore5.MaskSpec
}

// IsSet reports whether a named group, attribute or inline mask is configured.
func (r MaskRef) IsSet() bool {
	return strings.TrimSpace(r.Group) != "" || r.Attribute != "" || r.Inline != nil
}

// Label returns the group name for named masks, attr:<name> for attribute masks, "(inline)" for inline masks, or "" when unset.
func (r MaskRef) Label() string {
	if g := strings.TrimSpace(r.Group); g != "" {
		return g
	}
	if r.Attribute != "" {
		return attrMaskPrefix + r.Attribute
	}
	if r.Inline != nil {
		return "(inline)"
	}
	return ""
}

// UnmarshalYAML decodes either a scalar group name, a scalar attr:<name> or an inline MaskSpec mapping with strict field checking.
func (r *MaskRef) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var name string
		if err := value.Decode(&name); err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		*r = MaskRef{Group: name}
		if attr, ok := strings.CutPrefix(name, attrMaskPrefix); ok {
			attr = strings.TrimSpace(attr)
			if !attrNameRE.MatchString(attr) {
				return fmt.Errorf("mask %q must name an attribute after attr:", name)
			}
			*r = MaskRef{Attribute: attr}
		}
		return nil
	case yaml.MappingNode:
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		if err := enc.Encode(value); err != nil {
			return err
		}
		_ = enc.Close()
		var spec scenecore5.MaskSpec
		dec := yaml.NewDecoder(&buf)
		dec.KnownFields(true)
		if err := dec.Decode(&spec); err != nil {
			return err
		}
		*r = MaskRef{Inline: &spec}
		return nil
	default:
		return fmt.Errorf("mask must be a vertex group name, attr:<name> or inline mask mapping")
	}
}

// IsZero reports whether the reference is unset, so omitempty leaves it out.
func (r MaskRef) IsZero() bool { return !r.IsSet() }

// MarshalYAML encodes the reference the way UnmarshalYAML reads it, so a stack file round-trips.
func (r MaskRef) MarshalYAML() (any, error) {
	switch {
	case r.Inline != nil:
		return r.Inline, nil
	case r.Attribute != "":
		return attrMaskPrefix + r.Attribute, nil
	default:
		return r.Group, nil
	}
}

// OffsetValue decodes either a scalar float64 (for wave, shrinkwrap, solidify) or a 3-vector [x, y, z] (for array).
type OffsetValue struct {
	Set    bool
	Scalar float64
	IsVec  bool
	Vec    [3]float64
}

// UnmarshalYAML decodes a scalar float64 or a 3-element float64 sequence into OffsetValue.
func (o *OffsetValue) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var v float64
		if err := value.Decode(&v); err != nil {
			return err
		}
		o.Set = true
		o.IsVec = false
		o.Scalar = v
		return nil
	case yaml.SequenceNode:
		var v [3]float64
		if err := value.Decode(&v); err != nil {
			return err
		}
		o.Set = true
		o.IsVec = true
		o.Vec = v
		return nil
	default:
		return fmt.Errorf("offset must be a number or [x, y, z] vector")
	}
}

// IsZero reports whether the offset is unset, so omitempty leaves it out.
func (o OffsetValue) IsZero() bool { return !o.Set }

// MarshalYAML encodes the offset as the scalar or vector it was read from.
func (o OffsetValue) MarshalYAML() (any, error) {
	if o.IsVec {
		return o.Vec, nil
	}
	return o.Scalar, nil
}

// ModifierType identifies a modifier step in ModifierStackSpec.
type ModifierType string

const (
	ModWeld           ModifierType = "weld"
	ModMirror         ModifierType = "mirror"
	ModSubdivide      ModifierType = "subdivide"
	ModSmooth         ModifierType = "smooth"
	ModTaper          ModifierType = "taper"
	ModTwist          ModifierType = "twist"
	ModBend           ModifierType = "bend"
	ModShear          ModifierType = "shear"
	ModStretch        ModifierType = "stretch"
	ModCast           ModifierType = "cast"
	ModWave           ModifierType = "wave"
	ModDisplace       ModifierType = "displace"
	ModShrinkwrap     ModifierType = "shrinkwrap"
	ModSolidify       ModifierType = "solidify"
	ModArray          ModifierType = "array"
	ModDecimate       ModifierType = "decimate"
	ModEdgeSplit      ModifierType = "edge_split"
	ModWeightedNormal ModifierType = "weighted_normal"
	ModUVProject      ModifierType = "uv_project"
	ModUVWarp         ModifierType = "uv_warp"
	ModVColor         ModifierType = "vcolor"
	ModLattice        ModifierType = "lattice"
	ModVWeight        ModifierType = "vweight"
	ModLaplacian      ModifierType = "laplacian"
	ModWarp           ModifierType = "warp"

	// The engine steps run a standalone command's engine through the StepEngine the caller passes.
	ModBoolean      ModifierType = "boolean"
	ModBevel        ModifierType = "bevel"
	ModRemesh       ModifierType = "remesh"
	ModWireframe    ModifierType = "wireframe"
	ModCatmullClark ModifierType = "catmull_clark"
	ModScatter      ModifierType = "scatter"

	// ModAttribute captures a named per-vertex attribute that later steps read as a mask.
	ModAttribute ModifierType = "attribute"
)

// IsEngineStep reports whether t runs a standalone command's engine through a StepEngine.
func IsEngineStep(t ModifierType) bool {
	switch t {
	case ModBoolean, ModBevel, ModRemesh, ModWireframe, ModCatmullClark, ModScatter:
		return true
	}
	return false
}

// ModifierStep configures one ordered modifier in a ModifierStackSpec.
type ModifierStep struct {
	Type    ModifierType `yaml:"type"`
	Enabled *bool        `yaml:"enabled,omitempty"`
	Mask    MaskRef      `yaml:"mask,omitempty"`

	// Shared / deformer parameters.
	Axis        string                 `yaml:"axis,omitempty"`
	Dir         string                 `yaml:"dir,omitempty"`
	Distance    float64                `yaml:"distance,omitempty"`
	Levels      int                    `yaml:"levels,omitempty"`
	Iterations  int                    `yaml:"iterations,omitempty"`
	KeepCreases bool                   `yaml:"keepCreases,omitempty"`
	Factor      float64                `yaml:"factor,omitempty"`
	Degrees     float64                `yaml:"degrees,omitempty"`
	Amount      float64                `yaml:"amount,omitempty"`
	Shape       scenemesh.CastShape    `yaml:"shape,omitempty"`
	Radius      float64                `yaml:"radius,omitempty"`
	Height      float64                `yaml:"height,omitempty"`
	Width       float64                `yaml:"width,omitempty"`
	Speed       *float64               `yaml:"speed,omitempty"`
	Offset      OffsetValue            `yaml:"offset,omitempty"`
	Kind        scenemesh.DisplaceKind `yaml:"kind,omitempty"`
	Strength    float64                `yaml:"strength,omitempty"`
	Scale       float64                `yaml:"scale,omitempty"`
	Target      string                 `yaml:"target,omitempty"`
	Thickness   float64                `yaml:"thickness,omitempty"`

	// Array parameters.
	Count         int         `yaml:"count,omitempty"`
	RadialAxis    string      `yaml:"radialAxis,omitempty"`
	RadialDegrees float64     `yaml:"radialDegrees,omitempty"`
	ArrayOffset   *[3]float64 `yaml:"arrayOffset,omitempty"`

	// Decimate parameters.
	Ratio           float64 `yaml:"ratio,omitempty"`
	TargetTriangles int     `yaml:"targetTriangles,omitempty"`
	MaxError        float64 `yaml:"maxError,omitempty"`
	FreeSeams       bool    `yaml:"freeSeams,omitempty"`
	JoinParts       bool    `yaml:"joinParts,omitempty"`

	// Shading / UV parameters.
	Angle      *float64 `yaml:"angle,omitempty"`
	Mode       string   `yaml:"mode,omitempty"`
	AngleLimit float64  `yaml:"angleLimit,omitempty"`
	Pack       bool     `yaml:"pack,omitempty"`
	Size       int      `yaml:"size,omitempty"`
	Margin     int      `yaml:"margin,omitempty"`

	// Vertex color parameters.
	Bake        string      `yaml:"bake,omitempty"`
	R           string      `yaml:"r,omitempty"`
	G           string      `yaml:"g,omitempty"`
	B           string      `yaml:"b,omitempty"`
	A           string      `yaml:"a,omitempty"`
	Color       string      `yaml:"color,omitempty"`
	Samples     int         `yaml:"samples,omitempty"`
	AODistance  float64     `yaml:"aoDistance,omitempty"`
	Smooth      int         `yaml:"smooth,omitempty"`
	Invert      bool        `yaml:"invert,omitempty"`
	ColorLevels *[2]float64 `yaml:"colorLevels,omitempty"`

	// Lattice parameters.
	LatticePath string                 `yaml:"latticePath,omitempty"`
	Lattice     *scenemesh.LatticeSpec `yaml:"lattice,omitempty"`

	// VWeight configures a vertex weight edit, mix or proximity step; its group: channels name the stack's vertexGroups.
	VWeight *scenevertex.VWeightSpec `yaml:"vweight,omitempty"`

	// Laplacian deform parameters; axis, degrees and scale rotate and scale the handle about its centroid.
	Anchor    MaskRef     `yaml:"anchor,omitempty"`
	Handle    MaskRef     `yaml:"handle,omitempty"`
	Translate *[3]float64 `yaml:"translate,omitempty"`
	Repeat    *int        `yaml:"repeat,omitempty"`

	// Warp configures a warp step; the step's mask weights it.
	Warp *WarpSpec `yaml:"warp,omitempty"`

	// UVWarp configures a uv_warp step; the step's mask weights it.
	UVWarp *UVWarpSpec `yaml:"uvWarp,omitempty"`

	// Boolean, Bevel, Remesh, Wireframe, CatmullClark and Scatter configure the engine steps of the same type, each with its standalone command's flags.
	Boolean      *sceneclothstack.BooleanStep      `yaml:"boolean,omitempty"`
	Bevel        *sceneclothstack.BevelStep        `yaml:"bevel,omitempty"`
	Remesh       *sceneclothstack.RemeshStep       `yaml:"remesh,omitempty"`
	Wireframe    *sceneclothstack.WireframeStep    `yaml:"wireframe,omitempty"`
	CatmullClark *sceneclothstack.CatmullClarkStep `yaml:"catmullClark,omitempty"`
	Scatter      *sceneclothstack.ScatterStep      `yaml:"scatter,omitempty"`

	// Attribute configures an attribute step.
	Attribute *AttributeSpec `yaml:"attribute,omitempty"`

	// ShrinkwrapTris lets Go callers provide target triangles directly without loading a file.
	ShrinkwrapTris [][3][3]float64 `yaml:"-"`
}

// IsEnabled reports whether step should execute (defaults to true when Enabled is nil).
func (s ModifierStep) IsEnabled() bool {
	return s.Enabled == nil || *s.Enabled
}

// ModifierStackSpec is the YAML document format (*.modifiers.yaml) for non-destructive ordered modifier stacks and named vertex groups.
type ModifierStackSpec struct {
	VertexGroups map[string]scenecore5.MaskSpec `yaml:"vertexGroups,omitempty"`
	Modifiers    []ModifierStep                 `yaml:"modifiers"`
}

// ModifierStepReport records the geometry counts immediately after one stack step.
type ModifierStepReport struct {
	Index     int          `json:"index"`
	Type      ModifierType `json:"type"`
	Enabled   bool         `json:"enabled"`
	Mask      string       `json:"mask,omitempty"`
	Vertices  int          `json:"vertices"`
	Triangles int          `json:"triangles"`
	// Attribute summarizes an attribute step's values.
	Attribute *AttributeReport `json:"attribute,omitempty"`
}

// ModifierStackReport summarizes the execution of ApplyModifierStack.
type ModifierStackReport struct {
	BeforeVertices  int                  `json:"beforeVertices"`
	BeforeTriangles int                  `json:"beforeTriangles"`
	AfterVertices   int                  `json:"afterVertices"`
	AfterTriangles  int                  `json:"afterTriangles"`
	Steps           []ModifierStepReport `json:"steps"`
}

// LoadModifierStackFile reads, strictly decodes, and validates a *.modifiers.yaml file.
func LoadModifierStackFile(path string) (*ModifierStackSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseModifierStackYAML(data)
}

// ParseModifierStackYAML strictly decodes and validates a *.modifiers.yaml document.
func ParseModifierStackYAML(data []byte) (*ModifierStackSpec, error) {
	var spec ModifierStackSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil && err != io.EOF {
		return nil, err
	}
	if err := ValidateModifierStack(&spec); err != nil {
		return nil, err
	}
	return &spec, nil
}

// ValidateMaskSpec checks that a MaskSpec has valid type and finite parameters.
func ValidateMaskSpec(spec scenecore5.MaskSpec) error {
	t := scenecore2.MaskType(strings.ToLower(strings.TrimSpace(string(spec.Type))))
	switch t {
	case MaskSphere:
		if !scenecore2.FiniteVec3(spec.Center) {
			return fmt.Errorf("sphere mask center must be finite")
		}
		if !scenecore2.FiniteFloat(spec.Radius) || spec.Radius < 0 {
			return fmt.Errorf("sphere mask radius must be >= 0, got %v", spec.Radius)
		}
		if !scenecore2.FiniteFloat(spec.Falloff) || spec.Falloff < 0 {
			return fmt.Errorf("sphere mask falloff must be >= 0, got %v", spec.Falloff)
		}
	case MaskBox:
		if !scenecore2.FiniteVec3(spec.Min) || !scenecore2.FiniteVec3(spec.Max) {
			return fmt.Errorf("box mask min and max must be finite")
		}
		if spec.Min[0] > spec.Max[0] || spec.Min[1] > spec.Max[1] || spec.Min[2] > spec.Max[2] {
			return fmt.Errorf("box mask min %v must be <= max %v", spec.Min, spec.Max)
		}
		if !scenecore2.FiniteFloat(spec.Falloff) || spec.Falloff < 0 {
			return fmt.Errorf("box mask falloff must be >= 0, got %v", spec.Falloff)
		}
	case MaskHeight:
		if !scenecore2.FiniteFloat(spec.MinY) || !scenecore2.FiniteFloat(spec.MaxY) {
			return fmt.Errorf("height mask minY and maxY must be finite")
		}
	case MaskSlope:
		if !scenecore2.FiniteFloat(spec.MinDot) || !scenecore2.FiniteFloat(spec.MaxDot) {
			return fmt.Errorf("slope mask minDot and maxDot must be finite")
		}
		if spec.MinDot < -1 || spec.MinDot > 1 || spec.MaxDot < -1 || spec.MaxDot > 1 {
			return fmt.Errorf("slope mask minDot and maxDot must be in [-1, 1]")
		}
	case MaskRadial:
		if !scenecore2.FiniteVec3(spec.Center) {
			return fmt.Errorf("radial mask center must be finite")
		}
		ax := strings.ToLower(strings.TrimSpace(spec.Axis))
		if ax != "" && ax != "x" && ax != "y" && ax != "z" {
			return fmt.Errorf("radial mask axis must be x, y or z, got %q", spec.Axis)
		}
		if !scenecore2.FiniteFloat(spec.InnerRadius) || spec.InnerRadius < 0 || !scenecore2.FiniteFloat(spec.OuterRadius) || spec.OuterRadius < 0 {
			return fmt.Errorf("radial mask innerRadius and outerRadius must be >= 0")
		}
	default:
		return fmt.Errorf("unknown mask type %q (want sphere, box, height, slope or radial)", spec.Type)
	}
	return nil
}

func maskSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := (x - edge0) / (edge1 - edge0)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3 - 2*t)
}

// EvaluateVertexMask computes deterministic per-vertex weights in [0, 1] for mesh m in world space.
func EvaluateVertexMask(m render3d.Mesh, bounds math3d.AABB, spec scenecore5.MaskSpec) ([]float64, error) {
	if err := ValidateMaskSpec(spec); err != nil {
		return nil, err
	}
	nV := len(m.Positions)
	weights := make([]float64, nV)
	if nV == 0 {
		return weights, nil
	}

	t := scenecore2.MaskType(strings.ToLower(strings.TrimSpace(string(spec.Type))))
	var weldNorms []math3d.Vec3
	var vertToWeld []int
	hasNormals := len(m.Normals) == nV
	if t == MaskSlope && !hasNormals {
		weldNorms, vertToWeld = scenemesh.SmoothedPositionNormals(m)
	}

	minY, maxY := spec.MinY, spec.MaxY
	if t == MaskHeight && minY == 0 && maxY == 0 {
		maxY = 1
	}
	minDot, maxDot := spec.MinDot, spec.MaxDot
	if t == MaskSlope && minDot == 0 && maxDot == 0 {
		maxDot = 1
	}
	radAxis := strings.ToLower(strings.TrimSpace(spec.Axis))
	if radAxis == "" {
		radAxis = "y"
	}
	spanY := float64(bounds.Size().Y)

	for i, p := range m.Positions {
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		var w float64
		switch t {
		case MaskSphere:
			dx := px - spec.Center[0]
			dy := py - spec.Center[1]
			dz := pz - spec.Center[2]
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d <= spec.Radius {
				w = 1
			} else if spec.Falloff > 0 {
				w = 1.0 - maskSmoothstep(spec.Radius, spec.Radius+spec.Falloff, d)
			} else {
				w = 0
			}
		case MaskBox:
			dx := max(spec.Min[0]-px, max(0.0, px-spec.Max[0]))
			dy := max(spec.Min[1]-py, max(0.0, py-spec.Max[1]))
			dz := max(spec.Min[2]-pz, max(0.0, pz-spec.Max[2]))
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d == 0 {
				w = 1
			} else if spec.Falloff > 0 {
				w = 1.0 - maskSmoothstep(0, spec.Falloff, d)
			} else {
				w = 0
			}
		case MaskHeight:
			u := 0.5
			if spanY > 1e-6 {
				u = (py - float64(bounds.Min.Y)) / spanY
			}
			w = maskSmoothstep(minY, maxY, u)
		case MaskSlope:
			var n math3d.Vec3
			if hasNormals {
				n = m.Normals[i]
				if n.LenSq() > 1e-12 {
					n = n.Norm()
				}
			} else {
				n = weldNorms[vertToWeld[i]]
			}
			w = maskSmoothstep(minDot, maxDot, float64(n.Y))
		case MaskRadial:
			var r float64
			switch radAxis {
			case "x":
				r = math.Hypot(py-spec.Center[1], pz-spec.Center[2])
			case "z":
				r = math.Hypot(px-spec.Center[0], py-spec.Center[1])
			default: // "y"
				r = math.Hypot(px-spec.Center[0], pz-spec.Center[2])
			}
			w = maskSmoothstep(spec.InnerRadius, spec.OuterRadius, r)
		}
		if spec.Invert {
			w = 1.0 - w
		}
		weights[i] = min(max(w, 0.0), 1.0)
	}
	return weights, nil
}

func modifierSupportsMask(t ModifierType) bool {
	switch t {
	case ModSmooth, ModTaper, ModTwist, ModBend, ModShear, ModStretch, ModCast, ModWave, ModDisplace, ModShrinkwrap, ModLattice, ModWarp, ModUVWarp, ModAttribute:
		return true
	default:
		return false
	}
}

func normalizeAxis(raw, def string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(raw))
	if a == "" {
		return def, nil
	}
	if a != "x" && a != "y" && a != "z" {
		return "", fmt.Errorf("axis must be x, y or z, got %q", raw)
	}
	return a, nil
}

// ValidateModifierStack checks all named vertex groups and modifier steps in spec. Engine steps get only the checks that need no engine; ValidateModifierStackWith also checks their parameters.
func ValidateModifierStack(spec *ModifierStackSpec) error {
	return ValidateModifierStackWith(spec, nil)
}

// ValidateModifierStackWith is ValidateModifierStack that also checks each engine step's parameters with engine, as its standalone command checks its flags, when engine is not nil.
func ValidateModifierStackWith(spec *ModifierStackSpec, engine StepEngine) error {
	if spec == nil {
		return errors.New("modifier stack spec is nil")
	}
	for name, ms := range spec.VertexGroups {
		if strings.TrimSpace(name) == "" {
			return errors.New("vertexGroups contains an empty group name")
		}
		if err := ValidateMaskSpec(ms); err != nil {
			return fmt.Errorf("vertexGroups.%s: %w", name, err)
		}
	}
	// captured holds the attributes the enabled attribute steps so far capture, which a later enabled step may read.
	captured := map[string]bool{}
	for i, step := range spec.Modifiers {
		t := ModifierType(strings.ToLower(strings.TrimSpace(string(step.Type))))
		enabled := step.IsEnabled()
		if step.Mask.IsSet() {
			if !modifierSupportsMask(t) {
				return fmt.Errorf("modifiers[%d] (%s): mask is only supported on deformers, displace, shrinkwrap, smooth, lattice, warp and attribute", i, t)
			}
			if step.Mask.Attribute != "" {
				if enabled && !captured[step.Mask.Attribute] {
					return fmt.Errorf("modifiers[%d] (%s): mask %s: no earlier enabled attribute step captures %q", i, t, step.Mask.Label(), step.Mask.Attribute)
				}
			} else if _, err := resolveStepMask(spec, step.Mask); err != nil {
				return fmt.Errorf("modifiers[%d] (%s): %w", i, t, err)
			}
		}
		if err := validateStepBlocks(t, step); err != nil {
			return fmt.Errorf("modifiers[%d] (%s): %w", i, t, err)
		}
		if err := validateModifierStep(spec, t, step); err != nil {
			return fmt.Errorf("modifiers[%d] (%s): %w", i, t, err)
		}
		if engine != nil && IsEngineStep(t) {
			if err := engine.ValidateStep(t, step); err != nil {
				return fmt.Errorf("modifiers[%d] (%s): %w", i, t, err)
			}
		}
		if t == ModAttribute && enabled {
			for _, name := range step.Attribute.reads() {
				if !captured[name] {
					return fmt.Errorf("modifiers[%d] (%s): no earlier enabled attribute step captures %q", i, t, name)
				}
			}
			captured[step.Attribute.Name] = true
		}
		if t == ModVWeight {
			for _, g := range step.VWeight.GroupNames() {
				if _, ok := spec.VertexGroups[g]; !ok {
					return fmt.Errorf("modifiers[%d] (%s): unknown vertex group %q", i, t, g)
				}
			}
		}
	}
	return nil
}

// validateStepBlocks rejects an engine or attribute block on a step of another type.
func validateStepBlocks(t ModifierType, s ModifierStep) error {
	blocks := []struct {
		t   ModifierType
		set bool
		key string
	}{
		{ModBoolean, s.Boolean != nil, "boolean"},
		{ModBevel, s.Bevel != nil, "bevel"},
		{ModRemesh, s.Remesh != nil, "remesh"},
		{ModWireframe, s.Wireframe != nil, "wireframe"},
		{ModCatmullClark, s.CatmullClark != nil, "catmullClark"},
		{ModScatter, s.Scatter != nil, "scatter"},
		{ModAttribute, s.Attribute != nil, "attribute"},
		{ModUVWarp, s.UVWarp != nil, "uvWarp"},
	}
	for _, bl := range blocks {
		if bl.set && bl.t != t {
			return fmt.Errorf("the %s block goes with type: %s", bl.key, bl.t)
		}
	}
	return nil
}

func resolveStepMask(spec *ModifierStackSpec, ref MaskRef) (*scenecore5.MaskSpec, error) {
	if !ref.IsSet() {
		return nil, nil
	}
	if ref.Attribute != "" {
		return nil, fmt.Errorf("%s: an attribute can only be a step's mask", ref.Label())
	}
	if ref.Inline != nil {
		if err := ValidateMaskSpec(*ref.Inline); err != nil {
			return nil, fmt.Errorf("inline mask: %w", err)
		}
		cp := *ref.Inline
		return &cp, nil
	}
	ms, ok := spec.VertexGroups[ref.Group]
	if !ok {
		return nil, fmt.Errorf("unknown vertex group %q", ref.Group)
	}
	return &ms, nil
}

func validateModifierStep(spec *ModifierStackSpec, t ModifierType, s ModifierStep) error {
	switch t {
	case ModWeld:
		if !scenecore2.FiniteFloat(s.Distance) || s.Distance <= 0 {
			return fmt.Errorf("distance must be > 0, got %v", s.Distance)
		}
	case ModMirror:
		if _, err := normalizeAxis(s.Axis, "x"); err != nil {
			return err
		}
	case ModSubdivide:
		lvl := s.Levels
		if lvl == 0 {
			lvl = 1
		}
		if lvl < 1 || lvl > render3d.MaxSubdivideLevels {
			return fmt.Errorf("levels must be in [1, %d], got %d", render3d.MaxSubdivideLevels, lvl)
		}
	case ModSmooth:
		iters := s.Iterations
		if iters == 0 {
			iters = 1
		}
		if iters < 1 || iters > 100 {
			return fmt.Errorf("iterations must be in [1, 100], got %d", iters)
		}
	case ModTaper:
		if _, err := normalizeAxis(s.Axis, "y"); err != nil {
			return err
		}
		if !scenecore2.FiniteFloat(s.Factor) {
			return fmt.Errorf("factor must be finite")
		}
	case ModTwist, ModBend:
		if _, err := normalizeAxis(s.Axis, "y"); err != nil {
			return err
		}
		if !scenecore2.FiniteFloat(s.Degrees) {
			return fmt.Errorf("degrees must be finite")
		}
	case ModShear:
		ax, err := normalizeAxis(s.Axis, "y")
		if err != nil {
			return err
		}
		dir, err := normalizeAxis(s.Dir, "x")
		if err != nil {
			return fmt.Errorf("dir: %w", err)
		}
		if ax == dir {
			return fmt.Errorf("axis (%s) and dir (%s) must differ", ax, dir)
		}
		if !scenecore2.FiniteFloat(s.Amount) {
			return fmt.Errorf("amount must be finite")
		}
	case ModStretch:
		if _, err := normalizeAxis(s.Axis, "y"); err != nil {
			return err
		}
		if !scenecore2.FiniteFloat(s.Factor) || s.Factor <= -1 {
			return fmt.Errorf("factor must be > -1, got %v", s.Factor)
		}
	case ModCast:
		sh := scenemesh.CastShape(strings.ToLower(strings.TrimSpace(string(s.Shape))))
		if sh == "" {
			sh = scenemesh.CastSphere
		}
		switch sh {
		case scenemesh.CastSphere, scenemesh.CastCylinder, scenemesh.CastCuboid:
		default:
			return fmt.Errorf("shape must be sphere, cylinder or cuboid, got %q", s.Shape)
		}
		if !scenecore2.FiniteFloat(s.Factor) || s.Factor < -1 || s.Factor > 2 {
			return fmt.Errorf("factor must be in [-1, 2], got %v", s.Factor)
		}
		if !scenecore2.FiniteFloat(s.Radius) || s.Radius < 0 {
			return fmt.Errorf("radius must be >= 0, got %v", s.Radius)
		}
	case ModWave:
		ax := scenemesh.WaveAxis(strings.ToLower(strings.TrimSpace(string(s.Axis))))
		if ax == "" {
			ax = scenemesh.WaveAxisRadial
		}
		switch ax {
		case scenemesh.WaveAxisRadial, scenemesh.WaveAxisX, scenemesh.WaveAxisY, scenemesh.WaveAxisZ:
		default:
			return fmt.Errorf("axis must be radial, x, y or z, got %q", s.Axis)
		}
		if !scenecore2.FiniteFloat(s.Height) {
			return fmt.Errorf("height must be finite")
		}
		w := s.Width
		if w == 0 {
			w = 1
		}
		if !scenecore2.FiniteFloat(w) || w <= 0 {
			return fmt.Errorf("width must be > 0, got %v", w)
		}
		if s.Offset.Set && s.Offset.IsVec {
			return fmt.Errorf("wave offset must be a scalar")
		}
	case ModDisplace:
		k := scenemesh.DisplaceKind(strings.ToLower(strings.TrimSpace(string(s.Kind))))
		if k == "" {
			k = scenemesh.DisplaceFBM
		}
		switch k {
		case scenemesh.DisplaceFBM, scenemesh.DisplaceVoronoi, scenemesh.DisplaceWave:
		default:
			return fmt.Errorf("kind must be fbm, voronoi or wave, got %q", s.Kind)
		}
		if !scenecore2.FiniteFloat(s.Strength) {
			return fmt.Errorf("strength must be finite")
		}
		if !scenecore2.FiniteFloat(s.Scale) || s.Scale < 0 {
			return fmt.Errorf("scale must be >= 0, got %v", s.Scale)
		}
	case ModShrinkwrap:
		if strings.TrimSpace(s.Target) == "" && len(s.ShrinkwrapTris) == 0 {
			return fmt.Errorf("shrinkwrap requires target mesh path")
		}
		if s.Offset.Set && s.Offset.IsVec {
			return fmt.Errorf("shrinkwrap offset must be a scalar")
		}
	case ModSolidify:
		if !scenecore2.FiniteFloat(s.Thickness) || s.Thickness <= 0 {
			return fmt.Errorf("thickness must be > 0, got %v", s.Thickness)
		}
		if s.Offset.Set {
			if s.Offset.IsVec {
				return fmt.Errorf("solidify offset must be a scalar in [-1, 1]")
			}
			if !scenecore2.FiniteFloat(s.Offset.Scalar) || s.Offset.Scalar < -1 || s.Offset.Scalar > 1 {
				return fmt.Errorf("solidify offset must be in [-1, 1], got %v", s.Offset.Scalar)
			}
		}
	case ModArray:
		if s.Count < 2 {
			return fmt.Errorf("count must be >= 2, got %d", s.Count)
		}
		if strings.TrimSpace(s.RadialAxis) != "" {
			if _, err := normalizeAxis(s.RadialAxis, ""); err != nil {
				return fmt.Errorf("radialAxis: %w", err)
			}
		}
		if s.Offset.Set && !s.Offset.IsVec {
			return fmt.Errorf("array offset must be [x, y, z]")
		}
	case ModDecimate:
		hasRatio := s.Ratio > 0 && s.Ratio < 1
		hasTarget := s.TargetTriangles > 0
		if !hasRatio && !hasTarget {
			return fmt.Errorf("decimate requires ratio in (0, 1) or targetTriangles > 0")
		}
		if s.Ratio != 0 && (!scenecore2.FiniteFloat(s.Ratio) || s.Ratio <= 0 || s.Ratio >= 1) {
			return fmt.Errorf("ratio must be in (0, 1), got %v", s.Ratio)
		}
		if s.MaxError < 0 || !scenecore2.FiniteFloat(s.MaxError) {
			return fmt.Errorf("maxError must be >= 0")
		}
	case ModEdgeSplit:
		if s.Angle != nil && (!scenecore2.FiniteFloat(*s.Angle) || *s.Angle < 0 || *s.Angle > 180) {
			return fmt.Errorf("angle must be in [0, 180], got %v", *s.Angle)
		}
	case ModWeightedNormal:
		mode := scenemesh.WeightedNormalMode(strings.ToLower(strings.TrimSpace(s.Mode)))
		if mode == "" {
			mode = scenemesh.WeightedNormalArea
		}
		switch mode {
		case scenemesh.WeightedNormalArea, scenemesh.WeightedNormalAngle, scenemesh.WeightedNormalAreaAngle:
		default:
			return fmt.Errorf("mode must be area, angle or area-angle, got %q", s.Mode)
		}
	case ModUVProject:
		mode := sceneuvproject.UVProjectMode(strings.ToLower(strings.TrimSpace(s.Mode)))
		if mode == "" {
			mode = sceneuvproject.UVProjectSmart
		}
		switch mode {
		case sceneuvproject.UVProjectSmart, sceneuvproject.UVProjectBox, sceneuvproject.UVProjectCylinder, sceneuvproject.UVProjectSphere, sceneuvproject.UVProjectUnfold:
		default:
			return fmt.Errorf("mode must be smart, box, cylinder, sphere or unfold, got %q", s.Mode)
		}
		if s.Axis != "" {
			if _, err := normalizeAxis(s.Axis, "y"); err != nil {
				return err
			}
		}
	case ModVColor:
		if _, err := buildVColorOptions(s); err != nil {
			return err
		}
	case ModLattice:
		if s.Lattice == nil && strings.TrimSpace(s.LatticePath) == "" {
			return fmt.Errorf("lattice requires lattice or latticePath")
		}
		if s.Lattice != nil {
			if _, err := scenemesh.CompileLattice(s.Lattice); err != nil {
				return err
			}
		}
	case ModVWeight:
		if s.VWeight == nil {
			return errors.New("vweight requires a vweight block")
		}
		if err := scenevertex.ValidateVWeightSpec(*s.VWeight); err != nil {
			return err
		}
	case ModLaplacian:
		opts, err := laplacianStepOptions(spec, s)
		if err != nil {
			return err
		}
		return ValidateLaplacianDeformOptions(opts)
	case ModWarp:
		if s.Warp == nil {
			return errors.New("warp requires a warp block")
		}
		return ValidateWarpSpec(*s.Warp)
	case ModUVWarp:
		if s.UVWarp == nil {
			return errors.New("uv_warp requires a uvWarp block")
		}
		return ValidateUVWarpSpec(*s.UVWarp)
	case ModBoolean:
		if s.Boolean == nil || strings.TrimSpace(s.Boolean.Cutter) == "" {
			return errors.New("boolean requires a boolean block with cutter")
		}
	case ModScatter:
		if s.Scatter == nil || len(s.Scatter.Instances) == 0 {
			return errors.New("scatter requires a scatter block with instances")
		}
	case ModBevel, ModRemesh, ModWireframe, ModCatmullClark:
		// Their blocks are optional; the StepEngine checks the values.
	case ModAttribute:
		if s.Attribute == nil {
			return errors.New("attribute requires an attribute block")
		}
		return validateAttributeSpec(*s.Attribute, spec.VertexGroups)
	default:
		return fmt.Errorf("unknown modifier type %q", s.Type)
	}
	return nil
}

func buildVColorOptions(s ModifierStep) (scenevetclinic.VColorOptions, error) {
	opts := scenevetclinic.VColorOptions{
		Samples:    s.Samples,
		AODistance: s.AODistance,
		Smooth:     s.Smooth,
		Invert:     s.Invert,
	}
	if opts.Samples == 0 {
		opts.Samples = scenevetclinic.DefaultVColorAOSamples
	}
	if strings.TrimSpace(s.Color) != "" {
		c, err := scenevetclinic.ParseHexColor(s.Color)
		if err != nil {
			return opts, fmt.Errorf("color: %w", err)
		}
		opts.SolidColor = &c
	}
	if strings.TrimSpace(s.Bake) != "" {
		f, inlineCol, err := scenevetclinic.ParseVColorField(s.Bake)
		if err != nil {
			return opts, fmt.Errorf("bake: %w", err)
		}
		opts.Bake = f
		if inlineCol != nil {
			opts.SolidColor = inlineCol
		}
	}
	chSpecs := [4]struct {
		name string
		raw  string
		dst  *scenevetclinic.VColorField
	}{
		{"r", s.R, &opts.Channels.R},
		{"g", s.G, &opts.Channels.G},
		{"b", s.B, &opts.Channels.B},
		{"a", s.A, &opts.Channels.A},
	}
	for i, cs := range chSpecs {
		if strings.TrimSpace(cs.raw) == "" {
			continue
		}
		f, inlineCol, err := scenevetclinic.ParseVColorField(cs.raw)
		if err != nil {
			return opts, fmt.Errorf("%s: %w", cs.name, err)
		}
		*cs.dst = f
		if inlineCol != nil {
			opts.ChannelSolid[i] = inlineCol
		}
	}
	if opts.Bake != scenevetclinic.VColorNone && opts.Channels.Any() {
		return opts, errors.New("bake cannot be combined with r, g, b or a")
	}
	if s.ColorLevels != nil {
		opts.HasLevels = true
		opts.LevelsMin = s.ColorLevels[0]
		opts.LevelsMax = s.ColorLevels[1]
	}
	if opts.Bake == scenevetclinic.VColorNone && !opts.Channels.Any() && opts.Smooth == 0 && !opts.Invert && !opts.HasLevels {
		return opts, errors.New("vcolor requires bake, r/g/b/a, or a post-op (smooth, invert, colorLevels)")
	}
	return opts, nil
}

// StepEngine runs the engine steps (boolean, bevel, remesh, wireframe, catmull_clark and scatter), whose engines live in packages that import this one; the stack command passes one built on the standalone commands' engines.
type StepEngine interface {
	// ValidateStep checks an engine step's parameters as its standalone command checks its flags.
	ValidateStep(t ModifierType, s ModifierStep) error
	// ApplyStep runs an engine step on b, resolving relative paths against baseDir. A step whose engine builds a new scene, such as boolean, remesh and scatter, replaces *b with it.
	ApplyStep(ctx context.Context, b *scenemodel.Built, t ModifierType, s ModifierStep, baseDir string) error
}

// ModifierStackOptions configures ApplyModifierStackOpts.
type ModifierStackOptions struct {
	// BaseDir resolves relative asset paths, such as shrinkwrap targets, boolean cutters and scatter instances.
	BaseDir string
	// Engine runs the engine steps; a stack with an enabled engine step needs one.
	Engine StepEngine
}

// ApplyModifierStack executes spec's ordered modifier stack on b with no relative-path base directory.
func ApplyModifierStack(b *scenemodel.Built, spec *ModifierStackSpec) (ModifierStackReport, error) {
	return ApplyModifierStackCtx(context.Background(), b, spec, "")
}

// ApplyModifierStackCtx executes spec's ordered modifier stack step by step on b, resolving relative asset paths (such as shrinkwrap targets) against baseDir. It runs no engine steps; ApplyModifierStackOpts takes the engine that does.
func ApplyModifierStackCtx(ctx context.Context, b *scenemodel.Built, spec *ModifierStackSpec, baseDir string) (ModifierStackReport, error) {
	return ApplyModifierStackOpts(ctx, b, spec, ModifierStackOptions{BaseDir: baseDir})
}

// ApplyModifierStackOpts executes spec's ordered modifier stack step by step on b.
func ApplyModifierStackOpts(ctx context.Context, b *scenemodel.Built, spec *ModifierStackSpec, opts ModifierStackOptions) (ModifierStackReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return ModifierStackReport{}, err
	}
	if b == nil {
		return ModifierStackReport{}, errors.New("scene is not built")
	}
	if err := ValidateModifierStackWith(spec, opts.Engine); err != nil {
		return ModifierStackReport{}, err
	}
	if opts.Engine == nil {
		for i, step := range spec.Modifiers {
			if t := ModifierType(strings.ToLower(strings.TrimSpace(string(step.Type)))); IsEngineStep(t) && step.IsEnabled() {
				return ModifierStackReport{}, fmt.Errorf("modifiers[%d] (%s): the step needs the engines kiln stack passes in", i, t)
			}
		}
	}
	baseDir := opts.BaseDir
	attrs := attributeStore{}

	countGeo := func() (verts, tris int) {
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				m := d.Parts[pi].Mesh
				verts += len(m.Positions)
				if len(m.Indices) >= 3 {
					tris += len(m.Indices) / 3
				} else {
					tris += len(m.Positions) / 3
				}
			}
		}
		return verts, tris
	}

	rep := ModifierStackReport{
		Steps: make([]ModifierStepReport, 0, len(spec.Modifiers)),
	}
	rep.BeforeVertices, rep.BeforeTriangles = countGeo()

	mm := &scenemesh.MeshMutator{Next: 1}
	type tangentNeed struct {
		meshID uint32
		need   bool
	}
	tangents := map[*scenemodel.Part]tangentNeed{}
	syncMutator := func() {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for pi := range d.Parts {
				p := &d.Parts[pi]
				if p.MeshID >= mm.Next {
					mm.Next = p.MeshID + 1
				}
			}
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.Next {
				mm.Next = p.MeshID + 1
			}
			tangents[p] = tangentNeed{meshID: p.MeshID, need: len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil}
		}
	}

	for idx, step := range spec.Modifiers {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		modType := ModifierType(strings.ToLower(strings.TrimSpace(string(step.Type))))
		enabled := step.IsEnabled()
		var attrRep *AttributeReport
		if enabled {
			mask, err := resolveMask(spec, step.Mask, attrs)
			if err != nil {
				return rep, fmt.Errorf("step %d (%s): %w", idx, modType, err)
			}
			switch {
			case modType == ModAttribute:
				ar, err := applyAttributeStep(b, spec, *step.Attribute, mask, attrs)
				if err != nil {
					return rep, fmt.Errorf("step %d (%s): %w", idx, modType, err)
				}
				attrRep = &ar
			case IsEngineStep(modType):
				if err := opts.Engine.ApplyStep(ctx, b, modType, step, baseDir); err != nil {
					return rep, fmt.Errorf("step %d (%s): %w", idx, modType, err)
				}
			default:
				if err := applyStackStep(ctx, b, spec, modType, step, mask, baseDir, mm); err != nil {
					return rep, fmt.Errorf("step %d (%s): %w", idx, modType, err)
				}
			}
			syncMutator()
		}
		v, tr := countGeo()
		rep.Steps = append(rep.Steps, ModifierStepReport{
			Index:     idx,
			Type:      modType,
			Enabled:   enabled,
			Mask:      step.Mask.Label(),
			Vertices:  v,
			Triangles: tr,
			Attribute: attrRep,
		})
	}

	// Regenerate tangents on any mutated part that had them or uses a normal map.
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			tn, ok := tangents[p]
			n := len(p.Mesh.Positions)
			if !ok || !tn.need || tn.meshID == p.MeshID || n == 0 || len(p.Mesh.UVs) != n {
				continue
			}
			m := p.Mesh
			hadNormals := len(m.Normals) == n
			if err := scenemesh.GltfTangents(&m); err != nil {
				return rep, fmt.Errorf("%s part %d tangents: %w", d.Object, pi, err)
			}
			if !hadNormals {
				m.Normals = nil
			}
			p.Mesh = m
		}
	}

	rep.AfterVertices, rep.AfterTriangles = countGeo()
	return rep, nil
}

func resolveRelativePath(baseDir, path string) string {
	if baseDir == "" || path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(baseDir, path)
}

func applyStackStep(ctx context.Context, b *scenemodel.Built, spec *ModifierStackSpec, t ModifierType, s ModifierStep, mask *stepMask, baseDir string, mm *scenemesh.MeshMutator) error {
	switch t {
	case ModWeld:
		return scenemesh.ApplyWeldModifier(ctx, b, s.Distance, mm)

	case ModMirror:
		axis, _ := normalizeAxis(s.Axis, "x")
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				if d.Parts[pi].Skin != nil {
					return &scenemesh.MeshModifierError{Object: d.Object, Part: pi, Modifier: "mirror", Msg: "the part is skinned, and its joint influences cannot be mirrored without a map from left to right joints"}
				}
			}
		}
		return scenemesh.ApplyOrganicModifiersCtx(ctx, b, scenemesh.OrganicDeformOptions{MirrorAxis: axis}, mm)

	case ModSubdivide:
		lvl := s.Levels
		if lvl == 0 {
			lvl = 1
		}
		_, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{SubdivideLevels: lvl})
		return err

	case ModSmooth:
		iters := s.Iterations
		if iters == 0 {
			iters = 1
		}
		return runMaskedWorldMeshStep(ctx, b, "smooth", mask, mm, func(m render3d.Mesh, _ math3d.AABB) render3d.Mesh {
			return scenemesh.TaubinSmoothMesh(m, iters, s.KeepCreases)
		})

	case ModTaper:
		if s.Factor == 0 {
			return nil
		}
		axis, _ := normalizeAxis(s.Axis, "y")
		return runMaskedWorldPosStep(ctx, b, "taper", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyTaper(p, bounds, axis, float32(s.Factor))
		})

	case ModTwist:
		if s.Degrees == 0 {
			return nil
		}
		axis, _ := normalizeAxis(s.Axis, "y")
		return runMaskedWorldPosStep(ctx, b, "twist", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyTwist(p, bounds, axis, float32(s.Degrees))
		})

	case ModBend:
		if s.Degrees == 0 {
			return nil
		}
		axis, _ := normalizeAxis(s.Axis, "y")
		return runMaskedWorldPosStep(ctx, b, "bend", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyBend(p, bounds, axis, float32(s.Degrees))
		})

	case ModShear:
		if s.Amount == 0 {
			return nil
		}
		axis, _ := normalizeAxis(s.Axis, "y")
		dir, _ := normalizeAxis(s.Dir, "x")
		return runMaskedWorldPosStep(ctx, b, "shear", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyShear(p, bounds, axis, dir, s.Amount)
		})

	case ModStretch:
		if s.Factor == 0 {
			return nil
		}
		axis, _ := normalizeAxis(s.Axis, "y")
		return runMaskedWorldPosStep(ctx, b, "stretch", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyStretch(p, bounds, axis, s.Factor)
		})

	case ModCast:
		if s.Factor == 0 {
			return nil
		}
		shape := scenemesh.CastShape(strings.ToLower(strings.TrimSpace(string(s.Shape))))
		if shape == "" {
			shape = scenemesh.CastSphere
		}
		return runMaskedWorldPosStep(ctx, b, "cast", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyCast(p, bounds, shape, s.Factor, s.Radius)
		})

	case ModWave:
		if s.Height == 0 {
			return nil
		}
		axis := scenemesh.WaveAxis(strings.ToLower(strings.TrimSpace(string(s.Axis))))
		if axis == "" {
			axis = scenemesh.WaveAxisRadial
		}
		width := s.Width
		if width == 0 {
			width = 1
		}
		speed := 1.0
		if s.Speed != nil {
			speed = *s.Speed
		}
		offset := 0.0
		if s.Offset.Set {
			offset = s.Offset.Scalar
		}
		return runMaskedWorldPosStep(ctx, b, "wave", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyWave(p, bounds, axis, s.Height, width, speed, offset)
		})

	case ModDisplace:
		if s.Strength == 0 {
			return nil
		}
		kind := scenemesh.DisplaceKind(strings.ToLower(strings.TrimSpace(string(s.Kind))))
		if kind == "" {
			kind = scenemesh.DisplaceFBM
		}
		scale := s.Scale
		if scale <= 0 {
			scale = 1
		}
		return runMaskedWorldMeshStep(ctx, b, "displace", mask, mm, func(m render3d.Mesh, _ math3d.AABB) render3d.Mesh {
			return scenemesh.DisplaceMesh(m, kind, s.Strength, scale)
		})

	case ModShrinkwrap:
		tris := s.ShrinkwrapTris
		if len(tris) == 0 {
			targetPath := resolveRelativePath(baseDir, s.Target)
			verts, idx, err := sceneclothedit3.LoadMeshTriangles(targetPath)
			if err != nil {
				return fmt.Errorf("shrinkwrap %s: %w", targetPath, err)
			}
			tris = make([][3][3]float64, len(idx))
			for i, tri := range idx {
				tris[i] = [3][3]float64{verts[tri[0]], verts[tri[1]], verts[tri[2]]}
			}
		}
		if len(tris) == 0 {
			return errors.New("shrinkwrap: target mesh has no triangles")
		}
		bvh := scenecore8.NewSurfaceBVH(tris)
		offset := 0.0
		if s.Offset.Set {
			offset = s.Offset.Scalar
		}
		return runMaskedWorldMeshStep(ctx, b, "shrinkwrap", mask, mm, func(m render3d.Mesh, _ math3d.AABB) render3d.Mesh {
			return scenemesh.ShrinkwrapMesh(m, bvh, offset)
		})

	case ModLattice:
		opts := scenemesh.MeshModifiersOptions{
			Lattice:     s.Lattice,
			LatticePath: resolveRelativePath(baseDir, s.LatticePath),
		}
		cl, err := scenemesh.ResolveLattice(opts)
		if err != nil {
			return err
		}
		return runMaskedWorldPosStep(ctx, b, "lattice", mask, mm, func(p math3d.Vec3, bounds math3d.AABB) math3d.Vec3 {
			return scenemesh.ApplyLattice(p, bounds, cl)
		})

	case ModSolidify:
		offset := -1.0
		if s.Offset.Set {
			offset = s.Offset.Scalar
		}
		return scenepyramid.ApplyDeformAndTopologyModifiers(ctx, b, scenemesh.MeshModifiersOptions{
			SolidifyThickness: s.Thickness,
			SolidifyOffset:    offset,
		}, mm)

	case ModArray:
		for _, d := range b.Drawables {
			if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
				continue
			}
			for pi := range d.Parts {
				if d.Parts[pi].Skin != nil {
					return &scenemesh.MeshModifierError{Object: d.Object, Part: pi, Modifier: "array", Msg: "the part is skinned, and instanced copies have no corresponding duplicated joints"}
				}
			}
		}
		radialAxis, _ := normalizeAxis(s.RadialAxis, "")
		mopts := scenemesh.MeshModifiersOptions{
			ArrayCount:      s.Count,
			ArrayRadialAxis: radialAxis,
			ArrayRadialDeg:  s.RadialDegrees,
		}
		if s.ArrayOffset != nil {
			mopts.ArrayOffset = math3d.Vec3{X: float32(s.ArrayOffset[0]), Y: float32(s.ArrayOffset[1]), Z: float32(s.ArrayOffset[2])}
			mopts.ArrayOffsetSet = true
		} else if s.Offset.Set && s.Offset.IsVec {
			mopts.ArrayOffset = math3d.Vec3{X: float32(s.Offset.Vec[0]), Y: float32(s.Offset.Vec[1]), Z: float32(s.Offset.Vec[2])}
			mopts.ArrayOffsetSet = true
		}
		return scenepyramid.ApplyDeformAndTopologyModifiers(ctx, b, mopts, mm)

	case ModDecimate:
		_, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{
			DecimateRatio:   float32(s.Ratio),
			TargetTriangles: s.TargetTriangles,
			MaxError:        float32(s.MaxError),
			FreeSeams:       s.FreeSeams,
			JoinParts:       s.JoinParts,
		})
		return err

	case ModEdgeSplit:
		angle := 30.0
		if s.Angle != nil {
			angle = *s.Angle
		}
		return scenemesh.ApplyShadingModifiers(ctx, b, scenemesh.MeshModifiersOptions{
			EdgeSplit:      true,
			EdgeSplitAngle: angle,
		}, mm)

	case ModWeightedNormal:
		mode := scenemesh.WeightedNormalMode(strings.ToLower(strings.TrimSpace(s.Mode)))
		if mode == "" {
			mode = scenemesh.WeightedNormalArea
		}
		return scenemesh.ApplyShadingModifiers(ctx, b, scenemesh.MeshModifiersOptions{
			WeightedNormal:     true,
			WeightedNormalMode: mode,
		}, mm)

	case ModUVProject:
		mode := sceneuvproject.UVProjectMode(strings.ToLower(strings.TrimSpace(s.Mode)))
		if mode == "" {
			mode = sceneuvproject.UVProjectSmart
		}
		axis, _ := normalizeAxis(s.Axis, sceneuvproject.DefaultProjectAxis)
		_, err := sceneuvabf.ProjectBuiltUVs(b, "", sceneuvproject.UVProjectOptions{
			Mode:       mode,
			AngleLimit: s.AngleLimit,
			Axis:       axis,
			Pack:       s.Pack,
			PackOpts: sceneuvpack.UVPackOptions{
				Size:   s.Size,
				Margin: s.Margin,
			},
		})
		return err

	case ModVColor:
		opts, err := buildVColorOptions(s)
		if err != nil {
			return err
		}
		_, err = sceneproject.BakeVertexColors(b, opts)
		return err

	case ModVWeight:
		_, err := applyVertexWeights(b, *s.VWeight, spec.VertexGroups, mm)
		return err

	case ModLaplacian:
		opts, err := laplacianStepOptions(spec, s)
		if err != nil {
			return err
		}
		_, err = applyLaplacianDeform(ctx, b, opts, mm, "laplacian")
		return err

	case ModWarp:
		// The frames are read before the meshes enter world space, which may move their nodes.
		x, err := resolveWarp(b, *s.Warp)
		if err != nil {
			return err
		}
		return forEachWorldPart(ctx, b, "warp", mm, func(d *scenemodel.Drawable, pi int, m render3d.Mesh, bounds math3d.AABB) (render3d.Mesh, error) {
			var weights []float64
			if mask != nil {
				var err error
				if weights, err = mask.weights(d, pi, m, bounds); err != nil {
					return m, err
				}
			}
			return warpMesh(m, x, weights), nil
		})

	case ModUVWarp:
		// The frames are read before the meshes enter world space, which may move their nodes.
		opts, err := resolveUVWarp(b, *s.UVWarp)
		if err != nil {
			return err
		}
		return forEachWorldPart(ctx, b, "uv_warp", mm, func(d *scenemodel.Drawable, pi int, m render3d.Mesh, bounds math3d.AABB) (render3d.Mesh, error) {
			if len(m.UVs) != len(m.Positions) {
				return m, nil
			}
			var weights []float64
			if mask != nil {
				var err error
				if weights, err = mask.weights(d, pi, m, bounds); err != nil {
					return m, err
				}
			}
			out := scenecore2.CloneMesh(m)
			if err := sceneuvtransform.WarpUVs(out.UVs, opts, weights); err != nil {
				return m, err
			}
			return out, nil
		})

	default:
		return fmt.Errorf("unknown modifier type %q", t)
	}
}

// runMaskedWorldPosStep enters world space, applies a point deformer fn with optional vertex-group mask blending lerp(origPos, modPos, weight), recomputes normals per smoothing group, and leaves world space.
func runMaskedWorldPosStep(ctx context.Context, b *scenemodel.Built, label string, mask *stepMask, mm *scenemesh.MeshMutator, fn func(math3d.Vec3, math3d.AABB) math3d.Vec3) error {
	return runMaskedWorldMeshStep(ctx, b, label, mask, mm, func(m render3d.Mesh, bounds math3d.AABB) render3d.Mesh {
		out := scenecore2.CloneMesh(m)
		groups, nG := scenemesh.SmoothGroups(out)
		for i, p := range out.Positions {
			out.Positions[i] = fn(p, bounds)
		}
		scenemesh.RecomputeSmoothNormals(&out, groups, nG)
		return out
	})
}

// runMaskedWorldMeshStep enters world space, runs a vertex-count-preserving mesh deformer fn on each visible part, blends positions by mask weights when mask != nil, recomputes normals per smoothing group, and leaves world space.
func runMaskedWorldMeshStep(ctx context.Context, b *scenemodel.Built, label string, mask *stepMask, mm *scenemesh.MeshMutator, fn func(render3d.Mesh, math3d.AABB) render3d.Mesh) error {
	return forEachWorldPart(ctx, b, label, mm, func(d *scenemodel.Drawable, pi int, m render3d.Mesh, bounds math3d.AABB) (render3d.Mesh, error) {
		if mask == nil {
			return fn(m, bounds), nil
		}
		weights, err := mask.weights(d, pi, m, bounds)
		if err != nil {
			return m, err
		}
		origPos := slices.Clone(m.Positions)
		groups, nG := scenemesh.SmoothGroups(m)
		out := fn(m, bounds)
		if len(out.Positions) == len(origPos) {
			for i, orig := range origPos {
				w := float32(weights[i])
				out.Positions[i] = orig.Add(out.Positions[i].Sub(orig).Scale(w))
			}
			scenemesh.RecomputeSmoothNormals(&out, groups, nG)
		}
		return out, nil
	})
}

// forEachWorldPart enters world space, replaces each visible part's mesh with what fn returns for it, and leaves world space.
func forEachWorldPart(ctx context.Context, b *scenemodel.Built, label string, mm *scenemesh.MeshMutator, fn func(d *scenemodel.Drawable, pi int, m render3d.Mesh, bounds math3d.AABB) (render3d.Mesh, error)) error {
	ws, err := scenemesh.EnterWorldSpace(b, mm, label)
	if err != nil {
		return err
	}
	bounds, ok := scenemesh.WorkingBounds(b)
	if !ok {
		return ws.Leave(b, mm, label)
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if err := ctx.Err(); err != nil {
				return err
			}
			p := &d.Parts[pi]
			out, err := fn(d, pi, p.Mesh, bounds)
			if err != nil {
				return err
			}
			if err := mm.Set(d, pi, out, p.VertexColors, p.Skin, label); err != nil {
				return err
			}
		}
	}
	return ws.Leave(b, mm, label)
}

// laplacianStepOptions resolves a laplacian step's anchor and handle masks and its handle transform.
func laplacianStepOptions(spec *ModifierStackSpec, s ModifierStep) (scenelaplaciandeform.LaplacianDeformOptions, error) {
	if !s.Anchor.IsSet() {
		return scenelaplaciandeform.LaplacianDeformOptions{}, errors.New("laplacian requires anchor")
	}
	if !s.Handle.IsSet() {
		return scenelaplaciandeform.LaplacianDeformOptions{}, errors.New("laplacian requires handle")
	}
	anchor, err := resolveStepMask(spec, s.Anchor)
	if err != nil {
		return scenelaplaciandeform.LaplacianDeformOptions{}, fmt.Errorf("anchor: %w", err)
	}
	handle, err := resolveStepMask(spec, s.Handle)
	if err != nil {
		return scenelaplaciandeform.LaplacianDeformOptions{}, fmt.Errorf("handle: %w", err)
	}
	opts := scenelaplaciandeform.LaplacianDeformOptions{Anchor: []scenecore5.MaskSpec{*anchor}, Handle: []scenecore5.MaskSpec{*handle}, Repeat: scenelaplaciandeform.DefaultLaplacianRepeat}
	if s.Translate != nil {
		opts.Translate = *s.Translate
	}
	if s.Repeat != nil {
		opts.Repeat = *s.Repeat
	}
	if s.Degrees != 0 {
		axis, err := normalizeAxis(s.Axis, "y")
		if err != nil {
			return scenelaplaciandeform.LaplacianDeformOptions{}, err
		}
		opts.RotateAxis = map[string][3]float64{"x": {1, 0, 0}, "y": {0, 1, 0}, "z": {0, 0, 1}}[axis]
		opts.RotateDeg = s.Degrees
	}
	if s.Scale != 0 {
		if !scenecore2.FiniteFloat(s.Scale) || s.Scale < 0 {
			return scenelaplaciandeform.LaplacianDeformOptions{}, fmt.Errorf("scale must be > 0, got %v", s.Scale)
		}
		opts.Scale = [3]float64{s.Scale, s.Scale, s.Scale}
	}
	return opts, nil
}
