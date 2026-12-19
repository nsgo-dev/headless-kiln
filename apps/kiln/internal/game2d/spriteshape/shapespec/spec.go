// Package shapespec is the `kiln spriteshape` file format: its Go types, strict decoder and checks, apart from the geometry so that `kiln spec` can describe it without importing what building a shape needs.
package shapespec

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"reflect"
	"regexp"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"go.yaml.in/yaml/v3"
)

// Version is the version of the file format.
const Version = 1

// Corner modes of a spline point, after Unity's Sprite Shape.
const (
	// Linear points have no handles: the spline runs straight into and out of them.
	Linear = "linear"
	// Continuous points have opposite handles, so the curve is smooth through them; missing handles are mirrored or, when both are missing, set as a Catmull-Rom spline would.
	Continuous = "continuous"
	// Broken points have independent handles, missing ones being none.
	Broken = "broken"
)

// Fit modes that set how many sprites tile an edge segment.
const (
	// Fit tiles a whole number of sprites, each scaled along the segment to fill it exactly.
	Fit = "fit"
	// Stretch tiles sprites at their own width and stretches the last one over what is left.
	Stretch = "stretch"
)

// Shape is a sprite shape file: splines dressed with a fill and edge sprites.
type Shape struct {
	Version int `yaml:"version" json:"version"`
	// PixelsPerUnit is how many sprite pixels make one world unit.
	PixelsPerUnit float64 `yaml:"pixelsPerUnit" json:"pixelsPerUnit,omitempty"`
	// Tolerance is the farthest, in world units, the sampled outline may stray from the spline; 0 is a quarter of a pixel.
	Tolerance float64   `yaml:"tolerance" json:"tolerance,omitempty"`
	Seed      int64     `yaml:"seed" json:"seed,omitempty"`
	Fill      *Fill     `yaml:"fill" json:"fill,omitempty"`
	Edges     []Edge    `yaml:"edges" json:"edges,omitempty"`
	Corners   *Corners  `yaml:"corners" json:"corners,omitempty"`
	Collider  *Collider `yaml:"collider" json:"collider,omitempty"`
	Splines   []Spline  `yaml:"splines" json:"splines"`
}

// Fill is the texture tiled in world space inside closed splines.
type Fill struct {
	Texture string `yaml:"texture" json:"texture"`
	// Scale enlarges the texture; 0 is 1.
	Scale float64 `yaml:"scale" json:"scale,omitempty"`
}

// Edge is the sprite set of the edges whose outward normal points within Angles.
type Edge struct {
	Name string `yaml:"name" json:"name"`
	// Angles is the range of normal directions, in degrees counter-clockwise from +x (0 right, 90 up), from the first to the second.
	Angles  [2]float64 `yaml:"angles" json:"angles"`
	Sprites []string   `yaml:"sprites" json:"sprites"`
	// Height is the strip's thickness in world units; 0 is the first sprite's height in pixels over PixelsPerUnit.
	Height float64 `yaml:"height" json:"height,omitempty"`
	// Pivot is the fraction of the height that lies outside the spline; nil is 0.5.
	Pivot *float64 `yaml:"pivot" json:"pivot,omitempty"`
	// Offset moves the strip outward along the normal, in world units.
	Offset float64 `yaml:"offset" json:"offset,omitempty"`
	Fit    string  `yaml:"fit" json:"fit,omitempty"`
}

// Corners are the sprites drawn at sharp corners in place of mitred strips.
type Corners struct {
	Outer string `yaml:"outer" json:"outer,omitempty"`
	Inner string `yaml:"inner" json:"inner,omitempty"`
	// Angle is the least turn, in degrees, that makes a spline point a sharp corner; 0 is 40.
	Angle float64 `yaml:"angle" json:"angle,omitempty"`
}

// Collider configures the collision outline that follows each spline.
type Collider struct {
	// Offset moves the outline outward along the normal, in world units.
	Offset float64 `yaml:"offset" json:"offset,omitempty"`
	// Tolerance is the farthest, in world units, the collider may stray from the sampled outline; 0 is two pixels.
	Tolerance float64 `yaml:"tolerance" json:"tolerance,omitempty"`
}

