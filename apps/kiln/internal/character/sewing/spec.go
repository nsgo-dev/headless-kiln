// Package sewing makes garments from 2D sewing patterns, as Marvelous Designer, CLO, Blender's sewing springs and Houdini's Vellum stitches do: each panel of a *.pattern.yaml is triangulated in the plane, wrapped round an arrangement surface fitted to the body, sewn to its neighbours by seams that pull together and then weld, and draped on the body with position-based dynamics. The garment keeps the pattern as its UVs, so the texture never distorts.
package sewing

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Version is the *.pattern.yaml version this package reads.
const Version = 1

// Pattern is a *.pattern.yaml file: the panels of one garment and the seams joining them. Lengths are centimetres in the pattern's plane, x to the right and y up as the panel is seen from outside the garment.
type Pattern struct {
	Version int    `yaml:"version"`
	Name    string `yaml:"name,omitempty"`
	// Fabric is the fabric preset of every panel that names none.
	Fabric string  `yaml:"fabric,omitempty"`
	Panels []Panel `yaml:"panels"`
	Seams  []Seam  `yaml:"seams,omitempty"`
}

// Panel is one piece of cloth: its outline, where it starts round the body, and its fabric.
type Panel struct {
	Name string `yaml:"name"`
	// Outline is the panel's closed outline; edge i runs from point i to point i+1, the last back to the first.
	Outline   []Point   `yaml:"outline"`
	Placement Placement `yaml:"placement"`
	// Grain is the direction of the warp in the pattern's plane, along which the cloth stretches least.
	Grain  *[2]float64 `yaml:"grain,omitempty"`
	Fabric string      `yaml:"fabric,omitempty"`
	// Color overrides the fabric's colour, sRGB #rrggbb.
	Color string `yaml:"color,omitempty"`
	Folds []Fold `yaml:"folds,omitempty"`
	// Pins are points of the panel held where they are when the seams weld.
	Pins [][2]float64 `yaml:"pins,omitempty"`
}

// Point is a corner of an outline and the shape of the edge leaving it: straight, an arc through Through, or a Bézier curve with one or two Controls.
type Point struct {
	At       [2]float64   `yaml:"at"`
	Through  *[2]float64  `yaml:"through,omitempty"`
	Controls [][2]float64 `yaml:"controls,omitempty"`
}

// Placement says where a panel starts: on which arrangement surface round the body, where on it and how turned.
type Placement struct {
	Surface string `yaml:"surface"`
	// Offset moves the panel on the surface: x round it, y along it, from the surface's anchor.
	Offset [2]float64 `yaml:"offset,omitempty"`
	// Rotate turns the panel about its origin, counter-clockwise in degrees, after Mirror flips it left to right.
	Rotate float64 `yaml:"rotate,omitempty"`
	Mirror bool    `yaml:"mirror,omitempty"`
	// Distance is the panel's clearance from the body, in centimetres; zero takes DefaultDistance.
	Distance float64 `yaml:"distance,omitempty"`
	// Wrap lets the panel run all the way round a torso surface, as a waistband; arm and leg surfaces always wrap.
	Wrap bool `yaml:"wrap,omitempty"`
}

// Fold is a crease across a panel, from one point to another, whose cloth rests bent by Angle degrees: 0 flat, 180 folded flat over.
type Fold struct {
	From  [2]float64 `yaml:"from"`
	To    [2]float64 `yaml:"to"`
	Angle float64    `yaml:"angle"`
}

// Seam sews one run of panel edges to another, point for point in the order each side lists.
type Seam struct {
	A SeamSide `yaml:"a"`
	B SeamSide `yaml:"b"`
}

// SeamSide is a run of consecutive edges of one panel, in outline order unless Reverse.
type SeamSide struct {
	Panel   string `yaml:"panel"`
	Edges   []int  `yaml:"edges"`
	Reverse bool   `yaml:"reverse,omitempty"`
}

// The arrangement surfaces a panel may start on: the torso's front, back and sides (y up from the shoulder line), and a cylinder round each arm (y up from the shoulder joint) and leg (y up from the hip joint).
const (
	SurfaceFront    = "front"
	SurfaceBack     = "back"
	SurfaceLeft     = "left"
	SurfaceRight    = "right"
	SurfaceLeftArm  = "left-arm"
	SurfaceRightArm = "right-arm"
	SurfaceLeftLeg  = "left-leg"
	SurfaceRightLeg = "right-leg"
)

