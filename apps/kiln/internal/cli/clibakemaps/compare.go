package clibakemaps

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcompile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/lfsguard"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// compareMaxRegions is how many over and under regions each view lists, largest first.
const compareMaxRegions = 16

// compareMaskMin and compareMaskMax bound the share of the rectangle a sensible reference mask covers; outside them reference-mask warns.
const (
	CompareMaskMin = 0.005
	CompareMaskMax = 0.95
)

type CompareResult struct {
	clicore.JSONResult
	Input       string        `json:"input"`
	Reference   string        `json:"reference"`
	File        string        `json:"file,omitempty"`
	GOARCH      string        `json:"goarch"`
	PixelSHA256 string        `json:"pixelSha256,omitempty"`
	Views       []CompareView `json:"views"`
	// NoReference names the sides of the model the reference shows none of, which nothing here speaks for.
	NoReference []string `json:"noReference,omitempty"`
	// Suggest is the kiln fit -vary flags -suggest derived, when it was given.
	Suggest *fitSuggestion `json:"suggest,omitempty"`
}

// compareView is one view's comparison; every length is in metres and every area in square metres, keyed by world axis.
type CompareView struct {
	View  string `json:"view"`
	Image string `json:"image"`
	// Projection is "perspective" for a view seen through its camera, whose lengths are measured at the origin's depth; absent for an orthographic view.
	Projection     string             `json:"projection,omitempty"`
	Width          int                `json:"width"`
	Height         int                `json:"height"`
	MetresPerPixel float64            `json:"metresPerPixel"`
	Axes           CompareAxes        `json:"axes"`
	IoU            float64            `json:"iou"`
	Area           compareArea        `json:"area"`
	Extent         map[string]extent2 `json:"extent"`
	Edges          map[string]float64 `json:"edges"`
	Size           map[string]float64 `json:"size"`
	CentroidDelta  map[string]float64 `json:"centroidDelta"`
	Regions        []CompareRegion    `json:"regions"`
	RegionsOmitted int                `json:"regionsOmitted"`
	// Colors compares the regions of colour; it is absent for a reference without colours, such as a silhouette.
	Colors *ColorComparison `json:"colors,omitempty"`
}

// compareAxes names the world directions of the image's right and up, such as "+x" and "-z".
type CompareAxes struct {
	Right string `json:"right"`
	Up    string `json:"up"`
}

type compareArea struct {
	Reference    float64 `json:"reference"`
	Model        float64 `json:"model"`
	Delta        float64 `json:"delta"`
	DeltaPercent float64 `json:"deltaPercent"`
}

// extent2 is the reference's and the model's [min, max] on one world axis; a side whose mask is empty is null.
type extent2 struct {
	Reference *[2]float64 `json:"reference"`
	Model     *[2]float64 `json:"model"`
}

type CompareRegion struct {
	ID    int     `json:"id"`
	Kind  string  `json:"kind"`
	Area  float64 `json:"area"`
	Depth float64 `json:"depth"`
	// Pixel is the region's deepest pixel in the reference rectangle, where the overlay draws its id.
	Pixel    [2]int             `json:"pixel"`
	Centroid map[string]float64 `json:"centroid"`
	// Direction is a unit in-plane world vector from the nearest pixel of the other mask to the deepest pixel: where the model sticks out for an over region, where it must grow for an under one.
	Direction map[string]float64 `json:"direction,omitempty"`
	Part      *comparePart       `json:"part,omitempty"`
	// Mirror is the id of the region that is this one's mirror image across a mirrored sculpt's plane, which names the same primitives.
	Mirror int `json:"mirror,omitempty"`
}

// comparePart is what a region is attributed to, read at a model pixel: the scene object, or the sculpt primitives nearest the surface point.
type comparePart struct {
	Object string `json:"object,omitempty"`
	// Ambiguous lists every object whose id colour is the pixel's, when more than one is.
	Ambiguous  []string                    `json:"ambiguous,omitempty"`
	Primitives []scenesculpt.SculptNearest `json:"primitives,omitempty"`
	// Name and Material are, for a region of colour, those of the first primitive.
	Name     string `json:"name,omitempty"`
	Material string `json:"material,omitempty"`
	// Point is the surface point the attribution was read at.
	Point *scenecore2.Vec `json:"point,omitempty"`
	// Side is the side of a mirrored sculpt's mirror plane the point is on, such as "+x" or "-x".
	Side string `json:"side,omitempty"`
}

// referenceView is one decoded view of the reference file, ready to compare.
type ReferenceView struct {
	Index int `json:"-" yaml:"-" xml:"-"`
	Spec  scenecore5.ReferenceView
	Img   image.Image     `json:"-" yaml:"-" xml:"-"`
	Rect  image.Rectangle `json:"-" yaml:"-" xml:"-"`
	Mask  mediacore.Mask
}

// Camera is the camera that shows rv's rectangle downsampled by the integer factor f into a w x h grid, as a search's masks are (f 1 and the rectangle's size for the rectangle itself): rv's own perspective camera, framing the w f x h f pixels from the rectangle's top-left corner, or the orthographic camera of its view at mpp metres per grid pixel with its anchor at grid pixel anchor. bounds sets the near and far planes.
func (rv ReferenceView) Camera(w, h, f int, mpp float64, anchor [2]float64, bounds math3d.AABB) (*scene3d.Camera, error) {
	c := rv.Spec.Camera
	if c == nil {
		return scenecore6.ReferenceCamera(rv.Spec.View, w, h, mpp, anchor, rv.Spec.Anchor.AnchorPoint(), bounds)
	}
	rw, rh := rv.Rect.Dx(), rv.Rect.Dy()
	fw, fh := w*f, h*f
	if fw != rw || fh != rh {
		// The same lens over a frame grown to whole grid pixels: the focal length and principal point stay, the field of view widens with the height.
		cc := *c
		focal := float64(rh) / 2 / math.Tan(c.FOV*math.Pi/360)
		cc.PrincipalPoint = []float64{float64(rw) / 2, float64(rh) / 2}
		if len(c.PrincipalPoint) == 2 {
			cc.PrincipalPoint = c.PrincipalPoint
		}
		cc.FOV = 2 * math.Atan(float64(fh)/(2*focal)) * 180 / math.Pi
		c = &cc
	}
	return scenecore6.PerspectiveReferenceCamera(c, fw, fh, bounds)
}

