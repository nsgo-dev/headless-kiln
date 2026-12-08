package scene

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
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

// TestReferenceCameraAnchor holds the anchor point to the anchor pixel in every orthographic view, and the image axes to the documented table.
func TestReferenceCameraAnchor(t *testing.T) {
	axes := map[string][2]math3d.Vec3{
		ViewFront:  {{X: 1}, {Y: 1}},
		ViewBack:   {{X: -1}, {Y: 1}},
		ViewRight:  {{Z: -1}, {Y: 1}},
		ViewLeft:   {{Z: 1}, {Y: 1}},
		ViewTop:    {{X: 1}, {Z: -1}},
		ViewBottom: {{X: 1}, {Z: 1}},
	}
	bounds := math3d.AABB{Min: math3d.Vec3{X: -1, Y: -0.5, Z: -2}, Max: math3d.Vec3{X: 2, Y: 3, Z: 1}}
	point := math3d.Vec3{X: 0.3, Y: 0.7, Z: -0.4}
	anchor := [2]float64{123.25, 40.5}
	const w, h, mpp = 300, 200, 0.0125
	for _, v := range []string{ViewFront, ViewBack, ViewRight, ViewLeft, ViewTop, ViewBottom} {
		cam, err := ReferenceCamera(v, w, h, mpp, anchor, point, bounds)
		if err != nil {
			t.Fatal(err)
		}
		want := axes[v]
		if cam.Right().Sub(want[0]).Len() > 1e-6 || cam.Up().Sub(want[1]).Len() > 1e-6 {
			t.Errorf("%s: right %v up %v, want %v %v", v, cam.Right(), cam.Up(), want[0], want[1])
		}
		s, _, vis := cam.WorldToScreen(point, w, h)
		if !vis || math.Abs(float64(s.X)-anchor[0]) > 1e-3 || math.Abs(float64(s.Y)-anchor[1]) > 1e-3 {
			t.Errorf("%s: point projects to %v (visible %v), want %v", v, s, vis, anchor)
		}
		// One rect pixel is mpp metres: a point mpp*10 along the image's right lands 10 px right of the anchor.
		s2, _, _ := cam.WorldToScreen(point.Add(want[0].Scale(mpp*10)), w, h)
		if math.Abs(float64(s2.X-s.X)-10) > 1e-3 {
			t.Errorf("%s: 10 px step is %v px", v, s2.X-s.X)
		}
		// Every corner of the bounds is between the near and far planes.
		for i := range 8 {
			c := bounds.Min
			if i&1 != 0 {
				c.X = bounds.Max.X
			}
			if i&2 != 0 {
				c.Y = bounds.Max.Y
			}
			if i&4 != 0 {
				c.Z = bounds.Max.Z
			}
			if _, d, _ := cam.WorldToScreen(c, w, h); d < 0 || d > 1 {
				t.Errorf("%s: corner %v has depth %v", v, c, d)
			}
		}
		o, d := OrthoPixelRay(cam, w, h, anchor[0], anchor[1])
		// The ray through the anchor pixel passes through the anchor point.
		pq := vec3Sub(v64(point), o)
		along := vec3Dot(pq, d)
		off := vec3Sub(pq, vec3Scale(d, along))
		if math.Sqrt(vec3Dot(off, off)) > 1e-5 {
			t.Errorf("%s: the anchor pixel's ray misses the point by %v", v, math.Sqrt(vec3Dot(off, off)))
		}
	}
	if _, err := ReferenceCamera(ViewIso, w, h, mpp, anchor, point, bounds); err == nil {
		t.Error("iso reference camera: no error")
	}
}