// Surfaces are the arrangement surfaces, in the order kiln spec pattern lists them.
var Surfaces = []string{SurfaceFront, SurfaceBack, SurfaceLeft, SurfaceRight, SurfaceLeftArm, SurfaceRightArm, SurfaceLeftLeg, SurfaceRightLeg}

// DefaultDistance is a panel's clearance from the body in centimetres when its placement gives none.
const DefaultDistance = 2.5

// limits on a pattern, so a typo cannot ask for a mesh that never finishes.
const (
	maxPanels   = 64
	maxPoints   = 256
	maxCoordCM  = 500
	maxControls = 2
)

// Fabric is a cloth preset: how hard the cloth resists stretching along its grain, shearing (stretching on the bias) and bending, its weight, how it grips the body, and how it looks.
type Fabric struct {
	Name string
	// Stretch, Shear and Bend are stiffnesses in [0, 1].
	Stretch, Shear, Bend float64
	// Density is the cloth's weight in kg/m².
	Density float64
	// Friction is the Coulomb friction against the body.
	Friction float64
	// Color is sRGB.
	Color     [3]float64
	Roughness float64
}

// Fabrics are the presets, the default first.
var Fabrics = []Fabric{
	{Name: "cotton", Stretch: 0.95, Shear: 0.6, Bend: 0.02, Density: 0.15, Friction: 0.5, Color: [3]float64{0.93, 0.93, 0.9}, Roughness: 0.85},
	{Name: "denim", Stretch: 1, Shear: 0.85, Bend: 0.12, Density: 0.4, Friction: 0.6, Color: [3]float64{0.25, 0.34, 0.55}, Roughness: 0.9},
	{Name: "silk", Stretch: 0.85, Shear: 0.35, Bend: 0.002, Density: 0.08, Friction: 0.25, Color: [3]float64{0.85, 0.72, 0.8}, Roughness: 0.35},
	{Name: "leather", Stretch: 1, Shear: 0.95, Bend: 0.35, Density: 0.9, Friction: 0.7, Color: [3]float64{0.34, 0.21, 0.13}, Roughness: 0.55},
}

// FabricNames are the presets' names.
func FabricNames() []string {
	out := make([]string, len(Fabrics))
	for i, f := range Fabrics {
		out[i] = f.Name
	}
	return out
}

// LookupFabric returns the preset named name, the default for "".
func LookupFabric(name string) (Fabric, bool) {
	if name == "" {
		return Fabrics[0], true
	}
	for _, f := range Fabrics {
		if f.Name == name {
			return f, true
		}
	}
	return Fabric{}, false
}