// FullCamera is the camera that shows rv's rectangle at its own size, scale and anchor.
func (rv ReferenceView) FullCamera(bounds math3d.AABB) (*scene3d.Camera, error) {
	return rv.Camera(rv.Rect.Dx(), rv.Rect.Dy(), 1, rv.Spec.MetresPerPixel, rv.Spec.Anchor.AnchorPixel(), bounds)
}

// directRefFlags holds the direct orthographic reference-image flags shared by kiln compare and kiln fit.
type DirectRefFlags struct {
	front  string
	right  string
	side   string
	left   string
	back   string
	top    string
	bottom string
	height float64
}

func (f *DirectRefFlags) Register(fs *flag.FlagSet) {
	fs.StringVar(&f.front, "ref-front", "", "direct front-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.right, "ref-right", "", "direct right-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.side, "ref-side", "", "alias for -ref-right: direct side-view orthographic reference PNG/JPEG `file`")
	fs.StringVar(&f.left, "ref-left", "", "direct left-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.back, "ref-back", "", "direct back-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.top, "ref-top", "", "direct top-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.StringVar(&f.bottom, "ref-bottom", "", "direct bottom-view orthographic reference PNG/JPEG `file` (alternative to *.reference.yaml)")
	fs.Float64Var(&f.height, "ref-height", 0, "optional physical model height in `metres` to pin scale for direct -ref-* images")
}

func (f *DirectRefFlags) Any() bool {
	return f.front != "" || f.right != "" || f.side != "" || f.left != "" || f.back != "" || f.top != "" || f.bottom != ""
}

func (f *DirectRefFlags) Validate() error {
	if f.right != "" && f.side != "" {
		return clicore.Usagef("pass either -ref-right or -ref-side, not both")
	}
	if math.IsNaN(f.height) || math.IsInf(f.height, 0) || f.height < 0 {
		return clicore.Usagef("-ref-height must be a positive number in metres, got %v", f.height)
	}
	if f.height > 0 && !f.Any() {
		return clicore.Usagef("-ref-height requires at least one direct -ref-* image flag")
	}
	return nil
}

// args is the direct reference flags as kiln fit takes them, in entries order, with -ref-height when set.
func (f *DirectRefFlags) Args() []string {
	var out []string
	for _, e := range f.entries() {
		out = append(out, "-ref-"+e.view, e.path)
	}
	if f.height > 0 {
		out = append(out, "-ref-height", strconv.FormatFloat(f.height, 'f', -1, 64))
	}
	return out
}

func (f *DirectRefFlags) entries() []struct{ view, path string } {
	right := f.right
	if right == "" {
		right = f.side
	}
	ordered := []struct{ view, path string }{
		{scenecore4.ViewFront, f.front},
		{scenecore4.ViewRight, right},
		{scenecore4.ViewLeft, f.left},
		{scenecore4.ViewBack, f.back},
		{scenecore4.ViewTop, f.top},
		{scenecore4.ViewBottom, f.bottom},
	}
	var out []struct{ view, path string }
	for _, e := range ordered {
		if e.path != "" {
			out = append(out, e)
		}
	}
	return out
}

// loadViews decodes each direct -ref-* image and derives deterministic orthographic framing
// from modelBounds (and f.height when specified) and the reference mask's foreground bounds.
func (f *DirectRefFlags) LoadViews(modelBounds math3d.AABB) ([]ReferenceView, []diag.Diagnostic) {
	entries := f.entries()
	views := make([]ReferenceView, 0, len(entries))
	var ds []diag.Diagnostic

	dx := float64(modelBounds.Max.X - modelBounds.Min.X)
	dy := float64(modelBounds.Max.Y - modelBounds.Min.Y)
	dz := float64(modelBounds.Max.Z - modelBounds.Min.Z)
	midX := float64(modelBounds.Min.X+modelBounds.Max.X) * 0.5
	midY := float64(modelBounds.Min.Y+modelBounds.Max.Y) * 0.5
	midZ := float64(modelBounds.Min.Z+modelBounds.Max.Z) * 0.5

	for i, e := range entries {
		img, err := ReadImage(e.path)
		if err != nil {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: e.path, Field: "ref-" + e.view,
				Message: fmt.Sprintf("cannot read the %s reference image: %v", e.view, err),
				Fix:     "point -ref-" + e.view + " at a readable PNG or JPEG file",
			})
			continue
		}
		rect := img.Bounds()
		if rect.Dx() > scenecore3.ReferenceMaxSide || rect.Dy() > scenecore3.ReferenceMaxSide {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: e.path, Field: "ref-" + e.view,
				Message: fmt.Sprintf("the image %s is %dx%d, more than %d px a side", e.path, rect.Dx(), rect.Dy(), scenecore3.ReferenceMaxSide),
				Fix:     fmt.Sprintf("downscale the image to at most %d px a side", scenecore3.ReferenceMaxSide),
			})
			continue
		}
		mask, _ := mediacore.ReferenceMask(img, rect, nil)
		minX, minY, maxX, maxY, ok := MaskBounds(mask)
		if !ok {
			ds = append(ds, diag.Diagnostic{
				Severity: diag.Error, Code: diag.CodeReferenceInvalid, Stage: diag.StageCompare, File: e.path, Field: "ref-" + e.view,
				Message: fmt.Sprintf("the %s reference image %s has no foreground silhouette", e.view, e.path),
				Fix:     "give the image an alpha channel or a uniform background colour around the subject",
			})
			continue
		}

		refW := float64(maxX - minX)
		refH := float64(maxY - minY)
		var modelR, modelU float64
		var anchorPx []float64
		var anchorPt []float64
		switch e.view {
		case scenecore4.ViewFront, scenecore4.ViewBack:
			modelR, modelU = dx, dy
			anchorPx = []float64{float64(minX+maxX) * 0.5, float64(maxY)}
			anchorPt = []float64{midX, float64(modelBounds.Min.Y), midZ}
		case scenecore4.ViewRight, scenecore4.ViewLeft:
			modelR, modelU = dz, dy
			anchorPx = []float64{float64(minX+maxX) * 0.5, float64(maxY)}
			anchorPt = []float64{midX, float64(modelBounds.Min.Y), midZ}
		default: // top, bottom
			modelR, modelU = dx, dz
			anchorPx = []float64{float64(minX+maxX) * 0.5, float64(minY+maxY) * 0.5}
			anchorPt = []float64{midX, midY, midZ}
		}

		var mpp float64
		if f.height > 0 {
			if e.view == scenecore4.ViewTop || e.view == scenecore4.ViewBottom {
				if dy > 1e-9 && modelU > 1e-9 {
					mpp = (modelU * (f.height / dy)) / refH
				} else {
					mpp = f.height / refH
				}
			} else {
				mpp = f.height / refH
			}
		} else {
			var mppR, mppU float64
			if modelR > 1e-9 {
				mppR = modelR / refW
			}
			if modelU > 1e-9 {
				mppU = modelU / refH
			}
			mpp = max(mppR, mppU)
			if !(mpp > 0) {
				mpp = 1.0 / max(refW, refH)
			}
		}

		views = append(views, ReferenceView{
			Index: i,
			Spec: scenecore5.ReferenceView{
				View:           e.view,
				Image:          e.path,
				MetresPerPixel: mpp,
				Anchor: scenecore3.ReferenceAnchor{
					Pixel: anchorPx,
					Point: anchorPt,
				},
			},
			Img:  img,
			Rect: rect,
			Mask: mask,
		})
	}
	return views, ds
}

