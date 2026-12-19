package scenecore3

import (
	"fmt"
	"math"
	"regexp"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// ReferenceVersion is the only version of the *.reference.yaml format kiln reads.
const ReferenceVersion = 1

// ReferenceMaxSide is the largest width or height, in pixels, of a reference view's rectangle; the model is rendered at the rectangle's size.
const ReferenceMaxSide = 2048

// ReferencePerspective is the view of a reference seen through a perspective camera rather than placed orthographically.
const ReferencePerspective = "perspective"

// ReferenceAnchor ties a point of the rectangle to a point of the model.
type ReferenceAnchor struct {
	// Pixel is where Point projects, in rectangle pixels from its top-left corner (pixel edges, fractions allowed).
	Pixel []float64 `yaml:"pixel"`
	// Point is a world (scene) or sculpt-space point; nil is the origin. Its component along the view axis is ignored.
	Point []float64 `yaml:"point"`
}

// AnchorPixel is the anchor's pixel as a pair; ParseReference has checked it has two values.
func (a ReferenceAnchor) AnchorPixel() [2]float64 { return [2]float64{a.Pixel[0], a.Pixel[1]} }

// AnchorPoint is the anchor's model point, the origin when the file gives none.
func (a ReferenceAnchor) AnchorPoint() math3d.Vec3 {
	if len(a.Point) != 3 {
		return math3d.Vec3{}
	}
	return math3d.Vec3{X: float32(a.Point[0]), Y: float32(a.Point[1]), Z: float32(a.Point[2])}
}

var ReferenceHexRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func AllFinite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// ReferenceDiagnostic is a reference-invalid error on field of the reference file, placed on its line.
func ReferenceDiagnostic(file string, data []byte, field, fix, format string, args ...any) diag.Diagnostic {
	line, col := loaderr.FindField(data, field)
	return diag.Diagnostic{Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: file, Line: line, Column: col, Field: field,
		Message: fmt.Sprintf(format, args...), Fix: fix}
}

func V64(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

func Vec3Add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func Vec3Sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func Vec3Scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func Vec3Dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
