// Package animphysics is kiln clip physics: it measures a skinned clip's centre of mass, support and angular momentum against a rigid-body model of the character, and corrects the root, spine and limbs so flights are ballistic, stances balance and contacts hold, in the spirit of Cascadeur's AutoPhysics.
package animphysics

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// The corrections clip physics makes, which -only and -strength name.
const (
	CorrectBallistic = "ballistic"
	CorrectBalance   = "balance"
	CorrectMomentum  = "momentum"
	CorrectContacts  = "contacts"
	CorrectSmooth    = "smooth"
)

// Corrections lists the corrections in the order they run.
var Corrections = []string{CorrectBallistic, CorrectMomentum, CorrectBalance, CorrectSmooth, CorrectContacts}

// Defaults of kiln clip physics.
const (
	DefaultGravity = 9.81
	DefaultBlend   = 6
	DefaultFPS     = 30
)

// Strengths is how strongly each correction applies, 0 turning it off and 1 making it in full.
type Strengths struct {
	// Ballistic moves the root so the centre of mass follows the parabola under gravity between takeoff and landing.
	Ballistic float64 `json:"ballistic"`
	// Momentum turns the body about its centre of mass so its angular momentum holds through a flight.
	Momentum float64 `json:"momentum"`
	// Balance shifts the hips and counter-rotates the spine so the centre of mass, or the zero moment point, stays over the support polygon.
	Balance float64 `json:"balance"`
	// Smooth smooths the balance shift between corrected frames.
	Smooth float64 `json:"smooth"`
	// Contacts puts each planted foot and hand back where the source had it, with two-bone IK, and lifts any limb out of the ground.
	Contacts float64 `json:"contacts"`
}

// AllStrengths makes every correction in full.
func AllStrengths() Strengths {
	return Strengths{Ballistic: 1, Momentum: 1, Balance: 1, Smooth: 1, Contacts: 1}
}

func (s *Strengths) ptr(name string) *float64 {
	switch name {
	case CorrectBallistic:
		return &s.Ballistic
	case CorrectMomentum:
		return &s.Momentum
	case CorrectBalance:
		return &s.Balance
	case CorrectSmooth:
		return &s.Smooth
	case CorrectContacts:
		return &s.Contacts
	}
	return nil
}

// ParseStrengths reads -only, a comma-separated list of corrections to make (empty or all for every one), and -strength, either one number in 0..1 for every correction or name=value pairs, into the strength of each correction.
func ParseStrengths(only, strength string) (Strengths, error) {
	s := AllStrengths()
	if only != "" && only != "all" {
		s = Strengths{}
		for name := range strings.SplitSeq(only, ",") {
			name = strings.TrimSpace(name)
			p := s.ptr(name)
			if p == nil {
				return s, fmt.Errorf("-only: unknown correction %q: want %s", name, strings.Join(Corrections, ", "))
			}
			*p = 1
		}
	}
	if strength == "" {
		return s, nil
	}
	check := func(v float64, what string) error {
		if !(v >= 0 && v <= 1) {
			return fmt.Errorf("-strength: %s must be in 0..1, got %g", what, v)
		}
		return nil
	}
	if !strings.Contains(strength, "=") {
		var v float64
		if _, err := fmt.Sscan(strength, &v); err != nil {
			return s, fmt.Errorf("-strength: want a number in 0..1 or name=value pairs, got %q", strength)
		}
		if err := check(v, "the strength"); err != nil {
			return s, err
		}
		for _, name := range Corrections {
			if p := s.ptr(name); *p > 0 {
				*p = v
			}
		}
		return s, nil
	}
	for pair := range strings.SplitSeq(strength, ",") {
		name, val, ok := strings.Cut(strings.TrimSpace(pair), "=")
		p := s.ptr(strings.TrimSpace(name))
		if !ok || p == nil {
			return s, fmt.Errorf("-strength: want name=value with name one of %s, got %q", strings.Join(Corrections, ", "), pair)
		}
		var v float64
		if _, err := fmt.Sscan(strings.TrimSpace(val), &v); err != nil {
			return s, fmt.Errorf("-strength: %s=%q is not a number", name, val)
		}
		if err := check(v, name); err != nil {
			return s, err
		}
		if *p == 0 {
			return s, fmt.Errorf("-strength: %s is not among the -only corrections", name)
		}
		*p = v
	}
	return s, nil
}

// Options configures Correct.
type Options struct {
	// Clips names the clips to correct; empty, or the one name all, takes every clip.
	Clips []string
	// Map maps humanoid roles to the rig's bones; nil infers it from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// FPS is the rate the clips are sampled, measured and keyed at.
	FPS int
	// Gravity is the downward acceleration in m/s^2 a flight's centre of mass falls with.
	Gravity float64
	// Ground is the height of the ground plane, which no foot or hand may pass below; nil puts it where the rig's feet are lowest at rest.
	Ground *float64
	// Mass is the character's total mass in kilograms: it scales Ragdoll's masses, or those fitted to the skin; zero keeps Ragdoll's, or fits collision.DefaultRagdollMass.
	Mass float64
	// Ragdoll, when set, gives the segments' bodies and masses, as kiln collision -ragdoll writes them; nil fits them to the rig's rest skin.
	Ragdoll *collision.Ragdoll
	// Blend is how many frames a correction eases in and out over either side of the frames it fixes.
	Blend int
	// Strengths is how strongly each correction applies.
	Strengths Strengths
}