func MaskBounds(m mediacore.Mask) (minX, minY, maxX, maxY int, ok bool) {
	minX, minY = m.W, m.H
	for y := range m.H {
		row := y * m.W
		for x := range m.W {
			if m.Bits[row+x] {
				if x < minX {
					minX = x
				}
				if x+1 > maxX {
					maxX = x + 1
				}
				if y < minY {
					minY = y
				}
				if y+1 > maxY {
					maxY = y + 1
				}
				ok = true
			}
		}
	}
	return minX, minY, maxX, maxY, ok
}

func CompareStem(inPath string) string {
	switch {
	case clicore.IsSculptPath(inPath):
		return strings.TrimSuffix(clicore.SceneBase(inPath), ".sculpt")
	case clicore.IsCADFile(inPath):
		return strings.TrimSuffix(clicore.SceneBase(inPath), ".cad")
	case clicore.IsAssemblyFile(inPath):
		return strings.TrimSuffix(clicore.SceneBase(inPath), ".assembly")
	case clicore.IsStandaloneModelPath(inPath):
		return strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
	default:
		return clicore.SceneBase(inPath)
	}
}

// compareView1 compares the model's mask in rv's view, rendered by cam, with the reference's and attributes each region to the model's part there.
func CompareView1(m CompareModel, rv ReferenceView, cam *scene3d.Camera, mask mediacore.Mask) (*mediacore.MaskComparison, CompareView) {
	c := mediacore.CompareMasks(mask, rv.Mask, compareMaxRegions)
	v := newCompareView(rv, cam, c)
	for k, r := range c.Regions {
		v.Regions[k].Part = m.attribute(cam, mask.W, mask.H, r.Attribution)
	}
	switch m := m.(type) {
	case *SculptModel:
		m.pairMirrors(&v)
	case *sculptMeshModel:
		m.sculpt.pairMirrors(&v)
	}
	return c, v
}

// pairMirrors, for a sculpt that mirrors on one of the view's axes, marks each region's part with the side of the mirror plane its point is on, and pairs each region with its mirror image: the region of the same kind whose centroid mirrors its own within 2 pixels and whose area is within a fifth of its own. The smaller of a pair (the later in the list) then takes the larger's attribution, reflected: the same primitives, each with mirrored flipped, and the reflected point. So both halves of a symmetric mismatch name the same authored primitive, rather than whichever primitive a tie at two deepest pixels that do not quite mirror happened to favour. A pair is left as attributed when the larger's primitives include one that does not mirror, whose reflection is not part of the sculpt.
func (s *SculptModel) pairMirrors(v *CompareView) {
	axis := strings.ToLower(strings.TrimSpace(s.Doc.Mirror))
	if axis == "" || (axis != v.Axes.Right[1:] && axis != v.Axes.Up[1:]) {
		return
	}
	c := int(axis[0] - 'x')
	other := v.Axes.Up[1:]
	if axis == other {
		other = v.Axes.Right[1:]
	}
	for i := range v.Regions {
		if p := v.Regions[i].Part; p != nil && p.Point != nil {
			p.Side = "+" + axis
			if p.Point[c] < 0 {
				p.Side = "-" + axis
			}
		}
	}
	tol := 2 * v.MetresPerPixel
	paired := make([]bool, len(v.Regions))
	for i := range v.Regions {
		a := &v.Regions[i]
		if paired[i] || math.Abs(a.Centroid[axis]) <= tol {
			continue
		}
		best, bestErr := -1, 0.0
		for j := i + 1; j < len(v.Regions); j++ {
			b := &v.Regions[j]
			if paired[j] || b.Kind != a.Kind || math.Abs(b.Area-a.Area) > 0.2*max(a.Area, b.Area) {
				continue
			}
			e := math.Hypot(a.Centroid[axis]+b.Centroid[axis], a.Centroid[other]-b.Centroid[other])
			if e <= tol && (best < 0 || e < bestErr) {
				best, bestErr = j, e
			}
		}
		if best < 0 {
			continue
		}
		paired[i], paired[best] = true, true
		a.Mirror, v.Regions[best].Mirror = v.Regions[best].ID, a.ID
		if part := s.reflectPart(a.Part, c, axis); part != nil {
			v.Regions[best].Part = part
		}
	}
}

// reflectPart is part reflected across the mirror plane on axis c: its point reflected and each primitive's mirrored flipped, or nil when part names a primitive that does not mirror.
func (s *SculptModel) reflectPart(part *comparePart, c int, axis string) *comparePart {
	if part == nil || part.Point == nil {
		return nil
	}
	out := &comparePart{Primitives: make([]scenesculpt.SculptNearest, len(part.Primitives))}
	for k, n := range part.Primitives {
		i, ok := suggestPrimIndex(n.Path)
		if !ok || i >= len(s.Doc.Primitives) || (s.Doc.Primitives[i].Mirror != nil && !*s.Doc.Primitives[i].Mirror) {
			return nil
		}
		n.Mirrored = !n.Mirrored
		out.Primitives[k] = n
	}
	pt := *part.Point
	pt[c] = -pt[c]
	out.Point = &pt
	out.Side = "+" + axis
	if pt[c] < 0 {
		out.Side = "-" + axis
	}
	return out
}

