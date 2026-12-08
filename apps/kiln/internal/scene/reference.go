package scene

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// ReferenceVersion is the only version of the *.reference.yaml format kiln reads.
const ReferenceVersion = 1

// ReferenceMaxSide is the largest width or height, in pixels, of a reference view's rectangle; the model is rendered at the rectangle's size.
const ReferenceMaxSide = 2048

// ReferenceDoc is a *.reference.yaml file: orthographic reference images, each with the scale and anchor that place it in the model's space.
type ReferenceDoc struct {
	Version int             `yaml:"version"`
	Views   []ReferenceView `yaml:"views"`
}

// ReferenceView is one orthographic reference image.
type ReferenceView struct {
	View  string `yaml:"view"`  // front, back, right, left, top or bottom
	Image string `yaml:"image"` // PNG or JPEG, relative to the reference file
	// Rect is an optional x, y, w, h sub-rectangle of the image in pixels; nil uses the whole image.
	Rect []int `yaml:"rect"`
	// MetresPerPixel is the reference's scale: the world size of one image pixel.
	MetresPerPixel float64         `yaml:"metresPerPixel"`
	Anchor         ReferenceAnchor `yaml:"anchor"`
	// Background is an optional '#rrggbb' colour of the background of an image without alpha; empty uses the rectangle's top-left pixel.
	Background string `yaml:"background"`
}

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

var referenceHexRE = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// ParseReference decodes a *.reference.yaml document strictly: an unknown or misspelt key, a value of the wrong type and a version other than ReferenceVersion are schema errors, and a view that is not orthographic, a scale that is not positive, a rectangle or anchor of the wrong length, a missing image and a view listed twice are reference-invalid errors, each on its line. Whether the image exists and the rectangle lies inside it is checked when the image is read (ReferenceDiagnostic).
func ParseReference(file string, data []byte) (*ReferenceDoc, []diag.Diagnostic) {
	var doc ReferenceDoc
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		var te *yaml.TypeError
		if !errors.As(err, &te) {
			return nil, []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeParse, Stage: diag.StageParse, File: file, Line: yamlErrLine(err.Error()), Message: err.Error()}}
		}
		var ds []diag.Diagnostic
		for _, msg := range te.Errors {
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Message: msg,
				Fix: "use only the keys docs/authoring.md lists for reference files, with the types it gives"}
			if m := yamlLineRE.FindStringSubmatch(msg); m != nil {
				d.Line, _ = strconv.Atoi(m[1])
				d.Message = m[2]
			}
			ds = append(ds, d)
		}
		return nil, ds
	}
	if doc.Version != ReferenceVersion {
		line, col := loaderr.FindField(data, "version")
		return nil, []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Line: line, Column: col, Field: "version",
			Message: fmt.Sprintf("version is %d; kiln reads reference files of version %d", doc.Version, ReferenceVersion), Fix: fmt.Sprintf("set version: %d", ReferenceVersion)}}
	}
	var ds []diag.Diagnostic
	bad := func(field, fix, format string, args ...any) {
		ds = append(ds, ReferenceDiagnostic(file, data, field, fix, format, args...))
	}
	if len(doc.Views) == 0 {
		bad("views", "list at least one view with its image, metresPerPixel and anchor", "the reference lists no views")
	}
	seen := map[string]int{}
	for i, v := range doc.Views {
		at := func(key string) string { return loaderr.Path("views", i, key) }
		switch v.View {
		case ViewFront, ViewBack, ViewRight, ViewLeft, ViewTop, ViewBottom:
			if j, dup := seen[v.View]; dup {
				bad(at("view"), "give each view once; split a sheet's views by rect", "view %s is listed twice, also at views[%d]", v.View, j)
			} else {
				seen[v.View] = i
			}
		case ViewIso:
			bad(at("view"), "compare against an orthographic view: front, back, right, left, top or bottom", "view iso is a perspective view; a reference is compared pixel for pixel in an orthographic view")
		default:
			bad(at("view"), "use front, back, right, left, top or bottom", "unknown view %q", v.View)
		}
		if v.Image == "" {
			bad(at("image"), "set image to the PNG or JPEG file, relative to the reference file", "the view has no image")
		}
		if v.Rect != nil {
			switch {
			case len(v.Rect) != 4:
				bad(at("rect"), "write rect: [x, y, w, h] in pixels", "rect has %d values; it is [x, y, w, h]", len(v.Rect))
			case v.Rect[0] < 0 || v.Rect[1] < 0 || v.Rect[2] <= 0 || v.Rect[3] <= 0:
				bad(at("rect"), "give a non-negative x and y and a positive w and h", "rect %v has a negative origin or an empty size", v.Rect)
			case v.Rect[2] > ReferenceMaxSide || v.Rect[3] > ReferenceMaxSide:
				bad(at("rect"), fmt.Sprintf("crop or downscale the reference to at most %d px a side and scale metresPerPixel with it", ReferenceMaxSide), "rect is %dx%d, more than %d px a side", v.Rect[2], v.Rect[3], ReferenceMaxSide)
			}
		}
		if math.IsNaN(v.MetresPerPixel) || math.IsInf(v.MetresPerPixel, 0) || v.MetresPerPixel <= 0 {
			bad(at("metresPerPixel"), "set metresPerPixel to the world size of one image pixel, such as a known length in metres divided by its length in pixels", "metresPerPixel is %v; it must be positive", v.MetresPerPixel)
		}
		anchor := loaderr.Path("views", i, "anchor", "pixel")
		switch {
		case len(v.Anchor.Pixel) != 2:
			bad(anchor, "write anchor: {pixel: [x, y]} with the pixel the anchor point projects to", "anchor.pixel has %d values; it is [x, y]", len(v.Anchor.Pixel))
		case !allFinite(v.Anchor.Pixel...):
			bad(anchor, "give finite pixel coordinates", "anchor.pixel %v is not finite", v.Anchor.Pixel)
		}
		point := loaderr.Path("views", i, "anchor", "point")
		switch {
		case v.Anchor.Point != nil && len(v.Anchor.Point) != 3:
			bad(point, "write point: [x, y, z], or leave it out for the origin", "anchor.point has %d values; it is [x, y, z]", len(v.Anchor.Point))
		case !allFinite(v.Anchor.Point...):
			bad(point, "give finite coordinates", "anchor.point %v is not finite", v.Anchor.Point)
		}
		if v.Background != "" && !referenceHexRE.MatchString(v.Background) {
			bad(at("background"), "write the colour as '#rrggbb'", "background %q is not '#rrggbb'", v.Background)
		}
	}
	if diag.HasErrors(ds) {
		return nil, ds
	}
	return &doc, nil
}

