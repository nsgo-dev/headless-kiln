package scenecore7

import (
	"reflect"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

var InternalReferenceFormat = sync.OnceValues(func() (*formspec.Format, error) {
	v3 := formspec.Vec(formspec.Num(), 3)
	root, _, err := formspec.FromStruct(reflect.TypeFor[scenecore6.ReferenceDoc](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "ReferenceDoc" {
				return "File"
			}
			return strings.TrimPrefix(n, "Reference")
		},
		Notes: map[string]formspec.Note{
			"ReferenceDoc.version":         {Required: true, Doc: "1"},
			"ReferenceDoc.views":           {Required: true, Doc: "each orthographic view once"},
			"ReferenceView.view":           {Required: true, Enum: []string{scenecore4.ViewFront, scenecore4.ViewBack, scenecore4.ViewRight, scenecore4.ViewLeft, scenecore4.ViewTop, scenecore4.ViewBottom}},
			"ReferenceView.image":          {Required: true, Doc: "PNG or JPEG path"},
			"ReferenceView.color":          {Doc: "PNG or JPEG path of the view in colour, the rectangle's size; kiln project paints from it, else from image"},
			"ReferenceView.rect":           {Type: formspec.Vec(formspec.Int(), 4), Unit: "px", Doc: "[x,y,w,h] sub-rectangle, each side at most 2048; whole image when absent"},
			"ReferenceView.metresPerPixel": {Required: true, Unit: "m", Doc: ">0, world size of one pixel"},
			"ReferenceView.anchor":         {Required: true},
			"ReferenceView.background":     {Doc: "#rrggbb of an image without alpha; the rectangle's top-left pixel when absent"},
			"ReferenceAnchor.pixel":        {Required: true, Type: formspec.Vec(formspec.Num(), 2), Unit: "px", Doc: "[x,y] from the rectangle's top-left, where point projects"},
			"ReferenceAnchor.point":        {Type: v3, Unit: "m", Default: "[0,0,0]", Doc: "model point; its component along the view axis is ignored"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "reference",
		Title: "kiln reference: *.reference.yaml, orthographic reference images placed in model space for kiln compare and kiln fit; make one from a concept sheet with kiln reference <image>",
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
`,
	}, nil
})