// loadReferenceViews reads every view's image, checks its rectangle and background, and takes its mask. A problem with an image is a reference-invalid error on its line.
func LoadReferenceViews(refPath string, data []byte, doc *scenecore6.ReferenceDoc) ([]ReferenceView, []diag.Diagnostic) {
	var views []ReferenceView
	var ds []diag.Diagnostic
	for i, v := range doc.Views {
		field := func(key string) string { return fmt.Sprintf("views[%d].%s", i, key) }
		path := v.Image
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(refPath), filepath.FromSlash(path))
		}
		img, err := ReadImage(path)
		if err != nil {
			ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("image"), "point image at a PNG or JPEG file, relative to the reference file", "cannot read the %s image: %v", v.View, err))
			continue
		}
		b := img.Bounds()
		rect := b
		if v.Rect != nil {
			rect = image.Rect(v.Rect[0], v.Rect[1], v.Rect[0]+v.Rect[2], v.Rect[1]+v.Rect[3]).Add(b.Min)
			if !rect.In(b) {
				ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("rect"), fmt.Sprintf("keep rect inside the %dx%d image", b.Dx(), b.Dy()), "rect %v reaches outside the %dx%d image %s", v.Rect, b.Dx(), b.Dy(), v.Image))
				continue
			}
		} else if b.Dx() > scenecore3.ReferenceMaxSide || b.Dy() > scenecore3.ReferenceMaxSide {
			ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("image"), fmt.Sprintf("crop the view with rect, or downscale the image to at most %d px a side and scale metresPerPixel with it", scenecore3.ReferenceMaxSide), "the image %s is %dx%d, more than %d px a side", v.Image, b.Dx(), b.Dy(), scenecore3.ReferenceMaxSide))
			continue
		}
		var bg *color.RGBA
		if v.Background != "" {
			c, err := climesh.ParseHexColor(v.Background)
			if err != nil {
				ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, field("background"), "write the colour as '#rrggbb'", "%v", err))
				continue
			}
			bg = &c
		}
		if v.View == scenecore3.ReferencePerspective {
			if v.Camera == nil {
				ds = append(ds, scenecore3.ReferenceDiagnostic(refPath, data, fmt.Sprintf("views[%d].view", i), "run kiln reference -perspective "+filepath.Base(refPath)+" to solve the camera from the view's solve measurements", "the perspective view has no camera yet"))
				continue
			}
			v.MetresPerPixel, v.Anchor = perspectiveFrame(v.Camera, rect.Dx(), rect.Dy())
		}
		mask, _ := mediacore.ReferenceMask(img, rect, bg)
		views = append(views, ReferenceView{Index: i, Spec: v, Img: img, Rect: rect, Mask: mask})
	}
	return views, ds
}

// perspectiveFrame is the scale and anchor kiln compare reports a perspective view's lengths in: the world size of a pixel at the origin's depth, and the pixel the origin appears at. They hold exactly only on the plane through the origin facing the camera.
func perspectiveFrame(c *scenecore5.ReferenceCamera, w, h int) (float64, scenecore3.ReferenceAnchor) {
	cam, err := scenecore6.PerspectiveReferenceCamera(c, w, h, math3d.AABB{})
	anchor := scenecore3.ReferenceAnchor{Pixel: []float64{float64(w) / 2, float64(h) / 2}, Point: []float64{0, 0, 0}}
	if err != nil {
		return 1, anchor
	}
	fx, fy, cx, cy := scenecore5.PerspectiveIntrinsics(cam, w, h)
	rel := scenecore3.Vec3Scale(scenecore3.V64(cam.Pos), -1)
	z := scenecore3.Vec3Dot(rel, scenecore3.V64(cam.Forward()))
	if !(z > 0) {
		return 1 / fy, anchor
	}
	anchor.Pixel = []float64{cx + fx*scenecore3.Vec3Dot(rel, scenecore3.V64(cam.Right()))/z, cy - fy*scenecore3.Vec3Dot(rel, scenecore3.V64(cam.Up()))/z}
	return z / fy, anchor
}

// readImage decodes a PNG or JPEG file.
func ReadImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, lfsguard.Explain(path, fmt.Errorf("%s: %w", path, err))
	}
	return img, nil
}

// compareModel is the model a reference is compared with: a scene drawn through the object-ID pass, or a sculpt's field.
type CompareModel interface {
	Bounds() math3d.AABB
	// silhouette renders the model's mask in a w x h view of cam and keeps what attribute reads.
	Silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error)
	// attribute names the part at pixel px of the last silhouette.
	attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart
	Close()
}

// sculptModel compares a sculpt through its exact field silhouette, in sculpt space.
type SculptModel struct {
	Doc   *scenesculpt.SculptDoc `json:"-" yaml:"-" xml:"-"`
	field *sceneclothedit2.SculptField
	// depth is the last silhouette's, for a sculpt that is one surface; with shells attribute looks for the nearest one.
	depth []float64
	Data  []byte `json:"-" yaml:"-" xml:"-"`
}

func LoadSculptModel(path string) (CompareModel, []diag.Diagnostic, error) {
	return LoadSculptModelVars(path, scenecore3.Vars{})
}

// LoadSculptModelVars is LoadSculptModel with vars in place of the file's own params and seed.
func LoadSculptModelVars(path string, vars scenecore3.Vars) (CompareModel, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, ds := sceneparams.ParseSculptVars(path, raw, vars)
	if len(ds) > 0 {
		return nil, ds, nil
	}
	field, err := sceneclothedit2.CompileSculpt(parsed, 0)
	if err != nil {
		return nil, sceneclothedit2.SculptErrorDiagnostics(context.Background(), path, raw, parsed, 0, err), nil
	}
	ds = append(ds, sceneclothedit2.SculptThinDiagnostics(path, raw, field)...)
	ds = append(ds, sceneclothedit2.SculptColorBlendDiagnostics(path, raw, field)...)
	ds = append(ds, sceneclothedit2.SculptGroupDiagnostics(path, raw, field)...)
	ds = append(ds, sceneclothedit2.SculptNoteDiagnostics(path, raw, field)...)
	return &SculptModel{Doc: parsed, field: field, Data: raw}, ds, nil
}

func (s *SculptModel) Bounds() math3d.AABB { return s.field.Bounds() }

func (s *SculptModel) Silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error) {
	bits, depth := s.field.Silhouette(cam, w, h)
	s.depth = depth
	return mediacore.Mask{W: w, H: h, Bits: bits}, nil
}

