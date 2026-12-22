package scenesculpt

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// Force field types, named as Blender's Force Field panel names them.
const (
	ForceFieldForce      = "force"
	ForceFieldWind       = "wind"
	ForceFieldVortex     = "vortex"
	ForceFieldTurbulence = "turbulence"
	ForceFieldDrag       = "drag"
	ForceFieldHarmonic   = "harmonic"

	ForceShapePoint = "point"
	ForceShapePlane = "plane"

	ForceFalloffNone   = "none"
	ForceFalloffSphere = "sphere"
	ForceFalloffTube   = "tube"
)

// ForceFieldTypes, ForceFieldShapes and ForceFieldFalloffs list the accepted names.
var (
	ForceFieldTypes    = []string{ForceFieldForce, ForceFieldWind, ForceFieldVortex, ForceFieldTurbulence, ForceFieldDrag, ForceFieldHarmonic}
	ForceFieldShapes   = []string{ForceShapePoint, ForceShapePlane}
	ForceFieldFalloffs = []string{ForceFalloffNone, ForceFalloffSphere, ForceFalloffTube}
)

// ForceField is a Blender force field shared by the rigid body, soft body and boid simulations. ForceAt returns the force it puts on a 1 kg point, which each simulation applies as Blender does: as a force on a rigid body, divided by the point mass on a soft body, and as an acceleration on a boid.
type ForceField struct {
	Type string `yaml:"type" json:"type"`
	// Shape point measures from Origin; plane measures along Direction from the plane through Origin.
	Shape  string     `yaml:"shape,omitempty" json:"shape,omitempty"`
	Origin [3]float64 `yaml:"origin,omitempty" json:"origin,omitempty"`
	// Direction is the field's axis, Blender's local Z: the way wind blows, the axis a vortex spins around and a tube falloff measures from, and a plane's normal. It defaults to +y.
	Direction [3]float64 `yaml:"direction,omitempty" json:"direction,omitempty"`
	// Strength is in newtons on a 1 kg point: a positive force repels and a negative one attracts, a positive vortex turns counterclockwise seen from the tip of Direction, and a harmonic field is a spring of this stiffness per metre. Drag takes Linear and Quadratic instead.
	Strength float64 `yaml:"strength,omitempty" json:"strength,omitempty"`
	// Noise varies the strength by up to this fraction, smoothly in space and time, as Blender's Noise Amount does.
	Noise float64 `yaml:"noise,omitempty" json:"noise,omitempty"`
	Seed  int64   `yaml:"seed,omitempty" json:"seed,omitempty"`
	// Size is the turbulence noise's feature size in metres (default 1).
	Size float64 `yaml:"size,omitempty" json:"size,omitempty"`
	// Linear and Quadratic are drag coefficients: the force is -(Linear + Quadratic*|v|)*v.
	Linear    float64 `yaml:"linear,omitempty" json:"linear,omitempty"`
	Quadratic float64 `yaml:"quadratic,omitempty" json:"quadratic,omitempty"`
	// Damping is a harmonic field's damping per second of velocity.
	Damping float64 `yaml:"damping,omitempty" json:"damping,omitempty"`
	// Falloff weakens the field by 1/(1+d-MinDistance)^Power beyond MinDistance and cuts it off beyond MaxDistance (0 for none), where d is the distance from the shape for sphere and from the axis for tube.
	Falloff     string  `yaml:"falloff,omitempty" json:"falloff,omitempty"`
	Power       float64 `yaml:"power,omitempty" json:"power,omitempty"`
	MinDistance float64 `yaml:"minDistance,omitempty" json:"minDistance,omitempty"`
	MaxDistance float64 `yaml:"maxDistance,omitempty" json:"maxDistance,omitempty"`
}