func compileTestSculpt(t *testing.T, src string) *SculptField {
	t.Helper()
	doc, ds := ParseSculpt("t.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSculptNearestPrimitives(t *testing.T) {
	f := compileTestSculpt(t, `version: 1
resolution: 32
mirror: x
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.5}
  - {shape: sphere, pos: [1, 0, 0], radius: 0.3}
  - shape: sphere
    pos: [0, 1, 0]
    radius: 0.1
    repeat: {count: 3, offset: [0, 0, 1]}
  - {shape: sphere, op: paint, pos: [0, 0.5, 0], radius: 0.2, color: '#ff0000'}
`)
	got := f.NearestPrimitives([3]float64{0.5, 0, 0}, 2)
	if len(got) != 2 || got[0].Path != "primitives[0]" || got[0].Distance != 0 || got[1].Path != "primitives[1]" {
		t.Fatalf("at the first sphere's surface: %+v", got)
	}
	// The mirrored reflection of primitives[1] is at x = -1.
	got = f.NearestPrimitives([3]float64{-1.3, 0, 0}, 1)
	if len(got) != 1 || got[0].Path != "primitives[1]" || !got[0].Mirrored || math.Abs(got[0].Distance) > 1e-12 {
		t.Fatalf("at the mirrored sphere: %+v", got)
	}
	// The repeat's last copy sits at (0, 1, 1); a paint never ranks, though the point is inside its shape.
	got = f.NearestPrimitives([3]float64{0, 1, 1.1}, 3)
	if got[0].Path != "primitives[2]#2" {
		t.Fatalf("at the last repeated copy: %+v", got)
	}
	for _, n := range f.NearestPrimitives([3]float64{0, 0.5, 0}, 10) {
		if n.Path == "primitives[3]" {
			t.Fatalf("a paint primitive ranks: %+v", n)
		}
	}
	data := []byte("version: 1\nprimitives:\n  - {shape: sphere, radius: 1}\n  - shape: sphere\n    radius: 1\n    repeat: {count: 2, offset: [1, 0, 0]}\n")
	if line, _ := SculptFieldLine(data, "primitives[1]#1"); line != 6 {
		t.Errorf("a repeated copy is placed on line %d, want its repeat's 6", line)
	}
}

// TestSculptSilhouetteSphere checks the field silhouette of a sphere against the analytic disc, and the depth of its first hit.
func TestSculptSilhouetteSphere(t *testing.T) {
	f := compileTestSculpt(t, "version: 1\nresolution: 40\nprimitives:\n  - {shape: sphere, pos: [0.1, 0.2, 0], radius: 0.5}\n")
	const w, h, mpp = 96, 80, 0.0125
	cam, err := ReferenceCamera(ViewFront, w, h, mpp, [2]float64{48, 40}, math3d.Vec3{}, f.Bounds())
	if err != nil {
		t.Fatal(err)
	}
	mask, depth := f.Silhouette(cam, w, h)
	wrong := 0
	for y := range h {
		for x := range w {
			// Pixel centre in world x, y.
			wx := (float64(x)+0.5-48)*mpp - 0.1
			wy := (40-float64(y)-0.5)*mpp - 0.2
			r := math.Hypot(wx, wy)
			in := r < 0.5
			if math.Abs(r-0.5) < 1e-3 {
				continue
			}
			if mask[y*w+x] != in {
				wrong++
			}
			if in {
				o, d := OrthoPixelRay(cam, w, h, float64(x)+0.5, float64(y)+0.5)
				z := o[2] + d[2]*depth[y*w+x]
				if want := math.Sqrt(0.25 - r*r); math.Abs(z-want) > 1e-4 {
					t.Fatalf("pixel %d,%d hits at z %v, want %v", x, y, z, want)
				}
			} else if !math.IsNaN(depth[y*w+x]) {
				t.Fatalf("pixel %d,%d misses but has depth %v", x, y, depth[y*w+x])
			}
		}
	}
	if wrong != 0 {
		t.Errorf("%d pixels differ from the analytic disc", wrong)
	}
	// The same call twice gives the same mask and depths.
	mask2, depth2 := f.Silhouette(cam, w, h)
	for i := range mask {
		if mask[i] != mask2[i] || (depth[i] != depth2[i] && !(math.IsNaN(depth[i]) && math.IsNaN(depth2[i]))) {
			t.Fatalf("pixel %d differs between runs", i)
		}
	}
}