func (s *SculptModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	t := s.depth[px.Y*w+px.X]
	if s.field.HasShells() {
		t = s.field.SurfaceDepth(cam, w, h, px.X, px.Y)
	}
	if math.IsNaN(t) {
		return nil
	}
	o, d := scenecore5.PixelRay(cam, w, h, float64(px.X)+0.5, float64(px.Y)+0.5)
	return s.partAt([3]float64{o[0] + d[0]*t, o[1] + d[1]*t, o[2] + d[2]*t})
}

// partAt names the primitives nearest to p, a point on the surface.
func (s *SculptModel) partAt(p [3]float64) *comparePart {
	near := s.field.NearestPrimitives(p, 2)
	for i := range near {
		near[i].Line, _ = scenesculpt.SculptFieldLine(s.Data, near[i].Path)
		near[i].Distance = R4f(near[i].Distance)
	}
	return &comparePart{Primitives: near, Point: &scenecore2.Vec{R4f(p[0]), R4f(p[1]), R4f(p[2])}}
}

// colorPart is part with what gives its point its colour first: the paint that covers it, or else the nearest primitive, by its name and material.
func (s *SculptModel) colorPart(part *comparePart) *comparePart {
	if part == nil || part.Point == nil {
		return part
	}
	p := *part.Point
	if n, ok := s.field.PaintAt([3]float64{p[0], p[1], p[2]}); ok {
		n.Line, _ = scenesculpt.SculptFieldLine(s.Data, n.Path)
		n.Distance = R4f(n.Distance)
		part.Primitives = append([]scenesculpt.SculptNearest{n}, part.Primitives...)
	}
	if len(part.Primitives) > 0 {
		if i, ok := suggestPrimIndex(part.Primitives[0].Path); ok && i < len(s.Doc.Primitives) {
			part.Name, part.Material = s.Doc.Primitives[i].Name, s.Doc.Primitives[i].Material
		}
	}
	return part
}

func (s *SculptModel) Close() {}

// sculptMeshModel is a sculpt whose silhouettes come from a mesh built of it, drawn by the preview rasterizer, and whose parts are its primitives.
type sculptMeshModel struct {
	*SceneModel
	sculpt *SculptModel
}

func (m *sculptMeshModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	part := m.SceneModel.attribute(cam, w, h, px)
	if part == nil || part.Point == nil {
		return part
	}
	return m.sculpt.partAt(*part.Point)
}

// OverMesh is s compared by sc, a mesh of it in its own space, when it has separate shells: tracing dozens of finely sampled shells through every pixel takes a minute of CPU time where drawing the mesh takes a second. Without shells it is s itself, whose field is quick to trace and exact.
func (s *SculptModel) OverMesh(path string, sc *sceneclothedit1.Scene) (CompareModel, []diag.Diagnostic, error) {
	if !s.field.HasShells() {
		return s, nil, nil
	}
	m, ds, err := NewSceneCompareModel(path, sc, "", nil)
	sm, ok := m.(*SceneModel)
	if !ok {
		return m, ds, err
	}
	sm.Fast = true
	return &sculptMeshModel{SceneModel: sm, sculpt: s}, ds, err
}

// cadModel compares a compiled *.cad.yaml assembly via exact double-precision orthographic triangle rasterization.
type cadModel struct {
	asm     *cadcompile.CompiledAssembly
	depth   []float64
	partIdx []int32
	// bottom is the lowest point of the whole file, -target or not.
	bottom float64
}

func LoadCADModel(path, target string, params clicore.ParamFlag) (CompareModel, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	parsed, ds := cadcore.Parse(path, raw)
	if diag.HasErrors(ds) || parsed == nil {
		return nil, ds, nil
	}
	if ods := (clicore.CadOverrides{Values: params}).Apply(parsed, path); len(ods) > 0 {
		return nil, append(ds, ods...), nil
	}
	asm, compDiags := clicore.CompileCAD(parsed)
	ds = append(ds, compDiags...)
	if diag.HasErrors(ds) || asm == nil {
		return nil, ds, nil
	}
	bottom := float64(asm.AABB().Min.Y)
	if target != "" {
		var kept []cadcompile.CompiledPart
		b := cadcore.EmptyBBox()
		for _, p := range asm.Parts {
			if p.Name == target || strings.HasPrefix(p.Name, target+"/") {
				kept = append(kept, p)
				b.ExpandBox(p.Bounds)
			}
		}
		if len(kept) == 0 {
			return nil, ds, clicore.Usagef("-target: no CAD part named %q", target)
		}
		filtered := *asm
		filtered.Parts = kept
		filtered.Bounds = b
		asm = &filtered
	}
	if len(asm.Parts) == 0 || asm.Bounds.IsEmpty() {
		return nil, append(ds, climesh.EmptyRenderDiag(path, nil, renderlookdev.Stats{})), nil
	}
	return &cadModel{asm: asm, bottom: bottom}, ds, nil
}

func (c *cadModel) Bounds() math3d.AABB { return c.asm.AABB() }

func (c *cadModel) Silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error) {
	bits, depth, partIdx := c.asm.Silhouette(cam, w, h)
	c.depth = depth
	c.partIdx = partIdx
	return mediacore.Mask{W: w, H: h, Bits: bits}, nil
}

func (c *cadModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	idx := px.Y*w + px.X
	if idx < 0 || idx >= len(c.partIdx) || c.partIdx[idx] < 0 {
		return nil
	}
	pi := int(c.partIdx[idx])
	t := c.depth[idx]
	part := &comparePart{Object: c.asm.Parts[pi].Name}
	if !math.IsNaN(t) {
		o, d := scenecore5.PixelRay(cam, w, h, float64(px.X)+0.5, float64(px.Y)+0.5)
		p := [3]float64{o[0] + d[0]*t, o[1] + d[1]*t, o[2] + d[2]*t}
		part.Point = &scenecore2.Vec{R4f(p[0]), R4f(p[1]), R4f(p[2])}
	}
	return part
}

func (c *cadModel) Close() {}

// loadAssemblyCompareModel compiles a *.assembly.yaml into a *scene.Scene for silhouette comparison (see loadAssemblyGeometry).
func LoadAssemblyCompareModel(inPath, target string) (CompareModel, []diag.Diagnostic, error) {
	sc, _, _, ds, err := LoadAssemblyGeometry(inPath, scenecore3.Vars{})
	if err != nil || sc == nil {
		return nil, ds, err
	}
	return NewSceneCompareModel(inPath, sc, target, ds)
}