// Validate checks o's values.
func (o *Options) Validate() error {
	switch {
	case o.FPS < 1 || o.FPS > 240:
		return fmt.Errorf("fps must be 1 to 240, got %d", o.FPS)
	case !(o.Gravity > 0) || math.IsInf(o.Gravity, 0):
		return fmt.Errorf("gravity must be positive and finite, got %g", o.Gravity)
	case o.Ground != nil && (math.IsNaN(*o.Ground) || math.IsInf(*o.Ground, 0)):
		return fmt.Errorf("ground must be finite, got %g", *o.Ground)
	case !(o.Mass >= 0) || math.IsInf(o.Mass, 0):
		return fmt.Errorf("mass must be finite and nonnegative, got %g", o.Mass)
	case o.Blend < 0 || o.Blend > 1000:
		return fmt.Errorf("blend must be 0 to 1000 frames, got %d", o.Blend)
	}
	for _, name := range Corrections {
		if v := *o.Strengths.ptr(name); !(v >= 0 && v <= 1) {
			return fmt.Errorf("strength %s must be in 0..1, got %g", name, v)
		}
	}
	return nil
}

// Segment is one body segment of the mass model: the bone it moves with, its mass and its principal moments of inertia about its centre of mass, in kg m^2.
type Segment struct {
	Bone    string     `json:"bone"`
	Mass    float64    `json:"mass"`
	Inertia [3]float64 `json:"inertia"`
}

// Report is the mass model and what Correct found and changed in each clip.
type Report struct {
	FPS       int       `json:"fps"`
	Gravity   float64   `json:"gravity"`
	Ground    float64   `json:"ground"`
	Mass      float64   `json:"mass"`
	Blend     int       `json:"blend"`
	Strengths Strengths `json:"strengths"`
	// Source is where the segments came from: skin, fitted to the rig's rest skin, or ragdoll, a -ragdoll file.
	Source   string       `json:"source"`
	Segments []Segment    `json:"segments"`
	Clips    []ClipReport `json:"clips"`
}

// Phase is a stretch of frames on the ground (stance) or off it (flight), 1-based and inclusive. A flight's takeoff and landing are the stance frames either side of it.
type Phase struct {
	Kind     string   `json:"kind"`
	Frames   [2]int   `json:"frames"`
	Start    float64  `json:"start"`
	End      float64  `json:"end"`
	Contacts []string `json:"contacts,omitempty"`
	// Before and After fit a flight's centre of mass, from takeoff to landing, before and after the corrections.
	Before *Flight `json:"before,omitempty"`
	After  *Flight `json:"after,omitempty"`
}

// Phase kinds.
const (
	PhaseStance = "stance"
	PhaseFlight = "flight"
)

// Flight is how a flight's centre of mass moves: the gravity and apex time a least-squares parabola through its height gives, its largest distance from the parabola under -gravity from takeoff to landing, and how far its angular momentum about the centre of mass strays from its mean.
type Flight struct {
	Gravity       float64 `json:"gravity"`
	Apex          float64 `json:"apex"`
	ComError      float64 `json:"comError"`
	MomentumDrift float64 `json:"momentumDrift"`
}

// Metrics measures a clip against physics.
type Metrics struct {
	// ComError is the largest distance in metres of a flight's centre of mass from the parabola under gravity between its takeoff and landing.
	ComError float64 `json:"comError"`
	// SupportExcursion is the largest distance in metres the balance point (the centre of mass over the ground, or the zero moment point when the body accelerates) goes outside the support polygon in a stance.
	SupportExcursion float64 `json:"supportExcursion"`
	// MomentumDrift is the largest change in kg m^2/s of the angular momentum about the centre of mass from its mean over a flight.
	MomentumDrift float64 `json:"momentumDrift"`
	// FootSlide is how far in metres the planted feet and hands slide over the ground in all, measured at each one's lowest point.
	FootSlide float64 `json:"footSlide"`
	// Penetration is how far in metres the deepest foot or hand goes below the ground.
	Penetration float64 `json:"penetration"`
}

// ClipReport is what Correct found and changed in one clip.
type ClipReport struct {
	Name    string  `json:"name"`
	Frames  int     `json:"frames"`
	Changed bool    `json:"changed"`
	Phases  []Phase `json:"phases"`
	Before  Metrics `json:"before"`
	After   Metrics `json:"after"`
	// MaxRootOffset and MaxRootTurn are the farthest the root moved, in metres, and turned, in degrees, at any frame.
	MaxRootOffset float64 `json:"maxRootOffset"`
	MaxRootTurn   float64 `json:"maxRootTurn"`
	// Correction is, for each frame, the farthest any joint moved in metres.
	Correction []float64 `json:"correction"`
}

// MaxCorrection is the farthest any joint moved at any frame.
func (c ClipReport) MaxCorrection() float64 {
	if len(c.Correction) == 0 {
		return 0
	}
	return slices.Max(c.Correction)
}

var errNoFeet = errors.New("the rig has no mapped feet to stand on; map LeftFoot and RightFoot with -map")