// Validate checks f and fills in its default shape, falloff, direction and size, normalizing Direction.
func (f *ForceField) Validate() error {
	if !slices.Contains(ForceFieldTypes, f.Type) {
		return fmt.Errorf("type must be one of %s, got %q", strings.Join(ForceFieldTypes, ", "), f.Type)
	}
	if f.Shape == "" {
		f.Shape = ForceShapePoint
	}
	if !slices.Contains(ForceFieldShapes, f.Shape) {
		return fmt.Errorf("shape must be one of %s, got %q", strings.Join(ForceFieldShapes, ", "), f.Shape)
	}
	if f.Falloff == "" {
		f.Falloff = ForceFalloffNone
	}
	if !slices.Contains(ForceFieldFalloffs, f.Falloff) {
		return fmt.Errorf("falloff must be one of %s, got %q", strings.Join(ForceFieldFalloffs, ", "), f.Falloff)
	}
	if !scenecore3.Finite3(f.Origin) || !scenecore3.Finite3(f.Direction) {
		return errors.New("origin and direction must be finite")
	}
	if f.Direction == ([3]float64{}) {
		f.Direction = [3]float64{0, 1, 0}
	}
	l := Norm3(f.Direction)
	if l < 1e-9 {
		return errors.New("direction must not be zero")
	}
	f.Direction = Scale3(f.Direction, 1/l)
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	for _, c := range []struct {
		name string
		v    float64
	}{{"noise", f.Noise}, {"size", f.Size}, {"linear", f.Linear}, {"quadratic", f.Quadratic}, {"damping", f.Damping}, {"power", f.Power}, {"minDistance", f.MinDistance}, {"maxDistance", f.MaxDistance}} {
		if !finite(c.v) || c.v < 0 {
			return fmt.Errorf("%s must be finite and >= 0, got %v", c.name, c.v)
		}
	}
	if !finite(f.Strength) {
		return fmt.Errorf("strength must be finite, got %v", f.Strength)
	}
	if f.Type == ForceFieldDrag {
		if f.Strength != 0 {
			return errors.New("a drag field takes linear and quadratic, not strength")
		}
		if f.Linear == 0 && f.Quadratic == 0 {
			return errors.New("a drag field needs linear or quadratic > 0")
		}
	} else {
		if f.Strength == 0 {
			return fmt.Errorf("a %s field needs a non-zero strength", f.Type)
		}
		if f.Linear != 0 || f.Quadratic != 0 {
			return errors.New("linear and quadratic are for drag fields")
		}
	}
	if f.Damping != 0 && f.Type != ForceFieldHarmonic {
		return errors.New("damping is for harmonic fields")
	}
	if f.Size != 0 && f.Type != ForceFieldTurbulence {
		return errors.New("size is for turbulence fields")
	}
	if f.Size == 0 && f.Type == ForceFieldTurbulence {
		f.Size = 1
	}
	if f.Falloff == ForceFalloffNone && (f.Power != 0 || f.MinDistance != 0 || f.MaxDistance != 0) {
		return errors.New("power, minDistance and maxDistance need falloff sphere or tube")
	}
	if f.MaxDistance > 0 && f.MaxDistance < f.MinDistance {
		return fmt.Errorf("maxDistance %v is below minDistance %v", f.MaxDistance, f.MinDistance)
	}
	return nil
}

// ValidateForceFields validates every field in place, naming the bad one.
func ValidateForceFields(fields []ForceField) error {
	for i := range fields {
		if err := fields[i].Validate(); err != nil {
			return fmt.Errorf("fields[%d]: %w", i, err)
		}
	}
	return nil
}

// ParseForceField parses a field written type[:key=value,...], such as wind:direction=1,0,0,strength=5,noise=0.5; the keys are ForceField's YAML keys, and a vector's components follow its key separated by commas. The result is validated.
func ParseForceField(s string) (ForceField, error) {
	kind, rest, _ := strings.Cut(strings.TrimSpace(s), ":")
	f := ForceField{Type: strings.TrimSpace(kind)}
	var keys []string
	vals := map[string][]string{}
	if strings.TrimSpace(rest) != "" {
		for tok := range strings.SplitSeq(rest, ",") {
			tok = strings.TrimSpace(tok)
			if k, v, ok := strings.Cut(tok, "="); ok {
				k = strings.TrimSpace(k)
				if _, dup := vals[k]; dup {
					return ForceField{}, fmt.Errorf("field %q: key %q is given twice", s, k)
				}
				keys = append(keys, k)
				vals[k] = []string{strings.TrimSpace(v)}
				continue
			}
			if len(keys) == 0 {
				return ForceField{}, fmt.Errorf("field %q: want key=value, got %q", s, tok)
			}
			last := keys[len(keys)-1]
			vals[last] = append(vals[last], tok)
		}
	}
	for _, k := range keys {
		v := vals[k]
		num := func() (float64, error) {
			if len(v) != 1 {
				return 0, fmt.Errorf("field %q: %s takes one number, got %q", s, k, strings.Join(v, ","))
			}
			x, err := strconv.ParseFloat(v[0], 64)
			if err != nil {
				return 0, fmt.Errorf("field %q: %s: %w", s, k, err)
			}
			return x, nil
		}
		vec := func(dst *[3]float64) error {
			if len(v) != 3 {
				return fmt.Errorf("field %q: %s takes x,y,z, got %q", s, k, strings.Join(v, ","))
			}
			for i, c := range v {
				x, err := strconv.ParseFloat(c, 64)
				if err != nil {
					return fmt.Errorf("field %q: %s: %w", s, k, err)
				}
				dst[i] = x
			}
			return nil
		}
		word := func(dst *string) error {
			if len(v) != 1 {
				return fmt.Errorf("field %q: %s takes one name, got %q", s, k, strings.Join(v, ","))
			}
			*dst = v[0]
			return nil
		}
		var err error
		var dst *float64
		switch k {
		case "shape":
			err = word(&f.Shape)
		case "falloff":
			err = word(&f.Falloff)
		case "origin":
			err = vec(&f.Origin)
		case "direction":
			err = vec(&f.Direction)
		case "seed":
			if len(v) != 1 {
				return ForceField{}, fmt.Errorf("field %q: seed takes one integer", s)
			}
			if f.Seed, err = strconv.ParseInt(v[0], 10, 64); err != nil {
				err = fmt.Errorf("field %q: seed: %w", s, err)
			}
		case "strength":
			dst = &f.Strength
		case "noise":
			dst = &f.Noise
		case "size":
			dst = &f.Size
		case "linear":
			dst = &f.Linear
		case "quadratic":
			dst = &f.Quadratic
		case "damping":
			dst = &f.Damping
		case "power":
			dst = &f.Power
		case "minDistance":
			dst = &f.MinDistance
		case "maxDistance":
			dst = &f.MaxDistance
		default:
			return ForceField{}, fmt.Errorf("field %q: unknown key %q (want shape, origin, direction, strength, noise, seed, size, linear, quadratic, damping, falloff, power, minDistance or maxDistance)", s, k)
		}
		if dst != nil {
			*dst, err = num()
		}
		if err != nil {
			return ForceField{}, err
		}
	}
	if err := f.Validate(); err != nil {
		return ForceField{}, fmt.Errorf("field %q: %w", s, err)
	}
	return f, nil
}