// loadAssemblyGeometry compiles a *.assembly.yaml, with vars replacing its params and seed, into a *scene.Scene of its geometry, tagging each part's drawables with its assembly part ID (or partID/subpart for multi-part CAD entries) without running expensive procedural PBR texture synthesis. The scene is nil when a diagnostic is an error.
func LoadAssemblyGeometry(inPath string, vars scenecore3.Vars) (*sceneclothedit1.Scene, *sceneassembly.AssemblyDoc, []byte, []diag.Diagnostic, error) {
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	asmDoc, ds := sceneassembly.ParseAssemblyVars(inPath, raw, vars)
	if diag.HasErrors(ds) || asmDoc == nil {
		return nil, nil, raw, ds, nil
	}
	ds = append(ds, formspec.AngleUnits(inPath, raw, "assembly")...)
	baseDir := filepath.Dir(inPath)
	resolvePartPath := func(rel string) string {
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(baseDir, filepath.FromSlash(rel))
	}
	loadedParts := make([]sceneassembly.LoadedAssemblyPart, 0, len(asmDoc.Parts))
	for i, part := range asmDoc.Parts {
		var (
			sc     *sceneclothedit1.Scene
			pdiags []diag.Diagnostic
		)
		// Strip material/bake flags when loading for silhouette comparison only.
		geomPart := part
		geomPart.Material = ""
		geomPart.BakePBR = false
		switch {
		case part.Sculpt != "":
			o := AssemblySculptOptions(geomPart)
			o.ColorTexture, o.NormalMap, o.AOMap, o.ORMMap = "off", "off", "off", "off"
			o.Vars = clicore.SculptPartVars(inPath, i, part, asmDoc.Seed)
			var b *clicore.SculptBuild
			if b, pdiags, err = clicore.LoadAssemblySculpt(resolvePartPath(part.Sculpt), o); b != nil {
				sc = b.Scene
			}
			clicore.LocateFields(inPath, raw, pdiags)
		case part.CAD != "":
			sc, _, pdiags, err = clicore.LoadAssemblyCAD(resolvePartPath(part.CAD), clicore.PartOverrides(inPath, raw, i, part))
		default:
			src := resolvePartPath(part.Model)
			sc, pdiags, _, err = LoadBakeInput(src)
			if err == nil && !diag.HasErrors(pdiags) && len(part.HideMaterials) > 0 {
				var unmatched *sceneprop.UnmatchedHide
				unmatched, err = sceneprop.FilterModelMaterials(sc, src, part.HideMaterials)
				pdiags = append(pdiags, unmatched.Diagnostics(inPath, raw, i, part.ID, part.Model, part.HideMaterials)...)
			}
		}
		ds = append(ds, pdiags...)
		if err != nil {
			return nil, nil, raw, ds, fmt.Errorf("part %q: %w", part.ID, err)
		}
		if diag.HasErrors(pdiags) || sc == nil || sc.Built == nil {
			return nil, nil, raw, ds, nil
		}
		// Attribute drawables cleanly to the assembly part ID.
		multi := len(sc.Built.Drawables) > 1
		for _, d := range sc.Built.Drawables {
			if d == nil {
				continue
			}
			if !multi || d.Object == "" || d.Object == part.ID {
				d.Object = part.ID
			} else {
				d.Object = part.ID + "/" + d.Object
			}
		}
		loadedParts = append(loadedParts, sceneassembly.LoadedAssemblyPart{Spec: part, Scene: sc})
	}
	mergedSc, _, rds, err := sceneface.MergeAssemblyParts(inPath, asmDoc.Name, loadedParts)
	ds = append(ds, rds...)
	if err != nil {
		return nil, nil, raw, ds, err
	}
	authorbuild.SyncSceneIDs(mergedSc)
	return mergedSc, asmDoc, raw, ds, nil
}

// loadStandaloneCompareModel loads a standalone .glb/.gltf/.obj/.stl model for silhouette comparison,
// preserving named glTF child nodes as drawable Object IDs so regions attribute to model sub-objects.
func LoadStandaloneCompareModel(inPath, target string) (CompareModel, []diag.Diagnostic, error) {
	sc, ds, _, err := LoadBakeInput(inPath)
	if err != nil {
		return nil, nil, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, ds, nil
	}
	NameModelNodes(sc)
	return NewSceneCompareModel(inPath, sc, target, ds)
}

// nameModelNodes attributes the drawables of an imported model to their named child nodes, so a multi-part .glb has one object per part.
func NameModelNodes(sc *sceneclothedit1.Scene) {
	for _, d := range sc.Built.Drawables {
		if d == nil || d.Node == nil || d.Node.Name == "" {
			continue
		}
		if d.Node.Name != "main" {
			d.Object = d.Node.Name
			if sc.Built.Objects == nil {
				sc.Built.Objects = map[string]*scene3d.Node{}
			}
			if _, exists := sc.Built.Objects[d.Node.Name]; !exists {
				sc.Built.Objects[d.Node.Name] = d.Node
			}
		}
	}
}

// NewSceneCompareModel compares sc, or with target only that object of it and its descendants, by what it draws; ds are findings to pass on.
func NewSceneCompareModel(path string, sc *sceneclothedit1.Scene, target string, ds []diag.Diagnostic) (CompareModel, []diag.Diagnostic, error) {
	restore := func() {}
	if target != "" {
		var err error
		if restore, err = scenecore6.ApplyVisibility(sc.Built, []string{target}, nil); err != nil {
			return nil, ds, clicore.Usagef("-target: %v", err)
		}
	}
	box, ok, err := scenecore8.TargetBounds(sc.Built, target)
	if err != nil {
		restore()
		return nil, ds, clicore.Usagef("-target: %v", err)
	}
	if !ok {
		restore()
		return nil, append(ds, climesh.EmptyRenderDiag(path, nil, renderlookdev.Stats{})), nil
	}
	return &SceneModel{Sc: sc, Box: box, Ids: ObjectIDColors(sc.Built), Restore: restore}, ds, nil
}

// sceneModel compares a scene through its exact, single-sampled object-ID pass.
type SceneModel struct {
	Sc      *sceneclothedit1.Scene `json:"-" yaml:"-" xml:"-"`
	Box     math3d.AABB            `json:"-" yaml:"-" xml:"-"`
	Ids     []idColor
	idImg   *image.RGBA
	Restore func() `json:"-" yaml:"-" xml:"-"`
	// Fast draws the silhouette with the preview rasterizer, seconds sooner than the object-ID pass on the CPU of a big model, and names the object at a pixel by casting a ray through it.
	Fast bool
}

