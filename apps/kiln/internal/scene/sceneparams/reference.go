package sceneparams

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// ParseReference decodes a *.reference.yaml document strictly: an unknown or misspelt key, a value of the wrong type and a version other than ReferenceVersion are schema errors, and an unknown view, a scale that is not positive, a rectangle, anchor, camera or measurement of the wrong length, a missing image, an orthographic view listed twice and a perspective view with neither a camera nor measurements to solve one from are reference-invalid errors, each on its line. Whether the image exists and the rectangle lies inside it is checked when the image is read (ReferenceDiagnostic).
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
		persp := v.View == scenecore3.ReferencePerspective
		switch v.View {
		case scenecore4.ViewFront, scenecore4.ViewBack, scenecore4.ViewRight, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewBottom:
			if j, dup := seen[v.View]; dup {
				bad(at("view"), "give each view once; split a sheet's views by rect", "view %s is listed twice, also at views[%d]", v.View, j)
			} else {
				seen[v.View] = i
			}
		case scenecore3.ReferencePerspective:
		case scenecore4.ViewIso:
			bad(at("view"), "name a perspective drawing or photo view: perspective and give its camera, or solve it with kiln reference -perspective; or compare an orthographic view", "view iso is the studio's preset perspective, not the camera an image was drawn or shot through")
		default:
			bad(at("view"), "use front, back, right, left, top, bottom or perspective", "unknown view %q", v.View)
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
		if persp {
			parsePerspective(i, v, bad)
		} else {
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
			for _, k := range []struct {
				key string
				set bool
			}{{"camera", v.Camera != nil}, {"solve", v.Solve != nil}} {
				if k.set {
					bad(at(k.key), "set view: perspective for an image seen through a camera, or remove "+k.key, "%s belongs to a perspective view, but this view is %s", k.key, v.View)
				}
			}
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

// parsePerspective checks a perspective view: no orthographic scale or anchor, a camera or measurements to solve one from, and every number of either finite and of its length. Whether the measurements are enough to solve a camera is kiln reference -perspective's to say.
func parsePerspective(i int, v scenecore5.ReferenceView, bad func(field, fix, format string, args ...any)) {
	at := func(keys ...any) string { return loaderr.Path(append([]any{"views", i}, keys...)...) }
	if v.MetresPerPixel != 0 {
		bad(at("metresPerPixel"), "leave metresPerPixel out: a perspective view's scale changes with depth, and its camera sets it", "a perspective view takes no metresPerPixel")
	}
	if v.Anchor.Pixel != nil || v.Anchor.Point != nil {
		bad(at("anchor"), "leave anchor out: a perspective view's camera places it; give solve.origin for where the origin appears", "a perspective view takes no anchor")
	}
	if v.Camera == nil && v.Solve == nil {
		bad(at("view"), "give the view's camera, or the solve measurements and run kiln reference -perspective to find it", "the perspective view has neither a camera nor measurements to solve one from")
	}
	vec := func(field string, vals []float64, n int, optional bool) {
		switch {
		case vals == nil && optional:
		case len(vals) != n:
			bad(field, fmt.Sprintf("write %d numbers", n), "%s has %d values, not %d", field[strings.LastIndex(field, ".")+1:], len(vals), n)
		case !scenecore3.AllFinite(vals...):
			bad(field, "give finite numbers", "%v is not finite", vals)
		}
	}
	if c := v.Camera; c != nil {
		vec(at("camera", "position"), c.Position, 3, false)
		vec(at("camera", "rotation"), c.Rotation, 3, true)
		vec(at("camera", "principalPoint"), c.PrincipalPoint, 2, true)
		if !(c.FOV > 0 && c.FOV < 180) {
			bad(at("camera", "fov"), "give the vertical field of view in degrees, between 0 and 180", "fov is %v; it must lie in (0, 180)", c.FOV)
		}
	}
	s := v.Solve
	if s == nil {
		return
	}
	vec(at("solve", "principalPoint"), s.PrincipalPoint, 2, true)
	switch {
	case s.Lines != nil && len(s.Points) > 0:
		bad(at("solve", "points"), "give either lines or points", "solve gives both lines and points")
	case s.Lines == nil && len(s.Points) == 0:
		bad(at("solve"), "give lines along two or three axes, or at least 6 points", "solve gives neither lines nor points")
	}
	if l := s.Lines; l != nil {
		for a, segs := range [3][][]float64{l.X, l.Y, l.Z} {
			for k, sg := range segs {
				vec(at("solve", "lines", string(rune('x'+a)), k), sg, 4, false)
			}
		}
	}
	for k, p := range s.Points {
		vec(at("solve", "points", k, "pixel"), p.Pixel, 2, false)
		vec(at("solve", "points", k, "point"), p.Point, 3, false)
	}
	if len(s.Points) > 0 && (s.Origin != nil || s.Scale != nil) {
		bad(at("solve", "origin"), "leave origin and scale out: the points' coordinates place and scale the camera", "origin and scale go with lines, not points")
	}
	vec(at("solve", "origin"), s.Origin, 2, true)
	if sc := s.Scale; sc != nil {
		if sc.Axis != "x" && sc.Axis != "y" && sc.Axis != "z" {
			bad(at("solve", "scale", "axis"), "use x, y or z", "scale axis %q is not x, y or z", sc.Axis)
		}
		vec(at("solve", "scale", "from"), sc.From, 2, false)
		vec(at("solve", "scale", "to"), sc.To, 2, false)
		if !(sc.Length > 0) || math.IsInf(sc.Length, 0) {
			bad(at("solve", "scale", "length"), "give the world distance between from and to in metres", "scale length is %v; it must be positive", sc.Length)
		}
	}
}