// InternalFalloff is the falloff weight in [0, 1] for a point at offset d from Origin, split into its component axial along Direction and the radial rest. The distance is |d| for a point's sphere falloff, |axial| for a plane's and |radial| for a tube; the weight is 1 up to MinDistance, 1/(1+distance-MinDistance)^Power beyond it and 0 past a positive MaxDistance. This is the curve the Blender manual's Force Field falloff settings describe and Blender 5.2 measures (sceneboids/testdata/forcefield_falloff_blender.json); kiln's tube uses Power, MinDistance and MaxDistance across the axis, the role of Blender's radial falloff settings.
func (f *ForceField) InternalFalloff(d, radial [3]float64, axial float64) float64 {
	var dist float64
	switch f.Falloff {
	case ForceFalloffSphere:
		if f.Shape == ForceShapePlane {
			dist = math.Abs(axial)
		} else {
			dist = Norm3(d)
		}
	case ForceFalloffTube:
		dist = Norm3(radial)
	default:
		return 1
	}
	if f.MaxDistance > 0 && dist > f.MaxDistance {
		return 0
	}
	if dist <= f.MinDistance || f.Power == 0 {
		return 1
	}
	return math.Pow(1+dist-f.MinDistance, -f.Power)
}

// Noise lattice seeds, one per use, so the strength noise and the three turbulence components are independent.
const (
	fieldNoiseSeed = 0x6669656c646e6f69
	fieldTurbSeedX = 0x7475726278000001
	fieldTurbSeedY = 0x7475726279000002
	fieldTurbSeedZ = 0x747572627a000003
)

// ForceAt returns the force in newtons the field puts on a 1 kg point at p moving at v, t seconds into the simulation. It is a pure function of its arguments.
func (f *ForceField) ForceAt(p, v [3]float64, t float64) [3]float64 {
	d := scenecore3.Sub3(p, f.Origin)
	axial := scenecore3.Dot3(d, f.Direction)
	radial := scenecore3.Sub3(d, Scale3(f.Direction, axial))
	w := f.InternalFalloff(d, radial, axial)
	if w == 0 {
		return [3]float64{}
	}
	if f.Noise > 0 {
		seed := uint64(f.Seed) ^ fieldNoiseSeed
		w *= 1 + f.Noise*InternalPerlin3(p[0]+t, p[1]+0.6*t+31.7, p[2]-0.8*t+17.3, seed)
	}
	s := f.Strength * w
	switch f.Type {
	case ForceFieldForce:
		if f.Shape == ForceShapePlane {
			switch {
			case axial > 0:
				return Scale3(f.Direction, s)
			case axial < 0:
				return Scale3(f.Direction, -s)
			}
			return [3]float64{}
		}
		if l := Norm3(d); l > 1e-9 {
			return Scale3(d, s/l)
		}
	case ForceFieldWind:
		return Scale3(f.Direction, s)
	case ForceFieldVortex:
		if l := Norm3(radial); l > 1e-9 {
			return Scale3(scenecore3.Cross3(f.Direction, radial), s/l)
		}
	case ForceFieldTurbulence:
		q := Scale3(p, 1/f.Size)
		u := uint64(f.Seed)
		return [3]float64{
			s * InternalPerlin3(q[0], q[1], q[2], u^fieldTurbSeedX),
			s * InternalPerlin3(q[0]+19.1, q[1]-7.3, q[2]+3.7, u^fieldTurbSeedY),
			s * InternalPerlin3(q[0]-11.9, q[1]+23.5, q[2]-13.1, u^fieldTurbSeedZ),
		}
	case ForceFieldDrag:
		return Scale3(v, -w*(f.Linear+f.Quadratic*Norm3(v)))
	case ForceFieldHarmonic:
		spring := Scale3(d, -s)
		if f.Shape == ForceShapePlane {
			spring = Scale3(f.Direction, -s*axial)
		}
		return scenecore3.Sub3(spring, Scale3(v, w*f.Damping))
	}
	return [3]float64{}
}

// ForceFieldsAt sums every field's force on a 1 kg point at p moving at v at time t.
func ForceFieldsAt(fields []ForceField, p, v [3]float64, t float64) [3]float64 {
	var sum [3]float64
	for i := range fields {
		sum = scenecore1.Add3(sum, fields[i].ForceAt(p, v, t))
	}
	return sum
}