func allFinite(vs ...float64) bool {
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

// ReferenceCamera is the orthographic camera that shows a w x h reference rectangle of the named view: one pixel is mpp metres, and the model point point projects to anchorPx, in rectangle pixels from its top-left corner. Nothing is fitted to the model, so a model 10% too tall shows 10% too tall; bounds only places the camera in front of the model along the view axis, with its near and far planes around it. The image's right and up are the camera's Right and Up: front +x/+y, back -x/+y, right -z/+y, left +z/+y, top +x/-z, bottom +x/+z.
func ReferenceCamera(view string, w, h int, mpp float64, anchorPx [2]float64, point math3d.Vec3, bounds math3d.AABB) (*scene3d.Camera, error) {
	dir, up, ortho, err := viewBasis(view)
	if err != nil {
		return nil, err
	}
	if !ortho {
		return nil, fmt.Errorf("view %s is not orthographic", view)
	}
	if w <= 0 || h <= 0 || !(mpp > 0) {
		return nil, fmt.Errorf("reference camera needs a positive size and scale, got %dx%d at %v m per pixel", w, h, mpp)
	}
	// The basis LookAt gives a camera on dir looking back at the origin.
	basis := scene3d.NewOrthographicCamera(dir, 1, 1, 0.05, 10)
	basis.LookAt(math3d.Vec3{}, up)
	right, camUp := basis.Right(), basis.Up()
	c := vec3Add(v64(point), vec3Scale(v64(right), (float64(w)/2-anchorPx[0])*mpp))
	c = vec3Add(c, vec3Scale(v64(camUp), (anchorPx[1]-float64(h)/2)*mpp))
	d64 := v64(dir)
	// The camera stands in front of every corner of bounds, and far reaches past the farthest.
	nearest, farthest := math.Inf(-1), math.Inf(1)
	for i := range 8 {
		corner := [3]float64{float64(bounds.Min.X), float64(bounds.Min.Y), float64(bounds.Min.Z)}
		if i&1 != 0 {
			corner[0] = float64(bounds.Max.X)
		}
		if i&2 != 0 {
			corner[1] = float64(bounds.Max.Y)
		}
		if i&4 != 0 {
			corner[2] = float64(bounds.Max.Z)
		}
		along := vec3Dot(vec3Sub(corner, c), d64)
		nearest, farthest = max(nearest, along), min(farthest, along)
	}
	dist := nearest + 1
	far := dist - farthest + 1
	pos := vec3Add(c, vec3Scale(d64, dist))
	cam := scene3d.NewOrthographicCamera(math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])}, float32(float64(h)*mpp), float32(w)/float32(h), 0.05, float32(far))
	cam.LookAt(math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}, up)
	return cam, nil
}

// OrthoPixelRay is the ray through image point (x, y) of a w x h view of the orthographic camera cam, in pixels from the top-left corner (pixel edges, so a pixel's centre is at +0.5): its origin on the plane through the camera's position, and its unit direction, the camera's forward. It is computed in float64 from the camera's basis rather than through the float32 inverse view-projection matrix.
func OrthoPixelRay(cam *scene3d.Camera, w, h int, x, y float64) (origin, dir [3]float64) {
	ph := float64(cam.Projection.OrthoHeight) / float64(h)
	pw := float64(cam.Projection.OrthoHeight) * float64(cam.Projection.Aspect) / float64(w)
	origin = vec3Add(v64(cam.Pos), vec3Scale(v64(cam.Right()), (x-float64(w)/2)*pw))
	origin = vec3Add(origin, vec3Scale(v64(cam.Up()), (float64(h)/2-y)*ph))
	return origin, v64(cam.Forward())
}

func v64(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

func vec3Add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func vec3Sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func vec3Scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func vec3Dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
