package sceneparams

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestParseReferenceValid(t *testing.T) {
	src := `version: 1
views:
  - view: front
    image: refs/front.png
    rect: [0, 0, 512, 256]
    metresPerPixel: 0.004
    anchor:
      pixel: [256, 240.5]
      point: [0, 0.1, 0]
    background: "#ffffff"
  - view: right
    image: refs/side.png
    metresPerPixel: 0.01
    anchor: {pixel: [10, 20]}
`
	doc, ds := ParseReference("a.reference.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("diagnostics: %v", ds)
	}
	if len(doc.Views) != 2 || doc.Views[0].Rect[2] != 512 || doc.Views[1].Anchor.AnchorPoint() != (math3d.Vec3{}) || doc.Views[0].Anchor.AnchorPixel() != [2]float64{256, 240.5} {
		t.Fatalf("decoded %+v", doc)
	}
}

func TestParseReferenceErrors(t *testing.T) {
	base := func(view, extra string) string {
		return "version: 1\nviews:\n  - view: " + view + "\n    image: a.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [1, 2]}\n" + extra
	}
	for _, tc := range []struct {
		name, src, code string
		line            int
	}{
		{"unknown key", base("front", "    scale: 2\n"), diag.CodeSchema, 7},
		{"iso", base("iso", ""), diag.CodeReferenceInvalid, 3},
		{"unknown view", base("side", ""), diag.CodeReferenceInvalid, 3},
		{"mpp zero", strings.Replace(base("front", ""), "0.01", "0", 1), diag.CodeReferenceInvalid, 5},
		{"rect negative", base("front", "    rect: [-1, 0, 10, 10]\n"), diag.CodeReferenceInvalid, 7},
		{"rect too large", base("front", "    rect: [0, 0, 4096, 10]\n"), diag.CodeReferenceInvalid, 7},
		{"rect length", base("front", "    rect: [0, 0, 10]\n"), diag.CodeReferenceInvalid, 7},
		{"duplicate view", base("front", "  - view: front\n    image: b.png\n    metresPerPixel: 0.01\n    anchor: {pixel: [0, 0]}\n"), diag.CodeReferenceInvalid, 7},
		{"no anchor", "version: 1\nviews:\n  - view: top\n    image: a.png\n    metresPerPixel: 0.01\n", diag.CodeReferenceInvalid, 3},
		{"bad background", base("front", "    background: white\n"), diag.CodeReferenceInvalid, 7},
		{"version", strings.Replace(base("front", ""), "version: 1", "version: 2", 1), diag.CodeSchema, 1},
		{"no views", "version: 1\nviews: []\n", diag.CodeReferenceInvalid, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, ds := ParseReference("a.reference.yaml", []byte(tc.src))
			if doc != nil || len(ds) == 0 {
				t.Fatalf("got doc %v and %v, want an error", doc, ds)
			}
			d := ds[0]
			if d.Code != tc.code || d.Severity != diag.Error || d.Line != tc.line {
				t.Errorf("got %s, want %s on line %d", d.String(), tc.code, tc.line)
			}
		})
	}
}