// Parse decodes a *.pattern.yaml strictly and checks it.
func Parse(data []byte) (*Pattern, error) {
	var p Pattern
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("parse pattern: %w", err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

func finite2(v [2]float64) bool {
	return !math.IsNaN(v[0]) && !math.IsNaN(v[1]) && math.Abs(v[0]) <= maxCoordCM && math.Abs(v[1]) <= maxCoordCM
}

// Validate reports every problem with p, or nil.
func (p *Pattern) Validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if p.Version != Version {
		bad("version must be %d, got %d", Version, p.Version)
	}
	if _, ok := LookupFabric(p.Fabric); !ok {
		bad("fabric %q is none of %s", p.Fabric, strings.Join(FabricNames(), ", "))
	}
	if len(p.Panels) == 0 || len(p.Panels) > maxPanels {
		bad("a pattern has 1 to %d panels, got %d", maxPanels, len(p.Panels))
	}
	byName := map[string]int{}
	for i, pn := range p.Panels {
		at := fmt.Sprintf("panels[%d]", i)
		if pn.Name == "" {
			bad("%s has no name", at)
		} else if _, dup := byName[pn.Name]; dup {
			bad("%s: panel name %q is used twice", at, pn.Name)
		} else {
			byName[pn.Name] = i
			at = fmt.Sprintf("panel %q", pn.Name)
		}
		if len(pn.Outline) < 3 || len(pn.Outline) > maxPoints {
			bad("%s: an outline has 3 to %d points, got %d", at, maxPoints, len(pn.Outline))
		}
		for j, pt := range pn.Outline {
			if !finite2(pt.At) {
				bad("%s: outline[%d] is not within %d cm", at, j, maxCoordCM)
			}
			if pt.Through != nil && len(pt.Controls) > 0 {
				bad("%s: outline[%d] gives both through and controls", at, j)
			}
			if pt.Through != nil && !finite2(*pt.Through) {
				bad("%s: outline[%d].through is not within %d cm", at, j, maxCoordCM)
			}
			if len(pt.Controls) > maxControls {
				bad("%s: outline[%d] has %d controls, at most %d", at, j, len(pt.Controls), maxControls)
			}
			for _, c := range pt.Controls {
				if !finite2(c) {
					bad("%s: outline[%d].controls is not within %d cm", at, j, maxCoordCM)
				}
			}
		}
		if !slices.Contains(Surfaces, pn.Placement.Surface) {
			bad("%s: placement surface %q is none of %s", at, pn.Placement.Surface, strings.Join(Surfaces, ", "))
		}
		if !finite2(pn.Placement.Offset) || math.IsNaN(pn.Placement.Rotate) || math.IsInf(pn.Placement.Rotate, 0) {
			bad("%s: placement offset and rotate must be finite", at)
		}
		if d := pn.Placement.Distance; math.IsNaN(d) || d < 0 || d > 50 {
			bad("%s: placement distance must be in [0, 50] cm, got %v", at, d)
		}
		if g := pn.Grain; g != nil && (!finite2(*g) || math.Hypot(g[0], g[1]) < 1e-9) {
			bad("%s: grain must be a nonzero direction", at)
		}
		if _, ok := LookupFabric(pn.Fabric); !ok {
			bad("%s: fabric %q is none of %s", at, pn.Fabric, strings.Join(FabricNames(), ", "))
		}
		if pn.Color != "" {
			if _, err := ParseColor(pn.Color); err != nil {
				bad("%s: %v", at, err)
			}
		}
		for j, f := range pn.Folds {
			if !finite2(f.From) || !finite2(f.To) || math.Hypot(f.To[0]-f.From[0], f.To[1]-f.From[1]) < 1e-6 {
				bad("%s: folds[%d] needs two distinct points", at, j)
			}
			if math.IsNaN(f.Angle) || f.Angle < -180 || f.Angle > 180 {
				bad("%s: folds[%d].angle must be in [-180, 180] degrees", at, j)
			}
		}
		for j, pin := range pn.Pins {
			if !finite2(pin) {
				bad("%s: pins[%d] is not within %d cm", at, j, maxCoordCM)
			}
		}
	}
	used := map[[2]int]int{}
	for i, s := range p.Seams {
		for k, side := range []SeamSide{s.A, s.B} {
			at := fmt.Sprintf("seams[%d].%s", i, [2]string{"a", "b"}[k])
			pi, ok := byName[side.Panel]
			if !ok {
				bad("%s: no panel %q", at, side.Panel)
				continue
			}
			n := len(p.Panels[pi].Outline)
			if len(side.Edges) == 0 {
				bad("%s names no edges", at)
			}
			for j, e := range side.Edges {
				if e < 0 || e >= n {
					bad("%s: edge %d is not one of panel %q's %d edges", at, e, side.Panel, n)
					continue
				}
				if j > 0 && e != (side.Edges[j-1]+1)%n {
					bad("%s: edges must run in outline order, %d does not follow %d", at, e, side.Edges[j-1])
				}
				key := [2]int{pi, e}
				if prev, dup := used[key]; dup {
					bad("%s: edge %d of panel %q is already in seams[%d]", at, e, side.Panel, prev)
				}
				used[key] = i
			}
		}
	}
	return errors.Join(errs...)
}

// ParseColor reads an sRGB #rrggbb colour into [0, 1] channels.
func ParseColor(s string) ([3]float64, error) {
	var c [3]float64
	if len(s) != 7 || s[0] != '#' {
		return c, fmt.Errorf("colour %q is not #rrggbb", s)
	}
	for i := range 3 {
		v, err := strconv.ParseUint(s[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return c, fmt.Errorf("colour %q is not #rrggbb", s)
		}
		c[i] = float64(v) / 255
	}
	return c, nil
}