// idColor is one object's id colour, 0xrrggbb; a sorted slice of them is the inverse of the id pass.
type idColor struct {
	rgb uint32
	id  string
}

// objectIDColors lists the id colour of every drawn object, sorted by colour then id, so a colour two ids share can be reported as ambiguous.
func ObjectIDColors(b *scenemodel.Built) []idColor {
	var out []idColor
	add := func(id string) {
		if id != "" {
			out = append(out, idColor{rgb: uint32(scenemodel.ObjectIDColor(id)) >> 8, id: id})
		}
	}
	for _, d := range b.Drawables {
		if d != nil {
			add(d.Object)
		}
	}
	for _, t := range b.TerrainList {
		if t != nil {
			add(t.Object)
		}
	}
	slices.SortFunc(out, func(a, b idColor) int { return cmp.Or(cmp.Compare(a.rgb, b.rgb), strings.Compare(a.id, b.id)) })
	return slices.Compact(out)
}

func (s *SceneModel) Bounds() math3d.AABB { return s.Box }

func (s *SceneModel) Silhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error) {
	if s.Fast {
		return s.fastSilhouette(cam, w, h)
	}
	sess, err := renderanime.NewSession(s.Sc.Built, rendercore.Options{W: w, H: h})
	if err != nil {
		return mediacore.Mask{}, err
	}
	defer sess.Close()
	img, err := sess.FramePass(cam, renderpasses.PassID)
	if err != nil {
		return mediacore.Mask{}, err
	}
	s.idImg = img
	mask := mediacore.NewMask(w, h)
	for y := range h {
		for x := range w {
			i := img.PixOffset(x, y)
			// The id pass clears to black and no id colour is black.
			mask.Bits[y*w+x] = img.Pix[i]|img.Pix[i+1]|img.Pix[i+2] != 0
		}
	}
	return mask, nil
}

func (s *SceneModel) fastSilhouette(cam *scene3d.Camera, w, h int) (mediacore.Mask, error) {
	mask := mediacore.NewMask(w, h)
	img, _, err := renderanime.FastPreview(s.Sc.Built, cam, renderlookdev.FastPreviewOptions{W: w, H: h, Shading: renderlookdev.ShadingSilhouette, Transparent: true})
	// A view the model lies outside of draws nothing, which its caller reports.
	if err != nil && !errors.Is(err, rendercore.ErrEmptyRender) {
		return mask, err
	}
	if img == nil {
		return mask, nil
	}
	for y := range h {
		for x := range w {
			mask.Bits[y*w+x] = img.Pix[img.PixOffset(x, y)+3] >= 128
		}
	}
	return mask, nil
}

func (s *SceneModel) attribute(cam *scene3d.Camera, w, h int, px image.Point) *comparePart {
	if s.Fast {
		picks := scenetemple.PickPixels(s.Sc, cam, w, h, [][2]int{{px.X, px.Y}})
		if len(picks) != 1 || !picks[0].Hit {
			return nil
		}
		return &comparePart{Object: picks[0].Object, Point: picks[0].Pos}
	}
	i := s.idImg.PixOffset(px.X, px.Y)
	rgb := uint32(s.idImg.Pix[i])<<16 | uint32(s.idImg.Pix[i+1])<<8 | uint32(s.idImg.Pix[i+2])
	k, _ := slices.BinarySearchFunc(s.Ids, rgb, func(c idColor, v uint32) int { return cmp.Compare(c.rgb, v) })
	var ids []string
	for ; k < len(s.Ids) && s.Ids[k].rgb == rgb; k++ {
		ids = append(ids, s.Ids[k].id)
	}
	part := &comparePart{}
	switch len(ids) {
	case 0:
		return nil
	case 1:
		part.Object = ids[0]
	default:
		part.Ambiguous = ids
	}
	if picks := scenetemple.PickPixels(s.Sc, cam, w, h, [][2]int{{px.X, px.Y}}); len(picks) == 1 && picks[0].Hit {
		part.Point = picks[0].Pos
	}
	return part
}

func (s *SceneModel) Close() { s.Restore() }

// viewFrame maps a view's rectangle pixels to world coordinates: image right and up are the world axes rightAxis and upAxis with signs rightSign and upSign, and pixel edge (ax, ay) is at in-plane coordinates (p·right, p·up).
type viewFrame struct {
	mpp               float64
	ax, ay            float64
	pr, pu            float64
	rightAxis, upAxis string
	rightSign, upSign float64
	rightName, upName string
	rightOpp, upOpp   string
}

func newViewFrame(rv ReferenceView, cam *scene3d.Camera) viewFrame {
	f := viewFrame{mpp: rv.Spec.MetresPerPixel}
	anchor := rv.Spec.Anchor.AnchorPixel()
	f.ax, f.ay = anchor[0], anchor[1]
	p := rv.Spec.Anchor.AnchorPoint()
	right, up := cam.Right(), cam.Up()
	f.rightAxis, f.rightSign = worldAxis(right)
	f.upAxis, f.upSign = worldAxis(up)
	f.pr = f.rightSign * float64(component(p, f.rightAxis))
	f.pu = f.upSign * float64(component(p, f.upAxis))
	f.rightName, f.rightOpp = signedAxis(f.rightAxis, f.rightSign), signedAxis(f.rightAxis, -f.rightSign)
	f.upName, f.upOpp = signedAxis(f.upAxis, f.upSign), signedAxis(f.upAxis, -f.upSign)
	return f
}

// worldAxis is the world axis v points along and its sign; the reference views' axes are exact world axes.
func worldAxis(v math3d.Vec3) (string, float64) {
	ax, ay, az := math.Abs(float64(v.X)), math.Abs(float64(v.Y)), math.Abs(float64(v.Z))
	switch {
	case ax >= ay && ax >= az:
		return "x", sign(v.X)
	case ay >= az:
		return "y", sign(v.Y)
	}
	return "z", sign(v.Z)
}

func sign(v float32) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func component(v math3d.Vec3, axis string) float32 {
	switch axis {
	case "x":
		return v.X
	case "y":
		return v.Y
	}
	return v.Z
}

func signedAxis(axis string, s float64) string {
	if s < 0 {
		return "-" + axis
	}
	return "+" + axis
}

// world is the world coordinate on the right axis of image column edge x, and on the up axis of row edge y.
func (f viewFrame) world(x, y float64) (r, u float64) {
	return f.rightSign * (f.pr + (x-f.ax)*f.mpp), f.upSign * (f.pu + (f.ay-y)*f.mpp)
}

