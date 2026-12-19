package scenecore7

import (
	"reflect"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

var InternalReferenceFormat = sync.OnceValues(func() (*formspec.Format, error) {
	v3 := formspec.Vec(formspec.Num(), 3)
	v2 := formspec.Vec(formspec.Num(), 2)
	segments := formspec.List(formspec.Vec(formspec.Num(), 4))
	root, _, err := formspec.FromStruct(reflect.TypeFor[scenecore6.ReferenceDoc](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "ReferenceDoc" {
				return "File"
			}
			return strings.TrimPrefix(n, "Reference")
		},
		Notes: map[string]formspec.Note{
			"ReferenceDoc.version":           {Required: true, Doc: "1"},
			"ReferenceDoc.views":             {Required: true, Doc: "each orthographic view once, and any perspective views"},
			"ReferenceView.view":             {Required: true, Enum: []string{scenecore4.ViewFront, scenecore4.ViewBack, scenecore4.ViewRight, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewBottom, scenecore3.ReferencePerspective}},
			"ReferenceView.image":            {Required: true, Doc: "PNG or JPEG path"},
			"ReferenceView.color":            {Doc: "PNG or JPEG path of the view in colour, the rectangle's size; kiln project paints from it, else from image"},
			"ReferenceView.rect":             {Type: formspec.Vec(formspec.Int(), 4), Unit: "px", Doc: "[x,y,w,h] sub-rectangle, each side at most 2048; whole image when absent"},
			"ReferenceView.metresPerPixel":   {Unit: "m", Doc: ">0, world size of one pixel; required in an orthographic view, refused in a perspective one"},
			"ReferenceView.anchor":           {Doc: "required in an orthographic view, refused in a perspective one"},
			"ReferenceView.background":       {Doc: "#rrggbb of an image without alpha; the rectangle's top-left pixel when absent"},
			"ReferenceAnchor.pixel":          {Required: true, Type: formspec.Vec(formspec.Num(), 2), Unit: "px", Doc: "[x,y] from the rectangle's top-left, where point projects"},
			"ReferenceAnchor.point":          {Type: v3, Unit: "m", Default: "[0,0,0]", Doc: "model point; its component along the view axis is ignored"},
			"ReferenceView.camera":           {Doc: "a perspective view's camera, which kiln reference -perspective writes from solve"},
			"ReferenceView.solve":            {Doc: "what kiln reference -perspective matches a perspective view's camera to"},
			"ReferenceCamera.position":       {Required: true, Type: v3, Unit: "m"},
			"ReferenceCamera.rotation":       {Type: v3, Unit: "rad", Default: "[0,0,0]", Doc: "rotX, rotY, rotZ as a scene object's, of a camera looking down its local -Z"},
			"ReferenceCamera.fov":            {Required: true, Unit: "deg", Doc: "vertical field of view, in (0, 180)"},
			"ReferenceCamera.principalPoint": {Type: v2, Unit: "px", Doc: "[x,y] from the rectangle's top-left where the optical axis meets it; its centre when absent"},
			"ReferenceSolve.lines":           {Doc: "vanishing lines along two or three axes"},
			"ReferenceSolve.points":          {Doc: "at least 6 correspondences, not all on one plane, instead of lines"},
			"ReferenceSolve.principalPoint":  {Type: v2, Unit: "px", Doc: "solved from three axes' lines when absent, else the rectangle's centre"},
			"ReferenceSolve.origin":          {Type: v2, Unit: "px", Doc: "where the world origin appears, for lines; the principal point when absent"},
			"ReferenceSolve.scale":           {Doc: "a known length, for lines; without it the camera stands 10 m from the origin"},
			"ReferenceLines.x":               {Type: segments, Unit: "px", Doc: "[x1,y1,x2,y2] segments along the x axis, each drawn towards +x; two or more"},
			"ReferenceLines.y":               {Type: segments, Unit: "px", Doc: "as x, along y"},
			"ReferenceLines.z":               {Type: segments, Unit: "px", Doc: "as x, along z"},
			"ReferenceScale.axis":            {Required: true, Enum: []string{"x", "y", "z"}},
			"ReferenceScale.from":            {Required: true, Type: v2, Unit: "px", Doc: "a point on the axis's line through the origin"},
			"ReferenceScale.to":              {Required: true, Type: v2, Unit: "px", Doc: "another point on that line"},
			"ReferenceScale.length":          {Required: true, Unit: "m", Doc: ">0, the world distance from from to to"},
			"ReferenceMatch.pixel":           {Required: true, Type: v2, Unit: "px"},
			"ReferenceMatch.point":           {Required: true, Type: v3, Unit: "m"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "reference",
		Title: "kiln reference: *.reference.yaml, reference images placed in model space for kiln compare, kiln fit and kiln project: orthographic views by scale and anchor, perspective views by their camera; make one from a concept sheet with kiln reference <image>, and solve a photo's camera with kiln reference -perspective",
		Notes: []string{
			"Axes: +Y up, +Z front. Paths are relative to this file.",
			"Types: s string, i integer, n number, v3 [n,n,n]. ! required, =default, a|b choice.",
		},
		Root: root,
		Example: `version: 1
views:
  - view: front
    image: front.png
    metresPerPixel: 0.005
    anchor: {pixel: [128, 240], point: [0, 0, 0]}
  - view: right
    image: side.png
    rect: [0, 0, 256, 256]
    metresPerPixel: 0.005
    anchor: {pixel: [128, 240]}
  - view: perspective
    image: photo.png
    solve:
      lines:
        x: [[412, 380, 720, 431], [398, 120, 701, 210]]
        z: [[412, 380, 188, 446], [398, 120, 170, 196]]
      origin: [412, 380]
      scale: {axis: x, from: [412, 380], to: [720, 431], length: 1.2}
    camera:
      position: [2.31, 1.62, 3.05]
      rotation: [-0.31, 0.62, 0]
      fov: 41.2
`,
	}, nil
})