// Spline is one open or closed Bezier spline through its points.
type Spline struct {
	Name   string  `yaml:"name" json:"name"`
	Closed bool    `yaml:"closed" json:"closed,omitempty"`
	Points []Point `yaml:"points" json:"points"`
}

// Point is a spline's control point in world units, y up, with its handles relative to it.
type Point struct {
	Pos  [2]float64  `yaml:"pos" json:"pos"`
	Mode string      `yaml:"mode" json:"mode,omitempty"`
	In   *[2]float64 `yaml:"in" json:"in,omitempty"`
	Out  *[2]float64 `yaml:"out" json:"out,omitempty"`
}

// DefaultPivot is an edge's pivot when it gives none.
const DefaultPivot = 0.5

// DefaultCornerAngle is the corner angle when the file gives none.
const DefaultCornerAngle = 40

// namePattern is what edge and spline names must look like, since they become node and object names.
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// maxPoints bounds a spline's control points.
const maxPoints = 4096

// Parse decodes and checks a sprite shape file, YAML or JSON, rejecting unknown keys, and fills in its defaults.
func Parse(data []byte) (*Shape, error) {
	var s Shape
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("parse sprite shape: %w", err)
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// Validate checks the shape and fills in its defaults.
func (s *Shape) Validate() error {
	if s.Version != Version {
		return fmt.Errorf("version %d: want %d", s.Version, Version)
	}
	var errs []error
	bad := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if s.PixelsPerUnit == 0 {
		s.PixelsPerUnit = 100
	}
	if !finite(s.PixelsPerUnit) || s.PixelsPerUnit <= 0 {
		bad("pixelsPerUnit %v: want a finite number above 0", s.PixelsPerUnit)
	}
	if s.Tolerance == 0 && s.PixelsPerUnit > 0 {
		s.Tolerance = 0.25 / s.PixelsPerUnit
	}
	if !finite(s.Tolerance) || s.Tolerance <= 0 {
		bad("tolerance %v: want a finite number above 0", s.Tolerance)
	}
	if f := s.Fill; f != nil {
		if !validPath(f.Texture) {
			bad("fill.texture %q: want a slash-separated PNG path relative to the file", f.Texture)
		}
		if f.Scale == 0 {
			f.Scale = 1
		}
		if !finite(f.Scale) || f.Scale <= 0 {
			bad("fill.scale %v: want a finite number above 0", f.Scale)
		}
	}
	names := map[string]bool{}
	for i := range s.Edges {
		e := &s.Edges[i]
		at := fmt.Sprintf("edges[%d]", i)
		if !namePattern.MatchString(e.Name) || names[e.Name] {
			bad("%s.name %q: want a unique lowercase name of letters, digits, _ and -", at, e.Name)
		}
		names[e.Name] = true
		if span := e.Angles[1] - e.Angles[0]; !finite(e.Angles[0]) || !finite(e.Angles[1]) || math.Abs(e.Angles[0]) > 360 || !(span > 0 && span <= 360) {
			bad("%s.angles %v: want [from, to] in degrees, from within [-360, 360] and to above it by at most 360", at, e.Angles)
		}
		if len(e.Sprites) == 0 {
			bad("%s.sprites: want at least one PNG", at)
		}
		for _, p := range e.Sprites {
			if !validPath(p) {
				bad("%s.sprites %q: want a slash-separated PNG path relative to the file", at, p)
			}
		}
		if !finite(e.Height) || e.Height < 0 {
			bad("%s.height %v: want a finite number >= 0", at, e.Height)
		}
		if e.Pivot == nil {
			p := DefaultPivot
			e.Pivot = &p
		}
		if !(*e.Pivot >= 0 && *e.Pivot <= 1) {
			bad("%s.pivot %v: want a number in [0, 1]", at, *e.Pivot)
		}
		if !finite(e.Offset) {
			bad("%s.offset %v: want a finite number", at, e.Offset)
		}
		switch e.Fit {
		case "":
			e.Fit = Fit
		case Fit, Stretch:
		default:
			bad("%s.fit %q: want %s or %s", at, e.Fit, Fit, Stretch)
		}
	}
	if c := s.Corners; c != nil {
		if c.Outer == "" && c.Inner == "" {
			bad("corners: give outer, inner or both")
		}
		for _, p := range []string{c.Outer, c.Inner} {
			if p != "" && !validPath(p) {
				bad("corners %q: want a slash-separated PNG path relative to the file", p)
			}
		}
		if c.Angle == 0 {
			c.Angle = DefaultCornerAngle
		}
		if !(c.Angle > 0 && c.Angle < 180) {
			bad("corners.angle %v: want degrees in (0, 180)", c.Angle)
		}
	}
	if s.Collider == nil {
		s.Collider = &Collider{}
	}
	{
		c := s.Collider
		if c.Tolerance == 0 && s.PixelsPerUnit > 0 {
			c.Tolerance = 2 / s.PixelsPerUnit
		}
		if !finite(c.Tolerance) || c.Tolerance <= 0 {
			bad("collider.tolerance %v: want a finite number above 0", c.Tolerance)
		}
		if !finite(c.Offset) {
			bad("collider.offset %v: want a finite number", c.Offset)
		}
	}
	if len(s.Splines) == 0 {
		bad("splines: want at least one")
	}
	splines := map[string]bool{}
	for i := range s.Splines {
		sp := &s.Splines[i]
		at := fmt.Sprintf("splines[%d]", i)
		if sp.Name != "" {
			at = fmt.Sprintf("splines[%d] (%s)", i, sp.Name)
		}
		if !namePattern.MatchString(sp.Name) || splines[sp.Name] {
			bad("%s.name %q: want a unique lowercase name of letters, digits, _ and -", at, sp.Name)
		}
		splines[sp.Name] = true
		least := 2
		if sp.Closed {
			least = 3
		}
		if len(sp.Points) < least || len(sp.Points) > maxPoints {
			bad("%s.points: want %d to %d points, got %d", at, least, maxPoints, len(sp.Points))
		}
		for j := range sp.Points {
			p := &sp.Points[j]
			pat := fmt.Sprintf("%s.points[%d]", at, j)
			if !finite(p.Pos[0]) || !finite(p.Pos[1]) {
				bad("%s.pos %v: want finite coordinates", pat, p.Pos)
			}
			if j > 0 && p.Pos == sp.Points[j-1].Pos || sp.Closed && j == len(sp.Points)-1 && j > 0 && p.Pos == sp.Points[0].Pos {
				bad("%s.pos %v: repeats the point before it", pat, p.Pos)
			}
			switch p.Mode {
			case "":
				p.Mode = Linear
			case Linear, Continuous, Broken:
			default:
				bad("%s.mode %q: want %s, %s or %s", pat, p.Mode, Linear, Continuous, Broken)
			}
			if p.Mode == Linear && (p.In != nil || p.Out != nil) {
				bad("%s: a linear point takes no in or out handle", pat)
			}
			for _, h := range []*[2]float64{p.In, p.Out} {
				if h != nil && (!finite(h[0]) || !finite(h[1])) {
					bad("%s: handle %v: want finite coordinates", pat, *h)
				}
			}
		}
	}
	return errors.Join(errs...)
}

// Textures returns every PNG path the shape names, each once, in the order the file names them.
func (s *Shape) Textures() []string {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if s.Fill != nil {
		add(s.Fill.Texture)
	}
	for _, e := range s.Edges {
		for _, p := range e.Sprites {
			add(p)
		}
	}
	if s.Corners != nil {
		add(s.Corners.Outer)
		add(s.Corners.Inner)
	}
	return out
}

func validPath(p string) bool { return p != "" && p != "." && fs.ValidPath(p) }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Format describes the sprite shape file, reflected from the Go types Parse decodes, for kiln spec spriteshape.
func Format() (*formspec.Format, error) {
	names := map[string]string{"Shape": "File"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[Shape](), formspec.StructOptions{
		Name: func(n string) string {
			if v, ok := names[n]; ok {
				return v
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Shape.version":       {Required: true, Doc: "1"},
			"Shape.pixelsPerUnit": {Default: "100", Doc: "sprite pixels per world unit"},
			"Shape.tolerance":     {Unit: "units", Doc: "farthest the sampled outline strays from the spline; default a quarter pixel"},
			"Shape.seed":          {Doc: "picks among an edge's sprites per tile"},
			"Shape.fill":          {Doc: "closed splines only"},
			"Shape.edges":         {Doc: "an edge takes the first set whose angles hold its outward normal; none leaves it bare"},
			"Shape.splines":       {Required: true},
			"Fill.texture":        {Required: true, Doc: "PNG tiled in world space"},
			"Fill.scale":          {Default: "1"},
			"Edge.name":           {Required: true, Doc: "unique lowercase name"},
			"Edge.angles":         {Required: true, Unit: "deg", Doc: "[from, to] of the outward normal, counter-clockwise from +x: [45, 135] is the top"},
			"Edge.sprites":        {Required: true, Doc: "PNGs, top side outward, tiled along the edge"},
			"Edge.height":         {Unit: "units", Doc: "default the first sprite's height"},
			"Edge.pivot":          {Default: "0.5", Doc: "fraction of the height outside the spline"},
			"Edge.offset":         {Unit: "units", Doc: "outward shift"},
			"Edge.fit":            {Enum: []string{Fit, Stretch}, Default: Fit, Doc: "fit: whole sprites scaled to the segment; stretch: the last sprite stretched"},
			"Corners.outer":       {Doc: "PNG for convex corners, drawn as a shape's top-right corner"},
			"Corners.inner":       {Doc: "PNG for concave corners, its left side meeting the edge before"},
			"Corners.angle":       {Default: "40", Unit: "deg", Doc: "least turn at a point that makes a corner"},
			"Collider.offset":     {Unit: "units", Doc: "outward shift"},
			"Collider.tolerance":  {Unit: "units", Doc: "default two pixels"},
			"Spline.name":         {Required: true, Doc: "unique lowercase name"},
			"Spline.closed":       {Doc: "closed splines get the fill and a polygon collider, open ones an edge collider"},
			"Spline.points":       {Required: true, Doc: "at least 2, 3 when closed"},
			"Point.pos":           {Required: true, Unit: "units", Doc: "y up"},
			"Point.mode":          {Enum: []string{Linear, Continuous, Broken}, Default: Linear, Doc: "continuous mirrors a missing handle, or with none curves through its neighbours"},
			"Point.in":            {Unit: "units", Doc: "handle toward the point before, relative to pos"},
			"Point.out":           {Unit: "units", Doc: "handle toward the point after"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "spriteshape",
		Title: "kiln spriteshape: *.spriteshape.yaml, 2D spline terrain with a tiled fill, edge sprites picked by normal angle, corner sprites and colliders; build with kiln spriteshape <file> -o <dir>",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, v2 [x, y], [t] list. ! required, =default. World units, y up; PNG paths relative to the file. JSON files work too.",
			"A closed spline is made clockwise so normals point out; an open one's normal is left of travel, up when it runs right.",
		},
		Root:    root,
		Example: example,
	}, nil
}

const example = `version: 1
pixelsPerUnit: 32
fill: {texture: dirt.png}
edges:
  - {name: top, angles: [45, 135], sprites: [grass.png]}
  - {name: side, angles: [135, 405], sprites: [rock.png], pivot: 0.3}
corners: {outer: corner.png}
splines:
  - name: ground
    closed: true
    points:
      - {pos: [0, 0]}
      - {pos: [0, 3]}
      - {pos: [4, 4], mode: continuous, in: [-1.5, 0], out: [1.5, 0]}
      - {pos: [8, 3]}
      - {pos: [8, 0]}
`