// extent is a mask box's [min, max] on the right and up axes.
func (f viewFrame) extent(b *mediacore.MaskBox) (r, u *[2]float64) {
	if b == nil {
		return nil, nil
	}
	r0, u0 := f.world(float64(b.MinX), float64(b.MinY))
	r1, u1 := f.world(float64(b.MaxX), float64(b.MaxY))
	return &[2]float64{R4f(math.Min(r0, r1)), R4f(math.Max(r0, r1))}, &[2]float64{R4f(math.Min(u0, u1)), R4f(math.Max(u0, u1))}
}

func newCompareView(rv ReferenceView, cam *scene3d.Camera, c *mediacore.MaskComparison) CompareView {
	f := newViewFrame(rv, cam)
	mpp2 := f.mpp * f.mpp
	v := CompareView{
		View: rv.Spec.View, Image: rv.Spec.Image, Width: c.W, Height: c.H, MetresPerPixel: f.mpp,
		Axes:           CompareAxes{Right: f.rightName, Up: f.upName},
		IoU:            R4f(c.IoU),
		Area:           compareArea{Reference: R4f(float64(c.Reference) * mpp2), Model: R4f(float64(c.Model) * mpp2), Delta: R4f(float64(c.Model-c.Reference) * mpp2)},
		Extent:         map[string]extent2{},
		Edges:          map[string]float64{},
		Size:           map[string]float64{},
		CentroidDelta:  map[string]float64{},
		Regions:        []CompareRegion{},
		RegionsOmitted: c.Omitted,
	}
	if rv.Spec.Camera != nil {
		v.Projection = scenecore3.ReferencePerspective
	}
	if c.Reference > 0 {
		v.Area.DeltaPercent = R4f(float64(c.Model-c.Reference) / float64(c.Reference) * 100)
	}
	mr, mu := f.extent(c.ModelBox)
	rr, ru := f.extent(c.ReferenceBox)
	v.Extent[f.rightAxis] = extent2{Reference: rr, Model: mr}
	v.Extent[f.upAxis] = extent2{Reference: ru, Model: mu}
	if c.ModelBox != nil && c.ReferenceBox != nil {
		m, r := c.ModelBox, c.ReferenceBox
		v.Edges[f.rightName] = R4f(float64(m.MaxX-r.MaxX) * f.mpp)
		v.Edges[f.rightOpp] = R4f(float64(r.MinX-m.MinX) * f.mpp)
		v.Edges[f.upName] = R4f(float64(r.MinY-m.MinY) * f.mpp)
		v.Edges[f.upOpp] = R4f(float64(m.MaxY-r.MaxY) * f.mpp)
		v.Size[f.rightAxis] = R4f(float64(m.MaxX-m.MinX) / float64(r.MaxX-r.MinX))
		v.Size[f.upAxis] = R4f(float64(m.MaxY-m.MinY) / float64(r.MaxY-r.MinY))
		mcr, mcu := f.world(c.ModelCentroid[0], c.ModelCentroid[1])
		rcr, rcu := f.world(c.ReferenceCentroid[0], c.ReferenceCentroid[1])
		v.CentroidDelta[f.rightAxis] = R4f(mcr - rcr)
		v.CentroidDelta[f.upAxis] = R4f(mcu - rcu)
	}
	for k, r := range c.Regions {
		cr, cu := f.world(r.Centroid[0], r.Centroid[1])
		reg := CompareRegion{
			ID: k + 1, Kind: r.Kind, Area: R4f(float64(r.Pixels) * mpp2), Depth: R4f(r.Depth * f.mpp),
			Pixel:    [2]int{r.Deepest.X, r.Deepest.Y},
			Centroid: map[string]float64{f.rightAxis: R4f(cr), f.upAxis: R4f(cu)},
		}
		dx, dy := float64(r.Deepest.X-r.Site.X), float64(r.Site.Y-r.Deepest.Y)
		if l := math.Hypot(dx, dy); l > 0 {
			reg.Direction = map[string]float64{f.rightAxis: R4f(f.rightSign * dx / l), f.upAxis: R4f(f.upSign * dy / l)}
		}
		v.Regions = append(v.Regions, reg)
	}
	return v
}

// compareLine is a view's one-line summary: IoU, area change and the edge the model misses most by.
func CompareLine(v CompareView) string {
	s := fmt.Sprintf("%s iou %.3f area %+.1f%%", v.View, v.IoU, v.Area.DeltaPercent)
	sides := []struct{ name, key string }{{"top", v.Axes.Up}, {"bottom", flipAxis(v.Axes.Up)}, {"left", flipAxis(v.Axes.Right)}, {"right", v.Axes.Right}}
	best, bestV := "", 0.0
	for _, sd := range sides {
		if e, ok := v.Edges[sd.key]; ok && math.Abs(e) > math.Abs(bestV) {
			best, bestV = fmt.Sprintf("%s (%s)", sd.name, sd.key), e
		}
	}
	if best != "" {
		s += fmt.Sprintf(" %s %+.3f m", best, bestV)
	}
	return s + fmt.Sprintf(", %d regions", len(v.Regions)+v.RegionsOmitted)
}

func flipAxis(s string) string {
	if t, ok := strings.CutPrefix(s, "+"); ok {
		return "-" + t
	}
	return "+" + strings.TrimPrefix(s, "-")
}

// padTiles grows every tile to the largest width and height among them, padding with the sheet's background, since LabeledSheet takes tiles of one size.
func PadTiles(tiles []*image.RGBA) []*image.RGBA {
	w, h := 0, 0
	for _, t := range tiles {
		w, h = max(w, t.Rect.Dx()), max(h, t.Rect.Dy())
	}
	out := make([]*image.RGBA, len(tiles))
	for i, t := range tiles {
		if t.Rect.Dx() == w && t.Rect.Dy() == h {
			out[i] = t
			continue
		}
		p := image.NewRGBA(image.Rect(0, 0, w, h))
		for k := 0; k < len(p.Pix); k += 4 {
			p.Pix[k], p.Pix[k+1], p.Pix[k+2], p.Pix[k+3] = 16, 18, 24, 255
		}
		for y := range t.Rect.Dy() {
			copy(p.Pix[y*p.Stride:y*p.Stride+t.Rect.Dx()*4], t.Pix[y*t.Stride:y*t.Stride+t.Rect.Dx()*4])
		}
		out[i] = p
	}
	return out
}

// r4f rounds v to 4 decimals, without a negative zero.
func R4f(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
