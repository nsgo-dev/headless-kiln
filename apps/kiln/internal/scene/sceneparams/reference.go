package sceneparams

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// ParseReference decodes a *.reference.yaml document strictly: an unknown or misspelt key, a value of the wrong type and a version other than ReferenceVersion are schema errors, and a view that is not orthographic, a scale that is not positive, a rectangle or anchor of the wrong length, a missing image and a view listed twice are reference-invalid errors, each on its line. Whether the image exists and the rectangle lies inside it is checked when the image is read (ReferenceDiagnostic).
func ParseReference(file string, data []byte) (*scenecore6.ReferenceDoc, []diag.Diagnostic) {
	var doc scenecore6.ReferenceDoc
	if ds := DecodeStrict(file, "", data, &doc, nil); ds != nil {
		return nil, ds
	}
	if doc.Version != scenecore3.ReferenceVersion {
		line, col := loaderr.FindField(data, "version")
		return nil, []diag.Diagnostic{{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Line: line, Column: col, Field: "version",
			Message: fmt.Sprintf("version is %d; kiln reads reference files of version %d", doc.Version, scenecore3.ReferenceVersion), Fix: fmt.Sprintf("set version: %d", scenecore3.ReferenceVersion)}}
	}
	var ds []diag.Diagnostic
	bad := func(field, fix, format string, args ...any) {
		ds = append(ds, scenecore3.ReferenceDiagnostic(file, data, field, fix, format, args...))
	}
	if len(doc.Views) == 0 {
		bad("views", "list at least one view with its image, metresPerPixel and anchor", "the reference lists no views")
	}
	seen := map[string]int{}
	for i, v := range doc.Views {
		at := func(key string) string { return loaderr.Path("views", i, key) }
		switch v.View {
		case scenecore4.ViewFront, scenecore4.ViewBack, scenecore4.ViewRight, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewBottom:
			if j, dup := seen[v.View]; dup {
				bad(at("view"), "give each view once; split a sheet's views by rect", "view %s is listed twice, also at views[%d]", v.View, j)
			} else {
				seen[v.View] = i
			}
		case scenecore4.ViewIso:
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
			case v.Rect[2] > scenecore3.ReferenceMaxSide || v.Rect[3] > scenecore3.ReferenceMaxSide:
				bad(at("rect"), fmt.Sprintf("crop or downscale the reference to at most %d px a side and scale metresPerPixel with it", scenecore3.ReferenceMaxSide), "rect is %dx%d, more than %d px a side", v.Rect[2], v.Rect[3], scenecore3.ReferenceMaxSide)
			}
		}
		if math.IsNaN(v.MetresPerPixel) || math.IsInf(v.MetresPerPixel, 0) || v.MetresPerPixel <= 0 {
			bad(at("metresPerPixel"), "set metresPerPixel to the world size of one image pixel, such as a known length in metres divided by its length in pixels", "metresPerPixel is %v; it must be positive", v.MetresPerPixel)
		}
		anchor := loaderr.Path("views", i, "anchor", "pixel")
		switch {
		case len(v.Anchor.Pixel) != 2:
			bad(anchor, "write anchor: {pixel: [x, y]} with the pixel the anchor point projects to", "anchor.pixel has %d values; it is [x, y]", len(v.Anchor.Pixel))
		case !scenecore3.AllFinite(v.Anchor.Pixel...):
			bad(anchor, "give finite pixel coordinates", "anchor.pixel %v is not finite", v.Anchor.Pixel)
		}
		point := loaderr.Path("views", i, "anchor", "point")
		switch {
		case v.Anchor.Point != nil && len(v.Anchor.Point) != 3:
			bad(point, "write point: [x, y, z], or leave it out for the origin", "anchor.point has %d values; it is [x, y, z]", len(v.Anchor.Point))
		case !scenecore3.AllFinite(v.Anchor.Point...):
			bad(point, "give finite coordinates", "anchor.point %v is not finite", v.Anchor.Point)
		}
		if v.Background != "" && !scenecore3.ReferenceHexRE.MatchString(v.Background) {
			bad(at("background"), "write the colour as '#rrggbb'", "background %q is not '#rrggbb'", v.Background)
		}
	}
	if diag.HasErrors(ds) {
		return nil, ds
	}
	return &doc, nil
}
